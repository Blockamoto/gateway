'use strict';
// node scripts/test-table-state-checkpoint.js
// Pure local reproduction. A new thread receives the bytes and metadata only.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const {createHash}=require('node:crypto');
const {Worker,isMainThread,parentPort,workerData}=require('node:worker_threads');
if(!globalThis.crypto)globalThis.crypto=require('node:crypto').webcrypto;
const {decode,packedSample}=require('./test-table-state-reference.js');
require('../ui/shell/table-scan.js');
const sha=bytes=>createHash('sha256').update(bytes).digest();
const digest=bytes=>sha(bytes).toString('hex');
const {rows,revision}=packedSample();
const blocks=rows.map(decode);
assert.equal(blocks.length,171);
assert.equal(blocks[170].block_hash,'00000000d1145790a8694403d4063f323d499e655c83426834d4ce2f8dd4a2ee');
const example=name=>require('../examples/table-state-'+name+'.json');
// Load an isolated worker with just one built-in's source changed. An old
// checkpoint must be rejected even when the recipe text itself hasn't moved.
function workerVariant(name){
  const read=file=>fs.readFileSync(require.resolve('../ui/shell/'+file+'.js'),'utf8');
  const before='function '+name+'(',source=read('table-expressions'),context={};
  assert.equal(source.split(before).length,2);
  vm.runInNewContext(source.replace(before,before+' '),context);
  vm.runInNewContext(read('table-state'),context);
  return context;
}
const send=(action,args={})=>GatewayTableScan.request({action:'scan:'+action,revision,...args});
const run=(recipe,args={})=>send('start',{mode:'state',recipe,from:0,to:170,...args});
function source(height){
  const {transactions,...header}=blocks[height];
  const parts={transactions:[],inputs:[],outputs:[]};
  for(const {inputs,outputs,...tx} of transactions){
    const at={height,block_hash:header.block_hash,tx_index:tx.tx_index,txid:tx.txid};
    parts.transactions.push({...at,...tx});
    for(const input of inputs)parts.inputs.push({...at,...input});
    for(const output of outputs)parts.outputs.push({...at,...output,value_sats:Number(output.value_sats)});
  }
  return {header,parts,selected:header.block_hash};
}
async function feed(from,to){
  for(let height=from;height<=to;height++)await send('block',source(height));
}
async function snapshot(){
  const done=await send('finish');
  assert.equal(done.partial,false);
  assert.equal(done.head.height,170);
  return digest(await send('snapshot'));
}
const restart=(recipe,checkpoint,options={})=>run(recipe,{checkpoint,longRun:true,previous:blocks[checkpoint.head.height].block_hash,
  from:checkpoint.head.height+1,...options});

async function isolated(){
  const recipe=example('movements'),saved=workerData;
  const result=await restart(recipe,saved);
  assert.equal(result.next,170);
  await assert.rejects(send('finish'),/Incomplete/);
  await assert.rejects(send('block',source(169)),/Missing or stale/);
  await assert.rejects(send('block',{...source(170),revision:'e'.repeat(64)}),/revision/);
  const fork=source(170);
  fork.header.previous_hash='e'.repeat(64);
  await assert.rejects(send('block',fork),/Disconnected/);
  const missing=source(170);
  missing.parts.inputs.pop();
  await assert.rejects(send('block',missing),/Incomplete input/);
  assert.equal((await send('checkpoint')).checksum,saved.checksum);
  await feed(170,170);
  const hash=await snapshot();
  const table='movements',search='46000000000';
  for(const kind of ['forward','reverse']){
    const one=await send('page',{table,kind,search,limit:1});
    const two=await send('page',{table,kind,search,offset:1,limit:1});
    assert.deepEqual([one.rows[0].height,two.rows[0].height],kind==='forward'?[9,170]:[170,9]);
  }
  const at=await send('page',{table,kind:'position',search:'170:1:1:0'});
  assert.equal(at.rows[0].number,search);
  const old=await send('page',{table,from:9,to:9});
  assert.equal(old.rows[0].height,9);
  parentPort.postMessage(hash);
}
async function main(){
  for(const name of ['utxo','address','ranges']){
    const base=structuredClone(example(name));
    delete base.savepoints; // Exercise a deliberately short one-block undo window.
    if(base.allocation)base.allocation.retain=false;
    const policy={...base,retention:'current',undo:1},engine=GatewayTableState.create(policy);
    const original=GatewayTableState.create({...base,undo:1});
    assert.notEqual(original.revision,engine.revision);
    const funding=blocks[9].transactions[0].txid;
    let prior,tip;
    for(const b of blocks){
      prior=tip;
      tip=engine.apply(b,b.block_hash);original.apply(b,b.block_hash);
    }
    assert.equal(engine.status(funding,0,tip),'unknown');
    assert(!engine.tables().some(t=>['history','spends'].includes(t)));
    const records=JSON.parse(JSON.stringify([...engine.checkpoint(tip)]));
    assert.throws(()=>GatewayTableState.create(base,{head:tip,records:records.values()}),/recipe changed/i);
    const restart=GatewayTableState.create(policy,{head:tip,records:records.values()});
    for(const table of engine.tables()){
      assert.deepEqual(restart.entries(table,tip),engine.entries(table,tip));
      if(table!=='anchors')assert.deepEqual(engine.entries(table,tip),original.entries(table,original.head()));
    }
    if(base.allocation)assert.deepEqual(restart.intervals([170,1,0],tip),engine.intervals([170,1,0],tip));
    restart.rewind(prior);
    assert.equal(restart.status(funding,0,prior),'unspent');
    assert.throws(()=>restart.rewind(restart.get('anchors',[168],prior)),/window exceeded/i);
    assert.deepEqual(restart.apply(blocks[170],tip.block_hash),tip);
    for(const table of engine.tables())assert.deepEqual(restart.entries(table,tip),engine.entries(table,tip));
    // Exercise the worker's portable checkpoint format too. The restart
    // must drop the spent row and retain the same current state as direct apply.
    await run(policy);
    await feed(0,169);
    const saved=await send('checkpoint');
    await run(policy,{checkpoint:saved,longRun:true,previous:blocks[169].block_hash,from:170});
    await feed(170,170);
    assert.equal((await send('finish')).partial,false);
    const final=await send('checkpoint');
    const lines=new TextDecoder().decode(final.bytes).trimEnd().split('\n').map(line=>JSON.parse(line));
    assert.deepEqual(lines.shift().head,tip);
    const loaded=GatewayTableState.create(policy,{head:tip,records:lines.values()});
    assert.equal(loaded.status(funding,0,tip),'unknown');
    for(const table of engine.tables())assert.deepEqual(loaded.entries(table,tip),engine.entries(table,tip));
    loaded.rewind(prior);
    assert.equal(loaded.status(funding,0,prior),'unspent');
    console.log('PASS current-only, rewind and sibling tables',name,'checkpoint bytes',Buffer.byteLength(JSON.stringify(records)),
      'with history',Buffer.byteLength(JSON.stringify([...original.checkpoint(original.head())])));
  }
  assert.throws(()=>GatewayTableState.create({...example('ranges'),retention:'current'}),/retain/);
  assert.throws(()=>GatewayTableState.create({...example('utxo'),retention:'sometimes'}),/retention/);
  const names=['utxo','address','ranges','movements','counters','distribution','mark','colours','custom-colours','spent-mark'];
  const changed=['HASH256','SHA256','LEFT','SHA256_TEXT','BIT_RSHIFT','UPPER'].map(name=>[name,workerVariant(name)]);
  let movement,expected;
  for(const name of names){
    const recipe=example(name);
    await run(recipe);
    await feed(0,170);
    const baseline=await snapshot();
    await run(recipe);
    await feed(0,9);
    const first=await send('checkpoint');
    assert.equal(first.checksum,digest(first.bytes));
    assert.equal(first.head.height,9);
    assert.equal(first.head.recipe_revision,GatewayExpressions.stateRevision(recipe),name);
    assert.notEqual(first.head.recipe_revision,digest(GatewayExpressions.ruleText(recipe)),name);
    await assert.rejects(send('snapshot'),/missing history/);
    const start=await restart(recipe,first,{from:0,to:169});
    assert.equal(start.next,10);
    await feed(start.next,169);
    await send('finish');
    const second=await send('checkpoint');
    assert.equal(second.head.height,169);
    await restart(recipe,second);
    await feed(170,170);
    assert.equal(await snapshot(),baseline,name);
    const final=await send('checkpoint');
    assert.equal((await restart(recipe,final)).next,171);
    assert.equal(await snapshot(),baseline,name+' checkpoint already at end');
    if(name==='movements'){movement=second;expected=baseline;}

    // The bounded rollback log spans the restart. Rewind and replay just the
    // final transition, including restored private indexes and counter values.
    const lines=new TextDecoder().decode(final.bytes).trimEnd().split('\n').map(s=>JSON.parse(s));
    const header=lines.shift();
    if(['counters','address','movements'].includes(name)){
      const needed=['HASH256','SHA256']; // Header verification, even without hashing in formulas.
      if(name==='address')needed.push('LEFT'); // Base58Check template.
      if(name==='movements')needed.push('SHA256_TEXT','BIT_RSHIFT'); // Cursor and issuance formula.
      const resume=worker=>worker.GatewayTableState.create(recipe,{head:header.head,records:lines.values()});
      for(const [fn,worker] of changed){
        const message=name+' / '+fn;
        assert.equal(worker.GatewayExpressions.stateRevision(recipe)!==header.head.recipe_revision,needed.includes(fn),message);
        if(needed.includes(fn))assert.throws(()=>resume(worker),/recipe changed/,message);
        else assert.equal(resume(worker).head().block_hash,header.head.block_hash,message);
      }
    }
    const restored=GatewayTableState.create(recipe,{head:header.head,records:lines.values()});
    const before=restored.head();
    const digestTables=()=>digest(JSON.stringify(restored.tables().map(t=>restored.entries(t,restored.head()))));
    const prior=digestTables();
    restored.rewind(second.head);
    assert.deepEqual(restored.apply(blocks[170],blocks[170].block_hash),before);
    assert.equal(digestTables(),prior,name+' rewind after restart');
  }
  const resumed=await new Promise((resolve,reject)=>{
    const worker=new Worker(__filename,{workerData:movement});
    worker.once('message',resolve);
    worker.once('error',reject);
    worker.once('exit',code=>reject(Error('No restart result, exit '+code)));
  });
  assert.equal(resumed,expected);
  const recipe=example('movements'),other='e'.repeat(64);
  const bad=(options,pattern)=>assert.rejects(restart(recipe,movement,options),pattern);
  await bad({from:168},/immediately/);
  await bad({from:0,to:168},/immediately/);
  await bad({previous:other},/selected block/);
  await bad({revision:other},/revision/);
  await bad({recipe:{...recipe,allocation:{...recipe.allocation,reserve:'head'}}},/recipe changed/);
  await bad({mode:'project'},/Only state/);
  await bad({checkpoint:{...movement,head:{...movement.head,height:168}}},/selected block/);
  const corrupted=movement.bytes.slice();
  corrupted[corrupted.length-3]^=1;
  await bad({checkpoint:{...movement,bytes:corrupted}},/Damaged/);
  await bad({checkpoint:{...movement,bytes:new Uint8Array(32*1024*1024+1)}},/32 MiB/);
  // Even with a new outer digest, missing anchors and a truncated journal fail.
  const altered=mutate=>{
    const lines=new TextDecoder().decode(movement.bytes).split('\n');
    mutate(lines);
    const bytes=new TextEncoder().encode(lines.join('\n'));
    return {checkpoint:{...movement,bytes,checksum:digest(bytes)}};
  };
  await bad(altered(lines=>lines.splice(3,1)),/incomplete state checkpoint/);
  await bad(altered(lines=>lines.splice(-2,1)),/incomplete state checkpoint/);
  await assert.rejects(send('checkpoint'),/same source/);
  await assert.rejects(run(recipe,{to:512}),/512 block limit/);
  await assert.rejects(run(recipe,{to:1048576,longRun:true}),/1048576 block limit/);
  // Stateless ranges can span the complete source. A state must retain
  // at least one anchor for each block, even without any matching rows.
  assert.equal((await run(example('distribution'),{mode:'project',to:1048575,longRun:true})).next,0);
  await assert.rejects(run(recipe,{to:1048575,longRun:true}),/earlier end block/);
  await assert.rejects(run(recipe,{to:180000,longRun:true}),/earlier end block/);
  assert.equal((await run(recipe,{to:179999,longRun:true})).next,0);
  await assert.rejects(send('checkpoint'),/No complete block/);
  await feed(0,0);
  await assert.rejects(send('checkpoint',{revision:other}),/revision/);
  assert.equal((await send('checkpoint')).head.height,0);

  const capped=GatewayTableState.create(example('utxo'),undefined,{rows:3,bytes:8192});
  const first=capped.apply(blocks[0],blocks[0].block_hash);
  const retained=JSON.stringify([...capped.checkpoint(first)]);
  assert.throws(()=>capped.apply(blocks[1],blocks[1].block_hash),/row or byte limit/);
  assert.deepEqual(capped.head(),first);
  assert.equal(JSON.stringify([...capped.checkpoint(first)]),retained);
  const small=GatewayTableState.create(example('utxo'),undefined,{rows:100,bytes:1});
  assert.throws(()=>small.apply(blocks[0],blocks[0].block_hash),/row or byte limit/);
  assert.equal(small.head(),null);

  // Exercise the height and rolling undo windows beyond the public sample
  // with a separate synthetic header chain. Only the positions are relevant.
  const distribution=example('distribution');
  const identity=h=>h===0?distribution.genesis:digest('synthetic header '+h);
  function artificial(height){
    const selected=identity(height);
    return {header:{height,block_hash:selected,previous_hash:height?identity(height-1):'0'.repeat(64)},selected,parts:{}};
  }
  const options={revision:digest('synthetic source'),to:512,longRun:true};
  const artificialSend=(action,args={})=>send(action,{...args,revision:options.revision});
  const step=h=>artificialSend('block',artificial(h));
  await run(distribution,options);
  for(let h=0;h<512;h++)await step(h);
  const saved=await artificialSend('checkpoint');
  await step(512);
  await assert.rejects(send('finish'),/revision/);
  const summary=await artificialSend('finish');
  const original=digest(await artificialSend('snapshot'));
  const after=await run(distribution,{...options,checkpoint:saved,previous:identity(511),from:512});
  assert.equal(after.next,512);
  await step(512);
  assert.deepEqual(await artificialSend('finish'),summary);
  assert.equal(digest(await artificialSend('snapshot')),original);
  console.log('PASS 171 pinned blocks, ten state recipes, interrupted and completed restarts, movement pages across 169/170, undo, integrity, bounds and synthetic 513-block continuation.');
}
(isMainThread?main():isolated()).catch(error=>{console.error(error);process.exitCode=1;});
