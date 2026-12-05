"""Alchemy must behave identically in range previews and per-block tracks."""
import tempfile
import unittest

from engine import Engine, MAX_STATE_UINT
from recipe_api import RecipeAPI


class AlchemyTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.engine = Engine(folder.name)
        self.first = {"mode":"single", "height":0}
        self.second = {"mode":"single", "height":1}
        self.both = {"mode":"range", "start":0, "end":1}
        self.amount = "blocks\ningredient value_sats\n"

    def test_since_is_inclusive_and_local_to_one_branch(self):
        recipe = "blocks\ningredient height\ncollect all_heights\nsince 1\ncollect after_genesis"
        rows = self.engine.run(recipe, self.both).rows
        self.assertEqual([(r["bottle"],r["height"]) for r in rows],
                         [("all_heights",0),("all_heights",1),("after_genesis",1)])
        for value in ("-1", "x", "2147483648"):
            with self.assertRaises(ValueError):
                self.engine.plan(recipe.replace("since 1", "since " + value), self.both)

    def test_source_projections_feed_existing_processes(self):
        recipe = """blocks
ingredient source_bytes_decoded_header
hash256
collect digest
ingredient source_offset_value_sats
collect position
ingredient source_bytes_value_sats
collect amount
ingredient source_offset_input_push
count by input
collect pushes"""
        digest, pos, amount, pushes = self.engine.run(recipe, self.first).rows
        self.assertEqual(digest["value"], digest["block_hash"])
        self.assertEqual((pos["tx_index"], pos["output_index"], pos["value"]), (0, 0, 205))
        self.assertEqual(int.from_bytes(bytes.fromhex(amount["value"]), "little"), 5_000_000_000)
        self.assertEqual((pushes["input_index"], pushes["value"]), (0, 3))

    def test_filter_opcode_keeps_whole_instructions_and_coordinates(self):
        source = "blocks\ningredient decoded_output_script\n"
        original = self.engine.run(source + "collect all_ops", self.first).rows
        self.assertEqual(original[1]["value"], '{"opcode":172}')
        for condition, index in (("eq", 1), ("ne", 0)):
            rows = self.engine.run(source + f"filter opcode {condition} 172\ncollect all_ops", self.first).rows
            self.assertEqual(rows, [original[index]])
            self.assertEqual(rows[0]["token_index"], index)
        inputs = self.engine.run("blocks\ningredient decoded_input_script\nfilter opcode eq 1\ncollect pushes",
                                 self.first).rows
        self.assertEqual([r["value"] for r in inputs], ['{"opcode":1,"push":"04"}'])
        for cmp in ("eq -1", "eq 256", "ne 1.5", "le 172", "eq 0xac", "ne"):
            with self.subTest(cmp=cmp), self.assertRaises(ValueError):
                self.engine.plan(source + f"filter opcode {cmp}\ncollect errors", self.first)
        for field in ("output_opcode", "output_push", "decoded_header", "decoded_tx"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                self.engine.plan(f"blocks\ningredient {field}\nfilter opcode eq 172\ncollect errors", self.first)

    def test_select_multiple_opcodes_in_wire_order(self):
        source = "blocks\ningredient decoded_input_script\n"
        baseline = self.engine.run(source + "collect selected", self.first).rows
        for selection in ("all", ",".join(map(str, range(256)))):
            self.assertEqual(self.engine.run(source + f"opcodes {selection}\ncollect selected", self.first).rows,
                             baseline)
        recipe = source + """opcodes 69,4,255
collect selected
filter opcode ne 4
opcodes all
instruction push
collect payload
branch selected
instruction token_offset
collect start"""
        rows = self.engine.run(recipe, self.first).rows
        self.assertEqual(rows[:2], [baseline[0], baseline[2]])
        self.assertEqual(rows[2]["token_index"], 2)
        self.assertTrue(bytes.fromhex(rows[2]["value"]).startswith(b"The Times"))
        self.assertEqual([(r["token_index"], r["value"]) for r in rows[3:]], [(0, 123), (2, 130)])
        self.assertEqual(self.engine.run(source + "opcodes 0,255\ncollect none", self.first).rows, [])

    def test_invalid_opcode_sets(self):
        for selection in ("", ",", "1,", ",1", "2,,3", "65, 172", "all,1", "all all", "65,65",
                          "0,0", "01", "-1", "256", "0xac", "1.0", "1e2", "x", "1,"*256 + "2"):
            with self.subTest(selection=selection), self.assertRaises(ValueError):
                self.engine.plan("blocks\ningredient decoded_output_script\nopcodes " + selection +
                                 "\ncollect bad", self.first)
        for source in ("output_opcode", "decoded_output", "decoded_witness_script\ninstruction push",
                       "decoded_input_script\ncount by input"):
            with self.subTest(source=source), self.assertRaises(ValueError):
                self.engine.plan(f"blocks\ningredient {source}\nopcodes all\ncollect bad", self.first)

    def test_instruction_projection_preserves_selection_and_saved_branch(self):
        for parent in ("input", "output"):
            for key in ("opcode", "push", "push_length", "push_prefix", "token_index",
                        "token_offset", "token_length", "token_bytes", "is_push", "token_error"):
                with self.subTest(parent=parent, key=key):
                    direct = f"blocks\ningredient {parent}_{key}\ncollect selected"
                    path = f"blocks\ningredient decoded_{parent}_script\ninstruction {key}\ncollect selected"
                    self.assertEqual(self.engine.run(path, self.first).rows,
                                     self.engine.run(direct, self.first).rows)
        recipe = """blocks
ingredient decoded_input_script
since 0
filter opcode eq 69
collect matching
instruction push
collect data
branch matching
instruction token_offset
collect position
branch matching
instruction push_length
sum by input
collect size"""
        whole, data, position, size = self.engine.run(recipe, self.first).rows
        self.assertEqual([r["token_index"] for r in (whole, data, position)], [2]*3)
        self.assertTrue(bytes.fromhex(data["value"]).startswith(b"The Times"))
        self.assertEqual(position["value"], 130)
        self.assertEqual(size["value"], 69)
        for bad in ("instruction", "instruction bogus", "instruction index",
                    "instruction push\ninstruction opcode", "count by input\ninstruction opcode"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                self.engine.plan("blocks\ningredient decoded_input_script\n" + bad + "\ncollect bad", self.first)
        with self.assertRaises(ValueError):
            self.engine.plan("blocks\ningredient input_opcode\ninstruction opcode\ncollect bad", self.first)

    def test_sibling_instruction_fields_share_one_read_per_block(self):
        import alchemy_fields
        from unittest.mock import patch
        recipe = """blocks
ingredient decoded_output_script
filter opcode eq 65
instruction push_length
collect size
ingredient decoded_output_script
filter opcode eq 172
instruction token_index
collect check_index
ingredient decoded_output_script
filter opcode eq 65
instruction token_offset
collect position"""
        with patch.object(alchemy_fields, "_tokens", wraps=alchemy_fields._tokens) as tokens:
            rows = self.engine.run(recipe, self.both).rows
            self.assertEqual(tokens.call_count, 2)
        self.assertEqual([r["value"] for r in rows[:3]], [65, 1, 214])
        self.assertEqual([r["height"] for r in rows], [0]*3 + [1]*3)

    def test_raw_bottle_refinement(self):
        recipe = """blocks
ingredient raw_block
slice 0 80
collect header
hash256
collect digest
branch header
slice 76 4
collect nonce
ingredient raw_block
slice 80 1
collect count"""
        header, digest, nonce, count = self.engine.run(recipe, self.first).rows
        self.assertEqual(len(header["value"]), 160)
        self.assertEqual(digest["value"], digest["block_hash"])
        self.assertEqual(int.from_bytes(bytes.fromhex(nonce["value"]), "little"), 2083236893)
        self.assertEqual(count["value"], "01")
        for invalid in ("slice -1 10", "slice 0 0", "slice 0", "slice 1 1 1", "slice 1.0 1"):
            with self.subTest(invalid=invalid), self.assertRaisesRegex(ValueError, "slice"):
                self.engine.plan("blocks\ningredient raw_block\n" + invalid + "\ncollect part", self.first)
        with self.assertRaisesRegex(ValueError, "bounds"):
            self.engine.run("blocks\ningredient raw_block\nslice 284 2\ncollect part", self.first)
        with self.assertRaisesRegex(ValueError, "Unsupported"):
            self.engine.plan("blocks\ningredient decoded_header\nslice 0 1\ncollect part", self.first)

    def test_paged_bottles_retain_complete_records_and_bytes(self):
        import json
        from recipe_api import page
        recipe = "blocks\ningredient stored_block\ncollect decoded\ningredient raw_block\ncollect original"
        result = self.engine.run(recipe, self.first)
        decoded, raw = page(result, 0)["rows"]
        self.assertEqual(json.loads(decoded["value"])["transactions"][0]["outputs"][0]["value_sats"], 5000000000)
        self.assertEqual(len(bytes.fromhex(raw["value"])), 285)

    def test_branches_and_checkpoint(self):
        recipe = """blocks
state from 0
ingredient value_sats
sum by tx
collect per_tx
sum by block
collect per_block
collect interval every 1
collect cumulative running
branch per_tx
filter origin normal
count by block
collect normal_count
ingredient input_opcode
collect opcode"""
        result = self.engine.run(recipe, self.both)
        first = self.engine.run(recipe, self.first, track_positions=True)
        second = self.engine.run(recipe, self.second, prior_state=first.payload["state"])
        self.assertEqual(result.rows, first.rows + second.rows)
        self.assertEqual(result.metrics["blocks_decoded"], 2)
        self.assertEqual(second.payload["state"], {"interval":5000000000, "cumulative":10000000000})
        self.assertEqual(second.rows[2]["from_height"], 1)
        self.assertEqual(second.rows[3]["from_height"], 0)
        self.assertEqual(second.rows[4]["value"], 0)
        self.assertEqual([r["value"] for r in first.rows[-3:]], [4, 1, 69])
        self.assertEqual(first.positions[-1]["input_index"], 0)
        self.assertIsNone(first.positions[1]["tx_index"])
        with self.assertRaises(ValueError):
            self.engine.run(recipe, self.second)
        with self.assertRaises(ValueError):
            self.engine.run(recipe, self.second, prior_state={"cumulative":MAX_STATE_UINT, "interval":0})

    def test_typed_filters_and_immutable_branches(self):
        recipe = self.amount + """collect amount
btc
filter ge 49.99999999
collect coins
branch amount
min by tx
max by block
collect max_sats
ingredient header_bytes
hash256
collect digest
ingredient output_push
measure bytes
sum by output
collect pushed"""
        rows = self.engine.run(recipe, self.first).rows
        self.assertEqual([r["value"] for r in rows], [5000000000, "50.00000000", 5000000000,
                                                       rows[0]["block_hash"], 65])
        self.assertEqual(rows[-1]["output_index"], 0)
        self.assertIsNone(rows[-1]["token_index"])

    def test_empty_and_precise_bottles(self):
        recipe = self.amount + "filter origin normal\ncollect empty\nsum by block\ncollect total"
        self.assertEqual([r["value"] for r in self.engine.run(recipe, self.first).rows], [0])
        recipe = "blocks\nstate from 0\ningredient value_sats\ncollect total running"
        previous = {"total":2**53}
        result = self.engine.run(recipe, self.second, prior_state=previous)
        self.assertEqual(result.rows[0]["value"], str(2**53+5000000000))
        self.assertEqual(previous["total"], 2**53)

    def test_signed_checkpoint(self):
        recipe = "blocks\nstate from 0\ningredient header_version\ncollect total running"
        result = self.engine.run(recipe, self.second, prior_state={"total":2**64-3})
        self.assertEqual(result.rows[0]["value"], -2)
        self.assertEqual(result.payload["state"]["total"], 2**64-2)
        with self.assertRaisesRegex(ValueError, "Signed 64-bit"):
            self.engine.run(recipe, self.second, prior_state={"total":2**63-1})

    def test_live_fixture(self):
        api = RecipeAPI(self.engine.profile)
        recipe = self.amount + """sum by tx
collect amount_per_tx
sum by block
collect amount_per_block
ingredient witness_item
count by block
collect items"""
        status, body, _ = api.handle("POST","/api/run",
                                    {"source":{"mode":"single","height":908657},"recipe":recipe})
        self.assertEqual(status, 200)
        self.assertEqual(body["count"], 3115)
        _, page, _ = api.handle("GET", "/api/result/"+body["run_id"]+"?offset=3113", {})
        self.assertEqual([r["bottle"] for r in page["rows"]], ["amount_per_block","items"])
        self.assertGreater(page["rows"][-1]["value"], 0)
        self.assertEqual(body["metrics"]["blocks_decoded"], 1)

    def test_invalid_programs_rejected_before_run(self):
        for tail in ["collect a\ncollect a", "collect x every 10", "sum by output\ncollect a",
                     "filter origin invalid\ncollect a", "branch missing\ncollect a",
                     "sum by block\nsum by tx\ncollect a", "sum by block\ncollect a\nfilter ge 0",
                     "collect x\ningredient script_sig\nsum by tx\ncollect nope",
                     "btc\nfilter ge 0.000000001\ncollect x", "measure bytes\ncollect x",
                     "collect a\nbranch a\ncollect b running"]:
            with self.subTest(tail=tail),self.assertRaises(ValueError):
                self.engine.plan(self.amount + tail, self.first)
        for tail in ["collect x every 0", "collect x every -1", "collect x every 2024\nbranch x\ncollect y",
                     "sum by tx\ncollect x"]:
            with self.subTest(tail=tail),self.assertRaises(ValueError):
                self.engine.plan("blocks\nstate from 0\ningredient value_sats\n"+tail, self.first)


if __name__ == "__main__":
    unittest.main()

