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
    await page.goto(runtime.url+'/indexes?height='+height+'#table');
    const open = page.getByRole('button',{name:'Open block',exact:true});
    if (!await open.isVisible()) await page.getByRole('tab',{name:'Table',exact:true}).click();
    await page.getByLabel('Source block height',{exact:true}).fill(String(height));
    await open.click();
    // Match the summary itself so no duplicate nested row label can steal a click.
    const disclose = async (root,name) => {
      const item=root.getByText(name,{exact:true}).and(root.locator('summary')).first();
      await item.click(); return item.locator('..');
    };
    const transactions=await disclose(page,'Transactions (3113)');
    const tx=await disclose(transactions,'Transaction 2');
    const outputs=await disclose(tx,'Outputs');
    const output=await disclose(outputs,'Output 1 · transaction 2');
    await output.getByRole('checkbox',{name:/Keep value_sats/}).check();
    await output.getByRole('checkbox',{name:/Keep script_pubkey/}).check();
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
      savedRows:1,headerCount:before.header_count,reopenedOffline:true}));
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
