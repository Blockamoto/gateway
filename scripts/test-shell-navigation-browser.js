'use strict';
// Production shell/router/workspace/styles and settings/peer views. Only API data
// is a local fixture; no runtime/profile is opened.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const http = require('node:http');
const root = path.resolve(__dirname, '..');
const outAt = process.argv.indexOf('--out');
const out = outAt < 0 ? null : path.resolve(process.argv[outAt + 1]);
if (out) fs.mkdirSync(out, {recursive:true});
const pw = (() => {try {return require('playwright');} catch {return require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const executablePath = [process.env.GATEWAY_TEST_BROWSER, pw.chromium.executablePath(), ...['ProgramFiles(x86)', 'ProgramFiles', 'LOCALAPPDATA'].flatMap(key => process.env[key] ? [path.join(process.env[key], 'Microsoft/Edge/Application/msedge.exe'), path.join(process.env[key], 'Google/Chrome/Application/chrome.exe')] : [])].find(file => file && fs.existsSync(file));
assert(executablePath, 'An installed Chromium browser is required; no browser is downloaded.');

async function main() {
  const requests = [], errors = [], unexpected = [], views = [], checks = [];
  let origin, updatesAvailable = true, lastBlockHeight=1;
  let releaseInitialStatus,holdInitialStatus=true;const initialStatusGate=new Promise(resolve=>releaseInitialStatus=resolve);
  const blockHash='a'.repeat(64),definitions=['headers','blocks','tx-locator','inscriptions'].map(id=>({id,name:id,buildable:id!=='headers',version:1,start_height:0,arbitrary_start:true,network:'bitcoin-mainnet',rules:[],dependencies:[]}));
  const indexState={definitions,instances:[],providers:[],live:[],jobs:[],job:{},timeline:{tip_height:2000,tip_hash:blockHash,tracks:[]},run:{schema:1,configured:false,prepared:{consumers:[]}}};
  const server = http.createServer(async (request, response) => {
    const target = new URL(request.url, origin || 'http://fixture');
    const send = (data, type='application/json', status=200) => {response.writeHead(status, {'Content-Type':type}); response.end(type==='application/json' ? JSON.stringify(data) : data);};
    requests.push({method:request.method, path:target.pathname});
    if (request.method !== 'GET' && target.pathname !== '/api/v1/navigate') {unexpected.push(request.method+' '+target.pathname); return send({error:'Read-only fixture'}, 'application/json', 405);}
    if(target.pathname==='/api/v1/navigate'){const body=await new Promise(resolve=>{let data='';request.on('data',chunk=>data+=chunk);request.on('end',()=>resolve(JSON.parse(data)));});lastBlockHeight=Number(body.address.split('.')[0]);return send({resource:{block:{height:lastBlockHeight,hash:blockHash,transaction_count:0,transactions:[]}}});}
    if (target.pathname === '/') return send(fs.readFileSync(path.join(root, 'ui/shell/index.html'), 'utf8').replace('__GATEWAY_BOOTSTRAP__', JSON.stringify({version:'0.8.0-fixture',address:target.searchParams.get('resolve')||'.gateway',release_availability:{}})), 'text/html');
    if (target.pathname === '/indexes') return send(fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8').replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}'), 'text/html');
    if (target.pathname.startsWith('/shell/')) {
      const file = path.resolve(root, 'ui', '.'+target.pathname);
      assert(file.startsWith(path.resolve(root, 'ui/shell')+path.sep));
      if (fs.existsSync(file)) return send(fs.readFileSync(file), target.pathname.endsWith('.js') ? 'application/javascript' : target.pathname.endsWith('.css') ? 'text/css' : target.pathname.endsWith('.html') ? 'text/html' : 'image/x-icon');
    }
    if(['/api/v1/index/status','/api/v1/index/progress'].includes(target.pathname)){if(holdInitialStatus)await initialStatusGate;return send(indexState);}
    if(target.pathname==='/api/v1/index/layout')return send({schema:1,order:{},revision:0});
    if(target.pathname==='/api/v1/index/layout/hierarchy')return send({revision:0,nodes:[]});
    if(target.pathname==='/api/v1/index/recipes/help-reference')return send({error:'Reference omitted in shell navigation fixture'},'application/json',503);
    if(target.pathname==='/api/v1/index/recipes')return send([]);
    if(target.pathname==='/api/v1/index/recipes/catalogue')return send({version:1,sources:[],functions:[],steps:[]});
    if(target.pathname==='/api/v1/index/block-map')return send({height:lastBlockHeight,hash:blockHash,total:0,transactions:[],indexing:[]});
    if(target.pathname==='/api/v1/index/query')return send({rows:[]});
    if(target.pathname==='/api/v1/bitmap/view')return send({state:'unavailable',note:'No retained Bitmap evidence in this fixture.'});
    if (target.pathname === '/api/v1/appearance') return send({theme:'light',default:'light'});
    if (target.pathname === '/api/v1/updates/status') return send({state:updatesAvailable?'available':'current',configured:true,current_version:'0.8.0',available_version:updatesAvailable?'0.8.0-navigation-fixture':'',platform:'windows-amd64'});
    if (target.pathname === '/api/v1/network') return send({enabled:false,connected:0,gateway_locked:true,headers_user_paused:true,headers:{header_state:'paused',header_height:1}});
    if (target.pathname === '/api/v1/setup') return send({show_automatically:false,settings:{},progress:{completed:true}});
    if (target.pathname === '/api/v1/settings') return send({settings:{core_disabled:true,core_mount_disabled:true,network_disabled:true,bitcoin_peers:[],privacy_mode:true,storage_cap_mb:256},core:{connected:false},core_store:{}});
    if (target.pathname === '/api/v1/browser/status') return send({browser:{native_active:false}});
    if (target.pathname === '/api/v1/system/status') return send({run_on_startup:false});
    if (target.pathname === '/api/v1/peers') return send({network:{connected:0},connections:[],listener:{enabled:false}});
    if (target.pathname === '/favicon.ico') {response.writeHead(204); return response.end();}
    unexpected.push(request.method+' '+target.pathname); return send({error:'Unexpected fixture request'}, 'application/json', 404);
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  origin = 'http://127.0.0.1:'+server.address().port;
  const browser = await pw.chromium.launch({headless:true,executablePath});
  const context = await browser.newContext({viewport:{width:1440,height:950},reducedMotion:'reduce',permissions:['clipboard-read','clipboard-write']});
  const page = await context.newPage();
  page.setDefaultTimeout(6000);
  page.on('pageerror', error => errors.push(error.message));
  await context.route('**/*', route => {assert.equal(new URL(route.request().url()).origin, origin, 'Fixture has no external requests'); return route.continue();});
  try {
    await page.goto(origin);
    const arriving=page.frameLocator('#indexes-module');await arriving.getByRole('tab',{name:'Recipe',exact:true}).click();await arriving.locator('#recipe-tool-tab-json').click();const arrivalDraft=JSON.parse(await arriving.getByLabel('Recipe JSON',{exact:true}).inputValue());arrivalDraft.name='Edited before initial status';const arrivalJSON=JSON.stringify(arrivalDraft,null,2);await arriving.getByLabel('Recipe JSON',{exact:true}).fill(arrivalJSON);holdInitialStatus=false;releaseInitialStatus();await arriving.locator('body').evaluate(()=>new Promise(resolve=>{const check=()=>workspaceReady?resolve():setTimeout(check,10);check();}));
    assert.equal(await arriving.getByRole('tab',{name:'Recipe',exact:true}).getAttribute('aria-selected'),'true','A delayed initial arrival cannot replace an explicit Recipe choice');assert.equal(await arriving.getByLabel('Recipe JSON',{exact:true}).inputValue(),arrivalJSON,'Initial status preserves edits made while loading');assert.equal(await arriving.locator('[data-recipe=raw]').evaluate(node=>node.ownerDocument.activeElement===node),true,'Initial arrival preserves draft keyboard focus');checks.push('A held initial status response cannot override a newer Recipe tab choice, exact edit or keyboard focus');await page.getByRole('link',{name:'Gateway home',exact:true}).click();
    await page.frameLocator('#indexes-module').getByRole('heading', {name:'Indexes',exact:true}).waitFor();
    assert.equal(await page.locator('.topbar [data-route="peers.gateway"],#settings-button,.topbar .top-nav').count(),1,'Only the contextual Manage connections action remains in the status popover');
    assert(await page.frameLocator('#indexes-module').locator('#workspace-indexes-panel').evaluate(panel=>Boolean(panel.querySelector('.workspace-index-progress').compareDocumentPosition(panel.querySelector('#explorer-feature-checklist'))&Node.DOCUMENT_POSITION_FOLLOWING)),'Index progress precedes the feature checklist');
    await page.locator('#updates-status').waitFor({state:'visible'});
    const styles = await page.locator('link[rel=stylesheet]').evaluateAll(nodes => nodes.map(node => new URL(node.href).pathname));
    assert(styles.indexOf('/shell/navigation.css') > styles.indexOf('/shell/theme.css'));
    assert.equal(await page.locator('#address-form button').count(), 0, 'Address bar has no visible Go/submit button');
    assert.equal(await page.getByRole('textbox', {name:'Gateway resource address'}).getAttribute('enterkeyhint'), 'go');
    assert.match(await page.locator('#address-help').innerText(), /press Enter/);
    checks.push('address has an accessible Enter instruction and mobile submit hint without a Go button');

    for (const width of [1440,901,900,430,320]) {
      await page.setViewportSize({width,height:950});
      const state = await page.evaluate(() => {
        const rect = selector => {const node=document.querySelector(selector),box=node.getBoundingClientRect();return {x:box.x,y:box.y,width:box.width,height:box.height,right:box.right,bottom:box.bottom,visible:!!node.getClientRects().length && getComputedStyle(node).visibility!=='hidden'};};
        return {width:innerWidth,scrollWidth:document.documentElement.scrollWidth,header:rect('.topbar'),home:rect('.brand'),back:rect('#back'),address:rect('#address-form'),status:rect('#runtime-status'),updates:rect('#updates-status'),copy:rect('#copy-address')};
      });
      assert(state.scrollWidth <= width, 'Header has no document overflow at '+width);
      for (const key of ['home','back','address','status','updates']) {
        const box = state[key]; assert(box.visible && box.width>0 && box.x>=0 && box.right<=width, key+' remains visible and inside '+width+'px');
      }
      if (width <= 900) {
        assert(Math.abs(state.address.y-state.home.y)<=1 && Math.abs(state.address.y-state.back.y)<=1, 'Address, Home and Back share the first row');
        assert(state.address.width>=150, 'Resource entry retains usable width at '+width);
        for (const key of ['updates','status']) {
          assert(state[key].y>=state.address.bottom, 'Secondary '+key+' stays below the address');
          assert(Math.abs(state[key].y-state.updates.y)<=1, 'Secondary controls fit one row even with an update alert');
        }
      } else {
        const keys=['home','back','address','copy','updates','status'];
        for (let i=1;i<keys.length;i++) assert(state[keys[i]].x>=state[keys[i-1]].right, 'Original desktop order preserved');
        const middle=state.address.y+state.address.height/2;
        for(const key of keys) assert(Math.abs(state[key].y+state[key].height/2-middle)<2, 'Desktop controls stay on one row');
      }
      views.push(state);
      if (out && [1440,430,320].includes(width)) await page.screenshot({path:path.join(out,'navigation-'+width+'.png'),fullPage:true});
    }
    checks.push('1440/901/900/430/320 widths retain navigation, update alert, no overlap or document overflow');

    for (const width of [1440,430,320]) {
      await page.setViewportSize({width,height:950});
      const workspace=page.frameLocator('#indexes-module');
      const before=requests.filter(item=>item.path==='/api/v1/navigate').length;
      const resource=width+'.bitcoin';
      await page.getByRole('textbox',{name:'Gateway resource address'}).fill(resource);
      await page.getByRole('textbox',{name:'Gateway resource address'}).press('Enter');
      await workspace.getByRole('heading',{name:'Block '+width.toLocaleString('en-GB'),exact:true}).waitFor();
      assert.equal(requests.filter(item=>item.path==='/api/v1/navigate').length,before+1,'Enter navigates exactly once at '+width);
      await workspace.getByRole('tab',{name:'Peers',exact:true}).click();
      await workspace.frameLocator('#workspace-peers-panel iframe').getByRole('heading',{name:'Bitcoin connections.',exact:true}).waitFor();
      await page.getByRole('button',{name:'Go back',exact:true}).click();
      await workspace.getByRole('heading',{name:'Block '+width.toLocaleString('en-GB'),exact:true}).waitFor();
      assert.equal(await page.locator('#address').inputValue(),resource,'Back returns to the previous workspace resource');
      await workspace.getByRole('tab',{name:'Settings',exact:true}).focus();
      await page.keyboard.press('Enter');
      await workspace.frameLocator('#workspace-settings-panel iframe').getByRole('button',{name:'Data providers',exact:true}).click();await workspace.frameLocator('#workspace-settings-panel iframe').locator('#settings-form').waitFor();
      await workspace.getByRole('tab',{name:'Indexes',exact:true}).click();
      await page.locator('#indexes-module').waitFor({state:'visible'});
      await page.getByRole('button',{name:'Show Gateway status',exact:true}).click();
      await page.locator('#global-status-popover').waitFor({state:'visible'});
      const popover=await page.locator('#global-status-popover').boundingBox();assert(popover.x>=0&&popover.x+popover.width<=width,'Status fits narrow header');
      await page.keyboard.press('Escape');await page.locator('#global-status-popover').waitFor({state:'hidden'});
      await page.locator('#updates-status').focus();await page.keyboard.press('Enter');
      await workspace.frameLocator('#workspace-settings-panel iframe').locator('#updates-settings').waitFor();
      assert.match(await page.locator('#updates-status').getAttribute('aria-label'),/0\.8\.0-navigation-fixture.*Open update settings/,'Full update action remains accessible when its visible text is truncated');
      await page.getByRole('link',{name:'Gateway home',exact:true}).click();
      await page.locator('#indexes-module').waitFor({state:'visible'});
    }
    checks.push('Enter resolves once, Back restores resource, and keyboard Settings/Updates plus Home/Indexes/Peers/Status remain functional at desktop/430/320');

    await page.setViewportSize({width:1440,height:950});
    const work=page.frameLocator('#indexes-module'),identity=await page.locator('#indexes-module').elementHandle();
    await work.getByRole('tab',{name:'Recipe',exact:true}).click();await work.locator('#recipe-tool-tab-json').click();
    const draft=JSON.parse(await work.getByLabel('Recipe JSON',{exact:true}).inputValue());draft.name='Preserved workspace draft';const exactDraft=JSON.stringify(draft,null,2);await work.getByLabel('Recipe JSON',{exact:true}).fill(exactDraft);await work.getByLabel('Recipe JSON',{exact:true}).press('Escape');
    await work.getByRole('tab',{name:'Settings',exact:true}).click();const settingsView=work.frameLocator('#workspace-settings-panel iframe');await settingsView.getByRole('button',{name:'Data providers',exact:true}).click();await settingsView.getByLabel('RPC port',{exact:true}).fill('12345');
    await settingsView.locator('body').evaluate(()=>{window.fixtureServiceRevision=null;window.addEventListener('message',event=>{if(event.source===parent&&event.data?.type==='gateway:workspace-service-state')window.fixtureServiceRevision=event.data.revision;});});
    await work.getByRole('tab',{name:'Peers',exact:true}).click();await work.frameLocator('#workspace-peers-panel iframe').getByRole('heading',{name:'Bitcoin connections.',exact:true}).waitFor();
    await settingsView.locator('body').evaluate(()=>parent.postMessage({type:'gateway:workspace-service-navigate',revision:window.fixtureServiceRevision,address:'99.bitcoin'},location.origin));
    await page.waitForTimeout(60);assert.equal(await page.locator('#address').inputValue(),'peers.gateway','An inactive service frame cannot navigate');
    await work.getByRole('tab',{name:'Settings',exact:true}).click();assert.equal(await settingsView.getByLabel('RPC port',{exact:true}).inputValue(),'12345','Switching workspace tabs preserves unsaved Settings input');
    await settingsView.locator('body').evaluate(()=>parent.postMessage({type:'gateway:workspace-service-navigate',revision:window.fixtureServiceRevision-1,address:'99.bitcoin'},location.origin));
    await page.waitForTimeout(60);assert.equal(await page.locator('#address').inputValue(),'settings.gateway','An old service activation cannot navigate');
    const serviceHeading=settingsView.getByRole('heading',{name:'Settle in.',exact:true});await serviceHeading.evaluate(node=>node.tabIndex=-1);await serviceHeading.focus();await page.keyboard.press('Backquote');
    await work.locator('#index-timeline[data-maximized-panel=inspector]').waitFor();await work.getByRole('button',{name:'Restore layout',exact:true}).click();
    await work.getByRole('tab',{name:'Recipe',exact:true}).click();assert.equal(await work.locator('[data-recipe=raw]').inputValue(),exactDraft,'Service tab excursions preserve the exact recipe draft');
    assert.equal(await page.locator('#indexes-module').evaluate((node,before)=>node===before,identity),true,'Navigation keeps the actual workspace iframe');
    await work.getByRole('tab',{name:'Resource',exact:true}).click();await work.getByRole('heading',{name:'Block 320',exact:true}).waitFor();assert.equal(await page.locator('#address').inputValue(),'320.bitcoin','Resource tab restores the last resource address');
    checks.push('Indexes progress/checklist order; exact recipe and unsaved settings survive tab changes; inactive/stale service messages are fenced; nested keyboard maximize/restore and Resource return retain workspace identity');
    await page.getByRole('link',{name:'Gateway home',exact:true}).click();
    await page.locator('#copy-address').click();
    assert.equal(await page.evaluate(()=>navigator.clipboard.readText()),'.gateway','Desktop copy address preserved');
    updatesAvailable=false;await page.reload();await page.locator('#indexes-module').waitFor();await page.locator('#updates-status').waitFor({state:'hidden'});
    await page.setViewportSize({width:320,height:950});
    assert(await page.locator('#runtime-status').isVisible(),'Status stays available without an update alert');
    assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    checks.push('Desktop copy and narrow navigation also work without an update alert');
    assert.deepEqual(errors,[]);assert.deepEqual(unexpected,[]);assert(requests.every(request=>request.method==='GET'||request.path==='/api/v1/navigate'));
    const result={result:'PASS',scope:'Production shell/app/workspace/navigation/styles with local read-only API fixtures; resource resolution is a read-only POST. No installed or preview profile, real network, block fetching, settings writes, theme changes or indexing.',checks,views,pageErrors:errors,unexpected,requests};
    if(out)fs.writeFileSync(path.join(out,'summary.json'),JSON.stringify(result,null,2)+'\n');
    console.log('Shell navigation browser PASS: '+checks.length+' groups; Enter, history, keyboard navigation, status and updates at desktop/430/320.');
  } catch(error) {
    if(out){await page.screenshot({path:path.join(out,'failure.png'),fullPage:true});fs.writeFileSync(path.join(out,'failure.json'),JSON.stringify({error:error.stack,errors,unexpected,requests,views},null,2)+'\n');}
    throw error;
  } finally {
    await browser.close();server.closeAllConnections();await new Promise(resolve=>server.close(resolve));
  }
}
main().catch(error=>{console.error(error.stack||error);process.exitCode=1;});
