"""Recipe-defined keyed updates through real parser and checkpoint paths."""
import json
import tempfile
import unittest

import alchemy
from alchemy_ledger import KeyedState
from engine import Engine
from test_alchemy_ledger import block
from test_alchemy_operations import apply
from test_alchemy_parse import token, spec


CONFIG = token([spec(name, [name], kind) for name, kind in
                (("asset", "text"), ("owner", "text"), ("amount", "text"), ("valid", "bool"), ("op", "text"))])
SOURCE = f"ingredient script_pubkey\nparse json {CONFIG}\n"
BASE = "blocks\nstate from 0\n" + SOURCE


def records(events, steps, *, state=None, height=0):
    outputs = [(1, json.dumps(event).encode().hex()) for event in events]
    data = block(height, ("test", [], outputs))
    return apply(BASE + steps, data, height, state or KeyedState())


def event(op="deposit", amount="7", owner="a", valid=True):
    return dict(op=op, amount=amount, owner=owner, asset="TEST", valid=valid)


class MemoryTests(unittest.TestCase):
    def test_register_first_valid_including_zero_then_resume_and_lookup(self):
        steps = ("memory names first asset amount if valid eq true\ncollect registration\n"
                 "memory names lookup asset -\ncollect latest\nbranch registration\n"
                 "filter memory_applied eq true\nfield owner\ncollect accepted")
        store = {}
        def checkpoint():
            return KeyedState(lambda keys: {k:store.get(k) for k in keys})
        state = checkpoint()
        events = [event(valid=False), event(amount="bad"), event(amount="0", owner="b"), event()]
        result = records(events, steps, state=state)
        self.assertEqual([json.loads(r["value"])["memory_status"] for r in result[:8]],
                         ["skipped","invalid_value","inserted","exists","missing","missing","found","found"])
        self.assertEqual(result[-1]["value"], "b")
        self.assertEqual(len(state.changes), 1)
        store.update(json.loads(json.dumps(state.changes)))
        state = checkpoint()
        result = records([event()], steps, state=state, height=1)
        self.assertEqual(len(result), 2)
        first = json.loads(result[0]["value"])
        self.assertTrue(first["memory_found"])
        self.assertEqual(first["memory_before"], 0)
        self.assertEqual(first["memory_status"], "exists")
        self.assertFalse(state.changes)

    def test_adjacent_rules_follow_source_order_and_isolate_composite_keys(self):
        steps = ("memory funds add asset,owner amount if op eq deposit\n"
                 "memory funds subtract asset,owner amount if op eq spend\ncollect debits\n"
                 "memory funds lookup asset,owner -\nfield memory_after\ncollect current")
        events = [event("spend"), event(), event("spend", "4", "b"), event("spend", "5"),
                  event("spend", "3"), event(amount="11",owner="b"), {"asset":"TEST"}]
        result = records(events, steps)
        self.assertEqual([json.loads(r["value"])["memory_status"] for r in result[:7]],
                         ["insufficient","skipped","insufficient","updated","insufficient","skipped","missing_key"])
        self.assertEqual([r["value"] for r in result[7:]], [0, 7, 0, 2, 2, 11, 0])
        self.assertEqual([r["output_index"] for r in result[7:]], list(range(7)))

    def test_branches_share_one_mutation_and_preserve_large_numbers(self):
        step = "memory funds add asset amount\n"
        steps = (step+"collect changed\nfield memory_before\ncollect previous\nbranch changed\n"
                 "field memory_after\ncollect after\n"+SOURCE+step+"field memory_after\ncollect repeated")
        maximum = str(2**64-1)
        result = records([event(), event(amount=str(2**64-8)), event()], steps)
        self.assertEqual([r["value"] for r in result[3:]], [0,7,maximum,7,maximum,maximum,7,maximum,maximum])
        last = json.loads(result[2]["value"])
        self.assertEqual(last["memory_status"], "overflow")
        self.assertEqual(last["memory_after"], maximum)
        self.assertEqual(last["_alchemy_reader"], "json")

    def test_replace_condition_on_previous_status_and_corrupt_checkpoint(self):
        steps = ("memory source put asset amount\nmemory mirror put asset memory_after "
                 "if memory_applied eq true\nfield memory_after\ncollect balances")
        result = records([event(),event(amount="8"),event(amount="-5")],steps)
        self.assertEqual([r["value"] for r in result], [7,8,8])
        with self.assertRaisesRegex(ValueError,"Invalid memory checkpoint"):
            records([event()],steps,state=KeyedState(lambda keys:dict.fromkeys(keys,False)))

    def test_alias_lookup_before_and_after_write_keeps_row_order(self):
        steps = ("memory names lookup owner -\ncollect prior\n"
                 "memory names first asset amount if valid eq true\ncollect writes\n"
                 "memory names lookup owner -\ncollect current")
        events = [dict(event(owner="later"),asset="early"), dict(event(owner="later"),asset="later"),
                  dict(event(owner="early"),asset="last"), {"asset":"a","amount":"1","valid":True}]
        results = records(events, steps)
        def statuses(name):
            return [json.loads(r["value"])["memory_status"] for r in results if r["bottle"] == name]
        self.assertEqual(statuses("prior"), ["missing","missing","found","missing_key"])
        self.assertEqual(statuses("current"), ["missing","found","found","missing_key"])
        self.assertEqual(statuses("writes"), ["inserted"]*4)

    def test_composite_alias_preserves_namespace_and_first_valid_checkpoint(self):
        steps = ("memory registry first asset,owner amount if valid eq true\ncollect writes\n"
                 "memory registry lookup asset,op -\ncollect queries")
        store = {}
        state = KeyedState(lambda keys: {k:store.get(k) for k in keys})
        events = [event("a", valid=False), event("a","0"), event("a","1"),
                  dict(event("a",valid=False),asset="OTHER")]
        result = records(events, steps, state=state)
        self.assertEqual([json.loads(r["value"])["memory_status"] for r in result],
                         ["skipped","inserted","exists","skipped","missing","found","found","missing"])
        store.update(json.loads(json.dumps(state.changes)))
        resumed = KeyedState(lambda keys: {k:store.get(k) for k in keys})
        row = records([event("a",owner="b",valid=False)],steps,state=resumed,height=1)[1]
        self.assertEqual(json.loads(row["value"])["memory_status"],"found")
        self.assertEqual(json.loads(row["value"])["memory_after"],0)
        self.assertFalse(resumed.changes)

    def test_bad_configuration(self):
        for step in ("memory bad! add asset amount", "memory a lookup asset amount",
                     "memory a first asset valid", "memory a put asset,asset amount",
                     "memory a add asset amount if valid gt true", "memory a put asset missing",
                     "memory a put asset amount\nmemory a put owner amount",
                     "memory a put asset amount\nmemory a lookup valid -",
                     "memory a lookup asset -\nmemory a first valid amount",
                     "memory a put asset amount\nmemory a lookup asset,owner -",
                     "memory a put asset,owner amount\nmemory a lookup owner,asset -",
                     "memory a lookup asset,owner -\nmemory a lookup op,amount -\nmemory a lookup amount,op -",
                     "memory a put asset amount\nfilter valid eq true\nmemory a lookup asset -"):
            with self.subTest(step=step), self.assertRaises(ValueError):
                records([event()],step+"\ncollect c")

    def test_real_blocks_and_required_history(self):
        recipe = ("blocks\nstate from 0\ningredient value_sats\nallocate 5000000000 first first last\n"
                  "memory totals add event length\nfield memory_after\ncollect amounts")
        with tempfile.TemporaryDirectory() as tmp:
            engine = Engine(tmp)
            result = engine.run(recipe, {"mode":"range","start":0,"end":1})
            self.assertEqual([row["value"] for row in result.rows],[5000000000,10000000000])
            with self.assertRaisesRegex(ValueError, "declared height"):
                engine.run(recipe, {"mode":"single","height":1})
            with self.assertRaisesRegex(ValueError, "prior keyed checkpoint"):
                engine.run(recipe, {"mode":"single","height":1},prior_state={})
