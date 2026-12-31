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
  const screenshot=async suffix=>{if(report)await page.screenshot({path:path.join(report,(process.env.GATEWAY_TEST_EDITION||'rc12')+'-'+width+'-'+stage+suffix+'.png')});};
  const arm=async(row,on)=>{
    const key=row.locator('.tf-arm');
    if(await key.getAttribute('aria-pressed')!==String(on)){
      await hit(key);
      if(on&&await el('tf-history-dialog').isVisible()){
        await el('tf-history-prune').waitFor();
        const single=ws.locator('#tf-history-dialog button').filter({hasText:'Arm just this field'});
        await hit(await single.isVisible()?single:ws.locator('#tf-history-dialog button').filter({hasText:'Arm all Transactions tracks'}));
        await el('tf-history-dialog').waitFor({state:'hidden'});
      }
    }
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
    if(stage==='raw'){
      assert.match(text,/Local data only while offline/);
      assert.match(text,/Enable outbound networking in Settings/);
      assert.doesNotMatch(text,/may need download/);
    }
    if(stage==='transactions'){
      assert.equal(await box.locator('.tf-review-fields li').count(),3);
      assert.deepEqual(await box.locator('.tf-review-fields li > span').allTextContents(),
        ['Transactions / Spends','Transactions / Value','Transactions / Locking Script']);
      assert.doesNotMatch(text,/Transaction Locators include/);
      assert.match(text,/8 bytes per value/);
      assert.match(text,/raw locking scripts/);
      assert.equal(await el('tf-coin-settings').count(),0);
    }
    await screenshot('-review');

    const start=box.locator('.tf-confirm-start');assert(await start.isEnabled(),text);
    await hit(start);await box.waitFor({state:'hidden'});
    await until(async()=>['complete','ready','following'].includes((await status()).state),stage==='network-save'?620:130);
  };
  try{
    let releaseRetention;
    if(stage==='pending-coins'){
      const gate=new Promise(resolve=>{releaseRetention=resolve;});
      await page.route('**/api/v1/table/utxo*',async r=>{
        if(r.request().method()==='GET')await gate;
        await r.continue();
      });
    }
    if(stage==='header-move')await page.addInitScript(()=>{
      // Order saved by a version in which Block Headers was pinned.
      const key='gateway.table.track-order.v1';
      if(localStorage.getItem(key)==null)localStorage.setItem(key,JSON.stringify([['sources',
        ['source.block','locators.transactions','locators.inputs','locators.outputs','locators.spenders','state.utxo']]]));
    });
    if(stage==='transactions-layout')await page.addInitScript(()=>{
      const key='gateway.table.track-order.v1';
      if(localStorage.getItem(key)!=null)return;
      localStorage.setItem('gateway.table.track-disclosure.v1',JSON.stringify(['blocks']));
      localStorage.setItem(key,JSON.stringify([
        ['sources',['source.header','source.block','locators.transactions','locators.inputs',
          'locators.outputs','locators.spenders','state.utxo']],
        ['blocks',['outputs.value_sats','outputs.script_pubkey']]
      ]));
    });
    if(stage.startsWith('flat'))await page.addInitScript(()=>{
      localStorage.setItem('gateway.table.track-disclosure.v1',
        JSON.stringify(['blocks','headers','source.header','transactions','inputs','outputs','witnesses','script']));
    });
    if(stage==='setup'){
      await page.goto('/?setup=1',{waitUntil:'domcontentloaded'});
      await page.getByText(/RC1[23] starts fresh/).first().waitFor({state:'visible'});
      await screenshot('-first');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    await toggle('blocks');
    const names=['transactions','inputs','outputs','spenders'].map(k=>'locators.'+k);
    const ids=()=>draft.locator('[data-track-id]').evaluateAll(ns=>ns.map(n=>n.dataset.trackId));
    const history=['outputs.value_sats','outputs.script_pubkey'];
    const transactionIds=['locators.spenders',...history];
    const transactions=draft.locator('[data-track-group="transactions"]');
    const current=track('state.utxo'),base=['source.header','source.block',...names,...history];
    assert.equal(await current.count(),0,'Chain State must be derived, never armed as another source');
    const blocks=draft.locator('[data-track-group="blocks"]');
    const disclosure=blocks.locator('.tf-branch-toggle');
    const rawArm=full.locator('.tf-arm'),rawLive=full.locator('.tf-live'),rawRange=full.locator('.tf-range');
    const checkGroup=async()=>{
      assert.equal(await blocks.count(),1);
      assert.equal(await blocks.getAttribute('data-track-id'),null);
      assert.equal(await blocks.getAttribute('data-armed'),null);
      assert.equal(await blocks.locator('.tf-arm,.tf-live').count(),2);
      assert.equal(await blocks.locator('.tf-range,.tf-branch-actions').count(),0);
      assert.equal(await blocks.locator('canvas').count(),1);
      assert.equal(await full.count(),1);
      assert.equal(await full.getAttribute('data-source-field'),'block');
      assert.equal(await full.getAttribute('data-storage'),'blocks');
      assert.equal(await full.locator('.tf-track-name').textContent(),'Raw Blocks');
      assert.equal(await track('source.header').locator('.tf-track-name').textContent(),'Block Headers');
      assert.equal(await full.evaluate(el=>el.parentElement.dataset.trackChildren),'blocks');
      assert.equal(await full.locator('canvas').count(),1);
      assert.equal(await rawArm.getAttribute('aria-label'),'Arm Raw Blocks');
      assert.equal(await rawLive.getAttribute('aria-label'),'Live Raw Blocks');
      assert.match(await rawRange.getAttribute('aria-label'),/^Range for Raw Blocks/);
    };
    await checkGroup();
    await screenshot('-start');
    if(stage==='from-sources'||stage==='from-sources-reopen'){
      const dig=el('tf-index-recipes'),x=name=>el('tf-recipe-'+name),msg=dig.locator('.ir-status');
      const custom=[
        ['transactions',names[0],'Transactions by ID',{start:'header_bytes + COMPACT_SIZE_LEN(transaction_count) + prior_transactions_bytes',key:'txid'}],
        ['inputs',names[1],'Input positions',{start:'transaction_start + 4 + 2 * has_witness + COMPACT_SIZE_LEN(input_count) + prior_inputs_bytes'}],
        ['outputs',names[2],'Output positions',{start:'transaction_start + PREFIX(has_witness,input_count) + inputs_bytes + COMPACT_SIZE_LEN(output_count) + prior_outputs_bytes'},
          'PREFIX(w, n) = 4 + 2 * w + COMPACT_SIZE_LEN(n)'],
        ['inputs',names[3],'Spending inputs',{include:'coinbase == 0',key:'OUTPOINT(previous_txid,previous_output)',transaction:'tx_index',input:'input_index'}],
        ['outputs','outputs','My output columns',{transaction:'tx_index',key:'OUTPOINT(txid,output_index)',value:'LE(output_start, 8)',script_start:'output_start + 8 + COMPACT_SIZE_LEN(script_length)',script_length:'COMPACT_SIZE(output_start + 8)'}],
        ['inputs+outputs','state.utxo','Unspent outputs',{remove_if:'coinbase == 0',remove_key:'OUTPOINT(previous_txid,previous_output)',create_if:'height > 0 && script_length <= 10000 && (script_length == 0 || first_byte != 106)',create_key:'OUTPOINT(txid,output_index)',value:'value_sats',script_start:'script_offset',script_length:'script_length',can_spend:'is_reward == 0 || age >= 100',balanced:'input_total >= output_total'}]
      ];
      const open=async()=>{
        await hit(el('tf-recipe'));
        await hit(el('tf-open-index-recipes'));await dig.waitFor();
      };
      const fits=async()=>{
        assert(await dig.evaluate(n=>[n,n.querySelector('.ir-content')].every(x=>x.scrollWidth<=x.clientWidth+2)));
      };
      if(stage==='from-sources'){
        assert.deepEqual((await ids()).sort(),['source.block','source.header']);
        assert.equal(await transactions.count(),0);
        assert.equal(await el('tf-index-chain-state').count(),0);
        const lib=await api('table/index-recipes');
        assert.equal(lib.timeline.sources_only,true);
        assert.equal(lib.programs.length,0);assert.equal(lib.output_columns.revision,'');
        await open();await x('rows').waitFor();await screenshot('-picker');await fits();
        for(const [rows,id,title,formulas,fn] of custom){
          if(!await x('rows').isVisible())await hit(x('new-track'));
          await x('rows').selectOption(rows);await x('shape').selectOption(id);
          await hit(x('continue'));await x('name').waitFor();
          assert.equal(await x('name').inputValue(),'');
          assert.equal(await x('functions').inputValue(),'');
          await x('name').fill(title);
          if(fn)await x('functions').fill(fn);
          for(const [name,expr] of Object.entries(formulas)){
            assert.equal(await x('field-'+name).inputValue(),'');
            await x('field-'+name).fill(expr);
          }
          if(id==='outputs'){
            await dig.locator('summary').filter({hasText:'Try one local row'}).click();
            await hit(x('example-run'));
            await dig.locator('.ir-preview .ir-lookup-result').getByText('4000000000 sats').waitFor();
            await screenshot('-output');await fits();
          }
          await hit(x('check'));
          await until(async()=>{
            if(await msg.getAttribute('data-error')==='true')throw Error(await msg.innerText());
            return await x('save').isEnabled();
          });
          await hit(x('save'));
          await until(async()=>{
            if(await msg.getAttribute('data-error')==='true')throw Error(await msg.innerText());
            return await x('list').inputValue()===id;
          });
          await fits();
        }
        await hit(x('close'));
        assert.deepEqual((await ids()).sort(),base.slice().sort());
        await toggle('transactions');await el('tf-undo-open').waitFor();
        await screenshot('-all');
        for(const id of names.slice(0,3))await arm(track(id),true);
        await arm(transactions,true);await range(0,170);await play();
      }
      assert.deepEqual((await ids()).sort(),base.slice().sort());
      const lib=await api('table/index-recipes');
      for(const [,id,title] of custom)assert.equal(lib.timeline.names[id],title);
      // The new roles must feed each other's actions, including a genuine
      // round trip to the original output with the local bodies available.
      // After restart only the shared index is available for the saved row.
      const lookup=el('tf-locator-dialog');
      const act=label=>hit(lookup.getByRole('button',{name:label,exact:true}));
      await hit(transactions.locator('.tf-output-row'));await lookup.waitFor();
      await el('tf-locator-height').fill('9');await el('tf-locator-tx').fill('0');
      await el('tf-locator-child').fill('0');await act('Look up');
      await lookup.getByText(/Block 170 · TX 1 · input 0/).first().waitFor();
      assert.match(await lookup.innerText(),/5,000,000,000 sats/);
      assert.match(await lookup.innerText(),/41[0-9a-f]{130}ac/);
      await screenshot('-saved-spend');
      if(stage==='from-sources'){
        await act('Read spending input');
        await lookup.getByText('Previous TXID',{exact:true}).waitFor();
        await act('Find previous transaction');
        await lookup.getByText('Block 9 · TX 0',{exact:true}).waitFor();
        await act('Read previous output 0');
        await lookup.getByText('5,000,000,000 sats',{exact:true}).waitFor();
        await act('View saved output row');
        await lookup.getByText(/Block 170 · TX 1 · input 0/).first().waitFor();
      }
      await act('Close');
      const v=await api('table/utxo');
      assert.equal(v.height,170);assert.equal(v.rows,171);
      await hit(el('timeline-collapse'));
      await hit(el('tf-index-chain-state'));
      await until(async()=>await el('tf-chain-count').textContent()==='171');
      assert.equal(await el('tf-chain-total').textContent(),'850,000,000,000');
      await screenshot('-chain-state');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='history'||stage==='history-reopen'){
      await toggle('transactions');
      const dlg=el('tf-history-dialog'),policy=el('tf-history-prune'),consent=el('tf-history-consent');
      const action=name=>dlg.getByRole('button',{name,exact:true});
      const openHistory=async()=>{
        await hit(transactions.locator('.tf-branch-actions'));
        await hit(ws.locator('.tf-branch-menu').getByRole('button',{name:'Output history…'}));
      };
      const closed=()=>dlg.waitFor({state:'hidden'});
      const verify=async()=>{
        const state=await api('table/utxo');
        assert.equal(state.rows,171);assert.equal(state.total_sats,850000000000);
        assert.equal(state.undo,0);assert(state.current);
        const old=await page.evaluate(async()=>await (await fetch('/api/v1/table/output-row',{
          method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({height:9,tx_index:0,vout:0})})).json());
        assert.equal(old.pruned,3,JSON.stringify(old));assert(old.spend);assert.equal(old.value_sats,undefined);assert.equal(old.script_pubkey,undefined);
      };
      if(stage==='history'){
        await hit(track(history[0]).locator('.tf-arm'));await policy.waitFor();
        assert.equal(await policy.isChecked(),false);
        await hit(policy);await hit(action('Cancel'));await closed();
        assert.equal((await status()).armed,0);
        await hit(track(history[1]).locator('.tf-arm'));await policy.waitFor();
        assert.equal(await policy.isChecked(),false);
        assert(await action('Arm just this field').isVisible());await hit(policy);
        assert(await dlg.evaluate(n=>n.scrollWidth<=n.clientWidth+1));
        await screenshot('-arming');await hit(action('Arm all Transactions tracks'));await closed();
        assert.equal((await status()).armed,3);
        await range(0,170);await play();
        await until(async()=>(await api('table/utxo')).current);
        await openHistory();await policy.waitFor();
        assert(await policy.isChecked());assert(!await consent.isVisible());
        await screenshot('-protected');await hit(action('Cancel'));await closed();
        await hit(el('tf-undo-open'));await until(async()=>await el('tf-undo-depth').isEnabled());
        await el('tf-undo-depth').fill('0');await hit(el('tf-undo-agree'));await hit(el('tf-undo-save'));
        await until(async()=>/Saved\./.test(await el('tf-undo-status').innerText()));
        await hit(el('tf-undo-close'));
        await openHistory();await consent.waitFor();
        assert(await action('Prune now').isDisabled());await hit(consent);await screenshot('-confirm');
        assert(await action('Prune now').isEnabled());
        await hit(action('Prune now'));
        await until(async()=>/Released history/.test(await el('tf-history-status').innerText()));
        await hit(action('Cancel'));await closed();
      }else{
        await openHistory();await policy.waitFor();
        assert(await policy.isChecked());assert(!await consent.isVisible());
        assert.match(await dlg.innerText(),/already pruned/);await screenshot('-saved');
        await hit(policy);await hit(action('Save choice'));await policy.waitFor();
        assert(!await policy.isChecked());assert.match(await dlg.innerText(),/requires a rebuild/);
        await hit(action('Cancel'));await closed();
      }
      await verify();
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(['undo','undo-reopen','undo-check'].includes(stage)){
      await toggle('transactions');
      const row=draft.locator('[data-managed-track="transactions.undo"]'),dialog=el('tf-undo-dialog');
      const undo=k=>el('tf-undo-'+k),depth=undo('depth'),save=undo('save'),agree=undo('agree');
      const open=async()=>{
        await hit(undo('open'));await dialog.waitFor();
        await until(async()=>await depth.isEnabled());
      };
      const closed=async()=>{await hit(undo('close'));await dialog.waitFor({state:'hidden'});};
      const noClip=async()=>{
        for(const part of [dialog,undo('open'),row.locator('.tf-undo-count')])
          assert(await part.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Undo clips horizontally at '+width);
      };
      const check=async(limit,n,earliest)=>{
        const v=await api('table/utxo');
        assert.equal(v.undo_limit,limit);assert.equal(v.undo,n);assert.equal(v.earliest,earliest);
        if(earliest>=0){assert.equal(v.rows,171);assert.equal(v.total_sats,850000000000);assert(v.current);}
        else assert.equal(v.state,'empty');
      };
      const apply=async limit=>{
        assert(await save.isEnabled(),await dialog.innerText());
        await hit(save);await until(async()=>/Saved\./.test(await undo('status').innerText()));
        assert.equal(await depth.inputValue(),String(limit));
        assert(await save.isDisabled());await noClip();
      };
      assert.equal(await row.count(),1);
      assert.equal(await row.locator('.tf-live,.tf-arm,.tf-range,.tf-track-drag').count(),0);
      assert.deepEqual(await ids(),base);
      if(stage==='undo'){
        await check(288,0,-1);await open();await noClip();
        assert.equal(await depth.inputValue(),'288');assert(await save.isDisabled());
        await screenshot('-empty');
        for(const n of ['','-1','4097','1.5']){await depth.fill(n);assert(await save.isDisabled());}
        await depth.fill('4096');await apply(4096);await check(4096,0,-1);
        await depth.fill('16');await apply(16);await closed();
        await check(16,0,-1);assert.equal((await status()).armed,0);
        assert.equal((await api('table/field-run')).state,'idle');
        await arm(transactions,true);assert.equal((await status()).armed,3);
        await range(0,170);await play();
        await until(async()=>(await api('table/utxo')).current);
        await check(16,16,154);
        await until(async()=>/16 \/ 16/.test(await undo('open').innerText()));
        await row.scrollIntoViewIfNeeded();await screenshot('-ready');
      }else if(stage==='undo-reopen'){
        await check(16,16,154);await open();await noClip();
        assert.equal(await undo('earliest').innerText(),'154');
        await screenshot('-before');
        await depth.fill('4');assert(await save.isDisabled());assert(await agree.isVisible());
        await hit(agree);assert(await save.isEnabled());await depth.fill('3');assert(await save.isDisabled());
        await closed();await check(16,16,154);await open();
        // Another tab changes the setting while the first review is open.
        // The rejected save must leave every recovery record intact.
        const reviewed=await api('table/utxo');
        const swapped=await dialog.evaluate(async (d,key)=>{
          const res=await fetch('/api/v1/table/utxo/undo',{method:'POST',headers:{'Content-Type':'application/json'},
            body:JSON.stringify({review:key,depth:24,discard:0,disable:false})});
          return res.status;
        },reviewed.undo_review);
        assert.equal(swapped,200);
        await depth.fill('4');await hit(agree);await hit(save);
        await until(async()=>/Chain State changed/.test(await undo('status').innerText()));
        assert(await save.isDisabled());await check(24,16,154);
        await hit(undo('refresh'));await until(async()=>await depth.isEnabled());
        assert.equal(await depth.inputValue(),'24');
        await depth.fill('4');await screenshot('-shorten');
        await hit(agree);await apply(4);await check(4,4,166);
        await hit(undo('default'));await apply(288);await check(288,4,166);await screenshot('-growing');await closed();
      }else{
        await check(288,4,166);await open();
        await depth.fill('0');assert(await save.isDisabled());await hit(agree);await apply(0);
        await check(0,0,170);await closed();
        await until(async()=>/Off/.test(await undo('open').innerText()));
        await open();await hit(undo('default'));await apply(288);await closed();await check(288,0,170);
      }
      assert.deepEqual(errors,[]);console.log('PASS',width,stage,'managed Undo, depth, retained outputs');return;
    }
    if(stage.startsWith('chain-state')){
      const main=el('tf-index-main'),chain=el('tf-index-chain-state'),x=k=>el('tf-chain-'+k);
      const table=x('grid'),tr=table.locator('tbody tr');
      const ready=async n=>until(async()=>await x('sheet').getAttribute('aria-busy')!=='true'&&await tr.count()===n);
      const payment='f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16';
      const funding='0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9';
      assert.deepEqual((await el('tf-index-tabs').getByRole('tab').allTextContents()).slice(0,2),['Blockchain','Chain State']);
      const original=await api('table/utxo');
      if(stage==='chain-state'){
        assert.equal(original.state,'empty');
        await hit(chain);await x('coverage').getByText('Waiting for Transactions').waitFor();
        assert.equal((await api('table/utxo')).state,'empty');
        await hit(main);await arm(transactions,true);await range(0,170);
        await play();
      }
      const initial=await api('table/utxo');
      assert.equal(initial.derived,true);
      assert.equal(initial.sources_through,170);
      await hit(el('timeline-collapse'));
      await hit(chain);await ready(25);
      assert.equal(await x('count').textContent(),'171');
      assert.equal(await x('height').textContent(),'170');
      assert.equal(await x('total').textContent(),'850,000,000,000');
      assert.equal(await el('tf-index-primary').isHidden(),true);
      assert.equal(await x('sheet').evaluate(n=>n.scrollWidth<=n.clientWidth+1),true);
      await screenshot('-browse');
      const first=await tr.first().locator('textarea').first().inputValue();
      await hit(x('next'));await ready(25);
      assert.equal(await x('number').textContent(),'Page 2');
      assert.notEqual(await tr.first().locator('textarea').first().inputValue(),first);
      await hit(x('prev'));await ready(25);
      assert.equal(await tr.first().locator('textarea').first().inputValue(),first);
      await hit(x('next'));await ready(25);
      await table.evaluate(node=>node.ownerDocument.dispatchEvent(new CustomEvent('gateway:chain-state',
        {detail:{state:'ready',revision:'a'.repeat(64)}})));
      await x('status').filter({hasText:/Refresh to browse/}).waitFor();
      assert.equal(await tr.count(),0);
      await hit(x('refresh'));await ready(25);
      assert.equal(await tr.first().locator('textarea').first().inputValue(),first);
      const searchPanel=async()=>{if(!await x('txid').isVisible())await hit(x('toggle'));};
      await searchPanel();await x('txid').fill(payment.toUpperCase());await hit(x('find'));await ready(2);
      await searchPanel();await x('vout').fill('1');await hit(x('find'));await ready(1);
      assert.match(await tr.innerText(),/4,000,000,000/);
      assert.equal(await tr.locator('textarea').first().inputValue(),payment);
      assert.equal((await tr.locator('textarea').last().inputValue()).length,134);
      await hit(tr.locator('summary').last());
      assert(await tr.locator('textarea').last().isVisible());
      await screenshot('-search');
      if(stage==='chain-state'){
        await hit(tr.getByRole('button',{name:'Show block 170, transaction 1, output 1 in Blockchain'}));
        assert.equal(await main.getAttribute('aria-selected'),'true');
        await ws.locator('[data-sheet-kind="outputs"] tr[aria-current="true"]').waitFor();
        await hit(chain);await ready(1);
      }
      await searchPanel();await x('txid').fill(funding);await x('vout').fill('0');await hit(x('find'));
      await x('status').filter({hasText:/Absence alone/}).waitFor();
      assert.equal(await tr.count(),0);
      await searchPanel();await hit(x('clear'));await ready(25);
      await chain.focus();await page.keyboard.press('ArrowLeft');
      assert.equal(await main.getAttribute('aria-selected'),'true');
      assert(await x('sheet').isHidden());
      await page.keyboard.press('ArrowRight');await ready(25);
      await hit(main);assert(await el('tf-index-primary').isVisible());
      assert.equal((await api('table/utxo')).revision,initial.revision);
      assert.deepEqual(errors,[]);console.log('PASS',width,stage,'tabs, navigation, search, retained values, no writes');return;
    }
    assert.equal(await track('transactions.offset').count(),0);
    // Connecting the read-only source is possible before the first RC13
    // assignment. These settings cases require the two source rows only.
    if(['source-attach','source-overview','source-detach'].includes(stage)){
      for(const id of ['source.header','source.block'])await track(id).waitFor({state:'visible'});
    }else{
      for(const name of names)await track(name).waitFor({state:'visible'});
    }
    if(stage==='pending-coins'){
      try{
        assert.equal(await current.count(),0);
        assert.equal(await ws.locator('.tf-output-settings input:visible').count(),0);
        assert.equal((await api('table/field-run')).state==='indexing',false);
        await screenshot('-pending');
      }finally{releaseRetention();}
      const stored=await api('table/utxo');
      assert(stored.state==='ready'&&stored.derived&&stored.scripts&&stored.amounts&&stored.undo_limit===288);
      assert.equal(await current.count(),0);
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(['copy','copy-reopen','copy-all','copy-clear','copy-file'].includes(stage)||stage.startsWith('keyed')){
      const dig=el('tf-index-recipes'),x=name=>el('tf-recipe-'+name),sel=x('list'),msg=dig.locator('.ir-status');
      const funding='0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9';
      const payment='f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16';
      const click=async key=>hit(x(key));
      const probe=async suffix=>{
        assert(await dig.evaluate(n=>[n,n.querySelector('.ir-content')].every(x=>x.scrollWidth<=x.clientWidth+2)));
        await screenshot(suffix);
      };
      const selected=async item=>{
        await sel.selectOption(item);
        await until(async()=>await x('functions').isVisible());
      };
      const compile=async()=>{
        await click('check');
        await until(async()=>await x('save').isEnabled());
        await click('save');
        await until(async()=>await x('review').isEnabled());
      };
      const run=async()=>{
        await click('review');
        if(stage==='keyed-options'||stage==='keyed-history')await click('accept-options');
        await x('start').waitFor();
        assert.match(await dig.locator('.ir-review').innerText(),/Local data only/);
        await probe('-review');
        await click('start');
        await until(async()=>{
          const v=await api('table/index-recipes/run');
          if(v.state==='error')throw Error(v.message+' '+JSON.stringify(v.tracks));
          return v.state==='complete'&&await x('lookup').isVisible();
        });
      };
      const output=async expected=>{
        await x('height').fill('170');await x('tx').fill('1');await x('child').fill('1');await click('lookup');
        await until(async()=>(await dig.locator('.ir-lookup-result').innerText()).includes(String(expected)));
      };
      const byKey=async(hash,expect)=>{
        await x('hash').fill(hash);
        if(await x('child').isVisible())await x('child').fill(hash===payment?'1':'0');
        await click('lookup');
        await until(async()=>expect.test(await dig.locator('.ir-lookup-result').innerText()));
      };
      await hit(track('locators.outputs').locator('.tf-recipe-link'));
      await dig.waitFor();await x('functions').waitFor();
      assert.equal(await sel.inputValue(),'locators.outputs');
      assert.equal(await x('functions').getAttribute('readonly'),'');
      assert.equal(await sel.locator('optgroup').first().locator('option').count(),6);
      const original=await x('functions').inputValue();
      assert.match(original,/OUTPUT_START/);await probe('-definition');
      await click('tab-layout');assert.match(await dig.innerText(),/item_count/);await probe('-wire');
      await click('tab-definition');
      if(stage.startsWith('keyed')){
        const out=dig.locator('.ir-lookup-result'),u=name=>el('tf-undo-'+name),dialog=u('dialog');
        const fixture=name=>require('../examples/rc11-keyed-'+name+'.json');
        const manage=async(before,after,lost)=>{
          await click('undo');await dialog.waitFor();
          await until(async()=>await u('depth').isEnabled());
          assert.match(await dialog.innerText(),/Recipe undo/);
          assert.equal(await u('depth').inputValue(),String(before));
          await u('depth').fill(String(after));
          if(lost){
            assert(await u('save').isDisabled());await hit(u('agree'));
            assert((await dialog.innerText()).includes(String(lost)));
          }
          assert(await u('save').isEnabled(),await dialog.innerText());
          assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth+1));
          await screenshot('-depth-'+after);
          await hit(u('save'));
          await until(async()=>/Saved for this revision/.test(await u('status').innerText()));
          await hit(u('close'));await dialog.waitFor({state:'hidden'});
          await until(async()=>await x('undo').isEnabled()&&(await x('undo').innerText()).includes(after?' / '+after:'Off'));
        };
        if(stage==='keyed-history'||stage==='keyed-history-reopen'){
          const sample=fixture('history');
          if(stage==='keyed-history'){
            await click('new-state');
            assert.equal(await x('functions').inputValue(),'');
            await x('name').fill(sample.definition.name);
            await x('functions').fill(sample.definition.functions.join('\n'));
            for(const [k,v] of Object.entries(sample.definition.fields))await x('field-'+k).fill(v);
            await compile();
            assert.equal(await sel.inputValue(),sample.revision);
            await run();
          }else{
            await selected(sample.revision);await click('tab-results');await x('lookup').waitFor();
          }
          await x('before').fill('170');await byKey(funding,/5000000000/);
          await probe('-funding-retained');
          await x('before').fill('');await byKey(payment,/4000000000/);
          if(stage==='keyed-history'){
            await click('review');await x('option-prune_spent').waitFor();
            assert(!await x('option-prune_spent').isChecked());
            await hit(x('option-prune_spent'));await click('accept-options');
            await until(async()=>await sel.inputValue()!==sample.revision&&await x('review').isEnabled());
            await run();
          }else{
            const other=(await sel.locator('option').evaluateAll(ns=>ns.map(n=>n.value))).find(k=>k!==sample.revision&&/^[0-9a-f]{64}$/.test(k));
            assert(other);await selected(other);await click('tab-results');await x('lookup').waitFor();
          }
          await x('before').fill('170');await byKey(funding,/No retained change/);
          await x('before').fill('');await byKey(payment,/4000000000/);
          assert.match(await x('undo').innerText(),/170\s*\/\s*288/);
          await probe('-payment-live');await click('close');
          assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
        }
        if(stage==='keyed-options'||stage==='keyed-options-reopen'){
          const group=fixture('options'),after=dig.locator('.ir-lookup-result');
          if(stage==='keyed-options'){
            await click('new-state');
            await x('name').fill(group.definition.name);await x('functions').fill(group.definition.functions.join('\n'));
            for(const [k,v] of Object.entries(group.definition.fields))await x('field-'+k).fill(v);
            await probe('-definition');await compile();
            assert.equal(await sel.inputValue(),group.revision);
            await run();
            await x('number').fill('0');await x('before').fill('170');await click('lookup');
            await until(async()=>/845000000000/.test(await after.innerText()));
            await probe('-retained');
            await click('review');await x('option-prune').waitFor();
            assert(!await x('option-prune').isChecked());assert(await x('option-rewards').isChecked());
            await hit(x('option-prune'));await hit(x('option-rewards'));
            await probe('-choices');await click('accept-options');
            await until(async()=>await sel.inputValue()!==group.revision&&await x('review').isEnabled());
            await run();assert.match(await dig.locator('.ir-result').first().innerText(),/5000000000/);
          }else{
            await selected(group.revision);await click('tab-results');await x('lookup').waitFor();
            await x('number').fill('0');await x('before').fill('170');await click('lookup');
            await until(async()=>/845000000000/.test(await after.innerText()));
            const other=(await sel.locator('option').evaluateAll(ns=>ns.map(n=>n.value))).find(k=>k!==group.revision&&/^[0-9a-f]{64}$/.test(k));
            assert(other);await selected(other);await click('tab-results');await x('lookup').waitFor();
          }
          await x('number').fill('0');await x('before').fill('170');await click('lookup');
          await until(async()=>/No retained change/.test(await after.innerText()));
          await x('before').fill('');await click('lookup');await until(async()=>/5000000000/.test(await after.innerText()));
          await click('review');await x('option-prune').waitFor();
          assert(await x('option-prune').isChecked());assert(!await x('option-rewards').isChecked());
          await probe('-isolated');await click('cancel-options');await click('close');
          assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
        }
        const unspent=fixture('unspent'),totals=fixture('totals');
        if(stage==='keyed'){
          if(width===390)await selected('new-keyed');else await click('new-state');
          assert.equal(await x('functions').inputValue(),'');
          for(const k of Object.keys(unspent.definition.fields))assert.equal(await x('field-'+k).inputValue(),'');
          await x('name').fill(unspent.definition.name);await x('functions').fill(unspent.definition.functions.join('\n'));
          for(const [k,v] of Object.entries(unspent.definition.fields))await x('field-'+k).fill(v);
          await probe('-blank');
          await hit(dig.locator('.ir-preview summary'));await click('example-run');
          await until(async()=>(await dig.locator('.ir-preview .ir-lookup-result').innerText()).includes(payment+':1'));
          await probe('-event');await compile();
          assert.equal(await sel.inputValue(),unspent.revision);
          await probe('-run');
          assert(await x('from').isDisabled());
          await manage(288,12,0);await run();await manage(12,6,6);
        }else{
          await selected(unspent.revision);await click('tab-results');
          if(stage==='keyed-deep'){
            await until(async()=>/beyond the saved undo window/i.test(await dig.innerText()));
            assert(await x('review').isDisabled());assert(await x('undo').isDisabled());assert(await x('remove').isVisible());
            assert(!await x('lookup').isVisible());await probe('-preserved');
          }else if(stage==='keyed-rollback'||stage==='keyed-restored'){
            if(stage==='keyed-rollback'){
              await until(async()=>/recover through block 164/.test(await dig.innerText()));
              assert(await x('undo').isDisabled());assert(!await x('lookup').isVisible());await probe('-pending');await run();
            }
            await x('lookup').waitFor();assert.match(await x('undo').innerText(),/0 \/ 6/);
            assert.match(await dig.locator('.ir-result').first().innerText(),/164 rows.*820000000000/);
            await byKey(funding,/5000000000/);await probe('-restored');await byKey(payment,/No matching keys/);
          }else{
            await x('lookup').waitFor();
            if(stage==='keyed-return'){
              await run();await until(async()=>/171 rows.*850000000000/.test(await dig.locator('.ir-result').first().innerText()));
              await byKey(payment,/4000000000/);await probe('-replayed');
            }
          }
          if(stage!=='keyed-reopen'){
            await click('close');await dig.waitFor({state:'hidden'});
            assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
          }
        }
        assert.match(await x('undo').innerText(),/6 \/ 6/);
        assert.match(await dig.locator('.ir-result').first().innerText(),/171 rows/);
        await click('browse');await x('next').waitFor();
        const firstPage=await out.innerText();await click('next');
        await until(async()=>await out.innerText()!==firstPage&&/Written/.test(await out.innerText()));
        await byKey(payment,/4000000000/);await probe('-unspent');
        await byKey(funding,/No matching keys/);
        await click('tab-definition');
        if(stage==='keyed'){
          await dig.locator('input[type=file]').setInputFiles(path.join(__dirname,'../examples/rc11-keyed-totals.json'));
          await x('name').waitFor();await compile();assert.equal(await sel.inputValue(),totals.revision);
          await run();await manage(288,0,170);
        }else{
          await selected(totals.revision);await click('tab-results');await x('lookup').waitFor();
        }
        assert.match(await x('undo').innerText(),/Off/);
        await x('number').fill('65');await click('lookup');
        await until(async()=>/Written/.test(await out.innerText()));await probe('-balance');
        if(stage==='keyed-reopen'){
          await manage(0,97,0);assert.match(await x('undo').innerText(),/0 \/ 97/);
          await click('remove');await click('confirm-clear');await until(async()=>await x('lookup').isHidden());
          await selected(unspent.revision);await click('tab-results');await x('lookup').waitFor();
          await byKey(payment,/4000000000/);
        }
        assert.equal((await api('table/utxo')).state,'empty');
        assert.equal((await api('table/utxo')).undo_limit,288);
      }else if(stage==='copy-file'){
        const localPreview=async pos=>{
          await hit(dig.locator('.ir-preview summary'));await click('example-run');
          await until(async()=>(await dig.locator('.ir-preview .ir-lookup-result').innerText()).includes('Formula byte')&&
            (await dig.locator('.ir-preview .ir-lookup-result').innerText()).includes(String(pos)));
          await probe('-example-'+pos);
        };
        await localPreview(410);
        const exportFile=async()=>{
          const [event]=await Promise.all([page.waitForEvent('download'),click('export')]);
          const bytes=await require('node:fs/promises').readFile(await event.path());
          return JSON.parse(bytes.toString('utf8'));
        };
        await click('share');
        await until(async()=>/4 functions added/.test(await msg.innerText()));
        await click('share');
        await until(async()=>/already exist in Table/.test(await msg.innerText()));
        const exported=await exportFile();
        assert.equal(exported.definition.name,'Output Locators');
        assert.equal(exported.definition.functions.join('\n'),original);
        const inject=async obj=>{
          const [chooser]=await Promise.all([page.waitForEvent('filechooser'),click('import')]);
          await chooser.setFiles({name:'test.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(obj))});
        };
        await inject({...exported,revision:'0'.repeat(64)});
        await until(async()=>await msg.getAttribute('data-error')==='true');
        await inject(exported);
        await until(async()=>await x('check').isVisible());
        assert.equal(await x('functions').inputValue(),original);
        page.once('dialog',q=>q.accept());
        await click('discard');
        await click('blank');
        const formula=x('field-start');
        assert.equal(await formula.inputValue(),'');
        assert.equal(await x('functions').inputValue(),'');
        await x('insert').selectOption('OUTPUT_START');
        await click('insert-fn');
        assert.match(await x('functions').inputValue(),/^OUTPUT_START/);
        await x('name').fill('First script byte');
        await x('functions').fill((await x('functions').inputValue())+'\nFIRST(end, size) = end - size');
        await formula.fill('OUTPUT_START(FIRST(script_offset + script_length, script_length), 0)');
        await localPreview(419);
        assert.equal((await api('table/index-recipes')).programs.some(p=>p.definition.name==='First script byte'),false);
        await compile();await x('from').fill('170');await run();await output(419);
        await click('tab-definition');
        const mine=await exportFile();
        assert.notEqual(mine.revision,exported.revision);
        assert.equal(mine.contract,exported.contract);
        assert.equal(mine.definition.name,'First script byte');
        await probe('-from-blank');
        await selected('state.utxo');await click('share');
        await until(async()=>/5 functions added/.test(await msg.innerText()));
      }else if(stage==='copy'){
        await click('copy');
        await x('name').fill('Script length position');
        await x('functions').fill(original+'\nSHIFT(p) = BAD(p)');
        await click('check');
        await until(async()=>await msg.getAttribute('data-error')==='true');
        assert(await x('save').isDisabled());
        await x('functions').fill(original+'\nSHIFT(p) = p + 8');
        const f=x('field-start');await f.fill('SHIFT('+(await f.inputValue())+')');
        await compile();await x('from').fill('170');await run();await output(418);
        await probe('-edited');
        await selected('locators.outputs');
        assert.equal(await x('functions').inputValue(),original);
        assert.equal((await api('table/locators')).tracks.find(t=>t.id==='locators.outputs').state,'empty');
      }else if(stage==='copy-all'){
        for(const id of [...names,'state.utxo']){
          await selected(id);await click('copy');await compile();
          if(id==='state.utxo'){await hit(x('scripts'));assert.match(await x('undo').innerText(),/0 \/ 288/);}
          await run();
          if(id==='locators.transactions')await byKey(payment,/byte 215/);
          if(id==='locators.spenders')await byKey(funding,/input 0/);
          if(id==='locators.inputs'){
            await x('tx').fill('1');await click('lookup');await until(async()=>(await dig.locator('.ir-lookup-result').innerText()).includes('220'));
          }
          if(id==='locators.outputs')await output(410);
          if(id==='state.utxo'){
            await byKey(payment,/4,000,000,000 sats/);await probe('-coins');
          }
        }
        assert.equal((await api('table/utxo')).state,'empty');
      }else{
        const lib=await api('table/index-recipes');
        const saved=lib.programs.find(p=>p.definition.name==='Script length position');
        await selected(saved.revision);await click('tab-results');
        await x('lookup').waitFor();await output(418);
        if(stage==='copy-clear'){
          await click('remove');await click('cancel-clear');await output(418);
          await click('remove');await click('confirm-clear');
          await until(async()=>await x('lookup').isHidden());
        }else{
          const kept=lib.programs.find(p=>p.id==='state.utxo'&&!p.reviewed);
          if(kept){await selected(kept.revision);await click('tab-results');await x('lookup').waitFor();await byKey(payment,/4,000,000,000 sats/);}
        }
      }
      await click('close');await dig.waitFor({state:'hidden'});
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='transactions-layout'){
      const order=()=>draft.locator('[data-track-children="transactions"] [data-track-id]').evaluateAll(rows=>rows.map(r=>r.dataset.trackId));
      assert.deepEqual(await order(),transactionIds);
      assert.deepEqual(await ids(),base);
      await hit(disclosure);
      await hit(tl.getByRole('button',{name:'Expand all sections',exact:true}));
      assert(await value.isVisible());
      await hit(transactions.locator('.tf-range'));
      await el('tf-track-from').fill('9');await el('tf-track-to').fill('170');
      await hit(ws.locator('.tf-range-apply'));
      const local=async()=>{
        for(const id of base.slice(1))
          assert.equal(await track(id).locator('.tf-range').getAttribute('data-local'),String(transactionIds.includes(id)),id);
      };
      await local();
      await value.locator('.tf-track-drag').press('Alt+ArrowDown');
      const moved=[transactionIds[0],history[1],history[0]];
      assert.deepEqual(await order(),moved);
      await page.reload();await transactions.waitFor({state:'attached'});
      if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
      await toggle('blocks');await value.waitFor();
      assert.deepEqual(await order(),moved);
      await local();
      assert.equal((await status()).armed,0);
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='transactions-inherit'){
      // When Raw Blocks owns Live on the columns, a group edit must apply
      // only to the independent spender. It must never change raw retention.
      const live=transactions.locator('.tf-live'),spend=track('locators.spenders');
      await arm(full,true);await arm(value,true);
      assert(await live.isDisabled());
      assert.match(await live.getAttribute('title'),/Follows Live on Raw Blocks/);
      await arm(transactions,true);
      assert(await live.isEnabled());await hit(live);
      assert.match(await el('tf-live-dialog').innerText(),/Applies to 1 armed field/);
      assert.match(await el('tf-live-dialog').innerText(),/following Raw Blocks/);
      await hit(el('tf-live-apply'));
      assert.equal(await live.getAttribute('aria-pressed'),'mixed');
      assert.equal(await spend.locator('.tf-live').getAttribute('aria-pressed'),'true');
      for(const row of [full,value,script])assert.equal(await row.locator('.tf-live').getAttribute('aria-pressed'),'false');
      assert.equal((await api('table/field-run')).state,'idle');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='transactions'||stage==='transactions-reopen'){
      const toggleTx=transactions.locator('.tf-branch-toggle');
      const section=draft.locator('[data-track-children="transactions"]');
      const childIds=()=>section.locator('[data-track-id]').evaluateAll(rows=>rows.map(r=>r.dataset.trackId));
      const spender=track('locators.spenders');
      assert.deepEqual(await ids(),base);
      assert.deepEqual(await childIds(),transactionIds);
      assert.equal(await transactions.evaluate(n=>n.parentNode.dataset.trackChildren),'blocks');
      assert.equal(await current.count(),0);
      assert.equal(await transactions.locator('.tf-branch-count').textContent(),'4');
      assert.equal(await section.locator('[data-managed-track="transactions.undo"]').count(),1);
      assert.deepEqual(await section.locator('.tf-track-name').allTextContents(),['Spends','Value','Locking Script']);
      assert.equal(await spender.getAttribute('data-storage'),'locator');
      for(const row of [value,script]){
        assert.equal(await row.getAttribute('data-scope'),'outputs');
        assert.match(await row.locator('.tf-track-name').getAttribute('title'),/spent and unspent/);
      }
      const untouched=async(ready=false)=>{
        assert.equal(await rawArm.getAttribute('aria-pressed'),'false');
        assert.equal(await current.count(),0);
        for(const id of names.slice(0,3))assert.equal(await track(id).locator('.tf-arm').getAttribute('aria-pressed'),'false');
        const state=await api('table/utxo');
        assert.equal(state.state,ready?'ready':'empty');
        assert.equal(state.derived,true);
        if(ready)assert.equal(state.rows,171);
      };
      await untouched(stage==='transactions-reopen');
      if(stage==='transactions'){
        assert.equal((await status()).armed,0);
        await hit(toggleTx);assert(await section.isHidden());assert.equal(await current.count(),0);
        await page.reload();await toggleTx.waitFor({state:'attached'});
        if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
        await toggle('blocks');
        assert.equal(await toggleTx.getAttribute('aria-expanded'),'false');
        await arm(transactions,true);
        assert.equal((await status()).armed,3);
        await hit(transactions.locator('.tf-live'));await hit(el('tf-live-apply'));
        for(const id of transactionIds)assert.equal(await track(id).locator('.tf-live').getAttribute('aria-pressed'),'true');
        await hit(transactions.locator('.tf-live'));await hit(el('tf-live-off'));
        await untouched();
        await hit(toggleTx);await value.waitFor();
        for(let i=0;i<4;i++)await el('timeline-divider').press('Shift+ArrowUp');
        await transactions.evaluate(n=>n.scrollIntoView({block:'start'}));
        await screenshot('-rows');
        assert(await toggleTx.locator('.tf-branch-text').evaluate(n=>{
          const range=document.createRange();range.selectNodeContents(n);
          return range.getClientRects().length===1&&n.scrollWidth<=n.clientWidth+1;
        }),'Transactions label must fit on one line');
        const overflow=await section.locator('.tf-track-name').evaluateAll(labels=>labels.filter(l=>
          l.scrollWidth>l.clientWidth+1||l.scrollHeight>l.clientHeight+1).map(l=>l.textContent));
        assert.deepEqual(overflow,[],'Clipped names on Transactions tracks');
        await range(0,170);
        await transactions.scrollIntoViewIfNeeded();await screenshot('-selected');
        await play();
      }
      await untouched(true);
      const info=await api('table/locators');
      assert.deepEqual(info.tracks.filter(t=>t.state==='ready').map(t=>t.id),transactionIds.slice(0,1));
      // Reading through the persisted column API after the raw sample has
      // been removed proves that even the older, spent output was retained.
      const runs=(await api('table/segments')).runs;
      assert(runs.length&&!runs.some(r=>r.fields.includes('block')),JSON.stringify(runs));
      for(const key of history){
        const run=runs.find(r=>r.fields.includes(key));assert(run,JSON.stringify(runs));
        const params=new URLSearchParams({id:run.id,revision:run.revision,height:9,scope:'outputs',offset:0,limit:1});
        const row=(await api('table/segments?'+params)).rows[0];
        if(key==='outputs.value_sats')assert.equal(Number(row.value_sats),5000000000);
        else assert.match(row.script_pubkey,/^41[0-9a-f]{130}ac$/);
      }
      // The common row must work after restart, with no locators, raw
      // archive, or separate UTXO state in this disposable profile.
      const joined=el('tf-locator-dialog'),outputButton=transactions.locator('.tf-output-row');
      await hit(outputButton);await joined.waitFor();
      assert.equal(await el('tf-locator-kind').inputValue(),'row');
      const locate=async(height,tx,vout)=>{
        await el('tf-locator-height').fill(String(height));
        await el('tf-locator-tx').fill(String(tx));
        await el('tf-locator-child').fill(String(vout));
        await hit(joined.getByRole('button',{name:'Look up',exact:true}));
      };
      await locate(9,0,0);
      await joined.getByText(/Block 170 · TX 1 · input 0/).first().waitFor();
      assert.match(await joined.innerText(),/5,000,000,000 sats/);
      assert.match(await joined.innerText(),/41[0-9a-f]{130}ac/);
      assert(await joined.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Output lookup overflows');
      await screenshot('-joined');
      await hit(joined.locator('summary'));
      await joined.getByText(/SATOSHIS\(start\) = LE\(start, 8\)/).first().waitFor();
      assert.match(await joined.locator('details').innerText(),/COMPACT_SIZE\(start \+ 8\)/);
      assert.match(await joined.locator('details').innerText(),/OUTPOINT\(previous_txid/);
      await screenshot('-formulas');
      await hit(joined.locator('summary'));
      await locate(170,1,1);
      await joined.getByText('4,000,000,000 sats',{exact:true}).waitFor();
      assert.match(await joined.innerText(),/Unspent/);
      await hit(joined.getByRole('button',{name:'Close',exact:true}));
      await untouched(true);
      await hit(spender.locator('.tf-track-name'));
      const lookup=el('tf-locator-dialog');await lookup.waitFor();
      assert.equal(await el('tf-locator-kind').inputValue(),'spender');
      await el('tf-locator-txid').fill('0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9');
      await el('tf-locator-vout').fill('0');
      await hit(lookup.getByRole('button',{name:'Look up'}));
      await lookup.getByText(/Block 170 · TX 1 · input 0/).first().waitFor();
      await screenshot('-spend');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='group'){
      const control=key=>blocks.locator('.tf-'+key);
      const state=async(id,key)=>track(id).locator('.tf-'+key).getAttribute('aria-pressed');
      const all=async(key,want)=>{
        await until(async()=>await control(key).getAttribute('aria-pressed')===String(want)&&await control(key).isEnabled());
        for(const id of base)assert.equal(await state(id,key),String(want),id+' '+key);
      };
      await until(async()=>await control('arm').isEnabled());
      assert.equal(await el('tf-keep-amounts').count(),0);
      await hit(disclosure);
      assert.equal(await current.isVisible(),false);
      await hit(control('arm'));await all('arm',true);
      await hit(control('live'));await all('live',true);
      await hit(disclosure);await screenshot('-all');
      await hit(track('locators.spenders').locator('.tf-live'));await hit(el('tf-live-off'));
      await until(async()=>await control('live').getAttribute('aria-pressed')==='mixed');
      await hit(control('live'));await all('live',true);
      await hit(control('live'));await all('live',false);
      await hit(track(names[2]).locator('.tf-arm'));
      await until(async()=>await control('arm').getAttribute('aria-pressed')==='mixed');
      await hit(control('arm'));await all('arm',true);
      await hit(tl.locator('.tf-track-start'));
      const box=ws.locator('dialog.tf-track-confirm[open]');await box.waitFor();
      assert(await el('tf-coin-scripts').isHidden());assert.match(await box.innerText(),/one Transactions index/);
      await screenshot('-choices');await page.keyboard.press('Escape');await box.waitFor({state:'hidden'});
      await hit(control('arm'));await all('arm',false);
      for(const key of history){
        await track(key).waitFor({state:'visible'});
        assert.equal(await state(key,'arm'),'false');
      }
      assert.equal((await api('table/field-run')).state,'idle');
      assert.deepEqual(errors,[]);await screenshot('-history');console.log('PASS',width,stage);return;
    }
    if(stage==='header-controls'||stage==='header-reopen'){
      // Only mutate the explicitly offline smoke profile.
      const before=await api('index/progress'),p=before.header_fields;
      assert(p.offline&&p.enabled&&p.through===170);
      const row=track('source.header'),arm=row.locator('.tf-arm'),live=row.locator('.tf-live');
      const editor=el('tf-live-dialog');
      const check=async(armed,following)=>{
        await until(async()=>await arm.getAttribute('aria-pressed')===String(armed)&&
          await live.getAttribute('aria-pressed')===String(following)&&await arm.isEnabled()&&await live.isEnabled());
        const snapshot=await api('index/progress'),h=snapshot.header_fields;
        assert.deepEqual([h.armed,h.live,h.paused,h.offline,h.enabled,h.through,h.block_hash],
          [armed,following,!armed,true,true,170,p.block_hash]);
        assert.deepEqual(snapshot.raw_track,before.raw_track);
        assert(!snapshot.raw_run&&!snapshot.field_run?.tracks?.length);
        assert.equal(await row.locator('.tf-range,.tf-branch-toggle').count(),0);
        assert.equal(await arm.getAttribute('aria-label'),'Arm Block Headers');
        assert.equal(await live.getAttribute('aria-label'),'Live Block Headers');
        assert.equal(await row.locator('canvas').getAttribute('data-requested'),null);
        assert.equal(await row.locator('canvas').getAttribute('data-coverage'),JSON.stringify([{from:0,to:170}]));
        assert.deepEqual(await ids(),base);
      };
      if(stage==='header-controls'){
        await check(false,false);
        await hit(arm);await check(true,false);
        await hit(live);await editor.waitFor();assert.equal(await el('tf-live-keep').isVisible(),false);
        await hit(el('tf-live-cancel'));await check(true,false);
        await hit(live);await hit(el('tf-live-apply'));await check(true,true);
        await screenshot('-live');
        await hit(live);await editor.waitFor();await screenshot('-dialog');
        await hit(el('tf-live-off'));await check(true,false);
        await hit(arm);await check(false,false);
        await hit(live);await hit(el('tf-live-apply'));await check(true,true);
      }else{
        await check(true,true);await hit(arm);await check(false,false);
        // The standard Live editor still works for ordinary Timeline fields.
        const locator=track(names[0]);
        await hit(locator.locator('.tf-arm'));
        await hit(locator.locator('.tf-live'));await editor.waitFor();
        assert.equal(await el('tf-live-keep').isVisible(),true);
        await hit(el('tf-live-cancel'));await check(false,false);
      }
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='armed-ranges'){
      const tip=(await api('index/progress')).header_fields.through;
      assert(tip>170);
      const selected=[...names,...history];
      const request=async id=>JSON.parse(await track(id).locator('canvas').getAttribute('data-requested')||'null');
      const waitForRange=async(id,expected)=>{
        await until(async()=>JSON.stringify(await request(id))===JSON.stringify(expected));
      };
      const review=async(from,to)=>{
        await hit(tl.locator('.tf-track-start'));
        const box=ws.locator('dialog.tf-track-confirm[open]');await box.waitFor();
        const rows=box.locator('.tf-review-fields li');
        assert.equal(await rows.count(),selected.length);
        const limit=to===tip?'tip ('+tip.toLocaleString('en-US')+')':String(to);
        for(const id of selected){
          const name=await track(id).locator('.tf-track-name').textContent();
          const row=rows.filter({hasText:name});
          const label='Global · '+from+' – '+limit;
          assert.equal(await row.locator('.tf-review-range').textContent(),label,name);
        }
        await screenshot('-review-'+from);
        await hit(box.getByRole('button',{name:'Cancel',exact:true}));
        await box.waitFor({state:'hidden'});
        console.log('PASS six tracks in Play review',width,from,to);
      };
      const check=async(from,to)=>{
        assert.equal((await status()).armed,selected.length);
        for(const id of selected){
          const expected={from,to};
          await waitForRange(id,expected);
        }
        for(const id of ['source.block','source.header'])assert.equal(await request(id),null);
      };
      for(const id of selected)await arm(track(id),true);
      await transactions.scrollIntoViewIfNeeded();await screenshot('-armed');
      await review(0,tip);await check(0,tip);
      await range(168,170);await review(168,170);await check(168,170);
      // Live extends one selected field without changing the other requests.
      const setLive=async name=>{
        await hit(track('locators.spenders').locator('.tf-live'));
        await hit(el('tf-live-dialog').getByRole('button',{name,exact:true}));
      };
      await setLive('Turn on Live');
      await waitForRange('locators.spenders',{from:168,to:tip});
      await waitForRange('locators.inputs',{from:168,to:170});
      await setLive('Turn off Live');await check(168,170);
      await hit(el('tf-global-range'));await hit(ws.locator('.tf-range-reset'));
      await check(0,tip);
      await arm(full,true);await waitForRange('source.block',{from:0,to:tip});
      await arm(full,false);
      await arm(track('locators.inputs'),false);
      await waitForRange('locators.inputs',null);
      assert.deepEqual(await request('locators.outputs'),{from:0,to:tip});
      await arm(track('locators.inputs'),true);await check(0,tip);
      assert.deepEqual(errors,[]);console.log('PASS mixed history and lookup selection',width);return;
    }
    if(stage==='utxo-request'){
      const prior=(await status()).armed;
      await arm(transactions,true);await range(0,100);
      for(const id of transactionIds){
        assert.deepEqual(JSON.parse(await track(id).locator('canvas').getAttribute('data-requested')),{from:0,to:100});
      }
      assert.equal(await current.count(),0);
      assert.equal((await api('table/utxo')).state,'empty');
      await arm(transactions,false);
      for(const id of transactionIds)assert.equal(await track(id).locator('.tf-arm').getAttribute('aria-pressed'),'false');
      await until(async()=>(await status()).armed===prior);
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage.startsWith('engine')){
      const coin=el('tf-coins-dialog');
      const funding='0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9';
      const payment='f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16';
      const inspect=async(txid,vout,state)=>{
        await el('tf-coins-txid').fill(txid);await el('tf-coins-vout').fill(String(vout));
        await hit(coin.getByRole('button',{name:'Check output'}));
        await coin.locator('[data-status="'+state+'"]').waitFor({state:'visible'});
      };
      const result=coin.locator('.tf-locator-result');
      assert.deepEqual(await ids(),base);
      if(stage==='engine-rollback'){
        const prior=await api('table/utxo');
        assert.equal(prior.state,'recovery');assert.equal(prior.recover_to,169);
        assert.deepEqual(prior.coverage,[]);assert.equal(prior.total_sats,undefined);
        assert.equal(prior.undo_review,undefined);
        await toggle('transactions');
        await hit(el('tf-undo-open'));
        const undoBox=el('tf-undo-dialog');await undoBox.waitFor();
        await until(async()=>await el('tf-undo-refresh').isEnabled()&&/Branch changed/.test(await undoBox.innerText()));
        assert(!await el('tf-undo-depth').isVisible());assert(await el('tf-undo-save').isDisabled());
        await screenshot('-recovery');await hit(el('tf-undo-close'));await undoBox.waitFor({state:'hidden'});
        await arm(transactions,true);await range(0,169);await hit(tl.locator('.tf-track-start'));
        const confirm=ws.locator('dialog.tf-track-confirm[open]');await confirm.waitFor();
        await screenshot('-review');
        await hit(confirm.locator('.tf-confirm-start'));await confirm.waitFor({state:'hidden'});
        await until(async()=>(await api('table/utxo')).current);
        const restored=await api('table/utxo');
        assert.equal(restored.height,169);assert.equal(restored.rows,169);
        assert.equal(restored.derived,true);assert.equal(restored.recover_to,undefined);
        assert.equal(restored.undo,prior.undo-1);assert.equal(restored.earliest,prior.earliest);
        assert.equal(restored.undo_limit,prior.undo_limit);assert(restored.undo_review);
        await hit(el('tf-undo-open'));
        await until(async()=>await el('tf-undo-depth').isEnabled());
        assert.equal(await el('tf-undo-earliest').innerText(),String(restored.earliest));
        await screenshot('-restored');
        assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
      }
      const fresh=stage==='engine';
      if(stage==='engine-rebuild'){
        assert.equal((await api('table/utxo')).state,'empty');
        await arm(transactions,true);await range(0,170);await play();
        await until(async()=>Boolean((await api('table/utxo')).current));
      }
      if(fresh){
        for(const id of [...names,...history])await arm(track(id),true);
        await range(0,170);await play();
      }
      const saved=await api('table/utxo');
      assert.equal(saved.derived,true);assert.equal(saved.rows,171);assert.equal(saved.undo,170);
      assert.equal(saved.total_sats,850000000000);assert.equal(saved.sources_through,170);
      assert.equal(saved.current,true);
      assert(!(await api('table/field-run')).tracks.some(t=>t.id==='state.utxo'));
      if(fresh){
        await hit(track('locators.outputs').locator('.tf-track-name'));
        const lookup=el('tf-locator-dialog');
        await el('tf-locator-kind').selectOption('amount');
        for(const [k,v] of Object.entries({height:170,tx:1,child:1}))await el('tf-locator-'+k).fill(String(v));
        await hit(lookup.getByRole('button',{name:'Look up'}));
        await hit(lookup.getByRole('button',{name:'Check UTXO'}));
        await coin.locator('[data-status="unspent"]').waitFor();
        assert.equal(await el('tf-coins-txid').inputValue(),payment);
        assert.equal(await el('tf-coins-vout').inputValue(),'1');
        assert.match(await result.innerText(),/4,000,000,000 sats/);
        await page.keyboard.press('Escape');await coin.waitFor({state:'hidden'});
        assert.match(await lookup.innerText(),/4,000,000,000 sats/);
        await page.keyboard.press('Escape');await lookup.waitFor({state:'hidden'});
      }
      if(fresh){
        await page.goto('/?resolve=1.170.bitcoin',{waitUntil:'domcontentloaded'});
        const pick=ws.getByRole('button',{name:'Check UTXO for output 1',exact:true});
        await hit(pick);
        await coin.locator('[data-status="unspent"]').waitFor();
        assert.equal(await el('tf-coins-txid').inputValue(),payment);
        assert.equal(await el('tf-coins-vout').inputValue(),'1');
        assert.match(await result.innerText(),/4,000,000,000 sats/);
        await screenshot('-explorer');
        await page.keyboard.press('Escape');await coin.waitFor({state:'hidden'});
      }
      await page.goto('/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});
      const card=ws.locator('[data-index-progress="state.utxo"]');await card.waitFor({state:'visible'});
      await until(async()=>/171 unspent/.test(await card.innerText()));
      await screenshot('-overview');
      await hit(card.locator('[data-index-inspect]'));await coin.waitFor();
      assert.match(await card.innerText(),/Chain State/);
      await inspect(funding,0,'absent');await inspect(payment,0,'unspent');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='header-move'){
      const header=track('source.header'),grip=header.locator('.tf-track-drag');
      const before=await api('index/progress');
      const move=async dest=>{
        await hit(grip);
        const dialog=ws.locator('.tf-track-move[open]');
        assert.match(await dialog.innerText(),/Headers still sync first/);
        await dialog.locator('select').selectOption(dest);
        await hit(dialog.getByRole('button',{name:'Move',exact:true}));
        await dialog.waitFor({state:'hidden'});
      };
      assert.deepEqual(await ids(),base);
      assert.equal(await grip.getAttribute('aria-label'),'Move Block Headers');
      // Moving a different field first must preserve the legacy header placement.
      const other=full.locator('.tf-track-drag');
      await other.press('Alt+ArrowDown');
      assert.deepEqual(await ids(),[base[0],base[2],base[1],...base.slice(3)]);
      await other.press('Alt+ArrowUp');
      assert.deepEqual(await ids(),base);
      await grip.press('Alt+ArrowDown');
      assert.deepEqual(await ids(),[base[1],base[0],...base.slice(2)]);
      await grip.press('Alt+ArrowUp');
      assert.deepEqual(await ids(),base);
      if(width>=1000){
        await grip.scrollIntoViewIfNeeded();
        const start=await grip.boundingBox(),end=await other.boundingBox();
        await page.mouse.move(start.x+5,start.y+5);await page.mouse.down();
        await page.mouse.move(end.x+5,end.y+end.height-2,{steps:10});await page.mouse.up();
        assert.deepEqual(await ids(),[base[1],base[0],...base.slice(2)]);
        await grip.press('Alt+ArrowUp');
      }
      await move('sources-after');
      const tail=[...base.slice(1),base[0]];
      assert.deepEqual(await ids(),tail);
      await page.reload();await full.waitFor({state:'attached'});
      if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
      await toggle('blocks');
      assert.deepEqual(await ids(),tail);
      await grip.scrollIntoViewIfNeeded();await screenshot('-moved');
      await move('sources');await checkGroup();
      assert.deepEqual(await ids(),base);
      // A custom category can hold the header display without taking over
      // sync or exposing the category's ordinary range controls for it.
      await hit(ws.getByRole('button',{name:'Add a Timeline category',exact:true}));
      const add=ws.locator('.timeline-add-dialog[open]');
      await add.getByPlaceholder('Name',{exact:true}).fill('Header placement');
      await hit(add.getByRole('button',{name:'Add to timeline',exact:true}));
      const category=draft.locator('[data-track-category]').filter({hasText:'Header placement'});
      await category.waitFor({state:'attached'});
      const group=await category.getAttribute('data-track-group');
      await move(group);await toggle(group);
      assert.equal(await header.evaluate(row=>row.parentElement.dataset.trackChildren),group);
      assert.equal(await category.locator('.tf-arm,.tf-live,.tf-range').count(),0);
      assert.equal(await header.locator('.tf-arm,.tf-live').count(),2);
      await move('sources');assert.deepEqual(await ids(),base);
      const after=await api('index/progress');
      assert.deepEqual(after.header_fields,before.header_fields);
      assert.deepEqual(after.raw_track,before.raw_track);
      assert(!after.raw_run&&!after.field_run?.tracks?.length);
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='raw-move'){
      const move=async dest=>{
        await hit(full.locator('.tf-track-drag'));
        const dialog=ws.locator('.tf-track-move[open]');
        await dialog.locator('select').selectOption(dest);
        await hit(dialog.getByRole('button',{name:'Move',exact:true}));
        await dialog.waitFor({state:'hidden'});
        await checkGroup();
      };
      await arm(full,true);
      await move('sources-after');
      assert.deepEqual(await ids(),['source.header',...base.slice(2),'source.block']);
      await page.reload();
      await full.waitFor({state:'attached'});
      if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
      await toggle('blocks');
      await until(async()=>await rawArm.getAttribute('aria-pressed')==='true');
      assert.deepEqual(await ids(),['source.header',...base.slice(2),'source.block']);
      await move('sources');
      assert.deepEqual(await ids(),base);
      assert.equal(await rawArm.getAttribute('aria-pressed'),'true');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='review-offline'){
      // Withhold the sample bodies. A missing or incomplete local inventory
      // must not promise any downloads while the peer source is disabled.
      await arm(transactions,true);await range(0,170);
      const review=async()=>{
        await hit(tl.locator('.tf-track-start'));
        const confirm=ws.locator('dialog.tf-track-confirm[open]');await confirm.waitFor();
        const plan=await confirm.innerText();
        await hit(confirm.getByRole('button',{name:'Cancel'}));await confirm.waitFor({state:'hidden'});
        return plan;
      };
      const local=await review();
      assert.match(local,/171 unconfirmed locally/);assert.match(local,/Local data only/);
      assert.doesNotMatch(local,/may need download/);
      // Simulate provider changes for review only. Never start a network job.
      let mount=true;
      await page.route('**/api/v1/network',r=>r.fulfill({json:{
        enabled:!mount,table_peer_source:!mount,provider_mode:mount?'mounted-storage':'standalone'
      }}));
      const mounted=await review();
      assert.match(mounted,/mounted Core files/);assert.match(mounted,/171 unconfirmed locally/);
      assert.doesNotMatch(mounted,/may need download/);
      mount=false;
      const peers=await review();
      assert.match(peers,/171 may need download/);assert.match(peers,/Bitcoin peers/);
      assert.equal((await api('table/utxo')).state,'empty');
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='review-local'){
      // Run immediately after the locators exercise. Simulate opening Play
      // before the first periodic local-coverage projection reaches this tab.
      await until(async()=>(await api('index/raw-coverage')).ranges.some(r=>r.from<=168&&r.to>=170));
      await arm(track('locators.inputs'),true);
      await range(168,170);
      await ws.locator('body').evaluate(()=>{
        const controls=timeline.tableControls();
        controls.storedBlocks(null,[]);
        if(controls.verifiedBodies().length)throw Error('Expected an empty initial projection');
      });
      await hit(tl.locator('.tf-track-start'));
      const confirm=ws.locator('dialog.tf-track-confirm[open]');
      await confirm.waitFor();
      const plan=await confirm.locator('.tf-review-fields').innerText();
      assert.match(plan,/3 local/);assert.doesNotMatch(plan,/may need download/);
      await screenshot('-ready');
      await confirm.getByRole('button',{name:'Cancel'}).click();
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='raw-only'){
      await range(170,170);
      await arm(full,true);
      assert.equal((await status()).armed,1);
      await play();
      const result=await status();
      assert.equal(result.state,'ready',result.message);
      assert.equal(result.through,170);
      assert.equal(await full.getAttribute('data-state'),'ready');
      const run=(await api('index/progress')).raw_run;
      assert.equal(run.state,'complete');
      assert.equal(result.message,run.message);
      assert((await api('table/locators')).tracks.every(t=>t.state==='empty'));
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    if(stage==='raw'||stage==='raw-reopen'){
      assert.deepEqual(await ids(),base);
      assert.equal(await blocks.locator('.tf-branch-count').textContent(),String(base.length+1));
      if(width>=1000){
        const divider=el('timeline-divider');
        await divider.press('Shift+ArrowUp');await divider.press('Shift+ArrowUp');
        await screenshot('-group');
      }
      const info=()=>api('index/progress');
      const lookup=track('locators.outputs');
      if(stage==='raw'){
        await range(170,170);
        await hit(rawRange);
        await el('tf-track-from').fill('168');await el('tf-track-to').fill('169');
        await hit(ws.locator('.tf-range-apply'));
        assert.equal(await rawRange.getAttribute('data-local'),'true');
        assert.equal(await lookup.locator('.tf-range').getAttribute('data-local'),'false');
        await arm(full,true);
        assert.equal((await status()).armed,1);
        assert.equal(await rawLive.isEnabled(),true);
        assert.equal(await lookup.locator('.tf-arm').getAttribute('aria-pressed'),'false');
        await hit(disclosure);
        assert(await full.isHidden());
        assert.equal((await status()).armed,1);
        await hit(disclosure);
        assert.equal(await rawArm.getAttribute('aria-pressed'),'true');
        await arm(lookup,true);
        await play();
        const progress=await info(),run=progress.raw_run;
        assert.deepEqual([run.from,run.to,run.through,run.follow],[168,169,169,false]);
        const network=await api('network');
        assert(network.table_peer_selected&&!network.table_peer_source&&!network.enabled);
        assert.equal(network.block_download?.requests||0,0);
        assert(!run.local_only&&run.allow_peers);
        assert(progress.field_run.tracks.find(t=>t.id==='locators.outputs')?.allow_peers);
      }
      await until(async()=>await full.getAttribute('data-state')==='ready');
      assert.equal(await rawArm.getAttribute('aria-pressed'),'true');
      assert.equal((await info()).raw_track.armed,true);
      const saved=await api('table/locators');
      assert.deepEqual(saved.tracks.find(t=>t.id==='locators.outputs').coverage,[{from:170,to:170}]);
      await checkGroup();
      await screenshot('-separate');
      await hit(full.locator('.tf-track-name'));
      const inspector=ws.locator('#timeline-inspector[data-index="blocks"][data-kind="track"]');
      await inspector.waitFor({state:'visible'});
      assert.match(await inspector.innerText(),/Raw blocks/i);
      await until(async()=>/2 blocks saved/.test(await inspector.innerText()));
      assert.equal(await ws.locator('dialog[open]').count(),0);
      await screenshot('-inspector');
      await hit(track('source.header').locator('.tf-track-name'));
      await ws.locator('.sheet-grid').first().waitFor({state:'visible'});
      if(stage==='raw-reopen'){
        await hit(rawArm);
        const prompt=el('tf-retention-dialog');
        await prompt.waitFor();assert.equal(await el('tf-retention-title').textContent(),'Disarm Raw Blocks?');
        await hit(el('tf-retention-cancel'));
        await until(async()=>await rawArm.getAttribute('aria-pressed')==='true');
        await hit(rawArm);await prompt.waitFor();
        await until(()=>el('tf-retention-keep').isEnabled());
        await hit(el('tf-retention-keep'));
        await until(async()=>await rawArm.getAttribute('aria-pressed')==='false');
        assert.equal((await info()).raw_track.armed,false);
        assert.equal(await full.getAttribute('data-state'),'ready');
        assert.deepEqual((await api('table/locators')).tracks,saved.tracks);
      }
      assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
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
        await checkGroup();
        assert.equal(await transactions.count(),1);
        for(const id of ['headers','inputs','outputs','witnesses','script']){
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
        assert.deepEqual(await ids(),base);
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
        const optional='outputs.script_length';
        const add=await field(optional);
        assert.equal(await add.innerText(),'Add track');
        await screenshot('-field');
        await hit(add);await track(optional).waitFor();
        assert.deepEqual(await ids(),[...base,optional]);
        assert.equal(await track(optional).locator('.tf-arm').getAttribute('aria-pressed'),'false');
        const hide=await field(optional);
        assert.equal(await hide.innerText(),'Hide track');
        await hit(hide);
        assert.deepEqual(await ids(),base);
        await hit(transactions.locator('.tf-branch-toggle'));
        assert(await value.isHidden());
        const view=await field('outputs.value_sats');
        assert.equal(await view.innerText(),'View track');
        await hit(view);await value.waitFor();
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
        assert.deepEqual(await ids(),base);
        await screenshot('-extraction');
      }
      await check();assert.deepEqual(errors,[]);console.log('PASS',width,stage);return;
    }
    const dialog=el('tf-locator-dialog');
    if(stage==='source-attach'||stage==='source-detach'){
      // An isolated offline client with headers only. No source path is
      // embedded in the client, test data, or release archives.
      const source=process.env.GATEWAY_READONLY_SOURCE_TEST;
      assert(source&&path.isAbsolute(source));
      assert.equal((await api('settings')).settings.network_disabled,true);
      await page.goto('/?resolve=settings.gateway',{waitUntil:'domcontentloaded'});
      let panel;
      await until(async()=>{
        for(const frame of page.frames())if(await frame.locator('#settings-storage').count()){panel=frame;return true;}
      });
      await hit(panel.locator('[data-settings-section="storage"]').first());
      const input=panel.locator('#gateway-source'),result=panel.locator('#gateway-source-status');
      await input.waitFor({state:'visible'});
      const attach=stage==='source-attach';
      if(attach){
        assert.equal(await input.inputValue(),'');
        await input.fill(source);
      }else{
        assert.equal(await input.inputValue(),source);
        await hit(panel.locator('#gateway-source-clear'));
      }
      await hit(panel.locator('#settings-form button[type="submit"]'));
      await result.getByText(attach?/blocks catalogued/:/No earlier profile connected/).waitFor({timeout:45000});
      assert.equal((await api('settings')).settings.gateway_block_source||'',attach?source:'');
      await result.scrollIntoViewIfNeeded();
      await screenshot('-storage');
      assert.deepEqual(errors,[]);
      console.log('PASS',width,stage,await result.innerText());return;
    }
    if(stage==='source-overview'){
      const info=await api('settings/gateway-source');
      assert(info.connected&&!info.truncated);
      const number=n=>n.toLocaleString('en-GB');
      await page.goto('/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});
      const card=ws.locator('[data-index-progress="blocks"]');
      await card.waitFor({state:'visible'});
      await until(async()=>await card.locator('[role="progressbar"]').first().getAttribute('aria-valuenow')===String(info.count),280);
      assert.match(await card.innerText(),/Available raw blocks/);
      assert((await card.innerText()).includes(number(info.count)+' read-only'));
      assert.match(await card.innerText(),/0 stored in this profile/);
      const feature=ws.locator('[data-feature="block-browsing"]');
      assert.equal(await feature.getAttribute('data-state'),'scoped');
      assert.match(await feature.innerText(),/earlier Gateway archive/);
      assert.equal(await rawArm.getAttribute('aria-pressed'),'false');
      const lane=full.locator('canvas').first();
      if(!(await full.isVisible()))await toggle('blocks');
      await until(async()=>!!(await lane.getAttribute('data-read-only')));
      assert.deepEqual(JSON.parse(await lane.getAttribute('data-read-only')),info.ranges);
      assert.deepEqual(JSON.parse(await lane.getAttribute('data-coverage')),[]);
      assert((await el('timeline-viewport-label').textContent()).includes(number(info.count)+' read-only'));
      await screenshot('-available');
      await hit(full.locator('.tf-track-name'));
      const inspector=ws.locator('#timeline-inspector[data-index="blocks"][data-kind="track"]');
      await inspector.waitFor({state:'visible'});
      assert.match(await inspector.innerText(),/Earlier Gateway archive/);
      assert.match(await inspector.innerText(),/Available raw blocks/);
      assert((await inspector.innerText()).includes(number(info.count)+' read-only'));
      await screenshot('-inspector');
      assert.deepEqual(errors,[]);
      console.log('PASS Overview, checklist, Timeline, Inspector',width,info.count);return;
    }
    if(stage==='source-build'){
      assert.equal((await api('settings')).settings.network_disabled,true);
      const one=await api('table/blocks?from=170&to=170');
      assert.equal(one.rows[0].transaction_count,2);
      assert.equal(one.rows[0].body_source,'Earlier Gateway (read-only)');
      await el('timeline-viewport-label').filter({hasText:/Stored bodies 0 in this profile/}).waitFor({state:'attached'});
      assert.equal(await rawArm.getAttribute('aria-pressed'),'false');
      for(const name of names)await arm(track(name),true);
      await arm(transactions,true);
      await range(0,170);
      await hit(tl.locator('.tf-track-start'));
      const box=ws.locator('dialog.tf-track-confirm[open]');
      await box.waitFor({timeout:30000});
      const text=await box.innerText();
      assert.match(text,/Earlier Gateway blocks \(read-only\)/);
      assert.match(text,/171 estimated local/);
      assert.doesNotMatch(text,/may need download|unconfirmed locally/);
      await screenshot('-review');
      await hit(box.locator('.tf-confirm-start'));
      await box.waitFor({state:'hidden'});
      await until(async()=>['complete','ready'].includes((await status()).state));
      const coins=await api('table/utxo');
      assert.equal(coins.height,170);
      assert.equal(coins.rows,171);
      assert.equal(coins.total_sats,850000000000);
    }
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
    if(stage==='source-build'||stage==='source-reopen'){
      const result=dialog.locator('.tf-locator-result');
      assert.match(await result.innerText(),/Earlier Gateway blocks \(read-only\)/);
      await hit(dialog.getByRole('button',{name:'Verify full block'}));
      await dialog.getByText(/Checked the full block/).first().waitFor();
      assert.match(await result.innerText(),/4,000,000,000 sats/);
    }
    assert.equal(info.stride,3);
    assert.deepEqual(info.tracks.map(s=>s.state),names.map(key=>stage==='just-output'&&key!=='locators.outputs'?'empty':'ready'));
    if(stage==='just-output'){
      assert.equal(await dialog.getByRole('button',{name:'Find spending input'}).count(),0);
      assert((await dialog.locator('.tf-locator-result').innerText()).includes('Finding the spending input requires Spends'));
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
