'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {createHash}=require('node:crypto');
global.window=global;
require('../ui/shell/bitcoin-sheet.js');
require('../ui/shell/table-expressions.js');
require('../ui/shell/table-derived.js');
const library=GatewayBitcoinFormulas;
const {columns,compare}=library.create(GatewayBitcoinSheet,GatewayExpressions);
const packet=JSON.parse(fs.readFileSync(path.join(__dirname,'../docs/examples/bitcoin-fields.table.json'),'utf8'));
const plan=GatewayExpressions.compile({...packet.recipe,columns});
assert.equal(plan.fingerprint,packet.fingerprint);
assert.deepEqual(packet.recipe.formulas,library.definitions.map(({scope,source})=>({scope,source})));
assert.equal(new Set(library.definitions.map(d=>d.scope+'.'+d.key)).size,37);
for(const d of library.definitions){
  const single=GatewayExpressions.compile({columns,formulas:[d]});
  assert(!single.fields[0].references.includes(d.key),'circular source for '+d.name);
}
for(const [scope,layout] of Object.entries(GatewayBitcoinSheet.layout)){
  const key=layout.ids[0];
  const def=library.find(scope,key);
  assert(def.source.endsWith(' = POSITION()'));
  const position=GatewayExpressions.compile({columns,formulas:[def]});
  for(const i of [170,0,4001,2]){
    assert.equal(position.evaluate(scope,{},{position:i})[def.name],BigInt(i));
    assert.equal(compare(scope,{[key]:i})[key].check,'match');
    assert.equal(compare(scope,{[key]:i},i+1)[key].check,'mismatch');
  }
  assert.equal(compare(scope,{})[key].check,'unavailable');
  assert.equal(new Set(columns[scope]).size,columns[scope].length);
}
const hash=buf=>createHash('sha256').update(createHash('sha256').update(buf).digest()).digest().reverse().toString('hex');
const genesis=fs.readFileSync(path.join(__dirname,'../experiment-b/fixtures/0.raw'));
const header=genesis.subarray(0,80),header_hex=header.toString('hex');
const block={header_hex,block_hash:hash(header),height:0,header_offset:0,offset:0,transaction_count:1,body_end:285,
  header_length:80,length:285,count_length:1,count_offset:80,subsidy_sats:5000000000,difficulty_period:0,halving_era:0};
const verify=(scope,row)=>{
  for(const [key,item] of Object.entries(compare(scope,row)))assert.equal(item.check,'match',scope+' '+key+' '+item.value);
};
verify('blocks',block);
assert.equal(compare('blocks',{...block,header_hex:'00'.repeat(80)}).block_hash.check,'mismatch');
assert.equal(compare('blocks',{...block,header_hex:undefined}).block_hash.check,'unavailable');
assert.equal(compare('blocks',{...block,body_end:undefined}).length.check,'unavailable');
for(const [height,era,subsidy] of [[209999,0,5000000000],[210000,1,2500000000],[6720000,32,1],[6930000,33,0]]){
  verify('blocks',{...block,height,halving_era:era,difficulty_period:Math.floor(height/2016),subsidy_sats:subsidy});
}
const tx=genesis.subarray(81);
verify('transactions',{tx_index:0,raw_hex:tx.toString('hex'),stripped_hex:tx.toString('hex'),length:tx.length,
  stripped_size:tx.length,weight:4*tx.length,txid:hash(tx),wtxid:hash(tx),input_count:1,first_prev_txid:'0'.repeat(64),
  first_prev_vout:4294967295,coinbase:true,has_witness:false});
for(const [n,w] of [[0,1],[252,1],[253,3],[65535,3],[65536,5]]){
  const script='00'.repeat(n),offset=31;
  verify('outputs',{output_index:11,offset,length:n+8+w,script_offset:offset+8+w,script_length:n,script_pubkey:script});
  verify('inputs',{input_index:4,offset,length:n+40+w,script_offset:offset+36+w,script_length:n,script_sig:script});
  for(const [last,prior,idx,count,hit] of [['c0','',0,2,true],['50','c1',0,3,true],['50','c1',1,3,false],['c2','',0,2,false],['c0','',0,1,false]]){
    verify('witnesses',{offset,length:n+w,data_offset:offset+w,data:script,data_length:n,item_index:idx,item_count:count,
      last_item_prefix:last,penultimate_item_prefix:prior,last_item_length:33,penultimate_item_length:65,script_candidate:hit});
  }
}
for(const [bytes,valid,headerLen] of [['00',true,1],['01ff',true,1],['4c01ff',true,2],['4d0100ff',true,3],
  ['4e01000000ff',true,5],['4c',false],['4d01',false],['4e010000',false],['4effffffff',false],['02ff',false],['ac',true]]){
  const opcode=parseInt(bytes.slice(0,2),16),push=opcode<=78;
  const row={token_index:8,offset:123,opcode,is_push:push,token_bytes:bytes,length:bytes.length/2,error:valid?null:'incomplete data push',
    data:valid?(push?bytes.slice(headerLen*2):null):bytes,data_length:push&&valid?bytes.length/2-headerLen:null,data_offset:push&&valid?123+headerLen:null};
  for(const [key,proof] of Object.entries(compare('script',row))){
    assert(!['error','mismatch'].includes(proof.check),key+' for '+bytes+' '+proof.value);
    if(key==='error')assert.equal(proof.value,row.error);
  }
}
console.log('Bitcoin formulas passed for all six levels, sizes, subsidy boundaries, witness shapes, malformed pushes and missing or conflicting sources.');

// Optional read-only replay over a local preview containing the archived block.
async function replay(url){
  const origin=new URL(url);
  assert.equal(origin.hostname,'127.0.0.1');
  let offset=0,witness=0;
  const height=908657;
  while(true){
    const params=new URLSearchParams({height,view:'transactions',offset,limit:200,formula_data:1});
    const response=await fetch(new URL('/api/v1/table/block?'+params,origin));
    assert.equal(response.status,200);
    const p=await response.json();
    assert.equal(p.state,'ready');assert.equal(p.height,height);
    for(const row of p.rows){
      verify('transactions',row);
      if(row.has_witness){
        assert.notEqual(row.txid,row.wtxid);
        witness++;
      }
    }
    offset+=p.rows.length;
    if(offset===p.total)break;
    assert(p.rows.length>0);
  }
  assert(witness>0);
  console.log('Verified all eight transaction formulas at block '+height+' for '+offset+' transactions, '+witness+' with witnesses.');
}
if(process.argv[2])replay(process.argv[2]).catch(e=>{console.error(e);process.exitCode=1});
