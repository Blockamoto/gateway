'use strict';
window.GatewayBitcoinSheet=(()=>{
  // The left side follows source identity and wire order. Measurements,
  // offsets and user calculations stay to their right at every nesting level.
  const layout={
    blocks:{
      ids:['height','block_hash'],
      raw:['version','previous_hash','merkle_root','timestamp','bits','nonce','transaction_count'],
      derived:['length','offset','header_offset','header_length','count_offset','count_length','difficulty_period','halving_era','subsidy_sats']
    },
    transactions:{
      ids:['tx_index','txid'],
      raw:['version','marker','flag','input_count','output_count','locktime'],
      derived:['length','stripped_size','weight','has_witness','wtxid','coinbase','offset']
    },
    inputs:{
      ids:['input_index'],
      raw:['prev_txid','prev_vout','script_sig','sequence','item_count'],
      derived:['length','script_length','offset','script_offset']
    },
    outputs:{
      ids:['output_index'],
      raw:['value_sats','script_pubkey'],
      derived:['length','script_length','offset','script_offset']
    },
    script:{
      ids:['token_index'],
      raw:['token_bytes','data'],
      derived:['opcode','is_push','length','offset','data_offset','data_length','error']
    },
    witnesses:{
      ids:['item_index'],
      raw:['item_count','data'],
      derived:['length','data_length','offset','data_offset','script_candidate']
    }
  };
  const columns=Object.fromEntries(Object.entries(layout).map(([scope,{ids,raw,derived}])=>[scope,[...ids,...raw,...derived]]));
  const names={
    difficulty_period:'Difficulty period',halving_era:'Halving era',subsidy_sats:'Subsidy (sats)',
    token_index:'Token',token_bytes:'Token bytes',is_push:'Push',error:'Error',height:'Height',transaction_count:'Transactions',previous_hash:'Previous hash',merkle_root:'Merkle root',
    header_offset:'Header offset',header_length:'Header bytes',count_offset:'Count offset',count_length:'Count bytes',
    block_hash:'Block hash',tx_index:'Transaction',txid:'Transaction ID',wtxid:'Witness txid',
    input_index:'Input',output_index:'Output',item_index:'Witness item',input_count:'Inputs',output_count:'Outputs',
    length:'Bytes',has_witness:'Witness',prev_txid:'Previous txid',prev_vout:'Previous output',item_count:'Witness items',
    value_sats:'Value (sats)',script_pubkey:'Locking script',script_sig:'Input script',script_length:'Script bytes',
    data_length:'Data bytes',data:'Witness data',locktime:'Lock time',stripped_size:'Stripped bytes',script_candidate:'Script candidate'
  };
  const titles={blocks:'Blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',witnesses:'Witness items',script:'Script tokens'};
  const textFields=new Set(['token_bytes','is_push','error','previous_hash','merkle_root','block_hash','txid','wtxid','prev_txid','script_pubkey','script_sig','data','has_witness','coinbase','script_candidate']);
  const display=k=>names[k]||k[0].toUpperCase()+k.slice(1).replaceAll('_',' ');
  const number=n=>n.toLocaleString('en-US');
  const pageSize=30;

  // The panel scrolls vertically, but each grid has its own horizontal scroller.
  // Pin the actual table head so its controls and column widths stay in sync.
  function pinHeaders(panel,listing,signal){
    let frame;
    function update(){
      frame=undefined;
      const top=panel.getBoundingClientRect().top+panel.clientTop;
      const grids=Array.from(listing.querySelectorAll('.sheet-grid'),table=>({
        head:table.tHead,rect:table.getBoundingClientRect(),height:table.tHead.offsetHeight
      }));
      // A nested section takes the place of the current heading as it reaches the top.
      let boundary=Infinity;
      for(let i=grids.length-1;i>=0;i--){
        const {head,rect,height}=grids[i];
        const y=Math.max(0,Math.min(top-rect.top,Math.min(rect.bottom,boundary)-rect.top-height));
        const move=y?'translateY('+y+'px)':'';
        if(head.style.transform!==move)head.style.transform=move;
        if(rect.bottom>top&&rect.height)boundary=rect.top;
      }
    }
    function schedule(){if(frame===undefined)frame=requestAnimationFrame(update);}
    const resize=new ResizeObserver(schedule);
    resize.observe(panel);resize.observe(listing);
    panel.addEventListener('scroll',schedule,{passive:true,signal});
    signal.addEventListener('abort',()=>{resize.disconnect();cancelAnimationFrame(frame);},{once:true});
    schedule();
  }

  // Position labels are presentation only. Sort, filter and select by the original numeric index.
  function blocator({height,tx_index:tx,input_index:input,output_index:output}){
    if(!Number.isSafeInteger(tx))return String(height);
    const parent=tx+'.'+height;
    if(Number.isSafeInteger(input))return 'i'+input+'.'+parent;
    return Number.isSafeInteger(output)?output+'.'+parent:parent;
  }
  function mount({parent,kind,coords={},ancestors={},mode,hint,fieldsButton,hiddenFields,recipeFields,parentTxid,onPage,selectRow,request,signal,initialHeight,expand,describe,keep,prepareBlock}){
    const doc=parent.ownerDocument;
    function el(tag,text,cls){
      const n=doc.createElement(tag);
      if(text!==undefined)n.textContent=text;
      if(cls)n.className=cls;
      return n;
    }
    const name=kind==='script'&&coords.item_index!==undefined?'Witness as script':titles[kind],keys=columns[kind],primary=keys[0],blocks=kind==='blocks';
    const title=blocks?'Block height':display(primary);
    const sheet=el('section',undefined,'btc-sheet');
    function button(text,label,action){
      const b=el('button',text);b.type='button';b.setAttribute('aria-label',label);b.onclick=action;return b;
    }
    const footer=el('footer',undefined,'sheet-footer');
    const pager=el('div',undefined,'sheet-pager');
    const status=el('span','','sheet-page-status');status.setAttribute('role','status');
    const prev=button('\u2039','Previous '+name,()=>load(Math.max(0,offset-pageSize)));
    const next=button('\u203a','Next '+name,()=>load(offset+pageSize));
    const reset=button('Reset','Reset '+name,()=>{
      query={};sort=primary;order='asc';leaveJump();load(0);
    });
    reset.hidden=true;
    let failedPage=null;
    const retry=button('Retry','Retry '+name,()=>{
      if(!signal.aborted&&failedPage!==null)load(failedPage);
    });
    retry.hidden=true;
    pager.append(el('strong',name),status,reset,retry,prev,next);
    if(fieldsButton)pager.append(fieldsButton);
    if(mode)pager.append(mode);
    footer.append(pager);
    if(hint)footer.append(hint);
    const wrap=el('div',undefined,'sheet-scroll');
    const table=el('table',undefined,'sheet-grid');table.setAttribute('aria-label',name);
    const head=table.createTHead(),header=head.insertRow(),body=table.createTBody();
    wrap.append(table);sheet.append(wrap);parent.append(sheet);
    (blocks?parent:sheet).append(footer);
    const panel=sheet.closest('#indexed-fields-panel');
    if(blocks){
      parent.classList.add('sheet-listing');
      if(panel)pinHeaders(panel,parent,signal);
    }
    // Give each grid its own scroll range, independent of its parents and children.
    function linkFooterScroll(){
      const bar=el('div',undefined,'sheet-bottom-scroll'),track=el('div');
      bar.setAttribute('role','region');
      bar.setAttribute('aria-label','Scroll '+name+' horizontally');
      bar.tabIndex=0;
      bar.append(track);
      footer.prepend(bar);
      const followGrid=()=>{
        bar.scrollLeft=wrap.scrollLeft;
        sheet.toggleAttribute('data-more-right',wrap.scrollWidth-wrap.clientWidth-wrap.scrollLeft>1);
      };
      let idle;
      wrap.addEventListener('scroll',()=>{
        followGrid();
        if(blocks)return;
        // Touch and horizontal wheel scrolling can start without a hover.
        bar.setAttribute('data-scrolling','');
        clearTimeout(idle);
        idle=setTimeout(()=>bar.removeAttribute('data-scrolling'),900);
      },{passive:true,signal});
      bar.addEventListener('scroll',()=>{wrap.scrollLeft=bar.scrollLeft;},{passive:true,signal});
      const resize=new ResizeObserver(()=>{
        bar.hidden=wrap.scrollWidth<=wrap.clientWidth;
        track.style.width=(bar.clientWidth+wrap.scrollWidth-wrap.clientWidth)+'px';
        followGrid();
      });
      resize.observe(wrap);resize.observe(table);resize.observe(bar);
      signal.addEventListener('abort',()=>{clearTimeout(idle);resize.disconnect();},{once:true});
    }
    linkFooterScroll();
    let sort=primary,order='asc',offset=0,query={},serial=0,flight,autofocus=initialHeight;
    let displayed=[],lastTotal,refreshPending=false;
    const opened=new Map(),blockViews=new Map(),targets=new Map();
    function dropExpansion(identity){
      const entry=opened.get(identity);
      entry.controller?.abort();
      entry.child.remove();
      opened.delete(identity);
    }
    let ready,returnView;
    const back=button('Return to filters','Return to '+name+' filters',()=>{
      if(!returnView)return;
      ({query,sort,order}=returnView);
      const start=returnView.offset;
      leaveJump();
      load(start);
    });
    back.hidden=true;pager.insertBefore(back,reset);
    function leaveJump(){returnView=null;back.hidden=true;}
    function mark(line,key){
      const root=panel||parent;
      root.querySelectorAll('tr[aria-current=true]').forEach(row=>{
        row.removeAttribute('aria-current');
        delete row.dataset.pickedKey;
        row.querySelector(':scope > [data-picked]')?.removeAttribute('data-picked');
      });
      if(key!==undefined){
        line.dataset.pickedKey=key;
        line.cells[headers[keys.indexOf(key)].cellIndex].setAttribute('data-picked','');
      }
      line.setAttribute('aria-current','true');
    }
    async function reveal(position,openChild,valid,expectedHash){
      await ready;
      if(signal.aborted||!valid())return;
      if(!targets.has(position)){
        const first=Number(query.from||0),last=first+lastTotal-1;
        if(sort!==primary||Object.keys(query).some(k=>k.includes('.'))||position<first||position>last){
          if(!returnView){
            returnView={query,sort,order,offset};
            back.hidden=false;
          }
          query={};sort=primary;order='asc';
        }
        const rank=order==='desc'?last-position:position-Number(query.from||0);
        await load(Math.floor(rank/pageSize)*pageSize);
      }
      if(signal.aborted||!valid())return;
      const target=targets.get(position);
      if(!target||expectedHash&&target.data.block_hash!==expectedHash)return;
      mark(target.line);
      if(panel){
        const rect=target.line.getBoundingClientRect(),bounds=panel.getBoundingClientRect();
        const inset=head.offsetHeight+4;
        if(rect.top<bounds.top+inset||rect.bottom>bounds.bottom-(panel.querySelector('.sheet-listing > .sheet-footer')?.offsetHeight||0))
          panel.scrollTop+=rect.top-bounds.top-inset;
      }
      if(openChild)return target.open();
    }
    const fieldsFor=k=>k===primary?['from','to']:['min.'+k,'max.'+k,'q.'+k,'eq.'+k];
    function hasFilter(k){return fieldsFor(k).some(f=>Object.hasOwn(query,f));}
    function reflectControls(){
      reset.hidden=!Object.keys(query).length&&sort===primary&&order==='asc';
      headers.forEach((th,i)=>{
        const k=keys[i],active=hasFilter(k);
        th.toggleAttribute('data-filtered',active);
        const trigger=th.querySelector('.sheet-filter');
        trigger.title=active?'Filter '+display(k)+' (active)':'Filter '+display(k);
        if(active)trigger.setAttribute('aria-description','Filter applied');
        else trigger.removeAttribute('aria-description');
      });
    }
    function sortColumn(k,direction){
      sort=k;order=direction;load(0);
    }
    const formulas=recipeFields?.formulas;
    const headers=keys.map(k=>{
      const th=el('th');th.scope='col';th.dataset.field=k;
      const def=formulas?.definition?.(kind,k);
      const b=button(def?'':display(k),'Sort '+name+' by '+display(k),()=>{
        sortColumn(k,sort===k&&order==='asc'?'desc':'asc');
      });
      b.className='sheet-sort';
      let dismissing=false;
      const filter=button('','Filter '+name+' by '+display(k),()=>{
        if(!dismissing)openFilter(k,filter);
        dismissing=false;
      });
      // The browser light-dismisses a popover on pointer-up, before click.
      filter.onpointerdown=()=>{dismissing=filter.getAttribute('aria-expanded')==='true';};
      filter.onkeydown=()=>{dismissing=false;};
      filter.className='sheet-filter';filter.setAttribute('aria-haspopup','dialog');filter.setAttribute('aria-expanded','false');
      if(def){
        th.dataset.bitcoinFormula=k;
        const fx=button(display(k),'Inspect '+def.name+' formula',()=>formulas.inspect(kind,k,undefined,true));
        fx.title=def.source;fx.className='sheet-fx';th.append(fx);
        b.title='Sort by '+display(k);
      }
      th.append(b,filter);header.append(th);return th;
    });
    // Recipe columns are read-only joins. Never pass their IDs to Bitcoin sort/filter.
    const sizedHeaders=[...headers];
    const fitColumns=window.GatewaySheetSizing?.(table,sizedHeaders,body,signal);
    // Keep the same insertion slot for headers, cells and widths, including
    // when a field is hidden or an expanded block repaints its values.
    const formulaSlot=layout[kind].ids.length+layout[kind].raw.length;
    let formulaVersion,formulaHeaders=[];
    async function calculate(rows){
      if(!formulaHeaders.length||!rows.length||signal.aborted)return;
      const version=formulaVersion;
      const cells=rows.map(({line})=>formulaHeaders.map((th,i)=>{
        const td=line.insertCell(formulaSlot+i);
        td.dataset.formula=th.dataset.formula;
        td.append(el('div','…','sheet-value'));
        return td;
      }));
      let results,failure;
      try{results=await formulas.evaluate(kind,rows.map(row=>row.data),ancestors);}
      catch(err){failure=err.message||String(err);}
      if(signal.aborted||version!==formulas.version)return;
      for(const [i,row] of cells.entries()){
        // Each repaint replaces the cells, including when expanding a block
        // supplies previously unavailable header or body values.
        if(!body.contains(row[0]))continue;
        for(const td of row){
          const value=results?.[i]?.[td.dataset.formula];
          const error=failure||value?.error;
          const text=error?'Error':value==null?'Unknown':String(value);
          const label=el('span',text);
          if(error){td.dataset.error='';td.title=error;}
          else if(value==null)td.dataset.unknown='';
          else if(typeof value==='string'){label.className='sheet-hex';label.title=text;}
          td.firstElementChild.replaceChildren(label);
        }
      }
      fitColumns?.();
    }
    function applyFormulas(newPage=false){
      if(!formulas||signal.aborted)return;
      if(formulaVersion!==formulas.version){
        formulaVersion=formulas.version;
        for(const th of headers){
          const def=formulas.definition?.(kind,th.dataset.bitcoinFormula);
          if(def)th.toggleAttribute('data-in-recipe',formulas.included(def));
        }
        const existing=new Map(formulaHeaders.map(th=>[th.dataset.formula,th]));
        if(!newPage&&formulaHeaders.length){
          for(const {line} of targets.values())for(const th of formulaHeaders)line.deleteCell(formulaSlot);
        }
        sizedHeaders.splice(formulaSlot,formulaHeaders.length);
        formulaHeaders=formulas.fields(kind).map(field=>{
          const th=existing.get(field.name)||el('th');
          existing.delete(field.name);
          th.scope='col';th.dataset.formula=field.name;th.title=field.source;
          if(!th.firstElementChild){
            const edit=button(field.name,'Edit formula '+field.name);
            edit.className='sheet-sort';
            th.append(edit);
          }
          th.onclick=event=>{if(!event.target.closest('.sheet-resize'))formulas.inspect(kind,undefined,field.name,true);};
          return th;
        });
        for(const th of existing.values())th.remove();
        headers[formulaSlot].before(...formulaHeaders);
        sizedHeaders.splice(formulaSlot,0,...formulaHeaders);
        fitColumns?.syncHeaders();
      }else if(!newPage)return;
      for(const {line} of targets.values())line.nextElementSibling.cells[0].colSpan=sizedHeaders.length;
      calculate([...targets.values()]);
    }
    // Selection order is insertion order. Keep surviving cells (including
    // in-flight reads and manual widths) only for this exact rendered page.
    // Page changes, refresh and recovery always request fresh coverage.
    const recipeFlights=new Map();
    function applyRecipes(force=false){
      if(!recipeFields?.columns||signal.aborted)return;
      const next=recipeFields.columns(kind,coords);
      const current=[...recipeFlights.keys()];
      if(!force&&next.length===current.length&&next.every((c,i)=>c===current[i]))return;
      // Replacing a revision in the middle of the picker preserves its slot.
      if(!force)force=current.filter(c=>next.includes(c)).some((c,i)=>next[i]!==c);
      for(let i=current.length-1;i>=0;i--){
        const column=current[i];
        if(!force&&next.includes(column))continue;
        recipeFlights.get(column).abort();
        recipeFlights.delete(column);
        const slot=headers.length+formulaHeaders.length+i;
        sizedHeaders.splice(slot,1)[0].remove();
        for(const {line} of targets.values()){
          if(line.cells.length>slot)line.deleteCell(slot);
        }
      }
      for(const column of next){
        if(recipeFlights.has(column))continue;
        const flight=new AbortController();
        recipeFlights.set(column,flight);
        const th=el('th');th.scope='col';th.dataset.recipeColumn=column.id;
        const open=button(column.label,'Open collection '+column.label,column.open);
        open.className='sheet-sort';open.title=column.label+' · View saved results';
        th.append(open);header.append(th);sizedHeaders.push(th);
        const cells=[];
        for(const {data,line} of targets.values()){
          const td=line.insertCell(),content=el('div','…','sheet-value sheet-recipe-value');
          td.dataset.recipeColumn=column.id;td.append(content);
          cells.push({data:{txid:parentTxid,...coords,...data},content});
        }
        if(cells.length)recipeFields.render(column,cells,coords,AbortSignal.any([signal,flight.signal]),fitColumns);
      }
      fitColumns?.syncHeaders();
      for(const {line} of targets.values())line.nextElementSibling.cells[0].colSpan=sizedHeaders.length;
    }
    function refreshPublished(id,revision,from,to){
      if(signal.aborted||!recipeFlights.size)return;
      let i=keys.length+formulaHeaders.length;
      for(const [column,flight] of recipeFlights){
        const slot=i++;
        if(column.recipe!==id)continue;
        const cells=[];
        for(const {data,line} of targets.values()){
          const height=data.height??coords.height;
          if(column.revision===revision&&(height<from||height>to))continue;
          // An older in-flight response can only write to the detached node.
          const content=el('div','…','sheet-value sheet-recipe-value');
          line.cells[slot].replaceChildren(content);
          if(column.revision!==revision){content.textContent='Recipe changed';continue}
          cells.push({data:{txid:parentTxid,...coords,...data},content});
        }
        if(cells.length)recipeFields.render(column,cells,coords,AbortSignal.any([signal,flight.signal]),fitColumns);
      }
    }
    function applyFields(){
      applyFormulas();
      headers.forEach((th,i)=>{
        const hide=i!==0&&hiddenFields?.has(kind+'.'+keys[i])===true;
        th.hidden=hide;
        for(const {line} of targets.values())line.cells[th.cellIndex].hidden=hide;
      });
      applyRecipes();
      fitColumns?.();
    }
    function openFilter(k,trigger){
      const primaryRange=k===primary,asText=textFields.has(k),date=k==='timestamp';
      const isBool=['is_push','has_witness','coinbase','script_candidate'].includes(k);
      const caption=primaryRange?title:display(k);
      const menu=el('form',undefined,'sheet-filter-menu');
      menu.popover='auto';menu.setAttribute('role','dialog');menu.setAttribute('aria-label',name+' / '+caption);
      const close=()=>{menu.hidePopover();trigger.focus({preventScroll:true});};
      const heading=el('div',undefined,'sheet-menu-heading');
      heading.append(el('strong',caption),button('\u00d7','Close filter',close));
      const sorts=el('div',undefined,'sheet-menu-sort');
      for(const direction of ['asc','desc']){
        const label=direction==='asc'?'Ascending':'Descending';
        const action=button(label,label,()=>{close();sortColumn(k,direction);});
        action.setAttribute('aria-pressed',String(sort===k&&order===direction));
        sorts.append(action);
      }
      menu.append(heading,sorts);
      function control(label,accessible,type,value){
        const group=el('label',label);
        const n=el(type==='select'?'select':'input');
        if(type!=='select')n.type=type;
        n.setAttribute('aria-label',accessible);
        if(value!==undefined)n.value=value;
        group.append(n);menu.append(group);return n;
      }
      const [minKey,maxKey,containsKey,exactKey]=fieldsFor(k);
      let first,second,match,format;
      const ops=k==='opcode'&&window.GatewayScriptOpcodes;
      let named;
      if(ops){
        named=control('Exact opcode',caption+' name','search','');
        named.placeholder='OP_CHECKSIG or 0xac';
        const choices=el('datalist');choices.id='sheet-opcode-choices';
        for(const [byte,label] of Object.entries(ops.names))choices.append(new Option(byte,label));
        named.setAttribute('list',choices.id);menu.append(choices);
      }
      if(isBool){
        first=control('Value',caption+' value','select');
        first.append(new Option('All',''),new Option('True','true'),new Option('False','false'));
        first.value=query[exactKey]??'';
      }else if(asText){
        match=control('Match',caption+' match','select');
        match.append(new Option('Contains','contains'),new Option('Equals','equals'));
        match.value=Object.hasOwn(query,exactKey)?'equals':'contains';
        first=control('Text',name+' contains','search',query[exactKey]??query[containsKey]??'');
        first.placeholder='Enter text';first.maxLength=blocks?64:256;
      }else{
        if(date){
          format=control('Filter by','Timestamp format','select');
          format.append(new Option('Date (UTC)','date'),new Option('Unix seconds','number'));
          if(query[minKey]%86400>0||query[maxKey]%86400<86399)format.value='number';
        }
        first=control('From',primaryRange?title+' from':name+' minimum','number');
        second=control('To',primaryRange?title+' to':name+' maximum','number');
        function bounds(){
          [first,second].forEach((n,i)=>{
            const raw=query[i?maxKey:minKey];
            n.type=format?.value||'number';n.placeholder=i?'No maximum':'No minimum';
            n.value=raw===undefined?'':n.type==='date'?new Date(Number(raw)*1000).toISOString().slice(0,10):raw;
            if(primaryRange){n.min='0';n.max='2147483647';}
            if(date){n.min=n.type==='date'?'1970-01-01':'0';n.max=n.type==='date'?'2106-02-07':'4294967295';}
          });
        }
        bounds();if(format)format.onchange=()=>{bounds();place();};
      }
      if(named){
        if(query[minKey]!==undefined&&query[minKey]===query[maxKey]){
          named.value=ops.name(Number(query[minKey]))||'';first.value=second.value='';
        }
        named.oninput=()=>{if(named.value)first.value=second.value=''};
        first.oninput=second.oninput=()=>{named.value=''};
      }
      const error=el('span','','sheet-menu-error');error.setAttribute('role','alert');
      const actions=el('div',undefined,'sheet-menu-actions');
      const clear=button('Clear filter','Clear '+name+' '+display(k)+' filter',()=>apply({}));
      clear.disabled=!hasFilter(k);
      const submit=el('button','Apply');submit.type='submit';submit.setAttribute('aria-label','Apply '+name);
      actions.append(clear,submit);menu.append(error,actions);
      function apply(args){
        const draft={...query};
        for(const f of fieldsFor(k))delete draft[f];
        query=Object.assign(draft,args);leaveJump();close();load(0);
      }
      menu.onsubmit=e=>{
        e.preventDefault();
        const args={};
        if(named?.value.trim()){
          const code=ops.parse(named.value);
          if(code===undefined){error.textContent='Choose an opcode name or byte from 0 to 255.';place();return}
          args[minKey]=args[maxKey]=String(code);
        }else if(asText){
          const value=first.value.trim();
          if(value)args[isBool||match.value==='equals'?exactKey:containsKey]=value;
        }else{
          const days=first.type==='date';
          if(first.value)args[minKey]=days?first.valueAsNumber/1000:first.value;
          if(second.value)args[maxKey]=days?Math.min(4294967295,second.valueAsNumber/1000+86399):second.value;
          if(Number(args[minKey])>Number(args[maxKey])){
            error.textContent='From must be less than or equal to To.';place();return;
          }
        }
        apply(args);
      };
      // Use the top layer so an open menu is never cropped by a nested grid.
      const life=new AbortController();
      const place=()=>{
        const rect=trigger.getBoundingClientRect(),gap=6;
        const left=rect.right-menu.offsetWidth;
        menu.style.left=Math.max(gap,Math.min(left<gap?rect.left:left,window.innerWidth-menu.offsetWidth-gap))+'px';
        const below=rect.bottom+gap;
        const top=below+menu.offsetHeight<=window.innerHeight?below:rect.top-menu.offsetHeight-gap;
        menu.style.top=Math.max(gap,top)+'px';
      };
      menu.addEventListener('toggle',e=>{
        if(e.newState==='closed'){
          trigger.setAttribute('aria-expanded','false');life.abort();menu.remove();
        }
      });
      sheet.append(menu);trigger.setAttribute('aria-expanded','true');
      menu.showPopover({source:trigger});place();
      first.focus({preventScroll:true});
      window.addEventListener('resize',place,{signal:life.signal});
      const left=wrap.scrollLeft,top=panel?.scrollTop;
      for(const node of [panel,wrap])node?.addEventListener('scroll',()=>{
        if(wrap.scrollLeft!==left||panel?.scrollTop!==top)menu.hidePopover();
      },{passive:true,signal:life.signal});
    }
    function render(rows){
      const previous=body.querySelector(':scope > tr[aria-current=true]')?.dataset;
      targets.clear();
      const fragment=doc.createDocumentFragment();
      const visible=new Set();
      for(const data of rows){
        const pos=data[primary],identity=blocks?data.block_hash:pos;
        visible.add(identity);
        const line=el('tr');line.dataset.position=pos;
        let view;
        if(blocks){
          view=blockViews.get(identity);
          if(!view){
            view=prepareBlock(data);
            blockViews.set(identity,view);
          }
          view.update=dataPatch=>{
            Object.assign(data,dataPatch);
            paintCells();
            calculate([{line,data}]);
            fitColumns?.();
          };
        }
        const detail=el('tr',undefined,'sheet-extra'),cell=el('td'),inner=el('div',undefined,'sheet-inside');
        cell.colSpan=keys.length;cell.append(inner);detail.append(cell);
        const drafts=el('div',undefined,'table-field-drafts');
        inner.append(drafts);
        line.dataset.identity=String(identity);
        if(previous?.identity===String(identity)){
          line.setAttribute('aria-current','true');
          if(previous.pickedKey)line.dataset.pickedKey=previous.pickedKey;
        }
        const select=(wait,key)=>{
          mark(line,key);
          selectRow?.(data,wait);
        };
        line.tabIndex=0;
        const control='button,input,select,label,a,textarea,[data-saved-bottle]';
        line.onmousedown=event=>{
          // Keep drag-to-copy, but don't let a quick second click select a word.
          if(event.detail===2&&!event.target.closest(control))event.preventDefault();
        };
        line.onclick=event=>{
          if(event.target.closest(control)||doc.getSelection()?.toString())return;
          const picked=event.target.closest('td');
          if(picked?.matches('[data-recipe-column],[data-formula]')){
            if(picked.dataset.formula){
              formulas.inspect(kind,undefined,picked.dataset.formula);
              mark(line);
            }else select();
            picked.setAttribute('data-picked','');return;
          }
          const key=keys[headers.indexOf(sizedHeaders[picked?.cellIndex])];
          if(key!==undefined)formulas?.inspect(kind,key);
          // Selecting a calculation is local to Table. Only a second click
          // opens its source. Locators and disclosure controls still open directly.
          if(picked?.hasAttribute('data-bitcoin-formula')&&key!==primary&&!opened.has(identity)){
            if(kind!=='script'&&line.hasAttribute('aria-current')&&line.dataset.pickedKey===key)select(open(),key);
            else mark(line,key);
            return;
          }
          if(opened.has(identity)){
            closeRow();
            if(line.hasAttribute('aria-current'))mark(line,key);
            else select(undefined,key);
            return;
          }
          if(key===primary&&kind!=='script'){
            select(open(),key);
            return;
          }
          if(key!==undefined&&line.hasAttribute('aria-current')&&line.dataset.pickedKey===key){
            if(kind!=='script')open();
            return;
          }
          select(undefined,key);
        };
        line.onkeydown=event=>{
          if(event.target===line&&['Enter',' '].includes(event.key)){event.preventDefault();select();}
        };
        function open(){
          if(!opened.has(identity)){
            const child=view?.panel||el('div',undefined,'sheet-expanded');
            const entry={child,controller:view?null:new AbortController()};
            opened.set(identity,entry);inner.append(child);
            toggle.setAttribute('aria-expanded','true');
            if(view)entry.ready=view.open();
            else expand(child,data,AbortSignal.any([signal,entry.controller.signal]));
          }
          const {child,ready}=opened.get(identity);
          for(const n of child.querySelectorAll('.btc-sheet'))n.gatewaySheet?.applyFields();
          return Promise.resolve(ready).then(()=>child);
        }
        targets.set(pos,{line,data,open,inner});
        function closeRow(){
          view?.close();
          dropExpansion(identity);
          toggle.setAttribute('aria-expanded','false');
        }
        const toggle=button('',describe(data),()=>{
          if(opened.has(identity))closeRow();
          else select(open());
        });
        toggle.className='index-browser-disclosure';
        toggle.setAttribute('aria-expanded',String(opened.has(identity)));
        function paintCells(){
          const checked=formulas?.compare?.(kind,data,undefined,ancestors);
          const saved=Array.from(line.cells).slice(keys.length+formulaHeaders.length);
          line.replaceChildren();
          if(view)view.bind(drafts);
          for(const k of keys){
            const td=line.insertCell();
            td.hidden=headers[td.cellIndex].hidden;
            if(line.dataset.pickedKey===k)td.setAttribute('data-picked','');
            const proof=checked?.[k];
            let val=data[k];
            if(proof){
              td.dataset.bitcoinFormula=k;
              td.dataset.formulaCheck=proof.check;
              if(proof.check==='match'){
                if(proof.value!==null)val=typeof proof.value==='bigint'?Number(proof.value):proof.value;
                td.title=proof.source+' · Matches the source';
              }else if(proof.check==='unavailable'){
                td.title=proof.source+' · Missing source data. Showing the stored value if available.';
              }else{
                td.title=proof.source+' · '+(proof.value?.error||'Formula returned '+String(proof.value))+'. Showing the original field.';
                td.setAttribute('aria-label',String(val??'Unknown')+' · '+td.title);
              }
            }
            const content=el('div',undefined,'sheet-value');
            if(view&&k!==primary&&!['difficulty_period','halving_era','subsidy_sats'].includes(k))view.keep(content,k);
            else if(keep&&val!=null)keep(content,data,k,drafts);
            if(k===primary){
              if(kind!=='script')content.append(toggle);
              const coordinate=['blocks','transactions','inputs','outputs'].includes(kind);
              content.append(el('span',coordinate?blocator({...coords,...data}):number(pos)));
            }
            else{
              const opcode=k==='opcode'&&window.GatewayScriptOpcodes?.name(val);
              const label=el('span',opcode?opcode+' · '+val:typeof val==='number'?number(val):String(val??'—'));
              if(opcode)label.title=window.GatewayScriptOpcodes.describe(val);
              if(val==null&&blocks){
                label.title='Unavailable locally. Expand this block to fetch its bytes.';
                label.setAttribute('aria-label','Unavailable locally');
                label.className='sheet-unavailable';
              }
              if(typeof val==='string'){
                label.className='sheet-hex';
                if(val.length>20)label.title=val;
              }
              content.append(label);
            }
            td.append(content);
          }
          line.append(...saved);
        }
        paintCells();
        if(opened.has(identity))inner.append(opened.get(identity).child);
        fragment.append(line,detail);
        if(autofocus===pos&&!opened.has(identity))open();
      }
      autofocus=undefined;
      for(const key of opened.keys())if(!visible.has(key))dropExpansion(key);
      for(const [key,view] of blockViews){
        if(!visible.has(key)&&!view.hasDraft()){view.dispose();blockViews.delete(key);}
      }
      body.replaceChildren(fragment);
      applyFormulas(true);
      applyRecipes(true);
      applyFields();
      onPage?.(rows);

    }
    // Only revisit the submitted page. Never apply unfinished edits or interrupt a user request.
    function refresh(){
      if(signal.aborted||doc.hidden||sheet.closest('[hidden]'))return;
      if(flight){refreshPending=true;return;}
      return load(failedPage??offset,true);
    }
    async function load(start,quiet=false,origin=doc.activeElement){
      reflectControls();
      const ticket=++serial,begin=performance.now();
      flight?.abort();flight=new AbortController();
      const local=flight;
      const abort=()=>local.abort();
      signal.addEventListener('abort',abort,{once:true});
      const restore=target=>{
        if((!quiet||origin===retry)&&[prev,next,retry].includes(origin)&&(doc.activeElement===doc.body||doc.activeElement===origin))
          target?.focus({preventScroll:true});
      };
      if(!quiet){
        prev.disabled=next.disabled=true;retry.hidden=true;failedPage=null;
        status.textContent='Loading…';
      }
      const params=new URLSearchParams({...coords,...query,offset:start,limit:pageSize,sort,order});
      if(!blocks)params.set('view',kind);
      if(formulas)params.set('formula_data','1');
      try{
        const data=await request((blocks?'/api/v1/table/blocks?':'/api/v1/table/block?')+params,undefined,local.signal);
        if(signal.aborted||ticket!==serial)return;
        if(!blocks&&(data.height!==coords.height||data.block_hash!==coords.block_hash))throw Error('The selected block changed. Refresh the table.');
        if(!blocks&&data.state!=='ready')throw Error('Block bytes unavailable. Select Retry to check again.');
        if(!Array.isArray(data.rows)||!Number.isSafeInteger(data.total)||data.total<0)throw Error('Invalid Table response.');
        formulas?.bindPage?.(kind,data);
        // The last page can disappear between clicking Next and reading the result.
        if(start>0&&start>=data.total){
          const last=Math.max(0,Math.floor((data.total-1)/pageSize)*pageSize);
          return load(last,quiet,origin);
        }
        const samePage=quiet&&!body.hidden&&start===offset&&data.rows.length===displayed.length&&
          data.rows.every((row,i)=>row.block_hash===displayed[i].block_hash&&row.height===displayed[i].height);
        if(samePage){
          // Keep expanded transaction grids, drafts, input focus and scroll position intact.
          for(const [i,row] of data.rows.entries()){
            const old=displayed[i],patch={};
            for(const key of [...keys,'body_source',...(formulas?.sourceKeys?.(kind)||[])]){
              if(row[key]===undefined&&opened.has(row.block_hash))continue;
              if(old[key]!==row[key])patch[key]=row[key];
            }
            if(Object.keys(patch).length)blockViews.get(row.block_hash).update(patch);
          }
          if(lastTotal===data.total)return;
        }else{
          offset=start;displayed=data.rows;render(displayed);
        }
        lastTotal=data.total;
        headers.forEach((th,i)=>{
          if(keys[i]===sort)th.setAttribute('aria-sort',order==='asc'?'ascending':'descending');
          else th.removeAttribute('aria-sort');
        });
        const total=data.total,shown=data.rows.length;
        let summary=shown?number(start+1)+'–'+number(start+shown)+' of '+number(total):'No matches';
        if(!total&&kind==='script'&&!data.unfiltered_total&&!Object.keys(query).length)summary='Empty script';
        if(!total&&kind==='witnesses'&&!data.unfiltered_total&&!Object.keys(query).length)summary='Checked input · zero witness items.';
        const time=el('span');
        status.replaceChildren(el('span',summary),time);
        requestAnimationFrame(()=>{time.textContent=' · '+Math.round(performance.now()-begin)+' ms';});
        prev.disabled=start===0;next.disabled=start+shown>=total;body.hidden=!shown;
        failedPage=null;retry.hidden=true;
        const orderOfFocus=origin===prev?[prev,next]:[next,prev];
        restore(orderOfFocus.find(button=>!button.disabled)||header.querySelector('button'));
        if(!quiet&&panel){
          const delta=sheet.getBoundingClientRect().top-panel.getBoundingClientRect().top-panel.clientTop;
          if(delta<0)panel.scrollTop+=delta;
        }
      }catch(err){
        if(local.signal.aborted||ticket!==serial)return;
        if(!quiet){
          status.textContent=err.message;body.hidden=true;
          // Hidden nested reads must not recover block bytes behind an error.
          // The parent grid owns drafts and keeps them until successful paging.
          if(!blocks)for(const key of opened.keys())dropExpansion(key);
          failedPage=start;retry.hidden=false;
          restore(retry);
        }
      }finally{
        signal.removeEventListener('abort',abort);
        if(flight===local){
          flight=null;
          if(refreshPending){refreshPending=false;refresh();}
        }
      }
    }
    if(initialHeight!==undefined)query.from=String(initialHeight);
    ready=load(0);
    sheet.dataset.sheetKind=kind;
    sheet.gatewaySheet={refresh,reveal,applyFields,refreshPublished,refreshRecipes:()=>applyRecipes(true),target:height=>targets.get(height),first:()=>displayed[0]?.height};
    return sheet.gatewaySheet;
  }
  return {mount,blocator,columns,names,titles,display,layout};
})();
