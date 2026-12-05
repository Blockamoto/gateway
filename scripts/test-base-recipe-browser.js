// Use a disposable, empty Gateway profile. Does not start an indexing run.
const assert=require('node:assert/strict');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||require('os').homedir()+'/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright');
(async()=>{
 const url=process.argv[2], raw=process.argv.includes('--raw');
 assert.equal(new URL(url).hostname,'127.0.0.1');
 const browser=await chromium.launch({channel:'msedge'});
 const page=await browser.newPage({reducedMotion:'reduce'});
 const errors=[];
 page.on('pageerror',e=>{errors.push(e.message);console.error(e.message)});
 page.setDefaultTimeout(12000);
 const get=async path=>(await page.request.get(url+'/api/v1/index/'+path)).json();
 try{
  assert.deepEqual((await get('layout/hierarchy')).nodes,[]);
  assert.deepEqual((await get('run')).prepared.consumers||[],[]);
  await page.goto(url+'/?setup=1');
  const frame=page.frameLocator('#indexes-module');
  await page.locator('#setup-pedestal').waitFor();
  if(await page.locator('#setup-pedestal').evaluate(e=>e.classList.contains('face-core')))await page.locator('#setup-pedestal').click();
  const stage=async i=>{
    await page.locator('.rail-pick[data-stage="'+i+'"]').click();
    await page.locator('.centred[data-slot="'+i+'"]').waitFor({state:'attached'});
  };
  assert.equal(await frame.locator('.timeline-track,.presentation-row').count(),0);
  await stage(2);
  if(raw)await page.locator('#setup-scan-vessel [data-level="blocks"]').first().click();
  await stage(5);
  await page.locator('#setup-enter').click();
  await page.locator('#gateway-setup').waitFor({state:'hidden'});
  const layout=await get('layout/hierarchy'),run=await get('run');
  assert.deepEqual(layout.nodes.map(n=>n.index),['base-recipe']);
  assert.deepEqual(run.prepared.consumers.map(c=>[c.index,c.recipe,c.armed]),[['base-recipe',true,true]]);
  assert.equal(run.prepared.in,0);
  const toggle=frame.locator('#timeline-collapse');
  if(await toggle.getAttribute('aria-expanded')==='false')await toggle.click();
  const row=frame.locator('.presentation-row[data-index="base-recipe"]');
  await row.locator('[data-control="arm"][aria-pressed="true"]').waitFor({state:'attached'});
  assert.equal(await row.locator('.timeline-reorder-handle circle').count(),6);
  assert.equal(await frame.locator('.timeline-track').count(),0);
  await row.locator('.presentation-select').click();
  const bench=frame.locator('#workspace-alchemy-panel');
  await bench.locator('#al-title').waitFor();
  await bench.locator('.al-level[data-al-action="level:'+(raw?'Raw':'Header')+'"]').waitFor();
  assert.equal(await bench.locator('#al-title').inputValue(),'Base recipe');
  assert.equal(await page.locator('#gateway-setup').isVisible(),false);
  assert.deepEqual(errors,[]);
  console.log('Base recipe opens in Alchemy',raw?'Raw blocks':'Headers only');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
