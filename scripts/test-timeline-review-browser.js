'use strict';
// Shipped timeline assets with isolated scheduling and parent-count fixtures.
// No user profile, Bitcoin provider, peer or index store is contacted.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const http = require('node:http');
const root = path.resolve(__dirname, '..');
const outputArg = process.argv.indexOf('--out'), output = outputArg < 0 ? null : path.resolve(process.argv[outputArg+1]);
if (output) fs.mkdirSync(output, {recursive:true});
const pw = (() => { try { return require('playwright'); } catch { return require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')); } })();
const browserPath = [process.env.GATEWAY_TEST_BROWSER, pw.chromium.executablePath(), ...['ProgramFiles(x86)', 'ProgramFiles', 'LOCALAPPDATA'].flatMap(key => process.env[key] ? [path.join(process.env[key], 'Microsoft/Edge/Application/msedge.exe'), path.join(process.env[key], 'Google/Chrome/Application/chrome.exe')] : [])].find(file => file && fs.existsSync(file));
if (!browserPath) throw Error('An existing Chromium browser is required; this test never downloads one.');
const html = `<!doctype html><html data-theme="light"><head><meta charset="utf-8"><link rel="stylesheet" href="/shell/style.css"><link rel="stylesheet" href="/shell/index-timeline.css"></head><body class="indexes-workspace embedded"><main><section id="index-timeline"></section></main><script src="/shell/index-cards.js"></script><script src="/shell/index-transport.js"></script><script src="/shell/index-timeline.js"></script><script src="/shell/index-workspace.js"></script><script>
window.fixtureCalls=[];window.fixtureEntities=[];window.fixtureNotifications=[];
const defs=[{id:'headers',name:'Bitcoin headers',buildable:false},{id:'blocks',name:'Raw blocks',buildable:true},{id:'tx-locator',name:'Transaction Index',buildable:true},{id:'txo-spender',name:'TXIO',buildable:true},{id:'utxo-state',name:'UTXO set',buildable:true},{id:'sat-state',name:'Sat ranges',buildable:true},{id:'inscriptions',name:'Inscriptions',buildable:true}].map(d=>({...d,start_height:0,dependencies:[],rules:[],version:1,network:'bitcoin-mainnet'}));
const fixtureState={definitions:defs,instances:[],providers:[],live:[],jobs:[],job:{},run:{schema:1,configured:false,prepared:{consumers:[]},run:null},timeline:{tip_height:999999,target_height:999999,tracks:[{id:'headers',coverage:[{from:0,to:999999}]},{id:'blocks',coverage:[]}]}};
window.fixtureState=fixtureState;
function metadata(value){return {...value,block_hash:'a'.repeat(64),count:value.kind==='block'?20:value.kind==='transaction'?3:[5000000000,0,7][value.outputIndex],entries:[]};}
window.timeline=GatewayIndexTimeline.mount({document,root:document.getElementById('index-timeline'),select:id=>timeline.select(id),notify:(text,error)=>fixtureNotifications.push({text,error}),onFocus:()=>{},onEntity:value=>{fixtureEntities.push(value);timeline.acceptResource(value,metadata(value.kind==='satpoint'?{...value,kind:'output'}:value));},loadHierarchy:async value=>metadata(value),api:async(action,body)=>{
 fixtureCalls.push({action,body:JSON.parse(JSON.stringify(body??null))});
 if(action==='run/prepare'){fixtureState.run.prepared=body;fixtureState.run.configured=true;return fixtureState.run;}
 if(action==='run/plan')return {ready:true,plan_id:'fixture-reviewed-plan',target_height:body.out??999999,request:body,consumers:body.consumers.filter(c=>c.armed).map(c=>({index:c.index,state:'ready',reason:'Verified fixture source',dependencies:[]})),notes:['No live provider is contacted by this browser fixture.']};
 if(action==='run/start'){fixtureState.run.run={id:'fixture-run',state:'running',request:body.request,consumers:body.request.consumers.filter(c=>c.armed).map(c=>({index:c.index,state:'running',height:0}))};return fixtureState.run;}
 if(action==='run/control'){fixtureState.run.run.state=body.action==='pause'?'paused':body.action==='cancel'?'cancelled':'running';return fixtureState.run;}
 throw Error('Unexpected execution boundary '+action);
},refresh:async()=>timeline.render(fixtureState)});
timeline.render(fixtureState);timeline.health(true);timeline.select('blocks');
const inspector=document.getElementById('timeline-inspector'),panel=document.createElement('div');panel.className='timeline-inspector-panel';const text=document.createElement('p');text.textContent='Read-only selection details remain available above the compact timeline.';panel.append(text);while(inspector.firstChild)panel.append(inspector.firstChild);inspector.append(panel);GatewayIndexWorkspace.mountLayout(document.getElementById('index-timeline'));
</script></body></html>`;

async function main() {
  const server = http.createServer((req, res) => {
    if (req.url === '/') { res.setHeader('Content-Type', 'text/html'); res.end(html); return; }
    if (req.url === '/favicon.ico') { res.writeHead(204); res.end(); return; }
    const file = path.resolve(root, 'ui', '.' + new URL(req.url, 'http://fixture').pathname);
    if (!file.startsWith(path.resolve(root, 'ui/shell') + path.sep) || !fs.existsSync(file)) { res.writeHead(404); res.end(); return; }
    res.setHeader('Content-Type', file.endsWith('.js') ? 'application/javascript' : 'text/css'); res.end(fs.readFileSync(file));
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  let browser;
  try {
    browser = await pw.chromium.launch({headless:true, executablePath:browserPath});
    const page = await browser.newPage({viewport:{width:1440, height:1000}, hasTouch:true, reducedMotion:'reduce'});
    const errors = []; page.on('pageerror', error => errors.push(error.message));
    await page.goto('http://127.0.0.1:' + server.address().port);
    const capture = name => output ? page.screenshot({path:path.join(output,name+'.png')}) : Promise.resolve();
    const geometries=[];
    await page.locator('#timeline-compact-scrubber').waitFor({state:'visible'});
    for (const id of ['timeline-pan-left', 'timeline-pan-right', 'timeline-refresh', 'timeline-expand']) assert.equal(await page.locator('#' + id).count(), 0, id + ' is not a second navigation control');
    assert.equal(await page.locator('#timeline-control-bar,.timeline-control-bar').count(), 1, 'One compact control bar');
    assert.equal(await page.locator('#timeline-transport-slot #timeline-transport').count(), 1, 'Shared transport occupies its intended slot');
    for (const id of ['timeline-run-start','timeline-mark-in','timeline-mark-out','timeline-range-handles','timeline-clear-range']) {
      const button = page.locator('#'+id);
      assert((await button.getAttribute('aria-label'))?.length > 3, id+' has a descriptive accessible label');
      assert((await button.getAttribute('title'))?.length > 3, id+' explains its action on hover');
      assert.equal((await button.innerText()).trim(), '', id+' uses a compact symbol instead of a text-heavy label');
    }
    const pull = page.locator('#timeline-collapse'), pullIdentity = await pull.elementHandle();
    async function layout(label) {
      const geometry = await page.evaluate(() => {
        const editor = document.querySelector('.timeline-editor'), e = editor.getBoundingClientRect(), button = document.querySelector('#timeline-collapse').getBoundingClientRect();
        const rows = [...editor.children].map(node => ({node, rect:node.getBoundingClientRect(), style:getComputedStyle(node)})).filter(({rect, style}) => rect.width > 0 && rect.height > 0 && style.display !== 'none' && style.visibility !== 'hidden' && !['absolute', 'fixed'].includes(style.position));
        const ordered=rows.map(({rect})=>rect).sort((a,b)=>a.top-b.top);
        return {viewport:innerWidth, pageWidth:document.documentElement.scrollWidth, editorWidth:editor.clientWidth, scrollWidth:editor.scrollWidth, height:e.height, bottomGap:e.bottom-Math.max(...rows.map(({rect}) => rect.bottom)), internalGap:Math.max(0,...ordered.slice(1).map((r,i)=>r.top-ordered[i].bottom)), centerError:Math.abs((button.left+button.right-e.left-e.right)/2), upperHeight:document.querySelector('.timeline-upper-workspace').getBoundingClientRect().height};
      });
      geometries.push({label,...geometry});
      assert(geometry.pageWidth <= geometry.viewport + 1, label + ' page has no horizontal overflow: ' + JSON.stringify(geometry));
      assert(geometry.scrollWidth <= geometry.editorWidth + 1, label + ' timeline has no horizontal overflow: ' + JSON.stringify(geometry));
      assert(geometry.bottomGap <= 12, label + ' compact controls do not reserve an empty lower region: ' + JSON.stringify(geometry));
      assert(geometry.centerError <= 2, label + ' shared pull-tab is centered: ' + JSON.stringify(geometry));
      assert(geometry.upperHeight >= 120, label + ' resource details retain usable space');
      if (await pull.getAttribute('aria-expanded') === 'false') { assert(geometry.height <= 240, label + ' collapsed editor fits its visible controls: ' + JSON.stringify(geometry)); assert(geometry.internalGap <= 12, label+' collapsed controls have no unexplained internal spacer: '+JSON.stringify(geometry)); }
    }
    await layout('Desktop collapsed');
    await capture('desktop-collapsed');
    await pull.click(); assert.equal(await pull.getAttribute('aria-expanded'), 'true');
    assert.equal(await pull.evaluate((node, original) => node === original, pullIdentity), true, 'The same control expands and collapses');
    const handles = page.locator('#timeline-ruler .timeline-global-handle');
    for (const [width,from,to] of [[1440,20,80],[320,500000,500000],[320,999980,999999]]) {
      await page.setViewportSize({width,height:width===320?640:1000});
      await page.evaluate(([a,b])=>timeline.setGlobalRange(a,b),[from,to]);
      await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
      const targets = await handles.evaluateAll(nodes=>nodes.map(node=>{
        const r=node.getBoundingClientRect(), x=r.left+r.width/2, y=r.top+r.height/2;
        return {x,y,left:r.left,right:r.right,hit:document.elementFromPoint(x,y)?.dataset.edge};
      }));
      // Switching a fitted desktop workspace to touch width wraps the
      // toolbar. The last row must remain reachable without a manual resize.
      const tracks=page.locator('#timeline-track-viewport');
      const geometry=await tracks.evaluate(n=>({available:n.clientHeight,required:n.querySelector('.timeline-add-track-row').offsetHeight}));
      assert(geometry.available>=geometry.required-1,JSON.stringify({width,geometry}));
      const rangeText=page.locator('.timeline-range-readout');
      assert.equal(await rangeText.count(),1,'Expanded timeline needs visible range values');
      assert.equal(await rangeText.innerText(),'In Block '+from.toLocaleString('en-US')+' · Out Block '+to.toLocaleString('en-US'));
      assert(await rangeText.evaluate(n=>{
        const r=n.getBoundingClientRect();
        return r.width>0&&r.left>=0&&r.right<=innerWidth&&n.scrollWidth<=n.clientWidth+1;
      }),'Range must fit the toolbar');
      if(output)await page.locator('.timeline-editor').screenshot({path:path.join(output,'range-'+width+'-'+from+'.png')});
      assert(targets.every(t=>t.right-t.left>=24),'Keep both handles at least 24 px wide');
      assert.deepEqual(targets.map(t=>t.hit),['in','out'],JSON.stringify(targets));
      assert(targets[0].right<=targets[1].left+.01,'Hit targets are disjoint');
      if (width===320) {
        await page.locator('#timeline-add-index').tap({timeout:2000});
        await page.getByRole('dialog',{name:'Add to timeline'}).waitFor();
        await page.keyboard.press('Escape');
        await handles.first().tap();
        await handles.last().tap();
      } else {
        for(const [index,label,value] of [[0,'In',from],[1,'Out',to]]){
          const slider=handles.nth(index);
          assert.equal(await slider.getAttribute('aria-label'),label+' point');
          assert.equal(await slider.getAttribute('aria-valuetext'),'Block '+value);
          assert((await slider.getAttribute('title')).includes('Block '+value));
        }
        const gestures=await handles.last().evaluate(async handle=>{
          const ruler=handle.closest('#timeline-ruler');
          const send=(target,type,pointerId,clientX)=>target.dispatchEvent(new PointerEvent(type,{pointerId,clientX,bubbles:true,isPrimary:true,button:0}));
          const saves=()=>fixtureCalls.filter(c=>c.action==='run/prepare').length;
          const before=saves(),height=()=>timeline.getGlobalMarks().out.height;
          send(handle,'pointerdown',31,100);
          send(ruler,'pointermove',31,105);
          const moved=height();
          send(ruler,'pointercancel',53,105);
          const unrelated=height();
          send(ruler,'pointercancel',31,105);
          const cancelled=height();
          send(handle,'pointerdown',32,100);
          send(ruler,'pointerup',32,100);
          send(handle,'pointerdown',33,100);
          send(ruler,'pointermove',33,104);
          send(ruler,'lostpointercapture',33,104);
          const lost=height();
          await new Promise(resolve=>setTimeout(resolve,0));
          return {moved,unrelated,cancelled,lost,extra:saves()-before};
        });
        assert(gestures.moved>to);
        assert.equal(gestures.unrelated,gestures.moved,'Another pointer cannot undo this drag');
        assert.equal(gestures.cancelled,to);
        assert.equal(gestures.lost,to);
        assert.equal(gestures.extra,0,'Cancelled drags and simple presses must not save');
        const {x,y}=targets[1];
        await page.mouse.move(x,y); await page.mouse.down(); await page.mouse.move(x,y+2); await page.mouse.up();
        assert.equal(await handles.last().getAttribute('aria-valuenow'),String(to),'Vertical motion preserves the exact Out');
        const rulerWidth=await page.locator('#timeline-ruler').evaluate(node=>node.getBoundingClientRect().width);
        await page.mouse.move(x,y); await page.mouse.down(); await page.mouse.move(x+3,y); await page.mouse.up();
        assert.equal(await handles.last().getAttribute('aria-valuenow'),String(to+Math.round(3000000/rulerWidth)));
        await page.evaluate(()=>timeline.setGlobalRange(20,80));
        await handles.first().focus(); await page.keyboard.press('ArrowRight');
        assert.equal(await handles.first().getAttribute('aria-valuenow'),String(from+1));
        const beforeClear=await page.evaluate(()=>timeline.getPlayhead());
        await handles.first().click({button:'right'});
        assert.equal(await page.evaluate(()=>timeline.getPlayhead()),beforeClear,'Clearing a range endpoint never scrubs the ruler');
        assert.equal(await handles.count(),1);
        assert.equal(await rangeText.innerText(),'Out Block 80');
      }
      assert.equal(await handles.last().getAttribute('aria-valuenow'),String(to));
    }
    await page.setViewportSize({width:1440,height:1000});
    await page.locator('#timeline-clear-range').click();
    assert(await page.locator('.timeline-range-readout').isHidden());
    assert.deepEqual(errors, []);
    if (process.argv.includes('--handles-only')) {
      console.log('Timeline handles PASS at 1440 and 320 px, including equal endpoints, chain tip, mouse drag, keyboard and touch.');
      return;
    }
    const txio=page.locator('.timeline-group[data-group=txio]'),txToggle=page.locator('#timeline-group-txio'),locatorRow=page.locator('.timeline-track[data-index=tx-locator]');
    assert.equal(await txToggle.getAttribute('aria-expanded'),'false');assert.equal(await txio.locator('.timeline-track:visible').count(),0,'Closed category hides all children');await txToggle.click();assert.equal(await txio.locator('.timeline-track:visible').count(),5);assert.equal(await page.locator('.timeline-track-expand').count(),0,'There is no individual expansion action');
    await locatorRow.locator('.timeline-track-select').click();assert.equal(await txio.locator('.timeline-child-minis>.timeline-track').count(),5);assert.equal(await page.locator('.timeline-tracks>.timeline-track[data-group=txio]').count(),0,'Label selection retains the one mini presentation');assert.deepEqual(await txio.locator('.timeline-child-minis>.timeline-track').evaluateAll(nodes=>nodes.map(n=>n.dataset.index)),['tx-locator','txio-links','txio-values','txio-scripts','utxo-state']);await txToggle.click();assert.equal(await txio.locator('.timeline-track:visible').count(),0);await txToggle.click();await capture('desktop-categories');
    await page.locator('#timeline-group-blocks').click();await page.locator('.timeline-track[data-index=blocks] .timeline-track-select').click();await page.locator('.timeline-track[data-index=blocks] button[data-switch=arm]').click();await locatorRow.locator('.timeline-track-select').click();await locatorRow.locator('button[data-switch=arm]').click();
    await pull.click(); assert.equal(await pull.getAttribute('aria-expanded'), 'false');
    await page.evaluate(()=>timeline.setGlobalRange(20,80));
    await page.getByRole('button',{name:'Start indexing',exact:true}).click();
    await page.getByRole('dialog',{name:'Choose where indexing starts'}).getByRole('button',{name:'Start at Block 20'}).click();
    await pull.click();await page.getByRole('button',{name:'Stop indexing',exact:true}).waitFor();
    const finite = await page.evaluate(() => fixtureCalls.filter(c=>c.action==='run/start').at(-1).body.request);
    assert.deepEqual(finite.consumers.filter(c=>c.armed).map(c=>[c.index,c.live]), [['blocks',false],['tx-locator',false]], 'Reviewed Start admits a finite pass for the selected consumers');
    assert.equal((await page.evaluate(() => fixtureCalls)).some(c=>c.action==='run/plan'),true,'Reviewed Start obtains current planner facts before admission');
    assert.equal(await page.locator('#timeline-run-review').count(),0,'Status is an inline panel, never an indexing overlay');
    assert.equal(await page.locator('#timeline-run-record').count(),0,'Live is controlled per track, with one shared Play');
    await page.getByRole('button',{name:'Stop indexing',exact:true}).click();
    await page.locator('.timeline-track[data-index=blocks] [data-control=live]').click();await pull.click();
    await page.getByRole('button',{name:'Start indexing',exact:true}).click();
    await page.getByRole('dialog',{name:'Choose where indexing starts'}).getByRole('button',{name:'Start at Block 20'}).click();
    await pull.click();await page.getByRole('button',{name:'Stop indexing',exact:true}).waitFor();
    const mixed = await page.evaluate(() => fixtureCalls.filter(c=>c.action==='run/start').at(-1).body.request);
    assert.deepEqual(mixed.consumers.filter(c=>c.armed).map(c=>[c.index,c.live]), [['blocks',true],['tx-locator',false]], 'Play preserves mixed Live and finite choices');
    assert.equal(mixed.in,20);assert.equal(mixed.out,80,'Live keeps hard Out');
    assert.equal((await page.evaluate(() => fixtureCalls)).filter(c=>c.action==='run/start').length,2);
    await page.getByRole('button',{name:'Stop indexing',exact:true}).click();
    await pull.click();
    const startsBeforeNavigation = 2;

    // Read the actual visible ruler ticks. The expected destination does not
    // recompute or import the implementation's spacing algorithm.
    async function visibleNotches() { return page.locator('.timeline-ruler-tick').evaluateAll(nodes => [...new Set(nodes.filter(n => n.getBoundingClientRect().width > 0).map(n => Number(n.dataset.height)))].sort((a,b) => a-b)); }
    const notches = await visibleNotches(); assert(notches.length >= 4, 'A useful rendered ruler is available');
    const middle = Math.floor(notches.length / 2), left = notches[middle-1], right = notches[middle];
    await page.evaluate(position => timeline.focus(position, true), left+1);
    await page.getByRole('button',{name:'Next ruler notch',exact:true}).click();
    assert.equal(await page.evaluate(() => timeline.getNavigationState().position), right, 'Skip forward lands on the next visible ruler notch');
    await page.getByRole('button',{name:'Previous ruler notch',exact:true}).click();
    assert.equal(await page.evaluate(() => timeline.getNavigationState().position), left, 'Skip backward lands on the previous visible ruler notch');
    await page.locator('#timeline-compact-scrubber').focus(); await page.keyboard.press('Shift+ArrowRight');
    assert.equal(await page.evaluate(() => timeline.getNavigationState().position), right, 'Shift+Arrow uses the same ruler skip');
    const special = await page.locator('.timeline-ruler-tick.halving,.timeline-ruler-tick.difficulty').evaluateAll(nodes => nodes.map(n => Number(n.dataset.height)).filter(n => n > 0));
    if (special.length) { await page.evaluate(position => { timeline.focus(position-1, true); timeline.skipNotch(1); }, special[0]); assert.equal(await page.evaluate(() => timeline.getNavigationState().position), special[0], 'Special Bitcoin boundary ticks are navigation notches too'); }

    // Handles must create useful typed marks without requiring an existing
    // selection. Their exact values vary with the visible parent and zoom.
    async function createMarks(kind) {
      await pull.click();
      if (!await page.locator('#timeline-clear-range').isDisabled()) await page.locator('#timeline-clear-range').click();
      assert.deepEqual(await page.evaluate(() => timeline.getGlobalMarks()), {in:null, out:null});
      await page.locator('#timeline-range-handles').click();
      const value = await page.evaluate(() => ({marks:timeline.getGlobalMarks(), view:timeline.getView(), nav:timeline.getNavigationState()}));
      const position = point => kind === 'block' ? point.height : kind === 'transaction' ? point.txIndex : kind === 'output' ? point.outputIndex : point.satOffset;
      assert(value.marks.in && value.marks.out, kind + ' Handles creates both global points');
      assert(position(value.marks.in) >= value.view.from && position(value.marks.out) <= value.view.to, kind + ' marks are inside the visible bounds');
      assert(position(value.marks.in) < position(value.marks.out), kind + ' handles are separated and ordered');
      const span=value.view.to-value.view.from,tolerance=1/span+.02;
      assert(Math.abs((position(value.marks.in)-value.view.from)/span-.2)<=tolerance&&Math.abs((position(value.marks.out)-value.view.from)/span-.8)<=tolerance,kind+' handles leave useful room near each end of the visible range');
      assert.equal(value.marks.in.kind, kind); assert.equal(value.marks.out.kind, kind);
      if (kind !== 'block') { assert.equal(value.marks.in.height, 42); assert.equal(value.marks.out.height, 42); }
      assert.equal(await page.locator('#timeline-ruler .timeline-global-handle').count(), 2, kind + ' exposes two draggable handles');
      assert.equal((await page.evaluate(() => fixtureCalls)).filter(c => c.action === 'run/start').length, startsBeforeNavigation, 'Creating handles starts no indexing');
      await pull.click();
      return value.marks;
    }
    await createMarks('block');
    await page.evaluate(() => { timeline.returnParent(-1); timeline.focus(42,true); timeline.zoomIntoFocus(); });
    await pull.click();await page.locator('#timeline-clear-range').click(); await page.locator('#timeline-range-handles').click();await pull.click();
    assert.deepEqual(await page.evaluate(()=>timeline.getGlobalMarks()),{in:null,out:null},'A single visible position does not fabricate two distinct handles');
    assert.match((await page.evaluate(()=>fixtureNotifications)).at(-1).text,/two separate positions|zoom out/i,'An unavailable handle range is explained');
    await page.evaluate(() => { timeline.returnParent(-1); timeline.focus(42,true); timeline.zoomIntoFocus(); timeline.zoomIntoFocus(); });
    await page.waitForFunction(() => timeline.getHierarchy().length === 1); await createMarks('transaction');
    await page.locator('#timeline-compact-scrubber').focus(); await page.keyboard.press('Home'); await page.keyboard.press('Enter'); await page.keyboard.press('Enter');
    await page.waitForFunction(() => timeline.getHierarchy().length === 2); await createMarks('output');
    await page.locator('#timeline-compact-scrubber').focus(); await page.keyboard.press('Home'); await page.keyboard.press('Enter'); await page.keyboard.press('Enter');
    await page.waitForFunction(() => timeline.getHierarchy().length === 3); const satMarks = await createMarks('satpoint');
    assert.equal(satMarks.in.txIndex, 0); assert.equal(satMarks.in.outputIndex, 0); assert(satMarks.out.satOffset > 1000000, 'Five-billion-sat parent uses exact output-relative offsets');
    const satNotches = await visibleNotches(); assert(satNotches.length >= 3);
    await page.evaluate(position => { timeline.step(position-timeline.getNavigationState().position); timeline.skipNotch(1); }, satNotches[1]-1);
    assert.equal(await page.evaluate(() => timeline.getNavigationState().position), satNotches[1], 'Deep skip uses Sat ruler units');
    await page.evaluate(() => { timeline.step(4999999999-timeline.getNavigationState().position); timeline.skipNotch(1); });
    assert.equal(await page.evaluate(() => timeline.getNavigationState().position), 4999999999, 'Skip clamps to the exact final Sat');
    assert.equal(await page.getByRole('button',{name:'Next ruler notch',exact:true}).isDisabled(),true,'Next notch is unavailable at the parent bound');

    // Contextual Skip is one command: index boundaries outside a selected
    // range, visible ruler notches inside it, with actual block context at depth.
    const district='bitmap-districts-'+'4'.repeat(32),parcel='bitmap-parcels-standard-v1-replay-v4',future='bitmap-districts-'+'6'.repeat(32);
    await page.evaluate(({district,parcel,future})=>{const base={buildable:true,start_height:10,dependencies:[],rules:[],version:1,network:'bitcoin-mainnet'};fixtureState.definitions.push({...base,id:district,name:'Saved District'},{...base,id:parcel,name:'Sparse Parcel',kind:'parcel',district_instance:district},{...base,id:future,name:'Future District',start_height:1000005});fixtureState.instances.push({definition:district,checkpoint:{from:120,height:160},coverage:[{from:120,to:125},{from:150,to:160}],verification:'selected_chain',queryable:true});fixtureState.timeline.tracks.push({id:parcel,coverage:[{from:215,to:220},{from:300,to:310}]});timeline.render(fixtureState);timeline.select(district);}, {district,parcel,future});
    const beforeBoundary=await page.evaluate(()=>({marks:timeline.getGlobalMarks(),draft:timeline.getRunDraft(),writes:fixtureCalls.length}));
    const toStart=page.getByRole('button',{name:'Go to index start at block 120',exact:true});
    assert.match(await toStart.getAttribute('title'),/Saved District.*block 120/);
    await toStart.click();
    assert.equal(await page.evaluate(()=>timeline.getPlayhead()),120,'Deep Skip compares block42, not its five-billion Sat offset');
    assert.deepEqual(await page.evaluate(()=>timeline.getHierarchy()),[],'Boundary navigation exits to block level');
    assert(await page.evaluate(()=>{const v=timeline.getView();return v.from<=120&&v.to>=120;}),'Boundary is panned into view');
    const boundaryRequest=await page.evaluate(()=>fixtureEntities.at(-1));assert.deepEqual({kind:boundaryRequest.kind,height:boundaryRequest.height,address:boundaryRequest.address},{kind:'block',height:120,address:'120.bitcoin'},'Only the focused block is requested');assert.equal(boundaryRequest.block_hash,undefined,'No saved-tip hash is invented for the origin block');
    await page.evaluate(()=>timeline.focus(140,true));await page.locator('#timeline-scrollbar-horizontal .timeline-scroll-thumb').dblclick();
    await page.getByRole('button',{name:'Go to indexed range start at block 150',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),150,'Sparse coverage piece boundaries are stops without filling the hole');await page.evaluate(()=>timeline.focus(170,true));
    await page.getByRole('button',{name:'Go to index end at block 160',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),160,'Backward Skip after saved coverage mirrors to its known end');for(const boundary of [150,125,120]){await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Shift+ArrowLeft');assert.equal(await page.evaluate(()=>timeline.getPlayhead()),boundary,'Repeated backward skips encounter each local piece edge and the index origin');}
    await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);},parcel);await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Shift+ArrowRight');assert.equal(await page.evaluate(()=>timeline.getPlayhead()),215,'Keyboard Skip uses the first authenticated sparse block, not a parent or declared minimum');
    await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);},future);assert.equal(await page.getByRole('button',{name:'Go to index start at block 1,000,005',exact:true}).isDisabled(),true);assert.match(await page.getByRole('button',{name:'Go to index start at block 1,000,005',exact:true}).getAttribute('title'),/beyond the selected-chain tip/);await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Shift+ArrowRight');assert.equal(await page.evaluate(()=>timeline.getPlayhead()),42,'Keyboard cannot bypass an unavailable boundary');
    await page.evaluate(id=>{fixtureState.timeline.tip_known=false;timeline.render(fixtureState);timeline.select(id);},district);assert.match(await page.getByRole('button',{name:'Go to index start at block 120',exact:true}).getAttribute('title'),/tip authority is unavailable/);assert.equal(await page.getByRole('button',{name:'Go to index start at block 120',exact:true}).isDisabled(),true);
    await page.evaluate(()=>{fixtureState.timeline.tip_known=true;timeline.render(fixtureState);});await pull.click();await page.locator('#timeline-group-bitmap').click();await pull.click();assert.equal(await page.getByRole('button',{name:'Next ruler notch',exact:true}).count(),1,'Group controls do not inherit an old individual boundary');
    await page.evaluate(id=>{timeline.select(id);timeline.focus(130,true);timeline.zoomIntoFocus();timeline.zoomIntoFocus();},district);await page.waitForFunction(()=>timeline.getHierarchy().length===1);await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===2);await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Home');await page.keyboard.press('Enter');await page.keyboard.press('Enter');await page.waitForFunction(()=>timeline.getHierarchy().length===3);await page.evaluate(id=>timeline.select(id),district);assert.equal(await page.evaluate(()=>timeline.getSkipState(1)),null,'Small output-local Sat offsets inside a valid block range do not snap to a block origin');await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('Shift+ArrowRight');assert.equal((await page.evaluate(()=>timeline.getHierarchy())).at(-1).height,130,'Valid deep-level skipping remains in its containing output');
    await pull.click();if(await txio.getAttribute('aria-expanded')==='false')await txio.click();await page.evaluate(()=>{fixtureState.timeline.tracks.push({id:'txio-links',coverage:[{from:90,to:100}]},{id:'txio-values',coverage:[{from:240,to:250}]},{id:'txio-scripts',coverage:[{from:360,to:370}]});timeline.render(fixtureState);timeline.focus(42,true);});await page.locator('.timeline-track[data-index=txio-values] .timeline-track-select').click();assert.equal(await page.evaluate(()=>timeline.getSkipState(1).height),240,'Composed Values selection retains its own local bounds after the owner callback');await page.getByRole('button',{name:'Go to index start at block 240',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),240);await page.evaluate(()=>{fixtureState.instances.push({definition:'blocks',checkpoint:{from:0,height:0},coverage:[{from:0,to:0}],verification:'selected_chain',queryable:true});timeline.render(fixtureState);timeline.select('blocks');timeline.focus(42,true);});await page.getByRole('button',{name:'Go to index end at block 0',exact:true}).click();assert.equal(await page.evaluate(()=>timeline.getPlayhead()),0,'An authenticated genesis-only saved end remains a valid backward boundary');await pull.click();
    assert.deepEqual(await page.evaluate(()=>timeline.getGlobalMarks()),beforeBoundary.marks,'Contextual skips preserve global marks');assert.deepEqual(await page.evaluate(()=>timeline.getRunDraft()),beforeBoundary.draft,'Contextual skips preserve all Arm/Live/options choices');assert.equal((await page.evaluate(()=>fixtureCalls)).length,beforeBoundary.writes,'Boundary navigation issues no staging, plan or indexing requests');

    await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);},district);await page.locator('#timeline-compact-scrubber').focus();await page.keyboard.press('ArrowRight');assert.equal(await page.evaluate(()=>timeline.getSkipState(1)),null,'Unmodified compact stepping enters neutral navigation');await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);},district);await page.locator('#timeline-compact-scrubber').click({position:{x:5,y:5}});assert.equal(await page.evaluate(()=>timeline.getSkipState(1)),null,'Direct compact scrubbing does not inherit a hidden track boundary');await pull.click();await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);},district);await pull.click();assert.equal(await page.evaluate(()=>timeline.getSkipState(1)),null,'Collapsing tracks returns to the neutral simple timeline');await page.evaluate(id=>{timeline.select(id);timeline.focus(42,true);timeline.render(fixtureState);},district);assert.equal(await page.evaluate(()=>timeline.getSkipState(1).height),120,'Status refresh preserves an explicitly selected index context');await page.evaluate(()=>timeline.select('blocks'));

    await pull.click();
    const help = page.getByLabel('Timeline navigation help', {exact:true});
    await help.click(); assert.equal(await page.locator('.timeline-help').evaluate(n => n.open), true);
    await page.locator('.timeline-inspector-panel').click({position:{x:5,y:5}}); assert.equal(await page.locator('.timeline-help').evaluate(n => n.open), false, 'Clicking outside closes help');
    const hierarchyBeforeHelpEscape=await page.evaluate(()=>timeline.getHierarchy());
    await help.click(); await page.keyboard.press('Escape'); assert.equal(await page.locator('.timeline-help').evaluate(n => n.open), false, 'Escape closes help without changing navigation');
    assert.deepEqual(await page.evaluate(()=>timeline.getHierarchy()),hierarchyBeforeHelpEscape,'Dismissing help does not also ascend the hierarchy');
    await page.setViewportSize({width:390,height:844}); await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))); await layout('Narrow expanded');
    await capture('narrow-expanded-controls');
    await help.click();
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    const helpGeometry = await page.locator('.timeline-instructions').evaluate(n => { const r=n.getBoundingClientRect(); return {left:r.left,right:r.right,top:r.top,bottom:r.bottom,width:innerWidth,height:innerHeight,client:n.clientHeight,scroll:n.scrollHeight,overflow:getComputedStyle(n).overflowY}; });
    assert(helpGeometry.left >= 0 && helpGeometry.right <= helpGeometry.width+1 && helpGeometry.top >= 0 && helpGeometry.bottom <= helpGeometry.height+1, 'Help stays inside the narrow viewport: '+JSON.stringify(helpGeometry));
    assert(['auto','scroll'].includes(helpGeometry.overflow), 'Long help can scroll');
    await capture('narrow-help');
    // Enlarged text exercises the actual overflow path, rather than merely
    // inspecting an overflow:auto declaration while short content happens to fit.
    const beforeHelpScroll=await page.evaluate(()=>timeline.getView());
    await page.locator('.timeline-instructions').evaluate(n=>{n.style.fontSize='22px';n.style.lineHeight='1.6';});
    const longHelp=await page.locator('.timeline-instructions').evaluate(n=>({client:n.clientHeight,scroll:n.scrollHeight}));
    assert(longHelp.scroll>longHelp.client,'Enlarged long help has a bounded scrollable content region');
    await page.locator('.timeline-instructions').hover();await page.mouse.wheel(0,350);await page.waitForTimeout(80);
    assert(await page.locator('.timeline-instructions').evaluate(n=>n.scrollTop>0),'Wheel input scrolls the help content');
    assert.deepEqual(await page.evaluate(()=>timeline.getView()),beforeHelpScroll,'Scrolling help does not zoom or pan the timeline');
    await capture('narrow-help-long');
    await page.keyboard.press('Escape'); await layout('Narrow expanded'); await capture('narrow-expanded'); await pull.click();
    const damagedReason='Saved run controls are damaged; review recovery without changing committed indexes.';
    await page.evaluate(reason=>{fixtureState.run.error=reason;timeline.render(fixtureState);},damagedReason);
    for(const id of ['timeline-run-start']){
      const control=page.locator('#'+id);assert.equal(await control.isDisabled(),true,id+' refuses execution with damaged run controls');
      assert((await control.getAttribute('title')).includes(damagedReason),id+' exposes the specific unavailable reason');
    }
    const statusIcon=page.locator('#timeline-run-status-icon');assert.equal(await statusIcon.isVisible(),false,'Compact browsing hides indexing status');await pull.click();assert.equal(await statusIcon.isVisible(),true,'Damaged controls have a visible status indicator');
    assert((await statusIcon.getAttribute('title')).includes(damagedReason));assert((await statusIcon.getAttribute('aria-label')).includes(damagedReason));
    await statusIcon.focus();assert.equal(await statusIcon.evaluate(n=>n===n.ownerDocument.activeElement),true,'The status explanation is reachable without a pointer');
    assert(await page.locator('#timeline-run-state').evaluate(n=>n.getBoundingClientRect().height<=2),'The accessible status does not duplicate a visible explanatory row');
    await capture('narrow-damaged-status');
    assert.equal((await page.evaluate(()=>fixtureCalls)).filter(c=>c.action==='run/start').length,startsBeforeNavigation,'Rendering damaged state starts no work');
    assert.deepEqual(errors, [], 'No runtime page errors');
    console.log('Timeline review browser PASS: compact controls, one centered expander, responsive geometry, visible-notch skipping, deep typed Handles and bounded dismissible help.');
    if(output)console.log(JSON.stringify({geometries,helpGeometry,output}));
  } finally { await browser?.close(); server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); }
}
main().catch(error => { console.error(error); process.exitCode=1; });
