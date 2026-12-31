'use strict';
// The transport reviews a draft local to this tab. Only a confirmed Start
// passes the exact selected fields and original block anchors to the writer.
(function(win){
  const number=n=>n.toLocaleString('en-US');
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const running=s=>s.busy||s.following||s.managed||s.admitting;
  const active=(state,key)=>key==='arm'?state.armed:state.live;
  const followsRaw=(s,raw)=>!!raw?.armed&&s.id!=='source.block'&&!s.locator&&!s.header;
  const keepText=n=>n?'Latest '+number(n)+(n===1?' block':' blocks'):'Keep all';
  function liveSettings({doc,node,button,layout,jobs,ranges,tip,apply}){
    // Only remember a block count. Arming, enabling Live and starting work
    // are separate actions that must be requested again in a new tab.
    const key='gateway.table.track-live-keep.v1';
    const keepLimit=win.GatewayTableTrackLive?.maxKeep??2147483647;
    const saved=new Map();
    try{
      const values=JSON.parse(win.localStorage.getItem(key));
      if(Array.isArray(values))for(const item of values){
        if(Array.isArray(item)&&typeof item[0]==='string'&&Number.isInteger(item[1])&&item[1]>0&&item[1]<=keepLimit)
          saved.set(item[0],item[1]);
      }
    }catch{}
    const choice=s=>s.live?s.keep||0:saved.get(ranges.token(s.id))||0;
    const common=states=>{
      const first=choice(states[0]);
      return states.every(s=>choice(s)===first)?first:null;
    };
    const popup=node('dialog',null,'tf-live-editor'),form=node('form');
    const heading=node('h2'),context=node('p'),label=node('label','Most recent blocks');
    const field=node('input'),help=node('p'),hint=node('p'),actions=node('div',null,'tf-move-actions');
    popup.id='tf-live-dialog';heading.id='tf-live-title';popup.setAttribute('aria-labelledby',heading.id);
    field.id='tf-live-keep';field.type='number';field.min='1';
    field.step='1';field.inputMode='numeric';field.autocomplete='off';
    help.id='tf-live-help';hint.id='tf-live-hint';hint.setAttribute('role','status');
    field.setAttribute('aria-describedby',help.id+' '+hint.id);
    help.textContent='Leave blank to keep the full range. Enter a positive number of blocks to count back from the tip or a local end, including that block.';
    label.append(field);
    const off=button('live-off','Turn off Live',()=>commit(false));
    const cancel=button('live-cancel','Cancel',()=>popup.close());
    const save=button('live-apply','Turn on Live',null);
    save.type='submit';form.noValidate=true;
    actions.append(off,cancel,save);
    form.append(heading,context,label,help,hint,actions);
    popup.append(form);doc.body.append(popup);
    let editing=[],headerEdit=null;
    const value=()=>field.value===''?0:field.valueAsNumber;
    function validate(){
      if(!popup.open)return false;
      if(headerEdit){
        const now=jobs.headerView();
        const changed=!now.available||now.pending||now.armed!==headerEdit.armed||now.live!==headerEdit.live;
        hint.textContent=changed?'Header settings changed. Reopen Live to review.':
          now.offline?'Outbound networking is off. This choice takes effect when you reconnect.':
          'Checked headers stay available when paused. Raw Blocks has its own download setting.';
        hint.dataset.error=String(changed);
        off.disabled=save.disabled=changed;
        return !changed;
      }
      const states=editing.map(({id})=>jobs.state(id));
      const raw=jobs.state('source.block');
      const changed=editing.some(({id,token},i)=>ranges.token(id)!==token||!states[i].available||
        !states[i].armed||states[i].historyFrom!=null||states[i].liveLocked||followsRaw(states[i],raw));
      const busy=states.some(running),n=value();
      const invalid=field.validity.badInput||field.value!==''&&(!/^\d+$/.test(field.value)||!Number.isInteger(n)||n<1||n>keepLimit);
      const fixed=states.some(s=>s.fixedInputs);
      const error=changed?'A field changed. Reopen Live settings.':
        busy?'Stop indexing before changing the limit.':
        invalid?'Enter a positive whole number of blocks, or leave blank to keep all.':
        n&&fixed?'A formula uses a fixed block. Leave the limit blank for that field.':'';
      const views=editing.map(({id})=>ranges.proposal(id,tip(),undefined,true));
      const caps=views.filter(p=>p.cap).length;
      const follow=!caps?(n?'After Start, older blocks leave this window as new ones arrive.':'After Start, Live follows new blocks.'):
        caps===views.length?'Live stops at the local Through block.':'Only fields without a local Through block follow new blocks.';
      let preview='';
      if(!error&&views.length===1&&height(views[0].to)&&views[0].from<=views[0].to){
        const {from,to}=win.GatewayTableTrackRanges.effective({...views[0],keep:n});
        preview='Blocks '+number(from)+'–'+number(to)+'. ';
      }
      const pastOut=views.some(p=>p.backfill!=null)?'Live continues past Global Out. ':'';
      const message=error||preview+pastOut+follow;
      if(hint.textContent!==message)hint.textContent=message;
      hint.dataset.error=String(!!error);field.setAttribute('aria-invalid',String(!!invalid||!!n&&fixed));
      field.disabled=changed||busy||label.hidden;off.disabled=changed;save.disabled=!!error;
      return !error;
    }
    function show(track){
      if(popup.open)return;
      headerEdit=null;
      save.hidden=false;
      const armed=track.controlIds.map(id=>jobs.state(id)).filter(s=>s.armed&&s.available);
      // A group can contain both a standalone lookup and output columns
      // whose Live limit is currently owned by Raw Blocks.
      const raw=jobs.state('source.block');
      const eligible=armed.filter(s=>s.historyFrom==null);
      const states=eligible.filter(s=>!s.liveLocked&&!followsRaw(s,raw));
      if(!states.length)return;
      editing=states.map(({id})=>({id,token:ranges.token(id)}));
      const n=common(states),any=states.some(s=>s.live);
      heading.textContent='Live · '+track.label;
      context.textContent=(track.group?'Applies to '+number(states.length)+(states.length===1?' armed field. ':' armed fields. '):'')+
        (eligible.length!==armed.length?'Fields that need continuous history stay off. ':'')+
        (eligible.some(s=>followsRaw(s,raw))?'Fields following Raw Blocks keep its Live setting. ':'')+
        (eligible.some(s=>s.liveLocked)?'Running tracks keep their settings. ':'')+
        (n==null?'These fields have different limits. Saving applies one setting to all of them.':'');
      context.hidden=!context.textContent;
      label.hidden=help.hidden=false;
      field.placeholder='Keep all';field.value=n?String(n):'';
      off.hidden=!any;save.textContent=any?'Save Live':'Turn on Live';
      popup.showModal();validate();
      if(label.hidden)save.focus();else if(field.disabled)cancel.focus();else{field.focus();field.select();}
    }
    function showHeaders(){
      if(popup.open)return;
      headerEdit=jobs.headerView();
      heading.textContent='Live · Block Headers';
      context.hidden=false;
      context.textContent=headerEdit.live?
        'Turn off Live to finish the current header sync and pause. Disarm the track to stop immediately.':
        'Turn on Live to arm Block Headers and keep following new headers automatically. Gateway keeps the full header chain.';
      field.disabled=label.hidden=help.hidden=true;
      off.hidden=!headerEdit.live;
      save.hidden=headerEdit.live;
      save.textContent='Turn on Live';
      popup.showModal();validate();
      (headerEdit.live?off:save).focus();
    }
    function commit(on){
      if(!popup.open)return;
      const valid=validate();
      if(headerEdit){
        if(!valid||on===headerEdit.live)return;
        popup.close();
        jobs.setHeaders(on?'resume':'once').catch(e=>layout.notice(e.message));
        return;
      }
      if(on?!valid:off.disabled||off.hidden)return;
      const n=on?value():0;
      if(on){
        for(const {token} of editing)if(n)saved.set(token,n);else saved.delete(token);
        try{win.localStorage.setItem(key,JSON.stringify([...saved]));}
        catch{layout.notice('Live limits will last only until this tab closes.');}
      }
      popup.close();apply(editing.map(s=>s.id),on,n);
    }
    field.oninput=validate;
    form.onsubmit=event=>{event.preventDefault();commit(true);};
    return {show,showHeaders,validate,common};
  }
  function create({doc,button,node,jobs,layout,titles,columns,paint,refreshRetained}){
    let tip,tipHash,redrawing=false,revision,reviewTip,reviewHash,inspect=false;
    const ranges=win.GatewayTableTrackRanges.editor({doc,node,button,layout,paint,jobs,tip:()=>tip});
    const effective=win.GatewayTableTrackRanges.effective;
    const live=liveSettings({doc,node,button,layout,jobs,ranges,tip:()=>tip,
      apply:(ids,on,n)=>batch(ids,id=>jobs.live(id,on,n))});
    function batch(ids,change){
      redrawing=true;
      try{for(const id of ids)change(id);}
      finally{redrawing=false;paint();}
    }
    const box=node('dialog',null,'tf-track-confirm');
    const heading=node('h2','Index fields');
    heading.id='tf-track-title';box.setAttribute('aria-labelledby',heading.id);
    const list=node('ul',null,'tf-review-fields');
    const form=node('form'),hint=node('p'),description=node('p');
    hint.setAttribute('role','status');
    const detailed=node('details'),requirements=node('p');
    detailed.append(node('summary','Data required'),requirements);
    const network=node('div',null,'tf-peer-review'),peerNote=node('p'),storage=node('p',null,'tf-raw-warning');
    const sourceNote=node('p',null,'tf-gateway-source');
    let configuredPeers=false,followPeers=false,sourceRanges=[];
    network.append(peerNote,sourceNote);
    const rows=new Map();
    let opening=false;
    async function checkPeers(){
      try{
        const answer=await win.fetch('/api/v1/network',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.timeout(2500)});
        if(!answer.ok)return null;
        const data=await answer.json();
        let archive=null;
        if(data.gateway_block_source){
          try{
            const response=await win.fetch('/api/v1/settings/gateway-source',{cache:'no-store',credentials:'same-origin',signal:AbortSignal.timeout(15000)});
            archive=await response.json();
          }catch{archive={error:'Check the connection in Storage & privacy.'}}
        }
        // A direct source can be temporarily offline. An older server only
        // advertised current availability, so fail closed when it was off.
        const enabled=data.enabled===true&&data.table_peer_source===true;
        const selected=data.table_peer_selected===true||(data.table_peer_selected==null&&enabled);
        return {archive,enabled,selected,mode:data.provider_mode,count:Number.isSafeInteger(data.connected)?data.connected:0};
      }catch{return null;}
    }
    function peerOptions(info,requiresBody,raw,dependent){
      network.hidden=inspect||!requiresBody;
      storage.hidden=inspect||!raw&&!dependent.length;
      const needs=dependent.length===1?' requires ':' require ';
      storage.textContent=(raw?'Raw Blocks keeps the original bytes on this device. ':'')+
        (dependent.length?dependent.join(', ')+needs+(raw?'those bytes too.':'saving complete block bytes on this device.'):'');
      configuredPeers=false;followPeers=false;
      const archive=info?.archive;
      sourceRanges=archive?.ranges||[];
      sourceNote.hidden=!archive;
      sourceNote.textContent=!archive?'':archive.connected?
        'Earlier Gateway blocks (read-only) · '+number(archive.count)+' catalogued. Each block is checked on use.'+
        (raw?' Raw Blocks will save another local copy. Leave it off to use the source in place.':''):
        'Earlier Gateway source unavailable. '+(archive.error||'Check Storage & privacy.')+' A failed source read pauses indexing.';
      if(network.hidden)return;
      const following=enabled().some(f=>rows.get(f.id).body&&jobs.state(f.id).live&&!rows.get(f.id).proposal.cap);
      const sizes=[...rows].filter(([,r])=>r.body).map(([,r])=>effective(r.proposal))
        .filter(p=>p.from<=p.to);
      const total=win.GatewayIndexTimeline.normalizeRanges(sizes).reduce((n,p)=>n+p.to-p.from+1,0);
      configuredPeers=info?.enabled===true;
      followPeers=info?.selected===true;
      if(!total&&!following){
        peerNote.textContent='No additional blocks required for this range.';
        return;
      }
      const size=total?number(total)+(total===1?' block. ':' blocks. '):'Caught up. Live will follow new blocks. ';
      const source=!info?'Source unavailable. Local data only. ':info.mode==='core-assisted'?'Local data and Bitcoin Core. ':
        info.mode==='mounted-storage'?'Local data and mounted Core files. ':'Local data only. ';
      peerNote.textContent=size+(configuredPeers?
        'Local data first, then Bitcoin peers for missing blocks'+(following?' during catch-up and Live. ':'. ')+
        (info.count?number(info.count)+(info.count===1?' peer connected. ':' peers connected. '):'No peers connected yet. ')+
        'This run follows Settings. '+(total>32?'Downloads may be large.':''):
        followPeers?'Local data only while offline. Enable outbound networking in Settings to fetch missing blocks automatically, including during Live. '+
          (total>32?'Downloads may be large.':''):
          source+'A missing block pauses that field.');
    }
    const actions=node('div',null,'tf-move-actions');
    const dismiss=button(null,'Cancel',()=>box.close());
    const confirm=button(null,'Start',null,null,'tf-confirm-start');
    confirm.type='submit';
    const stop=button(null,'Stop indexing',()=>jobs.stop(),null,'tf-review-stop');
    const fieldsOnly=button(null,'Stop fields only',()=>jobs.control('cancel',false),'Keep Raw Blocks running','tf-review-fields-stop');
    actions.append(dismiss,fieldsOnly,stop,confirm);
    const meter=win.GatewayTableScanProgress?.meter({doc,node,id:'tf-track-meter'});
    form.append(heading,description);
    if(meter){
      form.append(meter.panel);
      box.addEventListener('close',()=>{if(!box.open)meter.stop();});
    }
    form.append(list);
    form.append(network,storage,detailed,hint,actions);
    box.append(form);doc.body.append(box);
    const enabled=()=>columns().filter(f=>{const r=jobs.state(f.id);return r.armed&&(inspect||!r.managed);});
    const proposal=(id,end,digest)=>{
      const state=jobs.state(id);
      return {...ranges.proposal(id,end,digest,state.live),keep:state.live?state.keep||0:0,
        secondaryToken:state.secondaryToken};
    };
    const selected=()=>enabled().map(f=>proposal(f.id,reviewTip,reviewHash));
    const signature=()=>JSON.stringify(enabled().map(f=>[f.id,f.fingerprint,jobs.state(f.id).live,
      ranges.local(f.id),proposal(f.id,reviewTip,reviewHash)]));
    function stats(){
      const s=jobs.status();
      const previous=s.state==='ready'&&(!s.armed||!s.total||s.completed!==s.total||enabled().some(f=>{
        const previous=jobs.state(f.id),next=proposal(f.id,tip,tipHash);
        return previous.state!=='ready'||effective(next).from!==previous.from||next.to!==previous.to||next.cap!==previous.cap;
      }));
      const text=!previous&&(running(s)||['blocked','error','stopped','ready'].includes(s.state))?s.message:'';
      const choices=s.armed?number(s.armed)+' armed'+(s.live?' · '+number(s.live)+' Live':''):'';
      const label=s.paused?'Paused':s.state==='waiting'?'Waiting':s.checking?'Checking saved data':s.state==='blocked'&&!s.secondaryIssue?'Check gaps':s.state==='error'||s.secondaryIssue?'Check index':
        s.following?'Following':s.busy?'Indexing':text&&s.state==='ready'?'Verified':
        s.state==='stopped'?'Stopped':choices;
      const detail=s.busy&&s.total&&!s.checking?' · '+Math.floor(100*s.completed/s.total)+'%':
        label&&s.through!=null&&(s.following||label==='Verified')?' · '+number(s.through):'';
      const phase=s.busy&&s.scan?meter?.label():'';
      const estimate=s.busy&&s.scan?meter?.summary():'';
      return {...s,text,choices,label:phase||label+detail,
        summary:[choices,text,estimate].filter(Boolean).join(' · ')||'Choose fields to index on the Timeline.'};
    }
    function displayRange(p){
      if(!height(p?.from)||!height(p?.to))return 'Waiting for chain';
      return number(p.from)+' – '+(p.cap?number(p.to):'tip ('+number(p.to)+')');
    }
    function describeRows(){
      // Show header-only storage once for shared ranges. Selections that
      // include bodies get projections from actual committed chunks.
      const needed=[],archive=[];
      let headers=true;
      for(const [id,entry] of rows){
        const state=jobs.state(id);
        const p=inspect&&height(state.from)?state:entry.proposal;
        const {from,to}=effective(p);
        const n=to-from+1;
        const source=ranges.local(id)?'Local':'Global';
        const history=state.historyFrom!=null;
        const label=(inspect?'':history?'Required · ':source+' · ')+displayRange({...p,from});
        if(entry.range.textContent!==label)entry.range.textContent=label;
        const badge=history?'Needs history':state.live?(p.cap?'Live capped':'Live')+' · '+keepText(p.keep):'';
        if(entry.badge.textContent!==badge)entry.badge.textContent=badge;
        let note=inspect?state.message:'';
        const issue=['blocked','error'].includes(state.state)&&state.message&&
          state.from===from&&state.to<=to&&state.to>=from;
        entry.detail.dataset.issue=String(!!issue);
        if(!inspect&&height(from)&&height(to)&&n>0){
          const count=state.coverage.reduce((total,r)=>total+Math.max(0,Math.min(to,r.to)-Math.max(from,r.from)+1),0);
          if(count<n){
            if(entry.body)headers=false;
            const offset=needed.length;
            let at=from;
            for(const span of state.coverage){
              if(span.to<at||span.from>to)continue;
              if(at<span.from)needed.push({from:at,to:span.from-1});
              at=span.to+1;
            }
            if(at<=to)needed.push({from:at,to});
            if(id==='source.block')archive.push(...needed.slice(offset));
          }
          const savedOnly=state.reused?.some(r=>r.to>=from&&r.from<=to);
          note=count===n?(savedOnly?'Saved result · replay to verify':state.secondary?.length?'Primary field verified':'Already verified'):history?
            'Checks the full range from '+win.GatewayTableTrackRanges.firstBlock(state.historyFrom)+'.':count?
            number(count)+(savedOnly?' saved · ':' verified · ')+number(n-count)+' left to check':
            state.saved.some(r=>r.to>=from&&r.from<=to)?'Saved · needs a recheck':'';
          if(entry.body){
            const local=jobs.state('source.block').coverage;
            const available=win.GatewayIndexTimeline.normalizeRanges([...local,...sourceRanges,...(jobs.availableRanges?.()||[]),...(jobs.localInputs?.(id)||[]),...(state.retained||[])]);
            let next=from;
            const missing=[];
            for(const r of available){
              if(r.to<next||r.from>to)continue;
              if(r.from>next)missing.push({from:next,to:r.from-1});
              next=Math.max(next,r.to+1);
            }
            if(next<=to)missing.push({from:next,to});
            const label=r=>number(r.from)+(r.from===r.to?'':'–'+number(r.to));
            const needed=missing.reduce((v,r)=>v+r.to-r.from+1,0);
            // Inventory is bounded. Unobserved heights can still exist on a
            // mount, and an offline run never asks Bitcoin peers for them.
            const estimate=configuredPeers?' may need download (':' unconfirmed locally (';
            const plan=from>to?'':number(to-from+1-needed)+(sourceRanges.length?' estimated local':' local')+(needed?' · '+number(needed)+estimate+
              missing.slice(0,4).map(label).join(', ')+(missing.length>4?', …':'')+')':'');
            const bytes=id==='blocks.transaction_count'?number(n*4)+' bytes of counts plus receipts':
              id==='transactions.offset'?'4 bytes per transaction plus block counts and receipts':
              id==='transactions.txid'?'32 bytes per transaction plus block counts and receipts':
              id==='outputs.value_sats'?'Output history · 8 bytes per value plus shared boundaries and receipts. Spends keep their original values.':
              id==='outputs.script_pubkey'?'Output history · raw locking scripts with lengths and shared boundaries. Spends keep their original scripts.':'';
            const mode=id==='source.block'?'':state.locator?win.GatewayLocators.tracks.find(t=>t.id===id)?.detail:bytes;
            note=[note,plan,mode].filter(Boolean).join(' · ');
          }
          if(issue&&(count<n||state.secondaryIssue))note=[note,state.message].filter(Boolean).join(' · ');
          if(p.backfill!=null)note=['Live continues past Global Out ('+number(p.backfill)+')',note].filter(Boolean).join(' · ');
          if(count===n&&!state.secondaryIssue)entry.detail.dataset.issue='false';
        }
        entry.detail.hidden=!note;
        if(entry.detail.textContent!==note)entry.detail.textContent=note;
      }
      const remaining=needed.length&&headers?win.GatewayIndexTimeline.normalizeRanges(needed).reduce((s,p)=>s+p.to-p.from+1,0):0;
      return {headers,remaining,complete:!needed.length,archive,utxo:['locators.spenders','outputs.value_sats','outputs.script_pubkey'].every(id=>rows.has(id))};
    }
    const tabHint='This calculation uses the Table worker. Keep this page open until it finishes.';
    const backgroundHint='Gateway continues with the browser closed. Reopen the Timeline to check progress, pause or stop.';
    function validate(){
      if(!box.open||inspect)return false;
      const s=stats(),marks=layout.markedRange(),requests=selected();
      const typed=requests.some(p=>!ranges.local(p.id));
      const history=requests.map(p=>({id:p.id,issue:win.GatewayTableTrackJobs.historyIssue(jobs.state(p.id),p)}))
        .find(r=>r.issue);
      const bad=requests.find(p=>!height(p.from)||!height(p.to)||p.from>p.to||p.to-p.from>=1048576||p.to>tip||
        p.backfill!=null&&(!height(p.backfill)||p.backfill<p.from||p.backfill>p.to));
      const stale=tip===reviewTip&&reviewHash&&tipHash!==reviewHash;
      const latest=tip!==reviewTip&&requests.some(p=>!p.cap);
      const error=!s.armed?'Arm at least one field.':revision!==signature()?'The selection changed. Reopen the review.':
        requests.some(p=>jobs.state(p.id).armLocked)?'Wait for the Raw Blocks selection or active run to finish.':
        typed&&marks?.valid===false?marks.reason||'Clear or move the global marks.':
        !height(reviewTip)||!height(tip)?'Waiting for the selected chain. Reopen when it is ready.':
        history?rows.get(history.id).name+' · '+history.issue:
        bad?'Check the range for '+rows.get(bad.id).name+' on the Timeline.':
        stale||latest?'The chain changed. Reopen to check the latest block.':'';
      const distinct=new Set(requests.map(p=>[effective(p).from,p.to,p.cap].join('/')));
      hint.textContent=error||s.choices+(distinct.size>1?' · '+number(distinct.size)+' ranges':'');
      hint.dataset.error=String(!!error);
      confirm.disabled=running(s)&&!s.canAdd||!!error||!requests.length;
      return !confirm.disabled;
    }
    async function review(statusOnly=false){
      if(box.open||opening)return;
      const needsBody=()=>enabled().some(f=>jobs.state(f.id).fields.some(k=>k!=='header'));
      opening=true;
      const initial=stats();
      inspect=running(initial)&&(statusOnly===true||!initial.canAdd);
      let info=null;
      try{
        if(!inspect&&needsBody())[info]=await Promise.all([checkPeers(),refreshRetained?.()]);
      }finally{opening=false;}
      if(box.open||doc.hidden)return;
      const s=stats(),chosen=enabled();
      reviewTip=tip;reviewHash=tipHash;revision=signature();
      const join=['locators.spenders','outputs.value_sats','outputs.script_pubkey'].every(id=>chosen.some(f=>f.id===id));
      heading.textContent=inspect?'Indexing status':'Index fields';
      description.textContent=inspect?s.summary:join?
        'Spends, Value and Locking Script share one Transactions index. Chain State follows their continuous coverage from genesis. To review pruning, open Transactions → ⋯ → Output history.':
        chosen.some(f=>jobs.state(f.id).historyFrom!=null)?
        'History fields start at their required first block, even when Global In is later. Check each range before starting. A gap pauses that field.':chosen.length?
        chosen.every(f=>f.historyHint||f.id==='locators.spenders')?
          [chosen.some(f=>f.locator)?'Spends links outputs to spending inputs.':'',
            chosen.some(f=>f.historyHint)?'Selected output fields keep their history even after a spend.':''].filter(Boolean).join(' '):
        chosen.some(f=>f.locator)?
          (jobs.state('source.block').armed?'Keep raw blocks in their original order. ':'Positions alone do not retain block bytes. ')+
          'Each locator track keeps its own range. Transaction Locators include an ID lookup.':
        jobs.state('source.block').armed?
          'Keep raw blocks in their original order. Extracted fields are stored separately.':
          'Keep selected fields and their positions. A completed extraction can release temporary block data.':
        'Use the circle beside a field to arm it. Global sets the default range. Each field can use its own range.';
      rows.clear();list.replaceChildren();
      const sources=new Set(),dependent=[];
      let raw=false,lookups=0;
      for(const f of chosen){
        const row=node('li'),state=jobs.state(f.id);
        const name=f.id==='source.block'?f.name:titles[f.group]+' / '+f.name;
        const badge=node('strong'),range=node('small',null,'tf-review-range'),detail=node('small');
        rows.set(f.id,{name,range,badge,detail,body:state.fields.some(k=>k!=='header'),
          proposal:proposal(f.id,reviewTip,reviewHash)});
        if(f.sourceKey==='block')raw=true;
        else if(state.fields.includes('block'))dependent.push(name);
        row.append(node('span',name),badge,range,detail);
        if(inspect&&state.managed&&f.id!=='source.block'){
          const remove=button(null,'Stop field',()=>jobs.control('remove',false,f.id),'Stop '+name+' and keep its saved range','tf-field-end');
          row.append(remove);
        }
        if(state.secondary?.length){
          lookups+=state.secondary.length;
          row.append(node('small',(state.secondary.length===1?'Index · ':'Indexes · ')+
            state.secondary.join(', '),'tf-review-secondary'));
        }
        list.append(row);
        for(const source of state.fields)sources.add(source);
      }
      peerOptions(info,needsBody(),raw,dependent);
      if(!inspect&&chosen.some(f=>f.child))description.textContent+=' Child tables save the selected fields and row positions. Other formula inputs are evaluated as needed.';
      if(lookups&&!inspect)description.textContent+=' Start also indexes each matching saved source in full, using only local data.';
      list.hidden=!chosen.length;
      const bg=chosen.every(f=>jobs.state(f.id).background);
      if(!inspect&&chosen.length){
        if(columns().some(f=>jobs.state(f.id).managed))description.textContent+=' Already running tracks keep their approved ranges.';
        description.textContent+=' '+(bg?backgroundHint:tabHint);
      }
      requirements.textContent=[...sources].map(key=>key.replaceAll('_',' ')).join(', ')+
        '. The original row order links selected columns. Lookup storage is listed separately. '+
        (bg?backgroundHint:tabHint);
      detailed.hidden=!chosen.length||inspect;detailed.open=false;
      hint.hidden=!chosen.length;
      confirm.hidden=!chosen.length||inspect;
      stop.hidden=!inspect;
      fieldsOnly.hidden=!inspect||!s.managed||!jobs.state('source.block').managed;
      dismiss.textContent=confirm.hidden?'Close':'Cancel';
      box.showModal();update();
      dismiss.focus({preventScroll:true});box.scrollTop=0;
    }
    form.onsubmit=event=>{
      event.preventDefault();
      if(confirm.hidden||!validate())return;
      // Review the provider once. Availability changes while the job runs.
      const request={ranges:selected(),allow_peers:!network.hidden&&followPeers};
      box.close();
      jobs.start(request).catch(e=>layout.notice(e.message));
    };
    // A category's field actions never change raw block retention.
    const fieldMenu=node('dialog',null,'tf-track-move tf-branch-menu');
    const menuTitle=node('h2'),menuNote=node('p'),buttons=node('div',null,'tf-move-actions');
    menuTitle.id='tf-branch-actions-title';
    fieldMenu.setAttribute('aria-labelledby',menuTitle.id);
    let activeMenu;
    fieldMenu.onclose=()=>{activeMenu=null;};
    const retention=win.GatewayTableRetention?.create({doc,node,button,jobs,layout,columns,paint});
    const txIds=['locators.spenders','outputs.value_sats','outputs.script_pubkey'];
    const history=node('dialog',null,'tf-live-editor tf-undo-editor tf-history-editor');
    history.id='tf-history-dialog';history.setAttribute('aria-labelledby','tf-history-title');
    doc.body.append(history);
    let historyReader,writing=false;
    history.addEventListener('cancel',e=>{if(writing)e.preventDefault();});
    history.onclose=()=>{historyReader?.abort();historyReader=null;paint();};
    function showHistory(ids){
      if(history.open)return;
      paint();
      const title=node('h2','Output history');title.id='tf-history-title';
      const intro=node('p','One choice covers Value and Locking Script. Spends keeps its links. Raw Blocks and Undo keep their own settings.');
      const content=node('div',null,'tf-history-detail'),status=node('p','Reading the saved selection…');
      status.setAttribute('role','status');status.id='tf-history-status';
      const buttons=node('div',null,'tf-move-actions');
      const close=button('history-close','Cancel',()=>history.close());
      const reload=button('history-refresh','Refresh',()=>read());
      buttons.append(close);history.replaceChildren(title,intro,content,status,buttons);
      history.showModal();
      const ctl=historyReader=new AbortController();
      async function request(body){
        const response=await win.fetch('/api/v1/table/output-history',{
          method:'POST',credentials:'same-origin',cache:'no-store',signal:ctl.signal,
          headers:{'Content-Type':'application/json'},body:JSON.stringify(body)
        });
        const data=await response.json();
        if(!response.ok||!data.review||data.question?.key!=='prune_spent')
          throw Error(data.error||'Cannot verify output history. Refresh to try again.');
        return data;
      }
      const fmt=n=>Number(n).toLocaleString('en-US');
      async function read(body={action:'review'},armIds){
        if(writing)return;
        writing=body.action!=='review';
        const applying=body.action==='apply';
        close.disabled=writing;reload.disabled=true;
        const stop=button('history-stop','Stop',()=>{ctl.abort();history.close();layout.notice('Refresh output history to check the last saved selection.');});
        buttons.replaceChildren(applying?stop:close);
        content.replaceChildren();
        status.textContent=applying?'Checking every live position and rewriting the affected ranges. Keep Gateway open. Index updates wait for this job.':writing?'Saving the choice…':'Checking saved history…';
        try{
          const v=await request(body);
          if(!history.open||ctl!==historyReader)return;
          if(armIds){
            history.close();setSelection(armIds,true,true);return;
          }
          render(v);
          status.textContent=applying?'Released history for '+fmt(body.discard)+(body.discard===1?' spent output.':' spent outputs.'):writing?'History choice saved. Review before releasing any data.':'';
          if(applying){refreshRetained?.();paint();}
        }catch(e){
          if(ctl!==historyReader||ctl.signal.aborted)return;
          status.textContent=e.message;buttons.replaceChildren(close,reload);
        }finally{writing=false;close.disabled=false;reload.disabled=false;}
      }
      function render(v){
        const check=node('input');check.type='checkbox';check.checked=v.prune;check.id='tf-history-prune';
        const line=node('label',null,'tf-history-choice');
        line.append(check,node('strong',v.question.label));
        const help=node('p'),scope=node('p');
        const facts=node('div',null,'tf-undo-facts');
        const fact=(label,value)=>{const cell=node('div');cell.append(node('span',label),node('strong',value));facts.append(cell);};
        fact('Undo saved',fmt(v.saved)+' / '+fmt(v.depth));
        fact('Earliest restore',v.through<0?'Waiting':'Block '+fmt(v.through));
        const spent=n=>fmt(n)+(n===1?' spent output':' spent outputs');
        const existing=node('p',v.removed?spent(v.removed)+' already pruned. Restoring earlier amounts and scripts requires a rebuild from blocks.':'');
        existing.hidden=!v.removed;
        const save=targets=>read({action:'choose',review:v.review,prune:check.checked},targets);
        const current=button('history-save',ids?'Arm just this field':'Save choice',()=>save(ids));
        const all=button('history-all','Arm all Transactions tracks',()=>save(txIds));
        const consent=node('label',null,'tf-history-choice tf-history-confirm'),ok=node('input');
        ok.type='checkbox';ok.id='tf-history-consent';
        consent.append(ok,node('span','Remove saved amounts and scripts for '+spent(v.eligible)+'. I understand that restoring them requires the original blocks.'));
        const apply=button('history-apply','Prune now',()=>read({action:'apply',review:v.review,prune:true,discard:v.eligible}));
        const hint=node('p','This checks the complete index and can take a long time. Live indexing waits until the check and rewrite finish. You may need temporary space for another copy of the affected ranges.');
        function update(){
          help.textContent=check.checked?'Keep every unspent output and anything Undo can restore. Use Prune now after review to release eligible data. Saving alone removes nothing.':'Keep full output history going forward, including spent amounts and scripts.';
          const eligible=check.checked&&v.prune&&!v.blocked&&v.eligible>0;
          scope.textContent=v.blocked||(check.checked&&!v.prune?'Save this choice first. Open Transactions → ⋯ → Output history to review eligible outputs.':
            'At block '+fmt(v.height)+', '+fmt(v.rows)+' live outputs stay protected. '+spent(v.eligible)+(v.eligible===1?' is':' are')+' eligible through block '+fmt(v.through)+'.');
          ok.checked=false;consent.hidden=hint.hidden=apply.hidden=!eligible;apply.disabled=true;
          current.hidden=!!ids&&ids.length>1;
          current.disabled=!ids&&check.checked===v.prune;
          all.hidden=!ids;
        }
        check.onchange=update;
        ok.onchange=()=>{apply.disabled=!ok.checked;};
        update();
        content.replaceChildren(line,help,facts,scope,existing,hint,consent);
        buttons.replaceChildren(close,reload,current,all,apply);
      }
      read();
    }
    const historyMenu=button('history-open','Output history…',()=>{fieldMenu.close();showHistory(null);});
    function setSelection(ids,on,reviewed=false){
      const changing=ids.filter(id=>{
        const s=jobs.state(id);
        return s.available&&!s.armLocked&&s.armed!==on;
      });
      if(on&&!reviewed&&changing.length&&ids.every(id=>txIds.includes(id)))return showHistory(ids);
      if(!on&&retention&&changing.length)return retention.choose(changing);
      batch(changing,id=>jobs.arm(id,on));
    }
    function setFields(on){
      const branch=activeMenu;
      fieldMenu.close();
      if(!branch?.row.isConnected)return;
      setSelection(branch.controlIds,on);
    }
    const armFields=button(null,'Arm fields below',()=>setFields(true));
    const disarmFields=button(null,'Disarm fields below',()=>setFields(false));
    buttons.append(button(null,'Cancel',()=>fieldMenu.close()),historyMenu,disarmFields,armFields);
    fieldMenu.append(menuTitle,menuNote,buttons);doc.body.append(fieldMenu);
    function groupMenu(track){
      const menu=button(null,null,()=>{
        activeMenu=track;
        historyMenu.hidden=track.row.dataset.trackGroup!=='transactions'&&!track.controlIds.some(id=>txIds.includes(id));
        const editable=track.controlIds.map(id=>jobs.state(id)).filter(s=>s.available&&!s.armLocked);
        armFields.textContent='Arm fields below';
        disarmFields.textContent='Disarm fields below';
        menuTitle.textContent=track.path||track.label;
        menuNote.textContent=editable.filter(s=>s.armed).length+' of '+editable.length+
          ' available fields selected. Raw Blocks and Block Headers stay unchanged. Play reviews your selection.';
        armFields.disabled=editable.every(s=>s.armed);
        disarmFields.disabled=!editable.some(s=>s.armed);
        fieldMenu.showModal();
      },'Field actions for '+track.label,'tf-branch-actions');
      menu.setAttribute('aria-haspopup','dialog');
      track.summary.replaceWith(menu);
      menu.append(track.summary,node('span','⋯'));
    }
    // The parent's scope is the rendered hierarchy, including collapsed
    // descendants. Keep it out of range calculations. Header sync has its
    // own receipt and Raw Blocks still needs a reviewed Play request.
    let groupPending=false;
    function blockStates(track,key,states){
      const members=track.blockIds.map(id=>{
        if(id!=='source.header')return states?.get(id)||jobs.state(id);
        const h=jobs.headerView();
        return {id,...h,armLocked:h.pending,liveLocked:h.pending};
      }).filter(s=>s.available);
      const applicable=members.filter(s=>key==='arm'||s.historyFrom==null&&s.armed);
      const editable=applicable.filter(s=>!(key==='arm'?s.armLocked:s.liveLocked||s.busy));
      const selected=applicable.filter(s=>active(s,key)).length;
      return {applicable,editable,selected};
    }
    async function toggleBlocks(track,key){
      if(groupPending||jobs.admitting?.())return;
      const {editable}=blockStates(track,key);
      if(!editable.length){paint();return;}
      const on=editable.some(s=>!active(s,key));
      const changes=editable.filter(s=>active(s,key)!==on);
      const applies=id=>changes.some(s=>s.id===id);
      groupPending=true;paint();
      try{
        if(applies('source.header'))await jobs.setHeaders(key==='arm'?(on?'once':'pause'):(on?'resume':'once'));
        const change=id=>{
          const s=jobs.state(id);
          if(!s.available||active(s,key)===on)return;
          if(key==='arm'){if(!s.armLocked)return jobs.arm(id,on);}
          else if(s.armed&&!s.liveLocked&&!s.busy)return jobs.live(id,on,on?s.keep:0);
        };
        if(applies('source.block')){
          await change('source.block');
          if(active(jobs.state('source.block'),key)!==on)throw Error('Raw Blocks changed. Check the track and try again.');
        }
        // A parent disarm is selection only. It never deletes saved bytes.
        batch(changes.map(s=>s.id).filter(id=>id!=='source.header'&&id!=='source.block'),change);
      }catch(e){layout.notice(e.message);}
      finally{groupPending=false;paint();}
    }
    function makeBlocks(track,ids){
      track.blockIds=ids;
      const actions=node('div',null,'tf-track-actions');
      for(const key of ['arm','live']){
        const control=layout.switchButton(key,key==='arm'?'Arm Blocks':'Live Blocks');
        control.classList.add('tf-'+key);
        control.onchange=()=>toggleBlocks(track,key);
        track[key]=control;
        actions.append(control);
      }
      track.title.append(actions);
    }
    function syncBlocks(track,states){
      for(const key of ['arm','live']){
        const control=track[key],arm=key==='arm';
        const {applicable,editable,selected}=blockStates(track,key,states);
        const all=selected>0&&selected===applicable.length;
        control.checked=all;
        control.indeterminate=selected>0&&!all;
        control.disabled=groupPending||jobs.admitting?.()||!editable.length;
        const on=editable.some(s=>!active(s,key));
        const action=arm?(on?'Arm':'Disarm'):(on?'Enable Live for':'Disable Live for');
        const locked=applicable.length-editable.length;
        control.title=selected+' of '+applicable.length+(arm?' armed. ':' live. ')+
          (groupPending?'Saving selection…':!applicable.length?'Arm tracks first.':
          !editable.length?'Stop the run to make changes.':
          action+(arm?' the available tracks below. Saved data stays in place.':' the armed tracks below. Existing Live limits stay in place.')+
          (locked?' Running tracks keep their settings.':'')+' Header changes apply now. Play reviews new work.');
        control.setAttribute('aria-description',control.title);
        if(!arm){track.definition.live=all;track.definition.mixedLive=control.indeterminate;}
      }
    }
    function makeHeaders(track){
      const actions=node('div',null,'tf-track-actions');
      const arm=track.arm=layout.switchButton('arm','Arm Block Headers');
      const follow=track.live=layout.switchButton('live','Live Block Headers');
      arm.classList.add('tf-arm');follow.classList.add('tf-live');
      arm.onchange=()=>jobs.setHeaders(arm.checked?'once':'pause').catch(e=>layout.notice(e.message));
      follow.setAttribute('aria-haspopup','dialog');follow.setAttribute('aria-controls','tf-live-dialog');
      follow.onclick=live.showHeaders;
      actions.append(arm,follow);
      track.title.append(actions);
    }
    function syncHeaders(track,policy){
      const {armed,live:following,available,pending,offline}=policy;
      track.arm.checked=armed;track.live.checked=following;
      track.arm.disabled=track.live.disabled=!available||pending;
      track.row.dataset.armed=String(armed);
      track.definition.armed=armed;track.definition.live=following;
      const state=pending?'Saving header settings…':!available?'Header controls unavailable.':'';
      const note=offline?' Outbound networking is off in Settings.':'';
      track.arm.title=state||(armed?'Disarm Block Headers to pause immediately.':'Arm Block Headers for one sync. Use Live to keep following.')+note;
      track.live.title=state||(following?'Edit Live for Block Headers.':'Turn on Live to arm Block Headers and follow the chain.')+note;
      for(const control of [track.arm,track.live])control.setAttribute('aria-description',control.title);
    }
    function make(track,label,ids,group=false){
      const actions=node('div',null,'tf-track-actions');
      track.controlIds=ids;track.label=label;
      if(group&&track.summary&&ids.length)groupMenu(track);
      if(ids.length)actions.append(ranges.make(track));
      for(const key of ['arm','live']){
        if(!ids.length&&key!=='arm')continue;
        const action=key==='arm'?'Arm':'Live';
        const control=layout.switchButton(key,action+' '+label);
        control.classList.add('tf-'+key);
        if(key==='arm'){
          const columns=layout.icon(['M3 4h18v16H3zM9 4v16M15 4v16'],'M3 4h18v16H3zM9 4v16M15 4v16');
          columns.classList.add('tf-expand-icon');control.append(columns);
          control.onchange=()=>setSelection(ids,control.checked);
        }
        else{
          // The switch reflects the committed draft while the dialog is open.
          control.setAttribute('aria-haspopup','dialog');control.setAttribute('aria-controls','tf-live-dialog');
          control.onclick=()=>live.show(track);
        }
        track[key]=control;
        actions.append(control);
      }
      track.title.append(actions);
      track.group=group;
    }
    function sync(track,states){
      if(track.blockIds)return syncBlocks(track,states);
      if(!track.controlIds)return;
      const members=track.controlIds.map(id=>states.get(id));
      const raw=states.get('source.block');
      const isRaw=members.length===1&&members[0].id==='source.block';
      track.row.dataset.storage=isRaw?'blocks':members.every(s=>s.locator)?'locator':'extract';
      const available=members.filter(s=>s.available),label=track.label;
      if(track.range)ranges.updateButton(track);
      for(const key of ['arm','live']){
        const control=track[key],arm=key==='arm';
        if(!control)continue;
        const valid=arm?available:available.filter(s=>s.armed&&s.historyFrom==null);
        const followsBlocks=!arm&&(valid.length?valid:members).every(s=>followsRaw(s,raw));
        const history=!arm&&available.some(s=>s.historyFrom!=null);
        const selected=valid.filter(s=>active(s,key)).length;
        const all=selected>0&&selected===valid.length;
        control.checked=all;
        control.indeterminate=selected>0&&!all;
        control.disabled=!valid.length;
        const verb=arm?all?'Disarm':'Arm':selected?'Edit Live for':'Set Live for';
        const n=!arm&&available.length?live.common(valid.length?valid:available):0;
        const limit=n==null?'Different limits':keepText(n);
        control.title=!available.length?members[0]?.message||'No fields in this group':
          history&&!valid.length&&(available.some(s=>s.armed)||available.every(s=>s.historyFrom!=null))?
            win.GatewayTableTrackJobs.historyLiveIssue:
          !valid.length?'Arm a field before enabling Live · '+limit:verb+' '+label+
            (arm?' · Start is separate':' · '+limit+' · Only a local Through stops Live'+
              (history?' · Excludes fields that need history':''));
        if(valid.length&&valid.every(s=>arm?s.armLocked:s.liveLocked||followsRaw(s,raw))){
          control.disabled=true;
          control.title=!arm&&valid.some(s=>followsRaw(s,raw))?
            'Use Raw Blocks for fields that follow it. Running tracks keep their Live settings.':
            'Use indexing status to stop this track before changing it.';
        }
        if(arm&&available.length===1&&available[0].id==='blocks.transaction_count'&&(raw?.armed||raw?.coverage?.length)){
          control.title='Included with Raw Blocks. Arm to extract a separate count that survives block removal.';
        }
        if(arm&&!track.group&&available[0]?.secondary?.length)
          control.title+=' · Indexes · '+available[0].secondary.join(', ');
        if(!arm&&followsBlocks){
          control.disabled=true;
          control.title=history&&!valid.length?win.GatewayTableTrackJobs.historyLiveIssue:
            'Follows Live on Raw Blocks · '+(raw.live?keepText(raw.keep):'Off')+'. Each column shows its own progress.';
        }
        control.setAttribute('aria-label',(arm?'Arm ':followsBlocks?'Live with Raw Blocks · ':'Live ')+label);
        if(!arm){
          control.dataset.keep=n==null?'mixed':String(n);
          control.setAttribute('aria-description',control.title);
          const limits=new Set(valid.map(s=>s.live?s.keep||0:0));
          if(track.definition){
            track.definition.keep=limits.size===1?[...limits][0]:0;
            track.definition.mixedKeep=limits.size>1;
            track.definition.live=all;
            track.definition.mixedLive=selected>0&&!all;
          }
        }
      }
      track.row.dataset.armed=String(members.some(s=>s.armed));
      const status=members.find(s=>s.state==='error'||s.state==='blocked')||members.find(s=>s.busy)||
        members.find(s=>s.following)||members.find(s=>s.armed);
      if(status)track.row.dataset.job=status.state;
      else delete track.row.dataset.job;
    }
    // The inspector may be closed, so place failed receipts directly in
    // the visible workspace. Keep the first error until dismissal or retry.
    const failure=node('aside',null,'tf-index-error'),reason=node('span');
    failure.hidden=true;
    reason.setAttribute('role','alert');
    failure.append(reason,button(null,'Review range',()=>review()),
      button(null,'Dismiss',()=>{failure.hidden=true;}));
    doc.body.append(failure);
    let lastError;
    function update(){
      ranges.update();live.validate();
      // Keep taking samples with the dialog closed. Opening status should
      // never discard the current rate or count time spent paused.
      const s=jobs.status(),plan=box.open?describeRows():null;
      if((s.state==='error'||s.state==='blocked'&&!running(s))&&s.message){
        if(lastError!==s.message){
          reason.textContent=s.message;
          failure.hidden=false;
          lastError=s.message;
        }
      }else{
        failure.hidden=true;
        lastError=null;
      }
      meter?.paint({scan:s.busy?s.scan:null,visible:box.open&&rows.size>0,plan:inspect?
        {complete:!s.busy}:plan});
      if(!box.open)return;
      if(inspect){
        description.textContent=[s.armed&&number(s.armed)+' armed',s.message].filter(Boolean).join(' · ');
        stop.disabled=stop.hidden=!running(s);
        fieldsOnly.disabled=!s.managed||s.admitting;
        hint.textContent=running(s)?'Stopping keeps completed blocks. '+(s.managed?backgroundHint:tabHint):
          'Close this window to review a new range.';
      }else validate();
    }
    return {make,sync,makeBlocks,makeHeaders,syncHeaders,stats,review,update,ranges,stop:()=>jobs.stop(),control:(...args)=>jobs.control(...args),isBatch:()=>redrawing,
      tip(n,hash){
        if(tip===n&&tipHash===hash)return;
        tip=n;tipHash=hash;jobs.tip(n,hash);update();
      }};
  }
  win.GatewayTableTrackControls={create};
})(window);
