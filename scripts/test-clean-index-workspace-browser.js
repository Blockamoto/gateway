'use strict';
// Every browser request is intercepted and answered locally, including the HTML.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const os=require('node:os');
const root=path.resolve(__dirname,'..');
let playwright;
try {playwright=require('playwright');}
catch {playwright=require(path.join(os.homedir(),'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules','playwright'));}
const executable=[process.env.GATEWAY_TEST_BROWSER,playwright.chromium.executablePath(),
  ...['ProgramFiles(x86)','ProgramFiles'].filter(key=>process.env[key]).map(key=>path.join(process.env[key],'Microsoft','Edge','Application','msedge.exe'))
].find(file=>file&&fs.existsSync(file));
assert(executable,'Set GATEWAY_TEST_BROWSER to an installed Chromium executable');

const hash='4'.repeat(64);
const snapshot={
  definitions:[{id:'blocks',name:'Raw Blocks',buildable:true,dependencies:['headers'],start_height:0},
    {id:'headers',name:'Headers',start_height:0},{id:'inscriptions',name:'Historical fixture',buildable:true}],
  timeline:{tip_height:10,tracks:[{id:'headers',coverage:[{from:0,to:10}]},{id:'blocks',coverage:[{from:1,to:1}]}]},
  run:{prepared:{consumers:[{index:'old-recipe',recipe:true,armed:true}]}},providers:[],instances:[],live:[],jobs:[]
};
const block={height:1,hash,transaction_count:1,transactions:[{index:0,txid:hash,coinbase:true}]};
const transaction={height:1,block_hash:hash,tx_index:0,transaction:{index:0,txid:hash,coinbase:true,inputs:[],outputs:[]}};
async function run(){
  const browser=await playwright.chromium.launch({headless:true,executablePath:executable,args:['--disable-background-networking']});
  try{
    const context=await browser.newContext({viewport:{width:1440,height:1000},serviceWorkers:'block'});
    const page=await context.newPage(),errors=[],unexpected=[],writes=[];
    page.setDefaultTimeout(8000);page.on('pageerror',error=>errors.push(error.message));
    await context.route('**/*',route=>{
      const request=route.request(),url=new URL(request.url()),pathname=url.pathname;
      const json=body=>route.fulfill({json:body});
      if(url.origin!=='http://gateway.test'){unexpected.push(request.url());return route.abort();}
      if(pathname==='/indexes'){
        const html=fs.readFileSync(path.join(root,'ui','shell','indexes.html'),'utf8');
        return route.fulfill({contentType:'text/html',body:html.replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}')});
      }
      if(pathname.startsWith('/shell/')){
        const file=path.resolve(root,'ui','.'+pathname);
        assert(file.startsWith(path.resolve(root,'ui','shell')+path.sep));
        return route.fulfill({body:fs.readFileSync(file),contentType:file.endsWith('.css')?'text/css':'text/javascript'});
      }
      if(pathname==='/api/v1/appearance')return json({});
      if(['/api/v1/index/status','/api/v1/index/progress'].includes(pathname))return json(snapshot);
      if(pathname==='/api/v1/index/layout')return json({schema:3,order:{}});
      if(pathname==='/api/v1/index/run/prepare'){
        const prepared=request.postDataJSON();writes.push(prepared);return json({prepared,revision:writes.length});
      }
      if(pathname==='/api/v1/navigate'){
        const address=request.postDataJSON().address;
        if(address==='1.bitcoin')return json({resource:{block}});
        if(address==='0.1.bitcoin')return json({resource:{transaction}});
      }
      if(pathname==='/api/v1/index/block-map')return json({height:1,hash,total:1,transactions:block.transactions});
      if(pathname==='/api/v1/flow')return json({inputs:[],outputs:[]});
      if(pathname==='/recipe-workbench/')return route.fulfill({contentType:'text/html',body:'<title>Recipe editor</title>'});
      unexpected.push(pathname);return route.abort();
    });
    await page.goto('http://gateway.test/indexes');
    await page.locator('#index-timeline[data-healthy=true]').waitFor();
    await page.waitForFunction(()=>document.querySelector('#workspace-indexes-panel h1')?.textContent==='Indexes');
    for(const [selector,key] of [['.timeline-track[data-index]','index'],['[data-index-progress]','indexProgress']]){
      const ids=await page.locator(selector).evaluateAll((nodes,k)=>nodes.map(node=>node.dataset[k]).sort(),key);
      assert.deepEqual(ids,['blocks','headers']);
    }
    assert.equal(await page.locator('#timeline-add-index,#timeline-tracks-tab,#timeline-block-bitmap-tab').count(),0);
    for(const kind of ['purpose','dependencies']){
      await page.locator('[data-help-id=blocks][data-help-kind='+kind+']').click();
      await page.getByRole('dialog').filter({hasText:'Raw Blocks'}).waitFor();
      await page.keyboard.press('Escape');
    }
    assert.equal(writes.length,0);
    for(const control of ['arm','live']){
      const toggle=page.locator('#timeline-track-blocks [data-control='+control+']');
      await toggle.click();assert.equal(await toggle.getAttribute('aria-pressed'),'true');
    }
    await page.waitForFunction(()=>timeline.getRunDraft().consumers.some(row=>row.index==='blocks'&&row.armed&&row.live));
    const draft=await page.evaluate(()=>timeline.getRunDraft());
    assert.deepEqual(draft.consumers,[{index:'blocks',armed:true,live:true}]);
    await page.evaluate(()=>navigateWorkspace('1.bitcoin'));
    await page.locator('#timeline-explorer-tx-table [data-explorer-tx]').click();
    await page.locator('#timeline-explorer-tx-detail [data-explorer-copy]').first().waitFor();
    await page.locator('#timeline-recipe-tab').click();
    await page.waitForFunction(()=>document.querySelector('#recipe-workbench').src.endsWith('/recipe-workbench/'));
    assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);
    console.log('PASS clean workspace browser: exact tracks, help and dependency controls, Arm/Live, block and transaction browsing, separate recipe editor.');
  }finally{await browser.close();}
}
run().catch(error=>{console.error(error);process.exitCode=1;});
