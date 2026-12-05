'use strict';
// Isolated editor, no network calls or persistent profile.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({viewport:{width:1230,height:820},reducedMotion:'reduce'});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));let discard=false, prompts=[];page.on('dialog',d=>{prompts.push(d.message());return discard?d.accept():d.dismiss()});
    page.setDefaultTimeout(12000);
    const shell=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    await page.goto('http://localhost/');
    await page.addStyleTag({path:path.join(shell,'alchemy.css')});
    for(const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy'])await page.addScriptTag({path:path.join(shell,name+'.js')});
    await page.evaluate(()=>{
      window.editor=GatewayAlchemy.mount({root:document.querySelector('div'),list:async()=>[],getHeight:()=>0,
        preview:async request=>{window.previewed=request.recipe;return {count:0,rows:[]}},
        save:async request=>{window.persisted=request.recipe;return {...request,id:'saved',revision:'1'}}});
      window.editor.setVisible(true);
    });
    const act=key=>page.locator('[data-al-action="'+key+'"]');
    const click=async(...keys)=>{for(const k of keys)await act(k).click()};
    const code=async()=>{await click('code');const t=await page.locator('.al-result pre').innerText();await click('collapse');return t};
    const collect=async name=>{await page.locator('#al-name').fill(name);await click('collect')};
    const source=key=>page.locator('[data-field="'+key+'"]');
    const block=()=>page.locator('.al-level[data-al-action="level:Block"]').click();
    const test=async()=>{await click('test');await page.locator('.al-drawer').waitFor();await click('collapse');return page.evaluate(()=>window.previewed)};
    try{
      await page.locator('#al-title').fill('Two sources');
      await click('extract','group:Header','field:transaction_count','add-picks');
      assert.equal(await act('save').isDisabled(),true);
      const both=await test();
      assert.match(both,/ingredient decoded_header\ncollect sample/);
      assert.match(both,/ingredient transaction_count\ncollect sample_2/);
      await source('transaction_count').click();
      assert.equal(await act('unkeep').count(),0);
      await click('filter');await page.locator('#al-value').fill('1');await click('connect');
      assert.equal(await test(),'blocks\ningredient transaction_count\nfilter eq 1\ncollect sample');
      await page.locator('.al-level[data-al-action="level:Header"]').click();
      await click('bottle');await collect('header');
      const kept='blocks\ningredient decoded_header\ncollect header';
      assert.equal(await code(),kept);
      await click('extract','field:nonce','add-picks');
      assert.equal(await code(),kept);
      assert.equal(await test(),'blocks\ningredient nonce\ncollect sample');
      assert.equal(await act('save').isEnabled(),true);
      await click('save');
      assert.equal(await page.evaluate(()=>window.persisted),kept);
      assert.match(await page.locator('#al-alert').innerText(),/Only collected branches.*2 temporary branches/);
      assert.equal(prompts.length,0);
      await click('new');
      assert.equal(prompts.length,1);
      assert.equal(await source('nonce').count(),1);
      await page.locator('.al-vessel:has([data-kind="filter"])').click();
      await click('bottle');await collect('filtered');
      assert.equal(await code(),kept+'\ningredient transaction_count\nfilter eq 1\ncollect filtered');
      await source('nonce').click();
      await click('bottle');await collect('nonce');
      await click('save');
      assert.match(await page.locator('#al-alert').textContent(),/Recipe saved/);
      await click('new');assert.equal(prompts.length,1);
      await page.setViewportSize({width:390,height:810});
      await click('extract','group:Header','add-picks','extract','field:nonce','field:bits');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('add-and-collect');
      const fields=await code();
      assert.match(fields,/collect nonce/);assert.match(fields,/collect bits/);assert.doesNotMatch(fields,/decoded_header/);
      discard=true;await click('new','bottle','block-input:Raw','collect','extract','field:count_offset','add-picks');
      assert.equal(await code(),'blocks\ningredient raw_block\ncollect raw_block');
      await page.locator('.al-level[data-al-action="level:Raw"]').click();await click('extract','slice');
      await page.locator('#al-offset').fill('0');await page.locator('#al-length').fill('1');
      await click('connect');assert.equal(await code(),'blocks\ningredient raw_block\ncollect raw_block');
      await block();await click('extract','group:Transaction','add-picks','extract','group:Output','add-picks','extract','field:value_sats','add-picks');
      await click('calculate','op:sum','connect');await block();
      await page.locator('.al-vessel:has([data-kind="sum"])').click();
      assert.match(await test(),/ingredient value_sats\nsum by tx\ncollect sample/);
      assert.deepEqual(errors,[]);
      console.log('PASS temporary sources, test and navigation, explicit collections, independent drafts, save safety, narrow multi-select and raw parent retention');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});
