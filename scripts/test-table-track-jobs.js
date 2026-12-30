'use strict';
// node scripts/test-table-track-jobs.js
// Exercise the actual scanner and source clients against a disposable in-memory
// Table API. No browser, network, running Gateway or saved profile is involved.
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
const fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
global.window=global;
if(!globalThis.crypto)globalThis.crypto=require('node:crypto').webcrypto;
for(const file of ['bitcoin-sheet','table-expressions','table-derived','table-scan','table-export','table-runs',
  'table-segments','table-sources','table-continuous','table-calculations','table-track-live','table-track-jobs',
  'table-index-definitions','table-child-tracks','table-timeline'])
  require('../ui/shell/'+file+'.js');

const digest=x=>createHash('sha256').update(x).digest();
const sha=x=>digest(x).toString('hex');
const headers=[];
for(let height=0;height<150;height++){
  const previous_hash=headers.at(-1)?.block_hash||'0'.repeat(64);
  const header=Buffer.alloc(80);
  Buffer.from(previous_hash,'hex').reverse().copy(header,4);
  header.writeUInt32LE(height+100,68);
  const block_hash=digest(digest(header)).reverse().toString('hex');
  headers.push({height,block_hash,header_hex:header.toString('hex'),previous_hash,timestamp:height+100,transaction_count:1});
}
const at=i=>headers[i].block_hash;
const span=(from,to)=>({from,to});
const requestRange=(id,from,to,cap=true)=>({id,from,to,cap,from_hash:at(from),to_hash:at(to)});
const bitcoin=(scope,key)=>({scope,key,id:scope+'.'+key,name:GatewayBitcoinSheet.display(key)});
const time=bitcoin('blocks','timestamp'),amount=bitcoin('outputs','value_sats'),hash=bitcoin('blocks','block_hash');
const input=bitcoin('inputs','sequence'),op=bitcoin('script','opcode');
const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
function makeBook(source='Total = SCALE(Base)',external=[]){
  const config={external,functions:['SCALE(x) = x * 2','NEVER(x) = 1 / x'],formulas:[
    {scope:'blocks',source:'Base = height + 1'},{scope:'blocks',source},
    {scope:'outputs',source:'Ignored = NEVER(0)'},{scope:'blocks',source:'Block hash = 9'}]};
  return compileBook(config);
}
function compileBook(config){
  const engine=GatewayExpressions.compile({columns,...config});
  const data={format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',expressions:'table-expression-v1',
    fingerprint:engine.fingerprint};
  return {config,columns,fields:engine.fields,data};
}
const custom=(book,index=1)=>({...book.fields[index],id:'custom:blocks:'+book.fields[index].name.toLowerCase()});
let workers=0;
// The actual worker, including QuickJS and the formula validator, runs in
// a fresh global object. Only the worker message port is emulated.
const scripts=new Map();
global.Worker=class {
  constructor(route){
    assert.equal(route,'/shell/table-worker.js');
    const context=this.context=vm.createContext({TextEncoder,TextDecoder,performance,atob,btoa,setTimeout,clearTimeout,URL,crypto});
    context.self=context;
    context.importScripts=(...urls)=>urls.forEach(url=>{
      assert.match(url,/^\/shell\/table-[a-z]+\.js$/);
      if(!scripts.has(url))scripts.set(url,new vm.Script(fs.readFileSync(path.join(__dirname,'../ui',url),'utf8'),{filename:url}));
      scripts.get(url).runInContext(context);
    });
    context.postMessage=data=>{if(this.context)this.onmessage({data:structuredClone(data)});};
    context.importScripts(route);workers++;
  }
  postMessage(data){this.context.onmessage({data:structuredClone(data)});}
  terminate(){this.context=null;workers--;}
};

function fixture(blocks=headers,parts=[]){
  const at=i=>blocks[i].block_hash;
  const doc=new EventTarget(),win=doc.defaultView=new EventTarget();
  const f={doc,book:makeBook(),short:{state:'empty'},long:[],runs:[],posts:[],reads:[],values:[],updates:0,chunk:2};
  const ok=(body,status=200)=>({ok:status===200,status,json:async()=>structuredClone(body)});
  function segment(body){
    const {action,from,to,from_hash,to_hash,fields}=body;
    if(action==='create'){
      assert.equal(from_hash,at(from));assert.equal(to_hash,at(to));
      const id=sha(JSON.stringify([from,to,fields]));
      let s=f.long.find(a=>a.id===id);
      if(!s){
        s={id,from,to,fields,from_hash,to_hash,state:'active',revision:sha(id),through:from-1,
          verified_through:from-1,next:from,segments:0,checked_segments:0,bytes:0};
        f.long.push(s);
      }
      return ok(s);
    }
    const s=f.long.find(a=>a.id===body.id);
    assert.equal(s.revision,body.previous);
    if(action==='resume'||action==='verify'){
      assert.equal(s.state,'resume');
      const step=Math.min(body.max_chunks||1,f.verifyBatch||1,s.segments-s.checked_segments);
      s.checked_segments+=step;
      s.verified_through=Math.min(s.through,s.verified_through+2*step);
      s.state=s.checked_segments<s.segments?'resume':s.through===s.to?'ready':'active';
    }else{
      assert.equal(action,'advance');
      if(f.conflict)return ok({error:'Saved progress changed'},409);
      let end=Math.min(s.through+Math.min(f.segmentSize||2,body.max_blocks||512),s.to,body.share_to??Infinity);
      const blocked=s.fields.length>1&&s.next<=f.gap&&end>=f.gap;
      if(blocked)end=f.gap-1;
      if(end>s.through){
        s.bytes+=160;s.through=end;s.next=end+1;s.verified_through=end;
        s.segments++;s.checked_segments++;s.revision=sha(s.revision);
      }
      s.state=blocked?'blocked':s.through===s.to?'ready':'active';
      if(blocked)s.message='Missing local block '+s.next+'.';
      if(blocked&&f.reason)s.blocked_reason=f.reason;
      else delete s.blocked_reason;
    }
    return ok(s);
  }
  function append(body){
    const {from,from_hash,to,to_hash,fields,previous}=body;
    assert.equal(body.action,'append');assert.equal(from_hash,at(from));assert.equal(to_hash,at(to));
    const {owner,keep}=body;
    const id=sha(JSON.stringify(keep?['window',owner,keep,fields]:['live',from,from_hash,fields]));
    const old=f.long.find(s=>s.id===id);
    assert.equal(previous,old?.revision||'','A Live append must compare the latest exact revision');
    if(f.conflict)return ok({error:'Saved progress changed'},409);
    const next=old?.next??from;
    assert(to>=next&&to-next<512);
    let end=Math.min(next+f.chunk-1,to,body.share_to??Infinity);
    const blocked=fields.length>1&&next<=f.gap&&end>=f.gap;
    if(blocked){
      if(next===f.gap)return ok({error:'Missing local block '+next+'.'},409);
      end=f.gap-1;
    }
    const segments=(old?.segments||0)+1;
    const s={live:true,id,from,from_hash,to:end,to_hash:at(end),fields,revision:sha(previous+id),state:'ready',
      through:end,verified_through:end,next:end+1,segments,checked_segments:segments,bytes:80*(end-from+1),blocked,
      message:blocked?'Missing local block '+f.gap+'.':''};
    if(keep){
      assert.match(owner,/^[0-9a-f]{64}$/);assert.equal(to,next);
      const first=Math.max(from,to-keep+1),n=to-first+1;
      Object.assign(s,{owner,keep,from:first,from_hash:at(first),segments:n,checked_segments:n,bytes:n*80});
      f.runs=f.runs.filter(row=>row.source_id!==id||row.to>=first);
    }
    if(old)Object.assign(old,s);else f.long.push(s);
    if(f.lostAppend)throw Error('Lost Live response');
    return ok(s);
  }
  win.fetch=global.fetch=async (url,options)=>{
    options.signal.throwIfAborted();
    assert.equal(options.credentials,'same-origin');assert.equal(options.cache,'no-store');
    assert(url.startsWith('/api/v1/table/'));
    const [path,query]=url.slice('/api/v1/table/'.length).split('?');
    const q=new URLSearchParams(query);
    if(options.method==='POST'){
      const body=JSON.parse(typeof options.body==='string'?options.body:await options.body.text());
      if(path==='secondary')return ok(await f.secondaryAPI(body));
      f.posts.push({path,...body});
      await f.beforePost?.(body);
      if(path==='raw-track/release')return ok({released:true});
      if(path==='segments')return segment(body);
      if(path==='live')return body.action==='append'?append(body):segment(body);
      assert(['calculations','live/calculations'].includes(path));
      assert.equal(body.previous,'','Must never replace a calculation');
      const {values,previous,...header}=body;
      const id=sha(JSON.stringify(body.definition));
      if(f.runs.some(r=>r.id===id)||f.race)return ok({error:'Calculation changed'},409);
      const item={...header,id,state:'ready',values_hash:sha(JSON.stringify(values)),revision:sha(JSON.stringify(body))};
      if(path==='live/calculations'){
        const source=f.long.find(s=>s.live&&s.id===item.source_id);
        assert.equal(item.source_revision,source.revision);
        Object.assign(item,{live:true,current_source_revision:source.revision});
      }
      f.runs.push(item);f.values.push(values);
      if(f.lostResponse)throw Error('Lost response after publication');
      return ok(item);
    }
    f.reads.push(url);
    if(path==='bitcoin-fields'){
      if(!q.has('scope'))return ok(f.short);
      assert.equal(q.get('scope'),'header');
      const from=Number(q.get('from')??f.short.from),to=Number(q.get('to')??f.short.to);
      return ok({...f.short,total:to-from+1,rows:blocks.slice(from,to+1)});
    }
    if(path==='calculations'){
      const runs=f.runs.filter(r=>!r.live).map(r=>r.source_id&&
        f.long.find(s=>s.id===r.source_id)?.state!=='ready'?{...r,state:'stale'}:r);
      return ok({runs});
    }
    if(path==='live'){
      if(f.unavailable)return {ok:false,status:404,json:async()=>{throw SyntaxError('Unexpected token <');}};
      const sources=f.long.filter(s=>s.live);
      const runs=f.runs.filter(r=>r.live).map(r=>{
        const source=sources.find(s=>s.id===r.source_id);
        const verified=source?.state==='ready';
        return {...r,state:verified?'ready':'stale',current_source_revision:verified?source.revision:null};
      });
      return ok({sources,runs});
    }
    if(path==='blocks'){
      assert.equal(q.get('headers_only'),'1','Chain selection must be independent of changing body columns');
      const rows=q.has('eq.block_hash')?blocks.filter(b=>b.block_hash===q.get('eq.block_hash')):
        blocks.slice(Number(q.get('from')),Number(q.get('to'))+1);
      if(f.fork===rows[0].height)rows[0]={...rows[0],block_hash:sha('fork')};
      return ok({rows});
    }
    assert.equal(path,'segments');
    if(!q.has('id'))return ok({runs:f.long.filter(r=>!r.live)});
    const s=f.long.find(a=>a.id===q.get('id'));
    assert.equal(s.revision,q.get('revision'));
    if(!q.has('scope'))return ok(s);
    assert.equal(q.get('scope'),'scan');
    const start=q.has('hash')?blocks.findIndex(b=>b.block_hash===q.get('hash')):Number(q.get('height'));
    const end=start+Number(q.get('limit'));
    const batch=blocks.slice(start,end).map(header=>({...s,header,height:header.height,selected:header.block_hash,
      parts:parts[header.height]||{}}));
    if(f.stale)batch[0].revision=sha('changed');
    return ok({...s,blocks:batch});
  };
  f.open=()=>{
    f.jobs?.destroy();
    const workbook=()=>f.book;
    workbook.secondary=()=>f.secondary;
    const jobs=f.jobs=GatewayTableTrackJobs.create({doc,workbook,change:()=>f.onChange?.(),refresh:()=>f.updates++});
    jobs.sync([time,amount,hash,input,op,custom(f.book),custom(f.book,3)]);
    return jobs;
  };
  f.open();
  return f;
}

function defineLookups(f,...tracks){
  const builds=[];
  const definitions=tracks.map(field=>{
    const isolated=GatewayTableTrackJobs.isolate(field,f.book);
    const fingerprint=isolated?.fields.find(row=>row.name===isolated.data.recipe.name)?.fingerprint;
    return {name:'Find '+field.name,track:field.id,enabled:true,...(fingerprint?{fingerprint}:{})};
  });
  f.secondary={definitions,async build(request){
    const {definition,source,from,to,signal,progress}=request;
    signal.throwIfAborted();
    assert(!('allow_peers' in request));
    if(source.kind.endsWith('calculation')){
      assert.equal(request.receipt.id,source.id);
      assert.equal(request.receipt.revision,source.revision);
    }else assert.equal(request.receipt,undefined);
    progress('Checking saved rows');
    builds.push({definition,source,from,to});
    await f.onBuild?.(request);
  }};
  f.jobs.sync(tracks);
  return builds;
}

async function secondaryChecks(){
  {
    // Exercise the real recipe model and its compare-and-build loop. The
    // test service offers one native column and one isolated result vector.
    const f=fixture(),j=f.jobs,total=custom(f.book),built=new Set(),requests=[];
    const indexes=[time,total].map(t=>({track:t.id,name:'Lookup '+t.name,enabled:true}));
    const model=GatewayTableIndexDefinitions.create({read:()=>({book:{indexes},engine:f.book}),workbook:()=>f.book});
    f.secondary=model.secondary();
    f.secondaryAPI=async body=>{
      const {action,source}=body,raw=source.kind==='segments';
      const item=(raw?f.long:f.runs).find(s=>s.id===source.id);
      assert(item&&source.revision===item.revision);
      const table=raw?'header':'blocks',field=raw?'timestamp':'Total';
      if(action==='build'){
        assert.deepEqual(body,{action,source,table,field,previous:''});
        assert(!built.has(source.id));built.add(source.id);
      }else assert.equal(action,'describe');
      requests.push(action);
      return {source,from:item.from,to:item.to,fields:{[table]:[field]},
        indexes:built.has(source.id)?[{table,field,state:'ready',etag:sha(source.id)}]:[]};
    };
    j.sync([time,total]);j.arm(time.id,true);j.arm(total.id,true);await j.refresh();
    assert.deepEqual(requests,[]);
    await j.start(span(0,2));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(requests,['describe','build','describe','build']);
    const count=f.posts.length;
    await j.start(span(0,2));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(requests.slice(4),['describe','describe']);assert.equal(f.posts.length,count);
    const saved=f.secondaryAPI;
    f.secondaryAPI=async body=>{
      const result=await saved(body);
      return body.source.kind==='segments'?{...result,partial:true,coverage:[span(0,0)]}:result;
    };
    await j.start(span(0,2));
    assert.equal(j.status().state,'blocked');assert.match(j.status().message,/no longer covers/);
    assert.deepEqual(j.state(time.id).coverage,[span(0,2)]);
    assert.equal(j.state(total.id).state,'ready');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,calls=defineLookups(f,time,amount);
    const [byTime,byAmount]=f.secondary.definitions;
    byAmount.enabled=false;
    j.sync([time,amount]);j.arm(time.id,true);
    assert.deepEqual(j.state(time.id).secondary,[byTime.name]);
    assert.deepEqual(j.state(amount.id).secondary,[]);
    const secondaryToken=j.state(time.id).secondaryToken;
    byTime.name='Find timestamps';j.sync([time,amount]);
    await j.start({...span(0,3),secondaryToken});
    assert.match(j.status().message,/selection changed/);
    assert.deepEqual(f.reads,[]);assert.deepEqual(f.posts,[]);assert.deepEqual(calls,[]);
    await j.start(span(0,3));
    assert.equal(j.status().state,'ready',j.status().message);
    const {id,revision}=f.long[0];
    assert.deepEqual(calls,[{definition:byTime,source:{kind:'segments',id,revision},from:0,to:3}]);
    const posts=f.posts.length;
    await j.start(span(1,2));
    assert.equal(f.posts.length,posts);assert.deepEqual(calls[1],calls[0]);
    await j.refresh();assert.equal(calls.length,2,'Opening or refreshing a catalogue cannot authorize a build');
    f.long[0].revision=sha('replaced source');await j.refresh();
    assert.equal(j.state(time.id).state,'blocked');
    assert.match(j.status().message,/source for an index changed/);
    assert.deepEqual(j.state(time.id).coverage,[span(0,3)]);
    j.destroy();
  }
  {
    // A short snapshot with holes and the retained backfill are separate
    // sources. Neither can claim the other one's heights.
    const f=fixture(),j=f.jobs,calls=defineLookups(f,amount);
    f.short={network:'mainnet',state:'partial',revision:sha('short'),from:0,to:4,
      fields:['header','transactions','outputs','value_sats'],coverage:[span(0,1),span(3,4)],gaps:[span(2,2)]};
    j.arm(amount.id,true);await j.start(span(0,4));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(calls.map(c=>[c.source.kind,c.from,c.to]),[['bitcoin',0,4],['segments',2,2]]);
    assert.deepEqual(calls[0].source,{kind:'bitcoin',revision:f.short.revision});
    assert.equal(calls[1].source.revision,f.long[0].revision);
    assert(!f.posts.some(p=>p.allow_peers));assert.equal(f.long.length,1);
    await j.start(span(3,4));assert.deepEqual(calls.slice(2),[calls[0]]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,calls=defineLookups(f,amount);
    f.gap=2;j.arm(amount.id,true);await j.start(span(0,4));
    assert.equal(j.status().state,'blocked',j.status().message);
    assert.match(j.status().message,/Missing local block 2.*Indexes checked for 0–1/);
    assert.deepEqual(j.state(amount.id).gaps,[span(2,4)]);
    assert.deepEqual(calls.map(c=>[c.from,c.to]),[[0,1]]);
    f.gap=null;await j.start(span(0,4));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(calls.map(c=>[c.from,c.to]),[[0,1],[0,4]]);
    assert.equal(calls[1].source.id,calls[0].source.id);
    assert.notEqual(calls[1].source.revision,calls[0].source.revision);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,total=custom(f.book),calls=defineLookups(f,hash,total);
    for(const track of [hash,total])j.arm(track.id,true);
    await j.start(span(0,2));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(calls.length,2);
    for(const [i,field] of [hash,total].entries()){
      const item=f.runs[i];
      assert(GatewayTableTrackJobs.matchesRecipe(item,GatewayTableTrackJobs.isolate(field,f.book)));
      assert(!GatewayTableTrackJobs.matchesRecipe(item,f.book));
      assert.deepEqual(calls[i].source,{kind:'calculation',id:item.id,revision:item.revision});
    }
    const posted=f.posts.length;
    await j.start(span(0,2));assert.deepEqual(calls.slice(2),calls.slice(0,2));
    const cold=f.open();cold.arm(total.id,true);f.stale=true;
    await cold.start(span(0,2));assert.equal(cold.status().state,'error');
    assert.equal(calls.length,4,'A saved receipt is not a replay');
    f.stale=false;await cold.start(span(0,2));
    assert.deepEqual(calls[4],calls[1]);assert.equal(f.posts.length,posted);
    cold.destroy();
  }
  {
    const f=fixture(),j=f.jobs,total=custom(f.book),calls=defineLookups(f,time,total);
    for(const row of [time,total]){j.arm(row.id,true);j.live(row.id,true,row===total?2:0);}
    await j.tip(2,at(2));await j.start({from:0,to:2,cap:false});
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(calls.map(c=>[c.source.kind,c.from,c.to]),[
      ['live',0,2],['live-calculation',1,1],['live-calculation',2,2]]);
    await j.tip(3,at(3));
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(calls.slice(3).map(c=>[c.source.kind,c.from,c.to]),[['live',0,3],['live-calculation',3,3]]);
    assert.equal(calls[0].source.id,calls[3].source.id);
    assert.notEqual(calls[0].source.revision,calls[3].source.revision);
    assert.deepEqual(j.state(total.id).coverage,[span(2,3)]);
    f.secondary.definitions[0].enabled=false;j.sync([time,total]);
    assert(!j.state(time.id).following);assert(j.state(total.id).following);
    await j.tip(4,at(4));assert.equal(calls.length,6);assert.equal(calls[5].source.kind,'live-calculation');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,calls=defineLookups(f,time);
    j.arm(time.id,true);
    f.onBuild=()=>{throw Error('Refresh the saved index.');};
    await j.start(span(0,2));
    assert.equal(j.status().state,'blocked');assert.match(j.status().message,/Refresh the saved index/);
    assert.deepEqual(j.state(time.id).coverage,[span(0,2)]);
    const count=f.posts.length;
    f.onBuild=()=>{f.long[0].revision=sha('changed during build');};
    await j.start(span(0,2));
    assert.equal(j.status().state,'blocked');assert.match(j.status().message,/source for an index changed/);
    f.onBuild=({signal})=>{
      f.secondary.definitions[0].name='Different';j.sync([time]);
      assert(signal.aborted);
    };
    await j.start(span(0,2));
    assert.equal(j.status().state,'stopped',j.status().message);
    assert.equal(calls.length,3);assert.equal(f.posts.length,count);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,field=custom(f.book),calls=defineLookups(f,field);
    j.arm(field.id,true);
    f.beforePost=body=>{
      if(!body.definition)return;
      f.book=makeBook('Total = 10');j.sync([custom(f.book)]);
    };
    await j.start(span(0,2));
    assert.deepEqual(calls,[]);assert(!j.state(field.id).armed);
    assert.deepEqual(j.state(field.id).secondary,[],'A reused field name cannot inherit an old calculation lookup');
    j.destroy();
  }
}

async function projectionChecks(){
  const book=GatewayExpressions.childBook({name:'Parts',parent:'blocks',count:'1',
    fields:['ID = height','Extra = height + 10']},columns,[]);
  global.GatewayTableChildren={books:()=>[book]};
  const fields=GatewayChildTracks.catalogue(),[a,b]=fields;
  for(const change of ['disarm','live off','hide']){
    const f=fixture(),j=f.jobs,built=[];
    f.secondary={
      definitions:fields.map(t=>({track:t.id,name:t.name,enabled:true,fingerprint:t.fingerprint})),
      async build({definition,receipt}){built.push([definition.track,receipt.definition.recipe.recipe.child.project]);}
    };
    j.sync(fields);
    for(const field of fields){j.arm(field.id,true);j.live(field.id,true);}
    await j.tip(1,at(1));await j.start(span(0,1));
    assert.equal(j.status().state,'following',j.status().message);
    assert.equal(f.runs.length,1);
    assert.deepEqual(f.runs[0].definition.recipe.recipe.child.project,['ID','Extra']);
    if(change==='hide')j.sync([a]);
    else if(change==='live off')j.live(b.id,false);
    else j.arm(b.id,false);
    await j.tip(2,at(2));
    assert.equal(j.status().state,'following',j.status().message);
    assert.equal(f.runs.length,2);
    assert.deepEqual(f.runs[1].definition.recipe.recipe.child.project,['ID'],change);
    assert.deepEqual(j.state(a.id).coverage,[span(0,2)]);
    assert(!j.state(b.id).following);
    assert.deepEqual(built,[[a.id,['ID','Extra']],[b.id,['ID','Extra']],[a.id,['ID']]],change);
    j.destroy();
  }
  for(const change of ['disarm','hide']){
    const f=fixture(),j=f.jobs;
    j.sync([...fields,amount]);
    for(const field of [...fields,amount])j.arm(field.id,true);
    f.beforePost=body=>{
      if(body.action!=='advance')return;
      f.beforePost=null;
      if(change==='hide')j.sync([a,amount]);
      else j.arm(b.id,false);
    };
    await j.start(span(0,1));
    assert.equal(f.runs.length,0,'An interrupted column set cannot authorize a new calculation');
    assert.equal(j.state(a.id).state,'stopped');
    assert.equal(j.state(amount.id).state,'ready','The independent amount still finishes');
    await j.start(span(0,1));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(f.runs.length,1);
    assert.deepEqual(f.runs[0].definition.recipe.recipe.child.project,['ID']);
    j.destroy();
  }
  delete global.GatewayTableChildren;
}

async function recoveryChecks(){
  // A Chain State rebuild can start with all three primary fields complete.
  // A finished field has no remote row ownership, even while membership is
  // still catching up. The final change can be in just the overall state.
  for(const phase of ['indexing','complete','error']){
    const f=fixture(),j=f.jobs,win=f.doc.defaultView,previous=win.fetch;
    j.sync([...GatewayTableSources.tracks,amount]);j.arm(amount.id,true);
    await j.start(span(0,1));assert.equal(j.status().state,'ready');
    const policy={epoch:'1',armed:false,locked:false};
    j.rawTrack(policy,null,null,{sequence:1,id:'',state:'empty',tracks:[]});
    let admitted;
    win.fetch=(url,options)=>{
      if(url!=='/api/v1/table/field-run')return previous(url,options);
      const {tracks}=JSON.parse(options.body);
      admitted={id:'saved-output',sequence:2,state:phase==='complete'?phase:'indexing',
        tracks:tracks.map(t=>({...t,first:0,target:1,through:1,state:'complete'}))};
      return {ok:true,json:async()=>({field_run:admitted})};
    };
    await j.start(span(0,1));
    assert(admitted,j.status().message);
    if(phase!=='complete'){
      assert.equal(j.status().state,'indexing');
      j.rawTrack(policy,null,null,{...admitted,sequence:3,state:phase==='error'?'error':'complete'});
    }
    const expected=phase==='error'?'error':'ready';
    assert.equal(j.status().busy,false);
    assert.equal(j.status().state,expected,phase+' · '+j.status().message);
    assert.equal(j.state(amount.id).state,'ready');
    assert.equal(j.state(amount.id).managed,false);
    await j.refresh();
    assert.equal(j.status().state,expected);
    j.destroy();
  }
  {
    // Cancelling Raw Blocks saves to the profile. Starting before that
    // decision settles must not send any writes on the old selection.
    const f=fixture(),j=f.jobs,id='source.block';
    j.sync([...GatewayTableSources.tracks,time]);j.arm(time.id,true);
    let release;
    j.rawTrack({epoch:'1',armed:true,locked:false},()=>new Promise(resolve=>{release=resolve;}));
    const saving=j.arm(id,false);
    await j.start(span(0,1));
    assert.equal(j.status().state,'error');
    assert.match(j.status().message,/Blocks selection/);
    assert.deepEqual(f.posts,[]);
    release({epoch:'2',armed:false,locked:false});
    await saving;
    j.rawTrack({epoch:'3',armed:true,locked:true});
    await j.start(span(0,1));assert.deepEqual(f.posts,[]);
    j.rawTrack({epoch:'4',armed:false,locked:false});
    await j.start(span(0,1));assert.equal(j.status().state,'ready');
    j.destroy();
  }
  {
    // An initial background recheck may still be in flight when Start
    // is pressed. Only one checker should consume the saved prefix.
    const f=fixture(),id='source.block';
    f.jobs.sync(GatewayTableSources.tracks);f.jobs.arm(id,true);
    await f.jobs.start(span(1,3));
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:0});
    const cold=f.open(),before=f.posts.length;
    cold.sync(GatewayTableSources.tracks);cold.rawTrack({epoch:'1',armed:true,locked:false});
    f.verifyBatch=32;
    let start;
    f.beforePost=async body=>{
      if(body.action==='verify'&&!start){
        start=cold.start({ranges:[requestRange(id,1,3)]});
        await new Promise(resolve=>setImmediate(resolve));
      }
    };
    await cold.refresh();await start;
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.deepEqual(f.posts.slice(before).map(p=>p.action),['verify']);
    cold.destroy();
  }
  {
    // A cold Table archive may be wider than the selected range. The first
    // automatic check is bounded, but a second Start must still use that
    // archive before creating new native copies or asking for peer data.
    const f=fixture(),id='source.block';
    f.jobs.sync(GatewayTableSources.tracks);f.jobs.arm(id,true);
    await f.jobs.start(span(2,139));
    assert.equal(f.long[0].segments,69);
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:1});
    const cold=f.open(),win=f.doc.defaultView,prior=win.fetch,retained=[];
    cold.sync(GatewayTableSources.tracks);cold.rawTrack({epoch:'1',armed:true,locked:false});
    f.verifyBatch=32;
    win.fetch=(url,opts)=>{
      if(url!=='/api/v1/table/raw-track/run')return prior(url,opts);
      const b=JSON.parse(opts.body);
      retained.push(b);
      assert(f.long[0].verified_through>=70);
      return {ok:true,json:async()=>({...b,id:'native',state:'running'})};
    };
    await cold.refresh();assert.deepEqual(cold.state(id).coverage,[span(2,65)]);
    const before=f.posts.length;
    await cold.start({allow_peers:true,ranges:[requestRange(id,1,70)]});
    assert.deepEqual(retained,[{epoch:'1',from:1,to:70,from_hash:at(1),to_hash:at(70),follow:false,allow_peers:true}]);
    assert.equal(cold.state(id).through,null,'Admission does not establish coverage');
    cold.storedRaw([span(1,1)]);
    assert.equal(cold.state(id).through,70);
    const outcome={...retained[0],id:'native',state:'complete',through:70,message:'Raw Blocks verified through block 70.'};
    cold.rawTrack({epoch:'1',armed:true,locked:false},null,outcome);
    assert.equal(cold.state(id).state,'ready');
    assert.equal(cold.status().state,'ready');
    assert.equal(cold.status().message,outcome.message);
    assert(f.posts.length>before);
    assert(f.posts.slice(before).every(p=>p.action==='verify'&&!p.allow_peers));
    assert.equal(f.long.length,1);
    assert(f.long[0].verified_through<139,'The local check should stop once the requested prefix is available');
    cold.destroy();
  }
  {
    // A cold saved field covering the requested range is usable offline.
    // No new source or advance is needed just because the selection is shorter.
    const f=fixture(),id=amount.id;
    f.jobs.arm(id,true);await f.jobs.start(span(0,9));
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
    const cold=f.open(),before=f.posts.length;
    cold.arm(id,true);f.gap=3;
    await cold.start({ranges:[requestRange(id,3,5)]});
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.equal(f.long.length,1);
    assert(f.posts.slice(before).every(p=>['resume','verify'].includes(p.action)&&!p.allow_peers));
    assert.equal(cold.state(id).through,5);
    cold.destroy();
  }
  {
    // A formula should also split around a cold later source. Evaluating
    // the first gap must not create a second copy of the later blocks.
    const f=fixture(),id=custom(f.book).id;
    f.jobs.arm(time.id,true);await f.jobs.start(span(2,9));
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:1});
    const cold=f.open();cold.arm(id,true);
    await cold.start(span(1,5));
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.deepEqual(f.long.map(s=>span(s.from,s.to)),[span(2,9),span(1,1)]);
    assert.deepEqual(f.runs.map(s=>span(s.from,s.to)),[span(1,1),span(2,5)]);
    cold.destroy();
  }
  for(const live of [false,true]){
    // Another checked source can cover the same blocks. Reopen the
    // original receipt without replacing it or saving a second copy.
    const f=fixture(),id=custom(f.book).id;
    f.jobs.arm(id,true);
    if(live)f.jobs.live(id,true);
    await f.jobs.start(span(0,1));f.jobs.destroy();
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
    f.short={network:'mainnet',state:'ready',revision:sha('overlap'),from:0,to:4,
      fields:['header'],coverage:[span(0,4)],gaps:[]};
    const before=f.posts.length,cold=f.open();cold.arm(id,true);
    await cold.start(span(0,1));
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.deepEqual(f.posts.slice(before).map(p=>p.action),['resume']);
    assert.equal(f.runs.length,1);
    cold.destroy();
  }
  // Simulate the three bounded waits, without sleeping in the offline suite.
  const before=global.setTimeout;
  try{
    for(const leave of [false,true]){
      const f=fixture(),j=f.jobs;
      f.gap=1;f.reason='peer';
      global.setTimeout=(fn,t,...args)=>{
        if(t===2000)setImmediate(()=>leave?f.doc.defaultView.dispatchEvent(new Event('pagehide')):j.stop());
        return before(fn,t,...args);
      };
      j.arm(amount.id,true);
      await j.start({allow_peers:true,ranges:[requestRange(amount.id,0,2)]});
      assert.equal(j.status().state,'stopped');
      assert.equal(f.posts.filter(p=>p.action==='advance').length,1);
      assert.deepEqual(j.state(amount.id).coverage,[span(0,0)]);
      global.setTimeout=before;
      f.gap=undefined;
      const written=f.posts.length;
      await j.start({allow_peers:false,ranges:[requestRange(amount.id,0,2)]});
      assert.equal(j.status().state,'ready',j.status().message);
      assert.equal(f.long.length,1);
      assert.deepEqual(f.posts.slice(written).map(p=>[p.action,p.allow_peers]),[['advance',undefined]]);
      j.destroy();
    }
    for(const [choice,reason,returns,waits] of [[true,'peer',true,[2000]],[true,'peer',false,[2000,5000,15000]],
      [false,'peer',false,[]],[true,'space',false,[]],[true,'',false,[]]]){
      const f=fixture(),j=f.jobs,delays=[];
      f.gap=1;f.reason=reason;
      global.setTimeout=(fn,t,...args)=>{
        if(t>=2000){delays.push(t);if(returns)f.gap=undefined;return before(fn,0,...args);}
        return before(fn,t,...args);
      };
      j.arm(amount.id,true);
      await j.start({allow_peers:choice,ranges:[requestRange(amount.id,0,2)]});
      assert.deepEqual(delays,waits);
      assert.equal(j.status().state,returns?'ready':'blocked',j.status().message);
      assert.equal(f.long.length,1);assert.equal(f.long[0].verified_through,returns?2:0);
      assert.equal(f.posts.filter(p=>p.action==='advance').length,waits.length+1);
      j.destroy();
    }
  }finally{global.setTimeout=before;}
  const f=fixture(),j=f.jobs;
  j.arm(time.id,true);await j.start(span(0,140));
  assert.equal(f.long[0].segments,71);
  Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
  const beforeCold=f.posts.length,again=f.open();
  f.verifyBatch=32;again.arm(time.id,true);await again.start(span(0,140));
  assert.equal(again.status().state,'ready',again.status().message);
  assert.deepEqual(f.posts.slice(beforeCold).map(x=>[x.action,x.max_chunks]),Array(3).fill(['resume',32]));
  again.destroy();
}
async function main(){
  for(const failed of [false,true]){
    // Raw owns only 5–10. A peer failure cannot cause another download
    // through the ordinary field, but both surrounding intervals may use peers.
    const f=fixture(),j=f.jobs,id='source.block',win=f.doc.defaultView,prior=win.fetch,events=[];
    f.segmentSize=512;j.sync([amount,...GatewayTableSources.tracks]);
    j.arm(amount.id,true);j.rawTrack({epoch:'1',armed:true,locked:false});
    win.fetch=(url,opts)=>{
      if(url.endsWith('/raw-track/retain')){
        const b=JSON.parse(opts.body);events.push(['raw',b.from,b.to]);
        return {ok:!failed,json:async()=>({...b,retained:!failed,error:'Disconnected'})};
      }
      if(url.endsWith('/segments')&&opts.body){
        const b=JSON.parse(opts.body);
        if(b.action==='advance')events.push(['field',f.long[0].next,!!b.allow_peers]);
      }
      return prior(url,opts);
    };
    await j.start({allow_peers:true,ranges:[requestRange(amount.id,0,20),requestRange(id,5,10)]});
    assert.deepEqual(events,[['field',0,true],['raw',5,10],['field',5,false],['field',11,true]]);
    assert.equal(j.state(amount.id).through,20);
    assert.equal(j.state(id).through,failed?null:10);
    j.destroy();
  }

  {
    // An offset Live field joins a fixed field, finishes inside the third
    // window and leaves a final, unshared tail. Origins and IDs stay stable.
    const f=fixture(),j=f.jobs;
    j.sync([amount,input]);j.arm(amount.id,true);j.arm(input.id,true);
    j.live(input.id,true);f.chunk=512;f.segmentSize=512;
    await j.start({allow_peers:true,ranges:[requestRange(amount.id,0,69),requestRange(input.id,5,38,false)]});
    assert.equal(j.state(amount.id).through,69,j.status().message);
    assert.equal(j.state(input.id).through,38,j.status().message);
    assert.equal(f.long.length,2);
    const rounds=new Map(),released=[];
    for(const req of f.posts){
      if(req.path==='raw-track/release'){
        assert(rounds.has(req.share_id));released.push(req.share_id);
      }else if(req.share_id){
        assert.match(req.share_id,/^[0-9a-f]{32}$/);
        assert(!released.includes(req.share_id));
        assert.equal(req.allow_peers,true);
        assert(['advance','append'].includes(req.action));
        assert(req.share_to-req.share_from<16);
        if(!rounds.has(req.share_id))rounds.set(req.share_id,[]);
        rounds.get(req.share_id).push(req);
      }
    }
    assert.deepEqual(released,[...rounds.keys()]);
    assert.equal(rounds.size,3);
    for(const [index,rows] of [...rounds.values()].entries()){
      assert(rows.every(r=>r.share_from===index*16&&r.share_to===index*16+15));
      assert.deepEqual([...new Set(rows.map(r=>r.action))].sort(),['advance','append']);
    }
    assert(!f.posts.some(p=>p.path==='raw-track/retain'||p.path==='raw-track/run'));
    j.destroy();
  }
  for(const mode of ['stop','pagehide','error']){
    const f=fixture(),j=f.jobs;
    j.sync([amount,input]);j.arm(amount.id,true);j.arm(input.id,true);
    f.beforePost=body=>{
      if(!body.share_id||body.action!=='advance')return;
      if(mode==='stop')j.stop();
      if(mode==='pagehide')f.doc.defaultView.dispatchEvent(new Event('pagehide'));
      if(mode==='error')throw Error('Disconnected');
    };
    await j.start({allow_peers:true,...span(1,20)});
    const requests=f.posts.filter(p=>p.share_id&&p.action==='advance');
    assert(requests.length);
    assert.deepEqual(f.posts.filter(p=>p.path==='raw-track/release').map(p=>p.share_id),[requests[0].share_id]);
    assert.notEqual(j.status().state,'ready');
    j.destroy();
  }

  {
    // Reopen a cold 0–9 output prefix. Raw has only 0–3 plus block 8.
    // Neither track may run a long way ahead or create a head per round.
    const f=fixture(),id='source.block',win=f.doc.defaultView,prior=win.fetch;
    f.jobs.sync([amount]);f.jobs.arm(amount.id,true);
    await f.jobs.start(span(0,9));
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
    const j=f.open(),seen=[];
    j.sync([...GatewayTableSources.tracks,amount]);
    j.rawTrack({epoch:'1',armed:true,locked:false});j.arm(amount.id,true);
    j.storedRaw([span(0,3),span(8,8)]);
    win.fetch=(url,opts)=>{
      if(url!=='/api/v1/table/raw-track/retain')return prior(url,opts);
      const b=JSON.parse(opts.body);
      assert.equal(b.allow_peers,true);
      assert.equal(b.from_hash,at(b.from));assert.equal(b.to_hash,at(b.to));
      seen.push([b.from,b.to,j.state(amount.id).through]);
      return {ok:true,json:async()=>({...b,retained:true})};
    };
    await j.start({allow_peers:true,ranges:[requestRange(id,0,112),requestRange(amount.id,0,120)]});
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(seen.slice(0,2),[[4,7,9],[9,9,9]]);
    assert(seen.length>=6);
    assert(seen.every(([a,b,t])=>b-a<32&&Math.abs(b-t)<=32));
    assert.equal(j.state(amount.id).through,120);
    assert.equal(j.state(id).through,112);
    assert.equal(f.long.length,2);
    j.destroy();
  }

  for(const cap of [true,false]){
    const f=fixture(),j=f.jobs,id='source.block',win=f.doc.defaultView,prior=win.fetch,requests=[];
    j.sync(GatewayTableSources.tracks);j.rawTrack({epoch:'7',armed:true,locked:false});
    j.live(id,true);
    win.fetch=(url,opts)=>{
      if(url!=='/api/v1/table/raw-track/run')return prior(url,opts);
      const body=JSON.parse(opts.body);
      requests.push(body);
      return {ok:true,json:async()=>({...body,id:'saved',state:'waiting',message:'Waiting for peers'})};
    };
    const range=requestRange(id,1,5,cap);
    await j.start({allow_peers:true,ranges:[{...range,to_hash:at(4)}]});
    assert.equal(requests.length,0);
    await j.start({allow_peers:true,ranges:[range]});
    assert.equal(j.state(id).state,'waiting',j.status().message);
    assert.equal(j.state(id).armLocked,true);
    await j.start({allow_peers:true,ranges:[range]});
    assert.deepEqual(requests,[{epoch:'7',from:1,to:5,from_hash:at(1),to_hash:at(5),follow:!cap,allow_peers:true}]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,order=[];
    j.sync([amount,input]);
    j.arm(amount.id,true);
    await j.start(span(0,4));
    j.arm(amount.id,false);j.arm(input.id,true);
    await j.start(span(0,1));await j.start(span(3,5));
    j.arm(amount.id,true);
    f.onChange=()=>{
      for(const field of [amount,input])if(j.status().message.startsWith(field.name+' · Checking saved')&&!order.includes(field.id))order.push(field.id);
    };
    await j.start(span(0,6));
    assert.deepEqual(order,[input.id,amount.id],j.status().message);
    for(const field of [amount,input])assert.equal(j.state(field.id).through,6);
    j.destroy();
  }

  {
    const f=fixture(),j=f.jobs,id='source.block',win=f.doc.defaultView,prior=win.fetch,received=[];
    j.sync(GatewayTableSources.tracks);
    j.rawTrack({epoch:'1',armed:true,locked:false});
    j.storedRaw([span(0,1)]);
    win.fetch=(url,opts)=>{
      if(url!=='/api/v1/table/raw-track/retain')return prior(url,opts);
      const b=JSON.parse(opts.body);
      received.push(b.height);
      assert.equal(b.block_hash,at(b.height));
      assert.equal(b.allow_peers,false);
      return {ok:true,json:async()=>({...b,retained:true})};
    };
    await j.start({ranges:[requestRange(id,0,3)]});
    assert.deepEqual(received,[2,3],j.status().message);
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(j.state(id).coverage,[span(0,3)]);
    assert.equal(f.long.length,0);
    j.storedRaw([]);
    assert.deepEqual(j.state(id).coverage,[]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,id='source.block';
    j.sync(GatewayTableSources.tracks);
    j.arm(id,true);
    await j.start({ranges:[requestRange(id,0,3)]});
    assert.deepEqual(j.state(id).coverage,[span(0,3)],j.status().message);
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
    f.verifyBatch=32;
    const cold=f.open(),before=f.posts.length;
    cold.sync(GatewayTableSources.tracks);
    let overlapping;
    f.beforePost=async body=>{
      if(body.action==='verify'){
        overlapping=cold.refresh();
        await new Promise(resolve=>setTimeout(resolve,25));
      }
    };
    await cold.refresh();
    assert(overlapping);
    await overlapping;
    assert.deepEqual(cold.state(id).coverage,[span(0,3)],JSON.stringify([cold.status(),f.posts.slice(before)]));
    assert.deepEqual(f.posts.slice(before).map(p=>[p.action,p.max_chunks,p.allow_peers]),[['verify',32,undefined]]);
    Object.assign(f.long[0],{state:'resume',checked_segments:1,verified_through:1});
    await cold.refresh();
    assert.deepEqual(cold.state(id).coverage,[span(0,1)]);
    assert.equal(f.posts.length,before+1);
    f.long[0].state='stale';
    await cold.refresh();
    assert.deepEqual(cold.state(id).coverage,[]);
    cold.destroy();
  }
  {
    // Output history has permanent Timeline rows, independent of selection,
    // Table visibility and any older saved pins. Other fields remain opt-in.
    const f=fixture(),j=f.jobs;
    const all=GatewayTableTimeline.catalogue({hidden:[],fields:[]});
    const subset=all.filter(row=>['source.block','blocks.transaction_count','outputs.value_sats','outputs.script_pubkey','blocks.height','blocks.block_hash'].includes(row.id));
    j.sync(subset);
    const visible=(...pins)=>GatewayTableTimeline.timelineRows(subset,new Set(pins),j.hasWork).map(f=>f.id);
    j.storedRaw([span(0,3)]);
    assert.deepEqual(j.state('blocks.transaction_count').coverage,[span(0,3)]);
    const standard=['source.block',amount.id,'outputs.script_pubkey'];
    assert.deepEqual(visible(),standard);
    assert.deepEqual(visible('blocks.height','blocks.block_hash',amount.id,'outputs.script_pubkey'),standard);
    assert.deepEqual(visible('blocks.transaction_count'),['source.block','blocks.transaction_count',...standard.slice(1)]);
    assert.equal(j.state(amount.id).armed,false);
    assert.equal(j.state('outputs.script_pubkey').armed,false);
    j.arm(amount.id,true);
    assert.deepEqual(visible(),standard);
    j.arm(amount.id,false);
    assert.deepEqual(visible(),standard);
    assert.equal(f.posts.length,0);
    j.destroy();
  }
  {
    // Exercise the actual Timeline catalogue. A hidden Table column or a
    // same-named custom calculation cannot split or replace a source row.
    const f=fixture(),j=f.jobs;
    const book={hidden:['blocks.block_hash','blocks.version'],fields:[{scope:'blocks',name:'Block hash',source:'Block hash = 9'}]};
    const columns=GatewayTableTimeline.catalogue(book);
    const inherited=columns.filter(r=>r.headerIdentity);
    assert.deepEqual(inherited.map(r=>r.id),['blocks.height','blocks.block_hash']);
    assert(columns.some(r=>r.id==='custom:blocks:block hash'&&!r.headerIdentity));
    assert(inherited.every(r=>r.scope==='blocks'&&r.group==='headers'));
    j.sync(inherited);
    const view=(to,hash=at(to))=>j.headerFields({enabled:true,through:to,block_hash:hash});
    const verify=to=>{
      for(const row of inherited){
        assert.deepEqual(j.state(row.id).coverage,to==null?[]:[span(0,to)]);
        assert.equal(j.state(row.id).armed,false);
        assert.deepEqual(j.state(row.id).saved,[]);
      }
      assert.equal(j.status().armed,0);
    };
    verify(null);await j.tip(0,at(0));view(0);verify(0);
    for(const row of inherited)j.arm(row.id,true);
    await j.tip(6,at(6));view(6);verify(6);
    await j.tip(6,at(3));verify(null);view(6);verify(null);
    await j.tip(3,at(3));view(3);verify(3);
    j.headerFields(null);verify(null);
    assert.equal(f.posts.length,0);assert.equal(f.values.length,0);
    j.destroy();
  }
  {
    // An explicitly enabled secondary lookup can still be built. Its
    // shorter result must never reduce or extend inherited coverage.
    const f=fixture(),j=f.jobs;
    const row=GatewayTableTimeline.catalogue({hidden:[],fields:[]}).find(r=>r.id===hash.id);
    const calls=defineLookups(f,row);
    await j.tip(5,at(5));j.headerFields({enabled:true,through:5,block_hash:at(5)});
    j.arm(hash.id,true);await j.start(span(0,2));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(calls.length,1);
    assert.deepEqual(j.state(hash.id).coverage,[span(0,5)]);
    f.secondary.definitions=[];j.sync([row]);
    assert.equal(j.state(hash.id).armed,false);
    j.headerFields(null);assert.deepEqual(j.state(hash.id).coverage,[]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,win=f.doc.defaultView;
    const headers=GatewayBitcoinSheet.grids.headers.map(key=>({...bitcoin('blocks',key),group:'headers'}));
    assert.deepEqual(headers.map(r=>r.key),['version','previous_hash','merkle_root','timestamp','bits','nonce']);
    j.sync([...headers,hash]);
    const policy=n=>({enabled:true,through:n,block_hash:at(n)});
    await j.tip(3,at(3));j.headerFields({...policy(3),paused:true,offline:true});
    for(const r of headers)assert.deepEqual(j.state(r.id).coverage,[span(0,3)]);
    await j.tip(6,at(6));j.headerFields(policy(6));
    for(const r of headers)assert.deepEqual(j.state(r.id).coverage,[span(0,6)]);
    assert.equal(j.status().busy,false);
    assert.equal(f.values.length,0);
    assert.deepEqual(j.state(hash.id).coverage,[]);
    j.stop();await j.tip(7,at(7));j.headerFields(policy(7));
    assert.deepEqual(j.state(headers[0].id).coverage,[span(0,7)]);
    j.headerFields({...policy(7),block_hash:at(4)});
    assert.deepEqual(j.state(headers[0].id).coverage,[]);
    j.headerFields(policy(2));
    assert.deepEqual(j.state(headers[0].id).coverage,[span(0,2)]);
    j.headerFields(null);
    assert.deepEqual(j.state(headers[0].id).coverage,[]);
    assert.equal(f.posts.length,0);
    j.headerFields(policy(2));
    for(const header of headers)j.arm(header.id,true);
    await j.start({...span(2,6),allow_peers:true});
    assert.equal(j.status().state,'blocked',j.status().message);
    assert.match(j.status().message,/header verification/i);
    assert.equal(f.posts.length,0,'A pending native header must never trigger a duplicate header archive');
    j.headerFields(policy(7));
    await j.start(span(2,6));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(j.status().completed,6*5);
    assert.equal(f.posts.length,0);
    j.destroy();
  }

  // home.gateway is an HTTP name, so Web Crypto is absent in both realms.
  // Cross-check Gateway's own fallback, including a subarray with an offset.
  const cryptoDescriptor=Object.getOwnPropertyDescriptor(globalThis,'crypto');
  Object.defineProperty(globalThis,'crypto',{value:{},configurable:true});
  try{
    for(const n of [0,1,55,56,63,64,65,80,16385]){
      const bytes=Buffer.alloc(n+3,0x41).subarray(3);
      assert.equal(await GatewayExpressions.sha256Bytes(bytes),sha(bytes));
    }
    const header_hex='01000000'+'00'.repeat(32)+
      '3ba3edfd7a7b12b27ac72c3e67768f617fc81bc3888a51323a9fb8aa4b1e5e4a29ab5f49ffff001d1dac2b7c';
    const block_hash=digest(digest(Buffer.from(header_hex,'hex'))).reverse().toString('hex');
    assert.equal(block_hash,'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f');
    const f=fixture([{...headers[0],header_hex,block_hash,timestamp:1231006505}]),j=f.jobs;
    const id=bitcoin('blocks','block_hash');
    j.sync([id]);j.arm(id.id,true);
    await j.tip(0,block_hash);await j.start(span(0,0));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(j.state(id.id).coverage,[span(0,0)]);
    assert.deepEqual(f.values[0].tables.blocks.parents,[{start:0,height:0,block_hash}]);
    j.destroy();
  }finally{
    Object.defineProperty(globalThis,'crypto',cryptoDescriptor);
  }

  await projectionChecks();
  await recoveryChecks();
  await secondaryChecks();
  {
    // A nonzero origin applies to downstream formulas too, even when a
    // larger source is ready. Never infer permission from the other field.
    const f=fixture();
    f.book.config.formulas[0].source='Base = SUM_BEFORE(height, 3) + height';
    f.book=compileBook(f.book.config);
    const j=f.open(),id=custom(f.book).id;
    f.short={network:'mainnet',state:'ready',revision:sha('full'),from:0,to:9,
      fields:['header'],coverage:[span(0,9)],gaps:[]};
    assert.equal(j.state(id).historyFrom,3);
    assert.equal(j.state(time.id).historyFrom,null);
    j.arm(time.id,true);j.arm(id,true);
    for(const start of [0,4]){
      await j.start({ranges:[requestRange(time.id,0,9),requestRange(id,start,5)]});
      assert.match(j.status().message,/Start at block 3/);
      assert.deepEqual(f.reads,[]);assert.deepEqual(f.posts,[]);
    }
    await j.start({ranges:[requestRange(time.id,7,9),requestRange(id,3,5)]});
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(f.values[0].tables.blocks.fields.Total.map(v=>v.$integer),['6','14','24']);
    assert.deepEqual([j.state(time.id).from,j.state(time.id).to],[7,9]);
    j.arm(time.id,false);await j.start(span(3,6));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(f.values[1].tables.blocks.fields.Total.map(v=>v.$integer),['6','14','24','36']);
    assert.deepEqual(f.posts.map(p=>[p.path,p.from,p.to]),[['calculations',3,5],['calculations',3,6]]);
    assert.deepEqual(j.state(id).coverage,[span(3,6)]);
    j.destroy();
  }
  {
    // Use the shipped recipe and the first five Bitcoin blocks. A partial
    // prior result must never become a starting balance or split this scan.
    const {decode}=require('./test-table-match-real');
    const bytes=fs.readFileSync(path.join(__dirname,'../testdata/table-0-170.bin'));
    const chain=[],parts=[];
    for(let offset=0;chain.length<5;){
      const length=bytes.readUInt32LE(offset+4),raw=bytes.subarray(offset+8,offset+8+length);
      offset+=length+8;
      const head=raw.subarray(0,80),expected=digest(digest(head)).reverse().toString('hex');
      const {height,block_hash,previous_hash,transaction_count,transactions}=decode(raw,chain.length,expected,true);
      chain.push({height,block_hash,previous_hash,transaction_count,header_hex:head.toString('hex'),length});
      parts.push({transactions,block:[{block_hex:raw.toString('hex')}]});
    }
    const f=fixture(chain,parts);
    const formulas=require('./table-history-examples').template('chain').formulas
      .filter(f=>/^(Output sats|Block output sats|Cumulative output sats) =/.test(f.source));
    f.book=compileBook({external:[],functions:[],formulas:[...formulas,
      {scope:'blocks',source:'Forwarded = [Cumulative output sats] + 1'}]});
    const total=custom(f.book,1),running=custom(f.book,2),forwarded=custom(f.book,3);
    const fields=[total,running,forwarded],id=running.id;
    const j=f.open();j.sync(fields);
    assert.deepEqual(fields.map(field=>j.state(field.id).historyFrom),[null,0,0]);
    assert.deepEqual(j.state(id).fields,['header','transactions','block']);
    j.arm(id,true);
    for(const keep of [0,1,4096])assert.throws(()=>j.live(id,true,keep),/verified history checkpoint/);
    assert.equal(j.state(id).live,false);
    await j.start({from:1,to:4,allow_peers:true});
    assert.match(j.status().message,/Genesis.*block 0/);
    await j.start(span(0,90000));
    assert.match(j.status().message,/180,000 rows including transactions.*89,999/);
    assert.deepEqual(f.reads,[]);assert.deepEqual(f.posts,[]);
    await j.start(span(0,1));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(f.runs[0].definition.recipe.recipe.formulas,formulas);
    const totals=()=>f.values.at(-1).tables.blocks.fields[running.name].map(v=>BigInt(v.$integer));
    const expected=chain.map(({height})=>BigInt(height+1)*5000000000n);
    assert.deepEqual(totals(),expected.slice(0,2));
    f.gap=2;await j.start(span(0,4));
    assert.equal(j.status().state,'blocked',j.status().message);
    assert.deepEqual(j.state(id).coverage,[span(0,1)]);
    assert.equal(f.values.length,1);
    f.gap=null;await j.start(span(0,4));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(totals(),expected);
    assert.deepEqual(f.long.map(s=>span(s.from,s.to)),[span(0,1),span(0,4)]);
    assert.deepEqual(f.runs.map(s=>span(s.from,s.to)),[span(0,1),span(0,4)]);
    assert(!f.posts.some(p=>p.allow_peers||p.path.startsWith('live')));
    const count=f.posts.length;
    await j.start(span(0,3));
    assert.equal(f.posts.length,count,'Verified history already covers a shorter selection');
    Object.assign(f.long[1],{state:'resume',checked_segments:0,verified_through:-1});
    const cold=f.open();cold.sync(fields);cold.arm(id,true);
    await cold.start(span(0,3));
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.deepEqual(totals(),expected.slice(0,4));
    assert.deepEqual(f.posts.slice(count).map(p=>p.action||p.path),['resume','resume','resume','calculations']);
    await cold.start(span(0,4));
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.equal(f.posts.length,count+4,'Recheck the original result without replacing it');
    cold.arm(id,false);cold.arm(forwarded.id,true);await cold.start(span(0,4));
    assert.equal(cold.status().state,'ready',cold.status().message);
    assert.deepEqual(f.values.at(-1).tables.blocks.fields.Forwarded.map(v=>BigInt(v.$integer)),expected.map(v=>v+1n));
    assert.equal(f.long.length,2,'All dependent calculations reuse the complete source');
    Object.assign(f.long[0],{state:'resume',checked_segments:0,verified_through:-1});
    const reopened=f.open();reopened.sync(fields);reopened.arm(id,true);
    const before=f.posts.length;
    await reopened.start(span(0,1));
    assert.equal(reopened.status().state,'ready',reopened.status().message);
    assert.deepEqual(f.posts.slice(before).map(p=>p.action),['resume'],
      'Replay the same receipt even when a different, longer source is already ready');
    reopened.destroy();
  }
  {
    const needs=(scope,ref,available)=>GatewayTableCalculations.requirements('fields',
      {fields:[{scope,references:[ref]}]},available);
    for(const ref of ['transaction_count','body_end','count_length','count_offset','length']){
      assert.deepEqual(needs('blocks',ref,['header','block']),['header','block']);
      assert.deepEqual(needs('blocks',ref,['header','transactions']),['header','transactions']);
    }
    for(const ref of ['first_prev_txid','first_prev_vout']){
      assert(needs('transactions',ref,['header','transactions','block']).includes('block'));
      assert(needs('outputs','parent_tx.'+ref,['header','transactions','inputs']).includes('inputs'));
    }
    for(const ref of ['raw_hex','stripped_hex','wtxid'])
      assert(needs('outputs','parent_tx.'+ref,['header','transactions','outputs']).includes('block'));
    const f=fixture(),j=f.jobs,transactions=bitcoin('blocks','transaction_count');
    j.sync([transactions,time]);
    f.short={network:'mainnet',state:'partial',revision:sha('body gap'),from:0,to:2,fields:['header','block'],
      coverage:[span(1,1)],gaps:[span(0,0),span(2,2)],field_coverage:{header:[span(0,2)],block:[span(1,1)]}};
    await j.refresh();
    assert.deepEqual(j.state(time.id).coverage,[span(0,2)]);
    assert.deepEqual(j.state(transactions.id).coverage,[span(1,1)]);
    assert.deepEqual(j.state(transactions.id).gaps,[span(0,0),span(2,2)]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    const fields=GatewayBitcoinSheet.fieldGroups.flatMap(group=>GatewayBitcoinSheet.grids[group]
      .map(key=>bitcoin(group==='headers'?'blocks':group,key)));
    j.sync(fields);
    for(const item of fields)assert(j.state(item.id).available,item.id+' · '+j.state(item.id).message);
    assert.deepEqual(new Set(j.state(op.id).fields),new Set(['header','transactions','inputs','outputs',
      'script_sig','script_pubkey','witnesses','operations']));
    j.arm(time.id,true);j.live(time.id,true);j.sync(fields);
    await j.tip(2,at(2));
    assert.equal(j.status().armed,1);assert.equal(j.status().live,1);
    assert.deepEqual(f.reads,[]);assert.deepEqual(f.posts,[]);
    j.arm(time.id,false);assert.equal(j.state(time.id).live,false);
    await j.start(span(0,1));assert.equal(f.posts.length,0);
    j.destroy();
  }
  {
    // All syntactic checks and every distinct chain anchor must pass before
    // even the first armed field can publish a source.
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.arm(amount.id,true);await j.tip(10,at(10));
    const a=requestRange(time.id,0,2),b=requestRange(amount.id,2,5);
    for(const ranges of [null,[],[a],[a,a],[a,b,b],[a,null],[a,{...b,id:'other'}],
        [a,{...b,cap:undefined}],[a,{...b,cap:'false'}],[a,{...b,to:1}],
        [a,{...b,from:-1}],[a,{...b,to:3.5}],[a,{...b,to:11}],[a,{...b,to:1048578}],
        [a,{...b,from_hash:12}],[a,{...b,to_hash:'bad'}],[a,{...b,to_hash:''}]]){
      await j.start({ranges});
      assert.equal(j.status().state,'error',JSON.stringify(ranges));
      assert.equal(f.reads.length,0);assert.equal(f.posts.length,0);
    }
    for(const bad of [{from_hash:at(1)},{to_hash:at(4)}]){
      await j.start({ranges:[a,{...b,...bad}]});
      assert.match(j.status().message,/chain changed/);
      assert.equal(f.posts.length,0,'A later stale marker must prevent all writes');
    }
    assert.equal(j.status().armed,2);
    await j.start({ranges:[a,b]});
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(j.status().through,null);
    assert.equal(j.status().completed,7);assert.equal(j.status().total,7);
    assert.equal(j.state(time.id).through,2);
    assert.equal(j.state(amount.id).through,5);
    j.destroy();
  }
  {
    // Only the reviewed data requests may obtain a block from a peer. A
    // later Live block retains the choice, a new Start does not inherit it.
    for(const choice of [true,false,undefined,1,'yes']){
      const f=fixture(),j=f.jobs;
      j.arm(time.id,true);j.arm(amount.id,true);
      await j.tip(3,at(3));
      await j.start({allow_peers:choice,ranges:[requestRange(time.id,0,1),requestRange(amount.id,2,3)]});
      assert.equal(j.status().state,'ready',j.status().message);
      const advances=f.posts.filter(p=>p.action==='advance');
      assert.equal(advances.length,2);
      assert.equal(advances[0].allow_peers,undefined,'Header-only requests must stay local');
      assert.equal(advances[1].allow_peers,choice===true?true:undefined);
      assert(f.posts.filter(p=>p.action==='create').every(p=>!('allow_peers' in p)));
      j.arm(time.id,false);j.live(amount.id,true);
      await j.tip(4,at(4));
      await j.start({allow_peers:choice,ranges:[requestRange(amount.id,4,4,false)]});
      assert.equal(j.status().state,'following',j.status().message);
      await j.tip(5,at(5));
      assert.equal(j.state(amount.id).through,5);
      const appends=f.posts.filter(p=>p.action==='append');
      assert.equal(appends.length,2);
      assert(appends.every(p=>p.allow_peers===(choice===true?true:undefined)));
      j.stop();await j.tip(6,at(6));
      await j.start({ranges:[requestRange(amount.id,6,6,true)]});
      assert.equal(j.status().state,'ready',j.status().message);
      assert.equal(f.posts.at(-1).action,'advance');
      assert(!('allow_peers' in f.posts.at(-1)));
      j.destroy();
    }
  }
  {
    // Resolve fixed formula coordinates for all tracks before starting an
    // earlier raw field. A wider neighbouring request never extends consent.
    const f=fixture();
    f.book=makeBook('Total = [block.'+at(4)+'.height] + height');
    const j=f.open(),id=custom(f.book).id;
    j.arm(time.id,true);j.arm(id,true);
    await j.start({ranges:[requestRange(time.id,0,5),requestRange(id,2,3)]});
    assert.equal(j.status().state,'error');assert.equal(f.posts.length,0);
    j.destroy();
  }
  {
    // Distinct initial ends must each catch up from the right cursor. A
    // capped Live field and an uncapped non-Live field both stay finite.
    const f=fixture(),j=f.jobs,id=custom(f.book).id;
    f.chunk=512;
    for(const key of [time.id,amount.id,id,input.id]){
      j.arm(key,true);if(key!==input.id)j.live(key,true);
    }
    const ranges=[requestRange(time.id,2,4,false),requestRange(amount.id,1,3),
      requestRange(id,3,6,false),requestRange(input.id,6,8,false)];
    f.beforePost=()=>{ranges[1].to=7;ranges[2].cap=true;};
    await j.tip(8,at(8));await j.start({ranges});
    assert.equal(j.status().state,'following',j.status().message);
    const verify=(key,start,end,cap,following)=>{
      const s=j.state(key);
      assert.deepEqual([s.from,s.to,s.cap,s.through,s.total,s.completed,s.following],
        [start,end,cap,end,end-start+1,end-start+1,following],s.message);
      assert.deepEqual(s.gaps,[]);
    };
    verify(time.id,2,8,false,true);verify(id,3,8,false,true);
    verify(amount.id,1,3,true,false);verify(input.id,6,8,false,false);
    assert.equal(j.status().through,null);
    assert.equal(j.status().total,19);assert.equal(j.status().completed,19);
    assert.deepEqual([j.status().from,j.status().to],[1,8]);
    const n=f.posts.length;
    await j.tip(10,at(10));
    verify(time.id,2,10,false,true);verify(id,3,10,false,true);
    verify(amount.id,1,3,true,false);verify(input.id,6,8,false,false);
    assert(f.posts.slice(n).every(p=>p.path==='live'||p.path==='live/calculations'));
    assert.deepEqual(f.runs.flatMap(s=>Array.from({length:s.to-s.from+1},(_,i)=>s.from+i)),[3,4,5,6,7,8,9,10]);
    assert.equal(f.runs[0].source_id,f.long[0].id,'Overlapping tracks may reuse a checked slice');
    j.stop();const count=f.posts.length;
    await j.tip(11,at(11));assert.equal(f.posts.length,count);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,id=custom(f.book).id;
    for(const key of [time.id,amount.id,id])j.arm(key,true);
    j.live(id,true);f.gap=6;
    const ranges=[requestRange(time.id,0,1),requestRange(amount.id,5,8),requestRange(id,10,11,false)];
    await j.tip(11,at(11));await j.start({ranges});
    assert.equal(j.status().state,'blocked');assert.equal(j.status().following,true);
    assert.deepEqual(f.long.map(s=>span(s.from,s.to)),[span(0,1),span(5,8),span(10,11)]);
    assert.deepEqual(j.state(amount.id).gaps,[span(6,8)]);
    assert.equal(j.state(amount.id).completed,1);assert.equal(j.state(amount.id).total,4);
    assert.equal(j.status().completed,5);assert.equal(j.status().total,8);
    const n=f.posts.length;
    await j.tip(12,at(12));
    assert.equal(j.state(id).through,12);assert.equal(j.state(amount.id).through,5);
    assert(f.posts.slice(n).every(p=>p.path!=='segments'),'Gaps must not retry on the next tip');
    assert.equal(j.status().state,'blocked');
    j.stop();delete f.gap;
    const start=f.posts.length;
    await j.start({ranges});
    assert.equal(j.status().state,'following',j.status().message);
    assert.equal(j.state(amount.id).through,8);assert.equal(j.state(time.id).through,1);
    assert.equal(j.state(id).through,12);
    assert.deepEqual(f.posts.slice(start).map(p=>p.action),['advance','advance']);
    j.destroy();
  }
  {
    // A fork at the second prior end invalidates the entire pending batch
    // before the first field appends anything on the newly selected branch.
    const f=fixture(),j=f.jobs;
    for(const key of [time.id,amount.id]){j.arm(key,true);j.live(key,true);}
    await j.start({ranges:[requestRange(time.id,0,1,false),requestRange(amount.id,3,4,false)]});
    assert.equal(j.status().following,true,j.status().message);
    const n=f.posts.length;
    f.fork=4;await j.tip(5,at(5));
    assert.match(j.status().message,/chain changed/);assert.equal(j.status().following,false);
    await j.tip(6,at(6));assert.equal(f.posts.length,n);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.arm(amount.id,true);
    const ranges=[requestRange(time.id,2,6),requestRange(amount.id,8,9)];
    f.beforePost=b=>{if(b.action==='advance')j.stop('Paused');};
    await j.start({ranges});
    assert.equal(j.status().state,'stopped');assert.equal(j.status().completed,2);
    assert.equal(j.state(time.id).through,3);assert.equal(j.state(amount.id).through,null);
    assert.equal(j.state(amount.id).state,'stopped');assert.equal(f.long.length,1);
    f.beforePost=null;
    await j.start({ranges});
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(j.status().completed,7);
    assert.deepEqual(f.posts.filter(p=>p.action==='create').map(p=>p.from),[2,8]);
    j.destroy();
  }
  {
    // A lost append verdict cannot be retried by a second track that
    // specified a different end for the same series and previous revision.
    const f=fixture(),j=f.jobs;
    for(const key of [time.id,hash.id]){j.arm(key,true);j.live(key,true);}
    f.lostAppend=true;
    await j.start({ranges:[requestRange(time.id,0,1,false),requestRange(hash.id,0,5,false)]});
    assert.equal(j.status().state,'error');assert.equal(f.posts.length,1);
    assert.deepEqual(j.state(time.id).coverage,[span(0,1)]);
    await j.tip(6,at(6));assert.equal(f.posts.length,1);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.live(time.id,true);
    await j.tip(2,at(2));await j.start({ranges:[requestRange(time.id,1,2,false)]});
    assert.equal(j.status().following,true);
    f.unavailable=true;
    await j.tip(3,at(3));
    assert.equal(j.status().state,'blocked');assert.equal(j.status().following,false);
    assert.match(j.status().message,/set Out/);assert.equal(j.state(time.id).to,3);
    assert.equal(f.posts.length,1);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(amount.id,true);j.live(amount.id,true,2);
    await j.tip(4,at(4));
    const selection={...span(0,4),cap:false,backfill:1,backfill_hash:at(1)};
    for(const bad of [{backfill:5},{backfill_hash:at(2)},{cap:true}]){
      await j.start({...selection,...bad});
      assert.equal(j.status().state,'error');assert.equal(f.posts.length,0,'Never write through a stale Global Out');
    }
    await j.start(selection);
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(j.state(amount.id).coverage,[span(3,4)]);
    await j.tip(5,at(5));
    assert.deepEqual(j.state(amount.id).coverage,[span(4,5)],'Global Out only caps fields with Live off');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    f.short={network:'mainnet',state:'partial',revision:sha('short'),from:0,to:3,
      fields:['header','transactions','inputs','outputs','value_sats'],
      coverage:[span(1,1),span(3,3)],gaps:[span(0,0),span(2,2)],
      field_coverage:{header:[span(0,3)],transactions:[span(0,3)],inputs:[span(0,3)],outputs:[span(1,3)],
        value_sats:[span(1,1),span(3,3)]}};
    await j.refresh();
    assert.deepEqual(j.state(input.id).coverage,[span(0,3)]);
    assert.deepEqual(j.state(amount.id).coverage,[span(1,1),span(3,3)]);
    assert.deepEqual(j.state(amount.id).gaps,[span(0,0),span(2,2)]);
    assert.deepEqual(j.state(hash.id).coverage,[],'A saved header is not a calculated hash');
    j.arm(hash.id,true);j.live(hash.id,true);
    await j.tip(4,at(4));await j.start({...span(0,3),cap:true}); // Exact local end, even with Live enabled.
    assert.equal(j.status().state,'ready',j.status().message);
    assert.equal(j.status().following,false);
    assert.deepEqual(f.posts.map(x=>x.path),['calculations']);
    assert.equal(f.values[0].tables.blocks.length,4);
    assert.deepEqual(j.state(hash.id).coverage,[span(0,3)]);
    assert.deepEqual(j.state(custom(f.book,3).id).coverage,[],'A lookalike must never inherit coverage');
    await j.tip(5,at(5));assert.equal(f.posts.length,1);
    f.short.revision=sha('different');await j.refresh();
    assert.deepEqual(j.state(hash.id).coverage,[]);assert.equal(j.state(hash.id).state,'blocked');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,id=custom(f.book).id;
    j.arm(id,true);j.live(id,true);j.arm(amount.id,true);
    await j.tip(4,at(4));await j.start({...span(0,2),from_hash:at(0),to_hash:at(2)});
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(j.state(id).coverage,[span(0,4)]);
    assert.deepEqual(j.state(amount.id).coverage,[span(0,2)]);
    assert.equal(j.state(amount.id).following,false);
    const recipe=f.runs[0].definition.recipe.recipe;
    assert.deepEqual(recipe.functions,['SCALE(x) = x * 2']);
    assert.deepEqual(recipe.formulas,f.book.config.formulas.slice(0,2));
    assert.deepEqual(f.values[0].tables.blocks.fields.Total,[{$integer:'2'},{$integer:'4'},{$integer:'6'}]);
    const n=f.posts.length;
    await j.tip(4,at(4));assert.equal(f.posts.length,n);
    await j.tip(6,at(6));assert.deepEqual(j.state(id).coverage,[span(0,6)]);
    assert.equal(j.state(amount.id).through,2);
    j.live(id,false);assert.equal(j.status().following,false);
    const stopped=f.posts.length;
    await j.tip(7,at(7));assert.equal(f.posts.length,stopped);
    const reopened=f.open();await reopened.refresh();
    assert.equal(reopened.status().armed,0);assert.equal(f.posts.length,stopped);
    assert.deepEqual(reopened.state(id).coverage,[],'Stored output requires replay');
    assert.deepEqual(reopened.state(id).saved,[span(0,6)]);
    reopened.arm(id,true);await reopened.start(span(0,2));
    assert.equal(reopened.status().state,'ready',reopened.status().message);
    assert.equal(f.posts.length,stopped,'Replaying an identical slice must not overwrite it');
    f.book=makeBook('Total = 9');reopened.sync([custom(f.book)]);
    assert.equal(reopened.state(id).armed,false);assert.deepEqual(reopened.state(id).coverage,[]);
    reopened.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    f.gap=1;
    j.arm(amount.id,true);j.live(amount.id,true);
    await j.start(span(0,4));
    assert.equal(j.state(amount.id).state,'blocked',j.status().message);
    assert.deepEqual(j.state(amount.id).coverage,[span(0,0)]);
    assert.deepEqual(j.state(amount.id).gaps,[span(1,4)]);
    const count=f.posts.length;
    await j.tip(5,at(5));assert.equal(f.posts.length,count,'A missing input must not auto-retry');
    f.gap=null;
    await j.start(span(0,4));
    assert.equal(j.status().state,'following',j.status().message);
    assert.equal(f.long.length,1,'Resuming must keep the saved prefix in its original run');
    j.destroy();
  }
  for(const rawFirst of [false,true]){
    // On a cold restart the first /calculations response is stale until
    // /segments finishes rechecking. The original bodies can be gone.
    const f=fixture(),j=f.jobs;
    j.arm(hash.id,true);
    await j.start({...span(0,4),cap:true});
    assert.equal(f.runs.length,1);
    const s=f.long[0];
    Object.assign(s,{state:'resume',checked_segments:0,verified_through:-1});
    const cold=f.open(),before=f.posts.length;
    if(rawFirst)cold.arm(time.id,true);
    cold.arm(hash.id,true);
    if(!rawFirst)cold.live(hash.id,true);
    await cold.start({...span(0,4),cap:rawFirst});
    assert.equal(cold.status().state,rawFirst?'ready':'following',cold.status().message);
    assert.deepEqual(cold.state(hash.id).coverage,[span(0,4)]);
    assert.deepEqual(f.posts.slice(before).map(p=>p.action),['resume','resume','resume']);
    assert.equal(f.runs.length,1);
    cold.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    f.unavailable=true;j.arm(time.id,true);j.live(time.id,true);
    await j.start(span(0,1));
    assert.equal(j.status().state,'blocked');assert.equal(f.posts.length,0);
    assert.match(j.status().message,/set Out/);assert.doesNotMatch(j.status().message,/token|Syntax|</);
    await j.start({...span(0,1),cap:true});
    assert.equal(j.status().state,'ready',j.status().message);
    assert(f.posts.every(p=>p.path==='segments'));
    j.destroy();
  }
  {
    // Fixed coordinates can occupy a later chunk of an approved range.
    // Both the worker and the retained source must pin the same block.
    const f=fixture();
    f.book=makeBook('Total = [block.'+at(3)+'.height] + [block.1.height] + height');
    const j=f.open(),id=custom(f.book).id;
    j.arm(id,true);j.live(id,true);
    await j.start(span(0,2));
    assert.equal(j.status().state,'error');assert.equal(f.posts.length,0);
    await j.start(span(0,3));
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(f.values[0].tables.blocks.fields.Total.map(r=>r.$integer),['4','5','6','7']);
    await j.tip(4,at(4));
    assert.equal(j.state(id).through,4,j.status().message);
    assert.equal(f.values.at(-1).tables.blocks.fields.Total[0].$integer,'8');
    j.destroy();
  }
  {
    const f=fixture();
    f.book=makeBook('Total = SCALE(INC(Base))',[
      {name:'Inc',source:'function Inc(x) { return Add(x); }',params:['x'],calls:['Add']},
      {name:'Add',source:'function Add(x) { return x + 1n; }',params:['x'],calls:[]},
      {name:'Skip',source:'function Skip(x) { return 1n / x; }',params:['x'],calls:[]}]);
    const j=f.open(),id=custom(f.book).id;
    j.arm(id,true);await j.start(span(0,1));
    assert.equal(j.status().state,'ready',j.status().message);
    assert.deepEqual(f.values[0].tables.blocks.fields.Total,[{$integer:'4'},{$integer:'6'}]);
    const recipe=f.runs[0].definition.recipe;
    assert.deepEqual(recipe.dependencies.map(k=>k.name),['Inc','Add','SCALE']);
    assert.equal(recipe.recipe.functions.length,3);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.live(time.id,true);
    f.beforePost=b=>{if(b.action==='advance')j.stop('Paused');};
    await j.start({...span(0,5),cap:true});
    assert.equal(j.status().state,'stopped');assert.equal(j.status().message,'Paused');
    assert.equal(f.posts.length,2);assert.deepEqual(j.state(time.id).coverage,[span(0,1)]);
    f.beforePost=null;
    Object.assign(f.long[0],{state:'resume',verified_through:-1,checked_segments:0});
    await j.start({...span(0,5),cap:true});
    await j.start(span(0,5));assert.equal(j.status().state,'following',j.status().message);
    assert(f.posts.some(x=>x.action==='resume'));assert.equal(f.long.length,1);
    f.doc.hidden=true;f.doc.dispatchEvent(new Event('visibilitychange'));
    const writes=f.posts.length;
    f.doc.hidden=false;await j.tip(6,at(6));
    assert.equal(f.posts.length,writes,'Returning to the tab must not resume a stopped run');
    j.destroy();
  }
  for(const fault of ['conflict','stale','race','lostResponse']){
    const f=fixture(),j=f.jobs;
    f[fault]=true;j.arm(hash.id,true);j.live(hash.id,true);
    await j.start(span(0,2));
    assert.equal(j.status().state,'error',fault+' · '+j.status().message);
    assert.equal(j.status().following,false);
    assert.deepEqual(j.state(hash.id).coverage,[]);
    const count=f.posts.length;
    await j.tip(4,at(4));assert.equal(f.posts.length,count);
    if(fault==='lostResponse'){
      f.lostResponse=false;await j.start({...span(0,1),cap:true});
      assert.equal(f.posts.length,count);assert.deepEqual(j.state(hash.id).coverage,[span(0,1)]);
    }
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.live(time.id,true);
    await j.tip(1,at(1));
    await j.start({...span(0,1),from_hash:sha('bad marker')});
    assert.equal(j.status().state,'error');assert.equal(f.posts.length,0);
    await j.start(span(0,1));assert.equal(j.status().following,true);
    const count=f.posts.length;
    f.fork=1;await j.tip(2,at(2));
    assert.equal(j.status().following,false);assert.equal(f.posts.length,count);
    assert.match(j.status().message,/chain changed/);
    f.fork=null;await j.start(span(0,2));
    await j.tip(2,sha('same height fork'));
    assert.equal(j.status().following,false);assert.equal(j.state(time.id).through,null);
    j.destroy();
  }
  {
    // Many tips can arrive while the first approved save is in flight.
    // Catch up to the latest in one contiguous slice, with no duplicate work.
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.live(time.id,true);
    await j.tip(0,at(0));
    f.chunk=512;
    f.beforePost=async body=>{
      if(body.action!=='append')return;
      f.beforePost=null;
      for(let i=1;i<=130;i++)await j.tip(i,at(i));
    };
    await j.start(span(0,0));
    assert.equal(j.status().following,true,j.status().message);
    assert.equal(j.state(time.id).through,130);
    assert.deepEqual(f.long.map(({from,to})=>span(from,to)),[span(0,130)]);
    assert.deepEqual(f.posts.map(p=>p.to),[0,130]);
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,id=custom(f.book).id;
    for(const key of [id,time.id]){j.arm(key,true);j.live(key,true);}
    await j.tip(0,at(0));await j.start(span(0,0));
    for(let i=1;i<=130;i++)await j.tip(i,at(i));
    assert.equal(j.status().following,true,j.status().message);
    assert.equal(j.status().remainingSources,64);
    assert.equal(j.status().remainingResults,128);
    assert.equal(j.status().remainingLiveSources,63);
    assert.equal(j.status().remainingLiveResults,4096-131);
    assert.deepEqual(j.state(id).coverage,[span(0,130)]);
    assert.deepEqual(j.state(time.id).coverage,[span(0,130)]);
    assert.equal(f.long.length,1,'Extending the same Live tail must not consume another range');
    assert.equal(f.runs.length,131);
    assert(f.posts.every(p=>p.path==='live'||p.path==='live/calculations'));
    assert(f.runs.every(r=>r.live&&r.source_id===f.long[0].id));
    assert.notEqual(f.runs[0].source_revision,f.long[0].revision,'The original proof remains immutable');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(hash.id,true);j.live(hash.id,true);
    await j.tip(4,at(4));await j.start(span(0,4));
    assert.equal(j.status().state,'following',j.status().message);
    assert.equal(f.runs.length,3);
    const s=f.long[0];
    Object.assign(s,{state:'resume',checked_segments:0,verified_through:-1});
    const cold=f.open(),before=f.posts.length;
    await cold.refresh();await cold.tip(4,at(4));
    assert.equal(f.posts.length,before);
    assert.deepEqual(cold.state(hash.id).coverage,[]);
    cold.arm(hash.id,true);cold.live(hash.id,true);
    await cold.start({...span(0,4),cap:true});
    assert.equal(cold.status().state,'ready',cold.status().message);
    await cold.start(span(0,4));
    assert.equal(cold.status().state,'following',cold.status().message);
    assert.deepEqual(f.posts.slice(before).map(p=>p.action),['resume','resume','resume']);
    assert.deepEqual(cold.state(hash.id).coverage,[span(0,4)]);
    const original=s.id;
    await cold.tip(5,at(5));
    assert.equal(f.long.length,1);assert.equal(f.long[0].id,original);
    assert.deepEqual(cold.state(hash.id).coverage,[span(0,5)]);
    cold.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    j.arm(time.id,true);j.live(time.id,true);f.lostAppend=true;
    j.arm(hash.id,true);j.live(hash.id,true);
    await j.tip(2,at(2));await j.start(span(0,2));
    assert.equal(j.status().state,'error');assert.equal(f.posts.length,1);
    assert.deepEqual(j.state(time.id).coverage,[span(0,1)]);
    j.arm(hash.id,false);
    f.lostAppend=false;await j.tip(3,at(3));assert.equal(f.posts.length,1);
    await j.start(span(0,3));assert.equal(j.status().following,true,j.status().message);
    assert.equal(f.posts.length,2);assert.equal(f.long.length,1);
    j.destroy();
  }
  for(const formula of [false,true]){
    // The finite stores retain their independent limits. For the calculation
    // ceiling, reuse a pre-existing broad source so the source cap cannot mask it.
    const f=fixture(),j=f.jobs,id=formula?custom(f.book).id:time.id,limit=formula?128:64;
    if(formula)f.short={network:'mainnet',state:'ready',revision:sha('pinned'),from:0,to:149,
      fields:['header'],coverage:[span(0,149)],gaps:[],field_coverage:{header:[span(0,149)]}};
    j.arm(id,true);
    for(let i=0;i<limit;i++)await j.start(span(i,i));
    assert.equal(j.state(id).through,limit-1,j.status().message);
    assert.equal(j.status().following,false);
    assert.equal(formula?f.runs.length:f.long.length,limit);
    const writes=f.posts.length;
    await j.start(span(limit,limit));await j.tip(limit+1,at(limit+1));
    assert.equal(j.status().state,'blocked',j.status().message);
    assert.match(j.status().message,new RegExp(String(limit)));
    assert.equal(j.status().following,false);
    assert.deepEqual(j.state(id).coverage,[span(0,limit-1)]);
    assert.equal(f.posts.length,writes,'No writes or automatic retries at capacity');
    j.destroy();
  }
  {
    const f=fixture(),j=f.jobs,raw=GatewayTableSources.tracks[0];
    const total=custom(f.book),id=total.id;
    j.sync([time,raw,amount,total]);
    assert.deepEqual(j.state(raw.id).fields,['header','block']);
    assert(!j.state(amount.id).fields.includes('block'));
    await j.tip(10,at(10));j.arm(time.id,true);
    await j.start({ranges:[requestRange(time.id,8,10)]});
    const fixed=structuredClone(f.long);
    j.arm(time.id,false);
    for(const [track,keep] of [[raw,2],[total,3],[amount,1]]){
      j.arm(track.id,true);
      assert.throws(()=>j.live(track.id,true,-1));
      assert.throws(()=>j.live(track.id,true,2147483648));
      assert(GatewayTableTrackLive.keepValid(4097));
      j.live(track.id,true,keep);
      assert.equal(j.state(track.id).keep,2);
    }
    const ranges=[raw,total,amount].map(t=>requestRange(t.id,0,10,false));
    await j.start({ranges:ranges.map(r=>({...r,keep:99}))});
    assert.equal(j.status().state,'error');assert.deepEqual(f.long,fixed,'Stale review is harmless');
    await j.start({ranges,allow_peers:true});
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(j.state(raw.id).coverage,[span(9,10)]);
    assert.deepEqual(j.state(amount.id).coverage,[span(9,10)]);
    assert.deepEqual(j.state(id).coverage,[span(9,10)]);
    assert.equal(f.runs.length,2);
    assert.equal(new Set(f.long.filter(s=>s.keep).map(s=>s.owner)).size,3);
    await j.tip(12,at(12));
    assert.equal(j.status().state,'following',j.status().message);
    assert.deepEqual(j.state(raw.id).coverage,[span(11,12)]);
    assert.deepEqual(j.state(amount.id).coverage,[span(11,12)]);
    assert.deepEqual(j.state(id).coverage,[span(11,12)]);
    assert.deepEqual(f.runs.map(r=>r.from),[11,12]);
    assert.deepEqual(f.long.filter(s=>!s.live),fixed);
    assert(f.posts.filter(p=>p.action==='append').every(p=>p.from>=8&&p.to<=12));
    j.stop();
    const writes=f.posts.length,reopen=f.open();
    reopen.sync([raw,total,amount,time]);
    await reopen.tip(12,at(12));await reopen.refresh();
    assert.equal(reopen.status().armed,0);assert.equal(reopen.state(id).coverage.length,0);
    assert.deepEqual(reopen.state(raw.id).coverage,[span(11,12)]);
    assert.deepEqual(reopen.state(time.id).coverage,[span(8,10)],'A rolling receipt must not expand fixed coverage');
    reopen.arm(id,true);reopen.live(id,true,2);
    await reopen.start({ranges:[requestRange(id,0,12,false)]});
    assert.equal(reopen.status().state,'following',reopen.status().message);
    assert.deepEqual(reopen.state(id).coverage,[span(11,12)]);
    assert.equal(f.posts.length,writes,'Recheck retained receipts without appending');
    reopen.stop();reopen.arm(id,false);
    reopen.arm(amount.id,true);reopen.live(amount.id,true,2);
    f.gap=13;
    await reopen.start({ranges:[requestRange(amount.id,0,12,false)]});
    await reopen.tip(13,at(13));
    assert.equal(reopen.status().state,'blocked',reopen.status().message);
    assert.deepEqual(reopen.state(amount.id).coverage,[span(11,12)],'A gap preserves the last complete window');
    reopen.destroy();
  }
  {
    const f=fixture(),j=f.jobs;
    f.book=makeBook('Total = [block.0.height] + height');
    const field=custom(f.book);j.sync([field]);j.arm(field.id,true);j.live(field.id,true,2);
    assert.equal(j.state(field.id).fixedInputs,true);
    await j.start({ranges:[requestRange(field.id,0,3,false)]});
    assert.match(j.status().message,/fixed block references/i);
    assert.equal(f.posts.length,0);j.destroy();
  }
  assert.equal(workers,0,'Workers must be released on all exit paths');
  console.log('Table track jobs passed · indexes, independent drafts, local slices, verified results, gaps, interruptions and Live boundaries');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
