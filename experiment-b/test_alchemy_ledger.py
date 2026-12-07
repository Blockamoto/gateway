import json
import unittest

from alchemy_ledger import KeyedState, MODES, transition, issuance, BIP30
from bitcoin import ParsedBlock


def block(n, *txs, hash_=None):
    b = ParsedBlock({"block_hash":hash_ or f"{n:064x}"})
    for i, (txid, inputs, outputs) in enumerate(txs):
        identity = dict(tx_index=i, txid=txid, block_hash=b.header["block_hash"])
        b.transactions.append(dict(**identity, coinbase=i == 0, input_count=len(inputs), output_count=len(outputs)))
        for j, (prev_txid, prev_vout) in enumerate(inputs):
            b.inputs.append(dict(**identity, input_index=j, prev_txid=prev_txid, prev_vout=prev_vout))
        for j, (value, script) in enumerate(outputs):
            b.outputs.append(dict(**identity, output_index=j, value_sats=value, script_pubkey=script))
    return b


class LedgerTests(unittest.TestCase):
    def test_real_early_chain(self):
        import bitcoin
        import sources
        state = KeyedState()
        values = {}
        for height in (0, 1):
            parsed = bitcoin.parse_block(sources.load_height(height)[0], selected_mainnet_height=height)
            results = transition(parsed, height, state, MODES, {})
            for name, rows in results.items():
                for row in rows:
                    values[name, height] = json.loads(row["value"])
        self.assertNotIn(("utxo", 0), values)
        self.assertEqual(values["outputs", 0]["state"], "genesis_unspendable")
        self.assertEqual(values["historical_sat_ranges", 0]["ranges"], [[0,5000000000]])
        self.assertEqual(values["sat_ranges", 1]["ranges"], [[5000000000,10000000000]])
        self.assertEqual(values["utxo", 1]["value_sats"], 5000000000)
        self.assertEqual(values["addresses", 1]["address"], values["address_history", 1]["address"])
        self.assertTrue(values["addresses", 1]["address"])

    def test_same_block_and_fee_order(self):
        state = KeyedState()
        script = "0014" + "aa"*20
        transition(block(1, ("a", [], [(5000000000,script)])), 1, state, MODES, {})
        rows = transition(block(2,
            ("d", [], [(5000000005,script)]),
            ("b", [("a",0)], [(10,script),(4999999987,script)]),
            ("c", [("b",1),("b",0)], [(4999999995,"6a")])), 2,state,MODES,{})
        self.assertIsNone(state.values["coin/a:0"])
        self.assertIsNone(state.values["coin/b:1"])
        self.assertNotIn("coin/c:0",state.values)
        self.assertEqual(state.values["coin/d:0"]["ranges"],
                         [[10000000000,15000000000],[9999999997,10000000000],[5000000008,5000000010]])
        self.assertEqual(len(rows["spends"]),3)
        self.assertEqual([r["_fields"]["source_outpoint"] for r in rows["satline"]
                          if r["_fields"]["event"]=="fee_to_coinbase"],["a:0","b:0"])
        burn = next(r for r in rows["historical_sat_ranges"] if r["txid"]=="c")
        self.assertEqual(json.loads(burn["value"])["ranges"],[[5000000010,9999999997],[5000000000,5000000008]])
        self.assertEqual(json.loads(burn["value"])["state"],"burned")
        with self.assertRaisesRegex(ValueError, "already spent"):
            transition(block(3, ("e",[],[]),("f",[("b",1)],[])),3,state,MODES,{})

    def test_lost_sats_and_bip30(self):
        state = KeyedState()
        rows = transition(block(1, ("a", [], [(1,"")])),1,state,MODES,{})
        self.assertEqual(json.loads(rows["sat_ranges"][-1]["value"])["ranges"],[[5000000001,10000000000]])
        duplicate = ("a", [], [(1,"")])
        with self.assertRaisesRegex(ValueError,"Duplicate"):
            transition(block(91842, duplicate),91842,state,MODES,{})
        rows = transition(block(91842, duplicate, hash_=BIP30[91842]),91842,state,MODES,{})
        self.assertEqual(rows["utxo"][0]["_fields"]["state"],"bip30_destroyed")
        self.assertEqual(state.values["coin/a:0"]["height"],91842)
        self.assertEqual(issuance(210000),(1050000000000000,1050002500000000))

    def test_first_by_is_per_step_and_cross_block(self):
        state = KeyedState()
        row = lambda n: {"_fields":{"district":n}}
        self.assertEqual(state.first([row(2),row(1),row(2)],"district",4), [row(2),row(1)])
        self.assertEqual(state.first([row(2),row(3)],"district",4), [row(3)])
        self.assertEqual(state.first([row(2)],"district",5), [row(2)])
