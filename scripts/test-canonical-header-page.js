'use strict';
// Use an isolated QA header fixture only. Never open the user's profile.
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),cp=require('node:child_process');
const assert=require('node:assert/strict'),{chromium}=require('playwright'),{createHash}=require('node:crypto');
const [exe,fixture]=process.argv.slice(2);
const data=fs.readFileSync(fixture);assert(data.length>=4033*80);
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-header-view-')),file=dir+'/headers/headers.bin';
const wait=ms=>new Promise(r=>setTimeout(r,ms));
const sha=b=>createHash('sha256').update(b).digest();
const hex=b=>Buffer.from(b).reverse().toString('hex');
const keys=['version','previous_hash','merkle_root','timestamp','bits','nonce'];
fs.writeFileSync(dir+'/settings.json',JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false,update_checks:false}));
fs.writeFileSync(dir+'/setup.json',JSON.stringify({schema:2,completed:true,stage:6}));
let proc,base,browser,page;
async function stop(){
 if(!proc||proc.exitCode!==null)return;
 const exit=new Promise(r=>proc.once('exit',r));proc.kill();await exit;
}
async function api(k){
 const r=await fetch(base+'/api/v1/'+k);assert(r.ok,k+' '+r.status);return r.json();
}
async function launch(){
 proc=cp.spawn(exe,['-data',dir,'-no-open','-no-tray','-http','127.0.0.1:0','-gateway-listen','127.0.0.1:0'],{windowsHide:true});
 base=null;
 for(let i=0;i<140&&!base;i++){await wait(100);try{const r=JSON.parse(fs.readFileSync(dir+'/runtime.json'));if(r.pid===proc.pid)base=new URL(r.url).origin}catch{}}
 assert(base);assert.equal((await api('runtime/ping')).pid,proc.pid);assert.equal((await api('network')).enabled,false);
}
async function confirm(n){
 const fields=(await api('index/progress')).header_fields;
 assert.equal(fields.through,n);assert(fields.enabled&&fields.paused&&fields.offline);
 const raw=data.subarray(n*80,n*80+80);
 const digest=hex(sha(sha(raw)));assert.equal(fields.block_hash,digest);
 const row=(await api('table/blocks?heights='+n+'&formula_data=1')).rows[0];
 assert.equal(row.height,n);assert.equal(row.block_hash,digest);assert.equal(row.header_hex,raw.toString('hex'));
 assert.deepEqual(keys.map(k=>row[k]),[raw.readInt32LE(0),hex(raw.subarray(4,36)),hex(raw.subarray(36,68)),raw.readUInt32LE(68),raw.readUInt32LE(72),raw.readUInt32LE(76)]);
 const stage=page.frameLocator('#indexes-module').locator('#index-timeline');
 const tracks=['source.header','blocks.height','blocks.block_hash'];
 let spans;
 for(let i=0;i<70;i++){
  spans=await stage.evaluate((_,ids)=>ids.map(id=>timeline.tableControls()?.lookup('table.'+id)?.coverage),tracks);
  if(spans.every(s=>s?.length===1&&s[0].start_height===0&&s[0].end_height===n))break;
  await wait(200);
 }
 assert.deepEqual(spans,tracks.map(()=>[{start_height:0,end_height:n}]));
 for(const key of keys)assert.equal(await stage.locator('[data-track-id="blocks.'+key+'"]').count(),0);
 console.log('PASS six Table header values and matching Headers, Height and Block hash coverage through',n,digest);
}
(async()=>{
 browser=await chromium.launch({channel:'chrome',headless:true});
 const writes=[],errors=[];
 async function open(){
  page=await browser.newPage({viewport:{width:1400,height:900}});
  page.on('request',r=>{if(r.method()==='POST'&&r.url().includes('/api/v1/table/'))writes.push(r.url())});
  page.on('pageerror',e=>errors.push(e.message));
  await page.goto(base+'/?resolve=table.gateway');
  await page.frameLocator('#indexes-module').locator('.sheet-pager:visible').first().waitFor();
 }
 await launch();await open();await confirm(0);
 await page.close();await stop();
 fs.writeFileSync(file,data.subarray(0,2017*80));await launch();await open();await confirm(2016);
 fs.appendFileSync(file,data.subarray(2017*80,4033*80));await confirm(4032);
 const changed=Buffer.from(data.subarray(0,4033*80));changed[90]^=1;
 fs.writeFileSync(file,changed);await confirm(0);
 assert.equal((await api('table/blocks?heights=1,4032')).rows.filter(r=>r.version!=null).length,0);
 fs.writeFileSync(file,data.subarray(0,4033*80));await confirm(4032);
 assert.deepEqual(writes,[]);assert.deepEqual(errors,[]);
 assert(!fs.existsSync(dir+'/timeline/table-fields-v1/live'));
 console.log('PASS offline fresh launch, restart, append, historical damage and recovery, zero browser Table writes');
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{
 await browser?.close();await stop();fs.rmSync(dir,{recursive:true,force:true,maxRetries:4});
});
