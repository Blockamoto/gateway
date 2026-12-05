'use strict';
// Use the real Alchemy parser and a registry stub. No block or result reads.
const assert=require('node:assert/strict');
global.window=global;
for(const file of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy','alchemy-bridge']){
  require('../ui/shell/'+file+'.js');
}
let bridge,show,reply;
const calls=[];
global.document={createElement:()=>({dataset:{}})};
global.addEventListener=(type,fn)=>{if(type==='gateway:workspace-tab')show=fn};
global.fetch=()=>{calls.push('network');throw Error('unexpected network access')};
GatewayAlchemy.mount=options=>{bridge=options};
GatewayAlchemyBridge.mount({
  explorer:{addToolPane:()=>({})},timeline:{},api:async(...args)=>{
    calls.push(args);
    if(reply instanceof Error)throw reply;
    return reply;
  }
});
show({detail:{active:'alchemy'}});
const span=(from,to)=>({from,to});
const entry=(id,recipe,segments,extra={})=>({
  id,title:'Recipe '+id,revision:'head',kind:'alchemy',recipe:'blocks\n'+recipe,
  coverage:segments.map(([start_height,end_height])=>({start_height,end_height})),...extra
});
const direct='ingredient value_sats\ncollect amounts';
async function inspect(recipes,fields=['value_sats'],from=0,to=9){
  reply=Array.isArray(recipes)?{recipes}:recipes;
  const before=calls.length;
  const results=await bridge.coverage({fields,from,to});
  assert.deepEqual(calls.slice(before),fields.length?[['recipe-tracks']]:[]);
  return results;
}
async function main(){
  const a=entry('a',direct,[[2,3],[0,0],[6,6]],{runnable:false});
  const b=entry('b',direct+'\nbranch amounts\ncollect second',[[2,5],[8,12]]);
  const c=entry('c','ingredient value_sats\nfilter ge 2\ncollect high',[[0,9]]);
  const d=entry('d','state from 0\ningredient value_sats\nsum by block\ncollect total running',[[0,9]]);
  const e=entry('e','ingredient value_sats\nbetween 5 *\ncollect window',[[0,9]]);
  const f=entry('f','ingredient raw_block\ncollect raw',[[0,9]]);
  assert.deepEqual(await inspect([a,b,c,d,e,f],['value_sats','nonce','raw_block','nonce']),[
    {field:'value_sats',status:'partial',ranges:[span(0,0),span(2,6),span(8,9)],gaps:[span(1,1),span(7,7)],sources:['Recipe a','Recipe b']},
    {field:'nonce',status:'missing',ranges:[],gaps:[span(0,9)],sources:[]},
    {field:'raw_block',status:'complete',ranges:[span(0,9)],gaps:[],sources:['Recipe f']}
  ]);
  assert.equal((await inspect([a],undefined,0,0))[0].status,'complete');
  assert.deepEqual(await inspect([],[]),[]);
  const truncated=entry('capped',direct,[[0,3],[5,4096]],{coverage_truncated:true});
  const [limited]=await inspect([truncated],undefined,3,9000);
  assert.deepEqual(limited,{field:'value_sats',status:'unknown',ranges:[span(3,3),span(5,4096)],gaps:[span(4,4)],sources:['Recipe capped']});
  assert.equal((await inspect([truncated],undefined,5,6))[0].status,'complete');
  assert.equal((await inspect([truncated],undefined,4100,4110))[0].status,'unknown');
  assert.equal((await inspect([truncated,entry('other',direct,[[4100,4110]])],undefined,4100,4110))[0].status,'complete');
  const old=entry('a',direct,[[0,9]],{revision:'old'});
  for(const source of [[a,old],[{...old,revision:''}],[{...old,coverage_error:'unavailable'}],[{...old,coverage:null}],
    [{...old,coverage:[{}]}],new Error('offline'),{},[entry('future','ingredient value_sats\nfuture step\ncollect x',[[0,9]])]]){
    assert.deepEqual(await inspect(source),[{field:'value_sats',status:'unknown',ranges:[],gaps:[],sources:[]}]);
  }
  const before=calls.length;
  await assert.rejects(bridge.coverage({fields:['height'],from:2,to:1}),/valid block range/);
  assert.equal(calls.length,before);
  console.log('Saved field coverage passed across sparse and truncated histories, unavailable sources and changed revisions.');
}
main().catch(e=>{console.error(e);process.exitCode=1});
