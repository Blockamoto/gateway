'use strict';

const assert = require('node:assert/strict');
require('../ui/shell/index-recipe-tracks.js');

class Node {
  constructor(tag) {
    this.tagName = tag;
    this.children = [];
    this.value = '';
    this.disabled = false;
    this.textContent = '';
    this.style = {};
    this.attributes = {};
    this.events = {};
  }
  append(...values) { this.children.push(...values); }
  replaceChildren(...values) { this.children = values; }
  setAttribute(name, value) { this.attributes[name] = value; }
  addEventListener(name, listener) { this.events[name] = listener; }
}

function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

const flush = () => new Promise(resolve => setImmediate(resolve));

(async () => {
  const controls = new Node('div');
  const doc = { createElement: tag => new Node(tag), defaultView: { fetch() {} } };
  const summaries = ['alpha', 'beta', 'gamma', 'delta'].map(id => ({
    recipe: { id, name: id }, revision: id + '-revision',
    semantic_hash: id + '-semantic', validated: true, runnable: true
  }));
  const details = new Map();
  const outputReads = [];
  const transport = {
    getRecipeSelection: () => false,
    getRecipeLive: () => false,
    getRecipeRebuild: () => false
  };
  const api = async path => {
    if (path === 'recipes') return summaries;
    const id = new URLSearchParams(path.split('?')[1]).get('id');
    const request = deferred();
    details.set(id, request);
    return request.promise;
  };
  const fetcher = async url => {
    const query = new URL(url, 'http://localhost').searchParams;
    outputReads.push(Object.fromEntries(query));
    return { ok: true, text: async () => JSON.stringify({
      state: 'covered', height: Number(query.get('height')),
      revision: query.get('revision'), semantic_hash: query.get('semantic_hash'),
      unit: 'committed-alpha-unit', row_count: 1, rows: [{ key: 'saved', value: 42 }]
    }) };
  };
  GatewayRecipeTracks.mount({ document: doc, controls, api, transport, fetcher });
  await flush();

  const panel = controls.children[0];
  const select = panel.children[2], revision = panel.children[5], semantic = panel.children[6];
  const output = panel.children[7], status = panel.children[8], result = panel.children[9];
  const height = output.children[0], query = output.children[1], destination = output.children[5];
  const choose = id => { select.value = id; select.events.change(); };
  const full = id => ({ ...summaries.find(item => item.recipe.id === id),
    recipe: { id, name: id, source: 'bitcoin.transaction', history: 'sparse' } });

  assert.equal(query.disabled, true, 'no selected definition cannot read output');
  choose('alpha');
  assert.equal(query.disabled, true, 'summary selection waits for its definition');
  for (const [input, value] of [[height, '1'], [revision, 'alpha-revision'],
    [semantic, 'alpha-semantic'], [destination, 'pending-filter']]) {
    input.value = value;
    input.events.input();
    assert.equal(query.disabled, true, 'form edits must not enable output while detail is pending');
  }
  assert.equal(outputReads.length, 0, 'selecting and editing starts no output read');
  details.get('alpha').resolve(full('alpha'));
  await flush();
  assert.equal(query.disabled, false, 'matching detail enables output');
  await query.events.click();
  assert.equal(outputReads.length, 1);
  assert.deepEqual(outputReads[0], {
    id: 'alpha', revision: 'alpha-revision', semantic_hash: 'alpha-semantic', height: '1'
  });
  assert.match(status.textContent, /Covered block.*1 committed row/);
  assert.equal(JSON.parse(result.textContent).rows[0].value, 42);

  const alpha = summaries.find(item => item.recipe.id === 'alpha');
  alpha.recipe.source = 'bitcoin.events';
  alpha.recipe.history = 'ordered';
  choose('alpha');
  assert.equal(panel.children[10].hidden, true, 'ordered event state has no sparse range export');
  assert.equal(panel.children[3].children[3].hidden, false, 'ordered event state exposes reviewed rebuild');
  alpha.recipe.history = 'sparse';
  choose('alpha');
  assert.equal(panel.children[10].hidden, false, 'sparse event rows retain range export');
  assert.equal(panel.children[3].children[3].hidden, true, 'sparse event rows are not ordered rebuilds');

  choose('beta');
  choose('gamma');
  details.get('beta').resolve(full('beta'));
  await flush();
  assert.equal(select.value, 'gamma');
  assert.equal(revision.value, 'gamma-revision');
  assert.equal(query.disabled, true, 'a stale selection response cannot enable the current summary');
  assert.equal(result.textContent, '', 'old committed output was invalidated');
  details.get('gamma').reject(new Error('controlled detail unavailable'));
  await flush();
  assert.match(status.textContent, /Recipe definition: controlled detail unavailable/);
  assert.equal(query.disabled, true, 'failed detail leaves output disabled');
  height.events.input();
  assert.equal(query.disabled, true, 'editing after a failed load still cannot read output');

  choose('delta');
  details.get('delta').resolve({ ...full('delta'), revision: 'different-revision' });
  await flush();
  assert.match(status.textContent, /Recipe identity changed/);
  assert.equal(query.disabled, true, 'mismatched detail cannot enable output');
  semantic.events.input();
  assert.equal(query.disabled, true, 'editing does not promote a mismatched definition');

  choose('beta');
  const staleBeta = details.get('beta');
  choose('');
  staleBeta.resolve(full('beta'));
  await flush();
  assert.equal(query.disabled, true, 'a detail arriving after deselection cannot enable output');
  assert.equal(outputReads.length, 1, 'stale or failed definition loads initiate no output reads');

  console.log('Recipe tracks readiness PASS: pending edits, matching output read, stale selection, failed and mismatched definitions.');
})().catch(error => { console.error(error); process.exitCode = 1; });
