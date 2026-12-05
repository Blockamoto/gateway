"""A saved direct projection and verified bytes must feed the same Alchemy operations."""
import copy
import tempfile
import unittest
from unittest.mock import patch

import bitcoin
import node_worker
import sources
from recipe_api import RecipeAPI


class SavedFieldTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.api = RecipeAPI(folder.name, sources)

    def plan(self, recipe):
        return node_worker.track_operation(self.api, "/internal/track/plan", dict(recipe=recipe))[1]

    def data(self, field, height=0):
        raw = sources.load_height(height)[0]
        block = bitcoin.parse_block(raw, selected_mainnet_height=height)
        recipe = "blocks\ningredient "+field+"\ncollect source"
        result = self.api.engine.run(recipe, dict(mode="single",height=height), track_positions=True)
        rows = [dict(fields=r, **{k:v for k,v in p.items() if v is not None})
                for p,r in zip(result.positions,result.rows)]
        indices = {r.get("tx_index") for r in rows}
        txs = [{k:tx[k] for k in ("tx_index","txid","input_count","output_count")}
               for tx in block.transactions if tx["tx_index"] in indices]
        return dict(ingredient=field,bottle="source",height=height,block_hash=block.header["block_hash"],
                    rows=rows,transactions=txs,transaction_count=len(block.transactions),recipe=recipe)

    def saved(self, body):
        with (patch("bitcoin.parse_block",side_effect=AssertionError("decoded a raw block")),
              patch("alchemy_fields.extract",side_effect=AssertionError("read a raw ingredient")),
              patch("node_worker.write_frame",side_effect=AssertionError("requested I/O"))):
            return node_worker.track_operation(self.api, "/internal/track/saved",body)[1]

    def compare(self, field, steps, height=0):
        source = self.data(field,height)
        source["recipe"] = "blocks\ningredient "+field+"\n"+steps
        self.assertEqual(self.plan(source["recipe"])["saved_ingredient"],field)
        expected = self.api.engine.run(source["recipe"],dict(mode="single",height=height),track_positions=True)
        result = self.saved(source)
        self.assertEqual([entry["fields"] for entry in result["rows"]],expected.rows)
        self.assertEqual(result["schema"],expected.schema)
        self.assertEqual([t["tx_index"] for t in result["transactions"]],
                         sorted({r["tx_index"] for r in expected.rows if r["tx_index"] is not None}))
        return result

    def test_shared_field_repeated_and_branched(self):
        self.compare("value_sats", """filter origin coinbase
filter ge 1
collect amounts
sum by tx
collect totals
branch amounts
count by block
collect counts
ingredient value_sats
filter le 1
sum by block
collect zero
ingredient value_sats
btc
collect btc""")
        self.compare("input_push","measure bytes\nmax by input\ncollect lengths")
        self.compare("txid","filter origin normal\ncount by block\ncollect n")
        self.compare("header_bytes","hash256\ncollect hash")
        self.compare("coinbase","filter eq true\ncollect miners")
        self.compare("tx_version","filter ge -1\ncollect versions")
        self.compare("input_index","collect inputs")
        self.compare("nonce","between 0 0\ncollect nonce")

    def test_empty_direct_source(self):
        result = self.compare("witness_item","collect items\ncount by block\ncollect count")
        self.assertEqual(result["rows"][0]["fields"]["value"],0)
        self.assertEqual(result["transactions"],[])
        self.assertEqual(result["transaction_count"],1)
        self.assertEqual(self.compare("witness_item","collect empty")["rows"],[])

    @unittest.skipUnless((sources.FIXTURES/"908657.raw").exists(),"modern block not imported")
    def test_real_sparse_coordinates(self):
        self.compare("witness_item","measure bytes\nfilter ge 100\ncount by input\ncollect n",908657)
        self.compare("value_sats","filter ge 1000\nsum by tx\ncollect n",908657)

    def test_invalid_inputs_and_coordinates(self):
        base = self.data("value_sats")
        def invalid(body):
            with self.assertRaises(ValueError):
                self.saved(body)
        for change in (dict(height=True),dict(bottle="other"),dict(block_hash="ab"*32),
                       dict(transaction_count=-1),dict(transactions=[]),dict(rows=None),
                       dict(rows=base["rows"]*2),dict(ingredient="output_index")):
            invalid({**base,**change})
        for change in (dict(height=1),dict(from_height=False),dict(output_index=-1),
                       dict(tx_index=True),dict(txid="aa"*32),dict(input_index=0),
                       dict(token_index=0),dict(group="tx"),dict(value=False),dict(value=-1),
                       dict(value="1.5"),dict(value=str(2**64))):
            body = copy.deepcopy(base)
            body["rows"][0]["fields"].update(change)
            invalid(body)
        body = copy.deepcopy(base)
        body["rows"][0]["output_index"] = body["rows"][0]["fields"]["output_index"] = 1
        invalid(body)
        body = copy.deepcopy(base)
        body["rows"][0]["tx_index"] = False
        invalid(body)

    def test_reject_state_multiple_fields_and_structures(self):
        for recipe in ("blocks\ningredient decoded_tx\ncollect txs",
                       "blocks\ningredient raw_block\ncollect raw",
                       "blocks\ningredient value_sats\ncollect amounts\ningredient nonce\ncollect nonce",
                       "blocks\nstate from 0\ningredient value_sats\ncollect total running",
                       "blocks\nstate from 0\ningredient decoded_tx\nledger utxo\ncollect utxo"):
            with self.subTest(recipe=recipe):
                self.assertNotIn("saved_ingredient",self.plan(recipe))
                with self.assertRaises(ValueError):
                    self.saved(dict(self.data("value_sats"),recipe=recipe))
