'use strict';
// Only run with a throwaway preview profile. Exercises both the worker and the track registry.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const url=new URL(process.argv[2]);assert.equal(url.hostname,'127.0.0.1');
 const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
 const p=await browser.newPage({viewport:{width:1330,height:950}});
 const errors=[];p.on('pageerror',e=>{console.error(e.message);errors.push(e.message)});
 if(process.env.GATEWAY_ALCHEMY_OVERLAY){
   await p.route(/\/shell\/alchemy(?:-fields|-bridge)?\.(?:js|css)(?:\?.*)?$/,r=>r.fulfill({path:path.join(__dirname,'..','ui',new URL(r.request().url()).pathname)}));
 }
 const ws=p.frameLocator('#indexes-module'),a=ws.locator('#workspace-alchemy-panel');
 const act=name=>a.locator('[data-al-action="'+name+'"]');
 const click=async(...names)=>{for(const n of names)await act(n).click()};
 const later=p.locator('#gateway-setup[open] #setup-close');await p.addLocatorHandler(later,()=>later.click());
 p.setDefaultTimeout(15000);
 try{
 await p.goto(url.href+'?resolve=alchemy.gateway',{waitUntil:'domcontentloaded'});
 await a.locator('#al-title').waitFor();console.log('Alchemy mounted');
 await a.locator('#al-from').fill('0');await a.locator('#al-to').fill('1');
 const bottle=async(name,mode='each')=>{
 if(mode!=='each'){
   await click('calculate','op:sum');await a.locator('#al-level').selectOption(mode);await click('connect');
 }
 await click('bottle');await a.locator('.al-tree .al-dock #al-name').fill(name);
 assert.equal(await a.locator('#al-mode').count(),0);await click('collect');
 if(mode!=='each')await click('undo')
 };
 const level=g=>a.locator('.al-level[data-al-action="level:'+g+'"]');
 const leaf=f=>a.locator('.al-ingredient [data-field="'+f+'"]');
 const descend=async(...groups)=>{
   for(const group of groups){
     await click('group:'+group,'add-picks');
     if(group==='Witness script candidate')assert(await act('read').isVisible(),'Read structure available on a candidate script');
     await click('extract');
   }
 };
 const output=async()=>{await descend('Transaction','Output')};
 const reset=async()=>{p.once('dialog',dialog=>dialog.accept());await click('new','extract')};
 const remove=async(target,decision)=>{
   const wrapper=target.locator('..'),cross=wrapper.locator('.al-cross');
   await target.hover();
   assert.equal(await cross.evaluate(e=>getComputedStyle(e.parentElement).pointerEvents),'auto');
   let prompt='';
   if(decision!==undefined)p.once('dialog',d=>{prompt=d.message();return decision?d.accept():d.dismiss()});
   await cross.click();
   if(decision!==undefined)assert(prompt,'Dependent collections must be confirmed');
   return prompt;
 };
 assert.equal(await act('discard-group:Block').count(),0);
 assert.equal(await act('field:value_sats').count(),0);
 assert.equal(await level('Chain').count(),0);
 await click('extract','group:Header');
 const selectedCount=a.locator('.al-add-row span');
 assert.equal(await selectedCount.innerText(),'1 selected');
 assert.equal(await act('group:Header').evaluate(el=>getComputedStyle(el,'::after').content),'none');
 await click('group:Transaction');assert.equal(await selectedCount.innerText(),'2 selected');
 await click('group:Transaction');assert.equal(await selectedCount.innerText(),'1 selected');
 assert.equal(await level('Header').count(),0,'Picking a bottle must not add or open it yet');
 await click('add-and-collect');
 assert.equal(await act('field:transaction_count').count(),0,'Adding a flask should offer actions before showing its contents');
 assert(await act('extract').isVisible());
 assert.equal(await act('unkeep').innerText(),'Stop collecting');
 assert.match(await act('unkeep').getAttribute('title'),/only decoded_header/);
 assert(await act('hash').isVisible());
 const outside=async()=>{
   await a.locator('.al-scroll').click({position:{x:3,y:3}});
   assert.equal(await a.locator('.al-dock:visible,.al-outlet:visible').count(),0,'Clicking blank canvas dismisses the open bubble');
 };
 const text=async()=>{
   await click('code');const recipe=await a.locator('.al-result pre').innerText();await click('collapse');return recipe;
 };
 await outside();
 const before=await text();assert.match(before,/ingredient decoded_header/);
 await level('Header').click();
 assert(await act('filter').isVisible());
 await click('hash');
 assert.equal(await act('op:filter').count(),0);
 assert.equal(await act('filter').count(),0);
 await outside();
 await level('Header').click();await click('extract','field:nonce');
 assert.equal(await selectedCount.innerText(),'1 selected','A click inside keeps the picker open');
 assert.equal(await a.locator('.al-controls [data-al-action="work"],.al-controls [data-al-action="whole"]').count(),0);
 await outside();
 assert.equal(await text(),before,'Dismissal cannot commit pending selections or alter the recipe');
 await level('Block').click();await click('extract');
 await click('group:Transaction','field:transaction_count','add-and-collect');
 assert.equal(await level('Decoded').count(),0,'Selecting named fields should not insert a Fields wrapper');
 assert.equal(await level('Header').count(),1);
 assert.equal(await level('Transaction').count(),1);
 assert.equal(await leaf('transaction_count').count(),1);
 assert.equal(await act('field:nonce').count(),0);
 await level('Header').click();await click('extract');
 assert.equal(await act('field:header_offset').count(),0);
 await click('field:nonce','add-and-collect');
 await level('Transaction').click();await click('extract');await descend('Output');await click('field:value_sats','add-and-collect');
 assert.equal(await level('Block').count(),1);
 await click('code');
 const picked=await a.locator('.al-result pre').innerText();
 for(const field of ['nonce','transaction_count','value_sats'])assert(picked.includes('ingredient '+field+'\n'));
 assert.match(picked,/ingredient decoded_header\n/);assert.match(picked,/ingredient decoded_tx\n/);
 assert.doesNotMatch(picked,/ingredient (stored_block|decoded_output)\n/);
 await click('collapse');
 await level('Transaction').click();await click('extract');
 await descend('Input','Witness','Witness script candidate');
 await click('field:witness_opcode','add-and-collect');
 assert.match(await a.locator('.al-route').innerText(),/Candidate script/);
 const both=await text();
 const warning=await remove(level('Transaction'),false);
 assert.match(warning,/witness_opcode/);assert.match(warning,/value_sats/);
 assert.doesNotMatch(warning,/transaction_count|nonce/);
 assert.equal(await text(),both);
 await remove(level('Transaction'),true);
 assert.equal(await level('Transaction').count(),0);assert.equal(await level('Block').count(),1);
 assert.equal(await leaf('nonce').count(),1);assert.equal(await leaf('transaction_count').count(),1);
 assert.doesNotMatch(await text(),/witness_opcode|value_sats/);
 await reset();
 await output();await click('field:script_pubkey','add-and-collect');
 const ingredient=a.locator('.al-ingredient:has([data-field="script_pubkey"])');
 await ingredient.hover();await ingredient.locator('[data-al-action^="replace:"]').click();await click('field:value_sats');
 const amount=a.locator('.al-ingredient:has([data-field="value_sats"])');
 await amount.hover();p.once('dialog',dialog=>dialog.accept());await amount.locator('[data-al-action^="discard:"]').click();
 assert.equal(await leaf('value_sats').count(),0);
 await reset();
 await a.locator('#al-title').fill('Test branches '+Date.now());
 await a.locator('#al-from').fill('0');await a.locator('#al-to').fill('1');
 await output();await click('field:value_sats','add-picks');await leaf('value_sats').click();assert.equal(await act('unkeep').count(),0);
 assert(await a.locator('.al-tree .al-outlet [data-al-action="calculate"]').isVisible());
 assert(await a.locator('.al-tree .al-outlet [data-al-action="bottle"]').isVisible());
 assert.equal(await a.locator('.al-controls [data-al-action="calculate"],.al-controls [data-al-action="bottle"]').count(),0);
 await click('calculate');
 await a.locator('.al-tree .al-dock [data-al-action="op:sum"]').click();
 await a.locator('.al-tree .al-dock [data-al-action="connect"]').click();
 await bottle('tx_total');await click('calculate','op:sum','connect');await bottle('block_total');await bottle('period','difficulty');await bottle('running','running');
 await a.locator('.al-vessel[data-al-action^="node:"]').filter({hasText:/Per transaction/i}).click();
 await click('calculate','op:btc');await bottle('tx_btc');await click('code');
 const recipe=await a.locator('pre').innerText();
 assert.match(recipe,/branch tx_total\nbtc/);assert.match(recipe,/state from 0/);
 console.log(recipe);
 await click('collapse');
 assert(await a.locator('.al-drawer').isHidden());
 const reply=p.waitForResponse(r=>r.url().endsWith('/api/run')&&r.request().method()==='POST',{timeout:60000});await click('test');
 const response=await reply;
 assert(response.ok(),response.statusText());
 // Chromium may discard a consumed streaming body. Check the rows the user sees.
 const rows=a.locator('.al-values tbody tr');
 await rows.first().waitFor({timeout:60000});
 assert.equal(await rows.count(),10);
 const running=await rows.evaluateAll(lines=>lines.map(line=>{
   const names=Array.from(line.closest('table').tHead.rows[0].cells,c=>c.textContent);
   return Object.fromEntries(Array.from(line.cells,(c,i)=>[names[i],c.textContent]));
 }).find(r=>r.Bottle==='Running'&&r.Height==='1'));
 assert.equal(running?.Value,'10,000,000,000');
 console.log('Multi-collection preview passed');
 const bench=await a.locator('.al-scene').boundingBox(),drawer=await a.locator('.al-drawer').boundingBox();
 assert(Math.abs(bench.height-drawer.height)<2);
 assert.equal(await a.locator('.al-drawer').evaluate(d=>getComputedStyle(d).clipPath),'none','Results must slide into view without a wipe');
 await click('collapse');assert(await a.locator('.al-drawer').isHidden());
 await click('preview');assert.equal(await rows.count(),10);
 const saved=p.waitForResponse(r=>r.url().endsWith('/index/recipe-tracks')&&r.request().method()==='POST');await click('add');
 const {entry,error}=await (await saved).json();assert(entry,error);assert.equal(entry.recipe,recipe);
 console.log(entry.id);await a.locator('#al-alert').filter({hasText:/on the timeline|Added to the timeline/i}).waitFor();
 await click('add');await a.locator('#al-alert').filter({hasText:/Already on/i}).waitFor();
 await click('new','library','shelf:Saved');await a.locator('[data-al-action^="load:"]').getByText(entry.title,{exact:true}).click();await click('code');
 assert.equal(await a.locator('pre').innerText(),recipe);console.log('Save, add, duplicate and round trip passed');
 await click('collapse');
 const processNode=name=>a.locator('.al-vessel[data-al-action^="node:"]').filter({hasText:name});
 const outputNode=name=>a.locator('.al-vessel[data-al-action^="bottle:"]').filter({hasText:name});
 await outputNode('period').click();
 assert.match(await a.locator('.al-table-link').getAttribute('title'),/saved results for period/);
 await remove(outputNode('period'));
 const noPeriod=await text();assert.doesNotMatch(noPeriod,/collect period/);assert.match(noPeriod,/collect running/);
 assert.equal(await processNode(/Difficulty period/i).count(),1,'The uncollected upstream process remains editable');
 await remove(processNode(/Difficulty period/i));
 assert.equal(await processNode(/Difficulty period/i).count(),0);
 const branches=await remove(processNode(/Per block/i),true);
 assert.match(branches,/block_total/);assert.match(branches,/running/);assert.doesNotMatch(branches,/tx_btc|tx_total/);
 const kept=await text();assert.match(kept,/collect tx_total/);assert.match(kept,/collect tx_btc/);
 assert.doesNotMatch(kept,/block_total|running|state from/);
 assert.equal(await processNode(/Per transaction/i).count(),1);
 assert.equal(await level('Output').count(),1);
 console.log('Dismissal, group removal, detached collection and branch-specific cross checks passed');
 if(process.env.GATEWAY_ALCHEMY_SNAP)await p.screenshot({path:process.env.GATEWAY_ALCHEMY_SNAP});
 await p.setViewportSize({width:390,height:900});await p.waitForTimeout(150);
 assert(await a.evaluate(el=>el.scrollWidth<=el.clientWidth+2),'Panel overflow');
 assert.deepEqual(errors,[]);
 }catch(e){console.error(await a.locator('#al-alert').textContent({timeout:1000}).catch(()=>''));throw e}
 finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});

