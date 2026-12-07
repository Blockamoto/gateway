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
for(const {recipe} of GatewayAlchemyProtocols.messages()){
  const [record]=describe({recipe});
  if(record.id==='parcel_checks'){
    const [checks,winners]=describe({recipe});
    assert.equal(winners.id,'parcels');
    for(const vial of [checks,winners]){
      const keys=childrenOf(vial).map(f=>f.source);
      for(const key of ['claim_valid','district','parcel','parent_verified','claim_winner_id'])assert.ok(keys.includes(key),key);
    }
    continue;
  }
  const json=recipe.includes('parse json ');
  const fields=childrenOf(record);
  const token=recipe.match(/parse (?:json|cbor) (\S+)/)[1];
  const keys=JSON.parse(Buffer.from(token,'base64url')).map(f=>f.name);
  assert.deepEqual(fields.map(f=>f.source),keys);
  if(recipe.endsWith('collect brc20_messages'))assert.deepEqual(keys,['protocol','operation','ticker','amount','maximum','limit','decimals']);
  if(!json)assert.deepEqual(keys,['name','description','edition','first_trait','first_value']);
  assert.deepEqual(fields[0].path,[json?'protocol':'name']);
  const projected=recipe.replace('\ncollect ','\nfield '+fields[0].source+'\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:projected})[0]),[]);
}
for(const [name,op] of Object.entries(GatewayAlchemyPresets.operations)){
  const draft=GatewayAlchemy.templates().find(p=>p.title===op.title).recipe;
  if(name==='references'){
    assert.ok(draft.includes('structure '));
    assert.deepEqual(childrenOf(describe({recipe:draft})[0]).map(f=>f.source),
      ['content_type','source_id','body','body_length','match_index','script_offset','txid']);
  }
  if(name==='inscriptions')assert.ok(draft.includes('number_positions '));
  const recipe=name==='references'?'blocks\ningredient decoded_tx\nresolve references\ncollect legacy':draft;
  const [record]=describe({recipe});
  assert.deepEqual(childrenOf(record).map(f=>f.source),Object.keys(op.kinds),name);
  const filtered=recipe.replace('\ncollect ','\nfilter event eq send\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:filtered})[0]).map(f=>f.source),Object.keys(op.kinds),name);
}
for(const name of ['Coloured coins','Mark an output']){
  const {recipe}=GatewayAlchemy.templates().find(p=>p.title===name);
  const [record]=describe({recipe});
  assert.deepEqual(childrenOf(record).map(f=>f.source),Object.keys(GatewayAlchemyPresets.colourKinds));
  const projected=recipe.replace('\ncollect ','\nfield length\ncollect ');
  assert.deepEqual(childrenOf(describe({recipe:projected})[0]),[]);
}
for(const [title,kinds] of [['Distribute a count',GatewayAlchemyPresets.allocationKinds],['Custom coloured coins',GatewayAlchemyPresets.orderedColourKinds]]){
  const {recipe}=GatewayAlchemy.templates().find(p=>p.title===title);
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
