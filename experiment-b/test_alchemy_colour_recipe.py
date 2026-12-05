"""Exercise Mark, Propagate and the surrounding recipe machinery."""
import json
import tempfile
import unittest

import alchemy
import alchemy_colour
import bitcoin
import sources
from alchemy_ledger import KeyedState
from engine import Engine, instructions
from test_alchemy_ledger import block

BLUE = "ab"*32
SEED = "ingredient decoded_tx\nmark " + BLUE + " 0 0 * blue"
BLOCK_ONE = "0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098"


class ColourRecipeTests(unittest.TestCase):
    def test_real_seeds(self):
        recipe = "blocks\n"+SEED.replace(BLUE,BLOCK_ONE)+"\ncollect blue"
        with tempfile.TemporaryDirectory() as tmp:
            engine = Engine(tmp)
            result = engine.run(recipe, dict(mode="single",height=1))
            self.assertEqual(json.loads(result.rows[0]["value"])["length"],5000000000)
            tracking = recipe.replace("blocks\n","blocks\nstate from 0\n").replace("0 * blue","0 1000 blue")
            tracking += "\npropagate\nfield length\ncollect length"
            result = engine.run(tracking,dict(mode="range",start=0,end=1))
            self.assertEqual(result.rows[-1]["value"],1000)

    def test_shared_ledger_and_two_labels(self):
        recipe = ("blocks\nstate from 0\n"+SEED+"\ncollect initial\npropagate\ncollect blue\n"
                  "ingredient decoded_tx\ntrack prevouts\ncollect funding\n"
                  "branch initial\npropagate\nfilter event eq move\nfield length\nsum by block\ncollect moved\n"+
                  SEED.replace("0 * blue","50 60 red")+"\npropagate\nbetween 2 *\ncollect red")
        steps,spec = alchemy.plan(instructions(recipe))
        blocks = [block(1,(BLUE,[],[(1000,"51"),(300,"51")])),
                  block(2,("cb",[],[(5000000050,"51")]),("spending",[(BLUE,1),(BLUE,0)],[(500,"51"),(750,"51")]))]
        saved = {}
        for h,b in enumerate(blocks,1):
            state = KeyedState(lambda keys:{key:saved.get(key) for key in keys})
            rows = alchemy.run_block(steps,spec,b"",h,b,{},dict(work=2000,out=1000,bytes=1000000),state)
            saved.update(json.loads(json.dumps(state.changes)))
            if h==1:
                self.assertFalse(any(r["bottle"]=="red" for r in rows))
        def results(name):
            return [json.loads(row["value"]) for row in rows if row["bottle"]==name]
        blue = results("blue")
        self.assertEqual([(r["offset"],r["origin_offset"],r["length"]) for r in blue],
                         [(300,0,200),(0,200,750),(5000000000,950,50)])
        self.assertEqual(results("red")[0]["offset"],350)
        self.assertEqual(results("red")[0]["length"],60)
        self.assertEqual(next(r["value"] for r in rows if r["bottle"]=="moved"),950)
        self.assertFalse(any(k.startswith("amount/") for k in saved))

    def test_plan_rejects_ambiguous_or_invalid_marks(self):
        for body in [SEED+"\nfilter event eq seed\npropagate",SEED+"\npropagate\npropagate",
                     SEED+"\npropagate\ncollect one\n"+SEED.replace("0 *","1 *")+"\npropagate",
                     SEED.replace("0 *","0 0")+"\npropagate",SEED.replace(BLUE,"ab")+"\npropagate"]:
            with self.assertRaises(ValueError):
                alchemy.plan(instructions("blocks\nstate from 0\n"+body+"\ncollect result"))

    def test_mainnet_ordered_split(self):
        if not (sources.FIXTURES/"908657.raw").exists():
            self.skipTest("Pinned modern block is unavailable")
        b=bitcoin.parse_block(sources.load_height(908657)[0],selected_mainnet_height=908657)
        first,second=b.transactions[26:28]
        self.assertEqual(first["txid"],"9d3fdbcb31ca4711bc72238a92ac822d4ed2014103956cfb4c634cce1de417ff")
        seed=next(o for o in b.outputs if o["tx_index"]==26 and o["output_index"]==1)
        inputs=[r for r in b.inputs if r["tx_index"]==27]
        self.assertEqual([(i["prev_txid"],i["prev_vout"]) for i in inputs],[(first["txid"],1)])
        outputs=[r for r in b.outputs if r["tx_index"]==27]
        config=dict(txid=first["txid"],vout=1,start=5913873401,length=100,label="blue")
        start,n,origin=alchemy_colour.mark(seed,config)
        moves=list(alchemy_colour.propagate([(start,n,"seed",start,origin)],outputs))
        self.assertEqual([(out["output_index"],f[0],f[1],f[-1]) for out,f in moves],
                         [(0,5913873401,50,5913873401),(1,0,50,5913873451)])
