'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
require('../ui/shell/recipe-flow-program.js');const F=globalThis.GatewayRecipeFlowProgram,root=path.resolve(__dirname,'..'),cases=[];
for(const dir of ['recipes/builtins','recipes/core'])for(const file of fs.readdirSync(path.join(root,dir)).sort()){
 const original=D.read(fs.readFileSync(path.join(root,dir,file),'utf8')),graph=F.fromDefinition(original);assert(graph,dir+'/'+file+' must adopt losslessly');
 const d=F.compile(original,graph);assert.deepEqual(F.normalized(d),F.normalized(original));assert.deepEqual(F.fromDefinition(d),graph);cases.push({file:dir+'/'+file,definition:d});
}
const target=path.join(root,'recipes/flows/program-cases.json');if(process.argv.includes('--write'))fs.writeFileSync(target,JSON.stringify(cases.map(c=>({...c,definition:JSON.parse(D.write(c.definition))})))+'\n');assert.deepEqual(JSON.parse(fs.readFileSync(target,'utf8')).map(c=>({...c,definition:D.read(JSON.stringify(c.definition))})),cases);
const witness=cases.find(c=>c.file.endsWith('bitcoin-witnesses.json')).definition;
for(const edit of [d=>d.ordered.steps[0].body=[],d=>d.tables[0].name='changed',d=>d.flow.nodes[0].storage='tables.cow.v1',d=>d.flow.edges.push({...d.flow.edges[0]}),d=>d.flow.nodes.find(n=>n.kind==='call').function='ord_extract',d=>d.flow.nodes.find(n=>n.kind==='table').enabled=false]){const d=F.copy(witness);edit(d);assert.equal(F.fromDefinition(d),null);}
const script=F.copy(cases.find(c=>c.file.endsWith('bitcoin-script-tokens.json')).definition),table=script.flow.nodes.find(n=>n.kind==='table');script.flow.nodes.push({id:'second',kind:'table',table:'second',key:'ref',enabled:true,x:0,y:0});script.flow.edges.push({from:'second',from_port:'declare',to:script.flow.nodes[0].id,to_port:'table:second'});table.enabled=false;assert.equal(F.compile(script,script.flow).tables.length,1);assert.equal(F.compile(script,script.flow).ordered.steps[0].body[0].body.some(s=>s.op==='emit'),false);
console.log('General flow: '+cases.length+' native/core round trips, explicit declarations, output selection and drift rejection passed.');
