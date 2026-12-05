"""Typed ASCII body rules are independent of the surrounding marker."""
import json
import unittest

from test_alchemy_structure import ORD, inscription, run, plan


def config(pattern, limit=""):
    return dict(ORD, body_rule=dict(pattern=pattern, media="", media_field="", max_height=limit))


class CaptureTests(unittest.TestCase):
    def test_composite_and_decimal(self):
        rule = config("part/{key:hex4+'-'+u8}.{serial:u16}", "serial")
        rows = run([inscription(x) for x in (b"part/00ad-255.42", b"part/00ad-256.0", b"part/00ad-1.43",
                                              b"part/aBad-255.42", b"part/0000-01.0", b"part/0000-0.0")],
                   "collect rows\nfield serial\ncollect numbers\nbranch rows\nfield key\ncollect keys", **rule)
        self.assertEqual([r["value"] for r in rows[2:]], [42, 0, "00ad-255", "0000-0"])

    def test_bounded_reference(self):
        # Split the body into standard pushes so the 10-digit index crosses a push boundary.
        prefix = b"/content/"+b"ad"*32+b"i"
        def script(data):
            return "0063036f726400" + "".join((bytes([len(chunk)])+chunk).hex()
                for chunk in [data[:75], data[75:]] if chunk) + "68"
        rows = run([script(prefix+i) for i in (b"0", b"4294967295", b"4294967296", b"00", b"03",
                                                 b"3\\n", b"1!", b"-1", b"", b"1\\xff")],
                   **config("/content/{source_id:hex64+'i'+u32}"))
        self.assertEqual([json.loads(r["value"])["source_id"] for r in rows],
                         ["ad"*32+"i0", "ad"*32+"i4294967295"])

    def test_invalid_types(self):
        for pattern in ("{a:hex257}", "{a:hex0}", "{a:hex01}", "{a:u8+u16}", "{a:}", "{a:u32+'1'}",
                        "{a:hex1+.*}", "{a:u8}1", "{a:u32}.{a}", "{a:hex2+}", "{a:"+"hex1+"*8+"hex1}"):
            with self.subTest(pattern=pattern), self.assertRaises(ValueError):
                plan("collect result", **config(pattern))
        with self.assertRaises(ValueError):
            plan("collect result", **config("{code:hex2}", "code"))
