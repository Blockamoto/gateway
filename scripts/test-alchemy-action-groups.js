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
        await click('new',...prefix,'track');
        assert.equal(await act('operation:prevouts').count(),1);
        assert.equal(await page.locator('[data-al-action^="operation:"]').count(),1);
        assert.equal(await act('sequence:up').count(),0);
        assert.equal(await act('op:tally').count(),0);
        assert.equal(await act('op:first').count(),0);
        await click('continue');
        if(await act('decode').count()){
          await click('decode');
          assert.equal(await page.locator('[data-al-action^="operation:"]').count(),0);
        }
      }
      await click('new','track','operation:prevouts');
      assert.equal(await act('track').count(),0);
      await click('check','op:unseen','unseen:txid','filter');
      assert.equal(await page.locator('#al-value option').count(),2);
      await click('connect','bottle');await collect('new_ids');
      const first=await code();
      assert.match(first,/track prevouts\nunseen by txid\nfilter eq true\ncollect new_ids/);
      await open(first);assert.equal(await code(),first);
      await page.setViewportSize({width:390,height:800});
      await click('new','track','operation:prevouts','filter','op:first');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('first:txid','bottle');await collect('unique');
      assert.match(await code(),/track prevouts\nfirst by txid\ncollect unique/);
      await click('calculate','op:tally','tally:event','bottle');await collect('counts');
      assert.match(await code(),/first by txid\ncollect unique\ntally by event\ncollect counts/);
      const old='blocks\nstate from 0\ningredient decoded_tx\ntrack inscriptions\ncollect saved';
      await open(old);assert.equal(await code(),old);
      await click('new','track','op:number_positions');
      assert.equal(await page.locator('#al-position-marker').inputValue(),'');
      await click('apply-positions');
      assert.match(await page.locator('#al-alert').textContent(),/complete hex/);
      await page.locator('#al-position-marker').fill('6162');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('apply-positions','bottle');await collect('marked');
      const custom=await code();assert.match(custom,/state from 0\ningredient decoded_tx\nnumber_positions \S+\ncollect marked/);
      await open(custom);await click('op:field');
      assert(await act('project:number').isVisible());assert.equal(await act('project:inscription_number').count(),0);
      await click('continue','edit-positions');
      assert.equal(await page.locator('#al-position-marker').inputValue(),'6162');
      await page.locator('#al-position-cutoff').fill('17');
      await page.locator('[data-flag="pointer"]').check();
      await click('apply-positions');const changed=await code();assert.notEqual(custom,changed);
      await open(changed);await click('edit-positions');
      assert.equal(await page.locator('#al-position-cutoff').inputValue(),'17');
      assert(await page.locator('[data-flag="pointer"]').isChecked());
      const preset=await page.evaluate(()=>GatewayAlchemy.templates().find(p=>p.title==='Inscription numbers').recipe);
      await open(preset);await click('edit-positions');
      assert.equal(await page.locator('#al-position-cutoff').inputValue(),'824544');
      assert.equal(await page.locator('#al-position-marker').inputValue(),'6f7264');
      await click('apply-positions','op:field');
      assert(await act('project:inscription_number').isVisible());
      assert.equal(await code(),preset);
      assert.deepEqual(errors,[]);
      console.log('PASS Bitcoin-only action menus, first-match filter, boolean check, count, narrow layout and legacy reopening');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});

