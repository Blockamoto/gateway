'use strict';
(() => {
 const boot=JSON.parse(document.getElementById('gateway-bootstrap').textContent),$=id=>document.getElementById(id);let root=$('content'),dismissArrival=()=>{};
 const panelParams=new URLSearchParams(location.search),panelName=panelParams.get('workspace-panel'),panelEmbedded=parent!==window&&['peers','settings'].includes(panelName)&&panelParams.get('resolve')===panelName+'.gateway';let panelVisible=true,panelRevision=Number(panelParams.get('panelRevision'))||0,panelSection=panelParams.get('panelSection');if(panelEmbedded)document.body.classList.add('workspace-service-document');
 const serviceMessage=value=>parent.postMessage({...value,revision:panelRevision},location.origin);
 const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
 const num=v=>typeof v==='number'?v.toLocaleString('en-GB'):String(v??'unknown');
 const devMode=()=>sessionStorage.getItem('gateway.dev_mode')==='1';
 function applyDevMode(){document.body.classList.toggle('dev-mode',devMode());document.dispatchEvent(new Event('gateway:dev-mode'));}
 applyDevMode();
 let current='.gateway',sequence=0,settings=null,activityTimer=null,workspaceFrame=null,addressEdited=false,addressEditRevision=0,workspaceNavigationId=0,workspaceEchoAllowed=false;
 // The shell owns resource addresses. Help articles and other child frames
 // have their own histories and must not consume a timeline Back or Forward.
 const navigation=window.navigation;
 function resourceEntry(direction){
  if(!navigation?.currentEntry)return null;
  const entries=navigation.entries(),index=navigation.currentEntry.index;
  const address=entry=>{
   if(!entry?.url||!entry.sameDocument)return null;
   const url=new URL(entry.url);
   return url.origin===location.origin&&url.pathname===location.pathname?(url.searchParams.get('resolve')||'.gateway'):null;
  };
  const currentAddress=address(entries[index]);
  if(currentAddress===null)return null;
  for(let i=index+direction;i>=0&&i<entries.length;i+=direction){
   const candidate=address(entries[i]);
   if(candidate===null)break;
   if(candidate!==currentAddress)return entries[i];
  }
  return null;
 }
 window.GatewayResourceHistory={
  state:()=>({back:!!resourceEntry(-1),forward:!!resourceEntry(1)}),
  go(direction){
   const entry=direction==='back'?resourceEntry(-1):direction==='forward'?resourceEntry(1):null;
   if(entry)actionError(navigation.traverseTo(entry.key).finished);
  }
 };
 navigation?.addEventListener('currententrychange',()=>window.dispatchEvent(new Event('gateway:resource-history')));
 const pageLabels={indexes:'Overview',index:'Table',explorer:'Details',alchemy:'Alchemy',inspector:'Track inspector',peers:'Peers',settings:'Settings'};
 function setCurrentAddress(address){
  current=address;
  $('address-form').classList.toggle('has-resource',!address.toLowerCase().endsWith('.gateway'));
  if(!addressEdited)$('address').value=address;
 }
 function pageTitle(tab){
  if(!Object.hasOwn(pageLabels,tab))return;
  const label=pageLabels[tab];
  $('workspace-title').textContent=label;
  $('address').setAttribute('aria-label','Gateway resource address');
  $('address-form').setAttribute('aria-label',label);
  document.title=label+' · Gateway';
 }
 $('address').addEventListener('input',()=>{addressEdited=true;addressEditRevision++;$('address-form').classList.add('editing-address')});
 $('address').addEventListener('keydown',e=>{
  if(e.key==='Escape'){e.preventDefault();addressEdited=false;$('address').value=current;$('address-form').classList.remove('editing-address');$('address').blur()}
 });
 $('version').textContent='v'+boot.version+' · early access';$('footer-status').textContent='Gateway '+boot.version+' · early access';
 const featureLocked=id=>boot.release_availability?.[id]!==true; const lockMessage='This feature is unavailable.'; document.addEventListener('click',e=>{if(e.target.closest('[data-release-locked]')){e.preventDefault();e.stopImmediatePropagation();notice(lockMessage);}},true); const badge=(s,warn=false)=>`<span class="badge ${warn?'warn':''}">${esc(String(s||'unknown').replaceAll('_',' '))}</span>`;
 const btn=(address,label,cls='quiet')=>`<button class="${cls}" data-route="${esc(address)}">${esc(label)}</button>`;
 const field=(id,label,value='',type='text',help='')=>`<div class="field"><label for="${id}">${esc(label)}</label><input id="${id}" type="${type}" value="${esc(value)}">${help?`<small>${esc(help)}</small>`:''}</div>`;
 const check=(id,label,value,help='')=>`<label class="check"><input type="checkbox" id="${id}" ${value?'checked':''}><span>${esc(label)}${help?`<small>${esc(help)}</small>`:''}</span></label>`;
 const toggle=(id,label,value,note='',locked=false)=>`<div><label class="index-switch"${locked?' title="Available in a later stage"':''}><span>${esc(label).replace(/^\u{1f512}/u,'<span class="observatory-lock" aria-hidden="true">$&</span>')}</span><input type="checkbox" role="switch" id="${id}" ${value?'checked':''} ${locked?'disabled':''}${note?` aria-describedby="${id}-help"`:''}><span class="switch-track" aria-hidden="true"></span></label>${note?`<p id="${id}-help" class="small muted">${esc(note)}</p>`:''}</div>`;
 const heading=(eyebrow,title,desc,actions='')=>`<header class="page-heading"><div><div class="eyebrow">${esc(eyebrow)}</div><h1>${esc(title)}</h1><p class="lede">${esc(desc)}</p></div>${actions?`<div class="actions">${actions}</div>`:''}</header>`;
 function notice(text,error=false){$('notice').hidden=!text;$('notice').textContent=text;$('notice').className='notice'+(error?' error':'');}
 function toast(text){$('toast').textContent=text;$('toast').hidden=false;setTimeout(()=>$('toast').hidden=true,3500);}
 async function api(path,data){const options=data===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)};const response=await fetch(path,options);let value;try{value=await response.json()}catch{throw Error('Gateway returned an unreadable response. The request can be retried.')}if(!response.ok)throw Error(value.error||response.statusText);return value;}
 window.GatewayUpdates.start({api,currentVersion:boot.version});
 function actionError(p){Promise.resolve(p).catch(e=>notice(e.message,true));}
 function activateNav(module){document.body.classList.toggle('indexes-workspace',module==='indexes');document.querySelectorAll('.nav-item').forEach(b=>{const route=b.dataset.route||'';const key=route==='.gateway'?'home':route.split('.')[0];const active=key===module;b.classList.toggle('active',active);if(active)b.setAttribute('aria-current','page');else b.removeAttribute('aria-current')});root.classList.remove('embed-host');}
 async function navigate(address,history=true,inputRevision=null,serviceSection=null){
  dismissArrival();
  address=String(address||'.gateway').trim();
  if(/^(recipes?|recipe-editor)\.gateway$/i.test(address)||(!history&&/^#recipes?$/.test(location.hash)))address='alchemy.gateway';
  if(panelEmbedded&&history){if(panelVisible)serviceMessage({type:'gateway:workspace-service-navigate',address});return;}const ticket=++sequence;workspaceEchoAllowed=false;
  if(/^[0-9]+$/.test(address)&&address.length!==64){
   const height=Number(address);
   if(!Number.isSafeInteger(height)){workspaceEchoAllowed=true;throw Error('Enter a valid block height.');}
   address=height+'.bitcoin';
  }
  const table=!history&&location.hash==='#table',height=table?new URLSearchParams(location.search).get('height'):null;
  if(height!==null&&/^\d+$/.test(height)&&Number(height)<=2147483647)address=Number(height)+'.bitcoin';
  const exceptions=['settings.gateway','peers.gateway'];
  $('address-form').classList.remove('editing-address');
  if(!workspaceFrame)pageTitle(table?'index':({'alchemy.gateway':'alchemy','settings.gateway':'settings','peers.gateway':'peers','.gateway':'indexes','home.gateway':'indexes','indexes.gateway':'indexes'})[address]||'explorer');
  workspaceNavigationId=ticket;workspaceEchoAllowed=true;addressEdited=false;setCurrentAddress(address);notice('');window.GatewayUpdates.unmount();if(activityTimer){clearTimeout(activityTimer);activityTimer=null;}
  if(history){window.history.pushState({address},'',location.pathname+'?resolve='+encodeURIComponent(address));}
  if(panelEmbedded&&exceptions.includes(address)){
   setWorkspacePanelMode(null);const existing=$('indexes-module');if(existing){workspaceFrame=existing;existing.contentWindow.postMessage({type:'gateway:workspace-visibility',visible:false},location.origin);existing.hidden=true;existing.style.display='none';}let exception=$('workspace-exception');if(!exception){exception=document.createElement('section');exception.id='workspace-exception';$('content').append(exception);}root=exception;root.tabIndex=-1;
   activateNav(address==='settings.gateway'?'settings':'peers');return address==='settings.gateway'?showSettings():showPeers();
  }
  showIndexWorkspace(address,{table,height,navigationId:ticket,historyMode:'replace',focus:history,serviceSection});
 }
 function showIndexWorkspace(address,options){
  root=$('content');$('workspace-exception')?.remove();activateNav('indexes');root.classList.add('embed-host');
  if(workspaceFrame){workspaceFrame.hidden=false;workspaceFrame.style.display='';if(workspaceFrame.parentElement!==root)root.append(workspaceFrame);workspaceFrame.contentWindow.postMessage({type:'gateway:workspace-visibility',visible:true},location.origin);workspaceFrame.contentWindow.postMessage({type:'gateway:workspace-address',address,...options},location.origin);return;}
  const frame=document.createElement('iframe');frame.id='indexes-module';frame.className='module-frame indexes-frame';frame.title='Gateway timeline workspace';frame.allow='fullscreen';frame.setAttribute('allowfullscreen','');const params=new URLSearchParams({embedded:'1',focus:address,navigationId:String(options.navigationId||sequence)});if(options.focus)params.set('focusPanel','1');if(options.serviceSection)params.set('serviceSection',options.serviceSection);if(options.table&&options.height!==null)params.set('height',options.height);frame.src='/indexes?'+params+(options.table?'#table':'');workspaceFrame=frame;root.replaceChildren(frame);
 }
 async function inspectTrack(id){
  await navigate('indexes.gateway');const frame=$('indexes-module');const send=()=>frame.contentWindow.postMessage({type:'gateway:workspace-select-index',index:id,},location.origin);frame.addEventListener('load',send,{once:true});send();
 }
 // Initial navigation and the embedded panel visibility message can overlap.
 let peersView=0;
 async function showPeers(){const ticket=sequence,view=++peersView;return window.GatewayWorkspace.connections({root,api,esc,num,btn,heading,badge,notice,toast,isCurrent:()=>ticket===sequence&&panelVisible&&view===peersView,schedule:fn=>{if(activityTimer)clearTimeout(activityTimer);if(panelVisible)activityTimer=setTimeout(fn,8000)}});}
 async function showIndexActivity(){const ticket=sequence;root.innerHTML=heading('WORKSPACE / JOBS','Your Bitcoin block work.','Review saved block coverage and queued builds.')+'<div id="index-job-summary"></div><section class="panel mt"><h2>Satline journeys deferred</h2><p>Satline is deferred in v0.7.7 while trace progress and cancellation are improved. Saved trace evidence is retained.</p></section>';const load=async()=>{try{const ix=await api('/api/v1/index/progress');if(ticket!==sequence)return;$('index-job-summary').innerHTML=window.GatewayWorkspace.jobCard(window.GatewayWorkspace.visibleIndexStatus(ix).job||{});}catch(e){if(ticket===sequence)notice(e.message,true)}finally{if(ticket===sequence)activityTimer=setTimeout(load,5000)}};await load();}
 async function showBlockStorage(){const ticket=sequence;root.innerHTML=heading('YOUR NODE / STORAGE','Keep only what you need.','Blocks are fetched when you request them. Saved indexes and source blocks have separate lifetimes.')+window.GatewayWorkspace.retentionCards()+'<div id="storage-body"><span class="loader"></span>Loading storage state…</div>';try{const p=await api('/api/v1/settings');if(ticket!==sequence)return;$('storage-body').innerHTML='<section class="panel mb"><h2>Bitcoin Core block files</h2><p>'+num(p.core_store?.indexed_blocks||0)+' block locations</p><p class="mono muted">'+esc(p.core_store?.blocks_dir||'Not configured')+'</p><p>Mounted block files remain available as a source for Blocks on Demand.</p></section><section class="panel"><h2><span class="observatory-lock" aria-hidden="true">🔒</span> Graph and bulk migration</h2><p>'+lockMessage+'</p><p>Bulk migration depends on an additional index. Use mounted block files for this testing build.</p></section>';}catch(e){notice(e.message,true)}}
 async function showSettings(){root.innerHTML=heading('GATEWAY SETTINGS','Settle in.','Connect local providers, choose your participation, and finish browser approval. Nothing here requires a wallet.')+'<div class="actions mb"><button data-gateway-setup class="primary">Resume guided setup</button></div><div id="settings-body"><span class="loader"></span>Reading local settings…</div>';const ticket=sequence;try{const [p,b,sys]=await Promise.all([api('/api/v1/settings'),api('/api/v1/browser/status'),api('/api/v1/system/status')]);if(ticket!==sequence)return;settings=p.settings;const c=p.core,bc=b.browser||b;$('settings-body').innerHTML=`<form id="settings-form" class="stack"><section class="panel"><div class="section-head"><h2>Optional Bitcoin Core</h2>${badge(c.connected?'Connected':'Not connected',!c.connected)}</div>${check('core-disabled','Do not use Bitcoin Core RPC',settings.core_disabled)}${check('mount-disabled','Do not mount Core block files',settings.core_mount_disabled)}${check('network-disabled','Disable outbound networking (offline test)',settings.network_disabled)}${field('bitcoin-peers','Manual Bitcoin peers (comma-separated host:port)',(settings.bitcoin_peers||[]).join(', '))}<div class="form-grid">${field('core-dir','Bitcoin Core data directory',settings.bitcoin_data_dir)}${field('blocks-dir','Block directory override',settings.bitcoin_blocks_dir||'')}${field('rpc-port','RPC port',settings.rpc_port||8332,'number')}<div class="field"><label for="rpc-mode">Authentication</label><select id="rpc-mode"><option value="auto">Automatic</option><option value="cookie">Cookie</option><option value="userpass">Username and password</option></select></div>${field('rpc-user','RPC username',settings.rpc_user||'')}${field('rpc-password','RPC password','','password',settings.rpc_password_set?'Password is stored. Leave blank to retain it.':'Cookie authentication usually needs no password.')}</div><p class="small muted">${esc(c.error|| (c.connected?'Core supplies chain authority through height '+num(c.height)+'. Gateway’s header mirror does not gate resolution.':'Gateway can work standalone, but a local Core node is the fastest starting point.'))}</p>${check('mirror','Maintain independent headers while Core is connected',settings.maintain_header_mirror)}</section><section class="panel"><h2>Modules and local data</h2>${field('archive-dir','Retained block directory',settings.archive_dir||'','text','Leave blank for the archive inside your Gateway data directory. Must be outside Core’s directories.')}<div class="form-grid">${field('cache-cap','Legacy cache limit (MiB; 0 = unlimited)',settings.storage_cap_mb,'number','This does not cap Raw body segments; retained Raw bodies stay until explicitly deleted.')}${field('manual-peer','Manual Gateway peer',settings.manual_peer||'')}</div><p class="small muted" id="raw-storage-authority">Raw Blocks in the timeline controls newly fetched block bodies: Off uses them temporarily; On retains them for Explorer and index requests. Saved data and external Core files stay intact.</p>${toggle('private-mode','Private cache',settings.privacy_mode,'On keeps newly cached blocks private. Turning it off never republishes existing private blocks.')}${check('share-cache','Allow serving public cached blocks',settings.share_cache,settings.bitcoin_serving_locked?'Applies when Bitcoin serving becomes available.':'Private cache objects are excluded. Requires Bitcoin serving to be on.')}${toggle('serve-data','Serve Bitcoin data to Bitcoin peers',settings.serve_data,settings.bitcoin_serving_locked?'Disabled pending separate validation. Bitcoin peers can still supply headers and blocks.':'Serve available public blocks and headers. Ready full or pruned Core providers supply full or recent-block service.',settings.bitcoin_serving_locked)}${toggle('serve-gateway-data','🔒 Serve data to Gateway peers',false,'Available in the Gateway peers stage.',true)}</section><div class="actions"><button class="primary" type="submit">Save settings</button></div></form><section class="panel mt"><h2>Browser access</h2>${badge(bc.native_active?'Native exchange observed':'Browser access pending',!bc.native_active)}<p class="small muted">Enable Gateway browser routing and install the companion through the same guided readiness flow. Bitcoin and Gateway addresses are available. Registered future namespaces show a locked notice until enabled.</p><button data-gateway-setup="browser">Set up browser access</button><p class="small muted">${esc(bc.note||'Registration and browser approval are checked independently.')}</p></section><section class="panel mt"><h2>Desktop startup</h2><p class="small muted">Starting at sign-in is independent of browser routing and sharing.</p><button data-system="startup" data-enabled="${!sys.run_on_startup}">${sys.run_on_startup?'Stop starting Gateway on sign-in':'Start Gateway on sign-in'}</button><details><summary>Integration diagnostics</summary><pre>${esc(JSON.stringify(sys,null,2))}</pre></details></section>`;
 const servingToggle=$('serve-data')?.closest('.index-switch')?.parentElement;
 if(servingToggle)servingToggle.insertAdjacentHTML('afterend',window.GatewayWorkspace.servingStatus(p.bitcoin_p2p));
 $('settings-body').insertAdjacentHTML('beforeend','<section id="updates-settings" data-settings-section="updates" class="panel mt"></section>');
 for(const [id,feature]of [['manual-peer','gateway-peerhood']]){const input=$(id);if(input&&featureLocked(feature)){input.disabled=true;if(input.type==='checkbox')input.checked=false;const group=input.closest('label')||input.closest('.field');if(group){group.title=lockMessage;group.insertAdjacentHTML('beforeend','<small class="block muted"><span class="observatory-lock" aria-hidden="true">🔒</span> '+lockMessage+'</small>');}}}window.GatewayWorkspace.organizeSettings(root);window.GatewayUpdates.mount($('updates-settings'));if(panelEmbedded&&panelSection==='updates')document.querySelector('.settings-sections [data-settings-section="updates"]')?.click();
let managedPeers=settings.network_disabled_by_core===true;
 $('network-disabled').onchange=()=>{managedPeers=false};
 $('core-disabled').onchange=()=>{if(managedPeers)$('network-disabled').checked=!$('core-disabled').checked};
 $('rpc-mode').value=settings.rpc_auth_mode||'auto';
 const form=$('settings-form');
 const values=()=>({
  core_disabled:$('core-disabled').checked,core_mount_disabled:$('mount-disabled').checked,
  network_disabled:$('network-disabled').checked,network_disabled_by_core:managedPeers&&$('network-disabled').checked,
  bitcoin_peers:$('bitcoin-peers').value.split(',').map(x=>x.trim()).filter(Boolean),
  bitcoin_data_dir:$('core-dir').value,bitcoin_blocks_dir:$('blocks-dir').value,
  rpc_port:Number($('rpc-port').value),rpc_auth_mode:$('rpc-mode').value,
  rpc_user:$('rpc-user').value,rpc_password:$('rpc-password').value,
  maintain_header_mirror:$('mirror').checked,archive_dir:$('archive-dir').value,
  storage_cap_mb:Number($('cache-cap').value),manual_peer:$('manual-peer').value,
  privacy_mode:$('private-mode').checked,share_cache:$('share-cache').checked,serve_data:$('serve-data').checked
 });
 // Compare with the rendered controls. Other panels can change profile settings
 // while this one is open, including the user's decision to stay offline.
 const initial=values();
 form.onsubmit=async e=>{
  e.preventDefault();
  const current=values();
  const changes=Object.fromEntries(Object.entries(current).filter(([key,value])=>JSON.stringify(value)!==JSON.stringify(initial[key])));
  if('network_disabled' in changes)changes.network_disabled_by_core=current.network_disabled_by_core;
  try{
   await api('/api/v1/settings',changes);
   if(!form.isConnected)return;
   toast('Settings saved.');
   showSettings();
  }catch(error){if(form.isConnected)notice(error.message,true)}
 };
 root.querySelectorAll('[data-system]').forEach(x=>x.onclick=()=>actionError(api('/api/v1/system/'+x.dataset.system,{enabled:x.dataset.enabled==='true'}).then(()=>showSettings())));

 }catch(e){notice(e.message,true)}}
 document.addEventListener('click',e=>{const route=e.target.closest('[data-route]');if(route){e.preventDefault();actionError(navigate(route.dataset.route,true,null,route.hasAttribute('data-updates-open')?'updates':null));return}const copy=e.target.closest('[data-copy]');if(copy)navigator.clipboard.writeText(copy.dataset.copy).then(()=>toast('Copied.')).catch(()=>notice('Clipboard unavailable on this origin. Select the displayed identifier to copy.',true));});
 $('address-form').onsubmit=e=>{e.preventDefault();$('address').blur();actionError(navigate($('address').value,true,addressEditRevision))};$('back').onclick=()=>history.back();$('copy-address').onclick=()=>navigator.clipboard.writeText(current).then(()=>toast('Resource address copied.')).catch(()=>notice('Select the address to copy it.',true));window.onpopstate=e=>actionError(navigate(e.state?.address||new URLSearchParams(location.search).get('resolve')||'.gateway',false));
 const headerControl=$('headers-pause');if(headerControl){headerControl.textContent='Inspect Headers track';headerControl.dataset.workspaceHeaders='true';headerControl.addEventListener('click',event=>{event.preventDefault();event.stopImmediatePropagation();actionError(inspectTrack('headers'));},true);}
 let panelHostState=null;
 function setWorkspacePanelMode(panel){if(panel&&!['inspector','viewport','timeline'].includes(panel))return;if(panel){if(!panelHostState)panelHostState=[...document.querySelectorAll('.topbar,.network-strip,#notice')].map(node=>[node,node.inert]);for(const[node]of panelHostState)node.inert=true;document.body.classList.add('workspace-panel-maximized');}else{document.body.classList.remove('workspace-panel-maximized');for(const[node,inert]of panelHostState||[])node.inert=inert;panelHostState=null;}}
 document.addEventListener('keydown',event=>{if(event.defaultPrevented||event.repeat||event.isComposing||event.ctrlKey||event.metaKey||event.altKey||event.shiftKey||event.target?.closest?.('input,textarea,select,[contenteditable]:not([contenteditable="false"])')||document.querySelector('dialog[open],[aria-modal="true"],#global-status-popover:not([hidden]),[role="menu"]:not([hidden])'))return;const frame=$('indexes-module');if(!frame||frame.hidden||frame.style.display==='none')return;if(event.code!=='Backquote'&&!(event.key==='Escape'&&panelHostState))return;event.preventDefault();frame.contentWindow.postMessage({type:'gateway:workspace-panel-shortcut',code:event.code,key:event.key},location.origin);});
 const statusPopover=$('global-status-popover'),statusButton=$('runtime-status');
 function closeStatus(restore=false){if(!statusPopover)return;statusPopover.hidden=true;statusButton?.setAttribute('aria-expanded','false');if(restore)statusButton?.focus();}
 statusButton?.addEventListener('click',()=>{if(!statusPopover)return;const opening=statusPopover.hidden;statusPopover.hidden=!opening;statusButton.setAttribute('aria-expanded',String(opening));});
 document.addEventListener('click',e=>{if(!statusPopover?.hidden&&!statusPopover.contains(e.target)&&!statusButton?.contains(e.target))closeStatus();});
 document.addEventListener('keydown',e=>{if(e.key==='Escape'&&!statusPopover?.hidden){e.preventDefault();closeStatus(true);}});
 window.addEventListener('message',e=>{
  if(e.origin!==location.origin)return;
  if(panelEmbedded&&e.source===parent&&e.data?.type==='gateway:workspace-service-state'){
   const wasVisible=panelVisible;
   panelVisible=e.data.visible===true;
   document.body.dataset.panelVisible=String(panelVisible);
   panelRevision=e.data.revision;
   panelSection=e.data.section||null;
   if(!panelVisible){
    if(activityTimer)clearTimeout(activityTimer);
    activityTimer=null;
   }else{
    // Initial navigation already renders Peers. Refresh only when returning to the panel.
    if(panelName==='peers'&&!wasVisible)actionError(showPeers());
    if(panelName==='settings'&&panelSection==='updates')document.querySelector('.settings-sections [data-settings-section="updates"]')?.click();
   }
   return;
  }
  if(e.data?.type==='gateway:page-title'){
   const frame=$('indexes-module');
   if(frame&&!frame.hidden&&e.source===frame.contentWindow)pageTitle(e.data.tab);
   return;
  }
  if(e.data?.type==='gateway:workspace-panel-mode'){const frame=$('indexes-module');if(frame&&e.source===frame.contentWindow&&(!e.data.panel||!frame.hidden&&frame.style.display!=='none')){setWorkspacePanelMode(e.data.panel);frame.contentWindow.postMessage({type:'gateway:workspace-panel-host-state',panel:e.data.panel},location.origin);}return;}
  if(e.data?.type==='gateway:workspace-intent'){const frame=$('indexes-module');if(frame&&e.source===frame.contentWindow&&!frame.hidden&&frame.style.display!=='none'&&document.activeElement===frame&&Number.isSafeInteger(e.data.navigationId)&&e.data.navigationId===workspaceNavigationId){addressEdited=false;$('address-form').classList.remove('editing-address');addressEditRevision++;sequence++;workspaceEchoAllowed=true;}return;}
  if(e.data?.type==='gateway:workspace-focused'){
   const frame=$('indexes-module'),address=e.data.address;
   if(!frame||frame.hidden||frame.style.display==='none'||e.source!==frame.contentWindow||typeof address!=='string'||!address||address.length>1024||/[\x00-\x1f]/.test(address))return;
   if(!workspaceEchoAllowed||!Number.isSafeInteger(e.data.navigationId)||e.data.navigationId!==workspaceNavigationId)return;const changed=current!==address;if(changed&&e.data.historyMode==='push')dismissArrival();setCurrentAddress(address);const method=e.data.historyMode==='push'&&changed?'pushState':'replaceState';const destination=new URL(location.pathname,location.origin);
   destination.searchParams.set('resolve',address);
   if(address==='.gateway'&&new URLSearchParams(location.search).get('intro')==='1')destination.searchParams.set('intro','1');
   window.history[method]({address},'',destination);if(e.data.resolved===true&&boot.activation){const activation=boot.activation;boot.activation='';api('/api/v1/activation',{id:activation,stage:'displayed',error:''}).catch(()=>{});}return;
  }
  if(e.data?.type==='gateway:index-status'){
   const frame=$('indexes-module'),value=e.data;
   if(!frame||e.source!==frame.contentWindow||!document.body.classList.contains('indexes-workspace'))return;
   if(!Number.isSafeInteger(value.localIndexes)||value.localIndexes<0||value.localIndexes>1000000||!Number.isSafeInteger(value.following)||value.following<0||value.following>1000000||value.sharingLocked!==true)return;
   document.dispatchEvent(new CustomEvent('gateway:index-status',{detail:{localIndexes:value.localIndexes,following:value.following,sharingLocked:true}}));
   return;
  }
  if(e.data?.type==='gateway:navigate'){const frame=$('indexes-module');if(frame&&!frame.hidden&&frame.style.display!=='none'&&e.source===frame.contentWindow&&workspaceEchoAllowed&&!addressEdited&&Number.isSafeInteger(e.data.navigationId)&&e.data.navigationId===workspaceNavigationId&&typeof e.data.address==='string'){boot.from_satline=e.data.from||'';actionError(navigate(e.data.address));}}
 });
 const html=document.documentElement;
 function revealWorkspace(){
  delete html.dataset.gatewayCurtain;
  if(html.dataset.gatewayArriving==='true'){
   delete html.dataset.gatewayArriving;
   window.dispatchEvent(new Event('gateway:arrived'));
  }
 }
 function showArrival(){
  const node=$('gateway-arrival');if(!node)return revealWorkspace();
  let timer=0,paint=0,observer=null,closed=false;const release=[];
  const dismiss=()=>{if(closed)return;closed=true;node.hidden=true;delete node.dataset.active;clearTimeout(timer);cancelAnimationFrame(paint);observer?.disconnect();for(const remove of release)remove();dismissArrival=()=>{};revealWorkspace();};
  dismissArrival=dismiss;
  const visible=()=>document.visibilityState==='visible'&&!document.hidden;
  const obstructed=()=>document.body.classList.contains('gateway-entering')||document.querySelector('dialog[open],[aria-modal="true"],#global-status-popover:not([hidden])');
  const listen=(target,type,fn=dismiss)=>{target.addEventListener(type,fn,{capture:true,passive:true});release.push(()=>target.removeEventListener(type,fn,true));};
  const watchInput=target=>{for(const type of ['pointerdown','click','keydown','beforeinput','input','wheel'])listen(target,type);};
  try{
   const style=getComputedStyle(node);
   if(panelEmbedded||performance.getEntriesByType('navigation')[0]?.type==='back_forward'||!visible()||obstructed()||style.position!=='fixed'||style.pointerEvents!=='none'){dismiss();return;}
   if(matchMedia('(prefers-reduced-motion: reduce)').matches){dismiss();return;}
   watchInput(document);listen(window,'pagehide');listen(window,'popstate');listen(window,'hashchange');listen(window,'resize');listen(document,'visibilitychange',()=>{if(!visible())dismiss();});
   const frame=$('indexes-module');let frameDocument=null;
   const bindFrame=()=>{try{const next=frame?.contentDocument;if(next?.defaultView&&next!==frameDocument){frameDocument=next;watchInput(next.defaultView);}}catch{dismiss();}};
   if(frame){listen(frame,'load',bindFrame);bindFrame();}
   observer=new MutationObserver(()=>{if(obstructed())dismiss();});observer.observe(document.body,{subtree:true,attributes:true,attributeFilter:['open','aria-modal','class']});
   listen(node,'animationend',event=>{if(event.target===node)dismiss();});
   timer=setTimeout(dismiss,1150);
   paint=requestAnimationFrame(()=>{try{if(!visible()||obstructed())return dismiss();node.hidden=false;node.dataset.active='true';delete html.dataset.gatewayCurtain;clearTimeout(timer);timer=setTimeout(dismiss,1100);}catch{dismiss();}});
  }catch{dismiss();}
 }
 if(panelEmbedded)document.addEventListener('keydown',event=>{if(event.defaultPrevented||event.isComposing||event.repeat||event.ctrlKey||event.metaKey||event.altKey||event.shiftKey||event.target?.closest?.('input,textarea,select,[contenteditable]:not([contenteditable="false"])')||document.querySelector('dialog[open],[aria-modal="true"]'))return;if(event.code==='Backquote'||event.key==='Escape'){event.preventDefault();serviceMessage({type:'gateway:workspace-service-shortcut',code:event.code,key:event.key});}});
 if(boot.activation&&!panelEmbedded)api('/api/v1/activation',{id:boot.activation,stage:'ready',error:''}).catch(()=>{});
 // During first run, keep the workspace unmounted until the user enters.
 let started=false,waitForSetup;
 function enter(){
  if(started)return;
  started=true;clearTimeout(waitForSetup);
  actionError(navigate(boot.address,false));
  showArrival();
 }
 if(!panelEmbedded&&(boot.setup_first||panelParams.get('setup')==='1')){
  window.addEventListener('gateway:enter',enter,{once:true});
  window.addEventListener('gateway:setup-ready',e=>{
   clearTimeout(waitForSetup);
   if(!e.detail?.open)enter();
  },{once:true});
  // A failed setup script must never strand the window behind the curtain.
  waitForSetup=setTimeout(()=>{if(!$('gateway-setup')?.open)enter()},16000);
 }else enter();
})();

async function showSyncCoverage(){const root=document.getElementById('content');root.innerHTML='<section class="panel"><h1>Data coverage</h1><p>Headers identify the selected chain. Blocks are retrieved when requested and retained according to your cache settings.</p><p><a href="/?resolve=indexes.gateway">Open index coverage and settings</a></p></section>';}
