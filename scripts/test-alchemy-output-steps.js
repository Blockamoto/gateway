'use strict';
// Real staged editor. No live profile, network or saved recipe required.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
const assign='assign_ranges first first last';
const paths=[
  ['utxo','UTXO set',['remove_spent'],'State'],
  ['outputs','Historical outputs',['creation_status'],'Records'],
  ['spends','Spends',['inputs'],'Records'],
  ['addresses','Address UTXOs',['derive_address','remove_spent'],'State'],
  ['address_history','Address history',['derive_address'],'Records'],
  ['sat_ranges','Sat ranges',[assign,'remove_spent'],'State'],
  ['historical_sat_ranges','Historical sat ranges',[assign],'Records'],
  ['satline','Satline',[assign,'movements'],'Records']
];
const text=(steps,name,source=steps[0]==='inputs'?'decoded_input':'decoded_output')=>
  ['blocks',...(steps.length?['state from 0']:[]),'ingredient '+source,...steps,'collect '+name].join('\n');
async function verify({page,act,click,stage,item,collect,open,code,review}){
  const presets=await page.evaluate(()=>GatewayAlchemy.templates());
  // The raw output is selectable without running a process or tracking from Genesis.
  await stage(0);await click('browse:Transaction','browse:Transaction','browse:Output');
  await stage(2);await item('Temporary branch').click();await collect('raw');
  assert.equal(await code(),text([],'raw'));
  assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),'Records');
  // Reuse the collected raw data in a state branch without reading the output twice.
  await stage(1);await item('Outputs').click();await click('track','op:remove_spent');
  await stage(2);await item('Temporary branch').click();await collect('remaining');
  const both=text(['collect raw','remove_spent'],'remaining');
  assert.equal(await code(),both);
  await open(both);await stage(2);
  assert.equal(await code(),both);
  assert.deepEqual(await page.locator('.al-vial-slot.is-kept .al-vial-kind').allTextContents(),['Records','State']);
  for(const [mode,title,steps,kind] of paths){
    const source=mode==='spends'?'Input':'Output';
    await click('new');
    await stage(0);await click('browse:Transaction','browse:Transaction','browse:'+source);
    assert(await review.getByRole('checkbox',{name:'Use '+source+'s',exact:true}).isChecked());
    await stage(1);await item(source+'s').click();
    for(const step of steps){
      await click('track');
      assert.equal(await act('op:outputs').count(),0,'Extracted outputs must not need a second read');
      assert.equal(await act('op:ledger').count(),0,'The old tracker picker must not appear');
      assert.equal(await page.locator('[data-al-action^="ledger:"]').count(),0);
      const op=step.split(' ')[0];
      assert(await act('op:'+op).isVisible(),title+' needs '+op+' on '+source);
      await click('op:'+op);
    }
    assert.equal(await review.getByText('Read outputs',{exact:true}).count(),0);
    await stage(2);await item('Temporary branch').click();await collect('result');
    assert.equal(await code(),text(steps,'result'),title);
    assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title);
    assert.equal(presets.find(t=>t.title===title)?.recipe,text(steps,mode),title+' preset must use the same steps');
    await open(text(steps,'result'));await stage(1);await stage(2);
    assert.equal(await code(),text(steps,'result'),title+' on reopen');
    assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title+' on reopen');
    // Both earlier formats must preserve their exact text and vial semantics.
    const oldSteps=mode==='spends'?['inputs']:mode==='outputs'?['outputs']:['outputs',...steps];
    for(const prior of [['ledger '+mode],oldSteps]){
      const previous=text(prior,'result','decoded_tx');
      await open(previous);await stage(1);await stage(2);
      assert.equal(await code(),previous,title+' legacy text');
      assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),kind,title+' legacy vial');
    }
  }
  console.log('PASS all eight tracking recipes built from scratch, preset equivalence and legacy reopen at',page.viewportSize().width);
}
(async()=>{
  for(const width of [1280,390])await withEditor(verify,{width,height:850});
})().catch(e=>{console.error(e);process.exitCode=1});
