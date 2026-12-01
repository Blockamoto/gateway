'use strict';
// Graph-only authoring fixture. No runtime, profiles, network or backend writes.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const root=path.resolve(__dirname,'..'),at=process.argv.indexOf('--out'),out=at<0?path.join(root,'build/flow-builder-r18/graph-modes'):path.resolve(process.argv[at+1]);fs.mkdirSync(out,{recursive:true});
async function main(){
 const browser=await pw.chromium.launch({headless:true,executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'}),page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[],evidence=[];
 page.on('pageerror',e=>errors.push(e.message));await page.route('**/*',route=>route.abort());
 try{
  await page.setContent('<!doctype html><html><head><meta charset="utf-8"></head><body><section class="recipe-editor"><div class="recipe-commandbar"><button>File</button><button>Recipes</button><button>JSON</button><button>Help</button><button>Validate</button><button>Save draft</button></div><div data-recipe="flow"></div></section></body></html>');
  for(const name of ['style.css','recipe-editor.css','recipe-flow-editor.css','theme.css'])await page.addStyleTag({path:path.join(root,'ui/shell',name)});
  await page.addStyleTag({content:'html,body{height:100%;margin:0}body{padding:8px;box-sizing:border-box}.recipe-editor{height:100%;position:relative;overflow:hidden;padding:0}'});
  for(const name of ['recipe-flow-editor.js','recipe-flow-program.js','recipe-flow-starters.js','recipe-ord-flow.js','recipe-ord-properties-flow.js','recipe-flow-program-editor.js'])await page.addScriptTag({path:path.join(root,'ui/shell',name)});
  await page.evaluate(()=>{
   const host=document.querySelector('.recipe-editor'),bar=host.querySelector('.recipe-commandbar');new ResizeObserver(()=>host.style.setProperty('--recipe-toolbar-bottom',bar.getBoundingClientRect().bottom-host.getBoundingClientRect().top+'px')).observe(bar);
   window.graphChanges=0;window.editor=GatewayRecipeFlowEditor.mount(host.querySelector('[data-recipe=flow]'),{onChange(d){if(d){window.model=d;graphChanges++;}},onNew(d){window.model=d;editor.load(d);}});
   window.model=GatewayRecipeFlowEditor.starter();editor.load(model);
  });
  const flow=page.locator('[data-recipe=flow]'),program=flow.locator('.flow-program'),simple=flow.locator('.flow-simple');
  await program.waitFor({state:'visible'});assert.equal(await flow.getAttribute('data-flow-mode'),'program');assert.equal(await flow.getByLabel('New flow type').inputValue(),'program');
  assert.match(await flow.locator('.flow-mode-label').innerText(),/Event program/);assert(await program.getByText('Declarations and event loop',{exact:true}).isVisible());
  const initial=await page.evaluate(()=>JSON.stringify(model));assert.equal(await page.evaluate(()=>model.source),'bitcoin.events');assert.equal(await page.evaluate(()=>model.flow.version),2);
  const groups=await flow.getByLabel('New flow type').locator('optgroup').evaluateAll(nodes=>nodes.map(n=>n.label));assert.deepEqual(groups,['Event programs','Simple projections','Event program examples']);
  const measure=()=>page.evaluate(()=>{const host=document.querySelector('.recipe-editor'),visible=n=>n.getClientRects().length>0,canvas=[...host.querySelectorAll('.flow-canvas')].find(visible),rect=n=>{const r=n.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height};};return {host:rect(host),canvas:rect(canvas),mode:host.querySelector('[data-recipe=flow]').dataset.flowMode,overflow:document.documentElement.scrollWidth>innerWidth,toolbar:rect(host.querySelector('.flow-main-toolbar')),workbar:rect([...host.querySelectorAll('.flow-workbar')].find(visible))};});
  const sameCanvas=async(before)=>assert.deepEqual((await measure()).canvas,before,'tools must not resize the graph surface');
  for(const width of [1440,390,320]){
   await page.setViewportSize({width,height:width===1440?1000:844});await page.waitForTimeout(70);
   const before=await measure();assert.deepEqual(before.canvas,before.host,'canvas fills the whole recipe panel');assert.equal(before.overflow,false);assert(before.workbar.y>=before.toolbar.y+before.toolbar.height+4,'graph toolbars must not overlap');
   const node=await page.evaluate(()=>model.flow.nodes.find(n=>n.kind==='table').id);await program.getByLabel('Find flow node').selectOption(node);
   assert(await program.locator('[data-flow-node="'+node+'"].selected').isVisible());assert.equal(await program.locator('[data-flow-node="'+node+'"] .flow-node-head').getAttribute('aria-pressed'),'true');await sameCanvas(before.canvas);
   await program.getByRole('button',{name:'Close node details',exact:true}).click();assert.equal(await program.locator('.flow-node-settings').isVisible(),false);await sameCanvas(before.canvas);
   await program.locator('.flow-details > summary').click();assert(await program.getByLabel('Add primitive',{exact:true}).isVisible());await sameCanvas(before.canvas);await program.locator('.flow-details > summary').click();
   await program.getByRole('button',{name:'Program',exact:true}).click();await flow.getByRole('button',{name:'Fit',exact:true}).click();
   const snapshot=await measure();evidence.push({width,...snapshot});await page.screenshot({path:path.join(out,'event-program-'+width+'.png')});
  }
  assert.equal(await page.evaluate(()=>JSON.stringify(model)),initial,'view/selection/tools never change the executable draft');assert.equal(await page.evaluate(()=>graphChanges),0);
  await page.setViewportSize({width:1440,height:1000});
  const loop=await page.evaluate(()=>model.flow.nodes.find(n=>n.op==='for_events').id);await program.locator('[data-flow-node="'+loop+'"] button').filter({hasText:'Open body'}).click();assert.match(await program.locator('.flow-workbar').innerText(),/body/);await program.getByRole('button',{name:'Program',exact:true}).click();
  await flow.getByLabel('New flow type').selectOption('both');await flow.getByRole('button',{name:'New flow',exact:true}).click();await simple.waitFor({state:'visible'});
  assert.equal(await flow.getAttribute('data-flow-mode'),'projection');assert.match(await flow.locator('.flow-mode-label').innerText(),/fields & tables/);assert.equal(await page.evaluate(()=>model.flow.version),1);
  assert.match(await simple.locator('.flow-status').textContent(),/Select a node/);
  const projection=await page.evaluate(()=>JSON.stringify(model)),before=(await measure()).canvas;
  await simple.getByLabel('Find flow node').selectOption('fields');assert(await simple.locator('[data-flow-node=fields].selected').isVisible());assert(await simple.locator('.flow-wire.selected').count()>0);await sameCanvas(before);
  await simple.getByRole('button',{name:'Close node details',exact:true}).click();await flow.getByRole('button',{name:'Fit',exact:true}).click();await simple.locator('[data-flow-node=source] .flow-node-kind').click();assert(await simple.locator('[data-flow-node=source].selected').isVisible());
  assert.equal(await page.evaluate(()=>JSON.stringify(model)),projection);await page.screenshot({path:path.join(out,'simple-projection.png')});
  await simple.getByRole('button',{name:'Close node details',exact:true}).click();await simple.locator('.flow-details > summary').click();assert(await simple.getByLabel('Add flow node',{exact:true}).isVisible());await simple.locator('.flow-details > summary').click();
  await flow.getByLabel('New flow type').selectOption('program');await flow.getByRole('button',{name:'New flow',exact:true}).click();await program.waitFor({state:'visible'});assert(await program.getByText('Declarations and event loop',{exact:true}).isVisible());
  await program.getByLabel('Find flow node').selectOption('');assert(await program.locator('[data-flow-node]').count()>=3,'empty finder restores the program overview');assert.deepEqual(errors,[]);
  fs.writeFileSync(path.join(out,'result.json'),JSON.stringify({passed:true,source:'isolated graph component',checks:['default event program','explicit grouped flow types','full-panel canvas','overlay controls and inspector','finder and selection in both modes','view actions preserve definition','program body navigation','projection tools retained'],screens:evidence,pageErrors:errors},null,2));console.log(JSON.stringify({passed:true,evidence:out}));
 }catch(error){await page.screenshot({path:path.join(out,'failure.png')}).catch(()=>{});throw error;}finally{await browser.close();}
}
main().catch(error=>{console.error(error);process.exitCode=1;});
