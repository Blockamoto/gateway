'use strict';
// Read saved columns only. A remote definition is compared with a locally
// validated recipe and is never used as input to a worker or an evaluator.
(function(host){
  const fmt=n=>n.toLocaleString('en-US');
  const pageSize=25;
  const valid=n=>Number.isSafeInteger(n)&&n>=0;
  const check=(ok,why)=>{if(!ok)throw Error(why);};
  const range=r=>fmt(r.from)+(r.from===r.to?'':'–'+fmt(r.to));
  const intervals=spans=>spans.map(range).join(', ');
  const views=host.GatewayGlobalTables;
  async function read(path,signal,data){
    const options={cache:'no-store',credentials:'same-origin',signal:AbortSignal.any([signal,AbortSignal.timeout(95000)])};
    if(data)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
    const response=await host.fetch('/api/v1/table/'+path,options);
    const result=await response.json();
    signal.throwIfAborted();
    check(response.ok,result.error||'Saved data changed. Refresh the table.');
    return result;
  }
  function mount({doc,parent,footer,signal,display,open,main,redraw,selected,restore,model,position}){
    const el=(tag,text='',id='',cls='')=>{
      const node=doc.createElement(tag);
      if(text)node.textContent=text;
      if(id)node.id='tf-saved-'+id;
      if(cls)node.className=cls;
      return node;
    };
    const button=(label,id,action,cls)=>{
      const b=el('button',label,id,cls);b.type='button';b.onclick=action;return b;
    };
    const control=(tag,id,label,options=[])=>{
      const node=el(tag,'',id);node.setAttribute('aria-label',label);
      for(const [value,title] of options)node.append(new Option(title,value));
      return node;
    };
    const status=el('div','','status','ti-message');status.setAttribute('role','status');
    const notify=(text,error=false)=>{status.textContent=text;status.toggleAttribute('data-error',error);};
    const tabs=views.tabs(model,notify),states=new Map();
    const entries=()=>Array.from(tabs.current().values(),v=>({id:v.id,name:v.caption,saved:true}));
    const titleFor=id=>id&&tabs.current().get(id)?.caption;
    const edit=id=>{
      const child=tabs.current().get(id)?.child;
      if(child)host.GatewayTableChildren.edit(child.name);
      else if(id===current?.id){toggleSearch(true);field.focus();}
    };
    const page=el('section','','sheet','ti-page');
    page.hidden=true;page.setAttribute('role','tabpanel');parent.insertBefore(page,footer);
    const head=el('div','','','ti-heading'),title=el('div','','','ti-title'),name=el('h3','','name');
    const coverage=el('span','','coverage'),context=el('div','','context');
    title.append(name,coverage);
    const editTable=button('Edit table','edit',()=>edit(current.id));
    const all=button('All fields','all',()=>choose(current.group,'',scope,bounds));
    const refreshBtn=button('Refresh','refresh',()=>load(true));
    const stopBtn=button('Stop','stop',()=>{stop();notify('Stopped. Refresh to check the saved results.');});
    head.append(title,all,editTable,refreshBtn,stopBtn,button('Close tab','close',()=>{
      const previous=current;tabs.close(current);main(true);states.delete(previous.id);redraw();
    }));
    const info=el('details','','ranges','tf-help'),form=el('form','','filter');
    const field=control('select','column','Search column');
    const query=control('input','query','Exact value'),upper=control('input','upper','Upper bound');
    const mode=control('select','match','Match',[['exact','Equals'],['range','Range']]);
    const kind=control('select','type','Value type',[['text','Text'],['integer','Integer'],['boolean','Boolean']]);
    const order=control('select','order','Original position order',[['asc','First to last'],['desc','Last to first']]);
    for(const node of [query,upper]){node.type='text';node.autocomplete='off';node.spellcheck=false;node.maxLength=65536;}
    const search=el('button','Search','search','ti-primary');search.type='submit';
    const clear=button('Clear','clear',()=>{query.value=upper.value='';filter=null;offset=0;load();});
    const inputs=el('div','','values');inputs.append(query,upper);
    form.setAttribute('role','search');form.append(field,mode,kind,inputs,search,clear);
    const rangeBox=el('details','','bounds'),rangeTitle=el('summary','Block range');
    const rangeForm=el('form','','interval'),from=control('input','from','From block'),to=control('input','to','Through block');
    for(const n of [from,to]){n.type='text';n.inputMode='numeric';n.maxLength=10;n.autocomplete='off';n.pattern='[0-9]*';}
    from.placeholder='First saved';to.placeholder='Last saved';
    const wrapLabel=(title,item)=>{const label=el('label',title);label.append(item);return label;};
    const apply=el('button','Apply','apply');apply.type='submit';
    rangeForm.append(wrapLabel('From block',from),wrapLabel('Through block',to),apply,button('All blocks','reset-range',()=>{
      from.value=to.value='';applyRange();
    }));
    rangeBox.append(rangeTitle,rangeForm);
    const tools=el('div','','tools');
    const toggleSearch=expanded=>{
      page.toggleAttribute('data-options',expanded);
      options.setAttribute('aria-expanded',String(expanded));
    };
    const options=button('Search & order','options',()=>toggleSearch(!page.hasAttribute('data-options')));
    options.setAttribute('aria-controls','tf-saved-filter tf-saved-order tf-saved-size');
    toggleSearch(false);
    tools.append(options,rangeBox,info);
    const wrap=el('div','','viewport','ti-grid-wrap'),grid=el('table','','grid','ti-grid');
    const nav=el('div','','nav','ti-heading'),prev=button('Previous','prev',()=>{offset=Math.max(0,offset-size);load();}),
      next=button('Next','next',()=>{offset+=size;load();});
    const sizeSelect=control('select','size','Rows per page',[['25','25 rows'],['10','10 rows'],['1','1 row'],['50','50 rows'],['100','100 rows']]);
    nav.append(status,order,sizeSelect,prev,next);wrap.append(grid);page.append(head,context,tools,form,nav,wrap);
    let current,pins,task,timer,jump,scope=null,bounds={},size=pageSize,offset=0,filter=null,missingParent=false,building=false,stamp='';
    let desired='',pendingScope,manualType=false;
    const currentBook=()=>host.GatewayTableChildren.books().find(b=>b.data.recipe.child.name===current?.name);
    const trackKey=f=>current.child?f.field:f.track;
    const selectedField=()=>pins?.columns.find(f=>trackKey(f)===field.value);
    const effective=()=>scope?.from!=null?{from:scope.from,to:scope.to}:bounds;
    function busy(value,background=false){
      page.setAttribute('aria-busy',String(value));
      stopBtn.hidden=!value;refreshBtn.disabled=value;
      for(const node of form.elements)node.disabled=(value&&!background)||!field.options.length;
      for(const node of [prev,next])node.disabled=value||node.dataset.allowed!=='true';
      for(const node of info.querySelectorAll('button,input'))node.disabled=value;
      order.disabled=sizeSelect.disabled=value;
    }
    function stop(){
      clearTimeout(timer);timer=null;
      task?.abort();task=null;building=false;busy(false);
    }
    function hide(){
      if(current)states.set(current.id,{offset,filter,field:field.value||desired,order:order.value,text:query.value,upper:upper.value,
        kind:kind.value,manualType,mode:mode.value,scope,bounds,size,stamp,options:page.hasAttribute('data-options'),left:wrap.scrollLeft,top:wrap.scrollTop});
      current=null;missingParent=false;stop();page.hidden=true;grid.replaceChildren();pins=null;
    }
    function show(id){
      if(current)hide();
      current=tabs.current().get(id);
      if(!current){main(true);return;}
      name.textContent=current.caption;page.hidden=false;tabs.persist(id);
      editTable.hidden=!current.child;all.hidden=!current.focus;
      const state=states.get(id)||{};
      manualType=!!state.manualType;
      toggleSearch(!!state.options);
      rangeBox.open=info.open=false;
      bounds=state.bounds||{};scope=state.scope||null;
      offset=state.offset||0;filter=state.filter||null;stamp=state.stamp||'';
      size=state.size||pageSize;sizeSelect.value=String(size);
      order.value=state.order||'asc';query.value=state.text||'';upper.value=state.upper||'';
      kind.value=state.kind||'text';mode.value=state.mode||'exact';desired=state.field||'';
      if(pendingScope!==undefined){resetScope(pendingScope.target,pendingScope.limits);pendingScope=undefined;}
      field.replaceChildren();configure();load(true,state);
    }
    function resetScope(value,limits={}){
      scope=value;bounds=limits;offset=0;filter=null;query.value=upper.value='';pins=null;missingParent=false;
    }
    function choose(group,focus='',target=null,limits={}){
      const def=tabs.get(group,focus);
      if(!def)return;
      jump?.abort();pendingScope={target,limits};
      try{tabs.add(def);}catch(e){notify(e.message,true);pendingScope=undefined;return;}
      redraw();
      if(current?.id===def.id){pendingScope=undefined;resetScope(target,limits);load(true);}
      else open(def.id,true);
    }
    function applyRange(){
      const picked={};
      if(from.value) picked.from=Number(from.value);
      if(to.value) picked.to=Number(to.value);
      if(Object.values(picked).some(v=>!valid(v)||v>4294967295)||picked.from>picked.to){
        notify('Enter a whole block number. The end must be at or after the start.',true);return;
      }
      scope=null;bounds=picked;offset=0;rangeBox.open=false;pins=null;load(true);
    }
    rangeForm.onsubmit=e=>{e.preventDefault();applyRange();};
    function paintContext(){
      context.replaceChildren();
      if(scope){
        const text=el('span',scope.label);text.title=scope.label;
        context.append(text,button('Show all rows','unpin',()=>{resetScope(null);load(true);}));
      }
      const range=effective();
      rangeTitle.textContent=range.from==null&&range.to==null?'Block range':range.from===range.to?'Block '+fmt(range.from):
        'Blocks '+(range.from==null?'first':fmt(range.from))+'–'+(range.to==null?'last':fmt(range.to));
      if(!rangeBox.open){from.value=range.from??'';to.value=range.to??'';}
    }
    function configure(){
      const range=mode.value==='range';
      upper.hidden=!range;
      query.placeholder=range?'Minimum':kind.value==='integer'?'Whole number':kind.value==='boolean'?'true or false':'Exact text';
      query.setAttribute('aria-label',range?'Lower bound':'Exact value');upper.placeholder='Maximum';
      for(const node of [query,upper])node.inputMode=kind.value==='integer'?'numeric':'text';
    }
    function pickType(){
      kind.value=selectedField()?.sampleType||views.typeOf(selectedField());
      configure();
    }
    function sampleTypes(rows){
      // Formula return types can vary. Use a visible non-null value as a
      // hint until the user picks a type. Never coerce digit strings to int.
      for(const f of pins.columns){
        if(f.sampleType||(!f.child&&!f.track.startsWith('custom:')))continue;
        const key=trackKey(f);
        for(const {values} of rows){
          const value=values[key];
          if(value==null)continue;
          f.sampleType=typeof value==='boolean'?'boolean':
            typeof value==='number'||value.$integer!==undefined?'integer':'text';
          break;
        }
      }
      if(!manualType&&!filter&&!query.value&&!upper.value&&selectedField()?.sampleType)pickType();
    }
    function paintCoverage(data){
      const {normalizeRanges,subtractRanges}=host.GatewayIndexTimeline;
      const ranges=normalizeRanges(data.coverage);
      const range=effective();
      const a=range.from??ranges[0]?.from,b=range.to??ranges.at(-1)?.to;
      const gaps=a!=null&&b!=null&&b>=a?subtractRanges([{from:a,to:b}],ranges):[];
      const cover=k=>data.field_coverage?.[k]||[];
      const partial=pins.fields.filter(k=>cover(k).length&&subtractRanges(ranges,cover(k)).length);
      const title=k=>pins.columns.find(f=>trackKey(f)===k)?.label||k;
      const warnings=[];
      if(missingParent)warnings.push('Parent unavailable locally');
      if(gaps.length)warnings.push('Gaps '+intervals(gaps.slice(0,3))+(gaps.length>3?'…':''));
      if(partial.length)warnings.push('Partial columns '+fmt(partial.length)+' · '+partial.slice(0,3).map(title).join(', ')+(partial.length>3?'…':''));
      if(filter&&partial.includes(filter.field))warnings.push('Search includes only saved values of '+title(filter.field));
      if(filter&&!cover(filter.field).length&&pins.fields.includes(filter.field))warnings.push('No saved values of '+title(filter.field));
      options.textContent=filter?'Search active':'Search & order';
      const text=ranges.length?'Saved blocks '+intervals(ranges.slice(0,3))+(ranges.length>3?'…':''):'No saved blocks';
      const extra=[...new Set([...(pins.warnings||[]),...(data.warnings||[])])];
      coverage.textContent=[text,...warnings,...extra.slice(0,1)].join(' · ');
      const summary=el('summary','Coverage & lookups');
      const details=el('div','','lookup-list');
      info.replaceChildren(summary,details);
      if(gaps.length)details.append(el('p','Gaps within these ranges · '+intervals(gaps)));
      for(const note of extra)details.append(el('p',note));
      const automatic=model.globalAutomatic(current.group),track=model.globalKey(current.group);
      if(automatic!=null){
        const label=current.fields.find(f=>f.track===track)?.label;
        const enabled=el('input','','automatic');enabled.type='checkbox';enabled.checked=automatic;
        enabled.onchange=()=>{
          try{model.setGlobalAutomatic(current.group,enabled.checked);}
          catch(e){enabled.checked=!enabled.checked;notify(e.message,true);}
        };
        const line=el('label','','','tf-auto-key');line.append(enabled,'Build the '+label+' lookup when Timeline saves that field');
        details.append(line);
      }
      const tip=el('p','A lookup speeds up searches in a saved column. Building one covers each saved source that overlaps this range. A dash means the formula returned no value. “Not saved” means the column is missing for that row.');
      details.append(tip);
      for(const f of pins.columns){
        const key=trackKey(f),spans=cover(key);
        if(!spans.length&&!f.lookup?.available)continue;
        const line=el('div','','','tf-lookup');
        const caption=el('span',f.label);
        const counter=el('span',intervals(spans)||'No coverage');
        const lookup=f.lookup;
        line.append(caption,counter);
        if(lookup?.available)line.append(el('span',lookup.ready+' of '+lookup.available+' lookups ready'+(lookup.damaged?' · '+lookup.damaged+' damaged':'')));
        else line.append(el('span','Direct read'));
        if(spans.length&&lookup?.available>lookup?.ready+lookup?.damaged){
          const build=button('Build lookup',null,()=>buildField(f));
          build.setAttribute('aria-label','Build lookup for '+f.label);build.dataset.track=f.track;line.append(build);
        }
        details.append(line);
      }
      info.hidden=false;
    }
    async function buildField(f){
      if(task||!current)return;
      const ctl=task=new AbortController(),local=AbortSignal.any([signal,ctl.signal]);
      building=true;busy(true);
      try{
        const report=await model.buildGlobal(current.group,f.track,local,text=>notify(text),effective());
        if(local.aborted)return;
        const result=fmt(report.built)+' built · '+fmt(report.ready)+' ready'+(report.damaged?' · '+fmt(report.damaged)+' need repair':'');
        const notes=report.warnings.join(' ');
        notify([result,notes].filter(Boolean).join(' · '),!!notes);
        building=false;
        await load(true,{message:[result,notes].filter(Boolean).join(' · '),left:wrap.scrollLeft,top:wrap.scrollTop});
      }catch(e){if(!local.aborted)notify(e.message,true);}
      finally{if(task===ctl){building=false;task=null;busy(false);}}
    }
    async function showParent(row,button){
      if(!current||!button.isConnected)return;
      const target=current;
      jump?.abort();jump=new AbortController();
      const local=AbortSignal.any([signal,jump.signal]);
      button.disabled=true;
      const loc=row.position;
      const path=position(loc);
      try{
        if(!path)throw Error('This row has no verified parent position.');
        if(!target.child&&path.txIndex!=null){
          const found=await read('block?'+new URLSearchParams({height:path.height,block_hash:path.block_hash}),local);
          if(found.state!=='ready'||found.height!==path.height||found.block_hash!==path.block_hash)throw Error('The parent is unavailable locally. The saved row remains here.');
        }
        if(local.aborted||current!==target||!button.isConnected)return;
        main(true);
        const ok=target.child?await host.GatewayTableChildren.locate({...loc,table:target.name},{localOnly:true,signal:local}):
          await host.GatewayTableChildren.locateNative({...path,headers:target.group==='headers'},local);
        if(!ok&&!local.aborted&&!selected()){
          open(target.id);missingParent=true;
          notify('The parent is unavailable locally. You can still read the saved row here.',true);
        }
      }catch(e){
        if(!local.aborted&&current===target){missingParent=true;notify(e.message,true);}
      }finally{button.disabled=false;}
    }
    function paintRows(data,state){
      const start=data.rows.length?fmt(offset+1)+'–'+fmt(offset+data.rows.length)+' of ':'';
      const method=data.search_mode==='mixed'?'Used index and scanned saved rows':data.search_mode==='index'||data.indexed?'Used index':'Scanned saved rows';
      const searched=filter||scope?.where?.length||scope?.within;
      const detail=searched&&data.search_mode?' · '+method:'';
      const matches=searched?fmt(data.total)+(data.total===1?' match':' matches'):'';
      let result=(searched?(data.total>size?start:'')+matches:start+fmt(data.total)+(data.total===1?' row':' rows'))+detail;
      if(!data.total){
        if(scope?.relation==='spend')result='No spend found in the indexed inputs. Spend status is unknown.';
        else if(scope?.relation==='output')result='No matching output in the indexed ranges.';
        else if(!data.coverage.length)result='No indexed rows here. Choose a block range and arm the fields to save on Timeline.';
        else if(current.focus&&!data.field_coverage?.[trackKey(current.field)]?.length)result='This field has no saved coverage here. Arm it on Timeline to collect values.';
        else if(!searched)result='0 rows in the checked range';
      }
      notify([result,state?.message].filter(Boolean).join(' · '));
      sampleTypes(data.rows);
      prev.dataset.allowed=String(offset>0);next.dataset.allowed=String(offset+data.rows.length<data.total);
      if(!data.rows.length)return;
      const coords=views.positions.filter(([k])=>data.rows.some(r=>r.position[k]!=null));
      const first=coords.filter(([k])=>k!=='txid'&&k!=='block_hash');
      const last=coords.filter(([k])=>k==='txid'||k==='block_hash');
      const values=pins.columns.filter(f=>pins.fields.includes(trackKey(f))&&!f.position&&
        (current.child||f.track.startsWith('custom:')||!views.coordinate.has(f.field))&&
        (data.field_coverage[trackKey(f)]?.length||current.focus));
      const fieldMap=new Map(current.fields.filter(f=>!f.track.startsWith('custom:')&&!current.child).map(f=>[f.field,f]));
      const meta=([k,label])=>({key:k,label,f:fieldMap.get(k),coordinate:true});
      const cols=[...first.map(meta),...values.map(f=>({key:trackKey(f),label:f.label,f})),...last.map(meta)];
      const header=grid.createTHead().insertRow();header.append(el('th','Explore'));
      for(const {key,label,f,coordinate} of cols){
        const th=el('th');th.dataset.field=key;th.scope='col';
        if(f&&f.track!==current.focus){
          const b=button(label,null,()=>choose(current.group,f.track,scope,bounds),'tf-field-link');
          b.title='Open '+label+' as a table';b.setAttribute('aria-label',b.title);th.append(b);
        }else th.textContent=label;
        if(coordinate)th.className='tf-position';
        header.append(th);
      }
      const body=grid.createTBody(),tables=tabs.list();
      for(const row of data.rows){
        const tr=body.insertRow(),jumpCell=tr.insertCell();
        const go=button('Show',null,()=>showParent(row,go),'tf-saved-jump');
        go.title=current.child?'Show occurrence '+row.position.occurrence+' under its parent in Table':'Show the original row in Table';
        jumpCell.append(go);
        const links=views.relations(current,row,tables);
        if(links.length){
          const picker=control('select','','Related tables for block '+row.position.height);
          picker.className='tf-related';
          picker.append(new Option('Related…',''),...links.map((x,i)=>new Option(x.name,String(i))));
          picker.onchange=()=>{
            if(picker.value==='')return;
            const dest=links[Number(picker.value)];picker.value='';choose(dest.group,'',dest.scope);
          };
          jumpCell.append(picker);
        }
        for(const {key,coordinate} of cols){
          const cell=tr.insertCell();cell.dataset.field=key;
          const source=coordinate?row.position:row.values;
          if(!Object.hasOwn(source,key)){
            if(!coordinate){cell.textContent='Not saved';cell.className='tf-saved-missing';}
            else cell.textContent='—';
          }else display(cell,source[key]?.$integer??source[key]);
        }
      }
      wrap.scrollLeft=state?.left||0;wrap.scrollTop=state?.top||0;
    }
    async function discover(book,local,tell){
      const data=await model.globalSources(current.group,local,tell,effective());
      if(current.child){
        // Native and child tabs share source verification and lookup state.
        // The child page reads the same pins in its compact wire format.
        const sources=data.sources.map(({source:{id,revision,kind}})=>({id,revision,live:kind==='live-calculation'}));
        const columns=data.fields.filter(f=>f.lookup.available);
        const fields=current.field?[current.field.field]:columns.map(f=>f.field);
        return {sources,columns,fields,warnings:data.warnings};
      }
      const columns=data.fields;
      // Coordinates are returned once in the position. A one-field view
      // still pins its own coverage, including for an ordinal column.
      const fields=current.focus?[current.focus]:columns.filter(f=>!f.position).map(f=>f.track);
      return {...data,columns,fields};
    }
    function nativeRequest(request){
      const where=[...(scope?.where||[])];
      if(filter){
        const {field:key,kind,value,upper,no_lower,above}=filter;
        const lower=no_lower?undefined:{kind,value},high=above?undefined:{kind,value:upper??value};
        const same=where.find(x=>x.key===key);
        if(same)throw Error('This field already selects the related rows. Choose Show all rows to change it.');
        where.unshift({key,lower,upper:high});
      }
      return {...request,group:current.group,focus:current.focus,where};
    }
    async function load(refresh=false,state,background=false){
      if(!state&&refresh)state={left:wrap.scrollLeft,top:wrap.scrollTop};
      stop();
      if(!current||page.hidden||signal.aborted)return;
      const view=current,book=view.child?currentBook():null;
      if(view.child&&!book){
        grid.replaceChildren();info.hidden=true;coverage.textContent='';pins=null;
        field.replaceChildren();prev.dataset.allowed=next.dataset.allowed='false';busy(false);
        notify('Waiting for a valid local table definition.');return;
      }
      const mark=book?.data.fingerprint||'';
      if(stamp&&stamp!==mark){offset=0;filter=null;query.value=upper.value='';pins=null;}
      stamp=mark;
      const ctl=task=new AbortController(),local=AbortSignal.any([signal,ctl.signal]);
      const active=()=>!local.aborted&&task===ctl&&current===view&&(!book||currentBook()===book);
      const tell=text=>{if(active())notify(text);};
      prev.dataset.allowed=next.dataset.allowed='false';paintContext();busy(true,background);
      if(!refresh||!pins){grid.replaceChildren();info.hidden=true;coverage.textContent='';}
      try{
        tell('Checking saved ranges…');
        if(!pins||refresh){
          const target=await discover(book,local,tell);
          if(!active())return;
          pins=target;
          const oldField=field.value||desired;
          const wanted=oldField||trackKey(current.field||pins.columns.find(f=>f.track===model.globalKey(current.group))||pins.columns[0]||{});
          const choices=pins.columns.filter(f=>!current.focus||f.track===current.focus);
          if(field.options.length!==choices.length||choices.some((f,i)=>field.options[i].value!==trackKey(f)||field.options[i].text!==f.label))
            field.replaceChildren(...choices.map(f=>new Option(f.label,trackKey(f))));
          if(choices.some(f=>trackKey(f)===wanted))field.value=wanted;
          if(!oldField||oldField!==field.value){manualType=false;pickType();}
          desired=field.value;
          if(filter&&!choices.some(f=>trackKey(f)===filter.field)){filter=null;query.value=upper.value='';offset=0;}
        }
        if(book&&!pins.sources.length){
          grid.replaceChildren();info.hidden=true;coverage.textContent='No saved blocks';
          notify(pins.warnings[0]||'No saved rows for this definition. Arm fields on the Timeline and select Play.');
          return;
        }
        const request={sources:pins.sources,fields:pins.fields,offset,limit:size,order:order.value,...effective()};
        let data;
        if(book){
          if(filter)request.search=filter;
          if(current.focus)request.focus=current.field.field;
          if(scope?.within)request.within=scope.within;
          data=await read('calculations?child=page',local,request);
          if(!active())return;
          check(data.name===current.name&&data.parent===book.data.recipe.child.parent,'The child definition changed. Refresh this view.');
          data.rows=data.rows.map(r=>({position:Object.fromEntries(views.positions.filter(([k])=>Object.hasOwn(r,k)).map(([k])=>[k,r[k]])),values:r}));
        }else{
          data=await read('global',local,nativeRequest(request));
          if(!active())return;
          check(data.group===current.group,'The selected level changed. Refresh this view.');
        }
        check(valid(data.total)&&data.offset===offset&&Array.isArray(data.rows)&&data.rows.length<=size&&Array.isArray(data.coverage)&&data.field_coverage,'Unexpected saved page. Refresh the table.');
        if(offset&&offset>=data.total){offset=0;return load();}
        grid.replaceChildren();paintCoverage(data);paintRows(data,state);
      }catch(e){
        if(active()){grid.replaceChildren();info.hidden=true;coverage.textContent='';pins=null;notify(e.message,true);}
      }finally{if(task===ctl){task=null;busy(false);}}
    }
    form.onsubmit=e=>{
      e.preventDefault();
      if(!current||!field.value)return;
      if(scope?.where?.some(x=>x.key===field.value)){
        notify('This field already selects the related rows. Choose Show all rows to change it.',true);return;
      }
      const value=query.value,range=mode.value==='range',high=upper.value;
      if(range&&!value&&!high){notify('Enter a lower or upper bound.',true);return;}
      if(!range&&!value&&kind.value!=='text'){notify('Enter a value to search.',true);return;}
      filter={field:field.value,value,kind:kind.value,...(range?(high?{upper:high,no_lower:!value}:{above:true}):{})};
      toggleSearch(false);offset=0;load();
    };
    field.onchange=()=>{
      manualType=false;pickType();desired=field.value;
      if(filter&&filter.field!==desired){
        filter=null;query.value=upper.value='';offset=0;load();
      }
    };
    mode.onchange=configure;
    kind.onchange=()=>{manualType=true;configure();};
    order.onchange=()=>{offset=0;load();};
    sizeSelect.onchange=()=>{size=Number(sizeSelect.value);offset=0;load();};
    function refresh(){
      if(!current||timer)return;
      timer=setTimeout(()=>{
        timer=null;
        if(task||building)refresh();else{
          const def=tabs.current().get(current.id);
          if(def){current=def;load(true,undefined,true);}
        }
      },350);
    }
    doc.addEventListener('gateway:open-table',e=>{
      const table=tabs.list().find(t=>t.child&&t.name===e.detail);
      if(table)choose(table.group);
    },{signal});
    doc.addEventListener('gateway:open-global',e=>{
      const {group,focus,scope}=e.detail||{};
      choose(group,focus,scope);
    },{signal});
    signal.addEventListener('abort',()=>{stop();jump?.abort();},{once:true});
    return {page,entries,titleFor,edit,hide,show,stop,refresh,clear:()=>tabs.persist(),restore(){
      if(restore&&tabs.current().has(tabs.active()))open(tabs.active());
    }};
  }
  host.GatewaySavedTables={mount};
})(window);
