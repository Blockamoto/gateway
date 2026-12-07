'use strict';
// Keep the visual workbench on the same node worker and revisioned registry as Recipes.
window.GatewayAlchemyBridge=(()=>{
  function decode(text,status){
    try{
      return JSON.parse(text,(key,value,context)=>
        typeof value==='number'&&Number.isInteger(value)&&!Number.isSafeInteger(value)&&context?.source?context.source:value);
    }catch{
      throw Error('Gateway returned an unreadable recipe response ('+status+').');
    }
  }

  async function streamedResult(response,onProgress){
    const reader=response.body.pipeThrough(new TextDecoderStream()).getReader();
    let pending='';
    try{
      while(true){
        const {value,done}=await reader.read();
        pending+=done?'\n':value;
        let end;
        while((end=pending.indexOf('\n'))!==-1){
          const line=pending.slice(0,end);
          pending=pending.slice(end+1);
          if(!line.trim())continue;
          const frame=decode(line,response.status);
          if(frame.error)throw Error(frame.error);
          if(frame.result)return frame.result;
          if(frame.progress)onProgress(frame.progress);
        }
        if(done)throw Error('The test ended before Gateway returned the results.');
      }
    }finally{reader.cancel().catch(()=>{})}
  }

  async function request(path,body,onProgress){
    const options=body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)};
    if(onProgress&&typeof TextDecoderStream!=='undefined')options.headers.Accept='application/x-ndjson';
    const response=await fetch(path,{...options,cache:'no-store'});
    const streaming=onProgress&&response.headers?.get('content-type')?.startsWith('application/x-ndjson');
    const result=streaming?await streamedResult(response,onProgress):decode(await response.text(),response.status);
    if(!response.ok||result?.error)throw Error(result?.error||'Recipe request failed ('+response.status+').');
    return result;
  }

  async function preview({recipe,from,to=from,onProgress}){
    if(!Number.isSafeInteger(from)||from<0||!Number.isSafeInteger(to)||to<from)
      throw Error('Choose a valid block range.');
    const source=from===to?{mode:'single',height:from}:{mode:'range',start:from,end:to};
    // The node acquires and verifies missing bodies under the user's existing network policy.
    return request('/api/run',{recipe,source},onProgress);
  }

  async function page({run_id,offset}){
    if(!run_id||!Number.isSafeInteger(offset)||offset<0)throw Error('Choose a valid result page.');
    return request('/api/result/'+encodeURIComponent(run_id)+'?offset='+offset);
  }

  // The registry lists only current recipe heads. Each coverage receipt
  // proves a block was processed, including blocks with zero matching rows.
  // A filtered collection therefore cannot prove coverage of its source.
  async function savedCoverage(api,{fields,from,to=from}){
    const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
    if(!height(from)||!height(to)||to<from)throw Error('Choose a valid block range.');
    if(!Array.isArray(fields)||fields.some(f=>typeof f!=='string'||!f.trim()))throw Error('Choose valid field IDs.');
    const reports=new Map(fields.map(field=>[field,{field,spans:[],titles:new Set(),knownThrough:to}]));
    if(!reports.size)return [];
    const unavailable=()=>Array.from(reports.keys(),field=>({field,status:'unknown',ranges:[],gaps:[],sources:[]}));
    let listing;
    try{listing=await api('recipe-tracks')}catch{return unavailable()}
    if(!Array.isArray(listing?.recipes)||listing.error||typeof window.GatewayAlchemy?.parse!=='function')return unavailable();
    // Never join two revisions of the same track, even if a stale or
    // malformed registry response happens to include both.
    const heads=new Map();
    for(const entry of listing.recipes){
      if(!entry?.id)continue;
      if(!heads.has(entry.id))heads.set(entry.id,entry.revision);
      else if(heads.get(entry.id)!==entry.revision)heads.set(entry.id,null);
    }
    for(const entry of listing.recipes){
      if(entry?.kind&&entry.kind!=='alchemy')continue;
      const text=entry?.recipe;
      if(typeof text!=='string'||!text.trim())return unavailable();
      if(!/^\s*ingredient\s/m.test(text))continue;
      let bottles;
      try{({bottles}=window.GatewayAlchemy.parse(text))}catch{
        // An unsupported step may obscure another direct collection in
        // this recipe. Leave only its named ingredients unconfirmed.
        for(const [,field] of text.matchAll(/^\s*ingredient\s+(\S+)/gm)){
          const report=reports.get(field);
          if(report)report.knownThrough=from-1;
        }
        continue;
      }
      const direct=new Set();
      for(const bottle of bottles){
        const field=window.GatewayAlchemy.directField(bottle);
        if(field&&reports.has(field))direct.add(reports.get(field));
      }
      if(!direct.size)continue;
      if(!entry.id||!entry.revision||heads.get(entry.id)!==entry.revision||entry.coverage_error||
          !Array.isArray(entry.coverage)||entry.coverage.some(r=>!height(r?.start_height)||!height(r.end_height)||r.start_height>r.end_height)){
        for(const report of direct)report.knownThrough=from-1;
        continue;
      }
      // The server truncates in ascending height order. Later omissions
      // are unknown, while holes before the last returned height are real.
      let last=-1;
      for(const {start_height:start,end_height:end} of entry.coverage){
        last=Math.max(last,end);
        if(start>to||end<from)continue;
        for(const report of direct){
          report.spans.push({from:Math.max(start,from),to:Math.min(end,to)});
          report.titles.add(entry.title||entry.id);
        }
      }
      if(entry.coverage_truncated)for(const report of direct)report.knownThrough=Math.min(report.knownThrough,last);
    }
    return Array.from(reports.values(),({field,spans,titles,knownThrough})=>{
      const ranges=[],gaps=[];
      for(const span of spans.sort((a,b)=>a.from-b.from)){
        const prev=ranges.at(-1);
        if(prev&&prev.to+1>=span.from)prev.to=Math.max(prev.to,span.to);
        else ranges.push(span);
      }
      let cursor=from;
      for(const span of ranges){
        const end=Math.min(knownThrough,span.from-1);
        if(cursor<=end)gaps.push({from:cursor,to:end});
        cursor=span.to+1;
      }
      if(cursor<=knownThrough)gaps.push({from:cursor,to:knownThrough});
      // Other recipes can prove coverage even when a source failed or
      // its listing ended early. No source can prove an unknown gap.
      const tail=ranges.at(-1);
      const uncertain=knownThrough<to&&!(tail?.to===to&&tail.from<=Math.max(from,knownThrough+1));
      const status=uncertain?'unknown':!gaps.length?'complete':ranges.length?'partial':'missing';
      return {field,status,ranges,gaps,sources:[...titles]};
    });
  }

  function mount({explorer,timeline,api,navigate}){
    const root=document.createElement('section');
    root.id='workspace-alchemy-panel';
    root.dataset.pane='alchemy';
    const tab=explorer.addToolPane('alchemy','Alchemy',root,{onSelect:()=>navigate('alchemy.gateway')});
    tab.title='Alchemy';
    const listeners=new Set();
    let app,latest,visible=false;
    function update(status){
      latest=status;
      if(!visible||!listeners.size)return;
      const run=status?.run?.run;
      const recipeIDs=new Set((run?.request?.consumers||[]).filter(c=>c.recipe&&c.armed).map(c=>c.index));
      for(const item of run?.consumers||[]){
        if(!recipeIDs.has(item.index))continue;
        const activity={
          id:item.index,revision:item.recipe_revision||item.recipe_binding?.recipe_revision,
          runId:run.id,runState:run.state,state:item.state||run.state,
          from:item.from,to:item.to,height:item.height,block_hash:item.block_hash,
          addedBlocks:item.added_blocks,reusedBlocks:item.reused_blocks,
          reason:item.reason||run.reason
        };
        // A rendering error in this experimental tab must never turn a healthy status poll into an outage.
        for(const listener of listeners){
          try{listener(activity);}catch(error){console.error('Alchemy track activity',error);}
        }
      }
    }

    async function save({id,title,recipe,revision}){
      if(id&&!revision)throw Error('Load the saved recipe before updating it.');
      const body={id:id||'recipe-'+crypto.randomUUID(),title:title.trim(),recipe};
      if(id)body.previous_revision=revision;
      const {entry}=await api('recipe-tracks',body);
      await timeline.refreshRecipes();
      return entry;
    }
    const bridge={
      root,preview,page,save,
      async validateText(recipe){
        // Planning checks syntax and types without fetching or indexing a block.
        const plan=await request('/api/validate',{recipe,source:{mode:'single',height:0}});
        if(!plan.valid||plan.kind!=='alchemy')throw Error('Choose an Alchemy recipe starting with blocks.');
      },
      previewSaved:query=>request('/api/run-saved-field',query),
      coverage:query=>savedCoverage(api,query),
      list:async()=> (await api('recipe-tracks')).recipes,
      load:async id=> (await api('recipe-tracks?id='+encodeURIComponent(id))).entry,
      addTrack:entry=>timeline.addSavedRecipe(entry.id,entry.revision),
      openResults:(id,height)=>document.dispatchEvent(new CustomEvent('gateway:inspect-recipe-output',{detail:{id,height}})),
      onActivity:listener=>{listeners.add(listener);return ()=>listeners.delete(listener);},
      getHeight:()=>timeline.getPlayhead()??0
    };
    window.addEventListener('gateway:workspace-tab',event=>{
      const next=event.detail.active==='alchemy';
      if(visible===next)return;
      visible=next;
      if(visible&&!app)app=window.GatewayAlchemy.mount(bridge)||{};
      app?.setVisible?.(visible);
      if(visible)update(latest);
    });
    return {update,open:detail=>app?.open?.(detail)};
  }
  return {mount};
})();
