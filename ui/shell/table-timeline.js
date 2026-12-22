'use strict';
// Columns keep their original scope when moved. Data sources can also have
// independent retention tracks without adding multi-megabyte cells to Table.
(function(win){
  const fieldKey=f=>f.scope+':'+f.name.toLowerCase();
  const count=n=>n.toLocaleString('en-US');
  const range=(from,to)=>from===to?count(from):count(from)+'–'+count(to);
  const span=({from,to})=>({start_height:from,end_height:to});
  const levels={
    blocks:['transactions'],
    transactions:['inputs','outputs','script'],inputs:['witnesses'],outputs:[],
    witnesses:[],script:[]
  };
  // Work with exact saved spans, never the requested window or a peer tip.
  // Source layers form the background. Earlier field tips paint last, so
  // a shorter layer cannot disappear behind a longer one with the same start.
  function layerSummary(rows){
    const {normalizeRanges,combineCoverage}=win.GatewayIndexTimeline;
    const layers=rows.map(({id,name,color,armed,coverage})=>({
      id,name,color,armed:!!armed,
      ranges:normalizeRanges(coverage.map(r=>({from:r.start_height,to:r.end_height})))
    }));
    const priority=l=>l.id==='source.header'?0:l.id==='source.block'?1:2;
    const end=l=>l.ranges.at(-1)?.to??-1;
    layers.sort((a,b)=>priority(a)-priority(b)||end(b)-end(a)||Number(a.armed)-Number(b.armed));
    const checked=layers.filter(l=>l.armed).map(l=>({id:l.id,complete:true,coverage:l.ranges}));
    return {layers,completed:combineCoverage(checked).full};
  }
  function catalogue(book,lookups=[]){
    const sheet=win.GatewayBitcoinSheet,formulas=win.GatewayBitcoinFormulas;
    const hidden=new Set(book.hidden),all=[...(win.GatewayTableSources?.tracks||[]),...(win.GatewayLocators?.tracks||[])];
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
    return all;
  }
  function mount(layout,{doc,node,button,open,inspect,workbook,refresh}){
    const {host,drawLane,redraw,expand,reveal,showTable,markedRange,viewRange}=layout;
    const titles={...win.GatewayBitcoinSheet.titles,headers:'Header',sources:'Bitcoin data',saved:'Saved data'};
    const preference='gateway.table.track-disclosure.v1';
    const branches=new Map(),tracks=new Map(),fields=new Map();
    let model,structure='',lanes=[],columns=[],expanded=new Set(['blocks']),lastSource='';
    try{
      const saved=JSON.parse(win.localStorage.getItem(preference));
      // The former "headers" group contained six selectable wire fields.
      // Give the new source its own disclosure preference in older profiles.
      if(Array.isArray(saved))expanded=new Set(saved.filter(x=>typeof x==='string'&&x!=='headers')
        .map(x=>x==='source.header'?'headers':x));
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
    let epoch=0,combined,rawRanges=[],rawRevision;
    function storedBlocks(view,inventory){
      jobs?.availableBlocks?.(inventory||[]);
      const revision=JSON.stringify([view?.revision,view?.state,view?.observed_blocks]);
      if(rawRevision===revision)return;
      rawRevision=revision;
      rawRanges=view?.scope==='gateway_retained_raw'&&['complete','partial','rebuilding'].includes(view.state)&&Array.isArray(view.ranges)?
        win.GatewayIndexTimeline.normalizeRanges(view.ranges):[];
      jobs?.storedRaw?.(rawRanges);
      paint();
    }
    const jobs=win.GatewayTableTrackJobs?.create({doc,workbook,change:paint,refresh});
    const locatorPanel=win.GatewayLocators?.create({doc,jobs,node,button});
    const controls=win.GatewayTableTrackControls.create({
      doc,button,node,jobs,layout,titles,columns:()=>columns,paint
    });
    const tools=node('div',null,'tf-ruler-tools');
    const fold=button('fold-tracks',null,()=>{
      const show=!Array.from(branches.keys()).some(id=>expanded.has(id));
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
      try{win.localStorage.setItem(preference,JSON.stringify([...expanded].map(x=>x==='headers'?'source.header':x)));}catch{}
    }
    function disclose(group,on){
      const branch=branches.get(group);
      if(!branch)return;
      if(on)expanded.add(group);else expanded.delete(group);
      branch.toggle.setAttribute('aria-expanded',String(on));
      branch.items.hidden=!on;
      const allClosed=!Array.from(branches.keys()).some(id=>expanded.has(id));
      fold.dataset.closed=String(allClosed);
      fold.title=allClosed?'Expand all sections':'Collapse all sections';
      fold.setAttribute('aria-label',fold.title);
    }
    function show(field){
      const target=fields.get(fieldKey(field));
      if(!target)return;
      for(let el=target.parentElement;el&&el!==host;el=el.parentElement){
        if(el.dataset.trackChildren)disclose(el.dataset.trackChildren,true);
      }
      expand();redraw();
      target.scrollIntoView({block:'nearest',inline:'nearest'});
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
      toggle.title=path+' · '+total+' fields';
      toggle.setAttribute('aria-label',toggle.textContent+' · '+total+' fields');
      return total;
    }
    function addField(parent,f,depth,relocated=false){
      const track=makeRow(parent,depth),{row,title}=track;
      row.dataset.trackId=f.id;row.dataset.scope=f.scope;
      if(f.sourceKey)row.dataset.sourceField=f.sourceKey;
      if(f.formula)row.dataset.formula='true';
      if(f.member){row.dataset.tableField=fieldKey(f.member);fields.set(fieldKey(f.member),row);}
      const description=titles[f.group]+' · '+f.name;
      const display=f.key==='item_count'?'Witness count':
        f.key?.endsWith('_count')&&f.key!=='transaction_count'?f.name+' · count':f.name;
      const label=button(null,display,()=>{
        if(f.locator){locatorPanel.open(f);return;}
        showTable();
        if(f.child)win.GatewayTableChildren.edit(f.child.name);
        else if(f.sourceKey)open(true,{long:true});else inspect(f);
      },f.locator?'Look up a saved position · '+f.name:f.sourceKey?'View saved ranges for '+f.name:'Inspect '+description+(f.formula?' formula':''),'tf-track-name');
      const access=win.GatewayExpressions.access(f.member||f);
      const historyFrom=jobs.state(f.id).historyFrom;
      const hint=f.locator?f.detail:f.headerIdentity?'Available with checked headers · '+(f.key==='height'?
        'Original block position, starting at Genesis':'Calculated from the 80 header bytes'):access.label+' · '+access.detail;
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
      if(!f.headerIdentity)title.append(positions.grip(f.id,f.name));
      title.append(swatch);
      if(f.formula){
        const formula=node('span','ƒx','tf-track-type');
        formula.setAttribute('aria-hidden','true');title.append(formula);
      }
      title.append(label);
      if(f.locator){
        label.setAttribute('aria-haspopup','dialog');
        row.dataset.locator='true';
      }
      if(relocated){
        const path=node('small',titles[f.group],'tf-origin');
        path.title=description;title.append(path);
      }
      if(f.id==='blocks.block_hash'){
        track.manage=button(null,'Save copy…',()=>open(),'Optional Block hash index','tf-track-manage');
        title.append(track.manage);
      }
      if(f.headerIdentity)row.dataset.inherited='source.header';
      else controls.make(track,description,[f.id]);
      attachLane(track,f.id,description);
      track.definition.layerName=display;
      track.definition.access=hint;
      track.definition.historyFrom=historyFrom;
      tracks.set(f.id,track);
    }
    function addHeaders(parent,depth){
      const identities=columns.filter(f=>f.headerIdentity);
      const items=branch(parent,'headers',depth,'Headers',identities.length);
      const track=branches.get('headers');
      track.row.dataset.trackId='source.header';
      track.row.dataset.sourceField='header';
      track.row.dataset.scope='blocks';
      track.toggle.title=track.path+' · Height and Block hash follow checked headers automatically';
      track.mode=button(null,'',()=>showTable(),'View headers in Table','tf-headers-view');
      track.summary.replaceWith(positions.swatch('source.header','Headers'),track.mode);
      // Only explicitly enabled lookups are eligible for a reviewed job.
      const ids=columns.filter(f=>f.group==='headers'&&jobs.state(f.id).secondary.length).map(f=>f.id);
      if(ids.length){
        const names=ids.flatMap(id=>jobs.state(id).secondary);
        track.summary=null;
        controls.make(track,'Header lookups · '+names.join(', '),ids,true);
      }
      attachLane(track,'source.header','Headers');
      tracks.set('source.header',track);
      for(const f of identities)addField(items,f,depth+1);
      return identities.length;
    }
    function addGroup(parent,group,depth){
      const local=positions.rows(group);
      const hint=group==='script'?'Input, output and witness scripts':'';
      const items=branch(parent,group,depth,titles[group],local.length,hint);
      let total=local.length;
      if(group==='blocks'){
        total+=addHeaders(items,depth+1);
        for(const source of positions.rows('sources'))addField(items,source,depth+1);
      }
      for(const field of local)addField(items,field,depth+1);
      for(const child of levels[group]||[])total+=addGroup(items,child,depth+1);
      for(const id of new Set(columns.filter(f=>f.child?.parent===group).map(f=>f.group)))
        total+=addGroup(items,id,depth+1);
      if(group==='blocks')for(const source of positions.rows('sources-after'))addField(items,source,depth+1);
      return summarize(group,total);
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
      // Leave old placement records intact, but keep the two inherited rows
      // attached to their source, even when a former field was moved.
      positions.arrange(columns.filter(f=>f.group!=='headers'&&f.id!=='source.block'),categories);
      controls.ranges.sync(columns);
      addGroup(content,'blocks',0);
      for(const cat of categories)if(!cat.parent)addCategory(content,cat,0);
      for(const [id,branch] of branches){
        // Count the header source once in Blocks. Its children never mask
        // Raw Blocks or take part in a group Arm, Live or range operation.
        if(id==='headers')continue;
        const children=[...branch.items.querySelectorAll('[data-track-id]:not([data-inherited])')].map(n=>n.dataset.trackId);
        if(children.length){
          // Keep source retention out of field batches, even if the Raw
          // row was moved into a custom category in an earlier version.
          const ids=children.filter(key=>key!=='source.header'&&key!=='source.block');
          if(id==='blocks'&&columns.some(f=>f.id==='source.block')){
            branch.armIds=['source.block'];
            branch.fieldIds=ids;
            branch.row.dataset.trackId='source.block';
            branch.row.dataset.sourceField='block';
            tracks.set('source.block',{row:branch.row,definition:{id:'table.source.block',name:'Full blocks',tableTrack:true,coverage:[]}});
            children.push('source.block');
          }
          if(ids.length||branch.armIds)controls.make(branch,branch.toggle.textContent,branch.armIds||ids,true);
          else branch.controlIds=[];
          branch.layerIds=children;
          const hint=branch.lane.querySelector('span');
          if(hint){branch.toggle.title+=' · '+hint.textContent;hint.remove();}
          attachLane(branch,id==='blocks'?'source.block':'group.'+id,branch.toggle.textContent);
          branch.definition.group=true;
          disclose(id,expanded.has(id));
        }
      }
      lookupTracks?.mount(content);
      addSaved(content);
      host.replaceChildren(content);host.hidden=false;
      if(active){
        const key=active.dataset;
        const row=tracks.get(key.trackId)?.row||branches.get(key.trackGroup)?.row;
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
      const states=new Map(columns.map(f=>[f.id,jobs.state(f.id)]));
      for(const branch of branches.values())if(branch.arm)controls.sync(branch,states);
      const colors=positions.colors([...tracks.keys()]);
      for(const [id,track] of tracks){
        track.definition.color=colors.get(id);
        track.row.style.setProperty('--tf-color',track.definition.color);
      }
      const headers=tracks.get('source.header');
      if(headers){
        const {coverage,mode}=jobs.headerView();
        const through=coverage[0]?.to;
        const status=through==null?'No verified headers':'Verified through block '+count(through);
        headers.row.dataset.state=coverage.length?'ready':'empty';
        headers.mode.textContent=mode||(through==null?'Table':count(through));
        headers.definition.epoch=epoch;
        headers.definition.coverage=coverage.map(span);
        headers.definition.status=[mode,status,'Manage header sync in Gateway status.'].filter(Boolean).join(' · ');
        headers.mode.title=headers.definition.status+' · View in Table';
        headers.mode.setAttribute('aria-label',headers.mode.title);
      }
      const {book,current,selected,runs}=model;
      const matching=runs.filter(r=>r.covered&&r.mode==='fields'&&r.book===book.fingerprint);
      for(const f of columns){
        const track=tracks.get(f.id);
        if(!track)continue;
        const {row,definition,manage}=track;
        const state=states.get(f.id);
        if(f.headerIdentity){
          // Saved formulas, lookup files and estimates never extend this
          // prefix. A rollback or missing verification clears it immediately.
          definition.epoch=epoch;
          definition.coverage=headers.definition.coverage;
          definition.status=headers.definition.status;
          row.dataset.state=headers.row.dataset.state;
          if(manage){
            const saved=current.state==='ready';
            manage.textContent=saved?'Saved':
              ({loading:'Checking…',stale:'Stale',damaged:'Damaged',unavailable:'Unavailable'})[current.state]||'Save copy…';
            manage.title='Optional saved Block hash index · '+(saved?range(current.from,current.to):current.state);
            manage.setAttribute('aria-label',manage.title);
            manage.dataset.indexState=current.state;
          }
          if(selected&&f.member&&fieldKey(f.member)===fieldKey(selected))row.dataset.selected='true';
          else delete row.dataset.selected;
          continue;
        }
        controls.sync(track,states);
        definition.armed=state.armed;
        definition.pending=[...state.saved];
        definition.local=controls.ranges.local(f.id);
        definition.running=state.busy||state.following?state:null;
        definition.epoch=epoch;
        definition.status=state.message;
        if(f.locator&&!definition.running)definition.status=win.GatewayLocators.describe(state.locatorInfo);
        if(f.id==='blocks.transaction_count'&&rawRanges.length)
          definition.status='Included with Blocks. Extract to retain counts independently.';
        let ranges=state?.verifiedCoverage||state?.coverage||[];
        if(f.id==='source.block'&&rawRanges.length){
          ranges=win.GatewayIndexTimeline.normalizeRanges([...ranges,...rawRanges]);
          definition.status='Raw blocks retained by Gateway. Open a block to verify its complete bytes.';
        }
        if(f.group!=='headers'&&f.member&&matching.length){
          // A whole-book run can include rows before a formula's starting
          // block. Those rows have no value for this particular field.
          const start=state.historyFrom;
          const eligible=start==null?matching:matching.filter(r=>r.from<=start&&r.to>=start).map(r=>({...r,from:start}));
          ranges=[...ranges,...eligible.filter(r=>r.verified)];
          definition.pending.push(...eligible.filter(r=>!r.verified));
        }
        row.dataset.state=ranges.length?'ready':'empty';
        if(selected&&f.member&&fieldKey(f.member)===fieldKey(selected))row.dataset.selected='true';
        else delete row.dataset.selected;
        definition.coverage=ranges.map(span);
      }
      for(const branch of branches.values()){
        if(!branch.definition||branch===headers)continue;
        if(!branch.controlIds)continue;
        const summary=combine(branch.controlIds);
        const d=branch.definition;
        d.epoch=epoch;
        const summaryLayers=layerSummary(branch.layerIds.map(id=>{
          const field=tracks.get(id).definition;
          return {id,name:field.layerName||field.name,color:field.color,coverage:field.coverage,armed:field.armed};
        }));
        Object.assign(d,summaryLayers);
        d.coverage=summary.full.map(span);d.partial=summary.partial;
        if(!branch.controlIds.length)continue;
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
      const signature=JSON.stringify([book.fingerprint,book.hidden,win.GatewayChildTracks?.revision(),source,workbook.secondary?.()?.definitions]);
      if(structure!==signature||changedFields){
        structure=signature;
        columns=catalogue(book,workbook.secondary?.()?.definitions);
        for(const f of columns)if(f.child)titles[f.group]=f.child.name;
        jobs?.sync(columns);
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
      locatorState:id=>jobs?.state(id),openLocator:track=>locatorPanel?.open(track),
      storedBlocks,rawTrack:jobs?.rawTrack,headerFields:jobs?.headerFields,tip:controls.tip,stats:controls.stats,review:controls.review,stop:controls.stop,control:controls.control
    });
    return {draw,show,update,reveal,markedRange,viewRange,refresh:()=>jobs?.refresh(),replayed:revision=>jobs?.replayed(revision)};
  }
  win.GatewayTableTimeline={mount,catalogue,layerSummary};
})(typeof window==='undefined'?globalThis:window);
