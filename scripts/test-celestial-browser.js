'use strict';
// Run against a disposable, online Gateway preview with the hash snapshot.
const assert = require('node:assert/strict');
const os = require('node:os');
const path = require('node:path');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main() {
  const url = new URL(process.argv[2]);
  assert.equal(url.hostname, '127.0.0.1');
  const browser = await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try {
    const page = await browser.newPage({viewport:{width:1280,height:950},reducedMotion:'reduce'});
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    page.setDefaultTimeout(20000);
    const later = page.locator('#gateway-setup[open] #setup-close');
    await page.addLocatorHandler(later, () => later.click());
    await page.goto(url.href, {waitUntil:'domcontentloaded'});
    const ws = page.frameLocator('#indexes-module');
    const tab = name => ws.getByRole('tab',{name,exact:true}).click();
    await ws.locator('#workspace-indexes-panel>h1').waitFor();
    await tab('Peers');
    const peers = ws.frameLocator('#workspace-peers-panel iframe');
    const stars = peers.locator('#peer-stars button[data-peer-star]');
    await stars.first().waitFor();
    const id = await stars.last().getAttribute('data-peer-star');
    await stars.last().click();
    assert.equal(await peers.locator('[data-peer-select][aria-pressed=true]').getAttribute('data-peer-select'),id);
    const first = await stars.first().getAttribute('data-peer-star');
    await peers.locator('[data-peer-select="'+first+'"]').click();
    assert.equal(await peers.locator('[data-peer-star][aria-pressed=true]').getAttribute('data-peer-star'),first);
    console.log('Peer chart and row selection passed');
    await tab('Details');
    await ws.locator('#details-genesis').click();
    const hash = ws.locator('.details-hash code');
    await hash.waitFor({timeout:35000});
    assert.equal(await hash.textContent(),'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f');
    await ws.locator('button[data-explorer-tx="0"]').click();
    await ws.locator('#timeline-explorer-close-tx').click();
    await hash.waitFor();
    console.log('Details landing, block and transaction passed');
    await tab('Track inspector');
    await ws.locator('.inspector-coverage-map .inspector-rail[role=img]').waitFor();
    await ws.locator('.inspector-activity').waitFor();
    assert.deepEqual(errors,[]);
    console.log('Track inspector and browser error check passed');
  } finally {
    await browser.close();
  }
}
main().catch(error=>{ console.error(error); process.exitCode=1; });
