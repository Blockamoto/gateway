'use strict';
window.GatewayWorkspaceResources=(()=>{
  function mount({document:doc,explorer,timeline,status,inspect,onNavigate,onResolved,refresh,notify}){
    const deleteReceipts=new Map();let indexHealthy=true;
    const lifetime=new AbortController();
    const listen=(target,type,handler)=>target.addEventListener(type,handler,{signal:lifetime.signal});
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    // These panels are projections of shared status, not request owners.
    const details={panel:el('section',undefined,'workspace-resource-panel'),saved:null};
    details.panel.id='workspace-resource-overview';
    explorer.addPane('overview','Resource',details.panel);
    explorer.registerView('overview',{deactivate:()=>{details.saved=null;}});
    const indexes={panel:el('section',undefined,'workspace-indexes-panel')};
    indexes.panel.id='workspace-indexes-panel';
    explorer.addToolPane('indexes','Overview',indexes.panel,{onSelect:()=>onNavigate('indexes.gateway')});
    const services=new Map();
    for(const [name,label]of [['peers','Peers'],['settings','Settings']]){const panel=el('section',undefined,'workspace-service-panel');panel.id='workspace-'+name+'-panel';const record={name,panel,frame:null,revision:0,visible:false,section:null};services.set(name,record);explorer.addToolPane(name,label,panel,{onSelect:()=>onNavigate(name+'.gateway')});}
    const sparseBar=el('div',undefined,'workspace-sparse-setting');
    const sparse=el('input'),sparseLabel=el('label','Keep blocks I visit'),sparseNote=el('span');
    sparse.type='checkbox';sparse.id='workspace-sparse-indexing';
    sparseNote.id='workspace-sparse-note';sparseNote.setAttribute('role','status');
    sparse.setAttribute('aria-describedby',sparseNote.id);
    sparseLabel.prepend(sparse);sparseBar.append(sparseLabel,sparseNote);
    services.get('settings').panel.append(sparseBar);
    let savingSparse=false,sparseError='';
    function showSparse(){
      const policy=timeline.sparseState?.();
      sparse.disabled=savingSparse||!policy||policy.disabled;
      sparse.indeterminate=!savingSparse&&!!policy?.error;
      if(!savingSparse)sparse.checked=!!policy?.enabled;
      const note=savingSparse?'Saving...':sparseError||policy?.error||
        'Save blocks opened in Table or the timeline for offline use. Turning this off keeps previously saved blocks.';
      if(sparseNote.textContent!==note)sparseNote.textContent=note;
    }
    showSparse();
    listen(doc,'gateway:raw-policy',showSparse);
    sparse.onchange=async()=>{
      const enabled=sparse.checked;
      savingSparse=true;sparseError='';showSparse();
      try{await timeline.setSparse(enabled);await refresh();}
      catch(error){sparseError=error.message;}
      finally{savingSparse=false;showSparse();}
    };
    function serviceState(record,visible){record.visible=visible;record.revision++;if(record.frame)record.frame.contentWindow.postMessage({type:'gateway:workspace-service-state',visible,revision:record.revision,section:record.section},doc.defaultView.location.origin);}
    listen(doc.defaultView,'gateway:workspace-tab',event=>{for(const record of services.values())if(record.visible&&event.detail.active!==record.name)serviceState(record,false);});
    function openService(name,options={}){explorer.cancelResource?.();const record=services.get(name);if(!record)return;record.section=options.section||null;explorer.setTab(name,false);serviceState(record,true);if(!record.frame){const frame=el('iframe',undefined,'workspace-service-frame');frame.title=(name==='peers'?'Peers':'Settings')+' workspace';const params=new URLSearchParams({resolve:name+'.gateway','workspace-panel':name,panelRevision:String(record.revision)});if(record.section)params.set('panelSection',record.section);frame.src='/?'+params;listen(frame,'load',()=>serviceState(record,explorer.state().active===name));record.frame=frame;record.panel.append(frame);}onResolved(name+'.gateway',{state:'workspace'});}
    listen(doc.defaultView,'message',event=>{if(event.origin!==doc.defaultView.location.origin)return;const record=[...services.values()].find(item=>item.frame?.contentWindow===event.source);if(!record||!record.visible||explorer.state().active!==record.name||event.data?.revision!==record.revision)return;if(event.data.type==='gateway:workspace-service-navigate'){const address=event.data.address;if(typeof address==='string'&&address.length<=1024&&!/[\x00-\x1f]/.test(address))onNavigate(address);}if(event.data.type==='gateway:workspace-service-shortcut'){const layout=doc.getElementById('index-timeline')?.gatewayPanelLayout;if(event.data.key==='Escape')layout?.restore();else if(event.data.code==='Backquote')layout?.toggle('inspector');}});
    const runPanel=doc.getElementById('timeline-run-panel');if(runPanel){explorer.addPane('run','Resource',runPanel);listen(doc,'gateway:timeline-run-status',()=>explorer.showResource('run'));}
    const inspectorPanel=doc.getElementById('timeline-inspector-panel');
    const deletePanel=el('section');deletePanel.id='index-delete-controls';deletePanel.hidden=true;inspectorPanel?.prepend(deletePanel);
    const deleteRecord={view:null,generation:0,controllers:new Set()};
    function stopReview(){
      deleteRecord.generation++;
      deleteRecord.view?.teardown();
      deleteRecord.view=null;
      for(const controller of deleteRecord.controllers)controller.abort();
      deleteRecord.controllers.clear();
    }
    function api(record){const generation=record.generation;return async(path,data)=>{const controller=new AbortController();record.controllers.add(controller);try{const response=await fetch(path,{credentials:'same-origin',signal:controller.signal,...(data!==undefined?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)}:{})});let value;try{value=await response.json();}catch{throw Error('Gateway returned an unreadable resource response.');}if(generation!==record.generation)throw new DOMException('Superseded resource','AbortError');if(!response.ok)throw Error(value.error||'Resource unavailable');return value;}finally{record.controllers.delete(controller);}};}
  function mountDelete({root,index,indices,name,api,onDeleted,onInspect,getRange,receipt,onReceipt,autoOpen=false}) {
    const button=(text,action,cls)=>{const node=el('button',text,cls);node.type='button';node.onclick=action;return node;};
    const known=n=>Number.isSafeInteger(n)&&n>=0,number=n=>n.toLocaleString('en-GB');
    let dead=false,serial=0,busy=false,deleting=false;
    const selected=[...new Set(indices?.length?indices:[index])].filter(Boolean);
    const bin=button('',review,'index-delete-button');bin.title='Review deletion of '+name;bin.setAttribute('aria-label',bin.title);bin.innerHTML='<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7"/></svg>';
    const result=el('section',undefined,'index-delete-receipt');result.setAttribute('role','status');result.hidden=true;
    const panel=el('section',undefined,'panel index-delete-review');panel.hidden=true;panel.setAttribute('aria-label','Review index deletion');root.replaceChildren(bin,result,panel);
    function showReceipt(value){if(!value)return;result.hidden=false;result.replaceChildren(el('strong',value.failed?'Deletion not confirmed':value.cleanup_pending?'Index data detached; cleanup pending':'Index deletion complete'),el('p',value.note||'The selected owned scope was removed. Independent sources are preserved.','small'));for(const item of value.items||[]){result.append(el('p',(item.name||item.index)+': '+(item.note||item.status||item.operation||'Processed'),'small'));if(item.range)result.append(el('p','Applied inclusive blocks '+item.range.from+'–'+item.range.to,'small'));rawInventory(item.raw,result);list(result,'Kept',item.retained);}}
    const list=(holder,title,values,links=false)=>{if(!values?.length)return;holder.append(el('h4',title));const ul=el('ul');for(const value of values){const li=el('li',typeof value==='string'?value:[value.name||value.index,value.reason||value.note].filter(Boolean).join(' · '));if(links&&value.index){li.append(button('Open '+(value.name||value.index),()=>onInspect?.(value.index),'text-button'));if(!selected.includes(value.index))li.append(button('Include '+(value.name||value.index),()=>{selected.push(value.index);review();},'text-button'));}ul.append(li);}holder.append(ul);};
    function rawInventory(value,holder){
      if(!value)return;
      const rows=[
        ['Removable loose files',value.removable_files],['Removable loose bytes',value.removable_bytes],
        ['Preserved loose files',value.retained_files],['Preserved loose bytes',value.retained_bytes]
      ];
      // A range can lose coverage while every byte of a shared segment stays on disk.
      const segments=[
        ['Segment-backed bodies',value.segment_bodies],
        ['Logical bytes in selected bodies',value.segment_logical_bytes],
        ['Physical segment bytes kept',value.segment_physical_retained_bytes],
        ['Physical segment bytes marked for removal',value.segment_physical_removed_bytes]
      ];
      if(segments.some(([,count])=>known(count)&&count>0))rows.push(...segments);
      const dl=el('dl',undefined,'kv');
      for(const [label,count] of rows)if(known(count))dl.append(el('dt',label),el('dd',number(count)));
      holder.append(dl);
      list(holder,'Preserved source reasons',Array.isArray(value.retained_reasons)?value.retained_reasons:[]);
    }
    function scopeItem(value,holder){rawInventory(value.raw,holder);if(value.range)holder.append(el('p','Exact inclusive blocks '+(value.range.from??'saved start')+'–'+(value.range.to??'saved end'),'small'));list(holder,'Will be removed',value.scope);list(holder,'Will be kept',value.retained);list(holder,'Dependent saved indexes',value.dependencies,true);list(holder,'Cannot delete yet',value.blockers);list(holder,'Available from independent sources',value.available_sources||value.sources);if(value.operation==='remove_track')holder.append(el('p','Whole deletion removes this custom track definition and its reviewed owned data.','small'));if(value.exists===false&&value.noop!==false)holder.append(el('p',value.operation==='remove_track'?'No owned saved data exists; the selected custom track definition will still be removed.':value.index==='blocks'?'No owned Raw blocks store exists in this scope. Green timeline coverage may still come from shared index sources, cache or external providers; those are preserved.':'No owned saved index data exists in this scope. The track definition remains available.','small'));}
    showReceipt(receipt);if(receipt?.items?.some(item=>item.operation==='remove_track'))bin.hidden=true;
    function sameRange(a,b){
      if(a==null||b==null)return a==null&&b==null;
      return a.from===b.from&&a.to===b.to;
    }
    function matchesScope(value,range,reviewed){
      if(!sameRange(value?.range,range)||!Array.isArray(value?.items)||value.items.length!==selected.length)return false;
      const remaining=new Set(selected);
      return value.items.every(item=>{
        if(!remaining.delete(item?.index)||!item.operation)return false;
        if(!reviewed)return true;
        const prior=reviewed.find(row=>row.index===item.index);
        return prior?.operation===item.operation&&sameRange(prior.range,item.range);
      });
    }
    async function review(){if(busy)return;busy=true;bin.disabled=true;panel.hidden=false;panel.replaceChildren(el('p','Checking the exact saved-data scope…','small'));const ticket=++serial;try{const range=getRange?.(),query=new URLSearchParams();for(const id of selected)query.append('index',id);if(range?.from!==undefined)query.set('from',String(range.from));if(range?.to!==undefined)query.set('to',String(range.to));const value=await api('/api/v1/index/delete?'+query);if(dead||ticket!==serial)return;
      if(!matchesScope(value,range))throw Error('The review does not match the selected indexes and range. Review the selection again.');
      panel.replaceChildren(el('h3','Delete '+(selected.length>1?selected.length+' selected indexes':value.name||name)+' index data?'),el('p',value.note||'Only the reviewed scope is removed. Custom track removal and retained independent sources are listed below.','small'));
      const items=value.items;if(items.length>1){for(const item of items){const section=el('section');section.append(el('h4',item.name||item.index));scopeItem(item,section);panel.append(section);}list(panel,'Cannot delete yet',value.blockers);}else scopeItem(items[0],panel);
      const actions=el('div',undefined,'actions');
      const keep=button('Keep index',()=>{if(busy)return;serial++;panel.hidden=true;bin.focus();});
      actions.append(keep);
      if(value.ready&&value.review_id&&items.some(item=>item.operation==='remove_track'||item.noop===false||item.noop===undefined&&item.exists!==false)){
        const confirm=button('Delete selected scope',async()=>{
          if(busy||dead||ticket!==serial)return;
          busy=deleting=bin.disabled=keep.disabled=confirm.disabled=true;
          const pending=el('p','Deletion submitted. Waiting for confirmation…','small');
          pending.setAttribute('role','status');panel.append(pending);
          const scope=range?'blocks '+(range.from??'saved start')+'–'+(range.to??'saved end'):'the reviewed scope';
          const unconfirmed=reason=>({failed:true,indices:[...selected],...(range?{range}:{}),
            note:reason+' The request covered '+scope+'. Check saved coverage and review the exact scope again before retrying.'});
          // Closing the inspector can cancel the read after the server commits.
          // Never show an earlier success as the result of this submission.
          result.hidden=true;
          onReceipt?.(unconfirmed('No confirmation was recorded.'));
          try{
            let removed;
            try{
              removed=await api('/api/v1/index/delete',{indices:selected,...(range?{range}:{}),review_id:value.review_id});
              if(removed?.deleted!==true||!matchesScope(removed,range,items)){
                throw Error('The response did not confirm the reviewed deletion.');
              }
            }catch(error){
              if(dead||ticket!==serial)return;
              const failed=unconfirmed(error.message);
              keep.textContent='Close review';
              showReceipt(failed);onReceipt?.(failed);
              panel.append(el('p',failed.note,'small bitmap-validation-issue'));
              return;
            }
            if(dead||ticket!==serial)return;
            showReceipt(removed);onReceipt?.(removed);panel.hidden=true;
            // Refreshing the panels cannot change an acknowledged operation.
            try{await onDeleted?.(selected,removed);}
            catch{
              if(!dead&&ticket===serial)result.append(el('p','Status refresh failed. Reopen the overview to check current coverage.','small bitmap-validation-issue'));
            }
          }finally{
            busy=deleting=false;
            if(!dead){pending.remove();bin.disabled=keep.disabled=false;}
          }
        });
        confirm.className='danger';actions.append(confirm);
      }
      panel.append(actions);
    }catch(error){if(!dead&&ticket===serial)panel.replaceChildren(el('p',error.message,'small bitmap-validation-issue'));}finally{if(!dead){busy=false;bin.disabled=false;}}}
    const rangeChanged=()=>{if(panel.hidden)return;if(deleting){if(!panel.querySelector('.delete-range-pending'))panel.append(el('p','Deletion was already submitted for its reviewed scope. New marks apply only to later actions.','small delete-range-pending'));return;}serial++;panel.replaceChildren(el('p','The global In/Out scope changed. Review the new exact deletion scope before confirming.','small'));};root.ownerDocument.addEventListener('gateway:timeline-range-changed',rangeChanged);
    if(autoOpen)Promise.resolve().then(review);
    return {review,teardown(){dead=true;serial++;root.ownerDocument.removeEventListener('gateway:timeline-range-changed',rangeChanged);root.replaceChildren();}};
  }
    const friendly=id=>(status()?.definitions||[]).find(item=>item.id===id)?.name||id;
    const hiddenIndex=id=>!(status()?.definitions||[]).some(item=>item.id===id);
    function deletionRange(){const marks=timeline.getGlobalMarks?.();return marks?.in||marks?.out?{...(marks.in?{from:marks.in.height}:{}),...(marks.out?{to:marks.out.height}:{})}:undefined;}
    function showIndexDelete(id,name=id,options={}){const ids=[...new Set(options.indices?.length?options.indices:id?[id]:[])].filter(id=>!hiddenIndex(id)),key=[...ids].sort().join(',');stopReview();deletePanel.hidden=!ids.length;if(!ids.length)return;let receipt=deleteReceipts.get(key);if(!receipt)try{receipt=JSON.parse(doc.defaultView.sessionStorage.getItem('gateway.index.delete-receipt.'+key)||'null');}catch{}deleteRecord.view=mountDelete({root:deletePanel,index:id,indices:ids,name,api:api(deleteRecord),getRange:deletionRange,receipt,autoOpen:options.autoOpen,onInspect:target=>inspect(target),onReceipt:value=>{deleteReceipts.set(key,value);try{doc.defaultView.sessionStorage.setItem('gateway.index.delete-receipt.'+key,JSON.stringify(value));}catch{}},onDeleted:async(removed)=>{const completedAt=deleteRecord.generation;await refresh?.();for(const target of removed)if((status()?.definitions||[]).some(d=>d.id===target))timeline.setConsumerOptions?.(target,{armed:false,live:false});if(completedAt!==deleteRecord.generation||explorer.state().active!=='inspector')return;if(ids.length===1&&(status()?.definitions||[]).some(d=>d.id===id))inspect(id);else{timeline.select('');showIndexDelete(null,name,{indices:ids});}const mountedAt=deleteRecord.generation;if(mountedAt!==deleteRecord.generation||explorer.state().active!=='inspector')return;const receipt=deletePanel.querySelector('.index-delete-receipt');doc.defaultView.requestAnimationFrame(()=>doc.defaultView.requestAnimationFrame(()=>{if(mountedAt===deleteRecord.generation&&explorer.state().active==='inspector'&&receipt?.isConnected&&receipt.getClientRects().length)receipt.scrollIntoView({block:'nearest'});}));}});}
    function deleteSelection(ids){ids=ids?.filter(id=>!hiddenIndex(id));if(!ids?.length)return;explorer.setTab('inspector');showIndexDelete(ids.length===1?ids[0]:null,ids.length===1?friendly(ids[0]):ids.length+' selected indexes',{indices:ids,autoOpen:true});}
    function renderFeatures(record){
      const model=window.GatewayExplorerFeatures;if(!model)return;
      let box=record.panel.querySelector('.explorer-features');if(!box){box=el('section',undefined,'panel explorer-features');box.id='explorer-feature-checklist';box.append(el('h2','Explorer feature checklist'),el('p','These are read-only availability indicators, not the index Live-follow switches. Opening this page does not download blocks, scan history or start an index.','feature-read-only'),el('p','','feature-observation'),el('div',undefined,'feature-list'));record.panel.append(box);record.featureSignature=null;}
      const value=status()||{},observation=value.observation,at=observation?.details_observed_at||value.timeline?.observed_at;
      // Use the same elapsed time as the coverage rows even if the system
      // clock moved. Older snapshots may only have an observation timestamp.
      const elapsed=window.GatewayIndexProgress?.detailsAgeSeconds?.(observation)??
        (at?Math.max(0,Math.floor((Date.now()-Date.parse(at))/1000)):null);
      const note=box.querySelector('.feature-observation');
      const text=Number.isFinite(elapsed)?
        'Coverage and provider details observed '+elapsed+(elapsed===1?' second ago':' seconds ago')+(observation?.details_refreshing?' · refreshing.':'.')+' Each answer is checked again when opened.':
        'Waiting for a coverage and provider observation. Unknown data is not treated as ready.';
      if(note.textContent!==text)note.textContent=text;
      const rows=model.project(value),signature=JSON.stringify(rows);if(record.featureSignature===signature)return;record.featureSignature=signature;
      const focus=doc.activeElement?.dataset.featureInspect,list=box.querySelector('.feature-list');list.replaceChildren();
      for(const row of rows){const article=el('article',undefined,'explorer-feature');article.dataset.feature=row.id;article.dataset.state=row.state;article.append(el('h3',row.name));const symbol=['ready','snapshot','scoped'].includes(row.state)?'✓ ':row.state==='on-demand'?'↗ ':row.state==='unavailable'?'— ':'○ ';article.append(el('span',symbol+(model.labels[row.state]||row.state),'feature-state'));
        for(const [label,text]of [['Needs',row.need],['On demand',row.onDemand],['Scope',row.detail]]){const line=el('p');line.append(el('span',label+': ','feature-requirement-label'),el('span',text));article.append(line);}
        const owner=row.index;
        if(owner&&(value.definitions||[]).some(d=>d.id===owner)){const button=el('button','Inspect '+friendly(row.index),'text-button');button.type='button';button.dataset.featureInspect=row.id;button.onclick=()=>inspect(owner);article.append(button);}list.append(article);
      }
      if(focus)list.querySelector('[data-feature-inspect="'+focus+'"]')?.focus();
    }
    const progressNumber=n=>Number.isSafeInteger(n)&&n>=0?n.toLocaleString('en-GB'):'Unknown';
    function percentage(value,completed,total){
      if(completed===0)return '0%';if(completed===total)return '100%';
      if(value<.1)return '<0.1%';if(value>99.9)return '>99.9%';
      return value.toLocaleString('en-GB',{maximumFractionDigits:1})+'%';
    }
    function progressMetric(kind,name){
      const group=el('section',undefined,'index-progress-metric');group.dataset.progressKind=kind;
      const heading=el('div',undefined,'index-progress-metric-heading'),label=el('span','','index-progress-label'),value=el('strong','','index-progress-value');heading.append(label,value);
      const progress=el('progress',undefined,'index-progress-bar');progress.setAttribute('role','progressbar');
      const unknown=el('div',undefined,'index-progress-unknown');unknown.setAttribute('aria-hidden','true');
      const counts=el('p','','index-progress-counts'),statusLabel=el('p','','index-progress-status'),explanation=el('details',undefined,'index-progress-explanation'),summary=el('summary'),detail=el('p','','index-progress-detail');explanation.append(summary,detail);group.append(heading,progress,unknown,counts,statusLabel,explanation);
      return {element:group,update(model,currentName=name){
        const known=model?.known===true&&Number.isFinite(model.percent)&&model.percent>=0&&model.percent<=100&&Number.isSafeInteger(model.completed)&&model.completed>=0&&Number.isSafeInteger(model.total)&&model.total>0&&model.completed<=model.total;
        group.dataset.progressKnown=String(known);group.dataset.progressState=model?.state||'unknown';
        label.textContent=model?.label||(kind==='run'?'Run window':'Indexed coverage');
        value.textContent=known?(model.percentageText||percentage(model.percent,model.completed,model.total)):'Unknown';
        statusLabel.textContent=model?.statusLabel||(known?'Recorded snapshot':'Status unavailable');
        summary.textContent=known?(kind==='run'?'Run details':'Coverage details'):'Why unavailable';
        counts.hidden=!known;progress.hidden=!known;unknown.hidden=known;
        if(known){
          progress.max=model.total;progress.value=model.completed;progress.setAttribute('aria-valuemin','0');progress.setAttribute('aria-valuemax',String(model.total));progress.setAttribute('aria-valuenow',String(model.completed));
          const scope=Number.isSafeInteger(model.from)&&Number.isSafeInteger(model.to)?' · blocks '+progressNumber(model.from)+'–'+progressNumber(model.to):'';
          counts.textContent=progressNumber(model.completed)+' of '+progressNumber(model.total)+' blocks'+scope;
          progress.setAttribute('aria-label',currentName+' · '+label.textContent);progress.setAttribute('aria-valuetext',value.textContent+'. '+statusLabel.textContent+'. '+counts.textContent+'. '+(model.detail||''));
        }else{
          for(const attr of ['value','max','aria-valuemin','aria-valuemax','aria-valuenow','aria-valuetext','aria-label'])progress.removeAttribute(attr);
          counts.textContent='';
        }
        detail.textContent=[model?.detail||'Waiting for trustworthy local coverage and a defined target.',model?.note].filter(Boolean).join(' ');
      }};
    }
    function renderIndexes(record){
      const value=status()||{},definitions=value.definitions||[];
      let box=record.panel.querySelector('.workspace-index-progress');
      if(!box){box=el('section',undefined,'workspace-index-progress');box.setAttribute('aria-label','Indexes and progress');record.panel.append(box);record.indexRows=new Map();}
      const entries=record.indexRows,ids=new Set(definitions.map(d=>d.id));
      for(const [id,entry]of entries)if(!ids.has(id)){entry.article.remove();entries.delete(id);}
      let empty=box.querySelector('.workspace-index-progress-empty');
      if(!definitions.length){if(!empty){empty=el('p','Waiting for local index status.','small muted workspace-index-progress-empty');box.append(empty);}return;}
      empty?.remove();
      for(const [position,definition]of definitions.entries()){
        const id=definition.id,name=definition.name||friendly(id);
        let entry=entries.get(id);
        if(!entry){
          const article=el('article',undefined,'workspace-index-progress-row'),heading=el('div',undefined,'workspace-index-progress-heading'),title=el('h2',name);
          article.dataset.index=id;article.dataset.indexProgress=id;
          const inspectButton=el('button','Inspect','text-button');inspectButton.type='button';inspectButton.dataset.indexInspect=id;inspectButton.onclick=()=>inspect(id);heading.append(title,inspectButton);
          const coverage=progressMetric('coverage',name),run=progressMetric('run',name),noRun=el('p','No current run.','index-progress-no-run');run.element.hidden=true;
          const notes=el('details',undefined,'index-progress-notes'),notesLabel=el('summary'),notesText=el('p');notes.append(notesLabel,notesText);notes.hidden=true;
          article.append(heading,coverage.element,run.element,noRun,notes);entry={article,title,inspectButton,coverage,run,noRun,notes,notesLabel,notesText};entries.set(id,entry);
        }
        if(box.children[position]!==entry.article)box.insertBefore(entry.article,box.children[position]||null);
        const model=window.GatewayIndexProgress?.describe(definition,value,{healthy:indexHealthy})||{coverage:{known:false,label:'Indexed coverage',state:'unavailable',detail:'Progress information is unavailable.'},run:{known:false,label:'Run window',state:'unavailable',detail:'Run information is unavailable.'}};
        const verification=[...new Set((value.instances||[]).filter(item=>item.definition===id&&item.verification&&item.verification!=='selected_chain').map(item=>item.verification))];
        // Compare the small display model, leaving open details and focused
        // controls untouched when polling returns the same observation.
        const signature=JSON.stringify([name,indexHealthy,model,definition.locked,definition.lock_reason,verification]);
        if(signature===entry.signature)continue;
        entry.title.textContent=name;entry.inspectButton.setAttribute('aria-label','Inspect '+name);
        entry.coverage.update(model.coverage,name);entry.run.element.hidden=!model.run;entry.noRun.hidden=!!model.run;entry.noRun.textContent=indexHealthy?'No current run.':'Run status unavailable.';
        if(model.run)entry.run.update(model.run,name);
        entry.notes.hidden=!definition.locked&&!verification.length;entry.notesLabel.textContent=definition.locked?'Index unavailable':'Verification details';
        entry.notesText.textContent=[...(definition.locked?[definition.lock_reason||'This index is unavailable.']:[]),...(verification.length?['Verification: '+verification.join(', ')+'.']:[])].join(' ');
        entry.signature=signature;
      }
    }
    // Saved work and coverage share the workspace poll. Updating their rows
    // must not navigate, change history or restart the active resource.
    function renderSaved(){
      const saved=details.saved;
      if(!saved)return;
      const value=status();
      let lines;
      if(!indexHealthy)lines=['Status unavailable. Waiting for the next update.'];
      else if(!value)lines=['Loading…'];
      else if(value.errors?.some(error=>String(error).startsWith(saved.activity?'queue:':'blocks:'))){
        lines=[saved.activity?'Work queue unavailable.':'Saved coverage unavailable.'];
      }else if(saved.activity){
        const jobs=value.jobs?.length?value.jobs:value.job?.id?[value.job]:[];
        lines=jobs.slice(0,50).map(job=>{
          const committed=Number.isSafeInteger(job.height)&&job.height>=(job.from??0);
          const progress=committed?'Committed through '+job.height:'No confirmed checkpoint';
          return friendly(job.index)+' · '+(job.state||'unknown')+' · '+progress;
        });
        if(!lines.length)lines.push('No saved work to show.');
      }else{
        lines=(value.instances||[]).map(instance=>{
          const ranges=(instance.coverage||[]).map(r=>r.from+'–'+r.to).join(', ');
          return friendly(instance.definition)+' · '+(ranges||'Coverage unknown');
        });
        if(!lines.length)lines.push('No saved coverage to show.');
      }
      if(lines.length===saved.lines.length&&lines.every((line,i)=>line===saved.lines[i]))return;
      saved.lines=lines;
      saved.body.replaceChildren(...lines.map(line=>el('p',line,'small')));
    }
    function overview(address){
      const home=['.gateway','home.gateway','gateway.gateway','indexes.gateway'].includes(address);
      const record=home?indexes:details;
      if(home){explorer.cancelResource?.();explorer.setTab('indexes',false);}
      else{explorer.showResource('overview');details.saved=null;}
      if(address==='bitcoin.gateway'){
        const welcome=el('section',undefined,'details-welcome');
        const actions=el('div',undefined,'details-start-actions');
        const genesis=el('button','Open block 0','primary');genesis.type='button';genesis.id='details-genesis';
        genesis.onclick=()=>onNavigate('0.bitcoin');
        const browse=el('button','Browse Table');browse.type='button';
        browse.onclick=()=>doc.getElementById('timeline-index-tab')?.click();
        actions.append(genesis,browse);
        welcome.append(el('div',undefined,'details-illustration'),el('h1','Details'),
          el('p','Choose a block on the timeline or enter a height in the address bar to inspect its transactions, inputs and outputs.'),actions);
        record.panel.replaceChildren(welcome);
      }else record.panel.replaceChildren(el('h1',home?'Overview':'Details'),el('p',home?'Coverage measures saved blocks against a stated local-chain scope. Run progress measures committed blocks in one processing window. Unknown or incomplete evidence has no percentage. Inspect an index for its requirements and controls.':'Use the main address bar to explore resources. Select a track to inspect its saved coverage and controls.','small muted'));
      if(['activity.gateway','storage.gateway','sync.gateway'].includes(address)){
        const activity=address==='activity.gateway',body=el('div');
        record.saved={activity,body,lines:[]};
        record.panel.append(el('h2',activity?'Saved work':'Saved coverage'),body);
        if(!activity)record.panel.append(el('p','Select a track for its saved state, storage inspection and advanced settings. Global provider and cache configuration remains in Settings.','small muted'));
        renderSaved();
      }
      if(home){renderIndexes(record);renderFeatures(record);}onResolved(address,{state:'landing'});
    }
    // Status is shared across tabs. Each landing page reads the latest
    // snapshot when it opens, so hidden panels need no projection or DOM work.
    function renderStatus(includeFeatures){
      if(!details.panel.hidden)renderSaved();
      if(!indexes.indexRows||indexes.panel.hidden)return;
      renderIndexes(indexes);
      if(includeFeatures)renderFeatures(indexes);
    }
    return {
      overview,openService,showIndexDelete,deleteSelection,
      health(ok,{render=true}={}){indexHealthy=ok===true;if(render)renderStatus(false);},
      updateStatus(){renderStatus(true);},
      suspend(){
        stopReview();
        for(const record of services.values())serviceState(record,false);
      },
      teardown(){
        lifetime.abort();
        stopReview();
        details.panel.remove();indexes.panel.remove();deletePanel.remove();
        for(const record of services.values())record.panel.remove();
      }
    };
  }
  return {mount};
})();
