'use strict';
// Independent expected results shared by the native and sandboxed runs.
// Tests supply position 7, with seven preceding lengths totalling 100.
const {createHash}=require('node:crypto');
const sha=data=>createHash('sha256').update(data).digest('hex');
const witness='751e76e8199196d454941c45d1b3a323f1433bd6';
const key='0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
const tx='0100000001'+'00'.repeat(41)+'01'+'2a00000000000000'+'00'+'00000000';
module.exports={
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
  BYTE_AT:['BYTE_AT("ff0b", 1)',11n],BIT_RSHIFT:['BIT_RSHIFT(10, 1)',5n],
  PAYMENT_HEX:['PAYMENT_HEX("AaFF")','aaff'],
  PAYMENT_SCRIPT_TYPE:['PAYMENT_SCRIPT_TYPE("0014'+witness+'")','p2wpkh'],
  PAYMENT_BASE58:['PAYMENT_BASE58(0, "'+'00'.repeat(20)+'")','1111111111111111111114oLvT2'],
  PAYMENT_WITNESS:['PAYMENT_WITNESS(0, "'+witness+'")','bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4'],
  PAYMENT_ADDRESS:['PAYMENT_ADDRESS("0014'+witness+'")','bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4'],
  PAYMENT_PUBLIC_KEY:['PAYMENT_PUBLIC_KEY("21'+key+'ac")',key],
  PAYMENT_POSITION_KEY:['PAYMENT_POSITION_KEY(10, 2, 3)','000000000000000a0000000200000003'],
  UTC_BLOCK_TIME:['UTC_BLOCK_TIME(1231006505)','2009-01-03T18:15:05Z'],
  READ_LE_UINT:['READ_LE_UINT("013412", 1, 2)',4660n],
  READ_COMPACT_SIZE:['READ_COMPACT_SIZE("fdfd00", 0)',253n],
  OUTPUT_TOTAL:['OUTPUT_TOTAL("'+tx+'")',42n],
  COUNT_FLAGS_BEFORE:['COUNT_FLAGS_BEFORE(length)',7n],
  COINBASE_TEXT:['COINBASE_TEXT("000361626300")','abc'],
  SATS_BEFORE_HEIGHT:['SATS_BEFORE_HEIGHT(1)',5000000000n],
  SAT_RARITY:['SAT_RARITY(210000)','epic'],
  SAT_NAME:['SAT_NAME(0)','nvtdijuwxlp'],
  SAT_PERCENTILE:['SAT_PERCENTILE(0)','0%'],
  READ_ORD_ENVELOPE:['READ_ORD_ENVELOPE("0063036f7264000361626368", 0, "count")',1n]
};
