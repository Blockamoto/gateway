'use strict';
// Controller + real worker and formula engine. The simulated HTTP boundary
// records what survives a shutdown and can lose replies after durable saves.
// No local server, block directory or browser profile is used.
const assert=require('node:assert/strict');
if(!globalThis.crypto)globalThis.crypto=require('node:crypto').webcrypto;
const {columns,request,prepare,sha256}=require('./table-test-workbook');
for(const script of ['table-runs','table-continuous','table-calculations','table-field-stream'])
  require('../ui/shell/'+script+'.js');
const api=GatewayTableFieldStream;
// Control the page's elapsed time without touching the worker's clock.
let elapsed=0;
Object.defineProperty(globalThis,'performance',{configurable:true,value:{now:()=>elapsed}});
const hash=n=>n.toString(16).padStart(64,'0');
const field='Running',large=9007199254740993n;
const exact=(origin,n)=>BigInt(n-origin+1)*(large+1n);
const clone=x=>JSON.parse(JSON.stringify(x));
async function fixture(from,to){
  const {engine,config,book}=await prepare({name:field,functions:[],formulas:[
    {scope:'transactions',source:'Units = output_count + '+large},
    {scope:'blocks',source:'Per block = SUM(transactions.Units)'},
    {scope:'blocks',source:'Running = SUM_BEFORE([Per block],'+from+') + [Per block]'}]});
  const workbook={config,columns,fields:engine.fields,data:{recipe:book,fingerprint:engine.fingerprint}};
  const source={state:'ready',id:'a'.repeat(64),revision:'b'.repeat(64),from:0,to,through:to,
    verified_through:to,segments:Math.ceil((to+1)/512),checked_segments:Math.ceil((to+1)/512),
    fields:['header','transactions'],from_hash:hash(1),to_hash:hash(to+1)};
  const base={source,field,workbook,from,to},key=api.rules(base);
  let journal={version:'',point:null};
  const log={starts:0,stops:0,fed:[],reads:[],writes:0,points:[],receipts:0,pages:0,seen:[],status:[],fault:''};
  const stored=new Map();
  function row(height,keys){
    const selected=hash(height+1);
    const previous_hash=log.fault==='fork'&&height===journal.point.through?hash(123456789):hash(height);
    const header={height,block_hash:selected,previous_hash,transaction_count:1};
    const transactions=[{tx_index:0,txid:hash(50000+height),height,block_hash:selected,output_count:1}];
    return {state:'ready',id:source.id,revision:source.revision,height,selected,header,parts:keys?{transactions}:{}};
  }
  globalThis.fetch=async(url,{signal})=>{
    signal.throwIfAborted();
    const [endpoint,query]=url.split('?'),q=new URLSearchParams(query);
    assert.equal(endpoint,'/api/v1/table/segments');
    assert.equal(q.get('id'),source.id);
    assert.equal(q.get('revision'),source.revision);
    if(!q.has('scope'))return {ok:true,json:async()=>log.fault==='gap'?{...source,checked_segments:0}:source};
    const n=Number(q.get('height')),limit=Number(q.get('limit')),parts=q.get('parts');
    assert.equal(q.get('scope'),'scan');
    assert(['transactions',''].includes(parts));
    log.reads.push([n,limit,parts]);
    const blocks=Array.from({length:Math.min(limit,to+1-n,47)},(_,i)=>row(i+n,parts));
    return {ok:true,json:async()=>({...source,blocks})};
  };
  GatewayTableCalculations.createRunner=()=>{
    log.starts++;
    let stopped=false;
    return {stop(){assert(!stopped);stopped=true;log.stops++;},
      async send(action,body){
        assert(!stopped);
        if(action==='block'){
          log.fed.push(body.height);
          if(log.fault==='slow')elapsed+=10000;
        }
        const {id,...data}=body;
        return request('scan:'+action,structuredClone(data));
      }};
  };
  async function endpoint(path,signal,args){
    signal.throwIfAborted();
    if(path==='field-checkpoints'){
      const {action,source_id,revision,rules,version,point}=args;
      assert.equal(source_id,source.id);assert.equal(revision,source.revision);assert.equal(rules,key);
      if(action==='read'){
        const out=clone(journal);
        if(log.fault==='bad cursor')out.point.carry.values={};
        if(log.fault==='bad prefix')out.point.completed[0].from++;
        return out;
      }
      log.writes++;
      assert.equal(action,'save');
      assert.equal(version,journal.version);
      if(log.fault==='conflict')throw Error('concurrent write');
      assert.equal(point.carry.through,point.through);
      assert.equal(point.previous_hash,hash(point.through));
      assert.equal(point.block_hash,hash(point.through+1));
      assert.equal(point.field,field);
      assert.equal(point.origin,from);assert.equal(point.end,to);
      assert.deepEqual(point.completed.slice(0,journal.point?.completed.length??0),journal.point?.completed||[]);
      if(log.fault==='before final'&&point.through===to)throw Error('disk full');
      journal={version:sha256(JSON.stringify(point)),point:clone(point)};
      log.points.push(point.through);
      if(log.fault==='lost final'&&point.through===to)throw Error('lost final reply');
      if(log.fault==='lost partial'&&point.carry.window&&point.completed.length===log.failSlice)throw Error('lost partial reply');
      return clone(journal);
    }
    if(path.startsWith('calculations?')){
      log.pages++;
      const q=new URLSearchParams(path.split('?')[1]),record=clone(stored.get(q.get('id')));
      assert.equal(q.get('revision'),record.revision);
      if(log.fault==='bad page')record.values.tables.blocks.fields[field][0].$integer='123';
      return record;
    }
    assert.equal(path,'calculations');assert(args instanceof Blob);
    log.receipts++;
    const text=await args.text(),raw=JSON.parse(text),id=sha256(JSON.stringify(raw.definition));
    assert.equal(raw.previous,'');assert(!stored.has(id));
    const full={...raw,id,revision:sha256(text),state:'ready',values_hash:sha256(JSON.stringify(raw.values))};
    stored.set(id,full);
    if(log.fault==='lost receipt')throw Error('lost receipt reply');
    const {values,...item}=full;
    return clone(item);
  }
  async function target(a,b,spec){
    assert.deepEqual(spec,{rules:key,origin:from,end:to});
    const name=api.name({...spec,from:a,to:b});
    assert.deepEqual(api.parse(name),{origin:from,end:to,from:a,to:b,prefix:key.slice(0,24)});
    const definition={format:'gateway.table-run/1',runtime:'table-scan/1',mode:'fields',name,recipe:workbook.data};
    const id=sha256(JSON.stringify(definition)),{values,...item}=stored.get(id)||{};
    if(log.fault==='stale')item.source_revision=hash(87654321);
    return {id,definition,existing:stored.has(id)?item:null};
  }
  const controller=new AbortController(),signal=controller.signal;
  const view=GatewayTableCalculations.historyDisplay(()=>{});
  let page;
  const options={...base,signal,request:endpoint,target,
    progress:(text,status)=>{assert(text);log.status.push(status);},
    confirmed:async result=>{
      const {runner,source,from:a,to:b,item,out,created}=result;
      log.seen.push([a,b,created]);
      if(!runner)return;
      await page.capture({runner,source,from:a,to:b,recipe:workbook,item,out});
      const resultPage=await runner.send('page',{table:'blocks',offset:b-a,limit:1,revision:source.revision});
      assert.equal(resultPage.rows[0].Running,exact(from,b));
    }};
  async function run(fault=''){
    log.fault=fault;log.fed=[];log.reads=[];log.status=[];log.seen=[];
    page=view.begin(workbook);
    const response=await api.run(options);
    page.publish();
    assert.deepEqual(response,journal);
    assert.equal(log.starts,log.stops);
    const row={height:to,block_hash:hash(to+1)};
    const display=await view.forRows(workbook.fields,[row],signal);
    assert.equal(display(row,{Running:null}).Running,exact(from,to));
    return response;
  }
  return {source,options,run,log,stored,controller,journal:()=>journal};
}
async function failsafe(){
  const s=await fixture(2,530),{run,log,controller}=s;
  const good=api.name({origin:2,end:530,from:2,to:530,rules:'0'.repeat(64)});
  for(const invalid of [good.replace(' 2-',' 02-'),good+'x',good.replace(' 2-530 ',' 5-530 '),
    'History 0-32768 0-32768 '+'a'.repeat(24),null,{},'History'])assert.equal(api.parse(invalid),null);
  assert.throws(()=>api.rules({...s.options,from:0}),/complete history/);
  await assert.rejects(run('gap'),/complete/);
  await assert.rejects(run('conflict'),/concurrent write/);
  assert.equal(log.writes,1);
  log.failSlice=0;
  await assert.rejects(run('lost partial'),/lost partial reply/);
  assert.equal(s.journal().point.through,513);
  assert.equal(s.journal().point.completed.length,0);
  await assert.rejects(run('bad cursor'),/incomplete or damaged/);
  await assert.rejects(run('fork'),/previous block changed/);
  assert.equal(log.fed.length,0);
  await assert.rejects(run('before final'),/disk full/);
  assert.deepEqual(log.reads[0],[513,1,'']);
  assert.equal(log.fed[0],514);
  assert.equal(log.receipts,1);
  await assert.rejects(run('stale'),/differs/);
  await assert.rejects(run('lost final'),/lost final reply/);
  assert.equal(log.receipts,1);
  assert.equal(s.journal().point.through,530);
  await assert.rejects(run('bad prefix'),/incomplete or damaged/);
  await assert.rejects(run('bad page'),/differs/);
  const done=await run();
  assert.deepEqual(log.seen,[[2,530,false]]);
  assert.equal(log.reads.length,0);
  assert.equal(log.fed.length,0);
  assert(!done.point.carry.window);
  assert.equal(log.receipts,1);
  controller.abort();
  await assert.rejects(run(),/aborted/);
  console.log('PASS checkpoint recovery · source gap, writer conflict, cursor, changed parent, low disk, receipt and final reply loss');
}
async function restart(){
  const s=await fixture(0,10),{run,log}=s;
  await assert.rejects(run('lost receipt'),/lost receipt reply/);
  assert.equal(s.journal().point,null);
  await run();
  assert.deepEqual(log.seen,[[0,10,false]]);
  assert.deepEqual(log.fed,Array.from({length:11},(_,i)=>i));
  assert.equal(log.receipts,1);
  console.log('PASS orphaned receipt · exact recheck with no duplicate or overwrite');
  const slow=await fixture(0,10);
  await slow.run('slow');
  assert.deepEqual(slow.log.points,[2,5,8,10]);
  console.log('PASS slow scans · a restart point every 30 simulated seconds');
}
async function scale(){
  const end=33329,s=await fixture(0,end),{run,log,options,source}=s;
  log.failSlice=1;
  await assert.rejects(run('lost partial'),/lost partial reply/);
  const prefix=s.journal().point;
  assert.equal(prefix.through,33279);
  assert.deepEqual(log.points,[511,4607,8703,12799,16895,20991,25087,29183,32767,33279]);
  assert.equal(prefix.carry.window.rows.length,512);
  assert.deepEqual(prefix.completed.map(x=>[x.from,x.to]),[[0,32767]]);
  assert.deepEqual(log.seen,[[0,32767,true]]);
  const {point}=await run();
  assert.deepEqual(log.reads[0],[33279,1,'']);
  assert.deepEqual(log.fed,Array.from({length:50},(_,i)=>33280+i));
  assert.deepEqual(log.seen,[[0,32767,false],[32768,end,true]]);
  assert.equal(log.receipts,2);
  assert.equal(point.completed.length,2);
  assert.equal(log.status[0].through,33279);
  assert.equal(log.status.at(-1).through,end);
  await run();
  assert.equal(log.pages,1);
  assert.equal(log.fed.length,0);
  const item=s.stored.get(point.completed.at(-1).id);
  const slice=api.parse(item.definition.name),runner=GatewayTableCalculations.createRunner();
  const args={slice,runner,signal:options.signal,mode:'fields',workbook:options.workbook,
    from:slice.from,through:end,sourceId:source.id,revision:source.revision,progress(){}};
  await assert.rejects(api.replay({...args,slice:{...slice,prefix:'wrong'}}),/changed/);
  const answer=await api.replay(args);
  assert.equal(answer.head.height,end);
  const digest=await runner.send('resultHash',{revision:source.revision});
  assert.equal(digest,item.values_hash);
  assert.equal(log.fed.length,end+1);
  runner.stop();
  console.log('PASS two 32,768-height windows · 33,330 blocks, changed process after block 33,279, final page and independent replay');
}
(async()=>{await failsafe();await restart();await scale();})().catch(e=>{console.error(e);process.exitCode=1;});
