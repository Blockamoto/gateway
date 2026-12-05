'use strict';
// Pointer, keyboard and layout acceptance against the actual source UI and
// isolated API fixtures. No user profile, peer or external service is contacted.
const assert = require('node:assert/strict');
const {selectHeight}=require('./timeline-browser-gestures');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const http = require('node:http');
const root = path.resolve(__dirname, '..');
const outputArg = process.argv.indexOf('--out');
const out = outputArg < 0 ? null : path.resolve(process.argv[outputArg + 1]);
if (out) fs.mkdirSync(out, {recursive:true});
const pw = (() => {try {return require('playwright');} catch {return require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const browserPath = [process.env.GATEWAY_TEST_BROWSER, pw.chromium.executablePath(), ...['ProgramFiles(x86)', 'ProgramFiles', 'LOCALAPPDATA'].flatMap(key => process.env[key] ? [path.join(process.env[key], 'Microsoft/Edge/Application/msedge.exe'), path.join(process.env[key], 'Google/Chrome/Application/chrome.exe')] : [])].find(file => file && fs.existsSync(file));
const base = {version:1, network:'bitcoin-mainnet', start_height:0, arbitrary_start:true, rules:[], dependencies:['headers'], buildable:true};
function fixture() {
  return {
    definitions:[{...base,id:'blocks',name:'Bitcoin blocks',theory:'Stored raw blocks.'}, {...base,id:'headers',name:'Bitcoin headers',buildable:false,dependencies:[]}, {...base,id:'inscriptions',name:'Inscriptions',locked:true,lock_reason:'Locked in this testing build.'}],
    instances:[], providers:[], live:[], jobs:[], job:{}, errors:[],
    timeline:{tip_height:999999,target_height:999999,tracks:[{id:'headers',coverage:[{from:0,to:999999}],gaps:[]},{id:'blocks',coverage:[],gaps:[],coverage_complete:true}]}
  };
}
async function run() {
  const server = http.createServer((req,res) => {res.writeHead(500);res.end('Unexpected unmocked request');});
  await new Promise(resolve => server.listen(0,'127.0.0.1',resolve));
  const origin = 'http://127.0.0.1:' + server.address().port;
  const browser = await pw.chromium.launch({headless:true,executablePath:browserPath});
  try {
    const context = await browser.newContext({viewport:{width:1440,height:1000}, reducedMotion:'reduce',hasTouch:true});
    const page = await context.newPage();
    const errors=[], calls=[], unexpected=[], wheelChecks=[];
    let snapshot=fixture();
    page.on('pageerror', error => errors.push(error.message));
    await page.route('**/*', async route => {
      const req=route.request(), url=new URL(req.url());
      const reply=(body,type='application/json',status=200) => route.fulfill({status,contentType:type,body:type==='application/json'?JSON.stringify(body):body});
      if(url.origin!==origin){unexpected.push(req.method()+' '+url.origin+url.pathname);return route.abort();}
      if(url.pathname==='/indexes')return reply(fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8').replaceAll('__INDEX_NONCE__','fixture'),'text/html');
      if(url.pathname==='/embedded-fixture')return reply('<!doctype html><html><body style="margin:0;height:100dvh;display:grid;grid-template-rows:60px minmax(0,1fr);overflow:hidden"><header>Disposable host layout</header><iframe title="Indexes" src="/indexes?embedded=1" style="width:100%;height:100%;min-height:0;border:0;display:block"></iframe></body></html>','text/html');
      if(url.pathname.startsWith('/shell/')){
        const file=path.resolve(root,'ui','.'+url.pathname);
        assert(file.startsWith(path.resolve(root,'ui/shell')+path.sep));
        return reply(fs.readFileSync(file),url.pathname.endsWith('.js')?'application/javascript':'text/css');
      }
      if(url.pathname==='/favicon.ico')return reply('','image/x-icon');
      if(url.pathname==='/api/v1/appearance')return reply({theme:'light',default:'light'});
      if(url.pathname==='/api/v1/index/layout/hierarchy')return reply({revision:0,nodes:[]});
      if(url.pathname==='/api/v1/index/recipes')return reply([]);
      if(url.pathname==='/api/v1/index/recipes/catalogue')return reply({version:1,sources:[],functions:[],steps:[]});
      if(url.pathname==='/api/v1/network')return reply({enabled:false,headers_user_paused:true,headers:{header_state:'paused'}});
      if(url.pathname==='/api/v1/bitmap/profiles')return reply({instances:[],drafts:[]});
      if(url.pathname==='/api/v1/navigate')return reply({error:'Offline block fixture'},'application/json',503);
      const body=req.method()==='POST'?req.postDataJSON():null;
      calls.push({method:req.method(),path:url.pathname,body});
      if(['/api/v1/index/status','/api/v1/index/progress'].includes(url.pathname))return reply(snapshot);
      if(url.pathname==='/api/v1/bitmap/target-coverage')return reply({state:'not_built',axis:url.searchParams.get('axis'),from:Number(url.searchParams.get('from')),to:Number(url.searchParams.get('to')),bins:[],note:'No target mapping in this fixture.'});
      if(url.pathname==='/api/v1/bitmap/view')return reply({kind:'parcel',instance:'bitmap-parcels-standard-v1-replay-v4',state:'provisional',discovery_state:'not_yet_validated',profile_hash:'c'.repeat(64),discovery_snapshot:{height:792440,block_hash:'a'.repeat(64),commitment:'b'.repeat(64),profile_hash:'c'.repeat(64)},discovery_coverage:[{from:792435,to:792440}],provisional_candidates:[{status:'invalid_syntax',reason:'Unknown target',blocator:'0i9.792440'}]});
      if(url.pathname==='/api/v1/index/query')return reply({rows:[],total:0,total_known:true,inspected_blocks:0,chain_state:'selected_chain'});
      if(url.pathname==='/api/v1/index/plan')return reply({definition:snapshot.definitions.find(d=>d.id===body.index),from:body.from,to:body.to??snapshot.timeline.tip_height,retention:body.retention,dependencies:[],notes:['Disposable plan only.'],storage_estimate:'Fixture',verification:'selected_chain'});
      unexpected.push(req.method()+' '+url.pathname);
      return reply({error:'Unexpected fixture action'},'application/json',500);
    });
    const settle=() => page.evaluate(() => new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    const view=() => page.locator('#index-timeline').evaluate(el=>({from:Number(el.dataset.from),to:Number(el.dataset.to),fit:el.dataset.fit==='true'}));
    const span=value=>value.to-value.from+1;
    const refresh=async()=>{const response=page.waitForResponse(r=>r.url()===origin+'/api/v1/index/status');await page.evaluate(()=>refresh());await response;await settle();};
    const shot=async name=>{if(out)await page.screenshot({path:path.join(out,name+'.png'),fullPage:true});};
    const drag=async(locator,dx,dy=0)=>{const box=await locator.boundingBox();assert(box,'Drag target is visible');const x=box.x+box.width*(await locator.getAttribute('id')==='timeline-divider'?.25:.5),y=box.y+box.height/2;await page.mouse.move(x,y);await page.mouse.down();await page.mouse.move(x+dx,y+dy,{steps:8});await page.mouse.up();await settle();};
    const onlyPlans=()=>assert.deepEqual(calls.filter(c=>c.method==='POST'&&!c.path.endsWith('/plan')),[],'UI navigation, adding tracks and preparing ranges never start indexing');
    const rootBox=()=>page.locator('#index-timeline').boundingBox();
    const editorBox=()=>page.locator('.timeline-editor').boundingBox();
    const horizontal='#timeline-scrollbar-horizontal';
    await page.route('**/api/v1/index/layout',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({schema:1,order:{},revision:0})}));
    await page.goto(origin+'/indexes',{waitUntil:'networkidle'});if(await page.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await page.locator('#timeline-collapse').click();
    await page.locator('#timeline-divider').waitFor();if(await page.locator('#timeline-group-blocks').getAttribute('aria-expanded')==='false')await page.locator('#timeline-group-blocks').click();
    const checkFit=async()=>{
      await settle();
      const fit=await page.locator('#timeline-track-viewport').evaluate(el=>{
        const row=el.querySelector('.timeline-add-track-row').getBoundingClientRect(),plus=el.querySelector('#timeline-add-index').getBoundingClientRect();
        return {gap:el.getBoundingClientRect().bottom-row.bottom,height:row.height,track:parseFloat(getComputedStyle(el).getPropertyValue('--timeline-track-height')),inside:plus.top>=row.top&&plus.bottom<=row.bottom};
      });
      assert(Math.abs(fit.gap)<1,'Expanded timeline ends at the Add row');
      assert.equal(fit.height,fit.track,'Add row matches track zoom');
      assert(fit.inside,'Plus fits inside one row');
    };
    await checkFit();
    const openHeight=(await editorBox()).height;
    await page.locator('#timeline-group-blocks').click();await checkFit();
    assert((await editorBox()).height<openHeight,'Closing a category returns space to the upper workspace');
    await page.locator('#timeline-group-blocks').click();await checkFit();
    const zoomHandle=page.locator('#timeline-scrollbar-vertical .timeline-scroll-handle.end');
    await zoomHandle.press('ArrowDown');await checkFit();
    assert((await editorBox()).height>openHeight,'Zooming tracks grows the panel');
    await zoomHandle.press('Home');await checkFit();
    assert.deepEqual(await page.locator('.timeline-track').evaluateAll(nodes=>nodes.map(n=>n.dataset.index)),['headers','blocks'],'Headers and Blocks are default tracks even without stored blocks');
    assert.equal(await page.locator('#timeline-add-index').isDisabled(),false,'The current authoring command can add categories and saved recipe tracks; opening it is separate from indexing');
    await page.locator('.timeline-track[data-index="blocks"] .timeline-track-select').click();
    await page.locator('#timeline-details').evaluate(el=>el.open=true);
    assert.deepEqual(await page.locator('.timeline-track').evaluateAll(nodes=>nodes.map(n=>n.dataset.index)),['headers','blocks']);
    assert.equal(await page.locator('#timeline-inspector').getAttribute('data-index'),'blocks');
    assert.equal(await page.locator('#timeline-details').evaluate(el=>el.open),true,'Adding an index opens its settings without starting work');
    assert.equal(calls.some(c=>c.method==='POST'),false);
    await refresh();assert.equal(await page.locator('.timeline-track[data-index="blocks"]').count(),1);
    await page.reload({waitUntil:'networkidle'});if(await page.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await page.locator('#timeline-collapse:not([aria-expanded=true])').click();assert.equal(await page.locator('.timeline-track[data-index="blocks"]').count(),1,'An added index with empty coverage survives reload');
    await page.locator('.timeline-track[data-index="blocks"] .timeline-track-select').click();

    // Expanding settings scrolls inside the inspector; workspace stays docked.
    const docked=await editorBox();
    await page.locator('#timeline-details').evaluate(el=>el.open=true);await settle();
    assert.deepEqual(await editorBox(),docked,'Inspector expansion cannot move or resize the timeline');
    // The fitted timeline can leave enough room for all of the fixture's settings.
    await page.locator('#timeline-inspector-panel').evaluate(panel=>{
      const spacer=document.createElement('div');spacer.style.minHeight='1200px';spacer.id='fixture-long-settings';panel.append(spacer);
    });
    const geometry=await page.evaluate(()=>({height:innerHeight,scrollHeight:document.documentElement.scrollHeight,scrollY,inspectorScrollable:document.querySelector('#timeline-inspector-panel').scrollHeight>document.querySelector('#timeline-inspector-panel').clientHeight}));
    assert(geometry.scrollHeight<=geometry.height+1&&geometry.scrollY===0,'The document is a fixed workspace');
    assert(geometry.inspectorScrollable,'Long inspector content has its own scroll area');
    await page.locator('#fixture-long-settings').evaluate(el=>el.remove());
    assert(docked.y+docked.height<=geometry.height&&docked.y+docked.height>geometry.height-40,'Timeline fills the lower workspace');
    const divider=page.locator('#timeline-divider');
    assert.equal(await divider.getAttribute('aria-orientation'),'horizontal');
    await drag(divider,0,-70);const grown=await editorBox();assert(grown.height>docked.height+50);
    await divider.focus();await page.keyboard.press('ArrowDown');assert((await editorBox()).height<grown.height);
    const resized=await editorBox();
    await page.reload({waitUntil:'networkidle'});if(await page.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await page.locator('#timeline-collapse:not([aria-expanded=true])').click();assert(Math.abs((await editorBox()).height-resized.height)<2,'Divider ratio persists across reload');
    await divider.focus();await page.keyboard.press('Home');assert.equal(Number(await divider.getAttribute('aria-valuenow')),Number(await divider.getAttribute('aria-valuemin')));
    await page.keyboard.press('End');assert.equal(Number(await divider.getAttribute('aria-valuenow')),Number(await divider.getAttribute('aria-valuemax')));
    await divider.dblclick({position:{x:(await divider.boundingBox()).width*.25,y:5}});await settle();

    await checkFit();
    await page.locator('#timeline-collapse').click();await page.locator('#timeline-collapse').click();await checkFit();
    await page.setViewportSize({width:1440,height:540});await zoomHandle.press('End');await settle();
    assert(await page.locator('#timeline-track-viewport').evaluate(el=>{
      el.scrollTop=el.scrollHeight;
      return el.scrollTop>0 && Math.abs(el.getBoundingClientRect().bottom-el.lastElementChild.getBoundingClientRect().bottom)<1;
    }),'Overflow scrolls to the full Add row');
    await zoomHandle.press('Home');await page.setViewportSize({width:1440,height:1000});await checkFit();

    if(process.argv.includes('--fit-only')){
      assert.deepEqual(errors,[]);onlyPlans();
      console.log('Timeline fit PASS: category changes, track zoom, Add row, collapse, divider, reload and overflow.');
      return;
    }

    // The two horizontal edges independently anchor the opposite boundary.
    await page.locator('#timeline-fit').click();
    const barBox=await page.locator(horizontal).boundingBox();
    await drag(page.locator(horizontal+' .end'),-barBox.width*.2);
    const endZoom=await view();assert.equal(endZoom.from,0);assert(endZoom.to>0&&endZoom.to<999999,'Nonlinear end resize reduces the actual range while keeping its left anchor');
    await drag(page.locator(horizontal+' .start'),barBox.width*.01);
    const startZoom=await view();assert.equal(startZoom.to,endZoom.to,'Left handle preserves right endpoint');assert(startZoom.from>0&&startZoom.from<startZoom.to,'Nonlinear start resize preserves a nonempty actual range');
    await drag(page.locator(horizontal+' .timeline-scroll-thumb'),barBox.width*.05);
    const thumbPan=await view();assert.equal(span(thumbPan),span(startZoom));assert(thumbPan.from>startZoom.from);
    assert.equal(await page.locator(horizontal+' .timeline-scroll-thumb').getAttribute('aria-orientation'),'horizontal');
    await page.locator(horizontal+' .start').focus();await page.keyboard.press('ArrowRight');assert((await view()).from>thumbPan.from,'Zoom handle is keyboard operable');

    const lane=page.locator('.timeline-lane[data-index="blocks"]');
    const pointer=async fraction=>{const box=await lane.boundingBox();const p={x:box.x+box.width*fraction,y:box.y+Math.min(30,box.height/2)};await page.mouse.move(p.x,p.y);return p;};
    const wheelState=async()=>({view:await view(),selection:await lane.getAttribute('data-selection'),height:await page.locator('#index-timeline').evaluate(el=>el.style.getPropertyValue('--timeline-track-height'))});
    const initialTrackViewport=page.locator('#timeline-track-viewport');
    assert(await initialTrackViewport.evaluate(el=>el.scrollHeight<=el.clientHeight),'The short initial track list has no vertical overflow');
    await pointer(.73);const beforePlainWheel=await wheelState();await page.mouse.wheel(0,120);await settle();
    assert.deepEqual(await wheelState(),beforePlainWheel,'Plain lane wheel never zooms or edits selections/heights even when there are no tracks to scroll');
    wheelChecks.push({case:'plain-lane-without-overflow',unchanged:true});
    await lane.evaluate(el=>el.addEventListener('wheel',event=>{window.acceptanceWheelX=event.clientX;},{once:true}));
    await pointer(.73);const beforeWheel=await view();
    await page.keyboard.down('Control');await page.mouse.wheel(0,-100);await page.keyboard.up('Control');await settle();
    const afterWheel=await view();assert(span(afterWheel)<span(beforeWheel));
    const wheelAnchor=await lane.evaluate(el=>(window.acceptanceWheelX-el.getBoundingClientRect().left)/el.getBoundingClientRect().width);
    assert(Math.abs((beforeWheel.from+span(beforeWheel)*wheelAnchor)-(afterWheel.from+span(afterWheel)*wheelAnchor))<=3,'Ctrl-wheel zoom preserves the block beneath the pointer');
    async function anchoredModifiedWheel(target,modifier,name){
      const box=await target.boundingBox(),point={x:box.x+box.width*.61,y:box.y+Math.min(15,box.height/2)},before=await view();
      await target.evaluate(el=>el.addEventListener('wheel',event=>{window.acceptanceWheelX=event.clientX;},{once:true}));
      await page.mouse.move(point.x,point.y);await page.keyboard.down(modifier);await page.mouse.wheel(0,-50);await page.keyboard.up(modifier);await settle();
      const after=await view(),fraction=await page.locator('#timeline-ruler').evaluate(el=>Math.max(0,Math.min(1,(window.acceptanceWheelX-el.getBoundingClientRect().left)/el.getBoundingClientRect().width)));
      assert(span(after)<span(before),name+' zooms intentionally');
      assert(Math.abs(before.from+span(before)*fraction-after.from-span(after)*fraction)<=3,name+' keeps the pointer anchor');
      wheelChecks.push({case:name,modifier,pointerFraction:fraction,rangeBefore:before,rangeAfter:after});
    }
    await anchoredModifiedWheel(lane,'Meta','Command-wheel over data');
    await anchoredModifiedWheel(page.locator('#timeline-ruler'),'Control','Ctrl-wheel over ruler');
    await pointer(.5);const beforePan=await view();await page.keyboard.down('Shift');await page.mouse.wheel(0,120);await page.keyboard.up('Shift');await settle();
    assert.equal(span(await view()),span(beforePan));assert((await view()).from>beforePan.from,'Shift-wheel pans horizontally');
    const beforeTrackpad=await view();await page.mouse.wheel(-80,0);await settle();assert((await view()).from<beforeTrackpad.from,'Horizontal trackpad delta pans');
    const beforeDiagonalPan=await view();await page.mouse.wheel(80,3);await settle();
    assert.equal(span(await view()),span(beforeDiagonalPan));assert((await view()).from>beforeDiagonalPan.from,'Dominant horizontal trackpad movement still pans with slight vertical drift');
    const thumb=await page.locator(horizontal+' .timeline-scroll-thumb').boundingBox();await page.mouse.move(thumb.x+thumb.width/2,thumb.y+thumb.height/2);
    const beforeBarWheel=await view();await page.keyboard.down('Control');await page.mouse.wheel(0,-60);await page.keyboard.up('Control');await settle();
    assert(span(await view())<span(beforeBarWheel),'Ctrl-wheel on the custom scrollbar zooms the timeline');

    // Ordinary lane dragging pans after a threshold without exploring or
    // replacing indexing selections; a later deliberate click still works.
    const picksBeforeDrag=await lane.getAttribute('data-selection'),beforePlainDrag=await view();
    const focusBeforeDrag=await page.locator('#index-timeline').getAttribute('data-playhead');
    await drag(lane,45);
    assert((await view()).from<beforePlainDrag.from,'Ordinary lane drag pans horizontally');
    assert.equal(span(await view()),span(beforePlainDrag),'Ordinary pan keeps zoom scale');
    assert.equal(await lane.getAttribute('data-selection'),picksBeforeDrag,'Ordinary pan preserves indexing picks');
    assert.equal(await page.locator('#index-timeline').getAttribute('data-playhead'),focusBeforeDrag,'Pan release does not explore its last block');

    // Space grab must not inspect a block, and must release on cancel/blur.
    await page.locator('.timeline-track[data-index="headers"] .timeline-track-select').click();
    const selection=await page.locator('#timeline-inspector').evaluate(el=>({id:el.dataset.index,kind:el.dataset.kind}));
    await lane.focus();const beforeGrab=await view();await page.keyboard.down('Space');await drag(lane,80);await page.keyboard.up('Space');
    assert((await view()).from<beforeGrab.from);assert.deepEqual(await page.locator('#timeline-inspector').evaluate(el=>({id:el.dataset.index,kind:el.dataset.kind})),selection,'A pan release does not also select the dragged track');
    const delayed=await lane.boundingBox();await lane.focus();await page.keyboard.down('Space');await page.mouse.move(delayed.x+delayed.width*.5,delayed.y+30);await page.mouse.down();await page.mouse.move(delayed.x+delayed.width*.6,delayed.y+30,{steps:4});
    await page.keyboard.up('Space');await page.waitForTimeout(650);await page.mouse.up();await settle();
    assert.deepEqual(await page.locator('#timeline-inspector').evaluate(el=>({id:el.dataset.index,kind:el.dataset.kind})),selection,'Releasing Space before a delayed mouseup cannot produce a selection');
    assert.equal(await page.locator('#index-timeline').getAttribute('data-hand'),null);
    await page.locator('.timeline-track[data-index="blocks"] .timeline-track-select').click();await page.locator('#timeline-inspector-tab').click();await page.locator('#timeline-details').evaluate(el=>el.open=true);await page.locator('#timeline-inspector-panel').evaluate(el=>{const input=document.createElement('input');input.type='number';input.id='fixture-typing';el.prepend(input);});await page.locator('#fixture-typing').fill('123');await page.locator('#fixture-typing').press('Space');assert.equal(await page.locator('#fixture-typing').inputValue(),'123');await page.locator('#fixture-typing').evaluate(el=>el.remove());assert.equal(await page.locator('#index-timeline').getAttribute('data-hand'),null,'Typing in number inputs never activates grab mode');await page.locator('#timeline-details').evaluate(el=>el.open=false);await page.locator('.timeline-track[data-index="headers"] .timeline-track-select').click();
    await lane.focus();await page.keyboard.down('Space');await page.evaluate(()=>window.dispatchEvent(new Event('blur')));await page.keyboard.up('Space');
    assert.equal(await page.locator('#index-timeline').getAttribute('data-hand'),null);
    assert.equal(await page.locator('#index-timeline').getAttribute('data-dragging'),null);

    // Actual Chromium touch events exercise midpoint anchoring, distinct from
    // the Ctrl-wheel events a desktop precision trackpad normally produces.
    await page.locator('#timeline-fit').click();await pointer(.5);
    await page.keyboard.down('Control');await page.mouse.wheel(0,-100);await page.keyboard.up('Control');await settle();
    const touchBox=await lane.boundingBox(), mid=touchBox.x+touchBox.width*.6, y=touchBox.y+touchBox.height/2;
    const cdp=await context.newCDPSession(page),beforePrecisionPinch=await view();
    await cdp.send('Input.dispatchMouseEvent',{type:'mouseWheel',x:mid,y,deltaX:0,deltaY:-16,modifiers:2});await settle();
    assert(span(await view())<span(beforePrecisionPinch),'Precision trackpad pinch represented by pixel Ctrl-wheel still zooms');
    assert.equal(await page.evaluate(()=>visualViewport.scale),1,'Timeline pinch does not zoom the browser page');
    const beforePinch=await view();
    const touch=(a,b)=>[{x:mid-a,y,id:1},{x:mid+b,y,id:2}];
    await cdp.send('Input.dispatchTouchEvent',{type:'touchStart',touchPoints:touch(35,35)});
    await cdp.send('Input.dispatchTouchEvent',{type:'touchMove',touchPoints:touch(65,65)});
    await cdp.send('Input.dispatchTouchEvent',{type:'touchEnd',touchPoints:[]});await settle();
    const afterPinch=await view();assert(span(afterPinch)<span(beforePinch),'Two-finger touch pinch zooms the chain');
    assert(Math.abs(beforePinch.from+span(beforePinch)*.6-afterPinch.from-span(afterPinch)*.6)<=3,'Touch zoom anchors at finger midpoint');
    await cdp.detach();

    // Bitcoin landmarks are independent scales, not falsely nested epochs.
    await page.locator('#timeline-fit').click();
    const fitMarks=await page.locator('.timeline-ruler-tick').evaluateAll(nodes=>nodes.map(n=>({height:Number(n.dataset.height),kind:n.classList.contains('halving')?'halving':n.classList.contains('difficulty')?'difficulty':'regular'})));
    assert(fitMarks.some(m=>m.kind==='halving'&&m.height===210000));
    await selectHeight(page,210000);
    assert.equal(await page.locator('.timeline-ruler-tick.difficulty[data-height="210000"]').count(),0,'Halving boundaries are not invented difficulty boundaries');
    await selectHeight(page,201600);
    assert.equal(await page.locator('.timeline-ruler-tick.difficulty[data-height="201600"]').count(),1);
    await shot('workspace-landmarks');

    // Enough established rows to exercise ordinary scrolling and both vertical
    // handles without enabling additional real application features.
    for(let i=0;i<8;i++){
      const id='bitmap-districts-'+i.toString(16).padStart(32,'0');snapshot.definitions.push({...base,id,name:'Fixture District '+i});
      snapshot.instances.push({definition:id,checkpoint:{from:0,height:10},coverage:[{from:0,to:10}],verification:'selected_chain'});
    }
    snapshot.timeline.tracks[1]={id:'blocks',coverage:[{from:499990,to:500010}],gaps:[{from:500000,to:500000}],coverage_complete:false};
    await refresh();await page.locator('#timeline-group-bitmap').click();const sizeControl=page.locator('#timeline-scrollbar-vertical .timeline-scroll-handle.end');await sizeControl.focus();await page.keyboard.press('Home');for(let n=0;n<4;n++)await page.keyboard.press('ArrowDown');
    const trackViewport=page.locator('#timeline-track-viewport');
    await lane.scrollIntoViewIfNeeded();
    async function verticalWheelCase(name,target,{dx=0,dy=120,modifiers=[],expectScroll=true}={}){
      await trackViewport.evaluate(el=>el.scrollTop=0);await settle();
      const point=typeof target==='function'?await target():await target.evaluate(el=>{const r=el.getBoundingClientRect();return{x:r.x+r.width/2,y:r.y+r.height/2};});
      const before=await wheelState(),scrollBefore=await trackViewport.evaluate(el=>el.scrollTop);
      await page.mouse.move(point.x,point.y);for(const modifier of modifiers)await page.keyboard.down(modifier);
      try{await page.mouse.wheel(dx,dy);}finally{for(const modifier of [...modifiers].reverse())await page.keyboard.up(modifier);}
      await settle();const scrollAfter=await trackViewport.evaluate(el=>el.scrollTop);
      assert.deepEqual(await wheelState(),before,name+' preserves timeline range, selections and row height');
      if(expectScroll)assert(scrollAfter>scrollBefore,name+' scrolls the visible track list');
      wheelChecks.push({case:name,point,dx,dy,modifiers,scrollBefore,scrollAfter});
    }
    for(const width of [1440,390]){
      await page.setViewportSize({width,height:width===390?844:1000});await settle();
      assert(await trackViewport.evaluate(el=>el.scrollHeight>el.clientHeight),'Overflow fixture needs a scrollable list at '+width);
      const group=page.locator('.timeline-group[data-group="blocks"] .timeline-group-heading');
      const heading=page.locator('.timeline-track[data-index="headers"] .timeline-track-heading');
      const cases=[['group heading',group],['nested group control',group.locator('strong')],['ordinary nested label',heading.locator('strong')],['nested Arm control',page.locator('.timeline-track[data-index="blocks"] [data-control=arm]')],['label padding',async()=>heading.evaluate(el=>{const r=el.getBoundingClientRect();return{x:r.x+2,y:r.bottom-3};})],['ruler label padding',async()=>page.locator('.timeline-ruler-label').evaluate(el=>{const r=el.getBoundingClientRect();return{x:r.right-2,y:r.y+r.height/2};})]];
      for(const [name,target] of cases)await verticalWheelCase(width+' '+name,target);
      for(const modifier of ['Control','Meta','Alt','Shift']){
        await verticalWheelCase(width+' label '+modifier+' with diagonal drift',heading.locator('strong'),{dx:3,dy:120,modifiers:[modifier]});
        await verticalWheelCase(width+' toolbar Fit button '+modifier,page.locator('#timeline-fit'),{dx:3,dy:120,modifiers:[modifier]});
      }
      const dividerPoint=async offset=>page.locator('.timeline-ruler-label').evaluate((label,offset)=>{const r=label.getBoundingClientRect(),row=document.querySelector('.timeline-track[data-index="headers"]').getBoundingClientRect();return{x:offset<0?Math.floor(r.right+offset):Math.ceil(r.right+offset),y:row.y+row.height/2};},offset);
      await verticalWheelCase(width+' one pixel left of column divider',()=>dividerPoint(-1),{dx:3,modifiers:['Control']});
      await verticalWheelCase(width+' one pixel right of column divider plain',()=>dividerPoint(1),{dx:3});
      await trackViewport.evaluate(el=>el.scrollTop=0);await settle();const right=await dividerPoint(1),rightBefore=await view();
      await page.mouse.move(right.x,right.y);await page.keyboard.down('Control');await page.mouse.wheel(0,-80);await page.keyboard.up('Control');await settle();
      assert(span(await view())<span(rightBefore),width+' one pixel right of the label divider permits intentional Ctrl zoom');
      await verticalWheelCase(width+' data lane vertical with diagonal drift',lane,{dx:3,dy:120});
      await verticalWheelCase(width+' right scrollbar gutter',page.locator('#timeline-scrollbar-vertical'),{modifiers:['Alt']});
      const add=page.locator('.timeline-track:not([hidden]) .timeline-track-heading').last();await add.scrollIntoViewIfNeeded();await settle();
      const addPoint=await add.evaluate(el=>{const r=el.getBoundingClientRect();return{x:r.x+3,y:r.y+r.height/2};});
      const addBefore=await wheelState(),addScroll=await trackViewport.evaluate(el=>el.scrollTop);
      await page.mouse.move(addPoint.x,addPoint.y);await page.keyboard.down('Control');await page.mouse.wheel(3,-120);await page.keyboard.up('Control');await settle();
      assert((await trackViewport.evaluate(el=>el.scrollTop))<addScroll,width+' bottom track label gap scrolls upward');assert.deepEqual(await wheelState(),addBefore,width+' bottom track label gap cannot zoom');
      wheelChecks.push({case:width+' bottom track label gap',scrollBefore:addScroll,scrollAfter:await trackViewport.evaluate(el=>el.scrollTop)});
      const selectedTrack=page.locator('.timeline-track[data-index="blocks"] .timeline-track-select');await selectedTrack.scrollIntoViewIfNeeded();await selectedTrack.click();
      await page.locator('#timeline-inspector-tab').click();await page.locator('#timeline-details').evaluate(el=>el.open=true);
      await page.locator('#timeline-collapse').click();await settle();
      const inspectorScroll=page.locator('#timeline-inspector-panel');
      assert(await inspectorScroll.evaluate(el=>el.scrollHeight>el.clientHeight),width+' collapsed inspector has visible overflow for wheel regression');
      for(const [name,target,modifier] of [['compact history button',page.locator('#timeline-history-back'),'Control'],['compact button',page.locator('#timeline-collapse:not([aria-expanded=true])'),'Meta'],['compact padding',page.locator('.timeline-compact-label'),'Alt'],['compact history button shift',page.locator('#timeline-history-back'),'Shift'],['compact actual lane',page.locator('#timeline-compact-scrubber'),null]]){
        await inspectorScroll.evaluate(el=>el.scrollTop=0);const hiddenScroll=await trackViewport.evaluate(el=>el.scrollTop),before=await wheelState(),box=await target.boundingBox();
        await page.mouse.move(box.x+box.width/2,box.y+box.height/2);if(modifier)await page.keyboard.down(modifier);
        try{await page.mouse.wheel(3,120);}finally{if(modifier)await page.keyboard.up(modifier);}await settle();
        assert((await inspectorScroll.evaluate(el=>el.scrollTop))>0,width+' '+name+' scrolls the visible collapsed inspector');
        assert.equal(await trackViewport.evaluate(el=>el.scrollTop),hiddenScroll,width+' '+name+' cannot scroll the hidden track list');
        assert.deepEqual(await wheelState(),before,width+' '+name+' preserves timeline range/picks/height');
        wheelChecks.push({case:width+' '+name,modifier,visibleInspectorScroll:await inspectorScroll.evaluate(el=>el.scrollTop)});
      }
      await anchoredModifiedWheel(page.locator('#timeline-compact-scrubber'),'Control',width+' compact right-side Ctrl zoom');
      await page.locator('#timeline-collapse:not([aria-expanded=true])').click();await page.locator('#timeline-details').evaluate(el=>el.open=false);await settle();
    }
    await page.setViewportSize({width:1440,height:1000});await settle();
    const height=()=>page.locator('#index-timeline').evaluate(el=>Number.parseFloat(el.style.getPropertyValue('--timeline-track-height')));
    await trackViewport.evaluate(el=>el.scrollTop=0);await pointer(.5);const beforeHeight=await height();
    await page.keyboard.down('Alt');await page.mouse.wheel(0,-100);await page.keyboard.up('Alt');await settle();assert.notEqual(await height(),beforeHeight,'Alt-wheel changes track height');
    const vertical='#timeline-scrollbar-vertical';
    const beforeEnd=await height();await drag(page.locator(vertical+' .end'),0,18);assert.notEqual(await height(),beforeEnd,'Bottom vertical handle changes track height');
    await trackViewport.evaluate(el=>el.scrollTop=120);await settle();const beforeStart=await height();await drag(page.locator(vertical+' .start'),0,12);assert.notEqual(await height(),beforeStart,'Top vertical handle changes track height');
    const storedHeight=await height();await page.reload({waitUntil:'networkidle'});if(await page.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await page.locator('#timeline-collapse:not([aria-expanded=true])').click();assert.equal(await height(),storedHeight,'Track height persists');
    await page.locator('.timeline-track[data-index="blocks"] .timeline-track-select').click();
    assert.match(await page.locator('#timeline-selection-note').innerText(),/partial|not been mapped/i);
    assert.deepEqual(await lane.evaluate(el=>JSON.parse(el.dataset.coverage)),[{from:499990,to:499999},{from:500001,to:500010}],'A one-block gap survives partial coverage mapping');
    await selectHeight(page,500000);assert.equal(await page.locator('#index-timeline').getAttribute('data-playhead'),'500000');

    // Range execution now belongs only to shared transport; its pointer and
    // keyboard interactions are exercised in the global selection regression.
    await page.locator('#timeline-inspector-tab').click();await page.locator('#timeline-details').evaluate(el=>el.open=true);
    assert.equal(await page.locator('#build-range-picker').isVisible(),false,'No duplicate per-index range editor');
    assert.equal(await page.locator('#timeline-run-start').isVisible(),true);onlyPlans();

    // Each theme and small viewport keeps both panes inside the application.
    for(const theme of ['light','dark'])for(const width of [1440,390]){
      await page.evaluate(mode=>document.documentElement.dataset.theme=mode,theme);await page.setViewportSize({width,height:width===390?844:1000});await settle();
      const box=await editorBox(), bounds=await rootBox();
      assert(box.y>=bounds.y&&box.y+box.height<=bounds.y+bounds.height+1);
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth&&document.documentElement.scrollHeight<=innerHeight+1),'Fixed workspace remains within '+theme+' '+width);
      await shot('workspace-'+theme+'-'+width);
    }
    await page.setViewportSize({width:1280,height:900});
    await page.goto(origin+'/embedded-fixture',{waitUntil:'networkidle'});
    const frame=page.frameLocator('iframe');if(await frame.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await frame.locator('#timeline-collapse:not([aria-expanded=true])').click();await frame.locator('#timeline-divider').waitFor();if(await frame.locator('#timeline-group-blocks').getAttribute('aria-expanded')==='false')await frame.locator('#timeline-group-blocks').click();
    const embeddedBefore=await frame.locator('.timeline-editor').boundingBox();
    await frame.locator('.timeline-track[data-index="blocks"] .timeline-track-select').click();
    await frame.locator('#timeline-details').evaluate(el=>el.open=true);await settle();
    assert.deepEqual(await frame.locator('.timeline-editor').boundingBox(),embeddedBefore,'Fixed-height embedding preserves timeline docking');
    assert(embeddedBefore.y+embeddedBefore.height<=900&&embeddedBefore.y>=60);
    await shot('workspace-embedded');

    // The inscription ghost is the suggested occurrence scan span, independent
    // of saved coverage and a user's chosen history origin. Exercise the real
    // renderer and range picker with a disposable unlocked catalog response.
    snapshot=fixture();
    Object.assign(snapshot.definitions.find(d=>d.id==='inscriptions'),{locked:false,lock_reason:''});
    snapshot.live=[{index:'inscriptions',initial_from:0,on:false,enabled:false}];
    await page.goto(origin+'/indexes',{waitUntil:'networkidle'});
    if(await page.locator('#timeline-collapse:not([aria-expanded=true])').isVisible())await page.locator('#timeline-collapse:not([aria-expanded=true])').click();
    if(await page.locator('#timeline-group-ordinals').getAttribute('aria-expanded')==='false')await page.locator('#timeline-group-ordinals').click();
    await page.locator('.timeline-track[data-index="inscriptions"] .timeline-track-select').click();
    await page.locator('#timeline-fit').click();await settle();
    const inscriptionLane=page.locator('.timeline-lane[data-index="inscriptions"]');
    const potential=()=>inscriptionLane.evaluate(el=>JSON.parse(el.dataset.potential));
    assert.deepEqual(await potential(),[{from:767430,to:999999}],'An empty mainnet inscription track starts at the catalog scan suggestion when projection metadata is absent');
    assert.deepEqual(await inscriptionLane.evaluate(el=>JSON.parse(el.dataset.coverage)),[],'A potential span never creates indexed coverage');
    await page.locator('#timeline-details').evaluate(el=>el.open=true);await settle();
    assert.equal(await page.locator('#build-range-picker').isVisible(),false,'Global range supersedes hidden legacy picker');
    snapshot.timeline.tracks.push({id:'inscriptions',potential_from:767430,coverage:[{from:767450,to:767470}],gaps:[{from:767460,to:767460}],coverage_complete:false});
    await refresh();await page.locator('#timeline-fit').click();await settle();
    assert.deepEqual(await potential(),[{from:767430,to:999999}],'Partial indexed coverage does not move the potential origin');
    assert.deepEqual(await inscriptionLane.evaluate(el=>JSON.parse(el.dataset.coverage)),[{from:767450,to:767459},{from:767461,to:767470}],'A real unindexed gap stays distinct from the ghost span');
    // Hover is a visual preview, independent of the actual playhead and marks.
    snapshot.definitions.find(d=>d.id==='inscriptions').start_height=767430;
    await refresh();await page.locator('#timeline-fit').click();await selectHeight(page,500000);await page.locator('#timeline-fit').click();await inscriptionLane.scrollIntoViewIfNeeded();await settle();
    const meaningfulCalls=()=>calls.filter(c=>!['/api/v1/index/status','/api/v1/index/progress'].includes(c.path)).length;const beforeHoverCalls=meaningfulCalls(),beforeHoverPlayhead=await page.locator('#index-timeline').getAttribute('data-playhead');
    const marksBefore=await page.evaluate(()=>JSON.stringify(timeline.getGlobalMarks()));
    const hoverAt=async block=>{const axis=await page.locator('#timeline-ruler').boundingBox(),laneBox=await inscriptionLane.boundingBox(),current=await view();await page.mouse.move(axis.x+(block-current.from+.5)/span(current)*axis.width,laneBox.y+laneBox.height/2);};
    await hoverAt(700000);const line=page.locator('.timeline-hover-line');assert.equal(await line.isVisible(),true,JSON.stringify(await page.evaluate(()=>{const l=document.querySelector('.timeline-lane[data-index=inscriptions]').getBoundingClientRect(),r=document.querySelector('#timeline-ruler').getBoundingClientRect(),x=r.left+r.width*.7,y=(l.top+l.bottom)/2;return {lane:l.toJSON(),ruler:r.toJSON(),target:document.elementFromPoint(x,y)?.outerHTML.slice(0,300),overlay:document.querySelector('.timeline-hover-line').parentElement.outerHTML};})));const rawHover=Number(await line.getAttribute('data-position'));assert(Math.abs(rawHover-700000)<2000);
    await page.keyboard.down('Shift');assert.equal(await line.getAttribute('data-position'),'767430','Stationary Shift press previews origin');assert.equal(await page.locator('#index-timeline').getAttribute('data-playhead'),beforeHoverPlayhead);
    await page.keyboard.up('Shift');assert.equal(Number(await line.getAttribute('data-position')),rawHover,'Stationary Shift release restores pointer preview');
    await hoverAt(800000);await page.keyboard.down('Shift');assert.equal(await line.getAttribute('data-position'),'767470','Saved end skips staged work and leaves sparse gaps intact');
    assert.equal(meaningfulCalls(),beforeHoverCalls,'Hover and modifier changes do not make API calls');assert.equal(await page.evaluate(()=>JSON.stringify(timeline.getGlobalMarks())),marksBefore,'Hover does not change In or Out');
    const axis=await page.locator('#timeline-ruler').boundingBox(),laneBox=await inscriptionLane.boundingBox(),current=await view();await page.mouse.click(axis.x+(800000-current.from+.5)/span(current)*axis.width,laneBox.y+laneBox.height/2);await page.keyboard.up('Shift');await settle();assert.equal(await page.locator('#index-timeline').getAttribute('data-playhead'),'767470','Shift-click commits the preview boundary');assert.equal(await page.evaluate(()=>JSON.stringify(timeline.getGlobalMarks())),marksBefore,'Shift-click does not change In or Out');
    const parent=page.locator('#timeline-group-bands-blocks'),parentBox=await parent.boundingBox();await page.mouse.click(parentBox.x+parentBox.width*.3,parentBox.y+parentBox.height/2);await settle();assert.notEqual(await page.locator('#index-timeline').getAttribute('data-playhead'),'767470','Parent group body click moves the actual playhead');await page.mouse.move(2,2);assert.equal(await line.isVisible(),false,'Leaving the tracks clears the hover playhead');
    async function zoomAt(block) {
      const current=await view(),box=await inscriptionLane.boundingBox();
      assert(block>=current.from&&block<=current.to);
      await page.mouse.move(box.x+(block-current.from+.5)/span(current)*box.width,box.y+Math.min(25,box.height/2));
      await page.keyboard.down('Control');await page.mouse.wheel(0,-180);await page.keyboard.up('Control');await settle();
    }
    for(let i=0;i<3;i++)await zoomAt(767430);
    const crossing=await view();
    assert(crossing.from<767430&&crossing.to>767430,'Pointer zoom straddles the inscription boundary');
    assert.deepEqual(await potential(),[{from:767430,to:crossing.to}],'Zoom clips the ghost at its actual block height rather than a difficulty period');
    await page.locator('#timeline-fit').click();await settle();
    for(let i=0;i<4;i++)await zoomAt(700000);
    assert((await view()).to<767430,'The selected zoom lies entirely before the inscription start');
    assert.deepEqual(await potential(),[],'A view before the suggestion has no inscription ghost');
    snapshot.timeline={tip_height:767429,target_height:767429,tracks:[{id:'headers',coverage:[{from:0,to:767429}],gaps:[]},{id:'blocks',coverage:[],gaps:[],coverage_complete:true},{id:'inscriptions',potential_from:767430,coverage:[],gaps:[],coverage_complete:true}]};
    await refresh();await page.locator('#timeline-fit').click();await settle();
    assert.equal((await view()).to,767429);
    assert.deepEqual(await potential(),[],'A chain ending before the potential start cannot create a reversed ghost interval');
    snapshot.timeline.tip_height=snapshot.timeline.target_height=767430;
    snapshot.timeline.tracks[0].coverage=[{from:0,to:767430}];
    await refresh();await page.locator('#timeline-fit').click();await settle();
    assert.deepEqual(await potential(),[{from:767430,to:767430}],'A tip at the suggestion exposes exactly one potential block');
    snapshot.instances=[{definition:'inscriptions',checkpoint:{from:0,height:767430,commitment:'retained-genesis-origin'},coverage:[{from:0,to:10}],verification:'selected_chain'}];
    snapshot.timeline.tracks[2].coverage=[{from:0,to:10}];
    await refresh();await page.locator('.timeline-track[data-index="inscriptions"] .timeline-track-select').click();
    await page.locator('#timeline-details').evaluate(el=>el.open=true);await settle();
    assert.deepEqual(await inscriptionLane.evaluate(el=>JSON.parse(el.dataset.coverage)),[{from:0,to:10}],'Earlier indexed evidence remains visible independently of the presentation suggestion');
    assert.deepEqual(await potential(),[{from:767430,to:767430}],'Retained genesis history does not shift the potential span');
    await shot('workspace-inscription-ghost');
    // Requirements used to be destroyed and recreated on every progress poll,
    // closing the expanded dependency details and pulling the scroll position
    // upward. Exercise the real controller in this disposable profile.
    snapshot.definitions.push({...base,id:'bitmap-parcels-standard-v1-replay-v4',name:'Bitmap Parcels',kind:'parcel',district_instance:'bitmap-districts-standard-v1',start_height:792435});
    snapshot.parcel_prerequisites={reason:'Evidence remains pending until checked.',scope:'Observed coverage only.',district:{state:'coverage_gaps',coverage:[{from:792435,to:792450}],gaps:[{from:792451,to:792499}]},routes:Array.from({length:14},(_,i)=>({id:'route-'+i,state:'coverage_gaps',from:0,to:792500,note:'Evidence needs an explicitly selected proof route.',coverage:[{from:0,to:5}],gaps:[{from:6,to:792500}]}))};
    snapshot.timeline.tip_height=snapshot.timeline.target_height=792500;snapshot.timeline.tracks.push({id:'bitmap-parcels-standard-v1-replay-v4',coverage:[],gaps:[],coverage_complete:true,discovery_state:'not_yet_validated',discovery_coverage:[{from:792435,to:792440}],provisional_discovered_count:2});
    await refresh();await page.evaluate(()=>selectIndex('bitmap-parcels-standard-v1-replay-v4','build'));await page.locator('#timeline-inspector-tab').click();
    const parcelLane=page.locator('.timeline-track[data-index="bitmap-parcels-standard-v1-replay-v4"] canvas');assert.doesNotMatch(await parcelLane.getAttribute('aria-label'),/discovery|provisional|not yet validated/i);assert.equal(await parcelLane.getAttribute('data-discovery-coverage'),null,'Experimental observations do not draw index coverage');assert.doesNotMatch(await page.locator('.timeline-track[data-index="bitmap-parcels-standard-v1-replay-v4"]').textContent(),/discovery|provisional|not yet validated/i);
    const req=page.locator('#index-requirements'),details=req.locator('details'),scroll=page.locator('#timeline-inspector-panel');await details.evaluate(el=>el.open=true);await settle();
    await scroll.evaluate(el=>{el.scrollTop=Math.min(300,el.scrollHeight-el.clientHeight)});const scrollBefore=await scroll.evaluate(el=>el.scrollTop);assert(scrollBefore>0,'dependency panel fixture must scroll');
    const stableNode=await details.evaluate(el=>{window.__dependencyNode=el;return true});assert(stableNode);await refresh();assert.equal(await details.evaluate(el=>el.open),true,'poll preserves expanded evidence');assert.equal(await details.evaluate(el=>el===window.__dependencyNode),true,'unchanged requirements keep DOM and pointer targets');assert.equal(await scroll.evaluate(el=>el.scrollTop),scrollBefore,'poll preserves dependency scroll position');
    await details.locator('summary').evaluate(el=>el.focus({preventScroll:true}));snapshot.parcel_prerequisites.routes[0].note='Updated evidence observation.';await refresh();assert.equal(await details.evaluate(el=>el.open),true,'updated facts preserve expanded evidence');assert.equal(await scroll.evaluate(el=>el.scrollTop),scrollBefore,'updated facts preserve the dependency scroll position');assert.equal(await page.evaluate(()=>document.activeElement?.tagName),'SUMMARY','updated facts restore keyboard focus');
    const beforeRange=await view(),box=await scroll.boundingBox();await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.wheel(0,120);await settle();assert((await scroll.evaluate(el=>el.scrollTop))>scrollBefore,'wheel continues scrolling dependency pane');assert.deepEqual(await view(),beforeRange,'dependency wheel does not zoom or pan the timeline');
    onlyPlans();assert.deepEqual(unexpected,[]);assert.deepEqual(errors,[]);
    console.log('Index timeline workspace gestures PASS: plain-wheel vertical track scrolling, complete label/modifier boundaries, anchored Ctrl/Command zoom and trackpad/touch pinch, Shift/horizontal pan, data-only Alt height, docked layout, persistent splitters, selection preservation and no implicit indexing.');
    if(out)fs.writeFileSync(path.join(out,'acceptance.json'),JSON.stringify({result:'PASS',scope:'Actual UI, synthetic sparse and empty APIs, disposable browser profile; no external network or real indexing',wheelChecks,calls},null,2)+'\n');
  } finally {await browser.close();await new Promise(resolve=>server.close(resolve));}
}
run().catch(error=>{console.error(error);process.exitCode=1;});
