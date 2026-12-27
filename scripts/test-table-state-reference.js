'use strict';
// node scripts/test-table-state-reference.js [--legacy] [--fixtures DIR]
// Defaults to the checked-in public fixture. With --legacy the pinned
// release is compiled offline. No stored profile data or downloads are used.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {createHash} = require('node:crypto');
require('../ui/shell/table-expressions.js');
const state = require('../ui/shell/table-state.js');
const recipe = require('../examples/table-state-ranges.json');
const root = path.resolve(__dirname,'..');
const review = path.join(root,'build','review');
const genesis = recipe.genesis;
const commit = 'a9b1722aee6d150af96822da2329ae54bf178de0';
const known = require('../testdata/table-header-reference-079.json').rows;
const checkpoints = [0,1,9,169,170];
// Captured from the original Go UTXO, address and Sat stores with --legacy.
// SHA-256 of each canonical query transcript after normalize(), sorted recursively.
const digests = [
  '49f1e268c9a6975268c5531b0a213f8ea97257d6d8a249e9c9762bf900446484',
  '73011b12ddf8f575cf80dfeb0e668913d88b4c409c5025fa501251352182b85f',
  'cc6f3aa9028a4813e91fc4ae1a907672a9bc052a8b934432d8906cb39baefd83',
  'c410b192e6eed575fae4ac2ba24390e7aa770ee101e7a6ff10ffcd69975d2cc7',
  '766fa76727f556b2cc64653bd84a438ea3212999a6a9ec3e8fc07ec3974b2d2b'
];
const digest = bytes => createHash('sha256').update(bytes).digest();
const hash = bytes => digest(digest(bytes)).reverse().toString('hex');
const reversed = bytes => Buffer.from(bytes).reverse().toString('hex');
const start = Date.now();

function packedSample() {
  const data=fs.readFileSync(path.join(root,'testdata/table-0-170.bin'));
  const revision=digest(data).toString('hex');
  assert.equal(revision,'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
  const rows=[];
  let previous='0'.repeat(64);
  for(let i=0;i<data.length;){
    assert.equal(data.readUInt32BE(i),0xf9beb4d9);
    const n=data.readUInt32LE(i+4);
    assert(n>=81&&i+8+n<=data.length);
    const bytes=data.subarray(i+8,i+8+n);
    assert.equal(reversed(bytes.subarray(4,36)),previous);
    previous=hash(bytes.subarray(0,80));
    rows.push({bytes,selected:previous});
    i+=8+n;
  }
  assert.equal(rows.length,171);
  assert.equal(rows[0].selected,genesis);
  assert.equal(rows[170].selected,known.find(r=>r.height===170).block_hash);
  return {rows,revision};
}

function load(dir) {
  if(dir===path.join(review,'table-sample')&&!fs.existsSync(dir))return packedSample().rows;
  const rows = Array(171);
  let selected = known.find(r=>r.height===170).block_hash;
  for(let i=170; i>=0; i--) {
    const file=path.join(dir,selected+'.block');
    if(!fs.existsSync(file)) {
      console.log('SKIP Table release comparison. Missing archived mainnet block '+i+' in '+dir+'.');
      return null;
    }
    const f=fs.lstatSync(file);
    assert.ok(f.isFile() && f.size>=81 && f.size<=1000000);
    const bytes=fs.readFileSync(file);
    assert.equal(hash(bytes.subarray(0,80)),selected,'wrong header at '+i);
    rows[i]={bytes, selected};
    selected=reversed(bytes.subarray(4,36));
  }
  assert.equal(selected,'0'.repeat(64));
  assert.equal(rows[0].selected,genesis);
  return rows;
}

function legacy(rows) {
  const git=args=>execFileSync('git',args,{cwd:root,encoding:'utf8',windowsHide:true});
  assert.equal(git(['rev-parse','v0.7.9^{commit}']).trim(),commit,'Unexpected release tag');
  fs.mkdirSync(review,{recursive:true});
  const parent=fs.realpathSync(review);
  const dir=fs.mkdtempSync(path.join(parent,'table-state-079-'));
  const scratch=path.join(dir,'scratch');
  try {
    const archive=path.join(dir,'oracle.tar');
    git(['archive','--format=tar','--output',archive,commit,'--','*.go','ui/shell','ui/satline','assets/bootstrap',':!*_test.go']);
    execFileSync('tar',['-xf',archive],{cwd:dir,windowsHide:true});
    fs.mkdirSync(path.join(dir,'fixtures'));
    fs.mkdirSync(scratch);
    fs.copyFileSync(path.join(__dirname,'test-table-state-reference.go.txt'),path.join(dir,'table_sample_test.go'),fs.constants.COPYFILE_EXCL);
    fs.writeFileSync(path.join(dir,'selected.json'),JSON.stringify(rows.map(r=>r.selected)),{flag:'wx'});
    for(const r of rows) fs.writeFileSync(path.join(dir,'fixtures',r.selected+'.block'),r.bytes,{flag:'wx'});
    const env={...process.env,GO111MODULE:'off',GOPROXY:'off',GOSUMDB:'off',GOWORK:'off',
      GOTOOLCHAIN:'local',GOFLAGS:'',CGO_ENABLED:'0',TMP:scratch,TEMP:scratch,TMPDIR:scratch};
    execFileSync('go',['test','-count=1','-run','^TestTableReleaseSample$','-v','-timeout','12m','.'],
      {cwd:dir,env,stdio:'inherit',windowsHide:true});
    const result=JSON.parse(fs.readFileSync(path.join(dir,'reference.json'),'utf8'));
    assert.deepEqual(result.map(r=>r.Height),checkpoints);
    return result;
  } finally {
    const actual=fs.realpathSync(dir);
    assert.ok(actual===dir && path.dirname(actual)===parent && /^table-state-079-[\w-]+$/.test(path.basename(actual)));
    fs.rmSync(actual,{recursive:true,maxRetries:4,retryDelay:300});
  }
}
// Independent, narrow wire decoder for this historical sample only. All
// transactions predate witness serialization. Reject anything unexpected.
function decode({bytes,selected}, height) {
  let cursor=80;
  function take(n) {
    assert.ok(cursor+n<=bytes.length,'Truncated block '+height);
    cursor+=n;
    return bytes.subarray(cursor-n,cursor);
  }
  function compact() {
    const n=take(1)[0];
    if(n<253)return n;
    assert.equal(n,253,'Unexpected large CompactSize');
    const size=take(2).readUInt16LE();
    assert.ok(size>=253);
    return size;
  }
  const transaction_count=compact();
  const transactions=Array.from({length:transaction_count},(_,tx_index)=>{
    const start=cursor;
    take(4);
    const input_count=compact();
    assert.ok(input_count>0);
    const inputs=Array.from({length:input_count},(_,input_index)=>{
      const prev_txid=reversed(take(32));
      const prev_vout=take(4).readUInt32LE();
      take(compact());
      take(4);
      return {input_index, prev_txid, prev_vout};
    });
    const output_count=compact();
    const outputs=Array.from({length:output_count},(_,output_index)=>{
      const value_sats=take(8).readBigUInt64LE().toString();
      const script_pubkey=take(compact()).toString('hex');
      return {output_index, value_sats, script_pubkey};
    });
    take(4);
    const txid=hash(bytes.subarray(start,cursor));
    return {tx_index, txid, input_count, output_count, coinbase:tx_index===0, inputs, outputs};
  });
  assert.equal(cursor,bytes.length,'Unexpected bytes at '+height);
  return {height,block_hash:selected,previous_hash:reversed(bytes.subarray(4,36)),
    header_hex:bytes.subarray(0,80).toString('hex'),transaction_count,transactions};
}

const position = row => [row.output_index,row.tx_index,row.height].join('.');
const sorted = list => [...(list || [])].sort();
const kv = entries => Object.fromEntries(entries.sort(([a],[b])=>a.localeCompare(b,'en')));
function checkpoint(s,head) {
  const rows=s.entries('history',head).sort((a,b)=>a.height-b.height || a.tx_index-b.tx_index || a.output_index-b.output_index);
  const payments=s.entries('payments',head);
  const live=s.entries('live',head);
  const points=new Map();
  for(const x of s.entries('ranges',head)) {
    const start=Number(x.start), end=start+Number(x.length);
    for(const n of [start,end-1]) {
      assert.equal(s.at([x.height,x.tx_index,x.output_index],n-start+Number(x.offset),head).number,String(n));
      const point=s.locate(n,head);
      points.set(String(n),{Output:position(point),Offset:Number(point.offset),State:point.status});
    }
  }
  return {
    Height:head.height, BlockHash:head.block_hash, Count:live.length, Total:live.reduce((sum,x)=>sum+Number(x.value_sats),0),
    Live:kv(live.map(x=>[position(x),{
      output:position(x), txid:x.txid, vout:x.output_index, height:x.height, block_hash:x.block_hash,
      tx_index:x.tx_index, value_sats:Number(x.value_sats), script_pub_key:x.script_pubkey, coinbase:x.coinbase
    }])),
    Addresses:kv([...new Set(payments.map(x=>x.destination))].map(dest=>{
      const incoming=payments.filter(x=>x.destination===dest);
      const balance=s.get('balances',[dest],head);
      return [dest,{
        Balance:Number(balance?.value_sats ?? 0),
        Received:incoming.reduce((sum,x)=>sum+Number(x.value_sats),0),
        Current:sorted(s.holdings(dest,head).map(position)),
        History:sorted(incoming.map(position))
      }];
    })),
    Ranges:kv(rows.map(x=>{
      const {state,retained,ranges}=s.intervals([x.height,x.tx_index,x.output_index],head);
      return [position(x),{State:state,Ranges:ranges.map(r=>({start:Number(r.start),end:Number(r.start)+Number(r.length)})),Retained:retained}];
    })),
    Points:kv([...points]),
    Outputs:rows.map(x=>({Position:position(x),TxID:x.txid,Script:x.script_pubkey,Kind:x.kind,Destination:x.destination,Value:Number(x.value_sats)}))
  };
}

function normalize(c) {
  c.Live=kv(Object.entries(c.Live).map(([key,coin])=>{
    // The release stores internal page addresses, which have no Table equivalent.
    delete coin.facts;
    return [key,coin];
  }));
  c.Addresses=kv(Object.entries(c.Addresses).map(([key,addr])=>
    [key,{...addr,Current:sorted(addr.Current),History:sorted(addr.History)}]));
  c.Ranges=kv(Object.entries(c.Ranges));
  c.Points=kv(Object.entries(c.Points));
  return c;
}
function fingerprint(data) {
  return digest(JSON.stringify(data,(_,x)=>x && typeof x==='object' && !Array.isArray(x)
    ? Object.fromEntries(Object.keys(x).sort().map(k=>[k,x[k]])) : x)).toString('hex');
}
function compare(actual,expected) {
  for(const key of Object.keys(expected)) {
    if(['Live','Addresses','Ranges','Points','Outputs'].includes(key)) {
      const rows=Object.keys(expected[key]);
      assert.equal(Object.keys(actual[key]).length,rows.length,key+' count at '+expected.Height);
      for(const row of rows) assert.deepEqual(actual[key][row],expected[key][row],key+' '+row+' at height '+expected.Height);
    } else assert.equal(actual[key],expected[key],key+' at height '+expected.Height);
  }
}
function test() {
  const args=process.argv.slice(2);
  const i=args.indexOf('--fixtures');
  const rows=load(i>=0 ? path.resolve(args[i+1]) : path.join(review,'table-sample'));
  if(!rows)return;
  const expected=args.includes('--legacy')?legacy(rows).map(normalize):null;
  if(expected)assert.deepEqual(expected.map(fingerprint),digests,'The original release snapshots changed');
  const loaded=rows.map(decode);
  const s=state.create(recipe);
  const replayStart=Date.now();
  for(const block of loaded) {
    const head=s.apply(block,block.block_hash);
    const at=checkpoints.indexOf(block.height);
    if(at<0)continue;
    const actual=checkpoint(s,head);
    if(expected)compare(actual,expected[at]);
    const print=fingerprint(actual);
    assert.equal(print,digests[at],'Table and v0.7.9 disagree at '+block.height);
    console.log('height',head.height,'live',actual.Count,'addresses',Object.keys(actual.Addresses).length,
      'outputs',actual.Outputs.length,'sat points',Object.keys(actual.Points).length,'digest',print);
  }
  const tx=loaded[170].transactions[1], head=s.head();
  assert.equal(s.get('spends',[170,1,0],head).funding_height,9);
  assert.equal(s.status(tx.inputs[0].prev_txid,0,head),'spent');
  console.log('PASS 171 archived blocks. Replay and checks '+(Date.now()-replayStart)+'ms, total '+(Date.now()-start)+'ms.');
}
if(require.main===module)test();
module.exports={load,decode,packedSample};
