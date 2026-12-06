'use strict';
// Render the shipped controls against the existing isolated parent-count fixture.
// No profile/provider/index store is contacted. Review is opened and cancelled;
// the fixture records every attempted execution action.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),http=require('node:http'),vm=require('node:vm');
const {rgb,contrast}=require('./browser-contrast');
const root=path.resolve(__dirname,'..'),arg=process.argv.indexOf('--out'),out=arg>=0?path.resolve(process.argv[arg+1]):null;
if(out)fs.mkdirSync(out,{recursive:true});
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const original=fs.readFileSync(path.join(__dirname,'test-timeline-review-browser.js'),'utf8').replaceAll('\r\n','\n'),fragment=original.slice(original.indexOf('const html = '),original.indexOf('\n\nasync function main()'));
const html=vm.runInNewContext(fragment+'\nhtml;')
 .replace("if(action==='run/control')",`if(action==='run/control'&&window.holdControl)await new Promise(resolve=>{window.finishControl=resolve;});
 if(action==='run/control')`)
 .replace("if(action==='run/start')",`if(action==='run/start'&&window.holdStart)await new Promise((_,reject)=>{window.rejectStart=()=>reject(Error('Fixture rejection'));});
 if(action==='run/start')`)
 .replace("if(action==='run/plan')",`if(action==='run/plan'&&window.holdPlan)await new Promise(resolve=>{window.releasePlan=resolve;});
 if(action==='run/plan')`)
 .replace("if(action==='run/prepare')",`if(action==='recipe-tracks')return {recipes:[{id:'fixture-field',title:'Saved fields',revision:'a'.repeat(64),runnable:true,kind:'facts',coverage:[]}]};
 if(action==='run/prepare')`)
 .replace('timeline.render(fixtureState);',`if(location.hash==='#armed')fixtureState.run.prepared={in:20,out:80,consumers:[{index:'fixture-field',recipe:true,armed:true,live:false}]};timeline.render(fixtureState);`);
const receipt={passed:false,fixture:true,starts:0,checks:[],requests:[],errors:[]};
(async()=>{
 const server=http.createServer((req,res)=>{if(new URL(req.url,'http://fixture').pathname==='/'){res.setHeader('Content-Type','text/html');res.end(html);return;}if(req.url==='/favicon.ico'){res.writeHead(204);res.end();return;}const pathname=new URL(req.url,'http://fixture').pathname,file=path.resolve(root,'ui','.'+pathname);if(!file.startsWith(path.join(root,'ui','shell')+path.sep)||!fs.existsSync(file)){res.writeHead(404);res.end();return;}res.setHeader('Content-Type',file.endsWith('.js')?'application/javascript':'text/css');res.end(fs.readFileSync(file));});
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));const origin='http://127.0.0.1:'+server.address().port;
 const browser=await pw.chromium.launch({headless:true,executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'}),page=await browser.newPage({viewport:{width:1440,height:1000},hasTouch:true,reducedMotion:'reduce'});page.setDefaultTimeout(12000);
 try{
  page.on('pageerror',e=>receipt.errors.push(e.message));await page.route('**/*',route=>{const request=route.request(),url=new URL(request.url());receipt.requests.push({method:request.method(),path:url.pathname});assert.equal(url.origin,origin);assert.equal(request.method(),'GET');return route.continue();});
  await page.goto(origin);const compact=page.locator('.timeline-compact-label'),scrubber=page.locator('#timeline-compact-scrubber'),pull=page.locator('#timeline-collapse'),thumb=page.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb');
  await compact.locator('#timeline-run-start').waitFor({state:'visible'});assert.equal(await compact.locator('button:visible').count(),9);
  await page.waitForFunction(()=>timeline.registryReady());
  await compact.locator('#timeline-run-start').click();
  await page.waitForFunction(()=>document.querySelector('#timeline-run-state').textContent.includes('Select at least one index'));
  assert.equal(await page.evaluate(()=>fixtureCalls.some(c=>c.action==='run/plan'||c.action==='run/start')),false);
  await page.goto(origin+'/?fixture=recipe#armed');
  await page.waitForFunction(()=>timeline.registryReady());
  await page.setViewportSize({width:320,height:640});
  console.log('320 px scrubber width',await scrubber.evaluate(n=>n.getBoundingClientRect().width));
  await page.setViewportSize({width:1440,height:1000});
  for(const selector of ['#timeline-mark-in','#timeline-mark-out','#timeline-range-handles','#timeline-clear-range','#timeline-fit','.timeline-help','#workspace-timeline-fullscreen','.timeline-global-markers'])assert.equal(await page.locator(selector).first().isVisible(),false,selector+' hidden in compact');
  const initial=await page.evaluate(()=>({marks:timeline.getGlobalMarks(),draft:timeline.getRunDraft()}));await scrubber.focus();await page.keyboard.press('i');await page.keyboard.press('o');assert.deepEqual(await page.evaluate(()=>({marks:timeline.getGlobalMarks(),draft:timeline.getRunDraft()})),initial,'Compact keyboard cannot edit hidden indexing marks');
  await page.evaluate(()=>timeline.focus(42,true));assert.equal(await page.locator('#timeline-breadcrumbs [aria-current=page]').innerText(),'Chain');assert.match(await page.locator('#timeline-breadcrumbs [data-selected=true]').innerText(),/^Block 42$/);
  const selectedCrumb=page.locator('#timeline-breadcrumbs [data-selected=true]');assert.match(await selectedCrumb.getAttribute('aria-label'),/^Selected Block 42/);assert.equal(await selectedCrumb.evaluate(n=>getComputedStyle(n).borderTopStyle),'dashed');assert.equal(await selectedCrumb.getAttribute('aria-current'),null,'Selection is separate from the current hierarchy level.');
  const themeStyle=await page.addStyleTag({url:'/shell/theme.css'});
  const chain=page.locator('#timeline-breadcrumbs [aria-current=page]');
  for(const width of [1440,320]){
   await page.setViewportSize({width,height:width===320?640:1000});
   for(const theme of ['light','dark','observatory']){
    await page.evaluate(value=>document.documentElement.dataset.theme=value,theme);
    await chain.focus();await page.keyboard.press('Tab');
    const check=await selectedCrumb.evaluate(node=>{
     const initial=document.activeElement===node;
     const observer=new MutationObserver(()=>{});
     observer.observe(node.parentElement,{childList:true,subtree:true,attributes:true});
     for(let i=0;i<4;i++)timeline.render(fixtureState);
     const changes=observer.takeRecords().length;
     observer.disconnect();
     const style=getComputedStyle(node);
     let background;
     for(let parent=node;parent;parent=parent.parentElement){
      const color=getComputedStyle(parent).backgroundColor;
      if(color.startsWith('rgb(')){background=color;break}
     }
     return {initial,changes,focused:document.activeElement===node,visible:node.matches(':focus-visible'),
      inset:parseFloat(style.outlineOffset),width:parseFloat(style.outlineWidth),ring:style.outlineColor,background};
    });
    const ratio=contrast(rgb(check.ring),rgb(check.background));
    console.log('Breadcrumb',width,theme,JSON.stringify(check),ratio.toFixed(2));
    assert(ratio>=3,'Focus ring contrast');
    assert(check.initial&&check.focused&&check.visible,'Tab focus must survive status refresh');
    assert.equal(check.changes,0);
    assert(check.width>=2&&check.inset<=-check.width,'Keep the focus ring inside the scroll area');
   }
  }
  await page.keyboard.press('Enter');
  assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:42,to:42,fit:false});
  await chain.click();
  await page.setViewportSize({width:1440,height:1000});
  await themeStyle.evaluate(n=>{n.remove();document.documentElement.dataset.theme='light'});
  receipt.checks.push('Breadcrumb focus and Enter survive repeated status refreshes across widths and themes.');
  await compact.locator('#timeline-run-start').click();await page.getByRole('dialog',{name:'Choose where indexing starts'}).waitFor();assert((await page.evaluate(()=>fixtureCalls.slice(-3))).some(c=>c.action==='run/plan'));await page.getByRole('dialog',{name:'Choose where indexing starts'}).getByRole('button',{name:'Cancel start',exact:true}).click();
  assert.equal(await page.evaluate(()=>fixtureCalls.filter(c=>c.action==='run/start').length),0);receipt.checks.push('Compact Play reuses planner/review and Cancel starts no run.');
  const play=compact.locator('#timeline-run-start'),review=page.locator('#timeline-start-review');
  for(const dismiss of ['Escape','Cancel','touch']){
    await play.click();
    await review.waitFor();
    await page.evaluate(()=>{window.holdPlan=true;window.releasePlan=null;});
    const choice=review.getByRole('button',{name:'Start at Block 20',exact:true});
    await choice.click();
    await page.waitForFunction(()=>!!window.releasePlan);
    assert(await choice.isDisabled());
    const cancel=review.getByRole('button',{name:'Cancel start',exact:true});
    if(dismiss==='Escape')await page.keyboard.press('Escape');
    else if(dismiss==='Cancel')await cancel.click();
    else await cancel.tap();
    assert.equal(await review.count(),0,'Pending plan must dismiss via '+dismiss);
    assert(await play.evaluate(n=>n===document.activeElement));
    await page.evaluate(async()=>{window.holdPlan=false;releasePlan();await new Promise(resolve=>setTimeout(resolve,0));});
    assert.equal(await page.evaluate(()=>fixtureCalls.filter(c=>c.action==='run/start').length),0);
  }
  receipt.checks.push('Escape, click and tap dismiss a delayed plan without dispatching a start.');
  // A submitted start cannot be withdrawn. A rejection should restore the choices.
  await play.click();
  await page.evaluate(()=>{window.holdStart=true;});
  const choice=review.getByRole('button',{name:'Start at Block 20',exact:true});
  await choice.click();
  await page.waitForFunction(()=>!!window.rejectStart);
  await page.keyboard.press('Escape');
  assert(await review.isVisible());
  assert(await review.getByRole('button',{name:'Cancel start'}).isDisabled());
  receipt.rejectedSubmissions=await page.evaluate(()=>fixtureCalls.filter(c=>c.action==='run/start').length);
  assert.equal(receipt.rejectedSubmissions,1);
  await page.evaluate(()=>rejectStart());
  await review.getByText(/Fixture rejection/).waitFor();
  assert(await choice.evaluate(n=>n===document.activeElement&&!n.disabled));
  await page.keyboard.press('Escape');
  await review.waitFor({state:'detached'});
  receipt.checks.push('One submitted fixture start stays locked until rejection, then restores keyboard focus.');
  await page.reload();
  await page.waitForFunction(()=>timeline.registryReady());
  await page.evaluate(()=>timeline.focus(42,true));
  await page.evaluate(()=>{history.pushState({address:'one.bitcoin'},'', '#resource-one');history.pushState({address:'two.bitcoin'},'', '#resource-two');});await compact.getByRole('button',{name:'Back',exact:true}).click();await page.waitForFunction(()=>location.hash==='#resource-one');await compact.getByRole('button',{name:'Forward',exact:true}).click();await page.waitForFunction(()=>location.hash==='#resource-two');
  await compact.getByRole('button',{name:'Next block',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),43);await compact.getByRole('button',{name:'Previous block',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),42);
  const ticks=await page.locator('.timeline-ruler-tick').evaluateAll(nodes=>[...new Set(nodes.map(n=>Number(n.dataset.height)))].sort((a,b)=>a-b));const next=ticks.find(n=>n>42);await compact.getByRole('button',{name:'Next ruler notch',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),next);
  await page.evaluate(()=>timeline.focus(42,true));await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:42,to:42,fit:false});await compact.getByRole('button',{name:'Return to parent',exact:true}).click();assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:999999,fit:true});assert.equal(await page.evaluate(()=>timeline.getPlayhead()),42);
  await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();await scrubber.focus();await page.keyboard.press('ArrowUp');assert.equal(await page.evaluate(()=>timeline.getView().fit),true,'Keyboard parent restores single-block chain zoom');
  await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();await compact.getByRole('button',{name:'Explore focused item',exact:true}).click();await page.waitForFunction(()=>timeline.getHierarchy().length===1);assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:19,fit:false});
  await scrubber.focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===2);
  await scrubber.focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===3);assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:4999999999,fit:false});
  const blockCrumb=page.locator('#timeline-breadcrumbs').getByRole('button',{name:'Return to Block 42'});
  await blockCrumb.focus();
  assert(await blockCrumb.evaluate(n=>{timeline.render(fixtureState);return n===document.activeElement}));
  for(const expected of [{kind:'output',last:4999999999},{kind:'transaction',last:2},{kind:'block',last:19}]){
   await scrubber.focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');assert.equal((await page.evaluate(()=>timeline.getView())).to,0);await thumb.dblclick();assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:expected.last,fit:false});assert.equal(await page.locator('#index-timeline').getAttribute('data-hierarchy'),expected.kind);
    await thumb.focus();await page.keyboard.press('Enter');assert.equal(await page.evaluate(()=>timeline.getView().to),expected.last);await compact.getByRole('button',{name:'Return to parent',exact:true}).click();await thumb.dblclick();
  }
  assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:0,to:999999,fit:true});assert.equal(await page.evaluate(()=>timeline.getPlayhead()),42);receipt.checks.push('Parent and handle fit preserve selection through chain/transaction/output/five-billion-sat scopes.');
  await page.evaluate(()=>timeline.zoomIntoFocus());await thumb.locator('.start').dblclick();assert.equal(await page.evaluate(()=>timeline.getView().fit),true,'Edge double-click fits chain too');
  const identity=await compact.locator('#timeline-run-start').evaluateHandle(n=>n);await pull.click();assert.equal(await pull.getAttribute('aria-expanded'),'true');assert(await page.locator('#timeline-mark-in').isVisible());assert(await page.locator('#timeline-fit').isVisible());assert(await page.locator('#workspace-timeline-fullscreen').isVisible());assert.equal(await page.locator('.timeline-transport-actions #timeline-run-start').evaluate((n,old)=>n===old,identity),true,'Same real Play button is retained in expanded view');
  const selection=await page.evaluate(()=>{
    const current=structuredClone(fixtureState);
    current.observation={mode:'progress',details_age_milliseconds:0};
    timeline.select('blocks');
    timeline.render(current);
    const stat=label=>[...document.querySelectorAll('#timeline-selection-meta .timeline-stat')].find(cell=>cell.firstChild.textContent===label).lastChild;
    const tip=stat('Local header tip'),before=tip.textContent;
    const selection=getSelection();
    selection.selectAllChildren(tip);
    for(let i=1;i<=4;i++){
      current.observation.details_age_milliseconds=i*1000;
      timeline.render(current);
    }
    const result={retained:tip===stat('Local header tip'),selected:selection.toString()===before&&before.length>0,age:stat('Coverage detail snapshot').textContent};
    selection.removeAllRanges();
    current.timeline.tip_height++;
    timeline.render(current);
    result.updated=stat('Local header tip').textContent!==before;
    timeline.render(fixtureState);
    return result;
  });
  console.log('Inspector selection',JSON.stringify(selection));
  assert.deepEqual(selection,{retained:true,selected:true,age:'4.0 seconds old',updated:true});
  await page.evaluate(()=>{
    window.resizeWrites=[];
    const set=Storage.prototype.setItem;
    Storage.prototype.setItem=function(key,value){
      if(['gateway.timeline.panel-ratio','gateway.workspace.viewport-ratios'].includes(key))resizeWrites.push(key);
      return set.call(this,key,value);
    };
    document.addEventListener('pointerdown',e=>{window.resizeID=e.pointerId},true);
  });
  for(const [id,key,arrow] of [['timeline-divider','gateway.timeline.panel-ratio','ArrowUp'],['workspace-viewport-divider','gateway.workspace.viewport-ratios','ArrowLeft']]){
    const divider=page.locator('#'+id);
    const writes=()=>page.evaluate(key=>resizeWrites.filter(k=>k===key).length,key);
    const position=async()=>Number(await divider.getAttribute('aria-valuenow'));
    await divider.press('Home');
    const start=await position(),baseline=await writes();
    async function move(){
      const box=await divider.boundingBox();assert(box,id+' should be visible');
      const x=box.x+box.width*(arrow==='ArrowUp'?.25:.5),y=box.y+box.height/2;
      assert(await divider.evaluate((node,{x,y})=>node.contains(document.elementFromPoint(x,y)),{x,y}),id+' hit area');
      await page.mouse.move(x,y);await page.mouse.down();
      await page.mouse.move(x-(arrow==='ArrowLeft'?60:0),y-(arrow==='ArrowUp'?60:0),{steps:8});
      assert(await position()>start,id+' should resize during drag');
    }
    await move();
    await divider.evaluate(n=>n.dispatchEvent(new PointerEvent('pointercancel',{bubbles:true,pointerId:resizeID})));
    await page.mouse.up();
    assert.equal(await writes(),baseline,id+' saved a cancelled drag');
    assert.equal(await position(),start);
    await move();await page.keyboard.press('Escape');await page.mouse.up();
    assert.equal(await position(),start);
    assert.equal(await writes(),baseline);
    await move();await page.mouse.up();
    assert(await position()>start);
    assert.equal(await writes(),baseline+1,'Only the completed gesture saves a preference');
    await divider.press('Control+'+arrow);
    assert.equal(await writes(),baseline+1,'Modified arrows should pass through');
    await divider.press('Shift+'+arrow);
    assert.equal(await writes(),baseline+2,'Shift still adjusts the divider by a large step');
  }
  receipt.checks.push('Both splitters preview without writes, restore cancelled drags and save once on release.');
  await page.getByRole('button',{name:'Add to timeline',exact:true}).click();
  await page.getByRole('dialog',{name:'Add to timeline'}).waitFor();
  await page.keyboard.press('Escape');
  await page.locator('#workspace-timeline-fullscreen').click();assert.equal(await page.locator('#index-timeline').getAttribute('data-maximized-panel'),'timeline');await pull.click();assert.equal(await page.locator('#index-timeline').getAttribute('data-maximized-panel'),null,'Collapsing a maximized timeline restores the workspace');assert.equal(await page.locator('#timeline-inspector').evaluate(n=>n.inert),false);await pull.click();
  await page.evaluate(()=>{fixtureState.run.run={id:'existing',state:'running',request:fixtureState.run.prepared,consumers:[]};timeline.render(fixtureState);});
  const pause=page.locator('#timeline-run-pause'),stop=page.locator('#timeline-run-stop'),resume=page.locator('#timeline-run-resume');
  assert(await pause.isVisible()&&await stop.isVisible());
  assert(await page.locator('#timeline-run-start').isDisabled());
  await pull.click();
  assert(await compact.locator('#timeline-run-pause').isVisible(),'Pause stays accessible during indexing');
  assert(await stop.isVisible());
  assert(await compact.locator('#timeline-run-start').isHidden());
  for(const size of [{width:1440,height:1000},{width:601,height:844},{width:390,height:844},{width:320,height:640}]){
    await page.setViewportSize(size);
    const layout=await page.evaluate(()=>{
      const b=document.querySelector('.timeline-compact-label').getBoundingClientRect();
      const s=document.querySelector('#timeline-compact-scrubber').getBoundingClientRect();
      const zoom=document.querySelector('#timeline-scrollbar-horizontal').getBoundingClientRect();
      const ruler=document.querySelector('#timeline-ruler').getBoundingClientRect();
      const buttons=[...document.querySelectorAll('.timeline-compact-label button')].map(n=>n.getBoundingClientRect()).filter(r=>r.width);
      return {overflow:document.documentElement.scrollWidth>innerWidth+1,buttons:buttons.length,
        fits:buttons.every(r=>r.left>=b.left-1&&r.right<=b.right+1&&r.width>=24),scrubberWidth:s.width,zoomWidth:zoom.width,rulerWidth:ruler.width};
    });
    console.log(size.width,layout);
    assert(!layout.overflow&&layout.fits&&layout.buttons===10,JSON.stringify({size,layout}));
    assert(layout.scrubberWidth>=230&&layout.zoomWidth>=230&&layout.rulerWidth>=230,JSON.stringify({size,layout}));
    if(out)await page.screenshot({path:path.join(out,'compact-'+size.width+'.png')});
  }
  assert.equal(await page.evaluate(()=>fixtureCalls.filter(c=>c.action==='run/control').length),0);
  await page.evaluate(()=>{window.holdControl=true;});
  await pause.tap();
  await page.waitForFunction(()=>!!window.finishControl);
  await scrubber.focus();
  await page.evaluate(()=>{window.holdControl=false;finishControl();});
  await resume.waitFor();
  assert(await scrubber.evaluate(n=>n===document.activeElement),'Delayed response must respect a new focus target');
  await resume.focus();await page.keyboard.press('Enter');await pause.waitFor();
  assert(await pause.evaluate(n=>n===document.activeElement),'Keyboard Resume should focus Pause');
  await stop.click();await compact.locator('#timeline-run-start').waitFor();
  assert(await play.evaluate(n=>n===document.activeElement),'Stop should return focus to Play');
  assert.deepEqual(await page.evaluate(()=>fixtureCalls.filter(c=>c.action==='run/control').map(c=>c.body.action)),['pause','resume','cancel']);
  receipt.checks.push('Delayed Pause respects moved focus. Keyboard Resume and pointer Stop focus their replacements.');
  const calls=await page.evaluate(()=>fixtureCalls);receipt.starts=calls.filter(c=>c.action==='run/start').length;assert.equal(receipt.starts,0);assert.deepEqual(await page.evaluate(()=>timeline.getGlobalMarks()),initial.marks);assert.deepEqual(receipt.errors,[]);receipt.checks.push('All navigation/fit/view switches preserve global marks; compact layout fits320px; zero new runs.');receipt.passed=true;console.log(JSON.stringify(receipt));
 }catch(error){receipt.failure=error.stack;receipt.state=await page.evaluate(()=>({hierarchy:timeline.getHierarchy(),view:timeline.getView(),active:document.activeElement.outerHTML,calls:fixtureCalls,draft:timeline.getRunDraft(),feedback:document.getElementById('timeline-run-state')?.textContent,dialogs:[...document.querySelectorAll('dialog')].map(d=>d.textContent)}));if(out)await page.screenshot({path:path.join(out,'failure.png')});console.error(JSON.stringify(receipt.state));throw error;}finally{await browser.close();await new Promise(resolve=>server.close(resolve));if(out)fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(receipt,null,2)+'\n');}
})().catch(error=>{console.error(error);process.exitCode=1;});
