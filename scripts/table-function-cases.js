'use strict';
// Independent expected results shared by the native and sandboxed runs.
// Tests supply position 7, with seven preceding lengths totalling 100.
const {createHash}=require('node:crypto');
const sha=data=>createHash('sha256').update(data).digest('hex');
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
  BYTE_AT:['BYTE_AT("ff0b", 1)',11n],BIT_RSHIFT:['BIT_RSHIFT(10, 1)',5n]
};
