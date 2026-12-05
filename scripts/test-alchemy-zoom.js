'use strict';
// Exercise native wheel, mouse and touch events against actual rendered glass.
// The anchor checks compare screen positions, not just the zoom readout.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function verify({page,stage,act,click,item,review,code}){
  const bench=page.locator('.al-scroll'),tree=page.locator('.al-tree');
  const art=act('browse:Block').locator('.ab-art');
  const settle=()=>page.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>done()))));
  const scale=async()=>Number(await tree.getAttribute('data-zoom'));
  const point=async(locator,x=.5,y=.5)=>{
    const b=await locator.boundingBox();
    assert(b&&b.width&&b.height,'Missing target '+locator);
    return {x:b.x+b.width*x,y:b.y+b.height*y};
  };
  function near(a,b,context){
    for(const k of ['x','y'])assert(Math.abs(a[k]-b[k])<3,context+' '+k+' moved from '+a[k]+' to '+b[k]);
  }
  async function wheel(at,dy,modifier,dx=0){
    await page.mouse.move(at.x,at.y);
    if(modifier)await page.keyboard.down(modifier);
    try{await page.mouse.wheel(dx,dy)}finally{if(modifier)await page.keyboard.up(modifier)}
    await settle();
  }
  async function switchTo(i){
    await stage(i);
    const leave=await point(bench,.22,.9);
    await page.mouse.move(leave.x,leave.y);
    await settle();
  }
  async function reset(){
    await click('zoom-reset');await settle();
    assert.equal(await scale(),1,'Reset returns to 100%');
  }
  const first=await art.boundingBox();
  const anchor=()=>point(art,.26,.68);
  const start=await anchor();
  await wheel(start,-120,'Control');
  assert(await scale()>1,'Ctrl-wheel up should magnify the bench');
  assert((await art.boundingBox()).width>first.width,'The block must visibly enlarge');
  near(start,await anchor(),'Wheel anchor');
  const zoomed=await scale();
  await wheel(start,80,'Control');
  assert(await scale()<zoomed,'Trackpad pinch (Ctrl-wheel) should reduce magnification');
  near(start,await anchor(),'Trackpad anchor');
  await reset();
  assert(Math.abs((await art.boundingBox()).width-first.width)<1);
  await click('zoom-in');assert(await scale()>1);
  await click('zoom-out');assert(await scale()<1.01);
  await reset();

  // Ordinary wheel motion is a pan. The two axes are also independent
  // for trackpads, including when the cursor is over a vessel.
  for(const [dx,dy,modifier] of [[0,44],[26,0],[0,38,'Shift'],[-36,-30]]){
    const initial=await point(art);
    await wheel(initial,dy,modifier,dx);
    assert.equal(await scale(),1,'Unmodified scrolling must not zoom');
    near({x:initial.x-(modifier?dy:dx),y:initial.y-(modifier?0:dy)},await point(art),'Wheel pan');
  }
  assert(await bench.evaluate(el=>getComputedStyle(el).scrollbarWidth==='none'||
    getComputedStyle(el,'::-webkit-scrollbar').display==='none'),'The bench should pan without visible scrollbars');
  await click('zoom-fit');await settle();

  // Empty bench space must be draggable without clicking through on release.
  const drag=await point(bench,.18,.60),before=await point(art);
  const dx=54,dy=-32;
  await page.mouse.move(drag.x,drag.y);await page.mouse.down();
  await page.mouse.move(drag.x+dx,drag.y+dy,{steps:6});await page.mouse.up();await settle();
  near({x:before.x+dx,y:before.y+dy},await point(art),'Mouse pan');
  assert(!await act('browse:Header').isVisible(),'A drag must not unpack the block');
  assert.equal(await scale(),1);
  await click('zoom-fit');await settle();
  near(before,await point(art),'Fit after panning');

  // Dispatch genuine touch events in a narrow viewport. A pinch should not
  // open the block, zoom the browser page or leave a captured pointer behind.
  await page.setViewportSize({width:390,height:830});await settle();
  const session=await page.context().newCDPSession(page);
  const center=await point(art,.48,.44),prior=await scale();
  const touch=(type,points=[])=>session.send('Input.dispatchTouchEvent',{type,touchPoints:points});
  const pair=d=>[-1,1].map((sign,id)=>({id:id+1,x:center.x+sign*d,y:center.y}));
  try{
    await touch('touchStart',pair(25));
    for(const d of [29,35,42])await touch('touchMove',pair(d));
    await touch('touchEnd');await settle();
    assert(await scale()>prior*1.2,'Spreading two fingertips should zoom the apparatus');
    near(center,await point(art,.48,.44),'Pinch midpoint');
    assert.equal(await page.evaluate(()=>visualViewport.scale),1);
    assert(!await act('browse:Header').isVisible());
    const pan=await point(bench,.1,.75),fixed=await point(art);
    await touch('touchStart',[{...pan,id:1}]);
    await touch('touchMove',[{x:pan.x+32,y:pan.y-42,id:1}]);
    await touch('touchEnd');await settle();
    near({x:fixed.x+32,y:fixed.y-42},await point(art),'Single-finger pan');
    assert(!await bench.evaluate(el=>el.classList.contains('al-grabbing')));
  }finally{await session.detach()}
  await reset();
  await page.setViewportSize({width:1230,height:820});
  const original=await page.evaluate(async()=>{await editor.open({recipeId:'split'});return saved.recipe});
  await settle();
  for(const i of [-1,0,1,2]){
    await switchTo(i);
    const prev=await scale();
    await wheel(await point(bench,.08,.72),-100,'Control');
    assert(await scale()>prev,'Wheel zoom on stage '+i);
    await reset();
    if(i!==-1){
      await wheel(await point(review),-100,'Control');
      assert.equal(await scale(),1,'Sidebar scrolling must stay independent of bench zoom');
    }
    if(i===1){
      await item('Amount').click();
      await wheel(await point(act('filter')),-100,'Control');
      assert.equal(await scale(),1,'Scrolling the action menu must not zoom');
      await click('filter');
      await page.locator('#al-value').fill('2500');
      await wheel(await point(page.locator('.al-controls'),.16,.2),120,'Control');
      assert.equal(await scale(),1,'Scrolling a form must not zoom');
      assert.equal(await page.locator('#al-value').inputValue(),'2500');
      await page.keyboard.press('Escape');
    }
  }
  assert.equal(await code(),original,'View changes must preserve every source, operation and collection');
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);
}
withEditor(verify).then(()=>console.log('PASS Alchemy cursor zoom, pinch, drag, reset, fit, four workspaces, controls and recipe integrity'))
  .catch(e=>{console.error(e);process.exitCode=1});
