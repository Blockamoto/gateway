'use strict';
// Local-source overlay. Only the shell comes from the preview. Tests use an
// isolated, automatically removed worker profile and never save a live recipe.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {execFileSync}=require('node:child_process');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const worker=[
 'import json, sys, tempfile',
 'from engine import Engine',
 'from recipe_api import page',
 'request=json.load(sys.stdin)',
 'with tempfile.TemporaryDirectory() as profile:',
 ' result=Engine(profile).run(request["recipe"],request["source"])',
 ' print(json.dumps(page(result,0)))'
].join('\n');
async function main(){
 const url=new URL(process.argv[2]);assert.equal(url.hostname,'127.0.0.1');
 const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
 const p=await browser.newPage({viewport:{width:1240,height:920}});
 const errors=[];p.on('pageerror',e=>{errors.push(e.message);console.error(e.message)});
 const ws=p.frameLocator('#indexes-module'),a=ws.locator('#workspace-alchemy-panel');
 const act=name=>a.locator('[data-al-action="'+name+'"]');
 const click=async(...names)=>{for(const n of names)await act(n).click()};
 const later=p.locator('#gateway-setup[open] #setup-close');await p.addLocatorHandler(later,()=>later.click());
 const root=path.resolve(__dirname,'..');
 const runs=[];
 await p.route(/\/shell\/alchemy(?:-fields|-bridge)?\.(?:js|css)(?:\?.*)?$/,r=>r.fulfill({path:path.join(root,'ui',new URL(r.request().url()).pathname)}));
 await p.route('**/api/run',async route=>{
   const request=route.request().postDataJSON();
   try{
     const body=JSON.parse(execFileSync(process.env.PYTHON||'python',['-B','-c',worker],{cwd:path.join(root,'experiment-b'),input:JSON.stringify(request),encoding:'utf8'}));
     runs.push({request,body});await route.fulfill({json:body});
   }catch(e){errors.push(e.message);await route.fulfill({status:500,json:{error:e.message}})}
 });
 p.setDefaultTimeout(18000);
 try{
   await p.goto(url.href+'?resolve=alchemy.gateway',{waitUntil:'domcontentloaded'});
   await a.locator('#al-title').waitFor();
   await a.locator('#al-from').fill('0');await a.locator('#al-to').fill('0');
   const run=async()=>{
     await click('test');await a.locator('.al-values td').first().waitFor();
     return runs.at(-1)
   };
   const level=g=>a.locator('.al-level[data-al-action="level:'+g+'"]');
   const reset=async()=>{
     p.once('dialog',d=>d.accept());await click('new');
     await a.locator('#al-from').fill('0');await a.locator('#al-to').fill('0');
   };
   const keep=group=>click('bottle','block-input:'+group,'collect');
   assert.equal(await a.locator('.al-fields button').count(),0);
   assert.equal(await level('Chain').count(),0);
   await keep('Raw');
   await level('Block').click();await keep('Decoded');
   await level('Block').click();await keep('Derived');
   for(const group of ['Raw','Decoded','Derived'])assert.equal(await level(group).count(),1);
   await level('Raw').click();await click('extract');
   assert(await act('field:count_offset').isVisible());
   assert.equal(await act('field:transaction_count').count(),0);
   await click('field:count_offset');
   await a.locator('#al-retain').check();
   await click('add-picks','code');
   const mixed=await a.locator('.al-result pre').innerText();
   for(const field of ['raw_block','stored_block','derived_block','count_offset'])assert(mixed.includes('ingredient '+field+'\n'),field);
   await click('collapse');
   const kept=await run();
   assert.equal(kept.request.recipe,mixed);
   assert.equal(kept.body.rows.length,4);
   assert(kept.body.rows.some(r=>r.value===80),'Genesis count offset');
   assert(kept.body.rows.some(r=>typeof r.value==='string'&&r.value.length===570),'285 bytes in Genesis');
   await click('collapse');
   await reset();
   await click('extract','slice');await a.locator('#al-offset').fill('80');await a.locator('#al-length').fill('1');
   assert.equal(await a.locator('#al-slice-retain').count(),0,'A range alone should not also collect the full block');
   await click('connect','bottle','collect');
   const sliced=await run();assert.deepEqual(sliced.body.rows.map(row=>row.value),['01']);await click('collapse');
   await reset();
   await click('extract','field:transaction_count','add-picks','extract');
   await click('field:source_bytes_transaction_count','field:source_offset_transaction_count','add-picks');
   const source=await run();
   assert.equal(source.body.rows.find(r=>r.bottle==='source_offset_transaction_count')?.value,80);
   assert.equal(source.body.rows.find(r=>r.bottle==='source_bytes_transaction_count')?.value,'01');
   await click('collapse');
   await reset();
   await click('calculate');
   for(const key of ['height','halving_era','difficulty_period','subsidy_sats'])assert(await act('field:'+key).isVisible());
   await click('field:height','add-picks');
   let result=await run();
   assert.deepEqual(result.request.source,{mode:'single',height:0});assert.deepEqual(result.body.rows.map(r=>r.value),[0]);await click('collapse');
   await reset();await keep('Decoded');result=await run();
   const decoded=JSON.parse(result.body.rows[0].value);assert(!Object.hasOwn(decoded,'height'));assert.equal(decoded.transaction_count,1);
   assert.deepEqual(Object.keys(decoded).sort(),['header','transaction_count','transactions']);
   assert.equal(decoded.transactions[0].outputs[0].value_sats,5000000000);
   const legacy='blocks\ningredient decoded_block\ncollect original';
   assert.equal(await a.evaluate((el,text)=>{const api=el.ownerDocument.defaultView.GatewayAlchemy;return api.compile(api.parse(text).bottles,0)},legacy),legacy);
   const decodedView=a.locator('.al-values .bt-record');
   assert.equal(await decodedView.count(),1);
   assert.doesNotMatch(await decodedView.innerText(),/[{}]/);
   await decodedView.getByRole('button',{name:'Header',exact:true}).click();
   assert.match(await decodedView.innerText(),/Nonce/);
   await decodedView.getByRole('button',{name:/^Transactions/}).click();
   await decodedView.getByRole('button',{name:/^Outputs/}).click();
   assert.match(await decodedView.innerText(),/5,000,000,000/);
   await click('collapse');
   await level('Decoded').click();await click('extract');
   assert.equal(await a.locator('#al-retain').count(),0);
   assert.equal(await act('field:count_offset').count(),0);
   await click('field:transaction_count','add-picks');
   await a.locator('.al-ingredient [data-field="transaction_count"]').click();await click('unkeep');
   await a.locator('#al-to').fill('1');
   await a.locator('#al-from').fill('1');
   for(const [level,name,syntax] of [['difficulty','period','every 2016'],['halving','era','every 210000'],['every','custom','every 1'],['running','total','running']]){
     await click('calculate','op:sum');await a.locator('#al-level').selectOption(level);
     if(level==='every'){await a.locator('#al-n').fill('0');await click('connect');assert.match(await a.locator('#al-alert').innerText(),/positive/);await a.locator('#al-n').fill('1')}
     await click('connect','bottle');
     assert.equal(await a.locator('#al-origin').inputValue(),'0');
     assert.equal(await a.locator('#al-mode').count(),0);
     await a.locator('#al-name').fill(name);await click('collect','code');
     assert((await a.locator('.al-result pre').innerText()).includes('collect '+name+' '+syntax));
     await click('collapse','undo');
   }
   await click('test','align');
   assert.equal(await a.locator('#al-from').inputValue(),'0');
   result=await run();assert.deepEqual(result.request.source,{mode:'range',start:0,end:1});
   assert.deepEqual(result.body.rows.map(r=>r.value),[1,1,1,1,2,2,1,2]);
   const recipe=result.request.recipe;
   assert.equal(await a.evaluate((el,recipe)=>{const api=el.ownerDocument.defaultView.GatewayAlchemy;const parsed=api.parse(recipe);return api.compile(parsed.bottles,parsed.origin)},recipe),recipe);
   await click('collapse');await p.setViewportSize({width:390,height:900});
   await level('Block').click();await click('extract');assert(await act('slice').isVisible());assert(await act('group:Header').isVisible());
   assert(await a.evaluate(el=>el.scrollWidth<=el.clientWidth+2));
   const entry={title:'Start at one',id:'sample',recipe:'blocks\nstate from 1\ningredient transaction_count\ncollect total running'};
   await p.route('**/index/recipe-tracks*',route=>{
     assert.equal(route.request().method(),'GET');
     return route.fulfill({json:route.request().url().includes('?')?{entry}:{recipes:[entry]}});
   });
   p.once('dialog',d=>d.accept());
   await click('library','load:0');
   await a.locator('#al-origin').waitFor();
   for(const selector of ['#al-from','#al-to','#al-origin'])assert.equal(await a.locator(selector).inputValue(),'1');
   await a.locator('#al-from').fill('0');
   await click('test','origin-zero');
   result=await run();
   assert.equal(result.request.recipe,entry.recipe.replace('state from 1','state from 0'));
   assert.deepEqual(result.body.rows.map(r=>r.value),[1,2]);
   assert.deepEqual(errors,[]);
   console.log('Block zero, decoded fields, grouped fields, four ranges, round trip, narrow layout and saved start adjustment passed.');
 }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});

