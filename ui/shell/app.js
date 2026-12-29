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
 let current='.gateway',sequence=0,settings=null,activityTimer=null,workspaceFrame=null,addressEdited=false,workspaceNavigationId=0,workspaceEchoAllowed=false;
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
 const pageLabels={indexes:'Overview',index:'Table',explorer:'Details',inspector:'Track inspector',peers:'Peers',settings:'Settings'};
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
 $('address').addEventListener('input',()=>{addressEdited=true;$('address-form').classList.add('editing-address')});
 $('address').addEventListener('keydown',e=>{
  if(e.key==='Escape'){e.preventDefault();addressEdited=false;$('address').value=current;$('address-form').classList.remove('editing-address');$('address').blur()}
 });
 const displayVersion=boot.version+(boot.candidate?' '+boot.candidate:'')+' · early access';
 $('version').textContent='v'+displayVersion;$('footer-status').textContent='Gateway '+displayVersion;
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
 async function navigate(address,history=true,serviceSection=null){
  dismissArrival();
  address=String(address||'.gateway').trim();
  if(/^(collections|alchemy|recipes?|recipe-editor)\.gateway$/i.test(address)||(!history&&/^#recipes?$/.test(location.hash)))address='table.gateway';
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
  if(!workspaceFrame)pageTitle(table?'index':({'table.gateway':'index','settings.gateway':'settings','peers.gateway':'peers','.gateway':'indexes','home.gateway':'indexes','indexes.gateway':'indexes'})[address]||'explorer');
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
  if(workspaceFrame){
   const resuming=workspaceFrame.hidden;
   workspaceFrame.hidden=false;
   workspaceFrame.style.display='';
   if(workspaceFrame.parentElement!==root)root.append(workspaceFrame);
   // A resume reloads index details and the Table. Normal navigation
   // stays in the same visible workspace with its existing progress poll.
   if(resuming)workspaceFrame.contentWindow.postMessage({type:'gateway:workspace-visibility',visible:true},location.origin);
   workspaceFrame.contentWindow.postMessage({type:'gateway:workspace-address',address,...options},location.origin);
   return;
  }
  const frame=document.createElement('iframe');frame.id='indexes-module';frame.className='module-frame indexes-frame';frame.title='Gateway timeline workspace';frame.allow='fullscreen';frame.setAttribute('allowfullscreen','');const params=new URLSearchParams({embedded:'1',focus:address,navigationId:String(options.navigationId||sequence)});if(revealBase){params.set('showBase','1');revealBase=false;}if(options.focus)params.set('focusPanel','1');if(options.serviceSection)params.set('serviceSection',options.serviceSection);if(options.table&&options.height!==null)params.set('height',options.height);frame.src='/indexes?'+params+(options.table?'#table':'');workspaceFrame=frame;root.replaceChildren(frame);
 }
 // Initial navigation and the embedded panel visibility message can overlap.
 let peersView=0;
 async function showPeers(){const ticket=sequence,view=++peersView;return window.GatewayWorkspace.connections({root,api,esc,num,btn,heading,badge,notice,toast,isCurrent:()=>ticket===sequence&&panelVisible&&view===peersView,schedule:fn=>{if(activityTimer)clearTimeout(activityTimer);if(panelVisible)activityTimer=setTimeout(fn,8000)}});}
 async function showSettings(){
 root.innerHTML='<div id="settings-body"><span class="loader"></span>Reading local settings…</div>';
 const ticket=sequence;
 try{
 const [p,sys]=await Promise.all([api('/api/v1/settings'),api('/api/v1/system/status')]);
 if(ticket!==sequence)return;
 settings=p.settings;
 const c=p.core,canServe=settings.bitcoin_serving_locked===false;
 const browse=(kind,label)=>`<button type="button" data-folder="${kind}">${label}</button>`;
 $('settings-body').innerHTML=`
 <form id="settings-form" class="stack">
  <section id="settings-providers" class="panel">
   <div class="section-head"><h2>Bitcoin connection</h2>${badge(c.connected?'Core connected':settings.network_disabled?'Offline':'Bitcoin peers',false)}</div>
   ${check('network-disabled','Disable outbound networking',settings.network_disabled,'Use local data while offline. Timeline runs that follow Bitcoin peers resume missing block downloads when you reconnect.')}
   ${check('sync-headers','Sync Bitcoin headers',settings.headers_paused===false,'Manage Block Headers on Timeline. Enabling sync here turns on Live. Pausing keeps your checked headers.')}
   ${field('bitcoin-peers','Manual Bitcoin peers',(settings.bitcoin_peers||[]).join(', '),'text','Optional. Separate host:port entries with commas.')}
   <details><summary>Advanced connection settings</summary>
   ${check('core-disabled','Do not use Bitcoin Core RPC',settings.core_disabled)}
   ${check('mount-disabled','Do not mount Core block files',settings.core_mount_disabled)}
   ${check('prepare-mount','Prepare mounted block files',settings.prepare_mounted_files)}
   <div class="form-grid">
   <div>${field('core-dir','Bitcoin Core data directory',settings.bitcoin_data_dir)}${browse('core','Browse Core folder')}</div>
   <div>${field('blocks-dir','Block directory override',settings.bitcoin_blocks_dir||'')}${browse('blocks','Browse blocks folder')}</div>
   ${field('rpc-port','RPC port',settings.rpc_port||8332,'number')}
   <div class="field"><label for="rpc-mode">Authentication</label><select id="rpc-mode"><option value="auto">Automatic</option><option value="cookie">Cookie</option><option value="userpass">Username and password</option></select></div>
   ${field('rpc-user','RPC username',settings.rpc_user||'')}
   ${field('rpc-password','RPC password','','password',settings.rpc_password_set?'Leave blank to retain the stored password.':'Cookie authentication usually needs no password.')}
   </div>
   <p class="small muted">${esc(c.error||(c.connected?'Core supplies chain authority through height '+num(c.height)+'.':'Gateway can connect directly to Bitcoin peers.'))}</p>
   ${check('mirror','Maintain independent headers while Core is connected',settings.maintain_header_mirror)}
   </details>
  </section>
  <section id="settings-storage" class="panel">
   <h2>Storage &amp; privacy</h2>
   <div id="settings-index-location">
    ${field('data-folder','Gateway data folder','','text','This profile holds settings, headers and Timeline blocks.')}
    ${field('recipe-folder','Index folder','','text','Select where to save Table fields, locators and lookups before indexing. Existing files stay in place.')}
    <div class="actions">${browse('gateway','Browse folders')}<button type="button" id="apply-index-folder">Apply index folder</button></div>
    <p role="status" id="folder-result"></p>
   </div>
   ${field('index-limit','Index budget (MiB)',settings.index_limit_mb||0,'number','One budget for full blocks, columns and lookups. Use 0 for available space. A limit pauses new writes and never prunes a permanent archive.')}
   <div id="gateway-source-panel"${boot.mobile?' hidden':''}>
    ${field('gateway-source','Earlier Gateway blocks (read-only)',settings.gateway_block_source||'','text','Choose the earlier Gateway Data folder, then save settings. Keep that client closed while indexing.')}
    <div class="actions">${browse('gateway-source','Browse source')}<button type="button" id="gateway-source-clear">Disconnect</button><button type="button" id="gateway-source-check">Check source</button></div>
    <p id="gateway-source-status" class="small muted" role="status"></p>
    <p class="small muted">Leave Raw Blocks off to build indexes without copying blocks. Disconnecting keeps both profiles and their indexes intact.</p>
   </div>
   ${field('archive-dir','Legacy block archive',settings.archive_dir||'','text','Separate block source for local reads. Changing this leaves Timeline and Bitcoin Core blocks in place.')}
   ${field('cache-cap','Cache limit (MiB)',settings.storage_cap_mb,'number','Use 0 for unlimited storage. This limit excludes retained raw blocks.')}
   <p class="small muted" id="raw-storage-authority">Full blocks follow Timeline. Explorer and index requests use this setting. Blocks already saved stay until you remove them or the selected rolling window expires. Bitcoin Core files stay untouched.</p>
   ${toggle('private-mode','Private cache',settings.privacy_mode,'Keep newly cached blocks private. Existing private blocks stay private.')}
   ${canServe?check('share-cache','Allow serving public cached blocks',settings.share_cache)+toggle('serve-data','Serve Bitcoin data to Bitcoin peers',settings.serve_data,'Private cache objects are excluded.')+window.GatewayWorkspace.servingStatus(p.bitcoin_p2p):''}
  </section>
  <div class="actions"><button class="primary" type="submit">Save settings</button></div>
 </form>
 <section id="settings-recipe" class="panel">
  <h2>Base recipe</h2><p class="small muted">Choose the Timeline data to keep. Saving starts indexing when online and unpaused. Raw blocks can use substantial bandwidth and disk space.</p>
  <label class="field">Collect<select id="base-choice" disabled><option value="headers">Headers only</option><option value="blocks">Full blocks</option></select></label>
  <p id="base-estimate" class="small muted"></p>
  <button type="button" id="base-apply" class="primary" disabled>Save Base recipe</button>
  <p role="status" id="base-result"></p>
 </section>
 <section id="settings-startup" class="panel"><h2>Desktop startup</h2>
  <p>Open Gateway automatically when you sign in to Windows.</p>
  <button data-system="startup" data-enabled="${!sys.run_on_startup}" ${sys.supported===false?'disabled':''}>${sys.run_on_startup?'Stop starting Gateway on sign-in':'Start Gateway on sign-in'}</button>
  <details><summary>Integration diagnostics</summary><pre>${esc(JSON.stringify(sys,null,2))}</pre></details>
 </section>
 <section id="updates-settings" data-settings-section="updates" class="panel"></section>
 <details class="settings-more"><summary>More options</summary><div class="actions"><button type="button" data-gateway-setup>Resume guided setup</button><button type="button" id="settings-legacy">Legacy settings</button></div></details>`;
 window.GatewayTheme.mountSettings();
 const body=$('settings-body'),base=$('base-choice'),apply=$('base-apply'),folder=$('recipe-folder');
 if(boot.mobile){
  $('core-disabled').closest('details').hidden=true;
  folder.readOnly=true;
  folder.closest('.field')?.querySelector('small')?.remove();
  $('settings-index-location').querySelector('.actions').before(document.createTextNode('Choose a folder on the desired drive. Gateway uses its app folder there. Existing indexes stay in place.'));
 }
 let reading=false,baseInfo=null;
 function estimate(){
   if(!baseInfo)return;
   const full=base.value==='blocks',cost=window.GatewayFirstRecipe.estimate(baseInfo);
   $('base-estimate').textContent=full?'Full history uses '+cost.blocks+'. Each block includes its header and transactions.':'Headers use '+cost.headers+'. Fetch transactions on demand.';
   $('base-estimate').textContent+=' '+window.GatewayFirstRecipe.storage(baseInfo,full);
 }
 base.onchange=estimate;
 async function readBase(){
  if(reading)return;
  reading=true;
  base.disabled=apply.disabled=true;
  try{
   const info=await api('/api/v1/setup');if(!body.isConnected)return;
   baseInfo=info;
   base.value=(info.progress.first_recipe?.blocks??info.retention.enabled)?'blocks':'headers';
   base.disabled=apply.disabled=!!info.retention.locked;
   $('base-result').textContent=info.retention.locked?'Finish the current run to change this recipe.':'';
   estimate();
  }catch(e){if(body.isConnected)$('base-result').textContent=e.message}
  finally{reading=false}
 }
 apply.onclick=async()=>{
  const full=base.value==='blocks';base.disabled=apply.disabled=true;
  try{
   baseInfo=await window.GatewayFirstRecipe.save({headers:true,hashes:true,blocks:full,fullHistory:full},true,baseInfo.retention.revision);
   if(!body.isConnected)return;
   estimate();
   if(panelEmbedded)parent.postMessage({type:'gateway:base-recipe-ready'},location.origin);
   $('base-result').textContent=settings.network_disabled?'Saved. Enable outbound networking to sync.':settings.headers_paused?'Saved. Arm Block Headers on Timeline when ready.':'Saved. Open Timeline to follow indexing.';
  }catch(e){if(body.isConnected)$('base-result').textContent=e.message}
  finally{base.disabled=apply.disabled=!!baseInfo?.retention.locked}
 };
 const profileFolder=$('data-folder'),archiveFolder=$('archive-dir');
 const oldSource=$('gateway-source'),sourceStatus=$('gateway-source-status');
 let sourceRevision=0;
 async function showSource(){
  const revision=++sourceRevision,path=oldSource.value.trim();
  if(path!==(settings.gateway_block_source||'')){
   sourceStatus.textContent=path?'Save settings to check and connect this source.':'Save settings to disconnect the source.';
   return;
  }
  if(!path){sourceStatus.textContent='No earlier profile connected.';return}
  sourceStatus.textContent='Reading the block catalog…';
  try{
   const state=await api('/api/v1/settings/gateway-source');
   if(revision!==sourceRevision||!body.isConnected)return;
   const ranges=state.ranges||[],span=ranges.slice(0,3).map(r=>num(r.from)+(r.from===r.to?'':'–'+num(r.to))).join(', ');
   sourceStatus.textContent=state.connected?num(state.count)+' blocks catalogued · '+span+(ranges.length>3||state.truncated?', …':'')+'. Blocks are checked on use.':'No earlier profile connected.';
  }catch(err){if(revision===sourceRevision&&body.isConnected)sourceStatus.textContent='Source unavailable. '+err.message}
 }
 oldSource.oninput=showSource;
 $('gateway-source-clear').onclick=()=>{oldSource.value='';showSource()};
 $('gateway-source-check').onclick=showSource;
 if(!boot.mobile)showSource();
 profileFolder.readOnly=true;
 folder.placeholder='Uses Gateway data folder';
 let edited=false;
 folder.addEventListener('input',()=>{edited=true;});
 async function loadLocations(){
  try{
   const info=await api('/api/v1/setup');
   if(!body.isConnected)return;
   const root=info.data_directory||'';
   profileFolder.value=root;
   if(!edited&&!folder.value)folder.value=info.index_directory||root;
   archiveFolder.placeholder=root?root+(root.includes('\\')?'\\':'/')+'archive':'Default Gateway archive';
  }catch(err){if(body.isConnected)$('folder-result').textContent=err.message}
 }
 loadLocations();
 for(const btn of body.querySelectorAll('[data-folder]'))btn.onclick=()=>actionError((async()=>{
  const kind=btn.dataset.folder,target={gateway:folder,core:$('core-dir'),blocks:$('blocks-dir'),'gateway-source':oldSource}[kind];
  const picked=boot.mobile&&kind==='gateway'?await window.GatewayFirstRecipe.chooseVolume():await api('/api/v1/setup/folder',{kind});
  if(picked.path){target.value=picked.path;if(target===oldSource)showSource()}
 })());
 $('apply-index-folder').onclick=async e=>{
  const button=e.currentTarget,result=$('folder-result');button.disabled=true;
  try{
   if(!folder.value.trim())throw Error('Choose a folder first.');
   const saved=await api('/api/v1/setup/index-folder',{directory:folder.value.trim()});
   folder.value=saved.index_directory;result.textContent='Index folder saved.';await readBase();
  }catch(error){result.textContent=error.message}finally{button.disabled=false}
 };
 window.GatewayWorkspace.organizeSettings(root,key=>{if(key==='recipe')readBase()});
 window.GatewayUpdates.mount($('updates-settings'));if(panelEmbedded&&panelSection==='updates')document.querySelector('.settings-sections [data-settings-section="updates"]')?.click();
 let managedPeers=settings.network_disabled_by_core===true;
 $('network-disabled').onchange=()=>{managedPeers=false};
 $('core-disabled').onchange=()=>{if(managedPeers)$('network-disabled').checked=!$('core-disabled').checked};
 $('rpc-mode').value=settings.rpc_auth_mode||'auto';
 const form=$('settings-form');
 const limit=$('index-limit');limit.required=true;limit.min='0';limit.step='1';limit.max='8589934591';
 const cap=$('cache-cap');
 cap.required=settings.storage_cap_mb!=null;
 cap.min='0';
 cap.step='1';
 const values=()=>({
  core_disabled:$('core-disabled').checked,core_mount_disabled:$('mount-disabled').checked,
  network_disabled:$('network-disabled').checked,network_disabled_by_core:managedPeers&&$('network-disabled').checked,
  headers_paused:!$('sync-headers').checked,
  bitcoin_peers:$('bitcoin-peers').value.split(',').map(x=>x.trim()).filter(Boolean),
  bitcoin_data_dir:$('core-dir').value,bitcoin_blocks_dir:$('blocks-dir').value,
  rpc_port:Number($('rpc-port').value),rpc_auth_mode:$('rpc-mode').value,
  rpc_user:$('rpc-user').value,rpc_password:$('rpc-password').value,
  maintain_header_mirror:$('mirror').checked,archive_dir:$('archive-dir').value,gateway_block_source:oldSource.value.trim(),
  index_limit_mb:limit.valueAsNumber,storage_cap_mb:cap.valueAsNumber,prepare_mounted_files:$('prepare-mount').checked,
  privacy_mode:$('private-mode').checked,...(canServe?{share_cache:$('share-cache').checked,serve_data:$('serve-data').checked}:{})
 });
 // Compare with the rendered controls. Other panels can change profile settings
 // while this one is open, including the user's decision to stay offline.
 const initial=values(),saveButton=form.querySelector('button[type="submit"]');
 const saveError=document.createElement('p');
 saveError.className='update-error';
 saveError.setAttribute('role','alert');
 saveError.hidden=true;
 saveButton.parentElement.before(saveError);
 form.onsubmit=async e=>{
  e.preventDefault();
  if(!form.isConnected||saveButton.disabled)return;
  const current=values();
  const changes=Object.fromEntries(Object.entries(current).filter(([key,value])=>JSON.stringify(value)!==JSON.stringify(initial[key])));
  if('network_disabled' in changes)changes.network_disabled_by_core=current.network_disabled_by_core;
  // The success path reloads this form. Keep edits stable until the
  // response and preserve the release locks on any failed attempt.
  const enabled=[...form.elements].filter(control=>!control.disabled);
  const focused=document.activeElement;
  saveError.hidden=true;
  saveError.textContent='';
  form.setAttribute('aria-busy','true');
  for(const control of enabled)control.disabled=true;
  saveButton.textContent='Saving…';
  try{
   const response=await api('/api/v1/settings',changes);
   if(!form.isConnected)return;
   settings=response.settings||settings;
   $('rpc-password').value='';
   if(settings.rpc_password_set)$('rpc-password').closest('.field').querySelector('small').textContent='Leave blank to retain the stored password.';
   const label=form.querySelector('#settings-providers .section-head');
   if(response.core)label.innerHTML='<h2>Bitcoin connection</h2>'+badge(response.core.connected?'Core connected':settings.network_disabled?'Offline':'Bitcoin peers',false);
   oldSource.value=settings.gateway_block_source||'';
   if(!boot.mobile&&'gateway_block_source' in changes)showSource();
   Object.assign(initial,values());
   if(canServe&&response.bitcoin_p2p){
    const status=form.querySelector('[data-bitcoin-serving-status]');
    if(status)status.outerHTML=window.GatewayWorkspace.servingStatus(response.bitcoin_p2p);
   }
   for(const control of enabled)control.disabled=false;
   form.removeAttribute('aria-busy');
   saveButton.textContent='Save settings';
   toast('Settings saved.');
  }catch(error){
   if(!form.isConnected)return;
   for(const control of enabled)control.disabled=false;
   form.removeAttribute('aria-busy');
   saveButton.textContent='Save settings';
   saveError.hidden=false;
   saveError.textContent=error.message;
   if(form.contains(focused)&&document.activeElement===document.body&&document.hasFocus())focused.focus({preventScroll:true});
  }
 };
 const startup=body.querySelector('[data-system]');
 startup.onclick=()=>actionError((async()=>{
  startup.disabled=true;
  try{
   const state=await api('/api/v1/system/startup',{enabled:startup.dataset.enabled==='true'});
   startup.dataset.enabled=String(!state.run_on_startup);
   startup.textContent=state.run_on_startup?'Stop starting Gateway on sign-in':'Start Gateway on sign-in';
   body.querySelector('#settings-startup pre').textContent=JSON.stringify(state,null,2);
  }finally{startup.disabled=false}
 })());
 }catch(e){notice(e.message,true)}}
 document.addEventListener('click',e=>{const route=e.target.closest('[data-route]');if(route){e.preventDefault();actionError(navigate(route.dataset.route,true,route.hasAttribute('data-updates-open')?'updates':null));}});
 $('address-form').onsubmit=e=>{e.preventDefault();$('address').blur();actionError(navigate($('address').value))};$('back').onclick=()=>history.back();
 let copyNotice='',copyAttempt=0;
 $('copy-address').onclick=async event=>{
  const attempt=++copyAttempt,address=current,button=event.currentTarget;
  try{
   await navigator.clipboard.writeText(address);
   if(attempt!==copyAttempt||address!==current)return;
   if(copyNotice&&$('notice').textContent===copyNotice)notice('');
   toast('Resource address copied.');
  }catch{
   if(attempt!==copyAttempt||address!==current)return;
   const field=$('address');
   if(field.value===address&&document.activeElement===button){
    field.focus();
    field.select();
    copyNotice='Clipboard unavailable. Copy the selected address manually.';
   }else copyNotice='Clipboard unavailable. Copy this address manually: '+address;
   notice(copyNotice,true);
  }
 };
 window.onpopstate=e=>actionError(navigate(e.state?.address||new URLSearchParams(location.search).get('resolve')||'.gateway',false));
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
  if(e.data?.type==='gateway:workspace-intent'){const frame=$('indexes-module');if(frame&&e.source===frame.contentWindow&&!frame.hidden&&frame.style.display!=='none'&&document.activeElement===frame&&Number.isSafeInteger(e.data.navigationId)&&e.data.navigationId===workspaceNavigationId){addressEdited=false;$('address-form').classList.remove('editing-address');sequence++;workspaceEchoAllowed=true;}return;}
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
 let started=false,waitForSetup,revealBase=false;
 function enter(event){
  if(started)return;
  revealBase=event?.detail?.revealBase===true;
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
