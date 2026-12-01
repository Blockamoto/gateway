'use strict';
// Prose must stay tied to the constructors actually offered by File.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const root=path.resolve(__dirname,'..'),context=vm.createContext({TextEncoder});context.window=context;
for(const name of ['recipe-ordered-editor.js','recipe-help-content.js'])vm.runInContext(fs.readFileSync(path.join(root,'ui/shell',name),'utf8'),context,{filename:name});
const pairs=[['starter-state','initialTables'],['starter-reveals','initialReveals'],['starter-headers','initialHeaders'],['starter-blocks','initialBlocks'],['starter-bodies','initialBodies']];
for(const [id,factory]of pairs){
 const recipe=context.GatewayOrderedRecipeEditor[factory](),article=context.GatewayRecipeHelpContent.articles.find(item=>item.id===id);assert(article,id);
 const text=JSON.stringify(article.blocks);
 for(const fact of [recipe.id,recipe.name,recipe.source,recipe.history,recipe.storage,'origin '+recipe.origin,...recipe.tables.flatMap(table=>[table.name,table.key])])assert(text.includes(fact),id+' explains current '+fact);
 const steps=recipe.ordered.steps[0].body,emission=steps.find(step=>step.op==='emit');
 if(emission){for(const field of Object.keys(emission.expr.object))assert(text.includes(field),id+' explains emitted '+field);assert.equal(recipe.history,'sparse');}
 else{assert(text.includes('total'));assert(text.includes('add_money'));assert(text.includes('uint'));assert.equal(recipe.storage,'tables.cow.v1');}
 if(recipe.source==='bitcoin.block_body'){assert(!Object.hasOwn(emission.expr.object,'height'));assert(text.includes('no height field'));}
 assert(text.includes('Neither action starts indexing'),id+' explains the execution boundary');
}
console.log(JSON.stringify({passed:true,starter_articles:pairs.length,scope:'Actual File constructors, emitted fields, keys, origins, storage and execution boundary.'}));
