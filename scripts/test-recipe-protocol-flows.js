'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');require('../ui/shell/recipe-flow-program.js');require('../ui/shell/recipe-ord-flow.js');const P=globalThis.GatewayRecipeFlowProgram,root=path.resolve(__dirname,'..');
assert.equal(fs.readdirSync(path.join(root,'recipes/protocols')).filter(file=>file.endsWith('.json')).length,17);
const inventory=globalThis.GatewayOrdFlow.inventoryDefinition();assert.deepEqual(P.compile(inventory,P.fromDefinition(inventory)),D.read(fs.readFileSync(path.join(root,'recipes/protocols/ord-inventory-from-bitcoin.json'),'utf8')));assert.deepEqual(inventory.tables.map(t=>t.name),['reveals','diagnostics']);
for(const file of fs.readdirSync(path.join(root,'recipes/protocols'))){const d=D.read(fs.readFileSync(path.join(root,'recipes/protocols',file),'utf8'));assert(P.fromDefinition(d),file);assert.equal(d.source,'bitcoin.events');assert(d.flow.nodes.every(n=>n.kind!=='ord'));assert(Buffer.byteLength(JSON.stringify({recipe:publicDocument(d)}))<262144,'structured request exceeds existing admission limit');console.log(file,Buffer.byteLength(JSON.stringify({recipe:publicDocument(d)})),Buffer.byteLength(JSON.stringify({recipe_json:D.write(d)})));}
const child=D.read(fs.readFileSync(path.join(root,'recipes/builtins/bitmap-districts-standard-v1.json'),'utf8')),producer=globalThis.GatewayOrdFlow.definition,d=P.compose(producer,child);assert.equal(d.source,'bitcoin.events');assert.equal(d.storage,'tables.cow.v1');assert.equal(d.ordered.steps.filter(s=>s.op==='for_events').length,1);assert.deepEqual(P.fromDefinition(d),d.flow);
child.ordered.steps[0].body.push({op:'let',name:'bad',expr:{field:'undefined_input'}});assert.throws(()=>P.compose(producer,child),/undefined_input/);
console.log('Protocol graph expansion and general row-consumer composition passed.');
require('../ui/shell/recipe-ord-properties-flow.js');
const properties=globalThis.GatewayOrdPropertiesFlow.definition(),unshared=P.compose(producer,globalThis.GatewayOrdPropertiesFlow.consumer,{id:properties.id,name:properties.name});
assert(P.same(P.normalized(properties),P.normalized(unshared)),'sharing changed instructions');
assert(properties.flow.nodes.length<unshared.flow.nodes.length);
assert.deepEqual(P.shareInputs(properties.flow),properties.flow,'sharing must be idempotent');
assert.deepEqual(properties,D.read(fs.readFileSync(path.join(root,'recipes/protocols/ord-properties-from-bitcoin.json'),'utf8')));
assert(properties.flow.nodes.some(n=>n.function==='cbor_item')&&properties.flow.nodes.some(n=>n.function==='bytes_brotli'));
assert(!properties.flow.nodes.some(n=>(n.function||'').includes('ord')),'no fixed protocol decoder');
console.log('Properties composition and shared-input equivalence passed.');
