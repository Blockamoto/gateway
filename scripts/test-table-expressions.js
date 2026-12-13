'use strict';
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
global.window={};
require('../ui/shell/table-expressions.js');
const {compile,builtins}=window.GatewayExpressions;
const field=(source,scope='outputs')=>({scope,source});
const single=(body,row={},ctx={})=>compile({formulas:[field('Result = '+body)]}).evaluate('outputs',row,ctx).Result;
const sha=data=>createHash('sha256').update(data).digest('hex');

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
console.log('Table expression checks passed for field identity, dependencies, resolver, custom functions, exact math, hashing, errors and limits.');

assert.equal(plan.functions[0].sourceHash,sha(functions[0]));
const independent=compile({formulas:[field('Divided = 10 / value_sats'),field('Still valid = value_sats + 1')]});
const cells=independent.evaluate('outputs',{value_sats:0},{cellErrors:true});
assert.match(cells.Divided.error,/zero/);
assert.equal(cells['Still valid'],1n);
