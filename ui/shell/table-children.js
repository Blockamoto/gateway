'use strict';
// Child tables have their own portable recipes. A damaged child definition
// must never prevent a workbook or a saved result from opening.
(function(win){
  const key='gateway.table.children.v1'+(window.GatewayChildTracks?.namespace||''),maxBytes=1024*1024;
  const norm=name=>name.trim().normalize('NFC').toLowerCase();
  const check=(ok,why)=>{if(!ok)throw Error(why);};
  const clean=source=>{
    const {name,parent,count,fields,functions=[]}=source||{};
    check(typeof name==='string'&&name.trim(),'Name the table.');
    check(['blocks','transactions','inputs','outputs','witnesses','script'].includes(parent),'Choose a Bitcoin parent.');
    check(typeof count==='string'&&count.trim(),'Enter a row count expression.');
    check(Array.isArray(fields)&&fields.length&&fields.every(s=>typeof s==='string'&&s.trim()),'Add a named field formula.');
    check(Array.isArray(functions)&&functions.every(s=>typeof s==='string'&&s.trim()),'Each function needs a definition.');
    return {name:name.trim(),parent,count:count.trim(),fields:fields.map(s=>s.trim()),functions:functions.map(s=>s.trim())};
  };
  let attach, saved=[],compiled=[],snapshot=null,storageIssue='',editor,follow;
  function restore(){
    try{
      const text=win.localStorage.getItem(key);
      const tables=text===null?[]:JSON.parse(text).map(clean);
      check(new Set(tables.map(t=>norm(t.name))).size===tables.length,'Duplicate names.');
      saved=tables;snapshot=text;storageIssue='';
    }catch{storageIssue='Saved tables could not be read. Export your edits before reloading.';}
  }
  restore();
  function mount({doc,node,id,button,dialog,menuButton,option,columns,titles,run,changed,functions,indexTabs}){
    const box=dialog('Tables','tables-dialog');
    const bar=node('div',null,'tf-child-bar'),meta=node('div',null,'tf-child-meta');
    const input=(key,title,tag='input')=>id(node(tag),'table-'+key,title);
    const label=(text,control)=>{const el=node('label',text);el.append(control);return el;};
    const picker=input('list','Saved tables','select'),name=input('name','Table name');
    const parent=input('parent','Parent rows','select'),count=input('count','Rows per parent');
    const fields=node('div',null,'tf-child-list'),sources=node('div',null,'tf-child-list');
    const find=input('field-filter','Find a field by name'),fieldCount=node('strong','Fields');
    find.type='search';find.placeholder='Find a field';find.autocomplete='off';find.spellcheck=false;
    fieldCount.setAttribute('aria-live','polite');
    function filterFields(){
      const needle=norm(find.value);
      let shown=0;
      for(const item of fields.children){
        const title=item.querySelector('textarea').value.split('=',1)[0];
        item.hidden=!!needle&&!norm(title).includes(needle);
        if(!item.hidden)shown++;
      }
      fieldCount.textContent='Fields · '+(needle?shown+' of ':'')+fields.childElementCount;
    }
    find.oninput=filterFields;
    const info=node('div',null,'tf-status');info.setAttribute('role','status');
    const note=(text,error=false)=>{info.textContent=text;info.toggleAttribute('data-error',error);};
    for(const k of Object.keys(columns))option(parent,k,titles[k]);
    name.placeholder='Table name';count.placeholder='1';count.spellcheck=false;
    const controls=node('fieldset'),actions=node('div',null,'tf-actions');
    let selected='',initial='',ticket=0,before=null;
    function row(holder,value=''){
      const fn=holder===sources;
      const item=node('div',null,'tf-child-input'),text=node('textarea');
      text.rows=fn?6:2;text.spellcheck=false;text.value=value;
      text.placeholder=fn?'function DOUBLE(x) { return x * 2n; }':'Title = expression';
      text.setAttribute('aria-label',fn?'Function definition':'Field formula');
      const remove=button(null,'×',()=>{item.remove();if(!fn)filterFields();},fn?'Remove function':'Remove field');
      item.append(text,remove);holder.append(item);
      return text;
    }
    const values=holder=>Array.from(holder.querySelectorAll('textarea'),n=>n.value);
    const draft=()=>({name:name.value,parent:parent.value,count:count.value,fields:values(fields),functions:values(sources)});
    const dirty=()=>initial!==JSON.stringify(draft());
    const replace=()=>!dirty()||win.confirm('Discard the unsaved changes to this table?');
    const ref=node('details',null,'tf-help'),names=node('p');
    ref.append(node('summary','Available fields and functions'),names,
      node('p','Use occurrence for the zero-based child number within each parent and transaction_ordinal for its position across the transaction. Use the Functions menu to inspect built-ins.'));
    function hints(){
      const scope=parent.value;
      names.textContent=[...columns[scope],...(scope==='blocks'?[]:columns.blocks.map(k=>'parent_block.'+k)),
        ...(['blocks','transactions'].includes(scope)?[]:columns.transactions.map(k=>'parent_tx.'+k))].join(', ');
    }
    parent.onchange=hints;
    const example=button('table-example','Inscriptions example',()=>loadExample());
    example.hidden=!win.GatewayInscriptionsExample;
    const file=input('file','Import a table','input');file.type='file';file.accept='.json,application/json';file.hidden=true;
    const openTable=button('table-open','Open table',()=>{
      if(!selected)return;
      if(dirty()){note('Save these changes before opening the table.',true);return;}
      box.close();
      doc.dispatchEvent(new win.CustomEvent('gateway:open-table',{detail:selected}));
    });
    const discard=button('table-delete','Delete table',()=>{
      if(!selected||!win.confirm('Remove this table definition? Existing saved data will remain on this device.'))return;
      try{commit(saved.filter(t=>t.name!==selected));load();note('Table definition removed.');}
      catch(e){note(e.message,true);}
    });
    function load(recipe,stored=false){
      ++ticket;controls.disabled=false;
      selected=stored?recipe.name:'';
      before=snapshot;
      picker.replaceChildren();option(picker,'','New table');
      for(const t of saved)option(picker,t.name,t.name);
      picker.value=selected;openTable.hidden=discard.hidden=!stored;
      name.value=recipe?.name||'';parent.value=recipe?.parent||'witnesses';count.value=recipe?.count||'1';
      fields.replaceChildren();sources.replaceChildren();
      for(const s of recipe?.fields||[''])row(fields,s);
      for(const s of recipe?.functions||[])row(sources,s);
      custom.open=false;ref.open=false;hints();initial=JSON.stringify(draft());
      find.value='';filterFields();
      note(storageIssue||'');box.scrollTop=controls.scrollTop=0;
    }
    function loadExample(){
      if(!replace())return;
      try{
        const recipe=clean(win.GatewayInscriptionsExample),base=recipe.name;
        const taken=new Set(saved.map(t=>norm(t.name)));
        for(let n=2;taken.has(norm(recipe.name));n++)recipe.name=base+' '+n;
        load(recipe);
        note(recipe.name===base?'Example loaded. Edit the formulas or save to add the table to the Timeline.':
          'Saving creates a separate table named “'+recipe.name+'”. Existing tables and indexes stay unchanged.');
      }
      catch(e){note(e.message,true);}
    }
    picker.onchange=()=>{
      if(!replace()){picker.value=selected;return;}
      const t=saved.find(t=>t.name===picker.value);load(t,!!t);
    };
    function notify(){
      changed();
      doc.dispatchEvent(new win.CustomEvent('gateway:tables-changed'));
    }
    let generation=0;
    async function compileSaved(){
      const epoch=++generation;
      const valid=[],failures=[];
      for(const recipe of saved){
        try{
          const {book}=await run({action:'childPreview',recipe,columns,rows:[]});
          valid.push(book);
        }catch(e){failures.push(recipe.name+' · '+e.message);}
        if(epoch!==generation)return;
      }
      compiled=valid;
      if(failures.length)note(failures.join(' · '),true);
      notify();
    }
    function commit(next,book){
      check(!storageIssue,storageIssue);
      check(win.localStorage.getItem(key)===before,'Another tab changed your tables. Export these edits and reopen Tables.');
      const text=JSON.stringify(next);
      win.localStorage.setItem(key,text);snapshot=text;saved=next;
      ++generation;
      compiled=compiled.filter(b=>b.data.recipe.child.name!==selected);
      if(book)compiled.push(book);
      compiled.sort((a,b)=>next.findIndex(t=>t.name===a.data.recipe.child.name)-next.findIndex(t=>t.name===b.data.recipe.child.name));
      notify();
      if(compiled.length!==saved.length)compileSaved();
    }
    async function submit(action){
      const current=++ticket;
      try{
        const recipe=clean(draft());
        const text=JSON.stringify(recipe,null,2);
        check(new TextEncoder().encode(text).length<=maxBytes,'Keep each table recipe under 1 MB.');
        controls.disabled=true;note('Checking formulas…');
        const {book}=await run({action:'childPreview',recipe,columns,rows:[]});
        if(current!==ticket||!box.open)return;
        if(action==='export'){
          const a=node('a');a.download='table-'+recipe.name.replace(/[^A-Za-z0-9_-]/g,'-')+'.json';
          a.href=URL.createObjectURL(new Blob([text],{type:'application/json'}));
          doc.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(a.href),10000);
          note('Table recipe exported. No rows or indexes are included.');return;
        }
        if(action==='check'){note('Row count, fields and functions checked. Expand a parent after saving to inspect its rows.');return;}
        check(!saved.some(t=>norm(t.name)===norm(recipe.name)&&t.name!==selected),'A table already has this name. Choose another name or edit the saved table.');
        const next=selected?saved.map(t=>t.name===selected?recipe:t):[...saved,recipe];
        commit(next,book);load(recipe,true);box.close();
      }catch(e){if(current===ticket)note(e.message,true);}
      finally{if(current===ticket)controls.disabled=false;}
    }
    file.onchange=async()=>{
      const upload=file.files[0];file.value='';
      if(!upload||!replace())return;
      const current=++ticket;
      try{
        check(upload.size<=maxBytes,'Keep each table recipe under 1 MB.');
        const imported=clean(JSON.parse(await upload.text()));
        if(current!==ticket||!box.open)return;
        load(imported);note('Review the imported fields and functions before saving.');
      }catch(e){if(current===ticket)note(e.message,true);}
    };
    bar.append(picker,openTable,button('table-new','New',()=>{if(replace())load();}),example,
      button('table-import','Import…',()=>file.click()),button('table-export','Export JSON',()=>submit('export')),file);
    meta.append(label('Table name',name),label('Parent rows',parent));
    const columnsTitle=node('div',null,'tf-child-bar');
    columnsTitle.classList.add('tf-child-fields');
    columnsTitle.append(fieldCount,find,button('table-field-add','＋ Field',()=>{
      find.value='';const next=row(fields);filterFields();next.focus();
    }));
    const custom=node('details',null,'tf-help'),fnButtons=node('div',null,'tf-child-bar');
    fnButtons.append(button('table-function-add','＋ Function',()=>row(sources).focus()),
      button('table-copy-functions','Copy workbook functions',()=>{
        const prior=values(sources);
        const missing=functions().filter(s=>!prior.includes(s));
        for(const s of missing)row(sources,s);
        note(missing.length?'Copied '+missing.length+' definitions. Check the table before saving.':'No new workbook functions to copy.');
      }));
    custom.append(node('summary','Functions for this table'),fnButtons,sources);
    actions.append(discard,button('table-check','Check formulas',()=>submit('check')),
      button('table-save','Save table',()=>submit('save'),null,'tf-primary'));
    const browser=indexTabs&&win.GatewayGlobalTables?.browser({doc,model:indexTabs,close:()=>box.close()});
    const imported=win.GatewayImportedTables?.mount({doc,box,loadExample});
    if(imported)controls.append(imported.entry);
    if(browser)controls.append(browser.root,node('strong','Child table editor','tf-global-editor-heading'));
    controls.append(bar,meta,label('Rows per parent · count expression',count),
      node('p','Return zero to skip a parent. Give each field a name followed by = and a formula.','tf-description'),ref,
      columnsTitle,fields,custom);
    box.append(controls,info,actions);
    box.addEventListener('close',()=>{++ticket;controls.disabled=false;});
    win.addEventListener('storage',e=>{
      if(e.key!==key&&e.key!==null)return;
      restore();compiled=[];compileSaved();
      if(box.open)note('Another tab changed your tables. Export these edits and reopen Tables.',true);
    });
    function edit(requested){
      const found=saved.find(t=>t.name===requested);
      if(!box.open){
        const target=found||saved.find(t=>t.name===selected)||saved[0];
        if(!initial||!dirty()||found&&found.name!==selected&&replace())load(target,!!target);
        imported?.refresh();browser?.refresh();box.showModal();
      }
      if(requested||!browser)name.focus();
      else{controls.scrollTop=0;browser.root.querySelector('select').focus({preventScroll:true});}
    }
    // Evaluate on the original row and transaction prefix, independent
    // of page boundaries, sorting and filters. Never fetch a missing body.
    async function parents(scope,data,coords,ancestors,book,signal){
      const pos=k=>win.GatewayBitcoinSheet.columns[k][0];
      const address={height:coords.height,block_hash:coords.block_hash,tx_index:coords.tx_index};
      const refs={};
      for(const field of book.fields)for(const key of field.references)
        if(key.startsWith('parent_'))refs[key]=win.GatewayBitcoinFormulas.parentValue(key,ancestors)??null;
      const row=(item,at)=>{
        const source={...at,txid:ancestors.tx?.txid,...item};
        for(const key of columns[scope])if(source[key]===undefined)source[key]=null;
        return {data:source,position:item[pos(scope)],ordered:item.ordered,refs};
      };
      const rows=[];
      let reads=0;
      async function loadRows(view,at={},through=Infinity){
        const list=[];
        for(;;){
          check(++reads<=128,'This transaction is too large for an inline preview. Use the Timeline to calculate its rows.');
          const q=new URLSearchParams({...address,...at,view,formula_data:'1',offset:list.length,limit:200});
          const res=await win.fetch('/api/v1/table/block?'+q,{signal,cache:'no-store'});
          const page=await res.json();
          check(res.ok&&page.state==='ready'&&page.height===coords.height&&page.block_hash===coords.block_hash&&
            Array.isArray(page.rows)&&Number.isSafeInteger(page.total),'Parent rows changed or are no longer available. Reopen the transaction.');
          win.GatewayBitcoinFormulas.bindPage(view,page);
          for(const item of page.rows){
            if(list.length>through)break;
            check(item[pos(view)]===list.length,'Incomplete parent order. Reopen the transaction.');
            list.push(item);
            check(list.length<=4096,'Use the Timeline for more than 4,096 parent rows.');
          }
          if(list.length>through||list.length>=page.total)return list;
          check(page.rows.length,'Missing parent rows.');
        }
      }
      async function prior(at,through){
        for(const item of await loadRows(scope,at,through)){
          check(rows.length<4095,'Use the Timeline for more than 4,096 parent rows.');
          rows.push(row(item,{...address,...at}));
        }
      }
      if(book.fields.some(f=>f.references.includes('transaction_ordinal'))){
        if(scope==='inputs'||scope==='outputs'){
          if(data[pos(scope)])await prior({},data[pos(scope)]-1);
        }else if(scope==='witnesses'){
          if(coords.input_index){
            const inputs=await loadRows('inputs',{},coords.input_index-1);
            for(const input of inputs)if(input.item_count)await prior({input_index:input.input_index});
          }
          if(data.item_index)await prior({input_index:coords.input_index},data.item_index-1);
        }else if(scope==='script'){
          // Saved script rows follow inputs, outputs and then witness stacks.
          const witness=coords.item_index!=null,output=coords.output_index!=null;
          const inputs=witness?await loadRows('inputs',{},coords.input_index):[];
          const ni=witness||output?ancestors.tx.input_count:coords.input_index;
          const no=witness?ancestors.tx.output_count:output?coords.output_index:0;
          for(let i=0;i<ni;i++)await prior({input_index:i});
          for(let i=0;i<no;i++)await prior({output_index:i});
          if(witness)for(const input of inputs){
            const n=input.input_index===coords.input_index?coords.item_index:input.item_count;
            for(let i=0;i<n;i++)await prior({input_index:input.input_index,item_index:i});
          }
          if(data.token_index)await prior(coords,data.token_index-1);
        }
      }
      rows.push(row(data,coords));
      return rows;
    }
    attach=(host,scope,data,coords,ancestors,signal)=>{
      const holder=node('div',null,'tf-child-rows');
      function draw(){
        holder.replaceChildren();
        for(const book of compiled){
          const recipe=book.data.recipe.child;
          if(recipe.parent!==scope)continue;
          const detail=node('details',null,'sheet-branch'),summary=node('summary',recipe.name);
          const content=node('div',null,'tf-child-content');
          detail.dataset.childTable=recipe.name;
          holder.append(detail);detail.append(summary,content);
          let task;
          async function inspect(occurrence){
            task?.abort();task=new AbortController();
            const local=AbortSignal.any([task.signal,signal]);
            content.textContent='Calculating rows…';
            try{
              const rows=await parents(scope,data,coords,ancestors,book,local);
              const result=await run({action:'childPreview',recipe,columns,rows},local);
              local.throwIfAborted();
              const k=win.GatewayBitcoinSheet.columns[scope][0];
              const records=result.rows.filter(r=>r[k]===data[k]&&
                ['input_index','output_index','item_index'].every(key=>coords[key]==null||r[key]===coords[key]));
              const start=occurrence==null?0:records.findIndex(r=>Number(r.occurrence)===occurrence);
              check(start>=0,'This result is no longer available on the selected parent.');
              if(!records.length){content.textContent='No child rows for this parent.';return;}
              const size=25;
              function page(offset){
                const grid=node('table',null,'tf-child-grid'),header=grid.createTHead().insertRow(),body=grid.createTBody();
                const fields=book.fields.map(field=>field.name);
                for(const key of ['Occurrence',...fields])header.append(node('th',key));
                for(const result of records.slice(offset,offset+size)){
                  const tr=body.insertRow();tr.dataset.occurrence=String(result.occurrence);
                  for(const value of [result.occurrence,...fields.map(k=>result[k])])
                    tr.insertCell().textContent=value==null?'—':String(value);
                  if(Number(result.occurrence)===occurrence)tr.setAttribute('aria-current','true');
                }
                const nav=node('div',null,'tf-child-bar');
                const back=button(null,'Previous',()=>page(offset-size)),next=button(null,'Next',()=>page(offset+size));
                back.disabled=!offset;next.disabled=offset+size>=records.length;
                nav.append(node('span',(offset+1)+'–'+Math.min(offset+size,records.length)+' of '+records.length),back,next,
                  button(null,'Edit table',()=>edit(recipe.name)));
                const wrap=node('div',null,'tf-child-scroll');wrap.append(grid);
                content.replaceChildren(nav,wrap);
                body.querySelector('[aria-current]')?.scrollIntoView({block:'nearest'});
              }
              page(Math.floor(start/size)*size);return true;
            }catch(e){if(!local.aborted)content.textContent=e.message;}
          }
          detail.ontoggle=()=>{
            if(!detail.open){task?.abort();task=null;content.replaceChildren();}
            else if(!task)inspect();
          };
          detail.showOccurrence=async(n,signal)=>{
            detail.open=true;
            const ready=inspect(n),local=task;
            const cancel=()=>local.abort();
            signal.addEventListener('abort',cancel,{once:true});
            try{return !!await ready;}finally{signal.removeEventListener('abort',cancel);}
          };
        }
        if(holder.children.length)host.append(holder);else holder.remove();
      }
      draw();
      doc.addEventListener('gateway:tables-changed',draw,{signal});
      signal.addEventListener('abort',()=>holder.remove(),{once:true});
    };
    editor=edit;
    if(saved.length)compileSaved();
    return {trigger:menuButton('tables','Tables',()=>edit(),box),edit};
  }

  let navigation;
  async function locate(location,{localOnly=true,signal}={}){
    navigation?.abort();
    navigation=new AbortController();
    const local=signal?AbortSignal.any([signal,navigation.signal]):navigation.signal;
    try{
      const recipe=saved.find(t=>t.name===location.table);
      if(!recipe||!Number.isSafeInteger(location.occurrence))return false;
      if(localOnly&&recipe.parent!=='blocks'){
        const q=new URLSearchParams({height:location.height,block_hash:location.block_hash});
        const res=await win.fetch('/api/v1/table/block?'+q,{cache:'no-store',signal:local});
        if(!res.ok)return false;
        const row=await res.json();
        if(row.state!=='ready'||row.height!==location.height||row.block_hash!==location.block_hash)return false;
      }
      local.throwIfAborted();
      const child=await follow?.({height:location.height,block_hash:location.block_hash,txIndex:location.tx_index,
        inputIndex:location.input_index,outputIndex:location.output_index,itemIndex:location.item_index,
        tokenIndex:location.token_index,childTable:location.table,signal:local,localOnly});
      local.throwIfAborted();
      const detail=Array.from(child?.querySelectorAll(':scope > .tf-child-rows > details')||[])
        .find(item=>item.dataset.childTable===location.table);
      return !!detail&&await detail.showOccurrence(location.occurrence,local);
    }catch{return false;}
  }
  win.GatewayTableChildren={mount,list:()=>saved.slice(),books:()=>compiled.slice(),edit:name=>editor?.(name),
    locateNative:(value,signal)=>follow?.({...value,signal,localOnly:true}),
    connect:fn=>{follow=fn;},locate,attach:(...args)=>attach?.(...args)};
})(window);
