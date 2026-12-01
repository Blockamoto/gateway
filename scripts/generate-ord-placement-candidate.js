'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs = require('node:fs'), path = require('node:path');
require('../ui/shell/recipe-flow-program.js');
const P = globalThis.GatewayRecipeFlowProgram;
const L = (kind, value) => ({literal: {kind, [kind]: value}});
const T = x => L('text', x), U = x => L('uint', String(x)), B = x => L('bool', x);
const V = name => ({var: name}), F = field => ({field}), C = (call, ...args) => ({call, args});
const G = (object, name) => C('get', object, T(name));
const letv = (name, expr) => ({op: 'let', name, expr});
const branch = (expr, body, otherwise) => ({op: 'if', expr, body, ...(otherwise ? {else: otherwise} : {})});
const not = x => C('not', x), le = (a, b) => C('less_equal', a, b), lt = (a, b) => not(le(b, a));
const all = (...xs) => xs.reduce((a, b) => C('and', a, b));
const active = body => branch(V('active'), body);
const finish = (state, note) => [letv('state', T(state)), letv('note', T(note)), letv('active', B(false))];
const fail = message => [letv('error', T(message)), letv('active', B(false))];
const read = (name, index) => ({op: 'read', name, table: 'input_values', key: C('input_ref', F('height'), F('tx_index'), index)});
const max = U('18446744073709551615');
const body = [
  letv('state', T('')), letv('note', T('')), letv('error', T('')), letv('position', U(0)),
  letv('has_output', B(false)), letv('output_index', U(0)), letv('offset', U(0)), letv('active', B(true)),
  branch(F('unbound'), finish('unbound', 'An unrecognized even field makes this inscription unbound.')),
  active([
    letv('own_input', C('list_at', F('inputs_coinbase'), F('input_index'))),
    branch(not(all(F('input_present'), C('present', V('own_input')))), fail('inscription input is unavailable')),
    active([branch(V('own_input'), fail('inscription input is unavailable'))])
  ]),
  active([
    read('own', F('input_index')),
    branch(C('eq', G(V('own'), 'value'), U(0)), finish('unbound', 'A zero-value inscription input is unbound.'))
  ]),
  active([
    letv('total', U(0)),
    {op: 'for_each', name: 'output', expr: F('outputs'), body: [active([
      branch(le(G(V('output'), 'value'), C('sub_uint', max, V('total'))),
        [letv('total', C('add_uint', V('total'), G(V('output'), 'value')))], fail('satoshi value overflow'))
    ])]}
  ]),
  active([
    branch(all(F('has_pointer'), lt(F('pointer'), V('total'))), [letv('position', F('pointer'))], [
      {op: 'for_each', name: 'input', expr: F('inputs_coinbase'), body: [active([
        branch(lt(G(V('input'), 'index'), F('input_index')), [
          branch(G(V('input'), 'value'), fail('ordinary reveal contains a coinbase input')),
          active([
            read('prior', G(V('input'), 'index')),
            branch(le(G(V('prior'), 'value'), C('sub_uint', max, V('position'))),
              [letv('position', C('add_uint', V('position'), G(V('prior'), 'value')))],
              [letv('position', U(0)), ...fail('satoshi value overflow')])
          ])
        ])
      ])]}
    ])
  ]),
  active([branch(le(V('total'), V('position')), finish('fee_to_coinbase', 'The reveal position enters block fees. A coinbase output is not assigned without the prior-fee allocation evidence.'))]),
  active([
    letv('remain', V('position')),
    {op: 'for_each', name: 'output', expr: F('outputs'), body: [branch(not(V('has_output')), [
      branch(lt(V('remain'), G(V('output'), 'value')),
        [letv('has_output', B(true)), letv('output_index', G(V('output'), 'index')), letv('offset', V('remain'))],
        [letv('remain', C('sub_uint', V('remain'), G(V('output'), 'value')))])
    ])]},
    branch(V('has_output'), finish('verified_reveal_output', 'Initial reveal-output position only; current ownership and movement history are not inferred.'), fail('inscription position is outside the reveal outputs'))
  ]),
  {op: 'emit', table: 'placement', key: T('result'), expr: {object: Object.fromEntries(['state','note','error','position','has_output','output_index','offset'].map(n => [n,V(n)]))}}
];
const inputLookup = D.read(fs.readFileSync(path.resolve(__dirname, '../recipes/builtins/transaction-fees.json'), 'utf8')).lookups.find(x => x.source === 'bitcoin.input_value');
inputLookup.name = 'input_values';
const d = {format: 'gateway-recipe', version: 1, id: 'ord-provenance-placement-candidate', name: 'Inactive initial Ord provenance placement',
  source: 'candidate.ord.provenance_placement_facts', execution_profile: 'gateway-ordered-streaming-v2', origin: 0,
  history: 'sparse', storage: 'rows.json.v1', dependencies: [], lookups: [inputLookup], tables: [{name:'placement',key:'key'}],
  ordered: {steps:[{op:'for_events',body}]}};
const graph = P.fromDefinition(d);
if (!graph) throw Error('Private placement policy did not round-trip through graph structure');
const candidate = {candidate_format:'gateway-private-ordered-candidate-v1',activation:'inactive',
  source_profile:'gateway-owned-ord-provenance-placement-facts-v1',reference:'ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414',definition:P.compile(d,graph)};
const file = path.resolve(__dirname,'../recipes/candidates/ord-provenance-placement.json'), data = JSON.stringify({...candidate,definition:publicDocument(candidate.definition)})+'\n';
if (process.argv.includes('--check')) { if (fs.readFileSync(file,'utf8')!==data) throw Error('Private placement JSON/graph changed'); }
else {fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,data);}
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),nodes:graph.nodes.length,edges:graph.edges.length,publicSource:false}));
