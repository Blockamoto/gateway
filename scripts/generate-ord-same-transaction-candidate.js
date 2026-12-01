'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
// This private fact source is intentionally absent from public admission.
const fs = require('node:fs'), path = require('node:path');
require('../ui/shell/recipe-flow-program.js');
const P = globalThis.GatewayRecipeFlowProgram;
const L = (kind, value) => ({literal: {kind, [kind]: value}});
const T = x => L('text', x), U = x => L('uint', String(x)), B = x => L('bool', x);
const V = name => ({var: name}), F = field => ({field}), C = (call, ...args) => ({call, args});
const G = (object, name) => C('get', object, T(name));
const letv = (name, expr) => ({op: 'let', name, expr});
const branch = (expr, body, otherwise) => ({op: 'if', expr, body, ...(otherwise ? {else: otherwise} : {})});
const all = (...xs) => xs.reduce((a, b) => C('and', a, b));
const not = x => C('not', x), eq = (a, b) => C('eq', a, b), le = (a, b) => C('less_equal', a, b);
const stop = (state, reason) => [letv('state', T(state)), letv('reason', typeof reason === 'string' ? T(reason) : reason), letv('active', B(false))];
const whileActive = body => branch(V('active'), body);
const identity = 'Same-transaction identity or Ord activation context is unavailable.';
const body = [
  letv('state', T('pending')), letv('reason', T(identity)), letv('active', B(true)),
  branch(not(all(F('parent_id_valid'), F('child_id_valid'), F('child_index_present'), F('height_present'),
    eq(F('parent_txid'), F('child_id_txid')), eq(F('transaction_txid_fold'), F('child_id_txid')),
    eq(F('child_record_txid_fold'), F('child_id_txid')), eq(F('child_record_index'), F('child_id_index')),
    le(U(767430), F('height')))), stop('pending', identity)),
  whileActive([
    letv('coinbase', B(false)),
    {op: 'for_each', name: 'input', expr: F('inputs_coinbase'), body: [branch(G(V('input'), 'value'), [letv('coinbase', B(true))])]},
    branch(V('coinbase'), stop('pending', 'Coinbase input does not admit this same-transaction proof.'))
  ]),
  whileActive([
    letv('child', C('list_at', F('envelopes'), F('child_id_index'))),
    branch(not(C('present', V('child'))), stop('pending', 'Same-transaction child envelope is unavailable under the pinned parser.'))
  ]),
  whileActive([branch(not(C('list_contains', G(V('child'), 'parents_fold'), F('parent_declaration_fold'))),
    stop('pending', 'Authenticated child envelope does not contain this parent declaration.'))]),
  whileActive([branch(eq(F('parent_index'), F('child_id_index')),
    stop('rejected', "An inscription has not entered Ord's sequence table when its own parents are associated."))]),
  whileActive([
    letv('parent', C('list_at', F('envelopes'), F('parent_index'))),
    branch(not(C('present', V('parent'))), stop('pending', 'Same-transaction parent envelope is unavailable under the pinned parser.'))
  ]),
  whileActive([
    letv('parent_input', C('list_at', F('inputs_coinbase'), G(V('parent'), 'input_index'))),
    letv('ordering', all(G(V('parent'), 'input_present'), G(V('child'), 'input_present'),
      C('present', V('parent_input')), eq(G(V('parent'), 'input_index'), G(V('child'), 'input_index')),
      not(G(V('parent'), 'has_pointer')), not(G(V('child'), 'has_pointer')))),
    branch(V('ordering'), [letv('ordering', not(V('parent_input')))]),
    branch(not(V('ordering')), stop('pending', 'Same-transaction ordering requires checked input values or pointer context.'))
  ]),
  whileActive([branch(le(F('parent_index'), F('child_id_index')),
    stop('verified', 'Both pointerless envelopes occupy the same input offset; Ord inserts the parent first in stable envelope order.'),
    stop('rejected', C('text_concat', C('text_concat', C('text_concat', C('text_concat',
      T('Both pointerless envelopes occupy the same input offset; Ord inserts parent i'), C('decimal_format', F('parent_index'))),
      T(' after child i')), C('decimal_format', F('child_id_index'))), T('.'))))]),
  {op: 'emit', table: 'relationship', key: T('result'), expr: {object: {
    state: V('state'), reason: V('reason'), reference: T('ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414')
  }}}
];
const d = {format: 'gateway-recipe', version: 1, id: 'ord-same-transaction-policy-candidate', name: 'Inactive same-transaction Ord relationship policy',
  source: 'candidate.ord.same_transaction_facts', execution_profile: 'gateway-ordered-streaming-v2', origin: 0,
  history: 'sparse', storage: 'rows.json.v1', dependencies: [], tables: [{name: 'relationship', key: 'key'}],
  ordered: {steps: [{op: 'for_events', body}]}};
const graph = P.fromDefinition(d);
if (!graph) throw Error('Private ordered policy did not round-trip through graph structure');
const candidate = {
  candidate_format: 'gateway-private-ordered-candidate-v1', activation: 'inactive',
  source_profile: 'gateway-owned-ord-same-transaction-facts-v1',
  identity_codec: 'gateway-inscription-id-trimspace-lowercase-uint32-v1',
  reference: 'ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414', definition: P.compile(d, graph)
};
const file = path.resolve(__dirname, '../recipes/candidates/ord-same-transaction-policy.json');
const data = JSON.stringify({...candidate,definition:publicDocument(candidate.definition)}) + '\n';
if (process.argv.includes('--check')) {
  if (fs.readFileSync(file, 'utf8') !== data) throw Error('Private candidate JSON/graph differs from generated policy');
} else {
  fs.mkdirSync(path.dirname(file), {recursive: true}); fs.writeFileSync(file, data);
}
console.log(JSON.stringify({file, bytes: Buffer.byteLength(data), nodes: graph.nodes.length, edges: graph.edges.length, publicSource: false}));
