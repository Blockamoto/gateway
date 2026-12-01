'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const pw=require(path.join(os.homedir(),'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules','playwright'));
const url=JSON.parse(fs.readFileSync(path.join(__dirname,'runtime.json'),'utf8')).url;
const qa=path.join(__dirname,'qa');fs.mkdirSync(qa,{recursive:true});
const executable=[pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft','Edge','Application','msedge.exe'),path.join(process.env[k],'Google','Chrome','Application','chrome.exe')]:[])].find(p=>fs.existsSync(p));
(async()=>{const browser=await pw.chromium.launch({headless:true,executablePath:executable});try{
 const page=await browser.newPage({viewport:{width:1600,height:1000},reducedMotion:'reduce'}),errors=[],requests=[];
 page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>requests.push(r.url()));
 await page.route('**/*',async route=>{const u=new URL(route.request().url());assert.equal(u.origin,url,'Only the isolated static origin is allowed');assert(['/','/styles.css','/engine.js','/app.js'].includes(u.pathname),'No API or unrelated file');await route.continue();});
 await page.goto(url);await page.locator('.node-status.ready').first().waitFor();
 assert.equal(await page.locator('.node').count(),5);assert.equal(await page.locator('.output-card').count(),2);
 await page.screenshot({path:path.join(qa,'desktop.png'),fullPage:true});
 // Remove an input wire using the actual inspector; downstream blocks while source remains evaluated.
 const utxo=page.locator('.node').filter({has:page.locator('h3',{hasText:'Fixture UTXO state'})});await utxo.locator('h3').click();
 await page.locator('select[data-input="transactions"]').selectOption('');await page.locator('#run').click();
 assert.match(await utxo.innerText(),/Missing \/ blocked/);assert(await page.locator('.node-status.ready').count()>0);
 await page.locator('#undo').click();await page.locator('#run').click();assert.equal(await page.locator('.node-status.blocked').count(),0);
 // A real pointer drag moves a node and can be undone.
 const first=page.locator('.node').first(),before=await first.getAttribute('style'),head=await first.locator('.node-head').boundingBox();
 await page.mouse.move(head.x+45,head.y+20);await page.mouse.down();await page.mouse.move(head.x+105,head.y+70,{steps:7});await page.mouse.up();assert.notEqual(await first.getAttribute('style'),before);await page.locator('#undo').click();assert.equal(await page.locator('.node').first().getAttribute('style'),before);
 // Add a primitive, configure it and connect typed ports with clicks.
 await page.locator('#nodes-tab').click();await page.locator('[data-library-id="count"]').click();assert.equal(await page.locator('.node').count(),6);
 await page.locator('#fit').click();
 const state=await page.evaluate(()=>FlowLabView.inspect()),u=state.graph.nodes.find(n=>n.type==='utxo'),c=state.graph.nodes.find(n=>n.type==='count');
 await page.locator(`.port[data-node="${u.id}"][data-port="coins"][data-direction="out"]`).click();
 await page.locator(`.port[data-node="${c.id}"][data-port="rows"][data-direction="in"]`).click();
 await page.locator('#run').click();assert.equal((await page.evaluate(()=>FlowLabView.inspect())).results[c.id].outputs.count[0].count,5);
 // Delete a node, undo, and make sure its attached edge is restored.
 await page.locator(`.node[data-node="${c.id}"] h3`).click();await page.getByRole('button',{name:'Remove node',exact:true}).click();assert.equal(await page.locator('.node').count(),5);await page.locator('#undo').click();assert.equal(await page.locator('.node').count(),6);
 // Incompatible output/input attempt is rejected, not silently coerced.
 await page.locator('#examples-tab').click();await page.locator('[data-library-id="values"]').click();await page.locator('#fit').click();
 const wire=await page.locator('.wire-hit').first().boundingBox();await page.mouse.click(wire.x+wire.width/2,wire.y+wire.height/2);await page.getByRole('button',{name:'Disconnect wire',exact:true}).click();assert.equal((await page.evaluate(()=>FlowLabView.inspect())).graph.edges.length,3);await page.locator('#undo').click();
 let v=await page.evaluate(()=>FlowLabView.inspect()),b=v.graph.nodes.find(n=>n.type==='blocks'),o=v.graph.nodes.find(n=>n.type==='outputs');
 await page.locator(`.port[data-node="${b.id}"][data-port="blocks"]`).click();await page.locator(`.port[data-node="${o.id}"][data-port="transactions"]`).click();assert.match(await page.locator('#toast').innerText(),/Incompatible/);assert.equal((await page.evaluate(()=>FlowLabView.inspect())).graph.edges.length,4);await page.keyboard.press('Escape');
 // Fixture editing changes the deterministic fee, with old evaluation invalidated.
 await page.locator('[data-library-id="fees"]').click();await page.locator('#fixture-button').click();await page.locator('#quick-value').fill('55');await page.locator('#quick-apply').click();await page.locator('#fixture-apply').click();assert.equal((await page.evaluate(()=>FlowLabView.inspect())).results,null);await page.locator('#run').click();
 v=await page.evaluate(()=>FlowLabView.inspect());assert.equal(v.results[v.graph.nodes.find(n=>n.type==='fees').id].outputs.fees[0].fee,15);
 // Export schema is explicitly a design, not a production recipe. Round-trip import and reload.
 await page.locator('#json-button').click();const design=JSON.parse(await page.locator('#json-editor').inputValue());assert.equal(design.productionExecutable,false);assert.equal(design.format,'gateway-flow-design-v1');await page.locator('#import-design').click();await page.reload();v=await page.evaluate(()=>FlowLabView.inspect());assert.equal(v.fixture.blocks[1].transactions[1].outputs[0].value,55);
 // Restore the fixture and exercise configurable hypothetical units and trace outputs.
 await page.locator('#fixture-button').click();await page.locator('#fixture-default').click();await page.locator('#fixture-apply').click();await page.locator('[data-library-id="denomination"]').click();
 await page.locator('#fit').click();v=await page.evaluate(()=>FlowLabView.inspect());const alloc=v.graph.nodes.find(n=>n.type==='allocate');await page.locator(`.node[data-node="${alloc.id}"] h3`).click();await page.locator('[data-config="unit"]').fill('20');await page.locator('[data-config="unit"]').press('Tab');await page.locator('#run').click();v=await page.evaluate(()=>FlowLabView.inspect());assert.equal(v.results[alloc.id].outputs.allocations[0].units,3);assert.equal(await page.locator('.output-card').count(),3);
 await page.getByRole('button',{name:'Focus node at 100% ↗',exact:true}).click();assert.equal((await page.evaluate(()=>FlowLabView.inspect())).view.scale,1);await page.screenshot({path:path.join(qa,'denomination.png'),fullPage:true});
 // Provenance remains unproven, with no claimed Parcel results.
 await page.locator('[data-library-id="parcels"]').click();await page.locator('#run').click();v=await page.evaluate(()=>FlowLabView.inspect());assert.equal(v.results[v.graph.nodes.find(n=>n.type==='parcels').id].state,'blocked');assert.equal(await page.locator('.output-card .row-number.blocked').count(),1);
 // Every example is reachable through the library and evaluates without runtime exceptions.
 for(const id of await page.evaluate(()=>FlowLab.examples.map(x=>x.id))){await page.locator(`[data-library-id="${id}"]`).click();await page.locator('#run').click();assert(!Object.values((await page.evaluate(()=>FlowLabView.inspect())).results).some(r=>r.state==='error'),id);}
 // Build a new graph from the empty canvas, using only library nodes and inspector ports.
 await page.locator('[data-library-id="blank"]').click();await page.locator('#nodes-tab').click();
 for(const type of ['headers','count','retain'])await page.locator(`[data-library-id="${type}"]`).click();
 v=await page.evaluate(()=>FlowLabView.inspect());const hs=v.graph.nodes.find(n=>n.type==='headers'),ct=v.graph.nodes.find(n=>n.type==='count'),rt=v.graph.nodes.find(n=>n.type==='retain');
 await page.locator('select[data-input="rows"]').selectOption(JSON.stringify([ct.id,'count']));
 await page.locator('#fit').click();await page.locator(`.node[data-node="${rt.id}"] h3`).click();await page.getByRole('button',{name:'Focus node at 100% ↗',exact:true}).click();
 // Nodes intentionally start at the same viewport center; arrange separates them for direct selection.
 await page.locator('#layout').click();await page.locator(`.node[data-node="${ct.id}"] h3`).click();await page.locator('select[data-input="rows"]').selectOption(JSON.stringify([hs.id,'headers']));
 await page.locator('#run').click();v=await page.evaluate(()=>FlowLabView.inspect());assert.equal(v.results[rt.id].outputs.rows[0].count,3);
 await page.locator('#examples-tab').click();
 await page.locator('[data-library-id="utxo"]').click();await page.setViewportSize({width:390,height:844});await page.locator('#zoom-label').click();await page.screenshot({path:path.join(qa,'mobile.png'),fullPage:true});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>window.innerWidth),false,'No page-level horizontal overflow on mobile');
 assert.deepEqual(errors,[]);assert(requests.every(u=>new URL(u).origin===url));assert(!requests.some(u=>/api\/|bitcoin|mempool|blockstream/.test(u)));
 fs.writeFileSync(path.join(qa,'ui-result.json'),JSON.stringify({passed:true,requests,errors,checks:['typed port connection','incompatible rejection','disconnect and blocked branch','drag and undo','node add/remove','fixture edit changes fee','JSON import/export and reload','denomination allocation','schematic provenance','all 23 examples','390px layout']},null,2));
 console.log('PASS: isolated real-browser UI interactions, all 23 examples, edited fixture, JSON round-trip, mobile layout, zero external/API requests and zero page errors.');
}finally{await browser.close();}})().catch(e=>{console.error(e);process.exitCode=1;});
