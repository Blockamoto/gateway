'use strict';
const {withEditor}=require('./test-alchemy-stages');
const assert=require('node:assert/strict');
async function check({page,act,stage,review,click,open,code,collect}){
  await page.evaluate(()=>{
    window.vialFixtures=[{...window.saved,coverage:[{start_height:0,end_height:0},{start_height:2,end_height:2}]},
      {id:'ledger',title:'Ledger',revision:'abcd',recipe:GatewayAlchemy.templates().find(t=>t.title==='BRC-20 index').recipe}];
  });
  await page.locator('#al-from').fill('0');await page.locator('#al-to').fill('2');
  await page.locator('#al-from').fill('');
  await stage(1);
  await review.getByText('Use a saved vial',{exact:true}).click();
  assert.match(await review.locator('.al-vial-status').innerText(),/Choose a valid test range/);
  assert(await review.getByRole('button',{name:'Use as input'}).isDisabled());
  assert.equal(await page.locator('#al-from').inputValue(),'');
  await page.locator('#al-from').fill('0');
  await review.getByText('Use a saved vial',{exact:true}).click();
  const select=review.getByLabel('Indexed collection');
  await select.selectOption({label:'Split amounts · large by tx'});
  assert.match(await review.locator('.al-vial-status').innerText(),/missing block 1/);
  assert.match(await select.innerText(),/brc20 balances · available/);
  await review.getByText('Use as input',{exact:true}).click();
  await review.getByText('Requirements',{exact:true}).waitFor();
  assert.match(await review.innerText(),/missing block 1/);
  await click('calculate','op:sum');await page.locator('#al-level').selectOption('block');await click('connect');
  await stage(2);await click('rack:0');await collect('total');
  const recipe=await code();
  assert.match(recipe,/^blocks\nsource split original large_by_tx sats tx\ningredient saved_tx_sats\nsum by block\ncollect total$/);
  await open(recipe);await stage(1);assert.equal(await code(),recipe);
  await page.evaluate(()=>window.gap=true);
  await click('test');await page.waitForFunction(()=>window.savedRequest);
  const req=await page.evaluate(()=>window.savedRequest);
  assert.equal(req.recipe,recipe);assert.equal(req.ingredient,'saved_tx_sats');assert.equal(req.id,'split');
  assert.equal(await page.evaluate(()=>window.calls.filter(c=>c.kind==='test').length),0);
  await stage(-1);await stage(0);await stage(1);
  assert.equal(await code(),recipe);
  console.log('PASS saved transaction total to new block sum, record columns, missing history, pinned recipe round trip');
}
withEditor(check).catch(e=>{console.error(e);process.exitCode=1});
