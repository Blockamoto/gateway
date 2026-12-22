'use strict';
// Every selection is compiled from plain source in the same worker as New Function.
const assert = require('node:assert/strict');
const { prepare, request, columns } = require('./table-test-workbook.js');
require('../ui/shell/table-field-library.js');
const { files, join, library } = GatewayTableFieldLibrary;
const templates = files.map(key => require('../examples/table-index-' + key + '.json'));
const fresh = (formulas=[],functions=[]) => prepare({name:'My workbook',formulas,functions});
async function checkImport(book){
  // These fixtures were exported by the last release with per-recipe functions.
  const {simple,edited}=require('../testdata/table-previous-functions.json');
  const migrate=data=>request('unbundle',{book:data.recipe,fingerprint:data.fingerprint,columns});
  const normal=await migrate(simple);
  assert.deepEqual(normal.book.functions,[]);
  assert.equal(normal.reused,2);
  assert.deepEqual(normal.renamed,[]);
  assert.deepEqual(normal.book.formulas,simple.recipe.formulas);
  const special=await migrate(edited);
  assert.deepEqual(special.renamed,['MY_PAYMENT_HEX_2','MY_PAYMENT_SCRIPT_TYPE']);
  assert.equal(special.book.functions.length,4);
  assert.deepEqual(special.book.descriptions,edited.recipe.descriptions);
  assert.match(special.book.functions[3],/\/\* PAYMENT_HEX\(\) \*\/ return MY_PAYMENT_HEX_2\(x\)/);
  const previous=await prepare(normal.book),custom=await prepare(special.book);
  const rows=[{data:{script_pubkey:'00'}}];
  assert.deepEqual(await previous.evaluate('outputs',rows),[{'Script type':'nonstandard'}]);
  assert.deepEqual(await custom.evaluate('outputs',rows),[{'Script type':'op_return','Own test':'PAYMENT_HEX(6a)'}]);
  const expression={name:'Custom expression',
    functions:['=payment_hex(x) = CONCAT(x, "ff")','callit(x) = payment_hex(x)'],
    formulas:[{scope:'outputs',source:'= Result = CONCAT("PAYMENT_HEX(", callit(script_pubkey), ")", PAYMENT_HEX("a"))'}]};
  for(const [identify,earlier] of [[GatewayExpressions.legacyIdentity,true],[GatewayExpressions.bundledIdentity,false]]){
    const {fingerprint}=identify({...expression,columns});
    const up=await migrate({recipe:expression,fingerprint});
    assert.equal(up.earlier,earlier);
    assert.deepEqual(up.renamed,['MY_PAYMENT_HEX']);
    const run=GatewayExpressions.compile({...up.book,columns});
    assert.equal(run.evaluate('outputs',rows[0].data).Result,'PAYMENT_HEX(00ff)aff');
  }
  const corrupt=structuredClone(simple);
  corrupt.recipe.functions[0]+=' // edited outside Gateway';
  await assert.rejects(migrate(corrupt),/fingerprint has changed/);
  // Reconstruct the last complete 65-field library and compare with the
  // fingerprint from its original export before moving the functions.
  const undo=GatewayExpressions.builtins.filter(GatewayExpressions.formerlyBundled).map(GatewayExpressions.inspectBuiltin);
  assert.equal(undo.length,18);
  const old={...book,functions:undo.map(f=>f.source),descriptions:undo.map(f=>f.description)};
  const restored=await migrate({recipe:old,fingerprint:'9628bb0e96071de196668bc013fa17611c11759e047f674ff8da33c8ee5563db'});
  assert.equal(restored.reused,18);
  assert.deepEqual(restored.book,book);
  assert.equal((await prepare(restored.book)).engine.fingerprint,(await prepare(book)).engine.fingerprint);
}
async function main() {
  const {book,rows}=join(templates);
  const oldFormulas=join(files.map(require('./table-history-examples').template)).book.formulas.filter(f=>!/^((Block|Cumulative) output sats) =/.test(f.source));
  assert.equal(oldFormulas.length,65);
  await checkImport({...book,formulas:oldFormulas});
  const data=await prepare(book),lib=library(data,rows);
  const blank=await fresh();
  assert.equal(lib.entries.length,65);
  assert(!book.formulas.some(f=>/^(Cumulative output sats|Output sats so far) =/.test(f.source)));
  assert.equal(GatewayExpressions.builtins.length,48);
  assert.equal(blank.engine.functions.length,0);
  assert.equal(data.engine.functions.length,0);
  const direct=await fresh([{scope:'outputs',source:'Direct = PAYMENT_HEX(script_pubkey)'},
    {scope:'outputs',source:'Nested = LOCAL_SCRIPT(script_pubkey)'}],
    ['function LOCAL_SCRIPT(script) { return PAYMENT_SCRIPT_TYPE(script); }']);
  const row={data:{script_pubkey:'6A'}};
  assert.deepEqual(await direct.evaluate('outputs',[row]),[{Direct:'6a',Nested:'op_return'}]);
  const keys=lib.entries.map(r=>r.id);
  assert.equal(new Set(keys).size,keys.length);
  for(const {id,field} of lib.entries){
    const plan=lib.select(blank,[id]),ready=await prepare(plan.book);
    plan.verify(ready.engine);
    assert.equal(ready.engine.fields.find(f=>lib.fieldID(f)===id).fingerprint,field.fingerprint);
    assert.equal(plan.book.name,'My workbook');
    assert.deepEqual(plan.book.functions,[]);
    assert.equal(plan.book.descriptions,undefined);
    assert.equal(lib.select(ready,[id]).fields.length,0,'Duplicate '+id);
  }
  const original=await fresh(GatewayBitcoinFormulas.definitions);
  const all=lib.select(original,keys);
  assert.equal(original.book.formulas.length,44);
  assert.equal(all.book.formulas.length,109);
  assert.deepEqual(all.book.functions,[]);
  const restored=await prepare(JSON.parse(JSON.stringify(all.book)));
  all.verify(restored.engine);
  const free=128-all.book.formulas.length;
  const own=Array.from({length:free+1},(_,i)=>({scope:'blocks',source:'Personal '+i+' = height + 1'}));
  const exact=await fresh(original.book.formulas.concat(own.slice(1)));
  assert.equal(lib.select(exact,keys).book.formulas.length,128);
  const full=await fresh(original.book.formulas.concat(own));
  assert.throws(()=>lib.select(full,keys),/slots/);
  const personal=await fresh([{scope:'blocks',source:'Destination = height'}],['function LABEL(x) { return x; }']);
  personal.book.descriptions=['Local notes'];
  const dest=lib.select(personal,['outputs/destination']);
  assert.deepEqual(dest.fields.map(f=>f.name),['Script type','Payment address','Bare public key','Destination']);
  assert.deepEqual(dest.book.functions,personal.book.functions);
  const opened=await prepare(dest.book);
  dest.verify(opened.engine);
  const later=lib.select(opened,['outputs/payment position key']);
  assert.deepEqual(later.fields.map(f=>f.name),['Payment position key']);
  assert.deepEqual(later.book.functions,personal.book.functions);
  assert.deepEqual(later.book.descriptions,['Local notes']);
  const overwrite=await fresh([{scope:'outputs',source:'sCrIpT tYpE = 7'}]);
  await assert.rejects(fresh([],['function PAYMENT_HEX(bytes) { return false; }']),/Duplicate function/);
  assert.throws(()=>lib.select(overwrite,['outputs/destination']),/different definition/);
  assert.throws(()=>lib.select(blank,['inputs/destination']),/Choose a field/);
  assert.throws(()=>dest.verify(blank.engine),/dependency changed/);
  assert.equal(blank.book.functions.length+blank.book.formulas.length,0);
  console.log('PASS 65 individual library selections, dependency closure, replay, combined Bitcoin workbook, name conflicts and limit checks');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
