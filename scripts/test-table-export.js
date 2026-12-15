'use strict';
// node scripts/test-table-export.js
const assert=require('node:assert/strict');
const path=require('node:path');
const fs=require('node:fs');
const vm=require('node:vm');
require('../ui/shell/table-export.js');
const {coverage,encode,readPages,limits}=globalThis.GatewayTableExport;
const {rows:headers,reference}=require('../testdata/table-header-reference-079.json');

function ranges() {
  const spans=Object.freeze([{from:11,to:15},{from:8,to:8},{from:0,to:3},
    {from:3,to:4},{from:9,to:9},{from:1,to:1},{from:22,to:23}].map(Object.freeze));
  assert.deepEqual(coverage({from:2,to:12,spans}),[{from:5,to:7},{from:10,to:10}]);
  assert.deepEqual(coverage({from:0,to:0,spans}),[]);
  assert.deepEqual(coverage({from:0,to:0,spans:[]}),[{from:0,to:0}]);
  assert.deepEqual(coverage({from:0,to:2147483647,spans:[{from:1,to:2147483647}]}),[{from:0,to:0}]);
  for (const [from,to] of [[1,0],[null,2],[0,NaN],[0,2.1],[-1,2],[0,2147483648],['1',2]]) {
    assert.throws(()=>coverage({from,to,spans}),/range/);
    assert.throws(()=>coverage({from:0,to:0,spans:[{from,to}]}),/span/);
  }
  assert.throws(()=>coverage({from:1,to:2,spans:[null]}),/span/);
  assert.throws(()=>coverage({from:1,to:2,spans:new Array(limits.maxSpans+1)}),/spans/);
  // Exhaustive truth table over all subsets of the first eight blocks.
  for (let mask=0;mask<256;mask++) {
    const spans=[];
    for (let h=7;h>=0;h--) if (mask & 1<<h) spans.push({from:h,to:h});
    const missing=coverage({from:0,to:7,spans});
    for (let h=0;h<8;h++) {
      assert.equal(missing.filter(r=>r.from<=h&&r.to>=h).length,mask & 1<<h ? 0 : 1);
    }
    for (let i=1;i<missing.length;i++) assert.ok(missing[i].from>missing[i-1].to+1);
  }
}

async function files() {
  const meta={...reference,anchor:headers[0].block_hash,from:0,to:1n};
  const first=Object.freeze({height:1,tx_index:4,output_index:5,offset:0,value:12345678901234567890n,
    code:'0000123',label:'A, "B"\r\nC',details:[1n,false,null,{message:'β🪙'}]});
  const second=Object.freeze({height:0,value:0n,code:null,extra:'10000000000000000000'});
  const rows=Object.freeze([first,second]);
  const json=encode({format:'json',meta,rows});
  assert.ok(json instanceof Blob);
  assert.match(json.type,/application\/json/);
  assert.equal(json.size,Buffer.byteLength(await json.text()));
  assert.deepEqual(JSON.parse(await json.text()),{
    metadata:{...meta,to:'1'},
    rows:[{...first,value:'12345678901234567890',details:['1',false,null,{message:'β🪙'}]},
      {...second,value:'0'}]
  });
  assert.equal(typeof first.value,'bigint');
  const csv=encode({format:'csv',meta,rows});
  assert.equal(csv.size,Buffer.byteLength(await csv.text()));
  assert.match(csv.type,/text\/csv/);
  assert.equal(await csv.text(),
    'height,tx_index,output_index,offset,value,code,label,details,extra\r\n'+
    '1,4,5,0,\'12345678901234567890,\'0000123,"A, ""B""\r\nC","[""1"",false,null,{""message"":""β🪙""}]",\r\n'+
    '0,,,,0,,,,\'10000000000000000000\r\n');
  assert.equal(await encode({format:'csv',rows,columns:['height','offset','missing']}).text(),
    'height,offset,missing\r\n1,0,\r\n0,,\r\n');
  assert.equal(await encode({format:'csv',rows:[],columns:['height','hash']}).text(),'height,hash\r\n');
  assert.equal(await encode({format:'json',rows,columns:['offset','height','missing']}).text(),
    '{"metadata":{},"rows":[{"offset":0,"height":1},{"height":0}]}');
  assert.equal(await encode({format:'json',rows:[{'2':2,'3':3,'4':4}],columns:['4','2']}).text(),
    '{"metadata":{},"rows":[{"4":4,"2":2}]}');
  assert.equal(await encode({format:'csv',rows:[]}).text(),'');
  assert.equal(await encode({format:'json',rows:[]}).text(),'{"metadata":{},"rows":[]}');
  const saved=await encode({format:'json',meta:reference,rows:headers}).text();
  assert.deepEqual(JSON.parse(saved),{metadata:reference,rows:headers});
  const guarded=['=1+1',' +SUM(A1)','-123','@foo','\tx','\ncmd','\rburst','\u0000=1',
    '\u200b@cmd','＝SUM(A1)',' －1','0001','1E12','1234567890123456','123456789123456.2'];
  for (const value of guarded) {
    const actual=await encode({format:'csv',rows:[{[value]:value}]}).text();
    const expected=/[\r\n]/.test(value)?'"'+"'"+value+'"':"'"+value;
    assert.equal(actual,expected+'\r\n'+expected+'\r\n');
  }
  assert.equal(await encode({format:'csv',rows:[{safe:-12,delta:-5n,x:0,flag:false}]}).text(),
    'safe,delta,x,flag\r\n-12,-5,0,false\r\n');
  const data=JSON.parse('{"__proto__":"data","toString":false,"constructor":4}');
  assert.equal(await encode({format:'csv',rows:[data,{}]}).text(),
    '__proto__,toString,constructor\r\ndata,false,4\r\n,,\r\n');
  // Ensure multi-chunk data, large scripts and exact identities retain order.
  const long='5'.repeat(200000)+'ab';
  assert.equal(await encode({format:'csv',rows:[{script:long}]}).text(),'script\r\n'+long+'\r\n');
  const expected=Array.from({length:400},(_,i)=>({...headers[0],i}));
  assert.deepEqual(JSON.parse(await encode({format:'json',rows:expected}).text()).rows,expected);
}

function invalid() {
  const json=(rows,meta={})=>encode({format:'json',rows,meta});
  for (const v of [NaN,Infinity,Number.MAX_SAFE_INTEGER+1]) assert.throws(()=>json([{v}]),/number/);
  for (const v of [()=>1,Symbol(),undefined]) assert.throws(()=>json([{v}]),/JSON data/);
  assert.throws(()=>json([{x:'\udc00'}]),/Unicode/);
  const cycle={}; cycle.cycle=cycle;
  assert.throws(()=>json([cycle]),/cyclic/);
  assert.throws(()=>json([{x:new Date()}]),/Invalid/);
  assert.throws(()=>json([{x:new Array(3)}]),/dense/);
  assert.throws(()=>json([null]),/row/);
  assert.throws(()=>json(new Array(limits.maxRows+1)),/row limit/);
  assert.throws(()=>json([],[]),/metadata/);
  assert.throws(()=>json([{get data(){throw Error('read');}}]),/accessor/);
  assert.throws(()=>encode({format:'pdf',rows:[]}),/JSON or CSV/);
  const csv=(columns,rows=[])=>encode({format:'csv',columns,rows});
  assert.throws(()=>csv(['height','height']),/Duplicate/);
  assert.throws(()=>csv(['  ']),/name/);
  assert.throws(()=>csv(new Array(limits.maxColumns+1)),/column/);
  const many=Array.from({length:limits.maxColumns},(_,i)=>String(i));
  assert.throws(()=>csv(many,Array(8000).fill({})),/CSV cells/);
  const deep={}; let cur=deep;
  for (let i=0;i<limits.maxDepth+1;i++) cur=cur.child={};
  assert.throws(()=>json([deep]),/nesting/);
  const script='f'.repeat(1024*1024);
  assert.throws(()=>json(Array(64).fill({script})),/64 MiB/);
}

async function paging() {
  const calls=[],progress=[];
  const input=Array.from({length:420},(_,i)=>({i,value:BigInt(i)}));
  const result=await readPages({
    page:async(offset,limit)=>{
      calls.push([offset,limit]);
      return {total:input.length,rows:input.slice(offset,offset+limit)};
    },
    onProgress:(done,total)=>progress.push([done,total])
  });
  assert.deepEqual(result,input);
  assert.deepEqual(calls,[[0,200],[200,200],[400,20]]);
  assert.deepEqual(progress,[[200,420],[400,420],[420,420]]);
  assert.deepEqual(await readPages({page:()=>({total:0,rows:[]})}),[]);
  assert.deepEqual(await readPages({maxRows:0,page:(offset,limit)=>{
    assert.equal(offset,0);assert.equal(limit,1);
    return {total:0,rows:[]};
  }}),[]);
  assert.deepEqual(await readPages({maxRows:3,page:(offset,limit)=>{
    assert.equal(limit,3-offset);
    return {total:3,rows:[{offset}]};
  }}),[{offset:0},{offset:1},{offset:2}]);
  const failed=(response,pattern,opts={})=>assert.rejects(readPages({page:()=>response,...opts}),pattern);
  for (const total of ['2',-1,1.1,null]) await failed({total,rows:[]},/total/);
  await failed({total:1,rows:[]},/Incomplete/);
  await failed({total:0,rows:[{}]},/exceeds/);
  await failed({total:500,rows:Array(201).fill({})},/exceeds/);
  await failed({total:4,rows:[{}]},/row limit/,{maxRows:3});
  await failed({total:1,rows:[{}]},/row limit/,{maxRows:0});
  await failed({total:1,rows:[null]},/row/);
  await failed({total:1,rows:[{}]},/row limit/,{maxRows:limits.maxRows+1});
  await assert.rejects(readPages({page:offset=>({total:offset===0?3:2,rows:[{}]})}),/count changed/);
  const script='f'.repeat(1024*1024);
  await failed({total:64,rows:Array(64).fill({script})},/64 MiB/);
  const abort={name:'AbortError'};
  const before=new AbortController();
  before.abort();
  await assert.rejects(readPages({signal:before.signal,page:()=>assert.fail('requested after abort')}),abort);
  const pending=new AbortController();
  await assert.rejects(readPages({signal:pending.signal,page:()=>{
    setTimeout(()=>pending.abort(),1);
    return new Promise(()=>{});
  }}),abort);
  const after=new AbortController();
  await assert.rejects(readPages({signal:after.signal,page:()=>({total:1,rows:[{}]}),
    onProgress:()=>after.abort()}),abort);
  await assert.rejects(readPages({page:()=>Promise.reject(Error('Stale revision'))}),/Stale revision/);
}

async function test() {
  const context={window:{},Blob,TextEncoder,DOMException};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/table-export.js'),'utf8'),context);
  const browser=context.window.GatewayTableExport;
  assert.equal(await browser.encode({format:'csv',rows:[{value:42n}]}).text(),'value\r\n42\r\n');
  ranges(); await files(); invalid(); await paging();
  console.log('PASS coverage, v0.7.9 header identity, JSON, CSV, formula guards, page integrity, cancellation and size limits');
}
test().catch(error=>{console.error(error);process.exitCode=1;});
