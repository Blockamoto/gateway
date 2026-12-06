'use strict';
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function check({page,open,click,act,code,collect,stage,review}){
  const baseline=await page.evaluate(()=>GatewayAlchemy.templates().find(t=>t.title==='Inscription numbers').recipe);
  const tag=page.locator('#al-position-parent_tag');
  const select=async recipe=>{
    await open(recipe);await stage(1);
    const items=review.locator('button.al-review-item');
    await items.filter({hasText:'Number marked positions'}).click();
  };
  await select(baseline);
  await click('edit-positions');
  assert.equal(await tag.inputValue(),'');
  for(const bad of ['01','02','3','gg','03'.repeat(33)]){
    await tag.fill(bad);await click('apply-positions');
    assert.match(await page.locator('#al-alert').textContent(),/distinct parent tag/);
  }
  await tag.fill('03');await click('apply-positions');
  const edited=await code();
  assert.notEqual(edited,baseline);
  await select(edited);await click('edit-positions');
  assert.equal(await tag.inputValue(),'03');
  await tag.fill('');await click('apply-positions');
  assert.equal(await code(),baseline);
  await click('op:field');assert.equal(await act('project:parent_verified').count(),0);
  await select(edited);await click('op:field');
  for(const k of ['claimed_parents','verified_parents','parent_verified','parent_id','invalid_parent_count'])
    assert(await act('project:'+k).isVisible(),k);
  await click('project:parent_verified');await stage(2);
  await review.locator('button.al-review-item').filter({hasText:/Parent verified/i}).first().click();
  await collect('verified');
  const result=await code();assert.match(result,/field parent_verified\ncollect verified/);
  await open(result);assert.equal(await code(),result);
  await select(edited);await click('op:memory');
  const input=name=>page.locator('#al-memory-'+name);
  await input('store').fill('registry');
  for(const [key,value] of Object.entries({action:'first',key:'parent_id',value:'height',if:'parent_verified',literal:'true'}))
    await input(key).selectOption(value);
  await click('apply-memory');await stage(2);
  await review.locator('button.al-review-item').filter({hasText:'Temporary branch'}).first().click();
  await collect('registrations');
  const linked=await code();
  assert.match(linked,/memory registry first parent_id height if parent_verified eq true/);
  await select(linked);await click('edit-positions');await tag.fill('');await click('apply-positions');
  assert.match(await page.locator('#al-alert').innerText(),/connected branch/i);
}
(async()=>{
  for(const width of [1230,390])await withEditor(check,{width,height:850});
  console.log('Optional parent rules and verification fields passed at desktop and phone widths');
})().catch(e=>{console.error(e);process.exitCode=1});
