'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
// Public ordinary policy. The sole external source returns checked Bitcoin
// records; no lookup returns a sat destination or an Ord relationship decision.
const fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
require('../ui/shell/recipe-flow-program.js');
const P=globalThis.GatewayRecipeFlowProgram;
const L=(kind,value)=>({literal:{kind,[kind]:value}}),T=x=>L('text',x),U=x=>L('uint',String(x)),B=x=>L('bool',x);
const V=name=>({var:name}),F=field=>({field}),C=(call,...args)=>({call,args}),G=(o,k)=>C('get',o,T(k));
const eq=(a,b)=>C('eq',a,b),le=(a,b)=>C('less_equal',a,b),not=x=>C('not',x),lt=(a,b)=>not(le(b,a));
const and=(...a)=>a.reduce((x,y)=>C('and',x,y)),or=(...a)=>a.reduce((x,y)=>C('or',x,y));
const text=(...a)=>a.reduce((x,y)=>C('text_concat',x,y)),dec=x=>C('decimal_format',x);
const shortText=(...a)=>a.length===1?a[0]:C('text_concat',shortText(...a.slice(0,Math.floor(a.length/2))),shortText(...a.slice(Math.floor(a.length/2))));
const set=(name,expr)=>({op:'let',name,expr}),when=(expr,body,otherwise)=>({op:'if',expr,body,...(otherwise?{else:otherwise}:{})});
const live=body=>when(V('active'),body),range=(name,expr,body)=>({op:'for_range',name,expr,body});
const each=(name,expr,body)=>({op:'for_each',name,expr,body}),item=name=>G(V(name),'value');
const finish=(state,reason)=>[set('state',T(state)),set('reason',reason),set('active',B(false))];
// Every unfinished iteration remains pending. Only terminal verified/rejected
// branches change state, and those also clear active.
const pending=reason=>[set('reason',reason),set('active',B(false))];
const missing=reason=>pending(text(V('missing_prefix'),V('error_prefix'),reason));
const key=(kind,...args)=>text(T(kind),...args.flatMap(a=>[T('/'),a]));
const loc=(h=V('move_height'),b=V('move_block'))=>[dec(h),b];
const txloc=(tx=V('calc_tx'))=>[...loc(),dec(G(tx,'tx_index'))];
function read(name,k,failure=missing){return [{op:'read',name,table:'chain_evidence',key:k},when(not(G(V(name),'ok')),failure(G(V(name),'error')))];}
function add(name,amount){return when(le(amount,C('sub_uint',U('18446744073709551615'),V(name))),[set(name,C('add_uint',V(name),amount))],missing(V('overflow_error')));}
let serial=0;
// Paging is factual transport, including exact count/identity validation. The
// graph retains all ordering, stopping, amount acquisition and policy choices.
function pages(kind,tx,body,h=V('move_height'),b=V('move_block'),more=()=>B(true)){
  const n='page_'+(++serial),row=n+'_row';
  return [range(n,G(tx,kind==='inputs'?'input_pages':'output_pages'),[when(and(V('active'),more(V(n))),[
    ...read(n+'_data',key(kind,dec(h),b,dec(G(tx,'tx_index')),dec(V(n)))),
    live([each(row,G(V(n+'_data'),'items'),[live(body(item(row)))])])
  ])])];
}
function transactionPages(body,more=()=>B(true)){const n='transactions_'+(++serial),row=n+'_row';return [
  range(n,G(V('move_context'),'transaction_pages'),[when(and(V('active'),more(V(n))),[
    ...read(n+'_data',key('transactions',...loc(),dec(V(n)))),
    live([each(row,G(V(n+'_data'),'items'),[live(body(item(row)))])])
  ])])];}
function amount(input,name='amount',failure=missing) {return read(name,key('value',...txloc(),dec(G(input,'index'))),failure);}
function sumOutputs(name){return [set(name,U(0)),...pages('outputs',V('calc_tx'),out=>[add(name,G(out,'value'))])];}
function calculateFee(){return [set('fee_value',U(0)),when(not(G(V('calc_tx'),'coinbase')),[
  set('fee_inputs',U(0)),...pages('inputs',V('calc_tx'),input=>[when(not(G(input,'coinbase')),[
    set('fee_input_label',shortText(T('input '),dec(G(input,'index')),T(' prevout '),G(input,'prev_txid'),T(':'),dec(G(input,'prev_vout')),T(': '))),
    ...amount(input,'amount',error=>missing(text(V('fee_input_label'),error))),live([add('fee_inputs',G(V('amount'),'value'))])
  ])]),
  live(sumOutputs('fee_outputs')),
  live([when(le(V('fee_outputs'),V('fee_inputs')),[set('fee_value',C('sub_uint',V('fee_inputs'),V('fee_outputs')))],
    missing(text(T('transaction '),G(V('calc_tx'),'txid'),T(' outputs '),dec(V('fee_outputs')),T(' sats exceed inputs '),dec(V('fee_inputs')),T(' sats'))))])
])];}
function mapOutputs(tx,position){return [set('remain',position),set('has_destination',B(false)),
  ...pages('outputs',tx,out=>[when(not(V('has_destination')),[
    when(lt(V('remain'),G(out,'value')),[set('has_destination',B(true)),set('destination_vout',G(out,'index')),set('destination_offset',V('remain'))],
      [set('remain',C('sub_uint',V('remain'),G(out,'value')))])
  ])],V('move_height'),V('move_block'),()=>not(V('has_destination')))
];}
const terminalNote='The sat occupies a provably unspendable output; no missing spender lookup is interpreted as unspent.';
const genesisNote='The sat is at a known unspendable output; no sparse miss is proof of unspentness.';
const noSpendNote='Confirmed lineage terminates at this satpoint through the stated chain snapshot. Mempool movement, if present, is reported separately and is not canonical Satline history.';
const requestValue={kind:'object',object:{enabled:{kind:'bool',bool:false},child_tx_index:{kind:'uint',uint:'0'},
  point_height:{kind:'uint',uint:'0'},point_block:{kind:'text',text:''},point_txid:{kind:'text',text:''},point_tx_index:{kind:'uint',uint:'0'},point_vout:{kind:'uint',uint:'0'},point_offset:{kind:'uint',uint:'0'}}};
const start=[set('active',B(true)),set('state',T('pending')),set('reason',T('')),set('vin_present',B(false)),set('vin',U(0)),set('error_prefix',T('')),set('missing_prefix',T('Missing checked parent movement evidence: ')),set('overflow_error',T('satoshi value overflow')),
  ...['height','block','txid','tx_index','vout','offset'].map(n=>set('point_'+n,G(V('request'),'point_'+n)))];
const hop=[
  set('error_prefix',T('')),
  ...read('point_anchor',key('anchor',dec(V('point_height')),V('point_block')),pending),
  live([when(or(lt(F('height'),V('point_height')),and(eq(F('height'),V('point_height')),le(F('tx_index'),V('point_tx_index')))),
    finish('rejected',T('Parent satpoint did not exist before this reveal transaction.')))]),
  live([when(and(eq(V('point_tx_index'),U(0)),or(and(eq(V('point_height'),U(91722)),le(U(91880),F('height'))),and(eq(V('point_height'),U(91812)),le(U(91842),F('height'))))),
    pending(T('Historical duplicate coinbase needs checked movement before replacement.')))]),
  // The authenticated reveal can consume the point directly, before any
  // terminal classification, spender lookup, or amount acquisition.
  live([
    ...read('child_tx',key('tx',dec(F('height')),F('block'),dec(F('tx_index')))),
    live(pages('inputs',V('child_tx'),input=>[when(and(not(G(input,'coinbase')),eq(G(input,'prev_txid'),V('point_txid')),eq(G(input,'prev_vout'),V('point_vout'))),[
      set('vin_present',B(true)),set('vin',G(input,'index')),...finish('verified',T('The reveal spends the authenticated parent satpoint.'))
    ])],F('height'),F('block')))
  ]),
  live([when(and(eq(V('point_height'),U(0)),eq(V('point_block'),T('000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f')),eq(V('point_tx_index'),U(0))),missing(T(genesisNote)))]),
  live([
    ...read('point_tx',key('tx',dec(V('point_height')),V('point_block'),dec(V('point_tx_index')))),
    live([range('terminal_page',G(V('point_tx'),'output_pages'),[live([
      when(and(le(C('mul_uint',V('terminal_page'),U(256)),V('point_vout')),lt(V('point_vout'),C('mul_uint',C('add_uint',V('terminal_page'),U(1)),U(256)))),[
        ...read('terminal_data',key('outputs',dec(V('point_height')),V('point_block'),dec(V('point_tx_index')),dec(V('terminal_page')))),
        live([each('terminal_output',G(V('terminal_data'),'items'),[live([when(and(eq(G(item('terminal_output'),'index'),V('point_vout')),or(lt(U(10000),G(item('terminal_output'),'script_length')),C('bytes_equal',G(item('terminal_output'),'script_first'),L('bytes','ag==')))),missing(T(terminalNote)))])])])
      ])
    ])])])
  ]),
  live([
    ...read('spend',key('spend',dec(V('point_height')),V('point_block'),dec(V('point_tx_index')),V('point_txid'),dec(V('point_vout')),dec(V('point_offset')),dec(F('height')),F('block'))),
    live([when(eq(G(V('spend'),'confirmed_state'),T('unspent_at_snapshot')),[
      when(and(G(V('spend'),'snapshot_present'),le(F('height'),G(V('spend'),'snapshot_height'))),[
        ...read('snapshot_anchor',key('anchor',dec(G(V('spend'),'snapshot_height')),G(V('spend'),'snapshot_hash')),pending),
        live(finish('rejected',T('The parent output remained unspent through the reveal block.')))
      ],missing(T(noSpendNote)))
    ],[when(or(eq(G(V('spend'),'confirmed_state'),T('unknown')),eq(G(V('spend'),'confirmed_state'),T('provider_disagreement')),eq(G(V('spend'),'confirmed_state'),T(''))),
      missing(text(T('Spender knowledge is not complete enough to prove the next confirmed hop: '),G(V('spend'),'note'))),[
      when(not(eq(G(V('spend'),'confirmed_state'),T('confirmed_spent'))),missing(text(T('Unsupported spender state: '),G(V('spend'),'confirmed_state'))))
    ])])]),
    live([when(not(G(V('spend'),'transaction_present')),missing(T('Spender provider returned a confirmed spend without the verified spending transaction.')))]),
    live([
      ...read('move_context',key('block',dec(G(V('spend'),'height')))),
      live([set('move_height',G(V('move_context'),'height')),set('move_block',G(V('move_context'),'block')),set('spending_found',B(false)),
        ...transactionPages(tx=>[when(and(not(V('spending_found')),eq(G(tx,'txid'),G(V('spend'),'transaction_txid'))),[set('spending_found',B(true)),set('spending_tx',tx)])],()=>not(V('spending_found'))),
        live([when(not(V('spending_found')),missing(T('Spending transaction was not present in its claimed block.')))])
      ])
    ])
  ]),
  live([
    set('calc_tx',V('spending_tx')),set('input_found',B(false)),set('hint_found',B(false)),set('spending_vin',U(0)),
    ...pages('inputs',V('calc_tx'),input=>[when(and(eq(G(input,'prev_txid'),V('point_txid')),eq(G(input,'prev_vout'),V('point_vout'))),[
      when(not(V('input_found')),[set('input_found',B(true)),set('spending_vin',G(input,'index'))]),
      when(and(G(V('spend'),'vin_present'),eq(G(input,'index'),G(V('spend'),'vin'))),[set('hint_found',B(true))])
    ])]),
    live([when(V('hint_found'),[set('spending_vin',G(V('spend'),'vin'))]),when(not(V('input_found')),missing(T('Verified spending transaction does not contain the expected source outpoint.')))]),
    live([
      set('position',U(0)),...pages('inputs',V('calc_tx'),input=>[when(le(G(input,'index'),V('spending_vin')),[
        when(G(input,'coinbase'),[when(lt(G(input,'index'),V('spending_vin')),missing(T('ordinary spending transaction unexpectedly contains coinbase input')),missing(T('satline cannot traverse an ordinary sat through a coinbase input')))]),
        live([...amount(input),live([when(lt(G(input,'index'),V('spending_vin')),[add('position',G(V('amount'),'value'))],[
          when(lt(V('point_offset'),G(V('amount'),'value')),[add('position',V('point_offset'))],missing(text(T('source satpoint offset '),dec(V('point_offset')),T(' is outside spent output value '),dec(G(V('amount'),'value')))))
        ])])])
      ])]),
      live(sumOutputs('output_total'))
    ])
  ]),
  live([
    set('fee_hop',not(lt(V('position'),V('output_total')))),
    when(not(V('fee_hop')),[set('destination_tx',V('spending_tx')),...mapOutputs(V('destination_tx'),V('position')),
      live([when(not(V('has_destination')),missing(T('FIFO output mapping failed despite position being inside output total.')))])
    ],[
      set('fee_offset',C('sub_uint',V('position'),V('output_total'))),...calculateFee(),
      live([when(not(lt(V('fee_offset'),V('fee_value'))),missing(text(T('fee-relative offset '),dec(V('fee_offset')),T(' is outside transaction fee '),dec(V('fee_value')))))]),
      live([
        set('prior_fees',U(0)),...transactionPages(tx=>[when(and(lt(U(0),G(tx,'tx_index')),lt(G(tx,'tx_index'),G(V('spending_tx'),'tx_index'))),[
          set('calc_tx',tx),set('error_prefix',text(T('fee for preceding transaction '),dec(G(tx,'tx_index')),T(': '))),...calculateFee(),
          live([set('error_prefix',T('')),add('prior_fees',V('fee_value'))])
        ])],page=>lt(C('mul_uint',page,U(256)),G(V('spending_tx'),'tx_index'))),
        live([set('coinbase_position',C('range_value',C('range_subsidy',V('move_height')))),add('coinbase_position',V('prior_fees'))]),
        live([add('coinbase_position',V('fee_offset'))]),
        live([...read('destination_tx',key('tx',...loc(),T('0'))),live([when(not(G(V('destination_tx'),'coinbase')),missing(T('Containing block has no decodable coinbase transaction.')))])]),
        live(mapOutputs(V('destination_tx'),V('coinbase_position')))
      ])
    ])
  ]),
  live([
    ...read('hop_anchor',key('anchor',...loc()),pending),
    live([when(or(lt(F('height'),V('move_height')),and(eq(F('height'),V('move_height')),le(F('tx_index'),G(V('spending_tx'),'tx_index')),not(eq(G(V('spending_tx'),'txid'),F('txid'))))),
      finish('rejected',T('The authenticated parent satpoint was not consumed by this reveal.')))]),
    live([when(not(V('has_destination')),finish('rejected',T('The parent sat was lost before the reveal.')))]),
    live([set('point_height',V('move_height')),set('point_block',V('move_block')),set('point_txid',G(V('destination_tx'),'txid')),set('point_tx_index',G(V('destination_tx'),'tx_index')),set('point_vout',V('destination_vout')),set('point_offset',V('destination_offset'))])
  ])
];
const body=[set('request',{literal:requestValue}),when(and(G(V('request'),'enabled'),eq(F('kind'),T('tx_end')),eq(F('tx_index'),G(V('request'),'child_tx_index'))),[
  ...start,range('hop',U(128),[live(hop)]),live(pending(T('Parent movement exceeds the bounded 128-hop check.'))),
  {op:'put',table:'relationships',key:C('text_concat',F('block'),T(':requested')),expr:{object:Object.fromEntries([
    ['state',V('state')],['reason',V('reason')],['vin_present',V('vin_present')],['vin',V('vin')],
    ...['height','block','txid','tx_index','vout','offset'].map(n=>['point_'+n,V('point_'+n)]),['reference',T('ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414')]
  ])}}
])];
const digest=x=>crypto.createHash('sha256').update(JSON.stringify(x)).digest('hex');
const binding={name:'chain_evidence',source:'bitcoin.chain_evidence',provider:'retained-raw',key:'chain_evidence_key',type:'chain_evidence'};
binding.revision=digest({Profile:'gateway-selected-bitcoin-chain-evidence-v1',Source:binding.source,Provider:binding.provider,Key:binding.key,Type:binding.type});
binding.semantic_hash=digest({Revision:binding.revision,Network:'bitcoin-mainnet',Authority:'owned-selected-raw-paged-transaction-spend-evidence-v1',Verifier:2});
const definition={format:'gateway-recipe',version:1,id:'ord-parent-satpoint-replay-from-bitcoin',name:'Ord parent satpoint replay from Bitcoin evidence',source:'bitcoin.events',execution_profile:'gateway-ordered-streaming-v2',origin:0,history:'ordered',storage:'tables.cow.v1',dependencies:[],lookups:[binding],tables:[{name:'relationships',key:'key'}],ordered:{steps:[{op:'for_events',body}]}};
const expanded=P.fromDefinition(definition);if(!expanded)throw Error('Parent controller failed graph round trip');
// The graph permits ordinary value fan-out. Share identical expression nodes
// as well as leaves; compilation still expands each use and resolves variables
// at execution time. This is authoring, not expression-result memoization.
const graph=P.shareInputs(expanded),byID=new Map(graph.nodes.map(n=>[n.id,n])),incoming=new Map(),aliases=new Map(),signatures=new Map(),seen=new Map();
for(const edge of graph.edges){if(edge.from_port==='value'){const a=incoming.get(edge.to)||[];a.push(edge);incoming.set(edge.to,a);}}
function signature(id){if(signatures.has(id))return signatures.get(id);const n=byID.get(id);if(!['call','object'].includes(n.kind)){signatures.set(id,id);return id;}
  const {id:unused,x,y,...config}=n,ports=(incoming.get(id)||[]).map(e=>[e.to_port,signature(e.from)]).sort((a,b)=>a[0].localeCompare(b[0]));
  const s=JSON.stringify([config,ports]);signatures.set(id,s);if(seen.has(s))aliases.set(id,seen.get(s));else seen.set(s,id);return s;}
for(const node of graph.nodes)signature(node.id);
graph.nodes=graph.nodes.filter(n=>!aliases.has(n.id));
graph.edges=graph.edges.filter(e=>!aliases.has(e.to)).map(e=>({...e,from:aliases.get(e.from)||e.from}));
const compactIDs=new Map(graph.nodes.map((n,i)=>[n.id,n.kind==='literal'&&n.literal?.kind==='object'&&n.literal.object?.point_height?'parent_request_literal':'n'+i.toString(36)]));
graph.nodes=graph.nodes.map(n=>({...n,id:compactIDs.get(n.id)}));
graph.edges=graph.edges.map(e=>({...e,from:compactIDs.get(e.from),to:compactIDs.get(e.to)}));
const result=P.compile(definition,graph);
if(!P.same(P.normalized(result),P.normalized(definition)))throw Error('Expression fan-out changed the executable AST');
const data=JSON.stringify(publicDocument(result))+'\n';
if(Buffer.byteLength(data)>256*1024)throw Error('Parent controller exceeds definition limit: '+Buffer.byteLength(data));
const file=path.resolve(__dirname,'../recipes/protocols/ord-parent-satpoint-replay-from-bitcoin.json');
if(process.argv.includes('--check')){if(fs.readFileSync(file,'utf8')!==data)throw Error('Parent controller JSON/graph changed');}else fs.writeFileSync(file,data);
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),nodes:graph.nodes.length,binding}));
