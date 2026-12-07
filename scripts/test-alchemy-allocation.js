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
    const collect=async name=>{await click('bottle');await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    const direction=async (take,fill,reserve)=>{
      for(const [key,d] of Object.entries({take,fill,reserve}))await page.locator('#al-'+key).selectOption(d);
    };
    const assignment=()=>page.locator('.al-vessel').filter({has:page.getByText('Assign ranges',{exact:true})}).first().click();
    const checkAllocation=async expected=>{
      assert.equal(await act('reset-allocation').count(),0);
      assert.equal(await page.locator('#al-order-name').innerText(),expected);
      assert.doesNotMatch(await page.locator('.al-allocation').innerText(),/\bord\b/i);
    };
    try{
      const presets=await page.evaluate(()=>GatewayAlchemy.templates());
      const preset=async title=>{await click('library','preset:'+presets.findIndex(t=>t.title===title))};
      await preset('Distribute a count');
      assert.equal(await page.locator('#al-from').inputValue(),'6');
      assert.equal(await page.locator('#al-to').inputValue(),'6');
      await click('edit-allocation');
      assert.match(await page.locator('#al-order-example').innerText(),/0 → 1/);
      await direction('last','first','first');
      assert.match(await page.locator('#al-order-example').innerText(),/5 → 4/);
      await click('apply-allocation');
      assert.match(await code(),/allocate 2,3 last first first/);
      await click('op:field','project:length');await collect('lengths');
      const saved=await code();await open(saved);assert.equal(await code(),saved);
      await click('new','extract','group:Transaction','add-picks','extract','group:Output','add-picks','track','op:assign_ranges','track','op:movements');await collect('history');
      assert.match(await code(),/ingredient decoded_output\nassign_ranges first first last\nmovements/);
      await assignment();await click('edit-allocation');await checkAllocation('First in · first out · fees last');await direction('last','first','first');await click('apply-allocation');
      assert.match(await code(),/assign_ranges last first first\nmovements\ncollect history/);
      await page.locator('.al-vessel[data-al-action^="node:"]').last().click();
      await click('op:field');assert(await act('project:stride').isVisible());
      await assignment();await click('track','op:remove_spent');await collect('ranges');
      assert.match(await code(),/assign_ranges last first first\nremove_spent\ncollect ranges/);
      await assignment();await click('edit-allocation');await checkAllocation('Last in · first out · fees first');
      await direction('first','first','last');await click('apply-allocation');
      const normal=await code();
      assert.match(normal,/assign_ranges first first last\nremove_spent\n/);assert.match(normal,/assign_ranges first first last\nmovements\n/);
      await click('new','track','op:mark','apply-mark','track','propagate');await collect('history');
      await click('edit-allocation');await checkAllocation('First in · first out · fees last');
      await direction('first','last','first');await checkAllocation('First in · last out · fees first');await click('apply-allocation');
      assert.match(await code(),/propagate first last first/);
      await click('op:field');assert(await act('project:source_step').isVisible());
      await page.setViewportSize({width:390,height:780});
      await click('new','extract','field:transaction_count','add-picks','calculate','op:allocate');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      for(const bad of ['1,','3,-1','18446744073709551615,1',Array(33).fill(1).join(',')]){
        await page.locator('#al-capacities').fill(bad);await click('apply-allocation');
        assert.match(await page.locator('#al-alert').textContent(),/largest|32 whole/);
      }
      await page.locator('#al-capacities').fill('0, 4, 3');
      await click('apply-allocation');await collect('dist');
      assert.match(await code(),/allocate 0,4,3 first first last/);
      await click('new','calculate','sequence:down','calculate');assert.equal(await act('op:allocate').count(),0);
      const choices=['first','last'];
      for(const a of choices)for(const b of choices)for(const c of choices){
        const recipe='blocks\ningredient height\nallocate 2,3 '+[a,b,c].join(' ')+'\ncollect dist';
        await open(recipe);assert.equal(await code(),recipe);
      }
      assert.deepEqual(errors,[]);
      console.log('PASS allocation directions, sat ledger policy sharing, coloured coins, capacity validation, signed inputs, preset heights and mobile layout');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});
