// Byte labels follow Bitcoin Core's opcodetype in src/script/script.h.
// A name identifies an instruction, not whether a particular spend is valid.
(function(global){
  'use strict';
  const names={}, descriptions=[], codes=new Map();
  function register(code,label,description){
    names[code]='OP_'+label;
    codes.set(label,code);
    descriptions[code]=description;
  }
  register(0,'0','Push an empty byte string (false).');
  for(let n=1;n<=75;n++)register(n,'PUSHBYTES_'+n,'Push the next '+n+(n===1?' byte.':' bytes.'));
  register(0x4c,'PUSHDATA1','Read a one-byte length and push that many bytes.');
  register(0x4d,'PUSHDATA2','Read a two-byte little-endian length and push that many bytes.');
  register(0x4e,'PUSHDATA4','Read a four-byte little-endian length and push that many bytes.');
  register(0x4f,'1NEGATE','Push the number −1.');
  register(0x50,'RESERVED','Reserved in legacy Script.');
  for(let n=1;n<=16;n++)register(0x50+n,String(n),'Push the number '+n+'.');

  register(0x61,'NOP','Do nothing.');
  register(0x62,'VER','Reserved in legacy Script.');
  register(0x63,'IF','Take this branch if the popped value is true.');
  register(0x64,'NOTIF','Take this branch if the popped value is false.');
  register(0x65,'VERIF','Disabled conditional instruction.');
  register(0x66,'VERNOTIF','Disabled conditional instruction.');
  register(0x67,'ELSE','Switch to the other conditional branch.');
  register(0x68,'ENDIF','End the current conditional.');
  register(0x69,'VERIFY','Pop the top item and fail if it is false.');
  register(0x6a,'RETURN','Fail if executed. Often marks a data output.');

  register(0x6b,'TOALTSTACK','Move the top item to the alternate stack.');
  register(0x6c,'FROMALTSTACK','Move the top alternate item back to the main stack.');
  register(0x6d,'2DROP','Remove the top two items.');
  register(0x6e,'2DUP','Copy the top two items.');
  register(0x6f,'3DUP','Copy the top three items.');
  register(0x70,'2OVER','Copy the pair just below the top pair.');
  register(0x71,'2ROT','Move the third pair to the top.');
  register(0x72,'2SWAP','Exchange the top two pairs.');
  register(0x73,'IFDUP','Copy the top item if it is true.');
  register(0x74,'DEPTH','Push the number of items on the stack.');
  register(0x75,'DROP','Remove the top item.');
  register(0x76,'DUP','Copy the top item.');
  register(0x77,'NIP','Remove the second item from the top.');
  register(0x78,'OVER','Copy the second item to the top.');
  register(0x79,'PICK','Pop a depth and copy the item at that depth.');
  register(0x7a,'ROLL','Pop a depth and move the item at that depth to the top.');
  register(0x7b,'ROT','Move the third item to the top.');
  register(0x7c,'SWAP','Exchange the top two items.');
  register(0x7d,'TUCK','Copy the top item below the second item.');

  const disabled='Disabled in legacy Script.';
  register(0x7e,'CAT',disabled);
  register(0x7f,'SUBSTR',disabled);
  register(0x80,'LEFT',disabled);
  register(0x81,'RIGHT',disabled);
  register(0x82,'SIZE','Push the byte length of the top item.');
  register(0x83,'INVERT',disabled);
  register(0x84,'AND',disabled);
  register(0x85,'OR',disabled);
  register(0x86,'XOR',disabled);
  register(0x87,'EQUAL','Compare two byte strings for equality.');
  register(0x88,'EQUALVERIFY','Fail if the two byte strings differ.');
  register(0x89,'RESERVED1','Reserved in legacy Script.');
  register(0x8a,'RESERVED2','Reserved in legacy Script.');

  register(0x8b,'1ADD','Add one to the top number.');
  register(0x8c,'1SUB','Subtract one from the top number.');
  register(0x8d,'2MUL',disabled);
  register(0x8e,'2DIV',disabled);
  register(0x8f,'NEGATE','Reverse the sign of the top number.');
  register(0x90,'ABS','Take the absolute value.');
  register(0x91,'NOT','Check whether the number is zero.');
  register(0x92,'0NOTEQUAL','Check whether the number is nonzero.');
  register(0x93,'ADD','Add two numbers.');
  register(0x94,'SUB','Subtract the top number from the one below.');
  register(0x95,'MUL',disabled);
  register(0x96,'DIV',disabled);
  register(0x97,'MOD',disabled);
  register(0x98,'LSHIFT',disabled);
  register(0x99,'RSHIFT',disabled);
  register(0x9a,'BOOLAND','Check whether both numbers are nonzero.');
  register(0x9b,'BOOLOR','Check whether either number is nonzero.');
  register(0x9c,'NUMEQUAL','Compare two numbers for equality.');
  register(0x9d,'NUMEQUALVERIFY','Fail if the two numbers differ.');
  register(0x9e,'NUMNOTEQUAL','Check whether two numbers differ.');
  register(0x9f,'LESSTHAN','Check if the lower number is less than the top one.');
  register(0xa0,'GREATERTHAN','Check if the lower number is greater than the top one.');
  register(0xa1,'LESSTHANOREQUAL','Check if the lower number is at most the top one.');
  register(0xa2,'GREATERTHANOREQUAL','Check if the lower number is at least the top one.');
  register(0xa3,'MIN','Keep the smaller number.');
  register(0xa4,'MAX','Keep the larger number.');
  register(0xa5,'WITHIN','Check a range, including the lower bound and excluding the upper.');

  register(0xa6,'RIPEMD160','Hash the top item with RIPEMD-160.');
  register(0xa7,'SHA1','Hash the top item with SHA-1.');
  register(0xa8,'SHA256','Hash the top item with SHA-256.');
  register(0xa9,'HASH160','Apply SHA-256, then RIPEMD-160.');
  register(0xaa,'HASH256','Apply SHA-256 twice.');
  register(0xab,'CODESEPARATOR','Mark a boundary for signature hashing.');
  register(0xac,'CHECKSIG','Check a signature against a public key.');
  register(0xad,'CHECKSIGVERIFY','Check a signature and fail if the check is false.');
  register(0xae,'CHECKMULTISIG','Check multiple signatures. Disabled in tapscript.');
  register(0xaf,'CHECKMULTISIGVERIFY','Verify multiple signatures. Disabled in tapscript.');
  register(0xb0,'NOP1','Reserved no-op.');
  register(0xb1,'CHECKLOCKTIMEVERIFY','Check an absolute lock time (also called NOP2).');
  register(0xb2,'CHECKSEQUENCEVERIFY','Check a relative lock time (also called NOP3).');
  for(let n=4;n<=10;n++)register(0xaf+n,'NOP'+n,'Reserved no-op.');
  register(0xba,'CHECKSIGADD','Tapscript signature check that increments a counter on success.');
  for(let n=0xbb;n<=0xfe;n++)register(n,'UNKNOWN_'+n,'Unassigned in legacy Script.');
  register(0xff,'INVALIDOPCODE','Invalid opcode marker.');

  // BIP342 gives these bytes a different meaning in tapscript. Retain the
  // standard byte names and accept the tapscript spellings for lookup too.
  for(const [lo,hi] of [[80,80],[98,98],[126,129],[131,134],[137,138],[141,142],[149,153],[187,254]]){
    for(let n=lo;n<=hi;n++){
      codes.set('SUCCESS'+n,n);
      descriptions[n]+=' OP_SUCCESS'+n+' in tapscript.';
    }
  }
  codes.set('FALSE',0);
  codes.set('TRUE',0x51);
  codes.set('NOP2',0xb1);
  codes.set('NOP3',0xb2);
  codes.set('CLTV',0xb1);
  codes.set('CSV',0xb2);

  const byte=n=>Number.isInteger(n)&&n>=0&&n<=255;
  const name=code=>byte(code)?names[code]:undefined;
  const describe=code=>byte(code)?descriptions[code]:undefined;
  function parse(text){
    if(typeof text!=='string')return byte(text)?text:undefined;
    const token=text.trim();
    // Bare numbers always denote a byte. OP_1 means push one (byte 81).
    if(/^(?:[0-9]{1,3}|0[xX][0-9a-fA-F]{1,2})$/.test(token)){
      const value=Number(token);
      return byte(value)?value:undefined;
    }
    if(!/^[A-Za-z0-9_]+$/.test(token))return undefined;
    return codes.get(token.toUpperCase().replace(/^OP_/,''));
  }
  global.GatewayScriptOpcodes=Object.freeze({name,describe,parse,names:Object.freeze(names)});
})(window);
