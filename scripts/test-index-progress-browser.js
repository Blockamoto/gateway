'use strict';
// Source-identical shell + workspace with read-only API fixtures. Every expected
// count below is hand-derived from the stated inclusive scope, not the UI model.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto');
const root=path.resolve(__dirname,'..'),outArg=process.argv.indexOf('--out'),out=path.resolve(outArg<0?path.join(root,'build/index-progress-r19/fixture-browser'):process.argv[outArg+1]);
fs.mkdirSync(out,{recursive:true});
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const executablePath=[process.env.GATEWAY_TEST_BROWSER,'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe','C:/Program Files/Google/Chrome/Application/chrome.exe'].find(p=>p&&fs.existsSync(p));
const origin='http://index-progress.test',H='a'.repeat(64),B='b'.repeat(64),C='c'.repeat(64),OTHER='d'.repeat(64),observed='2026-11-11T12:00:00Z';
const copy=x=>JSON.parse(JSON.stringify(x)),digest=b=>crypto.createHash('sha256').update(b).digest('hex');
const definition=(id,name,start_height=0)=>({id,name,buildable:id!=='headers',locked:false,start_height,arbitrary_start:true,rules:[],dependencies:['headers'],theory:'Isolated progress fixture.',version:1,network:'bitcoin-mainnet'});
const definitions=[definition('headers','Bitcoin headers'),definition('blocks','Raw blocks'),definition('tx-locator','TX ID Locators',100),definition('inscriptions','Inscriptions',100)];
function checkedTrack(id,from,ranges,gaps=[]){return {id,potential_from:from,coverage_complete:true,coverage:copy(ranges),gaps:copy(gaps),sources:[{kind:'committed_records',complete:true,verification:'locally_derived; selected_chain',ranges:copy(ranges)}]};}
function base(){return {definitions:copy(definitions),instances:[],providers:[],live:[],jobs:[],job:{},errors:[],observation:{mode:'status',details_chain_current:true,details_age_milliseconds:0,details_refreshing:false},run:{schema:2,configured:false,prepared:{in:null,out:null,consumers:[]}},timeline:{tip_known:true,tip_height:199,tip_hash:H,observed_at:observed,tracks:[checkedTrack('headers',0,[{from:0,to:199}]),checkedTrack('tx-locator',100,[{from:100,to:149}],[{from:150,to:199}]),checkedTrack('inscriptions',100,[])]}};}
function running(){const value=base();value.observation.run_chain_current=true;value.run={run:{id:'run-fixture',state:'running',target_height:199,target_hash:H,initial_target_height:199,phase:'boundary',request:{in:100,out:199,consumers:[{index:'tx-locator',armed:true,live:false}]},consumers:[{index:'tx-locator',state:'running',admission_state:'admitted',range_mode:'contiguous_append',from:100,to:199,height:124,block_hash:B,commitment:C,staged_height:149,staged_blocks:25}]}};return value;}
const {rgb,contrast}=require('./browser-contrast');
async function main(){
 const browser=await pw.chromium.launch({headless:true,executablePath}),context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'}),page=await context.newPage(),calls=[],errors=[],blocked=[],checks=[],screens=[];
 let snapshot=base(),failStatus=false,savedRecipes=[],registryRevision=C;
 const savedReads=[];
 page.setDefaultTimeout(12000);page.on('pageerror',e=>errors.push(e.message));
 await context.route('**/*',async route=>{
  const req=route.request(),url=new URL(req.url()),reply=(value,type='application/json',status=200)=>route.fulfill({status,contentType:type,body:type==='application/json'?JSON.stringify(value):value});
  if(url.origin!==origin){blocked.push(req.method()+' '+url.origin+url.pathname);return route.abort();}
  if(url.pathname==='/')return reply(fs.readFileSync(path.join(root,'ui/shell/index.html'),'utf8').replace('__GATEWAY_BOOTSTRAP__',JSON.stringify({version:'0.8.0',address:'indexes.gateway',release_availability:Object.fromEntries(definitions.map(d=>[d.id,true]))})),'text/html');
  if(url.pathname==='/indexes')return reply(fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8').replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}'),'text/html');
  // These two unrelated shell modules are isolated; the entire Indexes module,
  // workspace host, CSS, progress model and rendering are production files.
  if(url.pathname==='/shell/updates.js')return reply('window.GatewayUpdates={start(){},unmount(){},mount(){}};','application/javascript');
  if(url.pathname==='/shell/network.js')return reply('','application/javascript');
  if(url.pathname.startsWith('/shell/')){const file=path.resolve(root,'ui','.'+url.pathname);assert(file.startsWith(path.join(root,'ui/shell')+path.sep));return reply(fs.readFileSync(file),file.endsWith('.js')?'application/javascript':file.endsWith('.css')?'text/css':'image/x-icon');}
  if(url.pathname==='/favicon.ico')return reply('','image/x-icon');
  calls.push({method:req.method(),path:url.pathname,body:req.postData()});
  if(req.method()!=='GET')return reply({error:'This fixture permits no mutation or acquisition.'},'application/json',405);
  if(url.pathname==='/api/v1/appearance')return reply({theme:'light'});
  if(['/api/v1/index/status','/api/v1/index/progress'].includes(url.pathname))return failStatus?reply({error:'Status fixture unavailable'},'application/json',503):reply(snapshot);
  if(url.pathname==='/api/v1/index/layout')return reply({schema:1,order:{},revision:0});
  if(url.pathname==='/api/v1/index/layout/hierarchy')return reply({revision:0,nodes:[]});
  if(url.pathname==='/api/v1/index/recipe-tracks'&&process.argv.includes('--base-only'))return reply({recipes:['first','second','third'].map(id=>({id,revision:registryRevision,title:id,runnable:true}))});
  if(url.pathname==='/api/v1/index/browser'){
   const request=Object.fromEntries(url.searchParams);
   savedReads.push([request.index,request.revision,request.height]);
   return reply({index:request.index,revision:request.revision,height:Number(request.height),state:'covered',block_hash:H,unit:B,rows:[{fields:{fixture:'saved result'}}]});
  }
  if(url.pathname==='/api/v1/index/recipes')return reply(savedRecipes);
  if(url.pathname==='/api/v1/index/recipes/catalogue')return reply({version:1,sources:[],functions:[],steps:[]});
  if(url.pathname==='/api/v1/index/run')return reply(snapshot.run);
  if(url.pathname==='/api/v1/index/query')return reply({rows:[],total:0,total_known:true,inspected_blocks:0,chain_state:'selected_chain'});
  if(url.pathname==='/api/v1/bitmap/profiles')return reply({instances:[],drafts:[]});
  if(url.pathname==='/api/v1/status')return reply({ready:true,version:'0.8.0',header_height:199,header_count:200,tip_hash:H});
  if(url.pathname==='/api/v1/network')return reply({enabled:false,headers_user_paused:true,connected:0,block_download:{requests:0,responses:0,received_bytes:0}});
  if(url.pathname==='/api/v1/settings')return reply({settings:{onboarded:true,network_disabled:true,headers_paused:true,core_disabled:true,core_mount_disabled:true}});
  return reply({rows:[],instances:[],providers:[],settings:{},core:{},network:{},status:{}});
 });
 const frame=page.frameLocator('#indexes-module'),row=id=>frame.locator('[data-index-progress="'+id+'"]'),metric=(id,kind='coverage')=>row(id).locator('[data-progress-kind="'+kind+'"]');
 const settle=()=>frame.locator('#index-timeline').evaluate(n=>new Promise(resolve=>n.ownerDocument.defaultView.requestAnimationFrame(()=>n.ownerDocument.defaultView.requestAnimationFrame(resolve))));
 const update=async next=>{snapshot=copy(next);await frame.locator('#index-timeline').evaluate(()=>refresh());await settle();};
 const known=async(id,kind,percent,detail)=>{const m=metric(id,kind);await m.waitFor({state:'visible'});assert.equal(await m.getAttribute('data-progress-known'),'true');assert.match(await m.locator('.index-progress-value').innerText(),new RegExp('^'+percent.toString().replace('.','\\.')+'%$'));const bar=m.getByRole('progressbar');assert.equal(await bar.count(),1);assert.equal(Number(await bar.getAttribute('aria-valuemin')),0);const now=Number(await bar.getAttribute('aria-valuenow')),max=Number(await bar.getAttribute('aria-valuemax'));assert(max>0);assert.equal(now/max*100,percent,'Accessible completed/total agrees with visible percentage');assert((await bar.getAttribute('aria-label')).includes(await row(id).locator('h2').innerText()));assert((await bar.getAttribute('aria-valuetext')||'').length>0);if(detail)assert.match(await m.textContent(),detail);return m;};
 const unknown=async(id,kind='coverage',text)=>{const m=metric(id,kind);await m.waitFor({state:'visible'});assert.equal(await m.getAttribute('data-progress-known'),'false');assert.equal(await m.getByRole('progressbar').count(),0);assert(!/%/.test(await m.locator('.index-progress-value').innerText()));assert.equal(await m.locator('progress[aria-valuenow]').count(),0);if(text)assert.match(await m.textContent(),text);return m;};
 const shot=async filename=>{const file=path.join(out,filename);await page.screenshot({path:file,fullPage:true});screens.push({file:filename,sha256:digest(fs.readFileSync(file))});};
 try{
  if(process.argv.includes('--base-only')){
   await page.goto(origin+'/?resolve=indexes.gateway');
   await row('blocks').waitFor({state:'visible'});
   const detailCount=()=>calls.filter(call=>call.path==='/api/v1/index/status').length;
   const beforeRestore=detailCount();
   const restored=await frame.locator('#index-timeline').evaluate(async()=>{
    const panel=document.getElementById('workspace-indexes-panel');
    const tab=document.getElementById('timeline-indexes-tab');
    window.dispatchEvent(new PageTransitionEvent('pagehide',{persisted:true}));
    const stopped=progressTimer===null;
    window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}));
    await refreshPromise;
    return {stopped,resumed:progressTimer!==null,overview:panel.isConnected,tab:tab.isConnected};
   });
   assert.deepEqual(restored,{stopped:true,resumed:true,overview:true,tab:true});
   assert.equal(detailCount(),beforeRestore+1,'Restored page must read fresh details once');
   // Begin the next edit before the previous panel's animation frame.
   const address=page.locator('#address');
   await address.fill('activity.gateway');
   await address.evaluate(input=>{
    input.form.requestSubmit();
    input.focus();input.value='storage.gate';
    input.dispatchEvent(new Event('input',{bubbles:true}));
   });
   await frame.getByRole('heading',{name:'Saved work',exact:true}).waitFor();
   await settle();
   assert.equal(await address.inputValue(),'storage.gate');
   assert(await address.evaluate(input=>input===document.activeElement),'A resolved panel must not steal a newer address edit');
   await page.keyboard.type('way');
   await page.keyboard.press('Enter');
   const details=frame.locator('#workspace-resource-overview');
   await details.getByRole('heading',{name:'Saved coverage',exact:true}).waitFor();
   await settle();
   assert(await details.locator('h1').evaluate(n=>n===document.activeElement),'Normal address submission still focuses the destination');
   const visibility=async visible=>{
    await frame.locator('#index-timeline').evaluate(async(_,visible)=>{
     window.dispatchEvent(new MessageEvent('message',{source:parent,origin:location.origin,data:{type:'gateway:workspace-visibility',visible}}));
     if(visible)await refreshPromise;
    },visible);
    await settle();
   };
   await visibility(false);
   snapshot=base();snapshot.instances=[{definition:'blocks',coverage:[{from:0,to:18}]}];
   await visibility(true);
   const coverageResumed=(await details.innerText()).includes('0–18');
   await address.fill('indexes.gateway');await address.press('Enter');
   await row('blocks').waitFor({state:'visible'});
   await settle();
   await visibility(false);
   snapshot=base();snapshot.definitions.find(d=>d.id==='blocks').name='Blocks after resume';
   await visibility(true);
   const overviewResumed=await row('blocks').locator('h2').innerText()==='Blocks after resume';
   console.log('Updated on workspace resume',{coverageResumed,overviewResumed});
   assert(coverageResumed&&overviewResumed,'Visible panels must resume from current status without another navigation');
   const message=frame.locator('#message');
   failStatus=true;
   await update(base());
   assert.match(await message.textContent(),/Status unavailable/);
   assert.equal(await frame.locator('#index-timeline').getAttribute('data-healthy'),'false');
   failStatus=false;
   await update({...base(),errors:['source <script>unavailable</script>']});
   assert.equal(await message.textContent(),'source <script>unavailable</script>');
   assert.equal(await message.locator('script').count(),0);
   await update(base());
   assert.equal(await frame.locator('#index-timeline').getAttribute('data-healthy'),'true');
   assert(await message.isHidden(),'Successful refresh clears the status error');
   const mapped=base();
   mapped.definitions.push(definition('block-height','Block Hashes'));
   const hashes=checkedTrack('block-height',0,[{from:0,to:199}]);
   hashes.sources[0].kind='local_headers';
   mapped.timeline.tracks.push(hashes);
   await update(mapped);
   await known('block-height','coverage',100,/Local header coverage/);
   const progressBox=frame.locator('.workspace-index-progress');
   const explanation=metric('block-height').locator('summary');
   await explanation.click();
   await progressBox.evaluate(box=>{
    window.changes=0;
    window.progressObserver=new MutationObserver(entries=>{window.changes+=entries.length});
    window.progressObserver.observe(box.closest('#workspace-indexes-panel'),{attributes:true,childList:true,subtree:true,characterData:true});
   });
   const runState=frame.locator('#timeline-run-state');
   const clock=frame.locator('.timeline-observation-age');
   await runState.evaluate(node=>{
    window.rewrites={state:0,age:0,range:0};
    const observers=[];
    for(const [key,target] of [['state',node],['age',document.querySelector('.timeline-observation-age')],['range',document.getElementById('timeline-global-range')]]){
     const observer=new MutationObserver(entries=>{rewrites[key]+=entries.length});
     observer.observe(target,{childList:true,subtree:true,characterData:true});
     observers.push(observer);
    }
    window.finishCounting=()=>{observers.forEach(observer=>observer.disconnect());return rewrites};
   });
   for(let repeat=0;repeat<4;repeat++)await update(mapped);
   const rewrites=await runState.evaluate(()=>finishCounting());
   console.log('Repeated transport text changes',rewrites);
   const mutations=await progressBox.evaluate(()=>{progressObserver.disconnect();return window.changes});
   console.log('Repeated progress mutations',mutations);
   const age=frame.locator('.feature-observation');
   const aged=copy(mapped);
   Object.assign(aged.observation,{mode:'progress',details_age_milliseconds:14999,details_refreshing:true,details_observed_at:'2099-01-01T00:00:00Z'});
   await update(aged);
   console.log('Checklist age',await age.innerText());
   console.log('Transport age',await clock.textContent());
   assert.deepEqual(rewrites,{state:0,age:0,range:0});
   assert.equal(await clock.textContent(),'Coverage 14s old');
   assert.equal(await clock.getAttribute('role'),'timer');
   assert.equal(await runState.getAttribute('role'),'status');
   assert.match(await age.innerText(),/14 seconds ago.*refreshing/);
   assert.match(await metric('block-height').textContent(),/14 s old.*refreshing/);
   assert.equal(mutations,0,'Identical observations should leave all Overview content intact');
   aged.observation={details_chain_current:true,details_observed_at:'invalid'};
   await update(aged);
   assert.match(await age.innerText(),/Waiting for a coverage/);
   aged.observation.details_observed_at=observed;
   await update(aged);
   assert.match(await age.innerText(),/observed [0-9]+ seconds? ago/);
   aged.observation.details_age_milliseconds=1000;
   await update(aged);
   assert.match(await age.innerText(),/1 second ago/);
   await update(mapped);
   assert(await explanation.evaluate(el=>el.parentElement.open&&document.activeElement===el));
   const overview=frame.locator('#workspace-indexes-panel');
   await frame.locator('#timeline-index-tab').click();
   await overview.waitFor({state:'hidden'});
   await settle();
   await overview.evaluate(panel=>{
    const stats=window.offscreenWork={mutations:0,models:0,features:0};
    const observer=new MutationObserver(changes=>{stats.mutations+=changes.length});
    observer.observe(panel,{attributes:true,childList:true,subtree:true,characterData:true});
    const progress=window.GatewayIndexProgress,features=window.GatewayExplorerFeatures;
    window.GatewayIndexProgress={...progress,describe(...args){stats.models++;return progress.describe(...args)}};
    window.GatewayExplorerFeatures={...features,project(...args){stats.features++;return features.project(...args)}};
    window.endObservation=()=>{
     observer.disconnect();window.GatewayIndexProgress=progress;window.GatewayExplorerFeatures=features;
     return stats;
    };
   });
   const changed=copy(mapped);
   changed.definitions.find(d=>d.id==='blocks').name='Updated in Table';
   await update(changed);
   changed.definitions.find(d=>d.id==='blocks').name='Latest from Table';
   await update(changed);
   const offscreen=await overview.evaluate(()=>endObservation());
   console.log('Hidden Overview work',offscreen);
   await frame.locator('#timeline-indexes-tab').click();
   await row('blocks').getByRole('button',{name:'Inspect Latest from Table'}).waitFor();
   assert.deepEqual(offscreen,{mutations:0,models:0,features:0});
   const runDetails=frame.locator('#timeline-run-details');
   await runDetails.evaluate(node=>{
    window.runBuilds=0;
    const clone=node.cloneNode;
    node.cloneNode=function(...args){window.runBuilds++;return clone.apply(this,args)};
   });
   assert(await runDetails.isHidden());
   const reordered=copy(mapped);
   reordered.definitions.reverse();
   const renamed=reordered.definitions.find(d=>d.id==='blocks');
   Object.assign(renamed,{name:'Retained blocks',locked:true,lock_reason:'Locked fixture'});
   reordered.instances.push({definition:'blocks',verification:'anchor_unavailable'});
   await update(reordered);
   assert.equal(await progressBox.locator('article').first().getAttribute('data-index'),'block-height');
   await row('blocks').getByRole('button',{name:'Inspect Retained blocks'}).waitFor();
   assert.match(await row('blocks').locator('.index-progress-notes').textContent(),/Locked fixture.*anchor_unavailable/);
   await update(mapped);
   assert(await row('blocks').locator('.index-progress-notes').isHidden());
   mapped.observation.details_chain_current=false;
   await update(mapped);
   await unknown('block-height','coverage',/chain/i);
   hashes.sources[0].kind='shipped_hash_list';
   mapped.timeline.tip_known=false;
   await update(mapped);
   await known('block-height','coverage',100,/Shipped hash coverage/);
   const value=running(),run=value.run.run;
   run.request.consumers[0].index='blocks';
   Object.assign(run.consumers[0],{index:'blocks',state:'complete',height:199,block_hash:H});
   run.state='complete_with_errors';
   await update(value);
   await known('blocks','run',100,/Completed with errors/);
   assert.match(await runState.textContent(),/complete with errors/);
   assert.match(await metric('blocks','run').getByRole('progressbar').getAttribute('aria-valuetext'),/Completed with errors/);
   const hiddenBuilds=await runDetails.evaluate(()=>window.runBuilds);
   console.log('Hidden run detail builds',hiddenBuilds);
   assert.equal(hiddenBuilds,0);
   await frame.locator('#timeline-run-status-icon').evaluate(icon=>icon.click());
   const feedback=runDetails.locator('.timeline-run-feedback');
   await feedback.waitFor();
   assert.equal(await feedback.textContent(),'Run complete with errors');
   await update(mapped);
   assert.match(await feedback.textContent(),/Select tracks/);
   await frame.locator('#timeline-indexes-tab').click();
   await update(value);
   await runDetails.evaluate(()=>explorer.setTab('explorer'));
   await feedback.waitFor();
   assert.equal(await feedback.textContent(),'Run complete with errors');
   await runDetails.evaluate(node=>{delete node.cloneNode;delete window.runBuilds});
   await frame.locator('#timeline-indexes-tab').click();
   run.consumers[0].block_hash=OTHER;
   await update(value);await unknown('blocks','run',/chain|hash/i);
   const active=running(),live=active.run.run;
   live.request.out=null;live.request.consumers=[];live.consumers=[];
   for(const [index,state] of [['first','running'],['second','failed'],['third','complete']]){
    live.request.consumers.push({index,armed:true,recipe:true,live:true});
    live.consumers.push({index,state,recipe_revision:C,from:100,to:199,height:124,range_mode:'sparse'});
   }
   await update(active);
   const ruler=frame.locator('#timeline-compact-scrubber');
   await ruler.waitFor();
   assert.match(await ruler.getAttribute('aria-description')||'',/Block 124/);
   const bubbles=frame.locator('.timeline-compact .recipe-scan-bubbles');
   assert.equal(await bubbles.count(),1);
   assert(await bubbles.isHidden(),'Respect reduced motion');
   await page.emulateMedia({reducedMotion:'no-preference'});
   assert.equal(await bubbles.evaluate(e=>getComputedStyle(e,'::before').animationName),'recipe-effervescence');
   assert.equal(await bubbles.evaluate(e=>getComputedStyle(e).pointerEvents),'none');
   const initial=await bubbles.evaluate(e=>parseFloat(e.style.left));
   live.consumers[0].height=144;
   await update(active);
   assert((await bubbles.evaluate(e=>parseFloat(e.style.left)))>initial);
   live.consumers[0].state='paused';
   await update(active);
   assert(await bubbles.evaluate(e=>e.hidden),'Paused scans stop bubbling');
   await page.emulateMedia({reducedMotion:'reduce'});
   live.consumers[0].state='failed';
   await update(active);
   assert.equal(await ruler.getAttribute('aria-description'),null);
   // Open a new Table receipt while the workspace still knows the preceding revision.
   const catalogueReads=()=>calls.filter(c=>c.path==='/api/v1/index/recipe-tracks').length;
   const priorReads=catalogueReads();
   registryRevision=B;
   await frame.locator('#index-timeline').evaluate((_,revision)=>{
    document.dispatchEvent(new CustomEvent('gateway:inspect-recipe-output',{detail:{id:'first',height:17,revision}}));
   },B);
   await frame.locator('#saved-results tbody').getByText('saved result',{exact:true}).waitFor();
   assert.deepEqual(savedReads,[['first',B,'17']]);
   assert.equal(catalogueReads()-priorReads,1);
   const disposed=await frame.locator('#index-timeline').evaluate(()=>{
    window.dispatchEvent(new PageTransitionEvent('pagehide',{persisted:false}));
    return progressTimer===null&&!document.getElementById('workspace-indexes-panel');
   });
   assert(disposed,'A discarded workspace still tears down panels and polling');
   assert.deepEqual(calls.filter(c=>c.method!=='GET'),[]);
   assert.deepEqual(blocked,[]);assert.deepEqual(errors,[]);
   console.log('PASS partial run outcomes, hash mismatch and active recipe positions');
   return;
  }
  await page.goto(origin+'/?resolve=indexes.gateway');await row('tx-locator').waitFor({state:'visible'});const iframe=await page.locator('#indexes-module').elementHandle();
  assert.equal(await frame.locator('#index-timeline').getAttribute('data-timeline-collapsed'),'true','Per-index bars are on the visible Indexes overview without expanding the timeline');
  await known('tx-locator','coverage',50,/50.*100|100.*199/);await known('inscriptions','coverage',0);await unknown('blocks');checks.push('First visible Indexes overview shows known50/100 coverage, exact empty inventory0%, and unavailable Raw inventory without a numeric claim.');
  await known('headers','coverage',100,/not network synchronization/);
  let raw=base();raw.timeline.tracks.push({...checkedTrack('blocks',0,[{from:0,to:199}]),retained_coverage:{scope:'gateway_retained_raw',state:'complete',complete:true,ranges:[],total_blocks:0}});await update(raw);await known('blocks','coverage',0);raw.timeline.tracks.at(-1).retained_coverage.complete=false;await update(raw);await unknown('blocks','coverage',/retained|incomplete/i);checks.push('Local headers100% explicitly excludes network synchronization; exact empty Raw retention is0% even with full provider coverage, and incomplete retention is unknown.');
  // Overlapping ranges count once; one-block gaps are subtracted exactly.
  let next=base();next.timeline.tracks[1]=checkedTrack('tx-locator',100,[{from:100,to:159},{from:150,to:179}],[{from:120,to:129}]);await update(next);await known('tx-locator','coverage',70);checks.push('Union of80 blocks minus10 gaps yields70%, without double-counting overlap or using the high checkpoint.');
  next=base();next.timeline.tracks[1].coverage_complete=false;await update(next);await unknown('tx-locator','coverage',/incomplete|unknown|unavailable|partial/i);
  next=base();delete next.timeline.tip_known;delete next.timeline.tip_height;await update(next);await unknown('tx-locator','coverage',/target|tip|unknown|unavailable/i);
  next=base();next.instances=[{definition:'tx-locator',verification:'stale_reorg',checkpoint:{from:100,height:199,block_hash:H,commitment:C}}];await update(next);await unknown('tx-locator','coverage',/chain|reorg|stale|unavailable/i);
  next=base();next.observation={mode:'progress',details_chain_current:false,details_age_milliseconds:2000};await update(next);await unknown('tx-locator','coverage',/chain|stale|refresh|unavailable/i);checks.push('Incomplete inventories, missing targets, reorged instances and stale detail snapshots suppress numeric coverage.');
  next=base();next.live=[{index:'tx-locator',enabled:true,on:true,tip_height:199,tip_fresh:true}];await update(next);await known('tx-locator','coverage',50);next.timeline.tip_height=299;next.timeline.tip_hash=OTHER;next.timeline.tracks[1].gaps=[{from:150,to:299}];await update(next);await known('tx-locator','coverage',25,/100.*299|200/);checks.push('Live coverage is recomputed against the stated local tip:50/100 becomes50/200, not a completed job.');
  next=base();next.timeline.tracks[1]=checkedTrack('tx-locator',100,[{from:100,to:199}]);await update(next);await known('tx-locator','coverage',100);next.timeline.tip_height=200;next.timeline.tip_hash=OTHER;next.timeline.tracks[1].gaps=[{from:200,to:200}];await update(next);const fraction=metric('tx-locator').locator('.index-progress-value');assert.notEqual(await fraction.innerText(),'100%','A moving target must not round an incomplete scope up to100%');checks.push('Exact100% becomes less than100% immediately when a new local target adds an uncovered block.');
  next=base();next.definitions.find(d=>d.id==='inscriptions').locked=true;next.definitions.find(d=>d.id==='inscriptions').lock_reason='Unavailable in this fixture';await update(next);await unknown('inscriptions','coverage',/Unavailable|locked/i);checks.push('Unavailable definitions retain a neutral explicit status instead of0%.');
  next=running();await update(next);await known('tx-locator','coverage',50);await known('tx-locator','run',25,/25 of 100 blocks.*100.*199/);assert.match(await metric('tx-locator','run').locator('.index-progress-status').innerText(),/running/i);await shot('active-run.png');checks.push('A finite current run shows25 committed blocks of100 separately from50 saved blocks of100; staged149 is not counted.');
  next.run.run.state='paused';next.run.run.consumers[0].state='paused';await update(next);await known('tx-locator','run',25);assert.match(await metric('tx-locator','run').locator('.index-progress-status').innerText(),/paused/i);await shot('paused-run.png');
  next=running();Object.assign(next.run.run.consumers[0],{state:'ready',height:99,staged_height:149});delete next.run.run.consumers[0].block_hash;delete next.run.run.consumers[0].commitment;await update(next);await known('tx-locator','run',0);delete next.run.run.consumers[0].height;await update(next);await unknown('tx-locator','run',/commit|boundary|unavailable/i);checks.push('An explicit empty admitted run boundary is0%; a missing committed boundary is unknown even when staged work exists.');
  next=running();next.run.run.state='complete';Object.assign(next.run.run.consumers[0],{state:'complete',height:199,block_hash:H,staged_height:199,staged_blocks:0});await update(next);await known('tx-locator','run',100);assert.match(await metric('tx-locator','run').locator('.index-progress-label').innerText(),/last run/i);await shot('completed-run.png');checks.push('Paused finite work retains its committed fraction; an exactly completed window is100% and labelled Last run.');
  next=running();next.observation.run_chain_current=false;await update(next);await unknown('tx-locator','run',/chain|target|reorg|unavailable/i);await known('tx-locator','coverage',50);
  next=running();next.run.run.target_hash=OTHER;await update(next);await unknown('tx-locator','run',/hash|chain|target|unavailable/i);
  next=running();delete next.run.run.consumers[0].commitment;delete next.run.run.consumers[0].block_hash;await update(next);await unknown('tx-locator','run',/commit|checkpoint|proof|unknown|unavailable/i);
  next=running();next.run.run.consumers[0].range_mode='sparse';await update(next);await unknown('tx-locator','run',/sparse|whole.block|unknown|unavailable/i);checks.push('Reorged run anchors, target hash mismatch, missing committed proof and sparse checkpoints suppress current-run percentages without replacing separately verified coverage.');
  next=running();next.run.run.consumers[0].next_required_height=110;await update(next);await unknown('tx-locator','run',/gap|earlier|missing|complete|unknown|unavailable/i);await known('tx-locator','coverage',50);next=running();next.run.run.consumers[0].saved_coverage_state='review_limit';await update(next);await unknown('tx-locator','run',/chain|anchor|unavailable/i);checks.push('An earlier enrichment gap or a limited saved-coverage review suppresses the run fraction despite a high committed checkpoint.');
  next=running();next.run.run.request.out=null;next.run.run.request.consumers[0].live=true;next.run.run.consumers[0].live=true;await update(next);const liveRun=metric('tx-locator','run');assert.match(await liveRun.textContent(),/live|catch.up|target/i);assert.doesNotMatch(await liveRun.locator('.index-progress-label').innerText(),/complete|last run/i);checks.push('A live consumer is described as a current target or catch-up window, not overall completion.');
  await update(base());savedRecipes=[{recipe:{id:'recipe-saved-fixture',name:'Saved recipe',version:1,source:'bitcoin.transactions',history:'sparse',origin:100},revision:'fixture-r1',semantic_hash:C,validated:true,runnable:true}];await frame.locator('#index-timeline').evaluate(()=>timeline.refreshRecipes());await row('recipe-saved-fixture').waitFor({state:'visible'});await unknown('recipe-saved-fixture','coverage');assert.equal(await row('recipe-saved-fixture').getByRole('progressbar').count(),0);await row('recipe-saved-fixture').getByRole('button',{name:'Inspect Saved recipe',exact:true}).click();await frame.getByLabel('Saved recipe',{exact:true}).waitFor({state:'visible'});assert.equal(await frame.getByLabel('Saved recipe',{exact:true}).inputValue(),'recipe-saved-fixture');await frame.getByRole('tab',{name:'Overview',exact:true}).click();
  next=running();next.run.run.request.consumers[0].index='recipe-saved-fixture';Object.assign(next.run.run.consumers[0],{index:'recipe-saved-fixture',range_mode:'continuous_prefix',recipe_revision:'fixture-r1',recipe_semantic_hash:C});await update(next);await known('recipe-saved-fixture','run',25);await unknown('recipe-saved-fixture','coverage');savedRecipes[0].revision='fixture-r2';await frame.locator('#index-timeline').evaluate(()=>timeline.refreshRecipes());await unknown('recipe-saved-fixture','run',/recipe.*revision|recipe changed/i);savedRecipes=[];await frame.locator('#index-timeline').evaluate(()=>timeline.refreshRecipes());await row('recipe-saved-fixture').waitFor({state:'detached'});checks.push('Real saved-recipe list GET adds an unknown-inventory card; Inspect is read-only; a pinned revision has25% run progress, changed identity suppresses it, and list removal removes the card.');
  await update(base());const explanation=metric('tx-locator').locator('details.index-progress-explanation');await explanation.locator('summary').focus();await page.keyboard.press('Enter');assert.equal(await explanation.getAttribute('open'),'');const inspect=row('tx-locator').getByRole('button',{name:'Inspect TX ID Locators',exact:true});await inspect.focus();next=base();next.timeline.tracks[1].coverage=[{from:100,to:159}];next.timeline.tracks[1].sources[0].ranges=copy(next.timeline.tracks[1].coverage);next.timeline.tracks[1].gaps=[{from:160,to:199}];await update(next);assert.equal(await inspect.evaluate(n=>n.ownerDocument.activeElement===n),true,'Polling preserves Inspect keyboard focus');assert.equal(await explanation.getAttribute('open'),'','Polling preserves the opened explanation');await known('tx-locator','coverage',60);await explanation.locator('summary').click();
  failStatus=true;await frame.locator('#index-timeline').evaluate(()=>refresh());await settle();await unknown('tx-locator','coverage',/status unavailable/i);failStatus=false;await update(base());await known('tx-locator','coverage',50);checks.push('Failed status GET clears active percentages; recovery restores them without losing the workspace instance.');
  assert.equal(await page.locator('#indexes-module').evaluate((n,old)=>n===old,iframe),true);
  // Visible metrics fit both the workspace and cards; labels remain explicit
  // and are not implemented solely through color or an inaccessible tooltip.
  for(const width of [1440,430,320]){
   await page.setViewportSize({width,height:1000});await row('tx-locator').scrollIntoViewIfNeeded();await settle();await known('tx-locator','coverage',50);
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));assert(await frame.locator('html').evaluate(n=>n.scrollWidth<=n.ownerDocument.defaultView.innerWidth+1));
   for(const m of await row('tx-locator').locator('[data-progress-kind]').all()){assert(await m.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Progress metric is not horizontally clipped at'+width);}
   await shot('indexes-'+width+'.png');
  }
  const contrastRows=[];for(const theme of ['light','dark']){
   await frame.locator('html').evaluate((n,t)=>n.dataset.theme=t,theme);await settle();const values=await metric('tx-locator').evaluate(n=>{const read=el=>{const s=getComputedStyle(el);let p=el,bg='';while(p){const c=getComputedStyle(p).backgroundColor;if(c!=='rgba(0, 0, 0, 0)'&&c!=='transparent'){bg=c;break;}p=p.parentElement;}return {color:s.color,background:bg,text:el.textContent};};return [read(n.querySelector('.index-progress-label')),read(n.querySelector('.index-progress-value')),read(n.querySelector('.index-progress-detail'))];});
   for(const v of values){const ratio=contrast(rgb(v.color),rgb(v.background));assert(ratio>=4.5,'Small progress text contrast '+ratio.toFixed(2)+' '+theme+' '+v.text);contrastRows.push({theme,text:v.text,ratio});}
  }
  checks.push('Explicit labels, ARIA values, keyboard focus and non-overflow layout pass at1440/430/320; small progress text meets4.5:1 contrast in existing light/dark themes.');
  assert.deepEqual(calls.filter(c=>c.method!=='GET'),[],'Simply displaying, refreshing and inspecting percentages performs no POST or indexing start');assert.deepEqual(blocked,[]);assert.deepEqual(errors,[]);
  const result={passed:true,scope:'Full source shell + Indexes workspace with isolated read-only API fixtures; no real indexing or external network.',checks,contrast:contrastRows,screens,get_requests:calls.length,non_get_requests:0,page_errors:errors,source_files:Object.fromEntries(['index-progress.js','workspace-resources.js','index-timeline.js','index-timeline.css','indexes.html'].map(n=>[n,digest(fs.readFileSync(path.join(root,'ui/shell',n)))]))};fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2)+'\n');console.log(JSON.stringify({passed:true,checks:checks.length,evidence:out}));
 }catch(e){await page.screenshot({path:path.join(out,'failure.png'),fullPage:true}).catch(()=>{});fs.writeFileSync(path.join(out,'failure.json'),JSON.stringify({error:e.stack,calls,errors,blocked},null,2));throw e;}finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
