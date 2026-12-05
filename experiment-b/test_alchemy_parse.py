"""Exercise the parser DSL through actual script tokens and ordinary records."""
import base64
import json
import unittest

import alchemy_parse
from test_alchemy_structure import run, plan, START


def token(fields):
    return base64.urlsafe_b64encode(json.dumps(fields, ensure_ascii=False).encode()).decode().rstrip("=")


def spec(name="protocol", path=("p",), kind="text"):
    return dict(name=name, path=list(path), type=kind)


def push(data):
    return (bytes([len(data)]) + data).hex()


def body(raw):
    return START + "00" + push(raw) + "68"


class ParserTests(unittest.TestCase):
    def test_json_record_predicate_projection_and_precision(self):
        config = token([spec(), spec("amount", ["v",0], "uint"), spec("active", ["v",1], "bool"),
                        spec("data", ["k"], "hex"), spec("missing", ["z"])])
        scripts = [body(b'{"p":"elsewhere"}'),body(b'{"v":[9]}'),
                   body(b'{"p":"brc-20","v":[18446744073709551615,false],"k":"AbCD"}')]
        records = run(scripts, f"field body\nparse json {config}\nfilter protocol eq brc-20\n"
                      "filter active eq false\nfilter amount ge 9007199254740992\nfilter data contains cd\n"
                      "collect decoded\nfield amount\ncollect numbers\nbranch decoded\nfield active\ncollect flags")
        self.assertEqual(len(records),3)
        self.assertEqual(json.loads(records[0]["value"]),dict(_alchemy_reader="json", protocol="brc-20",
                         amount="18446744073709551615",active=False,data="abcd"))
        self.assertEqual(records[1]["value"],"18446744073709551615")
        self.assertIs(records[2]["value"],False)
        self.assertTrue(all(row["input_index"]==2 for row in records))

    def test_concat_cbor_and_unmodified_first_tag_semantics(self):
        # {"p":"test", "a":[h'ff00',true,18446744073709551615]}
        cbor = bytes.fromhex("a26170647465737461618342ff00f51bffffffffffffffff")
        script = START + "0105" + push(cbor[:3]) + "01010141" + "0105" + push(cbor[3:]) + "01010142" + "68"
        fields = [dict(name="metadata",tag="05",type="concat"),dict(name="label",tag="01",type="utf8")]
        cfg = token([spec(),spec("data", ["a",0],"hex"),spec("active", ["a",1],"bool"),
                     spec("amount", ["a",2],"uint")])
        whole, meta, parsed, projected = run([script],f"collect full\nfield metadata\ncollect cbor_bytes\n"
                            f"parse cbor {cfg}\ncollect parsed\nfield data\ncollect fragment",fields=fields)
        self.assertEqual(json.loads(whole["value"])["label"], "A")
        self.assertEqual(meta["value"], cbor.hex())
        self.assertEqual(json.loads(parsed["value"]),dict(_alchemy_reader="cbor",protocol="test",
                         data="ff00", active=True, amount="18446744073709551615"))
        self.assertEqual(projected["value"],"ff00")

    def test_invalid_inputs_skip_and_do_not_cross_record_boundaries(self):
        cfg = token([spec()])
        bad = [b'{"p":"bad", "p":"other"}', b'{"p":"bad","n":NaN}', b'{"p":2}', b'{"p":"\\ud800"}',
               b'{"p":', b'"bad"}', b'{"p":"\\x"}', b'\xff', b'{"p":"ok"}{}']
        rows = run([body(b) for b in bad+[b'{"p":"ok"}']],f"field body\nparse json {cfg}\nfield protocol\ncollect ok")
        self.assertEqual([r["value"] for r in rows],["ok"])
        reader = alchemy_parse.compile_reader("cbor",cfg,"bytes")
        values = ["a16170616100","a26170616161706162","ff","a1617061ff","a161706161"]
        self.assertEqual([r["_fields"] for r in alchemy_parse.read_rows(
            [{"value":x} for x in values],reader,{})],[{"protocol":"a"}])

    def test_no_type_coercion_or_index_confusion(self):
        reader = alchemy_parse.compile_reader("json",token([spec("n",[],"uint")]),"text")
        texts = ['1.0','false','-1','"01"','"18446744073709551616"','1e0','18446744073709551616','"12"','0']
        self.assertEqual([r["_fields"]["n"] for r in alchemy_parse.read_rows(
            [{"value":x} for x in texts],reader,{})],[12,0])
        reader = alchemy_parse.compile_reader("json",token([spec("left",["0"]),spec("right",[0])]),"text")
        rows = alchemy_parse.read_rows([{"value":'{"0":"x"}'},{"value":'["y"]'}], reader,{})
        self.assertEqual([r["_fields"] for r in rows],[{"left":"x"},{"right":"y"}])

    def test_recipe_validation_and_budgets(self):
        for fields in [[],[spec("constructor")],[spec("bad.key")],[spec("bad",["x"],"float")],
                       [spec(),spec()],[spec(path=[True])],[spec(path=[-1])],[spec(path=[4096])],
                       [spec(path=["x"]*17)],[spec(path=["y"*257])],[spec("x"+str(n)) for n in range(33)]]:
            with self.subTest(fields=fields), self.assertRaises(ValueError):
                alchemy_parse.compile_reader("json",token(fields),"bytes")
        cfg=token([spec()])
        for line in [f"parse cbor {cfg}",f"field body_length\nparse json {cfg}",
                     f"field body\nparse json {cfg}\nfilter wrong eq test",f"field body\nparse json {cfg}="]:
            with self.assertRaises(ValueError):
                plan(line+"\ncollect data")
        reader=alchemy_parse.compile_reader("json",cfg,"text")
        with self.assertRaisesRegex(ValueError,"input budget"):
            alchemy_parse.read_rows([{"value":'{"p":"ok"}'}],reader,{"parse_bytes":3})
        with self.assertRaisesRegex(ValueError,"item limit"):
            alchemy_parse.read_rows([{"value":'{"p":"ok"}'}],reader,{"json_nodes":1})
        self.assertFalse(alchemy_parse.read_rows([{"value":"["*65+"0"+"]"*65}],reader,{}))
