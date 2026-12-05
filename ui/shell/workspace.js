'use strict';
// Workspace views use the same local APIs as the CLI. No network work starts
// from a status card; explicit actions retain their own engine authorization.
window.GatewayWorkspace = (() => {
 const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const num=v=>typeof v==='number'?v.toLocaleString('en-GB'):String(v??'unknown');
 const route=(address,label,primary=false)=>`<button class="${primary?'primary':'quiet'}" data-route="${esc(address)}">${esc(label)}</button>`;
 const hiddenIndex=value=>!['headers','blocks','block-height'].includes(typeof value==='string'?value:value?.index||value?.definition||value?.id);
 const visibleIndexText=value=>value;
 function visibleIndexStatus(value={}){
  const definitions=value.definitions||[],visible=row=>!hiddenIndex(row,definitions),job=row=>!row||!visible(row)?{}:{...row,error:visibleIndexText(row.error),waiting_reason:visibleIndexText(row.waiting_reason)};
  return {...value,definitions:definitions.filter(visible),instances:(value.instances||[]).filter(visible),live:(value.live||[]).filter(visible),jobs:(value.jobs||[]).filter(visible).map(job),job:job(value.job),errors:value.errors||[]};
 }
 function servingStatus(view){
  if(!view)return '';
  if(view.locked)return '<p class="small muted" data-bitcoin-serving-status><strong>Bitcoin serving is off in this version</strong></p>';
  const port=Number.isSafeInteger(view.listen_port)&&view.listen_port>0?view.listen_port:0;
  const text=view.enabled?'Bitcoin serving is on'+(port?' · port '+port:''):(view.error||view.requested)?'Bitcoin serving is unavailable':'Bitcoin serving is off';
  const note=view.enabled&&view.automatic_port?'The default port is busy, so Gateway chose an available port.':!view.enabled?String(view.error||''):'';
  return `<p class="small muted" data-bitcoin-serving-status><strong>${esc(text)}</strong>${note?' '+esc(note):''}</p>`;
 }
 // Keep labels stable while this shell is open, including refreshes and route
 // changes. Addresses are not written to browser storage. The sequence also
 // makes every alias distinct, even after the friendly words repeat.
 const peerAliases=new Map();
 function peerAlias(address){
  const key=String(address||'');
  if(!peerAliases.has(key)){
   const id=peerAliases.size+1;
   const colors=['Amber','Silver','Copper','Jade','Indigo','Golden','Coral','Azure'];
   const birds=['Finch','Wren','Robin','Heron','Swift','Owl','Lark','Crane'];
   peerAliases.set(key,{id,label:colors[(id-1)%colors.length]+' '+birds[Math.floor((id-1)/colors.length)%birds.length]+' '+String(id).padStart(2,'0')});
  }
  return peerAliases.get(key);
 }
 function jobCard(j={}){j=hiddenIndex(j)?{}:{...j,error:visibleIndexText(j.error)};return `<section class="panel current-work"><div><div class="eyebrow">${j.id?'LATEST INDEX JOB':'READY WHEN YOU ARE'}</div><h2>${j.id?esc(({'blocks':'Raw Blocks','headers':'Headers'})[j.index]||j.index)+' <span class="badge">'+esc(j.state)+'</span>':'No index job started'}</h2><p class="muted">${j.id?'Blocks '+num(j.from)+'–'+num(j.to)+' · new raw bodies follow Raw Blocks · '+(j.height>=j.from?'Committed through '+num(j.height):'No block committed yet'):'Choose a bounded range. Reviewing a plan does not fetch data.'}</p>${j.error?'<p class="small muted">'+esc(j.error)+'</p>':''}</div><div class="actions">${route('indexes.gateway',j.id?(j.state==='complete'?'Inspect results':'Review job & resume'):'Review a plan →',true)}</div></section>`;}
 function retentionCards(){return `<div class="grid two mb retention-cards"><section class="panel"><div class="eyebrow">RAW BLOCKS OFF</div><h3>Use new bodies temporarily</h3><p class="muted">Explorer and index requests can read verified block sources. Newly fetched bodies are discarded after use; existing saved data remains.</p></section><section class="panel"><div class="eyebrow">RAW BLOCKS ON</div><h3>Retain requested block bodies</h3><p class="muted">The same timeline control saves newly fetched bodies for browsing and indexing. Turning it on does not start a historical scan.</p></section></div><p class="small muted">Derived results, mandatory recovery facts and optional historical ranges have separate lifetimes. External Core files stay read-only.</p><div class="actions mb">${route('indexes.gateway','Manage the Raw Blocks track',true)}${route('settings.gateway','Privacy & serving settings')}</div>`;}
 async function home(v){const {root,api,heading,isCurrent,schedule}=v;
  root.innerHTML=heading('GATEWAY','What is live right now.','Resolve from the address bar. Maintain only what you choose.')+`
   <section id="home-state" class="panel home-state" aria-live="polite"><span class="loader"></span>Reading current state…</section>
   <div class="home-doorways grid two mt"><button class="tile" data-route="indexes.gateway"><span class="tile-symbol">▦</span><h3>Indexes</h3><p>What you have, what you keep live, and what you can get.</p><small>OPEN INDEXES →</small></button><button class="tile" data-route="peers.gateway"><span class="tile-symbol">⋈</span><h3>Peers</h3><p>Your connections and the data they can provide.</p><small>OPEN PEERS →</small></button></div>`;
  async function load(){try{const [rawIndexes,p,n]=await Promise.all([api('/api/v1/index/status'),api('/api/v1/settings'),api('/api/v1/network')]);if(!isCurrent())return;const ix=visibleIndexStatus(rawIndexes);
   const h=n.headers||{}, settings=p.settings||{}, live=(ix.live||[]).filter(x=>x.enabled), gateway=n.gateway_connected||0, bitcoin=n.connected||0;
   const headerState=h.header_state||'unknown';
   const headerFresh=headerState==='current'&&n.enabled===true&&bitcoin>0&&!settings.headers_paused&&!h.syncing&&!h.error;
   const suffix=Number.isFinite(h.header_height)&&h.header_height>=0?' · '+num(h.header_height):'';
   const headerText=headerFresh?'Headers caught up'+suffix:n.enabled===false?'Headers offline'+suffix:settings.headers_paused?'Headers paused'+suffix:headerState==='current'?'Header freshness unknown'+suffix:'Headers '+headerState.replaceAll('_',' ')+suffix;
   const liveCurrent=x=>x.state==='synced'&&x.tip_fresh===true&&x.lag_known===true&&x.lag===0;
   const liveText=live.length?live.map(x=>{const name=x.index==='blocks'?'Raw Blocks':'Headers';const state=liveCurrent(x)?'caught up':x.state==='synced'?'freshness unknown':String(x.state||'unknown').replaceAll('_',' ');return `${name} ${state}${x.lag_known&&x.lag>0?' · '+num(x.lag)+' blocks behind':''}`}).join(' · '):'Nothing is being maintained yet.';
   const job=ix.job||{}, issues=(ix.errors||[]).map(String);
   const text=`<div class="home-line"><span class="home-dot ${headerFresh?'ok':''}" aria-hidden="true"></span><strong>${esc(headerText)}</strong><small>${bitcoin?num(bitcoin)+' Bitcoin peer'+(bitcoin===1?'':'s')+' connected':'No Bitcoin peer currently connected'}</small></div><div class="home-line"><span class="home-dot ${live.length&&live.every(liveCurrent)?'ok':''}" aria-hidden="true"></span><strong>${esc(liveText)}</strong><small>${job.id?esc((job.index||'Index')+' job '+(job.state||'unknown')+(job.height>=0?' · through '+num(job.height):'')):'No index job running'}${job.error?'<br>'+esc(job.error):''}</small></div><div class="home-line"><span class="observatory-lock" aria-hidden="true">🔒</span><strong>Gateway peerhood is locked</strong><small>Bitcoin peers supply headers and blocks in this testing build. Additional peer features will be enabled separately.</small></div>${issues.length?'<p class="hint">'+esc(issues.join('; '))+'</p>':''}`;
   const state=root.querySelector('#home-state');if(state.innerHTML!==text)state.innerHTML=text;
  }catch(e){if(isCurrent())root.querySelector('#home-state').innerHTML=`<div class="home-line"><strong>Status unavailable</strong><small>${esc(e.message)}</small></div>`;}finally{if(isCurrent())schedule(load);}}
  await load();
 }
 // The peers endpoint also includes pending handshakes and outbound attempts.
 const established=x=>['connected','fetching','active','feature_negotiated'].includes(x.state);
 const peerNumber=x=>String(x.alias.id).padStart(2,'0');
 function peerChart(){
  return `<section id="connection-summary" class="panel" aria-labelledby="peer-count">
   <div id="peer-chart" role="group" aria-label="Bitcoin peer star chart" aria-describedby="peer-key">
    <div id="peer-sky">
     <svg class="peer-dial" width="240" height="240" pointer-events="none" viewBox="-140 -140 280 280" fill="none" stroke="currentColor" aria-hidden="true">
      <circle r="132"/><circle r="128" stroke-width="5" stroke-dasharray="0.8 5.9"/>
      <circle r="124" stroke-width="9" stroke-dasharray="1 31.46"/><circle r="115"/>
      <circle r="86" stroke-dasharray="2 4"/><circle r="54"/>
      <ellipse rx="124" ry="48" transform="rotate(-28)"/><ellipse rx="124" ry="48" transform="rotate(28)"/>
     </svg>
     <svg pointer-events="none" id="peer-links" width="100%" height="100%" aria-hidden="true"></svg>
     <button type="button" id="peer-switch" class="peer-hub" disabled><span class="peer-coin" aria-hidden="true"><span class="peer-face"><svg width="33" height="33" viewBox="0 0 40 40" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2"><path d="M7 35V19a13 13 0 1 1 26 0V35ZM12 30H28M15 26H25"/><path fill="currentColor" stroke="none" d="M20 9Q21 17 29 18Q21 19 20 26Q19 19 11 18Q19 17 20 9"/></svg>Gateway</span><span class="peer-face reverse"><b>₿</b>Core</span></span><span id="peer-provider" class="peer-sr">Gateway</span></button><span id="peer-switch-status" role="status" aria-live="polite"></span>
     <div id="peer-stars"></div>
    </div>
   </div>
   <div class="peer-readout">
    
    <h2 id="peer-count" aria-live="polite">Checking connections…</h2>
    <p id="peer-key" class="peer-sr"></p>
    <div id="peer-selection" aria-live="polite"></div>
    
   </div>
  </section>`;
 }
 // Retain observations only for the lifetime of the Peers view's document.
 const peerSkies=new Map();
 function starChart($,select){
  const stars=new Map(),sky=$('peer-sky');
  const motion=matchMedia('(prefers-reduced-motion: no-preference)');
  let layout='',provider='',history=new Map();
  const orbit=(angle,radius)=>({left:50+radius*Math.cos(angle)+'%',top:50+radius*Math.sin(angle)+'%'});
  function fly(button,from,to,outgoing){
   button.getAnimations().filter(a=>a.id==='peer-flight').forEach(a=>a.cancel());
   Object.assign(button.style,to);
   if(!motion.matches||!from)return;
   const mid=(key,bend)=>(parseFloat(from[key])+parseFloat(to[key]))/2+bend+'%';
   button.animate([from,{left:mid('left',2),top:mid('top',-1.6),filter:'brightness(2)'},to],
    {id:'peer-flight',duration:outgoing?820:680,delay:outgoing?210:0,fill:'backwards',easing:'cubic-bezier(.22,.7,.2,1)'});
  }
  function dissolve(line){
   if(!motion.matches)return;
   const dust=document.createElementNS(line.namespaceURI,'g');
   dust.setAttribute('fill','currentColor');
   const dx=parseFloat(line.getAttribute('x2'))-50,dy=parseFloat(line.getAttribute('y2'))-50;
   for(let i=0;i<14;i++){
    const dot=document.createElementNS(line.namespaceURI,'circle'),k=(i+4)/18;
    dot.setAttribute('cx',50+k*dx+'%');dot.setAttribute('cy',50+k*dy+'%');dot.setAttribute('r',i%3?1:1.7);
    dust.append(dot);
   }
   $('peer-links').append(dust);
   Array.from(dust.children).forEach((dot,i)=>dot.animate([{opacity:1},{opacity:0,transform:'translate('+Math.cos(i*4)*9+'px,'+(-5+Math.sin(i*3)*10)+'px)'}],
    {duration:370,delay:i*16,fill:'forwards'}));
   setTimeout(()=>dust.remove(),650);
  }
  function update(peers,source,unavailable){
   if(provider!==source||unavailable){
    provider=source;layout='';stars.clear();$('peer-stars').replaceChildren();$('peer-links').replaceChildren();
   }
   if(!peerSkies.has(source))peerSkies.set(source,{last:new Map(),history:new Map()});
   const state=peerSkies.get(source);
   history=state.history;
   if(unavailable)return;

   const live=peers.filter(established).sort((a,b)=>a.alias.id-b.alias.id);
   const now=Date.now();
   const current=new Map(live.map(x=>[x.alias.id,{alias:x.alias,direction:x.direction,bytes_received:x.bytes_received,bytes_sent:x.bytes_sent,lastSeen:now}]));
   for(const id of current.keys())history.delete(id);
   for(const [id,x] of state.last){
    if(current.has(id))continue;
    if(history.size>=18)history.delete(history.keys().next().value);
    const occupied=new Set([...history.values()].map(item=>item.slot));
    let slot=Math.round((stars.get(id)?.angle??id)*18/(2*Math.PI)+18)%18;
    while(occupied.has(slot))slot=(slot+1)%18;
    history.set(id,{...x,slot,state:'disconnected'});
   }
   state.last=current;
   const next=Array.from(current.keys()).join(',')+'|'+Array.from(history.keys()).join(',');
   if(next!==layout){
    layout=next;
    let bursts=0;
    for(const [id,star] of stars){
     if(current.has(id))continue;
     const past=history.get(id);
     if(star.line){
      if(past&&bursts++<6)dissolve(star.line);
      star.line.remove();star.line=null;
     }
     if(!past){star.button.remove();stars.delete(id)}
    }
    for(const [id,past] of history){
     let star=stars.get(id);
     if(!star){
      const button=document.createElement('button');
      button.type='button';button.setAttribute('aria-controls','peer-selection');
      button.onclick=()=>{ $('peer-drawer').open=false;select(button.getAttribute('aria-pressed')==='true'?null:id) };
      $('peer-stars').append(button);stars.set(id,star={button});
     }
     const {button}=star;
     if(button.hasAttribute('data-peer-history'))continue;
     const from=button.style.left?{left:button.style.left,top:button.style.top}:null;
     delete button.dataset.peerStar;button.dataset.peerHistory=id;
     button.classList.remove('is-receiving');
     button.title=past.alias.label+' · Last seen '+new Date(past.lastSeen).toLocaleTimeString();
     button.setAttribute('aria-label',button.title);
     fly(button,from,orbit(past.slot*Math.PI/9,46.5),true);
    }
    // Pack larger sets into concentric rings, keeping targets apart and
    // offsetting successive rings so the spokes remain distinguishable.
    const count=live.length,rings=Math.ceil(count/18),height=280+Math.max(0,rings-1)*66;
    sky.style.setProperty('--dial-size',height+'px');
    sky.dataset.labels=count<=8?'names':count<=16?'numbers':'none';
    live.forEach((x,i)=>{
     const {id,label}=x.alias;
     const previous=stars.get(id),arriving=!previous?.line;
     const from=previous?{left:previous.button.style.left,top:previous.button.style.top}:null;
     if(arriving){
      const button=previous?.button||document.createElement('button');
      delete button.dataset.peerHistory;
      button.type='button';button.dataset.peerStar=id;
      button.setAttribute('aria-controls','peer-selection');
      button.setAttribute('aria-label','Inspect '+label);button.title=label;
      button.innerHTML=`<span aria-hidden="true"><span class="peer-name">${esc(label.slice(0,label.lastIndexOf(' ')))} </span>${peerNumber(x)}</span>`;
      button.onclick=()=>{ $('peer-drawer').open=false;select(button.getAttribute('aria-pressed')==='true'?null:id) };
      button.onanimationend=e=>{if(e.animationName==='peer-receive')button.classList.remove('is-receiving')};
      const line=document.createElementNS('http://www.w3.org/2000/svg','line');
      line.setAttribute('pathLength','1');
      line.dataset.peerLink=id;line.setAttribute('x1','50%');line.setAttribute('y1','50%');
      $('peer-stars').append(button);$('peer-links').append(line);
      stars.set(id,{button,line});
     }
     const {button,line}=stars.get(id),ring=Math.floor(i/18);
     const size=Math.min(18,count-18*ring),angle=(i%18+ring*.38)*2*Math.PI/size-Math.PI/2;
     const radius=(102+ring*33)*100/height;
     const left=(50+radius*Math.cos(angle))+'%',top=(50+radius*Math.sin(angle))+'%';
     // Match each spoke to its star. The small movement of the inner end stays under the hub.
     for(const node of [button,line]){
      node.style.setProperty('--drift-time',(7+id%5*.8)+'s');
      node.style.setProperty('--drift-phase',-(id*2.37%7)+'s');
      node.style.setProperty('--drift-x',((id%2?1:-1)*(count>16?2:4))+'px');
     }
     stars.get(id).angle=angle;
     if(arriving)fly(button,from||orbit(angle-.26,53),{left,top},false);
     else Object.assign(button.style,{left,top});
     line.setAttribute('x2',left);line.setAttribute('y2',top);
    });
   }
   for(const x of live){
    const star=stars.get(x.alias.id);
    const received=star.connected===x.connected&&Number.isFinite(star.bytes)&&Number.isFinite(x.bytes_received)&&x.bytes_received>star.bytes;
    star.button.classList.toggle('is-receiving',received);
    star.connected=x.connected;star.bytes=x.bytes_received;
   }
   for(const [id,past] of history){
    stars.get(id).button.style.setProperty('--memory',Math.max(.38,.88-(now-past.lastSeen)/120000));
   }
   const count=live.length+' Bitcoin peer'+(live.length===1?'':'s')+' connected'+(history.size?' · '+history.size+' recent':'');
   if($('peer-count').textContent!==count)$('peer-count').textContent=count;
   $('peer-key').textContent=live.length?'Select a star to inspect a peer. A pulse marks data received since the last check.':peers.length?'Stars appear as Bitcoin connections finish opening.':'Each Bitcoin peer appears as a star when it connects.';
  }
  function highlight(selected){
   for(const [id,{button,line}] of stars){
    button.setAttribute('aria-pressed',String(id===selected));if(line)line.dataset.selected=id===selected;
   }
  }
  return {update,highlight,past:id=>history.get(id)};
 }
 async function connections(v){const {root,api,heading,isCurrent,schedule,notice}=v;
  root.innerHTML='<div class="peer-atlas"><h1 class="peer-sr">Bitcoin connections.</h1>'+peerChart()+`
   <details id="peer-drawer"><summary>Connections</summary><div id="peer-data"><section class="panel">
    <div class="peer-heading"><h2 id="peer-list-title">Connections</h2><button id="refresh-peers" type="button">Retry Bitcoin connections</button></div>
    <div id="peer-list" hidden><p class="small muted">Select a row to inspect a peer. Select its alias to show or hide the address. Aliases last until you reload Gateway.</p>
     <div class="table-wrap"><table aria-labelledby="peer-list-title"><thead><tr><th>Peer / route</th><th>State</th><th>Protocols</th><th>Action</th></tr></thead><tbody id="peer-rows"></tbody></table></div>
    </div>
    <div id="peer-empty" hidden><h3>No active connections</h3><p class="small muted">Check that outbound Bitcoin connections are enabled in Settings. Local data remains available offline.</p></div>
    <div id="peer-listener"></div><p id="peer-failures" class="hint" hidden>Some connection attempts failed. Open connection details below for more information.</p>
    <details id="peer-diagnostics"><summary>Connection details (includes addresses)</summary><p class="small muted">Core manages its own connections.</p><pre id="peer-log"></pre></details>
   </section></div>
   </details></div>`;
  const $=id=>root.querySelector('#'+id);
  const revealed=new Set(),chart=starChart($,select);
  let peers=[],selected=null,lastRows='',request=0,core=false,switching=false;
  const hub=$('peer-switch'),feedback=$('peer-switch-status');
  const wait=ms=>new Promise(resolve=>setTimeout(resolve,ms));
  let clearMessage;
  function showProvider(){
   hub.disabled=false;
   hub.classList.toggle('show-core',core);
   $('peer-provider').textContent=core?'Core':'Gateway';
   hub.title=core?'Switch to Gateway for direct Bitcoin connections':'Switch to Bitcoin Core via RPC';
   hub.setAttribute('aria-label',$('peer-provider').textContent+'. '+hub.title);
  }
  hub.onclick=async()=>{
   if(switching||!isCurrent())return;
   const target=!core;
   switching=true;request++;clearTimeout(clearMessage);
   hub.setAttribute('aria-busy','true');
   hub.classList.toggle('show-core',target);
   feedback.textContent=target?'Checking Bitcoin Core…':'Switching to Gateway…';
   const turn=wait(matchMedia('(prefers-reduced-motion: reduce)').matches?0:430);
   try{
    await api('/api/v1/peers',{action:target?'use-core':'use-gateway'});
    await turn;
    if(!isCurrent())return;
    feedback.textContent='';
    core=target;revealed.clear();selected=null;showProvider();
   }catch{
    await turn;
    if(!isCurrent())return;
    feedback.textContent=target?'Core unavailable · staying with Gateway':'Could not switch · staying with Core';
    hub.classList.add('rejected');
    await wait(620);
    hub.classList.toggle('show-core',core);
    await wait(400);hub.classList.remove('rejected');
    clearMessage=setTimeout(()=>{feedback.textContent=''},3000);
   }finally{
    switching=false;hub.removeAttribute('aria-busy');
    if(isCurrent())await load();
   }
  };
  function corePeer(x){
   return {address:x.addr,alias:peerAlias('core:'+x.addr),connected:x.conntime,
    direction:x.inbound?'inbound':'outbound',state:'connected',bytes_received:x.bytesrecv,bytes_sent:x.bytessent,
    protocols:['Bitcoin P2P',x.transport_protocol_type].filter(Boolean)};
  }
  function select(id){
   const x=chart.past(id)||peers.find(peer=>peer.alias.id===id);
   selected=x?.alias.id??null;
   chart.highlight(selected);
   for(const row of $('peer-rows').rows){
    const active=Number(row.dataset.peerRow)===selected;
    row.dataset.selected=active;
    row.querySelector('[data-peer-select]').setAttribute('aria-pressed',String(active));
   }
   const bytes=value=>Number.isFinite(value)?num(value)+' B':'Unavailable';
   const detail=x?`<button type="button" class="quiet peer-close" aria-label="Close peer details">×</button><h3>${esc(x.alias.label)}</h3><p class="small">${esc([x.direction,x.state].filter(Boolean).join(' · ').replaceAll('_',' '))}</p>
    ${x.lastSeen?'<p class="small">Last seen '+esc(new Date(x.lastSeen).toLocaleString())+'</p>':''}
    <dl><dt>Received</dt><dd>${bytes(x.bytes_received)}</dd><dt>Sent</dt><dd>${bytes(x.bytes_sent)}</dd></dl>`:'';
   if($('peer-selection').innerHTML!==detail)$('peer-selection').innerHTML=detail;
  }
  $('peer-selection').onclick=e=>{if(e.target.closest('.peer-close')){const id=selected;select(null);root.querySelector('[data-peer-star="'+id+'"],[data-peer-history="'+id+'"]')?.focus({preventScroll:true})}};
  $('peer-drawer').ontoggle=()=>{if($('peer-drawer').open)select(null)};
  root.onkeydown=e=>{if(e.key==='Escape'){select(null);$('peer-drawer').open=false}};
  function updateTable(){
   const rows=peers.map(x=>{
    const {id,label}=x.alias,show=revealed.has(x.address);
    return `<tr data-peer-row="${id}"><td>
     <button type="button" id="peer-select-${id}" data-peer-select="${id}" aria-controls="peer-selection" aria-label="Inspect ${esc(label)} in chart">${peerNumber(x)}</button>
     <button type="button" class="quiet" id="peer-alias-${id}" data-peer-alias="${id}" aria-expanded="${show}" aria-controls="peer-address-${id}" aria-label="${show?'Hide':'Show'} address for ${esc(label)}">${esc(label)}</button>
     <span id="peer-address-${id}" class="block mono" ${show?'':'hidden'}>${esc(x.address)}</span><small class="block muted">${esc((x.discovery_source||x.direction||'inbound').replaceAll('_',' '))}</small>
     </td><td>${esc(x.state)}</td><td>${esc((x.protocols||[]).join(', ')||'Connecting')}</td><td>${core?'Managed by Core':`<button type="button" id="peer-disconnect-${id}" data-disconnect="${id}" aria-label="Disconnect ${esc(label)}">Disconnect</button>`}</td></tr>`;
   }).join('');
   if(rows===lastRows)return;
   lastRows=rows;
   const focus=root.ownerDocument.activeElement;
   const focusID=$('peer-rows').contains(focus)?focus.id:'';
   $('peer-rows').innerHTML=rows;
   for(const x of peers){
    const id=x.alias.id,button=$('peer-alias-'+id),row=button.closest('tr');
    row.onclick=e=>{
     if(e.target.closest('[data-disconnect]'))return;
     if(e.target===button){
      if(revealed.has(x.address))revealed.delete(x.address);else revealed.add(x.address);
      updateTable();
     }
     select(id);
    };
    if(!core)$('peer-disconnect-'+id).onclick=()=>act(()=>api('/api/v1/peers',{action:'disconnect',address:x.address}));
   }
   if(focusID)$(focusID)?.focus({preventScroll:true});
  }
  async function load(){
   if(switching)return;
   const ticket=++request;
   try{
    const p=await api('/api/v1/peers?core=1');if(!isCurrent()||ticket!==request)return;
    const n=p.network||{};
    const useCore=p.peer_provider==='core';
    if(core!==useCore){revealed.clear();selected=null;core=useCore}
    showProvider();
    $('peer-diagnostics').querySelector('summary').textContent=core?'Bitcoin Core connections (includes addresses)':'Connection details and recent attempts (includes addresses)';
    $('peer-chart').setAttribute('aria-label','Bitcoin peers connected through '+(core?'Core':'Gateway'));
    hub.classList.toggle('unreachable',core&&!!p.core_error);
    $('refresh-peers').textContent=core?'Refresh Core peers':'Retry Bitcoin connections';
    $('peer-empty').querySelector('h3').textContent=core&&p.core_error?'Core peers unavailable':'No active connections';
    $('peer-empty').querySelector('p').textContent=core?(p.core_error?'Check that Bitcoin Core is running and RPC is enabled in Settings.':'Bitcoin Core reports no connected peers.'):'Check that outbound Bitcoin connections are enabled in Settings. Local data remains available offline.';
    peers=core?(p.core_error?[]:(p.core_peers||[]).filter(x=>x.addr).map(corePeer)):(p.connections||[]).map(x=>({...x,alias:peerAlias(x.address)}));
    for(const address of revealed)if(!peers.some(x=>x.address===address))revealed.delete(address);
    const wasLive=selected!==null&&!chart.past(selected);
    chart.update(peers,core?'core':'gateway',core&&!!p.core_error);
    if(wasLive&&chart.past(selected))selected=null;
    if(core&&p.core_error){
     $('peer-count').textContent='Core RPC unavailable';
     $('peer-key').textContent='Live peer information requires a connection to Bitcoin Core.';
    }else if(core&&!peers.length)$('peer-key').textContent='Stars appear as Bitcoin Core connects to peers.';
    if(!core&&p.peer_network_disabled&&!peers.length)$('peer-count').textContent='Bitcoin connections off';
    $('peer-listener').innerHTML=core?'':servingStatus(p.listener);
    $('peer-list').hidden=!peers.length;$('peer-empty').hidden=!!peers.length;
    $('peer-failures').hidden=core||!n.bootstrap_error;
    const log=JSON.stringify(core?{core_peers:p.core_peers||[],core_error:p.core_error||''}:{bootstrap_error:n.bootstrap_error||'',recent:n.recent||[],core_peers:p.core_peers||[],core_error:p.core_error||''},null,2);
    if($('peer-log').textContent!==log)$('peer-log').textContent=log;
    updateTable();select(selected);
   }catch(e){if(isCurrent()&&ticket===request)notice(e.message,true)}finally{if(isCurrent()&&ticket===request)schedule(load)}
  }
  async function act(fn){try{await fn();if(isCurrent())await load()}catch(e){if(isCurrent())notice(e.message,true)}}
  $('refresh-peers').onclick=()=>core?load():act(()=>api('/api/v1/peers',{action:'refresh'}));await load();
 }
 function organizeSettings(root){
  const body=root.querySelector('#settings-body'),form=body?.querySelector('#settings-form');if(!form)return;
  const groups=[...form.querySelectorAll(':scope > section'),...body.querySelectorAll(':scope > section')];
  const labels=['Data providers','Privacy & storage','Browser access','Desktop integration','Updates'];
  const nav=document.createElement('nav');nav.className='settings-sections';nav.setAttribute('aria-label','Settings sections');
  const select=i=>{groups.forEach((g,n)=>g.hidden=n!==i);form.hidden=i>=2;[...nav.children].forEach((b,n)=>b.setAttribute('aria-pressed',String(n===i)))};
  groups.forEach((g,i)=>{const b=document.createElement('button');b.type='button';b.textContent=labels[i]||'Advanced';if(g.dataset.settingsSection)b.dataset.settingsSection=g.dataset.settingsSection;b.onclick=()=>select(i);nav.appendChild(b)});
  body.prepend(nav);select(0);
 }
 return {home,connections,jobCard,visibleIndexStatus,retentionCards,organizeSettings,servingStatus};
})();
