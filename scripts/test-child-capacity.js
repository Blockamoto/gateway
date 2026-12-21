'use strict';
// Exercise real worker messages and the production finite-range retry logic.
const assert=require('node:assert/strict');
const {columns,request}=require('./table-test-workbook');
require('../ui/shell/table-track-jobs.js');
const {childSlice}=GatewayTableTrackJobs;
const signal=new AbortController().signal,revision='a'.repeat(64);
const recipe={name:'Copies',parent:'blocks',count:'90001',functions:[],fields:['Number = occurrence']};
const checks=[];
async function scan(count,from,to){
  const b=GatewayExpressions.childBook({...recipe,count},columns,[]);
  await request('scan:start',{mode:'fields',revision,from,to,book:b.config,columns:b.columns,expected:b.data.fingerprint});
  for(let height=from;height<=to;height++){
    const selected=String(height).padStart(64,'0');
    const header={height,block_hash:selected,previous_hash:String(height-1).padStart(64,'0')};
    await request('scan:block',{header,selected,revision,parts:{}});
  }
  await request('scan:finish',{revision});
  const {tables}=JSON.parse(new TextDecoder().decode(await request('scan:snapshot',{revision})));
  checks.push([from,to,tables.blocks.length]);
}
(async()=>{
  for(let from=1;from<=3;){
    const last=await childSlice(from,3,signal,to=>scan(recipe.count,from,to));
    from=last+1;
  }
  assert.deepEqual(checks,[[1,1,90001],[2,2,90001],[3,3,90001]]);
  await assert.rejects(childSlice(4,8,signal,to=>scan('180001',4,to)),/Block 4 exceeds/);
  for(const count of ['-1','null']){
    let attempts=0;
    await assert.rejects(childSlice(5,6,signal,to=>{attempts++;return scan(count,5,to)}),/nonnegative|unavailable/);
    assert.equal(attempts,1);
  }
  const sizes=[];
  await childSlice(7,11,signal,async to=>{
    sizes.push(to);
    if(to>8)throw Object.assign(Error('snapshot'),{childCapacity:{height:null}});
  });
  assert.deepEqual(sizes,[11,9,8]);
  console.log('PASS 270003 child rows in 3 saved worker snapshots, single block limit, invalid and unavailable counts, snapshot bisection');
})().catch(e=>{console.error(e);process.exitCode=1});
