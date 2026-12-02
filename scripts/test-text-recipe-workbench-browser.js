'use strict';

// Exercise the compiled Recipe tab against a local Gateway test profile.
// Usage: node scripts/test-text-recipe-workbench-browser.js <loopback origin>
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main() {
  const base = new URL(process.argv[2]);
  assert.equal(base.hostname, '127.0.0.1', 'Provide the origin of an isolated local test profile.');
  const browser = await chromium.launch({channel: process.env.GATEWAY_TEST_BROWSER || 'msedge', headless: true});
  try {
    const page = await browser.newPage({viewport: {width: 1280, height: 840}});
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(new URL('/indexes', base).href, {waitUntil: 'domcontentloaded'});
    const tab = page.locator('#timeline-recipe-tab');
    const workbench = page.frameLocator('#recipe-workbench');
    await tab.click();
    const code = workbench.locator('#recipe');
    const numbered = 'blocks\ntransactions\nnumber by txid from 1 as position\nselect txid position';
    await code.fill(numbered);
    await page.getByRole('tab', {name: 'Index', exact: true}).click();
    await tab.click();
    assert.equal(await code.inputValue(), numbered);

    await workbench.locator('#tutorials-button').click();
    await workbench.locator('.tutorial-link').first().click();
    assert.match(await workbench.locator('#tutorial-code').innerText(), /blocks/);
    await workbench.locator('#tutorials [data-close]').click();
    await workbench.locator('[data-mode=paste]').click();
    const raw = fs.readFileSync(path.join(__dirname, '../experiment-b/fixtures/0.raw'));
    await workbench.locator('#block-hex').fill(raw.toString('hex'));
    await workbench.locator('#validate').click();
    await workbench.locator('#editor-feedback .schema-summary').waitFor();
    await workbench.getByRole('heading', {name: 'Test scope'}).waitFor();
    await workbench.getByRole('button', {name: 'Run test', exact: true}).click();
    await workbench.locator('#result-count').filter({hasText: '1 row'}).waitFor();
    await workbench.getByRole('heading', {name: /Test results/}).waitFor();
    assert.equal(await workbench.locator('#result-rows tbody tr').count(), 1);
    const cells = await workbench.locator('#result-rows tbody tr td').allTextContents();
    assert.equal(cells.at(-1), '1');
    assert(cells.includes('4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b'));
    assert(await workbench.locator('#save-button').isVisible());

    await workbench.locator('[data-view=evidence]').click();
    assert(await workbench.locator('#result-evidence').isVisible());

    const source = '\n' + numbered + '  \n';
    const title = 'Numbering test ' + require('node:crypto').randomUUID().slice(0, 8);
    await code.fill(source);
    const before = await (await page.request.get(new URL('/api/v1/index/run', base).href)).json();
    await workbench.getByRole('button', {name: 'Save recipe', exact: true}).click();
    const dialog = workbench.getByRole('dialog', {name: 'Save recipe'});
    await dialog.getByLabel('Recipe name').fill(title);
    const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/index/recipe-tracks' && r.request().method() === 'POST');
    await dialog.getByRole('button', {name: 'Save recipe', exact: true}).click();
    const saveResponse = await saved;
    assert(saveResponse.ok(), await saveResponse.text());
    const {entry} = await saveResponse.json();
    assert.equal(entry.recipe, source);
    await workbench.locator('#registration-feedback').filter({hasText: title}).waitFor();
    const after = await (await page.request.get(new URL('/api/v1/index/run', base).href)).json();
    assert.deepEqual(after, before, 'Saving a draft leaves the timeline run unchanged');
    await code.fill('blocks\nselect height');
    await workbench.locator('#index-recipes-button').click();
    await workbench.locator('#registered-recipe-list').getByRole('button', {name: new RegExp(title)}).click();
    assert.equal(await code.inputValue(), source);

    const maximize = page.locator('#workspace-inspector-fullscreen');
    await maximize.click();
    assert.equal(await maximize.getAttribute('aria-pressed'), 'true');
    await workbench.locator('#validate').focus();
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.getElementById('workspace-inspector-fullscreen').getAttribute('aria-pressed') === 'false');
    assert.deepEqual(errors, []);
    console.log('Passed Recipe tab navigation, tutorials, test controls, genesis numbering, saved recipe reopening, and pane restoration.');
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
