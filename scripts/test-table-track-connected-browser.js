'use strict';
// test-table-track-connected.py supplies a disposable peer-enabled process.
// Check the process identity before opening an editor or issuing writes.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
const origin=new URL(process.argv[2]),stage=process.argv[3],width=Number(process.argv[4]);
const expected=Number(process.env.GATEWAY_TRACK_TEST_PID);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&expected>0);
const moving=process.argv[7]==='window';
const target=Number(process.argv[5]),followMinutes=Number(process.argv[6]||0);
assert(Number.isSafeInteger(followMinutes)&&followMinutes>=0&&followMinutes<=60);
assert(['save','reopen'].includes(stage)&&[1360,390,360,320].includes(width));
assert(Number.isSafeInteger(target)&&target>100);
const endpoint=async path=>{
  const response=await fetch(new URL('/api/v1/'+path,origin));
  assert(response.ok,path);return response.json();
};
async function check(browser){
  assert.equal((await endpoint('runtime/ping')).pid,expected);
  const net=await endpoint('network');
  assert(net.enabled&&net.connected>0&&net.headers.header_height>=target);
  const anchor=(await endpoint('table/blocks?from='+target+'&to='+target+'&limit=1&sort=height&order=asc')).rows[0];
  assert.equal(anchor.height,target);assert.match(anchor.block_hash,/^[a-f0-9]{64}$/);
  async function firstOutput(source,height){
    const params=new URLSearchParams({id:source.id,revision:source.revision,height,scope:'outputs',offset:0,limit:1});
    const data=await endpoint('table/segments?'+params);
    assert.equal(data.revision,source.revision);assert(data.total>0&&data.rows.length===1);
    const row=data.rows[0];
    assert.equal(row.height,height);assert.equal(row.tx_index,0);assert.equal(row.output_index,0);
    return row;
  }
  const existing=(await endpoint('table/segments')).runs||[];
  const existingLive=(await endpoint('table/live')).sources||[];
  assert.equal(existingLive.length,stage==='save'?0:moving?3:1);
  const downloaded=async()=>((await endpoint('network')).block_download?.responses||0)-
    (net.block_download?.responses||0);
  assert.equal(existing.length,stage==='save'||moving?0:1);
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
      const body=req.postDataJSON();
      if(moving&&url.pathname==='/api/v1/table/secondary'){
        if(['describe','sources','filter'].includes(body.action))return route.continue();
        if(body.action==='build'&&['value_sats','Next height'].includes(body.field)){
          writes.push({path:url.pathname,action:body.action,field:body.field});
          return route.continue();
        }
        return route.abort();
      }
      writes.push({path:url.pathname,action:body.action,peers:body.allow_peers,from:body.from,to:body.to});
      if(!(moving&&url.pathname==='/api/v1/table/live/calculations')&&!['/api/v1/table/segments','/api/v1/table/live'].includes(url.pathname))
        return route.abort();
    }
    return route.continue();
  });
  const ws=page.frameLocator('#indexes-module'),el=id=>ws.locator('#'+id);
  const tl=el('index-timeline'),draft=tl.locator('.tf-tracks');
  const track=id=>draft.locator('[data-track-id="'+id+'"]');
  const value=track('outputs.value_sats'),script=track('outputs.script_pubkey');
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
    const until=Date.now()+105000;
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
  const peers=el('tf-track-peers');
  async function review(){
    await hit(play);await panel.waitFor();
    assert(await start.isEnabled(),await panel.innerText());
  }
  async function cancel(){
    await hit(panel.getByRole('button',{name:'Cancel'}));await panel.waitFor({state:'hidden'});
  }
  async function smallReview(){
    // A peer can disconnect between the bootstrap check and Play. In that
    // case Gateway must leave downloads unchecked until a new review.
    const until=Date.now()+45000;
    do{
      await review();
      if(await peers.isChecked())return;
      assert.match(await panel.innerText(),/No peers connected/i);
      assert(await peers.isEnabled());await cancel();
      while(Date.now()<until&&(await endpoint('network')).connected<1)await page.waitForTimeout(500);
    }while(Date.now()<until);
    throw Error('Bitcoin peers disconnected before the range could be reviewed');
  }
  async function begin(){
    await hit(start);await panel.waitFor({state:'hidden'});
  }
  async function approved(expectedState){
    for(let attempt=0;attempt<3;attempt++){
      await begin();
      const result=await wait([expectedState,'blocked']);
      if(result.state===expectedState)return result;
      // Real peers may disconnect or stall. A failed attempt needs a new
      // review. A gap must never turn into success without verified data.
      assert.match(result.message,/bitcoin peers/i);
      assert(!result.following);
      if(attempt===2)throw Error(result.message);
      console.log('Peer gap. Reviewing again:',result.message);
      await smallReview();
    }
  }
  async function windows(){
    const raw=track('source.block'),computed=track('custom:blocks:next height');
    assert.equal(await raw.locator('.tf-track-name').innerText(),'Raw blocks');
    assert.equal(await raw.locator('.tf-arm').getAttribute('aria-pressed'),'false');
    // Test a real formula and its independent receipts with a different
    // window from both of the selected sources. No formula-specific API.
    await hit(el('tf-field-menu'));await hit(el('tf-new'));
    await el('tf-scope').selectOption('blocks');
    await el('tf-expression').fill('Next height = POSITION() + 1');
    await el('tf-expression').press('Enter');await computed.waitFor();
    // These are portable tab definitions. Nothing should run until the Start review is accepted.
    const def=id=>el('tf-index-tab-'+id),main=el('tf-index-main');
    for(const [group,field,name] of [['outputs','outputs.value_sats','Amounts'],['blocks','custom:blocks:next height','Next']]){
      await hit(el('tf-index-add-tab'));await def('level').selectOption(group);await def('field').selectOption(field);
      await def('name').fill(name);await hit(def('save'));
      await ws.locator('[role=tab][aria-selected=true][data-index-id="'+field+'"]').waitFor();
      await hit(main);
    }
    // All three anchored sources deliberately follow past an old Global Out.
    await setRange(globalRange,0,target-4);
    for(const [row,n] of [[raw,1],[value,2],[computed,3]]){
      await action(row,'arm');await action(row,'live',String(n));
      assert.equal(await row.locator('.tf-live').getAttribute('data-keep'),String(n));
    }
    await smallReview();
    assert(await panel.locator('.tf-raw-warning').isVisible());
    assert.equal(await panel.locator('.tf-review-secondary').count(),2);
    assert.match(await panel.innerText(),/Raw blocks.*complete block bytes/);
    assert.match(await panel.innerText(),/Latest 3 blocks/);
    assert.equal(await panel.locator('.tf-review-fields li').filter({hasText:'Live continues past Global Out'}).count(),3);
    await cancel();assert.deepEqual(writes,[]);
    await smallReview();
    const result=await approved('following');
    assert(result.following);
    const first=(await endpoint('table/live')).sources;
    const initialTip=Math.max(...first.map(s=>s.to));
    if(stage==='save'&&followMinutes){
      const until=Date.now()+60000*followMinutes;
      console.log('Following real tip from',initialTip);
      // Mixed windows have different starts, so the toolbar intentionally
      // omits a single Through. Wait for all three verified lanes to move.
      let advanced=false;
      while(Date.now()<until){
        const state=await status();
        assert(!['error','blocked','stopped'].includes(state.state),state.message);
        if(state.following&&!state.busy){
          const bands=await Promise.all([raw,value,computed].map(coverage));
          const last=bands[0].at(-1)?.to;
          advanced=last>initialTip&&bands.every((a,i)=>a.length===1&&a[0].from===last-i&&a[0].to===last);
          if(advanced)break;
        }
        await page.waitForTimeout(1000);
      }
      assert(advanced,'The three verified windows did not move together before the deadline.');
    }
    await hit(stop);await wait(['stopped']);
    const {sources,runs}=await endpoint('table/live');
    assert.equal(sources.length,3);assert.equal(runs.length,3);
    const tip=sources[0].to;
    assert(tip>=target);
    assert.equal(new Set(sources.map(s=>s.owner)).size,3);
    for(const [row,n] of [[raw,1],[value,2],[computed,3]]){
      const s=sources.find(r=>r.keep===n);
      assert.match(s.owner,/^[a-f0-9]{64}$/);
      assert.equal(s.state,'ready');assert.equal(s.to,tip);assert.equal(s.from,tip-n+1);
      assert.equal(s.segments,n);
      assert.deepEqual(await coverage(row),[{from:s.from,to:tip}]);
      if(n===1){
        assert.deepEqual(s.fields.slice().sort(),['block','header']);
        const params=new URLSearchParams({id:s.id,revision:s.revision,height:tip,scope:'block',offset:0,limit:1});
        const payload=(await endpoint('table/segments?'+params)).rows[0];
        const bytes=Buffer.from(payload.block_hex,'hex');assert(bytes.length>80);
        const sha=b=>require('node:crypto').createHash('sha256').update(b).digest();
        assert.equal(sha(sha(bytes.subarray(0,80))).reverse().toString('hex'),s.to_hash);
      }else if(n===2){
        assert(!s.fields.includes('block'));
        assert.equal((await firstOutput(s,tip)).block_hash,s.to_hash);
      }else{
        assert.deepEqual(s.fields,['header']);
        assert.deepEqual(runs.map(r=>r.from).sort((a,b)=>a-b),[tip-2,tip-1,tip]);
        assert(runs.every(r=>r.source_id===s.id&&r.from===r.to&&r.state==='ready'));
      }
    }
    const lookup=async body=>{
      const res=await fetch(new URL('/api/v1/table/secondary',origin),
        {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      assert(res.ok,(await res.clone().text()).slice(0,160));return res.json();
    };
    const checkIndex=async(kind,row,table,field)=>{
      const source={kind,id:row.id,revision:row.revision};
      const desc=await lookup({action:'describe',source});
      assert(desc.indexes.some(i=>i.table===table&&i.field===field&&i.state==='ready'),field+' is missing a ready secondary');
      const page=await lookup({action:'filter',source,table,field});
      assert.equal(page.mode,'index');
      assert(page.rows.length&&page.rows.every(hit=>hit.location.height>=row.from&&hit.location.height<=row.to));
      return page;
    };
    await checkIndex('live',sources.find(s=>s.keep===2),'outputs','value_sats');
    for(const r of runs){
      const page=await checkIndex('live-calculation',r,'blocks','Next height');
      assert.equal(page.total,1);assert.equal(page.rows[0].key.value,String(r.from+1));
    }
    if(stage==='save')assert(writes.some(w=>w.field==='value_sats')&&writes.some(w=>w.field==='Next height'));
    assert(!writes.some(w=>w.action==='append'&&w.to<target-2));
    assert.deepEqual((await endpoint('table/segments')).runs||[],[]);
    if(stage==='reopen'&&existingLive.every(s=>s.to===tip)){
      assert.equal(await downloaded(),0);
      assert(!writes.some(w=>w.action==='append'||w.action==='build'||w.path.includes('calculations')));
    }
    assert.deepEqual(errors,[]);
    console.log('PASS',stage,width,'raw 1, amount 2, computed 3, secondary indexes verified at',tip,'downloads',await downloaded());
  }
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    for(const name of ['blocks','transactions','outputs'])await branch(name);
    await value.waitFor();
    assert.equal((await status()).armed,0);
    if(moving)return await windows();
    // Headers need no block downloads. Large selections must opt in.
    const header=track('blocks.block_hash');
    await action(header,'arm');await review();
    assert(!await peers.isVisible());await cancel();await action(header,'arm');
    await action(value,'arm');await review();
    assert(await peers.isVisible()&&await peers.isEnabled(),await panel.innerText());
    assert(!await peers.isChecked());await cancel();
    await setRange(globalRange,target,target);await smallReview();
    assert(await peers.isChecked(),await panel.innerText());
    assert.deepEqual(writes,[],'Nothing is saved until Start');
    if(stage==='save'){
      await hit(peers);
      assert(!await peers.isChecked());await begin();
      await wait(['blocked']);
      assert.deepEqual(await coverage(value),[]);
      assert.equal(await downloaded(),0,'Local-only review must not request a body');
      assert(writes.some(w=>w.action==='advance')&&writes.every(w=>w.peers===undefined));
      await smallReview();
      const issue=panel.locator('.tf-review-fields small[data-issue=true]');
      assert.match(await issue.innerText(),new RegExp(target.toLocaleString('en-US').replaceAll(',','[,]?')),'Missing block must be visible before retry');
      assert(await peers.isChecked(),await panel.innerText());
    }
    await approved('ready');
    assert.deepEqual(await coverage(value),[{from:target,to:target}]);
    assert.deepEqual(await coverage(script),[]);
    const savedAt=Date.now();
    const saved=(await endpoint('table/segments')).runs;
    assert.equal(saved.length,1);
    const range=saved[0];
    assert.equal(range.state,'ready');assert.equal(range.verified_through,target);
    assert.equal(range.to_hash,anchor.block_hash);
    const amount=await firstOutput(range,target);
    assert.equal(amount.block_hash,anchor.block_hash);
    assert(Number.isSafeInteger(amount.value_sats)&&amount.value_sats>=0);
    assert(!('script_pubkey' in amount));
    assert(range.fields.includes('value_sats')&&!range.fields.includes('block')&&!range.fields.includes('script_pubkey'));
    if(stage==='save'){
      assert(writes.some(w=>w.action==='advance'&&w.peers===true));
    }else{
      assert(!writes.some(w=>w.action==='advance'||w.action==='create'||w.peers));
    }
    await action(value,'arm');
    await action(script,'arm');await action(script,'live');
    await setRange(globalRange,target,null);await smallReview();
    assert(await peers.isChecked(),await panel.innerText());
    assert.match(await panel.innerText(),/catch-up and Live/);
    const following=await approved('following');
    assert(following.following);
    if(stage==='save'&&following.through===target&&Date.now()-savedAt<45000){
      assert.equal(await downloaded(),1,'Both approved field runs should share one verified network response');
    }
    if(stage==='save'&&followMinutes){
      const first=following.through,until=Date.now()+60000*followMinutes;
      console.log('Watching for the next peer header after',first);
      while(Date.now()<until){
        const current=await status();
        if(current.state==='following'&&current.through>first)break;
        assert(!['blocked','stopped','error'].includes(current.state),current.message);
        await page.waitForTimeout(1500);
      }
      const next=await status();
      assert(next.following&&next.through>first,'No new verified block reached this Live field before timeout');
      assert.deepEqual(await coverage(value),[{from:target,to:target}],'A fixed selection must keep its cap');
      console.log('Followed real peer header through',next.through,'with the fixed field still at',target);
    }
    await hit(stop);await wait(['stopped']);
    const {sources:live,runs}=await endpoint('table/live');
    assert.deepEqual(runs,[],'No formula was requested');
    assert.equal(live.length,1);assert.equal(live[0].from,target);assert(live[0].to>=target);
    assert.deepEqual(await coverage(script),[{from:target,to:live[0].to}]);
    assert.equal(live[0].from_hash,anchor.block_hash);assert.equal(live[0].state,'ready');
    assert(live[0].fields.includes('script_pubkey')&&!live[0].fields.includes('block'));
    const output=await firstOutput(live[0],target);
    assert.equal(output.block_hash,anchor.block_hash);assert.equal(output.txid,amount.txid);
    assert.equal(output.script_pubkey.length,2*output.script_length);
    if(live[0].to>target){
      const latest=await firstOutput(live[0],live[0].to);
      const last=(await endpoint('table/blocks?from='+latest.height+'&to='+latest.height+'&limit=1&sort=height&order=asc')).rows[0];
      assert.equal(latest.block_hash,last.block_hash);
      assert.equal(latest.script_pubkey.length,2*latest.script_length);
    }
    if(stage==='save')assert(writes.some(w=>w.action==='append'&&w.peers===true));
    for(const w of writes){
      if(w.peers)assert(['append','advance'].includes(w.action),'Other actions must stay local');
      if(w.from!=null)assert(w.from>=target,'Outside the reviewed range');
      if(w.to!=null)assert(w.to<=target+32,'Unexpectedly large connected range');
    }
    assert.deepEqual(errors,[]);
    const transfers=await downloaded();
    if(stage==='reopen'&&existingLive[0].to===live[0].to){
      assert.equal(transfers,0,'Recheck must reuse saved fields without another download');
      assert(!writes.some(w=>w.peers),'Cold verification must remain local');
    }
    console.log('PASS',width,stage,'peer-enabled Timeline from',target,'through',live[0].to,
      'with',net.connected,'connected,',writes.filter(w=>w.peers).length,'approved advances,',
      transfers,'network block responses');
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
