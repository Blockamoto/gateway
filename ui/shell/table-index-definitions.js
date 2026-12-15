'use strict';
// Index tabs travel with the recipe. Saved rows, lookup files, permissions,
// verified coverage and the current source revision always stay on this device.
(function(host){
  const check=(test,why)=>{if(!test)throw Error(why);};
  const valid=n=>Number.isSafeInteger(n)&&n>=0;
  const rawKinds=new Set(['bitcoin','segments','live','hashes']);
  const calculated=kind=>kind==='calculation'||kind==='live-calculation';
  const key=f=>'custom:'+f.scope+':'+f.name.toLowerCase();
  const usable=s=>s?.revision&&(s.state==='ready'||s.state==='partial');
  const pin=({kind,id,revision})=>({kind,...(id?{id}:{}),revision});
  const equalPin=(a,b)=>a&&b&&a.revision===b.revision&&a.id===b.id&&a.kind===b.kind;
  const tableFor=(scope,kind)=>kind==='hashes'||calculated(kind)?scope:
    scope==='blocks'?'header':scope==='script'?'operations':scope;
  const changed='The selected field or source changed. Refresh this index tab.';
  const dataChanged='The index settings changed. Review the field and start again.';

  function clean(rows){
    check(Array.isArray(rows)&&rows.length<=256,'Use up to 256 secondary index tabs.');
    const names=new Set(['table']),tracks=new Set();
    return rows.map(entry=>{
      check(entry&&Object.keys(entry).sort().join(',')==='enabled,name,track'&&
        typeof entry.enabled==='boolean'&&typeof entry.track==='string'&&typeof entry.name==='string'&&
        entry.name===entry.name.trim()&&entry.name.length>0&&entry.name.length<=64&&
        !/[\x00-\x1f\x7f-\x9f\u2028\u2029\u202a-\u202e\u2066-\u2069]/.test(entry.name),
        'Use a plain index tab name of up to 64 characters.');
      const {name,track,enabled}=entry,folded=name.normalize('NFC').toLowerCase();
      check(!names.has(folded),'Give each tab a different name. Table is reserved.');
      check(!tracks.has(track),'There is already an index tab for that field.');
      names.add(folded);tracks.add(track);
      return {name,track,enabled};
    });
  }

  function catalogue(fields,hidden=new Set()){
    const sheet=host.GatewayBitcoinSheet,library=host.GatewayBitcoinFormulas;
    const items=[];
    for(const group of sheet.fieldGroups){
      const scope=group==='headers'?'blocks':group;
      for(const field of sheet.grids[group]){
        const track=scope+'.'+field;
        items.push({track,scope,group,field,label:sheet.display(field),historyFrom:null,hidden:hidden.has(track)});
      }
      if(group!=='headers')for(const f of fields)if(f.scope===scope&&!library.includes(f)){
        const track=key(f);
        items.push({track,scope,group,field:f.name,label:f.name,historyFrom:f.historyFrom??null,hidden:hidden.has(track)});
      }
    }
    return items;
  }
  function validate(rows,fields){
    if(!rows?.length)return;
    const tracks=new Set(catalogue(fields).map(f=>f.track));
    for(const d of rows)check(tracks.has(d.track),
      'Index tab “'+d.name+'” needs its original field. Remove the tab before removing or renaming that field.');
  }

  async function request(path,body,signal){
    signal?.throwIfAborted();
    const timeout=AbortSignal.timeout(95000);
    const options={credentials:'same-origin',cache:'no-store',signal:signal?AbortSignal.any([signal,timeout]):timeout};
    if(body)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
    const response=await host.fetch('/api/v1/table/'+path,options);
    const result=await response.json().catch(()=>null);
    signal?.throwIfAborted();
    check(response.ok&&result,result?.error||result?.message||'Could not verify the saved source. Refresh this tab.');
    return result;
  }
  const call=(data,signal)=>request('secondary',data,signal);

  function create({read,workbook,hidden,commit,reveal,verified=()=>false}){
    const listeners=new Set(),native=new Map(),auth=new WeakMap();
    const fields=()=>catalogue(read().engine.fields,hidden);
    const rows=()=>read().book.indexes||[];
    const fire=event=>{for(const fn of listeners)fn(event);};
    function subscribe(fn,signal){
      if(signal?.aborted)return;
      listeners.add(fn);
      const stop=()=>listeners.delete(fn);
      signal?.addEventListener('abort',stop,{once:true});
      return stop;
    }
    function list(){
      if(!rows().length)return [];
      const all=new Map(fields().map(f=>[f.track,f]));
      return rows().map(({name,track,enabled})=>({...all.get(track),id:track,name,automatic:enabled}));
    }
    function store(entries){
      const cleanRows=clean(entries);
      validate(cleanRows,read().engine.fields);
      commit(cleanRows);
      fire('definitions');
    }
    async function save({id,name,scope,field,track,automatic}){
      const entries=rows().slice(),i=id===undefined?entries.length:entries.findIndex(d=>d.track===id);
      check(i>=0&&fields().some(f=>f.track===track&&f.scope===scope&&f.field===field),changed);
      entries[i]={name:name.trim(),track,enabled:automatic};
      store(entries);
      return list().find(d=>d.id===track);
    }
    async function remove(id){
      check(rows().some(d=>d.track===id),changed);
      store(rows().filter(d=>d.track!==id));
    }

    // Use the same field identity and isolated formula graph as Timeline.
    // The human-readable tab title is never a key into a calculation.
    function bind(d){
      const custom=d.track.startsWith('custom:');
      const def=custom?read().engine.fields.find(f=>key(f)===d.track):host.GatewayBitcoinFormulas.find(d.scope,d.field);
      check(!custom||def,changed);
      if(!custom&&def&&!native.has(d.track))
        native.set(d.track,host.GatewayExpressions.compile({columns:workbook().columns,formulas:[def]}).fields[0]);
      const runtime=custom?def:native.get(d.track);
      const definition={name:d.name,track:d.track,enabled:d.automatic,...(runtime?{fingerprint:runtime.fingerprint}:{})};
      return {d,custom,definition,field:custom?def:{scope:d.scope,key:d.field},label:runtime?.name};
    }
    function active(id){
      definitions();
      const bound=byId.get(id);
      check(bound,changed);
      return bound;
    }
    const sameDef=(a,b)=>a.track===b.track&&a.name===b.name&&a.enabled===b.enabled&&a.fingerprint===b.fingerprint;
    function confirm(bound){
      check(sameDef(bound.definition,active(bound.d.id).definition),dataChanged);
    }
    function compatible(bound,s){
      if(calculated(s.kind))return !!bound.label;
      if(bound.custom||!rawKinds.has(s.kind))return false;
      return s.kind!=='hashes'||bound.d.scope==='blocks'&&['height','block_hash'].includes(bound.d.field);
    }
    function match(bound,receipt){
      if(!bound.label||!receipt||receipt.state!=='ready')return false;
      const jobs=host.GatewayTableTrackJobs;
      if(!bound.books){
        const full=workbook(),isolated=jobs.isolate(bound.field,full);
        // A full-book receipt is usable only when this exact field was active.
        const exact=full.fields.some(f=>f.scope===bound.d.scope&&f.name===bound.label&&
          f.fingerprint===bound.definition.fingerprint);
        bound.books=(exact?[isolated,full]:[isolated]).filter(Boolean).map(b=>[b,JSON.stringify(b.data)]);
      }
      return bound.books.some(([b,json])=>jobs.matchesRecipe(receipt,b,json)&&
        (jobs.matchesHistory?jobs.matchesHistory(receipt,b,bound.d.historyFrom):
          bound.d.historyFrom==null||receipt.from<=bound.d.historyFrom&&receipt.to>=bound.d.historyFrom));
    }
    function remember(bound,s){
      auth.set(s,{definition:bound.definition,pin:pin(s),from:s.from,to:s.to,table:s.table,field:s.field});
      return s;
    }
    function checkSource(bound,s){
      const saved=auth.get(s);
      check(saved&&equalPin(saved.pin,s)&&saved.from===s.from&&saved.to===s.to&&saved.table===s.table&&
        saved.field===s.field&&sameDef(saved.definition,bound.definition),changed);
    }

    function project(bound,s,data){
      check(data&&equalPin(data.source,s)&&data.from===s.from&&data.to===s.to&&data.fields&&
        Array.isArray(data.indexes??[]),changed);
      const {scope,field}=bound.d,table=tableFor(scope,s.kind),available=data.fields[table];
      if(!Array.isArray(available))return null;
      // Vectors reuse original position keys instead of repeating a second
      // column. Other formula names are preserved verbatim, including spaces.
      const name=calculated(s.kind)&&available.includes(bound.label)?bound.label:field;
      if(!available.includes(name))return null;
      const index=(data.indexes||[]).find(x=>x.table===table&&x.field===name)||null;
      if(index)check(index.etag&&['ready','stale','updating','damaged'].includes(index.state),changed);
      const sparse=data.field_coverage?.[table+'.'+name];
      const partial=!!sparse||s.kind!=='bitcoin'&&!!data.partial;
      const spans=sparse||(partial?data.coverage:[{from:s.from,to:s.to}]);
      check(Array.isArray(spans)&&spans.length&&spans.every((r,i)=>valid(r.from)&&valid(r.to)&&
        r.from>=s.from&&r.to<=s.to&&r.to>=r.from&&(!i||spans[i-1].to<r.from)),changed);
      return remember(bound,{...s,table,field:name,index,partial,coverage:spans,target_to:data.target_to??s.to,
        state:partial?'partial':'ready',deferred:false,verified:calculated(s.kind)&&verified(s.revision)});
    }
    async function describeOne(bound,s,signal){
      const data=await call({action:'describe',source:pin(s)},signal);
      confirm(bound);
      return project(bound,s,data);
    }
    async function receipts(kind,signal){
      const data=await request(kind==='calculation'?'calculations':'live',null,signal);
      check(Array.isArray(data.runs??[]),'Unable to read saved calculations.');
      return new Map((data.runs||[]).map(r=>[r.id,r]));
    }
    function sameRun(bound,s,r){
      return r&&r.id===s.id&&r.revision===s.revision&&r.from===s.from&&r.to===s.to&&match(bound,r);
    }
    async function describe(id,signal){
      const bound=active(id);
      const result=await call({action:'sources'},signal);
      check(Array.isArray(result.sources),'Unable to read saved sources.');
      const pending=[],notes=new Set(),runs=new Map();
      for(const s of result.sources){
        if(!compatible(bound,s))continue;
        if(!usable(s)){
          if(s.kind==='segments'&&s.state==='resume')notes.add('Recheck saved ranges in Index → Long runs.');
          else if(['unavailable','stale','damaged'].includes(s.state))
            notes.add('Some saved data needs attention in Index.');
          continue;
        }
        if(calculated(s.kind)){
          if(!runs.has(s.kind))runs.set(s.kind,await receipts(s.kind,signal));
          if(!sameRun(bound,s,runs.get(s.kind).get(s.id)))continue;
        }
        pending.push(s);
      }
      confirm(bound);
      const sources=[];
      // Keep a large Live catalogue cheap to open. Once selected, a deferred
      // range must still pass describe on its exact revision before any query.
      const lazy=pending.length>12;
      for(const s of pending){
        signal?.throwIfAborted();
        if(lazy&&calculated(s.kind)){
          sources.push(remember(bound,{...s,deferred:true}));
          continue;
        }
        try{
          const item=await describeOne(bound,s,signal);
          if(item)sources.push(item);
        }catch(e){
          signal?.throwIfAborted();confirm(bound);
          notes.add(e.message||changed);
        }
      }
      if(!sources.length&&bound.d.historyFrom!=null)
        notes.add('This field needs continuous history from '+(bound.d.historyFrom===0?'Genesis':'block '+bound.d.historyFrom)+'.');
      if(!sources.length&&notes.size)notes.add('Save '+bound.d.label+' on the Timeline, then refresh this tab.');
      return {sources,message:[...notes].join(' ')};
    }
    async function resolve(id,s,signal){
      const bound=active(id);
      checkSource(bound,s);
      if(!s.deferred)return s;
      return await describeOne(bound,s,signal)||{...s,deferred:false,state:'unavailable',
        message:'This saved range contains no rows for the selected field.'};
    }
    async function filter(id,s,query,signal){
      const bound=active(id);
      checkSource(bound,s);
      check(usable(s)&&!s.deferred&&s.table&&s.field,changed);
      const data=await call({...query,action:'filter',source:pin(s),table:s.table,field:s.field},signal);
      confirm(bound);
      check(equalPin(data.source,s)&&data.table===s.table&&data.field===s.field&&
        !!data.partial===s.partial&&data.target_to===s.target_to&&
        Array.isArray(data.coverage)&&data.coverage.length===s.coverage.length&&
        data.coverage.every((p,i)=>p.from===s.coverage[i].from&&p.to===s.coverage[i].to),changed);
      return data;
    }

    async function buildParts(bound,s,signal,progress,repair=false){
      let part=s;
      check(usable(s)&&!s.deferred&&s.table&&s.field,changed);
      check((part.index?.state==='damaged')===repair,
        'A damaged index needs confirmation. Open its tab to review and rebuild it.');
      while(part.index?.state!=='ready'){
        signal?.throwIfAborted();confirm(bound);
        const previous=part.index?.etag||'';
        if(part.index?.total_parts)progress?.('Indexed '+part.index.parts+' of '+part.index.total_parts+' parts…');
        const data=await call({action:'build',source:pin(s),table:s.table,field:s.field,previous,...(repair?{repair:true}:{})},signal);
        repair=false;
        part=project(bound,s,data);
        // Repair may reproduce the same valid manifest byte for byte.
        // Only an unfinished batch needs a new tag to prove progress.
        check(part?.index&&(part.index.state==='ready'||part.index.state==='updating'&&part.index.etag!==previous),
          'The build stopped. Refresh this tab to check the last saved part.');
      }
      confirm(bound);
      return part;
    }
    async function build(id,s,signal,progress,{repair=false}={}){
      const bound=active(id);
      checkSource(bound,s);
      const result=await buildParts(bound,s,signal,progress,repair);
      broadcast();
      return result;
    }
    async function automatic({definition,source,from,to,signal,progress,receipt}){
      const bound=active(definition.track),s={...pin(source),from,to};
      check(definition.enabled&&sameDef(definition,bound.definition)&&compatible(bound,s),dataChanged);
      if(calculated(s.kind)){
        // Timeline has a checked inventory. Reuse that immutable receipt.
        // describe and build still pin the actual revision on the server.
        // Never send the receipt or the recipe back as a storage selector.
        const saved=receipt??(await receipts(s.kind,signal)).get(s.id);
        check(sameRun(bound,s,saved),'The saved calculation uses different rules or needs more history.');
      }
      const item=await describeOne(bound,s,signal);
      check(item,'No saved column is available for '+definition.name+' in this range.');
      // Timeline publishes once after checking its final source revisions.
      return buildParts(bound,item,signal,progress);
    }
    let identity,bindings=[],byId=new Map();
    function definitions(){
      // Timeline repaints often during a save. The immutable book is replaced
      // when a field or tab changes, while visibility never changes its key.
      const {book}=read();
      if(identity!==book){
        byId=new Map(list().map(d=>[d.id,bind(d)]));
        bindings=Array.from(byId.values(),item=>Object.freeze(item.definition));
        identity=book;
      }
      return bindings;
    }
    function secondary(){
      return {definitions:definitions(),build:automatic};
    }

    // The primary commit has already succeeded. Secondary work is optional
    // and a stopped or failed build must never offer to repeat that commit.
    function onSave(){
      const requested=definitions().filter(d=>d.enabled);
      if(!requested.length)return async()=>{changedRows();return '';};
      return async(kind,row,signal,progress)=>{
        const messages=[];
        try{
          const s={kind,revision:row.revision,from:row.from,to:kind==='segments'?row.through:row.to,
            ...(row.id?{id:row.id}:{})};
          if(!s.revision||!valid(s.from)||!valid(s.to)||s.from>s.to)return '';
          const selected=requested.map(d=>[d,active(d.track)]).filter(([,b])=>compatible(b,s)&&
            (!calculated(kind)||match(b,row)));
          if(!selected.length)return '';
          const data=await call({action:'describe',source:pin(s)},signal);
          for(const [definition,bound] of selected){
            signal?.throwIfAborted();
            check(sameDef(definition,bound.definition),dataChanged);confirm(bound);
            const item=project(bound,s,data);
            if(!item||item.index?.state==='ready')continue;
            const update=txt=>progress?.(definition.name+' · '+txt);
            try{
              update('Building secondary index…');
              await buildParts(bound,item,signal,update);
            }catch(e){
              signal?.throwIfAborted();
              messages.push(definition.name+' · '+e.message);
            }
          }
        }catch(e){
          messages.push(signal?.aborted?'Secondary indexing stopped.':e.message||changed);
        }finally{changedRows();}
        return messages.length?'Primary data saved. '+messages.join(' '):'';
      };
    }
    const channel=host.BroadcastChannel&&host.document?new host.BroadcastChannel('gateway.table.secondary.v1'):null;
    if(channel)channel.onmessage=()=>fire('data');
    const broadcast=()=>channel?.postMessage('changed');
    const changedRows=()=>{fire('data');broadcast();};
    return {list,fields,save,remove,describe,resolve,filter,build,reveal,subscribe,secondary,onSave,
      installed:()=>fire('definitions'),changed:()=>fire('data'),changedRows};
  }
  host.GatewayTableIndexDefinitions={clean,validate,create};
})(typeof window==='undefined'?globalThis:window);
