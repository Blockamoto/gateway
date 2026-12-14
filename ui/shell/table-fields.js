'use strict';
window.GatewayTableFields=(()=>{
  const singular={blocks:'Block',headers:'Header',transactions:'Transaction',inputs:'Input',outputs:'Output',witnesses:'Witness item'};
  const ordinal={transactions:'tx_index',inputs:'input_index',outputs:'output_index',witnesses:'item_index'};
  const count=value=>Number.isSafeInteger(value)&&value>=0;
  const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
  function mount({document:doc,root,sparsePolicy}){
    const make=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(label,action)=>{const n=make('button',label);n.type='button';n.onclick=action;return n;};
    const label=(name,control)=>{const n=make('label',name);n.append(control);return n;};
    const details=(name,parent)=>{const n=make('details'),summary=make('summary',name);n.append(summary);parent.append(n);return n;};
    const listing=make('div');
    root.append(listing);
    let session,sheet,followSerial=0;
    // The chooser only changes presentation. The Index dialog owns raw retention.
    let chooserRequest;
    const hiddenFields=new Set();
    const chooser=make('div',undefined,'sheet-field-chooser');
    chooser.popover='auto';chooser.setAttribute('role','dialog');chooser.setAttribute('aria-label','Table fields');
    const fieldsButton=button('Fields',()=>chooser.matches(':popover-open')?chooser.hidePopover():showFields());
    fieldsButton.id='tf-field-menu';
    fieldsButton.setAttribute('aria-haspopup','dialog');fieldsButton.setAttribute('aria-expanded','false');
    // Keep these controls available when the Bitcoin sheet is mounted alone.
    const controls=make('div',undefined,'sheet-controls');
    controls.setAttribute('role','group');controls.setAttribute('aria-label','Bitcoin fields');
    controls.append(fieldsButton);
    root.prepend(controls);
    const formulas=window.GatewayTableFormulas?.create(doc,root,()=>applyFields());
    function applyFields(){
      listing.querySelectorAll('.btc-sheet').forEach(n=>n.gatewaySheet?.applyFields());
    }
    function showFields(){
      const {columns,titles,display}=window.GatewayBitcoinSheet;
      const heading=make('div',undefined,'sheet-chooser-heading');
      const close=()=>{chooser.hidePopover();fieldsButton.focus()};
      heading.append(make('strong','Table fields'),button('Close',close));
      const search=make('input');search.type='search';search.placeholder='Find a field';search.setAttribute('aria-label','Find a field');
      const list=make('div',undefined,'sheet-chooser-list');
      const all=button('Show all Bitcoin columns',()=>{hiddenFields.clear();applyFields();list.querySelectorAll('label[data-choice] input').forEach(n=>n.checked=true)});
      const actions=chooser.querySelector('.sheet-field-actions');
      chooser.replaceChildren(heading,...(actions?[actions]:[]),search,all,list);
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
          const def=formulas?.definition(kind,key);
          if(def){
            const badge=make('small','ƒx Formula');badge.title=def.source;item.append(badge);
            item.dataset.choice+=' formula derived '+def.source.toLowerCase();
          }else if(!i||key==='offset'||key==='header_offset')item.append(make('small','Position'));
          box.onchange=()=>{if(box.checked)hiddenFields.delete(id);else hiddenFields.add(id);applyFields()};
          section.append(item);
        }
      }
      chooserRequest?.abort();chooserRequest=new AbortController();
      const signal=chooserRequest.signal;
      chooser.showPopover({source:fieldsButton});
      fieldsButton.setAttribute('aria-expanded','true');
      function positionChooser(){
        const r=fieldsButton.getBoundingClientRect();
        const top=Math.max(6,Math.min(r.bottom+4,window.innerHeight-220));
        chooser.style.left=Math.max(6,Math.min(r.left,window.innerWidth-chooser.offsetWidth-6))+'px';
        chooser.style.top=top+'px';
        chooser.style.maxHeight=Math.max(0,window.innerHeight-top-6)+'px';
      }
      positionChooser();
      window.addEventListener('resize',positionChooser,{signal});
      (actions?.querySelector('button')||search).focus({preventScroll:true});
    }
    chooser.addEventListener('toggle',e=>{if(e.newState==='closed'){fieldsButton.setAttribute('aria-expanded','false');chooserRequest?.abort()}});
    root.append(chooser);
    function refreshTable(){
      if(root.hidden)return;
      return sheet?.refresh();
    }

    function selectRow(row,wait){
      ++followSerial;
      doc.dispatchEvent(new CustomEvent('gateway:table-position',{detail:{row,wait}}));
    }
    function coordinates(data){
      const {height,block_hash,tx_index:txIndex,input_index:inputIndex,output_index:outputIndex,item_index:itemIndex,token_index:tokenIndex}=data;
      const kind=count(tokenIndex)?'script':count(itemIndex)?'witness':count(inputIndex)?'input':count(outputIndex)?'output':count(txIndex)?'transaction':'block';
      return {kind,height,block_hash,txIndex,inputIndex,outputIndex,itemIndex,tokenIndex,
        transactionCount:data.transaction_count,outputCount:data.output_count};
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
        parent:listing,kind:'blocks',hiddenFields,formulas,request,
        signal:session.signal,initialHeight,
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
      const feedback=make('p','','index-browser-status');feedback.setAttribute('role','status');
      const tree=make('div',undefined,'table-source-tree');
      panel.append(feedback,tree);
      let controller=null,current=blockRow,loadingBlock=false;
      function position(kind,row){
        if(kind==='blocks'||kind==='headers')return singular[kind]+' '+current.height;
        const label=singular[kind]+' '+row[ordinal[kind]];
        if(kind==='transactions')return label;
        return label+(kind==='witnesses'?' · input '+row.input_index:'')+' · transaction '+row.tx_index;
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
        // Skip automatic fetches for a collapsed block. Let the sheet offer a retry.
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
        window.GatewayBitcoinSheet.mount({
          parent,kind,hiddenFields,formulas,ancestors:{block:{...blockRow,...current},tx:tokens?base.tx:base._tx},coords:{height:current.height,block_hash:current.block_hash,...coords},request:nestedRequest,signal,
          selectRow:(data,wait)=>selectRow(coordinates({height:current.height,block_hash:current.block_hash,
            transaction_count:current.transaction_count,...(tokens?base.row:base),...data}),wait),
          describe:data=>tokens?'Token '+data.token_index:position(kind,rowFor(data)),
          expand:(section,data,childSignal)=>{
            const row=rowFor(data);
            const tx={tx_index:row.tx_index,txid:row.txid,output_count:row.output_count,_tx:kind==='transactions'?row:base._tx};
            if(kind==='transactions'){
              nested(section,'inputs',{tx_index:row.tx_index},tx,childSignal);
              nested(section,'outputs',{tx_index:row.tx_index},tx,childSignal);
            }else{
              const selector={...coords,[ordinal[kind]]:row[ordinal[kind]]};
              if(kind==='inputs')nested(section,'witnesses',selector,{...tx,input_index:row.input_index},childSignal);
              nested(section,'script',selector,{owner:kind,row,tx:base._tx},childSignal);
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
          transaction_count:data.transaction_count,count_offset:data.count_offset,count_length:data.count_length,body_end:data.body_end});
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
            data=await request(url+'?'+new URLSearchParams({height,block_hash,...(formulas?{formula_data:1}:{})}),undefined,signal);
            if(signal.aborted)return;
            check(data);
          }
          if(retain||data.state==='missing_body'){
            data=await request(url+'/fetch',{height,block_hash,...(formulas?{formula_data:true}:{})},signal);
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
        dispose(){controller?.abort();}
      };
      return view;
    }
    function cancelFollow(){
      ++followSerial;
      if(chooser.matches(':popover-open'))chooser.hidePopover();
    }
    return {activate,follow,cancelFollow,refresh:refreshTable,refreshBlockView:refreshTable};
  }
  function mountToolbar({panel,bitcoin}){
    const toolbar=panel.ownerDocument.createElement('div');
    toolbar.className='table-source-bar';
    const controls=bitcoin.querySelector(':scope > .sheet-controls');
    if(controls)toolbar.append(controls);
    panel.append(toolbar,bitcoin);
    bitcoin.tableFormulas?.mount(toolbar,panel);
  }
  return {mount,mountToolbar};
})();
