'use strict';
// Run with test-table-continuous-restart.py. All writes are restricted to
// disposable loopback profiles, on the same server as the compiled UI.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const base=new URL(process.argv[2]);
const [flag,phase,w]=process.argv.slice(3),width=Number(w);
assert(base.protocol==='http:'&&base.hostname==='127.0.0.1'&&base.port&&flag==='--temporary-profile');
assert(['save','resume'].includes(phase)&&[1360,390].includes(width));
const restoring=phase==='resume';
async function check(browser){
  const context=await browser.newContext({baseURL:base.origin,viewport:{width,height:840},serviceWorkers:'block',
    reducedMotion:'reduce',hasTouch:width<500,isMobile:width<500});
  const page=await context.newPage(),errors=[],scans=[],writes=[];
  const ws=page.frameLocator('#indexes-module'),el=name=>ws.locator('#tf-'+name);
  page.on('pageerror',error=>errors.push(error.message));
  page.setDefaultTimeout(14000);
  const get=async key=>{
    const response=await context.request.get('/api/v1/table/'+key);
    assert(response.ok(),key+' HTTP '+response.status());
    return response.json();
  };
  const press=async key=>width<500?el(key).tap():el(key).click();
  let hold=false,release,arrived,replayPage;
  const cursors=[];
  const grid=el('calc-grid').locator('tbody tr');
  const matched=el('run-status').filter({hasText:'Replayed and matched'});
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==base.origin)return route.abort();
    // Observe the real first-page revision check before allowing it through.
    // The saved values have already matched, but the grid is still pending.
    if(replayPage&&req.method()==='GET'&&url.pathname==='/api/v1/table/segments'&&
        !url.searchParams.has('scope')&&url.searchParams.get('id')===replayPage.id&&
        url.searchParams.get('revision')===replayPage.revision&&await matched.isVisible()){
      replayPage.pending={visible:await el('calc-run').isVisible(),disabled:await el('calc-run').isDisabled(),
        rows:await grid.count(),requirementsHidden:await el('calc-requirements').isHidden()};
    }
    if(req.method()==='POST'){
      if(!/^\/api\/v1\/table\/(checkpoints|calculations|segments)$/.test(url.pathname))return route.abort();
      writes.push(url.pathname.split('/').at(-1));
    }
    if(url.searchParams.get('scope')==='scan'){
      scans.push(url.searchParams);
      if(hold){hold=false;await new Promise(resolve=>{release=resolve;arrived();});}
    }
    if(url.searchParams.get('scope')==='find'){
      cursors.push(Number(url.searchParams.get('cursor')));
      url.searchParams.set('limit','1');
      return route.continue({url:url.href}).catch(()=>{});
    }
    await route.continue().catch(()=>{});
  });
  const fit=()=>el('index-dialog').evaluate(d=>d.scrollWidth<=d.clientWidth+1&&d.getBoundingClientRect().right<=innerWidth+1);
  const checkpoint=text=>el('checkpoint-status').filter({hasText:text}).waitFor();
  const run=async (action='calc-run')=>{
    await press(action);
    // Visibility means the worker finished. The first page can still be
    // checking its source revision, during which the controls stay disabled.
    await ws.locator('#tf-calc-run:enabled').waitFor({state:'visible',timeout:80000});
  };
  const tableCount=async (table,count)=>{
    await el('calc-table').waitFor();
    const text=await el('calc-table').locator('option[value="'+table+'"]').textContent();
    assert.equal(text.split(' · ').at(-1),String(count));
    assert(await fit(),'Index menu overflows at '+width);
  };
  try{
    const runs=(await get('segments')).runs;
    const source=runs.find(r=>r.from===0&&r.to===170),short=runs.find(r=>r.from===9);
    assert.equal(source.state,restoring?'resume':'ready');
    assert.equal(source.segments,3);
    assert.equal((await get('bitcoin-fields')).state,'empty');
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    if(!restoring){
      await press('field-menu');await press('new');
      await el('scope').selectOption('blocks');
      await el('expression').fill('Origin = [block.0.tx.0.output.0.value_sats] + height');
      await el('expression').press('Enter');
      await ws.locator('th[data-formula="Origin"]').first().waitFor({state:'attached'});
    }
    await press('index');
    await press('segment-tab');
    await ws.locator('#tf-segment-refresh:enabled').waitFor();
    await el('segment-picker').selectOption(source.id);
    if(restoring){
      assert(await el('segment-calculate').isHidden(),'A cold source cannot be used until checked');
      await press('segment-start');
      await ws.locator('#tf-segment-page[data-state=ready]').waitFor();
    }
    // Verify both directions in a freshly saved and in a cold, rechecked
    // three-chunk run. No original block file exists during the second run.
    const search=async (term,status)=>{
      cursors.length=0;
      await el('segment-query').fill(term);
      await press('segment-search');
      await ws.locator('#tf-segment-matches[data-state="'+status+'"]').waitFor();
      assert.deepEqual(cursors,[0,1,2]);
      assert(await fit(),'Find must fit in the Index dialog.');
    };
    await search('170.1.0','spent');
    const savedRow=el('segment-grid').locator('tbody tr');
    assert.equal(await savedRow.count(),2);
    const found=await el('segment-grid').evaluate(t=>Array.from(t.tBodies[0].rows,
      row=>Object.fromEntries([...t.tHead.rows[0].cells].map(c=>[c.textContent,row.cells[c.cellIndex].textContent]))));
    assert.deepEqual(found.map(r=>[r.Role,r.Block]),[['Output','9'],['Spend','170']]);
    assert.equal(found[0].Sats,'5,000,000,000');
    if(!restoring){
      // Selecting a search result opens just its ancestors, including index 0.
      for(const [i,height,tx,side] of [[0,9,0,'Outputs'],[1,170,1,'Inputs']]){
        const link=savedRow.nth(i).getByRole('button',{name:'Show this position in Table',exact:true});
        if(width<500)await link.tap();else await link.click();
        const detail=(root,name,pos)=>root.getByRole('table',{name,exact:true})
          .locator(':scope > tbody > tr[data-position="'+pos+'"] + tr.sheet-extra');
        const block=detail(ws,'Blocks',height);
        const transaction=detail(block,'Transactions',tx);
        await transaction.getByRole('table',{name:side,exact:true})
          .locator(':scope > tbody > tr[data-position="0"][aria-current="true"]').waitFor();
        assert.equal(await block.locator('details[data-branch="headers"][open]').count(),0);
        assert.deepEqual(await transaction.locator('details.sheet-branch[open]').evaluateAll(nodes=>nodes.map(n=>n.dataset.branch)),[side.toLowerCase()]);
        await press('index');
        await press('segment-tab');
        await ws.locator('#tf-segment-refresh:enabled').waitFor();
        await el('segment-picker').selectOption(source.id);
        await search('170.1.0','spent');
      }
    }
    await search(found[0]['TX ID']+':0','spent');
    assert.equal(await savedRow.count(),2);
    await search(found[0]['TX ID'],'found');
    assert.equal(await savedRow.count(),1);
    await search('0'.repeat(64),'empty');
    assert.equal(await savedRow.count(),0);
    await press('segment-calculate');
    assert.equal(await el('calc-source').inputValue(),source.id);
    assert.equal(await el('calc-end').inputValue(),'170');
    if(!restoring){
      await run();
      await grid.nth(9).waitFor();
      assert.equal(await grid.nth(9).locator('td').last().innerText(),'5,000,000,009');
      assert.deepEqual(scans.map(q=>q.get('height')),['0','0','64','128']);
      assert.equal(writes.length,0);
      // A later calculation window still reads the fixed Genesis anchor.
      scans.length=0;
      await el('calc-from').fill('168');
      await run();
      await tableCount('blocks',3);
      assert.equal(await grid.first().locator('td').last().innerText(),'5,000,000,168');
      assert.deepEqual(scans.map(q=>q.get('height')),['0','168']);
      await el('calc-source').selectOption(short.id);
      assert.equal(await el('calc-from').inputValue(),'9');
      await el('calc-recipe').selectOption('state-utxo');
      assert(await el('calc-from').isHidden());
      await el('calc-requirements').filter({hasText:'Start at block 0'}).waitFor();
      await run();
      await el('calc-message').filter({hasText:'requires history from Genesis'}).waitFor();
      assert(await el('run-save').isHidden());
      await el('calc-source').selectOption(source.id);
      await checkpoint('Pause at a complete block');
      // Hold the first real batch in transit, then pause on its first complete
      // block. This avoids racing fast machines or manufacturing any data.
      hold=true;
      const requested=new Promise(resolve=>{arrived=resolve;});
      await press('calc-run');
      await el('checkpoint-pause').waitFor();
      let timer;
      try{await Promise.race([requested,new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('No scan request arrived')),12000);})]);}
      finally{clearTimeout(timer);}
      await press('checkpoint-pause');
      assert(release,'First request has not arrived');
      release();release=null;
      await checkpoint('Restart point at block 0.');
      assert(await el('run-save').isHidden());
      await el('calc-end').fill('169');
      await run('checkpoint-resume');
      await tableCount('live',169);
      await press('checkpoint-save');
      await checkpoint('Restart point at block 169.');
      assert.deepEqual(writes,['checkpoints','checkpoints']);
      // A different recipe must not inherit this checkpoint.
      await el('calc-recipe').selectOption('state-address');
      await checkpoint('Pause at a complete block');
      assert(await el('checkpoint-resume').isHidden());
      if(process.argv.includes('--headers')){
        const headers=runs.find(r=>r.from===0&&r.to===599);
        await el('calc-source').selectOption(headers.id);
        await el('calc-recipe').selectOption('fields');
        await run();
        await el('calc-message').filter({hasText:'Fixed reference requires'}).waitFor();
        await el('index-dialog').locator('.tf-close').click();
        await ws.locator('th[data-formula="Origin"]').first().click();
        await el('expression').fill('Origin = height + 1');
        await el('expression').press('Enter');
        await press('index');await press('calc-tab');
        await el('calc-source').selectOption(headers.id);
        scans.length=0;
        await run();
        await tableCount('blocks',600);
        assert.deepEqual(scans.map(q=>q.get('height')),['0','512']);
      }
    }else{
      await el('calc-recipe').selectOption('state-utxo');
      await checkpoint('Restart point at block 169.');
      await run('checkpoint-resume');
      await tableCount('live',171);
      await tableCount('spends',1);
      assert.deepEqual(scans.map(q=>q.get('height')),['169','170']);
      await el('calc-table').selectOption('spends');
      await grid.filter({hasText:'5,000,000,000'}).first().waitFor();
      const spend=await el('calc-grid').evaluate(t=>Object.fromEntries([...t.tHead.rows[0].cells].map(c=>[c.textContent,t.tBodies[0].rows[0].cells[c.cellIndex].textContent])));
      assert.equal(spend.height,'170');assert.equal(spend['funding height'],'9');
      assert(await el('run-save').isHidden(),'Restored state needs a fresh replay before persistence');
      assert(await el('calc-export-rows').isHidden(),'A restart checksum cannot establish valid balances');
      assert.equal(await el('calc-run').textContent(),'Verify from Genesis');
      scans.length=0;
      await run();
      await ws.locator('.tf-calc-report').filter({hasText:'Verified from Genesis through block 170'}).waitFor();
      assert.deepEqual(scans.map(q=>q.get('height')),['0','64','128']);
      assert(await el('calc-export-rows').isVisible());
      await press('run-save');
      await el('run-status').filter({hasText:'Saved ·'}).waitFor();
      const saved=(await get('calculations')).runs;
      assert.equal(saved.length,1);
      assert.equal(saved[0].source_id,source.id);
      assert.equal(saved[0].source_revision,source.revision);
      await page.reload({waitUntil:'domcontentloaded'});
      await press('index');await press('calc-tab');
      await el('runs').selectOption(saved[0].id);
      assert.equal(await el('calc-source').inputValue(),source.id);
      scans.length=0;
      await run();
      await matched.waitFor();
      assert.deepEqual(scans.map(q=>q.get('height')),['0','64','128']);
      assert.deepEqual(writes,['segments','segments','segments','calculations']);

      // Only the verified segment files remain. Use an actual editor copy and
      // a user-written prefix over the same source rows. Then replay both.
      await el('index-dialog').locator('.tf-close').click();
      await press('functions');
      await el('function-list').selectOption('builtin:SUM_BEFORE');
      await press('copy-function');
      await el('function-description').fill('Satoshis in preceding outputs.');
      await press('save-function');
      await el('function-editor').waitFor({state:'hidden'});
      await press('functions');
      await el('definition').fill('function EARLIER(n) { "use prefix"; return this.position === 0n ? 0n : this.previous + 1n; }');
      await press('save-function');
      await el('function-editor').waitFor({state:'hidden'});
      for(const formula of ['Earlier sats = MY_SUM_BEFORE(value_sats)','Earlier count = EARLIER(value_sats)']){
        await press('field-menu');await press('new');
        await el('scope').selectOption('outputs');
        await el('expression').fill(formula);
        await el('expression').press('Enter');
        await el('status').filter({hasText:/Outputs/}).waitFor({state:'attached'});
      }
      await press('index');await press('segment-tab');
      await el('segment-picker').selectOption(source.id);
      await press('segment-calculate');
      await el('calc-recipe').selectOption('fields');
      await el('calc-from').fill('170');
      await run();
      await tableCount('outputs',3);
      const prior=()=>grid.evaluateAll(rows=>rows.map(r=>[...r.cells].slice(-2).map(c=>c.textContent)));
      assert.deepEqual(await prior(),[['0','0'],['0','0'],['1,000,000,000','1']]);
      await press('run-save');
      await el('run-status').filter({hasText:'Saved ·'}).waitFor();
      const copyRun=(await get('calculations')).runs.find(r=>r.id!==saved[0].id);
      assert(copyRun);
      await page.reload({waitUntil:'domcontentloaded'});
      await press('index');await press('calc-tab');
      await el('runs').selectOption(copyRun.id);
      replayPage={id:source.id,revision:source.revision};
      await run();
      await matched.waitFor();
      assert.deepEqual(replayPage.pending,{visible:true,disabled:true,rows:0,requirementsHidden:true});
      assert.deepEqual(await prior(),[['0','0'],['0','0'],['1,000,000,000','1']]);
    }
    assert.deepEqual(errors,[]);
    console.log('PASS',width,phase,'3 real chunks, sources, state, saved progress and verified block positions');
  }catch(e){
    console.error({phase,width,errors,writes,scans:scans.map(q=>q.get('height'))});
    for(const id of ['calc-message','checkpoint-status','run-status','calc-requirements','segment-status','segment-matches']){
      if(await el(id).isVisible().catch(()=>false))console.error(id,await el(id).textContent({timeout:400}).catch(()=>null));
    }
    throw e;
  }finally{if(release)release();await context.close();}
}
(async()=>{
  const browser=await chromium.launch({headless:true,executablePath:process.env.GATEWAY_TEST_BROWSER||undefined});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
