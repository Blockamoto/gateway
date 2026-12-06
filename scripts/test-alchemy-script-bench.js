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

async function verify({page,stage,act,click,review,open,code},[source,title,parents]){
  const script='browse:'+title,base='decoded_'+source+'_script';
  const picker=page.locator('.al-controls.ab-script-panel');
  const search=picker.locator('#al-op-search');
  const vessel=n=>page.locator('.ab-item[data-opcode="'+n+'"]');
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
  assert(await search.isVisible(),source+' script should open the picker directly');
  assert(await page.locator('.ab-bench').isVisible());
  assert(await act('add-picks').isDisabled());
  await search.fill('checksig');
  assert(!await act('pick-opcode:76').isVisible());
  await click('pick-opcode:172');
  await checkWhole(); // A draft selection cannot affect the active input.
  await click('back-opcodes');await checkWhole();
  await click(script);
  assert.equal(await act('pick-opcode:172').getAttribute('aria-pressed'),'false');
  await search.fill('pushdata1');await click('pick-opcode:76');
  await search.fill('0xac');await click('pick-opcode:172');
  await checkWhole();await click('add-picks');
  assert(!await picker.isVisible());
  await role(act(script),'parent');
  for(const n of [76,172])await role(vessel(n),'terminal');
  assert.equal(await review.getByRole('checkbox').count(),2);
  assert.equal(await page.locator('.ab-item[data-opcode]').count(),2);
  await vessel(76).locator('.ab-glass').click();await click('part:push');
  await role(vessel(76),'parent');await role(vessel(172),'terminal');
  assert.equal(await review.getByRole('checkbox').count(),2);
  await stage(1);
  assert.equal(await review.locator('button.al-review-item').count(),2,'Only leaf inputs should reach Process');
  await page.locator('#al-from').fill('0');await page.locator('#al-to').fill('0');
  await click('test');
  await page.waitForFunction(()=>window.calls.some(c=>c.kind==='test'));
  const recipe=await page.evaluate(()=>window.calls.filter(c=>c.kind==='test').at(-1).recipe);
  assert(recipe.includes('ingredient '+base+'\n'));
  assert.match(recipe,/opcodes 76\ninstruction push\ncollect /);
  assert.match(recipe,/opcodes 172\ncollect /);
  assert.doesNotMatch(recipe,/opcodes all|opcodes [0-9]+,|_script\ncollect /);
  await stage(0);
  await review.locator('.al-source-line').filter({hasText:/Pushed data/i}).locator('.al-drop-input').click();
  await role(vessel(76),'terminal');await role(vessel(172),'terminal');
  for(const n of [172,76]){
    await vessel(n).hover();await vessel(n).locator('.ab-drop').click();
    if(n===172)await role(vessel(76),'terminal');
  }
  await checkWhole();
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
