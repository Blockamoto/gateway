'use strict';
// Called only by test-table-track-connected.py --index-tabs. The first
// launch starts with no primary, lookup or calculation. The second
// launch withholds the original block files and opens a new browser.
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
async function check(browser){
  assert.equal((await api('runtime/ping')).pid,expected);
  const net=await api('network');
  assert(net.enabled&&net.connected>0&&!net.headers_user_paused);
  const errors=[],writes=[];
  const context=await browser.newContext({baseURL:base.origin,viewport:{width,height:860},hasTouch:touch,isMobile:touch,
    reducedMotion:'reduce',serviceWorkers:'block'});
  await context.route('**/*',route=>{
    const req=route.request();
    if(req.method()==='POST'&&req.url().includes('/api/v1/table/')){
      const payload=req.postDataJSON();
      if(!['describe','sources','filter','resume','read','catalogue'].includes(payload?.action))
        writes.push({path:new URL(req.url()).pathname,action:payload?.action,field:payload?.field});
    }
    const u=new URL(route.request().url());
    return u.origin===base.origin||u.protocol==='blob:'?route.continue():route.abort();
  });
  const page=await context.newPage(),ws=page.frameLocator('#indexes-module');
  page.on('pageerror',e=>errors.push(e.message));
  page.setDefaultTimeout(22000);
  const setup=page.locator('#gateway-setup[open] #setup-close');
  await page.addLocatorHandler(setup,()=>setup.click());
  const el=k=>ws.locator('#tf-'+k),modal=el('library'),list=el('library-list');
  const hit=async locator=>{
    await locator.evaluate(n=>n.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'}));
    await(touch?locator.tap():locator.click());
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
  const entry=k=>el('index-tab-'+k),sheet=el('index-sheet');
  const member=id=>ws.locator('[role=tab][data-index-id="'+id+'"]');
  const main=el('index-main');
  const raw='outputs.value_sats',script='outputs.script_pubkey',cumulative='custom:blocks:cumulative output sats';
  const open=async()=>{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await el('index-add-tab').waitFor();
  };
  const state=key=>ws.locator('#tf-index-sheet[data-state="'+key+'"]').waitFor();
  async function create(track,group,name,automatic){
    const button=el('index-add-tab');
    const rect=await button.boundingBox();
    assert(rect&&rect.width>0&&rect.height>0);
    const x=rect.x+rect.width/2,y=rect.y+rect.height/2;
    if(touch)await page.touchscreen.tap(x,y);else await page.mouse.click(x,y);
    await entry('level').selectOption(group);
    await entry('field').selectOption(track);
    await entry('name').fill(name);
    if(!automatic)await entry('automatic').uncheck();
    await hit(entry('save'));await state('empty');
    assert.match(await entry('empty').innerText(),/Waiting for data/);
    await hit(main);
  }
  const screenshot=async name=>{
    const out=process.env.GATEWAY_INDEX_SHOTS;
    if(out)await page.screenshot({path:path.join(out,name+'-'+width+'.png')});
  };
  const tracks=ws.locator('.tf-tracks');
  async function build(){
    const collapse=ws.locator('#timeline-collapse');
    if(await collapse.getAttribute('aria-expanded')!=='true')await hit(collapse);
    for(const name of ['blocks','transactions','outputs']){
      const toggle=tracks.locator('[data-track-group="'+name+'"] .tf-branch-toggle');
      if(await toggle.getAttribute('aria-expanded')!=='true')await hit(toggle);
    }
    const editor=ws.locator('.tf-range-editor');
    await hit(el('global-range'));await editor.waitFor();
    await el('track-from').fill('0');await el('track-to').fill('170');
    await hit(editor.locator('.tf-range-apply'));await editor.waitFor({state:'hidden'});
    for(const name of [raw,script,cumulative]){
      const row=tracks.locator('[data-track-id="'+name+'"]');
      await hit(row.locator('.tf-arm'));
    }
    assert.equal(await tracks.locator('.tf-arm[aria-pressed=true]').count(),3);
    const panel=ws.locator('.tf-track-confirm[open]');
    await hit(ws.locator('.tf-track-start'));await panel.waitFor();
    const notes=await panel.locator('.tf-review-secondary').allTextContents();
    assert.equal(notes.length,2,JSON.stringify(notes));
    assert.match(notes.join(' '),/Amounts/);assert.match(notes.join(' '),/Through block/);
    assert(!notes.join(' ').includes('Scripts'));
    assert.deepEqual(writes,[]);
    await screenshot('review');
    await hit(panel.locator('.tf-confirm-start'));await panel.waitFor({state:'hidden'});
    const until=Date.now()+120000;
    while(true){
      const stat=await tracks.evaluate(()=>timeline.tableControls().stats());
      if(!stat.busy&&stat.state==='ready')break;
      if(!stat.busy&&['error','blocked','stopped'].includes(stat.state)||Date.now()>until)
        throw Error('Start did not complete. '+stat.message);
      await page.waitForTimeout(100);
    }
    const keys=writes.filter(r=>r.action==='build').map(r=>r.field);
    assert(keys.includes('value_sats')&&keys.includes('Cumulative output sats'),JSON.stringify(keys));
    assert(!keys.includes('script_pubkey'));
    if(await collapse.getAttribute('aria-expanded')==='true')await hit(collapse);
  }
  async function sparse(){
    if(stage==='save'){
      // First save only positions. Add amounts to the outer two ranges from
      // the actual editor. "Amounts" should auto-build on the first save and
      // update on the second, independently of the complete long run.
      const first=await api('table/bitcoin-fields',{from:0,to:170,previous:'',fields:['header','transactions','outputs']});
      assert.equal(first.state,'ready');
      await open();
      await hit(el('index'));await hit(el('source-tab'));
      await el('source-coverage').filter({hasText:'Verified'}).waitFor();
      await el('source-mode').selectOption('backfill');
      await el('source-value_sats').check();
      for(const [a,b] of [[0,39],[110,170]]){
        await el('source-from').fill(String(a));await el('source-to').fill(String(b));
        await hit(el('source-save'));await hit(el('source-confirm'));
        await el('source-message').filter({hasText:/Only available|Saved and verified/}).waitFor();
        await el('source-coverage').filter({hasText:'Gaps'}).waitFor();
        assert.match(await el('source-message').textContent(),/Only available/);
      }
      await page.keyboard.press('Escape');await el('index-dialog').waitFor({state:'hidden'});
    }
    await hit(member(raw));await state('ready');
    const selector=entry('source');
    const partial=selector.locator('option').filter({hasText:'Partial'}).first();
    await partial.waitFor({state:'attached'});
    await selector.selectOption(await partial.getAttribute('value'));
    await entry('note').filter({hasText:'Partial coverage'}).waitFor();
    const note=await entry('note').textContent();
    assert.match(note,/0–39/);assert.match(note,/110–170/);
    await entry('mode').selectOption('exact');await entry('lower').fill('420');await hit(entry('search'));
    await entry('status').filter({hasText:'0 matches in checked blocks'}).waitFor();
    assert.equal(await entry('grid').getAttribute('data-mode'),'index');
    assert.match(await entry('note').textContent(),/Only saved rows/);
    await screenshot('sparse');
    await hit(main);
  }
  async function checkTab(id,value){
    await hit(member(id));await state('ready');
    await entry('grid').locator('.ti-key').first().waitFor();
    if(id===cumulative)assert.match(await entry('note').innerText(),stage==='save'?/Replayed/:/not replayed/);
    await entry('mode').selectOption('exact');
    await entry('lower').fill(value);
    await hit(entry('search'));
    const row=entry('grid').locator('tbody tr').filter({hasText:value});
    await row.first().waitFor();assert.equal(await row.count(),1);
    assert.equal(await entry('grid').getAttribute('data-mode'),'index');
    assert.equal(await row.locator('.ti-key').textContent(),value);
    assert.match(await row.innerText(),/170/);
    await screenshot(id===raw?'amount':'total');
    if(id===raw){
      await hit(row.locator('button'));
      const output=ws.getByRole('table',{name:'Outputs',exact:true}).locator(':scope > tbody > tr[aria-current=true][data-position="1"]');
      await output.waitFor();
      assert.match(await output.innerText(),/4,000,000,000/);
    }else await hit(main);
  }
  try{
    await open();
    let packet;
    if(stage==='save'){
      assert.equal((await api('table/secondary',{action:'sources'})).sources.length,0);
      const plain=await exportBook();
      await create(raw,'outputs','Amounts',true);
      await create(script,'outputs','Scripts',false);
      const justTabs=await exportBook();
      assert.equal(justTabs.fingerprint,plain.fingerprint);
      assert(justTabs.packageHash&&justTabs.packageHash!==plain.packageHash);
      await hit(el('field-menu'));await hit(el('open-library'));
      await el('library-search').fill('Output sats');
      await hit(list.getByRole('checkbox',{name:'Blocks / Cumulative output sats',exact:true}));
      await hit(el('library-add'));await modal.waitFor({state:'hidden'});
      await create(cumulative,'blocks','Through block',true);
      packet=await exportBook();
      assert.equal(packet.recipe.indexes.length,3);
      assert.deepEqual(packet.recipe.indexes.map(x=>x.enabled),[true,false,true]);
      assert(packet.recipe.indexes.every(d=>Object.keys(d).sort().join(',')==='enabled,name,track'));
      await fs.writeFile(fixture,JSON.stringify(packet),{flag:'wx'});
      await importBook(plain);assert.equal(await member(raw).count(),0);
      const tampered=structuredClone(packet);
      tampered.recipe.indexes[1].enabled=true;
      await hit(el('recipe'));await el('file').setInputFiles({name:'other.table.json',
        mimeType:'application/json',buffer:Buffer.from(JSON.stringify(tampered))});
      await el('recipe-editor').getByRole('alert').filter({hasText:'package has changed'}).waitFor();
      await page.keyboard.press('Escape');
      assert.equal(await member(raw).count(),0);
    }else packet=JSON.parse(await fs.readFile(fixture,'utf8'));
    await importBook(packet);assert.deepEqual(await exportBook(),packet);
    await open();
    await member(raw).waitFor();await member(cumulative).waitFor();
    assert.equal(await tracks.locator('.tf-arm[aria-pressed=true]').count(),0);
    assert.deepEqual(writes,[]);
    if(stage==='save'){
      await hit(member(cumulative));await state('empty');
      assert.match(await entry('empty').innerText(),/Genesis/);
      await screenshot('empty');await hit(main);
      await build();
    }else{
      const primary=(await api('table/segments')).runs;
      assert(primary.length);
      for(const initial of primary){
        let row=initial;
        while(row.state==='resume'){
          const before=row.checked_segments;
          row=await api('table/segments',{action:'resume',id:row.id,previous:row.revision});
          assert.equal(row.id,initial.id);
          assert.equal(row.revision,initial.revision);
          assert(row.checked_segments>before,JSON.stringify({before,after:row.checked_segments,
            segments:row.segments,state:row.state,from:row.from,through:row.through,message:row.message}));
        }
        assert.equal(row.state,'ready',row.message);
        assert.equal(row.checked_segments,row.segments);
        assert.equal(row.verified_through,initial.to);
      }
    }
    await checkTab(raw,'4000000000');
    await checkTab(cumulative,'860000000000');
    await hit(member(script));await state('none');
    await hit(entry('search'));await entry('grid').locator('.ti-key').first().waitFor();
    assert.equal(await entry('grid').getAttribute('data-mode'),'scan');
    await hit(main);await sparse();
    if(stage==='reopen')assert.deepEqual(writes,[]);
    assert.equal((await api('network')).block_download?.responses||0,net.block_download?.responses||0);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,stage,'portable definitions before data, no writes on import, automatic amount and cumulative indexes, manual script scan, sparse fixed coverage');
  }catch(error){
    await screenshot('failed-'+stage).catch(()=>{});
    console.error('Sheet',String(await sheet.innerText({timeout:500}).catch(()=>null)).slice(0,500));
    console.error('Errors',errors.slice(-3),'writes',writes.slice(-6));
    throw error;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
