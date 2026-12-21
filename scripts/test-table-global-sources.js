'use strict';
// node scripts/test-table-global-sources.js
// Use the real expression compiler, workbook identity and child projections.
// The service stub enforces pinned requests and records every attempted write.
const assert=require('node:assert/strict');
global.window=global;
const prefs=new Map();
Object.defineProperty(global,'localStorage',{value:{getItem:k=>prefs.get(k),setItem:(k,v)=>prefs.set(k,v)},configurable:true});
for(const name of ['bitcoin-sheet','table-expressions','table-derived','table-track-jobs','table-child-tracks','table-index-definitions'])
  require('../ui/shell/'+name+'.js');
const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
const config={functions:[],external:[],formulas:[
  {scope:'outputs',source:'Adjusted = value_sats + 20'},
  {scope:'blocks',source:'Block hash = 7'},
  {scope:'blocks',source:'Running = SUM_BEFORE(height, 8) + height'},
  {scope:'inputs',source:'Twin = input_index * 2'}
]};
const engine=GatewayExpressions.compile({columns,...config});
const workbook=()=>({columns,config,fields:engine.fields,data:{format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',
  expressions:'table-expression-v1',fingerprint:engine.fingerprint,recipe:config}});
const child=GatewayExpressions.childBook({name:'Parts',parent:'witnesses',count:'2',
  fields:['Primary ID = item_index','ID = occurrence','Other ID = 3','Item length = data_length']},columns,[]);
const extra=GatewayExpressions.childBook({name:'Matches',parent:'inputs',count:'1',
  fields:['Result id = occurrence','Next ID = 3']},columns,[]);
global.GatewayTableChildren={books:()=>[child,extra]};
const group=GatewayChildTracks.group(child.data.recipe.child),idTrack=group+':id';
let book={...config},updates=0;
const create=()=>GatewayTableIndexDefinitions.create({read:()=>({book,engine}),workbook,hidden:new Set(['outputs.length']),
  commit:indexes=>{book={...book,indexes};},workChanged:()=>{++updates;}});
const model=create(),signal=new AbortController().signal;
const amount='outputs.value_sats',custom='custom:outputs:adjusted';
const requests=[],writes=()=>requests.filter(r=>r.action==='build'),hash=n=>String(n).padStart(64,'0');
const definition=recipe=>({mode:'fields',format:'gateway.table-run/1',runtime:'table-scan/1',recipe});
const isolate=field=>GatewayTableTrackJobs.isolate(field,workbook()).data;
const coords=['height','block_hash','tx_index','txid'];
const raw={header:['height','block_hash','timestamp','nonce','transaction_count'],transactions:[...coords,'version','input_count'],
  inputs:[...coords,'input_index','prev_txid','prev_vout'],outputs:[...coords,'output_index','value_sats','script_pubkey'],
  witnesses:[...coords,'input_index','item_index','data_length','data'],operations:[...coords,'input_index','item_index','opcode','token_index']};
const records=[];
function add(kind,from,to,fields,recipe,state='ready'){
  const n=(records.length+1)*2;
  const pin={kind,revision:hash(n),...(['hashes','bitcoin'].includes(kind)?{}:{id:hash(n+1)})};
  const record={pin,from,to,state,fields,indexes:[],definition:recipe&&definition(recipe)};
  records.push(record);return record;
}
const fixed=add('bitcoin',0,1,raw,null,'partial'),segment=add('segments',2,4,raw,null,'resume');
const live=add('live',5,5,raw,null,'resume'),hashes=add('hashes',7,7,{blocks:['height','block_hash']});
const projected={outputs:[...coords,'output_index','Adjusted']};
const formula=add('calculation',0,1,projected,isolate(engine.fields[0]));
const rolling=add('live-calculation',5,5,projected,isolate(engine.fields[0]));
const since=add('calculation',8,9,{blocks:['height','block_hash','Running']},isolate(engine.fields[2]));
const incomplete=add('calculation',9,10,{blocks:['height','block_hash','Running']},isolate(engine.fields[2]));
const sameLabel=add('calculation',9,10,{blocks:['height','block_hash','Block hash']},isolate(engine.fields[1]));
const wrong=add('calculation',19,20,projected,{...isolate(engine.fields[0]),fingerprint:hash(513)});
const tx=add('calculation',2,4,{transactions:coords},isolate({scope:'transactions',key:'txid'}));
const receipt=add('calculation',4,5,{witnesses:[...coords,'input_index','item_index','occurrence','ID']},
  GatewayChildTracks.project(child,['ID']).data);
const otherProjection=add('live-calculation',4,5,{witnesses:['Item length']},GatewayChildTracks.project(child,['Item length']).data);
const missing=add('bitcoin',0,-1,{},null,'damaged');
add('calculation',3,3,{},null,'damaged');
fixed.indexes.push({table:'outputs',field:'value_sats',state:'ready',etag:hash(98)});
live.indexes.push({table:'outputs',field:'value_sats',state:'damaged',etag:hash(99)});
const summary=r=>({...r.pin,from:r.from,to:r.to,state:r.state});
const snap=r=>({...summary(r),definition:r.definition});
let beforeReply=()=>{};
global.fetch=async(url,options)=>{
  const route=url.slice('/api/v1/table/'.length);
  const q=options.body?JSON.parse(options.body):{};
  requests.push({route,...q});
  assert.equal(options.credentials,'same-origin');
  assert.equal(options.cache,'no-store');
  const reply=data=>{beforeReply(q);return Response.json(data);};
  if(route==='calculations')return reply({runs:records.filter(r=>r.pin.kind==='calculation').map(snap)});
  if(route==='segments'||route==='live'){
    const s=route==='segments'?segment:live;
    if(!q.action){
      const source={...summary(s),fields:Object.keys(s.fields),checked_segments:0,keep:s===live?1:0};
      return reply(route==='segments'?{runs:[source]}:{sources:[source],runs:records.filter(r=>r.pin.kind==='live-calculation').map(snap)});
    }
    assert.deepEqual(q,{action:'verify',id:s.pin.id,previous:s.pin.revision,max_chunks:32});
    s.state=s===segment?'partial':'ready';
    return reply({...summary(s),checked_segments:1});
  }
  assert.equal(route,'secondary');
  if(q.action==='sources')return reply({sources:[...records.map(summary),summary(segment)]});
  const src=records.find(r=>r.pin.revision===q.source.revision);
  assert.deepEqual(src.pin,q.source);
  if(q.action==='build'){
    const prior=src.indexes.find(i=>i.table===q.table&&i.field===q.field);
    assert.equal(q.previous,prior?.etag||'');assert(!q.repair);
    assert(!prior||prior.state==='updating');
    if(prior)Object.assign(prior,{etag:hash(101),state:'ready'});
    else src.indexes.push({table:q.table,field:q.field,etag:hash(100),state:'updating'});
  }else assert.equal(q.action,'describe');
  const {from,to,fields,indexes}=src;
  return reply({from,to,fields,indexes,source:src.pin,partial:src.state==='partial',target_to:src===segment?12:to,
    coverage:[{from,to}],field_coverage:src===fixed?{'outputs.value_sats':[{from:0,to:0}]}:{}});
};

(async()=>{
  const original=structuredClone(book);
  const first=model.secondary();
  assert.deepEqual(first.definitions.map(d=>d.track),['transactions.txid','inputs.prev_txid',amount,idTrack,'child:matches:result%20id']);
  assert.equal(model.globalKey('headers'),'blocks.timestamp');
  assert.equal(model.globalKey('outputs'),amount);
  assert.equal(model.globalKey(group),idTrack);
  assert.equal(model.globalAutomatic('headers'),null);
  assert.equal(model.setGlobalAutomatic('headers',true),null);
  assert.equal(model.globalAutomatic('inputs'),true);
  assert.equal(model.setGlobalAutomatic('inputs',false),false);
  assert.equal(updates,1);
  assert(!create().globalAutomatic('inputs'));
  assert(!model.secondary().definitions.some(d=>d.track==='inputs.prev_txid'));
  assert(model.setGlobalAutomatic('inputs',true));
  assert.equal(model.list().length,0);
  await model.onSave()('bitcoin',summary(fixed),signal);
  assert.equal(requests.length,0);
  assert.deepEqual(book,original);
  const manual={...model.fields().find(f=>f.track===amount),name:'Manual amount',automatic:false};
  await model.save(manual);
  assert.equal(model.globalAutomatic('outputs'),null);
  assert.equal(model.setGlobalAutomatic('outputs',true),null);
  assert.equal(model.secondary().definitions.filter(d=>d.track===amount).length,1);
  assert(!model.secondary().definitions.find(d=>d.track===amount).enabled);
  await model.remove(amount);
  assert.equal(model.globalAutomatic('outputs'),true);
  await assert.rejects(model.globalSources('outputs',signal,null,{from:1,to:0}),/ordered/);
  const zero=await model.globalSources('outputs',signal,null,{to:0});
  assert.deepEqual(zero.sources.map(s=>s.source),[fixed.pin,formula.pin]);
  assert(!requests.some(q=>q.action==='verify'));
  assert.equal(requests.filter(q=>q.action==='describe').length,2);
  requests.length=0;
  const notices=[],out=await model.globalSources('outputs',signal,m=>notices.push(m));
  assert.equal(requests.filter(q=>q.action==='verify').length,2);
  assert.equal(requests.filter(q=>q.action==='describe').length,5);
  assert.deepEqual(out.sources.map(s=>s.source),[fixed,segment,live,formula,rolling].map(r=>r.pin));
  assert(out.warnings.some(m=>m.includes('lookup is damaged')));
  assert(out.warnings.some(m=>m.includes('calculation is damaged')));
  assert(out.warnings.some(m=>m.includes('incomplete')));
  assert(out.warnings.some(m=>m.includes('unavailable')));
  const field=(view,track)=>view.fields.find(d=>d.track===track);
  assert(field(out,'outputs.length').hidden&&!field(out,'outputs.length').lookup.available);
  assert.deepEqual(field(out,amount).lookup,{available:3,ready:1,damaged:1});
  assert.equal(field(out,custom).lookup.available,2);
  assert.equal(field(out,'position:txid').lookup.available,5);
  assert(!field(out,'position:output_index'));
  const keys=(v,r)=>Object.fromEntries(v.sources.find(s=>s.source.revision===r.pin.revision).columns.map(k=>[k.key,k.field]));
  assert.equal(keys(out,rolling)[custom],'Adjusted');
  assert.equal(keys(out,formula)['outputs.output_index'],'output_index');
  assert(!Object.hasOwn(keys(out,formula),amount));
  // A cold segment from a different scope has no bearing on this view.
  // Neither recheck it nor flag an unrelated hole in saved output rows.
  Object.assign(segment,{state:'resume',fields:{header:['height']}});
  const subset=await model.globalSources('outputs',signal);
  assert(!subset.warnings.some(m=>m.includes('checking')));
  assert(!subset.sources.some(s=>s.source.id===segment.pin.id));
  assert.equal(requests.filter(q=>q.action==='verify').length,2);
  // Another view can finish verifying the pin between catalogue reads.
  Object.assign(segment,{state:'resume',fields:raw});
  beforeReply=q=>{if(q.action==='sources')segment.state='partial';};
  const raced=await model.globalSources('outputs',signal);
  beforeReply=()=>{};
  assert(raced.sources.some(s=>s.source.id===segment.pin.id));
  assert(!raced.warnings.some(m=>m.includes('checking')));
  assert.equal(requests.filter(q=>q.action==='verify').length,2);
  for(const name of GatewayBitcoinSheet.fieldGroups){
    const view=await model.globalSources(name,signal);
    assert(field(view,model.globalKey(name)),name);
    assert(!view.sources.some(s=>[wrong,missing,incomplete,receipt,otherProjection].some(r=>r.pin.revision===s.source.revision)));
    if(name==='script'){
      assert(view.sources.every(s=>s.table==='operations'));
      assert(field(view,'position:input_index')&&field(view,'position:item_index')&&!field(view,'position:output_index'));
    }
    if(name==='headers'){
      assert(view.sources.every(s=>s.table==='header'));
      assert(!field(view,'blocks.block_hash'));assert(field(view,'position:block_hash'));
    }
    if(name==='blocks'){
      assert.equal(keys(view,since)['custom:blocks:running'],'Running');
      assert.equal(keys(view,sameLabel)['custom:blocks:block hash'],'Block hash');
      assert.equal(keys(view,sameLabel)['blocks.block_hash'],'block_hash');
      assert.equal(keys(view,hashes)['blocks.height'],'height');
    }
    if(name==='transactions')assert.equal(keys(view,tx)['transactions.txid'],'txid');
  }
  const childData=await model.globalSources(group,signal);
  assert.deepEqual(childData.sources.map(s=>s.source),[receipt.pin,otherProjection.pin]);
  assert.deepEqual(keys(childData,receipt),{[idTrack]:'ID'});
  assert.equal(writes().length,0);
  let result=await model.buildGlobal('outputs',amount,signal);
  assert.deepEqual([result.built,result.ready,result.damaged],[1,2,1]);
  assert.equal(writes().length,2);
  assert(writes().every(q=>q.source.id===segment.pin.id&&q.table==='outputs'&&q.field==='value_sats'&&!q.repair));
  result=await model.buildGlobal('outputs',amount,signal);
  assert.deepEqual([result.built,result.ready,result.damaged],[0,2,1]);
  assert.equal(writes().length,2);
  assert.equal((await model.buildGlobal('outputs',custom,signal,null,{from:5})).built,1);
  assert.equal(writes().at(-1).source.id,rolling.pin.id);
  assert.equal((await model.buildGlobal('outputs',custom,signal)).built,1);
  assert.equal((await model.buildGlobal('outputs','position:txid',signal)).built,5);
  assert.equal((await model.buildGlobal(group,idTrack,signal)).built,1);
  assert.equal(writes().at(-1).field,'ID');
  const def=first.definitions.find(d=>d.track===idTrack);
  const saved={definition:def,receipt:snap(receipt),source:receipt.pin,from:receipt.from,to:receipt.to,signal};
  const count=writes().length;
  await model.secondary().build(saved);
  assert.equal(writes().length,count);
  await assert.rejects(model.secondary().build({...saved,receipt:snap(otherProjection)}),/different rules/);
  assert.equal(model.setGlobalAutomatic(group,false),false);
  await assert.rejects(first.build(saved),/changed/);
  await assert.rejects(model.globalSources('missing',signal),/existing/);
  await assert.rejects(model.buildGlobal('inputs',custom,signal),/changed/);
  const abort=new AbortController();
  beforeReply=q=>{if(q.action==='describe')abort.abort();};
  await assert.rejects(model.buildGlobal('inputs','inputs.prev_txid',abort.signal),{name:'AbortError'});
  beforeReply=q=>{if(q.action==='describe')book={...book,name:'Replacement'};};
  await assert.rejects(model.buildGlobal('inputs','inputs.prev_txid',signal),/settings changed/);
  assert.equal(writes().length,count);
  console.log('PASS global bindings, cold verification, coordinates, rolling and sparse coverage, history, child identity, explicit overrides and safe lookup builds');
})().catch(e=>{console.error(e);process.exitCode=1;});
