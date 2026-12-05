"""Offline carrier tests. Public wire fragments selected from stampchain-io/btc_stamps
indexer/tests/fixtures/{779652,840000,865000}.json. No network or dependencies.
"""
import hashlib
import json
import unittest

from alchemy_protocols import resolve, MODES
from bitcoin import ParsedBlock


def block(*scripts, prev="11" * 32, index=1):
    return ParsedBlock(
        header={},
        transactions=[dict(tx_index=index, txid="aa" * 32, coinbase=False)],
        inputs=[dict(tx_index=index, input_index=0, prev_txid=prev)],
        outputs=[dict(tx_index=index, output_index=n, script_pubkey=s) for n, s in enumerate(scripts)],
    )


def push(raw):
    return (bytes([len(raw)]) + raw).hex()


def varint(n):
    out = bytearray()
    while n >= 128:
        out.append((n & 127) | 128)
        n >>= 7
    out.append(n)
    return bytes(out)


class ProtocolTests(unittest.TestCase):
    def test_live_stamp_and_counterparty_issuance(self):
        # 779652, tx 1539. Encrypted data in the first two keys of three outputs.
        b = block(
            "512103da8f0bfca783094cc44dd682f752424fdb6a0a23699442d27e0c6b158b79b2992102f3a4b056f35d16bd58a50a4260e8ff6d469f85312ea9583fe549ceac14296c7321033225504a8f32259982a0b57160ef2b898d186bfa6e7aadb0d9a760ed2d46885353ae",
            "512103da8f0bfca783094cc418cf80012145c346db4b622ada20ab1c612a54ca6bae382103f785a53dcc5a1dc338820e2608b7bf5b34e683363ca47433f265cadd1120416a21033225504a8f32259982a0b57160ef2b898d186bfa6e7aadb0d9a760ed2d46885353ae",
            "512103cb8f0bfca783094cc43ee2ab0e2547c350a35e7b25a41be631451c54ca6ba77f2102f0a3b239af4e269940b55d6e1ab2902c07dec47f7dfc307ab02e8fed5568396921033225504a8f32259982a0b57160ef2b898d186bfa6e7aadb0d9a760ed2d46885353ae",
            prev="17686488353b65b128d19031240478ba50f1387d0ea7e5f188ea7fda78ea06f4", index=1539)
        xcp, = resolve(b, 779652, "counterparty")
        stamp, = resolve(b, 779652, "stamps")
        self.assertEqual(xcp["event"], "issuance")
        self.assertEqual(xcp["asset"], "A6360128538192758000")
        self.assertEqual(xcp["quantity"], "1")
        self.assertEqual(stamp["asset"], xcp["asset"])
        self.assertEqual(stamp["content_type"], "image/png")
        self.assertEqual(hashlib.sha256(bytes.fromhex(stamp["content"])).hexdigest(),
                         "4a711f5cd03c09fd79ae2f19bb2f71168e71c18b7562626a1ae8d99ebc3212ff")
        self.assertEqual(resolve(b, 779651, "stamps"), [])
        b.outputs.pop(0)
        self.assertEqual(resolve(b, 779652, "stamps"), [])

    def test_live_src20_multisig(self):
        b = block("51",
            "512102ebe6be0c3098132a491eed44e67e073d9bb39eb3989af7b65dc756a1f8879db72102e8dc249fb95e75a6dd35dc85cf42d59c3afde7eb40d6e920750033cd645856de2102020202020202020202020202020202020202020202020202020202020202020253ae",
            "512102316f01f1fa49c7875fd92f7e64b85caf78f1327761fcedcc7f122d383e2ed52c2102217e354f76304ab007de368fafaa75350f493aebbaadfd3f0f89ea2803edccab2103333333333333333333333333333333333333333333333333333333333333333353ae",
            prev="e3d35752babac104d440e0f8832fff6eaf20c3bd67bd7eb97521e00fc6e57531", index=1018)
        row, = resolve(b, 865000, "stamps")
        self.assertEqual((row["tx_index"], row["output_index"], row["carrier"]), (1018, 1, "multisig"))
        self.assertEqual(row["protocol"], "SRC-20")
        self.assertEqual(json.loads(bytes.fromhex(row["content"])),
                         {"p": "src-20", "op": "transfer", "tick": "ORDIS", "amt": 88000})
        self.assertEqual(resolve(b, 865000, "counterparty"), [])
        b.inputs[0]["prev_txid"] = "33" * 32
        self.assertEqual(resolve(b, 865000, "stamps"), [])

    def test_olga_length_and_prefix(self):
        data = b'stamp:{"p":"SRC-20","op":"mint","tick":"ABC","amt":"20"}'
        framed = (len(data).to_bytes(2, "big") + data).ljust(64, b"\x00")
        b = block("51", "0020"+framed[:32].hex(), "0020"+framed[32:].hex())
        row, = resolve(b, 865000, "stamps")
        self.assertEqual(row["carrier"], "P2WSH")
        self.assertEqual(bytes.fromhex(row["content"]), data[6:])
        self.assertEqual(resolve(b, 864999, "stamps"), [])
        b.outputs.pop()
        self.assertEqual(resolve(b, 865000, "stamps"), [])

    def test_issued_p2wsh_and_explicit_mimetype(self):
        header = b"CNTRPRTY\x14" + bytes.fromhex("5843b73544cdc4f0") + (1).to_bytes(8, "big") + bytes(3)
        b = block("6a"+push(header+b"STAMP:text/plain;YWJj"))
        stamp, = resolve(b, 833000, "stamps")
        self.assertEqual(stamp["content"], "616263")
        data = b"hello"
        b = block("6a"+push(header+b"stamp:"), "0020"+(b"\x00\x05"+data).ljust(32,b"\x00").hex())
        self.assertEqual(resolve(b, 832999, "stamps"), [])
        stamp, = resolve(b, 833000, "stamps")
        self.assertEqual(bytes.fromhex(stamp["content"]), data)
        self.assertEqual(stamp["carrier"], "OP_RETURN + P2WSH")

    def test_enhanced_send(self):
        b = block("6a2e8dd414895d156b5f69620d4608cf31c92cb373de3892b63e29df4c02d12c827b40303c634f9bcc0fc5b2616d73e2",
                  prev="3db8496a301fa47ff12b5a39c1df162aa7473d55c142358fe6827ae5bc4d1ed1")
        row, = resolve(b, 779652, "counterparty")
        self.assertEqual((row["asset"], row["quantity"], row["event"]), ("WOJAKPARTY", "1", "enhanced_send"))
        self.assertEqual(resolve(b, 779652, "stamps"), [])

    def test_counterparty_send_and_cbor_issuance(self):
        send = b"CNTRPRTY" + bytes(4) + (1).to_bytes(8, "big") + (2**62).to_bytes(8, "big")
        row, = resolve(block("6a"+push(send)), 800000, "counterparty")
        self.assertEqual((row["event"], row["asset"], row["quantity"]), ("send", "XCP", str(2**62)))
        issue = b"CNTRPRTY\x14\x87\x1a\x00\x02\x00\x00\x01\xf4\xf4\xf4\xf6\x43abc"
        row, = resolve(block("6a"+push(issue)), 902000, "counterparty")
        self.assertEqual(row["description"], "abc")
        self.assertEqual(resolve(block("6a"+push(send[:-2])), 800000, "counterparty"), [])

    def test_rune_activation_block(self):
        b = block("51", "6a5d21020704b5e1d8e1c8eeb788a30705a02d039f3e01020680dc9afd2808c7e8430a64")
        self.assertEqual(resolve(b, 839999, "runes"), [])
        row, = resolve(b, 840000, "runes")
        self.assertEqual(row["rune_id"], "840000:1")
        self.assertEqual(row["rune"].replace("\u2022", ""), "ZZZZZFEHUZZZZZ")
        self.assertEqual((row["divisibility"], row["amount"]), (2, "11000000000"))
        self.assertIn("cap=1111111", row["details"])

    def test_split_runestone_delta_edicts_and_mint(self):
        ints = [20, 840000, 20, 2, 22, 1, 0, 840000, 2, 2**128-1, 2, 0, 1, 7, 0]
        raw = b"".join(map(varint, ints))
        rows = resolve(block("6a5d"+push(raw[:4])+push(raw[4:]), "51"), 845000, "runes")
        self.assertEqual([r["event"] for r in rows], ["mint", "pointer", "edict", "edict"])
        self.assertEqual(rows[2]["amount"], str(2**128-1))
        self.assertEqual(rows[2]["destination"], 2)
        self.assertEqual(rows[3]["rune_id"], "840000:3")
        self.assertEqual(rows[0]["payload"], raw.hex())
        self.assertTrue(all(set(r) <= set(MODES["runes"]) for r in rows))

    def test_first_runestone_only_and_cenotaphs(self):
        for tail in ("51", "4c", "0180", "0102", "020208", "021601", "021801", "020001",
                     "050000010000", "050001010002", "0402010201", push(varint(1 << 128))):
            with self.subTest(tail=tail):
                row, = resolve(block("6a5d"+tail), 840000, "runes")
                self.assertEqual(row["event"], "cenotaph")
                self.assertTrue(row["flaw"])
        row, = resolve(block("6a5d51", "6a5d"), 840000, "runes")
        self.assertEqual(row["event"], "cenotaph")
        row, = resolve(block("6a5d027f01"), 840000, "runes")
        self.assertEqual(row["event"], "runestone")

    def test_irrelevant_and_truncated_scripts_do_not_break_scan(self):
        for mode in MODES:
            self.assertEqual(resolve(block("51", "6a4d", "", "51210253ae", "6a086162636465666768"),
                                     900000, mode), [])


if __name__ == "__main__":
    unittest.main()
