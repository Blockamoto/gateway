"""Typed text transforms and executable expectations attached to the tutorial browser."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from engine import Engine
from recipe_api import page

ROOT = Path(__file__).resolve().parent


def disposable_profile():
    base = ROOT / ".local"
    base.mkdir(exist_ok=True)
    return TemporaryDirectory(dir=base)


class TextTransformTests(unittest.TestCase):
    def setUp(self):
        self.profile = disposable_profile()
        self.addCleanup(self.profile.cleanup)
        self.engine = Engine(Path(self.profile.name))

    def test_strict_utf8_on_arbitrary_bytes_and_saved_results(self):
        text = "\ufeffA\0é\n水😀e\u0301"
        raw = text.encode("utf-8").hex()
        source = {"mode":"paste", "hex":raw}
        recipe = "blocks\nutf8 raw as label\nselect raw label"
        self.assertEqual(self.engine.plan(recipe, source)[-1][-1], {"raw":"bytes", "label":"text"})
        result = self.engine.run(recipe, source)
        self.assertEqual(result.rows, [{"raw":raw, "label":text}])
        self.assertEqual(result.metrics["blocks_decoded"], 0)
        self.engine.save(result, "Unicode")
        replay = self.engine.run(f"saved {result.id}\nselect label", {"mode":"saved"})
        self.assertEqual(replay.rows, [{"label":text}])
        self.assertEqual(replay.schema, {"label":"text"})
        self.assertEqual(replay.anchors, result.anchors)
        self.assertEqual(self.engine.run("blocks\nslice raw 0 0 as empty\nutf8 empty as label",
                                         source).rows[0]["label"], "")

    def test_invalid_sequences_fail_at_start_of_ill_formed_sequence(self):
        for suffix in ("ff", "c080", "eda080", "e282", "f4908080", "80"):
            with self.subTest(suffix=suffix), self.assertRaisesRegex(
                    ValueError, "Line 2, row 1: invalid UTF-8 in raw at byte offset 2"):
                self.engine.run("blocks\nutf8 raw as label", {"mode":"paste", "hex":"6869"+suffix})
        self.assertEqual(self.engine.producers(), [])

    def test_later_malformed_row_rejects_the_run(self):
        source = {"mode":"range","start":0,"end":1}
        # At byte 5 the two retained blocks carry 00 and e2 respectively.
        recipe = "blocks\nslice raw 5 1 as part\nutf8 part as label"
        with self.assertRaisesRegex(ValueError, "Line 3, row 2: invalid UTF-8 in part at byte offset 0"):
            self.engine.run(recipe, source)
        self.assertEqual(self.engine.producers(), [])

    def test_type_and_alias_rules(self):
        for command in ("utf8 block_hash as label", "utf8 raw as raw", "utf8 raw as Upper",
                        "utf8 raw label", "utf8 raw as label\nutf8 label as other"):
            with self.subTest(command=command), self.assertRaises(ValueError):
                self.engine.plan("blocks\n"+command, {"mode":"paste","hex":"61"})
        self.assertEqual(self.engine.run("blocks\nutf8 raw as t\nwhere t 世界\nselect t",
                                         {"mode":"paste","hex":"e4b896e7958c"}).rows,[{"t":"世界"}])

    def test_long_text_preview_and_export(self):
        text = "é"*260
        result = self.engine.run("blocks\nutf8 raw as label", {"mode":"paste","hex":text.encode().hex()})
        brief = page(result,0)["rows"][0]
        self.assertTrue(brief["raw"].endswith("520 bytes total)"))
        self.assertTrue(brief["label"].endswith("260 characters total)"))
        self.assertEqual(result.rows[0]["label"], text)


class CBORTransformTests(unittest.TestCase):
    def test_typed_tree_round_trip(self):
        raw = "a301200161780082f7d8184100"
        with disposable_profile() as profile:
            engine = Engine(Path(profile))
            source = {"mode":"paste","hex":raw}
            recipe = "blocks\ncbor raw as metadata\nselect raw metadata"
            expected = {"type":"map","entries":[
                {"key":{"type":"integer","value":"1"},"value":{"type":"integer","value":"-1"}},
                {"key":{"type":"integer","value":"1"},"value":{"type":"text","value":"x"}},
                {"key":{"type":"integer","value":"0"},"value":{"type":"array","items":[
                    {"type":"undefined"},{"type":"tag","tag":"24","value":{"type":"bytes","hex":"00"}}]}}
            ]}
            self.assertEqual(engine.plan(recipe,source)[-1][-1],{"raw":"bytes","metadata":"cbor"})
            result = engine.run(recipe,source)
            self.assertEqual(result.rows,[{"raw":raw,"metadata":expected}])
            self.assertEqual(page(result,0)["rows"],result.rows)
            engine.save(result,"CBOR sample")
            replay = Engine(Path(profile)).run(f"saved {result.id}\nselect metadata",{"mode":"saved"})
            self.assertEqual(replay.rows,[{"metadata":expected}])
            self.assertEqual(replay.metrics["blocks_decoded"],0)
            self.assertEqual(replay.anchors,result.anchors)

    def test_invalid_item_and_schema(self):
        with disposable_profile() as profile:
            engine = Engine(Path(profile))
            source = {"mode":"paste","hex":"8201"}
            engine.plan("blocks\ncbor raw as metadata",source)
            with self.assertRaisesRegex(ValueError,"Line 2, row 1, field raw:"):
                engine.run("blocks\ncbor raw as metadata",source)
            self.assertEqual(engine.producers(),[])
            for tail in ("cbor raw as raw","cbor length as metadata","cbor raw as items\nwhere items x",
                         "cbor raw as items\nutf8 items as text"):
                with self.subTest(tail=tail), self.assertRaises(ValueError):
                    engine.plan("blocks\n"+tail,source)


class TutorialExamples(unittest.TestCase):
    def test_catalog_observations(self):
        with disposable_profile() as profile:
            engine = Engine(Path(profile))
            for name in ("core","advanced"):
                lessons = json.loads((ROOT/"tutorials"/f"{name}.json").read_text(encoding="utf-8"))
                self.assertTrue(lessons)
                for lesson in lessons:
                    with self.subTest(title=lesson["title"]):
                        source = lesson["source"]
                        if source.get("height") == 908657 and not (ROOT/"fixtures/908657.raw").is_file():
                            self.skipTest("import retained block 908657 to verify this example")
                        recipe = lesson["recipe"]
                        engine.plan(recipe,source)
                        result = engine.run(recipe,source)
                        expected = lesson["expect"]
                        self.assertEqual(len(result.rows),expected["count"])
                        for key,value in expected.get("first",{}).items():
                            self.assertEqual(result.rows[0][key],value)


if __name__ == "__main__":
    unittest.main()
