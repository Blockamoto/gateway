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
// The independent Go verifier must follow changes to the full hash pipeline.
const spec=fs.readFileSync(path.join(__dirname,'../bitcoin_table_field_store.go'),'utf8')
  .split('func tableBlockHashSpec() tableFieldSpec {')[1].split('\n}')[0];
const blockHash=plan.fields.find(f=>f.source===library.find('blocks','block_hash').source);
assert.equal(spec.match(/Fingerprint:\s+"([a-f0-9]{64})"/)?.[1],blockHash.fingerprint);
assert.equal(spec.match(/Source:\s+"([^"]+)"/)?.[1],blockHash.source);
assert.deepEqual(packet.recipe.formulas,library.definitions.map(({scope,source})=>({scope,source})));
assert.equal(new Set(library.definitions.map(d=>d.scope+'.'+d.key)).size,45);
assert.equal(compare('blocks',{height:170}).header_id.value,'170.header');
assert.equal(compare('blocks',{height:170},167).header_id.check,'mismatch');
assert.equal(compare('blocks',{}).header_id.check,'unavailable');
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
const verify=(scope,row,ancestors={})=>{
  for(const [key,item] of Object.entries(compare(scope,row,undefined,ancestors)))assert.equal(item.check,'match',scope+' '+key+' '+item.value);
};
verify('blocks',block);
// These seven measurements must use the same CompactSize rule as the
// transaction offsets, including when the underlying bytes are unavailable.
for(const [scope,input,keys] of [
  ['blocks','transaction_count',['count_length']],
  ['inputs','script_sig',['script_offset','length']],
  ['outputs','script_pubkey',['script_offset','length']],
  ['witnesses','data',['data_offset','length']]
]){
  const invalid=scope==='blocks'?[-1n,1n<<64n]:['0','zz'];
  const missing=compare(scope,{offset:0});
  for(const key of keys){
    const field=library.find(scope,key);
    const [compiled]=GatewayExpressions.compile({columns,formulas:[field]}).fields;
    assert(compiled.calls.includes('COMPACT_SIZE_LEN'),field.name);
    assert(compiled.references.includes(input),field.name);
    assert.equal(missing[key].check,'unavailable',field.name);
    for(const value of invalid){
      assert.equal(compare(scope,{offset:0,[input]:value})[key].check,'error',field.name);
    }
  }
}
for(const [transaction_count,count_length] of [[0,1],[252,1],[253,3],[65535,3],[65536,5],
  [0xffffffffn,5],[0x100000000n,9],[0xffffffffffffffffn,9]]){
  assert.equal(compare('blocks',{transaction_count,count_length}).count_length.check,'match');
}
assert.equal(compare('blocks',{...block,header_hex:'00'.repeat(80)}).block_hash.check,'mismatch');
assert.equal(compare('blocks',{...block,header_hex:undefined}).block_hash.check,'unavailable');
assert.equal(compare('blocks',{...block,body_end:undefined}).length.check,'unavailable');
for(const [height,era,subsidy] of [[209999,0,5000000000],[210000,1,2500000000],[6720000,32,1],[6930000,33,0]]){
  verify('blocks',{...block,height,halving_era:era,difficulty_period:Math.floor(height/2016),subsidy_sats:subsidy});
}
const tx=genesis.subarray(81);
verify('transactions',{tx_index:0,offset:81,ordered:{length:[]},raw_hex:tx.toString('hex'),stripped_hex:tx.toString('hex'),length:tx.length,
  stripped_size:tx.length,weight:4*tx.length,txid:hash(tx),wtxid:hash(tx),input_count:1,first_prev_txid:'0'.repeat(64),
  first_prev_vout:4294967295,coinbase:true,has_witness:false},{block});
const later={tx_index:1,offset:461,ordered:{length:[378]}},context={block:{header:{header_hex},transaction_count:3113}};
assert.equal(compare('transactions',later,undefined,context).offset.check,'match');
assert.equal(compare('transactions',{...later,offset:460},undefined,context).offset.check,'mismatch');
assert.equal(compare('transactions',{...later,ordered:{}},undefined,context).offset.check,'unavailable');
assert.equal(compare('transactions',later).offset.check,'unavailable');
assert.equal(compare('transactions',{...later,ordered:{length:[388]}},undefined,context).offset.value,471n);
const witnessTx={tx:{offset:100,input_count:253,output_count:300,has_witness:true}};
assert.equal(compare('inputs',{input_index:1,offset:150,ordered:{length:[41]}},undefined,witnessTx).offset.check,'match');
assert.equal(compare('outputs',{output_index:2,offset:10503,inputs_bytes:10373,ordered:{length:[9,9]}},undefined,witnessTx).offset.check,'match');
for(const [n,w] of [[0,1],[252,1],[253,3],[65535,3],[65536,5]]){
  const script='00'.repeat(n),offset=513,tx={offset:81,input_count:5,output_count:12,has_witness:false};
  verify('outputs',{output_index:11,inputs_bytes:205,ordered:{length:[21,...Array(10).fill(20)]},offset,length:n+8+w,script_offset:offset+8+w,script_length:n,script_pubkey:script},{tx});
  verify('inputs',{input_index:4,ordered:{length:[100,100,100,127]},offset,length:n+40+w,script_offset:offset+36+w,script_length:n,script_sig:script},{tx});
  for(const [last,prior,idx,count,hit] of [['c0','',0,2,true],['50','c1',0,3,true],['50','c1',1,3,false],['c2','',0,2,false],['c0','',0,1,false]]){
    verify('witnesses',{stack_offset:offset-1-idx,ordered:{length:Array(idx).fill(1)},offset,length:n+w,data_offset:offset+w,data:script,data_length:n,item_index:idx,item_count:count,
      last_item_prefix:last,penultimate_item_prefix:prior,last_item_length:33,penultimate_item_length:65,script_candidate:hit});
  }
}
// Reverse the visible outputs and hide the middle one. Its three-byte
// prefix must still contribute to the third output's original offset.
const filtered={inputs_bytes:41,ordered:{length:[261,264]},rows:[
  {output_index:2,offset:653,length:65549,script_offset:666,script_length:65536,script_pubkey:'00'.repeat(65536)},
  {output_index:0,offset:128,length:261,script_offset:137,script_length:252,script_pubkey:'00'.repeat(252)}
]};
library.bindPage('outputs',filtered);
for(const row of filtered.rows)verify('outputs',row,{tx:{offset:81,input_count:1,output_count:3,has_witness:false}});
for(const [bytes,valid,headerLen] of [['00',true,1],['01ff',true,1],['4c01ff',true,2],['4d0100ff',true,3],
  ['4e01000000ff',true,5],['4c',false],['4d01',false],['4e010000',false],['4effffffff',false],['02ff',false],['ac',true]]){
  const opcode=parseInt(bytes.slice(0,2),16),push=opcode<=78;
  const row={token_index:8,script_start:105,ordered:{length:[4,...Array(7).fill(2)]},offset:123,opcode,is_push:push,token_bytes:bytes,length:bytes.length/2,error:valid?null:'incomplete data push',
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
  let offset=0,witness=0,bytes=0;
  const height=908657;
  while(true){
    const params=new URLSearchParams({height,view:'transactions',offset,limit:200,formula_data:1});
    const response=await fetch(new URL('/api/v1/table/block?'+params,origin));
    assert.equal(response.status,200);
    const p=await response.json();
    assert.equal(p.state,'ready');assert.equal(p.height,height);
    library.bindPage('transactions',p);
    for(const row of p.rows){
      assert.equal(row.ordered.length.slice(0,row.tx_index).reduce((a,b)=>a+b,0),bytes);
      verify('transactions',row,{block:p});
      bytes+=row.length;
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
  const subset=await (await fetch(new URL('/api/v1/table/block?height='+height+'&view=transactions&formula_data=1&from=31&to=2500&sort=tx_index&order=desc&offset=83&limit=7',origin))).json();
  assert.equal(subset.rows.length,7);
  library.bindPage('transactions',subset);
  subset.rows.forEach((row,i)=>{
    assert.equal(row.tx_index,2417-i);
    verify('transactions',row,{block:subset});
  });
  // Exercise both sides of the CompactSize boundary, witness and legacy
  // inputs, and a non-byte sum over a real set of outputs.
  const read=async(view,params)=>{
    const query=new URLSearchParams({height,view,formula_data:1,limit:200,...params});
    const response=await fetch(new URL('/api/v1/table/block?'+query,origin));
    assert.equal(response.status,200);
    const page=await response.json();
    assert.equal(page.state,'ready');assert.equal(page.height,height);
    library.bindPage(view,page);
    return page;
  };
  const amounts=GatewayExpressions.compile({columns,formulas:[{scope:'outputs',source:'Prior sats = SUM_BEFORE(value_sats)'}]});
  let nested=0;
  for(const tx_index of [2,886,2342,2602]){
    const tx=(await read('transactions',{from:tx_index,to:tx_index})).rows[0];
    assert.equal(tx.tx_index,tx_index);
    for(const scope of ['inputs','outputs']){
      let n=0,total=0n,prior=0;
      while(true){
        const page=await read(scope,{tx_index,offset:n});
        for(const row of page.rows){
          assert.equal(row.ordered.length.slice(0,n).reduce((a,b)=>a+b,0),prior);
          verify(scope,row,{tx});
          if(scope==='outputs'){
            const sum=amounts.evaluate(scope,{},{position:n,ordered:row.ordered})['Prior sats'];
            assert.equal(sum,total);
            total+=BigInt(row.value_sats);
          }
          prior+=row.length;
          n++;nested++;
        }
        if(n===page.total)break;
        assert(page.rows.length>0);
      }
      assert.equal(n,tx[scope==='inputs'?'input_count':'output_count']);
    }
  }
  const stack=await read('witnesses',{tx_index:2,input_index:0,offset:1});
  assert.equal(stack.rows[0].item_index,1);
  verify('witnesses',stack.rows[0]);
  const instructions=await read('script',{tx_index:2,output_index:0,sort:'token_index',order:'desc'});
  assert(instructions.rows.length>=2);
  for(const row of instructions.rows)assert.equal(compare('script',row).offset.check,'match');
  console.log('Checked '+nested+' real inputs and outputs, earlier output amounts, a later witness item and reversed script offsets.');
  console.log('Verified all nine transaction formulas at block '+height+' for '+offset+' transactions, '+witness+' with witnesses.');
}
if(process.argv[2])replay(process.argv[2]).catch(e=>{console.error(e);process.exitCode=1});
