'use strict';
// node scripts/test-table-continuous-audit.js
// Exercise the continuous controller and worker together. All requests are
// in memory. No localhost, saved sources, profile, or browser is required.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {createHash}=require('node:crypto');
if(!globalThis.crypto)globalThis.crypto=require('node:crypto').webcrypto;
const {decode}=require('./test-table-state-reference.js');
require('../ui/shell/table-derived.js');
require('../ui/shell/table-scan.js');
require('../ui/shell/table-runs.js');
require('../ui/shell/table-continuous.js');
const continuous=GatewayTableContinuous;
const sha=data=>createHash('sha256').update(data).digest();
const file=fs.readFileSync(path.resolve(__dirname,'../testdata/table-0-170.bin'));
const revision=sha(file).toString('hex');
assert.equal(revision,'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
const source={id:'a'.repeat(64),revision,state:'ready',from:0,to:170,through:170,verified_through:170,
  fields:['header','transactions','inputs','outputs','value_sats','script_pubkey'],segments:3,checked_segments:3};
const blocks=[];
for(let at=0;at<file.length;){
  const bytes=file.subarray(at+8,at+8+file.readUInt32LE(at+4));
  at+=8+bytes.length;
  const height=blocks.length,selected=sha(sha(bytes.subarray(0,80))).reverse().toString('hex');
  const {transactions,...header}=decode({bytes,selected},height);
  const parts={transactions:[],inputs:[],outputs:[]};
  for(const {outputs,inputs,...tx} of transactions){
    const position={height,block_hash:selected,tx_index:tx.tx_index,txid:tx.txid};
    parts.transactions.push({...position,...tx});
    for(const i of inputs)parts.inputs.push({...position,...i});
    for(const o of outputs)parts.outputs.push({...position,...o,value_sats:Number(o.value_sats)});
  }
  blocks.push({id:source.id,state:'ready',revision,header,height,selected,parts});
}
assert.equal(blocks.length,171);
const parts=['transactions','inputs','outputs'];
const runner={send:(action,body)=>GatewayTableScan.request({action:'scan:'+action,...structuredClone(body)})};
const columns={blocks:['height'],outputs:['value_sats','output_index'],transactions:['tx_index']};
const atNine='block.'+blocks[9].selected+'.tx.0.output.0.value_sats';
const config={external:[],functions:[],formulas:[
  {scope:'outputs',source:'Earlier = [block.0.tx.0.output.0.value_sats] + ['+atNine+']'},
  {scope:'outputs',source:'Running = SUM_BEFORE(value_sats) + value_sats'},
  {scope:'outputs',source:'Combined = Earlier + Running + parent_block.height'}
]};
const compiled=GatewayExpressions.compile({...config,columns});
const formulaArgs={mode:'fields',book:config,columns,expected:compiled.fingerprint};
const stateArgs={mode:'state',recipe:require('../examples/table-state-movements.json')};
const mismatch='b'.repeat(64);
let fault,requests,read,point;

// Each server reply ends at its own chunk. The final block always falls
// back to reading one scope at a time, as for a densely populated block.
globalThis.fetch=async (route,options)=>{
  const [url,query]=route.split('?');
  assert.equal(options.method,undefined);
  const q=new URLSearchParams(query);
  if(url==='/api/v1/table/checkpoints'){
    assert.equal(q.get('source_id'),source.id);
    assert.equal(q.get('source_revision'),revision);
    assert.equal(q.get('recipe'),point.head.recipe_revision);
    if(!q.has('version'))return {ok:true,json:async()=>({...point,state:'ready',bytes:point.bytes.length,
      head:fault==='stale-recipe'?{...point.head,recipe_revision:mismatch}:point.head})};
    assert.equal(q.get('version'),point.version);
    return {ok:true,headers:{get:()=>'application/octet-stream'},arrayBuffer:async()=>point.bytes};
  }
  assert.equal(url,'/api/v1/table/segments');
  assert.equal(q.get('id'),source.id);
  assert.equal(q.get('revision'),revision);
  const response=(data,status=200)=>({status,ok:status===200,json:async()=>structuredClone(data)});
  if(!q.has('scope')){
    if(fault==='changed'&&requests.length)return response({...source,revision:mismatch});
    if(fault==='incomplete')return response({...source,checked_segments:2});
    return response(source);
  }
  assert.equal(q.get('scope'),'scan');
  const height=q.has('hash')?blocks.findIndex(b=>b.selected===q.get('hash')):Number(q.get('height'));
  const keys=q.get('parts').split(',').filter(Boolean);
  requests.push(height);
  if(height===170&&keys.length)return response({error:'Dense block'},413);
  const end=Math.min(height+Number(q.get('limit')),height<64?64:height<170?170:171);
  const batch=blocks.slice(height,end).map(b=>({...b,header:{...b.header},
    parts:Object.fromEntries(keys.map(k=>[k,b.parts[k]]))}));
  if(height===64){
    if(fault==='revision')batch[0].revision=mismatch;
    if(fault==='profile')batch[0].id=mismatch;
    if(fault==='gap')batch.shift();
    if(fault==='fork')batch[0].header.previous_hash=mismatch;
  }
  return response({state:'ready',revision,id:source.id,blocks:batch});
};
async function readRows(selected,scope,signal,height){
  assert.equal(selected.revision,revision);
  assert.equal(height,170);
  signal.throwIfAborted();
  read.push(scope);
  const rows=structuredClone(blocks[height].parts[scope]);
  if(scope==='outputs'){
    if(fault==='parent')rows.at(-1).block_hash=mismatch;
    if(fault==='truncated')rows.pop();
  }
  return rows;
}
async function calculate(args,issue,resume=false){
  fault=issue;requests=[];read=[];
  const signal=new AbortController().signal;
  await continuous.verify(source,signal);
  const restart=resume?await continuous.locate(source,args.recipe,signal):null;
  return continuous.calculate({source,signal,runner,readRows,progress(){},parts,to:170,resume,point:restart,
    args:{from:0,sourceFrom:0,...args,to:170,revision},workbook:compiled,requiredParts:()=>['transactions','outputs']});
}
async function main(){
  const aborted=AbortSignal.abort();
  await assert.rejects(continuous.locate(source,stateArgs.recipe,aborted),/aborted/i);
  await assert.rejects(continuous.locate(source,{...stateArgs.recipe,name:'x'.repeat(120001)}),/120,000/);
  await assert.rejects(continuous.locate(source,{...stateArgs.recipe,formulas:[{scope:'outputs',source:'a = MISSING()'}]}),/Unknown function/);
  const result=await calculate(formulaArgs);
  assert.deepEqual(requests,[0,9,0,64,170,170]);
  assert.deepEqual(read,parts);
  assert.equal(result.tables.outputs,173);
  const page=await runner.send('page',{table:'outputs',revision,from:170,to:170});
  assert.equal(page.total,3);
  // Running totals reset at the second transaction. The other fields refer
  // to Genesis by height, block nine by hash, and the enclosing block.
  assert.deepEqual(page.rows.map(r=>r.Running),[5000000000n,1000000000n,5000000000n]);
  assert.deepEqual(page.rows.map(r=>r.Combined),[15000000170n,11000000170n,15000000170n]);
  const subset=await calculate({...formulaArgs,from:170});
  assert.equal(subset.tables.outputs,3);
  assert.deepEqual(requests,[0,9,170,170]);
  assert.deepEqual((await runner.send('page',{table:'outputs',revision})).rows,page.rows);
  await assert.rejects(calculate({...formulaArgs,sourceFrom:10,from:170}),/invalid block/);
  await assert.rejects(calculate({...stateArgs,from:9}),/Genesis/);
  await assert.rejects(runner.send('start',{...stateArgs,longRun:true,from:0,to:180000,revision}),/earlier end block/);
  assert.match(GatewayExpressions.rangeIssue('fields',[{scope:'blocks'}],0,180000),/Narrow/);
  assert.equal(GatewayExpressions.rangeIssue('fields',[{scope:'blocks'}],800000,979012),'');
  const movements=await calculate(stateArgs);
  assert.equal(movements.tables.movements,173);
  assert.deepEqual(requests,[0,64,170,170]);
  const trace=await runner.send('page',{table:'movements',kind:'forward',revision,search:'46000000000'});
  assert.deepEqual(trace.rows.map(r=>r.height),[9,170]);
  for(const [issue,pattern] of [
    ['incomplete',/complete, rechecked/],['revision',/long run changed/],['profile',/long run changed/],
    ['gap',/reordered/],['fork',/Disconnected/],['changed',/long run changed/],
    ['parent',/different parent/],['truncated',/Incomplete output/]
  ])await assert.rejects(calculate(stateArgs,issue),pattern,issue);

  // An image may have valid transport checksums while containing an incorrect
  // calculation. Resume is a preview until the independent full replay agrees.
  const distribution={mode:'state',recipe:require('../examples/table-state-distribution.json')};
  const resultHash=()=>runner.send('resultHash',{revision});
  await calculate(distribution);
  const correct=await resultHash();
  point={...await runner.send('checkpoint',{revision}),version:'d'.repeat(64)};
  const reordered=Object.fromEntries(Object.entries(distribution.recipe).reverse());
  assert.equal((await continuous.locate(source,reordered)).key.recipe,point.head.recipe_revision);
  fault='stale-recipe';
  await assert.rejects(continuous.locate(source,distribution.recipe),/Invalid restart point metadata/);
  assert.equal((await calculate(distribution,null,true)).restored,true);
  assert.equal(await resultHash(),correct);
  const text=new TextDecoder().decode(point.bytes);
  const changed=text.replace('"length":"1"','"length":"2"');
  assert.notEqual(changed,text);
  point.bytes=new TextEncoder().encode(changed);
  await assert.rejects(calculate(distribution,null,true),/restart data changed/);
  point.checksum=sha(point.bytes).toString('hex');
  assert.equal((await calculate(distribution,null,true)).restored,true);
  const preview=await resultHash();
  assert.notEqual((await calculate(distribution)).restored,true);
  const replay=await resultHash();
  assert.notEqual(preview,replay);
  assert.equal(replay,correct);
  console.log('PASS cross-chunk formulas and movements, fixed height and hash, dense fallback, mixed source, revision, gap, damage and independent replay guards.');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
