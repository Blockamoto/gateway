'use strict';
// Mount the production workspace against a minimal document. Status snapshots
// arrive through the same projection and update callback as indexes.html.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const sandbox={AbortController,window:{addEventListener(){}}};
vm.createContext(sandbox);
for(const name of ['index-transport','workspace-resources']){
 const file=path.resolve(__dirname,'../ui/shell',name+'.js');
 vm.runInContext(fs.readFileSync(file,'utf8'),sandbox,{filename:file});
}
class Element{
 constructor(){this.children=[];this.text=''}
 append(...nodes){this.children.push(...nodes)}
 prepend(...nodes){this.children.unshift(...nodes)}
 replaceChildren(...nodes){this.children=nodes;this.text=''}
 set textContent(text){this.text=String(text);this.children=[]}
 get textContent(){return this.text+this.children.map(n=>n.textContent).join(' ')}
 setAttribute(){}
}
const doc={defaultView:sandbox.window,createElement:()=>new Element(),addEventListener(){},getElementById:()=>null};
let panel,view,snapshot,resolutions=0;
const explorer={
 addPane(name,title,node){if(name==='overview')panel=node},
 registerView(name,handlers){if(name==='overview')view=handlers},
 addToolPane(){},showResource(){}
};
const workspace=sandbox.window.GatewayWorkspaceResources.mount({
 document:doc,explorer,timeline:{},status:()=>snapshot,onResolved:()=>resolutions++
});
function publish(value){
 const before=JSON.stringify(value);
 snapshot=sandbox.window.GatewayIndexTransport.visibleSnapshot(value);
 workspace.updateStatus();
 assert.equal(JSON.stringify(value),before,'Rendering must preserve saved evidence');
}
const definitions=[{id:'blocks',name:'Raw Blocks'},{id:'custom-alias',kind:'parcel'}];
const hidden=['bitmap-parcels','bitmap-parcels-canonical','bitmap-parcels-canonical-v2','bitmap-parcels-standard-v1','bitmap-parcels-'+'1'.repeat(32),'bitmap-parcel-chain-dev-v1','custom-alias'];
const jobs=hidden.map(index=>({id:'saved',index,state:'paused',height:792435,error:'Saved Parcel evidence is retained'}));
const job={id:'kept',index:'blocks',state:'paused',from:10,to:20,height:15};
publish({definitions,jobs:[...jobs,job],job:jobs[0]});
workspace.overview('activity.gateway');
assert.doesNotMatch(panel.textContent,/parcel|custom-alias/i);
assert.match(panel.textContent,/Raw Blocks.*15/);
publish({definitions,jobs:[...jobs,{...job,height:18}]});
assert.match(panel.textContent,/Raw Blocks.*18/,'Activity should update without reopening');
assert.doesNotMatch(panel.textContent,/parcel|custom-alias|15/i);
publish({definitions,jobs,job});
assert.match(panel.textContent,/Raw Blocks.*15/,'Show a visible current job when no visible queue remains');
publish({definitions,job:{...job,height:9}});
assert.match(panel.textContent,/No confirmed checkpoint/);
publish({definitions,errors:['queue: unreadable']});
assert.match(panel.textContent,/queue unavailable/);
publish({definitions,jobs,job:jobs[0]});
assert.doesNotMatch(panel.textContent,/parcel|custom-alias|Raw Blocks/i);
assert.match(panel.textContent,/No saved work/);
for(const alias of ['storage.gateway','sync.gateway']){
 const coverage=to=>({definitions,instances:[{definition:'blocks',coverage:[{from:0,to}]}]});
 publish(coverage(15));
 workspace.overview(alias);
 assert.match(panel.textContent,/Raw Blocks.*0–15/);
 publish(coverage(18));
 assert.match(panel.textContent,/Raw Blocks.*0–18/);
 publish({definitions,errors:['blocks: unreadable']});
 assert.match(panel.textContent,/coverage unavailable/);
 workspace.health(false);
 assert.match(panel.textContent,/unavailable/i);
 workspace.health(true,{render:false});
 publish(coverage(20));
 assert.doesNotMatch(panel.textContent,/unavailable/i);
 assert.match(panel.textContent,/Raw Blocks.*0–20/);
 view.deactivate();
 const previous=panel.textContent;
 publish(coverage(30));
 assert.equal(panel.textContent,previous,'A closed panel must stop updating');
}
assert.equal(resolutions,3,'Refreshes must not navigate');
console.log('Saved work and coverage PASS: filtered jobs, fresher snapshots, recovery and deactivation.');
