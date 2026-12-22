'use strict';
// Run the same Table functions on pinned saved rows, off the UI thread. The
// dedicated worker has no network access. A new run gets a new worker.
(function(host){
  const positions={blocks:'height',transactions:'tx_index',inputs:'input_index',
    outputs:'output_index',witnesses:'item_index',script:'token_index'};
  const assert=(ok,msg)=>{if(!ok)throw Error(msg);};
  const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
  const width=v=>v<253?1:v<=65535?3:5;
  const positionKeys=['height','block_hash','tx_index','txid','input_index','output_index','item_index','token_index'];
  const identity=row=>Object.fromEntries(positionKeys.filter(key=>Object.hasOwn(row,key)&&(!job?.compact||key!=='txid')).map(key=>[key,row[key]]));
  const text=value=>JSON.stringify(value,(_,v)=>typeof v==='bigint'?v.toString():v);
  function orderedFields(rows,scope){
    if(!rows.length)return;
    const ordered={};
    for(const key of host.GatewayExpressions.summable[scope]||[]){
      ordered[key]=rows.slice(0,-1).map(row=>row[key]??null);
    }
    for(const [i,row] of rows.entries()){
      assert(row[positions[scope]]===i,'Incomplete or reordered '+scope+' at row '+i+'.');
      // One immutable source sequence per family. Keep it out of stored rows.
      Object.defineProperty(row,'ordered',{value:ordered,configurable:true});
    }
  }
  function group(block,parts){
    const {transactions=[],inputs=[],outputs=[],witnesses=[],operations=[]}=parts;
    const {height,block_hash}=block;
    for(const rows of [transactions,inputs,outputs,witnesses,operations])for(const row of rows){
      assert(row.height===height&&row.block_hash===block_hash&&row.txid===transactions[row.tx_index]?.txid,
        'Saved rows refer to another block or transaction.');
    }
    const txs=transactions.map(tx=>({...tx,inputs:[],outputs:[],witnesses:[],script:[]}));
    if(parts.transactions)assert(!txs.length&&!block.transaction_count||txs.length===block.transaction_count,'Transaction count mismatch.');
    for(const r of inputs)txs[r.tx_index].inputs.push(r);
    for(const r of outputs)txs[r.tx_index].outputs.push(r);
    for(const r of witnesses)txs[r.tx_index].witnesses.push(r);
    for(const r of operations)txs[r.tx_index].script.push(r);
    for(const tx of txs){
      if(parts.inputs)assert(tx.inputs.length===tx.input_count,'Incomplete input history.');
      if(parts.outputs)assert(tx.outputs.length===tx.output_count,'Incomplete output history.');
    }
    return {...block,transactions:txs};
  }

  function fill(block,parts){
    const raw=parts.block?.[0]?.block_hex;
    if(raw){
      assert(raw.length===block.length*2&&raw.startsWith(block.header_hex),'Saved bytes disagree with this block.');
    }
    const txs=block.transactions;
    const fields={blocks:[block],transactions:txs,inputs:[],outputs:[],script:[],witnesses:[]};
    Object.assign(block,{offset:0,header_offset:0,header_length:80,count_offset:block.transaction_count==null?null:80,
      count_length:block.transaction_count==null?null:width(block.transaction_count),body_end:block.length??null,
      difficulty_period:Math.floor(block.height/2016),halving_era:Math.floor(block.height/210000)});
    block.subsidy_sats=Number(5000000000n>>BigInt(block.halving_era));
    for(const tx of txs){
      const offset=tx.offset,length=tx.length, stripped=tx.stripped_size;
      tx.weight=stripped*3+length;
      if(tx.has_witness!=null){
        tx.marker=tx.has_witness?0:null;
        tx.flag=tx.has_witness?1:null;
      }
      const input=tx.inputs[0];
      tx.first_prev_txid=input?.prev_txid;
      tx.first_prev_vout=input?.prev_vout;
      if(raw){
        tx.raw_hex=raw.slice(offset*2,(offset+length)*2);
        tx.stripped_hex=!tx.has_witness?tx.raw_hex:tx.raw_hex.slice(0,8)+tx.raw_hex.slice(12,12+(stripped-8)*2)+tx.raw_hex.slice(-8);
        assert(tx.stripped_hex.length===stripped*2&&tx.raw_hex.length===length*2,'Transaction bytes are incomplete.');
        if(!input){
          const begin=8+2*width(tx.input_count),prev=tx.stripped_hex.slice(begin,begin+72);
          const reverse=s=>s.match(/../g).reverse().join('');
          tx.first_prev_txid=reverse(prev.slice(0,64)); tx.first_prev_vout=parseInt(reverse(prev.slice(64)),16);
        }
      }
      orderedFields(tx.inputs,'inputs');orderedFields(tx.outputs,'outputs');
      const total=tx.inputs.length?tx.inputs.reduce((sum,r)=>sum+r.length,0):
        tx.outputs[0]?.offset-offset-4-(tx.has_witness?2:0)-width(tx.input_count)-width(tx.output_count);
      for(const output of tx.outputs)output.inputs_bytes=total;
      for(const side of ['inputs','outputs','witnesses','script'])for(const entry of tx[side])fields[side].push(entry);
      let next=0;
      if(parts.witnesses){
        for(const input of tx.inputs){
          const count=input.item_count??0;
          if(!count)continue;
          const stack=tx.witnesses.slice(next,next+count);
          assert(stack.length===count&&stack.every(r=>r.input_index===input.input_index&&r.item_count===count),'Incomplete witness stack.');
          next+=count;orderedFields(stack,'witnesses');
          for(const item of stack){
            item.stack_offset=stack[0].offset-width(count);
            for(const [key,idx] of [['last',-1],['penultimate',-2]]){
              item[key+'_item_prefix']=stack.at(idx)?.data?.slice(0,2)??null;
              item[key+'_item_length']=stack.at(idx)?.data_length??null;
            }
          }
        }
        assert(next===tx.witnesses.length,'Unexpected witness item.');
      }
      const scripts=new Map();
      for(const r of tx.script){
        const key=[r.input_index,r.output_index,r.item_index].join('/');
        if(!scripts.has(key))scripts.set(key,[]);
        const rows=scripts.get(key);
        r.script_start=rows[0]?.offset??r.offset;rows.push(r);
      }
      for(const rows of scripts.values())orderedFields(rows,'script');
    }
    orderedFields(txs,'transactions');
    return fields;
  }

  // This is a resumable worker image, distinct from the result-only snapshot
  // below. The caller stores its SHA-256 separately and checks the source
  // revision and selected header again before handing it to a fresh worker.
  const checkpointFormat='gateway.table-state-checkpoint/1';
  const checkpointLimit=32*1024*1024;
  const {resultLimits,rangeIssue}=host.GatewayExpressions;
  const checkpointTooLarge='State checkpoint exceeds the 32 MiB limit. Choose a shorter range.';
  const checksum=host.GatewayExpressions.sha256Bytes;
  async function checkpoint(revision){
    assert(job?.mode==='state'&&hash(revision)&&job.revision===revision,'Choose a state calculation on the same source revision.');
    const head=job.engine.head();
    assert(head&&head.height===job.next-1&&head.block_hash===job.head?.block_hash,'No complete block to checkpoint.');
    // Stream individual records into bounded chunks. No full duplicate JSON
    // tree or internal map references are retained in the portable bytes.
    const encoder=new TextEncoder(),chunks=[];
    let size=0,buffer='';
    function flush(){
      const chunk=encoder.encode(buffer);
      size+=chunk.length;
      assert(size<=checkpointLimit,checkpointTooLarge);
      chunks.push(chunk);
      buffer='';
    }
    function append(record){
      buffer+=JSON.stringify(record)+'\n';
      assert(size+buffer.length<=checkpointLimit,checkpointTooLarge);
      if(buffer.length>=65536)flush();
    }
    append({format:checkpointFormat,revision,head});
    for(const row of job.engine.checkpoint(head))append(row);
    if(buffer)flush();
    const bytes=new Uint8Array(size);
    let at=0;
    for(const chunk of chunks){bytes.set(chunk,at);at+=chunk.length;}
    return {bytes,checksum:await checksum(bytes),revision,head};
  }
  function *readRecords(bytes){
    const decoder=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true});
    let at=0;
    while(at<bytes.length){
      const end=bytes.indexOf(10,at);
      assert(end>at,'Truncated state checkpoint.');
      try{yield JSON.parse(decoder.decode(bytes.subarray(at,end)));}
      catch{throw Error('Unreadable state checkpoint.');}
      at=end+1;
    }
  }
  async function reopen(saved,revision,previous){
    assert(saved?.revision===revision,'The checkpoint source revision changed. Rebuild from Genesis.');
    assert(saved.bytes instanceof Uint8Array&&saved.bytes.length&&hash(saved.checksum),'Missing checkpoint data or checksum.');
    assert(saved.bytes.length<=checkpointLimit,checkpointTooLarge);
    const bytes=new Uint8Array(saved.bytes);
    assert(await checksum(bytes)===saved.checksum,'Damaged state checkpoint. Rebuild from Genesis.');
    const records=readRecords(bytes),data=records.next().value;
    assert(data?.format===checkpointFormat&&data.revision===revision,'Incompatible checkpoint format or source revision.');
    const head=data.head;
    assert(hash(previous)&&head?.block_hash===previous&&Number.isSafeInteger(head.height)&&head.height>=0&&
      saved.head&&Object.keys(head).length===Object.keys(saved.head).length&&
      Object.keys(head).every(k=>saved.head[k]===head[k]),'The checkpoint no longer matches the selected block.');
    return {head,records};
  }

  // A running field retains one scalar per prefix plus the selected block
  // column in the current output window. The host binds this private cursor
  // to its verified source and authenticates it separately. This checksum
  // detects damaged bytes. It cannot authorize a cursor from another host.
  const carryFormat='gateway.table-field-carry/1',maxWindow=32768;
  const malformed='Invalid running field restart point. Recheck the previous window.';
  const object=o=>o&&typeof o==='object'&&!Array.isArray(o);
  function shape(o,keys,optional=[]){
    return object(o)&&keys.every(k=>Object.hasOwn(o,k))&&
      Object.keys(o).every(k=>keys.includes(k)||optional.includes(k));
  }
  const pack=v=>typeof v==='bigint'?{$integer:v.toString()}:v;
  function unpack(v){
    if(object(v)){
      assert(shape(v,['$integer'])&&typeof v.$integer==='string'&&v.$integer.length<=1234&&
        /^(?:0|-?[1-9]\d*)$/.test(v.$integer),malformed);
      v=BigInt(v.$integer);
    }
    // Numbers on the wire would lose precision. The evaluator uses BigInt.
    assert(typeof v!=='number',malformed);
    return host.GatewayExpressions.scalar(v);
  }
  async function carryDigest(body){
    const bytes=new TextEncoder().encode(host.GatewayExpressions.ruleText(body));
    assert(bytes.length<=checkpointLimit,'This restart point exceeds 32 MiB. Use smaller output windows.');
    return checksum(bytes);
  }
  async function checkPins(state){
    const s=state.stream;
    if(s.started)return;
    const keys=[...new Set(state.plan.fields.flatMap(f=>f.fixedReferences))].sort();
    if(keys.length){
      const entries=keys.map(k=>{
        assert(Object.hasOwn(state.pins,k),'A fixed reference is missing from this window.');
        return [k,pack(state.pins[k])];
      });
      const digest=await checksum(new TextEncoder().encode(JSON.stringify(entries)));
      assert(!s.pins||s.pins===digest,'A fixed reference changed before continuing.');
      s.pins=digest;
    }else assert(!s.pins,malformed);
    s.started=true;
  }
  async function restoreField(state,stream){
    const {from,to,plan,revision}=state;
    assert(shape(stream,['origin','through','field','rules'],['carry','previous']),malformed);
    const {origin,through:end,field,rules,carry,previous}=stream;
    const def=plan.fields.find(f=>f.scope==='blocks'&&f.name===field);
    assert(Number.isSafeInteger(origin)&&origin>=0&&origin<=from&&state.sourceFrom<=origin&&
      Number.isSafeInteger(end)&&end>=to&&end<=2147483647&&end-origin<1048576&&to-from<maxWindow&&
      hash(rules)&&def?.historyFrom===origin&&host.GatewayExpressions.historyFrom(plan.fields)===origin,
      'Choose a block history field, its original start and a window of up to 32,768 blocks.');
    const base={format:carryFormat,revision,rules,field,origin,end,fingerprint:plan.fingerprint};
    state.stream={base,started:false};
    if(carry===undefined){
      assert(from===origin,'Missing previous running field window.');
      assert(previous===undefined||hash(previous),malformed);
      state.stream.parent=previous;
      return;
    }
    assert(shape(carry,[...Object.keys(base),'through','block_hash','previous_hash','values','checksum'],['window','pins'])&&
      Object.entries(base).every(([k,v])=>carry[k]===v),'The field, rules, range or source revision changed.');
    const {through,block_hash,previous_hash,values,window,pins,checksum:digest}=carry;
    assert(Number.isSafeInteger(through)&&through>=origin&&through<=to&&hash(block_hash)&&hash(previous_hash)&&
      block_hash===previous&&hash(digest)&&(through!==0||previous_hash==='0'.repeat(64)),malformed);
    const partial=Object.hasOwn(carry,'window');
    if(partial){
      assert(shape(window,['from','to','rows'])&&window.from===from&&window.to===to&&
        Array.isArray(window.rows)&&window.rows.length===through-from+1&&through>=from,malformed);
    }else assert(through===from-1,'Continue immediately after the previous window.');
    const keys=plan.historyKeys(through);
    assert(keys.length&&object(values)&&Object.keys(values).length===keys.length&&
      keys.every(k=>Object.hasOwn(values,k)),malformed);
    const restored=Object.fromEntries(keys.map(k=>[k,unpack(values[k])]));
    if(plan.fields.some(f=>f.fixedReferences.length)){
      assert(hash(pins),malformed);
      state.stream.pins=pins;
    }else assert(!Object.hasOwn(carry,'pins'),malformed);
    if(partial){
      state.tables.blocks=new Vectors();
      for(let i=0;i<window.rows.length;i++){
        const pair=window.rows[i];
        assert(Array.isArray(pair)&&pair.length===2&&hash(pair[0]),malformed);
        recordBlock(state,{height:from+i,block_hash:pair[0]},unpack(pair[1]));
      }
      assert(window.rows.at(-1)[0]===block_hash&&
        (window.rows.length===1||window.rows.at(-2)[0]===previous_hash),malformed);
    }
    const {checksum:_,...body}=carry;
    assert(await carryDigest(body)===digest,'Damaged running field checkpoint. Recheck this window.');
    state.history={from:origin,through,hash:block_hash,fingerprint:plan.fingerprint,values:restored};
    state.head={height:through,block_hash};
    state.previousHash=previous_hash;
    state.next=through+1;
  }
  async function fieldCarry({revision,partial=false}){
    const s=job?.stream,h=job?.history;
    assert(s&&typeof partial==='boolean'&&job.revision===revision&&job.head&&job.next>job.from&&
      job.head.height===job.next-1&&h.through===job.head.height&&h.hash===job.head.block_hash&&
      hash(job.previousHash)&&job.count===job.next-job.from,'A complete checked block is required for this restart point.');
    assert(partial||job.next===job.to+1,'Finish the window or request a partial restart point.');
    await checkPins(job);
    const at={through:h.through,block_hash:h.hash,previous_hash:job.previousHash};
    const values=Object.fromEntries(Object.entries(h.values).map(([k,v])=>[k,pack(v)]));
    const body={...s.base,...at,values};
    if(s.pins)body.pins=s.pins;
    if(partial){
      const blocks=job.tables.blocks,results=blocks.values.get(s.base.field);
      const rows=blocks.parents.map((p,i)=>[p.block_hash,pack(results[i])]);
      body.window={from:job.from,to:job.to,rows};
    }
    return {...at,carry:{...body,checksum:await carryDigest(body)}};
  }
  function recordBlock(state,row,value){
    const key=state.stream.base.field;
    const entry=state.summary['blocks.'+key]??={known:0,empty:0,unknown:0};
    entry[value===null?'unknown':'known']++;
    add('blocks',{height:row.height,block_hash:row.block_hash,[key]:value},state);
  }

  let job;
  async function start({mode,recipe,book,columns,expected,from,to,revision,pins={},longRun,compact=false,checkpoint:saved,previous,stream,sourceFrom=stream?.origin??from}){
    job=undefined;
    assert(stream===undefined||mode==='fields'&&longRun===true&&object(stream),
      'Running field windows require a long run of saved fields.');
    assert(hash(revision)&&Number.isSafeInteger(from)&&from>=0&&Number.isSafeInteger(to)&&to>=0&&to<=2147483647&&
      (to>=from||mode==='state'&&saved&&to+1===from),'Invalid saved range.');
    const limit=longRun===true?1048576:512;
    assert(to-(mode==='state'?0:from)<limit,'This calculation exceeds the '+limit+' block limit. Choose a shorter range.');
    assert(!saved||mode==='state','Only state calculations can resume a checkpoint.');
    assert(Number.isSafeInteger(sourceFrom)&&sourceFrom>=0&&sourceFrom<=from,'Invalid saved source boundary.');
    const state={mode,recipe,book,revision,pins,compact,sourceFrom,from,to,next:from,tables:{},count:0,size:0,summary:{}};
    if(mode==='fields'){
      assert(!stream||!book.child,'Child results require regular field windows.');
      const plan=book.child?host.GatewayExpressions.childPlan(book.child,columns,book.external):
        host.GatewayExpressions.compile({...book,columns});
      assert(expected===plan.fingerprint,'Recipe changed before execution.');
      assert(plan.fields.length>0,'Add a formula to the recipe first.');
      if(!stream){
        const problem=rangeIssue(mode,plan.fields,from,to);
        assert(!problem,problem);
      }
      if(book.collect!==undefined){
        const target=plan.fields.find(f=>f.fingerprint===book.collect);
        assert(!book.child&&target,'Invalid selected output field.');
        state.collect=target;
      }
      state.plan=plan;
      if(book.child){
        // No matches is still a completed scan with typed, empty columns.
        const table=state.tables[book.child.parent]=new Vectors();
        for(const key of ['occurrence','transaction_ordinal',...plan.fields.map(f=>f.name)])table.values.set(key,[]);
        for(const {name,scope} of plan.fields)state.summary[scope+'.'+name]={known:0,empty:0,unknown:0};
      }
      state.children=plan.fields.flatMap(f=>f.children);
      if(host.GatewayExpressions.historyFrom(plan.fields)!=null)state.history={};
      if(stream){
        await restoreField(state,stream);
        // Amounts need transaction bytes. Only compute the extra witness
        // digests when a dependency reads them or their own field needs
        // its usual native check. Fixed references are checked in pin().
        const witness=host.GatewayBitcoinFormulas.find('transactions','wtxid');
        state.needsWitness=plan.fields.some(f=>f.references.includes('parent_tx.wtxid')||
          f.scope==='transactions'&&(f.source===witness?.source||f.references.includes('wtxid')));
      }
      state.columns=plan.book?.columns||columns;
      state.hash=host.GatewayExpressions.compile({columns:{},formulas:[{scope:'transactions',source:'digest = REVERSE_BYTES(HASH256(raw_hex))'}]});
    }else if(mode==='state'){
      const problem=rangeIssue(mode,null,0,to);
      assert(!problem,problem);
      const bounds=longRun===true?resultLimits:undefined;
      if(saved){
        const restore=await reopen(saved,revision,previous);
        state.next=restore.head.height+1;
        assert((from===0||from===state.next)&&to>=restore.head.height,'Resume at the block immediately following the checkpoint.');
        state.from=0;
        state.head=restore.head;
        state.engine=host.GatewayTableState.create(recipe,restore,bounds);
      }else{
        assert(from===0,'Complete history from Genesis is required for this state.');
        state.engine=host.GatewayTableState.create(recipe,undefined,bounds);
      }
    }else if(mode==='project'){
      state.ruleRevision=host.GatewayExpressions.stateRevision(recipe);
      state.projection=recipe.mark?'marks':recipe.distribution?'distribution':'payments';
      state.tables[state.projection]=[];
    }else if(mode==='match'){
      state.engine=host.GatewayTableMatch.create(recipe);
      state.ruleRevision=state.engine.revision;
      state.tables.records=[];
    }else throw Error('Choose an indexing method.');
    job=state;
    return {revision,next:state.next};
  }
  // Keep each calculated field as its own vector. Most rows in a sibling
  // group share the same block and transaction identity. Store an identity
  // span once, then expand only the rows being inspected.
  class Vectors {
    constructor(){
      this.values=new Map();
      this.parents=[];this.length=0;
    }
    push(row,state){
      const last=this.parents.at(-1);
      if(!last||row.block_hash!==last.block_hash||row.txid!==last.txid||row.tx_index!==last.tx_index){
        this.parents.push({start:this.length,height:row.height,block_hash:row.block_hash,txid:row.txid,tx_index:row.tx_index});
        state.size+=160;
      }
      for(const [key,value] of Object.entries(row)){
        if(key==='block_hash'||key==='txid'||key==='height'||key==='tx_index')continue;
        if(!this.values.has(key))this.values.set(key,[]);
        this.values.get(key)[this.length]=value;
        state.size+=typeof value==='string'?value.length*2+8:typeof value==='bigint'?16:8;
      }
      this.length++;
    }
    toJSON(){
      return {layout:'columns',length:this.length,parents:this.parents,fields:Object.fromEntries(this.values)};
    }
    read(i){
      let lo=0,hi=this.parents.length;
      while(lo+1<hi){
        const mid=(lo+hi)>>>1;
        if(this.parents[mid].start<=i)lo=mid;else hi=mid;
      }
      const {height,block_hash,txid,tx_index}=this.parents[lo];
      const row={height,block_hash};
      if(tx_index!=null)Object.assign(row,{tx_index,txid});
      for(const [key,col] of this.values)if(col[i]!==undefined)row[key]=col[i];
      return row;
    }
    page(offset,limit,search){
      const rows=[];
      let total=search?0:this.length;
      for(let i=search?0:offset;i<this.length&&(search||rows.length<limit);i++){
        const row=this.read(i);
        if(search){
          if(!Object.values(row).some(v=>v!=null&&String(v)===search))continue;
          if(total++<offset||rows.length>=limit)continue;
        }
        rows.push(row);
      }
      return {total,rows};
    }
  }
  // Only scanner-owned capacity errors can cause an automatic retry.
  // The failing block has not been committed. Re-run its complete prefix.
  function capacity(state,message,height){
    const error=Error(message);
    if(state?.book?.child)error.childCapacity={height};
    throw error;
  }
  function add(name,row,state=job){
    const table=state.tables[name]??=[];
    if(table instanceof Vectors)table.push(row,state);
    else{state.size+=text(row).length;table.push(row);}
    if(++state.count>resultLimits.rows||state.size>resultLimits.bytes)capacity(state,'Calculation is too large for this preview. Select fewer fields or a smaller range.',state.next);
  }
  // One cursor per block (or preview). Preserve transaction ordinals across
  // parent batches, including empty stacks and zero-count rows.
  async function expand(plan,frames,parents,cursor,execute,emit){
    const {book,counts,counter,values}=plan,scope=book.config.child.parent;
    const evaluate=(config,engine,rows)=>config.external.length?execute({book:config,scope,rows}):
      rows.map(({data,refs,...ctx})=>engine.evaluate(scope,data,{...ctx,resolve:k=>refs?.[k]}));
    const inputs=new Set(values.fields.flatMap(f=>f.references));
    let children=[],coordinates=[];
    async function flush(){
      if(!children.length)return;
      const results=await evaluate(book.config,values,children);
      results.forEach((result,i)=>emit(coordinates[i],result));
      children=[];coordinates=[];
    }
    const sizes=await evaluate(counter,counts,frames);
    for(const [i,parent] of parents.entries()){
      const n=sizes[i]['Child count'];
      assert(n!=null,'Child count unavailable. Check the parent data and count expression.');
      if(cursor.scan&&typeof n==='bigint'&&n>BigInt(cursor.remaining))
        capacity(job,'Child count exceeds the remaining row limit.',job.next);
      assert(typeof n==='bigint'&&n>=0n&&n<=BigInt(cursor.remaining),
        'Child count must be a nonnegative integer within the remaining row limit.');
      cursor.remaining-=Number(n);
      if(cursor.seen&&(parent.tx_index!==cursor.tx||parent.height!==cursor.height))cursor.ordinal=0;
      cursor.seen=true;cursor.tx=parent.tx_index;cursor.height=parent.height;
      if(!n)continue;
      const data=Object.fromEntries(Object.entries(frames[i].data).filter(([key])=>inputs.has(key)));
      for(let occurrence=0;occurrence<Number(n);occurrence++){
        const extra={occurrence,transaction_ordinal:cursor.ordinal++};
        coordinates.push({parent,extra});
        children.push({...frames[i],data:{...data,...extra}});
        if(children.length===100)await flush();
      }
    }
    await flush();
  }
  async function childPreview({recipe,columns,rows,transactionOrdinal=0},external,execute){
    assert(Array.isArray(rows)&&rows.length<=4096&&Number.isSafeInteger(transactionOrdinal)&&
      transactionOrdinal>=0&&transactionOrdinal<=Number.MAX_SAFE_INTEGER-4096,'Invalid child preview range.');
    const plan=host.GatewayExpressions.childPlan(recipe,columns,external);
    const cursor={ordinal:transactionOrdinal,remaining:4096},output=[];
    let size=0;
    for(let i=0;i<rows.length;i+=100){
      const batch=rows.slice(i,i+100);
      await expand(plan,batch,batch.map(r=>r.data),cursor,execute,({parent,extra},values)=>{
        const row={...identity(parent),...extra};
        for(const {name} of plan.fields)row[name]=values[name];
        size+=text(row).length*2;
        assert(size<=resultLimits.bytes,'Preview too large. Choose fewer parent rows.');
        output.push(row);
      });
    }
    return {book:plan.book,rows:output};
  }
  async function runFormulas(block,parts,execute,saved){
    const {book,columns,plan,hash}=job,fields=fill(block,parts);
    if(saved){
      const {scope,keys,rows,only}=saved;
      assert(job.compact&&job.collect&&job.collect.scope===scope&&!job.stream&&!book.child&&Array.isArray(rows),
        'The saved field belongs to a different table.');
      if(only&&scope!=='blocks')fields[scope]=rows.map(({pos})=>({height:block.height,block_hash:block.block_hash,
        ...Object.fromEntries(keys.map((key,k)=>[key,pos[k]]))}));
      const defs=plan.fields.filter(f=>f.scope===scope&&f!==job.collect&&job.collect.references.includes(f.name.toLowerCase()));
      assert(rows.length===fields[scope].length&&defs.length,'Saved field row counts differ.');
      for(const [i,r] of rows.entries()){
        const entry=fields[scope][i];
        assert(keys.every((key,k)=>r.pos[k]===entry[key])&&defs.every(f=>Object.hasOwn(r.values,f.fingerprint)),
          'Saved field positions differ.');
        entry.saved=Object.fromEntries(defs.map(f=>[f.fingerprint,unpack(r.values[f.fingerprint])]));
      }
    }
    const ids=fields.transactions;
    if(!job.stream||job.needsWitness)for(const tx of ids)if(tx.raw_hex){
      tx.wtxid=hash.evaluate('transactions',{raw_hex:tx.raw_hex}).digest;
    }
    // Finish the original transactions before a block formula reads them.
    const summaries=[],children=job.children;
    // Do not publish the prefix until every dependency of this block has
    // passed the same checks as an ordinary Table calculation.
    const history=job.stream?{...job.history}:job.history;
    let selected;
    const levels=Object.keys(positions);
    if(children.length){
      assert(ids.length&&ids.length===block.transaction_count,'A block aggregate needs all transactions.');
      [levels[0],levels[1]]=['transactions','blocks'];
    }
    for(const scope of levels){
      const defs=plan.fields.filter(f=>f.scope===scope);
      if(!defs.length)continue;
      const list=fields[scope],cursor={ordinal:0,remaining:resultLimits.rows-job.count,scan:true};
      const emit=!job.collect||job.collect.scope===scope;
      if(emit&&(!job.stream||scope==='blocks'))job.tables[scope]??=new Vectors();
      const keys=new Set(defs.flatMap(f=>f.references)),sources=columns[scope].filter(k=>keys.has(k));
      for(let i=0;i<list.length;i+=100){
        const elements=list.slice(i,i+100);
        const rows=elements.map(row=>{
          const refs=scope==='blocks'&&children.length?
            host.GatewayExpressions.transactionValues(children,ids,summaries,block.transaction_count):{};
          for(const key of keys){
            const parent=host.GatewayBitcoinFormulas.parentValue(key,{block,tx:ids[row.tx_index]});
            if(parent!==undefined)refs[key]=parent;
            else if(Object.hasOwn(job.pins,key))refs[key]=job.pins[key];
          }
          return {position:row[positions[scope]],ordered:row.ordered,refs,
            ...(saved&&row.saved?{saved:row.saved,only:job.collect.fingerprint}:{}),
            ...(scope==='blocks'&&history?{history,blockHash:block.block_hash,previousHash:block.previous_hash}:{}),
            data:Object.fromEntries(sources.map(k=>[k,row[k]??null]))};
        });
        if(book.child){
          await expand(plan,rows,elements,cursor,execute,({parent,extra},values)=>{
            const result={...identity(parent),...extra};
            for(const {name} of defs){
              assert(!Object.hasOwn(result,name),'Rename conflicting child field '+name+'.');
              result[name]=values[name];
              const entry=job.summary[scope+'.'+name]??={known:0,empty:0,unknown:0};
              entry[values[name]==null?'unknown':'known']++;
            }
            add(scope,result);
          });
          continue;
        }
        const computed=book.external.length?await execute({book,scope,rows,cellErrors:false}):
          rows.map(({data,refs,...context})=>plan.evaluate(scope,data,{...context,resolve:k=>refs[k]}));
        if(scope==='transactions'&&children.length)summaries.push(...computed);
        if(scope==='blocks'&&history)assert(history.through===block.height,'Incomplete block history.');
        for(const [j,values] of computed.entries()){
          const row=elements[j],result=identity(row);
          for(const def of defs){
            if(saved&&def!==job.collect)continue;
            const val=values[def.name];
            const native=host.GatewayBitcoinFormulas.definitions.find(f=>f.scope===scope&&f.source===def.source);
            if(native&&row[native.key]!=null){
              const actual=row[native.key];
              assert(val===(typeof actual==='number'?BigInt(actual):actual),
                def.name+' disagrees with the saved source at block '+block.height+', row '+rows[j].position+'.');
            }
            if(job.collect&&def!==job.collect)continue;
            const label=def.name;
            if(!native||!Object.hasOwn(result,native.key)){
              assert(!Object.hasOwn(result,label),'Field conflicts with a position. Rename '+label+'.');
              result[label]=val;
            }
            if(job.stream){
              if(scope==='blocks'&&label===job.stream.base.field)selected=val;
              continue;
            }
            const name=scope+'.'+label;
            const optional=native&&((scope==='script'&&['error','data_length','data_offset'].includes(native.key))||
              scope==='blocks'&&row.transaction_count==null&&['count_offset','count_length','length'].includes(native.key));
            job.summary[name]??={known:0,empty:0,unknown:0};
            job.summary[name][val!=null?'known':optional?'empty':'unknown']++;
          }
          if(!job.stream&&emit)add(scope,result);
        }
      }
    }
    if(job.stream){
      assert(selected!==undefined,'The selected block field is missing.');
      recordBlock(job,block,selected);
      job.history=history;
    }
  }
  function pin({header,selected,parts,revision,refs}){
    assert(job?.mode==='fields'&&(job.stream?!job.stream.started:job.next===job.from)&&!job.complete&&revision===job.revision&&
      Number.isSafeInteger(header.height)&&header.height>=job.sourceFrom&&header.height<=(job.stream?.base.end??job.to)&&hash(selected)&&selected===header.block_hash,
      'Fixed value has an invalid block or revision.');
    const block=group(header,parts);
    fill(block,parts);
    assert(refs.length<=16,'Too many fixed references.');
    for(const ref of refs){
      const m=host.GatewayBitcoinFormulas.fixed.exec(ref);
      assert(m&&(m[1].length===64?m[1]===block.block_hash:Number(m[1])===block.height),
        'Fixed reference points to a different block.');
      const [, ,tx,kind,index,key]=m;
      const parent=tx==null?block:block.transactions[Number(tx)];
      const row=kind?parent?.[kind+'s']?.[Number(index)]:parent;
      if(row&&tx!=null&&!kind&&key==='wtxid'&&row.raw_hex)
        row.wtxid=job.hash.evaluate('transactions',{raw_hex:row.raw_hex}).digest;
      assert(row&&Object.hasOwn(row,key)&&row[key]!=null,'Fixed reference '+ref+' is unavailable in the indexed rows.');
      job.pins[ref]=row[key];
    }
    return {height:block.height};
  }
  async function feed({header,selected,parts,revision,saved},execute){
    assert(job&&!job.complete&&revision===job.revision,'The source revision changed.');
    assert(header.height===job.next&&header.height<=job.to&&hash(selected)&&header.block_hash===selected,
      'Missing or stale block at height '+job.next+'.');
    if(job.head)assert(header.previous_hash===job.head.block_hash,'Disconnected block '+job.next+'.');
    if(job.stream){
      assert(hash(header.previous_hash)&&(header.height!==0||header.previous_hash==='0'.repeat(64))&&
        (job.stream.parent===undefined||job.head||job.stream.parent===header.previous_hash),
        'The running field parent block changed.');
      if(!job.stream.started)await checkPins(job);
    }
    if(job.mode==='match'){
      const result=job.engine.apply({...header,...parts});
      assert(result.state==='ready'||result.state==='partial',result.message||'Incomplete match input.');
      for(const row of result.rows)add('records',row);
      if(result.state==='partial'){job.partial=true;job.note=result.message;}
    }else{
      const block=group(header,parts);
      if(job.mode==='fields')await runFormulas(block,parts,execute,saved);
      else if(job.mode==='project'){
        for(const row of host.GatewayTableState.project(job.recipe,block,selected).rows)add(job.projection,row);
      }else job.engine.apply(block,selected);
    }
    job.head={height:header.height,block_hash:selected};
    if(job.stream)job.previousHash=header.previous_hash;
    job.next++;
    return {through:header.height};
  }
  // Keep message overhead bounded for fast header-only formulas. Use the
  // exact same per-block checks and history transitions as a dense block.
  async function feedHeaders({revision,blocks},execute){
    assert(job?.stream&&job.revision===revision&&!job.book.external.length&&
      Array.isArray(blocks)&&blocks.length&&blocks.length<=64&&
      blocks.every(b=>object(b?.parts)&&!Object.keys(b.parts).length),
      'Invalid header batch for this running field.');
    let last;
    for(const b of blocks)last=await feed(b,execute);
    return last;
  }
  async function finish(){
    assert(job&&job.next===job.to+1,'Incomplete history.');
    if(job.stream){
      assert(job.count===job.to-job.from+1&&job.history.through===job.to,'Incomplete running field window.');
      await checkPins(job);
    }
    if(job.mode==='state'){
      const at=job.engine.head();
      assert(at.block_hash===job.head.block_hash&&at.height===job.head.height,'Unverified state anchor.');
      job.head=at;
      for(const key of job.engine.tables())job.tables[key]=job.engine.entries(key,at);
    }
    // Include non-workbook rules in the replayed bytes, even with zero rows.
    if(job.ruleRevision)job.head.recipe_revision=job.ruleRevision;
    job.complete=true;
    return {head:job.head,revision:job.revision,summary:job.summary,partial:!!job.partial,note:job.note,
      tables:Object.fromEntries(Object.entries(job.tables).map(([name,rows])=>[name,rows.length]))};
  }
  function selection(values,table,from,to,offset,limit,revision){
    assert(Number.isSafeInteger(from)&&Number.isSafeInteger(to)&&from<=to&&from>=job.from&&to<=job.to,'Invalid export range.');
    const vector=values instanceof Vectors;
    // Cache just the positions matching the selected range, not the expanded
    // records. Each new job gets its own cache and revision.
    const prior=job.selection;
    if(!prior||prior.table!==table||prior.from!==from||prior.to!==to){
      const positions=[];
      if(vector){
        for(let i=0;i<values.parents.length;i++){
          const p=values.parents[i];
          if(p.height<from||p.height>to)continue;
          const end=values.parents[i+1]?.start??values.length;
          for(let j=p.start;j<end;j++)positions.push(j);
        }
      }else{
        for(const [i,row] of values.entries()){
          assert(Number.isSafeInteger(row.height),'A result is missing its block position. Export a snapshot instead.');
          if(row.height>=from&&row.height<=to)positions.push(i);
        }
      }
      job.selection={table,from,to,positions};
    }
    const ids=job.selection.positions;
    return {revision,total:ids.length,rows:ids.slice(offset,offset+limit).map(i=>vector?values.read(i):values[i])};
  }
  function result({table,offset=0,limit=10,search='',kind='rows',revision,from,to}){
    assert(job?.complete&&job.revision===revision&&Object.hasOwn(job.tables,table),'Check the saved range again.');
    assert(Number.isSafeInteger(offset)&&offset>=0&&Number.isSafeInteger(limit)&&limit>=1&&limit<=500,'Invalid result range.');
    let values=job.tables[table];
    assert(search.length<=256,'Search text too long.');
    if(from!==undefined||to!==undefined){
      assert(!job.partial,'Resolve the missing history before exporting results.');
      assert(kind==='rows'&&!search,'An export cannot be combined with a search.');
      return selection(values,table,from,to,offset,limit,revision);
    }
    if(values instanceof Vectors)return {...values.page(offset,limit,search),revision};
    if(kind==='forward'||kind==='reverse'){
      assert(job.mode==='state'&&job.tables.movements,'Choose a recipe with movements.');
      assert(/^\d{1,16}$/.test(search),'Enter a nonnegative unit number.');
      const target=job.trace;
      if(!target||target.search!==search||target.direction!==kind||target.limit!==limit)
        job.trace={search,direction:kind,limit,cursors:new Map([[0,null]])};
      assert(job.trace.cursors.has(offset),'Search changed. Start at the first record.');
      const page=job.engine.trace(search,job.head,{direction:kind,limit,cursor:job.trace.cursors.get(offset)});
      if(page.next_cursor)job.trace.cursors.set(offset+page.rows.length,page.next_cursor);
      return {rows:page.rows,total:offset+page.rows.length+(page.next_cursor?1:0),more:!!page.next_cursor,revision};
    }
    if(kind==='number'||kind==='position'){
      assert(job.mode==='state'&&job.tables.locations,'Choose a recipe with ranges.');
      const number=kind==='number';
      assert((number?/^\d{1,16}$/:/^\d{1,10}:\d{1,10}:\d{1,10}:\d{1,16}$/).test(search),
        number?'Enter a nonnegative unit number.':'Use height:transaction:output:offset.');
      const [h,t,o,n]=search.split(':');
      const match=number?job.engine.locate(search,job.head):job.engine.at([+h,+t,+o],n,job.head);
      values=match?[match]:[];
    }else if(search){
      values=values.filter(row=>Object.values(row).some(v=>v!=null&&String(v)===search));
    }
    return {total:values.length,rows:values.slice(offset,offset+limit),revision};
  }
  function snapshot(){
    assert(job?.complete&&!job.partial,'Resolve the missing history before saving results.');
    const values={tables:job.tables,head:job.head,summary:job.summary};
    const bytes=new TextEncoder().encode(JSON.stringify(values,(_,v)=>typeof v==='bigint'?{$integer:v.toString()}:v));
    if(bytes.length>55*1024*1024)capacity(job,'Select a shorter result range to save.',null);
    return bytes;
  }
  async function request(data,execute){
    if((data.action==='scan:finish'||data.action==='scan:snapshot'||data.action==='scan:resultHash')&&data.revision!==undefined)
      assert(data.revision===job?.revision,'The source revision changed.');
    switch(data.action){
      case 'scan:start':return start(data);
      case 'scan:carry':return fieldCarry(data);
      case 'scan:checkpoint':return checkpoint(data.revision);
      case 'scan:pins':return pin(data);
      case 'scan:block':return feed(data,execute);
      case 'scan:headers':return feedHeaders(data,execute);
      case 'scan:finish':return finish();
      case 'scan:page':return result(data);
      case 'scan:snapshot':return snapshot();
      case 'scan:resultHash':return checksum(snapshot());
      default:throw Error('Unknown scan request.');
    }
  }
  host.GatewayTableScan={request,childPreview};
})(typeof window==='undefined'?globalThis:window);
