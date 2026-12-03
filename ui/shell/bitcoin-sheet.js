'use strict';
window.GatewayBitcoinSheet=(()=>{
  const columns={
    blocks:['height','block_hash'],
    transactions:['tx_index','txid','input_count','output_count','length','has_witness','version','locktime','weight','wtxid','offset','stripped_size','coinbase'],
    inputs:['input_index','prev_txid','prev_vout','sequence','script_sig','item_count','length','script_length','offset','script_offset'],
    outputs:['output_index','value_sats','script_pubkey','script_length','length','offset','script_offset'],
    witnesses:['item_index','data','data_length','script_candidate','item_count','offset','length','data_offset']
  };
  const names={
    height:'Height',block_hash:'Block hash',tx_index:'Transaction',txid:'Transaction ID',wtxid:'Witness txid',
    input_index:'Input',output_index:'Output',item_index:'Witness item',input_count:'Inputs',output_count:'Outputs',
    length:'Bytes',has_witness:'Witness',prev_txid:'Previous txid',prev_vout:'Previous output',item_count:'Witness items',
    value_sats:'Value (sats)',script_pubkey:'Locking script',script_sig:'Input script',script_length:'Script bytes',
    data_length:'Data bytes',data:'Witness data',locktime:'Lock time',stripped_size:'Stripped bytes',script_candidate:'Script candidate'
  };
  const titles={blocks:'Blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',witnesses:'Witness items'};
  const textFields=new Set(['block_hash','txid','wtxid','prev_txid','script_pubkey','script_sig','data','has_witness','coinbase','script_candidate']);
  const display=k=>names[k]||k[0].toUpperCase()+k.slice(1).replaceAll('_',' ');
  const number=n=>n.toLocaleString('en-US');
  const pageSize=30;

  function mount({parent,kind,coords={},request,signal,initialHeight,expand,describe,keep}){
    const doc=parent.ownerDocument;
    function el(tag,text,cls){
      const n=doc.createElement(tag);
      if(text!==undefined)n.textContent=text;
      if(cls)n.className=cls;
      return n;
    }
    const name=titles[kind],keys=columns[kind],primary=keys[0],blocks=kind==='blocks';
    const title=blocks?'Block height':display(primary);
    const sheet=el('section',undefined,'btc-sheet');
    const form=el('form',undefined,'sheet-tools');
    form.append(el('strong',name));
    function input(label,placeholder,numeric=true){
      const n=el('input');
      n.type=numeric?'number':'search';
      n.placeholder=placeholder;n.setAttribute('aria-label',label);
      if(numeric)n.step='1';
      return n;
    }
    function button(text,label,action){
      const b=el('button',text);b.type='button';b.setAttribute('aria-label',label);b.onclick=action;return b;
    }
    const from=input(title+' from','From'),to=input(title+' to','To');
    from.min=to.min='0';
    if(initialHeight!==undefined)from.value=String(initialHeight);
    form.append(from,el('span','–'),to);
    const field=el('select');field.setAttribute('aria-label','Filter '+name+' by');
    field.append(new Option('Filter column',''));
    for(const k of keys.slice(1))field.append(new Option(display(k),k));
    const text=input(name+' contains','Contains',false),low=input(name+' minimum','Min'),high=input(name+' maximum','Max');
    text.maxLength=blocks?64:256;
    function filterType(){
      const isText=textFields.has(field.value);
      low.hidden=high.hidden=!field.value||isText;text.hidden=!isText;
      for(const n of [text,low,high])n.disabled=n.hidden;
    }
    field.onchange=filterType;
    filterType();
    if(blocks){field.value='block_hash';field.hidden=true;filterType();text.placeholder='Filter block hash';}
    const apply=el('button','Apply');apply.type='submit';apply.setAttribute('aria-label','Apply '+name);
    const reset=button('Reset','Reset '+name,()=>{
      for(const n of [from,to,low,high,text])n.value='';
      field.value=blocks?'block_hash':'';filterType();
      sort=primary;order='asc';submit();
    });
    form.append(field,text,low,high,apply,reset);
    const pager=el('div',undefined,'sheet-pager');
    const status=el('span','','sheet-page-status');status.setAttribute('role','status');
    const prev=button('‹','Previous '+name,()=>load(Math.max(0,offset-pageSize)));
    const next=button('›','Next '+name,()=>load(offset+pageSize));
    pager.append(status,prev,next);
    const wrap=el('div',undefined,'sheet-scroll');
    const table=el('table',undefined,'sheet-grid');table.setAttribute('aria-label',name);
    const header=table.createTHead().insertRow(),body=table.createTBody();
    const toolbar=el('div',undefined,'sheet-toolbar');
    toolbar.append(form,pager);
    wrap.append(table);sheet.append(toolbar,wrap);parent.append(sheet);
    let sort=primary,order='asc',offset=0,query={},serial=0,flight,autofocus=initialHeight;
    const opened=new Map();
    const headers=keys.map(k=>{
      const th=el('th');th.scope='col';
      const b=button(display(k),'Sort '+name+' by '+display(k),()=>{
        order=sort===k&&order==='asc'?'desc':'asc';sort=k;load(0);
      });
      th.append(b);header.append(th);return th;
    });
    function submit(){
      const args={};
      for(const [key,n] of [['from',from],['to',to],['min',low],['max',high],['q',text]]){
        if(!n.disabled&&n.value.trim()!=='')args[key]=n.value.trim();
      }
      if(Number(args.from)>Number(args.to)||Number(args.min)>Number(args.max)){
        status.textContent='The start of a range must come before or equal its end.';return;
      }
      if(!blocks&&field.value&&(args.min!==undefined||args.max!==undefined||args.q!==undefined))args.field=field.value;
      query=args;load(0);
    }
    form.onsubmit=e=>{e.preventDefault();submit();};
    function render(rows){
      const fragment=doc.createDocumentFragment();
      const visible=new Set();
      for(const data of rows){
        const pos=data[primary],identity=blocks?data.block_hash:pos;
        visible.add(identity);
        const line=el('tr');line.dataset.position=pos;
        const detail=el('tr',undefined,'sheet-extra'),cell=el('td'),inner=el('div',undefined,'sheet-inside');
        cell.colSpan=keys.length;cell.append(inner);detail.append(cell);
        const drafts=el('div',undefined,'table-field-drafts');
        inner.append(drafts);
        const toggle=button(number(pos),describe(data),()=>{
          if(opened.has(identity)){
            opened.get(identity).remove();opened.delete(identity);
          }else{
            const panel=el('div',undefined,'sheet-expanded');
            opened.set(identity,panel);inner.append(panel);
            expand(panel,data);
          }
          toggle.setAttribute('aria-expanded',String(opened.has(identity)));
        });
        toggle.className='index-browser-disclosure';
        toggle.setAttribute('aria-expanded',String(opened.has(identity)));
        for(const k of keys){
          const td=line.insertCell();
          const val=data[k];
          const content=el('div',undefined,'sheet-value');
          if(keep&&val!==undefined)keep(content,data,k,drafts);
          if(k===primary)content.append(toggle);
          else{
            const label=el('span',typeof val==='number'?number(val):String(val??'—'));
            if(typeof val==='string'){
              label.className='sheet-hex';
              if(val.length>20){
                label.title=val;
                const show=button('…','Show full '+display(k)+' for '+describe(data),()=>{
                  label.classList.toggle('show-full');
                  show.textContent=label.classList.contains('show-full')?'−':'…';
                });
                content.append(label,show);
              }else content.append(label);
            }else content.append(label);
          }
          td.append(content);
        }
        if(opened.has(identity))inner.append(opened.get(identity));
        fragment.append(line,detail);
        if(autofocus===pos&&!opened.has(identity))toggle.click();
      }
      autofocus=undefined;
      for(const key of opened.keys())if(!visible.has(key))opened.delete(key);
      body.replaceChildren(fragment);
    }
    async function load(start){
      const ticket=++serial,begin=performance.now();
      flight?.abort();flight=new AbortController();
      const local=flight;
      const abort=()=>local.abort();
      signal.addEventListener('abort',abort,{once:true});
      prev.disabled=next.disabled=true;
      status.textContent='Loading…';
      const params=new URLSearchParams({...coords,...query,offset:start,limit:pageSize,sort,order});
      if(!blocks)params.set('view',kind);
      try{
        const data=await request((blocks?'/api/v1/table/blocks?':'/api/v1/table/block?')+params,undefined,local.signal);
        if(signal.aborted||ticket!==serial)return;
        if(!blocks&&(data.block_hash!==coords.block_hash||data.state!=='ready'))throw Error('Reopen the block to load its bytes.');
        if(!Array.isArray(data.rows)||!Number.isSafeInteger(data.total))throw Error('Invalid Table response.');
        offset=start;render(data.rows);
        headers.forEach((th,i)=>{
          if(keys[i]===sort)th.setAttribute('aria-sort',order==='asc'?'ascending':'descending');
          else th.removeAttribute('aria-sort');
        });
        const total=data.total,shown=data.rows.length;
        let summary=shown?number(start+1)+'–'+number(start+shown)+' of '+number(total):'No matches';
        if(!total&&kind==='witnesses'&&!data.unfiltered_total&&!Object.keys(query).length)summary='Checked input · zero witness items.';
        const time=el('span');
        status.replaceChildren(el('span',summary),time);
        requestAnimationFrame(()=>{time.textContent=' · '+Math.round(performance.now()-begin)+' ms';});
        prev.disabled=start===0;next.disabled=start+shown>=total;wrap.hidden=!shown;
      }catch(err){
        if(local.signal.aborted||ticket!==serial)return;
        status.textContent=err.message;wrap.hidden=true;
      }finally{signal.removeEventListener('abort',abort);}
    }
    submit();
  }
  return {mount};
})();
