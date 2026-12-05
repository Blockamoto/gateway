'use strict';
// Isolated editor, no network calls or persistent profile.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({viewport:{width:1230,height:820},reducedMotion:'reduce'});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
    page.setDefaultTimeout(12000);
    const shell=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    await page.goto('http://localhost/');
    await page.addStyleTag({path:path.join(shell,'alchemy.css')});
    for(const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy'])await page.addScriptTag({path:path.join(shell,name+'.js')});
    await page.evaluate(()=>{
      window.editor=GatewayAlchemy.mount({root:document.querySelector('div'),list:async()=>[],getHeight:()=>900000});
      window.editor.setVisible(true);
    });
    const act=key=>page.locator('[data-al-action="'+key+'"]');
    const click=async(...keys)=>{for(const k of keys)await act(k).click()};
    const code=async()=>{await click('code');const t=await page.locator('.al-result pre').innerText();await click('collapse');return t};
    const fill=async(from,to)=>{await page.locator('#al-since').fill(from);await page.locator('#al-until').fill(to)};
    const collect=async name=>{await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    try{
      await click('op:since','filter-source:height');
      await fill('88','87');await click('since');
      assert.match(await page.locator('#al-alert').innerText(),/last block/);
      await fill('88','88');await click('since');
      assert.equal(await page.locator('#al-from').inputValue(),'88');
      await click('calculate','sequence:up','bottle');await collect('serial');
      assert.equal(await code(),'blocks\nstate from 88\ningredient height\nbetween 88 88\nsequence up\ncollect serial');
      await click('new','calculate','sequence:down','bottle');
      await fill('','3');await collect('negative');
      assert.equal(await code(),'blocks\nstate from 0\ningredient height\nsequence down\nbetween 0 3\ncollect negative');
      await click('bottle:0');await fill('7','');await click('collect');
      assert.match(await code(),/sequence down\nbetween 7 \*\ncollect negative/);
      await click('bottle:0');await fill('','');await click('collect');
      assert.match(await code(),/sequence down\ncollect negative/);
      await click('new','track','operation:prevouts','op:since');
      await fill('100','150');await click('since','calculate','sequence:up','bottle');await collect('spends');
      assert.equal(await page.locator('#al-origin').inputValue(),'0');
      assert.equal(await page.locator('#al-from').inputValue(),'0');
      const serial=await code();
      const forked=serial+'\ningredient height\ncollect block_number\nbranch spends\nfilter ge 2\ncollect later';
      await open(forked);assert.equal(await code(),forked);
      await click('bottle:0');await fill('120','130');await click('collect');
      const edited=await code();
      assert.match(edited,/sequence up\nbetween 120 130\ncollect spends/);
      assert.match(edited,/sequence up\nfilter ge 2\ncollect later/);
      await page.setViewportSize({width:390,height:780});
      await open('blocks\ningredient height\nsince 70\ncollect high\nfilter ge 73\ncollect second');
      await click('bottle:0');assert.equal(await page.locator('#al-since').inputValue(),'70');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('collect');assert.match(await code(),/since 70\ncollect high/);
      await click('op:since');await fill('10','25');await click('since');
      assert.equal(await code(),'blocks\ningredient height\nbetween 10 25\ncollect high\nfilter ge 73\ncollect second');
      await click('bottle:0');await fill('1','5');await click('collect');
      const split=await code();
      assert.match(split,/between 1 5\ncollect high\ningredient height\nbetween 10 25\nfilter ge 73\ncollect second/);
      await open(split);assert.equal(await code(),split);
      await click('new','extract','field:transaction_count','add-picks','unkeep','calculate','op:sum');
      await page.locator('#al-level').selectOption('running');
      await click('connect','bottle');await fill('2','3');await collect('total');
      assert.match(await code(),/between 2 3\ncollect total running/);
      assert.deepEqual(errors,[]);
      console.log('PASS inclusive/open gates, branch and collection edits, counters, stateful reuse, legacy since and narrow layout');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});

