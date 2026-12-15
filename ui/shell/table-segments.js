'use strict';
// The browser advances one bounded local chunk at a time. There is no
// background worker to outlive this panel or initiate a block download.
(function(host){
  const path='/api/v1/table/segments';
  const groups={header:'Headers',block:'Raw blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',
    value_sats:'Amounts',script_pubkey:'Locking scripts',script_sig:'Input scripts',witnesses:'Witness items',operations:'Instructions'};
  const parents={inputs:'transactions',outputs:'transactions',value_sats:'outputs',script_pubkey:'outputs',
    script_sig:'inputs',witnesses:'inputs'};
  const scripts=['script_sig','script_pubkey','witnesses'];
  const hash=h=>typeof h==='string'&&/^[a-f0-9]{64}$/.test(h);
  const valid=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const read=raw=>/^(0|[1-9]\d{0,9})$/.test(raw.trim())?Number(raw):NaN;
  const format=n=>n.toLocaleString('en-US');
  const range=(a,b)=>a>b?'None':a===b?format(a):format(a)+'–'+format(b);
  const name=row=>row.fields.length===1?'Headers':row.fields.length===Object.keys(groups).length?'All fields':row.fields.length+' field groups';
  const labels={ready:'Complete',active:'In progress',resume:'Needs recheck',blocked:'Missing block',stale:'Chain changed',unavailable:'Verification unavailable',damaged:'Damaged'};
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const readable=r=>hash(r?.revision);
  function validate(row){
    const bad='Invalid long run response. Refresh before continuing.';
    check(row&&hash(row.id)&&Object.hasOwn(labels,row.state),bad);
    if(row.state==='damaged'&&!readable(row))return row;
    const {from,to,through,next,verified_through,segments,checked_segments,fields,bytes}=row;
    check(readable(row)&&hash(row.from_hash)&&hash(row.to_hash)&&valid(from)&&valid(to)&&to>=from&&to-from<1048576&&
      Number.isSafeInteger(through)&&through>=from-1&&through<=to&&next===through+1&&
      Number.isSafeInteger(verified_through)&&verified_through>=from-1&&verified_through<=through&&
      valid(segments)&&valid(checked_segments)&&checked_segments<=segments&&
      Number.isSafeInteger(bytes)&&bytes>=0&&Array.isArray(fields)&&fields.includes('header')&&
      fields.every(k=>Object.hasOwn(groups,k)&&(!parents[k]||fields.includes(parents[k])))&&
      (!fields.includes('operations')||scripts.some(k=>fields.includes(k)))&&
      (row.state!=='unavailable'||verified_through===from-1&&checked_segments===0)&&
      (row.state!=='ready'||verified_through===to&&segments===checked_segments),bad);
    return row;
  }
  function mount({node,button,id,doc,panel,tabs,message,show,change,markedRange,fields,lock,indexTabs}){
    const win=doc.defaultView,channel=win.BroadcastChannel?new win.BroadcastChannel('gateway.table.segments.v1'):null;
    const tab=button('segment-tab','Long runs',()=>show());
    const page=id(node('section',null,'tf-index-page tf-segments'),'segment-page');
    page.hidden=true;tabs.append(tab);panel.append(page);
    let rows=new Map(),selected='',reader=null,busy=false,writing=false,paused=false,reload=false;
    let anchors=null,initialized=false,active=false,issue='',external=false;
    const current=()=>rows.get(selected);
    const note=(text='')=>node('p',text,'tf-description');
    const top=node('div',null,'tf-segment-switch');
    const picker=id(node('select'),'segment-picker','Saved long runs');
    const refreshButton=button('segment-refresh','Refresh',()=>refresh());
    const addButton=button('segment-new','New run',()=>select(''));
    top.append(picker,refreshButton,addButton);
    const form=node('form',null,'tf-index-page tf-segment-form');
    const heading=node('div',null,'tf-index-head');
    const source=button('segment-source','Use Bitcoin data fields',()=>choose(fields()));
    const headers=button('segment-header-only','Headers only',()=>choose(['header']));
    const all=button('segment-all','All fields',()=>choose(Object.keys(groups)));
    heading.append(node('strong','Keep locally'),source,headers,all);
    const choices=node('fieldset',null,'tf-source-choices');
    choices.setAttribute('aria-label','Fields for this long run');
    const boxes={};
    for(const [key,label] of Object.entries(groups)){
      const box=id(node('input'),'segment-'+key);box.type='checkbox';boxes[key]=box;
      const item=node('label');item.append(box,node('span',label));choices.append(item);
      box.onchange=()=>{setField(key,box.checked);edit();};
    }
    const limits=node('div',null,'tf-index-form');
    const input=(key,label,initial)=>{
      const wrapper=node('label',null,'tf-index-bound');
      const el=id(node('input'),'segment-'+key,label);
      el.type='text';el.inputMode='numeric';el.maxLength=10;el.autocomplete='off';el.value=initial;
      el.oninput=()=>{anchors=null;edit();};
      wrapper.append(node('span',label),el);limits.append(wrapper);return el;
    };
    const from=input('from','From block','0'),to=input('to','Through block','1');
    const marks=button('segment-marks','Use Timeline range',()=>{
      const m=markedRange?.();
      if(!m?.valid||!allowed(m.in,m.out))return notify('Choose a Timeline range of up to 1,048,576 blocks.',true);
      from.value=String(m.in);to.value=String(m.out);anchors=m;edit();
    });
    limits.append(marks);
    const hint=note();
    form.append(heading,choices,limits,hint);
    form.onsubmit=e=>{e.preventDefault();};
    const summary=node('section',null,'tf-index-page tf-segment-summary');
    const headingLine=node('div',null,'tf-index-head');
    const title=id(node('strong'),'segment-title');
    const copy=button('segment-copy','Copy selection',()=>{const row=current();if(!readable(row))return;
      select('');anchors=null;from.value=String(row.from);to.value=String(row.to);choose(row.fields);from.focus();});
    headingLine.append(title,copy);
    const meter=node('div',null,'tf-index-meter');
    const progress=id(node('progress'),'segment-progress','Checked heights');
    const amount=node('span');meter.append(progress,amount);
    const coverage=id(node('div',null,'tf-segment-coverage'),'segment-coverage');
    const stats=note(),description=note();
    summary.append(headingLine,meter,coverage,stats,description);
    const feedback=id(node('div',null,'tf-status'),'segment-status');feedback.setAttribute('role','status');
    const notify=(msg='',bad=false)=>message(msg,bad,feedback);
    const actions=node('div',null,'tf-index-summary tf-segment-actions');
    const mode=node('span');
    const once=button('segment-step','One chunk',()=>run(false));
    const start=button('segment-start','Start run',()=>run(true),null,'tf-primary');
    let building=null;
    const pause=button('segment-pause','Pause after chunk',()=>{paused=true;building?.abort();paint();});
    actions.append(mode,once,start,pause);
    const foot=note('Uses local data only. Each chunk holds up to 512 blocks or 64 MiB. Your single saved range stays separate.');
    page.append(top,form,summary,feedback,actions,foot);

    const selectedFields=()=>Object.keys(boxes).filter(k=>boxes[k].checked);
    function setField(key,on){
      if(!Object.hasOwn(groups,key))return;
      boxes[key].checked=on;
      if(on&&parents[key])setField(parents[key],true);
      if(!on)for(const [child,parent] of Object.entries(parents))if(parent===key)setField(child,false);
    }
    function choose(list){
      for(const box of Object.values(boxes))box.checked=false;
      boxes.header.checked=true;
      for(const key of list||[])setField(key,true);
      edit();
    }
    function allowed(a,b){return valid(a)&&valid(b)&&b>=a&&b-a<1048576;}
    function edit(){notify();paint();}
    function options(){
      const opt=(key,text)=>{const item=node('option',text);item.value=key;picker.append(item);};
      picker.replaceChildren();opt('','New long run');
      for(const r of rows.values()){
        const tag=readable(r)?range(r.from,r.to)+' · '+name(r)+' · '+labels[r.state]:'Damaged run';
        opt(r.id,tag+' · '+r.id.slice(0,6));
      }
      picker.value=selected;
    }
    function paint(){
      const row=current(),saved=!!row,locked=busy||writing;
      page.dataset.state=issue?'error':row?.state||'new';
      page.dataset.running=String(busy);
      picker.disabled=refreshButton.disabled=locked||!!reader;
      addButton.hidden=!saved;addButton.disabled=locked;
      form.hidden=saved;summary.hidden=!saved;
      const scriptsEnabled=scripts.some(k=>boxes[k].checked);
      boxes.header.disabled=true;
      boxes.operations.disabled=!scriptsEnabled;
      if(!scriptsEnabled)boxes.operations.checked=false;
      for(const el of [choices,from,to,marks,source,headers,all,copy])el.disabled=locked;
      const a=read(from.value),b=read(to.value),good=allowed(a,b);
      hint.textContent=good?format(b-a+1)+' blocks · '+(selectedFields().length===1?
        'Only local headers are needed.':'Pauses at the first missing block.'):'Enter an ordered range of 1 to 1,048,576 blocks.';
      if(saved){
        title.textContent=readable(row)?range(row.from,row.to)+' · '+labels[row.state]:'Damaged run';
        meter.hidden=coverage.hidden=copy.hidden=stats.hidden=!readable(row);
        description.textContent=readable(row)?row.fields.map(k=>groups[k]).join(' · '):'';
        if(readable(row)){
          const checked=row.verified_through-row.from+1,total=row.to-row.from+1;
          progress.max=total;progress.value=checked;
          amount.textContent=format(checked)+' / '+format(total)+' checked';
          coverage.replaceChildren();
          for(const [k,v] of [['Saved',range(row.from,row.through)],['Checked',range(row.from,row.verified_through)],
            ['Remaining',range(row.next,row.to)]]){
            const cell=node('div');cell.append(node('span',k),node('strong',v));coverage.append(cell);
          }
          stats.textContent=format(row.segments)+(row.segments===1?' chunk':' chunks')+' · '+format(row.bytes)+' bytes';
        }
      }
      const stop=!readable(row)&&saved||['ready','stale','unavailable'].includes(row?.state);
      once.hidden=start.hidden=busy||stop;
      once.disabled=start.disabled=locked||!!reader||!!issue||(!saved&&!good);
      pause.hidden=!busy;pause.disabled=paused&&!building;pause.textContent=building?'Stop index build':paused?'Pausing…':'Pause after chunk';
      const recheck=row?.state==='resume'||row?.state==='damaged';
      start.textContent=!saved?'Start run':recheck?'Recheck and continue':row.state==='blocked'?'Retry':'Continue';
      once.textContent=recheck?'Check one chunk':'One chunk';
      mode.textContent=busy?(paused?'Finishing current chunk…':recheck?'Checking saved data…':'Saving locally…'):
        row?.state==='blocked'?'Stopped at '+format(row.next):row?.state==='resume'?format(row.checked_segments)+' of '+format(row.segments)+' chunks checked':
        saved&&row.state==='active'?'Next block '+format(row.next):'';
      actions.hidden=!busy&&stop;
    }
    function describe(){
      const row=current();
      notify(issue||row?.message||'',!!issue||['damaged','stale','blocked','unavailable'].includes(row?.state));
    }
    function select(key){
      if(busy||writing)return;
      selected=key||'';options();paint();describe();
      if(key&&!rows.has(key)&&!reader)refresh();
    }
    picker.onchange=()=>select(picker.value);
    async function request(body,signal){
      const options={credentials:'same-origin',cache:'no-store',
        signal:signal?AbortSignal.any([signal,AbortSignal.timeout(95000)]):AbortSignal.timeout(95000)};
      if(body)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const response=await win.fetch(path,options),data=await response.json();
      check(response.ok,data?.error||'Unable to open the saved run.');
      return data;
    }
    async function refresh(){
      if(busy||writing){reload=true;return;}
      reader?.abort();
      const ctl=reader=new AbortController();
      paint();
      try{
        const data=await request(null,ctl.signal);
        if(ctl!==reader)return;
        check(Array.isArray(data.runs),'Invalid long run list.');
        const list=new Map();
        for(const row of data.runs){validate(row);check(!list.has(row.id),'Duplicate saved range.');list.set(row.id,row);}
        rows=list;issue='';
        if(selected&&!rows.has(selected)){selected='';notify('This saved range is no longer available.',true);}
        else describe();
      }catch(e){
        if(ctl!==reader)return;
        rows.clear();issue=e.message;describe();
      }finally{
        if(ctl===reader){reader=null;options();paint();change();}
      }
    }
    async function post(data){
      writing=true;lock(true);
      try{return validate(await request(data));}
      finally{writing=false;lock(false);}
    }
    function apply(row){
      rows.set(row.id,row);selected=row.id;options();paint();describe();
      change();channel?.postMessage('updated');
    }
    async function run(continuous){
      if(!active||writing||busy||reader||issue||start.disabled)return;
      busy=true;paused=false;external=false;reload=false;
      paint();notify();
      const afterSave=indexTabs?.onSave();
      let row=current(),advanced=false;
      try{
        if(!row){
          const data={action:'create',from:read(from.value),to:read(to.value),fields:selectedFields()};
          if(anchors?.in_hash)data.from_hash=anchors.in_hash;
          if(anchors?.out_hash)data.to_hash=anchors.out_hash;
          row=await post(data);
          check(row.from===data.from&&row.to===data.to&&row.fields.join()===data.fields.join(),'Saved selection changed.');
          apply(row);
          if(row.segments||row.state!=='active')return;
        }
        while(!paused&&active&&panel.open&&!doc.hidden&&readable(row)&&!['ready','stale','unavailable'].includes(row.state)){
          const action=['resume','damaged'].includes(row.state)?'resume':'advance';
          const next=await post({action,id:row.id,previous:row.revision});
          check(next.id===row.id&&next.from===row.from&&next.to===row.to,'The selected range changed.');
          const moved=action==='resume'?next.checked_segments===row.checked_segments+1:
            next.segments===row.segments+1&&next.through>row.through;
          if(action==='advance'&&moved)advanced=true;
          row=next;apply(row);
          if(!moved||!continuous||!['resume','active'].includes(row.state))break;
          // Give Pause and tab changes a chance to run at the commit boundary.
          await new Promise(resolve=>win.setTimeout(resolve,50));
        }
        // Build once per committed prefix, not from scratch on every chunk.
        if(advanced&&afterSave&&['active','blocked','ready'].includes(row.state)){
          building=new AbortController();lock(true);paint();
          try{
            const indexIssue=await afterSave('segments',row,building.signal,notify);
            if(indexIssue){notify(indexIssue,true);return;}
            describe();
          }finally{building=null;lock(false);}
        }
        if((paused||doc.hidden)&&row?.state==='active')notify('Paused. Continue from block '+format(row.next)+'.');
      }catch(e){
        issue=e.message||'Run interrupted. Refresh to check the last saved chunk.';
        notify(issue,true);rows.clear();options();change();
      }finally{
        busy=false;paused=false;paint();
        if(reload||external){reload=external=false;refresh();}
      }
    }
    function suspend(){
      active=false;paused=true;building?.abort();
      reader?.abort();reader=null;
    }
    if(channel)channel.onmessage=()=>{if(busy){paused=external=true;}else refresh();};
    doc.addEventListener('visibilitychange',()=>{if(doc.hidden&&busy){paused=true;paint();}});
    options();choose(['header']);
    return {
      show(value){
        active=!!value;page.hidden=!active;tab.setAttribute('aria-pressed',String(active));
        if(!active){if(busy)paused=true;return;}
        if(!initialized){initialized=true;choose(fields?.()||['header']);}
        refresh();
      },
      refresh,suspend,select,getCurrent:()=>current(),catalogue:()=>[...rows.values()],locked:()=>writing,
      tracks:()=>[...rows.values()].filter(readable).map(r=>({id:r.id,name:name(r),fields:r.fields,
        from:r.from,to:r.to,verified_through:r.verified_through,state:r.state}))
    };
  }
  host.GatewayTableSegments={mount,validate};
})(typeof window==='undefined'?globalThis:window);
