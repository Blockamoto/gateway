'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs = require('node:fs'), path = require('node:path');
require('../ui/shell/recipe-flow-program.js');
require('../ui/shell/recipe-ord-flow.js');
const P = globalThis.GatewayRecipeFlowProgram;

// Generated from recipeInscriptionParentLookupBindings080. Changing any of
// these contracts requires reviewing the new public/native bundle together.
const reviewedBindings = [
  {
    "name": "ordinary_parent_retained_raw",
    "source": "bitcoin.inscription_parent",
    "provider": "retained-raw",
    "revision": "39e9b4d2f3da0dc029b849ecca42520175c9e28911b0baf9dda76367edb51f76",
    "semantic_hash": "77a285db5580e3b35e1dee1a17b735656bf77e2e60308f2b0983b85ffca0942f",
    "key": "inscription_pair",
    "type": "inscription_parent"
  },
  {
    "name": "ordinary_parent_tx_locators",
    "source": "bitcoin.inscription_parent",
    "provider": "tx-locators",
    "revision": "fd5bc22c63bed13743da908e1cbdb08dd81cc7992e30858ee670c04b7bd7c1ec",
    "semantic_hash": "13f7db707a20e0a56f29d8f393d3ff55dfd7329b5cd324b46f8ec14977ac0c81",
    "key": "inscription_pair",
    "type": "inscription_parent"
  },
  {
    "name": "ordinary_parent_txio_links",
    "source": "bitcoin.inscription_parent",
    "provider": "txio-links",
    "revision": "026516345f2d443e8577eef75e26d80b6c0e01f0e2dbd5145e439329549b0b02",
    "semantic_hash": "8f6c303964e443f35353bef9b5a2f63113587bb604689028b43e0f4710702af2",
    "key": "inscription_pair",
    "type": "inscription_parent"
  }
];
const bindings = process.argv[2] ? JSON.parse(fs.readFileSync(process.argv[2], 'utf8')) : reviewedBindings;
if (!Array.isArray(bindings) || bindings.length !== 3) throw Error('Three reviewed V4 parent lookup bindings are required.');
const inventory = globalThis.GatewayOrdFlow.inventoryDefinition();
const graph = P.fromDefinition(inventory);
graph.nodes.find(n => n.kind === 'table' && n.table === 'diagnostics').enabled = false;
const producer = P.compile(inventory, graph);
for (const provider of ['retained-raw', 'tx-locators', 'txio-links']) {
  const consumer = D.read(fs.readFileSync(path.resolve(__dirname, '../recipes/builtins/bitmap-parcels-standard-v1-' + provider + '.json'), 'utf8'));
  const binding = bindings.find(b => b.provider === provider);
  if (!binding || binding.source !== 'bitcoin.inscription_parent' || binding.key !== 'inscription_pair' || binding.type !== 'inscription_parent') throw Error('Unexpected V4 parent lookup.');
  consumer.lookups[2] = {...binding, name: 'parent_replay'};
  const id = 'bitmap-parcels-from-bitcoin-v4-' + provider;
  const definition = P.compose(producer, consumer, {id, name: 'Standard V1 Parcels from Bitcoin bytes (V4, ' + provider + ')'});
  const raw = JSON.stringify(publicDocument(definition)) + '\n';
  if (Buffer.byteLength(raw) > 262144) throw Error(id + ' exceeds public request size.');
  const target = path.resolve(__dirname, '../recipes/protocols/' + id + '.json');
  fs.writeFileSync(target, raw);
  console.log(JSON.stringify({id, nodes: definition.flow.nodes.length, bytes: Buffer.byteLength(raw), file: target}));
}
