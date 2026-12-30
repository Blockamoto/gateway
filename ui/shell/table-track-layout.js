'use strict';
// The profile owns category names and nesting. A browser owns its workbook,
// so column placement travels with that browser and never becomes a recipe.
(function(win){
  const preference='gateway.table.track-order.v1';
  const colorPreference='gateway.table.track-colors.v1';
  const validColor=value=>typeof value==='string'&&/^#[0-9a-f]{6}$/i.test(value);
  function readColors(){
    const colors=new Map();
    try{
      const entries=JSON.parse(win.localStorage.getItem(colorPreference));
      if(Array.isArray(entries))for(const entry of entries){
        if(Array.isArray(entry)&&typeof entry[0]==='string'&&validColor(entry[1]))
          colors.set(entry[0],entry[1].toUpperCase());
      }
    }catch{}
    return colors;
  }
  // A field keeps its colour across moves, visibility changes and reopens.
  // Reserve the green part of the hue wheel for the completion stripe.
  function automaticColor(id){
    if(id==='source.header')return '#8498B4';
    if(id==='source.block')return '#4C9FE7';
    let hash=2166136261;
    for(let i=0;i<id.length;i++)hash=Math.imul(hash^id.charCodeAt(i),16777619);
    const hue=((hash>>>0)/4294967296*280+166)%360,light=.54+((hash>>>16)%140)/1000;
    const component=n=>{
      const k=(n+hue/30)%12;
      const c=light-.64*(1-light)*Math.max(-1,Math.min(k-3,9-k,1));
      return Math.round(c*255).toString(16).padStart(2,'0');
    };
    return ('#'+component(0)+component(8)+component(4)).toUpperCase();
  }
  const category=id=>'category:'+id;
  const blockSource=id=>id==='source.header'||id==='source.block';
  const collate=(ids,order)=>{
    const rank=new Map(order.map((id,i)=>[id,i]));
    return ids.sort((a,b)=>(rank.get(a.id)??Infinity)-(rank.get(b.id)??Infinity));
  };
  function read(){
    let value;
    try{value=JSON.parse(win.localStorage.getItem(preference));}catch{}
    const result=new Map();
    if(!Array.isArray(value))return result;
    const seen=new Set();
    for(const entry of value){
      if(!Array.isArray(entry)||typeof entry[0]!=='string'||!Array.isArray(entry[1]))continue;
      const ordered=[];
      for(const id of entry[1])if(typeof id==='string'&&!seen.has(id)){
        seen.add(id);ordered.push(id);
      }
      result.set(entry[0],ordered);
    }
    // Older layouts did not include the previously pinned header row.
    // Include it in the saved order before the first move of another row.
    if(result.has('sources')&&!seen.has('source.header'))result.get('sources').unshift('source.header');
    return result;
  }
  function create({doc,host,node,button,titles,commitCategory,redraw,reveal,notice,onColor}){
    let order=read(),fields=new Map(),groups=new Map(),categories=new Map();
    let active=null,posting=false;
    const scroller=host.parentElement;
    const announcer=node('div','','tf-track-announcer');
    announcer.setAttribute('role','status');announcer.setAttribute('aria-live','polite');
    scroller.after(announcer);
    const say=message=>{announcer.textContent=message;};
    let overrides=readColors();
    const color=id=>overrides.get(id)||automaticColor(id);
    const colors=ids=>new Map(ids.map(id=>[id,color(id)]));
    const picker=node('dialog',null,'tf-color-editor'),colorTitle=node('h2');
    colorTitle.id='tf-color-title';picker.setAttribute('aria-labelledby',colorTitle.id);
    const palette=node('div',null,'tf-color-palette'),custom=node('label','Custom colour');
    const input=node('input'),sample=node('code');
    input.type='color';input.setAttribute('aria-label','Custom colour');
    custom.append(sample,input);
    function preview(value){
      input.value=value;
      sample.textContent=value.toUpperCase();
      for(const choice of palette.children)
        choice.setAttribute('aria-pressed',String(choice.dataset.color===sample.textContent));
    }
    input.oninput=()=>preview(input.value);
    for(const [name,value] of Object.entries({Blue:'#4C9FE7',Violet:'#A684EF',Rose:'#DD75A4',
      Coral:'#E37869',Amber:'#DBA141',Teal:'#36B5AD'})){
      const choice=button(null,'',()=>preview(value),name);
      choice.dataset.color=value;
      choice.style.setProperty('--tf-color',value);
      palette.append(choice);
    }
    let editing;
    function saveColor(value){
      if(!picker.open||value!==null&&!validColor(value))return;
      if(value===null)overrides.delete(editing);
      else overrides.set(editing,value.toUpperCase());
      try{win.localStorage.setItem(colorPreference,JSON.stringify([...overrides]));}
      catch{notice('Colour changes are temporary. Browser storage is unavailable.');}
      picker.close();onColor?.();
      say('Timeline colour '+(value===null?'reset to automatic.':'changed.'));
    }
    const colorActions=node('div',null,'tf-move-actions');
    colorActions.append(button(null,'Automatic',()=>saveColor(null),null,'tf-color-reset'),
      button(null,'Cancel',()=>picker.close()),button(null,'Apply',()=>saveColor(input.value),null,'tf-color-apply'));
    picker.append(colorTitle,palette,custom,colorActions);doc.body.append(picker);
    function swatch(id,name){
      const control=button(null,'',()=>{
        editing=id;colorTitle.textContent='Track colour · '+name;
        preview(color(id));picker.showModal();
      },'Change colour for '+name,'tf-track-color');
      control.setAttribute('aria-haspopup','dialog');
      return control;
    }
    function arrange(columns,nodes){
      if(active)endDrag();
      categories=new Map(nodes.map(n=>[category(n.id),n]));
      const assigned=new Map();
      for(const [target,ids] of order)if(categories.has(target)||target==='sources-after'){
        for(const id of ids)if(target!=='sources-after'||blockSource(id))assigned.set(id,target);
      }
      fields=new Map();groups=new Map();
      for(const f of columns){
        const group=assigned.get(f.id)||f.group;
        fields.set(f.id,{f,group});
        if(!groups.has(group))groups.set(group,[]);
        groups.get(group).push(f);
      }
      for(const [id,values] of groups)collate(values,order.get(id)||[]);
    }
    const title=id=>id==='sources-after'?'End of Blocks':id==='sources'?'Blocks':categories.get(id)?.name||titles[id];
    function commit(id,group,before=null,after=false){
      const source=fields.get(id),target=fields.get(before);
      if(!source||before===id||!(group===source.f.group||categories.has(group)||blockSource(id)&&group==='sources-after')||
        before&&target?.group!==group)return false;
      // The first move after a regroup writes the whole destination order.
      // Drop older placements for those visible siblings so the reader's
      // first-occurrence rule cannot put them back after a restart. Preserve
      // hidden fields and assignments to other categories.
      const siblings=groups.get(group)||[],placed=new Set(siblings.map(f=>f.id));
      placed.add(id);
      const updated=new Map();
      for(const [parent,ids] of order)
        updated.set(parent,ids.filter(item=>parent===group?item!==id:!placed.has(item)));
      const items=updated.get(group)||[];
      for(const item of siblings)if(item.id!==id&&!items.includes(item.id))items.push(item.id);
      // Returning home restores the default pair without relocating the other source.
      const at=before?items.indexOf(before)+(after?1:0):
        blockSource(id)&&group==='sources'?(id==='source.block'&&items[0]==='source.header'?1:0):items.length;
      items.splice(at,0,id);
      updated.set(group,items);order=updated;
      try{win.localStorage.setItem(preference,JSON.stringify([...order]));}
      catch{notice('Track placement is temporary. Browser storage is unavailable.');}
      const name=source.f.name;
      redraw(group);
      reveal(id);
      say('Moved '+name+' to '+title(group)+'.');
      return true;
    }
    const categoryParent=id=>categories.get(id)?.parent||'';
    const canNest=(id,parent)=>{
      for(let n=parent;n;n=categoryParent(category(n)))if(category(n)===id)return false;
      return true;
    };
    async function moveCategory(id,dest,position){
      if(posting||id===dest)return;
      const src=categories.get(id),target=categories.get(dest);
      if(!src)return;
      const parent=position==='inside'?target?.id||'':target?.parent||'';
      if(!canNest(id,parent))return;
      posting=true;
      try{
        await commitCategory(src.id,parent,position==='inside'?null:target.id,position==='after');
        if(parent)redraw(category(parent));
        reveal(id);say('Moved '+src.name+'.');
      }catch(e){notice(e.message||'Could not move the category. Reload the layout and try again.');}
      finally{posting=false;}
    }
    function moveStep(id,delta){
      if(categories.has(id)){
        const siblings=[...categories.keys()].filter(k=>categoryParent(k)===categoryParent(id));
        const to=siblings[siblings.indexOf(id)+delta];
        if(to)moveCategory(id,to,delta<0?'before':'after');
      }else{
        const group=fields.get(id)?.group,list=groups.get(group)||[];
        const to=list[list.findIndex(f=>f.id===id)+delta];
        if(to)commit(id,group,to.id,delta>0);
        else if(blockSource(id)){
          if(group==='sources'&&delta>0)commit(id,'sources-after');
          if(group==='sources-after'&&delta<0)commit(id,'sources',groups.get('sources')?.at(-1)?.id,true);
        }
      }
    }

    const dialog=node('dialog',null,'tf-track-move');
    const heading=node('h2'),caption=node('p'),choices=node('select');
    heading.id='tf-move-title';dialog.setAttribute('aria-labelledby',heading.id);
    const label=node('label','Move to');label.append(choices);
    const actions=node('div',null,'tf-move-actions');
    const close=button(null,'Cancel',()=>dialog.close());
    const apply=button(null,'Move',()=>{});
    const up=button(null,'Move up',()=>{}),down=button(null,'Move down',()=>{});
    actions.append(close,apply);dialog.append(heading,caption,label,up,down,actions);
    doc.body.append(dialog);
    function moveDialog(id){
      const src=fields.get(id),cat=categories.get(id);
      if(!src&&!cat)return;
      const current=cat?(cat.parent?category(cat.parent):''):src.group;
      const home=cat?'':src.f.group;
      heading.textContent='Move '+(cat?.name||src.f.name);
      caption.textContent=cat?'Reorder this category or choose a new parent.':
        blockSource(id)?'Moving this track changes its display order. Headers still sync first.':
        'Table field · '+titles[src.f.group]+' / '+src.f.name;
      choices.replaceChildren();
      function add(value,name){
        const opt=node('option',name);opt.value=value;choices.append(opt);
      }
      if(blockSource(id)){add(home,'Blocks · source tracks');add('sources-after','Blocks · after all fields');}
      else add(home,cat?'Top level':titles[home]+' · original group');
      for(const [target,n] of categories){
        if(cat&&!canNest(id,n.id))continue;
        let path=n.name;
        for(let parent=n.parent;parent;parent=categoryParent(category(parent)))
          path=(title(category(parent))||'')+' / '+path;
        add(target,path);
      }
      choices.value=current;
      const siblings=cat?[...categories.keys()].filter(k=>categoryParent(k)===categoryParent(id)):
        groups.get(current).map(f=>f.id);
      const at=siblings.indexOf(id);
      up.disabled=at<=0;down.disabled=at<0||at>=siblings.length-1;
      if(blockSource(id)){
        if(current==='sources')down.disabled=false;
        if(current==='sources-after')up.disabled=false;
      }
      up.onclick=()=>{dialog.close();moveStep(id,-1);};
      down.onclick=()=>{dialog.close();moveStep(id,1);};
      choices.onchange=()=>{apply.disabled=current===choices.value;};
      apply.disabled=true;
      apply.onclick=()=>{
        dialog.close();
        if(src)commit(id,choices.value);else moveCategory(id,choices.value,'inside');
      };
      dialog.showModal();choices.focus();
    }

    // Native HTML dragging strands touch users. Pointer capture keeps the grip
    // attached while the track viewport scrolls under it.
    function target(x,y){
      const row=doc.elementFromPoint(x,y)?.closest('.presentation-row');
      if(!row||!host.contains(row))return null;
      const {trackId:field,trackGroup:group}=row.dataset;
      const src=fields.get(active.id),box=row.getBoundingClientRect();
      const fraction=(y-box.top)/box.height;
      const position=fraction<.5?'before':'after';
      if(src){
        if(blockSource(active.id)&&group==='blocks')
          return {row,group:position==='before'?'sources':'sources-after',position};
        const to=field?fields.get(field)?.group:group;
        if(!to||field===active.id||to!==src.f.group&&!categories.has(to)&&!(blockSource(active.id)&&to==='sources-after'))return null;
        return {row,field,group:to,position:field?position:'inside'};
      }
      if(!categories.has(group)||group===active.id)return null;
      const nest=fraction>.25&&fraction<.75;
      if(!canNest(active.id,nest?categories.get(group).id:categoryParent(group)))return null;
      return {row,group,position:nest?'inside':position};
    }
    function updateTarget(drag){
      if(drag.over)delete drag.over.row.dataset.trackDrop;
      drag.over=target(drag.x,drag.y);
      if(drag.over)drag.over.row.dataset.trackDrop=drag.over.position;
      drag.float.dataset.allowed=String(!!drag.over);
      const {width,height}=drag.float.getBoundingClientRect();
      drag.float.style.left=Math.max(0,Math.min(win.innerWidth-width-2,drag.x+12))+'px';
      drag.float.style.top=Math.max(0,Math.min(win.innerHeight-height-2,drag.y-height-6))+'px';
    }
    function scroll(){
      const drag=active;
      if(!drag?.moving)return;
      drag.frame=0;
      const bounds=scroller.getBoundingClientRect(),speed=8;
      if(drag.x<bounds.left||drag.x>bounds.right)return;
      const before=scroller.scrollTop;
      if(drag.y<bounds.top+16)scroller.scrollTop-=speed;
      else if(drag.y>bounds.bottom-16)scroller.scrollTop+=speed;
      if(scroller.scrollTop!==before){updateTarget(drag);drag.frame=win.requestAnimationFrame(scroll);}
    }
    function endDrag(drop=false){
      const drag=active;
      if(!drag)return;
      active=null;
      drag.events.abort();
      win.cancelAnimationFrame(drag.frame);
      if(drag.handle.hasPointerCapture(drag.pointer))drag.handle.releasePointerCapture(drag.pointer);
      if(!drag.moving)return;
      drag.ignoreClick();
      drag.float.remove();
      delete host.dataset.dragging;
      delete drag.row.dataset.dragSource;
      if(drag.over)delete drag.over.row.dataset.trackDrop;
      if(drop&&drag.over){
        const {group,field,position}=drag.over;
        if(fields.has(drag.id))commit(drag.id,group,field,position==='after');
        else moveCategory(drag.id,group,position);
      }else if(drop)say('Drop on a category or the original Table section.');
    }
    function grip(id,name){
      let ignoreUntil=0;
      const handle=button(null,'',()=>{
        if(win.performance.now()>ignoreUntil)moveDialog(id);
      },'Move '+name,'tf-track-drag');
      handle.title='Drag '+name+' or click to move. Alt + Up or Down reorders within this section.';
      handle.addEventListener('keydown',e=>{
        if(!e.altKey||!['ArrowUp','ArrowDown'].includes(e.key))return;
        e.preventDefault();e.stopPropagation();
        moveStep(id,e.key==='ArrowUp'?-1:1);
      });
      handle.addEventListener('pointerdown',e=>{
        if(active||!e.isPrimary||e.button!==0)return;
        e.stopPropagation();
        const pointer=e.pointerId,row=handle.closest('.presentation-row');
        const drag=active={id,handle,row,pointer,moving:false,frame:0,
          events:new AbortController(),ignoreClick(){ignoreUntil=win.performance.now()+400;}};
        const opts={signal:drag.events.signal,capture:true};
        const move=event=>{
          if(event.pointerId!==pointer)return;
          drag.x=event.clientX;drag.y=event.clientY;
          if(!drag.moving){
            if(Math.hypot(drag.x-e.clientX,drag.y-e.clientY)<5)return;
            drag.moving=true;
            drag.float=node('div',name,'tf-track-floating');
            drag.float.setAttribute('aria-hidden','true');doc.body.append(drag.float);
            host.dataset.dragging='true';row.dataset.dragSource='true';
          }
          event.preventDefault();event.stopPropagation();
          updateTarget(drag);
          if(!drag.frame)drag.frame=win.requestAnimationFrame(scroll);
        };
        const exit=()=>endDrag();
        win.addEventListener('pointermove',move,opts);
        win.addEventListener('pointerup',event=>{
          if(event.pointerId!==pointer)return;
          if(drag.moving){move(event);event.preventDefault();}
          endDrag(true);
        },opts);
        win.addEventListener('pointercancel',event=>{if(event.pointerId===pointer)exit();},opts);
        // Capturing blur also catches focus moving from the previous control
        // to the grip itself. Only losing the entire window cancels a drag.
        win.addEventListener('blur',exit,{signal:drag.events.signal});
        handle.addEventListener('lostpointercapture',exit,opts);
        win.addEventListener('keydown',event=>{
          if(event.key==='Escape'){event.preventDefault();event.stopPropagation();exit();}
        },opts);
        try{handle.setPointerCapture(pointer);}catch{}
      });
      return handle;
    }
    win.addEventListener('storage',event=>{
      if(event.key===colorPreference||event.key===null){overrides=readColors();onColor?.();}
      if(event.key!==preference)return;
      order=read();redraw();
    });
    return {arrange,grip,colors,swatch,rows:group=>groups.get(group)||[]};
  }
  win.GatewayTableTrackLayout={create};
})(window);
