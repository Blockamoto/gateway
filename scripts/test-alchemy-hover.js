'use strict';
// Verify the actual target at the pointer, even when the glassware unfolds.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function verify({page,tab}){
  const width=page.viewportSize().width;
  const header=page.locator('.al-apparatus');
  const bench=page.locator('.al-workspace');
  const threshold=width<500?55:100;
  const checkLayout=async previous=>{
    const h=await header.boundingBox(),b=await bench.boundingBox();
    assert(h.height>=34&&h.height<=50,'Header occupies '+h.height+'px at '+width);
    assert(h.x>=0&&h.x+h.width<=width+1,'Header extends beyond display');
    if(previous)for(const k of ['x','y','width','height']){
      assert(Math.abs(b[k]-previous[k])<=1,'Bench '+k+' moved from '+previous[k]+' to '+b[k]+' at '+width);
    }
    return b;
  };
  async function expanded(open){
    await page.waitForFunction(({open,threshold})=>{
      const all=[...document.querySelectorAll('.al-apparatus-art')];
      const minis=[...document.querySelectorAll('.al-apparatus-stage .al-apparatus-mini')];
      return minis.length===3&&minis.every(el=>{
        const rect=el.getBoundingClientRect(),style=getComputedStyle(el);
        return open?+style.opacity===0:+style.opacity===1&&style.visibility==='visible'&&rect.width>0&&rect.height>0;
      })&&all.length===3&&all.every(el=>{
        const h=el.getBoundingClientRect().height;
        return open?h>threshold:h<=44;
      });
    },{open,threshold});
  }
  const leave=async b=>{
    await page.mouse.move(b.x+b.width/2,b.y+b.height-24);
    await expanded(false);
    await checkLayout(b);
  };

  await page.evaluate(()=>editor.open({recipeId:'split'}));
  const base=await checkLayout();
  await leave(base);
  // Actual liquid in the two flasks and the middle collection vial. Map
  // native SVG positions through the current viewport instead of assuming
  // the glassware is centered on the workspace buttons.
  const point=async i=>tab(i).locator('.al-apparatus-art .al-apparatus-drawing').evaluate((svg,index)=>{
    const p=new DOMPoint(...[[161,123],[399,133],[600,136]][index]).matrixTransform(svg.getScreenCTM());
    return {x:p.x,y:p.y};
  },i);
  const moveTo=async({x,y})=>{
    await page.mouse.move(x,y,{steps:6});
    await expanded(true);
  };
  const strip=await header.boundingBox(),first=await tab(0).boundingBox();
  await moveTo({x:first.x+first.width/2,y:first.y+first.height/2});
  for(const i of [0,1,2]){
    const art=await point(i);
    assert(art.y>strip.y+strip.height,'Click should land below the fixed labels');
    await moveTo(art);
    await page.mouse.click(art.x,art.y);
    assert.equal(await tab(i).getAttribute('aria-pressed'),'true','Artwork failed to select stage '+i);
    await expanded(true);
    await checkLayout(base);
    const caption=await tab(i).locator('small').boundingBox();
    if(caption)await moveTo({x:caption.x+caption.width/2,y:caption.y+caption.height/2});
  }
  // Traverse the entire blank area below Overview, then leave the panel.
  await moveTo({x:strip.x+10,y:(await point(0)).y});
  assert.equal(await tab(2).getAttribute('aria-pressed'),'true','Empty space must not switch stages');
  await leave(base);
  let selected=2;
  for(const i of [0,1,2,-1]){
    const target=await tab(i).boundingBox();
    const x=target.x+target.width/2,y=target.y+target.height/2;
    await page.mouse.move(x,y);
    await expanded(true);
    await checkLayout(base);
    assert.equal(await tab(selected).getAttribute('aria-pressed'),'true','Hover must not select');
    await page.mouse.click(x,y);
    assert.equal(await tab(i).getAttribute('aria-pressed'),'true','Original click target moved');
    await expanded(true);
    await page.mouse.dblclick(x,y);
    assert.equal(await tab(i).getAttribute('aria-pressed'),'true','Double click changed the stage');
    await leave(base);
    selected=i;
  }
  // Pointer is still on the bench. The previous click focused Overview.
  await page.keyboard.press('Tab');
  assert(await tab(0).evaluate(el=>el===document.activeElement));
  await expanded(true);
  await page.keyboard.press('ArrowRight');
  assert(await tab(1).evaluate(el=>el===document.activeElement));
  await expanded(true);
  await checkLayout(base);
  await page.keyboard.press('End');
  await page.keyboard.press('Tab');
  await expanded(false);
  await checkLayout(base);
  // Exercise the touch pointer path without synthesizing a sticky mouse hover.
  await tab(0).dispatchEvent('pointerdown',{pointerType:'touch',isPrimary:true});
  await tab(0).evaluate(el=>el.click());
  await expanded(true);
  assert.equal(await tab(0).getAttribute('aria-pressed'),'true');
  await bench.dispatchEvent('pointerdown',{pointerType:'touch',isPrimary:true});
  await expanded(false);
  await checkLayout(base);
  console.log('PASS compact icons, artwork clicks, continuous hover, stationary clicks, keyboard, touch pointer and bench geometry at',width);
}

(async()=>{
  for(const width of [1230,390])await withEditor(verify,{width,height:820});
})().catch(e=>{console.error(e);process.exitCode=1});
