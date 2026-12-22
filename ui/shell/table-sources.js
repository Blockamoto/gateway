'use strict';
// Portable, verified Bitcoin fields live in a profile. Only the selection
// and paging controls live in the browser. Reads always pin one revision.
(function(host){
  const kinds=[
    ['header','Headers'],['block','Raw blocks'],['transactions','Transactions'],
    ['inputs','Inputs'],['outputs','Outputs'],['value_sats','Amounts'],
    ['script_pubkey','Locking scripts'],['script_sig','Input scripts'],
    ['witnesses','Witness items'],['operations','Instructions']
  ];
  const requires={inputs:'transactions',outputs:'transactions',value_sats:'outputs',
    script_pubkey:'outputs',script_sig:'inputs',witnesses:'inputs'};
  const scopes=kinds.filter(([key])=>!['value_sats','script_pubkey','script_sig'].includes(key));
  const scripts=['script_sig','script_pubkey','witnesses'];
  const path='/api/v1/table/bitcoin-fields';
  const format=n=>n.toLocaleString('en-US');
  const valid=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const parse=s=>/^(0|[1-9]\d{0,9})$/.test(s.trim())?Number(s):NaN;
  const range=(from,to)=>from===to?format(from):format(from)+'–'+format(to);
  const hash=h=>typeof h==='string'&&/^[a-f0-9]{64}$/.test(h);
  const error=e=>String(e?.message||e).slice(0,350);
  const known=data=>data?.state==='ready'||data?.state==='partial';

  function validate(data){
    if(!data||!['empty','stale','unavailable','damaged','ready','partial'].includes(data.state))
      throw Error('Unexpected Bitcoin field response.');
    if(!known(data))return {state:data.state,message:data.message,
      revision:data.state==='empty'?'':hash(data.revision)?data.revision:null};
    const {revision,network,from,to,fields,coverage=[],gaps=[]}=data;
    if(!hash(revision)||network!=='mainnet'||!valid(from)||!valid(to)||to<from||to-from>=512||
        !Array.isArray(fields)||!fields.includes('header')||!Array.isArray(coverage)||!Array.isArray(gaps))
      throw Error('Invalid saved Bitcoin field identity.');
    if(fields.some(k=>!kinds.some(([name])=>name===k)||requires[k]&&!fields.includes(requires[k]))||
       fields.includes('operations')&&!scripts.some(k=>fields.includes(k)))
      throw Error('The saved field selection is incomplete.');
    let next=from;
    for(const r of [...coverage,...gaps].sort((a,b)=>a.from-b.from)){
      if(r?.from!==next||!valid(r.to)||r.to<r.from||r.to>to)throw Error('Invalid coverage boundaries.');
      next=r.to+1;
    }
    if(next!==to+1||(data.state==='ready')!==!gaps.length)
      throw Error('The saved coverage has gaps or overlaps.');
    return data;
  }

  function mount({doc,node,button,id,tabs,panel,message,workbook,downloads,activate,open,closePanel,markedRange,viewRange,reveal,onChange}){
    const win=doc.defaultView, close=panel.querySelector('.tf-close');
    const tab=button('source-tab','Bitcoin data',()=>activate(false));
    const page=node('section',null,'tf-index-page');
    page.hidden=true;tabs.append(tab);panel.append(page);
    const description=(s)=>node('p',s,'tf-description');
    const heading=node('div',null,'tf-index-head');
    const all=button('source-all','All fields',()=>choose(kinds.map(([k])=>k)));
    const none=button('source-reset','Headers only',()=>choose(['header']));
    heading.append(node('strong','Save source fields'),none,all);
    const controls=node('fieldset',null,'tf-source-choices');
    controls.setAttribute('aria-label','Bitcoin fields to keep');
    const choices={};
    for(const [key,label] of kinds){
      const box=id(node('input'),'source-'+key);
      box.type='checkbox';
      const item=node('label');item.append(box,node('span',label));controls.append(item);
      choices[key]=box;
      box.onchange=()=>{
        const enable=k=>{choices[k].checked=true;if(requires[k])enable(requires[k]);};
        const disable=k=>{
          choices[k].checked=false;
          for(const [child,parent] of Object.entries(requires))if(parent===k)disable(child);
        };
        if(box.checked)enable(key);else disable(key);
        if(!scripts.some(k=>choices[k].checked))disable('operations');
        changed();
      };
    }
    const selected=()=>Object.keys(choices).filter(k=>choices[k].checked);
    const bounds=node('form',null,'tf-index-form');
    const input=(key,name,initial='')=>{
      const el=id(node('input'),'source-'+key,name);
      el.type='text';el.inputMode='numeric';el.value=initial;
      el.maxLength=10;el.autocomplete='off';return el;
    };
    const from=input('from','From block','0'),to=input('to','Through block','1');
    const bound=(el,label)=>{const wrap=node('label',null,'tf-index-bound');wrap.append(node('span',label),el);return wrap;};
    const save=button('source-save','Save range',()=>build(false),null,'tf-primary');
    bounds.append(bound(from,'From block'),bound(to,'Through block'),save);
    bounds.onsubmit=e=>{e.preventDefault();build(false);};
    const mark=button('source-marks','Use Timeline range',()=>{
      const marks=markedRange();
      if(!marks?.valid||!valid(marks.in)||!valid(marks.out)||marks.out<marks.in||marks.out-marks.in>=512)
        return notify('Set In and Out within 512 consecutive blocks.',true);
      from.value=String(marks.in);to.value=String(marks.out);changed();anchors=marks;
    });
    const hint=description('');const options=node('div',null,'tf-index-head');
    options.append(hint,mark);
    const confirmation=node('div',null,'tf-index-confirm'),warning=node('span');
    confirmation.append(warning,button(null,'Cancel',()=>{confirmation.hidden=true;save.focus();}),
      button('source-confirm','Replace saved data',()=>build(true)));
    const status=id(node('div',null,'tf-status'),'source-message');
    status.setAttribute('role','status');
    const notify=(msg='',bad=false)=>message(msg,bad,status);
    const summary=node('div',null,'tf-index-summary');
    const coverage=id(node('strong'),'source-coverage');
    const locate=button('source-view','Show on Timeline',()=>{
      if(!ready())return;
      closePanel();viewRange(current.from,current.to);
    });
    const recheck=button('source-refresh','Check again',()=>refresh());
    const exportData=button('source-export','Export range',()=>{
      if(!ready())return;
      const data=current;
      const target=host.GatewayTableDownload.bitcoinSource(data,scope.value);
      target.repair=()=>{
        if(!ready()||current.revision!==data.revision)return;
        change.value='backfill';changed();
        coverageDetails.open=true;
        notify('Select the required fields and enter the missing heights. Fill in fields keeps the remaining data.');
        from.focus();
      };
      downloads.open(target);
    });
    summary.append(coverage,locate,recheck,exportData);
    const detail=description('');
    const results=node('section',null,'tf-source-results');
    const browse=node('form',null,'tf-source-search');
    const scope=id(node('select'),'source-scope','Saved rows');
    const query=input('query','Look up saved transaction or outpoint');
    query.maxLength=75;query.inputMode='text';query.spellcheck=false;query.placeholder='TXID or TXID:output';
    const search=button('source-search','Find',()=>searchFor(query.value));
    browse.onsubmit=e=>{e.preventDefault();search.click();};
    scope.onchange=()=>{query.value='';readRows({scope:scope.value});};
    browse.append(scope,query,search);
    const summaryText=description('');
    const viewport=node('div',null,'tf-source-scroll');
    viewport.tabIndex=0;viewport.setAttribute('aria-label','Saved Bitcoin data');
    const grid=id(node('table',null,'tf-source-grid'),'source-grid');
    viewport.append(grid);
    const nav=node('div',null,'tf-index-pages');
    const back=button('source-prev','Previous',()=>readRows(filters,Math.max(0,pageOffset-10)));
    const next=button('source-next','Next',()=>readRows(filters,pageOffset+grid.tBodies[0].rows.length));
    const pageLabel=node('span');nav.append(pageLabel,back,next);
    const restore=button('source-back','Browse fields',()=>{query.value='';readRows({scope:scope.value});});
    results.append(browse,summaryText,restore,viewport,nav);
    const change=id(node('select'),'source-mode','How to update the saved range');
    for(const [value,title] of [['replace','Replace saved range'],['backfill','Fill in fields · keep other heights']]){
      const item=node('option',title);item.value=value;change.append(item);
    }
    change.onchange=()=>changed();
    const coverageDetails=node('details',null,'tf-help'),ranges=node('dl',null,'tf-field-coverage');
    coverageDetails.append(node('summary','Coverage by field'),ranges);
    page.append(heading,controls,change,bounds,options,confirmation,status,summary,detail,coverageDetails,results);

    let pendingRun=null,secondary=null;
    const calc=host.GatewayTableCalculations.mount({doc,node,button,id,tabs,panel,message,workbook,downloads,
      refresh:()=>refresh(),
      change:()=>{
        if(pendingRun&&calc.runs.tracks().some(track=>track.id===pendingRun)){
          const target=pendingRun;pendingRun=null;calc.runs.select(target);
        }
        onChange();
      },
      lock:saving=>{segmentTab.disabled=tab.disabled=close.disabled=saving;calc.lock(saving);secondary?.lock(saving);onChange();},
      activate:()=>activate(true)});
    const segments=host.GatewayTableSegments.mount({doc,node,button,id,tabs,panel,message,indexTabs:workbook.indexTabs,
      fields:selected,markedRange,change:()=>{calc.setLongRuns(segments.catalogue());onChange();},show:()=>activate({long:true}),
      lock:flag=>{tab.disabled=close.disabled=flag;calc.lock(flag);secondary?.lock(flag);onChange();}});
    const segmentTab=tabs.querySelector('#tf-segment-tab');
    const segmentPage=panel.querySelector('#tf-segment-page');
    const calculateRun=button('segment-calculate','Calculate',()=>{
      const row=segments.getCurrent();
      if(row?.state!=='ready'||segments.locked())return;
      activate(true);calc.choose(row.id);
    },'Calculate using this verified long run','tf-primary');
    const exportRun=button('segment-export','Export range',()=>{
      const row=segments.getCurrent();
      if(!row||segments.locked()||row.verified_through<row.from||['stale','damaged','unavailable'].includes(row.state))return;
      downloads.open(host.GatewayTableDownload.bitcoinSource(row,'header'));
    });
    function checkSegment(){
      const row=segments.getCurrent();
      exportRun.hidden=!row||row.verified_through<row.from||['stale','damaged','unavailable'].includes(row.state);
      calculateRun.hidden=row?.state!=='ready';
      calculateRun.disabled=segments.locked()||segmentPage.dataset.running==='true';
      exportRun.disabled=segments.locked()||segmentPage.dataset.running==='true';
    }
    const actions=node('div',null,'tf-actions');
    actions.append(calculateRun,exportRun);
    segmentPage.querySelector('.tf-segment-actions').after(actions);
    const runFind=host.GatewayTableFind.mount({doc,node,id,button,panel,page:segmentPage,
      after:actions,selected:segments.getCurrent,render:(values,grid,current)=>render(values,true,grid,current)});
    secondary=host.GatewayTableSecondary?.mount({doc,node,id,button,tabs,panel,message,indexTabs:workbook.indexTabs,
      activate:()=>activate({secondary:true}),
      checked:()=>calc.runs.tracks().filter(row=>row.verified).map(row=>row.revision),
      render:(values,grid,canOpen)=>{grid.replaceChildren();render(values,true,grid,canOpen);}});
    new win.MutationObserver(checkSegment).observe(segmentPage,{attributes:true,attributeFilter:['data-state','data-running']});
    checkSegment();
    let current=null,reader=null,writer=null,lookup=null,previous=null,needsCheck=false,dirty=false,anchors=null;
    let pageOffset=0,filters={},selectedPage=false;
    const ready=()=>known(current)&&!reader&&!writer;
    const channel=win.BroadcastChannel?new win.BroadcastChannel('gateway.table.bitcoin-fields.v1'):null;
    if(channel)channel.onmessage=()=>refresh();
    const runStatus=()=>page.dataset.state=writer?'saving':reader?'checking':current?.state||'loading';
    function editing(){
      confirmation.hidden=true;previous=null;
      const a=parse(from.value),b=parse(to.value);
      const validBounds=valid(a)&&valid(b)&&b>=a&&b-a<512;
      controls.disabled=all.disabled=none.disabled=mark.disabled=from.disabled=to.disabled=!!writer;
      choices.header.disabled=true;
      choices.operations.disabled=!scripts.some(k=>choices[k].checked);
      const adding=change.value==='backfill'&&known(current);
      change.hidden=!known(current);change.disabled=!!writer||!!reader;
      const outside=adding&&(a<current.from||b>current.to);
      save.disabled=!!writer||!!reader||!validBounds||outside||current?.revision==null;
      save.textContent=writer?'Saving…':adding?'Fill in fields…':current?.revision?'Replace range…':'Save range';
      hint.textContent=outside?'Stay within the saved range for this update.':adding?'Read local data for these heights. All other saved values are retained.':!validBounds?'Choose 1–512 consecutive blocks.':selected().length===1?
        'Only verified headers are needed.':'Local data only. Missing blocks leave gaps. Maximum 64 MiB.';
    }
    function changed(){dirty=true;anchors=null;editing();notify();}
    function choose(list,saved=false){
      for(const [k,box] of Object.entries(choices))box.checked=k==='header'||list.includes(k);
      if(!saved){dirty=true;notify();}
      editing();
    }
    function stopReading(){
      lookup?.abort();lookup=null;grid.replaceChildren();summaryText.textContent='';
      nav.hidden=restore.hidden=true;
    }
    function sync(){
      runStatus();editing();
      const valid=ready();
      recheck.disabled=!!writer||!!reader;
      close.disabled=!!writer||segments.locked()||calc.locked();
      segmentTab.disabled=!!writer||calc.locked();
      exportData.hidden=locate.hidden=results.hidden=detail.hidden=coverageDetails.hidden=!valid;
      ranges.replaceChildren();
      coverage.textContent=valid?range(current.from,current.to)+(current.state==='partial'?' · Gaps':' · Verified'):
        writer?'Verifying and saving…':reader?'Checking saved data…':
        ({empty:'No saved data',stale:'Out of date',unavailable:'Unavailable',damaged:'Damaged index'})[current?.state]||'Checking…';
      if(valid){
        const {fields,bytes,counts,gaps}=current;
        for(const [key,title] of kinds)if(fields.includes(key)){
          const spans=current.field_coverage?.[key]??(key==='header'?[current]:current.coverage);
          ranges.append(node('dt',title),node('dd',spans.map(r=>range(r.from,r.to)).join(', ')||'No saved rows'));
        }
        const info=[format(fields.length)+' field groups',format(bytes)+' bytes'];
        if(fields.includes('transactions'))info.push(format(counts.transactions||0)+' transactions');
        if(gaps.length)info.push('Incomplete selection at '+gaps.map(r=>range(r.from,r.to)).join(', '));
        if(current.state==='partial')info.push(doc.getElementById('table-partial-warning').content.textContent);
        detail.textContent=info.join(' · ');
        const last=scope.value;scope.replaceChildren();
        for(const [k,label] of scopes)if(fields.includes(k)){
          const option=node('option',label);option.value=k;scope.append(option);
        }
        if(fields.includes(last)&&Array.from(scope.options).some(o=>o.value===last))scope.value=last;
        search.disabled=query.disabled=!fields.includes('transactions');
        if(!dirty){
          from.value=String(current.from);to.value=String(current.to);
          choose(fields,true);
        }
      }
      calc.lock(!!writer||segments.locked());
      secondary?.lock(!!writer||segments.locked()||calc.locked());
      calc.sync(valid?current:null,!!reader);
      onChange();
    }
    async function request(params,signal,data){
      const options={credentials:'same-origin',cache:'no-store',signal:AbortSignal.any([signal,AbortSignal.timeout(90000)])};
      if(data)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
      const response=await win.fetch(path+(params?'?'+new URLSearchParams(params):''),options);
      const out=await response.json();
      if(!response.ok)throw Error(out.error||out.message||'Unable to read the Bitcoin fields.');
      return out;
    }
    async function refresh(reloadRows=true){
      if(writer){needsCheck=true;return;}
      if(calc.locked()){calc.runs.sync(null);return;}
      reader?.abort();stopReading();
      const ctrl=reader=new AbortController();
      sync();notify();
      let data;
      try{data=validate(await request(null,ctrl.signal));}
      catch(e){data={state:'unavailable',message:error(e)};}
      if(ctrl!==reader)return;
      reader=null;current=data;sync();
      if(!known(current)&&current.state!=='empty')notify(current.message||'Check the selected data.',true);
      if(reloadRows&&selectedPage&&panel.open){
        if(query.value.trim()){
          if(!ready()||!current.fields.includes('transactions'))notify('Save Transactions under Bitcoin data to look up a transaction ID.',true);
          else searchFor(query.value);
        }else if(ready())readRows({scope:scope.value});
      }
    }
    async function build(confirm){
      if(save.disabled||writer||reader||current?.revision==null)return;
      const data={from:parse(from.value),to:parse(to.value),fields:selected(),previous:current.revision};
      const adding=known(current)&&change.value==='backfill';
      if(adding)data.mode='backfill';
      if(current.revision&&(!confirm||previous!==JSON.stringify(data))){
        previous=JSON.stringify(data);
        confirmation.querySelector('#tf-source-confirm').textContent=adding?'Fill in fields':'Replace saved data';
        warning.textContent=adding?'Fill in fields for '+range(data.from,data.to)+' and retain earlier saved values?':'Replace the entire Bitcoin field selection and range in this profile? Existing rows will be replaced, including any omitted fields. Block hash is stored separately.';
        confirmation.hidden=false;confirmation.querySelector('button').focus();return;
      }
      stopReading();writer=new AbortController();sync();notify('Checking Bitcoin data on this device…');
      const afterSave=workbook.indexTabs?.onSave();
      let result,failed,indexIssue;
      try{
        if(anchors?.in_hash)data.from_hash=anchors.in_hash;
        if(anchors?.out_hash)data.to_hash=anchors.out_hash;
        if(anchors?.in_hash||anchors?.out_hash){
          for(const [height,anchor] of [[data.from,anchors.in_hash],[data.to,anchors.out_hash]]){
            if(!anchor)continue;
            const response=await win.fetch('/api/v1/table/blocks?from='+height+'&to='+height+'&limit=1&headers_only=1',{cache:'no-store',signal:AbortSignal.timeout(10000)});
            if(!response.ok||(await response.json()).rows?.[0]?.block_hash!==anchor)
              throw Error('A Timeline marker belongs to another chain. Reset the range.');
          }
        }
        result=validate(await request(null,writer.signal,data));
        if(!known(result)||result.from!==(adding?current.from:data.from)||result.to!==(adding?current.to:data.to)||
            !adding&&result.fields.length!==data.fields.length||data.fields.some(f=>!result.fields.includes(f))||
            adding&&current.fields.some(f=>!result.fields.includes(f)))
          throw Error('The saved fields differ from this selection.');
        indexIssue=await afterSave?.('bitcoin',result,writer.signal,notify);
      }catch(e){failed=error(e);}
      writer=null;
      if(result&&known(result))channel?.postMessage('updated');
      if(failed||needsCheck){
        needsCheck=false;await refresh();
        if(failed)notify(failed+' Check the current range before retrying.',true);
        return;
      }
      current=result;dirty=false;anchors=null;query.value='';sync();
      notify(indexIssue||(current.state==='ready'?'Saved and verified on this device.':'Only available blocks were indexed. Review the gaps below.'),!!indexIssue);
      readRows({scope:scope.value});
    }
    function searchFor(s){
      const m=/^([a-f0-9]{64})(?::(0|[1-9]\d{0,9}))?$/i.exec(s.trim());
      if(!m||(m[2]!=null&&+m[2]>4294967295)){
        summaryText.textContent='Enter 64 hexadecimal characters, optionally followed by : and an output index.';
        grid.replaceChildren();nav.hidden=true;return;
      }
      readRows({txid:m[1].toLowerCase(),...(m[2]!=null?{vout:+m[2]}:{})});
    }
    const titles={txid:'TX ID',prev_txid:'Previous TX ID',prev_vout:'Previous output',
      height:'Block',tx_index:'TX index',output_index:'Output',input_index:'Input',item_index:'Item',
      token_index:'Instruction',value_sats:'Sats',script_pubkey:'Locking script'};
    function render(values,lookupResult=false,destination=grid,canOpen=ready){
      const columns=new Set();
      const order=['role','value','type','height','tx_index','input_index','output_index','item_index','token_index','value_sats','txid'];
      for(const row of values)for(const k of Object.keys(row))columns.add(k);
      const keys=[...new Set([...order.filter(k=>columns.has(k)),...columns])];
      const header=destination.createTHead().insertRow();
      const inspect=node('th','Inspect');inspect.dataset.field='inspect';header.append(inspect);
      for(const k of keys){
        const title=titles[k]||k.replaceAll('_',' ').replace(/^./,s=>s.toUpperCase());
        const th=node('th',title);th.dataset.field=k;header.append(th);
      }
      const body=destination.createTBody();
      for(const row of values){
        const tr=body.insertRow();
        const links=tr.insertCell();
        if(valid(row.height)&&hash(row.block_hash)){
          const position={height:row.height,block_hash:row.block_hash};
          if(valid(row.tx_index)){
            position.txIndex=row.tx_index;
            if(valid(row.input_index)){
              position.inputIndex=row.input_index;
              if(valid(row.item_index))position.itemIndex=row.item_index;
            }else if(valid(row.output_index))position.outputIndex=row.output_index;
            if((position.inputIndex!=null||position.outputIndex!=null)&&valid(row.token_index))
              position.tokenIndex=row.token_index;
          }
          links.append(button(null,'Table',()=>{
            if(!canOpen()||!destination.contains(tr))return;
            closePanel();reveal(position);
          },'Show this position in Table'));
        }
        if(!lookupResult&&row.output_index!=null&&hash(row.txid)&&current.fields.includes('inputs')){
          links.append(button(null,'Spends',()=>{query.value=row.txid+':'+row.output_index;searchFor(query.value);}));
        }
        if(!lookupResult&&row.prev_txid&&!row.coinbase&&current.fields.includes('outputs')){
          links.append(button(null,'Funding',()=>readRows({height:row.height,tx_index:row.tx_index,input_index:row.input_index})));
        }
        for(const key of keys){
          const v=row[key],cell=tr.insertCell();
          const text=v==null?'—':v===''?'(empty)':typeof v==='number'?format(v):typeof v==='string'?v:JSON.stringify(v);
          if(text.length<=88)cell.textContent=text;
          else{
            const copy=button(null,text.slice(0,24)+'…',async()=>{
              try{await win.navigator.clipboard.writeText(text);copy.textContent='Copied';}
              catch{const more=node('textarea');more.readOnly=true;more.value=text;cell.replaceChildren(more);more.select();}
            },'Copy all '+format(text.length)+' characters');
            cell.append(copy);
          }
        }
      }
    }
    async function readRows(params,offset=0){
      if(!ready()||!selectedPage||!panel.open)return;
      stopReading();
      const ctrl=lookup=new AbortController(),revision=current.revision;
      filters=params;pageOffset=offset;
      const limit=10;
      summaryText.textContent='Reading saved rows…';
      try{
        const d=await request({...params,...(params.scope?{offset,limit}:{}),revision},ctrl.signal);
        if(lookup!==ctrl||current?.revision!==revision)return;
        if(d.revision!==revision||!known(d)||!Array.isArray(d.rows))throw Error('The saved rows have changed. Check the index again.');
        const values=d.rows;
        const total=d.total??values.length;
        const evidence=d.spend_status?'Spend status · '+d.spend_status+' through block '+format(d.as_of??d.to)+'. ':'';
        const rows=evidence?[...values.map(r=>({role:'Output',...r})),...(d.spends||[]).map(r=>({role:'Spend',...r}))]:values;
        summaryText.textContent=evidence+(evidence&&d.message?d.message+' ':'')+(!rows.length?'No matching saved rows.':!params.scope?format(rows.length)+' matching rows.':'')+
          (d.state==='partial'?' Results cover the saved blocks only.':'');
        restore.hidden=!!params.scope;
        if(rows.length){
          render(rows,!params.scope);viewport.scrollLeft=0;
          if(params.scope&&(total>values.length||offset)){
            nav.hidden=false;back.disabled=offset===0;next.disabled=offset+values.length>=total;
            pageLabel.textContent=range(offset+1,offset+values.length)+' of '+format(total);
          }
        }
      }catch(e){
        if(lookup===ctrl){
          await refresh(false);
          notify(error(e),true);
          restore.hidden=!!params.scope;
        }
      }
    }
    choose(['header','transactions','inputs','outputs','value_sats','script_pubkey'],true);
    return {
      find(text){
        if(writer||calc.locked()||segments.locked())return;
        query.value=text;
        if(!selectedPage)activate(false);
        else if(!reader)refresh();
      },
      tracks:()=>segments.tracks(),
      saving:()=>!!writer||calc.locked()||segments.locked(),
      runs:()=>calc.runs.tracks(),
      lock:flag=>{
        secondary?.lock(flag||!!writer||calc.locked()||segments.locked());
        tab.disabled=flag||calc.locked()||segments.locked();
        segmentTab.disabled=flag||calc.locked()||!!writer;
        calc.lock(flag||!!writer||segments.locked());
      },
      show(active,calculating){
        pendingRun=typeof calculating==='string'?calculating:null;
        selectedPage=active&&!calculating;page.hidden=!selectedPage;
        const long=!!(active&&calculating?.long);
        const lookup=!!(active&&calculating?.secondary);
        tab.setAttribute('aria-pressed',String(selectedPage));calc.show(!!(active&&calculating&&!long&&!lookup));
        secondary?.show(lookup);
        segments.show(long);
        // Switching tabs suspends any pending Long runs request. On a cold
        // open this can be the only request for the saved source list.
        // Calculate needs a fresh catalogue even when opened immediately.
        if(active&&calculating&&!long&&!lookup)segments.refresh();
        if(long&&calculating.id)segments.select(calculating.id);
        runFind.update();
        if(active&&!long&&!lookup)refresh();else stopReading();
      },
      refresh(){segments.refresh();refresh();},
      suspend(){secondary?.suspend();runFind.clear();segments.suspend();stopReading();dirty=false;anchors=null;selectedPage=false;pendingRun=null;calc.reset();},
      saved(){
        if(!current||current.state==='empty'||(!current.revision&&!known(current)))return null;
        const state=runStatus();
        const title=ready()?range(current.from,current.to)+(state==='partial'?' · Gaps':''):
          ({saving:'Saving…',checking:'Checking…',stale:'Stale',unavailable:'Unavailable',damaged:'Damaged'})[state];
        return {state,title,tip:ready()?'View saved data · '+title:'Check Bitcoin fields',ranges:ready()?current.coverage:[],
          data:ready()?{fields:current.fields,field_coverage:current.field_coverage,from:current.from,to:current.to}:null};
      }
    };
  }
  // Retention is a source selection. It has no formula or synthetic grid cell.
  const tracks=Object.freeze(kinds.filter(([key])=>key==='block').map(([key,name])=>
    Object.freeze({id:'source.'+key,group:'sources',scope:'blocks',sourceKey:key,name,
      fields:Object.freeze(['header',key])})));
  host.GatewayTableSources={validate,mount,tracks};
})(typeof window==='undefined'?globalThis:window);
