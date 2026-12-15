'use strict';
// node scripts/test-table-state-scan.js
// Exercise the worker request boundary against flat, original-order Table rows.
// This does not load the browser UI or start any Gateway process.
const assert=require('node:assert/strict');
const path=require('node:path');
const fs=require('node:fs');
const {load,decode}=require('./test-table-state-reference.js');
require('../ui/shell/table-scan.js');
const {request}=globalThis.GatewayTableScan;
const revision='e'.repeat(64);
const submit=(action,args={})=>request({action:'scan:'+action,revision,...args});
const example=name=>require('../examples/table-state-'+name+'.json');
const archived=load(path.join(__dirname,'../build/review/table-sample'));
const blocks=(archived || [0,1].map(height=>({
  bytes:fs.readFileSync(path.join(__dirname,'../experiment-b/fixtures',height+'.raw')),
  selected:require('../testdata/table-header-reference-079.json').rows[height].block_hash
}))).map(decode);

function source(block,name) {
  const {transactions,...header}=block;
  const parts={};
  if(name==='distribution')return {header,parts,selected:block.block_hash};
  parts.transactions=[];
  const collectInputs=!['mark','counters'].includes(name);
  if(collectInputs)parts.inputs=[];
  if(name!=='counters')parts.outputs=[];
  for(const {inputs,outputs,...tx} of transactions) {
    const at={height:header.height,block_hash:header.block_hash,tx_index:tx.tx_index,txid:tx.txid};
    parts.transactions.push({...at,...tx});
    if(parts.inputs)for(const input of inputs)parts.inputs.push({...at,...input,coinbase:tx.coinbase});
    if(parts.outputs)for(const out of outputs)parts.outputs.push({...at,...out,
      value_sats:Number(out.value_sats),script_length:out.script_pubkey.length/2});
  }
  return {header,parts,selected:block.block_hash};
}

async function scan(name,mode='state',from=0,to=blocks.length-1) {
  const recipe=example(name);
  await submit('start',{mode,recipe,from,to});
  for(let h=from;h<=to;h++)await submit('block',source(blocks[h],name));
  const summary=await submit('finish');
  assert.equal(summary.partial,false);
  assert.equal(summary.head.height,to);
  assert.equal(summary.head.recipe_revision,globalThis.GatewayExpressions.stateRevision(recipe));
  assert.equal(summary.head.block_hash,blocks[to].block_hash);
  const {tables,head}=JSON.parse(new TextDecoder().decode(await submit('snapshot')));
  assert.deepEqual(head,summary.head);
  for(const [table,count] of Object.entries(summary.tables)) {
    assert.equal(tables[table].length,count);
    const result=await submit('page',{table,limit:3});
    assert.equal(result.total,count);
    assert.deepEqual(result.rows,tables[table].slice(0,3));
  }
  return tables;
}

async function main() {
  const expected={
    utxo:['live',1,171],address:['payments',2,173],ranges:['locations',2,172],movements:['movements',2,173],
    counters:['counters',2,172],distribution:['distribution',1,503],mark:['marks',1,1],colours:['marked',1,1],
    'custom-colours':['marked',1,1],'spent-mark':['transfers',0,3]
  };
  for (const [name,[table,small,full]] of Object.entries(expected)) {
    const tables=await scan(name);
    assert.equal(tables[table].length,archived ? full : small,name);
    if(archived&&['address','ranges'].includes(name)){
      assert.equal(typeof tables.spends[0].destination,'string');
      const old={...example(name),remove:{...example(name).remove}};
      delete old.remove.carry;
      await submit('start',{mode:'state',recipe:old,from:0,to:170});
      for(const b of blocks)await submit('block',source(b,name));
      await submit('finish');
      assert.equal(Object.hasOwn((await submit('page',{table:'spends'})).rows[0],'destination'),false);
      old.remove.carry=['txid'];
      await assert.rejects(()=>submit('start',{mode:'state',recipe:old,from:0,to:170}),/name conflicts/);
    }
    if(name==='movements') {
      const number=await submit('page',{table,kind:'number',search:archived?'46000000000':'5000000000'});
      const point=await submit('page',{table,kind:'position',search:archived?'170:1:1:0':'1:0:0:0'});
      assert.equal(point.rows[0].number,number.rows[0].number);
      assert.equal(point.rows[0].txid,number.rows[0].txid);
      assert.equal(point.rows[0].offset,'0');
      if(archived){
        for(const kind of ['forward','reverse']){
          const trace={table,kind,limit:1,search:'46000000000'};
          const one=await submit('page',trace),two=await submit('page',{...trace,offset:1});
          assert.equal(one.more,true);
          assert.equal(two.more,false);
          assert.deepEqual([one.rows[0].height,two.rows[0].height],kind==='forward'?[9,170]:[170,9]);
        }
        const oneBlock=await submit('page',{table,from:170,to:170,limit:1});
        assert.equal(oneBlock.total,tables.movements.filter(row=>row.height===170).length);
        assert.equal(oneBlock.rows[0].height,170);
        await assert.rejects(()=>submit('page',{table,from:170,to:171}),/range/);
      }
    }
  }
  const marks=await scan('mark','project',1,1);
  assert.equal(marks.marks[0].length,'5000000000');
  const address=await scan('address','project',1,1);
  assert.equal(address.payments.length,1);
  assert.equal(Object.hasOwn(address,'balances'),false);
  if(archived) {
    const counts=await scan('distribution','project',6,6);
    assert.deepEqual(counts.distribution.map(row=>row.length),['2','3','1']);
  }
  await assert.rejects(()=>submit('start',{recipe:example('utxo'),mode:'state',from:1,to:1}),/Genesis/);
  await submit('start',{recipe:example('utxo'),mode:'state',from:0,to:1});
  await submit('block',source(blocks[0],'utxo'));
  await assert.rejects(()=>submit('finish'),/Incomplete/);
  const bad=source(blocks[1],'utxo');
  bad.parts.outputs[0].txid='0'.repeat(64);
  await assert.rejects(()=>submit('block',bad),/another/);
  await assert.rejects(()=>submit('block',{...source(blocks[1],'utxo'),revision:'f'.repeat(64)}),/revision/);
  await submit('block',source(blocks[1],'utxo'));
  await submit('finish');
  assert.equal((await submit('page',{table:'live'})).total,1);
  await assert.rejects(()=>submit('page',{table:'live',revision:'f'.repeat(64)}));
  console.log('PASS Table scan request boundary on ten recipes across '+blocks.length+
    ' raw blocks, snapshot round trips, both lookup directions, standalone projections, missing and stale rows.');
}
main().catch(error=>{console.error(error);process.exitCode=1;});
