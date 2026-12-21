'use strict';
// Read complete, revision-pinned sibling sequences. A partial page must never
// turn into a subtotal or an apparent unspent set. UI order is irrelevant.
(function(host){
  const saved='/api/v1/table/bitcoin-fields';
  const continuous=host.GatewayTableContinuous;
  const option=(parent,value,label)=>{
    const o=parent.ownerDocument.createElement('option');o.value=value;o.textContent=label;parent.append(o);return o;
  };
  const format=n=>n.toLocaleString('en-US');
  const heightOf=value=>/^(0|[1-9]\d{0,9})$/.test(value.trim())?Number(value):NaN;
  const json=value=>JSON.stringify(value,(_,v)=>typeof v==='bigint'?v.toString():v);
  const assert=(ok,msg)=>{if(!ok)throw Error(msg);};
  const scopes={blocks:'header',transactions:'transactions',inputs:'inputs',outputs:'outputs',script:'operations',witnesses:'witnesses'};
  const labels={header:'Headers',block:'Raw blocks',operations:'Instructions',inputs:'Inputs',outputs:'Outputs',
    transactions:'Transactions',witnesses:'Witness items',script_pubkey:'Locking scripts',value_sats:'Amounts',script_sig:'Input scripts'};
  const presets=[
    ['fields','Current Table formulas'],['state-utxo','Unspent outputs'],['state-address','Address balances'],
    ['project-address','Address payments'],['state-ranges','Ordered output ranges'],
    ['state-movements','Range movements'],['state-counters','Counter ranges'],['project-distribution','Distribute a count'],
    ['project-mark','Mark an output'],['state-colours','Coloured outputs'],['state-custom-colours','Custom colours'],
    ['state-spent-mark','Follow the spend from block 9'],
    ['match-inscriptions','Reveal records'],['match-districts','District claims'],['match-parcels','Parcel claims'],
    ['match-metadata','Metadata'],
    ['match-brc20','BRC-20 messages'],
    ['match-brc420','BRC-420 messages'],
    ['match-brc420-deploy','BRC-420 deployments'],
    ['match-brc420-references','BRC-420 references'],
    ['match-brc2','BRC-2 messages'],
    ['match-brc2-programs','BRC-2 programs'],
    ['match-brc2-withdrawals','BRC-2 withdrawals'],
    ['match-src20','SRC-20 messages']
  ];
  const valid=state=>state==='ready'||state==='partial';
  function requirements(mode,book,fields,recipe){
    const need=new Set(['header']);
    if(mode==='fields'){
      assert(book.fields.length,'Add a field or a Bitcoin formula to the recipe first.');
      // A raw block can supply body metadata or the first input, but it can
      // have its own gaps. Require the actual source even in that case.
      const bodySource=key=>fields.includes(key)||!fields.includes('block')?key:'block';
      for(const field of book.fields){
        need.add(scopes[field.scope]);
        if(field.scope!=='blocks'||field.children?.length)need.add('transactions');
        for(const ref of field.references){
          // Fixed dependencies only need coverage at the referenced block.
          if(ref.startsWith('block.'))continue;
          if(['value_sats','script_pubkey','script_sig'].includes(ref))need.add(ref);
          if(/^(parent_tx\.)?(raw_hex|stripped_hex|wtxid)$/.test(ref))need.add('block');
          if(/^(parent_tx\.)?first_prev_(txid|vout)$/.test(ref))need.add(bodySource('inputs'));
          if(/^(parent_block\.)?(transaction_count|body_end|count_offset|count_length|length)$/.test(ref)&&
             (ref.startsWith('parent_block.')||field.scope==='blocks'))need.add(bodySource('transactions'));
        }
      }
      if(need.has('witnesses'))need.add('inputs');
      if(need.has('operations'))for(const k of ['inputs','outputs','witnesses'])if(fields.includes(k))need.add(k);
    }else if(mode==='match'){
      for(const key of recipe.carriers?['transactions','inputs','outputs','script_pubkey']:['transactions','inputs','witnesses'])need.add(key);
    }else{
      const grouping=[...(recipe.counters||[]),recipe.distribution].filter(Boolean);
      const scope=recipe.insert||recipe.mark||grouping.some(g=>['outputs','inputs'].includes(g.scope))?'outputs':
        grouping.some(g=>g.scope==='transactions')?'transactions':'blocks';
      if(scope!=='blocks')need.add('transactions');
      if(scope==='outputs')for(const key of ['outputs','script_pubkey','value_sats'])need.add(key);
      if(mode==='state'&&recipe.insert||grouping.some(g=>g.scope==='inputs'))need.add('inputs');
    }
    return [...need];
  }
  async function load(url,signal){
    const res=await fetch(url,{credentials:'same-origin',cache:'no-store',signal});
    const data=await res.json();
    if(!res.ok)throw Error(data.error||'Could not verify the selected source.');
    return data;
  }
  function createRunner(){
    const worker=new Worker('/shell/table-worker.js');
    let next=0,ended=false,pending;
    function stop(){
      ended=true;worker.terminate();
      pending?.reject(Error('Run cancelled.'));pending=null;
    }
    function send(action,data={}){
      if(ended)throw Error('Start a new run.');
      assert(!pending,'A calculation is already running.');
      const id=++next;
      return new Promise((resolve,reject)=>{
        const timer=setTimeout(()=>{finish(null,'This calculation took too long. Use a shorter range.');stop();},60000);
        function finish(value,msg,childCapacity){
          clearTimeout(timer);pending=null;
          if(msg)reject(Object.assign(Error(msg),{childCapacity}));else resolve(value);
        }
        pending={reject:err=>finish(null,err.message)};
        worker.onmessage=({data})=>{if(data.id===id)finish(data.result,data.error,data.childCapacity);};
        worker.onerror=()=>finish(null,'The calculation worker stopped. Check your selection and try again.');
        try{worker.postMessage({...data,action:'scan:'+action,id});}
        catch(e){finish(null,e.message);}
      });
    }
    return {stop,send};
  }
  async function checkRevision(revision,signal,id){
    if(id)return continuous.verify({id,revision},signal);
    const source=await load(saved+'?revision='+revision,signal);
    assert(valid(source.state)&&source.revision===revision,'The saved fields changed. Check the range again.');
    return source;
  }
  // One view per open workbook. Keep at most eight block fields and one
  // page per field. Completed windows also have a sealed receipt chain.
  function historyDisplay(redraw){
    const cache=new Map(),hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
    let generation=0;
    function remember(map,field,page){
      map.delete(field);
      if(map.size===8)map.delete(map.keys().next().value);
      map.set(field,page);
    }
    function matches(page,source){
      return source?.state==='ready'&&!source.live&&!source.gaps?.length&&page.id===source.id&&page.revision===source.revision&&
        source.from<=page.from&&source.to>=page.to&&(!source.id||source.verified_through===source.to&&
        source.checked_segments===source.segments&&source.segments>0&&(source.to!==page.to||source.to_hash===page.head));
    }
    function clear(repaint=true){
      generation++;
      const changed=cache.size;
      cache.clear();
      if(changed&&repaint)redraw();
    }
    function sync(sources,long,runs){
      let changed=false;
      for(const [field,page] of cache){
        if(long!=null&&!!page.id!==long)continue;
        if(sources.some(s=>matches(page,s))&&(!runs||!page.receipt||runs.some(r=>r.state==='ready'&&
          r.id===page.runId&&r.revision===page.receipt&&r.source_revision===page.revision&&r.source_id===page.id&&
          r.from===page.from&&r.to===page.to&&r.block_hash===page.head&&r.values_hash===page.digest)))continue;
        cache.delete(field);changed=true;
      }
      if(changed)redraw();
    }
    function begin(book){
      const fields=book.fields.filter(f=>f.scope==='blocks'&&f.historyFrom!=null);
      if(!fields.length)return;
      const ticket=++generation,pending=new Map();
      async function capture({runner,out,source,from,to,recipe,track,item}){
        if(ticket!==generation||out.partial!==false||out.restored||out.head?.height!==to||!hash(out.head.block_hash)||
           !hash(out.revision)||out.tables?.blocks!==to-from+1)return;
        // A Timeline run uses a smaller recipe. Its one selected field must
        // match the active definition including all transitive dependencies.
        const same=(f,g)=>f.scope===g.scope&&f.name===g.name&&f.source===g.source&&f.fingerprint===g.fingerprint;
        if(!track&&recipe!==book&&JSON.stringify(recipe.data)!==JSON.stringify(book.data))return;
        const defs=fields.filter(f=>(out.history?out.history.origin===f.historyFrom&&out.history.field===f.name:
          from<=f.historyFrom&&f.historyFrom<=to)&&(!track||same(f,track))&&
          recipe.fields.some(g=>same(f,g)));
        const total=out.tables.blocks,limit=Math.min(total,500),offset=total-limit;
        const page={from,to,head:out.head.block_hash,id:source.id,revision:out.revision,
          receipt:item?.revision,runId:item?.id,digest:item?.values_hash,track:track?.id,start:from+offset};
        if(!defs.length||!matches(page,source))return;
        const result=await runner.send('page',{revision:page.revision,table:'blocks',offset,limit}).catch(()=>null);
        if(!result)return;
        const {rows}=result;
        if(ticket!==generation||result.revision!==page.revision||result.total!==total||rows?.length!==limit||
          !rows.every((row,i)=>row.height===page.start+i&&hash(row.block_hash))||rows.at(-1).block_hash!==page.head)return;
        for(const field of defs){
          const cells=rows.map(row=>{
            const value=row[field.name];
            if(row.height<field.historyFrom||!['bigint','string','boolean'].includes(typeof value)||String(value).length>256)return null;
            return {hash:row.block_hash,value};
          });
          remember(pending,field,{...page,cells});
        }
      }
      function publish(accepted=()=>true){
        if(ticket!==generation)return;
        let changed=false;
        for(const [field,page] of pending)if(accepted(page)){
          remember(cache,field,page);changed=true;
        }
        pending.clear();
        if(changed)redraw();
      }
      return {capture,publish};
    }
    async function forRows(fields,rows,signal){
      if(!cache.size)return;
      const cell=(page,row)=>{
        if(!Number.isSafeInteger(row.height))return null;
        const entry=page.cells[row.height-page.start];
        return entry&&entry.hash===row.block_hash?entry:null;
      };
      const hits=[...cache].filter(([field,page])=>fields.includes(field)&&rows.some(row=>cell(page,row)));
      if(!hits.length)return;
      const checks=new Map();
      for(const [,p] of hits)if(!checks.has(p.revision))
        checks.set(p.revision,checkRevision(p.revision,signal,p.id).catch(()=>null));
      const checked=await Promise.all(hits.map(([,p])=>checks.get(p.revision)));
      signal?.throwIfAborted();
      let changed=false;
      for(const [i,[field,p]] of hits.entries())if(cache.get(field)===p&&!matches(p,checked[i])){
        cache.delete(field);changed=true;
      }
      if(changed)redraw();
      return (row,result)=>{
        const copy={...result};
        for(const [field,p] of hits)if(cache.get(field)===p&&copy[field.name]===null)
          copy[field.name]=cell(p,row)?.value??null;
        return copy;
      };
    }
    return {begin,clear,sync,forRows};
  }
  async function readRows(source,scope,signal,height,through=source.to,from=source.from){
    const rows=[];
    let total,chars=0;
    do{
      const params={revision:source.revision,scope,limit:source.id?8192:500,offset:rows.length};
      if(source.id)params.id=source.id;
      if(height!=null)params.height=height;
      else if(from>source.from||through<source.to){params.from=from;params.to=through;}
      const part=await load((source.id?'/api/v1/table/segments':saved)+'?'+new URLSearchParams(params),signal);
      assert(valid(part.state)&&part.revision===source.revision&&Array.isArray(part.rows)&&
        Number.isSafeInteger(part.total)&&part.total>=0&&(total==null||total===part.total),
        'The saved '+scope+' changed. Start again.');
      total=part.total;
      assert(total<=180000&&part.rows.length<=params.limit&&part.rows.length<=total-rows.length&&(part.rows.length||!total),
        'Incomplete or oversized '+scope+' selection.');
      chars+=json(part.rows).length;
      assert(chars<=96*1024*1024,'Source rows exceed this preview’s memory budget.');
      rows.push(...part.rows);
    }while(rows.length<total);
    return rows;
  }
  async function calculate(options){
    const {mode,recipe,workbook,revision,runner,signal,through,progress,sourceId}=options;
    const source=await checkRevision(revision,signal,sourceId);
    const required=requirements(mode,workbook,source.fields,recipe);
    const missing=required.filter(k=>!source.fields.includes(k));
    assert(!missing.length,(sourceId?'Choose a long run that includes ':'In Bitcoin data, include ')+missing.map(k=>labels[k]).join(', ')+'.');
    const from=options.from??source.from,to=through;
    assert(Number.isSafeInteger(from)&&from>=source.from&&from<=source.to,'Choose a starting block inside the saved range.');
    assert(Number.isSafeInteger(to)&&to>=from&&to<=source.to,'Choose an end height inside the saved range, at or after the starting block.');
    const needed=required.filter(k=>Object.values(scopes).includes(k)||k==='block');
    if(mode==='state')assert(from===0,'This recipe requires history from Genesis. Save the range from block 0.');
    const args={mode,recipe,revision,from,to,sourceFrom:source.from};
    const {stream}=options;
    if(stream!==undefined){
      assert(mode==='fields'&&sourceId&&!source.live&&!source.gaps?.length&&!options.resume&&!options.point&&
        stream?.origin>=source.from&&stream.through<=source.to&&
        stream.origin===host.GatewayExpressions.historyFrom(workbook.fields),
        'A running field needs a complete saved range covering its history.');
      args.stream=stream;
    }else{
      const problem=host.GatewayExpressions.rangeIssue(mode,workbook?.fields,from,to);
      assert(!problem,problem);
    }
    if(mode==='fields')Object.assign(args,{book:workbook.config,columns:workbook.columns,expected:workbook.data.fingerprint});
    if(sourceId){
      const requiredParts=refs=>{
        const keys=requirements('fields',{fields:refs},source.fields);
        for(const key of keys)assert(source.fields.includes(key),'Fixed reference requires '+labels[key].toLowerCase()+' in the selected long run.');
        return keys.filter(k=>k!=='header'&&(Object.values(scopes).includes(k)||k==='block'));
      };
      const result=await continuous.calculate({...options,args,source,to,parts:needed.filter(k=>k!=='header'),requiredParts,readRows});
      return stream?{...result,history:{origin:stream.origin,field:stream.field}}:result;
    }
    // Only data actually consumed by this recipe needs to cover the range.
    for(const key of required){
      const spans=source.field_coverage?.[key]??(key==='header'?[source]:source.coverage);
      let next=from;
      for(const span of spans){
        if(span.from>next)break;
        next=Math.max(next,span.to+1);
      }
      if(next<=to)throw Error(labels[key]+' missing at block '+format(next)+'. Fill the gap or end before it.');
    }
    // A fixed input can precede the selected output rows. Check that input
    // against the same saved source without calculating all intervening rows.
    const hasPins=mode==='fields'&&workbook.fields.some(f=>f.references.some(r=>r.startsWith('block.')));
    const base=hasPins?source.from:from;
    const headers=await readRows(source,'header',signal,null,to,base);
    assert(headers.length===to-base+1,'Missing saved headers.');
    const selected=[];
    for(let h=base;h<=to;h+=200){
      const end=Math.min(to,h+199);
      const blocks=await load('/api/v1/table/blocks?'+new URLSearchParams({from:h,to:end,limit:end-h+1,sort:'height',order:'asc'}),signal);
      assert(blocks.rows?.length===end-h+1,'Selected headers unavailable.');
      for(const row of blocks.rows){
        const i=selected.length;
        assert(headers[i]?.height===base+i&&row.height===base+i&&row.block_hash===headers[i].block_hash,'The block at height '+format(base+i)+' has changed.');
        selected.push(row.block_hash);
      }
    }
    await runner.send('start',args);
    const parts=headers.map(()=>({}));
    for(const scope of needed){
      if(scope==='header')continue;
      progress('Reading '+labels[scope].toLowerCase()+'…');
      for(const p of parts)p[scope]=[];
      const readHeight=to===from?from:undefined;
      const rows=await readRows(source,scope,signal,readHeight,to,from);
      for(const row of rows){
        if(row.height>to)continue;
        const i=row.height-base;
        assert(row.height>=from&&headers[i]&&row.block_hash===selected[i],'A saved row has an invalid parent.');
        parts[i][scope].push(row);
      }
    }
    if(mode==='fields'){
      const targets=new Map();
      for(const ref of new Set(workbook.fields.flatMap(f=>f.references))){
        if(!ref.startsWith('block.'))continue;
        const m=host.GatewayBitcoinFormulas.fixed.exec(ref);
        assert(m,'Invalid fixed reference '+ref+'.');
        const [,at,tx,kind,,key]=m;
        const i=at.length===64?selected.indexOf(at):Number(at)-base;
        assert(i>=0&&i<headers.length,'Fixed reference '+ref+' is outside the verified calculation range.');
        const scope=kind?kind+'s':tx!=null?'transactions':'blocks';
        const refs=targets.get(i)||[];
        refs.push({scope,references:[key],ref});
        targets.set(i,refs);
      }
      for(const [i,refs] of targets){
        const h=base+i,subset={};
        const required=requirements('fields',{fields:refs},source.fields);
        for(const key of required){
          const spans=source.field_coverage?.[key]??(key==='header'?[source]:source.coverage);
          assert(source.fields.includes(key)&&spans.some(r=>r.from<=h&&r.to>=h),
            'Fixed reference needs '+labels[key].toLowerCase()+' at block '+format(h)+'. Fill in the field first.');
          if(key!=='header'&&(Object.values(scopes).includes(key)||key==='block'))
            subset[key]=h<from?await readRows(source,key,signal,h):parts[i][key]??await readRows(source,key,signal,h);
        }
        await runner.send('pins',{header:headers[i],selected:selected[i],parts:subset,revision,refs:refs.map(r=>r.ref)});
      }
    }
    for(let i=from-base;i<headers.length;i++){
      signal.throwIfAborted();
      if(i%20===0||i===headers.length-1)progress('Calculating block '+format(base+i)+' of '+format(to)+'…');
      await runner.send('block',{header:headers[i],selected:selected[i],parts:parts[i],revision});
      parts[i]=null;
    }
    const out=await runner.send('finish');
    await checkRevision(revision,signal);
    assert(out.revision===revision&&out.head?.block_hash===selected.at(-1),'Calculation refers to an older block.');
    return out;
  }
  function mount({node,button,id,doc,message,workbook,downloads,panel,tabs,activate,refresh,change,lock}){
    const tab=button('calc-tab','Calculate',activate);
    const page=node('section',null,'tf-index-page');
    tabs.append(tab);panel.append(page);page.hidden=true;
    const desc=text=>node('p',text,'tf-description');
    const line=node('div',null,'tf-calc-line');
    const sourceList=id(node('select'),'calc-source','Saved data source');
    const recipe=id(node('select'),'calc-recipe','Recipe');
    const groups=new Map();
    for(const [key,title] of presets){
      const name={state:'With full history',project:'Selected blocks',match:'Parsed records'}[key.split('-')[0]];
      if(name&&!groups.has(name)){
        const group=node('optgroup');group.label=name;groups.set(name,group);recipe.append(group);
      }
      option(groups.get(name)||recipe,key,title);
    }
    const stored=option(recipe,'archived','Saved recipe');
    stored.hidden=stored.disabled=true;
    const begin=id(node('input'),'calc-from','From block');
    const end=id(node('input'),'calc-end','As of block');
    for(const field of [begin,end]){field.type='text';field.inputMode='numeric';field.maxLength=10;}
    const control=(title,el)=>{const label=node('label',null,'tf-index-bound');label.append(node('span',title),el);return label;};
    const build=button('calc-run','Calculate',()=>run(),null,'tf-primary');
    const cancel=button('calc-cancel','Cancel',()=>{reset('Run cancelled.');lookForPoint();});
    const startLabel=control('From block',begin);
    const endLabel=control('As of block',end);
    line.append(control('Recipe',recipe),startLabel,endLabel,build,cancel);
    const dataset=control('Saved data',sourceList);
    dataset.hidden=true;
    const sourceText=desc('');
    const pointBar=node('div',null,'tf-run-help tf-resume');
    const pointText=id(node('span'),'checkpoint-status');
    const resume=button('checkpoint-resume','Resume',()=>run(true));
    const pause=button('checkpoint-pause','Pause and save',()=>{pauseRequested=true;controls();});
    const savePoint=button('checkpoint-save','Save restart point',()=>writePoint());
    pointBar.append(pointText,pause,resume,savePoint);
    const sourceHelp=id(node('div',null,'tf-run-help'),'calc-requirements');
    const guidance=node('span');
    const configure=button('calc-configure','Review Bitcoin data',()=>tabs.querySelector(target?'#tf-segment-tab':'#tf-source-tab').click());
    sourceHelp.append(guidance,configure);
    // Match the first required block automatically for a new selection.
    // Never change an explicit request or the interval of a saved result.
    function initialHeight(){
      if(!revision)return '';
      const first=mode()==='fields'?host.GatewayExpressions.historyFrom(workbook().fields):null;
      return String(first!=null&&first>=source.from&&first<=source.to?first:source.from);
    }
    function explain(){
      const kind=archived?.definition?.mode||mode();
      sourceHelp.hidden=true;
      if(page.hidden||!editor.value||archived)return;
      try{
        const available=revision?source.fields:[];
        const book=kind==='fields'?workbook():null;
        const needs=requirements(kind,book,available,kind==='fields'?null:JSON.parse(editor.value));
        const from=kind==='state'?source?.from:heightOf(begin.value),to=heightOf(end.value);
        const bounds=revision&&(!Number.isSafeInteger(from)||from<source.from||from>source.to||
          !Number.isSafeInteger(to)||to<from||to>source.to);
        const preflight=bounds?'Choose blocks within '+format(source.from)+'–'+format(source.to)+' in ascending order.':
          revision?host.GatewayExpressions.rangeIssue(kind,book?.fields,from,to):'';
        const missing=needs.filter(key=>!available.includes(key));
        const gaps=[];
        if(revision&&!source.id)for(const key of needs){
          if(missing.includes(key))continue;
          let expected=from;
          for(const span of source.field_coverage?.[key]??(key==='header'?[source]:source.coverage)){
            if(span.from>expected)break;
            expected=Math.max(expected,span.to+1);
          }
          if(expected<=Math.min(Number(end.value),source.to))gaps.push(labels[key]+' at '+format(expected));
        }
        const warning=kind==='state'&&revision&&source.from>0?'Start at block 0 for a complete history. ':'';
        const issue=preflight||warning+(missing.length?'Required fields missing · '+missing.map(k=>labels[k]).join(', ')+'. ':'')+
          (gaps.length?'First gaps · '+gaps.join(', ')+'.':'');
        configure.hidden=!issue||!!preflight;
        configure.textContent=target?'Review long runs':'Review Bitcoin data';
        const first=host.GatewayExpressions.historyFrom(book?.fields);
        const reason=kind==='state'?'Complete history from block 0 required. ':first!=null?
          'Needs continuous history from '+host.GatewayExpressions.originText(first)+'. ':'';
        guidance.textContent=issue||reason+'Uses '+needs.map(k=>labels[k]).join(', ')+'.';
        sourceHelp.hidden=false;
        sourceHelp.dataset.check=issue?'missing':'ready';
      }catch{ /* Invalid rules are explained by Calculate. */ }
    }
    const rules=node('details',null,'tf-help'),editor=id(node('textarea'),'calc-definition','Calculation rules');
    editor.spellcheck=false;
    const file=node('input');file.type='file';file.accept='.json,application/json';file.hidden=true;
    const tools=node('div',null,'tf-actions');
    const upload=button('calc-import','Open rules…',()=>file.click());
    const download=button('calc-export','Save rules',()=>{
      const a=node('a');a.href=URL.createObjectURL(new Blob([editor.value],{type:'application/json'}));
      a.download='table-'+recipe.value+'.json';doc.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(a.href),10000);
    });
    tools.append(upload,download,file);
    rules.append(node('summary','Formula and source rules'),editor,tools);
    const status=id(node('div',null,'tf-status'),'calc-message');
    status.setAttribute('role','status');
    const notify=(text,bad=false)=>message(text,bad,status);
    const output=node('section',null,'tf-source-results');
    const report=node('strong',null,'tf-calc-report');
    const helper=desc('');
    const form=node('form',null,'tf-source-search tf-result-find');
    const table=id(node('select'),'calc-table','Result fields');
    const by=id(node('select'),'calc-kind','Find by');
    option(by,'rows','Exact value');option(by,'number','Unit number');option(by,'position','Output position');
    const forward=option(by,'forward','Trace forward'),back=option(by,'reverse','Trace back');
    const search=id(node('input'),'calc-filter','Find a value in these results');
    search.type='search';search.placeholder='Value';search.maxLength=256;
    const find=button('calc-find','Find',()=>read(0));
    form.onsubmit=e=>{e.preventDefault();read(0);};form.append(table,by,search,find);
    const viewport=node('div',null,'tf-source-scroll');viewport.tabIndex=0;
    const grid=id(node('table',null,'tf-source-grid'),'calc-grid');
    viewport.append(grid);
    const footer=node('div',null,'tf-index-pages');
    const count=node('span'),prev=button('calc-prev','Previous',()=>read(start-10)),next=button('calc-next','Next',()=>read(start+10));
    const exportRows=button('calc-export-rows','Export range',()=>{
      if(!out||!active||reading||busy||saving||out.partial||out.restored)return;
      const run=active,token=seq,{head}=out,target=table.value,runWorker=runner;
      const name=table.selectedOptions[0].textContent.split(' · ')[0];
      const snapshot=run.definition.mode==='state'&&['live','balances','locations','marked'].includes(target);
      const from=snapshot?head.height:run.from,to=head.height;
      const pinned=archived;
      const fresh=()=>assert(seq===token&&active===run&&out&&runner===runWorker,'Calculation changed. Recalculate before exporting.');
      downloads.open({
        kind:run.definition.name+' · '+name,scope:target,scopes:[[target,name]],snapshot,from,to,revision:run.revision,
        metadata:{as_of:head.height,block_hash:head.block_hash,calculation:run.definition.name,mode:run.definition.mode,
          ...(run.sourceId?{source_id:run.sourceId}:{}),
          recipe_fingerprint:run.definition.mode==='fields'?run.definition.recipe.fingerprint:head.recipe_revision||null,
          run_revision:pinned?.revision||null,
          snapshot,history_from:run.from},
        gaps:(_,a,b)=>host.GatewayTableExport.coverage({from:a,to:b,spans:[{from,to}]}).map(r=>format(r.from)+'–'+format(r.to)),
        async check(signal){
          fresh();
          await checkRevision(run.revision,signal,run.sourceId);
          if(pinned){
            const report=await load('/api/v1/table/calculations',signal);
            assert(report.runs?.some(r=>r.id===pinned.id&&r.revision===pinned.revision&&r.state==='ready'),'Saved calculation changed. Replay it again.');
          }
          fresh();
        },
        async rows({from:a,to:b,signal,progress}){
          return host.GatewayTableExport.readPages({signal,
            page:async(offset,limit)=>{
              fresh();
              const group=await runWorker.send('page',{revision:run.revision,table:target,offset,limit,
                ...(snapshot?{}:{from:a,to:b})});
              fresh();
              assert(group.revision===run.revision,'Unexpected result revision.');
              if(snapshot)group.rows=group.rows.map(row=>({...row,as_of_height:head.height,as_of_hash:head.block_hash}));
              return group;
            },onProgress:(n,total)=>progress('Reading '+format(n)+' of '+format(total)+' rows…')});
        }
      });
    });
    footer.append(count,exportRows,prev,next);
    output.append(report,helper,form,viewport,footer);
    let archived=null,active=null,saving=false,pointWriting=false;
    let target='',single=null,longRuns=[],checking=false,point=null,probe=null,pauseRequested=false;
    const runs=host.GatewayTableRuns.mount({doc,node,button,id,message,change,refresh,indexTabs:workbook.indexTabs,
      review:()=>!reading&&active&&out?{...active,out,runner,signal:ctrl.signal}:null,
      lock:flag=>{saving=flag;lock(flag);controls();},finish:refresh,
      onSelect:item=>{
        reset();++loadSeq;archived=item;
        if(!item){select();return;}
        target=item.source_id||'';
        useSource();
        dirty=true;begin.value=String(item.from);end.value=String(item.to);editor.readOnly=true;
        tools.hidden=false;upload.hidden=true;
        sourceHelp.hidden=true;
        stored.textContent=item.definition?.name||'Saved recipe';recipe.value='archived';
        editor.value=JSON.stringify(item.definition?.recipe||{},null,2);
        controls();
        if(!matches(item)){
          notify('This run uses a different source, version or damaged data. Its values are unavailable.',true);
          return;
        }
        const slice=streamSlice(item);
        notify(slice?'Replay starts at block '+format(slice.origin)+' to verify the running total through block '+format(slice.to)+'.':
          'Review the saved rules. Replay recalculates from the saved source and compares every result.');
      }});
    output.prepend(runs.line,runs.reviewBox);
    page.append(runs.picker,dataset,line,sourceText,sourceHelp,pointBar,rules,status,output,
      desc('Save result stores the calculated fields. A restart point only preserves work in progress. Replay checks the entire saved result from its source.'));
    let revision,source,runner,ctrl,out,start=0,seq=0,reading=false,loadSeq=0,dirty=false,busy=false;
    const definitions=new Map();
    const mode=()=>recipe.value.split('-')[0];
    const streamSlice=item=>item?.definition?.mode==='fields'&&item.source_id&&host.GatewayTableFieldStream?.parse(item.definition.name);
    const matches=item=>item?.state==='ready'&&item.source_revision===revision&&(item.source_id||'')===target&&item.definition?.runtime==='table-scan/1';
    const pointAllowed=()=>!page.hidden&&!!target&&!!revision&&!archived&&mode()==='state'&&source.from===0&&!!editor.value;
    function controls(){
      const disabled=saving||busy||reading||pointWriting;
      build.disabled=disabled||!revision||!editor.value||!!archived&&!matches(archived);
      build.textContent=archived?'Replay':out?.restored?'Verify from Genesis':'Calculate';
      cancel.hidden=!busy;cancel.disabled=pointWriting;build.hidden=busy;
      sourceList.disabled=disabled;
      recipe.disabled=editor.disabled=upload.disabled=runs.picker.disabled=disabled;
      const state=(archived?.definition?.mode||mode())==='state';
      startLabel.hidden=state;line.classList.toggle('tf-calc-state',state);
      const until=state?'As of block':'To block';
      endLabel.firstElementChild.textContent=until;end.setAttribute('aria-label',until);
      begin.disabled=disabled||!!archived||state;
      end.disabled=disabled||!!archived;
      find.disabled=table.disabled=by.disabled=exportRows.disabled=disabled;
      runs.saveButton.disabled=disabled;
      configure.disabled=disabled;
      const last=point?.info.head?.height??-1;
      const damaged=point?.info.state==='damaged';
      pointBar.hidden=!pointAllowed();
      resume.hidden=busy||last<0||!!out;
      resume.disabled=disabled||Number(end.value)<last;
      resume.textContent=Number(end.value)===last?'Reopen at '+format(last):'Resume after '+format(last);
      savePoint.hidden=!out||!point||last>=out.head.height||!!out.partial;
      savePoint.disabled=disabled;
      savePoint.textContent=damaged?'Replace damaged restart point':'Save restart point';
      pause.hidden=!busy||!point||damaged||last>=Number(end.value);
      pause.textContent=pauseRequested?'Pausing…':'Pause and save';
      pause.disabled=pauseRequested||pointWriting;
      if(point&&!pointBar.hidden){
        pointText.textContent=pointWriting?'Saving restart point…':damaged?'Damaged restart data. Recalculate from Genesis to replace it.':
          last>=0?'Restart point at block '+format(last)+'.'+(Number(end.value)<last?' Choose a later end height to resume.':''):
          'Pause at a complete block or save a restart point after calculating.';
      }
    }
    function reset(msg='',bad=false){
      ++seq;
      ctrl?.abort();runner?.stop();runner=ctrl=out=null;busy=reading=pauseRequested=false;
      active=null;runs.reset();output.hidden=true;grid.replaceChildren();table.replaceChildren();notify(msg,bad);controls();
    }
    async function select(){
      if(archived&&revision){begin.value=String(source.from);end.value=String(source.to);dirty=false;}
      archived=null;runs.picker.value='';upload.hidden=false;
      if(!recipe.value||recipe.value==='archived')recipe.value='fields';
      reset();
      const key=recipe.value,ticket=++loadSeq;
      const custom=mode()!=='fields';
      if(!dirty&&revision)begin.value=initialHeight();
      editor.readOnly=!custom;
      tools.hidden=!custom;
      editor.value='';controls();
      try{
        if(!custom){
          const {data}=workbook();
          editor.value=[...data.recipe.functions,...data.recipe.formulas.map(f=>f.scope+' / '+f.source)].join('\n');
          if(!editor.value)notify('Add a Table formula or choose a recipe to calculate.');
        }else{
          if(!definitions.has(key)){
            const jsonFile='/shell/examples/table-'+key.replace(/^project-/,'state-')+'.json';
            const data=await load(jsonFile,AbortSignal.timeout(10000));
            definitions.set(key,JSON.stringify(data,null,2));
          }
          if(ticket===loadSeq)editor.value=definitions.get(key);
        }
      }catch(e){if(ticket===loadSeq)notify('This definition is unavailable. Open a local rules file.',true);}
      controls();explain();lookForPoint();
    }
    recipe.onchange=select;
    editor.oninput=()=>{definitions.set(recipe.value,editor.value);reset();explain();lookForPoint();};
    file.onchange=async()=>{
      const item=file.files[0];file.value='';
      const which=recipe.value,ticket=++loadSeq;
      if(!item||mode()==='fields')return;
      if(item.size>256*1024)return notify('Choose a rules file under 256 KiB.',true);
      try{
        const data=JSON.parse(await item.text());
        if(which!==recipe.value||ticket!==loadSeq)return;
        editor.value=JSON.stringify(data,null,2);editor.oninput();
      }catch{notify('This file is not valid JSON.',true);}
    };
    begin.oninput=end.oninput=()=>{dirty=true;reset();explain();};
    let lastSource='',catalogueTicket=0,pointTask;
    function lookForPoint(){
      probe?.abort();probe=point=pointTask=null;pointText.textContent='';
      controls();
      if(!pointAllowed())return;
      let config;
      try{config=JSON.parse(editor.value);}
      catch{return;}
      const request=probe=new AbortController();
      pointText.textContent='Checking for a restart point…';
      pointTask=continuous.locate(source,config,request.signal).then(saved=>{
        if(request===probe){point=saved;controls();}
      }).catch(e=>{
        if(request===probe){pointText.textContent='Restart point unavailable. '+e.message;controls();}
      });
    }
    function publishing(flag){
      pointWriting=flag;
      lock(flag);controls();
    }
    async function writePoint(){
      if(!pointAllowed()||!out||!point||savePoint.disabled||savePoint.hidden)return;
      const ticket=seq;
      publishing(true);
      try{
        const saved=await continuous.save(source,runner,point,ctrl.signal);
        if(ticket!==seq)return;
        point=saved;
        notify('Restart point saved at block '+format(point.info.head.height)+'.');
      }catch(e){
        if(ticket===seq){notify(e.message,true);lookForPoint();}
      }finally{publishing(false);}
    }
    function useSource(){
      const next=target?longRuns.find(row=>row.id===target):single;
      const revised=valid(next?.state)?next.revision:null;
      const changed=revision!==revised||target!==(source?.id||'');
      if(changed)reset();
      source=next;revision=revised;
      if(revision&&lastSource!==revision){
        dirty=false;lastSource=revision;
      }
      sourceList.replaceChildren();
      option(sourceList,'','Bitcoin data · '+(single?format(single.from)+'–'+format(single.to):checking?'Checking…':'No saved range'));
      for(const row of longRuns){
        const label=row.revision?format(row.from)+'–'+format(row.to)+' · '+
          (row.fields.length===1?'Headers':row.fields.length+' field groups'):'Damaged';
        const field=option(sourceList,row.id,'Long run · '+label+(row.state==='ready'?'':row.state==='unavailable'?' · Unavailable':' · Recheck needed')+' · '+row.id.slice(0,6));
        field.disabled=row.state!=='ready';
      }
      if(target&&!next)option(sourceList,target,'Long run unavailable').disabled=true;
      dataset.hidden=!longRuns.length&&!target;
      sourceList.value=target;
      sourceText.textContent=revision?(target?'Long run · '+source.segments+' chunks':'Bitcoin data')+' · '+
        format(source.from)+'–'+format(source.to)+(source.state==='partial'?' · Gaps in block data':' · Verified source'):
        target&&source?.state==='unavailable'?source.message||'Verification unavailable. Open Long runs for details.':
        target?'Open Long runs and recheck this range before calculating.':
        longRuns.length?'Choose a completed long run or save a Bitcoin data range.':'Save a range under Bitcoin data before calculating.';
      if(!dirty&&!archived&&(target||!checking)){
        begin.value=initialHeight();
        end.value=revision?String(source.to):'';
      }
      if(!target&&checking){sourceText.textContent='Checking Bitcoin data…';sourceHelp.hidden=true;}
      else explain();
      controls();
      if(changed&&!busy)lookForPoint();
    }
    function choose(id){
      if(busy||pointWriting||saving)return;
      const linked=archived;
      archived=null;dirty=false;target=id||'';
      reset();useSource();
      if(linked)select();
    }
    sourceList.onchange=()=>choose(sourceList.value);
    function sync(data,readingSingle){
      single=data;checking=readingSingle;
      if(!checking)workbook.historyDisplay?.sync(data?[data]:[],false);
      useSource();
      const ticket=++catalogueTicket;
      if(checking)return;
      runs.sync(data,longRuns).then(()=>{
        // Selection can happen while a cold catalogue is being verified.
        // Refresh the selected definition, even if it was picked after the
        // request started, and preserve any valid replay already in flight.
        const pick=archived;
        if(ticket!==catalogueTicket||!pick||saving||pointWriting)return;
        const known=runs.tracks().find(track=>track.id===pick.id);
        if(known){
          if(!known.covered||known.revision!==pick.revision||!matches(pick))runs.select(pick.id);
        }else{
          reset('This saved calculation is unavailable. Select another recipe.',true);
          archived=null;editor.value='';controls();
        }
      });
    }
    function setLongRuns(rows){
      workbook.historyDisplay?.sync(rows,true);
      const changed=longRuns.length!==rows.length||rows.some((r,i)=>{
        const old=longRuns[i];
        return r.id!==old.id||r.state!==old.state||r.revision!==old.revision&&r.state==='ready';
      });
      longRuns=rows;
      if(changed)sync(single,checking);
    }
    function error(e){reset(String(e?.message||e).slice(0,300),true);}
    async function run(continueRun=false){
      if(build.disabled||busy)return;
      let expectedHash;
      if(out?.restored&&!continueRun){
        const compareTicket=seq;
        busy=true;controls();notify('Checking the resumed result…');
        try{expectedHash=await runner.send('resultHash',{revision});}
        catch(e){if(compareTicket===seq)error(e);return;}
        if(compareTicket!==seq)return;
      }
      reset();
      const ticket=seq;
      busy=true;controls();
      try{
        const method=archived?.definition?.mode||mode();
        const config=method==='fields'?null:JSON.parse(editor.value);
        const live=workbook();
        const preview=method==='fields'&&(!archived||JSON.stringify(archived.definition.recipe)===JSON.stringify(live.data))?
          workbook.historyDisplay?.begin(live):null;
        const current=method==='fields'&&archived?await workbook(archived.definition.recipe):live;
        if(ticket!==seq)return;
        const name=method==='fields'?current.data.recipe.name:config.name;
        const definition=archived?.definition||{format:'gateway.table-run/1',runtime:'table-scan/1',mode:method,name,
          recipe:method==='fields'?current.data:config};
        const from=method==='state'?source.from:heightOf(begin.value),through=heightOf(end.value);
        active={definition,from,revision,sourceId:target};
        ctrl=new AbortController();runner=createRunner();
        notify('Checking the saved range…');
        if(pointAllowed())await pointTask;
        if(ticket!==seq)return;
        const slice=streamSlice(archived);
        const execute=slice?host.GatewayTableFieldStream.replay:calculate;
        const outcome=await execute({mode:method,workbook:current,revision,recipe:config,runner,sourceId:target,from,slice,
          point:pointAllowed()?point:null,resume:continueRun,shouldPause:()=>pauseRequested,pausing:height=>{
            if(ticket===seq){publishing(true);notify('Saving progress at block '+format(height)+'…');}
          },
          signal:ctrl.signal,through,progress:msg=>{if(ticket===seq)notify(msg);}});
        if(ticket!==seq)return;
        if(outcome.paused){
          point=outcome.paused;
          reset('Paused at block '+format(point.info.head.height)+'. Resume to finish the calculation.');
          return;
        }
        out=outcome;
        if(expectedHash){
          const checkedHash=await runner.send('resultHash',{revision});
          if(ticket!==seq)return;
          assert(checkedHash===expectedHash,'The restart point gave different results. Nothing was saved. Calculate from Genesis without resuming.');
        }
        if(archived){
          notify('Comparing stored field values…');
          await runs.verify(archived,{...active,out,runner,signal:ctrl.signal});
          if(ticket!==seq)return;
        }
        await preview?.capture({runner,out,source,from,to:through,recipe:current,item:archived});
        if(ticket!==seq)return;
        runs.saveButton.hidden=!!archived||!!out.partial||!!out.restored;
        exportRows.hidden=!!out.partial||!!out.restored;
        busy=false;controls();
        table.replaceChildren();search.value='';by.value='rows';
        for(const [key,n] of Object.entries(out.tables))option(table,key,key.replace(/^./,s=>s.toUpperCase())+' · '+format(n));
        const first=(archived?['balances','movements','locations','live','payments','records'].find(k=>Object.hasOwn(out.tables,k)):null)||
          ({ 'state-address':'balances','state-ranges':'locations','state-utxo':'live','state-movements':'movements','state-counters':'counters',
          'project-distribution':'distribution','project-mark':'marks','state-colours':'marked',
          'state-custom-colours':'marked','state-spent-mark':'transfers' })[recipe.value]||
          ['live','payments','records'].find(k=>Object.hasOwn(out.tables,k));
        if(first&&Object.hasOwn(out.tables,first))table.value=first;
        by.hidden=!Object.hasOwn(out.tables,'locations');
        forward.hidden=back.hidden=!Object.hasOwn(out.tables,'movements');
        report.textContent=(out.partial?'Partial results':out.restored?'Resumed preview':expectedHash?'Verified from Genesis':'Calculated')+' through block '+format(out.head.height);
        const missing=Object.values(out.summary).reduce((n,v)=>n+v.unknown,0);
        helper.textContent=[out.restored?'Verify from Genesis to compare every result before saving or exporting. You can save progress separately.':'',
          method!=='state'&&from>source.from?'Selected blocks '+format(from)+'–'+format(through)+'.':'',
          out.note,missing?format(missing)+' unavailable values are shown as —.':'',
          out.partial?doc.getElementById('table-partial-warning').content.textContent:''].filter(Boolean).join(' ');
        output.hidden=false;notify();await read(0);
        if(ticket===seq)preview?.publish();
      }catch(e){
        if(ticket===seq){error(e);lookForPoint();}
      }finally{
        if(pointWriting)publishing(false);
      }
    }
    function display(rows){
      grid.replaceChildren();viewport.scrollLeft=0;
      if(!rows.length)return;
      const names=rows.flatMap(r=>Object.keys(r));
      const mode=active.definition.mode;
      const keys=downloads.baseColumns?.(table.value,names,mode)||[...new Set(names)];
      const header=grid.createTHead().insertRow();
      for(const key of keys)header.append(node('th',key.replaceAll('_',' ')));
      const body=grid.createTBody();
      for(const row of rows){
        const tr=body.insertRow();
        for(const key of keys){
          const cell=tr.insertCell(),v=Object.hasOwn(row,key)?row[key]:null;
          const value=v==null?'—':v===''?'(empty)':typeof v==='object'?json(v):
            ['number','bigint'].includes(typeof v)?format(v):
            /^(?:value_sats|balance_sats|amount|start|length|offset|number|.*_offset)$/.test(key)&&/^-?(0|[1-9]\d{0,24})$/.test(v)?format(BigInt(v)):String(v);
          if(value.length>80){
            const more=node('details');more.append(node('summary',value.slice(0,24)+'…'),node('code',value));cell.append(more);
          }else cell.textContent=value;
        }
      }
      if(keys.length)host.GatewayTableColumns?.attach({table:grid,scope:host.GatewayTableDownload.resultScope(mode,table.value),keys,signal:ctrl.signal});
    }
    async function read(offset){
      if(!out||reading)return;
      const ticket=seq;
      const name=table.value;
      exportRows.textContent=active?.definition.mode==='state'&&['live','balances','locations','marked'].includes(name)?'Export snapshot':'Export range';
      const opts={table:name,offset,limit:10,search:search.value.trim(),kind:by.value,revision};
      reading=true;prev.disabled=next.disabled=true;controls();
      grid.replaceChildren();count.textContent='Checking…';notify();
      try{
        await checkRevision(revision,ctrl.signal,active.sourceId);
        const result=await runner.send('page',opts);
        if(ticket!==seq)return;
        start=offset;
        display(result.rows);
        count.textContent=result.total?format(start+1)+'–'+format(start+result.rows.length)+(result.more?' · More available':' of '+format(result.total)):'No matching rows';
        prev.disabled=start===0;next.disabled=start+result.rows.length>=result.total;
      }catch(e){
        if(ticket!==seq)return;
        if(opts.kind!=='rows'&&/Enter a nonnegative|Use height|amount|range/i.test(e.message)){
          notify(e.message,true);count.textContent='';
        }else error(e);
      }finally{
        if(ticket===seq){reading=false;controls();}
      }
    }
    table.onchange=()=>{by.value='rows';by.onchange();};
    by.onchange=()=>{
      search.value='';search.placeholder=['number','forward','reverse'].includes(by.value)?'Unit number':by.value==='position'?'Height:tx:output:offset':'Exact value';
      if(by.value!=='rows'){
        notify();grid.replaceChildren();count.textContent='Enter a value and choose Find.';prev.disabled=next.disabled=true;
      }else read(0);
      search.focus();
    };
    search.oninput=()=>{prev.disabled=next.disabled=true;};
    search.onsearch=()=>{if(!search.value&&by.value==='rows')read(0);};
    reset();
    return {sync,reset,runs,choose,setLongRuns,locked:()=>pointWriting||runs.locked(),lock:flag=>{tab.disabled=flag||saving||pointWriting;},show(active){
      page.hidden=!active;tab.setAttribute('aria-pressed',String(!!active));
      if(active)select();else{probe?.abort();probe=point=pointTask=null;reset();}
    }};
  }
  host.GatewayTableCalculations={mount,requirements,calculate,createRunner,historyDisplay};
})(typeof window==='undefined'?globalThis:window);
