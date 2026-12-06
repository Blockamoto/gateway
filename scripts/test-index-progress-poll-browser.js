'use strict';
// Actual indexes.html scheduler with isolated API responses; no native profile.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const root=path.resolve(__dirname,'..'),pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const executablePath=[process.env.GATEWAY_TEST_BROWSER,pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[k],'Google/Chrome/Application/chrome.exe')]:[])].find(p=>p&&fs.existsSync(p));
const assets=new Map(fs.readdirSync(path.join(root,'ui/shell'),{withFileTypes:true}).filter(f=>f.isFile()).map(f=>['/shell/'+f.name,fs.readFileSync(path.join(root,'ui/shell',f.name))]));
const visitTest=process.argv.includes('--visits-only');
let stored=false,saveMode='lost',readUnavailable=false;
const origin='http://progress-poll.test',hash='a'.repeat(64),calls=[],errors=[];let phase='running',detailsPublished=false,fixtureJob=null,holdNext=false,release=null,observationsInFlight=0,maxObservationsInFlight=0;
const run=()=>({schema:1,configured:true,revision:1,prepared:{in:0,out:10,consumers:[]},run:{id:'isolated-poll-fixture',state:phase,request:{in:0,out:10,consumers:[]},consumers:[],counts:{}}});
const snapshot=()=>({definitions:[{id:'headers',name:'Headers',buildable:false,version:1,rules:[],dependencies:[]},{id:'blocks',name:'Raw Blocks',buildable:true,version:1,rules:[],dependencies:[],start_height:0}],instances:[],providers:detailsPublished?[{id:'blocks',provider:'gateway_cache',queryable:true,coverage:[{from:0,to:10}]}]:[],jobs:fixtureJob?[fixtureJob]:[],job:fixtureJob||{},live:[],browse:[],errors:[],run:run(),timeline:{tip_known:true,tip_height:10,tip_hash:hash,tracks:[{id:'headers',coverage:[{from:0,to:10}],coverage_complete:true},{id:'blocks',coverage:detailsPublished?[{from:0,to:10}]:[],coverage_complete:true,sources:detailsPublished?[{id:'gateway_cache',kind:'local_raw_blocks',ranges:[{from:0,to:10}]}]:[]}]},observation:{mode:'progress',details_observed_at:new Date().toISOString(),details_age_milliseconds:0,details_refreshing:false}});
const until=async(test,timeout=10000)=>{const deadline=Date.now()+timeout;while(!test()){assert(Date.now()<deadline,'Timed out waiting for scheduler evidence');await new Promise(resolve=>setTimeout(resolve,25));}};
(async()=>{const browser=await pw.chromium.launch({headless:true,executablePath});try{
 const page=await browser.newPage();page.on('pageerror',e=>errors.push(e.message));await page.route('**/*',async route=>{const request=route.request(),u=new URL(request.url()),reply=(data,type='application/json')=>route.fulfill({contentType:type,body:type==='application/json'?JSON.stringify(data):data});assert.equal(u.origin,origin);
  if(u.pathname==='/indexes')return reply(assets.get('/shell/indexes.html').toString().replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}'),'text/html');if(assets.has(u.pathname))return reply(assets.get(u.pathname),u.pathname.endsWith('.js')?'application/javascript':'text/css');if(u.pathname==='/favicon.ico')return reply('','image/x-icon');
  const row={path:u.pathname,method:request.method(),phase,at:performance.now()};calls.push(row);
  if(['/api/v1/index/status','/api/v1/index/progress'].includes(u.pathname)){observationsInFlight++;maxObservationsInFlight=Math.max(maxObservationsInFlight,observationsInFlight);try{if(holdNext&&u.pathname.endsWith('/progress')){holdNext=false;await new Promise(resolve=>release=resolve);}if(u.pathname.endsWith('/status')&&phase==='complete')detailsPublished=true;return await reply(snapshot());}finally{row.finished=performance.now();observationsInFlight--;}}
  if(visitTest&&u.pathname==='/')return reply('<main>Settings</main>','text/html');
  if(visitTest&&u.pathname==='/api/v1/settings/visited-blocks'){
   if(request.method()==='GET')return readUnavailable?route.abort():reply({enabled:stored});
   assert.equal(request.method(),'POST');
   if(saveMode==='lost'||saveMode==='ok')stored=request.postDataJSON().enabled;
   if(saveMode==='mismatch')return reply({enabled:stored});
   return saveMode==='ok'?reply({enabled:stored}):route.abort();
  }
  if(request.method()==='GET'){
   if(u.pathname==='/api/v1/index/layout/hierarchy')return reply({revision:0,nodes:[]});
   if(u.pathname==='/api/v1/index/recipe-tracks')return reply({recipes:[]});
   if(u.pathname==='/api/v1/settings/visited-blocks')return reply({enabled:false});
   if(u.pathname==='/api/v1/index/run')return reply(run());
  }
  if(u.pathname==='/api/v1/index/layout')return reply({schema:2,revision:0,order:{}});if(u.pathname==='/api/v1/appearance')return reply({theme:'light'});if(u.pathname==='/api/v1/index/query')return reply({rows:[],total:0,total_known:true});
  if(u.pathname==='/api/v1/index/run/control'){assert.equal(request.postDataJSON().action,'pause');phase='paused';return reply(run());}
  throw Error('Unexpected fixture endpoint '+request.method()+' '+u.pathname);
 });
 if(visitTest){
  await page.setViewportSize({width:390,height:780});
  await page.goto(origin+'/indexes?embedded=1&focus=settings.gateway');
  const choice=page.locator('#workspace-sparse-indexing'),note=page.locator('#workspace-sparse-note');
  await choice.waitFor();
  const ready=()=>page.waitForFunction(()=>!document.querySelector('#workspace-sparse-indexing').disabled);
  const requests=()=>calls.filter(c=>c.path.endsWith('/visited-blocks')).map(c=>c.method);
  await ready();
  await choice.focus();await page.keyboard.press('Space');await ready();
  assert.equal(stored,true);
  assert.equal(await choice.isChecked(),true,'Lost confirmation must not show saved visits as off');
  assert.deepEqual(requests(),['GET','POST','GET']);
  for(const mode of ['rejected','mismatch']){
   saveMode=mode;await choice.click();await ready();
   assert.equal(await choice.isChecked(),true);
   assert.match(await note.innerText(),/still on/i);
  }
  readUnavailable=true;saveMode='lost';await choice.click();await ready();
  assert.equal(stored,false);
  assert(await choice.evaluate(n=>n.indeterminate),'Unverified selection must be visibly unknown');
  assert.match(await note.innerText(),/could not confirm/i);
  readUnavailable=false;saveMode='ok';await choice.click();await ready();
  assert(!(await choice.evaluate(n=>n.indeterminate)));
  assert.equal(await choice.isChecked(),stored);
  assert.equal(requests().filter(method=>method==='POST').length,5,'Never repeat a storage write automatically');
  readUnavailable=true;await page.reload();await choice.waitFor();await ready();
  assert(await choice.evaluate(n=>n.indeterminate));
  assert.match(await note.innerText(),/could not confirm/i);
  readUnavailable=false;await page.reload();await choice.waitFor();await ready();
  assert.equal(await choice.isChecked(),stored);
  assert(!(await choice.evaluate(n=>n.indeterminate)));
  assert.deepEqual(requests().slice(-2),['GET','GET']);
  assert.deepEqual(errors,[]);
  console.log('PASS visited-block preference readback, failed confirmations and explicit retry',requests());
  return;
 }
 const progress=()=>calls.filter(c=>c.path==='/api/v1/index/progress'),statuses=()=>calls.filter(c=>c.path==='/api/v1/index/status');
 await page.goto(origin+'/indexes?embedded=1&focus=indexes.gateway');await page.locator('#explorer-feature-checklist').waitFor();await until(()=>progress().length>=3);const first=progress().slice(0,3),intervals=first.slice(1).map((r,i)=>r.at-first[i].at);assert(intervals.every(ms=>ms>=800&&ms<2200),'Visible active progress polls are approximately one second apart');assert.equal(statuses().length,1,'Periodic polls never request a full status audit');
 holdNext=true;await until(()=>release!==null);const heldCount=progress().length;await page.evaluate(()=>{window.refreshBatch=Promise.all(Array.from({length:5},()=>refresh({progressOnly:true})));});await page.waitForTimeout(1700);assert.equal(progress().length,heldCount,'Slow observations do not overlap or accumulate interval polls');release();release=null;await page.evaluate(()=>window.refreshBatch);assert.equal(progress().length,heldCount+1,'Concurrent requests coalesce into one latest follow-up');assert.equal(maxObservationsInFlight,1);
 await page.evaluate(()=>window.postMessage({type:'gateway:workspace-visibility',visible:false},location.origin));await page.waitForFunction(()=>workspaceVisible===false);const hiddenCount=progress().length;await page.waitForTimeout(2200);assert.equal(progress().length,hiddenCount,'A hidden embedded workspace stops polling');
 phase='paused';const beforeShow=statuses().length;await page.evaluate(()=>window.postMessage({type:'gateway:workspace-visibility',visible:true},location.origin));await until(()=>statuses().length>beforeShow);await page.evaluate(()=>window.postMessage({type:'gateway:workspace-address',address:'indexes.gateway'},location.origin));await until(()=>observationsInFlight===0);const pausedAt=statuses().at(-1).finished,pausedCount=progress().length;await page.waitForTimeout(2200);assert.equal(progress().length,pausedCount,'Paused work does not keep active one-second polling');await until(()=>progress().length>pausedCount,5000);assert(progress().at(-1).at-pausedAt>=4500,'Paused work retains the five-second cadence');
 for(const next of ['waiting','pausing']){phase=next;await page.evaluate(()=>refresh({progressOnly:true}));const marker=progress().length,at=progress().at(-1).finished;await until(()=>progress().length>marker);const interval=progress().at(-1).at-at;assert(interval>=800&&interval<2200,next+' resumes the active cadence');}
 // Document visibility is distinct from the shell's embedded-panel visibility.
 await page.evaluate(()=>{window.fixtureHidden=true;Object.defineProperty(document,'hidden',{configurable:true,get:()=>window.fixtureHidden});document.dispatchEvent(new Event('visibilitychange'));});const documentHidden=progress().length;await page.waitForTimeout(2200);assert.equal(progress().length,documentHidden);await page.evaluate(()=>{window.fixtureHidden=false;document.dispatchEvent(new Event('visibilitychange'));});await until(()=>progress().length>documentHidden);
 const terminalStart=statuses().length;assert.equal(await page.locator('#index-timeline').evaluate(()=>timeline.model('blocks').total),0);phase='complete';await until(()=>statuses().length>terminalStart);assert.equal(statuses().length,terminalStart+1,'One run terminal boundary requests exactly one full snapshot');await until(()=>observationsInFlight===0);assert.equal(await page.locator('#index-timeline').evaluate(()=>timeline.model('blocks').total),11,'Terminal full snapshot promptly settles filled coverage');assert.equal(await page.locator('.explorer-feature[data-feature=block-browsing]').getAttribute('data-state'),'scoped','Home receives the settled coverage without waiting thirty seconds');assert.equal(calls.filter(c=>c.method==='POST').length,0,'Terminal observation creates no indexing mutations');await page.evaluate(()=>refresh({progressOnly:true}));assert.equal(statuses().length,terminalStart+1,'Repeated terminal observations do not repeat the full audit');fixtureJob={id:'terminal-job-fixture',index:'blocks',state:'running'};await page.evaluate(()=>refresh({progressOnly:true}));const jobStart=statuses().length;fixtureJob={...fixtureJob,state:'failed'};await until(()=>statuses().length>jobStart);await until(()=>observationsInFlight===0);assert.equal(statuses().length,jobStart+1,'A job terminal boundary also settles details once');await page.evaluate(()=>refresh({progressOnly:true}));assert.equal(statuses().length,jobStart+1);phase='running';await page.evaluate(()=>refresh({progressOnly:true}));const beforeControl=statuses().length;await page.locator('#timeline-run-pause').click();await until(()=>statuses().length>beforeControl);const control=calls.find(c=>c.path==='/api/v1/index/run/control');assert(statuses().at(-1).at-control.at<1200,'A control acknowledgement refreshes immediately');assert.equal(phase,'paused');assert.equal(maxObservationsInFlight,1);assert.deepEqual(calls.filter(c=>c.method==='POST').map(c=>c.path),['/api/v1/index/run/control'],'Only the explicit isolated pause gesture mutates fixture intent');assert.deepEqual(errors,[]);
 console.log('Adaptive progress polling browser PASS: active~1s, paused~5s, progress-only periodic reads, no overlapping requests, one coalesced follow-up, both hidden states pause polling, one terminal full refresh settles lanes/Home, immediate control refresh.');
 }finally{await browser.close();}})().catch(error=>{console.error(error);process.exitCode=1;});
