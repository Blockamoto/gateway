"""Integration checks for editable positions and first occurrence."""
import base64
import json
import unittest

import alchemy
from engine import instructions
from alchemy_ord import DEFAULT_RULES
from alchemy_ledger import KeyedState
from test_alchemy_ledger import block
from test_alchemy_ord import TEXT, witness


def step(**kwargs):
    data = json.dumps(dict(DEFAULT_RULES, start=1, **kwargs)).encode()
    return "number_positions " + base64.urlsafe_b64encode(data).decode().rstrip("=")


class PositionRecipes(unittest.TestCase):
    def test_history_and_independent_counters(self):
        normal = step(cutoff=3)
        alt = step(cutoff=0, names=dict(inscription_number="number"))
        recipe = "blocks\nstate from 0\n" + "\n".join(
            "ingredient decoded_tx\n" + operation + "\n" + field + "\ncollect " + name
            for operation,field,name in [
                (normal, "field inscription_number", "before"),
                (normal, "field inscription_number", "copy"),
                (alt, "field number", "other"),
                (alt, "unseen by event", "check"),
                (alt, "first by event", "filtered"),
                (alt, "tally by event", "counts")])
        plan, spec = alchemy.plan(instructions(recipe))
        saved = {}
        for h in range(1,4):
            txs = [("cb"+str(h),[],[(5000000000,"51")])]
            if h > 1:
                txs.append(("spend"+str(h),[("cb"+str(h-1),0)],[(5000000000,"51")]))
            b = block(h,*txs)
            if h > 1:
                witness(b,1,0,TEXT+TEXT)
            state = KeyedState(lambda keys:{k:saved.get(k) for k in keys})
            rows = alchemy.run_block(plan,spec,b"",h,b,{},dict(work=10000,out=1000,bytes=1000000),state)
            saved.update(json.loads(json.dumps(state.changes)))
            def results(key):
                return [r["value"] for r in rows if r["bottle"] == key]
            self.assertEqual(results("copy"),results("before"))
            if h == 2:
                self.assertEqual(results("before"),[0,-1])
                self.assertEqual(results("other"),[0,1])
                self.assertEqual(results("check"),[True,False])
                self.assertEqual(len(results("filtered")),1)
                self.assertEqual(results("counts"),[1,2])
            if h == 3:
                self.assertEqual(results("before"),[1,2])
                self.assertEqual(results("other"),[2,3])
                self.assertEqual(results("check"),[False,False])
                self.assertEqual(results("filtered"),[])
                self.assertEqual(results("counts"),[3,4])

    def test_missing_and_invalid(self):
        rows = [dict(_fields=x) for x in [{},{"x":0},{"x":0},{"x":None}]]
        self.assertEqual([r["value"] for r in KeyedState().first(rows,"x",3,check=True)],
                         [False,True,False,False])
        for op in ["number_positions rubbish",step(marker="aa0"),step(flags=["bogus"]),
                   "track prevouts\nunseen by missing","unseen by event"]:
            with self.assertRaises(ValueError):
                alchemy.plan(instructions("blocks\nstate from 0\ningredient decoded_tx\n"+op+"\ncollect result"))
