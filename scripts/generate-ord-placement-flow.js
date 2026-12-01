'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-flow-program.js');require('../ui/shell/recipe-ord-flow.js');
const P=globalThis.GatewayRecipeFlowProgram,copy=x=>JSON.parse(JSON.stringify(x));
const lit=(kind,value)=>({literal:{kind,[kind]:value}}),T=x=>lit('text',x),U=x=>lit('uint',String(x)),B=x=>lit('bool',x);
const V=name=>({var:name}),F=field=>({field}),C=(call,...args)=>({call,args}),G=(object,key)=>C('get',object,T(key));
const set=(name,expr)=>({op:'let',name,expr}),eq=(a,b)=>C('eq',a,b),le=(a,b)=>C('less_equal',a,b),not=x=>C('not',x);
const when=(expr,body,otherwise)=>({op:'if',expr,body,...(otherwise?{else:otherwise}:{})});
const put=(table,key,expr)=>({op:'put',table,key,expr}),del=(table,key)=>({op:'delete',table,key}),read=(name,table,key)=>({op:'read',name,table,key});
const decimal=x=>C('decimal_format',x);
const candidate=D.read(JSON.stringify(JSON.parse(fs.readFileSync(path.resolve(__dirname,'../recipes/candidates/ord-provenance-placement.json'),'utf8')).definition));
const producer=globalThis.GatewayOrdFlow.inventoryDefinition();
const pending='placement_pending',outputs='placement_outputs',result='placements';
const record=V('layout_record');
// Counts are accumulated as events arrive. No division opcode, oversized
// range, transaction-sized list, or live builder across event exits is needed.
const bump=name=>[set(name+'_tail',C('add_uint',V(name+'_tail'),U(1))),when(eq(V(name+'_tail'),U(4096)),[set(name+'_chunks',C('add_uint',V(name+'_chunks'),U(1))),set(name+'_tail',U(0))])];
const reset=name=>[set(name+'_chunks',U(0)),set(name+'_tail',U(0))];
function range(name,chunks,tail,body){
  const index=V(name+'_index');
  return [set(name+'_index',U(0)),{op:'for_range',name:name+'_chunk',expr:chunks,body:[{op:'for_range',name:name+'_within',expr:U(4096),body:[...body(index),set(name+'_index',C('add_uint',index,U(1)))]}]},
    {op:'for_range',name:name+'_last',expr:tail,body:[...body(index),set(name+'_index',C('add_uint',index,U(1)))]}];
}
function policyExpr(e){
  if(e.literal)return copy(e);
  if(e.var)return V('placement_'+e.var);
  if(e.field){
    if(['height','tx_index'].includes(e.field))return copy(e);
    if(e.field==='input_present')return B(true);
    if(['input_index','unbound','has_pointer','pointer'].includes(e.field))return G(record,e.field);
    throw Error('Private source field leaked: '+e.field);
  }
  if(e.call)return C(e.call,...(e.args||[]).map(policyExpr));
  if(e.object)return {object:Object.fromEntries(Object.entries(e.object).map(([k,v])=>[k,policyExpr(v)]))};
  throw Error('Unsupported placement expression');
}
let loopSequence=0;
function policySteps(list){return list.flatMap(s=>{
  if(s.op==='let'&&s.name==='own_input'){
    // bitcoin.events rejects null inputs in every non-coinbase transaction;
    // the inventory never recognizes a coinbase envelope. This is a Bitcoin
    // transport invariant, not a hidden Ord eligibility decision.
    return [set('placement_own_input',B(false))];
  }
  if(s.op==='for_each'){
    const name='placement_loop_'+(++loopSequence),isOutput=s.expr.field==='outputs';
    if(!isOutput&&s.expr.field!=='inputs_coinbase')throw Error('Unknown private iteration');
    return range(name,isOutput?V('layout_outputs_chunks'):G(record,'input_chunks'),isOutput?V('layout_outputs_tail'):G(record,'input_tail'),index=>[
      ...(isOutput?[read(name+'_value',outputs,decimal(index))]:[]),
      set('placement_'+s.name,{object:{index,value:isOutput?V(name+'_value'):B(false)}}),...policySteps(s.body||[])
    ]);
  }
  if(s.op==='emit'){
    const columns={ref:G(record,'ref'),id:G(record,'id'),block:F('block'),height:F('height'),txid:F('txid'),tx_index:F('tx_index'),reveal_index:G(record,'reveal_index'),input_index:G(record,'input_index')};
    for(const name of ['state','note','position','has_output','output_index','offset'])columns[name]=V('placement_'+name);
    return [{op:'require',name:'placement_policy_error',expr:eq(V('placement_error'),T(''))},put(result,G(record,'ref'),{object:columns})];
  }
  const r={op:s.op};if(s.name)r.name='placement_'+s.name;if(s.table)r.table=s.table;
  for(const key of ['expr','key'])if(s[key])r[key]=policyExpr(s[key]);
  for(const key of ['body','else'])if(s[key])r[key]=policySteps(s[key]);
  return [r];
});}
const policy=policySteps(candidate.ordered.steps[0].body);
function producerSteps(list){return list.flatMap(s=>{
  if(s.op==='emit'&&s.table==='reveals'){
    const row=s.expr.object;
    return [when(C('or',eq(V('layout_target_id'),T('')),eq(V('layout_target_id'),copy(row.id))),[
      put(pending,decimal(V('layout_pending_count')),{object:{ref:copy(row.ref),id:copy(row.id),reveal_index:copy(row.reveal_index),input_index:copy(row.input_index),unbound:copy(row.unrecognized_even_field),has_pointer:copy(row.has_pointer),pointer:copy(row.pointer),input_chunks:V('layout_inputs_chunks'),input_tail:V('layout_inputs_tail')}}),
      ...bump('layout_pending'),set('layout_pending_count',C('add_uint',V('layout_pending_count'),U(1)))
    ])];
  }
  // These ordered diagnostic rows use block_and_diagnostic keys; preserve their pinned row shape.
  if(s.op==='emit'&&s.table==='diagnostics'){const row=copy(s.expr);delete row.object.ordinal;return [put('diagnostics',C('text_concat',C('text_concat',F('block'),T(':')),copy(s.key)),row)];}
  const r=copy(s);for(const key of ['body','else'])if(s[key])r[key]=producerSteps(s[key]);return [r];
});}
const havePending=not(eq(C('add_uint',V('layout_pending_chunks'),V('layout_pending_tail')),U(0)));
const body=[
  // Empty selects every occurrence. A canonical inscription ID selects only
  // that occurrence before staging, policy evaluation or lazy amount reads.
  set('layout_target_id',T('')),
  when(eq(F('kind'),T('tx_begin')),[...reset('layout_inputs'),...reset('layout_outputs'),...reset('layout_pending'),set('layout_pending_count',U(0))]),
  ...producerSteps(producer.ordered.steps[0].body),
  when(eq(F('kind'),T('input')),bump('layout_inputs')),
  when(eq(F('kind'),T('output')),[when(havePending,[put(outputs,decimal(F('vout')),F('value')),...bump('layout_outputs')])]),
  when(eq(F('kind'),T('tx_end')),[
    ...range('layout_reveal',V('layout_pending_chunks'),V('layout_pending_tail'),index=>[read('layout_record',pending,decimal(index)),...copy(policy),del(pending,decimal(index))]),
    ...range('layout_cleanup',V('layout_outputs_chunks'),V('layout_outputs_tail'),index=>[del(outputs,decimal(index))])
  ])
];
const d={format:'gateway-recipe',version:1,id:'ord-provenance-placement-from-bitcoin',name:'Initial Ord provenance placement from Bitcoin bytes',source:'bitcoin.events',execution_profile:'gateway-ordered-streaming-v2',origin:0,history:'ordered',storage:'tables.cow.v1',dependencies:[],lookups:copy(candidate.lookups),
  tables:[{name:pending,key:'reveal_index'},{name:outputs,key:'vout'},{name:result,key:'ref'},{name:'diagnostics',key:'block_and_diagnostic'}],ordered:{steps:[{op:'for_events',body}]}};
const expanded=P.fromDefinition(d);if(!expanded)throw Error('Placement composition exceeds the ordinary graph contract');
const graph=P.shareInputs(expanded);
// Keep the caller-editable selector independent of unrelated empty literals.
// Ordinary "Share repeated inputs" may merge it again in a user draft; the
// pinned native specialization accepts only this exact dedicated template leaf.
const selector=graph.nodes.find(n=>n.kind==='step'&&n.op==='let'&&n.name==='layout_target_id');
const selectorEdge=graph.edges.find(e=>e.to===selector.id&&e.to_port==='expr');
const selectorLeaf=copy(graph.nodes.find(n=>n.id===selectorEdge.from));
selectorLeaf.id='placement_target_literal';graph.nodes.push(selectorLeaf);selectorEdge.from=selectorLeaf.id;
const resultJSON=P.compile(d,graph),file=path.resolve(__dirname,'../recipes/protocols/ord-provenance-placement-from-bitcoin.json'),data=JSON.stringify(publicDocument(resultJSON))+'\n';
if(!P.same(P.normalized(resultJSON),P.normalized(d)))throw Error('Shared graph changed the placement program');
if(Buffer.byteLength(JSON.stringify({recipe:publicDocument(resultJSON)}))>=262144)throw Error('Structured placement save exceeds the existing request limit');
if(process.argv.includes('--check')){if(fs.readFileSync(file,'utf8')!==data)throw Error('Public placement graph differs from generated AST');}
else fs.writeFileSync(file,data);
console.log(JSON.stringify({file,bytes:Buffer.byteLength(data),nodes:graph.nodes.length,edges:graph.edges.length,source:resultJSON.source}));
