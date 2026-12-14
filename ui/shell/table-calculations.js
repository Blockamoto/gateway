'use strict';
// Read complete, revision-pinned sibling sequences. A partial page must never
// turn into a subtotal or an apparent unspent set. UI order is irrelevant.
(function(host){
  const saved='/api/v1/table/bitcoin-fields';
  const option=(parent,value,label)=>{
    const o=parent.ownerDocument.createElement('option');o.value=value;o.textContent=label;parent.append(o);return o;
  };
  const format=n=>n.toLocaleString('en-US');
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
      for(const field of book.fields){
        need.add(scopes[field.scope]);
        if(field.scope!=='blocks')need.add('transactions');
        for(const ref of field.references){
          // Fixed dependencies only need coverage at the referenced block.
          if(ref.startsWith('block.'))continue;
          if(['value_sats','script_pubkey','script_sig'].includes(ref))need.add(ref);
          if(['raw_hex','stripped_hex','wtxid','parent_tx.wtxid'].includes(ref))need.add('block');
          if(['first_prev_txid','first_prev_vout'].includes(ref)&&!fields.includes('block'))need.add('inputs');
          if(/^(parent_block\.)?(transaction_count|body_end|count_offset|count_length|length)$/.test(ref)&&
             (ref.startsWith('parent_block.')||field.scope==='blocks')&&!fields.includes('block'))need.add('transactions');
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
        function finish(value,msg){
          clearTimeout(timer);pending=null;
          if(msg)reject(Error(msg));else resolve(value);
        }
        pending={reject:err=>finish(null,err.message)};
        worker.onmessage=({data})=>{if(data.id===id)finish(data.result,data.error);};
        worker.onerror=()=>finish(null,'The calculation worker stopped. Check your selection and try again.');
        try{worker.postMessage({...data,action:'scan:'+action,id});}
        catch(e){finish(null,e.message);}
      });
    }
    return {stop,send};
  }
  async function checkRevision(revision,signal){
    const source=await load(saved+'?revision='+revision,signal);
    assert(valid(source.state)&&source.revision===revision,'The saved fields changed. Check the range again.');
    return source;
  }
  async function readRows(source,scope,signal,height,through=source.to){
    const rows=[];
    let total,chars=0;
    do{
      const params={revision:source.revision,scope,limit:500,offset:rows.length};
      if(height!=null)params.height=height;
      else if(through<source.to){params.from=source.from;params.to=through;}
      const part=await load(saved+'?'+new URLSearchParams(params),signal);
      assert(valid(part.state)&&part.revision===source.revision&&Array.isArray(part.rows)&&
        Number.isSafeInteger(part.total)&&part.total>=0&&(total==null||total===part.total),
        'The saved '+scope+' changed. Start again.');
      total=part.total;
      assert(total<=180000&&part.rows.length<=total-rows.length&&(part.rows.length||!total),
        'Incomplete or oversized '+scope+' selection.');
      chars+=json(part.rows).length;
      assert(chars<=96*1024*1024,'Source rows exceed this preview’s memory budget.');
      rows.push(...part.rows);
    }while(rows.length<total);
    return rows;
  }
  async function calculate({mode,recipe,workbook,revision,runner,signal,through,progress}){
    const source=await checkRevision(revision,signal);
    const required=requirements(mode,workbook,source.fields,recipe);
    const missing=required.filter(k=>!source.fields.includes(k));
    assert(!missing.length,'In Bitcoin data, include '+missing.map(k=>labels[k]).join(', ')+'.');
    const from=source.from,to=through;
    assert(Number.isSafeInteger(to)&&to>=from&&to<=source.to,'Choose an end height inside the saved range.');
    const needed=required.filter(k=>Object.values(scopes).includes(k)||k==='block');
    if(mode==='state')assert(from===0,'This recipe requires history from Genesis. Save the range from block 0.');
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
    const headers=await readRows(source,'header',signal,null,to);
    assert(headers.length===to-from+1,'Missing saved headers.');
    const selected=[];
    for(let h=from;h<=to;h+=200){
      const end=Math.min(to,h+199);
      const blocks=await load('/api/v1/table/blocks?'+new URLSearchParams({from:h,to:end,limit:end-h+1,sort:'height',order:'asc'}),signal);
      assert(blocks.rows?.length===end-h+1,'Selected headers unavailable.');
      for(const row of blocks.rows){
        const i=selected.length;
        assert(headers[i]?.height===from+i&&row.height===from+i&&row.block_hash===headers[i].block_hash,'The block at height '+format(from+i)+' has changed.');
        selected.push(row.block_hash);
      }
    }
    const args={mode,recipe,revision,from,to};
    if(mode==='fields')Object.assign(args,{book:workbook.config,columns:workbook.columns,expected:workbook.data.fingerprint});
    await runner.send('start',args);
    const parts=headers.map(()=>({}));
    for(const scope of needed){
      if(scope==='header')continue;
      progress('Reading '+labels[scope].toLowerCase()+'…');
      for(const p of parts)p[scope]=[];
      const readHeight=to===from&&source.to>to?from:undefined;
      const rows=await readRows(source,scope,signal,readHeight,to);
      for(const row of rows){
        if(row.height>to)continue;
        const i=row.height-from;
        assert(headers[i]&&row.block_hash===selected[i],'A saved row has an invalid parent.');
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
        const i=at.length===64?selected.indexOf(at):Number(at)-from;
        assert(i>=0&&i<headers.length,'Fixed reference '+ref+' is outside the verified calculation range.');
        const scope=kind?kind+'s':tx!=null?'transactions':'blocks';
        const refs=targets.get(i)||[];
        refs.push({scope,references:[key],ref});
        targets.set(i,refs);
      }
      for(const [i,refs] of targets){
        const h=from+i,subset={};
        const required=requirements('fields',{fields:refs},source.fields);
        for(const key of required){
          const spans=source.field_coverage?.[key]??(key==='header'?[source]:source.coverage);
          assert(source.fields.includes(key)&&spans.some(r=>r.from<=h&&r.to>=h),
            'Fixed reference needs '+labels[key].toLowerCase()+' at block '+format(h)+'. Fill in the field first.');
          if(key!=='header'&&(Object.values(scopes).includes(key)||key==='block'))
            subset[key]=parts[i][key]??await readRows(source,key,signal,h);
        }
        await runner.send('pins',{header:headers[i],selected:selected[i],parts:subset,revision,refs:refs.map(r=>r.ref)});
      }
    }
    for(let i=0;i<headers.length;i++){
      signal.throwIfAborted();
      if(i%20===0||i===headers.length-1)progress('Calculating block '+format(from+i)+' of '+format(to)+'…');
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
    const end=id(node('input'),'calc-end','As of block');
    end.type='text';end.inputMode='numeric';end.maxLength=10;
    const control=(title,el)=>{const label=node('label',null,'tf-index-bound');label.append(node('span',title),el);return label;};
    const build=button('calc-run','Calculate',()=>run(),null,'tf-primary');
    const cancel=button('calc-cancel','Cancel',()=>reset('Run cancelled.'));
    line.append(control('Recipe',recipe),control('As of block',end),build,cancel);
    const sourceText=desc('');
    const sourceHelp=id(node('div',null,'tf-run-help'),'calc-requirements');
    const guidance=node('span');
    const configure=button('calc-configure','Review Bitcoin data',()=>tabs.querySelector('#tf-source-tab').click());
    sourceHelp.append(guidance,configure);
    function explain(){
      const kind=archived?.definition?.mode||mode();
      sourceHelp.hidden=true;
      if(page.hidden||!editor.value||archived)return;
      try{
        const available=revision?source.fields:[];
        const needs=requirements(kind,kind==='fields'?workbook():null,available,kind==='fields'?null:JSON.parse(editor.value));
        const missing=needs.filter(key=>!available.includes(key));
        const gaps=[];
        if(revision)for(const key of needs){
          if(missing.includes(key))continue;
          let expected=source.from;
          for(const span of source.field_coverage?.[key]??(key==='header'?[source]:source.coverage)){
            if(span.from>expected)break;
            expected=Math.max(expected,span.to+1);
          }
          if(expected<=Math.min(Number(end.value),source.to))gaps.push(labels[key]+' at '+format(expected));
        }
        const warning=kind==='state'&&revision&&source.from>0?'Start at block 0 for a complete history. ':'';
        const issue=warning+(missing.length?'Required fields missing · '+missing.map(k=>labels[k]).join(', ')+'. ':'')+
          (gaps.length?'First gaps · '+gaps.join(', ')+'.':'');
        configure.hidden=!issue;
        guidance.textContent=issue||(kind==='state'?'Complete history from block 0 required. ':'')+'Uses '+needs.map(k=>labels[k]).join(', ')+'.';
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
      if(!out||!active||reading||busy||saving||out.partial)return;
      const run=active,token=seq,{head}=out,target=table.value,runWorker=runner;
      const name=table.selectedOptions[0].textContent.split(' · ')[0];
      const snapshot=run.definition.mode==='state'&&['live','balances','locations','marked'].includes(target);
      const from=snapshot?head.height:run.from,to=head.height;
      const pinned=archived;
      const fresh=()=>assert(seq===token&&active===run&&out&&runner===runWorker,'Calculation changed. Recalculate before exporting.');
      downloads.open({
        kind:run.definition.name+' · '+name,scope:target,scopes:[[target,name]],snapshot,from,to,revision:run.revision,
        metadata:{as_of:head.height,block_hash:head.block_hash,calculation:run.definition.name,mode:run.definition.mode,
          recipe_fingerprint:run.definition.recipe.fingerprint||head.recipe_revision||null,run_revision:pinned?.revision||null,
          snapshot,history_from:run.from},
        gaps:(_,a,b)=>host.GatewayTableExport.coverage({from:a,to:b,spans:[{from,to}]}).map(r=>format(r.from)+'–'+format(r.to)),
        async check(signal){
          fresh();
          await checkRevision(run.revision,signal);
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
    let archived=null,active=null,saving=false;
    const runs=host.GatewayTableRuns.mount({doc,node,button,id,message,change,refresh,
      review:()=>!reading&&active&&out?{...active,out,runner,signal:ctrl.signal}:null,
      lock:flag=>{saving=flag;lock(flag);controls();},finish:refresh,
      onSelect:item=>{
        reset();++loadSeq;archived=item;
        if(!item){select();return;}
        dirty=true;end.value=String(item.to);editor.readOnly=true;
        tools.hidden=false;upload.hidden=true;
        sourceHelp.hidden=true;
        stored.textContent=item.definition?.name||'Saved recipe';recipe.value='archived';
        editor.value=JSON.stringify(item.definition?.recipe||{},null,2);
        controls();
        if(item.state!=='ready'||item.source_revision!==revision||item.definition?.runtime!=='table-scan/1'){
          notify('This run uses a different source, version or damaged data. Its values are unavailable.',true);
          return;
        }
        notify('Review the saved rules. Replay recalculates from the saved source and compares every result.');
      }});
    output.prepend(runs.line,runs.reviewBox);
    page.append(runs.picker,line,sourceText,sourceHelp,rules,status,output,
      desc('Only Save result writes calculated fields to this profile. Reopen a saved calculation to verify it against its source.'));
    let revision,source,runner,ctrl,out,start=0,seq=0,reading=false,loadSeq=0,dirty=false,busy=false;
    const definitions=new Map();
    const mode=()=>recipe.value.split('-')[0];
    function controls(){
      const disabled=saving||busy||reading;
      build.disabled=disabled||!revision||!editor.value||!!archived&&
        (archived.state!=='ready'||archived.source_revision!==revision||archived.definition?.runtime!=='table-scan/1');
      build.textContent=archived?'Replay':'Calculate';
      cancel.hidden=!busy;build.hidden=busy;
      recipe.disabled=editor.disabled=upload.disabled=runs.picker.disabled=disabled;
      end.disabled=disabled||!!archived;
      find.disabled=table.disabled=by.disabled=exportRows.disabled=disabled;
      runs.saveButton.disabled=disabled;
      configure.disabled=disabled;
    }
    function reset(msg='',bad=false){
      ++seq;
      ctrl?.abort();runner?.stop();runner=ctrl=out=null;busy=reading=false;
      active=null;runs.reset();output.hidden=true;grid.replaceChildren();table.replaceChildren();notify(msg,bad);controls();
    }
    async function select(){
      archived=null;runs.picker.value='';upload.hidden=false;
      if(!recipe.value||recipe.value==='archived')recipe.value='fields';
      reset();
      const key=recipe.value,ticket=++loadSeq;
      const custom=mode()!=='fields';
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
      controls();explain();
    }
    recipe.onchange=select;
    editor.oninput=()=>{definitions.set(recipe.value,editor.value);reset();explain();};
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
    end.oninput=()=>{dirty=true;reset();explain();};
    let lastSource='';
    function sync(data,checking){
      if(revision!==data?.revision||!valid(data?.state))reset();
      if(valid(data?.state)&&lastSource!==data.revision){
        dirty=false;lastSource=data.revision;
      }
      source=data;
      revision=valid(source?.state)?source.revision:null;
      const pick=archived;
      runs.sync(data).then(()=>{
        if(pick&&pick===archived&&data&&revision===data.revision){
          if(runs.tracks().some(track=>track.id===pick.id))runs.select(pick.id);
          else{archived=null;editor.value='';controls();notify('This saved calculation is unavailable. Select another recipe.',true);}
        }
      });
      sourceText.textContent=revision?'Bitcoin data · '+format(source.from)+'–'+format(source.to)+(source.state==='partial'?' · Gaps in block data':' · Verified source'):
        'Save a range under Bitcoin data before calculating.';
      if(!checking&&!dirty)end.value=revision?String(source.to):'';
      if(checking){sourceText.textContent='Checking Bitcoin data…';sourceHelp.hidden=true;}
      else explain();
      controls();
    }
    function error(e){reset(String(e?.message||e).slice(0,300),true);}
    async function run(){
      if(build.disabled||busy)return;
      reset();
      const ticket=seq;
      busy=true;controls();
      try{
        const method=archived?.definition?.mode||mode();
        const config=method==='fields'?null:JSON.parse(editor.value);
        const current=method==='fields'&&archived?await workbook(archived.definition.recipe):workbook();
        if(ticket!==seq)return;
        const name=method==='fields'?current.data.recipe.name:config.name;
        const definition=archived?.definition||{format:'gateway.table-run/1',runtime:'table-scan/1',mode:method,name,
          recipe:method==='fields'?current.data:config};
        active={definition,from:source.from,revision};
        const through=/^(0|[1-9]\d{0,9})$/.test(end.value.trim())?Number(end.value):NaN;
        ctrl=new AbortController();runner=createRunner();
        notify('Checking the saved range…');
        const outcome=await calculate({mode:method,workbook:current,revision,recipe:config,runner,
          signal:ctrl.signal,through,progress:msg=>{if(ticket===seq)notify(msg);}});
        if(ticket!==seq)return;
        out=outcome;
        if(archived){
          notify('Comparing stored field values…');
          await runs.verify(archived,{...active,out,runner,signal:ctrl.signal});
          if(ticket!==seq)return;
        }
        runs.saveButton.hidden=!!archived||!!out.partial;
        exportRows.hidden=!!out.partial;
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
        report.textContent=(out.partial?'Partial results':'Calculated')+' through block '+format(out.head.height);
        const missing=Object.values(out.summary).reduce((n,v)=>n+v.unknown,0);
        helper.textContent=[out.note,missing?format(missing)+' unavailable values are shown as —.':'',
          out.partial?doc.getElementById('table-partial-warning').content.textContent:''].filter(Boolean).join(' ');
        output.hidden=false;notify();await read(0);
      }catch(e){if(ticket===seq)error(e);}
    }
    function display(rows){
      grid.replaceChildren();viewport.scrollLeft=0;
      if(!rows.length)return;
      const names=rows.flatMap(r=>Object.keys(r));
      const priority=['height','tx_index','input_index','output_index','item_index','token_index','occurrence','status','start','length','offset','value_sats','destination'];
      const keys=[...new Set([...priority.filter(k=>names.includes(k)),...names])];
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
        await checkRevision(revision,ctrl.signal);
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
    return {sync,reset,runs,lock:flag=>{tab.disabled=flag||saving;},show(active){
      page.hidden=!active;tab.setAttribute('aria-pressed',String(!!active));
      if(active)select();else reset();
    }};
  }
  host.GatewayTableCalculations={mount,requirements,calculate,createRunner};
})(typeof window==='undefined'?globalThis:window);
