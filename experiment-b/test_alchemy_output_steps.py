"""Editable tracking paths must retain the exact ledger records and checkpoints."""
from itertools import product
import json
import tempfile
import unittest

import alchemy
from alchemy_ledger import KeyedState, BIP30, MODES
from engine import Engine, instructions
from test_alchemy_ledger import block

BEGIN = "blocks\nstate from 0\n"
TX = "ingredient decoded_tx\n"
ALLOCATE = "assign_ranges first first last"
PATHS = {
    "outputs": "outputs",
    "spends": "inputs",
    "utxo": "outputs\nremove_spent",
    "address_history": "outputs\nderive_address",
    "addresses": "outputs\nderive_address\nremove_spent",
    "historical_sat_ranges": "outputs\n" + ALLOCATE,
    "sat_ranges": "outputs\n" + ALLOCATE + "\nremove_spent",
    "satline": "outputs\n" + ALLOCATE + "\nmovements",
}


def recipe(paths):
    return BEGIN + "\n".join(TX + path + "\ncollect " + name for name, path in paths.items())


def replay(text, blocks):
    steps, definition = alchemy.plan(instructions(text))
    store = {}
    result = []
    for height, parsed in blocks:
        keyed = KeyedState(lambda keys: {k:store.get(k) for k in keys})
        budget = dict(work=50000, out=1000, bytes=1000000)
        rows = alchemy.run_block(steps, definition, b"", height, parsed, {}, budget, keyed)
        store.update(json.loads(json.dumps(keyed.changes)))
        result.append((rows, keyed.changes))
    return result


class OutputStepTests(unittest.TestCase):
    def setUp(self):
        script = "0014" + "ab"*20
        self.blocks = [
            (1, block(1, ("a", [], [(5000000000, script)]))),
            (2, block(2, ("d", [], [(5000000000, script), (5, "")]),
                      ("b", [("a", 0)], [(10, script), (4999999987, "")]),
                      ("c", [("b", 1), ("b", 0)], [(4999999995, "6a")]))),
            (3, block(3, ("e", [], [(1, script)]), ("f", [("d", 1)], [(5, script)]))),
        ]

    def test_real_early_chain_and_synthetic_resume(self):
        self.assertEqual(set(PATHS), MODES)
        with tempfile.TemporaryDirectory() as folder:
            engine = Engine(folder)
            for name, path in PATHS.items():
                with self.subTest(mode=name):
                    new, old = recipe({name:path}), recipe({name:"ledger " + name})
                    source = dict(mode="range", start=0, end=1)
                    self.assertEqual(engine.run(new, source).rows, engine.run(old, source).rows)
                    self.assertEqual(replay(new, self.blocks), replay(old, self.blocks))
                    steps, _ = alchemy.plan(instructions(new))
                    self.assertEqual([op for op, _, _ in steps], ["ingredient", "ledger", "collect"])

    def test_multiple_subscriptions_one_map(self):
        combined = (BEGIN + TX + "outputs\ncollect outputs\nremove_spent\ncollect utxo\n"
                    "branch outputs\nderive_address\ncollect address_history\nremove_spent\ncollect addresses\n"
                    "branch outputs\n" + ALLOCATE + "\ncollect historical_sat_ranges\n"
                    "remove_spent\ncollect sat_ranges\nbranch historical_sat_ranges\nmovements\ncollect satline\n"
                    + TX + "inputs\ncollect spends")
        names = ["outputs", "utxo", "address_history", "addresses", "historical_sat_ranges",
                 "sat_ranges", "satline", "spends"]
        legacy = recipe({name:"ledger " + name for name in names})
        self.assertEqual(replay(combined, self.blocks), replay(legacy, self.blocks))
        duplicate = (91842, block(91842, ("a", [], [(1, "")]), hash_=BIP30[91842]))
        self.assertEqual(replay(combined, [self.blocks[0], duplicate]),
                         replay(legacy, [self.blocks[0], duplicate]))

    def test_all_policies_mixed_with_legacy(self):
        for policy in product(("first", "last"), repeat=3):
            order = " ".join(policy)
            new = recipe({"history":"outputs\nassign_ranges "+order+"\nmovements",
                          "state":"ledger sat_ranges "+order})
            old = recipe({"history":"ledger satline "+order, "state":"ledger sat_ranges "+order})
            self.assertEqual(replay(new, self.blocks), replay(old, self.blocks))

    def test_fields_and_aggregations(self):
        new = recipe({"paid":"inputs\nfield value_sats\nsum by block",
                      "keys":"outputs\nderive_address\nremove_spent\nfield address",
                      "state":"outputs\n"+ALLOCATE+"\nremove_spent\nfield ranges",
                      "original":"outputs\n"+ALLOCATE+"\nmovements\nfield source_offset"})
        old = recipe({"paid":"ledger spends\nfield value_sats\nsum by block",
                      "keys":"ledger addresses\nfield address",
                      "state":"ledger sat_ranges\nfield ranges",
                      "original":"ledger satline\nfield source_offset"})
        self.assertEqual(replay(new, self.blocks), replay(old, self.blocks))

    def test_invalid_paths(self):
        for path in ("inputs\nremove_spent", "outputs bogus", "outputs\nderive_address x",
                     "outputs\nremove_spent\nremove_spent", "outputs\nmovements",
                     "outputs\nassign_ranges", "outputs\nassign_ranges first other first",
                     "outputs\nderive_address\n"+ALLOCATE, "outputs\n"+ALLOCATE+"\nmovements\nremove_spent",
                     "outputs\nsince 9\nremove_spent", "outputs\nfilter origin normal\nremove_spent",
                     "outputs\nfield address", "outputs\nfield ranges", "inputs\nfield source_offset",
                     "ledger outputs\nremove_spent", "outputs\n"+ALLOCATE+"\nmovements\nfield stride"):
            with self.subTest(path=path), self.assertRaises(ValueError):
                alchemy.plan(instructions(recipe({"result":path})))
        for invalid in (recipe(PATHS).replace("from 0", "from 1"),
                        recipe(PATHS).replace("decoded_tx", "value_sats"),
                        recipe(PATHS).replace(ALLOCATE, "assign_ranges last first first", 1),
                        recipe({"old":"ledger satline", "new":"outputs\nassign_ranges last first first"})):
            with self.assertRaises(ValueError):
                alchemy.plan(instructions(invalid))
