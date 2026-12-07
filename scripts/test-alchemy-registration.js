'use strict';
// Registration and lookup tested against an ordinary user-defined record.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
async function check({page,stage,item,review,click,collect,open,code,act}){
  const input=name=>page.locator('#al-memory-'+name);
  const choose=(name,value)=>input(name).selectOption(value);
  // A generic external record, with no built-in concept of provenance.
  const config=Object.entries({position_id:'text',height:'uint',flagged:'bool',parent_id:'text',
    claimed_parent_id:'text',parent_verified:'bool',location:'text',outpoint:'text',body:'hex',
    number:'text'}).map(([name,type])=>({name,type,path:[name]}));
  const source='blocks\nstate from 0\ningredient raw_block\nparse json '+Buffer.from(JSON.stringify(config)).toString('base64url');
  await open(source+'\ncollect positions');await stage(1);
  await review.locator('button.al-review-item').last().click();await click('op:memory');
  await input('store').fill('registry');await choose('action','first');
  await choose('key','position_id');await choose('value','height');
  await choose('if','flagged');await choose('literal','false');
  await click('apply-memory','op:memory');
  await input('store').fill('registry');
  await choose('key','height');
  assert.match(await input('map').innerText(),/must match.*text/);
  await click('apply-memory');
  assert.match(await page.locator('#al-alert').innerText(),/must match/);
  await choose('key','claimed_parent_id');await choose('action','put');
  assert.match(await input('map').innerText(),/Writes.*position_id/);
  await choose('action','lookup');
  const mapping='claimed_parent_id → position_id';
  assert.equal(await input('map').innerText(),mapping);
  assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
  await click('apply-memory');await stage(2);await item('Temporary branch').click();await collect('checks');
  const linked=await code();
  assert.equal(linked,source+'\ncollect positions\nmemory registry first position_id height if flagged eq false\nmemory registry lookup claimed_parent_id -\ncollect checks');
  await open(linked);assert.equal(await code(),linked);await stage(1);
  assert(await review.evaluate(e=>e.scrollWidth<=e.clientWidth+2));
  await item(mapping).click();await click('edit-memory');
  assert.equal(await input('map').innerText(),mapping);
  await choose('key','parent_id');await click('apply-memory');
  assert.equal(await code(),linked.replace('lookup claimed_parent_id','lookup parent_id'));
  await click('op:field');
  for(const name of ['parent_verified','memory_found','claimed_parent_id','memory_after'])
    assert(await act('project:'+name).isVisible(),name);
  const diagnostics=await page.evaluate(source=>{
    const check=steps=>{
      const recipe=source+'\n'+steps+'\ncollect checks';
      try{const r=GatewayAlchemy.parse(recipe);return GatewayAlchemy.compile(r.bottles,r.origin)===recipe?'OK':'changed'}
      catch(error){return error.message}
    };
    return [
      check('memory reg lookup claimed_parent_id -\nmemory reg first position_id height'),
      check('memory reg first position_id,outpoint height\nmemory reg lookup claimed_parent_id,location -'),
      check('memory reg first position_id,outpoint height\nmemory reg lookup outpoint,position_id -'),
      check('memory reg first position_id height\nmemory reg lookup body -'),
      check('memory reg first height height\nmemory reg lookup number -'),
      check('memory reg first position_id height\nfilter flagged eq false\nmemory reg lookup claimed_parent_id -'),
      check('memory reg first position_id height\nmemory reg add parent_id height'),
      check('memory reg first position_id height\nmemory reg lookup parent_id,location -'),
    ];
  },source);
  assert.deepEqual(diagnostics.slice(0,2),['OK','OK']);
  for(const [i,pattern] of [/position/,/text/,/uint/,/same source/,/Writes/,/needs 1 key field/].entries())assert.match(diagnostics[i+2],pattern);
}
(async()=>{
  for(const width of [1230,390])await withEditor(check,{width,height:850});
  console.log('PASS registration aliases, independent lookup and parsed fields, key type and order checks, desktop and narrow layouts');
})().catch(e=>{console.error(e);process.exitCode=1});
