"""Only direct extractions remain valid on previously supported tracking paths."""
from itertools import product
import json
import tempfile
import unittest

import alchemy
from alchemy_ledger import KeyedState, MODES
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

    def test_tracking_recipe_forms_are_retired(self):
        self.assertEqual(set(PATHS), MODES)
        with tempfile.TemporaryDirectory() as folder:
            engine = Engine(folder)
            for mode, path in PATHS.items():
                direct = ("decoded_input\ninputs" if path == "inputs" else
                          "decoded_output\n" + (path.partition("\n")[2] or "creation_status"))
                for text in (recipe({mode:path}), recipe({mode:"ledger " + mode}),
                             BEGIN + "ingredient " + direct + "\ncollect " + mode):
                    with self.subTest(text=text), self.assertRaisesRegex(ValueError, "Retired Alchemy step"):
                        engine.run(text, dict(mode="range", start=0, end=1))

    def test_policy_arguments_do_not_reenable_tracking(self):
        for policy in product(("first", "last"), repeat=3):
            order = " ".join(policy)
            for path in ("assign_ranges ", "ledger sat_ranges ", "ledger satline "):
                with self.subTest(step=path, policy=policy), self.assertRaisesRegex(ValueError, "Retired Alchemy step"):
                    alchemy.plan(instructions(recipe({"history":path+order})))

    def test_raw_collections_keep_coordinates_and_branch_independently(self):
        raw = "ingredient decoded_output\ncollect raw_outputs\ningredient decoded_input\ncollect raw_inputs"
        combined = (BEGIN + raw + "\ninputs\ncollect spent\nbranch raw_outputs\nremove_spent\ncollect live\n"
                    "branch raw_inputs\ninputs\ncollect spent_again\nbranch raw_outputs\ncreation_status\ncollect created")
        with self.assertRaisesRegex(ValueError, "Retired Alchemy step 'inputs'"):
            alchemy.plan(instructions(combined))
        raw_text = "blocks\n" + raw
        self.assertIsNone(alchemy.plan(instructions(raw_text))[1])
        # The ledger-only fixtures normally omit wire metadata needed for raw extraction.
        for _, b in self.blocks:
            for tx in b.transactions:
                tx.update(has_witness=False)
            for row in b.inputs:
                row.update(script_length=0, script_sig="", sequence=4294967295)
            for row in b.outputs:
                row.update(script_length=len(row["script_pubkey"]) // 2)
        for height, (original, state) in enumerate(replay(raw_text, self.blocks), 1):
            self.assertEqual(state, {})
            if height == 2:
                outputs = [r for r in original if r["bottle"] == "raw_outputs"]
                self.assertEqual([(r["tx_index"],r["output_index"]) for r in outputs],
                                 [(0,0),(0,1),(1,0),(1,1),(2,0)])
                self.assertEqual(json.loads(outputs[2]["value"])["value_sats"], 10)
                spends = [r for r in original if r["bottle"] == "raw_inputs"]
                self.assertEqual([(r["tx_index"],r["input_index"]) for r in spends],
                                 [(1,0),(2,0),(2,1)])
                self.assertEqual(json.loads(spends[-1]["value"])["prev_txid"], "b")
                self.assertEqual(json.loads(spends[-1]["value"])["prev_vout"], 0)

    def test_direct_tracking_rejects_incomplete_or_filtered_sources(self):
        for path in ("decoded_input\nremove_spent", "decoded_output\ninputs", "decoded_output\noutputs",
                     "decoded_tx\ncreation_status", "decoded_output\ncreation_status bad",
                     "decoded_output\ncreation_status\nremove_spent", "decoded_output\nmovements",
                     "decoded_input\nsince 1\ninputs", "decoded_output\nsince 1\nremove_spent",
                     "decoded_output\nsince 1\ncollect partial\nbranch partial\nremove_spent",
                     "decoded_output\ncollect rows\nbranch rows\nsince 1\nderive_address",
                     "value_sats\nremove_spent", "decoded_output\nassign_ranges"):
            with self.subTest(path=path), self.assertRaises(ValueError):
                alchemy.plan(instructions(BEGIN + "ingredient " + path + "\ncollect result"))
        for prefix in ("blocks\n", "blocks\nstate from 1\n"):
            with self.assertRaises(ValueError):
                alchemy.plan(instructions(prefix + "ingredient decoded_output\nremove_spent\ncollect result"))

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
