'use strict';
// Render the default skin served by the optional skin directory with isolated API fixtures. No
// real listener, installed profile, stored data or network settings are changed.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const root=path.resolve(__dirname,'..');
const playwright=(()=>{try{return require('playwright')}catch{return require(path.join(os.homedir(),'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules','playwright'))}})();
const browserPath=[process.env.GATEWAY_TEST_BROWSER,playwright.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft','Edge','Application','msedge.exe'),path.join(process.env[k],'Google','Chrome','Application','chrome.exe')]:[])].find(p=>p&&fs.existsSync(p));
const html=fs.readFileSync(path.join(root,'skins/default/index.html'),'utf8');
async function run(){
 const browser=await playwright.chromium.launch({headless:true,executablePath:browserPath});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:900}}),errors=[],mutations=[],unexpected=[];
  const fixture={version:'0.7.1',settings:{onboarded:true,serve_data:true,cache_blocks:true,share_cache:true,storage_cap_mb:1024,rpc_auth_mode:'auto'},core:{connected:false},core_store:{},discovered_peers:[],compatibility:{},bitcoin_p2p:{requested:true,enabled:true,listen_port:48444,automatic_port:true,node_witness:true,blocks_served:2,not_found:3}};
  page.on('pageerror',e=>errors.push(e.message));
  await page.route('**/*',async route=>{
   const request=route.request(),url=new URL(request.url());
   if(request.method()!=='GET'){mutations.push({path:url.pathname,method:request.method()});return route.abort()}
   if(url.origin!=='http://gateway-legacy.test'){unexpected.push(request.url());return route.abort()}
   if(url.pathname==='/legacy')return route.fulfill({contentType:'text/html; charset=utf-8',body:html});
   const responses={
    '/api/v1/p2p/status':fixture,
    '/api/v1/status':{header_height:840000,ready:true},
    '/api/v1/system/status':{supported:false},
    '/api/v1/browser/status':{namespaces:[]},
    '/api/v1/graph/status':{native_complete_through:-1},
    '/api/v1/satline/status':{enabled:true},
    '/api/v1/sync/status':{mode:'on-demand',running:false}
   };
   if(!Object.hasOwn(responses,url.pathname)){unexpected.push(url.pathname);return route.abort()}
   return route.fulfill({contentType:'application/json',body:JSON.stringify(responses[url.pathname])});
  });
  await page.goto('http://gateway-legacy.test/legacy?settings=1');
  await page.waitForFunction(()=>document.querySelector('#drawer.open'));
  const notice=page.locator('[data-bitcoin-serving-status]');
  assert.equal(await notice.count(),1);
  assert.equal(await notice.locator('b').innerText(),'ON');
  assert.match(await notice.innerText(),/port 48,?444/,'Show the actual automatically selected port');
  assert.match(await notice.innerText(),/default port is busy/);
  assert(!((await notice.innerText()).includes('48333')),'Do not substitute the default port');
  assert.match(await notice.innerText(),/served 2 blocks.*3 notfound/,'Keep serving counters visible');
  assert.equal(await page.locator('#serve').isChecked(),true);
  assert.equal(await page.locator('#satlineEnabled').count(),0,'Legacy controls must not offer the deprecated Satline switch');
  assert.match(await page.locator('#settingsBody').innerText(),/Satline history tracing is deferred in this version/);
  assert.equal(await page.locator('#satlineNumber,#satlinePoint,[onclick*=resolveSatlineUI],[onclick*=followSatlineUI]').count(),0,'Deferred Satline cannot be launched from legacy settings');
  assert.equal(await page.locator('a[href="/satline"]').count(),0,'Legacy page has no Satline launch link');
  assert(!html.includes('satlineEnabled'),'The shipped default skin must match automatic local tracing');
  assert.doesNotMatch(html,/cache_blocks\s*:|base\.cache_blocks\s*=/,'Opening and saving the skin must not enable the legacy cache');
  async function render(listener){
   fixture.bitcoin_p2p=listener;fixture.settings.serve_data=listener.requested;
   const before=structuredClone(fixture);
   await page.evaluate(()=>refreshStatus());
   assert.deepEqual(fixture,before,'Rendering must not rewrite saved preferences');
   assert.equal(await page.locator('#serve').isChecked(),listener.requested);
   assert.equal(await page.locator('#cache').count(),0,'Legacy settings must not offer a separate Raw storage switch');
   const help=await page.locator('#settingsBody').innerText();
   assert.match(help,/Raw Blocks retains verified blocks for Explorer and indexing/);
   assert.doesNotMatch(help,/Keep blocks I visit/i);
   assert.equal(await page.locator('#shareCache').isChecked(),true);
   assert.equal(await page.locator('#cap').inputValue(),'1024');
   return notice.innerText();
  }
  let text=await render({requested:true,enabled:true,listen_port:48335,automatic_port:false});
  assert.equal(await notice.locator('b').innerText(),'ON');assert.match(text,/port 48,?335/);assert(!text.includes('default port is busy'));
  const hostile='bind failed: <img src=x onerror="window.injected=true"> & "occupied"';
  text=await render({requested:true,enabled:false,listen_port:0,automatic_port:false,error:hostile});
  assert.equal(await notice.locator('b').innerText(),'UNAVAILABLE');assert(text.includes(hostile),'Show the listener error literally');
  assert(!/\bport \d/.test(text),'A failed listener must not advertise a port');
  assert.equal(await notice.locator('img').count(),0,'Error text must not become HTML');
  assert.equal(await page.evaluate(()=>window.injected),undefined);
  text=await render({requested:true,enabled:false,listen_port:0,automatic_port:false});
  assert.equal(await notice.locator('b').innerText(),'UNAVAILABLE','Requested serving is not off while its listener is unavailable');assert(!/\bport \d/.test(text));
  text=await render({requested:false,enabled:false,listen_port:0,automatic_port:false});
  assert.equal(await notice.locator('b').innerText(),'OFF');assert(!/\bport \d/.test(text));assert(!text.includes(hostile),'Stopping clears stale error text');
  assert.deepEqual(mutations,[],'Reading Advanced controls must not mutate settings or stored data');
  assert.deepEqual(unexpected,[]);assert.deepEqual(errors,[]);
  // Exercise Save against an in-memory responder only.
  const saves=[];let fail=false;
  await page.route('**/api/v1/settings',route=>{
   const request=route.request();
   assert.equal(request.method(),'POST');
   const edit=request.postDataJSON();
   saves.push(edit);
   if(fail)return route.fulfill({status:500,json:{error:'Fixture save failed'}});
   Object.assign(fixture.settings,edit);
   return route.fulfill({json:fixture});
  });
  const cap=page.locator('#cap');
  await cap.fill('256');
  fixture.settings.share_cache=false;
  fixture.bitcoin_p2p={requested:true,enabled:true,listen_port:48449};
  await page.evaluate(()=>refreshStatus());
  assert.match(await notice.innerText(),/48,?449/);
  assert(await cap.evaluate(node=>document.activeElement===node));
  const retained=await cap.inputValue();
  console.log('Cache draft after polling',retained);
  await cap.fill('');
  await page.evaluate(()=>saveSettings());
  console.log('Requests after blank cache limit',saves.length);
  assert.equal(saves.length,0,'Blank must not select unlimited storage');
  assert.equal(retained,'256','Status refresh must preserve a pending cache limit');
  for(const input of ['-1','0.5']){
   await cap.fill(input);await page.evaluate(()=>saveSettings());
   assert.equal(saves.length,0);
  }
  await cap.fill('0');await page.evaluate(()=>saveSettings());
  assert.equal(saves.length,1);
  assert.deepEqual(saves[0],{storage_cap_mb:0},'Keep unrelated preferences that changed during editing');
  assert.equal(await page.locator('#shareCache').isChecked(),false);
  assert(!Object.hasOwn(saves[0],'cache_blocks'));
  await page.evaluate(()=>{window.alert=message=>window.fixtureAlert=message});
  await cap.fill('128');
  fail=true;await page.evaluate(()=>saveSettings());
  assert.equal(await page.evaluate(()=>window.fixtureAlert),'Fixture save failed');
  await page.evaluate(()=>refreshStatus());
  assert.equal(await cap.inputValue(),'128');
  assert(await page.locator('#saveSettings').isEnabled());
  fail=false;await page.evaluate(()=>saveSettings());
  assert.deepEqual(saves.slice(1),[{storage_cap_mb:128},{storage_cap_mb:128}]);
  const privacy=page.locator('#privacyBtn');
  assert.equal(await privacy.innerText(),'PUBLIC LOOKUPS');
  fixture.settings.storage_cap_mb=512;
  fail=true;await page.evaluate(()=>togglePrivacy());
  assert.equal(await privacy.innerText(),'PUBLIC LOOKUPS');
  assert(await privacy.isEnabled());
  fail=false;await page.evaluate(()=>togglePrivacy());
  console.log('Privacy edits after failure and retry',saves.slice(-2).map(edit=>edit.privacy_mode));
  assert.deepEqual(saves.slice(-2),[{privacy_mode:true},{privacy_mode:true}]);
  assert.equal(await privacy.innerText(),'PRIVATE MODE');
  assert.equal(await cap.inputValue(),'512','Privacy cannot revert a concurrent storage change');
  assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);assert.deepEqual(mutations,[]);
  console.log('PASS: Advanced controls shows actual serving ports, automatic fallback, unavailable errors and off state; escaped errors, draft retention and explicit cache limits.');
 }finally{await browser.close()}
}
run().catch(error=>{console.error(error);process.exitCode=1});
