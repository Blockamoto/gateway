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
