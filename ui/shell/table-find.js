'use strict';
// Find in one verified long run. An incomplete scan never establishes absence.
(function(host){
  const id=x=>typeof x==='string'&&/^[0-9a-f]{64}$/.test(x);
  const number=x=>Number.isSafeInteger(x)&&x>=0&&x<=4294967295;
  const fmt=x=>x.toLocaleString('en-US');
  const check=(ok,msg)=>{if(!ok)throw Error(msg);};
  const same=(a,b)=>a.id===b.id&&a.revision===b.revision&&a.from===b.from&&a.to===b.to&&
    a.state==='ready'&&b.state==='ready'&&Array.isArray(b.fields)&&b.fields.join()===a.fields.join();
  function parse(text){
    const s=text.trim();
    const spending=/^(0|[1-9]\d{0,9})\.(0|[1-9]\d{0,9})\.(0|[1-9]\d{0,9})$/.exec(s);
    if(spending&&spending.slice(1).every(x=>number(+x)))
      return {input_height:+spending[1],tx_index:+spending[2],input_index:+spending[3]};
    const hash=/^([0-9a-f]{64})(?::(0|[1-9]\d{0,9}))?$/i.exec(s);
    check(hash&&(hash[2]===undefined||number(+hash[2])),
      'Enter a transaction ID, a transaction ID followed by :output, or a spending input as block.transaction.input.');
    return {txid:hash[1].toLowerCase(),...(hash[2]===undefined?{}:{vout:+hash[2]})};
  }

  function describe(source,output,rows,spends,matches){
    const range=fmt(source.from)+'–'+fmt(source.to);
    if(!output)return {state:rows.length>1?'ambiguous':rows.length?'found':'empty',
      message:!rows.length?'No transaction found in blocks '+range+'.':
        rows.length>1?'Multiple transactions share this ID. Inspect each position.':'Transaction found in blocks '+range+'.'};
    const funding=rows[0],spent=spends[0];
    if(matches>1||spends.length>1||funding&&spent&&(spent.height<funding.height||
      spent.height===funding.height&&spent.tx_index<=funding.tx_index))
      return {state:'ambiguous',message:'Multiple or conflicting positions. Inspect each occurrence before assigning a spend.'};
    if(spent)return {state:'spent',message:'Spent in block '+fmt(spent.height)+'. '+
      (funding?'Funded in block '+fmt(funding.height)+'.':'The funding output is outside the saved data.')};
    if(!funding)return {state:'unknown',message:'Unknown. The funding output is absent from the saved data.'};
    if(!source.fields.includes('inputs'))return {state:'unknown',message:'Unknown. This range does not include spending inputs.'};
    if(funding.spendable!==true)return {state:'unknown',message:'This output is excluded from the spendable set.'};
    return {state:'unspent',message:'Unspent through block '+fmt(source.to)+'. Funded in block '+fmt(funding.height)+'.'};
  }
  async function search(source,text,read,signal,progress=()=>{}){
    check(source?.state==='ready'&&id(source.id)&&id(source.revision)&&number(source.from)&&number(source.to)&&
      source.to>=source.from&&number(source.segments)&&source.segments>0&&source.verified_through===source.to&&
      Array.isArray(source.fields)&&source.fields.includes('transactions'),'Select a verified run with transactions.');
    const params=parse(text),reverse=params.input_height!==undefined;
    if(reverse){
      check(source.fields.includes('inputs'),'Include inputs to find a spending position.');
      check(params.input_height>=source.from&&params.input_height<=source.to,'The spending input is outside this run.');
    }
    let cursor=0,matches=0,expected=source.from,txid=params.txid,vout=params.vout,origin;
    const rows=[],spends=[],validRow=(r,a,b)=>r&&number(r.height)&&a<=r.height&&r.height<=b&&
      number(r.tx_index)&&id(r.txid)&&id(r.block_hash);
    for(;;){
      signal.throwIfAborted();
      // Resolve a reverse reference once. The subsequent page requests are
      // for its exact outpoint. We check the original input again at the end.
      const lookup=reverse&&origin?{txid,vout}:params;
      const page=await read({id:source.id,revision:source.revision,scope:'find',...lookup,cursor},signal);
      signal.throwIfAborted();
      check(page&&same(source,page)&&page.page_from===expected&&number(page.through)&&
        page.through>=expected&&page.through<=source.to&&Array.isArray(page.rows)&&Array.isArray(page.spends),
        'The selected range changed or has a gap. Recheck the long run.');
      check(number(page.txid_matches)&&page.txid_matches>=page.rows.length&&
        (vout!==undefined||reverse||page.rows.length===page.txid_matches),'Incomplete transaction occurrence count.');
      matches+=page.txid_matches;
      if(reverse&&cursor===0){
        origin=page.input;
        check(validRow(origin,params.input_height,params.input_height)&&origin.tx_index===params.tx_index&&
          origin.input_index===params.input_index&&!origin.coinbase&&id(origin.prev_txid)&&number(origin.prev_vout),
          'This input has no saved funding reference.');
        txid=origin.prev_txid;vout=origin.prev_vout;
      }
      // No partial status if the lookup is too ambiguous to render safely.
      check(rows.length+spends.length+page.rows.length+page.spends.length<=1024,
        'Too many matches to inspect together. Choose a shorter range.');
      for(const row of page.rows){
        check(validRow(row,expected,page.through)&&row.txid===txid&&
          (vout===undefined||row.output_index===vout&&source.fields.includes('outputs')),
          'A saved row does not match this lookup.');
        rows.push(row);
      }
      for(const spend of page.spends){
        check(vout!==undefined&&validRow(spend,expected,page.through)&&!spend.coinbase&&number(spend.input_index)&&
          source.fields.includes('inputs')&&spend.prev_txid===txid&&spend.prev_vout===vout,
          'A spending reference does not match this output.');
        spends.push(spend);
      }
      progress(page.through);
      if(page.next_cursor==null){
        check(page.through===source.to,'The lookup stopped before the final block.');
        break;
      }
      check(page.through<source.to&&number(page.next_cursor)&&page.next_cursor>cursor&&page.next_cursor<source.segments,
        'Invalid continuation in the saved range.');
      cursor=page.next_cursor;
      expected=page.through+1;
    }
    if(reverse)check(spends.some(s=>s.height===origin.height&&s.block_hash===origin.block_hash&&s.tx_index===origin.tx_index&&
      s.input_index===origin.input_index&&s.txid===origin.txid),'The original input could not be confirmed. Recheck this run.');
    const output=vout!==undefined;
    return {...describe(source,output,rows,spends,matches),rows:[...rows.map(r=>({role:output?'Output':'Transaction',...r})),
      ...spends.map(r=>({role:'Spend',...r}))]};
  }

  function mount({doc,node,id,button,page,panel,selected,render,after}){
    const box=id(node('section',null,'tf-source-results tf-long-find'),'segment-find');
    const form=node('form',null,'tf-source-search');
    const query=id(node('input'),'segment-query','Transaction ID, outpoint or spending input');
    query.type='search';query.placeholder='TXID, TXID:output or block.tx.input';
    query.autocomplete='off';query.spellcheck=false;query.maxLength=75;
    const submit=button('segment-search','Find',()=>start(query.value));
    const cancel=button('segment-cancel','Cancel',()=>clear('Search cancelled.'));
    cancel.hidden=true;
    const status=id(node('p',null,'tf-description'),'segment-matches');
    status.setAttribute('role','status');
    const viewport=node('div',null,'tf-source-scroll');
    viewport.tabIndex=0;viewport.setAttribute('aria-label','Matching saved positions');
    const grid=id(node('table',null,'tf-source-grid'),'segment-grid');
    viewport.append(grid);form.append(query,submit,cancel);
    box.append(form,status,viewport);after.after(box);
    let pending=null,revision='';
    function clear(text=''){
      pending?.abort();pending=null;submit.hidden=false;cancel.hidden=true;
      delete status.dataset.state;status.textContent=text;grid.replaceChildren();
    }
    function update(){
      const row=selected();
      const key=!panel.open||page.hidden||page.dataset.running==='true'||page.dataset.state!=='ready'||
        row?.state!=='ready'||!row.fields.includes('transactions')?'':row.id+row.revision;
      box.hidden=!key;
      if(key!==revision){clear();revision=key;}
    }
    const read=async(params,signal)=>{
      const response=await doc.defaultView.fetch('/api/v1/table/segments?'+new URLSearchParams(params),{
        signal:AbortSignal.any([signal,AbortSignal.timeout(95000)]),cache:'no-store',credentials:'same-origin'});
      const data=await response.json();
      check(response.ok,data?.error||'Could not finish the saved range lookup.');
      return data;
    };
    async function start(text){
      update();
      if(!revision)return;
      clear('Searching the saved range…');query.value=text;
      const source=selected(),ctrl=pending=new AbortController();
      const current=()=>!ctrl.signal.aborted&&panel.open&&!page.hidden&&selected()&&same(source,selected());
      submit.hidden=true;cancel.hidden=false;
      try{
        const result=await search(source,text,read,ctrl.signal,height=>{
          if(current())status.textContent='Checked through block '+fmt(height)+' of '+fmt(source.to)+'…';
        });
        if(!current())return;
        status.textContent=result.message;status.dataset.state=result.state;
        if(result.rows.length)render(result.rows,grid,current);
        viewport.scrollLeft=0;
      }catch(e){
        if(!ctrl.signal.aborted)clear(String(e?.message||e).slice(0,300));
      }finally{
        if(pending===ctrl){pending=null;cancel.hidden=true;submit.hidden=false;}
      }
    }
    form.onsubmit=e=>{e.preventDefault();if(!pending)start(query.value);};
    query.oninput=()=>clear();
    panel.addEventListener('close',update);
    new doc.defaultView.MutationObserver(update).observe(page,{attributes:true,attributeFilter:['data-state','data-running','hidden']});
    panel.addEventListener('toggle',update);
    update();
    return {update,clear};
  }
  host.GatewayTableFind={search,parse,mount};
})(typeof window==='undefined'?globalThis:window);
