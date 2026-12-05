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
      return all.length===3&&all.every(el=>{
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
  let selected=-1;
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
  console.log('PASS compact bar, hover, stationary clicks, keyboard, touch pointer and bench geometry at',width);
}

(async()=>{
  for(const width of [1230,390])await withEditor(verify,{width,height:820});
})().catch(e=>{console.error(e);process.exitCode=1});
