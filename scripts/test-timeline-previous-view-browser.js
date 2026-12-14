'use strict';
// Load the actual Timeline scripts and styles in an ephemeral browser
// context. Every request is intercepted and no Gateway process is started.
const assert=require('node:assert/strict');
const path=require('node:path'),fs=require('node:fs'),os=require('node:os');
const {chromium}=(()=>{try{return require('playwright');}catch{return require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const executablePath=[process.env.GATEWAY_TEST_BROWSER,chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[k],'Google/Chrome/Application/chrome.exe')]:[])].find(f=>f&&fs.existsSync(f));
if(!executablePath)throw Error('Supply GATEWAY_TEST_BROWSER or install a Chromium browser locally.');
const assets=path.resolve(__dirname,'../ui/shell');

async function mount(page){
  await page.route('**/*',route=>route.request().isNavigationRequest()?route.fulfill({
    contentType:'text/html',body:'<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"></head><body class="indexes-workspace embedded"><main><section id="index-timeline"></section></main></body></html>'
  }):route.abort());
  await page.goto('http://127.0.0.1/');
  for(const name of ['style.css','index-timeline.css'])await page.addStyleTag({path:path.join(assets,name)});
  for(const name of ['index-cards.js','index-transport.js','index-timeline.js','index-workspace.js'])await page.addScriptTag({path:path.join(assets,name)});
  await page.evaluate(()=>{
    const root=document.getElementById('index-timeline');
    const state={
      definitions:[{id:'headers',name:'Headers',buildable:false},{id:'blocks',name:'Blocks',buildable:true}]
        .map(d=>({...d,start_height:0,dependencies:[],rules:[],version:1,network:'bitcoin-mainnet'})),
      instances:[],providers:[],live:[],jobs:[],job:{},run:{schema:1,configured:false,prepared:{consumers:[]},run:null},
      timeline:{tip_height:999999,target_height:999999,tracks:[{id:'headers',coverage:[{from:0,to:999999}]},{id:'blocks',coverage:[]}]}
    };
    window.calls=[];
    window.entities=[];
    window.timeline=GatewayIndexTimeline.mount({document,root,select:id=>timeline.select(id),
      onEntity:value=>entities.push(value.address),
      loadHierarchy:async(value,{signal})=>{
        if(window.hold)await new Promise(resolve=>{window.finish=resolve;window.signal=signal;});
        return {...value,block_hash:'a'.repeat(64),count:value.kind==='block'?20:value.kind==='transaction'?4:100000};
      },
      api:async(action,body)=>{
        calls.push(action);
        if(action==='recipe-tracks')return {recipes:[]};
        if(action==='run/prepare'){state.run.prepared=body;state.run.configured=true;return state.run;}
        throw Error('Unexpected action '+action);
      }});
    timeline.render(state);timeline.health(true);timeline.select('blocks');
    const inspector=document.getElementById('timeline-inspector'),panel=document.createElement('div');
    panel.className='timeline-inspector-panel';
    while(inspector.firstChild)panel.append(inspector.firstChild);
    inspector.append(panel);
    GatewayIndexWorkspace.mountLayout(root);
    timeline.setGlobalRange(12,54);
    timeline.setPlayheadWithoutNavigation(500000);
  });
}

async function check(page,collapsed){
  const prev=page.locator('#timeline-previous-view'),all=page.locator('#timeline-full-chain');
  const root=page.locator('#index-timeline');
  const lane=page.locator(collapsed?'#timeline-compact-scrubber':'#timeline-ruler');
  const view=()=>page.evaluate(()=>timeline.getView());
  const marks=await page.evaluate(()=>timeline.getGlobalMarks());
  const depth=n=>page.waitForFunction(level=>timeline.getHierarchy().length===level,n);
  if((await root.getAttribute('data-timeline-collapsed')==='true')!==collapsed)await page.locator('#timeline-collapse').click();
  await lane.waitFor();
  assert(await prev.isVisible()&&await all.isVisible());
  assert.equal(await prev.getAttribute('aria-label'),'Previous view on the timeline');
  assert.match(await all.getAttribute('aria-label'),/Full chain/);
  assert(await prev.isDisabled()&&await all.isDisabled());
  const full=await view();
  await lane.press('=');
  const zoom=await view();
  assert(zoom.from>0&&zoom.to<full.to);
  await lane.press('Enter');
  assert.equal((await view()).from,500000);
  await lane.press('Enter');await depth(1);
  const select=process.platform==='darwin'?'Meta':'Control';
  const history=await page.evaluate(()=>entities.slice());
  await prev.click();
  assert.deepEqual(await view(),zoom,'one return leaves a drilled block at its pre-focus range');
  assert.deepEqual(await page.evaluate(()=>entities),history,'view action reopened the resource');
  await depth(0);
  await page.evaluate(()=>timeline.focusTableRow({kind:'output',height:500001,transactionCount:20,txIndex:5,outputCount:4,outputIndex:2,block_hash:'a'.repeat(64)}));
  await depth(2);
  const outputs=await view();
  await lane.press('Enter');await lane.press('Enter');await depth(3);
  await prev.focus();await prev.press('Enter');
  await depth(2);
  assert.deepEqual(await view(),outputs);
  assert.equal(await page.evaluate(()=>timeline.getNavigationPoint().address),'2.5.500001.bitcoin');
  await prev.click();await depth(0);
  assert.deepEqual(await view(),zoom);
  assert.equal(await page.evaluate(()=>timeline.getPlayhead()),500001);
  await page.evaluate(()=>timeline.focusTableRow({kind:'block',height:5,block_hash:'b'.repeat(64)}));
  assert.equal((await view()).from,0);
  await prev.click();
  assert.deepEqual(await view(),zoom,'recenter should recover the previous window');
  assert.equal(await page.evaluate(()=>timeline.getPlayhead()),5);
  await all.click();
  assert.deepEqual(await view(),full);
  await page.evaluate(()=>timeline.setPlayheadWithoutNavigation(500000));

  await lane.hover();await page.keyboard.down(select);
  await page.mouse.wheel(0,-90);await page.mouse.wheel(0,-90);
  await page.keyboard.up(select);
  await page.waitForFunction(()=>timeline.getView().from>0,null,{timeout:2500});
  await page.waitForTimeout(100);
  await prev.click();assert.deepEqual(await view(),full,'a wheel gesture must be one undo');
  await lane.press('=');
  if(page.viewportSize().width>900){
    const beforeDrag=await view();
    const thumb=await page.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb').boundingBox();
    const x=thumb.x+thumb.width/2,y=thumb.y+thumb.height/2;
    await page.mouse.move(x,y);await page.mouse.down();
    await page.mouse.move(x+45,y,{steps:6});await page.mouse.up();
    assert.notEqual((await view()).from,beforeDrag.from);
    await prev.click();assert.deepEqual(await view(),beforeDrag,'a scrollbar drag must be one undo');
  }
  await all.click();assert.deepEqual(await view(),full);
  await lane.press('Enter');
  await page.evaluate(()=>{window.hold=true;timeline.zoomIntoFocus();});
  await prev.click();
  assert(await page.evaluate(()=>signal.aborted),'late navigation must not reopen a dismissed parent');
  await page.evaluate(()=>{window.hold=false;finish();});
  await depth(0);assert.deepEqual(await view(),full);
  assert.deepEqual(await page.evaluate(()=>timeline.getGlobalMarks()),marks);
  assert.equal(await page.evaluate(()=>timeline.getPlayhead()),500000);
  assert.deepEqual(await page.evaluate(()=>calls.filter(k=>k!=='recipe-tracks'&&k!=='run/prepare')),[]);
}

async function layout(page,width,collapsed){
  await page.setViewportSize({width,height:width<450?740:900});
  await page.evaluate(value=>{timeline.setCollapsed(value,false);timeline.redraw();},collapsed);
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  const result=await page.evaluate(()=>{
    const box=id=>document.getElementById(id).getBoundingClientRect();
    const controls=['timeline-previous-view','timeline-full-chain'];
    const buttons=controls.map(id=>{
      const b=document.getElementById(id),r=b.getBoundingClientRect(),hit=document.elementFromPoint((r.left+r.right)/2,(r.top+r.bottom)/2);
      return {left:r.left,right:r.right,height:r.height,hit:b.contains(hit),fits:b.scrollWidth<=b.clientWidth+1};
    });
    const bar=box('timeline-scrollbar-horizontal');
    return {buttons,left:bar.left,width:bar.width,overflow:document.documentElement.scrollWidth>innerWidth+1};
  });
  const [a,b]=result.buttons;
  assert(!result.overflow&&a.right<=b.left&&b.right<=result.left&&result.buttons.every(btn=>btn.left>=0&&btn.right<=width&&btn.height>=20&&btn.hit&&btn.fits),
    JSON.stringify({width,collapsed,result}));
  if(collapsed)assert(result.width>=230,JSON.stringify({width,collapsed,result}));
}

(async()=>{
  const browser=await chromium.launch({executablePath,headless:true});
  try{
    for(const phone of [false,true]){
      const page=await browser.newPage({viewport:phone?{width:390,height:844}:{width:1400,height:950},hasTouch:phone});
      const errors=[];
      page.on('pageerror',e=>errors.push(e.message));
      await mount(page);
      if(phone)await page.evaluate(()=>{document.documentElement.dataset.theme='observatory';});
      for(const collapsed of [true,false]){
        console.log('Checking Timeline',{phone,collapsed});
        await check(page,collapsed);
      }
      for(const width of (phone?[320,360,380,390,440,445,600,601,768]:[1024,1400])){
        for(const collapsed of [true,false])await layout(page,width,collapsed);
      }
      assert.deepEqual(errors,[]);
      await page.close();
    }
    console.log('PASS Timeline previous view and full chain, drill-down, Table rows, delayed responses, markers and layout from 320 to 1400px.');
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
