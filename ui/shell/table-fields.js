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
    // Visibility and adding a Timeline row never start or remove a job.
    let chooserRequest;
    const columns=window.GatewayTableColumns;
    const hiddenFields=window.GatewayBitcoinSheet.defaults();
    columns?.hydrate(hiddenFields);
    const chooser=make('div',undefined,'sheet-field-chooser');
    chooser.id='tf-field-chooser';chooser.popover='auto';chooser.setAttribute('role','dialog');chooser.setAttribute('aria-label','Table fields');
    const fieldsButton=button('Fields',()=>chooser.matches(':popover-open')?chooser.hidePopover():showFields());
    fieldsButton.id='tf-field-menu';fieldsButton.setAttribute('aria-controls',chooser.id);
    fieldsButton.setAttribute('aria-haspopup','dialog');fieldsButton.setAttribute('aria-expanded','false');
    // Keep these controls available when the Bitcoin sheet is mounted alone.
    const controls=make('div',undefined,'sheet-controls');
    controls.setAttribute('role','group');controls.setAttribute('aria-label','Bitcoin fields');
    controls.append(fieldsButton);
    root.prepend(controls);
    const formulas=window.GatewayTableFormulas?.create(doc,root,()=>applyFields(),hiddenFields);
    function applyFields(){
      listing.querySelectorAll('.btc-sheet').forEach(n=>n.gatewaySheet?.applyFields());
      formulas?.fieldIndex?.visibilityChanged?.();
    }
    function showFields(){
      const {grids,fieldGroups,titles,display,defaults}=window.GatewayBitcoinSheet;
      const heading=make('div',undefined,'sheet-chooser-heading tf-top');
      const close=()=>{chooser.hidePopover();fieldsButton.focus()};
      const dismiss=button('×',close);
      dismiss.className='tf-close';dismiss.title='Close';dismiss.setAttribute('aria-label','Close');
      heading.append(make('h2','Table fields'),dismiss);
      const search=make('input');search.type='search';search.placeholder='Find a field';search.setAttribute('aria-label','Find a field');
      const list=make('div',undefined,'sheet-chooser-list');
      const visibility=make('div',undefined,'sheet-field-presets');
      const noMatch=make('p','No matching fields. Try a field name or a section.','sheet-no-match');
      noMatch.hidden=true;noMatch.setAttribute('role','status');
      function setVisibility(reset){
        if(columns)columns.preset(hiddenFields,reset);
        else{
          hiddenFields.clear();
          if(reset)for(const field of defaults())hiddenFields.add(field);
        }
        for(const box of list.querySelectorAll('[data-choice] input'))box.checked=!hiddenFields.has(box.dataset.field);
        applyFields();
      }
      visibility.append(button('Restore defaults',()=>setVisibility(true)),
        button('Show all Bitcoin columns',()=>setVisibility(false)));
      const actions=chooser.querySelector('.sheet-field-actions');
      chooser.replaceChildren(heading,...(actions?[actions]:[]),search,visibility,list);
      const groups=[],opened=new Set();
      let filtering=false;
      function filter(){
        const needle=search.value.trim().toLowerCase();
        if(needle&&!filtering){
          opened.clear();
          for(const section of groups)if(section.open)opened.add(section);
        }
        for(const section of groups){
          const entries=Array.from(section.querySelectorAll('[data-choice]'));
          for(const item of entries)item.hidden=!!needle&&!item.dataset.choice.includes(needle);
          section.hidden=entries.length>0&&entries.every(item=>item.hidden);
          if(needle&&!section.hidden)section.open=true;
          if(!needle&&filtering)section.open=opened.has(section);
        }
        filtering=!!needle;
        noMatch.hidden=groups.some(section=>!section.hidden);
        list.scrollTop=0;
      }
      search.oninput=filter;
      for(const group of fieldGroups){
        const keys=grids[group],kind=group==='headers'?'blocks':group,title=group==='headers'?'Header':titles[group];
        const section=details(title,list);section.open=group==='blocks';
        groups.push(section);section.dataset.group=group;
        // Visibility never removes a formula or changes its dependencies.
        if(group!=='headers')for(const field of formulas?.fields(kind)||[]){
          const {label,detail}=formulas.access(field);
          const item=button(field.name,()=>{
            chooser.hidePopover();formulas.inspect(kind,undefined,field.name,true);
          });
          const choice=[title,field.name,'formula',field.source,label].join(' ').toLowerCase();
          item.title=field.source+' · '+detail;
          item.setAttribute('aria-label','Edit '+field.name);
          item.setAttribute('aria-description',label+'. '+detail);
          item.append(formulas.badge(field));
          if(columns){
            const line=make('div',undefined,'tc-formula-choice'),box=make('input'),key='formula:'+field.name;
            line.dataset.choice=choice;box.type='checkbox';box.dataset.field=columns.track(group,key);
            box.checked=!hiddenFields.has(box.dataset.field);box.setAttribute('aria-label','Show '+field.name);
            box.onchange=()=>{columns.setField(hiddenFields,group,key,!box.checked);applyFields();};
            line.append(box,item);section.append(line);
          }else{item.dataset.choice=choice;section.append(item);}
        }
        for(const [i,key] of keys.entries()){
          const box=make('input'),id=kind+'.'+key;
          box.dataset.field=id;
          box.type='checkbox';box.checked=!hiddenFields.has(id);box.disabled=group!=='headers'&&i===0;
          const item=label(display(key),box);item.prepend(box);
          item.dataset.choice=(title+' '+display(key)+' '+key).toLowerCase();
          const def=formulas?.definition(kind,key);
          const access=formulas?.access(def);
          const description=[def?'ƒx Formula':box.disabled?'Position':'',access?.label].filter(Boolean);
          if(description.length){
            const badge=make('small',description.join(' · '));
            badge.title=def?.source||access?.detail||'';
            item.append(badge);
          }
          if(access)item.dataset.choice+=' '+access.label.toLowerCase();
          if(def){
            item.dataset.choice+=' formula derived '+def.source.toLowerCase();
          }
          box.onchange=()=>{
            if(columns)columns.setField(hiddenFields,group,key,!box.checked);
            else if(box.checked)hiddenFields.delete(id);else hiddenFields.add(id);
            applyFields();
          };
          const choice=formulas?.fieldIndex?.trackChoice?.(id);
          if(!choice){section.append(item);continue;}
          // Keep the action outside the label. Adding a track must not
          // toggle a checkbox, including when the column is hidden.
          const line=make('div',undefined,'tf-field-track');
          line.dataset.choice=item.dataset.choice;
          delete item.dataset.choice;
          const name={add:'Add track',view:'View track',hide:'Hide track'}[choice];
          const action=button(name,()=>{
            chooser.hidePopover();
            formulas.fieldIndex.chooseTrack(id,choice);
          });
          action.dataset.trackField=id;
          action.setAttribute('aria-label',name+' · '+title+' · '+display(key));
          action.title=choice==='add'?'Show in Timeline. Arm the track and press Play to save values.':
            choice==='hide'?'Hide this idle row from Timeline':'View the existing job in Timeline';
          line.append(item,action);section.append(line);
        }
      }
      list.append(noMatch);
      chooserRequest?.abort();chooserRequest=new AbortController();
      const signal=chooserRequest.signal;
      chooser.showPopover({source:fieldsButton});
      fieldsButton.setAttribute('aria-expanded','true');
      function positionChooser(){
        const r=fieldsButton.getBoundingClientRect();
        const compact=window.innerWidth<600||window.innerHeight<490;
        const margin=compact?12:6;
        const top=compact?margin:Math.max(margin,Math.min(r.bottom+4,window.innerHeight-360));
        chooser.style.left=(compact?(window.innerWidth-chooser.offsetWidth)/2:Math.max(margin,Math.min(r.left,window.innerWidth-chooser.offsetWidth-margin)))+'px';
        chooser.style.top=top+'px';
        chooser.style.maxHeight=Math.max(0,window.innerHeight-top-margin)+'px';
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
    // A secondary result can be inspected without granting permission to
    // retain or fetch a block. Keep that constraint through nested reads.
    let localNavigation=0;
    async function follow(value){
      if(!value?.localOnly)return revealPosition(value);
      ++localNavigation;
      try{return await revealPosition(value);}
      finally{--localNavigation;}
    }
    async function revealPosition(value){
      const ticket=++followSerial,valid=()=>!value?.signal?.aborted&&ticket===followSerial&&!session?.signal.aborted&&!root.hidden;
      if(!valid()||!count(value?.height))return;
      const path=[['blocks',value.height],['transactions',value.txIndex],['inputs',value.inputIndex],
        ['outputs',value.outputIndex],['witnesses',value.itemIndex],['script',value.tokenIndex]].filter(([,n])=>count(n));
      let grid=sheet;
      for(const [i,[kind,pos]] of path.entries()){
        if(!grid||!valid())break;
        const child=await grid.reveal(pos,!!value.childTable||value.headers===true||i<path.length-1,valid,i===0?value.metadata?.block_hash||value.block_hash:undefined);
        if(!child||!valid())break;
        const target=path[i+1]?.[0];
        if(!target){
          if(value.headers===true)await child.querySelector(':scope > .sheet-branch[data-branch="headers"]')?.gatewayOpen();
          return child;
        }
        const branch=child.querySelector(':scope > .sheet-branch[data-branch="'+target+'"]');
        if(branch)await branch.gatewayOpen();
        if(!valid())break;
        const next=(branch||child).querySelector('.btc-sheet[data-sheet-kind="'+target+'"]');
        grid=next?.gatewaySheet;
      }
    }
    window.GatewayTableChildren?.connect(follow);
    function activate(initialHeight){
      if(session&&initialHeight===undefined)return refreshTable();
      session?.abort();
      session=new AbortController();
      listing.replaceChildren();
      sheet=window.GatewayBitcoinSheet.mount({
        parent:listing,kind:'blocks',hiddenFields,columnsChanged:applyFields,formulas,request,
        signal:session.signal,initialHeight,
        describe:row=>'Block '+row.height,selectRow:(data,wait)=>selectRow(coordinates(data),wait),
        prepareBlock:row=>mountBlock(row,session.signal)
      });
    }
    async function request(url,body,signal){
      const options={signal,credentials:'same-origin',cache:'no-store'};
      if(body!==undefined)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const response=await fetch(url,options);
      const data=await response.json().catch(()=>({}));
      if(!response.ok)throw Error(data.error||'Request failed ('+response.status+')');
      return data;
    }

    function mountBlock(blockRow,sessionSignal){
      const panel=make('div',undefined,'sheet-expanded');
      // Render only the branch being opened. A locator jump uses this
      // same path so the requested row is visible without opening siblings.
      function branch(parent,kind,name,load){
        const section=details(name,parent);
        section.className='sheet-branch';section.dataset.branch=kind;
        let pending;
        function ensure(){
          if(!section.open||!section.isConnected)return;
          if(!pending)pending=Promise.resolve(load?.()).finally(()=>{pending=null;});
          return pending;
        }
        let programmatic=false;
        section.addEventListener('toggle',()=>{
          if(!programmatic)ensure();
          programmatic=false;
        });
        section.gatewayOpen=()=>{if(!section.open){programmatic=true;section.open=true;}return ensure();};
        return section;
      }
      const header=branch(panel,'headers','Header',()=>view.headerGrid?.applyFields());
      const transactions=branch(panel,'transactions','Transactions',()=>view.open());
      const feedback=make('p','','index-browser-status');feedback.setAttribute('role','status');
      const tree=make('div',undefined,'table-source-tree');
      transactions.append(feedback,tree);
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
        if(localNavigation||data.state!=='missing_body'||!panel.isConnected)return data;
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
          parent,kind,hiddenFields,columnsChanged:applyFields,formulas,ancestors:{block:{...blockRow,...current},tx:tokens?base.tx:base._tx},coords:{height:current.height,block_hash:current.block_hash,...coords},request:nestedRequest,signal,
          selectRow:(data,wait)=>selectRow(coordinates({height:current.height,block_hash:current.block_hash,
            transaction_count:current.transaction_count,...(tokens?base.row:base),...data}),wait),
          describe:data=>tokens?'Token '+data.token_index:position(kind,rowFor(data)),
          expand:(section,data,childSignal)=>{
            const row=rowFor(data);
            const tx={tx_index:row.tx_index,txid:row.txid,output_count:row.output_count,_tx:kind==='transactions'?row:base._tx};
            function child(key,name,address,context){
              let mounted=false;
              const part=branch(section,key,name,()=>{
                if(childSignal.aborted)return;
                if(!mounted){
                  mounted=true;
                  nested(part,key,address,context,childSignal);
                }else part.querySelector('.btc-sheet')?.gatewaySheet?.applyFields();
              });
            }
            if(kind==='transactions'){
              child('inputs','Inputs',{tx_index:row.tx_index},tx);
              child('outputs','Outputs',{tx_index:row.tx_index},tx);
            }else{
              const selector={...coords,[ordinal[kind]]:row[ordinal[kind]]};
              if(kind==='inputs')child('witnesses','Witness items',selector,{...tx,input_index:row.input_index});
              child('script','Script tokens',selector,{owner:kind,row,tx:base._tx});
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
        view.update({...header,body_source:data.storage==='temporary'?'Temporary':data.storage==='gateway-readonly'?'Earlier Gateway (read-only)':'Local',header_offset,header_length,offset:0,length:data.length,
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
          const local=localNavigation>0,retain=!local&&await sparsePolicy?.();
          if(signal.aborted)return;
          let data;
          if(!retain){
            data=await request(url+'?'+new URLSearchParams({height,block_hash,...(formulas?{formula_data:1}:{})}),undefined,signal);
            if(signal.aborted)return;
            check(data);
          }
          if(!local&&(retain||data.state==='missing_body')){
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
        panel,header,
        async open(){
          if(!transactions.open)return;
          if(!controller)return openBlock();
          if(localNavigation||loadingBlock||current.storage==='gateway-raw-segment-v3')return;
          if(await sparsePolicy?.()&&panel.isConnected&&!loadingBlock)return openBlock();
        },
        close(){
          if(loadingBlock){controller.abort();controller=null;loadingBlock=false;}
        },
        unavailable(){
          // Keep the disclosure and Header intact. Only a user action may
          // fetch bytes again after the local body has disappeared.
          if(!controller)return;
          controller.abort();controller=null;loadingBlock=false;current=blockRow;
          tree.replaceChildren();feedback.hidden=false;
          feedback.replaceChildren(make('span','Block bytes no longer available locally. '),button('Retry',openBlock));
        },
        dispose(){controller?.abort();view.headerGrid?.dispose();}
      };
      return view;
    }
    function cancelFollow(){
      ++followSerial;
      sheet?.suspend?.();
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
