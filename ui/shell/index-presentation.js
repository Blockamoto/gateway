(function(global){
  'use strict';
  // Placement is independent of execution. Real controls are supplied by the run transport.
  function flatten(nodes,expanded={}){
    const byParent=new Map();for(const n of nodes){const key=n.parent||'';if(!byParent.has(key))byParent.set(key,[]);byParent.get(key).push(n);}
    const rows=[],seen=new Set();function visit(parent,depth){for(const node of byParent.get(parent)||[]){if(seen.has(node.id))continue;seen.add(node.id);const children=byParent.get(node.id)||[];rows.push({node,depth,hasChildren:children.length>0});if(expanded[node.id]!==false)visit(node.id,depth+1);}}visit('',0);return rows;
  }
  function mount({document:doc,controls,container,api,definitionFor,drawLane,select,afterLayout,getRecipes,getSources,navigate,navigateCollection,onSaved,onBrowse}){
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const label=(text,input)=>{const x=el('label',text);x.append(input);return x;};
    const button=(text,fn)=>{const x=el('button',text);x.type='button';x.addEventListener('click',fn);return x;};
    const details=el('details',undefined,'presentation-editor'),summary=el('summary','Add display group or track');
    const name=el('input');name.type='text';name.maxLength=128;name.placeholder='Name';
    const kind=el('select');for(const [v,t] of [['category','Category or group'],['track','Saved recipe track']]){const o=el('option',t);o.value=v;kind.append(o);}kind.value='category';
    const parent=el('select');parent.setAttribute('aria-label','Display parent');
    const index=el(getRecipes?'select':'input');if(!getRecipes)index.type='text';index.maxLength=256;index.placeholder='Index ID';index.disabled=true;if(getRecipes)index.setAttribute('aria-label','Recipe to add');
    const fields=el('div',undefined,'presentation-fields');fields.append(label('Name',name),label('Type',kind),label('Parent',parent),label(getRecipes?'Saved recipe':'Index ID for a track',index));
    const status=el('p','','presentation-status');status.setAttribute('role','status');status.setAttribute('aria-live','polite');
    let nodes=[],revision=null,busy=false,epoch=0,serial=0,formRevision=0,lanes=[],availability='',expanded=Object.create(null),editing=null,selected=null,dragging=null;
    const add=button('Add to timeline',save),reload=button('Reload display hierarchy',load);add.disabled=true;
    const actions=el('div',undefined,'presentation-actions');actions.append(add,reload);details.append(summary,fields,actions,status);controls.append(details);
    for(const input of [name,index,parent])input.addEventListener('input',()=>{formRevision++;});
    parent.addEventListener('change',()=>{formRevision++;});
    function setKind(){index.disabled=kind.value!=='track';if(getRecipes)index.parentElement.hidden=index.disabled;}
    kind.addEventListener('change',()=>{formRevision++;setKind();});
    let sourceMode=false;
    const availableChoices=()=>sourceMode?(getSources?.()||[]):(getRecipes?.()||[]);
    function recipeOptions(){
      if(!getRecipes)return;
      const previous=index.value,choices=availableChoices(),key=JSON.stringify(choices.map(r=>[r.id,r.name,r.runnable]));
      if(index.dataset.options===key)return;
      index.dataset.options=key;
      const placeholder=el('option',sourceMode?'Choose a source track':'Choose a saved recipe');placeholder.value='';
      const options=choices.map(r=>{
        const option=el('option',r.name+' ('+r.id+')'+(r.runnable===false?' · unavailable for block indexing':''));
        option.value=r.id;option.disabled=r.runnable===false;return option;
      });
      index.replaceChildren(placeholder,...options);index.value=choices.some(r=>r.id===previous)?previous:'';
    }
    if(getRecipes){recipeOptions();setKind();index.addEventListener('change',()=>{formRevision++;const recipe=availableChoices().find(r=>r.id===index.value);if(recipe)name.value=recipe.name;});}
    function parentOptions(){const previous=parent.value||'',choices=[['','Root']];for(const row of flatten(nodes,{}).filter(row=>row.node.kind==='category'))choices.push([row.node.id,'— '.repeat(Math.min(row.depth,8))+row.node.name+' ('+row.node.kind+')']);
      if(previous&&!choices.some(([id])=>id===previous))choices.push([previous,'Previous parent unavailable: '+previous]);
      parent.replaceChildren(...choices.map(([id,title])=>{const o=el('option',title);o.value=id;return o;}));parent.value=previous;}
    // Bottles are projections of the saved recipe. They share its checked
    // heights, including checked-empty blocks, and have no separate run state.
    function recipeIds(){
      return [...new Set(nodes.filter(n=>n.kind==='track'&&definitionFor(n.index)?.savedRecipe).map(n=>n.index))];
    }
    function paint(){
      for(const {node,canvas,child,parentCanvas} of lanes){
        const d=definitionFor(node.index);
        if(!d||d.locked)continue;
        if(!child){drawLane(canvas,d);continue}
        // Every child has exactly the parent's horizontal scale and coverage.
        // Copy once per lane rather than binning a large sparse map per bottle.
        canvas.width=parentCanvas.width;canvas.height=parentCanvas.height;
        if(canvas.width&&canvas.height)canvas.getContext?.('2d')?.drawImage(parentCanvas,0,0);
        for(const key of ['kind','axis','from','to','containingHeight','local','scanHeight']){
          if(parentCanvas.dataset[key]===undefined)delete canvas.dataset[key];
          else canvas.dataset[key]=parentCanvas.dataset[key];
        }
        canvas.title=child.label+' · Shared recipe coverage. '+(parentCanvas.title||'');
        canvas.setAttribute('aria-label',canvas.title);
      }
    }
    const openCollections=new Set();
    function appendCollection(items,node,depth,child,parentCanvas){
      const key=JSON.stringify([node.id,child.id,...(child.path||[])]);
      const fields=global.GatewayCollections?.childrenOf?.(child)||[];
      const isOpen=openCollections.has(key);
      items.push(collectionRow(node,depth,child,parentCanvas,key,isOpen,fields.length>0));
      if(isOpen)for(const field of fields)appendCollection(items,node,depth+1,field,parentCanvas);
    }
    function collectionRow(node,depth,child,parentCanvas,key,isOpen,hasFields){
      const row=el('div',undefined,'presentation-row presentation-collection');
      row.dataset.recipeId=node.index;row.dataset.collection=child.id;
      row.dataset.collectionKey=key;
      if(child.path)row.dataset.fieldPath=child.path.join('.');
      const head=el('div',undefined,'presentation-heading');
      head.style.setProperty?.('--presentation-indent',Math.min(depth,8)*10+'px');
      const open=()=>global.dispatchEvent(new global.CustomEvent('gateway:show-collection',{detail:{recipeId:node.index,collection:child.id,label:child.label,...(child.opcode?{opcode:true}:{}),recipeTitle:node.name,...(child.path?{path:child.path}:{})}}));
      const choose=button('',open);choose.className='presentation-collection-select';
      const label=child.label||child.name||child.id;
      if(hasFields){
        const toggle=button('›',()=>{
          if(isOpen)openCollections.delete(key);else openCollections.add(key);
          render();afterLayout?.();
          [...container.children].find(r=>r.dataset.collectionKey===key)?.querySelector('.presentation-toggle')?.focus({preventScroll:true});
        });
        toggle.className='timeline-group-toggle presentation-toggle';
        toggle.setAttribute('aria-expanded',String(isOpen));
        toggle.setAttribute('aria-label',(isOpen?'Collapse ':'Expand ')+label);
        head.append(toggle);
      }
      choose.setAttribute('aria-label','Show '+label+' from '+node.name+' in Table');
      choose.title=label+' · Open in Table. Arm and Live are shared with '+node.name+'. Coverage shows checked blocks, even with no matches.';
      choose.innerHTML='<svg aria-hidden="true" viewBox="0 0 20 20" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M7 2h6M8 2v4l-3 4v6q0 2 2 2h6q2 0 2-2v-6l-3-4V2M5 11h10"/><path d="m10 12 1.5 2L10 16l-1.5-2Z" fill="currentColor" stroke="none"/></svg>';
      choose.append(el('span',label));
      if(child.level)choose.append(el('small',child.level));
      head.append(choose);
      const lane=el('div',undefined,'presentation-lane'),canvas=el('canvas');
      canvas.setAttribute('role','img');lane.append(canvas);
      lane.addEventListener('click',event=>{navigateCollection?.(event.clientX);open()});
      row.append(head,lane);lanes.push({node,canvas,child,parentCanvas});
      return row;
    }
    function availabilityKey(){return JSON.stringify(nodes.filter(n=>n.kind==='track').map(n=>{const d=definitionFor(n.index);return [n.index,!!d,!!d?.locked,d?.validated,d?.runnable,d?.revision];}));}
    function openNode(node){sourceMode=!!getSources?.().some(d=>d.id===node.index);editing=selected=node.id;formRevision++;name.value=node.name;kind.value=node.kind;kind.disabled=true;setKind();recipeOptions();if(getRecipes&&node.index&&![...index.children].some(option=>option.value===node.index)){const option=el('option',node.index+' (existing reference)');option.value=node.index;index.append(option);}index.value=node.index||'';parent.value=node.parent||'';summary.textContent='Timeline row settings';add.textContent='Save row';details.open=true;for(const row of container.children){row.dataset.selected=String(row.dataset.presentationId===selected);row.querySelector?.('.presentation-select')?.setAttribute('aria-pressed',row.dataset.selected);}select?.(node.index,node);}
    async function move(id,target,after){if(busy||id===target)return false;const source=nodes.find(n=>n.id===id),destination=nodes.find(n=>n.id===target);if(!source||!destination||(source.parent||'')!==(destination.parent||''))return false;const requested=nodes.filter(n=>n.id!==id),at=requested.findIndex(n=>n.id===target);requested.splice(at+(after?1:0),0,source);return commit(requested,'Row order saved.');}
    function render(){availability=availabilityKey();lanes=[];const rows=flatten(nodes,expanded),items=[];
      for(const {node,depth,hasChildren:nested} of rows){
        const d=node.kind==='track'?definitionFor(node.index):null;
        // Ignore native placements from legacy profiles. Setup now creates an Alchemy recipe.
        if(node.kind==='track'&&getSources?.().some(source=>source.id===node.index))continue;
        const children=d?.savedRecipe&&!d.locked?global.GatewayCollections?.describe?.(d)||[]:[];
        const hasChildren=nested||children.length>0;
        const row=el('div',undefined,'presentation-row');row.dataset.presentationId=node.id;row.dataset.presentationKind=node.kind;
        row.dataset.parentRow=String(node.kind==='category'||hasChildren);row.dataset.selected=String(selected===node.id);if(node.kind==='track')row.dataset.index=node.index;
        const head=el('div',undefined,'presentation-heading');head.style.setProperty?.('--presentation-indent',Math.min(depth,8)*10+'px');
        const toggle=button('›',()=>{if(!hasChildren)return;expanded[node.id]=expanded[node.id]===false;render();afterLayout?.();
          [...container.children].find(r=>r.dataset.presentationId===node.id)?.querySelector?.('.presentation-toggle')?.focus({preventScroll:true});});toggle.className='timeline-group-toggle presentation-toggle';toggle.disabled=!hasChildren;toggle.setAttribute('aria-label',(expanded[node.id]===false?'Expand ':'Collapse ')+node.name);toggle.setAttribute('aria-expanded',String(hasChildren&&expanded[node.id]!==false));head.append(toggle);
        const handle=button('',()=>{});handle.className='timeline-reorder-handle';handle.draggable=true;handle.setAttribute('aria-label','Reorder '+node.name);handle.title='Drag within this parent, or use Alt + Up / Down. Change Parent in row settings to move between groups.';handle.innerHTML='<svg viewBox="0 0 12 16" width="10" height="14" aria-hidden="true" fill="currentColor"><circle cx="3" cy="3" r="1"/><circle cx="9" cy="3" r="1"/><circle cx="3" cy="8" r="1"/><circle cx="9" cy="8" r="1"/><circle cx="3" cy="13" r="1"/><circle cx="9" cy="13" r="1"/></svg>';
        handle.addEventListener('pointerdown',event=>event.stopPropagation());handle.addEventListener('dragstart',event=>{if(busy){event.preventDefault();return;}dragging=node.id;event.stopPropagation();event.dataTransfer.effectAllowed='move';event.dataTransfer.setData('text/plain',node.id);});handle.addEventListener('dragend',()=>{dragging=null;for(const item of container.children)delete item.dataset.reorderDrop;});
        handle.addEventListener('keydown',async event=>{if(!event.altKey||!['ArrowUp','ArrowDown'].includes(event.key))return;event.preventDefault();event.stopPropagation();const siblings=nodes.filter(n=>(n.parent||'')===(node.parent||'')),at=siblings.findIndex(n=>n.id===node.id),next=at+(event.key==='ArrowUp'?-1:1);if(next<0||next>=siblings.length)return;if(await move(node.id,siblings[next].id,next>at))[...container.children].find(row=>row.dataset.presentationId===node.id)?.querySelector('.timeline-reorder-handle')?.focus();});head.append(handle);
        row.addEventListener('dragover',event=>{const source=nodes.find(n=>n.id===dragging);if(!source||source.id===node.id||(source.parent||'')!==(node.parent||''))return;event.preventDefault();event.stopPropagation();row.dataset.reorderDrop='true';event.dataTransfer.dropEffect='move';});row.addEventListener('dragleave',()=>delete row.dataset.reorderDrop);row.addEventListener('drop',event=>{if(!dragging)return;event.preventDefault();event.stopPropagation();const source=dragging;dragging=null;delete row.dataset.reorderDrop;move(source,node.id,event.clientY>row.getBoundingClientRect().top+row.getBoundingClientRect().height/2);});
        const go=button(node.name,()=>{
          if(d?.savedRecipe&&!d.locked)doc.dispatchEvent(new global.CustomEvent('gateway:inspect-recipe-output',{detail:{id:node.index,revision:d.revision}}));
          else openNode(node);
        });go.className='presentation-select';go.setAttribute('aria-pressed',String(selected===node.id));go.title='Open '+node.name;const actions=el('div',undefined,'timeline-track-actions');
        if(d&&doc.defaultView?.GatewayIndexHelp)actions.append(doc.defaultView.GatewayIndexHelp.controls({document:doc,id:d.id,definition:()=>definitionFor(d.id)}));
        head.append(go,actions);
        row.append(head);
        let parentCanvas;
        const lane=el('div',undefined,'presentation-lane');
        if(node.kind==='category')lane.append(el('span','Category'));
        else if(!d || d.locked)lane.append(el('span','Unavailable reference: '+node.index));
        else if(d.savedRecipe){
          const browse=button('',event=>{event.stopPropagation();onBrowse?.(d.id);});
          const meter=el('span',undefined,'recipe-run-position');meter.hidden=true;
          parentCanvas=el('canvas');parentCanvas.setAttribute('role','img');lane.append(meter,parentCanvas);lanes.push({node,canvas:parentCanvas});
          browse.className='presentation-browse';browse.title='Browse saved fields for '+d.name;browse.setAttribute('aria-label',browse.title);
          browse.innerHTML='<svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="1.5" y="2" width="13" height="12" rx="1"/><path d="M2 6h12M2 10h12M6 6v8"/></svg>';
          head.insertBefore(browse,actions);
          const settings=button('⋯',()=>openNode(node));
          settings.className='presentation-browse presentation-settings';
          settings.title='Timeline row settings for '+node.name;
          settings.setAttribute('aria-label',settings.title);
          head.insertBefore(settings,actions);
          go.title='View '+node.name+' in Table. Arm and Live apply to all collections.';
        }
        else {const canvas=el('canvas');canvas.setAttribute('role','img');lane.append(canvas);lanes.push({node,canvas});}
        lane.addEventListener('click',event=>{openNode(node);navigate?.(event.clientX);});row.append(lane);items.push(row);
        if(expanded[node.id]!==false)for(const child of children)appendCollection(items,node,depth+1,child,parentCanvas);
      }
      container.replaceChildren(...items);container.hidden=!items.length;parentOptions();paint();
    }
    async function load(){if(busy)return;const ticket=++epoch;busy=true;add.disabled=reload.disabled=true;
      try{const data=await api('layout/hierarchy');if(ticket!==epoch)return;if(!Number.isSafeInteger(data?.revision)||!Array.isArray(data.nodes))throw Error('Invalid hierarchy response.');nodes=data.nodes;revision=data.revision;render();status.textContent='Display hierarchy loaded. No indexing was started.';}
      catch(e){if(ticket===epoch)status.textContent='Display hierarchy: '+e.message;}
      finally{if(ticket===epoch){busy=false;add.disabled=revision===null;reload.disabled=false;afterLayout?.();}}
    }
    function newNodeID(){
      let id;
      do{id='node-'+Date.now().toString(36)+'-'+(++serial).toString(36);}while(nodes.some(n=>n.id===id));
      return id;
    }
    async function addRecipe(recipe){
      if(busy)throw Error('The timeline is busy. Try again.');
      if(revision===null)await load();
      if(revision===null)throw Error(status.textContent);
      if(nodes.some(n=>n.kind==='track'&&n.index===recipe.id))return {existing:true};
      const node={id:newNodeID(),kind:'track',name:recipe.name,index:recipe.id};
      if(!await commit([...nodes,node],'Timeline placement saved. This does not start indexing.'))throw Error(status.textContent);
      return {existing:false};
    }
    async function save(){if(busy||revision===null)return;const text=name.value.trim(),type=kind.value,ref=index.value.trim(),parentID=parent.value;
      if(!text || (type==='track'&&!ref)){status.textContent='Enter a name and, for a track, its index ID.';return;}
      if(parentID&&!nodes.some(n=>n.id===parentID&&(n.kind==='category'||n.id===nodes.find(n=>n.id===editing)?.parent))){status.textContent='The selected parent is unavailable; reload or choose another parent.';return;}
      if(type==='track'&&getRecipes&&!availableChoices().some(r=>r.id===ref&&r.runnable!==false)){status.textContent='Choose a registered recipe.';return;}
      if(type==='track'&&nodes.some(n=>n.kind==='track'&&n.index===ref&&n.id!==editing)){status.textContent='This recipe already has a timeline track.';return;}
      if(editing&&!nodes.some(n=>n.id===editing)){status.textContent='This row no longer exists. Select an existing row or add a new one.';return;}
      if(editing&&parentID){let ancestor=parentID;const seen=new Set();while(ancestor){if(ancestor===editing||seen.has(ancestor)){status.textContent='Choose a parent outside this row’s descendants.';return;}seen.add(ancestor);ancestor=nodes.find(n=>n.id===ancestor)?.parent;}}
      const id=editing||newNodeID();
      const node={id,kind:type,name:text};if(parentID)node.parent=parentID;if(type==='track')node.index=ref;
      const requested=editing?nodes.map(n=>n.id===editing?node:n):[...nodes,node],submittedForm=formRevision,wasEditing=editing;
      if(await commit(requested,'Timeline placement saved. This does not start indexing.')){if(formRevision===submittedForm){if(!wasEditing){name.value='';index.value='';}onSaved?.(node);}else status.textContent='Saved the earlier entry; your newer form edits remain. This does not start indexing.';}
    }
    async function commit(requested,message){if(busy||revision===null)return false;const ticket=++epoch;busy=true;add.disabled=reload.disabled=true;
      try{const result=await api('layout/hierarchy',{expected_revision:revision,nodes:requested});if(ticket!==epoch)return false;if(!Number.isSafeInteger(result?.revision)||!Array.isArray(result.nodes))throw Error('Invalid hierarchy response.');nodes=result.nodes;revision=result.revision;render();status.textContent=message;return true;}
      catch(e){if(ticket===epoch)status.textContent='Could not save: '+e.message+' Reload the hierarchy if the layout changed.';}
      finally{if(ticket===epoch){busy=false;add.disabled=revision===null;reload.disabled=false;afterLayout?.();}}
    }
    function begin(mode){sourceMode=mode==='source';if(sourceMode)mode='track';editing=null;formRevision++;kind.disabled=true;kind.value=mode;name.value='';index.value='';parent.value='';summary.textContent=mode==='category'?'Add category':sourceMode?'Add source track':'Add saved recipe track';add.textContent='Add to timeline';setKind();recipeOptions();details.open=true;}
    load();return {reload:load,begin,addRecipe,recipeIds,hasTrack:id=>nodes.some(n=>n.kind==='track'&&n.index===id),clearSelection:()=>{selected=null;for(const row of container.children){row.dataset.selected='false';row.querySelector?.('.presentation-select')?.setAttribute('aria-pressed','false');}},prepareTrack:recipe=>{begin('track');index.value=recipe.id;name.value=recipe.name;},draw:paint,refresh:()=>{recipeOptions();if(availability!==availabilityKey())render();else paint();}};
  }
  global.GatewayIndexPresentation={flatten,mount};
})(typeof window==='undefined'?globalThis:window);
