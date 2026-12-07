'use strict';
const assert=require('node:assert/strict');
const {retired,inspectOnly}=require('./test-alchemy-catalogue');
for(const [title,mode,kind] of [
  ['Sat ranges','sat_ranges','state'],
  ['Satline','satline','records'],
  ['Historical sat ranges','historical_sat_ranges','records']
]){
  const [newer]=inspectOnly(retired[title]);
  const [prior]=inspectOnly('blocks\nstate from 0\ningredient decoded_tx\nledger '+mode+'\ncollect result');
  assert.equal(newer.kind,kind);assert.equal(prior.kind,kind);
  assert.equal(newer.level,prior.level);
  assert(Object.hasOwn(newer.fields,mode==='satline'?'source_offset':'ranges'));
}
console.log('PASS saved tracker vial types remain readable for both legacy syntaxes');
