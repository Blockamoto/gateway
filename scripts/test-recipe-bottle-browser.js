'use strict';
// Browser-only fixture. All URLs are intercepted, including the editor document.
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const root = path.resolve(__dirname, '..');
const block = {header:{nonce:2083236893, merkle_root:'abcd'},transaction_count:1,
  transactions:[{inputs:[],outputs:[{script_pubkey:'abcd',value_sats:5000000000}]}]};
async function check(browser, standalone) {
  const page = await browser.newPage();
  page.setDefaultTimeout(4000);
  const errors = [];
  page.on('pageerror', e=>errors.push(e.message));
  await page.route('**/*', route=>{
    const p = new URL(route.request().url()).pathname;
    if (p === '/api/catalog') return route.fulfill({json:{blocks:[{height:0}]}});
    if (p === '/api/run') return route.fulfill({json:{rows:[
      {bottle:'custom_name',value:JSON.stringify(block)}, {bottle:'total',value:13},
      {bottle:'literal',value:'raw text'}],count:3}});
    if (p === '/recipe-workbench/') return route.fulfill({
      path:path.join(root,'experiment-b/ui/index.html'),
      headers:{'Content-Security-Policy':"default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'self'; base-uri 'none'; form-action 'self'"}});
    if (['/recipe-workbench/app.js','/recipe-workbench/styles.css'].includes(p))
      return route.fulfill({path:path.join(root,'experiment-b/ui',path.basename(p))});
    if (!standalone && ['/shell/bottle-table.js','/shell/bottle-table.css'].includes(p))
      return route.fulfill({path:path.join(root,'ui',p)});
    return route.fulfill({status:404});
  });
  await page.goto('http://127.0.0.1/recipe-workbench/');
  await page.fill('#recipe','blocks\ningredient stored_block\ncollect custom_name');
  await page.fill('#height','0');
  await page.click('#run');
  const rows = page.locator('#result-rows');
  await rows.locator('tbody').first().waitFor();
  assert.match(await rows.innerText(),/raw text/);
  assert.match(await rows.innerText(),/13/);
  assert.doesNotMatch(await rows.innerText(),/"header":/);
  if (standalone) {
    assert.match(await rows.innerText(),/Record/);
  } else {
    for (const name of [/Decoded fields/,/Transactions/,/Outputs/]) await rows.getByRole('button',{name}).click();
    assert.match(await rows.innerText(),/5,000,000,000/);
  }
  assert.deepEqual(errors,[]);
  await page.close();
}
(async()=>{
  const browser = await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try {
    await check(browser, false);
    await check(browser, true);
    console.log('PASS Recipes test fields, nested output, scalar preservation and standalone fallback');
  } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
