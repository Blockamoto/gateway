'use strict';
// Home opens the Indexes overview. Exercise the same snapshot and card model
// that indexes.html and the live timeline use, without starting a poller.
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const context=vm.createContext({window:{}});
for(const file of ['index-transport.js','index-cards.js']){
 vm.runInContext(fs.readFileSync(path.join(__dirname,'../ui/shell',file),'utf8'),context,{filename:file});
}
const {GatewayIndexTransport:transport,GatewayIndexCards:cards}=context.window;
const base=['headers','blocks','block-height'];
const all=[...base,'bitmap-parcels-standard-v1-replay','tx-locator','saved-custom-alias'];
const consumers=[{index:'blocks',armed:true},{index:'tx-locator',armed:true},{index:'saved-recipe',armed:true,recipe:true}];
const jobs=all.map(index=>({id:index,index,outputs:all,consumers,progress:consumers}));
const input={
 definitions:all.map(id=>({id,name:id==='headers'?'Headers':id,buildable:true})),
 providers:all.map(id=>({id})),instances:all.map(definition=>({definition})),
 live:all.map(index=>({index,enabled:true,state:'synced'})),
 timeline:{tracks:all.map(id=>({id}))},browse:consumers,jobs,job:jobs.at(-1),
 errors:['ordinary source error','blocks: source <unavailable>'],
 run:{prepared:{consumers},run:{request:{consumers},consumers}}
};
const original=JSON.stringify(input);
const view=transport.visibleSnapshot(input);
const ids=rows=>Array.from(rows,row=>row.index||row.definition||row.id);
for(const rows of [view.definitions,view.providers,view.instances,view.live,view.timeline.tracks,view.jobs]){
 assert.deepEqual(ids(rows),base);
}
assert.equal(view.definitions[0].name,'Block Headers');
assert.equal(view.job,null);
assert.deepEqual(ids(view.browse),['blocks']);
assert.deepEqual(view.errors,input.errors);
for(const job of view.jobs){
 assert.deepEqual(Array.from(job.outputs),base);
 assert.deepEqual(ids(job.consumers),['blocks']);
 assert.deepEqual(ids(job.progress),['blocks']);
}
for(const rows of [view.run.prepared.consumers,view.run.run.request.consumers,view.run.run.consumers]){
 assert.deepEqual(ids(rows),['blocks','saved-recipe']);
}
assert.equal(view.run.run.hidden_processing_unavailable,true);
assert.equal(JSON.stringify(input),original,'filtering must leave the saved document intact');
const blocks=view.definitions.find(d=>d.id==='blocks');
const state=policy=>cards.model(blocks,{live:[{index:'blocks',enabled:true,state:'synced',...policy}]}).state;
const fresh={tip_fresh:true,lag_known:true,lag:0};
assert.equal(state(fresh),'Caught up');
for(const patch of [{tip_fresh:false},{lag_known:false},{lag:4}]){
 assert.equal(state({...fresh,...patch}),'Freshness unknown');
}
assert.equal(state({state:'catching_up',lag:4}),'Catching up');
console.log('PASS overview visibility, job filtering, saved recipe membership and Live freshness');
