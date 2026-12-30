'use strict';
// Current membership is qualified by the checked height. Only a reviewed
// Timeline job opens a writer. All requests made here are local reads.
(function(host){
  const track=Object.freeze({id:'state.utxo',name:'Chain State',scope:'blocks',group:'sources',
    sourceKey:'state',coin:true,fields:Object.freeze(['header','state.utxo']),
    detail:'Unspent outputs derived from Spends, Value and Locking Script through their common checked block.'});
  const fmt=n=>Number(n).toLocaleString('en-US');
  const size=n=>n>=1048576?(n/1048576).toLocaleString('en-US',{maximumFractionDigits:1})+' MiB':fmt(n)+' bytes';
  function describe(v){
    if(!v||v.state==='empty')return v?.message||'Run Spends, Value and Locking Script from genesis in Transactions.';
    if(v.state!=='ready')return v.message||'Review the saved set.';
    return [fmt(v.rows)+' unspent at block '+fmt(v.height),size(v.bytes),v.current?'At header tip':'Later status unknown'].join(' · ');
  }
  function overview(field,state,end,healthy){
    const base=host.GatewayLocators.overview(field,state,end,healthy),v=state?.locatorInfo;
    base.coverage.label='Blocks applied';
    if(v&&healthy&&base.coverage.known){
      base.coverage.statusLabel=v.state==='empty'?'Waiting for Transactions':describe(v);
      base.coverage.detail=track.detail;
      if(v.state==='recovery'){base.coverage.known=false;base.coverage.state='unknown';}
    }
    if(base.run&&!state.following)base.run.statusLabel='Updating unspent outputs';
    return base;
  }
  function create({doc,node,button}){
    const win=doc.defaultView;
    const box=node('dialog',null,'tf-live-editor tf-locator'),title=node('h2','Chain State');
    title.id='tf-coins-title';box.id='tf-coins-dialog';box.setAttribute('aria-labelledby',title.id);
    const summary=node('p',null,'tf-locator-coverage'),details=node('p'),info=node('p',null,'tf-locator-hint');
    const form=node('form'),fields=node('div',null,'tf-locator-fields');
    const address=node('label','Transaction ID'),txid=node('input'),ordinal=node('label','Output number'),vout=node('input');
    txid.type='text';txid.id='tf-coins-txid';txid.spellcheck=false;txid.placeholder='64 hexadecimal digits';
    txid.pattern='[a-fA-F0-9]{64}';txid.maxLength=64;txid.autocomplete='off';
    vout.type='number';vout.id='tf-coins-vout';vout.min=0;vout.max=4294967295;vout.step=1;vout.autocomplete='off';
    txid.required=vout.required=true;address.append(txid);ordinal.append(vout);fields.append(address,ordinal);
    const hint=node('p','Output numbers start at zero. This checks membership at the saved height. It does not validate spending scripts. Absence alone cannot establish a spend.','tf-locator-hint');
    const actions=node('div',null,'tf-move-actions'),message=node('p'),result=node('div',null,'tf-locator-result');
    message.id='tf-coins-status';message.setAttribute('role','status');
    const close=button('coins-close','Close',()=>box.close()),run=button('coins-go','Check output');
    close.type='button';run.type='submit';actions.append(close,run);
    form.append(fields,hint,actions);
    box.append(title,summary,details,info,form,message,result);doc.body.append(box);
    let controller,origin,readingSummary=false;
    function clear(){
      controller?.abort();controller=null;readingSummary=false;run.disabled=false;message.textContent='';message.dataset.error='false';
      delete message.dataset.status;result.replaceChildren();
    }
    function pair(label,text,code=false){
      const row=node('div',null,'tf-locator-pair');
      row.append(node('span',label),node(code?'code':'strong',text));result.append(row);
    }
    function show(v){
      summary.textContent=describe(v);
      const ready=v.state==='ready';
      details.textContent=ready?[
        v.amounts?fmt(v.total_sats)+' sats in set':'Amounts off',v.derived?'Fields from Transactions':v.scripts?'Scripts on':'Scripts off',
        v.undo_limit===0?'Undo off':fmt(v.undo)+' of '+fmt(v.undo_limit)+' changes available for undo'].join(' · '):'';
      details.hidden=!ready;
      info.textContent=ready?'Block '+fmt(v.height)+' · '+v.block_hash:'';
      info.hidden=!ready;
      message.textContent=v.match?.message||(ready?v.message:'');
      message.dataset.status=v.match?.status||v.state;
      if(v.match?.status!=='unspent')return;
      const m=v.match;
      pair('Created','Block '+fmt(m.height)+' · transaction '+fmt(m.tx_index)+' · output '+fmt(m.vout));
      pair('Amount',m.value_sats==null?'Not retained':fmt(m.value_sats)+' sats');
      pair('Locking script',m.script_pubkey==null?'Not retained':m.script_pubkey||'Empty script',m.script_pubkey!=null);
      if(m.coinbase)pair('Coinbase','Matures at block '+fmt(m.mature_at));
      pair('Origin',m.block_hash,true);
    }
    async function read(query){
      clear();
      const active=controller=new AbortController();
      readingSummary=!query;
      run.disabled=true;
      message.textContent=query?'Checking this output…':'Reading saved state…';
      try{
        const res=await win.fetch('/api/v1/table/utxo',{cache:'no-store',credentials:'same-origin',
          signal:AbortSignal.any([active.signal,AbortSignal.timeout(35000)]),
          ...(query?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(query)}:{})});
        const data=await res.json();
        if(!res.ok||data?.id!==track.id)throw Error(data?.error||'Unable to check this set.');
        if(active===controller)show(data);
      }catch(e){
        if(active===controller){message.dataset.error='true';message.textContent=e.message;}
      }finally{if(active===controller){run.disabled=false;controller=null;readingSummary=false;}}
    }
    const query=()=>read({txid:txid.value.toLowerCase(),vout:vout.valueAsNumber,...origin});
    fields.oninput=()=>{origin=null;if(!readingSummary)clear();};
    box.onclose=clear;
    form.onsubmit=e=>{e.preventDefault();void query();};
    function open(seed){
      clear();summary.textContent='';details.hidden=info.hidden=true;
      txid.value=seed?.txid||'';vout.value=String(seed?.vout??0);
      origin=Number.isInteger(seed?.height)&&Number.isInteger(seed?.tx_index)?
        {height:seed.height,tx_index:seed.tx_index,block_hash:seed.block_hash}:null;
      box.showModal();txid.focus();
      if(seed&&form.checkValidity())void query();else void read();
    }
    doc.addEventListener('gateway:utxo-lookup',e=>open(e.detail));
    return {open};
  }
  host.GatewayCoins={track,create,overview,describe};
})(typeof window==='undefined'?globalThis:window);
