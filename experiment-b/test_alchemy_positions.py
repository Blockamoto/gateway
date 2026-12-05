"""Positions can carry arbitrary records. Numbering uses only selected rules."""
import unittest

from alchemy_ledger import KeyedState
from alchemy_ord import DEFAULT_RULES, MODES, rules, transition
from alchemy_positions import follow
from test_alchemy_ledger import block
from test_alchemy_ord import TEXT, EVEN, HEADER, POINTER, subsidy, witness


class PositionTests(unittest.TestCase):
    def test_non_script_labels_share_an_offset_then_move_through_fees(self):
        # Plain labels, with no envelopes or knowledge of any inscription field.
        store = KeyedState()
        observed = []

        def create(label, tx, vin, ordinal, index, previous, value):
            return label, [label], True

        def settle(*args):
            observed.append(args)

        h = 20
        b = block(h, ("reward", [], [(subsidy(h)+2, "51")]),
                  ("a", [("fund",0)], [(10,"51")]),
                  ("b", [("a",0)], [(8,"51")]))
        follow(b,h,store,{(1,0):{"value_sats":10}, (2,0):{"value_sats":10}},
               {1:{0:[(9,"x"), (9,"y"), (2,"z")]}}, "label/", active=True, create=create,
               merge=lambda a,b: a+b, settle=settle)
        self.assertEqual(observed,[("z","output","a:0",2),("x","output","a:0",9),("y","output","a:0",9)])
        self.assertEqual(store.values["label/out/b:0"], [[2,"z"]])
        self.assertEqual(store.values["label/out/reward:0"], [[subsidy(h)+1,"x","y"]])
        self.assertIsNone(store.values["label/out/a:0"])

    def setUp(self):
        self.store = KeyedState()

    def run_rules(self,h,script,**kwargs):
        tx="reveal"+str(h)
        b=block(h,("cb",[],[(subsidy(h),"51")]), (tx,[("fund",0)],[(10,"51")]))
        witness(b,1,0,script)
        config={**DEFAULT_RULES, "start":1, "cutoff":4, **kwargs}
        return transition(b,h,self.store,MODES,{},funding={(1,0):{"value_sats":10}},ruleset=config)["inscriptions"]

    def test_custom_activation_cutoff_and_sequence(self):
        self.assertEqual(self.run_rules(0,TEXT),[])
        a,b = self.run_rules(3,TEXT+TEXT, sequence="down")
        c,d = self.run_rules(4,TEXT+TEXT, sequence="down")
        self.assertEqual([r["sequence_number"] for r in (a,b,c,d)],[-1,-2,-3,-4])
        self.assertEqual([r["inscription_number"] for r in (a,b,c,d)],[0,-1,1,2])
        self.assertTrue(b["cursed"] and d["vindicated"])

    def test_precedence_and_counters(self):
        a,b = self.run_rules(2,TEXT+EVEN, flags=["not_at_offset_zero","unrecognized_even_field"],
                             regular="down", flagged="up")
        self.assertEqual(a["inscription_number"],-1)
        self.assertEqual(b["inscription_number"],0)
        self.assertEqual(b["curse"],"not_at_offset_zero")
        self.store = KeyedState()
        a,b = self.run_rules(2,TEXT+TEXT, flagged="up")
        self.assertEqual((a["inscription_number"],b["inscription_number"]), (0,1))
        self.store = KeyedState()
        a,b = self.run_rules(2,TEXT+TEXT, flags=[])
        self.assertEqual(b["curse"],"")
        self.assertEqual(b["inscription_number"],1)

    def test_marker_and_configured_tags(self):
        custom="006303616263010401060108017800017968"
        item, = self.run_rules(2, TEXT+custom, marker="616263",pointer_tag="04",media_tag="08")
        self.assertEqual((item["offset"],item["content_type"],item["body"]), (6,"x","79"))
        self.assertEqual(item["curse"],"pointer")

    def test_numbering_gate_retains_fee_positions(self):
        config = dict(DEFAULT_RULES, start=1, number_from=2, regular_first="100",
                      flagged_first="-50", sequence_first="9007199254740993")
        earlier = block(1, ("miner", [], [(subsidy(1),"51"), (10,"51")]),
                        ("early", [("fund",0)], [(0,"51")]))
        witness(earlier,1,0,TEXT+EVEN)
        def run(b,h):
            return transition(b,h,self.store,MODES,{},funding={(1,0):{"value_sats":10}},
                              ruleset=config)["inscriptions"]
        self.assertEqual(run(earlier,1),[])
        self.assertEqual(self.store.values["ord/out/miner:1"], [[0,1,False]])
        self.assertFalse(any(self.store.values.get("ord/"+k) for k in ("sequence","blessed","cursed")))
        # Unbound offsets describe locations, independent of display numbering.
        self.assertEqual(self.store.values["ord/unbound"],1)
        later = block(2, ("miner2", [], [(subsidy(2),"51")]),
                      ("later", [("miner",1)], [(10,"51")]))
        witness(later,1,0,TEXT+EVEN)
        a,b = run(later,2)
        self.assertEqual(a["curse"],"reinscription")
        self.assertEqual((a["inscription_number"],b["inscription_number"]),(-50,-51))
        self.assertEqual((a["sequence_number"],b["sequence_number"]),(9007199254740993,9007199254740994))
        self.assertEqual((b["location"], b["offset"]), ("unbound",1))

    def test_explicit_starts_and_direction_sharing(self):
        a,b = self.run_rules(1,TEXT+TEXT,regular_first="80",flagged_first="80",flagged="up",
                             sequence="down",sequence_first="100")
        self.assertEqual([a["inscription_number"],b["inscription_number"]],[80,81])
        self.assertEqual([a["sequence_number"],b["sequence_number"]],[100,99])
        self.store = KeyedState()
        a,b = self.run_rules(2,TEXT+TEXT,regular="down",flagged="up",regular_first="-9223372036854775808",
                             flagged_first="9223372036854775807")
        self.assertEqual([a["inscription_number"],b["inscription_number"]],[-2**63,2**63-1])
        self.assertEqual(rules(dict(DEFAULT_RULES,number_from=0,regular_first="0",flagged_first="-1",
                                    sequence_first="0")),DEFAULT_RULES)

    def test_reject_overlaps_and_malformed_starts(self):
        for patch in (dict(number_from=-1),dict(number_from=False),dict(number_from=2**31),
                      dict(regular_first=0),dict(sequence_first="1.0"),dict(regular_first="-0"),
                      dict(sequence_first="001"),dict(sequence_first="9223372036854775808"),
                      dict(flagged_first="-9223372036854775809"),dict(regular_first="3", flagged_first="3"),
                      dict(regular_first="-1", flagged_first="10"),dict(flagged="up", flagged_first="1"),
                      dict(regular="down", flagged="up",regular_first="10",flagged_first="5")):
            with self.subTest(patch=patch), self.assertRaises(ValueError):
                rules(dict(DEFAULT_RULES,**patch))

    def test_invalid_config(self):
        for patch in (dict(marker=""),dict(marker="aa"*521),dict(marker="xyz"),dict(pointer_tag="01"),
                      dict(media_tag="12"*33),dict(flags=["bad"]),dict(flags=["pointer","pointer"]),
                      dict(flags="pointer"),dict(start=True),dict(cutoff=-1),dict(sequence="left"),dict(other=1)):
            with self.subTest(patch=patch), self.assertRaises(ValueError):
                rules({**DEFAULT_RULES,**patch})
        self.assertEqual(rules({k:v for k,v in DEFAULT_RULES.items() if not k.endswith("_tag")}), DEFAULT_RULES)


if __name__ == "__main__":
    unittest.main()
