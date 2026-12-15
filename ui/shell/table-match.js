'use strict';
// Ordered, bounded matching over complete Bitcoin field rows. The workbook
// supplies the stack selector, sequence, tag names, projections and key rules.
// Host code supplies only previously verified blocks and optional proof rows.
(function(host){
  const format='gateway.table-match/1';
  const requireThat=(ok,message)=>{if(!ok)throw Error(message);};
  const hex=s=>typeof s==='string'&&!(s.length%2)&&!/[^0-9a-f]/.test(s);
  const hash=s=>hex(s)&&s.length===64;
  const index=n=>Number.isSafeInteger(n)&&n>=0&&n<=0xffffffff;
  const utf8=new TextDecoder('utf-8',{ignoreBOM:true});
  const name=s=>typeof s==='string'&&/^[a-z][a-z0-9_]{0,48}$/.test(s)&&!Object.hasOwn(Object.prototype,s);
  const clone=v=>JSON.parse(JSON.stringify(v));
  const little=s=>{
    let n=0n;
    for(let end=s.length;end;end-=2)n=(n<<8n)+BigInt(parseInt(s.slice(end-2,end),16));
    return n;
  };
  function bytes(s){
    const out=new Uint8Array(s.length/2);
    for(let i=0;i<out.length;i++)out[i]=parseInt(s.slice(2*i,2*i+2),16);
    return out;
  }
  function decode(tag,data){
    switch(tag.decode){
      case 'hex':return data;
      case 'utf8':return utf8.decode(bytes(data));
      case 'u64le':
        return /[^0]/.test(data.slice(16))?null:little(data.slice(0,16)).toString();
      case 'reference':
        if(data.length<64||data.length>72||data.length>64&&data.length<72&&data.endsWith('00'))return null;
        return data.slice(0,64).match(/../g).reverse().join('')+tag.infix+little(data.slice(64));
    }
  }

  // Stream instructions. A push is a single numbered instruction even if
  // its payload contains opcode bytes. No array proportional to script size.
  function* tokens(data){
    const size=data.length/2;
    const byte=i=>parseInt(data.slice(2*i,2*i+2),16);
    for(let pos=0,token_index=0;pos<size;token_index++){
      const start=pos,opcode=byte(pos++),is_push=opcode<=78;
      let length=0;
      if(is_push){
        if(opcode<=75)length=opcode;
        else{
          const width=1<<(opcode-76);
          if(pos+width>size){yield {token_index,start,opcode,invalid:true};return;}
          for(let n=0;n<width;n++)length+=byte(pos++)*2**(8*n);
        }
        if(length>size-pos){yield {token_index,start,opcode,invalid:true};return;}
      }
      const end=pos+length;
      yield {token_index,start,end,opcode,is_push,data:is_push?data.slice(pos*2,end*2):null};
      pos=end;
    }
  }
  function position(w){
    const {height,block_hash,tx_index,txid,input_index,item_index}=w;
    return {height,block_hash,tx_index,txid,input_index,item_index};
  }
  function sameTx(a,b){
    return a?.height===b.height&&a.block_hash===b.block_hash&&a.tx_index===b.tx_index&&a.txid===b.txid;
  }
  // Linked operation pages can act as independent, redundant evidence. Any
  // provided operation stream must cover the whole selected item in order.
  function* verifiedTokens(w,operations){
    let n=0;
    for(const token of tokens(w.data)){
      if(operations){
        const op=operations[n++];
        requireThat(op&&op.token_index===token.token_index&&op.opcode===token.opcode&&
          op.offset===w.data_offset+token.start&&op.token_bytes===w.data.slice(2*token.start,token.invalid?undefined:2*token.end)&&
          (token.invalid||op.length===token.end-token.start&&op.is_push===token.is_push&&op.data===token.data),
          'Missing or conflicting instruction at token '+token.token_index);
      }
      yield token;
    }
    if(operations)requireThat(n===operations.length,'Extra instructions beyond witness data');
  }
  function matches(t,rule){
    return rule.push!==undefined?t.data===rule.push:t.opcode===rule.opcode&&!t.is_push;
  }
  function scan(w,operations,rule,budget,diagnostics){
    const result=[],issues=[];
    let start=null,matched=0,payload=[],pushnum=false,stutter=false;
    for(const t of verifiedTokens(w,operations)){
      if(t.invalid){
        // Only publish an item's matches after validating all its pushes.
        diagnostics.push({...position(w),script_offset:-1,token_index:t.token_index,code:'malformed_script'});
        return [];
      }
      if(matched<rule.prefix.length){
        if(!matches(t,rule.prefix[matched])){
          if(!matched)continue;
          matched=0;
          stutter=matches(t,rule.prefix[0]);
          if(!stutter)continue;
        }
        if(!matched)start=t;
        matched++;
        continue;
      }
      if(!t.is_push&&t.opcode===rule.end){
        result.push({start,end:t,payload,pushnum,stutter});
        requireThat(result.length<=100000,'Too many matches');
        payload=[];matched=0;pushnum=false;
        continue;
      }
      if(!t.is_push){
        if(rule.numeric_pushes&&(t.opcode===79||t.opcode>=81&&t.opcode<=96)){
          t.data=t.opcode===79?'81':(t.opcode-80).toString(16).padStart(2,'0');
          pushnum=true;
        }else{
          issues.push({...position(w),script_offset:start.start,token_index:start.token_index,code:'non_push_envelope_opcode'});
          payload=[];matched=0;stutter=pushnum=false;
          continue;
        }
      }
      requireThat(++budget.payload<=250000,'Too many payload items');
      payload.push(t);
    }
    if(matched===rule.prefix.length)issues.push({...position(w),script_offset:start.start,token_index:start.token_index,code:'unterminated_envelope'});
    for(const issue of issues)diagnostics.push(issue);
    return result;
  }

  function unpack(recipe,projection,w,hit,occurrence,local,order,txCount){
    const {start,end,payload,pushnum,stutter}=hit;
    const tags=new Map(),positions=[];
    let has_body=false,body='',incomplete_field=false;
    for(let i=0;i<payload.length;i+=2){
      const tag=payload[i],value=payload[i+1];
      if(tag.data===recipe.match.separator){
        has_body=true;
        body=payload.slice(i+1).map(t=>t.data).join('');
        break;
      }
      if(!value){incomplete_field=true;break;}
      const list=tags.get(tag.data)||[];
      if(recipe.keep_payload)positions.push({key:tag.data,index:list.length,token_index:tag.token_index,
        script_offset:tag.start,value_token_index:value.token_index,value_offset:value.start,value:value.data});
      list.push(value.data);tags.set(tag.data,list);
    }
    const duplicate_fields=positions.length?tags.size!==positions.length:[...tags.values()].some(a=>a.length>1);
    const row={...position(w),occurrence,envelope_index:local,block_order:order,transaction_count:txCount,
      token_index:start.token_index,end_token_index:end.token_index,script_offset:start.start,
      offset:w.data_offset+start.start,length:end.end-start.start,has_body,body_hex:body};
    if(recipe.keep_payload){row.tags=positions;row.payload_hex=payload.map(t=>t.data);}
    for(const field of recipe.tags){
      const list=tags.get(field.key)||[];
      if(field.multiple==='all')row[field.name]=list.map(v=>decode(field,v)).filter(v=>v!==null);
      else if(field.multiple==='join')row[field.name]=decode(field,list.join(''));
      else row[field.name]=list.length?decode(field,list[0]):field.missing??null;
      if(field.multiple||list.length<=1)tags.delete(field.key);
    }
    const unrecognized_even_field=[...tags.keys()].some(k=>k.length&&parseInt(k.slice(0,2),16)%2===0);
    row.flags=Object.entries({pushnum,stutter,duplicate_fields,incomplete_field,unrecognized_even_field}).filter(([,on])=>on).map(([k])=>k);
    const projected=projection.evaluate('script',{...row,data:body},{position:start.token_index});
    for(const [field,value] of Object.entries(projected)){
      requireThat(!Object.hasOwn(row,field),'Formula would overwrite '+field);
      row[field]=typeof value==='bigint'?value.toString():value;
    }
    if(!recipe.keep_payload)delete row.body_hex;
    return row;
  }

  function extract(block,recipe,projection){
    const {height,block_hash,transaction_count,transactions,inputs,witnesses,operations}=block;
    requireThat(index(height)&&hash(block_hash)&&hash(block.previous_hash),'Missing block identity');
    requireThat(index(transaction_count)&&transaction_count&&transactions?.length===transaction_count&&
      [transactions,inputs,witnesses].every(Array.isArray),'Incomplete transactions, inputs or witness coverage');
    const rows=[],diagnostics=[],budget={payload:0},opGroups=new Map();
    // Operation rows for locking and unlocking scripts are unrelated to witness items.
    if(operations!==undefined){
      requireThat(Array.isArray(operations),'Invalid instruction rows');
      for(const op of operations){
        if(op.item_index==null)continue;
        requireThat(sameTx(op,transactions[op.tx_index]||{})&&index(op.item_index)&&index(op.input_index),
          'Conflicting instruction identity');
        const key=[op.tx_index,op.input_index,op.item_index].join('/');
        if(!opGroups.has(key))opGroups.set(key,[]);
        opGroups.get(key).push(op);
      }
    }
    let inputStart=0,witnessStart=0,size=0;
    const spendInputs=new Map();
    for(const [tx_index,tx] of transactions.entries()){
      requireThat(tx?.height===height&&tx.block_hash===block_hash&&hash(tx.txid)&&tx.tx_index===tx_index&&
        index(tx.input_count)&&tx.input_count>0&&inputStart+tx.input_count<=inputs.length,'Incomplete or unordered transaction');
      spendInputs.set(tx_index,inputs.slice(inputStart,inputStart+tx.input_count));
      const first=rows.length;
      for(let input_index=0;input_index<tx.input_count;input_index++){
        const input=inputs[inputStart++];
        requireThat(sameTx(input,tx)&&input.input_index===input_index&&index(input.item_count)&&
          witnessStart+input.item_count<=witnesses.length,'Missing or unordered input');
        const start=witnessStart;
        for(let item=0;item<input.item_count;item++){
          const w=witnesses[witnessStart++];
          requireThat(sameTx(w,tx)&&w.input_index===input_index&&w.item_index===item&&w.item_count===input.item_count&&
            index(w.data_offset)&&hex(w.data)&&w.data_length===w.data.length/2,'Missing or conflicting witness item');
          size+=w.data_length+1;
          requireThat(size<=4000000,'Witness byte limit exceeded');
        }
        if(!input.item_count||tx_index===0&&recipe.stack.exclude_coinbase)continue;
        const annex=witnesses[witnessStart-1].data.startsWith(recipe.stack.annex_prefix);
        const {item}=projection.evaluate('inputs',{item_count:input.item_count,annex},{position:input_index});
        requireThat(typeof item==='bigint','Expected an integer stack position');
        if(item<0n||item>=BigInt(input.item_count))continue;
        const w=witnesses[start+Number(item)];
        const ops=operations===undefined?null:opGroups.get([tx_index,input_index,w.item_index].join('/'))||[];
        const hits=scan(w,ops,recipe.match,budget,diagnostics);
        requireThat(rows.length+hits.length<=100000,'Match budget exceeded');
        for(const [local,hit] of hits.entries())
          rows.push(unpack(recipe,projection,w,hit,rows.length-first,local,rows.length,transaction_count));
      }
      for(let i=first;i<rows.length;i++)rows[i].match_count=rows.length-first;
    }
    requireThat(inputStart===inputs.length&&witnessStart===witnesses.length,'Extra input or witness rows');
    return {rows,diagnostics,spendInputs};
  }

  // Match the media type and validate its parameters. Charset never rewrites
  // the bytes being compared. Unknown encodings remain plain original bytes.
  function mediaType(value){
    if(typeof value!=='string')return '';
    const token=/^[!#$%&'*+.^_\x60|~{}0-9a-z-]+/i;
    const trimStart=s=>s.replace(/^\p{White_Space}+/u,'');
    const split=value.indexOf(';');
    const base=trimStart(split===-1?value:value.slice(0,split));
    let boundary=base.length;
    while(boundary&&/\p{White_Space}/u.test(base[boundary-1]))boundary--;
    const type=base.slice(0,boundary).toLowerCase();
    const seen=new Map();
    let rest=split===-1?'':value.slice(split);
    while(rest){
      if(rest[0]!==';')return '';
      rest=trimStart(rest.slice(1));
      if(!rest)break;
      const key=rest.match(token)?.[0]?.toLowerCase();
      if(!key)return '';
      rest=trimStart(rest.slice(key.length));
      if(rest[0]!=='=')return '';
      rest=trimStart(rest.slice(1));
      const v=rest[0]==='"'?rest.match(/^"(?:[^"\\\r\n]|\\[^\r\n])*"/)?.[0]:rest.match(token)?.[0];
      if(!v)return '';
      // Compare decoded values. Quoting the same parameter twice does not
      // make a conflict. Backslashes before non-special bytes stay literal.
      const decoded=v[0]==='"'?v.slice(1,-1).replace(/\\([()<>@,;:\\"/\[\]?=])/g,'$1'):v;
      if(seen.has(key)&&seen.get(key)!==decoded)return '';
      seen.set(key,decoded);
      rest=trimStart(rest.slice(v.length));
    }
    return type;
  }
  const decimal=s=>s.length<=20&&/^(?:0|[1-9][0-9]*)$/.test(s)&&BigInt(s)<=0xffffffffffffffffn;
  function candidate(row,rule){
    const data=bytes(row.body_hex);
    // Byte-preserving conversion (TextDecoder 'ascii' maps high bytes to Windows-1252).
    let text='';
    for(let i=0;i<data.length;i+=4096)text+=String.fromCharCode(...data.subarray(i,i+4096));
    const end=text.toLowerCase().indexOf(rule.suffix);
    if(end<0)return null;
    const parts=text.slice(0,end).split(rule.separator);
    if(parts.length!==rule.keys.length)return null;
    const out={...row,registry:rule.name,key:parts.join(rule.separator)};
    if(mediaType(row[rule.media_field])!==rule.media)out.reason='media_type_required';
    else if(data.some(n=>n>127))out.reason='invalid_ascii';
    else if(text.slice(end)!==rule.suffix)out.reason='noncanonical_claim';
    else{
      for(let i=parts.length-1;i>=0;i--){
        if(!decimal(parts[i])){out.reason='noncanonical_'+rule.keys[i];break;}
        out[rule.keys[i]]=parts[i];
      }
      if(!out.reason&&BigInt(out[rule.height_key])>BigInt(row.height))out.reason='future_block';
    }
    return out;
  }
  // No tag, input alone, or self-declared identifier proves a relationship.
  // A host must bind the prior location to this chain and to the chosen winner.
  // Follow an earlier spend in this same block using only complete, ordered
  // outputs and authenticated preceding input values. A fee destination or
  // a missing funding amount is outside this evidence and remains unknown.
  function moveWithinBlock(block,input,prior,inputs,context){
    if(!Array.isArray(block.outputs)||!Number.isSafeInteger(prior.offset)||prior.offset<0||prior.offset>2100000000000000)return null;
    const tx=block.transactions[input.tx_index],outputs=block.outputs.filter(o=>o.tx_index===input.tx_index);
    const amount=o=>Number.isSafeInteger(o.value_sats)&&o.value_sats>=0&&o.value_sats<=2100000000000000;
    if(outputs.length!==tx.output_count||!outputs.every((o,n)=>sameTx(o,tx)&&o.output_index===n&&amount(o)))return null;
    let offset=BigInt(prior.offset);
    for(const i of inputs.get(input.tx_index)){
      if(i.input_index===input.input_index)break;
      const outpoint=i.prev_txid+':'+i.prev_vout;
      const source=block.outputs.find(o=>o.txid===i.prev_txid&&o.output_index===i.prev_vout)||context.funding?.get(outpoint);
      if(!source||!amount(source)||source.txid!==i.prev_txid||source.output_index!==i.prev_vout)return null;
      if(source.height===block.height){
        if(source.tx_index>=input.tx_index||!sameTx(source,block.transactions[source.tx_index]||{}))return null;
      }else if(!index(source.height)||source.height>block.height||!hash(source.block_hash)||
        context.hashAt?.(source.height)!==source.block_hash||source.verified!==true)return null;
      offset+=BigInt(source.value_sats);
    }
    for(const output of outputs){
      if(offset<BigInt(output.value_sats))return {txid:tx.txid,output_index:output.output_index,offset:Number(offset)};
      offset-=BigInt(output.value_sats);
    }
    return null;
  }
  function relationship(row,parent,rule,block,context,inputs){
    const target=Number(row[rule.height_key]);
    const source=target===block.height?block:context.counts?.get(target);
    if(!source||source.height!==target||!index(source.transaction_count)||!source.transaction_count||
        !hash(source.block_hash)||target!==block.height&&context.hashAt?.(target)!==source.block_hash)
      return {pending:'transaction_count_evidence_required'};
    row.target_count=source.transaction_count;
    row.target_hash=source.block_hash;
    if(BigInt(row[rule.transaction_key])>=BigInt(source.transaction_count))return {invalid:'transaction_out_of_range'};
    const id=parent[rule.parent.id];
    row.parent_id=id;
    if(!row[rule.parent.references]?.includes(id))return {invalid:'recognized_parent_not_declared'};
    const proof=context.locations?.get(id);
    if(!proof||proof.parent_id!==id||proof.parent_block_hash!==parent.block_hash||
       proof.as_of!==block.height-1||proof.block_hash!==block.previous_hash||!hash(proof.txid)||!index(proof.output_index)||
       !hash(proof.receipt)||proof.verified!==true||parent.height===block.height||
       context.hashAt?.(parent.height)!==parent.block_hash||context.hashAt?.(block.height)!==block.block_hash)
      return {pending:'parent_proof_evidence_unavailable'};
    let point=proof,hops=0;
    row.proof=proof.receipt;
    for(const input of block.inputs){
      if(input.tx_index>row.tx_index)break;
      if(!hash(input.prev_txid)||!index(input.prev_vout))return {pending:'input_reference_evidence_required'};
      if(input.prev_txid!==point.txid||input.prev_vout!==point.output_index)continue;
      if(input.tx_index===row.tx_index){
        row.spend_input=input.input_index;row.same_block_hops=hops;
        return {};
      }
      if(++hops>64)return {pending:'same_block_replay_required'};
      point=moveWithinBlock(block,input,point,inputs,context);
      if(!point)return {pending:'same_block_replay_required'};
    }
    return {invalid:'parent_not_consumed_by_reveal'};
  }


  const strictText=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true});
  const asHex=arr=>Array.from(arr,v=>v.toString(16).padStart(2,'0')).join('');
  class InvalidValue extends Error {}
  class NumericToken{constructor(value){this.value=value;}}
  const valid=ok=>{if(!ok)throw new InvalidValue('Malformed or ambiguous source value');};

  // Preserve number spelling (including exponents) until an explicit field
  // projection. Reject duplicate object keys before any value can shadow one.
  function documentJSON(raw,charge){
    const source=strictText.decode(raw);
    const lex=/[ \t\r\n]*(?:[{}\[\],:]|true|false|null|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][-+]?\d+)?|"(?:[^"\\\x00-\x1f]|\\(?:["\\/bfnrt]|u[0-9a-fA-F]{4}))*")/y;
    let token='';
    function advance(){
      const m=lex.exec(source);valid(m);
      token=m[0].trimStart();charge();
    }
    function quoted(){
      valid(token[0]==='"');
      const value=JSON.parse(token);
      valid(!/[\ud800-\udfff]/u.test(value));return value;
    }
    function read(depth){
      requireThat(depth<=64,'JSON nesting limit exceeded');
      if(token==='{'){
        const map=new Map();
        advance();if(token==='}')return map;
        while(true){
          const key=quoted();
          valid(!map.has(key));
          advance();valid(token===':');advance();
          map.set(key,read(depth+1));
          advance();if(token==='}')return map;
          valid(token===',');advance();
        }
      }
      if(token==='['){
        const array=[];
        advance();if(token===']')return array;
        while(true){
          array.push(read(depth+1));advance();
          if(token===']')return array;
          valid(token===',');advance();
        }
      }
      if(token[0]==='"')return quoted();
      if(token==='true'||token==='false'||token==='null')return JSON.parse(token);
      valid(/^[-0-9]/.test(token));return new NumericToken(token);
    }
    advance();
    const item=read(0);
    valid(!/[^ \t\r\n]/.test(source.slice(lex.lastIndex)));
    return item;
  }

  // Uninterpreted CBOR semantic tags and floating point values are skipped.
  // A numeric map key cannot stand in for a same-looking text key or index.
  function documentCBOR(raw,charge){
    let i=0;
    function take(n){valid(n<=raw.length-i);i+=n;return raw.subarray(i-n,i);}
    function read(depth,chunk){
      valid(i<raw.length);
      requireThat(depth<=64,'CBOR nesting limit exceeded');charge();
      const lead=raw[i++],major=lead>>5,ai=lead&31,indefinite=ai===31;
      valid(chunk===undefined||major===chunk&&!indefinite);
      valid(ai<=27||indefinite&&major>=2&&major<=5);
      let size=BigInt(ai);
      if(ai>=24&&!indefinite){
        size=0n;
        for(const b of take(1<<(ai-24)))size=(size<<8n)+BigInt(b);
      }
      if(major<=1)return new NumericToken(String(major?-1n-size:size));
      if(major===6){read(depth+1);return null;}
      if(major===7){
        valid(ai!==24||size>=32n);
        return ai===20?false:ai===21?true:null;
      }
      valid(indefinite||size<=BigInt(raw.length-i));
      if(major<=3&&!indefinite){
        const data=take(Number(size));
        return major===2?data:strictText.decode(data);
      }
      const list=major===5?new Map():[];
      for(let n=0;indefinite||n<Number(size);n++){
        if(indefinite&&raw[i]===255){i++;break;}
        requireThat(n<4096,'CBOR container limit exceeded');
        const key=read(depth+1,major<4?major:undefined);
        if(major===5){
          const value=read(depth+1);
          if(typeof key==='string'){valid(!list.has(key));list.set(key,value);}
        }else list.push(key);
      }
      if(major===2){
        const combined=new Uint8Array(list.reduce((n,v)=>n+v.length,0));
        let at=0;for(const part of list){combined.set(part,at);at+=part.length;}
        return combined;
      }
      return major===3?list.join(''):list;
    }
    const result=read(0);valid(i===raw.length);return result;
  }
  function projected(document,field){
    let value=document;
    for(const key of field.path){
      if(typeof key==='number'&&Array.isArray(value))value=value[key];
      else if(typeof key==='string'&&value instanceof Map)value=value.get(key);
      else return null;
    }
    if(field.type==='text')return typeof value==='string'?value:null;
    if(field.type==='bool')return typeof value==='boolean'?value:null;
    if(field.type==='hex'){
      if(value instanceof Uint8Array)return asHex(value);
      return typeof value==='string'&&hex(value.toLowerCase())?value.toLowerCase():null;
    }
    if(value instanceof NumericToken)value=value.value;
    if(typeof value!=='string')return null;
    if(field.type==='uint')return decimal(value)?value:null;
    if(field.type==='quantity')return value;
    if(field.type==='units'){
      if(value.length>96||!/^\d+(?:\.\d+)?$/.test(value))return null;
      const [whole,part='']=value.split('.');
      if(part.length>field.scale)return null;
      return BigInt(whole+part.padEnd(field.scale,'0')).toString();
    }
    return null;
  }
  function pathCapture(raw,rule){
    const {prefix,infix,size,bits}=rule;
    if(raw.length>prefix.length+infix.length+size+20)return null;
    const text=strictText.decode(raw);
    if(!text.startsWith(prefix))return null;
    const value=text.slice(prefix.length),digest=value.slice(0,size),n=value.slice(size+infix.length);
    if(!/^[0-9a-f]+$/.test(digest)||!value.startsWith(infix,size)||!decimal(n)||BigInt(n)>=1n<<BigInt(bits))return null;
    return new Map([['reference',value],['digest',digest],['index',new NumericToken(n)]]);
  }
  function projectRows(recipe,input,diagnostics){
    const results=[];
    let nodes=0,chars=0,output=0;
    for(const row of input){
      // Readers can select several projections from the same document.
      // Charge for the parse once per source and row. Keep the separate
      // output budget for every field and don't reuse rule-specific paths.
      const documents=new Map();
      for(const spec of recipe.readers){
        const data=row[spec.from];
        if(!data)continue;
        const key=spec.format+':'+spec.from;
        let doc=documents.get(key);
        if(!documents.has(key)){
          requireThat(hex(data)&&data.length<=8000000&&(chars+=data.length)<=32000000,'Invalid or oversized projection bytes');
          let count=0;
          const charge=()=>requireThat(++count<=16384&&++nodes<=100000,'Document projection item limit exceeded');
          try{
            const raw=bytes(data);
            doc=spec.format==='json'?documentJSON(raw,charge):spec.format==='cbor'?documentCBOR(raw,charge):pathCapture(raw,spec.capture);
          }catch(e){
            if(!(e instanceof InvalidValue||e instanceof TypeError||e instanceof SyntaxError))throw e;
            diagnostics.push({...position(row),output_index:row.output_index,occurrence:row.occurrence,
              token_index:row.token_index,code:'invalid_'+spec.format});
          }
          if(spec.format!=='path')documents.set(key,doc);
        }
        if(!doc)continue;
        const values={};
        for(const field of spec.fields){
          requireThat(!Object.hasOwn(row,field.name),'Parsed field would overwrite '+field.name);
          const value=projected(doc,field);
          if(value!=null){
            if(typeof value==='string')requireThat((output+=value.length)<=32000000,'Projection output limit exceeded');
            values[field.name]=value;
          }
        }
        if(!Object.keys(values).length||spec.where.some(({key,equals,fold})=>
          fold?typeof values[key]!=='string'||values[key].toLowerCase()!==equals.toLowerCase():values[key]!==equals))continue;
        results.push({...row,projection:spec.name,...values});
      }
    }
    return results;
  }
  function validateReaders(recipe){
    const {readers}=recipe;
    requireThat(Array.isArray(readers)&&readers.length>0&&readers.length<=8&&!recipe.registries.length,
      'Choose one to eight readers without a registry');
    const labels=new Set();
    for(const spec of readers){
      requireThat(name(spec.name)&&!labels.has(spec.name)&&name(spec.from)&&['json','cbor','path'].includes(spec.format)&&
        Array.isArray(spec.fields)&&spec.fields.length>0&&spec.fields.length<=32&&Array.isArray(spec.where)&&spec.where.length<=32,
        'Invalid projection reader');
      const sourceAvailable=spec.from==='body_hex'?recipe.keep_payload:!recipe.carriers&&recipe.tags?.some(t=>
        t.name===spec.from&&t.decode==='hex'&&t.multiple!=='all');
      requireThat(sourceAvailable,'Projection needs an available byte field: '+spec.from);
      labels.add(spec.name);
      if(spec.format==='path'){
        const {prefix,infix,size,bits}=spec.capture||{};
        requireThat(typeof prefix==='string'&&typeof infix==='string'&&prefix.length<=256&&infix.length<=32&&
          index(size)&&size>0&&size<=256&&[8,16,32,64].includes(bits),'Invalid path capture');
      }
      const seen=new Set();
      for(const field of spec.fields){
        requireThat(name(field.name)&&field.name!=='projection'&&!seen.has(field.name)&&['text','hex','bool','uint','quantity','units'].includes(field.type)&&
          (field.type!=='units'||index(field.scale)&&field.scale<=32)&&Array.isArray(field.path)&&field.path.length<=16&&
          field.path.every(k=>index(k)?k<4096:typeof k==='string'&&k.length<=256),'Invalid field projection');
        seen.add(field.name);
      }
      requireThat(spec.where.every(f=>seen.has(f.key)&&typeof f.equals==='string'&&
        (f.fold===undefined||typeof f.fold==='boolean')),'Unknown projection filter');
    }
  }

  // Historical output carriers may mask bytes with a public transaction
  // reference. The key and the framing rule are selected explicitly.
  function unmask(data,key){
    const table=Uint8Array.from({length:256},(_,n)=>n);
    const swap=(i,j)=>{const x=table[i];table[i]=table[j];table[j]=x;};
    let j=0;
    for(let i=0;i<256;i++){
      j=(j+table[i]+key[i%key.length])&255;swap(i,j);
    }
    j=0;
    for(let n=0;n<data.length;n++){
      const i=(n+1)&255;
      j=(j+table[i])&255;swap(i,j);
      data[n]^=table[(table[i]+table[j])&255];
    }
  }
  function validateCarriers(recipe){
    const {carriers,frame}=recipe;
    requireThat(Array.isArray(carriers)&&carriers.length&&carriers.length<=8&&recipe.readers&&
      hex(frame?.prefix)&&frame.prefix&&[1,2,4].includes(frame.length_bytes),'Invalid output framing');
    for(const spec of carriers){
      requireThat(name(spec.name)&&index(spec.from)&&index(spec.first_output)&&hex(spec.prefix)&&hex(spec.suffix)&&
        index(spec.max_size)&&spec.max_size<=10000&&
        (!spec.mask||spec.mask==='arc4_first_prev_txid'),'Invalid output selector');
      if(spec.pushes){
        const f=spec.pushes;
        requireThat(index(f.count)&&f.count<=32&&index(f.take)&&f.take&&f.take<=f.count&&
          index(f.trim)&&Array.isArray(f.lengths)&&f.lengths.length&&f.lengths.every(n=>index(n)&&n>2*f.trim),
          'Invalid ordered push selector');
      }else requireThat(index(spec.length)&&spec.length>0,'Missing payload length');
    }
  }
  function fragment(script,spec){
    if(script.length>spec.max_size*2||!script.startsWith(spec.prefix)||!script.endsWith(spec.suffix))return null;
    const data=script.slice(spec.prefix.length,script.length-spec.suffix.length);
    if(!spec.pushes)return data.length===2*spec.length?data:null;
    const f=spec.pushes,parts=[];
    for(const t of tokens(data)){
      if(t.invalid||!t.is_push||parts.length>=f.count||!f.lengths.includes(t.data.length/2))return null;
      parts.push(t.data.slice(2*f.trim,t.data.length-2*f.trim));
    }
    return parts.length===f.count?parts.slice(0,f.take).join(''):null;
  }
  function framedOutputs(block,recipe){
    const {transactions,inputs,outputs,height,block_hash,transaction_count}=block;
    requireThat(index(height)&&hash(block_hash)&&hash(block.previous_hash)&&index(transaction_count)&&transaction_count&&
      Array.isArray(inputs)&&Array.isArray(outputs)&&Array.isArray(transactions)&&transactions.length===transaction_count,
      'Incomplete output carrier fields');
    let i=0,j=0,size=0;
    const rows=[];
    for(const [tx_index,tx] of transactions.entries()){
      requireThat(tx.height===height&&tx.block_hash===block_hash&&tx.tx_index===tx_index&&hash(tx.txid)&&
        index(tx.input_count)&&tx.input_count&&index(tx.output_count)&&tx.output_count,'Missing transaction identity');
      const first=inputs[i],start=j;
      for(let k=0;k<tx.input_count;k++,i++){
        requireThat(sameTx(inputs[i],tx)&&inputs[i].input_index===k&&hash(inputs[i].prev_txid),'Missing input identity');
      }
      for(let k=0;k<tx.output_count;k++,j++){
        const out=outputs[j];
        requireThat(sameTx(out,tx)&&out.output_index===k&&hex(out.script_pubkey),'Missing output script or position');
        size+=out.script_pubkey.length/2;
        requireThat(size<=4000000,'Output script budget exceeded');
      }
      if(!tx_index)continue;
      for(const spec of recipe.carriers){
        if(height<spec.from)continue;
        const parts=[],positions=[];
        for(let n=start+spec.first_output;n<j;n++){
          const data=fragment(outputs[n].script_pubkey,spec);
          if(data){parts.push(data);positions.push(outputs[n].output_index);}
        }
        if(!parts.length)continue;
        const raw=bytes(parts.join(''));
        if(spec.mask)unmask(raw,bytes(first.prev_txid));
        const {length_bytes,prefix}=recipe.frame;
        let length=0;
        for(let k=0;k<length_bytes;k++)length=length*256+raw[k];
        if(length>prefix.length/2&&length+length_bytes<=raw.length){
          const framed=asHex(raw.subarray(length_bytes,length_bytes+length));
          if(framed.startsWith(prefix))rows.push({height,block_hash,tx_index,txid:tx.txid,
            output_index:positions[0],output_indices:positions,carrier:spec.name,body_hex:framed.slice(prefix.length)});
        }
        break;
      }
    }
    requireThat(i===inputs.length&&j===outputs.length,'Extra transaction relationships');
    return rows;
  }
  function validate(recipe){
    requireThat(recipe?.format===format&&index(recipe.start)&&typeof recipe.keep_payload==='boolean','Expected an ordered-match recipe');
    requireThat(Array.isArray(recipe.registries),'Missing ordered registry definitions');
    if(recipe.readers)validateReaders(recipe);
    if(recipe.carriers)return validateCarriers(recipe);
    const {stack,match,tags,registries}=recipe;
    requireThat(hex(stack?.annex_prefix)&&stack.annex_prefix.length===2&&typeof stack.exclude_coinbase==='boolean'&&
      typeof stack.select==='string','Invalid stack selector');
    requireThat(Array.isArray(match?.prefix)&&match.prefix.length>0&&match.prefix.length<=32&&
      match.prefix.every(t=>t&&Object.keys(t).length===1&&(hex(t.push)||index(t.opcode)&&t.opcode>=79&&t.opcode<256))&&
      hex(match.separator)&&index(match.end)&&match.end>=79&&match.end<256&&typeof match.numeric_pushes==='boolean','Invalid match sequence');
    requireThat(Array.isArray(tags)&&tags.length<=64&&Array.isArray(registries)&&registries.length<=8&&
      Array.isArray(recipe.formulas)&&recipe.formulas.length<=32,'Invalid projection');
    const keys=new Set(),names=new Set(('height block_hash tx_index txid input_index item_index token_index end_token_index script_offset '+
      'data offset length tags flags occurrence block_order envelope_index body_hex has_body transaction_count payload_hex match_count').split(' '));
    for(const tag of tags){
      requireThat(hex(tag.key)&&!keys.has(tag.key)&&name(tag.name)&&!names.has(tag.name)&&
        ['hex','utf8','reference','u64le'].includes(tag.decode)&&[undefined,'all','join'].includes(tag.multiple)&&
        (tag.decode!=='reference'||typeof tag.infix==='string'&&tag.infix.length<10),'Invalid or duplicate tag');
      keys.add(tag.key);names.add(tag.name);
    }
    const prior=new Map();
    const reserved=['key','registry','status','reason','reference','reference_reason','winner_id','target_count','target_hash',
      'spend_input','same_block_hops','proof','parent_id'];
    for(const field of reserved){
      requireThat(!names.has(field),'Reserved result name '+field);
      names.add(field);
    }
    for(const registry of registries){
      const {keys,separator,suffix,media,media_field,parent}=registry;
      requireThat(name(registry.name)&&!prior.has(registry.name)&&registry.start===recipe.start&&recipe.keep_payload&&
        typeof separator==='string'&&separator.length===1&&typeof suffix==='string'&&suffix&&suffix.toLowerCase()===suffix&&
        typeof media==='string'&&media&&names.has(media_field)&&Array.isArray(keys)&&keys.length&&keys.length<=8&&
        new Set(keys).size===keys.length&&keys.every(k=>name(k)&&!names.has(k))&&keys.includes(registry.height_key),
        'Invalid registry, start height or key fields');
      if(parent){
        const ref=prior.get(parent.registry);
        requireThat(ref&&!ref.parent&&ref.keys.length===1&&ref.height_key===registry.height_key&&
          parent.require==='input_replay'&&parent.id==='id'&&tags.some(t=>t.name===parent.references&&t.multiple==='all')&&
          keys.includes(registry.transaction_key),'Invalid reference to an earlier registration');
      }
      prior.set(registry.name,registry);
    }
  }
  function create(definition){
    const recipe=clone(definition);
    validate(recipe);
    const projection=recipe.carriers?null:host.GatewayExpressions.compile({columns:{},formulas:[
      {scope:'inputs',source:recipe.stack.select},...recipe.formulas.map(source=>({scope:'script',source}))
    ]});
    if(projection){
      requireThat(projection.fields.some(f=>f.scope==='inputs'&&f.name==='item'),'Name the stack selector item');
      if(recipe.registries.length)requireThat(projection.fields.some(f=>f.scope==='script'&&f.name==='id'),'Registration requires an id formula');
    }
    const revision=host.GatewayExpressions.recipeRevision(recipe,projection);
    const saved=new Map(recipe.registries.map(rule=>[rule.name,new Map()]));
    let tip=null;
    // Inspect a positive reference across a coverage gap without advancing
    // either registry. A verified link cannot attest absence of earlier keys.
    function inspectReferences(block,context={}){
      const rule=recipe.registries.at(-1);
      requireThat(rule?.parent&&tip&&block.height>tip.height,'Requires an earlier registered source');
      const {rows,diagnostics,spendInputs}=extract(block,recipe,projection);
      const found=[];
      for(const hit of rows){
        const row=candidate(hit,rule);
        if(!row)continue;
        const parent=saved.get(rule.parent.registry).get(row[rule.height_key]);
        const link=row.reason?{invalid:row.reason}:!parent?{pending:'source_registration_required'}:
          relationship(row,parent,rule,block,context,spendInputs);
        row.reference=link.pending?'unknown':link.invalid?'rejected':'verified';
        row.reference_reason=link.pending||link.invalid||'matched_prior_output';
        row.status='pending';row.reason='earlier_history_required';
        found.push(row);
      }
      return {state:'partial',rows:found,diagnostics,message:'Reference evidence only. The registration history has not been replayed.'};
    }
    function apply(block,context={}){
      const {height,block_hash}=block;
      if(tip)requireThat(height===tip.height+1&&block.previous_hash===tip.block_hash,'Nonconsecutive or replaced block. Replay from the selected origin.');
      if(height<recipe.start)return {state:'ready',rows:[],diagnostics:[],message:'Before the selected start height.'};
      if(recipe.carriers){
        const diagnostics=[];
        return {state:'ready',rows:projectRows(recipe,framedOutputs(block,recipe),diagnostics),diagnostics,
          message:'Projected output messages only.'};
      }
      const {rows,diagnostics,spendInputs}=extract(block,recipe,projection);
      if(recipe.readers)return {state:'ready',rows:projectRows(recipe,rows,diagnostics),diagnostics,message:'Projected fields for this block only.'};
      if(!recipe.registries.length)return {state:'ready',rows,diagnostics,message:'Matches for this block only.'};
      const complete=Boolean(tip)||height===recipe.start;
      const staged=new Map();
      let reason=complete?'':'earlier_history_required',output=[];
      for(const rule of recipe.registries){
        const journal=new Map(),result=[];
        staged.set(rule.name,journal);
        for(const hit of rows){
          const row=candidate(hit,rule);
          if(!row)continue;
          result.push(row);
          if(row.reason){row.status='rejected';continue;}
          let pending=complete?'':'earlier_history_required';
          if(!pending&&rule.parent){
            const id=rule.parent.registry,key=row[rule.height_key];
            const parent=staged.get(id).get(key)||saved.get(id).get(key);
            if(!parent)row.reason='no_recognized_parent_at_reveal';
            else if(parent.height===height&&parent.tx_index>row.tx_index)row.reason='parent_not_yet_recognized';
            else{
              const check=relationship(row,parent,rule,block,context,spendInputs);
              if(check.invalid)row.reason=check.invalid;
              pending=check.pending;
            }
          }
          if(row.reason){row.status='rejected';continue;}
          if(pending){
            row.status='pending';row.reason=pending;reason||=pending;
            continue;
          }
          const prior=journal.get(row.key)||saved.get(rule.name).get(row.key);
          if(prior){row.status='rejected';row.reason='already_claimed';row.winner_id=prior.id;continue;}
          requireThat(typeof row.id==='string'&&row.id.length>0,'Missing record identity');
          journal.set(row.key,{id:row.id,height,block_hash,tx_index:row.tx_index,occurrence:row.occurrence});
          row.status='selected';row.reason='first_qualifying_canonical_reveal';row.winner_id=row.id;
        }
        output=result;
      }
      if(reason){
        // An unresolved earlier row could win the same key. Never return a
        // tentative registration as final or advance just one of the ledgers.
        for(const row of output)if(row.status==='selected'||row.reason==='already_claimed'){
          row.status='pending';row.reason='incomplete_block';delete row.winner_id;
        }
        return {state:'partial',rows:output,diagnostics,message:reason};
      }
      for(const [registry,changes] of staged)
        for(const [key,entry] of changes)saved.get(registry).set(key,entry);
      tip={height,block_hash};
      return {state:'ready',rows:output,diagnostics,message:'Completed through block '+height+'.'};
    }
    return Object.freeze({apply,inspectReferences,revision,get head(){return tip&&{...tip};}});
  }
  host.GatewayTableMatch=Object.freeze({create,format});
})(typeof window==='undefined'?globalThis:window);
