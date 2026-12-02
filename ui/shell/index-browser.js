'use strict';
window.GatewayIndexBrowser=(()=>{
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const stateText={covered:'Checked',checked_empty:'Checked · no matching rows',not_run:'Not checked',corrupt:'Saved data needs attention'};
  function mount({document:doc,root,api,getRecipes,getRegistryError,getHeight,refreshRegistry}){
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(text,fn)=>{const n=el('button',text);n.type='button';n.onclick=fn;return n;};
    const field=(label,control)=>{const wrapper=el('label',label);wrapper.append(control);return wrapper;};
    const inspector=window.GatewayTableFields.mount({document:doc,root,getHeight,onSaved:async(id,h,show)=>{
      await refreshRegistry?.();
      if(show&&active){autoHeight=false;height.value=String(h);reset();refreshRecipes(id);form.scrollIntoView({block:'nearest'});}
    }});
    const title=el('h2','Browse one saved recipe');
    const form=el('form',undefined,'index-browser-controls'),producer=el('select'),height=el('input');
    producer.id='index-browser-producer';height.id='index-browser-height';height.type='number';height.min='0';height.step='1';height.required=true;
    const show=el('button','Show block');show.type='submit';
    form.append(field('Saved recipe',producer),field('Block height',height),show);
    const coverage=el('p','','index-browser-coverage'),status=el('p','','index-browser-status');
    status.setAttribute('role','status');coverage.id='index-browser-coverage';
    const wrap=el('div',undefined,'index-browser-table-wrap'),table=el('table',undefined,'index-browser-table');
    table.setAttribute('aria-label','Saved Bitcoin index fields');
    const head=el('thead'),columns=el('tr'),body=el('tbody');
    for(const name of ['Position or field','Saved value','Type']){const cell=el('th',name);cell.scope='col';columns.append(cell);}
    head.append(columns);table.append(head,body);wrap.append(table);root.append(title,form,coverage,status,wrap);
    let active=false,serial=0,block=null,selectedID='',revision='',autoHeight=true;
    const controllers=new Set(),items=new Map();
    const recipes=()=>getRecipes?.()||[];
    const selected=()=>recipes().find(item=>item.id===producer.value);
    function reset(){serial++;for(const c of controllers)c.abort();controllers.clear();items.clear();block=null;}
    function refreshRecipes(preferred){
      const previous=preferred||producer.value,all=recipes(),options=all.map(item=>{const o=el('option',item.name||item.title||item.id);o.value=item.id;return o;});
      if(!all.length){const o=el('option','No saved recipes');o.value='';options.push(o);}
      producer.replaceChildren(...options);producer.value=all.some(item=>item.id===previous)?previous:all[0]?.id||'';
      const entry=selected(),ranges=entry?.coverage||[],registryError=getRegistryError?.()||'';
      coverage.textContent=registryError||(!entry?'':entry.coverage_error?'Coverage unavailable. '+entry.coverage_error:ranges.length?'Saved blocks '+ranges.slice(0,8).map(r=>r.start_height===r.end_height?String(r.start_height):r.start_height+'–'+r.end_height).join(', ')+(ranges.length>8||entry.coverage_truncated?' …':''):'No saved block coverage reported.');
      producer.disabled=!all.length;show.disabled=height.disabled=!entry;
      if(entry?.id!==selectedID||entry?.revision!==revision){
        reset();selectedID=entry?.id||'';revision=entry?.revision||'';
        if(autoHeight){const focus=getHeight?.();height.value=String(count(focus)?focus:ranges[0]?.start_height??0);}
      }
      if(active&&!block){if(entry)openBlock();else{status.textContent=registryError?'Reopen Table to reload saved recipes.':'Choose fields in a block above, or save a recipe in the Recipe editor.';render();}}
    }
    function treeNode(key,kind,label,params={},initial=null){
      let node=items.get(key);
      if(!node){node={key,kind,label,params,data:initial,expanded:false,busy:false,error:''};items.set(key,node);}
      return node;
    }
    function row(label,value='',type='',depth=0){
      const r=el('tr'),labelCell=el('th'),valueCell=el('td',value),typeCell=el('td',type);
      labelCell.scope='row';labelCell.style.setProperty('--index-depth',depth);
      if(typeof label==='string')labelCell.textContent=label;else labelCell.append(label);
      r.append(labelCell,valueCell,typeCell);body.append(r);return r;
    }
    function summaryNode(node,depth,note=''){
      const control=button(node.label,()=>{node.expanded=!node.expanded;if(node.expanded&&!node.data)load(node);else render();});
      control.className='index-browser-disclosure';control.dataset.indexNode=node.key;
      control.setAttribute('aria-label',node.label);
      control.setAttribute('aria-expanded',String(node.expanded));row(control,note,'',depth);
    }
    function fields(rows,depth,schema){
      for(const [i,record] of (rows||[]).entries()){
        if(count(record.item_index))row('Witness item '+record.item_index,'','',depth);
        else if(rows.length>1)row('Record '+(i+1),'','',depth);
        for(const [name,value] of Object.entries(record.fields||{})){
          const declared=schema?.[name],type=typeof declared==='string'?declared:declared?.type||'';
          const printable=typeof value==='string'?value:JSON.stringify(value);
          const tr=row(name,printable,type,depth+(rows.length>1?1:0));tr.className='index-browser-field';
        }
      }
    }
    function messageRow(text,depth){const r=row(text,'','',depth);r.className='index-browser-note';}
    function renderGroup(parent,direction,depth){
      const array=direction==='input'?'inputs':'outputs',children=parent.data[array]||[],total=parent.data.transaction?.[direction+'_count'];
      const name=direction==='input'?'Inputs':'Outputs',key=parent.key+'/'+array;
      const group=treeNode(key,'group',name,{},{});summaryNode(group,depth,count(total)?String(total):String(children.length));
      if(!group.expanded)return;
      if(!children.length)messageRow('No '+array+' on this page.',depth+1);
      for(const item of children){
        if(!count(item.index))continue;
        const params={...parent.params,direction,io_index:item.index};
        const child=treeNode(key+'/'+item.index,direction,(direction==='input'?'Input ':'Output ')+item.index,params);
        const saved=count(item.row_count)?item.row_count:null;
        summaryNode(child,depth+1,saved===null?'':saved+' saved '+(saved===1?'record':'records'));
        if(child.expanded)renderContent(child,depth+2);
      }
    }
    function renderContent(node,depth){
      if(node.error){row(button('Retry',()=>load(node,node.failedOffset||0)),node.error,'',depth);return;}
      const data=node.data;
      if(!data){messageRow(node.busy?'Reading saved fields…':'No saved fields loaded.',depth);return;}
      if(node.kind==='block'){
        row('Block hash',data.block_hash||'Unavailable','',depth);
        row('Recipe revision',data.revision,'',depth);
        if(data.unit)row('Saved result ID',data.unit,'',depth);
        row('Field source','Saved recipe output','',depth);
        row('Raw block bytes',data.raw_availability==='not_checked'?'Availability not checked':data.raw_availability||'Unknown','',depth);
      }
      if(data.state==='corrupt'){
        messageRow(data.error||data.note||'Saved data could not be verified.',depth);
        if(node===block&&[data.block_hash,data.unit].every(value=>typeof value==='string'&&/^[0-9a-f]{64}$/.test(value))){
          const repair=button(node.repairing?'Repairing…':'Repair result',()=>repairResult(node));
          repair.disabled=!!node.repairing;repair.dataset.indexNode='block/repair';
          row(repair,node.repairError||'Re-run this saved recipe for this block using verified source bytes.','',depth);
        }
        return;
      }
      if(data.state==='not_run'){messageRow('This recipe has no checked result for this block and revision.',depth);return;}
      if(node.kind==='block'&&data.checkpoint){
        row('Saved state','','',depth);
        for(const [name,value] of Object.entries(data.checkpoint.values))row(name,value,'uint',depth+1);
      }
      if(node.kind==='block'&&data.state==='checked_empty')messageRow('This recipe checked the block and saved zero matching rows.',depth);
      fields(data.rows,depth,data.schema||block?.data?.schema);
      if(node.kind==='block'){
        for(const tx of data.transactions||[]){
          if(!count(tx.tx_index))continue;
          const child=treeNode('tx/'+tx.tx_index,'transaction','Transaction '+tx.tx_index,{tx_index:tx.tx_index});
          summaryNode(child,depth,tx.txid||'');if(child.expanded)renderContent(child,depth+1);
        }
      }else if(node.kind==='transaction'){renderGroup(node,'input',depth);renderGroup(node,'output',depth);}
      else if(!data.rows?.length)messageRow('No matching fields at this position.',depth);
      if(count(data.next_offset)){
        const more=button(node.busy?'Loading…':'Show more',()=>load(node,data.next_offset));more.disabled=node.busy;
        more.dataset.indexNode=node.key+'/more';row(more,'','',depth);
      }
    }
    function render(){
      const focus=doc.activeElement?.dataset.indexNode;
      body.replaceChildren();
      if(!block)messageRow(selected()?'Choose a block.':'No recipe selected.',0);
      else{summaryNode(block,0,stateText[block.data?.state]||'');if(block.expanded)renderContent(block,1);}
      if(focus)[...body.querySelectorAll('[data-index-node]')].find(n=>n.dataset.indexNode===focus)?.focus({preventScroll:true});
    }
    async function load(node,offset=0){
      if(!active||node.busy||!block)return;
      const current=serial,entry=selected(),controller=new AbortController();controllers.add(controller);
      const at=block.params.height,params=new URLSearchParams({height:at,index:entry.id,revision:entry.revision,...node.params,offset,limit:40});
      node.busy=true;node.error='';render();
      try{
        const data=await api('browser?'+params,undefined,{signal:controller.signal});
        if(current!==serial)return;
        if(data.index!==entry.id||data.revision!==entry.revision||data.height!==at||!Object.hasOwn(stateText,data.state))throw Error('The response belongs to a different index, block or revision.');
        if(node!==block&&block.data?.block_hash!==data.block_hash)throw Error('The selected block changed. Choose Show block to reload.');
        if(count(data.next_offset)&&data.next_offset<=offset)throw Error('The saved-field page did not advance.');
        if(offset&&node.data){
          const old=node.data;
          if(old.block_hash!==data.block_hash||old.state!==data.state)throw Error('Saved coverage changed. Choose Show block to reload.');
          if(node.kind==='block')data.transactions=[...(old.transactions||[]),...(data.transactions||[])];
          else if(node.kind==='transaction')for(const list of ['inputs','outputs'])data[list]=[...(old[list]||[]),...(data[list]||[])];
          else data.rows=[...(old.rows||[]),...(data.rows||[])];
        }
        node.data=data;
        if(node===block)status.textContent=stateText[data.state]+' · '+(entry.name||entry.title||entry.id)+' · block '+at;
      }catch(error){if(current===serial&&error.name!=='AbortError'){node.error=error.message;node.failedOffset=offset;status.textContent='Could not read saved index fields.';}}
      finally{controllers.delete(controller);node.busy=false;if(current===serial)render();}
    }
    async function repairResult(node){
      if(node!==block||node.repairing||!active)return;
      const data=node.data,current=serial;
      node.repairing=true;node.repairError='';status.textContent='Repairing saved result…';render();
      try{
        const {index,revision,height,block_hash,unit}=data;
        const result=await api('browser/repair',{index,revision,height,block_hash,unit});
        if(current!==serial)return;
        if(result.state!=='repaired'||result.index!==index||result.revision!==revision||result.height!==height||result.block_hash!==block_hash||result.unit!==unit)throw Error('The repair returned a different result identity.');
        openBlock();
      }catch(error){if(current===serial){node.repairError=error.message;status.textContent='Repair failed. '+error.message;}}
      finally{node.repairing=false;if(current===serial)render();}
    }
    function openBlock(){
      const raw=height.value.trim(),h=Number(raw);
      if(!selected()||!/^\d+$/.test(raw)||!count(h)){status.textContent='Enter a non-negative whole block height.';return;}
      reset();status.textContent='Reading saved index fields…';block=treeNode('block','block','Block '+h,{height:h});block.expanded=true;load(block);
    }
    form.onsubmit=event=>{event.preventDefault();autoHeight=false;openBlock();};
    producer.onchange=()=>refreshRecipes(producer.value);
    height.oninput=()=>{autoHeight=false;};
    render();
    return {activate(id,h){active=true;inspector.activate(h);refreshRecipes(id);},refreshRecipes,suspend(){active=false;reset();}};
  }
  return {mount};
})();
