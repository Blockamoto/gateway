'use strict';
// Run only against the candidate executable and a disposable QA header file.
// The generated temporary profile has no network or Core access.
const fs=require('node:fs'),path=require('node:path'),cp=require('node:child_process'),os=require('node:os');
const {chromium}=require('playwright'),assert=require('node:assert/strict'),crypto=require('node:crypto');
const [exe,headers,legacy,mode]=process.argv.slice(2);
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-raw-page-'));
const mkdir=p=>fs.mkdirSync(p,{recursive:true});
const data=Buffer.alloc(80*(mode==="details170"?171:70)),fd=fs.openSync(headers,'r');
try{assert.equal(fs.readSync(fd,data,0,data.length,0),data.length)}finally{fs.closeSync(fd)}
mkdir(dir+'/headers');fs.writeFileSync(dir+'/headers/headers.bin',data);
fs.writeFileSync(dir+'/settings.json',JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false}));
fs.writeFileSync(dir+'/setup.json',JSON.stringify({schema:2,completed:true,stage:6}));
const sha=b=>crypto.createHash('sha256').update(b).digest();
const hash=n=>sha(sha(data.subarray(n*80,n*80+80))).reverse().toString('hex');
const native=['native','second','source','recovery'].includes(mode),folder=dir+'/timeline/table-fields-v1/segments';
if(native||mode==='crumbs'){
 mkdir(dir+'/indexes/sources');
 // The isolated four-block QA segment contains the original contiguous wire
 // payloads. Check their headers and single-transaction Merkle roots first.
 const files=fs.readdirSync(legacy,{recursive:true}).filter(f=>f.endsWith('.bin'));
 assert.equal(files.length,1);
 const chunk=fs.readFileSync(path.join(legacy,files[0]));
 assert.equal(path.basename(files[0],'.bin'),sha(chunk).toString('hex'));
 let off=chunk.indexOf(fs.readFileSync(path.join(__dirname,'../experiment-b/fixtures/0.raw')));
 assert(off>0);
 for(let i=0;i<4;i++){
  const body=chunk.subarray(off,off+(i===0?285:215));
  assert(body.subarray(0,80).equals(data.subarray(80*i,80*i+80)));
  assert.equal(body[80],1);
  assert(sha(sha(body.subarray(81))).equals(body.subarray(36,68)));
  fs.writeFileSync(dir+'/indexes/sources/'+hash(i)+'.block',body);off+=body.length;
 }
}
if(['cold','crumbs'].includes(mode))fs.cpSync(legacy,folder,{recursive:true});
if(mode==='details170'){
 const sample=fs.readFileSync(path.join(__dirname,'../testdata/table-0-170.bin'));
 assert.equal(sha(sample).toString('hex'),'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
 mkdir(dir+'/indexes/sources');
 let off=0;
 for(let n=0;n<=170;n++){
  const len=sample.readUInt32LE(off+4);off+=8;
  assert(sample.subarray(off,off+80).equals(data.subarray(n*80,n*80+80)));
  if(n===170)fs.writeFileSync(dir+'/indexes/sources/'+hash(n)+'.block',sample.subarray(off,off+len));
  off+=len;
 }
 assert.equal(off,sample.length);
}
const proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-http','127.0.0.1:0','-gateway-listen','127.0.0.1:0'],{windowsHide:true});
const wait=ms=>new Promise(r=>setTimeout(r,ms));
let browser,base,page,frame;
const api=async(k,body)=>{
 const res=await fetch(base+'/api/v1/'+k,{method:body?'POST':'GET',headers:{origin:base,'content-type':'application/json'},body:body&&JSON.stringify(body)});
 if(!res.ok)throw Error(await res.text());return res.json()
};
(async()=>{
 for(let i=0;i<100&&!base;i++){await wait(100);try{base=new URL(JSON.parse(fs.readFileSync(dir+'/runtime.json')).url).origin}catch{}}
 assert.equal((await api('runtime/ping')).pid,proc.pid);assert(!(await api('network')).enabled);
 browser=await chromium.launch({channel:'chrome',headless:true});
 const context=await browser.newContext({viewport:{width:1430,height:910},reducedMotion:'reduce'});
 page=await context.newPage();
 const errors=[],fetches=[];
 page.on('pageerror',e=>errors.push(e.message));
 page.on('request',r=>{if(r.url().includes('block/fetch'))fetches.push(r.url())});
 page.setDefaultTimeout(10000);
 if(mode==='details170'){
  const first=await api('table/segments',{action:'create',from:170,to:170,fields:['header','block']});
  const saved=await api('table/segments',{action:'advance',id:first.id,previous:first.revision});
  assert.equal(saved.through,170);
  fs.renameSync(dir+'/indexes/sources',dir+'/qa-originals');
  await page.goto(base+'/?resolve=170.bitcoin');
  frame=page.frameLocator('#indexes-module');
  const summary=frame.locator('.timeline-explorer-summary').first();
  await summary.locator('.badge').filter({hasText:/^Saved Table block$/}).waitFor();
  const block=(await api('navigate',{address:'170.bitcoin'})).resource.block;
  assert.equal(block.hash,hash(170));assert.equal(block.transaction_count,2);assert.equal(block.serialized_bytes,490);
  assert.equal((await api('index/raw-coverage')).total_blocks,0);
  assert.deepEqual(errors,[]);assert.deepEqual(fetches,[]);
  console.log('PASS offline packaged Details',block.hash,block.transaction_count,block.serialized_bytes,block.source_network,'Saved Table block, no native duplicate');
  return;
 }
 await page.goto(base+'/?resolve=table.gateway');
 frame=page.frameLocator('#indexes-module');
 const pager=frame.locator('.sheet-pager:visible').first(),footer=frame.locator('.timeline-viewport-label').first();
 const tx=frame.locator('tr[data-position] td[data-col-key="transaction_count"]');
 const counts=async()=> (await tx.allTextContents()).slice(0,5).map(v=>v.trim()==='1'?1:/^[-—–]$/.test(v.trim())?null:v);

 const report=async()=>console.log(await pager.innerText(),await counts(),await footer.textContent());
 const check=async(n,ms=12500)=>{
  const goal=[0,1,2,3,4].map(i=>i<n?1:null),start=Date.now();
  do{
   if(JSON.stringify(await counts())===JSON.stringify(goal)&&(await footer.textContent()).includes('Stored bodies '+n)){
    console.log('verified rows and retained count',n,'after',Date.now()-start,'ms');await report();return;
   }
   await wait(150);
  }while(Date.now()-start<ms);
  await report();throw Error('wrong current TX count or footer, expected '+n);
 };
 await pager.waitFor();await tx.first().waitFor();await report();
 assert.match(await pager.innerText(),/0–29/);
 await frame.getByRole('button',{name:'Next Blocks',exact:true}).click();
 await pager.getByText(/30–59/).waitFor();
 await frame.getByRole('button',{name:'Previous Blocks',exact:true}).click();
 await pager.getByText(/0–29/).waitFor();
 console.log('verified page labels and navigation');
 if(mode==='cold'){
  await check(4);
  const block=(await api('navigate',{address:'3.bitcoin'})).resource.block;
  assert.equal(block.hash,hash(3));assert.equal(block.source_network,'table-segment-block');
  assert.equal(block.transaction_count,1);
  console.log('Verified offline Table Details',block.height,block.source_network);
 }
 else if(mode==='crumbs'){
  await check(4);
  const stage=frame.locator('#index-timeline'),crumb=frame.locator('#timeline-breadcrumbs [data-selected=true]');
  await frame.locator('#tf-global-range').click();
  await frame.locator('#tf-track-from').fill('0');await frame.locator('#tf-track-to').fill('3');
  await frame.locator('.tf-range-apply').click();
  await stage.evaluate((_,block_hash)=>timeline.focusTableRow({kind:'transaction',height:0,txIndex:0,transactionCount:1,block_hash}),hash(0));
  assert.equal(await crumb.innerText(),'Transaction 0');
  for(const [width,height] of [[1463,914],[1038,727],[1024,600],[390,844],[320,680]]){
   await page.setViewportSize({width,height});await wait(300);
   const state=await crumb.evaluate(c=>{
    const btn=document.querySelector('#tf-global-range'),box=n=>n.getBoundingClientRect();
    const hit=n=>{const {left,right,top,bottom}=box(n);return [left+3,right-3].every(x=>n.contains(document.elementFromPoint(x,(top+bottom)/2)))};
    return {width:innerWidth,crumb:hit(c),global:hit(btn),path:c.parentNode.innerText,view:timeline.getView(),marks:timeline.getGlobalMarks(),pos:[c,btn,c.parentNode].map(n=>[box(n).x,box(n).y,box(n).width,box(n).height])}
   });
   console.log(width,state.crumb,state.global,state.view,state.marks);assert.equal(state.marks.in.height,0);assert.equal(state.marks.out.height,3);assert(state.crumb&&state.global);assert.equal(state.view.from,0);assert.equal(state.view.to,0);
  }
  await crumb.click();await frame.locator('#index-timeline[data-hierarchy=transaction]').waitFor();
 }
 else if(native){
  await check(0);
  const writer=mode==='second'?await page.context().newPage():page;
  if(writer!==page)await writer.goto(base+'/?resolve=table.gateway');
  const controls=writer.frameLocator('#indexes-module');
  const arm=controls.locator('[data-track-id="source.block"] .tf-arm');
  await arm.click();
  await controls.locator('[data-track-id="source.block"][data-armed="true"]').waitFor();
  const dialog=controls.locator('.tf-track-confirm');
  if(mode==='native'){
   // Only the review status response is varied. The executable stays offline.
   for(const [info,pattern] of [
    [{enabled:true,table_peer_source:true,connected:0},/Bitcoin peers for missing blocks.*No peers connected.*Downloads may be large/],
    [{enabled:true,provider_mode:'core-assisted',table_peer_source:false},/Bitcoin Core/],
    [{enabled:true,provider_mode:'mounted-storage',table_peer_source:false},/mounted Core/],
    [{enabled:true},/Local data only/],
    [null,/Source unavailable/]
   ]){
    const route='**/api/v1/network';
    await writer.route(route,r=>r.fulfill(info?{json:info}:{status:503}));
    await controls.locator('.tf-track-start').click();
    await dialog.waitFor();
    assert.equal(await dialog.locator('input[type=checkbox]').count(),0);
    const note=await dialog.locator('.tf-peer-review').innerText();
    console.log('Source review fixture',note);assert.match(note,pattern);
    await dialog.getByRole('button',{name:'Cancel'}).click();
    await writer.unroute(route);
    assert.equal((await api('index/raw-coverage')).total_blocks,0);
   }
  }
  const requests=[];
  writer.on('request',r=>{if(/\/raw-track\/(run|retain)$/.test(r.url()))requests.push(r.postDataJSON())});
  if(mode==='source'||mode==='recovery')await writer.route('**/api/v1/network',r=>r.fulfill({json:{enabled:true,table_peer_source:true,connected:0}}));
  await controls.locator('#tf-global-range').click();
  await controls.locator('#tf-track-from').fill('0');await controls.locator('#tf-track-to').fill(mode==='recovery'?'4':'3');
  await controls.locator('.tf-range-apply').click();await controls.locator('.tf-track-start').click();
  await dialog.waitFor();
  assert.match(await dialog.locator('.tf-peer-review').innerText(),mode==='recovery'?/5 blocks.*Bitcoin peers for missing blocks/:mode==='source'?/4 blocks.*Bitcoin peers for missing blocks/:/4 blocks.*Local data only/);
  assert.equal(requests.length,0);
  assert.equal(await dialog.locator('input[type=checkbox]').count(),0);
  await controls.locator('.tf-confirm-start').click();
  await check(4);
  if(mode==='recovery'){
    const btn=id=>controls.locator('#timeline-run-'+id);
    const status=async state=>{
      for(let n=0;n<100;n++){
        const s=(await api('index/progress')).raw_run;
        if(s?.state===state&&s.through===3)return s;
        await wait(100);
      }
      throw Error('Expected Raw Blocks '+state);
    };
    const original=await status('waiting');
    await btn('pause').waitFor();
    assert.match(original.message,/peers at block 4/);
    await writer.goto(base+'/?resolve=indexes.gateway');
    const metric=controls.locator('[data-index-progress="blocks"] [data-progress-kind="run"]');
    await metric.locator('.index-progress-status').filter({hasText:'Waiting for peers'}).waitFor();
    assert.match(await metric.locator('.index-progress-counts').innerText(),/4 of 5 blocks/);
    await btn('pause').click();await status('paused');
    await writer.reload();
    await btn('resume').waitFor();
    await metric.locator('.index-progress-status').filter({hasText:'Paused'}).waitFor();
    assert.equal((await status('paused')).id,original.id);
    await btn('resume').click();await status('waiting');
    await btn('stop').click();await status('cancelled');
    await btn('stop').waitFor({state:'hidden'});
    // The transport opens its Run status inspector. Reopen Overview to check
    // the independently rendered retained count and terminal observation.
    await writer.goto(base+'/?resolve=indexes.gateway');
    await metric.locator('.index-progress-status').filter({hasText:'Stopped'}).waitFor();
    assert.equal(requests.length,1);
    assert.equal((await api('index/raw-coverage')).total_blocks,4);
    assert.deepEqual(errors,[]);assert.deepEqual(fetches,[]);
    console.log('PASS offline verified through block 3. Waiting at 4, paused, reloaded, resumed, stopped.');
    return;
  }
  if(mode==='source'){
    assert.equal(requests.length,1);
    assert.deepEqual(requests[0],{epoch:requests[0].epoch,from:0,to:3,from_hash:hash(0),to_hash:hash(3),allow_peers:true,follow:false});
  }else assert.deepEqual(requests.map(r=>r.height),[0,1,2,3]);
  assert(requests.every(r=>r.allow_peers===(mode==='source')));
  console.log('Reviewed source passed to bounded retention, allow_peers',requests[0].allow_peers);
  assert.equal((await api('table/segments')).runs.length,0);
  assert.equal((await api('index/raw-coverage')).total_blocks,4);
  fs.renameSync(dir+'/indexes/sources',dir+'/qa-originals');
  const block=(await api('navigate',{address:'3.bitcoin'})).resource.block;
  assert.equal(block.hash,hash(3));assert.equal(block.source_network,'index_retained');
  console.log('Verified offline native Details',block.height,block.source_network);
  const net=await api('network');assert.equal(net.enabled,false);
  assert(net.block_download===null||net.block_download.requests===0);
 }else{
  await check(0);
  mkdir(path.dirname(folder));fs.cpSync(legacy,folder,{recursive:true});
  await check(4);
  const head=fs.readdirSync(folder).find(n=>n.endsWith('.head'));assert(head);
  fs.renameSync(path.join(folder,head),dir+'/withdrawn-qa.head');
  await check(0);
 }
 assert.deepEqual(errors,[]);assert.deepEqual(fetches,[]);
 console.log('PASS',mode,'no block fetch, no page errors');
})().catch(async e=>{console.error(e);if(frame)console.error((await frame.locator('body').innerText().catch(()=>'' )).slice(-500));process.exitCode=1}).finally(async()=>{
 await browser?.close();if(proc.exitCode===null){const exit=new Promise(r=>proc.once('exit',r));proc.kill();await exit}
 fs.rmSync(dir,{recursive:true,force:true,maxRetries:4});
});
