'use strict';
// No running Gateway or profile needed. Only the saved lookup is simulated.
const assert = require('node:assert/strict');
const path = require('node:path');
const os = require('node:os');
let chromium;
try { ({chromium} = require('playwright')); }
catch { ({chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'))); }

const row = {height: 812345, tx_index: 7, txid: 'a'.repeat(64), block_hash: 'b'.repeat(64)};
const sources = [
  {title: 'Payments', collection: 'Outputs', revision: '1'.repeat(64), id: 'c'.repeat(64), bottle: 'outputs', unit: '2'.repeat(64)},
  {title: 'Receipts', collection: 'Amounts', revision: '3'.repeat(64), id: 'd'.repeat(64), bottle: 'amounts', unit: '4'.repeat(64)}
];
function deferred() {
  let resolve;
  const promise = new Promise(done => { resolve = done; });
  return {resolve, async wait() {
    let timer;
    try {
      await Promise.race([promise, new Promise((_, reject) => {
        timer = setTimeout(() => reject(Error('Timed out waiting for the slow lookup')), 30000);
      })]);
    } finally { clearTimeout(timer); }
  }};
}

async function check(browser, width) {
  const page = await browser.newPage({viewport: {width, height: 820}});
  page.setDefaultTimeout(30000);
  const errors = [], reads = [], snapshots = ['e'.repeat(64), 'f'.repeat(64)];
  page.on('pageerror', e => errors.push(e.message));
  let mode = 'normal', hold;
  try {
    await page.route('**/*', async route => {
      const req = route.request(), {pathname, searchParams: q} = new URL(req.url());
      if (pathname === '/') return route.fulfill({
        contentType: 'text/html',
        body: '<!doctype html><meta name="viewport" content="width=device-width"><button>Open details</button>'
      });
      if (pathname !== '/api/v1/index/lookup') {
        if (req.resourceType() === 'fetch') errors.push('Unexpected request: ' + pathname);
        return route.abort();
      }
      const n = sources.findIndex(source => source.id === q.get('index'));
      const source = sources[n], offset = Number(q.get('offset')), snapshot = snapshots[n];
      try {
        assert.equal(req.method(), 'GET');
        assert(source, 'unknown saved source');
        for (const [key, value] of Object.entries({
          revision: source.revision, bottle: source.bottle, position_height: row.height,
          position_tx: row.tx_index, position_hash: row.block_hash, position_txid: row.txid,
          position_unit: source.unit, limit: 40, offset
        })) assert.deepEqual(q.getAll(key), [String(value)], key);
        assert([0, 40].includes(offset));
        if (offset || q.has('snapshot')) assert.deepEqual(q.getAll('snapshot'), [snapshot]);
      } catch (e) {
        errors.push(e.message);
        return route.fulfill({status: 400, json: {error: e.message}});
      }
      reads.push([n, offset, q.get('snapshot')]);
      const state = mode, barrier = hold;
      if (state === 'stale' && offset) return route.fulfill({status: 409, json: {error: 'Saved snapshot changed.'}});
      const total = n ? 1 : 41;
      const matches = Array.from({length: Math.min(40, total - offset)}, (_, i) => ({
        ...row, output_index: offset + i, unit: state === 'wrong' ? '9'.repeat(64) : source.unit,
        value: state === 'slow' ? 'Late response' : state === 'wrong' ? 'Unverified row' : source.collection + ' ' + (offset + i)
      }));
      if (state === 'slow') {
        barrier.started.resolve();
        await barrier.release.wait();
      }
      try {
        await route.fulfill({json: {total, matches, snapshot: state === 'replaced' ? '8'.repeat(64) : snapshot}});
      } finally {
        if (state === 'slow') barrier.done.resolve();
      }
    });
    await page.goto('http://localhost/');
    const shell = path.resolve(__dirname, '..', 'ui', 'shell');
    await page.addStyleTag({path: path.join(shell, 'collection-browser.css')});
    for (const script of ['bottle-table.js', 'collection-browser.js']) {
      await page.addScriptTag({path: path.join(shell, script)});
    }
    await page.evaluate(({row, sources}) => {
      document.querySelector('button').onclick = () => GatewayCollectionBrowser.openSavedPosition(row, sources);
    }, {row, sources});
    const opener = page.getByRole('button', {name: 'Open details', exact: true});
    const dialog = page.getByRole('dialog', {name: 'Saved transaction', exact: true});
    const choose = dialog.getByRole('combobox', {name: 'Saved collection'});
    const button = name => dialog.getByRole('button', {name, exact: true});
    const value = name => dialog.getByText(name, {exact: true});
    const status = dialog.locator('[role="status"],[role="alert"]').first();
    async function open() {
      await opener.click();
      await dialog.waitFor();
      await value('Outputs 0').waitFor();
      assert(await dialog.evaluate(el => el.contains(document.activeElement)));
      assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth + 1 && el.getBoundingClientRect().right <= innerWidth));
      assert.equal(await choose.locator('option').count(), 2);
    }
    async function closed() {
      await dialog.waitFor({state: 'hidden'});
      await page.waitForFunction(() => document.activeElement?.textContent === 'Open details');
    }
    await open();
    await value('Outputs 39').waitFor();
    await button('Next page').click();
    await value('Outputs 40').waitFor();
    assert(await button('Previous page').evaluate(b => document.activeElement === b));
    await page.keyboard.press('Enter');
    await value('Outputs 0').waitFor();
    assert.deepEqual(reads, [[0, 0, null], [0, 40, snapshots[0]], [0, 0, snapshots[0]]]);
    await choose.selectOption({index: 1});
    await value('Amounts 0').waitFor();
    assert.deepEqual(reads.at(-1), [1, 0, null]);
    assert.equal(await value('Outputs 0').count(), 0);

    // A slow source must not overwrite the currently selected source.
    hold = {started: deferred(), release: deferred(), done: deferred()};
    mode = 'slow';
    await choose.selectOption({index: 0});
    await hold.started.wait();
    mode = 'normal';
    await choose.selectOption({index: 1});
    await value('Amounts 0').waitFor();
    hold.release.resolve();
    await hold.done.wait();
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.equal(await value('Late response').count(), 0);
    await value('Amounts 0').waitFor();
    await button('Back to results').click();
    await closed();

    await open();
    mode = 'wrong';
    await choose.selectOption({index: 1});
    await status.filter({hasText: /changed|invalid|verify|stale|unavailable|mismatch|differ/i}).waitFor();
    assert.equal(await value('Unverified row').count(), 0);
    assert.equal(await value('Outputs 0').count(), 0);
    await page.keyboard.press('Escape');
    await closed();

    for (const failure of ['stale', 'replaced']) {
      mode = 'normal';
      await open();
      mode = failure;
      await button('Next page').click();
      await status.filter({hasText: /changed|stale|unavailable|restart/i}).waitFor();
      assert.equal(await value('Outputs 0').count(), 0);
      assert.equal(await value('Outputs 40').count(), 0);
      await button('Back to results').click();
      await closed();
    }
    assert.deepEqual(errors, []);
    console.log('PASS', width, 'saved detail paging, source changes, cancellation, unit and snapshot checks, return focus');
  } catch (error) {
    console.error({width, errors, reads, text: (await page.locator('body').innerText()).slice(0, 420)});
    throw error;
  } finally {
    if (hold) for (const item of Object.values(hold)) item.resolve();
    await page.close();
  }
}
(async () => {
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try { for (const width of [1290, 390]) await check(browser, width); }
  finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
