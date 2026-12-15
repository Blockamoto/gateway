'use strict';
// NODE_PATH must include Playwright. The default suite uses only intercepted
// requests. An integration run requires an explicit disposable server and PID.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');
const shell=path.join(__dirname,'../ui/shell');
const markup=fs.readFileSync(path.join(shell,'indexes.html'),'utf8');
const assets=Array.from(markup.matchAll(/<script src="\/shell\/([^"]+\.js)"/g),m=>m[1])
  .filter(k=>k.startsWith('table-')||k==='bitcoin-sheet.js'||k==='sheet-sizing.js');
const endpoint='/api/v1/table/secondary',origin='http://secondary.test';
const server=process.env.GATEWAY_SECONDARY_TEST_URL;
const pid=Number(process.env.GATEWAY_TRACK_TEST_PID);
const amount='value_sats',tx='outputs';
const source={kind:'bitcoin',revision:'a'.repeat(64)};
const loc={height:170,block_hash:'b'.repeat(64),tx_index:1,output_index:0};
const index=(state,etag,parts=2)=>({table:tx,field:amount,state,etag,parts,total_parts:2,
  rows:12,keys:12,bytes:800,types:['integer','text','boolean']});
const entry=(kind,value,row=0)=>({key:{kind,value},part:0,row,location:{...loc,output_index:row}});
function selectors(root){
  const el=k=>root.locator('#tf-secondary-'+k);
  const click=k=>el(k).click();
  const choose=(k,value)=>el(k).selectOption(value);
  const state=key=>root.locator('#tf-secondary-page[data-state="'+key+'"]').waitFor();
  const result=mode=>root.locator('#tf-secondary-results[data-mode="'+mode+'"]').waitFor();
  return {el,click,choose,state,result};
}
async function fit(el){
  for(const item of ['page','form','summary']){
    const size=await el(item).evaluate(node=>{
      const r=node.getBoundingClientRect();
      const modal=node.closest('dialog');
      return [r.x,r.right,innerWidth,node.scrollWidth-node.clientWidth,modal.scrollWidth-modal.clientWidth];
    });
    assert(size[0]>=-1&&size[1]<=size[2]+1&&size[3]<=2&&size[4]<=2,item+' '+size);
  }
}
async function fixture(browser,width){
  const context=await browser.newContext({viewport:{width,height:820},hasTouch:width<600,serviceWorkers:'block'});
  const page=await context.newPage(),errors=[],requests=[];
  page.setDefaultTimeout(7000);
  page.on('pageerror',e=>errors.push(e.message));
  let saved,hold=true,release,failure=false,delayed,unblock,stale=true;
  const gate=new Promise(resolve=>{release=resolve;});
  const sources=[{...source,name:'Bitcoin data',state:'ready'},
    {kind:'calculation',name:'Saved formula',state:'ready',id:'c',revision:'c'.repeat(64)},
    {kind:'live-calculation',name:'Replayed formula',state:'ready',id:'d',revision:'d'.repeat(64)},
    {kind:'segments',name:'Pending range',state:'resume',id:'e',revision:'e'.repeat(64)},
    {kind:'live',name:'Expired',state:'stale',id:'f',revision:'f'.repeat(64)},
    {kind:'hashes',name:'Incomplete set',state:'partial',revision:'0'.repeat(64)}].map(s=>({...s,from:0,to:170}));
  const unusual='<img src=x onerror=alert(1)>';
  const orphan={...index('stale','unused'),table:'No longer saved',field:unusual};
  const describe=s=>({source:s,from:0,to:170,indexes:s.kind==='bitcoin'&&saved?[saved]:s.kind==='hashes'&&stale?[orphan]:[],
    fields:s.kind==='bitcoin'?{outputs:[amount,'spendable','script_pubkey'],header:['height','block_hash']}:
      Object.fromEntries([['__proto__',['constructor',unusual]]])});
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin)return route.abort();
    if(url.pathname==='/')return route.fulfill({contentType:'text/html',body:
      '<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
      '<section id="workspace-table-panel"></section>'});
    if(url.pathname!==endpoint)return route.abort();
    try{
      assert.equal(req.method(),'POST');assert.equal(req.headers()['content-type'],'application/json');
      const data=req.postDataJSON();requests.push(data);
      const respond=json=>route.fulfill({json:data.action==='filter'?{...json,from:0,to:170,source:data.source,
        table:data.table,field:data.field,query:'opaque-query'}:json});
      if(data.action==='sources')return respond({sources});
      const s=sources.find(s=>s.revision===data.source.revision);
      assert(s&&['ready','partial'].includes(s.state));
      assert.deepEqual(data.source,{kind:s.kind,...(s.id?{id:s.id}:{}),revision:s.revision});
      if(data.action==='describe')return respond(describe(s));
      if(data.action==='filter'){
        assert.equal(data.limit,10);
        if(delayed){await delayed;return route.abort().catch(()=>{});}
        if(failure)return route.fulfill({status:409,json:{error:'Unable to check the saved keys. Rebuild this secondary index.'}});
        if(s.state==='partial')return respond({mode:'scan',partial:true,rows:[],total:0});
        const mode=saved?.state==='ready'?'index':'scan';
        if(data.lower||data.upper){
          const {kind,value}=data.lower||data.upper;
          return respond({mode,rows:[entry(kind,value)]});
        }
        if(data.cursor){
          assert.equal(data.cursor,'opaque-token');
          return respond({mode,rows:[entry('text','0001',10),entry('boolean','false',11)]});
        }
        return respond({mode,rows:Array.from({length:10},(_,i)=>entry('integer',String(i),i)),next:'opaque-token'});
      }
      if(s.kind==='hashes'){
        assert.deepEqual([data.table,data.field,data.previous,data.action],[orphan.table,orphan.field,orphan.etag,'remove']);
        stale=false;return respond(describe(s));
      }
      assert.deepEqual([data.table,data.field],[tx,amount]);
      assert.equal(data.previous,saved?.etag||'');
      if(data.action==='build'){
        if(saved&&hold){await gate;return route.abort().catch(()=>{});}
        if(!saved)saved=index('updating','first',1);
        else if(data.repair){saved=index('updating','repair-step',1);failure=false;}
        else if(saved.etag==='repair-step')saved=index('ready','repaired');
        else saved=index('ready','complete');
      }else if(data.action==='remove')saved=null;
      else throw Error('Unexpected action');
      return respond(describe(s));
    }catch(e){errors.push(e.message);return route.fulfill({status:500,json:{error:e.message}});}
  });
  try{
    await page.goto(origin);
    for(const name of ['style','table-formulas','table-controls','table-secondary'])
      await page.addStyleTag({path:path.join(shell,name+'.css')});
    for(const asset of assets)await page.addScriptTag({path:path.join(shell,asset)});
    await page.evaluate(()=>{
      // Use the real Index dialog and row renderer. Only replay authority
      // and the saved source HTTP answers come from the fixture.
      const mount=GatewayTableSecondary.mount;
      GatewayTableSecondary.mount=props=>window.api=mount({...props,checked:()=>['d'.repeat(64)],
        render:(rows,grid,open)=>{window.canOpen=open;return props.render(rows,grid,open);}});
      const root=document.createElement('section');root.id='indexed-fields-panel';root.className='table-source-view';
      GatewayTableFields.mount({document,root});
      GatewayTableFields.mountToolbar({panel:document.querySelector('#workspace-table-panel'),bitcoin:root});
    });
    await page.locator('#tf-index').click();
    const {el,click,choose,state,result}=selectors(page);
    assert.equal(requests.length,0);
    await click('tab');await state('none');
    assert.deepEqual(requests.map(r=>r.action),['sources','describe']);
    assert.equal(await el('field').inputValue(),amount);
    assert.equal(await el('type').inputValue(),'integer');
    await fit(el);await click('search');await result('scan');
    assert.equal(await el('grid').locator('tbody tr').count(),10);
    assert(await page.evaluate(()=>canOpen()));
    await click('next');await el('position').filter({hasText:'Page 2'}).waitFor();
    assert.match(await el('grid').innerText(),/0001.*text/);
    await click('prev');await el('position').filter({hasText:'Page 1'}).waitFor();
    await choose('mode','range');assert(await el('results').isHidden());
    assert(!await page.evaluate(()=>canOpen()));await fit(el);
    await el('lower').fill('25');await el('upper').fill('25');await choose('upper-open','open');await click('search');
    await el('status').filter({hasText:'inclusive'}).waitFor();
    await choose('upper-open','closed');
    await el('lower').fill('-7');await el('upper').fill('9007199254740993');
    await choose('lower-open','open');await choose('order','desc');await click('search');await result('scan');
    assert.deepEqual(requests.at(-1),{action:'filter',source,table:tx,field:amount,limit:10,reverse:true,
      lower:{kind:'integer',value:'-7'},upper:{kind:'integer',value:'9007199254740993'},lower_open:true,upper_open:false});
    await el('lower').fill('');await choose('upper-open','open');await click('search');await result('scan');
    assert.equal(requests.at(-1).lower,undefined);assert.equal(requests.at(-1).upper_open,true);
    await choose('mode','exact');await el('lower').fill('0001');await click('search');
    await el('status').filter({hasText:'leading zeros'}).waitFor();
    await choose('type','text');await fit(el);await click('search');await result('scan');
    const exact=requests.at(-1);
    assert.deepEqual(exact.lower,{kind:'text',value:'0001'});assert.deepEqual(exact.upper,exact.lower);
    await el('lower').fill('');await click('search');await result('scan');
    assert.equal(requests.at(-1).lower.value,'');
    await choose('type','boolean');await choose('lower-boolean','false');await click('search');await result('scan');
    assert.deepEqual(requests.at(-1).lower,{kind:'boolean',value:'false'});
    assert(!requests.some(r=>r.action==='build'));
    delayed=new Promise(resolve=>{unblock=resolve;});
    const pending=page.waitForRequest(r=>r.url().endsWith(endpoint));
    await click('search');await pending;await click('stop');unblock();delayed=null;
    await el('status').filter({hasText:'cancelled'}).waitFor();assert(await el('results').isHidden());
    await click('build');await el('page').locator('progress[value="1"]').waitFor();
    await click('cancel');await state('updating');hold=false;release();await fit(el);
    assert.equal(await el('mode').inputValue(),'exact');assert.equal(await el('lower-boolean').inputValue(),'false');
    await click('build');await state('ready');await click('search');await result('index');
    failure=true;await click('search');await state('damaged');
    assert(await el('results').isHidden());assert.match(await el('status').innerText(),/Rebuild/);
    await click('build');await fit(el);await click('confirm');await state('ready');
    assert.equal(requests.at(-2).repair,true);assert.equal(requests.at(-2).previous,'complete');
    assert.equal(requests.at(-1).repair,undefined);assert.equal(requests.at(-1).previous,'repair-step');
    await choose('table','header');await state('none');await choose('saved','0');await state('ready');
    assert.equal(await el('field').inputValue(),amount);
    await click('remove');await click('keep');assert(saved);
    await click('remove');await click('confirm');await state('none');assert(!saved);
    assert.equal(requests.at(-1).previous,'repaired');
    await choose('source','1');await state('none');
    assert.match(await el('context').innerText(),/Saved only.*not replayed/);
    assert.equal(await el('table').inputValue(),'__proto__');await choose('field',unusual);
    await click('search');await result('scan');assert.equal(requests.at(-1).field,unusual);
    assert.equal(await el('page').locator('img').count(),0);
    await choose('source','2');await state('none');assert.match(await el('context').innerText(),/Replayed/);
    const last=requests.length;
    for(const i of ['3','4']){
      await choose('source',i);await el('status').filter({hasText:'Recheck'}).waitFor();
      assert(await el('form').isHidden());assert.equal(requests.length,last);
    }
    await choose('source','5');await state('none');assert.match(await el('context').innerText(),/Partial/);
    await click('search');await result('scan');
    assert.match(await el('position').innerText(),/No matching saved rows in checked blocks/);
    await choose('saved','0');await state('stale');assert(await el('form').isHidden());assert(await el('build').isHidden());
    await click('remove');await fit(el);await click('confirm');await state('none');assert(!stale);
    assert(await el('saved').isHidden());assert.equal(await el('page').locator('img').count(),0);
    await page.evaluate(()=>{api.suspend();api.lock(true);});assert(await el('tab').isDisabled());
    assert(await el('page').isHidden());assert.deepEqual(errors,[]);
    console.log('PASS secondary UI fixture',width,'typed filters, cursors, cancellation, repair, source state and layout');
  }finally{release();unblock?.();await context.close();}
}
async function integration(browser){
  const base=new URL(server);
  assert(base.protocol==='http:'&&base.hostname==='127.0.0.1'&&base.port&&Number.isSafeInteger(pid)&&pid>0);
  const checkServer=async()=>{
    const ping=await fetch(new URL('/api/v1/runtime/ping',base),{redirect:'error'});
    assert.equal((await ping.json()).pid,pid,'Expected the temporary test process');
  };
  await checkServer();
  for(const width of [1360,320]){
    const touch=width===320,errors=[],writes=[];
    const context=await browser.newContext({baseURL:base.origin,viewport:{width,height:860},isMobile:touch,
      hasTouch:touch,reducedMotion:'reduce',serviceWorkers:'block'});
    await context.route('**/*',route=>{
      const u=new URL(route.request().url());
      return u.origin===base.origin||u.protocol==='blob:'?route.continue():route.abort();
    });
    const page=await context.newPage(),ws=page.frameLocator('#indexes-module');
    page.setDefaultTimeout(22000);
    page.on('pageerror',e=>errors.push(e.message));
    page.on('request',r=>{
      if(!r.url().endsWith(endpoint))return;
      const body=r.postDataJSON();
      if(['build','remove'].includes(body.action))writes.push(body);
    });
    const setup=page.locator('#gateway-setup[open] #setup-close');
    await page.addLocatorHandler(setup,()=>setup.click());
    const {el,choose,state,result}=selectors(ws);
    const hit=async target=>{
      await target.evaluate(node=>node.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'}));
      await (touch?target.tap():target.click());
    };
    const click=key=>hit(el(key));
    const response=action=>page.waitForResponse(r=>r.url().endsWith(endpoint)&&r.request().postDataJSON().action===action)
      .then(async r=>{const data=await r.json();assert(r.ok(),data.error);return data;});
    const open=async expected=>{
      await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
      await hit(ws.locator('#tf-index'));
      const loading=response('sources');
      await click('tab');
      const {sources}=await loading;
      const primary=sources.find(s=>s.kind==='bitcoin'&&s.state==='ready');
      assert(primary&&primary.from===0&&primary.to===170,'Expected throwaway Bitcoin data from 0 through 170');
      await state(expected);
      assert.equal(Number(await el('source').inputValue()),sources.indexOf(primary));
      assert.equal(await el('table').inputValue(),tx);
      assert.equal(await el('field').inputValue(),amount);
      assert.equal(await el('table').locator('option:checked').textContent(),'Outputs');
      assert.equal(await el('field').locator('option:checked').textContent(),'Value (sats)');
      assert.equal(await el('field').locator('option[value=tx_index]').textContent(),'TX index');
      await fit(el);
      return sources;
    };
    const find=async mode=>{
      const finding=response('filter');
      await click('search');
      const data=await finding;
      assert.equal(data.mode,mode);await result(mode);
      assert(Number.isSafeInteger(data.total)&&data.total>=data.rows.length);
      assert.equal(data.missing,0);
      await el('position').filter({hasText:data.total?data.total.toLocaleString('en-US')+
        (data.total===1?' match':' matches'):'No matching saved rows'}).waitFor();
      if(!data.total){
        assert.deepEqual(data.rows,[]);assert(!data.next);
        assert.equal(await el('grid').locator('tbody tr').count(),0);
        return [];
      }
      const grid=el('grid');
      const values=await grid.evaluate(t=>{
        const heads=Array.from(t.querySelectorAll('th'),th=>th.textContent);
        return Array.from(t.querySelectorAll('tbody tr'),r=>['Value','Block'].map(col=>r.cells[heads.indexOf(col)]?.textContent));
      });
      assert.deepEqual(values,data.rows.map(r=>[r.key.value,String(r.location.height)]));
      await fit(el);
      return data.rows;
    };
    const build=async()=>{
      await checkServer();await state('none');await click('build');await state('ready');
    };
    const remove=async()=>{
      await checkServer();await click('remove');await click('confirm');await state('none');
    };
    const amounts=async mode=>{
      await choose('mode','range');
      await el('lower').fill('1000000000');await el('upper').fill('5000000000');
      await choose('upper-open','open');await choose('order','desc');
      const rows=await find(mode);
      assert.deepEqual(rows.map(r=>[r.key.kind,r.key.value,r.location.height,r.location.tx_index,r.location.output_index]),
        [['integer','4000000000',170,1,1],['integer','1000000000',170,1,0]]);
      return rows;
    };
    try{
      await open('none');
      const page1=await find('scan');assert.equal(page1.length,10);
      assert.match(await el('position').textContent(),/173 matches/);
      await click('next');await el('position').filter({hasText:'Page 2'}).waitFor();
      await click('prev');await el('position').filter({hasText:'Page 1'}).waitFor();
      const grid=el('grid'),column=key=>grid.locator('thead [data-col-key="'+key+'"]');
      await hit(column('height').locator('.sheet-filter'));
      const popup=ws.locator('.rv-filter:popover-open');
      await popup.getByLabel('Block minimum').fill('160');
      await hit(popup.getByRole('button',{name:'Apply Block'}));
      await el('position').filter({hasText:'13 matches'}).waitFor();
      await hit(column('txid').locator('.tc-button'));
      await hit(ws.locator('.tc-pop:popover-open').getByRole('button',{name:'Hide column'}));
      const visible=await grid.evaluate(g=>Array.from(g.tHead.rows[0].cells)
        .filter(c=>!c.hidden&&c.dataset.colKey!=='inspect').map(c=>c.dataset.colKey));
      assert(!visible.includes('txid'));
      const wait=page.waitForEvent('download');
      await click('export-json');
      const file=await wait,parts=[];
      for await(const part of await file.createReadStream())parts.push(part);
      await file.delete();
      const resultFile=JSON.parse(Buffer.concat(parts).toString('utf8'));
      assert.equal(resultFile.rows.length,13);assert.deepEqual(resultFile.metadata.columns,visible);
      for(const row of resultFile.rows){
        assert(row.height>=160&&row.height<=170);
        assert.deepEqual(Object.keys(row),visible);
      }
      await click('export-clear');await el('position').filter({hasText:'173 matches'}).waitFor();
      await choose('mode','exact');
      await el('lower').fill('420');
      await find('scan');
      const scan=await amounts('scan');
      assert.deepEqual(writes,[]);
      await build();assert.deepEqual(await find('index'),scan);
      await choose('mode','exact');await el('lower').fill('420');
      assert.deepEqual(await find('index'),[]);
      await el('lower').fill('5000000000');
      assert.equal((await find('index')).length,10);
      assert.match(await el('position').textContent(),/171 matches/);
      assert.deepEqual(await amounts('index'),scan);
      const sources=await open('ready');
      assert.deepEqual(await amounts('index'),scan);
      await remove();
      const calc=sources.find(s=>s.kind==='calculation'&&s.state==='ready'&&s.from===0&&s.to===170);
      assert(calc,'Expected a saved calculation in the temporary profile');
      await choose('source',String(sources.indexOf(calc)));await state('none');
      assert.match(await el('context').innerText(),/Saved only.*not replayed/);
      await choose('table','blocks');await choose('field','Cumulative output sats');
      await choose('mode','exact');await el('lower').fill('860000000000');
      const cumulative=await find('scan');
      assert.deepEqual(cumulative.map(r=>[r.key.value,r.location.height]),[['860000000000',170]]);
      await build();assert.deepEqual(await find('index'),cumulative);
      assert.match(await el('context').innerText(),/Saved only.*not replayed/);
      await remove();
      await choose('source',String(sources.findIndex(s=>s.kind==='bitcoin')));await state('none');
      await amounts('scan');
      await hit(el('grid').locator('tbody tr').first().getByRole('button',{name:'Show this position in Table',exact:true}));
      await el('page').waitFor({state:'hidden'});
      await ws.getByRole('table',{name:'Outputs',exact:true}).locator(':scope > tbody > tr[data-position="1"][aria-current=true]').waitFor();
      assert.deepEqual(writes.filter(w=>w.action==='remove').map(w=>w.field),[amount,'Cumulative output sats']);
      assert.deepEqual(errors,[]);
      console.log('PASS secondary connected',width,'0–170, indexed and scanned rows, reload, calculation, Table links and removal');
    }catch(e){
      console.error(width,await el('status').textContent({timeout:1000}).catch(()=>''),errors);
      throw e;
    }finally{await context.close();}
  }
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{
    for(const width of [1360,320])await fixture(browser,width);
    if(server)await integration(browser);
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
