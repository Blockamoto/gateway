from hashlib import sha256
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import bitcoin
import sources
from engine import Engine
from recipe_api import RecipeAPI

HERE = Path(__file__).resolve().parent


class WireTests(unittest.TestCase):
    def test_block_fields_keep_whole_block_and_header_coordinates(self):
        with tempfile.TemporaryDirectory() as temp:
            api = RecipeAPI(temp)
            source = {"mode":"range", "start":0, "end":1}
            recipe = "blocks\nblock_fields"
            _, plan, _ = api.handle("POST", "/api/validate", {"recipe":recipe, "source":source})
            result = api.engine.run(recipe, source, track_positions=True)
            self.assertEqual(plan["kind"], "blocks")
            self.assertEqual({f["name"]:f["type"] for f in plan["schema"]}, result.schema)
            self.assertEqual(result.positions, [{}, {}])
            self.assertEqual(result.metrics["header_reads"], 2)
            self.assertEqual(result.metrics["blocks_decoded"], 0)
            for height, row in enumerate(result.rows):
                raw, _ = sources.load_height(height)
                self.assertEqual(row, {**bitcoin.header_row(raw), "raw":raw.hex(), "length":len(raw),
                                       "header_offset":0, "header_length":80, "transaction_count":1,
                                       "count_offset":80, "count_length":1})
            txs = api.engine.run(recipe + "\nwhere transaction_count 1\ntransactions\nselect txid",
                                 source, track_positions=True)
            self.assertEqual(txs.positions, [{"tx_index":0}, {"tx_index":0}])
            self.assertEqual([r["txid"] for r in txs.rows], [r["merkle_root"] for r in result.rows])

    def test_block_fields_require_raw_and_canonical_count(self):
        raw, _ = sources.load_height(0)
        with tempfile.TemporaryDirectory() as temp:
            engine = Engine(temp)
            recipe = "blocks\nblock_fields"
            source = {"mode":"paste", "hex":raw[:80].hex() + "fdfd00"}
            result = engine.run(recipe + "\nselect block_hash length transaction_count count_length", source)
            self.assertEqual(result.rows, [{"block_hash":bitcoin.header_row(raw)["block_hash"], "length":83,
                                            "transaction_count":253, "count_length":3}])
            self.assertIsNone(result.anchors[0]["block_hash"])
            for suffix in ("", "fd", "fd0100"):
                with self.subTest(suffix=suffix), self.assertRaises(bitcoin.DecodeError):
                    engine.run(recipe, {"mode":"paste", "hex":raw[:80].hex() + suffix})
            for tail in ("headers\nblock_fields", "select length\nblock_fields", "block_fields extra",
                         "compactsize raw 80 as transaction_count\nblock_fields"):
                with self.subTest(tail=tail), self.assertRaises(ValueError):
                    engine.plan("blocks\n" + tail, source)

    def test_witness_commitment_activation_uses_selected_height(self):
        raw, _ = sources.load_height(0)
        block = bitcoin.parse_block(raw)
        block.outputs[0]["script_pubkey"] = "6a24aa21a9ed" + "00" * 32
        self.assertFalse(bitcoin.check_witness_commitment(block, [], 481823))
        for height in (None, -1, False, 481824):
            with self.subTest(height=height), self.assertRaisesRegex(bitcoin.DecodeError, "reserved value"):
                bitcoin.check_witness_commitment(block, [], height)
        # A nonempty witness stack leaves the original, stripped coinbase txid intact.
        with_witness = raw[:85] + b"\x00\x01" + raw[85:-4] + b"\x01\x01\x01" + raw[-4:]
        with self.assertRaisesRegex(bitcoin.DecodeError, "before mainnet SegWit activation"):
            bitcoin.parse_block(with_witness, selected_mainnet_height=481823)

    def test_projected_and_saved_raw_rows_recover_height_only_from_matching_anchors(self):
        raw, _ = sources.load_height(0)
        with tempfile.TemporaryDirectory() as temp:
            engine = Engine(temp)
            block = engine.run("blocks\nselect raw", {"mode": "single", "height": 0})
            engine.save(block, "raw projection")
            with patch.object(bitcoin, "parse_block", wraps=bitcoin.parse_block) as parse:
                engine.run(f"saved {block.id}\ntransactions", {"mode": "saved"})
                self.assertEqual(parse.call_args.kwargs["selected_mainnet_height"], 0)
                engine.run("blocks\ntransactions", {"mode": "paste", "hex": raw.hex()})
                self.assertIsNone(parse.call_args.kwargs["selected_mainnet_height"])

    def test_legacy_block_identities_and_coordinates(self):
        genesis, _ = sources.load_height(0)
        one, _ = sources.load_height(1)
        genesis_hash = bitcoin.header_row(genesis[:80])["block_hash"]
        self.assertEqual(bitcoin.header_row(one)["previous_hash"], genesis_hash)
        for raw, txid in [
            (genesis, "4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b"),
            (one, "0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098"),
        ]:
            b = bitcoin.parse_block(raw)
            tx, = b.transactions
            vin, = b.inputs
            vout, = b.outputs
            self.assertEqual((tx["txid"], tx["wtxid"], b.header["merkle_root"]), (txid,) * 3)
            self.assertEqual((tx["offset"], tx["length"]), (81, len(raw) - 81))
            self.assertEqual(vin["prev_txid"], "00" * 32)
            self.assertEqual(vin["prev_vout"], 0xffffffff)
            self.assertEqual(vout["value_sats"], 5_000_000_000)
            self.assertTrue(tx["coinbase"])
            self.assertEqual(b.witness, [])
            self.assertFalse(b.checks["witness_commitment"])
            for row, key in [(vin, "script_sig"), (vout, "script_pubkey")]:
                start = row["script_offset"]
                self.assertEqual(raw[start:start + row["script_length"]].hex(), row[key])

    def test_canonical_compact_sizes_and_read_bounds(self):
        for data, expected in [(b"\xfc", 252), (b"\xfd\xfd\x00", 253),
                               (b"\xfe\x00\x00\x01\x00", 65536),
                               (b"\xff" + (1 << 32).to_bytes(8, "little"), 1 << 32)]:
            self.assertEqual(bitcoin.Cursor(data).compact_size(), expected)
        for data in (b"", b"\xfd", b"\xfd\x00\x00", b"\xfe\xff\xff\x00\x00", b"\xff" + bytes(8)):
            with self.subTest(data=data), self.assertRaises(bitcoin.DecodeError):
                bitcoin.Cursor(data).compact_size()
        c = bitcoin.Cursor(b"\x02\x00\x00")
        c.row_budget = 1
        with self.assertRaisesRegex(bitcoin.DecodeError, "budget"):
            c.vector_count("items", 1)

    def test_invalid_local_integrity_and_framing(self):
        raw, _ = sources.load_height(0)
        amount = bitcoin.parse_block(raw).outputs[0]["offset"]
        changed = bytearray(raw)
        changed[amount] ^= 1
        with self.assertRaisesRegex(bitcoin.DecodeError, "Merkle"):
            bitcoin.parse_block(bytes(changed))
        for flags in (bytes(4), bytes.fromhex("ffff801d"), bytes.fromhex("ffff0021")):
            with self.assertRaisesRegex(bitcoin.DecodeError, "proof-of-work"):
                bitcoin.parse_block(raw[:72] + flags + raw[76:])
        for data in (raw[:79], raw[:-1], raw + b"\x00", raw[:80] + b"\xfd\x01\x00" + raw[81:],
                     raw[:80] + b"\x00", raw[:80] + b"\xff" * 9):
            with self.subTest(size=len(data)), self.assertRaises(bitcoin.DecodeError):
                bitcoin.parse_block(data)

    def test_merkle_odd_duplication_and_mutation(self):
        leaves = [sha256(bytes([n])).digest() for n in range(3)]
        normal = bitcoin.merkle_root(leaves, reject_mutated=True)
        self.assertEqual(normal, bitcoin.merkle_root(leaves + leaves[-1:]))
        with self.assertRaisesRegex(bitcoin.DecodeError, "mutated"):
            bitcoin.merkle_root(leaves + leaves[-1:], reject_mutated=True)

    @unittest.skipUnless((sources.FIXTURES / "908657.raw").exists(), "modern block requires pinned local import")
    def test_modern_identities_witness_and_unmodified_coordinates(self):
        raw, _ = sources.load_height(908657)
        b = bitcoin.parse_block(raw)
        self.assertTrue(b.checks["witness_commitment"])
        self.assertEqual(b.checks["weight"], 3_993_652)
        self.assertEqual(tuple(map(len, (b.transactions, b.inputs, b.outputs, b.witness))), (3113, 7697, 9571, 13030))
        tx = b.transactions[2201]
        self.assertEqual(tx["txid"], "466756833f52c39fc5d4ec239180be003d85caf33f86971a6bec9082c5a478aa")
        self.assertEqual(tx["wtxid"], "a652f96a0b00228f2ce1ac535465058ce17c4c8d2f848957a330d9a25fe810bf")
        end = 83
        for tx in b.transactions:
            self.assertEqual(tx["offset"], end)
            end += tx["length"]
            serialized = raw[tx["offset"]:end]
            self.assertEqual(sha256(sha256(serialized).digest()).digest()[::-1].hex(), tx["wtxid"])
        self.assertEqual(end, len(raw))
        for item in b.witness:
            start = item["data_offset"]
            self.assertEqual(raw[start:start + item["data_length"]].hex(), item["data"])
            self.assertEqual(item["offset"] + item["length"], start + item["data_length"])
            self.assertEqual(item["txid"], b.transactions[item["tx_index"]]["txid"])
        changed = bytearray(raw)
        changed[b.witness[-1]["data_offset"]] ^= 1
        with self.assertRaisesRegex(bitcoin.DecodeError, "witness commitment"):
            bitcoin.parse_block(bytes(changed))


class SourceTests(unittest.TestCase):
    def test_source_identity_and_paste_boundary(self):
        expected = [0, 1, 908657] if (sources.FIXTURES/"908657.raw").is_file() else [0, 1]
        self.assertEqual([r["height"] for r in sources.catalog()], expected)
        raw, retained = sources.load_height(1)
        paste, unanchored = sources.load_paste(raw.hex())
        self.assertEqual(raw, paste)
        self.assertEqual(retained["sha256"], unanchored["sha256"])
        self.assertIsNone(unanchored["height"])
        self.assertIsNone(unanchored["block_hash"])
        self.assertIsNone(unanchored["snapshot"])
        sources.check_anchor(unanchored)
        sources.check_anchor(retained)
        for update in ({"height": 1}, {"network": "mainnet"}, {"evidence": "selected-header-snapshot"},
                       {"size": True}, {"sha256": "abc"}, {"snapshot": retained["snapshot"]}):
            with self.assertRaises(sources.EvidenceError):
                sources.check_anchor({**unanchored, **update})
        for update in ({"hash": "00"}, {"height": 0}, {"size": 1}, {"height": False},
                       {"snapshot": "00" * 32}, {"block_hash": "00" * 32}):
            with self.assertRaises(sources.EvidenceError):
                sources.check_anchor({**retained, **update})
        for data in ("zz", "a", "", 123):
            with self.assertRaises(sources.EvidenceError):
                sources.load_paste(data)
        with self.assertRaisesRegex(sources.EvidenceError, "outside"):
            sources.load_height(2)

    def test_independent_manifest_receipt_and_raw_checks(self):
        _, anchor = sources.load_height(1)
        original = sources.FIXTURES
        with tempfile.TemporaryDirectory(dir=HERE) as temp:
            fx = Path(temp)
            for name in ("selected-headers.json", "validated-header-receipt.json"):
                (fx / name).write_bytes((original / name).read_bytes())
            with patch.object(sources, "FIXTURES", fx):
                sources.check_anchor(anchor)  # Pin replay does not need a raw source.
                with self.assertRaises(sources.EvidenceError):
                    sources.load_height(1)
                (fx / "1.raw").write_bytes(bytes(anchor["size"]))
                with self.assertRaisesRegex(sources.EvidenceError, "SHA-256"):
                    sources.load_height(1)
                (fx / "validated-header-receipt.json").write_bytes(b"{}")
                with self.assertRaisesRegex(sources.EvidenceError, "receipt"):
                    sources.check_anchor(anchor)
                (fx / "selected-headers.json").write_bytes(b"{}")
                with self.assertRaisesRegex(sources.EvidenceError, "manifest"):
                    sources.check_anchor(anchor)


if __name__ == "__main__":
    unittest.main()
