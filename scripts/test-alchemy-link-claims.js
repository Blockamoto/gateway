'use strict';
const assert=require('node:assert/strict');
const {retired,inspectOnly}=require('./test-alchemy-catalogue');
const claims=inspectOnly(retired['Bitmap parcel claims']);
assert.deepEqual(claims.map(c=>c.name),['parcel_checks','parcels']);
for(const {fields,path} of claims){
  assert(path.some(line=>line.startsWith('link_claims ')));
  for(const key of ['registered_id','parent_matches','claim_status','claim_valid','district','parcel','target_count'])
    assert(Object.hasOwn(fields,key),key);
}
assert.equal(claims[1].path.at(-1),'filter claim_valid eq true');
assert.throws(()=>GatewayAlchemy.parse('blocks\ningredient height\nlink_claims AA\ncollect copy'),/retired link[ _]claims/i);
console.log('PASS original checked and accepted claim projections remain read-only');
