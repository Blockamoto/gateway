'use strict';
// A shared block-height viewport. Pixel aggregation never changes coverage;
// partial pixels remain visibly distinct from fully covered pixels.
window.GatewayIndexTimeline = (() => {
  const height = n => Number.isSafeInteger(n) && n >= 0 && n < Number.MAX_SAFE_INTEGER;
  const format = n => height(n) ? n.toLocaleString('en-GB') : 'Unknown';
  const blockCount = n => format(n) + (n === 1 ? ' block' : ' blocks');
  const parcelDefinition = definition => definition?.id !== 'bitmap-parcels-standard-v1-replay-v4' && (definition?.kind === 'parcel' || definition?.producer_kind === 'parcel' || /^bitmap-(?:parcels(?:-|$)|parcel-chain(?:-|$))/.test(definition?.id || ''));
  function parcelVisible(definition){return !parcelDefinition(definition);}
  const count = ranges => ranges.reduce((n, r) => n + r.to - r.from + 1, 0);
  const labelRange = r => r.from === r.to ? format(r.from) : format(r.from) + '–' + format(r.to);
  function normalizeRanges(ranges) {
    const result = [];
    for (const r of (Array.isArray(ranges) ? ranges : []).filter(r => r && height(r.from) && height(r.to) && r.to >= r.from).map(r => ({from:r.from, to:r.to})).sort((a,b) => a.from-b.from || a.to-b.to)) {
      const last = result.at(-1);
      if (last && r.from <= last.to + 1) last.to = Math.max(last.to, r.to);
      else result.push(r);
    }
    return result;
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
  function coverageLabel(model) {
    const saved=model.definition.id==='blocks'?model.projection?.retained_coverage:null;
    if(!saved)return blockCount(model.total)+(model.complete?'':' mapped');
    if(saved.state==='complete'&&saved.complete===true&&height(saved.total_blocks))return blockCount(saved.total_blocks)+' saved';
    const state=saved.state==='rebuilding'?'rebuilding map':'mapping incomplete';
    return (height(saved.observed_blocks)&&saved.observed_blocks>0?'At least '+blockCount(saved.observed_blocks)+' saved · ':'Saved-body total unknown · ')+state;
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
    const coverage=projected ? subtractRanges(projected.coverage,projected.gaps) : ['headers','blocks','txio-links','txio-values','txio-scripts','txio-sat-ranges'].includes(definition.id) || invalid ? [] : subtractRanges(instances.flatMap(i=>i.coverage||[]),instances.flatMap(i=>i.gaps||[]));
    // A saved live origin is a build choice, not the catalog's potential span.
    const suggestedFrom=['inscriptions','headers','blocks','tx-locator'].includes(definition.id)?window.GatewayIndexCards.model(definition,{}).initialFrom:null;
    const potentialFrom=height(projected?.potential_from)?projected.potential_from:height(suggestedFrom)?suggestedFrom:null;
    const state=definition.id==='utxo-state'&&window.GatewayUTXOPanel?window.GatewayUTXOPanel.model(snapshot).label:definition.id==='address-state'&&window.GatewayAddressPanel?window.GatewayAddressPanel.model(snapshot).label:definition.id==='txio-sat-ranges'&&window.GatewaySatPanel?window.GatewaySatPanel.model(snapshot).label:base.state;
    const run=snapshot.run?.run,progress=run?.consumers?.find(c=>c.index===(definition.owner||definition.id)),armed=snapshot.run?.prepared?.consumers?.find(c=>c.index===(definition.owner||definition.id))?.armed,savedProgress=height(progress?.height)&&/^[0-9a-f]{64}$/i.test(progress?.commitment||'')&&/^[0-9a-f]{64}$/i.test(progress?.block_hash||'');
    const staged=definition.id==='tx-locator'&&armed===true&&['running','waiting','pausing'].includes(run?.state)&&!['off','blocked'].includes(progress?.admission_state)&&!['off','failed','rebuild_required'].includes(progress?.state)&&height(progress?.staged_height)&&height(progress?.staged_blocks)&&progress.staged_blocks>0&&progress.staged_height>(height(progress.height)?progress.height:-1)?{saved:savedProgress?'Block '+format(progress.height):'No blocks saved in this run',processed:'Block '+format(progress.staged_height),awaiting:blockCount(progress.staged_blocks)+' · '+format(progress.staged_records)+' records · '+format(progress.staged_bytes)+' bytes',note:(savedProgress?'Saved through block '+format(progress.height)+'. ':'No blocks saved in this run. ')+'Processed through block '+format(progress.staged_height)+'; '+blockCount(progress.staged_blocks)+' awaiting batch save. These processed blocks are not saved yet. Pause or Off can discard them.'}:null;
    return {...base,state,definition,coverage,total:count(coverage),complete:projected ? projected.coverage_complete !== false : !['headers','blocks','txio-links','txio-values','txio-scripts','txio-sat-ranges'].includes(definition.id),potentialFrom,note:projected?.note||'',sources:projected?.sources||[],stale:invalid,projection:projected,staged};
  }
  // Saved processing origins outrank catalog defaults. Provider and reported
  // ranges never establish a local index boundary.
  function indexBounds(definition,snapshot) {
    if(!definition||definition.locked)return null;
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
    const baked=window.GatewayIndexCards.model(definition,{}).initialFrom;
    const origin=height(baked)?baked:height(definition.start_height)?definition.start_height:null;
    if(origin!==null&&position<origin)return origin;
    const ranges=indexBounds(definition,snapshot)?.ranges||[];
    return ranges.length&&position>=ranges[0].from?ranges.at(-1).to:position;
  }
  const layers=[['txio-links','IO Links'],['txio-values','Values'],['txio-scripts','ScriptPubKeys'],['txio-sat-ranges','Sat Ranges']];
  const trackColors={headers:['#517965','#96c9ad'],blocks:['#548496','#91bdcf'],'txio-links':['#6b5ba6','#b7a5ec'],'txio-values':['#9a6728','#e2b875'],'txio-scripts':['#247c78','#7acdc7'],'txio-sat-ranges':['#98673f','#ebbc83'],'utxo-state':['#3e719f','#8dbce8'],'address-state':['#9b596d','#ed9bb6'],'address-history':['#866f30','#d8c27d']};
  const trackColor=(id,dark)=> (trackColors[id]||trackColors.blocks)[dark?1:0];
  function childDefinitions(snapshot){return layers.flatMap(([id,name])=>{const owner=(snapshot.definitions||[]).find(d=>d.id===(id==='txio-sat-ranges'?'sat-state':'txo-spender'));return owner?[{...owner,id,name,owner:owner.id,theory:id==='txio-sat-ranges'?'Ordered Sat ranges for retained outputs. Selected output ranges do not establish full block coverage.':name+' retained by TXIO. This layer reports its own verified coverage.'}]:[];});}
  function established(definition,snapshot) {
    const id=definition.id;
    if(id==='headers')return true;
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
  function mount({document:doc,root,workspace,api,refresh,select:selectIndex,notify,buildRange,openEntity,onFocus,onDetail,onEntity,loadHierarchy,loadRevealMarkers,onInscription}) {
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(text,id,title,action)=>{const n=el('button',text);n.type='button';if(id)n.id=id;if(title){n.title=title;n.setAttribute('aria-label',title);}n.addEventListener('click',action);return n;};
    const entries=new Map(),indexSelections=new Map(),selectedTracks=new Set();let trackSelectionAnchor=null,selectingLabels=false,transport=null,snapshot={},selected='',skipContext=null,selection=null,playhead=null,healthy=false,busy=false,view={from:0,to:0},extent=0,fit=true,drawing=false,selectionChanging=false,pendingMarkerFocus=null;
    const storageKey='gateway.timeline.workspace.v1';let preferences={};try{preferences=JSON.parse(doc.defaultView.localStorage.getItem(storageKey)||'{}')||{};}catch{}
    const added=new Set(Array.isArray(preferences.tracks)?preferences.tracks.filter(id=>typeof id==='string'&&id!=='satline'&&id.length<100):[]);
    const hidden=new Set(Array.isArray(preferences.hiddenTracks)?preferences.hiddenTracks.filter(id=>typeof id==='string'&&id!=='headers'&&id.length<100):[]);
    let presentation=null;const groups=new Map(),categoryOpen={blocks:preferences.categoryOpen?.blocks===true,txio:preferences.categoryOpen?.txio===true,addresses:preferences.categoryOpen?.addresses===true,ordinals:preferences.categoryOpen?.ordinals===true,bitmap:preferences.categoryOpen?.bitmap===true};
    const groupOf=id=>['headers','blocks'].includes(id)?'blocks':['txio-sat-ranges','inscriptions'].includes(id)?'ordinals':['tx-locator','utxo-state'].includes(id)||layers.some(([layer])=>layer===id)?'txio':['address-state','address-history'].includes(id)?'addresses':/^bitmap-/.test(id)?'bitmap':null;
    const districtExpanded={...(preferences.districts||{})};let bitmapComparison=null;
    const customBitmap=id=>/^bitmap-(?:districts|parcels|chain)-[0-9a-f]{32}$/.test(id||'');
    const bitmapFeature=name=>doc.defaultView.GatewayBitmapWorkspace?.featureEnabled(snapshot,name)===true;
    const deferredBitmap=id=>customBitmap(id)&&!bitmapFeature('custom_execution');
    const savedOrder=preferences.order&&typeof preferences.order==='object'?preferences.order:{},siblingOrder=Object.create(null);for(const [parent,ids]of Object.entries(savedOrder))if(Array.isArray(ids)&&/^(?:root|group:(?:blocks|txio|addresses|ordinals|bitmap)|district:bitmap-districts(?:-canonical(?:-v2)?|-standard-v1|-[0-9a-f]{32})?)$/.test(parent))siblingOrder[parent]=ids.filter(id=>typeof id==='string').slice(0,2000);let trackDrag=null,layoutLoaded=false,layoutEdits=0,layoutSaveVersion=0,layoutSaveTail=Promise.resolve();
    function migrateSiblingOrder(){
      const moved=new Set(),oldRoot=siblingOrder.root||[],hasExplicit=oldRoot.includes('group:ordinals');let hasGroup=hasExplicit;const nextRoot=[];
      for(const id of oldRoot){if(id==='inscriptions'){moved.add(id);if(!hasGroup){nextRoot.push('group:ordinals');hasGroup=true;}}else nextRoot.push(id);}
      const oldTx=siblingOrder['group:txio'];if(oldTx)siblingOrder['group:txio']=oldTx.filter(id=>{if(id==='txio-sat-ranges'){moved.add(id);return false;}return true;});
      if(moved.size){if(!hasGroup&&nextRoot.length){const at=nextRoot.indexOf('group:bitmap');nextRoot.splice(at<0?nextRoot.length:at,0,'group:ordinals');}siblingOrder.root=[...new Set(nextRoot)];const children=siblingOrder['group:ordinals']||(siblingOrder['group:ordinals']=[]);for(const id of ['txio-sat-ranges','inscriptions'])if(moved.has(id)&&!children.includes(id))children.push(id);}
      for(const[parent,ids]of Object.entries(siblingOrder)){for(const id of ids){const d=definitionFor(id),next=d&&reorderParent(id);if(d&&next&&next!==parent){const list=siblingOrder[next]||(siblingOrder[next]=[]);if(!list.includes(id))list.push(id);}}siblingOrder[parent]=ids.filter(id=>!chainParent({id})&&(!definitionFor(id)||reorderParent(id)===parent));}
    }
    function saveProfileLayout(){const version=++layoutSaveVersion;layoutSaveTail=layoutSaveTail.catch(()=>{}).then(async()=>{if(version!==layoutSaveVersion)return;try{await api('layout',{order:JSON.parse(JSON.stringify(siblingOrder))});}catch(error){notify?.('Track order is saved in this browser; the profile copy could not be saved: '+error.message,true);}});}
    function loadProfileLayout(){if(layoutLoaded||!(snapshot.definitions||[]).length)return;layoutLoaded=true;const editing=layoutEdits;Promise.resolve().then(()=>api('layout')).then(value=>{if(layoutEdits!==editing||![1,2,3].includes(value?.schema)||!value.order||typeof value.order!=='object'||Array.isArray(value.order))return;if((value.revision===0||value.revision===undefined)&&!Object.values(value.order).some(ids=>Array.isArray(ids)&&ids.length)&&Object.values(siblingOrder).some(ids=>ids.length)){saveProfileLayout();return;}for(const key of Object.keys(siblingOrder))delete siblingOrder[key];for(const [parent,ids]of Object.entries(value.order))if(Array.isArray(ids)&&/^(?:root|group:(?:blocks|txio|addresses|ordinals|bitmap)|district:bitmap-districts(?:-canonical(?:-v2)?|-standard-v1|-[0-9a-f]{32})?)$/.test(parent))siblingOrder[parent]=ids.filter(id=>typeof id==='string').slice(0,2000);render();save();}).catch(()=>{/* Local preferences remain usable while profile storage is unavailable. */});}
    const chainParent=d=>/^bitmap-(?:district|parcel)-chain-dev-v1$|^bitmap-chain(?:-|$)/.test(d.id)?d.district_instance||d.parent_instance||(d.id==='bitmap-chain'?'bitmap-districts':d.id.replace('bitmap-chain-','bitmap-districts-')):null;
    const isDistrict=d=>/^bitmap-districts(?:-|$)/.test(d.id);
    const parcelParent=()=>null; // Bitmap Districts and Parcels are sibling indexing tracks.
    const bitmapParent=d=>parcelParent(d)||chainParent(d);
    const groupName=id=>({blocks:'Blocks',txio:'Transactions',addresses:'Addresses',ordinals:'Ordinals',bitmap:'Bitmap'})[id];
    const trackName=d=>({headers:'Headers',blocks:'Raw blocks','address-state':'Current UTXOs','address-history':'Historical outputs'})[d.id]||d.name;
    const miniName=d=>({'tx-locator':'TX ID Locators','txio-links':'IO Links','txio-values':'Values','txio-scripts':'Scripts','utxo-state':'UTXO','txio-sat-ranges':'Sat Ranges','bitmap-districts-standard-v1':'Bitmap Districts','bitmap-parcels-standard-v1-replay-v4':'Bitmap Parcels','address-state':'Current','address-history':'History'})[d.id]||trackName(d);
    const definitionFor=id=>childDefinitions(snapshot).find(d=>d.id===id)||(snapshot.definitions||[]).find(d=>d.id===id)||savedRecipes.get(id);
    function select(id,nextView){skipContext=id;const d=definitionFor(id);selectIndex(d?.owner||id,nextView);if(d?.owner){selected=id;skipContext=id;selection={id,kind:'track'};render();}}
    let trackHeight=Math.max(24,Math.min(220,Number(preferences.trackZoomHeight)||24)),spaceHeld=false,spaceDragged=false,drag=null,suppressClick=false,hovering=false;
    const pointers=new Map();let pinch=null;
    let hierarchy=[],hierarchySerial=0,hierarchyRequest=null,hierarchyBusy=false,entityTimer=null,hierarchyError='',focusedResource=null,revealRequest=null,revealSerial=0,revealSnapshotKey='',revealChooser=null,revealChooserAnchor=null,observedTip='',observedStale='',tipHeight=null,validationRequest=null;const resourceAnchors=new Map();const revealCache=new Map();
    const hierarchyCache=new Map();
    const frame=()=>hierarchy.at(-1),navView=()=>frame()?.view||view,navExtent=()=>frame()?Math.max(0,(frame().count??1)-1):extent;
    function setNavView(value){queueBitmapTargets();if(hierarchyBusy)cancelHierarchy();if(frame())frame().view=clampView(value,navExtent());else{view=clampView(value,extent);fit=false;}}
    function save(){try{doc.defaultView.localStorage.setItem(storageKey,JSON.stringify({tracks:[],hiddenTracks:[],trackZoomHeight:trackHeight,categoryOpen,districts:districtExpanded,order:siblingOrder,collapsed:preferences.collapsed}));}catch{}}
    root.style.setProperty('--timeline-track-height',trackHeight+'px');
    root.classList.add('index-timeline');
    const inspector=el('section',undefined,'timeline-inspector');inspector.id='timeline-inspector';inspector.setAttribute('aria-label','Selection inspector');
    const inspectorTop=el('div',undefined,'timeline-inspector-top'),identity=el('div'),eyebrow=el('div','INDEX WORKSPACE','eyebrow');
    const title=el('h2','Select an index');title.id='timeline-selection-title';const status=el('span','','timeline-state');
    const subtitle=el('p','Explore your local coverage. Select a track, range or block.','timeline-description');
    identity.append(eyebrow,title,subtitle);inspectorTop.append(identity,status);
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
    inspector.append(inspectorTop,meta,controls,selectionList,notice,advanced);
    const editor=el('section',undefined,'timeline-editor');editor.setAttribute('aria-label','Index timeline');
    const icon=(paths)=>{const svg=doc.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');for(const d of paths){const path=doc.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',d);svg.append(path);}return svg;};
    const controlBar=el('div',undefined,'timeline-control-bar'),transportSlot=el('div',undefined,'timeline-transport-slot');transportSlot.id='timeline-transport-slot';
    const navigation=el('div',undefined,'timeline-navigation');
    const fitButton=button('','timeline-fit','Fit the whole chain',()=>{returnParent(-1);fit=true;redraw();});
    fitButton.append(icon(['M4 12h16','m8 8-4 4 4 4','m16 8 4 4-4 4']));navigation.append(fitButton);controlBar.append(transportSlot,navigation);
    // The shell address is the only resource address input. Timeline controls
    // live beside the ruler rather than in a separate lower controls panel.
    const rulerRow=el('div',undefined,'timeline-ruler-row'),rulerLabel=el('div',undefined,'timeline-ruler-label'),ruler=el('div',undefined,'timeline-ruler');ruler.id='timeline-ruler';
    ruler.tabIndex=0;ruler.setAttribute('role','slider');ruler.setAttribute('aria-label','Timeline playhead');ruler.setAttribute('aria-orientation','horizontal');ruler.addEventListener('keydown',positionKey);
    const savedRecipes=new Map();let recipeTracks=null;
    const trackPanel=el('section',undefined,'timeline-tracks-panel');trackPanel.id='timeline-tracks-panel';trackPanel.hidden=true;inspector.append(trackPanel);
    trackPanel.append(el('h2','Build your index workspace'),el('p','Create a custom index from a recipe, add one you have saved, or organize tracks into groups.','small muted'));
    const trackChoices=el('div',undefined,'presentation-actions');
    function showTrackForm(kind){const forms=trackPanel.querySelectorAll('.presentation-editor');forms.forEach((form,i)=>form.open=i===(kind==='saved'?1:0));forms[kind==='saved'?1:0]?.querySelector('input,select')?.focus();}
    const indexChoices=el('div',undefined,'presentation-actions');indexChoices.hidden=true;
    indexChoices.append(button('Create recipe',null,null,()=>doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:recipe-editor'))),button('Use saved recipe',null,null,()=>{presentation?.begin('track');showTrackForm('group');}));
    trackChoices.append(button('Category',null,null,()=>{indexChoices.hidden=true;presentation?.begin('category');showTrackForm('group');}),button('New index',null,null,()=>{indexChoices.hidden=false;trackPanel.querySelectorAll('.presentation-editor').forEach(form=>form.open=false);indexChoices.querySelector('button')?.focus();}));trackPanel.append(trackChoices,indexChoices);
    const addButton=button('+','timeline-add-index','Add a category or track',()=>doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:add-track')));
    addButton.className='timeline-add-circle';
    const addIcon=doc.createElementNS('http://www.w3.org/2000/svg','svg'),addPath=doc.createElementNS('http://www.w3.org/2000/svg','path');
    addIcon.setAttribute('viewBox','0 0 12 12');addIcon.setAttribute('aria-hidden','true');addIcon.setAttribute('width','12');addIcon.setAttribute('height','12');addPath.setAttribute('d','M6 1v10M1 6h10');addPath.setAttribute('stroke','currentColor');addPath.setAttribute('stroke-width','1.5');addPath.setAttribute('fill','none');addIcon.append(addPath);addButton.replaceChildren(addIcon);
    addButton.title='Add a category or track';
    addButton.setAttribute('aria-controls',trackPanel.id);
    const picker=el('div',undefined,'timeline-index-picker');picker.id='timeline-index-picker';picker.hidden=true;picker.setAttribute('role','group');picker.setAttribute('aria-label','Available index tracks');
    rulerRow.append(rulerLabel,ruler);
    const trackArea=el('div',undefined,'timeline-track-area'),trackViewport=el('div',undefined,'timeline-track-viewport'),tracks=el('div',undefined,'timeline-tracks'),empty=el('p','Reading local coverage…','timeline-empty');trackViewport.id='timeline-track-viewport';const presentationRows=el('div',undefined,'presentation-rows');presentationRows.hidden=true;trackViewport.append(tracks,presentationRows,empty);const playheadOverlay=el('div',undefined,'timeline-playhead-overlay'),playheadLine=el('div',undefined,'timeline-playhead-line'),hoverOverlay=el('div',undefined,'timeline-playhead-overlay'),hoverLine=el('div',undefined,'timeline-hover-line');playheadOverlay.setAttribute('aria-hidden','true');playheadOverlay.hidden=true;playheadOverlay.append(playheadLine);hoverOverlay.setAttribute('aria-hidden','true');hoverOverlay.hidden=true;hoverOverlay.append(hoverLine);let hoverPoint=null,shiftHeld=false;
    const addRow=el('div',undefined,'timeline-add-track-row');addRow.setAttribute('aria-label','Add to timeline');addRow.append(addButton,el('span','Add a category or track','timeline-add-label'),picker);trackViewport.append(addRow);
    const reorderStatus=el('span','','timeline-reorder-status');reorderStatus.id='timeline-reorder-status';reorderStatus.setAttribute('role','status');tracks.append(reorderStatus);
    function reorderParent(key){if(key.startsWith('group:'))return 'root';const d=definitionFor(key);if(!d)return null;const parent=bitmapParent(d);return parent?'district:'+parent:groupOf(key)?'group:'+groupOf(key):'root';}
    function reorderIDs(parent){const defs=allDefinitions().filter(d=>d.id!=='satline'&&(!d.locked||customBitmap(d.id))).flatMap(d=>['txo-spender','sat-state'].includes(d.id)?childDefinitions(snapshot).filter(child=>child.owner===d.id):[d]);const ids=[];for(const d of defs){if(chainParent(d))continue;if(parent==='root'){if(bitmapParent(d))continue;const key=groupOf(d.id)?'group:'+groupOf(d.id):d.id;if(!ids.includes(key))ids.push(key);}else if(reorderParent(d.id)===parent)ids.push(d.id);}if(parent==='root'){const defaults=['group:blocks','group:txio','group:addresses','group:ordinals','group:bitmap'],position=id=>{const n=defaults.indexOf(id);return n<0?defaults.length:n;};ids.sort((a,b)=>position(a)-position(b));}return orderIDs(parent,ids);}
    function orderIDs(parent,ids){const saved=(siblingOrder[parent]||[]).filter(id=>ids.includes(id));const clean=[...new Set([...saved,...ids])];if(siblingOrder[parent])siblingOrder[parent]=clean;return clean;}
    function moveTrack(key,target,after=false){const parent=reorderParent(key);if(!parent||reorderParent(target)!==parent||key===target)return false;const ids=reorderIDs(parent).filter(id=>id!==key),at=ids.indexOf(target);if(at<0)return false;ids.splice(at+(after?1:0),0,key);siblingOrder[parent]=ids;layoutEdits++;save();saveProfileLayout();trackDrag=null;render();reorderStatus.textContent='Moved '+(key.startsWith('group:')?groupName(key.slice(6)):definitionFor(key)?.name||key)+' within its parent.';return true;}
    function reorderHandle(key,name){const handle=button('',null,'Reorder '+name,()=>{});handle.className='timeline-reorder-handle';handle.dataset.reorderKey=key;handle.draggable=true;handle.innerHTML='<svg viewBox="0 0 12 16" width="10" height="14" aria-hidden="true" fill="currentColor"><circle cx="3" cy="3" r="1"/><circle cx="9" cy="3" r="1"/><circle cx="3" cy="8" r="1"/><circle cx="9" cy="8" r="1"/><circle cx="3" cy="13" r="1"/><circle cx="9" cy="13" r="1"/></svg>';handle.title='Reorder '+name+'. Drag within this parent, or use Alt + Up / Down.';handle.addEventListener('pointerdown',event=>event.stopPropagation());handle.addEventListener('click',event=>event.stopPropagation());handle.addEventListener('dragstart',event=>{if(reorderIDs(reorderParent(key)).length<2){event.preventDefault();return;}event.stopPropagation();trackDrag={key,parent:reorderParent(key)};event.dataTransfer.effectAllowed='move';event.dataTransfer.setData('text/plain',key);root.dataset.reordering='true';});handle.addEventListener('dragend',()=>{trackDrag=null;delete root.dataset.reordering;for(const row of tracks.querySelectorAll('[data-reorder-drop]'))delete row.dataset.reorderDrop;});handle.addEventListener('keydown',event=>{if(!event.altKey||!['ArrowUp','ArrowDown'].includes(event.key))return;event.preventDefault();event.stopPropagation();const ids=reorderIDs(reorderParent(key)),at=ids.indexOf(key),next=at+(event.key==='ArrowUp'?-1:1);if(next<0||next>=ids.length)return;if(moveTrack(key,ids[next],next>at))doc.defaultView.requestAnimationFrame(()=>[...tracks.querySelectorAll('[data-reorder-key]')].find(node=>node.dataset.reorderKey===key)?.focus({preventScroll:true}));});return handle;}
    function reorderTarget(row,key){row.addEventListener('dragover',event=>{if(!trackDrag||trackDrag.parent!==reorderParent(key)||trackDrag.key===key)return;event.preventDefault();event.stopPropagation();event.dataTransfer.dropEffect='move';row.dataset.reorderDrop='true';});row.addEventListener('dragleave',()=>delete row.dataset.reorderDrop);row.addEventListener('drop',event=>{if(!trackDrag||trackDrag.parent!==reorderParent(key))return;event.preventDefault();event.stopPropagation();const source=trackDrag.key,after=event.clientY>row.getBoundingClientRect().top+row.getBoundingClientRect().height/2;delete row.dataset.reorderDrop;delete root.dataset.reordering;moveTrack(source,key,after);});}
    function makeScrollbar(axis) {
      const bar=el('div',undefined,'timeline-scrollbar timeline-scrollbar-'+axis);bar.id='timeline-scrollbar-'+axis;bar.dataset.axis=axis;
      const thumb=el('div',undefined,'timeline-scroll-thumb');thumb.tabIndex=0;thumb.setAttribute('role','scrollbar');thumb.setAttribute('aria-orientation',axis);thumb.setAttribute('aria-label',axis==='horizontal'?'Visible block range':'Visible index tracks');thumb.setAttribute('aria-controls',axis==='horizontal'?'timeline-ruler':'timeline-track-viewport');
      const start=button('',null,axis==='horizontal'?'Change first visible block':'Increase or decrease track height from the top',()=>{}),end=button('',null,axis==='horizontal'?'Change last visible block':'Increase or decrease track height from the bottom',()=>{});
      for(const [handle,edge] of [[start,'start'],[end,'end']]){handle.className='timeline-scroll-handle '+edge;handle.dataset.edge=edge;handle.setAttribute('role','slider');handle.setAttribute('aria-orientation',axis);thumb.append(handle);}
      bar.append(thumb);return {bar,thumb,start,end,axis};
    }
    const horizontal=makeScrollbar('horizontal'),vertical=makeScrollbar('vertical'),scrollbarRow=el('div',undefined,'timeline-scrollbar-row');scrollbarRow.append(el('div',undefined,'timeline-scrollbar-spacer'),horizontal.bar);trackArea.append(trackViewport,vertical.bar,playheadOverlay,hoverOverlay);
    const footer=el('div',undefined,'timeline-footer'),legend=el('div',undefined,'timeline-legend');
    for(const [cls,text] of [['saved','Available locally'],['potential','Potential · not stored'],['partial','Mixed coverage · zoom in'],['requested','Requested work']]){const item=el('span',undefined,'timeline-legend-item'),swatch=el('i',undefined,'timeline-swatch '+cls);swatch.setAttribute('aria-hidden','true');item.append(swatch,el('span',text));legend.append(item);}
    const viewportLabel=el('span','','timeline-viewport-label');viewportLabel.id='timeline-viewport-label';footer.append(legend,viewportLabel);
    const help=el('details',undefined,'timeline-help');help.append(el('summary','Navigation help'));
    const instructions=el('p','Arm the indexes you want, choose Live on tracks that should follow new blocks, set a shared In and Out, then press Play to review the start boundaries and each track’s requirements before starting. Requirements and run status appear in the top-left panel. Changes while running are staged for a later reviewed Start; the active scope remains unchanged. A marked Out is a hard cap for every track. Click a lane or enter a resource in the address bar to move the playhead; I sets In and O sets Out. Shift + click track labels selects a sibling range of tracks; Delete opens their exact deletion scope. Hold Shift over a track to preview its origin or saved end; Shift + click moves the playhead there. Drag either range handle to move it; right-click clears it. Delete clears a focused handle only when no tracks are selected. Left / Right steps one item, Shift + Left / Right jumps to the previous / next ruler notch at the current zoom, Home / End moves to the current parent bounds, and Up / Down returns to the parent or explores the focused item. Enter also explores; Escape returns to the parent. Navigation never starts indexing. Vertical wheel scrolling moves through tracks; when collapsed, it scrolls the visible details. Ctrl / Command + wheel or trackpad/touch pinch over the time area zooms at the pointer. Horizontal trackpad scrolling or Shift + wheel pans. Alt + wheel over expanded lanes resizes tracks. The label column always scrolls vertically. Hold Space and drag to pan in both directions. + / − zooms; Fit restores the chain view.','timeline-instructions');instructions.id='timeline-instructions';help.append(instructions);
    const coverageDetails=el('details',undefined,'timeline-exact'),coverageSummary=el('summary','Exact coverage'),coverageList=el('div',undefined,'timeline-exact-list');coverageDetails.append(coverageSummary,coverageList);
    const tooltip=el('div',undefined,'timeline-tooltip');tooltip.hidden=true;tooltip.setAttribute('role','status');
    help.firstChild.textContent='?';help.firstChild.setAttribute('aria-label','Timeline navigation help');help.firstChild.title='Timeline navigation help';controlBar.append(help);inspector.append(coverageDetails);
    instructions.tabIndex=0;instructions.setAttribute('role','region');instructions.setAttribute('aria-label','Timeline navigation instructions');
    function positionHelp(){if(!help.open)return;const rect=help.firstChild.getBoundingClientRect(),margin=12,width=Math.min(380,winWidth()-margin*2),above=rect.top-margin-6,below=doc.defaultView.innerHeight-rect.bottom-margin-6,up=above>=below;instructions.style.width=width+'px';instructions.style.maxHeight=Math.max(40,Math.min(360,up?above:below))+'px';instructions.style.left=Math.max(margin,Math.min(rect.right-width,winWidth()-width-margin))+'px';instructions.style.top=(up?Math.max(margin,rect.top-instructions.getBoundingClientRect().height-6):rect.bottom+6)+'px';}
    function winWidth(){return doc.documentElement.clientWidth||doc.defaultView.innerWidth;}
    help.addEventListener('toggle',positionHelp);doc.defaultView.addEventListener('resize',positionHelp);
    doc.addEventListener('pointerdown',event=>{if(help.open&&!help.contains(event.target))help.open=false;},{capture:true});
    doc.addEventListener('keydown',event=>{if(help.open&&event.key==='Escape'){event.preventDefault();event.stopPropagation();help.open=false;help.firstChild.focus({preventScroll:true});}},{capture:true});
    doc.defaultView.addEventListener('blur',()=>{help.open=false;});
    const collapse=button('','timeline-collapse','Collapse index tracks',()=>setCollapsed(root.dataset.timelineCollapsed!=='true'));collapse.append(icon(['M8 8h8','m8 15 4-4 4 4']));collapse.setAttribute('aria-expanded','true');collapse.setAttribute('aria-controls','timeline-track-viewport');collapse.className='timeline-pull-tab';editor.append(collapse);
    const compact=el('div',undefined,'timeline-compact');compact.hidden=true;
    const compactLabel=el('div',undefined,'timeline-compact-label');compactLabel.setAttribute('role','group');compactLabel.setAttribute('aria-label','Timeline playback and navigation');
    const compactScrubber=el('canvas',undefined,'timeline-compact-lane');compactScrubber.id='timeline-compact-scrubber';compactScrubber.tabIndex=0;compactScrubber.setAttribute('role','slider');compactScrubber.setAttribute('aria-label','Timeline playhead');compactScrubber.setAttribute('aria-orientation','horizontal');compactScrubber.addEventListener('keydown',positionKey);
    compactScrubber.addEventListener('click',event=>{if(suppressClick||spaceHeld)return;focusPosition(heightAt(event.clientX),true);});
    compactScrubber.addEventListener('dblclick',()=>zoomIntoFocus());
    compact.append(compactLabel,compactScrubber);
    const hierarchyBar=el('div',undefined,'timeline-hierarchy-bar'),breadcrumbs=el('nav',undefined,'timeline-breadcrumbs'),hierarchyNote=el('span','','timeline-hierarchy-note');breadcrumbs.id='timeline-breadcrumbs';breadcrumbs.setAttribute('aria-label','Timeline hierarchy');hierarchyNote.id='timeline-hierarchy-note';hierarchyNote.setAttribute('role','status');hierarchyBar.append(breadcrumbs,hierarchyNote);rulerLabel.append(hierarchyBar);
    const upper=el('div',undefined,'timeline-upper-workspace'),viewport=el('section',undefined,'workspace-viewport');viewport.id='workspace-viewport';viewport.setAttribute('aria-label','Resource visualization');
    const fullscreen=button('⛶','workspace-viewport-fullscreen','Fullscreen resource visualization',()=>{});fullscreen.setAttribute('aria-pressed','false');
    const viewportBody=el('div',undefined,'workspace-viewport-body');viewportBody.id='workspace-viewport-body';viewportBody.append(el('p','Select a block or inscription to view it.','workspace-viewport-empty'));
    viewport.append(fullscreen,viewportBody);upper.append(inspector,viewport);
    editor.append(controlBar,rulerRow,compact,trackArea,scrollbarRow,footer,tooltip);root.append(upper,editor);
    function setCollapsed(value,focusControl=true){closeRevealPicker();help.open=false;value=Boolean(value);if(value&&focusControl){skipContext=null;selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}preferences.collapsed=value;save();root.dataset.timelineCollapsed=String(value);compact.hidden=!value;trackArea.hidden=footer.hidden=value;collapse.title=value?'Expand index tracks':'Collapse index tracks';collapse.setAttribute('aria-label',collapse.title);collapse.setAttribute('aria-expanded',String(!value));doc.defaultView.dispatchEvent(new doc.defaultView.Event('gateway:timeline-layout'));draw();if(focusControl)collapse.focus({preventScroll:true});}
    function allDefinitions(){return [...(snapshot.definitions||[])].filter(d=>parcelVisible(d,snapshot)).sort((a,b)=>a.id==='headers'?-1:b.id==='headers'?1:0);}
    function ordered(){
      const defs=allDefinitions().filter(d=>d.id!=='satline'&&(!d.locked||customBitmap(d.id))&&!chainParent(d)).flatMap(d=>['txo-spender','sat-state'].includes(d.id)?childDefinitions(snapshot).filter(child=>child.owner===d.id):[d]);
      const order=['headers','blocks','tx-locator','txio-links','txio-values','txio-scripts','utxo-state','address-state','address-history','txio-sat-ranges','inscriptions','bitmap-districts'],position=id=>{const n=order.indexOf(id);return n<0?order.length:n;},top=defs.filter(d=>!parcelParent(d)).sort((a,b)=>position(a.id)-position(b.id)),units=[...new Set(top.map(d=>groupOf(d.id)?'group:'+groupOf(d.id):d.id))],result=[];
      for(const unit of orderIDs('root',units)){const children=unit.startsWith('group:')?top.filter(d=>groupOf(d.id)===unit.slice(6)):top.filter(d=>d.id===unit),parent=unit.startsWith('group:')?unit:'root';for(const id of (unit.startsWith('group:')?orderIDs(parent,children.map(d=>d.id)):children.map(d=>d.id))){const d=children.find(d=>d.id===id);result.push(d);if(isDistrict(d))for(const childID of orderIDs('district:'+d.id,defs.filter(child=>parcelParent(child)===d.id).map(child=>child.id)))result.push(defs.find(child=>child.id===childID));}}
      for(const d of defs)if(!result.includes(d))result.push(d);return result;
    }
    function renderPicker(){}
    function positionPicker(){const rect=addButton.getBoundingClientRect(),vw=doc.documentElement.clientWidth||800,vh=doc.documentElement.clientHeight||600,gap=8,margin=16,below=Math.max(0,vh-margin-rect.bottom-gap),above=Math.max(0,rect.top-margin-gap),down=below>=Math.min(120,picker.scrollHeight)||below>=above;picker.style.position='fixed';picker.style.maxHeight=(down?below:above)+'px';const box=picker.getBoundingClientRect();picker.style.left=clamp(rect.left,8,Math.max(8,vw-box.width-8))+'px';picker.style.top=(down?rect.bottom+gap:Math.max(margin,rect.top-gap-box.height))+'px';}
    doc.addEventListener('pointerdown',event=>{if(!addRow.contains(event.target)){picker.hidden=true;addButton.setAttribute('aria-expanded','false');}});
    picker.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();picker.hidden=true;addButton.setAttribute('aria-expanded','false');addButton.focus();}});
    function current(){const d=definitionFor(selected);return d?trackModel(d,snapshot):null;}
    function parentKey(value){return [value.kind,value.height,value.txIndex??'',value.outputIndex??''].join(':');}
    function coordinate(value){if(value.kind==='block')return value.height+'.bitcoin';if(value.kind==='transaction')return value.txIndex+'.'+value.height+'.bitcoin';if(value.kind==='input')return 'i'+value.inputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';if(value.kind==='output')return value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';return value.satOffset+'.'+value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';}
    function childEntity(index){const p=frame();if(!p)return {kind:'block',height:index,address:index+'.bitcoin'};const value=p.kind==='block'?{kind:'transaction',height:p.height,txIndex:index}:p.kind==='transaction'?{kind:'output',height:p.height,txIndex:p.txIndex,outputIndex:index}:{kind:'satpoint',height:p.height,txIndex:p.txIndex,outputIndex:p.outputIndex,satOffset:index};return {...value,address:coordinate(value)};}
    function positionLabel(index){const p=frame();return (p?(p.kind==='block'?'Transaction ':p.kind==='transaction'?'Output ':'Output-local sat '):'Block ')+format(index);}
    function cancelHierarchy(){closeRevealPicker();hierarchySerial++;revealSerial++;revealRequest?.abort();revealRequest=null;hierarchyRequest?.abort();hierarchyRequest=null;validationRequest?.abort();validationRequest=null;hierarchyBusy=false;doc.defaultView.clearTimeout(entityTimer);entityTimer=null;}
    function fitCurrentLevel(){cancelHierarchy();hierarchyError='';if(frame())frame().view={from:0,to:navExtent()};else{fit=true;view={from:0,to:extent};}redraw();}
    function returnParent(index,inspect=false){const parent=index<0?hierarchy[0]:hierarchy[index];cancelHierarchy();hierarchy=index<0?[]:hierarchy.slice(0,index+1);hierarchyError='';if(index<0){fit=true;view={from:0,to:extent};}redraw();if(inspect&&parent){const value={kind:parent.kind,height:parent.height,txIndex:parent.txIndex,outputIndex:parent.outputIndex};onEntity?.({...value,address:coordinate(value)},{immediate:true});}}
    function ascend(){if(frame())returnParent(hierarchy.length-2,true);else fitCurrentLevel();}
    function invalidateAnchor(block,message='The selected block changed. Zoom into its current contents again.'){cancelHierarchy();for(const [key,item] of hierarchyCache)if(item.height===block)hierarchyCache.delete(key);revealCache.delete(block);if(hierarchy.some(p=>p.height===block)){hierarchy=[];view=clampView({from:block,to:block},extent);fit=false;hierarchyError=message;}if(focusedResource?.height===block)focusedResource=null;}
    function acceptResource(value,metadata,{preserveFocus=false}={}){
      if(metadata?.block_hash&&height(metadata.height)){const before=resourceAnchors.get(metadata.height);if(before&&before!==metadata.block_hash)invalidateAnchor(metadata.height);resourceAnchors.delete(metadata.height);resourceAnchors.set(metadata.height,metadata.block_hash);while(resourceAnchors.size>16)resourceAnchors.delete(resourceAnchors.keys().next().value);}
      if(value?.resolved&&!preserveFocus)focusedResource=value;
      if(metadata&&['block','transaction','output'].includes(metadata.kind)&&height(metadata.height)&&(metadata.count==null||height(metadata.count))){const checked={...metadata,count:height(metadata.count)?metadata.count:null};hierarchyCache.delete(parentKey(checked));hierarchyCache.set(parentKey(checked),checked);while(hierarchyCache.size>16)hierarchyCache.delete(hierarchyCache.keys().next().value);const active=hierarchy.find(p=>parentKey(p)===parentKey(checked));if(active&&checked.count!==null){if(checked.count===0){cancelHierarchy();hierarchy=hierarchy.slice(0,hierarchy.indexOf(active));hierarchyError='This verified parent has no children.';}else{active.count=checked.count;active.entries=checked.entries;active.view=clampView(active.view,checked.count-1);if(active.focused>=checked.count)active.focused=null;}}}
      const p=frame();if(!preserveFocus&&p&&value?.height===p.height){if(p.kind==='block'&&height(value.txIndex))p.focused=value.txIndex;else if(p.kind==='transaction'&&value.txIndex===p.txIndex&&height(value.outputIndex))p.focused=value.outputIndex;else if(p.kind==='output'&&value.txIndex===p.txIndex&&value.outputIndex===p.outputIndex&&height(value.satOffset))p.focused=value.satOffset;}
      if(value?.resolved&&!preserveFocus)transport?.acceptGlobalResource({...value,metadata});queueBitmapTargets();draw();
    }
    function focusHeight(block,immediate=true){if(!height(block))return;dimensions();if(!fit&&(block<view.from||block>view.to)){const span=view.to-view.from+1,from=Math.max(0,block-Math.floor(span/2));view=clampView({from,to:from+span-1},extent);}focusBlock(block,immediate);}
    // Setup changes the shared position without resolving or inspecting it.
    // In particular, calling onFocus here could create sparse locator records.
    function setPlayheadWithoutNavigation(block){
      if(!height(block))return false;
      cancelPendingNavigation();hierarchy=[];focusedResource=null;hoverPoint=null;
      if(bitmapTargetTimer)doc.defaultView.clearTimeout(bitmapTargetTimer);bitmapTargetTimer=null;cancelBitmapTargetRefresh();cancelBitmapTargetRequest();
      dimensions();playhead=clamp(block,0,extent);
      if(!fit&&(playhead<view.from||playhead>view.to)){const span=view.to-view.from+1,from=Math.max(0,playhead-Math.floor(span/2));view=clampView({from,to:from+span-1},extent);}
      root.dataset.playhead=String(playhead);transport?.acceptGlobalResource({kind:'block',height:playhead,address:playhead+'.bitcoin',block_hash:resourceAnchors.get(playhead)});draw();return true;
    }
    // A resolved response is evidence, not a fresh user navigation. It may
    // complete after a newer zoom began. Explicit navigation cancels that zoom
    // at intent time; passive echoes still update/recheck the block anchor.
    function syncResource(value,metadata){if(!height(value?.height))return;const preserveFocus=hierarchyBusy&&value.height===playhead;if(!preserveFocus)focusHeight(value.height,true);acceptResource(value,metadata,{preserveFocus});}
    function focusPosition(index,immediate=true){if(!height(index)||index>navExtent())return;if(hierarchyBusy)cancelHierarchy();const visible=navView();if(index<visible.from||index>visible.to){const span=visible.to-visible.from+1,from=Math.max(0,index-Math.floor(span/2));setNavView({from,to:from+span-1});}if(!frame()){focusBlock(index,immediate);return;}const p=frame();p.focused=index;playhead=p.height;root.dataset.playhead=String(playhead);const entity=childEntity(index);transport?.acceptGlobalResource({...entity,block_hash:p.block_hash||resourceAnchors.get(p.height)});doc.defaultView.clearTimeout(entityTimer);entityTimer=null;if(immediate)onEntity?.(entity,{immediate:true});else entityTimer=doc.defaultView.setTimeout(()=>{entityTimer=null;onEntity?.(entity,{immediate:false});},1000);draw();}
    function positionKey(event){if(event.defaultPrevented||event.ctrlKey||event.metaKey||event.altKey)return;if(event.currentTarget===compactScrubber&&!event.shiftKey&&['ArrowLeft','ArrowRight','Home','End'].includes(event.key))skipContext=null;if(['+','='].includes(event.key)){event.preventDefault();zoom(.25);return;}if(event.key==='-'){event.preventDefault();zoom(2);return;}if(event.key==='Enter'||event.key==='ArrowDown'){event.preventDefault();zoomIntoFocus();return;}if(['Escape','ArrowUp'].includes(event.key)){event.preventDefault();ascend();return;}if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const v=navView(),focused=frame()?(frame().focused??v.from):(playhead??v.from);if(event.shiftKey&&['ArrowLeft','ArrowRight'].includes(event.key)){skipNotch(event.key==='ArrowLeft'?-1:1);return;}focusPosition(event.key==='Home'?0:event.key==='End'?navExtent():clamp(focused+(event.key==='ArrowLeft'?-1:1),0,navExtent()),true);}
    function paintHierarchy(){const p=frame();breadcrumbs.replaceChildren();const chain=button('Chain',null,'Return to the Bitcoin chain',()=>returnParent(-1,true));chain.setAttribute('aria-current',p?'false':'page');breadcrumbs.append(chain);for(const [i,parent] of hierarchy.entries()){const label=parent.kind==='block'?'Block '+format(parent.height):parent.kind==='transaction'?'TX '+format(parent.txIndex):'Output '+format(parent.outputIndex),crumb=button(label,null,'Return to '+label,()=>returnParent(i,true));crumb.setAttribute('aria-current',i===hierarchy.length-1?'page':'false');breadcrumbs.append(crumb);}const position=p?p.focused:playhead;if(height(position)){const label=positionLabel(position),selectedCrumb=button(label,null,'Selected '+label+'. Explore selected item',()=>zoomIntoFocus());selectedCrumb.dataset.selected='true';breadcrumbs.append(selectedCrumb);}root.dataset.hierarchy=p?.kind||'chain';root.dataset.hierarchyDepth=String(hierarchy.length);hierarchyNote.textContent=hierarchyBusy?'Loading selected parent…':hierarchyError||(p?(p.kind==='output'?'Output-local sat offsets':height(p.count)?format(p.count)+' '+(p.kind==='block'?'ordered transactions':'ordered outputs'):'Child count unavailable'):'Zoom into a block to explore its contents');}
    async function descend(){
      if(hierarchyBusy||frame()?.kind==='output')return;const v=navView();if(v.from!==v.to)return;const parent=childEntity(v.from);if(!['block','transaction','output'].includes(parent.kind))return;
      cancelHierarchy();const ticket=hierarchySerial;hierarchyBusy=true;hierarchyError='';paintHierarchy();const controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null;hierarchyRequest=controller;
      try{const metadata=loadHierarchy?await loadHierarchy(parent,{signal:controller?.signal}):hierarchyCache.get(parentKey(parent));if(ticket!==hierarchySerial)return;if(!metadata||metadata.kind!==parent.kind||metadata.height!==parent.height||parent.txIndex!==undefined&&metadata.txIndex!==parent.txIndex||parent.outputIndex!==undefined&&metadata.outputIndex!==parent.outputIndex||!height(metadata.count))throw Error('Child count is unavailable. The timeline stays at its known parent.');if(metadata.count===0)throw Error('This verified parent has no children.');acceptResource(parent,metadata);if(ticket!==hierarchySerial)return;hierarchy.push({...metadata,view:{from:0,to:metadata.count-1},focused:null});playhead=parent.height;hierarchyNote.textContent='';redraw();if(!focusedResource||coordinate(focusedResource)!==coordinate(parent))onEntity?.(parent,{immediate:false});}
      catch(error){if(ticket===hierarchySerial&&error.name!=='AbortError'){hierarchyError=error.message;notify?.(error.message,true);}}
      finally{if(ticket===hierarchySerial){hierarchyBusy=false;hierarchyRequest=null;paintHierarchy();}}
    }
    function zoomIntoFocus(){const v=navView(),n=frame()?(frame().focused??Math.floor((v.from+v.to)/2)):(height(playhead)?playhead:Math.floor((v.from+v.to)/2));if(n<v.from||n>v.to)return;if(v.from===n&&v.to===n){descend();return;}setNavView({from:n,to:n});redraw();}
    function drawPositionLane(canvas,entry){const p=frame(),v=navView(),span=v.to-v.from+1,w=Math.max(1,canvas.getBoundingClientRect().width),h=canvas===compactScrubber?30:laneHeight(entry),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=doc.documentElement.dataset.theme==='dark';canvas.width=Math.round(w*dpr);canvas.height=Math.round(h*dpr);canvas.dataset.kind=p?.kind||'chain';canvas.dataset.from=String(v.from);canvas.dataset.to=String(v.to);canvas.dataset.count=String(p?.count??extent+1);canvas.setAttribute('aria-valuemin','0');canvas.setAttribute('aria-valuemax',String(navExtent()));canvas.setAttribute('aria-valuenow',String(p?(p.focused??v.from):(playhead??v.from)));canvas.setAttribute('aria-valuetext',positionLabel(p?(p.focused??v.from):(playhead??v.from)));const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=dark?'#26332f':'#e9ebe3';ctx.fillRect(0,Math.max(3,h*.15),w,h*.7);const bins=Math.min(512,Math.floor(w),span),focused=p?p.focused:playhead;for(let i=0;i<bins;i++){const first=v.from+Math.floor(i*span/bins),last=v.from+Math.floor((i+1)*span/bins)-1,x=i/bins*w,width=w/bins,active=focused!==null&&focused>=first&&focused<=last;ctx.fillStyle=active?(dark?'#80baff':'#235fa1'):dark?'#375044':'#d6ddd2';ctx.fillRect(x+1,Math.max(3,h*.15),Math.max(1,width-2),h*.7);if(width>48){ctx.fillStyle=active?(dark?'#152637':'#ffffff'):(dark?'#e8f0e8':'#233e30');ctx.font='10px ui-monospace,monospace';ctx.textAlign='center';ctx.fillText(String(first)+(last>first?'…':''),x+width/2,h/2+3,Math.max(1,width-5));}}if(canvas===compactScrubber&&focused!==null&&focused>=v.from&&focused<=v.to){const x=(focused-v.from+.5)/span*w;ctx.strokeStyle=dark?'#80baff':'#235fa1';ctx.lineWidth=2;ctx.beginPath();ctx.moveTo(x,0);ctx.lineTo(x,h);ctx.stroke();}if(entry){entry.markers.replaceChildren();entry.canvas.dataset.detail=p?.kind||'chain';entry.canvas.dataset.selection=JSON.stringify(selectedRanges(entry.d.id));}}
    function ensureRevealMarkers(){const p=frame();if(root.dataset.timelineCollapsed==='true'||p?.kind!=='block'||!entries.has('inscriptions')||revealCache.has(p.height)||revealRequest||!loadRevealMarkers)return;const ticket=++revealSerial,controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null;revealRequest=controller;Promise.resolve(loadRevealMarkers({kind:'block',height:p.height},{signal:controller?.signal})).then(result=>{if(ticket!==revealSerial||frame()?.height!==p.height)return;revealCache.set(p.height,{...result,markers:(result?.markers||[]).filter(m=>m.height===p.height&&height(m.txIndex)&&m.txIndex<p.count&&height(m.inscriptionIndex)).slice(0,1000)});while(revealCache.size>16)revealCache.delete(revealCache.keys().next().value);draw();}).catch(error=>{if(ticket===revealSerial&&error.name!=='AbortError'){revealCache.set(p.height,{markers:[],known:false,note:error.message});draw();}}).finally(()=>{if(ticket===revealSerial)revealRequest=null;});}
    function drawParentLane(e){const p=frame(),m=trackModel(e.d,snapshot),canvas=e.canvas,w=Math.max(1,canvas.getBoundingClientRect().width),h=laneHeight(e),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=doc.documentElement.dataset.theme==='dark',local=m.coverage.some(r=>r.from<=p.height&&r.to>=p.height);canvas.hidden=false;e.placeholder.hidden=true;e.markers.replaceChildren();canvas.width=Math.round(w*dpr);canvas.height=Math.round(h*dpr);canvas.dataset.detail='block-context';canvas.dataset.selection=JSON.stringify(selectedRanges(e.d.id));canvas.setAttribute('aria-label',e.d.name+' containing block '+format(p.height)+(local?' validated locally':' not stored locally'));const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=local?(dark?'#96c9ad':'#517965'):(dark?'#26332f':'#e9ebe3');ctx.fillRect(0,h*.25,w,h*.5);ctx.font='11px ui-monospace,monospace';ctx.textAlign='center';ctx.fillStyle=local?(dark?'#182d26':'#ffffff'):(dark?'#e8f0e8':'#233e30');ctx.fillText('Block '+format(p.height),w/2,h/2+4);}
    function closeRevealPicker(restore=false){if(!revealChooser)return;revealChooser.remove();revealChooser=null;const anchor=revealChooserAnchor;revealChooserAnchor=null;if(restore)(anchor?.isConnected?anchor:entries.get('inscriptions')?.markers.querySelector('[data-tx-index="'+anchor?.dataset.txIndex+'"]'))?.focus({preventScroll:true});}
    function showRevealPicker(markers,anchor){closeRevealPicker();const box=el('div',undefined,'timeline-reveal-picker');box.id='timeline-reveal-picker';box.setAttribute('role','group');box.setAttribute('aria-label','Inscriptions revealed in transaction '+markers[0].txIndex);box.append(el('strong',markers.length+' inscriptions · TX '+format(markers[0].txIndex)));const close=button('×',null,'Close inscription choices',()=>closeRevealPicker(true));close.className='timeline-reveal-close';box.append(close);const list=el('div',undefined,'timeline-reveal-choices');for(const marker of markers){const option=button(marker.address,null,'Open inscription '+marker.address,()=>{closeRevealPicker();onInscription?.(marker);});option.dataset.coordinate=marker.address;list.append(option);}box.append(list);editor.append(box);revealChooser=box;revealChooserAnchor=anchor;const rect=anchor.getBoundingClientRect(),vw=doc.documentElement.clientWidth||800,vh=doc.documentElement.clientHeight||600;box.style.maxHeight=Math.max(80,vh-32)+'px';const measured=box.getBoundingClientRect();box.style.left=clamp(rect.left-measured.width/2,8,Math.max(8,vw-measured.width-8))+'px';box.style.top=clamp(rect.top-measured.height-6,8,Math.max(8,vh-measured.height-8))+'px';list.firstElementChild?.focus();box.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();closeRevealPicker(true);}else if(['ArrowDown','ArrowUp','Home','End'].includes(event.key)){const choices=[...list.children],i=choices.indexOf(doc.activeElement),target=event.key==='Home'?0:event.key==='End'?choices.length-1:clamp(i+(event.key==='ArrowDown'?1:-1),0,choices.length-1);event.preventDefault();choices[target]?.focus();}});}
    doc.addEventListener('pointerdown',event=>{if(revealChooser&&!revealChooser.contains(event.target)&&event.target!==revealChooserAnchor)closeRevealPicker();});
    function drawRevealLane(e){const p=frame(),v=navView(),span=v.to-v.from+1,record=revealCache.get(p.height),canvas=e.canvas,w=Math.max(1,canvas.getBoundingClientRect().width),h=laneHeight(e),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=doc.documentElement.dataset.theme==='dark';canvas.width=Math.round(w*dpr);canvas.height=Math.round(h*dpr);canvas.dataset.detail='inscription-reveals';canvas.dataset.revealKnown=String(record?.known===true);canvas.dataset.reveals=JSON.stringify(record?.markers||[]);canvas.setAttribute('aria-label','Known inscription reveal positions in block '+format(p.height));e.placeholder.hidden=record?.known===true;e.placeholder.textContent=record?'Reveal coverage not established':'Reading known reveal positions…';e.markers.replaceChildren();const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=dark?'#26332f':'#e9ebe3';ctx.fillRect(0,h*.3,w,h*.4);const visible=(record?.markers||[]).filter(m=>m.txIndex>=v.from&&m.txIndex<=v.to),groups=new Map();for(const marker of visible){const group=groups.get(marker.txIndex)||[];group.push(marker);groups.set(marker.txIndex,group);}for(const [txIndex,markers]of [...groups].slice(0,128)){const x=(txIndex-v.from+.5)/span*w;ctx.fillStyle=dark?'#d9edb8':'#335c41';ctx.fillRect(x-1,h*.2,2,h*.6);const b=button('',null,markers.length===1?'Open inscription '+markers[0].address:'Choose '+markers.length+' inscriptions in transaction '+txIndex,()=>{if(markers.length===1)onInscription?.(markers[0]);else showRevealPicker(markers,b);});b.className='timeline-selection-marker single';b.style.left=((txIndex-v.from+.5)/span*100)+'%';b.dataset.txIndex=String(txIndex);b.dataset.inscriptionCount=String(markers.length);b.dataset.coordinate=markers[0].address;b.addEventListener('pointerdown',event=>event.stopPropagation());b.addEventListener('click',event=>event.stopPropagation());e.markers.append(b);}if(record?.truncated||groups.size>128){e.placeholder.hidden=false;e.placeholder.textContent='Showing bounded known reveal markers; zoom closer for detail';}}
    function dimensions(){const values=[snapshot.timeline?.tip_height,snapshot.timeline?.target_height];for(const d of snapshot.definitions||[])for(const r of trackModel(d,snapshot).coverage)values.push(r.to);for(const job of snapshot.jobs||[])if(!(snapshot.definitions||[]).find(d=>d.id===job.index)?.locked)values.push(job.to);extent=Math.max(0,...values.filter(height));view=fit?{from:0,to:extent}:clampView(view,extent);root.dataset.from=String(view.from);root.dataset.to=String(view.to);root.dataset.fit=String(fit);}
    const laneHeight=e=>Math.max(1,e.canvas.getBoundingClientRect().height||trackHeight);
    const laneAxis=()=>({block:'transactions',transaction:'outputs',output:'sats'})[frame()?.kind]||'blocks';
    function laneProjection(d){const model=trackModel(d,snapshot),p=frame(),currentView=navView();if(!p){const potential=model.potentialFrom===null||extent<model.potentialFrom?[]:intersect([{from:model.potentialFrom,to:extent}],view);return {kind:'blocks',model,view,coverage:model.coverage,potential};}if(['headers','blocks'].includes(d.id))return {kind:'containing-block',model,view:currentView,coverage:[],potential:[],local:model.coverage.some(r=>r.from<=p.height&&r.to>=p.height),height:p.height};if(d.id==='tx-locator'&&p.kind!=='output')return {kind:'positions',model,view:currentView,coverage:[],potential:[],count:p.count};if(d.id==='inscriptions'&&p.kind==='block')return {kind:'reveals',model,view:currentView,coverage:[],potential:[]};return {kind:'unsupported',model,view:currentView,coverage:[],potential:[]};}
    function syncGroupSummaries(g,children){g.children=children;const ids=new Set(children.map(d=>d.id));for(const[id,canvas]of g.summaries)if(!ids.has(id)){canvas.remove();g.summaries.delete(id);}const available=g.id==='bitmap'?5:26,gap=Math.min(1,available/Math.max(1,children.length*3)),stripe=Math.min(5,(available-gap*Math.max(0,children.length-1))/Math.max(1,children.length));g.summary.style.gap=gap+'px';for(const d of children){let canvas=g.summaries.get(d.id);if(!canvas){canvas=el('canvas',undefined,'timeline-parent-summary');canvas.dataset.index=d.id;canvas.setAttribute('role','img');g.summaries.set(d.id,canvas);}canvas.style.height=stripe+'px';g.summary.append(canvas);}g.summary.hidden=categoryOpen[g.id];}
    function drawParentSummary(canvas,d){const projection=laneProjection(d),{model:m,view:v}=projection,w=Math.max(1,canvas.getBoundingClientRect().width),h=Math.max(.25,canvas.getBoundingClientRect().height),dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=doc.documentElement.dataset.theme==='dark',span=v.to-v.from+1;canvas.width=Math.max(1,Math.round(w*dpr));canvas.height=Math.max(1,Math.round(h*dpr));canvas.dataset.kind=projection.kind;canvas.dataset.axis=laneAxis();canvas.dataset.parentKind=frame()?.kind||'chain';canvas.dataset.from=String(v.from);canvas.dataset.to=String(v.to);canvas.dataset.coverage=JSON.stringify(projection.coverage);canvas.dataset.potential=JSON.stringify(projection.potential);delete canvas.dataset.containingHeight;delete canvas.dataset.local;const context=canvas.getContext('2d');if(!context)return;context.scale(dpr,dpr);context.globalAlpha=healthy?1:.45;const ghost=dark?'#26332f':'#e9ebe3';let description=d.name+' · '+blockCount(m.total)+' saved';if(projection.kind==='blocks'){context.fillStyle=ghost;for(const range of projection.potential)context.fillRect((range.from-v.from)/span*w,0,(range.to-range.from+1)/span*w,h);if(!m.locked)for(const bin of coverageBins(projection.coverage,v,w)){context.fillStyle=bin.count===bin.total?trackColor(d.id,dark):(dark?'#dcb97c':'#86682d');context.fillRect(bin.x,0,Math.max(.8,bin.width),h);if(bin.count<bin.total){context.clearRect(bin.x,h*.4,Math.max(.8,bin.width),Math.max(.3,h*.2));}}description+='; block reveal/processing axis '+labelRange(v)+(projection.potential.length?'; pale potential is not saved coverage':'');}else if(projection.kind==='containing-block'){canvas.dataset.containingHeight=String(projection.height);canvas.dataset.local=String(projection.local);context.fillStyle=projection.local?trackColor(d.id,dark):ghost;context.fillRect(0,0,w,h);description='Containing block '+format(projection.height)+' · '+d.name+(projection.local?' saved locally':' not established locally');}else if(projection.kind==='positions'){context.fillStyle=dark?'#375044':'#d6ddd2';context.fillRect(0,0,w,h);const focused=frame()?.focused;if(height(focused)&&focused>=v.from&&focused<=v.to){context.fillStyle=dark?'#80baff':'#235fa1';context.fillRect((focused-v.from)/span*w,0,Math.max(1,w/span),h);}description=d.name+' · '+positionLabel(v.from)+' to '+positionLabel(v.to)+'; position axis, not block coverage';}else{context.fillStyle=ghost;context.fillRect(0,0,w,h);context.globalAlpha=.35;context.fillStyle=dark?'#71847a':'#a9b2a3';for(let x=0;x<w;x+=7)context.fillRect(x,0,1,h);description=d.name+' · no track projection at this '+(frame()?.kind||'unknown')+' depth';}canvas.title=description+(m.staged?'. '+m.staged.note:'');canvas.setAttribute('aria-label',canvas.title);}
    function drawHoverPlayhead(){
      if(!hoverPoint||trackArea.hidden||root.dataset.timelineCollapsed==='true'){hoverOverlay.hidden=true;return;}
      const v=navView(),raw=heightAt(hoverPoint.x),position=!frame()&&shiftHeld?Math.min(navExtent(),previewBoundary(hoverPoint.definition,snapshot,raw)):raw;
      const axis=ruler.getBoundingClientRect(),area=trackArea.getBoundingClientRect();
      if(axis.width<=0){hoverOverlay.hidden=true;return;}
      const visible=clamp(position,v.from,v.to);
      hoverOverlay.hidden=false;hoverOverlay.style.left=(axis.left-area.left)+'px';hoverOverlay.style.width=axis.width+'px';hoverLine.style.left=((visible-v.from+.5)/(v.to-v.from+1)*100)+'%';hoverLine.dataset.position=String(position);hoverLine.dataset.boundary=String(shiftHeld&&!frame());
    }
    function drawSharedPlayhead(){const p=frame(),v=navView(),position=p?p.focused:playhead;if(trackArea.hidden||root.dataset.timelineCollapsed==='true'||!height(position)||position<v.from||position>v.to){playheadOverlay.hidden=true;drawHoverPlayhead();return;}const axis=ruler.getBoundingClientRect(),area=trackArea.getBoundingClientRect();if(axis.width<=0){playheadOverlay.hidden=true;drawHoverPlayhead();return;}playheadOverlay.hidden=false;playheadOverlay.style.left=(axis.left-area.left)+'px';playheadOverlay.style.width=axis.width+'px';playheadLine.style.left=((position-v.from+.5)/(v.to-v.from+1)*100)+'%';playheadLine.dataset.position=String(position);playheadLine.dataset.axis=laneAxis();playheadLine.dataset.parentKind=p?.kind||'chain';playheadLine.dataset.from=String(v.from);playheadLine.dataset.to=String(v.to);drawHoverPlayhead();}

    function makeGroup(id){
      const row=el('div',undefined,'timeline-group');row.dataset.group=id;
      const heading=el('div',undefined,'timeline-group-heading'),name=el('strong',groupName(id)),toggle=button('›','timeline-group-'+id,null,()=>{categoryOpen[id]=!categoryOpen[id];save();render();});toggle.className='timeline-group-toggle';
      let title;if(id==='bitmap'){title=button('',null,'Open Bitmap overview',()=>{skipContext=null;selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();transport?.paint();doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:bitmap-overview'));});}else title=el('div');title.className='timeline-group-name';title.append(name);const actions=el('div',undefined,'timeline-group-actions');
      if(window.GatewayIndexHelp)actions.append(window.GatewayIndexHelp.controls({document:doc,id:'group:'+id}));heading.append(toggle,title,actions);heading.prepend(reorderHandle('group:'+id,groupName(id)));reorderTarget(row,'group:'+id);
      const bands=el('div',undefined,'timeline-group-bands');bands.id='timeline-group-bands-'+id;const summary=el('div',undefined,'timeline-group-summary');bands.append(summary);const minis=el('div',undefined,'timeline-child-minis');minis.id='timeline-category-'+id;minis.setAttribute('aria-label',groupName(id)+' tracks');toggle.setAttribute('aria-controls',minis.id);row.append(heading,bands,minis);const group={id,row,toggle,name,bands,minis,summary,summaries:new Map(),children:[]};
      if(id==='bitmap'){const canvas=el('canvas',undefined,'timeline-bitmap-target-band');canvas.setAttribute('role','img');bands.append(canvas);group.targetCanvas=canvas;}bands.addEventListener('click',event=>{if(suppressClick||spaceHeld)return;const d=hoverDefinition(event.target,event.clientY),block=heightAt(event.clientX);focusPosition(!frame()&&event.shiftKey?Math.min(navExtent(),previewBoundary(d,snapshot,block)):block,true);});groups.set(id,group);return group;
    }
    function renderGroups(defs){
      const activeGroups=new Set(defs.map(d=>groupOf(d.id)).filter(Boolean));for(const[id,g]of groups)if(!activeGroups.has(id)){for(const row of [...g.minis.children])tracks.append(row);g.row.remove();groups.delete(id);}
      const emitted=new Set(),rows=[];
      for(const d of defs){const id=groupOf(d.id),e=entries.get(d.id);e.row.hidden=false;e.row.classList.toggle('timeline-child-mini',!!id);e.row.classList.toggle('timeline-root-track',!id);e.head.setAttribute('aria-label','Select '+d.name);e.name.textContent=id?miniName(d):trackName(d);e.name.title=d.name;if(id){e.row.dataset.group=id;const g=groups.get(id)||makeGroup(id);if(!emitted.has(id)){emitted.add(id);rows.push(g.row);const children=defs.filter(child=>groupOf(child.id)===id);syncGroupSummaries(g,children);g.row.dataset.open=String(categoryOpen[id]);g.toggle.setAttribute('aria-expanded',String(categoryOpen[id]));g.toggle.setAttribute('aria-label',(categoryOpen[id]?'Collapse ':'Open ')+groupName(id)+' tracks');for(const [i,child]of children.entries()){const row=entries.get(child.id).row;if(g.minis.children[i]!==row)g.minis.insertBefore(row,g.minis.children[i]||null);}g.minis.hidden=!categoryOpen[id];}}else{delete e.row.dataset.group;rows.push(e.row);}}
      addRow.hidden=false;rows.forEach((row,i)=>{if(tracks.children[i]!==row)tracks.insertBefore(row,tracks.children[i]||null);});queueBitmapTargets();
    }
    let bitmapTargetTimer=null,bitmapTargetRefreshTimer=null,bitmapTargetSerial=0,bitmapTargetPending='',bitmapTargetValue=null,bitmapTargetValueScope='',bitmapTargetKey='',bitmapTargetObserved=0,bitmapTargetErrorKey='',bitmapTargetRetryAt=0,bitmapTargetController=null,bitmapTargetPendingScope='',bitmapTargetStatus='unknown',bitmapTargetNote='',bitmapTargetChainEpoch=0;const bitmapTargetCache=new Map(),bitmapTargetRequestStarts=new Map();
    function bitmapTargetQuery(){const g=groups.get('bitmap');if(doc.hidden||!g||trackArea.hidden||root.dataset.timelineCollapsed==='true')return null;const rect=g.bands.getBoundingClientRect(),viewport=trackViewport.getBoundingClientRect();if(rect.width<1||rect.bottom<viewport.top||rect.top>viewport.bottom)return null;const p=frame();if(p)return null;const v=navView(),query={axis:p?'transactions':'blocks',from:v.from,to:v.to,pixels:Math.min(1024,Math.max(1,Math.round(rect.width)))};if(p)query.district=p.height;return query;}
    function queueBitmapTargets(){if(bitmapTargetTimer)doc.defaultView.clearTimeout(bitmapTargetTimer);bitmapTargetTimer=doc.defaultView.setTimeout(readBitmapTargets,140);}
    function bitmapTargetContext(query){
      if(!query)return null;const ids=query.axis==='blocks'?['bitmap-districts-standard-v1']:['bitmap-districts-standard-v1','bitmap-parcels-standard-v1-replay-v4'],definitions=(snapshot.definitions||[]).filter(d=>ids.includes(d.id)).sort((a,b)=>a.id.localeCompare(b.id)),instances=(snapshot.instances||[]).filter(i=>ids.includes(i.definition)).sort((a,b)=>a.definition.localeCompare(b.definition)),run=(snapshot.run?.run?.consumers||[]).filter(c=>ids.includes(c.index)&&c.commitment).sort((a,b)=>a.index.localeCompare(b.index));
      const unsafe=instances.some(i=>/stale_reorg|anchor_unavailable|unavailable/.test(i.verification||'')),scope=JSON.stringify({query,profiles:definitions.map(d=>[d.id,d.profile_hash,d.network]),instanceProfiles:instances.map(i=>[i.definition,i.profile_hash]),providers:(snapshot.providers||[]).filter(p=>p.id==='headers'&&p.queryable).map(p=>p.provider).sort(),epoch:bitmapTargetChainEpoch,parent:query.axis==='transactions'?frame()?.block_hash:null});
      const primary=ids.at(-1),head=run.find(c=>c.index===primary)||instances.find(i=>i.definition===primary)?.checkpoint,profile=definitions.find(d=>d.id===primary)?.profile_hash;
      return{scope,unsafe,primary,head:head?{...head}:null,profile,key:scope+JSON.stringify({tip:[snapshot.timeline?.tip_height,snapshot.timeline?.tip_hash],instances:instances.map(i=>[i.definition,i.checkpoint,i.verification]),run:run.map(c=>[c.index,c.commitment,c.height,c.block_hash])})};
    }
    function validBitmapTargetResponse(value,query,context){
      if(value.axis!==query.axis||value.from!==query.from||value.to!==query.to||value.pixels!==query.pixels||query.axis==='transactions'&&value.district!==query.district||value.instance!==context.primary||!Array.isArray(value.bins))return false;
      if(!['ready','partial'].includes(value.state))return true;
      if(value.bins.length>query.pixels||value.bins.some(bin=>![bin.from,bin.to,bin.targets,bin.winners,bin.unknown].every(height)||bin.from<query.from||bin.to>query.to||bin.to<bin.from||bin.targets!==bin.to-bin.from+1||bin.winners>bin.targets||bin.unknown!==bin.targets-bin.winners))return false;
      const digest=value=>typeof value==='string'&&/^[0-9a-f]{64}$/i.test(value),saved=value.snapshot,chain=value.chain;
      if(!saved||!height(saved.height)||!digest(saved.block_hash)||!digest(saved.commitment)||!digest(saved.profile_hash)||!digest(value.cache_key)||!chain||!['bitcoin_core','bod_headers'].includes(chain.source)||!height(chain.height)||chain.height<saved.height||!digest(chain.hash))return false;
      if(context.profile&&saved.profile_hash!==context.profile||query.snapshot&&saved.commitment!==query.snapshot||height(context.head?.height)&&saved.height<context.head.height||saved.height===context.head?.height&&(context.head.block_hash&&saved.block_hash!==context.head.block_hash||context.head.commitment&&saved.commitment!==context.head.commitment))return false;
      if(chain.height===saved.height&&chain.hash!==saved.block_hash)return false;
      if(chain.source==='bod_headers'&&chain.height===snapshot.timeline?.tip_height&&snapshot.timeline?.tip_hash&&chain.hash!==snapshot.timeline.tip_hash)return false;
      return true;
    }
    function cancelBitmapTargetRequest(){bitmapTargetSerial++;bitmapTargetController?.abort();bitmapTargetController=null;bitmapTargetPending='';bitmapTargetPendingScope='';}
    function cancelBitmapTargetRefresh(){if(bitmapTargetRefreshTimer)doc.defaultView.clearTimeout(bitmapTargetRefreshTimer);bitmapTargetRefreshTimer=null;}
    doc.addEventListener('visibilitychange',()=>{if(doc.hidden){if(bitmapTargetTimer)doc.defaultView.clearTimeout(bitmapTargetTimer);bitmapTargetTimer=null;cancelBitmapTargetRefresh();cancelBitmapTargetRequest();bitmapTargetKey='';}else queueBitmapTargets();});
    async function readBitmapTargets(){
      bitmapTargetTimer=null;cancelBitmapTargetRefresh();const query=bitmapTargetQuery(),context=bitmapTargetContext(query);
      if(!context||context.unsafe){cancelBitmapTargetRequest();bitmapTargetValue=null;bitmapTargetValueScope='';bitmapTargetKey='';bitmapTargetStatus=context?.unsafe?'stale':'unknown';bitmapTargetNote=context?.unsafe?'Saved target evidence needs chain revalidation.':'';drawGroups();return;}
      const {key,scope}=context,now=Date.now(),cached=bitmapTargetCache.get(key),requestQuery={...query};
      if(bitmapTargetPending&&bitmapTargetPendingScope===scope||bitmapTargetKey===key&&now-bitmapTargetObserved<5000)return;
      if(key===bitmapTargetErrorKey&&now<bitmapTargetRetryAt)return;
      cancelBitmapTargetRequest();
      if(cached&&now-cached.observed<5000){bitmapTargetKey=key;bitmapTargetValue=cached.value;bitmapTargetValueScope=scope;bitmapTargetObserved=cached.observed;bitmapTargetStatus='current';bitmapTargetNote='';drawGroups();return;}
      if(bitmapTargetValueScope!==scope){bitmapTargetValue=cached?.value||null;bitmapTargetValueScope=bitmapTargetValue?scope:'';}
      // A new committed head may arrive every progress poll. Keep its pinned
      // predecessor visible while coalescing this same view into one read/5s.
      const wait=5000-(now-(bitmapTargetRequestStarts.get(scope)??-Infinity));
      if(wait>0){bitmapTargetStatus='updating';bitmapTargetNote='Waiting to refresh the saved target snapshot.';bitmapTargetRefreshTimer=doc.defaultView.setTimeout(readBitmapTargets,wait);drawGroups();return;}
      bitmapTargetKey=key;const ticket=bitmapTargetSerial;bitmapTargetRequestStarts.delete(scope);bitmapTargetRequestStarts.set(scope,now);while(bitmapTargetRequestStarts.size>16)bitmapTargetRequestStarts.delete(bitmapTargetRequestStarts.keys().next().value);
      bitmapTargetStatus='updating';bitmapTargetNote='Revalidating the saved target snapshot.';bitmapTargetPending=key;bitmapTargetPendingScope=scope;const controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null;bitmapTargetController=controller;drawGroups();
      const current=()=>{const latest=bitmapTargetContext(bitmapTargetQuery());return ticket===bitmapTargetSerial&&key===bitmapTargetKey&&latest?.scope===scope&&!latest.unsafe;};
      try{
        const response=await doc.defaultView.fetch('/api/v1/bitmap/target-coverage?'+new URLSearchParams(requestQuery),{cache:'no-store',signal:controller?.signal});if(!response.ok)throw Error('Target mapping unavailable');
        const value=await response.json();if(!current())return;
        if(!validBitmapTargetResponse(value,requestQuery,context))throw Error('Target mapping response does not match the requested snapshot and view');
        bitmapTargetObserved=Date.now();bitmapTargetNote=value.note||'';
        if(['ready','partial'].includes(value.state)){bitmapTargetValue=value;bitmapTargetValueScope=scope;bitmapTargetStatus='current';bitmapTargetErrorKey='';bitmapTargetCache.set(key,{value,observed:bitmapTargetObserved});while(bitmapTargetCache.size>16)bitmapTargetCache.delete(bitmapTargetCache.keys().next().value);}
        else{bitmapTargetValue=null;bitmapTargetValueScope='';bitmapTargetStatus=value.state||'unknown';bitmapTargetCache.delete(key);bitmapTargetErrorKey=key;bitmapTargetRetryAt=bitmapTargetObserved+5000;}
      }catch(error){if(current()&&error.name!=='AbortError'){bitmapTargetStatus=bitmapTargetValue?'stale':'unavailable';bitmapTargetNote=error.message;bitmapTargetCache.delete(key);bitmapTargetErrorKey=key;bitmapTargetRetryAt=Date.now()+5000;}}
      finally{if(ticket===bitmapTargetSerial){bitmapTargetController=null;bitmapTargetPending='';bitmapTargetPendingScope='';drawGroups();const latest=bitmapTargetContext(bitmapTargetQuery());if(latest&&!latest.unsafe&&latest.scope===scope&&latest.key!==key)queueBitmapTargets();}}
    }
    function drawBitmapTargets(g){
      const canvas=g.targetCanvas;if(!canvas)return;
      const p=frame(),axis=!p?'blocks':null,v=navView(),context=bitmapTargetContext(bitmapTargetQuery()),value=bitmapTargetValue;
      const matching=context&&!context.unsafe&&bitmapTargetValueScope===context.scope&&axis&&value?.axis===axis&&value.from===v.from&&value.to===v.to&&(!p||value.district===p.height);
      const known=matching?value.bins.reduce((sum,b)=>sum+(height(b.winners)?b.winners:0),0):null;
      const updating=!!context&&(bitmapTargetStatus==='updating'&&bitmapTargetKey===context.key||matching&&bitmapTargetKey!==context.key),stale=matching&&bitmapTargetStatus==='stale';
      const exact=matching&&value.query_complete===true&&!value.truncated&&!updating&&!stale,pinnedTotal=matching&&value.total_winners_known===true&&height(value.total_winners)?value.total_winners:null,total=updating||stale?null:pinnedTotal;
      canvas.hidden=!!p;const note='District targets';
      const visible=known===null?'mapping unknown':(updating||stale?'previous view: ':'view: ')+(exact?'':'at least ')+format(known);
      const totalText=pinnedTotal!==null?' · '+format(pinnedTotal)+' global total at '+(updating||stale?'previous ':'')+'snapshot'+(height(value.snapshot?.height)?' block '+format(value.snapshot.height):''):'';
      const summary=note+totalText+' · '+visible+(updating?' · updating':stale?' · stale':''),state=matching?(updating?'updating':stale?'stale':value.state):context?.unsafe?'stale':axis&&context?.key===bitmapTargetKey?bitmapTargetStatus:'unknown';
      canvas.dataset.axis=axis||'unavailable';canvas.dataset.state=state;canvas.dataset.knownWinners=known===null?'unknown':String(known);canvas.dataset.visibleWinners=canvas.dataset.knownWinners;canvas.dataset.visibleExact=String(!!exact);canvas.dataset.totalWinners=total===null?'unknown':String(total);canvas.dataset.totalWinnersKnown=String(total!==null);canvas.dataset.snapshotWinners=pinnedTotal===null?'unknown':String(pinnedTotal);canvas.dataset.bins=JSON.stringify(matching?value.bins:[]);
      canvas.title=summary+'. View counts describe validated visible samples, not the global total. Unmarked targets remain unknown. '+(matching?bitmapTargetNote:'Mapping not established for this view.');canvas.setAttribute('aria-label',canvas.title);
      let label=g.bands.querySelector('.timeline-bitmap-target-note');if(!label){label=el('span',undefined,'timeline-bitmap-target-note');g.bands.append(label);}label.textContent=summary;
      const w=Math.max(1,canvas.getBoundingClientRect().width),h=20,dpr=Math.min(2,doc.defaultView.devicePixelRatio||1),dark=doc.documentElement.dataset.theme==='dark';canvas.width=Math.round(w*dpr);canvas.height=h*dpr;const ctx=canvas.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);ctx.fillStyle=dark?'#26332f':'#e9ebe3';ctx.fillRect(0,2,w,16);ctx.strokeStyle=dark?'#52665b':'#c2cabc';ctx.lineWidth=1;for(let x=-16;x<w;x+=10){ctx.beginPath();ctx.moveTo(x,18);ctx.lineTo(x+16,2);ctx.stroke();}
      if(matching){ctx.globalAlpha=(updating||stale)?0.55:1;const span=v.to-v.from+1;for(const bin of value.bins){if(!height(bin.winners)||bin.winners===0||!height(bin.from)||!height(bin.to)||bin.from>v.to||bin.to<v.from)continue;const x=(Math.max(v.from,bin.from)-v.from)/span*w,end=(Math.min(v.to,bin.to)+1-v.from)/span*w;ctx.fillStyle=dark?'#96c9ad':'#517965';const partial=!height(bin.unknown)||bin.unknown>0;ctx.fillRect(x,partial?8:4,Math.max(1,end-x),partial?4:12);}}
    }
    function drawGroups(){for(const g of groups.values()){g.summary.hidden=categoryOpen[g.id];if(!categoryOpen[g.id])for(const d of g.children)drawParentSummary(g.summaries.get(d.id),d);if(g.id==='bitmap')drawBitmapTargets(g);}}
    function drawBitmapComparison(){}
    function paintTrackSelection(){for(const[id,e]of entries){e.row.dataset.trackSelected=String(selectedTracks.has(id));e.head.setAttribute('aria-pressed',String(selectedTracks.has(id)));}root.dataset.selectedTrackCount=String(selectedTracks.size);}
    function selectTrackLabel(id,event){presentation?.clearSelection();const parent=reorderParent(id),anchor=trackSelectionAnchor;let ids=[id];if(event?.shiftKey&&anchor&&reorderParent(anchor)===parent){const siblings=ordered().filter(d=>reorderParent(d.id)===parent).map(d=>d.id),a=siblings.indexOf(anchor),b=siblings.indexOf(id);if(a>=0&&b>=0)ids=siblings.slice(Math.min(a,b),Math.max(a,b)+1);}else trackSelectionAnchor=id;selectedTracks.clear();for(const value of ids)selectedTracks.add(value);selectingLabels=true;try{select(id,definitionFor(id)?.buildable?'build':'providers');}finally{selectingLabels=false;}if(selectedTracks.size>1)skipContext=null;paintTrackSelection();}
    function requestSelectedDeletion(){const ids=[...new Set([...selectedTracks].map(id=>definitionFor(id)?.owner||id))];if(!ids.length)return false;doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:timeline-delete-selection',{detail:{indices:ids}}));return true;}
    doc.addEventListener('keydown',event=>{if(event.defaultPrevented||event.isComposing||event.repeat||event.ctrlKey||event.metaKey||event.altKey)return;const target=event.target;if(!root.contains(target)||target.closest?.('.index-help-trigger,.index-help-popover,input,textarea,select,[contenteditable]:not([contenteditable="false"]),dialog,[role="dialog"],[role="menu"]')||[...doc.querySelectorAll('dialog[open],.timeline-help[open],[role="menu"],[role="dialog"]')].some(node=>!node.hidden&&node.getClientRects().length))return;if(event.key==='Delete'&&requestSelectedDeletion()){event.preventDefault();event.stopImmediatePropagation();}else if(event.key==='Escape'&&selectedTracks.size>1){selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}},true);
    function makeTrack(d) {
      const row=el('div',undefined,'timeline-track');row.dataset.index=d.id;row.id='timeline-track-'+d.id;
      const head=button('',null,null,event=>selectTrackLabel(d.id,event));head.className='timeline-track-select';
      const name=el('strong',d.name),state=el('span'),detail=el('span');head.append(name);
      const remove=button('×',null,'Built-in tracks remain visible',()=>{});remove.className='timeline-track-remove';remove.dataset.index=d.id;remove.hidden=true;
      const heading=el('div',undefined,'timeline-track-heading'),actions=el('div',undefined,'timeline-track-actions');heading.append(head,remove,actions);if(window.GatewayIndexHelp)actions.append(window.GatewayIndexHelp.controls({document:doc,id:d.id,definition:()=>entries.get(d.id)?.d||d}));
      heading.prepend(reorderHandle(d.id,d.name));reorderTarget(row,d.id);
      let disclosure;
      const trackBody=el('div',undefined,'timeline-track-body'),canvas=el('canvas',undefined,'timeline-lane');canvas.dataset.index=d.id;canvas.tabIndex=0;canvas.setAttribute('role','button');canvas.setAttribute('aria-describedby','timeline-instructions');
      const placeholder=el('span','','timeline-track-placeholder'),markers=el('div',undefined,'timeline-selection-markers');trackBody.append(canvas,markers,placeholder);row.append(heading,trackBody);tracks.append(row);
      const comparisonMarkers=el('div',undefined,'timeline-bitmap-divergences');trackBody.append(comparisonMarkers);const e={row,head,remove,name,state,detail,canvas,markers,placeholder,comparisonMarkers,disclosure,actions,d};entries.set(d.id,e);
      canvas.addEventListener('click',event=>hit(e,event));
      canvas.addEventListener('dblclick',()=>{if(frame()){zoomIntoFocus();return;}if(selection?.id===d.id){if(view.to-view.from<64&&height(playhead))zoomIntoFocus();else focusSelection();}});
      canvas.addEventListener('keydown',positionKey);
      canvas.addEventListener('pointermove',event=>{if(!drag&&!pinch&&!spaceHeld)showTooltip(e,event);});canvas.addEventListener('pointerleave',()=>{tooltip.hidden=true;});canvas.addEventListener('blur',()=>{tooltip.hidden=true;});
      return e;
    }
    function projectHit(e,event) {
      const rect=e.canvas.getBoundingClientRect(),width=Math.max(1,rect.width),span=view.to-view.from+1,px=Math.max(0,Math.min(width-.001,event.clientX-rect.left));
      const h=Math.min(view.to,view.from+Math.floor(px/width*span)),m=trackModel(e.d,snapshot);
      if(span<=64)return {id:e.d.id,kind:'block',from:h,to:h};
      const binSize=Math.max(1,Math.ceil(span/width)),start=Math.max(view.from,h-binSize+1),end=Math.min(view.to,h+binSize-1);
      const nearby=m.coverage.filter(r=>r.from<=end&&r.to>=start);
      if(nearby.length===1&&nearby[0].from<=h&&nearby[0].to>=h)return {id:e.d.id,kind:'range',...nearby[0]};
      if(nearby.length)return {id:e.d.id,kind:'range',from:start,to:end};
      const gap=subtractRanges([{from:0,to:extent}],m.coverage).find(r=>r.from<=h&&r.to>=h);
      return {id:e.d.id,kind:'range',...(gap||{from:h,to:h})};
    }
    function heightAt(clientX){const rect=ruler.getBoundingClientRect(),v=navView(),span=v.to-v.from+1;return Math.min(v.to,v.from+Math.floor(clamp((clientX-rect.left)/Math.max(1,rect.width),0,1)*span));}
    function selectedRanges(id=selected){return transport?transport.getGlobalRanges():[];}
    function prepareRange(r){if(['utxo-state','address-state','txio-sat-ranges'].includes(selected))return;advanced.open=true;buildRange?.(definitionFor(selected)?.owner||selected,r.from,r.to);}
    function focusBlock(block,immediate=true){if(!height(block))return;if(hierarchyBusy)cancelHierarchy();if(frame()&&frame().height!==block){cancelHierarchy();hierarchy=[];}if(!selected){const d=ordered()[0];if(d)select(d.id,'providers');}playhead=clamp(block,0,extent);root.dataset.playhead=String(playhead);transport?.acceptGlobalResource({kind:'block',height:playhead,address:playhead+'.bitcoin',block_hash:resourceAnchors.get(playhead)});if(selected&&!['utxo-state','address-state','txio-sat-ranges'].includes(selected)&&healthy&&!current()?.locked)onFocus?.({index:definitionFor(selected)?.owner||selected,height:playhead,immediate});draw();}
    function removeTrack(){return false;}
    function hit(e,event){if(suppressClick||spaceHeld)return;if(trackModel(e.d,snapshot).locked){select(e.d.id,'catalog');const block=heightAt(event.clientX);focusPosition(!frame()&&event.shiftKey?Math.min(extent,previewBoundary(e.d,snapshot,block)):block,true);return;}if(frame()){if(e.d.id!==selected)select(e.d.id,'providers');if(['headers','blocks'].includes(e.d.id)){focusBlock(frame().height,true);return;}if(e.d.id==='inscriptions'&&frame().kind==='block'){const markers=revealCache.get(frame().height)?.markers.filter(m=>m.txIndex===heightAt(event.clientX))||[];if(markers.length===1)onInscription?.(markers[0]);else if(markers.length>1)showRevealPicker(markers,e.markers.querySelector('[data-tx-index="'+markers[0].txIndex+'"]')||e.canvas);}else focusPosition(heightAt(event.clientX),true);return;}const block=heightAt(event.clientX);if(e.d.id!==selected)select(e.d.id,e.d.buildable?'build':'providers');focusBlock(event.shiftKey?Math.min(extent,previewBoundary(e.d,snapshot,block)):block,true);}
    function activateLane(e){if(!e)return;if(view.to-view.from<64){const n=Math.floor((view.from+view.to)/2);choose({id:e.d.id,kind:'block',from:n,to:n});focusBlock(n,true);}else select(e.d.id,e.d.buildable?'build':'providers');}
    function chooseSet(id,ranges,anchor){if(!id)return;const rs=normalizeRanges(ranges);if(transport){if(rs.length>1){notify?.('Use one shared In/Out interval; separate track ranges are reserved for a future update.',true);return;}if(rs.length)transport.setGlobalRange(rs[0].from,rs[0].to);return;}indexSelections.set(id,{ranges:rs,anchor:height(anchor)?anchor:null});}
    function choose(value){if(!value.id)return;chooseSet(value.id,[{from:value.from,to:value.to}],value.from);}
    function showTooltip(e,event){if(frame()){tooltip.hidden=true;return;}const s=projectHit(e,event),m=trackModel(e.d,snapshot),present=count(intersect(m.coverage,s));tooltip.textContent=m.locked?'Locked · '+(e.d.lock_reason||'Available in a later release'):s.kind==='block'?'Block '+format(s.from)+' · '+(present?'available locally':m.complete?'not stored locally':'not established locally'):'Blocks '+labelRange(s)+' · '+format(present)+' available';const rect=editor.getBoundingClientRect();tooltip.style.left=Math.max(8,Math.min(rect.width-280,event.clientX-rect.left+12))+'px';tooltip.style.top=Math.max(8,event.clientY-rect.top-42)+'px';tooltip.hidden=false;}
    const intersect=(ranges,r)=>ranges.filter(x=>x.from<=r.to&&x.to>=r.from).map(x=>({from:Math.max(r.from,x.from),to:Math.min(r.to,x.to)}));
    function zoom(factor,anchor=.5){dimensions();const v=navView(),span=v.to-v.from+1,total=navExtent()+1;if(span===1&&factor<1){descend();return;}if(frame()&&factor>1&&span===total){returnParent(hierarchy.length-2);redraw();return;}const target=Math.max(1,Math.min(total,Math.round(span*factor))),center=v.from+span*anchor;setNavView({from:Math.max(0,Math.round(center-target*anchor)),to:Math.max(0,Math.round(center-target*anchor))+target-1});redraw();}
    function getSkipState(direction){
      const d=definitionFor(skipContext),bounds=indexBounds(d,snapshot),block=frame()?.height??playhead??view.from;
      if(!bounds||!height(block))return null;
      let edge=direction>0&&height(bounds.from)&&bounds.from>0&&block<bounds.from?'start':direction<0&&height(bounds.to)&&block>bounds.to?'end':null;
      let target=edge==='start'?bounds.from:edge==='end'?bounds.to:null;
      if(!edge&&!frame()){
        const stops=[...(height(bounds.from)?[bounds.from]:[]),...(height(bounds.to)?[bounds.to]:[]),...bounds.ranges.flatMap(r=>[r.from,r.to])].filter(n=>direction>0?n>block:n<block);
        const nearest=direction>0?Math.min(...stops):Math.max(...stops),notch=rulerNotch(view,ruler.clientWidth||800,block,direction,extent,false);
        if(height(nearest)&&(direction>0?nearest<=notch:nearest>=notch)){target=nearest;edge=nearest===bounds.from?'start':nearest===bounds.to?'end':bounds.ranges.some(r=>r.from===nearest)?'range start':'range end';}
      }
      if(!edge)return null;
      const tip=snapshot.timeline?.tip_height,reason=!healthy?'Index status is unavailable.':snapshot.timeline?.tip_known===false||!height(tip)?'Selected-chain tip authority is unavailable.':target>tip?'The index '+edge+' is beyond the selected-chain tip.':'';
      const titleEdge=edge.startsWith('range ')?'indexed '+edge:'index '+edge;
      return {edge,height:target,disabled:!!reason,label:'Go to '+titleEdge+' at block '+format(target),title:'Go to '+titleEdge+': '+d.name+', block '+format(target)+' ('+bounds.source+'). Shift + '+(direction>0?'Right':'Left')+'. Navigation starts no indexing.'+(reason?' '+reason:'')};
    }
    function skipNotch(direction){
      const boundary=getSkipState(direction);
      if(boundary){if(boundary.disabled){notify?.(boundary.title,true);return;}cancelHierarchy();hierarchy=[];hierarchyError='';dimensions();const block=boundary.height;if(!fit&&(block<view.from||block>view.to)){const span=view.to-view.from+1,from=Math.max(0,block-Math.floor(span/2));view=clampView({from,to:from+span-1},extent);}playhead=block;root.dataset.playhead=String(block);const value={kind:'block',height:block,address:block+'.bitcoin',block_hash:resourceAnchors.get(block)};transport?.acceptGlobalResource(value);draw();onEntity?.(value,{immediate:true});return;}
      if(!healthy||frame()&&!height(frame().count))return;const v=navView(),focused=frame()?(frame().focused??v.from):(playhead??v.from);focusPosition(rulerNotch(v,ruler.clientWidth||800,focused,direction,navExtent(),!!frame()),true);
    }
    function createHandleRange(){if(!healthy||frame()&&!height(frame().count))return null;const v=navView(),span=v.to-v.from;if(span<1)return null;const first=v.from+Math.floor(span*.2),last=v.from+Math.ceil(span*.8);return {in:{...childEntity(first),block_hash:frame()?.block_hash||resourceAnchors.get(first)},out:{...childEntity(last),block_hash:frame()?.block_hash||resourceAnchors.get(last)}};}
    function pan(fraction){const v=navView(),span=v.to-v.from+1,from=Math.max(0,v.from+Math.round(span*fraction));setNavView({from,to:from+span-1});redraw();}
    const clamp=(n,min,max)=>Math.max(min,Math.min(max,n));
    function pointerAnchor(x){const rect=ruler.getBoundingClientRect();return clamp((x-rect.left)/Math.max(1,rect.width),0,1);}
    function captureTrackAnchor(fraction){const viewport=trackViewport.getBoundingClientRect(),y=viewport.top+trackViewport.clientHeight*fraction,nodes=[...groups.values()].map(g=>g.row.querySelector('.timeline-group-heading')).concat([...entries.values()].map(e=>e.row)),visible=nodes.map(node=>({node,rect:node.getBoundingClientRect()})).filter(item=>item.rect.height>0&&item.rect.width>0);const match=visible.find(item=>y>=item.rect.top&&y<=item.rect.bottom)||visible.reduce((best,item)=>!best||Math.abs(item.rect.top-y)<Math.abs(best.rect.top-y)?item:best,null);return match?{node:match.node,fraction:clamp((y-match.rect.top)/match.rect.height,0,1),viewportFraction:fraction}:null;}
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
    trackViewport.addEventListener('scroll',()=>{tooltip.hidden=true;updateScrollbars();queueBitmapTargets();if(!picker.hidden)positionPicker();},{passive:true});
    function hideDragClick(){suppressClick=true;}
    // A fresh pointer press is a new intention, even immediately after a pinch.
    // Suppress only the compatibility click emitted by the preceding release.
    doc.addEventListener('pointerdown',()=>{if(!drag&&!pinch)suppressClick=false;},{capture:true});
    function upperScroller(){return [...inspector.querySelectorAll('.timeline-explorer-panel,.timeline-inscription-panel,.timeline-inspector-panel')].find(n=>!n.hidden)||inspector;}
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
    function hoverDefinition(target,y){
      const row=target.closest?.('.timeline-track');if(row)return entries.get(row.dataset.index)?.d||null;
      const group=groups.get(target.closest?.('.timeline-group')?.dataset.group);if(!group)return null;
      const visible=[...group.summaries].map(([id,node])=>({id,rect:node.getBoundingClientRect()})).filter(value=>value.rect.height>0);
      const nearest=visible.sort((a,b)=>Math.abs((a.rect.top+a.rect.bottom)/2-y)-Math.abs((b.rect.top+b.rect.bottom)/2-y))[0];
      return group.children.find(d=>d.id===nearest?.id)||null;
    }
    trackArea.addEventListener('pointermove',event=>{
      if(event.pointerType==='touch'||drag||pinch||spaceHeld||nativeControl(event.target)||!event.target.closest?.('.timeline-track-body,.timeline-group-bands')){hoverPoint=null;drawHoverPlayhead();return;}
      hoverPoint={x:event.clientX,definition:hoverDefinition(event.target,event.clientY)};shiftHeld=event.shiftKey;drawHoverPlayhead();
    });
    trackArea.addEventListener('pointerleave',()=>{hoverPoint=null;drawHoverPlayhead();});
    doc.addEventListener('keydown',event=>{
      if(event.key==='Shift'){shiftHeld=true;drawHoverPlayhead();}
      if(event.key==='Escape'){if(!picker.hidden){event.preventDefault();picker.hidden=true;addButton.setAttribute('aria-expanded','false');addButton.focus({preventScroll:true});}spaceHeld=false;spaceDragged=true;endDrag();pinch=null;pointers.clear();delete root.dataset.hand;return;}
      if(event.code!=='Space'||nativeControl(event.target)&&event.target!==ruler&&event.target!==compactScrubber||!(editor.contains(event.target)||hovering&&(event.target===doc.body||event.target===doc.documentElement)))return;event.preventDefault();if(!event.repeat){spaceHeld=true;spaceDragged=false;root.dataset.hand='true';tooltip.hidden=true;}
    });
    doc.addEventListener('keyup',event=>{if(event.key==='Shift'){shiftHeld=false;drawHoverPlayhead();}if(event.code!=='Space'||!spaceHeld)return;event.preventDefault();const use=!spaceDragged&&!drag?.moved;spaceHeld=false;endDrag();delete root.dataset.hand;if(use&&event.target?.matches('.timeline-lane'))activateLane(entries.get(event.target.dataset.index));});
    doc.defaultView.addEventListener('blur',()=>{hoverPoint=null;shiftHeld=false;drawHoverPlayhead();spaceHeld=false;spaceDragged=true;endDrag();pinch=null;pointers.clear();delete root.dataset.hand;});
    editor.addEventListener('click',event=>{if(suppressClick){event.preventDefault();event.stopImmediatePropagation();suppressClick=false;}},{capture:true});
    function panePointerDown(event){
      if(picker.contains(event.target))return;
      const isRuler=ruler.contains(event.target),isCompact=compactScrubber===event.target;if(isCompact||isRuler){skipContext=null;selectedTracks.clear();trackSelectionAnchor=null;paintTrackSelection();}
      if(nativeControl(event.target)&&!isRuler&&!isCompact)return;
      if(isRuler&&!spaceHeld&&event.pointerType!=='touch'){if(!selected){const d=ordered()[0];if(d)select(d.id,'providers');}event.currentTarget.focus({preventScroll:true});beginDrag(event,{kind:'scrub'});focusPosition(heightAt(event.clientX),false);return;}
      if(event.pointerType==='touch'){
        pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});try{event.currentTarget.setPointerCapture(event.pointerId);}catch{}
        if(pointers.size===1){beginDrag(event,{kind:isRuler?'scrub':'touch-pan',laneWidth:ruler.clientWidth||1});if(isRuler){event.currentTarget.focus({preventScroll:true});focusPosition(heightAt(event.clientX),false);}}
        if(pointers.size===2){event.preventDefault();endDrag();const [a,b]=[...pointers.values()],mid=(a.x+b.x)/2,v=navView();pinch={distance:Math.max(1,Math.hypot(a.x-b.x,a.y-b.y)),anchor:v.from+(v.to-v.from+1)*pointerAnchor(mid),span:v.to-v.from+1,midY:(a.y+b.y)/2,scroll:trackViewport.scrollTop};hideDragClick();}
      }else if(spaceHeld){beginDrag(event,{kind:'hand',laneWidth:ruler.clientWidth||1});}
      else if(!event.shiftKey&&!event.ctrlKey&&!event.metaKey&&(isCompact||event.target.closest('.timeline-track-body,.timeline-group-bands')||event.target===trackViewport||event.target===tracks)){
        const entry=entries.get(event.target.closest('.timeline-track')?.dataset.index);(entry?.canvas||compactScrubber).focus({preventScroll:true});beginDrag(event,{kind:'hand',plain:true,entry,laneWidth:ruler.clientWidth||1});
      }
    }
    trackArea.addEventListener('pointerdown',panePointerDown);ruler.addEventListener('pointerdown',panePointerDown);compactScrubber.addEventListener('pointerdown',panePointerDown);
    doc.addEventListener('pointermove',event=>{
      if(pointers.has(event.pointerId)){pointers.set(event.pointerId,{x:event.clientX,y:event.clientY});if(pinch&&pointers.size===2){event.preventDefault();const [a,b]=[...pointers.values()],distance=Math.max(1,Math.hypot(a.x-b.x,a.y-b.y)),rawSpan=pinch.span*pinch.distance/distance,span=clamp(Math.round(rawSpan),1,navExtent()+1),from=Math.max(0,Math.round(pinch.anchor-span*pointerAnchor((a.x+b.x)/2)));if(pinch.span===1&&rawSpan<.65&&!hierarchyBusy){pinch=null;pointers.clear();descend();hideDragClick();return;}setNavView({from,to:from+span-1});trackViewport.scrollTop=pinch.scroll-((a.y+b.y)/2-pinch.midY);redraw();hideDragClick();return;}}
      if(!drag||drag.pointer!==event.pointerId)return;event.preventDefault();const dx=event.clientX-drag.x,dy=event.clientY-drag.y;if(Math.hypot(dx,dy)>(drag.plain?4:2))drag.moved=true;
      if(drag.kind==='scrub'){focusPosition(heightAt(event.clientX),false);return;}
      if(drag.kind==='selection'){const block=heightAt(event.clientX),picks=drag.ranges.map(r=>({...r})),r=picks[drag.rangeIndex],original=drag.ranges[drag.rangeIndex];if(drag.edge==='single')r.from=r.to=block;else if(drag.edge==='in')r.from=Math.min(block,r.to);else r.to=Math.max(block,r.from);drag.moved=drag.moved||r.from!==original.from||r.to!==original.to;chooseSet(drag.id,picks,indexSelections.get(drag.id)?.anchor);return;}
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
    function finishPointer(event){const released=event.type==='pointerup'&&drag?.pointer===event.pointerId?drag:null,markerClick=released?.kind==='selection'&&!released.moved?released:null,plainClick=released?.plain&&!released.moved?released:null;if(pointers.has(event.pointerId)){pointers.delete(event.pointerId);if(pinch){pinch=null;hideDragClick();}}if(drag?.pointer===event.pointerId)endDrag();if(plainClick){if(plainClick.entry)hit(plainClick.entry,event);else focusPosition(heightAt(event.clientX),true);hideDragClick();}if(markerClick){const pick=markerClick.ranges[markerClick.rangeIndex];if(pick){hideDragClick();if(selected!==markerClick.id)select(markerClick.id,(snapshot.definitions||[]).find(d=>d.id===markerClick.id)?.buildable?'build':'providers');focusBlock(markerClick.edge==='out'?pick.to:pick.from,true);}}}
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
      if(picker.contains(target)||help.contains(target)||target.closest?.('.timeline-run-review')){if(event.ctrlKey||event.metaKey)event.preventDefault();return;}
      if(target.closest?.('.index-help-trigger,.index-help-popover,input,textarea,select,[contenteditable="true"]'))return;
      event.preventDefault();tooltip.hidden=true;
      const unit=event.deltaMode===1?16:event.deltaMode===2?Math.max(1,wheelScroller().clientHeight):1,dx=event.deltaX*unit,dy=event.deltaY*unit;
      const inTracks=trackArea.contains(target);
      // The entire rendered left column scrolls before modifiers, including
      // ruler/compact buttons, nested headings and gaps between elements.
      const labels=vertical.bar.contains(target)||rulerLabel.contains(target)||compactLabel.contains(target)||target.closest?.('.timeline-track-heading,.timeline-group-heading')||event.clientX<rulerLabel.getBoundingClientRect().right;
      const timeArea=inTracks||rulerRow.contains(target)||compact.contains(target)||horizontal.bar.contains(target)||hierarchyBar.contains(target);
      if(labels||!timeArea){scrollWheel(dy);return;}
      if(event.ctrlKey||event.metaKey){if(dy)zoom(Math.exp(clamp(dy,-300,300)*.006),pointerAnchor(event.clientX));}
      else if(event.altKey&&!trackArea.hidden){const rect=trackViewport.getBoundingClientRect();setTrackHeight(trackHeight*Math.exp(clamp(dy,-300,300)*-.004),clamp((event.clientY-rect.top)/Math.max(1,rect.height),0,1));}
      else if(event.shiftKey||Math.abs(dx)>Math.abs(dy)){if(dx||dy)pan((event.shiftKey?(dy||dx):dx)/Math.max(1,ruler.clientWidth));}
      else scrollWheel(dy);
    }
    editor.addEventListener('wheel',wheel,{passive:false});
    function focusSelection(){returnParent(-1);const m=current();if(!m)return;const rs=selectedRanges(),r=rs.length?{from:rs[0].from,to:rs.at(-1).to}:m.coverage.length?{from:m.coverage[0].from,to:m.coverage.at(-1).to}:null;if(!r)return;const padding=r.to===r.from?4:Math.max(1,Math.round((r.to-r.from+1)*.04));view=clampView({from:Math.max(0,r.from-padding),to:Math.min(extent,r.to+padding)},extent);fit=false;redraw();}
    function setMeta(values){meta.replaceChildren();for(const [label,value] of values){const cell=el('div',undefined,'timeline-stat');cell.append(el('span',label),el('strong',value));meta.append(cell);}}
    function changeMarker(id,rangeIndex,edge,block){const picks=selectedRanges(id),r=picks[rangeIndex];if(!r)return;block=clamp(block,0,extent);if(edge==='single')r.from=r.to=block;else if(edge==='in')block=r.from=Math.min(block,r.to);else block=r.to=Math.max(block,r.from);if(block<view.from||block>view.to){const span=view.to-view.from+1;view=clampView({from:Math.max(0,block-Math.floor(span/2)),to:Math.max(0,block-Math.floor(span/2))+span-1},extent);fit=false;}pendingMarkerFocus={id,height:block,edge};chooseSet(id,picks,indexSelections.get(id)?.anchor);}
    function selectionMarker(e,rangeIndex,pick,edge,value,span){
      const marker=button('',null,(edge==='single'?'Selected block':edge==='in'?'In point':'Out point')+' · block '+format(value),()=>{});marker.className='timeline-selection-marker '+edge;marker.dataset.height=String(value);marker.dataset.range=String(rangeIndex);marker.dataset.edge=edge;marker.style.left=((value-view.from+(edge==='out'?1:.5))/span*100)+'%';marker.setAttribute('role','slider');marker.setAttribute('aria-orientation','horizontal');marker.setAttribute('aria-valuemin',String(edge==='out'?pick.from:0));marker.setAttribute('aria-valuemax',String(edge==='in'?pick.to:extent));marker.setAttribute('aria-valuenow',String(value));
      marker.addEventListener('pointerdown',event=>{event.stopPropagation();marker.focus({preventScroll:true});if(event.shiftKey||event.ctrlKey||event.metaKey)return;beginDrag(event,{kind:'selection',id:e.d.id,rangeIndex,edge,ranges:selectedRanges(e.d.id),captureTarget:trackArea});});
      marker.addEventListener('click',event=>{event.preventDefault();event.stopPropagation();if(event.shiftKey||event.ctrlKey||event.metaKey){const prior=indexSelections.get(e.d.id)||{ranges:[],anchor:null},next=selectBlock(prior.ranges,prior.anchor,value,{extend:event.shiftKey,toggle:event.ctrlKey||event.metaKey});chooseSet(e.d.id,next.ranges,next.anchor);}else{if(selected!==e.d.id)select(e.d.id,e.d.buildable?'build':'providers');focusBlock(value,true);}});
      marker.addEventListener('keydown',event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();event.stopPropagation();changeMarker(e.d.id,rangeIndex,edge,event.key==='Home'?0:event.key==='End'?extent:value+(event.key==='ArrowLeft'?-1:1));});return marker;
    }
    function renderInspector() {
      const m=current();if(!m){title.textContent='Select an index';advanced.hidden=true;controls.hidden=true;selectionList.hidden=true;return;}
      const s=selection||{id:selected,kind:'track'},d=m.definition,isTrack=s.kind==='track';
      inspector.dataset.index=selected;inspector.dataset.kind=s.kind;eyebrow.textContent=isTrack?'TRACK INSPECTOR':s.kind==='block'?'BLOCK INSPECTOR':'RANGE INSPECTOR';
      const picks=selectedRanges();title.textContent=selectedTracks.size>1?selectedTracks.size+' selected tracks':isTrack?d.name:s.kind==='multi'?format(picks.length)+' selected ranges':s.kind==='block'?'Block '+format(s.from):'Blocks '+labelRange(s);
      status.textContent=!healthy?'Status unavailable':m.locked?'Locked':d.id==='headers'?(snapshot.timeline?.syncing?'Syncing headers':m.total?'Headers available':'Waiting for headers'):m.state;
      status.dataset.locked=String(m.locked);subtitle.textContent=isTrack?d.theory||'Local index coverage':d.name+' · '+(m.locked?'Locked':s.kind==='block'?'Inspect this position in the chain.':'An exact block-height selection.');
      const coverageRanges=isTrack?m.coverage:normalizeRanges(picks.flatMap(r=>intersect(m.coverage,r))),available=count(coverageRanges),length=isTrack?extent+1:count(picks);
      const backfill=m.projection?.backfill;setMeta(isTrack?[...(m.projection?.retained_coverage?[['Saved Raw bodies',coverageLabel(m)],['Backfill cursor',backfill&&height(backfill.height)?'Through block '+format(backfill.height)+' · next '+format(backfill.next)+' · target '+format(backfill.target)+' · '+(backfill.state||'unknown'):'No saved backfill cursor']]:[]),[d.id==='blocks'?'Available from all local sources':'Available locally',blockCount(m.total)+(m.complete?'':' · mapped so far')],...(m.staged?[['Saved through',m.staged.saved],['Processed through',m.staged.processed],['Awaiting batch save',m.staged.awaiting]]:[]),...(d.id==='blocks'?[]:coveragePartitionRows(m)),[d.id==='blocks'?'Separate mapped ranges':'Separate ranges',format(m.coverage.length)],['Coverage observed',snapshot.timeline?.observed_at||'Unknown'],...(snapshot.observation?.mode==='progress'?[['Coverage detail snapshot',Number.isFinite(snapshot.observation.details_age_milliseconds)?(snapshot.observation.details_age_milliseconds/1000).toFixed(1)+' seconds old'+(snapshot.observation.details_refreshing?' · refreshing':''):'Age unavailable']]:[]),['Local header tip',format(snapshot.timeline?.tip_height)]]:[['Selection',blockCount(length)],['Available locally',format(available)+' / '+format(length)],['Coverage',available===length?'Complete':available?'Partial':m.complete?'Not stored':'Not established']]);
      const stateTrack=['utxo-state','address-state','txio-sat-ranges'].includes(d.id);controls.hidden=stateTrack;switches.hidden=true;
      on.input.checked=m.on;live.input.checked=m.live;on.input.disabled=live.input.disabled=!healthy||busy||m.locked||!d.buildable;
      on.input.setAttribute('aria-label',d.id+' On');live.input.setAttribute('aria-label',d.id+' Live');
      on.label.title='Allow indexing work. Turning off keeps saved records.';live.label.title='Catch up from saved progress and follow new blocks. This may fetch many blocks.';
      focus.disabled=m.locked||isTrack&&!m.coverage.length&&!picks.length;focus.hidden=m.locked;inspect.hidden=!!onFocus||s.kind!=='block'||m.locked;inspect.disabled=!healthy;
      build.hidden=stateTrack||isTrack||!d.buildable||m.locked;build.disabled=!healthy||busy||picks.length!==1;build.textContent=picks.length>1?'Choose a range below':'Build this range';
      selectionList.hidden=true;
      const blockDefinition=(snapshot.definitions||[]).find(d=>d.id==='blocks');
      const bodyAvailable=s.kind==='block'&&blockDefinition&&trackModel(blockDefinition,snapshot).coverage.some(r=>r.from<=s.from&&r.to>=s.from);
      if(s.kind==='block'&&!bodyAvailable)inspect.textContent='Fetch & open in Explorer';else inspect.textContent='Open in Explorer';
      advanced.hidden=m.locked;summary.textContent='Advanced settings and evidence';if(workspace)workspace.hidden=m.locked;
      notice.textContent=parcelDefinition(d)?d.lock_reason||'Parcels processing is temporarily disabled pending Ordinals and provenance validation. Saved records and exports remain available.':m.locked?d.lock_reason||'This index is locked while Headers and Blocks are tested.':!healthy?'Showing the last known coverage. Controls are paused until local status is available.':d.id==='headers'?'Headers link the chain together. They do not contain the transactions inside each block.':d.id==='blocks'?'Filled ranges show block files available on this computer. Processing a block does not always keep its source file. Files are checked again when opened.':m.note||'Filled ranges show committed local results. They do not imply that source block files are retained.';
      if(m.staged)notice.textContent+=' '+m.staged.note;
      if(!m.locked&&!m.complete)notice.textContent+=' Coverage is partial: blank areas may contain data that has not been mapped yet.';
      if(isTrack&&coveragePartitionRows(m).length>1)notice.textContent+=' Committed run coverage and viewed block facts may overlap; Available locally counts each block once.';
      if(isTrack&&d.buildable&&!m.locked&&!stateTrack)notice.textContent+=' An idle Start uses the requested scope and required saved prefix. Changes during an active run are staged for a later reviewed Start when prior state is sufficient; it never backfills automatically. Indexing status shows the exact admitted scope or blocker.';
      if(m.stale)notice.textContent+=' Chain verification needs attention; inspect the source details before relying on saved results.';
      if(s.kind==='block'&&!bodyAvailable&&!m.locked)notice.textContent+=' Viewing this block in Explorer may fetch it from your configured sources.';
      if(picks.length>1)notice.textContent+=' These saved ranges remain separate. Global In/Out sets one shared scope for the next Start; Indexing status explains any coverage or prefix restriction.';
      const errors=snapshot.timeline?.errors||[];if(errors.length)notice.textContent+=' '+errors.join(' ');
      const signature=JSON.stringify([selected,m.coverage,view]);if(coverageList.dataset.key!==signature){coverageList.dataset.key=signature;coverageList.replaceChildren();coverageSummary.textContent='Exact coverage · '+format(m.coverage.length)+' range'+(m.coverage.length===1?'':'s');const rs=intersect(m.coverage,view);for(const r of rs.slice(0,100)){const b=button(labelRange(r),null,'Select blocks '+labelRange(r),()=>choose({id:selected,kind:r.from===r.to?'block':'range',...r}));b.disabled=m.locked;coverageList.append(b);}if(!rs.length)coverageList.append(el('p',m.complete?'No local coverage in this view.':'No established coverage in this view.'));if(rs.length>100)coverageList.append(el('p','Showing the first 100 visible ranges. Zoom in to inspect the rest.'));}
    }
    function draw() {
      const active=doc.activeElement,globalFocus=active?.matches?.('.timeline-global-handle')?{edge:active.dataset.edge,ruler:!!active.closest('#timeline-ruler')}:null,restore=pendingMarkerFocus||active?.matches?.('.timeline-selection-marker')&&{id:active.closest('.timeline-track')?.dataset.index,height:Number(active.dataset.height),edge:active.dataset.edge};pendingMarkerFocus=null;
      dimensions();paintHierarchy();for(const node of ruler.querySelectorAll(':scope > .timeline-ruler-tick, :scope > .timeline-playhead-marker'))node.remove();const p=frame(),v=navView(),span=v.to-v.from+1,position=p?p.focused:playhead;
      const marks=p?rulerMarks(v,ruler.clientWidth||800).filter(m=>m.kind==='regular'):rulerMarks(v,ruler.clientWidth||800),ticks=new Set(marks.filter(m=>m.kind==='regular').map(m=>m.height));
      for(const mark of marks){const tick=el('span',mark.label,'timeline-ruler-tick '+mark.kind);tick.dataset.height=String(mark.height);tick.title=p?positionLabel(mark.height):mark.detail||'Block '+format(mark.height);tick.style.left=((mark.height-v.from+.5)/span*100)+'%';ruler.append(tick);}
      ruler.setAttribute('aria-valuemin','0');ruler.setAttribute('aria-valuemax',String(navExtent()));ruler.setAttribute('aria-valuenow',String(position??v.from));ruler.setAttribute('aria-valuetext',position===null?'Choose a position':positionLabel(position));
      drawPositionLane(compactScrubber);
      if(position!==null&&position>=v.from&&position<=v.to){const marker=el('span',undefined,'timeline-playhead-marker');marker.dataset.height=String(position);marker.title='Playhead · '+positionLabel(position);marker.style.left=((position-v.from+.5)/span*100)+'%';marker.setAttribute('aria-hidden','true');ruler.append(marker);}
      const tip=snapshot.timeline?.tip_height;viewportLabel.textContent=format(v.from)+'–'+format(v.to)+' · '+(p?format(span)+' positions':blockCount(span))+(fit&&!p?' · Fit chain':' · Focused view');
      fitButton.setAttribute('aria-pressed',String(fit&&!p));
      root.dataset.from=String(v.from);root.dataset.to=String(v.to);root.dataset.fit=String(fit&&!p);
      for(const e of entries.values()) {
        e.row.style.setProperty('--layer-color',trackColor(e.d.id,doc.documentElement.dataset.theme==='dark'));
        if(p){
          const projection=laneProjection(e.d),containing=projection.kind==='containing-block',supported=projection.kind==='positions',reveals=projection.kind==='reveals';
          e.row.dataset.hierarchySupported=String(supported||reveals);e.canvas.hidden=!(supported||reveals||containing);e.placeholder.hidden=supported||reveals||containing;e.placeholder.textContent=supported||reveals||containing?'':'Block '+format(p.height)+' · This track has no detail at this depth';e.markers.replaceChildren();
          if(containing)drawParentLane(e);else if(reveals)drawRevealLane(e);else if(supported){drawPositionLane(e.canvas,e);e.canvas.setAttribute('aria-label',e.d.name+' · '+positionLabel(v.from)+' to '+positionLabel(v.to));}continue;
        }
        delete e.row.dataset.hierarchySupported;e.canvas.hidden=false;e.placeholder.textContent=e.d.locked?(e.d.lock_reason||'Available in a later release'):'';e.placeholder.hidden=!e.d.locked;
        const projection=laneProjection(e.d),m=projection.model,canvas=e.canvas,rect=canvas.getBoundingClientRect(),w=Math.max(1,rect.width),h=laneHeight(e),cy=h/2,band=Math.min(42,h*.4),top=cy-band/2,dpr=Math.min(2,doc.defaultView?.devicePixelRatio||1);
        canvas.width=Math.round(w*dpr);canvas.height=h*dpr;canvas.dataset.from=String(view.from);canvas.dataset.to=String(view.to);canvas.dataset.coverage=JSON.stringify(m.coverage);canvas.title=e.d.name+' timeline, blocks '+labelRange(view)+', '+format(m.total)+' locally available'+(m.locked?', locked':'')+(m.staged?'. '+m.staged.note:'');canvas.setAttribute('aria-label',canvas.title);
        const ctx=canvas.getContext('2d');if(!ctx)continue;ctx.scale(dpr,dpr);
        const dark=doc.documentElement.dataset.theme==='dark',colors={grid:dark?'#284139':'#dfdfd5',ghost:dark?'#26332f':'#e9ebe3',fill:trackColor(e.d.id,dark),partial:dark?'#dcb97c':'#86682d',ink:dark?'#e8f0e8':'#233e30',selection:dark?'#d9edb8':'#335c41',playhead:dark?'#80baff':'#235fa1',job:dark?'#c8ac74':'#9a7435'};
        const potential=projection.potential;
        e.canvas.dataset.potential=JSON.stringify(potential);
        ctx.fillStyle=colors.ghost;for(const range of potential)ctx.fillRect((range.from-view.from)/span*w,top,(range.to-range.from+1)/span*w,band);
        ctx.fillStyle=colors.grid;for(const tick of ticks){const x=(tick-view.from+.5)/span*w;ctx.fillRect(Math.floor(x),0,1,h);}
        for(const mark of marks.filter(m=>m.kind!=='regular')){ctx.globalAlpha=mark.kind==='halving'?.65:.35;ctx.fillStyle=colors.ink;ctx.fillRect(Math.floor((mark.height-view.from+.5)/span*w),0,mark.kind==='halving'?2:1,h);}ctx.globalAlpha=1;
        if(!healthy)ctx.globalAlpha=.45;
        for(const bin of coverageBins(m.coverage,view,w)) {
          if(m.locked)break;
          const full=bin.count===bin.total;ctx.fillStyle=full?colors.fill:colors.partial;
          ctx.fillRect(bin.x,top,Math.max(.8,bin.width),band);
          if(!full){ctx.fillStyle=dark?'#182d26':'#fffdf8';ctx.fillRect(bin.x,top+band*.2,Math.max(.8,bin.width),4);ctx.fillRect(bin.x,top+band*.7,Math.max(.8,bin.width),4);}
        }
        const job=m.job;if(!m.locked&&job&&['running','waiting','queued','pausing','paused','catching_up'].includes(job.state)&&height(job.from)&&height(job.to)&&job.from<=view.to&&job.to>=view.from){const x=(Math.max(view.from,job.from)-view.from)/span*w,end=(Math.min(view.to,job.to)+1-view.from)/span*w;ctx.strokeStyle=colors.job;ctx.setLineDash([4,4]);ctx.strokeRect(x+.5,top-8,Math.max(1,end-x-1),band+16);ctx.setLineDash([]);}
        if(span<=64&&!m.locked){for(let i=0;i<span;i++){const x=i/span*w,bw=w/span;ctx.fillStyle=colors.grid;ctx.fillRect(x,top-2,1,band+4);if(bw>42){const block=view.from+i;ctx.fillStyle=m.coverage.some(r=>r.from<=block&&r.to>=block)?(dark?'#182d26':'#ffffff'):colors.ink;ctx.font='10px ui-monospace, monospace';ctx.textAlign='center';ctx.fillText(String(block),x+bw/2,cy+3,Math.max(1,bw-6));}}}
        ctx.globalAlpha=1;
        if(height(tip)&&tip>=view.from&&tip<=view.to){const x=(tip+1-view.from)/span*w;ctx.strokeStyle=colors.fill;ctx.setLineDash([2,3]);ctx.beginPath();ctx.moveTo(Math.min(w-1,x),4);ctx.lineTo(Math.min(w-1,x),h-4);ctx.stroke();ctx.setLineDash([]);}
        const picks=selectedRanges(e.d.id);canvas.dataset.selection=JSON.stringify(picks);e.markers.replaceChildren();
        for(const pick of picks){if(pick.from>view.to||pick.to<view.from)continue;const x=(Math.max(view.from,pick.from)-view.from)/span*w,end=(Math.min(view.to,pick.to)+1-view.from)/span*w;ctx.strokeStyle=colors.selection;ctx.lineWidth=1;ctx.globalAlpha=.65;ctx.strokeRect(x+1,8,Math.max(1,end-x-2),h-16);ctx.globalAlpha=1;}
      }
      drawGroups();presentation?.draw();drawSharedPlayhead();drawBitmapComparison();ensureRevealMarkers();renderInspector();updateScrollbars();transport?.paint();if(!picker.hidden)positionPicker();
      if(globalFocus)root.querySelector((globalFocus.ruler?'#timeline-ruler':'.timeline-compact')+' .timeline-global-handle.'+globalFocus.edge)?.focus({preventScroll:true});
      if(restore){const entry=entries.get(restore.id),reference=nearestMarker(selectedRanges(restore.id),restore),next=reference&&entry?.markers.querySelector('[data-height="'+reference.height+'"][data-edge="'+reference.edge+'"]');(next||entry?.canvas)?.focus({preventScroll:true});}
    }
    function redraw(){tooltip.hidden=true;queueBitmapTargets();draw();}
    function cancelPendingNavigation(){cancelHierarchy();endDrag();pinch=null;pointers.clear();spaceHeld=false;delete root.dataset.hand;hierarchyError='';paintHierarchy();}
    function validateFocusedAnchor(){const p=frame();if(!p||!loadHierarchy||hierarchyBusy)return;validationRequest?.abort();const controller=doc.defaultView.AbortController?new doc.defaultView.AbortController():null,ticket=hierarchySerial;validationRequest=controller;Promise.resolve(loadHierarchy(p,{signal:controller?.signal})).then(metadata=>{if(ticket===hierarchySerial&&frame()===p)acceptResource({kind:p.kind,height:p.height},metadata);}).catch(error=>{if(ticket===hierarchySerial&&error.name!=='AbortError'){invalidateAnchor(p.height,'Current block evidence is unavailable. Child positions need revalidation.');redraw();}}).finally(()=>{if(validationRequest===controller)validationRequest=null;});}
    function render(value=snapshot) {
      const tip=value.timeline?.tip_hash,nextHeight=value.timeline?.tip_height,changed=Boolean(tip&&observedTip&&tip!==observedTip),stale=JSON.stringify((value.instances||[]).filter(i=>/stale_reorg|anchor_unavailable/.test(i.verification||'')).map(i=>[i.definition,i.verification,i.checkpoint]));if(height(tipHeight)&&height(nextHeight)&&(nextHeight<tipHeight||nextHeight===tipHeight&&changed))bitmapTargetChainEpoch++;if(stale!=='[]'&&stale!==observedStale||height(tipHeight)&&height(nextHeight)&&nextHeight<tipHeight){const currentHeight=frame()?.height;if(height(currentHeight))invalidateAnchor(currentHeight);hierarchyCache.clear();revealCache.clear();resourceAnchors.clear();}else if(changed)validateFocusedAnchor();observedStale=stale;if(tip)observedTip=tip;if(height(nextHeight))tipHeight=nextHeight;
      const revealKey=JSON.stringify((value.instances||[]).filter(i=>i.definition==='inscriptions').map(i=>[i.checkpoint,i.coverage,i.verification]));if(revealKey!==revealSnapshotKey){revealSnapshotKey=revealKey;closeRevealPicker();revealCache.clear();revealSerial++;revealRequest?.abort();revealRequest=null;}snapshot=value;migrateSiblingOrder();dimensions();const defs=ordered(),ids=new Set(defs.map(d=>d.id));
      for(const [id,e] of entries)if(!ids.has(id)){e.row.remove();entries.delete(id);selectedTracks.delete(id);}
      for(const [i,d] of defs.entries()){const e=entries.get(d.id)||makeTrack(d),m=trackModel(d,snapshot);e.d=d;e.name.textContent=d.name;e.head.setAttribute('aria-pressed',String(d.id===selected));e.head.setAttribute('aria-label','Select '+d.name+(m.locked?' (locked)':''));const grip=e.row.querySelector('[data-reorder-key]');if(grip){const canMove=reorderIDs(reorderParent(d.id)).length>1;grip.disabled=!canMove;grip.draggable=canMove;}e.row.dataset.selected=String(d.id===selected);e.row.dataset.locked=String(m.locked);e.state.textContent=!healthy?'Status unavailable':deferredBitmap(d.id)?'Deferred':m.locked?'Locked':d.id==='headers'?(snapshot.timeline?.syncing?'Syncing':m.total?'Foundation':'Waiting'):m.state;e.detail.textContent=deferredBitmap(d.id)?coverageLabel(m)+' saved coverage · inspect only':m.locked?'Available in a later release':coverageLabel(m)+(m.projection?.retained_coverage?'':' · '+format(m.coverage.length)+' range'+(m.coverage.length===1?'':'s'));e.detail.title=m.projection?.retained_coverage?'Saved private Raw bodies. This is separate from backfill progress and external local providers. '+(m.projection.retained_coverage.reason||'')+' Observed '+(snapshot.timeline?.observed_at||'at an unknown time')+'.':'';e.row.dataset.coverageState=m.projection?.retained_coverage?.state|| (m.complete?'complete':'partial');e.placeholder.textContent=m.locked?(d.lock_reason||'Locked · Available in a later release'):'';e.placeholder.hidden=!m.locked;e.head.title=d.name+(m.locked?' · '+(d.lock_reason||'Locked'):d.theory?' · '+d.theory:'');}
      renderGroups(defs);presentation?.refresh();
      paintTrackSelection();empty.hidden=defs.length>0;root.dataset.healthy=String(healthy);renderPicker();draw();transport?.update(snapshot);loadProfileLayout();
    }
    async function change(control,checked) {
      const m=current();if(!m||!healthy||busy||m.locked||!m.definition.buildable||parcelDefinition(m.definition)){renderInspector();return;}
      const id=m.definition.owner||m.definition.id;busy=true;renderInspector();try{const action=control==='on'?(checked?'start':'stop'):(checked?'enable':'disable'),result=await api('live',{index:id,action});snapshot={...snapshot,live:[...(snapshot.live||[]).filter(p=>p.index!==id),result]};notify(control==='live'?(checked?'Following new blocks. Gateway will catch up from saved progress.':'Following new blocks is off. Saved data remains available.'):(checked?'Indexing is on. Choose a range, or follow new blocks.':'Indexing stopped. Saved data remains available.'));await refresh();}catch(error){notify(error.message,true);}finally{busy=false;render();}
    }
    const Resize=doc.defaultView?.ResizeObserver;if(Resize){const observer=new Resize(()=>{if(!drawing){drawing=true;doc.defaultView.requestAnimationFrame(()=>{drawing=false;queueBitmapTargets();draw();});}});observer.observe(ruler);observer.observe(trackViewport);}
    const Mutation=doc.defaultView?.MutationObserver;if(Mutation)new Mutation(()=>draw()).observe(doc.documentElement,{attributes:true,attributeFilter:['data-theme']});
    if(window.GatewayIndexPresentation) presentation=window.GatewayIndexPresentation.mount({document:doc,controls:trackPanel,container:presentationRows,api,getRecipes:()=>[...savedRecipes.values()],definitionFor,drawLane:drawParentSummary,navigate:x=>{if(healthy)focusPosition(heightAt(x),true);},select:(id,node)=>{selectedTracks.clear();trackSelectionAnchor=null;skipContext=null;paintTrackSelection();doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:add-track'));if(savedRecipes.has(id)){showTrackForm('saved');recipeTracks?.select(id);}else if(id&&definitionFor(id)&&!definitionFor(id).locked)select(id,'advanced');else showTrackForm('group');},afterLayout:()=>{draw();transport?.update();}});
    setCollapsed(preferences.collapsed!==false,false);
    const result={trackPanel,getSavedRecipes:()=>[...savedRecipes.values()],presentationDefinition:id=>savedRecipes.get(id),paintRecipeSelection:()=>recipeTracks?.paint(),refreshRecipes:()=>recipeTracks?.refresh(),openTrackForm:()=>{indexChoices.hidden=true;trackPanel.querySelectorAll('.presentation-editor').forEach(form=>form.open=false);trackChoices.querySelector('button')?.focus();},getSelectedTracks:()=>[...selectedTracks],requestSelectedDeletion,cancelPendingNavigation,acceptResource,syncResource,zoomIntoFocus,returnParent,setCollapsed,redraw,
      setBitmapComparison:()=>{},expandDistrict:(id,expanded=true)=>{districtExpanded[id]=!!expanded;save();render();},
      skipNotch,getSkipState,createHandleRange,getHierarchy:()=>hierarchy.map(p=>({kind:p.kind,height:p.height,txIndex:p.txIndex,outputIndex:p.outputIndex,count:p.count,view:{...p.view},focused:p.focused})),render,health:(ok,{render:paint=true}={})=>{healthy=ok;if(paint)render();},
      select:id=>{if(parcelDefinition(definitionFor(id)||{id}))return;id=id==='txo-spender'?'txio-links':id==='sat-state'?'txio-sat-ranges':id;const changed=selected!==id;selected=id;skipContext=id;if(!selectingLabels){selectedTracks.clear();if(id)selectedTracks.add(id);trackSelectionAnchor=id||null;}selection=id?{id,kind:'track'}:null;if(changed)advanced.open=false;render();},
      model:id=>trackModel(definitionFor(id)||{id},snapshot),getView:()=>({...navView(),fit:fit&&!frame()}),getSelection:id=>selectedRanges(id).map(r=>({...r})),getPlayhead:()=>playhead,focus:focusHeight,setPlayheadWithoutNavigation,removeTrack,
      getNavigationPoint:()=>{const index=frame()?(frame().focused??navView().from):(playhead??navView().from);return {...childEntity(index),block_hash:frame()?.block_hash||resourceAnchors.get(frame()?.height??index)};},
      pointAt:index=>({...childEntity(index),block_hash:frame()?.block_hash||resourceAnchors.get(frame()?.height??index)}),
      getNavigationState:()=>({parent:frame()?{kind:frame().kind,height:frame().height,txIndex:frame().txIndex,outputIndex:frame().outputIndex}:null,known:healthy&&(!frame()||height(frame().count)),maximum:navExtent(),position:frame()?(frame().focused??navView().from):(playhead??navView().from),unit:frame()?(frame().kind==='block'?'transaction':frame().kind==='transaction'?'output':'sat offset'):'block'}),
      step:amount=>{if(!healthy||frame()&&!height(frame().count))return;const focused=frame()?(frame().focused??navView().from):(playhead??navView().from);focusPosition(clamp(focused+amount,0,navExtent()),true);},ascend,fitCurrentLevel
    };
    if(window.GatewayIndexTransport){transport=window.GatewayIndexTransport.mount({document:doc,root,timeline:result,api,refresh,notify,getSnapshot:()=>snapshot,inspect:(id,options)=>{if(savedRecipes.has(id)){doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:add-track'));showTrackForm('saved');recipeTracks?.select(id);return;}selectIndex(id,'advanced');if(options)doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:timeline-inspect-index',{detail:{id,options}}));}});Object.assign(result,transport);if(window.GatewayRecipeTracks)recipeTracks=window.GatewayRecipeTracks.mount({document:doc,controls:trackPanel,api,transport,onLoaded:items=>{savedRecipes.clear();for(const item of items)savedRecipes.set(item.recipe.id,{...item.recipe,revision:item.revision,semantic_hash:item.semantic_hash,validated:item.validated,runnable:item.runnable,note:item.note,savedRecipe:true});presentation?.refresh();transport?.update();doc.dispatchEvent(new doc.defaultView.CustomEvent('gateway:recipes-loaded'));},onAddTrack:item=>{presentation?.prepareTrack(item.recipe);showTrackForm('group');}});}
    return result;
  }
  return {normalizeRanges,subtractRanges,coveragePartitionRows,previewBoundary,toggleBlock,selectBlock,selectionMarkers,nearestMarker,clampView,coverageBins,trackModel,indexBounds,established,parcelVisible,rulerStep,rulerNotch,rulerMarks,mount};
})();
