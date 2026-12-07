"""Independent FIFO proof. The comparison uses an offline reference ledger.

The reference client knows the funding ranges at the start of the spend.
It does not establish that checkpoint's provenance or replay the whole chain.
"""
import json
import unittest
from collections import deque

import alchemy_fields
import bitcoin
from alchemy_ledger import KeyedState, transition
from test_alchemy_ledger import block

# Real mainnet block 170, also used by TestRecipeVerifiedSourceRealTransactionOrder.
BLOCK_170 = bytes.fromhex(
    "0100000055bd840a78798ad0da853f68974f3d183e2bd1db6a842c1feecf222a00000000ff104ccb05421ab9"
    "3e63f8c3ce5c2c2e9dbb37de2764b3a3175c8166562cac7d51b96a49ffff001d283e9e700201000000010000"
    "000000000000000000000000000000000000000000000000000000000000ffffffff0704ffff001d0102ffff"
    "ffff0100f2052a01000000434104d46c4968bde02899d2aa0963367c7a6ce34eec332b32e42e5f3407e052d6"
    "4ac625da6f0718e7b302140434bd725706957c092db53805b821a85b23a7ac61725bac000000000100000001"
    "c997a5e56e104102fa209c6a852dd90660a20b2d9c352423edce25857fcd3704000000004847304402204e45"
    "e16932b8af514961a1d3a1a25fdf3f4f7732e9d624c6c61548ab5fb8cd410220181522ec8eca07de4860a4ac"
    "dd12909d831cc56cbbac4622082221a8768d1d0901ffffffff0200ca9a3b00000000434104ae1a62fe09c5f5"
    "1b13905f07f06b99a2f7159b2225f374cd378d71302fa28414e7aab37397f554a7df5f142c21c1b7303b8a06"
    "26f1baded5c72a704f7e6cd84cac00286bee0000000043410411db93e1dcdb8a016b49840f8c53bc1eb68a38"
    "2e97b1482ecad7b148a6909a5cb2e0eaddfb84ccf9744464f82e160bfa9b8b64f9d4c03f999b8643f656b412"
    "a3ac00000000"
)
SUBSIDY = 5_000_000_000  # Both fixtures are in the first subsidy era.
FUNDING = "0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9:0"
# Block 9 reward. Derive the interval independently of Gateway's issuance helper.
PRIOR = {FUNDING: [(9 * SUBSIDY, 10 * SUBSIDY)]}


def projection(raw, parsed, whole):
    """Join by original coordinates, never by field value or list position."""
    columns = {}
    for record, index, fields in [
        ("decoded_input", "input_index", ("prev_txid", "prev_vout")),
        ("decoded_output", "output_index", ("value_sats",)),
    ]:
        for field in (record,) if whole else fields:
            for row in alchemy_fields.extract(raw, 170, field, parsed):
                if row["coinbase"]:
                    continue
                key = (row["height"], row["block_hash"], row["tx_index"], row["txid"], row[index])
                if whole:
                    data = json.loads(row["value"])
                    for name in fields:
                        columns.setdefault(name, {})[key] = data[name]
                else:
                    columns.setdefault(field, {})[key] = row["value"]
    return columns


def fifo(position, input_count, output_count, columns, prior):
    """One ordinary spend. Vector sizes come from the transaction structure."""
    def read(field, index, kind):
        try:
            return columns[field][(*position, index)]
        except KeyError:
            raise ValueError(f"Missing {field} at transaction {position[2]} {kind} {index}") from None

    points = [f"{read('prev_txid', i, 'input')}:{read('prev_vout', i, 'input')}"
              for i in range(input_count)]
    amounts = [read("value_sats", i, "output") for i in range(output_count)]
    queue = deque()
    for vin, point in enumerate(points):
        if point not in prior:
            raise ValueError(f"Missing funding ranges for input {vin} ({point})")
        offset = 0
        for start, end in prior[point]:
            queue.append((vin, point, offset, start, end))
            offset += end - start

    hops = []
    for vout, amount in enumerate(amounts):
        dest = 0
        while dest < amount:
            if not queue:
                raise ValueError("Insufficient input value")
            vin, point, source, start, end = queue.popleft()
            size = min(end - start, amount - dest)
            hops.append((vin, point, source, vout, dest, start, start + size))
            if start + size < end:
                queue.appendleft((vin, point, source + size, start + size, end))
            dest += size
    # Express destination offsets relative to the start of this transaction's fees.
    fee = 0
    for vin, point, source, start, end in queue:
        hops.append((vin, point, source, "fee", fee, start, end))
        fee += end - start
    return hops


def gateway(raw, parsed, prior):
    """Compare with the retired reference implementation, including fees paid to coinbase."""
    store = {}
    for point, parts in prior.items():
        txid = point.split(":")[0]
        store["coin/" + point] = dict(outpoint=point, txid=txid, state="unspent",
                                      value_sats=sum(b-a for a, b in parts), ranges=parts)
        store["count/" + txid] = store.get("count/" + txid, 0) + 1
    keyed = KeyedState(lambda keys: {key: store.get(key) for key in keys})
    rows = transition(parsed, 170, keyed, {"satline"}, {})["satline"]
    hops = []
    for row in rows:
        part = json.loads(row["value"])
        if part["event"] == "issuance":
            continue
        fee = part["event"] == "fee_to_coinbase"
        hops.append((part["input_index"], part["source_outpoint"], part["source_offset"],
                     "fee" if fee else row["output_index"], part["offset"] - (SUBSIDY if fee else 0),
                     part["start_sat"], part["end_sat"]))
    return hops


class RangeInputTests(unittest.TestCase):
    def setUp(self):
        self.parsed = bitcoin.parse_block(BLOCK_170, selected_mainnet_height=170)
        self.position = (170, self.parsed.header["block_hash"], 1, self.parsed.transactions[1]["txid"])

    def compare(self, raw, parsed, prior):
        tx = parsed.transactions[1]
        position = (170, parsed.header["block_hash"], 1, tx["txid"])
        whole = projection(raw, parsed, True)
        fields = projection(raw, parsed, False)
        self.assertEqual(set(fields), {"prev_txid", "prev_vout", "value_sats"})
        self.assertEqual(whole, fields)
        expected = gateway(raw, parsed, prior)
        for columns in (whole, fields):
            self.assertEqual(fifo(position, tx["input_count"], tx["output_count"], columns, prior), expected)
        return expected

    def test_block_170(self):
        self.assertEqual(self.compare(BLOCK_170, self.parsed, PRIOR), [
            (0, FUNDING, 0, 0, 0, 45_000_000_000, 46_000_000_000),
            (0, FUNDING, 1_000_000_000, 1, 0, 46_000_000_000, 50_000_000_000),
        ])

    def test_equal_amounts_and_fee(self):
        # Two equal outputs. The second crosses the boundary between inputs.
        parsed = block(170, ("reward", [], [(SUBSIDY + 2, "")]),
                       ("spend", [("a", 0), ("b", 1)], [(5, ""), (5, "")]))
        parsed.transactions[1].update(input_count=2, output_count=2, has_witness=False)
        parsed.transactions[0].update(has_witness=False)
        for row in parsed.inputs:
            row.update(script_sig="", script_length=0, sequence=0xffffffff)
        for row in parsed.outputs:
            row.update(script_length=0)
        prior = {"a:0": [(100, 107)], "b:1": [(20, 25)]}
        self.assertEqual(self.compare(b"", parsed, prior), [
            (0, "a:0", 0, 0, 0, 100, 105),
            (0, "a:0", 5, 1, 0, 105, 107),
            (1, "b:1", 0, 1, 2, 20, 23),
            (1, "b:1", 3, "fee", 0, 23, 25),
        ])

    def test_incomplete_vectors_fail_before_keyed_state_access(self):
        for mutate, error in [
                (lambda b: b.outputs.pop(), "Expected 2 output rows at transaction 1, got 1"),
                (lambda b: b.inputs.pop(), "Expected 1 input rows at transaction 1, got 0"),
                (lambda b: b.outputs[-1].update(output_index=0), "Expected output 1"),
                (lambda b: b.outputs[-1].update(output_index=True), "Expected output 1"),
                (lambda b: b.inputs[-1].update(txid="00"*32), "Wrong transaction identity"),
                (lambda b: b.outputs[-1].update(block_hash="00"*32), "Wrong transaction identity"),
                (lambda b: b.inputs[-1].pop("prev_vout"), "Invalid funding reference"),
                (lambda b: b.inputs[-1].pop("prev_txid"), "Invalid funding reference"),
                (lambda b: b.outputs[-1].pop("value_sats"), "Invalid amount"),
                (lambda b: b.outputs[-1].pop("script_pubkey"), "Missing eligibility script")]:
            with self.subTest(error=error):
                parsed = bitcoin.parse_block(BLOCK_170, selected_mainnet_height=170)
                mutate(parsed)
                state = KeyedState(lambda _: self.fail("Read a checkpoint before verifying fields"))
                with self.assertRaisesRegex(ValueError, error):
                    transition(parsed, 170, state, {"satline", "utxo"}, {})
                self.assertEqual(state.changes, {})
                self.assertEqual(state.values, {})

    def test_client_rejects_incomplete_projections_before_allocating(self):
        for name, index, where in [("prev_txid", 0, "input 0"), ("prev_vout", 0, "input 0"),
                                   ("value_sats", 0, "output 0"), ("value_sats", 1, "output 1")]:
            with self.subTest(field=name, where=where):
                fields = projection(BLOCK_170, self.parsed, False)
                del fields[name][(*self.position, index)]
                with self.assertRaisesRegex(ValueError, f"^Missing {name} at transaction 1 {where}$"):
                    fifo(self.position, 1, 2, fields, PRIOR)
        with self.assertRaisesRegex(ValueError, "Missing funding ranges for input 0"):
            fifo(self.position, 1, 2, projection(BLOCK_170, self.parsed, False), {})
