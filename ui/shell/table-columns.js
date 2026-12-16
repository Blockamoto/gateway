'use strict';
// A layout is local presentation state. Keys refer to the original fields,
// never row offsets. Neither the source arrays nor the recipe are rearranged.
(function(host){
  const prefix='gateway.table.columns.v1.';
  const loaded=new Map(),bound=new WeakMap(),listeners=new Map();
  const valid=x=>typeof x==='string'&&x.length>0&&x.length<=512;
  const unique=keys=>[...new Set(Array.isArray(keys)?keys.filter(valid):[])].slice(0,2048);
  function state(scope){
    if(!loaded.has(scope)){
      let raw;
      try{raw=JSON.parse(host.localStorage.getItem(prefix+scope));}catch{}
      loaded.set(scope,{order:unique(raw?.order),hidden:new Set(unique(raw?.hidden)),shown:new Set(unique(raw?.shown))});
    }
    return loaded.get(scope);
  }
  function save(scope){
    const {order,hidden,shown}=state(scope);
    try{
      if(!order.length&&!hidden.size&&!shown.size)host.localStorage.removeItem(prefix+scope);
      else host.localStorage.setItem(prefix+scope,JSON.stringify({order,hidden:[...hidden],shown:[...shown]}));
    }catch{} // A full or unavailable preference store still permits session changes.
  }
  function refresh(scope){
    for(const update of listeners.get(scope)||[])update();
  }
  // Preserve the original slots for newly added columns, and for columns
  // absent on this page of a mixed secondary index.
  function merge(keys,desired){
    const all=new Set(keys),available=desired.filter(k=>all.has(k)),known=new Set(available);
    let i=0;
    return keys.map(k=>known.has(k)?available[i++]:k);
  }
  function order(scope,keys,locked=[]){
    const fixed=new Set(locked),loose=keys.filter(k=>!fixed.has(k));
    return [...keys.filter(k=>fixed.has(k)),...merge(loose,state(scope).order)];
  }
  function move(scope,keys,source,target,locked=[]){
    const next=order(scope,keys,locked),a=next.indexOf(source),b=next.indexOf(target);
    if(a<0||b<0||a===b||locked.includes(source)||locked.includes(target))return;
    next.splice(a,1);next.splice(b,0,source);
    const model=state(scope);
    model.order=unique(merge([...new Set([...model.order,...next])],next));
    save(scope);refresh(scope);
  }
  const track=(scope,key)=>key.startsWith('formula:')?'custom:'+scope+':'+key.slice(8).toLowerCase():
    (scope==='headers'?'blocks':scope)+'.'+key;
  const fixed=scope=>scope==='headers'?undefined:host.GatewayBitcoinSheet?.grids?.[scope]?.[0];
  function hydrate(hidden){
    for(const scope of host.GatewayBitcoinSheet.fieldGroups){
      const model=state(scope),keys=host.GatewayBitcoinSheet.grids[scope];
      for(const k of model.shown)if(keys.includes(k))hidden.delete(track(scope,k));
      for(const k of model.hidden)if(k!==fixed(scope)&&(keys.includes(k)||k.startsWith('formula:')))hidden.add(track(scope,k));
    }
    return hidden;
  }
  function setField(hidden,scope,key,hide){
    if(key===fixed(scope))return;
    const model=state(scope);
    if(hide)hidden.add(track(scope,key));else hidden.delete(track(scope,key));
    if(hide){model.hidden.add(key);model.shown.delete(key);}
    else{
      model.hidden.delete(key);
      if(!key.startsWith('formula:'))model.shown.add(key);
    }
    save(scope);
  }
  function preset(hidden,defaults){
    const sheet=host.GatewayBitcoinSheet;
    if(defaults)hidden.clear();
    for(const scope of sheet.fieldGroups){
      const model=state(scope);
      if(defaults){model.hidden.clear();model.shown.clear();}
      else for(const key of sheet.grids[scope]){
        hidden.delete(track(scope,key));model.hidden.delete(key);model.shown.add(key);
      }
      save(scope);
    }
    if(defaults)for(const id of sheet.defaults())hidden.add(id);
  }
  function fields(scope,keys,hidden){
    const excluded=hidden===undefined?hydrate(host.GatewayBitcoinSheet.defaults()):new Set(hidden),first=fixed(scope);
    return order(scope,keys,[first]).filter(k=>k===first||!excluded.has(track(scope,k)));
  }
  function visible(scope,keys,locked=[]){
    const hidden=state(scope).hidden;
    return order(scope,keys,locked).filter(k=>locked.includes(k)||!hidden.has(k));
  }

  function attach({table,scope,keys,columns,locked=[],signal,hidden,changed,layout}){
    bound.get(table)?.abort();
    const row=table.tHead?.rows[0];
    if(!row||signal?.aborted)return;
    const doc=table.ownerDocument,wrap=table.parentElement;
    table.classList.add('tc-columns');
    const life=new AbortController(),local=signal?AbortSignal.any([life.signal,signal]):life.signal;
    const on=(el,type,fn,opts)=>el.addEventListener(type,fn,{...opts,signal:local});
    const entries=columns?null:keys.map((key,i)=>({key,th:row.cells[i],label:row.cells[i].textContent.trim()}));
    const fixed=new Set(locked),nodes=new WeakMap();
    const isHidden=k=>!fixed.has(k)&&(hidden?hidden.has(track(scope,k)):state(scope).hidden.has(k));
    let items,ordered,shown,drag,close,skipClick=false;
    function arrange(line,index){
      // Moving the cells themselves keeps expansion, edits, focus targets,
      // selection and formula evaluations attached to their original records.
      for(let i=0;i<ordered.length;i++){
        const cell=index.get(ordered[i]);
        if(cell!==line.cells[i])line.insertBefore(cell,line.cells[i]||null);
        cell.hidden=isHidden(ordered[i]);
      }
    }
    function syncRow(line){
      if(line.cells.length!==ordered.length||line.classList.contains('sheet-extra'))return;
      let map=columns?null:nodes.get(line);
      if(!map||map.size!==ordered.length||map.get(ordered[0])?.parentElement!==line){
        map=new Map();
        for(const td of line.cells)map.set(td.dataset.colKey??keys?.[td.cellIndex],td);
        if(map.size!==ordered.length||ordered.some(k=>!map.has(k)))return;
        if(!columns)nodes.set(line,map);
      }
      arrange(line,map);
    }
    function button(text,action){
      const b=doc.createElement('button');b.type='button';b.textContent=text;
      b.onclick=e=>{e.stopPropagation();action(e);};return b;
    }
    function sync(){
      if(local.aborted)return;
      const list=entries||columns();
      items=new Map(list.map(c=>[c.key,c]));
      ordered=order(scope,[...items.keys()],locked);
      shown=ordered.filter(k=>!isHidden(k));
      // A variable page may contain none of the user's preferred keys.
      // Always leave a way to restore the hidden columns.
      if(!shown.length&&ordered.length){
        state(scope).hidden.delete(ordered[0]);shown.push(ordered[0]);save(scope);
      }
      const headings=new Map();
      for(const {key,label,th} of list){
        th.dataset.colKey=key;
        th.toggleAttribute('data-col-fixed',fixed.has(key));
        headings.set(key,th);
        let action=th.querySelector('.tc-button');
        if(!action){
          action=doc.createElement('button');action.type='button';
          action.className='tc-button';
          action.setAttribute('aria-expanded','false');action.setAttribute('aria-haspopup','dialog');
          th.insertBefore(action,th.querySelector('.sheet-resize'));
        }
        let dismissing=false;
        action.onpointerdown=()=>{dismissing=action.getAttribute('aria-expanded')==='true';};
        action.onkeydown=()=>{dismissing=false;};
        action.onclick=e=>{e.stopPropagation();if(!dismissing)menu(key,action);dismissing=false;};
        action.setAttribute('aria-label','Column options for '+label);
        if(!fixed.has(key))action.setAttribute('aria-keyshortcuts','Alt+ArrowLeft Alt+ArrowRight');
        action.title=fixed.has(key)?'Column options':'Drag to move or open column options';
      }
      arrange(row,headings);
      for(const body of table.tBodies)for(const line of body.rows)syncRow(line);
      layout?.(ordered.map(k=>headings.get(k)));
    }
    const heading=k=>items.get(k)?.th;
    function focus(k){
      const b=heading(k)?.querySelector('.tc-button');
      if(!b)return;
      b.focus({preventScroll:true});
      requestAnimationFrame(()=>{if(doc.activeElement===b)b.scrollIntoView({block:'nearest',inline:'nearest'});});
    }
    function shift(k,target){
      if(!target||fixed.has(target))return;
      move(scope,[...items.keys()],k,target,locked);
      focus(k);
    }
    function toggle(k,hide){
      if(fixed.has(k)||hide&&shown.length<2)return;
      if(hidden){
        setField(hidden,scope,k,hide);
        changed?.();
      }else{
        const model=state(scope);
        if(hide)model.hidden.add(k);else model.hidden.delete(k);
        save(scope);
      }
      if(!hidden||!changed)refresh(scope);
      focus(hide?shown[0]:k);
    }
    function menu(key,trigger){
      if(!items.has(key))return;
      close?.();
      const pop=doc.createElement('div'),name=items.get(key).label;
      pop.className='tc-pop';pop.popover='auto';pop.setAttribute('role','dialog');
      pop.setAttribute('aria-label',name+' column');
      const heading=doc.createElement('strong');heading.textContent=name;pop.append(heading);
      const choice=(text,fn,disabled=false)=>{
        const option=button(text,()=>{close();fn();});
        option.disabled=disabled;pop.append(option);
      };
      const i=shown.indexOf(key);
      if(!fixed.has(key)){
        choice('Move left',()=>shift(key,shown[i-1]),!i||fixed.has(shown[i-1]));
        choice('Move right',()=>shift(key,shown[i+1]),i===shown.length-1);
        choice('Hide column',()=>toggle(key,true),shown.length<2);
      }
      choice('Reset column order',()=>{state(scope).order=[];save(scope);refresh(scope);focus(key);},!state(scope).order.length);
      const restore=ordered.filter(isHidden);
      if(restore.length){
        const title=doc.createElement('strong');title.textContent='Hidden columns';pop.append(title);
        for(const k of restore)choice('Show '+items.get(k).label,()=>toggle(k,false));
      }
      choice('Close',()=>focus(key));
      const dismiss=()=>{
        pop.remove();trigger.setAttribute('aria-expanded','false');
        if(close===dismiss)close=null;
        host.removeEventListener('resize',dismiss);
      };
      close=dismiss;host.addEventListener('resize',dismiss);
      pop.addEventListener('toggle',e=>{if(e.newState==='closed')dismiss();});
      trigger.setAttribute('aria-expanded','true');
      wrap.append(pop);pop.showPopover({source:trigger});
      const rect=trigger.getBoundingClientRect(),gap=6;
      pop.style.left=Math.max(gap,Math.min(host.innerWidth-gap-pop.offsetWidth,rect.right-pop.offsetWidth))+'px';
      pop.style.top=Math.max(gap,Math.min(host.innerHeight-gap-pop.offsetHeight,
        rect.bottom+gap+pop.offsetHeight<=host.innerHeight?rect.bottom+gap:rect.top-gap-pop.offsetHeight))+'px';
      pop.querySelector('button:enabled')?.focus({preventScroll:true});
    }
    function aim(e){
      const rect=row.getBoundingClientRect();
      const th=e.clientY>=rect.top-5&&e.clientY<=rect.bottom+5?
        doc.elementFromPoint(e.clientX,Math.min(rect.bottom-1,Math.max(rect.top+1,e.clientY)))?.closest('th'):null;
      const key=th?.dataset.colKey;
      const target=th?.parentElement===row&&!fixed.has(key)&&key!==drag.key?key:null;
      if(drag.target===target)return;
      heading(drag.target)?.removeAttribute('data-col-drop');
      drag.target=target;
      if(target)th.dataset.colDrop=shown.indexOf(target)<shown.indexOf(drag.key)?'left':'right';
    }
    // Keep a drag in its own horizontal scroller, even inside nested sheets.
    function autoScroll(){
      drag.frame=0;
      const e=drag.point,box=wrap.getBoundingClientRect(),bar=row.getBoundingClientRect();
      const start=box.left+(parseFloat(getComputedStyle(wrap).scrollPaddingInlineStart)||0);
      if(e.clientY<bar.top-5||e.clientY>bar.bottom+5||e.clientX<box.left||e.clientX>=box.right)return;
      const step=e.clientX<start+20?-12:e.clientX>box.right-20?12:0;
      if(!step)return;
      const old=wrap.scrollLeft;wrap.scrollLeft+=step;
      if(wrap.scrollLeft===old)return;
      aim(e);drag.frame=requestAnimationFrame(autoScroll);
    }
    function stop(commit=false){
      if(!drag)return;
      const {key,target,moved}=drag;
      if(drag.frame)cancelAnimationFrame(drag.frame);
      drag=null;
      heading(key)?.removeAttribute('data-col-drag');
      heading(target)?.removeAttribute('data-col-drop');
      if(moved){
        // Suppress the click synthesized at the end of a drag, without
        // disabling the next genuine sort, inspection or menu click.
        skipClick=true;setTimeout(()=>{skipClick=false;},0);
        if(commit&&target)shift(key,target);
      }
    }
    on(row,'pointerdown',e=>{
      const th=e.target.closest('th'),key=th?.dataset.colKey;
      if(!e.isPrimary||e.button!==0||!items.has(key)||fixed.has(key)||
          e.target.closest('.sheet-resize,.sheet-filter,input,select,textarea,a')||
          e.pointerType==='touch'&&!e.target.closest('.tc-button'))return;
      drag={key,id:e.pointerId,x:e.clientX,y:e.clientY};
      if(e.isTrusted)e.target.setPointerCapture(e.pointerId);
    });
    on(row,'pointermove',e=>{
      if(drag?.id!==e.pointerId)return;
      if(!drag.moved){
        if(Math.hypot(e.clientX-drag.x,e.clientY-drag.y)<6)return;
        close?.();drag.moved=true;heading(drag.key).dataset.colDrag='';
      }
      e.preventDefault();aim(e);drag.point=e;
      if(!drag.frame)drag.frame=requestAnimationFrame(autoScroll);
    });
    on(row,'pointerup',e=>{if(drag?.id===e.pointerId){if(drag.moved)aim(e);stop(true);}});
    for(const event of ['pointercancel','lostpointercapture'])on(row,event,e=>{if(drag?.id===e.pointerId)stop();});
    on(row,'click',e=>{if(skipClick){e.preventDefault();e.stopImmediatePropagation();}},{capture:true});
    on(row,'keydown',e=>{
      if(e.key==='Escape'&&drag){stop();return;}
      if(!e.altKey||!e.target.closest('.tc-button')||!['ArrowLeft','ArrowRight'].includes(e.key))return;
      e.preventDefault();e.stopPropagation();
      const k=e.target.closest('th').dataset.colKey;
      if(!fixed.has(k))shift(k,shown[shown.indexOf(k)+(e.key==='ArrowLeft'?-1:1)]);
    });
    bound.set(table,life);
    if(!listeners.has(scope))listeners.set(scope,new Set());
    listeners.get(scope).add(sync);
    local.addEventListener('abort',()=>{
      stop();close?.();listeners.get(scope).delete(sync);
      if(!listeners.get(scope).size)listeners.delete(scope);
      bound.delete(table);
    },{once:true});
    sync();
    return {sync,syncRow};
  }
  host.GatewayTableColumns={attach,hydrate,setField,preset,order,fields,visible,move,track};
})(window);
