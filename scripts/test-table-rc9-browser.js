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
    if(stage==='extract'||stage==='expand'){
      await arm(full,stage==='expand');
      await arm(value,true);await arm(script,true);
      if(stage==='expand'){
        await hit(full.locator('.tf-live'));await hit(el('tf-live-apply'));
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
      await click('Build locally');
      await dialog.locator('.tf-remove-lookup').waitFor();
      await screenshot('-review');
      await click('Turn on Live');await dialog.waitFor({state:'hidden'});
      await hit(row.locator('.tf-track-manage'));
      await click('Turn off Live');await dialog.waitFor({state:'hidden'});
      await hit(row.locator('.tf-track-manage'));
      await hit(dialog.locator('.tf-remove-lookup').first());await click('Cancel');await hit(dialog.locator('.tf-remove-lookup').first());await click('Remove lookup');
      await dialog.getByText(/Lookup removed/).waitFor();
      await click('Close');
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
