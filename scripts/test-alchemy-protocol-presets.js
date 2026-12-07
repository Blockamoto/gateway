'use strict';
// Run the actual editable drafts against in-memory witness scripts, offline.
const assert=require('node:assert/strict');
const path=require('node:path');
const {execFileSync}=require('node:child_process');
global.window=global;
for(const file of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy'])require('../ui/shell/'+file+'.js');

const templates=GatewayAlchemy.templates();
const {active,retired}=require('./test-alchemy-catalogue');
assert.deepEqual(templates.map(t=>t.title).sort(),[...active].sort());
for(const [title,recipe] of Object.entries(retired))assert.throws(()=>GatewayAlchemy.parse(recipe),undefined,title);
const find=title=>templates.find(t=>t.title===title).recipe;
const brc=find('BRC-20 messages'),metadata=find('Inscription metadata (CBOR)');
const mapping=(text,op)=>JSON.parse(Buffer.from(text.split('\n').find(l=>l.startsWith(op+' ')).slice(op.length+1),'base64url'));
assert.equal(mapping(metadata,'structure').fields[0].type,'concat');
assert.deepEqual(mapping(metadata,'parse cbor').find(f=>f.name==='first_trait').path,['attributes',0,'trait_type']);
assert.equal(mapping(brc,'parse json').find(f=>f.name==='amount').type,'text');
assert.match(brc,/\nfilter protocol eq brc-20\n/);

const families=['BRC-420 index','BRC 2.0 index'];
for(const title of families){
  const variants=templates.filter(t=>t.parentTitle===title);
  assert.equal(variants.length,2);
  assert.deepEqual(GatewayAlchemy.parse(find(title)).bottles,
    variants.flatMap(t=>GatewayAlchemy.parse(t.recipe).bottles));
}
const fields=find('Fields');
const wire=GatewayAlchemy.parse(fields).bottles;
assert.deepEqual([...new Set(wire.map(b=>b.path[0]))],['decoded_header','transaction_count','decoded_tx']);
assert.equal(wire.length,24);
assert(wire.every(b=>b.suffix===(b.name==='transaction_count'?'':'field '+b.name)));
for(const {recipe,title} of templates){
  const {bottles,origin}=GatewayAlchemy.parse(recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),recipe,title);
}

const python=String.raw`
import json, sys
from types import SimpleNamespace
import alchemy, alchemy_ledger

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
    return alchemy.run_block(steps, definition, b"", 800000, block, None,
        dict(work=500000,out=100000,bytes=32000000), alchemy_ledger.KeyedState())

# Reassemble optional fields by the original match position. Never zip lists.
def records(recipe, script):
    names={parts[1]:parts[3] for line in recipe.splitlines() if (parts:=line.split())[0]=="collect"}
    groups={}
    for row in evaluate(recipe, script):
        assert row["group"]=="token" and row["txid"]=="ad"*32
        assert (row["tx_index"],row["input_index"],row["item_index"])==(0,0,0)
        pos=row["token_index"]
        key=names[row["bottle"]]
        record=groups.setdefault(pos,{})
        i=row["occurrence_index"]
        if i is not None:
            assert key in ("pair_tag","pair_value")
            record=record.setdefault("pairs",{}).setdefault(i,{})
        assert key not in record
        record[key]=row["value"]
    return [groups[k] for k in sorted(groups)]

(brc, metadata, licenses, program, withdrawals, references, index420, index2, fields,
 inscriptions, districts, parcels, distribute, headers) = json.load(sys.stdin)
source = "ab"*32 + "i3"
def message(**values):
    return envelope(json.dumps(values).encode())
license_body = message(p="brc-420", op="deploy", id=source, name="Example", max="10", price="0.00000420")
license_row, = records(licenses, license_body + message(p="brc-420", op="mint"))
assert license_row["source_id"] == source and license_row["price"] == "0.00000420"
ref = ("/content/" + source).encode()
reference, = records(references, envelope(ref)+envelope(ref+b"extra"))
assert reference["source_id"] == source
calls = records(program, message(p="brc20-prog",op="d",d="00")+message(p="brc20-prog",op="call",c="example",b="AA=="))
assert calls == [dict(protocol="brc20-prog",operation="d",data="00"),
                 dict(protocol="brc20-prog",operation="call",contract="example",encoded="AA==")]
withdraw, = records(withdrawals, message(p="brc20-module",op="withdraw",module="BRC20PROG",tick="demo",amt="123"))
assert withdraw["amount"] == "123"
assert not evaluate(withdrawals, message(p="brc20-module",op="withdraw",module="other"))

media=(b"\x01", b"text/plain")
parent=(b"\x03", bytes.fromhex("ab"*32)+b"\x03")
parcel=envelope(b"0.420.bitmap",[media,parent])
claim,=records(parcels,parcel)
assert (claim["parcel"],claim["district"],claim["parent"])==(0,420,source)
assert claim["pairs"]=={i:dict(pair_tag=k.hex(),pair_value=v.hex()) for i,(k,v) in enumerate([media,parent])}
district=envelope(b"420.bitmap",[media])
winner,=records(districts,parcel+district+district)
assert (winner["match_index"],winner["district"])==(1,420)
a,b,c=records(inscriptions,district+envelope(b"gap")+parcel)
assert a["content_type"]==c["content_type"]=="text/plain" and "content_type" not in b
assert [bytes.fromhex(r["body"]) for r in (a,b,c)]==[b"420.bitmap",b"gap",b"0.420.bitmap"]

# A mixed script exercises the boundaries between protocols and rejections.
mixed = (license_body + message(p="brc-420",op="mint") + envelope(ref) + envelope(ref+b"extra")
         + message(p="brc20-prog",op="call",c="example",b="AA==")
         + message(p="brc20-module",op="withdraw",module="other")
         + message(p="brc20-module",op="withdraw",module="BRC20PROG",tick="demo",amt="123"))
for combined, left, right in [(index420,licenses,references),(index2,program,withdrawals)]:
    assert len(records(left,mixed))==len(records(right,mixed))==1
    assert evaluate(combined,mixed)==evaluate(left,mixed)+evaluate(right,mixed)

# These messages remain available as candidate data irrespective of balances.
events = b"".join(message(p="brc-20", op=op, tick="DEMO", amt=amount) for op,amount in [
    ("deploy","5"),("mint","5"),("transfer","1.5"),("transfer","4")])
rows = records(brc, events)
assert [r["operation"] for r in rows] == ["deploy","mint","transfer","transfer"]
assert [r["amount"] for r in rows] == ["5","5","1.5","4"]

# Reconstruct Genesis from the individual fields at each Bitcoin level.
import bitcoin, sources
raw,_=sources.load_height(0)
genesis=bitcoin.parse_block(raw,selected_mainnet_height=0)
def collect(text,height=0):
    steps, definition=alchemy.plan([s.split() for s in text.splitlines()])
    return alchemy.run_block(steps,definition,raw,height,genesis,None,dict(work=500000,out=100000,bytes=32000000))
old=json.loads(collect("blocks\ningredient stored_block\ncollect whole")[0]["value"])
def at(rows,group):
    selected=[r for r in rows if r["group"]==group]
    for row in selected:
        assert row["tx_index"]==(None if group=="block" else 0)
        assert row["input_index"]==(0 if group=="input" else None)
        assert row["output_index"]==(0 if group=="output" else None)
    return {r["bottle"]:r["value"] for r in selected}
rows=collect(fields)
header=at(rows,"block")
count=header.pop("transaction_count")
assert header==at(collect(headers),"block")
tx=at(rows,"tx")
header["version"]=header.pop("header_version")
tx["version"]=tx.pop("tx_version")
for group in ("input","output"):
    child=at(rows,group)
    child["script_length"]=child.pop(group+"_script_length")
    if group=="input" and "marker" not in tx:
        # The standalone count reports zero, the legacy wire encoding has no stack.
        assert child.pop("witness_count")==0
    tx[group+"s"]=[child]
assert old==dict(header=header,transaction_count=count,transactions=[tx])
fragments=collect(distribute,6)
def fragment_values(key):
    return [(r["occurrence_index"],r["value"]) for r in fragments if r["bottle"]=="distribution_"+key]
assert fragment_values("length")==[(0,2),(1,3),(2,1)]
assert fragment_values("destination")==[(0,0),(1,1)]
assert fragment_values("event")[-1]==(2,"remainder")

scripts = b"".join(envelope(x) for x in [
    b'{"p":"other","op":"mint","tick":"NOPE"}', b'{"op":"transfer","tick":"NOPE"}', b'{not json',
    b'{"p":"brc-20","op":"mint","tick":"DEMO","amt":"9007199254740993.0001"}'])
message, = records(brc, scripts)
assert (message["protocol"], message["operation"], message["ticker"], message["amount"]) == ("brc-20","mint","DEMO","9007199254740993.0001")
assert [r["value"] for r in evaluate(brc.split("\ncollect ")[0]+"\nfield amount\ncollect amounts",scripts)] == ["9007199254740993.0001"]

# Indivisible text spans a tag boundary. The body itself is unrelated.
cbor = b"\xa3\x64name\x65Atlas\x67edition\x18\x2a\x6aattributes\x81\xa2\x6atrait_type\x65Color\x65value\x64Gold"
script = envelope(b"other", [(b"\x05",cbor[:9]),(b"\x01",b"text/plain"),(b"\x05",cbor[9:])])
record, = records(metadata, script)
assert "description" not in record
assert (record["name"],record["edition"],record["first_trait"],record["first_value"]) == ("Atlas",42,"Color","Gold")
assert [r["value"] for r in evaluate(metadata.split("\ncollect ")[0]+"\nfield first_value\ncollect values",script)] == ["Gold"]
assert evaluate(metadata, envelope(cbor)) == []
`;
execFileSync(process.env.PYTHON||'python',['-B','-c',python],{
  cwd:path.join(__dirname,'..','experiment-b'),input:JSON.stringify([brc,metadata,find('BRC-420 deployments'),find('BRC 2.0 messages'),find('BRC 2.0 withdrawals'),find('BRC-420 mint candidates'),...families.map(find),fields,find('Inscriptions'),find('Bitmap districts'),find('Bitmap parcel candidates'),find('Distribute a count'),find('Block headers')]),stdio:['pipe','inherit','inherit']
});
for(const recipe of [brc,metadata,brc.split('\ncollect ')[0]+'\nfield amount\ncollect amounts',
  metadata.split('\ncollect ')[0]+'\nfield first_value\ncollect values']){
  const {bottles,origin}=GatewayAlchemy.parse(recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),recipe);
}
console.log('Passed all 14 split recipes on Genesis and synthetic data, plus all '+templates.length+' editor round-trips.');
