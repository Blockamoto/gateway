'use strict';
// Shared golden definitions are produced by the browser compiler and executed
// by Go tests. --write updates these reviewable examples after deliberate edits.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-flow-editor.js');
require('../ui/shell/recipe-document.js');
const D=globalThis.GatewayRecipeDocument;
const F=globalThis.GatewayRecipeFlowEditor,copy=v=>JSON.parse(JSON.stringify(v)),root=path.resolve(__dirname,'..');
const examples={};
for(const kind of ['transaction','values','scripts','both']){
 const d=F.starter(kind);d.id='flow-'+kind;d.name='Flow '+kind;d.origin=1;
 assert.deepEqual(F.fromDefinition(d),d.flow);assert.deepEqual(F.compile(d,d.flow),d);
 examples[kind]=d;
}
const fan=copy(examples.both);fan.id='flow-fanout';fan.name='Flow fan-out';
fan.flow.nodes=fan.flow.nodes.filter(n=>!['fields','retain'].includes(n.id));
fan.flow.edges=fan.flow.edges.filter(e=>e.to==='outputs');
for(const [i,field]of ['value_sats','script'].entries()){
 fan.flow.nodes.push({id:'fields-'+i,kind:'project',fields:['ref','block_hash',field],x:555,y:40+i*180},
 {id:'retain-'+i,kind:'retain',table:i?'scripts':'values',key:'ref',enabled:true,x:815,y:40+i*180});
 fan.flow.edges.push({from:'outputs',to:'fields-'+i},{from:'fields-'+i,to:'retain-'+i});
}
fan.flow.nodes.push({id:'unused',kind:'retain',table:'unused',key:'ref',enabled:false,x:815,y:400});
examples.fanout=F.compile(fan,fan.flow);assert.equal(examples.fanout.tables.length,2);
const off=copy(examples.fanout);off.flow.nodes.find(n=>n.id==='retain-1').enabled=false;
assert.equal(F.compile(off,off.flow).tables.length,1);
for(const [name,change]of Object.entries({
 version:d=>d.flow.version=2,
 operation:d=>d.flow.nodes[1].kind='ord',
 type:d=>d.flow.nodes[0].source='bitcoin.transaction',
 cycle:d=>d.flow.edges.push({from:'fields',to:'source'}),
 missing:d=>d.flow.edges.pop(),
 field:d=>d.flow.nodes.find(n=>n.id==='fields').fields=['unknown'],
 key:d=>d.flow.nodes.find(n=>n.id==='fields').fields=['script'],
 selected:d=>d.flow.nodes.find(n=>n.id==='retain').enabled=false
})){
 const d=copy(examples.both);change(d);assert.throws(()=>F.compile(d,d.flow),undefined,name);
 assert.equal(F.fromDefinition(d),null,name+' never loads a misleading graph');
}
const drift=copy(examples.both);drift.tables[0].name='changed';assert.equal(F.fromDefinition(drift),null);
const native=D.read(fs.readFileSync(path.join(root,'recipes/builtins/tx-locator.json'),'utf8'));
const graph=F.fromDefinition(native);assert(graph,'native transaction locator adopts losslessly');
const adopted=F.compile(native,graph);delete adopted.flow;assert.deepEqual(adopted,native);
for(const [name,d]of Object.entries(examples)){
 const file=path.join(root,'recipes/flows',name+'.json'),text=D.write(d);
 if(process.argv.includes('--write')){fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,text);}
 assert.deepEqual(D.read(fs.readFileSync(file,'utf8')),d,name+' browser/Go shared fixture');
}
console.log('Flow compiler: 5 golden recipes, fan-out, selection, strict round trips and invalid graphs passed.');
