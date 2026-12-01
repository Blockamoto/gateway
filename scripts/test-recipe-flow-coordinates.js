'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs');
require('../ui/shell/recipe-document.js');require('../ui/shell/recipe-flow-editor.js');require('../ui/shell/recipe-flow-program.js');
const D=globalThis.GatewayRecipeDocument,F=globalThis.GatewayRecipeFlowEditor,P=globalThis.GatewayRecipeFlowProgram;
const cases=[...['transaction','both'].map(k=>F.starter(k)),...JSON.parse(fs.readFileSync('recipes/flows/program-cases.json','utf8')).map(c=>D.read(JSON.stringify(c.definition)))];
const withoutFlow=d=>{const out=JSON.parse(JSON.stringify(d));delete out.flow;return out;};
for(const original of cases){const editor=original.flow.version===2?P:F,d=JSON.parse(JSON.stringify(original));d.flow.nodes.forEach((n,i)=>{n.x=-9000000+i*501;n.y=9000000-i*1001;});const moved=editor.compile(d,d.flow);assert.deepEqual(withoutFlow(moved),withoutFlow(original));assert.deepEqual(editor.fromDefinition(moved),d.flow);for(const value of [-10000001,10000001,NaN,Infinity,.5]){const bad=JSON.parse(JSON.stringify(d.flow));bad.nodes[0].x=value;assert.throws(()=>editor.compile(d,bad));}}
for(const bounds of [{left:-1000,top:-2000,right:-500,bottom:-1000,width:500,height:1000},{left:-9000000,top:-9000000,right:9000240,bottom:9000200,width:18000240,height:18000200}]){const area={x:12,y:60,width:1200,height:700},v=F.fitView(bounds,area);assert(bounds.left*v.scale+v.x>=area.x);assert(bounds.top*v.scale+v.y>=area.y);assert(bounds.right*v.scale+v.x<=area.x+area.width);assert(bounds.bottom*v.scale+v.y<=area.y+area.height);}
console.log(cases.length+' signed graph round trips preserve executable definitions; unsafe coordinates rejected; negative/far Fit verified.');

