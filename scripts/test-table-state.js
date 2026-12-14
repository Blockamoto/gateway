'use strict';
// node scripts/test-table-state.js
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {createHash} = require('node:crypto');
require('../ui/shell/table-expressions.js');
const state = require('../ui/shell/table-state.js');
const recipe = require('../examples/table-state-utxo.json');
const oracle = require('../testdata/table-header-reference-079.json').rows;
const digest = bytes => createHash('sha256').update(bytes).digest();
const hash = bytes => digest(digest(bytes)).reverse().toString('hex');
const id = n => n.toString(16).padStart(64,'0');
const apply = (state, block) => state.apply(block, block.block_hash);
const out = (value_sats,script_pubkey='51') => ({value_sats,script_pubkey});
const input = (prev_txid,prev_vout=0) => ({prev_txid,prev_vout});
const origin = input(id(0),0xffffffff);
function transaction(txid, inputs, outputs) {
  return {txid, coinbase:inputs[0].prev_txid === id(0), input_count:inputs.length,
    output_count:outputs.length, inputs:inputs.map((x,input_index)=>({...x,input_index})),
    outputs:outputs.map((x,output_index)=>({...x,output_index}))};
}
function block(height,prev,block_hash,...txs) {
  return {height, block_hash, previous_hash:prev, transaction_count:txs.length,
    transactions:txs.map((t,tx_index)=>({...t,tx_index}))};
}

// Decode the archived single-transaction, single-output wire fixtures here,
// independently of the projection under test. Both use legacy serialization.
function real(height) {
  const raw=fs.readFileSync(path.join(__dirname,'../experiment-b/fixtures',height+'.raw'));
  const header=raw.subarray(0,80), tx=raw.subarray(81);
  assert.equal(raw[80],1);
  assert.equal(hash(header),oracle[height].block_hash);
  assert.equal(hash(tx),Buffer.from(header.subarray(36,68)).reverse().toString('hex'));
  assert.equal(tx[4],1);
  const prev=input(Buffer.from(tx.subarray(5,37)).reverse().toString('hex'),tx.readUInt32LE(37));
  const at=42+tx[41]+4;
  assert.equal(tx[at],1);
  const amount=tx.readBigUInt64LE(at+1).toString(), size=tx[at+9];
  assert.equal(at+10+size+4,tx.length);
  return block(height,Buffer.from(header.subarray(4,36)).reverse().toString('hex'),hash(header),
    transaction(hash(tx),[prev],[out(amount,tx.subarray(at+10,at+10+size).toString('hex'))]));
}
const genesis=real(0), one=real(1);
const prev=one.transactions[0].txid;
const two=block(2,one.block_hash,id(102),
  transaction(id(21),[origin],[out(200),out(0),out(1,'6a01ff'),out(1,'51'.repeat(10001))]),
  transaction(id(22),[input(prev)],[out(123456789),out(987654321,'')]),
  transaction(id(23),[input(id(22))],[out(123456780)]));
function ready(spec=recipe) {
  const s=state.create(spec);
  apply(s,genesis);
  apply(s,one);
  return s;
}
{
  const s=state.create(recipe);
  assert.equal(s.head(),null);
  assert.equal(s.status(prev,0,null),'unknown');
  assert.throws(()=>apply(s,one),/disconnected/);
  const h0=apply(s,genesis);
  assert.equal(s.status(genesis.transactions[0].txid,0,h0),'excluded');
  assert.deepEqual(s.entries('live',h0),[]);
  const h1=apply(s,one);
  assert.equal(s.status(prev,0,h1),'unspent');
  assert.equal(s.status(prev,0,h0),'unknown');
  assert.equal(s.status(prev,1,h1),'unknown');
  assert.throws(()=>s.entries('live',h0),/stale/);
  assert.deepEqual(s.tables(),['anchors','live','history','spends']);
  const live=s.get('live',[prev,0],h1);
  assert.equal(live.value_sats,'5000000000');
  assert.equal(live.script_pubkey,one.transactions[0].outputs[0].script_pubkey);
  live.status='spent';
  assert.equal(s.get('live',[prev,0],h1).status,'unspent');
  assert.throws(()=>s.apply(two,id(100)),/selected/);
  assert.throws(()=>apply(s,{...two,previous_hash:id(101)}),/disconnected/);
  assert.throws(()=>apply(s,{...two,height:3}),/disconnected/);
  for(const change of [
    t=>t.transactions[1].inputs[0].prev_txid=id(999),
    t=>t.transactions[2].inputs[0].prev_txid=prev, // already consumed in this block
    t=>t.transactions[2].inputs[0].prev_vout=8,
    t=>t.transactions[1].outputs[0].output_index=1,
    t=>t.transactions[2].outputs[0].txid=id(24),
    t=>t.transactions[2].outputs[0].value_sats='12345678901',
    t=>t.transactions[2].outputs[0].value_sats=Number.MAX_SAFE_INTEGER+1,
    t=>delete t.transactions[1].outputs[0].script_pubkey,
    t=>delete t.transactions[2].inputs[0].prev_vout,
    t=>t.transactions[1].outputs.pop()
  ]) {
    const t=structuredClone(two);
    change(t);
    assert.throws(()=>apply(s,t));
    assert.deepEqual(s.head(),h1);
    assert.deepEqual(s.entries('spends',h1),[]);
    assert.equal(s.status(prev,0,h1),'unspent');
    assert.equal(s.entries('history',h1).length,2);
  }
  const h2=apply(s,two);
  assert.equal(s.status(prev,0,h2),'spent');
  assert.equal(s.status(id(21),1,h2),'unspent');
  for(const output of [2,3])assert.equal(s.status(id(21),output,h2),'excluded');
  assert.equal(s.status(id(22),0,h2),'spent');
  assert.equal(s.get('live',[id(22),1],h2).script_pubkey,'');
  assert.equal(s.get('history',[2,1,0],h2).spent_by.tx_index,2);
  const spend=s.get('spends',[2,2,0],h2);
  assert.equal(spend.funding_tx_index,1);
  assert.equal(spend.funding_block_hash,two.block_hash);
  assert.equal(spend.value_sats,'123456789');
  assert.equal(s.get('spends',[2,1,0],h2).funding_block_hash,one.block_hash);
  assert.equal(s.entries('live',h2).length,4);
  assert.deepEqual(s.rewind(h1),h1);
  assert.equal(s.status(prev,0,h1),'unspent');
  assert.equal(s.status(id(22),0,h1),'unknown');
  const replacement=apply(s,{...two,block_hash:id(1002)});
  assert.equal(s.status(id(22),1,h2),'unknown');
  assert.equal(s.status(id(22),1,replacement),'unspent');
  assert.throws(()=>s.rewind(h2),/Unknown/);
}
{
  const t=block(2,one.block_hash,id(102),one.transactions[0]);
  assert.throws(()=>apply(ready(),t),/Duplicate/);
  const choices=globalThis.GatewayExpressions.compile({columns:{},formulas:recipe.formulas});
  for(const [height,block_hash] of [
    [91842,'00000000000a4d0a398161ffc163c503763b1f4360639393e0e4c8e300e0caec'],
    [91880,'00000000000743f190a18c5577a3c2d2a1f610ae9601ac046a38084ccb7cd721']
  ]) {
    const test=args=>choices.evaluate('transactions',{height,block_hash,coinbase:true,...args}).replace_live;
    assert.equal(test({}),true);
    assert.equal(test({height:height-1}),false);
    assert.equal(test({block_hash:id(100)}),false);
    assert.equal(test({coinbase:false}),false);
  }
  // Reproduce the exceptional duplicate shape at a constructed earlier height.
  const changed=structuredClone(recipe);
  changed.formulas.find(f=>f.source.startsWith('replace_live')).source='replace_live = AND(coinbase, height = 2)';
  const s=ready(changed), h1=s.head(), h2=apply(s,t);
  assert.equal(s.get('history',[1,0,0],h2).status,'replaced');
  assert.equal(s.get('live',[prev,0],h2).height,2);
  s.rewind(h1);
  assert.equal(s.get('live',[prev,0],h1).height,1);
}
console.log('PASS Table ordered state: raw Genesis and 1, same-block spends, missing evidence, exclusions, duplicate IDs, undo and alternate branch.');

{
// Independent v0.7.9 destination vectors from address_decode_076_test.go
// and index_address_p2pk_076_test.go. Bare public keys remain their own keys.
  const addresses=require('../examples/table-state-address.json');
  const compressed='0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
  const expanded='04'+compressed.slice(2)+'483ada7726a3c4655da4fbfc0e1108a8fd17b448a68554199c47d08ffb10d4b8';
  const vectors=[
    ['76a91462e907b15cbf27d5425399ebf6f0fb50ebb88f1888ac','1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa'],
    ['a914b472a266d0bd89c13706a4132ccfb16f7c3b9fcb87','3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy'],
    ['0014751e76e8199196d454941c45d1b3a323f1433bd6','bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4'],
    ['5120'+compressed.slice(2),'bc1p0xlxvlhemja6c4dqv22uapctqupfhlxm9h8z3k2e72q4k9hcz7vqzk5jj0'],
    ['21'+compressed+'ac',compressed],
    ['41'+expanded+'ac',expanded],
    ['76a914751e76e8199196d454941c45d1b3a323f1433bd688ac','1BgGZ9tcN4rm9KBzDn7KprQz87SZ26SAMH']
  ];
  const first=vectors[0][1];
  const s=ready(addresses);
  const h1=s.head();
  const keyAtOne=one.transactions[0].outputs[0].script_pubkey.slice(2,-2);
  assert.equal(s.get('balances',[keyAtOne],h1).value_sats,'5000000000');
  const created=block(2,one.block_hash,id(102),transaction(id(202),[origin],[
    ...vectors.map(([script])=>out(10,script)),
    out(7,'2102'+'00'.repeat(32)+'ac'),out(10,'41'+expanded.slice(0,66)+'00'.repeat(32)+'ac'),
    out(9,'6a'),out(0,'51'),out(4,vectors[0][0])
  ]));
  const h2=apply(s,created);
  assert.equal(s.entries('payments',h2).length,2+vectors.length+1);
  for(const [i,[script,destination]] of vectors.entries()) {
    const record=s.get('payments',[2,0,i],h2);
    assert.equal(record.script_pubkey,script);
    assert.equal(record.destination,destination);
    assert.equal(s.get('balances',[destination],h2).value_sats,i===0?'14':'10');
  }
  assert.deepEqual(s.holdings(first,h2).map(x=>x.value_sats),['10','4']);
  const sparse=structuredClone(created);
  delete sparse.transactions[0].inputs;
  const projected=state.project(addresses,sparse,sparse.block_hash);
  assert.deepEqual(projected.rows,s.entries('payments',h2).filter(row=>row.height===2));
  assert.equal(Object.hasOwn(projected.rows[0],'status'),false);
  assert.throws(()=>state.project(addresses,sparse,id(100)),/selected/);
  const miss=state.project(addresses,two,two.block_hash);
  assert.deepEqual(miss,{height:2,block_hash:two.block_hash,rows:[]});
  const spent=block(3,h2.block_hash,id(103),transaction(id(303),[origin],[out(50)]),
    transaction(id(304),[input(id(202)),input(id(202),vectors.length+4)],[out(12,vectors[1][0])]));
  const h3=apply(s,spent);
  assert.equal(s.get('balances',[first],h3).value_sats,'0');
  assert.equal(s.get('balances',[vectors[1][1]],h3).value_sats,'22');
  assert.equal(s.get('balances',[keyAtOne],h3).value_sats,'5000000000');
  assert.deepEqual(s.holdings(first,h3),[]);
  assert.equal(s.get('payments',[2,0,0],h3).destination,first);
  assert.throws(()=>s.holdings(first,h2),/stale/);
  s.rewind(h2);
  assert.equal(s.get('balances',[first],h2).count,2);
  assert.equal(s.get('balances',[first],h2).value_sats,'14');
}
console.log('PASS address templates from 0.7.9, sparse payments, inactive holders, zero balance and rollback.');

const ranges=require('../examples/table-state-ranges.json');
const rs2=block(2,one.block_hash,id(102),
  transaction(id(221),[origin],[out(5000000002)]),
  transaction(id(222),[input(prev)],[out(200),out(4999999797)]));
const rs3=block(3,rs2.block_hash,id(103),
  transaction(id(331),[origin],[out(5000000003)]),
  transaction(id(332),[input(id(222),1),input(id(222))],[out(50),out(4999999945)]),
  transaction(id(333),[input(id(332),1)],[out(4999999748,'6a'),out(196)]));

function coverage(s,h) {
  const locations=s.entries('locations',h).sort((a,b)=>Number(a.start)-Number(b.start));
  let start=0n;
  const grouped=new Map();
  for(const item of locations) {
    assert.equal(item.start,start.toString());
    assert.ok(BigInt(item.length)>0n);
    for(const offset of [0n,BigInt(item.length)-1n]) {
      const found=s.locate(start+offset,h);
      assert.equal(found.offset,(BigInt(item.offset)+offset).toString());
      if(item.output_index !== undefined) {
        const back=s.at([item.height,item.tx_index,item.output_index],found.offset,h);
        assert.equal(back.number,found.number);
      }
    }
    if(item.status==='unspent') {
      const k=item.txid+':'+item.output_index;
      grouped.set(k,(grouped.get(k) || 0n) + BigInt(item.length));
    } else assert.equal(s.get('losses',[item.start],h).status,item.status);
    start+=BigInt(item.length);
  }
  assert.equal(start.toString(),h.next_unit);
  for(const item of s.entries('live',h)) {
    const k=item.txid+':'+item.output_index;
    assert.equal((grouped.get(k) || 0n).toString(),item.value_sats);
    grouped.delete(k);
  }
  assert.equal(grouped.size,0);
}
{
  const s=ready(ranges);
  const h1=s.head();
  coverage(s,h1);
  assert.equal(s.locate(0,h1).status,'genesis_unspendable');
  assert.equal(s.locate(4999999999,h1).offset,'4999999999');
  assert.equal(s.locate(5000000000,h1).txid,prev);
  const dest=one.transactions[0].outputs[0].script_pubkey.slice(2,-2);
  assert.equal(s.locate(9999999999,h1).destination,dest);
  assert.equal(s.holdings(dest,h1)[0].txid,prev);
  assert.equal(s.at([1,0,0],5000000000,h1),null);
  assert.equal(s.locate(10000000000,h1),null);
  const h2=apply(s,rs2);
  coverage(s,h2);
  assert.equal(s.locate(9999999997,h2).txid,id(221));
  assert.equal(s.locate(9999999997,h2).offset,'5000000000');
  assert.equal(s.locate(9999999999,h2).status,'lost');
  assert.equal(s.locate(9999999999,h2).offset,'0');
  assert.equal(h2.lost,'1');
  assert.equal(s.get('ranges',[2,0,0,1],h2).length,'2');
  assert.equal(s.at([1,0,0],4999999997,h2).number,'9999999997');
  assert.throws(()=>s.at([2,0,0],1,h1),/stale/);
  assert.throws(()=>s.locate(1,h1),/stale/);

  // A last-row allocation failure must not leak issued units, spends or losses.
  const excess=structuredClone(rs3);
  excess.transactions[0].outputs[0].value_sats++;
  assert.throws(()=>apply(s,excess),/allocation/);
  assert.deepEqual(s.head(),h2);
  coverage(s,h2);
  assert.equal(s.get('spends',[3,1,0],h2),null);

  const h3=apply(s,rs3);
  coverage(s,h3);
  assert.equal(s.at([3,1,1],4999999747,h3).number,'5000000000');
  assert.equal(s.locate(5000000000,h3).status,'burned');
  assert.equal(s.locate(5000000001,h3).txid,id(333));
  assert.equal(s.locate(5000000198,h3).offset,'5000000000');
  assert.equal(s.locate(5000000197,h3).offset,'5000000002');
  assert.equal(s.at([3,0,0],5000000002,h3).number,'5000000197');
  assert.equal(h3.lost,'1');
  s.rewind(h1);
  coverage(s,h1);
  assert.equal(s.locate(5000000000,h1).status,'unspent');
  assert.equal(s.at([3,0,0],5000000002,h1),null);
}
{
  const changed=structuredClone(ranges);
  changed.allocation.retain=false;
  changed.allocation.reserve='head';
  changed.allocation.combine='issued-last';
  const s=ready(changed);
  const h2=apply(s,rs2);
  assert.equal(s.at([1,0,0],0,h2),null);
  assert.equal(s.locate(5000000000,h2).status,'lost');
  assert.equal(s.at([2,0,0],0,h2).number,'5000000001');
  assert.equal(s.at([2,1,0],0,h2).number,'5000000003');
  assert.equal(s.locate(5000000002,h2).offset,'1');
  const duplicate=structuredClone(ranges);
  duplicate.formulas.find(f=>f.source.startsWith('replace_live')).source='replace_live = AND(coinbase, height = 2)';
  const d=ready(duplicate);
  const h=apply(d,block(2,one.block_hash,id(102),one.transactions[0]));
  coverage(d,h);
  assert.equal(d.locate(5000000000,h).status,'bip30_destroyed');
  assert.equal(d.locate(5000000000,h).replaced_by.height,2);
  assert.equal(d.locate(10000000000,h).status,'unspent');
  const issuance=globalThis.GatewayExpressions.compile({columns:{},formulas:ranges.formulas});
  for(const [height,issued] of [[209999,5000000000n],[210000,2500000000n],[6720000,1n],[6930000,0n],[13900000,0n]])
    assert.equal(issuance.evaluate('blocks',{height}).issued,issued);
}
console.log('PASS editable range rules, fee order, split/merge, terminal locations, both directions and atomic rollback.');

{
  const headers=[genesis,one].map((b,i)=>({...b,header_hex:fs.readFileSync(
    path.join(__dirname,'../experiment-b/fixtures',i+'.raw')).subarray(0,80).toString('hex')}));
  const s=state.create(recipe);
  const h0=apply(s,headers[0]);
  for(const change of [
    b=>b.header_hex=b.header_hex.slice(0,-1)+'f',
    b=>b.header={height:3},
    b=>b.transactions[0].height=2,
    b=>b.transactions[0].block_hash=id(20),
    b=>b.transactions[0].outputs[0].script_length=5,
    b=>b.transactions[0].txid=id(101),
    b=>b.transactions[0].outputs[0].height=3
  ]) {
    const bad=structuredClone(headers[1]);
    change(bad);
    assert.throws(()=>apply(s,bad));
    assert.deepEqual(s.head(),h0);
  }
  const h1=apply(s,headers[1]);
  const reordered=Object.fromEntries(Object.entries(recipe).reverse());
  assert.equal(state.create(reordered).revision,s.revision);
  const hWrong={...h1,recipe_revision:state.create(ranges).revision};
  assert.throws(()=>s.entries('history',hWrong),/stale/);
  assert.equal(s.status(prev,0,hWrong),'unknown');
  for(const change of [
    r=>r.invalid_property=42,
    r=>r.remove.when='unavailable',
    r=>r.insert.replace='value_sats',
    r=>r.formulas[0].source='consume = IF(TRUE, TRUE, nonexistent)',
    r=>r.formulas.push({scope:'transactions',source:'tx_index = 0'}),
    r=>r.formulas.push({scope:'inputs',source:'Status = FALSE'}),
    r=>r.allocation.reserve='arbitrary',
    r=>r.savepoints.every=[300]
  ]) {
    const invalid=structuredClone(ranges);
    change(invalid);
    assert.throws(()=>state.create(invalid));
  }
}
{
  const s=ready(ranges);
  let anchor=s.head();
  for(let height=2;height<=576;height++) {
    const next=block(height,anchor.block_hash,id(10000+height),transaction(id(20000+height),[origin],[out(5000000000)]));
    anchor=apply(s,next);
    if(height===575) assert.deepEqual(s.savepoints(anchor).map(a=>a.height),[288,432,552,564]);
  }
  assert.deepEqual(s.savepoints(anchor).map(a=>a.height),[432,564,576]);
  assert.throws(()=>s.rewind(s.get('anchors',[287],anchor)),/window/);
  assert.deepEqual(s.head(),anchor);
  const h288=s.rewind(s.get('anchors',[288],anchor));
  assert.equal(h288.height,288);
  assert.equal(s.get('anchors',[289],h288),null);
  assert.equal(s.entries('live',h288).length,288);
  coverage(s,h288);
}
console.log('PASS header and recipe integrity, 12/144 recovery markers and 288-transition rewind boundary.');
