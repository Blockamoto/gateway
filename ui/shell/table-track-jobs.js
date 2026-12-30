'use strict';
// Arm and Live are drafts in this tab. Only Start grants a run permission to
// retain local inputs, evaluate the selected definitions or follow later tips.
(function(host){
  const hash=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const fmt=n=>n.toLocaleString('en-US');
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const blocked=message=>Object.assign(Error(message),{gap:true});
  // Mirror tableSegmentMaxHeads and tableRunMaxFiles. Check before creating a
  // new source for a result that cannot be published. Server CAS still wins.
  const limits={sources:64,results:128};
  // Retry only independent, new finite results. Never subdivide an existing
  // receipt, a rolling window or a calculation with running state.
  async function childSlice(from,to,signal,attempt){
    while(true){
      signal.throwIfAborted();
      try{await attempt(to);return to;}
      catch(e){
        signal.throwIfAborted();
        if(!e.childCapacity)throw e;
        const at=e.childCapacity.height;
        if(at!==null&&(!height(at)||at<from||at>to))throw e;
        if(from===to||at===from)throw blocked('Block '+fmt(from)+' exceeds the child result capacity. Select fewer fields or revise the count.');
        to=at===null?from+Math.floor((to-from)/2):at-1;
      }
    }
  }
  const reason=e=>String(e?.message||e).slice(0,400);
  const historyLiveIssue='Live and rolling windows need a verified history checkpoint. Use a fixed range for this field.';
  function historyIssue(row,{from,to}){
    const start=row.historyFrom;
    if(start==null)return '';
    if(row.live)return historyLiveIssue;
    if(from!==start||to<start)return 'This field needs continuous history from '+host.GatewayExpressions.originText(start)+
      '. Start at block '+fmt(start)+' and choose an end at or after it.';
    if(to-start+1>row.historyLimit){
      if(row.streaming)return 'Choose up to 1,048,576 blocks, starting at '+fmt(start)+'.';
      const rows=host.GatewayExpressions.resultLimits.rows;
      return 'History must fit in one result of '+fmt(rows)+' rows'+(row.historyLimit<rows?' including transactions':'')+
        '. Set Through to block '+fmt(start+row.historyLimit-1)+' or earlier.'+
        (row.historyLimit<rows?' Busy blocks can fill the result sooner.':'');
    }
    return '';
  }
  const range=(a,b)=>a===b?fmt(a):fmt(a)+'–'+fmt(b);
  const intersection=(spans,other)=>spans.flatMap(a=>other.filter(b=>a.from<=b.to&&b.from<=a.to)
    .map(b=>({from:Math.max(a.from,b.from),to:Math.min(a.to,b.to)})));
  function merge(spans){
    const result=[];
    for(const {from,to} of spans.sort((a,b)=>a.from-b.from)){
      const last=result.at(-1);
      if(last&&from<=last.to+1)last.to=Math.max(to,last.to);
      else result.push({from,to});
    }
    return result;
  }
  const gaps=(spans,from,to)=>host.GatewayTableExport.coverage({spans,from,to});

  // Compile only the selected formula and its transitive dependencies. Never
  // execute a recipe read from a profile, or an unrelated field in this book.
  function isolate(field,book){
    if(field.child){
      check(field.childBook?.data.fingerprint===field.fingerprint,'The child table changed. Review it again.');
      return host.GatewayChildTracks.project(field.childBook,field.project??[field.name]);
    }
    const {columns,config,data}=book;
    const native=field.key&&host.GatewayBitcoinFormulas.find(field.scope,field.key);
    if(field.key&&!native){
      check(columns[field.scope]?.includes(field.key),'Unknown Bitcoin field.');
      return null;
    }
    const compile=host.GatewayExpressions.compile;
    const original=native?compile({columns,formulas:[native]}):(book.graph??=compile({columns,...config}));
    const target=original.fields.find(f=>f.scope===field.scope&&f.source===(native||field).source);
    check(target&&(native||target.fingerprint===field.fingerprint),'The selected field changed. Arm it again.');
    const used=new Set();
    function visit(f){
      if(!f||used.has(f))return;
      used.add(f);
      for(const child of f.children)if(child.field)
        visit(original.fields.find(k=>k.scope===child.scope&&k.name===child.field));
      if(f.scope)for(const ref of f.references)
        visit(original.fields.find(k=>k.scope===f.scope&&k.name.toLowerCase()===ref));
      for(const call of f.calls)visit(original.functions.find(k=>k.name.toUpperCase()===call));
    }
    visit(target);
    const formulas=original.fields.filter(f=>used.has(f)).map(({scope,source})=>({scope,source}));
    const helpers=original.functions.filter(f=>used.has(f));
    const external=config.external.filter(x=>helpers.some(f=>f.external&&f.source===x.source));
    const functions=helpers.filter(f=>!f.external).map(f=>f.source);
    const subset={external,functions,formulas},plan=native?original:compile({columns,...subset});
    check(plan.fields.some(f=>f.fingerprint===target.fingerprint),'Missing field dependency.');
    const recipe={name:target.name,functions:helpers.map(f=>f.source),formulas};
    const {format,runtime,expressions}=data;
    const dependencies=plan.functions.map(({name,sourceHash,fingerprint})=>({name,sourceHash,fingerprint}));
    // A dependency belongs to the executable recipe. Only the requested
    // result belongs to the collection. Bind this projection in the receipt.
    const output=plan.fields.length>1?{collect:target.fingerprint}:{};
    return {columns,config:{...subset,...output},fields:plan.fields,
      data:{format,runtime,expressions,recipe,fingerprint:plan.fingerprint,dependencies,...output}};
  }

  // Package equality is useful for selecting a receipt. Only a successful
  // replay below can grant it checked coverage in this session.
  function matchesRecipe(item,book,packageText){
    const d=item?.definition;
    return !!book?.data&&d?.mode==='fields'&&d.format==='gateway.table-run/1'&&d.runtime==='table-scan/1'&&
      d.recipe?.fingerprint===book.data.fingerprint&&JSON.stringify(d.recipe)===(packageText??JSON.stringify(book.data));
  }

  // A projected window still belongs to the original calculation. A later
  // slice is never a new starting balance. Its range, graph and name must
  // agree, then replay or journal verification must still confirm the bytes.
  function matchesHistory(item,book,origin){
    if(origin==null)return true;
    const api=host.GatewayTableFieldStream,name=item?.definition?.name;
    const part=api?.parse(name);
    if(!part)return item.from<=origin&&item.to>=origin;
    if(origin!==part.origin||item.from!==part.from||item.to!==part.to||!item.source_id||item.live||
        part.from<origin||part.to>part.end||part.end-origin>=1048576||
        (part.from-origin)%api.windowSize||part.to!==Math.min(part.end,part.from+api.windowSize-1))return false;
    const rules=api.rules({workbook:book,field:book.data.recipe.name,from:origin,to:part.end});
    return name===api.name({...part,rules});
  }
  function plan(field,book){
    if(field.coin){
      const selected=host.GatewayCoins?.track;
      check(selected?.id===field.id,'Unknown state track.');
      const fields=[...selected.fields];
      return {book:null,fields,pins:[],historyFrom:null,needs:()=>fields,coin:true};
    }
    if(field.locator){
      const selected=host.GatewayLocators?.tracks.find(t=>t.id===field.id);
      check(selected,'Unknown locator track.');
      const fields=selected.fields.slice();
      return {book:null,fields,pins:[],historyFrom:null,needs:()=>fields,locator:true};
    }
    if(field.sourceKey){
      const selected=host.GatewayTableSources.tracks.find(row=>row.id===field.id&&row.sourceKey===field.sourceKey);
      check(selected,'Unknown Bitcoin data track.');
      const fields=[...selected.fields];
      return {book:null,fields,pins:[],historyFrom:null,needs:()=>fields};
    }
    if(field.key&&host.GatewayTableSegments?.isColumn?.(field.id)){
      const fields=['header',field.id];
      const wire=!['transactions.txid','transactions.offset'].includes(field.id)&&field.scope!=='script';
      const needs=available=>{
        if(available.includes(field.id))return fields;
        if(field.id==='blocks.transaction_count'&&available.includes('block'))return ['header','block'];
        // A complete pre-existing group may already contain this value.
        // Use its checked, per-component coverage, including any holes.
        if(available.includes('transactions')){
          const old=['header','transactions'];
          if(field.scope==='inputs'||field.scope==='witnesses')old.push('inputs');
          if(field.scope==='outputs')old.push('outputs');
          if(field.scope==='witnesses')old.push('witnesses');
          if(['value_sats','script_pubkey','script_sig'].includes(field.key))old.push(field.key);
          if(field.scope==='script')old.push('operations','inputs','outputs','script_sig','script_pubkey','witnesses');
          return old;
        }
        return fields;
      };
      // ID and Offset have Table formulas, even though the parser can
      // supply the same columns directly. Preserve the recipe fingerprint
      // so the user's explicitly selected lookup still binds to this track.
      const formula=host.GatewayBitcoinFormulas.find(field.scope,field.key);
      const primaryFingerprint=formula?host.GatewayExpressions.compile({columns:book.columns,formulas:[formula]}).fields[0].fingerprint:undefined;
      return {book:null,fields,pins:[],historyFrom:null,needs,wire,column:true,primaryFingerprint};
    }
    const isolated=isolate(field,book);
    const refs=isolated?.fields||[{scope:field.scope,references:[field.key]}];
    const pins=[];
    for(const f of refs)for(const ref of f.references){
      if(!ref.startsWith('block.'))continue;
      const match=host.GatewayBitcoinFormulas.fixed.exec(ref);
      check(match,'Invalid fixed reference.');
      const [,at,tx,kind,,key]=match;
      pins.push({at,scope:kind?kind+'s':tx!=null?'transactions':'blocks',references:[key]});
    }
    // Script is one logical track across all three origins. A source with
    // only input operations cannot claim the output or witness instructions.
    const scripts=field.scope==='script'?['inputs','outputs','script_sig','script_pubkey','witnesses']:[];
    const needs=(fields,defs)=>host.GatewayTableCalculations.requirements('fields',{fields:defs},fields);
    const fields=[...new Set([...needs(scripts,[...refs,...pins]),...scripts])];
    for(const pin of pins)pin.needs=available=>needs(available,[pin]);
    const historyFrom=host.GatewayExpressions.historyFrom(refs);
    const primary=isolated?.fields.find(f=>f.scope===field.scope&&f.name===isolated.data.recipe.name);
    // A transaction formula emits at least one extra row per block. Dense
    // blocks or large values can reach the worker's budget sooner.
    const perBlock=refs.some(f=>f.scope==='transactions')?2:1;
    const streaming=!!host.GatewayTableFieldStream&&historyFrom!=null&&primary?.scope==='blocks';
    return {book:isolated,streaming,packageText:isolated&&JSON.stringify(isolated.data),fields,pins,historyFrom,
      primaryFingerprint:field.child?field.fingerprint:primary?.fingerprint,
      historyLimit:historyFrom==null?null:streaming?1048576:Math.floor(host.GatewayExpressions.resultLimits.rows/perBlock),
      needs:available=>[...needs(available,refs),...scripts]};
  }

  // Persist only a checked header anchor for ordinary formulas. Inputs are
  // read from pinned columns or transiently from Bitcoin. A running checkpoint
  // or a fixed-height reference has a stronger, explicit replay contract.
  const lean=r=>!!host.GatewayTableInputs&&!!r?.book&&r.historyFrom==null&&!r.pins?.length&&r.fields.length>1;
  const savedInputs=r=>lean(r)?['header']:r.fields;

  // A short snapshot can contain different holes in each field group.
  // A long run exposes its checked prefix, but calculations need a complete run.
  function supports(row,source){
    // Expiring coverage must never substitute for data requested permanently.
    // At rest, show this track's own retained windows alongside fixed history.
    if(row.owner!==undefined&&(source.owner||null)!==row.owner)return false;
    if(source.owner&&!(row.wire&&source.fields.includes('block')&&source.fields.includes(row.id))&&(!row.windowTag||!source.owner.startsWith(row.windowTag)))return false;
    if(lean(row)&&source.id&&source.fields.length===1&&source.fields[0]==='header')return true;
    return row.needs(source.fields).every(k=>source.fields.includes(k));
  }
  function spans(row,source){
    if(source.id){
      if(row.book&&source.state!=='ready'||source.verified_through<source.from||
          !supports(row,source))return [];
      return [{from:source.from,to:source.verified_through}];
    }
    let covered=[{from:source.from,to:source.to}];
    for(const key of row.needs(source.fields)){
      if(!source.fields.includes(key))return [];
      const data=source.field_coverage?.[key]??(key==='header'?[source]:source.coverage);
      covered=intersection(covered,data);
    }
    return covered;
  }

  function create({doc,workbook,change=()=>{},refresh:published=()=>{},service=null}){
    const win=doc.defaultView,rows=new Map(),verified=new Map();
    const tail=host.GatewayTableTrackLive;
    let liveData,ordinaryCount=0;
    let sources=[],runs=[],heads=new Set(),reader,job,tipNow,dead=false;
    // Native Header columns are views over the verified file, independent
    // of armed fields, the browser lifecycle and manual saved calculations.
    let headerRange=[],headerAnchor='',headerMode='',headerPolicy,saveHeaders,headerPending=false;
    const headerColumn=r=>r.group==='headers'&&r.scope==='blocks'&&r.key&&r.id==='blocks.'+r.key;
    let report={state:'idle',message:'',from:null,to:null};
    const all=()=>[...rows.values()];
    const watching=()=>all().filter(r=>r.watch);
    const caughtUp=r=>!!r.watch&&(!tipNow||r.to>=tipNow.height);
    const enabled=()=>all().filter(r=>r.armed);
    const notify=()=>{if(!dead)change();};
    const say=(state,message)=>{report={...report,state,message};notify();};
    const active=r=>job?.selected.has(r)===true;
    const secondary=()=>workbook.secondary?.();
    function lookups(r,model){
      if(!r.needs||r.sourceKey||r.book&&!r.primaryFingerprint)return [];
      return (model?.definitions||[]).filter(d=>d.enabled===true&&d.track===r.id&&
        (d.fingerprint??null)===(r.primaryFingerprint??null)).map(d=>({...d}));
    }
    const changedLookup='The index selection changed. Review the field before starting again.';
    function interrupt(r,message){
      cancel(r);r.state='stopped';r.message=message;
      if(job)job.interrupted=r;
      report={...report,state:'stopped',message};
    }
    function updateLookups(r,model){
      const next=lookups(r,model),token=JSON.stringify(next);
      if(r.secondaryToken===token)return;
      if(active(r)||r.watch)interrupt(r,changedLookup);
      else if(r.state==='ready'||r.secondaryIssue){
        r.state=r.armed?'armed':'idle';r.message='';
        if(!job&&!watching().length)report={...report,state:'idle',message:''};
      }
      r.secondary=next;r.secondaryToken=token;r.secondaryIssue='';r.secondaryCheck=null;
      if(r.headerIdentity&&!next.length&&r.armed)setArm(r.id,false);
    }
    function sync(fields){
      const ids=new Set(),model=secondary();
      let book;
      for(const field of fields){
        const {id,scope,key,source,fingerprint}=field;
        if(ids.has(id))continue;
        ids.add(id);
        const signature=JSON.stringify([scope,key,source,fingerprint,!!field.headerIdentity]);
        const prior=rows.get(id);
        if(prior?.signature===signature){prior.group=field.group;updateLookups(prior,model);continue;}
        if(prior)remove(prior);
        const row={...field,signature,armed:false,live:false,keep:0,state:'idle',message:'',fields:[]};
        try{
          Object.assign(row,plan(field,book??={...workbook()}));
          row.windowTag=tail?.ownerTag(row);
        }
        catch(e){row.state='unavailable';row.message=reason(e);}
        updateLookups(row,model);
        rows.set(id,row);
      }
      for(const r of rows.values())if(!ids.has(r.id))remove(r);
      if(rawPolicy)setArm('source.block',rawPolicy.armed);
      if(remote)syncRemote(remote);
    }
    function remove(r){
      if(active(r)||r.watch)interrupt(r,'Field changed. Arm it again.');
      rows.delete(r.id);
    }
    function cancel(r){
      r.watch=null;
      if(!active(r))return;
      // A projected result is one immutable receipt. If a member leaves
      // while the shared pass is running, a sibling must not submit the old
      // column set. Other fields outside that receipt can still finish.
      for(const member of r.projection||[r]){
        if(!active(member))continue;
        member.watch=null;
        job.selected.delete(member);
        job.live.delete(member);
        if(job.current===member)job.task?.abort();
        if(member!==r){
          const message='Child table fields changed. Review the remaining columns and start again.';
          member.state='stopped';member.message=message;job.interrupted=member;
          report={...report,state:'stopped',message};
        }
      }
      if(!job.selected.size)job.ctrl.abort();
    }
    // Drafts are local. Admitted field selections and their controls belong
    // to Gateway; attaching a second view never admits or restarts a job.
    let rawPolicy,saveRaw,rawPending=false,remote,remotePending=false,remoteError='',rawCurrent,rawSummary;
    const managed=()=>!!remote?.id&&['indexing','waiting','following','paused'].includes(remote.state);
    const pendingRows=()=>enabled().filter(r=>!r.nativeRun&&!r.remote);
    const eligible=r=>!!remote&&(!r.book||remote.engine&&!!r.primaryFingerprint)&&!!r.needs;
    function syncRemote(view,admitted){
      if(!view||!Number.isSafeInteger(view.sequence)||typeof view.id!=='string')return;
      // The transport invalidates stale reads on each control. The sequence
      // can restart at one while a browser remains open across a relaunch.
      const previous=remote;
      remote=view;
      const owned=managed();
      const tasks=new Map((view.tracks||[]).map(t=>[t.id,t]));
      let changed=false;
      for(const r of rows.values()){
        const t=tasks.get(r.id);
        if(t?.formula&&t.definition===r.primaryFingerprint&&t.proof&&r.replay?.proof!==t.proof){
          r.replay={proof:t.proof,from:t.first,to:t.through};
          r.cache=null;changed=true;
        }
        if(!t||!owned||t.state==='error'||t.state==='complete'){
          if(r.remote||(t&&admitted?.has(r))){
            r.remote=null;
            r.state=t?.state==='complete'?'ready':t?.state==='error'||view.state==='error'?'error':'stopped';
            r.message=view.message||t?.message||'';changed=true;
          }
          continue;
        }
        if(!r.needs||!!r.book!==!!t.formula||r.book&&r.primaryFingerprint!==t.definition||
            !r.child&&(r.fields.length!==t.fields?.filter(k=>k!=='expanded').length||!r.fields.every(k=>t.fields.includes(k))))continue;
        if(r.remote?.through!==t.through||r.remote?.state!==t.state)changed=true;
        Object.assign(r,{remote:t,armed:true,live:t.follow||!!t.keep,keep:t.keep||0,
          from:t.first,to:t.target,owner:t.owner||null,allowPeers:t.allow_peers,cap:!t.follow,
          state:view.state==='paused'?'paused':t.state,message:view.state==='paused'?view.message:t.message});
      }
      // The Transactions rows can already be complete while Chain State
      // catches up. Handle a terminal reply even if it arrived during
      // admission or if only the overall run changed on the next poll.
      const switched=previous&&previous.id!==view.id;
      const ended=previous?.id&&!job&&(switched||previous.state!==view.state||changed);
      const finished=!owned&&(!!admitted||ended);
      if(finished)report={...report,state:view.state==='complete'?'ready':view.state,message:view.message||'Field indexing finished.'};
      if(!dead&&(finished||(!job&&(switched||changed))))void refresh();
    }
    function remoteInfo(){
      const tracked=remote.tracks||[],paused=remote.state==='paused';
      const active=tracked.filter(t=>!['complete','error'].includes(t.state));
      const next=active.filter(t=>t.state!=='following').sort((a,b)=>a.through-b.through)[0]||active[0];
      const name=rows.get(next?.id)?.name||next?.id||'Table';
      const count=active.filter(t=>t.state==='following').length;
      const position=next?.through>=next?.first?' through '+fmt(next.through):' from '+fmt(next?.first||0);
      const checking=/^(Rechecking|Checking saved)/.test(next?.message||'');
      const line=checking?name+' · '+next.message:next?.state==='following'?name+' following'+position:name+position;
      const raw=rawCurrent?.id&&rawCurrent.state==='waiting'&&rawCurrent.message?rawCurrent.message:
        rawCurrent?.id&&['running','waiting','paused'].includes(rawCurrent.state)?
        'Blocks '+rawCurrent.state+(rawCurrent.through>=rawCurrent.from?' through '+fmt(rawCurrent.through):''):'';
      return {managed:true,paused,admitting:remotePending,canAdd:!remotePending&&!paused&&pendingRows().length>0,
        state:remoteError?'error':remote.state,checking,busy:!paused&&remote.state!=='following',following:remote.state==='following',
        through:next?.through,completed:next?Math.max(0,next.through-next.first+1):0,total:next?next.target-next.first+1:0,
        message:[remoteError,raw,remote.message,line,count>0&&active.length>1?count+' following':'','Gateway continues with the browser closed.'].filter(Boolean).join(' · ')};
    }
    function rawTrack(policy,save,run,view){
      if(rawPending||remotePending||typeof policy?.armed!=='boolean')return;
      rawCurrent=run;
      rawPolicy=policy;saveRaw=save;
      setArm('source.block',policy.armed);
      const r=rows.get('source.block');
      if(r&&!policy.armed)r.nativeRun=null;
      if(r&&policy.armed&&!active(r)&&!r.watch){
        if(run&&['running','waiting','paused'].includes(run.state)){
          Object.assign(r,{from:run.from,to:run.follow?Math.max(run.to,run.checked_tip||0):run.to,owner:null,live:run.follow,keep:0,
            state:run.state==='running'?'indexing':run.state,message:run.message||'',nativeRun:run.id});
        }else if(r.nativeRun){
          r.state=run?.state==='complete'?'ready':run?.state==='error'?'error':'stopped';
          r.message=run?.message||'';r.nativeRun=null;
        }
        // The raw-only worker outlives startRaw. Update the summary it
        // created, without overwriting a later run or another track's error.
        if(rawSummary?.report===report&&rawSummary.id===run?.id){
          report.state=r.state;report.message=r.message;
        }
        if(!r.nativeRun||rawSummary?.report!==report)rawSummary=null;
      }
      syncRemote(view);
      inheritLive();
      notify();
    }
    async function remoteRequest(body,admitted){
      if(remotePending)return;
      remotePending=true;remoteError='';notify();
      let reply;
      try{
        reply=await send('field-run',AbortSignal.timeout(95000),{...body,previous:remote.id});
        check(reply?.field_run?.id,'Check the active Table run before retrying.');
        syncRemote(reply.field_run,admitted);
        if(reply.raw_run?.id){
          rawCurrent=reply.raw_run;
          if(['running','waiting','paused'].includes(rawCurrent.state)&&rows.has('source.block'))
            rows.get('source.block').nativeRun=rawCurrent.id;
        }
      }catch(e){
        remoteError=reason(e);
        say('error',remoteError);
      }finally{
        remotePending=false;
        if(win.CustomEvent)doc.dispatchEvent(new win.CustomEvent('gateway:raw-run',{detail:reply?.raw_run?.id?reply.raw_run:null}));
        notify();
      }
    }
    function control(action,withRaw=true,track){
      if(!managed()||remotePending)return;
      const raw_id=withRaw&&['running','waiting','paused'].includes(rawCurrent?.state)&&
        (action==='cancel'||action==='pause'&&rawCurrent.state!=='paused'||action==='resume'&&rawCurrent.state==='paused')?rawCurrent.id:undefined;
      return remoteRequest({action,raw_id,track});
    }
    async function startManaged(selected){
      const tracks=[],books={};
      let raw;
      for(const [r,t] of selected){
        const item={from:t.from,to:t.to,from_hash:t.first,to_hash:t.last,follow:t.follow,allow_peers:t.allowPeers};
        if(r.id==='source.block'&&!t.keep)raw={...item,local_only:!t.allowPeers,epoch:rawPolicy.epoch};
        else{
          if(r.book){
            Object.assign(item,{origin:t.origin,formula:r.book.data.fingerprint,definition:r.primaryFingerprint});
            books[r.id]=JSON.stringify({data:r.book.data,base:r.childBook?.data,scope:r.scope,key:r.key,
              name:r.name,group:r.group,secondary:r.secondary,originHash:t.originHash});
          }
          if(r.coin)Object.assign(item,t.coins);
          const fields=r.fields;
          tracks.push({...item,id:r.id,fields,keep:t.keep,owner:t.owner||undefined,secondary:r.secondary.length>0});
        }
      }
      await remoteRequest({action:'start',tracks,books,raw,raw_id:!raw&&rows.get('source.block')?.nativeRun||undefined},selected);
    }
    async function changeRaw(armed){
      if(rawPending||rawPolicy.locked)return say('error','Stop or finish the current run before changing Blocks.');
      rawPending=true;notify();
      try{
        const policy=await saveRaw({armed,epoch:rawPolicy.epoch});
        if(typeof policy?.armed!=='boolean')throw Error('Blocks selection could not be confirmed.');
        rawPolicy=policy;
        setArm('source.block',policy.armed);
      }catch(e){say('error','Blocks: '+reason(e));}
      finally{rawPending=false;notify();}
    }
    function arm(id,on){
      if(rows.get(id)?.remote||remotePending)return;
      if(id==='source.block'&&rawPolicy&&rows.get(id)?.armed!==!!on)return changeRaw(!!on);
      setArm(id,on);
    }
    // A child expansion has its own processing cursor, but it follows the
    // parent's retention policy. Never rewrite an admitted job from a poll.
    function inheritLive(){
      const parent=rows.get('source.block');
      if(!parent?.armed)return;
      for(const child of rows.values()){
        if(child===parent||child.locator||child.coin||child.headerIdentity||child.group==='headers'||!child.armed||
           child.historyFrom!=null||child.remote||active(child)||child.watch)continue;
        if(child.live!==parent.live||child.keep!==parent.keep){
          child.live=parent.live;child.keep=parent.keep;child.cache=null;
        }
      }
    }
    function setArm(id,on){
      const r=rows.get(id);
      if(!r||!r.needs||r.armed===!!on||on&&r.headerIdentity&&!r.secondary.length)return;
      r.armed=!!on;
      if(!on){r.live=false;r.keep=0;cancel(r);r.owner=undefined;r.cache=null;r.secondaryCheck=null;r.secondaryIssue='';}
      inheritLive();
      r.state=on?'armed':'idle';r.message='';
      if(!watching().length&&report.state==='following')say('stopped','Following stopped. Saved fields are unchanged.');
      else notify();
    }
    function live(id,on,keep=0){
      const r=rows.get(id);
      if(r?.remote||remotePending)return;
      if(id==='source.block'&&(rawPending||r?.nativeRun))return say('error','Stop Raw Blocks before changing Live.');
      if(!r?.armed||r.live===!!on&&(!on||r.keep===keep))return;
      if(on){
        check(r.historyFrom==null,historyLiveIssue);
        check(!active(r)&&!r.watch,'Stop this track before changing how much it keeps.');
        check(keep===0||tail?.keepValid(keep),'Keep all or enter a positive whole number of recent blocks.');
      }
      r.live=!!on;r.keep=on&&!r.coin?keep:0;
      inheritLive();
      if(!on){
        r.watch=null;
        if((job?.following||r.owner)&&active(r))cancel(r);
        else if(active(r))job.selected.get(r).follow=false;
        if(r.state==='following'||job?.following&&r.state==='indexing')r.state='ready';
        if(r.owner&&r.state==='indexing')r.state='stopped';
        r.message='';
      }
      if(!watching().length&&report.state==='following')say('stopped','Following stopped. Saved fields are unchanged.');
      else notify();
    }

    const bound=(item,source)=>source.live?tail.matches(item,source,job?.prefixes):
      !item.live&&source.id===item.source_id&&source.revision===item.source_revision;
    const identity=item=>(item.live?'live/':'saved/')+item.id;
    const sameCalculation=(item,r)=>(r.child?host.GatewayChildTracks.matches(item,r):matchesRecipe(item,r.book,r.packageText))&&
      matchesHistory(item,r.book,r.historyFrom);
    function savedRuns(r){
      return runs.filter(item=>item?.state==='ready'&&sameCalculation(item,r)&&
        height(item.from)&&height(item.to)&&item.to>=item.from&&hash(item.id)&&hash(item.revision)&&
        hash(item.values_hash)&&hash(item.block_hash)&&sources.some(s=>bound(item,s)&&
          spans(r,s).some(p=>p.from<=item.from&&p.to>=item.to)));
    }
    // Most updates are progress messages. A repaint does not require a fresh
    // pass over every declaration and coverage interval in the catalogue.
    const proofFor=items=>items.length?host.GatewayExpressions.packageDigest(
      items.map(item=>identity(item)+':'+item.revision).sort()):'';
    function receiptProof(id,from,to){
      const r=rows.get(id);
      if(!r?.book)return '';
      const items=inventory(r).items.filter(item=>item.to>=from&&item.from<=to);
      return items.every(item=>verified.get(identity(item))===item.revision)?proofFor(items):'';
    }
    const locatorReports=new Map();
    function inventory(r){
      if(r.locator||r.coin){
        const info=locatorReports.get(r.id);
        const saved=info?.coverage||[],checked=r.coin?saved:r.owner?info?.windows?.[r.owner]||[]:r.armed?info?.permanent||[]:saved;
        return {saved,checked,retained:checked,reused:[],items:[],from:checked[0]?.from,to:checked.at(-1)?.to};
      }
      if(r.cache?.sources===sources&&r.cache.runs===runs)return r.cache;
      const matched=!r.needs?[]:r.book?savedRuns(r):sources.filter(s=>supports(r,s));
      const saved=merge(r.book?matched:matched.flatMap(s=>spans(r,s)));
      if(r.book&&r.replay){
        const candidates=matched.filter(item=>item.to>=r.replay.from&&item.from<=r.replay.to);
        if(proofFor(candidates)===r.replay.proof)
          for(const item of candidates)verified.set(identity(item),item.revision);
      }
      const replayed=r.book?matched.filter(item=>verified.get(identity(item))===item.revision):matched;
      const checked=r.book?merge(replayed):saved;
      // Re-arming an extracted formula must not silently fetch its discarded
      // inputs. A pinned, intact result can be reused, but it cannot establish
      // that the calculation has been independently replayed in this session.
      let items=replayed;
      if(lean(r)&&matched.length!==replayed.length){
        const anchors=new Set(sources.filter(s=>s.id&&!s.live&&s.state==='ready'&&
          s.fields.length===1&&s.fields[0]==='header').map(s=>s.id+'/'+s.revision));
        items=matched.filter(item=>verified.get(identity(item))===item.revision||
          !item.live&&anchors.has(item.source_id+'/'+item.source_revision));
      }
      const reused=items.length===replayed.length?[]:merge(items.filter(item=>verified.get(identity(item))!==item.revision));
      const retained=reused.length?merge(items):checked;
      const extent=merge(matched);
      // A covering source can satisfy a read without being an extraction.
      // In particular, retaining full blocks must not create a TX count row.
      const extracted=r.book?matched.length>0:!!r.column&&matched.some(s=>s.fields.includes(r.id));
      return r.cache={sources,runs,saved,checked,retained,reused,items,extracted,from:extent[0]?.from,to:extent.at(-1)?.to};
    }
    function hasWork(id){
      const r=rows.get(id);
      return !!r&&!!(r.armed||r.live||r.remote||r.nativeRun||r.watch||active(r)||r.secondary.length||
        (r.column||r.book)&&inventory(r).extracted);
    }
    let nativeBodies=[],localFiles=[],planCache;
    function availableBlocks(ranges){
      localFiles=merge([...ranges]);
    }
    // A source hint allows a local attempt, never advances checked coverage.
    // Independent columns must still match at the height and row boundaries.
    function availableRanges(){
      if(planCache?.sources===sources&&planCache.files===localFiles)return planCache.ranges;
      const columns=new Map(),spans=[];
      for(const s of sources){
        const end=s.id?s.verified_through:s.to;
        if(!height(s.from)||!height(end)||end<s.from)continue;
        for(const key of s.fields){
          const portions=s.field_coverage?.[key]||[{from:s.from,to:end}];
          if(key==='block')spans.push(...portions);
          else if(key.includes('.'))columns.set(key,[...(columns.get(key)||[]),...portions]);
        }
      }
      const required=['transactions.version','transactions.locktime','inputs.prev_txid','inputs.prev_vout',
        'inputs.sequence','inputs.script_sig','outputs.value_sats','outputs.script_pubkey','witnesses.data'];
      let all=null;
      for(const key of required){
        const next=merge(columns.get(key)||[]);
        if(all==null)all=next;
        else{
          const both=[];
          for(let i=0,j=0;i<all.length&&j<next.length;){
            const a=all[i],b=next[j],from=Math.max(a.from,b.from),to=Math.min(a.to,b.to);
            if(from<=to)both.push({from,to});
            if(a.to<=b.to)i++;else j++;
          }
          all=both;
        }
        if(!all.length)break;
      }
      const ranges=merge([...localFiles,...spans,...(all||[])]);
      planCache={sources,files:localFiles,ranges};
      return ranges;
    }
    function dependencies(row){
      const h=host.GatewayTableInputs;
      if(!lean(row)||!row.book.config?.collect)return;
      return h.dependencies(row.book,selected=>runs.filter(item=>item?.state==='ready'&&
        matchesRecipe(item,selected)&&sources.some(s=>!s.owner&&bound(item,s)&&s.from<=item.from&&s.verified_through>=item.to)));
    }
    function localInputs(id){
      const row=rows.get(id);
      if(!lean(row))return [];
      const api=host.GatewayTableInputs;
      const native=api.planner(row.book,row.fields,sources).ranges(),deps=dependencies(row);
      if(!deps)return native;
      return merge([...native,...(deps.only?deps.ranges:intersection(deps.ranges,api.planner(deps.locals,row.fields,sources).ranges()))]);
    }
    function storedRaw(ranges){
      nativeBodies=merge([...ranges]);
    }
    const directHeader=r=>headerColumn(r)&&!r.secondary.length&&!r.owner;
    const coverage=r=>{
      if(directHeader(r))return headerRange;
      const retained=inventory(r).retained;
      if(r.id==='source.block'&&!r.owner)return merge([...retained,...nativeBodies]);
      if(r.id==='blocks.transaction_count'){
        const parent=rows.get('source.block');
        return merge([...retained,...nativeBodies,...(parent?inventory(parent).checked:[])]);
      }
      return retained;
    };
    function state(id){
      const r=rows.get(id);
      // The overview can inspect the derived sheet without creating a
      // Timeline row, an Arm state or an independent indexing request.
      if(!r&&id===host.GatewayCoins?.track.id){
        const info=locatorReports.get(id);
        return {id,locatorInfo:info,coverage:info?.coverage||[],state:info?.state||'unknown',
          available:!!info,armed:false,live:false,following:false,busy:false,completed:0,total:0};
      }
      if(!r)return {id,armed:false,live:false,following:false,busy:false,available:false,state:'unavailable',
        from:null,to:null,cap:false,completed:0,total:0,
        message:'This field is no longer available.',through:null,fields:[],coverage:[],gaps:[],saved:[]};
      const native=headerColumn(r),info=native?null:inventory(r),checked=native?headerRange:coverage(r),saved=native?[]:info.saved;
      const from=r.from??(native?checked[0]?.from:info.from),to=r.to??(native?checked[0]?.to:info.to);
      const missing=height(from)&&height(to)?gaps(checked,from,to):[];
      const through=missing.length?missing[0].from-1:to;
      const total=r.from==null?0:r.to-r.from+1;
      return {id,managed:!!(r.remote||r.nativeRun),background:eligible(r),armLocked:!!r.remote||id==='source.block'&&(rawPending||rawPolicy?.locked),liveLocked:!!(r.nativeRun||r.remote),armed:r.armed,live:r.live,keep:r.keep,historyFrom:r.historyFrom??null,historyLimit:r.historyLimit??null,streaming:!!r.streaming,
        coin:!!r.coin,locator:!!r.locator,locatorInfo:locatorReports.get(r.id),column:!!r.column,wire:!!r.wire,retained:info?.retained||[],reused:info?.reused||[],verifiedCoverage:info?.reused.length?info.checked:checked,secondary:r.secondary.map(d=>d.name),secondaryToken:r.secondaryToken,secondaryIssue:r.secondaryIssue,
        header:r.group==='headers',fixedInputs:!!r.pins?.length,following:r.state==='following'||caughtUp(r)&&!active(r),busy:active(r)||!!r.remote&&r.state==='indexing',available:!!r.needs,
        from:r.from??null,to:r.to??null,cap:!!r.cap,allowPeers:!!r.allowPeers,total,
        completed:total?total-missing.reduce((n,s)=>n+s.to-s.from+1,0):0,
        state:r.state,message:r.message,fields:r.fields.slice(),coverage:checked,saved,gaps:missing,
        through:height(through)&&through>=from?through:null};
    }
    function status(){
      const armed=enabled(),progress=armed.filter(r=>r.from!=null).map(r=>state(r.id));
      const shared=progress.length&&progress.every(s=>s.from===progress[0].from&&s.to===progress[0].to&&s.through!=null);
      const pending=watching().some(r=>!caughtUp(r));
      return {...report,scan:job?.scan??null,busy:!!job||pending,following:!job&&(watching().some(caughtUp)),armed:armed.length,
        secondaryIssue:armed.some(r=>!!r.secondaryIssue),
        remainingSources:limits.sources-heads.size,remainingResults:limits.results-ordinaryCount,
        liveIssue:liveData?.issue,remainingLiveSources:liveData&&!liveData.issue?tail.limit-liveData.ids.size:null,
        remainingLiveResults:liveData&&!liveData.issue?tail.receipts-(runs.length-ordinaryCount):null,
        completed:progress.reduce((n,s)=>n+s.completed,0),total:progress.reduce((n,s)=>n+s.total,0),
        live:armed.filter(r=>r.live).length,through:shared?Math.min(...progress.map(s=>s.through)):null,
        canAdd:!job&&!remotePending&&pendingRows().length>0,
        ...(managed()&&!job&&!watching().length?remoteInfo():{}),admitting:remotePending};
    }

    // Keep all Raw owns peer acquisition only within its reviewed interval.
    // Other fields may read those blocks locally even if Raw hit a gap.
    function rawBounds(){
      return job.raw&&job.selected.has(job.raw)?job.selected.get(job.raw):null;
    }
    function cursorEnd(from){
      const raw=rawBounds();
      const limit=raw&&from<=raw.to?(from<raw.from?raw.from-1:raw.to):Infinity;
      return Math.min(job.roundEnd,limit);
    }
    function permitted(cursor){
      const raw=rawBounds();
      return !raw||cursor<raw.from||cursor>raw.to;
    }
    async function request(path,signal,body){
      // Independent fields can share the same inputs. A rejected or lost
      // append must not be retried by another field in this Start.
      if(!body||body instanceof Blob)return send(path,signal,body);
      // Permission is scoped to this reviewed run. Creation, lookups and
      // cold checks remain local even when a later append can use peers.
      const acquisition=path==='segments'&&body.action==='advance'||path==='live'&&body.action==='append';
      const archive=acquisition&&!lean(job.current)&&service&&await service.archive(job.cursor,signal);
      if(acquisition&&!archive&&job.current?.allowPeers&&permitted(job.cursor)&&savedInputs(job.current).some(k=>k!=='header'))
        body={...body,allow_peers:true};
      const signature={...body,fields:body.fields?.slice().sort()};
      // Two arms may request the same Live series with different ends. An
      // ambiguous commit blocks that previous revision at every end height.
      if(path==='live'&&body.action==='append'){delete signature.to;delete signature.to_hash;}
      // The rule digest, source and previous version identify this save.
      // Avoid holding a second serialized copy of a multi-megabyte checkpoint.
      if(path==='field-checkpoints')delete signature.point;
      // A new cache ID cannot turn an uncertain commit into a safe retry.
      if(acquisition)delete signature.max_blocks;
      const key=path+JSON.stringify(signature);
      if(acquisition&&body.allow_peers&&job.sharing&&job.share&&
          job.cursor>=job.share.share_from&&job.cursor<=job.share.share_to){
        body={...body,...job.share};
        job.usedShare=true;
      }
      const failed=job.failed;
      if(failed.has(key))throw failed.get(key);
      try{return await send(path,signal,body);}
      catch(e){failed.set(key,e);throw e;}
    }
    let lastAppend=-Infinity;
    async function send(path,signal,body){
      signal.throwIfAborted();
      const options={cache:'no-store',credentials:'same-origin',signal:path==='raw-track/retain'&&body?.allow_peers?signal:AbortSignal.any([signal,AbortSignal.timeout(95000)])};
      if(body){
        // A commit may already be durable when Stop is pressed. Let this
        // response settle, then re-read the catalogue. Stop may also cancel
        // a peer download in flight. Neither case retries an uncertain POST.
        if(job)job.dirty=true;
        Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},
          body:body instanceof Blob?body:JSON.stringify(body),signal:!job||body.allow_peers?options.signal:AbortSignal.timeout(95000)});
      }
      const response=await win.fetch('/api/v1/table/'+path,options);
      let data;
      try{data=await response.json();}
      catch{
        signal.throwIfAborted();
        throw Error('Gateway could not verify the response. Check the saved range before starting again.');
      }
      if(!response.ok&&path==='live'&&/^Missing local block /.test(data?.error))throw blocked(data.error);
      check(response.ok,data?.error||'Unable to verify local Table data.');
      if(win.CustomEvent&&body&&(path==='raw-track/retain'||body.action==='advance'||body.action==='append')&&
        performance.now()-lastAppend>=500){
        lastAppend=performance.now();
        doc.dispatchEvent(new win.CustomEvent('gateway:table-append'));
      }
      signal.throwIfAborted();
      return data;
    }
    async function catalogue(signal){
      const [short,long,results,live,locations,coins]=await Promise.all([request('bitcoin-fields',signal),request('segments',signal),
        request('calculations',signal),tail?.catalogue(request,signal),all().some(f=>f.locator)?request('locators',signal):null,
        host.GatewayChainState&&host.GatewayCoins?request('utxo',signal).catch(e=>({id:host.GatewayCoins.track.id,coverage:[],state:'unavailable',message:reason(e)})):null]);
      if(locations){
        signal.throwIfAborted();
        check(locations.stride===3&&Array.isArray(locations.tracks),'Invalid locator catalogue.');
        locatorReports.clear();
        for(const item of locations.tracks){
          check(Array.isArray(item.coverage)&&item.coverage.every(s=>height(s.from)&&height(s.to)&&s.from<=s.to),'Invalid locator coverage.');
          locatorReports.set(item.id,item);
        }
      }
      signal.throwIfAborted();
      if(coins){
        check(coins.id===host.GatewayCoins.track.id&&Array.isArray(coins.coverage)&&coins.coverage.length<=1&&
          coins.coverage.every(s=>s.from===0&&height(s.to)&&s.to===coins.height),'Invalid UTXO coverage.');
        locatorReports.set(coins.id,coins);
        if(win.CustomEvent)doc.dispatchEvent(new win.CustomEvent('gateway:chain-state',{detail:coins}));
      }
      const single=host.GatewayTableSources.validate(short);
      check(Array.isArray(long.runs)&&Array.isArray(results.runs),'Invalid Table catalogue.');
      const list=long.runs.map(host.GatewayTableSegments.validate).filter(r=>['ready','active','resume','blocked'].includes(r.state));
      if(['ready','partial'].includes(single.state)){
        for(const field of single.fields){
          const spans=single.field_coverage?.[field];
          check(spans===undefined||Array.isArray(spans)&&spans.every(s=>height(s?.from)&&height(s.to)&&
            s.from>=single.from&&s.to<=single.to&&s.from<=s.to),'Invalid Bitcoin field coverage.');
        }
        list.unshift(single);
      }
      heads=new Set(long.runs.map(s=>s.id));
      liveData=live;ordinaryCount=results.runs.length;job?.prefixes.clear();
      sources=list.concat(live?.sources||[]);runs=results.runs.concat(live?.runs||[]);
      workbook.historyDisplay?.sync(list,null,results.runs);
    }
    function recheck(){
      for(const r of rows.values()){
        if(!r.watch&&r.state!=='ready')continue;
        const stale=r.secondaryCheck&&!pinsCurrent(r,r.secondaryCheck);
        if(stale)r.secondaryIssue=changedSource;
        const issue=stale?changedSource:r.watch&&liveData?.issue;
        if(!issue&&!gaps(coverage(r),r.from,r.to).length)continue;
        r.watch=null;r.state='blocked';r.message=issue||'Saved data changed. Recheck this range before continuing.';
        report={...report,state:'blocked',message:r.message};
      }
    }
    // A cold Gateway process has no verification marks. Recheck at most one
    // batch of immutable block and field chunks on open (also byte/time bounded
    // by Gateway). No advance, peer permission, or rolling-window release.
    let checkedColdRaw=false,coldPending;
    async function checkColdRaw(signal){
      if(checkedColdRaw||!rows.has('source.block'))return;
      const cold=sources.filter(s=>s.id&&s.state==='resume'&&(s.fields.includes('block')||
        s.fields.some(k=>host.GatewayTableSegments?.isColumn?.(k))||runs.some(item=>item.source_id===s.id))).slice(0,8);
      if(!cold.length)return;
      checkedColdRaw=true;
      // An overlapping status refresh may supersede the reader while the
      // local verification is in flight. Share this one bounded check.
      coldPending=Promise.resolve().then(async()=>{
        let budget=32;
        for(const row of cold){
          if(dead||budget<1)break;
          const max_chunks=cold.length===1?budget:Math.min(budget,Math.max(1,(row.segments||1)-(row.checked_segments||0)));
          budget-=max_chunks;
          await send(row.live?'live':'segments',AbortSignal.timeout(95000),
            {action:'verify',id:row.id,previous:row.revision,max_chunks}).catch(()=>{});
        }
      }).finally(()=>{coldPending=null;});
      await coldPending;
      signal.throwIfAborted();
      // Trust only the current catalogue, including after a conflict or a
      // failed integrity check. A saved but unchecked suffix is not coverage.
      await catalogue(signal);
    }
    // The application runs a Timeline job even while the page is closed.
    // Hydrate the same small preview as browser replay, only after checking
    // the runner's proof and the active recipe against current receipts.
    async function remoteHistory(signal){
      const stream=host.GatewayTableFieldStream,display=workbook.historyDisplay;
      if(!stream?.preview||!display||!remote?.id||!remote.tracks?.length||job)return;
      const current=workbook(),batch=[];
      for(const t of remote.tracks){
        const r=rows.get(t.id);
        if(!r?.streaming||t.state!=='complete'||!t.proof||!t.formula||
          t.definition!==r.primaryFingerprint||r.replay?.proof!==t.proof)continue;
        const parts=inventory(r).items.filter(x=>x.to>=t.first&&x.from<=t.through);
        if(proofFor(parts)!==t.proof||gaps(merge(parts),r.historyFrom,t.through).length)continue;
        const item=parts.find(x=>x.to===t.through&&!x.live&&x.source_id);
        if(!item||verified.get(identity(item))!==item.revision)continue;
        const source=sources.find(s=>bound(item,s)&&s.state==='ready'&&s.verified_through===s.to);
        const field=current.fields.find(f=>f.fingerprint===r.fingerprint&&f.scope==='blocks'&&f.name===r.name);
        if(!source||!field||r.displayed?.field===field&&r.displayed.receipt===item.revision)continue;
        batch.push({r,field,item,source,proof:t.proof});
      }
      if(!batch.length)return;
      // Bound memory and requests to the same eight fields as historyDisplay.
      const preview=display.begin(current);
      if(!preview)return;
      const accepted=new Map();
      for(const {r,item,source,field,proof} of batch.slice(-8)){
        signal.throwIfAborted();
        const read=await stream.preview(item,{field:field.name,origin:r.historyFrom},request,signal);
        signal.throwIfAborted();
        if(job||dead||rows.get(r.id)!==r||r.replay?.proof!==proof)return;
        await preview.capture({...read,source,from:item.from,to:item.to,recipe:r.book,track:r,item});
        accepted.set(r.id,{r,field,receipt:item.revision});
      }
      signal.throwIfAborted();
      preview.publish(page=>{
        const hit=accepted.get(page.track);
        if(!hit||hit.receipt!==page.receipt||rows.get(page.track)!==hit.r)return false;
        hit.r.displayed={field:hit.field,receipt:hit.receipt};
        return true;
      });
    }
    async function refresh(changed=false){
      if(dead)return;
      if(changed===true)checkedColdRaw=false;
      if(job){job.reload=true;return;}
      reader?.abort();
      const ctl=reader=new AbortController();
      try{
        if(coldPending)await coldPending;
        ctl.signal.throwIfAborted();
        await catalogue(ctl.signal);await checkColdRaw(ctl.signal);recheck();
        await remoteHistory(ctl.signal).catch(e=>{
          if(!ctl.signal.aborted)report={...report,message:'History preview unavailable. '+reason(e)};
        });
      }
      catch(e){
        if(ctl.signal.aborted)return;
        workbook.historyDisplay?.clear();
        sources=[];runs=[];recheck();report={...report,state:'error',message:reason(e)};
      }finally{if(reader===ctl){reader=null;notify();}}
    }
    async function anchor(n,expected,signal){
      const q=new URLSearchParams({from:n,to:n,sort:'height',order:'asc',limit:1,headers_only:1});
      const data=await request('blocks?'+q,signal);
      const row=data.rows?.[0];
      check(data.rows?.length===1&&row.height===n&&hash(row.block_hash),'Selected block '+fmt(n)+' is unavailable.');
      check(!expected||row.block_hash===expected,'The selected chain changed at block '+fmt(n)+'. Check the range again.');
      return row.block_hash;
    }
    function progress(r,message,scan){
      if(!active(r))return;
      job.scan=scan||null;
      r.message=message;say('indexing',r.name+' · '+message);
    }
    async function fixedInputs(r,to,signal,byHash){
      const pins=[];
      for(const pin of r.pins){
        if(hash(pin.at)&&!byHash.has(pin.at)){
          const data=await request('blocks?eq.block_hash='+pin.at+'&limit=1&headers_only=1',signal);
          check(data.rows?.length===1&&data.rows[0].block_hash===pin.at,'The fixed block is no longer on the selected chain.');
          byHash.set(pin.at,data.rows[0].height);
        }
        const at=hash(pin.at)?byHash.get(pin.at):Number(pin.at);
        check(height(at)&&at<=to,'The fixed block is outside the requested range. Check the end block.');
        pins.push({...pin,at});
      }
      return pins;
    }
    function peerDelay(seconds,signal){
      signal.throwIfAborted();
      return new Promise((resolve,reject)=>{
        const timer=setTimeout(()=>{signal.removeEventListener('abort',cancel);resolve();},seconds*1000);
        function cancel(){clearTimeout(timer);reject(signal.reason);}
        signal.addEventListener('abort',cancel,{once:true});
      });
    }
    async function recheckSource(r,source,signal,through=source.through,readOnly=false){
      // A cold source can serve either kind of run. Recheck only its existing
      // immutable chunks. Never advance an unrelated range or recollect bodies.
      let s=source;
      while(s.state==='resume'&&(through===s.through||s.verified_through<through)){
        // A selected prefix can end partway through this archive. Verification
        // advances by whole local chunks. Do not read the rest of a long file
        // for an ordinary field that only needs those first blocks.
        const max=through===s.through?32:Math.min(32,through-s.verified_through);
        const body={action:readOnly?'verify':'resume',id:s.id,previous:s.revision,max_chunks:max};
        const next=host.GatewayTableSegments.validate(await request(s.live?'live':'segments',signal,body));
        check(next.id===s.id&&!!next.live===!!s.live&&next.revision===s.revision&&
          next.keep===s.keep&&next.owner===s.owner&&
          next.from===s.from&&next.to===s.to&&next.from_hash===s.from_hash&&next.to_hash===s.to_hash&&
          next.fields.join()===s.fields.join()&&next.segments===s.segments&&next.through===s.through&&
          next.checked_segments>s.checked_segments&&next.checked_segments<=s.checked_segments+max&&
          next.checked_segments<=s.segments&&next.bytes===s.bytes&&next.verified_through>s.verified_through&&
          ['resume','ready','active','blocked'].includes(next.state),
          next.message||'Unable to recheck the saved source. Reopen the saved range.');
        s=next;sources=sources.filter(v=>v.id!==s.id);sources.push(s);
        progress(r,'Rechecked through '+fmt(s.verified_through)+'.',
          {phase:'verify',id:s.id,from:s.from,to:s.through,through:s.verified_through});
      }
      // Calculation eligibility changes on the last check, even when its
      // source revision is unchanged. Reload before replaying any output.
      await catalogue(signal);
      const current=sources.find(v=>v.id===s.id&&v.revision===s.revision);
      check(current&&current.state===s.state&&current.verified_through===s.verified_through&&current.verified_through>=through,
        'The saved source changed during verification. Check this range again.');
      return current;
    }
    async function recheckOverlaps(r,from,to,signal){
      // A cold span can sit in the middle of a wider gap. Verify it before
      // planning any acquisition so the gap cannot swallow the saved bytes.
      // Only a matching full-source lookup needs the unselected suffix.
      for(const prior of sources){
        if(prior.state!=='resume'||prior.from>to||prior.through<from||!supports(r,prior))continue;
        const s=sources.find(a=>a.id===prior.id&&a.revision===prior.revision);
        if(s?.state!=='resume')continue;
        const end=r.secondary.length?s.through:Math.min(s.through,to);
        if(s.verified_through>=end||!r.secondary.length&&
            !gaps(coverage(r),from,to).some(p=>p.from<=end&&p.to>=s.from))continue;
        await recheckSource(r,s,signal,end,r.id==='source.block'||end<s.through);
      }
    }
    // A round ends at a durable boundary. Leave segment heads and result
    // definitions at their original extents, so another pass can resume them.
    const yieldRound=Symbol('next height round');
    function checkpoint(next){
      if(next>job.roundEnd){
        job.next=next;
        throw yieldRound;
      }
    }
    async function retain(r,from,to,signal,prior){
      if(prior&&job.blocked.has(prior.id))throw job.blocked.get(prior.id);
      if(!prior&&heads.size>=limits.sources)
        throw blocked((r.child?'Stopped before block '+fmt(from)+'. ':'')+'This profile already has 64 saved long ranges. Use an existing range. Saved data is unchanged.');
      const fields=savedInputs(r),first=await anchor(from,from===r.from?r.first:null,signal);
      const last=await anchor(to,to===r.to?r.last:null,signal);
      const post=async body=>{
        const s=host.GatewayTableSegments.validate(await request('segments',signal,body));
        check(s.from===from&&s.to===to&&s.from_hash===first&&s.to_hash===last&&
          s.fields.length===fields.length&&fields.every(k=>s.fields.includes(k))&&(!body.id||body.id===s.id),
          'The selected fields or chain changed.');
        check(['active','resume','ready','blocked'].includes(s.state),s.message||'Check the saved chunks again.');
        heads.add(s.id);
        sources=sources.filter(a=>a.id!==s.id);sources.push(s);
        progress(r,s.verified_through<from?'Checking saved data…':'Checked inputs through '+fmt(s.verified_through)+'.',
          {phase:'save',id:s.id,from,to,through:s.verified_through,bytes:s.bytes});
        return s;
      };
      if(prior)check(prior.from_hash===first&&prior.to_hash===last,'The selected chain changed. Check this range again.');
      let s=prior||await post({action:'create',from,to,fields,from_hash:first,to_hash:last});
      const delays=[2,5,15];
      let retries=0;
      while(s.state!=='ready'){
        if(s.state==='resume'){s=await recheckSource(r,s,signal);continue;}
        check(s.state==='active'||s.state==='blocked','Recheck the saved range before continuing.');
        checkpoint(s.through+1);
        job.cursor=s.through+1;
        const limit=cursorEnd(job.cursor)-s.through;
        const next=await post({action:'advance',id:s.id,previous:s.revision,
          ...(limit<512?{max_blocks:limit}:{})});
        const moved=next.revision!==s.revision&&next.segments===s.segments+1&&next.through>s.through;
        const stopped=next.state==='blocked'&&next.revision===s.revision&&next.segments===s.segments&&
          next.through===s.through&&next.bytes===s.bytes;
        check(moved||stopped,'No verified progress. Recheck the saved range before continuing.');
        if(moved)retries=0;
        s=next;
        if(next.state==='blocked'){
          // Only a definite peer failure with a known committed prefix can
          // retry. Network errors on the management POST remain ambiguous.
          if(r.allowPeers&&permitted(job.cursor)&&r.fields.some(k=>k!=='header')&&next.blocked_reason==='peer'&&retries<delays.length){
            const seconds=delays[retries++];
            progress(r,'Waiting for a Bitcoin peer at block '+fmt(next.next)+'. Retry in '+seconds+' s.',job.scan);
            await peerDelay(seconds,signal);
            continue;
          }
          const error=blocked((r.child?'Stopped at input block '+fmt(next.next)+'. ':'')+(next.message||'Missing local block '+fmt(next.next)+'.'));
          job.blocked.set(next.id,error);throw error;
        }
      }
      return s;
    }

    async function retainLive(r,from,to,signal,prior){
      if(prior&&job.blocked.has(prior.id))throw job.blocked.get(prior.id);
      if(!prior&&liveData.ids.size>=tail.limit)
        throw blocked('This profile already has 64 Live series. Set Out for a finite run or continue an existing series.');
      const update=s=>{
        sources=sources.filter(a=>a.id!==s.id);sources.push(s);
        progress(r,'Checked inputs through '+fmt(s.verified_through)+'.',
          {phase:'save',id:s.id,from:r.from,to:r.to,through:s.verified_through,bytes:s.bytes});
      };
      if(prior?.state==='resume'){
        prior=await recheckSource(r,prior,signal);
        if(prior.to>=from)return prior;
      }
      if(r.book&&runs.length-ordinaryCount>=tail.receipts)
        throw blocked('This profile already has 4,096 Live results. Set Out for a finite run.');
      checkpoint(from);job.cursor=from;
      const end=Math.min(to,cursorEnd(from));
      const s=await tail.append({request,signal,anchor,source:prior,fields:savedInputs(r),from,to:end,
        first:from===r.from?r.first:null,last:end===r.to?r.last:null});
      liveData.ids.add(s.id);
      if(prior){
        // During this batch, only confirmed, contiguous appends can carry an
        // earlier proof forward. The final catalogue check discards this cache.
        if(!job.prefixes.has(s.id))job.prefixes.set(s.id,new Set());
        job.prefixes.get(s.id).add(prior.revision);
      }
      update(s);
      if(s.blocked)job.blocked.set(s.id,blocked(s.message||'Missing local block '+fmt(s.next)+'.'));
      return s;
    }

    function resultName(r,from,to){
      // Isolate per-height receipts even if two policies use identical code.
      if(r.owner)return r.owner+'@'+from;
      const suffix=' · '+range(from,to);
      return Array.from(r.child?.name??r.name).slice(0,80-suffix.length).join('')+suffix;
    }
    async function resultTarget(r,from,to,live,part){
      const name=part?host.GatewayTableFieldStream.name({...part,from,to}):resultName(r,from,to);
      const definition={format:'gateway.table-run/1',runtime:'table-scan/1',mode:'fields',name,recipe:r.book.data};
      const id=await host.GatewayTableRuns.sha(new TextEncoder().encode(JSON.stringify(definition)));
      const existing=runs.find(v=>v?.id===id&&!!v.live===!!live);
      if(!existing&&live&&runs.length-ordinaryCount>=tail.receipts)
        throw blocked('This profile already has 4,096 Live results. Set Out for a finite run.');
      if(!existing&&!live&&ordinaryCount>=limits.results)
        throw blocked('This profile already has 128 saved calculations. Review the saved results in Index.');
      return {id,definition,existing};
    }
    async function calculate(r,source,from,to,target,signal){
      const {revision,id:sourceId}=source,{id,definition,existing}=target;
      signal.throwIfAborted();
      const runner=host.GatewayTableCalculations.createRunner();
      const stop=()=>runner.stop();
      signal.addEventListener('abort',stop,{once:true});
      try{
        const inputs=lean(r)&&sourceId&&source.fields.length===1?{
          fields:r.fields,plan:host.GatewayTableInputs.planner(r.book,r.fields,sources),
          saved:host.GatewayTableInputs.savedReader(dependencies(r),sources,r.fields),
          async acquire(at,limit,signal){
            const archived=service&&await service.archive(at,signal);
            if(archived||!permitted(at))return {limit:1};
            return {allow_peers:r.allowPeers===true,limit:Math.min(limit,cursorEnd(at)-at+1)};
          }
        }:undefined;
        const out=await host.GatewayTableCalculations.calculate({mode:'fields',workbook:r.book,recipe:null,inputs,
          from,through:to,revision,sourceId,runner,signal,progress:msg=>progress(r,msg)});
        check(!out.partial&&!out.restored&&out.revision===revision&&out.head?.height===to&&hash(out.head.block_hash),
          'The calculation is incomplete. Check the saved range again.');
        const bytes=await runner.send('snapshot',{revision}),digest=await host.GatewayTableRuns.sha(bytes);
        await anchor(to,out.head.block_hash,signal);
        let item=existing;
        if(!item){
          const header={previous:'',source_revision:revision,from,to,block_hash:out.head.block_hash,definition,
            ...(sourceId?{source_id:sourceId}:{})};
          const payload=new Blob([JSON.stringify(header).slice(0,-1),',"values":',bytes,'}'],{type:'application/json'});
          try{item=await request(source.live?'live/calculations':'calculations',signal,payload);}
          catch(e){
            if(!r.child||signal.aborted)throw e;
            throw Error('Could not confirm saved rows starting at block '+fmt(from)+'. '+reason(e));
          }
          if(!source.live)ordinaryCount++;
          runs=[...runs,item];
        }
        check(item.id===id&&item.state==='ready'&&hash(item.revision)&&item.values_hash===digest&&
          bound(item,source)&&(existing||item.source_revision===revision)&&item.from===from&&item.to===to&&
          item.block_hash===out.head.block_hash,'The saved calculation differs. Review it in Index before continuing.');
        verified.set(identity(item),item.revision);r.cache=null;
        if(r.child)for(const other of rows.values())
          if(other.child&&other.childBook===r.childBook)other.cache=null;
        if(r.historyFrom!=null)await job.preview?.capture({runner,out,source,from,to,recipe:r.book,track:r,item});
      }finally{
        signal.removeEventListener('abort',stop);
        if(!signal.aborted)stop();
      }
    }

    async function indexWindow(r,target,signal){
      const {keep,owner,to}=target;
      check(keep===r.keep&&owner===r.owner&&tail.keepValid(keep),'Live settings changed. Review this window again.');
      const start=Math.max(r.origin,to-keep+1);
      const matches=sources.filter(s=>s.live&&s.owner===owner);
      check(matches.length<=1,'Duplicate Live window. Verify the index before continuing.');
      let source=matches[0];
      if(source?.state==='resume')source=await recheckSource(r,source,signal);
      if(source){
        check(source.keep===keep&&supports(r,source)&&source.to<=to&&source.from<=start,
          'The saved Live window changed. Reopen the range.');
        check(source.to+1>=target.from,'This window is behind the selected range. Set From to the first required block to start a new window.');
      }else if(liveData.ids.size>=tail.limit){
        throw blocked('This profile already has 64 Live series. Continue an existing series.');
      }
      // Each receipt belongs to one block. A failed evaluation leaves that
      // source available for a retry. Do not append again until it succeeds.
      const evaluateAt=async n=>{
        const result=await resultTarget(r,n,n,true);
        if(result.existing){
          check(result.existing.state==='ready'&&bound(result.existing,source)&&
            result.existing.from===n&&result.existing.to===n,'The saved Live field no longer matches its block.');
          if(verified.get(identity(result.existing))===result.existing.revision)return;
        }
        await calculate(r,source,n,n,result,signal);
      };
      if(!job.following&&source&&r.book){
        for(let n=start;n<=source.to;n++){
          signal.throwIfAborted();
          await evaluateAt(n);
        }
      }
      for(let at=source?source.to+1:start;at<=to;at++){
        signal.throwIfAborted();
        const prior=source;
        if(r.book&&runs.length-ordinaryCount>=tail.receipts&&
          !runs.some(run=>run.live&&run.source_id===prior?.id&&run.to<=at-keep)){
          throw blocked('The Live calculation catalogue is full. No existing data was replaced.');
        }
        const expected=at===to?target.last:at===target.from?target.first:null;
        job.cursor=at;
        source=await tail.advanceWindow({request,signal,anchor,source,fields:savedInputs(r),at,expected,owner,keep});
        if(source.state==='resume')source=await recheckSource(r,source,signal);
        liveData.ids.add(source.id);
        sources=sources.filter(s=>s.id!==source.id);sources.push(source);
        if(prior){
          // Carry only the verified intersection into the next revision.
          runs=runs.filter(run=>{
            if(!run.live||run.source_id!==prior.id)return true;
            if(run.to>=source.from)return true;
            verified.delete(identity(run));return false;
          }).map(run=>bound(run,prior)?{...run,current_source_revision:source.revision}:run);
        }
        r.from=Math.max(r.from,source.from);
        progress(r,'Saved inputs through '+fmt(at)+'.');
        if(r.book)await evaluateAt(at);
      }
      check(source&&source.from===start&&source.to===to&&source.to_hash===target.last,
        'The Live window does not contain the selected end block.');
      r.from=start;r.first=source.from_hash;
      await anchor(to,target.last,signal);
    }

    // A complete block field can be projected without materialising every
    // transaction in every window. Retain the previous path for small recipes
    // and saved receipts, including single-range Bitcoin snapshots.
    const projecting=(r,from,to)=>r.streaming&&(to-from>=512||
      from>0&&to-from>=16&&r.book.fields.some(f=>f.scope==='transactions'));
    function streamPlan(r,from,to){
      const api=host.GatewayTableFieldStream,field=r.book.data.recipe.name;
      const rules=api.rules({workbook:r.book,field,from,to});
      const parts=[];
      for(let n=from;n<=to;n+=api.windowSize){
        const end=Math.min(n+api.windowSize-1,to);
        parts.push(api.name({rules,origin:from,end:to,from:n,to:end}));
      }
      return parts;
    }
    async function stream(r,source,from,to,signal){
      check(source.id&&!source.live&&source.state==='ready','Use a checked long run for a running field.');
      const {id}=source;
      await host.GatewayTableFieldStream.run({source,workbook:r.book,field:r.book.data.recipe.name,from,to,signal,
        request,progress:(message,stats)=>progress(r,message,{phase:'calculate',id,from,to,through:from-1,...stats}),
        target:(a,b,part)=>resultTarget(r,a,b,false,part),
        confirmed:async({item,runner,out,from,to,created})=>{
          signal.throwIfAborted();
          if(created){ordinaryCount++;runs=[...runs,item];}
          verified.set(identity(item),item.revision);r.cache=null;
          if(runner)await job.preview?.capture({runner,out,source,from,to,recipe:r.book,track:r,item});
        }});
    }
    // Keep-all uses the same native Blocks producer as setup. Reuse
    // existing verified Table spans. Rolling windows retain their separate
    // expiry rules and never enable permanent retention through this path.
    async function retainRaw(r,from,to,signal){
      const policy=rawPolicy;
      check(policy.armed&&!policy.locked,'Stop or finish the active run before saving another Blocks range.');
      for(const missing of gaps(coverage(r),from,to)){
        for(let n=missing.from;n<=missing.to;n++){
          signal.throwIfAborted();
          checkpoint(n);
          const digest=await anchor(n,n===r.to?r.last:null,signal);
          if(r.allowPeers){
            const end=Math.min(n+31,missing.to,job.roundEnd);
            const last=end===n?digest:await anchor(end,end===r.to?r.last:null,signal);
            const result=await send('raw-track/retain',signal,{epoch:policy.epoch,from:n,to:end,
              from_hash:digest,to_hash:last,allow_peers:true});
            check(result.retained===true&&result.from===n&&result.to===end&&
              result.from_hash===digest&&result.to_hash===last,'Blocks receipt did not match the checked range.');
            storedRaw([...nativeBodies,{from:n,to:end}]);
            progress(r,'Saved through block '+fmt(end)+'.');
            n=end;
            continue;
          }
          const result=await send('raw-track/retain',signal,{epoch:policy.epoch,height:n,block_hash:digest,allow_peers:r.allowPeers});
          check(result.retained===true&&result.height===n&&result.block_hash===digest,'Blocks receipt did not match the checked header.');
          storedRaw([...nativeBodies,{from:n,to:n}]);
          progress(r,'Saved block '+fmt(n)+'.');
        }
      }
    }
    async function index(r,{from,to,pins},signal){
      // These columns already live in the checked header file. A delayed
      // status poll must never turn a header gap into a second saved copy.
      if(directHeader(r)){
        if(gaps(headerRange,from,to).length)
          throw blocked('Waiting for header verification through block '+fmt(to)+'. Check the verified range and start again.');
        await anchor(to,r.last,signal);
        return;
      }
      if(!r.book)await recheckOverlaps(r,from,to,signal);
      if(r.id==='source.block'&&rawPolicy&&!r.owner)return retainRaw(r,from,to,signal);
      // Reuse complete slices including short snapshots. Fill the first
      // missing interval only for independent blocks. Running fields need
      // one pinned source plus a checked checkpoint or contiguous replay.
      const history=r.historyFrom!=null,project=projecting(r,from,to);
      const canRecheck=(s,a)=>s.state==='resume'&&(!project||!s.live)&&s.from<=a&&(history?s.through>=to:s.through>=a)&&
        (!r.book||s.through===s.to)&&supports(r,s)&&
        pins.every(p=>supports(p,s)&&s.from<=p.at&&p.at<=s.through);
      while(true){
        signal.throwIfAborted();
        const missing=gaps(coverage(r),from,to)[0];
        if(!missing)break;
        const a=history?from:missing.from;
        checkpoint(a);
        let b=history?to:missing.to,source,prior;
        if(r.book){
          const available=sources.filter(s=>(!project||s.id&&!s.live)&&pins.every(p=>spans(p,s).some(v=>v.from<=p.at&&p.at<=v.to)))
            .flatMap(s=>spans(r,s).map(span=>({...span,source:s})))
            .filter(p=>!history||p.from<=from&&p.to>=to);
          const match=available.filter(p=>p.from<=a&&p.to>=a).sort((x,y)=>y.to-x.to)[0];
          if(match){source=match.source;b=Math.min(b,match.to);}
          else for(const span of available)if(span.from>a)b=Math.min(b,span.from-1);
        }
        if(!source){
          const cold=sources.find(s=>canRecheck(s,a));
          if(cold){await recheckSource(r,cold,signal);continue;}
          // Leave later saved inputs intact even when verification hasn't
          // reached them yet. History and fixed inputs need a single source.
          if(r.book&&!history&&!pins.length)
            for(const s of sources)if(s.from>a&&s.from<=b&&canRecheck(s,s.from))b=s.from-1;
          if(job.live.has(r))prior=tail.prior(sources,savedInputs(r),r.from,a);
          for(const pin of pins)check(pin.at>=(prior?.from??a)&&pin.at<=b,
            'First save a source that also contains fixed block '+pin.at+'.');
        }
        if(!source&&job.live.has(r)){
          source=await retainLive(r,a,b,signal,prior);
          // A fixed input can be in a later chunk of this approved range.
          while(pins.some(pin=>pin.at>source.to)){
            if(job.blocked.has(source.id))throw job.blocked.get(source.id);
            source=await retainLive(r,source.to+1,b,signal,source);
          }
          b=Math.min(b,source.to);
        }else if(!source){
          // An interrupted raw range can already cover the first part. Keep
          // its original head and revision, and resume only this selection.
          prior=sources.find(s=>s.id&&!s.live&&s.state!=='ready'&&s.from>=from&&s.from<=a&&s.to>=a&&s.to<=b&&
            (!history||s.to===to)&&
            (s.from===a||s.verified_through===a-1)&&s.fields.length===savedInputs(r).length&&savedInputs(r).every(k=>s.fields.includes(k)));
          if(prior)b=prior.to;
        }
        // A growing source may now cover several previously published slices.
        // Replay each original slice, without creating a second aggregate.
        if(project){
          // Prefer the source behind existing slices, even when another
          // checked range covers the same heights.
          const first=streamPlan(r,from,to)[0];
          const receipt=runs.find(v=>!v.live&&v.definition?.name===first&&matchesRecipe(v,r.book,r.packageText));
          if(receipt){
            source=sources.find(s=>bound(receipt,s));
            if(source&&canRecheck(source,a)){await recheckSource(r,source,signal);continue;}
            check(source&&spans(r,source).some(p=>p.from<=from&&p.to>=to),
              'Reopen the original source for this running calculation.');
          }
          if(!source&&!prior){
            const interrupted=sources.find(s=>s.id&&!s.live&&s.from===from&&s.to<to&&s.through>=from&&s.state!=='ready'&&
              s.fields.length===savedInputs(r).length&&savedInputs(r).every(k=>s.fields.includes(k)));
            if(interrupted)throw blocked('To resume the saved run, set Through to block '+fmt(interrupted.to)+'.');
          }
          if(!source)source=await retain(r,from,to,signal,prior);
          await stream(r,source,from,to,signal);
          check(!gaps(coverage(r),from,to).length,'A running result is missing. Reopen the saved calculation.');
          break;
        }
        if(r.book&&source){
          const slice=v=>v?.from===a&&v.to<=b&&(!history||v.to===to)&&
            v.definition?.name===resultName(r,a,v.to);
          const priorRun=savedRuns(r).find(slice);
          if(priorRun){
            source=sources.find(s=>bound(priorRun,s));b=priorRun.to;
          }else{
            // An overlapping ready input can hide a cold saved calculation.
            // Verify the original first, including Live receipts whose
            // current revision is only established by that local check.
            const cold=sources.find(s=>canRecheck(s,a)&&runs.some(v=>slice(v)&&
              v.source_id===s.id&&!!v.live===!!s.live&&v.to<=s.through&&
              (s.live||v.source_revision===s.revision)&&sameCalculation(v,r)));
            if(cold){await recheckSource(r,cold,signal);continue;}
          }
        }
        const end=r.book&&!history?Math.min(b,a+host.GatewayExpressions.resultLimits.rows-1):b;
        check(!history||a===r.historyFrom&&end===to,'Review the full history before indexing this field.');
        const finiteChild=r.child&&!history&&!job.live.has(r)&&!source?.live;
        const locateTarget=async last=>{
          try{return await resultTarget(r,a,last,source?.live);}
          catch(e){if(finiteChild&&e.gap)throw blocked('Stopped before block '+fmt(a)+'. '+reason(e));throw e;}
        };
        const target=r.book&&await locateTarget(end);
        if(target?.existing){
          const item=target.existing;
          source=sources.find(s=>bound(item,s));
          check(item.state==='ready'&&source&&spans(r,source).some(p=>p.from<=a&&p.to>=end),
            'The saved calculation changed. Review it in Index before continuing.');
        }
        if(!source)source=await retain(r,prior?.from??a,b,signal,prior);
        let savedEnd=end;
        if(finiteChild&&!target.existing){
          savedEnd=await childSlice(a,end,signal,async last=>{
            const slice=last===end?target:await locateTarget(last);
            check(!slice.existing,'A saved slice already exists. Recheck the original calculation.');
            if(last!==end)progress(r,'Saving a smaller range through block '+fmt(last)+'…');
            await calculate(r,source,a,last,slice,signal);
          });
        }else if(r.book)await calculate(r,source,a,end,target,signal);
        check(!gaps(coverage(r),a,savedEnd).length,'The saved result is no longer available. Recheck before continuing.');
        if(job.blocked.has(source.id))throw job.blocked.get(source.id);
      }
      await anchor(to,r.last,signal);
    }

    // Secondary work is a separate, local pass. Do not ask the primary
    // planner for extra groups, advance a source or replay a receipt here.
    // A lookup belongs to a whole immutable source, even when this track
    // only needs part of it. A fixed snapshot may have several field spans.
    const changedSource='A source for an index changed. Check the saved range and start again.';
    function lookupPlan(r,target){
      const from=Math.max(r.from,target.from),to=target.to;
      const pins=new Map(),ranges=[];
      for(const item of inventory(r).items){
        if(!r.book&&item.id){
          const prefix=!item.live&&['active','blocked'].includes(item.state)&&item.through<item.to;
          if(item.state!=='ready'&&!prefix||!item.segments||item.checked_segments!==item.segments||
              item.verified_through!==item.through)continue;
        }
        const covered=r.book?[item]:spans(r,item);
        if(!covered.some(p=>p.to>=from&&p.from<=to))continue;
        const kind=r.book?(item.live?'live-calculation':'calculation'):
          item.live?'live':item.id?'segments':'bitcoin';
        const source={kind,...(item.id?{id:item.id}:{}),revision:item.revision};
        const end=!r.book&&item.id?item.verified_through:item.to;
        const pin={source,from:item.from,to:end,required:intersection(covered,[{from,to}])};
        // The receipt is pinned by inventory(). Preserve it for
        // local identity checks without putting its entire recipe in the key.
        pins.set(JSON.stringify(pin),r.book?{...pin,receipt:item}:pin);
        ranges.push(...covered);
      }
      const saved=merge(ranges),needed=intersection(coverage(r),[{from,to}]);
      const missing=needed.some(p=>gaps(saved,p.from,p.to).length);
      return {from,to,pins,missing,covered:intersection(saved,[{from,to}])};
    }
    function pinsCurrent(r,plan){
      const current=lookupPlan(r,plan);
      return [...plan.pins.keys()].every(key=>current.pins.has(key));
    }
    function checkLookups(r){
      const model=secondary();
      check(rows.get(r.id)===r&&JSON.stringify(lookups(r,model))===r.secondaryToken,changedLookup);
      if(r.secondary.length){
        check(typeof model?.build==='function','Indexes are unavailable. Reopen Table before starting.');
        if(r.child)check(host.GatewayChildTracks.catalogue().some(f=>f.id===r.id&&f.fingerprint===r.primaryFingerprint),changedLookup);
        else if(!r.key)check(workbook().fields.some(f=>f.scope===r.scope&&f.source===r.source&&
          f.fingerprint===r.primaryFingerprint),'The primary formula changed. Review the field before starting again.');
      }
      return model;
    }
    async function buildLookups(r,plan,signal){
      const previous=r.message;
      try{
        check(pinsCurrent(r,plan),changedSource);
        for(const definition of r.secondary)for(const pin of plan.pins.values()){
          signal.throwIfAborted();
          const label='Index “'+definition.name+'”';
          let running=true;
          const update=message=>{if(running&&!signal.aborted)progress(r,label+' · '+message,
            {phase:'secondary',id:pin.source.id||pin.source.revision,from:pin.from,to:pin.to,through:pin.from-1});};
          update('Checking saved rows…');
          signal.throwIfAborted();
          const model=checkLookups(r);
          job.dirty=true;
          try{
            const result=await model.build({definition:{...definition},source:{...pin.source},from:pin.from,to:pin.to,
              receipt:pin.receipt,signal,progress:update});
            check(result!==false,'The index is unavailable.');
            if(result?.coverage)check(result.kind===pin.source.kind&&result.id===pin.source.id&&
              result.revision===pin.source.revision&&result.from===pin.from&&result.to===pin.to&&
              result.index?.state==='ready'&&pin.required.every(p=>!gaps(result.coverage,p.from,p.to).length),
              'The index no longer covers the checked primary rows.');
          }catch(e){
            signal.throwIfAborted();
            r.secondaryIssue||=label+' · '+reason(e);
          }finally{running=false;}
        }
        signal.throwIfAborted();
        checkLookups(r);
        if(plan.missing)r.secondaryIssue||='Recheck the saved primary data before building the index.';
      }catch(e){
        if(!signal.aborted)r.secondaryIssue=reason(e);
      }finally{
        if(!signal.aborted)r.message=previous;
      }
    }

    // Snapshot every armed request before the first asynchronous read. Empty
    // or missing entries must never inherit permission from another track.
    function selection(options){
      check(options&&typeof options==='object','Review one range for each armed field.');
      const armed=pendingRows(),selected=new Map();
      const cap=options.cap===undefined?false:options.cap;
      const list=options.ranges===undefined?armed.map(r=>({...options,id:r.id,cap})):options.ranges;
      check(Array.isArray(list)&&list.length===armed.length,'Review one range for each armed field.');
      for(const item of list){
        const r=rows.get(item?.id);
        check(r?.armed&&!r.remote&&!r.nativeRun&&!selected.has(r),'Review one range for each armed field.');
        if(r.id==='source.block')check(!rawPending&&!rawPolicy?.locked,
          'Wait for the Blocks selection or active run to finish.');
        check(item.secondaryToken===undefined||item.secondaryToken===r.secondaryToken,changedLookup);
        checkLookups(r);
        const {from,to,from_hash,to_hash,cap,backfill,backfill_hash}=item;
        const issue=historyIssue(r,item);
        check(!issue,r.name+' · '+issue);
        const keep=r.live?r.keep:0;
        check(item.keep===undefined||item.keep===keep,'The Live window changed. Review it again.');
        check(!keep||tail.keepValid(keep)&&!r.pins.length,
          r.name+' · Fixed block references require Keep all.');
        check(height(from)&&height(to)&&from<=to&&(r.coin?to<=2147483647:to-from<1048576)&&typeof cap==='boolean',
          r.name+(r.coin?' · Choose a checked end block.':' · Choose an ordered range of up to 1,048,576 local blocks.'));
        check(!tipNow||to<=tipNow.height,r.name+' · Choose an end on the selected chain.');
        check((from_hash==null||hash(from_hash))&&(to_hash==null||hash(to_hash)),
          r.name+' · Check the saved block hashes.');
        check(backfill==null||r.live&&!cap&&height(backfill)&&backfill>=from&&backfill<=to&&
          (backfill_hash==null||hash(backfill_hash)),r.name+' · Check Global Out before following.');
        if(r.coin){
          check(from===0&&!keep,'UTXO Set requires all blocks in order from genesis.');
          check(typeof options.coins?.amounts==='boolean'&&typeof options.coins?.scripts==='boolean','Review UTXO retention before starting.');
        }
        const first=keep?Math.max(from,to-keep+1):from;
        const owner=keep?tail.ownerFor(r.windowTag,keep,from,cap?to:null):null;
        selected.set(r,{...(r.coin?{coins:{amounts:options.coins.amounts,scripts:options.coins.scripts,...(options.coins.no_undo===true?{no_undo:true}:{})}}:{}),from:first,to,from_hash:first===from?from_hash:null,to_hash,cap,keep,owner,
          origin:from,originHash:from_hash,backfill,backfill_hash,follow:!cap&&r.live,allowPeers:options.allow_peers===true&&r.fields.some(k=>k!=='header')});
      }
      projectChildren(selected);
      if(service)for(const [row,target] of selected)service.check(row,target);
      return selected;
    }
    // One columnar result per compatible range. The worker evaluates
    // helper fields, but only selected outputs and row keys enter storage.
    function projectChildren(selected){
      const groups=new Map();
      for(const [r,target] of selected)if(r.child){
        const key=JSON.stringify([r.group,target]);
        if(!groups.has(key))groups.set(key,[]);
        groups.get(key).push(r);
      }
      for(const group of groups.values()){
        const project=group.map(r=>r.name);
        for(const r of group){
          Object.assign(r,plan({...r,project},null),{cache:null,projection:group});
        }
      }
    }
    // Verify all distinct boundaries before any write, including the prior
    // checked ends when several Live fields catch up from different heights.
    async function preflight(selected,following,signal){
      const anchors=new Map(),byHash=new Map(),required=new Set();
      async function boundary(n,expected){
        if(!anchors.has(n))anchors.set(n,await anchor(n,expected,signal));
        const actual=anchors.get(n);
        check((!expected||actual===expected)&&(n!==tipNow?.height||!tipNow.hash||actual===tipNow.hash),
          'The selected chain changed at block '+fmt(n)+'. Check the range again.');
        return actual;
      }
      for(const [r,target] of selected){
        signal.throwIfAborted();
        if(r.secondary.length)checkLookups(r);
        if(following){
          check(!r.secondaryCheck||pinsCurrent(r,r.secondaryCheck),changedSource);
          check(r.watch&&r.to+1===target.from&&(liveData?.issue||!gaps(coverage(r),r.from,r.to).length),
            r.name+' · Saved coverage changed. Recheck the range before following.');
          await boundary(r.to,r.last);
        }
        if(target.originHash&&target.from!==target.origin)await boundary(target.origin,target.originHash);
        if(target.backfill!=null&&target.backfill_hash)await boundary(target.backfill,target.backfill_hash);
        target.first=await boundary(target.from,target.from_hash);
        target.last=await boundary(target.to,target.to_hash);
        target.pins=await fixedInputs(r,target.to,signal,byHash);
        if(projecting(r,target.from,target.to)){
          for(const name of streamPlan(r,target.from,target.to))
            if(!runs.some(item=>!item.live&&item.definition?.name===name&&matchesRecipe(item,r.book,r.packageText)))required.add(name);
        }
      }
      check(ordinaryCount+required.size<=limits.results,'This run needs '+required.size+' available calculation slots. '+
        (limits.results-ordinaryCount)+' remain. Review saved results in Index.');
    }
    // Hand the reviewed archive range over once. Source permissions are
    // explicit, even when a local-only run later sees networking enabled.
    async function startRaw(batch,r,target,policy,signal){
      await recheckOverlaps(r,target.from,target.to,signal);
      signal.throwIfAborted();
      check(!rawPending&&rawPolicy?.armed&&!rawPolicy.locked&&policy.epoch===rawPolicy.epoch,
        'Blocks changed. Review the range again.');
      rawPending=true;
      const publish=run=>{
        if(win.CustomEvent)doc.dispatchEvent(new win.CustomEvent('gateway:raw-run',{detail:run}));
      };
      let run;
      try{
        // Once submitted, learn the run ID even if Stop was pressed. Never
        // repeat an uncertain admission or leave it running after explicit Stop.
        const request=AbortSignal.timeout(30000);
        const result=await send('raw-track/run',request,{epoch:policy.epoch,from:target.from,to:target.to,
          from_hash:target.first,to_hash:target.last,follow:target.follow,allow_peers:target.allowPeers,
          ...(!target.allowPeers?{local_only:true}:{})});
        check(result?.id&&result.from===target.from&&(target.follow||result.to===target.to)&&
          !!result.follow===target.follow,'Unexpected Blocks run. Check progress.');
        run=result;
        if(batch.cancelRaw&&['running','waiting','paused'].includes(run.state))
          run=await send('raw-track/control',AbortSignal.timeout(30000),{action:'cancel',id:run.id});
        const locked=['running','waiting','paused'].includes(run.state);
        rawPolicy={...policy,locked};
        r.nativeRun=locked?run.id:null;
        r.first=target.first;r.last=target.last;
        r.state=locked?run.state==='running'?'indexing':run.state:
          run.state==='complete'?'ready':run.state==='error'?'error':'stopped';
        r.message=run.message||'Blocks · '+run.state;
        report={...report,state:r.state,message:r.message};
        rawSummary=locked?{report,id:run.id}:null;
      }finally{
        rawPending=false;
        publish(run);
      }
    }
    // This token only scopes temporary peer bytes. It never grants
    // retention or permission to contact peers. Only one window per job.
    function openShare(first,last){
      const bytes=host.crypto.getRandomValues(new Uint8Array(16));
      const share_id=Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
      return {share_id,share_from:first,share_to:last};
    }
    async function releaseShare(batch){
      if(!batch.share)return;
      const {share_id}=batch.share;
      batch.share=null;
      if(!batch.usedShare)return;
      batch.usedShare=false;
      // Independent of the cancelled job signal, including during pagehide.
      // A failed cleanup is bounded by server eviction, never a receipt.
      try{
        await win.fetch('/api/v1/table/raw-track/release',{method:'POST',cache:'no-store',
          credentials:'same-origin',keepalive:true,headers:{'Content-Type':'application/json'},
          body:JSON.stringify({share_id}),signal:AbortSignal.timeout(3000)});
      }catch{}
    }
    async function run(selected,following){
      reader?.abort();reader=null;
      const ctrl=new AbortController(),signal=ctrl.signal;
      const live=new Set();
      for(const [r,target] of selected){
        if(target.follow||target.keep)live.add(r);
        if(!following)Object.assign(r,{from:target.from,to:target.to,cap:target.cap,allowPeers:target.allowPeers,
          owner:target.owner,cache:null,origin:target.origin});
        if(!following)r.secondaryCheck=null;
        r.secondaryIssue='';r.state='indexing';r.message='Checking the selected range…';
      }
      const policy=rawPolicy;
      const batch=job={ctrl,selected,following,live,blocked:new Map(),failed:new Map(),prefixes:new Map()};
      if(!following&&[...selected.keys()].some(r=>r.historyFrom!=null))
        batch.preview=workbook.historyDisplay?.begin(workbook());
      const from=following?report.from:Math.min(...[...selected.values()].map(s=>s.from));
      const to=Math.max(...[...selected.values()].map(s=>s.to));
      report={from,to:following?Math.max(report.to,to):to,state:'indexing',message:'Checking the selected range…'};
      notify();
      let issue,success=[];
      try{
        // Hiding, disarming or turning Live off for one field changes which
        // child columns may be saved when the next block arrives.
        if(following)projectChildren(selected);
        // The opening verification can outlive its cancelled catalogue read.
        // Wait for it before taking the first cursor for an explicit run.
        if(coldPending)await coldPending;
        signal.throwIfAborted();
        await catalogue(signal);
        await preflight(selected,following,signal);
        if(!following&&remote&&[...selected.keys()].some(r=>r.id!=='source.block'||r.owner)&&
            [...selected.keys()].every(r=>eligible(r)&&(r.id!=='source.block'||r.owner||policy))){
          await startManaged(selected);
          return;
        }
        check(![...selected.keys()].some(r=>r.locator||r.coin),'Locator and state jobs require the Gateway background worker. Check its status before starting.');
        if(!following&&selected.size===1&&policy){
          const [[r,target]]=selected;
          if(r.id==='source.block'&&(target.allowPeers||remote)&&!target.owner&&!r.secondary.length){
            await startRaw(batch,r,target,policy,signal);
            return;
          }
        }
        // Recheck cold source spans before ranking. Never trust a saved
        // calculation without replay, or advance a cold input to rank it.
        const work=[];
        const rawRow=rows.get('source.block');
        if(policy&&selected.has(rawRow)&&!selected.get(rawRow).owner)batch.raw=rawRow;
        for(const [r,target] of selected){
          signal.throwIfAborted();
          if(selected.size>1&&!r.book&&!r.owner&&!directHeader(r)){
            batch.current=r;batch.task=new AbortController();
            const local=AbortSignal.any([signal,batch.task.signal]);
            try{await recheckOverlaps(r,target.from,target.to,local);}
            catch(e){
              if(local.aborted)continue;
              r.watch=null;r.state=e.gap?'blocked':'error';r.message=reason(e);issue??=r;
              continue;
            }
          }
          const compatible=r.historyFrom==null&&!target.owner&&!target.pins.length&&!r.secondary.length;
          const raw=r.id==='source.block'&&!target.owner;
          const shareable=compatible&&!raw&&r.allowPeers&&r.fields.some(k=>k!=='header');
          work.push({r,target,next:target.from,order:work.length,compatible,raw,shareable});
        }
        // Re-rank after each durable chunk. A lagging track catches up to
        // the next cursor, then ties rotate at most 32 blocks at a time.
        // Existing segment commits and saved formula receipts are indivisible.
        while(work.length){
          signal.throwIfAborted();
          for(const item of work){
            const {r,target,next}=item;
            item.first=Math.max(next,gaps(coverage(r),target.from,target.to)[0]?.from??Infinity);
          }
          // Finish an already-started slice first at equal heights so
          // another track can reuse its newly checked inputs.
          work.sort((a,b)=>a.first-b.first||Number(b.raw)-Number(a.raw)||Number(b.next>b.target.from)-Number(a.next>a.target.from)||a.order-b.order);
          const participants=work.filter(v=>v.shareable&&selected.has(v.r)&&Number.isFinite(v.first));
          if(batch.share&&!participants.some(v=>v.first<=batch.share.share_to))await releaseShare(batch);
          signal.throwIfAborted();
          const item=work.shift(),{r,target,first,compatible}=item;
          if(!selected.has(r))continue;
          if(!batch.share&&item.shareable&&participants.length>1&&
              participants[1].first<=Math.min(first+15,target.to)){
            const last=Math.min(first+15,Math.max(...participants.map(v=>v.target.to)));
            batch.share=openShare(first,last);
          }
          batch.sharing=item.shareable&&!!batch.share&&first<=batch.share.share_to;
          const ahead=work.find(v=>v.first>first&&selected.has(v.r))?.first??Infinity;
          batch.roundEnd=compatible&&Number.isFinite(work[0]?.first)?Math.min(first+31,ahead-1):Infinity;
          const rawAhead=work.find(v=>v.r===batch.raw&&selected.has(v.r));
          if(rawAhead&&rawAhead.first>first&&!target.owner&&r.allowPeers)
            batch.roundEnd=Math.min(batch.roundEnd,rawAhead.first-1);
          if(batch.sharing)batch.roundEnd=Math.min(batch.roundEnd,batch.share.share_to);
          batch.current=r;batch.task=new AbortController();
          const local=AbortSignal.any([signal,batch.task.signal]);
          try{
            progress(r,r.allowPeers&&r.fields.some(k=>k!=='header')?'Checking saved data and Bitcoin peers…':'Checking local data…');
            if(!following)r.first=target.first;
            r.to=target.to;r.last=target.last;
            if(batch.live.has(r)&&(!liveData||liveData.issue))
              throw blocked(liveData?.issue||'Live data is unavailable. Check Gateway or set Out to save a fixed range.');
            if(r.owner)await indexWindow(r,target,local);
            else await index(r,target,local);
            local.throwIfAborted();
            success.push(r);
          }catch(e){
            if(local.aborted)continue;
            if(e===yieldRound){
              item.next=batch.next;
              work.push(item);
              continue;
            }
            r.watch=null;r.state=e.gap?'blocked':'error';r.message=reason(e);issue??=r;
          }
        }
        await releaseShare(batch);
        // Keep the precise revisions used by the primary pass. A catalogue
        // refresh cannot substitute another writer's replacement source.
        const plans=new Map();
        for(const [r,target] of selected)if(r.secondary.length&&r.state!=='error')
          plans.set(r,lookupPlan(r,target));
        const ends=new Map();
        for(const target of selected.values())ends.set(target.to,target.last);
        async function confirmSources(){
          await catalogue(signal);
          for(const [height,digest] of ends)await anchor(height,digest,signal);
        }
        await confirmSources();
        for(const [r,plan] of plans){
          if(!selected.has(r))continue;
          signal.throwIfAborted();
          batch.current=r;batch.task=new AbortController();
          await buildLookups(r,plan,AbortSignal.any([signal,batch.task.signal]));
        }
        if(plans.size)await confirmSources();
        let checkedLookups=false;
        for(const [r,plan] of plans){
          if(!selected.has(r))continue;
          try{checkLookups(r);}catch(e){r.secondaryIssue=reason(e);}
          if(!pinsCurrent(r,plan))r.secondaryIssue=changedSource;
          if(!r.secondaryIssue){
            r.secondaryCheck=plan;
            if(plan.pins.size)checkedLookups=true;
          }
          if(r.state==='blocked'){
            if(r.secondaryIssue)r.message+=' '+r.secondaryIssue;
            else if(plan.covered.length){
              const checked=plan.covered.map(p=>range(p.from,p.to));
              r.message+=' Indexes checked for '+checked.slice(0,3).join(', ')+(checked.length>3?'…':'.');
            }
          }
        }
        let reused=false;
        for(const r of success){
          if(!selected.has(r))continue;
          const savedOnly=inventory(r).reused.some(p=>p.to>=r.from&&p.from<=r.to);
          reused||=savedOnly;
          const missing=gaps(coverage(r),r.from,r.to);
          const {follow}=selected.get(r),unavailable=r.secondaryIssue||follow&&liveData?.issue;
          r.watch=!unavailable&&!missing.length&&follow&&r.live;
          r.state=missing.length||unavailable?'blocked':caughtUp(r)?'following':r.watch?'indexing':'ready';
          r.message=unavailable||missing.length?unavailable||'Saved coverage changed. Check this range again.':
            (caughtUp(r)?'Following after block ':savedOnly?'Saved through block ':'Verified through block ')+fmt(r.to)+'.'+
            (savedOnly?' Reused saved results. Replay to verify.':'');
          if(missing.length||unavailable)issue??=r;
        }
        recheck();
        batch.preview?.publish(page=>{
          const r=rows.get(page.track);
          return selected.has(r)&&success.includes(r)&&!gaps(coverage(r),r.from,r.to).length&&
            savedRuns(r).some(item=>item.revision===page.receipt);
        });
        issue??=batch.interrupted||enabled().find(r=>r.state==='blocked'||r.state==='error');
        const watched=watching(),n=watched.length,waiting=watched.some(r=>!caughtUp(r));
        const end=n?Math.min(...watched.map(r=>r.to)):to;
        const message=reused?'Reused saved results. Replay to verify.':!n&&ends.size>1?'Verified all selected ranges.':
          (waiting?'Catching up after block ':n?'Following new blocks after ':'Verified through block ')+fmt(end)+'.';
        report={...report,state:issue?.state||(waiting?'indexing':n?'following':'ready'),
          message:issue?issue.name+' · '+issue.message:message+(checkedLookups?' Indexes checked.':'')};
      }catch(e){
        if(!signal.aborted){
          sources=[];runs=[];
          for(const r of selected.keys()){r.watch=null;r.state='error';r.message=reason(e);}
          report={...report,state:'error',message:reason(e)};
        }else if(report.state==='indexing')report={...report,state:'stopped',message:'Indexing stopped.'};
      }finally{
        await releaseShare(batch);
        job=null;
        if(batch.dirty&&!dead)published();
        if(!dead&&(batch.reload||signal.aborted||report.state==='error'))await refresh();
        notify();
      }
    }
    async function followTip(){
      while(!dead&&!job&&(!doc.hidden||remote||service)&&watching().length&&height(tipNow?.height)){
        const pending=new Map();
        for(const r of watching())if(!caughtUp(r))
          pending.set(r,{from:r.to+1,to:tipNow.height,to_hash:tipNow.hash,cap:false,follow:true,keep:r.keep,owner:r.owner});
        if(!pending.size)break;
        await run(pending,true);
      }
    }
    function headerFields(policy,save){
      if(dead)return;
      if(save)saveHeaders=save;
      const ok=policy?.enabled===true&&height(policy.through)&&hash(policy.block_hash)&&
        (!tipNow||policy.through<tipNow.height||policy.through===tipNow.height&&(!tipNow.hash||policy.block_hash===tipNow.hash));
      const anchor=ok?policy.through+':'+policy.block_hash:'';
      const mode=policy?.offline?'Offline':policy?.paused?'Paused':policy?.live===false?'Once':'';
      const changed=headerPolicy?.armed!==policy?.armed||headerPolicy?.live!==policy?.live;
      headerPolicy=policy;
      if(!changed&&headerAnchor===anchor&&headerMode===mode)return;
      headerAnchor=anchor;headerMode=mode;
      headerRange=ok?[{from:0,to:policy.through}]:[];
      notify();
    }
    // This source has its own durable worker. Never include it in a Table
    // draft, source permission, field retention review or Play range.
    async function setHeaders(action){
      if(dead||headerPending||!headerPolicy||!saveHeaders)return;
      headerPending=true;notify();
      try{
        const next=await saveHeaders(action);
        if(typeof next?.armed!=='boolean'||typeof next.live!=='boolean')throw Error('Check Block Headers status and try again.');
        // The control receipt is intent only. Keep the latest checked range.
        if(headerPolicy)headerFields({...headerPolicy,armed:next.armed,live:next.live,offline:next.offline,paused:next.paused});
      }finally{headerPending=false;notify();}
    }
    async function start(options={}){
      if(dead||job||watching().length||remotePending||managed()&&remote.state==='paused')return;
      if(doc.hidden&&!service)return say('stopped','Open this tab before starting a run.');
      if(!enabled().length)return say('error','Arm a field first.');
      let selected;
      try{selected=selection(options);}
      catch(e){return say('error',reason(e));}
      await run(selected,false);
      await followTip();
    }
    function stop(message='Indexing stopped. Completed chunks are kept.',explicit=true){
      if(!arguments.length&&!job&&!watching().length&&managed())return control('cancel');
      if(job&&explicit)job.cancelRaw=true;
      if(job)void releaseShare(job);
      if(!job&&!watching().length)return;
      for(const r of rows.values())if(active(r)||r.watch){r.watch=null;r.state='stopped';r.message=message;}
      job?.ctrl.abort();say('stopped',message);
    }
    function tip(n,value){
      if(dead)return;
      const lost=!height(n)||value&&!hash(value)||tipNow&&(n<tipNow.height||
        n===tipNow.height&&value&&tipNow.hash&&value!==tipNow.hash)||
        watching().some(r=>n<r.to||n===r.to&&value&&r.last!==value);
      tipNow=height(n)&&(!value||hash(value))?{height:n,hash:value}:null;
      if(lost){
        headerRange=[];headerAnchor='';
        reader?.abort();reader=null;
        sources=[];runs=[];nativeBodies=[];localFiles=[];planCache=null;verified.clear();
        workbook.historyDisplay?.clear();
        stop('The selected chain changed. Check the range before starting again.',false);
        recheck();notify();return;
      }
      return followTip();
    }
    const leave=()=>stop('Indexing paused. Press Start to verify and continue.',false);
    // Older servers needed the tab to manage Live. On current servers
    // visibility is never a command, including across a process restart.
    const hide=()=>{
      if(!doc.hidden)void followTip();
      else if(!remote&&!service&&(!job||job.live.size||watching().length))leave();
    };
    doc.addEventListener('visibilitychange',hide);
    win.addEventListener('pagehide',leave);
    function destroy(){
      dead=true;stop(undefined,false);reader?.abort();
      doc.removeEventListener('visibilitychange',hide);
      win.removeEventListener('pagehide',leave);
    }
    // A tab may display a calculation only as checked if this exact
    // receipt was verified and is still attached to the saved source.
    const replayed=revision=>runs.some(item=>item?.state==='ready'&&item.revision===revision&&
      verified.get(identity(item))===revision&&sources.some(source=>bound(item,source)));
    // Timeline has a single source lane even if every header column is hidden.
    const headerView=()=>({coverage:headerRange,mode:headerMode,armed:!!headerPolicy?.armed,live:!!headerPolicy?.live,
      offline:!!headerPolicy?.offline,pending:headerPending,
      available:!!saveHeaders&&typeof headerPolicy?.armed==='boolean'&&typeof headerPolicy?.live==='boolean'});
    function retentionSelection(ids){
      const tracks=[],results=[],members={};
      for(const id of ids){
        const row=rows.get(id);
        if(row?.book){
          for(const r of savedRuns(row)){
            results.push(r.id);
            if(row.child)(members[r.id]??=[]).push(row.name);
          }
        }
        else if(id==='source.block'||row?.column||row?.locator||row?.coin)tracks.push(id);
      }
      return {tracks:[...new Set(tracks)],results:[...new Set(results)],...(Object.keys(members).length?{members}:{})};
    }
    return {sync,admitting:()=>remotePending,rawTrack,storedRaw,availableBlocks,availableRanges,localInputs,arm,live,start,stop,control,headerFields,headerView,setHeaders,hasWork,state,status,tip,refresh,destroy,replayed,receiptProof,retentionSelection};
  }
  host.GatewayTableTrackJobs={create,childSlice,historyIssue,historyLiveIssue,isolate,matchesRecipe,matchesHistory};
})(typeof window==='undefined'?globalThis:window);
