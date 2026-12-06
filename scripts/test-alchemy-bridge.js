'use strict';
// Exercise the workbench boundary with a simulated recipe worker and timeline.
const assert=require('node:assert/strict');
const path=require('node:path');
const fs=require('node:fs');
const vm=require('node:vm');

async function main(){
  const requests=[],events=[],changes=[];
  const listeners=new Map();
  let bridge,activate,opened,refreshes=0,added,definition;
  const root={dataset:{}};
  const window={
    addEventListener:(name,fn)=>listeners.set(name,fn),
    GatewayAlchemy:{mount(options){bridge=options;return{setVisible:value=>changes.push(value)};}}
  };
  const document={createElement:()=>root,dispatchEvent:event=>events.push(event)};
  const fetch=async(path,options)=>{
    requests.push({path,body:options.body&&JSON.parse(options.body)});
    if(path==='/api/validate')return JSON.parse(options.body).recipe.includes('wrong')
      ?{ok:false,status:400,text:async()=>'{"error":"Line 2: unknown field"}'}
      :{ok:true,text:async()=>'{"valid":true,"kind":"alchemy"}'};
    if(path==='/api/run')return {ok:true,text:async()=>'{"run_id":"test","count":26,"rows":[{"amount":18446744073709551615}]}'};
    if(path==='/api/result/test?offset=25')return {ok:true,text:async()=>'{"offset":25,"rows":[{"amount":1}]}'};
    return {ok:false,status:404,text:async()=>'{"error":"Expired preview"}'};
  };
  const scope={window,document,fetch,crypto:require('node:crypto'),CustomEvent:class{constructor(type,{detail}){Object.assign(this,{type,detail})}}};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/alchemy-bridge.js'),'utf8'),scope);
  const api=async(route,body)=>{
    if(route==='recipe-tracks'&&body){
      if(definition)assert.equal(body.previous_revision,definition.revision);
      definition={...body,revision:'rev-'+refreshes,runnable:true};
      return {entry:definition};
    }
    if(route==='recipe-tracks')return {recipes:[definition]};
    assert.equal(route,'recipe-tracks?id='+definition.id);
    return {entry:definition};
  };
  const explorer={addToolPane(key,label,panel,{onSelect}){
    assert.equal(key,'alchemy');assert.equal(label,'Alchemy');assert.equal(panel,root);activate=onSelect;return {};
  }};
  const timeline={
    getPlayhead:()=>170,
    refreshRecipes:async()=>{refreshes++},
    addSavedRecipe:async(id,revision)=>{
      assert.equal(revision,definition.revision);const existing=added===id;added=id;return {existing};
    }
  };
  const service=window.GatewayAlchemyBridge.mount({explorer,timeline,api,navigate:address=>{opened=address}});
  const select=active=>listeners.get('gateway:workspace-tab')({detail:{active}});
  assert.equal(bridge,undefined);
  activate();assert.equal(opened,'alchemy.gateway');select('alchemy');
  assert.equal(bridge.getHeight(),170);
  const recipe='blocks';
  const run=await bridge.preview({recipe,from:0});
  if(JSON.parse('1',(k,v,c)=>c?.source))assert.equal(run.rows[0].amount,'18446744073709551615');
  assert.deepEqual(requests[0],{path:'/api/run',body:{recipe,source:{mode:'single',height:0}}});
  await bridge.preview({recipe,from:10,to:12});
  assert.deepEqual(requests[1].body.source,{mode:'range',start:10,end:12});
  await assert.rejects(bridge.preview({recipe,from:10,to:9}),/valid block range/);
  const second=await bridge.page({run_id:run.run_id,offset:25});
  assert.equal(second.rows[0].amount,1);
  await assert.rejects(bridge.page({run_id:'bad',offset:0}),/Expired preview/);
  const draft='blocks\ningredient nonce\ncollect nonce';
  await bridge.validateText(draft);
  assert.deepEqual(requests.at(-1),{path:'/api/validate',body:{recipe:draft,source:{mode:'single',height:0}}});
  await assert.rejects(bridge.validateText(draft.replace('nonce','wrong')),/Line 2: unknown field/);
  assert.equal(definition,undefined);assert.equal(refreshes,0);
  const saved=await bridge.save({recipe,title:'  Totals  '});
  assert.equal(saved.title,'Totals');assert.match(saved.id,/^recipe-/);assert.equal(added,undefined);
  assert.equal((await bridge.list())[0],saved);assert.equal(await bridge.load(saved.id),saved);
  assert.equal((await bridge.addTrack(saved)).existing,false);
  assert.equal((await bridge.addTrack(saved)).existing,true);
  assert.equal(refreshes,1);
  await bridge.save(saved);assert.equal(refreshes,2);
  bridge.openResults(saved.id,0);assert.equal(events[0].detail.id,saved.id);assert.equal(events[0].detail.height,0);
  const pulses=[],unsub=bridge.onActivity(data=>pulses.push(data));
  const consumer={index:saved.id,height:0,state:'running',recipe_revision:saved.revision};
  const status={run:{run:{id:'first',state:'running',request:{consumers:[{index:saved.id,recipe:true,armed:true}]},consumers:[consumer,{index:'blocks'}]}}};
  service.update(status);assert.equal(pulses.length,1);assert.equal(pulses[0].height,0);assert.equal(pulses[0].revision,saved.revision);
  select('index');consumer.height=5;service.update(status);assert.equal(pulses.length,1);
  select('alchemy');assert.equal(pulses[1].height,5);assert.deepEqual(changes,[true,false,true]);
  unsub();service.update(status);assert.equal(pulses.length,2);
  console.log('Alchemy preview, paging, save, timeline placement and activity passed');
}
main().catch(error=>{console.error(error);process.exitCode=1});

