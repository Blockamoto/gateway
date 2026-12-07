import json
import unittest

import alchemy
import alchemy_operations as ops
from alchemy_ledger import KeyedState
from test_alchemy_ledger import block


def apply(recipe, data, height, state=None):
    steps, definition = alchemy.plan([line.split() for line in recipe.splitlines()])
    return alchemy.run_block(steps, definition, b"", height, data, {},
                             dict(work=10000, out=5000, bytes=1000000), state)


class OperationsTests(unittest.TestCase):
    def test_codec_pairs_and_invalid_input(self):
        text = "Alchemy \u2728"
        raw = text.encode().hex()
        for codec, source in (("utf8", text), ("base64",raw), ("hex",raw)):
            encoded = ops.convert(source, "encode", codec)
            self.assertEqual(ops.convert(encoded, "decode", codec), source)
        for codec, value in (("utf8","ff"),("hex","a"),("base64","az==")):
            with self.assertRaises(ValueError):
                ops.convert(value, "decode", codec)
        tx = block(0, ("test", [], [(42,raw)]))
        rows = apply("blocks\ningredient script_pubkey\ndecode utf8\nencode utf8\nencode base64\ndecode base64\ncollect again",tx,0)
        self.assertEqual(rows[0]["value"], raw)

    def test_parsed_record_and_tally_across_blocks(self):
        from test_alchemy_parse import token, spec
        fields = token([spec(name, [name], "uint") for name in ("property_id", "amount")])
        script = json.dumps(dict(property_id=31, amount=60000000000)).encode().hex()
        data = block(1, ("cb",[],[]),("a",[],[(0,script)]),("b",[],[(0,script)]))
        recipe = (f"blocks\nstate from 1\ningredient script_pubkey\nparse json {fields}\n"
                  "collect messages\nfield amount\ncollect amounts\nbranch messages\ntally by property_id\ncollect occurrences")
        store = {}
        for h in (1,2):
            state = KeyedState(lambda keys:{key:store.get(key) for key in keys})
            rows = apply(recipe, data, h, state)
            self.assertEqual(json.loads(rows[0]["value"])["property_id"],31)
            self.assertEqual([r["value"] for r in rows[2:]], [60000000000,60000000000,h*2-1,h*2])
            store.update(state.changes)

    def test_shared_spends_and_ranges(self):
        recipe = ("blocks\nstate from 0\ningredient decoded_tx\ntrack prevouts\ncollect funding\n"
                  "ingredient decoded_tx\nledger satline\ncollect satline\n"
                  "ingredient decoded_tx\ntrack brc20_events\ncollect events\n"
                  "ingredient decoded_tx\ntrack brc20_balances\ncollect balances")
        with self.assertRaisesRegex(ValueError, "Retired Alchemy step 'track'"):
            alchemy.plan([line.split() for line in recipe.splitlines()])

    def test_recursive_references_require_explicit_reader(self):
        with self.assertRaisesRegex(ValueError, "Retired Alchemy step 'resolve'"):
            apply("blocks\ningredient decoded_tx\nresolve references\nfield source_id\ncollect refs",None,1)

    def test_reject_invalid_sources(self):
        for body in ("ingredient decoded_tx\ntrack prevouts", "ingredient txid\nresolve runes",
                     "ingredient decoded_tx\nresolve bogus", "ingredient decoded_tx\nresolve omni\ntally by event"):
            with self.assertRaises(ValueError):
                alchemy.plan([line.split() for line in ("blocks\n"+body+"\ncollect test").splitlines()])
