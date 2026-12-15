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
  const identity=row=>Object.fromEntries(positionKeys.filter(key=>Object.hasOwn(row,key)).map(key=>[key,row[key]]));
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
      tx.marker=tx.has_witness?0:null;
      tx.flag=tx.has_witness?1:null;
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
  async function checksum(bytes){
    assert(host.crypto?.subtle,'This browser cannot verify saved state checkpoints.');
    const digest=new Uint8Array(await host.crypto.subtle.digest('SHA-256',bytes));
    return Array.from(digest,b=>b.toString(16).padStart(2,'0')).join('');
  }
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

  let job;
  async function start({mode,recipe,book,columns,expected,from,to,revision,pins={},longRun,checkpoint:saved,previous,sourceFrom=from}){
    job=undefined;
    assert(hash(revision)&&Number.isSafeInteger(from)&&from>=0&&Number.isSafeInteger(to)&&to>=0&&to<=2147483647&&
      (to>=from||mode==='state'&&saved&&to+1===from),'Invalid saved range.');
    const limit=longRun===true?1048576:512;
    assert(to-(mode==='state'?0:from)<limit,'This calculation exceeds the '+limit+' block limit. Choose a shorter range.');
    assert(!saved||mode==='state','Only state calculations can resume a checkpoint.');
    assert(Number.isSafeInteger(sourceFrom)&&sourceFrom>=0&&sourceFrom<=from,'Invalid saved source boundary.');
    const state={mode,recipe,book,revision,pins,sourceFrom,from,to,next:from,tables:{},count:0,size:0,summary:{}};
    if(mode==='fields'){
      const plan=host.GatewayExpressions.compile({...book,columns});
      assert(expected===plan.fingerprint,'Recipe changed before execution.');
      assert(plan.fields.length>0,'Add a formula to the recipe first.');
      const problem=rangeIssue(mode,plan.fields,from,to);
      assert(!problem,problem);
      state.plan=plan;
      state.children=plan.fields.flatMap(f=>f.children);
      if(host.GatewayExpressions.historyFrom(plan.fields)!=null)state.history={};
      state.columns=columns;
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
    push(row){
      const last=this.parents.at(-1);
      if(!last||row.block_hash!==last.block_hash||row.txid!==last.txid||row.tx_index!==last.tx_index){
        this.parents.push({start:this.length,height:row.height,block_hash:row.block_hash,txid:row.txid,tx_index:row.tx_index});
        job.size+=160;
      }
      for(const [key,value] of Object.entries(row)){
        if(key==='block_hash'||key==='txid'||key==='height'||key==='tx_index')continue;
        if(!this.values.has(key))this.values.set(key,[]);
        this.values.get(key)[this.length]=value;
        job.size+=typeof value==='string'?value.length*2+8:typeof value==='bigint'?16:8;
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
  function add(name,row){
    const table=job.tables[name]??=[];
    if(!(table instanceof Vectors))job.size+=text(row).length;
    table.push(row);
    assert(++job.count<=resultLimits.rows&&job.size<=resultLimits.bytes,'Calculation is too large for this preview. Select fewer fields or a smaller range.');
  }
  async function runFormulas(block,parts,execute){
    const {book,columns,plan,hash}=job,fields=fill(block,parts);
    const ids=fields.transactions;
    for(const tx of ids)if(tx.raw_hex){
      tx.wtxid=hash.evaluate('transactions',{raw_hex:tx.raw_hex}).digest;
    }
    // Finish the original transactions before a block formula reads them.
    const summaries=[],children=job.children;
    const levels=Object.keys(positions);
    if(children.length){
      assert(ids.length&&ids.length===block.transaction_count,'A block aggregate needs all transactions.');
      [levels[0],levels[1]]=['transactions','blocks'];
    }
    for(const scope of levels){
      const defs=plan.fields.filter(f=>f.scope===scope);
      if(!defs.length)continue;
      const list=fields[scope];
      job.tables[scope]??=new Vectors();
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
            ...(scope==='blocks'&&job.history?{history:job.history,blockHash:block.block_hash,previousHash:block.previous_hash}:{}),
            data:Object.fromEntries(sources.map(k=>[k,row[k]??null]))};
        });
        const computed=book.external.length?await execute({book,scope,rows,cellErrors:false}):
          rows.map(({data,refs,...context})=>plan.evaluate(scope,data,{...context,resolve:k=>refs[k]}));
        if(scope==='transactions'&&children.length)summaries.push(...computed);
        if(scope==='blocks'&&job.history)assert(job.history.through===block.height,'Incomplete block history.');
        for(const [j,values] of computed.entries()){
          const row=elements[j],result=identity(row);
          for(const def of defs){
            const val=values[def.name];
            const native=host.GatewayBitcoinFormulas.definitions.find(f=>f.scope===scope&&f.source===def.source);
            if(native&&row[native.key]!=null){
              const actual=row[native.key];
              assert(val===(typeof actual==='number'?BigInt(actual):actual),
                def.name+' disagrees with the saved source at block '+block.height+', row '+rows[j].position+'.');
            }
            const label=def.name;
            if(!native||!Object.hasOwn(result,native.key)){
              assert(!Object.hasOwn(result,label),'Field conflicts with a position. Rename '+label+'.');
              result[label]=val;
            }
            const name=scope+'.'+label;
            const optional=native&&((scope==='script'&&['error','data_length','data_offset'].includes(native.key))||
              scope==='blocks'&&row.transaction_count==null&&['count_offset','count_length','length'].includes(native.key));
            job.summary[name]??={known:0,empty:0,unknown:0};
            job.summary[name][val!=null?'known':optional?'empty':'unknown']++;
          }
          add(scope,result);
        }
      }
    }
  }
  function pin({header,selected,parts,revision,refs}){
    assert(job?.mode==='fields'&&job.next===job.from&&!job.complete&&revision===job.revision&&
      Number.isSafeInteger(header.height)&&header.height>=job.sourceFrom&&header.height<=job.to&&hash(selected)&&selected===header.block_hash,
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
  async function feed({header,selected,parts,revision},execute){
    assert(job&&!job.complete&&revision===job.revision,'The source revision changed.');
    assert(header.height===job.next&&header.height<=job.to&&hash(selected)&&header.block_hash===selected,
      'Missing or stale block at height '+job.next+'.');
    if(job.head)assert(header.previous_hash===job.head.block_hash,'Disconnected block '+job.next+'.');
    if(job.mode==='match'){
      const result=job.engine.apply({...header,...parts});
      assert(result.state==='ready'||result.state==='partial',result.message||'Incomplete match input.');
      for(const row of result.rows)add('records',row);
      if(result.state==='partial'){job.partial=true;job.note=result.message;}
    }else{
      const block=group(header,parts);
      if(job.mode==='fields')await runFormulas(block,parts,execute);
      else if(job.mode==='project'){
        for(const row of host.GatewayTableState.project(job.recipe,block,selected).rows)add(job.projection,row);
      }else job.engine.apply(block,selected);
    }
    job.head={height:header.height,block_hash:selected};
    job.next++;
    return {through:header.height};
  }
  function finish(){
    assert(job&&job.next===job.to+1,'Incomplete history.');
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
    assert(bytes.length<=55*1024*1024,'Select a shorter result range to save.');
    return bytes;
  }
  async function request(data,execute){
    if((data.action==='scan:finish'||data.action==='scan:snapshot'||data.action==='scan:resultHash')&&data.revision!==undefined)
      assert(data.revision===job?.revision,'The source revision changed.');
    switch(data.action){
      case 'scan:start':return start(data);
      case 'scan:checkpoint':return checkpoint(data.revision);
      case 'scan:pins':return pin(data);
      case 'scan:block':return feed(data,execute);
      case 'scan:finish':return finish();
      case 'scan:page':return result(data);
      case 'scan:snapshot':return snapshot();
      case 'scan:resultHash':return checksum(snapshot());
      default:throw Error('Unknown scan request.');
    }
  }
  host.GatewayTableScan={request};
})(typeof window==='undefined'?globalThis:window);
