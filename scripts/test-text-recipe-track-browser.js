'use strict';

// Use an isolated profile with the verified block 0 and 1 fixture sources and Raw Blocks off.
// After the first run, restart the profile without fixture sources and pass --reopen <id>.
// In a disposable copy, restore the sources and damage only block 0's result before --repair <id>.
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

const api = '/api/v1/index/';
const drafts = api + 'recipe-tracks';
const recipe = '\nblocks\ntransactions  \noutputs\nselect tx_index txid output_index value_sats script_pubkey\n';
const fixtures = [0, 1].map(height => {
  const raw = fs.readFileSync(path.join(__dirname, '../experiment-b/fixtures/', height + '.raw'));
  const hash = bytes => crypto.createHash('sha256').update(bytes).digest();
  const bitcoinID = bytes => hash(hash(bytes)).reverse().toString('hex');
  const scriptStart = raw.length - 4 - 67;
  assert.equal(raw[80], 1, 'Fixture contains one transaction');
  assert.equal(raw[scriptStart - 1], 67, 'Fixture contains one ordinary public-key output');
  return {
    height, block_hash: bitcoinID(raw.subarray(0, 80)), txid: bitcoinID(raw.subarray(81)),
    value_sats: Number(raw.readBigUInt64LE(scriptStart - 9)),
    script_pubkey: raw.subarray(scriptStart, raw.length - 4).toString('hex'),
  };
});

async function readResponse(response) {
  const text = await response.text();
  assert(response.ok(), response.status() + ' ' + response.url() + '\n' + text);
  return JSON.parse(text);
}

function posted(page, url) {
  return page.waitForResponse(reply => new URL(reply.url()).pathname === url && reply.request().method() === 'POST');
}

async function saveDraft(page, title) {
  await page.getByRole('tab', {name: 'Recipes', exact: true}).click();
  const editor = page.frameLocator('#recipe-workbench');
  await editor.getByRole('heading', {name: 'Test scope'}).waitFor();
  await editor.getByRole('textbox', {name: 'Recipe code'}).fill(recipe);
  await editor.getByLabel('Block height', {exact: true}).fill('0');
  await editor.getByRole('button', {name: 'Run test', exact: true}).click();
  await editor.getByRole('heading', {name: /Test results/}).waitFor();
  await editor.locator('#result-rows tbody tr').first().waitFor();
  await editor.getByRole('button', {name: 'Save recipe', exact: true}).click();
  const dialog = editor.getByRole('dialog', {name: 'Save recipe'});
  await dialog.getByLabel('Recipe name').fill(title);
  const response = posted(page, drafts);
  await dialog.getByRole('button', {name: 'Save recipe', exact: true}).click();
  const {entry} = await readResponse(await response);
  assert.equal(entry.recipe, recipe);
  await editor.locator('#registration-feedback').filter({hasText: title}).waitFor();
  return entry;
}

async function runFromTimeline(page, entry, starts) {
  const add = page.locator('#timeline-add-index');
  if (!(await add.isVisible())) await page.locator('#timeline-collapse').click();
  await add.click();
  const dialog = page.getByRole('dialog', {name: 'Add to timeline'});
  await dialog.getByRole('button', {name: 'Use saved recipe', exact: true}).click();
  await dialog.getByRole('combobox', {name: 'Recipe to add'}).selectOption(entry.id);
  await dialog.getByRole('button', {name: 'Add to timeline', exact: true}).click();
  await dialog.waitFor({state: 'hidden'});
  const row = page.locator('.presentation-row[data-index="' + entry.id + '"]');
  await row.waitFor();
  const arm = row.locator('[data-control=arm]');
  assert.equal(await arm.getAttribute('aria-pressed'), 'false');
  await arm.click();
  assert.equal(await arm.getAttribute('aria-pressed'), 'true');

  const ruler = page.locator('#timeline-ruler');
  await ruler.press('Home');
  await page.getByRole('button', {name: 'Set In point', exact: true}).click();
  await ruler.press('ArrowRight');
  await page.getByRole('button', {name: 'Set Out point', exact: true}).click();
  const planReply = posted(page, api + 'run/plan');
  await page.locator('#timeline-run-start').click();
  const plan = await readResponse(await planReply);
  assert.equal(plan.ready, true, JSON.stringify(plan));
  assert.equal(plan.request.in, 0);
  assert.equal(plan.request.out, 1);
  assert.deepEqual(plan.request.consumers.filter(item => item.armed).map(item => item.index), [entry.id]);
  const review = page.getByRole('dialog', {name: 'Choose where indexing starts'});
  await review.waitFor();
  assert.deepEqual(starts, [], 'The plan review has yet to start a run');
  const startReply = posted(page, api + 'run/start');
  await review.getByRole('button', {name: 'Start at Block 0'}).click();
  const {run} = await readResponse(await startReply);
  assert.equal(starts.length, 1);
  const terminal = new Set(['complete', 'complete_with_errors', 'failed', 'paused', 'cancelled']);
  const deadline = Date.now() + 60000;
  let done = run;
  while (!terminal.has(done.state)) {
    assert(Date.now() < deadline, 'Run timed out: ' + JSON.stringify(done));
    await new Promise(resolve => setTimeout(resolve, 300));
    done = (await readResponse(await page.request.get(api + 'run'))).run;
    assert.equal(done.id, run.id);
  }
  assert.equal(done.state, 'complete', JSON.stringify(done));
  return done.id;
}

async function verifyIndex(page, entry, rawRequests) {
  await page.getByRole('tab', {name: 'Recipes', exact: true}).click();
  const saved=page.frameLocator('#recipe-workbench');
  await saved.locator('#saved-mode').click();
  const table = saved.getByRole('table', {name: 'Saved Bitcoin index fields'});
  await table.waitFor();
  await saved.locator('#index-browser-producer').selectOption(entry.id);
  const requestsBefore = rawRequests.length;
  const blocks = [];
  for (const fact of fixtures) {
    const params = new URLSearchParams({index: entry.id, revision: entry.revision, height: fact.height,
      tx_index: 0, direction: 'output', io_index: 0});
    const result = await readResponse(await page.request.get(api + 'browser?' + params));
    assert.equal(result.state, 'covered', JSON.stringify(result));
    assert.equal(result.block_hash, fact.block_hash);
    assert.equal(result.revision, entry.revision);
    assert.equal(result.rows.length, 1);
    const fields = result.rows[0].fields;
    assert.deepEqual(fields, {tx_index: 0, txid: fact.txid, output_index: 0,
      value_sats: fact.value_sats, script_pubkey: fact.script_pubkey});
    blocks.push({height: fact.height, block_hash: result.block_hash, unit: result.unit, fields});

    await saved.locator('#index-browser-height').fill(String(fact.height));
    await saved.getByRole('button', {name: 'Show block', exact: true}).click();
    await table.getByRole('button', {name: 'Transaction 0', exact: true}).click();
    await table.getByRole('button', {name: 'Outputs', exact: true}).click();
    await table.getByRole('button', {name: 'Output 0', exact: true}).click();
    await table.getByRole('cell', {name: fact.script_pubkey, exact: true}).waitFor();
  }
  assert.equal(rawRequests.length, requestsBefore, 'The Index table reads published fields without fetching raw data');
  return blocks;
}

async function verifyRepair(page, entry) {
  const params = new URLSearchParams({index: entry.id, revision: entry.revision, height: 0});
  const before = await readResponse(await page.request.get(api + 'browser?' + params));
  assert.equal(before.state, 'corrupt', 'Damage must be detected before repair');
  assert.match(before.unit, /^[0-9a-f]{64}$/);
  params.set('height', '1');
  const neighbor = await readResponse(await page.request.get(api + 'browser?' + params));
  assert.equal(neighbor.state, 'covered');

  await page.getByRole('tab', {name: 'Recipes', exact: true}).click();
  const saved=page.frameLocator('#recipe-workbench');
  await saved.locator('#saved-mode').click();
  await saved.locator('#index-browser-producer').selectOption(entry.id);
  await saved.locator('#index-browser-height').fill('0');
  await saved.getByRole('button', {name: 'Show block', exact: true}).click();
  const repaired = posted(page, api + 'browser/repair');
  await saved.getByRole('button', {name: 'Repair result', exact: true}).click();
  const result = await readResponse(await repaired);
  assert.equal(result.state, 'repaired');
  assert.equal(result.unit, before.unit);
  assert.deepEqual(await readResponse(await page.request.get(api + 'browser?' + params)), neighbor);
}

async function main() {
  const origin = new URL(process.argv[2]).origin;
  assert.equal(new URL(origin).hostname, '127.0.0.1', 'Use an isolated local profile');
  const repair = process.argv[3] === '--repair';
  const reopen = repair || process.argv[3] === '--reopen' ? process.argv[4] : '';
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge', headless: true});
  try {
    const page = await browser.newPage({baseURL: origin, viewport: {width: 1440, height: 960}});
    page.setDefaultTimeout(15000);
    const errors = [], starts = [], rawRequests = [];
    page.on('pageerror', error => errors.push(error.message));
    page.on('request', req => {
      const pathname = new URL(req.url()).pathname;
      if (req.method() === 'POST' && pathname === api + 'run/start') starts.push(req.postDataJSON());
      if (['/api/run', '/api/v1/fetch', '/api/v1/navigate', '/api/v1/block/transactions'].includes(pathname)) rawRequests.push(pathname);
    });
    const before = await readResponse(await page.request.get(api + 'run'));
    assert(!(before.prepared?.consumers || []).some(item => item.index === 'blocks' && item.armed), 'Raw Blocks must be off');
    await page.goto('/indexes');
    let entry, run;
    if (reopen) {
      ({entry} = await readResponse(await page.request.get(drafts + '?id=' + encodeURIComponent(reopen))));
      if (repair) await verifyRepair(page, entry);
    }
    else {
      assert(!(before.prepared?.consumers || []).some(item => item.armed), 'Use a fresh acceptance profile');
      entry = await saveDraft(page, 'Outputs ' + crypto.randomUUID().slice(0, 8));
      const untouched = await readResponse(await page.request.get(api + 'run'));
      assert.deepEqual(untouched, before, 'Saving a draft does not add, arm, or run a track');
      run = await runFromTimeline(page, entry, starts);
    }
    const blocks = await verifyIndex(page, entry, rawRequests);
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({recipe: entry.id, title: entry.title, revision: entry.revision, run, reopened: Boolean(reopen), repair, blocks}, null, 2));
  } finally { await browser.close(); }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
