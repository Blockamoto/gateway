'use strict';
// Table expressions are data. The interpreter only sees scalar fields, named
// parameters and the resolver supplied by the sheet. There is no JS execution.
(function(host){
host.GatewayExpressions=(()=>{
  const scopes=new Set(['blocks','transactions','inputs','outputs','witnesses','script']);
  const nativeHex=/(?:^|\.)(?:raw_hex|stripped_hex|header_hex|script_sig|script_pubkey|token_bytes|data)$/;
  const MAX_RAW_HEX=8000000, MAX_TEXT=131072, MAX_INT=1n<<4096n, MAX_DEPTH=40;
  const fail=message=>{throw new Error(message)};
  const canonical=s=>s.trim().toLowerCase();
  const reserved=name=>['true','false','null','__proto__','prototype','constructor'].includes(canonical(name));
  // These fields have exact prefix sums in the source page. An arbitrary
  // expression would need access to all siblings, including unloaded rows.
  const summable=Object.freeze({
    transactions:'tx_index version offset length input_count output_count locktime stripped_size weight marker flag'.split(' '),
    inputs:'input_index offset length prev_vout sequence script_offset script_length item_count'.split(' '),
    outputs:'output_index offset length value_sats script_offset script_length'.split(' '),
    witnesses:'item_index item_count offset length data_offset data_length'.split(' '),
    script:'token_index opcode offset length data_offset data_length'.split(' ')
  });
  const precedence={'=':1,'==':1,'!=':1,'<>':1,'>':1,'<':1,'>=':1,'<=':1,'&':2,'+':3,'-':3,'*':4,'/':4,'%':4,'^':5};
  const utf8=new TextEncoder();

  // FIPS 180-4 SHA-256. Web Crypto is asynchronous, while the sheet needs
  // synchronous primitive results for visible rows and definition identities.
  const K=[
    0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
    0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
    0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
    0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
    0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
    0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
    0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
    0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2
  ];
  const rotate=(x,n)=>(x>>>n)|(x<<(32-n));
  function sha256(bytes){
    const data=new Uint8Array((bytes.length+72)&~63),view=new DataView(data.buffer);
    if(bytes instanceof HexView){
      // Decode directly into the padded buffer. No per-byte substring or
      // parseInt, and no second full-size copy of the decoded block.
      for(let i=0;i<bytes.length;i++)data[i]=bytes.at(i);
    }else data.set(bytes);
    data[bytes.length]=128;view.setUint32(data.length-4,bytes.length*8);
    const h=new Uint32Array([0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19]);
    const w=new Uint32Array(64);
    for(let base=0;base<data.length;base+=64){
      for(let i=0;i<16;i++)w[i]=view.getUint32(base+4*i);
      for(let i=16;i<64;i++){
        const x=w[i-15],y=w[i-2];
        w[i]=w[i-16]+(rotate(x,7)^rotate(x,18)^(x>>>3))+w[i-7]+(rotate(y,17)^rotate(y,19)^(y>>>10));
      }
      let a=h[0],b=h[1],c=h[2],d=h[3],e=h[4],f=h[5],g=h[6],z=h[7];
      for(let i=0;i<64;i++){
        const t=z+(rotate(e,6)^rotate(e,11)^rotate(e,25))+((e&f)^(~e&g))+K[i]+w[i];
        const s=(rotate(a,2)^rotate(a,13)^rotate(a,22))+((a&b)^(a&c)^(b&c));
        z=g;g=f;f=e;e=d+t|0;d=c;c=b;b=a;a=t+s|0;
      }
      h[0]+=a;h[1]+=b;h[2]+=c;h[3]+=d;h[4]+=e;h[5]+=f;h[6]+=g;h[7]+=z;
    }
    for(let i=0;i<8;i++)view.setUint32(i*4,h[i]);
    return data.slice(0,32);
  }
  const hex=bytes=>Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
  const digest=parts=>hex(sha256(utf8.encode(JSON.stringify(['table-expression-v1',...parts]))));
  const alphabet='0123456789abcdef',nibbles=new Uint8Array(128);
  for(let i=0;i<16;i++){
    nibbles[alphabet.charCodeAt(i)]=i;
    nibbles[alphabet.toUpperCase().charCodeAt(i)]=i;
  }
  // Oversized native inputs are bounded, read-only byte views, never user
  // strings. Reversal only changes the index mapping. Each orientation is
  // validated and hashed at most once per source in a row.
  class HexView{
    constructor(text,opposite=null){
      if(!opposite){
        if(typeof text!=='string'||text.length%2||/[^a-f0-9]/i.test(text))fail('Expected whole bytes in hexadecimal.');
      }
      this.text=text;this.length=text.length/2;
      this.opposite=opposite;this.reversed=!!opposite;
    }
    at(i){
      const p=2*(this.reversed?this.length-1-i:i);
      return (nibbles[this.text.charCodeAt(p)]<<4)|nibbles[this.text.charCodeAt(p+1)];
    }
    reverse(){return this.opposite??=new HexView(this.text,this)}
    hash(){return this.digest??=sha256(this)}
    hashHex(double){
      if(double)return this.doubleHex??=hex(sha256(this.hash()));
      return this.singleHex??=hex(this.hash());
    }
    toHex(){
      if(this.rendered!==undefined)return this.rendered;
      if(!this.reversed)return this.text;
      const ascii=new Uint8Array(this.text.length);
      for(let i=0;i<this.length;i++){
        const byte=this.at(i);
        ascii[2*i]=alphabet.charCodeAt(byte>>4);ascii[2*i+1]=alphabet.charCodeAt(byte&15);
      }
      return this.rendered=new TextDecoder().decode(ascii);
    }
  }
  function byteView(value) {
    return value instanceof HexView ? value : new HexView(value);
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
  function truth(value){
    if(typeof value==='boolean')return value;
    if(typeof value==='bigint')return value!==0n;
    fail('Expected a Boolean condition.');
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
  // The inspector and the evaluator share these exact function objects.
  // Lazy functions read arguments on demand. Context functions receive
  // trusted row coordinates or prefix data, never an arbitrary JS callback.
  function IF(read) {
    const condition = read(0);
    if (condition === null) return null;
    return truth(condition) ? read(1) : read(2);
  }
  function AND(...values) {
    return values.every(truth);
  }
  function OR(...values) {
    return values.some(truth);
  }
  function NOT(value) {
    return !truth(value);
  }
  function IS_UNKNOWN(read) {
    return read(0) === null;
  }
  function COALESCE(read, count) {
    for (let i = 0; i < count; i++) {
      const value = read(i);
      if (value !== null) return value;
    }
    return null;
  }
  function SUM(...values) {
    return values.reduce((total, value) => total + int(value), 0n);
  }
  function MIN(...values) {
    return values.map(int).reduce((a, b) => a < b ? a : b);
  }
  function MAX(...values) {
    return values.map(int).reduce((a, b) => a > b ? a : b);
  }
  function ABS(value) {
    const n = int(value);
    return n < 0n ? -n : n;
  }
  function MOD(value, divisor) {
    const n = int(value), d = int(divisor);
    if (d === 0n) fail('Division by zero.');
    return n % d;
  }
  function QUOTIENT(value, divisor) {
    const d = int(divisor);
    if (d === 0n) fail('Division by zero.');
    return int(value) / d;
  }
  function FORMAT_DECIMAL(value, places) {
    const n = int(value);
    const scale = bounded(places, 256);
    const sign = n < 0n ? '-' : '';
    const digits = String(n < 0n ? -n : n).padStart(scale + 1, '0');
    if (scale === 0) return sign + digits;
    return sign + digits.slice(0, -scale) + '.' + digits.slice(-scale);
  }
  function LEN(text) {
    return BigInt([...String(text)].length);
  }
  function LEFT(text, count = 1n) {
    return [...String(text)].slice(0, bounded(count, MAX_TEXT)).join('');
  }
  function RIGHT(text, count = 1n) {
    const n = bounded(count, MAX_TEXT);
    return n ? [...String(text)].slice(-n).join('') : '';
  }
  function LOWER(text) {
    return String(text).toLowerCase();
  }
  function UPPER(text) {
    return String(text).toUpperCase();
  }
  function CONCAT(...values) {
    return values.join('');
  }
  function VALUE(text) {
    return int(text);
  }
  function POSITION(position) {
    if (position == null) return null;
    if (!Number.isSafeInteger(position) || position < 0) {
      fail('Invalid source position.');
    }
    return BigInt(position);
  }
  function SUM_BEFORE(field, totals) {
    if (!totals || !Object.hasOwn(totals, field)) return null;
    if (totals[field] == null) return null;
    return int(scalar(totals[field]));
  }
  function COMPACT_SIZE_LEN(value) {
    const n = int(value);
    if (n < 0n || n > 0xffffffffffffffffn) {
      fail('CompactSize needs an unsigned 64-bit integer.');
    }
    if (n < 253n) return 1n;
    if (n <= 65535n) return 3n;
    if (n <= 4294967295n) return 5n;
    return 9n;
  }
  function SHA256(bytes) {
    return byteView(bytes).hashHex(false);
  }
  function SHA256_TEXT(text) {
    return hex(sha256(utf8.encode(String(text))));
  }
  function HASH256(bytes) {
    return byteView(bytes).hashHex(true);
  }
  function REVERSE_BYTES(bytes) {
    const reversed = byteView(bytes).reverse();
    return bytes instanceof HexView ? reversed : reversed.toHex();
  }
  function BYTE_LEN(bytes) {
    return BigInt(byteView(bytes).length);
  }
  function BYTE_AT(bytes, index) {
    const view = byteView(bytes);
    const i = int(index);
    if (i < 0n || i >= BigInt(view.length)) {
      fail('Byte index outside this field. Indexing starts at zero.');
    }
    return BigInt(view.at(Number(i)));
  }
  function BIT_RSHIFT(value, count) {
    return int(value) >> BigInt(bounded(count, 4096));
  }

  const library=new Map();
  function register(fn,arity,params,description,helpers=[],mode='value'){
    library.set(fn.name,{fn,arity,signature:fn.name+'('+params+')',description,helpers,mode});
  }
  const integers=[int,scalar,fail],limits=[bounded,...integers];
  const hashes=[sha256,rotate,hex],views=[byteView,HexView,...hashes,fail];
  register(IF,3,'condition, yes, no','Reads the condition and evaluates only the selected branch. The interpreter supplies read(index).',[truth,fail],'lazy');
  register(AND,[1,32],'value, …','Returns true when all the values are true.',[truth,fail]);
  register(OR,[1,32],'value, …','Returns true when any value is true.',[truth,fail]);
  register(NOT,1,'value','Reverses a Boolean condition.',[truth,fail]);
  register(IS_UNKNOWN,1,'value','Tests for a missing value. The interpreter supplies read(index).',[],'lazy');
  register(COALESCE,[1,32],'value, …','Returns the first known value. The interpreter supplies read(index) and the argument count.',[],'lazy');
  register(SUM,[1,32],'value, …','Adds the supplied integers.',integers);
  register(MIN,[1,32],'value, …','Finds the smallest integer.',integers);
  register(MAX,[1,32],'value, …','Finds the largest integer.',integers);
  register(ABS,1,'value','Returns the magnitude of an integer.',integers);
  register(MOD,2,'value, divisor','Returns the remainder after integer division.',integers);
  register(QUOTIENT,2,'value, divisor','Divides integers and rounds towards zero.',integers);
  register(FORMAT_DECIMAL,2,'value, places','Returns text with a fixed decimal point. For example, FORMAT_DECIMAL(123000000, 8) returns “1.23000000”.',limits);
  register(LEN,1,'text','Counts Unicode code points in text.');
  register(LEFT,[1,2],'text, [count]','Takes characters from the start. The default count is one.',limits);
  register(RIGHT,[1,2],'text, [count]','Takes characters from the end. The default count is one.',limits);
  register(LOWER,1,'text','Converts text to lowercase.');
  register(UPPER,1,'text','Converts text to uppercase.');
  register(CONCAT,[1,32],'value, …','Joins the values as text.');
  register(VALUE,1,'text','Reads a signed whole number from text.',integers);
  register(POSITION,0,'','Table supplies the original zero-based position in the chain or parent. Sorting leaves it unchanged.',[fail],'position');
  register(SUM_BEFORE,1,'field','Reads the sum of earlier siblings. Gateway computes totals in source order and supplies them to this function.',integers,'prefix');
  register(COMPACT_SIZE_LEN,1,'value','Counts the bytes needed for a Bitcoin CompactSize integer.',integers);
  register(SHA256,1,'bytes','Hashes hexadecimal bytes once. Expand the helpers to inspect the hash implementation.',views,'bytes');
  register(SHA256_TEXT,1,'text','Hashes the UTF-8 bytes of text once.',[...hashes,HexView,fail]);
  register(HASH256,1,'bytes','Hashes hexadecimal bytes twice with SHA-256.',views,'bytes');
  register(REVERSE_BYTES,1,'bytes','Reverses byte order while keeping each byte intact.',views,'bytes');
  register(BYTE_LEN,1,'bytes','Counts the bytes in hexadecimal data.',views,'bytes');
  register(BYTE_AT,2,'bytes, index','Reads one byte at a zero-based index.',[...views,...integers],'bytes');
  register(BIT_RSHIFT,2,'value, count','Shifts the integer right by the specified number of bits.',limits);
  const builtins=Object.freeze([...library.keys()]);

  function inspectBuiltin(name){
    const item=library.get(name);
    if(!item)return null;
    // Display source only. No string is evaluated or passed to the worker.
    const source=fn=>Function.prototype.toString.call(fn).replace(/^  /gm,'');
    const helpers=[...new Set(item.helpers)].map(fn=>{
      const code=source(fn);
      return /^(function|class) /.test(code)?code:'const '+fn.name+' = '+code+';';
    });
    return {name,signature:item.signature,description:item.description,source:source(item.fn),helpers};
  }

  function compile({functions=[],formulas=[],external=[],columns=host.GatewayBitcoinSheet?.columns}={}){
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
      const entry={name,key,scope:null,source,args:[...params],external:true,refs:new Set(),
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
          const arity=target?target.args.length:library.get(name).arity;
          const [lo,hi]=Array.isArray(arity)?arity:[arity,arity];
          if(node.length-2<lo||node.length-2>hi)fail(name+' expects '+(lo===hi?lo:lo+'–'+hi)+' argument'+(hi===1?'':'s')+'.');
          if(name==='SUM_BEFORE'){
            const options=summable[entry.scope];
            if(!options)fail('Use SUM_BEFORE in a transaction, input, output, witness item or script field.');
            if(node[2][0]!=='ref'||!options.includes(node[2][1])||byScope.get(entry.scope).has(node[2][1]))
              fail('SUM_BEFORE takes one numeric source field at this level, such as length.');
          }
          if(target)deps.add(link(target));
        }
        for(let i=2;i<node.length;i++)visit(node[i],depth+1);
      }
      if(entry.external){
        const calls=[...entry.calls].sort().map(name=>{
          const target=custom.get(name);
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
    const describe=e=>Object.freeze({external:!!e.external,name:e.name,source:e.source,scope:e.scope,fingerprint:e.fingerprint,
      sourceHash:hex(sha256(utf8.encode(e.source))),
      references:Object.freeze([...e.refs]),calls:Object.freeze([...e.calls]),parameters:Object.freeze([...e.args])});
    const fields=Object.freeze(all.filter(e=>e.scope!==null).map(describe));
    const fnList=Object.freeze([...custom.values()].map(describe));
    const fingerprint=digest(all.map(e=>e.fingerprint).sort());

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
          const item=library.get(name);
          if(item?.mode==='position')return item.fn(context.position);
          if(item?.mode==='prefix')return item.fn(node[2][1],context.sumBefore);
          if(item?.mode==='lazy')return item.fn(arg,node.length-2);
          const args=[];
          for(let i=0;i<node.length-2;i++)args.push(arg(i));
          const fn=custom.get(name);
          if(fn?.external){
            if(typeof context.call!=='function')fail('No JavaScript runtime for '+fn.name+'.');
            return checked(context.call(fn.name,args.map(normal)));
          }
          if(fn)return run(fn.tree,new Map(fn.args.map((p,i)=>[p,args[i]])),depth+1);
          if(args.includes(null))return null;
          if(item.mode==='bytes')return checked(item.fn(args[0],normal(args[1])));
          for(const value of args)normal(value);
          return checked(item.fn(...args));
        }
        }
        fail('Invalid expression.');
      }
      const out={};
      for(const [name,entry] of defs){
        try{
          const value=read(name,0);
          out[entry.name]=value instanceof HexView?value.toHex():value;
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
  return Object.freeze({compile,builtins,summable,inspectBuiltin,ruleText,resultLimits,rangeIssue});
})();
})(typeof window==='undefined'?globalThis:window);
