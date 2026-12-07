// Saved changes are evidence for a snapshot only after the complete sweep.
// Keep totals as strings, including balances beyond JavaScript's safe integers.
(function(global){
  'use strict';
  function choices(entry){
    if(!entry?.recipe)return [];
    const writers=new Map();
    for(const {path} of (global.GatewayAlchemy.inspect || global.GatewayAlchemy.parse)(entry.recipe).bottles){
      path.forEach((step,index)=>{
        if(!step.startsWith('memory '))return;
        const [,store,action]=step.split(/\s+/);
        if(action==='lookup')return;
        if(!writers.has(store))writers.set(store,new Set());
        writers.get(store).add(JSON.stringify(path.slice(0,index+1)));
      });
    }
    const result=[];
    for(const {id,label,source,steps} of global.GatewayCollections.describe(entry)){
      if(!steps?.length)continue;
      const [op,store,action]=steps.at(-1).split(/\s+/);
      let mode;
      if(source==='decoded_tx'&&steps.length===1){
        if(steps[0]==='track brc20_balances')mode='brc20';
        if(steps[0]==='ledger addresses')mode='addresses';
      }
      if(op==='memory'&&action!=='lookup'&&writers.get(store)?.size===1)mode='memory';
      if(mode)result.push({id,label,mode,key:mode==='brc20'?'ticker':mode==='addresses'?'address':steps.at(-1).split(/\s+/)[3].split(',')[0]});
    }
    return result;
  }
  async function request(url,options){
    const response=await fetch(url,options);
    const reply=await response.json();
    if(!response.ok)throw Error(reply.error||'Could not read saved balances.');
    return reply;
  }
  function mount({root,entry,height,collection,api=request}){
    let dead=false,controller=null;
    const doc=root.ownerDocument;
    const add=(parent,tag,text='',cls='')=>{
      const el=doc.createElement(tag);el.textContent=text;if(cls)el.className=cls;parent.append(el);return el;
    };
    const wrap=doc.createElement('section');
    root.replaceChildren(wrap);
    wrap.className='collection-balances';
    wrap.setAttribute('aria-label','Balances at selected height');
    wrap.style.minWidth='0';
    const destroy=()=>{dead=true;controller?.abort();wrap.remove()};
    const options=global.GatewayCollectionBalances.choices(entry);
    if(!options.length){
      add(wrap,'p','Collect whole balance changes, address UTXOs or a single Memory write to view balances.','muted small');
      return {destroy};
    }
    const tools=add(wrap,'div','','cb-pager');
    const input=add(tools,'select');
    input.setAttribute('aria-label','Balance collection');input.style.maxWidth='100%';
    for(const option of options)add(input,'option',option.label).value=option.id;
    if(collection){
      if(!options.some(o=>o.id===collection)){
        tools.remove();add(wrap,'p','The selected collection cannot establish a balance.','muted small');return {destroy};
      }
      input.value=collection;input.remove();
    }
    const fastLabel=add(tools,'label');
    const holdings=add(fastLabel,'input');holdings.type='checkbox';
    holdings.setAttribute('aria-label','Unspent holdings only');
    add(fastLabel,'span','Unspent holdings only');
    fastLabel.title='Read the checkpoint directly. Clear to include inactive addresses and last change heights.';
    const keyLabel=add(tools,'label'),caption=add(keyLabel,'span');
    const filter=add(keyLabel,'input');filter.placeholder='All';filter.maxLength=4096;
    const action=add(tools,'button','Apply filter');action.type='button';
    const status=add(wrap,'p','','small');status.setAttribute('role','status');
    const evidence=add(wrap,'p','','muted small');evidence.style.overflowWrap='anywhere';
    const body=add(wrap,'div');body.style.overflowX='auto';body.style.maxWidth='100%';
    const actions=add(wrap,'div','','cb-pager');
    const button=(label,fn)=>{const b=add(actions,'button',label);b.type='button';b.onclick=fn;return b};
    function render(reply){
      const {mode,keys,rows,count,offset,changes,origin,block_hash:hash}=reply;
      const fast=mode==='holdings';
      const summary=fast?'Checkpoint holdings for recognised addresses':mode==='brc20'?'Experimental BRC-20 · balances by ticker and script':mode==='addresses'?'Address UTXOs · satoshis for recognised addresses':'Memory · values by key';
      status.textContent=summary+' at block '+height+' · '+(count?(offset+1)+'–'+(offset+rows.length)+' of '+count:fast?'No unspent holdings':'No holders')+'.';
      evidence.textContent=fast?reply.unspent_outputs+' unspent outputs · excludes inactive addresses · '+hash:'Checked blocks '+origin+'–'+height+' · '+changes+' changes · '+hash;
      if(count){
        const table=add(body,'table');table.style.width='100%';
        table.setAttribute('aria-label','Balances at block '+height);
        const head=add(add(table,'thead'),'tr'),tbody=add(table,'tbody');
        for(const name of [...keys,...(mode==='brc20'?['address','available','reserved']:[]),(fast||mode==='addresses')?'total_sats':'total',fast?'unspent_outputs':'last_change_block']){
          const th=add(head,'th',name.replaceAll('_',' ').replace(/^./,c=>c.toUpperCase()));th.scope='col';th.style.textAlign='left';
        }
        for(const row of rows){
          const tr=add(tbody,'tr');
          for(const value of [...row.key,...(mode==='brc20'?[row.address||'—',row.available,row.reserved]:[]),row.total,fast?row.outputs:row.changed]){
            const td=add(tr,'td',String(value));td.style.padding='6px';td.style.overflowWrap='anywhere';td.style.minWidth='8ch';td.style.maxWidth='36ch';
          }
        }
      }
      if(offset&&reply.page_cursor){
        if(offset>50)button('First page',()=>load(reply.page_cursor,0));
        button('Previous page',()=>load(reply.page_cursor,Math.max(0,offset-50)));
      }else if(offset)button('First page',()=>load());
      if(reply.next)button('Next page',()=>load(reply.next));
    }
    async function load(cursor,offset){
      const paging=actions.contains(doc.activeElement)?doc.activeElement.textContent:'';
      controller?.abort();controller=new AbortController();
      const {signal}=controller;
      const selected=input.value,fast=holdings.checked;
      actions.replaceChildren();body.replaceChildren();evidence.textContent='';
      status.textContent='Checking saved history through block '+height+'…';
      const cancel=button('Cancel check',()=>{
        if(dead||signal.aborted)return;
        controller.abort();actions.replaceChildren();action.focus();
        status.textContent='Check cancelled. Apply the filter to try again.';
      });
      if(paging)cancel.focus({preventScroll:true});
      const query=new URLSearchParams({index:entry.id,revision:entry.revision,height,collection:selected,limit:50});
      if(filter.value)query.set('key',filter.value);
      if(offset!=null)query.set('offset',offset);
      try{
        while(!dead&&!signal.aborted){
          if(cursor)query.set('cursor',cursor);
          const reply=await api('/api/v1/index/'+(fast?'holdings':'balances')+'?'+query,{signal});
          if(dead||signal.aborted)return;
          if(reply.index!==entry.id||reply.revision!==entry.revision||reply.height!==Number(height)||reply.collection!==selected||(reply.mode==='holdings')!==fast)
            throw Error(reply.error||'Saved snapshot changed. Refresh balances.');
          if(reply.state==='ready'&&reply.checked_through===Number(height)){render(reply);return}
          if(reply.state!=='checking'||!reply.next||cursor===reply.next)throw Error(reply.error||'Incomplete balance history.');
          status.textContent=fast&&reply.checked_through===Number(height)?'Reading checkpoint · '+reply.scanned+' keys checked…':'Checking saved history · block '+reply.checked_through+' of '+height+'…';
          cursor=reply.next;
        }
      }catch(error){
        if(dead||signal.aborted)return;
        body.replaceChildren();evidence.textContent='';
        status.textContent='Balances unavailable. '+error.message;
        window.GatewayIndexBrowser?.recoveryGuide?.(body,error.dexPage);
        if(cursor&&!error.dexPage)button('Restart from page one',()=>load());
      }finally{
        const restore=!dead&&!signal.aborted&&doc.activeElement===cancel;
        cancel.remove();
        if(restore){
          const controls=[...actions.querySelectorAll('button')];
          (controls.find(b=>b.textContent===paging)||controls.find(b=>b.textContent==='Previous page')||controls[0]||action).focus();
        }
      }
    }
    holdings.onchange=()=>load();
    input.onchange=()=>{
      holdings.checked=false;
      fastLabel.hidden=options.find(o=>o.id===input.value).mode!=='addresses';
      fastLabel.style.display=fastLabel.hidden?'none':'';
      caption.textContent='Exact '+options.find(o=>o.id===input.value).key.replaceAll('_',' ');
      filter.value='';load();
    };
    filter.oninput=()=>{
      controller?.abort();actions.replaceChildren();body.replaceChildren();evidence.textContent='';
      status.textContent='Apply the filter to check the full saved range.';
    };
    filter.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();load()}};
    action.onclick=()=>load();
    input.onchange();
    return {destroy};
  }
  global.GatewayCollectionBalances={choices:entry=>{try{return choices(entry)}catch{return []}},mount};
})(window);
