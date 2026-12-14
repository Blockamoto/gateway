'use strict';
// A workbook is local to a browser. A verified column is local to a Gateway
// profile, shared by any workbook that contains the exact same definition.
(function(host){
  const path='/api/v1/table/block-hashes',maxRows=4096;
  const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const valid=(a,b)=>height(a)&&height(b)&&b>=a&&b-a<maxRows;
  const count=n=>n.toLocaleString('en-US');
  const range=(from,to)=>from===to?'Block '+count(from):'Blocks '+count(from)+'–'+count(to);
  const reason=e=>String(e?.message||e).slice(0,400);
  const same=(a,b)=>a?.scope===b.scope&&a.source===b.source&&a.fingerprint===b.fingerprint;

  function createClient({expressions,runtime,columns,source,fetch}){
    // Isolate the field dependency graph. A different formula on another row
    // level, or even a throwing custom function, cannot invalidate this column.
    const plan=host.GatewayExpressions.compile({columns,formulas:[source]});
    const field=plan.fields[0];
    function decode(data){
      const {state,from,to,source,fingerprint,rows,revision}=data||{};
      if(state==='empty'&&revision==='')return {state,revision,rows:[]};
      if(['damaged','stale','unavailable'].includes(state))
        return {state,revision:hash(revision)?revision:null,message:data.message,rows:[]};
      if(state!=='ready'||!hash(revision))throw Error('Unexpected field index response. Check the saved range again.');
      if(data.network!=='mainnet'||data.runtime!==runtime||data.expressions!==expressions||
          source!==field.source||fingerprint!==field.fingerprint)
        return {state:'stale',revision,message:'The saved definition or runtime has changed. Rebuild this field to use it.',rows:[]};
      if(!valid(from,to)||!Array.isArray(rows)||rows.length!==to-from+1||
          rows.some((row,i)=>row?.height!==from+i||!hash(row.value)))
        return {state:'damaged',revision,message:'The saved rows are incomplete or out of order.',rows:[]};
      return data;
    }
    async function request(url,signal,body){
      const options={cache:'no-store',credentials:'same-origin',signal:AbortSignal.any([signal,AbortSignal.timeout(30000)])};
      if(body)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
      const res=await fetch(url,options);
      const data=await res.json();
      if(!res.ok)throw Error(data?.error||'Unable to check this field. Try again.');
      return data;
    }
    async function read(signal){
      return decode(await request(path,signal));
    }
    async function build(from,to,previous,signal,progress,committing,marks){
      if(!valid(from,to))throw Error('Choose 1–4,096 consecutive block heights.');
      if(previous!==''&&!hash(previous))throw Error('Check the saved index before continuing.');
      const rows=[];
      for(let start=from;start<=to;start+=200){
        const end=Math.min(start+199,to);
        const params=new URLSearchParams({from:start,to:end,limit:end-start+1,sort:'height',order:'asc',formula_data:1});
        const page=await request('/api/v1/table/blocks?'+params,signal);
        if(!Array.isArray(page?.rows)||page.rows.length!==end-start+1)
          throw Error('Missing headers in '+range(start,end).toLowerCase()+'. Choose an available range or sync headers.');
        for(const [i,row] of page.rows.entries()){
          if(row?.height!==start+i||typeof row.header_hex!=='string'||!/^[a-f0-9]{160}$/i.test(row.header_hex))
            throw Error('Complete header bytes are unavailable at block '+count(start+i)+'.');
          const value=plan.evaluate('blocks',{header_hex:row.header_hex},{position:row.height})[field.name];
          if(!hash(value)||value!==row.block_hash)
            throw Error('The calculated hash disagrees with the selected chain at block '+count(row.height)+'.');
          if(row.height===from&&marks?.in_hash&&marks.in_hash!==value||
             row.height===to&&marks?.out_hash&&marks.out_hash!==value)
            throw Error('A Timeline marker belongs to a different block. Reset the marks and try again.');
          rows.push({height:row.height,value});
        }
        progress(rows.length,to-from+1);
      }
      signal.throwIfAborted();
      committing();
      const result=decode(await request(path,signal,{from,to,previous,rows,source:field.source,fingerprint:field.fingerprint}));
      if(result.state!=='ready'||result.from!==from||result.to!==to||
          rows.some((row,i)=>row.value!==result.rows[i].value))
        throw Error('The returned index differs from this run. Check its saved range again.');
      return result;
    }
    return {field,read,build};
  }

  function mount({doc,tools,node,button,id,dialog,expressions,runtime,columns,source,recipe,add,inspect,message,workbook}){
    const win=doc.defaultView;
    const client=createClient({expressions,runtime,columns,source,fetch:win.fetch.bind(win)});
    const field=client.field;
    const included=()=>recipe().fields.some(f=>same(f,field));
    const panel=dialog('Field index','index-dialog');
    const downloads=host.GatewayTableDownload.mount({doc,dialog,id,node,button,message,markedRange:()=>timeline?.markedRange?.()});
    const openButton=button('index','Index',()=>open(),'Field index');
    openButton.setAttribute('aria-haspopup','dialog');
    openButton.setAttribute('aria-controls',panel.id);
    openButton.setAttribute('aria-expanded','false');
    panel.addEventListener('toggle',()=>openButton.setAttribute('aria-expanded',String(panel.open)));
    tools.append(openButton);
    const close=panel.querySelector('.tf-close');
    const formula=node('code',field.source,'tf-index-formula');
    const intro=node('p','','tf-description');
    const addField=button('index-add','Add to recipe',()=>{
      try{add();sync();}
      catch(error){notify(reason(error),true);}
    });
    const head=node('div',null,'tf-index-head');
    head.append(node('strong','Blocks'),node('span','/'),node('strong',field.name),addField);
    const form=node('form',null,'tf-index-form');
    let marks=null;
    const useMarks=button('index-marks','Use Timeline range',()=>{
      const selected=timeline?.markedRange?.();
      if(!selected?.valid||!valid(selected.in,selected.out)){
        notify('Set In and Out on the Timeline within 4,096 consecutive blocks.',true);return;
      }
      start.value=String(selected.in);end.value=String(selected.out);
      changed();marks=selected;
    },'Use the marked block heights, including both ends');
    const viewRange=button('index-view','Show on Timeline',()=>{
      if(reader||run||current.state!=='ready')return;
      panel.close();timeline?.viewRange?.(current.from,current.to);
    });
    head.append(useMarks);
    const input=(key,label,value)=>{
      const el=id(node('input'),'index-'+key,label);
      el.type='text';el.inputMode='numeric';el.maxLength=10;el.value=value;
      const group=node('label',null,'tf-index-bound');
      group.append(node('span',label),el);form.append(group);
      return el;
    };
    const start=input('from','From block','0'),end=input('to','Through block','1');
    const save=button('index-save','Save range',()=>startRun(false),null,'tf-primary');
    form.append(save);
    form.onsubmit=e=>{e.preventDefault();startRun(false);};
    const hint=node('p',null,'tf-description');
    const confirmation=node('div',null,'tf-index-confirm'),warning=node('span');
    const cancelReplace=button(null,'Cancel',()=>{confirmation.hidden=true;save.focus();});
    const confirm=button('index-confirm','Replace saved range',()=>startRun(true));
    confirmation.append(warning,cancelReplace,confirm);
    const status=id(node('div',null,'tf-status'),'index-message');
    status.setAttribute('role','status');
    const notify=(text='',error=false)=>message(text,error,status);
    const progress=node('progress');progress.setAttribute('aria-label','Calculated block hashes');
    const cancel=button('index-cancel','Cancel run',()=>run?.abort());
    const meter=node('div',null,'tf-index-meter');meter.append(progress,cancel);
    const summary=node('div',null,'tf-index-summary');
    const caption=id(node('strong'),'index-coverage');
    const check=button('index-refresh','Check again',()=>refresh());
    const exportHashes=button('index-export','Export range',()=>{
      const data=current;
      if(data.state!=='ready'||run||reader)return;
      const {from,to,revision}=data;
      downloads.open({kind:'Block hash',from,to,revision,scope:'block_hash',scopes:[['block_hash','Block hashes']],
        metadata:{formula:field.source,formula_fingerprint:field.fingerprint},
        gaps:(_,a,b)=>host.GatewayTableExport.coverage({from:a,to:b,spans:[{from,to}]}).map(r=>range(r.from,r.to)),
        async check(signal){
          const now=await client.read(signal);
          if(now.state!=='ready'||now.revision!==revision)throw Error('Saved hashes changed. Check the range again.');
        },
        async rows({from:a,to:b}){
          return data.rows.slice(a-from,b-from+1).map(({height,value})=>({height,block_hash:value}));
        }});
    });
    summary.append(caption,viewRange,check,exportHashes);
    const table=node('table',null,'tf-index-values');
    table.setAttribute('aria-label','Verified saved block hashes');
    const sort=button('index-sort','Height ↑',()=>{desc=!desc;page=0;paintRows();},'Reverse saved block order');
    const heading=table.createTHead().insertRow();
    const first=node('th');first.append(sort);heading.append(first,node('th','Saved block hash'));
    const body=id(table.createTBody(),'index-rows');
    const prev=button('index-prev','Previous',()=>{page--;paintRows();});
    const next=button('index-next','Next',()=>{page++;paintRows();});
    const pages=node('div',null,'tf-index-pages'),counter=node('span');
    pages.append(counter,prev,next);
    const details=node('details',null,'tf-help');
    const identity=node('div',null,'tf-info');
    details.append(node('summary','Verification details'),identity);
    const tabs=node('div',null,'tf-index-tabs');
    const primary=node('section',null,'tf-index-page');
    const tab=button('index-hashes','Block hash',()=>activate(false));
    tabs.append(tab);
    primary.append(head,formula,intro,form,hint,confirmation,meter,status,summary,table,pages,details);
    panel.append(tabs,primary);
    const other=host.GatewayTableSources?.mount({
      doc,button,node,id,panel,tabs,message,workbook,downloads,
      activate:(calculating=false)=>activate(true,calculating),open:()=>open(true),
      closePanel:()=>panel.close(),
      markedRange:()=>timeline?.markedRange?.(),viewRange:(a,b)=>timeline?.viewRange?.(a,b),
      reveal:row=>timeline?.reveal(row),onChange:()=>{tab.disabled=!!other?.saving();drawTrack();}
    });
    tabs.hidden=!other;
    function activate(sources,calculating=false){
      if(run||other?.saving())return;
      primary.hidden=!!sources;
      panel.dataset.section=calculating?.long?'long':calculating?'calculate':sources?'data':'hash';
      tab.setAttribute('aria-pressed',String(!sources));
      other?.show(sources,calculating);
    }

    const pageSize=8;
    let page=0,desc=false,reader=null,run=null,writing=false;
    let current={state:'loading',rows:[]},timeline=null,selected=null,dirty=false,expected=null;
    function markHash(cell){
      const n=Number(cell.dataset.savedHeight);
      const saved=current.state==='ready'&&n>=current.from&&n<=current.to&&
        current.rows[n-current.from]?.value===cell.dataset.selectedHash;
      const note=' · Saved and verified in this profile';
      cell.toggleAttribute('data-saved-hash',saved);
      if(saved&&!cell.title.endsWith(note))cell.title+=note;
      if(!saved&&cell.title.endsWith(note))cell.title=cell.title.slice(0,-note.length);
    }
    function drawTrack(){
      for(const cell of doc.querySelectorAll('td[data-saved-height]'))markHash(cell);
      timeline?.update({book:recipe(),field,current,selected,savedSources:other?.saved(),runs:other?.runs()||[],segments:other?.tracks()||[]});
    }
    function paintRows(){
      const {rows,state}=current;
      body.replaceChildren();
      table.hidden=pages.hidden=details.hidden=!!run||!!reader||state!=='ready';
      if(table.hidden){identity.textContent='';return;}
      const begin=page*pageSize,stop=Math.min(rows.length,begin+pageSize);
      sort.textContent=desc?'Height ↓':'Height ↑';
      first.setAttribute('aria-sort',desc?'descending':'ascending');
      for(let i=begin;i<stop;i++){
        const {height,value}=rows[desc?rows.length-1-i:i];
        const tr=body.insertRow();
        const visit=button(null,count(height),()=>{
          if(reader||run||current.rows!==rows)return;
          panel.close();
          timeline?.reveal({height,block_hash:value});
        },'Show block '+height+' in Table');
        tr.insertCell().append(visit);tr.insertCell().textContent=value;
      }
      pages.hidden=rows.length<=pageSize;
      counter.textContent=count(begin+1)+'–'+count(stop)+' of '+count(rows.length);
      prev.disabled=!begin;next.disabled=stop===rows.length;
      identity.textContent=['Mainnet · '+count(current.bytes)+' bytes on disk',
        'Formula fingerprint · '+field.fingerprint,'Saved revision · '+current.revision,
        'Runtime · '+expressions+' / '+runtime].join('\n');
    }
    function bounds(){
      const parse=s=>/^(0|[1-9]\d{0,9})$/.test(s.trim())?Number(s):NaN;
      const a=parse(start.value),b=parse(end.value);
      return valid(a,b)?{from:a,to:b}:null;
    }
    function sync(){
      const {state,rows,from,to}=current;
      const locked=!!reader||!!run,active=included(),choice=bounds();
      const ready=state==='ready';
      panel.dataset.state=run?'running':reader?'checking':state;
      openButton.dataset.indexState=state;
      openButton.title=ready?'Field index · '+range(from,to)+' verified':'Field index';
      useMarks.hidden=!active;useMarks.disabled=locked;
      exportHashes.hidden=viewRange.hidden=!ready||locked;
      other?.lock(!!run);
      addField.hidden=active;
      addField.disabled=locked;
      intro.textContent=active?'Save calculated values to this Gateway profile. The value is checked against each selected header.':
        'This preview can index the standard Block hash formula. Add it to the current recipe to save a range.';
      form.hidden=hint.hidden=!active;
      hint.textContent=choice?count(choice.to-choice.from+1)+' headers · Up to 4,096 per run. No block bodies needed.':
        'Use whole heights from 0 upwards, in order, up to 4,096 blocks per run.';
      start.disabled=end.disabled=!!run;
      save.disabled=!active||locked||!choice||current.revision==null;
      save.textContent=state==='empty'?'Save range':ready?'Update range…':'Rebuild…';
      check.disabled=locked;
      close.disabled=writing||!!other?.saving();
      cancel.hidden=writing;
      meter.hidden=!run;
      caption.textContent=reader?'Checking saved values…':
        ready?range(from,to)+' · '+count(rows.length)+' verified':
        ({empty:'No saved values',damaged:'Damaged index',stale:'Out of date',unavailable:'Unavailable',loading:'Checking saved values…'})[state];
    }
    function update(data,reset=false){
      if(data.revision!==current.revision||reset)page=0;
      current=data;
      confirmation.hidden=true;expected=null;
      if(!dirty&&data.state==='ready'){
        start.value=String(data.from);end.value=String(data.to);
      }
      sync();paintRows();drawTrack();
    }
    async function refresh(reset=false){
      if(run)return;
      reader?.abort();
      const ctrl=reader=new AbortController();
      // A failed check must never leave the last good rows in the dialog.
      current={state:'loading',rows:[],revision:current.revision};
      confirmation.hidden=true;expected=null;
      sync();paintRows();drawTrack();notify();
      let data;
      try{data=await client.read(ctrl.signal);}
      catch(e){data={state:'unavailable',message:reason(e),rows:[]};}
      if(ctrl!==reader)return;
      reader=null;
      update(data,reset);
      if(data.state!=='ready'&&data.state!=='empty')notify(data.message||'Saved values could not be verified.',true);
    }
    function open(sources=false,calculation=null){
      if(!panel.open){
        marks=null;
        activate(sources===true,calculation);
        dirty=false;page=0;desc=false;details.open=false;
        start.value='0';end.value='1';
        panel.showModal();
      }
      refresh(true);
    }
    function changed(){
      dirty=true;marks=null;confirmation.hidden=true;expected=null;
      if(current.state==='ready'||current.state==='empty')notify();
      sync();
    }
    start.oninput=end.oninput=changed;
    panel.oncancel=e=>{if(writing||other?.saving())e.preventDefault();};
    panel.onclose=()=>{if(!writing)run?.abort();other?.suspend();};
    async function startRun(replace){
      const choice=bounds(),previous=current.revision;
      if(run||reader||!included()||!choice||previous==null)return;
      const {from,to}=choice;
      if(previous&&(!replace||expected?.revision!==previous||expected.from!==from||expected.to!==to)){
        expected={revision:previous,from,to};
        const old=current.state==='ready'?range(current.from,current.to).toLowerCase():'the existing index';
        warning.textContent='Replace '+old+' with '+range(from,to).toLowerCase()+'? This replaces the entire saved range in this profile.';
        confirmation.hidden=false;cancelReplace.focus();return;
      }
      confirmation.hidden=true;expected=null;
      const ctrl=run=new AbortController();
      progress.max=to-from+1;progress.value=0;
      current={state:'loading',rows:[],revision:previous};
      sync();paintRows();drawTrack();notify('Checking local headers…');
      let result,error,posted=false;
      try{
        result=await client.build(from,to,previous,ctrl.signal,(n,total)=>{
          progress.value=n;
          notify('Calculated '+count(n)+' of '+count(total)+' hashes');
        },()=>{
          writing=posted=true;
          sync();notify('Verifying and saving…');
        },marks);
      }catch(e){error=e;}
      run=null;writing=false;
      if(result){
        dirty=false;update(result,true);
        channel?.postMessage('saved');
        notify('Saved and verified on this device.');
        timeline?.show(field);
        if(invalidated){invalidated=false;refresh();}
        return;
      }
      // Another client may have saved a new revision while this one ran.
      // Never retry the write automatically, even after a lost response.
      invalidated=false;
      await refresh();
      if(!run&&!reader)notify(ctrl.signal.aborted&&!posted?'Run cancelled before saving.':
        reason(error)+(posted?' Check the saved range before retrying.':''),!ctrl.signal.aborted);
    }

    // All windows for the same running profile share one published result.
    // Only send an invalidation. Each viewer must verify the file itself.
    const channel=win.BroadcastChannel?new win.BroadcastChannel('gateway.table.saved-fields.v1'):null;
    let invalidated=false;
    function invalidate(){
      other?.refresh();
      if(run){invalidated=true;return;}
      refresh();
    }
    if(channel)channel.onmessage=invalidate;
    doc.addEventListener('visibilitychange',()=>{
      if(!doc.hidden)invalidate();
    });
    win.addEventListener('pageshow',event=>{if(event.persisted)invalidate();});
    return {
      open,refresh,markHash,
      find(text){
        open(true);
        other?.find(text);
      },
      connect(layout){
        timeline=timelineTracks(layout,{doc,node,button,open,inspect});
        drawTrack();
        other?.refresh();refresh();
      },
      workChanged(focus){
        // A custom expression named Block hash must never inherit coverage.
        selected=focus;
        sync();drawTrack();
        if(focus)timeline?.show(focus);
      },
      draw(){timeline?.draw();},
      chainChanged:invalidate
    };
  }

  // Mirror the open workbook without registering it as a legacy job. A local
  // browser formula can render a page but cannot assert coverage on the chain.
  function timelineTracks({host,drawLane,redraw,expand,reveal,showTable,markedRange,viewRange},{doc,node,button,open,inspect}){
    const titles=host.ownerDocument.defaultView.GatewayBitcoinSheet.titles;
    const key=f=>f.scope+':'+f.name.toLowerCase();
    let expanded=true,previousSize=0,hashLane,sourceLane,group,fields,savedLanes=[];
    function draw(){
      if(host.closest('[hidden]'))return;
      for(const track of [hashLane,sourceLane,...savedLanes])if(track)drawLane(track.canvas,track.definition);
    }
    function show(field){
      if(!fields)return;
      const target=fields.get(key(field));
      if(!target)return;
      if(group&&!expanded)group.click();
      expand();
      target.scrollIntoView({block:'nearest',inline:'nearest'});
    }
    function update({book,field,current,selected,savedSources,runs,segments}){
      const saved=!!current.revision;
      const rows=book.fields.map(f=>({f,standard:same(f,field)}));
      const detached=saved&&!rows.some(r=>r.standard);
      const focused=doc.activeElement;
      const restore=host.contains(focused)?focused.closest('[data-table-field]')?.dataset.tableField:null;
      host.replaceChildren();
      fields=new Map();hashLane=sourceLane=group=null;
      savedLanes=[];
      host.hidden=!rows.length&&!detached&&!savedSources&&!runs.length&&!segments.length;
      if(host.hidden){previousSize=0;redraw();return;}
      const addRow=({f,standard},parent,isDetached=false)=>{
        const tr=node('div',null,'presentation-row tf-track');
        tr.dataset.tableField=isDetached?'saved:'+key(f):key(f);
        const title=node('div',null,'presentation-heading');
        const label=button(null,f.name,()=>{
          showTable();
          if(isDetached)open();
          else inspect(f);
        },(isDetached?'Inspect saved ':'Inspect formula for ')+titles[f.scope]+' · '+f.name,'tf-track-name');
        const scope=node('small',isDetached?'Profile':titles[f.scope]);
        const lane=node('div',null,'presentation-lane');
        title.append(label,scope);
        tr.append(title,lane);
        parent.append(tr);
        if(!isDetached){
          fields.set(key(f),tr);
          if(selected&&key(f)===key(selected))tr.dataset.selected='true';
        }
        if(standard){
          const {state,from,to}=current;
          tr.dataset.state=state;
          const ready=state==='ready';
          const status=ready?count(from)+'–'+count(to):
            ({empty:'Index…',loading:'Checking…',damaged:'Damaged',stale:'Stale',unavailable:'Unavailable'})[state];
          const manage=button(null,status,open,ready?'Verified saved '+range(from,to).toLowerCase()+'. Open field index':'Open Block hash index','tf-track-manage');
          title.append(manage);
          if(ready){
            const canvas=node('canvas');
            canvas.setAttribute('role','img');lane.append(canvas);
            hashLane={canvas,definition:{id:'table.block_hash',name:f.name,savedRecipe:true,
              coverage:[{start_height:from,end_height:to}]}};
            return;
          }
        }
        const match=!isDetached&&runs.find(r=>r.covered&&r.mode==='fields'&&r.book===book.fingerprint);
        if(match&&!standard){
          const view=()=>{showTable();open(true,match.id);};
          title.append(button(null,match.title,view,'Inspect saved calculation','tf-track-manage'));
          const canvas=node('canvas');canvas.setAttribute('role','img');lane.append(canvas);
          savedLanes.push({canvas,definition:{id:'table.workbook.'+key(f),name:f.name,savedRecipe:true,
            coverage:[{start_height:match.from,end_height:match.to}]}});
          return;
        }
        const hint=node('span',standard?'No verified range':'Loaded rows only');
        hint.title=standard?'Index a range to verify this field.':'Use Index, then Calculate to save this recipe over a range.';
        lane.append(hint);
      };
      if(savedSources){
        const tr=node('div',null,'presentation-row tf-track');
        tr.dataset.tableSourceTrack='bitcoin';tr.dataset.state=savedSources.state;
        const title=node('div',null,'presentation-heading');
        const view=()=>{showTable();open(true);};
        const label=button(null,'Bitcoin fields',view,'Inspect saved Bitcoin data','tf-track-name');
        title.append(label,button(null,savedSources.title,view,savedSources.tip,'tf-track-manage'));
        const lane=node('div',null,'presentation-lane');
        tr.append(title,lane);host.append(tr);
        if(savedSources.ranges.length){
          const canvas=node('canvas');canvas.setAttribute('role','img');lane.append(canvas);
          sourceLane={canvas,definition:{id:'table.sources',name:'Bitcoin fields',savedRecipe:true,
            coverage:savedSources.ranges.map(r=>({start_height:r.from,end_height:r.to}))}};
        }else lane.append(node('span','No verified range'));
      }
      for(const run of segments){
        const tr=node('div',null,'presentation-row tf-track');
        tr.dataset.tableSegment=run.id;tr.dataset.state=run.state;
        const title=node('div',null,'presentation-heading');
        const lane=node('div',null,'presentation-lane');
        const view=()=>{showTable();open(true,{long:true,id:run.id});};
        const hasPrefix=run.verified_through>=run.from&&!['stale','damaged','unavailable'].includes(run.state);
        const status=({blocked:'Gap',resume:'Recheck',damaged:'Damaged',stale:'Stale',unavailable:'Unavailable'})[run.state]||
          (hasPrefix?count(run.from)+'–'+count(run.verified_through):'Continue');
        const tip=run.name+(hasPrefix?' · Checked through '+count(run.verified_through):' · No verified range');
        title.append(button(null,run.name,view,tip,'tf-track-name'),button(null,status,view,tip,'tf-track-manage'));
        if(hasPrefix){
          const canvas=node('canvas');canvas.setAttribute('role','img');lane.append(canvas);
          savedLanes.push({canvas,definition:{id:'table.run.'+run.id,name:run.name,savedRecipe:true,
            coverage:[{start_height:run.from,end_height:run.verified_through}]}});
        }else lane.append(node('span','No verified range'));
        tr.append(title,lane);host.append(tr);
      }
      for(const r of runs){
        const tr=node('div',null,'presentation-row tf-track');
        tr.dataset.tableRun=r.id;tr.dataset.state=r.covered?'ready':'stale';
        const title=node('div',null,'presentation-heading');
        const view=()=>{showTable();open(true,r.id);};
        const description=(r.verified?'Verified':r.covered?'Saved · replay to verify':'Unavailable')+' · '+r.name;
        title.append(button(null,r.name,view,description,'tf-track-name'),button(null,r.title,view,description,'tf-track-manage'));
        const lane=node('div',null,'presentation-lane');
        tr.append(title,lane);host.append(tr);
        if(r.covered){
          const canvas=node('canvas');canvas.setAttribute('role','img');lane.append(canvas);
          savedLanes.push({canvas,definition:{id:'table.run.'+r.id,name:r.name,savedRecipe:true,
            coverage:[{start_height:r.from,end_height:r.to}]}});
        }else lane.append(node('span','Source or rules changed'));
      }
      if(detached)addRow({f:field,standard:true},host,true);
      const items=node('div');
      if(rows.length>1){
        if(previousSize<2||previousSize<=5&&rows.length>5)expanded=rows.length<=5;
        const summary=node('div',null,'presentation-row tf-track-group');
        const title=node('div',null,'presentation-heading');
        group=button(null,book.name==='Untitled recipe'?'Table fields':book.name,()=>{
          expanded=!expanded;
          items.hidden=!expanded;
          group.setAttribute('aria-expanded',String(expanded));
          redraw();
        },'Show or hide fields in '+book.name);
        group.setAttribute('aria-expanded',String(expanded));items.hidden=!expanded;
        title.append(group,node('small',rows.length+' fields'));
        const caption=node('div',null,'presentation-lane');
        caption.append(node('span',rows.some(r=>r.standard)&&current.state==='ready'?'1 field indexed':'Current recipe'));
        summary.append(title,caption);host.append(summary);
      }
      previousSize=rows.length;
      host.append(items);
      for(const row of rows)addRow(row,items);
      if(restore)fields.get(restore)?.querySelector('button')?.focus({preventScroll:true});
      redraw();
    }
    return {draw,show,update,reveal,markedRange,viewRange};
  }
  host.GatewayTableIndex={createClient,mount};
})(typeof window==='undefined'?globalThis:window);
