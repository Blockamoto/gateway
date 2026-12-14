'use strict';

// node scripts/test-table-match.js — deliberately synthetic parser and proof cases.
// For real public blocks and the pinned 0.7.9 oracle use test-table-match-real.js.
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
require('../ui/shell/table-expressions.js');
require('../ui/shell/table-match.js');
const recipe=name=>structuredClone(require('../examples/table-match-'+name+'.json'));
const create=name=>GatewayTableMatch.create(recipe(name));
const sha=data=>createHash('sha256').update(String(data)).digest('hex');
const hex=text=>Buffer.from(text).toString('hex');
const octet=n=>n.toString(16).padStart(2,'0');
const push=bytes=>{
  const n=bytes.length/2;
  if(n<=75)return octet(n)+bytes;
  if(n<=255)return '4c'+octet(n)+bytes;
  if(n<=65535)return '4d'+octet(n%256)+octet(n>>8)+bytes;
  const length=Buffer.alloc(4);length.writeUInt32LE(n);
  return '4e'+length.toString('hex')+bytes;
};
const start='0063036f7264';
const tag=(key,value)=>push(key)+push(value);
const inscription=(text='',media='text/plain',extra='')=>
  start+tag('01',hex(media))+extra+'00'+push(hex(text))+'68';
const parent=txid=>tag('03',Buffer.from(txid,'hex').reverse().toString('hex'));
const witness=script=>[script,'02'];
const id=(height,i=1)=>sha('tx-'+height+'-'+i);
function block(height,stacks,hash=sha(height)){
  const transactions=[],inputs=[],witnesses=[];
  const identity={height,block_hash:hash};
  let data_offset=123;
  for(const [tx_index,tx] of [[[]],...stacks].entries()){
    const t={...identity,tx_index,txid:id(height,tx_index)};
    transactions.push({...t,input_count:tx.length,output_count:1,coinbase:tx_index===0});
    for(const [input_index,items] of tx.entries()){
      const input={...t,input_index,item_count:items.length};
      inputs.push({...input,prev_txid:id(height-1,tx_index),prev_vout:0});
      for(const [item_index,data] of items.entries()){
        witnesses.push({...input,item_index,data,data_offset,data_length:data.length/2});
        data_offset+=data.length/2+1;
      }
    }
  }
  return {...identity,previous_hash:sha(height-1),transaction_count:transactions.length,transactions,inputs,witnesses};
}
const origin=792435;
const direct=stacks=>block(origin,stacks);
const empty=direct([]);
const first=inscription('0.bitmap','TEXT/PLAIN; charset="utf-16"');
const A=id(origin);
const B=id(origin+1);
const accepted=id(origin)+'i0';
const tags=parent(A)+parent(B)+tag('05','42')+tag('05','43')+tag('02','ffffffffffffffff');
const second=inscription('1.0.bitmap','text/plain',tags);
const sequence=direct([[['30','ac'+first+second,'01','50'],witness(first)],[witness(first)]]);
const parsed=create('inscriptions').apply(sequence);
assert.equal(parsed.state,'ready');
assert.deepEqual(parsed.rows.map(r=>[r.tx_index,r.input_index,r.item_index,r.occurrence,r.envelope_index,r.match_count]),[
  [1,0,1,0,0,3],[1,0,1,1,1,3],[1,1,0,2,0,3],[2,0,0,0,0,1]
]);
const [a,b]=parsed.rows;
assert.equal(a.id,accepted);
assert.equal(a.blocator,'1i0.792435');
assert.equal(a.script_offset,1);
assert.equal(a.token_index,1);
assert.equal(b.token_index,a.end_token_index+1);
assert.equal(b.script_offset,1+first.length/2);
assert.equal(b.offset,sequence.witnesses[1].data_offset+b.script_offset);
assert.deepEqual(b.parents,[A+'i0',B+'i0']);
assert.deepEqual(b.tags.filter(t=>t.key==='03').map(t=>t.index),[0,1]);
assert.equal(b.metadata_hex,'4243');assert.equal(b.pointer,'18446744073709551615');
assert.deepEqual(b.flags,['duplicate_fields']);
assert.deepEqual(create('inscriptions').apply(empty).rows,[]);
const repeated=create('inscriptions').apply(direct([[witness('00'+start+'51016868'+first)]]));
assert.deepEqual(repeated.rows[0].flags,['pushnum','stutter']);
assert.equal(repeated.rows[0].tags[0].value,'68','Pushed bytes are not instructions');
const nested=create('inscriptions').apply(direct([[witness('63'+first+'68'+first)]]));
assert.equal(nested.rows.length,2);
assert.equal(nested.rows[0].token_index,1);
assert.equal(nested.rows[1].token_index,nested.rows[0].end_token_index+2);
const malformed=create('inscriptions').apply(direct([[witness(first+'4c'),witness(start+'ac'+first),witness(start)]]));
assert.deepEqual(malformed.diagnostics.map(r=>r.code),['malformed_script','non_push_envelope_opcode','unterminated_envelope']);
assert.equal(malformed.rows.length,1);assert.equal(malformed.rows[0].id,accepted);
const long=inscription('a'.repeat(70000));
assert.equal(create('inscriptions').apply(direct([[witness(long)]])).rows[0].body_hex.length,140000);
const lean=recipe('inscriptions');lean.keep_payload=false;
const item=GatewayTableMatch.create(lean).apply(sequence).rows[0];
assert.equal(item.id,a.id);assert.equal(item.content_sha256,a.content_sha256);
assert.equal(item.body_hex,undefined);assert.equal(item.payload_hex,undefined);
const custom=recipe('inscriptions');custom.match.prefix[2].push=hex('xyz');custom.formulas.push('size = BYTE_LEN(data)');
const generic=GatewayTableMatch.create(custom).apply(direct([[witness(first+first.replace('6f7264',hex('xyz')))]]));
assert.equal(generic.rows.length,1);assert.equal(generic.rows[0].size,'8');

const checked=direct([[witness(start+'68')]]);
const w=checked.witnesses[0];
checked.operations=[['00',''],['63',null],['036f7264','6f7264'],['68',null]].map(([token_bytes,data],token_index)=>({
  ...w,token_index,opcode:parseInt(token_bytes.slice(0,2),16),offset:w.data_offset+[0,1,2,6][token_index],
  token_bytes,is_push:data!==null,data,length:token_bytes.length/2
}));
assert.equal(create('inscriptions').apply(checked).rows.length,1);
for(const mutate of [
  b=>b.witnesses.pop(),b=>b.inputs.pop(),b=>b.operations.splice(1,1),b=>b.operations[2].offset++,
  b=>b.witnesses[0].txid=sha('wrong'),b=>b.operations[0].block_hash=sha('fork')
]){
  const changed=structuredClone(checked);mutate(changed);
  assert.throws(()=>create('inscriptions').apply(changed));
}
const claims=direct([[witness(first+first+inscription('00.bitmap')+inscription('1.bitmap','text/html')+
  inscription('792436.bitmap')+inscription('1.BITMAP')+inscription('1.bitmap\n')+inscription('é.bitmap')+inscription('7.bitmap','text/plain;bad'))]]);
const ds=create('districts');
const result=ds.apply(claims);
assert.deepEqual(result.rows.map(r=>r.reason),[
  'first_qualifying_canonical_reveal','already_claimed','noncanonical_district','media_type_required',
  'future_block','noncanonical_claim','noncanonical_claim','invalid_ascii','media_type_required']);
assert.equal(result.rows[1].winner_id,accepted);
const media=direct([[witness(
  inscription('8.bitmap','text/plain; charset=UTF-8; CHARSET="UTF-8"')+
  inscription('9.bitmap','text/plain; charset=UTF-8; charset=ASCII')+
  inscription('10.bitmap','text/plain; a="quoted;value";')+
  inscription('11.bitmap','text/plain; a="line\nbreak"')+
  inscription('12.bitmap','text/plain; {ok}=yes; charset*=utf-8\'\'unicode')+
  inscription('13.bitmap','\ufefftext/plain'))]]);
assert.deepEqual(create('districts').apply(media).rows.map(r=>r.status),[
  'selected','rejected','selected','rejected','selected','rejected']);
assert.throws(()=>ds.apply(block(origin+2,[])),/Nonconsecutive/);
assert.equal(ds.head.height,origin);
assert.equal(ds.apply(block(origin+1,[[witness(first)]])).rows[0].reason,'already_claimed');
const mid=create('districts');
assert.equal(mid.apply(block(origin+1,[[witness(first)]])).state,'partial');
assert.equal(mid.head,null);
assert.equal(mid.apply(empty).state,'ready');

function evidence(count=2){
  return {
    hashAt:height=>sha(height),
    counts:new Map([[0,{height:0,block_hash:sha(0),transaction_count:count}]]),
    locations:new Map([[accepted,{verified:true,receipt:sha('receipt'),parent_id:accepted,parent_block_hash:sha(origin),
      txid:A,output_index:0,as_of:origin,block_hash:sha(origin)}]])
  };
}
function registered(){
  const instance=create('parcels');
  assert.equal(instance.apply(direct([[witness(first)]])).state,'ready');
  return instance;
}
const spend=block(origin+1,[[witness(second+second)]]);
const ledger=registered();
assert.equal(ledger.apply(spend).message,'transaction_count_evidence_required');
assert.equal(ledger.head.height,origin);
const absent=evidence();absent.locations.clear();
assert.equal(ledger.apply(spend,absent).message,'parent_proof_evidence_unavailable');
assert.equal(ledger.head.height,origin);
const valid=ledger.apply(spend,evidence());
assert.deepEqual(valid.rows.map(r=>r.status),['selected','rejected']);
assert.equal(valid.rows[0].parent_id,accepted);
assert.equal(valid.rows[0].spend_input,0);
assert.equal(valid.rows[1].reason,'already_claimed');
assert.equal(registered().apply(spend,evidence(1)).rows[0].reason,'transaction_out_of_range');
const wrong=block(origin+1,[[witness(inscription('1.0.bitmap','text/plain',parent(B)))]]);
assert.equal(registered().apply(wrong,evidence()).rows[0].reason,'recognized_parent_not_declared');
const wrongSpend=structuredClone(spend);wrongSpend.inputs[1].prev_txid=sha('another');
assert.equal(registered().apply(wrongSpend,evidence()).rows[0].reason,'parent_not_consumed_by_reveal');
const moved=block(origin+1,[[[]],[witness(second)]]);
assert.equal(registered().apply(moved,evidence()).state,'partial','Never credit another spender in this block');
const bound=evidence();
bound.locations.get(accepted).offset=0;
moved.outputs=moved.transactions.map(tx=>({...tx,output_index:0,value_sats:42}));
assert.equal(registered().apply(moved,bound).rows[0].reason,'parent_not_consumed_by_reveal');
moved.inputs[2].prev_txid=moved.transactions[1].txid;
assert.equal(registered().apply(moved,bound).rows[0].same_block_hops,1);
moved.outputs[1].value_sats=0;
assert.equal(registered().apply(moved,bound).state,'partial','Fee destination needs additional replay');
const missingInput=structuredClone(spend);
delete missingInput.inputs[1].prev_txid;
assert.equal(registered().apply(missingInput,bound).state,'partial');
const fork=evidence();fork.hashAt=()=>sha('fork');
assert.equal(registered().apply(spend,fork).state,'partial');
const unrelated=evidence();unrelated.locations.get(accepted).parent_block_hash=sha('fork');
assert.equal(registered().apply(spend,unrelated).state,'partial');
const unknown=create('parcels');
assert.equal(unknown.apply(direct([[witness(first+second)]]),evidence()).state,'partial');
assert.equal(unknown.head,null,'Pending evidence cannot advance either ledger');
console.log('PASS synthetic ordered matches, repeated tags, nested positions, editable definitions, malformed pushes, Lean, Full, registration order and proof gating');
