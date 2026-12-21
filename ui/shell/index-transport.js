'use strict';
window.GatewayIndexTransport = (() => {
  const integer = n => Number.isSafeInteger(n) && n >= 0;
  const hash = s => typeof s === 'string' && /^[0-9a-f]{64}$/i.test(s);
  const copy = value => value === undefined ? undefined : JSON.parse(JSON.stringify(value));
  function stagedProgressText(progress) {
    if(!integer(progress?.staged_blocks)||progress.staged_blocks===0||!integer(progress.staged_height))return '';
    const number=value=>value.toLocaleString('en-GB'),durable=hash(progress.commitment)&&integer(progress.height)?'Committed through block '+number(progress.height):'No committed checkpoint yet';
    return durable+'. Staged '+number(progress.staged_blocks)+(progress.staged_blocks===1?' block':' blocks')+' through '+number(progress.staged_height)+(integer(progress.staged_records)?' · '+number(progress.staged_records)+' records':'')+(integer(progress.staged_bytes)?' · '+number(progress.staged_bytes)+' bytes':'')+'; staged data is not yet committed.'+(integer(progress.logical_batch_from)&&integer(progress.logical_batch_to)?' Logical batch '+number(progress.logical_batch_from)+'–'+number(progress.logical_batch_to)+'. Run boundaries and staging limits may flush it earlier.':'');
  }
  const outputPoint = text => {
    const match = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.bitcoin)?$/.exec(String(text || ''));
    if (!match) return null;
    const values = match.slice(1).map(Number);
    return values.every(integer) ? {outputIndex:values[0],txIndex:values[1],height:values[2]} : null;
  };
  function point(value) {
    if (!value || typeof value !== 'object') return null;
    if (value.resource === 'address' || value.kind === 'address') return null;
    if (value.resource === 'sat' || value.kind === 'sat') {
      const location = value.location, pos = outputPoint(location?.output_coordinate);
      if (!pos || !integer(location?.offset) || !value.snapshot || !['unspent','currently_unspent','genesis_unspendable'].includes(location.state)) return null;
      return {...pos,kind:'satpoint',satOffset:location.offset,sat_number:value.sat_number,
        address:location.offset+'.'+location.output_coordinate+'.bitcoin',label:integer(value.sat_number)?value.sat_number+'.sat':location.output_coordinate,
        block_hash:hash(location.block_hash)?location.block_hash:null,snapshot:copy(value.snapshot)};
    }
    if (!integer(value.height)) return null;
    const result = {kind:value.kind || 'block',height:value.height,address:value.address || value.height+'.bitcoin'};
    for (const [key,alias] of [['txIndex','tx_index'],['inputIndex','input_index'],['outputIndex','output_index'],['satOffset','sat_offset']]) {
      const n = value[key] ?? value[alias];
      if (integer(n)) result[key] = n;
    }
    const fields={block:[],transaction:['txIndex'],input:['txIndex','inputIndex'],output:['txIndex','outputIndex'],satpoint:['txIndex','outputIndex','satOffset']}[result.kind];
    if(!fields||fields.some(key=>!integer(result[key])))return null;
    if (hash(value.block_hash || value.metadata?.block_hash)) result.block_hash = value.block_hash || value.metadata.block_hash;
    if (value.snapshot) result.snapshot = copy(value.snapshot);
    return result;
  }
  function compare(a,b) {
    if (!a || !b) return null;
    if (a.height !== b.height) return Math.sign(a.height-b.height);
    if (hash(a.block_hash) && hash(b.block_hash) && a.block_hash !== b.block_hash) return null;
    if (integer(a.txIndex) && integer(b.txIndex) && a.txIndex !== b.txIndex) return Math.sign(a.txIndex-b.txIndex);
    if ((integer(a.inputIndex) && integer(b.outputIndex)) || (integer(a.outputIndex) && integer(b.inputIndex))) return null;
    for (const field of ['inputIndex','outputIndex','satOffset']) if (integer(a[field]) && integer(b[field]) && a[field] !== b[field]) return Math.sign(a[field]-b[field]);
    return 0;
  }
  function project(marks) {
    const first=marks?.in, last=marks?.out, order=first&&last?compare(first,last):0;
    if (first&&last&&order===null) return {valid:false,reason:'The marked positions belong to incompatible coordinate or block contexts.'};
    if (first&&last&&order>0) return {valid:false,reason:'In must precede Out. Clear or move a boundary.'};
    return {valid:true,in:first?.height??null,out:last?.height??null,
      ...(hash(first?.block_hash)?{in_hash:first.block_hash}:{}),...(hash(last?.block_hash)?{out_hash:last.block_hash}:{})};
  }
  const owner = id=>id;
  const processingAvailable=definition=>!!definition?.buildable&&!definition.locked;
  const safeReason=value=>value;
  const baseTrack=id=>id==='headers'||id==='blocks'||id==='block-height';
  function visibleSnapshot(value={}) {
    const id=row=>row?.index||row?.definition||row?.id;
    const rows=list=>(list||[]).filter(row=>baseTrack(id(row))&&!row.recipe);
    const validRecipe=c=>c?.recipe===true&&typeof c.index==='string'&&!baseTrack(c.index);
    const requestRows=list=>(list||[]).filter(c=>baseTrack(id(c))&&!c.recipe||validRecipe(c));
    const cleanRequest=request=>request&&{...request,consumers:requestRows(request.consumers)};
    const cleanJob=job=>job&&{...job,outputs:(job.outputs||[]).filter(baseTrack),consumers:rows(job.consumers),progress:rows(job.progress)};
    const saved=value.run?.run,runRecipeIDs=new Set((saved?.request?.consumers||[]).filter(validRecipe).map(c=>c.index));
    const run=value.run&&{...value.run,prepared:cleanRequest(value.run.prepared),run:saved&&{
      ...cleanJob(saved),consumers:(saved.consumers||[]).filter(c=>baseTrack(id(c))||runRecipeIDs.has(id(c))),
      hidden_processing_unavailable:(saved.request?.consumers||[]).some(c=>c.armed&&!validRecipe(c)&&!baseTrack(c.index)),request:cleanRequest(saved.request)}};
    return {...value,definitions:rows(value.definitions).map(d=>d.id==='headers'&&d.name==='Headers'?{...d,name:'Block Headers'}:d),providers:rows(value.providers),instances:rows(value.instances),live:rows(value.live),browse:rows(value.browse),jobs:rows(value.jobs).map(cleanJob),job:baseTrack(id(value.job))?cleanJob(value.job):null,run,timeline:value.timeline&&{...value.timeline,tracks:rows(value.timeline.tracks)}};
  }
  function includeConsumer(c,definitions,recipes=[]){
    if(c.recipe)return !baseTrack(c.index)&&recipes.some(d=>d.id===c.index&&d.runnable===true);
    return baseTrack(c.index)&&(definitions||[]).some(d=>d.id===c.index&&processingAvailable(d));
  }
  function executionRequest(request,intent,definitions,recipes=[]) {
    if(intent&&intent!=='play')throw Error('Use Play to start the selected Arm and Live choices.');
    if((request?.consumers||[]).some(c=>!includeConsumer(c,definitions,recipes)))throw Error('Select a track from the active timeline.');
    return copy(request);
  }
  function rangePolicy(definition, progress) {
    if (!definition) return null;
    const mode=progress?.range_mode||'contiguous_append';
    const origin=integer(progress?.origin_height)?progress.origin_height:mode==='complete_prefix'&&integer(definition.start_height)?definition.start_height:null;
    const next=integer(progress?.next_required_height)?progress.next_required_height:null;
    const text=mode==='complete_prefix'?'Requires continuous state from '+(origin===0?'genesis (block 0)':integer(origin)?'declared origin block '+origin:'its declared origin')+'. '+(integer(next)?'Next required block '+next+'. ':'')+'An arbitrary In cannot replace the required prefix; no earlier history is fetched automatically.':mode==='snapshot_projection'?'Projects one complete saved UTXO checkpoint. In/Out do not select output-creation history.':mode==='sparse'?'Supports independent saved creation ranges. Unscanned gaps remain unknown.':'A fresh store may begin at an allowed In. An existing contiguous store resumes its exact next block; it cannot silently jump a gap or prepend history.';
    return {mode,origin,next,text};
  }
  // The planner supplies origins, saved frontiers and actual admitted bounds.
  // A height can be relevant to several tracks; render it once with all of
  // its reasons instead of maintaining a hard-coded list of index origins.
  function startReviewChoices(plan, request) {
    const groups=new Map(),selected=new Set((request?.consumers||[]).filter(c=>c.armed).map(c=>c.index));
    const end=integer(request?.out)?request.out:integer(plan?.target_height)?plan.target_height:null;
    const add=(height,id,kind)=>{if(!integer(height)||kind!=='Your In point'&&integer(end)&&height>end)return;let g=groups.get(height);if(!g)groups.set(height,g={height,tracks:new Map(),marked:false});if(kind==='Your In point')g.marked=true;else if(id){let kinds=g.tracks.get(id);if(!kinds)g.tracks.set(id,kinds=new Set());kinds.add(kind);}};
    add(0,null,'genesis');
    if(integer(request?.in))add(request.in,null,'Your In point');
    for(const p of plan?.consumers||[]){if(!selected.has(p.index))continue;add(p.origin_height,p.index,'origin');add(p.next_required_height,p.index,integer(p.height)&&hash(p.commitment)?'next after saved checkpoint':'next required');add(p.from,p.index,'planned start');}
    return [...groups.values()].sort((a,b)=>a.height-b.height).map(g=>({height:g.height,marked:g.marked,tracks:[...g.tracks].map(([index,kinds])=>({index,kinds:[...kinds]}))}));
  }
  function startReviewOutcome(p, selectedIn) {
    if(p.state==='complete'||p.state==='completed')return integer(p.from)&&integer(p.to)&&p.from>p.to?'Starts later':'Already covered';
    if(p.requires_lead_in||['needs_prerequisite','blocked','rebuild_required','failed'].includes(p.state)||p.admission_state==='blocked')return p.requires_lead_in?'Needs earlier state':'Blocked';
    if(p.state==='preparing_evidence')return 'Preparing evidence';
    if(integer(selectedIn)&&integer(p.from)&&p.from>selectedIn)return 'Starts later';
    if(p.state==='waiting_for_consumer'||p.state==='waiting')return 'Waiting for prerequisite';
    return 'Ready';
  }
  function headerControlState(network,timeline={}) {
    const known=typeof network?.enabled==='boolean',headers=network?.headers||{},state=headers.header_state||timeline.header_state||'unknown';
    if(!known)return {enabled:false,disabled:false,action:'resume',state:'unknown',label:'Enable independent header synchronization',description:'The current Header Live policy is unavailable in this view. Activate to request the independent header mirror. Outbound networking must be enabled separately. Saved headers remain available.'};
    const offline=network.enabled===false,paused=network.headers_user_paused===true||state==='paused',enabled=!offline&&!paused,optional=paused&&network.headers_user_paused!==true&&/Core|optional mirroring|mirroring is optional/i.test(headers.message||'');
    const label=offline?'Header synchronization unavailable: outbound networking disabled':paused?'Resume header synchronization':'Pause header synchronization';
    let description=offline?'Outbound networking is disabled. Enable it in Settings to use Header Live. Saved headers remain available.':optional?'Independent header mirroring is optional while Core supplies chain authority. Resume enables the independent mirror.':paused?'Independent header synchronization is paused. Saved headers remain available.':'Independent header synchronization is enabled. Progress and peer freshness are reported separately.';
    if(enabled&&state==='waiting')description+=' Waiting for an available Bitcoin peer or a stronger checked chain.';
    else if(enabled&&['connecting','bootstrap','syncing'].includes(state))description+=' Current activity: '+state+'.';
    if(headers.message)description+=' '+headers.message;
    if(headers.error)description+=' Synchronization error: '+headers.error;
    return {enabled,disabled:offline,action:paused||offline?'resume':'pause',state:offline?'offline':state,label,description};
  }
  function mount({document:doc,root,timeline,api,refresh,notify,getSnapshot,inspect}) {
    const win=doc.defaultView, el=(tag,text,cls)=>{const node=doc.createElement(tag);if(text!==undefined)node.textContent=text;if(cls)node.className=cls;return node;};
    const toolbar=el('section',undefined,'timeline-transport');toolbar.id='timeline-transport';toolbar.setAttribute('aria-label','Indexing transport');
    const actions=el('div',undefined,'timeline-transport-actions'),navigation=el('div',undefined,'timeline-step-controls'),markActions=el('div',undefined,'timeline-mark-controls');
    const button=(text,title,action)=>{const b=el('button',text);b.type='button';b.title=title;b.setAttribute('aria-label',title);b.onclick=action;return b;};
    const symbols={play:'<path d="M6 3 21 12 6 21Z" fill="currentColor" stroke="none"/>',record:'<circle cx="12" cy="12" r="7" fill="currentColor" stroke="none"/>',live:'<circle cx="12" cy="12" r="2" fill="currentColor"/><path d="M8 7a7 7 0 0 0 0 10m8-10a7 7 0 0 1 0 10M5 4a11 11 0 0 0 0 16M19 4a11 11 0 0 1 0 16"/>',pause:'<path d="M7 5v14M17 5v14" stroke-width="4"/>',stop:'<path d="M5 5h14v14H5Z" fill="currentColor" stroke="none"/>',previous:'<path d="m15 5-7 7 7 7"/>',next:'<path d="m9 5 7 7-7 7"/>',skipPrevious:'<path d="M5 5v14m13-14-8 7 8 7"/>',skipNext:'<path d="M19 5v14M6 5l8 7-8 7"/>',up:'<circle cx="10" cy="10" r="7.5"/><path d="m15.5 15.5 6 6M6.5 10h7"/>',down:'<circle cx="10" cy="10" r="7.5"/><path d="m15.5 15.5 6 6M6.5 10h7M10 6.5v7"/>',in:'<path d="M5 4v16m0-8h14m-5-5 5 5-5 5"/>',out:'<path d="M19 4v16m0-8H5m5-5-5 5 5 5"/>',handles:'<path d="M4 4v16M20 4v16M5 12h14m-9-4-4 4 4 4m4-8 4 4-4 4"/>',clearIn:'<path d="M5 4v16m0-8h6m3-5 7 10m0-10-7 10"/>',clearOut:'<path d="M19 4v16m0-8h-6M3 7l7 10m0-10L3 17"/>',clear:'<path d="M4 4v16M20 4v16M8 8l8 8m0-8-8 8"/>'};
    symbols.historyBack='<path d="M20 12H4m7-7-7 7 7 7"/>';symbols.historyForward='<path d="M4 12h16m-7-7 7 7-7 7"/>';
    // Pair the engraved dies so opposite directions share the same proportions.
    const mirror=shape=>'<g transform="translate(24 0) scale(-1 1)">'+shape+'</g>';
    const bezel='<path d="M12 1v2m0 18v2M1 12h2m18 0h2"/><circle cx="12" cy="12" r="9"/>';
    const post='<path d="M3 3h4M5 3v18m-2 0h4"/>';
    const engraved={
      play:symbols.play,
      pause:bezel+'<path d="M9.5 8v8m5-8v8" stroke-width="2.5"/>',
      stop:bezel+'<path d="M8 8h8v8H8Z"/>',
      record:'<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4" fill="currentColor"/>',
      live:'<path d="M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14M8 8a6 6 0 0 0 0 8m8-8a6 6 0 0 1 0 8"/><path d="m12 8 2 4-2 4-2-4Z" fill="currentColor" stroke="none"/>',
      previous:'<path d="M16 4 7 12l9 8M7 12h6"/><circle cx="17" cy="12" r="1.5"/>',
      skipPrevious:post+'<path d="m19 4-9 8 9 8m-9-8h9"/>',
      up:symbols.up, down:symbols.down,
      historyBack:'<path d="M10 5 3 12l7 7M3 12h14"/><circle cx="19" cy="12" r="2"/>',
      in:post+'<path d="M5 12h16m-6-6 6 6-6 6"/>',
      handles:post+mirror(post)+'<path d="M5 12h4l3-4 3 4-3 4-3-4m6 0h4"/>',
      clearIn:post+'<path d="M5 12h4m3-5 9 10m0-10-9 10"/>',
      clear:post+mirror(post)+'<path d="m9 8 6 8m0-8-6 8"/>',
      status:bezel+'<path d="M10 11h2v6m-2 0h4M12 7v.6" stroke-width="2"/>'
    };
    for(const [right,left] of Object.entries({next:'previous',skipNext:'skipPrevious',historyForward:'historyBack',out:'in',clearOut:'clearIn'}))engraved[right]=mirror(engraved[left]);
    const artwork=(symbol,standard)=>'<g class="timeline-standard">'+standard+'</g><g class="timeline-engraving" display="none" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round">'+engraved[symbol]+'</g>';
    const svg=symbol=>'<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">'+artwork(symbol,symbols[symbol])+'</svg>';
    function iconButton(symbol,label,title,action){const b=button('',label,action);b.className='timeline-transport-icon';b.title=title;b.innerHTML=svg(symbol);return b;}
    function trackSwitch(type,name){const input=button('',name,()=>{input.indeterminate=false;input.checked=!input.checked;input.dispatchEvent(new win.Event('change',{bubbles:true}));});input.className='timeline-track-switch';input.dataset.switch=type;input.setAttribute('aria-pressed','false');input.innerHTML=svg(type==='arm'?'record':'live');let checked=false,mixed=false;const paint=()=>{input.setAttribute('aria-pressed',mixed?'mixed':String(checked));input.dataset.active=String(checked);};Object.defineProperty(input,'checked',{get:()=>checked,set:value=>{checked=!!value;paint();}});Object.defineProperty(input,'indeterminate',{get:()=>mixed,set:value=>{mixed=!!value;paint();}});return {label:input,input};}
    let consumers=new Map(),marks={in:null,out:null},lastPoint=null,hasResource=false,snapshot={},runState=null,initialized=false,dirty=false,busy=false,review=null,feedback='',handles=true,saveVersion=0,savedVersion=0,saveTail=Promise.resolve(),dead=false,lastPlan=null,lastMarksSignature='',startPrompt=null;const admissionTargets=new Map(),admissionFeedback=new Map();
    const fieldControls=()=>timeline.tableControls?.();
    const start=iconButton('play','Start indexing','Review start boundaries and requirements for the selected tracks. A marked Out remains a hard limit.',()=>fieldControls()?fieldControls().review():act('play')),
      pause=iconButton('pause','Pause indexing','Pause the active indexing run after its current safe transition.',()=>fieldControls()?.stats().managed?fieldControls().control('pause'):act('pause')),
      resume=iconButton('play','Resume indexing','Resume the saved indexing run with its admitted range and Live choices unchanged.',()=>fieldControls()?.stats().managed?fieldControls().control('resume'):act('resume')),
      stop=iconButton('stop','Stop indexing','Cancel the run while retaining committed data.',()=>{const controls=fieldControls();const s=controls?.stats();if(s?.busy||s?.following||s?.managed)controls.stop();else act('cancel');});
    start.id='timeline-run-start';pause.id='timeline-run-pause';resume.id='timeline-run-resume';stop.id='timeline-run-stop';actions.append(start,pause,resume,stop);
    for(const [type,amount,symbol,title]of [['skip',-1,'skipPrevious','Previous ruler notch'],['step',-1,'previous','Previous item'],['step',1,'next','Next item'],['skip',1,'skipNext','Next ruler notch']]){const b=iconButton(symbol,title,title,()=>type==='skip'?timeline.skipNotch?.(amount):timeline.step(amount));b.dataset[type]=String(amount);navigation.append(b);}
    const parentButton=iconButton('up','Return to parent','Zoom out to the parent level or full chain (Up / Escape).',()=>timeline.ascend()),exploreButton=iconButton('down','Explore focused item','Zoom in on the focused item (Down / Enter).',()=>timeline.zoomIntoFocus());navigation.append(parentButton,exploreButton);
    const compactHost=root.querySelector('.timeline-compact-label'),historyControls=el('div',undefined,'timeline-history-controls');historyControls.hidden=true;
    let historyHost=win;try{if(win.parent!==win&&win.parent.location.origin===win.location.origin)historyHost=win.parent;}catch{}
    function traverseHistory(direction){timeline.cancelPendingNavigation?.();if(historyHost.GatewayResourceHistory)historyHost.GatewayResourceHistory.go(direction<0?'back':'forward');else if(win.parent===win)win.history.go(direction);}
    const historyBack=iconButton('historyBack','Back','Back through resource navigation history; does not step blocks.',()=>traverseHistory(-1)),historyForward=iconButton('historyForward','Forward','Forward through resource navigation history; does not step blocks.',()=>traverseHistory(1));historyBack.id='timeline-history-back';historyForward.id='timeline-history-forward';historyControls.append(historyBack,historyForward);
    function paintHistory(){const state=historyHost.GatewayResourceHistory?.state();historyBack.disabled=state?!state.back:win.parent!==win;historyForward.disabled=state?!state.forward:win.parent!==win;}
    historyHost.addEventListener('gateway:resource-history',paintHistory);
    function placeCompactControls(){
      const compact=root.dataset.timelineCollapsed==='true'&&compactHost;
      if(compact){
        if(start.parentElement!==compactHost)compactHost.append(start,pause,resume,stop,historyControls,navigation);
      }else{
        if(start.parentElement!==actions)actions.prepend(start,pause,resume,stop);
        if(navigation.parentElement!==toolbar)toolbar.insertBefore(navigation,markActions);
      }
      historyControls.hidden=!compact;
      paintHistory();
    }
    const markIn=iconButton('in','Set In point','Set the global In point from the focused position (I).',()=>setMark('in')),markOut=iconButton('out','Set Out point','Set the global Out point from the focused position (O). Out caps finite indexing and Live following.',()=>setMark('out')),
      showHandles=iconButton('handles','Create In and Out handles','Create or replace both global handles within the visible timeline. Drag them to adjust the shared range.',()=>{const range=timeline.createHandleRange?.();if(!range?.in||!range?.out){notify?.('The visible timeline cannot establish two separate positions. Zoom out or select a known block first.',true);return;}const candidate={in:point(range.in),out:point(range.out)};if(!candidate.in||!candidate.out||!project(candidate).valid){notify?.('The visible timeline has no valid handle range.',true);return;}marks=candidate;handles=true;changed();}),clear=iconButton('clear','Clear global range','Clear global In and Out without changing saved work.',()=>{marks={in:null,out:null};changed();});
    const clearIn=iconButton('clearIn','Clear In point','Clear only the global In point.',()=>{marks.in=null;changed();}),clearOut=iconButton('clearOut','Clear Out point','Clear only the global Out point.',()=>{marks.out=null;changed();});
    markIn.id='timeline-mark-in';markOut.id='timeline-mark-out';showHandles.id='timeline-range-handles';clear.id='timeline-clear-range';clearIn.id='timeline-clear-in';clearOut.id='timeline-clear-out';markActions.append(markIn,markOut,showHandles,clearIn,clearOut,clear);
    const readout=el('span','','timeline-range-readout');
    readout.setAttribute('aria-hidden','true'); // The toolbar already describes the complete range.
    const markLabel=p=>p.kind==='block'?'Block '+p.height.toLocaleString('en-US'):p.label||p.address;
    // Replacing identical text can re-announce the live status on every poll.
    function setText(node,value){if(node.textContent!==value)node.textContent=value;}
    const summary=el('span','','timeline-transport-description'),state=el('span','','timeline-transport-description'),signal=el('span',undefined,'timeline-transport-status'),reviewBox=el('div',undefined,'timeline-run-details');const observationAge=el('span','','timeline-observation-age');observationAge.hidden=true;observationAge.setAttribute('role','timer');summary.id='timeline-global-range';state.id='timeline-run-state';state.setAttribute('role','status');state.setAttribute('aria-live','polite');signal.id='timeline-run-status-icon';signal.tabIndex=0;signal.setAttribute('role','button');signal.onclick=()=>showStatus();signal.onkeydown=event=>{if(['Enter',' '].includes(event.key)){event.preventDefault();showStatus();}};signal.innerHTML='<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="1.8">'+artwork('status','<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v1"/>')+'</svg>';signal.hidden=true;reviewBox.id='timeline-run-details';reviewBox.hidden=false;toolbar.setAttribute('aria-describedby',summary.id+' '+state.id);
    const runPanel=el('section',undefined,'workspace-resource-panel timeline-run-panel');runPanel.id='timeline-run-panel';runPanel.hidden=true;runPanel.append(el('h2','Indexing status'),reviewBox);root.querySelector('#timeline-inspector').append(runPanel);toolbar.append(actions,navigation,markActions,signal,observationAge,readout,summary,state);const slot=root.querySelector('#timeline-transport-slot');if(slot)slot.append(toolbar);else root.querySelector('.timeline-editor').prepend(toolbar);
    const layers=new Map();
    let drag;
    const knownTrack=id=>baseTrack(id)||!!timeline.getRecipe?.(id);
    function name(id){return timeline.getRecipe?.(id)?.name||(snapshot.definitions||[]).find(item=>item.id===id)?.name||id;}
    function draftConsumer(id){
      if(!consumers.has(id))consumers.set(id,{index:id,armed:false,live:false});
      return consumers.get(id);
    }
    function request(){
      const {valid,reason,...bounds}=project(marks);
      if(!valid)throw Error(reason);
      if(!timeline.registryReady?.()&&[...consumers.values()].some(c=>c.recipe&&c.armed))throw Error('Wait for the saved recipe registry before changing the run.');
      const recipes=timeline.getRecipes?.()||[];
      const included=[...consumers.values()].filter(c=>c.recipe&&includeConsumer(c,snapshot.definitions,recipes));
      return {...bounds,consumers:included.map(c=>({index:c.index,...(c.recipe?{recipe:true}:{}),armed:!!c.armed,live:!!c.live}))};
    }
    function persistMarks(){try{win.localStorage.setItem('gateway.timeline.global-range.v1',JSON.stringify(marks));}catch{}}
    try {const saved=JSON.parse(win.localStorage.getItem('gateway.timeline.global-range.v1')||'null');if(saved)marks={in:point(saved.in),out:point(saved.out)};}catch{}
    lastMarksSignature=JSON.stringify(marks);
    let runStatusPending=false;
    function flushRunStatus(){if(runStatusPending&&!runPanel.hidden)renderRunStatus();}
    win.addEventListener('gateway:workspace-tab',flushRunStatus);
    function showStatus(){if(fieldControls()&&(fieldControls().stats().managed||!['running','waiting','pausing','queued','paused'].includes(runState?.state)))return fieldControls().review(true);doc.dispatchEvent(new win.CustomEvent('gateway:timeline-run-status'));runPanel.hidden=false;flushRunStatus();}
    function applyDocument(value){if(integer(value?.revision)&&integer(snapshot.run?.revision)&&value.revision<snapshot.run.revision)return;if(value&&Object.hasOwn(value,'prepared')){snapshot={...snapshot,run:value};runState=value.run||null;}}
    function queueSave(joinIDs=[]){const version=++saveVersion,active=()=>runState?.id&&['running','waiting','pausing','paused','queued'].includes(runState.state);for(const id of joinIDs){admissionTargets.delete(owner(id));if(active())admissionFeedback.set(owner(id),{state:'staged',reason:'This change is staged for a later reviewed Start. The current run keeps its admitted scope.'});else admissionFeedback.delete(owner(id));}saveTail=saveTail.catch(()=>{}).then(async()=>{if(dead||version!==saveVersion)return;if(active()){if(!dead)update(snapshot);return;}let body;try{body=request();}catch{return;}try{
      const prepared=await api('run/prepare',body);applyDocument(prepared);admissionTargets.clear();admissionFeedback.clear();savedVersion=version;if(version===saveVersion)dirty=false;
    }catch(error){if(!dead&&version===saveVersion){feedback='Could not save the selected controls: '+error.message;}}finally{if(!dead)update(snapshot);}});return saveTail;}
    function changed(joinIDs=[]){const signature=JSON.stringify(marks);if(signature!==lastMarksSignature){lastMarksSignature=signature;doc.dispatchEvent(new win.CustomEvent('gateway:timeline-range-changed'));}review=null;feedback='';lastPlan=null;persistMarks();
      // A Table range is local. Never prepare a legacy run on a mark edit.
      if(!fieldControls()){dirty=true;queueSave(joinIDs);}
      timeline.redraw();update(snapshot);}
    function setConsumerOptions(id,patch={}){
      if(fieldControls())return;
      const recipe=timeline.getRecipe?.(id);
      if(!recipe||!timeline.registryReady()||!initialized||(patch.armed||patch.live)&&recipe.runnable!==true)return;
      const c=draftConsumer(id);
      if(patch.live&&!c.armed)return;
      c.recipe=true;
      if(patch.armed===false)c.live=false;
      for(const key of ['armed','live'])if(Object.hasOwn(patch,key))c[key]=!!patch[key];
      changed([id]);
      return copy(c);
    }
    function currentPoint(){return hasResource?lastPoint:point(timeline.getNavigationPoint());}
    function setMark(edge,value=currentPoint()){const p=point(value);if(!p){notify?.('This resource has no established timeline position. Select a known block or output location first.',true);return false;}const candidate={...marks,[edge]:p},range=project(candidate);if(!range.valid){notify?.(range.reason,true);return false;}marks=candidate;changed();return true;}
    function acceptGlobalResource(value){hasResource=true;lastPoint=point(value);paint();return lastPoint;}
    function setGlobalRange(from,to){
      if((from!==null&&!integer(from))||(to!==null&&!integer(to))||
        (from!==null&&to!==null&&to<from))return false;
      // Bounds edited as block numbers can be open at either end. Keep any
      // existing chain anchor whenever its boundary has not moved.
      const edge=(n,old)=>n===null?null:point({height:n,kind:'block',
        block_hash:old?.height===n?old.block_hash:null});
      marks={in:edge(from,marks.in),out:edge(to,marks.out)};
      handles=true;changed();return true;
    }
    function closeStartReview(){const prompt=startPrompt;if(!prompt)return;startPrompt=null;win.removeEventListener('keydown',prompt.escape,true);prompt.dialog.close();prompt.dialog.remove();if(!dead&&prompt.trigger?.isConnected)prompt.trigger.focus({preventScroll:true});}
    function genesisRequired(body,plan){return body.in===0&&plan?.requires_genesis===true;}
    function startScopeMatches(body,version,revision){
      if(dead||version!==saveVersion)return false;
      try{if(JSON.stringify(request())!==JSON.stringify(body))return false;}catch{return false;}
      const latest=getSnapshot?.()?.run;if(integer(revision)&&integer(latest?.revision)&&latest.revision>revision)return false;
      return true;
    }
    async function executeReviewed(body,plan,guard=()=>true){
      if(!plan?.ready||!plan?.plan_id)throw Error(safeReason(plan?.reason)||'This start is blocked. Inspect the selected requirements.');
      if(!guard())throw Error('Selection or navigation changed. Press Play to review again.');
      const value=await api('run/start',{request:body,plan_id:plan.plan_id});
      marks={...marks,in:integer(body.in)?point({kind:'block',height:body.in,...(body.in_hash?{block_hash:body.in_hash}:{})}):null};lastMarksSignature=JSON.stringify(marks);persistMarks();doc.dispatchEvent(new win.CustomEvent('gateway:timeline-range-changed'));applyDocument(value);feedback='';dirty=false;timeline.redraw();await refresh?.();update(snapshot);
    }
    function openStartReview(body,initialPlan){
      if(dead||startPrompt)return;
      const dialog=el('dialog',undefined,'timeline-locator-companion timeline-start-review'),title=el('h2','Choose where indexing starts'),intro=el('p','Choose a start block. Saved compatible coverage is reused.','small'),status=el('p','','small'),actions=el('div',undefined,'timeline-locator-companion-actions');
      dialog.id='timeline-start-review';title.id='timeline-start-review-title';dialog.setAttribute('aria-labelledby',title.id);status.setAttribute('role','status');dialog.append(title,intro);
      if(snapshot.timeline?.header_state==='paused')dialog.append(el('p','Header sync is paused. This run can use stored headers or Bitcoin Core. To fetch newer headers, choose Resume headers in Gateway status.','small'));
      dialog.append(status,actions);
      const prompt={dialog,trigger:start,phase:'ready',version:saveVersion,revision:snapshot.run?.revision};startPrompt=prompt;
      const cancel=button('Cancel','Cancel start',()=>closeStartReview());
      const options=startReviewChoices(initialPlan,body);
      for(const option of options){const label='Block '+option.height.toLocaleString('en-GB'),tracks=option.tracks.map(x=>name(x.index));const detail=[option.marked?'In point':'',...tracks].filter(Boolean).join(', ');const row=el('div',undefined,'timeline-start-option'),choose=button(label,'Start at '+label,async()=>{
        if(startPrompt!==prompt||prompt.phase!=='ready')return;
        prompt.phase='checking';
        for(const button of actions.querySelectorAll('button'))button.disabled=button!==cancel;
        cancel.focus({preventScroll:true});
        status.textContent='Checking this start…';
        const candidate={...copy(body),in:option.height};delete candidate.in_hash;
        try{
          const guard=()=>startPrompt===prompt&&startScopeMatches(body,prompt.version,prompt.revision);
          if(!guard())throw Error('Selection changed. Close and press Play again.');
          const plan=await api('run/plan',candidate);
          if(startPrompt!==prompt)return;
          prompt.phase='starting';
          cancel.disabled=true;
          status.textContent='Starting indexing…';
          await executeReviewed(candidate,plan,guard);
          if(startPrompt===prompt)closeStartReview();
        }catch(error){
          if(startPrompt!==prompt)return;
          prompt.phase='ready';
          for(const button of actions.querySelectorAll('button'))button.disabled=false;
          status.textContent='Cannot start: '+safeReason(error.message);
          choose.focus({preventScroll:true});
        }
      });choose.dataset.height=String(option.height);row.append(choose);if(detail){const description=el('span',detail,'small');description.id='timeline-start-option-'+option.height;choose.setAttribute('aria-describedby',description.id);row.append(description);}actions.append(row);}
      actions.append(cancel);
      const escape=event=>{if(event.key==='Escape'&&startPrompt===prompt&&prompt.phase!=='starting'){event.preventDefault();event.stopImmediatePropagation();closeStartReview();}};prompt.escape=escape;win.addEventListener('keydown',escape,true);dialog.addEventListener('cancel',event=>{event.preventDefault();if(prompt.phase!=='starting')closeStartReview();});dialog.addEventListener('close',()=>{if(startPrompt===prompt&&prompt.phase!=='starting')closeStartReview();});doc.body.append(dialog);dialog.showModal();cancel.focus({preventScroll:true});
    }
    function decorate(){
      for(const row of root.querySelectorAll('.presentation-row[data-index]')){
        const id=row.dataset.index,recipe=timeline.getRecipe?.(id);
        if(!recipe||recipe.locked||!recipe.buildable){row.querySelector('.timeline-track-controls')?.remove();continue;}
        let group=row.querySelector('.timeline-track-controls');
        if(!group){
          group=el('div',undefined,'timeline-track-controls');row.querySelector('.timeline-track-actions').prepend(group);
          for(const type of ['arm','live']){
            const {label,input}=trackSwitch(type,name(id)+' '+(type==='arm'?'Arm':'Live'));
            input.dataset.control=type;group.append(label);
            input.onchange=()=>{setConsumerOptions(id,{[type==='arm'?'armed':'live']:input.checked});showStatus();};
          }
        }
        const c=draftConsumer(id),arm=group.querySelector('[data-control=arm]'),live=group.querySelector('[data-control=live]');
        arm.checked=!!c.armed;arm.disabled=busy||!initialized||!timeline.registryReady();
        live.checked=!!c.live;live.disabled=arm.disabled||recipe.live_supported===false||!c.armed;
        live.title=recipe.live_supported===false?'This index does not support Live following':!c.armed?'Arm this recipe before enabling Live':'Follow new blocks';
        const view=consumerStatus(id);
        group.setAttribute('aria-label',name(id)+' · '+view.label+'. '+(view.reason||''));
      }
    }
    const playback=[start,pause,resume,stop];
    let pendingFocus=null;
    function rawTransport(run){
      if(!run?.id||!['running','waiting','paused'].includes(run.state))return null;
      const block={index:'blocks',armed:true,live:!!run.follow,state:run.state,reason:run.message};
      if(integer(run.through)&&run.through>=run.from)block.height=run.through;
      return {run:{id:run.id,raw:true,state:run.state,reason:run.message,consumers:[block],
        target_height:run.follow?Math.max(run.to,run.checked_tip||0):run.to,request:{in:run.from,out:run.follow?null:run.to,consumers:[block]}}};
    }
    function update(value=getSnapshot?.()||snapshot){
      // Disabling a focused control while waiting for a reply blurs it to the body.
      const focused=doc.activeElement;
      if(playback.includes(focused))pendingFocus=focused;
      else if(focused!==doc.body)pendingFocus=null;
      const previous=snapshot.run;snapshot=value||{};if(integer(previous?.revision)&&integer(snapshot.run?.revision)&&previous.revision>snapshot.run.revision)snapshot={...snapshot,run:previous};const transport=rawTransport(snapshot.raw_run)||snapshot.run;runState=transport?.run||null;
      if(!fieldControls()&&!initialized&&transport?.prepared){for(const c of transport.prepared.consumers||[])if(c.recipe)consumers.set(c.index,{...c});if(!marks.in&&integer(transport.prepared.in))marks.in=point({height:transport.prepared.in,kind:'block'});if(!marks.out&&integer(transport.prepared.out))marks.out=point({height:transport.prepared.out,kind:'block'});initialized=true;}

      const running=['running','waiting','pausing','queued'].includes(runState?.state),paused=runState?.state==='paused';
      const unavailable=transport?.error?' Unavailable: '+transport.error:'';
      start.disabled=busy||running||paused||root.dataset.healthy==='false'||!!transport?.error;start.setAttribute('aria-label','Start indexing');start.title='Review start boundaries and requirements for the selected tracks. '+(marks.out?'The marked Out is a hard limit.':'Finite tracks stop at the selected tip; Live tracks follow their available source.')+(paused?' Resume keeps the existing run. Stop before starting another scope.':'')+unavailable;
      pause.hidden=!running;resume.hidden=!paused;stop.hidden=!running&&!paused;for(const [b,title]of [[pause,'Pause the active indexing run after its current safe transition.'],[resume,'Resume the saved indexing run with its admitted range and Live choices unchanged.'],[stop,'Cancel the run while retaining committed data.']]){const blockedResume=b===resume&&runState?.hidden_processing_unavailable;b.disabled=busy||!!transport?.error||blockedResume;b.title=title+unavailable+(blockedResume?' This run contains tracks that are unavailable.':'');}
      if(!busy)setText(state,transport?.error||feedback||(runState?String(runState.state||'').replaceAll('_',' ')+(runState.reason?' · '+safeReason(runState.reason):'')+(dirty?' · Unsaved changes':saveVersion>savedVersion?' · Saving choices':''):'Arm tracks, set the global range, then review the start.'));
      toolbar.dataset.runState=transport?.error?'error':runState?.state||'idle';signal.dataset.error=String(!!transport?.error||['failed','error','complete_with_errors'].includes(runState?.state));signal.hidden=!(transport?.error||feedback||runState);signal.title=state.textContent;signal.setAttribute('aria-label','Show indexing status: '+state.textContent);
      if(!fieldControls())decorate();
      renderRunStatus();paint();
      if(!busy&&pendingFocus){
        const previousControl=pendingFocus;
        pendingFocus=null;
        if(!dead&&doc.activeElement===doc.body){
          const available=button=>!button.hidden&&!button.disabled;
          const next=available(previousControl)?previousControl:playback.find(available);
          next?.focus({preventScroll:true});
        }
      }
      doc.dispatchEvent(new win.CustomEvent('gateway:raw-policy'));
    }
    function consumerStatus(id){const c=draftConsumer(id),p=runState?.consumers?.find(p=>p.index===id),admitted=runState?.request?.consumers?.find(p=>p.index===id),hint=admissionFeedback.get(id),active=['running','waiting','pausing','paused','queued'].includes(runState?.state);if(!active&&['cancelled','canceled','stopped'].includes(runState?.state))return{label:c.armed?'Selected':'Off',reason:'The run is stopped. Committed data is retained; a new Start uses the selected scope.'};if(hint)return{label:hint.state==='staged'?'Staged':hint.state==='joining'?(c.armed?'Joining…':'Stopping…'):hint.state==='failed'?'Failed':'Blocked',reason:hint.reason};if(active&&admitted?.armed&&!c.armed)return{label:'Change staged',reason:'The active run remains armed; this choice applies after a later review.'};if(p&&(admitted?.armed||['blocked','pending','failed','waiting','off'].includes(p.admission_state||p.state))){const state=['pending','blocked','off'].includes(p.admission_state)?p.admission_state:p.state||'pending',label=({pending:runState?.state==='paused'?'Queued · paused':'Joining…',ready:active?'Joining…':'Ready',running:runState?.state==='paused'?'Paused':'Indexing',waiting:runState?.state==='paused'?'Paused':'Waiting',blocked:'Blocked',failed:'Failed',complete:'Complete',completed:'Complete',off:'Off',paused:'Paused'})[state]||state.replaceAll('_',' ');return{label:(id==='blocks'&&state==='running'?'Backfill':label)+(integer(p.height)?' · block '+p.height.toLocaleString('en-GB'):''),reason:p.reason||p.error||''};}return{label:c.armed?'Selected':'Off',reason:c.armed?'Selected for the next Start. No indexing is active for this track.':'Saved data remains available.'};}
    function renderRunStatus(){
      runStatusPending=runPanel.hidden;
      if(runStatusPending)return;
      const host=runPanel.querySelector('#timeline-run-details'),focused=host.contains(doc.activeElement)?doc.activeElement.dataset.inspectIndex:null,scroller=host.closest('.timeline-inspector-panel')||host.closest('.timeline-inspector'),oldScroll=scroller?.scrollTop||0,reviewBox=host.cloneNode(false);reviewBox.replaceChildren();const request=runState?.request,active=['running','waiting','pausing','paused','queued'].includes(runState?.state);const observation=snapshot.observation;if(observation?.mode==='progress'){const age=Number.isFinite(observation.details_age_milliseconds)?(observation.details_age_milliseconds/1000).toFixed(1)+' seconds old':'of unknown age';reviewBox.append(el('p','Coverage detail snapshot: '+age+(observation.details_refreshing?' · refreshing':'')+'. Run progress is refreshed separately.','small timeline-coverage-observation'));}reviewBox.append(el('p',feedback||snapshot.run?.error||(runState?'Run '+runState.state.replaceAll('_',' '):'Select tracks, then press Play to review the start.'),'timeline-run-feedback'));if(request){reviewBox.append(el('p','Current run: '+(request.in??'saved / required start')+'–'+(request.out??runState.target_height??'available tip')+(request.out!==null&&request.out!==undefined?' · Hard Out':'')+'. Changes are staged for a later reviewed Start; the active scope remains unchanged.','small'));const projected=project(marks);if(projected.in!==request.in||projected.out!==request.out)reviewBox.append(el('p','Changed In/Out marks apply to a new run. Stop before starting a different range or backfill.','small muted'));}
      const ids=new Set([...(runState?.consumers||[]).map(p=>p.index),...[...consumers.values()].filter(c=>c.armed).map(c=>c.index),...admissionFeedback.keys()].filter(knownTrack));for(const id of ids){const view=consumerStatus(id),p=runState?.consumers?.find(p=>p.index===id),row=el('article',undefined,'timeline-run-consumer');row.dataset.index=id;row.append(el('strong',name(id)),el('p',view.label+(view.reason?' · '+safeReason(view.reason):''),'small'));const policy=rangePolicy((snapshot.definitions||[]).find(d=>d.id===id),p||lastPlan?.consumers?.find(c=>c.index===id));if(policy){const explanation=el('p',policy.text,'small timeline-range-requirement');explanation.dataset.rangeMode=policy.mode;row.append(explanation);}if(integer(p?.effective_from))row.append(el('p',(p.admission_state==='blocked'?'Required boundary':p.admission_state==='pending'?'Joins':runState?.phase||'Active')+' from block '+p.effective_from+(integer(p.to)?' through '+p.to:'')+'. Earlier coverage is unchanged.','small muted'));const staged=stagedProgressText(p);if(staged)row.append(el('p',staged,'small timeline-staged-progress'));const inspectButton=button('Inspect requirements','Inspect '+name(id),()=>inspect?.(id));inspectButton.dataset.inspectIndex=id;row.append(inspectButton);for(const dep of (p?.dependencies||[]).filter(dep=>knownTrack(dep.index))){const line=el('p',name(dep.index)+' · '+(dep.state||'unknown')+' · '+(safeReason(dep.reason)||''),'small');if(dep.index)line.append(button('Inspect','Inspect '+name(dep.index),()=>inspect?.(dep.index)));row.append(line);}reviewBox.append(row);}
      for(const c of (lastPlan?.consumers||[]).filter(c=>knownTrack(c.index))){if(!c.reason&&!c.dependencies?.length)continue;const row=el('section',undefined,'timeline-run-requirements');row.append(el('strong',name(c.index)),el('p',safeReason(c.reason)||c.state||'Requirements','small'));const policy=rangePolicy((snapshot.definitions||[]).find(d=>d.id===c.index),c);if(policy)row.append(el('p',policy.text,'small timeline-range-requirement'));for(const dep of (c.dependencies||[]).filter(dep=>knownTrack(dep.index))){const line=el('p',name(dep.index)+' · '+(dep.state||'unknown')+' · '+(safeReason(dep.reason)||''),'small');if(dep.index)line.append(button('Inspect','Inspect '+name(dep.index),()=>inspect?.(dep.index)));row.append(line);}reviewBox.append(row);}if(!ids.size&&!lastPlan)reviewBox.append(el('p','Arming while idle selects work. Changes made during an active run are staged for a later reviewed Start; the admitted run is unchanged. Nothing backfills automatically.','small muted'));if(!host.isEqualNode(reviewBox)){host.replaceChildren(...reviewBox.childNodes);if(scroller)scroller.scrollTop=oldScroll;if(focused)host.querySelector('[data-inspect-index="'+focused+'"]')?.focus({preventScroll:true});}}
    async function act(action){if(busy||startPrompt)return;busy=true;feedback='';lastPlan=null;let attemptedBody=null,reviewedPlan=null;if(action==='cancel'){admissionTargets.clear();admissionFeedback.clear();}showStatus();update(snapshot);try{if(action==='play'){await saveTail;const body=request();attemptedBody=body;if(!body.consumers.some(c=>c.armed))throw Error('Select at least one index before starting.');{const version=saveVersion,revision=snapshot.run?.revision,guard=()=>startScopeMatches(body,version,revision);feedback='Checking requirements for review…';renderRunStatus();reviewedPlan=await api('run/plan',body);if(!guard()){reviewedPlan=null;throw Error('Selection or navigation changed. Press Play to review again.');}lastPlan=reviewedPlan;feedback='';if(genesisRequired(body,reviewedPlan)){const genesisPlan=reviewedPlan;reviewedPlan=null;await executeReviewed(body,genesisPlan,guard);}}}else{if(!runState?.id)throw Error('There is no saved coordinated run to control.');if(action==='resume'&&runState.hidden_processing_unavailable)throw Error('This run contains tracks that are unavailable.');const {raw,id}=runState;
        if(raw){
          const value=await api('raw-track/control',{action,id},{signal:AbortSignal.timeout(30000)});
          if(value?.id!==id)throw Error('Raw Blocks changed. Check progress again.');
          update({...snapshot,raw_run:value});
        }else applyDocument(await api('run/control',{action,id}));
        await refresh?.();}}catch(error){feedback=safeReason(error.message);lastPlan=error.details?.plan||error.details;if(action==='play'){const affected=lastPlan?.consumers?.filter(c=>c.state!=='ready')||attemptedBody?.consumers.filter(c=>c.armed)||[];for(const c of affected)admissionFeedback.set(c.index,{state:error.status>=500?'failed':'blocked',reason:c.reason||error.message});}}finally{busy=false;update(snapshot);if(reviewedPlan&&attemptedBody)openStartReview(attemptedBody,reviewedPlan);}}
    function positionOf(p,nav,edge){if(!p)return null;const parent=nav.parent;if(!parent)return p.height;if(p.height!==parent.height)return null;if(parent.kind==='block')return p.txIndex??(edge==='out'?nav.maximum:0);if(p.txIndex!==parent.txIndex)return null;if(parent.kind==='transaction')return p.outputIndex??(edge==='out'?nav.maximum:0);if(p.outputIndex!==parent.outputIndex)return null;return p.satOffset??(edge==='out'?nav.maximum:0);}
    const fieldLabel=el('span','','tf-run-label');
    function paintFields(){
      const controller=fieldControls();
      if(!controller)return;
      const external=['running','waiting','pausing','queued','paused'].includes(runState?.state);
      const s=controller.stats(),working=s.busy||s.following||s.managed||s.admitting;
      start.classList.add('tf-track-start');stop.classList.add('tf-track-stop');
      if(external&&!working){
        // Table field calculations are independent of the native base run.
        // Keep the native Pause/Stop controls and allow field review.
        const current=runState.consumers?.find(c=>c.index==='blocks')||runState.consumers?.[0];
        const label=current?.index==='blocks'?'Raw blocks':name(current?.index||'Index');
        const progress=integer(current?.height)?' through '+current.height.toLocaleString('en-GB'):'';
        const note=runState.raw&&runState.reason&&!/^Saved Raw Blocks through block /.test(runState.reason)?' · '+safeReason(runState.reason):'';
        const text=label+progress+' · '+runState.state+note;
        setText(fieldLabel,text);
        signal.classList.add('tf-run-status');
        if(!signal.contains(fieldLabel))signal.append(fieldLabel);
        if(signal.parentElement!==actions)actions.append(signal);
        signal.hidden=false;signal.title=text+(!runState.raw&&runState.reason?' · '+safeReason(runState.reason):'');
        signal.setAttribute('aria-label',signal.title);
        start.disabled=busy||runState.raw===true&&!s.canAdd||root.dataset.healthy==='false';
        start.title=runState.raw&&!s.canAdd?'Arm another field to review it while Raw Blocks continues.':'Review armed Table fields';start.setAttribute('aria-label','Review field indexing');
        return;
      }
      start.disabled=busy||working&&!s.canAdd||root.dataset.healthy==='false'||(external&&!working);
      start.title=s.managed?(s.canAdd?'Review newly armed fields. Active tracks continue.':'Arm another field to add it to this run.'):working?'Stop this run before starting another.':
        s.armed?'Review '+s.choices+' before indexing':'Arm a field to index. Show how to start.';
      start.setAttribute('aria-label','Review field indexing');
      if(!external)pause.hidden=resume.hidden=true;
      if(s.managed){
        pause.hidden=s.paused;resume.hidden=!s.paused;
        pause.disabled=resume.disabled=!!s.admitting;
        pause.title='Pause background indexing, including active Raw blocks.';
        resume.title='Resume the approved background ranges.';
      }
      stop.hidden=!working&&!external;stop.disabled=!working&&!external;
      stop.title='Stop indexing and Live. Keep saved fields.';
      const raw=snapshot.raw_run;
      if(!working&&raw?.id&&['complete','cancelled','error'].includes(raw.state)&&
        (!s.text||s.text===raw.message||s.state==='armed'||s.state==='idle'||s.state==='indexing')){
        const text='Raw blocks · '+raw.state+(raw.message?' · '+safeReason(raw.message):'');
        toolbar.dataset.runState=raw.state;signal.dataset.error=String(raw.state==='error');
        if(!signal.contains(fieldLabel))signal.append(fieldLabel);
        if(signal.parentElement!==actions)actions.append(signal);
        setText(fieldLabel,text);signal.hidden=false;signal.title=text;
        signal.setAttribute('aria-label',text);setText(state,text);
        return;
      }
      const issue=s.state==='error'||s.state==='blocked';
      toolbar.dataset.runState=s.state;
      signal.dataset.error=String(issue);
      if(!signal.contains(fieldLabel)){
        signal.classList.add('tf-run-status');
        signal.append(fieldLabel);
        actions.append(signal);
      }
      setText(fieldLabel,s.label||'');
      signal.hidden=!issue&&!s.armed&&!s.text;
      signal.title=s.summary;signal.setAttribute('aria-label','Field status · '+s.summary);
      setText(state,s.summary);
    }
    function paint(){
      placeCompactControls();
      paintFields();
      const observation=snapshot.observation,age=observation?.details_age_milliseconds;observationAge.hidden=!!fieldControls()||observation?.mode!=='progress';
      setText(observationAge,integer(age)?'Coverage '+Math.floor(age/1000)+'s old':'Coverage age unknown');
      observationAge.title='Coverage details are a saved observation'+(observation?.details_refreshing?' and are refreshing':'')+'. Run progress is refreshed separately.';
      const projection=project(marks);
      setText(summary,(marks.in?'In '+(marks.in.label||marks.in.address):'In: resume / required start')+' · '+(marks.out?'Out '+(marks.out.label||marks.out.address):'Out: selected tip'+([...consumers.values()].some(c=>c.armed&&c.live)?', then Live':''))+(projection.valid&&(marks.in||marks.out)?' · Complete boundary blocks '+(projection.in??'resume')+'–'+(projection.out??'tip'):'')+(!projection.valid?' · '+projection.reason:''));
      const label=[marks.in&&'In '+markLabel(marks.in),marks.out&&'Out '+markLabel(marks.out)].filter(Boolean).join(' · ');
      readout.hidden=!label;
      setText(readout,label);
      showHandles.dataset.hasRange=String(!!marks.in&&!!marks.out);
      clearIn.disabled=!marks.in;clearOut.disabled=!marks.out;clear.disabled=!marks.in&&!marks.out;
      const nav=timeline.getNavigationState();for(const b of navigation.querySelectorAll('[data-step]')){const amount=Number(b.dataset.step),title=(amount<0?'Previous ':'Next ')+nav.unit;b.title=title+' (Left / Right). Navigation starts no indexing.';b.setAttribute('aria-label',title);b.disabled=!nav.known||(amount<0?nav.position<=0:nav.position>=nav.maximum);}
      for(const b of navigation.querySelectorAll('[data-skip]')){const direction=Number(b.dataset.skip),label=(direction<0?'Previous':'Next')+' ruler notch',boundary=timeline.getSkipState?.(direction);b.title=boundary?.title||label+' at the current zoom level (Shift + '+(direction<0?'Left':'Right')+'). Before a selected index start or after its saved end, skip to that block boundary. Navigation starts no indexing.';b.setAttribute('aria-label',boundary?.label||label);b.disabled=boundary?boundary.disabled:!nav.known||(direction<0?nav.position<=0:nav.position>=nav.maximum);}
      for(const host of [root.querySelector('#timeline-ruler'),root.querySelector('#timeline-compact-scrubber')?.parentElement].filter(Boolean)){
        let overlay=layers.get(host);if(!overlay){overlay=el('div',undefined,'timeline-global-markers');layers.set(host,overlay);}if(overlay.parentElement!==host)host.append(overlay);overlay.hidden=!handles||root.dataset.timelineCollapsed==='true';
        const canvas=host.matches('#timeline-ruler')?host:host.querySelector('#timeline-compact-scrubber'),rect=canvas?.getBoundingClientRect();if(!rect||rect.width<1){overlay.replaceChildren();continue;}const hostRect=host.getBoundingClientRect(),v=timeline.getView(),span=v.to-v.from+1;overlay.style.left=(rect.left-hostRect.left)+'px';overlay.style.width=rect.width+'px';
        // Keep strokes at exact coordinates. Only the grab targets move at edges or collisions.
        const half=Math.min(12,rect.width/4), centers={}, anchors={}, positions={};
        overlay.style.setProperty('--handle-width',2*half+'px');
        for(const edge of ['in','out']){
          const at=positions[edge]=positionOf(marks[edge],nav,edge);
          if(!integer(at)||at<v.from||at>v.to)continue;
          anchors[edge]=(at-v.from+.5)/span*rect.width;
          centers[edge]=Math.max(half,Math.min(rect.width-half,anchors[edge]));
        }
        if(centers.in!=null&&centers.out!=null&&centers.out-centers.in<2*half){
          const middle=Math.max(2*half,Math.min(rect.width-2*half,(anchors.in+anchors.out)/2));
          centers.in=middle-half;
          centers.out=middle+half;
        }
        for(const edge of ['in','out']){const at=positions[edge];let handle=overlay.querySelector('.timeline-global-handle.'+edge);if(!integer(at)||at<v.from||at>v.to){handle?.remove();continue;}if(!handle){handle=button(edge==='in'?'I':'O',edge==='in'?'Global In point':'Global Out point',()=>{});handle.className='timeline-global-handle '+edge;handle.dataset.edge=edge;handle.addEventListener('click',event=>event.stopPropagation());if(edge==='in')overlay.insertBefore(handle,overlay.querySelector('.timeline-global-handle.out'));else overlay.append(handle);}handle.style.left=centers[edge]+'px';handle.style.setProperty('--anchor-offset',(anchors[edge]-centers[edge])+'px');handle.setAttribute('role','slider');handle.setAttribute('aria-valuemin','0');handle.setAttribute('aria-valuemax',String(nav.maximum));handle.setAttribute('aria-valuenow',String(at));const name=edge==='in'?'In point':'Out point';
          const value=markLabel(marks[edge]);
          handle.setAttribute('aria-label',name);
          handle.setAttribute('aria-valuetext',value);
          handle.title=name+' · '+value+'. Drag or use the arrow keys to adjust. Right-click or press Delete to clear.';
          handle.oncontextmenu=event=>{event.preventDefault();event.stopPropagation();marks[edge]=null;changed();};handle.onkeydown=event=>{if(['Delete','Backspace'].includes(event.key)){event.preventDefault();event.stopPropagation();marks[edge]=null;changed();return;}if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();event.stopPropagation();const n=event.key==='Home'?0:event.key==='End'?nav.maximum:Math.max(0,Math.min(nav.maximum,at+(event.key==='ArrowLeft'?-1:1)));setMark(edge,timeline.pointAt(n));};
          handle.onpointerdown=event=>{
            event.stopPropagation();
            if(event.button!==0||drag)return;
            event.preventDefault();
            drag=new win.AbortController();
            const pointer=event.pointerId,initial=marks[edge];
            const move=e=>{
              if(e.pointerId!==pointer)return;
              const n=Math.max(v.from,Math.min(v.to,at+Math.round((e.clientX-event.clientX)*span/rect.width)));
              const p=n===at?initial:point(timeline.pointAt(n));
              if(!p)return;
              const next={...marks,[edge]:p};
              if(project(next).valid){marks=next;paint();}
            };
            const end=e=>{
              if(e.pointerId!==pointer)return;
              if(e.type==='lostpointercapture'&&e.target!==host)return;
              drag.abort();
              drag=null;
              if(host.hasPointerCapture(pointer))host.releasePointerCapture(pointer);
              if(e.type!=='pointerup'){
                marks={...marks,[edge]:initial};
                paint();
              }else if(marks[edge]!==initial)changed();
            };
            // A capture request can fail or be interrupted outside the ruler.
            const options={signal:drag.signal,capture:true};
            win.addEventListener('pointermove',move,options);
            win.addEventListener('pointerup',end,options);
            win.addEventListener('pointercancel',end,options);
            host.addEventListener('lostpointercapture',end,options);
            try{host.setPointerCapture(pointer);}catch{}
          };
        }
      }
    }
    function shortcut(event){if(root.dataset.timelineCollapsed==='true'||event.defaultPrevented||event.isComposing||event.repeat||event.ctrlKey||event.metaKey||event.altKey)return;const target=event.target;if(target?.closest?.('.index-help-trigger,.index-help-popover,input,textarea,select,[contenteditable]:not([contenteditable="false"]),dialog,[role="dialog"],[role="menu"]'))return;if(!root.contains(target)&&target!==doc.body)return;const key=String(event.key).toLowerCase();if(key!=='i'&&key!=='o')return;event.preventDefault();event.stopPropagation();setMark(key==='i'?'in':'out');}
    doc.addEventListener('keydown',shortcut,true);
    doc.addEventListener('gateway:timeline-options',event=>{if(event.detail?.index)setConsumerOptions(event.detail.index,event.detail.options||{});});
    // Setup can change the prepared run while the workspace remains mounted.
    async function sourceSaved(event){
      if(fieldControls())return;
      try{
        await saveTail;
        const response=await win.fetch('/api/v1/index/run');
        if(!response.ok)throw Error('Could not refresh the prepared timeline.');
        const latest=await response.json();
        if(dead||dirty||!latest.prepared||latest.revision<snapshot.run?.revision)return;
        consumers.clear();
        for(const c of latest.prepared.consumers||[])if(c.recipe)consumers.set(c.index,{...c});
        if(latest.prepared.in===0&&latest.prepared.out==null){
          marks={in:point({height:0,kind:'block'}),out:null};
          lastMarksSignature=JSON.stringify(marks);persistMarks();
          doc.dispatchEvent(new win.CustomEvent('gateway:timeline-range-changed'));
        }
        update({...snapshot,run:latest});timeline.redraw();
      }catch(error){if(!dead)notify?.(error.message,true)}
    }
    win.addEventListener('gateway:source-saved',sourceSaved);
    // Browsing is a profile preference. It never changes the timeline draft.
    let visits=false,visitsBusy=true,visitsError='';
    async function visitPolicy(enabled){
      const options=enabled===undefined?{cache:'no-store'}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({enabled})};
      options.signal=win.AbortSignal?.timeout?.(15000);
      const response=await win.fetch('/api/v1/settings/visited-blocks',options),data=await response.json();
      if(!response.ok||typeof data?.enabled!=='boolean'||enabled!==undefined&&data.enabled!==enabled){
        throw Error('Could not confirm the visited blocks setting.');
      }
      visits=data.enabled;visitsError='';
    }
    function visitsReady(){
      visitsBusy=false;
      if(!dead)doc.dispatchEvent(new win.CustomEvent('gateway:raw-policy'));
    }
    const unknownVisits='Could not confirm whether visited blocks are saved. Reload Gateway to check or choose a setting again.';
    let visitsPending=visitPolicy().catch(()=>{visitsError=unknownVisits;}).finally(visitsReady);
    function sparseState(){
      return {enabled:visits,disabled:visitsBusy,error:visitsError};
    }
    async function setSparse(enabled){
      if(visitsBusy)throw Error('Wait for the visited blocks setting to finish saving.');
      visitsBusy=true;
      // A lost response can follow a successful write. Read back once
      // before reporting the choice, without repeating the write.
      visitsPending=visitPolicy(enabled).catch(async()=>{
        if(dead)return;
        try{await visitPolicy()}
        catch{visitsError=unknownVisits;throw Error(unknownVisits)}
        if(visits!==enabled)throw Error('Visited block retention is still '+(visits?'on':'off')+'. Try again.');
      }).finally(visitsReady);
      await visitsPending;
    }
    const result={update,paint,trackSwitch,sparseState,setSparse,waitForChoices:()=>Promise.all([saveTail,visitsPending.catch(()=>{})]),getRunDraft:()=>copy(request()),showRunStatus:showStatus,setConsumerOptions,acceptGlobalResource,setGlobalRange,setMark,getGlobalMarks:()=>copy(marks),getGlobalRanges:()=>{const r=project(marks);return r.valid&&integer(r.in)&&integer(r.out)?[{from:r.in,to:r.out}]:[];},inspectIndex:(id,options)=>inspect?.(id,options),teardown(){dead=true;drag?.abort();win.removeEventListener('gateway:source-saved',sourceSaved);win.removeEventListener('gateway:workspace-tab',flushRunStatus);closeStartReview();historyHost.removeEventListener('gateway:resource-history',paintHistory);for(const control of [start,pause,resume,stop])control.remove();navigation.remove();historyControls.remove();doc.removeEventListener('keydown',shortcut,true);toolbar.remove();for(const layer of layers.values())layer.remove();}};
    update(getSnapshot?.()||{});return result;
  }
  return {point,compare,project,owner,processingAvailable,visibleSnapshot,includeConsumer,executionRequest,rangePolicy,startReviewChoices,startReviewOutcome,stagedProgressText,headerControlState,mount};
})();
