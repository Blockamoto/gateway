'use strict';
// Real timeline/workspace assets with explicit authoritative parent-count fixtures.
// This is UI navigation evidence; it does not claim Bitcoin witness verification.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),http=require('node:http');
const root=path.resolve(__dirname,'..'),outArg=process.argv.indexOf('--out'),out=outArg<0?null:path.resolve(process.argv[outArg+1]);
if(out)fs.mkdirSync(out,{recursive:true});
const pw=(()=>{try{return require('playwright');}catch{return require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const browserPath=[process.env.GATEWAY_TEST_BROWSER,pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[k],'Google/Chrome/Application/chrome.exe')]:[])].find(f=>f&&fs.existsSync(f));
if(!browserPath)throw Error('An existing Chromium browser is required; this check never downloads one.');
// Use the local product assets in the same order as the live workspace. No
// backend, browser profile, peer connection or saved-index writes are needed.
const assets=fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8');
const styles=[...assets.matchAll(/<link rel="stylesheet" href="(\/shell\/[\w.-]+\.css)">/g)].map(m=>m[0]).join('\n');
const scripts=[...assets.matchAll(/<script src="(\/shell\/[\w.-]+\.js)"/g)].map(m=>'<script src="'+m[1]+'"></script>').join('\n');
const html=`<!doctype html><html data-theme="light"><head><meta charset="utf-8">${styles}</head>
<body class="indexes-workspace embedded"><main><div id="index-timeline"></div></main>${scripts}<script>
window.calls=[];window.entities=[];window.focuses=[];window.aborts=0;window.anchor='a'.repeat(64);window.blockCount=6;
window.unexpected=[];window.prepared=[];window.tableVisits=0;
const defs=[{id:'headers',name:'Bitcoin headers',buildable:false},{id:'blocks',name:'Bitcoin blocks',buildable:true}]
  .map(d=>({...d,start_height:0,dependencies:[],rules:[]}));
const state={definitions:defs,instances:[],providers:[],live:[],jobs:[],run:{revision:0,prepared:{consumers:[]}},
  timeline:{tip_height:999999,tip_hash:'e'.repeat(64),tracks:[{id:'headers',coverage:[{from:0,to:999999}]},{id:'blocks',coverage:[{from:42,to:42}],potential_from:0}]}};
function fixtureParent(value){
  return {...value,block_hash:anchor,count:value.kind==='block'?blockCount:value.kind==='transaction'?3:[5000000000,0,7][value.outputIndex],entries:[]};
}
async function api(route,body){
  if(route==='recipe-tracks'&&!body)return {recipes:[]};
  if(route==='layout/hierarchy'&&!body)return {revision:0,nodes:[]};
  if(route==='run/prepare'&&body){
    prepared.push(body);return {revision:prepared.length,prepared:body};
  }
  unexpected.push(route);throw Error('Navigation must not start indexing or change a profile');
}
window.timeline=GatewayIndexTimeline.mount({
  document,root:document.getElementById('index-timeline'),api,select:id=>timeline.select(id),notify:()=>{},
  onFocus:value=>focuses.push(value),
  onEntity:(value,options)=>{entities.push({value,options});timeline.acceptResource(value);},
  loadHierarchy:(value,{signal})=>{
    calls.push(value);
    return new Promise((resolve,reject)=>{
      const timer=setTimeout(()=>resolve({...fixtureParent(value),count:value.height===44?null:fixtureParent(value).count}),value.height===43?350:10);
      signal?.addEventListener('abort',()=>{clearTimeout(timer);aborts++;reject(new DOMException('Superseded','AbortError'));},{once:true});
    });
  }
});
timeline.render(state);timeline.health(true);timeline.select('blocks');
const inspector=document.getElementById('timeline-inspector'),panel=document.createElement('div');
panel.className='timeline-inspector-panel';while(inspector.firstChild)panel.append(inspector.firstChild);
const table=document.createElement('section'),bitcoin=document.createElement('section');
table.id='workspace-table-panel';bitcoin.id='indexed-fields-panel';bitcoin.className='table-source-view';
panel.prepend(table);
const long=document.createElement('div');long.style.height='2000px';panel.append(long);inspector.append(panel);
GatewayIndexWorkspace.mountLayout(document.getElementById('index-timeline'));
GatewayIndexBrowser.mount({document,root:bitcoin,sparsePolicy:async()=>false});
GatewayTableFields.mountToolbar({panel:table,bitcoin});
timeline.attachTableFields(bitcoin.tableFormulas.fieldIndex,{showTable(){tableVisits++;}});
window.fixtureFocus=height=>timeline.focus(height,true);
window.fixtureNavigate=(height,delay)=>{
  timeline.cancelPendingNavigation();
  return new Promise(resolve=>setTimeout(()=>{entities.push({external:height});fixtureFocus(height);resolve();},delay));
};
</script></body></html>`;
(async()=>{
 let stale=false;
 const unexpected=[];
 const server=http.createServer((req,res)=>{
   if(req.method==='GET'&&req.url==='/'){res.setHeader('Content-Type','text/html');return res.end(html);}
   if(req.method==='GET'&&req.url==='/favicon.ico'){res.writeHead(204);return res.end();}
   if(req.method==='GET'&&req.url.startsWith('/api/v1/')){
     const span={from:42,to:42};
     const reply={
       '/api/v1/settings/visited-blocks':{enabled:false},
       '/api/v1/table/bitcoin-fields':{state:stale?'stale':'ready',network:'mainnet',revision:'c'.repeat(64),...span,
         fields:['header','transactions'],counts:{header:1,transactions:6},coverage:[span],gaps:[],rows:[],bytes:1024},
       '/api/v1/table/block-hashes':{state:'empty',revision:''},
       '/api/v1/table/calculations':{runs:[]},
       '/api/v1/table/segments':{runs:[]},
       '/api/v1/table/live':{sources:[],runs:[]}
     }[req.url];
     if(reply){res.setHeader('Content-Type','application/json');return res.end(JSON.stringify(reply));}
   }
   if(req.method==='GET'&&/^\/shell\/[\w.-]+\.(?:js|css|svg)$/.test(req.url)){
     const file=path.join(root,'ui','.'+req.url);
     if(fs.existsSync(file)){
       res.setHeader('Content-Type',{'.js':'application/javascript','.css':'text/css','.svg':'image/svg+xml'}[path.extname(file)]);
       return res.end(fs.readFileSync(file));
     }
   }
   unexpected.push(req.method+' '+req.url);res.writeHead(404);res.end();
 });
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));let browser;
 try{
  browser=await pw.chromium.launch({headless:true,executablePath:browserPath});
  const page=await browser.newPage({viewport:{width:1440,height:1000},reducedMotion:'reduce'}),errors=[];
  page.on('pageerror',e=>{errors.push(e.message);console.error(e);});
  page.setDefaultTimeout(5000);
  await page.goto('http://127.0.0.1:'+server.address().port);
  assert.deepEqual(errors,[],'Timeline and Table mount without errors');
  const tracker=page.locator('#timeline-compact-scrubber'),stage=page.locator('#index-timeline');
  const expand=()=>page.locator('#timeline-collapse[aria-expanded=false]').click();
  const collapse=()=>page.locator('#timeline-collapse[aria-expanded=true]').click();
  const source=page.locator('[data-table-source-track="bitcoin"]'),coverage=source.locator('canvas');
  const formula=page.locator('[data-table-field="blocks:block hash"]');
  const markRange=async()=>{
    await page.evaluate(()=>fixtureFocus(41));await page.locator('#timeline-mark-in').click();
    await page.evaluate(()=>fixtureFocus(43));await page.locator('#timeline-mark-out').click();
    await page.evaluate(()=>timeline.waitForChoices());
    assert.deepEqual(await page.evaluate(()=>timeline.getSelection()),[{from:41,to:43}]);
  };
  await tracker.waitFor({state:'visible'});
  assert.equal(await stage.getAttribute('data-timeline-collapsed'),'true');
  // Create a real Table formula and open it again from the track. A browser
  // formula gets no coverage. Only the checked saved source has a filled lane.
  await page.locator('#tf-insert').selectOption('@block_hash');
  const expression=await page.locator('#tf-expression').inputValue();
  assert.equal(expression,'Block hash = REVERSE_BYTES(HASH256(header_hex))');
  await page.locator('#tf-apply').click();
  await formula.waitFor({state:'visible'});
  await page.locator('[data-track-group=saved] .tf-branch-toggle').click();
  await coverage.waitFor({state:'visible'});
  assert.equal(await stage.getAttribute('data-timeline-collapsed'),'false');
  assert.equal(await coverage.getAttribute('data-kind'),'blocks');
  assert.deepEqual(JSON.parse(await coverage.getAttribute('data-coverage')),[{from:42,to:42}]);
  const formulaLane=formula.locator('canvas');
  assert.equal(await formulaLane.count(),1);
  assert.deepEqual(JSON.parse(await formulaLane.getAttribute('data-coverage')),[],'Source bytes alone do not verify Block hash');
  assert.equal(await page.locator('[data-track-id="blocks.block_hash"]').count(),1);
  await formula.locator('.tf-track-name').click();
  assert.equal(await page.evaluate(()=>tableVisits),1);
  assert.equal(await page.locator('#tf-expression').inputValue(),expression);
  const initialCanvases=await page.locator('canvas').count(),trackCount=await page.locator('.tf-track').count();
  const branchCount=await page.locator('[data-track-group]').count();
  assert.equal(trackCount,35,'34 default fields plus the saved source, with no duplicate Block hash');
  assert.equal(branchCount,8,'The seven field sections and saved data');
  assert.ok(initialCanvases<=trackCount+branchCount+1,'One canvas per field or section plus the compact scrubber');
  await markRange();
  const picks=await page.evaluate(()=>timeline.getSelection());
  await page.locator('#tf-index').click();
  await page.locator('#tf-index-dialog[data-state=empty]').waitFor();
  await page.locator('#tf-index-marks').click();
  assert.equal(await page.locator('#tf-index-from').inputValue(),'41');
  assert.equal(await page.locator('#tf-index-to').inputValue(),'43');
  await page.keyboard.press('Escape');
  await coverage.waitFor({state:'visible'});
  await page.locator('#timeline-collapse').click();await page.evaluate(()=>fixtureFocus(42));await tracker.focus();await page.keyboard.press('Enter');assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:42,to:42,fit:false});assert.equal((await page.evaluate(()=>calls)).length,0,'A block fills the lane before its children are requested');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===1);assert.equal(await tracker.getAttribute('data-count'),'6');assert.ok(Number(await tracker.getAttribute('aria-valuenow'))<=Number(await tracker.getAttribute('aria-valuemax')),'Transaction slider never announces the containing block height as an out-of-range ordinal');
  await page.keyboard.press('Home');await page.keyboard.press('ArrowRight');await page.keyboard.press('Enter');assert.equal((await page.evaluate(()=>calls)).length,1,'The selected transaction fills the lane before output loading');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===2);assert.equal(await tracker.getAttribute('data-count'),'3');await page.keyboard.press('End');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===3);assert.equal(await tracker.getAttribute('data-count'),'7');
  await page.keyboard.press('End');assert.equal((await page.evaluate(()=>entities)).at(-1).value.address,'6.2.1.42.bitcoin','Sat offsets are output-local BPS coordinates, including the output position');assert.equal(await page.locator('.timeline-semantic').count(),0,'There is no separate sub-timeline');assert.ok(await page.locator('canvas').count()<=initialCanvases,'Sat navigation has bounded canvas elements');assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),picks,'Hierarchy navigation keeps indexing intent intact');
  const hierarchy=await page.evaluate(()=>timeline.getHierarchy());
  await expand();
  assert.deepEqual(await page.evaluate(()=>timeline.getHierarchy()),hierarchy,'Expansion keeps zoom and focused sat');
  async function assertContainingBlock(){
    assert.equal(await coverage.getAttribute('data-kind'),'containing-block');
    assert.equal(await coverage.getAttribute('data-containing-height'),'42');
    assert.equal(await coverage.getAttribute('data-local'),'true');
    assert.deepEqual(JSON.parse(await coverage.getAttribute('data-coverage')),[],'No block interval is projected onto child positions');
    assert.equal(await formulaLane.getAttribute('data-local'),'false','A formula never inherits the saved source coverage');
    assert.deepEqual(JSON.parse(await formulaLane.getAttribute('data-coverage')),[]);
  }
  await assertContainingBlock();
  await collapse();await tracker.focus();await page.keyboard.press('Escape');
  assert.equal(await stage.getAttribute('data-hierarchy'),'transaction');
  await page.keyboard.press('Escape');
  assert.equal(await stage.getAttribute('data-hierarchy'),'block');
  await page.getByRole('button',{name:'Return to Block 42',exact:true}).click();
  assert.equal((await page.evaluate(()=>entities)).at(-1).value.address,'42.bitcoin','A parent breadcrumb navigates the shared focus');
  assert.deepEqual(await page.evaluate(()=>timeline.getSelection()),picks,'A breadcrumb keeps the marked range');
  await expand();await assertContainingBlock();
  // The former inscription picker was removed from Timeline. The live range
  // handles still need independent pointer and keyboard position tests.
  await page.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb').press('Enter');
  assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:5,fit:false});
  await page.locator('#timeline-range-handles').click();
  const handles=page.locator('#timeline-ruler .timeline-global-handle');
  assert.equal(await handles.count(),2);
  const readMarks=()=>page.evaluate(()=>timeline.getGlobalMarks());
  const selected=await readMarks();
  assert.equal(selected.in.address,'1.42.bitcoin');
  assert.equal(selected.out.address,'4.42.bitcoin');
  assert.equal(selected.in.block_hash,'a'.repeat(64));
  await handles.first().focus();await page.keyboard.press('ArrowRight');
  assert.equal((await readMarks()).in.address,'2.42.bitcoin','Keyboard adjusts the original transaction index');
  const outHandle=await handles.last().boundingBox(),ruler=await page.locator('#timeline-ruler').boundingBox();
  const x=outHandle.x+outHandle.width/2,y=outHandle.y+outHandle.height/2;
  await page.mouse.move(x,y);await page.mouse.down();await page.mouse.move(x-ruler.width/6,y,{steps:6});await page.mouse.up();
  assert.equal((await readMarks()).out.address,'3.42.bitcoin','Pointer adjusts the Out transaction independently');
  assert.deepEqual(await page.evaluate(()=>timeline.getSelection()),[{from:42,to:42}]);
  await page.locator('#tf-index').click();await page.locator('#tf-index-dialog[data-state=empty]').waitFor();
  await page.locator('#tf-index-marks').click();
  assert.equal(await page.locator('#tf-index-from').inputValue(),'42');
  assert.equal(await page.locator('#tf-index-to').inputValue(),'42');
  await page.keyboard.press('Escape');
  await page.locator('#timeline-clear-range').click();
  await collapse();await tracker.focus();await page.keyboard.press('Escape');
  assert.equal(await stage.getAttribute('data-hierarchy'),'chain');
  await expand();await markRange();await collapse();
  await page.evaluate(()=>fixtureFocus(43));await tracker.focus();await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>calls.some(v=>v.height===43));await page.evaluate(()=>fixtureFocus(44));await page.waitForTimeout(450);assert.equal(await page.evaluate(()=>timeline.getHierarchy().length),0,'An obsolete parent request cannot install children');assert.ok(await page.evaluate(()=>aborts>0),'Superseded hierarchy loading is canceled');await tracker.focus();await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>document.getElementById('timeline-hierarchy-note').textContent.includes('unavailable'));assert.equal(await page.evaluate(()=>timeline.getHierarchy().length),0,'Unknown count stays at the parent');
  await page.evaluate(()=>{timeline.returnParent(-1);fixtureFocus(42);timeline.zoomIntoFocus();timeline.zoomIntoFocus();});await page.waitForFunction(()=>timeline.getHierarchy().length===1);const before=await page.evaluate(()=>entities.length),box=await page.locator('#timeline-ruler').boundingBox();await page.mouse.move(box.x+box.width*.1,box.y+15);await page.mouse.down();await page.mouse.move(box.x+box.width*.7,box.y+15,{steps:10});assert.equal(await page.evaluate(()=>entities.length),before,'Scrubbing does not request every crossed transaction');await page.mouse.up();await page.waitForTimeout(1150);assert.equal(await page.evaluate(()=>entities.length),before+1,'A settled scrub requests one transaction');
  await tracker.focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===2);await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===3);assert.equal(await tracker.getAttribute('data-count'),'5000000000','Output value is the exact local sat denominator');assert.ok(await page.locator('canvas').count()<=initialCanvases,'Hundreds of millions of sats do not allocate per-sat elements');await page.keyboard.press('End');assert.equal((await page.evaluate(()=>entities)).at(-1).value.address,'4999999999.0.0.42.bitcoin');const terminal=await page.locator('#timeline-ruler').boundingBox();await page.mouse.move(terminal.x+terminal.width/2,terminal.y+15);await page.mouse.down();await page.mouse.move(terminal.x+terminal.width+80,terminal.y+15,{steps:3});await page.mouse.up();await page.waitForTimeout(1150);assert.equal((await page.evaluate(()=>entities)).at(-1).value.satOffset,4999999999,'Captured pointer past the right edge can reach the final sat even at five-billion scale');await page.evaluate(()=>{timeline.acceptResource({kind:'block',height:42,resolved:true},{kind:'block',height:42,block_hash:anchor,count:6});anchor='b'.repeat(64);blockCount=2;timeline.acceptResource({kind:'block',height:42,resolved:true},{kind:'block',height:42,block_hash:anchor,count:2});});assert.equal(await page.evaluate(()=>timeline.getHierarchy().length),0,'Changed same-height block anchor discards every stale child depth');await tracker.focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===1);assert.equal((await page.evaluate(()=>timeline.getHierarchy()))[0].count,2,'Children are revalidated through the shared resolver instead of an old positional cache');
  await expand();
  // Replacing the block at the same height must remove both stale child
  // positions and stale saved coverage while leaving the local formula.
  stale=true;
  await page.evaluate(()=>timeline.render({...state,timeline:{...state.timeline,tip_hash:'f'.repeat(64)}}));
  await page.locator('[data-table-source-track=bitcoin][data-state=stale]').waitFor();
  assert.equal(await source.locator('canvas').count(),0);
  assert.equal(await source.locator('.presentation-lane').textContent(),'No verified range');
  assert.equal(await formula.count(),1);
  assert.deepEqual(await page.evaluate(()=>timeline.getSelection()),picks);
  await collapse();
  const staleBefore=await page.evaluate(()=>entities.length),scrub=await page.locator('#timeline-ruler').boundingBox();await page.mouse.move(scrub.x+scrub.width*.2,scrub.y+15);await page.mouse.down();await page.mouse.move(scrub.x+scrub.width*.6,scrub.y+15,{steps:3});await page.mouse.up();await page.evaluate(()=>fixtureNavigate(45,1400));assert.equal(await page.evaluate(()=>entities.length),staleBefore+1,'A new global request cancels the old deferred child even while the new response is slow');assert.equal((await page.evaluate(()=>entities)).at(-1).external,45);await page.evaluate(()=>timeline.returnParent(-1));await page.locator('#timeline-ruler').focus();await page.keyboard.press('+');const view=await page.evaluate(()=>timeline.getView()),beforeSelections=await page.evaluate(()=>timeline.getSelection('blocks'));await page.evaluate(()=>document.querySelector('.timeline-inspector-panel').scrollTop=100);const scroll=await page.locator('.timeline-inspector-panel').evaluate(n=>n.scrollTop);const lane=await tracker.boundingBox();await page.mouse.move(lane.x+lane.width*.5,lane.y+15);await page.keyboard.down('Space');await page.mouse.down();await page.mouse.move(lane.x+lane.width*.5-40,lane.y-35,{steps:8});await page.mouse.up();await page.keyboard.up('Space');assert.notEqual((await page.evaluate(()=>timeline.getView())).from,view.from,'Space drag pans horizontally');assert.ok(await page.locator('.timeline-inspector-panel').evaluate(n=>n.scrollTop)>scroll,'Space drag pans vertically in the compact workspace');assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),beforeSelections,'Diagonal hand movement does not select ranges');
  async function checkLaneNavigation(locator, mode){
    await locator.scrollIntoViewIfNeeded();const rect=await locator.boundingBox(),point={x:Math.floor(rect.x+rect.width*.37),y:Math.floor(rect.y+rect.height/2)},fraction=(point.x-rect.x)/rect.width,beforeWheel=await page.evaluate(()=>timeline.getView()),beforePicks=await page.evaluate(()=>timeline.getSelection('blocks')),anchor=beforeWheel.from+(beforeWheel.to-beforeWheel.from+1)*fraction;
    await page.mouse.move(point.x,point.y);await page.mouse.wheel(0,100);await page.waitForTimeout(80);assert.deepEqual(await page.evaluate(()=>timeline.getView()),beforeWheel,mode+' plain wheel never zooms');assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),beforePicks,mode+' plain wheel keeps indexing picks');await page.keyboard.down('Control');await page.mouse.wheel(0,-180);await page.keyboard.up('Control');await page.waitForTimeout(80);const afterWheel=await page.evaluate(()=>timeline.getView()),span=afterWheel.to-afterWheel.from+1;assert.ok(span<beforeWheel.to-beforeWheel.from+1,mode+' Ctrl-wheel zooms');assert.ok(Math.abs(anchor-(afterWheel.from+span*fraction))<2,mode+' Ctrl-wheel keeps the pointer anchor '+JSON.stringify({beforeWheel,afterWheel,rect,anchor,ruler:await page.locator('#timeline-ruler').boundingBox()}));assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),beforePicks,mode+' wheel keeps indexing picks');
    const exact=afterWheel.from+Math.floor(span*fraction);await page.mouse.click(point.x,point.y);assert.equal(await page.evaluate(()=>timeline.getPlayhead()),exact,mode+' single click moves to the exact position');assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),beforePicks,mode+' single click does not overwrite indexing picks');
    const beforeJitter=await page.evaluate(()=>timeline.getView());await page.mouse.move(point.x,point.y);await page.mouse.down();await page.mouse.move(point.x+2,point.y+1);assert.deepEqual(await page.evaluate(()=>timeline.getView()),beforeJitter,mode+' pointer jitter stays below the pan threshold');await page.mouse.up();const beforePan=await page.evaluate(()=>timeline.getView()),head=await page.evaluate(()=>timeline.getPlayhead());await page.mouse.move(point.x,point.y);await page.mouse.down();await page.mouse.move(point.x-70,point.y-10,{steps:8});await page.mouse.up();const afterPan=await page.evaluate(()=>timeline.getView());assert.notEqual(afterPan.from,beforePan.from,mode+' plain lane drag pans');assert.equal(afterPan.to-afterPan.from,beforePan.to-beforePan.from,mode+' panning keeps the zoom scale');await page.waitForTimeout(1100);assert.equal(await page.evaluate(()=>timeline.getPlayhead()),head,mode+' the compatibility click after pan never moves the playhead');assert.deepEqual(await page.evaluate(()=>timeline.getSelection('blocks')),beforePicks,mode+' dragging never replaces indexing ranges');
    await page.mouse.click(point.x,point.y);assert.equal(await page.evaluate(()=>timeline.getPlayhead()),afterPan.from+Math.floor((afterPan.to-afterPan.from+1)*fraction),mode+' a fresh click after pan works');
  }
  await page.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb').dblclick();await checkLaneNavigation(tracker,'Compact');await page.locator('#timeline-collapse:not([aria-expanded=true])').click();await checkLaneNavigation(source.locator('.presentation-lane'),'Expanded');await page.locator('#timeline-collapse').click();
  const separator=page.locator('#workspace-viewport-divider');await separator.focus();const initial=await page.locator('#workspace-viewport').boundingBox();await page.keyboard.press('ArrowLeft');const adjusted=await page.locator('#workspace-viewport').boundingBox();assert.ok(adjusted.width>initial.width,'Vertical divider resizes square viewport');assert.ok(Math.abs(adjusted.width-adjusted.height)<2,'Block viewport remains square');await page.evaluate(()=>document.getElementById('workspace-viewport').dataset.resource='transaction');await page.waitForTimeout(50);await separator.focus();await page.keyboard.press('End');const wide=await page.locator('#workspace-viewport').boundingBox();assert.ok(wide.width>adjusted.width,'Transaction flow can use a wider viewport');await page.evaluate(()=>document.getElementById('workspace-viewport').dataset.resource='inscription');await page.waitForTimeout(50);const insc=await page.locator('#workspace-viewport').boundingBox();assert.ok(Math.abs(insc.width-insc.height)<2,'Inscription viewport remains square');await page.setViewportSize({width:600,height:760});await page.waitForTimeout(100);assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'Responsive panes do not overflow the window');
  // Setup must reset navigation without resolving the genesis block or leaving
  // a pending child-navigation timer that could later fetch and write data.
  await page.evaluate(()=>{timeline.returnParent(-1);fixtureFocus(42);timeline.zoomIntoFocus();timeline.zoomIntoFocus();});await page.waitForFunction(()=>timeline.getHierarchy().length===1);
  const setupRuler=await page.locator('#timeline-ruler').boundingBox();await page.mouse.move(setupRuler.x+setupRuler.width*.2,setupRuler.y+15);await page.mouse.down();await page.mouse.move(setupRuler.x+setupRuler.width*.6,setupRuler.y+15,{steps:3});await page.mouse.up();
  const beforeSetup=await page.evaluate(()=>({entities:entities.length,focuses:focuses.length,calls:calls.length})),network=[];page.on('request',request=>network.push(request.url()));
  assert.equal(await page.evaluate(()=>timeline.setPlayheadWithoutNavigation(0)),true);assert.equal(await page.evaluate(()=>timeline.getPlayhead()),0);assert.equal(await stage.getAttribute('data-playhead'),'0');assert.equal(await stage.getAttribute('data-hierarchy'),'chain');assert.equal(await page.locator('#timeline-compact-scrubber').getAttribute('aria-valuenow'),'0');await page.waitForTimeout(1250);
  assert.deepEqual(await page.evaluate(()=>({entities:entities.length,focuses:focuses.length,calls:calls.length})),beforeSetup,'Setup playhead reset cancels pending hierarchy work and never invokes navigation callbacks');assert.deepEqual(network,[],'Setup playhead reset makes no browser requests');
  await page.evaluate(()=>timeline.waitForChoices());
  assert.deepEqual(await page.evaluate(()=>timeline.getSelection()),picks,'Reset preserves indexing intent');
  assert.deepEqual(await page.evaluate(()=>prepared),[],'Table marks must never prepare hidden profile consumers');
  assert.deepEqual(await page.evaluate(()=>unexpected),[],'No indexing requests');
  assert.deepEqual(unexpected,[],'No HTTP writes or unhandled reads. Unexpected requests '+JSON.stringify(unexpected));
  if(out){
    await page.screenshot({path:path.join(out,'timeline-hierarchy-light.png')});
    await page.evaluate(()=>document.documentElement.dataset.theme='dark');
    await page.screenshot({path:path.join(out,'timeline-hierarchy-dark.png')});
  }
  assert.deepEqual(errors,[],'No runtime page errors');
  console.log('Timeline hierarchy PASS. Table tracks and marked ranges, grouped parent positions, five-billion local sats, stale anchor and coverage invalidation, canceled scrubs, exact zoom and pan, responsive panes and setup reset.');
 }finally{await browser?.close();await new Promise(resolve=>server.close(resolve));}
})().catch(error=>{console.error(error);process.exitCode=1;});
