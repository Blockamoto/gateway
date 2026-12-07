"""One field per vial. Confirm original row identity after projection and reuse."""
import tempfile
import unittest

import alchemy
import node_worker
from engine import Engine, instructions
from test_alchemy_structure import START, run


class ProjectionTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.engine = Engine(directory.name)
        self.scope = {"mode":"single", "height":0}

    def test_native_projection_matches_individual_bitcoin_fields(self):
        for ingredient, keys in alchemy._DECODED.items():
            with self.subTest(ingredient=ingredient):
                text = "blocks\ningredient " + ingredient + "\n"
                text += "\n".join(f"collect {key} field {key}" for key in keys)
                result = self.engine.run(text, self.scope, track_positions=True)
                self.assertEqual(result.schema, alchemy.OCCURRENCE_SCHEMA)
                separate = []
                for key in keys:
                    separate.extend(self.engine.run(f"blocks\ningredient {key}\ncollect {key}", self.scope).rows)
                self.assertEqual(result.rows, [dict(r, occurrence_index=None) for r in separate])

    def test_collected_branch_restores_original_stream(self):
        recipe = """blocks
ingredient decoded_tx
collect amount field value_sats
branch amount
collect prev field prev_txid
collect lock field locktime"""
        amount, prev, lock = self.engine.run(recipe, self.scope).rows
        self.assertEqual((amount["output_index"], prev["input_index"], lock["tx_index"]), (0,0,0))
        self.assertEqual([r["group"] for r in (amount, prev, lock)], ["output","input","tx"])
        self.assertIsNone(lock["output_index"])
        self.assertIsNone(prev["output_index"])
        self.assertEqual(alchemy.source_contract(
            dict(bottle="amount", column="", kind="sats", level="output"), instructions(recipe))[:2],
            ("uint","output"))

    def test_filter_never_repopulates_unselected_rows(self):
        text = """blocks
ingredient decoded_tx
filter origin normal
collect amount field value_sats"""
        result = self.engine.run(text, self.scope)
        self.assertEqual(result.rows, [])
        self.assertEqual(result.schema, alchemy.OCCURRENCE_SCHEMA)
        recipe = """blocks
ingredient decoded_output_script
opcodes 172
collect codes field output_opcode
collect data field output_push"""
        values = self.engine.run(recipe, self.scope).rows
        self.assertEqual([(r["token_index"], r["value"]) for r in values], [(1,172)])

    def test_invalid_columns_and_wrong_parents(self):
        for ingredient, key in (("decoded_header","tx_version"), ("decoded_input","value_sats"),
                                ("decoded_tx","block_hash"), ("value_sats","value_sats"),
                                ("decoded_output_script","input_opcode")):
            with self.subTest(ingredient=ingredient), self.assertRaisesRegex(ValueError, "available field"):
                self.engine.plan(f"blocks\ningredient {ingredient}\ncollect v field {key}", self.scope)

    def test_matching_script_fields_keep_gaps_and_repeated_values(self):
        script = START+"010101610101016400016268"+START+"00016368"+START+"0101016500016668"
        result = run([script], """collect labels field label
collect bodies field body
collect tags field pair_tag
collect values field pair_value
collect problems field diagnostic
collect ops field trace_opcode""")
        def values(vial):
            return [(r["token_index"], r["occurrence_index"], r["value"])
                    for r in result if r["bottle"] == vial]
        self.assertEqual(values("labels"), [(0,None,"a"), (16,None,"e")])
        self.assertEqual(values("bodies"), [(0,None,"62"), (10,None,"63"), (16,None,"66")])
        self.assertEqual(values("tags"), [(0,0,"01"), (0,1,"01"), (16,0,"01")])
        self.assertEqual(values("values"), [(0,0,"61"), (0,1,"64"), (16,0,"65")])
        self.assertEqual(values("problems"), [(0,0,"Repeated tag")])
        self.assertEqual([v for v in values("ops") if v[2] == 99], [(0,1,99),(10,1,99),(16,1,99)])

    def test_filtered_fragments_and_pinned_consumer(self):
        producer = """blocks
ingredient value_sats
allocate 2,3 first first last
filter length ge 3
collect lengths field length
collect dest field destination"""
        rows = self.engine.run(producer, self.scope).rows
        self.assertEqual([(r["bottle"], r["occurrence_index"], r["value"]) for r in rows],
                         [("lengths",1,3),("lengths",2,4999999995),("dest",1,1)])
        rev = "a"*64
        recipe = f"blocks\nsource prior {rev} lengths number output\ningredient saved_output_number\ncollect keep"
        body = dict(recipe=recipe, producer=producer, height=0, block_hash=rows[0]["block_hash"],
                    source_id="prior", source_revision=rev, ingredient="saved_output_number", bottle="lengths",
                    rows=[dict(fields=r, tx_index=0, output_index=0) for r in rows[:2]],
                    transactions=[dict(tx_index=0,txid=rows[0]["txid"],input_count=1,output_count=1)])
        result = node_worker.saved_operation(instructions(recipe), body)
        self.assertEqual(result["schema"], alchemy.OCCURRENCE_SCHEMA)
        self.assertEqual([r["fields"]["occurrence_index"] for r in result["rows"]], [1,2])
        for bad in (None,-1,False,1):
            rows[1]["occurrence_index"] = bad
            with self.assertRaisesRegex(ValueError, "occurrence"):
                node_worker.saved_operation(instructions(recipe), body)
