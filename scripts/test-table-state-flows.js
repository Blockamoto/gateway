'use strict';
// node scripts/test-table-state-flows.js [--legacy]
// --legacy compares with the archived pre-retirement Python implementations.
const assert=require('node:assert/strict');
const path=require('node:path');
const {execFileSync}=require('node:child_process');
require('../ui/shell/table-expressions.js');
const {create,project,distribute}=require('../ui/shell/table-state.js');
const example=key=>structuredClone(require('../examples/table-state-'+key+'.json'));
const id=n=>n.toString(16).padStart(64,'0');
const use=(s,b)=>s.apply(b,b.block_hash);
function tx(n,funding,sizes) {
  const outputs=sizes.map((v,output_index)=>({output_index,value_sats:Array.isArray(v)?v[0]:v,
    script_pubkey:Array.isArray(v)?v[1]:'51'}));
  const inputs=(funding || [[0,0xffffffff]]).map(([source,prev_vout],input_index)=>({input_index,prev_txid:id(source),prev_vout}));
  return {txid:id(n),coinbase:!funding,input_count:inputs.length,output_count:outputs.length,inputs,outputs};
}
const genesis=example('mark').genesis;
const blockHash=h=>h<0?id(0):h===0?genesis:id(h+100);
const block=(height,...items)=>({height,block_hash:blockHash(height),previous_hash:blockHash(height-1),
  transaction_count:items.length,transactions:items.map((row,tx_index)=>({...row,tx_index}))});
const blocks=[
  block(0,tx(10,null,[5000000000])),
  block(1,tx(11,null,[10,5,1,4999999984])),
  block(2,tx(12,null,[5000000000,4,1]),tx(22,[[11,0],[11,1]],[3,0,8]),tx(23,[[22,2],[22,0]],[4,5])),
  block(3,tx(13,null,[5000000001]),tx(24,[[23,0],[23,1],[11,2],[12,1]],[2,[11,'6a']])),
  block(4,tx(14,null,[5000000000]),tx(25,[[24,0]],[1]))
];
const mark={txid:id(11),vout:0,start:2,length:6,label:'paint'};
const batches=[[16,[2,0,6,4],[[0,3],[3,5],[10,3],[15,1]]],[6,[2,3],[[0,6]]],[4,[1,3],[]],[2,[0],[[1,1]]]];
const policies=[];
for(const input_order of ['forward','reverse'])
  for(const output_order of ['forward','reverse'])
    for(const reserve of ['tail','head']) policies.push({input_order,output_order,reserve});
const legacy=process.argv.includes('--legacy')
  ?JSON.parse(execFileSync('python',['-I',path.join(__dirname,'test-table-state-legacy.py')],{
    input:JSON.stringify({blocks,policies,batches,mark}),encoding:'utf8',windowsHide:true
  })) : null;
const sorted=list=>list.slice().sort((a,b)=>JSON.stringify(a).localeCompare(JSON.stringify(b),'en'));
function oldTransfers(row) {
  const {height,event,outpoint,offset,length,source_outpoint,source_offset,origin_offset,label,location}=row;
  return [height,event,outpoint,Number(offset),Number(length),source_outpoint,Number(source_offset),
    row.source_step??1,row.origin_outpoint,Number(origin_offset),row.origin_step??1,label,location];
}
function oldMovement(r) {
  return [r.height,r.event,r.outpoint,Number(r.offset),Number(r.start),Number(r.start)+Number(r.length),
    r.stride,r.source_outpoint??'',Number(r.source_offset),r.source_step,r.spending_txid??'',r.input_index??null];
}
function traceRows(s,n,head,direction,limit) {
  let cursor=null;
  const result=[];
  do {
    const page=s.trace(n,head,{direction,limit,cursor});
    assert.ok(page.known && page.rows.length && page.rows.length<=limit);
    result.push(...page.rows);
    cursor=page.next_cursor;
    if(cursor)cursor=JSON.parse(JSON.stringify(cursor));
    assert.ok(result.length<=10);
  } while(cursor);
  return result;
}
for(const [i,policy] of policies.entries()) {
  for(const [j,[total,sizes,spans]] of batches.entries()) {
    const parts=distribute(total,sizes,policy,spans.map(([offset,length])=>({offset,length})));
    if(legacy)assert.deepEqual(parts.map(x=>[x.span_index,Number(x.source_offset),x.destination??null,Number(x.offset),
      Number(x.length),x.source_step]),legacy[i].allocation[j]);
  }
  const markedRecipe=example('colours');
  Object.assign(markedRecipe.mark,{txid:id(11),label:'paint',offset:'2',length:'6'});
  Object.assign(markedRecipe.propagate,policy);
  const marked=create(markedRecipe);
  const allRecipe=example('movements');
  Object.assign(allRecipe.allocation,policy);
  const all=create(allRecipe);
  for(const b of blocks) {
    const m=use(marked,b),h=use(all,b);
    const remaining=new Set();
    for(const active of marked.entries('marked',m)) {
      for(let off=0;off<Number(active.length);off++) {
        const n=BigInt(active.origin_offset)+BigInt(off*active.origin_step)+5000000000n;
        const actual=all.at([active.height,active.tx_index,active.output_index],Number(active.offset)+off,h);
        assert.equal(actual.number,String(n));
        assert.equal(remaining.has(n),false);
        remaining.add(n);
      }
    }
    if(h.height>0)for(let n=5000000002n;n<5000000008n;n++) {
      const found=all.locate(n,h);
      assert.equal(found.status==='unspent',remaining.has(n));
      const forward=traceRows(all,n,h,'forward',1);
      const reverse=traceRows(all,n,h,'reverse',2);
      assert.deepEqual(forward,reverse.reverse());
      assert.equal(forward[0].event,'issuance');
      assert.equal(forward.at(-1).status,found.status);
      assert.equal(forward.at(-1).unit_offset,found.offset);
    }
  }
  const h=all.head(),m=marked.head();
  if(legacy) {
    const records=marked.entries('transfers',m);
    assert.deepEqual(sorted(records.map(oldTransfers)),sorted(legacy[i].transfers.map(oldTransfers)));
    const moves=all.entries('movements',h);
    assert.deepEqual(sorted(moves.filter(x=>x.event!=='lost').map(oldMovement)),sorted(legacy[i].movements));
    const lost=moves.filter(x=>x.event==='lost').map(x=>[x.height,Number(x.start),Number(x.start)+Number(x.length),x.stride]);
    assert.deepEqual(sorted(lost),sorted(legacy[i].lost));
  }
}
console.log('PASS sparse marks, full intervals and forward/reverse trace pages agree for eight source/destination/remainder orders.'+
  (legacy?' Compared directly with pre-retirement release 42d40ac.':''));


{
  const spec=example('counters');
  const s=create(spec);
  assert.deepEqual(s.tables(),['anchors','counters']);
  const countersOnly=b=>({...b,transactions:b.transactions.map(({inputs,outputs,...row})=>row)});
  const h0=use(s,countersOnly(blocks[0]));
  assert.equal(s.get('counters',['genesis_only',0,0],h0).sequence,'-1');
  const h1=use(s,countersOnly(blocks[1]));
  assert.throws(()=>use(s,countersOnly(blocks[3])),/disconnected/);
  const h2=use(s,countersOnly(blocks[2]));
  const expected=s.entries('counters',h2);
  assert.deepEqual(expected.map(x=>x.sequence),['-1','0','1','2','3']);
  s.rewind(h1);
  assert.deepEqual(s.entries('counters',use(s,countersOnly(blocks[2]))),expected);
  assert.throws(()=>project(spec,blocks[2],blocks[2].block_hash),/complete history/);
  const down=example('counters');
  down.counters[1].first='-9223372036854775808';
  down.counters[1].step=-1;
  const underflow=create(down);
  use(underflow,blocks[0]);use(underflow,blocks[1]);
  assert.throws(()=>use(underflow,blocks[2]),/64-bit/);
  assert.equal(underflow.head().height,1);
  const limits=example('distribution');
  const source=block(6);
  delete source.transactions;
  const a=project(limits,source,source.block_hash);
  assert.deepEqual(a.rows.map(x=>[x.event,x.destination,x.source_offset,x.length]),[
    ['allocation',0,'0','2'],['allocation',1,'2','3'],['remainder',undefined,'5','1']
  ]);
  const reverse={input_order:'reverse',output_order:'reverse',reserve:'head'};
  assert.deepEqual(distribute(4,[2,0,3],reverse).map(x=>[x.destination,x.length]),[[0,'1'],[2,'3']]);
  assert.equal(distribute('18446744073709551615',['2','3'],reverse).at(-1).length,'18446744073709551610');
  assert.throws(()=>distribute(2**64,[3],reverse),/inexact/);
  assert.throws(()=>distribute(4,[1],reverse,[{offset:2,length:2},{offset:3,length:1}]),/overlapping/);
  assert.throws(()=>distribute(6,['18446744073709551615',1],reverse),/64-bit/);
  assert.deepEqual(distribute(0,[1,2],reverse),[]);
  const secondary=example('distribution');
  Object.assign(secondary.distribution,{scope:'outputs',count:'value_sats'});
  const d=create(secondary);
  use(d,blocks[0]);
  const h=use(d,blocks[1]);
  assert.equal(d.get('distribution',[1,0,0,2],h).length,'5');
  assert.equal(d.status(id(11),0,h),'unknown');
}
console.log('PASS counters by window and source position, rewind, overflow, height six, underfill and exact unsigned distribution.');

{
  const select=example('mark');
  const read=(s,b)=>project(s,b,b.block_hash).rows;
  select.mark.txid=id(10);
  assert.deepEqual(read(select,blocks[0]),[]);
  select.mark.txid=id(11);
  assert.deepEqual(read(select,blocks[2]),[]);
  assert.equal(read(select,blocks[1])[0].length,'10');
  select.mark.offset=2;
  assert.equal(read(select,blocks[1])[0].length,'8');
  select.mark.length=9;
  assert.throws(()=>read(select,blocks[1]),/outside/);
  select.mark.length=0;
  assert.throws(()=>create(select),/interval/);
  select.mark.length='2';
  select.mark.output_index=4;
  assert.throws(()=>read(select,blocks[1]),/No such output/);
  select.mark.output_index=0;
  const broken=structuredClone(blocks[1]);
  broken.transactions[0].outputs[0].script_pubkey='6a00';
  assert.equal(read(select,broken)[0].location,'burned');
  const linked=example('colours');
  linked.mark=structuredClone(select.mark);
  const tests=create(linked);
  use(tests,blocks[0]);
  const h1=use(tests,broken);
  assert.equal(tests.size('marks',h1),1);
  assert.equal(tests.size('marked',h1),0);
  const marked=create(linked);
  use(marked,blocks[0]);use(marked,blocks[1]);
  assert.throws(()=>use(marked,block(2,tx(11,null,[100]))),/Duplicate marked/);
  const missing=structuredClone(blocks[2]);
  missing.transactions[2].inputs[0].prev_txid=id(9999);
  assert.throws(()=>use(marked,missing),/Unknown/);
  assert.equal(marked.size('transfers',marked.head()),1);
  assert.equal(marked.size('marked',marked.head()),1);
  const h2=use(marked,blocks[2]);
  assert.equal(marked.get('marks',['blue'],h2).offset,'2');
}
console.log('PASS mark receipt, Genesis and burned outputs, out-of-range selection, double issuance and missing funding guards.');

{
  const movements=example('movements');
  const s=create(movements);
  const resume=create(JSON.parse(JSON.stringify(movements)));
  const n='5000000002';
  assert.throws(()=>use(s,blocks[2]),/disconnected/);
  const h=blocks.reduce((_,b)=>use(s,b),null);
  const page=s.trace(n,h,{limit:1});
  assert.ok(page.next_cursor);
  const cursor=JSON.parse(JSON.stringify(page.next_cursor));
  for (const b of blocks) use(resume,b);
  const rest=resume.trace(n,h,{cursor});
  assert.deepEqual([page.rows[0],...rest.rows],s.trace(n,h).rows);
  assert.equal(resume.trace('999999999999',h).known,false);
  assert.throws(()=>s.trace(n,h,{cursor,direction:'reverse'}),/cursor/);
  assert.throws(()=>s.trace(n,h,{cursor:{...cursor,next:[0,0,0,0]}}),/cursor/);
  assert.throws(()=>s.trace(n,h,{limit:0}),/limit|1000/);
  const stale=s.rewind(s.get('anchors',[3],h));
  const h4=use(s,{...blocks[4],block_hash:id(4000)});
  assert.throws(()=>s.trace(n,h),/stale/);
  assert.throws(()=>s.trace(n,h4,{cursor}),/cursor/);
  assert.throws(()=>s.entries('movements',stale),/stale/);
  const other=example('movements');
  other.allocation.input_order='reverse';
  const changed=create(other);
  for(const b of blocks)use(changed,b);
  assert.throws(()=>changed.trace(n,h),/stale/);
  assert.throws(()=>changed.trace(n,changed.head(),{cursor}),/cursor/);
  const retain=example('movements');
  retain.allocation.retain=false;
  const pruned=create(retain);
  for (const b of blocks)use(pruned,b);
  assert.equal(pruned.intervals([1,0,0],pruned.head()).state,'unknown');
  assert.equal(pruned.trace(n,pruned.head()).known,true);
}
console.log('PASS interruption and resume by replay from verified source data, stale cursor and recipe mismatch guards.');

{
  const {load,decode}=require('./test-table-state-reference.js');
  const rows=load(path.join(__dirname,'../build/review/table-sample'));
  if(rows) {
    const chain=rows.map(decode);
    const expected={movements:['movements',173],counters:['counters',172],distribution:['distribution',503],
      mark:['marks',1],colours:['transfers',1],'custom-colours':['transfers',1],'spent-mark':['transfers',3]};
    for(const [name,[table,size]] of Object.entries(expected)) {
      const s=create(example(name));
      const head=chain.reduce((_,b)=>use(s,b),null);
      assert.equal(s.size(table,head),size);
      if(name==='mark')assert.equal(s.get('marks',['blue'],head).length,'5000000000');
      if(name==='counters')assert.equal(s.get(table,['after_genesis',170,1],head).sequence,'170');
      if(name==='movements') {
        for(const [n,out,offset] of [[45999999999,0,'999999999'],[46000000000,1,'0']]) {
          const forward=traceRows(s,n,head,'forward',1);
          assert.deepEqual(forward.map(x=>x.height),[9,170]);
          assert.deepEqual(forward,traceRows(s,n,head,'reverse',1).reverse());
          assert.equal(forward[1].output_index,out);
          assert.equal(forward[1].unit_offset,offset);
        }
      }
      if(name==='spent-mark') {
        const changes=s.entries(table,head);
        assert.deepEqual(changes.map(row=>[row.height,row.tx_index,row.output_index,row.length,row.offset,row.origin_offset]),[
          [9,0,0,'30','999999990','999999990'],
          [170,1,0,'10','999999990','999999990'],
          [170,1,1,'20','0','1000000000']
        ]);
        assert.equal(changes[0].txid,chain[170].transactions[1].inputs[0].prev_txid);
        assert.equal(s.size('marked',head),2);
        const h9=s.rewind(s.get('anchors',[9],head));
        assert.equal(s.size('marked',h9),1);
        assert.equal(s.size('transfers',h9),1);
      }
    }
    console.log('PASS seven examples against 0–170. A 30-unit slice of the block-9 payout splits 10/20 across two outputs at 170.');
  }
}
