'use strict';
// Advisory estimates never grant network access or change the verified cursor.
// A sample belongs to one phase of one source. Independent fields may share
// input bytes, so adding the projected sizes of every armed track is unsafe.
(function(win){
  const fmt=n=>n.toLocaleString('en-US'),count=n=>Number.isSafeInteger(n)&&n>=0;
  const positive=n=>count(n)&&n>0;
  const MiB=1024**2;
  const phases={save:'Saving data',verify:'Rechecking',calculate:'Calculating',secondary:'Building index'};
  function bytes(n){
    if(!count(n))return 'Unknown';
    const names=['B','KiB','MiB','GiB','TiB','PiB'];
    let i=0;
    while(n>=1024&&i<names.length-1){n/=1024;i++;}
    return n.toLocaleString('en-US',{maximumFractionDigits:n>=100?0:1})+' '+names[i];
  }
  function time(seconds){
    if(!Number.isFinite(seconds)||seconds<=0)return '';
    if(seconds<1)return '<1 s';
    if(seconds<60)return Math.ceil(seconds)+' s';
    if(seconds<3600)return Math.ceil(seconds/60)+' min';
    if(seconds<86400)return Math.ceil(seconds/360)/10+' h';
    const days=Math.ceil(seconds/8640)/10;
    return fmt(days)+(days===1?' day':' days');
  }
  function speed(rate){
    if(!Number.isFinite(rate)||rate<=0)return '';
    if(rate<0.1)return '1 block / '+time(1/rate);
    return rate.toLocaleString('en-US',{maximumFractionDigits:rate<10?1:0})+' blocks/s';
  }
  function valid(f){
    return f&&typeof f.id==='string'&&f.id&&Object.hasOwn(phases,f.phase)&&count(f.from)&&
      count(f.to)&&f.from<=f.to&&Number.isSafeInteger(f.through)&&f.through>=f.from-1&&f.through<=f.to;
  }

  // Bound memory even when a run processes a million heights. Measure committed
  // deltas only. A reload or new phase must earn a fresh rate, and an idle peer
  // must not leave a fast but outdated forecast on screen.
  function sampler(){
    let points=[],key='',frame;
    function observe(f,now){
      if(!valid(f)){points=[];key='';frame=null;return;}
      const next=JSON.stringify([f.id,f.phase,f.from,f.to]);
      const last=points.at(-1);
      if(next!==key||!last||f.through<last.through||now<last.at||
        count(f.bytes)&&count(last.bytes)&&f.bytes<last.bytes)points=[];
      key=next;frame=f;
      if(f.through===points.at(-1)?.through)return;
      points.push({through:f.through,bytes:f.bytes,at:now});
      while(points.length>2&&(points.length>64||now-points[1].at>90000))points.shift();
    }
    function read(now){
      if(!frame)return null;
      const {from,to,through,phase}=frame;
      const first=points[0],last=points.at(-1);
      const delta=last.through-first.through,elapsed=now-first.at;
      const total=to-from+1,done=through-from+1,left=to-through;
      const waiting=left>0&&now-last.at>30000;
      const rate=elapsed>=750&&delta>0&&!waiting?delta*1000/elapsed:null;
      // Encoded primary bytes include all saved input fields. Prefer recent
      // chunks as block density can change drastically over Bitcoin history.
      let estimate=null,sample=0;
      if(phase==='save'&&count(frame.bytes)&&done&&left){
        const growth=frame.bytes-first.bytes;
        const recent=count(first.bytes)&&delta>0&&growth>0;
        sample=recent?delta:done;
        const more=Math.ceil((recent?growth:frame.bytes)/sample*left);
        if(positive(more))estimate=more;
      }
      return {phase,done,total,left,rate,seconds:rate&&left?left/rate:null,waiting,estimate,sample,
        bytes:phase==='save'&&count(frame.bytes)?frame.bytes:null};
    }
    return {observe,read};
  }

  // Mean public mainnet payload per 50,000 heights through 981,101.
  // Use the most recent band as a projection only. Every actual write
  // accounts for its own payload, directory and temporary space.
  const bodyMeans=[239,956,12565,49225,133508,175959,296791,544633,797531,949385,
    868745,1072675,1128202,1245906,1173673,1515301,1682501,1634544,1548165,1623118];
  function archiveEstimate(bands){
    let bytes=0;
    for(const {from,to} of bands||[]){
      if(!count(from)||!count(to)||to<from)continue;
      for(let lo=from;lo<=to;){
        const i=Math.min(Math.floor(lo/50000),bodyMeans.length-1);
        const hi=i===bodyMeans.length-1?to:Math.min(to,(i+1)*50000-1);
        bytes+=(hi-lo+1)*(bodyMeans[i]+308);
        lo=hi+1;
      }
    }
    return bytes;
  }
  function estimate(plan,stats,space){
    let free=count(space?.index_free_bytes)?space.index_free_bytes:null;
    const limited=positive(space?.index_limit_bytes)&&count(space?.managed_bytes);
    const archive=archiveEstimate(plan?.archive);
    if(archive&&count(space?.blocks_free_bytes))free=Math.min(free??Infinity,space.blocks_free_bytes);
    if(limited){
      const left=Math.max(0,space.index_limit_bytes-space.managed_bytes-(space.reserved_bytes||0));
      free=Math.min(free??Infinity,left);
    }
    const {header_bytes:header,chunk_bytes:chunk,blocks_per_chunk:blocks}=space||{};
    let more=null,detail='';
    if(stats?.estimate!=null||plan?.estimate!=null){
      const {estimate,sample}=stats?.estimate!=null?stats:plan;
      more=estimate;
      detail='Based on '+fmt(sample)+(sample===1?' saved block':' saved blocks')+
        '. Later blocks can be larger. Calculations and indexes use extra space.';
    }else if(positive(archive)){
      more=archive;
      detail='Full blocks only, estimated from historical block sizes. Columns, lookups and temporary writes may need more.';
    }else if(plan?.utxo&&!plan.complete&&!stats?.phase){
      detail='Space depends on how many outputs remain unspent. Allow extra room for undo and temporary database files.';
    }else if(plan?.headers&&positive(plan.remaining)&&positive(header)&&positive(chunk)&&positive(blocks)){
      const receipt=positive(space?.receipt_bytes);
      const size=receipt?Math.ceil(plan.remaining/blocks)*space.receipt_bytes:header*plan.remaining+Math.ceil(plan.remaining/blocks)*chunk;
      if(positive(size))more=size;
      detail=receipt?'Header receipts only. Range details, results and lookup files need extra space.':
        'Header data only. Other saved results and indexes use extra space.';
    }else if(stats?.phase==='verify'){
      detail='Checking previously saved data. This time estimate covers the recheck only.';
    }else if(stats?.phase==='calculate'){
      detail='Time covers this calculation only. Saved results and indexes use extra space.';
    }else if(stats?.phase==='secondary'){
      detail='Time covers this index only. Keys and pointers use extra space.';
    }else if(!plan?.complete&&!stats?.done){
      detail='Storage estimates use the first saved chunks. Larger blocks can change the estimate.';
    }
    const reserve=positive(space?.headroom_bytes)?space.headroom_bytes:MiB;
    const full=positive(space?.max_chunk_bytes)?space.max_chunk_bytes:64*MiB;
    const low=free!=null&&!plan?.complete&&(free<=reserve||more!=null&&more+reserve>free);
    const note=low?(free<=reserve?'Very little index space remains. Free space before continuing.':
      'This estimate exceeds the available space. Free space or select fewer blocks.'):
      !plan?.complete&&free!=null&&free<full+reserve?'Low space. A full chunk may not fit.':'';
    if(limited)detail='Budget '+bytes(space.index_limit_bytes)+' · '+bytes(space.managed_bytes)+' used. '+detail;
    return {free,more,detail,note};
  }

  function meter({doc,node,id,showProgress=true}){
    const panel=node('section',null,'tf-scan-meter');
    panel.id=id;panel.hidden=true;panel.setAttribute('aria-label','Scan estimates');
    const head=node('div',null,'tf-scan-phase'),phase=node('strong'),position=node('span');
    head.append(phase,position);
    const bar=node('progress');bar.setAttribute('aria-label','Current phase');
    const details=node('div',null,'tf-scan-metrics');
    const cell=(name,label)=>{
      const line=node('div',null,'tf-scan-'+name),caption=node('span',label),value=node('strong');
      line.append(caption,value);details.append(line);
      return {line,caption,value};
    };
    const rate=cell('speed','Speed'),left=cell('eta','Time left');
    const disk=cell('free','Free space'),need=cell('need','Est. extra');
    const note=node('small'),alert=node('strong',null,'tf-scan-warning');
    panel.append(head,bar,details,alert,note);
    const sample=sampler(),now=()=>win.performance.now();
    let state={},space=null,timer=0,task=null,checked=false,refreshAt=0;
    const set=(el,text)=>{if(el.textContent!==text)el.textContent=text;};
    function display(){
      if(panel.hidden)return;
      const stats=sample.read(now()),running=stats&&stats.left>0;
      const plan=state.plan,storage=estimate(plan,stats,space);
      const progress=showProgress&&!!stats;
      head.hidden=bar.hidden=!progress;
      if(progress){
        set(phase,phases[stats.phase]);
        set(position,fmt(stats.done)+' / '+fmt(stats.total)+' blocks');
        bar.max=stats.total;bar.value=stats.done;
      }
      rate.line.hidden=left.line.hidden=!running;
      set(rate.value,speed(stats?.rate)||(stats?.waiting?'Waiting':'Measuring…'));
      set(left.value,stats?.seconds?'~'+time(stats.seconds):'—');
      set(disk.caption,positive(space?.index_limit_bytes)?'Room to write':'Free space');
      set(disk.value,storage.free==null&&!checked?'Checking…':bytes(storage.free));
      need.line.hidden=storage.more==null&&stats?.bytes==null;
      set(need.caption,storage.more!=null?'Est. extra':'Saved data');
      set(need.value,storage.more!=null?'~'+bytes(storage.more):bytes(stats?.bytes));
      alert.hidden=!storage.note;set(alert,storage.note);
      note.hidden=!storage.detail;set(note,storage.detail);
      panel.dataset.warning=storage.note?'true':'false';
    }
    async function checkDrive(){
      if(task||now()<refreshAt||panel.hidden||doc.hidden)return;
      const controller=task=new AbortController();
      try{
        const r=await win.fetch('/api/v1/table/space',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.any([controller.signal,AbortSignal.timeout(3500)])});
        const data=r.ok?await r.json():null;
        if(task===controller)space=data;
      }catch{if(task===controller)space=null;}
      finally{
        if(task===controller){
          task=null;checked=true;refreshAt=now()+15000;display();
        }
      }
    }
    function stop(){
      if(timer)win.clearInterval(timer);
      timer=0;panel.hidden=true;task?.abort();task=null;
      space=null;checked=false;refreshAt=0;
    }
    function paint(next){
      state=next;sample.observe(state.scan,now());
      if(!next.visible){if(!panel.hidden)stop();return;}
      panel.hidden=false;
      if(!timer)timer=win.setInterval(()=>{
        if(!panel.isConnected){stop();return;}
        if(!doc.hidden){display();checkDrive();}
      },1000);
      display();checkDrive();
    }
    function summary(){
      const s=sample.read(now());
      return s&&s.seconds?[phases[s.phase],speed(s.rate),'~'+time(s.seconds)+' left in this phase'].join(' · '):'';
    }
    function label(){
      const s=sample.read(now());
      if(!s||!s.left)return '';
      return phases[s.phase]+' · '+Math.floor(100*s.done/s.total)+'%';
    }
    return {panel,paint,stop,summary,label};
  }
  win.GatewayTableScanProgress={sampler,estimate,meter,bytes,time,speed};
})(typeof window==='undefined'?globalThis:window);
