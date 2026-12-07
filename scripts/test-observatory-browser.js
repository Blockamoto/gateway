'use strict';
// Exercise a local review profile, restoring its initial appearance afterwards.
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const url = new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  const browser = await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  const page = await browser.newPage({viewport:{width:1360,height:920},reducedMotion:'reduce'});
  page.setDefaultTimeout(18000);
    const later=page.locator('#gateway-setup[open] #setup-close');
    await page.addLocatorHandler(later,()=>later.click());
  const errors=[];
  page.on('pageerror',error=>errors.push(error.message));
  const workspace=page.frameLocator('#indexes-module');
  const tab=name=>workspace.getByRole('tab',{name,exact:true});
  const settings=workspace.frameLocator('#workspace-settings-panel iframe');
  const select=settings.locator('#theme-select');
  let original;
  try{
    await page.goto(url.href);
    const response=await page.request.get(url.origin+'/api/v1/appearance');
    original=(await response.json()).theme;
    assert.ok(original,'Use a test profile with an explicit appearance');
    await tab('Settings').click();
    await settings.locator('button[data-settings-section=appearance]').click();
    await select.waitFor();
    assert.deepEqual(await select.locator('option').evaluateAll(nodes=>nodes.map(n=>n.value)),['light','dark','observatory']);
    for (const theme of ['light','dark','observatory']){
      await select.selectOption(theme);
      for(const frame of [page,workspace,settings])await frame.locator('html[data-theme='+theme+']').waitFor();
      const engraved=theme==='observatory';
      const icons=await workspace.locator('#workspace-sidebar-tabs svg').evaluateAll(nodes=>nodes.map(n=>({
        art:getComputedStyle(n).maskImage,position:getComputedStyle(n).maskPosition,
        original:getComputedStyle(n.querySelector('path')).display!=='none'
      })));
      assert.equal(icons.length,8);
      assert.ok(icons.every(i=>i.art.includes('observatory-icons.svg')===engraved&&i.original!==engraved));
      if(engraved)assert.equal(new Set(icons.map(i=>i.position)).size,8);
      for(const [name,visible] of [['standard',!engraved],['engraving',engraved]]){
        const group=workspace.locator('.timeline-transport-icon .timeline-'+name).first();
        assert.equal(await group.evaluate(n=>getComputedStyle(n).display!=='none'),visible);
      }
      const expected=theme==='observatory'?'observatory-mark.svg':'gateway.ico';
      assert.equal(await page.locator('link[rel=icon]').getAttribute('href'),'/shell/'+expected);
    }
    await page.goto(url.origin+'/?intro=1');
    await workspace.getByRole('heading',{name:'Overview',exact:true}).waitFor();
    assert.ok(await page.locator('#gateway-arrival').isHidden());
    await page.locator('html[data-theme=observatory]').waitFor();
    for(const name of ['observatory','observatory-mark','observatory-dial','observatory-icons']){
      assert.ok(await page.evaluate(async n=>{const img=new Image();img.src='/shell/'+n+'.svg';await img.decode();return img.naturalWidth>0;},name));
    }
    await tab('Table').click();
    await workspace.locator('tr[data-position]').first().waitFor();
    await tab('Alchemy').click();
    await workspace.locator('html[data-theme=observatory] .alchemy-lab').waitFor();
    assert.equal(await tab('Recipes').count(),0);
    await page.setViewportSize({width:390,height:844});
    await tab('Overview').click();
    const heading=workspace.locator('#workspace-indexes-panel h1');
    await heading.waitFor();
    assert.ok(await heading.evaluate(n=>n.scrollWidth<=n.clientWidth+1));
    assert.deepEqual(errors,[]);
    console.log('PASS: theme selection and propagation, favicon, artwork decoding, reduced motion, narrow Overview, Table and Alchemy');
  } finally {
    if(original)await page.evaluate(theme=>window.GatewayTheme.choose(theme),original).catch(()=>{});
    await browser.close();
  }
}
main().catch(e=>{console.error(e);process.exitCode=1;});
