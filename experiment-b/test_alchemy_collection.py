"""A reusable collection supplies values independently of the raw chain."""
import base64
import json
import unittest
from unittest.mock import patch

import alchemy
import node_worker
from engine import instructions


class CollectionTests(unittest.TestCase):
    def source(self, kind="number", column="amount"):
        cfg = [dict(name="amount",path=["a"],type="uint"),dict(name="data",path=["d"],type="hex")]
        token = base64.urlsafe_b64encode(json.dumps(cfg).encode()).decode().rstrip("=")
        producer = f"blocks\ningredient script_pubkey\nparse json {token}\ncollect parsed"
        rev = "a"*64
        recipe = f"blocks\nsource example {rev} parsed {kind} output {column}\ningredient saved_output_{kind}\ncollect result"
        fields = dict.fromkeys(alchemy.SCHEMA)
        fields.update(tx_index=7,txid=rev,output_index=2,height=5,from_height=5,
                      block_hash=rev,group="output",bottle="parsed",
                      value=json.dumps({"amount":str(2**64-1),"data":"f900"}))
        return dict(recipe=recipe,producer=producer,source_id="example",source_revision=rev,
                    bottle="parsed",ingredient=f"saved_output_{kind}",height=5,block_hash=rev,
                    rows=[dict(fields=fields,tx_index=7,output_index=2)],
                    transaction_count=25,
                    transactions=[dict(tx_index=7,txid=rev,input_count=3,output_count=4)])

    def run_source(self, body):
        with patch("node_worker.write_frame",side_effect=AssertionError("unexpected worker request")), \
             patch("bitcoin.parse_block",side_effect=AssertionError("raw block requested")):
            return node_worker.saved_operation(instructions(body["recipe"]),body)["rows"]

    def test_nested_column(self):
        for kind,column,value in (("hex","data","f900"),("number","amount",str(2**64-1)),
                                  ("sats","amount",str(2**64-1))):
            rows=self.run_source(self.source(kind,column))
            self.assertEqual(len(rows),1)
            self.assertEqual(rows[0]["fields"]["value"],value)
            self.assertEqual((rows[0]["tx_index"],rows[0]["output_index"]),(7,2))

    def test_bad_producer_or_value(self):
        for body in (dict(self.source(),source_revision="f"*64),
                     dict(self.source(column="undefined"),rows=[]),
                     dict(self.source("hex","amount"),rows=[])):
            with self.assertRaises(ValueError):
                self.run_source(body)
        for amount in (True,1.5,str(2**64),"05","-1"):
            body=self.source()
            body["rows"][0]["fields"]["value"]=json.dumps(dict(amount=amount))
            with self.assertRaises(ValueError):
                self.run_source(body)

    def test_optional_projection_and_repeated_coordinates(self):
        body=self.source()
        entry=body["rows"][0]
        body["rows"].append(entry)
        self.assertEqual(len(self.run_source(body)),2)
        entry["fields"]["value"]="{}"
        self.assertEqual(self.run_source(body),[])

    def test_no_mixing_source_with_live_fields(self):
        body=self.source()
        body["recipe"]+="\ningredient value_sats\ncollect also_live"
        with self.assertRaises(ValueError):
            self.run_source(body)

    def test_check_identity_before_skipping_optional_field(self):
        for change in (dict(txid="0"*64), dict(output_index=19), dict(token_index=0)):
            body = self.source()
            entry = body["rows"][0]
            entry["fields"].update(change, value="{}")
            entry.update(change)
            with self.assertRaises(ValueError):
                self.run_source(body)

    def test_sparse_script_fields_keep_original_match_positions(self):
        from test_alchemy_structure import START, instruction, run
        script = START+"0101016100016268"+START+"00016368"+START+"0101016400016568"
        matches = run([script])
        body = self.source()
        body.update(height=42, block_hash="bb"*32, bottle="matches",
                    producer="blocks\ningredient decoded_witness_script\n"+" ".join(instruction())+"\ncollect matches",
                    transactions=[dict(tx_index=0,txid="ad"*32,input_count=1,output_count=1)],
                    rows=[dict(fields=m, tx_index=0, input_index=0, item_index=0) for m in matches])
        for kind, column, expected in (("hex", "body", [(0,"62"),(8,"63"),(14,"65")]),
                                       ("text", "label", [(0,"a"),(14,"d")])):
            body["ingredient"] = "saved_token_"+kind
            body["recipe"] = (f"blocks\nsource example {'a'*64} matches {kind} token {column}\n"
                              f"ingredient saved_token_{kind}\ncollect result")
            fields = [r["fields"] for r in self.run_source(body)]
            self.assertEqual([(r["token_index"],r["value"]) for r in fields], expected)
        entry = body["rows"][1]
        entry["fields"]["item_index"] = entry["item_index"] = None
        with self.assertRaises(ValueError):
            self.run_source(body)

    def test_token_parent_must_match_producer(self):
        body = self.source()
        body.update(ingredient="saved_token_number",
                    recipe=f"blocks\nsource example {'a'*64} parsed number token\ningredient saved_token_number\ncollect result")
        for parent in ("output","input","witness","saved"):
            producer = f"blocks\ningredient {parent}_opcode\ncollect parsed"
            if parent == "saved":
                producer = f"blocks\nsource prior {'b'*64} raw number token\ningredient saved_token_number\ncollect parsed"
            body["producer"] = producer
            for path, coords in (("output",dict(output_index=0)),("input",dict(input_index=0)),
                                 ("witness",dict(input_index=0,item_index=1)),("missing",{}),
                                 ("mixed",dict(input_index=0,output_index=1))):
                with self.subTest(parent=parent,path=path):
                    fields = dict(self.source()["rows"][0]["fields"],group="token",value="99",token_index=4)
                    fields["output_index"] = None
                    fields.update(coords)
                    body["rows"] = [dict(fields=fields,tx_index=7,**coords)]
                    if path == parent or parent == "saved" and path in ("output","input","witness"):
                        self.assertEqual(self.run_source(body)[0]["fields"]["token_index"],4)
                    else:
                        with self.assertRaises(ValueError):
                            self.run_source(body)
