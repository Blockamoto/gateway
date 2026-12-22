'use strict';
// An Indexes row is a deliberate lookup over saved rows. Merely visiting
// the tab or a global hierarchy view must never submit a build request.
(function(host){
  const number=n=>Number(n).toLocaleString('en-US');
  const bytes=n=>n<1024?number(n)+' B':n<1048576?(n/1024).toFixed(1)+' KiB':(n/1048576).toFixed(1)+' MiB';
  const bounds=s=>number(s.from)+(s.to!==s.from?'–'+number(s.to):'');
  const coverage=s=>s.coverage||[{from:s.from,to:s.to}];
  // Source manifests are indivisible. Marks scope the review and select
  // overlapping manifests, but never pretend a hole in a key column is local.
  function reviewPlan(range,keys,inputs){
    const normalize=host.GatewayIndexTimeline.normalizeRanges;
    const inside=r=>r.to>=range.from&&r.from<=range.to;
    const clip=r=>({from:Math.max(range.from,r.from),to:Math.min(range.to,r.to)});
    const local=normalize(keys.filter(inside).map(clip));
    const available=normalize(inputs.filter(inside).map(clip));
    const other=[],missing=[];
    let at=range.from,i=0;
    for(const key of [...local,{from:range.to+1,to:range.to}]){
      while(at<key.from){
        while(i<available.length&&available[i].to<at)i++;
        const part=available[i];
        const here=part&&part.from<=at;
        const to=Math.min(key.from-1,here?part.to:part?part.from-1:range.to);
        (here?other:missing).push({from:at,to});
        at=to+1;
      }
      at=key.to+1;
    }
    return {local,other,missing};
  }
  const ranges=items=>items.slice(0,5).map(bounds).join(', ')+(items.length>5?' and '+number(items.length-5)+' more':'');
  function create({api,doc,node,button,tracks,makeRow,branch,attachLane,showTable,redraw,layout,jobs}){
    if(!api)return;
    const rows=new Map(),cache=new Map();
    let generation=0,timer,probe,active,operation;
    const box=node('dialog',null,'tf-live-editor tf-index-options');
    box.id='tf-track-index-dialog';
    const title=node('h2'),context=node('p'),state=node('p'),list=node('div',null,'tf-index-ranges');
    title.id='tf-track-index-title';box.setAttribute('aria-labelledby',title.id);
    state.setAttribute('role','status');
    const plan=node('div',null,'tf-index-plan');
    const actions=node('div',null,'tf-move-actions');
    const close=button(null,'Close',()=>box.close());
    const tab=button(null,'Open in Table',()=>{box.close();showTable();api.openTrack?.(active.id);});
    const live=button(null,'',()=>setLive());
    const cancel=button(null,'Stop build',()=>operation?.abort());
    const build=button(null,'Build locally',()=>runBuild());
    actions.append(close,cancel,tab,live,build);
    box.append(title,context,plan,list,state,actions);doc.body.append(box);
    box.onclose=()=>{operation?.abort();operation=null;refresh();};
    function update(d,sources){
      const r=rows.get(d.id);
      if(!r)return;
      cache.set(d.id,sources);
      const ready=sources.filter(s=>s.index?.state==='ready');
      const checked=host.GatewayIndexTimeline.normalizeRanges(ready.flatMap(coverage));
      const pending=host.GatewayIndexTimeline.normalizeRanges(sources.filter(s=>s.index&&s.index.state!=='ready').flatMap(coverage));
      const size=sources.reduce((n,s)=>n+(s.index?.bytes||0),0);
      const status=sources.some(s=>s.index?.state==='damaged')?'Check':
        sources.some(s=>s.index?.state==='updating')?'Building':ready.length?bytes(size):sources.length?'Build':'Review';
      r.row.dataset.state=ready.length?'ready':'empty';
      r.review.textContent=status;
      r.review.title='Review '+d.name+' · '+number(ready.length)+' of '+number(sources.length)+' checked sources · '+bytes(size)+' of lookup data';
      r.live.title=(d.automatic?'Live on':'Live off')+' · follows saved '+d.label+' rows';
      r.live.checked=d.automatic;
      r.live.setAttribute('aria-checked',String(d.automatic));
      const def=r.definition;
      def.coverage=checked.map(x=>({start_height:x.from,end_height:x.to}));
      def.pending=pending;def.armed=d.automatic;
      def.epoch=(def.epoch||0)+1;
      redraw();
    }
    async function inspect(d,signal,all=false){
      const info=await api.describe(d.id,signal),sources=[];
      for(const s of info.sources){
        if(s.deferred&&!all)continue;
        const row=s.deferred?await api.resolve(d.id,s,signal):s;
        if(row?.table&&row?.field)sources.push(row);
      }
      signal.throwIfAborted();
      update(d,sources);
      return {sources,message:info.message};
    }
    function refresh(){
      clearTimeout(timer);
      if(!rows.size||box.open)return;
      timer=setTimeout(async()=>{
        if(probe)return;
        const ctl=probe=new AbortController(),version=generation;
        try{
          for(const d of api.list()){
            if(version!==generation||box.open)break;
            try{await inspect(d,ctl.signal);}
            catch(e){const r=rows.get(d.id);if(r&&!ctl.signal.aborted){update(d,[]);r.review.title=e.message;}}
          }
        }finally{probe=null;if(version!==generation)refresh();}
      },180);
    }
    function mount(parent){
      rows.clear();generation++;probe?.abort();
      const defs=api.list();
      const children=branch(parent,'indexes',0,'Indexes',defs.length);
      const top=tracks.get('indexes');
      top.toggle.title='Indexes · '+number(defs.length)+' user-defined lookups';
      top.title.append(button('track-new-index','+',()=>{showTable();api.openTrack?.();},'Add index in Table','tf-track-manage tf-new-lookup'));
      top.lane.append(node('span',defs.length?'Search keys and row references':'Choose a field to add a lookup'));
      for(const d of defs){
        const r=makeRow(children,1);
        r.row.dataset.indexTrack=d.id;
        const label=button(null,d.name,()=>{showTable();api.openTrack?.(d.id);},'Open '+d.name+' in Table','tf-track-name');
        r.review=button(null,'Review',()=>review(d),'Review saved ranges','tf-track-manage');
        r.review.setAttribute('aria-haspopup','dialog');
        r.live=layout.switchButton('live','Live '+d.name);
        r.live.classList.add('tf-live');r.live.onclick=()=>review(d);
        r.title.append(label,r.review,r.live);
        attachLane(r,'index.'+d.id,d.name);
        rows.set(d.id,r);update(d,cache.get(d.id)||[]);
      }
      refresh();
    }
    const busy=on=>{
      build.disabled=live.disabled=tab.disabled=on;
      cancel.hidden=!on;close.disabled=on;
      for(const b of list.querySelectorAll('button'))b.disabled=on;
    };
    function preview(sources){
      plan.replaceChildren();
      const marks=layout.markedRange?.(),headers=jobs?.headerView?.().coverage||[];
      const from=marks?.in??0,to=marks?.out??headers.at(-1)?.to;
      if(marks?.valid===false||!Number.isSafeInteger(to)||to<from){
        plan.append(node('p',marks?.reason||'No checked header range yet. Only saved rows are available.'));
        return marks?.valid===false?[]:sources;
      }
      const headerOnly=active.group==='headers'||['blocks.height','blocks.block_hash'].includes(active.track);
      const inputs=headerOnly?headers:[...jobs.state('source.block').coverage,...(jobs.availableRanges?.()||[]),...(jobs.localInputs?.(active.track)||[])];
      const {local,other,missing}=reviewPlan({from,to},sources.flatMap(coverage),inputs);
      plan.append(node('strong','Blocks '+bounds({from,to})));
      for(const [label,spans] of [['Saved keys',local],['Save field from local data first',other],['May need download',missing]]){
        if(spans.length)plan.append(node('p',label+' · '+ranges(spans)));
      }
      const chosen=sources.filter(s=>coverage(s).some(x=>x.to>=from&&x.from<=to));
      if(chosen.some(s=>s.from<from||s.to>to))
        plan.append(node('p','Lookups cover whole saved ranges. Some extend past the marks.'));
      return chosen;
    }
    function details(sources,message){
      active.sources=sources;
      active.selected=preview(sources);
      list.replaceChildren();
      context.textContent=active.label+' · '+(active.automatic?'Live follows new saved rows.':'Manual builds only.')+
        ' This lookup uses saved keys and row references. Existing fields stay in place.';
      for(const s of sources){
        const row=node('div',null,'tf-index-range');
        row.append(node('span',ranges(coverage(s))+' · '+s.kind+' · '+(s.index?s.index.state+' · '+bytes(s.index.bytes||0):'Local rows available')));
        if(s.index)row.append(button(null,'Remove…',()=>confirmRemoval(s,row),'Remove this lookup only','tf-remove-lookup'));
        list.append(row);
      }
      live.textContent=active.automatic?'Turn off Live':'Turn on Live';
      build.hidden=!active.selected.some(s=>!s.index||['stale','updating'].includes(s.index.state));
      state.textContent=message||(active.selected.length?
        'Build uses the saved ranges in this selection. No blocks will be downloaded.':
        'No checked local rows. Select '+active.label+' under Blocks and review its range before Play.');
      busy(false);
    }
    async function perform(task){
      if(operation)return;
      const ctl=operation=new AbortController();
      busy(true);
      try{await task(ctl.signal);}
      catch(e){
        if(operation===ctl)state.textContent=ctl.signal.aborted?'Stopped. Committed ranges are safe. Reopen to check progress.':e.message;
      }finally{if(operation===ctl){operation=null;busy(false);}}
    }
    function review(d){
      if(box.open)return;
      active={...d,sources:[]};probe?.abort();
      title.textContent=d.name;list.replaceChildren();plan.replaceChildren();
      context.textContent='Checking saved sources…';state.textContent='';build.hidden=true;
      box.showModal();close.focus();
      perform(async signal=>{
        const info=await inspect(d,signal,true);
        details(info.sources,info.message);
      });
    }
    function runBuild(){
      perform(async signal=>{
        for(const [i,s] of active.sources.entries()){
          if(!active.selected.includes(s)||['ready','damaged'].includes(s.index?.state))continue;
          const update=text=>{state.textContent='Source '+(i+1)+' of '+active.sources.length+' · '+text;};
          update('Building lookup…');
          active.sources[i]=await api.build(active.id,s,signal,update);
        }
        update(active,active.sources);details(active.sources,'Selected local ranges checked. Review any damaged ranges in Table.');
      });
    }
    function setLive(){
      perform(async signal=>{
        const next=!active.automatic;
        const d=await api.save({...active,automatic:next},signal,active.sources);
        api.changedRows();box.close();reviewAfterClose(d);
      });
    }
    function reviewAfterClose(d){
      // The committed recipe refreshes the Timeline in the same tab.
      layout.notice?.(d.name+' · Live '+(d.automatic?'on for future field saves.':'off. Existing lookup data is unchanged.'));
    }
    function confirmRemoval(s,row){
      const keep=button(null,'Cancel',()=>details(active.sources));
      const drop=button(null,'Remove lookup',()=>perform(async signal=>{
        await api.dropLookup(active.id,s,signal);
        const info=await inspect(active,signal,true);
        details(info.sources,'Lookup removed. Saved rows are unchanged.');
      }),null,'tf-rc9-danger');
      row.replaceChildren(node('span','Remove '+bytes(s.index.bytes||0)+' for blocks '+bounds(s)+'? Rebuild to restore indexed search.'),keep,drop);
      keep.focus();
    }
    api.subscribe(refresh);
    return {mount,refresh};
  }
  host.GatewayIndexTracks={create,reviewPlan};
})(typeof window==='undefined'?globalThis:window);
