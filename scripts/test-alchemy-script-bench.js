'use strict';
// Exercise the embedded editor through its visible controls. The harness captures
// the recipe sent to Run Test without reading blocks or modifying a profile.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

const routes=[
  ['output','Output script',['Output']],
  ['input','Input script',['Input']],
  ['witness','Witness script candidate',['Input','Witness']]
];

async function verify({page,stage,act,click,review,open,code,item},[source,title,parents]){
  const script='browse:'+title,base='decoded_'+source+'_script';
  const picker=page.locator('.al-controls.ab-script-panel');
  const search=picker.locator('#al-op-search');
  const processNodes=()=>review.locator('button.al-review-item');
  const role=async(locator,name)=>assert(await locator.evaluate((e,role)=>e.closest('.ab-item').classList.contains(role),'ab-'+name),source+' expected '+name);
  const checkWhole=async()=>{
    await role(act(script),'terminal');
    assert.equal(await review.getByRole('checkbox').count(),1);
    assert.equal(await page.locator('.ab-item[data-opcode]').count(),0);
  };
  await click('new');await stage(0);
  for(const group of ['Transaction',...parents])await click('browse:'+group,'browse:'+group);
  await click(script);await checkWhole();
  assert(!await picker.isVisible());
  await click(script);
  assert(!await picker.isVisible(),'Extract must remain on the vertical bench');
  assert(await page.locator('.ab-bench').isVisible());await checkWhole();
  await stage(1);await processNodes().first().click();await click('filter');
  assert(await search.isVisible(),source+' Process filter should show the picker');
  assert(await act('add-picks').isDisabled());
  await search.fill('checksig');
  assert(!await act('pick-opcode:76').isVisible());
  await click('pick-opcode:172');
  assert.equal(await processNodes().count(),1); // The picker hasn't committed anything.
  await click('back-opcodes','filter');
  assert.equal(await act('pick-opcode:172').getAttribute('aria-pressed'),'false');
  await search.fill('pushdata1');await click('pick-opcode:76');
  await search.fill('0xac');await click('pick-opcode:172');
  assert.equal(await processNodes().count(),1);await click('add-picks');
  assert(!await picker.isVisible());
  assert.equal(await processNodes().count(),3);
  await item(/OP_CHECKSIG/).click();await click('instruction-fields');
  assert.equal(await act('part:push').count(),0,'Non-pushing opcode should not offer data');
  await click('back-opcodes');
  await item(/OP_PUSHDATA1/).click();await click('instruction-fields');
  await picker.locator('summary').click();assert(await act('part:push_prefix').isVisible());
  await click('part:push');
  await stage(0);await checkWhole();
  await stage(1);
  assert.equal(await processNodes().count(),4,'Only one script input, two filters and one field operation');
  await page.locator('#al-from').fill('0');await page.locator('#al-to').fill('0');
  await click('test');
  await page.waitForFunction(()=>window.calls.some(c=>c.kind==='test'));
  const recipe=await page.evaluate(()=>window.calls.filter(c=>c.kind==='test').at(-1).recipe);
  assert(recipe.includes('ingredient '+base+'\n'));
  assert.match(recipe,/opcodes 76\ninstruction push\ncollect /);
  assert.match(recipe,/opcodes 172\ncollect /);
  assert.doesNotMatch(recipe,/opcodes all|opcodes [0-9]+,|_script\ncollect /);
  await stage(-1);
  assert.equal(await page.locator('.ab-item[data-opcode][data-axis=across]').count(),2);
  await stage(1);
  for(const label of ['OP_CHECKSIG','OP_PUSHDATA1']){
    const glass=page.locator('.al-vessel').filter({hasText:label}).first();
    await glass.hover();await glass.locator('..').locator('button[data-al-action^="discard:"]').click();
  }
  assert.equal(await processNodes().count(),1);await stage(0);await checkWhole();
  // Previously saved multi-select branches must round-trip without a rewrite.
  const legacy='blocks\ningredient '+base+'\nopcodes 76,172\ncollect original';
  await open(legacy);await stage(0);await stage(1);
  assert.equal(await code(),legacy);
  await page.evaluate(()=>{window.calls.length=0});
  console.log('PASS '+title+' at '+page.viewportSize().width+'px');
}
(async()=>{
  await withEditor(async ui=>{for(const route of routes)await verify(ui,route)});
  await withEditor(ui=>verify(ui,routes[2]),{width:390,height:844});
})().catch(error=>{console.error(error);process.exitCode=1});
