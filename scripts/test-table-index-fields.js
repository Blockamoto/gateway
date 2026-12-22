'use strict';
// Verify the shipped text through Table's JS validator, QuickJS and formula
// evaluator. --full compares every transaction and reveal in the later fixture.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { root, prepare, sha256 } = require('./table-test-workbook.js');
require('../ui/shell/table-field-library.js');
const { decode } = require('./test-table-match-real.js');
const chain = require('./table-history-examples').template('chain');
const outpoints = require('./table-history-examples').template('outpoints');
const scripts = require('../examples/table-index-scripts.json');
const subsidy = require('../examples/table-index-issuance.json');
const address = require('../examples/table-index-address.json');
const blockID = raw => Buffer.from(sha256(Buffer.from(sha256(raw.subarray(0,80)), 'hex')), 'hex').reverse().toString('hex');
const one = async (book,scope,data,position=0,refs={},ordered={}) =>
  (await book.evaluate(scope,[{ data, position, refs, ordered }]))[0];

async function blockFacts(raw,height,chainBook,outBook,full=true) {
  const hash = blockID(raw);
  const block = decode(raw,height,hash,true);
  const { transactions, inputs, outputs, transaction_count } = block;
  const header_hex = raw.subarray(0,80).toString('hex'), timestamp = raw.readUInt32LE(68);
  const header = await one(chainBook,'blocks',{header_hex,timestamp},height);
  assert.equal(header['Block coordinate'],String(height));
  assert.equal(header['Block time UTC'],new Date(timestamp * 1000).toISOString().replace('.000',''));
  assert.equal(header['Bits hex'],raw.readUInt32LE(72).toString(16).padStart(8,'0'));
  const ordered = Object.fromEntries(['input_count','output_count','flag','stripped_size'].map(k=>[k,transactions.map(row=>row[k])]));
  const refs = { 'parent_block.height':height, 'parent_block.header_hex':header_hex, 'parent_block.transaction_count':transaction_count };
  const strip = transactions[0].offset + transactions.reduce((n,tx)=>n+tx.stripped_size,0);
  const totals = Array(transaction_count).fill(0n);
  for (const output of outputs) totals[output.tx_index]+=output.value_sats;
  const last = transactions.length-1;
  const projected = [];
  const sample = (full ? transactions : transactions.slice(-2)).slice().reverse();
  for(let i=0;i<sample.length;i+=64) {
    const rows=sample.slice(i,i+64).map(data=>({data,refs,ordered,position:data.tx_index}));
    const results = await chainBook.evaluate('transactions',rows);
    for(const [n,res] of results.entries()) {
      const {data:tx,position:p}=rows[n];
      assert.equal(res['TX coordinate'],p+'.'+height);
      assert.equal(res['Output sats'],totals[p]);
      projected[p]=res;
      assert.equal(res['Virtual bytes'],BigInt(Math.ceil(tx.weight / 4)));
      for(const [key,expected] of Object.entries({
        'Block input count':inputs.length, 'Block output count':outputs.length,
        'Block witness TX count':transactions.filter(t=>t.has_witness).length,
        'Block stripped bytes':strip,'Block weight':3*strip+raw.length,'Block virtual bytes':Math.ceil((3*strip+raw.length)/4)
      })) assert.equal(res[key],p===last?BigInt(expected):null, key+' at '+height+'.'+p);
    }
  }
  if(full){
    const refs=GatewayExpressions.transactionValues(chainBook.engine.fields.flatMap(f=>f.children),
      transactions,projected,transaction_count);
    const merged=await one(chainBook,'blocks',{header_hex,timestamp},height,refs);
    const amount=outputs.reduce((sum,o)=>sum+o.value_sats,0n);
    assert.equal(merged['Block output sats'],amount);
    assert.equal(merged['Cumulative output sats'],height===0?amount:null);
  }
  if(height===0||height===170) {
    const outputRefs = tx => ({ 'parent_tx.txid': tx.txid, 'parent_tx.tx_index': tx.tx_index,
      'parent_tx.coinbase': tx.tx_index===0, 'parent_block.height':height });
    const first = await one(outBook,'inputs',inputs[0],0,outputRefs(transactions[0]));
    assert.equal(first['Previous outpoint'],null);assert.equal(first['TXIO input key'],null);
    assert.equal(first['Coinbase hex'],inputs[0].script_sig);
    // 0.7.9 scans every byte. Genesis' 69-byte push length is a printable E.
    if(height===0) assert.equal(first['Coinbase text'],'EThe Times 03/Jan/2009 Chancellor on brink of second bailout for banks');
    const tx=transactions.at(-1), coins=outputs.filter(o=>o.tx_index===tx.tx_index);
    const values = {value_sats:coins.map(o=>o.value_sats)};
    const t=await one(outBook,'transactions',tx,tx.tx_index,{'parent_block.height':height,'parent_block.block_hash':hash});
    assert.equal(t['UTXO transaction key'],sha256(JSON.stringify('transaction:'+tx.tx_index+'.'+height)));
    assert.equal(t['UTXO bridge key'],sha256(JSON.stringify('outpoint-transaction:'+tx.txid)));
    for (const c of [...coins].reverse()) {
      const n=c.output_index;
      const out=await one(outBook,'outputs',c,n,outputRefs(tx),values);
      const coordinate=n+'.'+tx.tx_index+'.'+height;
      assert.equal(out['Output coordinate'],coordinate);
      assert.equal(out.Outpoint,tx.txid+':'+n);
      assert.equal(out['Output lookup key'],sha256(tx.txid+':'+n));
      assert.equal(out['TXIO output key'],sha256('txio-v2:output:'+coordinate));
      assert.equal(out['UTXO position key'],sha256(JSON.stringify('output:'+coordinate)));
      assert.equal(out['Output sats so far'],coins.slice(0,n+1).reduce((sum,c)=>sum+c.value_sats,0n));
      assert.equal(out['Creation eligible'],height>0);
      assert.equal(out['Eligible amount'],height?c.value_sats:null);
    }
    if(height===170){
      const spent=inputs.at(-1);
      const r=await one(outBook,'inputs',spent,0,outputRefs(tx));
      assert.equal(r['Coinbase text'],null);assert.equal(r['Input coordinate'],'i0.1.170');
      assert.equal(r['Previous outpoint'],spent.prev_txid+':0');
      assert.equal(r['Spend lookup key'],sha256(spent.prev_txid+':0'));
      assert.equal(r['TXIO input key'],sha256('txio-v2:input:i0.1.170'));
      assert.equal(r['Pending reference key'],sha256('txio-v2:unresolved:i0.1.170'));
      assert.equal(totals[1],5000000000n);
    }
  }
  return block;
}
async function blockSizeCases(){
  // Select only the end of the chain, as a user adding Block virtual bytes would.
  const {book,rows}=GatewayTableFieldLibrary.join([chain]);
  const library=GatewayTableFieldLibrary.library(await prepare(book),rows);
  const blank=await prepare({formulas:[],functions:[]});
  const plan=library.select(blank,['transactions/block virtual bytes']);
  const totals=await prepare(plan.book);
  plan.verify(totals.engine);
  const fields=totals.engine.fields;
  assert.deepEqual(fields.map(f=>f.name),['Block stripped bytes','Block weight','Block virtual bytes']);
  assert.deepEqual(fields.filter(f=>f.calls.includes('POSITION')).map(f=>f.name),['Block stripped bytes']);
  assert.deepEqual(fields[1].references,['block stripped bytes','offset','length']);
  assert.deepEqual(fields[2].references,['block weight']);

  const refs={'parent_block.header_hex':'00'.repeat(80),'parent_block.transaction_count':2};
  const ordered={stripped_size:[100]};
  const first={position:0,refs,ordered,data:{offset:81,length:120,stripped_size:100}};
  const last={position:1,refs,ordered,data:{offset:201,length:111,stripped_size:100}};
  const sizes=(stripped=null,weight=null,virtual=null)=>
    ({'Block stripped bytes':stripped,'Block weight':weight,'Block virtual bytes':virtual});
  const run=page=>totals.evaluate('transactions',page);
  // 281 stripped bytes, 312 total bytes. Weight 1155 must round up to 289 vbytes.
  assert.deepEqual(await run([last,first]),[sizes(281n,1155n,289n),sizes()]);
  assert.deepEqual(await run([first]),[sizes()]);
  for(const row of [
    {...last,position:null}, {...last,ordered:undefined},
    {...last,ordered:{stripped_size:[]}}, {...last,ordered:{stripped_size:[null]}},
    {...last,refs:{...refs,'parent_block.transaction_count':null}},
    {...last,refs:{...refs,'parent_block.header_hex':null}},
    {...last,data:{...last.data,stripped_size:null}}
  ]) assert.deepEqual(await run([row]),[sizes()]);
  for(const key of ['offset','length']){
    assert.deepEqual(await run([{...last,data:{...last.data,[key]:null}}]),[sizes(281n)]);
  }
}

async function cases(chainBook,outBook,scriptBook){
  for(const timestamp of [0, 951782400, 4107542400, 4294967295]){
    const r = await one(chainBook,'blocks',{timestamp,header_hex:null});
    assert.equal(r['Block time UTC'],new Date(timestamp*1000).toISOString().replace('.000',''));
  }
  const refs = {'parent_block.height':1,'parent_tx.coinbase':false,'parent_tx.txid':'4'.repeat(64),'parent_tx.tx_index':1};
  for(const [script_pubkey,expected] of [['',true],['6a',false],['006a',true],['51'.repeat(10001),false],[null,null]]) {
    const o=await one(outBook,'outputs',{script_pubkey,value_sats:0},0,refs,{value_sats:[0]});
    assert.equal(o['Creation eligible'],expected);
    assert.equal(o['Eligible amount'],expected===true?0n:null);
  }
  for(const [height,hash] of [[91842,'00000000000a4d0a398161ffc163c503763b1f4360639393e0e4c8e300e0caec'],
      [91880,'00000000000743f190a18c5577a3c2d2a1f610ae9601ac046a38084ccb7cd721']]){
    for(const digest of [hash,'0'.repeat(64)]){
      const r=await one(outBook,'transactions',{coinbase:true,txid:'0'.repeat(64)},0,
        {'parent_block.height':height,'parent_block.block_hash':digest});
      assert.equal(r['Duplicate coinbase exception'],digest===hash);
    }
  }
  // The repeated envelope is a separate occurrence. Pushed bytes resembling
  // opcodes are never interpreted as more instructions.
  const open='0063036f7264', part=open+'0101036162630002aabb515f4f68';
  const envelope=async (data,item_count=2,last_item_prefix='c0',p=0)=>
    one(scriptBook,'witnesses',{data,item_count,last_item_prefix},p,{'parent_tx.coinbase':false});
  const full=await envelope('51'+part+open+'68');
  assert.equal(full['Envelope count'],2n);assert.equal(full['First envelope offset'],1n);
  assert.equal(full['First content type hex'],'616263');
  assert.equal(full['First body bytes'],5n);assert.equal(full['First content hash'],sha256(Buffer.from('aabb010f81','hex')));
  assert.equal(full['Reveal script hash'],sha256(Buffer.from('51'+part+open+'68','hex')));
  assert.equal((await envelope(open+'0068'))['First body bytes'],0n);
  assert.equal((await envelope(open+'68'))['First body bytes'],null);
  assert.equal((await envelope('00'+part))['First envelope offset'],1n);
  assert.equal((await envelope(part+'4c02ff'))['Envelope count'],null);
  assert.equal((await envelope(open+'76'+part))['Envelope count'],1n);
  assert.equal((await envelope('4c00634d03006f72644e0000000068'))['Envelope count'],1n);
  assert.equal((await envelope(part,3,'50'))['Envelope count'],1n);
  assert.equal((await envelope(part,2,'50'))['Envelope count'],null);
  assert.equal((await envelope('50',3,'50',2))['Annex candidate'],true);
  assert.equal((await envelope('080063036f72640068'))['Envelope count'],0n);
  const token=await one(scriptBook,'script',{script_start:82,offset:85,data_offset:86,data:'6f7264'});
  assert.deepEqual(token,{'Offset in script':3n,'Push offset in script':4n,'Ord marker':true});
}

async function reveals(block,book,full){
  const records=GatewayTableMatch.create(require('../examples/table-match-inscriptions.json')).apply(block).rows;
  assert(records.length>0);
  const groups = new Map();
  const key=r=>[r.tx_index,r.input_index,r.item_index].join('.');
  for(const r of records){
    const id=key(r);if(!groups.has(id))groups.set(id,[]);groups.get(id).push(r);
  }
  const rows=[];
  for (let i=0;i<block.witnesses.length;){
    const head=block.witnesses[i], n=head.item_count, last=block.witnesses[i+n-1];
    for(const data of block.witnesses.slice(i,i+n)){
      if(full||groups.has(key(data)))rows.push({data:{...data,last_item_prefix:last.data.slice(0,2)},position:data.item_index,
        refs:{'parent_tx.coinbase':data.tx_index===0}});
    }
    i+=n;
  }
  let count=0;
  for(let i=0;i<rows.length;i+=96){
    const page=rows.slice(i,i+96), result=await book.evaluate('witnesses',page);
    for(const [index,fields] of result.entries()){
      const matches=groups.get(key(page[index].data))||[];
      assert.equal(fields['Envelope count']??0n,BigInt(matches.length));
      count+=matches.length;
      const first=matches[0];
      if(!first)continue;
      assert.equal(fields['First envelope offset'],BigInt(first.script_offset));
      if(first.has_body)assert.equal(fields['First content hash'],first.content_sha256);
    }
  }
  assert.equal(count,records.length);
  return count;
}
async function main(){
  const all = [chain, outpoints, scripts, address, subsidy];
  for(const group of all) assert.equal(group.functions.length,group.descriptions.length);
  const everything=await prepare({functions:all.flatMap(t=>t.functions),formulas:GatewayBitcoinFormulas.definitions.concat(all.flatMap(t=>t.formulas))});
  assert.equal(everything.engine.fields.length,111);
  assert.equal(everything.engine.functions.length,0);
  assert.equal(GatewayExpressions.builtins.length,48);
  await blockSizeCases();
  const a=await prepare(chain), b=await prepare(outpoints), c=await prepare(scripts);
  await cases(a,b,c);
  const bytes=fs.readFileSync(path.join(root,'testdata/table-0-170.bin'));
  for(let pos=0,height=0;pos<bytes.length;height++){
    const size=bytes.readUInt32LE(pos+4);
    const raw=bytes.subarray(pos+8,pos+size+8);
    if([0,9,170].includes(height))await blockFacts(raw,height,a,b);
    pos+=size+8;
  }
  const full=process.argv.includes('--full');
  const block=await blockFacts(fs.readFileSync(path.join(root,'docs/bitmap-evidence/genesis-block.raw')),792435,a,b,full);
  const count=await reveals(block,c,full);
  console.log('PASS 109 available formulas and two user examples with the 48 built-ins, UTC and totals, outpoint keys, repeated envelopes and',count,'real reveals at',block.height,
    full?'on all '+block.transactions.length+' transactions and '+block.witnesses.length+' witness rows':'on selected rows');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
