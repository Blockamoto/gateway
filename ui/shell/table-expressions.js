'use strict';
// Table expressions are data. The interpreter only sees scalar fields, named
// parameters and the resolver supplied by the sheet. Custom JavaScript is
// passed to the isolated executor and never compiled in the host.
(function(host){
host.GatewayExpressions=(()=>{
  const scopes=new Set(['blocks','transactions','inputs','outputs','witnesses','script']);
  const nativeHex=/(?:^|\.)(?:raw_hex|stripped_hex|header_hex|script_sig|script_pubkey|token_bytes|data)$/;
  const MAX_RAW_HEX=8000000, MAX_TEXT=131072, MAX_INT=1n<<4096n, MAX_DEPTH=40;
  const fail=message=>{throw new Error(message)};
  const canonical=s=>s.trim().toLowerCase();
  const reserved=name=>['true','false','null','__proto__','prototype','constructor'].includes(canonical(name));
  // Original source columns available to prefix functions, including
  // earlier siblings that are outside the displayed page.
  const summable=Object.freeze({
    transactions:'tx_index version offset length input_count output_count locktime stripped_size weight marker flag'.split(' '),
    inputs:'input_index offset length prev_vout sequence script_offset script_length item_count'.split(' '),
    outputs:'output_index offset length value_sats script_offset script_length'.split(' '),
    witnesses:'item_index item_count offset length data_offset data_length'.split(' '),
    script:'token_index opcode offset length data_offset data_length'.split(' ')
  });
  const blockNumbers=Object.freeze(['height','version','timestamp','bits','nonce','transaction_count','length','subsidy_sats']);
  const precedence={'=':1,'==':1,'!=':1,'<>':1,'>':1,'<':1,'>=':1,'<=':1,'&':2,'+':3,'-':3,'*':4,'/':4,'%':4,'^':5};
  const digest=parts=>SHA256_TEXT(JSON.stringify(['table-expression-v1',...parts]));
  // Only explicitly declared byte functions can receive oversized Bitcoin
  // fields. This wrapper contains data and a per-row cache, no calculations.
  class HexView{
    constructor(text){
      if(typeof text!=='string'||text.length%2||/[^a-f0-9]/i.test(text))fail('Expected whole bytes in hexadecimal.');
      this.text=text;this.cache=new Map();
    }
  }
  function normal(value){
    if(value instanceof HexView)fail('Large byte fields require a byte function.');
    return value;
  }

  // A small precedence parser. Strings use doubled quotes, and [field names]
  // preserve spaces. Paths are opaque identifiers, never property traversals.
  function parse(source){
    const token=/\s*(?:(\d+)|([a-z_][a-z_0-9]*(?:\.[a-z_][a-z_0-9]*)*)|\[([^\[\]\r\n]+)\]|"((?:[^"]|"")*)"|'((?:[^']|'')*)'|(>=|<=|<>|!=|==|[()=+*\/%^,&<>-]))/iy;
    let current,index=0,count=0;
    function next(){
      const old=current;
      current=null;
      if(index===source.length)return old;
      token.lastIndex=index;
      const match=token.exec(source);
      if(!match)fail('Unexpected character at '+(index+1)+'.');
      if(++count>384)fail('Too many terms in this expression.');
      index=token.lastIndex;
      const [,number,id,field,double,single,symbol]=match;
      if(number)current=['int',String(BigInt(number))];
      else if(id)current=['id',canonical(id)];
      else if(field)current=['ref',canonical(field)];
      else if(double!==undefined)current=['text',double.replaceAll('""','"')];
      else if(single!==undefined)current=['text',single.replaceAll("''","'")];
      else current=['symbol',symbol];
      return old;
    }
    const is=s=>current?.[0]==='symbol'&&current[1]===s;
    function close(){
      if(!is(')'))fail('Expected a closing parenthesis.');
      next();
    }
    function expression(min=1,depth=0){
      if(depth>MAX_DEPTH)fail('Expression is nested too deeply.');
      if(!current)fail('Expected a field, a function or a value.');
      let node;
      if(is('(')){next();node=expression(1,depth+1);close()}
      else if(is('-')||is('+'))node=['unary',next()[1],expression(6,depth+1)];
      else if(current[0]==='symbol')fail('Unexpected symbol '+current[1]+'.');
      else {
        node=next();
        if(node[0]==='id'){
          const name=node[1];
          if(is('(')){
            next();
            const args=[];
            if(!is(')'))for(;;){
              if(args.length>=32)fail('At most 32 arguments are allowed.');
              args.push(expression(1,depth+1));
              if(!is(','))break;
              next();
            }
            close();node=['call',name.toUpperCase(),...args];
          }else if(name==='true'||name==='false')node=['bool',name==='true'];
          else if(name==='null')node=['null',null];
          else node=['ref',name];
        }
        if(node[0]==='ref'){
          node[1]=node[1].replace(/^self\./,'');
          if(!node[1]||node[1].split('.').some(reserved))fail('Invalid field reference.');
        }
      }
      while(current?.[0]==='symbol'&&precedence[current[1]]>=min){
        const op=next()[1];
        node=['binary',op,node,expression(precedence[op]+(op==='^'?0:1),depth+1)];
      }
      return node;
    }
    next();
    const tree=expression();
    if(current)fail('Unexpected token '+current[1]+'.');
    return tree;
  }

  function scalar(value){
    if(value===null||typeof value==='boolean')return value;
    if(typeof value==='string'){
      if(value.length>MAX_TEXT)fail('Text exceeds the field size limit.');
      return value;
    }
    if(typeof value==='number'&&Number.isSafeInteger(value))return BigInt(value);
    if(typeof value==='bigint'&&value>-MAX_INT&&value<MAX_INT)return value;
    fail('Expected text, a Boolean, or a bounded exact integer.');
  }
  function int(value){
    if(typeof value==='bigint')return value;
    if(typeof value==='string'&&value.length<=1234&&/^-?\d+$/.test(value))return scalar(BigInt(value));
    fail('Expected an integer.');
  }
  function bounded(value,max){
    const n=int(value);
    if(n<0n||n>BigInt(max))fail('Expected an integer from 0 to '+max+'.');
    return Number(n);
  }
  function binary(op,a,b){
    if(a===null||b===null)return null;
    if(op==='&')return String(a)+String(b);
    if(precedence[op]===1){
      if(typeof a!==typeof b)fail('Compare fields of the same type.');
      switch(op){
      case '=':case '==':return a===b;
      case '!=':case '<>':return a!==b;
      case '<':return a<b;
      case '<=':return a<=b;
      case '>':return a>b;
      case '>=':return a>=b;
      }
    }
    a=int(a);b=int(b);
    if((op==='/'||op==='%')&&b===0n)fail('Division by zero.');
    switch(op){
    case '+':return a+b;
    case '-':return a-b;
    case '*':return a*b;
    case '/':
      if(a%b!==0n)fail('Division is inexact. Use QUOTIENT for integer division or FORMAT_DECIMAL for units.');
      return a/b;
    case '%':return a%b;
    case '^':{
      const exponent=bounded(b,4096);
      if(exponent*(a.toString(2).replace('-','').length-1)>4096)fail('Integer is too large.');
      return a**b;
    }
    }
    fail('Unknown operator.');
  }
  // These declarations are the shipped library. They use the editor's
  // JavaScript subset and only reference other named, inspectable functions.
  // A function's directives are public calling conventions, including on a
  // custom or renamed function. Names never determine how arguments bind.
  function IF(condition, yes, no) {
    "use lazy";
    const test = condition();
    if (test === null) return null;
    return NOT(test) ? no() : yes();
  }
  function AND(first, ...rest) {
    let result = true;
    for (let i = -1; i < rest.length; i++) {
      const value = i < 0 ? first : rest.at(i);
      if (value === null) return null;
      result = result && !NOT(value);
    }
    return result;
  }
  function OR(first, ...rest) {
    let result = false;
    for (let i = -1; i < rest.length; i++) {
      const value = i < 0 ? first : rest.at(i);
      if (value === null) return null;
      result = result || !NOT(value);
    }
    return result;
  }
  function NOT(value) {
    if (value === null) return null;
    if (typeof value !== "boolean" && typeof value !== "bigint")
      throw Error("Expected a Boolean condition.");
    return !value;
  }
  function IS_UNKNOWN(value) {
    return value === null;
  }
  function COALESCE(first, ...rest) {
    "use lazy";
    let value = first();
    for (let i = 0; value === null && i < rest.length; i++) {
      value = rest.at(i)();
    }
    return value;
  }
  function SUM(first, ...rest) {
    let total = VALUE(first);
    if (total === null) return null;
    for (let i = 0; i < rest.length; i++) {
      const value = VALUE(rest.at(i));
      if (value === null) return null;
      total += value;
    }
    return total;
  }
  function MIN(first, ...rest) {
    let minimum = VALUE(first);
    if (minimum === null) return null;
    for (let i = 0; i < rest.length; i++) {
      const value = VALUE(rest.at(i));
      if (value === null) return null;
      if (value < minimum) minimum = value;
    }
    return minimum;
  }
  function MAX(first, ...rest) {
    let maximum = VALUE(first);
    if (maximum === null) return null;
    for (let i = 0; i < rest.length; i++) {
      const value = VALUE(rest.at(i));
      if (value === null) return null;
      if (value > maximum) maximum = value;
    }
    return maximum;
  }
  function ABS(value) {
    if (value === null) return null;
    const n = VALUE(value);
    return n < 0n ? -n : n;
  }
  function MOD(value, divisor) {
    if (value === null || divisor === null) return null;
    const d = VALUE(divisor);
    if (d === 0n) throw Error("Division by zero.");
    return VALUE(value) % d;
  }
  function QUOTIENT(value, divisor) {
    if (value === null || divisor === null) return null;
    const d = VALUE(divisor);
    if (d === 0n) throw Error("Division by zero.");
    return VALUE(value) / d;
  }
  function FORMAT_DECIMAL(value, places) {
    if (value === null || places === null) return null;
    const n = VALUE(value);
    const scale = Number(VALUE(places));
    if (scale < 0 || scale > 256) throw Error("Expected an integer from 0 to 256.");
    const sign = n < 0n ? "-" : "";
    const digits = String(n < 0n ? -n : n).padStart(scale + 1, "0");
    if (scale === 0) return sign + digits;
    return sign + digits.slice(0, -scale) + "." + digits.slice(-scale);
  }
  function LEN(text) {
    if (text === null) return null;
    const s = String(text);
    let length = 0n;
    for (let i = 0; i < s.length; i++) {
      if (s.codePointAt(i) > 65535) i++;
      length++;
    }
    return length;
  }
  function LEFT(text, count = 1n) {
    if (text === null || count === null) return null;
    const s = String(text);
    const limit = Number(VALUE(count));
    if (limit < 0 || limit > 131072) throw Error("Expected an integer from 0 to 131072.");
    let end = 0;
    for (let n = 0; n < limit && end < s.length; n++) {
      end += s.codePointAt(end) > 65535 ? 2 : 1;
    }
    return s.slice(0, end);
  }
  function RIGHT(text, count = 1n) {
    if (text === null || count === null) return null;
    const s = String(text);
    const limit = Number(VALUE(count));
    if (limit < 0 || limit > 131072) throw Error("Expected an integer from 0 to 131072.");
    let start = s.length;
    for (let n = 0; n < limit && start > 0; n++) {
      start--;
      if (start > 0 && s.codePointAt(start - 1) > 65535) start--;
    }
    return s.slice(start);
  }
  function LOWER(text) {
    return text === null ? null : String(text).toLowerCase();
  }
  function UPPER(text) {
    return text === null ? null : String(text).toUpperCase();
  }
  function CONCAT(first, ...rest) {
    if (first === null) return null;
    let text = String(first);
    for (let i = 0; i < rest.length; i++) {
      const value = rest.at(i);
      if (value === null) return null;
      text += String(value);
    }
    return text;
  }
  function VALUE(text) {
    if (text === null || typeof text === "bigint") return text;
    if (typeof text !== "string" || text.length > 1234) throw Error("Expected an integer.");
    const start = text.startsWith("-") ? 1 : 0;
    if (start === text.length) throw Error("Expected an integer.");
    for (let i = start; i < text.length; i++) {
      const digit = text.charCodeAt(i);
      if (digit < 48 || digit > 57) throw Error("Expected an integer.");
    }
    const n = BigInt(text);
    if ((n < 0n ? -n : n) >= (1n << 4096n)) throw Error("Expected a bounded exact integer.");
    return n;
  }
  function POSITION() {
    return this.position;
  }
  function SUM_BEFORE(value) {
    "use prefix";
    if (this.position === 0n) return 0n;
    if (this.previous === null || value === null) return null;
    return this.previous + value;
  }
  function COMPACT_SIZE_LEN(value) {
    if (value === null) return null;
    const n = VALUE(value);
    if (n < 0n || n > 0xffffffffffffffffn) {
      throw Error("CompactSize needs an unsigned 64-bit integer.");
    }
    if (n < 253n) return 1n;
    if (n <= 65535n) return 3n;
    if (n <= 4294967295n) return 5n;
    return 9n;
  }
  function SHA256(bytes) {
    "use bytes";
    if (bytes === null) return null;
    const size = Number(BYTE_LEN(bytes));
    const constants = [
      0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
      0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
      0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
      0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
      0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
      0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
      0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
      0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2
    ];
    let state = [0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,
                 0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19];
    const padding = (55 - size % 64 + 64) % 64;
    const data = bytes + "80" + "00".repeat(padding) + (size * 8).toString(16).padStart(16, "0");
    for (let offset = 0; offset < data.length; offset += 128) {
      const words = [];
      for (let i = offset; i < offset + 128; i += 8) {
        words.push(parseInt(data.slice(i, i + 8), 16));
      }
      for (let i = 16; i < 64; i++) {
        const x = words.at(i - 15), y = words.at(i - 2);
        const s0 = (x >>> 7 | x << 25) ^ (x >>> 18 | x << 14) ^ (x >>> 3);
        const s1 = (y >>> 17 | y << 15) ^ (y >>> 19 | y << 13) ^ (y >>> 10);
        words.push((words.at(i - 16) + s0 + words.at(i - 7) + s1) >>> 0);
      }
      let a = state.at(0), b = state.at(1), c = state.at(2), d = state.at(3);
      let e = state.at(4), f = state.at(5), g = state.at(6), h = state.at(7);
      for (let i = 0; i < 64; i++) {
        const upper = (e >>> 6 | e << 26) ^ (e >>> 11 | e << 21) ^ (e >>> 25 | e << 7);
        const choose = (e & f) ^ (~e & g);
        const t1 = h + upper + choose + constants.at(i) + words.at(i);
        const lower = (a >>> 2 | a << 30) ^ (a >>> 13 | a << 19) ^ (a >>> 22 | a << 10);
        const majority = (a & b) ^ (a & c) ^ (b & c);
        h = g; g = f; f = e; e = (d + t1) >>> 0;
        d = c; c = b; b = a; a = (t1 + lower + majority) >>> 0;
      }
      state = [
        (state.at(0) + a) >>> 0, (state.at(1) + b) >>> 0,
        (state.at(2) + c) >>> 0, (state.at(3) + d) >>> 0,
        (state.at(4) + e) >>> 0, (state.at(5) + f) >>> 0,
        (state.at(6) + g) >>> 0, (state.at(7) + h) >>> 0
      ];
    }
    let result = "";
    for (let i = 0; i < state.length; i++) {
      result += state.at(i).toString(16).padStart(8, "0");
    }
    return result;
  }
  function SHA256_TEXT(text) {
    if (text === null) return null;
    const s = String(text);
    let bytes = "";
    for (let i = 0; i < s.length; i++) {
      let n = s.codePointAt(i);
      if (n > 65535) i++;
      if (n >= 0xd800 && n <= 0xdfff) n = 0xfffd;
      if (n < 128) {
        bytes += n.toString(16).padStart(2, "0");
      } else {
        if (n < 2048) {
          bytes += (192 | n >> 6).toString(16);
        } else {
          if (n < 65536) {
            bytes += (224 | n >> 12).toString(16);
          } else {
            bytes += (240 | n >> 18).toString(16);
            bytes += (128 | n >> 12 & 63).toString(16);
          }
          bytes += (128 | n >> 6 & 63).toString(16);
        }
        bytes += (128 | n & 63).toString(16);
      }
    }
    return SHA256(bytes);
  }
  function HASH256(bytes) {
    "use bytes";
    return SHA256(SHA256(bytes));
  }
  function REVERSE_BYTES(bytes) {
    "use bytes";
    if (bytes === null) return null;
    const size = Number(BYTE_LEN(bytes));
    const parts = [];
    let part = "";
    for (let i = size * 2; i > 0; i -= 2) {
      part += bytes.slice(i - 2, i);
      if (part.length === 4096) {
        parts.push(part);
        part = "";
      }
    }
    parts.push(part);
    return parts.join("").toLowerCase();
  }
  function BYTE_LEN(bytes) {
    "use bytes";
    if (bytes === null) return null;
    if (typeof bytes !== "string" || bytes.length % 2 !== 0)
      throw Error("Expected whole bytes in hexadecimal.");
    for (let i = 0; i < bytes.length; i++) {
      const c = bytes.charCodeAt(i);
      if (!(c >= 48 && c <= 57 || c >= 65 && c <= 70 || c >= 97 && c <= 102))
        throw Error("Expected whole bytes in hexadecimal.");
    }
    return BigInt(bytes.length / 2);
  }
  function BYTE_AT(bytes, index) {
    "use bytes";
    if (bytes === null || index === null) return null;
    const size = BYTE_LEN(bytes), i = VALUE(index);
    if (i < 0n || i >= size)
      throw Error("Byte index outside this field. Indexing starts at zero.");
    const offset = Number(i) * 2;
    return BigInt(parseInt(bytes.slice(offset, offset + 2), 16));
  }
  function BIT_RSHIFT(value, count) {
    if (value === null || count === null) return null;
    const shift = VALUE(count);
    if (shift < 0n || shift > 4096n) throw Error("Expected an integer from 0 to 4096.");
    return VALUE(value) >> shift;
  }

  // Payment destinations
  function PAYMENT_HEX(bytes) {
    "use bytes";
    if (typeof bytes !== "string" || bytes.length % 2 || bytes.length > 134) return null;
    const text = bytes.toLowerCase();
    for (let i = 0; i < text.length; i++) {
      if (!"0123456789abcdef".includes(text.at(i))) return null;
    }
    return text;
  }
  function PAYMENT_SCRIPT_TYPE(script) {
    "use bytes";
    if (typeof script !== "string" || script.length % 2) return null;
    // Only OP_RETURN can match a script longer than a 65-byte key and its two opcodes.
    if (script.length > 134) return script.slice(0, 2).toLowerCase() === "6a" ? "op_return" : "nonstandard";
    const s = PAYMENT_HEX(script);
    if (s === null) return null;
    if (s.length === 50 && s.startsWith("76a914") && s.endsWith("88ac")) return "p2pkh";
    if (s.length === 46 && s.startsWith("a914") && s.endsWith("87")) return "p2sh";
    if (s.length === 44 && s.startsWith("0014")) return "p2wpkh";
    if (s.length === 68 && s.startsWith("0020")) return "p2wsh";
    if (s.length === 68 && s.startsWith("5120")) return "p2tr";
    if (s.startsWith("6a")) return "op_return";
    if ((s.length === 70 && s.startsWith("21") || s.length === 134 && s.startsWith("41")) && s.endsWith("ac")) return "p2pk";
    return "nonstandard";
  }
  function PAYMENT_BASE58(version, hash) {
    "use bytes";
    const payload = PAYMENT_HEX(hash);
    if (payload === null || payload.length !== 40 || (version !== 0n && version !== 5n)) return null;
    const body = version.toString(16).padStart(2, "0") + payload;
    const all = body + HASH256(body).slice(0, 8);
    const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz";
    let number = BigInt("0x" + all);
    let result = "";
    while (number > 0n) {
      result = alphabet.at(Number(number % 58n)) + result;
      number /= 58n;
    }
    for (let i = 0; all.slice(i, i + 2) === "00"; i += 2) result = "1" + result;
    return result;
  }
  function PAYMENT_WITNESS(version, program) {
    "use bytes";
    const data = PAYMENT_HEX(program);
    if (data === null || (version !== 0n && version !== 1n)) return null;
    if (data.length !== 64 && !(version === 0n && data.length === 40)) return null;
    // Expand the high bits of b and c, separator, low bits, then witness version.
    const words = [3, 3, 0, 2, 3, Number(version)];
    let acc = 0;
    let bits = 0;
    for (let i = 0; i < data.length; i += 2) {
      acc = ((acc << 8) | parseInt(data.slice(i, i + 2), 16)) & 4095;
      bits += 8;
      while (bits >= 5) {
        bits -= 5;
        words.push((acc >>> bits) & 31);
      }
    }
    if (bits) words.push((acc << (5 - bits)) & 31);
    const generator = [0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3];
    let check = 1;
    for (let i = 0; i < words.length + 6; i++) {
      const top = check >>> 25;
      check = ((check & 0x1ffffff) << 5) ^ (i < words.length ? words.at(i) : 0);
      for (let bit = 0; bit < 5; bit++) {
        if ((top >>> bit) & 1) check ^= generator.at(bit);
      }
    }
    check ^= version === 0n ? 1 : 0x2bc830a3;
    const alphabet = "qpzry9x8gf2tvdw0s3jn54khce6mua7l";
    let address = "bc1";
    for (let i = 5; i < words.length; i++) address += alphabet.at(words.at(i));
    for (let shift = 25; shift >= 0; shift -= 5) address += alphabet.at((check >>> shift) & 31);
    return address;
  }
  function PAYMENT_ADDRESS(script) {
    "use bytes";
    if (typeof script !== "string" || script.length > 68) return null;
    const kind = PAYMENT_SCRIPT_TYPE(script);
    if (kind === "p2pkh") return PAYMENT_BASE58(0n, script.slice(6, -4));
    if (kind === "p2sh") return PAYMENT_BASE58(5n, script.slice(4, -2));
    if (kind === "p2wpkh" || kind === "p2wsh") return PAYMENT_WITNESS(0n, script.slice(4));
    if (kind === "p2tr") return PAYMENT_WITNESS(1n, script.slice(4));
    return null;
  }
  function PAYMENT_PUBLIC_KEY(script) {
    "use bytes";
    if (PAYMENT_SCRIPT_TYPE(script) !== "p2pk") return null;
    const key = script.slice(2, -2).toLowerCase();
    const prefix = key.slice(0, 2);
    if (key.length === 66 ? prefix !== "02" && prefix !== "03" : prefix !== "04") return null;
    const p = (1n << 256n) - (1n << 32n) - 977n;
    const x = BigInt("0x" + key.slice(2, 66));
    if (x >= p) return null;
    const rhs = (x * x * x + 7n) % p;
    let y = 1n;
    if (prefix === "04") {
      y = BigInt("0x" + key.slice(66));
      if (y >= p) return null;
    } else {
      // For this prime a square root, when present, is rhs raised to (p + 1) / 4.
      let base = rhs;
      for (let power = (p + 1n) >> 2n; power > 0n; power >>= 1n) {
        if (power & 1n) y = (y * base) % p;
        base = (base * base) % p;
      }
    }
    return y * y % p === rhs ? key : null;
  }
  function PAYMENT_POSITION_KEY(height, tx, output) {
    if (typeof height !== "bigint" || typeof tx !== "bigint" || typeof output !== "bigint") return null;
    if (height < 0n || height > 0x7fffffffffffffffn || tx < 0n || tx > 0xffffffffn || output < 0n || output > 0xffffffffn) return null;
    return height.toString(16).padStart(16, "0") + tx.toString(16).padStart(8, "0") + output.toString(16).padStart(8, "0");
  }

  // Blocks and transactions
  function UTC_BLOCK_TIME(seconds) {
    if (seconds === null) return null;
    if (seconds < 0n || seconds > 4294967295n) throw Error("Expected a Bitcoin header timestamp.");
    let days = seconds / 86400n;
    let year = 1970;
    for (; year <= 2106; year++) {
      const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
      const span = leap ? 366n : 365n;
      if (days < span) break;
      days -= span;
    }
    const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
    const months = [31n, leap ? 29n : 28n, 31n, 30n, 31n, 30n, 31n, 31n, 30n, 31n, 30n, 31n];
    let month = 0;
    while (days >= months.at(month)) {
      days -= months.at(month);
      month++;
    }
    return String(year) + "-" + String(month + 1).padStart(2, "0") + "-" +
      String(days + 1n).padStart(2, "0") + "T" + String(seconds / 3600n % 24n).padStart(2, "0") +
      ":" + String(seconds / 60n % 60n).padStart(2, "0") + ":" + String(seconds % 60n).padStart(2, "0") + "Z";
  }
  function READ_LE_UINT(hex, position, width) {
    "use bytes";
    if (hex === null || position === null || width === null) return null;
    const start = Number(position);
    const size = Number(width);
    if (size < 1 || size > 8 || start < 0 || (start + size) * 2 > hex.length) throw Error("Truncated integer.");
    let value = 0n;
    for (let i = start + size - 1; i >= start; i--) {
      const pair = hex.slice(i * 2, i * 2 + 2);
      value = (value << 8n) + BigInt("0x" + pair);
    }
    return value;
  }
  function READ_COMPACT_SIZE(hex, position) {
    "use bytes";
    const tag = READ_LE_UINT(hex, position, 1n);
    if (tag === null || tag < 253n) return tag;
    const width = tag === 253n ? 2n : tag === 254n ? 4n : 8n;
    const value = READ_LE_UINT(hex, position + 1n, width);
    if (COMPACT_SIZE_LEN(value) !== width + 1n) throw Error("Noncanonical CompactSize integer.");
    return value;
  }
  function OUTPUT_TOTAL(hex) {
    "use bytes";
    if (hex === null) return null;
    const end = BigInt(hex.length) / 2n - 4n;
    let cursor = 4n;
    const inputs = READ_COMPACT_SIZE(hex, cursor);
    cursor += COMPACT_SIZE_LEN(inputs);
    if (inputs < 1n || inputs * 41n > end - cursor) throw Error("Expected a transaction without witness bytes.");
    for (let i = 0n; i < inputs; i++) {
      cursor += 36n;
      const size = READ_COMPACT_SIZE(hex, cursor);
      cursor += COMPACT_SIZE_LEN(size) + size + 4n;
    }
    const outputs = READ_COMPACT_SIZE(hex, cursor);
    cursor += COMPACT_SIZE_LEN(outputs);
    if (outputs < 1n || outputs * 9n > end - cursor) throw Error("Invalid output count.");
    let total = 0n;
    for (let i = 0n; i < outputs; i++) {
      total += READ_LE_UINT(hex, cursor, 8n);
      cursor += 8n;
      const size = READ_COMPACT_SIZE(hex, cursor);
      cursor += COMPACT_SIZE_LEN(size) + size;
    }
    if (cursor !== end || hex.length % 2) throw Error("Transaction length mismatch.");
    return total;
  }
  function COUNT_FLAGS_BEFORE(flag) {
    "use prefix";
    if (this.position === 0n) return 0n;
    return this.previous + (flag === null ? 0n : 1n);
  }

  // Outpoints and UTXO inputs
  function COINBASE_TEXT(hex) {
    "use bytes";
    if (hex === null) return null;
    if (hex.length % 2 || hex.length > 200) throw Error("Expected up to 100 bytes of coinbase script.");
    const printable = " !\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~";
    const runs = [];
    let text = "";
    for (let i = 0; i <= hex.length; i += 2) {
      const byte = i < hex.length ? Number("0x" + hex.slice(i, i + 2)) : 0;
      if (byte >= 32 && byte <= 126) {
        text += printable.at(byte - 32);
      } else {
        if (text.length >= 3) runs.push(text);
        text = "";
      }
    }
    return runs.join(" · ");
  }

  // Sat issuance
  function SATS_BEFORE_HEIGHT(height) {
    if (typeof height !== "bigint" || height < 0n) return null;
    let total = 0n;
    let subsidy = 5000000000n;
    for (let left = height; left > 0n && subsidy > 0n; left -= 210000n) {
      const blocks = left < 210000n ? left : 210000n;
      total += subsidy * blocks;
      subsidy >>= 1n;
    }
    return total;
  }
  function SAT_RARITY(height, offset = 0n) {
    const first = SATS_BEFORE_HEIGHT(height);
    if (first === null || typeof offset !== "bigint" || offset < 0n) return null;
    if (first + offset >= SATS_BEFORE_HEIGHT(height + 1n)) return null;
    if (offset > 0n) return "common";
    if (height === 0n) return "mythic";
    if (height % 1260000n === 0n) return "legendary";
    if (height % 210000n === 0n) return "epic";
    if (height % 2016n === 0n) return "rare";
    return "uncommon";
  }
  function SAT_NAME(number) {
    const supply = SATS_BEFORE_HEIGHT(33n * 210000n);
    if (typeof number !== "bigint" || number < 0n || number >= supply) return null;
    const letters = "abcdefghijklmnopqrstuvwxyz";
    let name = "";
    for (let n = supply - number; n > 0n; n /= 26n) {
      n -= 1n;
      name = letters.at(Number(n % 26n)) + name;
    }
    return name;
  }
  function SAT_PERCENTILE(number) {
    const supply = SATS_BEFORE_HEIGHT(33n * 210000n);
    if (typeof number !== "bigint" || number < 0n || number >= supply) return null;
    const text = String(Number(number) / Number(supply - 1n) * 100);
    // Expand very small percentages without rounding or printing an exponent.
    const exponent = text.indexOf("e-");
    if (exponent < 0) return text + "%";
    const zeros = Number(text.slice(exponent + 2)) - 1;
    return "0." + "0".repeat(zeros) + text.slice(0, exponent).replace(".", "") + "%";
  }

  // Witness scripts and reveals
  function READ_ORD_ENVELOPE(hex, occurrence, part) {
    "use bytes";
    if (hex === null || occurrence === null || occurrence < 0n || hex.length % 2) return null;
    let p = 0;
    let stage = 0;
    let start = 0;
    let count = 0n;
    let found = null;
    let tag = null;
    let contentType = null;
    let body = false;
    let size = 0n;
    let chunks = [];
    while (p < hex.length) {
      const offset = p / 2;
      const op = Number("0x" + hex.slice(p, p + 2));
      p += 2;
      const push = op <= 78;
      let length = 0;
      if (push) {
        length = op;
        if (op >= 76) {
          const width = op === 76 ? 1 : op === 77 ? 2 : 4;
          if (p + width * 2 > hex.length) return null;
          length = 0;
          for (let b = width - 1; b >= 0; b--) {
            length = length * 256 + Number("0x" + hex.slice(p + b * 2, p + b * 2 + 2));
          }
          p += width * 2;
        }
        if (p + length * 2 > hex.length) return null;
      }
      const dataAt = p;
      p += length * 2;
      if (stage === 1 && op === 99) {
        stage = 2;
        continue;
      }
      if (stage === 2 && push && length === 3 && hex.slice(dataAt, p).toLowerCase() === "6f7264") {
        stage = 3;
        body = false;
        size = 0n;
        chunks = [];
        tag = null;
        contentType = null;
        continue;
      }
      if (stage !== 3) {
        stage = push && length === 0 ? 1 : 0;
        if (stage === 1) start = offset;
        continue;
      }
      if (op === 104) {
        if (count === occurrence) {
          if (part === "offset") found = BigInt(start);
          if (part === "type") found = contentType;
          if (body && part === "bytes") found = size;
          if (body && part === "hash") found = SHA256(chunks.join(""));
        }
        count++;
        stage = 0;
        continue;
      }
      const numeric = op === 79 || (op >= 81 && op <= 96);
      if (!push && !numeric) {
        stage = 0;
        continue;
      }
      if (count !== occurrence || part === "count" || part === "offset") continue;
      const itemBytes = numeric ? 1 : length;
      if (body && part !== "hash") {
        size += BigInt(itemBytes);
        continue;
      }
      const data = push ? hex.slice(dataAt, p).toLowerCase() : op === 79 ? "81" : (op - 80).toString(16).padStart(2, "0");
      if (body) {
        chunks.push(data);
      } else if (tag !== null) {
        if (tag === "01" && contentType === null) contentType = data;
        tag = null;
      } else if (data === "") {
        body = true;
      } else {
        tag = data;
      }
    }
    return part === "count" ? count : found;
  }

  const library=new Map();
  const sourceOf=fn=>Function.prototype.toString.call(fn).replace(/\r\n?/g,'\n').replace(/^  /gm,'');
  // A declaration is the source of its signature and optional evaluation mode.
  // Public names and descriptions are only for discovery and presentation.
  function register(fn,params,description){
    const source=sourceOf(fn);
    const args=source.slice(source.indexOf('(')+1,source.indexOf(')')).split(',').map(s=>s.trim()).filter(Boolean);
    const variadic=args.some(p=>p.startsWith('...'));
    const required=args.filter(p=>!p.startsWith('...')&&!p.includes('=')).length;
    const arity=required===args.length?required:[required,variadic?32:args.length];
    const mode=/^function [^(]+\([^)]*\)\s*\{\s*"use (bytes|prefix|lazy)";/.exec(source)?.[1]||'value';
    library.set(fn.name,{fn,source,arity,mode,signature:fn.name+'('+params+')',description});
  }
  register(IF,'condition, yes, no','Read the condition and only the selected result.');
  register(AND,'value, …','Returns true when all the values are true.');
  register(OR,'value, …','Returns true when any value is true.');
  register(NOT,'value','Reverses a Boolean condition.');
  register(IS_UNKNOWN,'value','Test whether the supplied value is missing.');
  register(COALESCE,'value, …','Read arguments until the first known value.');
  register(SUM,'value, …','Adds the supplied integers.');
  register(MIN,'value, …','Finds the smallest integer.');
  register(MAX,'value, …','Finds the largest integer.');
  register(ABS,'value','Returns the magnitude of an integer.');
  register(MOD,'value, divisor','Returns the remainder after integer division.');
  register(QUOTIENT,'value, divisor','Divides integers and rounds towards zero.');
  register(FORMAT_DECIMAL,'value, places','Returns text with a fixed decimal point. For example, FORMAT_DECIMAL(123000000, 8) returns “1.23000000”.');
  register(LEN,'text','Counts Unicode code points in text.');
  register(LEFT,'text, [count]','Takes characters from the start. The default count is one.');
  register(RIGHT,'text, [count]','Takes characters from the end. The default count is one.');
  register(LOWER,'text','Converts text to lowercase.');
  register(UPPER,'text','Converts text to uppercase.');
  register(CONCAT,'value, …','Joins the values as text.');
  register(VALUE,'text','Reads a signed whole number from text.');
  register(POSITION,'','The original zero-based position within the chain or parent, independent of sorting.');
  register(SUM_BEFORE,'field','Start at zero. Add each earlier sibling in its original order. A missing amount makes the total unknown.');
  register(COMPACT_SIZE_LEN,'value','Counts the bytes needed for a Bitcoin CompactSize integer.');
  register(SHA256,'bytes','Hash hexadecimal bytes once using SHA-256.');
  register(SHA256_TEXT,'text','Hashes the UTF-8 bytes of text once.');
  register(HASH256,'bytes','Hashes hexadecimal bytes twice with SHA-256.');
  register(REVERSE_BYTES,'bytes','Reverses byte order while keeping each byte intact.');
  register(BYTE_LEN,'bytes','Counts the bytes in hexadecimal data.');
  register(BYTE_AT,'bytes, index','Reads one byte at a zero-based index.');
  register(BIT_RSHIFT,'value, count','Shifts the integer right by the specified number of bits.');
  // Only the import verifier needs to know which names were once supplied
  // by older recipes. All registered functions share the same runtime.
  const originalNames=new Set(library.keys());
  register(PAYMENT_HEX,'bytes',"Normalize one complete payment template or its payload to lowercase hex. The longest recognized script is 67 bytes.");
  register(PAYMENT_SCRIPT_TYPE,'script',"Classify a Bitcoin locking script by exact byte length and opcodes. A P2PK shape still needs a valid public key.");
  register(PAYMENT_BASE58,'version, hash',"Encode a 20-byte hash as a mainnet Base58Check payment address. Version 0 identifies a public key hash and version 5 a script hash.");
  register(PAYMENT_WITNESS,'version, program',"Encode a mainnet v0 witness program in Bech32 or a v1 Taproot program in Bech32m. The checksum includes the bc network prefix.");
  register(PAYMENT_ADDRESS,'script',"Extract the hash or witness program from one exact payment script. Bare public keys have their own destination field.");
  register(PAYMENT_PUBLIC_KEY,'script',"Keep the exact SEC encoding of a bare CHECKSIG public key only when its coordinates are on secp256k1.");
  register(PAYMENT_POSITION_KEY,'height, tx, output',"Encode the 0.7.9 payment history sort key with 16 hex digits for height followed by eight each for transaction and output.");
  register(UTC_BLOCK_TIME,'seconds',"Format the header timestamp in UTC using the Gregorian calendar. Works independently of the local clock and time zone.");
  register(READ_LE_UINT,'hex, position, width',"Read one to eight bytes as an unsigned little-endian integer. Position and width are measured in bytes.");
  register(READ_COMPACT_SIZE,'hex, position',"Read the CompactSize count beginning at a byte offset in a hex string. Reject truncated and non-minimal encodings.");
  register(OUTPUT_TOTAL,'hex',"Sum output amounts, in satoshis, from a transaction serialized without witness. Includes change and unspendable outputs.");
  register(COUNT_FLAGS_BEFORE,'flag',"Count earlier transactions with a witness flag in wire order. Transactions without witness omit both marker and flag.");
  register(COINBASE_TEXT,'hex',"Read printable ASCII runs of at least three bytes from the first coinbase input script, as displayed by Gateway 0.7.9. Push-length bytes can also be printable, as in the E before the Genesis headline.");
  register(SATS_BEFORE_HEIGHT,'height',"Count the sats scheduled before a block. Halve the integer reward every 210,000 blocks and stop once the reward reaches zero.");
  register(SAT_RARITY,'height, [offset]',"Classify an issued sat by its block height and zero-based subsidy offset. The first sat uses the highest applicable rarity.");
  register(SAT_NAME,'number',"Convert a zero-based sat number to its lowercase Ord name. Count back from the final supply using bijective base 26.");
  register(SAT_PERCENTILE,'number',"Format the sat number as a percentage of the last scheduled sat number. The 0.7.9 display uses floating-point division and plain decimal text.");
  register(READ_ORD_ENVELOPE,'hex, occurrence, part',"Scan a hexadecimal script in instruction order. Choose count, offset, type (hex), bytes or hash for a zero-based envelope. A malformed push invalidates the script. Absent and empty bodies stay distinct.");
  const builtins=Object.freeze([...library.keys()]);
  const formerlyBundled=name=>library.has(name)&&!originalNames.has(name);
  for(const {fn,source} of library.values()){
    const calls=[...new Set(Array.from(source.matchAll(/\b([A-Z][A-Z0-9_]*)\(/g),m=>m[1])
      .filter(name=>name!==fn.name&&library.has(name)))];
    library.get(fn.name).calls=Object.freeze(calls);
  }
  function inspectBuiltin(name){
    const item=library.get(name);
    if(!item)return null;
    const {signature,source,description,mode,calls,arity}=item;
    return {name,signature,source,description,mode,calls,sourceHash:item.sourceHash??=SHA256_TEXT(source),fingerprint:builtinFingerprint(name),arity:Array.isArray(arity)?[...arity]:arity};
  }
  function builtinFingerprint(name){
    const entry=library.get(name);
    return entry.fingerprint??=digest(['javascript',entry.source,entry.calls.map(builtinFingerprint)]);
  }

  // Cumulative functions consume the source field, including siblings that
  // are off screen. Empty and missing histories have different meanings.
  function positionValue(n){
    if(n==null)return null;
    if(!Number.isSafeInteger(n)||n<0)fail('Invalid source position.');
    return BigInt(n);
  }
  const histories=new WeakMap(),requested=new WeakMap();
  // Cache the positions on this page, not the first N source rows. A high
  // offset, reversed page then costs one forward pass through its siblings.
  function requestPositions(rows){
    const seen=new Set();
    for(const {ordered,position} of rows){
      if(!ordered||typeof ordered!=='object'||!Number.isSafeInteger(position))continue;
      if(!seen.has(ordered)){
        seen.add(ordered);
        requested.set(ordered,new Set());
      }
      requested.get(ordered).add(position);
    }
  }
  function prior(entry,field,context,invoke){
    const pos=positionValue(context.position);
    if(pos===null)return null;
    const count=Number(pos),group=context.ordered;
    if(!group||!Object.hasOwn(group,field))return null;
    const values=group[field];
    if(!Array.isArray(values)||values.length<count)return null;
    let cache=histories.get(group);
    if(!cache){cache=new Map();histories.set(group,cache);}
    const key=(entry.fn?.name||entry.fingerprint)+'/'+field;
    const targets=requested.get(group);
    let history=cache.get(key);
    if(!history){history={at:-1,previous:null};cache.set(key,history);}
    if(history.at===count)return history.previous;
    if(history.targets!==targets){
      history.results=new Map();
      history.targets=targets;
      history.characters=0;
    }
    if(history.results?.has(count))return history.results.get(count);
    // Each step receives the last result and one original field value. Work
    // through the sequence once even if 100 requested positions are reversed.
    if(count<history.at){history.at=-1;history.previous=null;}
    const step=(index,value)=>{
      const n=value==null?null:int(scalar(value));
      return scalar(invoke([n],{position:BigInt(index),previous:history.previous}));
    };
    for(let index=history.at+1;index<=count;index++){
      if(index>0&&values[index-1]===undefined)return null;
      history.previous=step(index,index===0?null:values[index-1]);
      history.at=index;
      if(targets?.has(index)&&history.results.size<4096){
        // Keep scalar totals cheaply. Bound retained text from a custom fold.
        const size=typeof history.previous==='string'?history.previous.length:0;
        if(history.characters+size<=MAX_TEXT){
          history.characters+=size;
          history.results.set(index,history.previous);
        }
      }
    }
    return history.previous;
  }

  // A transaction collection has exactly one owner, the containing block.
  // Descriptors come from the linker. No formula gets a row reader or a way
  // to extend a range. An incomplete page never becomes a smaller total.
  function transactionValues(children,rows,computed,count){
    const refs=Object.create(null);
    if(!Number.isSafeInteger(count)||count<=0||count!==rows.length||
       rows.some((r,i)=>r?.tx_index!==i))return refs;
    for(const {ref,key,field} of children){
      if(Object.hasOwn(refs,ref))continue;
      refs[ref]=rows.map((row,i)=>{
        const v=field?computed[i]?.[field]:row[key];
        return v==null||typeof v==='object'?null:v;
      });
    }
    return refs;
  }
  // The same variadic JavaScript runs for a copy and for a shipped function.
  // Large groups are folded left to right, carrying one result at a time,
  // without exceeding the ordinary 32 argument limit of the sandbox.
  function reduceGroup(values,invoke,frame,checked){
    if(!Array.isArray(values)||!values.length)return null;
    let args=[],value;
    for(const raw of values){
      if(raw==null)return null;
      args.push(int(scalar(raw)));
      if(args.length===32){
        value=checked(invoke(args,frame));
        if(value===null)return null;
        args=[value];
      }
    }
    return value!==undefined&&args.length===1?value:checked(invoke(args,frame));
  }
  function historyFrom(fields){
    const starts=fields?.map(f=>f.historyFrom).filter(Number.isSafeInteger);
    return starts?.length?Math.min(...starts):null;
  }
  const originText=n=>n===0?'Genesis':'block '+n.toLocaleString('en-US');
  function access(field){
    if(field?.historyFrom!=null)return {label:'Needs history',detail:'Needs continuous history from '+originText(field.historyFrom)+' through this block.'};
    if(field?.fixedReferences?.length)return {label:'On demand · fixed',detail:'Also reads the referenced blocks. Missing references return Unknown.'};
    return {label:'On demand',detail:field?.children?.length?'Reads every transaction in the current block.':'Uses data within the current block.'};
  }

  // Only compile can produce an evaluator. Old exports omitted built-in
  // dependencies from expressions. Their identity can check the supplied
  // definitions at import, but cannot authorize a run or reuse saved results.
  const compile=config=>build(config,false);
  const legacyIdentity=config=>build(config,true,true);
  const bundledIdentity=config=>build(config,true,false);
  function build({functions=[],formulas=[],external=[],columns=host.GatewayBitcoinSheet?.columns}={},identityOnly,legacy=false){
    const available=identityOnly?originalNames:library;
    if(!Array.isArray(functions)||!Array.isArray(formulas)||!Array.isArray(external)||functions.length+formulas.length+external.length>128)fail('Use up to 128 fields and functions.');
    const custom=new Map(),byScope=new Map(),all=[],blockSteps=new Map();
    function define(source,scope){
      const fn=scope===null;
      if(typeof source!=='string'||source.length>4096)fail('Each definition must fit in 4,096 characters.');
      if(!fn&&!scopes.has(scope))fail('Choose a field level.');
      const body=source.trim().replace(/^=\s*/,'');
      const split=body.indexOf('=');
      if(split<1)fail(fn?'Use NAME(parameter) = expression.':'Use Field name = expression.');
      const left=body.slice(0,split).trim();
      const header=fn&&/^([a-z_]\w*)\s*\(([^()]*)\)$/i.exec(left);
      if(fn&&!header)fail('Use NAME(parameter) = expression.');
      const name=fn?header[1]:left.replace(/^\[([^\]]+)\]$/,'$1').trim();
      const id=canonical(name),key=fn?name.toUpperCase():id;
      if(!/^[\p{L}_][\p{L}\p{N}_ ()%-]{0,63}$/u.test(name)||reserved(name))fail('Choose a valid '+(fn?'function':'field')+' name.');
      const args=fn&&header[2].trim()?header[2].split(',').map(canonical):[];
      if(args.length>32||new Set(args).size!==args.length||args.some(arg=>!/^[a-z_]\w*$/.test(arg)||reserved(arg)))fail('Use distinct parameter names.');
      if(fn&&available.has(key))fail(name+' is already a built-in function.');
      const native=columns?.[scope]||[];
      if(!fn&&native.some(col=>canonical(col)===key))fail(name+' is already a Bitcoin field.');
      if(!fn&&!byScope.has(scope))byScope.set(scope,new Map());
      const map=fn?custom:byScope.get(scope);
      if(map.has(key))fail('Duplicate '+(fn?'function':'field')+' '+name+'.');
      const tree=parse(body.slice(split+1).trim());
      const entry={name,key,scope,source:source.trim(),args,tree,refs:new Set(),calls:new Set()};
      map.set(key,entry);all.push(entry);
    }
    for(const item of external){
      const {name,params,source,calls=[]}=item||{};
      if(typeof name!=='string'||!/^[a-z_]\w{0,63}$/i.test(name)||reserved(name))fail('Choose a valid external function name.');
      const key=name.toUpperCase();
      if(available.has(key)||custom.has(key))fail('Duplicate function '+name+'.');
      if(!Array.isArray(params)||params.length>32||params.some(p=>typeof p!=='string'||!/^[a-z_$][\w$]*$/i.test(p))||new Set(params).size!==params.length)fail('Use distinct external parameter names.');
      if(typeof source!=='string'||!source.trim()||source.length>16384)fail('Provide JavaScript source up to 16,384 characters.');
      if(!Array.isArray(calls)||calls.length>128||calls.some(n=>typeof n!=='string'||!/^[a-z_]\w{0,63}$/i.test(n)))fail('Invalid external function references.');
      const mode=item.mode||'value',arity=item.arity||params.length;
      if(!['value','prefix','lazy','bytes'].includes(mode))fail('Invalid function calling convention.');
      if(Array.isArray(arity)?arity.length!==2||!arity.every(Number.isSafeInteger)||arity[0]<0||arity[0]>arity[1]||arity[1]>32:arity!==params.length)
        fail('Invalid function signature.');
      if(mode==='prefix'&&arity!==1)fail('A prefix function takes exactly one source field.');
      const entry={name,key,scope:null,source,args:[...params],external:true,mode,arity,shape:item.shape,refs:new Set(),
        calls:new Set(calls.map(n=>n.toUpperCase()))};
      custom.set(key,entry);all.push(entry);
    }
    functions.forEach(source=>define(source,null));
    for(const item of formulas){
      if(!item||!item.scope)fail('Choose a field level.');
      define(item.source,item.scope);
    }
    // Link all definitions before executing any row. This includes references
    // in inactive IF branches and prevents circular or order-dependent plans.
    function link(entry){
      if(entry.fingerprint)return entry.fingerprint;
      if(entry.visiting)fail('Circular dependency at '+entry.name+'.');
      entry.visiting=true;
      const deps=new Set();
      function includeHistory(from){
        if(from!=null)entry.historyFrom=Math.min(entry.historyFrom??from,from);
      }
      function dependsOn(field){
        const hash=link(field);
        includeHistory(field.historyFrom);
        for(const ref of field.fixedReferences||[])(entry.fixedReferences??=new Set()).add(ref);
        return hash;
      }
      function visit(node,depth,group=false){
        if(depth>MAX_DEPTH)fail('Expression is nested too deeply.');
        const [kind,name]=node;
        if(kind==='ref'){
          entry.refs.add(name);
          if(entry.scope===null){
            if(!entry.args.includes(name))fail('Unknown parameter '+name+' in '+entry.name+'.');
          }else{
            if(name.startsWith('transactions.')){
              if(!group)fail('Use a transaction column inside a block aggregate, such as SUM([transactions.Output sats]).');
              const key=name.slice('transactions.'.length),field=byScope.get('transactions')?.get(key);
              if(!field&&!summable.transactions.includes(key))fail('Unknown numeric transaction field '+key+'.');
              (entry.children??=new Map()).set(name,Object.freeze({ref:name,scope:'transactions',key,field:field?.name}));
              deps.add(digest(['transaction-group-v1',name,field?dependsOn(field):null]));
            }else{
              if(name.startsWith('block.'))(entry.fixedReferences??=new Set()).add(name);
              const field=byScope.get(entry.scope).get(name);
              if(field)deps.add(dependsOn(field));
            }
          }
        }else if(kind==='call'){
          entry.calls.add(name);
          const target=custom.get(name);
          if(!target&&!available.has(name))fail('Unknown function '+name+'.');
          const arity=target?(target.arity??target.args.length):library.get(name).arity;
          const [lo,hi]=Array.isArray(arity)?arity:[arity,arity];
          const fn=target||library.get(name);
          // For a block prefix the optional second term is a constant
          // starting height. It selects rows. JavaScript still sees one value.
          const anchored=entry.scope==='blocks'&&fn.mode==='prefix'&&node.length===4;
          if(!anchored&&(node.length-2<lo||node.length-2>hi))fail(name+' expects '+(lo===hi?lo:lo+'–'+hi)+' argument'+(hi===1?'':'s')+'.');
          if(fn.mode==='prefix'){
            const key=node[2][1],options=summable[entry.scope];
            if(entry.scope==='blocks'){
              if(node[2][0]!=='ref'||!byScope.get('blocks').has(key)&&!blockNumbers.includes(key))
                fail(name+' needs a numeric block field. Index its history from Genesis.');
              if(anchored&&(node[3][0]!=='int'||BigInt(node[3][1])>2147483647n))
                fail('Choose a constant starting block from 0 to 2,147,483,647.');
              const from=anchored?Number(node[3][1]):0;
              includeHistory(from);
              blockSteps.set(name+'/'+key+'/'+from,{name,key,fn,from});
              deps.add(digest(['block-prefix-v1',key,from]));
            }else{
              if(!options)fail('Use '+name+' in a transaction, input, output, witness item or script field.');
              if(node[2][0]!=='ref'||!options.includes(key)||byScope.get(entry.scope).has(key))
                fail(name+' takes one numeric source field at this level, such as length.');
            }
            (entry.priorFields??=new Set()).add(key);
          }
          if(target)deps.add(dependsOn(target));
          else if(!legacy)deps.add(builtinFingerprint(name));
          if(node[2]?.[0]==='ref'&&node[2][1].startsWith('transactions.')){
            if(entry.scope!=='blocks'||node.length!==3||fn.mode!=='value'||lo!==1||hi!==32)
              fail('Pass one transaction column to a numeric aggregate on Blocks, such as SUM([transactions.Output sats]).');
            visit(node[2],depth+1,true);
            return;
          }
        }
        for(let i=2;i<node.length;i++)visit(node[i],depth+1);
      }
      if(entry.external){
        const calls=[...entry.calls].sort().map(name=>{
          const target=custom.get(name);
          if(!target&&available.has(name))return [name,builtinFingerprint(name)];
          if(!target?.external)fail('Unknown external function '+name+' in '+entry.name+'.');
          return [name,link(target)];
        });
        entry.fingerprint=digest(['external-js-v1',entry.name,entry.args,entry.source,calls]);
      }else{
        visit(entry.tree,0);
        entry.fingerprint=digest([entry.scope,entry.key,entry.args,entry.tree,[...deps].sort()]);
      }
      // Compare calculation definitions independently of editing, signatures,
      // approval and replay. Bind names before hashing. Argument order matters.
      if(!identityOnly){
        const callID=name=>custom.get(name)?.calculationId??builtinFingerprint(name);
        function shape([kind,id,...args]){
          if(kind==='ref'){
            if(entry.scope===null)return ['argument',entry.args.indexOf(id)];
            const child=id.startsWith('transactions.');
            const def=byScope.get(child?'transactions':entry.scope)?.get(child?id.slice(13):id);
            if(def)return [child?'children':'column',def.calculationId];
            return ['source',id];
          }
          if(kind==='call')return ['call',callID(id),args.map(shape)];
          return [kind,id,...args.map(shape)];
        }
        const normalized=entry.external?
          ['quickjs-wasm-0.32.0/table-js-1',entry.shape||entry.fingerprint,[...entry.calls].map(callID)]:
          ['table-expression-v1',entry.scope,entry.args.length,shape(entry.tree)];
        entry.calculationId=digest(['gateway.calculation/1',normalized]);
      }
      entry.visiting=false;
      return entry.fingerprint;
    }
    for(const entry of all)link(entry);
    const fingerprint=digest(all.map(e=>e.fingerprint).sort());
    if(identityOnly)return Object.freeze({fingerprint,functions:Object.freeze([...custom.values()].map(e=>
      Object.freeze({name:e.name,sourceHash:SHA256_TEXT(e.source),fingerprint:e.fingerprint})))});
    const describe=e=>Object.freeze({external:!!e.external,name:e.name,source:e.source,scope:e.scope,fingerprint:e.fingerprint,
      calculationId:e.calculationId,sourceHash:SHA256_TEXT(e.source),mode:e.mode||'value',
      priorFields:Object.freeze([...(e.priorFields||[])]),
      children:Object.freeze([...(e.children?.values()||[])]),historyFrom:e.historyFrom??null,
      fixedReferences:Object.freeze([...(e.fixedReferences||[])]),
      references:Object.freeze([...e.refs]),calls:Object.freeze([...e.calls]),parameters:Object.freeze([...e.args])});
    const fields=Object.freeze(all.filter(e=>e.scope!==null).map(describe));
    const fnList=Object.freeze([...custom.values()].map(describe));

    function evaluate(scope,row,context={}){
      const defs=byScope.get(scope);
      if(!defs)return {};
      const cache=new Map(),keys=new Map();
      const {history,position}=context;
      const linked=history?.through===position-1&&history?.fingerprint===fingerprint&&
        history.hash===context.previousHash&&typeof history.hash==='string';
      const hasHistory=from=>scope==='blocks'&&Number.isSafeInteger(position)&&
        (position===from||position>from&&linked&&history.from<=from);
      for(const key of Object.keys(row)){
        const id=canonical(key);
        if(keys.has(id)||defs.has(id))fail('Ambiguous field '+key+'.');
        keys.set(id,key);
      }
      let remaining=16384,characters=4*1024*1024,rawCharacters=4*MAX_RAW_HEX;
      function checked(x){
        if(x instanceof HexView)return x;
        const value=scalar(x);
        if(typeof value==='string'&&(characters-=value.length)<0)fail('Text processing limit exceeded.');
        return value;
      }
      function read(name,depth){
        if(cache.has(name))return cache.get(name);
        let value;
        if(defs.has(name)){
          const def=defs.get(name);
          // A fallback such as COALESCE must not manufacture a starting
          // total when the history needed by a referenced field is absent.
          if(context.saved&&Object.hasOwn(context.saved,def.fingerprint)){
            if(def.historyFrom!=null||context.only===def.fingerprint)fail('Invalid saved field dependency.');
            value=context.saved[def.fingerprint];
          }else if(def.historyFrom!=null&&!hasHistory(def.historyFrom))value=null;
          else value=run(def.tree,null,depth+1);
        }
        else if(keys.has(name))value=row[keys.get(name)]??null;
        else if(typeof context.resolve==='function')value=context.resolve(name,row,scope);
        if(value===undefined)fail('Unknown field '+name+' in '+scope+'.');
        if(!defs.has(name)&&typeof value==='string'&&value.length>MAX_TEXT&&nativeHex.test(name)){
          if(value.length>MAX_RAW_HEX||(rawCharacters-=value.length)<0)fail('Raw byte field limit exceeded.');
          value=new HexView(value);
        }else value=checked(value);
        cache.set(name,value);
        return value;
      }
      // One exact scalar per prefix, independent of chain length. The host
      // owns this cursor and checks source order and block hashes. Reusing it
      // for another recipe, skipping a height or crossing a fork fails closed.
      const before=new Map();
      function blockPrefix(name,field,from,invoke){
        const key=name+'/'+field+'/'+from;
        if(!hasHistory(from))return null;
        if(!before.has(key)){
          if(position!==from&&!Object.hasOwn(history.values,key))fail('Missing running field history.');
          before.set(key,checked(position===from?
            invoke([null],{position:0n,previous:null}):history.values[key]));
        }
        return before.get(key);
      }
      function run(node,params,depth){
        if(--remaining<0||depth>128)fail('Formula evaluation limit exceeded.');
        const [kind,name]=node;
        const arg=n=>run(node[n+2],params,depth+1);
        switch(kind){
        case 'text':case 'bool':case 'null':return name;
        case 'int':return scalar(BigInt(name));
        case 'ref':return params?params.get(name):read(name,depth);
        case 'unary':{
          const v=arg(0);
          return v===null?null:name==='-'?-int(v):int(v);
        }
        case 'binary':return checked(binary(name,normal(arg(0)),normal(arg(1))));
        case 'call':{
          const item=custom.get(name)||library.get(name);
          if(item.tree)return run(item.tree,new Map(item.args.map((p,i)=>[p,arg(i)])),depth+1);
          if(item.external&&typeof context.call!=='function')fail('No JavaScript runtime for '+item.name+'.');
          const invoke=(args,frame)=>item.external?context.call(item.name,args,frame):item.fn.apply(frame,args);
          if(item.mode==='prefix'){
            if(scope==='blocks')return blockPrefix(name,node[2][1],Number(node[3]?.[1]??0),invoke);
            return checked(prior(item,node[2][1],context,invoke));
          }
          const frame={get position(){return positionValue(context.position);},previous:null};
          if(node[2]?.[0]==='ref'&&node[2][1].startsWith('transactions.'))
            return reduceGroup(context.resolve?.(node[2][1]),invoke,frame,checked);
          if(item.mode==='lazy'){
            const lazy=[];
            for(let i=0;i<node.length-2;i++)lazy.push(()=>normal(arg(i)));
            return checked(invoke(lazy,frame));
          }
          const args=[];
          for(let i=0;i<node.length-2;i++)args.push(arg(i));
          if(item.mode==='bytes'){
            const big=args.find(v=>v instanceof HexView);
            const key=big&&args.length===1?name:null;
            if(key&&big.cache.has(key))return big.cache.get(key);
            const value=invoke(args.map(v=>v instanceof HexView?v.text:v),frame);
            let result;
            if(typeof value==='string'&&value.length>MAX_TEXT){
              if(!big||value.length>big.text.length||value.length>MAX_RAW_HEX)fail('Raw byte field limit exceeded.');
              result=new HexView(value);
            }else result=checked(value);
            if(key)big.cache.set(key,result);
            return result;
          }
          return checked(invoke(args.map(normal),frame));
        }
        }
        fail('Invalid expression.');
      }
      const out={};
      for(const [name,entry] of defs){
        if(context.saved&&context.only!==entry.fingerprint)continue;
        try{
          const value=read(name,0);
          out[entry.name]=value instanceof HexView?value.text:value;
        }
        catch(err){
          const message=entry.name+' · '+err.message;
          if(!context.cellErrors)throw Error(message);
          out[entry.name]={error:message.slice(0,400)};
        }
      }
      // Advance even a prefix inside an untaken IF branch. Publish the new
      // cursor only after all steps have succeeded, including custom JS.
      if(scope==='blocks'&&history&&blockSteps.size){
        const values=Object.create(null);
        for(const [id,{name,key,fn,from}] of blockSteps){
          if(position<from)continue;
          if(!hasHistory(from))fail('Missing or disconnected field history from '+originText(from)+'.');
          const invoke=(args,frame)=>fn.external?context.call(fn.name,args,frame):fn.fn.apply(frame,args);
          const previous=blockPrefix(name,key,from,invoke);
          const raw=read(key,0);
          values[id]=scalar(invoke([raw===null?null:int(raw)],{position:BigInt(position-from)+1n,previous}));
        }
        Object.assign(history,{from:linked?history.from:position,through:position,hash:context.blockHash,fingerprint,values});
      }
      return out;
    }
    // Restart cursors must have exactly the prefixes that this plan has
    // advanced at the saved height, even in an untaken conditional branch.
    const historyKeys=through=>[...blockSteps].filter(([,step])=>step.from<=through).map(([key])=>key).sort();
    const calculationId=digest(['gateway.workbook/1',fields.map(f=>f.calculationId).sort()]);
    return Object.freeze({fields,functions:fnList,fingerprint,calculationId,evaluate,historyKeys});
  }
  // Recipe property order is cosmetic. Use identical bytes for restart-point
  // discovery in the page and integrity checks in its worker.
  const ruleText=value=>JSON.stringify(value,(_name,v)=>{
    if(!v||typeof v!=='object'||Array.isArray(v))return v;
    return Object.fromEntries(Object.keys(v).sort().map(k=>[k,v[k]]));
  });
  // Page and worker must agree on the budget before any range is read.
  const resultLimits=Object.freeze({rows:180000,bytes:48*1024*1024});
  function rangeIssue(mode,fields,from,to){
    const start=mode==='fields'?historyFrom(fields):null;
    if(start!=null&&from>start&&to>=start)
      return 'This field needs continuous history from '+originText(start)+'. Start at block '+start+'.';
    if(to-from+1<=resultLimits.rows)return '';
    const limit=resultLimits.rows.toLocaleString('en-US');
    if(mode==='state')return 'Full history needs at least one record per block. The preview holds '+limit+' records. Choose an earlier end block.';
    if(mode==='fields'&&fields?.some(f=>f.scope==='blocks'))return 'Each block creates a row. The preview holds '+limit+' rows. Narrow the block range.';
    return '';
  }
  // Large raw byte inputs need more time for a sandboxed byte loop. Keep the
  // ordinary four-second batch limit for small values and a hard upper bound.
  function batchMilliseconds(rows=[]){
    let chars=0;
    for(const {data,refs} of rows)for(const source of [data,refs]){
      if(!source)continue;
      for(const [key,v] of Object.entries(source)){
        if(typeof v==='string'&&v.length>MAX_TEXT&&nativeHex.test(key))chars+=v.length;
      }
    }
    return 4000+Math.min(22000,Math.ceil(chars/300));
  }
  // Web Crypto is unavailable on HTTP names such as home.gateway. Use
  // the existing byte-exact formula implementation without changing any
  // definition fingerprints. A rejected digest must still fail verification.
  async function sha256Bytes(input){
    const bytes=ArrayBuffer.isView(input)?new Uint8Array(input.buffer,input.byteOffset,input.byteLength):new Uint8Array(input);
    const hex=bytes=>Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
    const subtle=host.crypto?.subtle;
    if(subtle?.digest)return hex(new Uint8Array(await subtle.digest('SHA-256',bytes)));
    const chunks=[];
    for(let i=0;i<bytes.length;i+=16384)chunks.push(hex(bytes.subarray(i,i+16384)));
    return SHA256(chunks.join(''));
  }
  const packageDigest=payload=>SHA256_TEXT(ruleText(payload));

  // Rules also control record order, selection and state transitions. Bind
  // those bytes, the compiled formulas, and operations the runner calls
  // outside the formulas. An unrelated built-in never enters this digest.
  function recipeRevision(recipe,plan,intrinsicNames=[]){
    if(plan!==null&&(typeof plan?.evaluate!=='function'||!/^[0-9a-f]{64}$/.test(plan.fingerprint)))
      fail('Expected a compiled formula plan.');
    const calls=[...new Set(intrinsicNames)].sort().map(name=>{
      if(!library.has(name))fail('Unknown recipe function '+name+'.');
      return [name,builtinFingerprint(name)];
    });
    return packageDigest(['table-recipe-dependencies-v1',recipe,plan?.fingerprint??null,calls]);
  }
  function statePlan(recipe){
    if(!Array.isArray(recipe?.formulas))fail('Expected state field formulas');
    const engine=compile({columns:{},formulas:recipe.formulas,functions:recipe.functions});
    const required=['HASH256']; // Verify block headers and transaction Merkle roots.
    if(recipe.allocation?.movements)required.push('SHA256_TEXT'); // Movement cursors.
    if(Array.isArray(recipe.classify)&&recipe.classify.some(t=>t?.encoding==='base58check'))
      required.push('LEFT'); // First four bytes of the double hash.
    return {engine,revision:recipeRevision(recipe,engine,required)};
  }
  function stateRevision(recipe){
    const text=JSON.stringify(recipe);
    if(!text||text.length>120000)fail('Expected a state recipe up to 120,000 characters');
    return statePlan(JSON.parse(text)).revision;
  }
  // Count runs once per parent. Only evaluate fields after expansion.
  function childPlan(recipe,columns,external=[]){
    const {name,parent:scope,count,fields,functions=[]}=recipe||{};
    if(typeof name!=='string'||!name.trim()||name.length>80||!scopes.has(scope)||!Array.isArray(columns?.[scope])||
       typeof count!=='string'||!count.trim()||!Array.isArray(fields)||!fields.length||
       fields.some(f=>typeof f!=='string')||!Array.isArray(functions)||functions.length!==external.length||
       functions.some((src,i)=>typeof src!=='string'||src!==external[i].source))
      fail('Choose a child table name, parent, count, fields and validated functions.');
    const child={name:name.trim(),parent:scope,count,fields:[...fields],functions:[...functions]};
    const coordinates=['height','block_hash'];
    if(scope!=='blocks')coordinates.push('tx_index','txid');
    if(scope==='witnesses'||scope==='script')coordinates.push('input_index');
    if(scope==='script')coordinates.push('output_index','item_index');
    const base=[...new Set([...columns[scope],...coordinates])].filter(k=>!['occurrence','transaction_ordinal'].includes(k));
    const augmented={...columns,[scope]:[...base,'occurrence','transaction_ordinal']};
    const config={functions:[],external,formulas:fields.map(source=>({scope,source})),child};
    const counter={functions:[],external,formulas:[{scope,source:'Child count = '+count}]};
    const counts=compile({...counter,columns}),full=compile({...config,columns:augmented});
    const valid=new Set(base);
    if(scope!=='blocks')for(const key of columns.blocks||[])valid.add('parent_block.'+key);
    if(!['blocks','transactions'].includes(scope))for(const key of columns.transactions||[])valid.add('parent_tx.'+key);
    function check(field){
      if(field.historyFrom!=null||field.children.length)fail('Use row expressions in child tables.');
      for(const key of field.references)if(!valid.has(key))fail('Unknown field '+key+' in '+field.name+'.');
    }
    check(counts.fields[0]);
    valid.add('occurrence');valid.add('transaction_ordinal');
    for(const field of full.fields){
      const key=canonical(field.name);
      if(['height','block_hash','tx_index','txid','input_index','output_index','item_index','token_index'].includes(key))
        fail('Rename conflicting child field '+field.name+'.');
      valid.add(key);
    }
    full.fields.forEach(check);
    // Keep the full recipe identity. Only evaluate the dependency closure of
    // the requested fields, and store only its public output columns.
    let values=full,selected=full.fields;
    if(recipe.project!==undefined){
      const {project}=recipe;
      if(!Array.isArray(project)||!project.length||project.length>fields.length||
         new Set(project).size!==project.length)fail('Choose distinct child fields for the projection.');
      selected=project.map(name=>full.fields.find(f=>f.name===name));
      if(selected.some(f=>!f))fail('Unknown child projection field.');
      child.project=[...project];
      const byName=new Map(full.fields.map(f=>[canonical(f.name),f]));
      const needed=new Set(selected);
      for(const f of needed)for(const ref of f.references)if(byName.has(ref))needed.add(byName.get(ref));
      config.formulas=config.formulas.filter((_,i)=>needed.has(full.fields[i]));
      values=compile({...config,columns:augmented});
    }
    const combined=selected.map((field,i)=>({...field,
      calculationId:digest(['gateway.child-field/1',child.parent,counts.calculationId,field.calculationId]),
      references:i?field.references:[...new Set([
        ...values.fields.flatMap(f=>f.references),...counts.fields[0].references])]}));
    const fingerprint=digest(['table-child-v1',child,counts.fingerprint,full.fingerprint]);
    const data={format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',expressions:'table-expression-v1',
      recipe:{name:child.name,functions:child.functions,formulas:config.formulas,child},fingerprint,
      dependencies:values.functions.map(({name,sourceHash,fingerprint})=>({name,sourceHash,fingerprint}))};
    const book={fields:combined,config,columns:augmented,data};
    return {book,fields:combined,fingerprint,counts,values,counter};
  }
  const childBook=(recipe,columns,external)=>childPlan(recipe,columns,external).book;
  return Object.freeze({compile,childBook,childPlan,legacyIdentity,bundledIdentity,formerlyBundled,builtins,summable,blockNumbers,access,historyFrom,originText,transactionValues,inspectBuiltin,requestPositions,batchMilliseconds,
    ruleText,sha256Bytes,packageDigest,recipeRevision,statePlan,stateRevision,resultLimits,rangeIssue,scalar});
})();
})(typeof window==='undefined'?globalThis:window);
