'use strict';

// node scripts/test-table-match-parcel.js [--legacy] [--headers PATH]
// Bounded positive proof for the repository's archived 0.0.bitmap sample.
// A chain of positive spends does not establish global registration order.
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
const fs=require('node:fs');
const path=require('node:path');
const {decode,legacy}=require('./test-table-match-real.js');
const directory=path.resolve(__dirname,'../docs/bitmap-evidence/parcel-0-0');
const manifest=require('../docs/bitmap-evidence/parcel-0-0/source-manifest.json');
const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const create=()=>GatewayTableMatch.create(require('../examples/table-match-parcels.json'));
const blocks=new Map(),outputs=new Map(),spenders=new Map();
const outpoint=(txid,index)=>txid+':'+index;
const target=manifest.child_height;
const arg=process.argv.indexOf('--headers');
let headers;
if(arg!==-1){
  const fd=fs.openSync(process.argv[arg+1],'r');
  try{
    headers=Buffer.alloc(80*(target+1));
    assert.equal(fs.readSync(fd,headers,0,headers.length,0),headers.length);
    assert.equal(sha(headers),manifest.gateway_acceptance.connected_header_mode.sha256,'Header prefix differs from archived connected-header check');
  }finally{fs.closeSync(fd);}
}
assert.equal(manifest.sources.length,11);
let total=0;
for(const source of manifest.sources){
  const {file,height,block_hash,transaction_count}=source;
  assert.ok(file==='../genesis-block.raw'||file===height+'-'+block_hash+'.raw');
  const bytes=fs.readFileSync(path.join(directory,file));
  total+=bytes.length;
  assert.equal(bytes.length,source.bytes);assert.equal(sha(bytes),source.sha256);
  if(headers)assert.deepEqual(bytes.subarray(0,80),headers.subarray(height*80,height*80+80));
  const block=decode(bytes,height,block_hash);
  assert.equal(block.transaction_count,transaction_count);
  blocks.set(height,block);
  for(const row of block.outputs){
    const key=outpoint(row.txid,row.output_index);
    assert.ok(!outputs.has(key));outputs.set(key,row);
  }
  for(const input of block.inputs)if(input.tx_index!==0){
    const key=outpoint(input.prev_txid,input.prev_vout);
    assert.ok(!spenders.has(key));spenders.set(key,input);
  }
}
assert.equal(total,17303589);
const origin=blocks.get(manifest.parent.height),child=blocks.get(target);
const ledger=create();
assert.equal(ledger.apply(origin).state,'ready');
const district=GatewayTableMatch.create(require('../examples/table-match-districts.json')).apply(origin);
const parent=district.rows.find(row=>row.id===manifest.parent_id);
assert.equal(parent.status,'selected');
assert.equal(parent.blocator,'953i0.792435');
assert.equal(parent.input_index,0);
assert.equal(parent.pointer??'0','0');
const index=create().apply(child);
assert.equal(index.state,'partial');
const reveal=index.rows.find(row=>row.id===manifest.child_id);
assert.equal(reveal.status,'pending');assert.equal(reveal.reason,'earlier_history_required');
assert.equal(reveal.blocator,'1362i0.843701');assert.equal(reveal.input_index,1);
assert.equal(reveal.pointer,'546');assert.equal(reveal.body_hex,'302e302e6269746d6170');
assert.equal(reveal.content_type,'text/plain;charset=utf-8');
assert.ok(reveal.parents.includes(parent.id));
assert.throws(()=>ledger.apply(child),/Nonconsecutive/);
if(process.argv.includes('--legacy')){
  const all=GatewayTableMatch.create(require('../examples/table-match-inscriptions.json')).apply(child);
  legacy(child,all.rows);
}

// The parent is on the first sat of input zero, with no pointer override. For
// each actual spend sum earlier funding values, then consume output amounts.
function replay(){
  let source=outputs.get(outpoint(parent.txid,0)),offset=0n;
  const trail=[];
  while(trail.length<32){
    assert.ok(source&&source.value_sats>offset,'Missing source value');
    const key=outpoint(source.txid,source.output_index);
    const input=spenders.get(key);
    assert.ok(input,'Missing authenticated spend '+key);
    assert.ok(input.height>source.height||input.height===source.height&&input.tx_index>source.tx_index);
    const block=blocks.get(input.height),previous=[];
    let n=offset;
    for(const row of block.inputs)if(row.txid===input.txid&&row.input_index<input.input_index){
      const out=outputs.get(outpoint(row.prev_txid,row.prev_vout));
      assert.ok(out,'Missing preceding input amount');
      previous.push(Number(out.value_sats));n+=out.value_sats;
    }
    let next=null;
    for(const row of block.outputs)if(row.txid===input.txid){
      if(n<row.value_sats){next=row;break;}
      n-=row.value_sats;
    }
    assert.ok(next,'No destination output for parent');
    trail.push({txid:input.txid,height:input.height,transaction_index:input.tx_index,spending_input:input.input_index,
      source_outpoint:key,source_offset:Number(offset),preceding_input_values:previous,
      destination_output:next.output_index,destination_offset:Number(n)});
    if(input.txid===reveal.txid){
      assert.equal(input.height,target);
      assert.deepEqual(trail,manifest.parent_movement);
      return {parent_id:parent.id,parent_block_hash:origin.block_hash,verified:true,txid:source.txid,output_index:source.output_index,
        receipt:sha(JSON.stringify([parent.id,reveal.id,manifest.sources.map(s=>s.sha256),trail])),
        as_of:target-1,block_hash:child.previous_hash};
    }
    source=next;offset=n;
  }
  throw Error('Bounded proof exceeded');
}
const proof=replay();
const context={locations:new Map([[parent.id,proof]]),counts:new Map([[0,blocks.get(0)]]),hashAt:h=>blocks.get(h)?.block_hash};
const link=()=>ledger.inspectReferences(child,context).rows.find(r=>r.id===reveal.id);
const evidence=link();
assert.equal(evidence.target_count,1);assert.equal(evidence.spend_input,0);
assert.equal(evidence.reference,'verified');assert.equal(evidence.status,'pending');
assert.equal(ledger.head.height,origin.height,'Checking evidence must not fill missing registration history');
context.locations.clear();
assert.equal(link().reference,'unknown');
context.locations.set(parent.id,{...proof,block_hash:sha('wrong prior branch')});
assert.equal(link().reference,'unknown');
context.locations.set(parent.id,{...proof,txid:sha('other output')});
assert.equal(link().reference,'rejected');
context.locations.set(parent.id,proof);
context.counts.clear();
assert.equal(link().reference_reason,'transaction_count_evidence_required');
const gap=manifest.parent_movement[4].source_outpoint;
spenders.delete(gap);
assert.throws(replay,/Missing authenticated spend/);

// The same source block is sufficient for reveals but lacks earlier claims.
// Pending records must remain inspectable even when range export is refused.
async function verifyExports(){
  const {transactions,inputs,outputs,witnesses,...header}=child;
  const revision=sha(header.block_hash),range={from:target,to:target};
  const send=(action,data={})=>GatewayTableScan.request({action:'scan:'+action,revision,...data});
  const page={table:'records',limit:500};
  async function run(recipe){
    await send('start',{mode:'match',recipe,...range});
    await send('block',{header,selected:header.block_hash,parts:{transactions,inputs,witnesses}});
    return send('finish');
  }
  const partial=await run(require('../examples/table-match-parcels.json'));
  assert.equal(partial.partial,true);
  assert.equal(partial.note,'earlier_history_required');
  await assert.rejects(send('page',{...page,...range}),/missing history before exporting/);
  await assert.rejects(send('snapshot'),/missing history before saving/);
  const inspected=await send('page',page);
  assert.equal(inspected.rows.find(r=>r.id===reveal.id).status,'pending');

  const complete=await run(require('../examples/table-match-inscriptions.json'));
  assert.equal(complete.partial,false);
  const exported=await send('page',{...page,...range});
  assert.equal(exported.total,78);
  assert.deepEqual(exported.rows,(await send('page',page)).rows);
}
verifyExports().then(()=>{
  console.log('PASS archived evidence, pending inspection and range export guards',JSON.stringify({
    blocks:blocks.size,bytes:total,pinnedHeaderPrefix:!!headers,parent:parent.blocator,child:reveal.blocator,
    revealInput:reveal.input_index,spendingInput:evidence.spend_input,positiveSpends:manifest.parent_movement.length,
    reference:evidence.reference,registration:evidence.status}));
}).catch(error=>{console.error(error);process.exitCode=1;});
