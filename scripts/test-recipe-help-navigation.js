'use strict';
// The hierarchy must preserve the installed catalogue and give every entry one
// canonical home. Run against the same reference JSON used for preservation.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const root=path.resolve(__dirname,'..'),flag=process.argv.indexOf('--reference');
assert(flag>=0&&process.argv[flag+1],'Usage: node scripts/test-recipe-help-navigation.js --reference <help-reference.json>');
const reference=JSON.parse(fs.readFileSync(path.resolve(process.argv[flag+1]),'utf8').replace(/^\uFEFF/,''));
const context=vm.createContext({});context.window=context;
for(const file of ['recipe-help-content.js','recipe-help.js'])vm.runInContext(fs.readFileSync(path.join(root,'ui/shell',file),'utf8'),context,{filename:file});
const content=context.GatewayRecipeHelpContent,{buildEntries,buildNavigation,searchEntries}=context.GatewayRecipeHelp;
assert.equal(typeof buildNavigation,'function','The reader exports its actual hierarchy builder.');
const entries=buildEntries(content,reference),navigation=buildNavigation(content,entries),byEntry=new Map(entries.map(e=>[e.id,e]));
assert.deepEqual(Array.from(navigation.errors),[],'Current reference has no navigation diagnostics.');
function auditGraph(nav,expected){
  const seen=new Set(),placements=new Map();
  function walk(node,parent,path){
    assert(!path.includes(node.id),'No cycle: '+[...path,node.id].join(' → '));
    assert(!seen.has(node.id),'One reachable node: '+node.id);seen.add(node.id);
    assert.equal(nav.nodeMap.get(node.id),node,'Node lookup preserves identity: '+node.id);
    assert.equal(node.parentId,parent?.id,'Exact parent: '+node.id);
    const trail=nav.breadcrumbs.get(node.id);assert(trail,'Breadcrumb exists: '+node.id);
    assert.deepEqual(Array.from(trail,n=>n.id),[...path,node.id],'Breadcrumb is the actual ancestry: '+node.id);
    if(node.entryId){placements.set(node.entryId,(placements.get(node.entryId)||0)+1);assert.equal(node.id,node.entryId);assert.equal(nav.entryMap.get(node.entryId),node);}
    let count=node.entryId?1:0;
    for(const child of node.children){walk(child,node,[...path,node.id]);count+=child.entryCount;}
    assert.equal(node.entryCount,count,'Descendant count: '+node.id);
  }
  walk(nav.home,undefined,[]);
  assert.equal(seen.size,nav.nodeMap.size,'No unreachable navigation nodes.');
  assert.deepEqual(Array.from(nav.roots,n=>n.id),Array.from(nav.home.children,n=>n.id));
  assert.equal(placements.size,expected.length,'Every entry has one canonical placement.');
  assert.equal(nav.entryMap.size,expected.length);
  for(const entry of expected)assert.equal(placements.get(entry.id),1,'Exactly one placement: '+entry.id);
}
auditGraph(navigation,entries);
const declaredEntries=[],declaredIDs=[],slots=new Map();
function declared(spec,path){
  if(spec.entry){declaredEntries.push({id:spec.entry,path});return;}
  assert(spec.id&&spec.title&&spec.summary,'A navigable category explains its purpose.');
  assert(!declaredIDs.includes(spec.id),'Unique declared category: '+spec.id);declaredIDs.push(spec.id);
  if(spec.populate){assert(!slots.has(spec.populate),'One dynamic slot: '+spec.populate);slots.set(spec.populate,spec);}
  for(const child of spec.children||[])declared(child,[...path,'nav:'+spec.id]);
}
for(const spec of content.navigation.roots)declared(spec,['nav:home']);
assert.equal(content.navigation.version,1);
assert.deepEqual(Array.from(content.navigation.roots,n=>n.id),['learn','concepts','build','run','reference']);
for(const entry of entries.filter(e=>e.kind==='article')){
  const homes=declaredEntries.filter(e=>e.id===entry.id);assert.equal(homes.length,1,'Article has an explicit curriculum home: '+entry.id);
  assert.deepEqual(Array.from(navigation.breadcrumbs.get(entry.id),n=>n.id),[...homes[0].path,entry.id]);
}
function partition(groups,actual,label){
  const names=Array.from(groups||[]).flatMap(g=>Array.from(g.names||[]));
  assert.equal(new Set(names).size,names.length,'No repeated '+label+' purpose membership.');
  assert.deepEqual([...names].sort(),[...new Set(actual)].sort(),'Every current '+label+' has an intentional purpose group.');
}
partition(slots.get('functions').functionGroups,entries.filter(e=>e.kind==='function').map(e=>e.title),'function name');
partition(slots.get('syntax').groups,Object.keys(reference.syntax),'syntax group');
for(const entry of entries){
  const node=navigation.entryMap.get(entry.id),parent=navigation.nodeMap.get(node.parentId),trail=navigation.breadcrumbs.get(entry.id);
  if(entry.kind==='argument')assert.equal(parent.entryId,entry.functionId,'Argument belongs to its exact signature.');
  if(entry.kind==='function'){
    assert.equal(parent.id,'nav:function:'+entry.title);
    const family=slots.get('functions').functionGroups.find(g=>g.names.includes(entry.title));
    assert.equal(parent.parentId,'nav:'+family.id,'Function name belongs to its purpose group.');
    assert(node.title.includes(entry.title)&&node.title.includes(' → '),'Signature labels expose input and result types.');
    assert(Array.isArray(entry.scopes)&&entry.scopes.length,'Every callable retains actual admitted contexts.');
  }
  if(entry.kind==='property')assert.equal(parent.entryId,'syntax:'+entry.group);
  if(entry.kind==='field'){
    const owner=trail[trail.length-3];
    const contract=entries.find(e=>e.kind==='contract'&&e.id.startsWith('contract:')&&e.scope===entry.scope);
    assert.equal(owner.entryId,contract?.id||'source:'+entry.scope,'Field belongs to its exact contract, including profile.');
    assert(node.title.includes(entry.value.dynamic_tail?'one additional key':'exact path'),'Dynamic-tail and exact paths have distinct labels.');
    assert(trail.some(n=>n.title===entry.scope),'Breadcrumb retains full source/state/profile context.');
  }
  if(entry.kind==='result-member')assert.equal(parent.entryId,'result:'+entry.owner,'Member belongs to its result object.');
  if(entry.kind==='result'){
    const expected=entry.owner==='cbor_map_pair'?'result:cbor_item:pairs':entry.owner==='groups_builder_entry'?'operation:builder_freeze':byEntry.has('operation:'+entry.owner)?'operation:'+entry.owner:'nav:function:'+entry.owner;
    assert.equal(parent.id,expected,'Structured result has its actual producer or containing member: '+entry.owner);
  }
  if(entry.kind==='tutorial')assert.equal(parent.id,entry.value.id==='tutorial-output-values'?'tutorial-bitcoin':entry.value.id,'Checked JSON belongs to its walkthrough.');
  if(entry.kind==='glossary')assert.equal(parent.id,'glossary');
}
let links=0;
function auditLinks(value,owner){
  if(!value||typeof value!=='object')return;
  if(value.type==='links')for(const link of value.items||[]){links++;assert(link.label&&link.id,'Crosslink has a readable label and exact target.');assert(navigation.nodeMap.has(link.id),'Crosslink resolves: '+owner+' → '+link.id);}
  for(const child of Object.values(value))if(child&&typeof child==='object')Array.isArray(child)?child.forEach(v=>auditLinks(v,owner)):auditLinks(child,owner);
}
for(const article of content.articles)auditLinks(article.blocks,article.id);
assert(links>100,'Narrative pages retain contextual onward links.');
assert.equal(searchEntries(entries,'uint')[0].id,'expressions','A beginner type query offers the value/type concept before partial-name functions.');
assert.equal(searchEntries(entries,'bytes_sha256')[0].kind,'function','An exact function query still leads to the exact callable.');
// A branch-scoped query cannot leak similarly named fields from another contract.
for(const source of entries.filter(e=>e.kind==='source')){
  const ids=new Set(entries.filter(e=>navigation.breadcrumbs.get(e.id).some(n=>n.id===source.id)).map(e=>e.id));
  assert(ids.size>0);
  assert(searchEntries(entries,'','',ids).every(e=>ids.has(e.id)));
}
const clone=value=>JSON.parse(JSON.stringify(value));
// Exact-path and dynamic-tail bindings, and otherwise identical profile variants,
// must remain separate even when their short path and types match.
const variants=buildEntries(content,{catalogue:{sources:[{id:'bitcoin.reveal',fields:[{path:['traits'],type:{types:['object']}},{path:['traits'],dynamic_tail:true,type:{types:['text']}}],state_sources:['a','b'].map(p=>({history:'ordered',storage:'tables.cow.v1',profile:p.repeat(64),fields:[{path:['content_type'],type:{types:['bytes']}}]}))}]}});
const variantNav=buildNavigation(content,variants);auditGraph(variantNav,variants);
const fields=variants.filter(e=>e.kind==='field');assert.equal(fields.length,4);assert.equal(new Set(fields.map(e=>e.id)).size,4);
assert.equal(new Set(fields.map(e=>Array.from(variantNav.breadcrumbs.get(e.id),n=>n.id).join('/'))).size,4);
for(const field of fields.filter(e=>e.scope.includes('source profile')))assert(variantNav.breadcrumbs.get(field.id).some(n=>n.title.includes(field.scope)));
const future=clone(reference);future.catalogue.functions.push({name:'future_function',arguments:[{name:'input',types:['text']}],result:{types:['text']}});future.syntax.future_structure=[{name:'future_member',type:'string'}];
const futureEntries=buildEntries(content,future),futureNav=buildNavigation(content,futureEntries);assert.deepEqual(Array.from(futureNav.errors),[]);auditGraph(futureNav,futureEntries);
const futureFn=futureEntries.find(e=>e.kind==='function'&&e.title==='future_function');
assert(futureNav.breadcrumbs.get(futureFn.id).some(n=>n.id==='nav:new-functions'));
assert(futureNav.breadcrumbs.get('syntax:future_structure').some(n=>n.id==='nav:new-structures'));
assert(futureFn.summary.includes('not documented'),'Future behavior is not guessed.');
const duplicate=clone(content);duplicate.navigation.roots[0].children.push({entry:'start-here'});assert(buildNavigation(duplicate,entries).errors.some(e=>e.includes('Duplicate entry placement')));
const missing=clone(content);missing.navigation.roots[0].children.push({entry:'nonexistent-article'});assert(buildNavigation(missing,entries).errors.some(e=>e.includes('Unknown navigation entry')));
const orphanEntries=[...entries,{id:'future-article',kind:'article',title:'New guidance',summary:'Awaiting an intentional home.'}];assert(buildNavigation(content,orphanEntries).errors.some(e=>e.includes('Unplaced entry: future-article')),'Missing editorial placement is reported rather than silently hidden.');
console.log(JSON.stringify({passed:true,entries:entries.length,navigation_nodes:navigation.nodeMap.size,articles:content.articles.length,contextual_links:links,function_purposes:slots.get('functions').functionGroups.length,syntax_groups:slots.get('syntax').groups.length,scope:'Canonical placement, complete ancestry, exact crosslinks, producer ownership, scope/type variants and future drift.'}));
