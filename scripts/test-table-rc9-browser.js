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
  const until=async (fn,steps=130)=>{
    for(let n=0;n<steps;n++){if(await fn())return;await page.waitForTimeout(150);}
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
    await until(async()=>['complete','ready','following'].includes((await status()).state),stage==='network-save'?620:130);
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
    }else if(stage==='rolling'||stage==='network-save'||stage==='network-reopen'){
      const connected=stage!=='rolling',before=await api('network');
      const top=connected?before.headers.header_height:168;
      if(connected){
        assert(before.enabled&&before.connected>0&&top>170);
        await page.route('**/api/v1/table/field-run',r=>{
          const req=r.request();
          if(req.method()!=='POST')return r.continue();
          const q=req.postDataJSON();
          if(q.action!=='start')return r.continue();
          // The peer test is bounded to the two most recent heights.
          if(q.raw||q.tracks.length!==3||!q.tracks.every(t=>t.keep===2&&t.from>=top-1&&t.to-t.from<=1)){
            errors.push('unexpected peer request');return r.abort();
          }
          return r.continue();
        });
      }
      if(stage!=='network-reopen'){
        await hit(el('tf-index-add-tab'));
        await el('tf-index-tab-level').selectOption('outputs');
        await el('tf-index-tab-field').selectOption('outputs.value_sats');
        await el('tf-index-tab-name').fill('Rolling amounts');
        await el('tf-index-tab-automatic').check();await hit(el('tf-index-tab-save'));
        await ws.locator('[role=tab][aria-selected=true][data-index-id="outputs.value_sats"]').waitFor();
        await hit(el('tf-index-main'));
        await arm(full,true);await arm(value,true);await arm(script,true);
        await hit(full.locator('.tf-live'));await el('tf-live-keep').fill('2');await hit(el('tf-live-apply'));
        assert(await value.locator('.tf-live').isDisabled());
        await play();
      }else{
        await until(async()=>{
          const view=await api('table/field-run');
          assert.notEqual(view.state,'error',view.message);
          return view.state==='following'&&view.tracks.every(r=>r.through>=top);
        },600);
      }
      const stored=await api('table/live');
      assert.equal(stored.sources.length,1,JSON.stringify(stored.sources));
      const current=stored.sources[0];
      assert.deepEqual([current.keep,current.to-current.from],[2,1]);
      assert(current.to>=top&&current.verified_through===current.to,JSON.stringify(current));
      assert.deepEqual(current.fields,['header','block','outputs.value_sats','outputs.script_pubkey']);
      if(connected){
        for(const n of [current.from,current.to]){
          const params=new URLSearchParams({id:current.id,revision:current.revision,height:n,scope:'block',offset:0,limit:1});
          const saved=(await api('table/segments?'+params)).rows[0];
          const raw=Buffer.from(saved.block_hex,'hex');
          const sha=bytes=>require('node:crypto').createHash('sha256').update(bytes).digest();
          const h=sha(sha(raw.subarray(0,80))).reverse().toString('hex');
          assert.equal(h,n===current.to?current.to_hash:current.from_hash);
          params.set('scope','outputs');
          const output=(await api('table/segments?'+params)).rows[0];
          assert.equal(output.block_hash,h);assert.equal(output.output_index,0);assert.equal(output.tx_index,0);
          assert(output.value_sats!=null&&output.script_pubkey!=null);
          console.log('Reopened verified block',n,h,raw.length,'bytes');
        }
        const after=await api('network');
        const downloads=(after.block_download?.responses||0)-(before.block_download?.responses||0);
        if(stage==='network-save')assert(downloads>=2);
        else if(current.to===top)assert.equal(downloads,0);
        console.log('Peer block responses',downloads);
      }
      assert.equal((await api('table/lookups')).rows[0].index.state,'ready');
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
    }else if(stage==='switch'){
      const control=full.locator('.tf-arm'),modal=el('tf-retention-dialog');
      const present=async()=>await control.getAttribute('aria-pressed')==='true';
      const saved=async()=>(await api('table/segments')).runs;
      await until(async()=>(await saved()).some(s=>s.state==='ready'&&s.fields.includes('expanded')));
      await arm(full,true);await arm(value,true);await arm(script,true);
      const first=(await saved())[0];
      await hit(control);await hit(el('tf-retention-cancel'));
      assert(await present());assert.equal((await saved())[0].revision,first.revision);
      await hit(control);await hit(el('tf-retention-keep'));
      await until(async()=>!await present());
      assert.equal((await saved())[0].revision,first.revision);
      for(const row of [value,script]){
        assert.equal(await row.locator('.tf-arm').getAttribute('aria-pressed'),'true');
        assert(await row.locator('.tf-live').isEnabled());
      }
      await arm(full,true);await hit(control);await hit(el('tf-retention-remove'));
      await screenshot('-review');
      assert.match(await modal.innerText(),/Remove full blocks/);
      await hit(el('tf-retention-remove'));await modal.waitFor({state:'hidden'});
      await until(async()=>!await present()&&(await saved()).some(r=>r.state==='ready'&&!r.fields.includes('expanded')));
      const remain=await saved();
      assert.equal(remain.length,1);
      assert.deepEqual(remain[0].fields,['header','outputs.value_sats','outputs.script_pubkey']);
      const params=new URLSearchParams({id:remain[0].id,revision:remain[0].revision,height:170,scope:'outputs',limit:3});
      const rows=(await api('table/segments?'+params)).rows;
      assert.deepEqual(rows.map(r=>Number(r.value_sats)),[5000000000,1000000000,4000000000]);
      assert(rows.every(r=>r.script_pubkey));
      console.log('PASS disarm Blocks, cancel, keep, remove and retain output values and scripts');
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
