'use strict';
// Only synthetic review and receipt documents. No live profile or storage APIs.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
 try{
  const page=await browser.newPage({hasTouch:true,viewport:{width:390,height:780}});
  page.setDefaultTimeout(4500);
  const errors=[],requests=[];
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/*',route=>{
   requests.push(route.request().url());
   if(route.request().url()==='http://127.0.0.1/')return route.fulfill({contentType:'text/html',body:'<main id="timeline-inspector-panel" class="timeline-inspector-panel"></main>'});
   return route.abort();
  });
  await page.goto('http://127.0.0.1/');
  const dir=path.join(__dirname,'../ui/shell');
  await page.addScriptTag({path:path.join(dir,'workspace-resources.js')});
  for(const name of ['style.css','index-timeline.css','theme.css'])await page.addStyleTag({path:path.join(dir,name)});
  await page.evaluate(()=>{
   const item={name:'Raw Blocks',index:'blocks',exists:true,operation:'clear_data',range:{from:10,to:11},
    retained:['Shared segments remain until compaction.'],
    raw:{removable_files:0,removable_bytes:0,retained_files:0,retained_bytes:0,segment_bodies:2,
     segment_logical_bytes:1024,segment_physical_retained_bytes:123456789012,segment_physical_removed_bytes:0}};
   window.calls=[];
   window.fetch=async(url,opts)=>{
    calls.push([url,opts.method||'GET']);
    if(!url.startsWith('/api/v1/index/delete'))throw Error('Unexpected fixture route');
    if(opts.method!=='POST'&&window.reviewResponse)return Response.json(window.reviewResponse);
    if(opts.method==='POST'&&window.override)return Response.json(window.override);
    if(opts.method==='POST'&&window.lostReply)throw Error('Connection interrupted');
    if(opts.method==='POST')await new Promise(resolve=>{window.finishDelete=resolve});
    return Response.json(opts.method==='POST'?{deleted:true,cleanup_pending:true,range:item.range,items:[item]}:{ready:true,review_id:'fixture',range:item.range,items:[item]});
   };
   const run=document.createElement('section');run.id='timeline-run-panel';document.body.append(run);
   window.runOpens=0;
   const explorer={addPane(){},addToolPane(){},registerView(){},showResource(name){if(name==='run')window.runOpens++},state:()=>({active:'inspector'})};
   const timeline={getGlobalMarks:()=>window.marks||{in:{height:10},out:{height:11}}};
   window.openReview=()=>{
    window.resources?.teardown();
    window.resources=GatewayWorkspaceResources.mount({document,explorer,timeline,refresh:async()=>{window.refreshed=true;throw Error('Refresh offline')},status:()=>({definitions:[{id:'blocks'},{id:'block-height'}]}),inspect(){}});
    resources.showIndexDelete('blocks','Raw Blocks');
   };
   openReview();
  });
  const review=page.locator('.index-delete-review'),receipt=page.locator('.index-delete-receipt');
  async function verify(panel){
   const pairs=await panel.locator('dt').evaluateAll(nodes=>Object.fromEntries(nodes.map(n=>[n.textContent,n.nextElementSibling.textContent])));
   assert.equal(pairs['Segment-backed bodies'],'2');
   assert.equal(pairs['Logical bytes in selected bodies'],'1,024');
   assert.equal(pairs['Physical segment bytes kept'],'123,456,789,012');
   assert.equal(pairs['Physical segment bytes marked for removal'],'0');
   assert.match(await panel.innerText(),/Shared segments remain until compaction/);
   assert.doesNotMatch(await panel.innerText(),/freed/i);
   for(const width of [155,230,300,301,360]){
    await page.locator('#timeline-inspector-panel').evaluate((el,width)=>{
     el.style.boxSizing='content-box';el.style.width=width+'px';
    },width);
    const metrics=await panel.getByText('123,456,789,012',{exact:true}).evaluate(el=>{
     const range=document.createRange();range.selectNodeContents(el);
     const dl=el.closest('dl');
     return {lines:range.getClientRects().length,overflow:dl.scrollWidth-dl.clientWidth};
    });
    assert.deepEqual(metrics,{lines:1,overflow:0},width+'px '+JSON.stringify(metrics));
   }
  }
  await page.getByRole('button',{name:'Review deletion of Raw Blocks'}).tap();
  const confirm=review.getByRole('button',{name:'Delete selected scope'});
  await confirm.waitFor();await verify(review);
  await confirm.focus();await page.keyboard.press('Enter');
  await page.waitForFunction(()=>!!window.finishDelete);
  const keep=review.getByRole('button',{name:'Keep index'});
  const pending=await keep.evaluate(button=>{
   const disabled=button.disabled;
   button.click();
   return {disabled,reviewOpen:!button.closest('section').hidden};
  });
  assert.deepEqual(pending,{disabled:true,reviewOpen:true});
  assert(await confirm.isDisabled());
  assert(await page.getByRole('button',{name:'Review deletion of Raw Blocks'}).isDisabled());
  await page.evaluate(()=>document.dispatchEvent(new Event('gateway:timeline-range-changed')));
  await review.getByText(/already submitted/).waitFor();
  await page.evaluate(()=>window.finishDelete());
  await page.waitForFunction(()=>window.refreshed);
  assert.doesNotMatch(await receipt.innerText(),/did not complete|retrying/);
  await receipt.getByText(/Status refresh failed/).waitFor();
  await receipt.getByText(/cleanup pending/).waitFor();await verify(receipt);
  await page.setViewportSize({width:1280,height:780});
  await page.evaluate(()=>openReview());
  await verify(receipt);
  assert.deepEqual(await page.evaluate(()=>calls.map(c=>c[1])),['GET','POST']);
  const reviewButton=page.getByRole('button',{name:'Review deletion of Raw Blocks'});
  // Leaving while the POST is outstanding must not restore an earlier success.
  await page.evaluate(()=>{window.finishDelete=null;window.refreshed=false;openReview()});
  await reviewButton.click();await confirm.click();
  await page.waitForFunction(()=>!!window.finishDelete);
  await page.evaluate(()=>openReview());
  assert.match(await receipt.innerText(),/Deletion not confirmed/);
  assert.match(await receipt.innerText(),/10–11/);
  assert.doesNotMatch(await receipt.innerText(),/cleanup pending|Applied inclusive/);
  await page.evaluate(async()=>{
   window.finishDelete();
   await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
  });
  assert.match(await receipt.innerText(),/Deletion not confirmed/);
  assert.equal(await page.evaluate(()=>window.refreshed),false);
  assert.deepEqual(await page.evaluate(()=>calls.map(c=>c[1])),['GET','POST','GET','POST']);
  await page.evaluate(()=>{window.lostReply=true});
  await reviewButton.click();await confirm.click();
  await receipt.getByText('Deletion not confirmed').waitFor();
  assert.match(await receipt.innerText(),/Check saved coverage/);
  assert(await confirm.isDisabled());
  assert(await reviewButton.isEnabled());
  await review.getByRole('button',{name:'Close review'}).click();
  await reviewButton.click();await keep.click();
  assert(await review.isHidden());
  assert(await reviewButton.evaluate(b=>document.activeElement===b));
  assert.deepEqual(await page.evaluate(()=>calls.map(c=>c[1])),['GET','POST','GET','POST','GET','POST','GET']);
  const invalidReplies=await page.evaluate(async()=>{
   window.lostReply=false;
   const item={index:'blocks',operation:'clear_data',range:{from:10,to:11}};
   const valid={deleted:true,items:[item],range:item.range};
   const results=[];
   for(const reply of [{},{...valid,deleted:false},{...valid,items:[{...item,index:'headers'}]},
    {...valid,items:[item,item]},{...valid,range:{from:1,to:11}},{...valid,items:[{...item,operation:'remove_track'}]}]){
    window.override=reply;window.refreshed=false;
    const root=document.querySelector('#index-delete-controls');
    await root.querySelector('.index-delete-button').onclick();
    await root.querySelector('.danger').onclick();
    results.push([root.querySelector('.index-delete-receipt strong').textContent,window.refreshed]);
   }
   return results;
  });
  assert.deepEqual(invalidReplies,Array.from({length:6},()=>['Deletion not confirmed',false]));
  const countBefore=await page.evaluate(()=>calls.length);
  await page.evaluate(()=>{
   window.reviewResponse={ready:true,review_id:'different',range:{from:0,to:11},items:[{index:'blocks',exists:true,operation:'prune_raw_bodies'}]};
  });
  await reviewButton.click();
  await review.getByText(/does not match/).waitFor();
  assert.equal(await confirm.count(),0);
  assert.equal(await page.evaluate(()=>calls.length),countBefore+1);
  await page.evaluate(()=>{
   window.marks={in:{height:0}};
   const items=['block-height','blocks'].map(index=>({index,exists:true,operation:'clear_data'}));
   window.reviewResponse={ready:true,review_id:'batch',range:{from:0},items};
   window.override={deleted:true,items:[...items].reverse(),range:{from:0}};
   resources.showIndexDelete(null,'Both',{indices:['blocks','block-height']});
  });
  await page.getByRole('button',{name:'Review deletion of Both'}).tap();
  await confirm.tap();
  await receipt.getByText('Index deletion complete',{exact:true}).waitFor();
  assert.deepEqual(await page.evaluate(()=>calls.slice(-2).map(c=>c[1])),['GET','POST']);
  const opens=await page.evaluate(()=>{
   const notify=()=>document.dispatchEvent(new CustomEvent('gateway:timeline-run-status'));
   notify();
   const mounted=window.runOpens;
   resources.teardown();
   notify();
   return [mounted,window.runOpens-mounted];
  });
  console.log('Run panel callbacks while mounted and after teardown',opens);
  assert.deepEqual(opens,[1,0]);
  assert.deepEqual(requests,['http://127.0.0.1/']);
  assert.deepEqual(errors,[]);
  console.log('PASS segment storage review, pending cleanup and restored receipt');
 }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
