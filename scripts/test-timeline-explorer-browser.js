'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),http=require('node:http');
const root=path.resolve(__dirname,'..');
const os=require('node:os');
const pw=(()=>{try{return require('playwright');}catch{return require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const browserPath=[process.env.GATEWAY_TEST_BROWSER,pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(key=>process.env[key]?[path.join(process.env[key],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[key],'Google/Chrome/Application/chrome.exe')]:[])].find(file=>file&&fs.existsSync(file));
const transactions=(from,to)=>Array.from({length:to-from},(_,n)=>({index:from+n,txid:(''+(from+n)).padStart(64,'0'),output_sats:50,coinbase:from+n===0}));
const block=height=>({height,hash:String(height).padStart(64,'a'),transaction_count:45,transactions:transactions(0,40),serialized_bytes:2000,time_iso:'2026-10-08',verification_state:'header_anchored',total_output_sats:2250,verification:{verifier_version:1},source_network:'cache',evidence:{bytes:'cache'}});
(async()=>{
  let reorg=false,bitmapValue={state:'not_built',note:'No saved canonical mapping.'};
  const server=http.createServer((q,r)=>{r.end();});await new Promise(r=>server.listen(0,'127.0.0.1',r));
  const origin='http://127.0.0.1:'+server.address().port,browser=await pw.chromium.launch({headless:true,executablePath:browserPath});
  try{
    const page=await browser.newPage({viewport:{width:900,height:700}}),calls=[],errors=[],bitmapReads=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.route('**/*',async route=>{
      const url=new URL(route.request().url()),body=route.request().postDataJSON();
      const reply=(value,type='application/json')=>route.fulfill({contentType:type,body:type==='application/json'?JSON.stringify(value):value});
      if(url.pathname==='/test')return reply('<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/style.css"><link rel="stylesheet" href="/timeline.css"></head><body class="indexes-workspace"><section id="timeline-inspector" class="timeline-inspector"><h2 id="retained-title">Inspector content</h2><input id="retained-input" value="kept"></section><script src="/address-view.js"></script><script src="/bitmap-view.js"></script><script src="/helper.js"></script><script>window.helper=GatewayTimelineExplorer.mount({root:document.querySelector("#timeline-inspector"),document});</script></body></html>','text/html');
      if(url.pathname==='/address-view.js')return reply(fs.readFileSync(path.join(root,'ui/shell/address-view.js'),'utf8'),'application/javascript');
      if(url.pathname==='/bitmap-view.js')return reply(fs.readFileSync(path.join(root,'ui/shell/bitmap-view.js'),'utf8'),'application/javascript');
      if(url.pathname==='/helper.js')return reply(fs.readFileSync(path.join(root,'ui/shell/timeline-explorer.js'),'utf8'),'application/javascript');
      if(url.pathname==='/style.css')return reply(fs.readFileSync(path.join(root,'ui/shell/style.css'),'utf8'),'text/css');
      if(url.pathname==='/timeline.css')return reply(fs.readFileSync(path.join(root,'ui/shell/index-timeline.css'),'utf8'),'text/css');
      if(url.pathname==='/favicon.ico')return reply('','image/x-icon');
      if(url.pathname==='/api/v1/bitmap/view'){bitmapReads.push({method:route.request().method(),instance:url.searchParams.get('instance')});return reply(bitmapValue);}
      if(url.pathname==='/api/v1/txio/readiness')return reply({inputs:[],outputs:[],sources_checked:[]});
      calls.push({path:url.pathname,body,query:url.search});
      if(url.pathname==='/api/v1/navigate'){
        const parts=body.address.split('.'),height=Number(parts[parts.length-2]);
        if(height===60 || parts.length===3&&Number(parts[0])===1)await new Promise(r=>setTimeout(r,500));
        if(height===70)await new Promise(r=>setTimeout(r,250));
        if(parts.length===2){try{return await reply({resource:{block:{...block(height),...(height===77&&reorg?{hash:'c'.repeat(64),transaction_count:46}:{})}},elapsed_ms:3});}catch{return;}}
        const index=Number(parts[0]),tx={...transactions(index,index+1)[0],inputs:[{n:0,prev_txid:'b'.repeat(64),prev_vout:2}],outputs:[{n:0,value_sats:50,address:'bc1fixture'}],version:2,lock_time:0};
        if(height===77&&reorg)tx.outputs[0].value_sats=5;
        try{return await reply({resource:{transaction:{height,block_hash:height===77&&reorg?'c'.repeat(64):block(height).hash,verification_state:'header_anchored',transaction:tx}}});}catch{return;}
      }
      if(url.pathname==='/api/v1/block/transactions')return reply({height:61,hash:block(61).hash,transactions:transactions(40,45),total:45,next:45});
      if(url.pathname==='/api/v1/flow')return reply({inputs:[{index:0,outpoint:'fixture',value:60}],outputs:[{n:0,value_sats:50}],fee:10,note:'Fixture value flow'});
      throw Error('Unexpected request '+url.pathname);
    });
    await page.route('**/api/v1/index/layout',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({schema:1,order:{},revision:0})}));
  await page.goto(origin+'/test');
    assert.equal(await page.locator('#retained-input').inputValue(),'kept');
    await page.locator('#timeline-explorer-tab').click();assert.equal(calls.length,0,'Opening empty Explorer tab does not fetch');
    await page.evaluate(()=>helper.focus({index:'blocks'}));assert.equal(calls.length,0,'Track-only focus does not fetch');
    await page.evaluate(()=>{helper.focus({height:50,immediate:false});helper.focus({height:51,immediate:false});helper.focus({height:52,immediate:false});});
    await page.waitForTimeout(800);assert.equal(calls.length,0,'Scrub has a settling interval');
    await page.waitForFunction(()=>helper.state().loadedHeight===52);assert.deepEqual(calls.map(c=>c.body?.address),['52.bitcoin'],'Only final scrub focus loads');
    await page.locator('#timeline-inspector-tab').click();
    await page.evaluate(()=>helper.focus({height:60,immediate:true}));await page.waitForTimeout(80);
    await page.evaluate(()=>helper.focus({height:61,immediate:true}));await page.waitForFunction(()=>helper.state().loadedHeight===61);
    await page.waitForTimeout(550);assert.equal(await page.evaluate(()=>helper.state().loadedHeight),61,'Delayed stale block cannot replace newer focus');
    assert.equal(await page.evaluate(()=>helper.state().active),'explorer','Explicit resource navigation activates Resource even after inspecting index settings');await page.locator('#timeline-inspector-tab').click();await page.evaluate(()=>helper.focus({height:61,immediate:false}));assert.equal(await page.evaluate(()=>helper.state().active),'inspector','Passive focus keeps the selected index settings context');
    const before=calls.length;await page.evaluate(()=>helper.focus({index:'headers',height:61,immediate:true}));assert.equal(calls.length,before,'Changing track preserves loaded block without fetching');
    assert.equal(await page.evaluate(()=>helper.state().active),'explorer','Explicit focus on the current block reopens Resource after a passive scrub');
    await page.locator('#timeline-explorer-tab').click();
    await page.locator('#timeline-explorer-tx-next').click();await page.waitForFunction(()=>document.querySelector('#timeline-explorer-tx-page').textContent.startsWith('41'));
    assert.equal(await page.locator('#timeline-explorer-tx-table tbody tr').count(),5);
    await page.locator('[data-explorer-tx="40"]').click();await page.locator('#timeline-explorer-flow').waitFor();
    assert.equal(calls.at(-1).body.address,'40.61.bitcoin','Transaction resolves by block position, without locator');
    assert.match(await page.locator('#timeline-explorer-tx-detail').innerText(),/Input 0/);assert.match(await page.locator('#timeline-explorer-tx-detail').innerText(),/Output 0/);
    await page.locator('#timeline-explorer-flow').click();await page.waitForFunction(()=>!document.querySelector('#timeline-explorer-flow-result').hidden);
    assert.equal(await page.locator('#timeline-explorer-flow-result svg').count(),1);
    assert.equal(await page.getByRole('button',{name:'Follow a sat in output 0',exact:true}).count(),0,'Deferred Satline follow controls are absent');assert.equal(await page.getByRole('button',{name:'Trace Satline',exact:true}).count(),0,'Deferred Satline cannot be initiated from transaction details');
    assert.equal(calls.some(c=>c.path.includes('graph')||c.path.includes('satline')||c.path.includes('index/build')),false,'Inspecting input/output evidence does not start a trace or index job');
    await page.evaluate(()=>helper.focus({index:'blocks',height:61,immediate:true}));assert.equal(await page.locator('#timeline-explorer-tx-detail').isVisible(),false,'Same-height block focus restores block details after transaction navigation');
    await page.evaluate(()=>helper.entity({kind:'transaction',height:61,txIndex:1}));await page.waitForTimeout(80);await page.evaluate(()=>helper.focus({index:'headers',height:61,immediate:true}));await page.waitForTimeout(550);assert.equal(await page.locator('#timeline-explorer-tx-detail').isVisible(),false,'Same-height parent focus cancels an in-flight transaction');
    const oldBlock=await page.evaluate(()=>helper.loadHierarchy({kind:'block',height:77})),oldOutput=await page.evaluate(()=>helper.loadHierarchy({kind:'output',height:77,txIndex:0,outputIndex:0}));assert.equal(oldBlock.count,45);assert.equal(oldOutput.count,50);reorg=true;
    const newBlock=await page.evaluate(()=>helper.loadHierarchy({kind:'block',height:77})),newOutput=await page.evaluate(()=>helper.loadHierarchy({kind:'output',height:77,txIndex:0,outputIndex:0}));assert.equal(newBlock.count,46);assert.equal(newOutput.count,5);assert.notEqual(newBlock.block_hash,oldBlock.block_hash,'Parent metadata revalidates a replacement block at the same height');assert.equal(newBlock.block_hash,newOutput.block_hash);
    await page.evaluate(()=>{helper.focus({height:62,immediate:false});helper.focus({height:62,immediate:true});});await page.waitForFunction(()=>helper.state().loadedHeight===62);
    await page.waitForTimeout(1100);assert.equal(calls.filter(c=>c.body?.address==='62.bitcoin').length,1,'Immediate click accelerates pending scrub once');
    await page.evaluate(()=>{helper.focus({height:64,immediate:false});helper.health(false);});await page.waitForTimeout(1100);
    assert.equal(calls.some(c=>c.body?.address==='64.bitcoin'),false,'Status failure cancels a deferred scrub before a fetch starts');
    assert.equal(await page.evaluate(()=>helper.state().height),64);assert.equal(await page.locator('#timeline-explorer-retry').count(),0,'Paused status has no active retry action');
    assert.match(await page.locator('#timeline-explorer-panel').innerText(),/paused until status recovers/);
    await page.evaluate(()=>helper.focus({height:65,immediate:true}));await page.waitForTimeout(50);assert.equal(calls.some(c=>c.body?.address==='65.bitcoin'),false,'Paused status cannot fetch even explicit focus');
    await page.evaluate(()=>helper.health(true));await page.waitForFunction(()=>helper.state().loadedHeight===65);
    assert.equal(calls.filter(c=>c.body?.address==='65.bitcoin').length,1,'Recovery loads the latest intentional focus once');
    await page.evaluate(()=>helper.health(true));await page.waitForTimeout(50);assert.equal(calls.filter(c=>c.body?.address==='65.bitcoin').length,1,'Healthy refresh does not repeat requests');
    await page.evaluate(()=>helper.focus({height:60,immediate:true}));await page.waitForTimeout(60);await page.evaluate(()=>helper.health(false));await page.waitForTimeout(550);
    assert.equal(await page.evaluate(()=>helper.state().loading),'paused','Health failure cancels and rejects in-flight responses');
    await page.evaluate(()=>{helper.focus({height:66,immediate:true});helper.health(true);});await page.waitForFunction(()=>helper.state().loadedHeight===66);
    await page.evaluate(()=>{window.savedSetTimeout=window.setTimeout;window.setTimeout=(callback,delay,...args)=>savedSetTimeout(callback,delay===90000?50:delay,...args);helper.focus({height:70,immediate:true});});
    await page.waitForFunction(()=>helper.state().loading==='error');assert.match(await page.locator('#timeline-explorer-panel').innerText(),/took too long/);assert.equal(await page.locator('#timeline-explorer-retry').count(),1);
    await page.evaluate(()=>window.setTimeout=window.savedSetTimeout);
    bitmapValue={state:'unresolved',kind:'parcel',instance:'bitmap-parcels-standard-v1-replay-v4',provisional_candidates:[{status:'not_yet_validated',blocator:'0i0.792440',reason:'Old discovery'}],pending_candidates:[{eligibility:'unresolved',reason:'Pending values'}]};
    await page.evaluate(()=>helper.openBitmapResource({kind:'parcel',instance:'bitmap-parcels-standard-v1-replay-v4',district:170,transaction:3},'3.170.bitmap'));await page.getByText(/No selected canonical Bitmap mapping/).waitFor();assert.equal(await page.getByRole('button',{name:/Open Bitmap inscription/}).count(),0,'Unvalidated data cannot be shown as a winner');assert.doesNotMatch(await page.locator('#timeline-block-bitmap-panel').innerText(),/Old discovery|Pending values|Not yet validated/);
    bitmapValue={...bitmapValue,state:'selected',result:{winner_blocator:'0i0.792440'}};await page.evaluate(()=>{helper.registerView('inscriptions',{open:async()=>{}});return helper.openBitmapResource({kind:'parcel',instance:'bitmap-parcels-standard-v1-replay-v4',district:170,transaction:3},'3.170.bitmap')});await page.getByText('Canonical inscription at 0i0.792440',{exact:true}).waitFor({state:'attached'});assert.equal(await page.getByText(/Old discovery|Pending values|Not yet validated/).count(),0,'Experimental data stays hidden alongside the validated winner');
    const legacyStart=bitmapReads.length,otherStart=calls.length;bitmapValue={...bitmapValue,instance:'bitmap-parcels-standard-v1-replay'};await page.evaluate(()=>helper.openBitmapResource({kind:'parcel',instance:'bitmap-parcels-standard-v1-replay',district:170,transaction:3},'3.170.bitmap?instance=bitmap-parcels-standard-v1-replay'));await page.locator('#timeline-block-bitmap-panel h2').filter({hasText:'Saved V3 (read-only) · Parcel 3.170.bitmap'}).waitFor({state:'attached'});await page.getByRole('tab',{name:'Bitmap V3 (read-only)',exact:true}).waitFor();assert(bitmapReads.slice(legacyStart).length>0&&bitmapReads.slice(legacyStart).every(r=>r.method==='GET'&&r.instance==='bitmap-parcels-standard-v1-replay'),'Saved V3 opens only its exact read route');assert.equal(calls.length,otherStart,'Saved V3 navigation does not issue index-run or resolution writes');
    bitmapValue={...bitmapValue,instance:'bitmap-parcels-standard-v1-replay-v4'};await page.evaluate(()=>helper.openBitmapResource({kind:'parcel',instance:'bitmap-parcels-standard-v1-replay',district:170,transaction:3},'3.170.bitmap'));await page.getByText(/saved V3 response belongs to a different generation/).waitFor({state:'attached'});
    for(const instance of ['bitmap-parcels-standard-v1','bitmap-parcels-canonical-v2']){const start=bitmapReads.length;await page.evaluate(instance=>helper.openBitmapResource({kind:'parcel',instance,district:170,transaction:3},'3.170.bitmap'),instance);assert.equal(bitmapReads.length,start,'Earlier Parcel generations remain gated');}
    await page.evaluate(()=>{helper.focus({height:63,immediate:false});helper.teardown();});await page.waitForTimeout(1100);
    assert.equal(calls.some(c=>c.body?.address==='63.bitcoin'),false,'Teardown cancels settling requests');
    assert.equal(await page.locator('#retained-input').inputValue(),'kept');assert.equal(await page.locator('#timeline-explorer-panel').count(),0);assert.deepEqual(errors,[]);
    console.log('Timeline Explorer helper browser acceptance passed: debounce, stale focus, tabs, pagination, transactions, flow, status loss/recovery, timeout and teardown.');
  }finally{await browser.close();await new Promise(r=>server.close(r));}
})().catch(e=>{console.error(e);process.exitCode=1;});
