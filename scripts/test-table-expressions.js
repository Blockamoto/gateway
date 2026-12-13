'use strict';
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
global.window={};
require('../ui/shell/table-expressions.js');
const {compile,builtins}=window.GatewayExpressions;
const field=(source,scope='outputs')=>({scope,source});
const single=(body,row={},ctx={})=>compile({formulas:[field('Result = '+body)]}).evaluate('outputs',row,ctx).Result;
const sha=data=>createHash('sha256').update(data).digest('hex');

assert.equal(single('POSITION()',{}, {position:0}),0n);
assert.equal(single('POSITION() + 1',{output_index:27},{position:4}),5n);
assert.equal(single('POSITION()', {height:999}),null);
assert.throws(()=>single('POSITION(1)'),/expects 0/);
for(const position of [-1,2.5,Number.MAX_SAFE_INTEGER+1,'0']){
  assert.throws(()=>single('POSITION()',{}, {position}),/Invalid source position/);
}

// Prefixes are exact sibling totals, not a fold over currently displayed rows.
assert.equal(single('SUM_BEFORE(value_sats)',{value_sats:null},{sumBefore:{value_sats:'0'}}),0n);
assert.equal(single('SUM_BEFORE(value_sats) + value_sats',{value_sats:42},{sumBefore:{value_sats:'9007199254740993'}}),9007199254741035n);
assert.equal(single('SUM_BEFORE(length)',{length:33}),null);
assert.equal(single('SUM_BEFORE(length)',{length:33},{sumBefore:{length:null}}),null);
assert.equal(single('SUM_BEFORE(length)',{length:33},{sumBefore:Object.create({length:'5'})}),null);
assert.throws(()=>single('SUM_BEFORE(length + 1)'),/numeric source/);
assert.throws(()=>single('SUM_BEFORE(script_pubkey)'),/numeric source/);
assert.throws(()=>single('SUM_BEFORE(parent_tx.length)'),/numeric source/);
assert.throws(()=>compile({formulas:[field('New = SUM_BEFORE(length)','blocks')]}),/transaction, input/);
assert.throws(()=>compile({functions:['prefix(a) = SUM_BEFORE(a)']}),/transaction, input/);
assert.throws(()=>compile({formulas:[field('calc = 7'),field('New = SUM_BEFORE(calc)')]}),/numeric source/);
assert.equal(compile({formulas:[field('Version sum = SUM_BEFORE(version)','transactions')]})
  .evaluate('transactions',{version:3},{sumBefore:{version:'-32'}})['Version sum'],-32n);
for(const [num,width] of [['0',1],['252',1],['253',3],['65535',3],['65536',5],['4294967295',5],['4294967296',9],['18446744073709551615',9]]){
  assert.equal(single('COMPACT_SIZE_LEN('+num+')'),BigInt(width));
}
assert.throws(()=>single('COMPACT_SIZE_LEN(-1)'),/unsigned/);
assert.throws(()=>single('COMPACT_SIZE_LEN(18446744073709551616)'),/unsigned/);

// Each selectable built-in exposes real JavaScript from its implementation.
const inspectionCases={
  IF:['IF(false, 1/0, 4)',4n],AND:['AND(true, false)',false],OR:['OR(false, true)',true],
  NOT:['NOT(false)',true],IS_UNKNOWN:['IS_UNKNOWN(null)',true],COALESCE:['COALESCE(null, 0, 1/0)',0n],
  SUM:['SUM(1, 2, 3)',6n],MIN:['MIN(-6, 0, 4)',-6n],MAX:['MAX(1, -2, 4)',4n],ABS:['ABS(-3)',3n],
  MOD:['MOD(-7, 2)',-1n],QUOTIENT:['QUOTIENT(-7, 2)',-3n],FORMAT_DECIMAL:['FORMAT_DECIMAL(123000000, 8)','1.23000000'],
  LEN:['LEN("xy")',2n],LEFT:['LEFT("xy")','x'],RIGHT:['RIGHT("xy", 0)',''],LOWER:['LOWER("AB")','ab'],
  UPPER:['UPPER("aB")','AB'],CONCAT:['CONCAT(1, "a")','1a'],VALUE:['VALUE("0010")',10n],
  POSITION:['POSITION()',7n],SUM_BEFORE:['SUM_BEFORE(length)',100n],COMPACT_SIZE_LEN:['COMPACT_SIZE_LEN(254)',3n],
  SHA256:['SHA256("00")',sha(Buffer.from([0]))],SHA256_TEXT:['SHA256_TEXT("00")',sha('00')],
  HASH256:['HASH256("00")',sha(Buffer.from(sha(Buffer.from([0])),'hex'))],
  REVERSE_BYTES:['REVERSE_BYTES("abcdef")','efcdab'],BYTE_LEN:['BYTE_LEN("ff0b")',2n],
  BYTE_AT:['BYTE_AT("ff0b", 1)',11n],BIT_RSHIFT:['BIT_RSHIFT(10, 1)',5n]
};
const {inspectBuiltin}=window.GatewayExpressions;
assert.deepEqual(builtins,Object.keys(inspectionCases));
assert.equal(inspectBuiltin('unknown'),null);
for(const [name,[formula,expected]] of Object.entries(inspectionCases)){
  const item=inspectBuiltin(name);
  assert(item.source.startsWith('function '+name+'('));
  assert(item.signature.startsWith(name+'(')&&item.description.length);
  assert.equal(single(formula,{}, {position:7,sumBefore:{length:'100'}}),expected,name);
}
assert(inspectBuiltin('SHA256').helpers.some(source=>source.startsWith('function sha256(')));
assert(inspectBuiltin('FORMAT_DECIMAL').helpers.some(source=>source.startsWith('function bounded(')));

const fields=[
  field('Doubled = BTC(2 * value_sats)'),
  field('=Value BTC = BTC(self.value_sats)'),
  field('Label = [Value BTC] & " BTC"'),
  field('Prev amount = spent_output.value_sats','inputs'),
  field('Prev value = BTC([Prev amount])','inputs'),
  field('Block height = parent_block.height','inputs'),
  field('Original = token_index','script')
];
const functions=['btc(amount) = FORMAT_DECIMAL(amount, 8)'];
const plan=compile({functions,formulas:fields});
assert.ok(builtins.includes('FORMAT_DECIMAL'));
assert.equal(plan.functions[0].name,'btc');
assert.equal(plan.fields[1].name,'Value BTC');
assert.deepEqual(plan.fields[3].references,['spent_output.value_sats']);
assert.deepEqual(plan.fields[0].calls,['BTC']);
assert.deepEqual(plan.evaluate('outputs',{value_sats:123456789}),{
  Doubled:'2.46913578','Value BTC':'1.23456789',Label:'1.23456789 BTC'
});
assert.deepEqual(plan.evaluate('outputs',{VALUE_SATS:0n}),{
  Doubled:'0.00000000','Value BTC':'0.00000000',Label:'0.00000000 BTC'
});
assert.deepEqual(plan.evaluate('transactions',{}),{});
assert.deepEqual(plan.evaluate('script',{token_index:7}),{Original:7n});
const row={prev_txid:'a'.repeat(64),prev_vout:3};
const ctx={resolve(name,source,scope){
  assert.equal(scope,'inputs');
  assert.equal(source,row);
  return {'spent_output.value_sats':123456789n,'parent_block.height':101}[name];
}};
assert.deepEqual(plan.evaluate('inputs',row,ctx),{'Prev amount':123456789n,'Prev value':'1.23456789','Block height':101n});
assert.deepEqual(plan.evaluate('inputs',row,{resolve:()=>null}),{'Prev amount':null,'Prev value':null,'Block height':null});
assert.throws(()=>plan.evaluate('inputs',row,{resolve:()=>undefined}),/Unknown field/);
assert.throws(()=>plan.evaluate('outputs',{value_sats:1,VALUE_SATS:2}),/Ambiguous/);
assert.throws(()=>plan.evaluate('outputs',{value_sats:Number.MAX_SAFE_INTEGER+1}),/exact integer/);
assert.equal(plan.fingerprint,compile({formulas:fields.slice().reverse(),functions}).fingerprint);
assert.equal(plan.fingerprint,compile({formulas:fields,functions:['BTC(amount)=format_decimal(AMOUNT,8)']}).fingerprint);
const altered=compile({formulas:fields,functions:['BTC(amount) = FORMAT_DECIMAL(amount, 4)']});
assert.notEqual(altered.fingerprint,plan.fingerprint);
assert.notEqual(altered.fields[2].fingerprint,plan.fields[2].fingerprint);
assert.equal(altered.fields[3].fingerprint,plan.fields[3].fingerprint);
assert.notEqual(compile({formulas:[field('Value = 3')]}).fingerprint,compile({formulas:[field('Value = 3','inputs')]}).fingerprint);
assert.equal(single('2 + 3 * 4 - 1'),13n);
assert.equal(single('(2+3)*4'),20n);
assert.equal(single('2^3^2'),512n);
assert.equal(single('21000000 * (10 ^ 18)'),21000000000000000000000000n);
assert.equal(single('FORMAT_DECIMAL(-123, 5)'),'-0.00123');
assert.equal(single('FORMAT_DECIMAL("-10", 0)'),'-10');
assert.equal(single('FORMAT_DECIMAL(0,8)'),'0.00000000');
assert.equal(single('FORMAT_DECIMAL(21000000 * (10 ^ 18),18)'),'21000000.000000000000000000');
assert.equal(single('IF(x=0, "empty", 1/x)',{x:0}),'empty');
assert.equal(single('IF(x>2, "high", "low")',{x:null}),null);
assert.equal(single('COALESCE(x, 0)',{x:null}),0n);
assert.equal(single('IS_UNKNOWN(x)',{x:null}),true);
assert.equal(single('MIN(ABS(-5),MAX(1, SUM(2,3)))'),5n);
assert.equal(single('QUOTIENT(7,2)+MOD(7,2)'),4n);
assert.equal(single('OR(FALSE, AND(1<>2, NOT(false),3 >= 3))'),true);
assert.equal(single('CONCAT(LEFT("Adam", 1), RIGHT("Bob", 2), UPPER("c"),LOWER("D"))'),'AobCd');
assert.equal(single('LEN("abc""de")'),6n);
assert.equal(single('VALUE("1234")*2'),2468n);
assert.equal(single('IF(1=1, "OK", missing_ref)'), 'OK');
assert.equal(single('REVERSE_BYTES("01ae0f")'),'0fae01');
for(const data of ['','abc','x'.repeat(55),'x'.repeat(56),'x'.repeat(64),'π','x'.repeat(2500)]){
  assert.equal(single('SHA256_TEXT(message)',{message:data}),sha(data));
  const encoded=Buffer.from(data).toString('hex');
  assert.equal(single('SHA256(message)',{message:encoded}),sha(data));
  assert.equal(single('HASH256(message)',{message:encoded}),sha(Buffer.from(sha(data),'hex')));
}
const js={name:'Times2',params:['sat'],source:'function Times2(sat) {return sat * 2n;}'};
const withJS=compile({functions,external:[js],formulas:[field('Twice = BTC(times2(value_sats))')]});
assert.equal(withJS.functions.find(f=>f.external).name,'Times2');
const outer={name:'Outer',params:['x'],source:'function Outer(x) {return Times2(x);}',calls:['Times2']};
const transitive=external=>compile({external,formulas:[field('A=Outer(1)')]});
const linked=transitive([outer,js]);
assert.equal(linked.fingerprint,transitive([js,outer]).fingerprint);
assert.notEqual(linked.fields[0].fingerprint,transitive([outer,{...js,source:js.source+' '}]).fields[0].fingerprint);
assert.throws(()=>transitive([outer,{...js,calls:['Outer']}]),/Circular/);
assert.throws(()=>transitive([outer]),/Unknown external/);
assert.deepEqual(compile({formulas:[field('A=self.value_sats + [Prev total]')]}).fields[0].references,['value_sats','prev total']);
let calls=0;
assert.deepEqual(withJS.evaluate('outputs',{value_sats:50},{call(name,args){
  assert.equal(name,'Times2');assert.deepEqual(args,[50n]);calls++;return args[0]*2n;
}}),{Twice:'0.00000100'});
assert.equal(calls,1);
assert.throws(()=>withJS.evaluate('outputs',{value_sats:2}),/JavaScript runtime/);
assert.throws(()=>withJS.evaluate('outputs',{value_sats:2},{call:()=>({})}),/exact integer/);
assert.notEqual(withJS.fields[0].fingerprint,compile({functions,external:[{...js,source:js.source+' '}],formulas:[field('Twice = BTC(times2(value_sats))')]}).fields[0].fingerprint);
for(const [body,error] of [
  ['SHA256("0")',/hexadecimal/],['1 / 0',/zero/],['5 / 2',/inexact/],
  ['MissingFunction()',/Unknown function/],['SUM()',/expects/],['IF(1)',/expects/],
  ['valueSats',/Unknown field/],['1.2',/Unexpected/],['{}',/Unexpected/],
  ['1;alert(1)',/Unexpected/],['"abc',/Unexpected/],['"1" = 1',/same type/],
  ['constructor',/reference/],['[__proto__]',/reference/],['1 + ',/Expected/],
  ['2 ^ 1000000000',/integer/],['2 ^ 4096',/bounded/],['1+'.repeat(400)+'1',/terms/],
  ['('.repeat(60)+'1'+')'.repeat(60),/deeply/]
])assert.throws(()=>single(body),error,body);
for(const [config,error] of [
  [{functions:['X(a) = Y(a)','Y(b) = X(b)']},/Circular/],
  [{functions:['x(n)=hidden+n']},/Unknown parameter/],
  [{functions:['sum(a)=a']},/built-in/],
  [{functions:['foo(n,N) = n']},/distinct/],
  [{functions:['x(n)=n','X(s)=s']},/Duplicate/],
  [{functions:['times2(n)=n'],external:[js]},/Duplicate/],
  [{formulas:[field('a=IF(FALSE, b, 0)'),field('b=a')]},/Circular/],
  [{formulas:[field('A=1'),field('a=2')]},/Duplicate/],
  [{formulas:[field('value_sats=2')],columns:{outputs:['value_sats']}},/Bitcoin field/],
  [{formulas:[field('A=1','bad')]},/field level/],
  [{formulas:[field('__proto__ = 1')]},/name/]
])assert.throws(()=>compile(config),error);
const expensive=Array.from({length:20},(_,i)=>'F'+i+'(n)='+(i?'F'+(i-1)+'(n)+F'+(i-1)+'(n)':'n'));
assert.throws(()=>compile({functions:expensive,formulas:[field('N=F19(1)')]}).evaluate('outputs',{}),/limit/);


assert.equal(plan.functions[0].sourceHash,sha(functions[0]));
const independent=compile({formulas:[field('Divided = 10 / value_sats'),field('Still valid = value_sats + 1')]});
const cells=independent.evaluate('outputs',{value_sats:0},{cellErrors:true});
assert.match(cells.Divided.error,/zero/);
assert.equal(cells['Still valid'],1n);


for(const name of ['BYTE_LEN','BYTE_AT','BIT_RSHIFT'])assert.ok(builtins.includes(name));
assert.equal(single('BYTE_LEN("")'),0n);
assert.equal(single('BYTE_LEN("00ABff")'),3n);
assert.equal(single('BYTE_AT("00ABff",0)'),0n);
assert.equal(single('BYTE_AT("00ABff",1)'),171n);
assert.equal(single('BYTE_AT("00ABff",2)'),255n);
assert.equal(single('BYTE_AT(null,0)'),null);
assert.equal(single('BYTE_AT("00",null)'),null);
assert.equal(single('BIT_RSHIFT(5000000000, QUOTIENT(210000,210000))'),2500000000n);
assert.equal(single('BIT_RSHIFT(5000000000,32)'),1n);
assert.equal(single('BIT_RSHIFT(5000000000,33)'),0n);
assert.equal(single('BIT_RSHIFT(2^245,128)'),1n<<117n);
assert.equal(single('BIT_RSHIFT(-7,1)'),-4n);
assert.equal(single('BIT_RSHIFT(42,0)'),42n);
assert.equal(single('BIT_RSHIFT(1,4096)'),0n);
for(const [body,err] of [
  ['BYTE_AT("00",1)',/outside/],['BYTE_AT("00",-1)',/outside/],['BYTE_AT("",0)',/outside/],
  ['BYTE_AT("000g",0)',/hexadecimal/],['BYTE_LEN("f")',/hexadecimal/],['BYTE_LEN(42)',/hexadecimal/],
  ['BYTE_AT("abc0",true)',/integer/],['BYTE_AT("00")',/expects/],['BIT_RSHIFT(1,-1)',/expected/i],
  ['BIT_RSHIFT(1,4097)',/expected/i],['BIT_RSHIFT(null,1,2)',/expects/]
])assert.throws(()=>single(body),err,body);

// Stress the native byte path with a full-sized block. Check first/last bytes,
// reversal, exact hashes, per-row cache reuse and the older text/JS boundaries.
const blockBytes=Buffer.alloc(4000000);
for(let i=0;i<blockBytes.length;i++)blockBytes[i]=i&255;
const bigHex=blockBytes.toString('hex');
const reversed=Buffer.from(blockBytes).reverse();
const raw={raw_hex:bigHex,header_hex:bigHex,stripped_hex:bigHex};
const largePlan=compile({
  functions:['HASH_BYTES(x) = HASH256(x)'],
  formulas:['Size = BYTE_LEN(raw_hex)','Last = BYTE_AT(raw_hex,3999999)',
    'First reversed = BYTE_AT(REVERSE_BYTES(raw_hex),0)',
    'Hash = SHA256(raw_hex)','Double hash = HASH_BYTES(raw_hex)',
    'Reverse hash = SHA256(REVERSE_BYTES(raw_hex))','Other = BYTE_LEN(stripped_hex)',
    'Header = BYTE_AT(header_hex,128)'].map(s=>field(s,'blocks'))
});
assert.deepEqual(largePlan.evaluate('blocks',raw),{
  Size:4000000n,Last:255n,'First reversed':255n,Hash:sha(blockBytes),
  'Double hash':sha(Buffer.from(sha(blockBytes),'hex')),'Reverse hash':sha(reversed),Other:4000000n,Header:128n
});
assert.equal(single('REVERSE_BYTES(raw_hex)',raw),reversed.toString('hex'));
for(const key of ['script_sig','script_pubkey','token_bytes','data']){
  assert.equal(single('BYTE_LEN('+key+')',{[key]:bigHex}),4000000n);
  assert.equal(single('BYTE_AT('+key+',3999999)',{[key]:bigHex}),255n);
}
// Identical references share validation and both cached digest forms.
let witnessReads=0;
const repeated=compile({formulas:Array.from({length:96},(_,i)=>field('Hash '+i+' = '+
  (i%3===0?'SHA256(data)':i%3===1?'HASH256(data)':'SHA256(REVERSE_BYTES(data))'),'witnesses'))});
const hashes=repeated.evaluate('witnesses',{get data(){witnessReads++;return bigHex}});
assert.equal(witnessReads,1);
const expectedHashes=[sha(blockBytes),sha(Buffer.from(sha(blockBytes),'hex')),sha(reversed)];
for(let i=0;i<96;i++)assert.equal(hashes['Hash '+i],expectedHashes[i%3]);
assert.equal(single('BYTE_LEN(parent_tx.raw_hex)',{},{resolve:()=>bigHex}),4000000n);
assert.throws(()=>single('BYTE_LEN(raw_hex)',{raw_hex:bigHex+'00'}),/limit/);
assert.throws(()=>single('BYTE_AT(raw_hex,0)',{raw_hex:bigHex.slice(0,-1)+'!' }),/hexadecimal/);
assert.throws(()=>single('BYTE_AT(raw_hex,4000000)',raw),/outside/);
assert.throws(()=>single('SHA256(other)',{other:bigHex}),/size limit/);
assert.throws(()=>single('BYTE_LEN(CONCAT(a,b))',{a:'00'.repeat(65536),b:'ff'}),/size limit/);
assert.throws(()=>single('CONCAT(raw_hex,"")',raw),/byte function/);
assert.throws(()=>single('LEFT(REVERSE_BYTES(raw_hex),1)',raw),/byte function/);
assert.throws(()=>single('raw_hex & raw_hex',raw),/byte function/);
let userCalls=0;
const restricted=compile({external:[js],formulas:[field('TryRaw = Times2(raw_hex)')]});
assert.throws(()=>restricted.evaluate('outputs',raw,{call:()=>{userCalls++;return 1n}}),/byte function/);
assert.equal(userCalls,0);
assert.throws(()=>restricted.evaluate('outputs',{raw_hex:'00'},{call:()=>bigHex}),/size limit/);
console.log('Table expression checks passed for field identity, dependencies, resolver, custom functions, exact math, hashing, errors and limits.');
