'use strict';
const assert=require('node:assert/strict');
global.window=global;
for(const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy','collections']){
  require('../ui/shell/'+name+'.js');
}
const candidates=GatewayAlchemy.templates().filter(t=>t.title==='BRC-420 mint candidates');
assert.equal(candidates.length,1);
const {recipe}=candidates[0];
assert.match(recipe,/^blocks\ningredient decoded_witness_script\nstructure \S+\ncollect references$/);
const reader=GatewayAlchemy.readSchema(recipe.split('\n')[2]);
assert.equal(reader.body_rule.pattern,"/content/{source_id:hex64+'i'+u32}");
assert.equal(GatewayAlchemy.readerFields(reader).source_id,'text');
assert.ok(GatewayCollections.describe({recipe})[0].recordKeys.includes('source_id'));
const legacy='blocks\ningredient decoded_tx\nresolve references\nfield source_id\ncollect source';
for(const text of [recipe,recipe.replace('collect references','field source_id\ncollect source'),legacy]){
  const {bottles,origin}=GatewayAlchemy.parse(text);
  assert.equal(GatewayAlchemy.compile(bottles,origin),text);
}
const read=(pattern,limit='')=>{
  const values={pattern,limit,charset:'bytes',media:''};
  return GatewayAlchemyProtocols.read({querySelector:s=>({value:values[s.slice('#al-body-'.length)]})},new Set());
};
assert.deepEqual(read(reader.body_rule.pattern).body_rule,reader.body_rule);
assert.deepEqual(GatewayAlchemyProtocols.fields(read("part/{key:hex4+'-'+u8}.{serial:u16}",'serial')),
  [['key','text'],['serial','number']]);
for(const pattern of ['{a:u8+u16}','{a:hex0}','{a:hex257}',"{a:u32+'1'}",'{a:hex1+.*}','{a:u32}.{a}']){
  assert.throws(()=>read(pattern));
}
assert.throws(()=>read('{a:hex2}','a'));
console.log('Editable text captures and saved reference readers passed.');
