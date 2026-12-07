'use strict';
// Isolated browser acceptance. Every integration response is a fixture; no
// registration, external request or installed application is changed.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),http=require('node:http');
const root=path.resolve(__dirname,'..');
const playwright=(()=>{try{return require('playwright')}catch{return require(path.join(os.homedir(),'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules','playwright'))}})();
const browserPath=[process.env.GATEWAY_TEST_BROWSER,playwright.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft','Edge','Application','msedge.exe'),path.join(process.env[k],'Google','Chrome','Application','chrome.exe')]:[])].find(p=>p&&fs.existsSync(p));
const outIndex=process.argv.indexOf('--out'),out=outIndex>=0?path.resolve(process.argv[outIndex+1]):null;if(out)fs.mkdirSync(out,{recursive:true});
async function run(){
 const server=http.createServer((req,res)=>{res.writeHead(500);res.end('Unexpected fixture request')});await new Promise(r=>server.listen(0,'127.0.0.1',r));const origin='http://127.0.0.1:'+server.address().port;
 const browser=await playwright.chromium.launch({headless:true,executablePath:browserPath});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:900},hasTouch:true,reducedMotion:'reduce'}),errors=[],mutations=[];let settingsGate,recipeFailure=false,settingsFailure=false,routingAttempt=0,launchFailure=true;
  let settings={core_disabled:true,core_mount_disabled:true,bitcoin_data_dir:'C:\\fixture-core',rpc_port:8332,network_disabled:false,cache_blocks:false,privacy_mode:true,share_cache:false,serve_data:false,onboarded:false,bitcoin_peers:[]};
  let progress={schema:2,stage:0,flow_stage:0,completed:false,integration_reviewed:false,browser:'edge',profile:'Default'},system={supported:true,run_on_startup:false,god_protocol:false,bitcoin_domain_rule:false};
  let indexDir='C:\\fixture-profile',filesFound=false,retention={enabled:false,revision:0,locked:false};
  let native=false,headerHeight=1,measurePolling=false,networkFailure=false;const pollTimes={network:[],readiness:[]};
  const browserState=()=>({native_active:native,companion_path:'C:\\fixture\\browser-companion',namespaces:[{suffix:'.bitcoin'},{suffix:'.gateway'},{suffix:'.bitmap'}],browsers:[{id:'edge',name:'Edge',installed:true,native_registered:routingAttempt>0},{id:'chrome',name:'Chrome',installed:false,native_registered:false}]});
  const snapshot=()=>({index_directory:indexDir,mode:portable?'portable':'installed',portable_preview:portable,show_automatically:!progress.completed,settings,progress,system,browser:browserState(),core:{connected:false},core_store:{},retention,mounted_preparation:{block_files_found:filesFound},data_directory:'C:\\fixture-profile'});
  let failOpen,portable=false;
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/*',async route=>{
   const request=route.request(),url=new URL(request.url()),method=request.method(),body=method==='POST'?request.postDataJSON():null;
   if(url.origin!==origin)throw Error('External request '+url);
   const reply=(value,status=200,type='application/json')=>route.fulfill({status,contentType:type,body:type==='application/json'?JSON.stringify(value):value});
   if(url.pathname==='/')return reply(fs.readFileSync(path.join(root,'ui/shell/index.html'),'utf8').replace('__GATEWAY_BOOTSTRAP__',JSON.stringify({version:'0.6.5-test',address:url.searchParams.get('resolve')||'.gateway'})),200,'text/html');
   if(url.pathname.startsWith('/shell/')){const file=path.join(root,'ui',url.pathname);return route.fulfill({status:200,contentType:url.pathname.endsWith('.js')?'application/javascript':url.pathname.endsWith('.css')?'text/css':'image/svg+xml',body:fs.readFileSync(file)})}
   if(method==='POST')mutations.push({path:url.pathname,body});
   if(measurePolling&&method==='GET'){if(url.pathname==='/api/v1/network')pollTimes.network.push(performance.now());if(url.pathname==='/api/v1/setup')pollTimes.readiness.push(performance.now())}
   if(url.pathname==='/api/v1/setup/index-folder'){indexDir=body.directory;return reply({index_directory:indexDir})}
   if(url.pathname==='/api/v1/setup/folder')return reply({path:'C:\\new-'+body.kind});
   if(url.pathname==='/api/v1/setup'){
    if(failOpen&&method==='GET'){
     const gate=failOpen;failOpen=null;
     await gate;
     return reply({error:'Unavailable <fixture>'},503);
    }
    if(body?.action==='browser-routing'){routingAttempt++;system={...system,god_protocol:true,bitcoin_domain_rule:routingAttempt>1};return reply({...snapshot(),integration_result:{complete:routingAttempt>1,steps:[{id:'edge',name:'Edge native host',success:true},{id:'namespaces',name:'Gateway browser namespaces',success:routingAttempt>1,error:routingAttempt===1?'Administrator cancelled':''}]}})}
    if(body?.action==='retention')throw Error('Setup unexpectedly requested a standalone raw track');
    if(recipeFailure&&body?.first_recipe)return reply({error:'Recipe unavailable'},500);
    if(body?.first_recipe&&body.first_recipe.blocks!==retention.enabled)retention={...retention,enabled:body.first_recipe.blocks,revision:retention.revision+1};
    if(body?.action==='save'){progress={...progress,...body};delete progress.action}
    if(body?.action==='complete'){progress.completed=true;settings.onboarded=true}
    return reply(snapshot());
   }
   if(url.pathname==='/api/v1/settings'){if(body){if(settingsGate)await settingsGate;if(settingsFailure)return reply({error:'Settings could not be saved'},500);settings={...settings,...body}}return reply({settings,core:{connected:false},core_store:{},bitcoin_p2p:{locked:!!settings.bitcoin_serving_locked,enabled:settings.serve_data,requested:settings.serve_data,listen_port:settings.serve_data?48444:0,automatic_port:settings.serve_data}})}
   if(url.pathname==='/api/v1/system/startup')return reply({error:'Gateway On Demand launcher missing'},500);
   if(url.pathname==='/api/v1/system/status')return reply(system);
   if(url.pathname==='/api/v1/browser/status')return reply(browserState());
   if(url.pathname==='/api/v1/browser/open-setup')return launchFailure?reply({error:'Selected browser launch unavailable'},404):reply({state:'manual_navigation_required',manual_url:'edge://extensions/'});
   if(url.pathname==='/api/v1/network'&&networkFailure)return reply({error:'Network fixture unavailable'},503);
   if(url.pathname==='/api/v1/network')return reply({enabled:false,connected:0,gateway_connected:0,headers:{header_height:headerHeight,header_target_height:2,header_state:headerHeight===2?'current':'catching_up'}});
   if(['/api/v1/index/status','/api/v1/index/progress'].includes(url.pathname))return reply({definitions:[],live:[],instances:[],job:{}});
   if(url.pathname==='/api/v1/updates/status')return reply({state:'not_configured',configured:false,channels:[]});
   if(url.pathname==='/api/v1/appearance')return reply({theme:'light',default:'light'});
   return reply({error:'Unexpected request '+method+' '+url.pathname},500);
  });
  page.setDefaultTimeout(8000);
  await page.goto(origin);await page.locator('#gateway-setup[open]').waitFor();
  assert.equal(await page.locator('#setup-title').innerText(),'Your Bitcoin connection');assert.equal(await page.locator('#setup-explore').count(),0);assert.equal(await page.locator('#setup-core-options').isVisible(),false);assert.equal(mutations.length,0);
  assert.equal(await page.locator('#header-warning').evaluate(el=>el.hidden),false,'Header warning is populated in the status popover');
  const observed=await page.evaluate(()=>GatewayNetworkSnapshot.observedAt);
  networkFailure=true;
  await page.waitForFunction(()=>document.getElementById('network-summary').textContent==='Connection status unavailable');
  const failed=await page.evaluate(()=>{
   document.dispatchEvent(new CustomEvent('gateway:index-status',{detail:{localIndexes:2,following:1}}));
   document.dispatchEvent(new Event('gateway:dev-mode'));
   const text=id=>document.getElementById(id).textContent;
   return {observed:GatewayNetworkSnapshot.observedAt,summary:text('network-summary'),progress:text('header-progress'),
    warning:!document.getElementById('header-warning').hidden,technical:text('network-technical')};
  });
  assert.deepEqual(failed,{observed,summary:'Connection status unavailable',progress:'Network fixture unavailable',warning:false,technical:''});
  networkFailure=false;headerHeight=2;
  await page.waitForFunction(before=>GatewayNetworkSnapshot.observedAt>before&&document.querySelector('#header-warning').hidden,observed);
  assert.match(await page.locator('#network-summary').textContent(),/2 local indexes/);
  const headerLabels=await page.evaluate(()=>{
   const network=window.GatewayNetworkSnapshot.value,original={...network};
   const render=(changes={},headers={})=>{
    Object.assign(network,{enabled:true,connected:1,headers_user_paused:false,...changes,headers:{...original.headers,...headers}});
    document.dispatchEvent(new Event('gateway:dev-mode'));
    return document.querySelector('#network-summary').textContent.split('Headers: ')[1].split(' · ')[0];
   };
   try{
    return [render({enabled:false}),render({headers_user_paused:true}),render({connected:0}),
     render({},{error:'timeout'}),render({},{syncing:true}),render({},{header_target_height:3}),
     render({},{header_state:'connecting'}),render()];
   }finally{
    delete network.headers_user_paused;Object.assign(network,original);
    document.dispatchEvent(new Event('gateway:dev-mode'));
   }
  });
  assert.deepEqual(headerLabels,['offline','paused','freshness unknown','error','syncing','behind','connecting','current']);
  const id=name=>page.locator('#setup-'+name),jump=async offset=>{
   const rail=page.locator('.rail-slot:not([hidden])'),active=await rail.evaluateAll(items=>items.findIndex(el=>el.classList.contains('centred')));
   await rail.nth(active+offset).locator('.rail-pick').click();
   await page.waitForFunction(()=>document.getElementById('gateway-setup').getAttribute('aria-busy')==='false');
  },next=()=>jump(1),back=()=>jump(-1);
  assert.equal(await page.locator('#setup-next').isVisible(),false);
  const transform=selector=>page.locator(selector).evaluate(el=>getComputedStyle(el).transform+' '+getComputedStyle(el).rotate);
  async function hoverMotion(button,selector){
   await page.mouse.move(1,1);
   const before=await transform(selector);
   await page.emulateMedia({reducedMotion:'no-preference'});
   await button.hover();
   await page.waitForFunction(({selector,before})=>['transform','rotate'].map(k=>getComputedStyle(document.querySelector(selector))[k]).join(' ')!==before,{selector,before});
   await page.emulateMedia({reducedMotion:'reduce'});
   assert.equal(await transform(selector),before,'reduced motion ignores hover transform on '+selector);
  }
  await hoverMotion(id('pedestal'),'#setup-pedestal .medallion');
  const active=()=>page.locator('.centred').getAttribute('data-slot');
  const size=async i=>(await page.locator('.rail-slot[data-slot="'+i+'"]>:first-child').boundingBox()).width;
  await page.emulateMedia({reducedMotion:'no-preference'});
  const railBox=await id('index').boundingBox();
  const drift=async pos=>{
   await page.mouse.move(railBox.x+railBox.width*pos,railBox.y+railBox.height*.23);
   return id('index').evaluate(el=>parseFloat(el.style.getPropertyValue('--drift')));
  };
  assert(await drift(.47)>0&&await drift(.53)<0,'responsive inside centre');
  assert(await drift(.15)>60&&await drift(.85)<-60,'strong sideways travel with gentle centre');
  await page.emulateMedia({reducedMotion:'reduce'});assert.equal(await drift(.48),0);
  const large=await size(0),small=await size(2);
  await page.locator('.rail-pick[data-stage="2"]').hover();
  await page.waitForTimeout(360);
  assert.equal(await active(),'0');
  assert.equal(await size(0),large);
  assert(await size(2)>small*1.3);
  await page.mouse.move(1,1);
  assert.equal(mutations.length,0,'hover never commits a choice');
  await page.getByRole('button',{name:'Switch to Bitcoin Core'}).click();assert.equal(await page.locator('.rail-slot:not([hidden])').count(),6);
  await page.getByRole('button',{name:'Switch to Gateway'}).click();
  assert.equal(await page.locator('.rail-slot:not([hidden])').count(),6);
  assert.equal(await page.locator('#source-route').count(),0);
  assert.equal(retention.enabled,false);
  await id('close').click();assert.equal(progress.completed,false);assert.equal(mutations.length,0,'cancel does not change setup');
  await page.locator('#runtime-status').click();
  await page.locator('#network-technical').evaluate(node=>{node.closest('details').open=true});
  const technical=await page.locator('#network-technical').evaluate(node=>{
   const selection=getSelection();
   selection.selectAllChildren(node);
   const initial=selection.toString(),observer=new MutationObserver(()=>{});
   observer.observe(document.getElementById('network-details'),{subtree:true,childList:true,characterData:true});
   for(let i=0;i<4;i++)document.dispatchEvent(new Event('gateway:dev-mode'));
   const changes=observer.takeRecords().length;
   observer.disconnect();
   const selected=!!initial&&initial===selection.toString();
   selection.removeAllRanges();
   return {changes,selected};
  });
  console.log('Unchanged network details',technical);
  assert.deepEqual(technical,{changes:0,selected:true});
  // Hold the source save while clicking the newly centred scan control.
  let release;
  const paused=new Promise(resolve=>{release=resolve});
  const sourceSave=page.waitForRequest(r=>r.method()==='POST'&&r.url()===origin+'/api/v1/settings');
  settings.storage_cap_mb=1024;
  await page.route('**/api/v1/settings',async route=>{
   if(route.request().method()==='POST')await paused;
   await route.fallback();
  });
  await page.reload();await id('pedestal').waitFor();
  await page.locator('.rail-pick[data-stage="2"]').click();
  assert.equal(await active(),'2');
  await id('blocks').click({timeout:1800});
  assert.equal(await id('blocks').isChecked(),true);
  assert.equal(await id('headers').isChecked(),false);
  const sourceEdit=(await sourceSave).postDataJSON();
  settings={...settings,storage_cap_mb:384,privacy_mode:false,network_disabled:true,bitcoin_peers:['127.0.0.1:18444']};
  release();await page.waitForFunction(()=>document.querySelector('#gateway-setup').getAttribute('aria-busy')==='false');
  assert.equal(settings.storage_cap_mb,384);
  assert.equal(settings.network_disabled,true,'Source save undid a new offline choice');
  assert.equal(settings.privacy_mode,false,'Source save replaced a concurrent privacy edit');
  assert.deepEqual(settings.bitcoin_peers,['127.0.0.1:18444']);
  assert(!Object.hasOwn(sourceEdit,'privacy_mode')&&!Object.hasOwn(sourceEdit,'storage_cap_mb')&&!Object.hasOwn(sourceEdit,'bitcoin_peers'));
  settings={...settings,privacy_mode:true,network_disabled:false,bitcoin_peers:[]};
  await page.unroute('**/api/v1/settings');
  await back();await back();
  filesFound=true;await page.reload();await id('pedestal').waitFor();
  if(out)await page.screenshot({path:path.join(out,'setup-connection.png')});
  await next();await id('choose-core').waitFor();
  assert.equal(await id('core-rpc').isVisible(),false);
  await hoverMotion(id('choose-gateway'),'#setup-choose-gateway .folder-paper');
  await hoverMotion(id('choose-gateway'),'#setup-choose-gateway .folder-lid');
  await id('choose-gateway').click();await page.waitForFunction(()=>document.querySelector('#setup-index-dir').value.endsWith('new-gateway'));
  await id('choose-core').click();await page.waitForFunction(()=>document.querySelector('#setup-core-dir').value.endsWith('new-core'));
  await page.locator('#setup-advanced summary').click();
  assert.equal(await id('mount').isChecked(),true);
  assert.equal(await id('core-rpc').isChecked(),true);
  await id('choose-blocks').click();
  await id('mount').uncheck();await id('core-rpc').uncheck();
  const originalFolder=indexDir,attemptStart=mutations.length;
  const folderWrites=()=>mutations.slice(attemptStart).filter(x=>x.path==='/api/v1/setup/index-folder').length;
  await next();await id('error').getByText(/Choose Core RPC/).waitFor();
  assert.equal(folderWrites(),0,'An invalid Core selection must not create or switch the index folder');
  assert.equal(indexDir,originalFolder);
  assert.equal(mutations.slice(attemptStart).filter(x=>x.path==='/api/v1/settings').length,0);
  assert((await id('index-dir').inputValue()).endsWith('new-gateway'));

  await id('core-rpc').check();assert.equal(await id('rpc').isVisible(),true);assert.equal(await id('block-dir').isVisible(),false);
  await id('core-rpc').uncheck();await id('mount').check();
  settingsFailure=true;await next();await id('error').getByText(/Settings could not/).waitFor();
  settingsFailure=false;await next();await id('headers').waitFor();
  assert.equal(folderWrites(),1,'Retry after a settings failure must reuse the saved index folder');
  assert(indexDir.endsWith('new-gateway'));assert.equal(settings.core_disabled,true);assert.equal(settings.core_mount_disabled,false);assert.equal(settings.network_disabled,false,"Files-only Core keeps direct peers enabled");
  assert.equal(settings.prepare_mounted_files,true);assert(settings.bitcoin_blocks_dir.endsWith('new-blocks'));
  assert.equal(await id('headers').isChecked(),true);assert.equal(await id('blocks').isChecked(),false);
  assert.deepEqual(await page.locator('.vessel [data-level]').evaluateAll(nodes=>nodes.map(n=>n.dataset.level).sort()),['blocks','headers']);
  assert.equal(await page.locator('.vessel .gem').count(),0);
  const readout=async (title,unit)=>{
   assert.equal(await page.locator('#scan-title').innerText(),title);
   assert.match(await page.locator('#scan-estimate').innerText(),unit);
   assert.equal(await page.locator('#gateway-setup').getByText(/≈/).count(),1);
  };
  await readout('Headers only',/MB/);
  await id('blocks').hover();await readout('Raw blocks',/GB/);
  assert.equal(await id('headers').isChecked(),true);
  await page.mouse.move(1,1);await readout('Headers only',/MB/);
  await id('blocks').focus();await readout('Raw blocks',/GB/);
  await id('headers').focus();await readout('Headers only',/MB/);
  for(const extra of [{altKey:true},{ctrlKey:true},{metaKey:true},{shiftKey:true},{isComposing:true},{cancelled:true}]){
   const state=await id('headers').evaluate((n,options)=>{
    const event=new KeyboardEvent('keydown',{key:'ArrowLeft',bubbles:true,cancelable:true,...options});
    if(options.cancelled)event.preventDefault();
    return {handled:!n.dispatchEvent(event),focused:document.activeElement===n,checked:n.getAttribute('aria-checked')};
   },extra);
   assert.deepEqual(state,{handled:!!extra.cancelled,focused:true,checked:'true'},'Storage changed for '+JSON.stringify(extra));
  }
  await id('blocks').click();assert.equal(await id('headers').isChecked(),false);
  await id('headers').hover();await readout('Headers only',/MB/);
  await page.mouse.move(1,1);await readout('Raw blocks',/GB/);
  await id('blocks').press('ArrowLeft');assert.equal(await id('headers').isChecked(),true);
  await id('blocks').click();
  for(const width of [1280,390,320]){
   await page.setViewportSize({width,height:780});
   assert(await id('body').evaluate(el=>el.scrollWidth<=el.clientWidth+1),'no horizontal overflow at '+width);
   if(width===390){
    await id('headers').tap();await readout('Headers only',/MB/);assert(await id('headers').isChecked());
    await id('blocks').tap();await readout('Raw blocks',/GB/);assert(await id('blocks').isChecked());
   }
   if(out)await page.screenshot({path:path.join(out,'setup-recipe-'+width+'.png')});
  }
  await page.setViewportSize({width:1280,height:900});
  await back();await back();await page.getByRole('button',{name:'Switch to Gateway'}).click();
  assert.equal(retention.enabled,false);
  // A second workspace explicitly went offline while this setup page was open.
  settings={...settings,network_disabled:true,network_disabled_by_core:false};
  await next();await id('index-dir').waitFor();
  assert.equal(settings.network_disabled,true,'Continuing Setup respects the latest manual offline choice');
  assert.equal(settings.network_disabled_by_core,false);
  assert.equal(await id('core-options').isVisible(),false);
  assert.equal(await id('index-dir').inputValue(),indexDir);
  await id('index-dir').fill('D:\\Manual');
  await next();await id('headers').waitFor();
  assert.equal(indexDir,'D:\\Manual');
  assert.equal(await id('blocks').isChecked(),true);
  recipeFailure=true;await next();await id('error').getByText(/Recipe unavailable/).waitFor();
  assert.equal(progress.completed,false);
  recipeFailure=false;await next();await id('startup').waitFor();
  assert.deepEqual(await page.evaluate(()=>window.GatewayFirstRecipe.load()),{hashes:true,headers:true,blocks:true,fullHistory:true});
  assert.equal(settings.network_disabled,true);assert.equal(settings.prepare_mounted_files,false);
  assert.equal(await page.locator('.centred').getAttribute('data-slot'),'3');
  await hoverMotion(id('startup'),'#setup-startup .sun');
  assert.equal(await id('startup').isChecked(),false,'fresh installed mode must not imply startup consent');
  await id('startup').click();
  await next();await id('companion').waitFor();
  assert.equal(await page.locator('.centred').getAttribute('data-slot'),'4');
  assert.match(await id('error').innerText(),/still enter Gateway/);
  assert.equal(await id('startup').getAttribute('aria-checked'),'false');
  assert.equal(await id('routing').isVisible(),false);
  await id('companion').click();
  await page.evaluate(()=>{
   const selection=getSelection();
   selection.selectAllChildren(document.getElementById('setup-routing-state'));
   window.registrationSelection=selection.toString();
   window.readinessEdits=0;
   window.readinessObserver=new MutationObserver(items=>{readinessEdits+=items.length});
   readinessObserver.observe(document.getElementById('companion-options'),{childList:true,characterData:true,subtree:true});
  });
  const mutationCount=mutations.length;measurePolling=true;const pollDeadline=Date.now()+20000;while((pollTimes.network.length<4||pollTimes.readiness.length<4)&&Date.now()<pollDeadline)await page.waitForTimeout(100);measurePolling=false;assert.equal(pollTimes.network.length>=4&&pollTimes.readiness.length>=4,true,'four consecutive readiness polls observed');assert.equal(mutations.length,mutationCount,'readiness polling is read-only');
  const pollIntervals=Object.fromEntries(Object.entries(pollTimes).map(([name,times])=>[name,times.slice(1,4).map((time,i)=>Math.round(time-times[i]))]));if(out)fs.writeFileSync(path.join(out,'poll-cadence.json'),JSON.stringify({scope:'Real Chromium request timestamps; isolated instantaneous API fixtures; no Windows integration or block throughput measured',configured_delay_ms:2500,intervals_ms:pollIntervals},null,2));console.log('Setup polling intervals ms: '+JSON.stringify(pollIntervals));
  const unchanged=await page.evaluate(()=>{
   readinessObserver.disconnect();
   const selected=!!registrationSelection&&getSelection().toString()===registrationSelection;
   getSelection().removeAllRanges();
   return {edits:readinessEdits,selected};
  });
  console.log('Unchanged readiness text',unchanged);
  assert.deepEqual(unchanged,{edits:0,selected:true});
  // Hold a readiness response from before the routing change until both writes finish.
  await page.evaluate(()=>{
   const fetch=window.fetch;
   window.fetch=async(url,options)=>{
    if(url!=='/api/v1/setup'||options?.method==='POST')return fetch(url,options);
    window.fetch=fetch;
    const response=await fetch(url,options);
    await new Promise(resolve=>window.releaseReadiness=resolve);
    return response;
   };
   document.getElementById('setup-check-browser').click();
  });
  await page.waitForFunction(()=>!!window.releaseReadiness);
  await page.locator('#setup-routing').click();await page.getByText('Gateway browser namespaces: Administrator cancelled',{exact:true}).waitFor();assert.equal(await page.locator('#setup-next').isDisabled(),true,'partial failure requires retry or deliberate partial acceptance');
  await page.locator('#setup-routing').click();await page.getByText('Gateway browser namespaces: saved',{exact:true}).waitFor();assert.equal(await page.locator('#setup-next').isDisabled(),false);
  await page.evaluate(async()=>{
   window.releaseReadiness();
   await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
  });
  assert.match(await id('routing-state').textContent(),/namespaces are registered/,'A pre-save check reverted newer routing status');
  const routingCalls=mutations.filter(x=>x.body?.action==='browser-routing');assert.equal(routingCalls.length,2);assert(routingCalls.every(x=>x.body.consent===true&&x.body.enabled===true));
  await page.locator('.setup-access-step summary').filter({hasText:/Install the browser/}).click();
  await page.locator('#setup-browser').selectOption('edge');await page.locator('#setup-profile').fill('Profile 2');
  await page.locator('#setup-open-browser').click();await page.locator('#setup-error').getByText(/edge:\/\/extensions\/ manually/).waitFor();assert.equal(await page.locator('#gateway-setup').isVisible(),true);
  launchFailure=false;await page.evaluate(()=>{window.copiedExtensions='';Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async value=>{window.copiedExtensions=value}}})});
  await page.locator('#setup-open-browser').click();await page.locator('#setup-browser-launch').getByText(/Extensions address copied/).waitFor();assert.equal(await page.evaluate(()=>window.copiedExtensions),'edge://extensions/');
  await page.evaluate(()=>{navigator.clipboard.writeText=async()=>{throw Error('Clipboard denied')}});await page.locator('#setup-open-browser').click();await page.locator('#setup-browser-launch').getByText(/Copy the displayed extensions address/).waitFor();
  await page.locator('.setup-access-step summary').filter({hasText:/Open Gateway from/}).click();native=true;await page.locator('#setup-browser-state').getByText(/Authenticated native exchange observed/).waitFor();
  await page.setViewportSize({width:390,height:844});assert.equal(await page.locator('#gateway-setup').evaluate(el=>getComputedStyle(el).overflow),'hidden');assert.equal(await page.locator('#setup-body').evaluate(el=>getComputedStyle(el).overflowY),'auto');assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);if(out)await page.screenshot({path:path.join(out,'setup-browser-narrow.png'),fullPage:true});
  assert.equal(retention.enabled,true);assert.equal(retention.revision,1);
  await next();await id('enter').waitFor();if(out)await page.screenshot({path:path.join(out,'setup-arch.png')});await page.locator('#setup-enter').click();await page.locator('#gateway-setup').waitFor({state:'hidden'});assert.equal(progress.completed,true);assert.equal(progress.profile,'Profile 2');assert.equal(settings.privacy_mode,true);assert.equal(settings.serve_data,false);assert.equal(system.run_on_startup,false);
  const beforeSkip=mutations.length;
  progress={...progress,completed:false,flow_stage:2,stage:5};settings.onboarded=false;retention.locked=true;
  await page.reload();await page.locator('#setup-blocks').waitFor();assert.equal(await page.locator('#setup-blocks').isDisabled(),true);
  assert.equal(await page.locator('#setup-blocks').isChecked(),true);
  await next();await id('startup').waitFor();await next();await id('companion').waitFor();
  await page.reload();await id('companion').waitFor();
  assert.equal(await page.locator('#setup-companion').getAttribute('aria-expanded'),'false');
  await next();await page.locator('#setup-enter').press('Enter');await page.locator('#gateway-setup').waitFor({state:'hidden'});
  assert.equal(progress.completed,true);assert.equal(mutations.slice(beforeSkip).some(x=>x.body?.action==='browser-routing'||x.path.includes('/browser/')||x.body?.action==='retention'),false);
  settings.bitcoin_serving_locked=false;
  settings.serve_data=true; // Pre-existing opt-in for the independent Settings test.
  const panelReads=[];
  page.on('request',req=>{
   const path=new URL(req.url()).pathname;
   if(req.method()==='GET'&&['/api/v1/setup','/api/v1/network'].includes(path)&&new URL(req.frame().url()).searchParams.get('workspace-panel')==='settings')panelReads.push(path);
  });
  async function mountSettings(){
   await page.evaluate(()=>{
    document.querySelector('#fixture-settings-frame')?.remove();
    const frame=document.createElement('iframe');
    frame.id='fixture-settings-frame';
    frame.src='/?resolve=settings.gateway&workspace-panel=settings';
    Object.assign(frame.style,{position:'fixed',inset:0,width:'100vw',height:'100vh',zIndex:10000});
    document.body.append(frame);
   });
   await page.frameLocator('#fixture-settings-frame').locator('#settings-form').waitFor();
   return page.frameLocator('#fixture-settings-frame');
  }
  settings.network_disabled=false;
  settings.headers_paused=false;
  let panel=await mountSettings();
  await page.waitForTimeout(2750);
  assert.deepEqual(panelReads,[],'An idle Settings frame must not poll the hidden shell status bar');
  const settingsFrame=page.locator('#fixture-settings-frame');
  const sections=panel.locator('.settings-sections button[data-settings-section]');
  const section=key=>panel.locator(`.settings-sections button[data-settings-section="${key}"]`);
  assert.deepEqual(await sections.evaluateAll(buttons=>buttons.map(b=>b.dataset.settingsSection)),
   ['providers','storage','recipe','startup','browser','appearance','updates']);
  assert(await panel.locator('#network-disabled').isVisible());
  assert(await panel.locator('#sync-headers').isChecked(),'Explicit header sync stays enabled in the carousel');
  assert(await panel.locator('#cache-cap').isHidden());
  assert(await panel.locator('#theme-select').isHidden());
  const rpc=panel.locator('details:has(#rpc-port)');
  assert(await panel.locator('#rpc-port').isHidden());
  await rpc.locator(':scope > summary').click();
  assert(await panel.locator('#rpc-port').isVisible());
  const more=panel.locator('details:has(#settings-legacy)');
  assert(await panel.locator('#settings-legacy').isHidden());
  await more.locator(':scope > summary').click();
  assert(await more.locator('#settings-legacy').isVisible());
  assert(await more.getByRole('button',{name:'Resume guided setup',exact:true}).isVisible());
  await more.locator('#settings-legacy').click();
  assert(await panel.locator('#settings-body.settings-legacy').isVisible());
  await more.getByRole('button',{name:'Return to carousel'}).click();
  assert.equal(await panel.locator('#settings-body.settings-legacy').count(),0);
  await more.locator(':scope > summary').click();
  const beforeBrowse=mutations.length;
  await section('providers').press('ArrowRight');
  assert.equal(await section('storage').getAttribute('aria-pressed'),'true');
  assert(await section('storage').evaluate(b=>b===document.activeElement));
  assert(await panel.locator('#cache-cap').isVisible());
  await section('recipe').click();
  await panel.locator('#base-estimate:not(:empty)').waitFor();
  assert(await panel.locator('#base-choice').isDisabled(),'The running recipe is locked in Settings too');
  assert(await panel.locator('#base-apply').isDisabled());
  await section('startup').click();
  assert(await panel.locator('[data-system="startup"]').isVisible());
  assert.equal(mutations.length,beforeBrowse,'Browsing Settings must not change the recipe or startup');
  await section('appearance').click();
  // Available Settings widths in a 320px shell with the sidebar expanded or collapsed.
  const appearance=panel.getByRole('combobox',{name:'Appearance'});
  for(const width of [176,274]){
   await settingsFrame.evaluate((el,width)=>{el.style.width=width+'px'},width);
   await appearance.focus();
   const bounds=await appearance.evaluate(el=>{
    const card=el.closest('#appearance-settings'),style=getComputedStyle(card);
    const box=card.getBoundingClientRect(),field=el.getBoundingClientRect();
    return {width:innerWidth,left:field.left-box.left-card.clientLeft-parseFloat(style.paddingLeft),
     right:box.left+card.clientLeft+card.clientWidth-parseFloat(style.paddingRight)-field.right,
     visible:field.right<=innerWidth&&field.width>0&&el===document.activeElement};
   });
   assert(bounds.visible&&bounds.left>=-1&&bounds.right>=-1,JSON.stringify(bounds));
  }
  await settingsFrame.evaluate(el=>{el.style.width='100vw'});
  assert.equal(await panel.locator('#cache-blocks').count(),0,'Settings has no second raw-body storage switch');
  assert.equal(await panel.locator('#browse-settings, #browse-tx-locator, #browse-inscriptions').count(),0,'Timeline Arm owns optional writes without independent Settings controls');
  await section('storage').click();
  const note=panel.locator('#raw-storage-authority');
  await note.scrollIntoViewIfNeeded();
  assert(await note.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Storage guidance fits narrow Settings');
  const retentionNote=await note.innerText();
  assert.match(retentionNote,/Raw Blocks.*Explorer and index requests/);
  assert.doesNotMatch(await panel.locator('#settings-body').innerText(),/Keep blocks I visit|Gateway peers/i);
  assert.match(retentionNote,/already saved.*Core files/);
  assert.doesNotMatch(retentionNote,/Off uses them temporarily/);
  assert.equal(await panel.locator('#private-mode').getAttribute('role'),'switch');
  assert(await panel.locator('#serve-gateway-data').isHidden());
  assert.equal(await panel.locator('#serve-data').isChecked(),true);
  if(out)await page.screenshot({path:path.join(out,'settings-privacy-narrow.png'),fullPage:true});
  // A different workspace changed these after this form was opened.
  settings={...settings,network_disabled:true,headers_paused:true,bitcoin_peers:['127.0.0.1:8333']};
  await panel.locator('#private-mode').uncheck();
  await panel.locator('#serve-data').uncheck();
  await panel.locator('#settings-form button[type="submit"]').click();
  await panel.getByText('Settings saved.',{exact:true}).waitFor();
  assert.equal(settings.network_disabled,true,'An unrelated edit must not reconnect an offline profile');
  assert.equal(settings.headers_paused,true);
  assert.deepEqual(settings.bitcoin_peers,['127.0.0.1:8333']);
  const changed=mutations.filter(x=>x.path==='/api/v1/settings').at(-1).body;
  assert.deepEqual(changed,{privacy_mode:false,serve_data:false});
  assert.equal(settings.privacy_mode,false);assert.equal(settings.serve_data,false);assert.equal(settings.share_cache,false,'privacy toggle preserves public-cache opt-out');assert.equal(settings.cache_blocks,false,'Setup and Settings preserve the legacy cache value rather than silently enabling it');
  await section('storage').click();
  assert.equal(await panel.locator('[data-bitcoin-serving-status]').innerText(),'Bitcoin serving is off','Settings reports the saved off state without a fictitious listening port');
  settings.storage_cap_mb=512;
  settings.network_disabled=false;
  panel=await mountSettings();
  await panel.locator('#network-disabled').focus();
  await page.keyboard.press('Space');
  await section('storage').tap();
  // Clearing a limit must not silently opt into unlimited storage.
  const cap=panel.locator('#cache-cap'),writesBeforeValidation=mutations.length;
  await cap.fill('');
  await section('providers').click();
  await panel.locator('#settings-form button[type="submit"]').click();
  assert.equal(await cap.evaluate(n=>n.validity.valueMissing),true,'A new unlimited cache requires an explicit zero');
  assert(await cap.isVisible(),'Reveal the invalid storage field before the browser focuses it');
  assert(await cap.evaluate(n=>document.activeElement===n));
  for(const invalid of ['-1','0.5']){
   await cap.fill(invalid);
   await panel.locator('#settings-form button[type="submit"]').click();
   assert(await cap.evaluate(n=>!n.validity.valid));
  }
  assert.equal(mutations.length,writesBeforeValidation,'Invalid cache limits must not submit other edits');
  assert.equal(settings.storage_cap_mb,512);
  assert(await panel.locator('#network-disabled').isChecked());
  await panel.locator('#cache-cap').fill('0');
  const saveSettings=panel.locator('#settings-form button[type="submit"]');
  const submissions=()=>mutations.filter(x=>x.path==='/api/v1/settings').length;
  const initialWrites=submissions();
  settingsFailure=true;
  await saveSettings.tap();
  await panel.getByText('Settings could not be saved',{exact:true}).waitFor();
  assert.equal(await panel.locator('#cache-cap').inputValue(),'0');
  assert(await panel.locator('#serve-gateway-data').isHidden());
  settingsFailure=false;
  let resumeSave;
  settingsGate=new Promise(resolve=>{resumeSave=resolve});
  const request=page.waitForRequest(r=>r.method()==='POST'&&r.url()===origin+'/api/v1/settings');
  try{
   await saveSettings.focus();await page.keyboard.press('Enter');await request;
   await panel.locator('#settings-form').evaluate(f=>f.requestSubmit());
   assert(await panel.locator('#cache-cap').isDisabled(),'Pending edits could be lost');
   assert(await saveSettings.isDisabled(),'A second settings submission is still possible');
  }finally{resumeSave();settingsGate=null}
  await panel.getByText('Settings saved.',{exact:true}).waitFor();
  await panel.locator('#settings-form button[type="submit"]:enabled').waitFor();
  assert.equal(await panel.getByText('Settings could not be saved',{exact:true}).count(),0);
  assert.equal(await panel.locator('#theme-select').count(),1);
  await section('appearance').click();
  assert(await appearance.isEnabled());
  assert.equal(await section('updates').innerText(),'Updates');
  assert.equal(submissions(),initialWrites+2,'Retry must send exactly one additional request');
  assert.deepEqual(mutations.filter(x=>x.path==='/api/v1/settings').at(-1).body,{
   network_disabled:true,network_disabled_by_core:false,storage_cap_mb:0
  });
  settings.bitcoin_serving_locked=true;
  panel=await mountSettings();
  await section('storage').click();
  for(const id of ['serve-data','serve-gateway-data','share-cache','manual-peer']){
   assert(await panel.locator('#'+id).isHidden(),id+' is unavailable in this release');
  }
  await section('providers').click();
  assert.equal(await panel.locator('#network-disabled').isEnabled(),true,'The serving lock does not lock outbound connections');
  await section('browser').click();
  const openBrowser=panel.getByRole('button',{name:'Set up browser access',exact:true});
  const beforeOpen=mutations.length;
  let releaseFailedOpen;
  failOpen=new Promise(resolve=>{releaseFailedOpen=resolve});
  await openBrowser.focus();
  const beforeReads=panelReads.length;
  await openBrowser.press('Enter');
  await openBrowser.press('Enter');
  releaseFailedOpen();
  const openError=panel.getByRole('alert').filter({hasText:'Unavailable <fixture>'});
  await openError.waitFor({timeout:4000});
  assert.equal(await panel.locator('#gateway-setup').isVisible(),false);
  assert.equal(await openError.locator('fixture').count(),0);
  assert(await openBrowser.evaluate(button=>button===document.activeElement));
  assert.equal(mutations.length,beforeOpen);
  assert.equal(panelReads.length,beforeReads+1,'Repeated Enter must share the pending request');
  await openBrowser.press('Enter');
  await panel.locator('#companion-options').waitFor();
  assert.equal(await openError.count(),0);
  assert.equal(panelReads.length,beforeReads+2,'Direct browser entry must reuse the opening Setup response');
  assert.equal(await panel.locator('#setup-companion').getAttribute('aria-expanded'),'true');
  const checkBrowser=panel.locator('#setup-check-browser');
  await checkBrowser.evaluate(async button=>{
   const original=window.fetch;
   window.fetch=(url,options)=>{
    if(url!=='/api/v1/setup'||options?.method==='POST')return original(url,options);
    window.fetch=original;
    return new Promise((_,reject)=>window.failOldCheck=()=>reject(Error('Old session')));
   };
   window.pendingCheck=button.onclick();
   if(!window.failOldCheck)throw Error('Could not hold a setup readiness response');
  });
  await page.keyboard.press('Escape');
  await panel.locator('#gateway-setup').waitFor({state:'hidden'});
  assert(await openBrowser.evaluate(button=>button===document.activeElement));
  portable=true;
  await openBrowser.click();
  await panel.locator('#companion-options').waitFor();
  await checkBrowser.evaluate(async()=>{window.failOldCheck();await window.pendingCheck});
  assert.doesNotMatch(await panel.locator('#setup-browser-state').textContent(),/Old session/);
  const beforePoll=panelReads.length;
  await page.waitForTimeout(3100);
  assert(panelReads.length>beforePoll&&panelReads.every(path=>path==='/api/v1/setup'),'Embedded Setup still checks browser readiness');
  assert(await panel.locator('#setup-routing').isDisabled());
  assert(await panel.locator('#setup-disable-routing').isHidden());
  assert.match(await panel.locator('#setup-routing-state').textContent(),/TESTING-PREVIEW/);
  assert.match(await panel.locator('#setup-browser-state').textContent(),/separate Companion instructions/);
  assert.equal(mutations.length,beforeOpen,'Reopening Setup must never enable or disable installed routing');
  await panel.locator('#setup-close').click();
  const afterClose=panelReads.length;
  await page.waitForTimeout(2750);
  assert.equal(panelReads.length,afterClose,'Closed Setup must stop its readiness checks');
  assert.deepEqual(mutations.filter(x=>x.path==='/api/v1/system/startup').map(x=>x.body),[{enabled:true}],'Only the explicit sign-in request should run, with no automatic retries');assert.deepEqual(errors,[]);
  console.log('Gateway setup browser: PASS (adaptive setup and settings carousels, folder selection, pedestal rotation, hover magnification, immediate switching during save and cube retention preview, arch, legacy progress, Core-only reuse, explicit routing consent, browser-specific partial failure/retry, read-only polling, launch copy/fallback, independent Bitcoin serving, private switches, preserved choices, cancellation/save failure, reduced motion, narrow scroll containment, direct entry).');
 }finally{await browser.close();await new Promise(r=>server.close(r))}
}
run().catch(e=>{console.error(e);process.exitCode=1});
