"""Recipe-level checks for generic and stateful allocation."""
import json
import tempfile
import unittest

import alchemy
import alchemy_operations as operations
from engine import Engine, instructions
from test_alchemy_colour_recipe import SEED, BLUE
from test_alchemy_ledger import block
from alchemy_ledger import KeyedState


class DistributionTests(unittest.TestCase):
    def test_ordinary_count_branch_and_filter(self):
        recipe = """blocks
ingredient value_sats
allocate 2,3 last last first
collect parts
branch parts
filter event eq remainder
field length
collect leftover"""
        with tempfile.TemporaryDirectory() as tmp:
            rows = Engine(tmp).run(recipe, dict(mode="single",height=0)).rows
        self.assertEqual([r["output_index"] for r in rows], [0]*4)
        self.assertEqual(rows[-1]["value"], 4999999995)
        a,b,rest = [json.loads(r["value"]) for r in rows[:-1]]
        self.assertEqual((a["source_offset"],b["source_offset"],rest["source_offset"]),
                         (4999999996,4999999999,0))
        self.assertNotIn("destination",rest)

    def test_underfilled_and_large(self):
        def distribute(n, work=100):
            return operations.distribute([dict(value=n)],dict(work=work),(2,0,3),("first","last","last"))
        self.assertEqual(distribute(0),[])
        self.assertEqual([(r["_fields"]["destination"],r["_fields"]["length"]) for r in distribute(4)],[(0,1),(2,3)])
        self.assertEqual(json.loads(distribute(2**64-1)[-1]["value"])["length"],str(2**64-6))
        with self.assertRaises(ValueError):
            distribute(6,1)

    def test_stateful_recipe(self):
        text = ("blocks\nstate from 0\n"+SEED+"\npropagate last first first\nfield origin_step\ncollect direction\n"
                "ingredient decoded_tx\nledger satline last first first\nfield stride\ncollect stride")
        steps,spec = alchemy.plan(instructions(text))
        blocks = [block(1,(BLUE,[],[(1000,"51")])),
                  block(2,("cb",[],[(5000000050,"51")]),("spend",[(BLUE,0)],[(950,"51")]))]
        state = KeyedState()
        for h,b in enumerate(blocks,1):
            rows = alchemy.run_block(steps,spec,b"",h,b,{},dict(work=2000,out=1000,bytes=1000000),state)
        for name in ("stride","direction"):
            self.assertIn(-1,[row["value"] for row in rows if row["bottle"]==name])

    def test_invalid_rules(self):
        for rule in ("1,,2","1,-2","18446744073709551615,1","1,"*32+"1","5 first"):
            with self.assertRaises(ValueError):
                alchemy.plan(instructions("blocks\ningredient height\nallocate "+rule+" first first last\ncollect parts"))
        for rule in ("ledger utxo last first first","ledger satline first last other",
                     "ledger satline last first last\ncollect a\ningredient decoded_tx\nledger sat_ranges"):
            with self.assertRaises(ValueError):
                alchemy.plan(instructions("blocks\nstate from 0\ningredient decoded_tx\n"+rule+"\ncollect b"))
