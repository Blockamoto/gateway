"""No protocol-specific parser is required to define a reader."""
import base64
import json
from types import SimpleNamespace
import unittest

import alchemy
import alchemy_ledger
import alchemy_structure


def instruction(**overrides):
    config = dict(name="Example", start=[{"op": 0}, {"op": 99}, {"push": "7879"}],
                  separator="", end=104, fields=[
                      {"tag": "01", "name": "label", "type": "utf8"},
                      {"tag": "02", "name": "number", "type": "uint"},
                      {"tag": "03", "name": "custom", "type": "hex"}])
    config.update(overrides)
    return ["structure", base64.urlsafe_b64encode(json.dumps(config).encode()).decode().rstrip("=")]


def plan(tail, **config):
    return alchemy.plan([["blocks"], ["ingredient", "decoded_witness_script"], instruction(**config)]
                        + [step.split() for step in tail.splitlines()])


def run(scripts, tail="collect matches", **config):
    witness = []
    for i, script in enumerate(scripts):
        for item, value in enumerate((script, "c0" + "00"*32, "50abcd")):
            witness.append(dict(tx_index=0, input_index=i, item_index=item, data=value, data_offset=80))
    block = SimpleNamespace(transactions=[dict(tx_index=0, txid="ad"*32, coinbase=False)],
                            witness=witness, header={"block_hash": "bb"*32})
    steps, definition = plan(tail, **config)
    return alchemy.run_block(steps, definition, b"", 42, block, None, dict(work=500000, out=100000, bytes=32000000))


START = "0063027879"


def inscription(body, media=b"text/plain"):
    def push(data):
        return (bytes([len(data)]) + data).hex()
    return "0063036f72640101" + push(media) + "00" + push(body[:2]) + push(body[2:]) + "68"


CLAIM = dict(pattern="{district}.bitmap", media="text/plain", media_field="label", max_height="district")
ORD = dict(start=[{"op": 0}, {"op": 99}, {"push": "6f7264"}], body_rule=CLAIM)


class StructureTests(unittest.TestCase):
    def test_declared_charset_or_exact_original_bytes(self):
        config = dict(ORD, body_rule=dict(CLAIM, charset="declared"))
        for width in (16, 32):
            for order, endian in (("little", "le"), ("big", "be")):
                text = "7.bitmap".encode(f"utf-{width}-{endian}")
                bom = (0xfeff).to_bytes(width//8, order)
                media = f'text/PLAIN; charset="UTF-{width}"'.encode()
                self.assertEqual(len(run([inscription(bom + text, media)], **config)), 1)
                self.assertEqual(run([inscription(text, media)], **config), [])
                self.assertEqual(run([inscription(bom + text, media)], **ORD), [])
                explicit = f"text/plain; charset=utf-{width}{endian}".encode()
                self.assertEqual(len(run([inscription(text, explicit)], **config)), 1)
                self.assertEqual(run([inscription(bom[::-1] + text, explicit)], **config), [])
        with self.assertRaisesRegex(ValueError, "Unresolved body charset"):
            run([inscription(b"7.bitmap", b"text/plain;charset=unknown")], **config)

    def test_reference_keeps_declared_parent_bytes_and_decodes_identity(self):
        parent = bytes(range(32)) + b"\x01\x02"
        script = START + "0103" + (bytes([len(parent)]) + parent).hex() + "68"
        row = json.loads(run([script], fields=[dict(tag="03", name="parent", type="ref")])[0]["value"])
        self.assertEqual(row["parent"], bytes(range(32))[::-1].hex() + "i513")
        self.assertEqual(row["pairs"], [{"tag":"03", "value":parent.hex()}])

    def test_commit_matches_legacy_chain_codec_vectors(self):
        registry = "a127d493cae621b50a734ab9563fdcde2cf88f4926da4400fe4bd5cb3d531b60"
        source = bytes(range(32, 64)).hex()
        state = alchemy_ledger.KeyedState()
        def step(rows, height):
            return alchemy_structure.commit(rows, state, height, source, "district", registry, 6)
        row = dict(_fields=dict(txid=bytes(range(32)).hex(), match_index=513, district=0))
        self.assertEqual(step([], 6), [])
        first = step([row], 7)[0]["_fields"]
        self.assertEqual(first["outcome_hash"], "0c0da5df7750e2b98b672bad3684eee982780de8833015c53097e8cc56966413")
        self.assertEqual(first["chain_hash"], "1eba01470bba7a0401ed057d9f93c05bb1c3e4cdd2513e9159e6a0a48e36ee9b")
        self.assertEqual(first["final_hash"], "1de86e72c6f1b182cdf69639c8008d4a321e2b5ae6b99c9de1cc8806133845bd")
        with self.assertRaisesRegex(ValueError, "duplicate"):
            step([row, row], 8)
        second = step([], 8)[0]["_fields"]
        self.assertEqual(second["start_height"], 7)
        self.assertEqual(second["outcome_hash"], "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
        with self.assertRaisesRegex(ValueError, "consecutive"):
            step([], 10)

    def test_commit_recipe_starts_at_zero_and_exposes_fields(self):
        lines = [["blocks"], ["state", "from", "792435"], ["ingredient", "decoded_witness_script"],
                 instruction(**ORD), ["first", "by", "district"], ["commit", "by", "district", "aa"*32],
                 ["field", "winner_count"], ["collect", "counts"]]
        steps, definition = alchemy.plan(lines)
        keyed = alchemy_ledger.KeyedState()
        for height, body, expected in [(792435, b"1.bitmap", []), (792436, b"0.bitmap", [1]), (792437, b"1.bitmap", [0])]:
            block = SimpleNamespace(
                transactions=[dict(tx_index=0, txid=f"{height:064x}", coinbase=False)],
                witness=[dict(tx_index=0, input_index=0, item_index=i, data=value, data_offset=80)
                         for i, value in enumerate((inscription(body), "c0"+"00"*32))],
                header={"block_hash": "bb"*32})
            rows = alchemy.run_block(steps, definition, b"", height, block, None,
                                     dict(work=500000, out=100000, bytes=32000000), keyed)
            self.assertEqual([r["value"] for r in rows], expected)
        for broken in [lines[:4]+lines[5:], lines[:5]+[["commit","by","district","abc"]]+lines[6:]]:
            with self.assertRaisesRegex(ValueError, "Commit by"):
                alchemy.plan(broken)

    def test_decimal_capture_filters_whole_bytes_and_preserves_envelope_positions(self):
        invalid = [b"05.bitmap", b"43.bitmap", b"5.Bitmap", b"5.bitmap\n", b" 5.bitmap",
                   b"1.5.bitmap", b"\xef\xbb\xbf5.bitmap", b"+5.bitmap", b"5.bitmap\x00"]
        script = "".join(inscription(body) for body in invalid)
        script += inscription(b"0.bitmap", b'TeXt/Plain; charset="UTF-8"') + inscription(b"42.bitmap")
        rows = run([script], **ORD)
        records = [json.loads(r["value"]) for r in rows]
        self.assertEqual([(r["district"], r["match_index"]) for r in records],
                         [(0, len(invalid)), (42, len(invalid) + 1)])
        self.assertEqual(run([script], "field district\nsum by tx\ncollect total", **ORD)[0]["value"], 42)
        for media in [b"text/html", b"text/plain; broken", b"text/plain; a=b; a=c", b"\xff", b""]:
            self.assertEqual(run([inscription(b"0.bitmap", media)], **ORD), [])

    def test_first_eligible_number_across_heights(self):
        steps, definition = alchemy.plan([["blocks"], ["state", "from", "792435"],
                                          ["ingredient", "decoded_witness_script"], instruction(**ORD),
                                          ["first", "by", "district"], ["collect", "districts"]])
        state = alchemy_ledger.KeyedState()
        script = "".join(inscription(body) for body in
                         (b"049.bitmap", b"49.bitmap", b"49.bitmap", b"792436.bitmap"))
        block = SimpleNamespace(
            transactions=[dict(tx_index=0, txid="ad"*32, coinbase=False)],
            witness=[dict(tx_index=0, input_index=0, item_index=i, data=value, data_offset=80)
                     for i, value in enumerate((script, "c0"+"00"*32))], header={"block_hash": "bb"*32})
        for height, expected in [(792435, [(49, 1)]), (792436, [(792436, 3)]), (792437, [])]:
            rows = alchemy.run_block(steps, definition, b"", height, block, None,
                                     dict(work=500000, out=100000, bytes=32000000), state)
            records = [json.loads(r["value"]) for r in rows]
            self.assertEqual([(r["district"], r["match_index"]) for r in records], expected)

    def test_parcel_and_custom_decimal_templates(self):
        custom = dict(ORD, body_rule=dict(CLAIM, pattern="{parcel}.{district}.bitmap", max_height=""))
        row = json.loads(run([inscription(b"0.420.bitmap")], **custom)[0]["value"])
        self.assertEqual((row["parcel"], row["district"]), (0, 420))
        custom["body_rule"] = dict(pattern="id[{code}]", media="", media_field="", max_height="")
        self.assertEqual(run([inscription(b"id[88]", b"other")], "field code\ncollect ids", **custom)[0]["value"], 88)
        self.assertEqual(run([inscription(b"id[18446744073709551616]")], **custom), [])

    def test_invalid_decimal_templates(self):
        for change in [dict(pattern="{label}"), dict(pattern="{body}"), dict(pattern="{a}{b}"),
                       dict(pattern="{district}0"), dict(pattern="{district}.{district}"),
                       dict(pattern="{bad"), dict(pattern=""), dict(media_field="number"),
                       dict(max_height="missing"), dict(media="text"), dict(pattern=42)]:
            with self.subTest(change=change), self.assertRaises(ValueError):
                plan("collect all", body_rule=dict(CLAIM, **change))

    def test_custom_prefix_multiple_matches_and_typed_branches(self):
        payload = "01010268690102020101010301fc00026162016368"
        rows = run(["ac" + (START + payload) * 2, START + payload],
                   "collect records\nfield number\nsum by tx\ncollect total\n"
                   "branch records\nfield body\nmeasure bytes\nsum by input\ncollect sizes")
        self.assertEqual([r["value"] for r in rows[3:]], [771, 6, 3])
        records = [json.loads(r["value"]) for r in rows[:3]]
        self.assertEqual([r["match_index"] for r in records], [0, 1, 2])
        self.assertEqual([r["input_index"] for r in records], [0, 0, 1])
        r = records[0]
        self.assertEqual((r["label"], r["number"], r["custom"], r["body"]), ("hi", 257, "fc", "616263"))
        self.assertEqual((r["token_index"], r["script_offset"], r["trace"][-1]["role"]), (1, 1, "end"))
        self.assertEqual([t["role"] for t in r["trace"][-4:]], ["separator", "body", "body", "end"])

    def test_duplicate_unknown_incomplete_and_empty_values(self):
        row = json.loads(run([START + "010100010101414c01ab0101010268"])[0]["value"])
        self.assertEqual(row["label"], "")
        self.assertFalse(row["has_body"])
        self.assertNotIn("body", row)
        self.assertEqual(row["pairs"][-2:], [{"tag":"ab", "value":"01"}, {"tag":"02", "value":None}])
        self.assertEqual(row["diagnostics"], ["Repeated tag", "Incomplete tag/value pair"])
        self.assertEqual(run([START+"68"], "field body\ncollect bodies"), [])

    def test_numeric_push_and_invalid_utf8(self):
        row = json.loads(run([START + "5101ff0000" + "51"*32 + "68"])[0]["value"])
        self.assertNotIn("label", row)
        self.assertEqual(row["diagnostics"], ["Numeric push", "Invalid utf8 for label"])
        self.assertEqual(row["body"], "01"*32)
        self.assertTrue(row["trace_truncated"])
        self.assertEqual(len(row["trace"]), 24)

    def test_opcode_set_preserves_witness_order_and_duplicate_occurrences(self):
        block = SimpleNamespace(transactions=[dict(tx_index=0, txid="ad"*32, coinbase=False)],
                                witness=[dict(tx_index=0, input_index=3, item_index=i, data=value, data_offset=80)
                                         for i, value in enumerate(("ac01ac6aac01ff", "c0"+"00"*32))],
                                header={"block_hash": "bb"*32})
        steps, definition = alchemy.plan([["blocks"], ["ingredient", "decoded_witness_script"],
                                          ["opcodes", "1,172"], ["collect", "selected"]])
        rows = alchemy.run_block(steps, definition, b"", 42, block, None,
                                 dict(work=500000, out=100000, bytes=32000000))
        self.assertEqual([(r["token_index"], r["value"]) for r in rows],
                         [(0, '{"opcode":172}'), (1, '{"opcode":1,"push":"ac"}'),
                          (3, '{"opcode":172}'), (4, '{"opcode":1,"push":"ff"}')])
        self.assertTrue(all(r["input_index"] == 3 and r["item_index"] == 0 for r in rows))

    def test_whole_witness_instruction_filter(self):
        # An 0xac byte inside a push is not another opcode.
        block = SimpleNamespace(transactions=[dict(tx_index=0, txid="ad"*32, coinbase=False)],
                                witness=[dict(tx_index=0, input_index=3, item_index=i, data=value, data_offset=80)
                                         for i, value in enumerate(("01acac", "c0"+"00"*32))],
                                header={"block_hash": "bb"*32})
        steps, definition = alchemy.plan([["blocks"], ["ingredient", "decoded_witness_script"],
                                          ["filter", "opcode", "ne", "172"], ["collect", "rest"]])
        rows = alchemy.run_block(steps, definition, b"", 42, block, None,
                                 dict(work=500000, out=100000, bytes=32000000))
        self.assertEqual([r["value"] for r in rows], ['{"opcode":1,"push":"ac"}'])
        self.assertEqual(tuple(rows[0][k] for k in ("input_index", "item_index", "token_index")), (3, 0, 0))

    def test_witness_projection_skips_absent_and_preserves_empty_push(self):
        from unittest.mock import patch
        import alchemy_fields
        block = SimpleNamespace(transactions=[dict(tx_index=0, txid="ad"*32, coinbase=False)],
                                witness=[dict(tx_index=0, input_index=3, item_index=i, data=value, data_offset=80)
                                         for i, value in enumerate(("ac004c01ac4c", "c0"+"00"*32))],
                                header={"block_hash": "bb"*32})
        steps, definition = alchemy.plan([["blocks"], ["ingredient", "decoded_witness_script"],
                                          ["filter", "opcode", "ne", "172"], ["collect", "rest"],
                                          ["instruction", "push"], ["collect", "data"],
                                          ["branch", "rest"], ["instruction", "token_error"],
                                          ["collect", "errors"]])
        with patch.object(alchemy_fields, "_tokens", wraps=alchemy_fields._tokens) as tokens:
            rows = alchemy.run_block(steps, definition, b"", 42, block, None,
                                     dict(work=500000, out=100000, bytes=32000000))
            self.assertEqual(tokens.call_count, 1)
        self.assertEqual([(r["token_index"], r["value"]) for r in rows if r["bottle"] == "data"],
                         [(1, ""), (2, "ac")])
        self.assertEqual([(r["token_index"], r["value"]) for r in rows if r["bottle"] == "errors"],
                         [(1, False), (2, False), (3, True)])

    def test_malformed_push_and_script_boundaries(self):
        self.assertEqual(run([START, "00016168", "06"+START+"68", START+"004c0568"]), [])
        # A marker inside a data push cannot be interpreted as instructions.
        self.assertEqual(run(["06"+START+"68"]), [])
        row = run(["630178017f014168"], start=[{"op":99}, {"push":"78"}], separator="7f")
        self.assertEqual(json.loads(row[0]["value"])["body"], "41")

    def test_invalid_patterns_names_and_sources(self):
        for config in (dict(start=[]), dict(start=[{"op": False}]), dict(start=[{"push":"a"}]),
                       dict(end=81), dict(separator="02"), dict(fields=[dict(tag="01",name="body",type="hex")]),
                       dict(fields=[dict(tag="01",name="n",type="float")]), dict(fields=[{}])):
            with self.subTest(config=config), self.assertRaises(ValueError):
                plan("collect all", **config)
        with self.assertRaises(ValueError):
            plan("field unknown\ncollect all")
        with self.assertRaises(ValueError):
            alchemy.plan([["blocks"], ["ingredient", "decoded_header"], instruction(), ["collect", "a"]])
        with self.assertRaises(ValueError):
            alchemy.plan([["blocks"], ["ingredient", "decoded_witness_script"], ["structure", "bad"], ["collect", "a"]])


if __name__ == "__main__":
    unittest.main()
