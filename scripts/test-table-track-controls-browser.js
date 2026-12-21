'use strict';
// Launched by test-table-track-restart.py against a fresh private test profile.
// The identity check precedes every browser session that might publish data.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
const origin=new URL(process.argv[2]),stage=process.argv[3],width=Number(process.argv[4]);
const expected=Number(process.env.GATEWAY_TRACK_TEST_PID);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&expected>0);
assert(['save','recheck','gap','bands','bands-recheck','mixed','mixed-recheck'].includes(stage));
const endpoint=async path=>{
  const response=await fetch(new URL('/api/v1/'+path,origin));
  assert(response.ok,path);return response.json();
};
async function saveSeed(from,to){
  const anchor=async n=>(await endpoint('table/blocks?from='+n+'&to='+n+'&sort=height&order=asc&limit=1')).rows[0].block_hash;
  async function step(data){
    const response=await fetch(new URL('/api/v1/table/segments',origin),{
      method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
    assert(response.ok,await response.clone().text());
    return response.json();
  }
  let result=await step({action:'create',from,to,from_hash:await anchor(from),to_hash:await anchor(to),
    fields:['header','transactions','outputs','value_sats']});
  for(let n=0;n<5&&result.state==='active';n++)
    result=await step({action:'advance',id:result.id,previous:result.revision});
  assert.equal(result.state,'ready');assert.equal(result.verified_through,to);
}
async function check(browser){
  assert.equal((await endpoint('runtime/ping')).pid,expected);
  const bands=stage.startsWith('bands');
  if(stage==='bands'){
    assert.equal((await endpoint('table/segments')).runs?.length||0,0);
    await saveSeed(0,39);await saveSeed(110,170);
  }
  const before=bands?(await endpoint('table/segments')).runs:[];
  const touch=width<640;
  const context=await browser.newContext({baseURL:origin.origin,viewport:{width,height:860},
    hasTouch:touch,isMobile:touch,serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage(),errors=[],writes=[];
  page.setDefaultTimeout(18000);
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin.origin)return route.abort();
    if(!['GET','HEAD'].includes(req.method())&&!['/api/v1/navigate','/api/v1/flow'].includes(url.pathname)){
      writes.push(url.pathname);
      if(!['/api/v1/table/segments','/api/v1/table/calculations','/api/v1/table/live','/api/v1/table/live/calculations','/api/v1/table/secondary'].includes(url.pathname))
        return route.abort();
    }
    return route.continue();
  });
  const ws=page.frameLocator('#indexes-module'),el=id=>ws.locator('#'+id);
  const tl=el('index-timeline'),draft=tl.locator('.tf-tracks');
  const track=id=>draft.locator('[data-track-id="'+id+'"]');
  const value=track('outputs.value_sats'),running=track('custom:outputs:running sats');
  const editor=ws.locator('.tf-range-editor'),globalRange=el('tf-global-range');
  const panel=ws.locator('.tf-track-confirm'),start=panel.locator('.tf-confirm-start');
  const play=tl.locator('.tf-track-start'),stop=tl.locator('.tf-track-stop');
  const hit=async locator=>{
    await locator.evaluate(row=>row.scrollIntoView({block:'center',behavior:'instant'}));
    await(touch?locator.tap():locator.click());
  };
  async function branch(id){
    const toggle=draft.locator('[data-track-group="'+id+'"] .tf-branch-toggle');
    if(await toggle.getAttribute('aria-expanded')!=='true')await hit(toggle);
  }
  const action=async(row,name,keep='')=>{
    const button=row.locator('.tf-'+name);
    const active=name==='live'&&await button.getAttribute('aria-pressed')==='true';
    await hit(button);
    if(name==='live'){
      const modal=el('tf-live-dialog');
      await modal.waitFor();
      if(!active)await el('tf-live-keep').fill(keep);
      await hit(el(active?'tf-live-off':'tf-live-apply'));
      await modal.waitFor({state:'hidden'});
    }
  };
  const status=()=>draft.evaluate(()=>timeline.tableControls().stats());
  const coverage=row=>row.locator('canvas').evaluate(c=>JSON.parse(c.dataset.coverage));
  const wait=async states=>{
    const until=Date.now()+65000;
    do{
      const s=await status();
      if(!s.busy&&states.includes(s.state))return s;
      if(!s.busy&&['blocked','error'].includes(s.state))throw Error(s.message);
      await page.waitForTimeout(100);
    }while(Date.now()<until);
    throw Error(JSON.stringify(await status()));
  };
  const setRange=async (range,from,to)=>{
    await hit(range);await editor.waitFor();
    await el('tf-track-from').fill(String(from));
    await el('tf-track-to').fill(to==null?'':String(to));
    const apply=editor.locator('.tf-range-apply');
    assert(await apply.isEnabled(),await editor.innerText());
    await hit(apply);await editor.waitFor({state:'hidden'});
  };
  const select=async (from,to)=>{
    await setRange(globalRange,from,to);
    await hit(play);await panel.waitFor();
    assert.equal(await panel.locator('input[type=number]').count(),0);
    assert(await start.isEnabled(),await panel.innerText());
    await hit(start);await panel.waitFor({state:'hidden'});
  };
  async function formula(){
    await hit(el('tf-field-menu'));await hit(el('tf-new'));
    await el('tf-scope').selectOption('outputs');
    await el('tf-expression').fill('Running sats = SUM_BEFORE(value_sats) + value_sats');
    await el('tf-expression').press('Enter');await running.waitFor();
  }
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    for(const name of ['blocks','transactions','outputs'])await branch(name);
    await value.waitFor();
    assert.equal((await status()).armed,0);
    await action(value,'arm');await action(value,'live');
    const group=draft.locator('[data-track-group="outputs"]');
    assert.equal(await group.locator('.tf-arm').getAttribute('aria-pressed'),'mixed');
    assert.equal((await status()).live,1);
    await hit(globalRange);await editor.waitFor();
    assert.equal(await el('tf-track-from').inputValue(),'0');
    assert.equal(await el('tf-track-to').inputValue(),'');
    await el('tf-track-to').fill('171');
    assert(await editor.locator('.tf-range-apply').isDisabled(),'Refuse Out beyond the selected chain');
    await hit(editor.getByRole('button',{name:'Cancel'}));
    await hit(play);await panel.waitFor();
    await hit(panel.getByRole('button',{name:'Cancel'}));
    assert.deepEqual(writes,[],'Drafts and cancelled reviews must be read-only');
    if(stage.startsWith('mixed')){
      const script=track('outputs.script_pubkey');
      await formula();await action(running,'arm');await action(running,'live');
      await action(script,'arm');
      await setRange(value.locator('.tf-range'),9,10);
      await setRange(running.locator('.tf-range'),170,null);
      await select(1,3);
      const s=await wait(['following']);
      assert(s.following);
      assert.deepEqual(await coverage(script),[{from:1,to:3}]);
      assert.deepEqual(await coverage(value),[{from:9,to:10},{from:170,to:170}]);
      assert.deepEqual(await coverage(running),[{from:170,to:170}]);
      const pinned=await endpoint('table/live');
      assert.equal(pinned.runs.length,1);
      assert.equal(pinned.runs[0].from,170);assert.equal(pinned.runs[0].to,170);
      const saved=(await endpoint('table/segments')).runs;
      assert.deepEqual(saved.map(x=>[x.from,x.to]).sort((a,b)=>a[0]-b[0]),[[1,3],[9,10]]);
      if(stage==='mixed-recheck')assert(!writes.some(p=>p.endsWith('/calculations')),'No new receipt on replay');
      await hit(tl.locator('.tf-run-status'));
      await panel.waitFor();
      assert.match(await panel.innerText(),/following/i);
      await hit(panel.locator('.tf-review-stop'));await wait(['stopped']);
      await hit(panel.getByRole('button',{name:'Close'}));
    }else if(bands){
      await action(value,'live');
      assert.equal((await status()).live,0);
      const script=track('outputs.script_pubkey');
      let peer,remote;
      if(stage==='bands'){
        await value.locator('canvas[data-coverage*="110"]').waitFor();
        assert.deepEqual(await coverage(value),[{from:0,to:39},{from:110,to:170}]);
        // A second window receives only a notification. It must verify the
        // saved ranges itself, without inheriting the initiating tab's Arm.
        peer=await context.newPage();
        peer.on('pageerror',e=>errors.push(e.message));
        await peer.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
        const inside=peer.frameLocator('#indexes-module');
        const collapse=inside.locator('#timeline-collapse');
        if(await collapse.getAttribute('aria-expanded')!=='true')await collapse.click();
        remote=inside.locator('[data-track-id="outputs.value_sats"]');
        await remote.locator('canvas[data-coverage*="110"]').waitFor();
        await page.bringToFront();
      }
      assert.deepEqual(await coverage(script),[]);
      await select(0,170);
      await wait(['ready']);
      assert.deepEqual(await coverage(value),[{from:0,to:170}]);
      assert.deepEqual(await coverage(script),[]);
      if(peer){
        await remote.locator('canvas[data-coverage*="170"]:not([data-coverage*="110"])').waitFor({timeout:30000});
        assert.deepEqual(await coverage(remote),[{from:0,to:170}]);
        assert.equal(await remote.locator('.tf-arm').getAttribute('aria-pressed'),'false');
        await peer.close();
      }
      const after=(await endpoint('table/segments')).runs;
      assert.deepEqual(after.map(({from,to})=>[from,to]).sort((a,b)=>a[0]-b[0]),[[0,39],[40,109],[110,170]]);
      for(const run of before)assert(after.some(s=>s.id===run.id&&s.revision===run.revision),'Saved source replaced');
      assert(after.every(s=>s.state==='ready'));
      assert(!writes.includes('/api/v1/table/calculations'));
    }else if(stage==='gap'){
      await select(169,170);
      const s=await wait(['blocked']);
      assert.match(s.message,/170|missing|unavailable/i);
      const banner=ws.locator('.tf-index-error');
      await banner.waitFor();
      assert.match(await banner.innerText(),/170|missing|unavailable/i);
      await hit(banner.getByRole('button',{name:'Dismiss'}));
      await banner.waitFor({state:'hidden'});
      assert.equal((await status()).state,'blocked');
      assert.equal(s.following,false);
      assert(!(await coverage(value)).some(x=>x.to>=170),'Missing block was painted as saved');
    }else{
      await formula();await action(running,'arm');
      assert.equal((await status()).armed,2);
      // A local Through is the hard stop. Global Out alone allows Live
      // catch-up followed by ongoing tip tracking.
      await setRange(value.locator('.tf-range'),0,170);
      await select(0,170);
      const s=await wait(['ready']);
      assert.equal(s.following,false,'Hard Out overrides Live');
      const a=await coverage(value),b=await coverage(running);
      assert.deepEqual(a,[{from:0,to:170}]);assert.deepEqual(a,b);
      // The Live gap left block 169 saved. Reuse it in place and save
      // the two missing finite slices, including both endpoints exactly once.
      const live=await endpoint('table/live');
      const segments=[...(await endpoint('table/segments')).runs,...live.sources];
      const results=[...(await endpoint('table/calculations')).runs,...live.runs];
      for(const group of [segments,results]){
        assert(group.every(r=>r.state==='ready'));
        assert.deepEqual(group.map(r=>[r.from,r.to]).sort((x,y)=>x[0]-y[0]),[[0,168],[169,169],[170,170]]);
      }
      if(stage==='recheck')assert(!writes.some(p=>p.endsWith('/calculations')),'Reverify without overwriting results');
      await action(running,'arm');
      await hit(value.locator('.tf-range'));await editor.waitFor();
      await hit(editor.getByRole('button',{name:'Use global'}));
      await editor.waitFor({state:'hidden'});
      await select(0,null);
      await wait(['following']);
      await stop.waitFor();await hit(stop);
      await wait(['stopped']);
      assert.equal((await status()).following,false);
    }
    assert.equal(writes.filter(path=>!path.startsWith('/api/v1/table/')).length,0);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,stage,'Table controls, range, isolated writes and verified coverage');
  }catch(e){
    console.error({stage,width,errors,writes:writes.slice(-8),status:await status().catch(()=>null),
      review:(await panel.allTextContents()).join('').slice(0,400)});
    throw e;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
