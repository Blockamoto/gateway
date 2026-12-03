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
  function mount({document:doc,root,onSaved}){
    const make=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;};
    const button=(label,action)=>{const n=make('button',label);n.type='button';n.onclick=action;return n;};
    const label=(name,control)=>{const n=make('label',name);n.append(control);return n;};
    const details=(name,parent)=>{const n=make('details'),summary=make('summary',name);n.append(summary);parent.append(n);return n;};
    const listing=make('div');
    root.append(make('h1','Table'),listing);
    let session;
    function activate(initialHeight){
      if(session&&initialHeight===undefined)return;
      session?.abort();
      session=new AbortController();
      listing.replaceChildren();
      window.GatewayBitcoinSheet.mount({
        parent:listing,kind:'blocks',request,signal:session.signal,initialHeight,
        describe:row=>'Block '+row.height,
        expand:(panel,row)=>mountBlock(panel,row,session.signal)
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

    function mountBlock(panel,blockRow,sessionSignal){
      const feedback=make('p','','index-browser-status');feedback.setAttribute('role','status');
      const tree=make('div',undefined,'table-source-tree');
      const saved=make('section',undefined,'table-saved-block'),choices=new Map();
      panel.append(feedback,tree,saved);
      let controller=null,current=blockRow,savedRequest=0;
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
        }));panel.append(actions,status);draft.host.append(panel);
        if(draft.receipt)actions.append(button('View saved fields',()=>onSaved(draft.entry.id,draft.height,true)));
        saveRecipe.disabled=saveResult.disabled=!!draft.saving;
        async function save(publish){
          if(draft.saving)return;
          const title=draft.name.trim(),recipe=selectionRecipe(draft);
          if(!title){status.textContent='Enter a recipe name.';name.focus();return;}
          const signal=AbortSignal.any([controller.signal,sessionSignal]);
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
      function checkbox(draft,name){
        const tick=make('input');tick.type='checkbox';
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
      function field(parent,kind,row,name,value,token){
        const line=make('label',undefined,'table-source-field');
        const draft=selection(kind,row,token);
        choices.set(draft.key,draft);
        draft.host=parent;
        line.append(checkbox(draft,name),make('span',name),make('code',String(value)));parent.append(line);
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
        const signal=AbortSignal.any([controller.signal,sessionSignal]),base=current;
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
      function nested(parent,kind,coords,base={}){
        const rowFor=data=>({block_hash:current.block_hash,...base,...data});
        // Only selected rows need to outlive a page of the sheet.
        const pageDrafts=new WeakMap();
        window.GatewayBitcoinSheet.mount({
          parent,kind,coords:{height:current.height,block_hash:current.block_hash,...coords},request,signal:AbortSignal.any([controller.signal,sessionSignal]),
          describe:data=>position(kind,rowFor(data)),
          keep:(cell,data,key,host)=>{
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
          expand:(section,data)=>{
            const row=rowFor(data);
            const tx={tx_index:row.tx_index,txid:row.txid};
            if(kind==='transactions'){
              if(row.has_witness)section.append(make('p','SegWit marker '+row.marker+' · flag '+row.flag,'small'));
              nested(section,'inputs',{tx_index:row.tx_index},tx);
              nested(section,'outputs',{tx_index:row.tx_index},tx);
            }else{
              const selector={...coords,[ordinal[kind]]:row[ordinal[kind]]};
              if(kind==='inputs')nested(section,'witnesses',selector,{...tx,input_index:row.input_index});
              scripts(section,kind,row,selector);
            }
          }
        });
      }
      function overview(data){
        const txCount=data.transaction_count;
        current=data;feedback.textContent='Block '+data.height+(data.state==='ready'?' · '+txCount.toLocaleString('en-US')+(txCount===1?' transaction':' transactions')+' · '+data.length.toLocaleString('en-US')+' bytes':'');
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
        nested(tree,'transactions',{});
      }
      async function openBlock(h,expected,fetchBytes=true){
        controller?.abort();controller=new AbortController();
        const signal=AbortSignal.any([controller.signal,sessionSignal]);
        current=null;tree.replaceChildren();choices.clear();saved.replaceChildren();
        feedback.textContent=fetchBytes?'Fetching verified block bytes…':'Checking available block bytes…';
        try{
          const url='/api/v1/table/block';
          const data=fetchBytes?await request(url+'/fetch',{height:h,block_hash:expected},signal):await request(url+'?height='+h+'&block_hash='+expected,undefined,signal);
          if(signal.aborted)return;
          if(data.height!==h||!hash(data.block_hash)||(expected&&data.block_hash!==expected)||!['ready','missing_body'].includes(data.state))throw Error('Gateway returned a different block or an unknown source state.');
          overview(data);readSaved(h,data.block_hash,signal);
        }catch(error){if(!signal.aborted){feedback.textContent=error.message;tree.append(button('Retry',()=>openBlock(h,expected,fetchBytes)));readSaved(h,expected,signal);}}
      }
      openBlock(blockRow.height,blockRow.block_hash,false);
    }
    return {activate};
  }
  return {mount,selectionRecipe};
})();
