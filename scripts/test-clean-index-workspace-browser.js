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
    {id:'headers',name:'Headers',start_height:0},{id:'block-height',name:'Block Hashes',default_track:true,buildable:false,dependencies:[],start_height:0},{id:'inscriptions',name:'Historical fixture',buildable:true}],
  timeline:{tip_height:10,tracks:[{id:'headers',coverage:[{from:0,to:10}]},{id:'block-height',coverage:[{from:0,to:10}]},{id:'blocks',coverage:[{from:1,to:1}]}]},
  run:{prepared:{consumers:[{index:'old-recipe',recipe:true,armed:true}]}},providers:[],instances:[],live:[],jobs:[]
};
const recipe={id:'fixture-field',title:'Saved script fields',recipe:'fixture',revision:'a'.repeat(64),semantic_hash:'b'.repeat(64),runnable:true,kind:'facts',coverage:[{start_height:1,end_height:2}]};
const txInfo={tx_index:0,txid:hash,input_count:1,output_count:1};
function indexedPage(q){
  assert.equal(q.get('index'),recipe.id);assert.equal(q.get('revision'),recipe.revision);
  const height=Number(q.get('height'));
  const data={index:recipe.id,revision:recipe.revision,height,block_hash:hash,source:'workbench.block',raw_availability:'not_checked',
    state:height===2?'checked_empty':height===1?'covered':'not_run',schema:{script:'bytes',ordinal:'uint'},rows:[],offset:0,total:1};
  if(data.state==='not_run')return data;
  if(q.has('io_index'))return {...data,rows:q.get('direction')==='output'?[{fields:{script:'00ff',ordinal:'18446744073709551615'}}]:[]};
  if(q.has('tx_index'))return {...data,transaction:txInfo,inputs:[{index:0,rows:[]}],outputs:[{index:0,rows:[]}]};
  return {...data,transaction_count:1,transactions:[txInfo]};
}
const block={height:1,hash,transaction_count:1,transactions:[{index:0,txid:hash,coinbase:true}]};
const transaction={height:1,block_hash:hash,tx_index:0,transaction:{index:0,txid:hash,coinbase:true,inputs:[],outputs:[]}};
async function run(){
  const browser=await playwright.chromium.launch({headless:true,executablePath:executable,args:['--disable-background-networking']});
  try{
    const context=await browser.newContext({viewport:{width:1440,height:1000},serviceWorkers:'block'});
    const page=await context.newPage(),errors=[],unexpected=[],writes=[],reads=[];
    let hierarchy={revision:0,nodes:[]},repairAttempts=0;
    page.setDefaultTimeout(8000);page.on('pageerror',error=>errors.push(error.message));
    await context.route('**/*',route=>{
      const request=route.request(),url=new URL(request.url()),pathname=url.pathname;
      const json=body=>route.fulfill({json:body});
      if(pathname.startsWith('/api/'))reads.push(pathname);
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
      if(pathname==='/api/v1/table/blocks')return json({rows:[{height:0,block_hash:hash}],total:1,tip_height:0});
      if(pathname==='/api/v1/table/block')return json({height:Number(url.searchParams.get('height')),block_hash:hash,state:'missing_body',rows:[],total:0});
      if(pathname==='/api/v1/table/saved')return json({height:Number(url.searchParams.get('height')),block_hash:hash,coverage:[],rows:[],total:0});
      if(['/api/v1/index/status','/api/v1/index/progress'].includes(pathname))return json(snapshot);
      if(pathname==='/api/v1/index/lookup'){
        assert.equal(url.searchParams.get('index'),'block-height');
        assert.equal(url.searchParams.get('key'),'1');
        return json({rows:[{height:1,block:hash}],chain_state:'selected_chain'});
      }
      if(pathname==='/api/v1/index/recipe-tracks')return json({recipes:[recipe]});
      if(pathname==='/api/v1/index/browser/repair'){
        const payload=request.postDataJSON();
        assert.deepEqual(payload,{index:recipe.id,revision:recipe.revision,height:4,block_hash:hash,unit:'e'.repeat(64)});
        if(++repairAttempts===1)return route.fulfill({status:409,json:{error:'Authenticated block is unavailable.'}});
        return json({...payload,state:'repaired'});
      }
      if(pathname==='/api/v1/index/browser'){
        const result=indexedPage(url.searchParams);
        if(result.height===4)Object.assign(result,{state:repairAttempts===2?'checked_empty':'corrupt',unit:'e'.repeat(64)});
        // Return an exact JSON integer beyond JavaScript's safe integer range.
        return route.fulfill({contentType:'application/json',body:JSON.stringify(result).replace('"18446744073709551615"','18446744073709551615')});
      }
      if(pathname==='/api/v1/index/layout/hierarchy'){
        if(request.method()==='POST'){
          const body=request.postDataJSON();assert.equal(body.expected_revision,hierarchy.revision);
          hierarchy={revision:hierarchy.revision+1,nodes:body.nodes};
        }
        return json(hierarchy);
      }
      if(pathname==='/api/v1/index/layout')return json({schema:3,order:{}});
      if(pathname==='/api/v1/index/run/prepare'){
        const prepared=request.postDataJSON();writes.push(prepared);snapshot.run.prepared=prepared;return json({prepared,revision:writes.length});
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
      assert.deepEqual(ids,key==='index'?['block-height']:['block-height','blocks','headers']);
    }
    assert.equal(await page.locator('#timeline-tracks-tab,#timeline-block-bitmap-tab').count(),0);
    await page.locator('#timeline-add-index').waitFor();
    for(const id of ['headers','blocks']){
      await page.locator('#timeline-add-index').click();
      const sourceDialog=page.getByRole('dialog',{name:'Add to timeline',exact:true});
      await sourceDialog.getByRole('button',{name:'Add source track'}).click();
      await sourceDialog.getByLabel('Recipe to add').selectOption(id);
      await sourceDialog.getByRole('button',{name:'Add to timeline',exact:true}).click();
      await sourceDialog.waitFor({state:'hidden'});
      await page.locator('.presentation-row[data-index="'+id+'"] [data-control=live]').waitFor();
    }
    assert.deepEqual(hierarchy.nodes.map(n=>n.index),['headers','blocks']);
    assert.equal(writes.length,0,'Placing a source track does not enable it');
    await page.locator('[data-index-inspect="headers"]').click();
    await page.getByRole('tab',{name:'Index settings',exact:true}).click();
    await page.route('**/api/v1/index/progress',route=>route.abort('connectionrefused'),{times:1});
    await page.evaluate(()=>refresh({progressOnly:true}));
    const banner=page.locator('#message');
    assert.match(await banner.innerText(),/Status unavailable: Failed to fetch/i);
    await page.evaluate(()=>refresh({progressOnly:true}));
    assert.equal(await page.locator('#index-timeline').getAttribute('data-healthy'),'true');
    assert.equal(await banner.isHidden(),true,'Recovery clears the status error');
    await page.evaluate(()=>message('Could not open the requested index',true));
    await page.evaluate(()=>refresh({progressOnly:true}));
    assert.equal(await banner.innerText(),'Could not open the requested index','Healthy polling preserves unrelated errors');
    await page.evaluate(()=>message(''));
    await page.getByRole('tab',{name:'Indexes',exact:true}).click();
    for(const kind of ['purpose','dependencies']){
      await page.locator('[data-help-id=blocks][data-help-kind='+kind+']').click();
      await page.getByRole('dialog').filter({hasText:'Raw Blocks'}).waitFor();
      await page.keyboard.press('Escape');
    }
    await page.locator('[data-index-inspect="block-height"]').click();
    await page.getByLabel('Look up block height').fill('1');
    await page.getByRole('button',{name:'Look up hash'}).click();
    await page.getByText(hash,{exact:true}).first().waitFor();
    assert.equal(await page.locator('#timeline-track-block-height [data-control=arm]').count(),0);
    assert.equal(writes.length,0);
    for(const control of ['arm','live']){
      const toggle=page.locator('.presentation-row[data-index=blocks] [data-control='+control+']');
      await toggle.click();assert.equal(await toggle.getAttribute('aria-pressed'),'true');
    }
    await page.waitForFunction(()=>timeline.getRunDraft().consumers.some(row=>row.index==='blocks'&&row.armed&&row.live));
    const draft=await page.evaluate(()=>timeline.getRunDraft());
    assert.deepEqual(draft.consumers,[{index:'blocks',armed:true,live:true}]);
    await page.evaluate(()=>navigateWorkspace('1.bitcoin'));
    await page.locator('#timeline-explorer-tx-table [data-explorer-tx]').click();
    await page.locator('#timeline-explorer-tx-detail [data-explorer-copy]').first().waitFor();
    const add=page.locator('#timeline-add-index'),dialog=page.getByRole('dialog',{name:'Add to timeline',exact:true});
    await add.click();
    for(const name of ['Use saved recipe','Create recipe','Add category'])await dialog.getByRole('button',{name,exact:true}).waitFor();
    await dialog.getByRole('button',{name:'Create recipe'}).click();
    assert.equal(await page.getByRole('tab',{name:'Recipe',exact:true}).getAttribute('aria-selected'),'true');
    await page.waitForFunction(()=>document.querySelector('#recipe-workbench').src.endsWith('/recipe-workbench/'));
    const beforePlacement=writes.length;
    await add.click();await dialog.getByRole('button',{name:'Add category'}).click();
    await dialog.getByLabel('Name',{exact:true}).fill('Analysis');
    await dialog.getByRole('button',{name:'Add to timeline',exact:true}).click();
    await dialog.waitFor({state:'hidden'});assert.equal(hierarchy.nodes[2].kind,'category');
    await add.click();await dialog.getByRole('button',{name:'Use saved recipe'}).click();
    await dialog.getByLabel('Recipe to add').selectOption(recipe.id);
    await dialog.getByLabel('Display parent').selectOption(hierarchy.nodes[2].id);
    await dialog.getByRole('button',{name:'Add to timeline',exact:true}).click();
    await dialog.waitFor({state:'hidden'});assert.equal(hierarchy.nodes[3].parent,hierarchy.nodes[2].id);assert.equal(hierarchy.nodes[3].index,recipe.id);
    assert.equal(writes.length,beforePlacement,'Display placement never stages work');
    await page.locator('.presentation-row[data-index=blocks] [data-control=arm]').click();
    const track=page.locator('.presentation-row[data-index="'+recipe.id+'"]');
    for(const control of ['arm','live'])await track.locator('[data-control='+control+']').click();
    await page.waitForFunction(()=>timeline.getRunDraft().consumers.some(c=>c.index==='fixture-field'&&c.recipe&&c.armed&&c.live));
    assert(!(await page.evaluate(()=>timeline.getRunDraft().consumers)).some(c=>c.index==='blocks'&&c.armed));
    assert.deepEqual(JSON.parse(await track.locator('canvas').getAttribute('data-coverage')),[{from:1,to:2}]);
    const beforeBrowse=reads.length;
    const tab=page.getByRole('tab',{name:'Table',exact:true});await tab.click();
    const panel=page.getByRole('tabpanel',{name:'Table',exact:true}),table=panel.getByRole('table',{name:'Saved Bitcoin index fields'});
    await table.waitFor();
    const choose=async h=>{await panel.getByLabel('Block height',{exact:true}).fill(String(h));await panel.getByRole('button',{name:'Show block'}).click();};
    await choose(1);await table.getByText('Availability not checked').waitFor();
    const expand=k=>table.locator('[data-index-node="'+k+'"]').click();
    await expand('tx/0');await expand('tx/0/inputs');await expand('tx/0/inputs/0');
    await table.getByText('No matching fields at this position.').waitFor();
    await expand('tx/0/outputs');await expand('tx/0/outputs/0');
    await table.getByRole('row').filter({hasText:'00ff'}).filter({hasText:'bytes'}).waitFor();
    await table.getByText('18446744073709551615',{exact:true}).waitFor();
    await choose(2);await table.getByText('This recipe checked the block and saved zero matching rows.').waitFor();
    await choose(3);await table.getByText('This recipe has no checked result for this block and revision.').waitFor();
    assert(!reads.slice(beforeBrowse).some(url=>['/api/v1/navigate','/api/v1/index/block-map','/api/v1/flow','/api/v1/index/run/start'].includes(url)),'Index browsing reads only saved data');
    await choose(4);const repair=table.getByRole('button',{name:'Repair result'});
    await repair.waitFor();assert.equal(repairAttempts,0);
    await repair.click();await panel.getByRole('status').filter({hasText:'Repair failed. Authenticated block is unavailable.'}).waitFor();
    await repair.click();await table.getByText('This recipe checked the block and saved zero matching rows.').waitFor();
    assert.equal(repairAttempts,2);
    await page.reload();await page.locator('.presentation-row[data-index="'+recipe.id+'"]').waitFor();
    assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);
    console.log('PASS clean workspace browser: exact tracks, status recovery, help and dependency controls, Arm/Live, block and transaction browsing, recipe creation and placement, saved field and checked-empty browsing with Raw off.');
  }finally{await browser.close();}
}
run().catch(error=>{console.error(error);process.exitCode=1;});
