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
  const screenshot=async suffix=>{if(report)await page.screenshot({path:path.join(report,'rc10-'+width+'-'+stage+suffix+'.png')});};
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

    const start=box.locator('.tf-confirm-start');assert(await start.isEnabled(),text);
    await hit(start);await box.waitFor({state:'hidden'});
    await until(async()=>['complete','ready','following'].includes((await status()).state),stage==='network-save'?620:130);
  };
  try{
    if(stage.startsWith('flat'))await page.addInitScript(()=>{
      localStorage.setItem('gateway.table.track-disclosure.v1',
        JSON.stringify(['blocks','headers','source.header','transactions','inputs','outputs','witnesses','script']));
    });
    if(stage==='setup'){
      await page.goto('/?setup=1',{waitUntil:'domcontentloaded'});
      await page.getByText(/RC10 starts fresh/).first().waitFor({state:'visible'});
      await screenshot('-first');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    await toggle('blocks');
    const names=['transactions','inputs','outputs','spenders'].map(k=>'locators.'+k);
    const ids=()=>draft.locator('[data-track-id]').evaluateAll(ns=>ns.map(n=>n.dataset.trackId));
    const base=['source.block','source.header',...names];
    await screenshot('-start');
    assert.equal(await track('transactions.offset').count(),0);
    for(const name of names)await track(name).waitFor({state:'visible'});
    if(stage.startsWith('flat')){
      const chooser=el('tf-field-chooser');
      const header=track('source.header');
      const field=async id=>{
        await hit(el('tf-field-menu'));
        await chooser.getByRole('searchbox').fill(id.split('.')[1]);
        const action=chooser.locator('[data-track-field="'+id+'"]');
        await action.waitFor();
        return action;
      };
      const check=async()=>{
        for(const id of ['headers','transactions','inputs','outputs','witnesses','script']){
          assert.equal(await draft.locator('[data-track-group="'+id+'"], [data-track-children="'+id+'"]').count(),0,id);
        }
        assert.equal(await header.locator('.tf-branch-toggle,[aria-expanded]').count(),0);
        await header.locator('.tf-headers-view').waitFor();
        await until(async()=>(await header.locator('.tf-headers-view').getAttribute('title')).includes('Verified through block 170'));
        assert.equal(await header.locator('canvas').count(),1);
      };
      await check();
      if(stage==='flat-reopen'){
        await value.waitFor();
        assert.deepEqual(await ids(),[...base,'outputs.value_sats']);
        assert.equal(await (await field('outputs.value_sats')).innerText(),'View track');
        await page.keyboard.press('Escape');
        await until(async()=>await value.getAttribute('data-state')==='ready');
        await screenshot('-saved');
      }else{
        assert.deepEqual(await ids(),base);
        await hit(el('tf-field-menu'));
        assert.equal(await chooser.locator('details[data-group="headers"] input[data-field]').count(),6);
        assert.equal(await chooser.locator('details[data-group="headers"] [data-track-field]').count(),0);
        await hit(chooser.getByRole('button',{name:'Show all Bitcoin columns'}));
        assert.deepEqual(await ids(),base);
        await hit(chooser.getByRole('button',{name:'Restore defaults'}));
        await hit(chooser.getByRole('button',{name:'Close',exact:true}));
        const add=await field('outputs.value_sats');
        assert.equal(await add.innerText(),'Add track');
        await screenshot('-field');
        await hit(add);await value.waitFor();
        assert.deepEqual(await ids(),[...base,'outputs.value_sats']);
        assert.equal(await value.locator('.tf-arm').getAttribute('aria-pressed'),'false');
        const hide=await field('outputs.value_sats');
        assert.equal(await hide.innerText(),'Hide track');
        await hit(hide);
        assert.deepEqual(await ids(),base);
        await hit(await field('outputs.value_sats'));
        await arm(value,true);
        const active=await field('outputs.value_sats');
        assert.equal(await active.innerText(),'View track');
        const show=chooser.locator('input[data-field="outputs.value_sats"]');
        assert(await show.isChecked());
        await hit(show);assert(!await show.isChecked());
        await hit(active);
        assert.equal(await value.locator('.tf-arm').getAttribute('aria-pressed'),'true');
        assert.equal((await status()).armed,1);
        await range(168,170);await play();
        await until(async()=>await value.getAttribute('data-state')==='ready');
        assert.deepEqual(await ids(),[...base,'outputs.value_sats']);
        await screenshot('-extraction');
      }
      await check();assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    const dialog=el('tf-locator-dialog');
    if(stage==='settings'){
      await page.goto('/?resolve=settings.gateway',{waitUntil:'domcontentloaded'});
      let panel;
      await until(async()=>{
        for(const frame of page.frames())if(await frame.locator('#settings-storage').count()){panel=frame;return true;}
      });
      await hit(panel.locator('[data-settings-section="storage"]').first());
      await panel.locator('#data-folder').waitFor({state:'visible'});
      const info=await api('setup');
      await until(async()=>await panel.locator('#data-folder').inputValue()===info.data_directory);
      assert.equal(await panel.locator('#recipe-folder').inputValue(),info.index_directory);
      assert.equal(await panel.locator('#archive-dir').inputValue(),'');
      assert((await panel.locator('#archive-dir').getAttribute('placeholder')).endsWith('archive'));
      assert(await panel.locator('#data-folder').evaluate(el=>el.readOnly));
      assert.equal(await panel.locator('#settings-index-location details').count(),0);
      await screenshot('-folders');
      await page.goto('/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});
      const header=ws.locator('[data-index-progress="headers"]');
      await header.waitFor({state:'visible'});
      await until(async()=>(await header.innerText()).includes('100%'));
      assert.equal(await ws.locator('[data-index-progress="block-height"]').count(),0);
      await screenshot('-overview');
      const card=ws.locator('[data-index-progress="locators.outputs"]');
      await card.waitFor({state:'visible'});
      await until(async()=>await card.locator('[data-progress-known="true"]').count()>0);
      assert.equal(await ws.locator('[data-index-progress^="locators."]').count(),4);
      await hit(card.locator('[data-index-inspect]'));
      await dialog.waitFor();
      assert.equal(await el('tf-locator-kind').inputValue(),'output');
      await page.keyboard.press('Escape');
      await dialog.waitFor({state:'hidden'});
      await hit(header.locator('[data-index-inspect]'));
      await page.waitForTimeout(450);
      await screenshot('-inspector');
      assert.deepEqual(errors,[]);
      console.log('PASS',width,stage);return;
    }
    if(stage==='just-output'){
      await arm(track('locators.outputs'),true);
      await range(170,170);
      await play();
    }
    if(stage==='locators'||stage==='sparse'||stage==='trace'){
      if(stage==='locators'||stage==='trace')await arm(full,true);
      for(const name of names)await arm(track(name),true);
      await range(stage==='trace'?0:168,170);
      await screenshot('-plan');await play();
    }
    const info=await api('table/locators');console.log('saved',JSON.stringify(info).slice(0,510));
    // Retaining full payloads includes the count but never implies an extraction.
    assert.deepEqual(await ids(),base);
    await screenshot('-tracks');
    await hit(track('locators.outputs').locator('.tf-track-name'));
    await dialog.waitFor();
    await el('tf-locator-kind').selectOption('amount');
    for(const [k,v] of Object.entries({height:170,tx:1,child:1}))await el('tf-locator-'+k).fill(String(v));
    await hit(dialog.getByRole('button',{name:'Look up'}));
    await dialog.locator('.tf-locator-result').getByText(stage==='offline'?/Fetch block/:/4,000,000,000 sats/).first().waitFor();
    assert.equal(info.stride,3);
    assert.deepEqual(info.tracks.map(s=>s.state),names.map(key=>stage==='just-output'&&key!=='locators.outputs'?'empty':'ready'));
    if(stage==='just-output'){
      assert.equal(await dialog.getByRole('button',{name:'Find spending input'}).count(),0);
      assert((await dialog.locator('.tf-locator-result').innerText()).includes('Finding the spending input requires TXO Spender Index'));
    }
    if(stage==='trace'){
      const go=async name=>hit(dialog.getByRole('button',{name,exact:true}));
      const has=text=>dialog.getByText(text).first().waitFor();
      await go('Verify full block');await has(/Checked the full block/);
      await go('Find spending input');await has(/spend status is unknown/);
      await el('tf-locator-kind').selectOption('input');
      await el('tf-locator-height').fill('170');await el('tf-locator-tx').fill('1');await el('tf-locator-child').fill('0');
      await go('Look up');await has('Previous TXID');
      await go('Find previous transaction');await has(/Block 9 · TX 0/);
      await go('Read previous output 0');await has(/5,000,000,000 sats/);
      await go('Find spending input');await has(/Block 170 · TX 1 · input 0/);
      await screenshot('-trace');
      await go('Read spending input');await has('Previous TXID');await go('Verify full block');
      await has(/Checked the full block/);
    }
    await screenshot('-amount');
    await page.keyboard.press('Escape');
    await dialog.waitFor({state:'hidden'});
    assert.deepEqual(errors,[]);
    console.log('PASS',width,stage);
  }catch(e){
    await screenshot('-failure');
    console.error('UI text', (await ws.locator('body').innerText({timeout:1200}).catch(()=>'')).slice(0,900));throw e;
  }finally{await browser.close();}
}
run().catch(e=>{console.error(e);process.exitCode=1;});
