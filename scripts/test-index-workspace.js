'use strict';
// Exercise the shipped workspace controller with stale status and saved navigation.
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict');
const {Node,documentFor}=require('./index-dom-fixture');
const html=fs.readFileSync('ui/shell/indexes.html','utf8'),{doc,nodes}=documentFor(html);
for(const id of ['timeline-inspector','workspace-viewport-body'])nodes.set(id,new Node());
nodes.set('al-inspection',Object.assign(new Node(),{hidden:true}));
doc.body.classList.contains=value=>value==='embedded';
doc.addEventListener=()=>{};
const listeners=new Map(),messages=[],calls=[],tabs=[],focus=[],selections=[],panes=[];
let received,delay,timer,timelineOptions;
const snapshot={
  definitions:[{id:'blocks',name:'Raw Blocks',buildable:true,dependencies:['headers']},{id:'headers',name:'Headers'},{id:'block-height',name:'Block Hashes',default_track:true},{id:'inscriptions',name:'Retired'}],
  providers:[{id:'headers',provider:'Bitcoin fixture'},{id:'blocks',provider:'Raw fixture'}],
  instances:[{definition:'blocks'},{definition:'inscriptions'}],
  live:[],timeline:{tracks:[]},run:{prepared:{consumers:[{index:'saved-recipe',recipe:true,armed:true}]}}
};
const reads=[];
const window={
  GatewayTableFields:{mountSources(){return {dismiss(){return false},open(){},close(){},activate(){}};}},
  addEventListener(type,fn){if(!listeners.has(type))listeners.set(type,[]);listeners.get(type).push(fn);},
  GatewayIndexTimeline:{mount(options){timelineOptions=options;return {health(){},render(status){received=status;},select:id=>selections.push(id),refreshRecipes(){},cancelPendingNavigation(){},acceptGlobalResource(){}};}},
  GatewayTimelineExplorer:{mount(){return {cancelResource(){},focus:value=>focus.push(value),navigate:address=>focus.push(address),health(){},setTab:name=>tabs.push(name),addToolPane:name=>panes.push(name)};}},
  GatewayAlchemyBridge:{mount({explorer}){explorer.addToolPane('alchemy');return {update(){},open(){}};}},
  GatewayIndexBrowser:{mount(){return {activate(){},follow:value=>focus.push(value),refreshTable(){reads.push('all')},refreshBlockView(){reads.push('block')},refreshPublished(...args){reads.push(Array.from(args))},refreshRecipes(){},suspend(){}};}},
  GatewayIndexWorkspace:{mountLayout(){}},
  GatewayWorkspaceResources:{mount(options){return {overview:address=>options.onResolved(address),health(){},updateStatus(){},showIndexDelete(){},suspend(){}};}}
};
const parent={postMessage:value=>messages.push(value)},location={search:'?embedded=1',origin:'http://fixture.local'};
const context=vm.createContext({document:doc,window,location,parent,URLSearchParams,console,
  fetch:async(url,options)=>{calls.push([url,options.method||'GET']);return {ok:true,json:async()=>snapshot};},
  setTimeout:(fn,ms)=>{timer=fn;delay=ms;return 1;},clearTimeout:()=>{timer=null;}
});
for(const file of ['index-transport','index-help-content'])vm.runInContext(fs.readFileSync('ui/shell/'+file+'.js','utf8'),context);
const scripts=[...html.matchAll(/<script nonce="__INDEX_NONCE__">([\s\S]*?)<\/script>/g)]
  .map(match=>match[1]).filter(source=>source.includes('GatewayIndexTimeline.mount('));
assert.equal(scripts.length,1,'Select the workspace controller independently of earlier bootstrap scripts');
vm.runInContext(scripts[0],context);
const flush=()=>new Promise(resolve=>setImmediate(resolve));
(async()=>{
  await flush();
  assert.ok(received,nodes.get('message').textContent);
  assert.deepEqual(Array.from(received.definitions,d=>d.id),['blocks','headers','block-height']);
  assert.equal(selections.at(-1),'block-height','Default selection is independent of catalogue ordering');
  assert.equal(received.run.prepared.consumers[0].index,'saved-recipe');
  assert.equal(messages.find(value=>value.type==='gateway:index-status').localIndexes,1);
  assert.deepEqual(panes,['alchemy','index']);
  assert(!html.includes('/shell/index-recipe-tracks.js'));
  for(const address of ['alchemy.gateway','recipe.gateway','recipes.gateway','recipe-editor.gateway']){
    tabs.length=0;
    await vm.runInContext("navigateWorkspace('"+address+"')",context);
    assert.deepEqual(tabs,['alchemy'],address+' must reach Alchemy without starting work');
  }
  timelineOptions.select('blocks','advanced');
  assert.equal(selections.at(-1),'blocks');
  assert.equal(tabs.at(-1),'inspector');
  assert.match(nodes.get('index-requirements').children.map(node=>node.textContent).join(' '),/Headers/i);
  assert.match(nodes.get('index-evidence').textContent,/Raw fixture/);
  assert(!nodes.get('index-evidence').textContent.includes('Bitcoin fixture'));
  timelineOptions.select('inscriptions','advanced');
  assert.equal(selections.at(-1),'blocks','A stale selection cannot reopen a retired panel');
  timelineOptions.onFocus({index:'blocks',height:12,immediate:false});
  assert.equal(focus.at(-1).height,12);
  await vm.runInContext("navigateWorkspace('0.12.bitcoin')",context);
  assert.equal(focus.at(-1),'0.12.bitcoin');
  assert.deepEqual(calls,[['/api/v1/index/status','GET']],'Viewing a track and selecting a coordinate starts no work');
  assert.equal(typeof timer,'function');assert.equal(delay,5000);
  reads.length=0;
  vm.runInContext("refreshSparseCoverage('table'); refreshSparseCoverage('navigation'); refreshSparseCoverage()",context);
  assert.deepEqual(reads,['block','all','all'],'Only idle Table navigation may reuse recipe columns');
  snapshot.run.run={id:'fixture',state:'running',consumers:[{index:'blocks'}]};
  await vm.runInContext('refresh({progressOnly:true})',context);
  assert.equal(delay,1000,'Active jobs refresh progress more frequently');
  vm.runInContext("refreshSparseCoverage('table')",context);
  assert.equal(reads.at(-1),'all','An active run may have published a result');
  const publish=run=>{context.trackRun=run;vm.runInContext('refreshPublishedRows(trackRun,false)',context)};
  const consumer={index:'saved-recipe',recipe_revision:'pinned',height:4,added_blocks:1};
  const run={id:'active',consumers:[consumer,{index:'headers',height:25}]};
  const start=reads.length;
  publish(run);publish(run);
  consumer.height=6;consumer.added_blocks=3;publish(run);
  consumer.height=3;consumer.added_blocks=1;publish(run);
  assert.deepEqual(reads.slice(start),[['saved-recipe','pinned',0,4],['saved-recipe','pinned',5,6],['saved-recipe','pinned',0,6]]);
  consumer.height=-1;consumer.added_blocks=0;publish(run);
  assert.deepEqual(reads.at(-1),['saved-recipe','pinned',0,3],'Discarded checkpoints invalidate formerly covered heights');
  const beforeTerminal=reads.length;
  snapshot.run.run.state='complete';
  await vm.runInContext('refresh({progressOnly:true})',context);
  assert(reads.length>beforeTerminal&&reads.at(-1)==='all','Recheck recipe columns on completion');
  assert.deepEqual(calls.slice(-2).map(call=>call[0]),['/api/v1/index/progress','/api/v1/index/status'],'A terminal progress observation refreshes detailed coverage');
  const visibility=async(visible,source=parent,origin=location.origin)=>{
    for(const fn of listeners.get('message'))fn({source,origin,data:{type:'gateway:workspace-visibility',visible}});
    await flush();
  };
  const scheduled=timer,prior=calls.length;
  await visibility(false,{});await visibility(false,parent,'https://other.invalid');
  assert.equal(timer,scheduled,'Unrelated frames cannot suspend the workspace');
  await visibility(false);assert.equal(timer,null);
  await visibility(true);
  assert.deepEqual(calls.slice(prior),[['/api/v1/index/status','GET']]);
  assert.equal(delay,5000);
  console.log('PASS workspace controller, recipe aliases, read-only selection, progress polling and visibility');
})().catch(error=>{console.error(error);process.exitCode=1;});
