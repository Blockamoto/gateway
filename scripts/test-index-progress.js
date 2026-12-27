'use strict';
const assert=require('node:assert/strict');
const {describe,runProgress}=require('../ui/shell/index-progress.js');
const H='a'.repeat(64),A='b'.repeat(64),C='c'.repeat(64);
const def={id:'tx-locator',buildable:true,start_height:100};
function fixture(){return {
  observation:{details_chain_current:true,run_chain_current:true},
  timeline:{tip_known:true,tip_height:199,tip_hash:H,tracks:[{id:'tx-locator',potential_from:100,coverage_complete:true,coverage:[{from:100,to:149}],gaps:[{from:150,to:199}]}]},
  run:{run:{id:'example',state:'running',target_height:199,target_hash:H,request:{in:100,out:199,consumers:[{index:'tx-locator',armed:true,live:false}]},consumers:[{index:'tx-locator',state:'running',range_mode:'contiguous_append',from:100,to:199,height:124,block_hash:A,commitment:C,staged_height:149,staged_blocks:25}]}}
};}
let checks=0;
function check(name,test){test();checks++;console.log('PASS '+name);}
check('coverage and committed run use separate denominators and ignore staging',()=>{
  const f=fixture(),before=JSON.stringify(f),p=describe(def,f);
  assert.deepEqual([p.coverage.completed,p.coverage.total,p.coverage.percent],[50,100,50]);
  assert.deepEqual([p.run.completed,p.run.total,p.run.percent],[25,100,25]);
  assert.equal(JSON.stringify(f),before);
  f.run.run.consumers[0].added_blocks=999;f.run.run.consumers[0].staged_height=199;
  assert.equal(describe(def,f).run.percent,25);
});
check('union counts overlap once, excludes gaps and clips applicable scope',()=>{
  const f=fixture(),t=f.timeline.tracks[0];t.coverage=[{from:0,to:110},{from:105,to:129},{from:140,to:159},{from:180,to:250}];t.gaps=[{from:109,to:111},{from:150,to:154}];
  assert.equal(describe(def,f).coverage.completed,62);
  assert.equal(describe(def,f).coverage.percent,62);
});
check('known empty is zero, while missing and occurrence-only inventory are unknown',()=>{
  const f=fixture(),t=f.timeline.tracks[0];t.coverage=[];assert.equal(describe(def,f).coverage.percent,0);
  delete t.coverage;assert.equal(describe(def,f).coverage.percent,null);
  t.coverage=[{from:100,to:199}];t.coverage_complete=false;assert.equal(describe(def,f).coverage.known,false);
  t.coverage_complete=true;t.coverage=[{from:'100',to:199}];assert.equal(describe(def,f).coverage.known,false);
});
check('stale chain fences independent coverage and run observations',()=>{
  const f=fixture();f.observation.details_chain_current=false;assert.equal(describe(def,f).coverage.known,false);assert.equal(describe(def,f).run.percent,25);
  f.observation.details_chain_current=true;f.observation.run_chain_current=false;assert.equal(describe(def,f).coverage.percent,50);assert.equal(describe(def,f).run.known,false);
  delete f.observation;assert.equal(describe(def,f).coverage.known,false);assert.equal(describe(def,f).run.known,false);
});
check('missing status, failed polling, details errors and run errors do not imply idle or zero',()=>{
  for(const f of [undefined,{}, {...fixture(),error:'failure'}, {...fixture(),observation:{details_error:'failure'}}]){const p=describe(def,f);assert.equal(p.coverage.known,false);assert.equal(p.run.known,false);}
  const f=fixture();assert.equal(describe(def,f,{healthy:false}).run.known,false);
  f.run={error:'broken'};assert.equal(describe(def,f).run.known,false);
  f.run={schema:1,configured:false};assert.equal(describe(def,f).run,null);
});
check('paused commits remain measurable and completed run is labelled as last run',()=>{
  const f=fixture();f.run.run.state='paused';const p=describe(def,f).run;assert.equal(p.percent,25);assert.equal(p.statusLabel,'Paused');
  f.run.run.state='complete';f.run.run.consumers[0].state='complete';f.run.run.consumers[0].height=199;f.run.run.consumers[0].block_hash=H;
  const done=describe(def,f).run;assert.equal(done.percent,100);assert.equal(done.label,'Last run');assert.equal(done.statusLabel,'Completed');
});
check('live is bounded, moves with target and never claims live completion',()=>{
  const f=fixture(),r=f.run.run;r.request.out=null;r.request.consumers[0].live=true;r.consumers[0].height=199;r.consumers[0].block_hash=H;
  const p=describe(def,f).run;assert.equal(p.percent,100);assert.equal(p.label,'Live window');assert.match(p.detail,/not completion/);
  r.target_height=299;assert.equal(describe(def,f).run.known,false);
  r.consumers[0].to=299;assert.equal(describe(def,f).run.percent,50);
  r.target_hash='bad';assert.equal(describe(def,f).run.known,false);
});
check('explicit admitted empty window is zero; staging, malformed anchors and blocked states do not count',()=>{
  const f=fixture(),p=f.run.run.consumers[0];p.height=-1;delete p.block_hash;delete p.commitment;
  assert.equal(describe(def,f).run.percent,0);p.height=99;assert.equal(describe(def,f).run.percent,0);
  p.height=124;assert.equal(describe(def,f).run.known,false);p.block_hash=A;p.commitment=C;p.state='blocked';assert.equal(describe(def,f).run.known,false);
  p.state='running';p.admission_state='blocked';assert.equal(describe(def,f).run.known,false);
});
check('sparse recipes, sparse facts and snapshot projections do not become height percentages',()=>{
  for(const mode of ['sparse','sparse_facts','checkpoint_projection','snapshot_projection','']){const f=fixture();f.run.run.consumers[0].range_mode=mode;assert.equal(describe(def,f).run.known,false,mode);}
  const f=fixture();for(const id of ['address-state','sat-state','txio-sat-ranges'])assert.equal(describe({...def,id},f).coverage.known,false,id);
});
check('unknown target, impossible window and unsafe integers are never coerced',()=>{
  const f=fixture();f.timeline.tip_known=false;assert.equal(describe(def,f).coverage.known,false);f.timeline.tip_known=true;
  f.timeline.tracks[0].potential_from=200;assert.equal(describe(def,f).coverage.state,'not-applicable');
  f.run.run.consumers[0].from=200;assert.equal(describe(def,f).run.known,false);
  f.run.run.consumers[0].from=100;f.run.run.consumers[0].to=Number.MAX_SAFE_INTEGER+1;assert.equal(describe(def,f).run.known,false);
});
check('provider ranges and checkpoints do not fill unproven coverage',()=>{
  const f=fixture();f.timeline.tracks[0].coverage=[];f.providers=[{id:'tx-locator',coverage:[{from:0,to:199}],queryable:true}];f.instances=[{definition:'tx-locator',checkpoint:{height:199,block_hash:H},verification:'selected_chain'}];
  assert.equal(describe(def,f).coverage.percent,0);
  delete f.timeline.tracks[0].coverage;assert.equal(describe(def,f).coverage.known,false);
});
check('raw measures retained inventory, not broader availability',()=>{
  const f=fixture(),t=f.timeline.tracks[0];t.id='blocks';t.coverage=[{from:100,to:199}];t.gaps=[];
  assert.equal(describe({id:'blocks',buildable:true},f).coverage.known,false);
  t.retained_coverage={scope:'gateway_retained_raw',state:'complete',complete:true,ranges:[{from:110,to:119}],total_blocks:10};
  assert.equal(describe({id:'blocks',buildable:true},f).coverage.percent,10);
  t.retained_coverage.total_blocks=11;assert.equal(describe({id:'blocks'},f).coverage.known,false);
});
check('local headers explicitly avoid a network-sync denominator',()=>{
  const f=fixture(),t=f.timeline.tracks[0];t.id='headers';t.potential_from=0;t.coverage=[{from:0,to:199}];t.gaps=[];f.timeline.target_height=999;
  const p=describe({id:'headers',buildable:false},f).coverage;assert.equal(p.percent,100);assert.equal(p.total,200);assert.match(p.detail,/not network/);
});
check('precision preserves tiny positive, incomplete and exact terminal counts',()=>{
  const f=fixture(),t=f.timeline.tracks[0];f.timeline.tip_height=Number.MAX_SAFE_INTEGER-1;t.potential_from=0;t.coverage=[{from:0,to:0}];t.gaps=[];
  assert.equal(describe(def,f).coverage.percentageText,'<0.1%');
  t.coverage=[{from:0,to:Number.MAX_SAFE_INTEGER-2}];const near=describe(def,f).coverage;assert.equal(near.percentageText,'>99.9%');assert.ok(near.percent<100);
  t.coverage=[{from:0,to:Number.MAX_SAFE_INTEGER-1}];assert.equal(describe(def,f).coverage.percentageText,'100%');
  f.timeline.tip_height=Number.MAX_SAFE_INTEGER;assert.equal(describe(def,f).coverage.known,false);
});
check('an owner run cannot supply progress for another independently armed layer',()=>{
  const f=fixture();assert.equal(describe({id:'txio-values'},f).run,null);
  f.run={};f.job={index:'tx-locator',state:'running',from:100,to:199,height:149};assert.equal(describe(def,f).run.known,false);
});
check('contradictory same-height hashes and relevant errors suppress percentages',()=>{
  const f=fixture();f.run.run.target_hash=A;assert.equal(describe(def,f).run.known,false);
  f.run.run.target_hash=H;f.run.run.consumers[0].height=199;assert.equal(describe(def,f).run.known,false);
  f.errors=['tx-locator: invalid saved checkpoint'];assert.equal(describe(def,f).coverage.known,false);
  f.errors=['utxo-state: unavailable'];assert.equal(describe(def,f).coverage.known,true);
});
check('saved recipe run identity must match its currently saved definition',()=>{
  const f=fixture(),recipe={...def,savedRecipe:true,revision:'r1',semantic_hash:C},p=f.run.run.consumers[0];p.range_mode='continuous_prefix';p.recipe_revision='r1';p.recipe_semantic_hash=C;
  assert.equal(describe(recipe,f).run.percent,25);recipe.revision='r2';assert.equal(describe(recipe,f).run.known,false);
  recipe.revision='r1';recipe.semantic_hash=A;assert.equal(describe(recipe,f).run.known,false);
});
check('a failed sibling does not erase a verified Raw Blocks checkpoint',()=>{
  const f=fixture(),r=f.run.run,c=r.consumers[0];
  r.state='complete_with_errors';r.request.consumers[0].index='blocks';
  Object.assign(c,{index:'blocks',state:'complete',height:199,block_hash:H});
  r.consumers.push({index:'other',state:'failed'});
  const p=runProgress({id:'blocks'},f);
  assert.deepEqual([p.label,p.statusLabel,p.completed,p.total],['Last run','Completed with errors',100,100]);
  c.block_hash=A;
  assert.equal(runProgress({id:'blocks'},f).known,false);
});
check('a failed live recipe is not reported as running',()=>{
  const f=fixture(),r=f.run.run,c=r.consumers[0];
  r.request.out=null;r.request.consumers[0].live=true;
  Object.assign(c,{state:'failed',recipe_revision:'r1',range_mode:'sparse'});
  const p=runProgress({...def,savedRecipe:true,revision:'r1'},f);
  assert.equal(p.statusLabel,'Failed');assert.equal(p.state,'failed');
});
check('historical live windows report their terminal outcome',()=>{
  const f=fixture(),r=f.run.run;r.request.out=null;r.request.consumers[0].live=true;
  for(const [state,label] of [['complete','Completed'],['failed','Failed'],['cancelled','Cancelled']]){r.state=state;const p=describe(def,f).run;assert.equal(p.label,'Last run');assert.equal(p.statusLabel,label);assert.match(p.detail,/no longer active/);}
});
check('coverage age and in-flight refresh stay explicit',()=>{
  const f=fixture();f.observation.details_age_milliseconds=14999;f.observation.details_refreshing=true;
  assert.equal(describe(def,f).coverage.statusLabel,'Recorded snapshot · 14 s old · refreshing');
  f.observation.progress_error='queue failed';assert.equal(describe(def,f).run.known,false);assert.equal(describe(def,f).coverage.known,false);
});
check('older enrichment gaps cannot borrow a completed checkpoint percentage',()=>{
  const f=fixture(),p=f.run.run.consumers[0];p.height=199;p.block_hash=H;p.missing_ranges=[{from:110,to:119}];p.next_required_height=110;
  assert.equal(describe(def,f).run.known,false);
  p.next_required_height=200;p.state='complete';f.run.run.state='complete';assert.equal(describe(def,f).run.percent,100);
  for(const state of ['changed','review_limit']){p.saved_coverage_state=state;assert.equal(describe(def,f).run.known,false);}
});
check('local and mixed hash coverage must match the current header chain',()=>{
  const f=fixture(),track={id:'block-height',coverage_complete:true,coverage:[{from:0,to:199}],sources:[{kind:'local_headers'}]};
  f.timeline.tracks=[track];
  const show=()=>describe({id:'block-height'},f).coverage;
  assert.equal(show().percent,100);
  f.observation.details_chain_current=false;
  assert.equal(show().known,false,'Changed local headers cannot support the old hash percentage');
  track.sources.push({kind:'shipped_hash_list'});
  assert.equal(show().known,false,'Mixed mappings still depend on the local prefix');
  f.timeline.tip_known=false;
  assert.equal(show().known,false);
  track.sources.shift();
  Object.assign(f.observation,{details_age_milliseconds:13900,details_refreshing:true});
  assert.equal(show().percent,100);
  assert.match(show().statusLabel,/Shipped hash coverage · 13 s old · refreshing/);
});
check('sparse coverage uses mapped heights while independent header sync is paused',()=>{
  const spans=[{from:1,to:1},{from:12,to:12}];
  const snapshot={timeline:{tip_known:false,tracks:[
    {id:'block-height',coverage_complete:true,coverage:[{from:0,to:99}],sources:[{kind:'shipped_hash_list'}]},
    {id:'headers',coverage_complete:true,coverage:spans},
    {id:'blocks',retained_coverage:{state:'complete',complete:true,scope:'gateway_retained_raw',ranges:spans,total_blocks:2}}
  ]}};
  for(const id of ['blocks','headers']){
    const c=describe({id},snapshot).coverage;
    assert.deepEqual([c.completed,c.total],[2,100]);
  }
});
check('saved recipe cursor traverses sparse results without borrowing their coverage or counters',()=>{
  const f=fixture(),recipe={...def,savedRecipe:true,revision:'rev1',semantic_hash:C};
  const c=f.run.run.consumers[0],before=describe(recipe,f).coverage;
  Object.assign(c,{recipe_revision:'rev1',range_mode:'sparse',added_blocks:4,reused_blocks:1,next_required_height:125});
  delete c.commitment;
  const p=describe(recipe,f);
  assert.deepEqual([p.run.completed,p.run.total,p.run.height,p.run.added,p.run.reused],[25,100,124,4,1]);
  assert.match(p.run.detail,/Processing position/);assert.deepEqual(p.coverage,before);
  assert.deepEqual(runProgress(recipe,{run:f.run}),p.run);
  c.height=99;c.next_required_height=100;
  assert.equal(runProgress(recipe,f).height,null);assert.equal(runProgress(recipe,f).percent,0);
  c.height=199;c.next_required_height=200;c.block_hash=H;c.state='complete';f.run.run.state='complete';
  assert.equal(runProgress(recipe,f).percent,100);
  assert.equal(runProgress(recipe,f).label,'Last run');
});
check('recipe Genesis counts once and guards revisions, optional semantics and invalid positions',()=>{
  const f=fixture(),recipe={...def,savedRecipe:true,revision:'rev1'},r=f.run.run,c=r.consumers[0];
  Object.assign(c,{from:0,to:0,height:0,range_mode:'sparse',recipe_revision:'rev1',recipe_semantic_hash:C,added_blocks:1,reused_blocks:0});
  delete c.commitment;
  const current=()=>runProgress(recipe,f);
  assert.deepEqual([current().height,current().completed,current().total,current().percent],[0,1,1,100]);
  c.recipe_binding={index:c.index,recipe_revision:'rev2'};assert.equal(current().known,false);
  c.recipe_binding={index:c.index,recipe_revision:'rev1',semantic_hash:A};assert.equal(current().known,false);
  delete c.recipe_binding;delete c.recipe_revision;assert.equal(current().known,false);
  c.recipe_revision='rev1';c.height=1;assert.equal(current().known,false);
  c.height=0;c.next_required_height=0;assert.equal(current().known,false);
  c.next_required_height=1;f.observation.run_chain_current=false;assert.equal(current().known,false);
});
check('Timeline Raw Blocks takes precedence over cancelled setup and counts only verified spans',()=>{
  const f=fixture(),d={id:'blocks'};
  f.run.run.state='cancelled';f.run.run.consumers[0].index='blocks';
  const inventory={scope:'gateway_retained_raw',complete:true,state:'complete',ranges:[{from:0,to:104},{from:108,to:109}],total_blocks:107};
  f.timeline.tracks=[{id:'blocks',potential_from:0,retained_coverage:inventory}];
  f.raw_run={id:'reviewed',state:'running',from:100,to:109,from_hash:A,to_hash:C,through:104};
  const now=()=>describe(d,f).run;
  assert.deepEqual([now().statusLabel,now().completed,now().total],['Running',7,10]);
  f.raw_run.state='waiting';assert.equal(now().statusLabel,'Waiting for peers');
  f.raw_run.state='paused';assert.equal(now().statusLabel,'Paused');
  f.raw_run.state='running';f.raw_run.follow=true;f.raw_run.checked_tip=199;
  assert.equal(now().total,100);
  inventory.complete=false;assert.equal(now().known,false);
  inventory.complete=true;f.raw_run.to=199;assert.equal(now().known,false);
});
check('header catch-up uses each checked tip while slow detail observations lag',()=>{
  const f=fixture(),p=()=>describe({id:'headers'},f).coverage;
  f.header_fields={through:49,enabled:true,block_hash:H};
  Object.assign(f.timeline,{tip_height:49,target_height:199,syncing:true});
  f.observation.details_chain_current=false;
  assert.deepEqual([p().percent,p().state,p().total],[25,'syncing',200]);
  f.header_fields.through=f.timeline.tip_height=99;
  assert.equal(p().percent,50);
  delete f.timeline.target_height;
  assert.equal(p().known,false);
  assert.equal(p().percentageText,'100 checked');
  f.timeline.target_height=199;
  f.header_fields.through=f.timeline.tip_height=199;
  assert.equal(p().percent,100);
  f.timeline.tip_hash=A;
  assert.equal(p().known,false);
  f.timeline.tip_known=false;
  f.header_fields.through=-1;
  assert.equal(p().percent,0);
});
check('earlier Gateway blocks count once for reading and never count as a retained run',()=>{
  const f=fixture(),d={id:'blocks',buildable:true},track=f.timeline.tracks[0];
  const archive={id:'gateway-readonly',kind:'local_raw_blocks',verification:'catalog_header_match',complete:true,ranges:[{from:0,to:167},{from:170,to:172}]};
  Object.assign(track,{id:'blocks',potential_from:0,sources:[archive],retained_coverage:{complete:true,state:'complete',scope:'gateway_retained_raw',ranges:[{from:170,to:176}],total_blocks:7}});
  f.definitions=[d];f.run={};
  const features=require('../ui/shell/explorer-features.js');
  const block=()=>features.project(f)[0];
  const p=()=>describe(d,f).coverage;
  assert.equal(p().completed,175);
  assert.equal(p().total,200);
  assert.match(p().statusLabel,/171 read-only.*7 stored/);
  assert.equal(block().state,'scoped');
  assert.equal(track.retained_coverage.total_blocks,7);
  archive.complete=false;
  assert.equal(p().known,false);
  archive.verification='checking';
  assert.equal(p().known,false);
  assert.equal(block().state,'checking');
  archive.verification='unavailable';
  assert.equal(p().completed,7);
  assert.equal(block().state,'needs-source');
  track.sources=[];
  assert.equal(p().completed,7);
  assert.equal(p().label,'Retained Raw coverage');
});
console.log(checks+' progress semantic checks passed.');
