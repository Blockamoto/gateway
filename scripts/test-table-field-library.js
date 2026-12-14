'use strict';
// Every selection is compiled from plain source in the same worker as New Function.
const assert = require('node:assert/strict');
const { prepare } = require('./table-test-workbook.js');
require('../ui/shell/table-field-library.js');
const { files, join, library } = GatewayTableFieldLibrary;
const templates = files.map(key => require('../examples/table-index-' + key + '.json'));
const fresh = (formulas=[],functions=[]) => prepare({name:'My workbook',formulas,functions});
async function main() {
  const {book,rows}=join(templates);
  const data=await prepare(book),lib=library(data,rows);
  const blank=await fresh();
  assert.equal(lib.entries.length,65);
  assert.equal(lib.functions.size,18);
  const keys=lib.entries.map(r=>r.id);
  assert.equal(new Set(keys).size,keys.length);
  for(const {id,field} of lib.entries){
    const plan=lib.select(blank,[id]),ready=await prepare(plan.book);
    plan.verify(ready.engine);
    assert.equal(ready.engine.fields.find(f=>lib.fieldID(f)===id).fingerprint,field.fingerprint);
    assert.equal(plan.book.name,'My workbook');
    assert.equal(plan.functions.length,plan.book.descriptions?.length||0);
    assert(plan.book.descriptions?.every(s=>s.length>0)??true);
    assert.equal(lib.select(ready,[id]).fields.length,0,'Duplicate '+id);
    assert.equal(lib.select(ready,[id]).functions.length,0);
  }
  const original=await fresh(GatewayBitcoinFormulas.definitions);
  const all=lib.select(original,keys);
  assert.equal(all.book.functions.length+all.book.formulas.length,128);
  const restored=await prepare(JSON.parse(JSON.stringify(all.book)));
  all.verify(restored.engine);
  const full=await fresh(original.book.formulas.concat({scope:'blocks',source:'Personal = height + 1'}));
  assert.throws(()=>lib.select(full,keys),/slots/);
  const personal=await fresh([{scope:'blocks',source:'Destination = height'}]);
  const dest=lib.select(personal,['outputs/destination']);
  assert.deepEqual(dest.fields.map(f=>f.name),['Script type','Payment address','Bare public key','Destination']);
  assert.equal(dest.functions.length,6);
  assert(!dest.functions.some(fn=>fn.name==='PAYMENT_POSITION_KEY'));
  const opened=await prepare(dest.book);
  dest.verify(opened.engine);
  opened.book.descriptions[0]='Local notes';
  const later=lib.select(opened,['outputs/payment position key']);
  assert.deepEqual(later.fields.map(f=>f.name),['Payment position key']);
  assert.equal(later.functions.length,1);
  assert.equal(later.book.descriptions[0],'Local notes');
  const overwrite=await fresh([{scope:'outputs',source:'sCrIpT tYpE = 7'}]);
  const changed=await fresh([],['function PAYMENT_HEX(bytes) { return false; }']);
  assert.throws(()=>lib.select(overwrite,['outputs/destination']),/different definition/);
  assert.throws(()=>lib.select(changed,['outputs/destination']),/different definition/);
  assert.throws(()=>lib.select(blank,['inputs/destination']),/Choose a field/);
  assert.throws(()=>dest.verify(blank.engine),/dependency changed/);
  assert.equal(blank.book.functions.length+blank.book.formulas.length,0);
  console.log('PASS 65 individual library selections, dependency closure, replay, combined Bitcoin workbook, name conflicts and limit checks');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
