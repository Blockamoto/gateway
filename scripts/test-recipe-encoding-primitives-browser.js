'use strict';
// Exercise the shipped editor and interpreter. Only the starting scaffold is
// supplied as JSON: every new decoder is selected through the real Function UI.
// No save, indexing, download, or protocol-recognition claim is made here.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const reveal = require('./recipe-browser-disclosure');
const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = process.argv[i + 1];
assert(args.profile && args.out, 'Pass --profile and --out for an isolated compiled review runtime.');
const root = path.resolve(__dirname, '..'), out = path.resolve(args.out);
fs.mkdirSync(out, {recursive: true});
const runtime = JSON.parse(fs.readFileSync(path.resolve(args.profile, 'runtime.json'), 'utf8').replace(/^\uFEFF/, ''));
const origin = new URL(runtime.url).origin;
assert.equal(new URL(origin).hostname, '127.0.0.1');
const pw = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const sha = value => crypto.createHash('sha256').update(value).digest('hex');
const text = value => ({literal: {kind: 'text', text: value}});
const bytes = value => ({literal: {kind: 'bytes', bytes: Buffer.from(value).toString('base64')}});
const call = (name, ...args) => ({call: name, args});
const jsonLiteral = '{"amount":1.20,"tag":"first","tag":"second"}';
const scaffold = JSON.parse(fs.readFileSync(path.join(root, 'recipes/builtins/output-values-scripts.json'), 'utf8'));
const recipe = scaffold.gateway.recipe;
Object.assign(recipe, {id: 'qa-encoding-primitives', name: 'Byte decoding exercises — Block 1 and labelled reference literals', source: 'bitcoin.events', origin: 1});
recipe.tables = [{name: 'decoder_exercises', key: 'ref'}];
const emit = recipe.ordered.steps[0].body[0].body[1];
emit.table = 'decoder_exercises';
emit.expr.object = {
  arc4: call('bytes_concat', bytes(Buffer.from('bbf316e8d940af0ad3', 'hex')), bytes(Buffer.from('Key'))),
  json: call('cbor_item', bytes(Buffer.from(jsonLiteral)), {literal: {kind: 'bool', bool: false}}),
  leb128: call('script_token_at', {field: 'script'}, {literal: {kind: 'uint', uint: '0'}}),
  observed_script: {field: 'script'},
  input_notes: text('LEB128 reads the actual bundled Block 1 output script at byte zero. ARC4 uses the labelled Key/Plaintext reference vector; JSON uses a labelled literal with duplicate tag names and number token 1.20. These are byte decoding exercises, not evidence that Block 1 contains those protocols.')
};
fs.writeFileSync(path.join(out, 'starting-scaffold.json'), JSON.stringify(scaffold, null, 2) + '\n');
const result = {passed: false, compiled: true, checks: [], selections: [], requests: [], blocked: [], errors: [], screens: [], assets: {}};

async function main() {
  const browser = await pw.chromium.launch({headless: true, executablePath: 'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'});
  const context = await browser.newContext({viewport: {width: 1600, height: 1000}, serviceWorkers: 'block', reducedMotion: 'reduce', extraHTTPHeaders: {'X-Gateway-Token': runtime.token}});
  const page = await context.newPage();
  page.setDefaultTimeout(18000);
  page.on('pageerror', error => result.errors.push(error.message));
  const base = '/api/v1/index/recipes', preview = base + '/preview';
  const get = async route => {const response = await context.request.get(origin + route); assert(response.ok(), route); return response.json();};
  const observe = async () => ({run: await get('/api/v1/index/run'), registry: await get(base), download: (await get('/api/v1/network')).block_download || null});
  const shot = async name => {await page.screenshot({path: path.join(out, name + '.png')}); result.screens.push(name + '.png');};
  try {
    result.before = await observe();
    for (const name of ['recipe-flow-program.js', 'recipe-flow-program-editor.js', 'recipe-editor.js', 'recipe-output.js', 'recipe-output-values.js', 'recipe-output-metadata.css']) {
      const response = await context.request.get(origin + '/shell/' + name);
      assert(response.ok(), name);
      const source = sha(fs.readFileSync(path.join(root, 'ui/shell', name)));
      assert.equal(sha(await response.body()), source, 'Compiled/source parity: ' + name);
      result.assets[name] = source;
    }
    await context.route('**/*', route => {
      const request = route.request(), url = new URL(request.url()), entry = {method: request.method(), path: url.pathname};
      if (request.method() === 'POST' && url.pathname === preview) entry.action = request.postDataJSON().action;
      result.requests.push(entry);
      if (url.origin === origin && (request.method() === 'GET' || request.method() === 'POST' && (url.pathname === base + '/validate' || url.pathname === preview && ['describe', 'test'].includes(entry.action)))) return route.continue();
      result.blocked.push(entry); return route.abort();
    });
    await page.goto(origin + '/?resolve=indexes.gateway', {waitUntil: 'domcontentloaded'});
    const frame = page.frameLocator('#indexes-module');
    await frame.locator('#timeline-recipe-tab').click();
    const tab = name => frame.locator('#recipe-tool-tab-' + name).click();
    const raw = frame.locator('[data-recipe=raw]');
    await tab('json');
    await raw.fill(JSON.stringify(scaffold, null, 2));
    await tab('find');
    const finder = frame.locator('.flow-workbar:not([hidden])').getByLabel('Find flow node', {exact: true});
    for (const [previous, next, label] of [
      ['bytes_concat', 'bytes_arc4', 'ARC4 historical transform'],
      ['cbor_item', 'json_item', 'JSON item (UTF-8)'],
      ['script_token_at', 'leb128_u128', 'Unsigned LEB128 (128-bit)']
    ]) {
      await reveal(finder);
      const option = finder.locator('option').filter({hasText: new RegExp('^' + previous + ' · ')});
      assert.equal(await option.count(), 1, 'Unique scaffold node for ' + previous);
      const id = await option.getAttribute('value');
      await finder.selectOption(id);
      const functionPicker = frame.locator('.flow-node-settings:not([hidden]) > label').filter({hasText: /^Function/}).locator('select');
      assert.equal(await functionPicker.inputValue(), previous);
      const target = functionPicker.locator('optgroup[label="Byte formats"] option[value="' + next + '"]');
      assert.equal(await target.count(), 1, next + ' is discoverable in Byte formats');
      assert.match(await target.textContent(), new RegExp(label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
      await functionPicker.selectOption(next);
      assert.equal(await functionPicker.inputValue(), next);
      const inputs = frame.locator('.flow-node-settings:not([hidden]) [data-program-input]');
      assert.equal(await inputs.count(), 2, 'Decoder keeps its two wired inputs');
      for (let index = 0; index < 2; index++) assert(await inputs.nth(index).inputValue(), 'Input remains connected');
      await functionPicker.focus();
      assert(await functionPicker.evaluate(node => node === document.activeElement));
      await shot('function-' + next);
      result.selections.push({node: id, from: previous, to: next, label: await target.textContent()});
      await frame.getByRole('button', {name: 'Close node details', exact: true}).filter({visible: true}).click();
    }
    await tab('json');
    const exact = await raw.inputValue(), authored = JSON.parse(exact).gateway.recipe;
    const calls = [];
    (function visit(value) {if (!value || typeof value !== 'object') return; if (typeof value.call === 'string') calls.push(value.call); Object.values(value).forEach(visit);})(authored.ordered);
    for (const name of ['bytes_arc4', 'json_item', 'leb128_u128']) assert.equal(calls.filter(call => call === name).length, 1, name + ' is in the nested executable draft');
    for (const name of ['bytes_concat', 'cbor_item', 'script_token_at']) assert(!calls.includes(name));
    fs.writeFileSync(path.join(out, 'authored-draft.json'), exact);
    result.checks.push('All three decoder functions were selected from the real Byte formats Function picker, retaining both connected inputs and producing normal nested editable expressions.');
    await tab('file');
    const validateResponse = page.waitForResponse(response => response.url() === origin + base + '/validate' && response.request().method() === 'POST');
    await frame.getByRole('button', {name: 'Validate draft', exact: true}).click();
    const validated = await validateResponse, validation = await validated.json();
    fs.writeFileSync(path.join(out, 'validation.json'), JSON.stringify(validation, null, 2) + '\n');
    assert(validated.ok(), JSON.stringify(validation));
    assert.equal(validation.validated, true);
    result.validation = {validated: validation.validated, json_sha256: validation.json_sha256};
    assert.equal(validation.json_sha256, sha(exact));
    result.checks.push('The real compiler validates the graph-authored draft with its exact JSON digest.');

    await tab('output');
    const output = frame.locator('#recipe-tool-panel-output'), run = output.locator('#recipe-output-run');
    const inventory = await get(preview), block1 = inventory.available_inputs.findIndex(item => item.kind === 'sample' && item.height === 1);
    assert(block1 >= 0, 'Bundled Block 1 is explicitly available.');
    await output.locator('#recipe-output-input').selectOption(String(block1));
    await output.locator('#recipe-output-run:not([disabled])').waitFor();
    const response = page.waitForResponse(response => response.url() === origin + preview && response.request().method() === 'POST' && response.request().postDataJSON().action === 'test');
    await run.click();
    const reply = await (await response).json();
    fs.writeFileSync(path.join(out, 'output-response.json'), JSON.stringify(reply, null, 2) + '\n');
    assert.equal(reply.status, 'ok', JSON.stringify(reply.diagnostics));
    assert.equal(reply.json_sha256, sha(exact));
    assert.equal(reply.inputs.length, 1); assert.equal(reply.inputs[0].height, 1);
    assert.equal(reply.rows.length, 1);
    const row = reply.rows[0], value = JSON.parse(row.value_json);
    assert.equal(row.table, 'decoder_exercises');
    assert.match(value.observed_script.hex, /^41[0-9a-f]+ac$/);
    assert.deepEqual(value.leb128, {state: 'value', reason: '', lo: 65, hi: 0, decimal: '65', consumed: 1, next: 1});
    assert.deepEqual(value.arc4, {state: 'value', bytes: {hex: Buffer.from('Plaintext').toString('hex')}});
    assert.equal(value.json.state, 'value'); assert.equal(value.json.kind, 'object');
    assert.equal(value.json.raw.hex, Buffer.from(jsonLiteral).toString('hex')); assert.equal(value.json.rest.hex, '');
    assert.deepEqual(value.json.pairs.map(pair => [pair.key, Buffer.from(pair.value.hex, 'hex').toString('utf8')]), [['amount', '1.20'], ['tag', '"first"'], ['tag', '"second"']]);
    assert.match(value.input_notes, /labelled/);
    result.output = {status: reply.status, inputs: reply.inputs, stats: reply.stats, row, json_sha256: reply.json_sha256};
    result.checks.push('Actual Block 1 output-script byte 0x41 decodes to 65 (one byte); the explicitly labelled ARC4 vector yields Plaintext; JSON retains duplicate member order and exact number token 1.20.');

    const table = output.locator('section[data-output-table="decoder_exercises"]');
    await table.waitFor();
    const computed = table.locator('tbody tr').first();
    for (const column of ['arc4', 'json', 'leb128']) {
      const cell = computed.locator('td[data-output-column="' + column + '"]');
      const disclosure = cell.locator('details[data-output-value="object"]').first();
      await disclosure.locator(':scope > summary').click();
      await cell.locator('[data-output-member="state"]').waitFor();
      assert.match(await cell.innerText(), /value/);
    }
    const lebCell = computed.locator('td[data-output-column="leb128"]');
    assert.match(await lebCell.locator('[data-output-member="decimal"]').innerText(), /65/);
    await lebCell.scrollIntoViewIfNeeded(); await shot('computed-decoders-desktop');
    const rawDetails = computed.locator('details[data-output-row-json]');
    await rawDetails.locator('summary').click();
    assert.equal(await rawDetails.locator('pre').textContent(), row.value_json);
    await rawDetails.locator('summary').click();
    await page.setViewportSize({width: 390, height: 844});
    await lebCell.scrollIntoViewIfNeeded();
    assert(await output.evaluate(node => node.scrollWidth <= node.clientWidth + 1), 'Output fits the narrow tool pane.');
    const lebSummary = lebCell.locator('details[data-output-value="object"] > summary').first();
    await lebSummary.focus(); assert(await lebSummary.evaluate(node => node === document.activeElement));
    await shot('computed-leb128-narrow');
    await page.keyboard.press('Enter');
    assert.equal(await lebSummary.locator('..').evaluate(node => node.open), false);
    await page.keyboard.press('Enter');
    assert.equal(await lebSummary.locator('..').evaluate(node => node.open), true);
    result.checks.push('Computed objects expand through normal Output disclosures; exact original row JSON is preserved, and narrow keyboard disclosure stays usable without pane overflow.');
    await tab('json'); assert.equal(await raw.inputValue(), exact, 'Inspection preserves the authored draft.');
    result.after = await observe();
    assert.deepEqual(result.after, result.before); assert.deepEqual(result.errors, []); assert.deepEqual(result.blocked, []);
    assert.equal(result.requests.filter(request => request.action === 'test').length, 1);
    result.checks.push('Only one explicit local Output test ran. Draft bytes, saved registry, run state and download counters were preserved; no saves or indexing requests were made.');
    result.passed = true;
    console.log(JSON.stringify({passed: true, checks: result.checks.length, evidence: out}));
  } catch (error) {
    result.error = error.stack;
    await page.screenshot({path: path.join(out, 'failure.png')}).catch(() => {});
    throw error;
  } finally {
    await browser.close();
    fs.writeFileSync(path.join(out, 'result.json'), JSON.stringify(result, null, 2) + '\n');
  }
}
main().catch(error => {console.error(error); process.exitCode = 1;});
