'use strict';
// The playhead identifies an explored block; indexing selections are independent.
window.GatewayTimelineExplorer = (() => {
  const validHeight = n => Number.isSafeInteger(n) && n >= 0 && n < Number.MAX_SAFE_INTEGER;
  const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const number = n => typeof n === 'number' ? n.toLocaleString('en-GB') : String(n ?? 'Unknown');
  const short = value => typeof value === 'string' && value.length > 26 ? value.slice(0,14) + '…' + value.slice(-10) : String(value ?? '');
  const sourceName = value => ({bitcoin:'Bitcoin peer',bod:'Gateway peer',cache:'Gateway cache',core:'Bitcoin Core RPC',core_mount:'Mounted Bitcoin files',archive:'Gateway archive'}[value] || value || 'Not recorded');
  const bytes = n => !n ? '0 B' : n < 1024 ? n + ' B' : n < 1048576 ? (n / 1024).toFixed(1) + ' KiB' : (n / 1048576).toFixed(1) + ' MiB';
  const pairs = rows => '<dl class="kv">' + rows.map(([label,value]) => '<dt>' + esc(label) + '</dt><dd>' + esc(value ?? 'Unknown') + '</dd>').join('') + '</dl>';

  function mount({root, document:doc, notify, viewport, onEntity, onNavigate, onNavigateIntent, onResourceActivate, onTrace, getStatus}) {
    if (!root || !doc) throw Error('An Inspector pane is required for the timeline Explorer.');
    const win = doc.defaultView || window;
    const element = (tag, text, cls) => { const node=doc.createElement(tag); if(text!==undefined)node.textContent=text; if(cls)node.className=cls; return node; };
    const tabs = element('div',undefined,'timeline-pane-tabs'); tabs.setAttribute('role','tablist'); tabs.setAttribute('aria-label','Workspace navigation');
    const inspector = element('div',undefined,'timeline-inspector-panel'); inspector.id='timeline-inspector-panel'; inspector.setAttribute('role','tabpanel'); inspector.setAttribute('aria-labelledby','timeline-inspector-tab'); inspector.tabIndex=0;
    while(root.firstChild)inspector.append(root.firstChild);
    const explorer = element('div',undefined,'timeline-explorer-panel'); explorer.id='timeline-explorer-panel'; explorer.setAttribute('role','tabpanel'); explorer.setAttribute('aria-labelledby','timeline-explorer-tab'); explorer.tabIndex=0; explorer.hidden=true;
    const inspectorTab = element('button','Track inspector'); inspectorTab.id='timeline-inspector-tab'; inspectorTab.type='button'; inspectorTab.setAttribute('role','tab'); inspectorTab.setAttribute('aria-controls',inspector.id);
    const explorerTab = element('button','Details'); explorerTab.id='timeline-explorer-tab'; explorerTab.type='button'; explorerTab.setAttribute('role','tab'); explorerTab.setAttribute('aria-controls',explorer.id);
    const order=['indexes','index','explorer','alchemy','inspector','peers','settings'];
    const icons={
      index:'M3 4h18v16H3z M3 9h18M3 14h18M9 9v11',
      explorer:'M6 3h8l5 5v13H6z M14 3v6h5M9 13h7M9 17h5',
      alchemy:'M9 3h6m-5 0v6a7 7 0 1 0 4 0V3M6 15q3-2 6 0t6 0M18 3v5m-2.5-2.5h5',
      indexes:'M12 3l10 5-10 5L2 8z M2 12l10 5 10-5M2 16l10 5 10-5',
      inspector:'M3 6h4m4 0h10M3 12h10m4 0h4M3 18h5m4 0h9M7 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0M13 12a2 2 0 1 0 4 0 2 2 0 1 0-4 0M8 18a2 2 0 1 0 4 0 2 2 0 1 0-4 0',
      peers:'M10.5 7.5l-4 7M13.5 7.5l4 7M8 17h8M9 5a3 3 0 1 0 6 0 3 3 0 1 0-6 0M2 17a3 3 0 1 0 6 0 3 3 0 1 0-6 0M16 17a3 3 0 1 0 6 0 3 3 0 1 0-6 0',
      settings:'M10 2h4l.6 2.5 2 .9 2.3-1.2 2.6 3-1.4 2.1.6 2 2 1-.8 3.7-2.6.1-1.4 1.7.3 2.5-3.5 1.5-1.7-2h-2.1l-1.7 2-3.5-1.5.3-2.5-1.4-1.7-2.6-.1-.8-3.7 2-1 .6-2-1.4-2.1 2.6-3 2.3 1.2 2-.9z M8.5 12a3.5 3.5 0 1 0 7 0 3.5 3.5 0 1 0-7 0',
      sidebar:'M3 4h18v16H3z M9 4v16M16 9l-3 3 3 3'
    };
    function icon(name){
      const svg=doc.createElementNS('http://www.w3.org/2000/svg','svg');
      svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');
      const path=doc.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',icons[name]||icons.indexes);
      svg.append(path);return svg;
    }
    function insertTab(tab,name){
      const label=tab.textContent;
      tab.setAttribute('aria-label',label);tab.title=label;tab.dataset.tool=name;
      const symbol=icon(name);
      if(name==='alchemy'){
        // Anchor the bubbles outside the masked Observatory artwork.
        const flask=element('span',undefined,'sidebar-flask');
        flask.setAttribute('aria-hidden','true');
        flask.append(symbol);
        tab.replaceChildren(flask);
      }else tab.replaceChildren(symbol);
      tab.append(element('span',label,'workspace-tab-label'));
      const next=[...tabs.children].find(other=>order.indexOf(other.dataset.tool)>order.indexOf(name));
      tabs.insertBefore(tab,next||null);
    }
    const paneHeading=element('div',undefined,'timeline-pane-heading workspace-sidebar');
    const tools=element('div',undefined,'workspace-sidebar-tools');
    const collapse=element('button');collapse.id='workspace-sidebar-toggle';collapse.type='button';
    tabs.id='workspace-sidebar-tabs';tabs.setAttribute('aria-orientation','vertical');
    collapse.setAttribute('aria-controls',tabs.id);collapse.append(icon('sidebar'));
    tools.append(collapse);
    const panelControl=inspector.querySelector('#workspace-inspector-fullscreen');
    if(panelControl)tools.append(panelControl);
    paneHeading.append(tools,tabs);
    insertTab(explorerTab,'explorer');insertTab(inspectorTab,'inspector');
    root.append(paneHeading,inspector,explorer);root.classList.add('timeline-tabbed-inspector');
    const preference='gateway.workspace.sidebar.compact';
    let compact=true;
    try{
      const saved=win.localStorage.getItem(preference);
      if(saved!==null)compact=saved==='yes';
    }catch{}
    function paintSidebar(){
      paneHeading.classList.toggle('icons-only',compact);
      collapse.title=compact?'Expand sidebar':'Collapse sidebar';
      collapse.setAttribute('aria-label',collapse.title);
      collapse.setAttribute('aria-expanded',String(!compact));
    }
    collapse.onclick=()=>{
      compact=!compact;paintSidebar();
      try{win.localStorage.setItem(preference,compact?'yes':'no');}catch{}
    };
    paintSidebar();
    const panes=new Map([['explorer',{panel:explorer,tab:explorerTab,onSelect:onResourceActivate}],['inspector',{panel:inspector,tab:inspectorTab}]]), resourcePanels=new Map(), viewHandlers=new Map();
    let resource='block', viewKind='block';
    const painter=viewport&&window.GatewayBlockViewport?.mount({root:viewport,document:doc,
      onTransaction:(tx,map)=>entity({kind:'transaction',height:map.height,txIndex:tx.index,index:'blocks'}),
      onInput:(input,context)=>entity({kind:'input',height:context.height,txIndex:context.index,inputIndex:input.index,index:'blocks'}),
      onOutput:(output,context)=>entity({kind:'output',height:context.height,txIndex:context.index,outputIndex:output.n,index:'blocks'})});
    let active='inspector', explicitTab=false, dead=false, available=true, pending=null, focused=null, loaded=null, generation=0, txGeneration=0, pageGeneration=0, timer=null,pendingEntity=null;
    const requests=new Set(),txRequests=new Set(),blockRecords=new Map(),transactionRecords=new Map();
    const retain=(cache,key,value)=>{cache.delete(key);cache.set(key,value);while(cache.size>16)cache.delete(cache.keys().next().value);return value;};
    function metadata(value,record){
      const block_hash=record?.block_hash||record?.hash||'';
      if(value.kind==='block')return {kind:'block',height:value.height,block_hash,count:Number.isSafeInteger(record?.transaction_count)?record.transaction_count:null,entries:(record?.transactions||[]).map(tx=>({index:tx.index}))};
      const tx=record?.transaction||record,outputs=tx?.outputs;
      if(!Array.isArray(outputs))return {kind:value.kind,height:value.height,txIndex:value.txIndex,block_hash,count:null};
      if(value.kind==='output'||value.kind==='satpoint'){const output=outputs.find(item=>item.n===value.outputIndex);return {kind:'output',height:value.height,txIndex:value.txIndex,outputIndex:value.outputIndex,block_hash,count:Number.isSafeInteger(output?.value_sats)?output.value_sats:null};}
      return {kind:'transaction',height:value.height,txIndex:value.txIndex,block_hash,count:outputs.length,entries:outputs.map(output=>({index:output.n,value_sats:output.value_sats}))};
    }
    function addressOf(value){if(validHeight(value.inputIndex))return 'i'+value.inputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';if(validHeight(value.satOffset)&&validHeight(value.outputIndex))return value.satOffset+'.'+value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';if(validHeight(value.outputIndex))return value.outputIndex+'.'+value.txIndex+'.'+value.height+'.bitcoin';if(validHeight(value.txIndex))return value.txIndex+'.'+value.height+'.bitcoin';return value.height+'.bitcoin';}
    const setTab = (name, explicit=true) => {
      if(dead)return;
      if(resourcePanels.has(name)&&!panes.has(name)){activateResource(name);name='explorer';}if(name==='details')name='explorer';if(name==='recipe'||name==='recipes')name='alchemy';
      const previousActive=active;active=panes.has(name)?name:'inspector';if(explicit)explicitTab=true;
      for(const [key,{panel,tab}] of panes) { const selected=key===active;panel.hidden=!selected;tab.setAttribute('aria-selected',String(selected));tab.tabIndex=selected?0:-1; }
      explorer.hidden=active!=='explorer'||resource!=='block';
      for(const [key,panel]of resourcePanels)panel.hidden=active!=='explorer'||resource!==key;
      explorerTab.setAttribute('aria-controls',resourcePanels.get(resource)?.id||explorer.id);
      root.dataset.activePane=active;root.dataset.resource=resource;const workspaceRoot=root.closest('.index-timeline');if(workspaceRoot)workspaceRoot.dataset.activePane=active;
      const selectedTab=panes.get(active)?.tab;win.requestAnimationFrame(()=>{if(panes.get(active)?.tab!==selectedTab||!selectedTab?.isConnected)return;const bounds=tabs.getBoundingClientRect(),box=selectedTab.getBoundingClientRect();if(box.top<bounds.top)tabs.scrollTop-=bounds.top-box.top;else if(box.bottom>bounds.bottom)tabs.scrollTop+=box.bottom-bounds.bottom;});
      win.dispatchEvent(new win.CustomEvent('gateway:workspace-tab',{detail:{active,previous:previousActive}}));
    };
    const selectTab=name=>{setTab(name);doc.dispatchEvent(new win.CustomEvent('gateway:workspace-tab-intent',{detail:{name:active}}));panes.get(active)?.onSelect?.();};
    inspectorTab.addEventListener('click',()=>selectTab('inspector'));
    explorerTab.addEventListener('click',()=>selectTab('explorer'));
    tabs.addEventListener('keydown',event=>{
      if(event.defaultPrevented||event.isComposing||event.ctrlKey||event.metaKey||event.altKey||event.shiftKey)return;
      if(!['ArrowUp','ArrowDown','ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;
      event.preventDefault();const keys=[...tabs.querySelectorAll('[role=tab]')].filter(tab=>!tab.hidden).map(tab=>[...panes].find(([,entry])=>entry.tab===tab)?.[0]).filter(Boolean),at=keys.findIndex(key=>panes.get(key).tab===event.target.closest('[role=tab]')),name=event.key==='Home'?keys[0]:event.key==='End'?keys.at(-1):keys[(at+(['ArrowLeft','ArrowUp'].includes(event.key)?-1:1)+keys.length)%keys.length];selectTab(name);panes.get(name).tab.focus();
    });
    setTab('inspector',false);

    function cancel() {
      if(timer!==null){win.clearTimeout(timer);timer=null;}
      for(const request of requests)request.abort(); requests.clear();
      generation++; txGeneration++; pageGeneration++;
    }
    async function api(path, data, ticket, scope, signal) {
      const Controller=win.AbortController || AbortController, controller=new Controller(); requests.add(controller);if(scope==='transaction')txRequests.add(controller);
      const abort=()=>controller.abort();if(signal?.aborted)controller.abort();else signal?.addEventListener('abort',abort,{once:true});
      let timedOut=false;
      const timeout=win.setTimeout(()=>{timedOut=true;controller.abort();},90000);
      try {
        const options={signal:controller.signal,credentials:'same-origin'};
        if(data!==undefined){options.method='POST';options.headers={'Content-Type':'application/json'};options.body=JSON.stringify(data);}
        const response=await win.fetch(path,options);
        let value; try { value=await response.json(); } catch { throw Error('Gateway returned an unreadable response. Please retry.'); }
        if(dead || ticket!==generation)throw new DOMException('Superseded selection','AbortError');
        if(!response.ok)throw Error(value.error || response.statusText || 'The requested data is unavailable.');
        return value;
      } catch(error) {
        if(timedOut && current(ticket))throw Error('This block request took too long. Check your Bitcoin connection and retry.');
        throw error;
      } finally {win.clearTimeout(timeout);signal?.removeEventListener('abort',abort);requests.delete(controller);txRequests.delete(controller);}
    }
    const current = ticket => !dead && ticket===generation;
    function linkedPosition(value,kind){
      const match=String(value||'').match(kind==='input'?/^i(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/:/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/);
      if(!match||!match.slice(1).every(part=>validHeight(Number(part))))return null;
      return {kind,height:Number(match[3]),txIndex:Number(match[2]),[kind==='input'?'inputIndex':'outputIndex']:Number(match[1]),address:value+'.bitcoin'};
    }
    function showPreviousPosition(article,value){
      if(!['header_anchored','consensus_validated'].includes(value?.verification_state)&&value?.previous_output_verified!==true)return;
      const target=linkedPosition(value.previous_output,'output');if(!target)return;
      let line=article.querySelector('[data-original-output]');if(!line){line=element('p',undefined,'mono');line.dataset.originalOutput='';article.insertBefore(line,article.querySelector('.io-actions')||article.querySelector('details'));}
      const link=element('button',value.previous_output,'text-button mono');link.type='button';link.setAttribute('aria-label','Open original output '+value.previous_output);link.onclick=()=>{onNavigateIntent?.(target);navigate(target.address).catch(error=>notify?.(error.message,true));};line.replaceChildren(element('span','Original output · ','small muted'),link);
      const control=article.querySelector('[data-txio-direction="input"]');if(control)control.dataset.previousOutput=value.previous_output;
      article.querySelector('[data-native-prevout]')?.classList.add('small','muted');
    }
    function blank(message, state='idle', retry=false) {
      explorer.dataset.state=state;painter?.message(message,state);
      explorer.setAttribute('aria-busy',String(state==='loading'));
      explorer.replaceChildren();
      const box=element('div',undefined,'timeline-explorer-state'),title=element('h2',focused?'Block '+number(focused.height):'Details');
      const text=element('p',message,'small muted');text.setAttribute('role',state==='error'?'alert':'status');box.append(title,text);
      if(state==='loading')text.prepend(element('span',undefined,'loader'));
      if(retry){const button=element('button','Retry block');button.type='button';button.id='timeline-explorer-retry';button.addEventListener('click',()=>{if(focused){onNavigateIntent?.(focused);focus({...focused,immediate:true,refresh:true});}});box.append(button);}
      explorer.append(box); explorer.scrollTop=0;
    }
    blank('Select a block or move the playhead to explore its data.');

    function health(ok) {
      if(dead || available===Boolean(ok))return;
      available=Boolean(ok);if(resource!=='block'||focused?.locationOnly)return;cancel();loaded=null;pending=null;
      if(!available)blank('Local index status is unavailable. Block loading is paused until status recovers.','paused');
      else if(focused)loadBlock(focused,generation);
      else blank('Select a block or move the playhead to explore its data.');
    }

    let revealBlock=()=>{};
    function focus(value) {
      if(dead || !value || !validHeight(value.height))return;
      if(!value.refresh)revealBlock();
      activateResource('block');
      const next={index:String(value.index || 'blocks'),height:value.height};
      if(!value.preserveEntity)pendingEntity=null;
      if(!available) {
        cancel();focused=next;loaded=null;pending=null;
        blank('Local index status is unavailable. Block loading is paused until status recovers.','paused');
        return;
      }
      if(focused?.height===next.height && !focused.locationOnly && !value.refresh && !(value.immediate!==false && explorer.dataset.state==='error')) {
        focused=next;
        if(value.immediate!==false&&active!=='explorer'&&active!=='index')setTab('explorer',false);
        if(pending && value.immediate!==false){cancel();loaded=null;pending=null;loadBlock(next,generation);}
        else if(!value.preserveEntity&&(viewKind!=='block'||painter&&painter.state().kind!=='block-map')){
          cancel();pending=null;
          if(loaded?.block&&!loaded.block.synthetic){const block=loaded.block,map=loaded.map;renderBlock(block,loaded.elapsed,generation);if(map)painter?.block(map);else loadMap(block,generation);onEntity?.({kind:'block',height:block.height,address:block.height+'.bitcoin',resolved:true,metadata:metadata({kind:'block',height:block.height},block)});}
          else loadBlock(next,generation);
        }
        return;
      }
      cancel();focused=next;loaded=null;pending=next;
      if(active!=='index'&&(!explicitTab||value.immediate!==false))setTab('explorer',false);
      blank(value.immediate===false?'Move along the timeline; this block will load once the playhead settles.':'Loading from local sources first. Missing block data may be fetched from a connected Bitcoin provider.',value.immediate===false?'settling':'loading');
      if(value.immediate===false) {
        const ticket=generation;
        timer=win.setTimeout(()=>{timer=null;if(current(ticket)&&pending?.height===next.height)loadBlock(next,ticket);},1000);
      } else loadBlock(next,generation);
    }
    async function loadBlock(target,ticket) {
      if(!current(ticket)||!available)return;
      pending=null;
      blank('Loading from local sources first. Missing block data may be fetched from a connected Bitcoin provider.','loading');
      try {
        const result=await api('/api/v1/navigate',{address:target.height+'.bitcoin'},ticket);
        if(!current(ticket))return;
        const block=result?.resource?.block;
        if(!block || block.height!==target.height)throw Error('The selected block was not returned. Check the block height and Bitcoin provider, then retry.');
        loaded={block,elapsed:result.elapsed_ms};retain(blockRecords,block.height,block);renderBlock(block,result.elapsed_ms,ticket);loadMap(block,ticket);onEntity?.({kind:'block',height:block.height,address:block.height+'.bitcoin',resolved:true,metadata:metadata({kind:'block',height:block.height},block)});
      } catch(error) {if(current(ticket)&&error.name!=='AbortError')blank(error.message,'error',true);}
    }

    function renderBlock(block,elapsed,ticket) {
      if(!current(ticket))return;
      explorer.dataset.state='ready';explorer.dataset.resource='block';viewKind='block';
      explorer.setAttribute('aria-busy','false');
      explorer.innerHTML='<div class="timeline-explorer-content"><header class="timeline-explorer-heading"><div><div class="eyebrow">BLOCK DETAILS</div><h2>Block '+esc(number(block.height))+'</h2></div><button type="button" id="timeline-explorer-refresh">Refresh block</button></header>'+
        '<section class="panel timeline-explorer-summary"><div class="actions mb"><span class="badge" title="Verification state. Header anchoring is not full consensus validation.">'+esc(String(block.verification_state||'unknown').replaceAll('_',' '))+'</span><span class="badge">'+esc(sourceName(block.evidence?.bytes||block.source_network))+'</span>'+(Number.isFinite(elapsed)?'<span class="small muted">'+esc(number(elapsed))+' ms</span>':'')+'</div><div class="details-hash"><span>Block hash</span><code>'+esc(block.hash)+'</code><button type="button" id="details-copy-hash">Copy hash</button></div><div class="stats"><div class="stat"><strong>'+esc(number(block.transaction_count))+'</strong><span>transactions</span></div><div class="stat"><strong>'+esc(bytes(block.serialized_bytes))+'</strong><span>serialized size</span></div><div class="stat"><strong>'+esc(number(block.total_output_sats))+'</strong><span>total output sats</span></div></div>'+
        pairs([['Time',block.time_iso],['Source',block.source_peer],['Verifier receipt',block.verification?.verifier_version || 'Needs recheck']])+evidence(block)+
        '<details><summary>Block header and dimensions</summary>'+pairs([['Previous block',block.previous_block_hash],['Merkle root',block.merkle_root],['Version',block.version],['Difficulty bits',block.bits],['Nonce',block.nonce],['Weight',block.weight],['Virtual size',block.vsize],['Inputs',block.input_count],['Outputs',block.output_count]])+'</details></section>'+
        '<section class="panel timeline-explorer-transactions"><div class="section-head"><h3>Transactions ('+esc(number(block.transaction_count))+')</h3><span class="small muted">Original block order</span></div><div id="timeline-explorer-tx-table"></div><div class="actions mt"><button type="button" id="timeline-explorer-tx-prev" disabled>Previous</button><button type="button" id="timeline-explorer-tx-next">Next 40</button><span class="small muted" id="timeline-explorer-tx-page"></span></div><p id="timeline-explorer-page-error" class="small" role="alert" hidden></p></section>'+
        '<section id="timeline-explorer-tx-detail" class="timeline-explorer-transaction" hidden></section></div>';
      const copy=explorer.querySelector('#details-copy-hash');
      copy.onclick=async()=>{
        try{await win.navigator.clipboard.writeText(block.hash);copy.textContent='Copied';win.setTimeout(()=>{copy.textContent='Copy hash';},1600);}
        catch{const selection=win.getSelection(),range=doc.createRange();range.selectNodeContents(copy.previousElementSibling);selection.removeAllRanges();selection.addRange(range);copy.textContent='Hash selected';}
      };
      const miner=block.coinbase_message;if(miner){const section=element('section',undefined,'panel block-coinbase-message');section.append(element('h3','Coinbase miner message'),element('p',miner.text||'No printable text in the coinbase input.','mono'));const raw=element('details');raw.append(element('summary','Raw coinbase scriptSig'),element('pre',miner.hex||''));section.append(raw);if(miner.note)section.append(element('p',miner.note,'small muted'));explorer.querySelector('.timeline-explorer-summary')?.append(section);}
      explorer.scrollTop=0;
      explorer.querySelector('#timeline-explorer-refresh').onclick=()=>{onNavigateIntent?.(focused);focus({...focused,immediate:true,refresh:true});};
      let offset=0;
      const table=explorer.querySelector('#timeline-explorer-tx-table'),prev=explorer.querySelector('#timeline-explorer-tx-prev'),next=explorer.querySelector('#timeline-explorer-tx-next'),pageLabel=explorer.querySelector('#timeline-explorer-tx-page'),pageError=explorer.querySelector('#timeline-explorer-page-error');
      function renderPage(transactions,total,end) {
        table.innerHTML='<div class="table-wrap"><table><thead><tr><th>Index</th><th>Transaction</th><th>Output value</th><th></th></tr></thead><tbody>'+(transactions||[]).map(tx=>'<tr><td>'+esc(number(tx.index))+'</td><td class="mono">'+esc(short(tx.txid))+(tx.coinbase?' · coinbase':'')+'</td><td>'+esc(number(tx.output_sats))+' sats</td><td><button type="button" data-explorer-tx="'+esc(tx.index)+'">Inspect</button></td></tr>').join('')+'</tbody></table></div>';
        prev.disabled=offset===0;next.disabled=end>=total;pageLabel.textContent=total?(offset+1)+'–'+end+' of '+number(total):'No transactions';
        table.querySelectorAll('[data-explorer-tx]').forEach(button=>button.onclick=()=>{const index=Number(button.dataset.explorerTx);if(validHeight(index)){onNavigateIntent?.({kind:'transaction',height:block.height,txIndex:index});loadTransaction(index,block,ticket);}});
      }
      renderPage(block.transactions||[],Number(block.transaction_count)||0,Math.min(40,Number(block.transaction_count)||0));
      async function page(delta) {
        const pageTicket=++pageGeneration,target=Math.max(0,offset+delta);prev.disabled=true;next.disabled=true;pageError.hidden=true;
        try {
          const result=await api('/api/v1/block/transactions?block='+encodeURIComponent(block.hash)+'&start='+target,undefined,ticket);
          if(!current(ticket)||pageTicket!==pageGeneration)return;
          if(result.height!==block.height || result.hash!==block.hash)throw Error('Transaction page does not match the selected block. Refresh the block and retry.');
          offset=target;renderPage(result.transactions,result.total,result.next);
        } catch(error) {
          if(!current(ticket)||pageTicket!==pageGeneration||error.name==='AbortError')return;
          pageError.textContent=error.message;pageError.hidden=false;prev.disabled=offset===0;next.disabled=offset+40>=block.transaction_count;
        }
      }
      prev.onclick=()=>page(-40);next.onclick=()=>page(40);
      if(pendingEntity?.height===block.height&&validHeight(pendingEntity.txIndex))loadTransaction(pendingEntity.txIndex,block,ticket);
    }
    function evidence(block) {
      const record=block.evidence||{};
      return '<details><summary>Source, authority and verification</summary>'+pairs([['Locator',record.locator||block.locator_peer||'Not recorded'],['Bytes',sourceName(record.bytes||block.source_network)],['Byte provider',record.byte_provider||block.source_peer],['Chain authority',record.chain_authority||'Pending'],['Snapshot',validHeight(record.snapshot_height)?number(record.snapshot_height)+' · '+short(record.snapshot_hash):'Not yet anchored'],['Original byte source',record.original_bytes?sourceName(record.original_bytes):'Not recorded for a previous fetch'],['Original provider',record.original_provider||'Not recorded']])+'<details><summary>Technical verification receipt</summary><pre>'+esc(JSON.stringify({evidence:block.evidence,checks:block.verification},null,2))+'</pre></details></details>';
    }
    async function loadTransaction(index,block,ticket) {
      const detail=explorer.querySelector('#timeline-explorer-tx-detail');if(!detail)return;
      for(const request of txRequests)request.abort();txRequests.clear();
      const requestTicket=++txGeneration;viewKind='transaction';explorer.dataset.resource='transaction';painter?.message('Loading transaction '+number(index)+'…','loading');detail.hidden=false;detail.innerHTML='<p role="status"><span class="loader"></span>Loading transaction '+esc(number(index))+' in block '+esc(number(block.height))+'…</p>';
      try {
        // A block-position address resolves through its known block, never a standalone locator.
        const response=await api('/api/v1/navigate',{address:index+'.'+block.height+'.bitcoin'},ticket,'transaction');
        if(!current(ticket)||requestTicket!==txGeneration)return;
        const record=response?.resource?.transaction,tx=record?.transaction;
        if(!tx || record.height!==block.height || tx.index!==index || record.block_hash!==block.hash)throw Error('The transaction did not match the selected block. Refresh the block and retry.');
        retain(transactionRecords,block.height+':'+index,record);
        const selectedEntity=pendingEntity?.height===block.height&&pendingEntity.txIndex===index?{...pendingEntity}:{kind:'transaction',height:block.height,txIndex:index};
        renderTransaction(detail,record,block,ticket,requestTicket);
        onEntity?.({...selectedEntity,address:addressOf(selectedEntity),resolved:true,metadata:metadata(selectedEntity,record)});
      } catch(error) {
        if(!current(ticket)||requestTicket!==txGeneration||error.name==='AbortError')return;
        painter?.message(error.message,'error');detail.innerHTML='<p role="alert">'+esc(error.message)+'</p><button type="button">Retry transaction</button>';detail.querySelector('button').onclick=()=>{onNavigateIntent?.({kind:'transaction',height:block.height,txIndex:index});loadTransaction(index,block,ticket);};
      }
    }
    function destinationHTML(output){return esc(output.destination||output.address||output.type||'script');}
    function renderTransaction(detail,record,block,ticket,requestTicket) {
      const tx=record.transaction;viewKind='transaction';explorer.dataset.resource='transaction';retain(transactionRecords,block.height+':'+tx.index,record);if(viewport?.closest('#workspace-viewport'))viewport.closest('#workspace-viewport').dataset.resource='transaction';
      detail.innerHTML='<section class="panel"><div class="section-head"><h3>Transaction '+esc(number(tx.index))+'</h3><button type="button" id="timeline-explorer-close-tx">Close details</button></div><p class="small muted">Block '+esc(number(block.height))+' · '+esc(record.verification_state||'Unknown verification')+'</p><p class="mono">'+esc(tx.txid)+'</p><div class="actions"><button type="button" data-explorer-copy="'+esc(tx.txid)+'">Copy transaction ID</button><button type="button" id="timeline-explorer-flow">Show value flow</button></div><div id="timeline-explorer-flow-result" class="flow-box" hidden></div><p id="timeline-explorer-flow-note" class="small muted" role="status" hidden></p>'+pairs([['Version',tx.version],['Lock time',tx.lock_time],['Size',bytes(tx.size)],['Weight',tx.weight],['Virtual size',tx.vsize],['Segwit',tx.segwit?'Yes':'No'],['Coinbase',tx.coinbase?'Yes':'No']])+'</section><div class="io-grid"><section><div class="eyebrow">INPUTS · '+esc((tx.inputs||[]).length)+'</div>'+(tx.inputs||[]).map(input=>'<article class="io"><div class="io-title"><strong>Input '+esc(input.n)+'</strong><span class="muted">'+(input.coinbase?'Coinbase':'Previous output')+'</span></div><p class="mono">'+(input.coinbase?'Subsidy and block fees':esc(input.prev_txid+':'+input.prev_vout))+'</p>'+(!input.coinbase?'<button type="button" data-explorer-copy="'+esc(input.prev_txid+':'+input.prev_vout)+'">Copy previous outpoint</button>':'')+'<details><summary>Input evidence</summary><pre>'+esc(JSON.stringify(input,null,2))+'</pre></details></article>').join('')+'</section><section><div class="eyebrow">OUTPUTS · '+esc((tx.outputs||[]).length)+'</div>'+(tx.outputs||[]).map(output=>'<article class="io"><div class="io-title"><strong>Output '+esc(output.n)+'</strong><span>'+esc(number(output.value_sats))+' sats</span></div><p class="mono muted">'+(destinationHTML(output))+'</p><div class="io-actions"><button type="button" data-explorer-copy="'+esc(tx.txid+':'+output.n)+'">Copy outpoint</button></div><details><summary>Output evidence</summary><pre>'+esc(JSON.stringify(output,null,2))+'</pre></details></article>').join('')+'</section></div><details class="panel"><summary>Full transaction evidence</summary><pre>'+esc(JSON.stringify(tx,null,2))+'</pre></details>';
      detail.querySelector('#timeline-explorer-close-tx').textContent='Back to block';
      const sections=[...detail.querySelectorAll('.io-grid>section')];
      sections[0]?.querySelectorAll('.io').forEach((article,index)=>{const input=tx.inputs[index],position=element('p','Input position · i'+input.n+'.'+tx.index+'.'+block.height,'small mono muted');article.insertBefore(position,article.querySelector('p'));if(!input.coinbase){article.querySelector('p.mono:not(.small)')?.setAttribute('data-native-prevout','');showPreviousPosition(article,input);}});
      detail.querySelector('#timeline-explorer-close-tx').onclick=()=>{onNavigateIntent?.({kind:'block',height:block.height});txGeneration++;for(const request of txRequests)request.abort();txRequests.clear();if(!Number.isSafeInteger(block.transaction_count))return focus({...focused,immediate:true,refresh:true});detail.hidden=true;detail.replaceChildren();viewKind='block';explorer.dataset.resource='block';if(loaded?.map)painter?.block(loaded.map);else if(loaded?.block)loadMap(loaded.block,generation);onEntity?.({kind:'block',height:block.height,address:block.height+'.bitcoin',resolved:true,metadata:metadata({kind:'block',height:block.height},block)});};
      if(pendingEntity?.height===block.height&&pendingEntity.txIndex===tx.index){const value=pendingEntity;detail.dataset.focusKind=value.kind||'transaction';if(validHeight(value.inputIndex)){const articles=[...detail.querySelectorAll('.io-grid>section:first-child .io')];articles.find((item,index)=>tx.inputs[index]?.n===value.inputIndex)?.classList.add('focused');}if(validHeight(value.outputIndex)){const articles=[...detail.querySelectorAll('.io-grid>section:last-child .io')],output=articles.find((item,index)=>tx.outputs[index]?.n===value.outputIndex);output?.classList.add('focused');if(validHeight(value.satOffset))output?.append(element('p','Output-local sat offset: '+number(value.satOffset),'sat-focus'));}pendingEntity=null;}
      detail.querySelectorAll('[data-explorer-copy]').forEach(button=>button.onclick=async()=>{try{await win.navigator.clipboard.writeText(button.dataset.explorerCopy);notify?.('Copied to clipboard.');}catch{notify?.('Clipboard access is unavailable. Select the displayed text to copy it.',true);}});
      const flowButton=detail.querySelector('#timeline-explorer-flow'),flow=detail.querySelector('#timeline-explorer-flow-result'),flowNote=detail.querySelector('#timeline-explorer-flow-note');
      flowButton.onclick=async()=>{
        flowButton.disabled=true;flowButton.textContent='Resolving input values…';
        const initial={txid:tx.txid,inputs:(tx.inputs||[]).map(input=>({index:input.n,outpoint:input.coinbase?'Coinbase':input.prev_txid+':'+input.prev_vout,value:null,coinbase:input.coinbase})),outputs:tx.outputs||[],fee:null,note:'Output values are known from this transaction. Parent input values are being checked.'};painter?.flow(initial,{index:tx.index,height:block.height});flow.innerHTML=flowSVG(initial);flow.hidden=Boolean(painter);flowNote.hidden=false;flowNote.textContent=initial.note;
        try {
          const result=await api('/api/v1/flow',{txid:tx.txid,block_hash:block.hash,height:block.height},ticket,'transaction');
          if(!current(ticket)||requestTicket!==txGeneration)return;
          for(const input of result.inputs||[]){const article=[...sections[0]?.querySelectorAll('.io')||[]].find((item,index)=>tx.inputs[index]?.n===input.index);if(article)showPreviousPosition(article,input);}
          painter?.flow(result,{index:tx.index,height:block.height});flow.innerHTML=flowSVG(result);flow.hidden=Boolean(painter);flowNote.hidden=false;flowNote.textContent=result.note||'Unknown input values are not inferred.';
        } catch(error) {if(current(ticket)&&requestTicket===txGeneration&&error.name!=='AbortError'){painter?.message(error.message,'error');flowNote.hidden=false;flowNote.textContent=error.message;}}
        finally {if(current(ticket)&&requestTicket===txGeneration){flowButton.disabled=false;flowButton.textContent='Refresh value flow';}}
      };
      if(painter){flowButton.hidden=true;flowButton.onclick();}
      detail.dataset.txIndex=String(tx.index);
    }
    function flowSVG(data) {
      const ins=data.inputs||[],outs=data.outputs||[],count=Math.max(ins.length,outs.length,1),height=Math.min(1800,Math.max(230,count*45+60));
      const maximum=Math.max(1,...ins.map(input=>input.value||0),...outs.map(output=>output.value_sats||0)),row=(height-70)/count,thickness=value=>value==null?0:Math.max(value>0?2:0,Math.min(row*.75,50)*(value/maximum));
      let shapes='';
      ins.forEach((input,index)=>{const y=45+index*row;shapes+='<text x="8" y="'+(y-8)+'">vin '+index+' · '+esc(input.value==null?'unknown':number(input.value)+' sats')+'</text>';if(input.value!=null)shapes+='<path class="band" d="M 150 '+y+' C 235 '+y+', 235 '+height/2+', 320 '+height/2+'" stroke-width="'+thickness(input.value)+'"><title>'+esc(input.outpoint)+': '+esc(number(input.value))+' sats</title></path>';});
      outs.forEach((output,index)=>{const y=45+index*row;shapes+='<path class="band out-band" d="M 340 '+height/2+' C 420 '+height/2+', 420 '+y+', 500 '+y+'" stroke-width="'+thickness(output.value_sats)+'"><title>Output '+esc(output.n)+': '+esc(number(output.value_sats))+' sats</title></path><text x="505" y="'+(y-8)+'">vout '+esc(output.n)+' · '+esc(number(output.value_sats))+'</text>';});
      return '<svg viewBox="0 0 720 '+height+'" role="img" aria-label="Transaction input and output values, in original order"><rect x="318" y="'+(height/2-35)+'" width="24" height="70" rx="8" fill="#c4ef9a"/>'+shapes+'<text x="245" y="'+(height-10)+'">Fee: '+esc(data.fee==null?'not yet established':number(data.fee)+' sats')+'</text></svg>';
    }
    function teardown() {
      if(dead)return;cancel();dead=true;for(const handler of viewHandlers.values())handler.deactivate?.();painter?.teardown();cleanupFullscreen();
      if(panelControl)inspector.prepend(panelControl);
      while(inspector.firstChild)root.insertBefore(inspector.firstChild,paneHeading);
      fullscreenHost?.parentElement?.querySelector('#workspace-explorer-open')?.remove();
      paneHeading.remove();for(const {panel} of panes.values())panel.remove();root.classList.remove('timeline-tabbed-inspector');delete root.dataset.activePane;
    }
    function addToolPane(name,label,panel,options={}) {
      if(dead||panes.has(name)||resourcePanels.has(name))throw Error('Duplicate tool pane.');
      const tab=element('button',label);tab.type='button';tab.id='timeline-'+name+'-tab';tab.setAttribute('role','tab');tab.setAttribute('aria-controls',panel.id);tab.setAttribute('aria-selected','false');tab.tabIndex=-1;
      panel.setAttribute('role','tabpanel');panel.setAttribute('aria-labelledby',tab.id);panel.classList.add('timeline-explorer-panel');panel.hidden=true;tab.addEventListener('click',()=>selectTab(name));insertTab(tab,name);root.append(panel);panes.set(name,{panel,tab,onSelect:options.onSelect});return tab;
    }
    function addPane(name,label,panel) {
      if(dead||resourcePanels.has(name))throw Error('Duplicate resource details.');
      panel.setAttribute('role','tabpanel');panel.setAttribute('aria-labelledby',explorerTab.id);panel.classList.add('timeline-explorer-panel');panel.hidden=true;resourcePanels.set(name,panel);root.append(panel);return explorerTab;
    }
    function activateResource(name) {
      if(resource!==name){if(resource==='block')cancel();viewHandlers.get(resource)?.deactivate?.();resource=name;}
      if(active){explorer.hidden=active!=='explorer'||resource!=='block';for(const[key,panel]of resourcePanels)panel.hidden=active!=='explorer'||resource!==key;root.dataset.resource=resource;explorerTab.setAttribute('aria-controls',resourcePanels.get(resource)?.id||explorer.id);}
    }
    async function loadMap(block,ticket) {
      if(!painter||!current(ticket))return;
      try {
        const map=await api('/api/v1/index/block-map?block='+encodeURIComponent(block.hash),undefined,ticket);
        if(!current(ticket)||resource!=='block')return;
        if(map.height!==block.height||map.hash!==block.hash||(block.transaction_count>0&&map.total!==block.transaction_count))throw Error('The full transaction map does not match the selected block.');
        if(loaded)loaded.map=map;
        if(viewKind==='block')painter.block(map);
      }catch(error){if(current(ticket)&&error.name!=='AbortError'&&viewKind==='block')painter.message(error.message,'error');}
    }
    function explainHashLookup(query){
      if(!/^[0-9a-f]{64}(?:\.bitcoin)?$/i.test(query))return;
      const box=element('section',undefined,'panel timeline-hash-requirements');
      box.append(element('h3','Transaction hash lookup'),element('p','Enter the transaction position and block height, or use a configured provider that knows the block containing this transaction.'));
      if(window.GatewayCollectionBrowser){
        const search=element('button','Search saved transaction IDs');
        search.type='button';
        search.onclick=()=>window.dispatchEvent(new CustomEvent('gateway:collection-browser',{detail:{query:query.slice(0,64).toLowerCase(),txid:true}}));
        box.append(search);
        const saved=window.GatewayCollectionBrowser.findTransaction;
        if(saved){
          const ticket=generation,status=element('p','Checking saved transaction IDs…','small muted');
          status.setAttribute('role','status');box.append(status);
          saved(query.slice(0,64).toLowerCase(),path=>api(path,undefined,ticket),(n,total)=>{
            if(!current(ticket)||!box.isConnected)throw new DOMException('Superseded selection','AbortError');
            status.textContent='Checking saved transaction collections · '+n+' of '+total;
          }).then(result=>{
            if(!current(ticket)||!box.isConnected)return;
            status.textContent=window.GatewayCollectionBrowser.transactionSummary(result);
            for(const {row,sources} of result.positions){
              const jump=element('button','Block '+number(row.height)+' · Transaction '+number(row.tx_index));
              jump.type='button';
              jump.onclick=()=>{
                setTab('index');
                doc.dispatchEvent(new CustomEvent('gateway:table-position',{detail:{row:{height:row.height,block_hash:row.block_hash,txIndex:row.tx_index,kind:'transaction'}}}));
              };
              const group=element('div'),details=element('details');
              details.append(element('summary',sources.length+' saved source'+(sources.length===1?'':'s')));
              for(const s of sources)details.append(element('p',s.title+' · '+s.collection+' · Revision '+s.revision.slice(0,10)+' · '+s.coverage,'small muted'));
              const values=element('button','Saved values');
              values.type='button';
              values.onclick=()=>window.GatewayCollectionBrowser.openSavedPosition(row,sources);
              group.append(jump,values,details);box.append(group);
            }
          }).catch(()=>{if(current(ticket))status.textContent='Saved ranges could not be checked.'});
        }
      }
      explorer.append(box);
    }
    async function navigate(address,{blockHint,tableRow}={}) {
      const query=String(address||'').trim();if(!query||dead)return;
      activateResource('block');cancel();loaded=null;pendingEntity=null;focused=null;if(active!=='index')setTab('explorer',false);blank('Resolving the address through local sources and connected Bitcoin providers.','loading');const ticket=generation;
      try {
        const result=await api('/api/v1/navigate',{address:query},ticket);if(!current(ticket))return;const value=result.resource||{};
        if(tableRow?.block_hash&&(value.block?.hash||value.transaction?.block_hash)!==tableRow.block_hash)
          throw Error('The selected block changed. Refresh the table.');
        if(value.block||value.transaction)revealBlock();
        if(value.block){focused={height:value.block.height,index:'blocks'};loaded={block:value.block,elapsed:result.elapsed_ms};retain(blockRecords,value.block.height,value.block);renderBlock(value.block,result.elapsed_ms,ticket);loadMap(value.block,ticket);onEntity?.({fromTable:!!tableRow,kind:'block',height:value.block.height,address:value.coordinate||value.query||query,resolved:true,metadata:metadata({kind:'block',height:value.block.height},value.block)});}
        else if(value.transaction){
          const record=value.transaction,index=validHeight(record.tx_index)?record.tx_index:record.transaction?.index;
          if(record.resolution_state==='location_unknown')throw Error(record.note||'The transaction location is not known. A saved locator or containing block is required.');
          if(!validHeight(record.height)||!validHeight(index))throw Error(record.note||'The transaction location is not known. A saved locator or containing block is required.');
          if(record.resolution_state==='located_bytes_unavailable'){
            focused={height:record.height,index:'blocks',locationOnly:true};viewKind='transaction';explorer.dataset.resource='transaction';explorer.dataset.state='located_bytes_unavailable';explorer.setAttribute('aria-busy','false');
            const box=element('section',undefined,'panel'),heading=element('h2','Transaction '+number(index)),note=element('p',record.note||'The transaction location is known, but its block bytes are unavailable.','hint');note.setAttribute('role','status');box.append(heading,note);const fields=element('div');fields.innerHTML=pairs([['Transaction ID',record.txid],['Block height',number(record.height)],['Transaction position',number(index)],['Block hash',record.block_hash],['Locator source',record.locator_peer],['Verification',record.verification_state]]);box.append(fields);
            const retry=element('button','Fetch block and retry');retry.type='button';retry.id='timeline-explorer-retry';retry.onclick=()=>{onNavigateIntent?.({kind:'transaction',height:record.height,txIndex:index});navigate(query,{blockHint,tableRow});};box.append(retry);explorer.replaceChildren(box);painter?.message('Location known; block bytes unavailable. Retry when a Bitcoin provider has this block.','located_bytes_unavailable');onEntity?.({kind:'transaction',height:record.height,txIndex:index,address:value.coordinate||value.query||query,resolved:true});return record;
          }
          focused={height:record.height,index:'blocks'};const block={height:record.height,hash:record.block_hash,transaction_count:null,transactions:[]};loaded={block,elapsed:result.elapsed_ms};
          const nextEntity={fromTable:!!tableRow,height:record.height,txIndex:index,kind:value.focus_kind||'transaction',inputIndex:value.focus_kind==='input'?value.focus_index:undefined,outputIndex:['output','satpoint'].includes(value.focus_kind)?value.focus_index:undefined,satOffset:value.focus_offset};
          renderBlock(block,result.elapsed_ms,ticket);pendingEntity=nextEntity;
          if(record.transaction?.inputs&&record.transaction?.outputs){const detail=explorer.querySelector('#timeline-explorer-tx-detail');detail.hidden=false;renderTransaction(detail,record,block,ticket,++txGeneration);onEntity?.({...nextEntity,address:value.coordinate||value.query||query,resolved:true,metadata:metadata(nextEntity,record)});pendingEntity=null;}
          else loadTransaction(index,block,ticket);
          if(block.hash)loadMap(block,ticket);
        }else throw Error('This address did not resolve to a block or transaction.');
      }catch(error){if(current(ticket)&&error.name!=='AbortError'){blank(error.message,'error',Boolean(focused));explainHashLookup(query);}}
    }
    async function loadHierarchy(value,{signal}={}){
      if(dead||!validHeight(value?.height))throw Error('Choose a known block before zooming into its contents.');
      if(signal?.aborted)throw new DOMException('Superseded zoom','AbortError');const ticket=generation;
      if(value.kind==='block'){
        const result=await api('/api/v1/navigate',{address:value.height+'.bitcoin'},ticket,undefined,signal),block=result.resource?.block;
        if(!block||block.height!==value.height||!Number.isSafeInteger(block.transaction_count))throw Error('The block contents are not available.');
        const previous=blockRecords.get(value.height);if(previous?.hash&&block.hash!==previous.hash)for(const key of transactionRecords.keys())if(key.startsWith(value.height+':'))transactionRecords.delete(key);retain(blockRecords,value.height,block);
        if(signal?.aborted)throw new DOMException('Superseded zoom','AbortError');return metadata(value,block);
      }
      if(!validHeight(value.txIndex))throw Error('Choose a transaction before zooming into its outputs.');
      const response=await api('/api/v1/navigate',{address:value.txIndex+'.'+value.height+'.bitcoin'},ticket,undefined,signal),record=response.resource?.transaction;
      if(record?.height!==value.height||record.transaction?.index!==value.txIndex||!Array.isArray(record.transaction.outputs))throw Error('The transaction contents are not available.');retain(transactionRecords,value.height+':'+value.txIndex,record);
      if(signal?.aborted)throw new DOMException('Superseded zoom','AbortError');const result=metadata(value,record);if(result.count===null)throw Error('The output does not exist in this transaction.');return result;
    }
    const fullscreenHost=viewport?.closest('#workspace-viewport'),fullscreenButton=doc.getElementById('workspace-viewport-fullscreen');
    if (fullscreenHost && fullscreenButton) {
      const workspace = root.closest('.index-timeline');

      const close = element('button', '×', 'workspace-panel-control');
      close.id = 'workspace-explorer-close';
      close.title = 'Close Explorer';
      close.setAttribute('aria-label', close.title);
      const reopen = element('button');
      reopen.title = 'Open Explorer';
      reopen.setAttribute('aria-label', reopen.title);
      const arrow = element('span', '‹');
      arrow.setAttribute('aria-hidden','true');
      reopen.append(arrow,element('span','Explorer'));
      reopen.id = 'workspace-explorer-open';
      for (const button of [close, reopen]) {
        button.type = 'button';
        button.setAttribute('aria-controls', fullscreenHost.id);
      }
      fullscreenHost.append(close);
      fullscreenHost.after(reopen);
      function setClosed(closed,focusControl=true) {
        workspace.toggleAttribute('data-explorer-closed', closed);
        if(focusControl)(closed ? reopen : close).focus({preventScroll:true});
        win.dispatchEvent(new win.Event('gateway:timeline-layout'));
      }
      close.onclick = () => setClosed(true);
      reopen.onclick = () => setClosed(false);
      workspace.toggleAttribute('data-explorer-closed',true);
      revealBlock=()=>{if(workspace.hasAttribute('data-explorer-closed'))setClosed(false,false)};
    }
    const panelLayout=()=>fullscreenHost?.closest('.index-timeline')?.gatewayPanelLayout;
    const isFullscreen=()=>panelLayout()?.state()==='viewport'||doc.fullscreenElement===fullscreenHost||fullscreenHost?.classList.contains('fullscreen-fallback');
    const fullscreenState=()=>{if(fullscreenButton){fullscreenButton.setAttribute('aria-label',panelLayout()?(isFullscreen()?'Restore layout':'Maximize visualization'):(isFullscreen()?'Exit fullscreen':'Open viewport fullscreen'));fullscreenButton.setAttribute('aria-pressed',String(Boolean(isFullscreen())));fullscreenButton.title=panelLayout()?(isFullscreen()?'Restore layout (Backtick / Escape)':'Maximize visualization (Backtick)'):(isFullscreen()?'Exit fullscreen (Escape)':'Fullscreen viewport');}};
    const exitFullscreen=()=>{if(panelLayout()?.state()==='viewport')panelLayout().restore();fullscreenHost?.classList.remove('fullscreen-fallback');if(doc.fullscreenElement===fullscreenHost)doc.exitFullscreen?.().catch(()=>{});fullscreenState();};
    const fullscreenKey=event=>{if(panelLayout()||event.defaultPrevented||event.target?.closest?.('input,textarea,select,[contenteditable]:not([contenteditable="false"])'))return;if(event.key==='Escape'&&isFullscreen()){event.preventDefault();exitFullscreen();}};
    if(fullscreenButton&&fullscreenHost){fullscreenButton.onclick=async()=>{if(isFullscreen())return exitFullscreen();if(panelLayout()){panelLayout().toggle('viewport');fullscreenState();return;}try{if(!fullscreenHost.requestFullscreen)throw Error('Unavailable');await fullscreenHost.requestFullscreen();}catch{fullscreenHost.classList.add('fullscreen-fallback');}fullscreenState();};doc.addEventListener('keydown',fullscreenKey);doc.addEventListener('fullscreenchange',fullscreenState);win.addEventListener('gateway:panel-layout',fullscreenState);fullscreenState();}
    function cleanupFullscreen(){exitFullscreen();doc.removeEventListener('keydown',fullscreenKey);doc.removeEventListener('fullscreenchange',fullscreenState);win.removeEventListener('gateway:panel-layout',fullscreenState);if(fullscreenButton)fullscreenButton.onclick=null;}
    function entity(value){if(!validHeight(value?.height))return;onNavigateIntent?.(value);const saved=value;focus({...value,immediate:true,preserveEntity:true});pendingEntity=saved;if(loaded?.block.height===saved.height&&validHeight(saved.txIndex))loadTransaction(saved.txIndex,loaded.block,generation);}
    return {focus,entity,navigate,openTableRow:row=>navigate(addressOf(row),{tableRow:row}),loadHierarchy,health,teardown,addPane,addToolPane,activateResource,showResource:name=>{activateResource(name);setTab('explorer');},suspend:cancel,cancelResource:()=>{cancel();viewHandlers.get(resource)?.deactivate?.();},registerView:(name,handler)=>viewHandlers.set(name,handler),viewport:painter,setTab,state:()=>({active,resource,height:focused?.height,index:focused?.index,healthy:available,loading:explorer.dataset.state,loadedHeight:loaded?.block.height})};
  }
  return {mount};
})();
