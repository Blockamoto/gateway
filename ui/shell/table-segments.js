'use strict';
// Runs follow the configured source. Rechecks always use saved rows.
(function(host){
  const path='/api/v1/table/segments';
  const groups={header:'Headers',block:'Raw blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',
    value_sats:'Amounts',script_pubkey:'Locking scripts',script_sig:'Input scripts',witnesses:'Witness items',operations:'Instructions'};
  // Stable schema names for field projections live apart from the older
  // group picker. Opening a run must never select an entire family.
  const columnKeys=new Set([
    'blocks.transaction_count','transactions.version','transactions.marker','transactions.flag',
    'transactions.input_count','transactions.output_count','transactions.locktime','transactions.txid','transactions.offset',
    'inputs.prev_txid','inputs.prev_vout','inputs.sequence','inputs.item_count','inputs.script_sig',
    'outputs.value_sats','outputs.script_pubkey','witnesses.item_count','witnesses.data','script.token_bytes','script.data'
  ]);
  const isColumn=id=>columnKeys.has(id);
  const hasScope=(fields,scope)=>fields.includes(scope)||fields.some(id=>isColumn(id)&&
    (id.startsWith((scope==='operations'?'script':scope)+'.')||scope==='transactions'&&!id.startsWith('blocks.')||
     scope==='inputs'&&id.startsWith('witnesses.')));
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
  const label=r=>r.state!=='blocked'?labels[r.state]:
    r.blocked_reason==='space'?'Low disk space':r.blocked_reason==='peer'?'Waiting for peers':labels.blocked;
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
      fields.every(k=>(Object.hasOwn(groups,k)||isColumn(k)||k==='expanded')&&(!parents[k]||fields.includes(parents[k])))&&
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
    let peerInfo=null,peerRequest=null,retry=null,approved=false;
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
    const pause=button('segment-pause','Pause after chunk',()=>{pauseWork();paint();});
    actions.append(mode,once,start,pause);
    const foot=note('Each chunk holds up to 512 blocks or 64 MiB. Your single saved range stays separate.');
    const network=node('div',null,'tf-segment-network');
    const networkNote=note();
    network.hidden=true;networkNote.id='tf-segment-peer-note';
    network.append(networkNote);
    const meterView=win.GatewayTableScanProgress?.meter({node,doc,id:'tf-segment-estimates',showProgress:false});
    page.append(top,form,summary);
    if(meterView)page.append(meterView.panel);
    page.append(feedback,network,actions,foot);

    function revoke(){
      approved=false;
    }
    function pauseWork(){
      paused=true;building?.abort();retry?.end();revoke();
    }
    async function checkPeers(){
      const controller=peerRequest=new AbortController();
      try{
        const response=await win.fetch('/api/v1/network',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.any([controller.signal,AbortSignal.timeout(3000)])});
        const data=response.ok?await response.json():null;
        if(peerRequest===controller)peerInfo={enabled:data?.enabled===true&&data.table_peer_source===true,count:valid(data?.connected)?data.connected:0};
      }catch{if(peerRequest===controller)peerInfo={enabled:false,count:0};}
      finally{if(peerRequest===controller){peerRequest=null;paint();}}
    }
    function peerChoice(plan){
      network.hidden=!plan||plan.headers||!plan.remaining;
      if(network.hidden){return;}
      if(!peerRequest&&!peerInfo)checkPeers();
      const connected=peerInfo?.enabled;
      if(peerRequest)once.disabled=start.disabled=true;
      const bodyRange=range(plan.next,plan.to);
      networkNote.textContent=busy?(approved?'Local data first, then Bitcoin peers for missing blocks.':'Using local data only.'):
        !peerInfo?'Checking Bitcoin peers…':!connected?'Peer retrieval unavailable. Local data only.':
        (peerInfo.count?format(peerInfo.count)+(peerInfo.count===1?' peer. ':' peers. '):'No peers connected yet. ')+
        'Blocks '+bodyRange+'. Local data first, then Bitcoin peers for missing blocks. Large ranges can require substantial downloads.';
    }
    // Pausing during backoff cancels the next request immediately. A started
    // write is never replayed solely because its HTTP reply failed to arrive.
    function waitForPeer(seconds,attempt,row){
      return new Promise(resolve=>{
        const timeout=win.setTimeout(end,seconds*1000);
        function end(){win.clearTimeout(timeout);retry=null;resolve();}
        retry={end};paint();
        notify('Waiting for Bitcoin peers. Retrying block '+format(row.next)+' in '+seconds+
          ' s ('+attempt+' of 3). Pause to keep the saved range.');
      });
    }
    function estimate(row,a,b,good){
      if(!active||issue||row&&(!readable(row)||['stale','damaged','unavailable'].includes(row.state)))return null;
      if(!row)return good?{next:a,to:b,headers:selectedFields().length===1,remaining:b-a+1}:null;
      const remaining=row.to-row.through,headers=row.fields.length===1;
      const info={next:row.next,to:row.to,headers,remaining,complete:!remaining&&row.state==='ready'};
      // Retain a projection when paused or reopened, but never count stored
      // heights until the session has verified the entire committed prefix.
      if(!busy&&!headers&&remaining>0&&row.bytes&&row.verified_through===row.through&&row.through>=row.from){
        info.sample=row.through-row.from+1;
        info.estimate=Math.ceil(row.bytes/info.sample*remaining);
      }
      return info;
    }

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
    function edit(){revoke();if(!issue)notify();paint();}
    function options(){
      const opt=(key,text)=>{const item=node('option',text);item.value=key;picker.append(item);};
      picker.replaceChildren();opt('','New long run');
      for(const r of rows.values()){
        const tag=readable(r)?range(r.from,r.to)+' · '+name(r)+' · '+label(r):'Damaged run';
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
        'Only local headers are needed.':'Local data first. A gap pauses the run.'):'Enter an ordered range of 1 to 1,048,576 blocks.';
      if(saved){
        title.textContent=readable(row)?range(row.from,row.to)+' · '+label(row):'Damaged run';
        meter.hidden=coverage.hidden=copy.hidden=stats.hidden=!readable(row);
        description.textContent=readable(row)?row.fields.map(k=>groups[k]||(k==='expanded'?'Full blocks':k.replaceAll('_',' '))).join(' · '):'';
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
      pause.hidden=!busy;pause.disabled=paused&&!building;
      pause.textContent=building?'Stop index build':paused?'Pausing…':retry?'Pause':row?.state==='resume'?'Pause after batch':'Pause after chunk';
      const recheck=row?.state==='resume'||row?.state==='damaged';
      start.textContent=!saved?'Start run':recheck?'Recheck and continue':row.state==='blocked'?'Retry':'Continue';
      once.textContent=recheck?'Check one chunk':'One chunk';
      mode.textContent=busy?(paused?'Finishing current request…':retry?'Waiting for peers…':recheck?'Checking saved data…':building?'Building index…':'Saving locally…'):
        row?.state==='blocked'?'Stopped at '+format(row.next):row?.state==='resume'?format(row.checked_segments)+' of '+format(row.segments)+' chunks checked':
        saved&&row.state==='active'?'Next block '+format(row.next):'';
      actions.hidden=!busy&&stop;
      const plan=estimate(row,a,b,good);
      peerChoice(plan);
      const scan=plan&&row&&busy&&!paused&&!retry&&!building?{
        id:row.id,phase:recheck?'verify':'save',from:row.from,to:recheck?row.through:row.to,
        through:row.verified_through,...(!recheck?{bytes:row.bytes}:{})}:null;
      meterView?.paint({visible:!!plan,scan,plan});
    }
    function describe(){
      const row=current();
      notify(issue||row?.message||'',!!issue||['damaged','stale','blocked','unavailable'].includes(row?.state));
    }
    function select(key){
      if(busy||writing)return;
      revoke();selected=key||'';options();paint();describe();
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
      reader?.abort();peerRequest?.abort();peerRequest=null;peerInfo=null;revoke();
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
      approved=!network.hidden&&peerInfo?.enabled===true;
      busy=true;paused=false;external=false;reload=false;
      paint();notify();
      const afterSave=indexTabs?.onSave();
      let row=current(),advanced=false,retries=0;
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
          const checking=action==='resume';
          const next=await post({action,id:row.id,previous:row.revision,
            ...(checking&&continuous?{max_chunks:32}:{}),
            ...(!checking&&approved?{allow_peers:true}:{})});
          check(next.id===row.id&&next.from===row.from&&next.to===row.to&&next.from_hash===row.from_hash&&
            next.to_hash===row.to_hash&&next.fields.join()===row.fields.join(),'The selected range changed.');
          const delta=next.checked_segments-row.checked_segments;
          const moved=checking?delta>0&&delta<=(continuous?32:1)&&next.verified_through>row.verified_through:
            next.segments===row.segments+1&&next.through>row.through&&next.revision!==row.revision;
          if(checking){
            check(next.revision===row.revision&&next.bytes===row.bytes&&next.through===row.through&&
              next.segments===row.segments&&(moved||['damaged','stale','unavailable'].includes(next.state)),
              'The recheck did not confirm the saved data. Refresh before continuing.');
          }else{
            const stopped=next.state==='blocked'&&next.revision===row.revision&&next.segments===row.segments&&
              next.through===row.through&&next.bytes===row.bytes;
            check(moved||stopped,'The save could not be confirmed. Refresh before continuing.');
            if(moved){advanced=true;retries=0;}
          }
          row=next;apply(row);
          if(!checking&&continuous&&approved&&row.state==='blocked'&&row.blocked_reason==='peer'&&
              retries<3&&!paused&&active&&panel.open&&!doc.hidden){
            const delay=[2,5,15][retries++];
            await waitForPeer(delay,retries,row);
            if(!paused){paint();notify();}
            continue;
          }
          if(!moved||!continuous||!['resume','active'].includes(row.state))break;
          // Give Pause and tab changes a chance to run at the commit boundary.
          await new Promise(resolve=>win.setTimeout(resolve,50));
        }
        // Build once per committed prefix, not from scratch on every chunk.
        if(advanced&&afterSave&&!paused&&active&&panel.open&&!doc.hidden&&row.blocked_reason!=='space'&&
            ['active','blocked','ready'].includes(row.state)){
          building=new AbortController();lock(true);paint();
          try{
            const indexIssue=await afterSave('segments',row,building.signal,notify);
            if(indexIssue){notify(indexIssue,true);return;}
            describe();
          }finally{building=null;lock(false);}
        }
        if(paused||doc.hidden){
          if(row?.state==='active')notify('Paused. Continue from block '+format(row.next)+'.');
          else describe();
        }
      }catch(e){
        issue=e.message||'Run interrupted. Refresh to check the last saved chunk.';
        // Refresh is required before another attempt. An unacknowledged
        // write may already be durable. Never create a replacement selection.
        if(!/refresh/i.test(issue))issue+=' Refresh before trying again.';
        if(row)rows.set(row.id,{...row,state:'unavailable',message:issue,checked_segments:0,verified_through:row.from-1});
        notify(issue,true);options();change();
      }finally{
        busy=false;paused=false;revoke();paint();
        if(reload||external){reload=external=false;refresh();}
      }
    }
    function suspend(){
      active=false;pauseWork();meterView?.stop();
      reader?.abort();reader=null;peerRequest?.abort();peerRequest=null;peerInfo=null;
    }
    if(channel)channel.onmessage=()=>{if(busy){external=true;pauseWork();}else refresh();};
    doc.addEventListener('visibilitychange',()=>{
      if(doc.hidden){if(busy)pauseWork();else revoke();}
      if(active)paint();
    });
    options();choose(['header']);
    return {
      show(value){
        active=!!value;page.hidden=!active;tab.setAttribute('aria-pressed',String(active));
        if(!active){suspend();return;}
        if(!initialized){initialized=true;choose(fields?.()||['header']);}
        refresh();
      },
      refresh,suspend,select,getCurrent:()=>current(),catalogue:()=>[...rows.values()],locked:()=>writing,
      tracks:()=>[...rows.values()].filter(readable).map(r=>({id:r.id,name:name(r),fields:r.fields,
        from:r.from,to:r.to,verified_through:r.verified_through,state:r.state}))
    };
  }
  host.GatewayTableSegments={mount,validate,isColumn,hasScope};
})(typeof window==='undefined'?globalThis:window);
