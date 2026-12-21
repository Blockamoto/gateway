'use strict';
// node scripts/test-child-standalone-packaged.js <exe> <QA headers.bin> [--keep] [--qa-dir <folder>]
// --keep leaves only the isolated offline Gateway running after a successful test.
// A different browser profile needs to save the same example to see its receipts.
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),cp=require('node:child_process');
const assert=require('node:assert/strict'),{chromium}=require('playwright');
const sha=b=>require('node:crypto').createHash('sha256').update(b).digest();
const [program,fixture,...args]=process.argv.slice(2),exe=path.resolve(program);
const qa=args.indexOf('--qa-dir'),keep=args.includes('--keep');
const parent=qa<0?os.tmpdir():path.resolve(args[qa+1]);
const first=792435,last=792438,counts=[877,127,830,986];
const ids=[
 '4f44f24d0fa6d5985b612130c136cab2b4b6f1f4c98968227f4987146a498e69i0',
 '9fb1deffa20a062a095c485a3b53b91cd7a46011b7b7f27c0f348bdcd3f5f7eei0',
 '67ee793d0a6d419870b3080d71d03a3b3c826f1b8d3e59a021d7922a358a0f70i0',
 '83389826671408386a8d91cdb8f4876681d86fb62e3468b1d9fe3d6a1b0c9b8ci0'
];
const headers=fs.readFileSync(fixture).subarray(0,80*(last+1));
assert.equal(headers.length,80*(last+1));
const evidence=path.join(__dirname,'../docs/bitmap-evidence');
const blocks=counts.map((_,i)=>{
 const height=first+i,header=headers.subarray(height*80,(height+1)*80);
 const hash=sha(sha(header)).reverse().toString('hex');
 const raw=fs.readFileSync(path.join(evidence,i?'inventory-live/'+height+'-'+hash+'.raw':'genesis-block.raw'));
 assert(raw.subarray(0,80).equals(header));
 return {hash,raw};
});
fs.mkdirSync(parent,{recursive:true});
const dir=fs.mkdtempSync(path.join(parent,'gateway-standalone-'));
const wait=n=>new Promise(r=>setTimeout(r,n));
let proc,base,browser,page,ws,retained=false;
const errors=[],writes=[],unique=new Set();
const f=id=>ws.locator('#tf-'+id),saved=id=>f('saved-'+id);
const group='child:inscriptions',track=name=>ws.locator('[data-track-id="'+group+':'+encodeURIComponent(name.toLowerCase())+'"]');
const api=async k=>(await fetch(base+'/api/v1/'+k)).json();
async function start(){
 const previous=base;
 proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-gateway-listen','127.0.0.1:0'],
  {cwd:dir,windowsHide:true,detached:keep,stdio:'ignore'});
 let failure;proc.once('error',e=>failure=e);
 for(let n=0;n<300;n++){
  await wait(100);
  if(failure)throw failure;
  assert.equal(proc.exitCode,null,'Gateway quit before startup');
  let runtime;
  try{runtime=JSON.parse(fs.readFileSync(path.join(dir,'runtime.json')))}catch{continue}
  if(runtime.pid!==proc.pid)continue;
  const url=new URL(runtime.url);assert.equal(url.hostname,'127.0.0.1');base=url.origin;
  assert.equal((await api('runtime/ping')).pid,proc.pid);
  const network=await api('network');
  assert(!network.enabled&&!network.core_enabled&&!network.core_mount_enabled);
  assert.equal(path.resolve(network.data_directory),dir);
  const verified=(await api('index/progress')).header_fields;
  assert.equal(verified.through,last);assert.equal(verified.block_hash,blocks.at(-1).hash);
  if(previous)assert.equal(base,previous);
  await page.goto(base+'/?resolve=table.gateway');
  ws=page.frameLocator('#indexes-module');await f('tables').waitFor();return;
 }
 throw Error('No runtime in '+dir);
}
async function stop(){
 if(!proc?.pid||proc.exitCode!==null||proc.signalCode!==null)return;
 const exit=new Promise(r=>proc.once('exit',r));proc.kill();await exit;
}
async function build(lo,hi,names){
 for(const name of ['Inscription ID','Content type','Body bytes']){
  const arm=track(name).locator('.tf-arm');
  if((await arm.getAttribute('aria-pressed')==='true')!==names.includes(name))await arm.click();
 }
 await f('global-range').click();await f('track-from').fill(String(first+lo));await f('track-to').fill(String(first+hi));
 await ws.locator('.tf-range-apply').click();await ws.locator('.tf-track-start').click();
 const review=ws.locator('.tf-track-confirm[open]');
 await review.waitFor();assert.match(await review.innerText(),/2 blocks/);
 if(names.includes('Inscription ID'))assert.match(await review.innerText(),/Secondary index/);
 const before=writes.length;
 await ws.locator('.tf-confirm-start').click();
 for(let n=0;n<900;n++){
  await wait(200);
  const state=await track(names[0]).getAttribute('data-job');
  if(state==='error'||state==='blocked')throw Error('Timeline '+state);
  if(state==='ready'&&writes.length>before)break;
 }
 const parts=writes.slice(before);
 assert(parts.length>0,'Missing saved calculation');
 const totals=[0,0];
 for(const result of parts){
  assert.equal(result.layout,'columns');
  for(const name of names)assert.equal(result.fields[name].length,result.length);
  result.parents.forEach(({height,start,txid},i)=>{
   assert(height>=first+lo&&height<=first+hi);
   const end=result.parents[i+1]?.start??result.length;
   totals[height-first-lo]+=end-start;
   if(names.includes('Inscription ID'))for(let j=start;j<end;j++){
    const key=result.fields['Inscription ID'][j];
    assert.equal(key,txid+'i'+result.fields.transaction_ordinal[j]);
    assert(!unique.has(key),'Repeated ID '+key);
    unique.add(key);
   }
  });
 }
 assert.deepEqual(totals,counts.slice(lo,hi+1));
 for(const name of names)assert.equal(await track(name).getAttribute('data-job'),'ready');
 console.log('Saved',first+lo,first+hi,names,totals);
}
const rows=()=>saved('grid').locator('tbody tr');
const cells=name=>rows().locator('td[data-field="'+name+'"]');
const total=async()=>saved('status').filter({hasText:/2,?820 rows/}).waitFor();
async function exact(i){
 await saved('column').selectOption('Inscription ID');await saved('query').fill(ids[i]);await saved('search').click();
 await saved('status').filter({hasText:/\b1 match\b/}).waitFor();
 await cells('Inscription ID').filter({hasText:ids[i]}).waitFor();
 assert.equal(await rows().count(),1);
 assert.equal((await cells('height').innerText()).replace(/,/g,''),String(first+i));
 if(i===1||i===2)assert.match(await cells('Body bytes').innerText(),/\d/);
 console.log('Exact',first+i,ids[i]);
}
async function verify(cold){
 if(!cold){
  await f('tables').click();await f('table-list').selectOption('Inscriptions');await f('table-open').click();
 }
 const tab=ws.locator('[role=tab][data-table-name="Inscriptions"]');
 await tab.click();await f('saved-sheet').waitFor();await total();
 const coverage=await saved('coverage').innerText();console.log('Coverage',coverage);
 assert.match(coverage,/partial/i);assert.match(coverage,/792,?435/);assert.match(coverage,/792,?438/);
 assert.equal(await rows().count(),25);
 const initial=await cells('Inscription ID').allTextContents();
 await saved('next').click();await saved('status').filter({hasText:/26\D+50/}).waitFor();
 const next=await cells('Inscription ID').allTextContents();
 assert.equal(new Set([...initial,...next]).size,50);
 await saved('prev').click();await saved('status').filter({hasText:/\b1\D+25/}).waitFor();
 assert.deepEqual(await cells('Inscription ID').allTextContents(),initial);
 for(const i of [0,3,1,2]){
  await exact(i);await saved('clear').click();await total();assert.equal(await saved('query').inputValue(),'');
 }
 if(cold){
  await exact(2);
  await rows().locator('.tf-saved-jump').click();
  const current=ws.locator('.tf-child-grid tr[aria-current="true"]');
  await current.waitFor();assert.equal(await current.getAttribute('data-occurrence'),'0');
  assert.match(await current.innerText(),new RegExp(ids[2]));
  console.log('Nested jump verified');
 }
 assert.deepEqual(errors,[]);
}
(async()=>{
 for(const sub of ['headers','indexes/sources'])fs.mkdirSync(path.join(dir,sub),{recursive:true});
 for(const {hash,raw} of blocks)fs.writeFileSync(path.join(dir,'indexes/sources',hash+'.block'),raw);
 fs.writeFileSync(path.join(dir,'headers/headers.bin'),headers);
 fs.writeFileSync(path.join(dir,'settings.json'),JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false,lan_discovery:false}));
 fs.writeFileSync(path.join(dir,'setup.json'),JSON.stringify({schema:2,completed:true,stage:6}));
 browser=await chromium.launch({channel:'chrome',headless:true,args:['--disable-background-networking']});
 page=await browser.newPage({viewport:{width:1536,height:970},reducedMotion:'reduce'});
 page.setDefaultTimeout(30000);
 page.on('pageerror',e=>errors.push(String(e)));
 const starts=new Map();
 page.on('request',r=>{if(r.url().includes('calculations?child=page'))starts.set(r,performance.now())});
 page.on('requestfinished',async r=>{
  if(!starts.has(r))return;
  const elapsed=Math.round(performance.now()-starts.get(r));starts.delete(r);
  const response=await r.response();if(!response)return;
  const raw=await response.body().catch(()=>null);if(!raw)return;
  const result=JSON.parse(raw);
  console.log('Page',r.postDataJSON().search?'exact':'browse',elapsed,'ms',raw.length,'bytes',result.total,result.search_mode||'-',result.error||'');
  if(raw.length>1024*1024||result.rows?.length>25)errors.push('Page exceeded expected budget');
  if(r.postDataJSON().search&&result.search_mode!=='index')errors.push('Expected exact ID index');
 });
 await page.route('**/*',route=>{
  const r=route.request(),url=new URL(r.url());
  if(url.origin!==base||url.pathname.endsWith('/block/fetch')){errors.push(url.href);return route.abort()}
  if(r.method()==='POST'&&url.pathname.endsWith('/calculations')){
   const values=r.postDataJSON()?.values;if(values)writes.push(values.tables.witnesses);
  }
  return route.continue();
 });
 await start();
 await f('tables').click();await f('table-example').click();await f('table-save').click();
 await f('tables-dialog').waitFor({state:'hidden'});
 await f('index-add-tab').click();
 const entry=id=>f('index-tab-'+id);
 await entry('level').selectOption(group);await entry('field').selectOption(group+':inscription%20id');
 await entry('name').fill('Inscription ID');await entry('save').click();
 await entry('empty').waitFor();await f('index-main').click();
 for(const name of ['blocks','transactions','inputs','witnesses',group]){
  const t=ws.locator('[data-track-group="'+name+'"] .tf-branch-toggle').first();
  if(await t.getAttribute('aria-expanded')!=='true')await t.click();
 }
 await build(0,1,['Inscription ID','Content type']);
 await build(2,3,['Inscription ID','Content type']);
 assert.equal(unique.size,2820);
 await build(1,2,['Body bytes']);
 await verify(false);
 await page.goto('about:blank');await stop();writes.length=0;
 await start();await verify(true);assert.equal(writes.length,0,'Cold open rewrote calculation values');
 console.log('PASS packaged standalone table, 2820 unique rows, two ranges, overlapping projection, cold reopen',sha(fs.readFileSync(exe)).toString('hex'));
 if(keep){
  await browser.close();browser=null;proc.unref();retained=true;
  console.log('Offline QA client',proc.pid,base+'/?resolve=table.gateway',dir);
 }
})().catch(async e=>{
 console.error(e,errors);
 if(ws)console.error((await ws.locator('body').innerText({timeout:2000}).catch(()=>'')).slice(-1000),
  (await ws.locator('dialog[open]').allInnerTexts().catch(()=>[])).join(' ').slice(-640));
 process.exitCode=1;
}).finally(async()=>{
 await browser?.close();
 if(!retained){await stop();fs.rmSync(dir,{recursive:true,force:true,maxRetries:4})}
});
