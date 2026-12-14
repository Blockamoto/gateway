'use strict';
// Run on an onboarded, disposable loopback sample. No persistent index writes.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const url=new URL(process.argv[2]);
assert.equal(url.hostname,'127.0.0.1');
assert.equal(url.protocol,'http:');
async function check(browser,touch){
  const c=await browser.newContext({viewport:{width:touch?390:1360,height:840},hasTouch:touch,isMobile:touch,reducedMotion:'reduce'});
  try{
    const page=await c.newPage(),errors=[];
    page.on('pageerror',e=>errors.push(e.message));
    page.setDefaultTimeout(8000);
    await page.goto(url.origin+'/?resolve=table.gateway');
    const f=page.frameLocator('#indexes-module'),el=s=>f.locator(s);
    const hit=async s=>touch?el(s).tap():el(s).click();
    await el('#tf-field-menu').waitFor();
    const menu=el('.table-source-bar button');
    assert.deepEqual(await menu.allTextContents(),['Functions','Fields','Recipes','Index']);
    if(await el('#workspace-explorer-open').isVisible())await hit('#workspace-explorer-open');
    await el('#workspace-viewport').waitFor();
    const cases=touch?[[320,680],[390,840],[768,1024],[820,820],[844,390],[390,840]]:[[1360,840],[1024,768],[390,840],[1360,840]];
    for(const [width,height] of cases){
      await page.setViewportSize({width,height});
      await el('#workspace-sidebar-tabs').evaluate(async n=>{
        await n.ownerDocument.fonts.ready;
        await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      });
      const box=s=>el(s).boundingBox();
      const [tabs,time,visual,table]=await Promise.all(['#workspace-sidebar-tabs','.timeline-editor','#workspace-viewport','#workspace-table-panel'].map(box));
      const dock=touch||width<=700;
      assert.equal(await el('#workspace-sidebar-tabs').getAttribute('aria-orientation'),dock?'horizontal':'vertical');
      if(dock)assert(tabs.y>=time.y+time.height-1&&tabs.y+tabs.height<=height+1,'navigation below timeline');
      else assert(tabs.x+tabs.width<=table.x+1,'desktop sidebar');
      if(width<height*.85)assert(visual.y+visual.height<=table.y+1&&table.width>width*.9,'portrait Explorer');
      else assert(visual.x>=table.x+table.width-1,'wide Explorer');
      await hit('#tf-field-menu');
      await el('.sheet-field-chooser').waitFor();
      await hit('#tf-new');
      await el('.sheet-field-chooser').waitFor({state:'hidden'});
      console.log('PASS',touch?'touch':'mouse',width,height);
    }
    await hit('#timeline-collapse');
    await el('.timeline-track-area').waitFor();
    await hit('#timeline-collapse');
    await el('#timeline-compact-scrubber').waitFor();
    await hit('#timeline-explorer-tab');
    await hit('#timeline-index-tab');
    await el('#tf-field-menu').waitFor();
    assert.deepEqual(errors,[]);
  }finally{await c.close()}
}
(async()=>{
  const browser=await chromium.launch({headless:true,executablePath:process.env.GATEWAY_TEST_BROWSER||undefined});
  try{await check(browser,true);await check(browser,false)}finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
