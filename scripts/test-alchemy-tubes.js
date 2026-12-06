'use strict';
// The same straight run should follow its flask ports at every zoom level.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function verify({page,open,stage,click}){
  const settle=()=>page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  const routes=async()=>{
    await settle();
    return page.locator('.al-pipework .al-tube-rim').evaluateAll(paths=>paths.map(p=>{
      const d=p.getAttribute('d'),n=p.getTotalLength(),point=t=>p.getPointAtLength(t);
      return {commands:d.replace(/[^A-Za-z]/g,''),rises:point(2).y<point(0).y,
        descends:point(n-2).y<point(n).y,
        aligned:[...p.parentElement.querySelectorAll('path')].every(layer=>layer.getAttribute('d')===d)};
    }));
  };
  const straight='MVQHQV',fork='MVQHQVQHQV';
  async function checkSingle(){
    const run=await routes();
    assert.equal(run.length,2);
    for(const r of run){
      assert.equal(r.commands,straight,'Same-row tubes turn only at the vessel necks');
      assert(r.rises&&r.descends&&r.aligned,'Glass and liquid should connect the two necks from above');
    }
    const flow=await page.locator('.al-pipework').evaluate(layer=>
      [...layer.querySelectorAll('.al-tube-fill')].map(p=>p.getAttribute('d')));
    assert.deepEqual(flow,await page.locator('.al-tube-rim').evaluateAll(el=>el.map(p=>p.getAttribute('d'))));
  }
  await open('blocks\ningredient value_sats\nfilter ge 1000\nsum by tx\ncollect bytx');
  await stage(1);await checkSingle();
  await click('zoom-in');await checkSingle();
  await click('zoom-reset');await checkSingle();
  await page.evaluate(()=>editor.open({recipeId:'split'}));await stage(1);
  assert.deepEqual((await routes()).map(r=>r.commands),[fork,straight,fork,straight],
    'Two filter rows need a change of elevation only on the entering tubes');
  await stage(-1);
  for(const operation of [null,'zoom-in','zoom-reset']){
    if(operation)await click(operation);
    const paths=await routes();
    assert(paths.every(r=>r.aligned));
    const across=paths.filter(r=>r.rises);
    assert.deepEqual(across.map(r=>r.commands),[straight,straight,fork,straight]);
    assert(paths.some(r=>r.commands==='MV'),'Stacked extracts and vials must be connected by vertical runs');
  }
}
(async()=>{
  for(const width of [1230,390])await withEditor(verify,{width,height:820});
  console.log('PASS straight Process and Overview tubes, fork turns, glass and liquid alignment, zoom, desktop and narrow screens');
})().catch(error=>{console.error(error);process.exitCode=1});
