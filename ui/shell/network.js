'use strict';
(() => {
 const $=id=>document.getElementById(id), esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])), num=v=>Number.isFinite(v)?v.toLocaleString('en-GB'):'unknown';
 const titles=['Your Bitcoin connection','Storage folders','Base recipe','Start at sign-in','Browser companion','Enter Gateway'];
 const captions=['Source','Folder','Scan','Startup','Browser','Enter'];
 // Older profiles persist three coarse milestones. Keep the active instrument
 // within a milestone for this tab without changing the installer schema.
 const flowStages=[0,0,2,1,1,1];
 let core=false,recipe=null;
 const mobile=JSON.parse($('gateway-bootstrap')?.textContent||'{}').mobile===true;
 const steps=()=>mobile?[0,1,2,3,5]:[0,1,2,3,4,5];
 const event=(type,detail)=>window.dispatchEvent(new CustomEvent(type,{detail}));
 const embeddedPanel=document.body.classList.contains('workspace-service-document');
 let readinessTimer;
 let snapshot=null,network=null,indexStatus=null,stage=0,working=false,previousFocus=null,readinessOwner=null,routingFailure=false;
 async function api(path,body){const ctl=new AbortController(),timer=path.endsWith('/folder')?null:setTimeout(()=>ctl.abort(),body?.action==='browser-routing'?120000:15000);try{const r=await fetch(path,{signal:ctl.signal,...(body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)})});const v=await r.json();if(!r.ok)throw Error(v.error||r.statusText);return v}finally{clearTimeout(timer)}}
 function error(e){$('setup-error').textContent=e.message||String(e);$('setup-error').hidden=false;}
 let navigating=false,afterMove=null;
 function readyControls(){
  const locked=working&&!navigating;
  $('setup-next').disabled=working||routingFailure; $('setup-index').inert=locked||routingFailure;
  $('setup-body').inert=locked;
  $('gateway-setup').setAttribute('aria-busy',String(working));
  if($('setup-enter'))$('setup-enter').disabled=locked||routingFailure;
  if($('setup-companion'))$('setup-companion').inert=locked;
  if($('setup-routing'))$('setup-routing').disabled=working||snapshot.portable_preview===true||snapshot.system?.supported===false;
 }
 // Saving the previous choice must not swallow clicks on the new instrument.
 // Direct toggles stay live. Serialize actions requiring their own API calls.
 async function task(fn,moving=false){
  if(working){if(navigating&&!afterMove)afterMove=()=>task(fn,moving);return}
  navigating=moving;working=true;$('setup-error').hidden=true;readyControls();
  try{await fn()}catch(e){afterMove=null;error(e)}
  finally{
   const queued=afterMove;afterMove=null;navigating=false;working=false;readyControls();
   if(queued)await queued();
  }
 }
 const checked=(id,label,value,note='')=>`<label class="check"><input type="checkbox" id="${id}" ${value?'checked':''}><span>${esc(label)}${note?`<small>${esc(note)}</small>`:''}</span></label>`;
 const field=(id,label,value,type='text')=>`<label class="field" for="${id}">${esc(label)}<input id="${id}" type="${type}" value="${esc(value??'')}"></label>`;
 const devMode=()=>sessionStorage.getItem('gateway.dev_mode')==='1';
 function headerSummary(n,behind){
  const h=n.headers||{};
  if(h.header_state!=='current')return h.header_state||'starting';
  // The last observation can outlive its peer or a change in sync policy.
  if(n.enabled===false)return 'offline';
  if(n.headers_user_paused)return 'paused';
  if(h.error)return 'error';
  if(h.syncing)return 'syncing';
  if(behind)return 'behind';
  return n.enabled===true&&n.connected>0?'current':'freshness unknown';
 }
 function renderNetwork(n){
  network=n;const h=n.headers||{};
  const warning=$('header-warning'),behind=Number.isFinite(h.header_target_height)&&Number.isFinite(h.header_height)&&h.header_target_height>h.header_height;
  setText($('network-summary'),`${n.enabled===false?'Outbound offline':'Bitcoin: '+num(n.connected||0)+' connections'} · Headers: ${headerSummary(n,behind)}${indexStatus?' · '+num(indexStatus.localIndexes)+' local indexes · '+num(indexStatus.following)+' following new blocks':''}`);
  if(warning)warning.hidden=!behind;
  const paused=n.headers_user_paused||(h.header_state==='paused'&&n.enabled!==false);setText($('headers-pause'),paused?'Resume headers':'Pause headers');$('headers-pause').dataset.action=paused?'resume':'pause';
  const technical=devMode()?n:{enabled:n.enabled,bitcoin_connected:n.connected,gateway_connected:n.gateway_connected,headers:h};
  setText($('network-technical'),JSON.stringify(technical,null,2));
  const speed=h.header_speed>0?`${num(Math.round(h.header_speed))} headers/s · `:'';
  setText($('header-progress'),`${speed}${h.header_source?'Source '+h.header_source:'No header source yet'} · ${h.header_target_height>0?'peer target estimate '+num(h.header_target_height):'target estimate unavailable'}${h.header_bootstrap_state?' · bundled baseline '+h.header_bootstrap_state:''}${h.header_last_progress?' · last progress '+new Date(h.header_last_progress).toLocaleTimeString():''}`);
 }
 async function refreshReadiness(){
  // A successful routing change or a reopened dialog owns a new snapshot.
  const owner=snapshot;
  const current=()=>owner===snapshot&&!working&&stage===4&&$('gateway-setup').open&&$('companion-options')?.hidden===false;
  if(!owner||readinessOwner===owner||!current())return;
  readinessOwner=owner;
  try{
   const fresh=await api('/api/v1/setup');
   if(!current())return;
   snapshot={...owner,browser:fresh.browser,system:fresh.system,native_host_registered:fresh.native_host_registered,
    progress:{...owner.progress,navigation_at:fresh.progress.navigation_at,navigation_address:fresh.progress.navigation_address}};
   renderBrowserState();
  }catch(e){
   if(current())setText($('setup-browser-state'),'Readiness unavailable: '+e.message);
  }finally{
   if(readinessOwner===owner)readinessOwner=null;
  }
 }
 function observeNetwork(n){window.GatewayNetworkSnapshot={value:n,observedAt:Date.now()};window.dispatchEvent(new Event('gateway:network-status'));renderNetwork(n);}
 async function poll(){
  try{
   if(document.body.dataset.panelVisible==='false')return;
   observeNetwork(await api('/api/v1/network'));
   await refreshReadiness();
  }catch(e){
   // Keep the timestamped observation for consumers, but never repaint it as live.
   network=null;
   setText($('network-summary'),'Connection status unavailable');
   setText($('header-progress'),e.message);
   setText($('network-technical'),'');
   $('header-warning').hidden=true;
  }finally{setTimeout(poll,2500)}
 }
 function routingReady(){const sys=snapshot.system||{},installed=(snapshot.browser?.browsers||[]).filter(x=>x.installed);return !!sys.god_protocol&&!!sys.bitcoin_domain_rule&&installed.length>0&&installed.every(x=>x.native_registered)}
 function setText(node,text){if(node.textContent!==text)node.textContent=text}
 function renderBrowserState(){
  if(!snapshot||!$('setup-browser-state'))return;
  const b=snapshot.browser||{},sys=snapshot.system||{},p=snapshot.progress;
  const selected=$('setup-browser')?.value||p.browser,button=$('setup-routing'),disable=$('setup-disable-routing');
  const preview=snapshot.portable_preview===true;
  button.disabled=preview||working||sys.supported===false;
  disable.hidden=preview||!(sys.god_protocol||sys.bitcoin_domain_rule||(b.browsers||[]).some(x=>x.native_registered));
  disable.disabled=preview;
  if(preview){
   const section=button.closest('details');
   const guidance=snapshot.browser_routing_note||'For the isolated Companion trial, follow browser-companion/TESTING-PREVIEW.md beside this preview. Installed routing is unchanged.';
   setText(button,'Production routing is unavailable in this preview');
   setText($('setup-routing-state'),guidance);
   setText($('setup-browser-state'),'Use this preview’s separate Companion instructions and default profile. A real authenticated connection and displayed resource establish readiness.');
   if(section){setText(section.querySelector('summary'),'Preview companion');setText(section.querySelector('p'),guidance)}
  }else{
   const routed=routingReady(),registration=(b.browsers||[]).find(x=>x.id===selected);
   const delivered=p.navigation_at&&!p.navigation_at.startsWith('0001');
   setText(button,routed?'Repair Gateway browser routing':'Enable Gateway browser routing');
   setText($('setup-routing-state'),routed?'Native hosts, Gateway links and browser namespaces are registered.':`Gateway links: ${sys.god_protocol?'registered':'not registered'} · namespaces: ${sys.bitcoin_domain_rule?'registered':'not registered'}.`);
   setText($('setup-browser-state'),b.native_active?`Authenticated native exchange observed${b.companion_browser?' ('+b.companion_browser+')':''}. ${delivered?'Latest companion delivery: '+p.navigation_address+'.':'Next: open 0.bitcoin from the companion and check its displayed resource.'}`:registration?.native_registered?'Next: load the companion in the selected browser profile, then open its toolbar panel and choose Open Gateway. Waiting for an authenticated native exchange.':'Next: enable browser routing to register the native host, then install the companion below.');
  }
  const list=$('setup-browser-list'),html=(b.browsers||[]).map(x=>`<li><strong>${esc(x.name)}</strong> · ${!x.installed?'not detected':x.native_registered?'native host registered':'native host needs registration'}</li>`).join('');
  if(list.innerHTML!==html)list.innerHTML=html;
  setText($('setup-browser-fallback'),({edge:'edge',brave:'brave',chrome:'chrome',chromium:'chrome'}[selected]||'chrome')+'://extensions/');
 }
 async function saveCoreSettings(extra){
  const {settings}=await api('/api/v1/settings');
  // Other workspaces can change privacy or storage between the read and save.
  const edit={...extra,...peerDefaults(settings,!extra.core_disabled)};
  const saved=await api('/api/v1/settings',edit);
  snapshot.settings=saved.settings;
 }
 // Only undo an automatic Core default. A saved offline choice stays offline.
 function peerDefaults(s,rpc){
  if(s.network_disabled===rpc&&!!s.network_disabled_by_core===rpc)return {};
  if(s.network_disabled&&!s.network_disabled_by_core)return {};
  if((s.onboarded||snapshot.progress.completed)&&rpc===!s.core_disabled)return {};
  return {network_disabled:rpc,network_disabled_by_core:rpc};
 }
 function coreVisibility(){
  if(mobile){
   core=false;
   $('setup-pedestal').disabled=true;
   $('source-label').textContent='Gateway';
   $('source-action').textContent='Direct Bitcoin connection';
   $('setup-source-note').textContent=snapshot.settings.network_disabled?'Gateway is offline. Enable networking in Connection to reach Bitcoin peers.':'Gateway connects directly to Bitcoin peers. They can see your IP address and block requests.';
   updateRail();return;
  }
  $('setup-pedestal').classList.toggle('face-core',core);
  $('source-label').textContent=core?'Bitcoin Core':'Gateway';
  $('source-action').textContent=core?'Switch to Gateway':'Switch to Bitcoin Core';
  $('setup-pedestal').setAttribute('aria-label',$('source-action').textContent);
  const c=snapshot.core,found=c?.connected||c?.p2p_reachable||snapshot.mounted_preparation?.block_files_found;
  $('setup-source-note').textContent=core?(found?'Bitcoin Core detected. Confirm its folder next.':'Choose your Core folder next.'):snapshot.settings.network_disabled&&!snapshot.settings.network_disabled_by_core?'Your saved offline setting will be kept.':'Gateway connects directly to Bitcoin peers. They can see your IP address and block requests.';
  updateRail();
 }
 function updateRail(){
  const rail=$('setup-index'),sequence=steps(),n=sequence.indexOf(stage);
  $('setup-title').textContent=titles[stage];
  $('setup-step').textContent='GATEWAY  /  SETUP';
  $('setup-core-options').hidden=!core;
  const spread=Math.max(n,sequence.length-1-n,1);
  for(const slot of rail.children){
   const id=Number(slot.dataset.slot),pos=sequence.indexOf(id),active=id===stage;
   slot.hidden=pos<0;
   slot.classList.toggle('centred',active);
   const pick=slot.querySelector('.rail-pick');
   pick.hidden=active;
   slot.firstElementChild.inert=!active;
   const delta=pos-n;
   slot.style.setProperty('--position',(50+Math.sign(delta)*(15+(Math.abs(delta)-1)*29/Math.max(spread-1,3)))+'%');
   slot.style.setProperty('--order',pos);
   $('passage-'+id).hidden=!active;
  }
  $('setup-body').scrollTop=0;
  centreRail();
 }
 function centreRail(){
  const rail=$('setup-index');
  if(!rail)return;
  const small=matchMedia('(max-width:760px)').matches;
  const list=steps(),n=list.indexOf(stage);
  rail.style.setProperty('--last',list.length-1);
  rail.scrollTo({left:small?n*158:0,behavior:rail.closest('[open]')&&!matchMedia('(prefers-reduced-motion:reduce)').matches?'smooth':'instant'});
 }
 window.addEventListener('resize',()=>{if($('gateway-setup').open)centreRail()});
 function sky(){
  // A fixed star chart, unaffected by changing a selection or resizing the dialog.
  let seed=176;
  const random=()=>((seed=seed*16807%2147483647)/2147483647);
  return '<svg aria-hidden="true" class="passage-stars" viewBox="0 0 820 280" preserveAspectRatio="xMidYMid slice" fill="currentColor">'+
   Array.from({length:144},()=>'<circle cx="'+Math.floor(random()*820)+'" cy="'+Math.floor(random()*280)+'" r="'+(.3+random()).toFixed(1)+'" opacity="'+(.15+.6*random()).toFixed(2)+'"/>').join('')+
   '<path d="M80 60l2 7 7 2-7 2-2 7-2-7-7-2 7-2ZM589 122l2 8 8 2-8 2-2 8-2-8-8-2 8-2ZM742 193l1 5 5 1-5 1-1 5-1-5-5-1 5-1ZM246 182l1 6 6 1-6 1-1 6-1-6-6-1 6-1Z"/></svg>';
 }
 const pedestalArt=`<svg aria-hidden="true" class="brass-plate" viewBox="0 0 300 206" fill="none" stroke="currentColor">
  <defs><linearGradient id="brass" x2="0" y2="1"><stop stop-color="#ae8758"/><stop offset=".35" stop-color="#573b23"/><stop offset=".6" stop-color="#221b1b"/><stop offset="1" stop-color="#7a5934"/></linearGradient></defs>
  <g opacity=".62"><circle cx="150" cy="92" r="84" stroke-dasharray="1 4"/><circle cx="150" cy="92" r="78"/><circle cx="150" cy="92" r="72" stroke-dasharray="1 18" stroke-width="5"/>
   <ellipse cx="150" cy="92" rx="142" ry="40" transform="rotate(-21 150 92)"/><ellipse cx="150" cy="92" rx="142" ry="40" transform="rotate(21 150 92)" opacity=".48"/></g>
  <path d="M150 0V23M144 10H156M39 86V98M33 92H45M261 86V98M255 92H267M96 38A75 75 0 0 1 203 38M194 36 204 39 203 29"/>
  <path d="M109 145H191L195 153H105ZM117 154H183L189 170H111ZM110 170H190L226 191H74ZM73 191H227V197H73Z" fill="url(#brass)"/>
  <path d="M60 201H240M91 185H209M103 178H197M124 160H176M140 174 150 169 160 174 150 179Z"/></svg>
  <span class="medallion" aria-hidden="true"><span><svg viewBox="0 0 70 70" stroke="currentColor" fill="none" stroke-width="2"><path d="M9 61H61M14 61V31A21 21 0 0 1 56 31V61M22 61V31A13 13 0 0 1 48 31V61M30 61V43A5 5 0 0 1 40 43V61M35 19V33M29 26H41"/></svg></span><span>₿</span></span>`;
 function connectionView(){
  return `<button type="button" id="setup-pedestal" class="instrument centre" aria-describedby="source-label setup-source-note">
    <span class="mechanism">${pedestalArt}</span>
    <strong id="source-label"></strong><small id="source-action"></small>
   </button>
   <p id="setup-source-note" aria-live="polite"></p>`;
 }
 function folderView(s,source=snapshot){
  const chosen=!s.core_disabled||!s.core_mount_disabled,custom=chosen&&(s.onboarded||source.progress.completed||source.progress.stage>0);
  return `<button id="setup-choose-gateway" class="instrument" type="button">
   <svg viewBox="0 0 280 170" aria-hidden="true" stroke="currentColor" fill="none">
    <circle cx="140" cy="82" r="79" stroke-dasharray="1 4"/><circle cx="140" cy="82" r="70"/>
    <path d="M12 84H268M140 0V168M39 112L241 56" opacity=".55"/>
    <path d="M64 132V43H121L133 55H211V132Z" fill="#67452b" stroke-width="2"/>
    <g class="folder-paper">
     <rect x="76" y="62" width="122" height="66" rx="3" fill="#22434d"/>
     <path d="M76 73H198M106 73V128M83 68H86M91 68H94M99 68H102M83 81H98M83 89H94M83 97H99M143 84H185M143 93H176M143 102H167"/>
     <path d="M114 101V81H123L127 85H136V101Z" fill="#9d7142"/>
    </g>
    <g class="folder-lid">
     <path d="M60 138L72 74H226L215 138Z" fill="#173943" stroke-width="2"/>
     <path d="M68 132L78 80H219L210 132Z" opacity=".6"/>
     <path d="M143 86L147 101L163 105L147 109L143 125L139 109L123 105L139 101Z" fill="#f3cd89"/>
    </g>
   </svg><strong>Choose index folder</strong>
  </button>
  <div id="setup-index-options">
   ${field('setup-index-dir','Gateway index folder',source.index_directory??source.data_directory)}
   <small>Gateway stores recipe results here in a dedicated folder. Choose before indexing begins.</small>
  </div>
  <div id="setup-core-options">
   <div class="setup-folder-row">${field('setup-core-dir','Bitcoin Core data folder',s.bitcoin_data_dir)}
   <button type="button" id="setup-choose-core">Browse Core folder</button></div>
  <details id="setup-advanced"><summary>Advanced connection settings</summary>
   <div class="core-choices">
   ${checked('setup-core-rpc','Connect to local Core RPC',!custom||!s.core_disabled)}
   ${checked('setup-mount','Read Core block files',!custom||!s.core_mount_disabled)}
   </div>
   <p id="setup-peer-source" class="small muted"></p>
   <div class="form-grid">${field('setup-rpc','Local Core RPC port',s.rpc_port||8332,'number')}
   <div id="setup-block-location">${field('setup-block-dir','Optional block folder',s.bitcoin_blocks_dir)}<button id="setup-choose-blocks" type="button">Choose folder</button></div></div>
  </details></div>`;
 }
 function bindFolder(){
  if(mobile){
   $('setup-index-dir').readOnly=true;
   $('setup-index-options').querySelector('small').textContent='Keep app storage or choose a folder on the drive you want. Gateway uses its own app folder on that drive. Choose before indexing.';
   $('setup-choose-gateway').onclick=()=>task(async()=>{
    const chosen=await window.GatewayFirstRecipe.chooseVolume();
    if(chosen.path)$('setup-index-dir').value=chosen.path;
   });
   return;
  }
  const refresh=()=>{
   const s=snapshot.settings;
   $('setup-peer-source').textContent=$('setup-core-rpc').checked?'Bitcoin Core supplies the peer list.':s.network_disabled&&!s.network_disabled_by_core?'Gateway stays offline. Enable outbound connections in Settings to use Bitcoin peers.':'Gateway connects directly to Bitcoin peers. They can see your IP address and block requests.';
   $('setup-block-location').hidden=!$('setup-mount').checked;
   $('setup-rpc').closest('label').hidden=!$('setup-core-rpc').checked;
  };
  $('setup-mount').onchange=$('setup-core-rpc').onchange=refresh;refresh();
  for(const kind of ['gateway','core','blocks'])$('setup-choose-'+kind).onclick=()=>task(async()=>{
    const chosen=await api('/api/v1/setup/folder',{kind});
    if(chosen.path)$({gateway:'setup-index-dir',core:'setup-core-dir',blocks:'setup-block-dir'}[kind]).value=chosen.path;
  });
 }
 const scanLevels={
  headers:{title:'Headers only',note:'Keep the headers and fetch transactions on demand.'},
  blocks:{title:'Raw blocks',note:'Keep every block, including its header and transactions. Press Play on the timeline to start the full download.'}
 };
 function recipeView(source=snapshot){
  const choice=id=>`<button type="button" id="setup-${id}" data-level="${id}" role="radio" aria-label="${scanLevels[id].title}" class="scan-option" ${source.retention.locked?'disabled':''}></button>`;
  return `<div class="vessel" id="setup-scan-vessel" role="radiogroup" aria-label="Storage after the initial scan">
   ${choice('headers')}${choice('blocks')}
   <svg viewBox="0 0 300 220" aria-hidden="true" fill="none" stroke="currentColor" stroke-linejoin="round" stroke-linecap="round">
    <defs>
     <linearGradient id="scan-plate" x1="0" y1="0" x2="1" y2="1">
      <stop stop-color="#34495b"/><stop offset="1" stop-color="#112632"/>
     </linearGradient>
    </defs>
    <g class="scan-cube">
     <path d="M50 55 150 5 250 55 150 105Z" fill="url(#scan-plate)"/>
     <path d="M50 55 150 105V215L50 165Z" fill="#112231"/>
     <path d="M150 105 250 55V165L150 215Z" fill="#1b3140"/>
     <g stroke-width=".95" opacity=".68">
      <path d="M63 55 150 11.5 237 55 150 98.5ZM150 11.5V28M150 82V98.5M63 55H88M212 55H237"/>
      <path d="M58 69 142 111V202L58 160ZM158 111 242 69V160L158 202Z"/>
      <path d="M58 91 142 133M58 114 142 156M58 137 142 179M158 181 242 139"/>
      <path d="M69 85 94 97M69 108 120 133M69 131 102 147M69 154 114 176M171 184 229 155" stroke-width="2.5" stroke-dasharray="1 4"/>
     </g>
     <g transform="translate(150 55) scale(1 .5)">
      <circle r="47" stroke-dasharray="1 5.15"/><circle r="39"/>
      <path d="M0-38 7-8 37 0 7 8 0 38 -7 8 -37 0 -7-8Z" fill="currentColor" stroke="none"/>
     </g>
     <path class="scan-perimeter" d="M50 55 150 5 250 55V165L150 215 50 165ZM50 55 150 105 250 55M150 105V215" stroke-width="2"/>
     <path d="M50 68V55L62 49M138 11L150 5 162 11M238 49 250 55V68M250 152V165L238 171M162 209L150 215 138 209M62 171L50 165V152M138 99L150 105 162 99M150 105V119" stroke-width="3"/>
    </g>
    <g class="scan-barcode" transform="matrix(1 -.5 0 1 160 113)">
     <rect width="80" height="56" rx="3" fill="#091c26" stroke-width="1.8"/>
     <path d="M6 12V6H12M68 6H74V12M74 44V50H68M12 50H6V44"/>
     <path d="M10 11H12V44H10ZM14 11H15V41H14ZM17 11H21V41H17ZM24 11H26V41H24ZM28 11H29V41H28ZM31 11H34V41H31ZM37 11H38V44H37ZM40 11H42V44H40ZM44 11H45V41H44ZM47 11H51V41H47ZM53 11H55V41H53ZM57 11H58V41H57ZM61 11H65V41H61ZM68 11H70V44H68Z" fill="currentColor" stroke="none"/>
     <path d="M15 46H33M46 46H65" stroke-width="2" stroke-dasharray="1 3"/>
    </g>
   </svg>
  </div>
  <output id="recipe-count" aria-live="polite" aria-atomic="true">
   <strong id="scan-title"></strong><span id="scan-estimate"></span><span id="scan-description"></span>
  </output>
  <p class="scan-lead">Header sync follows your connection settings. Use Play on the timeline to review indexing.</p>
  ${source.retention.locked?'<p id="storage-note">Finish the current run to change storage.</p>':''}`;
 }
 function showSpace(){
  const full=$('setup-scan-vessel').dataset.preview==='blocks';
  $('scan-description').textContent=scanLevels[full?'blocks':'headers'].note+' '+window.GatewayFirstRecipe.storage(snapshot,full);
 }
 function bindRecipe(){
  const vessel=$('setup-scan-vessel'),estimate=window.GatewayFirstRecipe.estimate(snapshot);
  function preview(level){
   if(vessel.dataset.preview===level)return;
   vessel.dataset.preview=level;
   $('scan-title').textContent=scanLevels[level].title;
   $('scan-estimate').textContent=estimate[level]+' of Bitcoin data, plus index storage';
   showSpace();
  }
  function select(level){
   if(!snapshot.retention.locked)recipe.blocks=recipe.fullHistory=level==='blocks';
   const key=recipe.blocks?'blocks':'headers';
   vessel.dataset.selected=key;
   for(const el of vessel.querySelectorAll('[data-level]')){
    const selected=el.dataset.level===key;
    el.setAttribute('aria-checked',String(selected));el.tabIndex=selected?0:-1;
   }
   preview(key);
  }
  for(const el of vessel.querySelectorAll('[data-level]')){
   const key=el.dataset.level;
   // Moving the carousel under a stationary mouse must not preview a choice.
   el.onpointermove=e=>{if(e.pointerType!=='touch')preview(key)};
   el.onfocus=()=>preview(key);
   el.onpointerleave=el.onblur=()=>preview(vessel.dataset.selected);
   el.onclick=()=>select(key);
  }
  vessel.onkeydown=e=>{
   if(e.defaultPrevented||e.isComposing||e.ctrlKey||e.metaKey||e.altKey||e.shiftKey)return;
   if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key))return;
   e.preventDefault();const target=recipe.blocks?'headers':'blocks';select(target);$('setup-'+target).focus();
  };
  select(recipe.blocks?'blocks':'headers');
 }
 function switchControl(id,on,off){
  const control=$(id),caption=control.querySelector('small');
  const update=()=>{caption.textContent=control.getAttribute('aria-checked')==='true'?on:off};
  control.onclick=()=>{control.setAttribute('aria-checked',String(control.getAttribute('aria-checked')!=='true'));update()};
  update();
 }
 function instrument(stage,sys,b,p){
  if(stage===0)return connectionView();
  if(stage===1)return folderView(snapshot.settings);
  if(stage===2)return recipeView();
  if(stage===3)return `<button type="button" class="instrument" role="switch" id="setup-startup" aria-label="Start Gateway on sign-in" aria-checked="${!!sys.run_on_startup}" ${sys.supported?'':'disabled'}>
    <svg viewBox="0 0 100 112" fill="none" aria-hidden="true" stroke="currentColor" stroke-width="1.6">
     <defs><clipPath id="dawn-horizon"><rect width="100" height="76"/></clipPath>
      <radialGradient id="dawn-glow"><stop stop-color="#ffedab"/><stop offset="1" stop-color="#f1a542" stop-opacity="0"/></radialGradient></defs>
     <g clip-path="url(#dawn-horizon)">
      <path class="night-stars" d="M49 17V31M42 24H56M22 44V52M18 48H26M76 34V42M72 38H80M35 36H36M66 54H67" stroke="#b3e7e4"/>
      <g class="sun">
       <circle cx="50" cy="69" r="46" fill="url(#dawn-glow)" stroke="none"/>
       <circle cx="50" cy="69" r="24" fill="#c78b40"/>
       <path d="M30 69A20 20 0 0 1 70 69M40 75V65A10 10 0 0 1 60 65V75M45 75V65A5 5 0 0 1 55 65V75"/>
       <path class="rays" d="M50 17V38M10 30 28 48M90 30 72 48M30 23 38 41M70 23 62 41M5 51 21 57M95 51 79 57M5 69H19M95 69H81"/>
      </g>
     </g>
     <path d="M6 76H94M19 83H81M30 90H70"/>
     <path class="dawn-reflection" d="M33 79H67M39 86H61M44 94H56" stroke="#ffe8a7"/>
    </svg>
    <strong>Start at sign-in</strong><small></small>
   </button><p>Open Gateway automatically when you sign in to Windows.</p>`;
  if(stage===4)return `<button type="button" id="setup-companion" class="instrument" aria-expanded="false" aria-controls="companion-options">
    <svg viewBox="0 0 100 112" fill="none" aria-hidden="true" stroke="currentColor" stroke-width="1.6">
     <rect x="7" y="25" width="86" height="65" rx="7"/><path d="M7 40H93M15 33H18M22 33H25M29 33H32"/>
     <g class="compass"><circle cx="50" cy="65" r="29" fill="#112b32"/><circle cx="50" cy="65" r="24" stroke-dasharray="1 3"/><path d="M66 49 55 70 34 81 45 60Z" fill="#a8e5d3"/><path d="M66 49 55 70 45 60Z" fill="#af7646"/></g></svg>
    <strong>Browser companion</strong><small>Optional · Set up</small>
   </button><p>Open Bitcoin addresses from your browser.</p><div id="companion-options" hidden>
  <details class="setup-access-step" open><summary>1. Enable browser routing</summary><p>Connect installed browsers and register Gateway links for ${(b.namespaces||[{suffix:'.bitcoin'},{suffix:'.gateway'}]).map(x=>'<strong>'+esc(x.suffix)+'</strong>').join(', ')}. Windows may ask for administrator approval.</p><div class="actions"><button id="setup-routing" type="button">Enable Gateway browser routing</button><button id="setup-disable-routing" type="button" hidden>Disable browser routing</button></div><p id="setup-routing-state" class="small muted"></p><details><summary>Registration details</summary><ul id="setup-browser-list" class="small"></ul></details><div id="setup-routing-result" role="status"></div></details><details class="setup-access-step"><summary>2. Install the browser companion</summary><div class="form-grid"><label class="field" for="setup-browser">Browser<select id="setup-browser"><option value="chrome">Chrome</option><option value="edge">Edge</option><option value="brave">Brave</option><option value="chromium">Chromium</option></select></label>${field('setup-profile','Profile directory name',p.profile||'Default')}</div><p>Open Extensions, enable Developer mode, then choose Load unpacked.</p><button id="setup-open-browser" type="button">Copy extensions address & open browser</button><p id="setup-browser-launch" class="hint" role="status"></p><p class="small muted">Paste <code id="setup-browser-fallback"></code> into that browser’s address bar.</p><p>Select the companion folder: <span class="mono">${esc(b.companion_path||'browser-companion')}</span></p><button id="setup-open-folder" type="button">Open companion folder</button></details><details class="setup-access-step"><summary>3. Open Gateway from the companion</summary><p>Open the companion toolbar panel, choose Open Gateway, then try <strong>0.bitcoin</strong>. A displayed resource verifies delivery.</p><p id="setup-browser-state" class="hint" aria-live="polite"></p><button id="setup-check-browser" type="button">Check readiness</button><p class="small muted">Checks are automatic. Your search provider may see unresolved addresses.</p></details>${sys.supported===false?'<p class="hint">Native registration and the browser launcher are Windows-only in this release. Use Gateway in this browser and continue.</p>':''}</div>`;
  return `<button type="button" id="setup-enter" class="instrument centre" aria-label="Enter Gateway">
    <svg class="door" viewBox="0 0 300 206" fill="none" aria-hidden="true" stroke="currentColor" stroke-width="1.5">
     <defs><radialGradient id="gate-light" cx=".5" cy=".9" r=".9"><stop stop-color="#fffad4"/><stop offset=".18" stop-color="#ffe298"/><stop offset=".44" stop-color="#9ebfa7"/><stop offset="1" stop-color="#194059"/></radialGradient></defs>
     <g opacity=".5"><circle cx="150" cy="97" r="94" stroke-dasharray="1 6"/><circle cx="150" cy="97" r="88"/>
      <path d="M10 177H290M39 89H261M150 1V205M31 147 150 8 269 147ZM48 55 150 196 252 55Z"/></g>
     <path d="M83 176V83A67 67 0 0 1 217 83V176Z" fill="#182430"/>
     <path d="M89 176V83A61 61 0 0 1 211 83V176M101 176V83A49 49 0 0 1 199 83V176" stroke-width="2"/>
     <path class="threshold" d="M108 176V83A42 42 0 0 1 192 83V176Z" fill="url(#gate-light)"/>
     <path d="M150 55 154 77 168 81 154 85 150 112 146 85 132 81 146 77Z" fill="#fff8c2" stroke="none"/>
     <path d="M79 82H105V89H79ZM195 82H221V89H195ZM75 176H225L259 200H41ZM69 181H231M60 187H240M51 194H249M150 12 157 23 150 34 143 23Z" fill="#4a3826"/>
     <path d="M110 176H190L218 200H82Z" fill="#ffe6aa" opacity=".56"/><path d="M101 182H199M91 191H209"/></svg>
    <strong>Enter Gateway</strong><small>Open your workspace</small>
   </button>`;
 }
 // Share the setup illustrations without mounting a second setup form or
 // reusing its IDs. Settings navigation never commits a setup stage.
 window.GatewayInstruments={sky,art(name){
  const face=document.createElement('template');
  const sample={progress:{},retention:{},data_directory:''};
  if(name==='appearance'||name==='updates'){
   const emblem=name==='appearance'?
    '<circle cx="60" cy="60" r="28" fill="#193640"/><path d="M63 32a28 28 0 0 0 0 56Q38 60 63 32" fill="#ebc17c"/><path d="M67 44l3 10 9 3-9 3-3 10-3-10-9-3 9-3Z" fill="#e7f8f5"/>':
    '<path d="M60 33v45m-18-18 18 18 18-18M34 73v12h52V73" stroke-width="3"/><path d="M32 41A34 34 0 0 1 89 41" stroke-dasharray="2 4"/>';
   return '<svg aria-hidden="true" viewBox="0 0 120 120" fill="none" stroke="currentColor"><circle cx="60" cy="60" r="51" stroke-dasharray="1 4"/><circle cx="60" cy="60" r="46"/><path d="M60 2v19M60 99v19M2 60h19M99 60h19"/>'+emblem+'</svg>';
  }
  face.innerHTML=name==='providers'?connectionView():name==='storage'?folderView({core_disabled:true,core_mount_disabled:true},sample):
   name==='recipe'?recipeView(sample):instrument(name==='startup'?3:4,{}, {}, {});
  const svg=face.content.querySelector('svg');
  if(name==='providers')svg.insertAdjacentHTML('beforeend','<circle cx="150" cy="83" r="52" fill="#163740"/><circle cx="150" cy="83" r="46" stroke-dasharray="2 3"/><text x="150" y="105" font-size="64" text-anchor="middle" fill="currentColor" stroke="none">₿</text>');
  return svg.outerHTML.replaceAll('id="','id="settings-art-').replaceAll('url(#','url(#settings-art-');
 }};
 function render(expandBrowser){
  const p=snapshot.progress,sys=snapshot.system||{},b=snapshot.browser||{};
  const rail=$('setup-index'),body=$('setup-body');
  rail.replaceChildren();body.replaceChildren();
  $('gateway-setup').classList.add('instrument-mode');
  $('setup-close').textContent='Set up later';
  $('setup-close').setAttribute('aria-label',$('setup-close').textContent);
  $('setup-next').parentElement.hidden=true;
  $('setup-next').hidden=true;
  // Each instrument stays mounted: the same SVG travels from the side to
  // the centre. Its controls and any unsaved inputs survive focus changes.
  titles.forEach((title,i)=>{
   if(!steps().includes(i))return;
   const panel=document.createElement('div');
   panel.className='passage';panel.id='passage-'+i;
   panel.innerHTML=instrument(i,sys,b,p);body.append(panel);
   const slot=document.createElement('div');
   slot.dataset.slot=i;slot.className='rail-slot';
   const art=panel.querySelector('.instrument,.vessel');
   const pick=document.createElement('button');
   pick.className='rail-pick';pick.type='button';pick.dataset.stage=i;
   pick.setAttribute('aria-label',title);pick.setAttribute('aria-controls',panel.id);
   const caption=document.createElement('span');
   caption.textContent=captions[i];pick.append(caption);
   slot.append(art,pick);rail.append(slot);
  });
  coreVisibility();
  if(!mobile)$('setup-pedestal').onclick=()=>{core=!core;coreVisibility()};
  bindFolder();bindRecipe();
  switchControl('setup-startup',sys.supported?'On':'Unavailable',sys.supported?'Off':'Unavailable');
  $('setup-enter').onclick=finish;
  readyControls();
  if(!mobile){
   const companion=$('setup-companion'),options=$('companion-options');
   function showOptions(expanded){
    options.hidden=!expanded;
    companion.setAttribute('aria-expanded',String(expanded));
    companion.querySelector('small').textContent=expanded?'Hide options':'Optional · Set up';
    if(expanded)$('setup-body').scrollTop=0;
   }
   // Direct entry already has the Setup response that opened this dialog.
   if(expandBrowser)showOptions(true);
   companion.onclick=()=>{
    if(routingFailure&&!options.hidden)return;
    showOptions(options.hidden);
    if(!options.hidden)refreshReadiness();
   };
   $('setup-browser').value=p.browser||'chrome';renderBrowserState();$('setup-browser').onchange=renderBrowserState;
   const configure=enabled=>task(async()=>{const result=await api('/api/v1/setup',{action:'browser-routing',enabled,consent:true});snapshot=result;routingFailure=!result.integration_result?.complete;renderBrowserState();$('setup-routing-result').innerHTML=(result.integration_result?.steps||[]).map(x=>`<p class="${x.success?'small':'setup-error'}">${esc(x.name)}: ${x.success?'saved':esc(x.error||'needs attention')}</p>`).join('')+(routingFailure?'<button id="setup-accept-partial" type="button">Keep partial browser access and continue</button>':'');if($('setup-accept-partial'))$('setup-accept-partial').onclick=()=>{routingFailure=false;readyControls()};});
   $('setup-routing').onclick=()=>configure(true);$('setup-disable-routing').onclick=()=>configure(false);
   $('setup-open-browser').onclick=()=>task(async()=>{let copied=false;try{await navigator.clipboard.writeText($('setup-browser-fallback').textContent);copied=true}catch{}await saveBrowser();try{await api('/api/v1/browser/open-setup',{browser:$('setup-browser').value,profile:$('setup-profile').value});$('setup-browser-launch').textContent=copied?'Extensions address copied. In the opened browser, press Ctrl+L, Ctrl+V, then Enter.':'Browser opened. Copy the displayed extensions address, paste it into the browser address bar, then press Enter.'}catch(e){throw Error(e.message+' Open '+$('setup-browser-fallback').textContent+' manually.')} });
   $('setup-open-folder').onclick=()=>task(async()=>{await api('/api/v1/browser/open-setup',{action:'folder',browser:$('setup-browser').value,profile:$('setup-profile').value})});
   $('setup-check-browser').onclick=()=>refreshReadiness();
  }

 }
 async function saveBrowser(){if($('setup-browser')){const saved=await api('/api/v1/setup',{action:'save',flow_stage:flowStages[4],browser:$('setup-browser').value,profile:$('setup-profile').value.trim()});snapshot.progress=saved.progress;}}
 async function saveStage(stage){
  if(stage===0&&!core){
   await saveCoreSettings({core_disabled:true,core_mount_disabled:true,prepare_mounted_files:false});
  }
  if(stage===1){
   const directory=$('setup-index-dir').value.trim();
   if(!directory)throw Error('Choose a folder for Gateway indexes.');
   const mount=core&&$('setup-mount').checked,rpc=core&&$('setup-core-rpc').checked;
   if(core&&!mount&&!rpc)throw Error('Choose Core RPC, block files, or both to continue.');
   if(directory!==(snapshot.index_directory??snapshot.data_directory)){
    const saved=await api('/api/v1/setup/index-folder',{directory});
    snapshot.index_directory=saved.index_directory;
    $('setup-index-dir').value=saved.index_directory;
   }
   if(!core)return;
   await saveCoreSettings({core_disabled:!rpc,core_mount_disabled:!mount,prepare_mounted_files:mount,
    bitcoin_data_dir:$('setup-core-dir').value.trim(),
    ...(mount?{bitcoin_blocks_dir:$('setup-block-dir').value.trim()}:{}),
    ...(rpc?{rpc_port:Number($('setup-rpc').value)}:{})});
  }
  if(stage===2){
   await window.GatewayFirstRecipe.save({...recipe});
  }
  if(stage===3){
   const enabled=$('setup-startup').getAttribute('aria-checked')==='true';
   if(snapshot.system?.supported&&enabled!==!!snapshot.system.run_on_startup){
    try{snapshot.system=await api('/api/v1/system/startup',{enabled})}
    catch(e){
     // Startup is optional. Revert the pending toggle so a later jump
     // cannot silently retry the failed Windows change.
     $('setup-startup').setAttribute('aria-checked',String(!!snapshot.system.run_on_startup));
     switchControl('setup-startup','On','Off');
     error(new Error('Could not change Start at sign-in. You can still enter Gateway and retry in Settings. '+e.message));
    }
   }
  }
  if(stage===4){
   if(!$('companion-options').hidden)await saveBrowser();
   await api('/api/v1/setup',{action:'save',integration_reviewed:true});
  }
 }
 const resumeKey='gateway.setup.instrument.v2';
 function resume(){
  const p=snapshot.progress;
  if(p.completed)return 0;
  if(p.flow_stage===1&&!p.first_recipe)return 2;
  try{
    const saved=JSON.parse(sessionStorage.getItem(resumeKey));
    if(saved&&saved.updated===p.updated&&flowStages[saved.step]===p.flow_stage){
     if(saved.step===1&&typeof saved.core==='boolean')core=saved.core;
     return saved.step;
    }
  }catch{}
  return p.flow_stage===1?4:p.flow_stage===2?2:0;
 }
 let opening=false;
 async function open(trigger,initial){
  if(opening)return;
  opening=true;
  const target=trigger?.dataset.gatewaySetup;
  previousFocus=trigger||document.activeElement;
  $('setup-open-error')?.remove();
  try{
   snapshot=initial||await api('/api/v1/setup');
   const s=snapshot.settings,p=snapshot.progress,blocks=!!snapshot.retention.enabled;
   core=(p.completed||s.onboarded||p.stage>0)?(!s.core_disabled||!s.core_mount_disabled):!!(snapshot.core?.connected||snapshot.core?.p2p_reachable||snapshot.mounted_preparation?.block_files_found);
   recipe={hashes:true,headers:true,blocks,fullHistory:blocks&&(!snapshot.retention.locked||!!p.first_recipe?.fullHistory)};
   stage=target==='browser'?4:resume();
   if(mobile){core=false;if(stage===4)stage=5}
   pendingFrom=stage;resetPointer();
   routingFailure=false;$('setup-error').hidden=true;
   if(!$('gateway-setup').querySelector('.passage-stars'))$('gateway-setup').insertAdjacentHTML('afterbegin',sky());
   render(target==='browser');if(!$('gateway-setup').open)$('gateway-setup').showModal();
   // Embedded Settings has no status bar. It only needs browser readiness
   // checks while the user is actually in Setup.
   if(!mobile&&embeddedPanel&&!readinessTimer)readinessTimer=setInterval(()=>{
    if(document.body.dataset.panelVisible!=='false')refreshReadiness();
   },2500);
   centreRail();
   $('setup-title').focus();
  }catch(e){
   if($('gateway-setup').open)return error(e);
   if(!trigger?.isConnected){$('header-progress').textContent=e.message;return}
   const message=document.createElement('p');
   message.id='setup-open-error';message.setAttribute('role','alert');
   message.textContent='Could not open Setup. '+e.message+' Try again.';
   trigger.after(message);
  }finally{opening=false}
 }
 function close(completed=false){
  clearInterval(readinessTimer);readinessTimer=null;
  resetPointer();$('gateway-setup').close();previousFocus?.focus({preventScroll:true});
  const revealBase=completed&&!!snapshot?.progress?.base_recipe_id;
  if(revealBase){
   const host=embeddedPanel?window.parent:$('indexes-module')?.contentWindow;
   host?.postMessage({type:'gateway:base-recipe-ready'},location.origin);
  }
  event('gateway:enter',{completed,revealBase});
 }
 // Browsing the instruments is local. Only explicit navigation or Enter
 // applies outstanding choices, even if the pointer skipped several items.
 let pendingFrom=0;
 const rail=$('setup-index'),narrow=matchMedia('(max-width:760px)');
 const reduce=matchMedia('(prefers-reduced-motion:reduce)');
 function resetPointer(){rail.style.removeProperty('--drift')}
 function focusInstrument(next){
  resetPointer();stage=next;updateRail();
  $('setup-title').focus({preventScroll:true});
 }
 rail.addEventListener('pointerleave',resetPointer);
 rail.addEventListener('pointermove',e=>{
  if(e.pointerType!=='mouse'||e.buttons||narrow.matches||routingFailure)return;
  const box=rail.getBoundingClientRect();
  const t=Math.max(-1,Math.min(1,2*(e.clientX-box.left)/box.width-1));
  // Keep a light response near the centre and pull distant instruments in.
  const travel=t*(.55+.45*Math.abs(t));
  rail.style.setProperty('--drift',reduce.matches?'0px':(-travel*Math.min(148,box.width*.105))+'px');
 });
 async function applyUntil(next){
  for(const i of steps().filter(i=>i>=pendingFrom&&i<next)){
   try{await saveStage(i)}catch(e){focusInstrument(i);throw e}
   pendingFrom=i+1;
  }
  pendingFrom=next;
 }
 function move(next){
  if(routingFailure||!steps().includes(next)||next===stage)return;
  if(navigating){if(!afterMove)afterMove=()=>move(next);return}
  if(working)return;
  task(async()=>{
   const previous=stage;
   focusInstrument(next);
   if(next>previous)await applyUntil(next);
   else pendingFrom=Math.min(pendingFrom,next);
   try{snapshot=await api('/api/v1/setup',{action:'save',flow_stage:flowStages[next]})}
   catch(e){pendingFrom=Math.min(pendingFrom,previous);focusInstrument(previous);throw e}
   if(next===2)showSpace();
   try{sessionStorage.setItem(resumeKey,JSON.stringify({step:next,core,updated:snapshot.progress.updated}))}catch{}
  },true);
 }
 function finish(){
  if(routingFailure)return;
  task(async()=>{
   if(stage!==5)return;
   await applyUntil(5);
   snapshot=await api('/api/v1/setup',{action:'complete'});
   try{sessionStorage.removeItem(resumeKey)}catch{}
   close(true);
  });
 }
 document.addEventListener('click',e=>{
  const trigger=e.target.closest('[data-gateway-setup]');
  if(trigger){e.preventDefault();open(trigger)}
 });
 $('setup-close').onclick=()=>{if(!working)close()};
 $('gateway-setup').addEventListener('cancel',e=>{e.preventDefault();if(!working)close()});
 $('gateway-setup').addEventListener('keydown',e=>{
  if(working||routingFailure||e.defaultPrevented||e.isComposing||e.ctrlKey||e.metaKey||e.altKey||e.shiftKey)return;
  if(e.target.closest('input,textarea,select,summary,details,[role=radiogroup]'))return;
  const dir=e.key==='ArrowLeft'?-1:e.key==='ArrowRight'?1:0;
  if(dir){e.preventDefault();const seq=steps();move(seq[seq.indexOf(stage)+dir])}
 });
 $('setup-index').onclick=e=>{const target=e.target.closest('.rail-pick');if(target)move(Number(target.dataset.stage))};
 $('setup-next').onclick=finish;
 $('headers-pause').onclick=async()=>{try{await api('/api/v1/headers',{action:$('headers-pause').dataset.action||'pause'});observeNetwork(await api('/api/v1/network'))}catch(e){$('header-progress').textContent=e.message}};
 $('headers-retry').onclick=async()=>{try{await api('/api/v1/headers',{action:'retry'});observeNetwork(await api('/api/v1/network'))}catch(e){$('header-progress').textContent=e.message}};
 document.addEventListener('gateway:dev-mode',()=>{if(network)renderNetwork(network)});
 document.addEventListener('gateway:index-status',event=>{indexStatus=event.detail;if(network)renderNetwork(network)});
 if(embeddedPanel)return;
 poll();
 api('/api/v1/setup').then(async s=>{
  snapshot=s;
  const query=new URLSearchParams(location.search);
  if(s.show_automatically||query.get('setup')==='1'){
    await open(undefined,s);
  }
 }).catch(()=>{}).finally(()=>event('gateway:setup-ready',{open:$('gateway-setup').open}));
})();
