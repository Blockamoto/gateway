'use strict';
// Private companion to the native field scheduler. This is served only by
// the per-run loopback listener. The document contains no user HTML or JS.
// All formula parsing and execution goes through Table's existing engine.
(async function(){
  const fetchLocal=window.fetch.bind(window);
  const session=location.hash.slice(1);
  history.replaceState(null,'','/');
  if(!/^[a-z0-9]{48}$/i.test(session))return;
  window.fetch=(path,options={})=>{
    const url=new URL(path,location.href);
    if(url.origin!==location.origin)throw Error('Only the local Table service is available.');
    const headers=new Headers(options.headers);
    headers.set('X-Table-Session',session);
    return fetchLocal(url,{...options,headers,redirect:'error',cache:'no-store',credentials:'omit'});
  };
  const check=(ok,line)=>{if(!ok)throw Error(line);};
  const mismatch='The approved formula has changed. Reopen Table and review it.';
  const wait=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  const reason=e=>String(e?.message||e).slice(0,390);
  const query=async (path,body)=>{
    const reply=await fetch(path,body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{});
    check(reply.ok,'The application could not confirm this Table job.');
    return reply.json();
  };
  const jobs=[],children=new Map(),plans=new Map();
  let status,closed=false;
  // Only the existing worker may validate or call a user function.
  async function validate(request){
    const worker=new Worker('/shell/table-worker.js');
    try{
      return await new Promise((resolve,reject)=>{
        const timer=setTimeout(()=>reject(Error('Table formula validation timed out.')),60000);
        worker.onmessage=({data})=>{
          clearTimeout(timer);
          if(data.error)reject(Error(data.error));else resolve(data.result);
        };
        worker.onerror=()=>{clearTimeout(timer);reject(Error('Could not start the Table worker.'));};
        worker.postMessage({id:1,...request});
      });
    }finally{worker.terminate();}
  }
  const sameDefinition=(a,b)=>a?.format===b?.format&&a?.runtime===b?.runtime&&a?.expressions===b?.expressions&&
    a?.fingerprint===b?.fingerprint&&a?.collect===b?.collect&&JSON.stringify(a?.dependencies)===JSON.stringify(b?.dependencies);
  const asJS=source=>/^\s*(?:function\b|\/\*|\/\/)/.test(source);
  const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
  window.GatewayTableChildren={books:()=>Array.from(children.values())};
  async function prepare(group){
    const {spec}=group[0],data=spec.base||spec.data;
    let config,engine,fields;
    if(data.recipe.child){
      const {book}=await validate({action:'childPreview',recipe:data.recipe.child,columns,rows:[]});
      check(sameDefinition(data,book.data),mismatch);
      const name=book.data.recipe.child.name;
      check(!children.has(name)||children.get(name).data.fingerprint===data.fingerprint,mismatch);
      children.set(name,book);
      config={functions:[],external:[],formulas:[]};engine=GatewayExpressions.compile({columns,...config});
      fields=group.map(p=>GatewayChildTracks.catalogue().find(f=>f.id===p.track.id));
    }else{
      const {functions,formulas}=data.recipe;
      const js=functions.filter(asJS);
      const external=js.length?await validate({action:'validate',sources:js}):[];
      config={external,functions:functions.filter(s=>!asJS(s)),formulas};
      engine=GatewayExpressions.compile({columns,...config});
      check(engine.fingerprint===data.fingerprint,mismatch);
      fields=group.map(({track:t,spec:p})=>{
        if(p.key){
          const native=GatewayBitcoinFormulas.find(p.scope,p.key);
          check(native&&t.id===p.scope+'.'+p.key,mismatch);
          return {id:t.id,scope:p.scope,key:p.key,name:native.name,group:p.group,formula:true};
        }
        const def=engine.fields.find(f=>f.scope===p.scope&&f.name===p.name&&f.fingerprint===t.definition);
        check(def&&t.id==='custom:'+p.scope+':'+p.name.toLowerCase(),mismatch);
        return {...def,id:t.id,group:p.group,formula:true};
      });
    }
    check(fields.every(Boolean),mismatch);
    const indexes=group.flatMap(p=>p.spec.secondary.map(({name,track,enabled})=>({name,track,enabled})));
    const book={indexes};
    const workbook=()=>({columns,config,fields:engine.fields,data,graph:engine});
    const definitions=GatewayTableIndexDefinitions.create({read:()=>({engine,book}),workbook});
    workbook.secondary=()=>{
      const model=definitions.secondary();
      return {...model,definitions:model.definitions.filter(d=>indexes.some(v=>v.track===d.track))};
    };
    const item={group,busy:true,waiting:null};
    const service={
      check(r,t){
        const plan=plans.get(r.id),{track,spec:p}=plan;
        check(t.from===track.from&&t.to===track.to&&!!t.follow===track.follow&&!!t.allowPeers===track.allow_peers&&
          (t.owner||'')===(track.owner||'')&&sameDefinition(r.book?.data,p.data)&&r.primaryFingerprint===track.definition&&
          JSON.stringify(r.book.data.recipe)===JSON.stringify(p.data.recipe)&&
          JSON.stringify([...r.fields].sort())===JSON.stringify([...track.fields].sort())&&
          r.secondary.length===Number(!!track.secondary),mismatch);
      },
      // Do not ask another peer when the live archive owns a height.
      async archive(n,signal){
        while(!closed){
          signal.throwIfAborted();
          const r=status?.raw;
          if(!r||!['running','waiting','paused'].includes(r.state)||n<r.from||!r.follow&&n>r.to){
            item.waiting=null;return false;
          }
          if(n<=r.through){item.waiting=null;return true;}
          item.waiting=n;await wait(300);
        }
        throw Error('Table session closed.');
      }
    };
    const model=item.model=GatewayTableTrackJobs.create({doc:document,workbook,service});
    model.sync(fields);
    for(const {track:t} of group){
      const st=model.state(t.id);
      check(st.available,st.message||mismatch);
      model.arm(t.id,true);
      if(t.follow||t.keep)model.live(t.id,true,t.keep||0);
    }
    const t=group[0].track;
    item.tip=t.to;
    await model.tip(t.to,t.to_hash);
    item.options={allow_peers:t.allow_peers,ranges:group.map(({track:r,spec:p})=>({
      id:r.id,from:r.origin||0,from_hash:r.origin===r.from||!r.from?r.from_hash:p.originHash,
      to:r.to,to_hash:r.to_hash,cap:!r.follow,keep:r.keep||0
    }))};
    return item;
  }
  function run(item,promise){
    item.busy=true;
    Promise.resolve(promise).catch(e=>item.error=reason(e)).finally(()=>item.busy=false);
  }
  function rows(){
    return jobs.flatMap(item=>item.group.map(({track:t})=>{
      const s=item.model?.state(t.id);
      const ok=s?.state==='following'||s?.state==='ready';
      const problem=item.error||s?.secondaryIssue||(['blocked','error','stopped','unavailable'].includes(s?.state)?s.message||item.model.status().message:null);
      const state=problem?'error':item.waiting!=null?'waiting':ok&&!item.busy?(t.follow?'following':'complete'):'indexing';
      const through=s?.through??t.from-1;
      const from=t.keep?Math.max(t.from,item.tip-t.keep+1):t.from;
      return {id:t.id,through,proof:through>=from?item.model?.receiptProof(t.id,from,through):'',target:Math.max(t.to,item.tip||0),state,
        message:(problem||(item.waiting!=null?'Waiting for Raw blocks at '+item.waiting+'.':s?.message)||'Checking saved calculations…').slice(0,390)};
    }));
  }
  try{
    const request=await query('/request'),groups=new Map();
    for(const t of request.tracks){
      const spec=JSON.parse(request.books[t.id]);
      check(spec.data.fingerprint===t.formula,mismatch);
      const key=JSON.stringify([t.formula,t.origin,t.from,t.to,t.follow,t.keep,t.allow_peers]);
      if(!groups.has(key))groups.set(key,[]);
      const input={track:t,spec};
      groups.get(key).push(input);plans.set(t.id,input);
    }
    status=await query('/tick',{rows:[]});
    for(const group of groups.values()){
      try{
        const item=await prepare(group);
        jobs.push(item);
        run(item,item.model.start(item.options));
      }catch(e){jobs.push({group,error:reason(e)});}
    }
    while(!closed){
      status=await query('/tick',{rows:rows()});
      for(const item of jobs)if(!item.busy&&!item.error&&item.group[0].track.follow&&status.height>item.tip){
        item.tip=status.height;
        run(item,item.model.tip(status.height,status.hash));
      }
      await wait(500);
    }
  }catch(e){
    closed=true;
    for(const item of jobs)item.model?.destroy();
    await query('/tick',{rows:[],error:reason(e)}).catch(()=>{});
  }
})();
