'use strict';
// Table index recipes. Editing is local until Check and Save. A reviewed
// definition has no write controls here. Copies get a separate result root.
(function(win){
  const route='/api/v1/table/index-recipes';
  const text=n=>Number(n).toLocaleString('en-US');
  const bytes=n=>n>=1048576?text(Math.round(n/104857.6)/10)+' MiB':text(n)+' bytes';
  const short=hash=>hash.slice(0,10);
  const coin='state.utxo';
  const names={transactions:'Transactions',inputs:'Inputs',outputs:'Outputs','inputs+outputs':'Inputs and outputs'};
  const storage={
    'positions+keys':'Positions and exact keys',
    positions:'Positions by parent',
    references:'Sorted references',
    current:'Current state and recovery'
  };
  const labels={start:'Start byte',key:'Search key',include:'Keep row if',transaction:'Transaction position',input:'Input position',
    remove_if:'Spend if',remove_key:'Spend key',create_if:'Create if',create_key:'Creation key',value:'Value in sats',
    script_start:'Script start',script_length:'Script length',can_spend:'Spend condition',balanced:'Check amounts'};
  const fields=['start','include','key','transaction','input','remove_if','remove_key','create_if','create_key','value','script_start','script_length','can_spend','balanced'];
  const slotNames={
    block:'Block header and count',transaction:'Transaction start',input:'Input',after_inputs:'After inputs',
    output:'Output',witness:'Witness stack',item:'Witness item',end:'Transaction end'
  };
  function variables(d){
    const tx='height, header_bytes, transaction_count, prior_transactions_bytes, tx_index, has_witness, input_count, output_count, inputs_bytes, coinbase';
    const groups=[['Transaction',tx]];
    if(d.table.includes('inputs'))groups.push(['Input','transaction_start, input_index, prior_inputs_bytes, previous_output']);
    if(d.table.includes('outputs'))groups.push(['Output','transaction_start, output_index, prior_outputs_bytes, value_sats, script_offset, script_length, first_byte']);
    if(d.storage==='current')groups.push(['Spend condition','is_reward, age'],['Amount check','input_total, output_total']);
    return groups;
  }
  function create({doc,node,button,jobs,layout,workbook}){
    const box=node('dialog',null,'tf-projections');
    box.id='tf-index-recipes';box.setAttribute('aria-labelledby','tf-projections-title');
    const head=node('header'),title=node('h2','Index recipes');
    title.id='tf-projections-title';
    const close=button('recipe-close','×',()=>box.close(),'Close index recipes','ir-close');
    const nav=node('div',null,'ir-nav'),main=node('div',null,'ir-main');
    const select=node('select'),tabs=node('div',null,'ir-tabs'),content=node('div',null,'ir-content');
    select.id='tf-recipe-list';select.setAttribute('aria-label','Index recipe');
    const status=node('div',null,'ir-status');status.setAttribute('role','status');
    const controls=node('div',null,'ir-actions');
    const file=node('input');file.type='file';file.accept='.json,application/json';file.hidden=true;
    const shell=node('div',null,'ir-shell');
    head.append(title,close);nav.append(select,tabs);main.append(nav,content);
    shell.append(head,main,status,controls,file);box.append(shell);doc.body.append(box);
    let catalog,current,draft,checked,mode,round=0,request,task,busy=false,dirty=false;
    let selectedId,restoreFocus;
    const note=(message,error=false)=>{
      status.dataset.error=String(error);status.textContent=message||'';status.hidden=!message;
    };
    const line=(tag,text,cls)=>node(tag,text,cls);
    const para=s=>line('p',s,'ir-hint');
    const sub=s=>line('h3',s);
    function btn(id,name,on,primary=false){
      return button(id?'recipe-'+id:null,name,on,null,primary?'ir-primary':'');
    }
    function input(id,name,value,kind='text'){
      const el=node('input');el.id='tf-recipe-'+id;el.type=kind;el.value=value;
      el.setAttribute('aria-label',name);
      if(kind==='number'){el.step=1;el.min=0;el.inputMode='numeric';el.required=true;}
      return el;
    }
    function label(caption,component){
      const el=node('label',null,'ir-field');el.append(line('span',caption),component);return el;
    }
    function check(id,name,on=false){
      const el=node('label',null,'ir-check'),c=input(id,name,'','checkbox');c.checked=on;el.append(c,line('span',name));return {el,c};
    }
    function pair(into,caption,value){
      const row=node('div',null,'ir-pair');row.append(line('span',caption),line('code',value));into.append(row);
    }
    function details(title){
      const wrap=node('details');wrap.append(node('summary',title));return wrap;
    }
    async function call(q,suffix='',signal=request?.signal){
      const url=suffix==='retention'?'/api/v1/table/retention':route+suffix;
      const options={cache:'no-store',credentials:'same-origin',signal};
      if(q)Object.assign(options,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(q)});
      const res=await win.fetch(url,options);
      const data=await res.json();
      if(!res.ok)throw Error(data.error||data.message||'Gateway could not open that result.');
      return data;
    }
    function clearTask(){
      win.clearTimeout(task);request?.abort();request=new AbortController();round++;
      busy=false;shell.removeAttribute('aria-busy');
    }
    async function act(run){
      if(busy)return;
      const n=round;busy=true;shell.setAttribute('aria-busy','true');
      try{await run(()=>round===n&&box.open);}
      catch(e){if(n===round&&box.open&&e.name!=='AbortError')note(e.message,true);}
      finally{if(n===round){busy=false;shell.removeAttribute('aria-busy');}}
    }
    function menu(wanted){
      select.replaceChildren();
      if(draft){
        const opt=node('option','Unsaved · '+draft.name);opt.value='editing';select.append(opt);
      }
      for(const reviewed of [true,false]){
        const group=node('optgroup');group.label=reviewed?'Reviewed definitions':'Your saved revisions';
        for(const entry of catalog.programs.filter(x=>x.reviewed===reviewed)){
          const o=node('option',(reviewed&&entry.id===coin?'Chain State · UTXO recipe':entry.definition.name)+(reviewed?'':' · '+short(entry.revision)));
          o.value=reviewed?entry.id:entry.revision;
          group.append(o);
        }
        if(group.children.length)select.append(group);
      }
      select.value=draft?'editing':wanted;
    }
    function switchTo(entry,tab='definition'){
      current=entry;draft=null;dirty=false;checked=null;
      selectedId=entry.reviewed?entry.id:entry.revision;
      menu(selectedId);show(tab);
    }
    select.onchange=()=>{
      const chosen=catalog.programs.find(x=>(x.reviewed?x.id:x.revision)===select.value);
      if(!chosen)return;
      if(dirty&&!win.confirm('Discard the unsaved changes to this recipe?')){select.value='editing';return;}
      switchTo(chosen);
    };
    function describe(d){
      const row=node('div',null,'ir-origin');
      row.append(line('span','Raw block'),line('i','›'),line('span',names[d.table]),line('i','›'),line('strong',storage[d.storage]));
      return row;
    }
    function show(tab){
      clearTask();mode=tab;tabs.replaceChildren();content.replaceChildren();controls.replaceChildren();
      note(catalog.warnings?.length?catalog.warnings.join(' '):' ',!!catalog.warnings?.length);
      content.scrollTop=0;
      for(const [id,name] of [['definition','Definition'],['layout','Byte layout'],['results','Run & look up']]){
        const b=btn('tab-'+id,name,()=>{if(id!==mode)show(id);});
        b.setAttribute('aria-pressed',String(tab===id));
        b.disabled=id==='results'&&(!!draft||current.reviewed);
        if(b.disabled)b.title='Save a copy to run it here. Reviewed tracks use Play on the Timeline.';
        tabs.append(b);
      }
      if(tab==='definition')definition();
      if(tab==='layout')layoutPanel();
      if(tab==='results')runPanel();
    }
    function fork(blank){
      draft=JSON.parse(JSON.stringify(current.definition));
      if(blank){
        draft.name='New '+storage[draft.storage].toLowerCase();
        draft.functions=[];for(const k of Object.keys(draft.fields))draft.fields[k]='';
      }else draft.name=('My '+draft.name).slice(0,70);
      dirty=false;checked=null;menu();show('definition');
      const title=doc.getElementById('tf-recipe-name');title.focus();title.select();
    }
    function identity(entry){
      const d=details('Storage and version');
      d.append(para('Saved in the selected Table folder. The reader contract fixes field order, byte origin and expression semantics.'));
      pair(d,'Folder',entry.path);pair(d,'Recipe',entry.revision);pair(d,'Reader',entry.contract);
      return d;
    }
    function previewPanel(d){
      const wrap=details('Try one local row');
      wrap.className='ir-preview';
      const request=node('div',null,'ir-range');
      const height=input('example-height','Block height',Math.max(0,Math.min(170,catalog.tip)),'number');
      const tx=input('example-tx','Transaction position',catalog.tip>=170?1:0,'number');
      const child=input('example-child','Child position',catalog.tip>=170&&d.table.includes('outputs')?1:0,'number');
      const group=node('select');group.id='tf-recipe-example-rows';
      for(const tag of d.table.split('+').reverse()){
        const opt=node('option',names[tag]);opt.value=tag;group.append(opt);
      }
      if(d.table.includes('+'))request.append(label('Row type',group));
      request.append(label('Block height',height),label('Transaction',tx));
      const choice=label('',child);
      const childLabel=()=>{choice.firstElementChild.textContent=group.value==='inputs'?'Input':'Output';};
      childLabel();
      if(group.value!=='transactions')request.append(choice);
      const result=node('div',null,'ir-lookup-result');
      const clear=()=>result.replaceChildren();
      group.onchange=()=>{child.value='0';childLabel();clear();};
      request.oninput=clear;
      const values=()=>({height:height.valueAsNumber,tx:tx.valueAsNumber,rows:group.value,
        child:group.value==='transactions'?0:child.valueAsNumber});
      const run=btn('example-run','Preview row',()=>act(async ok=>{
        clear();
        if([height,tx,child].some(x=>!x.checkValidity()))throw Error('Use whole numbers starting at zero.');
        const q={action:'preview',example:values(),definition:d};
        const before=JSON.stringify(q);
        const v=await call(q);
        if(!ok()||before!==JSON.stringify({...q,example:values()}))return;
        for(const [k,val] of v.fields)pair(result,k,val);
        if(v.note)result.append(para(v.note));
        pair(result,'Block hash',v.block_hash);
        note('Checked a local block. This preview saved no result.');
        result.scrollIntoView({block:'nearest'});
      }));
      run.disabled=catalog.tip<0;
      wrap.append(para(catalog.tip<0?'Check headers before previewing.':'Uses a checked local block. Positions start at zero. No download or index build.'),request,run,result);
      return wrap;
    }
    function definition(){
      const d=draft||current.definition;
      const edit=!!draft;
      const group=node('div',null,'ir-subhead');
      group.append(line('span',edit?'New revision':current.reviewed?'Reviewed · read only':'Saved copy','ir-kind'));
      if(edit){
        const title=input('name','Recipe name',d.name);title.maxLength=70;
        title.oninput=()=>{draft.name=title.value;select.options[0].textContent='Unsaved · '+draft.name;invalidate();};group.append(title);
      }else group.append(sub(current.reviewed&&current.id===coin?'Chain State · UTXO recipe':d.name));
      content.append(group,describe(d));
      const functions=node('div',null,'ir-sources');
      const fns=node('textarea');fns.rows=Math.max(2,Math.min(d.functions.length+1,9));
      fns.value=d.functions.join('\n');fns.id='tf-recipe-functions';fns.spellcheck=false;
      fns.readOnly=!edit;fns.placeholder='MY_FUNCTION(position) = position + 8';
      fns.setAttribute('aria-label','Custom functions');
      fns.oninput=()=>{draft.functions=fns.value.split(/\r?\n/).map(l=>l.trim()).filter(Boolean);invalidate();};
      functions.append(sub('Custom functions'),fns);
      if(edit)functions.append(para('One function per line. Use Table expressions with unsigned integers. JavaScript stays in workbook fields.'));
      if(!edit&&d.functions.length&&workbook?.addIndexFunctions){
        const share=btn('share','Copy functions to Table',()=>act(async valid=>{
          const count=await workbook.addIndexFunctions(d.functions);
          if(valid())note(count?count+' '+(count===1?'function added':'functions added')+' to this browser’s Table workbook.':'These functions already exist in Table.');
        }));
        share.title='Copy matching expression functions into this workbook. Existing definitions stay intact.';
        functions.append(share);
      }else if(edit&&workbook?.indexFunctions){
        const available=workbook.indexFunctions();
        if(available.length){
          const vars=new Map(available.map(f=>[f.name.toUpperCase(),f]));
          const source=node('select');source.id='tf-recipe-insert';source.setAttribute('aria-label','Table function');
          for(const f of available){const item=node('option',f.name);item.value=f.name.toUpperCase();source.append(item);}
          const add=btn('insert-fn','Add from Table',()=>{
            const needed=new Set();
            function visit(name){
              const f=vars.get(name);
              if(!f||needed.has(f))return;
              needed.add(f);
              for(const call of f.calls)visit(call.toUpperCase());
            }
            visit(source.value);
            const pending=[];
            for(const f of needed){
              const match=draft.functions.find(line=>line.split('(')[0].trim().toUpperCase()===f.name.toUpperCase());
              if(match&&match!==f.source){note(f.name+' already has a different definition in this copy.',true);return;}
              if(!match)pending.push(f.source);
            }
            if(!pending.length){note('This copy already includes the selected function.');return;}
            fns.value=[...draft.functions,...pending].join('\n');
            fns.oninput();fns.focus();fns.scrollTop=fns.scrollHeight;
            note('Copied from Table. Check formulas to verify these functions with the index inputs.');
          });
          const choose=node('div',null,'ir-local-actions');choose.append(source,add);functions.append(choose);
        }
      }
      content.append(functions);
      const fs=node('div',null,'ir-formulas');fs.append(sub('Field formulas'));
      for(const k of fields.filter(k=>Object.hasOwn(d.fields,k))){
        const val=d.fields[k],title=labels[k]||k;
        const field=node('textarea');field.rows=Math.max(1,Math.ceil(val.length/74));field.spellcheck=false;
        field.id='tf-recipe-field-'+k;field.value=val;field.readOnly=!edit;
        field.setAttribute('aria-label',title);field.placeholder=current.definition.fields[k];
        field.oninput=()=>{draft.fields[k]=field.value;invalidate();};
        fs.append(label(title,field));
      }
      content.append(fs);
      const help=details('Available inputs and functions');
      for(const [title,vars] of variables(d))pair(help,title,vars);
      help.append(para('Use unsigned integers, + − * / %, comparisons, &&, || or !. Division rounds down. The first index and byte offset are zero.'));
      if(d.storage.startsWith('positions'))help.append(para('Return one byte position inside the current row. Copies can point to a field within that row.'));
      pair(help,'Byte reads','BYTE(offset), LE(offset, width), COMPACT_SIZE(offset)');
      pair(help,'Other functions','IF(test, yes, no), AND(a,b), OR(a,b), NOT(test), COMPACT_SIZE_LEN(n)');
      if(d.storage==='positions+keys')pair(help,'Search key','txid or wtxid');
      if(d.storage==='references'||d.storage==='current')pair(help,'Keys','OUTPOINT(previous_txid, previous_output) · OUTPOINT(txid, output_index)');
      help.append(para('Prior byte counts include earlier siblings in the same parent. Input bytes exclude the input count and the witness. Invalid reads and arithmetic overflow stop the result before publication.'));
      content.append(previewPanel(d),help);
      if(!edit){
        content.append(identity(current));
        controls.append(btn('import','Import…',()=>file.click()),btn('export','Export JSON',download),
          btn('blank','Start blank',()=>fork(true)),btn('copy','Make a copy',()=>fork(false),true));
        if(!catalog.warnings.length)note(current.reviewed&&current.id===coin?
          'Chain State follows Spends, Value and Locking Script. Copies run independently with their own saved fields.':
          current.reviewed?'The reviewed track stays on the Timeline. Copies save their own results.':'This revision is fixed. Make another copy to change the formulas.');
      }else{
        const discard=btn('discard','Discard',()=>{if(!dirty||win.confirm('Discard the changes to this revision?'))switchTo(current);});
        const verify=btn('check','Check formulas',()=>act(async ok=>{
          const exact=JSON.stringify(d);
          const out=await call({action:'check',definition:d});
          if(!ok()||exact!==JSON.stringify(d))return;
          checked=out;save.disabled=false;
          note('Formulas compiled. Save creates a separate definition. No blocks have been indexed.');
          const old=content.querySelector('.ir-checked');old?.remove();
          const review=identity(out);review.className='ir-checked';content.append(review);
        }));
        const save=btn('save','Save revision',()=>act(async ok=>{
          if(!checked)return;
          const fixed=checked;
          const value=await call({action:'save',definition:d,id:fixed.id,revision:fixed.revision});
          if(!ok()||fixed!==checked)return;
          const prior=catalog.programs.find(p=>!p.reviewed&&p.revision===value.revision);
          if(!prior)catalog.programs.push(value);
          switchTo(prior||value,'results');
        }),true);
        save.disabled=!checked;controls.append(discard,verify,save);
        note('Write your formulas, then check this version before saving.');
      }
      function invalidate(){
        checked=null;dirty=true;
        content.querySelector('.ir-preview .ir-lookup-result')?.replaceChildren();
        doc.getElementById('tf-recipe-save').disabled=true;
        content.querySelector('.ir-checked')?.remove();
        note('Unsaved changes. Check the formulas to continue.');
      }
    }
    function download(){
      const {definition,revision,contract}=current;
      const content=JSON.stringify({definition,revision,contract},null,2)+'\n';
      const href=win.URL.createObjectURL(new Blob([content],{type:'application/json'}));
      const a=node('a');a.href=href;a.download='Gateway-index-'+short(revision)+'.json';
      a.click();win.setTimeout(()=>win.URL.revokeObjectURL(href),10000);
    }
    file.onchange=()=>act(async ok=>{
      const object=file.files[0];file.value='';if(!object)return;
      if(object.size>131072)throw Error('Choose an index recipe under 128 KiB.');
      const incoming=JSON.parse(await object.text());
      if(!ok())return;
      if(incoming.contract!==catalog.contract)throw Error('This file needs a different reader contract. Open it with the matching version.');
      const copy=await call({action:'check',definition:incoming.definition});
      if(!ok())return;
      if(copy.revision!==incoming.revision)throw Error('The saved fingerprint differs. Check the original export.');
      current=catalog.programs.find(x=>x.reviewed&&x.id===copy.id);
      draft=copy.definition;dirty=true;checked=null;menu();show('definition');
      note('Inspect the imported functions and formulas before choosing Check formulas.');
    });
    function layoutPanel(){
      const wire=catalog.layout;
      content.append(sub('Bitcoin byte layout'),para(wire.origin+'. '+wire.order+'.'));
      const codes=node('div',null,'ir-readers');
      for(const key of Object.keys(slotNames)){
        const part=node('section');part.append(line('strong',slotNames[key]));
        for(const step of wire.functions[key]){
          const [name,kind]=step.split(':');
          pair(part,name,kind==='compact'?'CompactSize':kind==='bytes'?'Length + bytes':kind.startsWith('flag')?'Optional 00 01':kind+' bytes');
        }
        codes.append(part);
      }
      content.append(codes,para('The input count and output count precede their rows. In a witness transaction, read one stack per input after the outputs. Position is the zero-based order of a row. The reader is pinned for source checks.'));
      controls.append(btn('back','Back to definition',()=>show('definition'),true));
      note('Inspect the wire fields shared by all five recipes.');
    }
    function runPanel(){
      const instance=round,entry=current,{definition:d,id,revision}=entry;
      const still=()=>box.open&&instance===round;
      const target={id,revision};
      const forCoins=id===coin;
      const summary=node('div',null,'ir-result');
      const live=node('div',null,'ir-run-line');
      const buttons=node('div',null,'ir-local-actions');
      const plan=node('section',null,'ir-plan');
      const settings=node('div',null,'ir-local-actions');
      const selection=node('div',null,'ir-local-actions');
      const range=node('div',null,'ir-range');
      const first=input('from','First block',0,'number'),last=input('to','Last block',Math.max(0,Math.min(catalog.tip,170)),'number');
      first.disabled=forCoins;
      const amounts=check('values','Value',true),scripts=check('scripts','Locking script'),undo=check('undo','Undo · 288 blocks',true);
      const follow=check('follow','Live'),peers=check('peers','Allow Bitcoin peers for missing blocks');
      range.append(label('First block',first),label('Last block',last));
      const retention=para('');
      if(forCoins)settings.append(amounts.el,scripts.el,undo.el);
      selection.append(follow.el,peers.el);
      const disclosure=details('Storage and revision');
      pair(disclosure,'Folder',entry.path);pair(disclosure,'Revision',revision);
      const cost=forCoins?'42 bytes per live key and creation position. Value adds 8 bytes. Scripts add their actual length, plus database overhead.':
        win.GatewayLocators.tracks.find(f=>f.id===id)?.detail;
      disclosure.append(para(cost));
      const confirm=node('div',null,'ir-review');
      confirm.hidden=true;
      const cancel=()=>{confirm.hidden=true;confirm.replaceChildren();};
      const review=btn('review','Review run',()=>act(reviewRun),true);
      const remove=btn('remove','Clear result…',()=>act(clearReview));remove.hidden=true;
      controls.append(remove,review);
      plan.append(sub('Index a range'),range,settings,retention,selection);
      if(!forCoins)settings.hidden=true;
      const header=node('div',null,'ir-subhead');
      header.append(line('span','Saved copy','ir-kind'),sub(d.name));
      content.append(header,summary,live,buttons,plan,disclosure,confirm);
      const runop=(action,previous,track)=>act(async ok=>{
        const view=await call({action,previous,track},'/run');
        if(!ok())return;cancel();await refresh(view.field_run);
      });
      let latest,info;
      function describePolicy(){
        const lines=[];
        if(forCoins){
          lines.push('Starts at genesis.');
          if(!amounts.c.checked)lines.push('Value checks are off.');
          if(!undo.c.checked)lines.push('No undo. A chain reorganisation may require a full replay.');
        }
        if(follow.c.checked)lines.push('Live will continue to the header tip and follow new blocks.');
        if(peers.c.checked)lines.push('Missing data may be downloaded when networking is available.');
        retention.textContent=lines.join(' ');retention.hidden=!lines.length;
        retention.dataset.warn=forCoins&&(!undo.c.checked||!amounts.c.checked)?'true':'false';
      }
      plan.addEventListener('input',()=>{cancel();describePolicy();});
      const query=node('section',null,'ir-lookup');content.append(query);
      function renderState(job,state){
        latest=job;info=state;
        const playing=['indexing','following','waiting','paused'].includes(job.state);
        const t=playing?job.tracks.find(t=>t.id===id):null;
        const active=t&&t.recipe===revision;
        const firstError=job.tracks?.find(t=>t.recipe===revision&&t.state==='error');
        const locked=forCoins&&state.state!=='empty';
        const ready=state.state==='ready';
        const covered=state.coverage?.map(a=>text(a.from)+'–'+text(a.to)).join(', ')||'No checked range';
        const detail=[state.state==='empty'?'No results yet':text(state.rows)+' rows',bytes(state.bytes),covered];
        if(forCoins&&ready){
          detail.push(text(state.undo)+' undo changes');
          if(state.amounts)detail.push(text(state.total_sats)+' sats');
        }
        summary.textContent=detail.join('  ·  ');
        // Do not replace focused controls on every progress poll.
        const actionKey=[job.id,job.state,!!active].join('|');
        if(buttons.dataset.phase!==actionKey){
          buttons.dataset.phase=actionKey;
          buttons.replaceChildren();
          if(active){
            const paused=job.state==='paused';
            if(job.tracks.length===1)buttons.append(btn('pause',paused?'Resume':'Pause',()=>runop(paused?'resume':'pause',job.id)));
            buttons.append(btn('stop','Stop this copy',()=>runop('remove',job.id,id)));
          }
        }
        if(active){
          live.textContent=job.state==='paused'?'Paused · saved work stays available.':t.message||job.state;
        }else if(t)live.textContent='Another revision uses this storage type. Stop it before running this copy.';
        else live.textContent=firstError?.message||((job.state==='error'||job.state==='paused')?job.message:'');
        live.hidden=!live.textContent;live.dataset.error=String(!!firstError||job.state==='error');
        buttons.hidden=!active;
        if(locked){
          amounts.c.checked=state.amounts;scripts.c.checked=state.scripts;undo.c.checked=state.undo_limit!==0;
        }
        for(const c of [amounts,scripts,undo])c.c.disabled=locked||!!active;
        plan.hidden=!!active;
        remove.hidden=!!active||state.state==='empty';
        review.hidden=!!active;
        review.disabled=!!t||job.state==='paused';
        query.hidden=!ready;
        describePolicy();
      }
      // A pause, stop or start may finish during an earlier poll. Always
      // render the latest response and discard stale coverage and lookups.
      let sequence=0,lastResult,querySequence=0;
      async function refresh(receipt){
        if(!still())return;
        const serial=++sequence;
        win.clearTimeout(task);
        try{
          const [job,state]=await Promise.all([receipt||call(null,'/run'),call({action:'status',...target})]);
          if(!still()||serial!==sequence)return;
          if(lastResult!==state.revision){
            querySequence++;output.replaceChildren();
          }
          lastResult=state.revision;
          renderState(job,state);
          if(['indexing','following','waiting','paused'].includes(job.state))task=win.setTimeout(()=>refresh(),job.state==='indexing'?1000:2500);
        }catch(e){
          if(still()&&serial===sequence){querySequence++;output.replaceChildren();note(e.message,true);review.disabled=true;query.hidden=true;}
        }
      }
      async function reviewRun(ok){
        if(!first.checkValidity()||!last.checkValidity()||first.valueAsNumber>last.valueAsNumber)throw Error('Enter a valid range of whole block heights.');
        const selection=()=>({id,recipe:revision,from:first.valueAsNumber,to:last.valueAsNumber,follow:follow.c.checked,
          allow_peers:peers.c.checked,...(forCoins?{amounts:amounts.c.checked,scripts:scripts.c.checked,no_undo:!undo.c.checked}:{})});
        const before=JSON.stringify(selection());
        const approved=await call({action:'review',...target,track:selection()});
        if(!ok()||before!==JSON.stringify(selection()))return;
        const previous=latest.id;
        const start=btn('start','Start copy',()=>act(async valid=>{
          if(before!==JSON.stringify(selection()))throw Error('The range changed. Review the selection again.');
          const result=await call({action:'start',previous,tracks:[approved]},'/run');
          if(!valid())return;
          cancel();note('Copy approved. The main Timeline continues independently.');
          await refresh(result.field_run);content.scrollTop=0;
        }),true);
        const c=node('div',null,'ir-local-actions');
        c.append(btn('cancel-review','Cancel',cancel),start);
        const source=approved.allow_peers?'Local data, then Bitcoin peers for missing blocks':'Local data only';
        const flags=forCoins?[approved.amounts?'Value':'',approved.scripts?'Locking script':'',approved.no_undo?'Undo off':'Undo · 288'].filter(Boolean).join(' · '):'';
        confirm.replaceChildren(sub('Review this copy'),line('strong',d.name+' · '+text(approved.from)+' – '+text(approved.to)+(approved.follow?' · Live':'')),
          para([source,flags].filter(Boolean).join(' · ')),para('Reuses checked blocks and saved coverage of this revision. Writes separate results without copying the archive.'),para(cost));
        pair(confirm,'Folder',entry.path);
        confirm.append(c);confirm.hidden=false;start.focus();confirm.scrollIntoView({block:'nearest'});
      }
      async function clearReview(ok){
        const choice={tracks:[id],recipe:revision};
        const reviewed=await call({action:'review',...choice},'retention');
        if(!ok())return;
        if(reviewed.blockers.length)throw Error(reviewed.blockers.join(' '));
        if(!reviewed.ranges.length)throw Error('This copy no longer has saved results.');
        const apply=btn('confirm-clear','Clear this result',()=>act(async valid=>{
          await call({action:'remove',...choice,previous:reviewed.revision},'retention');
          if(!valid())return;
          cancel();note('Result cleared. The definition and the original track are unchanged.');
          await refresh();
        }));
        apply.className='ir-danger';
        const c=node('div',null,'ir-local-actions');c.append(btn('cancel-clear','Keep result',cancel),apply);
        confirm.replaceChildren(sub('Clear the saved result?'),para('Permanently remove '+bytes(reviewed.bytes)+' from this revision'+(forCoins?', including its current state and any recovery data':'')+'. Rebuilding requires the original blocks. Other revisions and raw blocks stay in place.'),c);
        confirm.hidden=false;c.firstChild.focus();confirm.scrollIntoView({block:'nearest'});
      }
      const useID=forCoins||d.storage==='references';
      const txKey=d.storage==='positions+keys';
      const hash=input('hash',d.fields.key==='wtxid'?'Witness transaction ID':'Transaction ID','');
      hash.spellcheck=false;hash.autoComplete='off';hash.maxLength=64;
      const height=input('height','Block height',Math.min(170,catalog.tip),'number');
      const row=input('tx','Transaction position',0,'number');
      const child=input('child',d.table==='inputs'?'Input position':'Output position',0,'number');
      const hashRow=label(hash.getAttribute('aria-label')+(txKey?' · optional':''),hash);
      const coords=node('div',null,'ir-range');coords.append(label('Block height',height),label('Transaction',row));
      const n=label(d.table==='inputs'&&!useID?'Input':'Output',child);
      if(!txKey)coords.append(n);
      if(useID||txKey)query.append(sub('Look up a result'),hashRow);
      else query.append(sub('Look up a saved byte position'));
      if(useID)coords.replaceChildren(n);
      if(txKey)hash.oninput=()=>{coords.hidden=!!hash.value.trim();};
      const output=node('div',null,'ir-lookup-result');
      const lookup=btn('lookup','Look up',()=>act(async valid=>{
        const byKey=useID||txKey&&hash.value.trim()!=='';
        const field=el=>{if(!el.checkValidity())throw Error('Enter a non-negative whole number.');return el.valueAsNumber;};
        const q=byKey?{id,txid:hash.value.trim().toLowerCase(),...(useID?{vout:field(child)}:{})}:
          {id,height:field(height),tx_index:field(row),...(!txKey?{child_index:field(child)}:{})};
        output.replaceChildren();
        const stamp=++querySequence;
        const result=await call({action:'lookup',...target,query:q});
        if(!valid()||stamp!==querySequence)return;
        if(forCoins){
          const m=result.match;
          pair(output,'Membership',m.status+' · block '+text(result.height));
          if(m.status==='present'){
            pair(output,'Created',text(m.height)+' · transaction '+m.tx_index);
            pair(output,'Value',m.value_sats==null?'Not retained':text(m.value_sats)+' sats');
            pair(output,'Locking script',m.script_pubkey??'Not retained');
          }else output.append(para(m.message));
        }else if(byKey){
          if(!result.matches.length)output.append(para('No match in this revision’s saved ranges. Other heights are unknown.'));
          for(const hit of result.matches)pair(output,'Block '+text(hit.height),'Transaction '+hit.tx_index+' · '+(hit.input_index!=null?'input '+hit.input_index:'byte '+text(hit.offset)));
        }else{
          pair(output,'Byte position',text(result.offset));
          pair(output,'Block',text(result.height));pair(output,'Block hash',result.block_hash);
        }
        note('Result from this revision only.');output.scrollIntoView({block:'nearest'});
      }),true);
      query.append(coords,lookup,output);
      query.addEventListener('input',()=>{querySequence++;output.replaceChildren();});
      query.hidden=true;review.disabled=true;
      note('Custom results are separate from the reviewed tracks.');refresh();
    }
    function open(id){
      if(box.open)return;
      restoreFocus=doc.activeElement;
      clearTask();
      box.showModal();
      note('Reading recipe definitions…');
      act(async ok=>{
        const lib=await call();
        if(!ok())return;
        catalog=lib;
        const entry=lib.programs.find(x=>x.id===id&&x.reviewed)||
          lib.programs.find(x=>x.revision===selectedId&&!x.reviewed)||lib.programs[0];
        switchTo(entry);
      });
    }
    box.addEventListener('cancel',e=>{if(dirty&&!win.confirm('Discard the changes to this recipe?'))e.preventDefault();});
    close.onclick=()=>{if(!dirty||win.confirm('Discard the changes to this recipe?'))box.close();};
    box.onclose=()=>{
      clearTask();dirty=false;draft=null;current=null;checked=null;
      content.replaceChildren();controls.replaceChildren();tabs.replaceChildren();select.replaceChildren();
      restoreFocus?.focus?.({preventScroll:true});
    };
    doc.addEventListener('gateway:index-recipes',()=>open());
    return {open};
  }
  win.GatewayIndexRecipes={create};
})(window);
