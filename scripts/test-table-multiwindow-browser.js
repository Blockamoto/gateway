'use strict';
// node scripts/test-table-multiwindow-browser.js http://127.0.0.1:PORT
// Real application and browser storage. Only the published index is mocked.
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require(path.join(require('node:os').homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const fixture=require('../testdata/table-header-reference-079.json');
const origin=new URL(process.argv[2]);
assert.equal(origin.hostname,'127.0.0.1');

async function check(browser){
  const context=await browser.newContext({baseURL:origin.origin,viewport:{width:1200,height:850},serviceWorkers:'block'});
  let pending,release,slow=false,writes=0;
  let report={state:'ready',from:0,to:1,network:'mainnet',expressions:'table-expression-v1',runtime:'quickjs-wasm-0.32.0/table-js-1',
    source:fixture.reference.formula,fingerprint:'5b7c8ff143707f5e3732f12112f293d48d3fd0e611defbcb9e26190d16bbd1ff',
    revision:'a'.repeat(64),bytes:479,rows:fixture.rows.slice(0,2).map(({height,block_hash:value})=>({height,value}))};
  const errors=[];
  context.on('page',p=>p.on('pageerror',e=>errors.push(e.message)));
  await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url());
    if(url.origin!==origin.origin||!['GET','HEAD'].includes(request.method())){if(url.pathname.endsWith('/block-hashes'))writes++;return route.abort();}
    if(url.pathname!=='/api/v1/table/block-hashes')return route.continue();
    const data=report;
    if(slow){slow=false;pending();await new Promise(resolve=>release=resolve);}
    try{await route.fulfill({json:data});}catch(e){if(!request.failure())throw e;}
  });
  const open=async()=>{
    const p=await context.newPage();p.setDefaultTimeout(14000);
    const f=p.frameLocator('#indexes-module');
    await p.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await f.locator('#tf-index').waitFor();
    return {p,f,el:k=>f.locator('#tf-'+k)};
  };
  try{
    const a=await open(),b=await open();
    await a.el('index').click();
    await a.el('index-rows').locator('tr').first().waitFor();
    const started=new Promise(resolve=>pending=resolve);
    slow=true;
    await a.el('index-refresh').click();
    await started;
    assert.equal(await a.el('index-rows').locator('tr').count(),0);
    assert.equal(await a.f.locator('[data-saved-hash]').count(),0);
    report={...report,revision:'b'.repeat(64),state:'damaged',message:'Checksum failed.',rows:[]};
    await b.el('index').evaluate(()=>{
      const c=new BroadcastChannel('gateway.table.saved-fields.v1');c.postMessage('saved');c.close();
    });
    await a.f.locator('#tf-index-dialog[data-state=damaged]').waitFor();
    release();release=null;
    await a.el('index-message').getByText('Checksum failed.').waitFor();
    assert.equal(await a.el('index-rows').locator('tr').count(),0);
    assert.equal(writes,0);
    await a.el('index-dialog').locator('.tf-close').click();
    await a.el('scope').selectOption('outputs');
    await a.el('expression').fill('Running sats = SUM_BEFORE(value_sats) + value_sats');
    await a.el('apply').click();
    await a.f.locator('[data-table-field="outputs:running sats"]').waitFor({state:'attached'});
    const dependent='Running BTC = FORMAT_DECIMAL([Running sats], 8)';
    await a.el('expression').fill(dependent);await a.el('apply').click();
    assert.match(await a.el('status').innerText(),/editing Running sats/i);
    await a.el('field-menu').click();await a.el('new').click();assert.equal(await a.el('expression').inputValue(),dependent);
    await a.el('apply').click();await a.f.locator('[data-table-field="outputs:running btc"]').waitFor({state:'attached'});
    await b.el('expression').fill('Other draft = height + 10');await b.el('apply').click();
    assert.match(await b.el('status').innerText(),/another tab/);
    assert.equal(await b.el('expression').inputValue(),'Other draft = height + 10');
    const read=()=>b.el('status').evaluate(()=>localStorage.getItem('gateway.table.workbook.v1'));
    const before=await read();
    assert.equal(JSON.parse(before).recipe.formulas.length,2);
    await b.el('recipe').click();
    const download=b.p.waitForEvent('download');
    await b.el('export').click();await download;
    assert.equal(before,await read(),'Export overwrote a different tab');
    assert.deepEqual(errors,[]);
    console.log('PASS Cross-window invalidation, stale reads, dependent field draft, and safe export');
  }finally{
    release?.();await context.close();
  }
}
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{await check(browser);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
