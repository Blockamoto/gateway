'use strict';
const assert=require('node:assert/strict');
const {columns,request}=require('./table-test-workbook');
require('../ui/shell/table-track-jobs.js');
const api=GatewayExpressions;
const make=(fn,arg,first,last,op='+',n=1)=>api.compile({columns,
  functions:[fn+'('+arg+') = '+arg+' '+op+' '+n],
  formulas:[{scope:'blocks',source:first+' = '+fn+'(height)'},{scope:'blocks',source:last+' = ['+first+'] > 1'}]});
async function main(){
  const a=make('plus','n','One more','Final'),b=make('increment','z','Alias','Flag');
  assert.equal(a.calculationId,b.calculationId);
  assert.notEqual(a.fingerprint,b.fingerprint);
  assert.equal(a.fields[1].calculationId,b.fields[1].calculationId);
  for(const changed of [make('plus','n','One more','Final','-'),make('plus','n','One more','Final','+',2)])
    assert.notEqual(a.fields[1].calculationId,changed.fields[1].calculationId);
  const external=async(sources,helper)=>api.compile({columns,external:await request('validate',{sources}),
    formulas:[{scope:'blocks',source:'Ordinal = '+helper+'(height)'}]});
  const first=await external(['function plus(n){return n+1n;}','function up(n){return plus(n);}'],'up');
  const second=await external(['function newName(z) { return helper(z); }','function helper(value) { /* demo */ return value + 1n; }'],'newName');
  assert.equal(first.calculationId,second.calculationId);
  assert.notEqual(first.fingerprint,second.fingerprint);
  const third=await external(['function plus(n){return n+2n;}','function up(n){return plus(n);}'],'up');
  assert.notEqual(first.calculationId,third.calculationId);
  const nested=count=>api.childPlan({name:'Test',parent:'blocks',count,fields:['Index = occurrence + 1']},columns).fields[0];
  assert.notEqual(nested('1').calculationId,nested('2').calculationId);
  const config={external:[],functions:['plus(n) = n + 1'],formulas:a.fields.map(({scope,source})=>({scope,source}))};
  const book=GatewayTableTrackJobs.isolate(a.fields[1],{columns,config,fields:a.fields,data:{}});
  assert.equal(book.config.collect,a.fields[1].fingerprint);
  const revision='a'.repeat(64),selected='b'.repeat(64);
  const start={mode:'fields',revision,from:1,to:1,book:book.config,columns,expected:book.data.fingerprint};
  const scan=async spec=>{
    await request('scan:start',spec);
    await request('scan:block',{header:{height:1,block_hash:selected},parts:{},revision,selected});
    await request('scan:finish',{revision});
    return JSON.parse(new TextDecoder().decode(await request('scan:snapshot',{revision})));
  };
  const result=await scan(start);
  assert.deepEqual(result.tables.blocks.fields,{Final:[true]});
  assert.deepEqual(Object.keys(result.summary),['blocks.Final']);
  assert.deepEqual(result,await scan(start));
  const full=await scan({...start,book:config});
  assert.deepEqual(Object.keys(full.tables.blocks.fields),['One more','Final']);
  console.log('PASS comparison identities, approval separation, chained dependency changes, child count and result-only collection');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
