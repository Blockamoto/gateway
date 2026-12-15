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
  const builtins=Object.freeze([...library.keys()]);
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

  // Only compile can produce an evaluator. Old exports omitted built-in
  // dependencies from expressions. Their identity can check the supplied
  // definitions at import, but cannot authorize a run or reuse saved results.
  const compile=config=>build(config,false);
  const legacyIdentity=config=>build(config,true);
  function build({functions=[],formulas=[],external=[],columns=host.GatewayBitcoinSheet?.columns}={},legacy){
    if(!Array.isArray(functions)||!Array.isArray(formulas)||!Array.isArray(external)||functions.length+formulas.length+external.length>128)fail('Use up to 128 fields and functions.');
    const custom=new Map(),byScope=new Map(),all=[];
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
      if(fn&&builtins.includes(key))fail(name+' is already a built-in function.');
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
      if(builtins.includes(key)||custom.has(key))fail('Duplicate function '+name+'.');
      if(!Array.isArray(params)||params.length>32||params.some(p=>typeof p!=='string'||!/^[a-z_$][\w$]*$/i.test(p))||new Set(params).size!==params.length)fail('Use distinct external parameter names.');
      if(typeof source!=='string'||!source.trim()||source.length>16384)fail('Provide JavaScript source up to 16,384 characters.');
      if(!Array.isArray(calls)||calls.length>128||calls.some(n=>typeof n!=='string'||!/^[a-z_]\w{0,63}$/i.test(n)))fail('Invalid external function references.');
      const mode=item.mode||'value',arity=item.arity||params.length;
      if(!['value','prefix','lazy','bytes'].includes(mode))fail('Invalid function calling convention.');
      if(Array.isArray(arity)?arity.length!==2||!arity.every(Number.isSafeInteger)||arity[0]<0||arity[0]>arity[1]||arity[1]>32:arity!==params.length)
        fail('Invalid function signature.');
      if(mode==='prefix'&&arity!==1)fail('A prefix function takes exactly one source field.');
      const entry={name,key,scope:null,source,args:[...params],external:true,mode,arity,refs:new Set(),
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
      function visit(node,depth){
        if(depth>MAX_DEPTH)fail('Expression is nested too deeply.');
        const [kind,name]=node;
        if(kind==='ref'){
          entry.refs.add(name);
          if(entry.scope===null){
            if(!entry.args.includes(name))fail('Unknown parameter '+name+' in '+entry.name+'.');
          }else{
            const field=byScope.get(entry.scope).get(name);
            if(field)deps.add(link(field));
          }
        }else if(kind==='call'){
          entry.calls.add(name);
          const target=custom.get(name);
          if(!target&&!library.has(name))fail('Unknown function '+name+'.');
          const arity=target?(target.arity??target.args.length):library.get(name).arity;
          const [lo,hi]=Array.isArray(arity)?arity:[arity,arity];
          if(node.length-2<lo||node.length-2>hi)fail(name+' expects '+(lo===hi?lo:lo+'–'+hi)+' argument'+(hi===1?'':'s')+'.');
          if((target||library.get(name)).mode==='prefix'){
            const options=summable[entry.scope];
            if(!options)fail('Use '+name+' in a transaction, input, output, witness item or script field.');
            if(node[2][0]!=='ref'||!options.includes(node[2][1])||byScope.get(entry.scope).has(node[2][1]))
              fail(name+' takes one numeric source field at this level, such as length.');
            (entry.priorFields??=new Set()).add(node[2][1]);
          }
          if(target)deps.add(link(target));
          else if(!legacy)deps.add(builtinFingerprint(name));
        }
        for(let i=2;i<node.length;i++)visit(node[i],depth+1);
      }
      if(entry.external){
        const calls=[...entry.calls].sort().map(name=>{
          const target=custom.get(name);
          if(!target&&library.has(name))return [name,builtinFingerprint(name)];
          if(!target?.external)fail('Unknown external function '+name+' in '+entry.name+'.');
          return [name,link(target)];
        });
        entry.fingerprint=digest(['external-js-v1',entry.name,entry.args,entry.source,calls]);
      }else{
        visit(entry.tree,0);
        entry.fingerprint=digest([entry.scope,entry.key,entry.args,entry.tree,[...deps].sort()]);
      }
      entry.visiting=false;
      return entry.fingerprint;
    }
    for(const entry of all)link(entry);
    const fingerprint=digest(all.map(e=>e.fingerprint).sort());
    if(legacy)return Object.freeze({fingerprint,functions:Object.freeze([...custom.values()].map(e=>
      Object.freeze({name:e.name,sourceHash:SHA256_TEXT(e.source),fingerprint:e.fingerprint})))});
    const describe=e=>Object.freeze({external:!!e.external,name:e.name,source:e.source,scope:e.scope,fingerprint:e.fingerprint,
      sourceHash:SHA256_TEXT(e.source),mode:e.mode||'value',
      priorFields:Object.freeze([...(e.priorFields||[])]),
      references:Object.freeze([...e.refs]),calls:Object.freeze([...e.calls]),parameters:Object.freeze([...e.args])});
    const fields=Object.freeze(all.filter(e=>e.scope!==null).map(describe));
    const fnList=Object.freeze([...custom.values()].map(describe));

    function evaluate(scope,row,context={}){
      const defs=byScope.get(scope);
      if(!defs)return {};
      const cache=new Map(),keys=new Map();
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
        if(defs.has(name))value=run(defs.get(name).tree,null,depth+1);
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
          if(item.mode==='prefix')return checked(prior(item,node[2][1],context,invoke));
          const frame={get position(){return positionValue(context.position);},previous:null};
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
      return out;
    }
    return Object.freeze({fields,functions:fnList,fingerprint,evaluate});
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
  return Object.freeze({compile,legacyIdentity,builtins,summable,inspectBuiltin,requestPositions,batchMilliseconds,
    ruleText,packageDigest,recipeRevision,statePlan,stateRevision,resultLimits,rangeIssue});
})();
})(typeof window==='undefined'?globalThis:window);
