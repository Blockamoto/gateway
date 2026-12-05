'use strict';
// Run with node scripts/test-script-opcodes.js [path/to/bitcoin/src/script/script.h]
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),vm=require('node:vm');
const window={};
vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/script-opcodes.js'),'utf8'),{window});
const {names,name,describe,parse}=window.GatewayScriptOpcodes;
assert.equal(Object.keys(names).length,256);
assert.equal(new Set(Object.values(names)).size,256);
for(let i=0;i<256;i++){
  assert.match(name(i),/^OP_[A-Z0-9_]+$/);
  assert.equal(names[i],name(i));
  assert.equal(parse(name(i)),i);
  assert.equal(parse(' '+name(i).toLowerCase()+'  '),i);
  assert.equal(parse(String(i)),i);
  assert.equal(parse('0x'+i.toString(16).padStart(2,'0')),i);
  assert(describe(i).length>=8);
  if(i>=1&&i<=75)assert.equal(name(i),'OP_PUSHBYTES_'+i);
  if(i>=187&&i<=254)assert.equal(name(i),'OP_UNKNOWN_'+i);
}
for(const [i,label] of [
  [0,'0'],[76,'PUSHDATA1'],[77,'PUSHDATA2'],[78,'PUSHDATA4'],[79,'1NEGATE'],[80,'RESERVED'],
  [81,'1'],[96,'16'],[99,'IF'],[104,'ENDIF'],[106,'RETURN'],[118,'DUP'],[135,'EQUAL'],
  [169,'HASH160'],[170,'HASH256'],[172,'CHECKSIG'],[174,'CHECKMULTISIG'],[177,'CHECKLOCKTIMEVERIFY'],
  [178,'CHECKSEQUENCEVERIFY'],[185,'NOP10'],[186,'CHECKSIGADD'],[255,'INVALIDOPCODE']
])assert.equal(name(i),'OP_'+label);
for(const [label,i] of [
  ['op_false',0],['FALSE',0],['OP_TRUE',81],['TrUe',81],['op_1',81],['1',1],['16',16],
  ['oP_pUsHbYtEs_7',7],['pushdata2',77],['OP_NOP2',177],['CLTV',177],['NOP3',178],
  ['csv',178],['0XAC',172],['checksig',172],['op_success126',126],['SUCCESS254',254]
])assert.equal(parse(label),i,label);
assert.match(describe(126),/Disabled in legacy Script.*OP_SUCCESS126 in tapscript/);
assert.match(describe(174),/Disabled in tapscript/);
assert.match(describe(186),/Tapscript/);
assert.match(describe(187),/OP_SUCCESS187/);
assert.doesNotMatch(describe(255),/SUCCESS/);
for(const value of [NaN,Infinity,-1,256,1.25,null,undefined,true,{},[]]){
  assert.equal(name(value),undefined);
  assert.equal(describe(value),undefined);
  assert.equal(parse(value),undefined);
}
for(const value of ['',' ','-1','+1','256','1.5','1e2','0x100','0x','0xzz','0xac more','OP_17',
  'PUSHBYTES_0','OP_PUSHBYTES_76','OP_SUCCESS186','OP_SUCCESS255','OP_CATX','OP_OP_IF','OP_CHECKSIG',
  'OP_','__proto__','constructor','toString'])assert.equal(parse(value),undefined,value);

// Optional local reference check. Normal CI never needs the network or a Core checkout.
if(process.argv[2]){
  const header=fs.readFileSync(process.argv[2],'utf8');
  let checked=0;
  for(const [,label,byte] of header.matchAll(/^\s*(OP_[A-Z0-9_]+)\s*=\s*0x([0-9a-fA-F]+)\s*,/gm)){
    assert.equal(name(parseInt(byte,16)),label);
    checked++;
  }
  assert.equal(checked,113,'Review Bitcoin Core opcodetype changes');
}
console.log('All 256 Script byte names, aliases, descriptions and invalid inputs passed.');
