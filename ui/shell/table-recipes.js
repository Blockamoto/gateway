'use strict';
// Table index recipes. Editing is local until Check and Save. Reviewed
// definitions can be assigned to compatible empty tracks or saved as private revisions.
(function(win){
  const route='/api/v1/table/index-recipes';
  const text=n=>Number(n).toLocaleString('en-US');
  const bytes=n=>n>=1048576?text(Math.round(n/104857.6)/10)+' MiB':text(n)+' bytes';
  const short=hash=>hash.slice(0,10);
  const coin='state.utxo',keyed='state.keyed';
  const names={transactions:'Transactions',inputs:'Inputs',outputs:'Outputs','inputs+outputs':'Inputs and outputs'};
  const storage={
    'positions+keys':'Positions and exact keys',
    positions:'Positions by parent',columns:'Output fields',
    references:'Sorted references',
    current:'Current state and recovery',keyed:'Keyed state and recovery'
  };
  const shapes=[
    ['transactions','positions+keys','locators.transactions','Transaction Locators','start key','Use the first byte of each transaction and its non-witness transaction ID.'],
    ['inputs','positions','locators.inputs','Input Locators','start','Locate the first byte of each input within the block.'],
    ['outputs','positions','locators.outputs','Output Locators','start','Locate the first byte of each output within the block.'],
    ['inputs','references','locators.spenders','Spends','include key transaction input','Link each previous output to its spending input. Skip the coinbase input.'],
    ['outputs','columns','outputs','Value and Locking Script','transaction key value script_start script_length','Define the two output fields together. You can arm each one independently.'],
    ['inputs+outputs','current',coin,'Chain State and Undo','remove_if remove_key create_if create_key value script_start script_length can_spend balanced','Replay Spends, Value and Locking Script. Gateway records Undo when your rules change an entry.']
  ].map(([table,storage,id,title,keys,hint])=>({table,storage,id,title,fields:keys.split(' '),hint}));
  const labels={start:'Start byte',key:'Search key',include:'Keep row if',transaction:'Transaction position',input:'Input position',
    remove_if:'Spend if',remove_key:'Spend key',create_if:'Create if',create_key:'Creation key',value:'Value in sats',
    script_start:'Script start',script_length:'Script length',can_spend:'Spend condition',balanced:'Check amounts'};
  const fields=['start','include','key','transaction','input','remove_if','remove_key','create_if','create_key','value','script_start','script_length','can_spend','balanced'];
  const keyFields={
    input_when:['Process input if','!coinbase'],input_key:['Input key','OUTPOINT(previous_txid, previous_output)'],
    input_action:['Input action','IF(exists, erase, reject)'],input_value:['Input value','0'],
    input_start:['Input byte offset','0'],input_length:['Input byte count','0'],
    output_when:['Process output if','height > 0'],output_key:['Output key','OUTPOINT(txid, output_index)'],
    output_action:['Output action','write'],output_value:['Output value','value_sats'],
    output_start:['Output byte offset','script_offset'],output_length:['Output byte count','script_length'],
    tx_check:['Check after transaction','1'],block_check:['Check after block','1'],
    retain:['Keep previous entry if','!OPTION("prune") || !removed']
  };
  const slotNames={
    block:'Block header and count',transaction:'Transaction start',input:'Input',after_inputs:'After inputs',
    output:'Output',witness:'Witness stack',item:'Witness item',end:'Transaction end'
  };
  function variables(d){
    const tx='height, header_bytes, transaction_count, prior_transactions_bytes, tx_index, has_witness, input_count, output_count, inputs_bytes, coinbase';
    const groups=[['Transaction',tx]];
    if(d.table.includes('inputs'))groups.push(['Input','transaction_start, input_index, prior_inputs_bytes, previous_output']);
    if(d.table.includes('outputs'))groups.push(['Output','transaction_start, output_index, prior_outputs_bytes, value_sats, script_offset, script_length, first_byte']);
    if(d.storage==='columns')groups.push(['Output bytes','output_start']);
    if(d.storage==='current')groups.push(['Spend condition','is_reward, age'],['Amount check','input_total, output_total']);
    if(d.storage==='keyed')groups.push(
      ['Block','subsidy, block_word0 through block_word3 (four words of the displayed block hash)'],
      ['After key lookup','exists, old_value, old_height, old_tx_index, old_coinbase, age'],
      ['Actions','write, erase, skip, reject'],
      ['After lookup or in checks','state_count, state_total'],
      ['Transaction check','input_total, output_total'],
      ['Block check','block_inputs, block_outputs, reward_total']);
    return groups;
  }
  function create({doc,node,button,jobs,layout,workbook,undo}){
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
    let selectedId,restoreFocus,assigning=false;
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
    function adopt(lib){
      catalog=lib;
      if(lib.output_columns?.revision){
        const manifest=lib.output_columns;
        lib.programs.push({...manifest,reviewed:true,path:'Shared block ranges'});
      }
      if(lib.timeline){
        const boot=doc.getElementById('index-bootstrap');
        if(boot)boot.textContent=JSON.stringify({...JSON.parse(boot.textContent),timeline:lib.timeline});
        doc.dispatchEvent(new win.CustomEvent('gateway:timeline-definitions',{detail:lib.timeline}));
      }
    }
    // Starting here never copies a reviewed definition. The selected row
    // and result type determine only the names and types of the empty slots.
    function picker(){
      clearTask();mode='choose';assigning=false;dirty=false;checked=null;draft=null;
      tabs.replaceChildren();content.replaceChildren();controls.replaceChildren();content.scrollTop=0;
      menu('new-track');
      content.append(sub('Build a Timeline track'),
        para('Start with a Bitcoin row and choose what to save. Enter your own formulas in the next step. The track will appear in Timeline after you save it.'));
      function chooser(id,caption){
        const el=node('select');el.id='tf-recipe-'+id;el.setAttribute('aria-label',caption);
        content.append(label(caption,el));return el;
      }
      const rows=chooser('rows','Read from'),result=chooser('shape','Save as');
      const option=(text,value)=>{const o=node('option',text);o.value=value;return o;};
      rows.append(option('Choose rows…',''));
      for(const [type,name] of Object.entries(names))rows.append(option(name,type));
      const info=para('');content.append(info);
      const next=btn('continue','Enter formulas',()=>{
        const shape=shapes.find(r=>r.id===result.value&&r.table===rows.value);
        if(!shape)return;
        assigning=true;
        draft={format:catalog.format,name:'',table:shape.table,storage:shape.storage,functions:[],fields:Object.fromEntries(shape.fields.map(k=>[k,'']))};
        menu();show('definition');doc.getElementById('tf-recipe-name').focus();
      },true);
      result.onchange=()=>{
        const s=shapes.find(r=>r.id===result.value);
        info.textContent=s?s.hint:'';
        next.disabled=!s;
        note(s&&catalog.timeline.enabled.includes(s.id)?
          'This track already has a definition. You can replace it only when the track is stopped and has no results.':
          'Saving a definition does not start indexing.');
      };
      rows.onchange=()=>{
        result.replaceChildren(option('Choose a result…',''));
        for(const s of shapes.filter(s=>s.table===rows.value))result.append(option(s.title,s.id));
        result.disabled=!rows.value;
        if(result.options.length===2)result.selectedIndex=1;
        result.onchange();
      };
      rows.onchange();
      const other=node('div',null,'ir-local-actions');
      other.append(btn('new-state','New state index…',newState),btn('import','Import…',()=>file.click()));
      content.append(sub('Independent recipes'),para('Create your own keyed state and Undo, or load a saved recipe for review.'),other);
      if(current)controls.append(btn('back','Back',()=>switchTo(current)));
      controls.append(next);
    }
    function editAssignment(){
      assigning=true;draft=JSON.parse(JSON.stringify(current.definition));
      dirty=false;checked=null;menu();show('definition');doc.getElementById('tf-recipe-name').focus();
    }
    function menu(wanted){
      select.replaceChildren();
      if(draft){
        const opt=node('option','Unsaved · '+draft.name);opt.value='editing';select.append(opt);
      }
      for(const reviewed of [true,false]){
        const group=node('optgroup');group.label=reviewed?'Timeline definitions':'Your saved revisions';
        for(const entry of catalog.programs.filter(x=>x.reviewed===reviewed)){
          const o=node('option',(reviewed&&entry.id===coin&&!catalog.timeline?.names[coin]?'Chain State · UTXO recipe':entry.definition.name)+(reviewed?'':' · '+short(entry.revision)));
          o.value=reviewed?entry.id:entry.revision;
          group.append(o);
        }
        if(group.children.length)select.append(group);
      }
      const create=node('optgroup');create.label='Create';
      const start=node('option','New Timeline track…');start.value='new-track';create.append(start);
      const opt=node('option','New state index…');opt.value='new-keyed';create.append(opt);select.append(create);
      select.value=draft?'editing':wanted;
    }
    function switchTo(entry,tab='definition'){
      current=entry;draft=null;dirty=false;checked=null;assigning=false;
      if(!current){picker();return;}
      selectedId=entry.reviewed?entry.id:entry.revision;
      menu(selectedId);show(tab);
    }
    select.onchange=()=>{
      const chosen=catalog.programs.find(x=>(x.reviewed?x.id:x.revision)===select.value);
      if(!chosen&&!['new-keyed','new-track'].includes(select.value))return;
      if(dirty&&!win.confirm('Discard the unsaved changes to this recipe?')){select.value='editing';return;}
      if(chosen){switchTo(chosen);return;}
      if(select.value==='new-track'){picker();return;}
      newState();
    };
    function newState(){
      assigning=false;draft={name:'New state index',format:catalog.format,table:'inputs+outputs',storage:'keyed',functions:[],fields:{}};
      dirty=false;checked=null;menu();show('definition');doc.getElementById('tf-recipe-name').select();
    }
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
      assigning=false;draft=JSON.parse(JSON.stringify(current.definition));
      if(blank){
        draft.name='New '+storage[draft.storage].toLowerCase();
        delete draft.answers;draft.functions=[];if(draft.storage==='keyed')draft.fields={};else for(const k of Object.keys(draft.fields))draft.fields[k]='';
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
        const q={action:assigning||d.storage==='columns'||(!draft&&current?.reviewed)?'preview-track':'preview',example:values(),definition:d};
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
      const assigned=!edit&&current.reviewed&&catalog.timeline?.names?.[current.id];
      group.append(line('span',edit?(assigning?'Timeline track':'New revision'):assigned?'Your Timeline track':current.reviewed?'Reviewed · read only':d.storage==='keyed'?'Custom state':'Saved copy','ir-kind'));
      if(edit){
        const title=input('name','Recipe name',d.name);title.maxLength=70;
        title.oninput=()=>{draft.name=title.value;select.options[0].textContent='Unsaved · '+draft.name;invalidate();};group.append(title);
      }else group.append(sub(current.reviewed&&current.id===coin&&!assigned?'Chain State · UTXO recipe':d.name));
      if(!edit)group.append(btn('new-track','New Timeline track…',picker),btn('new-state','New state index…',newState));
      if(edit&&assigning){
        const shape=shapes.find(s=>s.storage===d.storage&&s.table===d.table);
        group.querySelector('input').placeholder='Name your track';
        if(shape)group.append(para(shape.title+' · '+shape.hint));
      }
      content.append(group,describe(d));
      const keys=d.storage==='keyed';
      if(keys)content.append(para('Each key stores a number and optional bytes. Gateway tracks changes for Undo. Choose a key and action for inputs, outputs or both. Leave unused events blank.'));
      const functions=node('div',null,'ir-sources');
      const lines=d.functions||[];
      const fns=node('textarea');fns.rows=Math.max(2,Math.min(lines.length+1,9));
      fns.value=lines.join('\n');fns.id='tf-recipe-functions';fns.spellcheck=false;
      fns.readOnly=!edit;fns.placeholder='MY_FUNCTION(position) = position + 8';
      fns.setAttribute('aria-label','Custom functions');
      fns.oninput=()=>{delete draft.answers;draft.functions=fns.value.split(/\r?\n/).map(l=>l.trim()).filter(Boolean);invalidate();};
      functions.append(sub('Custom functions'),fns);
      if(edit)functions.append(para('One function per line. Use Table expressions with unsigned integers. JavaScript stays in workbook fields.'));
      if(edit&&!assigning){
        const options=details('Add an Arm checkbox');
        options.append(para('Declare a question on its own line in Custom functions. Read its answer from a function or a field. Each choice keeps independent results. Editing declarations resets the choices to their defaults.'));
        pair(options,'Question','OPTION_BOOL("include_zero", "Include zero amounts?", false)');
        pair(options,'Use in a rule','value_sats > 0 || OPTION("include_zero")');
        if(keys){
          pair(options,'History question','OPTION_BOOL("prune", "Prune previous values?", false)');
          pair(options,'Keep previous entry if','!OPTION("prune")');
          options.append(para('An empty retention rule keeps only the current entry and Undo. A true rule archives the value at the start of a block when the key changes. A false rule omits that copy. Undo always protects the recovery window.'));
          pair(options,'Retention inputs','height, removed, age, old_value, old_height, old_tx_index, old_size, key_number, state_count, state_total');
        }
        functions.append(options);
      }else if(!edit&&current?.options?.length){
        const choices=details('Saved Arm options');
        for(const o of current.options)pair(choices,o.label,d.answers[o.key]?'On':'Off');
        functions.append(choices);
      }
      if(!edit&&lines.length&&!current.options?.length&&workbook?.addIndexFunctions){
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
              const match=(draft.functions||[]).find(line=>line.split('(')[0].trim().toUpperCase()===f.name.toUpperCase());
              if(match&&match!==f.source){note(f.name+' already has a different definition in this copy.',true);return;}
              if(!match)pending.push(f.source);
            }
            if(!pending.length){note('This copy already includes the selected function.');return;}
            fns.value=[...(draft.functions||[]),...pending].join('\n');
            fns.oninput();fns.focus();fns.scrollTop=fns.scrollHeight;
            note('Copied from Table. Check formulas to verify these functions with the index inputs.');
          });
          const choose=node('div',null,'ir-local-actions');choose.append(source,add);functions.append(choose);
        }
      }
      content.append(functions);
      const fs=node('div',null,'ir-formulas');fs.append(sub('Field formulas'));
      if(keys){
        const primer=details('How to build a state rule');
        primer.append(para('For a simple running total, leave inputs blank. Set Output key to 0, Output action to write and Output value to old_value + value_sats. Each output updates the same key.'));
        pair(primer,'write','Save the new number and any selected bytes under this key.');
        pair(primer,'erase','Remove an existing entry. A missing key fails the block.');
        pair(primer,'skip','Leave the entry unchanged.');
        pair(primer,'reject','Stop before publishing the block.');
        primer.append(para('Leave a whole event blank to ignore it. Hints are examples. Empty conditions and checks pass. Empty values, offsets and byte counts default to zero.'));
        fs.append(primer);
      }
      for(const k of (keys?Object.keys(keyFields):fields).filter(k=>keys&&edit||Object.hasOwn(d.fields,k))){
        if(keys&&edit){
          if(k==='input_when')fs.append(sub('Inputs'));
          if(k==='output_when')fs.append(sub('Outputs'));
          if(k==='tx_check')fs.append(sub('Checks'));
          if(k==='retain'){
            fs.append(sub('Optional history'),para('Leave blank for current entries and Undo only. Return 1 to keep a previous entry or 0 to prune it. The live entry and Undo are independent.'));
          }
        }
        const val=d.fields[k]??'',title=keys?keyFields[k][0]:labels[k]||k;
        const field=node('textarea');field.rows=Math.max(1,Math.ceil(val.length/74));field.spellcheck=false;
        field.id='tf-recipe-field-'+k;field.value=val;field.readOnly=!edit;
        field.setAttribute('aria-label',title);field.placeholder=keys?keyFields[k][1]:assigning?'':current?.definition.fields[k]||'';
        field.oninput=()=>{if(keys&&field.value==='')delete draft.fields[k];else draft.fields[k]=field.value;invalidate();};
        fs.append(label(title,field));
      }
      content.append(fs);
      const help=details('Available inputs and functions');
      const replay=(assigning||!edit&&current?.reviewed)&&d.storage==='current';
      if(replay)help.append(para('Use saved events so the state can replay offline. Use script_offset only for Script start.'));
      for(const [title,vars] of variables(d)){
        const usable=replay?vars.split(', ').filter(x=>!['prior_transactions_bytes','transaction_start','has_witness','inputs_bytes','prior_inputs_bytes','prior_outputs_bytes'].includes(x)).join(', '):vars;
        pair(help,title,usable);
      }
      help.append(para('Use unsigned integers, + − * / %, comparisons, &&, || or !. Division rounds down. The first index and byte offset are zero.'));
      if(d.storage.startsWith('positions'))help.append(para(assigning?'Return the first byte of the row.':'Copies can point to any byte inside the current row.'));
      if(!replay)pair(help,'Byte reads','BYTE(offset), LE(offset, width), COMPACT_SIZE(offset)');
      pair(help,'Other functions','IF(test, yes, no), AND(a,b), OR(a,b), NOT(test), COMPACT_SIZE_LEN(n)');
      if(d.storage==='positions+keys')pair(help,'Search key',assigning?'txid':'txid or wtxid');
      if(keys)help.append(para('Both events must use the same kind of key, a whole number or an output reference. The action can read the previous value. A failed check rejects the block.'));
      if(keys||d.storage==='references'||d.storage==='current'||d.storage==='columns')pair(help,'Keys','OUTPOINT(previous_txid, previous_output) · OUTPOINT(txid, output_index)');
      help.append(para('Prior byte counts include earlier siblings in the same parent. Input bytes exclude the input count and the witness. Invalid reads and arithmetic overflow stop the result before publication.'));
      content.append(previewPanel(d),help);
      if(!edit&&current.reviewed){
        const actions=node('div',null,'ir-local-actions');
        actions.append(btn('assign','Edit Timeline definition…',editAssignment));
        content.append(actions);
      }
      if(!edit){
        content.append(identity(current));
        controls.append(btn('import','Import…',()=>file.click()),btn('export','Export JSON',download));
        if(d.storage!=='columns')controls.append(btn('blank','Start blank',()=>fork(true)),btn('copy','Make a copy',()=>fork(false),true));
        if(!catalog.warnings.length)note(d.storage==='columns'?'Arm Value and Locking Script on the Transactions row.':current.reviewed&&current.id===coin?
          'Chain State follows Spends, Value and Locking Script. Copies run independently with their own saved fields.':
          current.reviewed?'The reviewed track stays on the Timeline. Copies save their own results.':'This revision is fixed. Make another copy to change the formulas.');
      }else{
        const discard=btn('discard','Discard',()=>{if(!dirty||win.confirm('Discard the changes to this revision?'))switchTo(current);});
        const verify=btn('check','Check formulas',()=>act(async ok=>{
          const exact=JSON.stringify(d);
          const out=await call({action:assigning?'check-track':'check',definition:d});
          if(!ok()||exact!==JSON.stringify(d))return;
          checked=out;save.disabled=false;
          note(assigning?'Formulas compiled. Saving assigns this definition to the Timeline. Play checks the results against Bitcoin data.':'Formulas compiled. Save creates a separate definition. No blocks have been indexed.');
          const old=content.querySelector('.ir-checked');old?.remove();
          const review=identity(out);review.className='ir-checked';content.append(review);
        }));
        const save=btn('save',assigning?'Save to Timeline':'Save revision',()=>act(async ok=>{
          if(!checked)return;
          const fixed=checked;
          if(assigning){
            if(catalog.timeline.enabled.includes(fixed.id)&&!win.confirm('Replace the definition on this Timeline track? Gateway will refuse the change if the track is in use or already has results.'))return;
            await call({action:'save-track',definition:d,id:fixed.id,revision:fixed.revision,profile:catalog.timeline.revision});
            if(!ok())return;
            const lib=await call();
            if(!ok())return;
            adopt(lib);
            if(fixed!==checked){note('The checked version was saved. You have newer edits.',true);return;}
            switchTo(lib.programs.find(p=>p.reviewed&&p.id===fixed.id));
            note(fixed.id===coin?'Chain State is assigned. Run Spends, Value and Locking Script together from genesis.':'Saved to Timeline. Choose Arm and Play there to build this track.');
            return;
          }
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
      const content=JSON.stringify({definition,revision,contract,...(definition.storage==='columns'?{timeline:true}:{})},null,2)+'\n';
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
      const intoTimeline=incoming.timeline===true&&incoming.definition?.storage==='columns';
      const copy=await call({action:intoTimeline?'check-track':'check',definition:incoming.definition});
      if(!ok())return;
      if(copy.revision!==incoming.revision)throw Error('The saved fingerprint differs. Check the original export.');
      current=catalog.programs.find(x=>x.reviewed&&x.id===copy.id)||current;
      assigning=intoTimeline;draft=copy.definition;dirty=true;checked=null;menu();show('definition');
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
      note('Inspect the Bitcoin fields supplied to recipes.');
    }
    function runPanel(){
      const instance=round,entry=current,{definition:d,id,revision}=entry;
      const still=()=>box.open&&instance===round;
      const target={id,revision};
      const forCoins=id===coin,forKeys=id===keyed,withState=entry.stateful===true;
      const summary=node('div',null,'ir-result');
      const live=node('div',null,'ir-run-line');
      const buttons=node('div',null,'ir-local-actions');
      const plan=node('section',null,'ir-plan');
      const settings=node('div',null,'ir-local-actions');
      const selection=node('div',null,'ir-local-actions');
      const range=node('div',null,'ir-range');
      const first=input('from','First block',0,'number'),last=input('to','Last block',Math.max(0,Math.min(catalog.tip,170)),'number');
      first.disabled=withState;
      const amounts=check('values','Value',true),scripts=check('scripts','Locking script');
      const follow=check('follow','Live'),peers=check('peers','Allow Bitcoin peers for missing blocks');
      range.append(label('First block',first),label('Last block',last));
      const retention=para('');
      if(forCoins)settings.append(amounts.el,scripts.el);
      selection.append(follow.el,peers.el);
      const disclosure=details('Storage and revision');
      pair(disclosure,'Folder',entry.path);pair(disclosure,'Revision',revision);
      const cost=forKeys?'Each key holds the latest value, creation position and optional bytes. Each saved block change keeps the prior entry for every key it touches.':forCoins?'42 bytes per live key and creation position. Value adds 8 bytes. Scripts add their actual length, plus database overhead.':
        win.GatewayLocators.tracks.find(f=>f.id===id)?.detail;
      disclosure.append(para(cost));
      const confirm=node('div',null,'ir-review');
      confirm.hidden=true;
      const cancel=()=>{confirm.hidden=true;confirm.replaceChildren();};
      const options=entry.options||[];
      const review=btn('review',options.length?'Arm & review…':'Review run',()=>options.length?armOptions():act(reviewRun),true);
      function armOptions(){
        cancel();
        const items=options.map(o=>({...o,...check('option-'+o.key,o.label,d.answers[o.key])}));
        const body=node('div',null,'ir-options');
        body.append(sub('Arm options'),para('These questions are defined by this recipe. A different answer selects separate results and its own saved settings.'));
        for(const item of items)body.append(item.el);
        const go=btn('accept-options','Review run',()=>act(async valid=>{
          const answers=Object.fromEntries(items.map(o=>[o.key,o.c.checked]));
          if(items.every(o=>answers[o.key]===d.answers[o.key]))return reviewRun(valid);
          const definition={...d,answers};
          const fixed=await call({action:'check',definition});
          if(!valid())return;
          const choice=await call({action:'save',definition,id:fixed.id,revision:fixed.revision});
          if(!valid())return;
          const saved=catalog.programs.find(x=>!x.reviewed&&x.revision===choice.revision);
          if(!saved)catalog.programs.push(choice);
          const keep=[first.value,last.value,follow.c.checked,peers.c.checked,amounts.c.checked,scripts.c.checked];
          switchTo(saved||choice,'results');
          const get=k=>doc.getElementById('tf-recipe-'+k);
          get('from').value=keep[0];get('to').value=keep[1];
          for(const [i,k] of ['follow','peers','values','scripts'].entries())if(get(k))get(k).checked=keep[i+2];
          get('to').dispatchEvent(new win.Event('input',{bubbles:true}));
          note('Selected separate results. Check the recovery settings and review this selection before starting.');
        }),true);
        function update(){
          go.textContent=items.every(o=>o.c.checked===d.answers[o.key])?'Review run':'Use separate revision';
        }
        for(const item of items)item.c.onchange=update;
        const controls=node('div',null,'ir-local-actions');
        controls.append(btn('cancel-options','Cancel',cancel),go);
        confirm.replaceChildren(body,controls);confirm.hidden=false;
        items[0].c.focus();confirm.scrollIntoView({block:'nearest'});
      }
      const remove=btn('remove','Clear result…',()=>act(clearReview));remove.hidden=true;
      controls.append(remove,review);
      plan.append(sub('Index a range'),range,settings,retention,selection);
      if(!forCoins)settings.hidden=true;
      const header=node('div',null,'ir-subhead');
      header.append(line('span',forKeys?'Custom state':'Saved copy','ir-kind'),sub(d.name));
      const recovery=node('section',null,'ir-plan'),boundary=para('');
      const configure=btn('undo','Undo…',()=>{
        if(!info||!withState)return;
        cancel();undo.openRecipe(entry,info,()=>{if(still()){cancel();void refresh();}});
      });
      configure.disabled=true;
      if(withState)recovery.append(configure,boundary);
      content.append(header,summary,live,buttons);
      if(options.length){
        const applied=node('div',null,'ir-result');
        for(const o of options)pair(applied,o.label,d.answers[o.key]?'On':'Off');
        content.append(applied);
      }
      if(withState)content.append(recovery);
      content.append(plan,disclosure,confirm);
      const runop=(action,previous,track)=>act(async ok=>{
        const view=await call({action,previous,track},'/run');
        if(!ok())return;cancel();await refresh(view.field_run);
      });
      let latest,info;
      function describePolicy(){
        const lines=[];
        if(withState){
          lines.push('Starts at genesis.');
          if(forCoins&&!amounts.c.checked)lines.push('Value checks are off.');
          if(info?.undo_limit===0)lines.push('No undo. A chain reorganisation may require a full replay.');
        }
        if(follow.c.checked)lines.push('Live will continue to the header tip and follow new blocks.');
        if(peers.c.checked)lines.push('Missing data may be downloaded when networking is available.');
        retention.textContent=lines.join(' ');retention.hidden=!lines.length;
        retention.dataset.warn=withState&&(info?.undo_limit===0||forCoins&&!amounts.c.checked)?'true':'false';
      }
      plan.addEventListener('input',()=>{cancel();describePolicy();});
      const query=node('section',null,'ir-lookup');content.append(query);
      function renderState(job,state){
        latest=job;info=state;
        const playing=['indexing','following','waiting','paused'].includes(job.state);
        const t=playing?job.tracks.find(t=>t.id===id||withState&&(t.id===coin||t.id===keyed)):null;
        const active=t&&t.recipe===revision;
        const firstError=job.tracks?.find(t=>t.recipe===revision&&t.state==='error');
        const locked=forCoins&&state.state!=='empty';
        const ready=state.state==='ready';
        const covered=state.coverage?.map(a=>text(a.from)+'–'+text(a.to)).join(', ')||'No checked range';
        const detail=[state.state==='empty'?'No results yet':ready?text(state.rows)+' rows':'Results unavailable',bytes(state.bytes),covered];
        if(withState){
          const s=win.GatewayStateUndo.summary(state,true);
          configure.textContent='Undo · '+s.label+(state.undo_limit&&s.valid?' blocks':'')+'…';
          configure.disabled=!s.valid||!state.undo_review;
          boundary.textContent=s.valid?s.detail:'';boundary.hidden=!s.valid;
          if(ready&&forKeys)detail.push('Total '+state.total);
          if(ready&&forCoins&&state.amounts)detail.push(text(state.total_sats)+' sats');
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
            buttons.append(btn('stop',forKeys?'Stop this index':'Stop this copy',()=>runop('remove',job.id,id)));
          }
        }
        if(active){
          live.textContent=job.state==='paused'?'Paused · saved work stays available.':t.message||job.state;
        }else if(t)live.textContent=withState?'Another state recipe is running. Stop it before starting this one.':'Another revision uses this storage type. Stop it before running this copy.';
        else live.textContent=firstError?.message||(['recovery','unavailable'].includes(state.state)?state.message:'')||((job.state==='error'||job.state==='paused')?job.message:'');
        live.hidden=!live.textContent;live.dataset.error=String(!!firstError||job.state==='error');
        buttons.hidden=!active;
        if(locked){
          amounts.c.checked=state.amounts;scripts.c.checked=state.scripts;
        }
        for(const c of [amounts,scripts])c.c.disabled=locked||!!active;
        plan.hidden=!!active;
        remove.hidden=!!active||(state.state==='empty'&&!(withState&&state.revision));
        review.hidden=!!active;
        review.disabled=!!t||job.state==='paused'||withState&&state.state==='unavailable';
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
          if(lastResult!==state.revision||info?.state!==state.state){
            querySequence++;output.replaceChildren();
          }
          lastResult=state.revision;
          renderState(job,state);
          if(['indexing','following','waiting','paused'].includes(job.state))task=win.setTimeout(()=>refresh(),job.state==='indexing'?1000:2500);
        }catch(e){
          if(still()&&serial===sequence){querySequence++;output.replaceChildren();note(e.message,true);review.disabled=true;configure.disabled=true;query.hidden=true;}
        }
      }
      async function reviewRun(ok){
        if(withState&&!Number.isInteger(info?.undo_limit))throw Error('Refresh the saved recovery setting before starting this recipe.');
        if(!first.checkValidity()||!last.checkValidity()||first.valueAsNumber>last.valueAsNumber)throw Error('Enter a valid range of whole block heights.');
        const selection=()=>({id,recipe:revision,from:first.valueAsNumber,to:last.valueAsNumber,follow:follow.c.checked,
          allow_peers:peers.c.checked,...(forCoins?{amounts:amounts.c.checked,scripts:scripts.c.checked}:{}),
          ...(withState?{undo_limit:info.undo_limit,no_undo:info.undo_limit===0}:{})});
        const before=JSON.stringify(selection());
        const approved=await call({action:'review',...target,track:selection()});
        if(!ok()||before!==JSON.stringify(selection()))return;
        const previous=latest.id;
        const start=btn('start',forKeys?'Start index':'Start copy',()=>act(async valid=>{
          if(before!==JSON.stringify(selection()))throw Error('The range changed. Review the selection again.');
          const result=await call({action:'start',previous,tracks:[approved]},'/run');
          if(!valid())return;
          cancel();note('Run approved. The main Timeline continues independently.');
          await refresh(result.field_run);content.scrollTop=0;
        }),true);
        const c=node('div',null,'ir-local-actions');
        c.append(btn('cancel-review','Cancel',cancel),start);
        const source=approved.allow_peers?'Local data, then Bitcoin peers for missing blocks':'Local data only';
        const flags=withState?[approved.amounts?'Value':'',approved.scripts?'Locking script':'',approved.no_undo?'Undo off':'Undo · '+text(approved.undo_limit)+' blocks'].filter(Boolean).join(' · '):'';
        confirm.replaceChildren(sub(forKeys?'Review this index':'Review this copy'),line('strong',d.name+' · '+text(approved.from)+' – '+text(approved.to)+(approved.follow?' · Live':'')),
          para([source,flags].filter(Boolean).join(' · ')),para('Reuses checked blocks and saved coverage of this revision. Writes separate results without copying the archive.'),para(cost));
        for(const o of options)pair(confirm,o.label,d.answers[o.key]?'On':'Off');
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
        confirm.replaceChildren(sub('Clear the saved result?'),para('Permanently remove '+bytes(reviewed.bytes)+' from this revision'+(withState?', including its current state and any recovery data':'')+'. Rebuilding requires the original blocks. Other revisions and raw blocks stay in place.'),c);
        confirm.hidden=false;c.firstChild.focus();confirm.scrollIntoView({block:'nearest'});
      }
      const byNumber=forKeys&&entry.key_type==='number';
      const previous=input('before','Before change at block','','number');previous.min='1';previous.required=false;
      const number=input('number','Numeric key','');number.inputMode='numeric';number.maxLength=20;
      const useID=forCoins||d.storage==='references'||forKeys&&!byNumber;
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
      if(byNumber)query.append(sub('Look up a result'),label('Numeric key',number));
      else if(useID||txKey)query.append(sub('Look up a result'),hashRow);
      else query.append(sub('Look up a saved byte position'));
      if(useID)coords.replaceChildren(n);
      if(txKey)hash.oninput=()=>{coords.hidden=!!hash.value.trim();};
      const output=node('div',null,'ir-lookup-result');
      async function readKeys(valid,point){
        output.replaceChildren();
        const stamp=++querySequence;
        const result=await call({action:'lookup',...target,point});
        if(!valid()||stamp!==querySequence)return;
        if(result.state!=='ready')throw Error(result.message||'Refresh this revision before browsing its keys.');
        if(result.revision!==info.revision){
          await refresh();
          if(valid())note('This result changed. Look up the key again at the new checkpoint.');
          return;
        }
        const rows=result.entries||[];
        if(point.before!=null)output.append(para((rows.length?'Saved entry before the change at block ':'No retained change for this key at block ')+text(point.before)+'.'));
        else output.append(para((rows.length?text(rows.length)+(rows.length===1?' entry':' entries'):'No matching keys')+' at block '+text(result.height)+'.'));
        for(const row of rows){
          const item=node('div',null,'ir-result');
          pair(item,'Key',row.key);pair(item,'Value',row.value);
          pair(item,'Written',text(row.height)+' · transaction '+text(row.tx_index));
          if(row.data)pair(item,'Bytes',row.data);
          output.append(item);
        }
        if(result.next)output.append(btn('next','Next keys',()=>act(ok=>readKeys(ok,{after:result.next,revision:result.revision}))));
        note('Result from this revision only.');output.scrollIntoView({block:'nearest'});
      }
      const lookup=btn('lookup','Look up',()=>act(async valid=>{
        const byKey=useID||txKey&&hash.value.trim()!=='';
        const field=el=>{if(!el.checkValidity())throw Error('Enter a non-negative whole number.');return el.valueAsNumber;};
        if(forKeys){
          const point=byNumber?{number:number.value.trim()}:{txid:hash.value.trim().toLowerCase(),vout:field(child)};
          if(previous.value!=='')point.before=field(previous);
          return readKeys(valid,point);
        }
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
      if(!byNumber)query.append(coords);
      if(forKeys&&d.fields.retain)query.append(label('Before change at block · blank for current',previous),para('Historical lookup requires a retained change at that exact block. Show keys lists current entries.'));
      const queryButtons=node('div',null,'ir-local-actions');queryButtons.append(lookup);
      if(forKeys)queryButtons.append(btn('browse','Show keys',()=>act(ok=>readKeys(ok,{}))));
      query.append(queryButtons,output);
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
        adopt(lib);
        const entry=lib.programs.find(x=>x.id===id&&x.reviewed)||
          lib.programs.find(x=>(x.reviewed?x.id:x.revision)===selectedId)||lib.programs[0];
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
