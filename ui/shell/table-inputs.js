'use strict';
// A formula's read set is separate from its saved result. The header receipt
// pins the chain. Any other reads are local unless the job grants peer access.
(function(host){
  const column=k=>!!host.GatewayTableSegments?.isColumn?.(k);
  const has=(keys,scope)=>host.GatewayTableSegments.hasScope(keys,scope);
  const pin=({id,revision,live})=>live?{id,revision,live:true}:{id,revision};
  function needs(book,fields){
    if(!book?.fields||fields.includes('block')||fields.includes('operations')||book.config?.child)return null;
    const keys=new Set();
    for(const f of book.fields){
      if(f.children?.length)return null;
      for(const ref of f.references){
        if(book.fields.some(d=>d.scope===f.scope&&d.name.toLowerCase()===ref))continue;
        if(ref.startsWith('block.'))return null;
        const scope=ref.startsWith('parent_tx.')?'transactions':ref.startsWith('parent_block.')?'blocks':f.scope;
        const key=ref.replace(/^parent_(tx|block)\./,'');
        if(['height','block_hash','tx_index','input_index','output_index','item_index'].includes(key))continue;
        if(scope==='blocks'&&['count_offset','count_length','transaction_count'].includes(key)){
          keys.add('blocks.transaction_count');continue;
        }
        if(scope==='blocks'&&!['length','body_end'].includes(key))continue;
        const name=key==='txid'?'transactions.txid':scope+'.'+key;
        if(!column(name))return null;
        keys.add(name);
      }
    }
    return [...keys];
  }
  function supplies(s,key){
    return s.fields.includes(key)||key==='blocks.transaction_count'||
      key==='transactions.input_count'&&has(s.fields,'inputs')||
      key==='transactions.output_count'&&has(s.fields,'outputs')||
      key==='inputs.item_count'&&has(s.fields,'witnesses');
  }
  function planner(book,fields,sources){
    const keys=needs(book,fields);
    const available=keys&&sources.filter(s=>s.id&&!s.owner&&s.state==='ready'&&s.verified_through===s.to&&s.fields.some(column));
    // An ordered field alone (e.g. POSITION) still needs the parent counts.
    const scopes=['witnesses','inputs','outputs','transactions'].filter(k=>fields.includes(k));
    const countOnly=book.fields.every(f=>f.scope==='blocks'&&!f.children?.length);
    function select(height){
      if(!available?.length)return null;
      const candidates=available.filter(s=>s.from<=height&&s.to>=height);
      const pins=new Set(),columns=keys.slice();
      for(const key of columns){
        const chosen=[...pins].find(s=>supplies(s,key))||candidates.find(s=>supplies(s,key));
        if(!chosen)return null;
        pins.add(chosen);
      }
      if(!countOnly)for(const scope of scopes){
        if(has(columns,scope))continue;
        const pick=s=>s.fields.find(k=>column(k)&&!k.startsWith('script.')&&has([k],scope));
        const chosen=[...pins].find(pick)||candidates.find(pick);
        if(!chosen)return null;
        columns.push(pick(chosen));pins.add(chosen);
      }
      return pins.size?{columns,sources:[...pins].map(pin),countOnly}:null;
    }
    function ranges(){
      if(!available?.length)return [];
      const points=[...new Set(available.flatMap(s=>[s.from,s.to+1]))].sort((a,b)=>a-b);
      return points.slice(0,-1).flatMap((from,i)=>select(from)?[{from,to:points[i+1]-1}]:[]);
    }
    return {select,ranges};
  }
  async function batch(source,at,max,parts,signal,request,validate){
    const {plan,acquire}=source.inputs;
    const match=plan.select(at);
    const options=match?{columns:match.columns,sources:match.sources}:await acquire(at,max,signal);
    const limit=match?1:Math.min(max,options.limit??max);
    const query={...pin(source),height:at,fields:source.fields,parts:match?.countOnly?[]:parts,...options,limit};
    const read=async data=>{
      const response=await request('/api/v1/table/inputs',{},signal,{method:'POST',
        headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
      return validate(await response.json(),source);
    };
    try{return (await read(query)).blocks;}
    catch(e){
      if(e.status!==413||!parts.length)throw e;
      const [b]=(await read({...query,parts:[],limit:1})).blocks;
      for(const page of parts){
        const rows=b.parts[page]=[];
        let total;
        do{
          const result=await read({...query,limit:1,page,offset:rows.length});
          if(total===undefined)total=result.total;
          if(!Number.isSafeInteger(total)||total<0||total>180000||total!==result.total||
            !Array.isArray(result.rows)||rows.length+result.rows.length>total||
            (!result.rows.length&&total!==rows.length))throw Error('Incomplete input page for '+page+'.');
          rows.push(...result.rows);
        }while(rows.length<total);
      }
      return [b];
    }
  }
  // Reuse approved, same-level field definitions over an exact saved range.
  // Bind by the full isolated program, never by a display label. Do not
  // execute code or accept coordinates from the receipt without checking it.
  const coordinates={blocks:[],transactions:['tx_index'],inputs:['tx_index','input_index'],
    outputs:['tx_index','output_index'],witnesses:['tx_index','input_index','item_index']};
  const hash=v=>typeof v==='string'&&/^[0-9a-f]{64}$/.test(v);
  const ensure=ok=>{if(!ok)throw Error('A saved input changed or is incomplete. Recheck its source and row order.');};
  function dependencies(book,find){
    const target=book.fields.find(f=>f.fingerprint===book.config.collect),api=host.GatewayTableTrackJobs;
    if(!target||!api||!coordinates[target.scope]||book.config.child||
       book.fields.some(f=>f.scope!==target.scope||f.children?.length||f.historyFrom!=null))return;
    const scope=target.scope;
    const defs=book.fields.filter(f=>target.references.includes(f.name.toLowerCase()));
    if(!defs.length)return;
    const groups=defs.map(f=>{
      const selected=api.isolate({scope,source:f.source,fingerprint:f.fingerprint},book);
      return {f,items:find(selected)};
    });
    if(groups.some(g=>!g.items.length))return;
    const refs=target.references.filter(k=>!defs.some(d=>d.name.toLowerCase()===k));
    // Ordinal fields are present in the saved vectors already. A formula
    // with additional native inputs can join them against checked columns.
    const only=refs.every(k=>['height','block_hash',...coordinates[scope]].includes(k));
    const locals={...book,fields:[{...target,references:refs}]};
    const choice=at=>groups.map(g=>g.items.find(s=>s.from<=at&&s.to>=at));
    const points=[...new Set(groups.flatMap(g=>g.items.flatMap(s=>[s.from,s.to+1])))].sort((a,b)=>a-b);
    const ranges=points.slice(0,-1).flatMap((from,i)=>choice(from).every(Boolean)?[{from,to:points[i+1]-1}]:[]);
    if(!ranges.length)return;
    return {groups,scope,choice,only,locals,ranges,keys:coordinates[scope]};
  }
  function savedReader(deps,sources,fields){
    if(!deps)return;
    const {scope,keys,groups,choice,only,locals}=deps;
    const plan=planner(locals,fields,sources);
    const cache=new Map(),used=new Map();
    async function load(g,item,signal,request){
      if(cache.get(g)?.item===item)return cache.get(g);
      const path='/api/v1/table/'+(item.live?'live/':'')+'calculations';
      const v=await (await request(path,{id:item.id,revision:item.revision},signal)).json();
      ensure(v.id===item.id&&v.revision===item.revision&&v.state==='ready'&&v.values_hash===item.values_hash&&
        v.source_id===item.source_id&&v.source_revision===item.source_revision&&v.from===item.from&&v.to===item.to&&
        v.values?.head?.block_hash===item.block_hash&&v.values.head.height===item.to&&
        await host.GatewayTableRuns.sha(new TextEncoder().encode(JSON.stringify(v.values)))===item.values_hash);
      const table=v.values.tables?.[scope];
      const n=table?.length,parents=table?.parents,values=table?.fields?.[g.f.name];
      ensure(table?.layout==='columns'&&Number.isSafeInteger(n)&&n>=0&&Array.isArray(parents)&&
        parents.length<=n&&Array.isArray(values)&&values.length===n&&
        keys.slice(1).every(key=>Array.isArray(table.fields[key])&&table.fields[key].length===n)&&
        (!n||parents[0]?.start===0));
      const windows=new Map();
      let last;
      for(let i=0;i<parents.length;i++){
        const p=parents[i],end=parents[i+1]?.start??n;
        ensure(hash(p.block_hash)&&Number.isSafeInteger(p.start)&&p.start<end&&end<=n&&
          Number.isSafeInteger(p.height)&&p.height>=item.from&&p.height<=item.to&&
          (!last||last.height<=p.height)&&(!keys.length?p.tx_index==null&&end===p.start+1:
            Number.isSafeInteger(p.tx_index)&&p.tx_index>=0&&
            (!last||p.height!==last.height||p.tx_index>last.tx_index)));
        if(scope==='transactions')ensure(end===p.start+1);
        const spans=windows.get(p.height)||[];
        spans.push({p,end});windows.set(p.height,spans);last=p;
      }
      const result={item,windows,values,fields:table.fields};
      cache.set(g,result);used.set(item.id,item);
      return result;
    }
    async function attach(b,chosen,signal,request){
      const rows=[];
      for(const [j,g] of groups.entries()){
        const v=await load(g,chosen[j],signal,request);
        let index=0;
        for(const {p,end} of v.windows.get(b.height)||[]){
          ensure(p.block_hash===b.selected);
          for(let at=p.start;at<end;at++){
            const pos=keys.map(k=>k==='tx_index'?p.tx_index:v.fields[k][at]);
            ensure(pos.every(n=>Number.isSafeInteger(n)&&n>=0));
            const previous=rows[index-1]?.pos;
            if(scope==='transactions'||scope==='outputs'||scope==='inputs'){
              const next=pos.length===1?index:previous?.[0]===pos[0]?previous[1]+1:0;
              ensure(pos.at(-1)===next&&(pos.length===1||pos[0]===0&&!index||
                index>0&&pos[0]>=previous[0]&&pos[0]<=previous[0]+1));
            }
            if(scope==='witnesses'){
              const same=previous&&previous[0]===pos[0]&&previous[1]===pos[1];
              ensure(pos[2]===(same?previous[2]+1:0)&&(!previous||same||pos[0]>previous[0]||
                (pos[0]===previous[0]&&pos[1]>previous[1])));
            }
            if(j===0)rows.push({pos,values:{}});
            const row=rows[index++];
            ensure(row&&row.pos.every((n,i)=>n===pos[i]));
            row.values[g.f.fingerprint]=v.values[at];
          }
        }
        ensure(index===rows.length&&(index>0||scope==='witnesses')&&(scope!=='blocks'||index===1));
      }
      b.saved={scope,keys,rows,only};
    }
    async function recheck(signal,request){
      if(!used.size)return;
      for(const live of new Set([...used.values()].map(r=>!!r.live))){
        const path='/api/v1/table/'+(live?'live/':'')+'calculations';
        const list=(await (await request(path,{},signal)).json()).runs;
        for(const item of used.values())if(!!item.live===live)
          ensure(list.some(v=>v.id===item.id&&v.revision===item.revision&&v.values_hash===item.values_hash&&v.state==='ready'));
      }
    }
    return {only,plan,choice,attach,recheck};
  }
  // A manual replay runs without a Timeline job. Use the same saved input
  // planner, read only local material and recheck every pin at the boundary.
  async function local(book,fields,signal,load){
    const {runs}=await load('/api/v1/table/segments',signal);
    ensure(Array.isArray(runs));
    const sources=runs.map(host.GatewayTableSegments.validate).filter(s=>
      s.state==='ready'&&s.verified_through===s.to&&!s.owner);
    let deps;
    if(book.config?.collect&&host.GatewayTableTrackJobs){
      const {runs:results}=await load('/api/v1/table/calculations',signal);
      ensure(Array.isArray(results));
      deps=dependencies(book,selected=>results.filter(item=>item?.state==='ready'&&!item.live&&
        host.GatewayTableTrackJobs.matchesRecipe(item,selected)&&sources.some(s=>s.id===item.source_id&&
          s.revision===item.source_revision&&s.from<=item.from&&s.to>=item.to)));
    }
    return {plan:planner(book,fields,sources),saved:savedReader(deps,sources,fields),acquire:async()=>({})};
  }
  host.GatewayTableInputs={planner,batch,dependencies,savedReader,local};
})(typeof window==='undefined'?globalThis:window);
