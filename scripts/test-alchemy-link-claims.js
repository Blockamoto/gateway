'use strict';
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
async function check({page,click,code,open,stage,item,act}){
  const baseline=await page.evaluate(()=>GatewayAlchemy.templates().find(t=>t.title==='Bitmap parcel claims').recipe);
  await open(baseline);
  assert.equal(await code(),baseline);
  await stage(1);await item('Link claims').click();await click('edit-claims');
  const input=k=>page.locator('#al-claim-'+k);
  assert.equal(await input('start').inputValue(),'792435');
  await input('start').fill('1');await click('apply-claims');
  assert.match(await page.locator('#al-alert').innerText(),/numbering begins/);
  await input('start').fill('800000');await click('apply-claims');
  const edited=await code();assert.notEqual(edited,baseline);
  await open(edited);assert.equal(await code(),edited);
  await stage(1);await item('Number marked positions').click();
  await click('edit-positions');await page.locator('#al-position-parent_tag').fill('');await click('apply-positions');
  assert.match(await page.locator('#al-alert').innerText(),/parent tag/);
  await open(baseline.split('\nlink_claims')[0]+'\ncollect positions');
  await stage(1);await item('Number marked positions').click();await click('check','op:link_claims','apply-claims');
  await click('op:field');
  for(const k of ['registered_id','parent_matches','claim_status','claim_valid','district','parcel','target_count'])
    assert(await act('project:'+k).isVisible(),k);
}
(async()=>{
  for(const width of [1230,390])await withEditor(check,{width,height:850});
  console.log('Linked claim rules, projections, dependency checks and editable defaults passed.');
})().catch(e=>{console.error(e);process.exitCode=1});
