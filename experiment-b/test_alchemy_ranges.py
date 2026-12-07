"""Branch-local ranges and counters in the compiled recipe language."""
import json
import tempfile
import unittest

import alchemy
from alchemy_ledger import KeyedState
from engine import Engine
from test_alchemy_ledger import block


def plan(recipe):
    return alchemy.plan([line.split() for line in recipe.splitlines()])


def replay(recipe, heights):
    steps, definition = plan(recipe)
    slots = dict.fromkeys(definition["slots"], 0) if definition else {}
    store, output = {}, []
    for h in heights:
        keyed = KeyedState(lambda keys:{k:store.get(k) for k in keys})
        parsed = block(h, (str(h), [], [(10, "51"),(20, "51")]))
        rows = alchemy.run_block(steps, definition, b"", h, parsed, slots,
                                 dict(out=500, work=10000, bytes=20000), keyed)
        store.update(json.loads(json.dumps(keyed.changes)))
        output.extend((r["bottle"], r["height"], r["value"], r["from_height"]) for r in rows)
    return output


class RangeTests(unittest.TestCase):
    def test_split_and_shared_numbers(self):
        recipe = """blocks
state from 824543
ingredient value_sats
sequence up
collect shared
between 0 824543
collect early
branch shared
between 824544 *
collect late
ingredient value_sats
between 0 824543
sequence down
collect negative
ingredient value_sats
between 824544 *
sequence up
collect restart"""
        rows = replay(recipe, range(824543,824546))
        values = lambda k:[v for name,_,v,_ in rows if name==k]
        self.assertEqual(values("shared"),list(range(6)))
        self.assertEqual(values("early"),[0,1])
        self.assertEqual(values("late"),[2,3,4,5])
        self.assertEqual(values("negative"),[-1,-2])
        self.assertEqual(values("restart"),[0,1,2,3])

    def test_manual_counter_seeds_and_restarts(self):
        recipe = """blocks
state from 0
ingredient value_sats
between 1 *
sequence up 101
collect regular
ingredient value_sats
sequence down -20
collect reverse"""
        rows = replay(recipe, range(3))
        self.assertEqual([v for name,_,v,_ in rows if name == "regular"],[101,102,103,104])
        self.assertEqual([v for name,_,v,_ in rows if name == "reverse"],[-20,-21,-22,-23,-24,-25])
        for bad in ("+1","-0","1.5","01","9223372036854775808","-9223372036854775809","12 extra"):
            with self.assertRaises(ValueError):
                plan(recipe.replace("up 101","up "+bad))
        for direction,start in (("up",2**63-1),("down",-2**63)):
            text = f"blocks\nstate from 0\ningredient height\nsequence {direction} {start}\ncollect result"
            self.assertEqual(replay(text,[0])[0][2],str(start))
            with self.assertRaisesRegex(ValueError,"exhausted"):
                replay(text,[0,1])

    def test_empty_and_bounded_totals(self):
        recipe = """blocks
state from 0
ingredient value_sats
between 1 2
collect selected
count by block
collect total running
branch selected
between 2 *
sum by block
collect nested
ingredient height
collect unrestricted"""
        rows = replay(recipe, range(4))
        self.assertEqual([r for r in rows if r[0]=="total"],[("total",1,2,1),("total",2,4,1)])
        self.assertEqual([r for r in rows if r[0]=="nested"],[("nested",2,30,2)])
        self.assertEqual(len([r for r in rows if r[0]=="unrestricted"]),4)

    def test_sparse_funding(self):
        from legacy_reference.operations import previous_amounts
        state = KeyedState()
        previous_amounts(block(1, ("a", [], [(0,"51"),(23,"51")])), 1, state)
        data = block(2, ("b",[],[]), ("c",[("a",0),("a",1)],[(20,"51")]), ("d",[("c",0)],[]))
        funding = previous_amounts(data, 2, state)
        self.assertEqual([r["value_sats"] for r in funding.values()], [0,23,20])
        self.assertTrue(all(k.startswith("amount/") for k in state.values))
        with self.assertRaisesRegex(ValueError, "spent funding"):
            previous_amounts(data, 2, state)

    def test_validate(self):
        for step in ("between 2 1","between 5","between -1 *","between 0 2147483648",
                     "between * *","between","sequence up","sequence invalid"):
            with self.subTest(step=step), self.assertRaises(ValueError):
                plan("blocks\ningredient height\n"+step+"\ncollect nums")

    def test_old_since_and_new_gates(self):
        recipe = """blocks
ingredient value_sats
since 1
count by block
collect old
ingredient value_sats
between 1 *
count by block
collect new"""
        self.assertEqual(replay(recipe,[0,1]),[("old",0,0,0),("old",1,2,1),("new",1,2,1)])

    def test_real_blocks(self):
        recipe = """blocks
state from 0
ingredient txid
between 0 0
sequence down
collect down
ingredient txid
between 1 *
sequence up
collect up"""
        with tempfile.TemporaryDirectory() as tmp:
            rows = Engine(tmp).run(recipe, {"mode":"range","start":0,"end":1}).rows
        self.assertEqual([(r["bottle"],r["height"],r["value"]) for r in rows],[("down",0,-1),("up",1,0)])
