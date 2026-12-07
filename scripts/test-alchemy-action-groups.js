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
    const collect=async name=>{await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    try{
      for(const prefix of [[],['extract','group:Transaction','add-picks']]){
        await click('new',...prefix);
        assert.equal(await act('track').count(),0);
        assert.equal(await page.locator('[data-al-action^="operation:"]').count(),0);
        if(await act('decode').count()){
          await click('decode');
          assert.equal(await page.locator('[data-al-action^="operation:"]').count(),0);
        }
      }
      const source='blocks\ningredient height\nallocate 2,3 first first last\ncollect portions';
      await open(source);await click('check','op:unseen','unseen:destination','filter');
      assert.equal(await page.locator('#al-value option').count(),2);
      await click('connect','bottle');await collect('new_ids');
      const first=await code();
      assert.match(first,/unseen by destination\nfilter eq true\ncollect new_ids/);
      await open(first);assert.equal(await code(),first);
      await page.setViewportSize({width:390,height:800});
      await open(source);await click('filter','op:first');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('first:destination','bottle');await collect('unique');
      assert.match(await code(),/first by destination\ncollect unique/);
      await click('calculate','op:tally','tally:event','bottle');await collect('counts');
      assert.match(await code(),/first by destination\ncollect unique\ntally by event\ncollect counts/);
      assert.deepEqual(errors,[]);
      console.log('PASS Bitcoin-only action menus, first-match filter, boolean check, count, narrow layout and no special readers');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});
