'use strict';
// Real DOM with source-identical scripts and isolated index API fixtures.
// No real indexing, publication, integrations or outside network requests.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),http=require('node:http');
const root=path.resolve(__dirname,'..'),pw=(()=>{try{return require('playwright')}catch{return require(path.join(os.homedir(),'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules','playwright'))}})();
const exe=[process.env.GATEWAY_TEST_BROWSER,pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft','Edge','Application','msedge.exe'),path.join(process.env[k],'Google','Chrome','Application','chrome.exe')]:[])].find(p=>p&&fs.existsSync(p));
const outputArg=process.argv.indexOf('--out'),out=outputArg<0?null:path.resolve(process.argv[outputArg+1]);if(out)fs.mkdirSync(out,{recursive:true});
async function run(){
 const server=http.createServer((req,res)=>{res.writeHead(500);res.end('Unexpected request')});await new Promise(r=>server.listen(0,'127.0.0.1',r));const origin='http://127.0.0.1:'+server.address().port;
 const browser=await pw.chromium.launch({headless:true,executablePath:exe});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:1000},reducedMotion:'reduce'}),errors=[],calls=[];page.on('pageerror',e=>errors.push(e.message));
  const definitions=[['blocks','Bitcoin blocks'],['tx-locator','Transaction locations'],['sat-state','Sat index'],['inscriptions','Inscriptions'],['bitmap','Bitmap districts'],['txo-spender','TXO spenders']].map(([id,name])=>({id,name,buildable:true,theory:'Fixture-derived evidence with explicit coverage.',start_height:id==='bitmap'?792435:0,network:'bitcoin-mainnet',rules:['Only committed evidence establishes coverage.'],dependencies:['headers'],version:1,arbitrary_start:id!=='sat-state'}));
  for(const definition of definitions)if(definition.id==='bitmap'){definition.locked=true;definition.lock_reason='Available in a later stage.';}
  const sats={state:'ready',processed_height:10,processed_hash:'a'.repeat(64),processed_commitment:'fixture-sat-snapshot',target_height:10,target_hash:'a'.repeat(64),output_count:12,retain_sat_history:true,historical_coverage:[{from:7,to:10}],savepoints:[{height:0,block_hash:'b'.repeat(64),intervals:[12,144]}],recovery_boundary_height:0};
  const active={id:'bitmap-running',index:'bitmap',state:'running',queue_managed:true,from:792435,to:792500,height:792449,retention:'ephemeral',mode:'lean'};
  let measurePolling=false;const pollTimes={status:[],records:[]};
  let hierarchy={revision:0,nodes:[]},prepared={consumers:[]};const savedRecipe={recipe:{id:'custom-headers',name:'My headers',source:'bitcoin.header',history:'sparse',origin:1},revision:'fixture-r1',semantic_hash:'fixture-h1',validated:true,runnable:true};
  let jobs=[active],requests=[],rows=[{id:'knowni0',reveal_height:767430,canonical_number:0,sat_number:0},{id:'unknowni0',reveal_height:767431,numbering_state:'missing_dependency'}],discovered=false;
  const instances=[{definition:'inscriptions',checkpoint:{from:767430,height:767431,commitment:'fixture-1'},coverage:[{from:767430,to:767431}],retention:'ephemeral',mode:'full',verification:'selected_chain'}];
  await page.route('**/*',async route=>{
   const req=route.request(),url=new URL(req.url()),body=req.method()==='POST'?req.postDataJSON():null;if(url.origin!==origin)throw Error('External request '+url);
   const reply=(value,type='application/json')=>route.fulfill({status:200,contentType:type,body:type==='application/json'?JSON.stringify(value):value});
   if(url.pathname==='/indexes')return reply(fs.readFileSync(path.join(root,'ui/shell/indexes.html'),'utf8').replaceAll('__INDEX_NONCE__','fixture'),'text/html');
   if(url.pathname.startsWith('/shell/'))return route.fulfill({status:200,contentType:url.pathname.endsWith('.js')?'application/javascript':'text/css',body:fs.readFileSync(path.join(root,'ui',url.pathname))});
   if(url.pathname==='/favicon.ico')return reply('','image/x-icon');
   if(url.pathname==='/api/v1/appearance')return reply({theme:'light',default:'light'});
   calls.push({path:url.pathname,body});
   if(measurePolling&&url.pathname==='/api/v1/index/progress')pollTimes.status.push(performance.now());
   if(measurePolling&&url.pathname==='/api/v1/index/query')pollTimes.records.push(performance.now());
   if(url.pathname==='/api/v1/index/layout/hierarchy'){if(body){assert.equal(body.expected_revision,hierarchy.revision);hierarchy={revision:hierarchy.revision+1,nodes:body.nodes};}return reply(hierarchy);}
   if(url.pathname==='/api/v1/index/recipes'&&req.method()==='GET')return reply(url.searchParams.has('id')?savedRecipe:[{...savedRecipe,recipe:{id:savedRecipe.recipe.id,name:savedRecipe.recipe.name}}]);
   if(url.pathname==='/api/v1/index/recipes/catalogue'&&req.method()==='GET')return reply({version:1,sources:[],functions:[],steps:[]});
   if(url.pathname==='/api/v1/index/run/prepare'){prepared=body;return reply({schema:1,prepared:body});}
   if(['/api/v1/index/status','/api/v1/index/progress'].includes(url.pathname))return reply({...url.pathname==='/api/v1/index/progress'?{observation:{mode:'progress',details_age_milliseconds:12000,details_refreshing:false},run:{schema:1,prepared,run:{state:'running',request:{consumers:[]},consumers:[{index:'inscriptions',commitment:'fixture-cadence-'+pollTimes.status.length}]}}}:{},definitions,instances,providers:definitions.map(d=>({id:d.id,provider:'fixture',queryable:true,coverage:[]})),live:[],job:active,jobs,sats,timeline:{tip_height:792500,tracks:[{id:'txio-sat-ranges',coverage:[{from:10,to:10}],coverage_complete:false}]}});
   if(url.pathname==='/api/v1/index/plan'){requests.push(body);return reply({definition:definitions.find(d=>d.id===body.index),from:body.from,to:body.to,retention:body.retention,dependencies:[],notes:['Only missing derived outputs are computed.'],outputs:(body.outputs||[]).map(index=>({index,reuse:[{from:0,to:10}],add:[{from:11,to:body.to}],reason:'Compatible fixture coverage reused.'})),storage_estimate:'Fixture',verification:'selected_chain'})}
   if(url.pathname==='/api/v1/index/build'){const queued={id:'blocks-queued',index:body.index,queue_managed:true,outputs:body.outputs,state:'queued',queue_position:1,waiting_reason:'Waiting for Bitmap fixture',from:body.from,to:body.to,height:body.from-1,retention:body.retention};jobs=[active,queued];return reply(queued)}
   if(url.pathname==='/api/v1/index/queue')return reply(jobs.find(j=>j.id===body.id));
   if(url.pathname==='/api/v1/index/query'){const index=url.searchParams.get('index');return reply({checkpoint:{height:767431},rows:['inscriptions','bitmap'].includes(index)?rows.map((r,i)=>({...r,...(index==='bitmap'?{district:i,inscription:r.id}:{}),...(r.id==='unknowni0'&&discovered?{sat_number:42}:{})})):index==='sat-state'?[{block_height:10,block_hash:'fixture-sat-snapshot',data:{outputs:12,retain_history:false}}]:index==='blocks'?[{block_height:100,block_hash:'v3-body',data:{body_schema:3,transaction_count:7,raw_body:{schema:3}}},{block_height:99,block_hash:'unknown-count',data:{body_schema:3}},{block_height:98,block_hash:'legacy-body',data:{txids:['legacy-a','legacy-b']}}]:index==='tx-locator'?[{block:{height:100,'tx count':7,"tx's":[{0:'first-id'}]},selection:'sparse',completeness:'partial'}]:[],total:rows.length,total_known:true,inspected_blocks:2,chain_state:'selected_chain'});}
   if(url.pathname==='/api/v1/index/discover-sat'){assert.equal(body.id,'unknowni0');discovered=true;return reply({known:true,sat_number:42,state:'verified',note:'Fixture local evidence'})}
   if(url.pathname==='/api/v1/index/sat')return reply({known:true,sat_number:0,state:'located',satpoint:{txid:'fixture',vout:0,offset:0},snapshot:{height:10},origin:{height:0},chain_state:'selected_chain',history_retained:false,history_recording:true,history_coverage:[{from:7,to:10}],note:'Known at snapshot 10.'});
   throw Error('Unexpected '+req.method()+' '+url.pathname);
  });
  await page.route('**/api/v1/index/layout',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({schema:1,order:{},revision:0})}));
  await page.goto(origin+'/indexes');await page.getByRole('button',{name:'Expand index tracks',exact:true}).click();await page.locator('.timeline-track[data-index="inscriptions"]').waitFor({state:'attached'});assert.equal(calls.filter(c=>c.body).length,0);
  assert.equal(await page.locator('.timeline-control-bar .presentation-editor').count(),0,'Creation forms leave navigation controls');
  const plus=page.getByRole('button',{name:'Add a category or track',exact:true});await plus.click();
  assert.equal(await page.locator('#timeline-tracks-tab').getAttribute('aria-selected'),'true');
  const form=page.locator('#timeline-tracks-panel .presentation-editor').first();
  const addBox=await page.locator('.timeline-add-track-row').boundingBox(),plusBox=await plus.boundingBox();assert(Math.abs(plusBox.x+plusBox.width/2-addBox.x-addBox.width/2)<1,'Plus is horizontally centered');
  assert.deepEqual(await page.locator('#timeline-tracks-panel > .presentation-actions').first().getByRole('button').allTextContents(),['Category','New index']);
  await page.getByRole('button',{name:'Category',exact:true}).click();
  await form.getByPlaceholder('Name',{exact:true}).fill('Research');await form.getByRole('button',{name:'Add to timeline',exact:true}).click();
  await page.locator('.presentation-row').filter({hasText:'Research'}).waitFor();
  await page.getByRole('button',{name:'New index',exact:true}).click();await page.getByRole('button',{name:'Use saved recipe',exact:true}).click();
  await form.getByLabel('Recipe to add',{exact:true}).selectOption('custom-headers');
  assert.equal(await form.getByPlaceholder('Name',{exact:true}).inputValue(),'My headers');
  await form.getByLabel('Display parent').selectOption(hierarchy.nodes[0].id);
  await form.getByRole('button',{name:'Add to timeline',exact:true}).click();
  const custom=page.locator('.presentation-row').filter({hasText:'My headers'});await custom.waitFor();
  assert.match(await custom.innerText(),/Saved recipe/);await custom.getByRole('button',{name:'My headers',exact:true}).click();
  assert.equal(await page.getByLabel('Saved recipe',{exact:true}).inputValue(),'custom-headers');
  assert.equal(calls.filter(c=>c.body&&!c.path.endsWith('/layout/hierarchy')).length,0,'Adding and opening rows never arms or starts work');
  assert.equal(await page.locator('#timeline-track-viewport').evaluate(el=>el.lastElementChild.classList.contains('timeline-add-track-row')),true,'Plus stays after custom and fixed rows');
  await page.getByRole('button',{name:'New index',exact:true}).click();await page.getByRole('button',{name:'Create recipe',exact:true}).click();
  assert.equal(await page.locator('#timeline-recipe-tab').getAttribute('aria-selected'),'true');
  assert.equal(await page.locator('#recipe-editor').isVisible(),true);
  if(await page.locator('.recipe-library-panel').evaluate(el=>el.open))await page.locator('.recipe-library-panel > summary').click();
  const draftBeforeReentry=await page.locator('[data-recipe=raw]').inputValue(),writesBeforeReentry=calls.filter(c=>c.body).length;
  await page.locator('#timeline-tracks-tab').click();await page.getByRole('button',{name:'New index',exact:true}).click();await page.getByRole('button',{name:'Create recipe',exact:true}).click();
  assert.equal(await page.locator('.recipe-library-panel').evaluate(el=>el.open),false,'Entering Recipe does not reopen a collapsed library');
  assert.equal(await page.evaluate(()=>document.activeElement.id),'recipe-heading','Entering Recipe focuses a visible heading instead of the closed library select');
  assert.equal(await page.locator('#recipe-heading').isVisible(),true);assert.equal(await page.locator('[data-recipe=raw]').inputValue(),draftBeforeReentry,'Re-entering Recipe preserves the draft');assert.equal(calls.filter(c=>c.body).length,writesBeforeReentry,'Recipe focus performs no write');
  await page.locator('#timeline-tracks-tab').focus();await page.keyboard.press('ArrowRight');
  assert.equal(await page.locator('#timeline-recipe-tab').getAttribute('aria-selected'),'true','Keyboard tabs include recipe authoring');
  const writesBeforeNarrow=calls.filter(c=>c.body).length;
  const assertTabsReachable=async()=>{
    for(const tab of await page.locator('.timeline-pane-tabs [role=tab]:visible').all()){
      await tab.scrollIntoViewIfNeeded();const geometry=await tab.evaluate(tab=>{const bounds=tab.parentElement.getBoundingClientRect(),r=tab.getBoundingClientRect();return {name:tab.textContent,inside:r.left>=bounds.left-1&&r.right<=bounds.right+1&&r.top>=bounds.top-1&&r.bottom<=bounds.bottom+1};});
      assert(geometry.inside,'Every workspace tab can be reached in its tab strip: '+JSON.stringify(geometry));
    }
  };
  for(const width of [390,320]){
    await page.setViewportSize({width,height:844});await page.locator('#timeline-tracks-tab').click();
    const upper=await page.locator('.timeline-upper-workspace').boundingBox(),inspector=await page.locator('#timeline-inspector').boundingBox();
    assert(inspector.width>=upper.width-2,'Tracks uses the narrow upper pane instead of sharing it with an unrelated visualization');
    assert.equal(await page.locator('#workspace-viewport').isVisible(),false);assert.equal(await page.locator('#workspace-viewport-divider').isVisible(),false);
    await assertTabsReachable();
    await page.locator('#timeline-tracks-tab').focus();await page.keyboard.press('ArrowRight');
    assert.equal(await page.locator('#timeline-recipe-tab').getAttribute('aria-selected'),'true');
    assert.equal(await page.locator('#recipe-editor').isVisible(),true);await assertTabsReachable();
    assert.equal(await page.locator('#workspace-viewport').isVisible(),false,'Recipe also has the full narrow workspace');
    await page.locator('#timeline-recipe-tab').focus();await page.keyboard.press('Backquote');
    assert.equal(await page.locator('#index-timeline').getAttribute('data-maximized-panel'),'inspector');await assertTabsReachable();
    await page.keyboard.press('Escape');assert.equal(await page.locator('#index-timeline').getAttribute('data-maximized-panel'),null);
    await page.locator('#timeline-indexes-tab').click();assert.equal(await page.locator('#workspace-indexes-panel').isVisible(),true,'Indexes retains the progress list and checklist');
    assert.equal(await page.locator('#workspace-viewport').isVisible(),false,'Indexes has no unrelated visualization');
    await page.locator('#timeline-inspector-tab').click();assert.equal(await page.locator('#workspace-viewport').isVisible(),true,'Index settings restores the existing split workspace');
    assert.equal(await page.locator('#workspace-viewport-divider').isVisible(),true);
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'Tab changes never create document overflow');
  }
  assert.equal(calls.filter(c=>c.body).length,writesBeforeNarrow,'Responsive layout, tabs and maximize never save or start work');
  await page.setViewportSize({width:390,height:844});await page.locator('#timeline-tracks-tab').click();
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true,'Moved controls fit a narrow window');
  if(out)await page.screenshot({path:path.join(out,'tracks-narrow.png'),fullPage:true});
  await page.getByRole('button',{name:'New index',exact:true}).click();await page.getByRole('button',{name:'Use saved recipe',exact:true}).click();await form.getByLabel('Recipe to add').scrollIntoViewIfNeeded();
  assert.equal(await form.getByLabel('Recipe to add').isVisible(),true);
  if(out)await page.screenshot({path:path.join(out,'saved-recipe-narrow.png'),fullPage:true});
  await page.setViewportSize({width:1280,height:1000});
  assert.equal(await page.locator('#workspace-viewport').isVisible(),true,'Desktop Tracks retains the existing split workspace');
  // Exercise actual custom row selection, hierarchy edits, keyboard and drag ordering,
  // and shared run controls. None of these actions may issue Start.
  const research=page.locator('.presentation-row').filter({has:page.getByRole('button',{name:'Research',exact:true})});
  await research.getByRole('button',{name:'Research',exact:true}).click();assert.equal(await form.getByPlaceholder('Name',{exact:true}).inputValue(),'Research');assert.equal(await research.getAttribute('data-selected'),'true');
  assert.equal(await research.locator('[data-control=arm]').count(),0,'Categories have no execution controls');
  await page.getByRole('button',{name:'Category',exact:true}).click();await form.getByPlaceholder('Name',{exact:true}).fill('Nested');await form.getByLabel('Display parent').selectOption(hierarchy.nodes[0].id);await form.getByRole('button',{name:'Add to timeline',exact:true}).click();
  const nested=page.locator('.presentation-row').filter({has:page.getByRole('button',{name:'Nested',exact:true})});await nested.waitFor();assert.equal(await nested.getAttribute('data-parent-row'),'true');assert.equal(await nested.locator('.presentation-toggle').isDisabled(),true,'Empty categories reserve a disclosure station');
  await nested.getByRole('button',{name:'Reorder Nested',exact:true}).focus();await page.keyboard.press('Alt+ArrowUp');await page.waitForFunction(()=>[...document.querySelectorAll('.presentation-row .presentation-select')].map(x=>x.textContent).join('|')==='Research|Nested|My headers');
  await custom.getByRole('button',{name:'Reorder My headers',exact:true}).dragTo(nested);await page.waitForFunction(()=>[...document.querySelectorAll('.presentation-row .presentation-select')].map(x=>x.textContent).join('|')==='Research|My headers|Nested');
  await research.getByRole('button',{name:'Collapse Research',exact:true}).click();assert.equal(await custom.count(),0);await research.getByRole('button',{name:'Expand Research',exact:true}).click();await custom.waitFor();
  await custom.getByRole('button',{name:'My headers',exact:true}).click();await page.waitForFunction(()=>!document.querySelector('.presentation-row [data-control=arm]')?.disabled);
  const arm=custom.getByRole('button',{name:'My headers Arm',exact:true}),live=custom.getByRole('button',{name:'My headers Live',exact:true});assert.equal(await live.isDisabled(),true);await arm.click();assert.equal(await arm.getAttribute('aria-pressed'),'true');await live.click();assert.equal(await live.getAttribute('aria-pressed'),'true');assert.equal(await page.getByRole('button',{name:'Disarm selected',exact:true}).isVisible(),true);
  await page.waitForFunction(()=>true);await page.waitForTimeout(500);assert(prepared.consumers.some(c=>c.index==='custom-headers'&&c.recipe===true&&c.armed&&c.live),'Real recipe identity and Live persist into the prepared run');
  await page.reload();await custom.waitFor();await page.waitForFunction(()=>document.querySelector('.presentation-row [data-control=arm]')?.getAttribute('aria-pressed')==='true');assert.equal(await live.getAttribute('aria-pressed'),'true','Recipe choices survive reload');await custom.getByRole('button',{name:'My headers',exact:true}).click();
  await arm.click();assert.equal(await live.isDisabled(),true);assert.equal(await live.getAttribute('aria-pressed'),'true','Disarming retains Live preference');
  await page.getByRole('button',{name:'Arm selected',exact:true}).click();assert.equal(await arm.getAttribute('aria-pressed'),'true','Panel and row controls share state');
  assert(!calls.some(c=>/\/(start|build|live)$/.test(c.path)),'Custom edits never execute indexing');
  await arm.click();await page.waitForTimeout(500);
  await nested.getByRole('button',{name:'Nested',exact:true}).click();await form.getByLabel('Display parent').selectOption(hierarchy.nodes.find(n=>n.index==='custom-headers').id);await form.getByRole('button',{name:'Save row',exact:true}).click();await page.waitForFunction(()=>document.querySelector('.presentation-row[data-index="custom-headers"]')?.dataset.parentRow==='true');assert.equal(await nested.count(),1,'Categories can live under track parents');
  await custom.getByRole('button',{name:'Collapse My headers',exact:true}).click();assert.equal(await nested.count(),0);await custom.getByRole('button',{name:'Expand My headers',exact:true}).click();
  await research.getByRole('button',{name:'Research',exact:true}).click();await form.getByLabel('Display parent').selectOption(hierarchy.nodes.find(n=>n.name==='Nested').id);const revisionBefore=hierarchy.revision;await form.getByRole('button',{name:'Save row',exact:true}).click();assert.match(await form.locator('.presentation-status').innerText(),/outside this row’s descendants/);assert.equal(hierarchy.revision,revisionBefore,'Cycle prevention never writes a corrupt tree');
  hierarchy={revision:hierarchy.revision+1,nodes:[...hierarchy.nodes,{id:'missing-ref',kind:'track',name:'Missing recipe',index:'removed-recipe'}]};await form.getByRole('button',{name:'Reload display hierarchy',exact:true}).click();const missing=page.locator('[data-presentation-id="missing-ref"]');await missing.waitFor();assert.equal(await missing.locator('[data-control]').count(),0);await missing.getByRole('button',{name:'Missing recipe',exact:true}).click();assert.equal(await form.getByLabel('Recipe to add').inputValue(),'removed-recipe','Unresolved references remain editable without losing identity');

  await page.evaluate(()=>document.documentElement.dataset.theme='dark');if(out)await page.screenshot({path:path.join(out,'custom-rows-dark.png'),fullPage:true});await page.evaluate(()=>document.documentElement.dataset.theme='light');
  calls.length=0;
  const selectTrack=async(id,view='advanced')=>{const track=id==='sat-state'?'txio-sat-ranges':id==='txo-spender'?'txio-links':id,row=page.locator('.timeline-track[data-index="'+track+'"]'),group=await row.getAttribute('data-group');if(group&&await page.locator('#timeline-group-'+group).getAttribute('aria-expanded')==='false')await page.locator('#timeline-group-'+group).click();await row.locator('.timeline-track-select').click();await page.locator('#timeline-details').evaluate(el=>el.open=true);if(view==='results')await page.locator('[data-view="results"]').click();};
  await selectTrack('blocks');assert.equal(await page.locator('#index').inputValue(),'blocks');assert.equal(await page.locator('#build-range-picker').isVisible(),false);assert.equal(await page.locator('#combined-outputs').isVisible(),false);assert.equal(calls.filter(c=>c.body).length,0);
  await selectTrack('blocks','results');await page.locator('#query-results tbody tr').nth(2).waitFor();assert.deepEqual(await page.locator('#query-results tbody tr td:first-child').allTextContents(),['7 transactions','Block metadata','2 transactions'],'Block counts use metadata without requiring transaction-ID arrays; unknown is never zero or Reveal');await selectTrack('tx-locator','results');await page.locator('#query-results tbody tr').first().waitFor();assert.equal(await page.locator('#query-results tbody tr td:first-child').innerText(),'1 indexed location','Sparse Locator results count saved locations rather than the block denominator');assert.equal(await page.locator('#query-results tbody tr td').nth(2).innerText(),'100');
  await selectTrack('inscriptions','results');await page.locator('#query-results tbody tr').nth(1).waitFor();const unknown=page.locator('#query-results tbody tr').filter({hasText:'unknowni0'}),known=page.locator('#query-results tbody tr').filter({hasText:'knowni0'}).first();
  assert.equal(await unknown.locator('td').nth(4).innerText(),'Not established');assert.equal(await known.locator('td').nth(3).innerText(),'0');assert.equal(await known.locator('td').nth(4).innerText(),'0');assert.equal(await page.locator('#query-results').getByRole('button',{name:'Discover sat number',exact:true}).count(),0,'Reading records cannot launch Satline discovery');
  // Observe the insertion before reduced-motion animation cleanup removes its class.
  await page.evaluate(()=>{window.fixtureRecordHighlights=[];window.fixtureRecordObserver=new MutationObserver(records=>{for(const record of records)for(const node of record.addedNodes){if(node.nodeType!==1)continue;for(const row of [...(node.matches('.record-received')?[node]:[]),...node.querySelectorAll('.record-received')])window.fixtureRecordHighlights.push(row.textContent);}});window.fixtureRecordObserver.observe(document.getElementById('query-results'),{childList:true,subtree:true});});
  rows.unshift({id:'newi0',reveal_height:767432,sat_number:43});await page.locator('#query-form button').click();await page.locator('#query-summary').getByText(/1 newly received record/).waitFor();
  const insertedHighlights=await page.evaluate(()=>{window.fixtureRecordObserver.disconnect();return window.fixtureRecordHighlights;});assert.equal(insertedHighlights.length,1,'Only newly received records are marked at insertion');assert.match(insertedHighlights[0],/newi0/);
  measurePolling=true;const deadline=Date.now()+26000;while((pollTimes.status.length<4||pollTimes.records.length<4)&&Date.now()<deadline)await page.waitForTimeout(100);measurePolling=false;assert(pollTimes.status.length>=4&&pollTimes.records.length>=4,'Fresh durable run checkpoints refresh visible records while coverage details stay cached');assert.equal(instances[0].checkpoint.commitment,'fixture-1','Progress polls do not fabricate a newer detailed snapshot');assert.match(await page.locator('#timeline-inspector-panel').innerText(),/Coverage detail snapshot\s+12\.0 seconds old/);
  if(out)fs.writeFileSync(path.join(out,'poll-cadence.json'),JSON.stringify(pollTimes,null,2));
  await selectTrack('sat-state');assert.equal(await page.locator('.timeline-track[data-index="sat-state"]').count(),0);assert.equal(await page.locator('.timeline-track[data-index="txio-sat-ranges"][data-group="ordinals"]').count(),1);assert.equal(await page.locator('#sat-build-panel').isVisible(),true);
  assert.match(await page.locator('#sat-index-metrics').innerText(),/Outputs with ranges\s+12/);assert.match(await page.locator('#sat-index-metrics').innerText(),/Retained historical ranges\s+7–10/);assert.match(await page.locator('#sat-index-savepoints').innerText(),/Saved heights: 0/);
  assert.deepEqual(JSON.parse(await page.locator('.timeline-track[data-index="txio-sat-ranges"] .timeline-lane').getAttribute('data-coverage')),[{from:10,to:10}]);assert.equal(await page.locator('#sat-index-primary').isVisible(),false,'Saved state has no separate execution path');
  assert.equal(calls.filter(c=>/\/(?:build|queue|live|discover-sat)$/.test(c.path)).length,0);assert.equal(await page.getByRole('heading',{name:'Requirements',exact:true}).count(),1);
  await page.setViewportSize({width:390,height:844});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);if(out)await page.screenshot({path:path.join(out,'sat-index-narrow.png'),fullPage:true});
  assert.deepEqual(errors,[]);console.log('Index workspace browser PASS: bounded records and poll cadence, unknown identity without tracing, known sat/ordinal zero, new-record highlights, Sat ranges under Ordinals with exact metrics/savepoints and separate coverage, global-only execution, Requirements and narrow layout.');
 }finally{await browser.close();await new Promise(r=>server.close(r))}
}
run().catch(e=>{console.error(e);process.exitCode=1});
