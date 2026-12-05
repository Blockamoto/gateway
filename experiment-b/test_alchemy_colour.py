"""Sparse colour checkpoint and FIFO movement vectors."""
import json
import random
import unittest
from unittest.mock import patch

import alchemy_colour as colour
from alchemy_ledger import KeyedState, issuance
from alchemy_operations import previous_amounts
from test_alchemy_ledger import block

A, B, C, D, E, F = [f"{n:064x}" for n in range(1,7)]
CONFIG = dict(txid=A, vout=0, start=2, length=6, label="paint")
S = "51"


class ColourTests(unittest.TestCase):
    def setUp(self):
        self.store = {}

    def step(self, height, b, *configs, policy=colour.DEFAULT):
        state = KeyedState(lambda keys: {k:self.store.get(k) for k in keys})
        funding = previous_amounts(b, height, state)
        rows = []
        for config in configs or [CONFIG]:
            rows.extend(colour.transition(b,height,state,config,funding,policy=policy))
        for record in rows:
            self.assertEqual(set(record),set(colour.KINDS if policy == colour.DEFAULT else colour.ORDERED_KINDS))
        for key,value in json.loads(json.dumps(state.changes)).items():
            if value is None:
                self.store.pop(key,None)
            else:
                self.store[key] = value
        return rows

    def seed(self, *configs):
        return self.step(1,block(1,(A,[],[(10,S),(5,S),(1,S)])),*configs)

    def test_arbitrary_block_seed_without_funding(self):
        b = block(800000,(A,[],[(10,S)]))
        row, = colour.seeds(b,800000,dict(CONFIG,length=None))
        self.assertEqual((row["origin_offset"],row["length"],row["label"]),(2,8,"paint"))
        self.assertEqual(row["outpoint"],A+":0")
        self.assertEqual(row["source_outpoint"],row["origin_outpoint"])
        self.assertEqual(colour.seeds(b,0,CONFIG),[])
        self.assertEqual(colour.seeds(b,800000,dict(CONFIG,txid=C)),[])
        self.assertEqual(self.seed(),colour.seeds(b,1,CONFIG))
        for kw in [dict(start=10),dict(start=9,length=2),dict(vout=1)]:
            with self.assertRaises(ValueError):
                colour.seeds(b,800000,dict(CONFIG,**kw))

    def test_real_seed_branches_and_propagation(self):
        import bitcoin
        import sources
        from engine import Engine
        import tempfile
        coin = bitcoin.parse_block(sources.load_height(1)[0], selected_mainnet_height=1).transactions[0]
        recipe = f"""blocks
state from 0
ingredient decoded_tx
mark {coin["txid"]} 0 1 * red
collect seed
branch seed
propagate
collect moves
branch moves
field length
collect length"""
        with tempfile.TemporaryDirectory() as tmp:
            rows = Engine(tmp).run(recipe,dict(mode="range", start=0, end=1)).rows
        self.assertEqual([r["bottle"] for r in rows],["seed","moves","length"])
        self.assertEqual(rows[0]["value"],rows[1]["value"])
        self.assertEqual(rows[2]["value"],4_999_999_999)

    def test_policy_directions_fee_and_sparse_origins(self):
        from test_alchemy_allocation import POLICIES, reference
        for policy in POLICIES:
            with self.subTest(policy=policy):
                self.store.clear()
                # Select a slice of the second input, preceded by unmarked
                # sats, with a zero-sized destination and fees on either end.
                config = dict(CONFIG,start=0,length=9)
                self.step(1,block(1,(A,[],[(10,S),(2,S)])),config,policy=policy)
                start,end = issuance(2)
                b = block(2,(D,[],[(end-start,S),(4,S)]),(B,[(A,1),(A,0)],[(3,S),(0,S),(5,S)]))
                rows = self.step(2,b,config,policy=policy)
                destinations = [[None]*3,[],[None]*5,[None]*4]
                for row in rows:
                    i = 3 if row["location"] == "coinbase" else int(row["outpoint"].split(":")[1])
                    self.assertEqual(row["source_outpoint"],A+":0")
                    self.assertEqual(row["source_offset"],row["origin_offset"])
                    self.assertEqual(row.get("source_step",1),row.get("origin_step",1))
                    if i == 3:
                        self.assertEqual(row["outpoint"],D+":1")
                        self.assertEqual(row.get("source_step",1),1)
                    for j in range(row["length"]):
                        dest = row["offset"] + j
                        self.assertIsNone(destinations[i][dest])
                        destinations[i][dest] = (0,row["origin_offset"]+j*row.get("origin_step",1))
                self.assertEqual(destinations,reference(12,[3,0,5],[(2,9)],policy))

    def test_two_reversals_checkpoint_and_recombination(self):
        policy = ("last","first","last")
        self.step(1,block(1,(A,[],[(10,S)])),CONFIG,policy=policy)
        b = block(2,(D,[],[]),(B,[(A,0)],[(5,S),(5,S)]))
        rows = self.step(2,b,CONFIG,policy=policy)
        self.assertEqual([(r["offset"],r["origin_offset"],r["origin_step"]) for r in rows],
                         [(2,7,-1),(0,4,-1)])
        self.assertEqual(self.store["colour/paint/"+B+":0"],[[2,3,7,-1]])
        self.assertEqual(self.store["colour/paint/seed"]["policy"],list(policy))
        c = block(3,(E,[],[]),(C,[(B,0),(B,1)],[(10,S)]))
        with self.assertRaisesRegex(ValueError,"different allocation"):
            self.step(3,c,CONFIG)
        rows = self.step(3,c,CONFIG,policy=policy)
        self.assertEqual([(r["source_outpoint"],r["source_offset"],r["source_step"],
                           r["origin_offset"],r["origin_step"]) for r in rows],
                         [(B+":1",2,-1,2,1),(B+":0",4,-1,5,1)])
        self.assertEqual(self.store["colour/paint/"+C+":0"],[[2,6,2]])
        self.assertEqual(self.store["colour/paint/seed"]["live"],1)

    def test_reversed_marks_in_first_fee_keep_source_order(self):
        policy = ("last","last","first")
        self.step(1,block(1,(A,[],[(10,S)])),CONFIG,policy=policy)
        self.step(2,block(2,(D,[],[]),(B,[(A,0)],[(10,S)])),CONFIG,policy=policy)
        start,end = issuance(3)
        b = block(3,(E,[],[(end-start,S),(3,S)]),(C,[(B,0)],[(5,S)]))
        move, fee, lost = self.step(3,b,CONFIG,policy=policy)
        self.assertEqual((move["origin_offset"],move["origin_step"],move["length"]),(2,1,3))
        self.assertEqual((fee["source_step"],fee["source_offset"],fee["origin_step"],
                          fee["origin_offset"],fee["length"]),(1,2,-1,7,1))
        self.assertEqual((lost["source_step"],lost["origin_step"],lost["origin_offset"],lost["length"]),
                         (1,-1,6,2))

    def test_default_legacy_shape_and_coalescing_descending_fragments(self):
        row, = self.seed()
        self.assertEqual(set(row),set(colour.KINDS))
        self.assertNotIn("policy",self.store["colour/paint/seed"])
        self.assertEqual(self.store["colour/paint/"+A+":0"],[[2,6,2]])
        target = []
        colour._append(target,2,2,8,-1)
        colour._append(target,4,3,6,-1)
        colour._append(target,7,1,3,1)
        self.assertEqual(target,[[2,5,8,-1],[7,1,3]])

    def test_colour_and_full_range_ledger_agree_across_hops(self):
        from alchemy_ledger import transition as ledger
        from test_alchemy_allocation import POLICIES
        base = issuance(1)[0]
        # Compare the sparse interval projection to exact sat positions with
        # unmarked amounts preceding a spend and fees going to coinbase.
        for policy in POLICIES:
            with self.subTest(policy=policy):
                state = KeyedState()
                cb2 = issuance(2)[1]-issuance(2)[0]
                cb3 = issuance(3)[1]-issuance(3)[0]
                for h,b in enumerate([
                    block(1,(A,[],[(10,S),(5,S)])),
                    block(2,(D,[],[(cb2,S),(3,S)]),(B,[(A,1),(A,0)],[(6,S),(6,S)])),
                    block(3,(E,[],[(cb3,S),(2,S)]),(C,[(B,1),(B,0)],[(10,S)])),
                ],1):
                    rows = ledger(b,h,state,{"spends","sat_ranges"},{},policy=policy)
                    funding = {(r["tx_index"],r["input_index"]):r["_fields"] for r in rows["spends"]}
                    coloured = colour.transition(b,h,state,CONFIG,funding,policy=policy)
                    expected,actual = {},{}
                    for out in b.outputs:
                        if out["value_sats"] > 20:
                            continue  # omit the subsidy-only output
                        point = out["txid"]+":"+str(out["output_index"])
                        offset = 0
                        for part in state.values["coin/"+point]["ranges"]:
                            lo,hi = part[:2]
                            sats = range(lo,hi) if len(part)==2 or part[2]==1 else range(hi-1,lo-1,-1)
                            for sat in sats:
                                if base+2 <= sat < base+8:
                                    expected[(point,offset)] = sat-base
                                offset += 1
                    for item in coloured:
                        for j in range(item["length"]):
                            actual[(item["outpoint"],item["offset"]+j)] = item["origin_offset"]+j*item.get("origin_step",1)
                    self.assertEqual(actual,expected)

    def test_validation(self):
        for kw in [dict(start=-1),dict(length=0),dict(length=True),dict(start=True),
                   dict(vout=2**32),dict(vout=-1),dict(vout=True),dict(txid="AA"*32),
                   dict(label="invalid-name"),dict(label=""),dict(length=colour.MAX_MONEY),
                   dict(start=colour.MAX_MONEY,length=None)]:
            with self.assertRaises(ValueError):
                colour.validate(dict(CONFIG,**kw))
        value = colour.MAX_MONEY
        c = dict(CONFIG,start=0,length=value)
        self.assertEqual(colour.mark(dict(txid=A,output_index=0,value_sats=value),c),[0,value,0])

    def test_same_block_split_merge_and_checkpoint(self):
        self.seed()
        b = block(2,(D,[],[(10,S)]),
                  (B,[(A,1),(A,0)],[(7,S),(0,S),(2,S),(6,S)]),
                  (C,[(B,2),(B,3)],[(8,S)]))
        rows = self.step(2,b)
        self.assertEqual([(r["outpoint"],r["offset"],r["length"],r["origin_offset"]) for r in rows],
                         [(B+":2",0,2,2),(B+":3",0,4,4),(C+":0",0,2,2),(C+":0",2,4,4)])
        self.assertEqual([r["source_offset"] for r in rows],[2,4,0,0])
        self.assertEqual(self.store["colour/paint/"+C+":0"],[[0,6,2]])
        self.assertEqual([k for k in self.store if k.startswith("colour/paint/") and not k.endswith("/seed")],
                         ["colour/paint/"+C+":0"])
        r, rest = self.step(3,block(3,(F,[],[]),(E,[(C,0)],[(2,"6a"),(6,S)])))
        self.assertEqual(rest["length"],4)
        self.assertEqual((r["location"],r["length"]),("burned",2))
        self.assertEqual(self.store["colour/paint/"+E+":1"],[[0,4,4]])

    def test_reverse_merge_does_not_reorder_or_collapse_origin(self):
        self.seed()
        b = block(2,(D,[],[]),(B,[(A,0)],[(5,S),(5,S)]),(C,[(B,1),(B,0)],[(10,S)]))
        self.step(2,b)
        self.assertEqual(self.store["colour/paint/"+C+":0"],[[0,3,5],[7,3,2]])
        self.assertEqual(self.store["colour/paint/seed"]["live"],2)

    def test_preceding_fees_coinbase_split_and_unclaimed(self):
        self.seed()
        a,b = issuance(2)
        subsidy = b-a
        b = block(2,(D,[],[(subsidy+3,S),(1,S)]),
                  (B,[(A,1)],[(3,S)]),   # two unmarked fee sats
                  (C,[(A,0)],[(4,S)]))   # two marked output sats and four marked fee sats
        rows = self.step(2,b)
        self.assertEqual([(r["event"],r["offset"],r["length"],r["source_offset"]) for r in rows],[
            ("move",2,2,2),("fee_to_coinbase",subsidy+2,1,4),("fee_to_coinbase",0,1,5),("lost",0,2,6)])
        self.assertEqual(sum(r["length"] for r in rows),6)
        self.assertEqual(rows[1]["tx_index"],0)
        self.assertEqual(rows[1]["txid"],D)
        self.assertEqual(rows[2]["location"],"coinbase")
        self.assertEqual(self.store["colour/paint/"+D+":1"],[[0,1,5]])
        self.assertEqual(self.store["colour/paint/seed"]["live"],3)
        r, = self.step(3,block(3,(F,[],[]),(E,[(D,1)],[(1,S)])))
        self.assertEqual((r["origin_offset"],r["source_offset"],r["source_outpoint"]),(5,0,D+":1"))

    def test_seed_normal_transaction_then_spend_same_block(self):
        self.step(1,block(1,(B,[],[(10,S)])))
        self.assertFalse(any(k.startswith("colour/") for k in self.store))
        b = block(2,(F,[],[]),(A,[(B,0)],[(10,S)]),(C,[(A,0)],[(10,"6a")]))
        seed, burn = self.step(2,b)
        self.assertEqual([seed],colour.seeds(b,2,CONFIG))
        self.assertEqual((burn["location"],burn["length"]),("burned",6))
        self.assertEqual(self.store["colour/paint/seed"]["live"],0)
        self.assertEqual([k for k in self.store if k.startswith("colour/")],["colour/paint/seed"])

    def test_disjoint_labels_and_missing_inputs(self):
        other = dict(CONFIG,label="blue",start=0,length=None)
        self.seed(CONFIG,other)
        self.assertEqual(self.store["colour/blue/"+A+":0"],[[0,10,0]])
        self.assertEqual(self.store["colour/paint/"+A+":0"],[[2,6,2]])
        b = block(2,(D,[],[]),(B,[(A,0)],[(10,S)]))
        with self.assertRaisesRegex(ValueError,"funding input"):
            colour.transition(b,2,KeyedState(lambda keys:self.store.copy()),CONFIG,{})
        with self.assertRaisesRegex(ValueError,"different seed"):
            self.step(2,b,dict(CONFIG,start=1))
        rows = self.step(2,b,other,CONFIG)
        self.assertEqual([(r["label"],r["length"]) for r in rows],[("blue",10),("paint",6)])

    def test_limit_fails_without_changing_colour_checkpoint(self):
        self.seed()
        before = json.dumps(self.store)
        b = block(2,(D,[],[]),(B,[(A,0)],[(5,S),(5,S)]))
        with patch.object(colour,"MAX_MOVES",1), self.assertRaisesRegex(ValueError,"Too many"):
            self.step(2,b)
        self.assertEqual(json.dumps(self.store),before)

    def test_fragment_arithmetic_matches_small_independent_sat_model(self):
        rng = random.Random(980)
        for _ in range(300):
            sizes = [rng.randrange(8) for _ in range(rng.randrange(1,15))]
            start = rng.randrange(35)
            length = rng.randrange(1,40)
            outputs = [dict(output_index=i,value_sats=v) for i,v in enumerate(sizes)]
            expected = [(i,j) for i,n in enumerate(sizes) for j in range(n)]
            expected += [(None,j) for j in range(start+length)]
            expected = expected[start:start+length]
            got = []
            for out, (offset,n,point,source,origin) in colour.propagate([(start,length,"src",7,80)],outputs):
                self.assertEqual((source,origin,point),(7+len(got),80+len(got),"src"))
                got.extend([(out["output_index"] if out else None,offset+k) for k in range(n)])
            self.assertEqual(got,expected)


if __name__ == "__main__":
    unittest.main()
