'use strict';
// Columns keep their original scope when moved. Data sources can also have
// independent retention tracks without adding multi-megabyte cells to Table.
(function(win){
  const fieldKey=f=>f.scope+':'+f.name.toLowerCase();
  const count=n=>n.toLocaleString('en-US');
  const range=(from,to)=>from===to?count(from):count(from)+'–'+count(to);
  const span=({from,to})=>({start_height:from,end_height:to});
  const levels={
    blocks:['headers','transactions'],headers:[],
    transactions:['inputs','outputs','script'],inputs:['witnesses'],outputs:[],
    witnesses:[],script:[]
  };
  function catalogue(book){
    const sheet=win.GatewayBitcoinSheet,formulas=win.GatewayBitcoinFormulas;
    const hidden=new Set(book.hidden),all=[...(win.GatewayTableSources?.tracks||[])];
    for(const group of sheet.fieldGroups){
      const scope=group==='headers'?'blocks':group;
      const native=[];
      for(const key of sheet.grids[group]){
        const id=scope+'.'+key;
        if(hidden.has(id))continue;
        const def=formulas.find(scope,key);
        const member=def&&book.fields.find(f=>f.scope===scope&&f.source===def.source);
        native.push({id,group,scope,key,name:sheet.display(key),formula:!!def,member});
      }
      // Mirror the order of Table. Header columns share block scope. A
      // catalogue expression added to the recipe stays on its source track.
      const custom=group==='headers'?[]:book.fields.filter(f=>f.scope===scope&&!formulas.includes(f)&&!hidden.has('custom:'+fieldKey(f)))
        .map(f=>({...f,group,id:'custom:'+fieldKey(f),formula:true,member:f}));
      const firstDerived=native.findIndex(f=>sheet.layout[scope].derived.includes(f.key));
      native.splice(firstDerived<0?native.length:firstDerived,0,...custom);
      all.push(...native);
    }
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
      if(Array.isArray(saved))expanded=new Set(saved.filter(x=>typeof x==='string'));
    }catch{}
    let categories=[];
    const definitions=new WeakMap();
    const positions=win.GatewayTableTrackLayout.create({
      doc,host,node,button,titles,notice:layout.notice,commitCategory:layout.commitCategory,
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
    function storedBlocks(view){
      const revision=JSON.stringify([view?.revision,view?.state,view?.observed_blocks]);
      if(rawRevision===revision)return;
      rawRevision=revision;
      rawRanges=view?.scope==='gateway_retained_raw'&&['complete','partial','rebuilding'].includes(view.state)&&Array.isArray(view.ranges)?
        win.GatewayIndexTimeline.normalizeRanges(view.ranges):[];
      jobs?.storedRaw?.(rawRanges);
      paint();
    }
    const jobs=win.GatewayTableTrackJobs?.create({doc,workbook,change:paint,refresh});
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
      try{win.localStorage.setItem(preference,JSON.stringify([...expanded]));}catch{}
    }
    function disclose(group,on){
      const branch=branches.get(group);
      if(!branch)return;
      if(on)expanded.add(group);else expanded.delete(group);
      branch.toggle.setAttribute('aria-expanded',String(on));
      branch.items.hidden=!on;
      if(branch.canvas)branch.canvas.hidden=on;
      if(branch.hint)branch.hint.hidden=!on;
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
      const toggle=button(null,label,()=>{
        disclose(group,!expanded.has(group));saveDisclosure();redraw();
      },label+' · '+total+(group==='saved'?' saved items':' fields'),'tf-branch-toggle');
      toggle.replaceChildren(node('span',label,'tf-branch-text'));
      const summary=node('small',count(total),'tf-branch-count');
      title.append(toggle,summary);
      if(hint)lane.append(node('span',hint));
      parent.append(items);branches.set(group,{row,toggle,items,summary,title,lane});
      disclose(group,expanded.has(group));
      return items;
    }
    function addField(parent,f,depth,relocated=false){
      const track=makeRow(parent,depth),{row,title}=track;
      row.dataset.trackId=f.id;row.dataset.scope=f.scope;
      if(f.sourceKey)row.dataset.sourceField=f.sourceKey;
      if(f.formula)row.dataset.formula='true';
      if(f.member){row.dataset.tableField=fieldKey(f.member);fields.set(fieldKey(f.member),row);}
      const description=titles[f.group]+' · '+f.name;
      const label=button(null,f.key?.endsWith('_count')&&f.key!=='transaction_count'?f.name+' · count':f.name,()=>{
        showTable();
        if(f.sourceKey)open(true,{long:true});else inspect(f);
      },f.sourceKey?'View saved ranges for '+f.name:'Inspect '+description+(f.formula?' formula':''),'tf-track-name');
      const access=win.GatewayExpressions.access(f.member||f);
      const historyFrom=jobs.state(f.id).historyFrom;
      const hint=access.label+' · '+access.detail;
      const badge=node('span',null,'tf-track-access');
      const glyph=historyFrom==null?'M14 2 4 14h7l-1 8 10-12h-7z':
        'M3 4v6h6M3 10a9 9 0 1 1 2 8M12 7v5l4 2';
      row.dataset.access=historyFrom==null?'on-demand':'history';
      if(historyFrom!=null)row.dataset.historyFrom=String(historyFrom);
      badge.title=hint;badge.setAttribute('role','img');badge.setAttribute('aria-label',hint);
      badge.append(layout.icon([glyph],glyph));
      label.setAttribute('aria-description',hint);
      title.append(positions.grip(f.id,f.name),badge);
      if(f.formula){
        const formula=node('span','ƒx','tf-track-type');
        formula.setAttribute('aria-hidden','true');title.append(formula);
      }
      title.append(label);
      if(relocated){
        const path=node('small',titles[f.group],'tf-origin');
        path.title=description;title.append(path);
      }
      if(f.id==='blocks.block_hash'){
        track.manage=button(null,'Index',()=>open(),'Open Block hash index','tf-track-manage');
        title.append(track.manage);
      }
      controls.make(track,description,[f.id]);
      attachLane(track,f.id,description);
      track.definition.access=hint;
      track.definition.historyFrom=historyFrom;
      tracks.set(f.id,track);
    }
    function addGroup(parent,group,depth){
      const local=positions.rows(group);
      const hint=group==='script'?'Input, output and witness scripts':'';
      const items=branch(parent,group,depth,titles[group],local.length,hint);
      for(const field of local)addField(items,field,depth+1);
      let total=local.length;
      for(const child of levels[group])total+=addGroup(items,child,depth+1);
      const {summary,toggle}=branches.get(group);
      summary.textContent=count(total);
      toggle.setAttribute('aria-label',toggle.title=titles[group]+' · '+total+' fields');
      return total;
    }
    function addCategory(parent,cat,depth){
      const id='category:'+cat.id,rows=positions.rows(id);
      const children=categories.filter(n=>n.parent===cat.id);
      const items=branch(parent,id,depth,cat.name,rows.length,
        !rows.length&&!children.length?'Drop fields here':'');
      const {row,toggle,summary}=branches.get(id);
      row.dataset.trackCategory=cat.id;
      row.dataset.presentationKind='category';
      row.dataset.presentationId=cat.id;
      const heading=toggle.parentElement;
      heading.prepend(positions.grip(id,cat.name));
      heading.append(button(null,'⋯',()=>layout.editCategory(cat.id),'Edit category '+cat.name,'tf-category-edit'));
      for(const f of rows)addField(items,f,depth+1,true);
      let total=rows.length;
      for(const child of children)total+=addCategory(items,child,depth+1);
      summary.textContent=count(total);
      toggle.setAttribute('aria-label',toggle.title=cat.name+' · '+total+' fields');
      return total;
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
    function rebuild(){
      const focus=doc.activeElement,active=host.contains(focus)?focus.closest('.presentation-row'):null;
      const scroll=host.parentElement.scrollTop;
      const content=doc.createDocumentFragment();
      fields.clear();tracks.clear();branches.clear();lanes=[];
      positions.arrange(columns,categories);
      controls.ranges.sync(columns);
      // Keep file retention independent of Arm all on the Blocks group.
      for(const source of positions.rows('sources'))addField(content,source,0);
      addGroup(content,'blocks',0);
      for(const source of positions.rows('sources-after'))addField(content,source,0);
      for(const cat of categories)if(!cat.parent)addCategory(content,cat,0);
      for(const [id,branch] of branches){
        const ids=[...branch.items.querySelectorAll('[data-track-id]')].map(n=>n.dataset.trackId);
        if(ids.length){
          controls.make(branch,branch.toggle.textContent,ids,true);
          branch.hint=branch.lane.querySelector('span');
          attachLane(branch,'group.'+id,branch.toggle.textContent);
          branch.definition.group=true;
          disclose(id,expanded.has(id));
        }
      }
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
      for(const branch of branches.values())controls.sync(branch,states);
      const {book,current,selected,runs}=model;
      const matching=runs.filter(r=>r.covered&&r.mode==='fields'&&r.book===book.fingerprint);
      for(const f of columns){
        const track=tracks.get(f.id);
        if(!track)continue;
        const {row,definition,manage}=track;
        const state=states.get(f.id);
        controls.sync(track,states);
        definition.armed=state.armed;
        definition.pending=[...state.saved];
        definition.local=controls.ranges.local(f.id);
        definition.running=state.busy||state.following?state:null;
        definition.epoch=epoch;
        definition.status=state.message;
        let ranges=state?.coverage||[];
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
        if(manage){
          const ready=current.state==='ready';
          if(ready)ranges=[...ranges,current];
          const status=ready?'Saved':
            ({empty:'Index…',loading:'Checking…',damaged:'Damaged',stale:'Stale',unavailable:'Unavailable'})[current.state]||'Index…';
          manage.textContent=status;
          manage.title=ready?'Open Block hash index · '+range(current.from,current.to):'Open Block hash index';
          row.dataset.state=current.state;
        }else row.dataset.state=ranges.length?'ready':'empty';
        if(selected&&f.member&&fieldKey(f.member)===fieldKey(selected))row.dataset.selected='true';
        else delete row.dataset.selected;
        definition.coverage=ranges.map(span);
      }
      for(const branch of branches.values()){
        if(!branch.definition)continue;
        const summary=combine(branch.controlIds);
        const d=branch.definition;
        d.epoch=epoch;
        d.coverage=summary.full.map(span);d.partial=summary.partial;
        d.armed=branch.row.dataset.armed==='true';
        const armed=branch.controlIds.filter(id=>states.get(id).armed);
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
      const signature=JSON.stringify([book.fingerprint,book.hidden,source,workbook.secondary?.()?.definitions]);
      if(structure!==signature||changedFields){
        structure=signature;
        columns=catalogue(book);
        jobs?.sync(columns);
        rebuild();
      }
      if(source!==lastSource){
        lastSource=source;
        jobs?.refresh();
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
      storedBlocks,rawTrack:jobs?.rawTrack,headerFields:jobs?.headerFields,tip:controls.tip,stats:controls.stats,review:controls.review,stop:controls.stop
    });
    return {draw,show,update,reveal,markedRange,viewRange,refresh:()=>jobs?.refresh(),replayed:revision=>jobs?.replayed(revision)};
  }
  win.GatewayTableTimeline={mount,catalogue};
})(typeof window==='undefined'?globalThis:window);
