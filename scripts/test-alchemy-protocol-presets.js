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

const python=String.raw`
import json, sys
from types import SimpleNamespace
import alchemy

def push(data):
    assert len(data) <= 75
    return bytes([len(data)]) + data

def envelope(body=b"", tags=()):
    return b"\x00\x63\x03ord" + b"".join(push(tag) + push(data) for tag, data in tags) + b"\x00" + b"".join(push(body[i:i+45]) for i in range(0,len(body),45)) + b"\x68"

def evaluate(recipe, script):
    steps, definition = alchemy.plan([s.split() for s in recipe.splitlines()])
    block = SimpleNamespace(transactions=[dict(tx_index=0,txid="ad"*32,coinbase=False)],
        witness=[dict(tx_index=0,input_index=0,item_index=i,data=data,data_offset=80)
                 for i,data in enumerate((script.hex(),"c0"+"00"*32))],header={"block_hash":"bb"*32})
    rows = alchemy.run_block(steps, definition, b"", 800000, block, None, dict(work=500000,out=100000,bytes=32000000))
    return [r["value"] for r in rows]

brc, metadata, licenses, program, withdrawals, references = json.load(sys.stdin)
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
  cwd:path.join(__dirname,'..','experiment-b'),input:JSON.stringify([brc,metadata,find('BRC-420 deployments'),find('BRC 2.0 messages'),find('BRC 2.0 withdrawals'),find('BRC-420 mint candidates')]),stdio:['pipe','inherit','inherit']
});
for(const recipe of [brc,metadata,brc.replace('collect brc20_messages','field amount\ncollect amounts'),
  metadata.replace('collect inscription_metadata','field first_value\ncollect values')]){
  const {bottles,origin}=GatewayAlchemy.parse(recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),recipe);
}
console.log('BRC-20 and CBOR recipes passed parsing, filtering, joined tag bytes, field branches and editor round-trips.');
