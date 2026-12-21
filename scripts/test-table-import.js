'use strict';
// Run against disposable old-version fixtures created by the public writer test.
// Never select an existing profile as the output.
const fs=require('node:fs'),os=require('node:os'),path=require('node:path');
const cp=require('node:child_process'),assert=require('node:assert/strict'),{chromium}=require('playwright');
const [exe,fixtures,capture,only]=process.argv.slice(2);
const temp=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-import-review-'));
const wait=ms=>new Promise(r=>setTimeout(r,ms));
const run=(args)=>JSON.parse(cp.execFileSync(exe,['table-import',...args],{encoding:'utf8',windowsHide:true,timeout:240000,maxBuffer:16<<20}));
async function check(browser,profile,sample,cold=false){
 const app=cp.spawn(exe,['-data',profile,'-no-open','-no-tray','-gateway-listen','127.0.0.1:0'],{windowsHide:true});
 let base,pid;const page=await browser.newPage({viewport:{width:1390,height:880}});
 const errors=[];page.on('pageerror',e=>errors.push(e.message));
 app.stderr.on('data',d=>process.stderr.write(d));
 const api=async(route,q)=>{
   const res=await fetch(base+'/api/v1/'+route,q?{method:'POST',body:JSON.stringify(q),headers:{'content-type':'application/json'}}:{});
   const data=await res.json();assert(res.ok,route+' '+JSON.stringify(data).slice(0,260));return data;
 };
 try{
   for(let i=0;i<200&&pid!==app.pid;i++){
     await wait(100);
     try{const url=new URL(JSON.parse(fs.readFileSync(path.join(profile,'runtime.json'))).url);
       assert.equal(url.hostname,'127.0.0.1');base=url.origin;pid=(await api('runtime/ping')).pid;}catch{}
   }
   assert.equal(pid,app.pid);assert.equal((await api('network')).enabled,false);
   const list=await api('table/imports',{action:'list'});assert.equal(list.present,true);
   const table=layer=>list.tables.find(t=>t.layer===layer);
   const read=async(t,options={})=>(await api('table/imports',{action:'page',id:t.id,revision:t.revision,start:0,limit:30,...options}));
   const search=async(t,key,kind,value)=>{
     const result=await read(t,{key,match:{kind,value}});
     assert.equal(result.mode,'index');return result;
   };
   if(sample==='sparse'){
     assert.equal(list.height,170);assert.equal(list.raw,6);assert.deepEqual(list.tables,[]);
     await page.goto(base+'/?resolve=table.gateway');
     const ws=page.frameLocator('#indexes-module');
     await ws.locator('#tf-tables').click();await ws.locator('#tf-imported-open').click();
     const dialog=ws.locator('#tf-imported');
     await dialog.getByText('Open the Bitcoin sheet to view the verified data.').waitFor();
     assert(!(await dialog.getByRole('button',{name:'Check native fields'}).isVisible()));
     assert.deepEqual(errors,[]);
     console.log('PASS sparse retained data opens with no invented field ranges or observations');
     return;
   }
   if(sample==='parcel'){
     assert.equal(list.height,843701);assert.equal(list.raw,1);
     const t=table('parcel_proofs');assert.equal(t.rows,1);
     const proof=await read(t),get=k=>proof.rows[0][t.columns.indexOf(k)];
     assert.equal(get('evidence'),'checked');assert.equal(get('source_relation'),'verified');
     assert.equal(get('child_position'),'1362i0.843701');assert.equal(get('parent_position'),'953i0.792435');
     assert.equal(get('block_count'),'10');assert.equal(table('parcels'),undefined);
     for(const k of ['parent_id','child_id','proof_hash'])assert.equal((await search(t,k,'text',get(k))).total,1);
     console.log('PASS detached parent and child, ten checked blocks, one retained block, no fabricated selection');
     return;
   }
   const reveal=sample==='reveals';
   if(reveal){
     assert.equal(list.height,792435);assert.equal(table('reveal_records').rows,877);
     const r=await search(table('districts'),'district','integer','0');assert.equal(r.total,1);assert.equal(r.rows[0][3],'953i0.792435');
     assert.equal((await search(table('reveal_records'),'inscription_id','text',r.rows[0][2])).total,1);
     assert.equal(table('bitmap_coverage').rows,2);
   }else{
     assert.equal(list.raw,171);assert.equal(list.height,170);
     const tx=await search(table('spending_links'),'previous_output','text','0.0.9');
     assert.equal(tx.total,1);assert.equal(tx.rows[0][0],'170');
     assert.equal((await search(table('unspent_outputs'),'coordinate','text','0.0.9')).total,0);
     assert.equal((await search(table('address_history'),'coordinate','text','0.0.9')).total,1);
     assert.equal((await search(table('sat_ranges'),'coordinate','text','0.0.9')).total,1);
     const balances=table('address_balances');let sum=0n;
     for(let i=0;i<balances.rows;){
       const rows=(await read(balances,{start:i})).rows;assert(rows.length);
       for(const row of rows)sum+=BigInt(row[1]);i+=rows.length;
     }
     assert.equal(sum,850000000000n);
   }
   const sources=(await api('table/secondary',{action:'sources'})).sources;
   assert(sources.some(s=>s.kind==='table-import'&&s.state==='partial'));
   console.log(sample,'authenticated pages, exact reverse matches and source boundaries passed');
   await page.goto(base+'/?resolve=table.gateway');
   const ws=page.frameLocator('#indexes-module'),f=id=>ws.locator('#tf-'+id);
   const group='child:inscriptions',id=group+':inscription%20id',entry=k=>f('index-tab-'+k);
   const district='86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0';
   async function exact(){
     await ws.locator('[role=tab][data-index-id="'+id+'"]').click();
     await entry('grid').locator('.ti-key').first().waitFor();
     await entry('mode').selectOption('exact');await entry('type').selectOption('text');
     await entry('lower').fill(district);await entry('search').click();
     await entry('status').filter({hasText:/1 match\b/}).waitFor();
     await entry('grid').locator('tbody tr').filter({hasText:district}).waitFor();
     assert.equal(await entry('grid').getAttribute('data-mode'),'index');
   }
   if(cold){
     await exact();assert.equal((await api('table/calculations')).runs.length,1);
     assert.deepEqual(errors,[]);console.log('PASS cold restart reopened the exact ID via the native secondary index');
     return;
   }
   await f('tables').click({timeout:14000});
   await f('imported-open').click({timeout:12000});
   const dialog=f('imported'),selector=f('imported-select');
   assert(list.segments?.length);
   await dialog.getByRole('button',{name:'Check native fields'}).click();
   await dialog.locator('.ti-import-check span').filter({hasText:/ready in Table/}).waitFor({timeout:14000});
   for(const range of list.segments){
     const s=await api('table/segments?id='+range.id);
     assert.equal(s.revision,range.revision);assert.equal(s.state,'ready');assert.equal(s.verified_through,range.to);
     assert.deepEqual(s.fields,range.fields);
   }
   console.log(sample,'cold Table field ranges verified in the UI');
   const t=table(reveal?'reveal_records':'unspent_outputs');
   await selector.selectOption(t.id);
   await dialog.locator('tbody tr').nth(29).waitFor({timeout:11000});
   await dialog.getByRole('button',{name:'Next',exact:true}).click();
   await dialog.locator('tbody tr th').filter({hasText:/^31$/}).waitFor({timeout:6000});
   if(capture)await page.screenshot({path:path.join(capture,'imported-'+sample+'.png')});
   const first=(await read(t)).rows[0],searchKey=reveal?'inscription_id':'coordinate';
   const value=first[t.columns.indexOf(searchKey)];
   await dialog.getByLabel('Exact lookup field').selectOption(searchKey);
   await dialog.getByLabel('Find an exact value').fill(value);
   await dialog.getByRole('button',{name:'Find',exact:true}).click();
   await dialog.locator('[role="status"]').filter({hasText:/1 matching row.*Exact index/}).waitFor({timeout:5000});
   assert.equal(await dialog.locator('tbody tr').count(),1);
   await dialog.getByRole('button',{name:'Clear',exact:true}).click();
   await dialog.locator('tbody tr').nth(29).waitFor();
   await page.setViewportSize({width:390,height:790});await wait(450);
   assert(await dialog.evaluate(el=>el.scrollWidth<=el.clientWidth+2));
   if(capture)await page.screenshot({path:path.join(capture,'imported-mobile-'+sample+'.png')});
   if(reveal){
     await page.setViewportSize({width:1390,height:880});
     await dialog.getByRole('button',{name:'Review editable Inscriptions'}).click();
     assert.equal(await f('table-name').inputValue(),'Inscriptions');
     assert.equal(await f('table-parent').inputValue(),'witnesses');
     await f('table-save').click();await wait(650);
     assert(await ws.locator('#tf-table-list option').filter({hasText:'Inscriptions'}).count());
     await f('index-add-tab').click();
     await entry('level').selectOption(group);await entry('field').selectOption(id);
     await entry('name').fill('Inscription ID');await entry('save').click();
     await entry('empty').waitFor();await f('index-main').click();
     for(const name of ['blocks','transactions','inputs','witnesses',group]){
       const toggle=ws.locator('[data-track-group="'+name+'"] .tf-branch-toggle').first();
       await toggle.waitFor({state:'attached'});if(await toggle.getAttribute('aria-expanded')!=='true')await toggle.click();
     }
     for(const name of [id,group+':body%20bytes',group+':script%20offset']){
       const arm=ws.locator('[data-track-id="'+name+'"] .tf-arm');
       if(await arm.getAttribute('aria-pressed')!=='true')await arm.click();
     }
     await f('global-range').click();await f('track-from').fill('792435');await f('track-to').fill('792435');
     await ws.locator('.tf-range-apply').click();await ws.locator('.tf-track-start').click();
     const review=await ws.locator('.tf-track-confirm[open]').innerText();assert.match(review,/1 block\./);
     assert.match(review,/Secondary index/);await ws.locator('.tf-confirm-start').click();
     await ws.locator('[data-track-id="'+id+'"][data-job="ready"]').waitFor({state:'attached',timeout:90000});
     const runs=(await api('table/calculations')).runs;assert.equal(runs.length,1);
     const result=(await api('table/calculations?id='+runs[0].id+'&revision='+runs[0].revision)).values.tables.witnesses;
     assert.equal(result.layout,'columns');assert.equal(result.length,877);
     const facts=new Map();
     for(let i=0;i<t.rows;){
       const rows=(await read(t,{start:i,limit:100})).rows;assert(rows.length);
       for(const row of rows)facts.set(row[t.columns.indexOf('inscription_id')],row);i+=rows.length;
     }
     for(let i=0;i<result.length;i++){
       const key=result.fields['Inscription ID'][i],row=facts.get(key);assert(row,key);
       for(const [field,column] of [['Body bytes','body_bytes'],['Script offset','script_offset']]){
         const actual=result.fields[field][i],old=row[t.columns.indexOf(column)];
         if(old!=null)assert.equal(String(actual?.$integer??actual),old,key+' '+field);
       }
       facts.delete(key);
     }
     assert.equal(facts.size,0);await exact();
     console.log('PASS editable witness recipe, 877 legacy matches, current ID search, body sizes and offsets');
     if(capture)await page.screenshot({path:path.join(capture,'imported-child.png')});
   }
   assert.deepEqual(errors,[]);console.log(sample,'Table UI, next page, index, reset, narrow width and editing passed');
 }catch(e){
   if(capture)await page.screenshot({path:path.join(capture,'error-'+sample+'.png')}).catch(()=>{});
   console.error(errors);throw e;
 }finally{
   await page.close();
   if(app.exitCode===null){
     if(base&&pid===app.pid)await api('runtime/quit',{}).catch(()=>{});
     for(let i=0;i<100&&app.exitCode===null;i++)await wait(100);
     if(app.exitCode===null)app.kill();
   }
 }
}
(async()=>{
 const browser=await chromium.launch({headless:true,executablePath:process.env.GATEWAY_TEST_BROWSER});
 try{
   for(const sample of only?[only]:['mainnet','reveals','parcel','sparse']){
     const source=path.join(fixtures,sample),dest=path.join(temp,sample);
     const review=run(['inspect','-source',source]);
     const paths=['-source',source,'-destination',dest,'-expected',review.identity];
     const output=run(['stage',...paths]);assert.equal(output.status,'staged');
     assert.deepEqual(run(['verify',...paths]).saved,output.saved);
     const context=await browser.newContext({viewport:{width:1390,height:880}});
     try {
       await check(context,output.profile,sample);
       if(sample==='reveals')await check(context,output.profile,sample,true);
     } finally {await context.close();}
     assert.deepEqual(run(['verify',...paths]).saved,output.saved);
   }
 }finally{await browser.close();}
 console.log('PASS',temp);
})().catch(e=>{console.error(e);process.exitCode=1;});
