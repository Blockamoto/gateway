'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-flow-program.js');const P=globalThis.GatewayRecipeFlowProgram;
const copy=x=>JSON.parse(JSON.stringify(x)),L=(kind,value)=>({literal:{kind,[kind]:value}}),T=x=>L('text',x),U=x=>L('uint',String(x)),B=x=>L('bool',x);
const V=name=>({var:name}),F=field=>({field}),C=(call,...args)=>({call,args}),G=(value,key)=>C('get',value,T(key));
const set=(name,expr)=>({op:'let',name,expr}),when=(expr,body,otherwise)=>({op:'if',expr,body,...(otherwise?{else:otherwise}:{})});
const eq=(a,b)=>C('eq',a,b),le=(a,b)=>C('less_equal',a,b),not=x=>C('not',x),lt=(a,b)=>not(le(b,a)),and=(a,b)=>C('and',a,b),dec=x=>C('decimal_format',x);
const text=(...args)=>args.reduce((a,b)=>C('text_concat',a,b)),put=(table,key,expr)=>({op:'put',table,key,expr}),del=(table,key)=>({op:'delete',table,key}),read=(name,table,key)=>({op:'read',name,table,key});
const req=key=>G(V('origin_request'),key),max=U('18446744073709551615');
const active=body=>when(V('origin_active'),body),fail=message=>[set('origin_error',message),set('origin_active',B(false))];
const reset=name=>[set(name+'_chunks',U(0)),set(name+'_tail',U(0))];
const bump=name=>[set(name+'_tail',C('add_uint',V(name+'_tail'),U(1))),when(eq(V(name+'_tail'),U(4096)),[set(name+'_chunks',C('add_uint',V(name+'_chunks'),U(1))),set(name+'_tail',U(0))])];
function range(name,chunks,tail,start,body){
  return [set(name+'_index',start),{op:'for_range',name:name+'_chunk',expr:C('add_uint',chunks,U(1)),body:[
    set(name+'_count',U(4096)),when(eq(V(name+'_chunk'),chunks),[set(name+'_count',tail)]),
    {op:'for_range',name:name+'_within',expr:V(name+'_count'),body:[...body(V(name+'_index')),set(name+'_index',C('add_uint',V(name+'_index'),U(1)))]}
  ]}];
}
const add=(name,amount,prefix=T(''))=>when(le(amount,C('sub_uint',max,V(name))),[set(name,C('add_uint',V(name),amount))],fail(text(prefix,T('satoshi value overflow'))));
// A raw-output sum may overflow before lazy input reads are due. Record that
// fact without failing; each policy branch exposes it in the legacy order.
const accumulateOutput=[when(eq(V('origin_tx_output_error'),T('')),[when(le(F('value'),C('sub_uint',max,V('origin_tx_output_total'))),
  [set('origin_tx_output_total',C('add_uint',V('origin_tx_output_total'),F('value')))],
  [set('origin_tx_output_error',T('satoshi value overflow'))])])];
const inputKey=(tx,index)=>C('input_ref',F('height'),tx,index),outputKey=(tx,index)=>C('output_ref',F('height'),tx,index);
const txRecord=V('origin_prior_record'),priorIndex=V('origin_prior_index');
const feePrefix=text(T('fee for preceding transaction '),dec(priorIndex),T(': '));
const priorBody=index=>[
  read('origin_prior_record','origin_transactions',dec(index)),set('origin_input_total',U(0)),
  ...range('origin_input',G(txRecord,'input_chunks'),G(txRecord,'input_tail'),U(0),input=>[active([
    read('origin_input_record','origin_inputs',inputKey(index,input)),
    set('origin_lookup_error_prefix',text(feePrefix,T('input '),dec(input),T(' prevout '),G(V('origin_input_record'),'prev_txid'),T(':'),dec(G(V('origin_input_record'),'prev_vout')),T(': '))),
    read('origin_amount','input_values',inputKey(index,input)),set('origin_lookup_error_prefix',T('')),
    add('origin_input_total',G(V('origin_amount'),'value'),feePrefix),del('origin_inputs',inputKey(index,input))
  ])]),
  active([when(not(eq(G(txRecord,'output_error'),T(''))),fail(text(feePrefix,G(txRecord,'output_error'))))]),
  active([when(lt(V('origin_input_total'),G(txRecord,'output_total')),fail(text(feePrefix,T('transaction '),G(txRecord,'txid'),T(' outputs '),dec(G(txRecord,'output_total')),T(' sats exceed inputs '),dec(V('origin_input_total')),T(' sats'))))]),
  active([add('origin_prior_fees',C('sub_uint',V('origin_input_total'),G(txRecord,'output_total')))]),
  del('origin_transactions',dec(index))
];
// Explicit Bitcoin subsidy schedule, including zero at and after epoch 33.
const subsidySchedule=Array.from({length:34},(_,epoch)=>({kind:'object',object:{height:{kind:'uint',uint:String(epoch*210000)},value:{kind:'uint',uint:String(epoch>=33?0n:5000000000n>>BigInt(epoch))}}}));
const mapDestination=[set('origin_remain',V('origin_position')),...range('origin_map',V('origin_dest_chunks'),V('origin_dest_tail'),U(0),index=>[
  when(not(V('origin_has_output')),[read('origin_output','origin_outputs',outputKey(V('origin_dest_tx_index'),index)),when(lt(V('origin_remain'),V('origin_output')),[set('origin_has_output',B(true)),set('origin_vout',index),set('origin_offset',V('origin_remain'))],
    [set('origin_remain',C('sub_uint',V('origin_remain'),V('origin_output')))])])
]),when(not(V('origin_has_output')),fail(T('parent placement is outside claimed outputs')))];
const finish=[
  set('origin_position',req('position')),set('origin_fee_offset',U(0)),set('origin_prior_fees',U(0)),set('origin_subsidy',U(0)),set('origin_has_output',B(false)),set('origin_vout',U(0)),set('origin_offset',U(0)),
  set('origin_dest_txid',F('txid')),set('origin_dest_tx_index',F('tx_index')),set('origin_dest_chunks',V('origin_target_outputs_chunks')),set('origin_dest_tail',V('origin_target_outputs_tail')),
  when(not(C('or',eq(req('placement_state'),T('verified_reveal_output')),eq(req('placement_state'),T('fee_to_coinbase')))),fail(text(T('parent placement unresolved: '),req('placement_note')))),
  active([when(eq(req('placement_state'),T('fee_to_coinbase')),[
    when(not(eq(V('origin_tx_output_error'),T(''))),fail(V('origin_tx_output_error'))),
    active(range('origin_prior',V('origin_prior_count_chunks'),V('origin_prior_count_tail'),U(1),index=>[active(priorBody(index))])),
    active([
      // Preserve uint64 subtraction representation for inconsistent authored
      // requests too; ordinary placement results never take the wrap branch.
      when(le(V('origin_tx_output_total'),V('origin_position')),[set('origin_fee_offset',C('sub_uint',V('origin_position'),V('origin_tx_output_total')))],
        [set('origin_fee_offset',C('add_uint',C('sub_uint',max,C('sub_uint',V('origin_tx_output_total'),V('origin_position'))),U(1)))]),
      set('origin_position',V('origin_fee_offset')),add('origin_position',V('origin_prior_fees'))
    ]),
    active([
      {op:'for_each',name:'origin_epoch',expr:L('list',subsidySchedule),body:[when(le(G(G(V('origin_epoch'),'value'),'height'),F('height')),[set('origin_subsidy',G(G(V('origin_epoch'),'value'),'value'))])]},
      add('origin_position',V('origin_subsidy'))
    ]),
    active([set('origin_dest_txid',V('origin_coinbase_txid')),set('origin_dest_tx_index',U(0)),set('origin_dest_chunks',V('origin_coinbase_outputs_chunks')),set('origin_dest_tail',V('origin_coinbase_outputs_tail'))])
  ])]),
  active(mapDestination),{op:'require',name:'origin_policy_error',expr:eq(V('origin_error'),T(''))},
  put('origins',C('output_ref',F('height'),req('tx_index'),U(0)),{object:{height:F('height'),block:F('block'),txid:V('origin_dest_txid'),tx_index:V('origin_dest_tx_index'),vout:V('origin_vout'),offset:V('origin_offset'),position:V('origin_position'),fee_offset:V('origin_fee_offset'),prior_fees:V('origin_prior_fees'),subsidy:V('origin_subsidy')}}),
  ...range('origin_clear_target',V('origin_target_outputs_chunks'),V('origin_target_outputs_tail'),U(0),index=>[del('origin_outputs',outputKey(req('tx_index'),index))]),
  ...range('origin_clear_coinbase',V('origin_coinbase_outputs_chunks'),V('origin_coinbase_outputs_tail'),U(0),index=>[del('origin_outputs',outputKey(U(0),index))])
];
const request={enabled:{kind:'bool',bool:false},height:{kind:'uint',uint:'0'},block:{kind:'text',text:''},tx_count:{kind:'uint',uint:'0'},tx_index:{kind:'uint',uint:'0'},txid:{kind:'text',text:''},placement_state:{kind:'text',text:'verified_reveal_output'},placement_note:{kind:'text',text:''},position:{kind:'uint',uint:'0'}};
const feeBranch=eq(req('placement_state'),T('fee_to_coinbase'));
const priorTx=and(feeBranch,and(lt(U(0),F('tx_index')),lt(F('tx_index'),req('tx_index'))));
const targetTx=eq(F('tx_index'),req('tx_index'));
const body=[set('origin_request',L('object',request)),when(req('enabled'),[
  {op:'require',name:'origin_source_identity',expr:and(eq(F('height'),req('height')),eq(F('block'),req('block')))},
  when(and(eq(F('kind'),T('tx_begin')),eq(F('tx_index'),U(0))),[
    set('origin_active',B(true)),set('origin_error',T('')),set('origin_lookup_error_prefix',T('')),set('origin_coinbase_txid',F('txid')),
    ...reset('origin_coinbase_outputs'),...reset('origin_target_outputs'),...reset('origin_prior_count'),
    when(not(lt(req('tx_index'),req('tx_count'))),fail(text(T('transaction index '),dec(req('tx_index')),T(' outside block')))),
    {op:'require',name:'origin_request_bounds',expr:eq(V('origin_error'),T(''))}
  ]),
  when(eq(F('kind'),T('tx_begin')),[set('origin_tx_output_total',U(0)),set('origin_tx_output_error',T('')),...reset('origin_tx_inputs')]),
  when(and(eq(F('kind'),T('input')),priorTx),[put('origin_inputs',inputKey(F('tx_index'),F('input_index')),{object:{prev_txid:F('prev_txid'),prev_vout:F('prev_vout')}}),...bump('origin_tx_inputs')]),
  when(eq(F('kind'),T('output')),[
    when(C('or',priorTx,targetTx),accumulateOutput),
    when(and(feeBranch,eq(F('tx_index'),U(0))),[put('origin_outputs',outputKey(U(0),F('vout')),F('value')),...bump('origin_coinbase_outputs')]),
    when(targetTx,[put('origin_outputs',outputKey(F('tx_index'),F('vout')),F('value')),...bump('origin_target_outputs')])
  ]),
  when(eq(F('kind'),T('tx_end')),[
    when(priorTx,[put('origin_transactions',dec(F('tx_index')),{object:{txid:F('txid'),input_chunks:V('origin_tx_inputs_chunks'),input_tail:V('origin_tx_inputs_tail'),output_total:V('origin_tx_output_total'),output_error:V('origin_tx_output_error')}}),...bump('origin_prior_count')]),
    when(targetTx,[{op:'require',name:'origin_target_identity',expr:eq(F('txid'),req('txid'))},...finish])
  ])
])];
const lookup=copy(D.read(fs.readFileSync(path.resolve(__dirname,'../recipes/builtins/transaction-fees.json'),'utf8')).lookups.find(x=>x.source==='bitcoin.input_value'));lookup.name='input_values';
const d={format:'gateway-recipe',version:1,id:'ord-initial-fee-origin-from-bitcoin',name:'Initial Ord fee origin from Bitcoin events',source:'bitcoin.events',execution_profile:'gateway-ordered-streaming-v2',origin:0,history:'ordered',storage:'tables.cow.v1',dependencies:[],lookups:[lookup],
  tables:[{name:'origin_inputs',key:'input_ref'},{name:'origin_transactions',key:'tx_index'},{name:'origin_outputs',key:'output_ref'},{name:'origins',key:'requested_transaction'}],ordered:{steps:[{op:'for_events',body}]}};
const expanded=P.fromDefinition(d);if(!expanded)throw Error('Fee origin exceeds ordinary graph contract');const graph=P.shareInputs(expanded);
const selector=graph.nodes.find(n=>n.kind==='step'&&n.op==='let'&&n.name==='origin_request'),edge=graph.edges.find(e=>e.to===selector.id&&e.to_port==='expr');
const leaf=graph.nodes.find(n=>n.id===edge.from),old=leaf.id;leaf.id='fee_origin_request_literal';for(const e of graph.edges){if(e.from===old)e.from=leaf.id;if(e.to===old)e.to=leaf.id;}
const output=P.compile(d,graph);if(!P.same(P.normalized(output),P.normalized(d)))throw Error('Shared inputs changed fee origin AST');
const data=JSON.stringify(publicDocument(output))+'\n',requestBytes=Buffer.byteLength(JSON.stringify({recipe:publicDocument(output)}));if(requestBytes>=262144)throw Error('Fee origin structured save exceeds existing request limit');
const file=path.resolve(__dirname,'../recipes/protocols/ord-initial-fee-origin-from-bitcoin.json');if(process.argv.includes('--check')){if(fs.readFileSync(file,'utf8')!==data)throw Error('Fee origin graph differs from generator');}else fs.writeFileSync(file,data);
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),requestBytes,nodes:graph.nodes.length,edges:graph.edges.length}));
