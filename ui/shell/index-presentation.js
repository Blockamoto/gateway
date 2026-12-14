(function(global){
  'use strict';
  // Placement is independent of execution. Real controls are supplied by the run transport.
  function flatten(nodes,expanded={}){
    const byParent=new Map();for(const n of nodes){const key=n.parent||'';if(!byParent.has(key))byParent.set(key,[]);byParent.get(key).push(n);}
    const rows=[],seen=new Set();function visit(parent,depth){for(const node of byParent.get(parent)||[]){if(seen.has(node.id))continue;seen.add(node.id);const children=byParent.get(node.id)||[];rows.push({node,depth,hasChildren:children.length>0});if(expanded[node.id]!==false)visit(node.id,depth+1);}}visit('',0);return rows;
  }
  function mount({document:doc,controls,container,api,definitionFor,drawLane,select,afterLayout,getRecipes,getSources,navigate,onSaved}){
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const label=(text,input)=>{const x=el('label',text);x.append(input);return x;};
    const button=(text,fn)=>{const x=el('button',text);x.type='button';x.addEventListener('click',fn);return x;};
    const details=el('details',undefined,'presentation-editor'),summary=el('summary','Add display group or track');
    const name=el('input');name.type='text';name.maxLength=128;name.placeholder='Name';
    const kind=el('select');for(const [v,t] of [['category','Category or group'],['track','Profile recipe track']]){const o=el('option',t);o.value=v;kind.append(o);}kind.value='category';
    const parent=el('select');parent.setAttribute('aria-label','Display parent');
    const index=el(getRecipes?'select':'input');if(!getRecipes)index.type='text';index.maxLength=256;index.placeholder='Index ID';index.disabled=true;if(getRecipes)index.setAttribute('aria-label','Recipe to add');
    const fields=el('div',undefined,'presentation-fields');fields.append(label('Name',name),label('Type',kind),label('Parent',parent),label(getRecipes?'Profile recipe':'Index ID for a track',index));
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
      const placeholder=el('option',sourceMode?'Choose a source track':'Choose a profile recipe');placeholder.value='';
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
    function recipeIds(){
      return [...new Set(nodes.filter(n=>n.kind==='track'&&definitionFor(n.index)?.savedRecipe).map(n=>n.index))];
    }
    function paint(){
      for(const {node,canvas} of lanes){
        const definition=definitionFor(node.index);
        if(definition&&!definition.locked)drawLane(canvas,definition);
      }
    }
    function availabilityKey(){return JSON.stringify(nodes.filter(n=>n.kind==='track').map(n=>{const d=definitionFor(n.index);return [n.index,!!d,!!d?.locked,d?.validated,d?.runnable,d?.revision];}));}
    function openNode(node){sourceMode=!!getSources?.().some(d=>d.id===node.index);editing=selected=node.id;formRevision++;name.value=node.name;kind.value=node.kind;kind.disabled=true;setKind();recipeOptions();if(getRecipes&&node.index&&![...index.children].some(option=>option.value===node.index)){const option=el('option',node.index+' (existing reference)');option.value=node.index;index.append(option);}index.value=node.index||'';parent.value=node.parent||'';summary.textContent='Timeline row settings';add.textContent='Save row';details.open=true;for(const row of container.children){row.dataset.selected=String(row.dataset.presentationId===selected);row.querySelector?.('.presentation-select')?.setAttribute('aria-pressed',row.dataset.selected);}select?.(node.index,node);}
    async function move(id,target,after){if(busy||id===target)return false;const source=nodes.find(n=>n.id===id),destination=nodes.find(n=>n.id===target);if(!source||!destination||(source.parent||'')!==(destination.parent||''))return false;const requested=nodes.filter(n=>n.id!==id),at=requested.findIndex(n=>n.id===target);requested.splice(at+(after?1:0),0,source);return commit(requested,'Row order saved.');}
    // Table fields belong to the local workbook. Only profile categories are
    // shared with its track view. Don't materialise legacy jobs behind it.
    let tableSink;
    function setTable(sink){tableSink=sink;render();}
    function editCategory(id){
      const item=nodes.find(n=>n.kind==='category'&&n.id===id);
      if(item)openNode(item);
    }
    async function moveCategory(id,parentID,target,after){
      if(busy||revision===null)throw Error('Wait for the current layout to finish loading.');
      const item=nodes.find(n=>n.kind==='category'&&n.id===id);
      const parentNode=nodes.find(n=>n.kind==='category'&&n.id===parentID);
      if(!item||parentID&&!parentNode||target===id)throw Error('This category has changed. Reload the layout.');
      const updated=nodes.filter(n=>n.id!==id);
      const destination=target?updated.findIndex(n=>n.kind==='category'&&n.id===target&&(n.parent||'')===parentID):updated.length;
      if(destination<0)throw Error('The destination changed. Reload the layout.');
      updated.splice(destination+(after?1:0),0,{...item,parent:parentID||undefined});
      if(!await commit(updated,'Category moved.')){
        const failure=status.textContent;
        await load();
        throw Error(failure);
      }
    }
    function render(){availability=availabilityKey();lanes=[];const rows=flatten(nodes,expanded),items=[];
      if(tableSink){
        container.replaceChildren();container.hidden=true;parentOptions();
        const categories=nodes.filter(n=>n.kind==='category');
        const ids=new Set(categories.map(n=>n.id));
        tableSink(categories.map(n=>({...n,parent:ids.has(n.parent)?n.parent:''})));
        return;
      }
      for(const {node,depth,hasChildren} of rows){
        const d=node.kind==='track'?definitionFor(node.index):null;
        // Source controls are rendered separately. Preserve their existing layout entries.
        if(node.kind==='track'&&getSources?.().some(source=>source.id===node.index))continue;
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
          if(d?.savedRecipe&&!d.locked)doc.dispatchEvent(new global.CustomEvent('gateway:table-recipe'));
          else openNode(node);
        });go.className='presentation-select';go.setAttribute('aria-pressed',String(selected===node.id));go.title='Open '+node.name;const actions=el('div',undefined,'timeline-track-actions');
        if(d&&doc.defaultView?.GatewayIndexHelp)actions.append(doc.defaultView.GatewayIndexHelp.controls({document:doc,id:d.id,definition:()=>definitionFor(d.id)}));
        head.append(go,actions);
        row.append(head);
        const lane=el('div',undefined,'presentation-lane');
        if(node.kind==='category')lane.append(el('span','Category'));
        else if(!d || d.locked)lane.append(el('span','Unavailable reference: '+node.index));
        else if(d.savedRecipe){
          const meter=el('span',undefined,'recipe-run-position');meter.hidden=true;
          const canvas=el('canvas');canvas.setAttribute('role','img');lane.append(meter,canvas);lanes.push({node,canvas});
          const settings=button('⋯',()=>openNode(node));
          settings.className='presentation-settings';
          settings.title='Timeline row settings for '+node.name;
          settings.setAttribute('aria-label',settings.title);
          head.insertBefore(settings,actions);
          go.title='Open Table with your current formulas. Use ⋯ to edit this profile track.';
        }
        else {const canvas=el('canvas');canvas.setAttribute('role','img');lane.append(canvas);lanes.push({node,canvas});}
        lane.addEventListener('click',event=>{openNode(node);navigate?.(event.clientX);});row.append(lane);items.push(row);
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
      if(type==='track'&&getRecipes&&!availableChoices().some(r=>r.id===ref&&r.runnable!==false)){status.textContent='Choose an available profile recipe.';return;}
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
    function begin(mode){sourceMode=mode==='source';if(sourceMode)mode='track';editing=null;formRevision++;kind.disabled=true;kind.value=mode;name.value='';index.value='';parent.value='';summary.textContent=mode==='category'?'Add category':sourceMode?'Add source track':'Add profile recipe track';add.textContent='Add to timeline';setKind();recipeOptions();details.open=true;}
    load();return {reload:load,begin,setTable,editCategory,moveCategory,addRecipe,recipeIds,hasTrack:id=>nodes.some(n=>n.kind==='track'&&n.index===id),clearSelection:()=>{selected=null;for(const row of container.children){row.dataset.selected='false';row.querySelector?.('.presentation-select')?.setAttribute('aria-pressed','false');}},prepareTrack:recipe=>{begin('track');index.value=recipe.id;name.value=recipe.name;},draw:paint,refresh:()=>{recipeOptions();if(availability!==availabilityKey())render();else paint();}};
  }
  global.GatewayIndexPresentation={flatten,mount};
})(typeof window==='undefined'?globalThis:window);
