'use strict';
// Exercise an actual Gateway process from two completely separate Chrome
// lifetimes. No user folders, remote traffic, mocked API or injected UI.
const assert=require('node:assert/strict'),fs=require('node:fs'),os=require('node:os'),path=require('node:path');
const {spawn}=require('node:child_process'),{once}=require('node:events'),{createHash}=require('node:crypto');
const {chromium}=require('playwright');
const hash=b=>createHash('sha256').update(b).digest(),wait=ms=>new Promise(done=>setTimeout(done,ms));
const raw=fs.readFileSync(path.resolve(__dirname,'../testdata/table-0-170.bin'));
assert.equal(hash(raw).toString('hex'),'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
const blocks=[],hashes=[];
for(let i=0;i<raw.length;){
  const n=raw.readUInt32LE(i+4),b=raw.subarray(i+8,i+8+n);
  assert.equal(b.length,n);blocks.push(b);
  hashes.push(hash(hash(b.subarray(0,80))).reverse().toString('hex'));i+=8+n;
}
const root=fs.mkdtempSync(path.join(os.tmpdir(),'gw-field-run-'));
const exe=path.join(root,'GatewayClient.exe'),data=path.join(root,'Gateway Data');
const head=path.join(data,'headers','headers.bin'),sources=path.join(data,'indexes','sources');
const runtime=path.join(data,'runtime.json'),errors=[],writes=[],shots=process.argv[3];
const supply=n=>fs.writeFileSync(path.join(sources,hashes[n]+'.block'),blocks[n],{flag:'wx'});
let browser,page,proc,exit,rt,origin;
async function api(p,body){
  assert.equal(rt.pid,proc.pid);
  const res=await fetch(origin+'/api/v1/'+p,{redirect:'error',...(body?{method:'POST',
    headers:{Origin:origin,'X-Gateway-Token':rt.token,'Content-Type':'application/json'},body:JSON.stringify(body)}:{})});
  if(!res.ok)throw Error(p+' '+res.status+' '+(await res.text()).slice(0,250));
  return res.json();
}
const run=()=>api('table/field-run');
async function until(predicate){
  const timeout=Date.now()+46000;
  do{
    const v=await run();
    if(predicate(v))return v;
    if(v.state==='error'||v.tracks?.some(t=>t.state==='error'))throw Error(v.message||'Unexpected field error');
    await wait(100);
  }while(Date.now()<timeout);
  throw Error('Timeout '+JSON.stringify(await run()));
}
async function boot(){
  assert(!fs.existsSync(runtime));
  proc=spawn(exe,['-no-tray','-no-open','-gateway-listen','127.0.0.1:0'],{cwd:root,windowsHide:true,stdio:['ignore','ignore','inherit']});
  exit=once(proc,'exit');
  for(let i=0;!fs.existsSync(runtime)&&i<400;i++){assert.equal(proc.exitCode,null);await wait(75);}
  rt=JSON.parse(fs.readFileSync(runtime));assert.equal(rt.pid,proc.pid);assert.match(rt.url,/^http:\/\/127\.0\.0\.1:\d+$/);
  origin??=rt.url;assert.equal(origin,rt.url);
  assert.equal((await api('runtime/ping')).pid,proc.pid);
  const net=await api('network');assert.equal(path.resolve(net.data_directory),data);
  assert(!net.enabled&&!net.core_enabled);
}
async function quit(){
  if(!proc||proc.exitCode!==null)return;
  try{
    assert.equal((await api('runtime/ping')).pid,proc.pid);
    await api('runtime/quit',{});
    const fallback=setTimeout(()=>proc.kill(),18000);
    try{assert.equal((await exit)[0],0);}finally{clearTimeout(fallback);}
  }finally{if(proc.exitCode===null){proc.kill();await exit;}}
}
const workspace=()=>page.frameLocator('#indexes-module');
const el=s=>workspace().locator(s);
const row=id=>el('.tf-tracks [data-track-id="'+id+'"]');
const tx=()=>row('blocks.transaction_count');
const ctl=id=>el('#timeline-run-'+id);
async function addTrack(id){
  await el('#tf-field-menu').click();
  await el('#tf-field-chooser input[type=search]').fill(id.split('.')[1]);
  await el('[data-track-field="'+id+'"]').click();
  await row(id).locator('.tf-arm').waitFor();
}
async function attach(){
  browser=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER||undefined,args:['--disable-background-networking']});
  page=await browser.newPage({viewport:{width:1360,height:940},serviceWorkers:'block',reducedMotion:'reduce'});
  page.setDefaultTimeout(10000);
  page.on('pageerror',e=>errors.push(e.message));
  page.on('response',res=>{if(res.status()>=400&&res.url().includes('/table/field-run'))errors.push(res.status()+' job command');});
  await page.route('**/*',route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin)return route.abort();
    if(req.method()==='POST'&&url.pathname.startsWith('/api/v1/table/')){
      const list=url.pathname==='/api/v1/table/imports'&&req.postDataJSON()?.action==='list';
      const verify=['live','segments'].some(k=>url.pathname==='/api/v1/table/'+k)&&req.postDataJSON()?.action==='verify';
      if(!list&&!verify)writes.push(url.pathname);
    }
    return route.continue();
  });
  await page.goto(origin+'/?resolve=table.gateway');
  await el('.sheet-grid').first().waitFor({state:'attached'});
  if(await el('#timeline-collapse').getAttribute('aria-expanded')!=='true')await el('#timeline-collapse').click();
  const blocks=el('[data-track-group="blocks"] .tf-branch-toggle');
  if(await blocks.getAttribute('aria-expanded')!=='true')await blocks.click();
  if((await run()).state==='idle')await addTrack('blocks.transaction_count');
  await tx().locator('.tf-arm').waitFor();
  await row('source.header').locator('button[aria-label*="Verified through block"]').waitFor();
}
async function detach(){await browser.close();browser=page=null;}
const shot=async name=>{
  if(shots){fs.mkdirSync(shots,{recursive:true});await el('#timeline-editor').screenshot({path:path.join(shots,name+'.png')});}
};
async function armLive(track){
  await track.locator('.tf-arm').click();
  await track.locator('.tf-arm[aria-pressed="true"]:enabled').waitFor();
  await track.locator('.tf-live').click();
  await el('#tf-live-apply').click();
}
async function review(){
  await ctl('start').click();
  const dialog=el('.tf-track-confirm');await dialog.waitFor();
  assert.match(await dialog.innerText(),/continues with the browser closed/);
  await dialog.locator('.tf-confirm-start').click();
}
async function calculations(){
  const heights=n=>fs.writeFileSync(head,Buffer.concat(blocks.slice(0,n+1).map(b=>b.subarray(0,80))));
  heights(4);
  for(let i=0;i<7;i++)supply(i);
  await boot();await attach();
  assert.equal((await run()).engine,true);
  const custom=row('custom:blocks:next height');
  await el('#tf-functions').click();
  await el('#tf-definition').fill('function STEP(n) { return n + 1n; }');
  await el('#tf-function-description').fill('Next position.');
  await el('#tf-save-function').click();
  await el('#tf-function-editor').waitFor({state:'hidden'});
  await el('#tf-field-menu').click();await el('#tf-new').click();
  await el('#tf-scope').selectOption('blocks');
  await el('#tf-expression').fill('Next height = STEP(POSITION())');
  await el('#tf-expression').press('Enter');await custom.waitFor();
  await el('#tf-index-add-tab').click();
  await el('#tf-index-tab-level').selectOption('blocks');
  await el('#tf-index-tab-field').selectOption('custom:blocks:next height');
  await el('#tf-index-tab-name').fill('Next');
  await el('#tf-index-tab-automatic').check();
  await el('#tf-index-tab-save').click();await el('#tf-index-main').click();
  await armLive(custom);await armLive(tx());await review();
  const first=await until(r=>r.tracks?.length===2&&r.tracks.some(t=>t.formula));
  console.log('Approved an editable formula with TX Count.');
  await detach();
  const done=n=>until(r=>r.id===first.id&&r.state==='following'&&r.tracks.every(t=>t.through===n));
  await done(4);
  const check=async n=>{
    const cat=await api('table/live');
    const saved=cat.runs.filter(x=>x.definition?.recipe?.recipe?.name==='Next height').sort((a,b)=>a.from-b.from);
    console.log('Verified ranges',saved.map(x=>[x.from,x.to,x.state]));
    assert(saved.every((x,i)=>x.from===(i?saved[i-1].to+1:0)));
    assert.equal(saved.at(-1)?.to,n,'Missing calculation at tip');
    assert(saved.every(x=>x.state==='ready'));
    assert.equal(saved.map(x=>x.to-x.from+1).reduce((a,b)=>a+b,0),n+1);
    const item=saved.at(-1);
    const key={kind:'integer',value:String(n+1)};
    const index=await api('table/secondary',{action:'filter',source:{kind:'live-calculation',id:item.id,revision:item.revision},
      table:'blocks',field:'Next height',lower:key,upper:key});
    assert.equal(index.mode,'index');assert.equal(index.total,1);assert.equal(Number(index.rows[0].location.height),n);
  };
  await check(4);console.log('PASS application calculation with Chrome closed.');
  heights(5);await done(5);await check(5);
  console.log('PASS both workers advanced on a new checked header without a browser.');
  await quit();heights(6);await boot();await done(6);await check(6);
  const journal=fs.readFileSync(path.join(data,'indexes','table-field-run.json'),'utf8');
  assert(!journal.includes('POSITION()'));
  assert(!JSON.stringify(await api('index/progress')).includes('POSITION()'));
  console.log('PASS cold Gateway restart, approved formula revalidated, no plaintext formula in status or job journal.');
  await api('table/field-run',{action:'cancel',previous:first.id});
  assert.equal((await run()).state,'stopped');await quit();await boot();
  assert.equal((await run()).state,'stopped');
  assert.deepEqual(errors,[]);
}
async function main(){
  fs.copyFileSync(path.resolve(process.argv[2]),exe);fs.writeFileSync(path.join(root,'portable.marker'),'');
  fs.mkdirSync(sources,{recursive:true});fs.mkdirSync(path.dirname(head),{recursive:true});
  fs.writeFileSync(path.join(data,'gateway-profile-rc11.json'),JSON.stringify({format:'gateway.profile/rc11',network:'mainnet',storage:5})+'\n');
  fs.writeFileSync(head,Buffer.concat(blocks.map(b=>b.subarray(0,80))));
  fs.writeFileSync(path.join(data,'settings.json'),JSON.stringify({network_disabled:true,headers_paused:true,
    core_disabled:true,core_mount_disabled:true,serve_data:false,lan_discovery:false,share_cache:false,cache_blocks:false,onboarded:true}));
  fs.writeFileSync(path.join(data,'setup.json'),JSON.stringify({schema:2,completed:true,stage:6}));
  if(process.argv.includes('--calculations'))return calculations();
  for(let i=0;i<171;i++)if(i!==39)supply(i);
  await boot();await attach();
  assert.equal((await run()).state,'idle');
  await armLive(tx());await review();
  const held=await until(r=>r.state==='waiting'&&r.tracks[0].through===38);
  await ctl('pause').waitFor();
  console.log('Verified Timeline admission. Missing body 39 leaves a checked prefix through 38.');
  await detach();
  assert.equal((await run()).id,held.id);
  supply(39);
  const done=await until(r=>r.state==='following'&&r.tracks[0].through===170);
  assert.equal(done.id,held.id);
  console.log('PASS continued from 38 to 170 after completely closing Chrome.');
  await attach();
  await ctl('pause').waitFor();
  await tx().locator('canvas[data-coverage=\'[{"from":0,"to":170}]\']').waitFor();
  assert.equal(await tx().locator('.tf-arm').getAttribute('aria-pressed'),'true');
  assert.equal(await tx().locator('.tf-live').getAttribute('aria-pressed'),'true');
  await shot('reconnected');
  await addTrack('transactions.version');
  await armLive(row('transactions.version'));
  assert(await ctl('start').isEnabled());
  await review();
  const paired=await until(r=>r.state==='following'&&r.tracks.length===2);
  assert.equal(paired.tracks[1].through,170);
  const full=(await api('table/live')).sources;
  console.log('Live columns',full.map(s=>s.fields));
  assert.deepEqual(full.map(s=>s.fields.join(',')).sort(),['header,blocks.transaction_count','header,transactions.version']);
  console.log('PASS independent Live fields without a transaction directory or a second block payload.');
  await ctl('pause').click();
  await until(r=>r.state==='paused');
  await detach();await quit();await boot();
  assert.equal((await run()).state,'paused');
  await attach();await ctl('resume').click();await until(r=>r.state==='following');
  await ctl('pause').waitFor();await shot('following');
  await ctl('stop').click();await until(r=>r.state==='stopped');
  await detach();await quit();await boot();assert.equal((await run()).state,'stopped');
  assert.equal((await api('network')).block_download?.requests||0,0);
  assert.deepEqual(errors,[]);
  assert(writes.every(x=>x==='/api/v1/table/field-run'),JSON.stringify(writes));
  console.log('PASS Pause, reopen, Resume, Stop and restart. No browser writes to segment or Live routes.');
  // Start Raw blocks alone, then join a new field without touching the
  // existing range. Peer access stays disabled in the entire test profile.
  await attach();
  const rawRow=row('source.block');
  await armLive(rawRow);
  await review();
  let archive;
  for(let i=0;i<150;i++){
    archive=(await api('index/progress')).raw_run;
    if(archive?.state==='running'&&archive.through===170)break;
    assert.notEqual(archive?.state,'error',archive?.message);
    await wait(100);
  }
  assert.equal(archive?.through,170);assert(archive.follow&&!archive.local_only&&archive.allow_peers);
  const source=await api('network');
  assert(source.table_peer_selected&&!source.enabled&&!source.table_peer_source);
  assert.equal(source.block_download?.requests||0,0);
  await rawRow.locator('.tf-arm:disabled').waitFor();
  const branch=el('[data-track-group="blocks"]');
  assert.equal(await branch.locator('.tf-arm,.tf-live,.tf-range').count(),0);
  await branch.locator('.tf-branch-toggle').click();
  assert(await rawRow.isHidden());
  assert.equal((await api('index/progress')).raw_run.id,archive.id);
  await branch.locator('.tf-branch-toggle').click();
  await rawRow.locator('.tf-live[aria-pressed="true"]:disabled').waitFor();
  // RC11 keeps raw payloads intact. An independent TX count is an extraction.
  assert.equal(await tx().getAttribute('data-storage'),'extract');
  assert.match(await tx().locator('.tf-arm').getAttribute('title'),/Included with Raw Blocks/);
  await tx().locator('.tf-arm').click();
  assert.equal(await tx().locator('.tf-live').getAttribute('aria-pressed'),'true');
  assert.equal(await tx().locator('.tf-live').isDisabled(),true);
  assert(await ctl('start').isEnabled());
  await review();
  const joined=await until(r=>r.state==='following'&&r.tracks.length===1&&r.tracks[0].through===170);
  assert.equal((await api('index/progress')).raw_run.id,archive.id);
  await ctl('pause').waitFor();
  await shot('live-with-archive');
  await detach();await quit();await boot();
  const recovered=await until(r=>r.state==='following'&&r.tracks[0].through===170);
  assert.equal(recovered.id,joined.id);assert.equal((await api('index/progress')).raw_run.id,archive.id);
  await attach();
  await ctl('pause').click();await until(r=>r.state==='paused');
  assert.equal((await api('index/progress')).raw_run.state,'paused');
  await ctl('resume').click();await until(r=>r.state==='following');
  await ctl('status-icon').click();
  const inspect=el('.tf-track-confirm');
  await inspect.locator('.tf-review-fields-stop').click();
  await until(r=>r.state==='stopped');
  assert.equal((await api('index/progress')).raw_run.state,'running');
  await page.keyboard.press('Escape');
  await ctl('stop').click();
  for(let i=0;i<120&&(await api('index/progress')).raw_run.state!=='cancelled';i++)await wait(75);
  assert.equal((await api('index/progress')).raw_run.state,'cancelled');
  assert.equal((await api('network')).block_download?.requests||0,0);
  assert.deepEqual(errors,[]);
  console.log('PASS Raw blocks Live first, add TX Count, cold active restart, Pause and Resume both, stop only fields, then stop archive.');
}
main().catch(async e=>{
  console.error(e,errors,writes.slice(-10));process.exitCode=1;
  if(proc&&proc.exitCode===null)console.error(JSON.stringify(await run().catch(()=>null)).slice(0,1800));
  if(page)console.error(await ctl('state').allTextContents().catch(()=>[]),await el('.tf-track-confirm[open],.tf-index-error:not([hidden])').allTextContents().catch(()=>[]));
  if(page&&shots)await page.screenshot({path:path.join(shots,'failure.png')}).catch(()=>{});
}).finally(async()=>{
  if(browser)await detach();
  await quit();
  const location=fs.realpathSync(root);
  assert.equal(path.dirname(location),fs.realpathSync(os.tmpdir()));
  assert(/^gw-field-run-[\w-]+$/.test(path.basename(location)));
  fs.rmSync(location,{recursive:true,maxRetries:3});
});
