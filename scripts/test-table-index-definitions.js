'use strict';
// node scripts/test-table-index-definitions.js
// No client or browser required. Use real Table field identities with a pinned,
// in-memory source catalogue. Browser tests exercise the Go storage path.
const assert=require('node:assert/strict');
global.window=global;
for(const name of ['bitcoin-sheet','table-expressions','table-derived','table-track-jobs','table-index-definitions'])
  require('../ui/shell/'+name+'.js');
require('../ui/shell/index-timeline.js');
require('../ui/shell/table-index-tracks.js');
const span=(from,to=from)=>({from,to});
assert.deepEqual(GatewayIndexTracks.reviewPlan(span(1,18),[span(14,22),span(3),span(0),span(4,7)],[span(0,8),span(7,9),span(12)]),
  {local:[span(3,7),span(14,18)],other:[span(1,2),span(8,9),span(12)],missing:[span(10,11),span(13)]});
assert.deepEqual(GatewayIndexTracks.reviewPlan(span(0,1e9),[],[]),
  {local:[],other:[],missing:[span(0,1e9)]});
const api=GatewayTableIndexDefinitions;
const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
const config={functions:[],external:[],formulas:[
  {scope:'blocks',source:'Since = SUM_BEFORE(height,169) + height'},
  {scope:'blocks',source:'Block hash = 7'},
  {scope:'outputs',source:'Twenty = value_sats + 20'}
]};
const engine=GatewayExpressions.compile({columns,...config});
let book={name:'Definitions',...config};
const workbook=()=>({columns,config,fields:engine.fields,data:{format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',
  expressions:'table-expression-v1',fingerprint:engine.fingerprint}});
const hidden=new Set(['blocks.nonce']);
const model=api.create({workbook,hidden,read:()=>({book,engine}),commit:indexes=>{book={...book,indexes};}});
const fields=model.fields(),raw='outputs.value_sats',custom='custom:blocks:since';
const add=(track,name,automatic=true)=>model.save({...fields.find(f=>f.track===track),name,automatic});
const requests=[],spans=[{from:0,to:1},{from:8,to:10}],fixed={kind:'bitcoin',revision:'1'.repeat(64)};
const segment={kind:'segments',id:'2'.repeat(64),revision:'3'.repeat(64)};
const calc={kind:'calculation',id:'4'.repeat(64),revision:'5'.repeat(64)};
const sources=[{...fixed,name:'Short',from:0,to:10,state:'partial'},{...segment,name:'Long',from:20,to:39,state:'partial'},
  {...calc,from:169,to:170,name:'Replay',state:'ready'}];
const run={...sources[2],definition:{mode:'fields',format:'gateway.table-run/1',runtime:'table-scan/1',
  recipe:GatewayTableTrackJobs.isolate(engine.fields[0],workbook()).data}};
const indexes=new Map();
let override={},wrongCoverage=false,stall=false,catalogues=0,refusePolicy=false;
global.fetch=async(url,options)=>{
  if(url.endsWith('/calculations')){catalogues++;return Response.json({runs:[{...run,...override}]});}
  assert(url.endsWith('/secondary'));
  const q=JSON.parse(options.body);
  requests.push(q);
  if(q.action==='sources')return Response.json({sources});
  const s=sources.find(r=>r.kind===q.source.kind);
  assert(s);assert.equal(s.revision,q.source.revision);
  const meta={source:q.source,from:s.from,to:s.to,partial:s.state==='partial',target_to:s===sources[1]?70:s.to,
    coverage:s===sources[0]?spans:[{from:s.from,to:s.to}]};
  const id=JSON.stringify([s.kind,q.table,q.field]);
  if(q.action==='filter'){
    if(wrongCoverage)meta.coverage=[];
    return Response.json({...meta,table:q.table,field:q.field,rows:[]});
  }
  if(q.action==='policy'){
    if(refusePolicy&&s===sources[1])return Response.json({error:'Source revision changed'},{status:409});
    const index=indexes.get(id);
    assert(index);
    assert.equal(q.previous,index.etag);
    index.manual=q.manual;
    index.etag=q.previous+'-changed';
  }
  if(q.action==='build'){
    const old=indexes.get(id);
    assert.equal(q.previous,old?.etag||'');
    assert.equal(!!q.repair,old?.state==='damaged');
    indexes.set(id,{table:q.table,field:q.field,state:!old||stall?'updating':'ready',etag:stall&&old?q.previous:!old?'one':'two'});
  }
  const data={...meta,fields:s===sources[2]?{blocks:['Since','block_hash']}:{outputs:['value_sats','script_pubkey']},
    indexes:Array.from(indexes).filter(([k])=>JSON.parse(k)[0]===s.kind).map(([,v])=>v)};
  if(s===sources[0])data.field_coverage={'outputs.value_sats':spans};
  return Response.json(data);
};

(async()=>{
  assert.equal(new Set(fields.map(f=>f.track)).size,fields.length);
  assert(fields.some(f=>f.group==='headers'&&f.track==='blocks.nonce'&&f.hidden));
  assert(fields.some(f=>f.track===custom&&f.historyFrom===169));
  const bad={name:'A',track:raw,enabled:true};
  for(const changes of [{name:''},{name:'TABLE'},{name:'\u202eBAD'},{enabled:1},{id:fixed.revision},{source:fixed},{armed:true}])
    assert.throws(()=>api.clean([{...bad,...changes}]));
  assert.throws(()=>api.validate([{...bad,track:'custom:blocks:missing'}],engine.fields),/original field/);
  await add(raw,'Amounts');
  await assert.rejects(add(raw,'Other'),/already/);
  await assert.rejects(add('blocks.height','amounts'),/different name/);
  await add('outputs.script_pubkey','Scripts',false);
  await add(custom,'Running');
  assert.equal(requests.length,0);
  assert.deepEqual(Object.keys(book.indexes[0]).sort(),['enabled','name','track']);
  const first=model.secondary();
  assert.equal(first.definitions[2].fingerprint,engine.fields[0].fingerprint);
  assert(!first.definitions[0].fingerprint);
  const cancel=new AbortController(),signal=cancel.signal;
  const {sources:[short,long]}=await model.describe(raw,signal);
  assert.deepEqual(short.coverage,spans);assert(short.partial);
  assert.equal(long.target_to,70);assert.deepEqual(long.coverage,[{from:20,to:39}]);
  const scripts=await model.describe('outputs.script_pubkey',signal);
  assert.equal(scripts.sources[0].partial,false);
  await model.filter(raw,short,{},signal);
  await assert.rejects(model.filter(raw,{...short,field:'script_pubkey'},{},signal),/changed/);
  wrongCoverage=true;await assert.rejects(model.filter(raw,short,{},signal),/changed/);wrongCoverage=false;
  const context={definition:first.definitions[0],source:fixed,from:0,to:10,signal};
  await first.build(context);
  assert.equal(requests.filter(q=>q.action==='build').length,2);
  await first.build(context);
  assert.equal(requests.filter(q=>q.action==='build').length,2);
  assert.equal(await model.onSave()('bitcoin',sources[0],signal),'');
  assert.equal(requests.filter(q=>q.action==='build').length,2);
  assert.equal((await model.describe(custom,signal)).sources.length,1);
  await first.build({definition:first.definitions[2],source:calc,from:169,to:170,signal});
  assert.equal(requests.at(-1).field,'Since');
  const checked={definition:first.definitions[2],source:calc,from:169,to:170,signal,receipt:run};
  const before=catalogues;
  for(let i=0;i<64;i++)await first.build(checked);
  assert.equal(catalogues,before,'each receipt already has its verified source');
  assert(requests.slice(-64).every(q=>q.action==='describe'&&Object.keys(q).length===2&&!q.receipt));
  for(const changes of [{id:'a'.repeat(64)},{revision:'b'.repeat(64)},{from:170},{state:'stale'}])
    await assert.rejects(first.build({...checked,receipt:{...run,...changes}}),/different rules/);
  override={definition:{...run.definition,recipe:{...run.definition.recipe,fingerprint:'changed'}}};
  assert.equal((await model.describe(custom,signal)).sources.length,0);
  await assert.rejects(first.build({definition:first.definitions[2],source:calc,from:169,to:170,signal}),/different rules/);
  override={};
  const stored=indexes.get(JSON.stringify(['bitcoin','outputs','value_sats']));
  Object.assign(stored,{state:'damaged'}); // repairing identical data restores the original catalogue tag
  await assert.rejects(first.build(context),/confirmation/);
  const damaged=(await model.describe(raw,signal)).sources[0];
  await model.build(raw,damaged,signal,null,{repair:true});
  assert.equal(requests.at(-1).repair,true);
  stall=true;
  await assert.rejects(model.build(raw,long,signal),/stopped/);
  stall=false;
  await model.save({...fields.find(f=>f.track===raw),id:raw,name:'New amounts',automatic:false});
  await assert.rejects(first.build(context),/settings changed/);
  const repaired=indexes.get(JSON.stringify(['bitcoin','outputs','value_sats']));
  assert.equal(repaired.manual,true);
  const current={...fields.find(f=>f.track===raw),id:raw,name:'New amounts',automatic:true};
  // A malformed tab cannot change the on-disk policy.
  await assert.rejects(model.save({...current,name:''}),/plain index/);
  assert.equal(repaired.manual,true);
  refusePolicy=true;
  await assert.rejects(model.save(current),/revision changed/);
  assert.equal(repaired.manual,true,'Earlier ranges retained their policy after a later conflict');
  assert.equal(model.list()[0].automatic,false);
  refusePolicy=false;
  await model.save(current);
  assert.equal(repaired.manual,false);
  await model.remove(raw);
  assert.equal(repaired.manual,true);
  assert.equal(model.list().length,2);
  cancel.abort();
  await assert.rejects(model.describe(custom,signal),{name:'AbortError'});
  // All native formulas, even if hidden, use Timeline's exact fingerprint.
  const all=fields.filter(f=>!f.track.startsWith('custom:'));
  book={...book,indexes:all.map(f=>({track:f.track,name:f.track,enabled:true}))};
  const defs=model.secondary().definitions;
  for(const f of all){
    const isolated=GatewayTableTrackJobs.isolate({scope:f.scope,key:f.field},workbook());
    assert.equal(defs.find(d=>d.track===f.track).fingerprint,isolated?.fields[0].fingerprint);
  }
  console.log('PASS secondary definitions, exact formula binding, gap coverage, idempotence, repair and '+all.length+' native fields');
})().catch(err=>{console.error(err);process.exitCode=1;});
