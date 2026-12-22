'use strict';
// Exercise the production compiler, worker, scan and field selector. The
// independent decoder supplies a comparison for each individual amount.
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const {root,request,prepare,columns,sha256}=require('./table-test-workbook');
const {decode}=require('./test-table-match-real');
require('../ui/shell/table-field-library.js');
const {join,library}=GatewayTableFieldLibrary;
const chain=require('./table-history-examples').template('chain');
const revision='a'.repeat(64);
const tx='Output sats',total='Block output sats',running='Cumulative output sats';
const amount=100000000n;
function fixture(){
  const bytes=fs.readFileSync(path.join(root,'testdata','table-0-170.bin')),blocks=[];
  for(let p=0;p<bytes.length;){
    const length=bytes.readUInt32LE(p+4),raw=bytes.subarray(p+8,p+8+length);p+=8+length;
    const header_hex=raw.subarray(0,80).toString('hex');
    const selected=Buffer.from(sha256(Buffer.from(sha256(raw.subarray(0,80)),'hex')),'hex').reverse().toString('hex');
    const {transactions,outputs,height,block_hash,previous_hash,transaction_count}=decode(raw,blocks.length,selected,true);
    assert.equal(previous_hash,blocks.at(-1)?.selected||'0'.repeat(64));
    const sums=transactions.map(t=>outputs.filter(o=>o.tx_index===t.tx_index).reduce((s,o)=>s+o.value_sats,0n));
    const parts={transactions,block:[{block_hex:raw.toString('hex')}]};
    const header={height,block_hash,previous_hash,transaction_count,length,header_hex};
    blocks.push({selected,header,parts,revision,sums});
  }
  assert.equal(blocks.length,171);
  return blocks;
}
const blocks=fixture();
const start=(p,from,to)=>request('scan:start',{mode:'fields',columns,from,to,revision,expected:p.engine.fingerprint,book:p.config});
const feed=block=>request('scan:block',block);
const finish=()=>request('scan:finish',{revision});
const page=(table,offset=0,limit=10)=>request('scan:page',{table,offset,limit,revision});
const formulas=(...sources)=>sources.map(source=>({scope:'blocks',source}));
async function main(){
  const {book,rows}=join([chain]);
  const lib=library(await prepare(book),rows);
  const blank=await prepare({name:'Test',functions:[],formulas:[]});
  const pick=async name=>prepare(lib.select(blank,['blocks/'+name.toLowerCase()]).book);
  const single=await pick(total),all=await pick(running);
  assert.deepEqual(single.engine.fields.map(f=>f.name),[tx,total]);
  assert.deepEqual(all.engine.fields.map(f=>f.name),[tx,total,running]);
  assert.deepEqual(all.engine.fields.map(f=>f.historyFrom),[null,null,0]);
  const anchored=await prepare({functions:[],formulas:formulas('From 169 = SUM_BEFORE(height,169) + height',
    'Forwarded = [From 169] + 1')});
  assert.deepEqual(anchored.engine.fields.map(f=>f.historyFrom),[169,169]);
  await start(anchored,169,170);
  for(const b of blocks.slice(169))await feed(b);
  await finish();
  assert.deepEqual((await page('blocks')).rows.map(r=>r.Forwarded),[170n,340n]);
  await assert.rejects(start(anchored,170,170),/block 169/);
  for(const start of ['-1','height','2147483648','150+19'])assert.throws(()=>
    GatewayExpressions.compile({columns,formulas:formulas('Invalid = SUM_BEFORE(height,'+start+')')}),/constant starting/);
  const old=all.engine.fields.map(f=>f.fingerprint);
  const changed=await prepare({...all.book,formulas:[{scope:'transactions',source:'Output sats = 5'},...all.book.formulas.slice(1)]});
  changed.engine.fields.forEach((field,i)=>assert.notEqual(field.fingerprint,old[i]));
  await start(single,170,170);
  await feed(blocks[170]);await finish();
  assert.equal((await page('blocks')).rows[0][total],100n*amount);
  await assert.rejects(start(all,170,170),/Genesis/);
  await start(all,0,170);
  for(const b of blocks.slice(0,9))await feed(b);
  await assert.rejects(feed(blocks[10]),/stale block at height 9/);
  await assert.rejects(finish(),/Incomplete history/);
  const fork=structuredClone(blocks[9]);fork.header.previous_hash=revision;
  await assert.rejects(feed(fork),/Disconnected/);
  const bad=structuredClone(blocks[9]);bad.parts.transactions=[];
  await assert.rejects(feed(bad),/count mismatch/);
  await start(all,0,170);
  for(const b of blocks)await feed(b);
  const result=await finish();
  assert.deepEqual(result.tables,{transactions:172,blocks:171});
  let sum=0n,pos=0;
  const transactions=[],rowsRead=[];
  for(let i=0;i<172;i+=10){
    transactions.push(...(await page('transactions',i)).rows);
    rowsRead.push(...(await page('blocks',i)).rows);
  }
  for(const b of blocks){
    for(const n of b.sums)assert.equal(transactions[pos++][tx],n);
    const row=rowsRead[b.header.height],subtotal=b.sums.reduce((s,n)=>s+n,0n);
    sum+=subtotal;
    assert.equal(row[total],subtotal);
    assert.equal(row[running],sum);
  }
  assert.equal(sum,8600n*amount);
  const derived=await prepare({functions:[],formulas:formulas('Before = SUM_BEFORE(height)','A = Before+height','B = COALESCE(A,0)','C = 3')});
  assert.deepEqual(derived.engine.fields.map(f=>f.historyFrom),[0,0,0,null]);
  assert.equal(derived.engine.evaluate('blocks',{height:12},{position:12}).B,null);
  assert.equal(derived.engine.evaluate('blocks',{height:12},{position:12}).C,3n);
  for(const source of ['Invalid = transactions.output_count','Invalid = SUM([transactions.Missing])',
     'Invalid = ABS(transactions.output_count)','Invalid = SUM(1,transactions.output_count)'])
    assert.throws(()=>GatewayExpressions.compile({columns,formulas:formulas(source)}),/transaction/);
  const agg=GatewayExpressions.compile({columns,formulas:formulas('Total = SUM(transactions.output_count)',
    'Smallest = MIN(transactions.output_count)','Largest = MAX(transactions.output_count)')});
  const big=9007199254740993n;
  for(const n of [1,2,31,32,33,62,63,64,65,3113]){
    const txs=Array.from({length:n},(_,tx_index)=>({tx_index,output_count:BigInt(tx_index)+big}));
    const evalGroup=(count=n)=>{
      const values=GatewayExpressions.transactionValues(agg.fields.flatMap(f=>f.children),txs,[],count);
      return agg.evaluate('blocks',{},{resolve:key=>values[key]});
    };
    assert.deepEqual(evalGroup(),{Total:big*BigInt(n)+BigInt(n*(n-1)/2),Smallest:big,Largest:big+BigInt(n-1)});
    assert.equal(evalGroup(n+1).Total,null);
    txs[n-1].output_count=null;
    assert.equal(evalGroup().Total,null);
    txs[n-1].tx_index++;
    assert.equal(evalGroup().Largest,null);
  }
  // Make copies just as the editor does. The custom prefix is evaluated
  // inside a lazy branch only on the final block, but it needs every input.
  const names=['SUM','SUM_BEFORE'];
  const custom=await prepare({functions:names.map(name=>GatewayExpressions.inspectBuiltin(name).source.replace('function '+name,'function MY_'+name)),
    formulas:[all.book.formulas[0],...formulas('Roll = MY_SUM([transactions.Output sats])',
      'Final = IF(height=170, MY_SUM_BEFORE(Roll) + Roll, null)')]});
  await start(custom,0,170);
  for(const b of blocks)await feed(b);
  await finish();
  assert.equal((await page('blocks',170)).rows[0].Final,sum);
  console.log('PASS block totals · 171 blocks, 172 transaction totals, copied JS, missing history, fork and exact reduction');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
