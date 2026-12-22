'use strict';
// Usage: node scripts/test-table-global-children-packaged.js <exe> <QA headers.bin through 841922> [screenshots]
// The QA files are read only. No contact with existing profiles or live peers.
const fs=require('node:fs'),cp=require('node:child_process'),assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require('playwright'),sha=b=>require('node:crypto').createHash('sha256').update(b).digest();
const [exe,fixture,shots]=process.argv.slice(2);
const height=841922,hash='000000000000000000026973e7ee32a58cb01e6e0f959909f946af1d33264387';
const txid='5955a1d5dc4492bbd68838df50447b0a010713c5d656536462b62441d964fa9b';
const raw=fs.readFileSync(path.join(process.cwd(),'docs/bitmap-evidence/parcel-0-0/'+height+'-'+hash+'.raw'));
const headers=fs.readFileSync(fixture).subarray(0,80*(height+1));
assert.equal(headers.length,80*(height+1));assert(raw.subarray(0,80).equals(headers.subarray(-80)));assert.equal(sha(sha(raw.subarray(0,80))).reverse().toString('hex'),hash);
const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-global-child-'));
for(const sub of ['headers','indexes/sources'])fs.mkdirSync(dir+'/'+sub,{recursive:true});
const bodyPath=dir+'/indexes/sources/'+hash+'.block';
fs.writeFileSync(bodyPath,raw);fs.writeFileSync(dir+'/headers/headers.bin',headers);
fs.writeFileSync(dir+'/settings.json',JSON.stringify({onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true,serve_data:false,share_cache:false}));
fs.writeFileSync(dir+'/setup.json',JSON.stringify({schema:2,completed:true,stage:6}));
const wait=n=>new Promise(r=>setTimeout(r,n));
let base,browser,page,ws,proc;
const api=async k=>(await fetch(base+'/api/v1/'+k)).json();
const errors=[],posts=[];
const f=id=>ws.locator('#tf-'+id),track=id=>ws.locator('[data-track-id="'+id+'"]');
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

async function indexFields(names){
 for(const g of ['blocks','transactions','inputs','outputs','witnesses',group])await branch(g);
 for(const tag of names) {
   const arm=track(tag).locator('.tf-arm');
   if(await arm.getAttribute('aria-pressed')!=='true')await arm.click();
 }
 const selected=await ws.locator('[data-track-id] .tf-arm[aria-pressed=true]').evaluateAll(ns=>ns.map(x=>x.closest('[data-track-id]').dataset.trackId));
 assert.deepEqual(selected.sort(),[...names].sort());
 await f('global-range').click();await f('track-from').fill(String(height));await f('track-to').fill(String(height));
 await ws.locator('.tf-range-apply').click();
 await ws.locator('.tf-track-start').click();
 const review=ws.locator('.tf-track-confirm[open]'); await review.waitFor();
 const notes=await review.locator('.tf-review-secondary').allTextContents();
 console.log('Review',notes);
 assert.equal(notes.length,4);
 assert(!posts.some(x=>x.includes('/build')));
 await ws.locator('.tf-confirm-start').click();
 for(let i=0;i<1000;i++){
   const state=await track(id).evaluate(n=>timeline.tableControls().stats());
   if(!state.busy&&state.state==='ready')break;
   if(!state.busy&&['error','blocked','stopped'].includes(state.state)||i===999)throw Error('Timeline '+state.message);
   await wait(180);
 }
 for(const tag of names)assert.equal(await track(tag).getAttribute('data-job'),'ready',tag);
}
const saved=key=>f('saved-'+key);
const rows=()=>saved('grid').locator('tbody tr');
const cells=field=>rows().locator('td[data-field="'+field+'"]');
const shot=async name=>{if(shots){fs.mkdirSync(shots,{recursive:true});await page.screenshot({path:path.join(shots,name+'.png')});}};
async function ready(pattern){
 await ws.locator('#tf-saved-sheet[aria-busy="false"]:visible').waitFor();
 const status=await saved('status').innerText();
 if(pattern)assert.match(status,pattern);
 return status;
}
async function checkUI(cold){
 if(cold){
   await saved('name').filter({hasText:'Inscriptions · Body bytes'}).waitFor();
   await ready(/142 rows/);
 }
 await f('tables').click();
 await f('global-group').selectOption('witnesses');
 await f('global-field').selectOption('');await f('global-open').click();
 console.log('Witness coverage',await ready());
 await saved('column').selectOption('position:txid');
 await saved('query').fill(txid);await saved('search').click();await ready(/matches/);
 const script=rows().filter({has:ws.locator('td[data-field="item_index"]').filter({hasText:/^1$/})})
   .filter({has:ws.locator('td[data-field="input_index"]').filter({hasText:/^0$/})});
 assert.equal(await script.count(),1);
 await script.locator('.tf-related').selectOption({label:'Inscriptions'});await ready(/2 matches/);
 assert.deepEqual(await cells('Inscription ID').allTextContents(),[txid+'i0',txid+'i1']);
 assert.deepEqual(await cells('Body bytes').allTextContents(),['7328','365']);
 assert.deepEqual(await cells('occurrence').allTextContents(),['0','1']);
 await shot('inscriptions-scoped');
 await saved('unpin').click();await ready(/142 rows/);
 await saved('column').selectOption('Inscription ID');
 await saved('query').fill(txid+'i1');await saved('search').click();await ready(/1 match.*index/);
 assert.equal(await cells('Body bytes').innerText(),'365');
 assert.equal(await cells('item_index').innerText(),'1');
 await shot('inscription-by-id');
 await rows().first().locator('.tf-related').selectOption({label:'This witness item'});await ready(/1 match/);
 assert.equal(await cells('item_index').innerText(),'1');assert.equal(await cells('txid').innerText(),txid);
 await rows().first().locator('.tf-related').selectOption({label:'This input'});await ready(/1 match/);
 assert.equal(await cells('input_index').innerText(),'0');assert.equal(await cells('txid').innerText(),txid);
 await rows().first().locator('.tf-related').selectOption({label:'Transaction'});await ready(/1 match/);
 assert.equal(await cells('txid').innerText(),txid);
 await rows().first().locator('.tf-related').selectOption({label:'Inscriptions'});await ready(/2 matches/);
 await saved('unpin').click();await ready(/142 rows/);
 await saved('grid').locator('th[data-field="Body bytes"] button').click();await ready(/142 rows/);
 assert.equal(await cells('Inscription ID').count(),0);
 assert.equal(await saved('type').inputValue(),'integer');await saved('match').selectOption('range');
 await saved('query').fill('365');await saved('upper').fill('365');await saved('search').click();await ready(/match/);
 // The child stores its ordinal in the hierarchy. Its parent owns the
 // optional ID, which should resolve even from a single-column projection.
 const match=rows().filter({has:ws.locator('td[data-field="tx_index"]').filter({hasText:/^2,?006$/})})
   .filter({has:ws.locator('td[data-field="occurrence"]').filter({hasText:/^1$/})});
 assert.equal(await match.count(),1);
 assert.equal(await match.locator('td[data-field="Body bytes"]').innerText(),'365');
 await match.locator('.tf-related').selectOption({label:'Transaction'});await ready(/1 match/);
 assert.equal(await cells('txid').innerText(),txid);
 await saved('unpin').click();await ready();
 await f('tables').click();await f('global-group').selectOption(group);
 await f('global-field').selectOption(group+':body%20bytes');await f('global-open').click();await ready(/142 rows/);
 console.log('PASS scoped witness → child table → transaction → child table, full field projection and body size filter',cold?'offline with the raw file withheld':'after Timeline');
}
async function full(cold){
 await start();
 if(!cold){
   await f('tables').click();await f('table-example').click();
   await f('table-save').click();await f('tables-dialog').waitFor({state:'hidden'});
   const tracks=['transactions.txid','inputs.prev_txid','outputs.value_sats',id];
   assert.equal(await ws.locator('[role=tab][data-index-id]').count(),0);
   for(const [n,key] of tracks.entries()){
     await f('index-add-tab').click();
     await f('index-tab-level').selectOption(key===id?group:key.split('.')[0]);
     await f('index-tab-field').selectOption(key);
     await f('index-tab-name').fill('Lookup '+n);
     assert.equal(await f('index-tab-automatic').isChecked(),false);
     await f('index-tab-automatic').check();
     await f('index-tab-save').click();
     await f('index-main').click();
   }
   assert.equal(posted.length,0);
   await indexFields([...tracks,'witnesses.data',group+':body%20bytes']);
   assert.equal(await ws.locator('[role=tab][data-index-id]').count(),4);
   console.log('Explicit Live lookup commits from the browser',posted);
   // The Windows worker also builds approved lookups while Chrome is closed.
   // Check the actual lookup states below, including after the cold restart.
   assert(posted.every(k=>['txid','prev_txid','value_sats','Inscription ID'].includes(k)));
 }
 await checkUI(cold);
 const results=await f('tables').evaluate(async(_,height)=>{
    const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
    const engine=GatewayExpressions.compile({columns}),book={name:'QA',functions:[],formulas:[]};
    const workbook=()=>({columns,fields:engine.fields,config:{functions:[],formulas:[],external:[]},data:{format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',expressions:'table-expression-v1',fingerprint:engine.fingerprint}});
    const model=GatewayTableIndexDefinitions.create({read:()=>({book,engine}),workbook});
    const signal=new AbortController().signal,results={};
    for(const group of ['outputs','transactions','inputs','witnesses','blocks','headers','child:inscriptions']){
      const {fields,sources,warnings}=await model.globalSources(group,signal,null,{from:height,to:height});
      const key=model.globalKey(group),lookup=fields.find(f=>f.track===key)?.lookup;
      const out=results[group]={lookup,warnings,sources:sources.length};
      if(group.startsWith('child:'))continue;
      const body={sources,group,fields:[key],from:height,to:height,limit:3,offset:0};
      const read=async()=>{
        const response=await fetch('/api/v1/table/global',{method:'POST',body:JSON.stringify(body),headers:{'Content-Type':'application/json'}});
        if(!response.ok)throw Error(group+' '+await response.text());
        return response.json();
      };
      const sample=await read();
      out.rows=sample.total;
      if(!sample.total||!sample.rows[0])throw Error('Empty '+group+' '+JSON.stringify(out));
      const value=sample.rows[0].values[key];
      if(value!=null){
        const exact={kind:typeof value==='number'?'integer':'text',value:String(value)};
        body.where=[{key,lower:exact,upper:exact}];
        const narrow=await read();
        out.exact=narrow.total;out.mode=narrow.search_mode;
      }
    }
    return results;
 },height);
 console.log('Results',cold,JSON.stringify(results));
 for(const tag of ['transactions','inputs','outputs','child:inscriptions']){
   assert(results[tag].lookup.ready,tag);
   if(!tag.startsWith('child:'))assert(results[tag].exact,tag);
   assert.equal(results[tag].warnings.length,0,tag);
 }
 if(cold)assert(!posts.some(x=>/\/(advance|append|build|resume|create)$/.test(x)||/\/calculations\/$/.test(x)),posts.join());
 assert.deepEqual(errors,[]);await page.goto('about:blank');await end();return results;
}
const posted=[];
(async()=>{
 browser=await chromium.launch({channel:'chrome',headless:true,args:['--disable-background-networking']});
 page=await browser.newPage({viewport:{width:1536,height:970},reducedMotion:'reduce'});
 page.on('pageerror',e=>errors.push(String(e)));
 await page.route('**/*',route=>{
 const r=route.request(),url=new URL(r.url());if(url.origin!==base||url.pathname.endsWith('/block/fetch')){errors.push(url.href);return route.abort()}
 if(r.method()==='POST'){
 const data=r.postDataJSON();posts.push(url.pathname+url.search+'/'+(data?.action||''));
 if(data?.action==='build')posted.push(data.field);
 }return route.continue()});
 page.setDefaultTimeout(18000);
 const results=await full(false);posts.length=0;
 fs.renameSync(bodyPath,dir+'/withheld-fixture.raw');
 const again=await full(true);
 console.log("Verified after restart with block 841922 withheld and no primary or secondary writes");
 assert.deepEqual(again,results);console.log('PASS offline explicit build, read-only restart, source binding and Go queries',sha(fs.readFileSync(exe)).toString('hex'));
})().catch(async e=>{console.error(e,posts.slice(-14),errors);await shot('children-failure').catch(()=>{});process.exitCode=1;if(ws)console.error((await ws.locator('body').innerText().catch(()=>'' )).slice(-1150),(await ws.locator('dialog[open]').allInnerTexts().catch(()=>[])).join(' ').slice(-520))}).finally(async()=>{await browser?.close();await end();console.log('Finished isolated QA')});
