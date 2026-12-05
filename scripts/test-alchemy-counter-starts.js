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
      const input=page.locator('#al-counter-start'),direction=page.locator('#al-counter-direction');
      const history=page.locator('#al-history');
      await click('new','calculate','sequence:up','bottle');await collect('count');
      const base='blocks\nstate from 0\ningredient height\nsequence up\ncollect count';
      assert.equal(await code(),base);
      assert(!(await history.isVisible()));
      await click('edit-counter');assert.equal(await input.getAttribute('placeholder'),'0');
      await direction.selectOption('down');assert.equal(await input.getAttribute('placeholder'),'-1');
      for(const bad of ['0.1','1e5','-0','01','9223372036854775808','-9223372036854775809']){
        await input.fill(bad);await click('apply-counter');
        assert.match(await page.locator('#al-alert').textContent(),/whole number/);
      }
      await input.fill('-9223372036854775808');await click('apply-counter');
      const least=base.replace('sequence up','sequence down -9223372036854775808');
      assert.equal(await code(),least);
      await open(least);await click('edit-counter');
      assert.equal(await input.inputValue(),'-9223372036854775808');
      await direction.selectOption('up');await input.fill('9223372036854775807');await click('apply-counter');
      const max=base.replace('sequence up','sequence up 9223372036854775807');
      assert.equal(await code(),max);
      await open(max);await click('calculate');assert.equal(await act('op:allocate').count(),0);
      await click('continue','edit-counter');await input.fill('');await click('apply-counter');
      assert.equal(await code(),base);
      const withChild=base+'\nfilter ge 10\nallocate 2,3 first first last\ncollect shares';
      await open(withChild);
      await page.locator('.al-vessel:has([data-kind="sequence"])').click();
      await click('edit-counter');await input.fill('101');await click('apply-counter');
      assert.match(await page.locator('#al-alert').textContent(),/unsigned/);
      await click('continue');assert.equal(await code(),withChild);
      await page.setViewportSize({width:390,height:800});
      await open(base+'\nfilter ge 10\ncollect later');
      await page.locator('.al-vessel:has([data-kind="sequence"])').click();
      await click('edit-counter');await input.fill('101');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('apply-counter');assert.equal(await code(),base.replace('sequence up','sequence up 101')+'\nfilter ge 10\ncollect later');
      const preset=await page.evaluate(()=>GatewayAlchemy.templates().find(p=>p.title==='Inscription numbers').recipe);
      await open(preset);
      assert.match(await history.innerText(),/Genesis.*matching checkpoint.*block 767,430/);
      await click('edit-positions');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      for(const [key,value] of Object.entries({number_from:'824544',regular_first:'101',flagged_first:'-51',sequence_first:'9007199254740993'})){
        await page.locator('#al-position-'+key).fill(value);
      }
      await click('apply-positions');
      assert.match(await history.innerText(),/824,544/);
      assert.equal(await page.locator('#al-origin').inputValue(),'0');
      const configured=await code();
      await open(configured);await click('edit-positions');
      assert.equal(await page.locator('#al-position-sequence_first').inputValue(),'9007199254740993');
      assert.equal(await page.locator('#al-position-regular_first').inputValue(),'101');
      await click('apply-positions');assert.equal(await code(),configured);
      await click('new');assert(!(await history.isVisible()));
      assert.deepEqual(errors,[]);
      console.log('PASS default and custom counter precision, unsigned descendants, branch updates, tracking history and mobile layout');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});

