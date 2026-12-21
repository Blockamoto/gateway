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
      ids:['token_index','opcode'],
      raw:['token_bytes','data'],
      derived:['is_push','length','offset','data_offset','data_length','error']
    },
    witnesses:{
      ids:['item_index'],
      raw:['item_count','data'],
      derived:['length','data_length','offset','data_offset','script_candidate']
    }
  };
  const columns=Object.fromEntries(Object.entries(layout).map(([scope,{ids,raw,derived}])=>[scope,[...ids,...raw,...derived]]));
  // One header per block. Keep formula references and row identity at block
  // scope, even when presenting its six encoded fields in their own grid.
  const headerKeys=['version','previous_hash','merkle_root','timestamp','bits','nonce'];
  const grids={...columns,blocks:columns.blocks.filter(k=>!headerKeys.includes(k)),headers:headerKeys};
  const fieldGroups=['blocks','headers','transactions','inputs','outputs','witnesses','script'];
  const defaults=()=>new Set(Object.entries(layout).flatMap(([scope,group])=>group.derived.map(k=>scope+'.'+k)));
  const names={
    difficulty_period:'Difficulty period',halving_era:'Halving era',subsidy_sats:'Subsidy (sats)',
    token_index:'Token',token_bytes:'Token bytes',is_push:'Push',error:'Error',height:'Height',transaction_count:'TX count',previous_hash:'Previous hash',merkle_root:'Merkle root',
    header_offset:'Header offset',header_length:'Header bytes',count_offset:'Count offset',count_length:'Count bytes',
    block_hash:'Block hash',tx_index:'TX index',txid:'TX ID',wtxid:'Witness TX ID',
    input_index:'Input',output_index:'Output',item_index:'Witness item',input_count:'Inputs',output_count:'Outputs',
    length:'Bytes',has_witness:'Witness',prev_txid:'Previous TX ID',prev_vout:'Previous output',item_count:'Witness items',
    value_sats:'Value (sats)',script_pubkey:'Locking script',script_sig:'Input script',script_length:'Script bytes',
    data_length:'Data bytes',data:'Witness data',locktime:'Lock time',stripped_size:'Stripped bytes',script_candidate:'Script candidate'
  };
  const titles={blocks:'Blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',witnesses:'Witness items',script:'Script tokens'};
  const textFields=new Set(['token_bytes','is_push','error','previous_hash','merkle_root','block_hash','txid','wtxid','prev_txid','script_pubkey','script_sig','data','has_witness','coinbase','script_candidate']);
  const display=k=>names[k]||k[0].toUpperCase()+k.slice(1).replaceAll('_',' ');
  const number=n=>n.toLocaleString('en-US');
  // Offsets count result rows. Only a continuous height-ordered page can
  // use the block coordinates themselves as its range.
  function pageCaption(kind,rows,start,total,sort,order,query){
    if(!rows.length)return {name:titles[kind],summary:'No matches'};
    const first=rows[0].height,last=rows[rows.length-1].height;
    if(kind==='blocks'&&sort==='height'&&order==='asc'&&
      Object.keys(query).every(k=>k==='from'||k==='to')&&
      Number.isSafeInteger(first)&&first>=0&&rows.every((row,i)=>row.height===first+i)){
      const range=first===last?number(first):number(first)+'–'+number(last);
      return {name:first===last?'Block':'Blocks',summary:range+' · '+number(total)+' total'};
    }
    return {name:kind==='blocks'?'Rows':titles[kind],
      summary:number(start+1)+'–'+number(start+rows.length)+' of '+number(total)};
  }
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
  function mount({parent,kind,coords={},ancestors={},hiddenFields=new Set(),columnsChanged,formulas,selectRow,request,signal,initialHeight,expand,describe,prepareBlock}){
    const doc=parent.ownerDocument;
    function el(tag,text,cls){
      const n=doc.createElement(tag);
      if(text!==undefined)n.textContent=text;
      if(cls)n.className=cls;
      return n;
    }
    const name=kind==='script'&&coords.item_index!==undefined?'Witness as script':titles[kind],keys=grids[kind],primary=keys[0],blocks=kind==='blocks';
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
    const pageTitle=el('strong',name);
    const rerank=button('Reapply sort / filters','Reapply sort and filters across all blocks',()=>load(offset));
    rerank.hidden=true;
    pager.append(pageTitle,status,rerank,reset,retry,prev,next);
    footer.append(pager);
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
    let ready,returnView,indexTabs;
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
      indexTabs?.main();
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
      return target.line;
    }
    const fieldsFor=k=>k===primary?['from','to']:['min.'+k,'max.'+k,'q.'+k,'eq.'+k];
    function hasFilter(k){return fieldsFor(k).some(f=>Object.hasOwn(query,f));}
    function reflectControls(){
      reset.hidden=!Object.keys(query).length&&sort===primary&&order==='asc';
      updateHeadings(headers);
      for(const view of blockViews.values())view.headerGrid?.reflect();
    }
    function updateHeadings(cells){
      for(const th of cells){
        const k=th.dataset.field,active=hasFilter(k);
        th.toggleAttribute('data-filtered',active);
        const trigger=th.querySelector('.sheet-filter');
        trigger.title=active?'Filter '+display(k)+' (active)':'Filter '+display(k);
        if(active)trigger.setAttribute('aria-description','Filter applied');
        else trigger.removeAttribute('aria-description');
        if(k===sort)th.setAttribute('aria-sort',order==='asc'?'ascending':'descending');
        else th.removeAttribute('aria-sort');
      }
    }
    function sortColumn(k,direction){
      sort=k;order=direction;load(0);
    }
    function heading(k,row){
      const th=el('th');th.scope='col';th.dataset.field=k;
      const def=formulas?.definition?.(kind,k);
      const sortKey=k;
      const b=button(def?'':display(k),'Sort '+name+' by '+display(k),()=>{
        sortColumn(sortKey,sort===sortKey&&order==='asc'?'desc':'asc');
      });
      b.className='sheet-sort';
      let dismissing=false;
      const filter=button('','Filter '+name+' by '+display(k),()=>{
        if(!dismissing)openFilter(sortKey,filter);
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
      if(formulas?.access){
        const target=def?th.firstElementChild:b,{label,detail}=formulas.access(def);
        const icon=el('span',undefined,'tf-native-access');
        icon.setAttribute('aria-hidden','true');
        target.append(icon);target.setAttribute('aria-description',label+'. '+detail);
        target.title=[target.title,label,detail].filter(Boolean).join(' · ');
      }
      th.append(b,filter);row.append(th);return th;
    }
    const headers=keys.map(k=>heading(k,header));
    const sizedHeaders=[...headers];
    const fitColumns=window.GatewaySheetSizing?.(table,sizedHeaders,body,signal);
    // Insertion is in recipe order. Then project complete rows into the
    // current view, keeping each formula result attached to its cell.
    const formulaSlot=keys.findIndex(k=>layout[kind].derived.includes(k));
    let formulaVersion,formulaHeaders=[],calculation=new AbortController(),suspended=false;
    function bindColumns(table,scope,signal,native,custom,sized,fit){
      return window.GatewayTableColumns?.attach({table,scope,signal,locked:scope==='headers'?[]:[grids[scope][0]],
        hidden:hiddenFields,changed:columnsChanged,
        columns(){
          const byKey=native.map(th=>({key:th.dataset.field,label:display(th.dataset.field),th}));
          if(custom)byKey.splice(formulaSlot,0,...custom().map(th=>({key:'formula:'+th.dataset.formula,label:th.dataset.formula,th})));
          return byKey;
        },
        layout(visual){sized.splice(0,sized.length,...visual);fit?.syncHeaders();}
      });
    }
    const arrangement=bindColumns(table,kind,signal,headers,()=>formulaHeaders,sizedHeaders,fitColumns);
    function suspend(){
      suspended=true;calculation.abort();indexTabs?.suspend();
      refreshPending=false;
      if(flight?.quiet)flight.abort();
    }
    if(blocks){
      doc.addEventListener('visibilitychange',()=>{if(doc.hidden)suspend();},{signal});
      doc.defaultView?.addEventListener('pagehide',suspend,{signal});
    }
    async function calculate(rows){
      if(!formulaHeaders.length||!rows.length||signal.aborted)return;
      const version=formulaVersion;
      const local=AbortSignal.any([signal,calculation.signal]);
      const cells=rows.map(({line})=>formulaHeaders.map((th,i)=>{
        const td=line.insertCell(formulaSlot+i);
        td.dataset.formula=th.dataset.formula;td.dataset.colKey='formula:'+th.dataset.formula;
        td.append(el('div','…','sheet-value'));
        return td;
      }));
      if(suspended||local.aborted)return;
      function paint(i,result,failure){
        const row=cells[i];
        // Each repaint replaces the cells, including when expanding a block
        // supplies previously unavailable header or body values.
        if(!row||local.aborted||version!==formulas.version||!body.contains(row[0]))return;
        cells[i]=null;
        for(const [column,td] of row.entries()){
          const value=result?.[td.dataset.formula];
          const error=failure||value?.error;
          const numeric=typeof value==='bigint'||typeof value==='number';
          const text=error?'Error':value==null?'Unknown':numeric?number(value):String(value);
          const label=el('span',text);
          if(error){td.dataset.error='';td.title=error;}
          else if(value==null){
            td.dataset.unknown='';
            const hint=formulaHeaders[column].dataset.accessDetail;
            if(hint)td.title=hint;
          }
          else if(typeof value==='string'){label.className='sheet-hex';label.title=text;}
          td.firstElementChild.replaceChildren(label);
        }
        fitColumns?.();
      }
      let results,failure;
      try{results=await formulas.evaluate(kind,rows.map(row=>row.data),ancestors,{signal:local,onRow:paint});}
      catch(err){failure=err.message||String(err);}
      for(let i=0;i<cells.length;i++)if(cells[i])paint(i,results?.[i],failure);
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
          for(const {line} of targets.values())for(const td of Array.from(line.cells))if(td.hasAttribute('data-formula'))td.remove();
        }
        sizedHeaders.splice(0,sizedHeaders.length,...headers);
        formulaHeaders=formulas.fields(kind).map(field=>{
          const th=existing.get(field.name)||el('th');
          existing.delete(field.name);
          th.scope='col';th.dataset.formula=field.name;th.title=field.source;
          if(!th.firstElementChild){
            const edit=button(field.name,'Edit formula '+field.name);
            edit.className='sheet-sort';
            th.append(edit);
          }
          if(formulas.access){
            const edit=th.firstElementChild,{label,detail}=formulas.access(field);
            edit.replaceChildren(field.name,formulas.badge(field));
            edit.setAttribute('aria-description',label+'. '+detail);
            th.dataset.accessDetail=detail;
            th.title=field.source+' · '+detail;
          }
          th.onclick=event=>{if(!event.target.closest('.sheet-resize'))formulas.inspect(kind,undefined,field.name,true);};
          return th;
        });
        for(const th of existing.values())th.remove();
        headers[formulaSlot].before(...formulaHeaders);
        sizedHeaders.splice(formulaSlot,0,...formulaHeaders);
        fitColumns?.syncHeaders();
      }else if(!newPage)return;
      calculation.abort();calculation=new AbortController();
      for(const {line} of targets.values())line.nextElementSibling.cells[0].colSpan=sizedHeaders.length;
      calculate([...targets.values()]);
    }
    function applyFields(){
      applyFormulas();
      if(arrangement){arrangement.sync();return;}
      headers.forEach((th,i)=>{
        const hide=i!==0&&hiddenFields?.has(kind+'.'+keys[i])===true;
        th.hidden=hide;
        for(const {line} of targets.values())line.cells[th.cellIndex].hidden=hide;
      });
      fitColumns?.();
    }
    // Render the header from the selected block row, before (and independently
    // of) the transaction body. Sorting and filtering still operate on blocks.
    function headerGrid(parent,data){
      const life=new AbortController(),local=AbortSignal.any([signal,life.signal]);
      const section=el('section',undefined,'btc-sheet');
      section.dataset.sheetKind='headers';
      const scroll=el('div',undefined,'sheet-scroll');
      const grid=el('table',undefined,'sheet-grid');
      grid.classList.add('sheet-scroll-first','sheet-header-values');
      grid.setAttribute('aria-label','Header');
      const row=grid.createTHead().insertRow(),items=grid.createTBody(),line=items.insertRow();
      const cells=headerKeys.map(k=>heading(k,row));
      line.dataset.position=String(data.height);
      line.dataset.identity=data.block_hash;
      scroll.append(grid);section.append(scroll);parent.append(section);
      const sized=[...cells],fit=window.GatewaySheetSizing?.(grid,sized,items,local);
      const headerLayout=bindColumns(grid,'headers',local,cells,null,sized,fit);
      function reflect(){
        updateHeadings(cells);
        for(const th of cells){
          const def=formulas?.definition?.(kind,th.dataset.bitcoinFormula);
          if(def)th.toggleAttribute('data-in-recipe',formulas.included(def));
        }
      }
      function apply(){
        if(headerLayout){headerLayout.sync();reflect();return;}
        let visible=false;
        for(const [i,th] of cells.entries()){
          th.hidden=line.cells[th.cellIndex].hidden=hiddenFields?.has('blocks.'+headerKeys[i])===true;
          visible||=!th.hidden;
        }
        parent.hidden=!visible;
        reflect();fit?.();
      }
      function update(value){
        const checked=formulas?.compare?.('blocks',value);
        line.replaceChildren();
        for(const k of headerKeys){
          const cell=line.insertCell(),proof=checked?.[k];
          let val=value[k];
          if(proof){
            cell.dataset.bitcoinFormula=k;cell.dataset.formulaCheck=proof.check;
            if(proof.check==='match'&&proof.value!==null)val=proof.value;
            cell.title=proof.source+(proof.check==='match'?' · Matches the source':' · Showing the stored value if available.');
          }
          const label=el('span',val==null?'—':typeof val==='string'?val:number(val));
          if(typeof val==='string'){label.className='sheet-hex';label.title=val;}
          const content=el('div',undefined,'sheet-value');content.append(label);cell.append(content);
          cell.dataset.field=k;cell.dataset.colKey=k;
          if(line.dataset.pickedKey===k)cell.setAttribute('data-picked','');
          cell.onclick=()=>{
            if(doc.getSelection()?.toString())return;
            formulas?.inspect('blocks',k);
            mark(line);line.dataset.pickedKey=k;
            cell.setAttribute('data-picked','');
          };
        }
        apply();
      }
      update(data);
      section.gatewaySheet={applyFields:apply};
      return {update,reflect,applyFields:apply,dispose:()=>life.abort()};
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
      if(formulas?.indexTabs&&window.GatewayGlobalTables){
        const level=blocks&&headerKeys.includes(k)?'headers':kind;
        const browse=button('Open as table','Open '+display(k)+' across indexed blocks',()=>{
          close();window.GatewayGlobalTables.choose(doc,level,kind+'.'+k);
        });
        browse.className='tf-open-field';menu.append(browse);
      }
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
            const focused=doc.activeElement===toggle;
            Object.assign(data,dataPatch);
            paintCells();
            if(focused)toggle.focus({preventScroll:true});
            view.headerGrid?.update(data);
            calculate([{line,data}]);
            arrangement?.syncRow(line);
            fitColumns?.();
          };
          view.headerGrid?.update(data);
        }
        const detail=el('tr',undefined,'sheet-extra'),cell=el('td'),inner=el('div',undefined,'sheet-inside');
        cell.colSpan=keys.length;cell.append(inner);detail.append(cell);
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
        const control='button,input,select,label,a,textarea';
        line.onmousedown=event=>{
          // Keep drag-to-copy, but don't let a quick second click select a word.
          if(event.detail===2&&!event.target.closest(control))event.preventDefault();
        };
        line.onclick=event=>{
          if(event.target.closest(control)||doc.getSelection()?.toString())return;
          const picked=event.target.closest('td');
          if(picked?.hasAttribute('data-formula')){
            formulas.inspect(kind,undefined,picked.dataset.formula);
            mark(line);
            picked.setAttribute('data-picked','');return;
          }
          const key=sizedHeaders[picked?.cellIndex]?.dataset.field;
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
            const entry={child,controller:new AbortController()};
            const local=AbortSignal.any([signal,entry.controller.signal]);
            opened.set(identity,entry);inner.append(child);
            toggle.setAttribute('aria-expanded','true');
            if(view){
              if(view.header&&!view.headerGrid)view.headerGrid=headerGrid(view.header,data);
              entry.ready=view.open();
            }
            else if(kind!=='script')expand(child,data,local);
            window.GatewayTableChildren?.attach(child,kind,data,coords,ancestors,local);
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
          line.replaceChildren();
          for(const k of keys){
            const td=line.insertCell();td.dataset.colKey=k;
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
                if(kind==='blocks'&&k==='block_hash'){
                  td.dataset.savedHeight=String(data.height);td.dataset.selectedHash=data.block_hash;
                  formulas.fieldIndex?.markHash(td);
                }
              }else if(proof.check==='unavailable'){
                td.title=proof.source+' · Missing source data. Showing the stored value if available.';
              }else{
                td.title=proof.source+' · '+(proof.value?.error||'Formula returned '+String(proof.value))+'. Showing the original field.';
                td.setAttribute('aria-label',String(val??'Unknown')+' · '+td.title);
              }
            }
            const content=el('div',undefined,'sheet-value');
            if(k===primary){
              if(kind!=='script'||window.GatewayTableChildren?.books().some(b=>b.data.recipe.child.parent==='script'))content.append(toggle);
              const coordinate=['blocks','transactions','inputs','outputs'].includes(kind);
              content.append(el('span',coordinate?blocator({...coords,...data}):number(pos)));
            }
            else{
              const opcode=k==='opcode'&&window.GatewayScriptOpcodes?.name(val);
              const label=el('span',opcode?opcode+' · '+val:typeof val==='number'?number(val):String(val??'—'));
              if(opcode)label.title=window.GatewayScriptOpcodes.describe(val);
              if(val==null&&blocks){
                label.title='Unavailable locally. Expand this block and open Transactions to fetch its bytes.';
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
        }
        paintCells();
        if(opened.has(identity))inner.append(opened.get(identity).child);
        fragment.append(line,detail);
        if(autofocus===pos&&!opened.has(identity))open();
      }
      autofocus=undefined;
      for(const key of opened.keys())if(!visible.has(key))dropExpansion(key);
      for(const [key,view] of blockViews){
        if(!visible.has(key)){view.dispose();blockViews.delete(key);}
      }
      body.replaceChildren(fragment);
      applyFormulas(true);
      applyFields();

    }
    // Only revisit the submitted page. Never apply unfinished edits or interrupt a user request.
    function resume(){
      if(suspended&&!signal.aborted&&!doc.hidden){suspended=false;formulaVersion=undefined;applyFields();}
    }
    function refresh(){
      if(signal.aborted||doc.hidden||parent.closest('[hidden]'))return;
      indexTabs?.refresh();
      if(sheet.hidden)return;
      resume();
      if(flight){refreshPending=true;return;}
      return load(failedPage??offset,true);
    }
    async function load(start,quiet=false,origin=doc.activeElement){
      reflectControls();
      const ticket=++serial,begin=performance.now();
      flight?.abort();flight=new AbortController();
      const local=flight;local.quiet=quiet;
      const abort=()=>local.abort();
      signal.addEventListener('abort',abort,{once:true});
      const restore=target=>{
        if((!quiet||origin===retry)&&[prev,next,retry].includes(origin)&&(doc.activeElement===doc.body||doc.activeElement===origin))
          target?.focus({preventScroll:true});
      };
      if(!quiet){
        calculation.abort();
        prev.disabled=next.disabled=true;retry.hidden=true;failedPage=null;
        rerank.hidden=true;status.textContent='Loading…';
      }
      // Non-height sorts and metadata filters may scan the entire chain.
      // Revalidate just the current identities until the user asks to rerank.
      const pinned=quiet&&blocks&&(sort!==primary||Object.keys(query).some(k=>k!=='from'&&k!=='to'));
      if(pinned){
        rerank.hidden=false;
        if(!displayed.length||failedPage!==null){
          status.textContent='Reapply to check for new matches.';
          signal.removeEventListener('abort',abort);flight=null;return;
        }
      }
      const params=new URLSearchParams(pinned?{heights:displayed.map(r=>r.height).join(',')}:
        {...coords,...query,offset:start,limit:pageSize,sort,order});
      if(!blocks)params.set('view',kind);
      if(formulas)params.set('formula_data','1');
      try{
        const data=await request((blocks?'/api/v1/table/blocks?':'/api/v1/table/block?')+params,undefined,local.signal);
        if(local.signal.aborted||ticket!==serial||quiet&&(refreshPending||doc.hidden||suspended||sheet.closest('[hidden]')))return;
        if(!blocks&&(data.height!==coords.height||data.block_hash!==coords.block_hash))throw Error('The selected block changed. Refresh the table.');
        if(!blocks&&data.state!=='ready')throw Error('Block bytes unavailable. Select Retry to check again.');
        if(!Array.isArray(data.rows)||!Number.isSafeInteger(data.total)||data.total<0)throw Error('Invalid Table response.');
        if(pinned){
          const byHeight=new Map(data.rows.map(row=>[row.height,row]));
          const current=displayed.map(row=>byHeight.get(row.height));
          if(current.some((row,i)=>!row||row.block_hash!==displayed[i].block_hash)){
            displayed=[];render([]);body.hidden=true;
            status.textContent='Chain changed. Reapply to check the new blocks.';
            prev.disabled=next.disabled=true;
            return;
          }
          data.rows=current;data.total=lastTotal;
          status.textContent='Visible rows updated. Reapply for all matches and order.';
        }
        formulas?.bindPage?.(kind,data);
        // The last page can disappear between clicking Next and reading the result.
        if(start>0&&start>=data.total){
          const last=Math.max(0,Math.floor((data.total-1)/pageSize)*pageSize);
          return load(last,quiet,origin);
        }
        const samePage=quiet&&blocks&&!body.hidden&&start===offset&&data.rows.length===displayed.length&&
          data.rows.every((row,i)=>row.block_hash===displayed[i].block_hash&&row.height===displayed[i].height);
        if(samePage){
          // Keep expanded transaction grids, input focus and scroll position intact.
          for(const [i,row] of data.rows.entries()){
            const old=displayed[i],patch={};
            for(const key of [...columns[kind],'body_source',...(formulas?.sourceKeys?.(kind)||[])]){
              if(old[key]!==row[key])patch[key]=row[key];
            }
            if(Object.keys(patch).length){
              const view=blockViews.get(row.block_hash);
              if(old.transaction_count!=null&&row.transaction_count==null)view.unavailable?.();
              view.update(patch);
            }
          }
          if(lastTotal===data.total&&failedPage===null)return;
        }else{
          const top=panel?.scrollTop,left=wrap.scrollLeft,focus=doc.activeElement;
          const focused=focus?.closest?.('tr[data-identity]');
          const disclosure=focus?.classList.contains('index-browser-disclosure');
          if(quiet&&blocks)for(const row of data.rows){
            const old=targets.get(row.height)?.data;
            if(old?.transaction_count!=null&&row.transaction_count==null)blockViews.get(row.block_hash)?.unavailable?.();
          }
          offset=start;displayed=data.rows;render(displayed);
          if(quiet){
            if(focus?.isConnected&&doc.activeElement===doc.body)focus.focus({preventScroll:true});
            else if(focused&&doc.activeElement===doc.body){
              const line=targets.get(Number(focused.dataset.position))?.line;
              if(line?.dataset.identity===focused.dataset.identity)
                (disclosure?line.querySelector('.index-browser-disclosure'):line)?.focus({preventScroll:true});
            }
            wrap.scrollLeft=left;
            if(panel)panel.scrollTop=top;
          }
        }
        lastTotal=data.total;
        reflectControls();
        const total=data.total,shown=data.rows.length;
        const caption=pageCaption(kind,data.rows,start,total,sort,order,query);
        if(blocks)pageTitle.textContent=caption.name;
        let summary=caption.summary;
        if(!total&&kind==='script'&&!data.unfiltered_total&&!Object.keys(query).length)summary='Empty script';
        if(!total&&kind==='witnesses'&&!data.unfiltered_total&&!Object.keys(query).length)summary='Checked input · zero witness items.';
        const time=el('span');
        status.replaceChildren(el('span',summary),time);
        requestAnimationFrame(()=>{time.textContent=' · '+Math.round(performance.now()-begin)+' ms';});
        prev.disabled=start===0;next.disabled=start+shown>=total;body.hidden=!shown;
        failedPage=null;retry.hidden=true;
        const orderOfFocus=origin===prev?[prev,next]:[next,prev];
        restore(orderOfFocus.find(button=>!button.disabled)||header.querySelector('button'));
        if(!quiet&&panel&&!sheet.hidden){
          const delta=sheet.getBoundingClientRect().top-panel.getBoundingClientRect().top-panel.clientTop;
          if(delta<0)panel.scrollTop+=delta;
        }
      }catch(err){
        if(local.signal.aborted||ticket!==serial)return;
        if(quiet){
          status.textContent='Live update unavailable. The displayed rows may be stale.';
          failedPage=start;retry.hidden=false;
        }else{
          status.textContent=err.message;body.hidden=true;
          // Hidden nested reads must not recover block bytes behind an error.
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
    if(kind==='script')doc.addEventListener('gateway:tables-changed',()=>{
      if(!signal.aborted&&displayed.length)render(displayed);
    },{signal});
    ready=load(0);
    sheet.dataset.sheetKind=kind;
    // The editor asks exactly one open grid to reveal a saved field. Wait
    // for the sizing pass, and yield to any intervening scroll or edit.
    let flash;
    function revealColumn(name,key,current){
      indexTabs?.main();
      const th=key?headers.find(h=>h.dataset.field===key):formulaHeaders.find(h=>h.dataset.formula===name);
      if(!th||th.hidden)return 'hidden';
      const left=wrap.scrollLeft;
      requestAnimationFrame(()=>requestAnimationFrame(()=>{
        if(signal.aborted||!th.isConnected||th.hidden||!current()||Math.abs(left-wrap.scrollLeft)>1)return;
        const bounds=wrap.getBoundingClientRect(),rect=th.getBoundingClientRect();
        const pinned=th===headers[0]?0:parseFloat(getComputedStyle(wrap).scrollPaddingInlineStart)||0;
        const start=bounds.left+pinned+wrap.clientLeft,end=bounds.left+wrap.clientWidth;
        if(rect.left<start||rect.right>end){
          wrap.scrollLeft+=rect.width>=end-start||rect.left<start?rect.left-start:rect.right-end+2;
        }
        flash?.();
        const cells=[th,...Array.from(targets.values(),({line})=>line.cells[th.cellIndex])].filter(Boolean);
        for(const cell of cells)cell.setAttribute('data-field-saved','');
        const timer=setTimeout(()=>flash?.(),1800);
        flash=()=>{
          clearTimeout(timer);
          for(const cell of cells)cell.removeAttribute('data-field-saved');
          flash=null;
        };
      }));
    }
    signal.addEventListener('abort',()=>flash?.(),{once:true});
    sheet.gatewaySheet={refresh,reveal,revealColumn,applyFields,suspend};
    if(blocks&&formulas?.indexTabs&&window.GatewayTableIndexTabs){
      indexTabs=window.GatewayTableIndexTabs.mount({doc,parent,sheet,pager,footer,formulas,signal,resume,restore:initialHeight===undefined});
      sheet.gatewaySheet.indexTabs=indexTabs;
    }
    return sheet.gatewaySheet;
  }
  return {mount,pageCaption,blocator,columns,names,titles,display,layout,grids,fieldGroups,defaults};
})();
