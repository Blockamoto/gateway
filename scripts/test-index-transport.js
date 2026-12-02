'use strict';
// Exact resource marks must never invent placement from a previous view.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const context={window:{}};vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/index-transport.js'),'utf8'),context);
const {point,compare,project,owner,executionRequest,stagedProgressText}=context.window.GatewayIndexTransport,plain=value=>JSON.parse(JSON.stringify(value)),anchor='a'.repeat(64),other='b'.repeat(64);
assert.equal(stagedProgressText({height:792434,staged_height:792435,staged_blocks:1,staged_records:3139,staged_bytes:100,logical_batch_from:792288,logical_batch_to:792623}),'No committed checkpoint yet. Staged 1 block through 792,435 · 3,139 records · 100 bytes; staged data is not yet committed. Logical batch 792,288–792,623. Run boundaries and staging limits may flush it earlier.','An uncommitted initial cursor never claims saved coverage');
assert.match(stagedProgressText({height:2,commitment:anchor,staged_height:3,staged_blocks:1}),/^Committed through block 2\. Staged 1 block through 3/);
assert.equal(stagedProgressText({height:2,commitment:anchor,staged_blocks:0}), '');
assert.equal(point({resource:'address',address:'fixture'}),null);
assert.equal(point({kind:'sat',sat_number:5000000000,origin:{height:1}}),null,'Issuance origin is not current location');
assert.equal(point({kind:'output',height:170,txIndex:1}),null,'Incomplete deep coordinates do not become block marks');
assert.equal(point({kind:'satpoint',height:170,txIndex:1,outputIndex:0,satOffset:-1}),null);
const location={state:'unspent',output_coordinate:'0.1.170',offset:3},snapshot={height:226,block_hash:anchor,commitment:other};
const sat=point({resource:'sat',sat_number:5000000000,location,snapshot});
assert.equal(sat.height,170);assert.equal(sat.satOffset,3);assert.equal(sat.block_hash,null,'State-tip hash is not a creation-block hash');
assert.equal(point({resource:'sat',sat_number:5000000000,location:{...location,state:'lost'},snapshot}),null);
const a=point({kind:'output',height:170,txIndex:1,outputIndex:0,block_hash:anchor}),b=point({kind:'output',height:170,txIndex:1,outputIndex:2,block_hash:anchor});
assert.equal(compare(a,b),-1);assert.equal(project({in:b,out:a}).valid,false,'Reversed fine endpoints reject even within one block');
assert.equal(project({in:a,out:{...b,block_hash:other}}).valid,false,'Same-height branch mismatch rejects');
assert.equal(compare(point({kind:'input',height:170,txIndex:1,inputIndex:0}),a),null,'Input and output offsets have no invented relative order');
assert.deepEqual(plain(project({in:a,out:b})),{valid:true,in:170,out:170,in_hash:anchor,out_hash:anchor});
assert.deepEqual(plain(project({in:sat,out:null})),{valid:true,in:170,out:null});
assert.equal(owner('blocks'),'blocks');
console.log('Index transport coordinate checks PASS: exact placement, unknown/lost rejection, branch binding, fine ordering, whole-block projection.');

const transport=context.window.GatewayIndexTransport;
const definitions=[{id:'headers'},{id:'blocks',buildable:true}];
const prepared={in:170,out:226,in_hash:anchor,out_hash:other,consumers:[{index:'blocks',armed:true,live:true}]};
const reviewed=executionRequest(prepared,'play',definitions);
assert.deepEqual(plain(reviewed),prepared);
reviewed.consumers[0].live=false;
assert.equal(prepared.consumers[0].live,true,'Review receives an independent copy');
assert.throws(()=>executionRequest(prepared,'record',definitions),/Use Play/);
const old=[{index:'inscriptions',armed:true},{index:'draft',armed:true,recipe:true}];
for(const consumer of old){
  assert.equal(transport.includeConsumer(consumer,definitions),false);
  assert.throws(()=>executionRequest({...prepared,consumers:[consumer]},'play',definitions),/active timeline/);
}
const stale={definitions:[...definitions,...old.map(c=>({id:c.index}))],providers:[{id:'blocks'},{id:'inscriptions'}],instances:[{definition:'inscriptions'}],timeline:{tracks:[{id:'headers'},{id:'blocks'},{id:'draft'}]},run:{prepared:{consumers:old},run:{request:{consumers:old},consumers:old}}};
const before=plain(stale),visible=plain(transport.visibleSnapshot(stale));
assert.deepEqual(plain(stale),before);
assert.deepEqual(visible.definitions,definitions);
assert.deepEqual(visible.providers,[{id:'blocks'}]);
assert.deepEqual(visible.instances,[]);
assert.deepEqual(visible.timeline.tracks,[{id:'headers'},{id:'blocks'}]);
assert.deepEqual(visible.run.prepared.consumers,[old[1]]);
assert.deepEqual(visible.run.run.consumers,[old[1]]);
const registry=[{id:'draft',runnable:true}];
const staged={...prepared,consumers:[old[1]]};
assert.deepEqual(plain(executionRequest(staged,'play',definitions,registry)),staged);
assert(!transport.includeConsumer(old[1],definitions,[{id:'draft',runnable:false}]));
assert(!transport.includeConsumer({index:'blocks',recipe:true},definitions,[{id:'blocks',runnable:true}]));
assert(visible.run.run.hidden_processing_unavailable,'An old run with removed consumers cannot be resumed from the timeline');

const waiting=context.window.GatewayIndexTransport.visibleSnapshot({jobs:[{id:'waiting',index:'blocks',state:'waiting',error:'Missing authenticated source bytes.',progress:[{index:'blocks',state:'running'}]}]});
assert.equal(Object.prototype.hasOwnProperty.call(waiting.jobs[0].progress[0],'error'),false,'Absent progress error stays absent so it cannot shadow the parent error');
vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/index-cards.js'),'utf8'),context);
assert.equal(context.window.GatewayIndexCards.jobFor('blocks',waiting).error,'Missing authenticated source bytes.');
const withProgressError=context.window.GatewayIndexTransport.visibleSnapshot({jobs:[{id:'waiting',index:'blocks',state:'waiting',error:'Parent error',progress:[{index:'blocks',state:'running',error:'Specific error'}]}]});
assert.equal(context.window.GatewayIndexCards.jobFor('blocks',withProgressError).error,'Specific error','A present progress error still takes precedence');

console.log('PASS base transport selection, scoped run draft, stale catalogue filtering and parent/progress errors.');
