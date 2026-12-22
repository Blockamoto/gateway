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
      if(!['describe','sources','filter','verify','read','catalogue'].includes(payload?.action))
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
    assert.equal(await entry('automatic').isChecked(),false);
    if(automatic)await entry('automatic').check();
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
    // A background build can run without any browser write to /secondary.
    const {rows:saved}=await api('table/lookups');
    const keys=saved.filter(s=>s.index.state==='ready'&&s.available).map(s=>s.index.field);
    assert(keys.includes('value_sats')&&keys.includes('Cumulative output sats'),JSON.stringify(saved));
    assert(!keys.includes('script_pubkey'));
    if(await collapse.getAttribute('aria-expanded')==='true')await hit(collapse);
  }
  async function receive(button){
    const wait=page.waitForEvent('download',{timeout:18000});
    await hit(button);
    const file=await wait;
    return {name:file.suggestedFilename(),text:await fs.readFile(await file.path(),'utf8')};
  }
  async function resultControls(){
    await hit(member(raw));await state('ready');
    const grid=entry('grid'),status=entry('status');
    await grid.locator('.ti-key').first().waitFor();
    const col=key=>grid.locator('thead [data-col-key="'+key+'"]');
    const waitFor=async re=>status.filter({hasText:re}).waitFor();
    const menu=ws.locator('.tc-pop:popover-open');
    const option=async(key,name)=>{
      await hit(col(key).locator('.tc-button'));await menu.waitFor();
      await hit(menu.getByRole('button',{name,exact:true}));await menu.waitFor({state:'hidden'});
    };
    if(stage==='reopen'){
      const label=await entry('source').evaluate(s=>s.selectedOptions[0].textContent);
      assert.match(label,/Long run/,'Prefer a complete index on reopen when a partial copy covers the same range');
    }
    await waitFor(/173 matches/);
    const dialog=ws.locator('.rv-filter:popover-open');
    const open=async key=>{
      await hit(col(key).locator('.sheet-filter'));await dialog.waitFor();
      assert(await dialog.evaluate(n=>{
        const r=n.getBoundingClientRect();return r.left>=0&&r.right<=innerWidth+1&&r.top>=0&&r.bottom<=innerHeight+1;
      }),'filter outside viewport');
    };
    await open('height');
    await dialog.getByLabel('Block minimum').fill('151');
    await dialog.getByLabel('Block maximum').fill('170');
    await hit(dialog.getByRole('button',{name:'Apply Block'}));await waitFor(/22 matches/);
    await open('height');await hit(dialog.getByRole('button',{name:'Descending'}));
    await grid.locator('th[data-col-key=height][aria-sort=descending]').waitFor();
    const heading=()=>grid.evaluate(t=>Array.from(t.tHead.rows[0].cells).filter(c=>!c.hidden).map(c=>c.dataset.colKey));
    const rows=()=>grid.evaluate(t=>Array.from(t.tBodies[0].rows).map(r=>Object.fromEntries(
      Array.from(r.cells).map(c=>[c.dataset.colKey||t.tHead.rows[0].cells[c.cellIndex].dataset.colKey,c.innerText]))));
    assert.equal((await rows())[0].height,'170');
    if(touch)await option('height','Move left');
    else{
      const a=await col('height').locator('.sheet-sort').boundingBox(),b=await col('value').locator('.sheet-sort').boundingBox();
      await page.mouse.move(a.x+6,a.y+6);await page.mouse.down();
      await page.mouse.move(b.x+6,b.y+6,{steps:16});await page.mouse.up();
    }
    assert.deepEqual((await heading()).slice(0,3),['inspect','height','value']);
    assert.equal(await col('txid').count(),0,'an amount selection must not store transaction IDs');
    await option('block_hash','Hide column');
    const cols=['height','value','tx_index','output_index'];
    assert.deepEqual(await heading(),['inspect',...cols]);
    await hit(entry('next'));await waitFor(/22 matches/);
    await grid.locator('tbody tr').nth(9).waitFor();assert.equal((await rows())[0].height,'162');
    assert.equal(await col('height').getAttribute('aria-sort'),'descending');
    await screenshot('columns');
    const downloaded=await receive(entry('export-json')),file=JSON.parse(downloaded.text);
    assert(!downloaded.name.includes('partial'));assert.deepEqual(file.metadata.columns,cols);
    assert.equal(file.metadata.direction,'descending');assert.equal(file.metadata.order,'height');
    assert.equal(file.rows.length,22);assert(!file.metadata.partial);
    assert.deepEqual(file.rows.slice(0,3).map(r=>[r.height,r.value,r.tx_index,r.output_index]),
      [[170,'4000000000',1,1],[170,'1000000000',1,0],[170,'5000000000',0,0]]);
    assert.equal(file.rows.at(-1).height,151);
    for(const row of file.rows)assert.deepEqual(Object.keys(row),cols);
    const csv=(await receive(entry('export-csv'))).text;
    assert.equal(csv,cols.join(',')+'\r\n'+file.rows.map(row=>cols.map(k=>row[k]).join(',')+'\r\n').join(''));
    await open('tx_index');await dialog.getByLabel('TX index minimum').fill('1');
    await hit(dialog.getByRole('button',{name:'Apply TX index'}));await waitFor(/2 matches/);
    const two=JSON.parse((await receive(entry('export-json'))).text);
    assert.deepEqual(two.rows,file.rows.slice(0,2));
    await open('value');await dialog.getByLabel('Value minimum').fill('2000000000');
    await hit(dialog.getByRole('button',{name:'Apply Value'}));await waitFor(/1 match\b/);
    assert.equal((await rows())[0].value,'4000000000');
    await hit(entry('export-clear'));await waitFor(/173 matches/);
    await option('height','Reset column order');await option('height','Show Block hash');
    assert((await heading()).includes('block_hash'));
    assert(await grid.evaluate(g=>g.parentElement.scrollWidth>=g.parentElement.clientWidth&&
      document.documentElement.scrollWidth<=innerWidth+1));
    await hit(main);
    console.log('PASS',width,'secondary column filtering, drag/move, hidden columns and order in JSON and CSV on page two, 22 of 173 matches');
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
    await hit(entry('export-json'));await entry('export-partial').waitFor();
    const {text,name}=await receive(entry('export-partial'));
    const empty=JSON.parse(text);
    assert.match(name,/partial/);assert.deepEqual(empty.rows,[]);
    assert.equal(empty.metadata.partial,true);assert.deepEqual(empty.metadata.gaps,[{from:40,to:109}]);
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
      await hit(list.getByRole('checkbox',{name:'Blocks / Block output sats',exact:true}));
      await hit(el('library-add'));await modal.waitFor({state:'hidden'});
      await hit(el('field-menu'));await hit(el('new'));await el('scope').selectOption('blocks');
      await el('expression').fill(require('./table-history-examples').running.source);await el('expression').press('Enter');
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
    await resultControls();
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
