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
      for(const file of ['script-opcodes.js','alchemy-fields.js','alchemy-protocols.js','alchemy-presets.js','alchemy.js','collections.js']){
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
      const positions=await page.evaluate(()=>{
        const describe=steps=>GatewayCollections.describe({recipe:['blocks','state from 0','ingredient decoded_tx',...steps,'collect result'].join('\n')})[0];
        return [['ledger utxo'],['ledger spends'],['ledger outputs','field value_sats'],['ledger sat_ranges last first first'],['ledger outputs','field value_sats','sum by block']].map(steps=>{
          const v=describe(steps);
          return v.tableLevels||[v.level];
        });
      });
      assert.deepEqual(positions,[['input','output'],['input'],['output'],['input','output'],['block']]);

      const templates=await page.evaluate(()=>GatewayAlchemy.templates());
      assert(templates.length>=20);
      page.on('dialog',dialog=>dialog.accept());
      for(const key of ['extract','filter','calculate','bottle','branch'])assert(await act(key).isVisible());
      assert.equal(await act('process').count(),0);
      await click('extract','group:Transaction','add-picks');
      for(const category of ['check','measure','hash','calculate','encode','track'])
        assert(await act(category).isVisible(),category);
      await click('track');
      assert.equal(await act('op:outputs').count(),0,'No duplicate output extraction on Transactions');
      assert.equal(await act('op:ledger').count(),0,'No preset-only tracker selector');
      await click('continue','check');
      assert(await act('field:has_witness').isVisible());
      assert(await act('field:coinbase').isVisible());
      assert.equal(await act('field:txid').count(),0);
      await click('continue','measure');
      assert.match(await act('field:stripped_size').innerText(),/Size without witness/);
      assert(await act('field:tx_weight').isVisible());
      assert(await act('field:tx_length').isVisible());
      await click('continue','hash','field:txid','field:wtxid','add-and-collect');
      assert.equal(await code(),'blocks\ningredient txid\ncollect txid\ningredient wtxid\ncollect wtxid');
      await click('new','encode','codec:encode base64','decode','codec:decode base64','measure','op:measure','bottle','collect');
      assert.match(await code(),/ingredient raw_block\nencode base64\ndecode base64\nmeasure bytes/);
      await click('new','track','operation:prevouts','calculate','op:tally','tally:event','bottle','collect');
      assert.match(await code(),/state from 0\ningredient decoded_tx\ntrack prevouts\ntally by event/);
      await click('new','track','operation:prevouts','op:field','project:value_sats','calculate','op:sum','connect','bottle','collect');
      assert.match(await code(),/state from 0\ningredient decoded_tx\ntrack prevouts\nfield value_sats\nsum by block/);
      assert(await page.locator('#al-origin').isDisabled());
      await click('new');
      assert.equal(await act('inspect').count(),0);
      await click('filter','filter-source:height');
      await page.locator('#al-condition').selectOption('ge');
      await page.locator('#al-value').fill('0');
      await click('connect','bottle');await page.locator('#al-name').fill('heights');
      await click('collect');
      assert.equal(await code(),'blocks\ningredient height\nfilter ge 0\ncollect heights');
      await click('new','extract');
      for(const k of ['group:Header','field:transaction_count','group:Transaction','slice'])assert(await act(k).isVisible(),k);
      for(const k of ['group:Raw','group:Decoded','group:Derived','field:height','field:block_hash','field:subsidy_sats'])assert.equal(await act(k).count(),0,k);
      await click('group:Header','add-picks','extract');
      for(const k of ['header_version','previous_hash','merkle_root','timestamp','bits','nonce'])assert(await act('field:'+k).isVisible(),k);
      assert.equal(await act('field:block_hash').count(),0);
      await page.locator('.al-level[data-al-action="level:Header"]').click();
      await click('hash','field:block_hash','add-and-collect');
      assert.match(await code(),/ingredient block_hash/);
      await click('new','calculate');
      assert.equal(await act('field:transaction_count').count(),0);
      for(const k of ['height','difficulty_period','halving_era','subsidy_sats'])assert(await act('field:'+k).isVisible(),k);
      await click('continue','measure');
      assert(await act('field:block_size').isVisible());
      assert.equal(await act('op:filter').count(),0);
      await click('new','extract','group:Transaction','add-picks','extract','group:Output','add-picks',
        'extract','field:value_sats','add-picks','filter');
      await page.locator('#al-condition').selectOption('ge');
      await page.locator('#al-value').fill('1000');
      await click('connect');
      assert(await act('filter').isVisible());
      await click('calculate');
      assert.equal(await act('op:filter').count(),0);
      assert.equal(await act('filter').count(),0);
      await click('op:sum');
      await page.locator('#al-level').selectOption('tx');
      await click('connect','bottle');
      await page.locator('#al-name').fill('large_outputs');
      await click('collect');
      const filtered=await code();
      assert.equal(filtered,'blocks\ningredient value_sats\nfilter ge 1000\nsum by tx\ncollect large_outputs');
      assert.equal(await page.evaluate(text=>{
        const recipe=GatewayAlchemy.parse(text);
        return GatewayAlchemy.compile(recipe.bottles,recipe.origin);
      },filtered),filtered);
      await click('new','bottle');
      assert.equal(await act('block-input:Decoded').innerText(),'Fields');
      await click('block-input:Decoded','collect');
      const parent=await code();
      assert.match(parent,/ingredient stored_block/);
      await click('branch','field:transaction_count','add-and-collect');
      const fork=await code();
      assert.match(fork,/ingredient stored_block/);
      assert.match(fork,/ingredient transaction_count/);
      await click('branch','calculate');
      assert(await act('op:sum').isVisible());
      assert.equal(await code(),fork);
      await click('new');
      for(const [i,p] of templates.entries()){
        await click('library');
        assert.equal(await act('preset:'+i).locator('span').textContent(),p.title);
        if(p.parentTitle)await act('preset:'+i).locator('..').locator('summary').click();
        await click('preset:'+i);
        assert.equal(await page.locator('#al-title').inputValue(),p.title);
        assert.equal(await code(),p.recipe,p.title);
        assert(await act('save').isEnabled());
      }
      await click('new','extract','group:Transaction','add-picks','extract','group:Output','add-picks','track','op:remove_spent','op:field','project:value_sats','bottle');
      await page.locator('#al-name').fill('amount');await click('collect');
      assert.match(await code(),/state from 0\ningredient decoded_output\nremove_spent\nfield value_sats\ncollect amount/);
      await page.setViewportSize({width:390,height:840});
      await click('library');
      assert(await page.locator('.al-controls').evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await click('preset:0');
      assert.deepEqual(errors,[]);
      console.log(templates.length+' templates opened and round-tripped, root filter, filtered sums, from-scratch ledger field and mobile picker passed');
    }catch(e){console.log(errors,await page.locator('#al-alert').textContent());throw e}
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
