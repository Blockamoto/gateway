'use strict';
// Compare the new help against assets captured from an explicitly selected
// prior compiled preview. This checks retained coverage independently of IA.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const args={};for(let i=2;i<process.argv.length;i+=2)args[process.argv[i].replace(/^--/,'')]=process.argv[i+1];
assert(args.baseline&&args.reference,'--baseline and --reference are required');
const root=path.resolve(__dirname,'..'),baseline=path.resolve(args.baseline),read=file=>JSON.parse(fs.readFileSync(file,'utf8').replace(/^\uFEFF/,''));
function model(directory){const context=vm.createContext({});context.window=context;for(const name of ['recipe-help-content.js','recipe-help.js'])vm.runInContext(fs.readFileSync(path.join(directory,name),'utf8'),context,{filename:name});return {content:context.GatewayRecipeHelpContent,build:context.GatewayRecipeHelp.buildEntries};}
const oldReference=read(path.join(baseline,'reference.json')),reference=read(path.resolve(args.reference));
// R27 added one bounded inspection action for computed inscription values.
if(reference.metadata.actions.includes('inspect_value')&&!oldReference.metadata.actions.includes('inspect_value'))oldReference.metadata.actions.push('inspect_value');
const withoutProvenance=value=>{const copy=JSON.parse(JSON.stringify(value));delete copy.reference_sha256;delete copy.source_sha256;return copy;};
assert.deepEqual(withoutProvenance(reference),withoutProvenance(oldReference),'Help reorganization must retain the installed executable catalogue, limits, metadata and tested tutorial documents.');
const before=model(baseline),after=model(path.join(root,'ui/shell'));
const oldEntries=JSON.parse(JSON.stringify(before.build(before.content,oldReference))),newEntries=JSON.parse(JSON.stringify(after.build(after.content,reference))),current=new Map(newEntries.map(entry=>[entry.id,entry]));
assert.equal(current.size,newEntries.length,'Entry IDs are unique.');
for(const entry of oldEntries){
  const found=current.get(entry.id);assert(found,'Retained entry: '+entry.id);assert.equal(found.kind,entry.kind,entry.id);
  if(!['article','reference-home'].includes(entry.kind)){
    assert.equal(found.title,entry.title,entry.id+' title');
    for(const key of ['value','scope','scopes','functionId','group','owner','name','type'])assert.deepEqual(found[key],entry[key],entry.id+' '+key);
  }
}
// Editorial updates are explicit and narrow. Other shipped lessons retain
// every block, even if the new version adds navigation or further explanation.
const updatedArticles=new Map([
  ['menus-help','R25 moves pane controls to the shared toolbar and separates topic links, disclosures, history and bottom ancestry.'],
  ['menus-wizard','R26 replaces the fixed sequence with intent- and source-dependent questions.'],
]);
for(const article of before.content.articles){
  const found=after.content.articles.find(item=>item.id===article.id);assert(found,'Retained article '+article.id);
  if(updatedArticles.has(article.id))continue;
  const retained=new Set(found.blocks.map(block=>JSON.stringify(block)));
  for(const block of article.blocks)assert(retained.has(JSON.stringify(block)),'Retained article block: '+article.id+' '+(block.text||block.type).slice(0,100));
}
const prose=content=>content.articles.filter(article=>!updatedArticles.has(article.id)).reduce((total,article)=>total+JSON.stringify(article.blocks||[]).length,0);
assert(prose(after.content)>=prose(before.content),'Preserve the depth of the article corpus.');
const counts=kind=>({before:oldEntries.filter(e=>e.kind===kind).length,after:newEntries.filter(e=>e.kind===kind).length});
console.log(JSON.stringify({passed:true,retained_entries:oldEntries.length,current_entries:newEntries.length,articles:counts('article'),explicit_editorial_updates:Object.fromEntries(updatedArticles),field_bindings:counts('field'),function_variants:counts('function'),tutorials:counts('tutorial'),result_members:counts('result-member'),article_content_characters:{before:prose(before.content),after:prose(after.content)}}));
