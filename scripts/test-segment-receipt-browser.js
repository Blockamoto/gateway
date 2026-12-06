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
    return Response.json(opts.method==='POST'?{deleted:true,cleanup_pending:true,items:[item]}:{ready:true,review_id:'fixture',items:[item]});
   };
   const explorer={addPane(){},addToolPane(){},registerView(){},state:()=>({active:'inspector'})};
   const timeline={getGlobalMarks:()=>({in:{height:10},out:{height:11}})};
   window.openReview=()=>{
    window.resources?.teardown();
    window.resources=GatewayWorkspaceResources.mount({document,explorer,timeline,status:()=>({definitions:[{id:'blocks'}]}),inspect(){}});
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
  await receipt.getByText(/cleanup pending/).waitFor();await verify(receipt);
  await page.setViewportSize({width:1280,height:780});
  await page.evaluate(()=>openReview());
  await verify(receipt);
  assert.deepEqual(await page.evaluate(()=>calls.map(c=>c[1])),['GET','POST']);
  assert.deepEqual(requests,['http://127.0.0.1/']);
  assert.deepEqual(errors,[]);
  console.log('PASS segment storage review, pending cleanup and restored receipt');
 }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
