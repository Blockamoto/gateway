'use strict';
// Contract checks for a verified, paged, cross-chunk transaction lookup.
const assert=require('node:assert/strict');
require('../ui/shell/table-find.js');
const {parse,search}=globalThis.GatewayTableFind;
const txid='a'.repeat(64),other='b'.repeat(64);
const source={id:'1'.repeat(64),revision:'2'.repeat(64),state:'ready',from:0,to:170,verified_through:170,
  fields:['header','transactions','inputs','outputs'],segments:3};
const funding={height:9,tx_index:0,block_hash:'3'.repeat(64),txid,output_index:0,spendable:true};
const spend={height:170,tx_index:1,input_index:0,block_hash:'4'.repeat(64),txid:other,prev_txid:txid,prev_vout:0};
const out=txid+':0';
const pages=()=>[
  {...source,page_from:0,through:63,rows:[funding],spends:[],next_cursor:1},
  {...source,page_from:64,through:127,rows:[],spends:[],next_cursor:2},
  {...source,page_from:128,through:170,rows:[],spends:[spend]}
];
async function find(text,modify=()=>{},s=source){
  const all=pages(),trace=[];
  modify(all);
  const result=await search(s,text,async q=>{
    assert.equal(q.revision,source.revision);
    assert.equal(q.id,source.id);
    assert.equal(q.scope,'find');
    assert.equal(q.cursor,trace.length);
    const page=all[q.cursor];
    return {txid_matches:page.rows.length,...page};
  },new AbortController().signal,h=>trace.push(h));
  assert.deepEqual(trace,[63,127,170]);
  return result;
}
(async()=>{
  assert.deepEqual(parse('   '+out.toUpperCase()+' '),{txid,vout:0});
  assert.deepEqual(parse('170.1.0'),{input_height:170,tx_index:1,input_index:0});
  for(const t of [txid+':01',txid+':-1',txid+':4294967296','1..3','170.1','170.01.0','a'.repeat(63),'','-1.1.1'])
    assert.throws(()=>parse(t));
  const result=await find(out);
  assert.equal(result.state,'spent');
  assert.deepEqual(result.rows.map(r=>[r.role,r.height]),[['Output',9],['Spend',170]]);
  assert.deepEqual(await find('170.1.0',a=>a[0].input=spend),result);
  await assert.rejects(find('170.1.0',a=>{a[0].input=spend;a[2].spends=[];}),/original input/);
  assert.equal((await find(out,a=>a[2].spends=[])).state,'unspent');
  assert.equal((await find(out,a=>{a[2].spends=[];a[0].rows=[{...funding,spendable:false}];})).state,'unknown');
  const fewer={...source,fields:['header','transactions','outputs']};
  assert.equal((await find(out,a=>a.forEach(p=>{p.fields=fewer.fields;p.spends=[];}),fewer)).state,'unknown');
  assert.equal((await find(out,a=>a[0].rows=[])).state,'spent');
  assert.equal((await find(out,a=>a[1].txid_matches=1)).state,'ambiguous');
  await assert.rejects(find(out,a=>a[0].txid_matches=0),/occurrence count/);
  assert.equal((await find(txid,a=>a.forEach(p=>{p.rows=[];p.spends=[];}))).state,'empty');
  assert.equal((await find(out,a=>a[1].rows=[{...funding,height:70}])).state,'ambiguous');
  assert.equal((await find(out,a=>{a[0].spends=[{...spend,height:2}];a[2].spends=[];})).state,'ambiguous');
  for(const corrupt of [
    a=>a[1].page_from++,a=>a[2].through--,a=>a[1].state='resume',a=>a[0].next_cursor=0,
    a=>delete a[1].next_cursor,a=>a[2].revision='f'.repeat(64),a=>a[1].id='f'.repeat(64),
    a=>a[0].rows=[{...funding,txid:other}],a=>a[2].spends=[{...spend,prev_vout:2}],
    a=>a[0].rows=[{...funding,height:80}],a=>a[2].spends=[{...spend,coinbase:true}],
    a=>a[0].rows=Array(1025).fill(funding)
  ])await assert.rejects(find(out,corrupt));
  const abort=new AbortController();
  await assert.rejects(search(source,out,async q=>{abort.abort();return pages()[q.cursor];},abort.signal),{name:'AbortError'});
  console.log('PASS long-run Find. Forward and reverse, original positions, empty, missing inputs, duplicate IDs, gaps, changed source and cancellation.');
})().catch(e=>{console.error(e);process.exitCode=1;});
