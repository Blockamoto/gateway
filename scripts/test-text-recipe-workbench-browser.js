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
    await page.locator('#timeline-tracks-tab').click();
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
    await workbench.locator('#run').click();
    await workbench.locator('#result-count').filter({hasText: '1 row'}).waitFor();
    assert.equal(await workbench.locator('#result-rows tbody tr').count(), 1);
    const cells = await workbench.locator('#result-rows tbody tr td').allTextContents();
    assert.equal(cells.at(-1), '1');
    assert(cells.includes('4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b'));
    assert(await workbench.locator('#save-button').isVisible());

    await workbench.locator('#index-recipes-button').click();
    await workbench.locator('#index-recipe-list').getByRole('button', {name: 'Sats · current output ranges', exact: true}).click();
    assert.match(await code.inputValue(), /^\s*recipe\s/m);
    assert.equal(await workbench.locator('#range-start').inputValue(), '0');
    assert.equal(await workbench.locator('#range-end').inputValue(), '1');
    await workbench.locator('#range-start').fill('');
    await workbench.locator('#validate').click();
    await workbench.locator('#editor-feedback .schema-summary').waitFor();
    await workbench.locator('#range-start').fill('0');
    await workbench.locator('#run').click();
    await workbench.locator('#result-actions').waitFor({state: 'hidden'});
    assert(await workbench.locator('#pagination').isHidden());
    assert(await workbench.locator('#result-rows tbody tr').count() > 0);
    await workbench.locator('[data-view=evidence]').click();
    assert(await workbench.locator('#result-evidence').isVisible());

    const maximize = page.locator('#workspace-inspector-fullscreen');
    await maximize.click();
    assert.equal(await maximize.getAttribute('aria-pressed'), 'true');
    await workbench.locator('#validate').focus();
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => document.getElementById('workspace-inspector-fullscreen').getAttribute('aria-pressed') === 'false');
    assert.deepEqual(errors, []);
    console.log('Passed Recipe tab navigation, tutorials, genesis transaction numbering, Sats trial results, and pane restoration.');
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
