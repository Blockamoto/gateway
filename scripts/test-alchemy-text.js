'use strict';
// Exercise the plain text buffer separately from the recipe on the bench.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
const totals='blocks\ningredient value_sats\nsum by tx\ncollect totals';
async function check({page,click,act,code}){
  page.setDefaultTimeout(60000);
  const box=page.locator('#al-recipe-text'),error=page.locator('#al-text-error');
  const calls=()=>page.evaluate(()=>window.calls);
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{value:{writeText:async text=>{window.copy=text}}}));
  await click('code');await box.fill(totals);await click('copy');
  assert.equal(await page.evaluate(()=>window.copy),totals);
  assert(await act('test').isDisabled());
  await click('apply-text');assert(!(await box.isVisible()));
  assert.equal(await code(),totals);assert.deepEqual(await calls(),[]);
  assert(await act('test').isEnabled());
  await page.evaluate(()=>editor.open({recipeId:'split'}));
  const original=await code();
  await page.locator('#al-title').fill('Renamed draft');
  await click('code');
  for(const bad of ['ingredient unknown_field','eval alert(1)','<img src=x onerror=alert(1)>','collect totals']){
    const raw='blocks\ningredient value_sats\n'+bad+'\ncollect totals';
    await box.fill(raw);await click('apply-text');
    assert(await error.isVisible(),bad);
    assert.equal(await box.inputValue(),raw);
    assert.equal(await page.locator('.al-result pre').textContent(),original);
    assert.equal(await page.locator('.al-result img').count(),0);
    assert(await act('save').isDisabled());
  }
  await click('collapse','code');assert.match(await box.inputValue(),/collect totals/);
  await click('compare-text');
  const originalBox=await box.elementHandle();
  await act('revert-text').focus();await page.keyboard.press('Enter');
  assert.equal(await box.inputValue(),original);
  assert(await box.evaluate(n=>n===document.activeElement),'Return keyboard focus to the restored text');
  assert(await originalBox.evaluate(n=>n.isConnected),'Keep the original editor and its comparison open');
  assert(await page.locator('#al-text-base').isVisible());
  assert(await error.isHidden());
  assert.equal(await box.getAttribute('aria-invalid'),null);
  assert(await act('revert-text').isDisabled());
  await page.keyboard.press('Control+End');await page.keyboard.type(' ');
  assert.equal(await box.inputValue(),original+' ');
  assert.deepEqual(await calls(),[]);
  await box.fill(totals);await click('apply-text');
  assert.equal(await code(),totals);assert.deepEqual(await calls(),[]);
  assert.equal(await page.locator('#al-title').inputValue(),'Renamed draft');
  await click('save');
  const saved=await calls();assert.equal(saved.length,1);assert.equal(saved[0].kind,'save');
  assert.equal(saved[0].id,'split');assert.equal(saved[0].revision,'original');
  assert.equal(saved[0].title,'Renamed draft');assert.equal(saved[0].recipe,totals);
  const pinned='blocks\nsource totals rev_abc total number tx\ningredient saved_tx_number\nsum by block\ncollect sums';
  await click('code');await box.fill(pinned);await click('apply-text');assert.equal(await code(),pinned);
}
(async()=>{
  for(const width of [1230,390])await withEditor(check,{width,height:820});
  console.log('PASS paste, copy, apply, validation, draft retention, revert, pinned vial, saved revision and narrow-screen editing');
})().catch(error=>{console.error(error);process.exitCode=1});
