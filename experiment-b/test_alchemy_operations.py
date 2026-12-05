import json
import unittest

import alchemy
import alchemy_operations as ops
from alchemy_ledger import KeyedState
from test_alchemy_ledger import block
from test_alchemy_brc20 import reveal, ALICE, BOB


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

    def test_omni_record_and_tally_across_blocks(self):
        script = "6a146f6d6e69000000000000001f0000000df8475800"
        data = block(1, ("cb",[],[]),("a",[],[(0,script)]),("b",[],[(0,script)]))
        recipe = ("blocks\nstate from 1\ningredient decoded_tx\nresolve omni\nfilter event eq simple_send\n"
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
        a = block(1, ("fund",[],[(100,ALICE)]*3))
        b = block(2, ("cb",[],[(5000000030,BOB)]),
                  ("deploy",[("fund",0)],[(90,ALICE)]),("mint",[("fund",1)],[(90,ALICE)]),
                  ("reserve",[("fund",2)],[(90,ALICE)]))
        reveal(b,1,"deploy",max="100")
        reveal(b,2,"mint",amt="7")
        reveal(b,3,"transfer",amt="3")
        c = block(3, ("cb3",[],[(5000000000,ALICE)]),("spend",[("reserve",0)],[(90,BOB)]))
        store = {}
        for h, data in enumerate((a,b,c),1):
            keyed = KeyedState(lambda keys:{k:store.get(k) for k in keys})
            rows = apply(recipe,data,h,keyed)
            store.update(json.loads(json.dumps(keyed.changes)))
            self.assertFalse(any(k.startswith("brc20/coin/") for k in store))
        def records(name):
            return [json.loads(r["value"]) for r in rows if r["bottle"]==name]
        self.assertEqual(records("funding")[0]["previous_txid"],"reserve")
        self.assertEqual(records("funding")[0]["txid"],"spend")
        self.assertEqual(records("satline")[0]["source_outpoint"],"reserve:0")
        self.assertEqual(records("events")[0]["event"],"send")
        self.assertEqual([r["available"] for r in records("balances")],["4","3"])

    def test_recursive_references(self):
        data = block(1, ("cb",[],[]),("a",[],[]))
        reference = "a"*64+"i3"
        reveal(data,1,"",raw=("/content/"+reference).encode())
        for item in data.witness:
            item["data_offset"] = 0
        rows = apply("blocks\ningredient decoded_tx\nresolve references\nfield source_id\ncollect refs",data,1)
        self.assertEqual([r["value"] for r in rows],[reference])

    def test_reject_invalid_sources(self):
        for body in ("ingredient decoded_tx\ntrack prevouts", "ingredient txid\nresolve runes",
                     "ingredient decoded_tx\nresolve bogus", "ingredient decoded_tx\nresolve omni\ntally by event"):
            with self.assertRaises(ValueError):
                alchemy.plan([line.split() for line in ("blocks\n"+body+"\ncollect test").splitlines()])
