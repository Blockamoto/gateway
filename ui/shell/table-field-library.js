'use strict';
// A library entry is a normal workbook fragment. The editor validates its
// functions and compiles its expressions before anything can be selected.
// No category may supply an evaluator, an index hook or a storage policy.
(function(host){
  const files=['address','chain','outpoints','issuance','scripts'];
  const norm=s=>s.trim().toLowerCase();
  const id=(scope,name)=>scope+'/'+norm(name);
  const fieldID=f=>id(f.scope,f.name);
  const index=(items,key)=>new Map(items.map(item=>[key(item),item]));
  const functionID=f=>f.name.toUpperCase();
  const verify=(ok,message)=>{if(!ok)throw Error(message)};
  function join(templates){
    const book={name:'Field library',formulas:[],functions:[],descriptions:[]},rows=[];
    for(const t of templates){
      verify(typeof t.name==='string'&&typeof t.description==='string'&&Array.isArray(t.functions)&&
        Array.isArray(t.formulas)&&t.descriptions?.length===t.functions.length,'Invalid library group.');
      const secondary=new Set(t.secondary||[]);
      book.functions.push(...t.functions);
      book.descriptions.push(...t.descriptions);
      for(const f of t.formulas){
        book.formulas.push(f);
        rows.push({group:t.name,description:t.description,secondary:secondary.has(f.source.split('=')[0].trim())});
      }
    }
    return {book,rows};
  }
  function library(data,rows){
    const {engine,book}=data;
    verify(engine.fields.length===rows.length,'Incomplete library.');
    const fields=index(engine.fields,fieldID),functions=index(engine.functions,functionID);
    const descriptions=new Map(book.functions.map((text,i)=>[text.trim(),book.descriptions?.[i]||'']));
    const entries=engine.fields.map((field,i)=>({...rows[i],id:fieldID(field),field}));
    // Walk only dependencies reachable from a selection. Same-named fields at
    // a different level do not participate. A helper can call another helper.
    function select(current,keys){
      const wanted=new Set(),helpers=new Set(),available=index(current.engine.fields,fieldID);
      const custom=index(current.engine.functions,functionID);
      function visit(entry){
        const seen=entry.scope?wanted:helpers;
        if(seen.has(entry))return;
        seen.add(entry);
        if(entry.scope)for(const ref of entry.references){
          const linked=fields.get(id(entry.scope,ref));
          if(linked)visit(linked);
        }
        for(const name of entry.calls){
          const helper=functions.get(name.toUpperCase());
          if(helper)visit(helper);
        }
      }
      for(const key of keys){
        verify(fields.has(key),'Choose a field from this library.');
        visit(fields.get(key));
      }
      function needed(entry,existing){
        if(!existing)return true;
        verify(existing.source===entry.source&&existing.fingerprint===entry.fingerprint,
          'Your '+entry.name+' has a different definition. Rename it or choose another field. Your recipe is unchanged.');
        return false;
      }
      const addFields=engine.fields.filter(f=>wanted.has(f)&&needed(f,available.get(fieldID(f))));
      const addFunctions=engine.functions.filter(f=>helpers.has(f)&&needed(f,custom.get(functionID(f))));
      const next=current.book,remaining=128-next.functions.length-next.formulas.length;
      const cost=addFields.length+addFunctions.length;
      verify(cost<=remaining,'These fields and functions need '+cost+' slots. Your recipe has '+remaining+' left. Select fewer fields.');
      const incoming={...next,
        formulas:next.formulas.concat(addFields.map(({scope,source})=>({scope,source}))),
        functions:next.functions.concat(addFunctions.map(f=>f.source))};
      if(addFunctions.length)incoming.descriptions=next.functions.map((_,i)=>next.descriptions?.[i]||'')
        .concat(addFunctions.map(f=>descriptions.get(f.source)||''));
      const result={book:incoming,fields:addFields,functions:addFunctions};
      // Recompilation against the actual workbook is the final check. A
      // colliding name may never silently bind to a different dependency.
      result.verify=compiled=>{
        const finalFields=index(compiled.fields,fieldID),finalFns=index(compiled.functions,functionID);
        for(const f of [...wanted,...current.engine.fields])
          verify(finalFields.get(fieldID(f))?.fingerprint===f.fingerprint,'Field dependency changed for '+f.name+'.');
        for(const f of [...helpers,...current.engine.functions])
          verify(finalFns.get(functionID(f))?.fingerprint===f.fingerprint,'Function dependency changed for '+f.name+'.');
      };
      return result;
    }
    return {entries,select,fieldID,functions,fields,descriptions};
  }
  function mount({node,id,button,dialog,option,select,prepare,action,message,titles,read,commit}){
    const box=dialog('Field library','library');
    const bar=node('div',null,'tf-lib-bar'),group=select('library-group','Field group');
    const query=id(node('input'),'library-search','Search library fields');
    query.type='search';query.placeholder='Search fields';query.autocomplete='off';
    const list=id(node('div',null,'tf-lib-list'),'library-list');
    const instructions=node('p','Choose fields to add to your recipe. Each formula and its supporting functions remain editable.','tf-description');
    const actions=node('div',null,'tf-actions'),status=id(node('div',null,'tf-status'),'library-status');
    const summary=node('details',null,'tf-lib-plan');
    status.setAttribute('role','status');
    const clear=button('library-clear','Clear',()=>{chosen.clear();render();});
    const cancel=button('library-cancel','Cancel',()=>box.close());
    const bulk=button('library-select','Select shown',()=>{
      for(const tick of visible()){
        tick.checked=true;chosen.add(tick.value);
      }
      preview();
    },'Select all visible fields in this list');
    const apply=button('library-add','Add selected',()=>action(add,status),null,'tf-primary');
    bar.append(query,group);
    actions.append(bulk,clear,cancel,apply);
    box.append(instructions,bar,list,summary,status,actions);
    const chosen=new Set();
    let catalogue,base,sequence=0,reading=false,selectedName;
    const active=version=>box.open&&version===sequence;
    const noun=(n,word)=>n+' '+word+(n===1?'':'s');
    const visible=()=>Array.from(list.querySelectorAll('input:enabled')).filter(tick=>
      !tick.closest('.tf-lib-more:not([open])')&&!tick.closest('[data-conflict]'));
    const updateBulk=()=>{
      bulk.disabled=reading||list.inert||!visible().some(tick=>!chosen.has(tick.value));
    };
    function dependencies(extras){
      for(const tick of list.querySelectorAll('input:enabled')){
        const needed=extras.has(tick.value);
        tick.indeterminate=needed;
        const label=tick.parentElement.querySelector('.tf-lib-required');
        if(label)label.hidden=!needed;
      }
    }
    function preview(){
      updateBulk();
      apply.disabled=true;clear.disabled=!chosen.size;
      summary.hidden=true;summary.replaceChildren();message('',false,status);
      if(!chosen.size){dependencies(new Set());return;}
      try{
        const plan=catalogue.select(base,chosen);
        const supporting=plan.fields.filter(f=>!chosen.has(fieldID(f)));
        dependencies(new Set(supporting.map(fieldID)));
        const extras=supporting.map(f=>f.name);
        const title=[noun(plan.fields.length,'field'),noun(plan.functions.length,'function')].join(' · ');
        summary.append(node('summary',title));
        if(extras.length)summary.append(node('p','Supporting fields · '+extras.join(', ')));
        if(plan.functions.length)summary.append(node('p','Functions · '+plan.functions.map(f=>f.name).join(', ')));
        if(!extras.length&&!plan.functions.length)summary.append(node('p','No extra fields or functions required.'));
        summary.hidden=false;apply.disabled=!plan.fields.length;
      }catch(e){dependencies(new Set());message(e.message,true,status);}
    }
    function row(entry,existing){
      const f=entry.field,added=existing.get(entry.id);
      const same=added?.source===f.source&&added?.fingerprint===f.fingerprint;
      const line=node('div',null,'tf-lib-field'),label=node('label'),tick=node('input');
      tick.type='checkbox';tick.value=entry.id;tick.disabled=same;
      tick.setAttribute('aria-label',titles[f.scope]+' / '+f.name);
      tick.checked=same||chosen.has(entry.id);
      if(same)line.dataset.added='true';
      else if(added)line.dataset.conflict='true';
      tick.onchange=()=>{
        if(tick.checked)chosen.add(entry.id);else chosen.delete(entry.id);
        preview();
      };
      const name=node('span',f.name),level=node('small',titles[f.scope]);
      name.append(level);
      if(added)name.append(node('small',same?'In recipe':'Name in use','tf-lib-label'));
      else{
        const needed=node('small','Required','tf-lib-label tf-lib-required');
        needed.hidden=true;name.append(needed);
      }
      label.append(tick,name);
      const formula=node('details'),head=node('summary','ƒx');
      head.setAttribute('aria-label','Formula for '+f.name);
      head.title='Inspect formula';
      formula.append(head,node('code',f.source));
      line.append(label,formula);
      return line;
    }
    function render(){
      list.replaceChildren();
      const term=norm(query.value),current=index(base.engine.fields,fieldID);
      const groups=new Map();
      for(const item of catalogue.entries){
        if(group.value&&group.value!==item.group)continue;
        const f=item.field;
        if(term&&!norm([f.name,titles[f.scope],item.group,f.source].join(' ')).includes(term))continue;
        if(!groups.has(item.group))groups.set(item.group,[]);
        groups.get(item.group).push(item);
      }
      for(const [name,entries] of groups){
        const section=node('section'),more=node('details',null,'tf-lib-more');
        section.append(node('h3',name),node('p',entries[0].description,'tf-description'));
        more.append(node('summary','Coordinates and lookup keys'));
        more.ontoggle=updateBulk;
        more.open=!!term||entries.some(e=>e.secondary&&chosen.has(e.id));
        for(const entry of entries)(entry.secondary?more:section).append(row(entry,current));
        if(more.childElementCount>1)section.append(more);
        list.append(section);
      }
      if(!groups.size)list.append(node('p','No matching fields. Try another group or search.','tf-description'));
      list.scrollTop=0;preview();
    }
    query.oninput=group.onchange=()=>{if(catalogue&&!reading)render()};
    async function load(token){
      if(!catalogue){
        const templates=await Promise.all(files.map(async name=>{
          const r=await host.fetch('/shell/examples/table-index-'+name+'.json',
            {cache:'no-cache',credentials:'same-origin',signal:AbortSignal.timeout(10000)});
          verify(r.ok,'Could not open the field library. Reopen it to retry.');
          return r.json();
        }));
        if(!active(token))return;
        const {book,rows}=join(templates);
        const data=await prepare(book,compiled=>compiled);
        catalogue=library(data,rows);
        option(group,'','All groups');
        for(const name of new Set(rows.map(r=>r.group)))option(group,name,name);
      }
      if(!active(token))return;
      reading=false;group.disabled=false;query.disabled=false;
      group.value='';render();query.focus();
    }
    function open(name){
      selectedName=name;
      base=read();
      query.value='';chosen.clear();list.replaceChildren();
      query.disabled=group.disabled=apply.disabled=bulk.disabled=clear.disabled=reading=true;
      summary.hidden=true;
      box.showModal();
      const token=++sequence;
      action(()=>load(token),status);
    }
    async function add(){
      if(!box.open||!chosen.size||apply.disabled)return;
      const token=sequence;
      const plan=catalogue.select(base,chosen);
      const show=plan.fields.find(f=>chosen.has(fieldID(f)));
      if(!show)return;
      apply.disabled=true;
      query.disabled=group.disabled=bulk.disabled=clear.disabled=true;list.inert=true;
      try{
        const data=await prepare({...plan.book,name:selectedName},compiled=>compiled);
        if(!active(token))return;
        verify(read().book===base.book,'Your recipe changed. Reopen the library.');
        plan.verify(data.engine);
        const i=data.engine.fields.findIndex(f=>fieldID(f)===fieldID(show));
        commit(data,i);
        box.close();
        message('Added '+noun(plan.fields.length,'field')+' and '+noun(plan.functions.length,'function')+
          '. '+show.name+' is in '+titles[show.scope]+'.');
      }finally{
        list.inert=false;
        if(active(token)){
          apply.disabled=false;
          query.disabled=group.disabled=clear.disabled=false;updateBulk();
        }
      }
    }
    return {open,box};
  }
  host.GatewayTableFieldLibrary=Object.freeze({files:Object.freeze(files),join,library,mount});
})(typeof window==='undefined'?globalThis:window);
