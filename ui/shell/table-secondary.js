'use strict';
// The browser stores only a selection and the cursors for its current query.
// The service owns the source revision, the index and the order of equal keys.
(function(host){
  const endpoint='/api/v1/table/secondary';
  const kinds=new Map([['bitcoin','Bitcoin data'],['segments','Long run'],['live','Live data'],
    ['calculation','Calculation'],['live-calculation','Live calculation'],['hashes','Block hashes'],
    ['table-import','Imported table']]);
  const types=new Map([['integer','Integer'],['text','Text'],['boolean','Boolean']]);
  const fmt=n=>n.toLocaleString('en-US');
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const usable=s=>s&&(s.state==='ready'||s.state==='partial')&&s.revision;
  const pin=({kind,id,revision})=>({kind,...(id?{id}:{}),revision});
  const sameSource=(data,s)=>data&&data.from===s.from&&data.to===s.to&&data.source?.kind===s.kind&&
    data.source.id===s.id&&data.source.revision===s.revision;
  function defaultType(field,index){
    if(index?.types?.length===1&&types.has(index.types[0]))return index.types[0];
    if(['coinbase','has_witness','spendable','script_candidate','is_push'].includes(field))return 'boolean';
    return /hash|txid|address|script_pubkey|script_sig|hex|^data$|merkle_root|token_bytes|^error$/i.test(field)?'text':'integer';
  }
  // Integer keys never pass through Number. Text, even "0001" or the empty
  // string, must arrive exactly as the user entered it.
  function bounds(mode,kind,a,b,openA,openB){
    if(mode==='browse')return {};
    const value=s=>{
      if(kind==='integer'){
        s=s.trim();
        check(/^(?:0|-?[1-9]\d{0,1233})$/.test(s),'Enter a whole number without separators. Choose Text to keep leading zeros.');
      }
      if(kind==='boolean')check(s==='true'||s==='false','Choose true or false.');
      return {kind,value:s};
    };
    if(mode==='exact')return {lower:value(a),upper:value(a)};
    const lower=a!==''?value(a):null,upper=b!==''?value(b):null;
    check(lower||upper,'Enter a lower or upper bound, or choose Browse all.');
    if(lower&&upper){
      const compare=v=>kind==='integer'?BigInt(v.value):v.value;
      check(compare(lower)<=compare(upper),'The lower bound exceeds the upper bound.');
      check(lower.value!==upper.value||!openA&&!openB,'Equal bounds must both be inclusive.');
    }
    return {...(lower?{lower,lower_open:openA}:{}),...(upper?{upper,upper_open:openB}:{})};
  }

  function mount({doc,node,button,id,tabs,panel,message,activate,render,checked,indexTabs}){
    const win=doc.defaultView;
    const make=(tag,key,cls)=>id(node(tag,null,cls),'secondary-'+key);
    const action=(key,label,fn,cls)=>button('secondary-'+key,label,fn,null,cls);
    const append=(select,key,text)=>{const option=node('option',text);option.value=key;select.append(option);};
    const select=(key,choices=[])=>{
      const el=make('select',key);
      for(const [k,name] of choices)append(el,k,name);
      return el;
    };
    const label=(name,el)=>{
      const item=node('label',null,'tf-index-bound');item.append(node('span',name),el);return item;
    };
    const tab=action('tab','Indexes',()=>activate());
    const page=make('section','page','tf-index-page');
    tab.setAttribute('aria-controls',page.id);tab.setAttribute('aria-pressed','false');
    page.hidden=true;tabs.append(tab);panel.append(page);
    const selection=node('div',null,'tf-secondary-selection');
    const source=select('source'),table=select('table'),field=select('field');
    const refresh=action('refresh','Refresh',()=>load(true));
    const line=node('div',null,'tf-secondary-context'),context=make('p','context','tf-description');
    const saved=select('saved');saved.setAttribute('aria-label','Jump to a saved index');
    line.append(context,saved,action('manage-fields','Saved fields…',()=>doc.dispatchEvent(new host.CustomEvent('gateway:manage-fields'))));
    selection.append(label('Saved source',source),label('Table',table),label('Field',field),refresh);
    const summary=make('div','summary','tf-secondary-summary');
    const caption=make('strong','state'),detail=node('span',null,'tf-description');
    caption.setAttribute('role','status');
    const info=node('div');info.append(caption,detail);
    const build=action('build','Build index',()=>repairNeeded()?confirm('repair'):write('build'));
    const remove=action('remove','Remove…',()=>confirm('remove'));
    const cancel=action('cancel','Cancel build',cancelWork);
    const meter=node('progress');meter.setAttribute('aria-label','Parts indexed');
    summary.append(info,meter,build,remove,cancel);
    const confirmation=make('div','review','tf-index-confirm'),warning=node('span');
    const keep=action('keep','Cancel',()=>{const target=review==='remove'?remove:build;dismiss();target.focus();});
    const proceed=action('confirm','',()=>{if(review)write(review);});
    confirmation.append(warning,keep,proceed);
    const form=make('form','form','tf-secondary-form');
    form.setAttribute('role','search');form.setAttribute('aria-label','Search a saved field');
    const mode=select('mode',[['browse','Browse all'],['exact','Equals'],['range','Range']]);
    const type=select('type',types);
    const order=select('order',[['asc','Ascending'],['desc','Descending']]);
    const submit=action('search','Search',null,'tf-primary');submit.type='submit';
    const stop=action('stop','Cancel search',cancelWork);
    const inputs=node('div',null,'tf-secondary-bounds');
    function bound(key,title){
      const group=node('div',null,'tf-secondary-bound');
      const text=make('input',key);text.type='text';text.autocomplete='off';text.spellcheck=false;
      text.autocapitalize='off';
      const boolean=select(key+'-boolean',[['','Any'],['true','True'],['false','False']]);
      const choice=select(key+'-open',[['closed','Inclusive'],['open','Exclusive']]);
      choice.setAttribute('aria-label',title+' comparison');
      const heading=node('span',title),line=node('div');line.append(text,boolean,choice);
      group.append(heading,line);inputs.append(group);
      return {group,heading,choice,text,boolean,get value(){return type.value==='boolean'?boolean.value:text.value;}};
    }
    const low=bound('lower','Lower bound'),high=bound('upper','Upper bound');
    const typeLabel=label('Value type',type);
    form.append(label('Match',mode),typeLabel,inputs,label('Order',order),submit,stop);
    const hint=make('p','hint','tf-description');
    const status=make('div','status','tf-status');status.setAttribute('role','status');
    const notify=(text='',bad=false)=>message(text,bad,status);
    const results=make('section','results','tf-source-results');
    const nav=node('div',null,'tf-index-pages');
    const position=make('span','position');position.setAttribute('role','status');
    const back=action('prev','Previous',()=>search('back'));
    const next=action('next','Next',()=>search('next'));
    nav.append(position,back,next);
    const scroll=node('div',null,'tf-source-scroll');scroll.tabIndex=0;
    scroll.setAttribute('aria-label','Matching rows in the saved source');
    const grid=make('table','grid','tf-source-grid');grid.setAttribute('aria-label','Matching saved rows');scroll.append(grid);
    results.append(nav,scroll);
    page.append(selection,line,summary,confirmation,form,hint,status,results);

    let visible=false,locked=false,busy=null,review=null,selectionKey,report;
    let sources=[],trail=[],cursor='',query='',generation=0;
    const selected=()=>sources[source.selectedIndex];
    const pair=b=>({field:b.text,bool:b.boolean,comparison:b.choice,get value(){return b.value;}});
    const view=host.GatewayTableResultView?.create({doc,grid,anchor:scroll,prefix:'tf-secondary-export-',
      order,mode,type,low:pair(low),high:pair(high),configure,search:()=>search(),notify});
    const current=()=>report?.indexes.find(i=>i.table===table.value&&i.field===field.value);
    const repairNeeded=()=>current()?.state==='damaged';
    const active=()=>visible&&!locked;
    const hasSelection=()=>active()&&report&&table.selectedIndex>=0&&field.selectedIndex>=0;
    const canSearch=()=>hasSelection()&&report.fields.get(table.value)?.includes(field.value);
    const target=()=>({source:pin(selected()),table:table.value,field:field.value});
    // Keep stored field identifiers for requests. Use the same visible captions
    // as the main Table and preserve the spelling of user-created columns.
    const rawSource=()=>['bitcoin','segments','live','hashes'].includes(selected()?.kind);
    const tableLabel=name=>{
      const sheet=host.GatewayBitcoinSheet;
      if(name==='header')return 'Block headers';
      if(name==='operations')return sheet?.titles?.script||'Script tokens';
      return Object.hasOwn(sheet?.titles||{},name)?sheet.titles[name]:name;
    };
    const fieldLabel=name=>{
      const sheet=host.GatewayBitcoinSheet;
      if(!rawSource()||!sheet?.display||!name||Object.hasOwn(Object.prototype,name))return name;
      return sheet.display(name);
    };
    const indexLabel=(scope,key)=>tableLabel(scope)+' / '+fieldLabel(key);
    function dismiss(){review=null;confirmation.hidden=true;}
    function clearRows(){
      view?.clear();++generation;trail=[];cursor=query='';results.hidden=true;grid.replaceChildren();
      delete results.dataset.mode;position.textContent='';
    }
    function abort(){
      busy?.controller.abort();busy=null;
    }
    function invalidate(){
      abort();dismiss();clearRows();notify();
    }
    function sync(){
      showSource();
      const state=busy?.name,writing=state==='build'||state==='remove';
      const finding=state==='filter',building=state==='build';
      const hasFields=!!canSearch(),chosen=!!hasSelection(),index=current();
      source.disabled=locked||writing||!sources.length;
      refresh.disabled=locked||writing||state==='sources';
      table.disabled=field.disabled=saved.disabled=!chosen||writing;
      table.parentElement.hidden=field.parentElement.hidden=summary.hidden=!chosen;
      saved.hidden=!chosen||!report.indexes.length;
      form.hidden=!hasFields;
      build.hidden=!hasFields||writing||index?.state==='ready';
      remove.hidden=!index||writing;
      cancel.hidden=!building;
      meter.hidden=!building;
      if(building&&count(index?.parts)&&index.total_parts>0){
        meter.max=index.total_parts;meter.value=index.parts;
      }else meter.removeAttribute('value');
      build.textContent=repairNeeded()?'Rebuild…':index?.state==='updating'?'Resume build':index?'Update index':'Build index';
      if(chosen){
        const counts=[];
        if(count(index?.rows))counts.push(fmt(index.rows)+' rows');
        if(count(index?.keys))counts.push(fmt(index.keys)+' keys');
        if(count(index?.bytes))counts.push(fmt(index.bytes)+' bytes');
        if(index?.types?.length)counts.push(index.types.map(k=>types.get(k)).join(', '));
        const parts=count(index?.parts)&&count(index?.total_parts)?fmt(index.parts)+' of '+fmt(index.total_parts)+' parts':'';
        const [title,info]=building?['Building index…',parts]:
          state==='remove'?['Removing index…','']:
          !hasFields?['Field unavailable','This field is no longer saved. You can remove its index.']:
          repairNeeded()?['Index needs attention','Refresh the source or rebuild this index.']:
          index?.state==='ready'?['Index ready',counts.join(' · ')]:
          index?.state==='updating'?['Build paused',[parts,'Resume to finish indexing.'].filter(Boolean).join(' · ')]:
          index?['Index out of date','Search scans the current saved rows.']:
          ['No index','Search scans saved rows. Build an index for repeated searches.'];
        if(caption.textContent!==title)caption.textContent=title;
        detail.textContent=info;
        page.dataset.state=building?'building':index?.state||'none';
      }else delete page.dataset.state;
      for(const el of form.elements)el.disabled=writing||!hasFields;
      submit.hidden=finding;stop.hidden=!finding;
      back.disabled=trail.length<2;next.disabled=!cursor;
      back.hidden=next.hidden=back.disabled&&next.disabled;
      if(!hasFields)hint.hidden=true;
    }
    function configure(reset=false){
      const browse=mode.value==='browse',range=mode.value==='range',bool=type.value==='boolean';
      form.dataset.mode=mode.value;
      typeLabel.hidden=inputs.hidden=browse;
      high.group.hidden=!range;
      for(const item of [low,high]){
        const title=!range?'Exact value':item===low?'Lower bound':'Upper bound';
        item.heading.textContent=title;
        item.text.setAttribute('aria-label',title);item.boolean.setAttribute('aria-label',title);
        item.choice.hidden=!range;
        item.text.hidden=bool;item.boolean.hidden=!bool;
        item.text.placeholder=range?(item===low?'No minimum':'No maximum'):type.value==='text'?'Exact text':'Whole number';
        item.boolean.options[0].hidden=!range;
        if(reset){item.text.value='';item.choice.value='closed';item.boolean.value=range?'':'true';}
      }
      hint.textContent=browse?'':type.value==='text'?'Text is case sensitive. Spaces and leading zeros count.':
        range?'Leave one end blank for a one-sided search.':'';
      hint.hidden=!hint.textContent;
    }
    function showSource(){
      const s=selected();
      if(!s){context.textContent='';return;}
      const notes=[];
      if(!report||s.name!==kinds.get(s.kind)){
        notes.push(kinds.get(s.kind));
        if(count(s.from)&&count(s.to))notes.push('Blocks '+fmt(s.from)+'–'+fmt(s.to));
      }else{
        const n=[...report.fields.values()].reduce((sum,fields)=>sum+fields.length,0);
        notes.push(fmt(n)+(n===1?' field':' fields')+' in '+fmt(report.fields.size)+(report.fields.size===1?' table':' tables'));
      }
      const spans=report?.coverage?.[table.value+'.'+field.value];
      if(spans||s.state==='partial'&&(!report||s.kind!=='bitcoin')){
        const saved=spans||s.coverage||[];
        const label=saved.slice(0,3).map(r=>fmt(r.from)+(r.from===r.to?'':'–'+fmt(r.to)));
        if(saved.length>3)label.push(fmt(saved.length-3)+' more ranges');
        notes.push('Partial range. Results cover saved rows only.'+(label.length?' Checked '+label.join(', ')+'.':'')+
          (s.target_to>s.to?' Target '+fmt(s.target_to)+'.':''));
      }
      if(s.kind==='calculation'||s.kind==='live-calculation')
        notes.push(new Set(checked()).has(s.revision)?'Replayed in this session.':'Saved only · not replayed in this session.');
      context.textContent=notes.join(' · ');
    }
    function chooseField(){
      view?.select(JSON.stringify([table.value,field.value]));
      type.value=defaultType(field.value,current());
      mode.value='browse';order.value='asc';configure(true);sync();
    }
    function chooseTable(preferred,preserve=false){
      field.replaceChildren();
      const fields=new Set(report.fields.get(table.value));
      for(const i of report.indexes)if(i.table===table.value)fields.add(i.field);
      for(const name of fields)append(field,name,fieldLabel(name));
      if(fields.has(preferred)){
        field.value=preferred;
        if(preserve){configure();sync();return;}
      }else if(fields.has('value_sats'))field.value='value_sats';
      chooseField();
    }
    // A newer save can omit a column that used to be indexed. Keep those
    // entries reachable for removal, without querying the missing column.
    function populate(preserve){
      const oldTable=table.value,oldField=field.value;
      const tables=new Set(report.fields.keys());
      saved.replaceChildren();table.replaceChildren();
      append(saved,'','Saved indexes ('+fmt(report.indexes.length)+')');
      for(const [n,i] of report.indexes.entries()){
        tables.add(i.table);
        append(saved,String(n),indexLabel(i.table,i.field)+' · '+i.state);
      }
      for(const name of tables)append(table,name,tableLabel(name));
      if(preserve&&tables.has(oldTable))table.value=oldTable;
      else if(report.fields.get('outputs')?.includes('value_sats'))table.value='outputs';
      chooseTable(preserve?oldField:null,preserve&&table.value===oldTable);
    }
    function readReport(data){
      const s=selected();
      check(sameSource(data,s)&&data.fields&&typeof data.fields==='object'&&
        Array.isArray(data.indexes??[]),'The source changed. Refresh the list of saved sources.');
      const fields=new Map(Object.entries(data.fields).filter(([,list])=>Array.isArray(list)&&list.length&&list.every(k=>typeof k==='string')));
      const indexes=data.indexes||[];
      for(const item of indexes)check(item&&typeof item.etag==='string'&&item.etag&&
        typeof item.table==='string'&&typeof item.field==='string'&&
        (!item.types||Array.isArray(item.types)&&item.types.every(k=>types.has(k)))&&
        ['ready','updating','stale','damaged'].includes(item.state),'Unexpected index state. Refresh the source.');
      return {fields,indexes,coverage:data.field_coverage||{}};
    }
    async function request(op,data){
      op.controller.signal.throwIfAborted();
      const response=await win.fetch(endpoint,{method:'POST',headers:{'Content-Type':'application/json'},
        credentials:'same-origin',cache:'no-store',body:JSON.stringify(data),
        signal:AbortSignal.any([op.controller.signal,AbortSignal.timeout(95000)])});
      const result=await response.json().catch(()=>null);
      op.controller.signal.throwIfAborted();
      if(!response.ok||!result)throw Object.assign(Error(result?.error||result?.message||
        'Could not read the selected source.'),{status:response.status});
      return result;
    }
    async function perform(name,work){
      if(!active())return;
      abort();dismiss();notify();
      const op=busy={name,controller:new AbortController()};
      sync();
      try{await work(op);}
      catch(e){
        if(busy!==op)return;
        // A manifest can pass inspection before a query discovers a corrupt
        // shard. Offer repair for that field without changing its saved etag.
        if(name==='filter'&&e.status===409&&current()?.state==='ready'&&/rebuild|damaged|invalid .*index/i.test(e.message)){
          current().state='damaged';populate(true);
        }
        const why=e.name==='TimeoutError'?'The request timed out.':String(e.message||e).slice(0,350);
        notify(why+(e.status===409?' Refresh to check the current source and index.':''),true);
      }finally{
        if(busy===op){
          busy=null;
          if(name==='build'||name==='remove')populate(true);
          sync();
          if(name==='filter'&&!results.hidden)results.scrollIntoView({behavior:'instant',block:'nearest'});
        }
      }
    }
    function load(refreshSources,notice=''){
      if(!active())return;
      invalidate();report=null;
      if(refreshSources){sources=[];source.replaceChildren();showSource();}
      perform(refreshSources?'sources':'describe',async op=>{
        if(refreshSources){
          notify('Checking saved sources…');
          const result=await request(op,{action:'sources'});
          check(Array.isArray(result.sources),'Could not list saved sources.');
          sources=result.sources.filter(s=>s&&kinds.has(s.kind));
          for(const [i,s] of sources.entries()){
            const range=count(s.from)&&count(s.to)?fmt(s.from)+'–'+fmt(s.to)+' · ':'';
            append(source,String(i),range+(s.state==='ready'?'':s.state+' · ')+(s.name||kinds.get(s.kind)));
          }
          if(!sources.length){notify('Save Bitcoin data or a calculation to search it here.');return;}
          const initial=sources.find(s=>JSON.stringify(pin(s))===selectionKey)||
            sources.find(s=>s.kind==='bitcoin'&&usable(s))||sources.find(usable)||sources[0];
          source.selectedIndex=sources.indexOf(initial);
        }
        showSource();
        const s=selected(),key=JSON.stringify(pin(s)),same=key===selectionKey;
        selectionKey=key;
        if(!usable(s)){
          notify('This source is '+(s.state||'unavailable')+'. Recheck it in its original tab, then refresh here.');return;
        }
        notify('Reading fields…');
        const data=await request(op,{action:'describe',source:pin(s)});
        report=readReport(data);
        showSource();populate(same);
        if(!report.fields.size&&!report.indexes.length){notify('No fields are available throughout this saved range.');return;}
        notify(notice);
      });
    }
    function confirm(reason){
      if(!hasSelection()||!current())return;
      invalidate();sync();review=reason;
      const repair=reason==='repair';
      warning.textContent=(repair?'Rebuild':'Remove')+' the secondary index for '+indexLabel(table.value,field.value)+
        '? The saved source rows will stay in place.';
      proceed.textContent=repair?'Rebuild index':'Remove index';
      proceed.classList.toggle('tf-rc9-danger',!repair);
      confirmation.hidden=false;keep.focus();
    }
    function write(reason){
      const remove=reason==='remove',repair=reason==='repair';
      if(!hasSelection()||!remove&&!canSearch())return;
      if((remove||repair)&&review!==reason)return;
      const selection=target();
      invalidate();
      const action=remove?'remove':'build';
      perform(action,async op=>{
        let first=true;
        const scope=selection.table==='header'?'blocks':selection.table==='operations'?'script':selection.table;
        const track=indexTabs?.fields?.().find(f=>f.scope===scope&&f.field===selection.field)?.track;
        const def=!remove&&track?await indexTabs.register?.(track):null;
        do{
          const previous=current()?.etag||'';
          const data=await request(op,{action,...selection,previous,...(!remove&&!def?.automatic?{manual:true}:{}),...(first&&repair?{repair:true}:{})});
          first=false;
          report=readReport(data);
          indexTabs?.changedRows();
          const index=current();
          if(remove){
            check(!index,'The index is still listed. Refresh to check its current state.');
            notify('Index removed. You can still search the saved rows.');break;
          }
          check(index&&['ready','updating'].includes(index.state),'The build stopped. Refresh to check the latest saved part.');
          if(index.state==='ready'){notify('Index built. Search to use it.');break;}
          check(index.etag!==previous,'The build made no progress. Refresh the source before resuming.');
          sync();
        }while(true);
      });
    }
    function cancelWork(){
      const building=busy?.name==='build';
      invalidate();sync();
      if(building)load(false,'Build stopped. Completed parts are kept.');
      else notify('Search cancelled.');
    }
    function search(direction){
      if(!canSearch()||busy)return;
      const pages=direction==='next'?[...trail,cursor]:direction==='back'?trail.slice(0,-1):[''];
      const after=pages.at(-1),expected=direction?query:'';
      invalidate();
      perform('filter',async op=>{
        const limits=bounds(mode.value,type.value,low.value,high.value,low.choice.value==='open',high.choice.value==='open');
        notify('Searching saved rows…');
        const choice=target();
        const boundsQuery={...limits,...view?.options(),reverse:order.value==='desc',limit:10,...(after?{cursor:after}:{})};
        const data=await request(op,{action:'filter',...choice,...boundsQuery});
        check(sameSource(data,selected())&&data.table===table.value&&data.field===field.value&&
          typeof data.query==='string'&&data.query&&(!expected||data.query===expected)&&
          ['index','scan'].includes(data.mode)&&Array.isArray(data.rows)&&data.rows.length<=10&&
          data.rows.every(r=>types.has(r?.key?.kind)&&typeof r.key.value==='string')&&
          (!data.next||typeof data.next==='string'&&!pages.includes(data.next)),'Invalid result page. Refresh the source.');
        const mixed=current()?.types?.length!==1||new Set(data.rows.map(r=>r.key.kind)).size>1;
        const rows=data.rows.map(({key,location,part,row})=>({
          ...(location||{}),...(!count(location?.height)?{part,row}:{}),
          value:key.value,...(mixed?{type:key.kind}:{})
        }));
        const version=generation;
        if(rows.length)render(rows,grid,()=>version===generation&&active()&&panel.open);
        view?.show(data,boundsQuery,(args,signal)=>request({controller:{signal}},{action:'filter',...choice,...args}));
        trail=pages;cursor=data.next||'';query=data.query;
        results.dataset.mode=data.mode;
        const matches=count(data.total)?fmt(data.total)+(data.total===1?' match':' matches'):
          fmt(rows.length)+(rows.length===1?' row':' rows');
        const absent=count(data.missing)&&data.missing?' · '+fmt(data.missing)+(data.missing===1?' missing value':' missing values'):'';
        const scope=data.partial?' in checked blocks':'';
        position.textContent=(data.mode==='index'?'Used index':'Scanned saved rows')+' · '+
          (rows.length?matches+scope+' · Page '+fmt(trail.length):'No matching saved rows'+scope)+absent;
        scroll.scrollLeft=scroll.scrollTop=0;results.hidden=false;
        notify((data.mode==='index')!==(current()?.state==='ready')?'The index changed. Refresh to check its status.':'');
      });
    }
    source.onchange=()=>load(false);
    saved.onchange=()=>{
      const index=report.indexes[saved.selectedIndex-1];
      if(index){invalidate();saved.selectedIndex=0;table.value=index.table;chooseTable(index.field);}
    };
    table.onchange=()=>{invalidate();chooseTable();};
    field.onchange=()=>{invalidate();chooseField();};
    form.onsubmit=e=>{e.preventDefault();search();};
    form.oninput=e=>{
      view?.input(e.target);invalidate();
      if(e.target===mode||e.target===type)configure(e.target===mode);
      sync();
    };
    function suspend(){
      visible=false;page.hidden=true;tab.setAttribute('aria-pressed','false');
      invalidate();report=null;
    }
    function show(on){
      if(!on){suspend();return;}
      if(visible)return;
      visible=true;page.hidden=false;tab.setAttribute('aria-pressed','true');
      if(locked)sync();else load(true);
    }
    function lock(disabled){
      if(locked===!!disabled)return;
      tab.disabled=locked=!!disabled;
      if(!visible)return;
      if(locked){invalidate();sync();}else load(true);
    }
    return {show,suspend,lock};
  }
  host.GatewayTableSecondary={mount,bounds,defaultType};
})(typeof window==='undefined'?globalThis:window);
