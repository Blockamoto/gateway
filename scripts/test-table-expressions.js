'use strict';
const assert=require('node:assert/strict');
const {createHash}=require('node:crypto');
const {readFileSync}=require('node:fs');
const vm=require('node:vm');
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
assert.equal(single('SUM_BEFORE(value_sats)',{value_sats:null},{position:0,ordered:{value_sats:[]}}),0n);
assert.equal(single('SUM_BEFORE(value_sats) + value_sats',{value_sats:42},{position:1,ordered:{value_sats:['9007199254740993']}}),9007199254741035n);
assert.equal(single('SUM_BEFORE(length)',{length:33}),null);
assert.equal(single('SUM_BEFORE(length)',{length:33},{position:1,ordered:{length:[null]}}),null);
assert.equal(single('SUM_BEFORE(length)',{length:33},{position:1,ordered:Object.create({length:[5]})}),null);
assert.throws(()=>single('SUM_BEFORE(length + 1)'),/numeric source/);
assert.throws(()=>single('SUM_BEFORE(script_pubkey)'),/numeric source/);
assert.throws(()=>single('SUM_BEFORE(parent_tx.length)'),/numeric source/);
const lengths=compile({formulas:[field('New = SUM_BEFORE(length)','blocks')]});
assert.equal(lengths.fields[0].historyFrom,0);
assert.equal(lengths.evaluate('blocks',{length:1},{position:0}).New,0n);
assert.equal(lengths.evaluate('blocks',{length:1},{position:1}).New,null);
assert.throws(()=>compile({formulas:[field('New = SUM_BEFORE(header_hex)','blocks')]}),/numeric block/);
assert.throws(()=>compile({functions:['prefix(a) = SUM_BEFORE(a)']}),/transaction, input/);
assert.throws(()=>compile({formulas:[field('calc = 7'),field('New = SUM_BEFORE(calc)')]}),/numeric source/);
assert.equal(compile({formulas:[field('Version sum = SUM_BEFORE(version)','transactions')]})
  .evaluate('transactions',{version:3},{position:2,ordered:{version:[-37,5]}})['Version sum'],-32n);
for(const [num,width] of [['0',1],['252',1],['253',3],['65535',3],['65536',5],['4294967295',5],['4294967296',9],['18446744073709551615',9]]){
  assert.equal(single('COMPACT_SIZE_LEN('+num+')'),BigInt(width));
}
assert.throws(()=>single('COMPACT_SIZE_LEN(-1)'),/unsigned/);
assert.throws(()=>single('COMPACT_SIZE_LEN(18446744073709551616)'),/unsigned/);

// Each selectable built-in exposes real JavaScript from its implementation.
const inspectionCases=require('./table-function-cases.js');
const {inspectBuiltin}=window.GatewayExpressions;
assert.deepEqual(builtins,Object.keys(inspectionCases));
assert.equal(inspectBuiltin('unknown'),null);
for(const [name,[formula,expected]] of Object.entries(inspectionCases)){
  const item=inspectBuiltin(name);
  assert(item.source.startsWith('function '+name+'('));
  assert(item.signature.startsWith(name+'(')&&item.description.length);
  assert.equal(single(formula,{}, {position:7,ordered:{length:[1,2,3,4,5,6,79]}}),expected,name);
}
assert.deepEqual(inspectBuiltin('SHA256').calls,['BYTE_LEN']);
assert.deepEqual(inspectBuiltin('FORMAT_DECIMAL').calls,['VALUE']);

// Compare independent copies of the actual engine. No production hook can
// override a built-in or pass in a precomputed dependency fingerprint.
const expressionSource=readFileSync(require.resolve('../ui/shell/table-expressions.js'),'utf8');
function variant(before,after){
  assert.equal(expressionSource.split(before).length,2);
  const context={};
  vm.runInNewContext(expressionSource.replace(before,after),context);
  return context.GatewayExpressions;
}
for(const [name,[body]] of Object.entries(inspectionCases)){
  // A source-only change should reach every caller, including prefix and
  // lazy functions, but should not invalidate a wholly unrelated workbook.
  const other=variant('function '+name+'(','function '+name+'( ');
  const relevant={formulas:[field('Result = '+body)]},unrelated={formulas:[field('Amount = value_sats')]};
  const a=compile(relevant),b=other.compile(relevant);
  assert.equal(a.fields[0].sourceHash,b.fields[0].sourceHash,name);
  assert.notEqual(a.fields[0].fingerprint,b.fields[0].fingerprint,name);
  assert.notEqual(a.fingerprint,b.fingerprint,name);
  assert.equal(compile(unrelated).fingerprint,other.compile(unrelated).fingerprint,name);
}

// A direct call, a field chain, an expression helper, an inactive branch
// and an unrelated function coexist in the same workbook.
const hashBook={
  functions:['Digest(x) = HASH256(x)','Display(x) = REVERSE_BYTES(Digest(x))','Size(x) = BYTE_LEN(x)'],
  formulas:['Block hash = REVERSE_BYTES(HASH256(header_hex))','Echo = [Block hash]',
    'Indirect = Display(header_hex)','Skipped = IF(false, HASH256(header_hex), null)',
    'Bytes = Size(header_hex)'].map(s=>field(s,'blocks'))
};
const genesis={header_hex:readFileSync(require.resolve('../testdata/table-0-170.bin')).subarray(8,88).toString('hex')};
const original=compile(hashBook);
const changed=variant('return SHA256(SHA256(bytes));','return SHA256(bytes);');
const nested=variant('function SHA256(bytes) {','function SHA256( bytes) {');
const answer=original.evaluate('blocks',genesis)['Block hash'];
assert.equal(answer,'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f');
assert.notEqual(answer,changed.compile(hashBook).evaluate('blocks',genesis)['Block hash']);
assert.equal(inspectBuiltin('HASH256').sourceHash,nested.inspectBuiltin('HASH256').sourceHash);
assert.notEqual(inspectBuiltin('HASH256').fingerprint,nested.inspectBuiltin('HASH256').fingerprint);
for(const engine of [changed,nested]){
  const other=engine.compile(hashBook);
  assert.notEqual(original.fingerprint,other.fingerprint);
  assert.equal(other.fingerprint,engine.compile({functions:[...hashBook.functions].reverse(),formulas:[...hashBook.formulas].reverse()}).fingerprint);
  for(const group of ['fields','functions'])for(const [i,item] of original[group].entries()){
    assert.equal(item.sourceHash,other[group][i].sourceHash);
    assert.equal(item.fingerprint===other[group][i].fingerprint,['Bytes','Size'].includes(item.name),item.name);
  }
}

// The exact pre-upgrade export and one old expression helper must remain
// checkable as source. No legacy identity can supply an executable plan.
const legacy=require('../testdata/table-legacy-45-fields.json');
const {legacyIdentity}=window.GatewayExpressions;
assert.equal(legacy.recipe.formulas.length,45);
assert.equal(legacy.fingerprint,'c2dd14b73f7f4ff1d3f53c46012e3b639e4dacfca36d43bf6e9d35c0b4f5b20c');
assert.deepEqual(legacyIdentity(legacy.recipe),{fingerprint:legacy.fingerprint,functions:[]});
assert.notEqual(compile(legacy.recipe).fingerprint,legacy.fingerprint);
assert.equal(compile(legacy.recipe).fingerprint,compile({...legacy.recipe,legacy:true},true).fingerprint);
const oldHelper={functions:[hashBook.functions[0]],formulas:[field('Hash = REVERSE_BYTES(Digest(header_hex))','blocks')]};
const oldID=legacyIdentity(oldHelper);
assert.deepEqual(oldID,{
  fingerprint:'f9fcca1c82b6881c96ae49e9684d225e3806e62bd9ffc8a150d4859ca7890ce4',
  functions:[{name:'Digest',sourceHash:sha(oldHelper.functions[0]),
    fingerprint:'b5762aa14af7335e6120a9f9026f604e5669e064152a10d29c63f0e9532c8d5a'}]
});
assert.notEqual(compile(oldHelper).functions[0].fingerprint,oldID.functions[0].fingerprint);
assert.notEqual(legacyIdentity({...oldHelper,functions:['Digest(x) = SHA256(x)']}).fingerprint,oldID.fingerprint);
assert.throws(()=>legacyIdentity({...oldHelper,functions:[]}),/Unknown function/);

// A state or projection rule can invoke operations outside its field formulas.
// Preserve canonical key order and bind each runner dependency exactly once.
const {recipeRevision}=window.GatewayExpressions;
const rules={undo:12,select:['digest','position']};
const fixedRevision=recipeRevision(rules,null,['HASH256','LEFT']);
assert.equal(fixedRevision,recipeRevision({select:rules.select,undo:12},null,['LEFT','HASH256','LEFT']));
assert.notEqual(fixedRevision,recipeRevision({...rules,undo:13},null,['HASH256','LEFT']));
assert.notEqual(fixedRevision,recipeRevision(rules,null,['LEFT']));
assert.notEqual(fixedRevision,nested.recipeRevision(rules,null,['HASH256','LEFT']));
assert.equal(recipeRevision(rules,null,['LEFT']),nested.recipeRevision(rules,null,['LEFT']));
assert.notEqual(recipeRevision(rules,original),nested.recipeRevision(rules,nested.compile(hashBook)));
assert.throws(()=>recipeRevision(rules,oldID),/compiled formula plan/);
assert.throws(()=>recipeRevision(rules,null,['MISSING']),/Unknown recipe function/);

assert.equal(single('SUM_BEFORE(value_sats)',{},{position:2,ordered:{value_sats:['18446744073709551615',2]}}),18446744073709551617n);
assert.equal(single('SUM_BEFORE(length)',{},{position:2,ordered:{length:[1]}}),null);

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
