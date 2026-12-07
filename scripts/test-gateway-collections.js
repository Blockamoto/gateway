'use strict';
const assert=require('node:assert/strict');
global.window=global;
require('../ui/shell/alchemy-fields.js');
require('../ui/shell/alchemy-protocols.js');
require('../ui/shell/alchemy-presets.js');
require('../ui/shell/alchemy.js');
require('../ui/shell/index-timeline.js');
require('../ui/shell/collections.js');
const {describe,childrenOf}=GatewayCollections;
const recipe='blocks\nstate from 0\ningredient value_sats\nsum by tx\ncollect per_tx\nsum by block\ncollect by_period every 2016\nbranch per_tx\ncollect total running\ningredient nonce\ncollect nonce';
const items=describe({recipe});
assert.deepEqual(items.map(i=>i.id),['per_tx','by_period','total','nonce']);
assert.deepEqual(items.map(i=>i.level),['tx','interval','running','block']);
assert.deepEqual(items[2].steps,['sum by tx','running']);
assert.equal(items[3].label,'Nonce');
assert.deepEqual(describe({recipe:'blocks\ntransactions\noutputs',kind:'outputs',schema:{tx_index:'uint',value_sats:'uint'}}).map(i=>i.id),['tx_index','value_sats']);
const [whole]=describe({recipe:'blocks\ningredient stored_block\ncollect decoded'});
const [header,count,transactions]=childrenOf(whole);
assert.deepEqual(childrenOf(whole).map(f=>f.label),['Header','Transaction count','Transactions']);
assert.equal(childrenOf(header).length,6);
assert.deepEqual(childrenOf(header).at(-1).path,['header','nonce']);
assert.deepEqual(childrenOf(count),[]);
const outputs=childrenOf(transactions).find(f=>f.source==='decoded_output');
assert.deepEqual(childrenOf(outputs)[0].path,['transactions','outputs','value_sats']);
assert.equal(childrenOf(outputs)[0].id,'decoded');
const inputs=childrenOf(transactions).find(f=>f.source==='decoded_input');
const witness=childrenOf(inputs).find(f=>f.source==='decoded_witness');
assert.deepEqual(childrenOf(witness)[1].path,['transactions','inputs','witness','data']);
assert.deepEqual(childrenOf({...whole,steps:['count by block']}),[]);
assert.deepEqual(childrenOf(items[0]),[]);
const {active,retired}=require('./test-alchemy-catalogue');
const templates=GatewayAlchemy.templates();
assert.deepEqual(templates.map(d=>d.title).sort(),[...active].sort());
const template=title=>templates.find(d=>d.title===title);
let separated=0;
for(const draft of templates){
  const {bottles,origin}=GatewayAlchemy.parse(draft.recipe);
  assert.equal(GatewayAlchemy.compile(bottles,origin),draft.recipe,draft.title);
  assert.equal(new Set(bottles.map(b=>b.name)).size,bottles.length,draft.title);
  const vials=describe(draft);
  assert.equal(vials.length,bottles.length,draft.title);
  if(bottles.some(b=>b.suffix.startsWith('field ')))separated++;
  for(const v of vials)assert.deepEqual(childrenOf(v),[],draft.title+' / '+v.id);
}
assert.equal(separated,14);
const headers=describe(template('Block headers'));
assert.deepEqual(headers.map(v=>v.id),['header_version','previous_hash','merkle_root','timestamp','bits','nonce']);
assert(headers.every(v=>v.level==='block'));
const wire=describe(template('Fields'));
assert.equal(wire.length,24);
for(const v of wire)assert.equal(v.level,GatewayAlchemyFields.find(f=>f.id===v.id).level,v.id);
assert.deepEqual(describe(template('Inscriptions')).map(v=>v.id),[
  'inscriptions_content_type','inscriptions_body','inscriptions_body_length','inscriptions_match_index',
  'inscriptions_script_offset','inscriptions_txid','inscriptions_has_body','inscriptions_pair_tag','inscriptions_pair_value'
]);
assert.deepEqual(describe(template('Distribute a count')).map(v=>v.id),
  Object.keys(GatewayAlchemyPresets.allocationKinds).map(k=>'distribution_'+k));
const {collectFields,collectLines}=GatewayAlchemyPresets;
assert.deepEqual(collectFields('value_sats'),{});
assert.deepEqual(collectFields('decoded_output'),{value_sats:'sats',output_script_length:'number',script_pubkey:'hex'});
assert(!Object.hasOwn(collectFields(null,{},true),'trace_role'));
assert.equal(collectFields(null,{},true,true).trace_role,'text');
assert.equal(collectFields(null,{trace_role:'bool'},true,true).trace_role,'bool');
const names=collectLines('z'.repeat(48),{protocol:'text',ticker:'text'},['z'.repeat(39)+'_protocol']).map(s=>s.split(' ')[1]);
assert.equal(new Set(names).size,2);
assert(names.every(name=>name.length<=48));
assert(!names.includes('z'.repeat(39)+'_protocol'));
for(const {recipe,title} of GatewayAlchemyProtocols.messages()){
  const token=recipe.match(/parse (?:json|cbor) (\S+)/)[1];
  const keys=JSON.parse(Buffer.from(token,'base64url')).map(f=>f.name);
  assert.deepEqual(GatewayAlchemy.parse(recipe).bottles.map(b=>b.suffix),keys.map(k=>'field '+k));
  if(title==='BRC-20 messages')assert.deepEqual(keys,['protocol','operation','ticker','amount','maximum','limit','decimals']);
  if(recipe.includes('parse cbor '))assert.deepEqual(keys,['name','description','edition','first_trait','first_value']);
  // A saved whole record must still describe its original children.
  const old=recipe.split('\ncollect ')[0]+'\ncollect legacy';
  const fields=childrenOf(describe({recipe:old})[0]);
  assert.deepEqual(fields.map(f=>f.source),keys);
  assert.deepEqual(fields[0].path,[keys[0]]);
  const projected=old.replace('\ncollect ','\nfield '+keys[0]+'\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:projected})[0]),[]);
}
const [checks,winners]=describe({recipe:retired['Bitmap parcel claims']});
assert.equal(winners.id,'parcels');
for(const vial of [checks,winners]){
  const keys=childrenOf(vial).map(f=>f.source);
  for(const key of ['claim_valid','district','parcel','parent_verified','claim_winner_id'])assert.ok(keys.includes(key),key);
}
for(const [name,op] of Object.entries(GatewayAlchemyLegacy.operations)){
  const recipe=name==='references'?'blocks\ningredient decoded_tx\nresolve references\ncollect legacy':retired[op.title];
  if(name==='inscriptions')assert.ok(recipe.includes('number_positions '));
  const [record]=describe({recipe});
  assert.deepEqual(childrenOf(record).map(f=>f.source),Object.keys(op.kinds),name);
  const filtered=recipe.replace('\ncollect ','\nfilter event eq send\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:filtered})[0]).map(f=>f.source),Object.keys(op.kinds),name);
}
for(const [recipe,kinds] of [
  [retired['Coloured coins'],GatewayAlchemyLegacy.colourKinds],
  [retired['Mark an output'],GatewayAlchemyLegacy.colourKinds],
  [retired['Custom coloured coins'],GatewayAlchemyLegacy.orderedColourKinds],
  ['blocks\ningredient height\nallocate 2,3 first first last\ncollect distribution',GatewayAlchemyPresets.allocationKinds]
]){
  assert.deepEqual(childrenOf(describe({recipe})[0]).map(f=>f.source),Object.keys(kinds));
  const scalar=recipe.replace('\ncollect ','\nfield length\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:scalar})[0]),[]);
}
const ordered='blocks\nstate from 0\ningredient decoded_tx\nledger satline last first first\ncollect custom';
assert.ok(describe({recipe:ordered})[0].recordKeys.includes('source_stride'));
assert.ok(!describe({recipe:ordered.replace(' last first first','')})[0].recordKeys.includes('source_stride'));
const memory='blocks\nstate from 0\ningredient decoded_tx\nledger outputs\nmemory totals add vout value_sats\nfilter memory_applied eq true\ncollect updates\nfield memory_after\ncollect total';
const [updates,total]=describe({recipe:memory});
const columns=childrenOf(updates).map(f=>f.source);
for(const key of ['vout','value_sats','memory_found','memory_before','memory_after','memory_applied','memory_status'])assert(columns.includes(key),key);
assert.deepEqual(childrenOf(total),[]);
console.log('PASS collection identities, levels and nested stored field paths.');
