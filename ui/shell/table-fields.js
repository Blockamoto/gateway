'use strict';
window.GatewayTableFields=(()=>{
  const schemas={
    blocks:'block_hash offset length transaction_count raw',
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
    if(draft.kind==='blocks'&&draft.fields.has('transaction_count'))lines.push('compactsize raw 80 as transaction_count');
    if(draft.token){
      const {field,start,length}=draft.token;
      lines.push('slice '+field+' '+start+' '+length+' as token_bytes');
    }
    lines.push('select '+[...draft.fields].join(' '));
    return lines.join('\n');
  }
  function mount({document:doc,root,getHeight,onSaved}){
    const make=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(label,action)=>{const n=make('button',label);n.type='button';n.onclick=action;return n;};
    const label=(name,control)=>{const n=make('label',name);n.append(control);return n;};
    const details=(name,parent)=>{const n=make('details'),summary=make('summary',name);n.append(summary);parent.append(n);return n;};
    const form=make('form',undefined,'index-browser-controls'),height=make('input');
    height.type='number';height.min='0';height.max='2147483647';height.step='1';height.required=true;
    const open=make('button','Open block');open.type='submit';
    form.append(label('Source block height',height),open);
    const feedback=make('p','','index-browser-status');feedback.setAttribute('role','status');
    const tree=make('div',undefined,'table-source-tree'),drafts=make('div',undefined,'table-field-drafts');
    const saved=make('section',undefined,'table-saved-block'),choices=new Map();
    root.append(make('h1','Table'),make('h2','Explore a Bitcoin block'),form,feedback,tree,drafts,saved);
    let controller=null,current=null,savedRequest=0;
    async function request(url,body,signal){
      const options={signal,credentials:'same-origin'};
      if(body!==undefined)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const response=await fetch(url,options);
      const data=await response.json().catch(()=>({}));
      if(!response.ok)throw Error(data.error||'Request failed ('+response.status+')');
      return data;
    }
    function readSaved(h,expected,signal){
      const ticket=++savedRequest;
      saved.replaceChildren(make('h2','Saved fields at block '+h));
      const state=make('p','','index-browser-status'),list=make('div'),wrap=make('div',undefined,'index-browser-table-wrap');
      state.setAttribute('role','status');
      const table=make('table',undefined,'index-browser-table'),head=table.createTHead().insertRow(),body=table.createTBody();
      table.setAttribute('aria-label','Fields from all saved recipes');
      for(const title of ['Recipe','Position','Saved fields']){const th=make('th',title);th.scope='col';head.append(th);}
      wrap.append(table);
      const more=button('Show more saved rows',()=>load());more.hidden=true;saved.append(list,state,wrap,more);wrap.hidden=true;
      let offset=0,blockHash=expected,loading=false,revisionSet='';
      async function load(){
        if(loading)return;
        more.hidden=true;state.textContent='Reading saved fields…';loading=true;
        try{
          const params=new URLSearchParams({height:h,offset,limit:30});if(blockHash)params.set('block_hash',blockHash);
          const data=await request('/api/v1/table/saved?'+params,undefined,signal);
          if(ticket!==savedRequest||signal.aborted)return;
          if(data.height!==h||!hash(data.block_hash)||(blockHash&&blockHash!==data.block_hash)||!Array.isArray(data.rows)||!Array.isArray(data.coverage))throw Error('Saved result identity changed. Reopen the block.');
          blockHash=data.block_hash;
          const stamp=JSON.stringify(data.coverage.map(c=>[c.index,c.revision,c.state,c.unit,c.row_count]));
          if(offset&&stamp!==revisionSet)throw Error('Saved recipes changed. Reopen the block to refresh.');
          revisionSet=stamp;
          if(offset===0){
            list.replaceChildren();
            const coverage=details('Recipe coverage ('+data.coverage.length+')',list);coverage.open=true;
            if(!data.coverage.length)coverage.append(make('p','No saved recipes.','small'));
            const states={covered:'Checked',checked_empty:'Checked · zero matching rows',not_run:'Not checked',corrupt:'Saved data needs attention'};
            for(const c of data.coverage){
              const row=make('p',(c.title||c.index)+' · '+(states[c.state]||c.state)+(c.state==='covered'&&count(c.row_count)?' · '+c.row_count+' rows':''),'small');
              row.title=c.revision||'';coverage.append(row);
            }
          }
          for(const item of data.rows){
            const line=body.insertRow();line.insertCell().textContent=item.title||item.index;
            const coords=['Block '+h];
            for(const [col,label] of [['tx_index','transaction'],['input_index','input'],['output_index','output'],['item_index','witness']])if(count(item[col]))coords.push(label+' '+item[col]);
            const where=line.insertCell();where.textContent=coords.join(' · ');if(item.txid)where.append(make('code',item.txid));
            const values=line.insertCell();
            for(const [k,v] of Object.entries(item.fields||{}))values.append(make('div',k+' = '+(typeof v==='string'?v:JSON.stringify(v))));
          }
          wrap.hidden=body.rows.length===0;state.textContent=body.rows.length?body.rows.length+' of '+data.total+' saved rows':'';
          if(data.next_offset!==undefined){
            if(!count(data.next_offset)||data.next_offset<=offset)throw Error('Saved-field page did not advance.');
            offset=data.next_offset;more.hidden=false;
          }
          more.textContent='Show more saved rows';
        }catch(error){if(ticket===savedRequest&&!signal.aborted){state.textContent=error.message;more.textContent='Reload saved fields';more.onclick=()=>readSaved(h,expected,signal);more.hidden=false;}}
        finally{loading=false;}
      }
      load();
    }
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
        choices.set(key,draft);
      }
      return draft;
    }
    function renderDraft(draft){
      draft.panel?.remove();draft.panel=null;
      if(!draft.fields.size)return;
      const panel=make('section',undefined,'table-field-draft'),title=make('h3',(draft.token?'Script token '+draft.token.index+' · ':'')+position(draft.kind,draft.row));
      draft.panel=panel;
      const controls=make('div',undefined,'index-browser-controls'),name=make('input');name.value=draft.name;name.maxLength=128;
      name.oninput=()=>{draft.name=name.value;};
      const scope=make('select');
      for(const [value,text] of [['all','Every '+singular[draft.kind].toLowerCase()+' in each indexed block'],['exact','Only this '+singular[draft.kind].toLowerCase()+' in block '+draft.height]]){
        const option=make('option',text);option.value=value;scope.append(option);
      }
      scope.value=draft.exact?'exact':'all';scope.disabled=!!draft.token;
      const preview=details('Recipe text',panel),code=make('pre',selectionRecipe(draft));preview.append(code);
      panel.prepend(title,make('p',[...draft.fields].join(', '),'table-field-list'),controls);
      scope.onchange=()=>{draft.exact=scope.value==='exact';code.textContent=selectionRecipe(draft);};
      controls.append(label('Recipe name',name),label('Apply to',scope));
      const status=make('p',draft.status||'','index-browser-status');status.setAttribute('role','status');
      const actions=make('div',undefined,'table-field-actions');
      const saveRecipe=button('Save recipe',()=>save(false)),saveResult=button('Save fields for this block',()=>save(true));
      actions.append(saveRecipe,saveResult,button('Open in Recipe editor',()=>{
        doc.dispatchEvent(new CustomEvent('gateway:table-recipe',{detail:{recipe:selectionRecipe(draft),title:draft.name||'Table selection',height:draft.height}}));
      }));panel.append(actions,status);drafts.append(panel);
      if(draft.receipt)actions.append(button('View saved fields',()=>onSaved(draft.entry.id,draft.height,true)));
      saveRecipe.disabled=saveResult.disabled=!!draft.saving;
      async function save(publish){
        if(draft.saving)return;
        const title=draft.name.trim(),recipe=selectionRecipe(draft);
        if(!title){status.textContent='Enter a recipe name.';name.focus();return;}
        const signal=controller.signal;
        draft.saving=true;saveRecipe.disabled=saveResult.disabled=name.disabled=scope.disabled=true;
        for(const tick of draft.ticks)tick.disabled=true;
        let registered=false;
        try{
          status.textContent='Saving recipe…';
          const {entry}=await request('/api/v1/index/recipe-tracks',{id:draft.id,title,recipe,...(draft.entry?{previous_revision:draft.entry.revision}:{})},signal);
          if(signal.aborted)return;
          if(entry?.id!==draft.id||!hash(entry.revision)||entry.recipe!==recipe)throw Error('Gateway returned a different recipe revision.');
          if(draft.entry?.revision!==entry.revision)draft.receipt=null;
          draft.entry=entry;registered=true;draft.status='Saved '+entry.title+'.';
          if(publish){
            status.textContent='Checking and saving block '+draft.height+'…';
            const result=await request('/api/v1/table/result',{index:entry.id,revision:entry.revision,height:draft.height,block_hash:draft.hash},signal);
            if(signal.aborted)return;
            if(result.index!==entry.id||result.revision!==entry.revision||result.height!==draft.height||result.block_hash!==draft.hash||!hash(result.unit))throw Error('The saved result identity differs from the selected block.');
            draft.receipt=result;draft.status='Saved '+entry.title+' · checked block '+draft.height+'.';
          }
        }catch(error){if(!signal.aborted)draft.status=(registered&&publish?'Recipe saved. Fields could not be saved. ':'')+error.message;}
        finally{draft.saving=false;if(!signal.aborted){for(const tick of draft.ticks)tick.disabled=false;renderDraft(draft);if(registered){onSaved(draft.id,draft.height,false);readSaved(draft.height,draft.hash,signal);}}}
      }
    }
    function field(parent,kind,row,name,value,token){
      const line=make('label',undefined,'table-source-field'),tick=make('input');tick.type='checkbox';
      line.append(tick,make('span',name),make('code',String(value)));parent.append(line);
      const draft=selection(kind,row,token);
      draft.ticks.push(tick);
      tick.setAttribute('aria-label','Keep '+name+' from '+position(kind,row));tick.checked=draft.fields.has(name);
      tick.onchange=()=>{if(tick.checked)draft.fields.add(name);else draft.fields.delete(name);renderDraft(draft);};
    }
    function fields(parent,kind,row){
      for(const name of schemas[kind].split(' ')){
        if(row[name]!==undefined&&row[name]!==null)field(parent,kind,row,name,row[name]);
      }
    }
    function pageGroup(parent,title,view,coords,renderRow,empty){
      const group=details(title,parent),list=make('div'),note=make('p','','index-browser-status');note.setAttribute('role','status');
      const more=button('Show more',()=>load());more.hidden=true;
      group.append(list,note,more);
      const signal=controller.signal,base=current;
      let next=0,busy=false,started=false;
      async function load(){
        if(busy||next===null||signal.aborted)return;
        started=busy=true;more.hidden=true;note.textContent='Reading…';
        try{
          const params=new URLSearchParams({view,height:base.height,block_hash:base.block_hash,...coords,offset:next,limit:30});
          const data=await request('/api/v1/table/block?'+params,undefined,signal);
          if(signal.aborted)return;
          if(data.height!==base.height||data.block_hash!==base.block_hash||data.state!=='ready')throw Error('Reopen the block to reload its verified bytes.');
          if(!Array.isArray(data.rows)||!count(data.total)||(data.next_offset!==undefined&&(!count(data.next_offset)||data.next_offset<=next)))throw Error('Invalid field page.');
          for(const row of data.rows)renderRow(list,row,data);
          next=data.next_offset??null;more.hidden=next===null;more.textContent='Show more';
          note.textContent=data.total===0?empty:next!==null?next+' of '+data.total:'';
        }catch(error){if(!signal.aborted){note.textContent=error.message;more.textContent='Retry';more.hidden=false;}}
        finally{busy=false;}
      }
      group.ontoggle=()=>{if(group.open&&!started)load();};
    }
    function scripts(parent,kind,row,coords){
      const source={inputs:'script_sig',outputs:'script_pubkey',witnesses:'data'}[kind];
      pageGroup(parent,kind==='witnesses'?'Interpret witness bytes as script':'Script tokens','script',coords,(list,t,data)=>{
        const n=details('Token '+t.token_index+' · opcode '+t.opcode,list);
        if(t.error){n.append(make('p',t.error));return;}
        const start=t.offset-data.script_offset,bytes=row[source];
        if(!count(start)||!count(t.length)||typeof bytes!=='string'||start+t.length>bytes.length/2){n.append(make('p','Token byte extent unavailable.'));return;}
        n.append(make('p','Byte offset '+t.offset+' · length '+t.length,'small'));
        if(t.data!==undefined)n.append(make('code','Push data '+t.data));
        field(n,kind,row,'token_bytes',bytes.slice(start*2,(start+t.length)*2),{index:t.token_index,field:source,start,length:t.length});
      },'Checked script · zero tokens.');
    }
    function renderPosition(parent,kind,wire,base){
      const row={block_hash:current.block_hash,...base,...wire};
      const group=details(position(kind,row),parent);
      const coords={tx_index:row.tx_index};
      if(kind==='inputs'||kind==='witnesses')coords.input_index=row.input_index;
      if(kind==='outputs')coords.output_index=row.output_index;
      if(kind==='witnesses')coords.item_index=row.item_index;
      const children=()=>{
        if(!group.open)return;
        group.removeEventListener('toggle',children);
        fields(group,kind,row);
        if(kind==='transactions'&&row.has_witness)group.append(make('p','SegWit marker '+row.marker+' · flag '+row.flag,'small'));
        if(kind==='inputs')group.append(make('p','Witness stack · '+row.item_count+' items','small'));
        if(kind==='transactions'){
          for(const child of ['inputs','outputs'])pageGroup(group,child==='inputs'?'Inputs':'Outputs',child,coords,(list,r)=>renderPosition(list,child,r,{tx_index:row.tx_index,txid:row.txid}), 'Checked transaction · zero '+child+'.');
        }else{
          if(kind==='inputs')pageGroup(group,'Witness stack','witnesses',coords,(list,r)=>renderPosition(list,'witnesses',r,{...coords,txid:row.txid}),'Checked input · zero witness items.');
          scripts(group,kind,row,coords);
        }
      };
      group.addEventListener('toggle',children);
    }
    function overview(data){
      current=data;feedback.textContent='Block '+data.height+' · '+data.block_hash;
      const ready=data.state==='ready';
      tree.replaceChildren();
      const authority={bod_headers:'Local selected headers',shipped_block_hashes:'Shipped block hashes',core:'Bitcoin Core'}[data.authority]||data.authority||'Selected block';
      tree.append(make('p',authority+(data.storage?' · '+data.storage.replace(/[-_]/g,' '):''),'index-browser-status'));
      if(data.header){const h=details('Block header',tree);fields(h,'headers',{block_hash:data.block_hash,offset:0,length:80,...data.header});}
      if(!ready){
        tree.append(make('p','Raw block bytes are unavailable locally. Saved recipe results can be opened below.','small'),
          button('Fetch block bytes',()=>openBlock(data.height,data.block_hash)));
        return;
      }
      const block=details('Block fields',tree);
      fields(block,'blocks',{block_hash:data.block_hash,offset:0,transaction_count:data.transaction_count,raw:'Complete serialized block bytes',length:data.length});
      if(count(data.count_offset))block.append(make('p','Transaction count encoded at byte '+data.count_offset+' · '+data.count_length+' bytes','small'));
      pageGroup(tree,'Transactions ('+data.transaction_count+')','transactions',{},(list,r)=>renderPosition(list,'transactions',r,{}),'Checked block · zero transactions.');
    }
    async function openBlock(h,expected){
      controller?.abort();controller=new AbortController();const signal=controller.signal;
      current=null;tree.replaceChildren();choices.clear();drafts.replaceChildren();saved.replaceChildren();
      feedback.textContent=expected?'Fetching verified block bytes…':'Checking available block bytes…';
      try{
        const url='/api/v1/table/block';
        const data=expected?await request(url+'/fetch',{height:h,block_hash:expected},signal):await request(url+'?height='+h,undefined,signal);
        if(signal.aborted)return;
        if(data.height!==h||!hash(data.block_hash)||(expected&&data.block_hash!==expected)||!['ready','missing_body'].includes(data.state))throw Error('Gateway returned a different block or an unknown source state.');
        overview(data);readSaved(h,data.block_hash,signal);
      }catch(error){if(!signal.aborted){feedback.textContent=error.message;tree.append(button('Retry',()=>openBlock(h,expected)));readSaved(h,expected,signal);}}
    }
    form.onsubmit=event=>{event.preventDefault();const raw=height.value,h=Number(raw);if(/^\d+$/.test(raw)&&count(h)&&h<=2147483647)openBlock(h);};
    return {activate(requestedHeight){
      if(controller&&requestedHeight===undefined)return;
      const focus=requestedHeight??getHeight?.(),h=count(focus)&&focus<=2147483647?focus:0;
      height.value=String(h);openBlock(h);
    }};
  }
  return {mount,selectionRecipe};
})();
