'use strict';
// node scripts/test-block-hash-http.js path/to/GatewayClient.exe path/to/disposable/QA/headers.bin
// The test only uses four headers from a separate, freshly synced QA session.
// The packaged executable and real profiles remain untouched.
const {chromium}=require('playwright');
const fs=require('node:fs'),cp=require('node:child_process'),assert=require('node:assert/strict'),path=require('node:path');
const [exe,headers]=process.argv.slice(2),origin='http://home.gateway';
assert(fs.statSync(exe).isFile()&&fs.statSync(headers).size>=320);
const dir=fs.mkdtempSync(path.join(require('node:os').tmpdir(),'gateway-test-block-hash-'));
fs.mkdirSync(dir+'/headers');
const fd=fs.openSync(headers,'r'),prefix=Buffer.alloc(320);
try{assert.equal(fs.readSync(fd,prefix,0,320,0),320)}finally{fs.closeSync(fd)}
fs.writeFileSync(dir+'/headers/headers.bin',prefix);
fs.writeFileSync(dir+'/settings.json',JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false}));
fs.writeFileSync(dir+'/setup.json',JSON.stringify({schema:2,completed:true,stage:6}));
const proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-http','127.0.0.1:0','-gateway-listen','127.0.0.1:0'],{windowsHide:true});
proc.stderr.pipe(process.stderr);
let browser,page,values,fail=true;
(async()=>{
 browser=await chromium.launch({channel:'chrome',headless:true});
 page=await browser.newPage({viewport:{width:1280,height:800},reducedMotion:'reduce',serviceWorkers:'block'});
 page.setDefaultTimeout(4500);
 page.on('pageerror',e=>console.error('pageerror',e.message));
 let base;
 for(let i=0;i<60&&!base;i++){
   try{base=JSON.parse(fs.readFileSync(path.join(dir,'runtime.json'))).url}catch{}
   if(!base)await page.waitForTimeout(100);
 }
 assert(base&&new URL(base).hostname==='127.0.0.1');
 const status=await fetch(base+'/api/v1/runtime/ping').then(r=>r.json());assert.equal(status.pid,proc.pid);
 const net=await fetch(base+'/api/v1/network').then(r=>r.json());assert(!net.enabled&&net.headers.header_height>=3);console.log('checked tip',net.headers.header_height);
 await page.context().route('**/*',async route=>{
  const req=route.request(),url=new URL(req.url());
  if(url.origin!==origin)return route.abort();
  if(req.method()==='POST'&&url.pathname.endsWith('/calculations')){
    if(fail){fail=false;return route.fulfill({status:409,json:{error:'Test receipt conflict.'}})}
    values=req.postDataJSON().values;
  }
  const response=await route.fetch({url:base+url.pathname+url.search,headers:{...req.headers(),origin:base,referer:base+'/'}});
  if(response.status()>=400)console.log(response.status(),url.pathname,(await response.text()).slice(0,100));
  return route.fulfill({response});
 });
 await page.goto(origin+'/?resolve=table.gateway');
 assert(await page.evaluate(()=>!isSecureContext&&!crypto.subtle));
 const ws=page.frameLocator('#indexes-module'),tl=ws.locator('#index-timeline');
 const hit=async x=>{await x.scrollIntoViewIfNeeded();await x.click()};
 for(const id of ['blocks','headers']){
  const x=tl.locator('[data-track-group="'+id+'"] .tf-branch-toggle');
  if(await x.getAttribute('aria-expanded')!=='true')await hit(x);
 }
 assert.equal(await tl.locator('[data-track-id="blocks.header_id"]').count(),0);
 const sha=b=>require('node:crypto').createHash('sha256').update(b).digest();
 const expected=[0,1,2,3].map(i=>sha(sha(prefix.subarray(i*80,i*80+80))).reverse().toString('hex'));
 for(const id of ['blocks.height','blocks.block_hash']){
   const field=tl.locator('[data-track-id="'+id+'"]');
   assert.equal(await field.locator('.tf-arm').count(),0);
   assert.deepEqual(JSON.parse(await field.locator('canvas').getAttribute('data-coverage')),[{from:0,to:3}]);
 }
 // Exercise ordinary user formulas and the previous conflict/retry path
 // independently of automatic header coverage.
 await hit(ws.locator('#tf-field-menu'));await hit(ws.locator('#tf-new'));
 await ws.locator('#tf-scope').selectOption('blocks');
 const formula=ws.locator('#tf-expression');
 await formula.fill('Verification hash = REVERSE_BYTES(HASH256(header_hex))');
 await formula.press('Enter');
 const field=tl.locator('[data-track-id="custom:blocks:verification hash"]');
 await hit(field.locator('.tf-arm'));
 await hit(ws.locator('#tf-global-range'));
 await ws.locator('#tf-track-from').fill('0');await ws.locator('#tf-track-to').fill('3');
 await hit(ws.locator('.tf-range-apply'));await hit(tl.locator('.tf-track-start'));await hit(ws.locator('.tf-confirm-start'));
 const banner=ws.locator('.tf-index-error');
 await banner.waitFor();assert.match(await banner.innerText(),/Test receipt conflict/);
 await hit(banner.getByText('Review range'));await hit(ws.locator('.tf-confirm-start'));
 for(let i=0;i<50&&!values;i++)await page.waitForTimeout(100);
 assert.deepEqual(values.tables.blocks.parents.map(row=>row.block_hash),expected);
 assert.deepEqual(values.tables.blocks.fields['Verification hash'],expected);
 await banner.waitFor({state:'hidden'});
 await tl.evaluate(()=>new Promise((resolve,reject)=>{const poll=()=>{if(!timeline.tableControls().stats().busy)return resolve(true);setTimeout(poll,50)};setTimeout(()=>reject(Error('Retry timed out')),4500);poll()}));
 const stats=await tl.evaluate(()=>timeline.tableControls().stats());
 console.log(stats.state,stats.message,'stale',await banner.isVisible());assert.equal(stats.state,'ready');
})().catch(async e=>{console.error(e.message);if(page)for(const f of page.frames())console.log((await f.locator('body').innerText().catch(()=>'' )).slice(-380));process.exitCode=1}).finally(async()=>{await browser?.close();if(proc.exitCode===null&&proc.pid){
 const exit=new Promise(resolve=>proc.once('exit',resolve));
 proc.kill();await exit;
}
fs.rmSync(dir,{recursive:true,force:true,maxRetries:4});});
