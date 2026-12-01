'use strict';
// Read-only browser review of a selected compiled preview. Tutorial validation
// uses the compiler API; this harness never saves recipes or executes indexes.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto');
const args={};for(let i=2;i<process.argv.length;i+=2)args[process.argv[i].replace(/^--/,'')]=process.argv[i+1];
assert(args.profile&&args.out,'--profile and --out are required');
const root=path.resolve(__dirname,'..'),out=path.resolve(args.out);fs.mkdirSync(out,{recursive:true});
const runtime=JSON.parse(fs.readFileSync(path.resolve(args.profile,'runtime.json'),'utf8').replace(/^\uFEFF/,'')),origin=new URL(runtime.url).origin;
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const executablePath=[process.env.GATEWAY_TEST_BROWSER,'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'].find(p=>p&&fs.existsSync(p));
const reveal=require('./recipe-browser-disclosure'),hash=x=>crypto.createHash('sha256').update(x).digest('hex');
const result={passed:false,compiled:true,read_only:true,checks:[],requests:[],blocked:[],errors:[],screens:[],tutorials:[]};
let browser,page,referenceFault=false;
async function main(){
  browser=await pw.chromium.launch({headless:true,executablePath});
  const context=await browser.newContext({viewport:{width:1600,height:1000},reducedMotion:'reduce',serviceWorkers:'block',acceptDownloads:true,extraHTTPHeaders:{'X-Gateway-Token':runtime.token}});
  const api=async route=>{const response=await context.request.get(origin+route);assert(response.ok(),route);return response.json();};
  const observe=async()=>({run:await api('/api/v1/index/run'),network:await api('/api/v1/network'),recipes:await api('/api/v1/index/recipes')});
  const reads=new Set(['/','/indexes','/favicon.ico','/api/v1/index/status','/api/v1/index/progress','/api/v1/index/run','/api/v1/index/recipes','/api/v1/index/recipes/catalogue','/api/v1/index/recipes/ai-context','/api/v1/index/recipes/help-reference','/api/v1/index/layout','/api/v1/index/layout/hierarchy','/api/v1/status','/api/v1/network','/api/v1/peers','/api/v1/setup','/api/v1/settings','/api/v1/appearance','/api/v1/updates/status']);
  await context.route('**/*',async route=>{
    const request=route.request(),url=new URL(request.url()),entry={method:request.method(),path:url.pathname};result.requests.push(entry);
    if(url.origin!==origin||request.method()!=='GET'||!(reads.has(url.pathname)||url.pathname.startsWith('/shell/'))){result.blocked.push(entry);return route.abort();}
    if(referenceFault&&url.pathname==='/api/v1/index/recipes/help-reference')return route.fulfill({status:503,contentType:'application/json',body:JSON.stringify({error:'Reference temporarily unavailable for browser fault test'})});
    return route.continue();
  });
  try{
    result.before=await observe();const reference=await api('/api/v1/index/recipes/help-reference'),catalogue=await api('/api/v1/index/recipes/catalogue');
    assert.equal(reference.version,1);assert.equal(reference.standard_version,1);assert.match(reference.reference_sha256,/^[a-f0-9]{64}$/);assert.deepEqual(reference.catalogue,catalogue);result.coverage=reference.coverage;result.reference_sha256=reference.reference_sha256;
    for(const tutorial of reference.tutorials){
      for(const field of ['prerequisites','steps','expected','limitations'])assert(tutorial[field]?.length>0,tutorial.id+' '+field);
      const text=JSON.stringify(tutorial.recipe),response=await context.request.post(origin+'/api/v1/index/recipes/validate',{data:{recipe_json:text}});assert(response.ok(),tutorial.id+': '+await response.text());
      const compiled=await response.json();assert.equal(compiled.validated,true);assert.equal(compiled.recipe_json,text);assert.equal(compiled.semantic_hash,tutorial.semantic_hash);result.tutorials.push({id:tutorial.id,semantic_hash:compiled.semantic_hash,validated:true});
    }
    assert(reference.tutorials.some(t=>t.id==='tutorial-inscriptions'));assert(reference.tutorials.some(t=>t.id==='tutorial-sats'));
    result.checks.push('Every tutorial validates through the actual compiler with matching semantic hash; catalogue is the live catalogue and prerequisites/results/limits are explicit.');
    result.assets={};for(const name of ['recipe-help.html','recipe-help.js','recipe-help.css','recipe-help-host.js','recipe-help-content.js']){const response=await context.request.get(origin+'/shell/'+name);assert(response.ok());const bytes=await response.body();assert.equal(hash(bytes),hash(fs.readFileSync(path.join(root,'ui/shell',name))));result.assets[name]=hash(bytes);}
    page=await context.newPage();page.setDefaultTimeout(25000);page.on('pageerror',error=>result.errors.push(error.message));
    await page.goto(origin+'/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});const frame=page.frameLocator('#indexes-module');await frame.locator('#timeline-recipe-tab').click();
    const editor=frame.locator('#recipe-editor'),raw=frame.locator('[data-recipe=raw]'),timeline=frame.locator('#index-timeline');
    await raw.waitFor({state:'attached'});const original=await raw.inputValue(),dirty=original.replace(/"name"\s*:\s*"[^"]*"/,'"name": "Unsaved help review café"');assert.notEqual(dirty,original);
    await reveal(raw);await raw.fill(dirty);
    await editor.evaluate(node=>{node.helpReviewIdentity={};window.helpReviewOriginal=node;window.helpReviewIdentity=node.helpReviewIdentity;});
    const beforeLayout=await timeline.evaluate(n=>({ratio:localStorage.getItem('gateway.timeline.panel-ratio'),panes:localStorage.getItem('gateway.workspace.viewport-ratios'),width:document.getElementById('recipe-editor').getBoundingClientRect().width,maximized:n.gatewayPanelLayout.state()}));
    const assertDraft=async()=>{assert.equal(await raw.inputValue(),dirty);assert(await editor.evaluate(n=>n===window.helpReviewOriginal&&n.helpReviewIdentity===window.helpReviewIdentity),'Canvas editor document identity retained');};
    const help=frame.frameLocator('#recipe-help-frame'),tools=frame.locator('#recipe-tools'),expand=frame.locator('#recipe-tools-expand');
    const open=async()=>{if(await expand.isVisible())await expand.click();await frame.locator('#recipe-tool-tab-help').click();await frame.locator('#recipe-help-frame').waitFor({state:'visible'});};
    const close=async()=>{await frame.locator('#recipe-tools-close').click();await expand.waitFor({state:'visible'});};
    const shot=async name=>{await page.screenshot({path:path.join(out,name+'.png'),fullPage:true});result.screens.push(name+'.png');};
    await open();await help.locator('#help-load-status').filter({hasText:'Current compiler reference'}).waitFor();
    assert.equal(await frame.locator('#recipe-help-frame').evaluate(n=>n.closest('#workspace-viewport')!==null),true);
    const bounds=await editor.boundingBox(),helpBounds=await frame.locator('#recipe-help-frame').boundingBox();assert(bounds&&helpBounds&&helpBounds.x>=bounds.x+bounds.width-1,'Help occupies the real right content viewport alongside editor');
    await help.locator('#help-article[data-help-entry="nav:home"]').waitFor();await help.locator('#help-article a[data-help-id="start-here"]').first().click();await help.locator('#help-article[data-help-entry="start-here"]').waitFor();assert((await help.locator('#help-article').innerText()).length>500);await assertDraft();await shot('help-and-recipe-1600');
    assert(await frame.locator('#recipe-tools-close').evaluate(n=>{const b=n.getBoundingClientRect();return b.top>=0&&b.bottom<=innerHeight;}),'Help navigation remains visible when opening an article');
    result.checks.push('Help opens as a separate document in the normal right viewport, with the unsaved editor mounted and visible alongside it.');
    result.reference_entries=await help.locator('body').evaluate((_,ref)=>{
      const entries=GatewayRecipeHelp.buildEntries(GatewayRecipeHelpContent,ref);
      return {total:entries.length,articles:entries.filter(e=>e.kind==='article').length,functions:[...new Set(entries.filter(e=>e.kind==='function').map(e=>e.title))].length,sources:entries.filter(e=>e.kind==='source').length,fields:entries.filter(e=>e.kind==='field').length,properties:entries.filter(e=>e.kind==='property').length,undocumented:entries.filter(e=>e.summary.includes('not documented')).map(e=>({id:e.id,title:e.title}))};
    },reference);
    assert.equal(result.reference_entries.sources,reference.coverage.sources);assert.equal(result.reference_entries.functions,reference.coverage.unique_functions);
    assert.equal(result.reference_entries.fields,reference.coverage.source_and_contract_field_bindings);
    await help.locator('#help-search').fill('content_type');await help.locator('#help-results .help-result').first().click();assert.match(await help.locator('#help-article').innerText(),/content_type/);await assertDraft();
    await help.locator('#help-search').fill('metadata');assert(await help.locator('#help-results .help-result').count()>0);await help.locator('#help-results .help-result').first().click();assert.match(await help.locator('#help-article').innerText(),/metadata/i);
    await help.locator('#help-search').fill('uint');assert(await help.locator('#help-results .help-result').count()>0);await help.locator('#help-clear').click();
    result.checks.push('Search reaches actual source fields, metadata and typed variables; reference entry counts cover every source/function/field binding.');
    await help.locator('#help-search').fill(reference.tutorials.find(t=>t.id==='tutorial-bitcoin').title);await help.locator('.help-result[data-help-id="example:tutorial-bitcoin"]').click();
    const downloaded=page.waitForEvent('download');await help.getByRole('button',{name:'Download recipe JSON',exact:true}).click();const download=await downloaded;await download.saveAs(path.join(out,download.suggestedFilename()));const downloadedJSON=JSON.parse(fs.readFileSync(await download.path(),'utf8'));assert.deepEqual(downloadedJSON,reference.tutorials.find(t=>t.id==='tutorial-bitcoin').recipe);await assertDraft();await shot('tested-tutorial-1600');
    result.checks.push('Tutorial JSON downloads contain the exact tested example and do not replace, save or execute the current draft.');
    await frame.locator('body').evaluate(()=>window.postMessage({type:'gateway:recipe-help-close'},location.origin));assert(await tools.isVisible(),'Messages from outside the Help reader cannot close it.');
    await help.locator('#help-search').focus();await page.keyboard.press('Escape');await frame.locator('.flow-canvas:focus').waitFor();await assertDraft();await close();
    assert(await expand.evaluate(n=>n===document.activeElement),'Close returns focus to the expand control.');
    const closedWidth=(await editor.boundingBox()).width;assert(closedWidth>beforeLayout.width+50,'Collapsing tools gives space back to the canvas.');
    await open();await assertDraft();const afterLayout=await timeline.evaluate(n=>({ratio:localStorage.getItem('gateway.timeline.panel-ratio'),panes:localStorage.getItem('gateway.workspace.viewport-ratios'),width:document.getElementById('recipe-editor').getBoundingClientRect().width,maximized:n.gatewayPanelLayout.state()}));assert.deepEqual(afterLayout,beforeLayout);
    result.checks.push('Escape focuses the canvas. Closing and reopening tools restores the split and the exact draft.');
    await frame.locator('#recipe-tools-maximise').click();await frame.getByRole('button',{name:/Restore tools/i}).waitFor();assert((await frame.locator('#recipe-help-frame').boundingBox()).width>helpBounds.width+50);
    await frame.locator('#recipe-tools-maximise').click();await frame.getByRole('button',{name:/Maximise tools/i}).waitFor();assert.equal((await frame.locator('#recipe-help-frame').boundingBox()).width,helpBounds.width);await close();await assertDraft();
    result.checks.push('Maximise gives the guide the workspace width and Restore returns the original split.');
    for(const width of [800,390,320]){
      await page.setViewportSize({width,height:1000});await open();await help.locator('#help-article').waitFor({state:'visible'});
      assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));assert(await frame.locator('html').evaluate(n=>n.scrollWidth<=n.ownerDocument.defaultView.innerWidth+1));assert(await help.locator('html').evaluate(n=>n.scrollWidth<=n.ownerDocument.defaultView.innerWidth+1));
      await close();assert(await editor.isVisible());await assertDraft();await expand.click();assert(await frame.locator('#recipe-help-frame').isVisible());await shot('help-'+width);await close();await assertDraft();
    }
    result.checks.push('At 800, 390 and 320 pixels, Close and Expand switch between the tools and graph while preserving unsaved JSON.');
    referenceFault=true;const fallback=await context.newPage();fallback.on('pageerror',error=>result.errors.push(error.message));await fallback.goto(origin+'/shell/recipe-help.html');await fallback.locator('#help-load-status[data-error=true]').waitFor();assert((await fallback.locator('#help-article').innerText()).length>500);assert.match(await fallback.locator('#help-load-status').innerText(),/unavailable/);assert.equal(await fallback.getByRole('button',{name:'Download recipe JSON',exact:true}).count(),0);await fallback.close();referenceFault=false;
    result.checks.push('Unavailable current reference is labelled honestly while static beginner guidance remains readable.');
    result.after=await observe();assert.deepEqual(result.after.run,result.before.run);assert.deepEqual(result.after.recipes,result.before.recipes);assert.deepEqual(result.after.network.block_download,result.before.network.block_download);assert.equal(result.after.network.headers_user_paused,true);assert.deepEqual(result.blocked,[]);assert.deepEqual(result.errors,[]);result.passed=true;
    console.log(JSON.stringify({passed:true,checks:result.checks.length,entries:result.reference_entries.total,evidence:out}));
  }catch(error){result.error=error.stack;await page?.screenshot({path:path.join(out,'failure.png'),fullPage:true}).catch(()=>{});throw error;}
  finally{await browser.close();fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2)+'\n');}
}
main().catch(error=>{console.error(error);process.exitCode=1;});
