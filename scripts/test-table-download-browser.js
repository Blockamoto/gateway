'use strict';
// node scripts/test-table-download-browser.js http://127.0.0.1:PORT --temporary-profile
// Destructive test for a DISPOSABLE, onboarded, offline Table profile only.
// Requires local headers 0–599, public bodies 0–170 and a gap at 171.
// Replaces single-source data, saves hashes 0–2 and a headers-only 0–599 run.
// No installed browser profile, non-local requests, persistent downloads or
// fake responses. This test exercises assets served by the compiled process.
const assert=require('node:assert/strict');

const os=require('node:os');
const path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const frozen=require('../testdata/table-header-reference-079.json');
const hashes=frozen.rows.slice(0,3).map(({height,block_hash})=>({height,value:block_hash}));
const hash170=frozen.rows.find(row=>row.height===170).block_hash;
const selected=['header','block','transactions','inputs','outputs','value_sats','script_pubkey','script_sig','witnesses','operations'];
const base='/api/v1/table/';
const source='bitcoin-fields';


function api(context){
  return async function request(key,data){
    const r=await context.request.fetch(base+key,{
      method:data?'POST':'GET',data,maxRedirects:0,timeout:60000,
      headers:{'Cache-Control':'no-store'}
    });
    try {
      const reply=await r.json();
      assert(r.ok(),key+' '+r.status()+' '+(reply.error||reply.message||''));
      return reply;
    } finally {await r.dispose();}
  };
}

async function setup(request){
  const saved=await request('block-hashes');
  if(saved.state==='empty'||saved.state==='ready'&&(saved.from!==0||saved.to!==2)){
    await request('block-hashes',{source:saved.source,fingerprint:saved.fingerprint,previous:saved.revision,from:0,to:2,rows:hashes});
  }
  assert.deepEqual((await request('block-hashes')).rows,hashes);
  const runs=(await request('segments')).runs;
  let long=runs.find(row=>row.from===0&&row.to===599&&row.fields.join()==='header');
  if(!long)long=await request('segments',{action:'create',fields:['header'],from:0,to:599});
  for(let i=0;i<4 && long.state!=='ready';i++){
    assert(['active','resume'].includes(long.state),long.message);
    long=await request('segments',{action:long.state==='resume'?'resume':'advance',id:long.id,previous:long.revision});
  }
  assert.equal(long.verified_through,599);
  assert.equal(long.checked_segments,2);
  const old=await request(source);
  assert(['empty','ready','partial'].includes(old.state),old.message);
  const sample=await request(source,{previous:old.revision,from:0,to:171,fields:selected});
  assert.equal(sample.state,'partial');
  assert.deepEqual(sample.gaps,[{from:171,to:171}]);
  return {sample,long};
}

async function run(browser,origin,width){
  const context=await browser.newContext({baseURL:origin,acceptDownloads:true,serviceWorkers:'block',viewport:{width,height:830}});
  const page=await context.newPage(),request=api(context);
  const errors=[],downloads=[],reads=[],unexpected=[];
  const frame=page.frameLocator('#indexes-module');
  const el=s=>frame.locator('#tf-'+s);
  const exportDialog=el('export-dialog');
  const field=s=>el('export-'+s);
  const status=()=>field('status').innerText({timeout:1200}).catch(()=>null);
  let delay=false,release;
  page.setDefaultTimeout(16000);
  page.on('pageerror',error=>errors.push(error.stack||error.message));
  page.on('download',d=>downloads.push(d));
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin)return route.abort('blockedbyclient');
    if(!['GET','HEAD'].includes(req.method())){
      // Opening an output in the Table asks the local explorer to show
      // Genesis or its coinbase. Keep the export itself strictly read-only.
      if(url.pathname==='/api/v1/navigate'&&req.method()==='POST'){
        const {address}=req.postDataJSON();
        if(/^(?:0\.){1,3}bitcoin$/.test(address))return route.continue();
        unexpected.push(address);
      }
      if(url.pathname==='/api/v1/flow'&&req.method()==='POST'){
        const {height,block_hash}=req.postDataJSON();
        if(height===0&&block_hash===hashes[0].value)return route.continue();
      }
      unexpected.push(url.pathname);return route.abort('blockedbyclient');
    }

    if(url.pathname.startsWith(base)&&url.searchParams.has('scope')){
      reads.push(url.searchParams);
      if(delay&&url.searchParams.get('scope')==='operations'&&url.searchParams.has('from')){
        delay=false;
        await new Promise(ok=>{release=ok;});
        return route.abort('aborted').catch(()=>{});
      }
    }
    return route.continue();
  });
  async function fit(){
    const dimensions=await exportDialog.evaluate(d=>{
      const b=d.getBoundingClientRect();
      return [b.left,b.right,b.top,b.bottom,d.clientWidth,d.scrollWidth,innerWidth,innerHeight];
    });
    const [l,r,t,b,client,scroll,w,h]=dimensions;
    assert(l>=-1&&r<=w+1&&t>=-1&&b<=h+1&&scroll<=client+1,'Dialog overflow '+JSON.stringify(dimensions));
  }
  const grid=name=>frame.getByRole('table',{name,exact:true}).first();
  async function chooseColumn(t,key,action){
    const menu=frame.locator('.tc-pop:popover-open');
    await t.locator(':scope > thead > tr > th[data-col-key="'+key+'"] .tc-button').click();
    await menu.getByRole('button',{name:action,exact:true}).click();
    await menu.waitFor({state:'hidden'});
  }
  async function start(layout=false){
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    if(layout){
      for(const [name,level] of [['Blocks','transactions'],['Transactions','outputs']]){
        await grid(name).locator(':scope > tbody > tr[data-position="0"] > td:first-child .index-browser-disclosure').click();
        await frame.locator('details.sheet-branch[data-branch="'+level+'"] > summary:visible').first().click();
      }
      await chooseColumn(grid('Outputs'),'script_pubkey','Move left');
      await chooseColumn(grid('Blocks'),'block_hash','Hide column');
    }
    await el('index').click();
    await el('index-dialog').waitFor();
  }
  async function open(button){
    await el(button).click();
    await exportDialog.waitFor();
    assert(await field('save').isDisabled());
    await fit();
  }
  async function close(){
    await exportDialog.locator('.tf-close').click();
    await exportDialog.waitFor({state:'hidden'});
  }
  async function range(a,b){
    await field('from').fill(String(a));await field('to').fill(String(b));
    assert(await field('save').isDisabled());
  }
  async function prepare(expected=/Ready to download/){
    await field('preview').click();
    await field('stop').waitFor({state:'hidden',timeout:60000});
    assert.match(await status(),expected);
    assert(await field('save').isEnabled());
    await fit();
  }
  async function download(extension='json'){
    const [file]=await Promise.all([page.waitForEvent('download'),field('save').click()]);
    assert(file.suggestedFilename().endsWith('.'+extension));
    const stream=await file.createReadStream();
    const parts=[];for await(const bytes of stream)parts.push(bytes);
    await file.delete();
    const text=Buffer.concat(parts).toString('utf8');
    if(extension==='csv')return text;
    const {metadata,rows}=JSON.parse(text);
    assert.equal(metadata.network,'mainnet');
    assert.equal(metadata.row_count,rows.length);
    assert.match(metadata.revision,/^[a-f0-9]{64}$/);
    return {metadata,rows};
  }
  try{
    const {sample,long}=await setup(request);
    await start();
    await el('index-hashes').click();
    await open('index-export');
    await field('format').selectOption('json');
    await range(1,2);await prepare();
    const short=await download();
    assert.deepEqual(short.rows,hashes.slice(1).map(({height,value})=>({height,block_hash:value})));
    assert.equal(short.metadata.from,1);assert.equal(short.metadata.to,2);
    assert.equal(short.metadata.formula,frozen.reference.formula);
    await field('all').click();
    assert(await field('save').isDisabled());
    await field('format').selectOption('csv');await prepare();
    const csv=await download('csv');
    assert.equal(csv,'height,block_hash\r\n'+hashes.map(r=>r.height+",'"+r.value+'\r\n').join(''));
    await close();
    console.log('PASS '+width+'px JSON subrange, CSV with exact leading-zero block hashes');

    await el('source-tab').click();await open('source-export');
    await field('format').selectOption('json');
    await field('scope').selectOption('outputs');
    await field('all').click();
    assert.match(await status(),/171/);
    assert(await field('preview').isDisabled());
    await range(170,169);
    assert.match(await status(),/ascending/);
    await range(170,170);
    await prepare();
    const spend=await download();
    assert.equal(spend.metadata.revision,sample.revision);
    assert.equal(spend.rows.length,3);
    assert.deepEqual(spend.rows.map(r=>[r.height,r.tx_index,r.output_index,r.value_sats]),[
      [170,0,0,5000000000],[170,1,0,1000000000],[170,1,1,4000000000]
    ]);
    assert(spend.rows.every(r=>r.block_hash===hash170&&r.script_pubkey));
    await field('scope').selectOption('operations');await range(0,170);
    const count=downloads.length;
    delay=true;
    await field('preview').click();
    await field('stop').waitFor();
    const deadline=Date.now()+9000;
    while(!release&&Date.now()<deadline)await page.waitForTimeout(30);
    assert(release,'No pending page to cancel');
    await field('stop').click();
    release();release=null;
    assert.match(await status(),/cancelled/i);
    assert(await field('save').isDisabled());
    assert.equal(downloads.length,count);
    reads.length=0;
    await prepare();
    const ops=await download();
    assert(ops.rows.length>200);
    const offsets=reads.filter(q=>q.get('scope')==='operations').map(q=>Number(q.get('offset')));
    assert.deepEqual(offsets,Array.from({length:Math.ceil(ops.rows.length/200)},(_,i)=>200*i));
    assert.equal(ops.rows[0].height,0);
    assert.equal(ops.rows.at(-1).height,170);
    assert(ops.rows.every((r,i)=>!i||ops.rows[i-1].height<=r.height));
    const fresh=await request(source,{previous:sample.revision,from:0,to:170,fields:selected});
    assert.equal(fresh.state,'ready');assert.notEqual(fresh.revision,sample.revision);
    await field('save').click();
    await field('stop').waitFor({state:'hidden'});
    assert.match(await status(),/changed|revision|reopen|stale/i);
    assert(await field('save').isDisabled());
    assert.equal(downloads.length,count+1,'Stale result produced a download');
    await close();
    console.log('PASS '+width+'px coverage gap, real spend at 170, cancellation, '+ops.rows.length+' instructions and stale download refusal');

    // Hidden columns and order follow the Table. The indexed amounts
    // and block identities still exist when the same rows are read again.
    await start(true);
    await el('source-tab').click();await open('source-export');
    await field('scope').selectOption('outputs');await field('format').selectOption('json');
    await range(170,170);await prepare();
    const moved=await download();
    assert.equal(moved.rows.length,3);
    const names=moved.metadata.columns;
    assert(names.includes('script_pubkey')&&names.indexOf('script_pubkey')<names.indexOf('value_sats'));
    assert(!names.includes('block_hash'));
    for(const row of moved.rows)assert.deepEqual(Object.keys(row),names);
    await field('format').selectOption('csv');await prepare();
    assert.equal((await download('csv')).split('\r\n')[0],names.join(','));
    await close();
    console.log('PASS '+width+'px nested column order and hidden block hash in JSON and CSV');
    await el('calc-tab').click();
    await el('calc-recipe').selectOption('state-utxo');
    await el('calc-end').fill('170');
    await el('calc-run').click();
    await el('calc-export-rows:enabled').waitFor({timeout:90000});
    assert.equal(await el('calc-table').inputValue(),'live');
    const resultGrid=el('calc-grid');
    await chooseColumn(resultGrid,'value_sats','Move left');
    await chooseColumn(resultGrid,'tx_index','Hide column');
    const resultKeys=await resultGrid.evaluate(t=>Array.from(t.tHead.rows[0].cells).filter(c=>!c.hidden).map(c=>c.dataset.colKey));
    await open('calc-export-rows');
    assert(await field('from').isHidden()&&await field('to').isHidden()&&await field('all').isHidden());
    await field('format').selectOption('json');
    await prepare();
    const live=await download();
    assert.equal(live.metadata.snapshot,true);
    assert.equal(live.metadata.history_from,0);assert.equal(live.metadata.from,170);
    assert.equal(live.metadata.to,170);assert.equal(live.metadata.as_of,170);
    assert.equal(live.metadata.block_hash,hash170);
    assert.equal(live.rows.length,171);
    assert(!live.metadata.columns.includes('tx_index'));
    assert.deepEqual(live.metadata.columns.filter(k=>resultKeys.includes(k)),resultKeys);
    for(const row of live.rows)assert(!Object.hasOwn(row,'tx_index'));
    assert(live.rows.every(r=>r.as_of_height===170&&r.as_of_hash===hash170&&r.height>0&&r.height!==9));
    assert(live.rows.some(r=>r.height===1&&r.value_sats==='5000000000'));
    await close();
    await el('calc-table').selectOption('history');
    await el('calc-grid').locator('tbody tr').first().waitFor();
    await open('calc-export-rows');
    await range(9,9);
    await prepare();
    const past=await download();
    assert.equal(past.metadata.snapshot,false);
    assert.equal(past.metadata.as_of,170);
    assert.equal(past.rows.length,1);
    assert.equal(past.rows[0].height,9);
    assert.equal(past.rows[0].status,'spent');
    assert.equal(past.rows[0].spent_by.height,170);
    assert.equal(past.rows[0].spent_by.tx_index,1);
    await close();
    await el('calc-table').selectOption('spends');
    await el('calc-grid').locator('tbody tr').first().waitFor();
    await open('calc-export-rows');
    await range(0,169);
    await prepare(/No matching records/);
    const empty=await download();
    assert.deepEqual(empty.rows,[]);
    assert.equal(empty.metadata.row_count,0);
    assert.equal(empty.metadata.to,169);
    await field('format').selectOption('csv');
    assert(await field('save').isDisabled());
    await field('preview').click();
    await field('stop').waitFor({state:'hidden'});
    assert.match(await status(),/No matches/);
    assert(await field('save').isDisabled());
    await close();
    console.log('PASS '+width+'px snapshot at 170, history at 9, and zero spends through 169');

    await el('segment-tab').click();
    await el('segment-picker').selectOption(long.id);
    await open('segment-export');
    await field('format').selectOption('json');
    await range(498,533);
    reads.length=0;
    await prepare();
    const part=await download();
    assert.deepEqual(part.rows.map(row=>row.height),Array.from({length:36},(_,i)=>i+498));
    assert.deepEqual(reads.filter(q=>q.get('scope')==='header').map(q=>q.get('chunk')),['0','1']);
    assert.equal(part.metadata.revision,long.revision);
    await close();
    assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);
    console.log('PASS '+width+'px cross-segment export 498–533, no overflow or page errors');
  }catch(error){
    console.error({width,errors,unexpected,exportStatus:await status(),
      calc:await el('calc-message').textContent({timeout:1000}).catch(()=>null),
      panel:await el('index-dialog').innerText({timeout:1000}).then(s=>s.slice(-540)).catch(()=>null)});
    throw error;
  }finally{
    release?.();
    await Promise.all(downloads.map(d=>d.delete().catch(()=>{})));
    await context.close();
  }
}
(async()=>{
  assert(process.argv.includes('--temporary-profile'),'This test replaces data in a disposable Table profile.');
  const url=new URL(process.argv[2]);
  assert(url.hostname==='127.0.0.1'&&url.protocol==='http:'&&url.port&&url.pathname==='/'&&
    !url.username&&!url.password&&!url.search&&!url.hash,'Use a local temporary Gateway origin.');

  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  try{for(const width of [390,1360])await run(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
