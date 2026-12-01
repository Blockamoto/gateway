'use strict';

// Run against an isolated Gateway profile with selected headers and retained blocks 0 and 1.
// Usage: node scripts/test-text-recipe-track-browser.js <loopback origin>
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

const api = '/api/v1/index/';
const recipes = api + 'recipes/';
const registered = recipes + 'text/registered';
const file = name => path.join(__dirname, '..', name);

function blockFacts(height) {
  const block = fs.readFileSync(file('experiment-b/fixtures/' + height + '.raw'));
  assert.equal(block[80], 1, 'The selected reference block contains one transaction');
  const hash = bytes => crypto.createHash('sha256').update(bytes).digest();
  const bitcoinID = bytes => hash(hash(bytes)).reverse().toString('hex');
  return {height, block_hash: bitcoinID(block.subarray(0, 80)), txid: bitcoinID(block.subarray(81))};
}

async function readResponse(response) {
  const payload = await response.text();
  assert(response.ok(), response.status() + ' ' + response.url() + '\n' + payload);
  return JSON.parse(payload);
}

async function main() {
  const origin = new URL(process.argv[2]).origin;
  assert.equal(new URL(origin).hostname, '127.0.0.1', 'Supply the origin of an isolated local profile');
  const suffix = crypto.randomUUID().slice(0, 8);
  const id = 'preview-tx-locators-' + suffix;
  const title = 'Preview TX ID Locators ' + suffix;
  const facts = [blockFacts(0), blockFacts(1)];
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge', headless: true});
  try {
    const page = await browser.newPage({baseURL: origin, viewport: {width: 1440, height: 960}});
    page.setDefaultTimeout(15000);
    const errors = [];
    const starts = [];
    const trials = [];
    page.on('pageerror', error => errors.push(error.message));
    page.on('request', request => {
      if (request.method() !== 'POST') return;
      const pathname = new URL(request.url()).pathname;
      if (pathname === api + 'run/start') starts.push(request.postDataJSON());
      if (pathname === '/api/run' || (pathname === recipes + 'text' && request.postDataJSON()?.action === 'run')) trials.push(pathname);
    });
    const get = async url => readResponse(await page.request.get(url));
    const postResponse = pathname => page.waitForResponse(response =>
      new URL(response.url()).pathname === pathname && response.request().method() === 'POST');

    const before = await get(api + 'run');
    assert(!before.run || ['complete', 'cancelled'].includes(before.run.state), 'This profile must have no active run');
    const priorSelections = (before.prepared?.consumers || []).filter(c => c.armed);
    assert(priorSelections.every(c => c.recipe && /^preview-tx-locators-[a-f0-9]{8}$/.test(c.index)),
      'Use an isolated profile with no other tracks armed');
    await page.goto('/indexes');
    await page.locator('#timeline-recipe-tab').click();
    const editor = page.frameLocator('#recipe-workbench');
    const code = editor.getByRole('textbox', {name: 'Recipe code'});
    const picker = editor.getByRole('button', {name: 'Index recipes'});
    await picker.click();
    await editor.locator('#index-recipe-list').getByRole('button', {name: 'TX ID Locators', exact: true}).click();
    const shipped = fs.readFileSync(file('recipes/lines/tx-locator.recipe'), 'utf8').replace(/\r\n/g, '\n');
    assert.equal(await code.inputValue(), shipped);
    const source = '# Keep this draft comment and its spacing.  \n\n' +
      shipped.replace(/^recipe tx-locator$/m, 'recipe "' + id + '"').replace(/^name TX ID Locators$/m, 'name ' + title);
    await code.fill(source);
    const savedResponse = postResponse(registered);
    await editor.getByRole('button', {name: 'Register recipe', exact: true}).click();
    const {entry} = await readResponse(await savedResponse);
    assert.equal(entry.id, id);
    const identity = new URLSearchParams({id, revision: entry.revision, semantic_hash: entry.semantic_hash});
    await editor.getByRole('button', {name: 'Save changes', exact: true}).waitFor();
    await code.fill('blocks\nheaders');
    await picker.click();
    await editor.locator('#registered-recipe-list button').filter({hasText: id}).click();
    await editor.getByRole('button', {name: 'Save changes', exact: true}).waitFor();
    assert.equal(await code.inputValue(), source, 'Reopening retains comments, spacing and the final newline');
    assert.deepEqual(trials, [], 'Saving and reopening never run a trial');
    assert.equal((await get(api + 'run')).run?.id, before.run?.id, 'Registration starts no coordinated run');
    const rangeURL = recipes + 'coverage?' + identity + '&from=0&to=1';
    assert.deepEqual((await get(rangeURL)).anchors || [], [], 'Registration commits no block units');

    await page.locator('#timeline-tracks-tab').click();
    const tracks = page.locator('#timeline-tracks-panel');
    await tracks.getByRole('button', {name: 'New index', exact: true}).click();
    await tracks.getByRole('button', {name: 'Use saved recipe', exact: true}).click();
    await tracks.getByRole('combobox', {name: 'Recipe to add'}).selectOption(id);
    assert.equal(await tracks.getByPlaceholder('Name', {exact: true}).inputValue(), title);
    await tracks.getByRole('button', {name: 'Add to timeline', exact: true}).click();
    const row = page.locator('.presentation-row[data-index="' + id + '"]');
    const expand = page.locator('#timeline-collapse');
    if (await expand.getAttribute('aria-expanded') === 'false') await expand.click();
    await row.waitFor();
    for (const previous of priorSelections) {
      const previousArm = page.locator('.presentation-row[data-index="' + previous.index + '"] [data-control=arm]');
      if (await previousArm.getAttribute('aria-pressed') === 'true') await previousArm.click();
    }
    const arm = row.locator('[data-control=arm]');
    assert.equal(await arm.getAttribute('aria-pressed'), 'false');
    await arm.click();
    assert.equal(await arm.getAttribute('aria-pressed'), 'true');
    assert.equal(await row.locator('[data-control=live]').getAttribute('aria-pressed'), 'false');

    const ruler = page.locator('#timeline-ruler');
    await ruler.press('Home');
    await page.getByRole('button', {name: 'Set In point', exact: true}).click();
    await ruler.press('ArrowRight');
    await page.getByRole('button', {name: 'Set Out point', exact: true}).click();
    const plannedResponse = postResponse(api + 'run/plan');
    await page.locator('#timeline-run-start').click();
    const plan = await readResponse(await plannedResponse);
    assert.equal(plan.ready, true, JSON.stringify(plan));
    assert.equal(plan.request.in, 0);
    assert.equal(plan.request.out, 1);
    const selected = plan.request.consumers.filter(c => c.armed);
    assert.deepEqual(selected.map(c => c.index), [id], 'Review must select only the new track');
    assert.equal(selected[0].recipe, true);
    assert.equal(selected[0].live, false);
    const review = page.getByRole('dialog', {name: 'Choose where indexing starts'});
    await review.waitFor();
    assert.equal(starts.length, 0, 'Registration, track placement, arming and first review start no work');
    const confirmedPlan = postResponse(api + 'run/plan');
    const startedResponse = postResponse(api + 'run/start');
    await review.getByRole('button', {name: 'Start at Block 0'}).click();
    const confirmed = await readResponse(await confirmedPlan);
    const {run} = await readResponse(await startedResponse);
    assert.equal(starts.length, 1);
    assert.equal(starts[0].plan_id, confirmed.plan_id);
    assert.equal(run.request.in, 0);
    assert.equal(run.request.out, 1);
    const deadline = Date.now() + 60000;
    let result = run;
    while (!['complete', 'complete_with_errors', 'failed', 'paused', 'cancelled'].includes(result.state)) {
      assert(Date.now() < deadline, 'Run timed out: ' + JSON.stringify(result.consumers));
      await new Promise(resolve => setTimeout(resolve, 300));
      result = (await get(api + 'run')).run;
      assert.equal(result.id, run.id);
    }
    assert.equal(result.state, 'complete', JSON.stringify(result.consumers));
    const coverage = await get(rangeURL);
    assert.equal(coverage.recipe_revision, entry.revision);
    assert.equal(coverage.semantic_hash, entry.semantic_hash);
    assert.deepEqual(coverage.anchors, facts.map(({height, block_hash}) => ({height, block_hash})));

    await row.getByRole('button', {name: title, exact: true}).click();
    const output = tracks.locator('.presentation-editor').filter({has: page.getByRole('button', {name: 'Read committed output'})});
    for (const fact of facts) {
      await output.getByRole('spinbutton', {name: 'Output block height'}).fill(String(fact.height));
      await output.getByRole('button', {name: 'Read committed output', exact: true}).click();
      await output.locator('pre').filter({hasText: fact.txid}).waitFor();
      const block = JSON.parse(await output.locator('pre').innerText());
      assert.equal(block.revision, entry.revision);
      assert.equal(block.semantic_hash, entry.semantic_hash);
      assert.equal(block.state, 'covered');
      assert.equal(block.selected_block_hash, fact.block_hash);
      assert.equal(block.row_count, 1);
      assert.deepEqual(JSON.parse(block.rows[0].key), ['transactions', fact.txid]);
      assert.deepEqual(block.rows[0].value, {...fact, tx_index: 0, ref: '0.' + fact.height});
    }
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({recipe: id, title, revision: entry.revision, run: result.id, state: result.state, blocks: facts}, null, 2));
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
