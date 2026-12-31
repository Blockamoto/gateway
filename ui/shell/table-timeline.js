'use strict';
// Columns keep their original scope when moved. Data sources can also have
// independent retention tracks without adding multi-megabyte cells to Table.
(function(win){
  const fieldKey=f=>f.scope+':'+f.name.toLowerCase();
  const count=n=>n.toLocaleString('en-US');
  const range=(from,to)=>from===to?count(from):count(from)+'–'+count(to);
  const span=({from,to})=>({start_height:from,end_height:to});
  // Give headers a presentation slot without registering a Table field job.
  const headerRow=Object.freeze({id:'source.header',name:'Block Headers',group:'sources'});
  // A Timeline home is independent of the Table scope and the storage key.
  // Showing output history here must never start a job or select UTXO options.
  const transactionTracks=new Map([
    ['locators.spenders',{}],
    ['outputs.value_sats',{name:'Value',historyHint:'Save values for spent and unspent outputs. History controls what stays after a spend.'}],
    ['outputs.script_pubkey',{name:'Locking Script',historyHint:'Save scripts for spent and unspent outputs. History controls what stays after a spend.'}]
  ]);
  function timelineRows(columns,pinned,hasWork){
    return columns.filter(f=>f.group!=='headers'&&
      (transactionTracks.has(f.id)||f.sourceKey||f.member||f.child||pinned.has(f.id)||hasWork(f.id)));
  }
  // Work with exact saved spans, never the requested window or a peer tip.
  // Source layers form the background. Earlier field tips paint last, so
  // a shorter layer cannot disappear behind a longer one with the same start.
  function layerSummary(rows){
    const {normalizeRanges,combineCoverage}=win.GatewayIndexTimeline;
    const layers=rows.map(({id,name,color,armed,coverage,readOnly})=>({
      id,name,color,armed:!!armed,
      ...(readOnly?.length?{readOnly}:{}),
      ranges:normalizeRanges(coverage.map(r=>({from:r.start_height,to:r.end_height})))
    }));
    const priority=l=>l.id==='source.header'?0:l.id==='source.block'?1:2;
    const end=l=>l.ranges.at(-1)?.to??-1;
    layers.sort((a,b)=>priority(a)-priority(b)||end(b)-end(a)||Number(a.armed)-Number(b.armed));
    const checked=layers.filter(l=>l.armed).map(l=>({id:l.id,complete:true,coverage:l.ranges}));
    return {layers,completed:combineCoverage(checked).full};
  }
  function catalogue(book,lookups=[],profile){
    const sheet=win.GatewayBitcoinSheet,formulas=win.GatewayBitcoinFormulas;
    const hidden=new Set(book.hidden),all=[...(win.GatewayTableSources?.tracks||[]),...(win.GatewayLocators?.tracks||[])];
    // Chain State follows Transactions. It is never a fourth selectable source.
    for(const group of sheet.fieldGroups){
      const scope=group==='headers'?'blocks':group;
      const native=[];
      for(const key of sheet.grids[group]){
        const id=scope+'.'+key;
        // The ordinal is the original position of the row. It stays
        // accessible in Table without an independent retention job.
        if(id==='transactions.tx_index')continue;
        if(win.GatewayLocators&&['transactions.offset','transactions.txid'].includes(id)&&!lookups.some(d=>d.enabled&&d.track===id))continue;
        // The two block identities are views of the selected header chain.
        // Their Table keys and formula scope stay unchanged. The six wire
        // fields stay in Table unless a saved lookup needs an explicit job.
        const headerIdentity=id==='blocks.height'||id==='blocks.block_hash';
        if(!headerIdentity&&id!=='transactions.offset'&&(hidden.has(id)||group==='headers'&&!lookups.some(d=>d.enabled&&d.track===id)))continue;
        const def=formulas.find(scope,key);
        const member=def&&book.fields.find(f=>f.scope===scope&&f.source===def.source);
        native.push({id,group:headerIdentity?'headers':group,scope,key,name:sheet.display(key),formula:!!def,member,headerIdentity});
      }
      // Mirror the order of Table. Header columns share block scope. A
      // catalogue expression added to the recipe stays on its source track.
      const custom=group==='headers'?[]:book.fields.filter(f=>f.scope===scope&&!formulas.includes(f)&&!hidden.has('custom:'+fieldKey(f)))
        .map(f=>({...f,group,id:'custom:'+fieldKey(f),formula:true,member:f}));
      const firstDerived=native.findIndex(f=>sheet.layout[scope].derived.includes(f.key));
      native.splice(firstDerived<0?native.length:firstDerived,0,...custom);
      if(group==='transactions'){
        const i=native.findIndex(f=>f.id==='transactions.offset');
        if(i>0)native.unshift(...native.splice(i,1));
      }
      all.push(...native);
    }
    all.push(...(win.GatewayChildTracks?.catalogue()||[]));
    if(!profile)return all;
    const active=new Set(profile.enabled||[]);
    return all.filter(f=>{
      if(f.locator)return active.has(f.id);
      if(transactionTracks.has(f.id))return active.has('outputs');
      return true;
    }).map(f=>profile.names?.[f.id]?{...f,name:profile.names[f.id]}:f);
  }
  function mount(layout,{doc,node,button,open,inspect,workbook,refresh}){
    const {host,drawLane,redraw,expand,reveal,showTable,markedRange,viewRange}=layout;
    let profile=JSON.parse(doc.getElementById('index-bootstrap')?.textContent||'{}').timeline;
    doc.addEventListener('gateway:timeline-definitions',event=>{
      if(!event.detail||profile?.revision===event.detail.revision)return;
      profile=event.detail;
      if(model){lastSource='';update(model);}
    });
    const titles={...win.GatewayBitcoinSheet.titles,headers:'Header',sources:'Bitcoin data',saved:'Saved data'};
    const preference='gateway.table.track-disclosure.v2';
    const branches=new Map(),tracks=new Map(),fields=new Map();
    let model,structure='',lanes=[],columns=[],visible=[],expanded=new Set(['blocks','transactions']),lastSource='';
    const extractionKey='gateway.table.extraction-tracks.v1'+(win.GatewayChildTracks?.namespace||'');
    const pinned=new Set();
    try{
      const current=win.localStorage.getItem(preference);
      const saved=JSON.parse(current??win.localStorage.getItem('gateway.table.track-disclosure.v1'));
      if(Array.isArray(saved))expanded=new Set(saved.filter(x=>typeof x==='string'&&
        (x==='blocks'||x==='transactions'||x==='indexes'||x==='saved'||x.startsWith('category:')||x.startsWith('child:'))));
      if(current==null)expanded.add('transactions');
    }catch{}
    try{
      const stored=JSON.parse(win.localStorage.getItem(extractionKey));
      if(Array.isArray(stored))for(const id of stored)if(typeof id==='string')pinned.add(id);
    }catch{}
    let categories=[];
    const definitions=new WeakMap();
    const positions=win.GatewayTableTrackLayout.create({
      doc,host,node,button,titles,notice:layout.notice,commitCategory:layout.commitCategory,onColor:paint,
      redraw(group){
        if(group)expanded.add(group);
        saveDisclosure();
        rebuild();paint();
      },
      reveal(id){
        const row=tracks.get(id)?.row||branches.get(id)?.row;
        if(!row)return;
        for(let parent=row.parentElement;parent&&parent!==host;parent=parent.parentElement){
          if(parent.dataset.trackChildren)disclose(parent.dataset.trackChildren,true);
        }
        saveDisclosure();
        row.scrollIntoView({block:'nearest'});
        row.querySelector('.tf-track-drag')?.focus({preventScroll:true});
      }
    });
    let epoch=0,combined,rawRanges=[],rawRevision,earlier=[],archiveKey='';
    function storedBlocks(view,inventory,source){
      jobs?.availableBlocks?.(inventory||[]);
      // The archive is a display layer and an available input only. It can
      // never finish the writable Raw Blocks track or advance its cursor.
      const spans=source?.verification==='catalog_header_match'?source.ranges:[];
      const key=JSON.stringify(spans),changed=key!==archiveKey;
      if(changed){
        archiveKey=key;
        earlier=win.GatewayIndexTimeline.normalizeRanges(spans);
      }
      applyRetained(view,false,changed);
    }
    function applyRetained(view,force=false,displayChanged=false){
      const revision=JSON.stringify([view?.revision,view?.state,view?.observed_blocks]);
      if(!force&&rawRevision===revision){if(displayChanged)paint();return;}
      rawRevision=revision;
      rawRanges=view?.scope==='gateway_retained_raw'&&['complete','partial','rebuilding'].includes(view.state)&&Array.isArray(view.ranges)?
        win.GatewayIndexTimeline.normalizeRanges(view.ranges):[];
      jobs?.storedRaw?.(rawRanges);
      paint();
    }
    // Play can be opened before the first periodic Timeline response. Use
    // the same retained-body projection on demand. Keep independent local
    // sources and never replace a newer Timeline response with an older one.
    async function refreshRetained(){
      if(rawRanges.length&&jobs?.state('source.block').coverage.length)return;
      const before=rawRevision;
      let view;
      try{
        const res=await win.fetch('/api/v1/index/raw-coverage',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.timeout(2500)});
        if(!res.ok)return;
        view=await res.json();
      }catch{return;}
      if(before!==rawRevision||view?.scope!=='gateway_retained_raw'||!Array.isArray(view.ranges)||
        !['complete','partial','rebuilding'].includes(view.state))return;
      applyRetained(view,true);
    }
    const jobs=win.GatewayTableTrackJobs?.create({doc,workbook,change:paint,refresh});
    const locatorPanel=win.GatewayLocators?.create({doc,jobs,node,button});
    const coinPanel=win.GatewayCoins?.create({doc,node,button});
    const undo=win.GatewayStateUndo?.create({doc,node,button,layout,jobs,redraw});
    const controls=win.GatewayTableTrackControls.create({
      doc,button,node,jobs,layout,titles,columns:()=>columns,paint,refreshRetained
    });
    const recipes=win.GatewayIndexRecipes?.create({doc,node,button,jobs,layout,workbook,undo});
    const tools=node('div',null,'tf-ruler-tools');
    // A collapsed parent can hide an expanded child. In that case the
    // toolbar should expand the tree on the first click.
    const anyOpen=()=>Array.from(branches.values()).some(b=>!b.items.hidden&&!b.row.closest('[data-track-children][hidden]'));
    const fold=button('fold-tracks',null,()=>{
      const show=!anyOpen();
      for(const id of branches.keys())disclose(id,show);
      saveDisclosure();redraw();
    },'Collapse or expand all sections');
    const addCategoryButton=button('new-category',null,layout.newCategory,'Add a Timeline category');
    addCategoryButton.setAttribute('aria-haspopup','dialog');
    const foldShape='m6 3 6 6 6-6M6 21l6-6 6 6';
    const folderShape='M3 6h6l2 2h10v12H3zM9 14h6m-3-3v6';
    fold.append(layout.icon([foldShape],foldShape));
    addCategoryButton.append(layout.icon([folderShape],folderShape));
    tools.append(controls.ranges.sharedControl,fold,addCategoryButton);
    layout.rulerLabel.append(tools);
    function saveDisclosure(){
      try{win.localStorage.setItem(preference,JSON.stringify([...expanded]));}catch{}
    }
    function disclose(group,on){
      const branch=branches.get(group);
      if(!branch)return;
      if(on)expanded.add(group);else expanded.delete(group);
      branch.toggle.setAttribute('aria-expanded',String(on));
      branch.items.hidden=!on;
      const allClosed=!anyOpen();
      fold.dataset.closed=String(allClosed);
      fold.title=allClosed?'Expand all sections':'Collapse all sections';
      fold.setAttribute('aria-label',fold.title);
    }
    function focusTrack(target){
      if(!target)return;
      for(let el=target.parentElement;el&&el!==host;el=el.parentElement){
        if(el.dataset.trackChildren)disclose(el.dataset.trackChildren,true);
      }
      expand();redraw();
      target.scrollIntoView({block:'nearest',inline:'nearest'});
    }
    function show(field){
      focusTrack(fields.get(fieldKey(field)));
    }
    function trackChoice(id){
      const field=columns.find(f=>f.id===id);
      if(!field?.key||field.group==='headers'||field.headerIdentity)return null;
      const state=jobs.state(id);
      if(!state.available||!state.column&&!field.formula)return null;
      if(transactionTracks.has(id)||field.member||jobs.hasWork(id))return 'view';
      return pinned.has(id)?'hide':'add';
    }
    function chooseTrack(id,expected){
      const choice=trackChoice(id);
      if(!choice)return;
      // A job can start between opening Fields and clicking the button.
      // Only change presentation if the offered action is still applicable.
      if(choice===expected&&choice!=='view'){
        if(choice==='hide')pinned.delete(id);else pinned.add(id);
        try{win.localStorage.setItem(extractionKey,JSON.stringify([...pinned]));}
        catch{layout.notice('Track visibility is temporary. Browser storage is unavailable.');}
        paint();
        if(choice==='hide')return;
      }
      const track=tracks.get(id);
      focusTrack(track?.row);
      track?.arm?.focus({preventScroll:true});
    }
    function draw(){
      if(host.closest('[hidden]')||!host.getClientRects().length)return;
      for(const {canvas,definition} of lanes){
        if(canvas.getClientRects().length)drawLane(canvas,definition);
      }
    }
    function makeRow(parent,level,group=false){
      const row=node('div',null,'presentation-row '+(group?'tf-track-group':'tf-track'));
      const title=node('div',null,'presentation-heading'),lane=node('div',null,'presentation-lane');
      row.style.setProperty('--tf-depth',level);
      row.append(title,lane);parent.append(row);
      return {row,title,lane};
    }
    function attachLane(track,id,name,ranges=[]){
      const canvas=node('canvas');
      canvas.setAttribute('role','img');
      const definition={id:'table.'+id,name,tableTrack:true,savedRecipe:true,coverage:ranges.map(span)};
      definitions.set(track.row,definition);
      track.lane.addEventListener('click',event=>layout.seek(event,definition));
      track.lane.append(canvas);track.canvas=canvas;
      lanes.push({canvas,definition});
      track.definition=definition;
    }
    function branch(parent,group,depth,label,total,hint=''){
      const {row,title,lane}=makeRow(parent,depth,true);
      row.dataset.trackGroup=group;
      const items=node('div',null,'tf-branch-items');
      items.dataset.trackChildren=group;
      // Keep the visual path local to the rendered tree. A moved row's
      // presentation parent can differ from its original calculation scope.
      items.style.setProperty('--tf-depth',depth);
      const ancestor=branches.get(parent.dataset?.trackChildren)?.path;
      const path=ancestor?ancestor+' › '+label:label;
      const toggle=button(null,label,()=>{
        disclose(group,!expanded.has(group));saveDisclosure();redraw();
      },label+' · '+total+(group==='saved'?' saved items':' fields'),'tf-branch-toggle');
      if(ancestor)toggle.setAttribute('aria-description','Under '+ancestor);
      toggle.replaceChildren(node('span',label,'tf-branch-text'));
      const summary=node('small',count(total),'tf-branch-count');
      title.append(toggle,summary);
      if(hint)lane.append(node('span',hint));
      parent.append(items);branches.set(group,{row,toggle,items,summary,title,lane,path});
      disclose(group,expanded.has(group));
      return items;
    }
    function summarize(group,total){
      const {summary,toggle,path}=branches.get(group);
      summary.textContent=count(total);
      const detail=total+(total===1?' track':' tracks')+(group==='blocks'?' below':'');
      toggle.title=path+' · '+detail;
      toggle.setAttribute('aria-label',toggle.textContent+' · '+detail);
      return total;
    }
    function addField(parent,f,depth,relocated=false){
      if(f===headerRow)return addHeaders(parent,depth);
      const track=makeRow(parent,depth),{row,title}=track;
      row.dataset.trackId=f.id;row.dataset.scope=f.scope;
      if(f.sourceKey)row.dataset.sourceField=f.sourceKey;
      if(f.formula)row.dataset.formula='true';
      if(f.member){row.dataset.tableField=fieldKey(f.member);fields.set(fieldKey(f.member),row);}
      const origin=f.origin||f.group;
      const raw=f.sourceKey==='block';
      const description=raw?f.name:titles[origin]+' · '+f.name;
      const display=f.key==='item_count'?'Witness count':
        f.key?.endsWith('_count')&&f.key!=='transaction_count'?f.name+' · count':f.name;
      const label=button(null,display,()=>{
        if(f.coin){coinPanel.open();return;}
        if(f.locator){locatorPanel.open(f);return;}
        if(raw){layout.inspectRaw();return;}
        showTable();
        if(f.child)win.GatewayTableChildren.edit(f.child.name);
        else inspect(f);
      },f.coin?'Check unspent outputs':f.locator?'Look up a saved position · '+f.name:
        'Inspect '+description+(f.formula?' formula':'')+(f.historyHint?' · '+f.historyHint:''),'tf-track-name');
      const access=win.GatewayExpressions.access(f.member||f);
      const historyFrom=f.coin?0:jobs.state(f.id).historyFrom;
      const hint=raw?'Keep complete Bitcoin blocks for the selected range.':
        f.locator||f.coin?f.detail:f.historyHint||access.label+' · '+access.detail;
      const badge=node('span',null,'tf-track-access');
      const glyph=historyFrom==null?'M14 2 4 14h7l-1 8 10-12h-7z':
        'M3 4v6h6M3 10a9 9 0 1 1 2 8M12 7v5l4 2';
      row.dataset.access=historyFrom==null?'on-demand':'history';
      if(historyFrom!=null)row.dataset.historyFrom=String(historyFrom);
      badge.title=hint;badge.setAttribute('role','img');badge.setAttribute('aria-label',hint);
      badge.append(layout.icon([glyph],glyph));
      label.setAttribute('aria-description',hint);
      const swatch=positions.swatch(f.id,display);
      swatch.append(badge);
      if(f.group!=='headers')title.append(positions.grip(f.id,f.name));
      title.append(swatch);
      if(f.formula){
        const formula=node('span','ƒx','tf-track-type');
        formula.setAttribute('aria-hidden','true');title.append(formula);
      }
      title.append(label);
      if(f.locator||f.coin){
        label.setAttribute('aria-haspopup','dialog');
        if(recipes){
          const edit=button(null,'ƒx',()=>recipes.open(f.id),'View recipe for '+f.name,'tf-recipe-link');
          edit.setAttribute('aria-haspopup','dialog');title.append(edit);
        }
        if(f.coin)row.dataset.coin='true';else row.dataset.locator='true';
      }
      if(relocated||f.origin){
        const path=node('small',titles[origin],'tf-origin');
        path.title=description;title.append(path);
      }
      controls.make(track,description,[f.id]);
      attachLane(track,f.id,description);
      track.definition.layerName=display;
      track.definition.access=hint;
      track.definition.historyFrom=historyFrom;
      tracks.set(f.id,track);
    }
    function addHeaders(parent,depth){
      const track=makeRow(parent,depth);
      track.row.dataset.trackId='source.header';
      track.row.dataset.sourceField='header';
      track.row.dataset.scope='blocks';
      track.mode=button(null,'',()=>showTable(),'View headers in Table','tf-headers-view');
      track.title.append(positions.grip(headerRow.id,headerRow.name),positions.swatch('source.header','Block Headers'),
        button(null,'Block Headers',()=>showTable(),'View headers in Table','tf-track-name'),track.mode);
      controls.makeHeaders(track);
      attachLane(track,'source.header','Block Headers');
      tracks.set('source.header',track);
    }
    function addBlocks(parent){
      const items=branch(parent,'blocks',0,titles.blocks,0);
      let total=0;
      for(const f of positions.rows('sources')){addField(items,f,1);total++;}
      const transactions=positions.rows('transactions');
      const recovery=undo&&(!profile||profile.enabled.includes('state.utxo'));
      if(transactions.length||recovery){
        const count=transactions.length+(recovery?1:0);
        const section=branch(items,'transactions',1,titles.transactions,count);
        if(locatorPanel?.openOutput){
          const lookup=button('output-row','Output',()=>locatorPanel.openOutput(),'Look up a saved output by position','tf-recipe-launch tf-output-row');
          lookup.setAttribute('aria-haspopup','dialog');
          lookup.setAttribute('aria-label','Look up a saved output by position');
          const glass='M16 16 21 21M18 10A8 8 0 1 1 2 10A8 8 0 1 1 18 10';
          lookup.append(layout.icon([glass],glass));
          branches.get('transactions').title.append(lookup);
        }
        for(const f of transactions)addField(section,f,2);
        // Undo is a managed child. Keep it out of Arm, Live, field ranges,
        // move menus and the parent's intersection of historical coverage.
        if(recovery){
          const track=makeRow(section,2);
          attachLane(track,'transactions.undo','Chain State undo');
          undo.mount(track);
        }
        total+=summarize('transactions',count);
      }
      // A custom search key must never take over the header sync controls.
      // Only explicit lookups get a field job, with no header disclosure.
      for(const f of columns)if(f.group==='headers'&&jobs.state(f.id).secondary.length){
        addField(items,{...f,name:f.name+' lookup'},1);total++;
      }
      for(const f of positions.rows('blocks')){addField(items,f,1);total++;}
      // User-created tables retain their own grouping and actions even
      // when their parent is a transaction or an input in Table.
      for(const id of new Set(visible.filter(f=>f.child).map(f=>f.group))){
        const rows=positions.rows(id);
        if(!rows.length)continue;
        const section=branch(items,id,1,titles[id],rows.length);
        for(const f of rows)addField(section,f,2);
        total+=rows.length;
      }
      // Both source tracks can move past any user-defined fields.
      for(const f of positions.rows('sources-after')){addField(items,f,1);total++;}
      summarize('blocks',total);
      if(recipes){
        const open=button(null,'Recipes',()=>recipes.open(),'Index recipes','tf-recipe-launch');
        open.setAttribute('aria-haspopup','dialog');
        branches.get('blocks').title.append(open);
      }
    }
    function addCategory(parent,cat,depth){
      const id='category:'+cat.id,rows=positions.rows(id);
      const children=categories.filter(n=>n.parent===cat.id);
      const items=branch(parent,id,depth,cat.name,rows.length,
        !rows.length&&!children.length?'Drop fields here':'');
      const {row,toggle}=branches.get(id);
      row.dataset.trackCategory=cat.id;
      row.dataset.presentationKind='category';
      row.dataset.presentationId=cat.id;
      const heading=toggle.parentElement;
      heading.prepend(positions.grip(id,cat.name));
      heading.append(button(null,'⋯',()=>layout.editCategory(cat.id),'Edit category '+cat.name,'tf-category-edit'));
      for(const f of rows)addField(items,f,depth+1,true);
      let total=rows.length;
      for(const child of children)total+=addCategory(items,child,depth+1);
      return summarize(id,total);
    }
    function addSaved(parent){
      const {savedSources:s,runs,segments}=model;
      const n=Number(!!s)+segments.length+runs.length;
      if(!n)return;
      const items=branch(parent,'saved',0,titles.saved,n);
      function saved(type,id,name,action,data,state,ranges,hint){
        const track=makeRow(items,1);
        track.row.dataset[type]=id;
        track.row.dataset.state=state;
        const title=name+' · '+hint;
        track.title.append(button(null,name,action,title,'tf-track-name'),button(null,data,action,title,'tf-track-manage'));
        if(ranges.length){
          attachLane(track,'saved.'+id,name,state==='pending'?[]:ranges);
          if(state==='pending')track.definition.pending=ranges;
        }
        else track.lane.append(node('span','No verified range'));
      }
      if(s)saved('tableSourceTrack','bitcoin','Bitcoin fields',()=>{showTable();open(true);},
        s.title,s.state,s.ranges,s.tip);
      for(const r of segments){
        const prefix=r.verified_through>=r.from&&!['stale','damaged','unavailable'].includes(r.state);
        const status=({blocked:'Gap',resume:'Recheck',damaged:'Damaged',stale:'Stale',unavailable:'Unavailable'})[r.state]||
          (prefix?range(r.from,r.verified_through):'Continue');
        saved('tableSegment',r.id,r.name,()=>{showTable();open(true,{long:true,id:r.id});},
          status,r.state,prefix?[{from:r.from,to:r.verified_through}]:[],
          range(r.from,r.to)+(r.state==='ready'?'':' · '+status));
      }
      for(const r of runs){
        const state=r.verified?'Verified':r.covered?'Saved · replay to verify':'Unavailable';
        // A per-field receipt includes its full interval in the durable name.
        // Give the interval one home in the status button, without changing its ID.
        const suffix=' · '+range(r.from,r.to);
        const label=r.mode==='fields'&&r.name.endsWith(suffix)?r.name.slice(0,-suffix.length):r.name;
        saved('tableRun',r.id,label||r.name,()=>{showTable();open(true,r.id);},
          r.title,r.verified?'ready':r.covered?'pending':'stale',r.covered?[r]:[],state);
      }
    }
    const lookupTracks=workbook.indexTabs&&win.GatewayIndexTracks?.create({
      api:workbook.indexTabs,jobs,doc,node,button,tracks:branches,makeRow,branch,attachLane,showTable,redraw,layout,
      releaseLane:r=>{definitions.delete(r.row);lanes=lanes.filter(l=>l.canvas!==r.canvas);r.row.remove();}
    });
    function rebuild(){
      const focus=doc.activeElement,active=host.contains(focus)?focus.closest('.presentation-row'):null;
      const scroll=host.parentElement.scrollTop;
      const content=doc.createDocumentFragment();
      fields.clear();tracks.clear();branches.clear();lanes=[];
      // Preserve original calculation scope and IDs for jobs, ranges and
      // stored categories. Only the display parent of an extraction changes.
      visible=timelineRows(columns,pinned,jobs.hasWork);
      positions.arrange([headerRow,...visible.map(f=>transactionTracks.has(f.id)||f.sourceKey||f.child||f.group==='blocks'?f:
        {...f,origin:f.group,group:'blocks'})],categories);
      controls.ranges.sync(columns);
      addBlocks(content);
      for(const cat of categories)if(!cat.parent)addCategory(content,cat,0);
      for(const [id,branch] of branches){
        const children=[...branch.items.querySelectorAll('[data-track-id]')].map(n=>n.dataset.trackId);
        if(children.length){
          if(id==='blocks')controls.makeBlocks(branch,children);
          else{
            // Moving a source out of Blocks excludes it from mass changes.
            const ids=children.filter(key=>key!=='source.header'&&key!=='source.block');
            if(ids.length)controls.make(branch,branch.toggle.textContent,ids,true);
          }
          branch.layerIds=children;
          const hint=branch.lane.querySelector('span');
          if(hint){branch.toggle.title+=' · '+hint.textContent;hint.remove();}
          attachLane(branch,'group.'+id,branch.toggle.textContent);
          branch.definition.group=true;
          disclose(id,expanded.has(id));
        }
      }
      lookupTracks?.mount(content);
      addSaved(content);
      host.replaceChildren(content);host.hidden=false;
      if(active){
        const key=active.dataset;
        const row=key.managedTrack?host.querySelector('[data-managed-track]'):tracks.get(key.trackId)?.row||branches.get(key.trackGroup)?.row;
        const control=focus.dataset.switch?'[data-switch="'+focus.dataset.switch+'"]':'button.'+focus.classList[0];
        row?.querySelector(control)?.focus({preventScroll:true});
      }
      host.parentElement.scrollTop=scroll;
    }
    function combine(ids){
      const rows=ids.map(id=>tracks.get(id)).filter(Boolean);
      return win.GatewayIndexTimeline.combineCoverage(rows.map(({definition:d})=>({
        id:d.id,complete:true,coverage:d.coverage.map(r=>({from:r.start_height,to:r.end_height}))
      })));
    }
    function paint(){
      if(!model||controls.isBatch()||!structure)return;
      ++epoch;
      const rows=timelineRows(columns,pinned,jobs.hasWork);
      if(rows.length!==visible.length||rows.some((f,i)=>f!==visible[i]))rebuild();
      const states=new Map();
      for(const f of columns)if(tracks.has(f.id)||f.group==='headers')states.set(f.id,jobs.state(f.id));
      for(const branch of branches.values())if(branch.arm)controls.sync(branch,states);
      const colors=positions.colors([...tracks.keys()]);
      for(const [id,track] of tracks){
        track.definition.color=colors.get(id);
        track.row.style.setProperty('--tf-color',track.definition.color);
      }
      const headers=tracks.get('source.header');
      if(headers){
        const policy=jobs.headerView();
        controls.syncHeaders(headers,policy);
        const {coverage,mode}=policy;
        const through=coverage[0]?.to;
        const status=through==null?'No verified headers':'Verified through block '+count(through);
        headers.row.dataset.state=coverage.length?'ready':'empty';
        headers.mode.textContent=mode||(through==null?'Table':count(through));
        headers.definition.epoch=epoch;
        headers.definition.coverage=coverage.map(span);
        headers.definition.status=[mode,status,policy.live?'Following new headers':policy.armed?'One sync, then pause':''].filter(Boolean).join(' · ');
        headers.mode.title=headers.definition.status+' · View in Table';
        headers.mode.setAttribute('aria-label',headers.mode.title);
      }
      const {book,selected,runs}=model;
      const matching=runs.filter(r=>r.covered&&r.mode==='fields'&&r.book===book.fingerprint);
      for(const f of columns){
        const track=tracks.get(f.id);
        if(!track)continue;
        const {row,definition}=track;
        const state=states.get(f.id);
        controls.sync(track,states);
        definition.armed=state.armed;
        definition.pending=[...state.saved];
        definition.local=controls.ranges.local(f.id);
        definition.running=state.busy||state.following?state:null;
        definition.epoch=epoch;
        definition.status=state.message;
        if(f.coin&&!definition.running)definition.status=win.GatewayCoins.describe(state.locatorInfo);
        if(f.locator&&!definition.running)definition.status=win.GatewayLocators.describe(state.locatorInfo);
        if(f.id==='blocks.transaction_count'&&rawRanges.length)
          definition.status='Included with Raw Blocks. Extract to retain counts independently.';
        let ranges=state?.verifiedCoverage||state?.coverage||[];
        if(f.id==='source.block'&&rawRanges.length){
          ranges=win.GatewayIndexTimeline.normalizeRanges([...ranges,...rawRanges]);
          if(!definition.status)definition.status='Raw blocks retained by Gateway. Open a block to verify its complete bytes.';
        }
        if(f.group!=='headers'&&f.member&&matching.length){
          // A whole-book run can include rows before a formula's starting
          // block. Those rows have no value for this particular field.
          const start=state.historyFrom;
          const eligible=start==null?matching:matching.filter(r=>r.from<=start&&r.to>=start).map(r=>({...r,from:start}));
          ranges=[...ranges,...eligible.filter(r=>r.verified)];
          definition.pending.push(...eligible.filter(r=>!r.verified));
        }
        if(f.id==='source.block'){
          definition.readOnly=earlier;
          if(earlier.length&&!state.busy&&!state.armed)
            definition.access='Read-only blocks can be used in place. Arming Raw Blocks saves a separate copy.';
          else definition.access='Keep complete Bitcoin blocks for the selected range.';
        }
        row.dataset.state=ranges.length?'ready':definition.readOnly?.length?'read-only':'empty';
        if(selected&&f.member&&fieldKey(f.member)===fieldKey(selected))row.dataset.selected='true';
        else delete row.dataset.selected;
        definition.coverage=ranges.map(span);
      }
      for(const branch of branches.values()){
        if(!branch.definition||!branch.layerIds)continue;
        const summary=combine(branch.controlIds||branch.layerIds);
        const d=branch.definition;
        d.epoch=epoch;
        const summaryLayers=layerSummary(branch.layerIds.map(id=>{
          const field=tracks.get(id).definition;
          return {id,name:field.layerName||field.name,color:field.color,coverage:field.coverage,readOnly:field.readOnly,armed:field.armed};
        }));
        Object.assign(d,summaryLayers);
        d.coverage=summary.full.map(span);d.partial=summary.partial;
        if(!branch.controlIds)continue;
        const armed=branch.controlIds.filter(id=>states.get(id).armed);
        d.armed=armed.length>0;
        const ids=armed.length?armed:branch.controlIds;
        const mark=controls.ranges.common(ids),origin=controls.ranges.origin(ids);
        d.historyFrom=Number.isSafeInteger(origin)?origin:null;
        d.local=mark==='mixed'?null:mark;
        d.mixed=mark==='mixed'||origin==='mixed';
        const active=branch.controlIds.map(id=>states.get(id)).filter(s=>s.busy||s.following);
        const first=active[0];
        d.running=first&&active.every(s=>s.from===first.from&&s.to===first.to)?first:null;
      }
      combined=combine([...tracks.keys()]);
      controls.update();
      redraw();
    }
    function update(next){
      const changedFields=model?.book.fields!==next.book.fields;
      model=next;
      const {book,savedSources,runs,segments}=model;
      const source=JSON.stringify([savedSources,runs,segments]);
      const signature=JSON.stringify([profile?.revision,book.fingerprint,book.hidden,win.GatewayChildTracks?.revision(),source,workbook.secondary?.()?.definitions]);
      if(structure!==signature||changedFields){
        structure=signature;
        // Hiding a Table column cannot hide or cancel its running job.
        const native=catalogue({...book,hidden:[]},workbook.secondary?.()?.definitions,profile);
        for(const f of native)if(f.child)titles[f.group]=f.child.name;
        // Keep the native catalogue for the writer. Play and the Timeline
        // share the same display names, including for already saved jobs.
        columns=native.map(f=>transactionTracks.has(f.id)?{...f,...transactionTracks.get(f.id),group:'transactions'}:f);
        jobs?.sync(native);
        rebuild();
      }
      if(source!==lastSource){
        lastSource=source;
        lookupTracks?.refresh();jobs?.refresh();
      }
      paint();
    }
    layout.categories(next=>{
      if(JSON.stringify(categories)===JSON.stringify(next))return;
      categories=next;
      if(model){rebuild();paint();}
    });
    layout.connectControls({
      definition:target=>definitions.get(target.closest?.('.presentation-row')),
      combined:ids=>ids?combine(ids.map(id=>id.replace(/^table\./,''))):combined||combine([]),
      lookup:id=>lanes.find(l=>l.definition.id===id)?.definition,
      // Use the job's checked raw spans before lane overlays, never planned
      // intervals, header coverage or unverified saved receipts.
      refreshSources:()=>jobs?.refresh(),
      verifiedBodies:()=>jobs?.state('source.block').coverage,
      locatorState:id=>jobs?.state(id),openLocator:track=>track.coin?coinPanel?.open():locatorPanel?.open(track),
      storedBlocks,rawTrack:jobs?.rawTrack,headerFields:jobs?.headerFields,tip:controls.tip,stats:controls.stats,review:controls.review,stop:controls.stop,control:controls.control
    });
    return {draw,show,trackChoice,chooseTrack,update,reveal,markedRange,viewRange,refresh:()=>jobs?.refresh(),replayed:revision=>jobs?.replayed(revision)};
  }
  win.GatewayTableTimeline={mount,catalogue,layerSummary,timelineRows};
})(typeof window==='undefined'?globalThis:window);
