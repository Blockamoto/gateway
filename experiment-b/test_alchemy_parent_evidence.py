"""Bounded spend proof, deliberately independent of a full numbering replay.

Use the retained parent position immediately before the spend. Only the child
transaction is projected, with both real prevout values and original indices.
No coinbase outputs are projected because other transactions' fees are absent.
"""
from hashlib import sha256
import json
from pathlib import Path
import unittest

from alchemy_ledger import KeyedState
from alchemy_ord import DEFAULT_RULES, MODES, transition
from bitcoin import ParsedBlock, parse_block


EVIDENCE = Path(__file__).resolve().parents[1] / "docs" / "bitmap-evidence" / "parcel-0-0"
DIGESTS = {
    841922: "36f57cdaaffaa6c30295c9c104a631c6fd4403c02dfb9f63c60aad81d04c2c82",
    843701: "5f0995e64da6a9648c802f08d268ab4c9be56f8433d3570f7c93d7b5bcfe997c",
}
PARENT = "86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0"
CHILD = "fc7856f1f55a4451c87a1148400e2e6dae160ef15a590e21b607288721b7c8cbi0"


class ParentEvidenceTests(unittest.TestCase):
    def test_retained_parent_and_unrelated_id(self):
        manifest = json.loads((EVIDENCE / "source-manifest.json").read_text(encoding="utf8"))
        sources = {source["height"]: source for source in manifest["sources"]}

        def read(height):
            source = sources[height]
            raw = (EVIDENCE / source["file"]).read_bytes()
            self.assertEqual(len(raw), source["bytes"])
            self.assertEqual(sha256(raw).hexdigest(), DIGESTS[height])
            self.assertEqual(source["sha256"], DIGESTS[height])
            parsed = parse_block(raw, selected_mainnet_height=height)
            self.assertEqual(parsed.header["block_hash"], source["block_hash"])
            return parsed

        height, index = 843701, 1362
        prior = read(841922)
        block = read(height)
        child = block.transactions[index]
        self.assertEqual(child["txid"] + "i0", CHILD)
        projected = ParsedBlock(block.header, transactions=[block.transactions[0], child],
                                inputs=[r for r in block.inputs if r["tx_index"] == index],
                                outputs=[r for r in block.outputs if r["tx_index"] == index],
                                witness=[r for r in block.witness if r["tx_index"] == index])
        funding = {}
        for item, source in zip(projected.inputs, (prior, block), strict=True):
            match, = [out for out in source.outputs if out["txid"] == item["prev_txid"]
                      and out["output_index"] == item["prev_vout"]]
            if source is block:
                self.assertLess(match["tx_index"], index)
            funding[index, item["input_index"]] = match
        self.assertEqual([funding[index,v]["value_sats"] for v in (0,1)], [546, 3606])
        move = manifest["parent_movement"][-1]
        self.assertEqual(move["txid"], child["txid"])
        source = projected.inputs[0]
        self.assertEqual(move["source_outpoint"], source["prev_txid"] + ":" + str(source["prev_vout"]))
        self.assertEqual((move["spending_input"], move["source_offset"]), (0, 0))
        key = "ord/out/" + move["source_outpoint"]

        # Change only the prior marker. The observed spend and witness stay intact.
        for marker, valid in [(PARENT, True), ("ab"*32 + "i0", False)]:
            with self.subTest(marker=marker):
                state = KeyedState()
                state.put(key, [[move["source_offset"], 1, False, marker]])
                result = transition(projected, height, state, MODES, {}, funding=funding,
                                    ruleset=dict(DEFAULT_RULES, parent_tag="03"))
                row, = result["inscriptions"]
                self.assertEqual(row["inscription_id"], CHILD)
                self.assertEqual(row["input_index"], 1)
                self.assertEqual(row["body"], b"0.0.bitmap".hex())
                self.assertEqual((row["outpoint"], row["offset"]), (child["txid"] + ":1", 0))
                self.assertEqual(json.loads(row["claimed_parents"]), [PARENT])
                self.assertEqual(json.loads(row["verified_parents"]), [PARENT] if valid else [])
                self.assertEqual(row["claimed_parent_id"], PARENT)
                self.assertEqual(row["parent_id"], PARENT if valid else "")
                self.assertIs(row["parent_verified"], valid)
                self.assertEqual(row["invalid_parent_count"], int(not valid))
