'use strict';
// Independent discrete-set oracles exercise interval arithmetic, including
// one-block gaps that must survive visual aggregation on very long chains.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const root = path.resolve(__dirname, '..');
const sandbox = {window:{}};
for (const file of ['index-cards.js','index-timeline.js']) {
  vm.runInNewContext(fs.readFileSync(path.join(root,'ui/shell',file),'utf8'),sandbox,{filename:file});
}
const {normalizeRanges,subtractRanges,coveragePartitionRows,previewBoundary,toggleBlock,selectBlock,selectionMarkers,nearestMarker,clampView,coverageBins,trackModel,indexBounds,established,rulerMarks,rulerNotch} = sandbox.window.GatewayIndexTimeline;
const {combineCoverage,bodyEvidence}=sandbox.window.GatewayIndexTimeline;
const {storedBodies}=sandbox.window.GatewayIndexTimeline;
const rawInventory={scope:'gateway_retained_raw',complete:true,state:'complete',ranges:[],total_blocks:0};
const materialized=[{from:0,to:3}];
assert.equal(storedBodies(rawInventory,materialized),'4');
assert.equal(storedBodies(rawInventory),'0');
assert.equal(storedBodies({...rawInventory,ranges:[{from:0,to:0}],total_blocks:1},materialized),'4');
const overlapping={...rawInventory,ranges:[{from:2,to:6},{from:10,to:10}],total_blocks:6};
assert.equal(storedBodies(overlapping,materialized),'8');
assert.equal(storedBodies(overlapping,[...materialized,...overlapping.ranges]),'8');
assert.equal(storedBodies({...overlapping,state:'partial',complete:false},materialized),'at least 8');
assert.equal(storedBodies({...overlapping,state:'stale'},materialized),'at least 4');
assert.equal(storedBodies({...overlapping,scope:'gateway_cache'}),'unknown');
assert.equal(storedBodies(undefined),'unknown');
const plain = value => JSON.parse(JSON.stringify(value));
assert.deepEqual(plain(bodyEvidence({sources:[
  {kind:'local_raw_blocks',id:'gateway_indexed_raw_bodies',complete:false,ranges:[{from:5,to:5}]},
  {kind:'local_raw_blocks',id:'core_mount',complete:true,ranges:[{from:5,to:7},{from:6,to:8}]},
  {kind:'provider_reported',id:'gateway_cache',ranges:[{from:0,to:12}]}
]},[{from:5,to:6},{from:8,to:8},{from:6,to:6}])),[['Saved Raw bodies','At least 1 / 3'],['Mounted Bitcoin files','3 / 3']]);
const valid = range => range && Number.isSafeInteger(range.from) && Number.isSafeInteger(range.to) && range.from >= 0 && range.to >= range.from;
function asSet(ranges) {
  const set = new Set();
  for (const range of ranges.filter(valid)) for (let height=range.from;height<=range.to;height++) set.add(height);
  return [...set].sort((a,b)=>a-b);
}
function exact(ranges) {
  assert(ranges.every(valid),'Output contains only valid inclusive ranges');
  for (let i=1;i<ranges.length;i++) assert(ranges[i].from>ranges[i-1].to+1,'Ranges are sorted, disjoint and fully normalized');
}

assert.deepEqual(plain(normalizeRanges([{from:10,to:12},{from:0,to:3},{from:4,to:6},{from:11,to:15},{from:8,to:8}])),[{from:0,to:6},{from:8,to:8},{from:10,to:15}]);
assert.deepEqual(plain(coveragePartitionRows({sources:[{kind:'committed_records',ranges:[{from:792435,to:792465}],complete:true},{kind:'browse_records',ranges:[{from:792435,to:792497},{from:0,to:0}],complete:true},{kind:'provider_reported',ranges:[{from:0,to:999999}],complete:false}]})),[['Committed run coverage','31 blocks'],['Viewed block facts','64 blocks']],'Overlapping prefix and viewed facts retain their own scopes; provider claims cannot inflate local source partitions');
assert.deepEqual(plain(coveragePartitionRows({sources:[{kind:'browse_records',ranges:[{from:1,to:3},{from:3,to:4}],complete:false},{kind:'browse_records',ranges:[{from:4,to:5}],complete:true}]})),[['Viewed block facts','5 blocks · mapped so far']],'Each source partition counts its own union once and preserves incomplete mapping');
assert.deepEqual(plain(normalizeRanges([null,{}, {from:-1,to:4},{from:2,to:1},{from:0.1,to:2},{from:0,to:Infinity},{from:'0',to:2},{from:0,to:0}])),[{from:0,to:0}], 'Malformed coverage cannot turn into fictional coverage');
assert.deepEqual(plain(subtractRanges([{from:0,to:10}], [{from:0,to:0},{from:3,to:5},{from:10,to:10}])),[{from:1,to:2},{from:6,to:9}]);
assert.deepEqual(plain(subtractRanges([{from:5,to:5}], [{from:5,to:5}])),[],'A one-block gap removes that exact block');
assert.deepEqual(plain(subtractRanges([{from:4,to:8}], [{from:0,to:20}])),[]);
const previewDef={id:'inscriptions',network:'bitcoin-mainnet',start_height:767430};
const previewSnapshot={instances:[{definition:'inscriptions',verification:'selected_chain',checkpoint:{height:767480}}],timeline:{tracks:[{id:'inscriptions',potential_from:767430,coverage:[{from:767435,to:767450},{from:767460,to:767470}],gaps:[]}]}};
assert.equal(previewBoundary(previewDef,previewSnapshot,700000),767430,'Pointer before the baked-in origin previews the origin');
assert.equal(previewBoundary(previewDef,previewSnapshot,800000),767470,'Preview end uses saved coverage, never a later checkpoint or staged progress');
assert.equal(previewBoundary(previewDef,{...previewSnapshot,instances:[{definition:'inscriptions',verification:'stale_reorg'}]},800000),800000,'Stale coverage cannot establish a saved boundary');
assert.equal(previewBoundary(previewDef,{timeline:{tracks:[]}},800000),800000,'No saved coverage does not invent a saved end');
assert.deepEqual(plain(toggleBlock([{from:10,to:20}],15)),[{from:10,to:14},{from:16,to:20}],'Ctrl deselection of an interior block creates a true one-block hole');
assert.deepEqual(plain(toggleBlock(toggleBlock([{from:10,to:20}],15),15)),[{from:10,to:20}],'Adding the excluded block rejoins adjacent ranges');
assert.deepEqual(plain(toggleBlock([{from:10,to:20}],30)),[{from:10,to:20},{from:30,to:30}],'Ctrl adding a distant block never fills the intervening gap');
assert.deepEqual(plain(selectBlock([],40,12,{extend:true})),{ranges:[{from:12,to:40}],anchor:40},'Shift ranges are inclusive and work in either direction');
assert.deepEqual(plain(selectBlock([{from:1,to:4}],12,20,{extend:true,toggle:true})),{ranges:[{from:1,to:4},{from:12,to:20}],anchor:12},'Ctrl Shift retains discontiguous earlier selections');
assert.deepEqual(plain(selectBlock([],null,0,{extend:true})),{ranges:[{from:0,to:0}],anchor:0},'Shift without an anchor selects the clicked block, including genesis');
assert.deepEqual(plain(selectBlock([{from:1,to:4}],2,Infinity,{extend:true})),{ranges:[{from:1,to:4}],anchor:2},'Invalid clicks cannot corrupt an existing selection');
assert.deepEqual(plain(selectionMarkers([{from:4,to:8},{from:15,to:15}])),[{range:0,edge:'in',height:4},{range:0,edge:'out',height:8},{range:1,edge:'single',height:15}],'Each range has two endpoints while a single block has one marker');
assert.deepEqual(plain(nearestMarker([{from:10,to:14},{from:20,to:21}],{height:21,edge:'out'})),{range:1,edge:'out',height:21},'Keyboard focus finds exact endpoint identity after redraw');
assert.deepEqual(plain(nearestMarker([{from:10,to:14}],{height:11,edge:'out'})),{range:0,edge:'out',height:14},'A moved endpoint merged into another range keeps the same endpoint role on the merged range');
assert.deepEqual(plain(nearestMarker([{from:11,to:14}],{height:11,edge:'single'})),{range:0,edge:'in',height:11},'A single block merged with adjacent coverage retains focus at its unchanged boundary height');
assert.deepEqual(plain(nearestMarker([{from:11,to:11}],{height:11,edge:'in'})),{range:0,edge:'single',height:11},'A range shrunk to one block retains focus on its compact marker');
assert.equal(nearestMarker([],{height:11,edge:'in'}),null,'Empty selections have no marker to focus');
assert.deepEqual(plain(normalizeRanges([{from:999999,to:999999},{from:1000001,to:1000001}])),[{from:999999,to:999999},{from:1000001,to:1000001}], 'Single-block gaps survive normalization at long-chain scale');
assert.deepEqual(plain(clampView({from:900,to:1100},999)),{from:799,to:999},'Panning through the tip preserves span while bounding it');
assert.deepEqual(plain(clampView({from:50,to:200},99)),{from:0,to:99},'A view wider than the chain is clamped to the full extent');
assert.deepEqual(plain(clampView({from:0,to:0},0)),{from:0,to:0},'Genesis-only viewport remains inclusive and nonempty');
assert.deepEqual(plain(clampView({from:5,to:2},99)),{from:5,to:5},'A reversed request cannot create a negative viewport span');

let seed=0x071cafe;
function random(limit) {seed=(Math.imul(seed,1664525)+1013904223)>>>0;return seed%limit;}
for (let sample=0;sample<300;sample++) {
  const input=Array.from({length:random(16)},()=>{const from=random(120);return{from,to:from+random(10)}});
  const holes=Array.from({length:random(10)},()=>{const from=random(120);return{from,to:from+random(10)}});
  const before=JSON.stringify({input,holes});
  const normalized=plain(normalizeRanges(input));
  exact(normalized);
  assert.deepEqual(asSet(normalized),asSet(input),'Normalization preserves exactly the enumerated covered heights');
  assert.deepEqual(plain(normalizeRanges(normalized)),normalized,'Normalization is idempotent');
  const result=plain(subtractRanges(input,holes)),removed=new Set(asSet(holes));
  exact(result);
  assert.deepEqual(asSet(result),asSet(input).filter(height=>!removed.has(height)),'Subtraction matches an independently enumerated set difference');
  assert.equal(JSON.stringify({input,holes}),before,'Helpers must never modify server evidence');
  const click=random(130),beforeSet=new Set(asSet(input)),toggled=plain(toggleBlock(input,click));
  if(beforeSet.has(click))beforeSet.delete(click);else beforeSet.add(click);
  exact(toggled);
  assert.deepEqual(asSet(toggled),[...beforeSet].sort((a,b)=>a-b),'Ctrl toggle matches the independently enumerated set operation');
  assert.deepEqual(plain(toggleBlock(toggled,click)),normalized,'Toggling the same block twice restores the exact previous selection');
  const view={from:random(40),to:80+random(40)},pixels=1+random(24),bins=plain(coverageBins(input,view,pixels));
  const expected=asSet(input).filter(height=>height>=view.from&&height<=view.to);
  assert.equal(bins.reduce((total,bin)=>total+bin.count,0),expected.length,'Viewport aggregation counts only distinct covered blocks inside the viewport');
  for (const bin of bins) {
    assert.equal(bin.total,bin.to-bin.from+1,'Pixel occupancy denominator matches its exact inclusive height interval');
    assert.equal(bin.count,expected.filter(height=>height>=bin.from&&height<=bin.to).length,'Each pixel retains its independently counted occupied heights');
  }
}

const sparse = [{from:0,to:9},{from:499990,to:499999},{from:500003,to:500010},{from:999990,to:999999}];
const longBins=plain(coverageBins(sparse,{from:0,to:999999},600));
assert(longBins.length<=600,'A million-height view is bounded by pixels, not block count');
assert.equal(longBins.reduce((count,bin)=>count+bin.count,0),38,'Pixel aggregation preserves the exact occupied block count');
assert(longBins.some(bin=>bin.count<bin.total),'Subpixel gaps must remain represented as partial occupancy');
for (const bin of longBins) {
  assert(bin.x>=0&&bin.width>0&&bin.x+bin.width<=600,'Bins stay inside the supplied viewport width');
  assert(bin.count>0&&bin.count<=bin.total,'No pixel may be more than fully covered');
}
const detailBins=plain(coverageBins([{from:0,to:3},{from:5,to:9}],{from:0,to:9},10));
assert.equal(detailBins.reduce((count,bin)=>count+bin.count,0),9,'At block resolution the hole remains exactly one block wide');
assert.equal(detailBins.some(bin=>bin.from<=4&&bin.to>=4&&bin.count===bin.total),false,'A missing block cannot be painted as full coverage');
assert.deepEqual(plain(coverageBins([],{from:0,to:999999},600)),[]);

const blocks={id:'blocks',name:'Bitcoin blocks',buildable:true,start_height:0};
const misleading={definitions:[blocks],instances:[{definition:'blocks',checkpoint:{from:0,height:999999},coverage:[{from:0,to:999999}],retention:'ephemeral'}],providers:[{id:'blocks',queryable:true,coverage:[{from:0,to:999999}]}],live:[{index:'blocks',on:true,enabled:true}],job:{index:'blocks',state:'complete',from:0,to:999999,height:999999}};
assert.deepEqual(plain(trackModel(blocks,misleading).coverage),[],'Blocks need explicit local availability evidence; processing checkpoints/providers/jobs never supply it');
const snapshot={...misleading,timeline:{tip_height:999999,target_height:999999,tracks:[{id:'blocks',coverage:[{from:10,to:20}],gaps:[{from:14,to:16}]}]}};
assert.deepEqual(plain(trackModel(blocks,snapshot).coverage),[{from:10,to:13},{from:17,to:20}]);
const derived={id:'test-derived',name:'Derived test',buildable:true,start_height:0};
assert.deepEqual(plain(trackModel(derived,{instances:[{definition:derived.id,coverage:[{from:10,to:20}],gaps:[{from:11,to:15}]}]}).coverage),[{from:10,to:10},{from:16,to:20}],'Derived committed coverage retains its own explicit gaps');
assert.deepEqual(plain(trackModel(derived,{instances:[{definition:derived.id,checkpoint:{from:0,height:999999}}]}).coverage),[],'A checkpoint height alone never establishes an entire range');
for(const verification of ['stale_reorg','anchor_unavailable'])assert.deepEqual(plain(trackModel(derived,{instances:[{definition:derived.id,coverage:[{from:0,to:10}],verification}]}).coverage),[],'Unverified chain evidence cannot establish current fallback coverage');

assert.equal(trackModel(blocks,{timeline:{tracks:[{id:'blocks',potential_from:800000}]}}).potentialFrom,800000,'A valid projected boundary takes precedence over the definition start');
assert.equal(trackModel(blocks,{}).potentialFrom,0,'The whole-chain Blocks ghost still begins at genesis');

assert.equal(established({id:'headers'},{}),true,'Headers is always the foundational track');
assert.equal(established(blocks,{providers:[{id:'blocks',coverage:[{from:0,to:100}]}]}),false,'An external provider alone does not add a track');
assert.equal(established({...blocks,locked:true},misleading),false,'Saved jobs or data cannot unlock a track');
assert.equal(established(blocks,{live:[{index:'blocks',on:false,enabled:false}]}),false,'Default inactive policy is not an added index');
assert.equal(established(blocks,{jobs:[{id:'saved',index:'blocks',state:'paused'}]}),true,'Existing work remains reachable');
assert.equal(established(blocks,snapshot),true,'Stored local data appears without being added again');
const fullMarks=plain(rulerMarks({from:0,to:999999},1000));
assert.deepEqual(fullMarks.filter(m=>m.kind==='halving').map(m=>m.height),[210000,420000,630000,840000]);
assert.equal(fullMarks.some(m=>m.kind==='difficulty'),false,'Distant views avoid densely packed difficulty labels');
const closeMarks=plain(rulerMarks({from:839990,to:846100},1000));
assert(closeMarks.some(m=>m.kind==='halving'&&m.height===840000));
assert.deepEqual(closeMarks.filter(m=>m.kind==='difficulty').map(m=>m.height),[840672,842688,844704],'Difficulty periods are independently anchored to genesis, never restarted at a halving');
for(const m of closeMarks) assert(m.height>=839990&&m.height<=846100&&Number.isSafeInteger(m.height),'Landmarks stay in the visible block range');

const halvingView={from:203000,to:217999};
assert.equal(rulerNotch(halvingView,800,210000,-1,999999),207648,'Skip continues past a difficulty label hidden by halving text');
assert.equal(rulerNotch(halvingView,800,210000,1,999999),213696,'Forward skip reaches the next actually visible difficulty notch');
for(const [v,w] of [[halvingView,800],[{from:0,to:999999},1000],[{from:839990,to:846100},1000]]){const ticks=[...new Set(plain(rulerMarks(v,w)).map(m=>m.height))].sort((a,b)=>a-b);for(let i=1;i<ticks.length-1;i++){assert.equal(rulerNotch(v,w,ticks[i],-1,999999),ticks[i-1]);assert.equal(rulerNotch(v,w,ticks[i],1,999999),ticks[i+1]);}}

console.log('Index timeline helpers PASS: exact coverage and discontiguous selections with 300 independent set-oracle cases, sparse pixel occupancy, evidence-only track membership, and independently anchored Bitcoin ruler landmarks.');

// Contextual Skip bounds use local evidence, never provider advertisements.
const startDef={id:'range-index',start_height:10};
assert.deepEqual(plain(indexBounds(startDef,{instances:[{definition:'range-index',checkpoint:{from:120,height:160},coverage:[{from:120,to:125},{from:150,to:160}],verification:'selected_chain',queryable:true}],providers:[{index:'range-index',coverage:[{from:1,to:999999}]}]})),{from:120,to:160,source:'saved index origin',ranges:[{from:120,to:125},{from:150,to:160}]});
assert.deepEqual(plain(indexBounds(startDef,{instances:[],timeline:{tracks:[{id:'range-index',coverage:[{from:215,to:220},{from:300,to:310}],gaps:[]}]},providers:[{index:'range-index',coverage:[{from:1,to:999999}]}]})),{from:215,to:310,source:'saved local coverage',ranges:[{from:215,to:220},{from:300,to:310}]});
assert.deepEqual(plain(indexBounds(startDef,{instances:[],providers:[{index:'range-index',coverage:[{from:1,to:999999}]}]})),{from:10,to:null,source:'definition start',ranges:[]});
assert.equal(indexBounds({id:'unknown'},{}).from,null);
assert.equal(indexBounds({...startDef,locked:true},{}),null);
assert.equal(indexBounds(startDef,{instances:[{definition:'range-index',checkpoint:{from:0,height:160},coverage:[{from:150,to:160}],verification:'selected_chain',queryable:true}]}).from,0,'Current retained data does not change a saved genesis processing origin');
assert.equal(indexBounds({...startDef,id:'txio-values',owner:'range-index'},{instances:[{definition:'range-index',checkpoint:{from:70,height:90},verification:'selected_chain'}]}).from,70,'Visual sublayers use their exact owner');
console.log('Contextual index bounds PASS: saved origins, sparse local coverage, provider exclusion, declared fallback, genesis and exact owner.');

for(const state of [{queryable:false,verification:'selected_chain'},{queryable:true,verification:'unavailable'},{queryable:true,verification:'stale_reorg'},{queryable:true,verification:'anchor_unavailable'}])for(const projected of [false,true])assert.deepEqual(plain(indexBounds(startDef,{instances:[{definition:'range-index',coverage:[{from:900000,to:900100}],checkpoint:{from:900000,height:900100},...state}],...(projected?{timeline:{tracks:[{id:'range-index',coverage:[{from:900000,to:900100}]}]}}:{})})),{from:10,to:null,source:'definition start',ranges:[]},'Unavailable instance coverage cannot establish local boundaries');

const a={id:'a',coverage:[{from:0,to:7},{from:2,to:7},{from:10,to:11}],complete:true};
const b={id:'b',coverage:[{from:1,to:4},{from:8,to:10}],complete:true};
assert.deepEqual(plain(combineCoverage([a,b,a])),{
  ids:['a','b'],full:[{from:1,to:4},{from:10,to:10}],
  partial:[{from:0,to:0},{from:5,to:9},{from:11,to:11}],complete:true
},'Duplicate timeline placements and overlapping ranges must not inflate coverage');
assert.deepEqual(plain(combineCoverage([])),{ids:[],full:[],partial:[],complete:true});
const pendingMap=combineCoverage([a,{id:'unmapped',coverage:[],complete:false}]);
assert.equal(pendingMap.complete,false);
assert.equal(pendingMap.full.length,0);
assert.deepEqual(plain(pendingMap.partial),[{from:0,to:7},{from:10,to:11}]);
console.log('Combined checks passed for genesis, gaps, duplicate placements and unmapped recipes.');
