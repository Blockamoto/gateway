'use strict';
// Run from any directory with node scripts/test-saved-tx-positions.js.
// Only the collection descriptor and saved-index reader are faked.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const browser = path.resolve(__dirname, '../ui/shell/collection-browser.js');
const sandbox = {URLSearchParams, GatewayCollections: {describe: entry => entry.bottles}};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(browser, 'utf8'), sandbox, {filename: browser});
const {findTransaction} = sandbox.GatewayCollectionBrowser;
const txid = 'ab'.repeat(32);
const vial = (id, level, source) => ({id, level, source, label: 'Saved ' + id, steps: []});
const recipe = (id, char, ...bottles) => ({
  id, revision: char.repeat(64), title: 'Recipe ' + id, kind: 'alchemy',
  coverage: [{start_height: 0, end_height: 100}], bottles
});
const first = recipe('one', '1', vial('ids', 'tx', 'txid'), vial('counts', 'block', 'tx_count'));
const second = recipe('two', '2', vial('payments', 'output', 'decoded_output'));
const position = (height, tx_index, hash = height.toString(16).padStart(64, '0')) =>
  ({txid, height, tx_index, block_hash: hash, unit:'8'.repeat(64)});
const result = (...matches) => ({
  distinct: 'transaction', total: matches.length, matches, snapshot: 'b'.repeat(64),
  from: 0, to: 100, covered: 101, missing: 0, field_present: true
});

function fixture(recipes, replies) {
  const requests = [];
  async function read(url) {
    const {pathname, searchParams: query} = new URL(url, 'http://localhost');
    if (pathname === '/api/v1/index/recipe-tracks') return {recipes};
    requests.push({pathname, query});
    const reply = replies[query.get('bottle')];
    if (reply instanceof Error) throw reply;
    return reply;
  }
  // Check requests outside read(). A normal failed source is intentionally
  // caught by the app and must not hide a broken test assertion.
  function verify() {
    assert.deepEqual(requests.map(r => r.query.get('bottle')).sort(), Object.keys(replies).sort());
    for (const {pathname, query} of requests) {
      assert.equal(pathname, '/api/v1/index/lookup');
      const owner = recipes.find(e => e.bottles.some(b => b.id === query.get('bottle')));
      assert.equal(query.get('index'), owner.id);
      assert.equal(query.get('revision'), owner.revision);
      assert.equal(query.get('value'), txid);
      assert.equal(query.get('field'), '@source_txid');
      assert.equal(query.get('distinct'), 'transaction');
    }
  }
  return {read, verify};
}

async function search(recipes, replies) {
  const mock = fixture(recipes, replies);
  const found = await findTransaction(' ' + txid.toUpperCase() + ' ', mock.read);
  mock.verify();
  assert.equal(found.checked, Object.keys(replies).length);
  // Convert the VM's arrays/objects to the host realm for deep comparisons.
  return JSON.parse(JSON.stringify(found));
}

async function main() {
  const early = position(7, 1), late = position(94, 0);
  const ignored = [
    {...recipe('legacy', '3', vial('legacy', 'tx', 'txid')), kind: 'other'},
    {...recipe('draft', '4', vial('draft', 'tx', 'txid')), coverage: []}
  ];
  const found = await search([first, ...ignored, second], {
    ids: result(late, early), payments: result(early)
  });
  assert.equal(found.incomplete, false);
  assert.equal(found.conflict, false);
  assert.deepEqual(found.positions.map(p => p.row), [early, late]);
  assert.deepEqual(found.positions[0].sources.map(s => [s.title, s.collection, s.revision]).sort(), [
    [first.title, 'Saved ids', first.revision], [second.title, 'Saved payments', second.revision]
  ]);
  assert.equal(found.positions[1].sources.length, 1);
  assert.equal(found.positions[1].sources[0].id, first.id);

  const empty = await search(ignored, {});
  assert.deepEqual(empty.positions, []);
  const none = await search([first], {ids: result()});
  assert.deepEqual(none.positions, []);
  assert.equal(none.incomplete, false);

  // Gaps, missing columns, partial pages and read failures must not erase
  // valid evidence from an independent recipe or imply a complete search.
  for (const partial of [
    {...result(), covered: 100, missing: 1, first_missing: 5},
    {...result(), field_present: false},
    {...result(early), total: 201},
    Error('Saved data unavailable')
  ]) {
    const mixed = await search([first, second], {ids: partial, payments: result(late)});
    assert.equal(mixed.incomplete, true);
    assert.equal(mixed.conflict, false);
    assert.deepEqual(mixed.positions.at(-1).row, late);
    assert.equal(mixed.positions.length, 1 + (partial.matches?.length || 0));
  }

  for (const bad of [
    {...early, txid: 'c'.repeat(64)}, {...early, height: 101},
    {...early, block_hash: 'stale'}, {...early, tx_index: -1}, {...early, tx_index: 1.25}
  ]) {
    const forged = await search([first], {ids: result(late, bad)});
    assert.equal(forged.incomplete, true);
    assert.deepEqual(forged.positions, []);
  }
  for (const from of [undefined, -1, 3.5]) {
    const rejected = await search([first], {ids: {...result(early), from}});
    assert.equal(rejected.incomplete, true);
    assert.deepEqual(rejected.positions, []);
  }
  const invalid = fixture([first], {});
  await assert.rejects(findTransaction('xyz', invalid.read), /transaction ID/i);
  invalid.verify();

  // A disagreement at one height invalidates even unrelated positions,
  // including when the two records name different transaction indexes.
  for (const n of [1, 2]) {
    const stale = await search([first, second], {
      ids: result(early, late), payments: result(position(7, n, 'd'.repeat(64)))
    });
    assert.equal(stale.conflict, true);
    assert.equal(stale.incomplete, true);
    assert.deepEqual(stale.positions, []);
  }

  const abort = Object.assign(Error('Cancelled'), {name: 'AbortError'});
  const stopped = fixture([first, second], {ids: abort});
  await assert.rejects(findTransaction(txid, stopped.read), error => error === abort);
  stopped.verify();
  console.log('Saved transaction position checks passed.');
}
main().catch(error => { console.error(error); process.exitCode = 1; });
