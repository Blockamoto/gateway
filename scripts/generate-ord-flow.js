'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs=require('node:fs'),path=require('node:path');require('../ui/shell/recipe-flow-program.js');require('../ui/shell/recipe-ord-flow.js');const P=globalThis.GatewayRecipeFlowProgram,d=globalThis.GatewayOrdFlow.definition,g=P.fromDefinition(d);if(!g)throw Error('Ord primitive recipe did not adopt losslessly');
function write(result){const target=path.resolve(__dirname,'../recipes/protocols/'+result.id+'.json');fs.mkdirSync(path.dirname(target),{recursive:true});fs.writeFileSync(target,JSON.stringify(publicDocument(result))+'\n');console.log(JSON.stringify({nodes:result.flow.nodes.length,edges:result.flow.edges.length,bytes:Buffer.byteLength(JSON.stringify(result)),file:target}));}
write(P.compile(d,g));
const inventory=globalThis.GatewayOrdFlow.inventoryDefinition();write(P.compile(inventory,P.fromDefinition(inventory)));
const districtInputGraph=P.fromDefinition(inventory);districtInputGraph.nodes.find(n=>n.kind==='table'&&n.table==='diagnostics').enabled=false;
const districtInput=P.compile(inventory,districtInputGraph),districtConsumer=D.read(fs.readFileSync(path.resolve(__dirname,'../recipes/builtins/bitmap-districts-standard-v1.json'),'utf8'));
write(P.compose(districtInput,districtConsumer,{id:'bitmap-districts-from-bitcoin-v2',name:'Standard V1 Districts from Bitcoin bytes (streaming)'}));
require('../ui/shell/recipe-ord-properties-flow.js');write(globalThis.GatewayOrdPropertiesFlow.definition());
write(globalThis.GatewayOrdPropertiesFlow.metadataDefinition());
for(const name of ['bitmap-districts-standard-v1','bitmap-parcel-claims-standard-v1',...['retained-raw','tx-locators','txio-links'].map(p=>'bitmap-parcels-standard-v1-'+p)]){
 const child=D.read(fs.readFileSync(path.resolve(__dirname,'../recipes/builtins/'+name+'.json'),'utf8'));
 write(P.compose(d,child,{id:name.replace('standard-v1','from-bitcoin'),name:child.name+' from Bitcoin bytes'}));
}
