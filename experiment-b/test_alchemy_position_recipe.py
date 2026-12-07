"""Integration checks for editable positions and first occurrence."""
import base64
import json
import unittest

import alchemy
from engine import instructions
from alchemy_ord import DEFAULT_RULES
from alchemy_ledger import KeyedState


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
        with self.assertRaisesRegex(ValueError, "Retired Alchemy step 'number_positions'"):
            alchemy.plan(instructions(recipe))

    def test_missing_and_invalid(self):
        rows = [dict(_fields=x) for x in [{},{"x":0},{"x":0},{"x":None}]]
        self.assertEqual([r["value"] for r in KeyedState().first(rows,"x",3,check=True)],
                         [False,True,False,False])
        for op in ["number_positions rubbish",step(marker="aa0"),step(flags=["bogus"]),
                   "track prevouts\nunseen by missing","unseen by event"]:
            with self.assertRaises(ValueError):
                alchemy.plan(instructions("blocks\nstate from 0\ningredient decoded_tx\n"+op+"\ncollect result"))
