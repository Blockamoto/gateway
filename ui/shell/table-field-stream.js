'use strict';
// Timeline calculates one running block field at a time. A result receipt
// holds a bounded slice; the sealed restart point joins slices in chain order.
// The worker still evaluates every dependency with the normal interpreter.
(function(host){
  const windowSize=32768,maxBlocks=1048576,format='gateway.table-field-point/1';
  // Save the first source batch promptly. A checkpoint includes all rows
  // already calculated in this slice, so avoid repeatedly writing the same
  // large prefix while a fast scan is advancing. Slow scans use the clock.
  const firstStep=512,nextStep=4096,periodMs=30000;
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const hash=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const fmt=n=>n.toLocaleString('en-US');
  const encode=text=>new TextEncoder().encode(text);
  const sha=bytes=>host.GatewayTableRuns.sha(bytes);
  const changed='The running field or its saved data changed. Recheck the source before continuing.';
  const damaged='The running field restart point is incomplete or damaged.';
  const mismatch='A running field result differs from its saved receipt. Recheck the calculation.';
  const stopAt=(from,end)=>Math.min(end,from+windowSize-1);
  function range(origin,end){
    return height(origin)&&height(end)&&end>=origin&&end-origin<maxBlocks;
  }
  function rules({workbook,field,from,to}){
    check(range(from,to)&&hash(workbook?.data?.fingerprint)&&field===workbook.data.recipe.name&&
      workbook.fields.some(f=>f.scope==='blocks'&&f.name===field&&f.historyFrom===from)&&
      host.GatewayExpressions.historyFrom(workbook.fields)===from,
      'Choose a running block field and its complete history.');
    return host.GatewayExpressions.packageDigest([format,workbook.data,field,from,to,windowSize]);
  }
  function parse(name){
    const m=typeof name==='string'&&name.length<=80&&
      /^History (\d{1,10})-(\d{1,10}) (\d{1,10})-(\d{1,10}) ([0-9a-f]{24})$/.exec(name);
    if(!m||m.slice(1,5).some(x=>String(Number(x))!==x))return null;
    const [origin,end,from,to]=m.slice(1,5).map(Number);
    if(!range(origin,end)||from<origin||from>end||(from-origin)%windowSize||to!==stopAt(from,end))return null;
    return {origin,end,from,to,prefix:m[5]};
  }
  function name({rules,origin,end,from,to}){
    const text='History '+origin+'-'+end+' '+from+'-'+to+' '+rules.slice(0,24);
    check(hash(rules)&&parse(text),changed);
    return text;
  }
  // Calculate → Replay is an independent check. Start at the true origin,
  // even when the selected receipt is the last slice of a much longer run.
  async function replay(options){
    const {slice,workbook,runner,revision,signal}=options;
    const {origin,end,from,to,prefix}=slice,field=workbook.data.recipe.name;
    const key=rules({workbook,field,from:origin,to:end});
    check(key.startsWith(prefix)&&options.from===from&&options.through===to&&options.sourceId,changed);
    let carry;
    for(let start=origin;start<=from;start+=windowSize){
      signal.throwIfAborted();
      const through=stopAt(start,end);
      const stream={origin,through:end,field,rules:key,...(carry?{carry}:{})};
      const out=await host.GatewayTableCalculations.calculate({...options,from:start,through,stream,
        point:null,resume:false,shouldPause:null});
      check(out.partial===false&&!out.restored&&out.head?.height===through&&out.revision===revision,mismatch);
      if(start===from)return out;
      ({carry}=await runner.send('carry',{revision}));
    }
    throw Error(changed);
  }
  function receipt({id,revision,values_hash,from,to,block_hash}){
    return {id,revision,values_hash,from,to,block_hash};
  }
  function confirm(item,target,source,from,to,anchor,digest){
    check(item?.state==='ready'&&!item.live&&item.id===target.id&&hash(item.revision)&&
      item.source_id===source.id&&item.source_revision===source.revision&&item.from===from&&item.to===to&&
      hash(digest)&&item.values_hash===digest&&hash(anchor)&&item.block_hash===anchor&&
      JSON.stringify(item.definition)===JSON.stringify(target.definition),mismatch);
  }
  // Open only the final page of the last completed receipt. The server
  // validated its digest against the authenticated journal on read. Check
  // that digest again over the actual response before exposing any cells.
  async function preview(item,history,request,signal){
    const saved=await request('calculations?id='+item.id+'&revision='+item.revision,signal);
    const {from,to,values_hash,block_hash,source_revision:revision}=item;
    const count=to-from+1,{field}=history;
    check(saved?.state==='ready'&&saved.id===item.id&&saved.revision===item.revision&&
      saved.source_revision===revision&&saved.source_id===item.source_id&&saved.values_hash===values_hash&&
      saved.values&&await sha(encode(JSON.stringify(saved.values)))===values_hash,mismatch);
    const {head,tables}=saved.values,b=tables?.blocks,values=b?.fields?.[field];
    check(head?.height===to&&head.block_hash===block_hash&&b?.layout==='columns'&&b.length===count&&
      Array.isArray(b.parents)&&b.parents.length===count&&Array.isArray(values)&&values.length===count,mismatch);
    const out={head,revision,history,tables:{blocks:count},partial:false};
    const runner={async send(action,args){
      const {table,offset,limit}=args;
      check(action==='page'&&args.revision===revision&&table==='blocks'&&Number.isSafeInteger(limit)&&
        limit>0&&limit<=500&&offset===count-limit,mismatch);
      const rows=values.slice(offset).map((v,i)=>{
        const p=b.parents[offset+i];
        check(p?.start===offset+i&&p.height===from+offset+i&&hash(p.block_hash),mismatch);
        if(v!==null&&typeof v==='object'){
          check(typeof v.$integer==='string'&&v.$integer.length<=1234&&/^(0|-?[1-9]\d*)$/.test(v.$integer),mismatch);
          v=BigInt(v.$integer);
        }
        check(typeof v!=='number',mismatch);
        return {height:p.height,block_hash:p.block_hash,[field]:host.GatewayExpressions.scalar(v)};
      });
      check(rows.at(-1).block_hash===block_hash,mismatch);
      return {revision,total:count,rows};
    }};
    return {runner,out};
  }
  async function run(options){
    const {workbook,field,source,from:origin,to:end,request,target,confirmed,signal,progress}=options;
    const key=rules(options),spec={rules:key,origin,end};
    const {id:sourceId,revision}=source;
    check(source.state==='ready'&&!source.live&&!source.gaps?.length&&hash(sourceId)&&hash(revision)&&
      source.from<=origin&&source.to>=end,changed);
    const base={source_id:sourceId,revision,rules:key};
    const report=(msg,through,phase)=>progress?.(msg,{through,phase});
    const current=await host.GatewayTableContinuous.verify(source,signal);
    check(!current.live&&!current.gaps?.length&&current.from===source.from&&current.to===source.to,changed);
    let {version,point}=await request('field-checkpoints',signal,{action:'read',...base});
    signal.throwIfAborted();
    const completed=[];
    let next=origin;
    async function select(from,to){
      const t=await target(from,to,spec);
      const def={format:'gateway.table-run/1',runtime:'table-scan/1',mode:'fields',
        name:name({...spec,from,to}),recipe:workbook.data};
      check(t?.definition&&JSON.stringify(t.definition)===JSON.stringify(def)&&
        t.id===await sha(encode(JSON.stringify(def))),changed);
      return t;
    }
    if(point===null)check(version==='',damaged);
    else{
      const c=point?.carry;
      check(hash(version)&&point?.format===format&&point.origin===origin&&point.end===end&&point.field===field&&
        height(point.through)&&point.through>=origin&&point.through<=end&&hash(point.block_hash)&&hash(point.previous_hash)&&
        c?.format==='gateway.table-field-carry/1'&&c.revision===revision&&c.fingerprint===workbook.data.fingerprint&&
        c.rules===key&&c.field===field&&c.origin===origin&&c.end===end&&c.through===point.through&&
        c.block_hash===point.block_hash&&c.previous_hash===point.previous_hash&&Array.isArray(point.completed)&&
        point.completed.length<=Math.ceil((end-origin+1)/windowSize),damaged);
      const {checksum,...body}=c;
      check(hash(checksum)&&await sha(encode(host.GatewayExpressions.ruleText(body)))===checksum,damaged);
      // Check the complete prefix before making its coverage visible.
      const prior=[];
      for(const r of point.completed){
        check(r?.from===next&&r.to===stopAt(next,end)&&r.to<=point.through,damaged);
        const t=await select(r.from,r.to),item=t.existing;
        confirm(item,t,source,r.from,r.to,r.block_hash,r.values_hash);
        check(r.id===item.id&&r.revision===item.revision,mismatch);
        completed.push(receipt(item));
        prior.push(item);
        next=r.to+1;
      }
      if(Object.hasOwn(c,'window')){
        check(c.window?.from===next&&c.window.to===stopAt(next,end)&&next<=point.through&&
          point.through<=c.window.to&&c.window.rows?.length===point.through-next+1,damaged);
      }else check(next===point.through+1&&completed.at(-1)?.block_hash===point.block_hash,damaged);
      for(const item of prior){
        const page=item.to===end?await preview(item,{field,origin},request,signal):{};
        signal.throwIfAborted();
        await confirmed({source,item,from:item.from,to:item.to,created:false,...page});
      }
      report('Verified the running field through block '+fmt(point.through)+'.',point.through,'resume');
    }
    async function save(image){
      signal.throwIfAborted();
      const pending={format,origin,end,field,...image,completed:completed.slice()};
      const encoded=JSON.stringify(pending);
      check(encode(encoded).length<=32*1024*1024,'This running field restart point exceeds 32 MiB.');
      const answer=await request('field-checkpoints',signal,{action:'save',...base,version,point:pending});
      signal.throwIfAborted();
      check(hash(answer?.version)&&answer.version!==version&&JSON.stringify(answer.point)===encoded,
        'Gateway could not verify the saved restart point. Reopen the running field.');
      ({version,point}=answer);
      report('Saved the running field through block '+fmt(point.through)+'.',point.through,'checkpoint');
    }
    for(let from=next;from<=end;from+=windowSize){
      signal.throwIfAborted();
      const to=stopAt(from,end),t=await select(from,to);
      signal.throwIfAborted();
      if(t.existing)confirm(t.existing,t,source,from,to,t.existing.block_hash,t.existing.values_hash);
      const runner=host.GatewayTableCalculations.createRunner();
      const stop=()=>runner.stop();
      signal.addEventListener('abort',stop,{once:true});
      try{
        let last=point?.through??origin-1,saved=last,at=performance.now();
        const stream={origin,through:end,field,rules:key,...(point?{carry:point.carry}:{})};
        const out=await host.GatewayTableCalculations.calculate({
          mode:'fields',workbook,recipe:null,from,through:to,revision,sourceId,runner,signal,stream,
          progress:msg=>report(msg,last,'calculate'),
          async onFieldBlock(through,selected,previous,size){
            check(through===last+size,mismatch);
            last=through;
            const step=saved<from?firstStep:nextStep;
            if(through===to||through-saved<step&&performance.now()-at<periodMs)return;
            const image=await runner.send('carry',{revision,partial:true});
            check(image.through===through&&image.block_hash===selected&&image.previous_hash===previous,damaged);
            await save(image);
            saved=through;at=performance.now();
          }
        });
        signal.throwIfAborted();
        check(last===to&&out.partial===false&&!out.restored&&out.revision===revision&&out.head?.height===to&&
          hash(out.head.block_hash)&&out.tables?.blocks===to-from+1,mismatch);
        const bytes=await runner.send('snapshot',{revision}),digest=await sha(bytes);
        const image=await runner.send('carry',{revision});
        check(image.through===to&&image.block_hash===out.head.block_hash&&!image.carry.window,damaged);
        // A receipt may have been committed immediately before a crash.
        // Recompute and match it exactly; never overwrite or duplicate it.
        let item=t.existing;
        if(!item){
          const header={previous:'',source_revision:revision,from,to,block_hash:image.block_hash,
            definition:t.definition,source_id:sourceId};
          const payload=new Blob([JSON.stringify(header).slice(0,-1),',"values":',bytes,'}'],{type:'application/json'});
          item=await request('calculations',signal,payload);
        }
        confirm(item,t,source,from,to,image.block_hash,digest);
        completed.push(receipt(item));
        await save(image);
        await confirmed({source,item,from,to,runner,out,created:!t.existing});
      }finally{
        signal.removeEventListener('abort',stop);
        if(!signal.aborted)stop();
      }
    }
    signal.throwIfAborted();
    check(point.through===end&&completed.at(-1)?.to===end,damaged);
    return {version,point};
  }
  host.GatewayTableFieldStream=Object.freeze({windowSize,name,parse,rules,run,replay,preview});
})(typeof window==='undefined'?globalThis:window);
