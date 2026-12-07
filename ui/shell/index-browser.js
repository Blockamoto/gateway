'use strict';
window.GatewayIndexBrowser=(()=>{
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const stateText={covered:'Checked',checked_empty:'Checked · no matching rows',not_run:'Not checked',corrupt:'Saved data needs attention'};
  function recoveryGuide(container,page){
    if(!page||!['range','block'].includes(page.pool)||!count(page.height))return;
    const doc=container.ownerDocument,guide=doc.createElement('details'),title=doc.createElement('summary');
    title.textContent='How to recover saved fields';
    guide.append(title);
    const folder=page.pool==='block'?'block-dex-v1':'range-dex-v1';
    for(const text of [
      'Check the index drive and recipe-workbench/'+folder+' for block '+page.height+'. Other recipes may share these fields. This check did not test raw block availability.',
      'Before restoring, close Gateway and back up the profile and any separate index folder. Restore matching recipe definitions, results and shared fields together in a separate copy.',
      'A manual repair needs verified source bytes and any required earlier state. It can affect shared data. Opening this view does not start a repair.'
    ]){
      const p=doc.createElement('p');p.textContent=text;guide.append(p);
    }
    container.append(guide);
  }
  function mount({document:doc,root,sparsePolicy,getHeight,refreshRegistry,addTrack}){
    let active=false;
    const inspector=window.GatewayTableFields.mount({document:doc,root,getHeight,sparsePolicy,addTrack,onSaved:(id,height,show,revision)=>{
      if(!show)return refreshRegistry?.();
      // The results inspector owns the catalogue refresh when it opens.
      if(active)doc.dispatchEvent(new CustomEvent('gateway:inspect-recipe-output',{detail:{id,height,revision}}));
    }});
    return {
      activate(h){active=true;inspector.activate(h);},
      follow(value){if(active)return inspector.follow?.(value);},
      refreshTable(){if(active)inspector.refresh?.();},
      refreshBlockView(){if(active)inspector.refreshBlockView();},
      refreshPublished(...args){if(active)inspector.refreshPublished(...args);},
      suspend(){active=false;inspector.cancelFollow?.();}
    };
  }
  function mountSaved({document:doc,root,api,getRecipes,getRegistryError,getHeight}){
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(text,fn)=>{const n=el('button',text);n.type='button';n.onclick=fn;return n;};
    const field=(label,control)=>{const wrapper=el('label',label);wrapper.append(control);return wrapper;};
    const form=el('form',undefined,'index-browser-controls'),producer=el('select'),height=el('input');
    producer.id='index-browser-producer';height.id='index-browser-height';height.type='number';height.min='0';height.step='1';height.required=true;
    const show=el('button','Show block');show.type='submit';
    const view=el('select'),viewLabel=field('View',view);
    viewLabel.hidden=true;view.id='index-browser-view';
    form.append(field('Saved recipe',producer),field('Block height',height),show,viewLabel);
    const status=el('p','','index-browser-status');
    status.setAttribute('role','status');
    const wrap=el('div',undefined,'index-browser-table-wrap'),table=el('table',undefined,'index-browser-table');
    table.setAttribute('aria-label','Saved Bitcoin index fields');
    const head=el('thead'),columns=el('tr'),body=el('tbody');
    for(const name of ['Position or field','Saved value','Type']){const cell=el('th',name);cell.scope='col';columns.append(cell);}
    head.append(columns);table.append(head,body);wrap.append(table);root.replaceChildren(form,status,wrap);
    let active=false,serial=0,block=null,selectedID='',pendingID='',requestedRevision='',revision='',autoHeight=true;
    const controllers=new Set(),items=new Map();
    const recipes=()=>getRecipes?.()||[];
    const selected=()=>recipes().find(item=>item.id===producer.value);
    function reset(){body.replaceChildren();viewLabel.hidden=true;view.replaceChildren();serial++;for(const c of controllers)c.abort();controllers.clear();items.clear();block=null;}
    function refreshRecipes(preferred){
      const previous=preferred||pendingID||producer.value,all=recipes(),options=all.map(item=>{const o=el('option',item.name||item.title||item.id);o.value=item.id;return o;});
      // A requested recipe can arrive after the inspector opens. Never
      // substitute the first recipe while waiting for the registry.
      const requested=all.find(item=>item.id===previous);
      const mismatch=requestedRevision&&requested&&requested.revision!==requestedRevision;
      pendingID=previous&&(!requested||mismatch)?previous:'';
      if(pendingID||!all.length){
        const o=el('option',mismatch?'Revision unavailable':pendingID?'Recipe unavailable':'No saved recipes');
        o.value='';o.disabled=true;options.unshift(o);
      }
      producer.replaceChildren(...options);
      producer.value=pendingID?'':previous||all[0]?.id||'';
      const entry=selected(),ranges=entry?.coverage||[],registryError=getRegistryError?.()||'';
      producer.disabled=!all.length;show.disabled=height.disabled=!entry;
      if(entry?.id!==selectedID||entry?.revision!==revision){
        reset();selectedID=entry?.id||'';revision=entry?.revision||'';
        if(autoHeight){
          const latest=entry?.state?.ledger&&!entry.coverage_truncated?ranges.at(-1)?.end_height:null;
          const focus=count(latest)?latest:getHeight?.();
          height.value=String(count(focus)?focus:ranges[0]?.start_height??0);
        }
      }
      if(active&&!block){
        if(entry)openBlock();
        else{
          status.textContent=registryError||(mismatch?'The saved revision is unavailable. Wait for the list to refresh or choose a recipe.':pendingID?'The requested recipe is unavailable. Wait for the list to refresh or choose another recipe.':'Save a recipe and run it on a timeline track to see its saved fields here.');
          render();
        }
      }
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
      r.append(labelCell,valueCell,typeCell);body.append(r);
      return r;
    }
    function summaryNode(node,depth,note=''){
      const p=node.params;
      const rowContext={height:block.params.height,block_hash:block.data?.block_hash,tx_index:p.tx_index,
        input_index:p.direction==='input'?p.io_index:undefined,output_index:p.direction==='output'?p.io_index:undefined};
      const label=['transaction','input','output'].includes(node.kind)
        ?node.label.split(' ')[0]+' '+window.GatewayBitcoinSheet.blocator(rowContext):node.label;
      const control=button(label,()=>{node.expanded=!node.expanded;if(node.expanded&&!node.data)load(node);else render();});
      control.className='index-browser-disclosure';control.dataset.indexNode=node.key;
      control.setAttribute('aria-label',node.label);
      control.setAttribute('aria-expanded',String(node.expanded));const tr=row(control,note,'',depth);
      tr.cells[0].onclick=e=>{if(!e.target.closest('button'))control.click();};
    }
    function fields(rows,depth,schema){
      for(const [i,record] of (rows||[]).entries()){
        if(count(record.item_index))row('Witness item '+record.item_index,'','',depth);
        else if(rows.length>1)row('Record '+(i+1),'','',depth);
        for(const [name,value] of Object.entries(record.fields||{})){
          const declared=schema?.[name],type=typeof declared==='string'?declared:declared?.type||'';
          const tr=row(name,'',type,depth+(rows.length>1?1:0));tr.className='index-browser-field';
          const bottle=record.fields.bottle;
          if(name==='value'&&typeof bottle==='string'&&globalThis.GatewayBottleTable?.mount(tr.cells[1],value,bottle)){
            tr.cells[2].textContent='Fields';
          }else tr.cells[1].textContent=typeof value==='string'?value:JSON.stringify(value);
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
        if(data.dex_page)recoveryGuide(row('Recovery','','',depth).cells[1],data.dex_page);
        if(node===block&&[data.block_hash,data.unit].every(value=>typeof value==='string'&&/^[0-9a-f]{64}$/.test(value))){
          const repair=button(node.repairing?'Repairing…':'Repair result',()=>repairResult(node));
          repair.disabled=!!node.repairing;repair.dataset.indexNode='block/repair';
          row(repair,node.repairError||(data.dex_page?'Recompute this result from verified source bytes and any required earlier state. Check your backup first.':'Re-run this saved recipe for this block using verified source bytes.'),'',depth);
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
    function updateViews(data){
      const current=view.value;
      const changes=el('option','Block changes');changes.value='';
      view.replaceChildren(changes);
      for(const choice of data.snapshots||[]){
        const type={utxo:'UTXO set',addresses:'Address UTXOs',sat_ranges:'Unspent sat ranges'}[choice.mode];
        const option=el('option',type+' · '+choice.name);option.value=choice.name;view.append(option);
      }
      viewLabel.hidden=view.options.length<2;
      if([...view.options].some(o=>o.value===current))view.value=current;
    }
    function snapshotPage(cursor='',previous=[]){
      const node={kind:'snapshot',params:{snapshot:view.value,...(cursor?{cursor}:{})},previous};
      block.snapshot?.controller?.abort();
      block.snapshot=node;load(node);
    }
    function renderSnapshot(node){
      function pageButton(label,key,action){
        const control=button(label,action);
        control.dataset.snapshotPage=key;
        return control;
      }
      if(node.error){
        const restart=node.params.cursor&&/expired|continuation changed/i.test(node.error);
        row(restart?pageButton('Restart from page one','restart',()=>snapshotPage()):pageButton('Retry','retry',()=>load(node)),node.error);
        return;
      }
      if(!node.data){
        const cancel=pageButton('Cancel check','cancel',()=>{
          view.value='';view.onchange();view.focus();
        });
        row(cancel,node.params.cursor?'Reading saved outputs…':'Checking saved history through block '+block.params.height+'…');
        return;
      }
      const {coins,next}=node.data.page;
      status.textContent='Saved snapshot · '+(selected()?.name||selected()?.title||selectedID)+' · after block '+node.data.height;
      const mode=node.data.snapshot.mode;
      const controls=el('div',undefined,'index-browser-controls');
      if(node.previous.length)controls.append(pageButton('Previous page','previous',()=>snapshotPage(node.previous.at(-1),node.previous.slice(0,-1))));
      if(next)controls.append(pageButton('Next page','next',()=>snapshotPage(next,[...node.previous,node.params.cursor||node.data.first_cursor||''])));
      const name=view.selectedOptions[0].textContent;
      row(name,'After block '+node.data.height,'Page '+(node.previous.length+1));
      if(!coins.length)messageRow(next||node.previous.length?'No unspent outputs on this page.':'No unspent outputs at this height.',0);
      const title=k=>({value_sats:'Amount (sats)',script_pubkey:'Output script',txid:'Transaction ID',vout:'Output index',height:'Created at block',tx_index:'Transaction index'}[k]||k[0].toUpperCase()+k.slice(1).replaceAll('_',' '));
      for(const [i,coin] of coins.entries()){
        const keys=Object.keys(coin);
        let depth=0;
        if(keys.length>1){
          const label=mode==='addresses'?(coin.address||'No standard address'):'Output '+(i+1);
          const control=button(label,()=>{if(!node.expanded)node.expanded=new Set();node.expanded.has(i)?node.expanded.delete(i):node.expanded.add(i);render()});
          control.className='index-browser-disclosure';control.dataset.indexNode='coin/'+i;
          const open=node.expanded?.has(i)||false;control.setAttribute('aria-expanded',String(open));
          row(control,coin.outpoint,Number(coin.value_sats).toLocaleString('en-US')+' sats');
          if(!open)continue;
          depth=1;
        }
        for(const key of keys){
          if(key==='ranges'&&Array.isArray(coin.ranges)){
            const offset=node.rangeOffsets?.get(i)||0;
            for(const [start,end,stride] of coin.ranges.slice(offset,offset+40))row('Sat range',stride===-1?(end-1)+' → '+start:start+' – '+(end-1),(end-start).toLocaleString('en-US')+' sats',depth);
            if(!coin.ranges.length)row('Sat ranges','None','',depth);
            if(coin.ranges.length>40){
              const nav=el('div',undefined,'index-browser-controls');
              const move=n=>{node.rangeOffsets??=new Map();node.rangeOffsets.set(i,n);render()};
              if(offset)nav.append(button('Previous ranges',()=>move(offset-40)));
              if(offset+40<coin.ranges.length)nav.append(button('Next ranges',()=>move(offset+40)));
              row(nav,coin.ranges.length.toLocaleString('en-US')+' ranges','',depth);
            }
          }else row(title(key),String(coin[key]??'—'),'',depth);
        }
      }
      if(controls.childElementCount)row(controls);
    }
    view.onchange=()=>{
      if(!block)return;
      if(view.value)snapshotPage();
      else{
        block.snapshot?.controller?.abort();
        block.snapshot=null;
        status.textContent=stateText[block.data.state]+' · '+(selected()?.name||selected()?.title||selectedID)+' · block '+block.params.height;
        render();
      }
    };
    function render(){
      const focus=doc.activeElement?.dataset.indexNode;
      body.replaceChildren();
      if(!block)messageRow(selected()?'Choose a block.':'No recipe selected.',0);
      else if(block.snapshot)renderSnapshot(block.snapshot);
      else{summaryNode(block,0,stateText[block.data?.state]||'');if(block.expanded)renderContent(block,1);}
      if(focus)[...body.querySelectorAll('[data-index-node]')].find(n=>n.dataset.indexNode===focus)?.focus({preventScroll:true});
    }
    async function load(node,offset=0){
      if(!active||node.busy||!block)return;
      const current=serial,entry=selected(),controller=new AbortController();controllers.add(controller);
      const at=block.params.height,params=new URLSearchParams({height:at,index:entry.id,revision:entry.revision,...node.params,offset,limit:40});
      const retry=!!node.error;
      const snapshot=node.kind==='snapshot';
      const pageFocus=snapshot&&body.contains(doc.activeElement)&&doc.activeElement.dataset.snapshotPage;
      if(pageFocus)view.focus({preventScroll:true});
      if(snapshot)node.controller=controller;
      const currentRead=()=>current===serial&&(!snapshot||block.snapshot===node);
      node.busy=true;node.error='';render();
      try{
        const data=await api('browser?'+params,undefined,{signal:controller.signal});
        if(!currentRead())return;
        if(data.index!==entry.id||data.revision!==entry.revision||data.height!==at||!Object.hasOwn(stateText,data.state))throw Error('The response belongs to a different index, block or revision.');
        if(node!==block&&block.data?.block_hash!==data.block_hash)throw Error('The selected block changed. Choose Show block to reload.');
        if(block.data&&data.unit!==block.data.unit)throw Error('The saved result changed. Choose Show block to reload.');
        if(node.kind==='snapshot'&&(!data.page||data.snapshot?.name!==node.params.snapshot||!Array.isArray(data.page.coins)))
          throw Error('The saved snapshot changed. Choose Show block to reload.');
        if(count(data.next_offset)&&data.next_offset<=offset)throw Error('The saved-field page did not advance.');
        if(offset&&node.data){
          const old=node.data;
          if(old.block_hash!==data.block_hash||old.state!==data.state)throw Error('Saved coverage changed. Choose Show block to reload.');
          if(node.kind==='block')data.transactions=[...(old.transactions||[]),...(data.transactions||[])];
          else if(node.kind==='transaction')for(const list of ['inputs','outputs'])data[list]=[...(old[list]||[]),...(data[list]||[])];
          else data.rows=[...(old.rows||[]),...(data.rows||[])];
        }
        if(node===block)updateViews(data);
        node.data=data;
        if(node===block||(retry&&!block.snapshot&&![...items.values()].some(item=>item.error))){
          status.textContent=stateText[block.data.state]+' · '+(entry.name||entry.title||entry.id)+' · block '+at;
        }
      }catch(error){if(currentRead()&&error.name!=='AbortError'){node.error=error.message;node.failedOffset=offset;status.textContent='Could not read saved index fields.';}}
      finally{
        controllers.delete(controller);node.busy=false;
        if(snapshot)delete node.controller;
        if(currentRead()){
          render();
          if(pageFocus&&doc.activeElement===view){
            const target=body.querySelector('[data-snapshot-page="'+pageFocus+'"]')||body.querySelector('[data-snapshot-page]');
            target?.focus();
          }
        }
      }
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
    producer.onchange=()=>{requestedRevision='';refreshRecipes(producer.value);};
    height.oninput=()=>{autoHeight=false;};
    render();
    return {
      activate(id,h,expectedRevision=''){
        requestedRevision=expectedRevision;
        active=true;
        if(count(h)){height.value=String(h);autoHeight=false;}
        else if(id)autoHeight=true;
        pendingID='';selectedID='';reset();refreshRecipes(id);
      },
      refreshRecipes(){if(active)refreshRecipes();},
      suspend(){active=false;reset();}
    };
  }
  return {mount,mountSaved,recoveryGuide};
})();
