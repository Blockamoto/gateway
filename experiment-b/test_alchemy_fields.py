"""Regression checks for the field shelf used by the Alchemy recipe runner."""
import json
from pathlib import Path
import unittest

import alchemy_fields as fields
import bitcoin
import sources


class AlchemyFields(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.raw, _ = sources.load_height(0)
        cls.block = bitcoin.parse_block(cls.raw, selected_mainnet_height=0)

    def project(self, field, height=0):
        return fields.extract(self.raw, height, field, self.block)

    def values(self, field, height=0):
        return [row["value"] for row in self.project(field, height)]

    def test_decoded_block(self):
        decoded = json.loads(self.values("decoded_block")[0])
        self.assertEqual(decoded["height"], 0)
        self.assertEqual(decoded["transaction_count"], len(decoded["transactions"]))
        tx = decoded["transactions"][0]
        self.assertEqual(tx["inputs"][0]["witness"], [])
        self.assertEqual(tx["outputs"][0]["value_sats"], 5000000000)
        self.assertEqual(tx["txid"], decoded["header"]["merkle_root"])

    def test_stored_and_derived_bottles_are_independent(self):
        def bottle(key):
            return json.loads(self.values(key)[0])
        stored = bottle("stored_block")
        self.assertEqual(list(stored), ["header", "transaction_count", "transactions"])
        self.assertEqual(list(stored["header"]), ["version", "previous_hash", "merkle_root",
                                                 "timestamp", "bits", "nonce"])
        self.assertEqual(stored["header"], bottle("decoded_header"))
        self.assertEqual(stored["transactions"], [bottle("decoded_tx")])
        tx = stored["transactions"][0]
        self.assertEqual(tx["inputs"], [bottle("decoded_input")])
        self.assertEqual(tx["outputs"], [bottle("decoded_output")])
        for absent in ("txid", "offset", "witness", "height", "block_hash", "coinbase"):
            self.assertNotIn('"' + absent + '"', json.dumps(stored))
        self.assertEqual(bottle("derived_block"),
                         dict(block_hash=self.block.header["block_hash"], block_weight=1140,
                              block_size=285, height=0, difficulty_period=0, halving_era=0,
                              subsidy_sats=5_000_000_000))
        self.assertEqual([json.loads(v)["opcode"] for v in self.values("decoded_input_script")],
                         [4, 1, 69])
        self.assertEqual(json.loads(self.values("decoded_output_script")[1]), {"opcode": 172})
        self.assertEqual(self.values("decoded_witness"), [])
        self.assertEqual(self.values("decoded_witness_script"), [])
        self.assertEqual(self.values("stored_block", None), self.values("stored_block"))
        with self.assertRaisesRegex(ValueError, "anchored"):
            self.values("derived_block", None)

    def test_shelf_matches_runtime(self):
        js = Path(__file__).resolve().parents[1] / "ui/shell/alchemy-fields.js"
        self.assertEqual(js.read_text(encoding="utf-8"), fields.browser_catalogue())
        for spec in fields.catalogue():
            with self.subTest(field=spec["id"]):
                level, kind = fields.field_info(spec["id"])
                self.assertEqual(level, spec["level"])
                self.assertEqual(spec.get("parent"), fields.field_parent(spec["id"]))
                for row in self.project(spec["id"]):
                    self.assertEqual(row["block_hash"], self.block.header["block_hash"])
                    self.assertEqual(row["height"], 0)
                    if level != "block":
                        self.assertEqual(row["txid"], self.block.header["merkle_root"])
                        self.assertTrue(row["coinbase"])
                    data_type = {"int": int, "uint": int, "bool": bool, "hash256": str, "bytes": str, "text": str}[kind]
                    self.assertIs(type(row["value"]), data_type)
        with self.assertRaisesRegex(ValueError, "Unknown Alchemy field"):
            self.project("unknown")

    def test_mainnet_context(self):
        self.assertEqual(self.values("difficulty_period", 2015), [0])
        self.assertEqual(self.values("difficulty_period", 2016), [1])
        self.assertEqual(self.values("halving_era", 839999), [3])
        self.assertEqual(self.values("halving_era", 840000), [4])
        self.assertEqual(self.values("subsidy_sats", 840000), [312500000])
        self.assertEqual(self.values("subsidy_sats", 210000 * 64), [0])
        with self.assertRaisesRegex(ValueError, "anchored"):
            self.values("height", None)

    def test_genesis_wire_and_tokens(self):
        self.assertEqual(fields.extract(self.raw, 0, "value_sats"), self.project("value_sats"))
        self.assertEqual(self.values("value_sats"), [5000000000])
        self.assertEqual(self.values("header_bytes"), [self.raw[:80].hex()])
        self.assertEqual(self.values("tx_bytes"), [self.raw[81:].hex()])
        self.assertEqual(self.values("tx_stripped_bytes"), self.values("tx_bytes"))
        self.assertEqual(self.values("input_opcode"), [4, 1, 69])
        self.assertEqual(self.values("output_opcode"), [65, 172])
        self.assertEqual(self.values("output_token_length"), [66, 1])
        self.assertEqual(self.values("output_push"), [self.block.outputs[0]["script_pubkey"][2:-2]])
        self.assertEqual(self.values("witness_count"), [0])
        for field in ("marker", "flag", "witness_stack", "witness_item", "witness_opcode"):
            self.assertEqual(self.project(field), [])

    def test_wire_spans_use_original_serialization(self):
        specs = {s["id"]: s for s in fields.catalogue()}
        for field in ("block_hash", "height", "txid", "subsidy_sats", "tx_stripped_bytes"):
            self.assertNotIn("sourceBytes", specs[field])
            self.assertNotIn("sourceOffset", specs[field])
        for field, (start, end) in {
                "decoded_header": (0, 80), "nonce": (76, 80), "merkle_root": (36, 68),
                "transaction_count": (80, 81), "tx_version": (81, 85), "input_count": (85, 86),
                "input_script_length": (122, 123), "script_sig": (123, 200),
                "output_count": (204, 205), "value_sats": (205, 213),
                "output_script_length": (213, 214), "locktime": (281, 285)}.items():
            with self.subTest(field=field):
                data, offset = specs[field]["sourceBytes"], specs[field]["sourceOffset"]
                self.assertTrue(specs[data]["hidden"])
                self.assertEqual(specs[data]["type"], "hex")
                self.assertEqual(specs[offset]["type"], "number")
                self.assertEqual(self.values(data), [self.raw[start:end].hex()])
                self.assertEqual(self.values(offset), [start])
        self.assertEqual(self.values("source_offset_witness_count"), [])
        self.assertEqual(self.values("source_offset_input_push"), [124, 129, 131])
        self.assertEqual(self.values("source_bytes_input_push"), self.values("input_push"))
        with self.assertRaisesRegex(ValueError, "Unknown Alchemy field"):
            self.project("source_bytes_height")

    def test_push_prefix_and_length_spans(self):
        from types import SimpleNamespace
        # Empty, direct, PUSHDATA1/2/4, non-push, truncated push.
        script = "0002abcd4c01ff4d020034124e01000000feac4c"
        raw = bytes.fromhex("1122" + script)
        block = SimpleNamespace(header={"block_hash":"00"*32},
                                transactions=[dict(tx_index=0, txid="11"*32, coinbase=False)],
                                outputs=[dict(tx_index=0, output_index=2, script_offset=2, script_pubkey=script)])
        def read(key):
            rows = fields.extract(raw, 0, key, block)
            self.assertEqual([r["token_index"] for r in rows], list(range(5)))
            return [r["value"] for r in rows]
        self.assertEqual(read("output_push"), ["", "abcd", "ff", "3412", "fe"])
        self.assertEqual(read("output_push_length"), [0, 2, 1, 2, 1])
        self.assertEqual(read("output_push_prefix"), ["", "", "01", "0200", "01000000"])
        self.assertEqual(read("source_bytes_output_push_length"), ["00", "02", "01", "0200", "01000000"])
        self.assertEqual(read("source_bytes_output_push_prefix"), read("output_push_prefix"))
        self.assertEqual(read("source_offset_output_push_length"), [2, 3, 7, 10, 15])
        self.assertEqual(read("source_offset_output_push_prefix"), [3, 4, 7, 10, 15])

    def test_malformed_push_is_one_terminal_token(self):
        self.assertEqual(list(fields._tokens(bytes.fromhex("01514c"))),
                         [(1, b"\x51", 0, 2, False), (76, None, 2, 3, True)])
        self.assertEqual(list(fields._tokens(bytes.fromhex("044252"))),
                         [(4, None, 0, 3, True)])
        self.assertEqual(list(fields._tokens(b"\x00")), [(0, b"", 0, 1, False)])

    @unittest.skipUnless((sources.FIXTURES / "908657.raw").exists(), "pinned modern block not imported")
    def test_modern_witness_preserves_positions_and_bytes(self):
        raw, _ = sources.load_height(908657)
        block = bitcoin.parse_block(raw, selected_mainnet_height=908657)

        def rows(field):
            return fields.extract(raw, 908657, field, block)

        self.assertEqual(len(rows("witness_item")), 13030)
        decoded = json.loads(rows("stored_block")[0]["value"])
        self.assertEqual(decoded["transaction_count"], len(block.transactions))
        stacks_from_tx = [i["witness"] for tx in decoded["transactions"] if "marker" in tx
                          for i in tx["inputs"]]
        self.assertEqual(sum(not s for s in stacks_from_tx), 41)
        self.assertEqual([item for stack in stacks_from_tx for item in stack],
                         [json.loads(r["value"]) for r in rows("decoded_witness")])
        self.assertEqual([r["data"] for stack in stacks_from_tx for r in stack],
                         [item["data"] for item in block.witness])
        self.assertEqual([json.loads(r["value"]) for r in rows("decoded_tx")],
                         decoded["transactions"])
        for tx, stripped in zip(block.transactions, rows("tx_stripped_bytes"), strict=True):
            wire = bytes.fromhex(stripped["value"])
            self.assertEqual(len(wire), tx["stripped_size"])
            self.assertEqual(bitcoin.display_hash(bitcoin.hash256(wire)), tx["txid"])
        self.assertEqual(len(rows("witness_count")), len(block.inputs))
        stacks = rows("witness_stack")
        self.assertEqual(sum(r["value"] == "00" for r in stacks), 41)
        self.assertEqual(sum(r["value"] for r in rows("witness_count")), len(block.witness))
        self.assertEqual(len(stacks), sum(tx["input_count"] for tx in block.transactions if tx["has_witness"]))
        joined = bytes.fromhex("".join(row["value"] for row in stacks))
        expected = b"".join(raw[tx["offset"] + tx["stripped_size"] - 2:tx["offset"] + tx["length"] - 4]
                            for tx in block.transactions if tx["has_witness"])
        self.assertEqual(joined, expected)
        for field in ("input_count", "output_count", "transaction_count", "witness_data_length",
                      "input_script_length", "output_script_length"):
            projected = rows(field)
            spans = zip(rows("source_offset_" + field), rows("source_bytes_" + field), projected, strict=True)
            for offset, data, original in spans:
                start = offset["value"]
                cursor = bitcoin.Cursor(raw)
                cursor.pos = start
                self.assertEqual(cursor.compact_size(), original["value"])
                self.assertEqual(data["value"], raw[start:cursor.pos].hex())
        for field in ("witness_stack", "witness_item", "witness_push", "script_pubkey", "script_sig"):
            for offset, data, original in zip(rows("source_offset_" + field), rows("source_bytes_" + field),
                                              rows(field), strict=True):
                self.assertEqual(data, original)
                start = offset.pop("value")
                self.assertEqual(offset, {k: v for k, v in data.items() if k != "value"})
                self.assertEqual(data["value"], raw[start:start+len(data["value"])//2].hex())
        witness = rows("witness_push")[0]
        self.assertEqual(tuple(witness[k] for k in ("tx_index", "input_index", "item_index", "token_index")),
                         (163, 0, 1, 0))
        self.assertEqual(witness["value"], "f68a01")
        self.assertFalse(any("script_candidate" in item for item in block.witness))
        for parent in ("input", "output", "witness"):
            offsets = rows(parent + "_token_offset")
            lengths = rows(parent + "_token_length")
            tokens = rows(parent + "_token_bytes")
            self.assertTrue(tokens)
            for offset, length, token in zip(offsets, lengths, tokens, strict=True):
                start = offset["value"]
                self.assertEqual(raw[start:start + length["value"]].hex(), token["value"])


if __name__ == "__main__":
    unittest.main()

