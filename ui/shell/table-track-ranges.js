'use strict';
// All pixel rounding is for display only. Navigation and verification use the
// original intervals, including any holes inside a single screen pixel.
(function(win){
  const cache=new WeakMap();
  const fmt=n=>n.toLocaleString('en-US');
  const firstBlock=n=>n===0?'Genesis (block 0)':win.GatewayExpressions.originText(n);
  const range=r=>r.from===r.to?fmt(r.from):fmt(r.from)+'–'+fmt(r.to);
  const describe=rs=>rs.slice(0,4).map(range).join(', ')+(rs.length>4?' and '+(rs.length-4)+' other ranges':'');
  const savedColor=dark=>dark?'#83cbbb':'#347b6a';
  const mixedColor=dark=>dark?'#dcb97c':'#896024';
  const archiveColor=dark=>dark?'#bda4ff':'#7853b2';
  // Shade verified intervals lightly so the selection and playhead remain
  // readable. Narrow intervals still get a solid edge at full-chain zoom.
  function band(ctx,x,y,width,h){
    if(h<6||width<3){ctx.fillRect(x,y,width,h);return;}
    const base=ctx.globalAlpha;
    ctx.globalAlpha=base*.36;ctx.fillRect(x,y,width,h);
    ctx.globalAlpha=base*.86;
    ctx.fillRect(x,y,width,Math.min(h,2));ctx.globalAlpha=base;
  }
  function paint(context,width,y,h,v,rs,full,mixed){
    const span=v.to-v.from+1;
    if(!rs.length||width<=0||span<1)return;
    const filtered=rs.filter(r=>r.to>=v.from&&r.from<=v.to);
    if(!filtered.length)return;
    // Intervals wider than a pixel have a solid inner run and two fractional
    // edges. Keep isolated blocks legible at full-chain scale.
    if(span<=width){
      context.fillStyle=full;
      for(const r of filtered){
        const left=(Math.max(v.from,r.from)-v.from)/span*width;
        const right=(Math.min(v.to,r.to)-v.from+1)/span*width;
        band(context,left,y,right-left,h);
      }
      return;
    }
    const bins=win.GatewayIndexTimeline.coverageBins(filtered,v,width);
    for(const bin of bins){
      const partial=bin.count!==bin.total;
      context.fillStyle=partial?mixed:full;
      if(partial&&h>=5){
        const extent=Math.max(2,bin.width);
        context.fillRect(Math.min(width-extent,bin.x),y,extent,h*.4);
        context.fillRect(Math.min(width-extent,bin.x),y+h*.6,extent,h*.4);
      }else band(context,bin.x,y,Math.max(1,bin.width),h);
    }
  }
  // Resolve the frontmost colour before drawing. Translucent layers painted
  // over one another would no longer match their individual field swatches.
  // Work in physical pixels, bounded by the canvas even at full-chain zoom.
  function paintLayers(ctx,width,h,dpr,view,layers,completed,dark){
    const span=view.to-view.from+1;
    if(span<1)return;
    const front=new Int32Array(width),solid=new Int32Array(width);
    function project(ranges,slot){
      for(const {from,to} of ranges){
        if(to<view.from)continue;
        if(from>view.to)break;
        const left=(Math.max(from,view.from)-view.from)*width/span;
        const right=(Math.min(to,view.to)-view.from+1)*width/span;
        const a=span<=width?Math.round(left):Math.ceil(left);
        const b=span<=width?Math.round(right):Math.floor(right);
        if(!slot){
          // Never bridge a subpixel hole in the completion stripe.
          if(b>a)ctx.fillRect(a/dpr,h-3,(b-a)/dpr,2);
          continue;
        }
        if(b>a){front.fill(slot,a,b);solid.fill(slot,a,b);}
        // A partly covered column gets a split band. Its centre shows the
        // nearest fully covered layer below, or a gap if there is none.
        if(span>width){
          if(left<a)front[a-1]=-slot;
          if(right>b)front[b]=-slot;
        }
      }
    }
    layers.forEach((layer,i)=>project(layer.ranges,i+1));
    const alpha=ctx.globalAlpha,y=1,size=Math.max(1,h-5);
    ctx.globalAlpha=alpha*.8;
    for(let x=0;x<width;){
      const slot=front[x],under=solid[x];
      let end=x+1;
      while(end<width&&front[end]===slot&&solid[end]===under)++end;
      const left=x/dpr,w=(end-x)/dpr;
      if(slot>0){
        ctx.fillStyle=layers[slot-1].color;
        ctx.fillRect(left,y,w,size);
      }else if(slot<0){
        const edge=Math.floor(size/3);
        ctx.fillStyle=layers[-slot-1].color;
        ctx.fillRect(left,y,w,edge);
        ctx.fillRect(left,y+size-edge,w,edge);
        if(under){
          ctx.fillStyle=layers[under-1].color;
          ctx.fillRect(left,y+edge,w,size-2*edge);
        }
      }
      x=end;
    }
    ctx.globalAlpha=alpha;
    ctx.fillStyle=dark?'#5ed694':'#157342';
    project(completed,0);
  }
  // Keep the configured start intact. Only the preview and the permission
  // estimate use the moving window, which includes its final block.
  function effective({from,to,keep}){
    return {from:keep&&Number.isSafeInteger(to)?Math.max(from,to-keep+1):from,to};
  }
  function requestWindow(marks,d,tip){
    if(d.running&&Number.isSafeInteger(d.running.from)&&Number.isSafeInteger(d.running.to))
      return effective(d.running);
    if(d.running)return null;
    // A history origin (including UTXO genesis) is only a prerequisite.
    // Ordinary fields can still preview an explicit local range before arming.
    if(!d.armed&&(d.historyFrom!=null||!d.local))return null;
    if(d.mixed||d.mixedKeep||!d.local&&d.mixedLive&&marks?.out!=null)return null;
    if(d.historyFrom!=null){
      if(!d.local&&marks?.valid===false)return null;
      const to=(d.local?d.local.to:marks?.out)??tip;
      return Number.isSafeInteger(to)&&d.historyFrom<=to?{from:d.historyFrom,to}:null;
    }
    if(d.local){
      const {from,to}=d.local,end=to??tip;
      return Number.isSafeInteger(end)&&from<=end?effective({from,to:end,keep:d.keep}):null;
    }
    if(marks?.valid===false||!d.keep&&(!marks?.valid||marks.in==null&&marks.out==null))return null;
    const from=marks?.in??0,to=d.live?tip:marks?.out??tip;
    return Number.isSafeInteger(to)&&from<=to?effective({from,to,keep:d.keep}):null;
  }
  function draw(canvas,d,{view,block,marks,healthy,tip}){
    const {width:w,height:h}=canvas.getBoundingClientRect();
    if(!w||!h)return;
    const dpr=Math.min(2,win.devicePixelRatio||1);
    const dark=['dark','observatory'].includes(canvas.ownerDocument.documentElement.dataset.theme);
    const requested=requestWindow(marks,d,tip),sub=block!=null;
    const key=[view.from,view.to,block?.kind,block?.height,healthy,dark,dpr,w,h,requested?.from,requested?.to,d.color,d.epoch].join('/');
    if(cache.get(canvas)===key)return;
    cache.set(canvas,key);
    const {normalizeRanges,subtractRanges}=win.GatewayIndexTimeline;
    const spans=normalizeRanges(d.coverage.map(r=>({from:r.start_height,to:r.end_height})));
    const unverified=subtractRanges(d.pending||[],spans);
    const readOnly=subtractRanges(d.readOnly||[],spans);
    const axis=sub?'containing-block':'blocks';
    canvas.width=Math.max(1,Math.round(w*dpr));canvas.height=Math.max(1,Math.round(h*dpr));
    const ctx=canvas.getContext('2d');
    if(!ctx)return;
    ctx.scale(dpr,dpr);ctx.globalAlpha=healthy?1:.45;
    canvas.dataset.kind=axis;
    canvas.dataset.axis=({block:'transactions',transaction:'outputs',output:'sats'})[block?.kind]||'blocks';
    canvas.dataset.parentKind=block?.kind||'chain';
    canvas.dataset.from=String(view.from);canvas.dataset.to=String(view.to);
    canvas.dataset.potential='[]';
    canvas.dataset.coverage=JSON.stringify(sub?[]:spans);
    canvas.dataset.saved=JSON.stringify(sub?[]:unverified);
    if(readOnly.length)canvas.dataset.readOnly=JSON.stringify(readOnly);
    else delete canvas.dataset.readOnly;
    const shown=sub?{from:block.height,to:block.height}:view;
    const layered=Array.isArray(d.layers);
    const description=[d.name];
    if(d.access)description.push(d.access);
    if(sub){
      const contains=r=>r.from<=block.height&&block.height<=r.to;
      const local=spans.some(contains);
      const earlier=readOnly.some(contains);
      const partial=d.partial?.some(contains);
      canvas.dataset.containingHeight=String(block.height);
      canvas.dataset.local=String(local);
      description.push('Containing block '+fmt(block.height));
      if(!layered)description.push(local?'verified':earlier?'available read-only':partial?'some fields only':
        unverified.some(contains)?'saved, needs recheck':'no verified range');
      if(!layered&&(local||earlier||partial||unverified.some(contains))){
        ctx.fillStyle=local?(d.color||savedColor(dark)):earlier?archiveColor(dark):partial?mixedColor(dark):dark?'#40615b':'#b7cbc6';
        band(ctx,0,0,w,h);
      }
    }else{
      delete canvas.dataset.containingHeight;delete canvas.dataset.local;
      const y=d.group?Math.floor(h*.28):0,size=h-y*2;
      if(unverified.length){
        const color=dark?'#4a626b':'#b8c9cd';
        paint(ctx,w,y,size,view,unverified,color,color);
        description.push('Saved, replay to verify '+describe(unverified));
      }
      if(!layered&&d.partial?.length){
        paint(ctx,w,y,size,view,d.partial,mixedColor(dark),mixedColor(dark));
        description.push('Some fields '+describe(d.partial));
      }
      if(readOnly.length){
        paint(ctx,w,y,size,view,readOnly,archiveColor(dark),archiveColor(dark));
        description.push('Read-only · earlier Gateway blocks '+describe(readOnly));
      }
      if(!layered&&spans.length){
        paint(ctx,w,y,size,view,spans,d.color||savedColor(dark),d.color||mixedColor(dark));
        description.push('Verified '+describe(spans));
      }else if(!layered&&!readOnly.length&&!unverified.length&&!d.partial?.length)description.push('No verified range');
    }
    if(layered){
      const completed=d.completed||[];
      canvas.dataset.completed=JSON.stringify(sub?[]:completed);
      const display=d.layers.flatMap(layer=>layer.readOnly?.length?
        [{ranges:layer.readOnly,color:archiveColor(dark)},layer]:[layer]);
      paintLayers(ctx,canvas.width,h,dpr,shown,display,completed,dark);
      if(display.length!==d.layers.length)description.push('Earlier archive · read-only');
      const visible=d.layers.filter(layer=>layer.ranges.some(r=>r.from<=shown.to&&r.to>=shown.from));
      if(visible.length){
        const names=visible.slice(-4).reverse().map(layer=>layer.name);
        description.push('Layers in view · '+names.join(', ')+(visible.length>4?' and '+(visible.length-4)+' more':''));
      }else description.push('No verified layers in view');
      if(d.layers.some(layer=>layer.armed)){
        description.push(sub?(completed.some(r=>r.from<=block.height&&r.to>=block.height)?
          'All armed tracks complete':'Armed tracks incomplete'):
          completed.length?'All armed tracks complete · '+describe(completed):'No range shared by all armed tracks');
      }
    }else delete canvas.dataset.completed;
    // Draw beneath range marks and leave the completion stripe continuous.
    win.GatewayIndexTimeline.positionDividers(ctx,view,canvas.dataset.axis,canvas.width,layered?h-4:h,dpr,dark);
    if(requested&&requested.to>=shown.from&&requested.from<=shown.to){
      const len=shown.to-shown.from+1;
      const x=(Math.max(requested.from,shown.from)-shown.from)/len*w;
      const end=(Math.min(requested.to,shown.to)-shown.from+1)/len*w;
      if(d.armed){ctx.fillStyle=dark?'#e8bb603b':'#b6751428';ctx.fillRect(x,0,Math.max(2,end-x),h);}
      ctx.strokeStyle=dark?'#f0c67f':'#86560e';ctx.setLineDash([4,2]);ctx.lineWidth=1;
      ctx.strokeRect(Math.min(w-2,x)+.5,.5,Math.max(1,end-x-1),Math.max(1,h-1));
      description.push((d.running?'Indexing ':d.historyFrom!=null?'Required history ':d.local?'Local range ':'Global range ')+range(requested));
      canvas.dataset.requested=JSON.stringify(requested);
    }else delete canvas.dataset.requested;
    if(d.mixed||d.mixedKeep)description.push('Different ranges · expand to see each field');
    if(d.status)description.push(d.status);
    if(!sub&&(spans.length||d.partial?.length))description.push('Shift-click to jump to a saved boundary');
    const label=description.join(' · ');
    canvas.setAttribute('aria-label',label);
    if(d.layers?.length)canvas.removeAttribute('title');
    else canvas.title=label;
  }
  function compact(canvas,ctx,w,h,dark,view,combined){
    const line=Math.max(2,Math.floor(h/8));
    paint(ctx,w,h-line,line,view,combined.partial,mixedColor(dark),mixedColor(dark));
    paint(ctx,w,h-line,line,view,combined.full,savedColor(dark),mixedColor(dark));
    canvas.setAttribute('aria-description','Timeline · '+combined.ids.length+' fields · '+
      (combined.full.length?'All fields '+describe(combined.full):'No range shared by all fields')+
      (combined.partial.length?' · Some fields '+describe(combined.partial):''));
  }
  // Overrides belong to the definition a user saw, never its current row
  // or category. Only bounds are remembered. No saved entry can arm a field.
  function editor({doc,node,button,layout,paint,tip,jobs}){
    const key='gateway.table.track-ranges.v1';
    const valid=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
    const identity=f=>f.key?f.id:f.id+'@'+f.fingerprint;
    const validChoice=p=>p&&valid(p.from)&&(p.to===null||valid(p.to)&&p.from<=p.to);
    const overrides=new Map();
    try{
      const saved=JSON.parse(win.localStorage.getItem(key));
      if(Array.isArray(saved))for(const entry of saved){
        if(!Array.isArray(entry)||typeof entry[0]!=='string'||!validChoice(entry[1]))continue;
        const {from,to}=entry[1];overrides.set(entry[0],{from,to});
      }
    }catch{}
    const ids=new Map(),history=new Map();
    const sync=fields=>{
      ids.clear();history.clear();
      for(const f of fields){
        ids.set(f.id,identity(f));
        const {historyFrom,historyLimit}=jobs.state(f.id);
        if(f.coin)history.set(f.id,{coin:true,historyFrom:0,historyLimit:2147483648});
        else if(historyFrom!=null)history.set(f.id,{historyFrom,historyLimit});
      }
    };
    function origin(keys){
      const first=history.get(keys[0])?.historyFrom;
      return keys.every(id=>history.get(id)?.historyFrom===first)?first:'mixed';
    }
    // A stored override controls Through only for a history field. Its
    // starting height comes from the compiled expression, even in a group.
    function local(id){
      const own=overrides.get(ids.get(id));
      return own&&history.has(id)?{from:history.get(id).historyFrom,to:own.to}:own;
    }
    const global=()=>{
      const marks=layout.markedRange();
      return {from:marks?.in??0,to:marks?.out??null};
    };
    const text=p=>fmt(p.from)+' – '+(p.to===null?'tip':fmt(p.to));
    function proposal(id,end,endHash,live=false){
      const own=local(id),marks=layout.markedRange()||{};
      // An explicit local Through remains a hard stop. Live follows beyond a
      // global Out. Keep the selected historical boundary for verification.
      const choice=own||global(),from=history.get(id)?.historyFrom??choice.from;
      const limit=choice.to,pastOut=!own&&live&&limit!==null;
      const to=pastOut?end:limit??end;
      return {id,from,to,cap:limit!==null&&!pastOut,
        ...(pastOut?{backfill:limit,backfill_hash:marks.out_hash||undefined}:{}),
        from_hash:!own&&from===marks.in&&marks.in_hash|| (from===end?endHash:undefined),
        to_hash:!own&&to===marks.out&&marks.out_hash|| (to===end?endHash:undefined)};
    }
    function common(keys){
      const first=local(keys[0]);
      for(const id of keys.slice(1)){
        const item=local(id);
        if(first?.from!==item?.from||first?.to!==item?.to)return 'mixed';
      }
      return first;
    }
    function updateButton(track){
      const own=common(track.controlIds),start=origin(track.controlIds);
      const kind=own==='mixed'||start==='mixed'?'mixed':String(!!own);
      const description=kind==='mixed'?'Different field ranges':start!=null?
        'History from '+firstBlock(start)+' · '+(own?'Local':'Global')+' end · '+text({from:start,to:(own||global()).to}):
        own?'Local range '+text(own):'Global range '+text(global());
      const title='Range for '+track.label+' · '+description;
      const ctl=track.range;
      if(ctl.dataset.local!==kind)ctl.dataset.local=kind;
      if(ctl.title!==title){ctl.title=title;ctl.setAttribute('aria-label',title);}
    }
    const popup=node('dialog',null,'tf-range-editor');
    const form=node('form'),heading=node('h2'),section=node('p');
    heading.id='tf-range-title';popup.setAttribute('aria-labelledby',heading.id);
    const bounds=node('div',null,'tf-track-bounds'),inputs={};
    const hint=node('p'),explain=node('p');
    hint.setAttribute('role','status');
    for(const [k,name] of [['from','From block'],['to','Through block']]){
      const label=node('label',name),input=inputs[k]=node('input');
      input.id='tf-track-'+k;input.type='number';input.step='1';input.min='0';input.inputMode='numeric';
      input.autocomplete='off';input.required=k==='from';input.addEventListener('input',validate);
      label.append(input);bounds.append(label);
    }
    const presets=node('div',null,'tf-range-presets');
    const all=button(null,'Full chain',()=>populate({from:0,to:null}));
    const visible=button(null,'Visible range',()=>populate(layout.visibleBlocks()));
    const reset=button(null,'Use global',()=>commit(null),null,'tf-range-reset');
    presets.append(all,visible,reset);
    const actions=node('div',null,'tf-move-actions');
    const cancel=button(null,'Cancel',()=>popup.close());
    const apply=button(null,'Apply range',null,null,'tf-range-apply');
    apply.type='submit';
    actions.append(cancel,apply);
    form.append(heading,section,bounds,presets,hint,explain,actions);
    popup.append(form);doc.body.append(popup);
    let editing=null,start=null;
    function populate(range){
      inputs.from.value=String(start??range.from);inputs.to.value=range.to??'';validate();
    }
    function value(){
      return {from:inputs.from.valueAsNumber,to:inputs.to.value===''?null:inputs.to.valueAsNumber};
    }
    function validate(){
      if(!popup.open)return false;
      const p=value(),last=tip(),end=p.to??last;
      const stateOnly=editing?.length>0&&editing.every(([id])=>history.get(id)?.coin);
      const issue=editing?.map(([id])=>history.get(id)).filter(Boolean)
        .map(row=>win.GatewayTableTrackJobs.historyIssue(row,{from:start==null?row.historyFrom:p.from,to:end})).find(Boolean);
      const error=!valid(last)?'Waiting for the current chain tip.':
        valid(end)&&issue?issue:
        !validChoice(p)||inputs.to.validity.badInput?'Choose whole block heights with From at or before Through.':
        end>last||p.from>last?'The latest available block is '+fmt(last)+'.':
        !stateOnly&&end-p.from>=1048576?'Choose up to 1,048,576 consecutive blocks.':'';
      const n=end-p.from+1;
      hint.textContent=error||fmt(n)+' block'+(n===1?'':'s')+' · '+text(p);
      hint.dataset.error=String(!!error);apply.disabled=!!error;
      explain.textContent=stateOnly?'Leave Through blank to follow new blocks with Live on. A fixed end stops the set at that block.':
        start!=null?'A blank end uses the current tip for one run. '+win.GatewayTableTrackJobs.historyLiveIssue:
        p.to===null?
        'A blank end uses the current tip. Only fields with Live on will follow new blocks.':
        editing?'A local Through stops this field there, even with Live on. Clear it to follow the tip.':
        'Live fields continue past Global Out to the tip. Fields with a local range keep their own end.';
      return !error;
    }
    function show(keys,label){
      if(popup.open)return;
      editing=keys?keys.map(id=>[id,ids.get(id)]):null;
      const selection=keys&&common(keys),shared=global();
      const first=keys&&origin(keys);
      start=valid(first)?first:null;
      inputs.from.readOnly=start!=null;
      all.textContent=start!=null?'Through tip':'Full chain';
      visible.textContent=start!=null?'Visible end':'Visible range';
      heading.textContent=keys?'Range · '+label:'Global range';
      section.textContent=!keys?'Applies to fields that use the global range. Local ranges stay in place.':
        (keys.length>1?'Applies to '+fmt(keys.length)+' visible fields. ':'')+
        (start!=null?'Continuous history must start at '+firstBlock(start)+'. ':
          first==='mixed'?'History fields keep their required first blocks. ':'')+
        (selection==='mixed'?'These fields have different settings. ':selection?'This range overrides the global setting. ':'')+
        'Global range · '+text(shared);
      reset.textContent=keys?'Use global':'Clear marks';
      inputs.to.placeholder=valid(tip())?'Tip · '+fmt(tip()):'Tip';
      popup.showModal();
      populate(selection&&selection!=='mixed'?selection:shared);
      const input=start!=null?inputs.to:inputs.from;
      input.focus();input.select();
    }
    function commit(choice){
      if(editing){
        if(editing.some(([id,token])=>!token||token!==ids.get(id))){
          hint.textContent='A field changed. Reopen this range.';hint.dataset.error='true';return;
        }
        for(const [id,token] of editing){
          if(choice)overrides.set(token,{from:history.get(id)?.historyFrom??choice.from,to:choice.to});
          else overrides.delete(token);
        }
        try{win.localStorage.setItem(key,JSON.stringify([...overrides]));}
        catch{layout.notice('Local ranges will last only until this tab closes.');}
      }else if(!layout.setGlobal(choice?.from??null,choice?.to??null)){
        hint.textContent='The shared marks could not be updated.';hint.dataset.error='true';return;
      }
      popup.close();paint();
    }
    form.onsubmit=event=>{event.preventDefault();if(validate())commit(value());};
    const glyph='M6 4H3v16h3m12 0h3V4h-3M7 12h10';
    function make(track){
      const control=button(null,null,()=>show(track.controlIds,track.label),'Range','tf-range');
      control.setAttribute('aria-haspopup','dialog');
      control.append(layout.icon([glyph],glyph));track.range=control;
      return control;
    }
    const sharedControl=button('global-range','Global',()=>show(null),'Set global range','tf-global-range');
    sharedControl.setAttribute('aria-haspopup','dialog');
    sharedControl.prepend(layout.icon([glyph],glyph));
    function update(){
      const marks=layout.markedRange();
      const marked=marks?.in!=null||marks?.out!=null;
      sharedControl.dataset.marked=String(marked);
      sharedControl.title='Global range · '+text(global());
      sharedControl.setAttribute('aria-label','Set global range · '+text(global()));
      validate();
    }
    doc.addEventListener('gateway:timeline-range-changed',()=>{update();paint();});
    return {sync,token:id=>ids.get(id),local,common,origin,proposal,make,updateButton,update,sharedControl};
  }
  win.GatewayTableTrackRanges={draw,compact,editor,effective,firstBlock};
})(window);
