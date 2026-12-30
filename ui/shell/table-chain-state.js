'use strict';
// A fixed tab over the maintained set. It never starts an index job, saves
// search results, opens a writer or asks a peer for a block.
(function(host){
  const fmt=n=>n.toLocaleString('en-US');
  const count=n=>Number.isSafeInteger(n)&&n>=0;
  const hash=s=>typeof s==='string'&&/^[0-9a-f]{64}$/.test(s);
  const key='@chain-state';
  function mount({doc,parent,footer,signal,main,model}){
    const node=(tag,text='',cls='')=>{
      const n=doc.createElement(tag);
      if(text)n.textContent=text;
      if(cls)n.className=cls;
      return n;
    };
    const id=(n,key)=>{n.id='tf-chain-'+key;return n;};
    const button=(label,key,action)=>{
      const b=id(node('button',label),key);
      b.type='button';b.onclick=action;return b;
    };
    const page=id(node('section','','ti-page'),'sheet');
    page.hidden=true;page.setAttribute('role','tabpanel');
    parent.insertBefore(page,footer);
    const heading=node('div','','ti-heading'),title=node('div','','ti-title');
    const subtitle=id(node('span'),'coverage'),refresh=button('Refresh','refresh',()=>load());
    const toggle=button('Search','toggle',()=>searchOpen(!page.hasAttribute('data-search')));
    toggle.setAttribute('aria-controls','tf-chain-search');
    toggle.setAttribute('aria-expanded','false');
    title.append(node('h3','Chain State'),subtitle);
    heading.append(title,toggle,refresh);
    const facts=node('dl','','cs-facts');
    function stat(name,key){
      const container=node('div'),value=id(node('dd'),key);
      container.append(node('dt',name),value);facts.append(container);return value;
    }
    const height=stat('Checked block','height'),rows=stat('Unspent outputs','count'),total=stat('Total value (sats)','total');
    const advanced=node('details','','cs-advanced');
    const retention=id(node('p'),'retention'),anchor=id(node('code'),'hash');
    advanced.append(node('summary','Index details'),retention,anchor);
    const form=id(node('form'),'search');form.setAttribute('role','search');
    form.setAttribute('aria-label','Search unspent outputs');
    const field=(name,key)=>{
      const label=node('label',name,'ti-label'),input=id(node('input'),key);
      label.append(input);form.append(label);
      input.autocomplete='off';input.spellcheck=false;
      return input;
    };
    const txid=field('Transaction ID','txid'),number=field('Output number','vout');
    txid.type='text';txid.maxLength=64;txid.pattern='[0-9a-fA-F]{64}';txid.placeholder='64 hexadecimal digits';
    number.type='number';number.min=0;number.max=4294967295;number.step=1;number.placeholder='All';number.inputMode='numeric';
    const find=id(node('button','Find','ti-primary'),'find');find.type='submit';
    const clear=button('Show all','clear',()=>{form.reset();txid.setCustomValidity('');filter={};searchOpen(false);load();});
    form.append(find,clear);
    const message=id(node('div','','ti-message'),'status');message.setAttribute('role','status');
    const grid=id(node('table','','ti-grid'),'grid'),wrap=node('div','','ti-grid-wrap');
    grid.setAttribute('aria-label','Unspent outputs');wrap.tabIndex=0;wrap.append(grid);
    const nav=node('div','','ti-pages'),pageNo=id(node('span'),'number');
    const prev=button('‹','prev',()=>load(trail.slice(0,-1),revision));
    const next=button('›','next',()=>load([...trail,cursor],revision));
    prev.setAttribute('aria-label','Previous unspent outputs');next.setAttribute('aria-label','Next unspent outputs');
    nav.append(prev,pageNo,next);
    const bar=node('div','','cs-bar');bar.append(message,nav);
    page.append(heading,facts,advanced,form,bar,wrap);
    let request,filter={},trail=[''],cursor='',revision='',watched='',paused=true;
    function searchOpen(open){
      page.toggleAttribute('data-search',open);
      toggle.setAttribute('aria-expanded',String(open));
      toggle.textContent=open?'Close':filter.txid?'Filtered':'Search';
      if(open)txid.focus({preventScroll:true});
      else if(toggle.getClientRects().length)toggle.focus({preventScroll:true});
    }
    function report(text,bad=false){
      message.textContent=text;message.toggleAttribute('data-error',bad);
    }
    function clearPage(){
      grid.replaceChildren();wrap.hidden=nav.hidden=true;
      facts.hidden=advanced.hidden=true;subtitle.textContent='';
      retention.textContent=anchor.textContent='';
      rows.textContent=height.textContent=total.textContent='';
      revision=cursor=watched='';
    }
    function stop(){
      paused=true;request?.abort();request=null;
      clearPage();page.removeAttribute('aria-busy');
    }
    function hide(){stop();page.hidden=true;}
    function show(){
      page.hidden=false;paused=false;load();
    }
    function hexCell(cell,label,value){
      if(value==null){cell.textContent='Not retained';cell.className='cs-muted';return;}
      if(!value){cell.textContent='Empty script';return;}
      const details=node('details'),summary=node('summary',value.length>20?value.slice(0,10)+'…'+value.slice(-8):value);
      summary.title=label;summary.setAttribute('aria-label','Show '+label.toLowerCase());
      const text=node('textarea');text.readOnly=true;text.spellcheck=false;
      text.setAttribute('aria-label',label);text.value=value;
      details.ontoggle=()=>{
        if(details.open&&details.isConnected&&toggle.getClientRects().length)
          details.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'});
      };
      details.append(summary,text);cell.append(details);
    }
    function draw(entries){
      if(!entries.length)return;
      const head=grid.createTHead().insertRow(),body=grid.createTBody();
      const labels=['Block','TX index','Output','Value (sats)','Transaction ID','Locking script','Coinbase'];
      for(const label of labels){const th=node('th',label);th.scope='col';head.append(th);}
      for(const m of entries){
        if(m.status!=='unspent'||!hash(m.txid)||!hash(m.block_hash)||!count(m.height)||!count(m.tx_index)||
          !count(m.vout)||m.value_sats!=null&&!count(m.value_sats))throw Error('Invalid unspent output. Refresh Chain State.');
        const row=body.insertRow();
        const cell=()=>{const c=row.insertCell();c.dataset.label=labels[c.cellIndex];return c;};
        const jump=node('button',fmt(m.height));jump.type='button';jump.title='Show output in Blockchain';
        jump.setAttribute('aria-label','Show block '+fmt(m.height)+', transaction '+fmt(m.tx_index)+', output '+fmt(m.vout)+' in Blockchain');
        jump.onclick=()=>{
          if(paused||!row.isConnected)return;
          main(true);
          model.reveal({height:m.height,block_hash:m.block_hash,txIndex:m.tx_index,outputIndex:m.vout,localOnly:true});
        };
        cell().append(jump);
        cell().textContent=fmt(m.tx_index);cell().textContent=fmt(m.vout);
        cell().textContent=m.value_sats==null?'Not retained':fmt(m.value_sats);
        hexCell(cell(),'Transaction ID',m.txid);hexCell(cell(),'Locking script',m.script_pubkey);
        cell().textContent=m.coinbase?'Yes':'No';
      }
      wrap.hidden=false;wrap.scrollTop=wrap.scrollLeft=0;
      nav.hidden=false;pageNo.textContent='Page '+fmt(trail.length);
      prev.disabled=trail.length===1;next.disabled=!cursor;
    }
    const stamp=v=>[v.state,v.revision,v.tip_hash,v.current].join('/');
    function render(v,path){
      if(v.state!=='ready'){
        subtitle.textContent=v.state==='empty'?'Waiting for Transactions':v.state==='changed'?'Page expired':'Membership unknown';
        report(v.message||(v.state==='empty'?'In Transactions, run Spends, Value and Locking Script from genesis.':'Refresh to check Chain State.'),v.state!=='empty'&&v.state!=='changed');
        return;
      }
      if(!hash(v.revision)||!hash(v.block_hash)||!count(v.rows)||!count(v.height)||!Array.isArray(v.page?.entries)||
        v.page.entries.length>25||v.amounts&&!count(v.total_sats))throw Error('Incomplete Chain State reply.');
      trail=path;cursor=v.page.next||'';revision=v.revision;
      subtitle.textContent=(v.derived?'Transactions · ':'')+(v.current?'At the checked header tip':'Later status unknown · Header tip '+fmt(v.tip));
      height.textContent=fmt(v.height);rows.textContent=fmt(v.rows);total.textContent=v.amounts?fmt(v.total_sats):'Not retained';
      facts.hidden=advanced.hidden=false;
      retention.textContent=[...(v.derived?['Derived from Transactions','Value and Locking Script read from the original output rows']:
        [v.amounts?'Value saved':'Value off',v.scripts?'Locking script saved':'Locking script off']),
        v.undo_limit?fmt(v.undo)+' of '+fmt(v.undo_limit)+' undo changes saved':'Undo off'].join(' · ');
      anchor.textContent=v.block_hash;
      const n=v.page.entries.length;
      report(n?fmt(n)+(filter.txid?(n===1?' match':' matches'):(n===1?' output':' outputs'))+' on this page':
        filter.txid?'No matching unspent output at block '+fmt(v.height)+'. Absence alone does not prove a spend.':
        'No unspent outputs at this block.');
      draw(v.page.entries);
    }
    async function load(path=[''],pin=''){
      if(signal.aborted||paused)return;
      request?.abort();const controller=request=new AbortController();
      clearPage();page.setAttribute('aria-busy','true');
      refresh.disabled=find.disabled=true;report('Reading the checked set…');
      try{
        const response=await host.fetch('/api/v1/table/utxo/page',{method:'POST',cache:'no-store',credentials:'same-origin',
          headers:{'Content-Type':'application/json'},body:JSON.stringify({...filter,revision:pin,after:path.at(-1)}),
          signal:AbortSignal.any([signal,controller.signal,AbortSignal.timeout(35000)])});
        const v=await response.json();
        if(request!==controller||paused)return;
        if(!response.ok||v?.id!=='state.utxo')throw Error(v?.error||'Unable to read Chain State.');
        render(v,path);watched=v.state==='changed'?'':stamp(v);
      }catch(e){
        if(request!==controller||paused)return;
        clearPage();report(e.message,true);
      }finally{
        if(request===controller){refresh.disabled=find.disabled=false;page.removeAttribute('aria-busy');request=null;}
      }
    }
    form.oninput=()=>{txid.setCustomValidity('');};
    form.onsubmit=e=>{
      e.preventDefault();
      if(!txid.value&&number.value!==''){
        txid.setCustomValidity('Enter a transaction ID for this output number.');txid.reportValidity();return;
      }
      filter=txid.value?{txid:txid.value.toLowerCase()}:{};
      if(number.value!=='')filter.vout=number.valueAsNumber;
      searchOpen(false);
      load();
    };
    // Use the Timeline's existing status reads. A new checkpoint invalidates
    // page cursors. Never silently move a reader on page N to page one.
    doc.addEventListener('gateway:chain-state',event=>{
      if(paused||request||!watched||stamp(event.detail)===watched)return;
      if(trail.length===1||event.detail.state!=='ready'){load();return;}
      clearPage();report('Chain State changed. Refresh to browse from the first page.');
    },{signal});
    signal.addEventListener('abort',hide,{once:true});
    hide();
    return {page,show,hide,stop};
  }
  host.GatewayChainState={key,mount};
})(window);
