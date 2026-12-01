'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-flow-program.js');require('../ui/shell/recipe-ord-flow.js');
const P=globalThis.GatewayRecipeFlowProgram,copy=x=>JSON.parse(JSON.stringify(x));
const L=(kind,value)=>({literal:{kind,...(kind==='missing'?{}:{[kind]:value})}}),T=x=>L('text',x),U=x=>L('uint',String(x)),B=x=>L('bool',x),M=()=>L('missing');
const V=name=>({var:name}),F=field=>({field}),C=(call,...args)=>({call,args}),G=(object,key)=>C('get',object,T(key));
const set=(name,expr)=>({op:'let',name,expr}),eq=(a,b)=>C('eq',a,b),le=(a,b)=>C('less_equal',a,b);
const when=(expr,body,otherwise)=>({op:'if',expr,body,...(otherwise?{else:otherwise}:{})});
const put=(table,key,expr)=>({op:'put',table,key,expr}),del=(table,key)=>({op:'delete',table,key}),read=(name,table,key)=>({op:'read',name,table,key});
const decimal=x=>C('decimal_format',x),add=(a,b)=>C('add_uint',a,b),cat=(a,b)=>C('text_concat',a,b);
const envelopes='relationship_envelopes',declarations='relationship_declarations',result='relationships';
const pending=V('relationship_record');
const producer=globalThis.GatewayOrdFlow.inventoryDefinition();
const candidate=JSON.parse(fs.readFileSync(path.resolve(__dirname,'../recipes/candidates/ord-same-transaction-policy.json'),'utf8'));
if(candidate.reference!=='ord-b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414')throw Error('Review changed Ord policy reference');
// The default public recipe retains every canonical declaration. A native
// request changes this single visible ordinary literal, not the policy AST.
const requestDefault={enabled:{kind:'bool',bool:false},tx_index:{kind:'uint',uint:'0'},parent_height_present:{kind:'bool',bool:false},parent_height:{kind:'uint',uint:'0'}};
for(const name of ['parent_id_valid','child_id_valid','child_index_present','height_present'])requestDefault[name]={kind:'bool',bool:false};
for(const name of ['parent_index','child_id_index','child_record_index','height'])requestDefault[name]={kind:'uint',uint:'0'};
for(const name of ['parent_txid','child_id_txid','child_record_txid_fold','parent_declaration_fold'])requestDefault[name]={kind:'text',text:''};
const query=V('relationship_request'),queryEnabled=G(query,'enabled'),facts=V('relationship_facts');

// Transaction counts stay scalar. Chunking respects the generic 4096 range
// bound without persisting a transaction-sized list or extending the runtime.
const reset=name=>[set(name+'_chunks',U(0)),set(name+'_tail',U(0)),set(name+'_count',U(0))];
const bump=name=>[set(name+'_count',add(V(name+'_count'),U(1))),set(name+'_tail',add(V(name+'_tail'),U(1))),when(eq(V(name+'_tail'),U(4096)),[set(name+'_chunks',add(V(name+'_chunks'),U(1))),set(name+'_tail',U(0))])];
function range(name,chunks,tail,body){
  const index=V(name+'_index');
  return [set(name+'_index',U(0)),{op:'for_range',name:name+'_chunk',expr:chunks,body:[{op:'for_range',name:name+'_within',expr:U(4096),body:[...body(index),set(name+'_index',add(index,U(1)))]}]},
    {op:'for_range',name:name+'_last',expr:tail,body:[...body(index),set(name+'_index',add(index,U(1)))]}];
}
const childIndex=G(pending,'child_index'),parentIndex=G(pending,'parent_index');
const childRef=C('inscription_ref',F('height'),F('tx_index'),childIndex),childID=cat(cat(F('txid'),T('i')),decimal(childIndex));
function policyExpr(e){
  if(e.literal)return copy(e);
  if(e.var)return V('relationship_policy_'+e.var);
  if(e.field){
    const fields={
      parent_id_valid:B(true),child_id_valid:B(true),child_index_present:B(true),height_present:B(true),
      parent_txid:G(pending,'parent_txid'),parent_index:parentIndex,
      child_id_txid:F('txid'),transaction_txid_fold:F('txid'),child_record_txid_fold:F('txid'),
      child_id_index:childIndex,child_record_index:childIndex,height:F('height'),parent_declaration_fold:G(pending,'parent_id')
    };
    if(!fields[e.field])throw Error('Private source field leaked: '+e.field);
    return G(facts,e.field);
  }
  // Every staged row comes from this child's successfully decoded raw parent
  // field. Declaration membership is construction evidence, not host policy.
  if(e.call==='list_contains'&&e.args[1]?.field==='parent_declaration_fold')return V('relationship_declared');
  if(e.call)return C(e.call,...(e.args||[]).map(policyExpr));
  if(e.object)return {object:Object.fromEntries(Object.entries(e.object).map(([k,v])=>[k,policyExpr(v)]))};
  throw Error('Unsupported relationship expression');
}
function policySteps(list){return list.flatMap(s=>{
  if(s.op==='for_each'&&s.expr.field==='inputs_coinbase')return [set('relationship_policy_coinbase',V('relationship_coinbase'))];
  if(s.op==='let'&&['child','parent'].includes(s.name))return [read('relationship_policy_'+s.name,envelopes,decimal(G(facts,s.name==='child'?'child_id_index':'parent_index')))];
  if(s.op==='let'&&s.name==='parent_input')return [
    set('relationship_policy_parent_input',M()),
    // Owned Bitcoin events reject null inputs in non-coinbase transactions.
    // The bound is still an ordinary explicit policy condition.
    when(le(add(G(V('relationship_policy_parent'),'input_index'),U(1)),F('input_count')),[set('relationship_policy_parent_input',B(false))])
  ];
  if(s.op==='emit')return [when(queryEnabled,[
    set('relationship_declaration_error',T('')),
    when(C('not',V('relationship_declared')),[set('relationship_declaration_error',T('child does not declare parent'))]),
    set('relationship_admission_state',T('')),set('relationship_admission_reason',T('')),
    when(C('and',G(query,'parent_height_present'),C('not',le(G(query,'parent_height'),F('height')))),[
      set('relationship_admission_state',T('rejected')),set('relationship_admission_reason',T('Parent was revealed after the child.'))
    ]),
    put('relationship_query',T('result'),{object:{...policyExpr(s.expr).object,declared:V('relationship_declared'),declaration_error:V('relationship_declaration_error'),admission_state:V('relationship_admission_state'),admission_reason:V('relationship_admission_reason')}})
  ],[put(result,cat(cat(childRef,T(':')),decimal(G(pending,'declaration_index'))),{object:{
    ref:childRef,id:childID,parent_id:G(pending,'parent_id'),parent_index:parentIndex,declaration_index:G(pending,'declaration_index'),
    block:F('block'),height:F('height'),txid:F('txid'),tx_index:F('tx_index'),reveal_index:childIndex,
    ...Object.fromEntries(Object.entries(s.expr.object).map(([k,v])=>[k,policyExpr(v)]))
  }})])];
  const r={op:s.op};if(s.name)r.name='relationship_policy_'+s.name;
  if(s.table)throw Error('Unexpected private state table');
  for(const key of ['expr','key'])if(s[key])r[key]=policyExpr(s[key]);
  for(const key of ['body','else'])if(s[key])r[key]=policySteps(s[key]);
  return [r];
});}
const policy=policySteps(D.read(JSON.stringify(candidate.definition)).ordered.steps[0].body);
const canonicalFacts={
  parent_id_valid:B(true),child_id_valid:B(true),child_index_present:B(true),height_present:B(true),
  parent_txid:G(pending,'parent_txid'),parent_index:parentIndex,child_id_txid:F('txid'),transaction_txid_fold:F('txid'),child_record_txid_fold:F('txid'),
  child_id_index:childIndex,child_record_index:childIndex,height:F('height'),parent_declaration_fold:G(pending,'parent_id')
};
const requestFacts=Object.fromEntries(Object.keys(canonicalFacts).map(name=>[name,name==='transaction_txid_fold'?F('txid'):G(query,name)]));
let parentStages=0,revealStages=0;
function producerSteps(list){return list.flatMap(s=>{
  if(s.op==='builder_add'&&s.name==='parents_builder'){
    parentStages++;
    // The inventory already validated and decoded this raw declaration. Keep
    // its original field ordinal, including gaps from invalid declarations.
    return [copy(s),when(V('relationship_selected'),[when(queryEnabled,[
      when(C('and',eq(V('tx_envelope'),G(query,'child_id_index')),eq(V('parent_id'),G(query,'parent_declaration_fold'))),[set('relationship_declared',B(true))])
    ],[put(declarations,decimal(V('relationship_pending_count')),{object:{
      child_index:V('tx_envelope'),declaration_index:G(V('parent'),'index'),parent_id:V('parent_id'),
      parent_txid:C('bytes_hex',C('bytes_reverse',C('bytes_slice',V('parent_bytes'),U(0),U(32)))),
      parent_index:C('bytes_u64_le',C('bytes_slice',V('parent_bytes'),U(32),C('bytes_length',V('parent_bytes'))))
    }}),...bump('relationship_pending')])])];
  }
  if(s.op==='emit'&&s.table==='reveals'){
    revealStages++;
    return [when(V('relationship_selected'),[put(envelopes,decimal(s.expr.object.reveal_index),{object:{input_present:B(true),input_index:copy(s.expr.object.input_index),has_pointer:copy(s.expr.object.has_pointer)}}),...bump('relationship_envelope')])];
  }
  // These ordered diagnostic rows use block_and_diagnostic keys; preserve their pinned row shape.
  if(s.op==='emit'&&s.table==='diagnostics'){const row=copy(s.expr);delete row.object.ordinal;return [put('diagnostics',cat(cat(F('block'),T(':')),copy(s.key)),row)];}
  const r=copy(s);for(const key of ['body','else'])if(s[key])r[key]=producerSteps(s[key]);return [r];
});}
const inventory=producerSteps(producer.ordered.steps[0].body);
if(parentStages!==1||revealStages!==1)throw Error('Review inventory staging points');
const body=[
  set('relationship_request',L('object',requestDefault)),
  when(eq(F('kind'),T('tx_begin')),[...reset('relationship_pending'),...reset('relationship_envelope'),set('relationship_coinbase',F('coinbase')),set('relationship_declared',B(false)),set('relationship_selected',C('or',C('not',queryEnabled),eq(F('tx_index'),G(query,'tx_index'))))]),
  ...inventory,
  when(eq(F('kind'),T('tx_end')),[
    when(C('and',queryEnabled,V('relationship_selected')),[put(declarations,T('0'),{object:{}}),set('relationship_pending_tail',U(1))]),
    ...range('relationship_resolve',V('relationship_pending_chunks'),V('relationship_pending_tail'),index=>[
      read('relationship_record',declarations,decimal(index)),
      when(queryEnabled,[set('relationship_facts',{object:requestFacts})],[set('relationship_facts',{object:canonicalFacts}),set('relationship_declared',B(true))]),
      ...copy(policy),del(declarations,decimal(index))
    ]),
    ...range('relationship_cleanup',V('relationship_envelope_chunks'),V('relationship_envelope_tail'),index=>[del(envelopes,decimal(index))])
  ])
];
const d={format:'gateway-recipe',version:1,id:'ord-same-transaction-from-bitcoin',name:'Same-transaction Ord parent declarations from Bitcoin bytes',source:'bitcoin.events',execution_profile:'gateway-ordered-streaming-v2',origin:0,history:'ordered',storage:'tables.cow.v1',dependencies:[],
  tables:[{name:envelopes,key:'reveal_index'},{name:declarations,key:'ordinal'},{name:result,key:'ref_and_declaration'},{name:'diagnostics',key:'block_and_diagnostic'},{name:'relationship_query',key:'result'}],ordered:{steps:[{op:'for_events',body}]}};
const original=P.fromDefinition(d);if(!original)throw Error('Relationship composition exceeds ordinary graph structure');
const graph=P.shareInputs(original);
const selector=graph.nodes.find(n=>n.kind==='step'&&n.op==='let'&&n.name==='relationship_request');
const selectorEdge=graph.edges.find(e=>e.to===selector?.id&&e.to_port==='expr');
if(!selectorEdge)throw Error('Relationship request graph edge missing');
const selectorLeaf=copy(graph.nodes.find(n=>n.id===selectorEdge.from));
if(selectorLeaf.kind!=='literal')throw Error('Relationship request literal missing');
const oldLeaf=selectorLeaf.id;selectorLeaf.id='relationship_request_literal';selectorEdge.from=selectorLeaf.id;
graph.nodes.push(selectorLeaf);if(!graph.edges.some(e=>e.from===oldLeaf||e.to===oldLeaf))graph.nodes=graph.nodes.filter(n=>n.id!==oldLeaf);
const output=P.compile(d,graph);
if(!P.same(P.normalized(output),P.normalized(P.compile(d,original))))throw Error('Sharing inputs changed relationship instructions');
const data=JSON.stringify(publicDocument(output))+'\n',requestBytes=Buffer.byteLength(JSON.stringify({recipe:publicDocument(output)}));
if(requestBytes>262144)throw Error('Relationship graph exceeds public structured request bound');
const file=path.resolve(__dirname,'../recipes/protocols/ord-same-transaction-from-bitcoin.json');
if(process.argv.includes('--check')){if(fs.readFileSync(file,'utf8')!==data)throw Error('Public relationship graph differs from generated AST');}
else fs.writeFileSync(file,data);
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),requestBytes,nodes:graph.nodes.length,edges:graph.edges.length,source:output.source}));
