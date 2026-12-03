'use strict';

// Exercise the shipped snapshot, projection UI and disk-only reopen together.
// Usage: node scripts/test-table-sparse-restart.js <portable directory>
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const {spawn} = require('node:child_process');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
const folder = path.resolve(process.argv[2]);
const executable = path.join(folder, 'GatewayClient.exe');
const height = 908657;

async function main() {
  const tempRoot = await fs.realpath(os.tmpdir());
  const profile = await fs.mkdtemp(path.join(tempRoot, 'gateway-table-restart-'));
  let child, runtime, browser;
  async function start() {
    child = spawn(executable, ['-data',profile,'-background','-no-tray','-http','127.0.0.1:0'],
      {cwd:folder,windowsHide:true,stdio:'ignore'});
    const started = Date.now();
    while (Date.now() - started < 60_000 && child.exitCode === null) {
      try {
        const info = JSON.parse(await fs.readFile(path.join(profile,'runtime.json'),'utf8'));
        if (info.pid === child.pid && (await fetch(info.url+'/api/v1/runtime/ping')).ok) {runtime=info;return;}
      } catch {}
      await sleep(200);
    }
    throw Error('Disposable Gateway did not start.');
  }
  async function stop() {
    if (!child || child.exitCode !== null) return;
    if (runtime && runtime.pid === child.pid) await fetch(runtime.url+'/api/v1/runtime/quit',
      {method:'POST',headers:{'Content-Type':'application/json','X-Gateway-Token':runtime.token},body:'{}'}).catch(()=>{});
    for (let i=0;i<100 && child.exitCode===null;i++) await sleep(100);
    if (child.exitCode===null) {child.kill();await new Promise(resolve=>child.once('exit',resolve));}
    runtime=null;
  }
  try {
    const raw = await fs.readFile(path.join(__dirname,'../experiment-b/fixtures/908657.raw'));
    const sha = bytes => crypto.createHash('sha256').update(bytes).digest();
    const hash = sha(sha(raw.subarray(0,80))).reverse().toString('hex');
    await fs.writeFile(path.join(profile,'settings.json'), JSON.stringify({headers_paused:true,network_disabled:true,
      core_disabled:true,core_mount_disabled:true,onboarded:true,share_cache:false,privacy_mode:true}));
    const source = path.join(profile,'indexes','sources',hash+'.block');
    await fs.mkdir(path.dirname(source),{recursive:true});
    await fs.writeFile(source,raw);
    await start();
    browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
    const page=await browser.newPage({viewport:{width:1340,height:850}});
    page.setDefaultTimeout(25_000);
    const errors=[];page.on('pageerror',e=>errors.push(e.message));
    const get=async route=>{
      const r=await page.request.get(runtime.url+route);
      assert.equal(r.status(),200,await r.text());return r.json();
    };
    const src=await get('/api/v1/table/block?height='+height+'&view=outputs&tx_index=2');
    assert.equal(src.authority,'shipped_block_hashes');
    assert.equal(src.verification.header_chain_match,false);
    const expected=src.rows[1];
    assert.equal(expected.output_index,1);
    const timingsMs={};
    async function timed(name,action) {
      const start=performance.now();
      await action();
      timingsMs[name]=Math.round(performance.now()-start);
    }
    const click=name=>page.getByRole('button',{name,exact:true}).click();
    const rows=name=>page.getByRole('table',{name,exact:true}).locator('tr[data-position]');
    const positions=name=>rows(name).evaluateAll(list=>list.map(tr=>Number(tr.dataset.position)));
    const first=(name,n)=>rows(name).first().and(page.locator('tr[data-position="'+n+'"]')).waitFor();
    async function apply(name,label,from,to) {
      await page.getByLabel(label+' from',{exact:true}).fill(String(from));
      await page.getByLabel(label+' to',{exact:true}).fill(String(to));
      await click('Apply '+name);
    }
    const hashes=await fs.readFile(path.join(folder,'bootstrap','hashes-mainnet.bin'));
    const count=hashes.length/32;
    assert(Number.isInteger(count) && count>height);
    const hashAt=i=>Buffer.from(hashes.subarray(i*32,i*32+32)).reverse().toString('hex');
    // Compare the global sort against the packaged wire-order records, independent of the API.
    let min=0,max=0;
    for(let i=1;i<count;i++) {
      for(let j=31;j>=0;j--) {
        const d=hashes[i*32+j]-hashes[min*32+j];
        if(d<0) min=i;
        if(d) break;
      }
      for(let j=31;j>=0;j--) {
        const d=hashes[i*32+j]-hashes[max*32+j];
        if(d>0) max=i;
        if(d) break;
      }
    }
    const total=n=>page.locator('.sheet-page-status').filter({hasText:'of '+n.toLocaleString('en-US')}).waitFor();
    await timed('openBlocks',async()=>{
      await page.goto(runtime.url+'/indexes#table');
      await first('Blocks',0);
      await total(count);
    });
    assert((await rows('Blocks').count())<count);
    await timed('blockRange',async()=>{
      await apply('Blocks','Block height',height-1,height+1);
      await first('Blocks',height-1);
    });
    assert.deepEqual(await positions('Blocks'),[height-1,height,height+1]);
    assert((await rows('Blocks').nth(1).innerText()).includes(hash));
    await timed('resetBlocks',async()=>{
      await click('Reset Blocks');
      await first('Blocks',0);
      await total(count);
    });
    const sortHashes=()=>click('Sort Blocks by Block hash');
    await timed('hashAscending',async()=>{await sortHashes();await first('Blocks',min);});
    await timed('hashDescending',async()=>{await sortHashes();await first('Blocks',max);});
    const sorted=await positions('Blocks');
    assert(sorted.length>1);
    for(let i=1;i<sorted.length;i++) assert(hashAt(sorted[i-1])>hashAt(sorted[i]));
    assert((await rows('Blocks').first().innerText()).includes(hashAt(max)));
    await timed('openDenseBlock',async()=>{
      await page.goto(runtime.url+'/indexes?height='+height+'#table');
      await first('Transactions',0);
      await total(3113);
    });
    await timed('transactionRange',async()=>{
      await apply('Transactions','Transaction',1,3);
      await first('Transactions',1);
    });
    assert.deepEqual(await positions('Transactions'),[1,2,3]);
    await timed('transactionDescending',async()=>{
      await click('Sort Transactions by Transaction');
      await first('Transactions',3);
    });
    assert.deepEqual(await positions('Transactions'),[3,2,1]);
    await page.getByLabel('Filter Transactions by',{exact:true}).selectOption('output_count');
    await page.getByLabel('Transactions minimum',{exact:true}).fill('2');
    await page.getByLabel('Transactions maximum',{exact:true}).fill('2');
    await timed('filterOutputCount',async()=>{
      await click('Apply Transactions');
      await first('Transactions',2);
    });
    assert.deepEqual(await positions('Transactions'),[2]);
    await timed('resetTransactions',async()=>{
      await click('Reset Transactions');
      await first('Transactions',0);
      await total(3113);
    });
    await timed('openOutputs',async()=>{
      await click('Transaction 2');
      await page.getByRole('button',{name:'Output 1 · transaction 2',exact:true}).waitFor();
    });
    const output=page.getByRole('table',{name:'Outputs',exact:true});
    for(const field of ['value_sats','script_pubkey']) {
      await output.getByRole('checkbox',{name:'Keep '+field+' from Output 1 · transaction 2',exact:true}).check();
    }
    const savedPromise=page.waitForResponse(r=>r.url().endsWith('/api/v1/table/result') && r.request().method()==='POST');
    await page.getByRole('button',{name:'Save fields for this block',exact:true}).click();
    const saved=await savedPromise;assert.equal(saved.status(),200,await saved.text());
    const rowsPath='/api/v1/table/saved?height='+height+'&block_hash='+hash;
    const snapshot=await get(rowsPath);
    assert.equal(snapshot.total,1);
    const row=snapshot.rows[0];
    assert.deepEqual(row.fields,{value_sats:expected.value_sats,script_pubkey:expected.script_pubkey});
    assert.equal(row.tx_index,2);assert.equal(row.output_index,1);assert.equal(row.txid,src.txid);
    assert.equal((await get(rowsPath+'&output_index=0&tx_index=2')).total,0);
    const before=(await get('/api/v1/status'));assert.equal(before.header_count,0);
    await stop();
    await fs.unlink(source); // Only the fixture installed into this new profile.
    await start();
    assert.equal((await get('/api/v1/table/block?height='+height)).state,'missing_body');
    assert.deepEqual((await get(rowsPath)).rows,snapshot.rows);
    await page.goto(runtime.url+'/indexes?height='+height+'#table');
    await page.getByRole('table',{name:'Fields from all saved recipes'}).getByText(/script_pubkey/).first().waitFor();
    assert.deepEqual(errors,[]);
    console.log(JSON.stringify({height,transaction:row.tx_index,output:row.output_index,amount:row.fields.value_sats,
      savedRows:1,headerCount:before.header_count,reopenedOffline:true,hashCount:count,timingsMs}));
  } finally {
    if (browser) await browser.close();
    await stop();
    const real=await fs.realpath(profile);
    if (path.dirname(real)===tempRoot && path.basename(real).startsWith('gateway-table-restart-')) {
      await fs.rm(real,{recursive:true,force:true});
    }
  }
}
main().catch(e=>{console.error(e);process.exitCode=1;});
