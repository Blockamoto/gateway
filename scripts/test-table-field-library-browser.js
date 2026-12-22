'use strict';
// Called only by test-table-track-connected.py --library. Public source
// blocks are withheld on the second launch. The browser launches afresh.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
const fs=require('node:fs/promises'),path=require('node:path');
const base=new URL(process.argv[2]),stage=process.argv[3],width=Number(process.argv[4]),touch=width<640;
const expected=Number(process.env.GATEWAY_TRACK_TEST_PID),fixture=process.env.GATEWAY_LIBRARY_SAMPLE;
assert(base.protocol==='http:'&&base.hostname==='127.0.0.1'&&base.port&&expected>0&&path.basename(fixture)==='library.table.json');
assert(['save','reopen'].includes(stage)&&[1360,390,360,320].includes(width));
async function api(name,payload){
  const r=await fetch(new URL('/api/v1/'+name,base),payload&&{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});
  assert(r.ok,(await r.clone().text()).slice(0,240));return r.json();
}
async function seed(){
  const anchor=async n=>(await api('table/blocks?from='+n+'&to='+n+'&sort=height&order=asc&limit=1')).rows[0].block_hash;
  const prior=(await api('table/segments')).runs||[];
  assert.equal(prior.length,stage==='save'?0:1);
  let run=prior[0]||await api('table/segments',{action:'create',from:0,to:170,from_hash:await anchor(0),to_hash:await anchor(170),
    fields:['header','block','transactions','inputs','outputs','value_sats','script_pubkey','script_sig','witnesses','operations']});
  for(let n=0;n<12&&['active','resume'].includes(run.state);n++){
    run=await api('table/segments',{action:run.state==='resume'?'resume':'advance',id:run.id,previous:run.revision});
  }
  assert.equal(run.state,'ready');assert.equal(run.verified_through,170);
  return run.id;
}
async function check(browser){
  assert.equal((await api('runtime/ping')).pid,expected);
  const net=await api('network');
  assert(net.enabled&&net.connected>0&&!net.headers_user_paused);
  const source=await seed(),errors=[];
  const context=await browser.newContext({baseURL:base.origin,viewport:{width,height:860},hasTouch:touch,isMobile:touch,
    reducedMotion:'reduce',serviceWorkers:'block'});
  await context.route('**/*',route=>{
    const u=new URL(route.request().url());
    return u.origin===base.origin||u.protocol==='blob:'?route.continue():route.abort();
  });
  const page=await context.newPage(),ws=page.frameLocator('#indexes-module');
  page.on('pageerror',e=>errors.push(e.message));
  page.setDefaultTimeout(22000);
  const setup=page.locator('#gateway-setup[open] #setup-close');
  await page.addLocatorHandler(setup,()=>setup.click());
  const el=k=>ws.locator('#tf-'+k),expr=el('expression'),modal=el('library'),list=el('library-list');
  const hit=async locator=>{
    await locator.evaluate(n=>n.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'}));
    await(touch?locator.tap():locator.click());
  };
  const shot=async file=>{
    const folder=process.env.GATEWAY_LIBRARY_SHOTS;
    if(folder)await page.screenshot({path:path.join(folder,file+'-'+width+'.png')});
  };
  const fits=async target=>{
    const dim=await target.evaluate(node=>{
      const r=node.getBoundingClientRect();
      return {x:r.x,y:r.y,end:r.right,bottom:r.bottom,w:innerWidth,h:innerHeight,overflow:node.scrollWidth-node.clientWidth};
    });
    assert(dim.x>=-1&&dim.end<=dim.w+1&&dim.y>=-1&&dim.bottom<=dim.h+1&&dim.overflow<=2,JSON.stringify(dim));
  };
  const open=async(fromRecipe=false)=>{
    if(fromRecipe){
      await hit(el('recipe'));await hit(el('browse-library'));
    }else{
      await hit(el('field-menu'));await fits(el('field-chooser'));await hit(el('open-library'));
    }
    await modal.waitFor();await list.locator('.tf-lib-field').first().waitFor();
    await fits(modal);await fits(list);
  };
  const tick=name=>list.getByRole('checkbox',{name,exact:true});
  const add=async()=>{
    await hit(el('library-add'));await modal.waitFor({state:'hidden'});
  };
  const exportBook=async()=>{
    await hit(el('recipe'));const wait=page.waitForEvent('download');await hit(el('export'));
    return JSON.parse(await fs.readFile(await(await wait).path(),'utf8'));
  };
  const importBook=async packet=>{
    await hit(el('recipe'));
    await el('file').setInputFiles({name:'fields.table.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(packet))});
    await hit(el('confirm-import'));await el('recipe-editor').waitFor({state:'hidden'});
  };
  const previous=require('../testdata/table-previous-functions.json');
  async function checkList(own=[]){
    await hit(el('functions'));
    const options=el('function-list');
    const builtins=await options.locator('option[value^="builtin:"]').allTextContents();
    assert.equal(builtins.length,48);
    assert.equal(new Set(builtins).size,48);
    assert(builtins.includes('PAYMENT_HEX')&&builtins.includes('COUNT_FLAGS_BEFORE'));
    const personal=options.locator('optgroup[label="Your functions"]');
    assert.equal(await personal.count(),own.length?1:0);
    assert.deepEqual((await personal.locator('option').allTextContents()).map(label=>label.split('(')[0]),own);
    await options.selectOption('builtin:PAYMENT_HEX');
    assert(await el('definition').evaluate(n=>n.readOnly));
    assert.match(await el('definition').inputValue(),/function PAYMENT_HEX\(/);
    await page.keyboard.press('Escape');
    await el('function-editor').waitFor({state:'hidden'});
  }
  const grid=name=>ws.getByRole('table',{name,exact:true});
  const cell=(level,name,at=0)=>grid(level).locator(':scope > tbody > tr[data-position="'+at+'"] > td[data-formula="'+name+'"]');
  const expectCell=async(level,name,text,at=0)=>{
    const target=cell(level,name,at);
    await target.locator('span').filter({hasText:text}).waitFor({state:'attached'});
    assert.equal((await target.textContent()).trim(),text,level+' / '+name+' at '+at);
  };
  const branch=async name=>hit(ws.locator('details.sheet-branch[data-branch="'+name+'"] > summary:visible').last());
  const amounts=['Output sats','Block output sats','Cumulative output sats'];
  const fifty='5,000,000,000';
  const levels=['Transactions','Blocks','Blocks'];
  const labels=['On demand','On demand','Needs history · Genesis'];
  async function filterBlock(){
    const blocks=grid('Blocks'),menu=ws.locator('.sheet-filter-menu:visible');
    await hit(blocks.locator(':scope > thead th[data-field="height"] > .sheet-filter'));
    await menu.getByLabel('Block height from').fill('170');
    await menu.getByLabel('Block height to').fill('170');
    await hit(menu.getByRole('button',{name:'Apply Blocks'}));
    await expectCell('Blocks',amounts[2],'Unknown',170);
  }
  async function checkFilteredBlock(){
    await filterBlock();
    const blocks=grid('Blocks');
    await hit(blocks.getByRole('button',{name:'Block 170',exact:true}));
    await branch('transactions');
    await expectCell('Transactions',amounts[0],fifty,0);
    await expectCell('Transactions',amounts[0],fifty,1);
    // The second transaction spends 50 BTC. Both the payment and the
    // change belong in its output total. There is no separate fee term.
    await hit(grid('Transactions').getByRole('button',{name:'Transaction 1',exact:true}));
    await branch('outputs');
    const outputs=grid('Outputs');
    const column=await outputs.locator('thead th[data-field="value_sats"]').evaluate(th=>th.cellIndex);
    const values=outputs.locator(':scope > tbody > tr[data-position] > td:nth-child('+(column+1)+')');
    await values.nth(1).waitFor();
    assert.deepEqual(await values.allTextContents(),['1,000,000,000','4,000,000,000']);
    await expectCell('Blocks',amounts[1],'10,000,000,000',170);
    // A filter must not turn the first visible row into a fresh running total.
    await expectCell('Blocks',amounts[2],'Unknown',170);
    assert.equal(await ws.locator('td[data-error]').count(),0);
    assert.match(await cell('Blocks',amounts[2],170).getAttribute('title'),/history from Genesis/);
    await hit(cell('Blocks',amounts[2],170));
    assert.equal(await el('access').locator('.tf-field-access').innerText(),labels[2]);
    await shot('filtered-history');
  }
  async function checkAmounts(projected=false){
    const table=el('calc-table'),results=el('calc-grid');
    // Read named columns so a value elsewhere in the row cannot pass the check.
    async function rowsAt(height,fields){
      if(height){
        await el('calc-filter').fill(String(height));await hit(el('calc-find'));
      }
      const rows=results.locator('tbody tr:has(> td:first-child:text-is("'+height+'"))');
      await rows.first().waitFor();
      const headers=await results.locator('thead th').allTextContents();
      const indices=fields.map(field=>{
        assert(headers.includes(field),field);
        return headers.indexOf(field);
      });
      return rows.evaluateAll((rs,indices)=>rs.map(row=>indices.map(i=>row.cells[i].textContent)),indices);
    }
    if(projected){
      await table.selectOption('blocks');
      assert.equal(await table.locator('option:checked').textContent(),'Blocks · 171');
      assert.deepEqual(await rowsAt(0,[amounts[2]]),[[fifty]]);
      assert.deepEqual(await rowsAt(170,[amounts[2]]),[['860,000,000,000']]);
      assert(!(await results.locator('thead th').allTextContents()).includes(amounts[1]));
      return;
    }
    await table.selectOption('transactions');
    assert.equal(await table.locator('option:checked').textContent(),'Transactions · 172');
    const txn=['tx index',amounts[0]],blocks=amounts.slice(1);
    assert.deepEqual(await rowsAt(0,txn),[['0',fifty]]);
    assert.deepEqual(await rowsAt(170,txn),[['0',fifty],['1',fifty]]);
    await table.selectOption('blocks');
    assert.equal(await table.locator('option:checked').textContent(),'Blocks · 171');
    assert.deepEqual(await rowsAt(0,blocks),[[fifty,fifty]]);
    assert.deepEqual(await rowsAt(170,blocks),[['10,000,000,000','860,000,000,000']]);
  }
  async function checkTimeline(){
    // The fixture is gone on this launch. Review one field with Global In
    // at 170, then verify the whole history against the saved source.
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    const tracks=ws.locator('.tf-tracks'),collapse=ws.locator('#timeline-collapse');
    const row=tracks.locator('[data-track-id="custom:blocks:cumulative output sats"]');
    const editor=ws.locator('.tf-range-editor'),panel=ws.locator('.tf-track-confirm[open]');
    const from=el('track-from'),to=el('track-to');
    await row.waitFor({state:'attached'});
    // A saved receipt alone must not seed the newly opened grid.
    await filterBlock();
    assert.equal(await row.getAttribute('data-history-from'),'0');
    assert.match(await row.locator('.tf-track-access').getAttribute('aria-label'),/Needs history.*Genesis/);
    assert.equal(await tracks.locator('[data-track-id="custom:blocks:block output sats"]').getAttribute('data-access'),'on-demand');
    if(await collapse.getAttribute('aria-expanded')!=='true')await hit(collapse);
    const toggle=tracks.locator('[data-track-group="blocks"] .tf-branch-toggle');
    if(await toggle.getAttribute('aria-expanded')!=='true')await hit(toggle);
    await hit(el('global-range'));await editor.waitFor();
    await from.fill('170');await to.fill('170');
    await hit(editor.locator('.tf-range-apply'));await editor.waitFor({state:'hidden'});
    await hit(row.locator('.tf-range'));await editor.waitFor();
    assert.equal(await from.inputValue(),'0');assert(await from.evaluate(n=>n.readOnly));
    assert.equal(await to.inputValue(),'170');
    assert.match(await editor.innerText(),/Genesis/);await fits(editor);
    await hit(editor.getByRole('button',{name:'Cancel'}));
    await hit(row.locator('.tf-arm'));assert(await row.locator('.tf-live').isDisabled());
    assert.equal(await tracks.locator('.tf-arm[aria-pressed=true]').count(),1);
    await hit(ws.locator('.tf-track-start'));await panel.waitFor();
    assert.equal(await panel.locator('.tf-review-fields li').count(),1);
    assert.equal(await panel.locator('.tf-review-fields strong').innerText(),'Needs history');
    assert.match(await panel.locator('.tf-review-range').innerText(),/0 – 170$/);
    await panel.locator('.tf-peer-review').filter({hasText:'Local data first, then Bitcoin peers for missing blocks'}).waitFor();
    // The configured fallback is visible. The checked local recipe source
    // must satisfy the job without actually asking peers for a block.
    await fits(panel);await shot('history-range');
    await hit(panel.locator('.tf-confirm-start'));
    await row.locator('canvas[data-coverage*="170"]').waitFor({timeout:120000});
    assert.deepEqual(JSON.parse(await row.locator('canvas').getAttribute('data-coverage')),[{from:0,to:170}]);
    await expectCell('Blocks',amounts[2],'860,000,000,000',170).catch(async error=>{
      console.error('History page',await tracks.evaluate(()=>timeline.tableControls().stats()),await api('table/field-run'));
      throw error;
    });
    const {runs}=await api('table/calculations');
    assert.equal(runs.length,2);
    const saved=runs.find(r=>r.definition.recipe.recipe.name===amounts[2]);
    assert(saved);assert.deepEqual([saved.source_id,saved.from,saved.to],[source,0,170]);
    assert.deepEqual(saved.definition.recipe.recipe.formulas.map(f=>f.source.split(' = ')[0]),amounts);
    await hit(el('index'));await hit(el('calc-tab'));
    await el('runs').selectOption(saved.id);await hit(el('calc-run'));
    await el('run-status').filter({hasText:'matched'}).waitFor({timeout:120000});
    await checkAmounts(true);
    assert.equal((await api('network')).block_download?.responses||0,net.block_download?.responses||0);
  }
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await el('field-menu').waitFor();
    if(stage==='save'){
      await checkList();
      assert.equal(await el('insert').locator('option[value="PAYMENT_HEX()"]').count(),1);
      await open();
      assert.equal(await list.locator('.tf-lib-field').count(),65);
      await hit(list.getByLabel('Formula for Destination',{exact:true}));
      await list.locator('code').filter({hasText:'Destination = COALESCE'}).first().waitFor();
      assert(await tick('Outputs / Bare public key').isVisible());
      await hit(tick('Outputs / Destination'));
      assert(await tick('Outputs / Script type').evaluate(n=>n.indeterminate));
      await hit(el('library-clear'));
      assert(!(await tick('Outputs / Script type').evaluate(n=>n.indeterminate)));
      await hit(tick('Outputs / Destination'));
      assert.match(await modal.locator('.tf-lib-plan summary').innerText(),/^4 fields$/);
      await fits(list);await shot('field-library');await add();
      assert.match(await expr.inputValue(),/^Destination = /);
      const first=await exportBook();
      assert.equal(first.recipe.formulas.length,4);assert.deepEqual(first.recipe.functions,[]);
      assert.deepEqual(first.dependencies,[]);assert.equal(first.recipe.descriptions,undefined);
      await checkList();
      await open(true);
      assert(await tick('Outputs / Destination').isDisabled());
      await el('library-search').fill('NotAField123');
      assert.match(await list.innerText(),/No matching fields/);
      await el('library-search').fill('Output sats');
      assert.equal(await tick('Blocks / Cumulative output sats').count(),0);
      await hit(tick('Blocks / Block output sats'));
      assert.equal(await modal.locator('.tf-lib-plan summary').innerText(),'2 fields');
      for(const [i,name] of amounts.slice(0,2).entries()){
        const field=tick(levels[i]+' / '+name);
        assert.equal(await field.locator('..').locator('.tf-field-access').innerText(),labels[i]);
        assert.equal(await field.evaluate(n=>n.indeterminate),i<1,name+' dependency');
      }
      await fits(list);await shot('field-totals');await add();
      await hit(el('field-menu'));await hit(el('new'));
      await el('scope').selectOption('blocks');
      await el('expression').fill(require('./table-history-examples').running.source);
      await el('expression').press('Enter');
      const added=(await exportBook()).recipe.formulas.slice(first.recipe.formulas.length);
      assert.deepEqual(added.map(f=>[f.scope,f.source.split(' = ')[0]]),amounts.map((name,i)=>[i?'blocks':'transactions',name]));
      await open();
      await el('library-search').fill('First sat name');
      await hit(tick('Blocks / First sat name'));
      await el('library-search').fill('Outpoint');
      await hit(tick('Outputs / Outpoint'));
      await el('library-search').fill('First envelope');
      await hit(tick('Witness items / First envelope offset'));
      await add();
      await page.reload({waitUntil:'domcontentloaded'});
      await expectCell('Blocks','First sat name','nvtdijuwxlp');
      await hit(grid('Blocks').getByRole('button',{name:'Block 0',exact:true}));
      await branch('transactions');await expectCell('Transactions',amounts[0],fifty);
      for(const name of amounts.slice(1))await expectCell('Blocks',name,fifty);
      const height=grid('Blocks').locator(':scope > thead th[data-field="height"] .sheet-fx');
      assert.match(await height.getAttribute('aria-description'),/^On demand/);
      for(const [i,name] of amounts.entries()){
        const badge=grid(levels[i]).locator(':scope > thead th[data-formula="'+name+'"] .tf-field-access');
        assert.equal(await badge.innerText(),labels[i]);
      }
      await hit(ws.getByRole('button',{name:'Transaction 0',exact:true}));await branch('outputs');
      await expectCell('Outputs','Script type','p2pk');
      const destination=await cell('Outputs','Destination').innerText();
      assert.match(destination,/^04678afd[bB]0fe5548/);
      assert.match(await cell('Outputs','Outpoint').innerText(),/^4a5e1e4b.*:0$/);
      await hit(cell('Outputs','Destination'));assert.match(await expr.inputValue(),/^Destination = /);
      assert.equal(await ws.locator('td[data-error]').count(),0);
      assert.equal(await ws.locator('.tf-arm[aria-pressed=true]').count(),0);
      assert.equal(await ws.locator('.tf-tracks [data-track-id="custom:outputs:destination"]').count(),1);
      await shot('field-values');
      await checkFilteredBlock();
      await expr.fill('Keep this draft = 1');
      await hit(el('field-menu'));
      const chooser=el('field-chooser');
      assert.equal(await chooser.getByRole('button',{name:'Edit '+amounts[2],exact:true}).locator('.tf-field-access').innerText(),labels[2]);
      await hit(el('open-library'));
      assert(await modal.isHidden());assert.equal(await expr.inputValue(),'Keep this draft = 1');
      await expr.press('Escape');
      await open();
      // Closed lookup keys stay optional. Select shown includes them only
      // when opened or matched by the user's search.
      await hit(el('library-select'));
      assert.equal(await list.locator('.tf-lib-more input:checked').count(),0);
      for(const detail of await list.locator('.tf-lib-more').all())if(!(await detail.evaluate(n=>n.open)))await hit(detail.locator(':scope > summary'));
      await hit(el('library-select'));
      assert.equal(await list.locator('input[type=checkbox]:checked').count(),65);
      await fits(modal);await add();
      const packet=await exportBook();
      assert.equal(packet.recipe.formulas.length,66); // 65 library definitions and one user-authored running total
      assert.equal(packet.recipe.formulas.filter(f=>f.source.startsWith('Cumulative output sats =')).length,1);
      assert.deepEqual(packet.recipe.functions,[]);
      assert.deepEqual(packet.dependencies,[]);assert.equal(packet.recipe.descriptions,undefined);
      await fs.writeFile(fixture,JSON.stringify(packet),{flag:'wx'});
      await checkList();
      // Recover an earlier autosave without overwriting its original source on open.
      const autosave='gateway.table.workbook.v1';
      await expr.evaluate((_,[key,data])=>localStorage.setItem(key,JSON.stringify(data)),[autosave,previous.simple]);
      // Opening the Genesis row above can change the shell's address.
      // Open Table explicitly, as a new browser session would.
      await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
      await el('status').filter({hasText:'Using shared built-in functions'}).waitFor();
      assert.deepEqual(await expr.evaluate((_,key)=>JSON.parse(localStorage.getItem(key)),autosave),previous.simple);
      await checkList();
      const migrated=await exportBook();
      assert.deepEqual(migrated.recipe.functions,[]);
      assert.deepEqual(migrated.recipe.formulas,previous.simple.recipe.formulas);
      await importBook(previous.simple);await checkList();
      assert.equal((await exportBook()).fingerprint,migrated.fingerprint);
      await importBook(previous.edited);
      const names=['MY_PAYMENT_HEX_2','MY_PAYMENT_SCRIPT_TYPE','MY_PAYMENT_HEX','UserTest'];
      await checkList(names);
      const changed=await exportBook();
      assert.deepEqual(changed.recipe.descriptions,previous.edited.recipe.descriptions);
      assert.equal(changed.recipe.functions.length,4);
      assert.match(changed.recipe.formulas[0].source,/MY_PAYMENT_SCRIPT_TYPE\(/);
      await importBook(changed);await checkList(names);
      const damaged=structuredClone(previous.simple);
      damaged.recipe.descriptions[0]+='!';await hit(el('recipe'));
      await el('file').setInputFiles({name:'altered.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(damaged))});
      await el('recipe-editor').getByRole('alert').filter({hasText:'package has changed'}).waitFor();
      assert(await el('confirm-import').isHidden());
      await page.keyboard.press('Escape');
      assert.equal((await exportBook()).fingerprint,changed.fingerprint);
      await importBook(packet);
    }else{
      const packet=JSON.parse(await fs.readFile(fixture,'utf8'));
      await importBook(packet);
      const exported=await exportBook();
      assert.equal(exported.fingerprint,packet.fingerprint);
      assert.equal(exported.packageHash,packet.packageHash);
    }
    await filterBlock();
    await hit(el('index'));await hit(el('calc-tab'));
    await el('calc-source').selectOption(source);
    const run=el('calc-run');
    if(stage==='save'){
      await el('calc-recipe').selectOption('fields');
      assert.equal(await el('calc-from').inputValue(),'0');
      assert.equal(await el('calc-end').inputValue(),'170');
      await el('calc-from').fill('170');
      await el('calc-requirements').filter({hasText:'history from Genesis'}).waitFor();
      assert.equal(await el('calc-requirements').getAttribute('data-check'),'missing');
      await hit(run);
      await el('calc-message').filter({hasText:'history from Genesis'}).waitFor();
      assert.equal(await el('calc-grid').locator('tbody tr').count(),0);
      await el('calc-from').fill('0');
      assert.equal(await el('calc-requirements').getAttribute('data-check'),'ready');
      await hit(run);
    }else{
      // Verification is session-local. A new browser must replay before it can show Checked.
      const choice=el('runs').locator('option').filter({hasText:/ · saved$/}).first();
      await choice.waitFor({state:'attached'});await el('runs').selectOption(await choice.getAttribute('value'));
      await hit(run);await el('run-status').filter({hasText:'matched'}).waitFor({timeout:120000});
      assert.match(await el('runs').locator('option:checked').innerText(),/ · checked$/);
    }
    const table=el('calc-table'),gridRows=el('calc-grid').locator('tbody tr');
    await gridRows.first().waitFor({timeout:120000});
    await checkAmounts();
    await table.selectOption('outputs');
    await gridRows.first().filter({hasText:'p2pk'}).waitFor();
    assert.equal(await table.locator('option:checked').textContent(),'Outputs · 173');
    if(stage==='save'){
      await hit(el('run-save'));await el('run-status').filter({hasText:'Saved ·'}).waitFor({timeout:60000});
    }
    await page.keyboard.press('Escape');await el('index-dialog').waitFor({state:'hidden'});
    await expectCell('Blocks',amounts[2],'860,000,000,000',170);
    // Even editing a transitive input must retire the displayed result.
    if(stage==='save'){
      await hit(cell('Blocks',amounts[1],170));
      await expr.fill(amounts[1]+' = height');
      await hit(el('apply'));
      await expectCell('Blocks',amounts[2],'Unknown',170);
    }
    if(stage==='reopen'){
      assert.equal((await api('network')).block_download?.responses||0,net.block_download?.responses||0);
      // Present an earlier, internally valid source package as a saved run.
      // It may be opened for editing, but it cannot authorize any old values.
      const before=await api('table/calculations');
      assert.equal(before.runs.length,1);
      const catalog=structuredClone(before);
      let writes=0;
      await page.route('**/api/v1/table/calculations',route=>{
        if(route.request().method()==='GET')return route.fulfill({json:catalog});
        writes++;return route.abort();
      });
      // Open Calculate before the initial long-run catalogue finishes.
      // The app must still offer the checked source after the tab switch.
      const slowList=async route=>{
        await new Promise(ok=>setTimeout(ok,350));
        await route.continue().catch(()=>{});
      };
      await page.route('**/api/v1/table/segments',slowList);
      for(const [prior,reason] of [
        [require('../testdata/table-legacy-45-fields.json'),'predates function fingerprint checks'],
        [previous.simple,'earlier function library']
      ]){
        const item=catalog.runs[0];
        item.definition.recipe=prior;
        item.definition.name=prior.recipe.name;
        item.id=require('node:crypto').createHash('sha256').update(JSON.stringify(item.definition)).digest('hex');
        await page.reload({waitUntil:'domcontentloaded'});
        await hit(el('index'));await hit(el('calc-tab'));
        await el('calc-source').selectOption(source);
        const old=el('runs').locator('option').filter({hasText:prior.recipe.name}).first();
        await old.waitFor({state:'attached'});await el('runs').selectOption(await old.getAttribute('value'));
        await hit(run);
        await el('calc-message').filter({hasText:reason}).waitFor();
        assert.equal(await gridRows.count(),0);
        assert(await el('run-save').isHidden());
        assert.equal(writes,0);
      }
      assert.deepEqual((await api('table/calculations')).runs,before.runs);
      await page.unroute('**/api/v1/table/segments',slowList);
      await page.unroute('**/api/v1/table/calculations');
      await checkTimeline();
    }
    assert.deepEqual(errors,[]);
    console.log('PASS',width,stage,'65 library formulas and one user formula, 48 shared functions, previous imports, 172 transactions, 173 outputs, 100 BTC in block 170 and 8,600 BTC from Genesis');
  }catch(error){
    await shot('failure').catch(()=>{});
    for(const name of ['library-status','calc-message','status','run-status']){
      const label=await el(name).textContent({timeout:500}).catch(()=>null);
      if(label)console.error(name,label.slice(0,200));
    }
    if(errors.length)console.error(errors.slice(-3));throw error;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
