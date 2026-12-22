'use strict';
// Stream a revision of verified local data. Keep only this batch of inputs
// on the page, and let the same worker carry the calculation across chunks.
(function(host){
  const scans='/api/v1/table/segments',images='/api/v1/table/checkpoints';
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const hash=v=>typeof v==='string'&&/^[0-9a-f]{64}$/.test(v);
  const sha=bytes=>host.GatewayTableRuns.sha(bytes);
  const fmt=n=>n.toLocaleString('en-US');
  const maxBytes=32*1024*1024;
  const params=({id,revision})=>({id,revision});
  async function request(endpoint,query,signal,options={}){
    signal?.throwIfAborted();
    const res=await fetch(endpoint+'?'+new URLSearchParams(query),{credentials:'same-origin',cache:'no-store',
      signal:signal?AbortSignal.any([signal,AbortSignal.timeout(95000)]):AbortSignal.timeout(95000),...options});
    if(res.ok)return res;
    const data=await res.json().catch(()=>null);
    throw Object.assign(Error(data?.error||'Unable to read this saved range.'),{status:res.status});
  }
  function validate(data,source){
    check(data?.id===source.id&&data.revision===source.revision&&data.state==='ready',
      'This long run changed. Recheck the saved chunks before calculating.');
    return data;
  }
  async function verify(source,signal){
    check(hash(source.id)&&hash(source.revision),'Missing saved range identity.');
    const res=await request(scans,params(source),signal);
    const now=validate(await res.json(),source);
    check(now.from>=0&&Number.isSafeInteger(now.from)&&Number.isSafeInteger(now.to)&&now.from<=now.to&&
      now.through===now.to&&now.verified_through===now.to&&now.segments>0&&now.checked_segments===now.segments&&
      Array.isArray(now.fields)&&now.fields.includes('header'),'A complete, rechecked long run is required.');
    return now;
  }
  async function batch(source,at,limit,parts,signal,readRows){
    const byHash=hash(at);
    const query={...params(source),scope:'scan',...(byHash?{hash:at}:{height:at}),limit};
    const read=async keys=>{
      const projected=source.inputs&&!byHash&&keys.length;
      const saved=projected&&source.inputs.saved;
      const selected=saved&&saved.choice(at),reusing=selected&&selected.every(Boolean);
      const src=reusing?{...source,inputs:{...source.inputs,plan:saved.plan}}:source;
      const cap=source.inputs?.saved?1:limit;
      if(reusing&&saved.only)keys=[];
      const list=projected&&keys.length?await host.GatewayTableInputs.batch(src,at,cap,keys,signal,request,validate):
        validate(await (await request(scans,{...query,limit:Math.min(query.limit,cap),parts:keys.join(',')},signal)).json(),source).blocks;
      if(projected&&src.inputs.plan.select(at)?.countOnly)keys=[];
      check(Array.isArray(list)&&list.length&&list.length<=limit,'Missing or oversized long run batch.');
      for(const [i,b] of list.entries()){
        validate(b,source);
        check(hash(b.selected)&&b.header?.height===b.height&&b.header.block_hash===b.selected&&
          Number.isSafeInteger(b.height)&&b.height>=source.from&&b.height<=source.to&&
          (byHash?b.selected===at:b.height===at+i)&&b.parts&&keys.every(k=>Array.isArray(b.parts[k])),
          'Missing, stale or reordered block in this batch.');
      }
      if(reusing){
        check(list.length===1,'Expected one anchored height.');
        await saved.attach(list[0],selected,signal,request);
      }
      return list;
    };
    try{return await read(parts);}
    catch(e){
      // A single dense block may exceed the batch budget. Reopen only that
      // height, using the same pinned source for every page of every part.
      if(e.status!==413||!parts.length||source.inputs)throw e;
      query.limit=1;
      const [b]=await read([]);
      for(const key of parts){
        const rows=await readRows(source,key,signal,b.height);
        check(rows.every(row=>row.height===b.height&&row.block_hash===b.selected),'A saved row has a different parent block.');
        b.parts[key]=rows;
      }
      return [b];
    }
  }
  async function anchors({source,to,runner,signal,workbook,readRows,requiredParts}){
    const groups=new Map();
    for(const ref of new Set(workbook.fields.flatMap(f=>f.references))){
      if(!ref.startsWith('block.'))continue;
      const m=host.GatewayBitcoinFormulas.fixed.exec(ref);
      check(m,'Invalid fixed reference '+ref+'.');
      const [,at,tx,kind,,key]=m;
      const group=groups.get(at)||[];
      group.push({scope:kind?kind+'s':tx!=null?'transactions':'blocks',references:[key],ref});
      groups.set(at,group);
    }
    for(const [at,refs] of groups){
      const message='Fixed reference '+refs[0].ref+' is outside the verified calculation range.';
      const where=hash(at)?at:Number(at);
      check(hash(where)||where>=source.from&&where<=to,message);
      let b;
      try{[b]=await batch(source,where,1,requiredParts(refs),signal,readRows);}
      catch(e){if(e.status===404)throw Error(message);throw e;}
      check(b.height<=to,message);
      await runner.send('pins',{...b,refs:refs.map(r=>r.ref)});
    }
  }
  async function locate(source,recipe,signal){
    signal?.throwIfAborted();
    const digest=host.GatewayExpressions.stateRevision(recipe);
    const key={source_id:source.id,source_revision:source.revision,recipe:digest};
    const info=await (await request(images,key,signal)).json();
    check(info.state==='none'&&info.version==='none'||hash(info.version)&&(info.state==='damaged'||
      info.state==='ready'&&hash(info.checksum)&&info.head?.recipe_revision===digest&&hash(info.head.block_hash)&&
      Number.isSafeInteger(info.head.height)&&info.head.height>=0&&info.head.height<=source.to&&
      Number.isSafeInteger(info.bytes)&&info.bytes>0&&info.bytes<=maxBytes),'Invalid restart point metadata.');
    return {key,info};
  }
  async function reopen(source,point,signal){
    const {key,info}=point;
    check(key.source_id===source.id&&key.source_revision===source.revision&&info.state==='ready',
      'The source of this restart point changed.');
    const response=await request(images,{...key,version:info.version},signal);
    check(response.headers.get('Content-Type')==='application/octet-stream','Missing restart data.');
    const bytes=new Uint8Array(await response.arrayBuffer());
    check(info.bytes===bytes.length&&info.checksum===await sha(bytes),'The saved restart data changed. Recalculate from Genesis.');
    const [b]=await batch(source,info.head.height,1,[],signal);
    check(b.selected===info.head.block_hash,'This restart point belongs to another block.');
    return {checkpoint:{revision:source.revision,head:info.head,bytes,checksum:info.checksum},previous:b.selected};
  }
  async function save(source,runner,point,signal){
    const {key,info}=point;
    const data=await runner.send('checkpoint',{revision:source.revision});
    check(key.source_id===source.id&&key.source_revision===source.revision&&data.revision===source.revision&&
      key.recipe===data.head.recipe_revision&&data.bytes instanceof Uint8Array&&data.bytes.length<=maxBytes&&
      hash(data.checksum),'The calculation changed. Choose the same source and recipe.');
    const params={...key,previous:info.version,checksum:data.checksum};
    const res=await request(images,params,signal,{method:'POST',headers:{'Content-Type':'application/octet-stream'},body:data.bytes});
    const saved=await res.json();
    check(saved.state==='ready'&&hash(saved.version)&&saved.checksum===data.checksum&&saved.bytes===data.bytes.length&&
      saved.head.height===data.head.height&&saved.head.block_hash===data.head.block_hash&&saved.head.recipe_revision===key.recipe,
      'The saved restart point differs from the current result.');
    return {key,info:saved};
  }
  async function calculate(options){
    const {source,runner,signal,workbook,readRows,progress,parts,args,point,resume,shouldPause,pausing}=options;
    const {revision,from,to,stream}=args;
    const start={...args,longRun:true,compact:!!source.inputs};
    // Re-read the parent independently from this exact source. A running
    // field can resume within a slice as well as at the start of a new one.
    if(stream?.carry){
      const {through,block_hash,previous_hash}=stream.carry;
      check(Number.isSafeInteger(through)&&through>=stream.origin&&through>=from-1&&through<=to,
        'Missing or overlapping blocks in the running field.');
      const [b]=await batch(source,through,1,[],signal);
      check(b.selected===block_hash&&b.header.previous_hash===previous_hash,
        'The previous block changed. Recheck this running field.');
      start.stream={...stream,previous:b.selected};
    }
    if(resume){
      check(point?.info.state==='ready'&&point.info.head.height<=to,'Choose an end height at or after the restart point.');
      Object.assign(start,await reopen(source,point,signal));
    }
    const startResult=await runner.send('start',start);
    let next=stream?.carry?stream.carry.through+1:resume?point.info.head.height+1:from;
    let selected=start.stream?.previous??start.previous;
    check(startResult?.revision===revision&&startResult.next===next,'The worker could not verify the start of the calculation.');
    if(args.mode==='fields')await anchors(stream?{...options,to:stream.through}:options);
    const grouped=stream&&!parts.length&&!workbook.config.external.length;
    while(next<=to){
      const blocks=await batch(source,next,Math.min(512,to-next+1),parts,signal,readRows);
      for(let i=0;i<blocks.length;){
        signal.throwIfAborted();
        check(blocks[i].height===next,'Missing block '+fmt(next)+'.');
        const size=grouped?Math.min(64,blocks.length-i,512-(next-from)%512):1;
        const b=blocks[i+size-1];
        if((next-from)%(grouped?512:20)===0||b.height===to)
          progress('Calculating block '+fmt(next)+' of '+fmt(options.slice?.to??stream?.through??to)+'…');
        const finished=size===1?await runner.send('block',b):
          await runner.send('headers',{revision,blocks:blocks.slice(i,i+size)});
        check(finished.through===next+size-1,'The calculation stopped before block '+fmt(b.height)+'.');
        selected=b.selected;
        next+=size;i+=size;
        if(stream&&options.onFieldBlock)await options.onFieldBlock(finished.through,selected,b.header.previous_hash,size);
        if(shouldPause?.()&&next<=to){
          check(point&&args.mode==='state','No restart point is available.');
          pausing?.(next-1);
          const saved=await save(source,runner,point,signal);
          check(saved.info.head.height===next-1,'The restart point is incomplete.');
          return {paused:saved};
        }
      }
    }
    signal.throwIfAborted();
    const out=await runner.send('finish',{revision});
    await verify(source,signal);
    await source.inputs?.saved?.recheck(signal,request);
    check(out.revision===revision&&out.head?.height===to&&out.head.block_hash===selected,
      'This result refers to different history. Recheck the saved range.');
    // A restart checksum guarantees byte integrity only. Publishing an
    // actual result requires a fresh calculation over the original source.
    return resume?{...out,restored:true}:out;
  }
  host.GatewayTableContinuous={verify,locate,save,calculate};
})(typeof window==='undefined'?globalThis:window);
