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
    const value=k=>page.locator('#al-mark-'+k);
    const collect=async name=>{await click('bottle');await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    const funding='0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098';
    try{
      const presets=await page.evaluate(()=>GatewayAlchemy.templates());
      const preset=async title=>{await click('library','preset:'+presets.findIndex(t=>t.title===title))};
      await preset('Mark an output');
      assert.equal(await page.locator('#al-from').inputValue(),'1');
      await click('edit-mark');assert.equal(await value('length').inputValue(),'');
      await click('apply-mark');
      assert.equal(await code(),presets.find(t=>t.title==='Mark an output').recipe);
      await preset('Coloured coins');await click('edit-mark');
      assert.equal(await value('length').inputValue(),'1000');
      await click('apply-mark');
      assert.equal(await code(),presets.find(t=>t.title==='Coloured coins').recipe);
      await click('new','track','op:mark');
      assert.equal(await value('txid').inputValue(),funding);
      for(const [k,bad,pattern] of [
          ['txid',funding+'a',/64 hexadecimal/],['vout','4294967296',/output number/],
          ['start','-1',/nonnegative/],['length','0',/positive/],['label','One mark',/lowercase/]]){
        const el=value(k),previous=await el.inputValue();
        await el.fill(bad);await click('apply-mark');
        assert.match(await page.locator('#al-alert').textContent(),pattern);await el.fill(previous);
      }
      await value('txid').fill(funding.toUpperCase());
      await value('start').fill('10');await value('length').fill('56');
      await click('apply-mark');await collect('seed');
      const initial='blocks\ningredient decoded_tx\nmark '+funding+' 0 10 56 blue\ncollect seed';
      assert.equal(await code(),initial);
      await click('track','propagate');
      assert.equal(await page.locator('#al-origin').inputValue(),'0');assert(await page.locator('#al-origin').isDisabled());
      await collect('history');
      const both=initial.replace('blocks','blocks\nstate from 0')+'\npropagate\ncollect history';
      assert.equal(await code(),both);
      await click('filter');await page.locator('#al-filter-field').selectOption('length');
      await page.locator('#al-condition').selectOption('ge');await page.locator('#al-value').fill('1');
      await click('connect','op:field','project:offset');await collect('positions');
      const branched=both+'\nfilter length ge 1\nfield offset\ncollect positions';
      assert.equal(await code(),branched);
      await open(branched);
      await page.locator('.al-vessel:has(canvas[data-kind="mark"])').click();
      await click('edit-mark');await value('label').fill('gold');await click('apply-mark');
      assert.equal(await code(),branched.replace(' blue',' gold'));
      const fork=initial.replace('blocks','blocks\nstate from 0')+'\ningredient height\ncollect h\nbranch seed\npropagate\ncollect timeline';
      await open(fork);assert.equal(await code(),fork);
      await page.setViewportSize({width:390,height:780});
      await click('new','extract','group:Transaction','add-picks','track','op:mark','continue','extract','group:Output','add-picks','track','op:mark');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await value('start').fill('');await click('apply-mark','save-field');
      await page.locator('#al-name').fill('mark_blue');await click('store-field','new','fields','reuse-field:mark_blue','bottle','collect');
      assert.equal(await code(),'blocks\ningredient decoded_tx\nmark '+funding+' 0 0 * blue\ncollect mark_blue');
      assert.deepEqual(errors,[]);
      console.log('PASS marking, propagation, funding and label validation, shared edits, reusable fields, independent branch reuse and mobile layout');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});

