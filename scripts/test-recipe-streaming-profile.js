'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const assert=require('node:assert/strict'),fs=require('node:fs');
require('../ui/shell/recipe-flow-program.js');
const P=globalThis.GatewayRecipeFlowProgram,clone=x=>JSON.parse(JSON.stringify(x));
const d=D.read(fs.readFileSync('recipes/protocols/ord-inventory-from-bitcoin.json','utf8'));
assert.equal(d.execution_profile,'gateway-ordered-streaming-v2');
const g=P.fromDefinition(d);assert(g);
assert.equal(g.nodes.find(n=>n.kind==='source').execution_profile,d.execution_profile);
assert.deepEqual(P.normalized(P.compile(d,g)),P.normalized(d));
for(const op of ['builder_begin','builder_add','builder_freeze','builder_drop','for_script_tokens'])assert(g.nodes.some(n=>n.op===op),op);
const begin=g.nodes.find(n=>n.op==='builder_begin');assert(['list','bytes','groups'].includes(begin.builder_kind));
assert.equal(begin.kind,'step','builder kind cannot overwrite graph node kind');
const frozen=g.nodes.find(n=>n.op==='builder_freeze');assert(frozen.name&&frozen.as);
const loop=g.nodes.find(n=>n.op==='for_script_tokens');
assert(g.edges.some(e=>e.from===loop.id&&e.from_port==='body'));
assert(g.edges.some(e=>e.from===loop.id&&e.from_port==='else'));
const noProfile=clone(g);delete noProfile.nodes.find(n=>n.kind==='source').execution_profile;
assert.throws(()=>P.compile(d,noProfile),/streaming execution profile/i);
const unsupported=clone(g);unsupported.nodes.find(n=>n.kind==='source').execution_profile='unknown';
assert.throws(()=>P.compile(d,unsupported),/Unsupported execution profile/);
const drift=clone(d);drift.flow.nodes.find(n=>n.op==='builder_freeze').as='different_result';
assert.equal(P.fromDefinition(drift),null,'a changed output binding cannot retain the previous AST');
const malformed=clone(g);malformed.nodes.find(n=>n.op==='builder_begin').builder_kind='object';
assert.throws(()=>P.compile(d,malformed),/builder kind/);
const producer={format:'gateway-recipe',version:1,id:'producer',name:'Producer',source:'bitcoin.events',origin:0,history:'sparse',storage:'rows.json.v1',execution_profile:d.execution_profile,dependencies:[],tables:[{name:'items',key:'ref'}],ordered:{steps:[{op:'for_events',body:[
  {op:'builder_begin',name:'parts',kind:'list'},
  {op:'builder_add',name:'parts',as:'prior',expr:{field:'height'}},
  {op:'builder_freeze',name:'parts',as:'values'},
  {op:'emit',table:'items',key:{literal:{kind:'text',text:'one'}},expr:{object:{height:{field:'height'},values:{var:'values'}}}}
]}]}};
const consumer={format:'gateway-recipe',version:1,id:'consumer',name:'Consumer',source:'bitcoin.events',origin:0,history:'sparse',storage:'rows.json.v1',dependencies:[],tables:[{name:'result',key:'ref'}],ordered:{steps:[{op:'for_events',body:[{op:'emit',table:'result',key:{literal:{kind:'text',text:'one'}},expr:{object:{height:{field:'height'}}}}]}]}};
const composed=P.compose(producer,consumer),body=composed.ordered.steps[0].body;
assert.equal(composed.execution_profile,d.execution_profile);
assert.equal(body[0].kind,'list');assert.equal(body[0].name,'producer_parts');
assert.equal(body[1].as,'producer_prior');assert.equal(body[2].as,'producer_values');
assert(P.fromDefinition(composed),'composition must preserve builder result names and kind');
console.log('Streaming profile, builder bindings, token branches and independent graph drift fences passed.');
