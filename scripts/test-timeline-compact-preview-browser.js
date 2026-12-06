'use strict';
// Actual isolated Gateway preview. Source overlay is explicit; the final build
// runs the identical journey without it. Resource history uses service pages;
// attempted content reads get an explicit missing-data fixture before dispatch.
// No navigate POST, indexing/write/control endpoint or block fetch reaches it.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const args={};for(let i=2;i<process.argv.length;i+=2)args[process.argv[i].replace(/^--/,'')]=process.argv[i+1];assert(args.profile&&args.out,'--profile and --out required');
const out=path.resolve(args.out);fs.mkdirSync(out,{recursive:true});const runtime=JSON.parse(fs.readFileSync(path.resolve(args.profile,'runtime.json'),'utf8').replace(/^\uFEFF/,'')),origin=new URL(runtime.url).origin;
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')),result={passed:false,compiled:!args.source,source_override:!!args.source,requests:[],intercepted_content:[],blocked:[],errors:[],checks:[]};
(async()=>{const browser=await pw.chromium.launch({headless:true,executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'}),context=await browser.newContext({hasTouch:true,viewport:{width:1440,height:1000},serviceWorkers:'block',reducedMotion:'reduce',extraHTTPHeaders:{'X-Gateway-Token':runtime.token}}),page=await context.newPage();page.setDefaultTimeout(20000);
const api=async route=>{const response=await context.request.get(origin+route);assert(response.ok(),route);return response.json();},observe=async()=>({run:await api('/api/v1/index/run'),network:await api('/api/v1/network')});
const reads=new Set(['/','/indexes','/favicon.ico','/api/v1/index/status','/api/v1/index/progress','/api/v1/index/run','/api/v1/index/recipe-tracks','/api/v1/settings/visited-blocks','/api/v1/index/recipes','/api/v1/index/recipes/catalogue','/api/v1/index/recipes/help-reference','/api/v1/index/layout','/api/v1/index/layout/hierarchy','/api/v1/index/block-map','/api/v1/index/query','/api/v1/bitmap/view','/api/v1/status','/api/v1/network','/api/v1/peers','/api/v1/setup','/api/v1/settings','/api/v1/appearance','/api/v1/updates/status']);
try{
 result.before=await observe();assert(!['running','waiting','queued','pausing'].includes(result.before.run.run?.state),'Preview must have no active indexing run.');
 assert(!(result.before.run.prepared?.consumers||[]).some(c=>c.armed),'This read-only journey requires unarmed browse consumers.');
 page.on('pageerror',e=>result.errors.push(e.message));
 const panelStatusReads=[];
 page.on('request',req=>{
  const path=new URL(req.url()).pathname;
  if(['/api/v1/setup','/api/v1/network'].includes(path)&&new URL(req.frame().url()).searchParams.get('workspace-panel')==='peers')panelStatusReads.push(path);
 });
 let peerReads=0;
 page.on('request',req=>{if(req.url()===origin+'/api/v1/peers?core=1')peerReads++;});
 await context.route('**/*',async route=>{const req=route.request(),url=new URL(req.url()),entry={method:req.method(),path:url.pathname};result.requests.push(entry);if(url.origin===origin&&['/api/v1/navigate','/api/v1/index/block-map','/api/v1/bitmap/view','/api/v1/bitmap/target-coverage'].includes(url.pathname)){result.intercepted_content.push(entry);return route.fulfill({status:404,contentType:'application/json',body:JSON.stringify({error:'No block content is supplied by this read-only navigation fixture.'})});}if(url.origin!==origin||req.method()!=='GET'||!(reads.has(url.pathname)||url.pathname.startsWith('/shell/'))){result.blocked.push(entry);return route.abort();}const name=url.pathname.replace('/shell/','');if(args.source&&['app.js','style.css','sparse.css','navigation.css','theme.css','theme.js','workspace.js','workspace-resources.js','network.js','timeline-explorer.js','index-timeline.js','index-timeline.css','index-transport.js','index-workspace.js'].includes(name))return route.fulfill({status:200,contentType:name.endsWith('.js')?'application/javascript':'text/css',body:fs.readFileSync(path.join(__dirname,'../ui/shell',name))});return route.continue();});
 await page.goto(origin+'/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});const frame=page.frameLocator('#indexes-module'),stage=frame.locator('#index-timeline'),compact=frame.locator('.timeline-compact-label');await compact.locator('#timeline-run-start').waitFor({state:'visible'});await frame.locator('#timeline-compact-scrubber').waitFor();
 const navigate=async address=>{await page.locator('#address').fill(address);await page.locator('#address-form').evaluate(n=>n.requestSubmit());await page.waitForFunction(address=>new URL(location.href).searchParams.get('resolve')===address&&document.getElementById('address').value===address,address);};
 await frame.locator('#index-timeline[data-healthy="true"]').waitFor();
 const scrubber=frame.locator('#timeline-compact-scrubber[aria-valuemax]');
 await scrubber.waitFor();
 const maximum=Number(await scrubber.getAttribute('aria-valuemax'));
 assert(Number.isSafeInteger(maximum)&&maximum>=0);
 const originalMarks=await stage.evaluate(()=>timeline.getGlobalMarks());
 if(!result.before.run.run){
  await compact.locator('#timeline-run-start').click();
  await frame.locator('.timeline-run-feedback').filter({hasText:'Select at least one index'}).waitFor();
  assert(!result.requests.some(req=>['/api/v1/index/run/plan','/api/v1/index/run/start'].includes(req.path)));
  result.checks.push('Unarmed Play explains the missing selection and makes no plan or start request.');
 }
 if(maximum===0){
  await scrubber.focus();await page.keyboard.press('Home');await page.keyboard.press('ArrowRight');
  assert.equal(await scrubber.getAttribute('aria-valuenow'),'0');
  assert.equal(await stage.getAttribute('data-hierarchy'),'chain');
  assert.equal(await frame.locator('#timeline-breadcrumbs [aria-current=page]').innerText(),'Chain');
  assert.equal(await frame.locator('#timeline-breadcrumbs [data-selected=true]').innerText(),'Block 0');
  assert.deepEqual(await stage.evaluate(()=>timeline.getHierarchy()),[]);
  assert.deepEqual(await stage.evaluate(()=>timeline.getView()),{from:0,to:0,fit:true});
  result.checks.push('Genesis only. ArrowRight stays at block 0. Block 1 and multi-block zoom are unavailable on this profile.');
 }else{
  await stage.evaluate(()=>timeline.setPlayheadWithoutNavigation(0));await frame.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('ArrowRight');
  assert.equal(await stage.getAttribute('data-hierarchy'),'chain');assert.equal(await frame.locator('#timeline-breadcrumbs [aria-current=page]').innerText(),'Chain');assert.match(await frame.locator('#timeline-breadcrumbs [data-selected=true]').innerText(),/^Block 1$/);result.block1=await stage.evaluate(()=>({hierarchy:timeline.getHierarchy(),playhead:timeline.getPlayhead(),view:timeline.getView(),marks:timeline.getGlobalMarks()}));assert.equal(result.block1.playhead,1);assert.deepEqual(result.block1.hierarchy,[]);
  await page.screenshot({path:path.join(out,'block-1-compact.png')});result.checks.push('The real compact scrubber selects height1 with a distinct Block 1 selected breadcrumb at chain level. Content requests are intercepted as unavailable; no block resolution or indexing occurs.');
  await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();assert.deepEqual(await stage.evaluate(()=>timeline.getView()),{from:1,to:1,fit:false});await compact.getByRole('button',{name:'Return to parent',exact:true}).click();assert(await stage.evaluate(()=>timeline.getView().fit));assert.equal(await stage.evaluate(()=>timeline.getPlayhead()),1);
  await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();await frame.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb').dblclick();assert(await stage.evaluate(()=>timeline.getView().fit));await frame.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Enter');await page.keyboard.press('ArrowUp');assert(await stage.evaluate(()=>timeline.getView().fit));result.checks.push('Actual chain single-block focus restores full fit by parent, scrollbar double-click and keyboard Up, retaining Block1.');
 }
 const detailReads=()=>result.requests.filter(r=>r.path==='/api/v1/index/status').length;
 const initialDetails=detailReads();
 for(const address of ['.gateway','home.gateway','gateway.gateway']){
  await navigate(address);
  await frame.locator('#timeline-indexes-tab[aria-selected="true"]').waitFor();
 }
 result.checks.push('The brand address and both Home aliases select the shared Overview.');
 await navigate('activity.gateway');
 await frame.locator('#workspace-resource-overview').getByRole('heading',{name:'Saved work',exact:true}).waitFor();
 for(const alias of ['storage.gateway','sync.gateway']){
  await navigate(alias);
  const overview=frame.locator('#workspace-resource-overview');
  await overview.getByRole('heading',{name:'Saved coverage',exact:true}).waitFor();
  assert.equal(await overview.getByRole('heading',{name:'Saved coverage',exact:true}).count(),1);
  await overview.getByText('Global provider and cache configuration remains in Settings.',{exact:false}).waitFor();
  await navigate('indexes.gateway');
  await frame.locator('#timeline-indexes-tab[aria-selected="true"]').waitFor();
 }
 result.checks.push('Storage and sync addresses share the saved coverage view and return to Indexes.');
 assert.equal(detailReads(),initialDetails,'Visible workspace navigation should not rebuild full index status');
 const progress=page.waitForRequest(req=>req.url()===origin+'/api/v1/index/progress',{timeout:12000});
 await progress;
 const visibility=async visible=>page.locator('#indexes-module').evaluate((frame,visible)=>new Promise(resolve=>{
  const child=frame.contentWindow;
  const received=e=>{
   if(e.data?.type!=='gateway:workspace-visibility')return;
   child.removeEventListener('message',received);resolve();
  };
  child.addEventListener('message',received);
  child.postMessage({type:'gateway:workspace-visibility',visible},location.origin);
 }),visible);
 await visibility(false);
 const resumed=page.waitForResponse(res=>res.url()===origin+'/api/v1/index/status');
 await visibility(true);await resumed;
 assert.equal(detailReads(),initialDetails+1,'Resuming a hidden workspace still reads current details');
 result.checks.push('Visible navigation reuses details, progress polling continues, and a genuine resume refreshes once.');
 // Block navigation can add a history entry. Establish two adjacent service pages.
 await navigate('peers.gateway');
 const peerFrame=frame.frameLocator('iframe[title="Peers workspace"]');
 const loaded=peerFrame.locator('body[data-panel-visible=true] #peer-empty:not([hidden]),body[data-panel-visible=true] #peer-list:not([hidden])');
 await loaded.first().waitFor({state:'attached'});
 assert.equal(peerReads,1,'Opening Peers should load once');
 const drawer=peerFrame.locator('#peer-drawer');
 const summary=drawer.locator('summary').first();
 await summary.focus();await page.keyboard.press('Enter');
 await frame.locator('iframe[title="Peers workspace"]').evaluate(async iframe=>{
   const child=iframe.contentWindow;
   const handled=new Promise(resolve=>child.addEventListener('message',resolve,{once:true}));
   child.postMessage({type:'gateway:workspace-service-state',visible:true,revision:2},location.origin);
   await handled;
 });
 assert(await drawer.evaluate(n=>n.open),'Repeated visibility should preserve the open drawer');
 assert(await summary.evaluate(n=>n===document.activeElement),'Visibility update lost keyboard focus');
 await page.setViewportSize({width:320,height:640});
 await summary.tap();
 assert.equal(await drawer.evaluate(n=>n.open),false);
 await page.setViewportSize({width:1440,height:1000});
 assert.equal(peerReads,1);
 await navigate('indexes.gateway');
 await peerFrame.locator('body[data-panel-visible=false]').waitFor({state:'attached'});
 await compact.getByRole('button',{name:'Back',exact:true}).click();
 await page.waitForFunction(()=>document.getElementById('address').value==='peers.gateway');
 await frame.locator('#timeline-peers-tab[aria-selected="true"]').waitFor();
 await loaded.first().waitFor({state:'attached'});
 assert.deepEqual(panelStatusReads,[],'Peers must not repeat the shell status and setup reads');
 assert.equal(peerReads,2,'Returning after a hidden interval refreshes Peers once');
 result.checks.push('One Peers request on open, drawer preserved on repeated visibility, one refresh on return.');
 await compact.getByRole('button',{name:'Forward',exact:true}).click();
 await page.waitForFunction(()=>document.getElementById('address').value==='indexes.gateway');
 await frame.locator('#timeline-indexes-tab[aria-selected="true"]').waitFor();
 const tab=frame.locator('#timeline-indexes-tab');
 await tab.focus();
 for(const modifier of ['altKey','ctrlKey','metaKey','shiftKey','isComposing']){
  const state=await tab.evaluate((n,key)=>{
   const event=new KeyboardEvent('keydown',{key:'ArrowLeft',bubbles:true,cancelable:true,[key]:true});
   return {unhandled:n.dispatchEvent(event),selected:n.getAttribute('aria-selected'),focused:document.activeElement===n};
  },modifier);
  assert.deepEqual(state,{unhandled:true,selected:'true',focused:true},modifier);
 }
 result.checks.push('Workspace tabs leave browser shortcuts and composition alone.');
 result.checks.push('Compact Back and Forward restore the shell address and selected workspace tab.');
 await frame.locator('#timeline-collapse').click();assert(await frame.locator('#timeline-mark-in').isVisible());assert(await frame.locator('#timeline-fit').isVisible());await frame.locator('#workspace-timeline-fullscreen').click();assert.equal(await stage.getAttribute('data-maximized-panel'),'timeline');await frame.locator('#timeline-collapse').click();assert.equal(await stage.getAttribute('data-maximized-panel'),null);await page.waitForFunction(()=>!document.body.classList.contains('workspace-panel-maximized'));assert.equal(await frame.locator('#timeline-mark-in').isVisible(),false);assert.equal(await frame.locator('#timeline-fit').isVisible(),false);assert.deepEqual(await stage.evaluate(()=>timeline.getGlobalMarks()),originalMarks);result.checks.push('Collapsing a maximized expanded timeline restores the real parent-shell layout and compact controls.');
 // Stub every write so a test can never replace the desktop clipboard.
 const copy=page.locator('#copy-address'),address=page.locator('#address'),notice=page.locator('#notice');
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:undefined}));
 await copy.focus();await page.keyboard.press('Enter');
 assert.deepEqual(result.errors,[]);
 assert(await address.evaluate(el=>document.activeElement===el&&el.selectionStart===0&&el.selectionEnd===el.value.length));
 assert.match(await notice.textContent(),/Clipboard unavailable/);
 await address.fill('unfinished draft');
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{async writeText(){throw Error('denied')}}}));
 await copy.click();
 assert.equal(await address.inputValue(),'unfinished draft');
 assert.match(await notice.textContent(),/indexes\.gateway/);
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText(){return new Promise((_,reject)=>window.rejectCopy=reject)}}}));
 await copy.click();
 await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{async writeText(text){window.fixtureCopy=text}}}));
 await copy.tap();
 assert.equal(await page.evaluate(()=>window.fixtureCopy),'indexes.gateway');
 await page.evaluate(()=>window.rejectCopy(Error('late denial')));
 assert(await notice.isHidden(),'A delayed denial cannot override a successful retry');
 result.checks.push('Missing and denied clipboard access offer manual copy without losing an address draft. A touch retry copies the current resource.');
 result.after=await observe();assert.deepEqual(result.after.run,result.before.run);assert.deepEqual(result.after.network.block_download,result.before.network.block_download);assert.equal(result.after.network.headers_user_paused,result.before.network.headers_user_paused);assert.deepEqual(result.errors,[]);assert.deepEqual(result.blocked,[]);result.passed=true;console.log(JSON.stringify({passed:true,compiled:result.compiled,checks:result.checks,requests:result.requests.length,out}));
}catch(error){result.failure=error.stack;await page.screenshot({path:path.join(out,'failure.png'),fullPage:true}).catch(()=>{});throw error;}finally{await browser.close();fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2)+'\n');}})().catch(error=>{console.error(error);process.exitCode=1;});
