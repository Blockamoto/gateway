'use strict';
// A Live series has a fixed first block and exact field mask. Append checks
// the previous revision and extends that series by one local chunk. Ordinary
// long ranges and saved calculations are never targets of these writes.
(function(host){
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const hash=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
  const sameFields=(a,b)=>a.length===b.length&&a.every(key=>b.includes(key));
  const limit=64,maxBlocks=1048576,receipts=4096;
  function validate(data){
    check(data?.live===true,'Invalid Live source. Check the saved range again.');
    return host.GatewayTableSegments.validate(data);
  }
  async function catalogue(request,signal){
    try{
      const data=await request('live',signal);
      check(Array.isArray(data.sources)&&Array.isArray(data.runs),'Invalid Live catalogue.');
      const ids=new Set(data.sources.map(s=>s.id));
      check(ids.size===data.sources.length,'Duplicate Live source.');
      const sources=data.sources.map(validate).filter(s=>['resume','ready'].includes(s.state));
      const runs=data.runs.filter(r=>r?.live===true);
      return {sources,runs,ids};
    }catch{
      signal.throwIfAborted();
      return {sources:[],runs:[],ids:new Set(),
        issue:'Live data is unavailable. Check Gateway or set Out to save a fixed range.'};
    }
  }
  function matches(item,source,prefixes){
    return item.live===true&&source.live===true&&source.id===item.source_id&&
      hash(item.source_revision)&&(item.current_source_revision===source.revision||
        prefixes?.get(source.id)?.has(item.current_source_revision));
  }
  function prior(sources,fields,start,at){
    const list=sources.filter(s=>s.live&&s.from>=start&&s.from<=at&&sameFields(fields,s.fields));
    return list.find(s=>s.state==='resume'&&s.to>=at)||
      list.find(s=>s.to===at-1&&at-s.from<maxBlocks);
  }
  async function append({request,signal,anchor,source,fields,from,to,first,last}){
    const start=source?.from??from;
    check(!source||source.live&&source.state==='ready'&&source.to===from-1&&sameFields(fields,source.fields),
      'The Live series does not continue from this block. Check the range again.');
    if(source)await anchor(source.to,source.to_hash,signal);
    const end=Math.min(to,from+511,start+maxBlocks-1);
    const from_hash=source?.from_hash||await anchor(start,first,signal);
    const to_hash=await anchor(end,end===to?last:null,signal);
    const body={action:'append',from:start,from_hash,to:end,to_hash,fields,previous:source?.revision||''};
    const next=validate(await request('live',signal,body));
    check(next.state==='ready'&&(!source||next.id===source.id)&&next.revision!==body.previous&&
      next.from===start&&next.from_hash===from_hash&&next.to>=from&&next.to<=end&&
      next.segments===(source?.segments||0)+1&&sameFields(fields,next.fields),
      next.message||'The Live series changed. Recheck its saved progress.');
    await anchor(next.to,next.to_hash,signal);
    check(next.to!==end||next.to_hash===to_hash,'The selected Live end block changed.');
    return next;
  }
  host.GatewayTableTrackLive={catalogue,matches,prior,append,limit,receipts};
})(typeof window==='undefined'?globalThis:window);
