'use strict';
// node scripts/test-table-index-issuance.js
// Load the unmodified offline worker. All template JavaScript runs in QuickJS.
const assert = require('node:assert/strict');
const { createHash, webcrypto } = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const template = require('../examples/table-index-issuance.json');
const worker = vm.createContext({
  performance, TextEncoder, TextDecoder, setTimeout, clearTimeout, atob, btoa, URL, crypto: webcrypto
});
worker.self = worker;
worker.importScripts = (...urls) => {
  for (const url of urls) {
    assert.match(url, /^\/shell\/table-[a-z]+\.js$/);
    const file = path.join(__dirname, '../ui', url);
    vm.runInContext(fs.readFileSync(file, 'utf8'), worker, { filename: file });
  }
};
worker.importScripts('/shell/table-worker.js');
async function request(action, params) {
  let answer;
  worker.postMessage = data => { answer = structuredClone(data); };
  await worker.onmessage({ data: { id: 1, action, ...params } });
  assert.ifError(answer.error);
  return answer.result;
}

const supply = 2099999997690000n;
const evaluate = (book, scope, rows) => request('evaluate', { book, scope, rows });
const blank = (book, scope) => Object.fromEntries(book.formulas.filter(f => f.scope === scope)
  .map(f => [f.source.split(' = ')[0], null]));

// Build independent boundary vectors using integer division. Decode names in
// the opposite direction, following v0.7.9:sat_name_077.go.
async function checkSchedule(book) {
  const vectors = [];
  let before = 0n, reward = 5000000000n;
  for (let era = 0; era < 33; era++) {
    const offsets = new Set([0, 1, 209999]);
    if (era === 0) offsets.add(2016);
    if (era === 18) offsets.add(3891094 - 18 * 210000);
    for (const offset of offsets) {
      const height = era * 210000 + offset;
      const rarity = height === 0 ? 'mythic' : height % 1260000 === 0 ? 'legendary' :
        height % 210000 === 0 ? 'epic' : height % 2016 === 0 ? 'rare' : 'uncommon';
      vectors.push({ height, reward, first: before + BigInt(offset) * reward, rarity });
    }
    before += reward * 210000n;
    reward /= 2n;
  }
  assert.equal(reward, 0n);
  assert.equal(before, supply);
  const rows = vectors.map(({ height, reward }) => ({ position: height, data: { height, subsidy_sats: reward } }));
  const results = await evaluate(book, 'blocks', rows);
  assert.equal(results.length, vectors.length);
  for (const [i, { first, height, reward, rarity }] of vectors.entries()) {
    const result = results[i], name = result['First sat name'];
    assert.match(name, /^[a-z]{1,11}$/);
    let value = 0n;
    for (const ch of name) value = value * 26n + BigInt(ch.charCodeAt(0) - 96);
    assert.equal(supply - value, first);
    assert.deepEqual(result, {
      'Sats issued before': first, 'First sat': first, 'Last sat': first + reward - 1n,
      'First sat rarity': rarity, 'First sat name': name,
      'First sat decimal': height + '.0',
      'First sat degree': Math.floor(height / 1260000) + '°' + (height % 210000) + '′' + (height % 2016) + '″0‴',
      'First sat percentile': Number(first) / Number(supply - 1n) * 100 + '%'
    }, 'Scheduled issuance at ' + height);
  }

  // Fixed release cases from v0.7.9:sat_properties_077_test.go.
  assert.equal(results[0]['First sat name'], 'nvtdijuwxlp');
  assert.equal(results[0]['First sat degree'], '0°0′0″0‴');
  assert.equal(results.at(-1)['First sat name'], 'a');
  assert.equal(results.at(-1)['First sat degree'], '5°209999′1007″0‴');
  assert.equal(results.at(-1)['First sat percentile'], '100%');
  const end = await evaluate(book, 'blocks', [
    { data: { height: 6930000, subsidy_sats: 0 } },
    { data: { height: 2147483647, subsidy_sats: 0 } },
    { data: { height: null, subsidy_sats: null } }
  ]);
  const empty = blank(book, 'blocks');
  assert.deepEqual(end, [{ ...empty, 'Sats issued before': supply }, { ...empty, 'Sats issued before': supply }, empty]);

  const helpers = { ...book, formulas: [
    'Named sat = SAT_NAME(SATS_BEFORE_HEIGHT(3891094) + 16797)',
    'Named rarity = SAT_RARITY(3891094, 16797)',
    'First fraction = SAT_PERCENTILE(1)',
    'Outside = SAT_RARITY(6929999, 1)',
    'After = SAT_NAME(2099999997690000)',
    'Before = SAT_PERCENTILE(-1)'
  ].map(source => ({ scope: 'blocks', source })) };
  const [check] = await evaluate(helpers, 'blocks', [{ data: {} }]);
  assert.deepEqual(check, {
    'Named sat': 'satoshi', 'Named rarity': 'common', 'First fraction': '0.000000000000047619047671428595%',
    Outside: null, After: null, Before: null
  });
}

function outputRows(height, subsidy, amounts, coinbase = true) {
  const ordered = { value_sats: amounts.slice(0, -1) };
  const refs = { 'parent_block.height': height, 'parent_block.subsidy_sats': subsidy, 'parent_tx.coinbase': coinbase };
  return amounts.map((value_sats, position) => ({ data: { value_sats }, position, ordered, refs }));
}

async function checkOutputs(book) {
  const empty = blank(book, 'outputs'), zero = { ...empty, 'Issued sats': 0n };
  const segment = (start, offset, length) => ({
    'Issued sats': length, 'Subsidy offset': offset,
    'Issued range start': start, 'Issued range end (exclusive)': start + length, 'Issued range output offset': 0n
  });
  // A mixed output receives only the tail of the subsidy. Later outputs
  // receive no new sats. Original sibling order survives a reversed view.
  const rows = outputRows(1, 5000000000n, [0, 1000, 4999999007, 85]);
  assert.deepEqual(await evaluate(book, 'outputs', rows.reverse()), [
    zero, segment(5000001000n, 1000n, 4999999000n), segment(5000000000n, 0n, 1000n), zero
  ]);
  const incomplete = outputRows(1, 5000000000n, [10, 20])[1];
  delete incomplete.ordered;
  assert.deepEqual(await evaluate(book, 'outputs', [
    incomplete, outputRows(1, 5000000000n, [null, 10])[1],
    ...outputRows(1, 5000000000n, [null]), ...outputRows(1, 5000000000n, [10], false),
    ...outputRows(1, 5000000000n, [10], null), ...outputRows(1, 5000000000n, [100]),
    ...outputRows(6929999, 1, [2, 50]), ...outputRows(6930000, 0, [100])
  ]), [empty, empty, empty, empty, empty, segment(5000000000n, 0n, 100n), segment(supply - 1n, 0n, 1n), zero, zero]);

  const { decode } = require('./test-table-match-real.js');
  const ref = require('../testdata/table-header-reference-079.json').rows.find(r => r.height === 792435);
  const body = fs.readFileSync(path.join(__dirname, '../docs/bitmap-evidence/genesis-block.raw'));
  const block = decode(body, ref.height, ref.block_hash);
  const amounts = block.outputs.filter(o => o.tx_index === 0).map(o => o.value_sats);
  assert.deepEqual(amounts, [650944812n, 0n]);
  const first = 210000n * (5000000000n + 2500000000n + 1250000000n) + (792435n - 630000n) * 625000000n;
  assert.deepEqual(await evaluate(book, 'outputs', outputRows(ref.height, 625000000n, amounts)),
    [segment(first, 0n, 625000000n), zero]);
}

async function checkSavedGenesis(book) {
  global.window = global;
  for (const script of ['bitcoin-sheet', 'table-expressions', 'table-derived']) require('../ui/shell/' + script + '.js');
  const { columns } = GatewayBitcoinFormulas.create(GatewayBitcoinSheet, GatewayExpressions);
  const plan = GatewayExpressions.compile({ ...book, columns });
  const { decode } = require('./test-table-match-real.js');
  const raw = fs.readFileSync(path.join(__dirname, '../experiment-b/fixtures/0.raw'));
  const ref = require('../testdata/table-header-reference-079.json').rows[0];
  const { transactions, outputs, transaction_count, previous_hash } = decode(raw, 0, ref.block_hash);
  const header = { ...ref, transaction_count, previous_hash, length: raw.length };
  Object.assign(transactions[0], { offset: 81, length: raw.length - 81, stripped_size: raw.length - 81, coinbase: true });
  const length = 9 + outputs[0].script_pubkey.length / 2;
  Object.assign(outputs[0], { length, offset: raw.length - 4 - length });
  const revision = createHash('sha256').update(raw).digest('hex');
  const scan = (method, args = {}) => request('scan:' + method, { revision, ...args });
  await scan('start', { mode: 'fields', book, columns, expected: plan.fingerprint, from: 0, to: 0 });
  await scan('block', { header, selected: header.block_hash, parts: { transactions, outputs } });
  assert.deepEqual((await scan('finish')).tables, { blocks: 1, outputs: 1 });
  const snapshot = JSON.parse(new TextDecoder().decode(await scan('snapshot')));
  assert.equal(snapshot.tables.blocks.fields['First sat name'][0], 'nvtdijuwxlp');
  const fields = snapshot.tables.outputs.fields;
  assert.deepEqual(fields['Issued range start'][0], { $integer: '0' });
  assert.deepEqual(fields['Issued range end (exclusive)'][0], { $integer: '5000000000' });
}

async function main() {
  assert.equal(template.functions.length, template.descriptions.length);
  assert(template.descriptions.every(s => typeof s === 'string' && s.trim()));
  const external = await request('validate', { sources: template.functions });
  const book = { functions: [], external, formulas: template.formulas };
  await checkSchedule(book);
  await checkOutputs(book);
  await checkSavedGenesis(book);
  console.log('PASS Sat issuance in the Table worker across 33 subsidy eras, Ord vectors, coinbase splits, missing inputs, block 792435 and a Genesis snapshot.');
}
main().catch(error => { console.error(error); process.exitCode = 1; });
