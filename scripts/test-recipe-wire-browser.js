'use strict';
// Actual Recipe editor assets; optional compiled runtime mode saves only QA
// definitions in an explicitly selected isolated profile, never starts indexing.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto');
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const replaceDraft=require('./recipe-browser-replacement'),reveal=require('./recipe-browser-disclosure');
const args={};for(let i=2;i<process.argv.length;i+=2)args[process.argv[i].replace(/^--/,'')]=process.argv[i+1];
const root=path.resolve(__dirname,'..'),out=path.resolve(args.out||'build/recipe-help-r22/wire-browser');fs.mkdirSync(out,{recursive:true});
const runtime=args.profile?JSON.parse(fs.readFileSync(path.resolve(args.profile,'runtime.json'),'utf8').replace(/^\uFEFF/,'')):null;
const origin=runtime&&new URL(runtime.url).origin,digest=value=>crypto.createHash('sha256').update(value).digest('hex');
const assets=['style.css','recipe-editor.css','recipe-flow-editor.css','theme.css','recipe-ordered-editor.js','recipe-flow-editor.js','recipe-flow-program.js','recipe-flow-starters.js','recipe-ord-flow.js','recipe-ord-properties-flow.js','recipe-flow-program-editor.js','recipe-document.js','recipe-editor.js'];
const executablePath=[process.env.GATEWAY_TEST_BROWSER,'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe','C:/Program Files/Google/Chrome/Application/chrome.exe'].find(p=>p&&fs.existsSync(p));
const result={passed:false,compiled:!!runtime,checks:[],requests:[],blocked:[],errors:[],screens:[],saved:[],assets:Object.fromEntries(assets.map(n=>[n,digest(fs.readFileSync(path.join(root,'ui/shell',n)))]))};
const semantic=d=>{const copy=structuredClone(d);delete copy.flow;return copy;};
const topology=g=>{const copy=structuredClone(g);for(const n of copy.nodes){delete n.x;delete n.y;}return copy;};
async function main(){
 const browser=await pw.chromium.launch({headless:true,executablePath}),context=await browser.newContext({viewport:{width:1440,height:1000},hasTouch:true,reducedMotion:'reduce',serviceWorkers:'block',...(runtime?{extraHTTPHeaders:{'X-Gateway-Token':runtime.token}}:{})}),page=await context.newPage();page.setDefaultTimeout(15000);page.on('pageerror',e=>result.errors.push(e.stack||e.message));
 const api=async route=>{const r=await context.request.get(origin+route);assert(r.ok(),route);return r.json();};
 const observe=async()=>({run:await api('/api/v1/index/run'),network:await api('/api/v1/network')});
 const settle=async()=>page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
 try{
  if(runtime){
   result.before=await observe();
   for(const name of assets){const r=await context.request.get(origin+'/shell/'+name);assert(r.ok(),name);assert.equal(digest(await r.body()),result.assets[name],'compiled asset parity: '+name);}
   const reads=new Set(['/','/indexes','/favicon.ico','/api/v1/index/status','/api/v1/index/progress','/api/v1/index/run','/api/v1/index/recipes','/api/v1/index/recipes/catalogue','/api/v1/index/recipes/help-reference','/api/v1/index/layout','/api/v1/index/layout/hierarchy','/api/v1/status','/api/v1/network','/api/v1/peers','/api/v1/setup','/api/v1/settings','/api/v1/appearance','/api/v1/updates/status']);
   await context.route('**/*',route=>{const r=route.request(),u=new URL(r.url()),entry={method:r.method(),path:u.pathname};result.requests.push(entry);const allowed=u.origin===origin&&(r.method()==='GET'&&(reads.has(u.pathname)||u.pathname.startsWith('/shell/'))||r.method()==='POST'&&['/api/v1/index/recipes','/api/v1/index/recipes/validate'].includes(u.pathname));if(!allowed){result.blocked.push(entry);return route.abort();}return route.continue();});
   await page.goto(origin+'/indexes');await page.locator('#timeline-recipe-tab').click();
  }else{
   await page.route('**/*',route=>route.abort());await page.exposeFunction('fixtureDigest',digest);
   const html=fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8'),start=html.indexOf('<section class="panel index-section recipe-editor"'),end=html.indexOf('</section>',start)+10;assert(start>=0);
   await page.setContent('<!doctype html><html><head><meta charset="utf-8"></head><body>'+html.slice(start,end)+'</body></html>');
   for(const name of assets.filter(n=>n.endsWith('.css')))await page.addStyleTag({path:path.join(root,'ui/shell',name)});
   await page.addStyleTag({content:'html,body{height:100%;margin:0}body{padding:8px;box-sizing:border-box}#recipe-editor{height:100%}'});
   for(const name of assets.filter(n=>n.endsWith('.js')))await page.addScriptTag({path:path.join(root,'ui/shell',name)});
   await page.evaluate(()=>{const host=document.querySelector('#recipe-editor');host.hidden=false;window.fixture={saved:{},calls:[]};GatewayRecipeEditor.mount(host,{request:async(action,body)=>{
    fixture.calls.push({action,write:!!body});if(action==='/catalogue')return {version:1,sources:[],functions:[],steps:[]};
    if(action===''&&!body)return Object.values(fixture.saved).map(({recipe,revision,semantic_hash,validated})=>({recipe:{id:recipe.id,name:recipe.name,source:recipe.source},revision,semantic_hash,validated,runnable:true}));
    if(action.startsWith('?id='))return fixture.saved[decodeURIComponent(action.slice(4))];
    if(['','/validate'].includes(action)&&body){const recipe=GatewayRecipeDocument.read(body.recipe_json),sem=JSON.parse(JSON.stringify(recipe));delete sem.flow;const hash=await fixtureDigest(body.recipe_json),record={recipe,recipe_json:body.recipe_json,json_sha256:hash,revision:hash,semantic_hash:await fixtureDigest(JSON.stringify(sem)),validated:true,runnable:true};if(action==='')fixture.saved[recipe.id]=record;return record;}
    throw Error('Unexpected fixture request '+action);
   }});});
  }
  const editor=page.locator('#recipe-editor'),controls=runtime?page.locator('#index-timeline'):editor,raw=controls.locator('[data-recipe=raw]');
  const read=()=>raw.evaluate(n=>GatewayRecipeDocument.read(n.value));
  const shot=async name=>{await page.screenshot({path:path.join(out,name+'.png'),fullPage:true});result.screens.push(name+'.png');};
  const button=label=>controls.getByRole('button',{name:label,exact:true}).filter({visible:true});
  const selectNode=async id=>{const picker=controls.locator('.flow-workbar:not([hidden])').getByLabel('Find flow node');await reveal(picker);await picker.selectOption(id);await page.keyboard.press('Escape');};
  const programView=async()=>{const control=controls.getByRole('button',{name:'Program',exact:true,includeHidden:true});await reveal(control);await control.click();await page.keyboard.press('Escape');};
  const newFlow=async kind=>{await reveal(controls.getByLabel('New flow type'));await controls.getByLabel('New flow type').selectOption(kind);await replaceDraft(page,()=>button('New flow').click());await page.keyboard.press('Escape');await settle();};
  const save=async id=>{await reveal(controls.locator('[data-recipe=save]'));await controls.getByRole('button',{name:'Save draft',exact:true}).click();await page.waitForFunction(()=>document.querySelector('[data-recipe=status]').textContent.includes('Draft saved'));return runtime?api('/api/v1/index/recipes?id='+id):page.evaluate(id=>fixture.saved[id],id);};
  const reload=async id=>{const library=controls.locator('[data-recipe=library]');await reveal(controls.getByLabel('Saved recipe drafts'));await controls.getByLabel('Saved recipe drafts').selectOption(id);await controls.getByRole('button',{name:'Load selected draft',exact:true}).click();await page.waitForFunction(()=>document.querySelector('[data-recipe=status]').textContent.includes('Saved draft loaded'));await page.keyboard.press('Escape');await settle();};
  const wireCheck=async mode=>{const measured=await mode.evaluate(root=>[...root.querySelectorAll('svg.flow-wires:not(.flow-wire-focus) > path')].map(p=>{const m=p.getScreenCTM(),start=p.getPointAtLength(0).matrixTransform(m),end=p.getPointAtLength(p.getTotalLength()).matrixTransform(m);let from,to;if(p.dataset.fromPort&&root.classList.contains('flow-program')){const a=p.dataset.fromPort.indexOf('.'),b=p.dataset.toPort.indexOf('.');from=root.querySelector('[data-flow-node="'+p.dataset.fromPort.slice(0,a)+'"] [data-program-port="out:'+p.dataset.fromPort.slice(a+1)+'"]');to=root.querySelector('[data-flow-node="'+p.dataset.toPort.slice(0,b)+'"] [data-program-port="in:'+p.dataset.toPort.slice(b+1)+'"]');}else{const edge=[p.dataset.fromPort.slice(0,-7),p.dataset.toPort.slice(0,-6)];from=root.querySelector('[data-flow-node="'+edge[0]+'"] [data-flow-port=output]');to=root.querySelector('[data-flow-node="'+edge[1]+'"] [data-flow-port=input]');}if(!from||!to)return {missing:true};const a=from.getBoundingClientRect(),b=to.getBoundingClientRect();return {from:p.dataset.fromPort||from.closest('[data-flow-node]').dataset.flowNode,to:p.dataset.toPort||to.closest('[data-flow-node]').dataset.flowNode,startError:Math.hypot(start.x-a.right,start.y-(a.top+a.height/2)),endError:Math.hypot(end.x-b.left,end.y-(b.top+b.height/2)),display:getComputedStyle(p).display};}));assert(measured.length>0,'visible connected wires');for(const m of measured){assert(!m.missing);assert(m.startError<2&&m.endError<2,JSON.stringify(m));assert.notEqual(m.display,'none');}return measured;};
  const visibleRoutes=async mode=>{const collisions=await mode.evaluate(root=>{const cards=[...root.querySelectorAll('[data-flow-node]')].map(n=>({id:n.dataset.flowNode,r:n.getBoundingClientRect()})),canvas=root.querySelector('.flow-canvas').getBoundingClientRect(),bar=root.closest('.recipe-editor').querySelector('.recipe-commandbar').getBoundingClientRect(),failures=[];for(const p of root.querySelectorAll('svg.flow-wires:not(.flow-wire-focus)>path')){const from=p.dataset.fromPort.split('.')[0],to=p.dataset.toPort.split('.')[0],m=p.getScreenCTM(),length=p.getTotalLength();for(let distance=0;distance<=length;distance+=Math.max(1,length/500)){const pt=p.getPointAtLength(distance).matrixTransform(m);for(const c of cards)if(c.id!==from&&c.id!==to&&pt.x>c.r.left+2&&pt.x<c.r.right-2&&pt.y>c.r.top+2&&pt.y<c.r.bottom-2){failures.push({from,to,obscuredBy:c.id,point:{x:pt.x,y:pt.y}});break;}if(pt.x<canvas.left-2||pt.x>canvas.right+2||pt.y<Math.max(canvas.top,bar.bottom)-2||pt.y>canvas.bottom+2){failures.push({from,to,clipped:true,point:{x:pt.x,y:pt.y},canvas:{x:canvas.x,y:canvas.y,right:canvas.right,bottom:canvas.bottom},barBottom:bar.bottom});break;}}}return failures;});assert.deepEqual(collisions,[],'default graph paths remain visible between their actual endpoints');};
  if(runtime){
    await settle();
    const initial=await editor.locator('.flow-program').evaluate(root=>[...root.querySelectorAll('[data-flow-node]')].map(n=>({title:n.querySelector('.flow-node-head').textContent,x:parseFloat(n.style.left),width:n.offsetWidth})));
    const table=initial.find(n=>n.title==='outputs'),loop=initial.find(n=>n.title==='for_events');
    assert(table&&loop&&initial.some(n=>n.title==='bitcoin.events'),'first Recipe entry displays the requested starter');
    assert(loop.x-table.x-table.width>=44,'first hidden-to-visible mount measures real card widths before spacing');
    result.first_entry_geometry=initial;await shot('first-entry-event-help');
  }
  await newFlow('program');
  await reveal(controls.getByLabel('New flow type'));await settle();
  const eventMode=editor.locator('.flow-program'),eventBefore=await raw.inputValue();
  await button('Fit').click();await settle();
  const eventGeometry=await eventMode.evaluate(root=>{
    const cards=[...root.querySelectorAll('[data-flow-node]')].map(n=>({id:n.dataset.flowNode,title:n.querySelector('.flow-node-head').textContent,x:parseFloat(n.style.left),width:n.offsetWidth}));
    const paths=[...root.querySelectorAll('svg.flow-wires:not(.flow-wire-focus)>path.flow-wire')];
    let distance=Infinity;
    for(let i=0;i<paths[0].getTotalLength();i+=3){const a=paths[0].getPointAtLength(i);for(let j=0;j<paths[1].getTotalLength();j+=3){const b=paths[1].getPointAtLength(j);distance=Math.min(distance,Math.hypot(a.x-b.x,a.y-b.y));}}
    return {cards,minimum_wire_distance:distance,connections:paths.map(p=>p.dataset.connection)};
  });
  const eventTable=eventGeometry.cards.find(n=>n.title==='outputs'),eventLoop=eventGeometry.cards.find(n=>n.title==='for_events');
  assert(eventGeometry.cards.some(n=>n.title==='bitcoin.events')&&eventTable&&eventLoop,'actual requested Source/Table/Step starter');
  assert(eventLoop.x-eventTable.x-eventTable.width>=44,'table and loop have a clear approach corridor');
  assert(eventGeometry.minimum_wire_distance>=16,'solid entry and dashed declaration remain individually spaced');
  await wireCheck(eventMode);
  for(const key of eventGeometry.connections){
    const hit=await eventMode.evaluate((root,key)=>{const p=[...root.querySelectorAll('svg.flow-wires:not(.flow-wire-focus)>path.flow-wire')].find(p=>p.dataset.connection===key),m=p.getScreenCTM(),length=p.getTotalLength();for(let d=4;d<length-4;d+=3){const point=p.getPointAtLength(d).matrixTransform(m),target=document.elementFromPoint(point.x,point.y);if(target===p||target?.classList.contains('flow-wire-hit')&&target.dataset.connection===key)return {x:point.x,y:point.y};}return null;},key);
    assert(hit,'event starter route is individually pointer selectable');await page.mouse.click(hit.x,hit.y);await settle();
    assert.equal(await eventMode.locator('svg.flow-wires:not(.flow-wire-focus)>path[aria-pressed=true]').getAttribute('data-connection'),key);
    assert.equal(await raw.inputValue(),eventBefore,'starter wire selection preserves exact draft');
    await eventMode.getByRole('button',{name:'Close connection details',exact:true}).click();await settle();
  }
  await shot('events-table-loop-separated');result.event_geometry=eventGeometry;
  result.checks.push('Actual Event program starter through Flow tools: Source/outputs/for_events, 44 px corridor, >=16 px route separation, aligned pins, each route pointer selectable without editing.');
  for(const modeName of ['simple','program']){
    const document=await page.evaluate(modeName=>{
      if(modeName==='simple'){const d=GatewayRecipeFlowEditor.starter('transaction'),g=d.flow;g.nodes.push({id:'fields-two',kind:'project',fields:['ref','txid'],x:320,y:400},{id:'retain-two',kind:'retain',table:'second',key:'ref',enabled:true,x:620,y:400});g.edges.push({from:'source',to:'fields-two'},{from:'fields-two',to:'retain-two'});return GatewayRecipeDocument.write(GatewayRecipeFlowEditor.compile(d,g));}
      const d={format:'gateway-recipe',version:1,id:'wire-selection-program',name:'Shared literal example',source:'bitcoin.transaction',origin:0,history:'sparse',tables:[{name:'rows',key:'ref'}],steps:[{op:'write',table:'rows',row:{ref:{field:['ref']},one:{literal:1},two:{literal:1}}}]};d.flow=GatewayRecipeFlowProgram.shareInputs(GatewayRecipeFlowProgram.fromDefinition(d));return GatewayRecipeDocument.write(GatewayRecipeFlowProgram.compile(d,d.flow));
    },modeName);
    const input=controls.locator('[data-recipe=import]');await reveal(input);await replaceDraft(page,()=>input.setInputFiles({name:'wire-fixture.json',mimeType:'application/json',buffer:Buffer.from(document)}));await page.keyboard.press('Escape');await settle();
    const mode=editor.locator('.flow-'+modeName),picker=controls.locator('.flow-workbar:not([hidden])').getByLabel('Find connection', {exact:true}),wirePaths=mode.locator('svg.flow-wires:not(.flow-wire-focus)>path.flow-wire');
    const before=await raw.inputValue(),graph=(await read()).flow,group=Object.values(Object.groupBy(graph.edges,e=>e.from+'.'+(e.from_port||'output'))).find(es=>es.length>1&&(!es[0].from_port||es[0].from_port==='value'));assert(group?.length>1,'fixture has shared fanout '+modeName);
    const keys=group.map(e=>JSON.stringify([e.from,e.from_port||'output',e.to,e.to_port||'input']));
    await reveal(picker);const all=await picker.locator('option').count();assert.equal(all,graph.edges.length+1,'each connection has an exact list option');await picker.selectOption(keys[0]);await settle();const findMenu=controls.locator('[data-canvas-tool=find]');if(await editor.getAttribute('data-tools-attached')==='true'){await page.locator('#recipe-tools-close').click();}else if(await findMenu.evaluate(n=>n.open))await findMenu.locator(':scope > summary').click();await settle();await button('Fit').click();await settle();
    assert.equal(await raw.inputValue(),before,'list selection preserves exact draft');
    const close=mode.getByRole('button',{name:'Close connection details',exact:true});await close.click();await settle();await button('Fit').click();await settle();
    const routes=await wirePaths.evaluateAll(ps=>ps.map(p=>({key:p.dataset.connection,d:p.getAttribute('d')})));const fan=routes.filter(p=>keys.includes(p.key));assert.equal(fan.length,keys.length);assert.equal(new Set(fan.map(p=>p.d)).size,fan.length,'shared fanout has distinct routes');assert(fan.every(p=>p.d.includes('Q')),'one deliberate rounded orthogonal style');
    for(const key of keys){
      const hit=await mode.evaluate((root,key)=>{const p=[...root.querySelectorAll('svg.flow-wires:not(.flow-wire-focus)>path')].find(p=>p.dataset.connection===key),m=p.getScreenCTM(),length=p.getTotalLength();for(let n=2;n<length-2;n+=Math.max(2,length/200)){const pt=p.getPointAtLength(n).matrixTransform(m);if(document.elementFromPoint(pt.x,pt.y)===p)return {x:pt.x,y:pt.y};}return null;},key);assert(hit,'each shared connection has an individually pointer-selectable segment');await page.mouse.click(hit.x,hit.y);await settle();assert.equal(await raw.inputValue(),before,'pointer selection never disconnects');assert.equal(await mode.locator('.flow-connection-label').textContent(),JSON.parse(key).slice(0,2).join('.')+' → '+JSON.parse(key).slice(2).join('.'));await mode.getByRole('button',{name:'Close connection details',exact:true}).click();await settle();
    }
    const chosen=wirePaths.filter({has:page.locator('title')}).first();await chosen.focus();await page.keyboard.press('Enter');await settle();assert.equal(await raw.inputValue(),before,'Enter selects without editing');assert.equal(await mode.locator('svg.flow-wires:not(.flow-wire-focus)>path[aria-pressed=true]').count(),1);assert.equal(await mode.locator('.flow-wire-focus [tabindex="0"]').count(),0,'decorative overlay is not a keyboard target');
    const count=await wirePaths.count();await mode.getByRole('button',{name:'Disconnect selected connection',exact:true}).click();await settle();assert.equal(await wirePaths.count(),count-1,'only explicit action removes connection');await reveal(controls.locator('.flow-main-toolbar'));await button('Undo').click();await page.keyboard.press('Escape');await settle();assert.equal(await raw.inputValue(),before,'Undo restores exact executable graph');
    await shot(modeName+'-distinct-connections');result.checks.push(modeName+': separated shared fanout routes, each pointer selectable, keyboard/list selection preserves draft, explicit disconnect and Undo, decorative focus overlay excluded.');
  }
  assert.deepEqual(result.errors,[]);assert.deepEqual(result.blocked,[]);if(runtime){result.after=await observe();assert.deepEqual(result.after.run,result.before.run);assert.deepEqual(result.after.network.block_download,result.before.network.block_download);}
  result.passed=true;console.log(JSON.stringify({passed:true,compiled:!!runtime,checks:result.checks.length,evidence:out}));
 }catch(error){result.error=error.stack;await page.screenshot({path:path.join(out,'failure.png'),fullPage:true}).catch(()=>{});throw error;}finally{fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2)+'\n');await browser.close();}
}
main().catch(error=>{console.error(error);process.exitCode=1;});


