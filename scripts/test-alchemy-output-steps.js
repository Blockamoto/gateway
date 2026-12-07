'use strict';
// Real staged editor. No live profile, network or saved recipe required.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
const assign='assign_ranges first first last';
const paths=[
  ['utxo','UTXO set',['outputs','remove_spent'],'State'],
  ['outputs','Historical outputs',['outputs'],'Records'],
  ['spends','Spends',['inputs'],'Records'],
  ['addresses','Address UTXOs',['outputs','derive_address','remove_spent'],'State'],
  ['address_history','Address history',['outputs','derive_address'],'Records'],
  ['sat_ranges','Sat ranges',['outputs',assign,'remove_spent'],'State'],
  ['historical_sat_ranges','Historical sat ranges',['outputs',assign],'Records'],
  ['satline','Satline',['outputs',assign,'movements'],'Records']
];
const text=(steps,name)=>['blocks','state from 0','ingredient decoded_tx',...steps,'collect '+name].join('\n');
async function verify({page,act,click,stage,item,collect,open,code,review}){
  const presets=await page.evaluate(()=>GatewayAlchemy.templates());
  const narrow=page.viewportSize().width<500;
  for(const [mode,title,steps,kind] of paths){
    // Build each result without a preset. Alternate the starting point so
    // the same path is also checked from an individual input or output.
    const source=narrow?(steps[0]==='inputs'?'Input':'Output'):'Transaction';
    await click('new');
    await stage(0);await click('browse:Transaction');
    if(source!=='Transaction')await click('browse:Transaction','browse:'+source);
    assert(await review.getByRole('checkbox',{name:'Use '+source+'s',exact:true}).isChecked());
    await stage(1);await item(source+'s').click();
    for(const step of steps){
      await click('track');
      assert.equal(await act('op:ledger').count(),0,'The old tracker picker must not appear');
      assert.equal(await page.locator('[data-al-action^="ledger:"]').count(),0);
      const op=step.split(' ')[0];
      assert(await act('op:'+op).isVisible(),title+' needs '+op+' on '+source);
      await click('op:'+op);
    }
    await stage(2);await item('Temporary branch').click();await collect('result');
    assert.equal(await code(),text(steps,'result'),title);
    assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title);
    assert.equal(presets.find(t=>t.title===title)?.recipe,text(steps,mode),title+' preset must use the same steps');
    await open(text(steps,'result'));await stage(1);await stage(2);
    assert.equal(await code(),text(steps,'result'),title+' on reopen');
    assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title+' on reopen');
    // Prior saved recipes must retain the exact text used by their revisions.
    const previous=text(['ledger '+mode],'result');
    await open(previous);await stage(1);await stage(2);
    assert.equal(await code(),previous,title+' legacy text');
    assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title+' legacy vial');
  }
  console.log('PASS all eight tracking recipes built from scratch, preset equivalence and legacy reopen at',page.viewportSize().width);
}
(async()=>{
  for(const width of [1280,390])await withEditor(verify,{width,height:850});
})().catch(e=>{console.error(e);process.exitCode=1});
