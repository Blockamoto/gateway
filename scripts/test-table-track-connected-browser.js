'use strict';
// test-table-track-connected.py supplies a disposable peer-enabled process.
// Check the process identity before opening an editor or issuing writes.
const {chromium}=require('playwright'),assert=require('node:assert/strict');
const origin=new URL(process.argv[2]),stage=process.argv[3],width=Number(process.argv[4]);
const expected=Number(process.env.GATEWAY_TRACK_TEST_PID);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&expected>0);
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
  assert.equal(existingLive.length,stage==='save'?0:1);
  const downloaded=async()=>((await endpoint('network')).block_download?.responses||0)-
    (net.block_download?.responses||0);
  assert.equal(existing.length,stage==='save'?0:1);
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
      writes.push({path:url.pathname,action:body.action,peers:body.allow_peers,from:body.from,to:body.to});
      if(!['/api/v1/table/segments','/api/v1/table/live'].includes(url.pathname))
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
  const action=(row,name)=>hit(row.locator('.tf-'+name));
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
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('.sheet-grid').first().waitFor({state:'attached'});
    if(await el('timeline-collapse').getAttribute('aria-expanded')!=='true')await hit(el('timeline-collapse'));
    for(const name of ['blocks','transactions','outputs'])await branch(name);
    await value.waitFor();
    assert.equal((await status()).armed,0);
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
