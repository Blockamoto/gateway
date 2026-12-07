'use strict';
// Run against a disposable compiled preview with local blocks 0, 1 and 792435.
// This uses Run Test only. No recipes are registered or indexed.
const assert = require('node:assert/strict');
const {active, retired, legacy} = require('./test-alchemy-catalogue');
const path = require('node:path');
const os = require('node:os');
const { chromium } = (() => {
  try { return require('playwright'); }
  catch { return require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')); }
})();

async function main() {
  const base = new URL(process.argv[2]);
  assert(base.protocol === 'http:' && ['127.0.0.1', 'localhost', '[::1]'].includes(base.hostname), 'Pass a local preview URL');
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge'});
  try {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', e => errors.push(e.message));
    await page.route('**/*', route => {
      const req = route.request(), url = new URL(req.url());
      if (url.origin !== base.origin || (req.method() !== 'GET' && url.pathname !== '/api/run')) return route.abort();
      return route.continue();
    });
    await page.goto(base.origin + '/indexes?embedded=1&focus=alchemy.gateway', {waitUntil:'domcontentloaded'});
    await page.waitForFunction(() => window.GatewayAlchemy?.templates);
    const drafts = await page.evaluate(() => GatewayAlchemy.templates());
    assert.deepEqual(drafts.map(d=>d.title).sort(), [...active].sort());
    const run = (recipe, height) => page.evaluate(async ({recipe, height}) => {
      const start = height ?? Number(recipe.match(/^state from (\d+)$/m)?.[1] || 0);
      const res = await fetch('/api/run', {
        method:'POST', headers:{'Content-Type':'application/json'},
        body:JSON.stringify({recipe, source:{mode:'range',start,end:start || 1}})
      });
      const data = await res.json();
      if (!res.ok || data.error || !Array.isArray(data.rows)) throw Error(data.error || 'Missing rows');
      return {rows:data.rows, count:data.count};
    }, {recipe, height});
    // These fixed blocks contain known examples. Never count a silently empty
    // projection as evidence that its parser still works.
    const expectedCounts = new Map([
      ['Block headers',12], ['Raw blocks',2], ['Fields',40], ['Transaction locator',2],
      ['Block height and hash',4], ['Output spender links',4], ['Output values',2],
      ['Output scripts',2], ['Inscriptions',7893], ['Bitmap districts',10],
      ['Inscription positions',877], ['BRC-20 messages',1579],
      ['Counter ranges',2], ['Distribute a count',7]
    ]);
    let populated = 0;
    const failures = [];
    for (const {title, recipe} of drafts) {
      try {
        let {rows, count} = await run(recipe);
        if (!rows.length && !/^state from /m.test(recipe)) ({rows, count} = await run(recipe, 792435));
        if (expectedCounts.has(title)) {
          assert.equal(count, expectedCounts.get(title), title);
          expectedCounts.delete(title);
        }
        if (rows.length) populated++;
        if (title==='Fields') {
          const amount=rows.find(r=>r.bottle==='value_sats');
          assert.equal(amount.value,5000000000);
          assert.equal(amount.output_index,0);
          assert.equal(amount.group,'output');
          const dense=await run(recipe,792435);
          assert.equal(dense.count,111197);
        }
        if (/^state from 792435$/m.test(recipe)) {
          assert.equal(rows.length, 10);
          assert.equal(rows[0].height, 792435);
          const record = rows.find(r=>r.bottle==='districts_district');
          assert(rows.every(r=>r.tx_index===record.tx_index && r.input_index===record.input_index &&
            r.item_index===record.item_index && r.token_index===record.token_index));
          assert.equal(title, 'Bitmap districts');
          assert.equal(record.value, 0);
          assert.equal(record.tx_index, 953);
        }
        console.log(title, count, rows[0]?.height ?? '-');
      } catch (error) { failures.push([title, error.message]); }
    }
    assert.deepEqual(failures, []);
    assert.deepEqual([...expectedCounts.keys()], []);
    console.log('Returned rows', populated, 'Empty results', drafts.length - populated);
    const {rows:whole} = await run('blocks\ningredient decoded_input\ncollect ins\ningredient decoded_output\ncollect outs');
    const {rows:fields} = await run('blocks\ningredient prev_txid\ncollect funding_id\ningredient prev_vout\ncollect funding_index\ningredient value_sats\ncollect amounts');
    const expected = whole.flatMap(({bottle, value, ...position}) => {
      const data = JSON.parse(value);
      return bottle === 'ins' ? [
        {...position, bottle:'funding_id', value:data.prev_txid},
        {...position, bottle:'funding_index', value:data.prev_vout}
      ] : [{...position, bottle:'amounts', value:data.value_sats}];
    });
    assert.equal(expected.length, 6);
    const byField = (a,b) => a.height - b.height || a.bottle.localeCompare(b.bottle);
    assert.deepEqual(fields.sort(byField), expected.sort(byField));
    for (const [title, recipe] of Object.entries({...retired,...legacy})) {
      await assert.rejects(run(recipe), /retired|unavailable|unsupported|no longer|not supported|disabled|not available|built-in|bundled/i, title);
    }
    assert.deepEqual(errors, []);
    console.log('Whole and selected values and positions match on blocks 0 and 1');
  } finally { await browser.close(); }
}
main().catch(error => { console.error(error); process.exitCode = 1; });
