'use strict';
// A stored result is never execution authority. Reading the catalogue of
// runs does not load a worker, enable a recipe, or change a workbook.
(function(host){
  const endpoint='/api/v1/table/calculations',runtime='table-scan/1';
  const valid=v=>typeof v==='string'&&/^[a-f0-9]{64}$/.test(v);
  const fmt=v=>Number(v).toLocaleString('en-US');
  const label=d=>fmt(d.from)+(d.from===d.to?'':'–'+fmt(d.to));
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const encoded=data=>new TextEncoder().encode(JSON.stringify(data));
  const sha=async bytes=>Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),b=>b.toString(16).padStart(2,'0')).join('');
  async function api(options){
    const res=await fetch(endpoint,{credentials:'same-origin',cache:'no-store',...options});
    const data=await res.json();
    if(!res.ok)throw Error(data?.error||'Unable to read saved calculations.');
    return data;
  }
  const usable=(entry,revision,id)=>entry?.state==='ready'&&entry.source_revision===revision&&(entry.source_id||'')===(id||'')&&
    entry.definition?.runtime===runtime&&entry.definition?.format==='gateway.table-run/1';
  function mount({doc,node,button,id,message,refresh,change,onSelect,review,lock,finish,indexTabs}){
    const items=new Map(),verified=new Set();
    const channel=host.BroadcastChannel?new host.BroadcastChannel('gateway.table.runs.v1'):null;
    if(channel)channel.onmessage=()=>refresh();
    let sources=new Map(),ticket=0,read=null,write=false,invalid=false,expected=null;
    const available=entry=>usable(entry,sources.get(entry.source_id||''),entry.source_id);
    const reviewBox=node('div',null,'tf-index-confirm'),question=node('span');
    const proceed=button('run-confirm','Replace result',()=>save(true));
    reviewBox.append(question,button(null,'Cancel',()=>{reviewBox.hidden=true;expected=null;saveButton.focus();}),proceed);
    reviewBox.hidden=true;
    const saveButton=button('run-save','Save result',()=>save(false),null,'tf-primary');
    const info=id(node('div',null,'tf-status'),'run-status');
    info.setAttribute('role','status');
    const notify=(s='',bad=false)=>message(s,bad,info);
    const line=node('div',null,'tf-index-head');
    line.append(info,saveButton);
    const picker=id(node('select'),'runs','Saved calculations on this device');
    picker.onchange=()=>onSelect(items.get(picker.value));
    function options(){
      const selected=picker.value;
      picker.replaceChildren();
      const append=(key,title)=>{const option=node('option',title);option.value=key;picker.append(option);};
      append('','Saved calculations · '+items.size);
      for(const item of items.values()){
        const state=available(item)?verified.has(item.revision)?'checked':'saved':item.state==='damaged'?'damaged':'out of date';
        append(item.id,(item.definition?.name||'Unknown calculation')+' · '+label(item)+' · '+state);
      }
      if(items.has(selected))picker.value=selected;
      picker.hidden=!items.size;
      change();
    }
    function reset(){
      expected=null;reviewBox.hidden=true;notify();saveButton.hidden=false;
      saveButton.disabled=false;picker.disabled=false;
    }
    async function sync(source,longRuns=[]){
      if(write){invalid=true;return;}
      const version=++ticket;
      read?.abort();
      sources=new Map(longRuns.filter(r=>r.state==='ready').map(r=>[r.id,r.revision]));
      if(source)sources.set('',source.revision);
      if(!source&&!longRuns.length){items.clear();options();return;}
      read=new AbortController();
      try{
        const report=await api({signal:read.signal});
        if(version!==ticket)return;
        const rows=report.runs;
        check(Array.isArray(rows),'Missing saved calculation list.');
        items.clear();
        for(const item of rows)if(valid(item?.id)&&valid(item?.revision))items.set(item.id,item);
        options();
      }catch(e){
        if(version!==ticket)return;
        items.clear();options();notify('Saved runs unavailable. '+e.message,true);
      }finally{if(version===ticket)read=null;}
    }
    async function digest(run){
      const bytes=await run.runner.send('snapshot');
      return {bytes,values_hash:await sha(bytes),id:await sha(encoded(run.definition))};
    }
    async function verify(item,run){
      check(usable(item,run.revision,run.sourceId)&&item.from===run.from&&run.out.head.height===item.to&&run.out.head.block_hash===item.block_hash,'Source or definition changed. Rebuild this run.');
      const {id,values_hash}=await digest(run);
      check(id===item.id&&values_hash===item.values_hash,'Replay differs from the saved result. No saved values have been changed.');
      const list=await api({signal:run.signal});
      check(list.runs.some(r=>r.revision===item.revision&&r.id===id&&r.values_hash===values_hash&&usable(r,run.revision,run.sourceId)),
        'Saved data changed during verification.');
      run.signal.throwIfAborted();
      verified.add(item.revision);options();
      notify('Replayed and matched the saved values.');saveButton.hidden=true;
    }
    async function save(confirmed){
      const run=review();
      if(write||!run||run.signal.aborted||run.out.partial||run.out.restored)return;
      try{
        write=true;lock(true);picker.disabled=saveButton.disabled=true;reviewBox.hidden=true;
        read?.abort();++ticket;
        notify('Checking the source and calculated fields…');
        const afterSave=indexTabs?.onSave();
        const {bytes,id,values_hash}=await digest(run);
        const old=items.get(id);
        const unchanged=old&&usable(old,run.revision,run.sourceId)&&old.values_hash===values_hash&&old.from===run.from&&old.to===run.out.head.height;
        if(old&&!unchanged&&(!confirmed||expected!==old.revision)){
          expected=old.revision;
          question.textContent='Replace '+label(old)+' for this recipe with the current result? Other recipes stay unchanged.';
          reviewBox.hidden=false;proceed.focus();notify();
          return;
        }
        const head=run.out.head;
        const header={previous:old?.revision||'',source_revision:run.revision,from:run.from,to:head.height,
          block_hash:head.block_hash,definition:run.definition,...(run.sourceId?{source_id:run.sourceId}:{})};
        run.signal.throwIfAborted();
        const payload=new Blob([JSON.stringify(header).slice(0,-1),',"values":',bytes,'}'],{type:'application/json'});
        const data=await api({method:'POST',body:payload,signal:AbortSignal.timeout(90000)});
        check(data.id===id&&data.values_hash===values_hash&&usable(data,run.revision,run.sourceId)&&data.block_hash===head.block_hash&&
          data.from===run.from&&data.to===head.height&&valid(data.revision),'The saved calculation does not match this result. Check again.');
        items.set(id,data);verified.add(data.revision);options();
        channel?.postMessage('changed');
        const indexIssue=await afterSave?.('calculation',data,run.signal,notify);
        notify(indexIssue||'Saved · '+fmt(data.bytes)+' bytes · '+label(data),!!indexIssue);saveButton.hidden=true;
      }catch(e){
        notify(e.message||'Could not save. Check the current revision before retrying.',true);
      }finally{
        write=false;lock(false);saveButton.disabled=picker.disabled=false;
        if(invalid){invalid=false;finish();}
      }
    }
    return {line,picker,reviewBox,saveButton,reset,sync,verify,locked:()=>write,
      select(id){if(id&&items.has(id)){picker.value=id;picker.onchange();}},
      tracks(){
        return Array.from(items.values(),r=>({id:r.id,revision:r.revision,name:r.definition?.name||'Saved result',from:r.from,to:r.to,
          covered:available(r),verified:verified.has(r.revision)&&available(r),
          title:available(r)?label(r):r.state==='damaged'?'Damaged':'Stale',mode:r.definition?.mode,book:r.definition?.recipe?.fingerprint}));
      }};
  }
  host.GatewayTableRuns={mount,sha};
})(typeof window==='undefined'?globalThis:window);
