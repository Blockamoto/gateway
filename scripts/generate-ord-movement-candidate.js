'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs = require('node:fs'), path = require('node:path');
require('../ui/shell/recipe-flow-program.js');
const P = globalThis.GatewayRecipeFlowProgram;
const L = (kind, value) => ({literal: {kind, [kind]: value}});
const T = x => L('text', x), U = x => L('uint', String(x)), B = x => L('bool', x);
const V = name => ({var: name}), F = field => ({field}), C = (call, ...args) => ({call, args});
const G = (o, key) => C('get', o, T(key)), value = name => G(V(name), 'value'), index = name => G(V(name), 'index');
const set = (name, expr) => ({op:'let', name, expr});
const branch = (expr, body, otherwise) => ({op:'if', expr, body, ...(otherwise ? {else:otherwise} : {})});
const not = x => C('not', x), le = (a,b) => C('less_equal',a,b), lt = (a,b) => not(le(b,a));
const each = (name, expr, body) => ({op:'for_each',name,expr,body});
const active = body => branch(V('active'),body);
const text = (...parts) => parts.reduce((a,b) => C('text_concat',a,b));
const dec = x => C('decimal_format',x);
const fail = note => [set('state',T('UNRESOLVED')),set('note',note),set('active',B(false))];
const add = (name, amount) => branch(le(amount,C('sub_uint',U('18446744073709551615'),V(name))),
  [set(name,C('add_uint',V(name),amount))],fail(T('satoshi value overflow')));
const mapOutputs = outputs => [set('remain',V('map_position')),each('output',outputs,[branch(not(V('has_destination')),[
  branch(lt(V('remain'),value('output')),[set('has_destination',B(true)),set('vout',index('output')),set('offset',V('remain'))],
    [set('remain',C('sub_uint',V('remain'),value('output')))])
])])];
const body = [
  set('active',B(true)),set('state',T('STEP_LIMIT')),set('note',T('Traversal paused after 1 hop(s). Continue from current_satpoint to resolve further.')),set('type',T('')),
  ...['position','vout','offset','output_total','input_total','transaction_fee','fee_offset','prior_fees','coinbase_position'].map(n=>set(n,U(0))),
  set('has_destination',B(false)),
  branch(not(C('and',F('vin_present'),lt(F('vin'),C('list_length',F('inputs'))))),
    fail(text(T('spending vin '),F('vin_display'),T(' is outside transaction inputs')))),
  active([each('input',F('inputs'),[active([branch(lt(index('input'),F('vin')),[
    branch(G(value('input'),'coinbase'),fail(T('ordinary spending transaction unexpectedly contains coinbase input'))),
    active([add('position',G(value('input'),'value'))])
  ])])])]),
  active([set('own',C('list_at',F('inputs'),F('vin'))),
    branch(G(V('own'),'coinbase'),fail(T('satline cannot traverse an ordinary sat through a coinbase input'))),
    active([branch(not(lt(F('source_offset'),G(V('own'),'value'))),fail(text(T('source satpoint offset '),dec(F('source_offset')),T(' is outside spent output value '),dec(G(V('own'),'value')))))]),
    active([add('position',F('source_offset'))])]),
  active([each('output',F('outputs'),[active([add('output_total',value('output'))])])]),
  active([branch(lt(V('position'),V('output_total')),[
    set('type',T('output_to_output')),set('map_position',V('position')),...mapOutputs(F('outputs')),
    branch(not(V('has_destination')),fail(T('FIFO output mapping failed despite position being inside output total.'))),
    set('active',B(false))
  ])]),
  active([set('fee_offset',C('sub_uint',V('position'),V('output_total'))),
    branch(not(F('transaction_coinbase')),[
      each('input',F('inputs'),[active([branch(not(G(value('input'),'coinbase')),[add('input_total',G(value('input'),'value'))])])]),
      active([branch(lt(V('input_total'),V('output_total')),fail(text(T('transaction '),F('transaction_txid'),T(' outputs '),dec(V('output_total')),T(' sats exceed inputs '),dec(V('input_total')),T(' sats'))),
        [set('transaction_fee',C('sub_uint',V('input_total'),V('output_total')))])])
    ]),
    active([branch(not(lt(V('fee_offset'),V('transaction_fee'))),fail(text(T('fee-relative offset '),dec(V('fee_offset')),T(' is outside transaction fee '),dec(V('transaction_fee')))))])
  ]),
  active([each('fee',F('preceding_fees'),[active([add('prior_fees',value('fee'))])]),
    active([set('coinbase_position',F('subsidy')),add('coinbase_position',V('prior_fees'))]),
    active([add('coinbase_position',V('fee_offset'))]),
    active([branch(not(F('has_coinbase')),fail(T('Containing block has no decodable coinbase transaction.')))])
  ]),
  active([set('type',T('fee_to_coinbase')),set('map_position',V('coinbase_position')),...mapOutputs(F('coinbase_outputs')),
    branch(not(V('has_destination')),[set('state',T('LOST_UNCLAIMED_COINBASE')),set('note',T('The sat entered the block fee stream, but the coinbase transaction claimed too little value for that stream position to reach any coinbase output.'))])]),
  {op:'emit',table:'movement',key:T('result'),expr:{object:Object.fromEntries(['state','note','type','position','has_destination','vout','offset','transaction_fee','fee_offset','prior_fees','coinbase_position'].map(n=>[n,V(n)]))}}
];
const definition={format:'gateway-recipe',version:1,id:'ord-cross-transaction-movement-candidate',name:'Inactive Ord FIFO and fee movement',
  source:'candidate.bitcoin.movement_facts',execution_profile:'gateway-ordered-streaming-v2',origin:0,history:'sparse',storage:'rows.json.v1',dependencies:[],
  tables:[{name:'movement',key:'key'}],ordered:{steps:[{op:'for_events',body}]}};
const graph=P.fromDefinition(definition);
if(!graph) throw Error('Private movement policy failed graph round trip');
const candidate={candidate_format:'gateway-private-ordered-candidate-v1',activation:'inactive',source_profile:'gateway-explicit-bitcoin-movement-facts-v1',
  reference:'ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414',definition:P.compile(definition,graph)};
const file=path.resolve(__dirname,'../recipes/candidates/ord-cross-transaction-movement.json'),data=JSON.stringify({...candidate,definition:publicDocument(candidate.definition)})+'\n';
if(process.argv.includes('--check')) {if(fs.readFileSync(file,'utf8')!==data)throw Error('Private movement JSON/graph changed');}
else fs.writeFileSync(file,data);
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),nodes:graph.nodes.length,publicSource:false}));
