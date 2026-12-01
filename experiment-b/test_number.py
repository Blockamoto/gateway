"""Grouped numbering over finite recipe rows."""
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import sources
from engine import Engine


class NumberTests(unittest.TestCase):
    def setUp(self):
        profile = TemporaryDirectory()
        self.addCleanup(profile.cleanup)
        self.engine = Engine(profile.name)

    def test_interleaved_groups_filter_and_saved_reuse(self):
        # Distinct payloads keep the original row positions visible. Their first
        # bytes identify the two groups, irrespective of the gaps between rows.
        raw = [b"A0", b"B1", b"A2", b"A3", b"B4"]
        with patch.object(sources, "load_height", side_effect=lambda i: sources.load_paste(raw[i].hex())):
            producer = self.engine.run("blocks\nslice raw 0 1 as tag\nhash256 tag as txid\nselect raw txid",
                                       {"mode": "range", "start": 0, "end": 4})
        self.engine.save(producer, "Groups before numbering")
        path = Path(self.engine.profile, producer.id + ".json")
        original = path.read_bytes()
        source = {"mode": "saved"}
        for start in (0, 1):
            with self.subTest(start=start):
                recipe = f"saved {producer.id}\nnumber by txid from {start} as i"
                numbered = self.engine.run(recipe, source)
                self.assertEqual(list(numbered.schema.items()),
                                 [("raw", "bytes"), ("txid", "hash256"), ("i", "uint")])
                self.assertEqual(numbered.rows, [
                    {**row, "i": n + start} for row, n in zip(producer.rows, (0, 0, 1, 2, 1))
                ])
                self.engine.save(numbered, "Numbered rows")
                suffix = f"\nwhere i {start + 1}\nselect txid i"
                expected = [{"txid": producer.rows[i]["txid"], "i": start + 1} for i in (2, 4)]
                self.assertEqual(self.engine.run(recipe + suffix, source).rows, expected)
                reopened = Engine(self.engine.profile).run(f"saved {numbered.id}" + suffix, source)
                self.assertEqual(reopened.rows, expected)
                self.assertEqual(reopened.schema, {"txid": "hash256", "i": "uint"})
                self.assertEqual(reopened.metrics["blocks_decoded"], 0)
        self.assertEqual(path.read_bytes(), original)

    def test_scalar_keys_and_empty_results(self):
        source = {"mode": "paste", "hex": "61"}
        for prefix, key in (("blocks", "block_hash"), ("blocks", "raw"), ("blocks", "length"),
                            ("blocks\nutf8 raw as label", "label")):
            with self.subTest(key=key):
                result = self.engine.run(prefix + f"\nnumber by {key} from 1 as position", source)
                self.assertEqual(result.rows[0]["position"], 1)
        empty = self.engine.run("blocks\nwhere length 0\nnumber by raw from 0 as occurrence", source)
        self.assertEqual(empty.rows, [])
        self.assertEqual(empty.schema["occurrence"], "uint")
        genesis = {"mode": "single", "height": 0}
        for key in ("version", "coinbase", "txid"):
            with self.subTest(key=key):
                result = self.engine.run(f"blocks\ntransactions\nnumber by {key} from 0 as index", genesis)
                self.assertEqual(result.rows[0]["index"], 0)

    def test_planning_rejects_invalid_syntax_keys_and_output_names(self):
        for tail in ("number by raw as i", "number by raw from 2 as i", "number by raw from -1 as i",
                     "number by raw from 01 as i", "number by raw from +1 as i", "number by raw from 0.0 as i",
                     "number raw from 0 as i", "number by raw from 0", "number by raw from 0 as i extra",
                     "number by missing from 0 as i", "number by raw from 0 as raw",
                     "number by raw from 0 as 2nd", "select raw\nnumber by raw from 0 as length",
                     "transactions\nnumber by input_rows from 1 as i",
                     "cbor raw as tree\nnumber by tree from 1 as i", "order by raw from 0 as i"):
            with self.subTest(tail=tail), self.assertRaisesRegex(ValueError, "Line [23]"):
                self.engine.plan("blocks\n" + tail, {"mode": "paste", "hex": "61"})


if __name__ == "__main__":
    unittest.main()
