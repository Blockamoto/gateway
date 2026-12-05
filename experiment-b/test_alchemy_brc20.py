"""Classic BRC-20 ledger vectors. Fixture transactions describe already verified blocks."""
import json
import unittest

from alchemy_brc20 import MODES, transition, _quantity, _display
from alchemy_ledger import KeyedState
from test_alchemy_ledger import block


ALICE = "5120" + "11"*32
BOB = "5120" + "22"*32
CAROL = "0014" + "33"*20
CONTROL = "c0" + "44"*32
EVENTS = "brc20_events"
BALANCES = "brc20_balances"


def push(value):
    return (bytes([len(value)]) if len(value) <= 75 else b"\x4c" + bytes([len(value)])) + value


def reveal(b, i, op, tick="TEST", media="text/plain;charset=utf-8", raw=None, **kwargs):
    body = raw if raw is not None else json.dumps(dict(p="brc-20", op=op, tick=tick, **kwargs)).encode()
    script = (b"\x20" + b"\x99"*32 + b"\xac\x00\x63\x03ord\x01\x01" + push(media.encode())
              + b"\x00" + push(body[:8]) + push(body[8:]) + b"\x68")
    for j, data in enumerate(("44"*64, script.hex(), CONTROL, "50ab")):
        b.witness.append(dict(tx_index=i, input_index=0, item_index=j, data=data))


class BRC20Tests(unittest.TestCase):
    def setUp(self):
        self.store = {}
        self.batch = []

    def step(self, b, height):
        # Recreate the worker, reloading just the keys in the checkpoint.
        def lookup(keys):
            self.batch.append(len(keys))
            return {k:self.store.get(k) for k in keys}
        keyed = KeyedState(lookup)
        rows = transition(b, height, keyed, set(MODES), {})
        for k,v in json.loads(json.dumps(keyed.changes)).items():
            if v is None:
                self.store.pop(k, None)
            else:
                self.store[k] = v
        for mode, entries in rows.items():
            for entry in entries:
                self.assertEqual(set(entry), set(MODES[mode]))
        return rows

    def fund(self):
        self.step(block(1, ("fund", [], [(100,ALICE)]*15 + [(100,CAROL)])), 1)

    def ledger(self):
        self.fund()
        b = block(2, ("cb", [], [(5000,BOB)]),
                  ("deploy", [("fund",0)], [(90,BOB)]),
                  ("mint", [("fund",1)], [(90,ALICE)]),
                  ("lock", [("fund",2)], [(0,BOB),(90,ALICE)]),
                  ("excess", [("fund",3)], [(90,ALICE)]))
        reveal(b, 1, "deploy", max="10.75", lim="8.25", dec="2")
        reveal(b, 2, "mint", tick="tEsT", amt="8.25", media="application/json")
        reveal(b, 3, "transfer", amt="3.25")
        reveal(b, 4, "transfer", amt="5.01")
        rows = self.step(b, 2)
        self.assertEqual([x["event"] for x in rows[EVENTS]], ["deploy","mint","reserve"])
        self.assertEqual(rows[EVENTS][-1]["outpoint"], "lock:1")
        self.assertEqual(rows[EVENTS][-1]["ticker"], "test")
        self.assertEqual(rows[EVENTS][-1]["script_pubkey"], ALICE)
        self.assertEqual(rows[BALANCES][-1]["total"], "8.25")
        self.assertEqual(rows[BALANCES][-1]["available"], "5")
        self.assertEqual(rows[BALANCES][-1]["reserved"], "3.25")

    def test_preceding_input_and_chain_spend_first_only(self):
        self.ledger()
        b = block(3, ("cb3", [], [(5000,BOB)]),
                  ("spend", [("fund",4),("lock",1)], [(100,ALICE),(20,BOB),(60,CAROL)]),
                  ("move", [("spend",1)], [(20,CAROL)]))
        rows = self.step(b, 3)
        self.assertEqual([x["event"] for x in rows[EVENTS]], ["send"])
        event = rows[EVENTS][0]
        self.assertEqual(event["recipient_script"], BOB)
        self.assertEqual(event["inscription_id"], "locki0")
        self.assertEqual([(x["script_pubkey"], x["total"], x["reserved"]) for x in rows[BALANCES]],
                         [(ALICE,"5","0"), (BOB,"3.25","0")])
        self.assertNotIn("brc20/coin/lock:1", self.store)

    def test_fee_returns_funds_immediately(self):
        self.ledger()
        b = block(3, ("cb3", [], [(5000,BOB)]),
                  ("fees", [("fund",4), ("lock",1)], [(99,BOB)]),
                  ("lock2", [("fund",5)], [(90,ALICE)]))
        reveal(b, 2, "transfer", amt="8.25")
        rows = self.step(b, 3)
        self.assertEqual([x["event"] for x in rows[EVENTS]], ["fee","reserve"])
        self.assertEqual([x["available"] for x in rows[BALANCES]], ["8.25","0"])

    def test_self_transfer_and_last_mint_remainder(self):
        self.ledger()
        b = block(3, ("cb3", [], [(5000,BOB)]),
                  ("self", [("lock",1)], [(90,ALICE)]),
                  ("mint2", [("fund",4)], [(80,BOB)]),
                  ("mint3", [("fund",5)], [(50,BOB)]))
        reveal(b, 2, "mint", amt="8.25")
        reveal(b, 3, "mint", amt="1")
        rows = self.step(b, 3)
        self.assertEqual([(x["event"],x["amount"]) for x in rows[EVENTS]],
                         [("self","3.25"), ("mint","2.5")])
        self.assertEqual(rows[BALANCES][0]["available"], "8.25")

    def test_duplicate_deploy_bad_precision_non_taproot_and_reinscription(self):
        self.ledger()
        b = block(3, ("cb3", [], [(5000,BOB)]),
                  ("redeploy", [("fund",4)], [(99,ALICE)]),
                  ("invalid", [("fund",5)], [(99,ALICE)]),
                  ("number", [("fund",6)], [(99,ALICE)]),
                  ("non-taproot", [("fund",15)], [(99,ALICE)]),
                  ("reinscription", [("mint",0)], [(90,ALICE)]),
                  ("mime", [("fund",7)], [(90,ALICE)]),
                  ("no-output", [("fund",8)], [(0,ALICE)]),
                  ("over-limit", [("fund",9)], [(90,ALICE)]),
                  ("bad-json", [("fund",10)], [(90,ALICE)]))
        reveal(b, 1, "deploy", tick="test", max="100")
        reveal(b, 2, "mint", amt="1.000")
        reveal(b, 3, "mint", amt=1)
        reveal(b, 4, "mint", amt="1")
        reveal(b, 5, "mint", amt="1")
        reveal(b, 6, "mint", amt="1", media="text/html")
        reveal(b, 7, "mint", amt="1")
        reveal(b, 8, "mint", amt="8.26")
        reveal(b, 9, "mint", raw=b'{"p":"brc-20","op":"mint","tick":"TEST","amt":"1","x":NaN}')
        self.assertEqual(self.step(b, 3), {EVENTS:[], BALANCES:[]})

    def test_missing_checkpoint_fails_instead_of_guessing(self):
        b = block(2, ("cb", [], []), ("spend", [("missing",0)], [(50,ALICE)]))
        with self.assertRaisesRegex(ValueError, "missing previous output"):
            self.step(b, 2)

    def test_token_arithmetic_and_batched_spend_reads(self):
        self.assertEqual(_display(_quantity("18446744073709551614.000000000000000001",18),18),
                         "18446744073709551614.000000000000000001")
        for s in ("18446744073709551616", "18446744073709551615.000000000000000001",
                  "1e10", ".1", "0", "1.", "-1", "1x", " 1"):
            self.assertIsNone(_quantity(s,18))
        self.step(block(1, ("many", [], [(1,BOB)]*1100)), 1)
        self.step(block(2, ("cb2", [], []),("merge",[("many",i) for i in range(1100)],[(1100,ALICE)])),2)
        self.assertEqual(self.batch, [1024,76])

    def test_alchemy_shared_projection_and_field_extraction(self):
        import alchemy
        recipe = """blocks
state from 0
ingredient decoded_tx
track brc20_events
collect events
ingredient decoded_tx
track brc20_balances
field available
collect amounts"""
        steps, definition = alchemy.plan([l.split() for l in recipe.splitlines()])
        self.assertTrue(definition["keyed"])
        state = KeyedState()
        budget = dict(work=500000, out=100000, bytes=32000000)
        seed = block(1, ("fund", [], [(100,ALICE)]*3))
        self.assertEqual(alchemy.run_block(steps,definition,b"",1,seed,{},budget,state), [])
        b = block(2, ("cb", [], [(5000,BOB)]),
                  ("a", [("fund",0)], [(90,BOB)]),
                  ("b", [("fund",1)], [(90,ALICE)]),
                  ("c", [("fund",2)], [(90,ALICE)]))
        reveal(b, 1, "deploy", max="5")
        reveal(b, 2, "mint", amt="5")
        reveal(b, 3, "transfer", amt="1.5")
        rows = alchemy.run_block(steps,definition,b"",2,b,{},budget,state)
        self.assertEqual([json.loads(r["value"])["event"] for r in rows if r["bottle"] == "events"],
                         ["deploy", "mint", "reserve"])
        self.assertEqual([(r["tx_index"], r["value"]) for r in rows if r["bottle"] == "amounts"],
                         [(2, "5"), (3, "3.5")])

    def test_real_witness_candidates_without_balance_claims(self):
        from collections import defaultdict
        import bitcoin
        import sources
        from alchemy_brc20 import _reveal
        if not (sources.FIXTURES / "908657.raw").exists():
            self.skipTest("pinned modern block not imported")
        raw, _ = sources.load_height(908657)
        b = bitcoin.parse_block(raw, selected_mainnet_height=908657)
        stacks = defaultdict(list)
        for item in b.witness:
            if item["input_index"] == 0:
                stacks[item["tx_index"]].append(item.copy())
        budget = {}
        results = [_reveal(stack, b.transactions[i], 908657, budget) for i,stack in stacks.items()]
        self.assertEqual(sum(1 for present,_ in results if present), 56)
        self.assertEqual([m["op"] for _,m in results if m], ["transfer"]*10)

    def test_same_block_spend_and_exact_amount(self):
        self.fund()
        amount = "123456789012345678.123456789012345678"
        b = block(2, ("cb", [], [(5000,BOB)]),
                  ("a", [("fund",0)], [(90,BOB)]),
                  ("b", [("fund",1)], [(90,ALICE)]),
                  ("c", [("fund",2)], [(90,ALICE)]),
                  ("d", [("c",0)], [(90,CAROL)]))
        reveal(b, 1, "deploy", max=amount)
        reveal(b, 2, "mint", amt=amount)
        reveal(b, 3, "transfer", amt=amount)
        rows = self.step(b, 2)
        self.assertEqual([x["event"] for x in rows[EVENTS]], ["deploy","mint","reserve","send"])
        self.assertEqual(rows[BALANCES][-1]["available"], amount)
        self.assertEqual(rows[BALANCES][-1]["script_pubkey"], CAROL)


if __name__ == "__main__":
    unittest.main()
