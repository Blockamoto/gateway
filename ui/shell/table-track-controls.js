'use strict';
// The transport reviews a draft local to this tab. Only a confirmed Start
// passes the exact selected fields and original block anchors to the writer.
(function(win){
  const number=n=>n.toLocaleString('en-US');
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const running=s=>s.busy||s.following;
  const active=(state,key)=>key==='arm'?state.armed:state.live;
  function create({doc,button,node,jobs,layout,titles,columns,paint}){
    let tip,tipHash,redrawing=false,revision,reviewTip,reviewHash,inspect=false;
    const ranges=win.GatewayTableTrackRanges.editor({doc,node,button,layout,paint,tip:()=>tip});
    const box=node('dialog',null,'tf-track-confirm');
    const heading=node('h2','Index fields');
    heading.id='tf-track-title';box.setAttribute('aria-labelledby',heading.id);
    const list=node('ul',null,'tf-review-fields');
    const form=node('form'),hint=node('p'),description=node('p');
    hint.setAttribute('role','status');
    const detailed=node('details'),requirements=node('p');
    detailed.append(node('summary','Data required'),requirements);
    const network=node('div',null,'tf-peer-review'),peerLabel=node('label');
    const usePeers=node('input'),peerNote=node('p'),storage=node('p',null,'tf-raw-warning');
    usePeers.type='checkbox';usePeers.id='tf-track-peers';
    peerLabel.append(usePeers,node('span','Use Bitcoin peers for missing blocks'));
    network.append(peerLabel,peerNote);
    const rows=new Map();
    let opening=false;
    async function checkPeers(){
      try{
        const answer=await win.fetch('/api/v1/network',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.timeout(2500)});
        if(!answer.ok)return null;
        const data=await answer.json();
        return {enabled:data.enabled===true,count:Number.isSafeInteger(data.connected)?data.connected:0};
      }catch{return null;}
    }
    function peerOptions(info,requiresBody,needsRaw){
      network.hidden=inspect||!requiresBody;
      storage.hidden=inspect||!needsRaw;
      storage.textContent=needsRaw?'These fields require saving complete block bytes on this device.':'';
      usePeers.checked=false;
      if(network.hidden)return;
      const following=enabled().some(f=>jobs.state(f.id).live&&!rows.get(f.id).proposal.cap);
      const sizes=[...rows.values()].filter(r=>r.body).map(r=>r.proposal);
      const total=win.GatewayIndexTimeline.normalizeRanges(sizes).reduce((n,p)=>n+p.to-p.from+1,0);
      usePeers.disabled=!info?.enabled;
      if(usePeers.disabled){
        peerNote.textContent=info?'Peers are disabled. A missing block pauses that field.':
          'Could not check the connection. Only local data will be used.';
        return;
      }
      // For larger runs the user must explicitly select network downloads.
      // Never change the checkbox asynchronously while a review is open.
      usePeers.checked=info.count>0&&total>0&&total<=32;
      const describe=()=>{
        const link=info.count?number(info.count)+(info.count===1?' peer connected. ':' peers connected. '):'No peers connected yet. ';
        peerNote.textContent=link+(usePeers.checked?
          'Gateway checks local data first, then requests missing blocks'+(following?' during catch-up and Live.':'.')+
            (total>32?' The selected ranges cover '+number(total)+' blocks. Downloads may be large.':''):
          'A missing local block pauses that field.'+(total>32?' This selection covers '+number(total)+' blocks.':''));
      };
      describe();usePeers.onchange=describe;
    }
    const actions=node('div',null,'tf-move-actions');
    const dismiss=button(null,'Cancel',()=>box.close());
    const confirm=button(null,'Start',null,null,'tf-confirm-start');
    confirm.type='submit';
    const stop=button(null,'Stop indexing',()=>jobs.stop(),null,'tf-review-stop');
    actions.append(dismiss,stop,confirm);
    form.append(heading,description,list,network,storage,detailed,hint,actions);
    box.append(form);doc.body.append(box);
    const enabled=()=>columns().filter(f=>jobs.state(f.id).armed);
    const selected=()=>enabled().map(f=>ranges.proposal(f.id,reviewTip,reviewHash));
    const signature=()=>JSON.stringify(enabled().map(f=>[f.id,f.fingerprint,jobs.state(f.id).live,
      ranges.local(f.id),ranges.proposal(f.id,reviewTip,reviewHash)]));
    function stats(){
      const s=jobs.status();
      const previous=s.state==='ready'&&(!s.armed||!s.total||s.completed!==s.total||enabled().some(f=>{
        const previous=jobs.state(f.id),next=ranges.proposal(f.id,tip,tipHash);
        return previous.state!=='ready'||next.from!==previous.from||next.to!==previous.to||next.cap!==previous.cap;
      }));
      const text=!previous&&(running(s)||['blocked','error','stopped','ready'].includes(s.state))?s.message:'';
      const choices=s.armed?number(s.armed)+' armed'+(s.live?' · '+number(s.live)+' Live':''):'';
      const label=s.state==='blocked'?'Check gaps':s.state==='error'?'Check index':
        s.following?'Following':s.busy?'Indexing':text&&s.state==='ready'?'Verified':
        s.state==='stopped'?'Stopped':choices;
      const detail=s.busy&&s.total?' · '+Math.floor(100*s.completed/s.total)+'%':
        label&&s.through!=null&&(s.following||label==='Verified')?' · '+number(s.through):'';
      return {...s,text,choices,label:label+detail,summary:[choices,text].filter(Boolean).join(' · ')||'Choose fields to index on the Timeline.'};
    }
    function displayRange(p){
      if(!height(p?.from)||!height(p?.to))return 'Waiting for chain';
      return number(p.from)+' – '+(p.cap?number(p.to):'tip ('+number(p.to)+')');
    }
    function describeRows(){
      for(const [id,entry] of rows){
        const state=jobs.state(id);
        const p=inspect&&height(state.from)?state:entry.proposal;
        const {from,to}=p;
        const n=to-from+1;
        const source=ranges.local(id)?'Local':'Global';
        const label=(inspect?'':source+' · ')+displayRange(p);
        if(entry.range.textContent!==label)entry.range.textContent=label;
        if(entry.badge.textContent!==(!state.live?'':p.cap?'Live capped':'Live'))
          entry.badge.textContent=!state.live?'':p.cap?'Live capped':'Live';
        let note=inspect?state.message:'';
        const issue=['blocked','error'].includes(state.state)&&state.message&&
          state.from===from&&state.to<=to&&state.to>=from;
        entry.detail.dataset.issue=String(!!issue);
        if(!inspect&&height(from)&&height(to)&&n>0){
          const count=state.coverage.reduce((total,r)=>total+Math.max(0,Math.min(to,r.to)-Math.max(from,r.from)+1),0);
          note=count===n?'Already verified':count?
            number(count)+' verified · '+number(n-count)+' left to check':
            state.saved.some(r=>r.to>=from&&r.from<=to)?'Saved · needs a recheck':'';
          if(issue&&count<n)note=[note,state.message].filter(Boolean).join(' · ');
          if(count===n)entry.detail.dataset.issue='false';
        }
        entry.detail.hidden=!note;
        if(entry.detail.textContent!==note)entry.detail.textContent=note;
      }
    }
    function validate(){
      if(!box.open||inspect)return false;
      const s=stats(),marks=layout.markedRange(),requests=selected();
      const typed=requests.some(p=>!ranges.local(p.id));
      const bad=requests.find(p=>!height(p.from)||!height(p.to)||p.from>p.to||p.to-p.from>=1048576||p.to>tip);
      const stale=tip===reviewTip&&reviewHash&&tipHash!==reviewHash;
      const latest=tip!==reviewTip&&requests.some(p=>!p.cap);
      const error=!s.armed?'Arm at least one field.':revision!==signature()?'The selection changed. Reopen the review.':
        typed&&marks?.valid===false?marks.reason||'Clear or move the global marks.':
        !height(reviewTip)||!height(tip)?'Waiting for the selected chain. Reopen when it is ready.':
        bad?'Check the range for '+rows.get(bad.id).name+' on the Timeline.':
        stale||latest?'The chain changed. Reopen to check the latest block.':'';
      const distinct=new Set(requests.map(p=>[p.from,p.to,p.cap].join('/')));
      hint.textContent=error||s.choices+(distinct.size>1?' · '+number(distinct.size)+' ranges':'');
      hint.dataset.error=String(!!error);
      confirm.disabled=running(s)||!!error;
      return !confirm.disabled;
    }
    async function review(){
      if(box.open||opening)return;
      const needsBody=()=>enabled().some(f=>jobs.state(f.id).fields.some(k=>k!=='header'));
      opening=true;
      const info=!running(stats())&&needsBody()?await checkPeers():null;
      opening=false;
      if(box.open||doc.hidden)return;
      const s=stats(),chosen=enabled();
      inspect=running(s);reviewTip=tip;reviewHash=tipHash;revision=signature();
      heading.textContent=inspect?'Indexing status':'Index fields';
      description.textContent=inspect?s.summary:chosen.length?
        'Gateway verifies existing data first. Each field stops at its end block or a gap.':
        'Use the circle beside a field to arm it. Global sets the default range. Each field can use its own range.';
      rows.clear();list.replaceChildren();
      const sources=new Set();
      for(const f of chosen){
        const row=node('li'),state=jobs.state(f.id);
        const name=titles[f.group]+' / '+f.name;
        const badge=node('strong'),range=node('small',null,'tf-review-range'),detail=node('small');
        rows.set(f.id,{name,range,badge,detail,body:state.fields.some(k=>k!=='header'),
          proposal:ranges.proposal(f.id,reviewTip,reviewHash)});
        row.append(node('span',name),badge,range,detail);
        list.append(row);
        for(const source of state.fields)sources.add(source);
      }
      peerOptions(info,needsBody(),sources.has('block'));
      list.hidden=!chosen.length;
      requirements.textContent=[...sources].map(key=>key.replaceAll('_',' ')).join(', ')+
        '. Shared inputs may also fill related tracks. Only selected calculations run. '+
        'Keep this tab visible while indexing or following.';
      detailed.hidden=!chosen.length||inspect;detailed.open=false;
      hint.hidden=!chosen.length;
      confirm.hidden=!chosen.length||inspect;
      stop.hidden=!inspect;
      dismiss.textContent=confirm.hidden?'Close':'Cancel';
      box.showModal();update();
      dismiss.focus();
    }
    form.onsubmit=event=>{
      event.preventDefault();
      if(confirm.hidden||!validate())return;
      const request={ranges:selected(),allow_peers:!network.hidden&&!usePeers.disabled&&usePeers.checked};
      box.close();
      jobs.start(request).catch(e=>layout.notice(e.message));
    };
    function make(track,label,ids,group=false){
      const actions=node('div',null,'tf-track-actions');
      track.controlIds=ids;track.label=label;
      actions.append(ranges.make(track));
      for(const key of ['arm','live']){
        const action=key==='arm'?'Arm':'Live';
        const control=layout.switchButton(key,action+' '+label);
        control.classList.add('tf-'+key);
        control.onchange=()=>{
          // Programmatic changes only update aria-pressed. Dispatch one paint
          // after a category change instead of repainting for each child.
          redrawing=true;
          try{
            for(const id of ids)jobs[key](id,control.checked);
          }finally{redrawing=false;paint();}
        };
        track[key]=control;
        actions.append(control);
      }
      track.title.append(actions);
      track.group=group;
    }
    function sync(track,states){
      if(!track.controlIds)return;
      const members=track.controlIds.map(id=>states.get(id));
      ranges.updateButton(track);
      for(const key of ['arm','live']){
        const control=track[key],arm=key==='arm';
        const valid=members.filter(s=>s.available&&(arm||s.armed));
        const selected=valid.filter(s=>active(s,key)).length;
        const all=selected>0&&selected===valid.length;
        control.checked=all;
        control.indeterminate=selected>0&&!all;
        control.disabled=!valid.length;
        const verb=arm?all?'Disarm':'Arm':all?'Turn off Live for':'Follow new blocks for';
        control.title=!members.some(s=>s.available)?members[0]?.message||'No fields in this group':
          !valid.length?'Arm a field before enabling Live':verb+' '+track.label+
            (arm?' · Start is separate':' · Live follows after catch-up unless this field has an end block');
        control.setAttribute('aria-label',(arm?'Arm ':'Live ')+track.label);
      }
      track.row.dataset.armed=String(members.some(s=>s.armed));
      const status=members.find(s=>s.state==='error'||s.state==='blocked')||members.find(s=>s.busy)||
        members.find(s=>s.following)||members.find(s=>s.armed);
      if(status)track.row.dataset.job=status.state;
      else delete track.row.dataset.job;
    }
    function update(){
      ranges.update();
      if(!box.open)return;
      const s=stats();
      describeRows();
      if(inspect){
        description.textContent=s.summary;
        stop.disabled=stop.hidden=!running(s);
        hint.textContent=running(s)?'Stopping keeps completed blocks. Hiding or closing this tab stops indexing.':
          'Close this window to review a new range.';
      }else validate();
    }
    return {make,sync,stats,review,update,ranges,stop:()=>jobs.stop(),isBatch:()=>redrawing,
      tip(n,hash){
        if(tip===n&&tipHash===hash)return;
        tip=n;tipHash=hash;jobs.tip(n,hash);update();
      }};
  }
  win.GatewayTableTrackControls={create};
})(window);
