'use strict';
// Lookup is read-only. Only a reviewed Timeline job creates or extends a
// track. A saved position can be useful even while its block is offline.
(function(host){
  const tracks=Object.freeze([
    ['transactions','Transaction Locators','3 bytes per position and 34–38 per searchable transaction ID, plus file metadata.'],
    ['inputs','Input Locators','3 bytes per input and 0–3 per internal transaction boundary, plus file metadata. Witness stacks stay in the block.'],
    ['outputs','Output Locators','3 bytes per output and 0–3 per internal transaction boundary, plus file metadata. Each output starts with its amount.'],
    ['spenders','Spends','Links each spent output to its spending input. The output directory reuses permanent Transaction and Output Locators when available.']
  ].map(([key,name,detail])=>Object.freeze({id:'locators.'+key,name,detail,sourceKey:'locator',scope:'blocks',
    group:'sources',locator:true,fields:Object.freeze(['header','locators.'+key])})));
  const fmt=n=>Number(n).toLocaleString('en-US');
  function size(bytes){
    const units=['B','KiB','MiB','GiB','TiB'];
    let n=0;
    while(bytes>=1024&&n<units.length-1){bytes/=1024;n++;}
    return bytes.toLocaleString('en-US',{maximumFractionDigits:n?2:0})+' '+units[n];
  }
  function describe(track){
    if(!track||track.state==='empty')return 'No positions saved. Arm this track and choose Play to build it.';
    if(track.state!=='ready')return track.message||'Check the saved range.';
    const pieces=[fmt(track.rows)+(track.rows===1?' record':' records'),size(track.bytes)+' total'];
    if(track.offset_bytes)pieces.push(size(track.offset_bytes)+' of positions');
    if(track.search_bytes)pieces.push(size(track.search_bytes)+' for search');
    return pieces.join(' · ');
  }
  const labels={transaction:'Transaction position',txid:'Transaction ID',input:'Input',output:'Output',amount:'Output amount',spender:'Spending input',row:'Saved output row'};
  const methodFor={'locators.transactions':'transaction','locators.inputs':'input','locators.outputs':'output','locators.spenders':'spender'};
  // Coverage and run progress answer different questions. The denominator for
  // saved positions is the checked header range, even when blocks are pruned.
  function overview(field,state,end,healthy){
    const inventory=state?.locatorInfo;
    const label='Saved positions',span=inventory?.coverage||[];
    const waiting=detail=>({coverage:{known:false,label,state:'unknown',statusLabel:detail,detail:field.detail}});
    if(!healthy||!inventory)return waiting('Waiting for current index status');
    if(inventory.state==='unavailable')return waiting(inventory.message||'Review this range');
    if(!Number.isSafeInteger(end)||end<0)return waiting('Waiting for checked headers');
    let completed=0,last=-1;
    for(const r of span){
      if(!Number.isSafeInteger(r.from)||!Number.isSafeInteger(r.to)||r.from<=last||r.to<r.from||r.to>end)return waiting('Refreshing saved ranges');
      completed+=r.to-r.from+1;last=r.to;
    }
    const total=end+1,coverage={known:true,label,completed,total,from:0,to:end,percent:100*completed/total,
      state:inventory.state,statusLabel:inventory.state==='empty'?'Optional · No saved positions':describe(inventory),
      detail:field.detail+' Coverage counts indexed blocks, including those without a local body.'};
    let run=null;
    if((state.busy||state.following)&&state.total>0&&state.completed<=state.total&&state.completed>=0){
      run={known:true,label:'Selected range',completed:state.completed,total:state.total,from:state.from,to:state.to,
        percent:100*state.completed/state.total,state:state.state,statusLabel:state.following?'Following new blocks':'Building lookup',
        detail:state.message||'Only the selected window is counted here.'};
    }
    return {coverage,run};
  }
  function create({doc,jobs,node,button}){
    const win=doc.defaultView;
    const box=node('dialog',null,'tf-live-editor tf-locator');
    box.id='tf-locator-dialog';
    const heading=node('h2','Bitcoin lookup');heading.id='tf-locator-title';box.setAttribute('aria-labelledby',heading.id);
    const intro=node('p'),usage=node('p'),ranges=node('p',null,'tf-locator-coverage');
    const form=node('form'),method=node('select'),fields=node('div',null,'tf-locator-fields');
    method.id='tf-locator-kind';method.setAttribute('aria-label','Find by');
    for(const [k,label] of Object.entries(labels)){
      const option=node('option',label);option.value=k;method.append(option);
    }
    const entry=(text,key,hex=false)=>{
      const label=node('label',text),field=node('input');field.id='tf-locator-'+key;
      field.type=hex?'text':'number';field.autocomplete='off';field.required=true;
      if(hex){field.maxLength=64;field.pattern='[a-fA-F0-9]{64}';field.placeholder='64 hexadecimal digits';field.spellcheck=false;}
      else{field.min=0;field.max=key==='height'?2147483647:key==='vout'?4294967295:key==='child'?444443:99999;field.step=1;field.value='0';}
      label.append(field);fields.append(label);return field;
    };
    const txid=entry('Transaction ID','txid',true),height=entry('Block height','height'),tx=entry('Transaction','tx'),
      child=entry('Output','child'),vout=entry('Previous output','vout');
    const hint=node('p','Positions start at zero. Searches use only the selected profile.','tf-locator-hint');
    const message=node('p'),result=node('div',null,'tf-locator-result'),actions=node('div',null,'tf-move-actions');
    message.setAttribute('role','status');
    const close=button('locator-close','Close',()=>box.close()),run=button('locator-go','Look up');
    run.type='submit';close.type='button';actions.append(close,run);
    form.append(method,fields,hint,actions);
    const rules=node('details',null,'tf-output-rules'),body=node('div');
    rules.append(node('summary','How these fields are calculated'),body);rules.hidden=true;
    box.append(heading,intro,usage,ranges,form,message,result,rules);doc.body.append(box);
    rules.ontoggle=async()=>{
      if(!rules.open||rules.hidden)return;
      const reveal=()=>{if(rules.open&&box.open&&!rules.hidden)box.scrollTop+=rules.getBoundingClientRect().top-box.getBoundingClientRect().top-12;};
      if(rules.dataset.loaded){reveal();return;}
      body.textContent='Opening formulas…';
      try{
        const res=await win.fetch('/api/v1/table/index-recipes',{cache:'no-store',credentials:'same-origin',signal:AbortSignal.timeout(10000)});
        if(!res.ok)throw Error();
        const book=await res.json(),program=id=>book.programs.find(p=>p.reviewed&&p.id===id);
        const sections=[['Output position',program('locators.outputs')],['Value and Locking Script',book.output_columns],['Spends',program('locators.spenders')]];
        body.replaceChildren();
        for(const [title,entry] of sections){
          if(!entry?.revision)continue;
          const {functions=[],fields}=entry.definition;
          body.append(node('strong',title),node('pre',[...(functions||[]),'',...Object.entries(fields).map(([key,expr])=>key+' = '+expr)].join('\n')));
        }
        if(!body.children.length)body.append(node('p','Define a Timeline track in Index recipes first.'));
        rules.dataset.loaded='true';reveal();
      }catch(e){body.textContent='Could not open the saved formulas. Close this section and try again.';}
    };
    let controller,sourceHash='',initial;
    const current=()=>tracks.find(t=>methodFor[t.id]===method.value)||(method.value==='txid'?tracks[0]:tracks[2]);
    const toggle=(el,shown)=>{el.disabled=!shown;el.parentNode.hidden=!shown;};
    function clear(){
      controller?.abort();controller=null;run.disabled=false;message.textContent='';message.dataset.error='false';result.replaceChildren();
    }
    function setup(reset){
      clear();
      const k=method.value,f=current(),inventory=jobs.state(f.id).locatorInfo;
      const byID=k==='txid'||k==='spender';
      toggle(txid,byID);toggle(height,!byID);toggle(tx,!byID);
      toggle(child,['input','output','amount','row'].includes(k));toggle(vout,k==='spender');
      child.parentNode.firstChild.nodeValue=k==='input'?'Input':'Output';
      heading.textContent=f.name;intro.textContent=f.detail;usage.textContent=describe(inventory);
      const spans=inventory?.coverage||[];
      rules.hidden=k!=='row';rules.open=false;
      usage.hidden=ranges.hidden=k==='row';
      ranges.textContent=spans.length?'Blocks '+spans.slice(0,8).map(r=>r.from===r.to?fmt(r.from):fmt(r.from)+'–'+fmt(r.to)).join(', ')+(spans.length>8?' and '+(spans.length-8)+' more ranges':''):'';
      if(reset){
        sourceHash='';height.value=String(spans[0]?.from??0);tx.value='0';child.value='0';
      }
      if(k==='row'){
        heading.textContent='Transaction outputs';
        intro.textContent='Read Value, Locking Script and Spends at one saved position.';
      }
      hint.textContent=k==='row'?'Positions start at zero. This reads saved indexes only.':
        k==='spender'?'A missing match leaves spend status unknown.':
        byID?'Only saved transaction IDs are searched.':'Positions start at zero. Lookup reads local data first.';
    }
    function request(){
      const k=method.value,id=current().id;
      if(k==='row')return {height:height.valueAsNumber,tx_index:tx.valueAsNumber,vout:child.valueAsNumber,...(sourceHash?{block_hash:sourceHash}:{})};
      if(k==='txid'||k==='spender')return {id,txid:txid.value.trim().toLowerCase(),...(k==='spender'?{vout:vout.valueAsNumber}:{})};
      return {id,height:height.valueAsNumber,tx_index:tx.valueAsNumber,...(sourceHash?{block_hash:sourceHash}:{}),
        ...(k==='transaction'?{}:{child_index:child.valueAsNumber}),...(k==='amount'?{amount_only:true}:{})};
    }
    function add(label,value,mono=false){
      const row=node('div',null,'tf-locator-pair');
      row.append(node('span',label),node(mono?'code':'strong',String(value)));result.append(row);
    }
    function action(name,doIt){
      const el=button(null,name,()=>Promise.resolve().then(doIt).catch(problem));el.type='button';result.append(el);
    }
    function available(field,at){
      const info=jobs.state(field.id)?.locatorInfo;
      // A live run can have published another block since the last poll.
      // Keep the action available while its inventory is being refreshed.
      if(!info||jobs.state(field.id)?.busy)return true;
      return info.state==='ready'&&(at==null||info.coverage?.some(s=>at>=s.from&&at<=s.to));
    }
    function need(field,at,label){
      const text=field.name+(at==null?'':' at block '+fmt(at));
      result.append(node('p',label+' requires '+text+'.','tf-locator-hint'));
    }
    function positionAction(label,kind,row,childIndex=0){
      const field=tracks.find(t=>methodFor[t.id]===kind);
      if(available(field,row.height))action(label,()=>jump(kind,row,childIndex));
      else need(field,row.height,label);
    }
    function jump(kind,row,childIndex=0){
      method.value=kind;setup(false);
      height.value=String(row.height);tx.value=String(row.tx_index);child.value=String(childIndex);sourceHash=row.block_hash;
      void lookup(request());
    }
    function show(data,q){
      if(!q.id){
        sourceHash=data.block_hash;
        message.textContent='Block '+fmt(data.height)+' · transaction '+fmt(data.tx_index)+' · output '+fmt(data.vout);
        const label={spent:'Spent',unspent:'Unspent',unknown:'Unknown',excluded:'Excluded',replaced:'Replaced'}[data.state]||'Unknown';
        const m=data.spend;
        add('Value',data.value_sats==null?(data.pruned&1?'Pruned':'Not saved'):fmt(data.value_sats)+' sats');
        add('Locking Script',data.script_pubkey==null?(data.pruned&2?'Pruned':'Not saved'):data.script_pubkey||'(empty)',data.script_pubkey!=null);
        add('Spends',m?'Block '+fmt(m.height)+' · TX '+fmt(m.tx_index)+' · input '+fmt(m.input_index):label);
        if(data.detail)result.append(node('p',data.detail,'tf-locator-hint'));
        if(data.spends_through!=null)add('Spends checked','Through block '+fmt(data.spends_through));
        add('Output in block',fmt(data.row)+(data.offset==null?'':' · byte '+fmt(data.offset)));
        if(data.txid)add('Transaction ID',data.txid,true);
        add('Block hash',data.block_hash,true);
        if(m&&available(tracks[1],m.height))positionAction('Read spending input','input',m,m.input_index);
        if(data.offset!=null)positionAction('Read raw output','output',data,data.vout);
        return;
      }
      message.textContent=data.message;
      if(data.matches){
        for(const match of data.matches){
          const input=match.input_index!=null;
          const label='Block '+fmt(match.height)+' · TX '+fmt(match.tx_index)+(input?' · input '+fmt(match.input_index):'');
          add('Saved match',label);
          add('Block hash',match.block_hash,true);
          if(match.offset!=null)add('Byte position',fmt(match.offset));
          if(input)positionAction('Read spending input','input',match,match.input_index);
          positionAction('Read transaction','transaction',match);
          if(initial?.vout!=null&&!input){
            const out=initial.vout;
            positionAction('Read previous output '+out,'output',match,out);
          }
        }
        return;
      }
      sourceHash=data.block_hash;
      add('Block hash',data.block_hash,true);add('Position in block',fmt(data.offset)+' bytes');
      if(data.id==='locators.outputs'||q.id==='locators.outputs')action('View saved output row',()=>jump('row',data,q.child_index));
      if(data.source==='location_only'){
        action('Fetch block and verify',()=>lookup({...q,block_hash:data.block_hash,fetch:true,verify:true}));return;
      }
      const sources={'gateway-readonly':'Earlier Gateway blocks (read-only)','gateway-raw-segment-v3':'Gateway raw blocks','gateway-retained-source':'Retained block',
        'table-segment-fields':'Saved Table fields','bitcoin-peer':'Bitcoin peer','temporary':'Temporary block',
        'bitcoin-core':'Bitcoin Core','gateway-archive':'Gateway archive'};
      add('Read from',sources[data.source]||data.source.replaceAll('-',' '));
      if(data.value_sats!=null)add('Amount',fmt(data.value_sats)+' sats');
      if(data.output)add('Locking script',data.output.script_pub_key||'(empty)',true);
      if(data.transaction){
        const item=data.transaction;
        add('Transaction ID',item.txid,true);add('Version',item.version);
        add('Inputs',fmt(item.input_count));add('Outputs',fmt(item.output_count));add('Locktime',item.lock_time);
        positionAction('Read input 0','input',data);positionAction('Read output 0','output',data);
      }
      if(data.input){
        const item=data.input;
        if(item.coinbase)add('Source','Coinbase');
        else{
          add('Previous TXID',item.prev_txid,true);add('Previous output',item.prev_vout);
          if(!available(tracks[0]))need(tracks[0],null,'Finding the previous transaction');
          else action('Find previous transaction',()=>{
            initial={vout:item.prev_vout};method.value='txid';setup(false);txid.value=item.prev_txid;void lookup(request());
          });
        }
        add('Input script',item.script_sig||'(empty)',true);add('Sequence',item.sequence);
      }
      if(data.verification==='position_checked')
        action('Verify full block',()=>lookup({...q,block_hash:data.block_hash,verify:true}));
      if(data.output||data.value_sats!=null){
        const canIdentify=available(tracks[0],data.height);
        const identify=async()=>{
          const id=await query({id:tracks[0].id,height:data.height,tx_index:data.tx_index,block_hash:data.block_hash});
          if(!id)return;
          if(!id.transaction)throw Error('The funding transaction needs its Transaction Locators and block bytes. You can also enter its ID directly.');
          return id.transaction.txid;
        };
        if(canIdentify&&win.GatewayCoins)action('Check UTXO',async()=>{
          const txid=await identify();
          if(!txid||!box.open)return;
          // Restore the source result before opening the second dialog.
          show(data,q);
          doc.dispatchEvent(new win.CustomEvent('gateway:utxo-lookup',{detail:{
            txid,vout:data.child_index,height:data.height,tx_index:data.tx_index,block_hash:data.block_hash}}));
        });
        if(!available(tracks[3])){need(tracks[3],null,'Finding the spending input');return;}
        if(!canIdentify){
          result.append(node('p','To trace this output here, add Transaction Locators for this block. You can also search by transaction ID and output number in Spends.','tf-locator-hint'));
          return;
        }
        action('Find spending input',async()=>{
          const id=await identify();
          if(!id)return;
          method.value='spender';setup(false);txid.value=id;vout.value=String(data.child_index);
          await lookup(request());
        });
      }
    }
    async function query(q){
      clear();
      const active=controller=new AbortController();
      message.textContent=q.fetch?'Requesting and checking this block…':'Checking saved positions…';run.disabled=true;
      try{
        const res=await win.fetch(q.id?'/api/v1/table/locators':'/api/v1/table/output-row',{method:'POST',cache:'no-store',credentials:'same-origin',
          headers:{'Content-Type':'application/json'},body:JSON.stringify(q),signal:AbortSignal.any([active.signal,AbortSignal.timeout(95000)])});
        const data=await res.json();
        if(!res.ok)throw Error(data.error||'The requested position is unavailable.');
        if(active===controller)return data;
      }finally{if(active===controller)run.disabled=false;}
    }
    function problem(e){if(e.name==='AbortError')return;message.textContent=e.message;message.dataset.error='true';}
    async function lookup(q){
      try{const data=await query(q);if(data)show(data,q);}catch(e){problem(e);}
    }
    form.onsubmit=e=>{e.preventDefault();initial=null;void lookup(request());};
    method.onchange=()=>{initial=null;setup(true);};
    fields.oninput=()=>{initial=null;sourceHash='';clear();};
    box.onclose=clear;
    return {openOutput(){
      initial=null;method.value='row';setup(true);box.showModal();height.focus();height.select();
    },open(field){
      initial=null;method.value=methodFor[field.id];setup(true);box.showModal();method.focus();
    }};
  }
  host.GatewayLocators={tracks,create,describe,overview};
})(typeof window==='undefined'?globalThis:window);
