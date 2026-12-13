// A read-only view of named Alchemy results. Each request pins a recipe revision.
(function(global){
  'use strict';
  const doc=global.document;
  const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!=null)n.textContent=text;if(cls)n.className=cls;return n};
  const button=(text,fn)=>{const n=el('button',text);n.type='button';n.onclick=fn;return n};
  const label=(text,n)=>{const l=el('label',text);n.setAttribute('aria-label',text);l.append(n);return l};
  const option=(select,value,title)=>{const n=el('option',title);n.value=value;select.append(n)};
  const input=(placeholder,numeric=false)=>{const n=el('input');n.placeholder=placeholder;if(numeric)n.inputMode='numeric';return n};
  const fmt=n=>Number.isSafeInteger(n)?n.toLocaleString('en-US'):'—';
  const api=async(url,{signal}={})=>{
    const r=await fetch(url,{signal,credentials:'same-origin'});
    const data=await r.json();
    if(!r.ok||data.error)throw Object.assign(Error(data.error||'Saved data is unavailable.'),{status:r.status,dexPage:data.dex_page});
    return data;
  };
  const preference=(e,b,k)=>['gateway.search',e.id,e.revision,b.id,k].join('/');
  function included(e,b,k){
    try{return localStorage.getItem(preference(e,b,k))==='yes'}catch{return false}
  }
  const sourceID='@source_txid';
  const txSource=b=>['tx','input','output','witness','token'].includes(b.level)||['txid','decoded_tx','decoded_input','decoded_output','decoded_witness'].includes(b.source)?sourceID:null;
  function keysFor(b){
    const keys=new Set(b.recordKeys||[]);
    for(const child of GatewayCollections.childrenOf(b)){
      if(!/^decoded_/.test(child.source))keys.add(child.path[0]);
    }
    if(txSource(b))keys.add(sourceID);
    return keys;
  }
  function sources(entries,txOnly){
    const list=[];
    for(const e of entries){
      if(!e.coverage?.length&&!e.coverage_truncated&&!e.coverage_error)continue;
      for(const b of GatewayCollections.describe(e)){
        const tx=txSource(b);
        const keys=new Set(txOnly?[]:['',...keysFor(b)].filter(k=>included(e,b,k)));
        if(tx!==null&&txOnly)keys.add(tx);
        for(const k of keys)list.push({e,b,k});
      }
    }
    return list;
  }
  function lookup(e,b,k,value,range,offset=0,additional=[]){
    const p=new URLSearchParams({index:e.id,revision:e.revision,bottle:b.id,field:k,limit:40,offset,...range});
    for(const target of additional)p.append('bottle',target.b.id);
    if(value!=='')p.set('value',value);
    return '/api/v1/index/lookup?'+p;
  }
  function coverage(d){
    if(!d.covered&&!d.missing)return 'No saved coverage for this selection.';
    return 'Blocks '+fmt(d.from)+'–'+fmt(d.to)+' · '+fmt(d.covered)+' checked'+
      (d.missing?' · '+fmt(d.missing)+' missing, first gap at '+fmt(d.first_missing):' · Complete within this range');
  }
  // The catalogue lists a bounded set of selected-chain anchors. It is a
  // preview only. The query still verifies the requested rows and range.
  function listedCoverage(e){
    const unknown={summary:'Coverage unavailable',detail:'Check the index drive or enter a range to verify the saved results.'};
    if(!e||e.coverage_error||!Array.isArray(e.coverage)||e.coverage.length>4096)return unknown;
    const partial=!!e.coverage_truncated;
    if(!e.coverage.length)return partial?{summary:'Partial listing · No saved blocks shown',detail:'More blocks may exist beyond this listing.'}:
      {summary:'No saved blocks',detail:'Run this recipe on Timeline to collect results for the current chain.'};
    let last=-1,count=0,gap;
    const examples=[];
    for(const item of e.coverage){
      const start=item?.start_height,end=item?.end_height;
      if(!Number.isSafeInteger(start)||!Number.isSafeInteger(end)||start<=last||end<start||end>2147483647)return unknown;
      if(last>=0&&start>last+1&&gap==null)gap=last+1;
      if(examples.length<12)examples.push(start===end?fmt(start):fmt(start)+'–'+fmt(end));
      count+=end-start+1;last=end;
    }
    const first=e.coverage[0].start_height;
    const extent=first===last?'Block '+fmt(first):'Blocks '+fmt(first)+'–'+fmt(last);
    const summary=[partial?'Partial listing':'',extent,first===last?'':fmt(count)+' blocks listed',gap!=null?'First gap at '+fmt(gap):''].filter(Boolean).join(' · ');
    const more=e.coverage.length-examples.length;
    return {summary,latest:partial?undefined:last,detail:'Saved ranges · '+examples.join(', ')+(more?' and '+fmt(more)+' more':'')+
      (partial?'. Later blocks may be missing from this list.':'.')};
  }
  let current;
  let savedPosition;
  let remembered;
  function dismiss(){
    savedPosition?.close();
    current?.dispose();
  }
  function close(){
    if(current?.embedded&&global.GatewayTableCollections)return global.GatewayTableCollections.close();
    dismiss();
  }
  // Keep the search and its scroll position mounted. Reading saved values
  // must never depend on the native transaction resolver or a block provider.
  function openSavedPosition(row,sources){
    savedPosition?.close();
    const dialog=el('dialog',null,'collection-browser cb-saved-position');
    savedPosition=dialog;
    dialog.setAttribute('aria-label','Saved transaction');
    const header=el('header'),back=button('Back to results',()=>dialog.close());
    header.append(el('h2','Saved transaction'),back);
    const select=el('select'),identity=el('details'),status=el('div',null,'cb-note');
    status.setAttribute('role','status');
    const body=el('div',null,'cb-results'),pager=el('div',null,'cb-pager');
    const position='Block '+fmt(row.height)+' · Transaction '+fmt(row.tx_index);
    sources.forEach((s,i)=>option(select,String(i),s.title+' · '+s.collection+' · '+s.revision.slice(0,10)));
    dialog.append(header,el('strong',position),label('Saved collection',select),identity,status,body,pager);
    let pending;
    dialog.onclose=()=>{
      pending?.abort();dialog.remove();
      if(savedPosition===dialog)savedPosition=null;
    };
    async function load(offset=0,snapshot='',direction=''){
      pending?.abort();pending=new AbortController();
      const {signal}=pending,source=sources[Number(select.value)];
      const active=()=>dialog.open&&!signal.aborted;
      if(direction)back.focus({preventScroll:true});
      body.replaceChildren();pager.replaceChildren();body.scrollTop=0;
      identity.replaceChildren(el('summary','Source details'));
      for(const [name,value] of [['Transaction ID',row.txid],['Block hash',row.block_hash],['Recipe revision',source.revision],['Saved result ID',source.unit]])
        identity.append(el('small',name+' · '+value));
      status.textContent='Checking saved values…';
      try{
        const q=new URLSearchParams({index:source.id,revision:source.revision,bottle:source.bottle,
          position_height:row.height,position_tx:row.tx_index,position_hash:row.block_hash,
          position_txid:row.txid,position_unit:source.unit,limit:40,offset});
        if(snapshot)q.set('snapshot',snapshot);
        const d=await api('/api/v1/index/lookup?'+q,{signal});
        if(!active())return;
        if(!/^[a-f0-9]{64}$/.test(d.snapshot)||snapshot&&snapshot!==d.snapshot||
           !Number.isSafeInteger(d.total)||d.total<=offset||!Array.isArray(d.matches)||
           d.matches.length!==Math.min(40,d.total-offset)||d.matches.some(r=>
           r.height!==row.height||r.block_hash!==row.block_hash||r.tx_index!==row.tx_index||
           r.txid!==row.txid||r.unit!==source.unit||!Object.hasOwn(r,'value')))
          throw Error('Saved transaction changed. Refresh the search.');
        const table=el('table'),heading=table.createTHead().insertRow(),rows=table.createTBody();
        heading.append(el('th','Position'),el('th','Saved value'));
        for(const r of d.matches){
          const tr=rows.insertRow(),coords=[];
          for(const [key,title] of [['input_index','Input'],['output_index','Output'],['item_index','Witness'],['token_index','Token'],['occurrence_index','Occurrence']])
            if(r[key]!=null)coords.push(title+' '+fmt(r[key]));
          tr.insertCell().textContent=coords.join(' · ')||'Transaction '+fmt(row.tx_index);
          const cell=tr.insertCell();
          if(r.truncated||!global.GatewayBottleTable?.mount(cell,r.value,source.bottle))
            cell.textContent=String(r.value??'—')+(r.truncated?'… (preview)':'');
        }
        body.append(table);
        status.textContent=fmt(offset+1)+'–'+fmt(offset+d.matches.length)+' of '+fmt(d.total)+' saved rows · No raw block requested';
        const page=(title,start)=>pager.append(button(title,()=>load(start,d.snapshot,title)));
        if(offset)page('Previous page',offset-40);
        if(offset+d.matches.length<d.total)page('Next page',offset+40);
        if(direction&&doc.activeElement===back)
          ([...pager.children].find(b=>b.textContent===direction)||pager.firstElementChild||select).focus();
      }catch(err){
        if(!active())return;
        body.replaceChildren();pager.replaceChildren();
        status.textContent='Saved rows unavailable. '+err.message;
        global.GatewayIndexBrowser?.recoveryGuide?.(body,err.dexPage);
        if(err.status!==409&&err.status!==404)pager.append(button('Retry',()=>load(offset,snapshot)));
      }
    }
    select.onchange=()=>load();
    doc.body.append(dialog);dialog.showModal();load();
  }
  function open(options={}){
    if(global.GatewayTableCollections)return global.GatewayTableCollections.open(options);
    return mount(null,options);
  }
  function mount(host,options={}){
    dismiss();
    const restore=host&&!options.id&&!options.bottle&&!options.query&&!options.txid&&remembered;
    const dialog=el(host?'section':'dialog',null,host?'collection-browser cb-embedded':'collection-browser');
    dialog.setAttribute('aria-label','Collections');
    const badge=el('span',null,'cb-kind');
    badge.hidden=true;
    const header=el('header'),tabs=el('div',null,'cb-tabs'),tools=el('div',null,'cb-tools');
    const note=el('div','Loading saved recipes…','cb-note'),results=el('div',null,'cb-results');
    note.setAttribute('role','status');header.append(el('h2','Collections'),button('Close',()=>dialog.close()));
    if(!host)dialog.append(header);
    const bar=el('div',null,'cb-bar');
    bar.append(tabs,badge);
    const listing=el('details',null,'cb-coverage');
    listing.hidden=true;
    dialog.append(bar,tools,listing,note,results);(host||doc.body).append(dialog);
    let controller=new AbortController(),balances,entries=[],mode='Records';
    const recipe=el('select'),vial=el('select'),field=el('select'),check=el('input');
    const from=input('First saved',true),to=input('Last saved',true),value=input('All saved rows'),point=input('Transaction ID:output'),direction=el('select');
    const recordView=el('select');
    option(recordView,'records','Records');option(recordView,'snapshot','As of block');
    const isSnapshot=()=>mode==='Records'&&recordView.value==='snapshot';
    const asOfMode=()=>isSnapshot()||mode==='Balances'||mode==='Positions';
    const sat=input('Sat number or TXID:vout:offset'),funding=el('select');
    option(direction,'output','Output → spends');option(direction,'input','Input → output');
    value.value=options.query||'';check.type='checkbox';
    const searchAll=el('select');option(searchAll,'fields','Searchable fields');option(searchAll,'tx','Transaction IDs');
    if(options.txid||/^[a-f0-9]{64}$/i.test(value.value))searchAll.value='tx';
    function stop(){controller.abort();balances?.destroy();balances=null;controller=new AbortController()}
    const inputs={from,to,value,point,direction,sat,searchAll,funding};
    const view={embedded:!!host,dispose(){
      if(current!==view)return;
      if(host&&tabs.childElementCount&&entry())remembered={id:entry().id,revision:entry().revision,mode,
        bottle:vial.value,field:field.value,snapshot:isSnapshot(),inputs:Object.fromEntries(Object.entries(inputs).map(([k,n])=>[k,n.value]))};
      current=null;stop();dialog.remove();
    }};
    current=view;
    if(host)dialog.setAttribute('open','');
    else {dialog.onclose=view.dispose;dialog.showModal()}
    const entry=()=>entries[Number(recipe.value)];
    const bottles=()=>GatewayCollections.describe(entry());
    const selected=()=>bottles().find(b=>b.id===vial.value);
    function showListing(){
      listing.hidden=mode==='Search'||!entry();
      listing.replaceChildren();listing.open=false;
      if(listing.hidden)return;
      const main=listedCoverage(entry());
      listing.append(el('summary','Recipe coverage at open · '+main.summary),el('p',main.detail));
      const other=mode==='Spend links'&&entries.find(e=>e.id===funding.value);
      if(other){
        const saved=listedCoverage(other);
        listing.append(el('p','Funding recipe · '+other.title+' · '+saved.summary+'. '+saved.detail));
      }
      listing.append(el('p','Listed when Collections opened. Show checks the requested data against the selected revision.'));
    }
    function snapshotHeight(e,bounds){
      const height=bounds.to??options.height??listedCoverage(e).latest;
      if(!Number.isSafeInteger(height)||height<0||height>2147483647)throw Error('Enter an explicit height in As of block. The latest saved block is unknown.');
      return height;
    }
    function reset(){stop();results.replaceChildren();note.textContent=''}
    function range(){
      const q={};
      for(const [key,n] of [['from',from],['to',to]]){
        if(key==='from'&&asOfMode())continue;
        const t=n.value.trim();if(!t)continue;
        if(!/^\d+$/.test(t)||Number(t)>2147483647)throw Error('Use whole block heights from zero.');
        q[key]=Number(t);
      }
      if(q.from!=null&&q.to!=null&&q.from>q.to)throw Error('The start must be at or below the end.');
      return q;
    }
    function showPosition(r){
      const address=GatewayBitcoinSheet.blocator(r);
      const link=button(address,()=>{
        close();
        doc.dispatchEvent(new CustomEvent('gateway:table-position',{detail:{fromCollection:true,row:{
          height:r.height,block_hash:r.block_hash,txIndex:r.tx_index,inputIndex:r.input_index,outputIndex:r.output_index,
          itemIndex:r.item_index,tokenIndex:r.token_index,kind:r.token_index!=null?'script':r.item_index!=null?'witness':r.input_index!=null?'input':r.output_index!=null?'output':r.tx_index!=null?'transaction':'block'
        }}}));
      });
      link.title=(r.item_index!=null||r.token_index!=null?'Open containing Bitcoin position ':'Open Bitcoin position ')+address;
      return link;
    }
    function renderRows(host,rows,links=false,bottle=vial.value){
      const table=el('table'),heading=table.createTHead().insertRow();
      for(const text of links?['Position','Transaction','Amount (sats)','Output script']:['Position','Value'])heading.append(el('th',text));
      const body=table.createTBody();
      for(const r of rows||[]){
        const tr=body.insertRow(),cell=tr.insertCell();cell.append(showPosition(r));
        if(r.item_index!=null)cell.append(el('small','Witness '+r.item_index));
        if(r.token_index!=null)cell.append(el('small','Token '+r.token_index));
        if(r.occurrence_index!=null)cell.append(el('small','Occurrence '+r.occurrence_index));
        if(links){
          tr.insertCell().textContent=r.txid||'—';tr.insertCell().textContent=r.value_sats??'—';tr.insertCell().textContent=r.script_pubkey??'—';
        }else{
          const out=tr.insertCell();
          if(r.truncated||!global.GatewayBottleTable?.mount(out,r.value,bottle))out.textContent=String(r.value??'—')+(r.truncated?'… (preview)':'');
        }
      }
      host.append(table);
    }
    function fieldChanged(){
      reset();
      const b=selected();check.disabled=!b;check.checked=!!b&&included(entry(),b,field.value);
      note.textContent=b?'Revision '+entry().revision.slice(0,10)+' · Leave the value blank to browse. First search builds a local lookup.':'No collected vials in this recipe.';
    }
    function showKind(){
      const kinds=global.GatewayCollectionKinds;
      badge.hidden=true;badge.replaceChildren();delete badge.dataset.kind;
      if(!kinds||!vial.value||!['Records','Balances'].includes(mode))return;
      const kind=mode==='Balances'||isSnapshot()?'state':kinds.kind(entry().recipe,vial.value);
      badge.dataset.kind=kind;
      badge.innerHTML=kinds.icon(kind);
      badge.append(el('span',kinds.label(kind)));
      const hint=isSnapshot()?'Unspent outputs after the selected block.':kind==='aggregates'?'Calculated over a group or range of blocks.':
        kind==='state'?(mode==='Balances'?'Balances as of the selected block.':'Changes to tracked state, one update at a time.'):
        'Individual saved values or records at their source positions.';
      badge.title=hint;badge.setAttribute('aria-label',kinds.label(kind)+'. '+hint);
      badge.hidden=false;
    }
    function ledgerChoice(e,b){
      if(!e?.state?.keyed||!e.state.ledger||e.state.origin!==0||b?.source!=='decoded_tx')return null;
      const [step,project,...rest]=b.steps;
      if(!step||rest.length)return null;
      const match=/^ledger (utxo|addresses|sat_ranges(?:(?: (?:first|last)){3})?)$/.exec(step);
      if(!match)return null;
      const [mode,take='first',fill='first',reserve='last']=match[1].split(' ');
      const field=project?.match(/^field (outpoint|txid|vout|height|tx_index|value_sats|coinbase|script_pubkey|address|state|ranges)$/)?.[1];
      if(project&&!field||field==='ranges'&&mode!=='sat_ranges'||field==='address'&&mode!=='addresses')return null;
      return {mode,field,take,fill,reserve};
    }
    function recordControls(){
      const focus=doc.activeElement;
      tools.replaceChildren(label('Recipe',recipe),label('Collection',vial));
      const choice=ledgerChoice(entry(),selected());
      if(choice)tools.append(label('View',recordView));
      else recordView.value='records';
      showKind();
      if(isSnapshot()){
        reset();
        note.textContent='Show unspent outputs after this block, including outputs created earlier. The first page checks saved history.';
      }else{
        const include=label('Searchable',check);include.className='cb-check';
        tools.append(label('Field',field),include);
        fieldChanged();
      }
      rangeControls();
      if(tools.contains(focus))focus.focus({preventScroll:true});
    }
    recordView.onchange=recordControls;
    function vialChanged(){
      recordView.value='records';
      const b=selected();field.replaceChildren();option(field,'','Whole value');
      const keys=b?keysFor(b):new Set();
      for(const key of keys)option(field,key,key===sourceID?'Source transaction ID':key.replaceAll('_',' '));
      if(keys.has(options.field))field.value=options.field;
      recordControls();
    }
    function populate(){
      vial.replaceChildren();
      for(const b of bottles())option(vial,b.id,b.label);
      if(bottles().some(b=>b.id===options.bottle))vial.value=options.bottle;
      vialChanged();
    }
    check.onchange=()=>{
      const key=preference(entry(),selected(),field.value);
      try{if(check.checked)localStorage.setItem(key,'yes');else localStorage.removeItem(key);
        note.textContent=check.checked?'Included in top-bar searches on this device. Type find followed by a value.':'Removed from top-bar searches. The saved data is unchanged.';
      }catch{check.checked=false;note.textContent='Search preferences could not be stored.'}
    };
    async function readLedger(e,height,signal,nav={}){
      const b=selected(),choice=ledgerChoice(e,b);
      if(!choice)throw Error('Choose an unfiltered output ledger.');
      const {cursor,previous=[],unit,hash}=nav;
      const params=new URLSearchParams({index:e.id,revision:e.revision,height,snapshot:b.id,limit:40});
      if(cursor)params.set('cursor',cursor);
      note.textContent=cursor?'Reading saved outputs…':'Checking saved history through block '+fmt(height)+'…';
      const d=await api('/api/v1/index/browser?'+params,{signal});
      if(signal.aborted)return;
      if(d.index!==e.id||d.revision!==e.revision||d.height!==height||!/^[0-9a-f]{64}$/.test(d.block_hash))
        throw Error('The saved recipe or block changed. Reopen Collections.');
      if(d.state==='not_run')throw Error('No saved snapshot at this height. The unspent set is unknown.');
      if(d.state!=='covered'||!d.unit||d.snapshot?.name!==b.id||d.snapshot.mode!==choice.mode||
         d.snapshot.field!==choice.field||!Array.isArray(d.page?.coins)||d.page.coins.length>40||
         (cursor&&(hash!==d.block_hash||unit!==d.unit)))throw Error('The output snapshot changed or could not be verified.');
      const {coins,next}=d.page;
      if(next&&(!d.first_cursor||typeof next!=='string'||next===cursor||previous.includes(next)))
        throw Error('The output snapshot stopped advancing.');
      const title={utxo:'UTXO set',addresses:'Address UTXOs',sat_ranges:'Unspent sat ranges'}[choice.mode];
      note.textContent=title+' · After block '+fmt(height)+' · Revision '+e.revision.slice(0,10);
      const table=el('table'),header=table.createTHead().insertRow(),body=table.createTBody();
      table.setAttribute('aria-label',title+' after block '+height);
      const projection=choice.field;
      const columns=projection?[projection==='value_sats'?'Amount (sats)':projection.replaceAll('_',' ')]:['Created at block','Amount (sats)','Unspent output'];
      for(const key of columns)header.append(el('th',key));
      for(const coin of coins){
        const tr=body.insertRow();
        if(!coin||typeof coin!=='object'||Array.isArray(coin))throw Error('Invalid saved output.');
        if(projection){
          if(!Object.hasOwn(coin,projection)||Object.keys(coin).length!==1)throw Error('Invalid saved field.');
          if(projection!=='ranges'){
            const val=coin[projection];
            tr.insertCell().textContent=val==null?'—':typeof val==='number'?fmt(val):String(val);
            continue;
          }
        }else{
          if(coin.state!=='unspent'||!Number.isSafeInteger(coin.height)||coin.height<0||coin.height>height||
             !Number.isSafeInteger(coin.value_sats)||coin.value_sats<0||!coin.outpoint)throw Error('Invalid saved unspent output.');
          tr.insertCell().textContent=fmt(coin.height);
          tr.insertCell().textContent=fmt(coin.value_sats);
        }
        const cell=tr.insertCell();
        if(!projection)cell.append(el('small',coin.outpoint));
        if(!global.GatewayBottleTable?.mount(cell,coin,b.label))cell.append(el('code',JSON.stringify(coin)));
      }
      if(coins.length)results.append(table);
      else results.append(el('p',next||previous.length?'No unspent outputs on this page.':'No unspent outputs at this height.'));
      const pages=el('div',null,'cb-pager');
      const move=(key,history)=>run(0,'',{cursor:key,previous:history,hash:d.block_hash,unit:d.unit});
      if(previous.length)pages.append(button('Previous',()=>move(previous.at(-1),previous.slice(0,-1))));
      pages.append(el('span','Page '+fmt(previous.length+1)));
      if(next)pages.append(button('Next',()=>move(next,[...previous,cursor||d.first_cursor])));
      results.append(pages);
    }
    async function run(offset=0,snapshot='',nav){
      const paging=results.contains(doc.activeElement)&&doc.activeElement.tagName==='BUTTON'?doc.activeElement.textContent:'';
      reset();const signal=controller.signal;
      const cancel=button('Cancel lookup',()=>{
        if(signal.aborted)return;
        reset();note.textContent='Lookup cancelled. Your selection is unchanged.';
        tools.querySelector('.cb-go')?.focus();
      });
      if(mode!=='Balances')results.append(cancel);
      if(paging)cancel.focus({preventScroll:true});
      try{
        const e=entry(),bounds=range(),term=value.value;
        note.textContent='Checking saved blocks…';
        if(isSnapshot())return await readLedger(e,snapshotHeight(e,bounds),signal,nav);
        if(mode==='Positions'){
          const height=snapshotHeight(e,bounds);
          note.textContent='Checking saved history through block '+fmt(height)+'…';
          const q=new URLSearchParams({recipe:e.id,revision:e.revision,height});
          const s=sat.value.trim(),m=/^([a-f0-9]{64}:\d+):(\d+)$/i.exec(s);
          if(m){q.set('outpoint',m[1].toLowerCase());q.set('offset',m[2])}
          else if(/^\d+$/.test(s))q.set('sat',s);
          else throw Error('Enter a sat number or a transaction ID followed by :output:offset.');
          let d,scanned=0;
          do{
            d=await api('/api/v1/index/sat-position?'+q,{signal});if(signal.aborted)return;
            if(d.state!=='continue')break;
            if(!d.next||d.next===q.get('cursor'))throw Error('The snapshot stopped advancing. Try again.');
            q.set('cursor',d.next);scanned+=d.scanned;
            note.textContent=fmt(scanned)+' live outputs checked…';
          }while(true);
          note.textContent='As of block '+fmt(height)+' · Revision '+e.revision.slice(0,10);
          if(d.state!=='found'){
            results.append(el('p',d.state==='not_live'?'No live position at this height.':'No verified snapshot at this height. The position is unknown.'));return;
          }
          results.append(el('strong','Sat '+fmt(d.sat)),el('p',d.outpoint+':'+d.offset),el('p','Output value '+fmt(d.value_sats)+' sats · Created at block '+fmt(d.created_height)));
          return;
        }
        if(mode==='Balances'){
          const height=snapshotHeight(e,bounds);
          if(!vial.value)throw Error('Collect a supported balance record first.');
          note.textContent='As of block '+fmt(height)+' · Revision '+e.revision.slice(0,10);
          balances=GatewayCollectionBalances.mount({root:results,entry:e,height,api,collection:vial.value});return;
        }
        if(mode==='Spend links'){
          const p=new URLSearchParams({recipe:e.id,revision:e.revision,...bounds});
          const source=entries.find(item=>item.id===funding.value);
          if(source){p.set('funding_recipe',source.id);p.set('funding_revision',source.revision)}
          if(direction.value==='output')p.set('outpoint',point.value.trim().toLowerCase());
          else{
            const m=/^i(\d+)\.(\d+)\.(\d+)(?:\.bitcoin)?$/i.exec(point.value.trim());
            if(!m)throw Error('Enter an input position such as i0.2.800000.');
            p.set('input_index',m[1]);p.set('tx_index',m[2]);p.set('height',m[3]);
          }
          const d=await api('/api/v1/index/txio?'+p,{signal});if(signal.aborted)return;
          if(d.recipe!==e.id||d.revision!==e.revision||
            (source&&(d.funding?.recipe!==source.id||d.funding?.revision!==source.revision)))
            throw Error('The selected recipe changed. Reopen Collections to refresh it.');
          note.textContent='Spend evidence · '+coverage(d);
          results.append(el('strong',d.state==='unknown'?'Unknown · no proof of an unspent output':d.state),el('p',d.outpoint||'No saved link at this position.'));
          for(const [name,rows] of [['Created by',d.creations],['Spent by',d.spends]])if(rows?.length){results.append(el('h3',name));renderRows(results,rows,true)}
          if(source){
            const proof=d.funding;
            results.append(el('h3','Funding output · '+source.title),el('small','Revision '+source.revision.slice(0,10)+' · '+coverage(proof)));
            if(proof.state==='matched'&&proof.output)renderRows(results,[proof.output],true);
            else results.append(el('p','Funding output unknown. The selected source does not establish the output here.'));
          }
          return;
        }
        if(mode==='Search'){
          if(!term)throw Error('Enter an exact value to search.');
          const tx=searchAll.value==='tx',targets=sources(entries,tx);
          if(!targets.length)throw Error(tx?'No indexed transaction collections.':'In Records, tick Searchable on a field to include it here.');
          if(tx){
            const summary=await transactionPositions(term,targets,url=>api(url,{signal}),bounds,(n,total,source)=>{
              if(signal.aborted)throw new DOMException('Cancelled','AbortError');
              note.textContent='Checking '+n+' of '+total+' · '+source.title+' · '+source.collection;
            });
            if(signal.aborted)return;
            note.textContent=transactionSummary(summary);
            if(summary.positions.length){
              const table=el('table'),head=table.createTHead().insertRow(),body=table.createTBody();
              head.append(el('th','Position'),el('th','Saved in'));
              for(const {row,sources} of summary.positions){
                const tr=body.insertRow(),where=tr.insertCell();
                where.append(showPosition(row),button('Saved values',()=>openSavedPosition(row,sources)));
                const cell=tr.insertCell();
                for(const source of sources)cell.append(el('div',source.title+' · '+source.collection+' · '+source.revision.slice(0,10)));
              }
              results.append(table);
            }
            const detail=el('details');detail.open=summary.incomplete||!summary.positions.length;
            detail.append(el('summary','Coverage by collection · '+summary.checked));
            for(const s of summary.reports){
              const title=s.title+' · '+s.collection+' · '+s.revision.slice(0,10);
              if(s.error||summary.conflict)detail.append(el('p',title+' · '+(s.error||s.coverage)));
              else{
                const open=button(title+' · View saved rows',()=>{
                  recipe.value=String(entries.findIndex(e=>e.id===s.id));selectTab('Records');
                  vial.value=s.bottle;vialChanged();field.value=sourceID;fieldChanged();
                  value.value=term.trim().toLowerCase();run();
                });
                detail.append(open,el('p',s.coverage+' · '+fmt(s.total)+(s.total===1?' position':' positions')));
              }
            }
            results.append(detail);return;
          }
          let count=0,unknown=0,checked=0;
          for(const {e,b,k} of targets){
            if(signal.aborted)return;
            note.textContent='Searching '+(++checked)+' of '+targets.length+' · '+e.title+' · '+b.label;
            const title=[e.title,b.label,k===sourceID?'Source transaction ID':k].filter(Boolean).join(' · ');
            try{
              const d=await api(lookup(e,b,k,term,bounds),{signal});if(signal.aborted)return;
              count+=d.total;if(d.missing||!d.covered||k&&!d.field_present)unknown++;
              const line=button(title+' · '+fmt(d.total)+' matches',()=>{
                recipe.value=String(entries.indexOf(e));selectTab('Records');vial.value=b.id;vialChanged();field.value=k;fieldChanged();run(0,d.snapshot);
              });
              results.append(line,el('p',coverage(d)+(k&&!d.field_present?' · No saved values for this field':'')));if(d.matches?.length)renderRows(results,d.matches.slice(0,3),false,b.id);
            }catch(err){if(signal.aborted)return;unknown++;results.append(el('p',title+' · '+err.message))}
          }
          note.textContent=fmt(count)+' matching rows across '+targets.length+' searchable fields'+(unknown?' · '+unknown+' with incomplete or unavailable coverage':' · Saved ranges only');return;
        }
        const b=selected();if(!b)throw Error('Choose a saved collection.');
        const pageRange=snapshot?{...bounds,snapshot}:bounds;
        const d=await api(lookup(e,b,field.value,term,pageRange,offset),{signal});if(signal.aborted)return;
        if(snapshot&&d.snapshot!==snapshot)throw Object.assign(Error('These results changed. Start a fresh search.'),{status:409});
        note.textContent=coverage(d)+(field.value&&!d.field_present?' · No saved values for this field':'')+' · '+fmt(d.total)+' matches · Revision '+e.revision.slice(0,10);
        if(!d.matches?.length){results.append(el('p',!d.covered?'No blocks checked in this range.':field.value&&!d.field_present?'The selected field has no saved values here. Try the whole record or another range.':d.missing?'No matches in checked blocks. Unchecked blocks remain unknown.':'No matching rows in this checked range.'));return}
        renderRows(results,d.matches);
        const pages=el('div',null,'cb-pager');
        if(offset)pages.append(button('Previous',()=>run(Math.max(0,offset-40),d.snapshot)));
        pages.append(el('span',fmt(offset+1)+'–'+fmt(offset+d.matches.length)+' of '+fmt(d.total)));
        if(offset+d.matches.length<d.total)pages.append(button('Next',()=>run(offset+d.matches.length,d.snapshot)));
        results.append(pages);
      }catch(err){
        if(signal.aborted)return;
        note.textContent=err.message;
        global.GatewayIndexBrowser?.recoveryGuide?.(results,err.dexPage);
        if(!err.dexPage&&(nav?.cursor||snapshot&&err.status===409))results.append(button('Restart from page one',()=>run()));
      }finally{
        const restore=!signal.aborted&&doc.activeElement===cancel;
        cancel.remove();
        if(restore){
          const controls=[...results.querySelectorAll('.cb-pager button')];
          (controls.find(b=>b.textContent===paging)||controls[0]||results.querySelector('button')||tools.querySelector('.cb-go'))?.focus();
        }
      }
    }
    // Match the snapshot reader's admission rule. A projected or filtered
    // stream cannot establish the live ranges even if the vial is named sats.
    function positionRules(e){
      for(const b of bottles()){
        const spec=ledgerChoice(e,b);
        if(spec?.mode!=='sat_ranges'||spec.field)continue;
        const {take,fill,reserve}=spec;
        const end=d=>d==='first'?'start':'end';
        return b.label+' · Take sats from the '+end(take)+' · Fill outputs from the '+end(fill)+' · Reserve fees from the '+end(reserve)+'.';
      }
      return null;
    }
    const positions=button('Positions',()=>selectTab('Positions'));
    function selectTab(name){
      const rules=positionRules(entry());
      positions.hidden=!rules;
      mode=name==='Positions'&&!rules?'Records':name;reset();tools.replaceChildren();badge.hidden=true;
      for(const b of tabs.children)b.setAttribute('aria-pressed',String(b.textContent===mode));
      if(!entries.length){
        tabs.hidden=true;
        note.textContent='No indexed collections yet.';
        const start=button('Back to Bitcoin fields',()=>{close();doc.dispatchEvent(new CustomEvent('gateway:recipe-editor'))});
        start.className='cb-go';
        results.append(el('p','Browse Bitcoin fields and write formulas in Table. Saved collections from earlier recipes remain available here.'),start);
        return;
      }
      if(mode!=='Search')tools.append(label('Recipe',recipe));
      if(mode==='Records'){
        populate();return;
      }else if(mode==='Positions'){
        tools.append(label('Sat or position',sat));
        note.textContent=rules+' Enter a sat number or TXID:output:offset.';
      }else if(mode==='Search')tools.append(label('Search in',searchAll));
      else if(mode==='Balances'){
        vial.replaceChildren();for(const c of GatewayCollectionBalances.choices(entry()))option(vial,c.id,c.label);
        tools.append(label('Collection',vial));showKind();
        if(!vial.value)note.textContent='No supported balance collection in this recipe.';
      }else{
        tools.append(label('Start from',direction),label('Position',point));
        const last=funding.value;
        funding.replaceChildren();option(funding,'','Selected recipe only');
        for(const other of entries){
          if(other.id===entry()?.id)continue;
          const usable=GatewayCollections.describe(other).some(b=>!b.steps?.length&&
            ['decoded_tx','decoded_output','value_sats','script_pubkey'].includes(b.source));
          if(usable)option(funding,other.id,other.title+' · '+other.revision.slice(0,10));
        }
        if(funding.options.length>1){
          if([...funding.options].some(o=>o.value===last))funding.value=last;
          tools.append(label('Funding recipe',funding));
        }
        note.textContent='Use a recipe with whole transactions, inputs or both previous output fields.';
      }
      rangeControls();
    }
    function rangeControls(){
      const asOf=asOfMode();
      const latest=asOf?(options.height??listedCoverage(entry()).latest):undefined;
      to.placeholder=asOf?(Number.isSafeInteger(latest)?'Default block '+latest:'Enter a height'):'Last saved';
      if(mode==='Balances'&&vial.value)note.textContent=Number.isSafeInteger(latest)?'Leave the height blank to check block '+fmt(latest)+'.':'Choose a height to check the balance snapshot.';
      if(!asOf)tools.append(label('From',from));
      tools.append(label(asOf?'As of block':'Through',to));
      if(!asOf&&(mode==='Records'||mode==='Search'))tools.append(label('Exact value',value));
      const go=button(mode==='Search'?'Search':'Show',()=>run());go.className='cb-go';tools.append(go);
      results.replaceChildren();showListing();
    }
    recipe.onchange=()=>{
      const focused=doc.activeElement===recipe;
      selectTab(mode);
      if(focused)recipe.focus({preventScroll:true});
    };
    funding.onchange=()=>{reset();showListing();note.textContent=funding.value?'Funding uses its own saved history up to the spend or range end.':'Using the selected recipe only.'};
    direction.onchange=()=>{point.value='';point.placeholder=direction.value==='input'?'i0.2.800000':'Transaction ID:output';reset()};
    vial.onchange=()=>mode==='Records'?vialChanged():(reset(),showKind());field.onchange=fieldChanged;
    for(const control of [value,point,sat,from,to,searchAll])control.oninput=()=>reset();
    tools.onkeydown=e=>{if(e.key==='Enter'&&e.target.tagName==='INPUT'&&e.target!==check){e.preventDefault();run()}};
    const initial=controller.signal;
    api('/api/v1/index/recipe-tracks',{signal:initial}).then(data=>{
      if(initial.aborted)return;
      entries=(data.recipes||[]).filter(e=>e.kind==='alchemy');
      entries.forEach((e,i)=>option(recipe,String(i),e.title));
      const index=entries.findIndex(e=>e.id===options.id);
      if(options.id&&(index<0||options.revision&&entries[index].revision!==options.revision))
        throw Error('This recipe has changed or is unavailable. Reopen its current collection.');
      if(index>=0)recipe.value=String(index);
      if(options.bottle){
        const b=bottles().find(b=>b.id===options.bottle);
        if(!b)throw Error('This collection is unavailable in the selected revision.');
        if(options.field&&!keysFor(b).has(options.field))throw Error('This field cannot be searched individually. Open the whole collection in Table.');
      }
      for(const title of ['Records','Balances','Spend links'])tabs.append(button(title,()=>selectTab(title)));
      tabs.append(positions,button('Search',()=>selectTab('Search')));
      // Restore only the controls. Coverage and rows must always come from a fresh read.
      if(restore){
        const i=entries.findIndex(e=>e.id===restore.id&&e.revision===restore.revision);
        if(i>=0){
          recipe.value=String(i);
          for(const [k,n] of Object.entries(inputs))if(k!=='funding')n.value=restore.inputs[k];
          direction.onchange();
          point.value=restore.inputs.point;
          selectTab(restore.mode);
          if(restore.mode==='Spend links'&&[...funding.options].some(o=>o.value===restore.inputs.funding))funding.value=restore.inputs.funding;
          if(restore.mode==='Spend links')showListing();
          if(['Records','Balances'].includes(mode)&&[...vial.options].some(o=>o.value===restore.bottle)){
            vial.value=restore.bottle;
            if(mode==='Records'){
              vialChanged();
              if([...field.options].some(o=>o.value===restore.field)){field.value=restore.field;fieldChanged()}
              if(restore.snapshot&&ledgerChoice(entry(),selected())){recordView.value='snapshot';recordControls()}
            }else showKind();
          }
          return;
        }
      }
      selectTab(options.query?'Search':'Records');
      if(entries.length&&(options.query||options.bottle))run();
    }).catch(err=>{if(!initial.aborted)note.textContent=err.message});
  }
  // sources() emits the vials for each recipe together. Bounds and the
  // exact transaction ID are fixed for one search. Keep the original order.
  function* transactionGroups(targets){
    let group=[];
    for(const t of targets){
      const first=group[0];
      if(first&&(group.length===12||t.e.id!==first.e.id||t.e.revision!==first.e.revision||
          t.k!==sourceID||first.k!==sourceID)){
        yield group;group=[];
      }
      group.push(t);
    }
    if(group.length)yield group;
  }
  function verifyPositions(d,id,bounds){
    if(d.distinct!=='transaction'||!Array.isArray(d.matches)||!Number.isSafeInteger(d.total)||
       d.total<d.matches.length||d.matches.length&&(!Number.isSafeInteger(d.from)||d.from<0||
         !Number.isSafeInteger(d.to)||d.to<d.from||d.to>2147483647||!(d.covered>0)||
         bounds.from!=null&&d.from<bounds.from||bounds.to!=null&&d.to>bounds.to)||d.matches.some(r=>r.txid!==id||!Number.isSafeInteger(r.height)||r.height<0||
         !Number.isSafeInteger(r.tx_index)||r.tx_index<0||!/^[0-9a-f]{64}$/.test(r.block_hash)||!/^[0-9a-f]{64}$/.test(r.unit)||
         r.height<d.from||r.height>d.to))throw Error('Unverified transaction positions.');
    return d;
  }
  async function readPositionGroup(group,id,read,range){
    const [{e,b,k},...additional]=group;
    try{
      const batch=await read(lookup(e,b,k,id,range,0,additional));
      if(batch.index!==e.id||batch.revision!==e.revision||
         !Array.isArray(batch.results)||batch.results.length!==group.length)return null;
      // Validate the entire envelope before using a single position. A stale
      // or reordered group cannot attach a saved unit to the wrong vial.
      return batch.results.map(({bottle,result},i)=>{
        if(bottle!==group[i].b.id||typeof result.snapshot!=='string'||!/^[a-f0-9]{64}$/.test(result.snapshot)||
           typeof result.field_present!=='boolean'||!Number.isSafeInteger(result.covered)||result.covered<0||
           !Number.isSafeInteger(result.missing)||result.missing<0||!Number.isSafeInteger(result.from)||
           !Number.isSafeInteger(result.to)||!Array.isArray(result.matches)||result.matches.length>range.limit||
           result.matches.length&&!result.field_present)
          throw Error('Invalid grouped transaction lookup.');
        return verifyPositions(result,id,range);
      });
    }catch(err){
      if(err.name==='AbortError')throw err;
      // A failed group is retried individually so one unreadable collection
      // cannot suppress the other sources or hide their coverage.
      return null;
    }
  }
  // One position may be recorded by many vials. Keep every source and
  // never elect a winner when two revisions disagree about a block.
  async function transactionPositions(id,targets,read,bounds={},progress=()=>{}){
    id=id.trim().toLowerCase();
    if(!/^[a-f0-9]{64}$/.test(id))throw Error('Enter a 64-digit hexadecimal transaction ID.');
    const positions=new Map(),hashes=new Map(),reports=[];
    let incomplete=false,conflict=false;
    const range={...bounds,limit:200,distinct:'transaction'};
    for(const group of transactionGroups(targets)){
      let batch;
      for(const [i,{e,b,k}] of group.entries()){
        const source={id:e.id,title:e.title,revision:e.revision,bottle:b.id,collection:b.label};
        progress(reports.length+1,targets.length,source);
        try{
          if(i===0&&group.length>1)batch=await readPositionGroup(group,id,read,range);
          const d=batch?batch[i]:verifyPositions(await read(lookup(e,b,k,id,range)),id,bounds);
          const partial=!!(d.missing||!d.covered||!d.field_present||d.total>d.matches.length||e.coverage_error);
          incomplete||=partial;
          const limit=d.total>d.matches.length?' · Showing '+fmt(d.matches.length)+' of '+fmt(d.total)+' positions':'';
          const report={...source,coverage:coverage(d)+limit,total:d.total,partial};
          reports.push(report);
          for(const row of d.matches){
            const key=row.height+'/'+row.tx_index;
            if(hashes.has(row.height)&&hashes.get(row.height)!==row.block_hash)conflict=true;
            hashes.set(row.height,row.block_hash);
            if(!positions.has(key))positions.set(key,{row,sources:[]});
            const position=positions.get(key);
            if(!position.sources.some(s=>s.id===report.id&&s.revision===report.revision&&s.bottle===report.bottle))
              position.sources.push({...report,unit:row.unit});
          }
        }catch(err){
          if(err.name==='AbortError')throw err;
          incomplete=true;reports.push({...source,error:err.message});
        }
      }
    }
    const rows=conflict?[]:[...positions.values()].sort((a,b)=>a.row.height-b.row.height||a.row.tx_index-b.row.tx_index);
    return {positions:rows,reports,checked:reports.length,conflict,incomplete:incomplete||conflict};
  }
  async function findTransaction(id,read,progress){
    const data=await read('/api/v1/index/recipe-tracks');
    return transactionPositions(id,sources((data.recipes||[]).filter(e=>e.kind==='alchemy'),true),read,{},progress);
  }
  function transactionSummary({positions,checked,conflict,incomplete}){
    if(conflict)return 'Saved sources disagree about the block hash. Refresh the indexes before navigating.';
    if(!checked)return 'No saved transaction collections yet.';
    const count=positions.length;
    return (count?fmt(count)+' saved transaction position'+(count===1?'':'s')+'.':'No match in the checked collections.')+
      (incomplete?' Some results or coverage are incomplete.':' Saved ranges only.');
  }
  global.GatewayCollectionBrowser={open,close,mount,dismiss,openSavedPosition,findTransaction,transactionSummary};
})(window);
