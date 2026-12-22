'use strict';
// node scripts/test-table-global-packaged.js <GatewayClient.exe> [QA screenshot folder]
// Only a disposable offline profile and the 0–170 public fixture are used.
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),cp=require('node:child_process');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),{chromium}=require('playwright');
const exe=path.resolve(process.argv[2]),shots=process.argv[3];
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-global-'));
const sha=b=>crypto.createHash('sha256').update(b).digest();
const sample=fs.readFileSync(path.join(__dirname,'../testdata/table-0-170.bin'));
assert.equal(sha(sample).toString('hex'),'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
const headers=[],hashes=[];
for(const sub of ['headers','indexes/sources'])fs.mkdirSync(path.join(dir,sub),{recursive:true});
for(let i=0;i<sample.length;){
  const n=sample.readUInt32LE(i+4);assert.equal(sample.readUInt32LE(i),0xd9b4bef9);
  const block=sample.subarray(i+8,i+8+n),head=block.subarray(0,80);
  assert.equal(block.length,n);const key=sha(sha(head)).reverse().toString('hex');
  hashes.push(key);headers.push(head);fs.writeFileSync(path.join(dir,'indexes/sources',key+'.block'),block);
  i+=8+n;
}
assert.equal(headers.length,171);
fs.writeFileSync(path.join(dir,'headers/headers.bin'),Buffer.concat(headers));
fs.writeFileSync(path.join(dir,'settings.json'),JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,
  core_mount_disabled:true,serve_data:false,share_cache:false,lan_discovery:false}));
fs.writeFileSync(path.join(dir,'setup.json'),JSON.stringify({schema:2,completed:true,stage:6}));
const wait=n=>new Promise(r=>setTimeout(r,n));
let proc,browser,page,ws,base;
const errors=[],writes=[];
const api=async(k,payload)=>{
 const res=await fetch(base+'/api/v1/'+k,payload&&{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});
 if(!res.ok)throw Error(k+' '+res.status+' '+(await res.text()).slice(0,240));return res.json();
};
const f=id=>ws.locator('#tf-'+id),s=id=>f('saved-'+id);
const row=()=>s('grid').locator('tbody tr'),cell=(key,i=0)=>row().nth(i).locator('td[data-field="'+key+'"]');
const shot=async name=>{if(shots){fs.mkdirSync(shots,{recursive:true});await page.screenshot({path:path.join(shots,name+'.png')});}};
async function start(){
 const before=base;
 proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-gateway-listen','127.0.0.1:0'],{cwd:dir,stdio:'ignore',windowsHide:true});
 let runtime;
 for(let i=0;i<250;i++){
  await wait(80);assert.equal(proc.exitCode,null);
  try{runtime=JSON.parse(fs.readFileSync(path.join(dir,'runtime.json')));if(runtime.pid===proc.pid)break;}catch{}
 }
 assert.equal(runtime.pid,proc.pid);base=new URL(runtime.url).origin;assert.equal(new URL(base).hostname,'127.0.0.1');
 if(before)assert.equal(before,base);
 assert.equal((await api('runtime/ping')).pid,proc.pid);
 const net=await api('network');assert(!net.enabled&&!net.core_enabled&&!net.core_mount_enabled);assert.equal(path.resolve(net.data_directory),dir);
}
async function stop(){
 if(proc&&proc.exitCode===null&&proc.signalCode===null){const exit=new Promise(r=>proc.once('exit',r));proc.kill();await exit;}
}
async function seed(from,to){
 const fields=['header','transactions','inputs','outputs','value_sats','script_pubkey','script_sig','witnesses','operations'];
 // The first range can reconstruct the full block offline. The second
 // deliberately lacks input script bytes, including the transfer at 170.
 if(from>0)fields.splice(fields.indexOf('script_sig'),1);
 let r=await api('table/segments',{action:'create',from,to,from_hash:hashes[from],to_hash:hashes[to],fields});
 for(let i=0;i<20&&r.state==='active';i++)r=await api('table/segments',{action:'advance',id:r.id,previous:r.revision});
 assert.equal(r.state,'ready');assert.equal(r.verified_through,to);
}
async function launch(){
 await page.goto(base+'/?resolve=table.gateway');ws=page.frameLocator('#indexes-module');
 await f('tables').waitFor();
}
const ready=async(pattern)=>{
 await ws.locator('#tf-saved-sheet[aria-busy="false"]:visible').waitFor();
 if(pattern)await s('status').filter({hasText:pattern}).waitFor();
};
async function open(group,track=''){
 await f('tables').click();await f('global-group').selectOption(group);await f('global-field').selectOption(track);
 if(group==='outputs'&&!track)await shot('tables');
 await f('global-open').click();await ready();
}
async function related(label){
 await row().first().locator('.tf-related').selectOption({label});
 await ready();
}
async function width(w){
 await page.setViewportSize({width:w,height:900});await page.waitForTimeout(150);
 const sizes=await s('sheet').evaluate(n=>[n.scrollWidth,n.clientWidth,document.documentElement.scrollWidth,window.innerWidth]);
 assert(sizes[0]<=sizes[1]+1&&sizes[2]<=sizes[3]+1,'Unexpected page overflow '+w+' '+sizes.join(','));
}
const funding='0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9';
const spender='f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16';
const custom='custom:inputs:example';
async function checkFormula(cold){
 if(!cold){
  await f('index-main').click();
  await f('field-menu').click();await f('new').click();
  await f('scope').selectOption('inputs');
  await f('expression').fill('Example = parent_block.height + parent_tx.tx_index');await f('expression').press('Enter');
  for(const name of ['blocks','transactions','inputs']){
   const toggle=ws.locator('[data-track-group="'+name+'"] .tf-branch-toggle').first();
   if(await toggle.getAttribute('aria-expanded')!=='true')await toggle.click();
  }
  const track=ws.locator('[data-track-id="'+custom+'"]');
  await track.locator('.tf-arm').click();
  assert.deepEqual(await ws.locator('[data-track-id] .tf-arm[aria-pressed=true]').evaluateAll(nodes=>nodes.map(n=>n.closest('[data-track-id]').dataset.trackId)),[custom]);
  await f('global-range').click();await f('track-from').fill('169');await f('track-to').fill('170');
  await ws.locator('.tf-range-apply').click();await ws.locator('.tf-track-start').click();
  await ws.locator('.tf-confirm-start').click();
  await ws.locator('[data-track-id="'+custom+'"][data-job=ready]').waitFor();
 }
 await open('inputs',custom);await ready('3 rows');
 assert.deepEqual(await row().locator('td[data-field="'+custom+'"]').allTextContents(),['169','170','171']);
 if(!cold){
  await s('ranges').locator('summary').click();await s('ranges').locator('[data-track="'+custom+'"]').click();
  await ready('1 ready');await s('ranges').locator('summary').click();
 }
 assert.equal(await s('type').inputValue(),'integer');await s('query').fill('171');await s('search').click();await ready('1 match · Used index');
 assert.equal(await cell('txid').innerText(),spender);
 await shot('formula');
}
(async()=>{
 await start();
 browser=await chromium.launch({channel:'chrome',headless:true,args:['--disable-background-networking']});
 page=await browser.newPage({viewport:{width:1440,height:940},reducedMotion:'reduce',serviceWorkers:'block'});
 page.setDefaultTimeout(15000);
 page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/*',r=>{
  const req=r.request(),url=new URL(req.url());
  if(!['blob:','data:'].includes(url.protocol)&&url.origin!==base){errors.push('external '+url.origin);return r.abort();}
  if(req.method()==='POST'&&url.pathname.includes('/api/v1/table/')){
    if(url.pathname.endsWith('/fetch'))errors.push('Unexpected fetch');
    const data=req.postDataJSON();
    if(url.pathname==='/api/v1/table/imports'&&data?.action==='list')return r.continue();
    if(!['verify','describe','sources','inventory','filter'].includes(data?.action)&&!url.pathname.endsWith('/global'))writes.push([url.pathname,data?.action]);
  }
  return r.continue();
 });
 await launch();await open('headers');await ready('171 rows');
 assert.equal(await cell('height').innerText(),'0');
 assert.equal(await s('grid').locator('thead th:not(.tf-position)').count(),7);
 await s('order').selectOption('desc');await ready();
 assert.equal(await cell('height').innerText(),'170');
 await open('outputs');await ready('No indexed rows');
 await seed(0,96);await seed(92,170);
 await s('refresh').click();await ready('173 rows');assert.equal(await row().count(),25);
 assert.equal(await cell('outputs.value_sats').innerText(),'5000000000');
 await shot('outputs');
 await s('next').click();await ready('26–50');assert.equal(await cell('height').innerText(),'25');
 await s('prev').click();await ready('1–25');
 await s('bounds').locator('summary').click();await s('from').fill('9');await s('to').fill('9');await s('apply').click();await ready('1 row');
 assert.equal(await cell('txid').innerText(),funding);
 // Projecting a field and going back should keep the explicit block bounds.
 await s('grid').locator('th[data-field="outputs.value_sats"] button').click();await ready();
 assert.equal(await row().count(),1,'Opening a field must preserve the block range');
 assert.equal(await cell('txid').innerText(),funding);
 await s('all').click();await ready('1 row');
 assert.equal(await cell('txid').innerText(),funding);
 await related('Spending inputs');await ready('1 match');assert.equal(await cell('height').innerText(),'170');
 assert.equal(await cell('txid').innerText(),spender);
 await shot('spend');
 await s('column').selectOption('inputs.prev_txid');
 await s('query').fill(funding);await s('search').click();
 assert.match(await s('status').innerText(),/already selects/);
 assert.equal(await row().count(),1,'Invalid filter must not discard related rows');
 assert.equal(await cell('txid').innerText(),spender);
 await related('Referenced output');await ready('1 match');
 assert.equal(await cell('txid').innerText(),funding);
 await s('unpin').click();await ready('173 rows');
 assert.equal(writes.length,0);
 await s('ranges').locator('summary').click();await s('ranges').locator('[data-track="outputs.value_sats"]').click();
 await ready('2 ready');assert.equal(writes.filter(([,a])=>a==='build').length,2);
 await s('ranges').locator('summary').click();
 await s('column').selectOption('outputs.value_sats');await s('match').selectOption('range');
 await s('query').fill('1000000000');await s('upper').fill('4000000000');await s('search').click();
 await ready('2 matches · Used index');assert.equal(await row().count(),2);
 await row().first().locator('.tf-saved-jump').click();
 await ws.locator('[data-sheet-kind="outputs"] tr[aria-current="true"]').waitFor();
 await ws.locator('[role=tab][data-table-name="Outputs"]').click();await ready('2 matches');
 await s('grid').locator('th[data-field="outputs.value_sats"] button').click();await ready('173 rows');
 assert.equal(await s('column').locator('option').count(),1);
 assert.equal(await s('grid').locator('th[data-field="outputs.script_pubkey"]').count(),0);
 await width(820);await width(390);await shot('field-narrow');
 assert.equal(await s('filter').isVisible(),false);
 assert(await row().first().evaluate(n=>n.getBoundingClientRect().bottom<=document.getElementById('tf-index-tabs').getBoundingClientRect().top),'First row below the fold');
 await s('options').click();assert(await s('filter').isVisible());
 await s('query').fill('1000000000');await s('search').click();await ready('1 match');
 assert.equal(await s('filter').isVisible(),false);
 await s('options').click();await s('clear').click();await ready('173 rows');await s('options').click();
 await width(320);await width(1440);
 await open('script','script.opcode');await ready(/rows/);assert.equal(await cell('token_index').innerText(),'0');
 await open('witnesses');await ready('0 rows in the checked range');
 await open('transactions');await ready('172 rows');
 await s('column').selectOption('transactions.txid');await s('query').fill(spender);await s('search').click();await ready('1 match');
 await related('Outputs in TX');await ready('2 matches');assert.equal(await cell('height').innerText(),'170');
 await checkFormula(false);
 await open('outputs','outputs.value_sats');await ready('173 rows');
 await page.goto('about:blank');await stop();
 fs.renameSync(path.join(dir,'indexes/sources'),path.join(dir,'indexes/withheld'));
 writes.length=0;await start();await launch();await ready('173 rows');
 assert.equal(await s('column').inputValue(),'outputs.value_sats');
 await s('query').fill('5000000000');await s('search').click();await ready('171 matches · Used index');
 await row().first().locator('.tf-saved-jump').click();
 await ws.locator('[data-sheet-kind="outputs"] tr[aria-current="true"]').waitFor();
 await ws.locator('[role=tab][data-table-name="Outputs · Value (sats)"]').click();await ready('171 matches');
 await s('order').selectOption('desc');await ready('171 matches');
 assert.equal(await cell('height').innerText(),'170');
 await row().first().locator('.tf-saved-jump').click();
 await ready(/unavailable locally/);
 assert.equal(await row().count(),25);
 await checkFormula(true);
 assert.deepEqual(writes,[]);assert.deepEqual(errors,[]);
 console.log('PASS offline global views, overlapping ranges, 9:0:0 ↔ 170:1:0, typed lookup, paging, projection, nested jump, widths 320–1440 and restart without raw bodies');
})().catch(async e=>{
 console.error(e,errors,writes.slice(-10));
 if(ws){console.error(await s('status').allTextContents().catch(()=>[]),await s('coverage').allTextContents().catch(()=>[]));await shot('failure').catch(()=>{});}
 process.exitCode=1;
}).finally(async()=>{await browser?.close();await stop();});
