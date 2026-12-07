'use strict';
const assert=require('node:assert/strict');
const {retired,inspectOnly}=require('./test-alchemy-catalogue');
const source=retired['Bitmap parcel claims'].split('\nlink_claims')[0];
const [verified]=inspectOnly(source+'\ncollect positions');
const [unverified]=inspectOnly(retired['Inscription numbers']);
for(const key of ['claimed_parents','verified_parents','parent_verified','parent_id','invalid_parent_count']){
  assert(Object.hasOwn(verified.fields,key),key);
  assert(!Object.hasOwn(unverified.fields,key),key);
}
const registration=source+'\nmemory registry first parent_id height if parent_verified eq true\ncollect registrations';
const [row]=inspectOnly(registration);
assert(Object.hasOwn(row.fields,'memory_status'));
assert(Object.hasOwn(row.fields,'parent_verified'));
console.log('PASS legacy parent evidence and registration visible without enabling the retired tracker');
