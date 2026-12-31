'use strict';
// The Blocks grid stays mounted, including expanded rows and local filters.
// A secondary sheet holds only the current result page. The recipe owns the
// tab definitions, and the index model resolves each saved source revision.
(function(host){
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const fmt=n=>n.toLocaleString('en-US');
  const groupName=group=>group?.startsWith('child:')?
    host.GatewayChildTracks?.catalogue().find(f=>f.group===group)?.child.name||'Child table':group==='headers'?'Header':host.GatewayBitcoinSheet.titles[group]||group;
  const readable=s=>s&&!s.deferred&&(s.state==='ready'||s.state==='partial');
  const pin=s=>s&&JSON.stringify([s.kind,s.id,s.revision]);
  const blocks=(a,b)=>a===b?'Block '+fmt(a):'Blocks '+fmt(a)+'–'+fmt(b);
  const range=s=>count(s.from)&&count(s.to)&&s.from<=s.to?blocks(s.from,s.to):'No saved range';
  const partial=s=>s.partial||s.state==='partial'||count(s.target_to)&&s.to<s.target_to;
  function sourceLabel(s){
    // The service names long runs after their storage columns. This tab
    // already identifies the field, so lead with the range and source type.
    const keep=s.kind==='live'&&s.name?.match(/· keep (\d+)/);
    const name=s.kind==='segments'?'Long run':s.kind==='live'?'Live data'+(keep?' · keep '+keep[1]:''):s.name;
    return range(s)+(partial(s)?' · Partial':'')+' · '+name;
  }
  function context(s){
    const notes=[];
    if(partial(s)){
      const spans=Array.isArray(s.coverage)?s.coverage.filter(r=>count(r?.from)&&count(r.to)&&r.from<=r.to):[];
      const shown=spans.slice(0,3).map(r=>blocks(r.from,r.to));
      if(spans.length>3)shown.push(fmt(spans.length-3)+' more ranges');
      notes.push('Partial coverage. '+(shown.length?shown.join(', ')+'. ':'')+
        (count(s.target_to)&&s.to<s.target_to?'Target block '+fmt(s.target_to)+'. ':'')+'Only saved rows are searched.');
    }
    if(s.kind==='calculation'||s.kind==='live-calculation')
      notes.push(s.verified===true?'Replayed in this session.':'Saved calculation only · not replayed in this session.');
    return notes.join(' ');
  }
  function position(row){
    if(!count(row?.height)||!/^[a-f0-9]{64}$/.test(row.block_hash))return;
    const out={height:row.height,block_hash:row.block_hash};
    if(count(row.tx_index)){
      out.txIndex=row.tx_index;
      if(count(row.input_index)){
        out.inputIndex=row.input_index;
        if(count(row.item_index))out.itemIndex=row.item_index;
      }else if(count(row.output_index))out.outputIndex=row.output_index;
      if((out.outputIndex!=null||out.inputIndex!=null)&&count(row.token_index))out.tokenIndex=row.token_index;
    }
    return out;
  }
  function mount({doc,parent,sheet,pager,footer,formulas,signal,resume,restore=true}){
    const model=formulas.indexTabs,service=host.GatewayTableSecondary;
    const panel=parent.closest('#indexed-fields-panel')||parent;
    const el=(tag,text,cls)=>{
      const node=doc.createElement(tag);
      if(text!=null)node.textContent=text;
      if(cls)node.className=cls;
      return node;
    };
    const id=(node,key)=>{node.id='tf-index-'+key;return node;};
    const label=(node,name)=>{node.setAttribute('aria-label',name);return node;};
    const button=(text,action,key,cls)=>{
      const item=el('button',text,cls);item.type='button';item.onclick=action;
      return key?id(item,key):item;
    };
    const pick=(key,name,options=[])=>{
      const select=label(id(el('select'),key),name);
      for(const [value,text] of options)select.append(new Option(text,value));
      return select;
    };
    const wrap=(title,control)=>{
      const line=el('label',null,'ti-label');line.append(el('span',title),control);return line;
    };
    const bar=el('div',null,'ti-strip'),tabs=label(id(el('div'),'tabs'),'Table sheets');
    tabs.setAttribute('role','tablist');
    const plus=label(button('+',()=>editor(), 'add-tab'),'Add index');
    plus.title='Add index';plus.setAttribute('aria-haspopup','dialog');
    bar.append(tabs,plus);footer.prepend(bar);
    const page=id(el('section',null,'ti-page'),'sheet');
    page.setAttribute('role','tabpanel');page.hidden=true;
    parent.insertBefore(page,footer);
    const head=el('div',null,'ti-heading'),title=el('div',null,'ti-title');
    const name=el('h3'),description=el('span');
    title.append(name,description);
    const edit=button('Edit index',()=>editor(current()),'tab-edit');
    const reload=button('Refresh',()=>load(),'tab-refresh');
    head.append(title,edit,reload);
    const sourceGroup=el('div',null,'ti-source');
    const source=pick('tab-source','Saved source');
    const state=id(el('strong'),'tab-state'),summary=el('span');
    const report=el('div',null,'ti-report');report.append(state,summary);
    const build=button('Build index',()=>buildIndex(),'tab-build');
    const cancel=button('Cancel build',cancelWork,'tab-cancel');
    sourceGroup.append(source,report,build,cancel);
    const repair=id(el('div',null,'tf-index-confirm'),'tab-repair');
    const keep=button('Cancel',()=>{repair.hidden=true;build.focus();});
    repair.append(el('span','Rebuild the damaged index from the saved field? The saved rows will stay in place.'),
      keep,button('Rebuild index',()=>buildIndex(true),'tab-rebuild'));
    repair.hidden=true;
    const note=id(el('p',null,'ti-note'),'tab-note');
    const empty=id(el('div',null,'ti-empty'),'tab-empty');
    const waitText=el('p');empty.append(el('strong','Waiting for data'),waitText);
    const message=id(el('div',null,'ti-message'),'tab-status');
    message.setAttribute('role','status');
    function notify(text='',bad=false){
      message.textContent=text;message.toggleAttribute('data-error',bad);
    }

    // A lookup uses the same typed bounds as the advanced Index dialog.
    const form=id(el('form',null,'ti-filter'),'tab-filter');
    form.setAttribute('role','search');label(form,'Search this index');
    const match=pick('tab-mode','Match',[['browse','All values'],['exact','Equals'],['range','Range']]);
    const type=pick('tab-type','Value type',[['integer','Integer'],['text','Text'],['boolean','Boolean']]);
    const order=pick('tab-order','Order',[['asc','Ascending'],['desc','Descending']]);
    function bound(lower){
      const key=lower?'tab-lower':'tab-upper',title=lower?'Lower bound':'Upper bound';
      const line=el('div',null,'ti-bound'),field=label(id(el('input'),key),title);
      field.type='text';field.spellcheck=false;field.autocomplete='off';field.autocapitalize='off';
      const bool=pick(key+'-boolean',title,[['','Any'],['true','True'],['false','False']]);
      const comparison=pick(key+'-open',title+' comparison',[['closed',lower?'≥':'≤'],['open',lower?'>':'<']]);
      comparison.options[0].setAttribute('aria-label','Inclusive');
      comparison.options[1].setAttribute('aria-label','Exclusive');
      line.append(comparison,field,bool);
      return {line,field,bool,comparison,title,get value(){return type.value==='boolean'?bool.value:field.value;}};
    }
    const low=bound(true),high=bound(false);
    const search=button('Search',null,'tab-search','ti-primary');search.type='submit';
    const stop=button('Cancel search',cancelWork,'tab-stop');
    form.append(match,type,low.line,high.line,order,search,stop);
    const hint=el('p',null,'ti-hint');
    const gridWrap=el('div',null,'ti-grid-wrap');gridWrap.tabIndex=0;
    const grid=label(id(el('table',null,'ti-grid'),'tab-grid'),'Index results');
    gridWrap.append(grid);
    page.append(head,sourceGroup,note,repair,empty,form,hint,message,gridWrap);
    const nav=el('div',null,'ti-pages');nav.hidden=true;
    const pageNo=el('span');pageNo.setAttribute('role','status');
    const prev=label(button('‹',()=>find('back'),'tab-prev'),'Previous matches');
    const next=label(button('›',()=>find('next'),'tab-next'),'Next matches');
    nav.append(pageNo,prev,next);footer.append(nav);

    let selected='',definitions=[],sources=[],chosen,task,paused=false,dialog,refreshTimer;
    let rowsVersion=0,trail=[],cursor='',queryID='',scroll,sequence=0;
    const current=()=>definitions.find(d=>d.id===selected);
    const view=host.GatewayTableResultView?.create({doc,grid,anchor:gridWrap,prefix:'tf-index-tab-export-',
      order,mode:match,type,low,high,configure,search:()=>find(undefined,false),notify,signal});
    const tabMap=new Map(),memory=new Map();
    const saved=host.GatewaySavedTables?.mount({doc,parent,footer,signal,display,open,main,redraw:drawTabs,selected:()=>selected,restore,model,position});
    const chain=host.GatewayChainState.mount({doc,parent,footer,signal,main,model});
    const chainKey=host.GatewayChainState.key;
    const preset=JSON.parse(doc.getElementById('index-bootstrap')?.textContent||'{}').timeline;
    let hasChain=!preset||preset.enabled.includes('state.utxo');
    doc.addEventListener('gateway:timeline-definitions',e=>{
      const next=e.detail?.enabled?.includes('state.utxo');
      if(next!==undefined&&next!==hasChain){hasChain=next;drawTabs();}
    },{signal});
    const chainSelected=()=>selected===chainKey;
    const savedName=()=>saved?.titleFor(selected);
    const active=()=>selected&&!chainSelected()&&!savedName()&&!paused&&!signal.aborted;
    function revealTab(focus=false){
      const tab=tabMap.get(selected);if(!tab)return;
      if(focus)tab.focus({preventScroll:true});
      if(!selected){tabs.scrollLeft=0;return;}
      const frame=tabs.getBoundingClientRect(),rect=tab.getBoundingClientRect();
      const first=tabMap.get('');
      const start=frame.left+(host.getComputedStyle(first).position==='sticky'?first.offsetWidth+3:0);
      if(rect.left<start)tabs.scrollLeft+=rect.left-start;
      else if(rect.right>frame.right)tabs.scrollLeft+=rect.right-frame.right;
    }
    function showSelection(focus=false){
      for(const [key,tab] of tabMap){
        tab.setAttribute('aria-selected',String(key===selected));tab.tabIndex=key===selected?0:-1;
      }
      if(selected)(chainSelected()?chain.page:savedName()?saved.page:page).setAttribute('aria-labelledby',tabMap.get(selected).id);
      revealTab(focus);
    }
    function drawTabs(){
      definitions=model.list();
      const entries=[{id:'',name:'Blockchain'},...(hasChain?[{id:chainKey,name:'Chain State'}]:[]),...(saved?.entries()||[]),...definitions];
      const keys=new Set(entries.map(x=>x.id));
      for(const [key,tab] of tabMap)if(!keys.has(key)){tab.remove();tabMap.delete(key);memory.delete(key);}
      for(const [n,def] of entries.entries()){
        const key=def.id;
        let tab=tabMap.get(key);
        if(!tab){
          tab=button('',()=>open(key),key===chainKey?'chain-state':key?'tab-'+(++sequence):'main');
          tab.setAttribute('role','tab');
          if(key===chainKey){
            tab.setAttribute('aria-controls',chain.page.id);
          }else if(def.saved){
            tab.dataset.tableName=def.name;tab.setAttribute('aria-controls',saved.page.id);
            tab.ondblclick=()=>saved.edit(def.id);
          }else if(key){
            tab.dataset.indexId=key;tab.setAttribute('aria-controls',page.id);
            tab.ondblclick=()=>editor(current());
          }else{
            sheet.id='tf-index-primary';sheet.setAttribute('role','tabpanel');
            sheet.setAttribute('aria-labelledby',tab.id);tab.setAttribute('aria-controls',sheet.id);
          }
          tabMap.set(key,tab);
        }
        // Preserve a pre-existing user tab even if its name now collides.
        const clash=key&&key!==chainKey&&/^(blockchain|chain state)$/i.test(def.name);
        tab.textContent=def.name+(clash?(def.saved?' · Saved':' · Custom'):'');
        tab.title=key===chainKey?'Unspent outputs at the checked block':def.saved?'Saved table · '+def.name:key?def.name+' · '+groupName(def.group)+' / '+def.label:'Blockchain';
        if(tabs.children[n]!==tab)tabs.insertBefore(tab,tabs.children[n]||null);
      }
      if(selected&&!keys.has(selected))main();
      showSelection();
      if(current())describeTab();
    }
    tabs.onkeydown=e=>{
      if(e.key==='F2'&&selected){e.preventDefault();if(savedName())saved.edit(selected);else if(current())editor(current());return;}
      const n=tabs.children.length,i=[...tabs.children].indexOf(e.target);
      const dest={ArrowRight:(i+1)%n,ArrowLeft:(i+n-1)%n,Home:0,End:n-1};
      if(!Object.hasOwn(dest,e.key))return;
      e.preventDefault();
      const tab=tabs.children[dest[e.key]];
      open([...tabMap].find(([,item])=>item===tab)?.[0]||'',true);
    };
    function remember(){
      if(!selected||!readable(chosen))return;
      memory.set(selected,{pin:pin(chosen),kind:chosen.kind,id:chosen.id,mode:match.value,type:type.value,order:order.value,columns:view?.snapshot(),
        values:[low,high].map(b=>[b.field.value,b.bool.value,b.comparison.value])});
    }
    function clearRows(){
      view?.clear();++rowsVersion;trail=[];cursor=queryID='';
      grid.replaceChildren();gridWrap.hidden=true;pageNo.textContent='';nav.hidden=true;
      delete grid.dataset.mode;
    }
    function reset(){
      clearTimeout(refreshTimer);refreshTimer=null;repair.hidden=true;
      task?.controller.abort();task=null;notify();clearRows();
    }
    function main(focus=false){
      if(!selected)return;
      if(current())remember();reset();saved?.hide();saved?.clear();chain.hide();
      selected='';chosen=null;sources=[];
      page.hidden=true;sheet.hidden=pager.hidden=false;footer.removeAttribute('data-secondary');
      resume?.();
      // Restore the scroll positions after the grid once again has dimensions.
      // Retaining the original DOM also preserves expanded branches and widths.
      if(scroll){
        for(const [wrap,left] of scroll.offsets)if(wrap.isConnected)wrap.scrollLeft=left;
        panel.scrollTop=scroll.top;scroll=null;
      }
      showSelection(focus);
    }
    // A focused child column joins the tab list only after the local
    // Functions worker has checked its recipe. Respect an earlier user pick.
    let pendingRestore=restore;
    function restoreTab(){
      if(pendingRestore&&!selected)saved?.restore();
    }
    function open(key,focus=false){
      pendingRestore=false;
      if(!key){main(focus);return;}
      if(signal.aborted||!tabMap.has(key)||key===selected)return;
      if(!selected){
        scroll={top:panel.scrollTop,offsets:Array.from(sheet.querySelectorAll('.sheet-scroll'),w=>[w,w.scrollLeft])};
        sheet.hidden=pager.hidden=true;page.hidden=false;footer.setAttribute('data-secondary','');
      }else remember();
      reset();saved?.hide();chain.hide();
      selected=key;chosen=null;sources=[];panel.scrollTop=0;
      page.hidden=chainSelected()||!!savedName();
      showSelection(focus);
      if(chainSelected()){saved?.clear();chain.show();return;}
      if(savedName()){saved.show(key);return;}
      saved?.clear();describeTab();load();
    }
    function describeTab(){
      const def=current();name.textContent=def.name;
      const details=[groupName(def.group)+' / '+def.label,def.automatic?'Live':'Manual build'];
      if(def.historyFrom!=null)details.push('Needs history from '+(def.historyFrom===0?'Genesis':'block '+fmt(def.historyFrom)));
      if(def.hidden)details.push('Hidden in Table');
      description.textContent=details.join(' · ');
    }

    function configure(clear=false){
      const browse=match.value==='browse',range=match.value==='range',bool=type.value==='boolean';
      form.dataset.mode=match.value;
      type.hidden=low.line.hidden=browse;high.line.hidden=!range;
      for(const b of [low,high]){
        const title=range?b.title:'Exact value';
        label(b.field,title);label(b.bool,title);
        b.field.hidden=bool;b.bool.hidden=!bool;b.comparison.hidden=!range;
        b.field.placeholder=range?(b===low?'No minimum':'No maximum'):type.value==='text'?'Exact text':'Whole number';
        b.bool.options[0].hidden=!range;
        if(clear){b.field.value='';b.bool.value=range?'':'true';b.comparison.value='closed';}
      }
      hint.textContent=browse?'':type.value==='text'?'Text is case sensitive. Spaces and leading zeros count.':
        range?'Leave either bound blank to search in one direction.':'';
    }
    function controls(){
      const busy=task?.name,building=busy==='build',finding=busy==='filter';
      sourceGroup.hidden=!chosen;source.hidden=sources.length<2;
      source.disabled=building||!!refreshTimer||sources.length<2;
      reload.disabled=busy==='read'||building;
      edit.disabled=building;cancel.hidden=!building;
      const index=chosen?.index,ok=!!readable(chosen);
      build.hidden=!ok||building||index?.state==='ready';
      build.textContent=index?.state==='updating'?'Resume build':index?.state==='stale'?'Update index':
        index?.state==='damaged'?'Rebuild…':'Build index';
      build.disabled=finding||!!refreshTimer;
      form.hidden=hint.hidden=!ok||index?.state==='damaged';search.hidden=finding;stop.hidden=!finding;
      for(const input of form.elements)input.disabled=building||!ok||!!refreshTimer;
      prev.disabled=trail.length<2;next.disabled=!cursor;
      if(chosen){
        const label=building?'Building index…':busy==='resolve'?'Checking source…':!ok?'Check source':
          index?.state==='ready'?'Index ready':index?.state==='updating'?'Build paused':
          index?.state==='stale'?'Index out of date':index?.state==='damaged'?'Index needs repair':'No index';
        const notes=[source.hidden?sourceLabel(chosen):range(chosen)];
        if(index?.state==='ready'&&count(index.keys)){
          notes.push(fmt(index.keys)+(index.keys===1?' key':' keys'));
          if(count(index.rows)&&index.rows>index.keys)notes.push(fmt(index.rows-index.keys)+' missing');
        }
        if(index?.state==='updating'&&count(index.parts)&&count(index.total_parts))notes.push(fmt(index.parts)+' of '+fmt(index.total_parts)+' parts');
        if(ok&&(!index||index.state==='stale'||index.state==='updating'))notes.push('Search scans saved rows');
        state.textContent=label;summary.textContent=notes.join(' · ');
        page.dataset.state=building?'building':!ok?'unavailable':index?.state||'none';
      }else page.dataset.state=busy==='read'?'loading':'empty';
    }
    // Every view or filter change cancels the prior operation. A late answer
    // cannot attach itself to another tab, even if its field has the same name.
    async function run(name,work){
      if(!active())return;
      reset();
      const op=task={name,controller:new AbortController()};
      controls();
      const live=()=>task===op&&active();
      try{
        const finish=await work(op.controller.signal,text=>{if(live())notify(text);});
        if(!live())return;
        finish();
      }catch(error){
        if(!live())return;
        const why=String(error.message||error).slice(0,400);
        // Keep the source object that the model authenticated. Only mark the
        // index for explicit repair if reading the saved keys found damage.
        if(name==='filter'&&chosen?.index?.state==='ready'&&/rebuild|damaged .*index|invalid .*index/i.test(why))
          chosen.index={...chosen.index,state:'damaged'};
        notify(why,true);
      }finally{if(task===op){task=null;controls();}}
    }
    function load(){
      if(!active())return;
      remember();chosen=null;sources=[];empty.hidden=true;note.textContent='';source.replaceChildren();
      run('read',async (abort,tell)=>{
        tell('Checking saved sources…');
        const data=await model.describe(selected,abort);
        return ()=>{
          notify();
          sources=data.sources||[];
          if(!sources.length){
            const def=current();
            waitText.textContent=data.message||'Save '+def.label+' on the Timeline. '+(def.automatic?
              'This index will build when the field is saved.':'Then refresh here to build or search.');
            empty.hidden=false;return;
          }
          const labels=sources.map(sourceLabel),duplicates=new Set(),seen=new Set();
          for(const name of labels){if(seen.has(name))duplicates.add(name);seen.add(name);}
          for(const [i,s] of sources.entries()){
            // Put coverage first. Long source descriptions can share a prefix
            // of several dozen field names, especially on a phone.
            const suffix=duplicates.has(labels[i])?' · '+(s.id||s.revision).slice(0,8):'';
            source.append(new Option(labels[i]+suffix,String(i)));
          }
          const saved=memory.get(selected);
          // A fixed backfill can overlap a complete long run. Honor explicit
          // choices first, then prefer an index covering all of its range.
          const indexed=s=>readable(s)&&s.index?.state==='ready';
          const preferred=sources.find(s=>pin(s)===saved?.pin)||
            sources.find(s=>s.kind===saved?.kind&&s.id===saved?.id)||
            sources.find(s=>indexed(s)&&!partial(s))||sources.find(indexed)||
            sources.find(s=>readable(s)&&!partial(s))||sources.find(readable)||
            sources.find(s=>s.deferred)||sources[0];
          source.selectedIndex=sources.indexOf(preferred);
          choose(data.message);
        };
      });
    }
    function choose(message){
      reset();chosen=sources[source.selectedIndex];
      if(chosen.deferred){
        const i=source.selectedIndex;note.textContent='';
        run('resolve',async abort=>{
          const s=await model.resolve(selected,chosen,abort);
          if(!s||s.deferred)throw Error('This source could not be checked. Refresh this tab.');
          return ()=>{sources[i]=s;source.options[i].textContent=sourceLabel(s);choose(message);};
        });
        return;
      }
      const saved=memory.get(selected);
      const previous=saved?.pin===pin(chosen)?saved:null;
      view?.select(selected,previous?.columns);
      match.value=previous?.mode||'browse';
      type.value=previous?.type||service.defaultType(chosen.field,chosen.index);
      order.value=previous?.order||'asc';
      configure(true);
      if(previous)for(const [i,b] of [low,high].entries())
        [b.field.value,b.bool.value,b.comparison.value]=previous.values[i];
      note.textContent=context(chosen);
      controls();
      if(!readable(chosen)){
        notify(chosen.message||message||'Check this source in Index, then refresh the tab.');return;
      }
      if(chosen.index?.state==='ready'&&match.value==='browse')find(undefined,false);
      else if(message)notify(message);
    }
    function buildIndex(rebuild=false){
      if(!active()||task||!readable(chosen))return;
      if(chosen.index?.state==='damaged'&&!rebuild){
        reset();controls();repair.hidden=false;keep.focus();return;
      }
      if(rebuild&&repair.hidden)return;
      run('build',async (abort,progress)=>{
        progress('Building the index for '+range(chosen)+'…');
        await model.build(selected,chosen,abort,progress,rebuild?{repair:true}:{});
        return load;
      });
    }
    function cancelWork(){
      const building=task?.name==='build';
      reset();controls();
      if(building)load();else notify('Search cancelled.');
    }
    function find(direction,explicit=true){
      if(!active()||task||!readable(chosen))return;
      const pages=direction==='next'?[...trail,cursor]:direction==='back'?trail.slice(0,-1):[''];
      const after=pages.at(-1),expected=direction?queryID:'';
      run('filter',async (abort,tell)=>{
        const limits=service.bounds(match.value,type.value,low.value,high.value,
          low.comparison.value==='open',high.comparison.value==='open');
        tell('Searching saved rows…');
        const query={...limits,...view?.options(),reverse:order.value==='desc',limit:10,...(after?{cursor:after}:{})};
        const data=await model.filter(selected,chosen,query,abort);
        return ()=>{
          if(!['scan','index'].includes(data.mode)||!Array.isArray(data.rows)||data.rows.length>query.limit||
            !data.rows.every(r=>['integer','text','boolean'].includes(r?.key?.kind)&&typeof r.key.value==='string')||
            data.source?.kind!==chosen.kind||data.source.id!==chosen.id||data.source.revision!==chosen.revision||
            data.table!==chosen.table||data.field!==chosen.field||!data.query||expected&&data.query!==expected||
            data.next&&(typeof data.next!=='string'||pages.includes(data.next)))
            throw Error('The saved source or search changed. Refresh this tab.');
          trail=pages;cursor=data.next||'';queryID=data.query;
          const keys=render(data);
          const definition=selected,source=chosen;
          view?.show(data,query,(args,signal)=>model.filter(definition,source,args,signal),keys);
          if(explicit)showFirstMatch();
        };
      });
    }
    function showFirstMatch(){
      // Only scroll this sheet. scrollIntoView can move the Timeline or the
      // surrounding workspace, especially when the phone keyboard is open.
      const first=grid.tBodies[0]?.rows[0]||message;
      const top=panel.getBoundingClientRect().top+panel.clientTop;
      const bottom=Math.min(top+panel.clientHeight,footer.getBoundingClientRect().top);
      const before=message.getBoundingClientRect().top-top-4;
      const after=first.getBoundingClientRect().bottom-bottom+4;
      if(before<0||after>0)panel.scrollTop+=Math.min(before,Math.max(0,after));
    }
    function display(cell,value){
      if(value==null){cell.textContent='—';return;}
      const text=String(value);
      if(text.length<100){cell.textContent=text||'(empty)';return;}
      // Keep large scripts out of the layout until explicitly expanded.
      const more=el('details'),caption=el('summary',text.slice(0,20)+'… '+fmt(text.length)+' characters');
      more.append(caption);cell.append(more);
      more.ontoggle=()=>{
        if(!more.open||more.childElementCount>1)return;
        const full=label(el('textarea'),'Complete value');full.value=text;full.readOnly=true;
        more.append(full);full.select();
      };
    }
    // A retained field source may deliberately omit the complete parent
    // block. Read just the selected saved row, pinned to the search result.
    async function inspectChild(item,definition,version){
      if(dialog?.open||!active()||version!==rowsVersion)return;
      const source=chosen,location=item.location;
      const box=dialog=id(el('dialog',null,'tf-dialog ti-child'),'child-row');
      const heading=el('div',null,'tf-top');
      const title=id(el('h2',definition.child.name),'child-title');
      box.setAttribute('aria-labelledby',title.id);
      heading.append(title,label(button('×',()=>box.close(),null,'tf-close'),'Close'));
      const status=el('p','Checking the saved source…','tf-description');
      status.setAttribute('role','status');box.append(heading,status);
      const ctl=new AbortController();
      box.onclose=()=>{ctl.abort();box.remove();if(dialog===box)dialog=null;};
      doc.body.append(box);box.showModal();
      try{
        const query=new URLSearchParams({id:source.id,revision:source.revision,table:source.table,row:item.row});
        const path=source.kind==='live-calculation'?'live/calculations':'calculations';
        const res=await host.fetch('/api/v1/table/'+path+'?'+query,{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.any([signal,ctl.signal,AbortSignal.timeout(30000)])});
        const result=await res.json(),values=result.values;
        if(!box.open)return;
        if(!res.ok)throw Error(result.error||'Check the original saved range and retry.');
        if(version!==rowsVersion||source!==chosen||result.id!==source.id||result.revision!==source.revision||
            result.table!==source.table||result.row!==item.row||!values||
            Object.entries(location).some(([key,value])=>values[key]!==value))
          throw Error('This lookup changed. Refresh the index and search again.');
        const coords=[['height','Block'],['tx_index','TX'],['input_index','Input'],['output_index','Output'],
          ['item_index','Witness'],['token_index','Token'],['occurrence','Occurrence']];
        status.textContent=coords.filter(([key])=>location[key]!=null).map(([key,title])=>title+' '+fmt(location[key])).join(' · ');
        const table=el('table'),body=table.createTBody();
        const show=(key,value)=>{
          const row=body.insertRow(),name=el('th',key);
          name.scope='row';row.append(name);
          display(row.insertCell(),value?.$integer??value);
        };
        for(const field of definition.childField.childBook.fields)if(Object.hasOwn(values,field.name))show(field.name,values[field.name]);
        for(const key of ['txid','block_hash'])if(location[key])show(key==='txid'?'Transaction ID':'Block hash',location[key]);
        const notice=el('p',source.verified?'Replayed in this session.':'Saved result · not replayed in this session.','tf-description');
        const jump=button('Show in Table',async()=>{
          if(version!==rowsVersion||chosen!==source){notice.textContent='Refresh this index before opening the parent.';return;}
          const key=selected;
          box.close();main(true);
          try{
            if(await host.GatewayTableChildren.locate({...location,table:definition.child.name},{localOnly:true}))return;
          }catch{ /* a stale or partial parent must never trigger a download */ }
          if(!signal.aborted&&!selected){
            open(key);
            notify('Parent rows are unavailable locally. The saved child remains accessible through this index.',true);
          }
        },'child-parent','tf-primary');
        const actions=el('div',null,'tf-actions');actions.append(jump,button('Close',()=>box.close()));
        box.append(table,notice,actions);
      }catch(e){if(box.open)status.textContent=e.message;}
    }
    function render({rows,mode,total,missing}){
      const used=mode==='index'?'Used index':'Scanned saved rows';
      grid.dataset.mode=mode;
      const matches=count(total)?fmt(total)+(total===1?' match':' matches'):
        rows.length?fmt(rows.length)+(rows.length===1?' row':' rows')+' on this page':'No matching saved rows';
      const absent=count(missing)&&missing?' · '+fmt(missing)+(missing===1?' missing value':' missing values')+' excluded':'';
      const scope=partial(chosen)?' in checked blocks':'';
      notify(used+' · '+matches+scope+absent);
      if(!rows.length)return [];
      const mixed=chosen.index?.types?.length!==1||new Set(rows.map(row=>row.key.kind)).size>1;
      const names=[['height','Block'],['tx_index','TX index'],['input_index','Input'],['output_index','Output'],
        ['item_index','Witness'],['token_index','Token'],['occurrence','Occurrence'],['txid','TX ID'],['block_hash','Block hash']];
      const columns=names.filter(([key])=>rows.some(r=>r.location?.[key]!=null));
      const inspect=rows.some(r=>position(r.location));
      const fallback=rows.some(r=>!count(r.location?.height));
      const head=grid.createTHead().insertRow(),body=grid.createTBody();
      if(inspect)head.append(el('th','Inspect'));
      head.append(el('th','Value'));
      if(mixed)head.append(el('th','Type'));
      for(const [,title] of columns)head.append(el('th',title));
      if(fallback)head.append(el('th','Part'),el('th','Row'));
      const version=rowsVersion;
      for(const item of rows){
        const row=body.insertRow(),location=item.location,jump=position(location);
        if(inspect){
          const cell=row.insertCell();
          if(jump){
            const child=current()?.child&&count(location.occurrence);
            const open=button(child?'Row':'Table',()=>{
              if(!active()||version!==rowsVersion||!row.isConnected)return;
              if(child){inspectChild(item,current(),version);return;}
              main(true);model.reveal(jump);
            });
            open.title=child?'Open this saved child row':'Show this position in Table';
            open.setAttribute('aria-label',child?'Open occurrence '+location.occurrence+' in '+current().child.name:
              'Show block '+fmt(jump.height)+' in Table');
            cell.append(open);
          }
        }
        const cell=row.insertCell();cell.className='ti-key';display(cell,item.key.value);
        if(mixed)row.insertCell().textContent=item.key.kind;
        for(const [key] of columns)display(row.insertCell(),location?.[key]);
        if(fallback){display(row.insertCell(),item.part);display(row.insertCell(),item.row);}
      }
      gridWrap.hidden=nav.hidden=false;gridWrap.scrollLeft=0;
      pageNo.textContent='Page '+fmt(trail.length);
      return [...(inspect?['inspect']:[]),'value',...(mixed?['type']:[]),...columns.map(c=>c[0]),...(fallback?['part','row']:[])];
    }
    source.onchange=()=>{memory.delete(selected);choose();};
    form.onsubmit=e=>{e.preventDefault();find();};
    form.oninput=e=>{
      view?.input(e.target);reset();controls();
      if(e.target===match||e.target===type)configure(e.target===match);
    };

    function editor(existing){
      if(dialog?.open||signal.aborted)return;
      const box=dialog=id(el('dialog',null,'tf-dialog'),'tab-editor');
      const top=el('div',null,'tf-top'),heading=id(el('h2',existing?'Edit index':'New index'),'tab-editor-title');
      const x=label(button('×',()=>box.close(),null,'tf-close'),'Close');
      top.append(heading,x);box.setAttribute('aria-labelledby',heading.id);
      const form=el('form',null,'ti-editor');
      const all=[...model.fields()],used=new Set(model.list().map(d=>d.track));
      const names=new Set(['table','blockchain','chain state',...model.list().map(d=>d.name.toLowerCase())]);
      if(existing&&!all.some(f=>f.track===existing.track))all.push(existing);
      const groups=[...new Set([...host.GatewayBitcoinSheet.fieldGroups,...all.map(f=>f.group)])].filter(group=>all.some(f=>f.group===group));
      const level=pick('tab-level','Table level',groups.map(group=>[group,groupName(group)]));
      const field=pick('tab-field','Field');
      const pair=el('div',null,'ti-pair');
      pair.append(wrap('Table level',level),wrap('Field',field));
      const help=el('p',null,'tf-description'),input=id(el('input'),'tab-name');
      input.type='text';input.maxLength=64;input.autocomplete='off';input.required=true;
      const automatic=id(el('input'),'tab-automatic');automatic.type='checkbox';
      automatic.checked=existing?existing.automatic:false;
      const option=el('label',null,'ti-automatic');
      option.append(automatic,el('span','Live · update this lookup when new rows are saved'));
      const prompt=el('p','You can create the tab before saving data. It will wait for the selected field.','tf-description');
      const status=el('div',null,'tf-status');status.setAttribute('role','status');
      const actions=el('div',null,'tf-actions');
      const remove=button('Remove…',review,'tab-remove');
      remove.hidden=!existing;
      const cancel=button('Cancel',()=>box.close());
      const save=button(existing?'Save changes':'Create index tab',null,'tab-save','tf-primary');save.type='submit';
      actions.append(remove,cancel,save);
      const confirm=el('div',null,'tf-index-confirm');
      const keep=button('Keep tab',()=>{confirm.hidden=true;actions.hidden=false;remove.focus();});
      const drop=button('Remove tab',()=>commit(true),'tab-confirm');
      confirm.append(el('span','Remove this tab and stop its automatic builds? Your saved data will stay in place.'),keep,drop);
      confirm.hidden=true;
      form.append(pair,help,wrap('Tab name',input),option,prompt,status,actions,confirm);
      box.append(top,form);doc.body.append(box);
      box.onclose=()=>{box.remove();if(dialog===box)dialog=null;};
      let changed=!!existing,pending=false;
      const choice=()=>all.find(f=>f.track===field.value);
      function describe(){
        const f=choice(),available=!!f&&(existing||!used.has(f.track));
        save.disabled=!available;
        const lines=[];
        if(!available)lines.push('Each field can have one index. Choose another field or edit its existing tab.');
        if(f?.historyFrom!=null)lines.push('Needs history from '+(f.historyFrom===0?'Genesis':'block '+fmt(f.historyFrom))+'.');
        if(f?.hidden)lines.push('This field is hidden in Table.');
        help.textContent=lines.join(' ');
        if(!changed){
          const autoName=available&&names.has(f.label.toLowerCase())?groupName(f.group)+' · '+f.label:f?.label;
          input.value=available?autoName.slice(0,input.maxLength):'';
        }
      }
      function populate(){
        field.replaceChildren();
        const fields=all.filter(f=>f.group===level.value);
        const bitcoin=el('optgroup'),calculated=el('optgroup');
        bitcoin.label='Bitcoin fields';calculated.label='Calculated fields';
        for(const f of fields){
          const disabled=used.has(f.track)&&existing?.track!==f.track;
          const option=new Option(f.label+(disabled?' · already indexed':''),f.track);
          option.disabled=disabled;
          (f.child||f.track.startsWith('custom:')?calculated:bitcoin).append(option);
        }
        for(const group of [bitcoin,calculated])if(group.children.length)field.append(group);
        field.value=existing?.track||fields.find(f=>!used.has(f.track))?.track||'';
        describe();
      }
      function review(){
        actions.hidden=true;confirm.hidden=false;keep.focus();
      }
      const lock=()=>{
        x.disabled=remove.disabled=cancel.disabled=keep.disabled=drop.disabled=automatic.disabled=input.disabled=pending;
        level.disabled=field.disabled=pending||!!existing;
        save.disabled=pending||!choice();
      };
      async function commit(deleting){
        if(pending||signal.aborted)return;
        const f=choice();
        if(!deleting&&(!f||!input.value.trim())){
          status.textContent='Select a field and enter a tab name.';status.toggleAttribute('data-error',true);return;
        }
        if(!deleting&&/^(blockchain|chain state)$/i.test(input.value.trim())&&existing?.name!==input.value.trim()){
          status.textContent='Blockchain and Chain State are built-in tabs. Choose a different name.';status.toggleAttribute('data-error',true);return;
        }
        pending=true;lock();
        try{
          const def=deleting?await model.remove(existing.id,signal):await model.save({
            ...(existing?{id:existing.id}:{}),name:input.value.trim(),scope:f.scope,field:f.field,
            track:f.track,automatic:automatic.checked
          },signal);
          if(signal.aborted)return;
          box.close();drawTabs();
          if(deleting){main(true);revealTab(true);}else if(selected===def.id){showSelection(true);load();}
          else open(def.id,true);
        }catch(e){
          if(signal.aborted)return;
          status.textContent=String(e.message||e);status.toggleAttribute('data-error',true);
        }finally{pending=false;lock();}
      }
      level.onchange=populate;field.onchange=describe;input.oninput=()=>{changed=true;};
      box.oncancel=e=>{if(pending)e.preventDefault();};
      form.onsubmit=e=>{e.preventDefault();if(confirm.hidden)commit(false);};
      if(existing){level.value=existing.group;input.value=existing.name;}
      else level.value=groups.find(g=>all.some(f=>f.group===g&&!used.has(f.track)))||groups[0]||'';
      lock();populate();box.showModal();
      if(existing)input.select();else level.focus();
    }

    function suspend(){
      if(paused)return;
      paused=true;remember();reset();saved?.stop();chain.stop();dialog?.close();
    }
    function refresh(){
      if(signal.aborted)return;
      if(!paused){if(savedName())saved.refresh();return;}
      paused=false;drawTabs();restoreTab();
      if(chainSelected())chain.show();else if(savedName())saved.refresh();else if(selected)load();
    }
    model.subscribe(kind=>{
      if(signal.aborted||paused)return;
      if(kind!=='data'){drawTabs();restoreTab();}
      if(chainSelected())return;
      if(savedName()){saved.refresh();return;}
      if(!selected||task?.name==='build')return;
      reset();notify('Checking updated data…');
      refreshTimer=setTimeout(load,250);controls();
    },signal);
    const resize=new ResizeObserver(()=>revealTab());
    resize.observe(tabs);
    signal.addEventListener('abort',()=>{
      resize.disconnect();
      reset();dialog?.close();dialog?.remove();memory.clear();tabMap.clear();
    },{once:true});
    drawTabs();clearRows();saved?.restore();
    model.openTrack=key=>{drawTabs();if(key)open(key,true);else editor();};
    return {main,open,suspend,refresh};
  }
  host.GatewayTableIndexTabs={mount};
})(window);
