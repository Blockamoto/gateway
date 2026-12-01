import json
import unittest
from unittest.mock import patch

import cbor_reader as cbor


def read_hex(source):
    return cbor.decode_cbor(bytes.fromhex(source))


class CBORReaderTests(unittest.TestCase):
    def test_integer_encodings_and_tags(self):
        for wire, expected in [
            ("00", "0"), ("1801", "1"), ("190100", "256"), ("1a00010000", "65536"),
            ("1bffffffffffffffff", "18446744073709551615"), ("20", "-1"),
            ("3bffffffffffffffff", "-18446744073709551616"),
        ]:
            with self.subTest(wire=wire):
                self.assertEqual(read_hex(wire), {"type": "integer", "value": expected})
        # Preserve tag 2 as typed data even though it can denote a bignum.
        self.assertEqual(read_hex("dbffffffffffffffff c2 420100"), {
            "type": "tag", "tag": "18446744073709551615",
            "value": {"type": "tag", "tag": "2", "value": {"type": "bytes", "hex": "0100"}},
        })

    def test_ordered_map_with_duplicate_and_compound_keys(self):
        pairs = read_hex("a5 00 6161 1800 6162 4130 00 6130 01 8100 f6")["entries"]
        self.assertEqual(pairs, [
            {"key": {"type": "integer", "value": "0"}, "value": {"type": "text", "value": "a"}},
            {"key": {"type": "integer", "value": "0"}, "value": {"type": "text", "value": "b"}},
            {"key": {"type": "bytes", "hex": "30"}, "value": {"type": "integer", "value": "0"}},
            {"key": {"type": "text", "value": "0"}, "value": {"type": "integer", "value": "1"}},
            {"key": {"type": "array", "items": [{"type": "integer", "value": "0"}]},
             "value": {"type": "null"}},
        ])

    def test_indefinite_containers_and_string_chunks(self):
        expected = read_hex("82 a1 63616263 4300ff01 80")
        actual = read_hex("9f bf 7f 6161 60 626263 ff 5f 4100 40 42ff01 ff ff 9fff ff")
        self.assertEqual(actual, expected)
        self.assertEqual(read_hex("7f 63e282ac 64f09f8c8d ff"), {"type": "text", "value": "€🌍"})
        for indefinite, definite in [("5fff", "40"), ("7fff", "60"), ("9fff", "80"), ("bfff", "a0")]:
            self.assertEqual(read_hex(indefinite), read_hex(definite))

    def test_simple_values_and_floats_are_json_safe(self):
        items = read_hex("88 e0 f3 f4 f5 f6 f7 f820 f8ff")["items"]
        self.assertEqual(items, [
            {"type": "simple", "value": 0}, {"type": "simple", "value": 19},
            {"type": "boolean", "value": False}, {"type": "boolean", "value": True},
            {"type": "null"}, {"type": "undefined"},
            {"type": "simple", "value": 32}, {"type": "simple", "value": 255},
        ])
        for wire, value, bits in [
            ("f90001", "5.960464477539063e-08", 16), ("f98000", "-0.0", 16),
            ("fa3fc00000", "1.5", 32), ("fb3ff0000000000001", "1.0000000000000002", 64),
            ("f97c00", "Infinity", 16), ("f9fc00", "-Infinity", 16),
            ("f97d42", "NaN", 16), ("fbfff0000000000001", "NaN", 64),
        ]:
            with self.subTest(wire=wire):
                node = read_hex(wire)
                self.assertEqual(node, {"type": "float", "value": value, "bits": bits, "hex": wire[2:]})
                self.assertEqual(json.loads(json.dumps(node, allow_nan=False)), node)

    def test_malformed_inputs(self):
        for wire in [
            "", "1c", "1d", "1e", "1f", "3f", "df", "ff", "fc", "fd", "fe",
            "f800", "f817", "f81f", "00 01", "81 ff", "a1 00 ff", "bf 01 ff",
            "5f 61 61 ff", "7f 40 ff", "5f 5f ff ff", "7f 7f ff ff",
            "61 ff", "63 eda080", "7f 61c2 61a2 ff",
        ]:
            with self.subTest(wire=wire), self.assertRaises(cbor.CBORDecodeError) as caught:
                read_hex(wire)
            self.assertNotIsInstance(caught.exception, cbor.CBORLimitError)

    def test_truncation_at_each_byte(self):
        # One map with a tag, half float, definite bytes and indefinite text.
        wire = bytes.fromhex("bf 1bffffffffffffffff d818 f91eaf 4200ff 7f 62c3a9 ff ff")
        self.assertEqual(cbor.decode_cbor(wire)["type"], "map")
        for n in range(len(wire)):
            with self.subTest(prefix=n), self.assertRaises(cbor.CBORDecodeError) as caught:
                cbor.decode_cbor(wire[:n])
            self.assertNotIsInstance(caught.exception, cbor.CBORLimitError)
        with self.assertRaisesRegex(cbor.CBORDecodeError, "truncated"):
            read_hex("5bffffffffffffffff")

    def test_individual_limits_are_inclusive(self):
        with patch.object(cbor, "MAX_INPUT_BYTES", 2):
            self.assertEqual(read_hex("4100")["hex"], "00")
            with self.assertRaises(cbor.CBORLimitError):
                read_hex("420000")
        cbor.decode_cbor(b"\xc0" * cbor.MAX_DEPTH + b"\x00")
        with self.assertRaisesRegex(cbor.CBORLimitError, "depth"):
            cbor.decode_cbor(b"\xc0" * (cbor.MAX_DEPTH + 1) + b"\x00")
        with patch.object(cbor, "MAX_CONTAINER_ITEMS", 2):
            for wire in ["820001", "9f0001ff", "a200000101", "bf00000101ff"]:
                read_hex(wire)
            for wire in ["83000102", "9f000102ff", "a3000001010202", "bf000001010202ff",
                         "9bffffffffffffffff"]:
                with self.subTest(wire=wire), self.assertRaisesRegex(cbor.CBORLimitError, "container"):
                    read_hex(wire)
        with patch.object(cbor, "MAX_NODES", 4):
            read_hex("a1008100")
            with self.assertRaisesRegex(cbor.CBORLimitError, "node"):
                read_hex("a100820000")
        with patch.object(cbor, "MAX_STRING_CHUNKS", 2):
            read_hex("7f6060ff")
            with self.assertRaisesRegex(cbor.CBORLimitError, "chunk"):
                read_hex("7f606060ff")

    def test_run_limits_cover_failed_decodes_and_chunks_across_calls(self):
        budget = cbor.CBORBudget()
        with patch.object(cbor, "MAX_RUN_NODES", 5):
            cbor.decode_cbor(bytes.fromhex("5f4040ff"), budget=budget)
            self.assertEqual((budget.input_bytes, budget.nodes), (4, 3))
            with self.assertRaisesRegex(cbor.CBORDecodeError, "UTF-8"):
                cbor.decode_cbor(bytes.fromhex("61ff"), budget=budget)
            self.assertEqual((budget.input_bytes, budget.nodes), (6, 4))
            with self.assertRaisesRegex(cbor.CBORLimitError, "run node"):
                cbor.decode_cbor(bytes.fromhex("8100"), budget=budget)
            self.assertEqual((budget.input_bytes, budget.nodes), (8, 5))
        budget = cbor.CBORBudget()
        with patch.object(cbor, "MAX_RUN_BYTES", 3):
            cbor.decode_cbor(bytes.fromhex("4100"), budget=budget)
            cbor.decode_cbor(bytes.fromhex("00"), budget=budget)
            with self.assertRaisesRegex(cbor.CBORLimitError, "run input"):
                cbor.decode_cbor(bytes.fromhex("00"), budget=budget)
            self.assertEqual((budget.input_bytes, budget.nodes), (3, 2))


if __name__ == "__main__":
    unittest.main()
