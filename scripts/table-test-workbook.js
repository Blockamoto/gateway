'use strict';
const assert = require('node:assert/strict');
const { createHash, webcrypto } = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const root = path.join(__dirname, '..');
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');

global.window = global;
for (const script of ['bitcoin-sheet', 'table-expressions', 'table-derived']) require('../ui/shell/' + script + '.js');
const { columns } = GatewayBitcoinFormulas.create(GatewayBitcoinSheet, GatewayExpressions);

// Only the message port and local script loader are emulated. The JS source in
// the template always runs through the editor's own validator and QuickJS.
const worker = vm.createContext({
  TextEncoder, TextDecoder, performance, setTimeout, clearTimeout, atob, btoa, URL, crypto: webcrypto
});
worker.self = worker;
worker.importScripts = (...urls) => {
  for (const url of urls) {
    assert.match(url, /^\/shell\/table-[a-z]+\.js$/);
    const file = path.join(root, 'ui', url);
    vm.runInContext(fs.readFileSync(file, 'utf8'), worker, { filename: file });
  }
};
worker.importScripts('/shell/table-worker.js');
let id = 0;
async function request(action, args) {
  let reply;
  worker.postMessage = message => { reply = structuredClone(message); };
  await worker.onmessage({ data: { id: ++id, action, ...args } });
  assert.equal(reply.id, id);
  if(reply.childCapacity)throw Object.assign(Error(reply.error),{childCapacity:reply.childCapacity});
  assert.ifError(reply.error);
  return reply.result;
}


async function prepare(recipe) {
  const external = await request('validate', { sources: recipe.functions });
  const config = { functions: [], external, formulas: recipe.formulas };
  const engine = GatewayExpressions.compile({ ...config, columns });
  for (const field of engine.fields) {
    for (const ref of field.references) {
      if (field.children.some(c=>c.ref===ref)) continue;
      const scope = ref.startsWith('parent_block.') ? 'blocks' :
        ref.startsWith('parent_tx.') ? 'transactions' : field.scope;
      assert(columns[scope].includes(ref.split('.').at(-1)) ||
        engine.fields.some(other => other.scope === scope && other.name.toLowerCase() === ref), field.name + ' uses ' + ref);
    }
  }
  const evaluate = (scope, rows, cellErrors = false) => request('evaluate', { book: config, scope, rows, cellErrors });
  return { engine, book: recipe, config, evaluate };
}

module.exports = { root, request, prepare, sha256, columns };
