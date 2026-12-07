'use strict';
// Exercise the compiled shell and real address resolver on a disposable local
// preview with Genesis available. Skip setup in the page only, never in the profile.
const assert=require('node:assert/strict');
const path=require('node:path'),os=require('node:os');
const {chromium}=(()=>{try{return require('playwright')}catch{return require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'))}})();
async function main(){
  const base=new URL(process.argv[2]);
  assert(base.protocol==='http:'&&['127.0.0.1','localhost','[::1]'].includes(base.hostname),'Pass a local preview URL');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const errors=[],bitmapRequests=[];
    const page=await browser.newPage({viewport:{width:1280,height:850},reducedMotion:'reduce'});
    page.setDefaultTimeout(45000);
    page.on('pageerror',error=>errors.push(error.message));
    await page.route('**/*',async route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.origin!==base.origin)return route.abort();
      if(/^\/api\/v1\/bitmap(?:\/|$)/.test(url.pathname))bitmapRequests.push(url.pathname);
      if(req.method()!=='GET'&&url.pathname!=='/api/v1/navigate')return route.abort();
      if(req.isNavigationRequest()&&url.pathname==='/'){
        const response=await route.fetch();
        const body=(await response.text()).replace('"setup_first":true','"setup_first":false');
        return route.fulfill({response,body});
      }
      return route.continue();
    });
    const frame=page.frameLocator('#indexes-module'),address=page.locator('#address');
    const panel=frame.locator('#timeline-explorer-panel');
    async function visit(query,direct=false,expected=query){
      const result=page.waitForResponse(response=>{
        const req=response.request();
        return new URL(response.url()).pathname==='/api/v1/navigate'&&req.method()==='POST'&&req.postDataJSON().address.toLowerCase()===expected.toLowerCase();
      });
      if(direct)await page.goto(new URL('/?resolve='+encodeURIComponent(query),base).href,{waitUntil:'domcontentloaded'});
      else{await address.fill(query);await address.press('Enter')}
      const response=await result;
      return {status:response.status(),...await response.json()};
    }
    const genesis=async(direct=false)=>{
      const r=await visit(direct?'0.bitcoin':'0',direct,'0.bitcoin');
      assert.equal(r.status,200);assert.equal(r.resource.block.height,0);
      await frame.locator('#timeline-explorer-panel[data-state="ready"][data-resource="block"]').waitFor({state:'attached'});
    };
    await genesis(true);
    const point=await visit('0.0.0.0.bitcoin');
    assert.equal(point.status,200);assert.equal(point.resource.focus_kind,'satpoint');
    assert.equal(point.resource.focus_offset,0);
    // Numbered sats remain subject to this build's existing feature/coverage gates.
    const sat=await visit('0.sat');
    if(sat.status!==200)assert.match(sat.error,/sat[- ]state|sat index|sat range|sat number/i);
    else assert.equal(sat.resource.kind,'sat');
    for(const [query,direct] of [['0.bitmap',false],['1.0.bitmap',true],['bitmap.gateway',false],['0.BITMAP',true]]){
      const r=await visit(query,direct);
      assert.equal(r.status,400,query);assert(!r.resource,query);assert(r.error,query);
      assert.match(r.error,/^unrecognised query|^unregistered Gateway address/i,query+' must follow the ordinary unsupported-address path');
      await panel.getByRole('alert').filter({hasText:r.error}).waitFor({state:'attached'});
      assert.equal(await frame.getByRole('tab',{name:/^Bitmap/}).count(),0);
      await genesis();
    }
    await address.fill('alchemy.gateway');await address.press('Enter');
    await frame.locator('#workspace-alchemy-panel #al-title').waitFor();
    const names=await frame.locator('#workspace-alchemy-panel').evaluate(()=>GatewayAlchemy.templates().map(t=>t.title));
    assert(names.includes('Bitmap districts')&&names.includes('Bitmap parcel candidates')&&!names.includes('Bitmap parcel claims')&&!names.includes('Bitmap district chain'));
    assert.deepEqual(bitmapRequests,[]);assert.deepEqual(errors,[]);
    console.log('PASS typed and direct Bitmap rejection, Bitcoin block and satpoint navigation, preserved sat route and Bitmap recipes');
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
