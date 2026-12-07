'use strict';
// Read-only check against the dedicated two-block developer fixture.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
let chromium;
try{({chromium}=require('playwright'))}catch{({chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')))}
const savedOnly=process.argv.includes('--saved-only');
const incomplete=process.argv.includes('--missing-fields');
const profile=path.resolve('build/review',incomplete?'collections-broken-dex':savedOnly?'collections-no-bodies':'collections-candidate','profile');
const {url}=require(path.join(profile,'runtime.json'));
if(savedOnly||incomplete){
 const fs=require('node:fs');
 assert(require(path.join(profile,'settings.json')).network_disabled);
 for(const folder of ['blocks','indexes/sources']){
   const dir=path.join(profile,folder);
   if(fs.existsSync(dir))assert(!fs.readdirSync(dir,{recursive:true}).some(name=>name.endsWith('.block')));
 }
}
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(url));
const tx='4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b';
(async()=>{
 const b=await chromium.launch({channel:'msedge'});
 try{
 for(const width of [1290,390]){
 const p=await b.newPage({viewport:{width,height:860},reducedMotion:'reduce'});
 p.setDefaultTimeout(10000);
 const errors=[];p.on('pageerror',e=>errors.push(e.message));
 const f=p.frameLocator('#indexes-module'),box=f.locator('#table-collections .collection-browser[open]');
 const source=name=>f.locator('#table-source-'+name);
 const verifySource=async name=>{
   const panel=f.locator('#workspace-table-panel[data-table-source="'+name+'"]');
   await panel.waitFor();
   for(const key of ['bitcoin','collections']){
     const control=source(key);
     await control.waitFor();
     assert.equal(await control.getAttribute('aria-pressed'),String(key===name));
     assert.equal(await control.innerText(),key==='bitcoin'?'Bitcoin':'Collections');
   }
   await box.waitFor({state:name==='collections'?'visible':'hidden'});
   await f.locator('#indexed-fields-panel').waitFor({state:name==='bitcoin'?'visible':'hidden'});
   assert(await panel.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Source panel overflows at '+width);
 };
 const switchTo=async name=>{await source(name).click();await verifySource(name)};
 const button=name=>box.getByRole('button',{name,exact:true}).first();
 const select=(name,v)=>box.getByRole('combobox',{name,exact:true}).first().selectOption(v);
 const fill=(name,v)=>box.getByLabel(name,{exact:true}).first().fill(v);
 const note=box.locator('.cb-note');
 const expectKind=async kind=>{
   const badge=box.locator('.cb-kind[data-kind="'+kind+'"]');
   await badge.waitFor();
   assert.match(await badge.innerText(),new RegExp(kind,'i'));
 };
 const command=async s=>{await p.locator('#address').fill(s);await p.locator('#address').press('Enter')};
 try{
 await p.goto(url+'/?resolve=collections.gateway');await box.waitFor();
 await box.locator('select').first().waitFor();
 await verifySource('collections');
 assert.equal(await box.evaluate(n=>!!n.closest('dialog')),false);
 await switchTo('bitcoin');
 await switchTo('collections');
 await select('Recipe',{label:'Collections QA'});
 await button('Positions').waitFor();
 assert.equal(await button('Records').getAttribute('aria-pressed'),'true');
 await select('Collection','ids');
 await expectKind('records');
 assert.equal(await box.getByLabel('View',{exact:true}).count(),0);
 if(!savedOnly&&!incomplete){
   await select('Collection','sats');
   await select('View','snapshot');
   await fill('As of block','1');await button('Show').click();
   const ranges=box.getByRole('table',{name:'Unspent sat ranges after block 1'});
   await ranges.getByText('5,000,000,000',{exact:true}).waitFor();
   await ranges.getByRole('button',{name:'Sat ranges',exact:true}).click();
   await ranges.getByText('Unspent',{exact:true}).or(ranges.getByText('unspent',{exact:true})).first().waitFor();
   await switchTo('bitcoin');await switchTo('collections');
   assert.equal(await box.getByLabel('View',{exact:true}).inputValue(),'snapshot');
   assert.equal(await box.locator('.cb-results table').count(),0);
   await select('Collection','owners');await select('View','snapshot');
   await button('Show').click();
   await box.getByRole('table',{name:'Address UTXOs after block 1'}).waitFor();
   await select('Collection','ids');
   assert.equal(await box.getByLabel('View',{exact:true}).count(),0);
   assert.equal(await box.locator('.cb-results table').count(),0);
 }

 const vials=box.getByRole('combobox',{name:'Collection',exact:true});
 assert.match(await vials.locator('option:checked').innerText(),/Ids/i);
 await select('Recipe',{label:'Funding QA'});
 assert.equal(await button('Positions').count(),0);
 assert.deepEqual(await vials.locator('option').evaluateAll(os=>os.map(o=>o.value).sort()),['sats_paid','script']);
 await select('Collection','sats_paid');
 assert.match(await vials.locator('option:checked').innerText(),/Sats paid/);
 await select('Collection','script');
 await fill('Through','1');await fill('Exact value','draft');
 await switchTo('bitcoin');await switchTo('collections');
 await vials.waitFor();
 assert.equal(await vials.inputValue(),'script');
 assert.equal(await box.getByLabel('Through',{exact:true}).inputValue(),'1');
 assert.equal(await box.getByLabel('Exact value',{exact:true}).inputValue(),'draft');
 await fill('Exact value','');
 assert.equal(await box.locator('tbody tr').count(),0);
 if(!savedOnly&&!incomplete){
   await select('Recipe',{label:'Block totals QA'});
   await select('Collection','block_total');
   await expectKind('aggregates');
   await fill('Through','1');await button('Show').click();
   await box.locator('tbody tr').nth(1).waitFor();
   assert.equal(await box.locator('tbody tr').count(),2);
   assert.match(await box.locator('tbody').innerText(),/5000000000/);
   await select('Recipe',{label:'Funding QA'});
   await expectKind('records');
   assert.equal(await box.locator('tbody tr').count(),0);
 }
 const rejected=async(detail,reason)=>{
   await f.locator('body').evaluate((_,arg)=>window.GatewayCollectionBrowser.open(arg),detail);
   await box.getByText(reason).waitFor();await switchTo('bitcoin');
 };
 await rejected({id:'qa-collection-pass',revision:'replaced',bottle:'ids'},/recipe has changed/);
 await rejected({id:'qa-collection-pass',bottle:'removed'},/collection is unavailable/);
 await f.locator('body').evaluate(()=>window.GatewayCollectionBrowser.open());
 await select('Recipe',{label:'Collections QA'});
 await select('Collection','amounts');await select('Field','memory_after');
 if(incomplete){
   const writes=[];
   p.on('request',r=>{if(r.url().includes('/browser/repair'))writes.push(r.url())});
   const check=async target=>{
     const guide=target.getByText('How to recover saved fields',{exact:true});
     await guide.click();
     await target.getByText(/Check the index drive and recipe-workbench\/block-dex-v1 for block 0/).waitFor();
     assert.doesNotMatch(await target.innerText(),/[a-z]:[\\/]|\/Users\/|\/home\//i);
   };
   await fill('Through','1');await fill('Exact value','5000000000');
   const pending=p.waitForResponse(r=>r.url().includes('/api/v1/index/lookup?'));
   await button('Show').click();
   const response=await pending;
   assert.equal(response.status(),409);
   const data=await response.json();
   assert.equal(data.dex_page?.status,'missing',JSON.stringify(data).slice(0,400));
   assert.equal(data.dex_page.pool,'block');
   assert.equal(data.dex_page.height,0);
   await check(box);
   assert.equal(await box.locator('tbody tr').count(),0);
   await switchTo('bitcoin');
   await f.locator('body').evaluate(()=>document.dispatchEvent(new CustomEvent('gateway:inspect-recipe-output',{detail:{id:'qa-collection-pass',height:0}})));
   const table=f.locator('#saved-results');
   await check(table);
   await table.getByText('Availability not checked').waitFor();
   assert.deepEqual(writes,[]);assert.deepEqual(errors,[]);
   console.log('PASS',width,'missing shared fields, no private paths or automatic repairs');
   continue;
 }
 await fill('Through','2');await fill('Exact value','5000000000');
 await box.getByLabel('Searchable',{exact:true}).check();
 await button('Show').click();await box.locator('tbody tr').nth(1).waitFor();
 assert.match(await note.innerText(),/first gap at 2/);
 await button('Balances').click();await fill('As of block','1');await button('Show').click();
 await box.locator('.collection-balances tbody tr').nth(1).waitFor();
 await select('Collection','owners');await expectKind('state');await button('Show').click();
 await box.getByText(/Address UTXOs · satoshis/).waitFor();
 let release;
 const gate=new Promise(resolve=>{release=resolve});
 const slow='**/api/v1/index/holdings?*';
 await p.route(slow,async route=>{await gate;await route.abort()},{times:1});
 const started=p.waitForRequest(r=>r.url().includes('/api/v1/index/holdings?'));
 await box.getByLabel('Unspent holdings only').check();await started;
 await button('Cancel check').click();release();
 await box.getByText(/Check cancelled/).waitFor();
 assert.equal(await box.locator('.collection-balances tbody tr').count(),0);
 assert(await box.getByLabel('Unspent holdings only').isChecked());
 await button('Apply filter').click();
 await box.getByText(/Checkpoint holdings for recognised addresses/).waitFor();
 await box.getByLabel('Unspent holdings only').uncheck();
 await box.getByText(/Address UTXOs · satoshis/).waitFor();
 await button('Positions').click();await fill('Sat or position','9999999999');await button('Show').click();
 await box.getByText('Sat 9,999,999,999',{exact:true}).waitFor();
 const position=await box.locator('.cb-results p').first().innerText();assert.match(position,/^[0-9a-f]{64}:0:4999999999$/);
 await fill('Sat or position',position);await button('Show').click();
 await box.getByText('Sat 9,999,999,999',{exact:true}).waitFor();
 await button('Spend links').click();await fill('Through','1');await fill('Position',tx+':0');
 await button('Show').click();await box.getByText('unspendable',{exact:true}).waitFor();
 assert.match(await box.locator('.cb-results').innerText(),/5000000000/);
 await select('Recipe',{label:'Input references QA'});
 await fill('From','1');
 await select('Funding recipe','qa-funding');
 await button('Show').click();
 await box.getByText('Funding output · Funding QA',{exact:true}).waitFor();
 assert.match(await note.innerText(),/Blocks 1–1/);
 assert.match(await box.locator('.cb-results small').last().innerText(),/Blocks 0–1/);
 assert.match(await box.locator('.cb-results strong').innerText(),/Unknown/);
 assert.match(await box.locator('.cb-results table').last().innerText(),/5000000000/);
 assert.match(await box.locator('.cb-results table').last().innerText(),/4104678afd/);
 await p.route('**/api/v1/index/txio?*',async route=>{
   const response=await route.fetch(),data=await response.json();
   data.funding.revision='wrong';
   await route.fulfill({response,json:data});
 },{times:1});
 await button('Show').click();await box.getByText(/selected recipe changed/).waitFor();
 assert.equal(await box.locator('.cb-results table').count(),0);
 await select('Funding recipe','');assert.equal(await box.locator('.cb-results table').count(),0);
 await switchTo('bitcoin');await command('find 5000000000');await box.locator('tbody tr').nth(1).waitFor();
 const txRequests=[];
 const recordLookup=req=>{
   const q=new URL(req.url()).searchParams;
   if(q.get('distinct')==='transaction')txRequests.push([q.get('index'),q.getAll('bottle')]);
 };
 p.on('request',recordLookup);
 await switchTo('bitcoin');await command('find '+tx);await box.locator('tbody tr').first().waitFor();
 p.off('request',recordLookup);
 for(const id of ['qa-collection-pass','qa-funding']){
   const requests=txRequests.filter(([index])=>index===id);
   assert.equal(requests.length,1,JSON.stringify(txRequests));
   assert(requests[0][1].length>1,JSON.stringify(txRequests));
 }
 assert.equal(await box.locator('tbody tr').count(),1);
 for(const title of ['Collections QA','Funding QA','Input references QA'])assert((await box.locator('tbody').innerText()).includes(title));
 assert.match(await note.innerText(),/1 saved transaction position\./);
 assert(await box.evaluate(n=>n.scrollWidth<=n.clientWidth+1));
 const detail=f.getByRole('dialog',{name:'Saved transaction',exact:true});
 const detailRows=detail.locator('tbody tr');
 const readFunding=async()=>{
   await detailRows.first().waitFor();
   const selector=detail.getByRole('combobox',{name:'Saved collection'});
   const choice=await selector.locator('option').filter({hasText:/Funding QA · Sats paid/}).first().getAttribute('value');
   await selector.selectOption(choice);
   await detail.getByText('5000000000',{exact:true}).waitFor();
   assert.match(await detail.locator('tbody').innerText(),/Output 0/);
   assert(await detail.evaluate(n=>n.scrollWidth<=n.clientWidth+1));
   await detail.getByRole('button',{name:'Back to results'}).click();
   await detail.waitFor({state:'hidden'});
 };
 const native=[];
 p.on('request',req=>{if(/\/api\/v1\/(navigate|block|index\/block-map)(?:\?|$)/.test(req.url()))native.push(req.url())});
 const launch=button('Saved values');
 await launch.click();await readFunding();
 assert.equal(await box.getByLabel('Exact value').inputValue(),tx);
 assert(await launch.evaluate(n=>n===document.activeElement));
 assert.deepEqual(native,[]);
 await box.locator('tbody button').first().click();await verifySource('bitcoin');
 // Simulate an unavailable native locator. The saved index still knows the position.
 await p.route('**/api/v1/navigate',route=>route.fulfill({status:404,json:{error:'No native locator'}}));
 await command(tx);
 const saved=f.locator('.timeline-hash-requirements button').filter({hasText:'Block 0'});
 await saved.first().waitFor({state:'attached'});
 assert.match(await saved.first().textContent(),/Transaction 0/);
 assert.equal(await saved.count(),1);
 const panel=f.locator('.timeline-hash-requirements');
 assert.match(await panel.locator('details').textContent(),/Funding QA/);
 native.length=0;
 await panel.getByRole('button',{name:'Saved values',includeHidden:true}).evaluate(n=>n.click());
 await readFunding();assert.deepEqual(native,[]);
 await p.unroute('**/api/v1/navigate');
 // Simulate a second canonical occurrence, then a reorg between sources.
 let conflict=false;
 await p.route('**/api/v1/index/lookup?*',async route=>{
   const params=new URL(route.request().url()).searchParams;
   if(params.get('distinct')!=='transaction')return route.continue();
   const height=params.get('index')==='qa-funding'?1:0;
   const block_hash=(height?'a':conflict&&params.get('index')==='qa-inputs-only'?'b':'c').repeat(64);
   const bottles=params.getAll('bottle');
   const result={distinct:'transaction',from:0,to:1,covered:2,missing:0,total:1,field_present:true,snapshot:'2'.repeat(64),
     matches:[{height,block_hash,tx_index:0,txid:tx,unit:'1'.repeat(64)}]};
   await route.fulfill({json:bottles.length===1?result:{index:params.get('index'),revision:params.get('revision'),
     results:bottles.map(bottle=>({bottle,result}))}});
 });
 await f.locator('body').evaluate((_,query)=>window.GatewayCollectionBrowser.open({query,txid:true}),tx);
 await box.locator('tbody tr').nth(1).waitFor();
 assert.equal(await box.locator('tbody tr').count(),2);
 assert.match(await note.innerText(),/2 saved transaction positions/);
 conflict=true;await box.locator('.cb-go').click();
 await box.getByText(/disagree about the block hash/).waitFor();
 assert.equal(await box.locator('tbody button').count(),0);
 await switchTo('bitcoin');
 assert.deepEqual(errors,[]);
 console.log('PASS',width,savedOnly?'saved-only':'two-block','collection lookup, gaps, balances, sat positions, spend links, top-bar search, saved values and position jump');
 }catch(e){console.error(width,errors,(await box.count())?(await box.innerText()).slice(0,550):await p.title());throw e}
 finally{await p.close()}
 }
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1});