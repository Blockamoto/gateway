'use strict';
// A shared block-height viewport. Pixel aggregation never changes coverage;
// partial pixels remain visibly distinct from fully covered pixels.
window.GatewayIndexTimeline = (() => {
  const height = n => Number.isSafeInteger(n) && n >= 0 && n < Number.MAX_SAFE_INTEGER;
  const format = n => height(n) ? n.toLocaleString('en-GB') : 'Unknown';
  const blockCount = n => format(n) + (n === 1 ? ' block' : ' blocks');
  const count = ranges => ranges.reduce((n, r) => n + r.to - r.from + 1, 0);
  const labelRange = r => r.from === r.to ? format(r.from) : format(r.from) + '–' + format(r.to);
  const earlierSource=track=>track?.sources?.find(s=>s.kind==='local_raw_blocks'&&s.id==='gateway-readonly');
  const earlierRanges=source=>source?.verification==='catalog_header_match'?source.ranges||[]:[];
  function earlierSummary(source){
    if(!source)return '';
    if(source.verification==='checking')return 'Checking earlier archive…';
    if(source.verification!=='catalog_header_match')return 'Earlier archive unavailable';
    return (source.complete?'':'At least ')+format(count(earlierRanges(source)))+' read-only';
  }
  function normalizeRanges(ranges) {
    const result = [];
    for (const r of (Array.isArray(ranges) ? ranges : []).filter(r => r && height(r.from) && height(r.to) && r.to >= r.from).map(r => ({from:r.from, to:r.to})).sort((a,b) => a.from-b.from || a.to-b.to)) {
      const last = result.at(-1);
      if (last && r.from <= last.to + 1) last.to = Math.max(last.to, r.to);
      else result.push(r);
    }
    return result;
  }
  // These two stores can retain the same body. Count verified heights once.
  // A consumer checkpoint alone cannot establish which bodies are present.
  function storedBodies(view,checked=[]){
    const retained=view?.scope==='gateway_retained_raw'&&['complete','partial','rebuilding'].includes(view.state);
    const daemon=retained&&Array.isArray(view.ranges)?normalizeRanges(view.ranges):[];
    const total=count(normalizeRanges([...daemon,...checked]));
    if(retained&&view.complete===true&&view.state==='complete'&&count(daemon)===view.total_blocks)
      return format(total);
    return total?'at least '+format(total):'unknown';
  }
  function subtractRanges(ranges, gaps) {
    const cuts = normalizeRanges(gaps), out = []; let first = 0;
    for (const r of normalizeRanges(ranges)) {
      let from = r.from;
      while (first < cuts.length && cuts[first].to < from) first++;
      for (let i = first; i < cuts.length && cuts[i].from <= r.to; i++) {
        if (cuts[i].from > from) out.push({from, to:cuts[i].from-1});
        from = Math.max(from, cuts[i].to+1);
        if (from > r.to) break;
      }
      if (from <= r.to) out.push({from, to:r.to});
    }
    return out;
  }
  // A checked block contributes one vote per recipe, even when the recipe
  // returned no matches or has many collections. Only visit range endpoints.
  function combineCoverage(models) {
    const events=new Map(),ids=new Set(),full=[],partial=[];
    const add=(at,delta)=>events.set(at,(events.get(at)||0)+delta);
    let complete=true;
    for(const model of models){
      if(ids.has(model.id))continue;
      ids.add(model.id);
      if(!model.complete)complete=false;
      for(const range of normalizeRanges(model.coverage)){
        add(range.from,1);add(range.to+1,-1);
      }
    }
    let from=0,votes=0;
    for(const at of [...events.keys()].sort((a,b)=>a-b)){
      if(votes&&at>from){
        const out=votes===ids.size?full:partial;
        if(out.at(-1)?.to===from-1)out.at(-1).to=at-1;
        else out.push({from,to:at-1});
      }
      votes+=events.get(at);from=at;
    }
    return {full,partial,ids:[...ids],complete};
  }
  function coverageLabel(model) {
    const saved=model.definition.id==='blocks'?model.projection?.retained_coverage:null;
    if(!saved)return blockCount(model.total)+(model.complete?'':' mapped');
    if(saved.state==='complete'&&saved.complete===true&&height(saved.total_blocks))return blockCount(saved.total_blocks)+' saved';
    const state=saved.state==='rebuilding'?'rebuilding map':'mapping incomplete';
    return (height(saved.observed_blocks)&&saved.observed_blocks>0?'At least '+blockCount(saved.observed_blocks)+' saved · ':'Saved-body total unknown · ')+state;
  }
  // Local availability can overlap. Keep each source separate from the
  // recipe's checked rows, and never count advertised provider ranges.
  function bodyEvidence(model,picks){
    const selected=normalizeRanges(picks),length=count(selected);
    if(!model||!length)return [];
    const names={gateway_indexed_raw_bodies:'Saved Raw bodies',gateway_retained_sources:'Private source blocks',
      gateway_cache:'Temporary cache',gateway_archive:'Local archive',core_mount:'Mounted Bitcoin files','gateway-readonly':'Earlier Gateway (read-only)'};
    const rows=[];
    for(const source of model.sources||[]){
      if(source.kind!=='local_raw_blocks'||!Object.hasOwn(names,source.id))continue;
      const ranges=normalizeRanges(source.ranges||[]);
      const n=length-count(subtractRanges(selected,ranges));
      if(n||source.id==='gateway_indexed_raw_bodies')rows.push([names[source.id],
        (source.complete===false&&n<length?'At least ':'')+format(n)+' / '+format(length)]);
    }
    return rows;
  }
  function coveragePartitionRows(model) {
    return [['committed_records','Committed run coverage'],['browse_records','Viewed block facts']].flatMap(([kind,label])=>{
      const sources=(model.sources||[]).filter(source=>source.kind===kind),ranges=normalizeRanges(sources.flatMap(source=>source.ranges||[]));
      return sources.length?[[label,blockCount(count(ranges))+(sources.some(source=>source.complete===false)?' · mapped so far':'')]]:[];
    });
  }
  // Indexing selections are inclusive interval sets, independent of the playhead.
  // Toggling a block may split a range; the resulting hole must survive a build.
  function toggleBlock(ranges, block) {
    const normalized=normalizeRanges(ranges);
    if(!height(block))return normalized;
    return normalized.some(r=>r.from<=block&&r.to>=block)?subtractRanges(normalized,[{from:block,to:block}]):normalizeRanges([...normalized,{from:block,to:block}]);
  }
  function selectBlock(ranges, anchor, block, {extend=false,toggle=false}={}) {
    if(!height(block))return {ranges:normalizeRanges(ranges),anchor:height(anchor)?anchor:null};
    if(extend&&height(anchor))return {ranges:toggle?normalizeRanges([...normalizeRanges(ranges),{from:Math.min(anchor,block),to:Math.max(anchor,block)}]):[{from:Math.min(anchor,block),to:Math.max(anchor,block)}],anchor};
    return {ranges:toggle?toggleBlock(ranges,block):[{from:block,to:block}],anchor:block};
  }
  function selectionMarkers(ranges) {
    return normalizeRanges(ranges).flatMap((r,range)=>r.from===r.to?[{range,edge:'single',height:r.from}]:[{range,edge:'in',height:r.from},{range,edge:'out',height:r.to}]);
  }
  function nearestMarker(ranges, reference) {
    const markers=selectionMarkers(ranges);if(!markers.length||!height(reference?.height))return null;
    return markers.find(m=>m.height===reference.height&&m.edge===reference.edge)||markers.find(m=>m.height===reference.height)||markers.filter(m=>m.edge===reference.edge).sort((a,b)=>Math.abs(a.height-reference.height)-Math.abs(b.height-reference.height))[0]||markers.sort((a,b)=>Math.abs(a.height-reference.height)-Math.abs(b.height-reference.height))[0];
  }
  function clampView(view, extent) {
    extent = height(extent) ? extent : 0;
    const from = height(view?.from) ? view.from : 0, to = height(view?.to) ? Math.max(from,view.to) : Math.max(from,extent);
    const span = Math.min(extent+1, to-from+1), start = Math.max(0,Math.min(from,extent-span+1));
    return {from:start,to:start+span-1};
  }
  function coverageBins(ranges, view, width) {
    const rs = normalizeRanges(ranges), span = view.to-view.from+1;
    if (!(span > 0) || !Number.isFinite(width) || width < 1) return [];
    const bins = Math.min(4096,Math.floor(width),span), out = []; let cursor=0;
    for (let i=0;i<bins;i++) {
      const from=view.from+Math.floor(i*span/bins), to=view.from+Math.floor((i+1)*span/bins)-1;
      while (cursor<rs.length && rs[cursor].to<from) cursor++;
      let covered=0;
      for (let j=cursor;j<rs.length && rs[j].from<=to;j++) covered += Math.max(0,Math.min(to,rs[j].to)-Math.max(from,rs[j].from)+1);
      if (covered) out.push({x:(from-view.from)/span*width,width:(to-from+1)/span*width,count:covered,total:to-from+1,from,to});
    }
    return out;
  }
  function trackModel(definition, snapshot) {
    const base=window.GatewayIndexCards.model(definition.owner?{...definition,id:definition.owner}:definition,snapshot), projected=snapshot.timeline?.tracks?.find(t=>t.id===definition.id);
    const instances=(snapshot.instances||[]).filter(i=>i.definition===(definition.owner||definition.id));
    const invalid=instances.some(i=>/stale_reorg|anchor_unavailable/.test(i.verification||''));
    // Checkpoints prove processing, not the continued presence of source bytes.
    const coverage=definition.savedRecipe?normalizeRanges((definition.coverage||[]).map(r=>({from:r.start_height,to:r.end_height}))):projected ? subtractRanges(projected.coverage,projected.gaps) : ['headers','blocks','block-height'].includes(definition.id) || invalid ? [] : subtractRanges(instances.flatMap(i=>i.coverage||[]),instances.flatMap(i=>i.gaps||[]));
    // A saved live origin is a build choice, not the catalog's potential span.
    const suggestedFrom=['headers','blocks','block-height'].includes(definition.id)?window.GatewayIndexCards.model(definition,{}).initialFrom:null;
    const potentialFrom=height(projected?.potential_from)?projected.potential_from:height(suggestedFrom)?suggestedFrom:null;
    const state=definition.id==='block-height'?(coverage.length?(projected?.sources||[]).some(s=>s.kind==='shipped_hash_list')?'Shipped hashes':'Mapped':'No hashes available'):base.state;
    const run=snapshot.run?.run,progress=run?.consumers?.find(c=>c.index===(definition.owner||definition.id)),armed=snapshot.run?.prepared?.consumers?.find(c=>c.index===(definition.owner||definition.id))?.armed,savedProgress=height(progress?.height)&&/^[0-9a-f]{64}$/i.test(progress?.commitment||'')&&/^[0-9a-f]{64}$/i.test(progress?.block_hash||'');
    const staged=armed===true&&['running','waiting','pausing'].includes(run?.state)&&!['off','blocked'].includes(progress?.admission_state)&&!['off','failed','rebuild_required'].includes(progress?.state)&&height(progress?.staged_height)&&height(progress?.staged_blocks)&&progress.staged_blocks>0&&progress.staged_height>(height(progress.height)?progress.height:-1)?{saved:savedProgress?'Block '+format(progress.height):'No blocks saved in this run',processed:'Block '+format(progress.staged_height),awaiting:blockCount(progress.staged_blocks)+' · '+format(progress.staged_records)+' records · '+format(progress.staged_bytes)+' bytes',note:(savedProgress?'Saved through block '+format(progress.height)+'. ':'No blocks saved in this run. ')+'Processed through block '+format(progress.staged_height)+'; '+blockCount(progress.staged_blocks)+' awaiting batch save. These processed blocks are not saved yet. Pause or Off can discard them.'}:null;
    return {...base,state,definition,coverage,total:count(coverage),complete:definition.savedRecipe?Array.isArray(definition.coverage)&&!definition.coverage_truncated&&!definition.coverage_error:projected ? projected.coverage_complete !== false : !['headers','blocks','block-height'].includes(definition.id),potentialFrom,note:projected?.note||'',sources:projected?.sources||[],stale:invalid,projection:projected,staged};
  }
  // Saved processing origins outrank catalog defaults. Provider and reported
  // ranges never establish a local index boundary.
  function indexBounds(definition,snapshot) {
    if(!definition||definition.locked)return null;
    if(definition.tableTrack){
      const ranges=normalizeRanges((definition.coverage||[]).map(r=>({from:r.start_height,to:r.end_height})));
      return {from:ranges[0]?.from??null,to:ranges.at(-1)?.to??null,source:'saved field',ranges};
    }
    const raw=definition.id==='blocks'?snapshot.timeline?.tracks?.find(t=>t.id==='blocks')?.retained_coverage:null;
    if(raw){const exact=raw.state==='complete'&&raw.complete===true;return {from:exact&&height(raw.from)?raw.from:null,to:exact&&height(raw.to)?raw.to:null,source:exact?'saved Raw bodies':'saved-body coverage incomplete',ranges:exact?normalizeRanges(raw.ranges):[]};}
    const owned=(snapshot.instances||[]).filter(i=>i.definition===(definition.owner||definition.id)),trusted=i=>i.queryable!==false&&!/stale_reorg|anchor_unavailable|unavailable/.test(i.verification||''),instances=owned.filter(trusted);
    const origins=instances.flatMap(i=>[i.segment_start,i.start_height,i.checkpoint?.segment_start,i.checkpoint?.from]).filter(height);
    const checkpoints=instances.map(i=>i.checkpoint?.height).filter(height);
    const projected=snapshot.timeline?.tracks?.find(t=>t.id===definition.id),coverage=projected&&owned.every(trusted)?subtractRanges(projected.coverage,projected.gaps):subtractRanges(instances.flatMap(i=>i.coverage||[]),instances.flatMap(i=>i.gaps||[]));
    const from=origins.length?Math.min(...origins):coverage.length?coverage[0].from:height(definition.start_height)?definition.start_height:null;
    const ends=[...checkpoints,...coverage.map(r=>r.to)];
    return {from,to:ends.length?Math.max(...ends):null,source:origins.length?'saved index origin':coverage.length?'saved local coverage':'definition start',ranges:coverage};
  }
  // This is a navigation target only. The last saved range's end is a saved
  // block even when earlier ranges contain gaps; it does not imply continuity.
  function previewBoundary(definition,snapshot,position) {
    if(!definition||!height(position))return position;
    if(definition.tableTrack){
      const ranges=indexBounds(definition,snapshot)?.ranges||[];
      const points=ranges.flatMap(r=>[r.from,r.to]);
      return points.reduce((best,n)=>Math.abs(n-position)<Math.abs(best-position)?n:best,points[0]??position);
    }
    const baked=window.GatewayIndexCards.model(definition,{}).initialFrom;
    const origin=height(baked)?baked:height(definition.start_height)?definition.start_height:null;
    if(origin!==null&&position<origin)return origin;
    const ranges=indexBounds(definition,snapshot)?.ranges||[];
    return ranges.length&&position>=ranges[0].from?ranges.at(-1).to:position;
  }
  const trackColors={headers:['#517965','#96c9ad'],blocks:['#548496','#91bdcf']};
  const trackColor=(id,dark)=> (trackColors[id]||trackColors.blocks)[dark?1:0];
  // Match the compact scrubber's equal position cells. The grid is purely
  // visual: inside a block, progress still belongs to the containing block.
  // Work is bounded by screen width, even for a full-chain viewport.
  function positionDividers(ctx,view,axis,pixels,h,dpr,dark){
    const span=view.to-view.from+1;
    if((axis!=='blocks'&&axis!=='transactions')||span<2||pixels<span*8*dpr||h<=0)return;
    const stroke=Math.max(1,Math.round(dpr));
    ctx.fillStyle=dark?'#f0f6ff45':'#1a324b42';
    for(let i=1;i<span;i++){
      const left=Math.round(i*pixels/span-stroke/2);
      ctx.fillRect(left/dpr,0,stroke/dpr,h);
    }
  }
  function established(definition,snapshot) {
    const id=definition.id;
    if(id==='headers'||id==='block-height')return true;
    if(definition.locked)return false;
    return trackModel(definition,snapshot).total>0 || (snapshot.instances||[]).some(i=>i.definition===id&&(i.checkpoint||i.coverage?.length)) || [...(snapshot.jobs||[]),snapshot.job].some(j=>j?.id&&(j.index===id||j.outputs?.includes(id))) || (snapshot.live||[]).some(p=>p.index===id&&(p.enabled||p.updated||p.on||p.stopped||p.paused));
  }
  function rulerStep(view,width) {
    const span=view.to-view.from+1,target=Math.max(1,span/Math.max(2,width/115)),power=10**Math.floor(Math.log10(target));
    return ([1,2,5,10].find(n=>n*power>=target)||10)*power;
  }
  function rulerNotch(view,width,position,direction,maximum,children=false) {
    const span=view.to-view.from+1,periods=[{period:rulerStep(view,width),kind:'regular'}];
    if(!children)for(const [period,kind,minPixels] of [[210000,'halving',95],[2016,'difficulty',105]])if(period/span*width>=minPixels)periods.push({period,kind});
    const suppressed=n=>{const halving=Math.round(n/210000)*210000;return periods.some(p=>p.kind==='halving')&&halving>=210000&&halving>=view.from&&halving<=view.to&&Math.abs(n-halving)/span*width<100;};
    const candidates=periods.map(({period,kind})=>{
      let n=(direction<0?Math.ceil(position/period)-1:Math.floor(position/period)+1)*period;
      // Skip every hidden label, rather than abandoning that ruler interval.
      while(kind==='difficulty'&&height(n)&&n<=maximum&&suppressed(n))n+=direction*period;
      return kind!=='regular'&&n<period?null:n;
    }).filter(n=>height(n)&&n<=maximum);
    return direction<0?Math.max(0,...candidates):Math.min(maximum,...candidates);
  }
  function rulerMarks(view,width) {
    const span=view.to-view.from+1,step=rulerStep(view,width),marks=[];
    for(let h=Math.ceil(view.from/step)*step;h<=view.to&&marks.length<100;h+=step)marks.push({height:h,kind:'regular',label:format(h)});
    for(const [period,kind,prefix,minPixels] of [[210000,'halving','Halving',95],[2016,'difficulty','Difficulty',105]]) {
      if(period/span*width<minPixels)continue;
      for(let h=Math.max(period,Math.ceil(view.from/period)*period);h<=view.to&&marks.length<240;h+=period){if(kind==='difficulty'&&marks.some(m=>m.kind==='halving'&&Math.abs(m.height-h)/span*width<100))continue;marks.push({height:h,kind,label:prefix+' '+format(h/period),detail:prefix+' boundary · block '+format(h)});}
    }
    return marks.sort((a,b)=>a.height-b.height);
  }
  function mount({document:doc,root,workspace,api,refresh,select:selectIndex,notify,buildRange,openEntity,onFocus,onDetail,onEntity,loadHierarchy}) {
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(text,id,title,action)=>{const n=el('button',text);n.type='button';if(id)n.id=id;if(title){n.title=title;n.setAttribute('aria-label',title);}n.addEventListener('click',action);return n;};
    const entries=new Map(),indexSelections=new Map(),selectedTracks=new Set();let trackSelectionAnchor=null,selectingLabels=false,transport=null,snapshot={},selected='',skipContext=null,selection=null,playhead=null,healthy=false,busy=false,view={from:0,to:0},extent=0,fit=true,drawing=false,selectionChanging=false;
    const storageKey='gateway.timeline.workspace.v1';let preferences={};try{preferences=JSON.parse(doc.defaultView.localStorage.getItem(storageKey)||'{}')||{};}catch{}
    const recipes=new Map();
    const getRecipes=()=>[...recipes.values()];
    let presentation=null,registrySerial=0,registryReady=false,registryError='';
    const definitionFor=id=>(snapshot.definitions||[]).find(d=>d.id===id)||recipes.get(id);
    function select(id,nextView,activate=true){skipContext=id;const d=definitionFor(id);selectIndex(d?.owner||id,nextView,activate);if(d?.owner){selected=id;skipContext=id;selection={id,kind:'track'};render();}}
    let trackHeight=Math.max(doc.defaultView.matchMedia('(pointer:coarse)').matches?42:24,Math.min(220,Number(preferences.trackZoomHeight)||24)),spaceHeld=false,spaceDragged=false,drag=null,suppressClick=false,hovering=false;
    const pointers=new Map();let pinch=null;
    let hierarchy=[],hierarchySerial=0,hierarchyRequest=null,hierarchyBusy=false,entityTimer=null,hierarchyError='',focusedResource=null,observedTip='',observedStale='',tipHeight=null,validationRequest=null;const resourceAnchors=new Map();
    const hierarchyCache=new Map();
    const frame=()=>hierarchy.at(-1),navView=()=>frame()?.view||view,navExtent=()=>frame()?Math.max(0,(frame().count??1)-1):extent;
    // Zoom history contains view coordinates only. Resource history, marks
    // and playhead belong to their own controls. Never reopen old metadata.
    const previousViews=[];
    let lastWheel=0;
    function bookmark(depth=hierarchy.length){
      const parent=hierarchy[depth-1];
      return {depth,key:parent&&parentKey(parent),hash:parent?.block_hash,fit:!depth&&fit,...(parent?.view||view)};
    }
    function sameRange(a,b){return a.from===b.from&&a.to===b.to;}
    function rememberView(before,gesture){
      const now=Date.now(),wheel=gesture==='wheel';
      const prior=previousViews.at(-1);
      const sameLevel=prior&&prior.depth===before.depth&&prior.key===before.key&&prior.hash===before.hash;
      const continued=wheel&&lastWheel&&now-lastWheel<320&&sameLevel;
      lastWheel=wheel?now:0;
      if(continued)return;
      if(gesture&&!wheel){
        if(gesture.viewRemembered)return;
        gesture.viewRemembered=true;
      }
      if(sameLevel&&sameRange(prior,before))return;
      previousViews.push(before);
      if(previousViews.length>32)previousViews.shift();
    }
    function previousView(){
      while(previousViews.length){
        const entry=previousViews.at(-1),parent=hierarchy[entry.depth-1];
        if(!entry.depth||parent&&parentKey(parent)===entry.key&&parent.block_hash===entry.hash){
          if(entry.depth!==hierarchy.length||!sameRange(entry,navView()))return entry;
          // Keep the origin of an ongoing drag even if the pointer briefly
          // crosses its starting position.
          if(drag||pinch)return null;
        }
        previousViews.pop();
      }
    }
    function restoreView(){
      const saved=previousView();
      if(!saved)return;
      previousViews.pop();lastWheel=0;
      cancelHierarchy();hierarchyError='';hoverPoint=null;
      hierarchy.length=saved.depth;
      if(frame())frame().view=clampView(saved,navExtent());
      else{fit=saved.fit;view=clampView(saved,extent);}
      redraw();
    }
    function fullChain(){
      previousViews.length=0;lastWheel=0;hoverPoint=null;
      returnParent(-1);
    }
    function setNavView(value,gesture=pinch||drag){
      if(hierarchyBusy)cancelHierarchy();
      const next=clampView(value,navExtent());
      if(sameRange(next,navView()))return;
      rememberView(bookmark(),gesture);
      if(frame())frame().view=next;
      else{view=next;fit=false;}
    }
    function revealHeight(block){
      if(fit||block>=view.from&&block<=view.to)return;
      rememberView(bookmark(0));
      const span=view.to-view.from+1,from=Math.max(0,block-Math.floor(span/2));
      view=clampView({from,to:from+span-1},extent);
    }
    function save(){try{doc.defaultView.localStorage.setItem(storageKey,JSON.stringify({tracks:[],hiddenTracks:[],trackZoomHeight:trackHeight,collapsed:preferences.collapsed}));}catch{}}
    root.style.setProperty('--timeline-track-height',trackHeight+'px');
    root.classList.add('index-timeline');
    const inspector=el('section',undefined,'timeline-inspector');inspector.id='timeline-inspector';inspector.setAttribute('aria-label','Selection inspector');
    const inspectorTop=el('div',undefined,'timeline-inspector-top'),identity=el('div'),eyebrow=el('div','INDEX WORKSPACE','eyebrow');
    const title=el('h2','Select an index');title.id='timeline-selection-title';const status=el('span','','timeline-state');
    const subtitle=el('p','Explore your local coverage. Select a track, range or block.','timeline-description');
    identity.append(eyebrow,title);inspectorTop.append(identity,status,subtitle);
    const map=el('section',undefined,'inspector-coverage-map'),mapTitle=el('h3'),mapSummary=el('span'),mapRail=el('div',undefined,'inspector-rail'),mapScale=el('div',undefined,'inspector-scale');
    mapTitle.id='inspector-map-heading';map.setAttribute('aria-labelledby',mapTitle.id);
    mapRail.setAttribute('role','img');mapScale.setAttribute('aria-hidden','true');
    map.append(mapTitle,mapSummary,mapRail,mapScale);
    const activity=el('section',undefined,'inspector-activity'),activityText=el('span');
    activity.append(el('h3','Activity'),activityText);
    const meta=el('div',undefined,'timeline-selection-meta');meta.id='timeline-selection-meta';
    const controls=el('div',undefined,'timeline-inspector-controls'),switches=el('div',undefined,'timeline-switches'),actions=el('div',undefined,'timeline-selection-actions');
    function makeSwitch(text,control) {
      const label=el('label',undefined,'index-switch');label.append(el('span',text));const input=el('input');input.type='checkbox';input.setAttribute('role','switch');const track=el('span',undefined,'switch-track');track.setAttribute('aria-hidden','true');label.append(input,track);input.addEventListener('change',()=>change(control,input.checked));switches.append(label);return {label,input};
    }
    const on=makeSwitch('Indexing','on'),live=makeSwitch('Follow new blocks','live');
    const focus=button('Focus selection','timeline-focus','Zoom to selected coverage',()=>focusSelection());
    const inspect=button('Open in Explorer','timeline-open-entity',null,()=>{if(selection&&selection.kind==='block'&&healthy&&!current()?.locked)openEntity?.(selected,selection.from);});
    const build=button('Build this range','timeline-build-range',null,()=>{const ranges=selectedRanges();if(ranges.length===1&&current()?.definition.buildable&&!current()?.locked&&healthy&&!busy)prepareRange(ranges[0]);});
    actions.append(focus,inspect);controls.append(actions);
    const notice=el('p','','timeline-note');notice.id='timeline-selection-note';
    const selectionList=el('div',undefined,'timeline-selected-ranges');selectionList.id='timeline-selected-ranges';
    const advanced=el('details',undefined,'timeline-details');advanced.id='timeline-details';const summary=el('summary','Settings, jobs & records');advanced.append(summary);if(workspace)advanced.append(workspace);
    const heightForm=el('form',undefined,'timeline-selection-actions'),heightLabel=el('label','Look up block height '),heightInput=el('input'),heightSubmit=el('button','Look up hash'),hashOutput=el('output');
    heightInput.type='number';heightInput.min='0';heightInput.step='1';heightInput.required=true;heightSubmit.type='submit';
    heightLabel.append(heightInput);heightForm.append(heightLabel,heightSubmit,hashOutput);
    let lookupVersion=0,lookupTip;
    function clearHeightLookup(){lookupVersion++;hashOutput.textContent='';}
    heightInput.addEventListener('input',clearHeightLookup);
    heightForm.addEventListener('submit',async event=>{
      event.preventDefault();
      const h=heightInput.valueAsNumber;
      if(!height(h))return;
      const version=++lookupVersion;
      hashOutput.textContent='Reading hash…';
      try{
        const result=await api('lookup?index=block-height&key='+h);
        if(version===lookupVersion)hashOutput.textContent=result.rows?.[0]?.block||'Outside available block hash coverage.';
      }catch(error){if(version===lookupVersion)hashOutput.textContent=error.message;}
    });
    inspector.append(inspectorTop,map,meta,activity,controls,heightForm,selectionList,notice,advanced);
    const editor=el('section',undefined,'timeline-editor');editor.setAttribute('aria-label','Index timeline');
    const icon=(paths,engraving)=>{const svg=doc.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');for(const d of paths){const path=doc.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',d);path.setAttribute('class','timeline-standard');svg.append(path);}
      const die=doc.createElementNS(svg.namespaceURI,'path');
      die.setAttribute('class','timeline-engraving');die.setAttribute('display','none');die.setAttribute('d',engraving);
      svg.append(die);return svg;};
    const controlBar=el('div',undefined,'timeline-control-bar'),transportSlot=el('div',undefined,'timeline-transport-slot');transportSlot.id='timeline-transport-slot';
    const navigation=el('div',undefined,'timeline-navigation');
    const fitButton=button('','timeline-fit','Fit the whole chain',fullChain);
    fitButton.append(icon(['M4 12h16','m8 8-4 4 4 4','m16 8 4 4-4 4'],'M2 5v14M22 5v14M9 8l-4 4 4 4m6-8 4 4-4 4M5 12h14M12 3v3m0 12v3'));navigation.append(fitButton);controlBar.append(transportSlot,navigation);
    // The shell address is the only resource address input. Timeline controls
    // live beside the ruler rather than in a separate lower controls panel.
    const rulerRow=el('div',undefined,'timeline-ruler-row'),rulerLabel=el('div',undefined,'timeline-ruler-label'),ruler=el('div',undefined,'timeline-ruler');ruler.id='timeline-ruler';
    ruler.tabIndex=0;ruler.setAttribute('role','slider');ruler.setAttribute('aria-label','Timeline playhead');ruler.setAttribute('aria-orientation','horizontal');ruler.addEventListener('keydown',positionKey);
    rulerRow.append(rulerLabel,ruler);
    const trackArea=el('div',undefined,'timeline-track-area'),trackViewport=el('div',undefined,'timeline-track-viewport');trackViewport.id='timeline-track-viewport';const playheadOverlay=el('div',undefined,'timeline-playhead-overlay'),playheadLine=el('div',undefined,'timeline-playhead-line'),hoverOverlay=el('div',undefined,'timeline-playhead-overlay'),hoverLine=el('div',undefined,'timeline-hover-line');playheadOverlay.setAttribute('aria-hidden','true');playheadOverlay.hidden=true;playheadOverlay.append(playheadLine);hoverOverlay.setAttribute('aria-hidden','true');hoverOverlay.hidden=true;hoverOverlay.append(hoverLine);let hoverPoint=null,shiftHeld=false;
    const recipeRows=el('div',undefined,'presentation-rows');recipeRows.hidden=true;
    const tableRows=el('div',undefined,'tf-tracks');tableRows.hidden=true;
    let tableFields=null,tableControls=null;
    const addRow=el('div',undefined,'timeline-add-track-row');
    const addButton=button('+','timeline-add-index','Add to timeline',()=>openAddDialog());
    addButton.className='timeline-add-circle';addButton.setAttribute('aria-haspopup','dialog');
    addRow.append(addButton,el('span','Add to timeline','timeline-add-label'));trackViewport.append(tableRows,recipeRows,addRow);
    const dialog=el('dialog',undefined,'timeline-add-dialog'),dialogTitle=el('h2','Add to timeline');
    dialogTitle.id='timeline-add-title';dialog.setAttribute('aria-labelledby',dialogTitle.id);
    const choices=el('div',undefined,'presentation-actions'),formHost=el('div',undefined,'timeline-tracks-panel');
    const registryStatus=el('p','','presentation-status');registryStatus.setAttribute('role','status');
    const sourceTracks=()=>['block-height','headers','blocks'].map(id=>({id}));
    const pickRecipe=button('Use profile recipe',null,null,()=>{presentation.begin('track');formHost.hidden=false;formHost.querySelector('[aria-label="Recipe to add"]')?.focus();});
    const createRecipe=button('Open Table',null,null,()=>{dialog.close();doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:recipe-editor'));});
    const category=button('Add category',null,null,()=>{presentation.begin('category');formHost.hidden=false;formHost.querySelector('input')?.focus();});
    const close=button('Close',null,null,()=>dialog.close());
    choices.append(createRecipe,pickRecipe,category);dialog.append(dialogTitle,choices,registryStatus,formHost,close);doc.body.append(dialog);
    function openAddDialog(editing=false){
      dialogTitle.textContent=editing?'Timeline row settings':'Add to timeline';formHost.hidden=!editing;choices.hidden=editing;
      if(!dialog.open)dialog.showModal();
      if(!editing){if(tableControls)category.focus();else{refreshRecipes();pickRecipe.focus();}}
    }
    async function refreshRecipes(){
      const serial=++registrySerial;
      try{
        const value=await api('recipe-tracks');
        if(serial!==registrySerial)return;
        if(!Array.isArray(value?.recipes))throw Error('The recipe registry returned an unreadable list.');
        combinedCache=null;recipes.clear();
        for(const item of value.recipes){
          if(!item.id||!item.revision||['headers','blocks','block-height'].includes(item.id))continue;
          recipes.set(item.id,{...item,name:item.title||item.id,savedRecipe:true,buildable:item.runnable===true});
        }
        registryReady=true;registryError='';
        registryStatus.textContent=recipes.size?'Profile recipes are saved on this device. Table formulas appear on Timeline automatically.':'This profile has no saved recipes. Open Table and add a field to see it on Timeline.';
        presentation?.refresh();transport?.update(snapshot);if(!compact.hidden)drawPositionLane(compactScrubber);
        doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:recipe-registry'));
      }catch(error){
        if(serial===registrySerial){
          registryReady=false;registryError='Could not read profile recipes. '+error.message;registryStatus.textContent=registryError;
          transport?.update(snapshot);if(!compact.hidden)drawPositionLane(compactScrubber);doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:recipe-registry'));
        }
      }
    }
    // Refresh only coverage during a run. Rebuilding the registry would
    // interrupt keyboard focus and reset the track settings form.
    let coverageRequest=false,lastCoverageRead=0,lastRunPosition='';
    async function refreshRunCoverage(){
      const run=snapshot.run?.run;
      if(!registryReady||!healthy||coverageRequest||!run||!['running','waiting','pausing'].includes(run.state))return;
      const positions=(run.consumers||[]).filter(c=>c.recipe_revision&&recipes.get(c.index)?.revision===c.recipe_revision&&!recipes.get(c.index).coverage_truncated)
        .map(c=>[c.index,c.recipe_revision,c.height,c.added_blocks,c.reused_blocks]);
      if(!positions.length)return;
      const key=JSON.stringify([run.id,positions]),now=Date.now();
      if(key===lastRunPosition||now-lastCoverageRead<4000)return;
      const serial=registrySerial;
      coverageRequest=true;lastCoverageRead=now;
      try{
        const result=await api('recipe-tracks');
        if(serial!==registrySerial||!Array.isArray(result?.recipes)||snapshot.run?.run?.id!==run.id)return;
        for(const item of result.recipes){
          const d=recipes.get(item.id);
          if(d&&item.revision===d.revision){
            d.coverage=item.coverage;d.coverage_truncated=item.coverage_truncated;d.coverage_error=item.coverage_error;
          }
        }
        lastRunPosition=key;combinedCache=null;presentation?.draw();
        if(!compact.hidden)drawPositionLane(compactScrubber);
      }catch{ /* Retain the last confirmed ranges and retry on the next poll. */ }
      finally{coverageRequest=false}
    }
    function makeScrollbar(axis) {
      const bar=el('div',undefined,'timeline-scrollbar timeline-scrollbar-'+axis);bar.id='timeline-scrollbar-'+axis;bar.dataset.axis=axis;
      const thumb=el('div',undefined,'timeline-scroll-thumb');thumb.tabIndex=0;thumb.setAttribute('role','scrollbar');thumb.setAttribute('aria-orientation',axis);thumb.setAttribute('aria-label',axis==='horizontal'?'Visible block range':'Visible index tracks');thumb.setAttribute('aria-controls',axis==='horizontal'?'timeline-ruler':'timeline-track-viewport');
      const start=button('',null,axis==='horizontal'?'Change first visible block':'Increase or decrease track height from the top',()=>{}),end=button('',null,axis==='horizontal'?'Change last visible block':'Increase or decrease track height from the bottom',()=>{});
      for(const [handle,edge] of [[start,'start'],[end,'end']]){handle.className='timeline-scroll-handle '+edge;handle.dataset.edge=edge;handle.setAttribute('role','slider');handle.setAttribute('aria-orientation',axis);thumb.append(handle);}
      bar.append(thumb);return {bar,thumb,start,end,axis};
    }
    const horizontal=makeScrollbar('horizontal'),vertical=makeScrollbar('vertical'),scrollbarRow=el('div',undefined,'timeline-scrollbar-row');
    const rangeTools=el('div',undefined,'timeline-scrollbar-spacer timeline-view-tools');
    rangeTools.setAttribute('role','group');rangeTools.setAttribute('aria-label','Timeline zoom');
    const previousButton=button('','timeline-previous-view','Previous view on the timeline',restoreView);
    const fullButton=button('','timeline-full-chain','Full chain · fit the entire Bitcoin timeline',fullChain);
    previousButton.append(icon(['M10 5 3 12l7 7','M3 12h12a6 6 0 0 1 6 6v1'],'M10 5 3 12l7 7M3 12h12a6 6 0 0 1 6 6v1'),el('span','Previous view'),el('span','Prev','timeline-view-short'));
    fullButton.append(icon(['M3 5v14M21 5v14','M9 8l-4 4 4 4m6-8 4 4-4 4M5 12h14'],'M3 5v14M21 5v14M9 8l-4 4 4 4m6-8 4 4-4 4M5 12h14'),el('span','Full chain'),el('span','Full','timeline-view-short'));
    rangeTools.append(previousButton,fullButton);
    scrollbarRow.append(rangeTools,horizontal.bar);trackArea.append(trackViewport,vertical.bar,playheadOverlay,hoverOverlay);
    const footer=el('div',undefined,'timeline-footer'),legend=el('div',undefined,'timeline-legend');
    const earlierKey=el('span',undefined,'timeline-legend-item');
    earlierKey.append(el('i',undefined,'timeline-swatch earlier'),el('span','Read-only'));
    earlierKey.title='Blocks available from the earlier Gateway archive. Arming Raw Blocks saves a separate copy.';
    earlierKey.hidden=true;
    legend.append(earlierKey);
    for(const [cls,text] of [['saved','Available locally'],['potential','Potential · not stored'],['partial','Mixed coverage · zoom in'],['requested','Requested work']]){const item=el('span',undefined,'timeline-legend-item'),swatch=el('i',undefined,'timeline-swatch '+cls);swatch.setAttribute('aria-hidden','true');item.append(swatch,el('span',text));legend.append(item);}
    const viewportLabel=el('span','','timeline-viewport-label');viewportLabel.id='timeline-viewport-label';footer.append(legend,viewportLabel);
    const help=el('details',undefined,'timeline-help');help.append(el('summary','Navigation help'));
    const instructions=el('p','Arm the indexes you want, choose Live on tracks that should follow new blocks, set a shared In and Out, then press Play to review the start boundaries and each track’s requirements before starting. Requirements and run status appear in the top-left panel. Changes while running are staged for a later reviewed Start; the active scope remains unchanged. A marked Out is a hard cap for every track. Click a lane or enter a resource in the address bar to move the playhead; I sets In and O sets Out. Shift + click track labels selects a sibling range of tracks; Delete opens their exact deletion scope. Hold Shift over a track to preview its origin or saved end; Shift + click moves the playhead there. Drag either range handle to move it; right-click clears it. Delete clears a focused handle only when no tracks are selected. Left / Right steps one item, Shift + Left / Right jumps to the previous / next ruler notch at the current zoom, Home / End moves to the current parent bounds, and Up / Down returns to the parent or explores the focused item. Enter also explores; Escape returns to the parent. Navigation never starts indexing. Vertical wheel scrolling moves through tracks; when collapsed, it scrolls the visible details. Ctrl / Command + wheel or trackpad/touch pinch over the time area zooms at the pointer. Horizontal trackpad scrolling or Shift + wheel pans. Alt + wheel over expanded lanes resizes tracks. The label column always scrolls vertically. Hold Space and drag to pan in both directions. + / − zooms. Previous view restores the last visible range. Full chain shows every block. Both keep the playhead and marks.','timeline-instructions');instructions.id='timeline-instructions';help.append(instructions);
    const coverageDetails=el('details',undefined,'timeline-exact'),coverageSummary=el('summary','Exact coverage'),coverageList=el('div',undefined,'timeline-exact-list');coverageDetails.append(coverageSummary,coverageList);
    const tooltip=el('div',undefined,'timeline-tooltip');tooltip.hidden=true;tooltip.setAttribute('role','tooltip');
    help.firstChild.textContent='?';help.firstChild.setAttribute('aria-label','Timeline navigation help');help.firstChild.title='Timeline navigation help';controlBar.append(help);inspector.append(coverageDetails);
    instructions.tabIndex=0;instructions.setAttribute('role','region');instructions.setAttribute('aria-label','Timeline navigation instructions');
    function positionHelp(){if(!help.open)return;const rect=help.firstChild.getBoundingClientRect(),margin=12,width=Math.min(380,winWidth()-margin*2),above=rect.top-margin-6,below=doc.defaultView.innerHeight-rect.bottom-margin-6,up=above>=below;instructions.style.width=width+'px';instructions.style.maxHeight=Math.max(40,Math.min(360,up?above:below))+'px';instructions.style.left=Math.max(margin,Math.min(rect.right-width,winWidth()-width-margin))+'px';instructions.style.top=(up?Math.max(margin,rect.top-instructions.getBoundingClientRect().height-6):rect.bottom+6)+'px';}
    function winWidth(){return doc.documentElement.clientWidth||doc.defaultView.innerWidth;}
    help.addEventListener('toggle',positionHelp);doc.defaultView.addEventListener('resize',positionHelp);
    doc.addEventListener('pointerdown',event=>{if(help.open&&!help.contains(event.target))help.open=false;},{capture:true});
    doc.addEventListener('keydown',event=>{if(help.open&&event.key==='Escape'){event.preventDefault();event.stopPropagation();help.open=false;help.firstChild.focus({preventScroll:true});}},{capture:true});
    doc.defaultView.addEventListener('blur',()=>{help.open=false;});
    const collapse=button('','timeline-collapse','Collapse index tracks',()=>setCollapsed(root.dataset.timelineCollapsed!=='true'));collapse.append(icon(['M8 8h8','m8 15 4-4 4 4'],'M3 8h18M6 17l6-6 6 6M12 4v4'));collapse.setAttribute('aria-expanded','true');collapse.setAttribute('aria-controls','timeline-track-viewport');collapse.className='timeline-pull-tab';editor.append(collapse);
    const compact=el('div',undefined,'timeline-compact');compact.hidden=true;
    const compactLabel=el('div',undefined,'timeline-compact-label');compactLabel.setAttribute('role','group');compactLabel.setAttribute('aria-label','Timeline playback and navigation');
    const compactScrubber=el('canvas',undefined,'timeline-compact-lane');compactScrubber.id='timeline-compact-scrubber';compactScrubber.tabIndex=0;compactScrubber.setAttribute('role','slider');compactScrubber.setAttribute('aria-label','Timeline playhead');compactScrubber.setAttribute('aria-orientation','horizontal');compactScrubber.addEventListener('keydown',positionKey);
    compactScrubber.addEventListener('click',event=>{if(suppressClick||spaceHeld)return;focusPosition(heightAt(event.clientX),true);});
    compactScrubber.addEventListener('dblclick',()=>zoomIntoFocus());
    compact.append(compactLabel,compactScrubber);
    const hierarchyBar=el('div',undefined,'timeline-hierarchy-bar'),breadcrumbs=el('nav',undefined,'timeline-breadcrumbs'),hierarchyNote=el('span','','timeline-hierarchy-note');breadcrumbs.id='timeline-breadcrumbs';breadcrumbs.setAttribute('aria-label','Timeline hierarchy');hierarchyNote.id='timeline-hierarchy-note';hierarchyNote.setAttribute('role','status');hierarchyBar.append(breadcrumbs,hierarchyNote);rulerLabel.append(hierarchyBar);
    const upper=el('div',undefined,'timeline-upper-workspace'),viewport=el('section',undefined,'workspace-viewport');viewport.id='workspace-viewport';viewport.setAttribute('aria-label','Resource visualization');
    const fullscreen=button('⛶','workspace-viewport-fullscreen','Fullscreen resource visualization',()=>{});fullscreen.setAttribute('aria-pressed','false');
    const viewportBody=el('div',undefined,'workspace-viewport-body');viewportBody.id='workspace-viewport-body';viewportBody.append(el('p','Select a block to view its transactions.','workspace-viewport-empty'));
    viewport.append(fullscreen,viewportBody);upper.append(inspector,viewport);
    editor.append(controlBar,rulerRow,compact,trackArea,scrollbarRow,footer,tooltip);root.append(upper,editor);
    function setCollapsed(value,focusControl=true){help.open=false;value=Boolean(value);if(value&&focusControl){skipContext=null;selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}preferences.collapsed=value;save();root.dataset.timelineCollapsed=String(value);compact.hidden=!value;trackArea.hidden=footer.hidden=value;collapse.title=value?'Expand index tracks':'Collapse index tracks';collapse.setAttribute('aria-label',collapse.title);collapse.setAttribute('aria-expanded',String(!value));doc.defaultView.dispatchEvent(new doc.defaultView.Event('gateway:timeline-layout'));draw();if(focusControl)collapse.focus({preventScroll:true});}
    function current(){const d=definitionFor(selected);return d?trackModel(d,snapshot):null;}
    function parentKey(value){return [value.kind,value.height,value.txIndex??'',value.outputIndex??''].join(':');}
    function coordinate(value){if(value.kind==='block')return value.height+'.bitcoin';if(value.kind==='transaction')return value.txIndex+'.'+value.height+'.bitcoin';if(value.kind==='input')return 'i'+value.inputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';if(value.kind==='output')return value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';return value.satOffset+'.'+value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';}
    function childEntity(index){const p=frame();if(!p)return {kind:'block',height:index,address:index+'.bitcoin'};const value=p.kind==='block'?{kind:'transaction',height:p.height,txIndex:index}:p.kind==='transaction'?{kind:'output',height:p.height,txIndex:p.txIndex,outputIndex:index}:{kind:'satpoint',height:p.height,txIndex:p.txIndex,outputIndex:p.outputIndex,satOffset:index};return {...value,address:coordinate(value)};}
    function positionLabel(index){const p=frame();return (p?(p.kind==='block'?'Transaction ':p.kind==='transaction'?'Output ':'Output-local sat '):'Block ')+format(index);}
    function cancelHierarchy(){hierarchySerial++;hierarchyRequest?.abort();hierarchyRequest=null;validationRequest?.abort();validationRequest=null;hierarchyBusy=false;doc.defaultView.clearTimeout(entityTimer);entityTimer=null;}
    function fitCurrentLevel(){cancelHierarchy();hierarchyError='';if(frame())frame().view={from:0,to:navExtent()};else{fit=true;view={from:0,to:extent};}redraw();}
    function returnParent(index,inspect=false){const parent=index<0?hierarchy[0]:hierarchy[index];cancelHierarchy();hierarchy=index<0?[]:hierarchy.slice(0,index+1);hierarchyError='';if(index<0){fit=true;view={from:0,to:extent};}redraw();if(inspect&&parent){const value={kind:parent.kind,height:parent.height,txIndex:parent.txIndex,outputIndex:parent.outputIndex};onEntity?.({...value,address:coordinate(value)},{immediate:true});}}
    function ascend(){if(frame())returnParent(hierarchy.length-2,true);else fitCurrentLevel();}
    function invalidateAnchor(block,message='The selected block changed. Zoom into its current contents again.'){cancelHierarchy();for(const [key,item] of hierarchyCache)if(item.height===block)hierarchyCache.delete(key);if(hierarchy.some(p=>p.height===block)){hierarchy=[];view=clampView({from:block,to:block},extent);fit=false;hierarchyError=message;}if(focusedResource?.height===block)focusedResource=null;}
    function rememberAnchor(metadata){
      if(metadata?.block_hash&&height(metadata.height)){const before=resourceAnchors.get(metadata.height);if(before&&before!==metadata.block_hash)invalidateAnchor(metadata.height);resourceAnchors.delete(metadata.height);resourceAnchors.set(metadata.height,metadata.block_hash);while(resourceAnchors.size>16)resourceAnchors.delete(resourceAnchors.keys().next().value);}
    }
    function acceptResource(value,metadata,{preserveFocus=false}={}){
      rememberAnchor(metadata);
      if(value?.resolved&&!preserveFocus)focusedResource=value;
      if(metadata&&['block','transaction','output'].includes(metadata.kind)&&height(metadata.height)&&(metadata.count==null||height(metadata.count))){const checked={...metadata,count:height(metadata.count)?metadata.count:null};hierarchyCache.delete(parentKey(checked));hierarchyCache.set(parentKey(checked),checked);while(hierarchyCache.size>16)hierarchyCache.delete(hierarchyCache.keys().next().value);const active=hierarchy.find(p=>parentKey(p)===parentKey(checked));if(active&&checked.count!==null){if(checked.count===0){cancelHierarchy();hierarchy=hierarchy.slice(0,hierarchy.indexOf(active));hierarchyError='This verified parent has no children.';}else{active.count=checked.count;active.entries=checked.entries;active.view=clampView(active.view,checked.count-1);if(active.focused>=checked.count)active.focused=null;}}}
      const p=frame();if(!preserveFocus&&p&&value?.height===p.height){if(p.kind==='block'&&height(value.txIndex))p.focused=value.txIndex;else if(p.kind==='transaction'&&value.txIndex===p.txIndex&&height(value.outputIndex))p.focused=value.outputIndex;else if(p.kind==='output'&&value.txIndex===p.txIndex&&value.outputIndex===p.outputIndex&&height(value.satOffset))p.focused=value.satOffset;}
      if(value?.resolved&&!preserveFocus)transport?.acceptGlobalResource({...value,metadata});draw();
    }
    function focusHeight(block,immediate=true){if(!height(block))return;dimensions();revealHeight(block);focusBlock(block,immediate);}
    function resetPosition(block){
      if(!height(block))return false;
      cancelPendingNavigation();hierarchy=[];focusedResource=null;hoverPoint=null;
      dimensions();playhead=clamp(block,0,extent);
      revealHeight(playhead);
      root.dataset.playhead=String(playhead);return true;
    }
    // Setup changes the shared position without resolving or inspecting it.
    function setPlayheadWithoutNavigation(block){
      if(!resetPosition(block))return false;
      transport?.acceptGlobalResource(result.getNavigationPoint());draw();return true;
    }
    // A table selection already identifies its owner. Only expand levels with
    // known bounds, and never resolve the row again through the ruler handlers.
    function focusTableRow(value){
      if(!height(value?.height)||!['block','transaction','output','input','witness','script'].includes(value.kind))return null;
      dimensions();
      if(value.height>extent)return null;
      const before=bookmark(),chain=bookmark(0);
      resetPosition(value.height);
      rememberAnchor(value);
      const block_hash=resourceAnchors.get(playhead);
      function enter(parent,count,index){
        const cached=hierarchyCache.get(parentKey(parent));
        if(count==null&&block_hash&&cached?.block_hash===block_hash)count=cached.count;
        if(!height(count)||!height(index)||index>=count)return false;
        hierarchy.push({...parent,block_hash,count,view:{from:0,to:count-1},focused:index});
        return true;
      }
      if(value.kind!=='block'&&enter({kind:'block',height:playhead},value.transactionCount,value.txIndex)
          &&(value.kind==='output'||value.kind==='script'&&height(value.outputIndex))){
        enter({kind:'transaction',height:playhead,txIndex:value.txIndex},value.outputCount,value.outputIndex);
      }
      if(frame()){
        const sameParent=before.depth===hierarchy.length&&before.key===parentKey(frame())&&before.hash===frame().block_hash;
        if(sameParent&&!sameRange(before,navView()))rememberView(before);
        else if(!sameParent)rememberView(chain);
      }
      const point=result.getNavigationPoint();
      focusedResource={...point,fromTable:true};
      transport?.acceptGlobalResource(point);redraw();return point;
    }
    // A resolved response is evidence, not a fresh user navigation. It may
    // complete after a newer zoom began. Explicit navigation cancels that zoom
    // at intent time; passive echoes still update/recheck the block anchor.
    function syncResource(value,metadata,{preserveFocus=false}={}){
      if(!height(value?.height))return;
      preserveFocus=preserveFocus||value.height===playhead&&(hierarchyBusy||focusedResource?.fromTable===true);
      if(!preserveFocus)focusHeight(value.height,true);
      acceptResource(value,metadata,{preserveFocus});
    }
    function focusPosition(index,immediate=true){if(!height(index)||index>navExtent())return;if(focusedResource?.fromTable)focusedResource=null;if(hierarchyBusy)cancelHierarchy();const visible=navView();if(index<visible.from||index>visible.to){const span=visible.to-visible.from+1,from=Math.max(0,index-Math.floor(span/2));setNavView({from,to:from+span-1});}if(!frame()){focusBlock(index,immediate);return;}const p=frame();p.focused=index;playhead=p.height;root.dataset.playhead=String(playhead);const entity=childEntity(index);transport?.acceptGlobalResource({...entity,block_hash:p.block_hash||resourceAnchors.get(p.height)});doc.defaultView.clearTimeout(entityTimer);entityTimer=null;if(immediate)onEntity?.(entity,{immediate:true});else entityTimer=doc.defaultView.setTimeout(()=>{entityTimer=null;onEntity?.(entity,{immediate:false});},1000);draw();}
    function positionKey(event){if(event.defaultPrevented||event.ctrlKey||event.metaKey||event.altKey)return;if(event.currentTarget===compactScrubber&&!event.shiftKey&&['ArrowLeft','ArrowRight','Home','End'].includes(event.key))skipContext=null;if(['+','='].includes(event.key)){event.preventDefault();zoom(.25);return;}if(event.key==='-'){event.preventDefault();zoom(2);return;}if(event.key==='Enter'||event.key==='ArrowDown'){event.preventDefault();zoomIntoFocus();return;}if(['Escape','ArrowUp'].includes(event.key)){event.preventDefault();ascend();return;}if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const v=navView(),focused=frame()?(frame().focused??v.from):(playhead??v.from);if(event.shiftKey&&['ArrowLeft','ArrowRight'].includes(event.key)){skipNotch(event.key==='ArrowLeft'?-1:1);return;}focusPosition(event.key==='Home'?0:event.key==='End'?navExtent():clamp(focused+(event.key==='ArrowLeft'?-1:1),0,navExtent()),true);}
    // Keep controls attached through polling and playhead changes. Parent
    // actions refer to the current hierarchy by depth, never a stale frame.
    const chainCrumb=button('Chain',null,'Return to the Bitcoin chain',()=>returnParent(-1,true));
    const selectedCrumb=button('',null,null,()=>zoomIntoFocus()),parentCrumbs=[];
    selectedCrumb.dataset.selected='true';
    breadcrumbs.append(chainCrumb);
    function markCurrent(node,current){
      const value=current?'page':'false';
      if(node.getAttribute('aria-current')!==value)node.setAttribute('aria-current',value);
    }
    function labelCrumb(node,label,title){
      if(node.textContent===label)return;
      node.textContent=label;node.title=title;node.setAttribute('aria-label',title);
    }
    let lastPath;
    function revealSelection(){
      if(selectedCrumb.parentNode && (!breadcrumbs.matches(':focus-within') || doc.activeElement===selectedCrumb))
        breadcrumbs.scrollLeft=breadcrumbs.scrollWidth;
    }
    const pathObserver=doc.defaultView.ResizeObserver?new doc.defaultView.ResizeObserver(revealSelection):null;
    pathObserver?.observe(breadcrumbs);
    function paintHierarchy(){
      const p=frame(),position=p?p.focused:playhead;
      markCurrent(chainCrumb,!p);
      while(parentCrumbs.length>hierarchy.length)parentCrumbs.pop().remove();
      for(const [i,parent] of hierarchy.entries()){
        if(!parentCrumbs[i]){
          const node=button('',null,null,()=>returnParent(i,true));
          breadcrumbs.insertBefore(node,selectedCrumb.parentNode?selectedCrumb:null);
          parentCrumbs.push(node);
        }
        const label=parent.kind==='block'?'Block '+format(parent.height):parent.kind==='transaction'?'TX '+format(parent.txIndex):'Output '+format(parent.outputIndex);
        labelCrumb(parentCrumbs[i],label,'Return to '+label);
        markCurrent(parentCrumbs[i],i===hierarchy.length-1);
      }
      if(height(position)){
        const label=positionLabel(position);
        labelCrumb(selectedCrumb,label,'Selected '+label+'. Explore selected item');
        if(!selectedCrumb.parentNode)breadcrumbs.append(selectedCrumb);
      }else selectedCrumb.remove();
      root.dataset.hierarchy=p?.kind||'chain';root.dataset.hierarchyDepth=String(hierarchy.length);
      const path=breadcrumbs.textContent;
      if(lastPath!==path){
        lastPath=path;
        revealSelection();
      }
      const note=hierarchyBusy?'Loading selected parent…':hierarchyError||(p?(p.kind==='output'?'Output-local sat offsets':height(p.count)?format(p.count)+' '+(p.kind==='block'?'ordered transactions':'ordered outputs'):'Child count unavailable'):'Zoom into a block to explore its contents');
      if(hierarchyNote.textContent!==note)hierarchyNote.textContent=note;
    }
    async function descend(){
      if(hierarchyBusy||frame()?.kind==='output')return;const v=navView();if(v.from!==v.to)return;const parent=childEntity(v.from);if(!['block','transaction','output'].includes(parent.kind))return;
      cancelHierarchy();const ticket=hierarchySerial;hierarchyBusy=true;hierarchyError='';paintHierarchy();const controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null;hierarchyRequest=controller;
      try{const metadata=loadHierarchy?await loadHierarchy(parent,{signal:controller?.signal}):hierarchyCache.get(parentKey(parent));if(ticket!==hierarchySerial)return;if(!metadata||metadata.kind!==parent.kind||metadata.height!==parent.height||parent.txIndex!==undefined&&metadata.txIndex!==parent.txIndex||parent.outputIndex!==undefined&&metadata.outputIndex!==parent.outputIndex||!height(metadata.count))throw Error('Child count is unavailable. The timeline stays at its known parent.');if(metadata.count===0)throw Error('This verified parent has no children.');acceptResource(parent,metadata);if(ticket!==hierarchySerial)return;// Treat isolating a single item and opening it as one drill-down.
        if(previousViews.at(-1)?.depth!==hierarchy.length)rememberView(bookmark());
        hierarchy.push({...metadata,view:{from:0,to:metadata.count-1},focused:null});playhead=parent.height;hierarchyNote.textContent='';redraw();if(!focusedResource||coordinate(focusedResource)!==coordinate(parent))onEntity?.(parent,{immediate:false});}
      catch(error){if(ticket===hierarchySerial&&error.name!=='AbortError'){hierarchyError=error.message;notify?.(error.message,true);}}
      finally{if(ticket===hierarchySerial){hierarchyBusy=false;hierarchyRequest=null;paintHierarchy();}}
    }
    function zoomIntoFocus(){const v=navView(),n=frame()?(frame().focused??Math.floor((v.from+v.to)/2)):(height(playhead)?playhead:Math.floor((v.from+v.to)/2));if(n<v.from||n>v.to)return;if(v.from===n&&v.to===n){descend();return;}setNavView({from:n,to:n});redraw();}
    let combinedCache;
    function getCombinedCoverage(ids){
      if(tableControls&&(!ids||[...ids].every(id=>id.startsWith('table.'))))return tableControls.combined(ids?[...ids]:null);
      const keys=ids?[...new Set(ids)]:presentation?.recipeIds?.()||[];
      if(!registryReady)return {ids:keys,full:[],partial:[],complete:false};
      if(combinedCache&&keys.length===combinedCache.ids.length&&keys.every((id,i)=>id===combinedCache.ids[i]))return combinedCache;
      combinedCache=combineCoverage(keys.map(id=>{
        const d=recipes.get(id);
        if(!d||d.coverage_error)return {id,coverage:[],complete:false};
        const model=trackModel(d,snapshot);
        return {id,coverage:model.coverage,complete:model.complete};
      }));
      return combinedCache;
    }
    function drawPositionLane(canvas,entry){const p=frame(),v=navView(),span=v.to-v.from+1,w=Math.max(1,canvas.getBoundingClientRect().width),h=canvas===compactScrubber?30:laneHeight(entry),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=['dark','observatory'].includes(doc.documentElement.dataset.theme);canvas.width=Math.round(w*dpr);canvas.height=Math.round(h*dpr);canvas.dataset.kind=p?.kind||'chain';canvas.dataset.from=String(v.from);canvas.dataset.to=String(v.to);canvas.dataset.count=String(p?.count??extent+1);canvas.setAttribute('aria-valuemin','0');canvas.setAttribute('aria-valuemax',String(navExtent()));canvas.setAttribute('aria-valuenow',String(p?(p.focused??v.from):(playhead??v.from)));canvas.setAttribute('aria-valuetext',positionLabel(p?(p.focused??v.from):(playhead??v.from)));const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=dark?'#26332f':'#e9ebe3';ctx.fillRect(0,Math.max(3,h*.15),w,h*.7);const bins=Math.min(512,Math.floor(w),span),focused=p?p.focused:playhead;for(let i=0;i<bins;i++){const first=v.from+Math.floor(i*span/bins),last=v.from+Math.floor((i+1)*span/bins)-1,x=i/bins*w,width=w/bins,active=focused!==null&&focused>=first&&focused<=last;ctx.fillStyle=active?(dark?'#80baff':'#235fa1'):dark?'#375044':'#d6ddd2';ctx.fillRect(x+1,Math.max(3,h*.15),Math.max(1,width-2),h*.7);if(width>48){ctx.fillStyle=active?(dark?'#152637':'#ffffff'):(dark?'#e8f0e8':'#233e30');ctx.font='10px ui-monospace,monospace';ctx.textAlign='center';ctx.fillText(String(first)+(last>first?'…':''),x+width/2,h/2+3,Math.max(1,width-5));}}if(canvas===compactScrubber){if(!p)drawCompactProgress(ctx,w,h,dark);else{canvas.removeAttribute('aria-description');scanBubbles(canvas)}}if(canvas===compactScrubber&&focused!==null&&focused>=v.from&&focused<=v.to){const x=(focused-v.from+.5)/span*w;ctx.strokeStyle=dark?'#80baff':'#235fa1';ctx.lineWidth=2;ctx.beginPath();ctx.moveTo(x,0);ctx.lineTo(x,h);ctx.stroke();}if(entry){entry.markers.replaceChildren();entry.canvas.dataset.detail=p?.kind||'chain';entry.canvas.dataset.selection=JSON.stringify(selectedRanges(entry.d.id));}}
    function drawParentLane(e){const p=frame(),m=trackModel(e.d,snapshot),canvas=e.canvas,w=Math.max(1,canvas.getBoundingClientRect().width),h=laneHeight(e),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=['dark','observatory'].includes(doc.documentElement.dataset.theme),local=m.coverage.some(r=>r.from<=p.height&&r.to>=p.height);canvas.hidden=false;e.placeholder.hidden=true;e.markers.replaceChildren();canvas.width=Math.round(w*dpr);canvas.height=Math.round(h*dpr);canvas.dataset.detail='block-context';canvas.dataset.selection=JSON.stringify(selectedRanges(e.d.id));canvas.setAttribute('aria-label',e.d.name+' containing block '+format(p.height)+(local?' validated locally':' not stored locally'));const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=local?(dark?'#96c9ad':'#517965'):(dark?'#26332f':'#e9ebe3');ctx.fillRect(0,h*.25,w,h*.5);ctx.font='11px ui-monospace,monospace';ctx.textAlign='center';ctx.fillStyle=local?(dark?'#182d26':'#ffffff'):(dark?'#e8f0e8':'#233e30');ctx.fillText('Block '+format(p.height),w/2,h/2+4);}
    function dimensions(){const values=[snapshot.timeline?.tip_height,snapshot.timeline?.target_height];for(const d of snapshot.definitions||[])for(const r of trackModel(d,snapshot).coverage)values.push(r.to);for(const job of snapshot.jobs||[])if(!(snapshot.definitions||[]).find(d=>d.id===job.index)?.locked)values.push(job.to);extent=Math.max(0,...values.filter(height));view=fit?{from:0,to:extent}:clampView(view,extent);root.dataset.from=String(view.from);root.dataset.to=String(view.to);root.dataset.fit=String(fit);}
    const laneHeight=e=>Math.max(1,e.canvas.getBoundingClientRect().height||trackHeight);
    const laneAxis=()=>({block:'transactions',transaction:'outputs',output:'sats'})[frame()?.kind]||'blocks';
    function laneProjection(d){const model=trackModel(d,snapshot),p=frame(),currentView=navView();if(!p){const potential=model.potentialFrom===null||extent<model.potentialFrom?[]:intersect([{from:model.potentialFrom,to:extent}],view);return {kind:'blocks',model,view,coverage:model.coverage,potential};}if(d.savedRecipe||['headers','blocks','block-height'].includes(d.id))return {kind:'containing-block',model,view:currentView,coverage:[],potential:[],local:model.coverage.some(r=>r.from<=p.height&&r.to>=p.height),height:p.height};return {kind:'unsupported',model,view:currentView,coverage:[],potential:[]};}
    function recipePosition(d){
      const run=snapshot.run?.run;
      if(!healthy||!d?.savedRecipe||!['running','waiting','paused','pausing'].includes(run?.state))return null;
      const result=window.GatewayIndexProgress?.runProgress?.(d,snapshot);
      return result?.known?result:null;
    }
    function positionText(progress,short){
      const label=progress.statusLabel==='Running'?'Indexing':progress.statusLabel;
      const detail=height(progress.height)?'Block '+format(progress.height)+' of '+format(progress.to):'Starting';
      return short?progress.percentageText+' · '+detail:label+' · '+detail+' · '+progress.percentageText;
    }
    function drawRecipeProgress(canvas,d){
      const meter=canvas.parentElement?.querySelector?.('.recipe-run-position');
      if(!meter)return;
      const progress=recipePosition(d);
      meter.hidden=!progress;
      if(!progress)return;
      const text=positionText(progress,canvas.parentElement.clientWidth<270);
      if(meter.textContent!==text)meter.textContent=text;
      meter.title=progress.detail;
    }
    // This stripe is the scan cursor. It never changes the saved ranges or
    // claims skipped blocks have been stored in this recipe.
    function drawScan(ctx,v,w,h,progress,dark){
      if(!height(progress?.height)||progress.height<v.from||progress.from>v.to)return;
      const scale=w/(v.to-v.from+1);
      const left=Math.max(0,(progress.from-v.from)*scale);
      const right=Math.min(w,(progress.height-v.from+1)*scale);
      ctx.save();
      ctx.fillStyle=dark?'#f5c568':'#86570a';
      ctx.fillRect(left,h-2,right-left,2);
      if(progress.height<=v.to){
        ctx.fillStyle=dark?'#ffe8b8':'#6a4100';
        ctx.fillRect(Math.max(0,Math.min(w-3,right-1.5)),0,3,h);
      }
      ctx.restore();
    }
    // Bubbles follow the measured scan cursor. Coverage and hit targets stay on the canvas.
    const scanEffects=new WeakMap();
    function scanBubbles(canvas,v,progress){
      let effect=scanEffects.get(canvas);
      if(!height(progress?.height)||progress.height<v.from||progress.height>v.to||
          snapshot.run?.run?.state!=='running'||!['running','live'].includes(progress.state)){
        if(effect)effect.hidden=true;
        return;
      }
      const x=(progress.height-v.from+1)/(v.to-v.from+1);
      const width=canvas.clientWidth, left=canvas.offsetLeft, bottom=canvas.offsetTop+canvas.clientHeight;
      if(!effect){
        effect=el('span',undefined,'recipe-scan-bubbles');
        effect.setAttribute('aria-hidden','true');
        canvas.parentElement.append(effect);
        scanEffects.set(canvas,effect);
      }
      effect.hidden=false;
      effect.style.left=(left+Math.min(width-5,Math.max(5,x*width)))+'px';
      effect.style.top=bottom+'px';
    }
    function drawCompactProgress(ctx,w,h,dark){
      compactScrubber.removeAttribute('aria-description');
      if(tableControls){
        const coverage=getCombinedCoverage();
        window.GatewayTableTrackRanges.compact(compactScrubber,ctx,w,h,dark,navView(),coverage);
        if(!snapshot.run?.run){scanBubbles(compactScrubber);return;}
      }
      if(!snapshot.run?.run){scanBubbles(compactScrubber);return}
      const active=(snapshot.run.run.consumers||[])
        .filter(c=>!['complete','failed','cancelled'].includes(c.state))
        .map(c=>recipePosition(recipes.get(c.index))).filter(Boolean);
      scanBubbles(compactScrubber,navView(),active.length===1?active[0]:null);
      if(!active.length)return;
      const progress=active[0];
      if(active.length===1)drawScan(ctx,navView(),w,h,progress,dark);
      const text=active.length>1?active.length+' recipes active':w<240?progress.percentageText:positionText(progress,true);
      compactScrubber.setAttribute('aria-description',active.length===1?positionText(progress,false):text);
      if(w<70)return;
      ctx.save();ctx.font='600 11px system-ui';ctx.textBaseline='middle';ctx.textAlign='center';
      const width=Math.min(ctx.measureText(text).width+16,w-4);
      ctx.fillStyle=dark?'#102629':'#f7faf7';ctx.fillRect((w-width)/2,h/2-8,width,16);
      ctx.fillStyle=dark?'#a5f2df':'#16483d';ctx.fillText(text,w/2,h/2,width-8);ctx.restore();
    }
    function drawParentSummary(canvas,d){drawRecipeProgress(canvas,d);const projection=laneProjection(d),{model:m,view:v}=projection,w=Math.max(1,canvas.getBoundingClientRect().width),h=Math.max(.25,canvas.getBoundingClientRect().height),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=['dark','observatory'].includes(doc.documentElement.dataset.theme),span=v.to-v.from+1;canvas.width=Math.max(1,Math.round(w*dpr));canvas.height=Math.max(1,Math.round(h*dpr));canvas.dataset.kind=projection.kind;canvas.dataset.axis=laneAxis();canvas.dataset.parentKind=frame()?.kind||'chain';canvas.dataset.from=String(v.from);canvas.dataset.to=String(v.to);canvas.dataset.coverage=JSON.stringify(projection.coverage);canvas.dataset.potential=JSON.stringify(projection.potential);delete canvas.dataset.containingHeight;delete canvas.dataset.local;const context=canvas.getContext('2d');if(!context)return;context.scale(dpr,dpr);context.globalAlpha=healthy?1:.45;const ghost=dark?'#26332f':'#e9ebe3';let description=d.name+' · '+blockCount(m.total)+(d.coverage_truncated?' shown · partial saved coverage':' saved');if(projection.kind==='blocks'){context.fillStyle=ghost;for(const range of projection.potential)context.fillRect((range.from-v.from)/span*w,0,(range.to-range.from+1)/span*w,h);if(!m.locked)for(const bin of coverageBins(projection.coverage,v,w)){context.fillStyle=bin.count===bin.total?trackColor(d.id,dark):(dark?'#dcb97c':'#86682d');context.fillRect(bin.x,0,Math.max(.8,bin.width),h);if(bin.count<bin.total){context.clearRect(bin.x,h*.4,Math.max(.8,bin.width),Math.max(.3,h*.2));}}description+='; block-height axis '+labelRange(v)+(projection.potential.length?'; pale potential is not saved coverage':'');}else if(projection.kind==='containing-block'){canvas.dataset.containingHeight=String(projection.height);canvas.dataset.local=String(projection.local);context.fillStyle=projection.local?trackColor(d.id,dark):ghost;context.fillRect(0,0,w,h);description='Containing block '+format(projection.height)+' · '+d.name+(projection.local?' saved locally':' not established locally');}else if(projection.kind==='positions'){context.fillStyle=dark?'#375044':'#d6ddd2';context.fillRect(0,0,w,h);const focused=frame()?.focused;if(height(focused)&&focused>=v.from&&focused<=v.to){context.fillStyle=dark?'#80baff':'#235fa1';context.fillRect((focused-v.from)/span*w,0,Math.max(1,w/span),h);}description=d.name+' · '+positionLabel(v.from)+' to '+positionLabel(v.to)+'; position axis, not block coverage';}else{context.fillStyle=ghost;context.fillRect(0,0,w,h);context.globalAlpha=.35;context.fillStyle=dark?'#71847a':'#a9b2a3';for(let x=0;x<w;x+=7)context.fillRect(x,0,1,h);description=d.name+' · no track projection at this '+(frame()?.kind||'unknown')+' depth';}
    if(projection.kind!=='unsupported')positionDividers(context,v,canvas.dataset.axis,canvas.width,h,dpr,dark);
    const progress=projection.kind==='blocks'?recipePosition(d):null;
    scanBubbles(canvas,v,progress);
    if(projection.kind==='blocks'){
      if(progress){
        drawScan(context,v,w,h,progress,dark);
        description+=' · Gold line: '+positionText(progress,false);
        canvas.dataset.scanHeight=String(progress.height??'');
      }else delete canvas.dataset.scanHeight;
    }else delete canvas.dataset.scanHeight;
    canvas.title=description+(m.staged?'. '+m.staged.note:'');canvas.setAttribute('aria-label',canvas.title);}
    function drawHoverPlayhead(){
      tooltip.hidden=true;
      if(!hoverPoint||trackArea.hidden||root.dataset.timelineCollapsed==='true'){hoverOverlay.hidden=true;return;}
      const v=navView(),raw=heightAt(hoverPoint.x),position=!frame()&&shiftHeld?Math.min(navExtent(),previewBoundary(hoverPoint.definition,snapshot,raw)):raw;
      const axis=ruler.getBoundingClientRect(),area=trackArea.getBoundingClientRect();
      if(axis.width<=0){hoverOverlay.hidden=true;return;}
      const visible=clamp(position,v.from,v.to);
      hoverOverlay.hidden=false;hoverOverlay.style.left=(axis.left-area.left)+'px';hoverOverlay.style.width=axis.width+'px';hoverLine.style.left=((visible-v.from+.5)/(v.to-v.from+1)*100)+'%';hoverLine.dataset.position=String(position);hoverLine.dataset.boundary=String(shiftHeld&&!frame());
      // A transaction, output or sat position belongs to its containing block.
      if(healthy&&!drag&&!pinch&&!spaceHeld&&hoverPoint.definition?.layers?.length)
        showLayerCoverage(hoverPoint,frame()?.height??position);
    }
    function drawSharedPlayhead(){const p=frame(),v=navView(),position=p?p.focused:playhead;if(trackArea.hidden||root.dataset.timelineCollapsed==='true'||!height(position)||position<v.from||position>v.to){playheadOverlay.hidden=true;drawHoverPlayhead();return;}const axis=ruler.getBoundingClientRect(),area=trackArea.getBoundingClientRect();if(axis.width<=0){playheadOverlay.hidden=true;drawHoverPlayhead();return;}playheadOverlay.hidden=false;playheadOverlay.style.left=(axis.left-area.left)+'px';playheadOverlay.style.width=axis.width+'px';playheadLine.style.left=((position-v.from+.5)/(v.to-v.from+1)*100)+'%';playheadLine.dataset.position=String(position);playheadLine.dataset.axis=laneAxis();playheadLine.dataset.parentKind=p?.kind||'chain';playheadLine.dataset.from=String(v.from);playheadLine.dataset.to=String(v.to);drawHoverPlayhead();}

    function paintTrackSelection(){for(const[id,e]of entries){e.row.dataset.trackSelected=String(selectedTracks.has(id));e.head.setAttribute('aria-pressed',String(selectedTracks.has(id)));}root.dataset.selectedTrackCount=String(selectedTracks.size);}
    function requestSelectedDeletion(){const ids=[...new Set([...selectedTracks].map(id=>definitionFor(id)?.owner||id))];if(!ids.length)return false;doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:timeline-delete-selection',{detail:{indices:ids}}));return true;}
    doc.addEventListener('keydown',event=>{if(event.defaultPrevented||event.isComposing||event.repeat||event.ctrlKey||event.metaKey||event.altKey)return;const target=event.target;if(!root.contains(target)||target.closest?.('.index-help-trigger,.index-help-popover,input,textarea,select,[contenteditable]:not([contenteditable="false"]),dialog,[role="dialog"],[role="menu"]')||[...doc.querySelectorAll('dialog[open],.timeline-help[open],[role="menu"],[role="dialog"]')].some(node=>!node.hidden&&node.getClientRects().length))return;if(event.key==='Delete'&&requestSelectedDeletion()){event.preventDefault();event.stopImmediatePropagation();}else if(event.key==='Escape'&&selectedTracks.size>1){selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}},true);
    function heightAt(clientX){const rect=ruler.getBoundingClientRect(),v=navView(),span=v.to-v.from+1;return Math.min(v.to,v.from+Math.floor(clamp((clientX-rect.left)/Math.max(1,rect.width),0,1)*span));}
    function selectedRanges(id=selected){return transport?transport.getGlobalRanges():[];}
    function prepareRange(r){advanced.open=true;buildRange?.(definitionFor(selected)?.owner||selected,r.from,r.to);}
    function focusBlock(block,immediate=true){if(!height(block))return;if(focusedResource?.fromTable)focusedResource=null;if(hierarchyBusy)cancelHierarchy();if(frame()&&frame().height!==block){cancelHierarchy();hierarchy=[];}if(!selected){const d=definitionFor('headers')||snapshot.definitions?.[0];if(d)select(d.id,'providers',false);}playhead=clamp(block,0,extent);root.dataset.playhead=String(playhead);transport?.acceptGlobalResource({kind:'block',height:playhead,address:playhead+'.bitcoin',block_hash:resourceAnchors.get(playhead)});if(selected&&healthy&&!current()?.locked)onFocus?.({index:definitionFor(selected)?.owner||selected,height:playhead,immediate});draw();}
    function removeTrack(){return false;}
    function selectLane(id,view){select(id,view,root.dataset.activePane!=='index');}
    function hit(e,event){if(suppressClick||spaceHeld)return;if(trackModel(e.d,snapshot).locked){selectLane(e.d.id,'catalog');const block=heightAt(event.clientX);focusPosition(!frame()&&event.shiftKey?Math.min(extent,previewBoundary(e.d,snapshot,block)):block,true);return;}if(frame()){if(e.d.id!==selected)selectLane(e.d.id,'providers');if(['headers','blocks','block-height'].includes(e.d.id)){focusBlock(frame().height,true);return;}focusPosition(heightAt(event.clientX),true);return;}const block=heightAt(event.clientX);if(e.d.id!==selected)selectLane(e.d.id,e.d.buildable?'build':'providers');focusBlock(event.shiftKey?Math.min(extent,previewBoundary(e.d,snapshot,block)):block,true);}
    function activateLane(e){if(!e)return;if(view.to-view.from<64){const n=Math.floor((view.from+view.to)/2);choose({id:e.d.id,kind:'block',from:n,to:n});focusBlock(n,true);}else selectLane(e.d.id,e.d.buildable?'build':'providers');}
    function chooseSet(id,ranges,anchor){if(!id)return;const rs=normalizeRanges(ranges);if(transport){if(rs.length>1){notify?.('Use one shared In/Out interval; separate track ranges are reserved for a future update.',true);return;}if(rs.length)transport.setGlobalRange(rs[0].from,rs[0].to);return;}indexSelections.set(id,{ranges:rs,anchor:height(anchor)?anchor:null});}
    function choose(value){if(!value.id)return;chooseSet(value.id,[{from:value.from,to:value.to}],value.from);}
    // Look up the exact height in normalized ranges, never a screen pixel's
    // aggregate or a track's requested range. This also preserves interior gaps.
    function showLayerCoverage({x,y,definition:d},block){
      const lane=doc.elementFromPoint(x,y)?.closest('.presentation-lane');
      if(!lane||hoverDefinition(lane)!==d)return;
      const covered=(ranges=[])=>{
        let lo=0,hi=ranges.length;
        while(lo<hi){
          const mid=Math.floor((lo+hi)/2);
          if(ranges[mid].to<block)lo=mid+1;else hi=mid;
        }
        return lo<ranges.length&&ranges[lo].from<=block;
      };
      const {innerWidth,innerHeight}=doc.defaultView;
      const {top,bottom}=lane.getBoundingClientRect(),room=Math.max(top,innerHeight-bottom);
      const limit=clamp(Math.floor((room-84)/18),0,6);
      const buckets=[[],[],[],[],[]];
      let armed=0,missing=0,present=0;
      for(const layer of d.layers){
        const source=layer.id==='source.header'||layer.id==='source.block';
        const saved=covered(layer.ranges);
        const earlier=!saved&&covered(layer.readOnly);
        if(saved||earlier)present++;
        if(layer.armed){armed++;if(!saved)missing++;}
        const list=buckets[source?0:layer.armed?(saved?2:1):(saved?3:4)];
        if(list.length<limit)list.push({layer,saved,earlier});
      }
      const complete=armed&&!missing&&covered(d.completed);
      const summary=!armed?'No armed tracks':complete?'All armed tracks complete':format(armed-missing)+' of '+format(armed)+' armed tracks ready';
      const header=el('div',undefined,'timeline-layer-head');
      header.append(el('strong','Block '+format(block)),el('span',summary));
      tooltip.replaceChildren(header);
      tooltip.dataset.height=String(block);
      const rows=buckets.flat().slice(0,limit);
      for(const {layer,saved,earlier} of rows){
        const row=el('div',undefined,'timeline-layer-row');
        row.dataset.layer=layer.id;row.dataset.covered=String(saved||earlier);
        row.style.setProperty('--layer-color',earlier?'var(--earlier-source)':layer.color);
        const state=earlier?'Read-only':!saved?'No coverage':layer.id==='source.header'?'Checked':layer.id==='source.block'?'Retained':'Indexed';
        row.append(el('span',layer.name),el('small',(layer.armed?'Armed · ':'')+state));
        tooltip.append(row);
        if(saved||earlier)present--;
      }
      const rest=d.layers.length-rows.length;
      if(rest)tooltip.append(el('div',format(rest)+' more · '+format(present)+' covered · '+format(rest-present)+' without coverage','timeline-layer-more'));
      tooltip.hidden=false;
      const box=tooltip.getBoundingClientRect();
      if(box.height+14>room){tooltip.hidden=true;return;}
      tooltip.style.left=clamp(x+12,8,innerWidth-box.width-8)+'px';
      tooltip.style.top=(top>=box.height+14?top-box.height-6:bottom+6)+'px';
    }
    const intersect=(ranges,r)=>ranges.filter(x=>x.from<=r.to&&x.to>=r.from).map(x=>({from:Math.max(r.from,x.from),to:Math.min(r.to,x.to)}));
    function zoom(factor,anchor=.5,gesture){dimensions();const v=navView(),span=v.to-v.from+1,total=navExtent()+1;if(span===1&&factor<1){descend();return;}if(frame()&&factor>1&&span===total){returnParent(hierarchy.length-2);redraw();return;}const target=Math.max(1,Math.min(total,Math.round(span*factor))),center=v.from+span*anchor;setNavView({from:Math.max(0,Math.round(center-target*anchor)),to:Math.max(0,Math.round(center-target*anchor))+target-1},gesture);redraw();}
    function getSkipState(direction){
      const d=tableControls?.lookup(skipContext)||definitionFor(skipContext),bounds=indexBounds(d,snapshot),block=frame()?.height??playhead??view.from;
      if(!bounds||!height(block))return null;
      let edge=direction>0&&height(bounds.from)&&bounds.from>0&&block<bounds.from?'start':direction<0&&height(bounds.to)&&block>bounds.to?'end':null;
      let target=edge==='start'?bounds.from:edge==='end'?bounds.to:null;
      if(!edge&&!frame()){
        const stops=[...(height(bounds.from)?[bounds.from]:[]),...(height(bounds.to)?[bounds.to]:[]),...bounds.ranges.flatMap(r=>[r.from,r.to])].filter(n=>direction>0?n>block:n<block);
        const nearest=direction>0?Math.min(...stops):Math.max(...stops),notch=rulerNotch(view,ruler.clientWidth||800,block,direction,extent,false);
        if(height(nearest)&&(direction>0?nearest<=notch:nearest>=notch)){target=nearest;edge=nearest===bounds.from?'start':nearest===bounds.to?'end':bounds.ranges.some(r=>r.from===nearest)?'range start':'range end';}
      }
      if(!edge)return null;
      const hashes=snapshot.timeline?.tracks?.find(t=>t.id==='block-height'),hashEnd=hashes?.coverage_complete===true?hashes.coverage?.at(-1)?.to:null;
      const tip=Math.max(height(hashEnd)?hashEnd:-1,snapshot.timeline?.tip_known===false?-1:(snapshot.timeline?.tip_height??-1));
      const reason=!healthy?'Index status is unavailable.':!height(tip)?'Block hash coverage is unavailable.':target>tip?'The index '+edge+' is beyond available block hash coverage.':'';
      const titleEdge=edge.startsWith('range ')?'indexed '+edge:'index '+edge;
      return {edge,height:target,disabled:!!reason,label:'Go to '+titleEdge+' at block '+format(target),title:'Go to '+titleEdge+': '+d.name+', block '+format(target)+' ('+bounds.source+'). Shift + '+(direction>0?'Right':'Left')+'. Navigation starts no indexing.'+(reason?' '+reason:'')};
    }
    function skipNotch(direction){
      const boundary=getSkipState(direction);
      if(boundary){if(boundary.disabled){notify?.(boundary.title,true);return;}cancelHierarchy();hierarchy=[];hierarchyError='';dimensions();const block=boundary.height;revealHeight(block);playhead=block;root.dataset.playhead=String(block);const value={kind:'block',height:block,address:block+'.bitcoin',block_hash:resourceAnchors.get(block)};transport?.acceptGlobalResource(value);draw();onEntity?.(value,{immediate:true});return;}
      if(!healthy||frame()&&!height(frame().count))return;const v=navView(),focused=frame()?(frame().focused??v.from):(playhead??v.from);focusPosition(rulerNotch(v,ruler.clientWidth||800,focused,direction,navExtent(),!!frame()),true);
    }
    function createHandleRange(){if(!healthy||frame()&&!height(frame().count))return null;const v=navView(),span=v.to-v.from;if(span<1)return null;const first=v.from+Math.floor(span*.2),last=v.from+Math.ceil(span*.8);return {in:{...childEntity(first),block_hash:frame()?.block_hash||resourceAnchors.get(first)},out:{...childEntity(last),block_hash:frame()?.block_hash||resourceAnchors.get(last)}};}
    function pan(fraction,gesture){const v=navView(),span=v.to-v.from+1,from=Math.max(0,v.from+Math.round(span*fraction));setNavView({from,to:from+span-1},gesture);redraw();}
    const clamp=(n,min,max)=>Math.max(min,Math.min(max,n));
    function pointerAnchor(x){const rect=ruler.getBoundingClientRect();return clamp((x-rect.left)/Math.max(1,rect.width),0,1);}
    function captureTrackAnchor(fraction){const viewport=trackViewport.getBoundingClientRect(),y=viewport.top+trackViewport.clientHeight*fraction,nodes=[...tableRows.querySelectorAll('.presentation-row'),...recipeRows.children],visible=nodes.map(node=>({node,rect:node.getBoundingClientRect()})).filter(item=>item.rect.height>0&&item.rect.width>0);const match=visible.find(item=>y>=item.rect.top&&y<=item.rect.bottom)||visible.reduce((best,item)=>!best||Math.abs(item.rect.top-y)<Math.abs(best.rect.top-y)?item:best,null);return match?{node:match.node,fraction:clamp((y-match.rect.top)/match.rect.height,0,1),viewportFraction:fraction}:null;}
    function setTrackHeight(value,anchor=.5,reference){const saved=reference||captureTrackAnchor(anchor);trackHeight=clamp(value,24,220);root.style.setProperty('--timeline-track-height',trackHeight+'px');if(saved?.node.isConnected){const rect=saved.node.getBoundingClientRect(),viewport=trackViewport.getBoundingClientRect();trackViewport.scrollTop+=rect.top+rect.height*saved.fraction-(viewport.top+trackViewport.clientHeight*saved.viewportFraction);}save();redraw();}
    function updateScrollbars(){
      const v=navView(),max=navExtent(),span=v.to-v.from+1,total=max+1,length=horizontal.bar.clientWidth||1,geometry=window.GatewayIndexScrollbarGeometry?.geometry(v,max,length),minThumb=Math.min(36,length),size=geometry?.size??Math.max(minThumb,span/total*length),travel=Math.max(0,length-size);
      horizontal.thumb.style.width=size+'px';horizontal.thumb.style.left=(geometry?.offset??(total>span?v.from/(total-span)*travel:0))+'px';horizontal.bar.dataset.zoomMapping=geometry?'logarithmic':'linear';if(geometry)horizontal.bar.style.setProperty('--scrollbar-handle-size',geometry.handleSize+'px');
      horizontal.thumb.setAttribute('aria-valuemin','0');horizontal.thumb.setAttribute('aria-valuemax',String(Math.max(0,total-span)));horizontal.thumb.setAttribute('aria-valuenow',String(v.from));horizontal.thumb.setAttribute('aria-valuetext',positionLabel(v.from)+'–'+format(v.to));
      for(const [handle,value,min,last] of [[horizontal.start,v.from,0,v.to],[horizontal.end,v.to,v.from,max]]){handle.setAttribute('aria-valuemin',String(min));handle.setAttribute('aria-valuemax',String(last));handle.setAttribute('aria-valuenow',String(value));handle.setAttribute('aria-valuetext',positionLabel(value));}
      const vh=vertical.bar.clientHeight||1,visible=trackViewport.clientHeight,totalPixels=Math.max(visible,trackViewport.scrollHeight),vsize=Math.max(Math.min(32,vh),visible/Math.max(1,totalPixels)*vh),maxScroll=Math.max(0,totalPixels-visible);
      vertical.thumb.style.height=vsize+'px';vertical.thumb.style.top=(maxScroll?trackViewport.scrollTop/maxScroll*Math.max(0,vh-vsize):0)+'px';
      vertical.thumb.setAttribute('aria-valuemin','0');vertical.thumb.setAttribute('aria-valuemax',String(maxScroll));vertical.thumb.setAttribute('aria-valuenow',String(Math.round(trackViewport.scrollTop)));vertical.thumb.setAttribute('aria-valuetext','Track height '+Math.round(trackHeight)+' pixels');
      for(const handle of [vertical.start,vertical.end]){handle.setAttribute('aria-valuemin','24');handle.setAttribute('aria-valuemax','220');handle.setAttribute('aria-valuenow',String(Math.round(trackHeight)));}
      root.dataset.trackHeight=String(Math.round(trackHeight));root.dataset.compactTracks=String(trackHeight<76);
    }
    trackViewport.addEventListener('scroll',()=>{tooltip.hidden=true;updateScrollbars();},{passive:true});
    function hideDragClick(){suppressClick=true;}
    // A fresh pointer press is a new intention, even immediately after a pinch.
    // Suppress only the compatibility click emitted by the preceding release.
    doc.addEventListener('pointerdown',()=>{if(!drag&&!pinch)suppressClick=false;},{capture:true});
    function upperScroller(){
      const panel=[...inspector.querySelectorAll('.timeline-explorer-panel,.timeline-inspector-panel')].find(n=>!n.hidden);
      if(panel?.id==='workspace-table-panel')return panel.querySelector('#indexed-fields-panel:not([hidden])')||panel;
      return panel||inspector;
    }
    function beginDrag(event,data){if(event.button!==0)return;event.preventDefault();tooltip.hidden=true;const target=data.captureTarget||event.currentTarget;drag={...data,pointer:event.pointerId,x:event.clientX,y:event.clientY,view:{...navView()},scroll:trackViewport.scrollTop,upper:upperScroller(),upperScroll:upperScroller().scrollTop,height:trackHeight,moved:false,target};try{target.setPointerCapture(event.pointerId);}catch{};root.dataset.dragging=data.kind;}
    function endDrag(){if(drag?.moved)hideDragClick();const prior=drag;drag=null;delete root.dataset.dragging;if(prior)try{prior.target.releasePointerCapture(prior.pointer);}catch{};}
    for(const scroll of [horizontal,vertical]){
      let handleClick=false;
      if(scroll.axis==='horizontal'){scroll.thumb.title='Drag to pan; drag an edge to resize. Double-click or Enter fits the entire current level.';scroll.bar.addEventListener('dblclick',event=>{if(!handleClick)return;event.preventDefault();event.stopPropagation();endDrag();fitCurrentLevel();});}
      scroll.bar.addEventListener('pointerdown',event=>{
        handleClick=scroll.thumb.contains(event.target);
        const edge=event.target.closest('[data-edge]')?.dataset.edge;
        if(!scroll.thumb.contains(event.target)){if(scroll.axis==='horizontal')pan(event.clientX<scroll.thumb.getBoundingClientRect().left?-.8:.8);else trackViewport.scrollTop+=(event.clientY<scroll.thumb.getBoundingClientRect().top?-1:1)*trackViewport.clientHeight*.8;return;}
        beginDrag(event,{kind:scroll.axis,edge,trackAnchor:scroll.axis==='vertical'&&edge?captureTrackAnchor(edge==='start'?1:0):null,bar:scroll.bar.getBoundingClientRect(),length:scroll.bar.clientWidth,thumb:scroll.thumb.getBoundingClientRect(),scrollHeight:trackViewport.scrollHeight,viewportHeight:trackViewport.clientHeight});
      });
      scroll.thumb.addEventListener('keydown',event=>{
        if(scroll.axis==='horizontal'&&event.key==='Enter'){event.preventDefault();event.stopPropagation();fitCurrentLevel();return;}
        const edge=event.target.dataset.edge,back=['ArrowLeft','ArrowUp'].includes(event.key),forward=['ArrowRight','ArrowDown'].includes(event.key);if(!back&&!forward&&event.key!=='Home'&&event.key!=='End')return;event.preventDefault();
        if(scroll.axis==='horizontal'){
          const v=navView(),max=navExtent(),step=Math.max(1,Math.round((v.to-v.from+1)/20)),delta=(back?-1:1)*step;
          if(edge){const from=edge==='start'?clamp(event.key==='Home'?0:event.key==='End'?v.to:v.from+delta,0,v.to):v.from,to=edge==='end'?clamp(event.key==='Home'?v.from:event.key==='End'?max:v.to+delta,v.from,max):v.to;setNavView({from,to});redraw();}
          else if(event.key==='Home'||event.key==='End'){const span=v.to-v.from+1;setNavView(event.key==='Home'?{from:0,to:span-1}:{from:max-span+1,to:max});redraw();}else pan(back?-.1:.1);
        }else if(edge)setTrackHeight(event.key==='Home'?24:event.key==='End'?220:trackHeight+(back?-8:8),edge==='start'?1:0);
        else trackViewport.scrollTop=event.key==='Home'?0:event.key==='End'?trackViewport.scrollHeight:trackViewport.scrollTop+(back?-1:1)*trackHeight;
      });
    }
    const nativeControl=target=>target?.closest?.('input,textarea,select,button,a,summary,[contenteditable="true"],[role="slider"],[role="scrollbar"]');
    editor.addEventListener('pointerenter',()=>{hovering=true;});editor.addEventListener('pointerleave',()=>{hovering=false;});
    function hoverDefinition(target){return tableControls?.definition(target)||recipes.get(target.closest?.('.presentation-row')?.dataset.index)||null;
    }
    trackArea.addEventListener('pointermove',event=>{
      if(event.pointerType==='touch'||drag||pinch||spaceHeld||nativeControl(event.target)||!event.target.closest?.('.presentation-lane')){hoverPoint=null;drawHoverPlayhead();return;}
      hoverPoint={x:event.clientX,y:event.clientY,definition:hoverDefinition(event.target)};shiftHeld=event.shiftKey;drawHoverPlayhead();
    });
    trackArea.addEventListener('pointerleave',()=>{hoverPoint=null;drawHoverPlayhead();});
    doc.addEventListener('keydown',event=>{
      if(event.key==='Shift'){shiftHeld=true;drawHoverPlayhead();}
      if(event.key==='Escape'){spaceHeld=false;spaceDragged=true;endDrag();pinch=null;pointers.clear();delete root.dataset.hand;hoverPoint=null;drawHoverPlayhead();return;}
      if(event.code!=='Space'||nativeControl(event.target)&&event.target!==ruler&&event.target!==compactScrubber||!(editor.contains(event.target)||hovering&&(event.target===doc.body||event.target===doc.documentElement)))return;event.preventDefault();if(!event.repeat){spaceHeld=true;spaceDragged=false;root.dataset.hand='true';tooltip.hidden=true;}
    });
    doc.addEventListener('keyup',event=>{if(event.key==='Shift'){shiftHeld=false;drawHoverPlayhead();}if(event.code!=='Space'||!spaceHeld)return;event.preventDefault();const use=!spaceDragged&&!drag?.moved;spaceHeld=false;endDrag();delete root.dataset.hand;if(use&&event.target?.matches('.timeline-lane'))activateLane(entries.get(event.target.dataset.index));});
    doc.defaultView.addEventListener('blur',()=>{hoverPoint=null;shiftHeld=false;drawHoverPlayhead();spaceHeld=false;spaceDragged=true;endDrag();pinch=null;pointers.clear();delete root.dataset.hand;});
    editor.addEventListener('click',event=>{if(suppressClick){event.preventDefault();event.stopImmediatePropagation();suppressClick=false;}},{capture:true});
    function panePointerDown(event){
      const isRuler=ruler.contains(event.target),isCompact=compactScrubber===event.target;if(isCompact||isRuler){skipContext=null;selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}
      if(nativeControl(event.target)&&!isRuler&&!isCompact)return;
      if(isRuler&&!spaceHeld&&event.pointerType!=='touch'){if(!selected){const d=definitionFor('headers')||snapshot.definitions?.[0];if(d)select(d.id,'providers',false);}event.currentTarget.focus({preventScroll:true});beginDrag(event,{kind:'scrub'});focusPosition(heightAt(event.clientX),false);return;}
      if(event.pointerType==='touch'){
        pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});try{event.currentTarget.setPointerCapture(event.pointerId);}catch{}
        if(pointers.size===1){beginDrag(event,{kind:isRuler?'scrub':'touch-pan',laneWidth:ruler.clientWidth||1});if(isRuler){event.currentTarget.focus({preventScroll:true});focusPosition(heightAt(event.clientX),false);}}
        if(pointers.size===2){event.preventDefault();endDrag();const [a,b]=[...pointers.values()],mid=(a.x+b.x)/2,v=navView();pinch={distance:Math.max(1,Math.hypot(a.x-b.x,a.y-b.y)),anchor:v.from+(v.to-v.from+1)*pointerAnchor(mid),span:v.to-v.from+1,midY:(a.y+b.y)/2,scroll:trackViewport.scrollTop};hideDragClick();}
      }else if(spaceHeld){beginDrag(event,{kind:'hand',laneWidth:ruler.clientWidth||1});}
      else if(!event.shiftKey&&!event.ctrlKey&&!event.metaKey&&(isCompact||event.target.closest('.presentation-lane')||event.target===trackViewport)){
        const entry=entries.get(event.target.closest('.timeline-track')?.dataset.index);(entry?.canvas||compactScrubber).focus({preventScroll:true});beginDrag(event,{kind:'hand',plain:true,entry,laneWidth:ruler.clientWidth||1});
      }
    }
    trackArea.addEventListener('pointerdown',panePointerDown);ruler.addEventListener('pointerdown',panePointerDown);compactScrubber.addEventListener('pointerdown',panePointerDown);
    doc.addEventListener('pointermove',event=>{
      if(pointers.has(event.pointerId)){pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});if(pinch&&pointers.size===2){event.preventDefault();const [a,b]=[...pointers.values()],distance=Math.max(1,Math.hypot(a.x-b.x,a.y-b.y)),rawSpan=pinch.span*pinch.distance/distance,span=clamp(Math.round(rawSpan),1,navExtent()+1),from=Math.max(0,Math.round(pinch.anchor-span*pointerAnchor((a.x+b.x)/2)));if(pinch.span===1&&rawSpan<.65&&!hierarchyBusy){pinch=null;pointers.clear();descend();hideDragClick();return;}setNavView({from,to:from+span-1});trackViewport.scrollTop=pinch.scroll-((a.y+b.y)/2-pinch.midY);redraw();hideDragClick();return;}}
      if(!drag||drag.pointer!==event.pointerId)return;event.preventDefault();const dx=event.clientX-drag.x,dy=event.clientY-drag.y;if(Math.hypot(dx,dy)>(drag.plain?4:2))drag.moved=true;
      if(drag.kind==='scrub'){focusPosition(heightAt(event.clientX),false);return;}
      if(drag.kind==='hand'||drag.kind==='touch-pan'){
        if(drag.plain&&!drag.moved)return;
        spaceDragged=spaceDragged||drag.moved;const span=drag.view.to-drag.view.from+1,from=Math.max(0,drag.view.from-Math.round(dx/drag.laneWidth*span));setNavView({from,to:from+span-1});if(root.dataset.timelineCollapsed==='true')drag.upper.scrollTop=drag.upperScroll-dy;else trackViewport.scrollTop=drag.scroll-dy;
      }else if(drag.kind==='horizontal'){
        if(window.GatewayIndexScrollbarGeometry)setNavView(drag.edge?window.GatewayIndexScrollbarGeometry.resize(drag.view,navExtent(),drag.length,drag.edge,dx):window.GatewayIndexScrollbarGeometry.pan(drag.view,navExtent(),drag.length,dx));
        else if(drag.edge){const delta=Math.round(dx/Math.max(1,drag.bar.width)*(navExtent()+1));setNavView(drag.edge==='start'?{from:clamp(drag.view.from+delta,0,drag.view.to),to:drag.view.to}:{from:drag.view.from,to:clamp(drag.view.to+delta,drag.view.from,navExtent())});}
        else {const span=drag.view.to-drag.view.from+1,delta=Math.round(dx/Math.max(1,drag.bar.width-drag.thumb.width)*(navExtent()+1-span)),from=Math.max(0,drag.view.from+delta);setNavView({from,to:from+span-1});}
      }else if(drag.kind==='vertical'){
        if(drag.edge)setTrackHeight(drag.height*Math.exp((drag.edge==='start'?dy:-dy)/Math.max(60,drag.bar.height)*3),drag.edge==='start'?1:0,drag.trackAnchor);
        else trackViewport.scrollTop=drag.scroll+dy/Math.max(1,drag.bar.height-drag.thumb.height)*Math.max(0,drag.scrollHeight-drag.viewportHeight);
      }redraw();
    },{passive:false});
    function finishPointer(event){const released=event.type==='pointerup'&&drag?.pointer===event.pointerId?drag:null,plainClick=released?.plain&&!released.moved?released:null;if(pointers.has(event.pointerId)){pointers.delete(event.pointerId);if(pinch){pinch=null;hideDragClick();}}if(drag?.pointer===event.pointerId)endDrag();if(plainClick){if(plainClick.entry)hit(plainClick.entry,event);else focusPosition(heightAt(event.clientX),true);hideDragClick();}}
    doc.addEventListener('pointerup',finishPointer);doc.addEventListener('pointercancel',finishPointer);
    editor.addEventListener('lostpointercapture',event=>{if(drag?.pointer===event.pointerId)finishPointer(event);});
    function wheelScroller(){
      if(!trackArea.hidden)return trackViewport;
      const content=upperScroller();
      return content.scrollHeight>content.clientHeight?content:inspector;
    }
    function scrollWheel(dy){const scroller=wheelScroller();scroller.scrollTop+=dy;if(scroller===trackViewport)updateScrollbars();}
    function wheel(event){
      const target=event.target;
      if(help.contains(target)||target.closest?.('.timeline-run-review')){if(event.ctrlKey||event.metaKey)event.preventDefault();return;}
      if(target.closest?.('.index-help-trigger,.index-help-popover,input,textarea,select,[contenteditable="true"]'))return;
      event.preventDefault();tooltip.hidden=true;
      const unit=event.deltaMode===1?16:event.deltaMode===2?Math.max(1,wheelScroller().clientHeight):1,dx=event.deltaX*unit,dy=event.deltaY*unit;
      const inTracks=trackArea.contains(target);
      // The entire rendered left column scrolls before modifiers, including
      // ruler/compact buttons, nested headings and gaps between elements.
      // On phones the label and the ruler occupy different rows.
      const onScale=ruler.contains(target)||compactScrubber===target||horizontal.bar.contains(target);
      const labels=vertical.bar.contains(target)||rulerLabel.contains(target)||compactLabel.contains(target)||target.closest?.('.timeline-track-heading,.timeline-group-heading')||(!onScale&&event.clientX<rulerLabel.getBoundingClientRect().right);
      const timeArea=inTracks||rulerRow.contains(target)||compact.contains(target)||horizontal.bar.contains(target)||hierarchyBar.contains(target);
      if(labels||!timeArea){scrollWheel(dy);return;}
      if(event.ctrlKey||event.metaKey){if(dy)zoom(Math.exp(clamp(dy,-300,300)*.006),pointerAnchor(event.clientX),'wheel');}
      else if(event.altKey&&!trackArea.hidden){const rect=trackViewport.getBoundingClientRect();setTrackHeight(trackHeight*Math.exp(clamp(dy,-300,300)*-.004),clamp((event.clientY-rect.top)/Math.max(1,rect.height),0,1));}
      else if(event.shiftKey||Math.abs(dx)>Math.abs(dy)){if(dx||dy)pan((event.shiftKey?(dy||dx):dx)/Math.max(1,ruler.clientWidth),'wheel');}
      else scrollWheel(dy);
    }
    editor.addEventListener('wheel',wheel,{passive:false});
    function focusSelection(){const previous=bookmark(0);returnParent(-1);const m=current();if(!m)return;const rs=selectedRanges(),r=rs.length?{from:rs[0].from,to:rs.at(-1).to}:m.coverage.length?{from:m.coverage[0].from,to:m.coverage.at(-1).to}:null;if(!r)return;rememberView(previous);const padding=r.to===r.from?4:Math.max(1,Math.round((r.to-r.from+1)*.04));view=clampView({from:Math.max(0,r.from-padding),to:Math.min(extent,r.to+padding)},extent);fit=false;redraw();}
    function setMeta(values){
      // A changing observation age must not clear a selection in another statistic.
      const cells=new Map([...meta.children].map(cell=>[cell.firstChild.textContent,cell]));
      const labels=new Set(values.map(([label])=>label));
      for(const [label,cell] of cells)if(!labels.has(label))cell.remove();
      let next=meta.firstChild;
      for(const [label,value] of values){
        let cell=cells.get(label);
        if(!cell){
          cell=el('div',undefined,'timeline-stat');
          cell.append(el('span',label),el('strong',value));
        }else if(cell.lastChild.textContent!==value)cell.lastChild.textContent=value;
        if(cell!==next)meta.insertBefore(cell,next);
        next=cell.nextSibling;
      }
    }
    // Draw the full height domain independently of timeline zoom and the playhead.
    // A striped bin contains both mapped and unmapped heights, even for a one-block hole.
    let lastMap='';
    function drawInspectorMap(m){
      const id=m.definition.id,raw=id==='blocks'?m.projection?.retained_coverage:null;
      const earlier=earlierSource(m.projection);
      const ranges=raw&&!earlier?normalizeRanges(raw.ranges):m.coverage;
      const complete=raw&&!earlier?raw.state==='complete'&&raw.complete===true:m.complete;
      const end=Math.max(extent,ranges.at(-1)?.to??0),key=JSON.stringify([id,end,complete,ranges,!!earlier]);
      if(key===lastMap)return;
      lastMap=key;
      const label=earlier?'Available raw blocks':raw?'Saved Raw bodies':id==='headers'?'Local headers':id==='block-height'?'Local block hashes':id==='blocks'?'Local block files':'Saved coverage';
      const summary=format(ranges.length)+(ranges.length===1?' range':' ranges')+(complete?'':' · mapping incomplete');
      mapTitle.textContent=label;mapSummary.textContent=summary;
      const segments=[];
      for(const bin of coverageBins(ranges,{from:0,to:end},256)){
        const partial=bin.count!==bin.total,prev=segments.at(-1);
        if(prev&&prev.partial===partial&&prev.to+1===bin.from)prev.to=bin.to;
        else segments.push({from:bin.from,to:bin.to,partial});
      }
      mapRail.replaceChildren();
      for(const segment of segments){
        const band=el('span',undefined,segment.partial?'mixed':'mapped');
        band.style.left=segment.from/(end+1)*100+'%';
        band.style.width=(segment.to-segment.from+1)/(end+1)*100+'%';
        band.title=(segment.partial?'Partly mapped':'Mapped')+' · '+labelRange(segment);
        mapRail.append(band);
      }
      const mixed=segments.some(segment=>segment.partial);
      mapScale.replaceChildren(el('span','0'),el('span',mixed?'Striped · partial coverage':'Block height'),el('span',format(end)));
      mapRail.setAttribute('aria-label',label+' from block 0 to '+format(end)+', '+summary+'. '+(ranges.length?ranges.slice(0,5).map(labelRange).join(', ')+(ranges.length>5?' and more.':'.'):'')+(complete?'':' Blank areas are unconfirmed.'));
    }
    function renderInspector() {
      heightForm.hidden=selected!=='block-height';
      if(lookupTip!==snapshot.timeline?.tip_hash||heightForm.hidden&&hashOutput.textContent){
        lookupTip=snapshot.timeline?.tip_hash;clearHeightLookup();
      }
      const m=current();
      for(const node of [status,subtitle,meta,notice,coverageDetails])node.hidden=!m;
      if(!m){eyebrow.textContent='TRACK INSPECTOR';title.textContent='Select a track';map.hidden=activity.hidden=advanced.hidden=controls.hidden=selectionList.hidden=true;return;}
      const s=selection||{id:selected,kind:'track'},d=m.definition,isTrack=s.kind==='track';
      const earlier=earlierSource(m.projection);
      inspector.dataset.index=selected;inspector.dataset.kind=s.kind;eyebrow.textContent=isTrack?'TRACK INSPECTOR':s.kind==='block'?'BLOCK INSPECTOR':'RANGE INSPECTOR';
      const picks=selectedRanges();title.textContent=selectedTracks.size>1?selectedTracks.size+' selected tracks':isTrack?d.name:s.kind==='multi'?format(picks.length)+' selected ranges':s.kind==='block'?'Block '+format(s.from):'Blocks '+labelRange(s);
      status.textContent=!healthy?'Status unavailable':m.locked?'Locked':d.id==='headers'?(snapshot.timeline?.syncing?'Syncing headers':m.total?'Headers available':'Waiting for headers'):m.state;
      const help=window.GatewayIndexHelpContent?.get(d.id,d);
      const run=snapshot.run?.run,consumer=run?.consumers?.find(c=>c.index===(d.owner||d.id));
      const active=consumer&&['running','queued','paused','waiting','pausing'].includes(run.state);
      if(healthy&&!m.locked&&m.state==='Not built'&&m.total)status.textContent='Local data available';
      if(healthy&&!m.locked&&earlier)status.textContent=m.total?'Local data available':earlierSummary(earlier);
      const purpose=help?.paragraphs?.[0]||d.theory||'Local index coverage';
      map.hidden=activity.hidden=!isTrack||m.locked;
      if(!map.hidden){
        drawInspectorMap(m);
        const state=active?(run.state==='running'?consumer.state||run.state:run.state):m.projection?.backfill?.state||m.job?.state;
        const activityLabel=state?state.replaceAll('_',' '):'';
        activityText.textContent=!healthy?'Status unavailable':d.id==='headers'?(snapshot.timeline?.syncing?'Synchronizing headers':'No active sync reported'):d.id==='block-height'?'Height lookup':activityLabel?activityLabel[0].toUpperCase()+activityLabel.slice(1):'No current job';
        if(active&&healthy&&height(consumer.from)&&height(consumer.to))activityText.textContent+=' · Blocks '+labelRange(consumer);
      }
      status.dataset.locked=String(m.locked);subtitle.textContent=isTrack?(selectedTracks.size>1?d.name+' · ':'')+purpose:d.name+' · '+(m.locked?'Locked':s.kind==='block'?'Inspect this position in the chain.':'An exact block-height selection.');
      const coverageRanges=isTrack?m.coverage:normalizeRanges(picks.flatMap(r=>intersect(m.coverage,r))),available=count(coverageRanges),length=isTrack?extent+1:count(picks);
      if(isTrack){
        const backfill=m.projection?.backfill,observation=snapshot.observation,rows=[];
        if(earlier){
          const spans=earlierRanges(earlier),range=spans.length===1?' · blocks '+labelRange(spans[0]):'';
          rows.push(['Earlier Gateway archive',earlierSummary(earlier)+range]);
        }
        if(m.projection?.retained_coverage){
          rows.push(['Saved Raw bodies',coverageLabel(m)],['Backfill cursor',height(backfill?.height)?'Through block '+format(backfill.height)+' · next '+format(backfill.next)+' · target '+format(backfill.target)+' · '+(backfill.state||'unknown'):'No saved backfill cursor']);
        }
        rows.push([d.id==='blocks'?'Available from all local sources':'Available locally',blockCount(m.total)+(m.complete?'':' · mapped so far')]);
        if(m.staged)rows.push(['Saved through',m.staged.saved],['Processed through',m.staged.processed],['Awaiting batch save',m.staged.awaiting]);
        if(d.id!=='blocks')rows.push(...coveragePartitionRows(m));
        if(m.projection?.retained_coverage)rows.push(['Ranges across all local sources',format(m.coverage.length)]);
        if(snapshot.timeline?.observed_at)rows.push(['Coverage observed',snapshot.timeline.observed_at]);
        if(observation?.mode==='progress')rows.push(['Coverage detail snapshot',Number.isFinite(observation.details_age_milliseconds)?(observation.details_age_milliseconds/1000).toFixed(1)+' seconds old'+(observation.details_refreshing?' · refreshing':''):'Age unavailable']);
        if(d.id==='headers'){
          const model=window.GatewayIndexProgress?.describe(d,snapshot,{healthy})?.coverage;
          if(model)rows.unshift([model.label,model.percentageText+' · '+model.statusLabel]);
          if(model?.known)activityText.textContent=model.statusLabel+' · '+model.percentageText+' · '+format(model.completed)+' / '+format(model.total);
        }
        rows.push(['Local header tip',format(snapshot.timeline?.tip_height)]);
        if(height(snapshot.timeline?.target_height))rows.push(['Peer estimate (unverified)',format(snapshot.timeline.target_height)]);
        setMeta(rows);
      }else{
        const blockTrack=(snapshot.definitions||[]).find(def=>def.id==='blocks');
        const evidence=(d.savedRecipe||d.id==='blocks'||d.id==='headers')&&blockTrack?bodyEvidence(trackModel(blockTrack,snapshot),picks):[];
        setMeta([['Selection',blockCount(length)],[d.savedRecipe?'Checked by recipe':'Available locally',format(available)+' / '+format(length)],['Coverage',available===length?'Complete':available?'Partial':m.complete?'Not stored':'Not established'],...evidence]);
      }
      controls.hidden=false;switches.hidden=true;
      on.input.checked=m.on;live.input.checked=m.live;on.input.disabled=live.input.disabled=!healthy||busy||m.locked||!d.buildable;
      on.input.setAttribute('aria-label',d.id+' On');live.input.setAttribute('aria-label',d.id+' Live');
      on.label.title='Allow indexing work. Turning off keeps saved records.';live.label.title='Catch up from saved progress and follow new blocks. This may fetch many blocks.';
      focus.disabled=m.locked||isTrack&&!m.coverage.length&&!picks.length;focus.hidden=m.locked;inspect.hidden=!!onFocus||s.kind!=='block'||m.locked;inspect.disabled=!healthy;
      build.hidden=isTrack||!d.buildable||m.locked;build.disabled=!healthy||busy||picks.length!==1;build.textContent=picks.length>1?'Choose a range below':'Build this range';
      selectionList.hidden=true;
      const blockDefinition=(snapshot.definitions||[]).find(d=>d.id==='blocks');
      const bodyAvailable=s.kind==='block'&&blockDefinition&&trackModel(blockDefinition,snapshot).coverage.some(r=>r.from<=s.from&&r.to>=s.from);
      if(s.kind==='block'&&!bodyAvailable)inspect.textContent='Fetch & open in Explorer';else inspect.textContent='Open in Explorer';
      advanced.hidden=m.locked;summary.textContent='Dependencies and source evidence';if(workspace)workspace.hidden=m.locked;
      notice.textContent=m.locked?d.lock_reason||'This index is locked while Headers and Blocks are tested.':!healthy?'Showing the last known coverage. Controls are paused until local status is available.':d.id==='headers'?'A header identifies a block without storing its transactions.':d.id==='block-height'?'A mapped hash identifies a block. Opening it may require a download.':d.id==='blocks'?(isTrack&&m.projection?.retained_coverage?'The map shows bodies saved by Gateway. Other local sources can supply additional blocks.':'Local files are checked again when opened.'):m.note||'Filled ranges show committed local results. They do not imply that source block files are retained.';
      if(earlier&&healthy&&!m.locked&&isTrack)notice.textContent=earlier.note+' Leave Raw Blocks off to use the archive in place. Arming this track saves another copy.';
      if(m.staged)notice.textContent+=' '+m.staged.note;
      if(!m.locked&&(!m.complete||isTrack&&m.projection?.retained_coverage?.complete===false))notice.textContent+=' Coverage is partial: blank areas may contain data that has not been mapped yet.';
      if(isTrack&&coveragePartitionRows(m).length>1)notice.textContent+=' Committed run coverage and viewed block facts may overlap; Available locally counts each block once.';
      if(isTrack&&d.buildable&&!m.locked&&!['blocks','headers'].includes(d.id)&&!d.savedRecipe)notice.textContent+=' An idle Start uses the requested scope and required saved prefix. Changes during an active run are staged for a later reviewed Start when prior state is sufficient; it never backfills automatically. Indexing status shows the exact admitted scope or blocker.';
      if(isTrack&&!m.locked&&healthy&&help?.paragraphs?.[1])notice.textContent+=' '+help.paragraphs[1];
      if(m.stale)notice.textContent+=' Chain verification needs attention; inspect the source details before relying on saved results.';
      if(s.kind==='block'&&!bodyAvailable&&!m.locked)notice.textContent+=' Viewing this block in Explorer may fetch it from your configured sources.';
      if(picks.length>1)notice.textContent+=' These saved ranges remain separate. Global In/Out sets one shared scope for the next Start; Indexing status explains any coverage or prefix restriction.';
      const errors=snapshot.timeline?.errors||[];if(errors.length)notice.textContent+=' '+errors.join(' ');
      const signature=JSON.stringify([selected,m.coverage,view,m.complete,m.locked,!!m.projection?.retained_coverage]);if(coverageList.dataset.key!==signature){coverageList.dataset.key=signature;coverageList.replaceChildren();const rs=intersect(m.coverage,view);coverageSummary.textContent=(m.projection?.retained_coverage?'All local sources':'Exact coverage')+' · '+format(rs.length)+' range'+(rs.length===1?'':'s')+' in view';for(const r of rs.slice(0,100)){const b=button(labelRange(r),null,'Select blocks '+labelRange(r),()=>choose({id:selected,kind:r.from===r.to?'block':'range',...r}));b.disabled=m.locked;coverageList.append(b);}if(!rs.length)coverageList.append(el('p',m.complete?'No local coverage in this view.':'No established coverage in this view.'));if(rs.length>100)coverageList.append(el('p','Showing the first 100 visible ranges. Zoom in to inspect the rest.'));}
    }
    function draw() {
      const active=doc.activeElement,globalFocus=active?.matches?.('.timeline-global-handle')?{edge:active.dataset.edge,ruler:!!active.closest('#timeline-ruler')}:null,restore=active?.matches?.('.timeline-selection-marker')&&{id:active.closest('.timeline-track')?.dataset.index,height:Number(active.dataset.height),edge:active.dataset.edge};
      dimensions();paintHierarchy();for(const node of ruler.querySelectorAll(':scope > .timeline-ruler-tick, :scope > .timeline-playhead-marker'))node.remove();const p=frame(),v=navView(),span=v.to-v.from+1,position=p?p.focused:playhead;
      const marks=p?rulerMarks(v,ruler.clientWidth||800).filter(m=>m.kind==='regular'):rulerMarks(v,ruler.clientWidth||800),ticks=new Set(marks.filter(m=>m.kind==='regular').map(m=>m.height));
      for(const mark of marks){const tick=el('span',mark.label,'timeline-ruler-tick '+mark.kind);tick.dataset.height=String(mark.height);tick.title=p?positionLabel(mark.height):mark.detail||'Block '+format(mark.height);tick.style.left=((mark.height-v.from+.5)/span*100)+'%';ruler.append(tick);}
      ruler.setAttribute('aria-valuemin','0');ruler.setAttribute('aria-valuemax',String(navExtent()));ruler.setAttribute('aria-valuenow',String(position??v.from));ruler.setAttribute('aria-valuetext',position===null?'Choose a position':positionLabel(position));
      drawPositionLane(compactScrubber);
      if(position!==null&&position>=v.from&&position<=v.to){const marker=el('span',undefined,'timeline-playhead-marker');marker.dataset.height=String(position);marker.title='Playhead · '+positionLabel(position);marker.style.left=((position-v.from+.5)/span*100)+'%';marker.setAttribute('aria-hidden','true');ruler.append(marker);}
      const tip=snapshot.timeline?.tip_height,target=snapshot.timeline?.target_height;
      const estimated=height(target)&&target>tip;
      const blockTrack=snapshot.timeline?.tracks?.find(t=>t.id==='blocks');
      const bodies=blockTrack?.retained_coverage,earlier=earlierSource(blockTrack);
      earlierKey.hidden=!earlierRanges(earlier).length;
      const saved=healthy?storedBodies(bodies,tableControls?.verifiedBodies?.()):'unknown';
      const checked=snapshot.header_fields?.through??tip;
      const summary='Checked header tip '+(height(checked)?format(checked):'unavailable')+' · Stored bodies '+saved+(earlier?' in this profile · '+earlierSummary(earlier):'')+(estimated?' · Peer estimate '+format(target)+' (unverified)':'');
      fullButton.title='Full chain · '+summary;
      viewportLabel.textContent=format(v.from)+'–'+format(v.to)+' · '+(p?format(span)+' positions':blockCount(span))+(fit&&!p?' · Fit chain':' · Focused view')+(p?'':' · '+summary);
      fitButton.setAttribute('aria-pressed',String(fit&&!p));
      const prior=previousView();
      previousButton.disabled=!prior;
      previousButton.title=prior?'Previous view · '+['Blocks','Transactions','Outputs','Sat offsets'][prior.depth]+' '+format(prior.from)+'–'+format(prior.to):'No previous timeline view';
      fullButton.disabled=fit&&!p;
      root.dataset.from=String(v.from);root.dataset.to=String(v.to);root.dataset.fit=String(fit&&!p);
      presentation?.draw();tableFields?.draw();drawSharedPlayhead();renderInspector();updateScrollbars();transport?.paint();
      if(globalFocus)root.querySelector((globalFocus.ruler?'#timeline-ruler':'.timeline-compact')+' .timeline-global-handle.'+globalFocus.edge)?.focus({preventScroll:true});
      if(restore){const entry=entries.get(restore.id),reference=nearestMarker(selectedRanges(restore.id),restore),next=reference&&entry?.markers.querySelector('[data-height="'+reference.height+'"][data-edge="'+reference.edge+'"]');(next||entry?.canvas)?.focus({preventScroll:true});}
    }
    function redraw(){tooltip.hidden=true;draw();}
    function cancelPendingNavigation(){if(focusedResource?.fromTable)focusedResource=null;cancelHierarchy();endDrag();pinch=null;pointers.clear();spaceHeld=false;delete root.dataset.hand;hierarchyError='';paintHierarchy();}
    function validateFocusedAnchor(){const p=frame();if(!p||!loadHierarchy||hierarchyBusy)return;validationRequest?.abort();const controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null,ticket=hierarchySerial;validationRequest=controller;Promise.resolve(loadHierarchy(p,{signal:controller?.signal})).then(metadata=>{if(ticket===hierarchySerial&&frame()===p)acceptResource({kind:p.kind,height:p.height},metadata);}).catch(error=>{if(ticket===hierarchySerial&&error.name!=='AbortError'){invalidateAnchor(p.height,'Current block evidence is unavailable. Child positions need revalidation.');redraw();}}).finally(()=>{if(validationRequest===controller)validationRequest=null;});}
    function syncBlocks(controls){
      const track=snapshot.timeline?.tracks?.find(t=>t.id==='blocks');
      controls?.storedBlocks?.(track?.retained_coverage,track?.coverage,earlierSource(track));
    }
    function render(value=snapshot) {
      const tip=value.timeline?.tip_hash,nextHeight=value.timeline?.tip_height,changed=!!observedStale&&(tip||'')!==observedTip,stale=JSON.stringify((value.instances||[]).filter(i=>/stale_reorg|anchor_unavailable/.test(i.verification||'')).map(i=>[i.definition,i.verification,i.checkpoint]));
      const verificationChanged=!!observedStale&&stale!==observedStale;
      const lostTip=!!observedTip&&!tip||height(tipHeight)&&(!height(nextHeight)||nextHeight<tipHeight);
      if(stale!=='[]'&&stale!==observedStale||lostTip){const currentHeight=frame()?.height;if(height(currentHeight))invalidateAnchor(currentHeight);hierarchyCache.clear();resourceAnchors.clear();}else if(changed)validateFocusedAnchor();observedStale=stale;observedTip=tip||'';tipHeight=height(nextHeight)?nextHeight:null;
      if(changed||lostTip||verificationChanged)tableFields?.chainChanged();
      snapshot=value;
      tableControls?.tip(nextHeight,tip);
      syncBlocks(tableControls);
      refreshRunCoverage();dimensions();root.dataset.healthy=String(healthy);draw();transport?.update(snapshot);
    }
    async function change(control,checked) {
      const m=current();if(!m||!healthy||busy||m.locked||!m.definition.buildable){renderInspector();return;}
      const id=m.definition.owner||m.definition.id;busy=true;renderInspector();try{const action=control==='on'?(checked?'start':'stop'):(checked?'enable':'disable'),result=await api('live',{index:id,action});snapshot={...snapshot,live:[...(snapshot.live||[]).filter(p=>p.index!==id),result]};notify(control==='live'?(checked?'Following new blocks. Gateway will catch up from saved progress.':'Following new blocks is off. Saved data remains available.'):(checked?'Indexing is on. Choose a range, or follow new blocks.':'Indexing stopped. Saved data remains available.'));await refresh();}catch(error){notify(error.message,true);}finally{busy=false;render();}
    }
    const Resize=doc.defaultView?.ResizeObserver;if(Resize){const observer=new Resize(()=>{if(!drawing){drawing=true;doc.defaultView.requestAnimationFrame(()=>{drawing=false;draw();});}});observer.observe(ruler);observer.observe(trackViewport);}
    const Mutation=doc.defaultView?.MutationObserver;if(Mutation)new Mutation(()=>draw()).observe(doc.documentElement,{attributes:true,attributeFilter:['data-theme']});
    setCollapsed(false,false);
    const result={getCombinedCoverage,getSelectedTracks:()=>[...selectedTracks],requestSelectedDeletion,cancelPendingNavigation,acceptResource,syncResource,zoomIntoFocus,returnParent,setCollapsed,redraw,
      skipNotch,getSkipState,createHandleRange,getHierarchy:()=>hierarchy.map(p=>({kind:p.kind,height:p.height,txIndex:p.txIndex,outputIndex:p.outputIndex,count:p.count,view:{...p.view},focused:p.focused})),render,health:(ok,{render:paint=true}={})=>{healthy=ok;if(paint)render();},
      select:id=>{if(id&&!definitionFor(id))return;const changed=selected!==id;selected=id;skipContext=id;if(!selectingLabels){selectedTracks.clear();if(id)selectedTracks.add(id);trackSelectionAnchor=id||null;}selection=id?{id,kind:'track'}:null;if(changed)advanced.open=false;render();},
      model:id=>trackModel(definitionFor(id)||{id},snapshot),getView:()=>({...navView(),fit:fit&&!frame()}),getSelection:id=>selectedRanges(id).map(r=>({...r})),getPlayhead:()=>playhead,focus:focusHeight,focusTableRow,setPlayheadWithoutNavigation,removeTrack,
      getNavigationPoint:()=>{const index=frame()?(frame().focused??navView().from):(playhead??navView().from);return {...childEntity(index),block_hash:frame()?.block_hash||resourceAnchors.get(frame()?.height??index)};},
      pointAt:index=>({...childEntity(index),block_hash:frame()?.block_hash||resourceAnchors.get(frame()?.height??index)}),
      getNavigationState:()=>({parent:frame()?{kind:frame().kind,height:frame().height,txIndex:frame().txIndex,outputIndex:frame().outputIndex}:null,known:healthy&&(!frame()||height(frame().count)),maximum:navExtent(),position:frame()?(frame().focused??navView().from):(playhead??navView().from),unit:frame()?(frame().kind==='block'?'transaction':frame().kind==='transaction'?'output':'sat offset'):'block'}),
      step:amount=>{if(!healthy||frame()&&!height(frame().count))return;const focused=frame()?(frame().focused??navView().from):(playhead??navView().from);focusPosition(clamp(focused+amount,0,navExtent()),true);},ascend,fitCurrentLevel
    };
    result.attachTableFields=(fields,actions)=>{
      tableFields=fields;
      fields?.connect({
        notice:message=>notify?.(message,true),
        rulerLabel,icon,
        newCategory(){openAddDialog();category.click();},
        visibleBlocks:()=>frame()?{from:frame().height,to:frame().height}:{...navView()},
        setGlobal:(from,to)=>transport?.setGlobalRange(from,to),
        switchButton:(type,label)=>transport.trackSwitch(type,label).input,
        seek(event,definition){
          if(suppressClick||spaceHeld)return;
          skipContext=definition.id;
          const block=heightAt(event.clientX);
          const target=!frame()&&event.shiftKey?previewBoundary(definition,snapshot,block):block;
          focusPosition(Math.min(navExtent(),target),true);
        },
        commitCategory:(...args)=>presentation.moveCategory(...args),
        editCategory:id=>presentation.editCategory(id),
        categories:sink=>presentation?.setTable(sink),
        connectControls:controls=>{
          tableControls=controls;
          instructions.textContent='Set the global range on the ruler or use the range button beside a field to override it. '+
            'Open Blocks and arm Raw Blocks to keep complete blocks. Arm each lookup separately. Play reviews your selection. '+
            'Choose a track colour by its symbol. Shorter layers appear in front. Green below a group means all armed tracks are covered. '+
            'A blank end lets Live follow new blocks after catch-up while the tab stays visible. '+
            'Drag a grip to move a field or tap it for placement options. Shift-click a lane to jump to a saved boundary. '+
            'I and O set the global boundaries at the playhead. Drag a boundary to move it or right-click to clear it. '+
            'Use + or − to zoom, Previous view to return, and Full chain to see every block. Move up or down a level with the arrow keys.';
          controls.tip(snapshot.timeline?.tip_height,snapshot.timeline?.tip_hash);
          syncBlocks(controls);
          pickRecipe.hidden=registryStatus.hidden=true;
          createRecipe.textContent='Open Table';
          for(const [cls,text] of [['saved','All armed'],['potential','Saved · recheck'],['partial','Partial'],['requested','Requested']]){
            const swatch=legend.querySelector('.timeline-swatch.'+cls);
            if(cls==='saved'&&swatch){
              swatch.style.background=['dark','observatory'].includes(doc.documentElement.dataset.theme)?'#5ed694':'#157342';
              swatch.parentElement.title='Green line below a category · all armed tracks covered';
            }
            if(swatch?.nextElementSibling)swatch.nextElementSibling.textContent=text;
          }
          transport?.update(snapshot);
        },
        host:tableRows,redraw,expand:()=>setCollapsed(false,false),
        inspectRaw:()=>select('blocks','advanced'),
        drawLane:(canvas,d)=>window.GatewayTableTrackRanges.draw(canvas,d,{
          view:navView(),block:frame(),tip:tipHeight,healthy,
          marks:window.GatewayIndexTransport.project(transport?.getGlobalMarks())
        }),
        markedRange:()=>window.GatewayIndexTransport?.project(transport?.getGlobalMarks()),
        viewRange(from,to){
          const previous=bookmark(0);
          returnParent(-1);
          setCollapsed(false,false);dimensions();
          rememberView(previous);view=clampView({from,to},extent);fit=false;redraw();
        },...actions
      });
    };
    result.tableControls=()=>tableControls;
    result.getRecipes=getRecipes;result.refreshRecipes=refreshRecipes;
    result.addSavedRecipe=async(id,revision)=>{
      await refreshRecipes();
      if(!registryReady)throw Error(registryError||'The recipe list is still loading. Try again.');
      const entry=recipes.get(id);
      if(!entry||entry.revision!==revision)throw Error('Reload the saved recipe to check its current revision.');
      if(!entry.runnable)throw Error('This recipe is unavailable for block indexing.');
      const result=await presentation.addRecipe(entry);
      setCollapsed(false,false);
      return result;
    };
    result.getRecipe=id=>recipes.get(id);result.registryReady=()=>registryReady;result.getRegistryError=()=>registryError;
    if(window.GatewayIndexPresentation){
      presentation=window.GatewayIndexPresentation.mount({document:doc,controls:formHost,container:recipeRows,api,definitionFor,getRecipes,getSources:sourceTracks,
        drawLane:drawParentSummary,select:(id)=>sourceTracks().some(d=>d.id===id)?select(id,'advanced'):openAddDialog(true),onSaved:()=>dialog.close(),
        afterLayout:()=>render()});
    }
    doc.defaultView.addEventListener('message',event=>{
      const win=doc.defaultView;
      if(event.origin!==win.location.origin||event.data?.type!=='gateway:base-recipe-ready')return;
      if(!event.source||(event.source!==win.parent&&event.source!==doc.querySelector('#workspace-settings-panel iframe')?.contentWindow))return;
      setCollapsed(false,false);
      win.dispatchEvent(new win.CustomEvent('gateway:source-saved'));
    });
    doc.defaultView.addEventListener('gateway:source-saved',async()=>{await refreshRecipes();await presentation?.reload();combinedCache=null;render();});
    refreshRecipes();
    if(window.GatewayIndexTransport){
      transport=window.GatewayIndexTransport.mount({document:doc,root,timeline:result,api,refresh,notify,getSnapshot:()=>snapshot,inspect:(id,options)=>{if(recipes.has(id)){doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:inspect-recipe-output',{detail:{id}}));return;}selectIndex(id,'advanced');if(options)doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:timeline-inspect-index',{detail:{id,options}}));}});
      Object.assign(result,transport);
    }
    return result;
  }
  return {normalizeRanges,storedBodies,subtractRanges,combineCoverage,bodyEvidence,coveragePartitionRows,previewBoundary,toggleBlock,selectBlock,selectionMarkers,nearestMarker,clampView,coverageBins,trackModel,indexBounds,established,rulerStep,rulerNotch,rulerMarks,positionDividers,mount};
})();
