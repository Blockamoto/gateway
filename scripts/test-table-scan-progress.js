'use strict';
// No network or browser. Test progress against deterministic monotonic times.
const assert=require('node:assert/strict');
require('../ui/shell/table-scan-progress.js');
const {sampler,estimate,bytes,time,speed}=globalThis.GatewayTableScanProgress;
const MiB=1024**2;
const space={index_free_bytes:128*MiB,header_bytes:112,chunk_bytes:140,blocks_per_chunk:512,
  headroom_bytes:MiB,max_chunk_bytes:64*MiB};
const scan=sampler();
const row={id:'current',phase:'save',from:100,to:1099,through:199,bytes:20*MiB};
const here=(overrides,ms)=>{scan.observe({...row,...overrides},ms);return scan.read(ms);};
assert.equal(time(0),'');
assert.equal(time(59),'59 s');
assert.equal(time(3600),'1 h');
assert.equal(time(86400),'1 day');
assert.equal(speed(0.05),'1 block / 20 s');
assert.equal(bytes(0),'0 B');
assert.equal(bytes(null),'Unknown');
assert.equal(bytes(3*2**40),'3 TiB');
assert.equal(bytes(-1),'Unknown');
assert.equal(estimate({headers:true,remaining:513},null,space).more,513*112+280);
assert.equal(estimate({headers:false,remaining:513},null,space).more,null);
assert.equal(estimate({},null,{index_free_bytes:null}).free,null);
assert.equal(estimate({},null,{index_free_bytes:0}).free,0);
assert.match(estimate({},null,{index_free_bytes:0}).note,/Free space/);
assert(!estimate({complete:true},null,{index_free_bytes:0}).note);
assert.match(estimate({},null,{...space,max_chunk_bytes:129*MiB}).note,/Low space/);
assert(!estimate({},null,space).note);
const resumed=here({},0);
assert.equal(resumed.seconds,null,'No speed from old work');
assert.equal(resumed.done,100);
assert.equal(resumed.estimate,180*MiB,'Use saved data for a provisional size');
assert.match(estimate({},resumed,space).note,/exceeds/);
const next={through:249,bytes:25*MiB};
assert.equal(here(next,500).rate,null);
const a=here(next,1000);
assert.equal(a.rate,50);
assert.equal(a.seconds,17);
assert.equal(a.sample,50);
assert.equal(a.estimate,85*MiB);
assert(!estimate({},a,space).note);
assert.match(estimate({},a,space).detail,/50 saved blocks/);
assert.equal(here(next,2000).rate,25,'Repeated progress includes waiting time');
assert.equal(here(next,35000).rate,null,'A stalled transfer cannot show an old finish time');
assert.equal(here(next,35000).waiting,true);
for(const change of [{id:'replacement'},{phase:'verify'},{through:99},{bytes:0},{to:299}]){
  here({},0);here(next,2000);
  assert.equal(here(change,3000).rate,null,JSON.stringify(change));
}
here({phase:'verify',through:99},4000);
const restart=here({phase:'verify',through:499},5000);
assert.equal(restart.estimate,null,'Do not project bytes written from a recheck');
assert.equal(restart.seconds,1.5);
assert.match(estimate({},restart,space).detail,/previously saved/);
const coins=estimate({utxo:true},null,space);
assert.equal(coins.more,null);
assert.match(coins.detail,/unspent.*undo/);
assert.doesNotMatch(estimate({utxo:true,complete:true},null,space).detail,/unspent/);
const done=here({phase:'calculate',through:1099},6000);
assert.equal(done.done,done.total);
assert.equal(done.seconds,null);
assert.equal(done.estimate,null);
assert.match(estimate({},done,space).detail,/calculation/);
assert.equal(here({through:1100},6100),null);
assert.equal(here({phase:'unrecognised'},6150),null);
assert.equal(here({through:98},6200),null);
assert.equal(here({id:''},6300),null);
assert.equal(here({through:99,bytes:0},7000).estimate,null);
// The recent window responds to a change in block density. A million rows
// must not retain a million observations or blend sparse early blocks forever.
for(let i=0;i<100000;i++){
  const dense=Math.max(0,i-99500);
  scan.observe({...row,from:0,to:100100,through:i,bytes:i+dense*99},i*10);
}
const trend=scan.read(1000000);
assert(trend.sample<=64);
assert.equal(trend.estimate,10100);
scan.observe(null,1001000);
assert.equal(scan.read(1001000),null);
console.log('PASS Table scan estimates, interrupted work, phase changes, low space and recent sampling');
