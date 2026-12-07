'use strict';
// Real staged editor. No live profile, network or saved recipe required.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
const {retired,legacy}=require('./test-alchemy-catalogue');
async function verify({page,act,click,stage,item,collect,open,code,review}){

  // The raw output is selectable without running a process or tracking from Genesis.
  await stage(0);await click('browse:Transaction','browse:Transaction','browse:Output');
  await stage(2);await item('Temporary branch').click();await collect('raw');
  assert.equal(await code(),'blocks\ningredient decoded_output\ncollect raw');
  assert.equal(await page.locator('.al-vial-slot.is-kept .al-vial-kind').textContent(),'Records');
  for(const source of ['Transaction','Input','Output']){
    await click('new');await stage(0);await click('browse:Transaction');
    if(source!=='Transaction')await click('browse:Transaction','browse:'+source);
    assert(await review.getByRole('checkbox',{name:'Use '+source+'s',exact:true}).isChecked());
    await stage(1);await item(source+'s').click();
    assert(await act('filter').isVisible(),source);
    for(const step of ['track','op:outputs','op:ledger','op:inputs','op:creation_status','op:derive_address',
        'op:remove_spent','op:assign_ranges','op:movements','op:mark','propagate','op:number_positions']){
      assert.equal(await act(step).count(),0,step+' on '+source);
    }
    assert.equal(await page.locator('[data-al-action^="ledger:"],[data-al-action^="operation:"]').count(),0);
  }
  const original='blocks\ningredient value_sats\ncollect amounts';
  await open(original);await click('code');
  const box=page.locator('#al-recipe-text');
  for(const [title,recipe] of Object.entries({...retired,...legacy})){
    await box.fill(recipe);await click('apply-text');
    assert.match(await page.locator('#al-text-error').innerText(),/retired/i,title);
    assert.equal(await box.inputValue(),recipe,title);
    assert.equal(await page.locator('.al-result pre').textContent(),original,title);
    assert(await act('save').isDisabled(),title);
    assert(await act('test').isDisabled(),title);
  }
  await click('revert-text','collapse');
  assert.equal(await code(),original);
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);
  console.log('PASS raw output, input and transaction menus, rejected old and pasted paths at',page.viewportSize().width);
}
(async()=>{
  for(const width of [1280,390])await withEditor(verify,{width,height:850});
})().catch(e=>{console.error(e);process.exitCode=1});
