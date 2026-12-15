'use strict';
// Both secondary entry points use the same column, filter and download model.
// Visibility is deliberately absent from the search and recipe identities.
(function(host){
  const titles={value:'Value',type:'Type',height:'Block',tx_index:'TX index',input_index:'Input',
    output_index:'Output',item_index:'Witness',token_index:'Token',occurrence:'Occurrence',
    txid:'TX ID',block_hash:'Block hash',part:'Part',row:'Row'};
  const fmt=n=>n.toLocaleString('en-US');
  const check=(ok,message)=>{if(!ok)throw Error(message);};
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const textKeys=new Set(['txid','block_hash','type']);
  const changed='The selection or its saved rows changed. Search again before downloading.';
  const signature=o=>JSON.stringify([o?.source?.kind,o?.source?.id,o?.source?.revision,
    o?.query,o?.field,o?.table,o?.total,o?.missing,o?.from,o?.to,o?.target_to,!!o?.partial,
    o?.coverage?.map(({from,to})=>[from,to])]);
  function keys(rows,mixed){
    const list=new Set(['value']);
    if(mixed)list.add('type');
    for(const row of rows){
      for(const k of Object.keys(row.location||{}))
        if(Object.hasOwn(titles,k)&&row.location[k]!=null)list.add(k);
      if(!count(row.location?.height)){list.add('part');list.add('row');}
    }
    return Object.keys(titles).filter(k=>list.has(k));
  }
  function cell(item,k){
    if(k==='value')return item.key.kind==='boolean'?item.key.value==='true':item.key.value;
    if(k==='type')return item.key.kind;
    if(k==='part'||k==='row')return item[k];
    return item.location?.[k]??null;
  }
  function file(page,full,scope,columns,format,query){
    const writer=host.GatewayTableExport;
    check(page?.query&&signature(full)===signature(page)&&!full.next&&count(full.total)&&
      Array.isArray(full.rows)&&full.rows.length===full.total&&full.rows.every(item=>
        ['integer','text','boolean'].includes(item?.key?.kind)&&typeof item.key.value==='string'&&
        count(item.part)&&count(item.row)&&typeof item.location==='object'),changed);
    check(count(full.from)&&count(full.to)&&full.to>=full.from&&Array.isArray(full.coverage),changed);
    const target=full.target_to??full.to;
    const gaps=writer.coverage({from:full.from,to:target,spans:full.coverage});
    check(full.partial||!gaps.length,changed);
    // A mixed source can have extra locations on a later page. Include those
    // in the normal layout, applying the same hidden set before serialization.
    const available=new Set([...columns,...keys(full.rows,columns.includes('type'))]);
    const natural=Object.keys(titles).filter(k=>available.has(k));
    const visible=host.GatewayTableColumns?.visible(scope,natural)??natural;
    check(visible.length,'Show a column before exporting.');
    const rows=full.rows.map(item=>Object.fromEntries(visible.map(k=>[k,cell(item,k)])));
    const metadata={network:'mainnet',source:full.source,table:full.table,field:full.field,
      from:full.from,to:full.to,target_to:target,partial:!!full.partial,coverage:full.coverage,gaps,
      row_count:rows.length,missing_values:full.missing,columns:visible,order:query.sort||'value',
      direction:query.reverse?'descending':'ascending',query:full.query};
    const blob=writer.encode({format,meta:metadata,columns:visible,rows});
    const name=String(full.field).replace(/[^a-z0-9_-]/gi,'_').slice(0,48)||'field';
    const filename='gateway-'+name+'-'+full.from+'-'+full.to+(full.partial?'-partial':'')+'.'+format;
    return {blob,filename};
  }
  function create({doc,grid,anchor,prefix,order,mode,type,low,high,configure,search,notify,signal}){
    const el=(tag,text,cls)=>{
      const n=doc.createElement(tag);
      if(text!==undefined)n.textContent=text;
      if(cls)n.className=cls;
      return n;
    };
    const button=(text,action,aria)=>{
      const b=el('button',text);b.type='button';b.onclick=action;
      if(aria)b.setAttribute('aria-label',aria);
      return b;
    };
    const action=(key,text,fn)=>{
      const b=button(text,fn);b.id=prefix+key;return b;
    };
    const bar=el('div',undefined,'rv-tools');
    const reset=action('clear','Clear filters',()=>{
      if(!state)return;
      state.where.clear();state.sort='value';order.value='asc';mode.value='browse';configure(true);search();
    });
    const label=el('span','','rv-selection');
    const json=action('json','Export JSON',()=>download('json'));
    const csv=action('csv','Export CSV',()=>download('csv'));
    const cancel=action('cancel','Cancel export',()=>{writing?.abort();writeState();notify('Export cancelled.');});
    const confirm=action('partial','Export checked rows only',()=>download(pending,true));
    const undo=button('Cancel',()=>{pending=null;writeState();notify();});
    bar.append(reset,label,json,csv,confirm,undo,cancel);anchor.before(bar);bar.hidden=true;
    grid.classList.add('rv-grid');
    let scope,state,page,query,columns=[],fetchAll,life,writing,pending,menu;
    function writeState(){
      const working=writing&&!writing.signal.aborted;
      confirm.hidden=undo.hidden=!pending;
      json.hidden=csv.hidden=!!pending||!!working;
      cancel.hidden=!working;
      reset.disabled=!!working;
    }
    function clear(){
      menu?.remove();menu=null;
      life?.abort();writing?.abort();writing=null;pending=null;
      page=query=fetchAll=null;bar.hidden=true;
    }
    signal?.addEventListener('abort',clear,{once:true});
    function select(key,saved){
      clear();
      scope='secondary:'+key;
      state={sort:saved?.sort||'value',where:new Map(saved?.where||[])};
      columns=[];
    }
    function input(target){
      if(target!==order)state?.where.delete('value');
    }
    function options(){
      return {...(state?.sort&&state.sort!=='value'?{sort:state.sort}:{}),
        ...(state?.where.size?{where:[...state.where.values()]}:{})};
    }
    async function download(format,approved=false){
      if(!page||writing&&!writing.signal.aborted)return;
      if(page.partial&&!approved){
        pending=format;
        notify('Partial coverage. This '+format.toUpperCase()+' will contain only matching rows in checked blocks.',true);
        writeState();return;
      }
      const ctrl=writing=new AbortController(),current=page;
      const initial=JSON.stringify(host.GatewayTableColumns?.visible(scope,columns));
      pending=null;writeState();
      try{
        const {limit,cursor,...bounds}=query;
        const {signal}=ctrl;
        notify('Checking every matching row across all pages…');
        check(count(current.total)&&current.total<=host.GatewayTableExport.limits.maxRows,
          'Export covers up to 150,000 matches. Narrow the filters and search again.');
        const full=await fetchAll({...bounds,export:true},signal);
        signal.throwIfAborted();
        check(page===current&&initial===JSON.stringify(host.GatewayTableColumns?.visible(scope,columns)),changed);
        const {blob,filename}=file(page,full,scope,columns,format,bounds);
        signal.throwIfAborted();
        if(typeof host.GatewayAndroid?.save==='function'){
          check(blob.size<=8388608,'Narrow the filters for Android export (8 MiB maximum).');
          const data=await blob.text();signal.throwIfAborted();
          check(host.GatewayAndroid.save(filename,data),'Finish the current Android download first.');
        }else{
          const link=el('a');link.href=URL.createObjectURL(blob);link.download=filename;
          doc.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(link.href),30000);
        }
        notify('Download requested · '+fmt(full.total)+(full.total===1?' match':' matches')+(full.partial?' · Partial coverage':''));
      }catch(e){
        if(!ctrl.signal.aborted)notify(String(e?.message||e).slice(0,320),true);
      }finally{if(writing===ctrl){writing=null;writeState();}}
    }
    function sort(k,direction){
      state.sort=k;order.value=direction;search();
    }
    function filtered(k){
      return state.where.has(k)||k==='value'&&mode.value!=='browse';
    }
    function filter(k,trigger){
      if(!page)return;
      menu?.remove();
      const win=doc.defaultView,caption=titles[k];
      const box=menu=el('form',undefined,'sheet-filter-menu rv-filter');
      box.popover='auto';box.setAttribute('role','dialog');box.setAttribute('aria-label','Results / '+caption);
      const close=()=>{box.hidePopover();trigger.focus({preventScroll:true});};
      const heading=el('div',undefined,'sheet-menu-heading');
      heading.append(el('strong',caption),button('×',close,'Close filter'));
      const sorts=el('div',undefined,'sheet-menu-sort');
      for(const dir of ['asc','desc']){
        const b=button(dir==='asc'?'Ascending':'Descending',()=>{close();sort(k,dir);});
        b.setAttribute('aria-pressed',String(state.sort===k&&order.value===dir));sorts.append(b);
      }
      box.append(heading,sorts);
      function control(label,aria,kind,value,choices){
        const wrap=el('label',label),c=el(choices?'select':'input');
        if(choices)for(const [v,title] of choices){const option=el('option',title);option.value=v;c.append(option);}
        else{c.type=kind;c.spellcheck=false;c.autocomplete='off';}
        c.setAttribute('aria-label',aria);c.value=value??'';
        wrap.append(c);box.append(wrap);return c;
      }
      const row=state.where.get(k),value=k==='value';
      let match,first,last;
      const kind=value?type.value:textKeys.has(k)?'text':'integer';
      const exact=mode.value==='exact',all=mode.value==='browse';
      if(kind==='boolean'){
        first=control('Value',caption+' value','',all?'':low.value,[['','All'],['true','True'],['false','False']]);
      }else if(kind==='text'){
        match=control('Match',caption+' match','',row?.contains!==undefined?'contains':row?.equals!==undefined||value?'equals':'contains',
          [['contains','Contains'],['equals','Equals']]);
        first=control('Text',caption+' text','search',row?.contains??row?.equals??(value&&!all?low.value:''));
        first.placeholder='Enter text';first.maxLength=4096;
      }else{
        first=control('From',caption+' minimum','text',value&&!all?low.value:row?.min);
        last=control('To',caption+' maximum','text',value&&!all?(exact?low.value:high.value):row?.max);
        first.placeholder='No minimum';last.placeholder='No maximum';
        for(const c of [first,last]){c.inputMode='numeric';c.maxLength=value?1235:10;}
      }
      const error=el('span','','sheet-menu-error');error.setAttribute('role','alert');
      const actions=el('div',undefined,'sheet-menu-actions');
      const remove=button('Clear filter',()=>apply(true),'Clear '+caption+' filter');
      remove.disabled=!filtered(k);
      const submit=el('button','Apply');submit.type='submit';submit.setAttribute('aria-label','Apply '+caption);
      actions.append(remove,submit);box.append(error,actions);
      function apply(clear){
        try{
          const a=clear?'':kind==='integer'?first.value.trim():first.value;
          const b=!clear&&last?last.value.trim():'';
          let condition;
          if(kind==='integer'&&(a||b)){
            for(const x of [a,b])if(x){
              check(/^(?:0|-?[1-9]\d*)$/.test(x),'Enter whole numbers without separators.');
              if(!value)check(BigInt(x)>=0n&&BigInt(x)<=4294967295n,'Choose a position from 0 to 4,294,967,295.');
            }
            check(!a||!b||BigInt(a)<=BigInt(b),'From must be less than or equal to To.');
            if(!value)condition={column:k,...(a?{min:a}:{}),...(b?{max:b}:{})};
          }else if(kind==='text'&&a&&(!value||match.value==='contains')){
            condition={column:k,[match.value]:a};
          }
          if(value){
            mode.value=clear||condition||kind!=='text'&&!a&&!b?'browse':
              kind==='integer'&&a!==b?'range':'exact';
            configure(true);
            if(mode.value!=='browse'){
              (kind==='boolean'?low.bool:low.field).value=a;
              if(last)high.field.value=b;
            }
          }
          if(condition)state.where.set(k,condition);else state.where.delete(k);
          close();search();
        }catch(e){error.textContent=e.message;place();}
      }
      box.onsubmit=e=>{e.preventDefault();apply(false);};
      function place(){
        const rect=trigger.getBoundingClientRect(),gap=6;
        box.style.left=Math.max(gap,Math.min(rect.left,win.innerWidth-box.offsetWidth-gap))+'px';
        const top=rect.bottom+gap,above=rect.top-box.offsetHeight-gap;
        box.style.top=Math.max(gap,Math.min(top+box.offsetHeight>win.innerHeight&&above>gap?above:top,
          win.innerHeight-box.offsetHeight-gap))+'px';
      }
      const pop=new AbortController();
      const cleanup=()=>{trigger.setAttribute('aria-expanded','false');pop.abort();box.remove();};
      box.ontoggle=()=>{if(!box.matches(':popover-open'))cleanup();};
      life.signal.addEventListener('abort',cleanup,{once:true,signal:pop.signal});
      win.addEventListener('resize',place,{signal:pop.signal});
      win.addEventListener('scroll',place,{signal:pop.signal,capture:true});
      // Inside a modal dialog the popover must remain a descendant.
      (grid.closest('dialog')||doc.body).append(box);trigger.setAttribute('aria-expanded','true');
      box.showPopover();place();first.focus({preventScroll:true});
    }
    function show(data,request,load,keys){
      life=new AbortController();
      page=data;query=request;fetchAll=load;
      const headers=grid.tHead?.rows[0];
      const orderKeys=keys||Array.from(headers?.cells||[],th=>th.dataset.field);
      const enabled=orderKeys.filter(k=>Object.hasOwn(titles,k));
      if(enabled.length)columns=enabled;
      if(!columns.length)columns=['value'];
      bar.hidden=false;
      const where=[...state.where.keys()];
      if(mode.value!=='browse')where.unshift('value');
      const detail=[];
      if(where.length)detail.push('Filtered by '+where.map(k=>titles[k]).join(', '));
      if(state.sort!=='value')detail.push('Sorted by '+titles[state.sort]);
      if(data.partial)detail.push('Checked blocks only');
      label.textContent=detail.join(' · ');
      reset.hidden=!where.length&&state.sort==='value'&&order.value==='asc';
      writeState();
      if(!headers||orderKeys.length!==headers.cells.length)return;
      for(const [i,k] of orderKeys.entries()){
        if(!Object.hasOwn(titles,k))continue;
        const th=headers.cells[i],caption=titles[k];
        th.scope='col';th.dataset.field=k;
        const by=button(caption,()=>sort(k,state.sort===k&&order.value==='asc'?'desc':'asc'),'Sort results by '+caption);
        by.className='sheet-sort';by.title='Sort by '+caption;
        let dismissing=false;
        const trigger=button('',()=>{if(!dismissing)filter(k,trigger);dismissing=false;},'Filter results by '+caption);
        trigger.className='sheet-filter';trigger.title='Filter '+caption+(filtered(k)?' (active)':'');
        trigger.setAttribute('aria-haspopup','dialog');trigger.setAttribute('aria-expanded','false');
        trigger.onpointerdown=()=>{dismissing=trigger.getAttribute('aria-expanded')==='true';};
        trigger.onkeydown=()=>{dismissing=false;};
        th.toggleAttribute('data-filtered',filtered(k));
        if(state.sort===k)th.setAttribute('aria-sort',order.value==='asc'?'ascending':'descending');
        th.replaceChildren(by,trigger);
      }
      host.GatewayTableColumns?.attach({table:grid,scope,keys:orderKeys,locked:['inspect'],signal:life.signal});
    }
    return {options,select,show,clear,input,snapshot:()=>({sort:state?.sort,where:[...(state?.where||[])]})};
  }
  host.GatewayTableResultView={create,file,keys,cell};
})(typeof window==='undefined'?globalThis:window);
