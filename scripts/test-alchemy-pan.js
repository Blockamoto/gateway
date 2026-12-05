'use strict';
// A real overflowing vessel tree in a disposable Edge context. No Gateway
// process, profile, recipe writes, or network connections are required.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({viewport:{width:800,height:710},reducedMotion:'reduce'});
    page.setDefaultTimeout(4000);
    const errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    const shell=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',route=>route.fulfill({contentType:'text/html',body:
      '<!doctype html><html data-theme="observatory"><body><main id="workspace-alchemy-panel" style="height:94vh"></main></body></html>'}));
    await page.goto('http://localhost/');
    await page.addStyleTag({path:path.join(shell,'alchemy.css')});
    for(const file of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy']){
      await page.addScriptTag({path:path.join(shell,file+'.js')});
    }
    const fields=['nonce','transaction_count','txid','wtxid','coinbase','prev_txid','sequence',
      'witness_count','witness_index','script_pubkey','height','subsidy_sats','value_sats'];
    const recipe=['blocks','ingredient witness_item','hash256','measure bytes','sum by input',
      'sum by tx','sum by block','collect witness_bytes',
      ...fields.flatMap(key=>['ingredient '+key,'collect '+key])].join('\n');
    await page.evaluate(async recipe=>{
      const editor=GatewayAlchemy.mount({root:document.querySelector('main'),list:async()=>[]});
      editor.setVisible(true);
      await editor.open({recipe,title:'Panning fixture'});
    },recipe);
    const bench=page.locator('.al-scroll'),outlet=page.locator('.al-outlet');
    const act=action=>page.locator('[data-al-action="'+action+'"]');
    await outlet.waitFor();
    const flow=page.locator('.al-tube-fill');
    await flow.first().waitFor({state:'attached'});
    const connections=await flow.evaluateAll(paths=>paths.map(p=>{
      const n=p.getTotalLength(),at=d=>p.getPointAtLength(d);
      return at(2).y<at(0).y&&at(n-2).y<at(n).y;
    }));
    assert(connections.length>10&&connections.every(Boolean),'Tubes should rise and enter from above');
    await page.locator('.al-tree').evaluate(tree=>tree.classList.add('al-pulse'));
    assert.equal(await flow.first().evaluate(el=>el.getAnimations().length),0);
    await page.emulateMedia({reducedMotion:'no-preference'});
    await flow.first().evaluate(el=>{
      const animation=el.getAnimations()[0];
      animation.pause();
      animation.currentTime=animation.effect.getTiming().delay+150;
      const before=getComputedStyle(el).strokeDashoffset;
      animation.currentTime+=250;
      if(before===getComputedStyle(el).strokeDashoffset)throw Error('Liquid did not advance');
    });
    await page.emulateMedia({reducedMotion:'reduce'});
    await page.locator('.al-tree').evaluate(tree=>tree.classList.remove('al-pulse'));
    const measure=()=>bench.evaluate(el=>({maxX:el.scrollWidth-el.clientWidth,maxY:el.scrollHeight-el.clientHeight}));
    // Pick empty space using actual hit-testing so font and scrollbar sizes
    // cannot move the starting point onto an interactive flask or its menu.
    const empty=async()=>{const point=await bench.evaluate(el=>{
      const rect=el.getBoundingClientRect();
      for(let y=90;y<el.clientHeight-90;y+=7)for(let x=90;x<el.clientWidth-90;x+=7){
        const px=Math.round(rect.left+x),py=Math.round(rect.top+y);
        const hit=document.elementFromPoint(px,py);
        if(el.contains(hit)&&hit.matches('.al-scroll,.al-tree,.al-fork,.al-branch'))return {x:px,y:py};
      }
    });assert(point,'fixture has no empty drag area');return point};
    const cursor=({x,y})=>page.evaluate(({x,y})=>getComputedStyle(document.elementFromPoint(x,y)).cursor,{x,y});
    // The first drag can add space around the tree. Track the flask on screen
    // instead of assuming scroll offsets remain in the original coordinates.
    const flask=page.locator('.al-vessel[data-field="value_sats"]');
    async function drag(dx,dy){
      const start=await empty(),before=await measure();
      assert(before.maxX>160&&before.maxY>160,'fixture must overflow in both axes: '+JSON.stringify(before));
      const origin=await flask.boundingBox();
      await page.mouse.move(start.x,start.y);
      assert.equal(await cursor(start),'grab','blank canvas advertises panning');
      await page.mouse.down();
      const end={x:start.x+dx,y:start.y+dy};
      await page.mouse.move(end.x,end.y,{steps:8});
      assert.equal(await bench.evaluate(el=>getComputedStyle(el).cursor),'grabbing');
      await page.mouse.up();
      const after=await flask.boundingBox();
      assert(Math.abs(after.x-origin.x-dx)<3,'horizontal pan did not follow drag: '+JSON.stringify({origin,after,dx}));
      assert(Math.abs(after.y-origin.y-dy)<3,'vertical pan did not follow drag: '+JSON.stringify({origin,after,dy}));
      assert.equal(await cursor(await empty()),'grab','release restores the resting cursor');
    }
    await drag(74,64);
    await drag(-74,-64);
    assert(await outlet.isVisible(),'drag dismissed the flask menu');
    await act('calculate').click();
    await act('op:sum').waitFor();
    await drag(74,64);
    await drag(-74,-64);
    assert(await act('op:sum').isVisible(),'drag dismissed the process bubble');
    const blank=await empty();
    await page.mouse.click(blank.x,blank.y);
    assert.equal(await act('op:sum').count(),0,'a plain click should still dismiss the bubble');
    await flask.click();
    await act('calculate').click();await act('op:sum').click();await page.locator('#al-level').waitFor();
    await act('code').click();
    assert.equal(await page.locator('.al-result pre').innerText(),recipe,'panning or dismissing changed the recipe');
    assert.deepEqual(errors,[]);
    console.log('PASS Alchemy horizontal + vertical pan, cursors, menu and bubble retention, blank click dismissal and controls');
  }finally{await browser.close()}
}
main().catch(error=>{console.error(error);process.exitCode=1});
