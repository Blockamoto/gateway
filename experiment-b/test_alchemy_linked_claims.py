"""Bounded evidence for generic child claims. No mainnet prefix is assumed."""
import json
import unittest
from types import SimpleNamespace

import alchemy
from legacy_reference import operations as ops
from alchemy_ledger import KeyedState
from engine import instructions
from test_alchemy_ledger import block
from test_alchemy_ord import HEADER, witness, subsidy
from test_alchemy_parse import token
from alchemy_ord import DEFAULT_RULES
from test_alchemy_provenance import PARENT, CHILD, MOVED, ref


RULE = dict(registry_pattern="{district}.bitmap",claim_pattern="{parcel}.{district}.bitmap",
            registry_key="district",item_key="parcel",media="text/plain",start=1)


def recipe(config=RULE, **rules):
    parent = "number_positions " + token({**DEFAULT_RULES, "start":1, "parent_tag":"03",
                                         "names":{"inscription_id":"position_id"}, **rules})
    return ("blocks\nstate from 0\ningredient decoded_tx\n" + parent + "\nlink_claims " + token(config) +
            "\ncollect checks\nfilter claim_valid eq true\ncollect winners")


def claim_rules(config=RULE, **rules):
    lines = instructions(recipe(config, **rules))
    position, kinds = ops.position_config(lines[3][1])
    return ops.claim_config(lines[4][1], position, kinds)[0]


def claim(body, *parents, media=b"text/plain"):
    def push(raw):
        return bytes([len(raw)]).hex() + raw.hex()
    return (HEADER + "0101" + push(media) + "".join("0103"+push(ref(p)) for p in parents)
            + "00" + push(body) + "68")


class LinkedClaimTests(unittest.TestCase):
    def test_checked_child_order_checkpoint_and_target_bounds(self):
        from alchemy_ord import MODES, transition
        rules = dict(DEFAULT_RULES, start=1, parent_tag="03")
        config = claim_rules()
        bad, early, other, second = (c*64 for c in "1234")
        blocks = [
            block(0,("g",[],[(subsidy(0),"51")])),
            block(1,("cb1",[],[(10,"51")]*4+[(subsidy(1)-40,"51")])),
            block(2,("cb2",[],[(subsidy(2),"51")]),
                  (early,[("cb1",0)],[(10,"51")]), (PARENT,[("cb1",1)],[(10,"51")]),
                  (other,[("cb1",2)],[(10,"51")]), (bad,[(other,0)],[(10,"51")]),
                  (MOVED,[(PARENT,0)],[(10,"51")]), (CHILD,[(MOVED,0)],[(10,"51")])),
            block(3,("cb3",[],[(subsidy(3),"51")]), (second,[(CHILD,0)],[(10,"51")]))]
        witness(blocks[2],1,0,claim(b"0.0.bitmap",PARENT))
        witness(blocks[2],2,0,claim(b"0.bitmap",media=b"Text/Plain;charset=unrecognised"))
        witness(blocks[2],3,0,claim(b"0.bitmap"))
        witness(blocks[2],4,0,claim(b"0.0.bitmap",other))
        witness(blocks[2],6,0,claim(b"1.0.bitmap",PARENT)+claim(b"0.0.bitmap",other,PARENT)+
                claim(b"0.4.bitmap",PARENT)+claim(b"00.0.bitmap",PARENT)+
                claim(b"0.0.bitmap\n",PARENT)+claim(b"0.0.bitmap",PARENT,media=b"text/html"))
        witness(blocks[3],1,0,claim(b"0.0.bitmap",PARENT))

        def run(resume):
            rows, state, store = [], KeyedState(), {}
            for h,b in enumerate(blocks):
                if resume:
                    state = KeyedState(lambda keys:{k:store.get(k) for k in keys})
                funding = ops.previous_amounts(b, h, state)
                positions = transition(b, h, state, MODES, {}, funding=funding, ruleset=rules)["inscriptions"]
                for row in positions:
                    row["position_id"] = row.pop("inscription_id")
                rows.extend(ops.linked_claims(positions, config, b, h, state))
                store.update(json.loads(json.dumps(state.changes)))
            return rows
        rows = run(False)
        self.assertEqual(rows, run(True))
        checks = rows
        self.assertEqual([r["claim_status"] for r in checks],
                         ["missing_registration","parent_mismatch","outside_target","accepted","future_target","duplicate"])
        winner, = [r for r in rows if r["claim_valid"]]
        self.assertEqual(winner["registered_id"],PARENT+"i0")
        self.assertEqual(winner["target_count"],1)
        self.assertTrue(winner["parent_matches"])
        self.assertFalse(winner["parent_verified"])  # Additional unrelated claims do not veto the selected one.
        self.assertEqual(checks[-1]["claim_winner_id"],CHILD+"i1")

    def test_physical_order_and_custom_grammar(self):
        settings=dict(RULE,registry_pattern="{height_key}.test",claim_pattern="{ordinal}.{height_key}.test",
                      registry_key="height_key",item_key="ordinal")
        config = claim_rules(settings)
        state = KeyedState()
        def apply(rows,h):
            return ops.linked_claims(rows,config,SimpleNamespace(transactions=[0]),h,state)
        def mark(i,body):
            return dict(body=body.hex(),content_type="text/plain",tx_index=1,
                        position_id=PARENT+"i"+str(i),verified_parents=json.dumps([PARENT+"i2"]))
        apply([],0)
        result=apply([mark(10,b"0.0.test"),mark(2,b"0.test"),mark(1,b"0.0.test"),mark(3,b"0.test")],1)
        self.assertEqual([r["claim_status"] for r in result],["missing_registration","accepted"])
        self.assertEqual(result[-1]["ordinal"],0)
        with self.assertRaisesRegex(ValueError,"Insufficient"):
            apply([],3)
        state.values.pop("tx_count/0")
        with self.assertRaisesRegex(ValueError,"transaction count"):
            apply([mark(4,b"0.0.test")],2)

    def test_invalid_rules_and_incomplete_positions(self):
        for draft in [recipe(dict(RULE,item_key="district")),recipe(dict(RULE,item_key="height")),
                      recipe(dict(RULE,claim_pattern="{parcel}.test")),recipe(dict(RULE,start=0)),
                      recipe(number_from=2),recipe().replace("\nlink_claims", "\nfilter height ge 0\nlink_claims")]:
            with self.assertRaises(ValueError):
                alchemy.plan(instructions(draft))
