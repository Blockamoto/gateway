'use strict';
const {chromium}=require('playwright'),assert=require('node:assert/strict'),path=require('node:path');
const [url,stage,size,report]=process.argv.slice(2),width=Number(size);
const expected=Number(process.env.GATEWAY_TRACK_TEST_PID),origin=new URL(url);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&expected>0);
const api=async route=>{
  const res=await fetch(new URL('/api/v1/'+route,origin));
  assert(res.ok,route);return res.json();
};
async function run(){
  assert.equal((await api('runtime/ping')).pid,expected);
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['chrome','msedge'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  const context=await browser.newContext({baseURL:origin.origin,viewport:{width,height:880},
    hasTouch:width<500,isMobile:width<500,serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage(),errors=[];
  page.setDefaultTimeout(12000);
  page.on('pageerror',e=>{errors.push(e.message);console.error(e.stack);});
  page.on('response',async r=>{if(r.status()>=400&&r.url().includes('api/v1/table'))console.log(r.status(),r.url().split('?')[0],(await r.text().catch(()=>'' )).slice(0,140));});
  await context.route('**/*',r=>new URL(r.request().url()).origin===origin.origin?r.continue():r.abort());
  const ws=page.frameLocator('#indexes-module'),el=id=>ws.locator('#'+id);
  const tl=el('index-timeline'),draft=tl.locator('.tf-tracks');
  const track=id=>draft.locator('[data-track-id="'+id+'"]');
  const full=track('source.block'),value=track('outputs.value_sats'),script=track('outputs.script_pubkey');
  const hit=async control=>{
    await control.evaluate(row=>row.scrollIntoView({block:'center',behavior:'instant'}));
    await (width<500?control.tap():control.click());
  };
  const toggle=async id=>{
    const button=draft.locator('[data-track-group="'+id+'"] .tf-branch-toggle').first();
    if(await button.getAttribute('aria-expanded')!=='true')await hit(button);
  };
  const status=()=>draft.evaluate(()=>timeline.tableControls().stats());
  const until=async fn=>{
    for(let n=0;n<130;n++){if(await fn())return;await page.waitForTimeout(150);}
    throw Error('Timed out · '+JSON.stringify(await status()));
  };
  const screenshot=async suffix=>{if(report)await page.screenshot({path:path.join(report,'rc9-'+width+'-'+stage+suffix+'.png')});};
  const arm=async(row,on)=>{
    const key=row.locator('.tf-arm');
    if(await key.getAttribute('aria-pressed')!==String(on))await hit(key);
    await until(async()=>await key.getAttribute('aria-pressed')===String(on));
  };
  const range=async(a,b)=>{
    await hit(el('tf-global-range'));
    await el('tf-track-from').fill(String(a));await el('tf-track-to').fill(String(b));
    await hit(ws.locator('.tf-range-apply'));
  };
  const play=async()=>{
    await hit(tl.locator('.tf-track-start'));
    const box=ws.locator('dialog.tf-track-confirm[open]');await box.waitFor();
    const text=await box.innerText();console.log(text.slice(0,450));
    await screenshot('-review');
    if(['expand','extract','reuse','formula','fresh'].includes(stage))assert(text.includes('3 local'),text);
    const start=box.locator('.tf-confirm-start');assert(await start.isEnabled(),text);
    await hit(start);await box.waitFor({state:'hidden'});
    await until(async()=>['complete','ready','following'].includes((await status()).state));
  };
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    for(const name of ['blocks','transactions','outputs'])await toggle(name);
    await value.waitFor();await full.waitFor();
    assert.equal(await full.count(),1);
    assert.equal(await track('transactions.tx_index').count(),0);
    await track('transactions.offset').waitFor();
    if(stage==='budget'||stage==='unlimit'){
      const check=stage==='unlimit';
      if(check){
        await arm(full,true);await arm(value,true);await range(168,170);
        await hit(tl.locator('.tf-track-start'));
        const box=ws.locator('dialog.tf-track-confirm[open]');
        await box.getByText(/Budget 1 MiB/).first().waitFor();
        assert.match(await box.innerText(),/Very little index space|exceeds the available space/);
        await screenshot('-warning');
        await page.keyboard.press('Escape');
        assert.equal((await api('table/segments')).runs.length,0);
      }
      const settings=await api('settings');
      assert.equal(settings.settings.index_limit_mb,check?1:0);
      assert.equal((await api('setup')).settings.index_limit_mb,check?1:0);
      await page.goto('/?resolve=settings.gateway',{waitUntil:'domcontentloaded'});
      let panel;
      await until(async()=>{
        for(const frame of page.frames())if(await frame.locator('#settings-storage').count()){
          panel=frame;return true;
        }
      });
      await hit(panel.locator('[data-settings-section="storage"]').first());
      const limit=panel.locator('#index-limit');
      assert.equal(await limit.inputValue(),check?'1':'0');
      for(const bad of ['-1','0.5']){
        await limit.fill(bad);assert.equal(await limit.evaluate(c=>c.validity.valid),false);
      }
      await limit.fill(check?'0':'1');
      await screenshot('-settings');
      const applied=page.waitForResponse(r=>r.url().endsWith('/api/v1/settings')&&r.request().method()==='POST');
      await hit(panel.locator('#settings-form button[type="submit"]'));
      const response=await applied;
      assert(response.ok(),(await response.text()).slice(0,140));
      assert.equal((await api('settings')).settings.index_limit_mb,check?0:1);
      const report=await api('table/space');
      assert.equal(report.index_limit_bytes,check?0:1048576);
      if(!check)assert(Number.isSafeInteger(report.managed_bytes));
      assert.equal((await api('settings')).settings.storage_cap_mb,settings.settings.storage_cap_mb);
    }else if(stage==='extract'||stage==='expand'){
      await arm(full,stage==='expand');
      await arm(value,true);await arm(script,true);
      if(stage==='expand'){
        await hit(full.locator('.tf-live'));
        await el('tf-live-keep').fill('8193');await hit(el('tf-live-apply'));
        await hit(full.locator('.tf-live'));assert.equal(await el('tf-live-keep').inputValue(),'8193');
        await el('tf-live-keep').fill('');await hit(el('tf-live-apply'));
        assert(await value.locator('.tf-live').isDisabled());
        assert.equal(await value.locator('.tf-live').getAttribute('aria-pressed'),'true');
        await hit(full.locator('.tf-live'));await hit(el('tf-live-off'));
      }else assert(await value.locator('.tf-live').isEnabled());
      await range(168,170);await play();
      const saved=(await api('table/segments')).runs;
      assert.equal(saved.length,1,JSON.stringify(saved));
      assert.deepEqual(saved[0].fields,['header','outputs.value_sats','outputs.script_pubkey',...(stage==='expand'?['expanded']:[])]);
    }else if(stage==='remove'){
      const old=(await api('table/segments')).runs[0].fields;
      assert(old.includes('outputs.script_pubkey'));
      const remaining=old.filter(k=>k!=='outputs.script_pubkey');
      await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'));
      await arm(script,true);
      await hit(script.locator('.tf-arm'));
      await hit(el('tf-retention-cancel'));
      assert.equal(await script.locator('.tf-arm').getAttribute('aria-pressed'),'true');
      await hit(script.locator('.tf-arm'));
      await hit(el('tf-retention-keep'));
      await until(async()=>await script.locator('.tf-arm').getAttribute('aria-pressed')==='false');
      await arm(script,true);
      await hit(script.locator('.tf-arm'));
      await hit(el('tf-retention-remove'));
      await screenshot('-review');
      await hit(el('tf-retention-remove'));
      await el('tf-retention-dialog').waitFor({state:'hidden'});
      await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'&&JSON.stringify(s.fields)===JSON.stringify(remaining)));
    }else if(stage==='formula'||stage==='reuse'||stage==='fresh'){
      const fresh=stage==='fresh',again=stage==='reuse';
      if(!fresh)await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'));
      const create=async source=>{
        await hit(el('tf-field-menu'));await hit(el('tf-new'));
        await el('tf-scope').selectOption('outputs');
        await el('tf-expression').fill(source);await el('tf-expression').press('Enter');
      };
      await create('Adjusted = value_sats + 20');
      const name=again?'Doubled':'Adjusted';
      if(again)await create('Doubled = Adjusted * 2');
      const row=track('custom:outputs:'+name.toLowerCase());await row.waitFor();
      await arm(row,true);await range(168,170);await play();
      const saved=(await api('table/segments')).runs;
      assert(saved.some(s=>s.fields.length===1&&s.fields[0]==='header'));
      assert(!saved.some(s=>s.fields.includes('transactions')||s.fields.includes('outputs')));
      const results=(await api('table/calculations')).runs;
      const r=results.find(r=>r.definition.recipe.recipe.name===name);
      assert(r,JSON.stringify(results).slice(0,600));
      const {values}=await api('table/calculations?id='+r.id+'&revision='+r.revision);
      const v=values.tables.outputs;
      assert(v.parents.every(p=>!Object.hasOwn(p,'txid')));
      console.log('Values hash',r.values_hash);
      assert.deepEqual(v.fields.output_index,[0,0,0,0,1]);
      assert.equal(String(v.fields[name][0].$integer??v.fields[name][0]),again?'10000000040':'5000000020');
      if(again)assert(!Object.hasOwn(v.fields,'Adjusted'));
      // Independently replay the same archived recipe through the UI. There
      // are no original blocks after the offline step.
      await hit(el('tf-index'));await hit(el('tf-calc-tab'));
      await el('tf-runs').selectOption(r.id);await hit(el('tf-calc-run'));
      await el('tf-run-status').filter({hasText:'Replayed and matched'}).waitFor();
      assert.equal((await api('table/calculations')).runs.find(a=>a.id===r.id).revision,r.revision);
      console.log('Replayed',name,'without replacing the result');
    }else if(stage==='export'){
      const source=(await api('table/segments')).runs.find(s=>s.fields.includes('outputs.value_sats'));
      await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'));
      await hit(el('tf-index'));await hit(el('tf-segment-tab'));
      await el('tf-segment-picker').selectOption(source.id);
      await hit(el('tf-segment-export'));
      const field=id=>el('tf-export-'+id);
      await field('scope').selectOption('outputs');
      await hit(field('all'));await field('format').selectOption('csv');
      await hit(field('preview'));await field('stop').waitFor({state:'hidden'});
      assert(await field('save').isEnabled(),await field('dialog').innerText());
      const data=async id=>{
        const waiting=page.waitForEvent('download');await hit(field(id));const file=await waiting;
        const content=require('node:fs').readFileSync(await file.path());await file.delete();
        return content;
      };
      const csv=await data('save'),meta=JSON.parse(await data('receipt'));
      assert.equal(meta.source_id,source.id);assert.equal(meta.revision,source.revision);
      assert.deepEqual([meta.from,meta.to,meta.row_count],[168,170,5]);
      assert.equal(require('node:crypto').createHash('sha256').update(csv).digest('hex'),meta.sha256);
      assert(csv.toString().includes('5000000000'));
      await field('format').selectOption('json');await hit(field('preview'));await field('stop').waitFor({state:'hidden'});
      const json=JSON.parse(await data('save'));
      assert.deepEqual(json.rows.map(r=>r.height),[168,169,170,170,170]);assert.equal(json.metadata.source_id,source.id);
    }else if(stage==='explorer'){
      const post=async (path,data)=>{
        const res=await fetch(new URL('/api/v1/'+path,origin),{method:'POST',body:JSON.stringify(data),headers:{'Content-Type':'application/json'}});
        const v=await res.json();assert(res.ok,JSON.stringify(v).slice(0,250));return v;
      };
      await arm(track('transactions.txid'),true);await range(168,170);await play();
      const r=(await api('table/segments')).runs.find(s=>s.fields.includes('transactions.txid'));
      const {id,revision}=r;
      const selection={source:{kind:'segments',id,revision},table:'transactions',field:'txid'};
      const info=await post('table/secondary',{...selection,action:'build',manual:true});
      assert.equal(info.indexes[0].state,'ready');
      const block=(await post('navigate',{address:'170.bitcoin'})).resource.block;
      const txid=block.transactions[1].txid;
      const tx=(await post('navigate',{address:txid})).resource.transaction;
      assert.deepEqual([tx.height,tx.tx_index,tx.transaction.txid,tx.lookup.source.id],[170,1,txid,id]);
      assert(tx.transaction_verified);
      await page.goto('/?resolve='+txid,{waitUntil:'domcontentloaded'});
      const detail=ws.locator('[data-explorer-source]').first();
      await detail.waitFor();assert.match(await detail.textContent(),/Table · TX ID/);
      console.log('Lookup',await detail.textContent());
    }else if(stage==='lookups'){
      await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'));
      await hit(el('tf-track-new-index'));
      await el('tf-index-tab-level').selectOption('outputs');
      await el('tf-index-tab-field').selectOption('outputs.value_sats');
      await el('tf-index-tab-name').fill('Output amounts');
      assert.equal(await el('tf-index-tab-automatic').isChecked(),false);
      await hit(el('tf-index-tab-save'));
      await toggle('indexes');
      const row=draft.locator('[data-index-track="outputs.value_sats"]');
      await hit(row.locator('.tf-track-manage'));
      const dialog=el('tf-track-index-dialog');
      const click=text=>hit(dialog.getByRole('button',{name:text,exact:true}).first());
      await dialog.locator('.tf-index-plan').getByText(/Saved keys/).waitFor();
      assert.match(await dialog.locator('.tf-index-plan').textContent(),/168–170/);
      await click('Build locally');
      await dialog.locator('.tf-remove-lookup').waitFor();
      await screenshot('-review');
      await click('Turn on Live');await dialog.waitFor({state:'hidden'});
      await hit(row.locator('.tf-track-manage'));
      await click('Turn off Live');await dialog.waitFor({state:'hidden'});
      await hit(row.locator('.tf-track-manage'));
      await hit(dialog.locator('.tf-remove-lookup').first());await click('Cancel');await hit(dialog.locator('.tf-remove-lookup').first());await click('Remove lookup');
      await dialog.getByText(/Lookup removed/).waitFor();
      await click('Build locally');await dialog.locator('.tf-remove-lookup').waitFor();
      await click('Open in Table');
      await hit(el('tf-index-tab-edit'));await hit(el('tf-index-tab-remove'));await hit(el('tf-index-tab-confirm'));
      await row.waitFor({state:'detached'});
      const saved=draft.locator('[data-stored-lookup="true"]');
      await saved.waitFor();assert.equal(await saved.count(),1);
      await hit(saved.locator('.tf-track-manage'));
      await dialog.getByText(/without an open Table tab/).waitFor();
      await click('Turn on Live');await dialog.waitFor({state:'hidden'});
      await hit(saved.locator('.tf-track-manage'));
      await click('Turn off Live');await dialog.waitFor({state:'hidden'});
      await hit(saved.locator('.tf-track-manage'));await screenshot('-stored');
      await hit(dialog.locator('.tf-remove-lookup').first());await click('Remove lookup');
      await saved.waitFor({state:'detached'});
      console.log('Lookup visibility, policy and removal after closing its tab verified');
      assert((await api('table/segments')).runs.some(s=>s.verified_through===170));
    }else if(stage==='offline'){
      await until(async()=>(await api('table/segments')).runs.some(s=>s.state==='ready'&&s.verified_through===170));
    }
    await screenshot('-timeline');
    assert.deepEqual(errors,[]);
    console.log('PASS',stage,width);
  }catch(e){
    await screenshot('-error');console.log('Sources',JSON.stringify(await api('table/segments')).slice(0,1400));console.log('Status',await status().catch(()=>null));throw e;
  }finally{await browser.close();}
}
run().catch(e=>{console.error(e);process.exitCode=1;});
