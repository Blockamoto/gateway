'use strict';
// The review browser never executes imported content or contacts a peer.
(function(win){
  function mount({doc,box,loadExample}){
    const node=(tag,text,cls)=>{const e=doc.createElement(tag);if(text!=null)e.textContent=text;if(cls)e.className=cls;return e;};
    const button=(text,fn)=>{const e=node('button',text);e.type='button';e.addEventListener('click',fn);return e;};
    const options=(el,list)=>el.replaceChildren(...list.map(([value,title])=>{const o=node('option',title);o.value=value;return o;}));
    const fmt=n=>n.toLocaleString('en-US');
    const label=(n,noun)=>fmt(n)+' '+noun+(n===1?'':'s');
    const title=s=>s.replace(/_/g,' ').replace(/\b(tx|id|txid|wtxid|sha256|utxo)\b/g,x=>x.toUpperCase()).replace(/^./,c=>c.toUpperCase());
    const entry=node('div',null,'ti-import-launch');entry.hidden=true;
    const link=button('Browse imported tables',show);link.id='tf-imported-open';
    const caption=node('span');entry.append(link,caption);
    const dialog=node('dialog',null,'tf-dialog');dialog.id='tf-imported';
    dialog.setAttribute('aria-label','Imported tables');box.append(dialog);
    const head=node('div',null,'ti-import-head');
    head.append(node('h2','Imported tables'),node('span','0.7.9  ·  Read only','ti-import-badge'),button('Close',()=>dialog.close()));
    const summary=node('p',null,'tf-description'),controls=node('form',null,'ti-import-bar');
    const verify=node('div',null,'ti-import-check');
    const verifyFields=button('Check native fields',recheck);
    verifyFields.title='Recheck saved Table ranges locally for this session. No new data is downloaded or saved.';
    const checkResult=node('span');checkResult.setAttribute('role','status');
    verify.append(verifyFields,checkResult);
    const select=node('select');select.id='tf-imported-select';select.setAttribute('aria-label','Imported table');
    const key=node('select');key.setAttribute('aria-label','Exact lookup field');
    const query=node('input');query.type='search';query.placeholder='Exact value';query.spellcheck=false;query.autocomplete='off';
    query.setAttribute('aria-label','Find an exact value');
    const find=node('button','Find');find.type='submit';
    const reset=button('Clear',()=>{query.value='';change(false);});
    controls.append(select,key,query,find,reset);
    const scope=node('p',null,'tf-description');
    const details=node('details'),detailsTitle=node('summary','Migration notes'),notes=node('ul');
    details.append(detailsTitle,notes);
    const scroll=node('div',null,'ti-import-view');scroll.tabIndex=0;
    const table=node('table');scroll.append(table);
    const status=node('span');status.setAttribute('role','status');
    const bottom=node('div',null,'ti-import-foot');
    const previous=button('Previous',()=>{if(back.length)openPage(back.pop());});
    const next=button('Next',()=>{if(more){back.push(at);openPage(more);}});
    const edit=button('Review editable Inscriptions',()=>{dialog.close();loadExample();});
    edit.title='Open the built-in Table functions and formulas for review. Saved observations stay separate.';
    bottom.append(status,edit,previous,next);
    dialog.append(head,summary,verify,controls,scope,details,scroll,bottom);
    const cell=node('dialog',null,'tf-dialog');cell.id='tf-imported-cell';cell.setAttribute('aria-label','Imported field value');
    const cellTitle=node('strong'),content=node('pre');cell.append(cellTitle,content,button('Close value',()=>cell.close()));dialog.append(cell);
    let data,task,checking,back=[],at={},more,lookup=null,generation=0;
    const current=()=>data?.tables.find(t=>t.id===select.value);
    function cancel(){task?.abort();return ++generation;}
    async function request(body){
      task=new AbortController();
      const res=await win.fetch('/api/v1/table/imports',{method:'POST',body:JSON.stringify(body),headers:{'Content-Type':'application/json'},cache:'no-store',signal:task.signal});
      const result=await res.json();
      if(!res.ok)throw Error(result.error||'Check the saved import and its header chain.');
      return result;
    }
    async function refresh(){
      const ticket=cancel();link.disabled=true;
      try{
        const info=await request({action:'list'});if(ticket!==generation)return;
        data=info;data.tables??=[];entry.hidden=!info.present;
        if(!info.present)return;
        caption.textContent=label(info.tables.length,'saved table')+' · '+label(info.raw,'retained block');
        link.disabled=false;
      }catch(e){
        if(ticket!==generation)return;
        entry.hidden=false;caption.textContent=e.message;link.disabled=true;
      }
    }
    async function recheck(){
      if(checking||!dialog.open)return;
      const ctrl=checking=new AbortController();
      const stable=data.segments;
      const channel=win.BroadcastChannel?new win.BroadcastChannel('gateway.table.segments.v1'):null;
      verifyFields.disabled=true;
      let done=0;
      try{
        for(const original of stable){
          let previous=-1;
          do{
            checkResult.textContent=fmt(done)+' of '+fmt(stable.length)+' ready · Checking blocks '+fmt(original.from)+'–'+fmt(original.to)+'…';
            const res=await win.fetch('/api/v1/table/segments',{method:'POST',cache:'no-store',signal:ctrl.signal,
              headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'verify',id:original.id,previous:original.revision,max_chunks:32})});
            const result=await res.json();
            if(!res.ok)throw Error(result.error||'This saved range is unavailable.');
            const s=win.GatewayTableSegments.validate(result);
            if(s.id!==original.id||s.live||s.revision!==original.revision||s.from!==original.from||s.to!==original.to||
              s.through!==original.to||s.fields.join()!==original.fields.join()||s.checked_segments<=previous||
              !['ready','resume'].includes(s.state))throw Error(s.message||'The saved range changed. Reopen Tables to check the current source.');
            if(ctrl.signal.aborted)return;
            if(s.state==='ready')break;
            previous=s.checked_segments;
          }while(!ctrl.signal.aborted);
          if(ctrl.signal.aborted)return;
          done++;channel?.postMessage('updated');
        }
        checkResult.textContent=label(done,'range')+' ready in Table. All checks used local files.';
      }catch(error){
        if(!ctrl.signal.aborted)checkResult.textContent=fmt(done)+' of '+fmt(stable.length)+' ready · '+error.message;
      }finally{
        channel?.close();
        if(checking===ctrl){checking=null;verifyFields.disabled=false;}
      }
    }
    function show(){
      if(!data?.present)return;
      summary.textContent='Checked headers through block '+fmt(data.height)+' · '+label(data.raw,'retained block')+' · '+label(data.segments?.length||0,'native Table range')+'. Historical decisions keep their original scope.';
      verify.hidden=!data.segments?.length;verifyFields.disabled=false;
      checkResult.textContent='Check saved fields for this session without downloading any blocks.';
      notes.replaceChildren(...(data.notes||[]).map(text=>node('li',text)));
      details.hidden=!notes.childElementCount;
      options(select,data.tables.map(t=>[t.id,t.name+'  ·  '+fmt(t.rows)]));
      if(!data.tables.length)options(select,[['','Headers and blocks only']]);
      dialog.showModal();change(true);
    }
    function change(reload){
      const t=current();
      if(reload){
        query.value='';options(key,(t?.keys||[]).map(k=>[k,title(k)]));
        for(const el of [key,query,find,reset])el.hidden=!t?.keys?.length;
        edit.hidden=t?.layer!=='reveal_records'||!win.GatewayInscriptionsExample;
      }
      back=[];lookup=null;openPage({start:0});
    }
    function value(row,n,field,value){
      const el=node('td');
      if(value===null){el.textContent='—';el.title='Unavailable';el.className='ti-import-null';}
      else{
        const s=value===''?'“”':String(value);
        if(s.length>34){
          const show=button(s.slice(0,24)+'…',()=>{
            cellTitle.textContent=title(field)+' · row '+fmt(n+1);
            content.textContent=s;cell.showModal();
          });
          show.title='Open full '+title(field);el.append(show);
        }else el.textContent=s;
      }
      row.append(el);
    }
    async function openPage(page){
      const ticket=cancel(),t=current();at=page;more=null;
      previous.disabled=next.disabled=true;table.replaceChildren();scroll.scrollTo(0,0);
      if(!t){status.textContent='Open the Bitcoin sheet to view the verified data.';scope.textContent='';return;}
      const countKey=t.key_rows?.[key.value];
      scope.textContent=t.scope+(countKey>0&&countKey<t.rows?' '+title(key.value)+' is available on '+fmt(countKey)+' of '+fmt(t.rows)+' rows. Search covers those rows only.':'');
      status.textContent='Checking source…';
      try{
        const q={action:'page',id:t.id,revision:t.revision,limit:30,...page,...(lookup||{})};
        const result=await request(q);if(ticket!==generation)return;
        const heading=table.createTHead().insertRow();heading.append(node('th','Row'),...t.columns.map(col=>node('th',title(col))));
        const body=table.createTBody();
        result.rows.forEach((values,i)=>{
          const row=body.insertRow(),n=result.positions[i];row.append(node('th',fmt(n+1)));
          values.forEach((v,k)=>value(row,n,t.columns[k],v));
        });
        const count=result.rows.length;
        const start=page.start||0;
        if(result.more)more=lookup?{cursor:result.cursor}:{start:start+count};
        previous.disabled=!back.length;next.disabled=!more;
        status.textContent=lookup?(label(result.total,'matching row')+' · '+(result.mode==='index'?'Exact index':'Saved scan')):count?
          'Rows '+fmt(start+1)+'–'+fmt(start+count)+' of '+fmt(t.rows):'No saved rows for this scope.';
      }catch(e){if(ticket===generation){status.textContent=e.message;previous.disabled=!back.length;}}
    }
    controls.addEventListener('submit',e=>{
      e.preventDefault();if(!key.value)return;
      const kind=current()?.key_kinds?.[key.value]||'text';
      if(kind==='integer'&&!/^(?:0|-?[1-9]\d*)$/.test(query.value.trim())){status.textContent='Enter a whole number without commas.';return;}
      if(kind==='boolean'&&!/^(?:true|false)$/.test(query.value.trim())){status.textContent='Enter true or false.';return;}
      lookup={key:key.value,match:{kind,value:kind==='text'?query.value:query.value.trim()}};
      back=[];openPage({});
    });
    select.addEventListener('change',()=>change(true));key.addEventListener('change',()=>change(false));
    dialog.addEventListener('close',()=>{checking?.abort();checking=null;cancel();table.replaceChildren();content.textContent='';});
    box.addEventListener('close',()=>{if(dialog.open)dialog.close();cancel();});
    return {entry,refresh};
  }
  win.GatewayImportedTables={mount};
})(window);
