"""Direct parent links are evidenced by the spend, never the tag alone."""
import json
import unittest

import alchemy
from alchemy_ledger import KeyedState
from alchemy_ord import DEFAULT_RULES, MODES, PARENT_KINDS, rules, transition
from engine import instructions
from test_alchemy_ledger import block
from test_alchemy_ord import EVEN, HEADER, TEXT, subsidy, witness
from test_alchemy_position_recipe import step


PARENT = bytes(range(32)).hex()
CHILD = "cc"*32
MOVED = "dd"*32


def ref(txid, index=0):
    return bytes.fromhex(txid)[::-1] + index.to_bytes((index.bit_length()+7)//8, "little")


def claim(*refs, tag="03"):
    return HEADER + "".join("01"+tag+f"{len(r):02x}"+r.hex() for r in refs) + "00016168"


class ProvenanceTests(unittest.TestCase):
    def setUp(self):
        self.saved = {}

    def apply(self, height, *txs, **options):
        cb = ("cb"+str(height), [], [(subsidy(height), "51")])
        b = block(height, cb, *(tx[:3] for tx in txs))
        funding = {}
        for i, (_, inputs, _, script) in enumerate(txs, 1):
            for vin in range(len(inputs)):
                funding[i, vin] = {"value_sats":10}
            if script:
                witness(b, i, 0, script)
        state = KeyedState(lambda keys:{k:self.saved.get(k) for k in keys})
        config = {**DEFAULT_RULES, "start":1, "parent_tag":"03", **options}
        rows = transition(b, height, state, MODES, {}, funding=funding, ruleset=config)["inscriptions"]
        self.saved.update(json.loads(json.dumps(state.changes)))
        for row in rows:
            self.assertEqual(set(row), MODES["inscriptions"].keys() | PARENT_KINDS.keys())
        return rows

    def test_moved_parent_in_later_input_then_grandchild(self):
        self.assertEqual(self.apply(1, (PARENT, [("a",0)], [(10,"51")], TEXT), number_from=2), [])
        child, unrelated, grand = self.apply(2,
            (MOVED, [(PARENT,0)], [(10,"51")], None),
            (CHILD, [("b",0),(MOVED,0)], [(10,"51"),(10,"51")], claim(ref(PARENT))),
            ("aa"*32, [("c",0)], [(10,"51")], claim(ref(PARENT))),
            ("bb"*32, [(CHILD,0)], [(10,"51")], claim(ref(CHILD))), number_from=2)
        self.assertTrue(child["parent_verified"])
        self.assertEqual(child["parent_id"], PARENT+"i0")
        self.assertFalse(unrelated["parent_verified"])
        self.assertEqual(unrelated["verified_parents"], "[]")
        self.assertEqual(unrelated["invalid_parent_count"], 1)
        self.assertTrue(grand["parent_verified"])
        self.assertEqual(grand["parent_id"], CHILD+"i0")

    def test_shared_position_mixed_and_duplicate_claims(self):
        self.apply(1, (PARENT, [("a",0)], [(10,"51")], TEXT+TEXT+EVEN))
        one, two = ref(PARENT), ref(PARENT,1)
        good, mixed = self.apply(2, (CHILD, [(PARENT,0)], [(10,"51")],
            claim(two, one, two) + claim(one, ref(PARENT,2), ref(CHILD), b"x", one+b"\x00")))
        self.assertTrue(good["parent_verified"])
        self.assertEqual(json.loads(good["claimed_parents"]), [PARENT+"i1",PARENT+"i0",PARENT+"i1"])
        self.assertEqual(json.loads(good["verified_parents"]), [PARENT+"i1",PARENT+"i0"])
        self.assertFalse(mixed["parent_verified"])
        self.assertEqual(json.loads(mixed["verified_parents"]), [PARENT+"i0"])
        self.assertEqual(mixed["invalid_parent_count"], 4)

    def test_fee_settlement_and_custom_tag(self):
        # Put the fee alone in the second coinbase output.
        self.apply(1, (PARENT, [("a",0)], [(10,"51")], TEXT), parent_tag="07")
        b = block(2, ("cb2",[],[(subsidy(2),"51"),(10,"51")]), (MOVED,[(PARENT,0)],[]))
        state = KeyedState(lambda keys:{k:self.saved.get(k) for k in keys})
        transition(b,2,state,MODES,{},funding={(1,0):{"value_sats":10}},
                   ruleset=dict(DEFAULT_RULES,start=1,parent_tag="07"))
        self.saved.update(json.loads(json.dumps(state.changes)))
        absent, child = self.apply(3, (CHILD, [("cb2",1)], [(10,"51")],
            claim(ref(PARENT))+claim(ref(PARENT),tag="07")), parent_tag="07")
        self.assertEqual(absent["claimed_parents"], "[]")
        self.assertFalse(absent["parent_verified"])
        self.assertTrue(child["parent_verified"])

    def test_bad_tags_and_disabled_schema(self):
        for tag in ("", None, "zz", "01", "02", "03"*33):
            with self.assertRaises(ValueError):
                rules(dict(DEFAULT_RULES, parent_tag=tag))
        with self.assertRaises(ValueError):
            alchemy.plan(instructions("blocks\nstate from 0\ningredient decoded_tx\n"+
                                      step()+"\nfield parent_id\ncollect parents"))

    def test_recipe_filter_and_checkpoint(self):
        plan, spec = alchemy.plan(instructions("blocks\nstate from 0\ningredient decoded_tx\n"+
            step(parent_tag="03")+"\ncollect links\nfilter parent_verified eq true\nfield parent_id\ncollect parents"
            "\nbranch links\nmemory registry first parent_id height if parent_verified eq true"
            "\nfield memory_status\ncollect decisions"))
        for height in range(1,4):
            txs = [("cb"+str(height), [], [(subsidy(height),"51")])]
            if height > 1:
                txs.append((PARENT if height == 2 else CHILD,
                            [("cb1" if height == 2 else PARENT,0)], [(subsidy(height),"51")]))
            b = block(height, *txs)
            if height > 1:
                witness(b,1,0,TEXT if height == 2 else claim(ref(PARENT))+claim(ref(MOVED)))
            state = KeyedState(lambda keys:{k:self.saved.get(k) for k in keys})
            rows = alchemy.run_block(plan,spec,b"",height,b,{},dict(work=10000,out=1000,bytes=1000000),state)
            self.saved.update(json.loads(json.dumps(state.changes)))
            self.assertEqual([r["value"] for r in rows if r["bottle"] == "parents"],
                             [PARENT+"i0"] if height == 3 else [])
            expected = {1: [], 2: ["skipped"], 3: ["inserted", "skipped"]}
            self.assertEqual([r["value"] for r in rows if r["bottle"] == "decisions"], expected[height])
