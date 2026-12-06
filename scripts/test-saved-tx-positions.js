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

async function groupedSearch() {
  const vials = Array.from({length: 25}, (_, i) => vial('values_' + i, 'output', 'decoded_output'));
  const entries = [recipe('many', '1', ...vials), recipe('many', '2', ...vials.slice(0, 2)), second];
  const hit = position(8, 3);
  const replies = [], progress = [];
  const read = async url => {
    if (url === '/api/v1/index/recipe-tracks') return {recipes: entries};
    const q = new URL(url, 'http://localhost').searchParams;
    replies.push(q);
    const index = q.get('index'), revision = q.get('revision'), bottles = q.getAll('bottle');
    if (bottles.length === 1) return result(hit);
    return {index, revision, results: bottles.map(bottle => ({
      bottle, result: bottle === 'values_7' ? {...result(), covered: 100, missing: 1, first_missing: 90} : result(hit)
    }))};
  };
  const found = await findTransaction(txid, read, (n, total, s) => progress.push([n, total, s.bottle]));
  assert.deepEqual(replies.map(q => q.getAll('bottle').length), [12, 12, 1, 2, 1]);
  const expected = entries.flatMap(e => e.bottles.map(b => [e.id, e.revision, b.id]));
  assert.deepEqual(replies.flatMap(q => q.getAll('bottle').map(b => [q.get('index'), q.get('revision'), b])), expected);
  for (const q of replies) {
    for (const [k, v] of Object.entries({value: txid, field: '@source_txid', distinct: 'transaction', limit: '200', offset: '0'}))
      assert.deepEqual(q.getAll(k), [v]);
  }
  assert.deepEqual(progress, expected.map(([, , b], i) => [i + 1, expected.length, b]));
  assert.equal(found.checked, expected.length);
  assert.equal(found.incomplete, true);
  assert.equal(found.reports[7].partial, true);
  assert.match(found.reports[7].coverage, /first gap at 90/);
  assert.equal(found.positions.length, 1);
  assert.deepEqual(Array.from(found.positions[0].sources, s => [s.id, s.revision, s.bottle]),
    expected.filter((_, i) => i !== 7));

  const pair = entries[1], names = pair.bottles.map(b => b.id);
  const batch = () => ({index: pair.id, revision: pair.revision, results: names.map(bottle => ({bottle, result: result(hit)}))});
  for (const fail of [
    () => { throw Error('Unsupported grouped lookup'); },
    d => { d.revision = first.revision; },
    d => { d.index = 'other'; },
    d => { d.results.reverse(); },
    d => { d.results.pop(); },
    d => { d.results[1].result.snapshot = 'bad'; },
    d => { d.results[1].result.field_present = false; },
    d => { d.results[1].result.missing = -1; },
    d => { d.results[1].result.matches = [position(101, 0)]; }
  ]) {
    const calls = [], counts = [];
    const retried = await findTransaction(txid, async url => {
      if (url === '/api/v1/index/recipe-tracks') return {recipes: [pair]};
      const ids = new URL(url, 'http://localhost').searchParams.getAll('bottle');
      calls.push(ids);
      if (ids.length > 1) {
        const data = batch();
        fail(data);
        return data;
      }
      if (ids[0] === names[1]) throw Error('Unreadable collection');
      return result(position(9, 1));
    }, n => counts.push(n));
    assert.deepEqual(calls, [names, [names[0]], [names[1]]]);
    assert.deepEqual(counts, [1, 2]);
    assert.equal(retried.checked, 2);
    assert.equal(retried.incomplete, true);
    assert.equal(retried.reports[1].error, 'Unreadable collection');
    assert.deepEqual(Array.from(retried.positions, p => p.row.height), [9]);
  }

  const abort = Object.assign(Error('Cancelled'), {name: 'AbortError'});
  let count = 0;
  await assert.rejects(findTransaction(txid, async url => {
    if (url === '/api/v1/index/recipe-tracks') return {recipes: [pair, second]};
    count++;
    throw abort;
  }), error => error === abort);
  assert.equal(count, 1);
  const conflict = batch();
  conflict.results[1].result = result(position(8, 4, 'd'.repeat(64)));
  const stale = await findTransaction(txid, async url =>
    url === '/api/v1/index/recipe-tracks' ? {recipes: [pair]} : conflict);
  assert.equal(stale.conflict, true);
  assert.equal(stale.positions.length, 0);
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
  await groupedSearch();
  console.log('Saved transaction position checks passed.');
}
main().catch(error => { console.error(error); process.exitCode = 1; });
