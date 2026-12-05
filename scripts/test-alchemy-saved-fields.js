'use strict';
// Fully isolated workbench. No application profile, network, or saved recipes.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path'),fs=require('node:fs');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({reducedMotion:'reduce',viewport:{width:1360,height:900}});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));
    page.setDefaultTimeout(12000);
    const root=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    const load=async()=>{
      await page.goto('http://localhost/');
      await page.addStyleTag({path:path.join(root,'alchemy.css')});
      for(const file of ['script-opcodes.js','alchemy-fields.js','alchemy-protocols.js','alchemy.js']){
        const source=path.join(root,file);
        if(fs.existsSync(source))await page.addScriptTag({path:source});
      }
      await page.evaluate(()=>window.GatewayAlchemy.mount({root:document.getElementById('workspace-alchemy-panel'),list:async()=>[]}).setVisible(true));
    };
    const act=name=>page.locator('[data-al-action="'+name+'"]');
    const click=async(...names)=>{for(const n of names)await act(n).click()};
    const code=async()=>{await click('code');const text=await page.locator('.al-result pre').innerText();await click('collapse');return text};
    const accept=()=>page.once('dialog',d=>d.accept());
    try{
      await load();
      await click('extract');
      for(const name of ['Transaction','Input','Witness'])await click('group:'+name,'add-picks','extract');
      await click('group:Witness script candidate','add-picks','read');
      await page.locator('#al-reader-preset').selectOption('blank');
      await page.locator('#al-reader-name').fill('Match test data');
      await click('add-token');
      const token=page.locator('#al-start .al-rule').last();
      await token.locator('select').selectOption('text');
      await token.locator('input').fill('ord');
      await click('add-tag');
      await page.locator('#al-tags input').first().fill('01');
      await page.locator('#al-tags input').last().fill('mime_type');
      await page.locator('#al-tags select').selectOption('utf8');
      await click('connect-reader','op:field','project:mime_type','save-field');
      await page.locator('#al-name').fill('MIME type');
      await click('store-field');
      assert.match(await page.locator('#al-alert').textContent(),/Saved mime_type/);
      await load();
      await click('calculate','field:height','add-and-collect');
      await page.locator('.al-level[data-al-action="level:Block"]').click();
      await click('fields','reuse-field:mime_type','bottle','collect');
      const first=await code();
      assert.match(first,/ingredient height\ncollect height/);
      assert.match(first,/ingredient decoded_witness_script\nstructure \S+\nfield mime_type\ncollect mime_type/);
      const rules=await page.evaluate(line=>window.GatewayAlchemy.readSchema(line),first.split('\n').find(s=>s.startsWith('structure ')));
      assert.equal(rules.name,'Match test data');assert.equal(rules.fields[0].name,'mime_type');
      assert.equal(rules.start[1].push,'6f7264');
      await page.locator('.al-level[data-al-action="level:Block"]').click();
      await click('fields','reuse-field:mime_type');assert.equal(await code(),first);
      await page.setViewportSize({width:390,height:800});
      await page.locator('.al-level[data-al-action="level:Block"]').click();
      await click('fields');accept();await click('forget-field:mime_type');
      assert.equal(await act('reuse-field:mime_type').count(),0);assert.equal(await code(),first);
      await load();await click('fields');assert.equal(await act('reuse-field:mime_type').count(),0);
      await page.getByRole('button',{name:'Back',exact:true}).click();
      await click('extract','field:transaction_count','add-picks','calculate','op:sum');
      await page.locator('#al-level').selectOption('running');
      await click('connect');
      await page.locator('#al-origin').fill('27');
      await click('save-field');await page.locator('#al-name').fill('total_tx');await click('store-field');
      await load();await click('fields','reuse-field:total_tx','bottle','collect');
      for(const key of ['origin','from','to'])assert.equal(await page.locator('#al-'+key).inputValue(),'27');
      assert.match(await code(),/state from 27\ningredient transaction_count\ncollect total_tx running/);
      await page.locator('#al-origin').fill('0');
      await page.locator('.al-level[data-al-action="level:Block"]').click();
      await click('fields','reuse-field:total_tx');
      assert.match(await page.locator('#al-alert').textContent(),/same track start/);
      assert.equal(await page.locator('#al-origin').inputValue(),'0');
      assert.deepEqual(errors,[]);
      console.log('PASS custom field creation, source and reader round-trip, merge, duplicate reuse, narrow delete, independent draft and stateful start conflict');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent().catch(()=>''));throw e}
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
