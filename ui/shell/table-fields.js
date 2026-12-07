'use strict';
window.GatewayTableFields=(()=>{
  const schemas={
    blocks:'block_hash offset length transaction_count raw header_offset header_length version previous_hash merkle_root timestamp bits nonce count_offset count_length',
    headers:'block_hash offset length version previous_hash merkle_root timestamp bits nonce',
    transactions:'block_hash tx_index txid wtxid offset length version has_witness input_count output_count locktime stripped_size weight coinbase',
    inputs:'block_hash tx_index txid input_index offset length prev_txid prev_vout script_offset script_length script_sig sequence',
    outputs:'block_hash tx_index txid output_index offset length value_sats script_offset script_length script_pubkey',
    witnesses:'block_hash tx_index txid input_index item_index item_count offset length data_offset data_length data script_candidate'
  };
  const paths={blocks:[],headers:['headers'],transactions:['transactions'],inputs:['transactions','inputs'],outputs:['transactions','outputs'],witnesses:['transactions','witnesses']};
  const singular={blocks:'Block',headers:'Header',transactions:'Transaction',inputs:'Input',outputs:'Output',witnesses:'Witness item'};
  const ordinal={transactions:'tx_index',inputs:'input_index',outputs:'output_index',witnesses:'item_index'};
  const positionFields=['block_hash','txid','tx_index','input_index','output_index','item_index'];
  const count=value=>Number.isSafeInteger(value)&&value>=0;
  const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
  function selectionRecipe(draft){
    const lines=['blocks'];
    function filter(fields){
      if(!draft.exact&&!draft.token)return;
      for(const field of fields)if(draft.row[field]!==undefined)lines.push('where '+field+' '+draft.row[field]);
    }
    if(draft.kind==='blocks')filter(['block_hash']);
    for(const step of paths[draft.kind]){
      lines.push(step);
      if(step==='headers'||step==='transactions')filter(['block_hash']);
      if(step==='transactions')filter(['txid','tx_index']);
      if(step==='inputs'||step==='witnesses')filter(['input_index']);
      if(step==='outputs')filter(['output_index']);
      if(step==='witnesses')filter(['item_index']);
    }
    if(draft.kind==='blocks'&&[...draft.fields].some(key=>!['block_hash','offset','length','raw'].includes(key)))lines.push('block_fields');
    if(draft.token){
      const {field,start,length}=draft.token;
      lines.push('slice '+field+' '+start+' '+length+' as token_bytes');
    }
    lines.push('select '+[...draft.fields].join(' '));
    return lines.join('\n');
  }
  // Exact-position predicates and byte slices must stay in Table until the
  // visual editor can preserve them. Never broaden an exact draft silently.
  function alchemyDraft(draft){
    if(draft.exact||draft.token||!window.GatewayAlchemyFields)return null;
    const aliases={
      blocks:{offset:'block_offset',length:'block_size',raw:'raw_block',version:'header_version'},
      headers:{offset:'header_offset',length:'header_length',version:'header_version'},
      transactions:{offset:'tx_offset',length:'tx_length',version:'tx_version',weight:'tx_weight'},
      inputs:{offset:'input_offset',length:'input_length',script_offset:'input_script_offset',script_length:'input_script_length'},
      outputs:{offset:'output_offset',length:'output_length',script_offset:'output_script_offset',script_length:'output_script_length'},
      witnesses:{item_index:'witness_index',offset:'witness_offset',length:'witness_length',data_offset:'witness_data_offset',data_length:'witness_data_length',data:'witness_item'}
    };
    const levels={blocks:'block',headers:'block',transactions:'tx',inputs:'input',outputs:'output',witnesses:'witness'};
    const lines=['blocks'];
    for(const key of draft.fields){
      const id=aliases[draft.kind]?.[key]||key;
      if(!window.GatewayAlchemyFields.some(f=>f.id===id&&f.level===levels[draft.kind]))return null;
      lines.push('ingredient '+id,'collect '+id);
    }
    return lines.join('\n');
  }
  function mount({document:doc,root,onSaved,sparsePolicy,getHeight,addTrack}){
    const make=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(label,action)=>{const n=make('button',label);n.type='button';n.onclick=action;return n;};
    const label=(name,control)=>{const n=make('label',name);n.append(control);return n;};
    const details=(name,parent)=>{const n=make('details'),summary=make('summary',name);n.append(summary);parent.append(n);return n;};
    const listing=make('div');
    const hint=make('span',undefined,'sheet-mode-hint');
    const mode=button('Build recipe',()=>setMode(!root.hasAttribute('data-building-recipe')));
    function setMode(enabled){
      root.toggleAttribute('data-building-recipe',enabled);
      mode.textContent=enabled?'Back to table':'Build recipe';
      mode.setAttribute('aria-pressed',String(enabled));
      mode.title=enabled?'Return to browsing without losing your draft':'Tick fields to build a recipe';
      hint.hidden=!enabled;
      hint.textContent='Tick fields to draft a recipe. Choose a save option to keep it.';
    }
    setMode(false);
    root.append(listing);
    let session,sheet,followSerial=0;
    // The chooser only changes presentation. Arming, fetching and retention
    // are independent and never triggered by opening a saved collection.
    const hiddenFields=new Set();
    const chooser=make('div',undefined,'sheet-field-chooser');
    chooser.popover='auto';chooser.setAttribute('role','dialog');chooser.setAttribute('aria-label','Table fields');
    const fieldsButton=button('Fields',()=>chooser.matches(':popover-open')?chooser.hidePopover():showFields());
    fieldsButton.setAttribute('aria-haspopup','dialog');fieldsButton.setAttribute('aria-expanded','false');
    const focusPanel=make('section',undefined,'sheet-collection');
    let focused=null,focusRequest,focusHeight,registryRequest,focusOffset=0,focusStamp;
    // Select fields by producer and vial, and pin the revision the user chose.
    // A value's own keys never establish its Bitcoin position.
    const selected=new Map();
    const rowKinds={block:'blocks',tx:'transactions',input:'inputs',output:'outputs',witness:'witnesses',token:'script'};
    const indices=['tx_index','input_index','output_index','item_index','token_index'];
    const positionKey=row=>indices.map(k=>row[k]??'').join('/');
    function descriptor(entry,vial){
      const id=JSON.stringify([entry.id,vial.id]);
      const owner=vial.level==='token'?/^(?:decoded_)?(input|output|witness)_/.exec(vial.source)?.[1]:null;
      return {id,recipe:entry.id,revision:entry.revision,key:vial.id,kinds:(vial.tableLevels||[vial.level]).map(level=>rowKinds[level]).filter(Boolean),owner,
        label:entry.title+' · '+vial.label,opcode:vial.opcode,
        open:()=>focusCollection(entry.id,vial.id,vial.label,undefined,entry.title,undefined,vial.opcode)};
    }
    // The API reads a verified block slot per request. Limit concurrency even
    // when many block-level columns are enabled together.
    const queue=[];
    let busy=0;
    function pump(){
      while(busy<4&&queue.length){
        const job=queue.shift();
        if(job.signal.aborted){job.reject(job.signal.reason);continue}
        busy++;
        request(job.url,undefined,job.signal).then(job.resolve,job.reject).finally(()=>{busy--;pump()});
      }
    }
    const readPage=(url,signal)=>new Promise((resolve,reject)=>{queue.push({url,signal,resolve,reject});pump()});
    // Batch only independent block cells. Keep the original page verifier for
    // each height, including the fallback for large individual results.
    async function joinBlocks(column,cells,coords,signal,resize){
      if(cells.length===1)return joinSaved(column,cells,coords,signal,resize);
      const blocks=cells.map(({data})=>data.height+':'+data.block_hash).join(',');
      const query=new URLSearchParams({recipe:column.recipe,revision:column.revision,collection:column.key,blocks});
      try{
        const {pages}=await readPage('/api/v1/table/saved-blocks?'+query,signal);
        if(signal.aborted)return;
        if(!Array.isArray(pages)||pages.length!==cells.length)throw Error('Incomplete result');
        cells.forEach((cell,i)=>{
          const page=pages[i];
          if(page?.height!==cell.data.height||page?.block_hash!==cell.data.block_hash){
            cell.content.textContent='Block changed';
          }else if(page.error==='Read separately'){
            joinSaved(column,[cell],coords,signal,resize);
          }else if(page.error){
            cell.content.textContent=['Block changed','Recipe changed'].includes(page.error)?page.error:'Unreadable result';
          }else{
            joinSaved(column,[cell],coords,signal,resize,undefined,page);
          }
        });
      }catch{
        if(signal.aborted)return;
        for(const {content} of cells)content.textContent='Could not load saved results';
      }
      resize?.();
    }
    async function joinSaved(column,cells,coords,signal,resize,parentUnit,blockPage){
      const {height,block_hash}=cells[0].data;
      const query=new URLSearchParams({height,block_hash,recipe:column.recipe,collection:column.key,limit:200});
      for(const k of indices.slice(0,4))if(count(coords[k]))query.set(k,coords[k]);
      // Transaction rows can be sorted, sparse or filtered. Ask for their
      // original positions together, without paging through unrelated rows.
      const visibleTx=column.kinds.includes('transactions')&&cells.length<=200&&
        indices.every(k=>coords[k]==null)&&cells.every(({data})=>count(data.tx_index)&&
          data.height===height&&data.block_hash===block_hash&&indices.slice(1).every(k=>data[k]==null))
        ?new Set(cells.map(({data})=>data.tx_index)):null;
      if(visibleTx)query.set('tx_indices',[...visibleTx].join(','));
      const targets=new Map(cells.map(c=>[positionKey(c.data),{...c,matches:0}]));
      let stamp,offset=0;
      try{
        if(!hash(block_hash)||!count(height))throw Error('Missing block position');
        for(;;){
          query.set('offset',offset);
          const result=blockPage??await readPage('/api/v1/table/saved?'+query,signal);
          if(signal.aborted)return;
          if(result.height!==height||result.block_hash!==block_hash)throw Error('Block changed');
          const coverage=result.coverage.find(c=>c.index===column.recipe);
          if(!coverage)throw Error('Recipe unavailable');
          if(coverage.revision!==column.revision)throw Error('Recipe changed');
          const signature=JSON.stringify([result.total,coverage.unit,coverage.state,coverage.row_count]);
          if(parentUnit&&coverage.unit!==parentUnit||offset&&signature!==stamp)throw Error('Saved results changed');
          stamp=signature;
          if(coverage.state==='not_run')throw Error('Not indexed');
          if(!['covered','checked_empty'].includes(coverage.state))throw Error('Unreadable result');
          if(blockPage&&(!count(result.total)||!Array.isArray(result.rows)||result.rows.length!==Math.min(2,result.total)||
            result.rows.some(row=>!row||indices.some(k=>row[k]!=null))))throw Error('Invalid block result');
          if(visibleTx&&(!Array.isArray(result.rows)||result.rows.some(row=>
            !row||!visibleTx.has(row.tx_index)||indices.slice(1).some(k=>row[k]!=null))))
            throw Error('Invalid transaction result');
          if(!visibleTx&&!offset&&result.total>4000){
            // Restrict very large joins to the visible positions. A snapshot
            // must never silently drop matches beyond a client-side row cap.
            const k=indices.find(k=>count(cells[0].data[k])&&!count(coords[k])&&k!=='token_index');
            if(k&&cells.every(c=>count(c.data[k]))){
              const groups=new Map();
              for(const cell of cells){
                const pos=cell.data[k];
                if(!groups.has(pos))groups.set(pos,[]);
                groups.get(pos).push(cell);
              }
              for(const [pos,subset] of groups)joinSaved(column,subset,{...coords,[k]:pos},signal,resize,coverage.unit);
              return;
            }
          }
          for(const row of result.rows){
            if(row.index!==column.recipe||row.revision!==column.revision)throw Error('Recipe changed');
            const cell=targets.get(positionKey(row));
            if(!cell)continue;
            if(count(cell.data.tx_index)&&(!hash(cell.data.txid)||row.txid!==cell.data.txid)){
              cell.conflict=true;continue;
            }
            const f=row.fields||{};
            if(f.bottle===column.key&&Object.hasOwn(f,'value'))cell.value=f.value;
            else if(Object.hasOwn(f,column.key))cell.value=f[column.key];
            else cell.conflict=true;
            cell.matches++;
          }
          if(blockPage){
            // The bounded page contains only block-level matches for this vial.
            const cell=targets.values().next().value;
            if(cell.matches!==result.rows.length)throw Error('Invalid block result');
            cell.matches=result.total;
            break;
          }
          offset+=result.rows.length;
          if(!count(result.total)||offset>result.total)throw Error('Invalid result count');
          if(offset===result.total)break;
          if(result.next_offset!==offset||!result.rows.length)throw Error('Incomplete result');

        }
        for(const {content,value:val,matches,conflict} of targets.values()){
          content.replaceChildren();
          if(conflict||!matches){
            content.textContent=conflict?'Position mismatch':'No match';
          }else if(matches>1){
            content.append(button(matches+' matches',()=>focusCollection(column.recipe,column.key,column.label,height)));
          }else{
            if(window.GatewayBottleTable?.mount(content,val,column.key,{opcode:column.opcode}))content.dataset.savedBottle='';
            else content.append(make('span',typeof val==='number'?val.toLocaleString('en-US'):val==null?'—':typeof val==='object'?JSON.stringify(val):String(val)));
          }
        }
      }catch(error){
        if(signal.aborted)return;
        for(const {content} of cells)content.textContent=error.message;
      }
      resize?.();
    }
    const recipeFields={
      columns(kind,coords){
        const owner=count(coords.item_index)?'witness':count(coords.output_index)?'output':'input';
        return [...selected.values()].filter(c=>c.kinds.includes(kind)&&(!c.owner||owner===c.owner));
      },
      render(column,cells,coords,signal,resize){
        if(!cells.length)return;
        if(column.kinds.includes('blocks')&&!count(coords.height)){
          const valid=[];
          for(const cell of cells){
            if(count(cell.data.height)&&hash(cell.data.block_hash))valid.push(cell);
            else cell.content.textContent='Missing block position';
          }
          for(let i=0;i<valid.length;i+=10)joinBlocks(column,valid.slice(i,i+10),coords,signal,resize);
        }
        else joinSaved(column,cells,coords,signal,resize);
      }
    };
    function refreshPublished(id,revision,from,to){
      if(root.hidden||doc.hidden||root.closest('[hidden]'))return;
      if(focused?.id===id&&focusHeight>=from&&focusHeight<=to&&focusPanel.isConnected)
        showCollection(focusHeight,focusOffset,true,true);
      if(!selected.size)return;
      for(const n of listing.querySelectorAll('.btc-sheet'))n.gatewaySheet?.refreshPublished(id,revision,from,to);
    }
    function refreshRecipes(){
      if(!selected.size)return;
      for(const n of listing.querySelectorAll('.btc-sheet'))n.gatewaySheet?.refreshRecipes();
    }
    function applyFields(){
      listing.querySelectorAll('.btc-sheet').forEach(n=>n.gatewaySheet?.applyFields());
    }
    function closeCollection(){
      focusRequest?.abort();focusPanel.remove();focused=null;focusHeight=undefined;
      fieldsButton.setAttribute('aria-pressed','false');fieldsButton.title='Table fields';
    }
    function showFields(){
      const {columns,titles,display}=window.GatewayBitcoinSheet;
      const heading=make('div',undefined,'sheet-chooser-heading');
      const close=()=>{chooser.hidePopover();fieldsButton.focus()};
      heading.append(make('strong','Table fields'),button('Close',close));
      const search=make('input');search.type='search';search.placeholder='Find a field or recipe';search.setAttribute('aria-label','Find a field or recipe');
      const list=make('div',undefined,'sheet-chooser-list');
      const all=button('Show all Bitcoin columns',()=>{hiddenFields.clear();applyFields();list.querySelectorAll('label[data-choice] input').forEach(n=>n.checked=true)});
      chooser.replaceChildren(heading,search,all,list);
      if(focused)heading.insertBefore(button('Clear selection',()=>{closeCollection();close()}),heading.lastChild);
      const saved=details('Saved recipes',list);saved.open=true;
      const loading=make('p','Reading recipes…');saved.append(loading);
      function filter(){
        const needle=search.value.trim().toLowerCase();
        for(const section of list.children){
          const entries=Array.from(section.querySelectorAll('[data-choice]'));
          for(const item of entries)item.hidden=!!needle&&!item.dataset.choice.includes(needle);
          section.hidden=entries.length>0&&entries.every(item=>item.hidden);
          if(needle&&!section.hidden)section.open=true;
        }
      }
      search.oninput=filter;
      for(const [kind,keys] of Object.entries(columns)){
        const section=details(titles[kind],list);section.open=kind==='blocks';
        for(const [i,key] of keys.entries()){
          const box=make('input'),id=kind+'.'+key;
          box.type='checkbox';box.checked=!hiddenFields.has(id);box.disabled=i===0;
          const item=label(display(key),box);item.prepend(box);
          item.dataset.choice=(titles[kind]+' '+display(key)+' '+key).toLowerCase();
          if(/(^|_)(offset|length)$/.test(key)||['difficulty_period','halving_era','subsidy_sats','height','block_hash','txid','wtxid','coinbase','weight','stripped_size'].includes(key))item.append(make('small','Derived'));
          box.onchange=()=>{if(box.checked)hiddenFields.delete(id);else hiddenFields.add(id);applyFields()};
          section.append(item);
        }
      }
      registryRequest?.abort();registryRequest=new AbortController();
      const signal=registryRequest.signal;
      request('/api/v1/index/recipe-tracks',undefined,signal).then(({recipes})=>{
        if(signal.aborted)return;
        let removed=false;
        for(const [id,c] of selected){
          if(!recipes?.some(d=>d.id===c.recipe&&d.revision===c.revision)){selected.delete(id);removed=true}
        }
        if(removed)applyFields();
        for(const d of recipes||[]){
          for(const child of window.GatewayCollections?.describe(d)||[]){
            const column=descriptor(d,child),name=column.label;
            const choice=make('div',undefined,'sheet-recipe-choice');
            const levels=column.kinds.map(k=>titles[k]).join(' / ');
            const open=button(levels?'Browse':name,()=>{close();column.open()});
            open.setAttribute('aria-label','Browse '+name);
            open.setAttribute('aria-pressed',String(focused?.id===d.id&&focused?.key===child.id));
            if(levels){
              const box=make('input');box.type='checkbox';box.checked=selected.get(column.id)?.revision===column.revision;
              box.setAttribute('aria-label','Show '+name+' in '+levels);
              box.onchange=()=>{if(box.checked)selected.set(column.id,column);else selected.delete(column.id);applyFields()};
              const caption=label(name,box);caption.prepend(box);caption.append(make('small',levels));choice.append(caption);
            }else open.append(make('small',child.level));
            choice.dataset.choice=(name+' '+child.id+' '+child.level+' '+levels).toLowerCase();
            choice.append(open);saved.append(choice);
          }
        }
        if(saved.querySelector('button'))loading.remove();else loading.textContent='No saved recipe fields.';
        filter();
      }).catch(e=>{if(!signal.aborted)loading.textContent=e.message});
      chooser.showPopover({source:fieldsButton});
      fieldsButton.setAttribute('aria-expanded','true');
      const r=fieldsButton.getBoundingClientRect();
      chooser.style.right=Math.max(6,Math.min(window.innerWidth-r.right,window.innerWidth-chooser.offsetWidth-6))+'px';
      chooser.style.bottom=Math.max(6,window.innerHeight-r.top+4)+'px';search.focus();
    }
    chooser.addEventListener('toggle',e=>{if(e.newState==='closed'){fieldsButton.setAttribute('aria-expanded','false');registryRequest?.abort()}});
    root.append(chooser);
    async function focusCollection(id,key,name,height,recipeTitle,path,opcode){
      if(!id||!key)return;
      closeCollection();focused={id,key,name,recipeTitle,path,opcode};
      fieldsButton.setAttribute('aria-pressed','true');fieldsButton.title=[recipeTitle,name].filter(Boolean).join(' · ');
      const active=focused;
      if(!sheet)activate();
      const playhead=height??getHeight?.();
      const h=count(playhead)?playhead:sheet.first()??0;
      await sheet.reveal(h,false,()=>focused===active);
      if(focused===active)showCollection(h);
    }
    window.addEventListener('gateway:show-collection',event=>{
      const {recipeId,collection,height,label,recipeTitle,path,opcode}=event.detail||{};
      focusCollection(recipeId,collection,label||collection,height,recipeTitle,path,opcode);
    });
    function refreshTable(){
      if(root.hidden)return;
      if(focused&&focusPanel.isConnected&&!doc.hidden&&!root.closest('[hidden]'))showCollection(focusHeight,focusOffset,true,true);
      refreshRecipes();
      return sheet?.refresh();
    }
    const collectionPageSize=30;
    function showCollection(h,offset=0,force=false,quiet=false){
      const target=sheet?.target(h);
      if(!focused||!target)return;
      if(!force&&focusHeight===h&&focusPanel.parentElement===target.inner)return;
      focusRequest?.abort();focusRequest=new AbortController();
      const signal=AbortSignal.any([session.signal,focusRequest.signal]),{id,key,name}=focused;
      focusHeight=h;focusOffset=offset;
      target.inner.prepend(focusPanel);
      const title=make('strong',[focused.recipeTitle,name].filter(Boolean).join(' · ')),state=make('span','Reading saved fields…');
      state.setAttribute('role','status');
      const bar=make('div',undefined,'sheet-collection-heading');
      const clear=button('Close',()=>{closeCollection();fieldsButton.focus({preventScroll:true})});
      bar.append(title,state);
      let revision;
      const fieldPath=focused.path;
      const browse=button(fieldPath?.length?'Browse whole collection':'Browse range',()=>window.GatewayCollectionBrowser.open({id,revision,bottle:key,height:h}));
      browse.disabled=true;
      if(window.GatewayCollectionBrowser)bar.append(browse);
      bar.append(clear);
      if(!quiet){focusStamp=undefined;focusPanel.replaceChildren(bar)}
      const params=new URLSearchParams({recipe:id,collection:key,height:h,block_hash:target.data.block_hash,offset,limit:collectionPageSize});
      request('/api/v1/table/saved?'+params,undefined,signal).then(data=>{
        if(signal.aborted)return;
        if(data.block_hash!==target.data.block_hash||data.height!==h)throw Error('The selected block changed.');
        // The saved result can shrink or disappear while a later page is open.
        if(offset&&count(data.total)&&offset>=data.total){
          if(data.total)return showCollection(h,Math.floor((data.total-1)/collectionPageSize)*collectionPageSize,true,quiet);
          focusOffset=offset=0;
        }
        const c=data.coverage.find(c=>c.index===id);
        revision=c?.revision;
        browse.disabled=!revision||c.state==='corrupt';
        const stamp=JSON.stringify([data.block_hash,c?.revision,c?.state,c?.row_count,c?.unit,data.total,offset]);
        if(quiet&&focusStamp===stamp)return;
        focusStamp=stamp;
        if(quiet)focusPanel.replaceChildren(bar);
        if(c)title.textContent=c.title+' · '+name;
        state.textContent=!c?'Recipe unavailable':c.state==='corrupt'?'Saved data needs attention':c.state==='not_run'?'Not indexed':!data.total?'Checked · no matches':'Saved · '+(offset+1)+'–'+(offset+data.rows.length)+' of '+data.total;
        if(!data.total)return;
        const wrap=make('div',undefined,'index-browser-table-wrap'),table=make('table',undefined,'index-browser-table');
        const head=table.createTHead().insertRow(),body=table.createTBody();
        table.setAttribute('aria-label',title.textContent+' at block '+h);
        for(const text of ['Position',name]){const th=make('th',text);th.scope='col';head.append(th)}
        for(const item of data.rows){
          const row=body.insertRow(),fields=item.fields||{},position={...item,height:h,block_hash:data.block_hash};
          savedRow(row,position);
          const where=row.insertCell();where.textContent=window.GatewayBitcoinSheet.blocator(position);
          if(count(item.item_index))where.append(' / witness '+item.item_index);
          if(count(item.token_index))where.append(' / token '+item.token_index);
          if(count(item.occurrence_index))where.append(' / occurrence '+item.occurrence_index);
          if(count(fields.from_height)&&fields.from_height!==h)where.append(' · from block '+fields.from_height);
          const value=fields.bottle===key?fields.value:fields[key],cell=row.insertCell();
          if(window.GatewayBottleTable?.mount(cell,value,key,{path:focused.path,opcode:focused.opcode,open:!!focused.path?.length}))cell.dataset.savedBottle='';
          else cell.textContent=typeof value==='number'?value.toLocaleString('en-US'):value==null?'—':typeof value==='object'?JSON.stringify(value):String(value);
        }
        wrap.append(table);focusPanel.append(wrap);
        if(offset)bar.insertBefore(button('Previous',()=>showCollection(h,Math.max(0,offset-collectionPageSize),true)),clear);
        if(count(data.next_offset))bar.insertBefore(button('Next',()=>showCollection(h,data.next_offset,true)),clear);
      }).catch(e=>{if(!signal.aborted){focusStamp=undefined;focusPanel.replaceChildren(bar);state.textContent=e.message}});
    }

    function selectRow(row,wait){
      ++followSerial;
      if(focused&&count(row.height))showCollection(row.height);
      doc.dispatchEvent(new CustomEvent('gateway:table-position',{detail:{row,wait}}));
    }
    function coordinates(data){
      const {height,block_hash,tx_index:txIndex,input_index:inputIndex,output_index:outputIndex,item_index:itemIndex,token_index:tokenIndex}=data;
      const kind=count(tokenIndex)?'script':count(itemIndex)?'witness':count(inputIndex)?'input':count(outputIndex)?'output':count(txIndex)?'transaction':'block';
      return {kind,height,block_hash,txIndex,inputIndex,outputIndex,itemIndex,tokenIndex,
        transactionCount:data.transaction_count,outputCount:data.output_count};
    }
    function savedRow(line,data){
      line.tabIndex=0;line.dataset.positionLink='true';
      const control='input,button,a,select,label,textarea,[data-saved-bottle]';
      line.onmousedown=e=>{if(e.detail===2&&!e.target.closest(control))e.preventDefault();};
      line.onclick=e=>{
        if(e.target.closest(control)||doc.getSelection()?.toString())return;
        const cell=e.target.closest('td,th');
        const expanded=line.querySelector('.index-browser-disclosure[aria-expanded=true]');
        if(expanded){
          if(!line.hasAttribute('aria-current'))selectRow(coordinates(data));
          expanded.click();
          return;
        }
        const disclosure=cell?.cellIndex===0&&cell.querySelector('.index-browser-disclosure');
        if(disclosure){
          disclosure.click();
          return;
        }
        if(line.hasAttribute('aria-current')&&cell?.hasAttribute('data-picked')){
          line.querySelector('.index-browser-disclosure[aria-expanded=false]')?.click();
          return;
        }
        const panel=root.closest('#indexed-fields-panel')||line.closest('#indexed-fields-panel')||root;
        panel.querySelectorAll('tr[aria-current=true]').forEach(r=>{
          r.removeAttribute('aria-current');
          r.querySelector(':scope > [data-picked]')?.removeAttribute('data-picked');
        });
        cell?.setAttribute('data-picked','');
        line.setAttribute('aria-current','true');selectRow(coordinates(data));
      };
      line.onkeydown=e=>{if(e.target===line&&['Enter',' '].includes(e.key)){e.preventDefault();line.click();}};
    }
    async function follow(value){
      const ticket=++followSerial,valid=()=>ticket===followSerial&&!session?.signal.aborted&&!root.hidden;
      if(!valid()||!count(value?.height))return;
      const path=[['blocks',value.height],['transactions',value.txIndex],['inputs',value.inputIndex],
        ['outputs',value.outputIndex],['witnesses',value.itemIndex],['script',value.tokenIndex]].filter(([,n])=>count(n));
      let grid=sheet;
      for(const [i,[kind,pos]] of path.entries()){
        if(!grid||!valid())break;
        const child=await grid.reveal(pos,i<path.length-1,valid,i===0?value.metadata?.block_hash||value.block_hash:undefined);
        if(i===0&&valid()&&focused)showCollection(pos);
        if(!child||!valid())break;
        grid=child.querySelector('.btc-sheet[data-sheet-kind="'+path[i+1][0]+'"]')?.gatewaySheet;
      }
    }
    function activate(initialHeight){
      if(session&&initialHeight===undefined)return refreshTable();
      session?.abort();
      session=new AbortController();
      listing.replaceChildren();
      sheet=window.GatewayBitcoinSheet.mount({
        parent:listing,kind:'blocks',mode,hint,fieldsButton,hiddenFields,recipeFields,request,
        onPage:rows=>{if(focused&&rows.length)showCollection(rows.some(r=>r.height===focusHeight)?focusHeight:rows[0].height)},signal:session.signal,initialHeight,
        describe:row=>'Block '+row.height,selectRow:(data,wait)=>selectRow(coordinates(data),wait),
        prepareBlock:row=>mountBlock(row,session.signal)
      });
    }
    async function request(url,body,signal){
      const options={signal,credentials:'same-origin'};
      if(body!==undefined)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const response=await fetch(url,options);
      const data=await response.json().catch(()=>({}));
      if(!response.ok)throw Error(data.error||'Request failed ('+response.status+')');
      return data;
    }

    function mountBlock(blockRow,sessionSignal){
      const panel=make('div',undefined,'sheet-expanded');
      const life=new AbortController();
      const feedback=make('p','','index-browser-status');feedback.setAttribute('role','status');
      const tree=make('div',undefined,'table-source-tree');
      const choices=new Map();
      panel.append(feedback,tree);
      let controller=null,current=blockRow,loadingBlock=false;
      function position(kind,row){
        if(kind==='blocks'||kind==='headers')return singular[kind]+' '+current.height;
        const label=singular[kind]+' '+row[ordinal[kind]];
        if(kind==='transactions')return label;
        return label+(kind==='witnesses'?' · input '+row.input_index:'')+' · transaction '+row.tx_index;
      }
      function selection(kind,row,token){
        const key=[kind,...positionFields.map(k=>row[k]??''),token?.index??''].join('/');
        let draft=choices.get(key);
        if(!draft){
          draft={id:'recipe-'+crypto.randomUUID(),kind,row,key,token,fields:new Set(),exact:true,
            height:current.height,hash:current.block_hash,name:token?'Script token '+token.index:position(kind,row),ticks:[]};
        }
        return draft;
      }
      function renderDraft(draft){
        draft.panel?.remove();draft.panel=null;
        if(!draft.fields.size)return;
        const panel=make('section',undefined,'table-field-draft'),title=make('h3',(draft.token?'Script token '+draft.token.index+' · ':'')+position(draft.kind,draft.row));
        draft.panel=panel;
        const controls=make('div',undefined,'index-browser-controls'),name=make('input');name.value=draft.name;name.maxLength=128;
        name.oninput=()=>{draft.name=name.value;edited();};
        const scope=make('select');
        for(const [value,text] of [['all','Every '+singular[draft.kind].toLowerCase()+' in each indexed block'],['exact','Only this '+singular[draft.kind].toLowerCase()+' in block '+draft.height]]){
          const option=make('option',text);option.value=value;scope.append(option);
        }
        scope.value=draft.exact?'exact':'all';scope.disabled=!!draft.token;
        const preview=details('Recipe text',panel),code=make('pre',selectionRecipe(draft));preview.append(code);
        panel.prepend(title,make('p',[...draft.fields].join(', '),'table-field-list'),controls);
        scope.onchange=()=>{draft.exact=scope.value==='exact';edited();code.textContent=selectionRecipe(draft);toAlchemy.hidden=!alchemyDraft(draft);};
        controls.append(label('Recipe name',name),label('Apply to',scope));
        const status=make('p',draft.status||'','index-browser-status');status.setAttribute('role','status');
        const actions=make('div',undefined,'table-field-actions');
        const saveRecipe=button('Save recipe',()=>save(false)),saveResult=button('Save fields for this block',()=>save(true));
        const toAlchemy=button('Open in Alchemy',()=>{
          const recipe=alchemyDraft(draft);
          if(recipe)doc.dispatchEvent(new CustomEvent('gateway:table-recipe',{detail:{recipe,title:draft.name||'Table selection',height:draft.height}}));
        });
        toAlchemy.hidden=!alchemyDraft(draft);
        actions.append(saveRecipe,saveResult,toAlchemy);
        const help=make('p','New runnable recipes appear on Timeline. Save fields for this block also stores the results here.','index-browser-status');
        panel.append(help,actions,status);draft.host.append(panel);
        const viewSaved=draft.receipt&&button('View saved fields',()=>onSaved(draft.entry.id,draft.height,true,draft.receipt.revision));
        if(viewSaved)actions.append(viewSaved);
        function edited(){
          // Preserve the saved revision for the next conditional write without
          // presenting its result as confirmation of a different draft.
          draft.receipt=null;
          viewSaved?.remove();
          draft.status=status.textContent=draft.entry?'Unsaved changes.':'';
        }
        saveRecipe.disabled=saveResult.disabled=!!draft.saving;
        async function save(publish){
          if(draft.saving)return;
          const title=draft.name.trim(),recipe=selectionRecipe(draft);
          if(!title){status.textContent='Enter a recipe name.';name.focus();return;}
          const signal=AbortSignal.any([life.signal,sessionSignal]);
          draft.saving=true;saveRecipe.disabled=saveResult.disabled=name.disabled=scope.disabled=true;
          for(const tick of draft.ticks)tick.disabled=true;
          let registered=false,placement='';
          try{
            status.textContent='Saving recipe…';
            const {entry}=await request('/api/v1/index/recipe-tracks',{id:draft.id,title,recipe,...(draft.entry?{previous_revision:draft.entry.revision}:{})},signal);
            if(signal.aborted)return;
            if(entry?.id!==draft.id||!hash(entry.revision)||entry.recipe!==recipe)throw Error('Gateway returned a different recipe revision.');
            if(draft.entry?.revision!==entry.revision)draft.receipt=null;
            if(!draft.entry)draft.placeOnSave=true;
            draft.entry=entry;registered=true;draft.status='Saved '+entry.title+'.';
            if(draft.placeOnSave&&entry.runnable&&addTrack){
              try{
                await addTrack(entry.id,entry.revision);
                draft.placeOnSave=false;
                placement=' Added to Timeline.';
              }catch(error){
                placement=' Timeline placement failed. Save again to retry. '+error.message;
              }
              if(signal.aborted)return;
            }
            if(publish){
              status.textContent='Checking and saving block '+draft.height+'…';
              const result=await request('/api/v1/table/result',{index:entry.id,revision:entry.revision,height:draft.height,block_hash:draft.hash},signal);
              if(signal.aborted)return;
              if(result.index!==entry.id||result.revision!==entry.revision||result.height!==draft.height||result.block_hash!==draft.hash||!hash(result.unit))throw Error('The saved result identity differs from the selected block.');
              draft.receipt=result;draft.status='Saved '+entry.title+' · checked block '+draft.height+'.';
            }
          }catch(error){if(!signal.aborted)draft.status=(registered&&publish?'Recipe saved. Fields could not be saved. ':'')+error.message;}
          finally{draft.saving=false;if(!signal.aborted){draft.status+=placement;for(const tick of draft.ticks)tick.disabled=false;renderDraft(draft);if(registered){onSaved(draft.id,draft.height,false);refreshRecipes();}}}
        }
      }
      function checkbox(draft,name){
        const tick=make('input');tick.type='checkbox';tick.className='sheet-keep';
        draft.ticks.push(tick);
        tick.setAttribute('aria-label','Keep '+name+' from '+position(draft.kind,draft.row));
        tick.title='Include '+name+' in a recipe for this row';
        tick.checked=draft.fields.has(name);tick.disabled=!!draft.saving;
        tick.onchange=()=>{
          if(tick.checked)draft.fields.add(name);else draft.fields.delete(name);
          if(draft.fields.size)choices.set(draft.key,draft);else choices.delete(draft.key);
          draft.status='';draft.receipt=null;
          renderDraft(draft);
        };
        return tick;
      }
      // Inputs and outputs can both observe eviction before either receives
      // its response. Share one recovery for that group, including late replies.
      let recovery;
      async function nestedRequest(url,body,signal){
        const owner=controller,previous=recovery,alreadyLoading=previous&&!previous.done;
        const {height,block_hash}=blockRow;
        const check=data=>{
          if(data.height!==height||data.block_hash!==block_hash)throw Error('The selected block changed. Refresh the table.');
        };
        const data=await request(url,body,signal);
        signal.throwIfAborted();
        check(data);
        // A collapsed block keeps its draft and sheet for reopening. Let the
        // sheet offer its normal retry instead of fetching bytes while hidden.
        if(data.state!=='missing_body'||!panel.isConnected)return data;
        if(recovery===previous&&!alreadyLoading){
          const flight={done:false};
          recovery=flight;
          const shared=AbortSignal.any([owner.signal,sessionSignal]);
          flight.promise=request('/api/v1/table/block/fetch',{height,block_hash},shared).then(result=>{
            shared.throwIfAborted();
            check(result);
            if(result.state!=='ready')throw Error('The block is unavailable.');
            if(result.storage==='gateway-raw-segment-v3')doc.dispatchEvent(new CustomEvent('gateway:table-block-opened'));
          }).finally(()=>{flight.done=true;});
        }
        await recovery.promise;
        signal.throwIfAborted();
        return request(url,body,signal);
      }
      function nested(parent,kind,coords,base={},signal=AbortSignal.any([controller.signal,sessionSignal])){
        const tokens=kind==='script';
        const rowFor=data=>({block_hash:current.block_hash,...base,...data});
        // Only selected rows need to outlive a page of the sheet.
        const pageDrafts=new WeakMap();
        window.GatewayBitcoinSheet.mount({
          parent,kind,hiddenFields,recipeFields,parentTxid:tokens?base.row.txid:base.txid,coords:{height:current.height,block_hash:current.block_hash,...coords},request:nestedRequest,signal,
          selectRow:(data,wait)=>selectRow(coordinates({height:current.height,block_hash:current.block_hash,
            transaction_count:current.transaction_count,...(tokens?base.row:base),...data}),wait),
          describe:data=>tokens?'Token '+data.token_index:position(kind,rowFor(data)),
          keep:(cell,data,key,host)=>{
            if(tokens){
              if(key!=='token_bytes'||data.error)return;
              const {owner,row}=base;
              const source={inputs:'script_sig',outputs:'script_pubkey',witnesses:'data'}[owner];
              const start=data.offset-(owner==='witnesses'?row.data_offset:row.script_offset);
              if(!count(start)||!count(data.length)||row[source]?.slice(start*2,(start+data.length)*2)!==data.token_bytes)return;
              const draft=selection(owner,row,{index:data.token_index,field:source,start,length:data.length});
              draft.host=host;draft.ticks=[];
              if(draft.panel)host.append(draft.panel);
              const tick=checkbox(draft,key);
              tick.setAttribute('aria-label',tick.getAttribute('aria-label')+' · token '+data.token_index);
              cell.append(tick);
              return;
            }
            if(!schemas[kind].split(' ').includes(key))return;
            let draft=pageDrafts.get(host);
            if(!draft){
              draft=selection(kind,rowFor(data));
              pageDrafts.set(host,draft);
              draft.host=host;
              draft.ticks=[];
              if(draft.panel)host.append(draft.panel);
            }
            cell.append(checkbox(draft,key));
          },
          expand:(section,data,childSignal)=>{
            const row=rowFor(data);
            const tx={tx_index:row.tx_index,txid:row.txid,output_count:row.output_count};
            if(kind==='transactions'){
              nested(section,'inputs',{tx_index:row.tx_index},tx,childSignal);
              nested(section,'outputs',{tx_index:row.tx_index},tx,childSignal);
            }else{
              const selector={...coords,[ordinal[kind]]:row[ordinal[kind]]};
              if(kind==='inputs')nested(section,'witnesses',selector,{...tx,input_index:row.input_index},childSignal);
              nested(section,'script',selector,{owner:kind,row},childSignal);
            }
          }
        });
      }
      function overview(data){
        current=data;
        tree.replaceChildren();
        feedback.replaceChildren();
        feedback.hidden=true;
        const {offset:header_offset,length:header_length,...header}=data.header;
        view.update({...header,body_source:data.storage==='temporary'?'Temporary':'Local',header_offset,header_length,offset:0,length:data.length,
          transaction_count:data.transaction_count,count_offset:data.count_offset,count_length:data.count_length});
        nested(tree,'transactions',{});
      }
      async function openBlock(){
        controller?.abort();controller=new AbortController();recovery=undefined;
        const signal=AbortSignal.any([controller.signal,sessionSignal]);
        const {height,block_hash}=blockRow;
        loadingBlock=true;
        tree.replaceChildren();
        feedback.hidden=false;
        feedback.textContent='Loading transactions...';
        try{
          const url='/api/v1/table/block';
          const check=data=>{
            if(data.height!==height||!hash(data.block_hash)||data.block_hash!==block_hash)
              throw Error('The selected block changed. Refresh the table.');
          };
          const retain=await sparsePolicy?.();
          if(signal.aborted)return;
          let data;
          if(!retain){
            data=await request(url+'?'+new URLSearchParams({height,block_hash}),undefined,signal);
            if(signal.aborted)return;
            check(data);
          }
          if(retain||data.state==='missing_body'){
            data=await request(url+'/fetch',{height,block_hash},signal);
            if(signal.aborted)return;
            check(data);
          }
          if(data.state!=='ready')throw Error('The block is unavailable.');
          overview(data);
          if(retain)doc.dispatchEvent(new CustomEvent('gateway:table-block-opened'));
        }catch(error){
          if(signal.aborted)return;
          feedback.hidden=false;
          feedback.replaceChildren(make('span','Could not load transactions. '+error.message+' '),button('Retry',openBlock));
        }finally{
          if(!signal.aborted)loadingBlock=false;
        }
      }
      // A block row can be used as a recipe template even before its body is fetched.
      const draft=selection('blocks',blockRow);
      const view={
        panel,
        async open(){
          if(!controller)return openBlock();
          if(loadingBlock||current.storage==='gateway-raw-segment-v3')return;
          if(await sparsePolicy?.()&&panel.isConnected&&!loadingBlock)return openBlock();
        },
        close(){
          if(loadingBlock){controller.abort();controller=null;loadingBlock=false;}
        },
        bind(host){
          draft.host=host;draft.ticks=[];
          host.replaceChildren();
          if(draft.panel)host.append(draft.panel);
        },
        keep(cell,key){
          cell.append(checkbox(draft,key));
          if(key==='block_hash'){
            const raw=make('label','Raw bytes','sheet-raw-choice');
            raw.title='Include the entire serialized block in this recipe';
            raw.prepend(checkbox(draft,'raw'));cell.append(raw);
          }
        },
        hasDraft(){return choices.size>0||draft.saving;},
        dispose(){life.abort();controller?.abort();}
      };
      return view;
    }
    function cancelFollow(){
      ++followSerial;
      if(chooser.matches(':popover-open'))chooser.hidePopover();
    }
    // Resolving a selected block can update its raw availability without
    // publishing recipe results. A changed page or block hash still causes
    // the sheet to render again and authenticate all of its saved columns.
    function refreshBlockView(){
      if(focused)return refreshTable();
      if(!root.hidden)return sheet?.refresh();
    }
    return {activate,follow,savedRow,cancelFollow,refresh:refreshTable,refreshBlockView,refreshPublished};
  }
  // Give each source its own scroll container. Hiding the Bitcoin sheet keeps
  // its grid, paging, filters and unsaved recipe draft in the same DOM.
  function mountSources({panel,bitcoin,browser,selectTable,navigate}){
    const doc=panel.ownerDocument;
    const toolbar=doc.createElement('div'),switcher=doc.createElement('div'),host=doc.createElement('div');
    toolbar.className='table-source-bar';
    switcher.className='table-source-switch';
    switcher.setAttribute('role','group');switcher.setAttribute('aria-label','Table source');
    host.id='table-collections';
    const source=(name,target,address)=>{
      const control=doc.createElement('button');
      control.type='button';control.id='table-source-'+name.toLowerCase();control.textContent=name;
      control.setAttribute('aria-controls',target.id);
      control.onclick=()=>{if(target.hidden)navigate(address)};
      switcher.append(control);
      return control;
    };
    const blocks=source('Bitcoin',bitcoin,'table.gateway');
    const collections=source('Collections',host,'collections.gateway');
    toolbar.append(switcher);
    panel.append(toolbar,bitcoin,host);
    function display(saved){
      panel.dataset.tableSource=saved?'collections':'bitcoin';
      bitcoin.hidden=saved;host.hidden=!saved;
      blocks.setAttribute('aria-pressed',String(!saved));
      collections.setAttribute('aria-pressed',String(saved));
    }
    display(false);
    function open(detail={}){
      selectTable();
      browser.suspend();
      display(true);
      host.scrollTop=0;
      return window.GatewayCollectionBrowser.mount(host,detail);
    }
    function dismiss(){
      const wasOpen=!host.hidden;
      window.GatewayCollectionBrowser.dismiss();
      if(wasOpen)display(false);
      return wasOpen;
    }
    function close(){
      const hadFocus=host.contains(doc.activeElement);
      if(dismiss()&&!panel.hidden){
        browser.activate();
        if(hadFocus)blocks.focus({preventScroll:true});
      }
    }
    function activate(height){
      if(!bitcoin.hidden)browser.activate(height);
    }
    return {open,close,dismiss,activate};
  }
  return {mount,mountSources,selectionRecipe};
})();
