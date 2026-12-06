'use strict';
// Run the actual editable drafts against in-memory witness scripts, offline.
const assert=require('node:assert/strict');
const path=require('node:path');
const {execFileSync}=require('node:child_process');
global.window=global;
for(const file of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy'])require('../ui/shell/'+file+'.js');

const templates=GatewayAlchemy.templates();
const find=title=>templates.find(t=>t.title===title).recipe;
const brc=find('BRC-20 messages'),metadata=find('Inscription metadata (CBOR)');
const mapping=(text,op)=>JSON.parse(Buffer.from(text.split('\n').find(l=>l.startsWith(op+' ')).slice(op.length+1),'base64url'));
assert.equal(mapping(metadata,'structure').fields[0].type,'concat');
assert.deepEqual(mapping(metadata,'parse cbor').find(f=>f.name==='first_trait').path,['attributes',0,'trait_type']);
assert.equal(mapping(brc,'parse json').find(f=>f.name==='amount').type,'text');
assert.match(brc,/\nfilter protocol eq brc-20\n/);

const families=['BRC-20 index','BRC-420 index','BRC 2.0 index'];
for(const [i,title] of families.entries()){
  const variants=templates.filter(t=>t.parentTitle===title);
  assert.equal(variants.length,[3,2,2][i]);
  assert.deepEqual(GatewayAlchemy.parse(find(title)).bottles,
    variants.flatMap(t=>GatewayAlchemy.parse(t.recipe).bottles));
}
const fields=find('Fields');
assert.deepEqual(GatewayAlchemy.parse(fields).bottles.map(b=>b.path),[['decoded_header'],['transaction_count'],['decoded_tx']]);
for(const {recipe,title} of templates){
  const {bottles,origin}=GatewayAlchemy.parse(recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),recipe,title);
}

const python=String.raw`
import json, sys
from types import SimpleNamespace
import alchemy

def push(data):
    assert len(data) <= 75
    return bytes([len(data)]) + data

def envelope(body=b"", tags=()):
    return b"\x00\x63\x03ord" + b"".join(push(tag) + push(data) for tag, data in tags) + b"\x00" + b"".join(push(body[i:i+45]) for i in range(0,len(body),45)) + b"\x68"

def evaluate(recipe, script, named=False):
    steps, definition = alchemy.plan([s.split() for s in recipe.splitlines()])
    block = SimpleNamespace(transactions=[dict(tx_index=0,txid="ad"*32,coinbase=False)],
        witness=[dict(tx_index=0,input_index=0,item_index=i,data=data,data_offset=80)
                 for i,data in enumerate((script.hex(),"c0"+"00"*32))],header={"block_hash":"bb"*32})
    rows = alchemy.run_block(steps, definition, b"", 800000, block, None, dict(work=500000,out=100000,bytes=32000000))
    if named:
        return [(r["bottle"], r["value"]) for r in rows]
    return [r["value"] for r in rows]

brc, metadata, licenses, program, withdrawals, references, index20, index420, index2, fields = json.load(sys.stdin)
source = "ab"*32 + "i3"
def message(**values):
    return envelope(json.dumps(values).encode())
license_body = message(p="brc-420", op="deploy", id=source, name="Example", max="10", price="0.00000420")
license_row, = evaluate(licenses, license_body + message(p="brc-420", op="mint"))
assert json.loads(license_row)["source_id"] == source
assert json.loads(license_row)["price"] == "0.00000420"
ref = ("/content/" + source).encode()
reference, = evaluate(references, envelope(ref)+envelope(ref+b"extra"))
assert json.loads(reference)["source_id"] == source
calls = evaluate(program, message(p="brc20-prog",op="d",d="00")+message(p="brc20-prog",op="call",c="example",b="AA=="))
assert [json.loads(row)["operation"] for row in calls] == ["d","call"]
withdraw, = evaluate(withdrawals, message(p="brc20-module",op="withdraw",module="BRC20PROG",tick="demo",amt="123"))
assert json.loads(withdraw)["amount"] == "123"
assert not evaluate(withdrawals, message(p="brc20-module",op="withdraw",module="other"))

# A mixed script exercises the boundaries between protocols and rejections.
mixed = (license_body + message(p="brc-420",op="mint") + envelope(ref) + envelope(ref+b"extra")
         + message(p="brc20-prog",op="call",c="example",b="AA==")
         + message(p="brc20-module",op="withdraw",module="other")
         + message(p="brc20-module",op="withdraw",module="BRC20PROG",tick="demo",amt="123"))
for combined, left, right in [(index420,licenses,references),(index2,program,withdrawals)]:
    expected = evaluate(left,mixed,True) + evaluate(right,mixed,True)
    assert len(expected)==2 and evaluate(combined,mixed,True)==expected

# The combined tracker uses one state history and preserves message candidates
# even when a later operation cannot spend the claimed amount.
from test_alchemy_brc20 import ALICE, BOB, block, reveal, KeyedState
steps, definition = alchemy.plan([s.split() for s in index20.splitlines()])
state = KeyedState()
def ledger(height,b):
    for j,w in enumerate(b.witness):
        w["data_offset"] = 80 + j * 300
    rows=alchemy.run_block(steps,definition,b"",height,b,{},dict(work=500000,out=100000,bytes=32000000),state)
    result={}
    for r in rows:
        result.setdefault(r["bottle"],[]).append(json.loads(r["value"]))
    return result
assert not ledger(767429,block(1,("fund",[],[(100,ALICE)]*4)))
b=block(2,("cb",[],[(5000,BOB)]),("a",[("fund",0)],[(90,BOB)]),("b",[("fund",1)],[(90,ALICE)]),
        ("c",[("fund",2)],[(90,ALICE)]),("d",[("fund",3)],[(90,ALICE)]))
reveal(b,1,"deploy",max="5")
reveal(b,2,"mint",amt="5")
reveal(b,3,"transfer",amt="1.5")
reveal(b,4,"transfer",amt="4")
result=ledger(767430,b)
assert [r["operation"] for r in result["brc20_messages"]]==["deploy","mint","transfer","transfer"]
assert [r["event"] for r in result["brc20_events"]]==["deploy","mint","reserve"]
assert [r["available"] for r in result["brc20_balances"]]==["5","3.5"]
sent=ledger(767431,block(3,("cb3",[],[(5000,ALICE)]),("send",[("c",0)],[(90,BOB)])))
assert "brc20_messages" not in sent and [r["event"] for r in sent["brc20_events"]]==["send"]
assert [r["total"] for r in sent["brc20_balances"]]==["3.5","1.5"]

# All three user-selectable fields reproduce the former whole record.
import bitcoin, sources
raw,_=sources.load_height(0)
genesis=bitcoin.parse_block(raw,selected_mainnet_height=0)
def collect(text):
    steps, definition=alchemy.plan([s.split() for s in text.splitlines()])
    rows=alchemy.run_block(steps,definition,raw,0,genesis,None,dict(work=500000,out=100000,bytes=32000000))
    return {r["bottle"]:r["value"] for r in rows}
old=json.loads(collect("blocks\ningredient stored_block\ncollect whole")["whole"])
kept=collect(fields)
assert old==dict(header=json.loads(kept["decoded_header"]),transaction_count=kept["transaction_count"],
                 transactions=[json.loads(kept["decoded_tx"])])

scripts = b"".join(envelope(x) for x in [
    b'{"p":"other","op":"mint","tick":"NOPE"}', b'{"op":"transfer","tick":"NOPE"}', b'{not json',
    b'{"p":"brc-20","op":"mint","tick":"DEMO","amt":"9007199254740993.0001"}'])
messages = evaluate(brc, scripts)
assert len(messages) == 1, messages
message = json.loads(messages[0])
assert (message["protocol"], message["operation"], message["ticker"], message["amount"]) == ("brc-20","mint","DEMO","9007199254740993.0001")
assert evaluate(brc.replace("collect brc20_messages","field amount\ncollect amounts"), scripts) == ["9007199254740993.0001"]

# Indivisible text spans a tag boundary. The body itself is unrelated.
cbor = b"\xa3\x64name\x65Atlas\x67edition\x18\x2a\x6aattributes\x81\xa2\x6atrait_type\x65Color\x65value\x64Gold"
script = envelope(b"other", [(b"\x05",cbor[:9]),(b"\x01",b"text/plain"),(b"\x05",cbor[9:])])
records = evaluate(metadata, script)
assert len(records) == 1, records
record = json.loads(records[0])
assert (record["name"],record["edition"],record["first_trait"],record["first_value"]) == ("Atlas",42,"Color","Gold")
assert evaluate(metadata.replace("collect inscription_metadata","field first_value\ncollect values"), script) == ["Gold"]
assert evaluate(metadata, envelope(cbor)) == []
`;
execFileSync(process.env.PYTHON||'python',['-B','-c',python],{
  cwd:path.join(__dirname,'..','experiment-b'),input:JSON.stringify([brc,metadata,find('BRC-420 deployments'),find('BRC 2.0 messages'),find('BRC 2.0 withdrawals'),find('BRC-420 mint candidates'),...families.map(find),fields]),stdio:['pipe','inherit','inherit']
});
for(const recipe of [brc,metadata,brc.replace('collect brc20_messages','field amount\ncollect amounts'),
  metadata.replace('collect inscription_metadata','field first_value\ncollect values')]){
  const {bottles,origin}=GatewayAlchemy.parse(recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),recipe);
}
console.log('Passed Fields on Genesis, BRC families, CBOR metadata and all '+templates.length+' editor round-trips.');
