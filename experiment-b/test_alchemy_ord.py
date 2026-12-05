"""Numbering fixtures are projections of already-verified blocks, not full-chain parity."""
from collections import defaultdict
import json
import unittest

import alchemy
from alchemy_ledger import KeyedState, issuance
from alchemy_ord import FIRST_INSCRIPTION, JUBILEE, MODES, _envelopes, transition
from test_alchemy_ledger import block

OP_TRUE = "51"
HEADER = "0063036f7264"
TEXT = HEADER + "01010a746578742f706c61696e000161016268"
POINTER = HEADER + "0102010500017868"
EVEN = HEADER + "0104010268"


def witness(b, tx, vin, script):
    for n, data in enumerate(("11"*64, script, "c1"+"00"*32, "50abcd")):
        b.witness.append(dict(tx_index=tx, input_index=vin, item_index=n, data=data))


def subsidy(height):
    a,b = issuance(height)
    return b-a


class NumberTests(unittest.TestCase):
    def setUp(self):
        self.store = {}

    def run_one(self, b, height, values):
        # No ranges or absolute sat numbers in funding. Reload touched keys
        # across a JSON worker boundary like a live timeline checkpoint.
        state = KeyedState(lambda keys:{k:self.store.get(k) for k in keys})
        funding = {(tx, i):{"value_sats":v} for tx, group in enumerate(values,1)
                   for i,v in enumerate(group)}
        rows = transition(b,height,state,MODES,{},funding=funding)["inscriptions"]
        for k,v in json.loads(json.dumps(state.changes)).items():
            if v is None:
                self.store.pop(k,None)
            else:
                self.store[k] = v
        for row in rows:
            self.assertEqual(set(row),set(MODES["inscriptions"]))
        return rows

    def reveal(self, h, tx, script, source="fund"):
        b = block(h, ("cb",[],[(subsidy(h),OP_TRUE)]),(tx,[(source,0)],[(10,OP_TRUE)]))
        witness(b,1,0,script)
        return self.run_one(b,h,[[10]])

    def test_activation_curse_precedence_and_vindication(self):
        self.assertEqual(self.reveal(FIRST_INSCRIPTION-1,"early",TEXT),[])
        a,b,c = self.reveal(JUBILEE-1, "a", TEXT + TEXT + EVEN)
        self.assertEqual((a["inscription_number"],a["body"],a["content_type"]), (0,"6162","text/plain"))
        self.assertEqual((b["inscription_number"],b["curse"],b["reinscription"]),(-1,"not_at_offset_zero",True))
        self.assertEqual((c["inscription_number"],c["curse"],c["location"]),(-2,"unrecognized_even_field","unbound"))
        d,e = self.reveal(JUBILEE, "b", TEXT + EVEN)
        self.assertEqual([d["inscription_number"],e["inscription_number"]],[1,2])
        self.assertTrue(e["vindicated"] and e["unbound"])
        self.assertFalse(e["cursed"])
        self.assertEqual((e["sequence_number"],e["offset"]),(4,1))

    def test_pointer_changes_distribution_order_not_id(self):
        rows = self.reveal(JUBILEE, "a", POINTER + TEXT)
        self.assertEqual([(r["inscription_id"],r["inscription_number"],r["offset"]) for r in rows],
                         [("ai1",0,0), ("ai0",1,5)])
        self.assertEqual(rows[1]["curse"], "pointer")
        self.assertEqual(self.reveal(JUBILEE,"b",HEADER+"0102010a68")[0]["offset"],0)
        self.assertEqual(self.reveal(JUBILEE,"c",HEADER+"01020903000000000000000168")[0]["offset"],0)

    def test_reinscription_after_forwarding_at_nonzero_offset(self):
        h = JUBILEE-5
        self.reveal(h,"a",TEXT)
        # The inscribed sat moves to offset 3, then offset 0 of output 1.
        b = block(h+1, ("cb",[],[(subsidy(h+1),OP_TRUE)]),
                  ("b",[("prefix",0),("a",0)],[(13,OP_TRUE)]),
                  ("c",[("b",0)],[(3,OP_TRUE),(10,OP_TRUE)]),
                  ("d",[("c",1)],[(10,OP_TRUE)]))
        witness(b,3,0,TEXT)
        r, = self.run_one(b,h+1,[[3,10],[13],[10]])
        self.assertTrue(r["reinscription"] and r["cursed"])
        self.assertEqual(r["curse"],"reinscription")
        self.assertEqual([k for k in self.store if k.startswith("ord/out/")],["ord/out/d:0"])

    def test_initial_curse_or_vindication_exempts_one_reinscription(self):
        for h in (JUBILEE-10, JUBILEE):
            with self.subTest(height=h):
                self.store.clear()
                a, = self.reveal(h,"a","00"+TEXT)
                self.assertEqual(a["curse"],"stutter")
                b, = self.reveal(h+1,"b",TEXT,"a")
                self.assertTrue(b["reinscription"])
                self.assertFalse(b["curse"])
                c, = self.reveal(h+2,"c",TEXT,"b")
                self.assertEqual(c["curse"],"reinscription")

    def test_fees_follow_regular_transactions_and_prior_fees(self):
        h = JUBILEE-1
        b = block(h, ("cb",[],[(subsidy(h),OP_TRUE),(15,OP_TRUE)]),
                  ("prefix",[("fund",0)],[(5,OP_TRUE)]),
                  ("fee",[("fund",1)],[(0,OP_TRUE)]),
                  ("normal",[("fund",2)],[(10,OP_TRUE)]))
        witness(b,2,0,TEXT)
        witness(b,3,0,TEXT)
        first, fee = self.run_one(b,h,[[10],[10],[10]])
        self.assertEqual((first["inscription_id"],first["inscription_number"]),("normali0",0))
        self.assertEqual((fee["inscription_id"],fee["inscription_number"]),("feei0",1))
        self.assertEqual((fee["location"],fee["outpoint"],fee["offset"]),("coinbase","cb:1",5))
        self.assertEqual(self.store["ord/out/cb:1"],[[5,1,False]])

    def test_second_input_burn_lost_and_zero_value(self):
        h = JUBILEE
        b = block(h, ("cb",[],[(subsidy(h),OP_TRUE)]),
                  ("a",[("fund",0),("fund",1)],[(10,OP_TRUE),(10,"6a")]),
                  ("b",[("fund",2)],[(0,OP_TRUE)]),
                  ("c",[("fund",3)],[(0,OP_TRUE)]))
        witness(b,1,1,TEXT)
        witness(b,2,0,TEXT)
        witness(b,3,0,TEXT)
        burn, lost, unbound = self.run_one(b,h,[[10,10],[10],[0]])
        self.assertEqual((burn["location"],burn["curse"]),("burned","not_in_first_input"))
        self.assertEqual((lost["location"],lost["offset"]),("lost",0))
        self.assertEqual(unbound["location"],"unbound")
        self.assertFalse(any(k.startswith("ord/out/") for k in self.store))
        self.assertEqual(self.store["ord/lost"],10)

    def test_malformed_push_and_historical_flags(self):
        self.assertEqual(self.reveal(JUBILEE,"a",TEXT+"4d01"),[])
        for n,(payload,curse) in enumerate([
            ("0101016101010162","duplicate_field"), ("0101","incomplete_field"),
            ("510161","pushnum"), ("0102010101020102","unrecognized_even_field")
        ]):
            row, = self.reveal(JUBILEE-1,str(n),HEADER+payload+"68")
            self.assertTrue(row["cursed"])
            self.assertEqual(row["curse"],curse)

    def test_shared_spend_ledger_and_branch(self):
        recipe = """blocks
state from 0
ingredient decoded_tx
track inscriptions
collect records
branch records
field inscription_number
collect numbers
ingredient decoded_tx
ledger historical_sat_ranges
collect ranges"""
        steps, definition = alchemy.plan([l.split() for l in recipe.splitlines()])
        state = KeyedState()
        budget = dict(work=500000, out=100000, bytes=32000000)
        seed = block(JUBILEE-2, ("fund",[],[(100,OP_TRUE)]))
        alchemy.run_block(steps,definition,b"",JUBILEE-2,seed,{},budget,state)
        b = block(JUBILEE-1, ("cb",[],[(subsidy(JUBILEE-1),OP_TRUE)]),
                  ("first",[("fund",0)],[(100,OP_TRUE)]))
        witness(b,1,0,TEXT+TEXT)
        rows = alchemy.run_block(steps,definition,b"",JUBILEE-1,b,{},budget,state)
        self.assertEqual([r["value"] for r in rows if r["bottle"]=="numbers"],[0,-1])
        self.assertEqual(len([r for r in rows if r["bottle"]=="ranges"]),2)
        self.assertEqual(len([r for r in rows if r["bottle"]=="records"]),2)

    def test_pinned_mainnet_envelopes(self):
        import bitcoin
        import sources
        if not (sources.FIXTURES/"908657.raw").exists():
            self.skipTest("pinned modern block not imported")
        b = bitcoin.parse_block(sources.load_height(908657)[0], selected_mainnet_height=908657)
        stacks = defaultdict(list)
        for item in b.witness:
            stacks[item["tx_index"],item["input_index"]].append(item["data"])
        found = [env for stack in stacks.values() for env in _envelopes(stack)]
        self.assertEqual((len(found),sum(e["body_length"] for e in found)),(56,1041))


if __name__ == "__main__":
    unittest.main()
