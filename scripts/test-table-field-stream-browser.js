'use strict';
// Invoked by test-table-field-stream-restart.py. This profile is disposable.
// Recreate the same field in a fresh browser after each process restart.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
const origin=new URL(process.argv[2]),phase=process.argv[3];
const width=Number(process.argv[4]),last=Number(process.argv[5]),pid=Number(process.env.GATEWAY_TRACK_TEST_PID);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&pid>0);
assert([1360,390].includes(width)&&[170,90000].includes(last));
assert(['save','interrupt','resume','recheck'].includes(phase));
const long=last>170,first=long?0:9,touch=width<500,field='Running';
const expected=n=>long?BigInt(n)*(BigInt(n)+1n)/2n:5000000000n*BigInt(n-first+1+(n===170?1:0));
async function get(path){
  const response=await fetch(new URL('/api/v1/'+path,origin));
  assert(response.ok,path);
  return response.json();
}
async function check(browser){
  assert.equal((await get('runtime/ping')).pid,pid);
  assert((await get('settings')).settings.network_disabled);
  const before=(await get('table/calculations')).runs;
  const context=await browser.newContext({baseURL:origin.origin,viewport:{width,height:850},hasTouch:touch,
    isMobile:touch,serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage(),errors=[],scans=[],since=performance.now();
  page.setDefaultTimeout(20000);
  let receipts=0,checkpoints=0,advance=0,journalWait=0;
  page.on('pageerror',e=>errors.push(e.message));
  page.on('response',res=>{
    const u=new URL(res.url());
    if(res.status()>=400&&u.pathname.startsWith('/api/v1/table/'))errors.push([res.status(),u.pathname]);
    if(u.pathname==='/api/v1/table/field-checkpoints'){
      checkpoints++;
      const {requestStart,responseStart}=res.request().timing();
      if(requestStart>=0&&responseStart>=requestStart)journalWait+=responseStart-requestStart;
    }
    if(u.pathname==='/api/v1/table/calculations'&&res.request().method()==='POST')receipts++;
    if(u.pathname==='/api/v1/table/segments'){
      if(u.searchParams.get('scope')==='scan')scans.push(Number(u.searchParams.get('height')));
      if(res.request().method()==='POST')advance++;
    }
  });
  const ws=page.frameLocator('#indexes-module'),el=id=>ws.locator('#tf-'+id);
  const tracks=ws.locator('.tf-tracks'),panel=ws.locator('.tf-track-confirm[open]');
  const status=()=>tracks.evaluate(()=>timeline.tableControls().stats());
  const hit=async node=>{
    await node.evaluate(row=>row.scrollIntoView({block:'center',behavior:'instant'}));
    await(touch?node.tap():node.click());
  };
  const track=tracks.locator('[data-track-id="custom:blocks:running"]');
  async function add(scope,source){
    await hit(el('field-menu'));await hit(el('new'));
    await el('scope').selectOption(scope);
    await el('expression').fill(source);await el('expression').press('Enter');
    const label=source.split(' = ')[0].toLowerCase();
    await tracks.locator('[data-track-id="custom:'+scope+':'+label+'"]').waitFor({state:'attached'});
  }
  async function confirm(){
    const until=Date.now()+480000;
    let firstCheckpoint,stopped=false,show=0;
    for(;;){
      const s=await status();
      if(!s.busy){
        assert.equal(s.state,phase==='interrupt'?'stopped':'ready',JSON.stringify(s));
        return;
      }
      assert(Date.now()<until,JSON.stringify(s));
      if(Date.now()>show){
        console.log(phase,'segment writes',advance,'point calls',checkpoints,'receipts',receipts,s.message);
        show=Date.now()+15000;
      }
      // Wait for the first durable prefix of the second slice, then click
      // the real Stop control. Closing the process must not lose that work.
      if(phase==='interrupt'&&receipts&&!stopped){
        firstCheckpoint??=checkpoints;
        if(checkpoints>=firstCheckpoint+2){
          stopped=true;
          await hit(ws.locator('.tf-track-stop'));
        }
      }
      await page.waitForTimeout(80);
    }
  }
  const cell=ws.getByRole('table',{name:'Blocks',exact:true})
    .locator(':scope > tbody > tr[data-position="'+last+'"] > td[data-formula="'+field+'"]');
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(long)await add('blocks','Running = SUM_BEFORE(height) + height');
    else{
      await add('transactions','Output sats = OUTPUT_TOTAL(stripped_hex)');
      await add('blocks','Block output sats = SUM([transactions.Output sats])');
      await add('blocks','Running = SUM_BEFORE([Block output sats],9) + [Block output sats]');
    }
    const grid=ws.getByRole('table',{name:'Blocks',exact:true}),menu=ws.locator('.sheet-filter-menu:visible');
    await hit(grid.locator(':scope > thead th[data-field="height"] > .sheet-filter'));
    await menu.getByLabel('Block height from').fill(String(last));await menu.getByLabel('Block height to').fill(String(last));
    await hit(menu.getByRole('button',{name:'Apply Blocks'}));
    await cell.filter({hasText:'Unknown'}).waitFor({state:'attached'});
    const collapse=ws.locator('#timeline-collapse');
    if(await collapse.getAttribute('aria-expanded')!=='true')await hit(collapse);
    const toggle=tracks.locator('[data-track-group="blocks"] .tf-branch-toggle');
    if(await toggle.getAttribute('aria-expanded')!=='true')await hit(toggle);
    await hit(el('global-range'));
    await el('track-from').fill(String(last));await el('track-to').fill(String(last));
    await hit(ws.locator('.tf-range-editor .tf-range-apply'));
    await hit(track.locator('.tf-arm'));
    assert.equal(await track.getAttribute('data-history-from'),String(first));
    await hit(ws.locator('.tf-track-start'));await panel.waitFor();
    assert.equal(await panel.locator('.tf-review-fields li').count(),1);
    const start=panel.locator('.tf-confirm-start');
    assert(await start.isEnabled(),await panel.innerText());
    await hit(start);await panel.waitFor({state:'hidden'});
    await confirm();
    const runs=(await get('table/calculations')).runs.sort((a,b)=>a.from-b.from);
    for(const item of before)assert(runs.some(r=>r.id===item.id&&r.revision===item.revision),'Receipt replaced');
    if(phase==='interrupt'){
      assert.equal(runs.length,1);assert.equal(runs[0].to,32767);
      assert.equal(receipts,1);
      console.log('PASS interrupt during second window',scans.at(-1),'point calls',checkpoints,
        'journal wait seconds',Math.round(journalWait/1000),'total seconds',Math.round((performance.now()-since)/1000));
      return;
    }
    assert.equal(runs.length,long?3:1);
    assert.equal(receipts,runs.length-before.length);
    assert.equal((await get('table/segments')).runs.length,1);
    assert.equal(checkpoints>0,true);
    if(phase==='recheck'){
      assert.equal(scans.length,0);assert.equal(checkpoints,1);
    }
    if(phase==='resume')assert(scans[0]>=32768&&scans[1]===scans[0]+1);
    let n=first;
    for(const r of runs){
      assert.equal(r.state,'ready');assert.equal(r.from,n);assert.match(r.definition.name,/^History /);
      const {values}=await get('table/calculations?id='+r.id+'&revision='+r.revision);
      assert.deepEqual(Object.keys(values.tables),['blocks']);
      const b=values.tables.blocks;
      assert.equal(b.length,r.to-r.from+1);
      assert.equal(b.parents.length,b.length);
      assert.equal(b.fields[field].length,b.length);
      for(const [i,v] of b.fields[field].entries()){
        assert.equal(b.parents[i].height,n);
        assert.equal(v.$integer,String(expected(n++)));
      }
    }
    assert.equal(n,last+1);
    assert.deepEqual(JSON.parse(await track.locator('canvas').getAttribute('data-coverage')),[{from:first,to:last}]);
    const text=expected(last).toLocaleString('en-US');
    await cell.filter({hasText:text}).waitFor({state:'attached'});
    assert.equal((await cell.innerText()).trim(),text);
    console.log('PASS',phase,width,'heights',n-first,'checked','scan start',scans[0]??'none',
      'segments',advance,'journal calls',checkpoints,'receipts',receipts,'journal wait seconds',Math.round(journalWait/1000),
      'total seconds',Math.round((performance.now()-since)/1000));
    if(phase==='recheck'){
      await hit(el('index'));await hit(el('calc-tab'));
      await el('runs').selectOption(runs.at(-1).id);
      await hit(el('calc-run'));
      await ws.locator('#tf-calc-run:enabled').waitFor({timeout:450000});
      assert.match(await el('run-status').innerText(),/Replayed and matched/,await el('calc-message').innerText());
      assert.equal(scans[0],first);
      assert.equal(checkpoints,1);
      assert.equal(receipts,0);
      console.log('PASS independent replay through',last,'read from',first,'without journal');
    }
    assert.deepEqual(errors,[]);
  }catch(e){
    console.error({phase,last,errors:errors.slice(-4),scans:scans.slice(-4),checkpoints,receipts,advance,
      cell:await cell.allTextContents().catch(()=>[]),status:await status().catch(()=>null),
      review:(await panel.allTextContents()).join('').slice(0,400)});
    throw e;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
