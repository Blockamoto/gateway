'use strict';
// Usage: node scripts/test-child-tables-packaged.js <exe> <QA headers.bin through 841922>
// The QA files are read only. No contact with existing profiles or live peers.
const fs=require('node:fs'),cp=require('node:child_process'),assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require('playwright'),sha=b=>require('node:crypto').createHash('sha256').update(b).digest();
const [exe,fixture,mode]=process.argv.slice(2),single=mode==='id-only';
const height=841922,hash='000000000000000000026973e7ee32a58cb01e6e0f959909f946af1d33264387';
const txid='5955a1d5dc4492bbd68838df50447b0a010713c5d656536462b62441d964fa9b';
const raw=fs.readFileSync(path.join(__dirname,'../docs/bitmap-evidence/parcel-0-0/'+height+'-'+hash+'.raw'));
const headers=fs.readFileSync(fixture).subarray(0,80*(height+1));
assert.equal(headers.length,80*(height+1));assert(raw.subarray(0,80).equals(headers.subarray(-80)));assert.equal(sha(sha(raw.subarray(0,80))).reverse().toString('hex'),hash);
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-child-'));
for(const sub of ['headers','indexes/sources'])fs.mkdirSync(dir+'/'+sub,{recursive:true});
const bodyPath=dir+'/indexes/sources/'+hash+'.block';
fs.writeFileSync(bodyPath,raw);fs.writeFileSync(dir+'/headers/headers.bin',headers);
fs.writeFileSync(dir+'/settings.json',JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false}));
fs.writeFileSync(dir+'/setup.json',JSON.stringify({schema:2,completed:true,stage:6}));
const wait=n=>new Promise(r=>setTimeout(r,n));
let base,browser,page,ws,proc,snapshot;
const api=async k=>(await fetch(base+'/api/v1/'+k)).json();
// A background job publishes from inside Gateway, even if the user page
// has closed. Check the stored revision instead of capturing a browser POST.
async function storedValues(item){
 const data=await api('table/calculations?id='+item.id+'&revision='+item.revision);
 assert.equal(data.revision,item.revision);assert.equal(data.state,'ready');
 return data.values;
}
const errors=[],posts=[];
const f=id=>ws.locator('#tf-'+id),entry=id=>f('index-tab-'+id),track=id=>ws.locator('[data-track-id="'+id+'"]');
const toggle=name=>ws.locator('[data-track-group="'+name+'"] .tf-branch-toggle').first();
const branch=async name=>{const t=toggle(name);await t.waitFor({state:'attached'});if(await t.getAttribute('aria-expanded')!=='true')await t.click()};
async function start(){
 const previous=base;
 proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-gateway-listen','127.0.0.1:0'],{windowsHide:true});
 let pid;for(let i=0;i<150&&pid!==proc.pid;i++){await wait(100);try{const next=new URL(JSON.parse(fs.readFileSync(dir+'/runtime.json')).url);if(next.hostname!=='127.0.0.1')throw Error();base=next.origin;pid=(await api('runtime/ping')).pid}catch{}}
 assert.equal(pid,proc.pid);assert(!(await api('network')).enabled);
 const verified=(await api('index/progress')).header_fields;
 assert.equal(verified.through,height);assert.equal(verified.block_hash,hash);
 if(previous)assert.equal(base,previous);console.log('Default origin',previous?'reused':'assigned');await page.goto(base+'/?resolve=table.gateway');
 ws=page.frameLocator('#indexes-module');await f('tables').waitFor();
}
async function end(){if(proc&&proc.exitCode===null&&proc.signalCode===null){const exit=new Promise(r=>proc.once('exit',r));proc.kill();await exit}}
const group='child:inscriptions',id=group+':inscription%20id';
async function generic(){
 await start();
 const group='child:parts',id=group+':unit',dense=mode==='dense';
 await f('tables').click();await f('table-new').click();await f('table-name').fill('Parts');
 await f('table-parent').selectOption('blocks');await f('table-count').fill(dense?'60001':'3');
 const box=f('tables-dialog');
 await box.locator('.tf-child-list textarea').first().fill('Unit = DOUBLE(height) + occurrence');
 await box.getByText('Functions for this table').click();await f('table-function-add').click();
 await box.locator('details textarea').fill('function DOUBLE(value) { return value * 2n; }');
 const download=page.waitForEvent('download');await f('table-export').click();
 const file=await download,recipe=JSON.parse(fs.readFileSync(await file.path(),'utf8'));
 assert.equal(recipe.name,'Parts');assert.equal(recipe.parent,'blocks');
 await f('table-save').click();await box.waitFor({state:'hidden'});
 await page.reload();await branch('blocks');await branch(group);
 await track(id).locator('.tf-arm').click();
 await f('global-range').click();await f('track-from').fill('0');await f('track-to').fill(dense?'2':'1');
 await ws.locator('.tf-range-apply').click();await ws.locator('.tf-track-start').click();
 await ws.locator('.tf-confirm-start').click();
 await ws.locator('[data-track-id="'+id+'"][data-job="ready"]').waitFor({state:'attached',timeout:dense?150000:30000});
 const first=(await api('table/calculations')).runs.sort((a,b)=>a.from-b.from)[0];
 const result=(await storedValues(first)).tables.blocks;
 if(dense){
  const {runs}=await api('table/calculations');
  assert.deepEqual(runs.map(r=>[r.from,r.to,r.state]).sort(),[[0,1,'ready'],[2,2,'ready']]);
  assert.equal(result.length,60001);
 }
 await f('tables').click();await f('table-list').selectOption('Parts');await f('table-open').click();
 await f('saved-status').filter({hasText:dense?/180,?003 rows/:/6 rows/}).waitFor();
 assert.equal(await f('saved-grid').locator('tbody tr').count(),dense?25:6);
 await f('saved-order').selectOption('desc');
 await f('saved-grid').locator('tbody tr').first().locator('[data-field="Unit"]').filter({hasText:dense?/60,?004/:/4/}).waitFor();
 assert.deepEqual(errors,[]);
 if(dense){console.log('PASS Timeline split 180003 generic children into 120002 + 60001, two checked receipts, one standalone Parts table, reverse order');return;}

 assert.equal(result.layout,'columns');assert.equal(result.length,6);
 assert.deepEqual(result.fields.Unit.map(n=>Number(n.$integer)),[0,1,2,2,3,4]);
 assert.deepEqual(result.fields.occurrence,[0,1,2,0,1,2]);
 assert.deepEqual(errors,[]);
 console.log('PASS generic user-created table, custom function, export, reload, Timeline indexing and 6 saved rows');
}
async function run(cold){
 await start();
 if(!cold){
  await f('tables').click();await f('table-example').click();
  await f('table-save').click();await f('tables-dialog').waitFor({state:'hidden'});
  console.log('Saved editable child recipe');
  await f('index-add-tab').click();
  await entry('level').selectOption(group);await entry('field').selectOption(id);
  await entry('name').fill('Inscription ID');
  assert.equal(await entry('automatic').isChecked(),false);
  await entry('automatic').check();
  await entry('save').click();
  await entry('empty').waitFor();await f('index-main').click();
 }
 if(cold){
  await wait(1300);
  console.log('Restored tabs',await ws.locator('[role=tab][data-index-id]').count(),'child groups',await ws.locator('[data-track-group="child:inscriptions"]').count());
  assert.equal(await ws.locator('[role=tab][data-index-id]').count(),1);
  await ws.locator('[role=tab][data-index-id="'+id+'"]').click();
  await entry('grid').locator('.ti-key').first().waitFor();
  assert.equal(await entry('grid').getAttribute('data-mode'),'index');
  assert(!posts.some(p=>/calculations|advance|build/.test(p)));
  console.log('Cold lookup reuses existing verified index before rearming');
  await f('index-main').click();
 }
 for(const g of ['blocks','transactions','inputs','witnesses',group])await branch(g);
 if(!single)for(const key of ['body%20bytes','script%20offset']){
  const button=track(group+':'+key).locator('.tf-arm');
  if(await button.getAttribute('aria-pressed')!=='true')await button.click();
 }
 const arm=track(id).locator('.tf-arm');
 if(await arm.getAttribute('aria-pressed')!=='true')await arm.click();
 assert.equal(await track(id).getAttribute('data-armed'),'true');
 await f('global-range').click();await f('track-from').fill(String(height));await f('track-to').fill(String(height));await ws.locator('.tf-range-apply').click();
 await ws.locator('.tf-track-start').click();const review=await ws.locator('.tf-track-confirm[open]').innerText();
 assert.match(review,/Index · Inscription ID/);assert.match(review,/1 block\./);
 console.log('Verified single-block review with secondary index');
 await ws.locator('.tf-confirm-start').click();
 const ready=ws.locator('[data-track-id="'+id+'"][data-job="ready"]');
 for(let i=0;i<500;i++){
  if(await ready.count())break;
  const state=await track(id).getAttribute('data-job');
  if(state==='error'||state==='blocked')throw Error('job '+state);
  await wait(200);
 }
 assert.equal(await ready.count(),1);
 const receipts=(await api('table/calculations')).runs,receipt=receipts.find(x=>x.definition?.recipe?.recipe?.child);
 assert.equal(receipts.length,1);assert.equal(receipt.state,'ready');
 const spans=(await api('table/segments')).runs;
 assert.equal(spans.length,1);assert(!spans[0].fields.includes('block'));
 console.log('Checked saved recipe and source',cold,receipt.values_hash,spans[0].fields);
 if(cold)assert(!posts.some(x=>x.includes('/calculations')));
 else {
   const result=(await storedValues(receipt)).tables.witnesses;
   assert.equal(result.layout,'columns');
   const keys=Object.keys(result.fields).filter(k=>!['input_index','item_index','occurrence','transaction_ordinal'].includes(k));
   assert.deepEqual(keys.sort(),single?['Inscription ID']:['Body bytes','Inscription ID','Script offset']);
   console.log('Verified selected columns only',keys);
   const p=result.parents.find(p=>p.tx_index===2006);
   const end=result.parents.find(p=>p.tx_index>2006)?.start??result.length;
   const key=(name,i)=>{const v=result.fields[name][i];return v?.$integer??v};
   assert.equal(end-p.start,2);
   assert.equal(p.txid,undefined,'The locator must not repeat the optional TX ID');
   assert.deepEqual(spans[0].fields,['header'],'Child calculation retains an anchor, not native inputs');
   for(const i of [0,1]){
    const at=p.start+i;
    assert.equal(key('Inscription ID',at),txid+'i'+i);
    if(!single)assert.equal(Number(key('Script offset',at)),[34,7426][i]);
    if(!single)assert.equal(Number(key('Body bytes',at)),[7328,365][i]);
    assert.equal(key('occurrence',at),i);
    assert.equal(key('item_index',at),1);
    assert.equal(key('input_index',at),0);
   }
   console.log('Verified indexed rows',result.length,'including both items in TX 2006');
 }
 await ws.locator('[role=tab][data-index-id="'+id+'"]').click();
 await entry('grid').locator('.ti-key').first().waitFor();
 if(!cold){
  const first=await entry('grid').locator('.ti-key').first().textContent();
  await entry('next').click();
  await entry('grid').locator('.ti-key').first().waitFor();
  assert.notEqual(first,await entry('grid').locator('.ti-key').first().textContent());
  await entry('order').selectOption('desc');await entry('search').click();
  await entry('grid').locator('.ti-key').first().waitFor();
  const descending=await entry('grid').locator('.ti-key').allTextContents();
  assert.equal(descending.length,10);assert.deepEqual(descending,[...descending].sort().reverse());
  console.log('Verified second page and descending key order');
 }
 await entry('mode').selectOption('exact');await entry('type').selectOption('text');
 await entry('lower').fill(txid+'i1');await entry('search').click();
 await entry('status').filter({hasText:/1 match\b/}).waitFor();
 const row=entry('grid').locator('tbody tr').filter({hasText:txid+'i1'});await row.waitFor();
 assert.equal(await entry('grid').getAttribute('data-mode'),'index');
 console.log('Exact text lookup',await row.innerText());
 await row.locator('button').first().click();
 const detail=f('index-child-row');
 await detail.locator('td').filter({hasText:txid+'i1'}).waitFor();
 assert.match(await detail.innerText(),/Occurrence 1/);
 if(!single)assert.match(await detail.innerText(),/Body bytes\s+365/);
 if(!single)assert.match(await detail.innerText(),/Script offset\s+7426/);
 console.log('Verified the pinned second child from saved columns',cold);
 if(!cold){
  await f('index-child-parent').click();
  const current=ws.locator('.tf-child-grid tr[aria-current="true"]');
  await current.waitFor();
  assert.equal(await current.getAttribute('data-occurrence'),'1');
  assert.match(await current.innerText(),new RegExp(txid+'i1'));
  console.log('Located exact occurrence in expanded Table');
 }
 assert.deepEqual(errors,[]);await page.goto('about:blank');await end();return receipt;
}
(async()=>{
 browser=await chromium.launch({channel:'chrome',headless:true,args:['--disable-background-networking']});
 page=await browser.newPage({viewport:{width:1536,height:970},reducedMotion:'reduce'});
 page.on('pageerror',e=>errors.push(String(e)));
 await page.route('**/*',route=>{
 const r=route.request(),url=new URL(r.url());if(url.origin!==base||url.pathname.endsWith('/block/fetch')){errors.push(url.href);return route.abort()}
 if(r.method()==='POST'){
 const data=r.postDataJSON();posts.push(url.pathname+'/'+(data?.action||''));
 if(url.pathname.endsWith('/calculations')&&data.values)snapshot=data.values;
 }return route.continue()});
 page.setDefaultTimeout(mode==='dense'?60000:22000);if(mode==='generic'||mode==='dense')return await generic();const saved=await run(false);posts.length=0;
 fs.renameSync(bodyPath,dir+'/withheld-fixture.raw');
 const replay=await run(true);
 assert.equal(saved.revision,replay.revision);assert.equal(saved.values_hash,replay.values_hash);console.log('PASS',sha(fs.readFileSync(exe)).toString('hex'));
})().catch(async e=>{console.error(e,posts.slice(-10),errors);process.exitCode=1;if(ws)console.error((await ws.locator('body').innerText().catch(()=>'' )).slice(-800),(await ws.locator('dialog[open]').allInnerTexts().catch(()=>[])).join(' ').slice(-520))}).finally(async()=>{await browser?.close();await end();fs.rmSync(dir,{recursive:true,force:true,maxRetries:4})});
