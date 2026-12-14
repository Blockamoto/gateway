'use strict';

// node scripts/test-table-index-browser.js http://127.0.0.1:PORT
// Use an onboarded preview with selected headers through 201. Only the saved
// field endpoint is simulated. Never send an index write to a running profile.
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
const os=require('node:os');
const path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const frozen=require('../testdata/table-header-reference-079.json');
const spec={
  schema:1,network:'mainnet',genesis:frozen.rows[0].block_hash,scope:'blocks',field:'block_hash',
  source:frozen.reference.formula,fingerprint:'53f90fcb63e1a83b3dc0e97994de7ef08a912c23ee299f514589e18b7fe6b155',
  expressions:'table-expression-v1',runtime:'quickjs-wasm-0.32.0/table-js-1'
};
const sha=bytes=>createHash('sha256').update(bytes).digest();

async function referenceRows(request){
  const rows=[];
  for(const [from,to] of [[0,199],[200,201]]){
    const params=new URLSearchParams({from,to,limit:200,formula_data:1});
    const response=await request.get('/api/v1/table/blocks?'+params);
    assert.equal(response.status(),200);
    for(const {height,header_hex,block_hash} of (await response.json()).rows){
      assert.equal(height,rows.length);
      assert.match(header_hex,/^[0-9a-f]{160}$/);
      const header=Buffer.from(header_hex,'hex');
      const value=sha(sha(header)).reverse().toString('hex');
      if(height)assert.equal(header.subarray(4,36).reverse().toString('hex'),rows.at(-1).value);
      assert.equal(value,block_hash);
      rows.push({height,value});
    }
  }
  assert.equal(rows.length,202,'This check requires selected headers from 0 through 201');
  for(const row of frozen.rows.filter(r=>r.height<rows.length))assert.equal(rows[row.height].value,row.block_hash);
  return rows;
}

async function check(browser,origin,width){
  const context=await browser.newContext({baseURL:origin,viewport:{width,height:840},serviceWorkers:'block'});
  const page=await context.newPage();
  page.setDefaultTimeout(20000);
  const errors=[],posts=[],reads=[];
  let field={...spec,from:0,to:-1,state:'empty',rows:[],message:'No Block hash values saved yet.',revision:'',bytes:0};
  page.on('pageerror',error=>errors.push(error.message));
  await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url());
    if(url.origin!==origin)return route.abort('blockedbyclient');
    if(url.pathname!=='/api/v1/table/block-hashes'){
      if(!['GET','HEAD'].includes(request.method()))return route.abort('blockedbyclient');
      if(url.pathname==='/api/v1/table/blocks'&&url.searchParams.get('formula_data')==='1'){
        reads.push(url.searchParams);
      }
      return route.continue();
    }
    if(request.method()==='POST'){
      const data=request.postDataJSON();
      posts.push({data,type:request.headers()['content-type']});
      field={...spec,from:data.from,to:data.to,rows:data.rows,state:'ready',bytes:512+32*data.rows.length,
        revision:sha(request.postDataBuffer()).toString('hex'),message:'Verified against the selected local headers.'};
    }
    return route.fulfill({json:field,headers:{'Cache-Control':'no-store'}});
  });
  const ws=page.frameLocator('#indexes-module');
  const track=ws.locator('[data-table-field="blocks:block hash"]');
  const dialog=ws.locator('#tf-index-dialog');
  const rows=dialog.locator('#tf-index-rows tr');
  const save=dialog.locator('#tf-index-save');
  const confirm=dialog.locator('#tf-index-confirm');
  const waitState=state=>ws.locator('#tf-index-dialog[open][data-state="'+state+'"]').waitFor();
  async function reopen(state){
    await dialog.locator('.tf-close').click();
    await ws.locator('#tf-index').click();
    await waitState(state);
  }
  async function checkRows(expected){
    await waitState('ready');
    const visible=[];
    do{
      await rows.filter({hasText:expected[visible.length].value}).waitFor();
      const batch=await rows.evaluateAll(list=>list.map(tr=>Array.from(tr.cells,cell=>cell.innerText.trim())));
      assert(batch.length>0&&batch.length<=8);
      visible.push(...batch);
      if(visible.length<expected.length)await dialog.locator('#tf-index-next').click();
    }while(visible.length<expected.length);
    assert.equal(visible.length,expected.length);
    for(const [i,{height,value}] of expected.entries()){
      assert(visible[i].includes(String(height)),'Missing position '+height);
      assert(visible[i].includes(value),'Missing full hash at '+height);
    }
    const fits=await dialog.evaluate(el=>{
      const box=el.getBoundingClientRect();
      return box.left>=-1&&box.right<=innerWidth+1&&box.top>=-1&&box.bottom<=innerHeight+1&&el.scrollWidth<=el.clientWidth+1&&
        [...el.querySelectorAll('#tf-index-rows td')].filter(td=>td.innerText.length>=64).every(td=>td.scrollWidth<=td.clientWidth+1);
    });
    assert(fits,'Saved hashes must fit the dialog at '+width+'px');
  }
  try{
    const all=await referenceRows(context.request);
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await ws.locator('#tf-insert').selectOption('@block_hash');
    assert.equal(await ws.locator('#tf-expression').inputValue(),spec.source);
    await ws.locator('#tf-apply').click();
    await track.waitFor();
    assert.equal(await track.count(),1);
    await ws.locator('#tf-index').click();
    await waitState('empty');
    assert.equal(await dialog.locator('#tf-index-from').inputValue(),'0');
    assert.equal(await dialog.locator('#tf-index-to').inputValue(),'1');
    assert.equal(posts.length,0,'Applying the field or opening Index must never start a run');

    await save.click();
    await checkRows(all.slice(0,2));
    assert.equal(posts.length,1);
    assert.match(posts[0].type,/^application\/json/);
    const body={from:0,to:1,previous:'',source:spec.source,fingerprint:spec.fingerprint,rows:all.slice(0,2)};
    assert.deepEqual(posts[0].data,body);
    const previous=field.revision;
    await reopen('ready');
    await checkRows(all.slice(0,2));
    reads.length=0;
    await dialog.locator('#tf-index-to').fill('201');
    await save.click();
    await confirm.waitFor();
    assert.equal(posts.length,1,'The old field must survive until replacement is confirmed');
    await confirm.click();
    await checkRows(all.slice(0,8));
    assert.equal(posts.length,2);
    assert.deepEqual(posts[1].data,{...body,to:201,previous,rows:all});
    assert(reads.some(p=>p.get('from')==='0'&&p.get('to')==='199'&&p.get('limit')==='200'));
    assert(reads.some(p=>p.get('from')==='200'&&p.get('to')==='201'&&p.get('limit')==='2'));
    assert.equal(await track.count(),1);
    const forward=dialog.locator('#tf-index-next'),back=dialog.locator('#tf-index-prev');
    assert(await back.isDisabled());
    await forward.click();
    await checkRows(all.slice(8,16));
    await back.click();
    await checkRows(all.slice(0,8));
    await dialog.locator('#tf-index-sort').click();
    const descending=[...all].reverse();
    await checkRows(descending.slice(0,8));
    await forward.click();
    await checkRows(descending.slice(8,16));
    await reopen('ready');
    await checkRows(all.slice(0,8));
    assert.equal(posts.length,2,'Paging and sorting changed the saved field');

    const saved=field;
    for(const [state,bad] of [
      ['unavailable',{state:'unavailable',message:'Cannot verify the selected header at height 170.',rows:[]}],
      ['stale',{state:'stale',message:'The selected chain has changed.',rows:[]}],
      ['damaged',{state:'damaged',message:'Saved field failed its checksum.',rows:[]}],
      ['stale',{fingerprint:'0'.repeat(64)}],
      ['damaged',{rows:all.slice(1)}]
    ]){
      field={...saved,...bad};
      await reopen(state);
      assert.equal(await rows.count(),0,'Old hashes still shown for '+state);
      assert.equal(posts.length,2,'A failed verification must never trigger an automatic save');
    }
    assert.deepEqual(errors,[]);
    console.log('PASS Table field index at '+width+'px: one track, 2 and 202 real headers, explicit replacement, stale and broken reads (mocked store)');
  }catch(error){
    console.error({width,errors,posts:posts.length,state:await dialog.count()?await dialog.getAttribute('data-state'):null});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  assert.equal(url.protocol,'http:');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
