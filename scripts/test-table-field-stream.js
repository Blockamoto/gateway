'use strict';
// Test the same worker as the editor. JSON round-trips imitate closing a
// browser and opening a checked restart point in a fresh worker.
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const {root,request,prepare,columns,sha256}=require('./table-test-workbook');
const {decode}=require('./test-table-match-real');
const revision='a'.repeat(64),rules='b'.repeat(64),other='c'.repeat(64);
const roundTrip=x=>JSON.parse(JSON.stringify(x));
const blocks=(...list)=>list.map(source=>({scope:'blocks',source}));
const begin=(p,from,to,stream,extra={})=>request('scan:start',{
  mode:'fields',columns,from,to,revision,expected:p.engine.fingerprint,book:p.config,longRun:true,stream,...extra});
const resume=({block_hash,carry})=>({previous:block_hash,carry:roundTrip(carry)});
const feed=block=>request('scan:block',block);
const finish=()=>request('scan:finish',{revision});
const save=(partial=false)=>request('scan:carry',{revision,partial});
const snapshot=()=>request('scan:snapshot',{revision});
const page=(offset=0,limit=500)=>request('scan:page',{table:'blocks',offset,limit,revision});
const id=n=>n.toString(16).padStart(64,'0');
const synthetic=h=>({revision,selected:id(h+1),parts:{},
  header:{height:h,block_hash:id(h+1),previous_hash:id(h)}});
async function scale(){
  // More than twice the old 90,000-height maximum. Each block evaluates a
  // transaction field, a block aggregate and the cumulative expression.
  const large=9007199254740993n,total=180001;
  const p=await prepare({functions:[],formulas:[{scope:'transactions',source:'Units = output_count + '+large},
    ...blocks('Block units = SUM(transactions.Units)','Running = SUM_BEFORE([Block units]) + [Block units]')]});
  const spec={origin:0,through:total-1,field:'Running',rules};
  await assert.rejects(begin(p,0,total-1,undefined),/preview holds/);
  await assert.rejects(begin(p,0,32768,spec),/window/);
  let prior,seen=0,expected=0n;
  for(let from=0;from<total;from+=32768){
    const to=Math.min(from+32767,total-1),result=[];
    const s=await begin(p,from,to,{...spec,...(prior?resume(prior):{})});
    assert.equal(s.next,from);
    for(let h=from;h<=to;h++){
      const block=synthetic(h),output_count=h%7+1;
      block.header.transaction_count=1;
      block.parts.transactions=[{tx_index:0,txid:other,height:h,block_hash:block.selected,output_count}];
      const out=await feed(block);
      assert.equal(out.through,h);
      result.push(expected+=large+BigInt(output_count));
      if(h===90001){
        const saved=await save(true);
        const continued=await begin(p,from,to,{...spec,...resume(saved)});
        assert.equal(continued.next,h+1);
      }
    }
    const done=await finish();
    assert.deepEqual(done.tables,{blocks:result.length});
    assert.deepEqual(done.summary,{'blocks.Running':{known:result.length,empty:0,unknown:0}});
    for(let off=0;off<result.length;off+=500){
      const out=await page(off);
      assert.equal(out.total,result.length);
      for(const [i,row] of out.rows.entries()){
        assert.equal(row.height,seen++);
        assert.equal(row.Running,result[off+i]);
      }
    }
    prior=await save();
    assert.equal(prior.through,to);
    assert(!Object.hasOwn(prior.carry,'window'));
    assert(JSON.stringify(prior.carry).length<2048);
  }
  assert.equal(seen,total);
  assert(expected>BigInt(Number.MAX_SAFE_INTEGER));
  console.log('PASS history windows ·',seen,'synthetic blocks, exact over 2^53, no retained transaction rows');
}

function realBlocks(){
  const bytes=fs.readFileSync(path.join(root,'testdata','table-0-170.bin')),list=[];
  let sum=0n;
  for(let p=0;p<bytes.length;){
    const length=bytes.readUInt32LE(p+4),raw=bytes.subarray(p+8,p+8+length);p+=8+length;
    const header=raw.subarray(0,80),selected=Buffer.from(sha256(Buffer.from(sha256(header),'hex')),'hex').reverse().toString('hex');
    const {transactions,outputs,height,block_hash,previous_hash,transaction_count}=decode(raw,list.length,selected,true);
    assert.equal(previous_hash,list.at(-1)?.selected||id(0));
    const parts={transactions,block:[{block_hex:raw.toString('hex')}]};
    for(const row of outputs)sum+=row.value_sats;
    list.push({revision,selected,header:{height,block_hash,previous_hash,transaction_count,length,header_hex:header.toString('hex')},parts,sum});
  }
  assert.equal(list.length,171);
  return list;
}
async function real(){
  const data=realBlocks();
  require('../ui/shell/table-field-library.js');
  const {join,library}=GatewayTableFieldLibrary;
  const {book,rows}=join([require('./table-history-examples').template('chain')]);
  const lib=library(await prepare(book),rows);
  const initial=await prepare({name:'Test',functions:[],formulas:[]});
  const p=await prepare(lib.select(initial,['blocks/cumulative output sats']).book);
  const copy=await prepare({functions:['SUM','SUM_BEFORE'].map(name=>
    GatewayExpressions.inspectBuiltin(name).source.replace('function '+name,'function MY_'+name)),
    formulas:[p.book.formulas[0],...blocks('Roll = MY_SUM([transactions.Output sats])',
      'Base = MY_SUM_BEFORE(Roll)','Final = IF(height=170, Base + Roll, null)')]});
  for(const [plan,field] of [[p,'Cumulative output sats'],[copy,'Final']]){
    const stream={origin:0,through:170,rules,field};
    await begin(plan,0,170,stream);
    for(const block of data)await feed(block);
    await finish();
    const original=await snapshot();
    await begin(plan,0,170,stream);
    for(const row of data.slice(0,170))await feed(row);
    const saved=await save(true);
    const next=await begin(plan,0,170,{...stream,...resume(saved)});
    assert.equal(next.next,170);
    await assert.rejects(feed({...data[170],header:{...data[170].header,previous_hash:other}}),/Disconnected/);
    await assert.rejects(feed({...data[170],parts:{transactions:[]}}),/count mismatch/);
    await feed(data[170]);
    const final=await finish();
    assert.deepEqual(final.tables,{blocks:171});
    assert.deepEqual(await snapshot(),original);
    const rows=(await page()).rows;
    for(const [i,block] of data.entries())
      assert.equal(rows[i][field],plan===copy&&i!==170?null:block.sum);
    assert.equal(rows.at(-1)[field],860000000000n);
    assert.deepEqual(await request('scan:page',{table:'blocks',revision,from:169,to:170}),
      {revision,total:2,rows:rows.slice(-2)});
    await assert.rejects(request('scan:page',{revision,table:'transactions'}),/saved range/);
  }
  // The amount-only scan can skip unused witness IDs. A cumulative field
  // that reads them must still receive the exact double-hashed bytes.
  const witness=await prepare({functions:[],formulas:[
    {scope:'transactions',source:'Byte = BYTE_AT(wtxid, 0)'},
    ...blocks('Subtotal = SUM(transactions.Byte)','Running = SUM_BEFORE(Subtotal,170) + Subtotal')]});
  await begin(witness,170,170,{origin:170,through:170,rules,field:'Running'});
  await feed(data[170]);await finish();
  const expected=data[170].parts.transactions.reduce((sum,t)=>sum+BigInt(parseInt(t.txid.slice(0,2),16)),0n);
  assert.equal((await page()).rows[0].Running,expected);
  console.log('PASS block output sats · original and renamed JavaScript, interrupted at 169, byte-identical snapshots');
}

async function guards(){
  const p=await prepare({functions:[],formulas:blocks('A = SUM_BEFORE(height,5)',
    'B = A + height','C = SUM_BEFORE(height,9)','D = height')});
  const stream={origin:5,through:15,rules,field:'B'};
  for(const invalid of [null,{}, {...stream,field:'b'}, {...stream,field:'D'}, {...stream,origin:0},
    {...stream,origin:6}, {...stream,rules:'bad'}, {...stream,through:7}, {...stream,other:1}]){
    await assert.rejects(begin(p,5,9,invalid));
  }
  await assert.rejects(begin(p,5,9,stream,{longRun:false}),/long run/);
  await assert.rejects(begin(p,5,9,stream,{mode:'state'}),/long run/);
  await assert.rejects(begin(p,6,9,stream),/Missing previous/);
  await begin(p,5,9,stream);
  await assert.rejects(save(true),/complete checked block/);
  await feed(synthetic(5));await feed(synthetic(6));
  await assert.rejects(save(),/partial/);
  await assert.rejects(request('scan:carry',{revision:other,partial:true}),/checked/);
  const partial=await save(true);
  assert.deepEqual(Object.keys(partial.carry.values),['SUM_BEFORE/height/5']);
  const restart=(saved,start=5,end=9,extra={})=>begin(p,start,end,{...stream,...resume(saved),...extra});
  await assert.rejects(restart(partial,6),/Invalid running/);
  await assert.rejects(restart(partial,5,10),/Invalid running/);
  await assert.rejects(restart(partial,5,9,{previous:other}),/Invalid running/);
  await assert.rejects(restart(partial,5,9,{rules:other}),/changed/);
  await assert.rejects(restart(partial,5,9,{field:'A'}),/changed/);
  await assert.rejects(restart(partial,5,9,{through:16}),/changed/);
  await assert.rejects(begin(p,5,9,{...stream,...resume(partial)},{revision:other}),/changed/);
  const changed=await prepare({functions:[],formulas:blocks('A = SUM_BEFORE(height,5)','B = A + 1')});
  await assert.rejects(begin(changed,5,9,{...stream,...resume(partial)}),/changed/);
  const bad=[
    c=>{c.values['SUM_BEFORE/height/5']={$integer:'42'};},
    c=>{c.window.rows[0][1]=null;},
    c=>{c.checksum=other;}
  ];
  for(const alter of bad){
    const value=roundTrip(partial);
    alter(value.carry);
    await assert.rejects(restart(value),/Damaged/);
  }
  const invalid=[
    c=>{delete c.values['SUM_BEFORE/height/5'];},
    c=>{c.values['SUM_BEFORE/height/9']=null;},
    c=>{c.values['SUM_BEFORE/height/5']=12;},
    c=>{c.window.rows.pop();},
    c=>{c.window.rows[0][1]=12;},
    c=>{c.window.rows[0][1]={$integer:'-0'};},
    c=>{c.window.rows[0][1]={$integer:'01'};},
    c=>{c.window.rows[0][1]={$integer:'0',other:1};},
    c=>{c.window.rows[0][1]={$integer:String(1n<<4096n)};},
    c=>{c.window.rows[0][1]='x'.repeat(131073);},
    c=>{c.window.rows[1][0]=other;},
    c=>{c.previous_hash=other;},
    c=>{c.unexpected=true;}
  ];
  for(const alter of invalid){
    // Even a valid checksum cannot authorize malformed scalar state.
    const value=roundTrip(partial);
    alter(value.carry);
    const {checksum,...body}=value.carry;
    value.carry.checksum=sha256(GatewayExpressions.ruleText(body));
    await assert.rejects(restart(value));
  }
  assert.equal((await restart(partial)).next,7);
  await assert.rejects(feed(synthetic(8)),/Missing/);
  for(let i=7;i<=9;i++)await feed(synthetic(i));
  await finish();
  const done=await save();
  assert.deepEqual(Object.keys(done.carry.values),['SUM_BEFORE/height/5','SUM_BEFORE/height/9']);
  assert.equal(done.carry.values['SUM_BEFORE/height/9'].$integer,'9');
  assert(!Object.hasOwn(done.carry,'window'));
  await assert.rejects(restart(done,9,15),/immediately/);
  await assert.rejects(restart(done,11,15),/immediately/);
  assert.equal((await restart(done,10,15)).next,10);
  const fork=synthetic(10);fork.header.previous_hash=other;
  await assert.rejects(feed(fork),/Disconnected/);
  for(let i=10;i<=15;i++)await feed(synthetic(i));
  await finish();
  assert.equal((await page()).rows.at(-1).B,110n);
  const last=await save(true),original=await snapshot();
  assert.equal((await restart(last,10,15)).next,16);
  await finish();assert.deepEqual(await snapshot(),original);
  console.log('PASS cursor checks · anchor, source, rules, plan, overlap, fork, malformed rows and missing prefix');
}

async function fixed(){
  const plan=await prepare({functions:[],formulas:blocks('Sample = height + [block.4.height]',
    'Running = SUM_BEFORE(Sample) + Sample')});
  const spec={origin:0,through:5,field:'Running',rules};
  const pin=()=>request('scan:pins',{...synthetic(4),refs:['block.4.height']});
  await begin(plan,0,2,spec);
  await pin();
  await feed(synthetic(0));await feed(synthetic(1));
  const early=await save(true);
  await begin(plan,0,2,{...spec,...resume(early)});
  await assert.rejects(feed(synthetic(2)),/missing/);
  await pin();await feed(synthetic(2));await finish();
  const later=await save();
  await begin(plan,3,5,{...spec,...resume(later)},{pins:{'block.4.height':12}});
  await assert.rejects(feed(synthetic(3)),/fixed reference changed/);
  await begin(plan,3,5,{...spec,...resume(later)});
  await pin();for(let h=3;h<=5;h++)await feed(synthetic(h));await finish();
  assert.equal((await page()).rows.at(-1).Running,39n);
  const text=await prepare({functions:[],formulas:blocks('Running = SUM_BEFORE(height)',
    'Label = IF(height=0, null, CONCAT("Block ", Running))','Flag = Running > 0')});
  for(const [field,expected] of [['Label',[null,'Block 0','Block 1']],['Flag',[false,false,true]]]){
    await begin(text,0,2,{...spec,field});
    await feed(synthetic(0));await feed(synthetic(1));
    const partial=await save(true);
    await begin(text,0,2,{...spec,field,...resume(partial)});
    await feed(synthetic(2));await finish();
    assert.deepEqual((await page()).rows.map(r=>r[field]),expected);
  }
  console.log('PASS fixed references and exact unknown, text and Boolean output restoration');
}

async function headers(){
  const plan=await prepare({functions:[],formulas:blocks('Running = SUM_BEFORE(height) + height')});
  const spec={origin:0,through:64,field:'Running',rules};
  const rows=Array.from({length:65},(_,i)=>synthetic(i));
  const group=entries=>request('scan:headers',{revision,blocks:entries});
  await begin(plan,0,64,spec);
  await assert.rejects(group(rows),/Invalid header batch/);
  await assert.rejects(group([]),/Invalid header batch/);
  await assert.rejects(group([{...rows[0],parts:{transactions:[]}}]),/Invalid header batch/);
  const fork=structuredClone(rows.slice(0,64));
  fork[21].header.previous_hash=other;
  await assert.rejects(group(fork),/Disconnected block 21/);
  const saved=await save(true);
  assert.equal(saved.through,20);
  await begin(plan,0,64,{...spec,...resume(saved)});
  assert.equal((await group(rows.slice(21))).through,64);
  await finish();
  const grouped=await snapshot();
  assert.equal((await page()).rows.at(-1).Running,2080n);
  await begin(plan,0,64,spec);
  for(const block of rows)await feed(block);
  await finish();
  assert.deepEqual(await snapshot(),grouped);
  console.log('PASS header batches · exact parent checks and same bytes as single-block execution');
}

(async()=>{await guards();await fixed();await headers();await real();await scale();})().catch(e=>{console.error(e);process.exitCode=1;});
