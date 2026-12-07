'use strict';
// Offline check. Load the shared classifier after mounting as well, to keep the
// isolated editor harness working without a Table module or saved profile.
const assert=require('node:assert/strict'),path=require('node:path');
const {withEditor}=require('./test-alchemy-stages');
const recipe=['blocks','state from 0','ingredient value_sats','collect amounts','sum by tx','collect totals',
  'ingredient decoded_tx','ledger addresses','collect owners'].join('\n');
async function check({page,stage,open,code}){
  await page.addScriptTag({path:path.join(__dirname,'..','ui','shell','collection-kinds.js')});
  const cases=await page.evaluate(recipe=>{
    const k=GatewayCollectionKinds;
    const choice=(...ops)=>k.kind(['blocks','state from 0','ingredient decoded_tx',...ops,'collect a'].join('\n'),'a');
    const collected=GatewayAlchemy.inspect(recipe);
    const names=collected.bottles.map(b=>k.kind(recipe,b.name));
    return {names,
      changed:choice('ledger addresses','filter value_sats ge 1'),field:choice('ledger utxo','field txid'),
      history:choice('ledger address_history'),sat:choice('ledger sat_ranges last first last'),
      previous:choice('ledger addresses','collect owners','branch owners','field txid'),
      totals:k.kind('blocks\nstate from 0\ningredient value_sats\ncollect totals every 10','totals'),
      unsafe:k.icon('"><script>')===k.icon('records'),icons:new Set(names.map(k.icon)).size,
      unknown:k.kind('not a recipe','totals')};
  },recipe);
  const expected=['records','aggregates','state'];
  assert.deepEqual(cases,{names:expected,changed:'records',field:'records',history:'records',sat:'state',
    previous:'records',totals:'aggregates',unsafe:true,icons:3,unknown:'records'});
  const editable=recipe.split('\ningredient decoded_tx')[0].replace('state from 0\n','');
  await open(editable);
  for(const [where,selector] of [[-1,'.ab-result'],[2,'.al-vial-slot.is-kept']]){
    await stage(where);
    const art=page.locator(selector+' .al-vial-glass');
    await art.first().waitFor();
    const items=await art.evaluateAll(list=>list.map(e=>({kind:e.dataset.vialKind,seal:!!e.querySelector('.al-vial-seal'),
      shape:e.querySelector('clipPath path').getAttribute('d'),width:e.getBoundingClientRect().width})));
    assert.deepEqual(items.map(v=>v.kind).sort(),expected.slice(0,2).sort());
    assert.equal(new Set(items.map(v=>v.shape)).size,2);
    assert(items.every(v=>v.seal&&v.width>0));
    if(where===2)assert.deepEqual(await page.locator(selector+' .al-vial-kind').allTextContents(),['Records','Aggregates']);
  }
  assert.equal(await code(),editable);
}
(async()=>{
  for(const width of [1290,390])await withEditor(check,{width,height:860});
  console.log('PASS classification, distinct sealed glassware in Overview and Collect, unchanged recipe, desktop and narrow screens');
})().catch(e=>{console.error(e);process.exitCode=1});
