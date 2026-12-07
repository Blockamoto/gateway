'use strict';
const assert=require('node:assert/strict');
const {retired,inspectOnly}=require('./test-alchemy-catalogue');
for(const name of ['Mark an output','Coloured coins','Custom coloured coins']){
  const [row]=inspectOnly(retired[name]);
  assert.equal(row.level,'tx');
  for(const key of ['outpoint','offset','length','origin_outpoint','origin_offset','source_outpoint','source_offset'])
    assert(Object.hasOwn(row.fields,key),key);
  assert.equal(row.path.some(p=>p.startsWith('propagate')),name!=='Mark an output');
  for(const key of ['source_step','origin_step'])assert.equal(Object.hasOwn(row.fields,key),name==='Custom coloured coins');
}
assert.throws(()=>GatewayAlchemy.parse('blocks\ningredient value_sats\npropagate\ncollect custom'),/retired propagate/);
console.log('PASS historical marked outputs, propagation and custom order remain inspectable only');
