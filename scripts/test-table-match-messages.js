'use strict';

// node scripts/test-table-match-messages.js
// Synthetic projection tests plus original retained public Bitcoin carrier vectors.
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
const path=require('node:path'),fs=require('node:fs');
const {decode}=require('./test-table-match-real.js');
const recipe=name=>structuredClone(require('../examples/table-match-'+name+'.json'));
const load=name=>GatewayTableMatch.create(recipe(name));
const sha=data=>createHash('sha256').update(String(data)).digest('hex');
const hex=text=>Buffer.from(text).toString('hex');
const octet=n=>n.toString(16).padStart(2,'0');
const push=data=>data.length<=150?octet(data.length/2)+data:'4c'+octet(data.length/2)+data;
const inscription=(text,meta=[])=>'0063036f7264'+meta.map(v=>'0105'+push(v)).join('')+'00'+push(hex(text))+'68';
const message=obj=>inscription(JSON.stringify(obj));
function block(script=''){
  const block={height:865000,block_hash:sha('h'),previous_hash:sha('p'),transaction_count:2};
  const transactions=[0,1].map(tx_index=>({height:block.height,block_hash:block.block_hash,tx_index,
    txid:sha(tx_index),input_count:1,output_count:1}));
  const inputs=transactions.map((tx,i)=>({...tx,input_index:0,item_count:i?2:0,prev_txid:sha('x')}));
  const witnesses=[script,'02'].map((data,item_index)=>({...inputs[1],item_index,data,data_offset:200+item_index*script.length,data_length:data.length/2}));
  return {...block,transactions,inputs,witnesses};
}
const exact='123456789012345678901234567890.000000000000000001';
const unrelated=message({p:'other',op:'mint'});
const rows=load('brc20').apply(block(unrelated+message({p:'brc-20',op:'mint',tick:'DEMO',amt:exact})+
  message({p:'brc-20',op:'unknown',tick:'x',amt:'-1x'})+message({p:'brc-20',amt:42})+
  inscription('{"p":"brc-20","\\u0070":"brc-20","amt":"7"}')+inscription('{"p":"brc-20",}')));
assert.deepEqual(rows.rows.map(r=>[r.occurrence,r.ticker,r.amount]),[[1,'DEMO',exact],[2,'x','-1x'],[3,undefined,undefined]]);
assert.equal(rows.diagnostics.filter(r=>r.code==='invalid_json').length,2);
assert.equal(rows.rows[0].id,sha(1)+'i1');
const custom=recipe('brc20');custom.readers[0].where[0].equals='other';
assert.equal(GatewayTableMatch.create(custom).apply(block(unrelated)).rows[0].operation,'mint');
for(const change of [
  def=>def.readers[0].from='absent_bytes',
  def=>def.readers[0].where[0].key='unknown_key',
  def=>def.readers[0].fields.push({...def.readers[0].fields[0]}),
  def=>def.keep_payload=false
]){
  const config=recipe('brc20');change(config);
  assert.throws(()=>GatewayTableMatch.create(config));
}
const key=sha(10)+'i4294967295';
const deploy=message({p:'brc-420',op:'deploy',id:key,name:'Test',max:'2',price:'0.50'});
const ref=inscription('/content/'+key);
const incoming=block(unrelated+deploy+ref+message({p:'brc-420'})+message({p:'brc-420',op:'mint'})+
  inscription('/content/'+key.toUpperCase())+inscription('/content/'+sha(1)+'i00')+
  inscription('/content/'+sha(2)+'i4294967296')+inscription('/content/'+key+'\n'));
assert.equal(load('brc420-deploy').apply(incoming).rows[0].price,'0.50');
assert.equal(load('brc420-references').apply(incoming).rows[0].source_index,'4294967295');
assert.deepEqual(load('brc420').apply(incoming).rows.map(r=>[r.occurrence,r.source_id]),[[1,key],[2,key]]);
const calls=block(message({p:'brc20-prog',op:'call',c:'C',d:'D'})+unrelated+
  message({p:'brc20-module',op:'withdraw',module:'wrong'})+
  message({p:'brc20-module',op:'withdraw',module:'BRC20PROG',amt:exact}));
assert.equal(load('brc2-programs').apply(calls).rows[0].contract,'C');
assert.equal(load('brc2-withdrawals').apply(calls).rows[0].amount,exact);
assert.deepEqual(load('brc2').apply(calls).rows.map(r=>r.occurrence),[0,3]);
// Each distinct document still consumes the full parse budget.
const crowded=hex(JSON.stringify({p:'brc20-prog',items:Array(7500).fill(0)}));
const envelope='0063036f726400'+crowded.match(/.{1,400}/g).map(push).join('')+'68';
assert.equal(load('brc2').apply(block(envelope.repeat(4))).rows.length,4);
assert.throws(()=>load('brc2').apply(block(envelope.repeat(7))),/projection item limit/);

// Indefinite map, segmented text, arrays, unrelated typed keys and exact u64.
const cbor='bf646e616d657f61416142ff6765646974696f6e1bffffffffffffffff6a6174747269627574657381a26a74726169745f7479706564686169726576616c756563726564ff';
const meta=load('metadata').apply(block(inscription('',[cbor.slice(0,24),cbor.slice(24)])+
  inscription('invalid',['a2646e616d656161646e616d656162'])+inscription('missing',['a10101'])+inscription('bad',['ff'])));
assert.equal(meta.rows.length,1);
const first=meta.rows[0];assert.equal(first.metadata_hex,cbor);assert.equal(first.name,'AB');
assert.equal(first.edition,'18446744073709551615');assert.equal(first.first_trait,'hair');assert.equal(first.first_value,'red');
assert.equal(meta.diagnostics.filter(r=>r.code==='invalid_cbor').length,2);
const tooDeep='81'.repeat(65)+'00';
assert.throws(()=>load('metadata').apply(block(inscription('',[tooDeep]))),/nesting/);

function outputs(scripts,height=865000){
  const b=block();b.height=height;
  b.transactions[1].output_count=scripts.length;
  for(const row of [...b.transactions,...b.inputs])row.height=height;
  b.outputs=[{...b.transactions[0],output_index:0,script_pubkey:'51'},...scripts.map((script_pubkey,output_index)=>({...b.transactions[1],script_pubkey,output_index}))];
  return b;
}
// Script bytes and public input reference from test_live_src20_multisig,
// experiment-b/test_alchemy_protocols.py. The enclosing block is constructed.
const multisig=outputs(['51',
  '512102ebe6be0c3098132a491eed44e67e073d9bb39eb3989af7b65dc756a1f8879db72102e8dc249fb95e75a6dd35dc85cf42d59c3afde7eb40d6e920750033cd645856de2102020202020202020202020202020202020202020202020202020202020202020253ae',
  '512102316f01f1fa49c7875fd92f7e64b85caf78f1327761fcedcc7f122d383e2ed52c2102217e354f76304ab007de368fafaa75350f493aebbaadfd3f0f89ea2803edccab2103333333333333333333333333333333333333333333333333333333333333333353ae']);
multisig.inputs[1].prev_txid='e3d35752babac104d440e0f8832fff6eaf20c3bd67bd7eb97521e00fc6e57531';
const src=load('src20'),transfer=src.apply(multisig).rows[0];
assert.equal(transfer.operation,'transfer');assert.equal(transfer.ticker,'ORDIS');
assert.equal(transfer.amount,'88000');assert.equal(transfer.amount_units_18,'88000000000000000000000');
assert.deepEqual(transfer.output_indices,[1,2]);
multisig.inputs[1].prev_txid=sha(3);
assert.equal(src.apply(multisig).rows.length,0);
const payload=hex('stamp:{"p":"SRC-20","op":"mint","tick":"XYZ","amt":"0.000000000000000001"}');
const framed=('00'+octet(payload.length/2)+payload).padEnd(192,'0');
const packet=['51',...framed.match(/.{64}/g).map(chunk=>'0020'+chunk)];
assert.equal(src.apply(outputs(packet)).rows[0].amount_units_18,'1');
assert.equal(src.apply(outputs(packet,864999)).rows.length,0);
assert.equal(src.apply(outputs(packet.slice(0,3))).rows.length,0);
assert.equal(src.apply(outputs(packet.slice(1))).rows.length,0);
console.log('PASS explicit JSON paths, strict filters, exact quantities, repeated CBOR fields, content paths and two output carriers');

function archived(height){
  const folder=path.resolve(__dirname,'../docs/bitmap-evidence/parcel-0-0');
  const ref=require('../docs/bitmap-evidence/parcel-0-0/source-manifest.json').sources.find(s=>s.height===height);
  assert.ok(ref.file==='../genesis-block.raw'||ref.file===height+'-'+ref.block_hash+'.raw');
  const data=fs.readFileSync(path.join(folder,ref.file));
  assert.equal(createHash('sha256').update(data).digest('hex'),ref.sha256);
  return decode(data,height,ref.block_hash);
}
async function publicMessages(){
  const historical=archived(792435);
  const brc=load('brc20').apply(historical);
  assert.equal(brc.rows.length,394);
  assert.equal(new Set(brc.rows.map(r=>r.ticker)).size,31);
  for(const row of brc.rows){
    const message=JSON.parse(Buffer.from(row.body_hex,'hex'));
    assert.equal(message.p,'brc-20');
    assert.equal(row.ticker,message.tick);
    assert.equal(row.amount,typeof message.amt==='string'?message.amt:undefined);
  }
  const stored=archived(835664);
  // Two different filters over 3,342 inscription rows. Decoding the body
  // twice would exceed 100,000 tokens and incorrectly stop this valid scan.
  assert.equal(load('brc20').apply(stored).rows.length,3251);
  assert.equal(load('brc2').apply(stored).rows.length,0);
  const metadata=load('metadata').apply(stored);
  assert.equal(metadata.rows.length,3);
  assert.equal(metadata.rows[0].blocator,'3437i0.835664');
  assert.ok(metadata.rows.every(r=>r.metadata_hex===r.tags.filter(t=>t.key==='05').map(t=>t.value).join('')));
  const carriers=src.apply(stored).rows;
  assert.equal(carriers.length,4);
  for(const carrier of carriers){
    assert.equal(carrier.carrier,'multisig');
    const payload=JSON.parse(Buffer.from(carrier.body_hex,'hex'));
    assert.equal(payload.p.toLowerCase(),'src-20');
    assert.equal(carrier.ticker,payload.tick);
    assert.equal(carrier.txid,stored.transactions[carrier.tx_index].txid);
  }
  // Match the worker's actual input shape. Never infer witness prerequisites
  // for an output carrier or require full outputs for an inscription.
  for(const [key,block,expected] of [['brc20',historical,brc.rows],['metadata',stored,metadata.rows],['src20',stored,carriers]]){
    const {transactions,inputs,witnesses,outputs,...header}=block;
    const revision=sha(key),parts={transactions,inputs};
    if(key==='src20')parts.outputs=outputs;else parts.witnesses=witnesses;
    const request=(action,data={})=>GatewayTableScan.request({action:'scan:'+action,revision,...data});
    await request('start',{mode:'match',recipe:recipe(key),from:header.height,to:header.height});
    await request('block',{header,selected:header.block_hash,parts});
    const finished=await request('finish');
    assert.equal(finished.tables.records,expected.length);
    const ruleRevision=load(key).revision;
    assert.match(ruleRevision,/^[0-9a-f]{64}$/);
    assert.equal(finished.head.recipe_revision,ruleRevision);
    const snapshot=JSON.parse(new TextDecoder().decode(await request('snapshot')));
    assert.equal(snapshot.head.recipe_revision,ruleRevision);
    const page=await request('page',{table:'records',limit:500});
    assert.deepEqual(page.rows,expected);
  }
  console.log('PASS public 792435 (394 BRC-20 messages, 31 tickers), 835664 (three metadata paths, four multisig messages), worker pages');
}
publicMessages().catch(error=>{console.error(error);process.exitCode=1;});
