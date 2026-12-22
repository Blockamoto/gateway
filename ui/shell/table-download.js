'use strict';
// Export the complete, original-order selection. Neither the current display
// page nor a search result can implicitly become an index or an export.
(function(host){
  const writer=host.GatewayTableExport;
  const names={header:'Headers',block:'Raw blocks',transactions:'Transactions',inputs:'Inputs',outputs:'Outputs',
    script_pubkey:'Locking scripts',script_sig:'Input scripts',value_sats:'Amounts',witnesses:'Witness items',operations:'Instructions'};
  const scopes=['header','block','transactions','inputs','outputs','witnesses','operations'];
  const good=state=>['ready','partial'].includes(state);
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<=2147483647;
  const parse=s=>/^(0|[1-9]\d{0,9})$/.test(s.trim())?Number(s):NaN;
  const fmt=n=>n.toLocaleString('en-US');
  const span=({from,to})=>fmt(from)+(to===from?'':'–'+fmt(to));
  const assert=(ok,msg)=>{if(!ok)throw Error(msg);};
  const stale='The saved data changed. Reopen the index and review the range.';
  const maximum='This selection exceeds the export limit. Use a smaller range.';
  const base='/api/v1/table/';
  async function request(key,params,signal){
    const res=await fetch(base+key+'?'+new URLSearchParams(params),{
      credentials:'same-origin',cache:'no-store',signal:AbortSignal.any([signal,AbortSignal.timeout(60000)])
    });
    const data=await res.json();
    assert(res.ok,data.error||'Could not check the saved data.');
    return data;
  }
  const includes=(fields,scope)=>fields.includes(scope)||!!host.GatewayTableSegments?.hasScope?.(fields,scope);
  function required(scope,fields){
    const optional={inputs:['script_sig'],outputs:['value_sats','script_pubkey']};
    return [scope,...(optional[scope]||[]).filter(k=>fields.includes(k))];
  }
  function missing(source,scope,from,to){
    const gaps=[];
    for(const key of required(scope,source.fields)){
      const spans=includes(source.fields,key)?source.field_coverage?.[key]??
        (key==='header'?[source]:source.coverage??(good(source.state)?[source]:[])):[];
      const gapsForKey=writer.coverage({from,to,spans});
      if(gapsForKey.length)gaps.push(names[key]+' · '+gapsForKey.slice(0,3).map(span).join(', ')+(gapsForKey.length>3?'…':''));
    }
    return gaps;
  }
  function bitcoinSource(data,scope){
    const {revision,from,to}=data;
    const segmented=!!data.id;
    const key=segmented?(data.live?'live':'segments'):'bitcoin-fields';
    const params=segmented?{id:data.id,revision}:{revision};
    const fields=data.fields||[];
    const last=segmented?data.verified_through:to;
    const usable=segmented?['ready','active','resume','blocked'].includes(data.state)&&last>=from:good(data.state);
    const check=async(signal,range)=>{
      const current=await request(key,segmented?{id:data.id}:params,signal);
      assert(current.revision===revision&&(segmented?current.id===data.id&&current.verified_through>=range.to&&
        ['ready','active','resume','blocked'].includes(current.state):good(current.state)),stale);
    };
    return {from,to:last,scope,revision,check,fields,kind:segmented?'Long run':'Bitcoin data',
      metadata:{stored_fields:fields,...(segmented?{source_id:data.id,live:!!data.live}:{}),
        checked_from:from,checked_through:last,coverage:data.coverage||[{from,to:last}],...(data.field_coverage?{field_coverage:data.field_coverage}:{})},
      scopes:scopes.map(k=>[k,names[k],!includes(fields,k)]),
      gaps:(s,a,b)=>missing(segmented?{fields,coverage:usable?[{from,to:last}]:[],from,to:last}:data,s,a,b),
      async rows({scope,from:a,to:b,signal,progress}){
        assert(usable,stale);
        const result=[];
        // Locate the first overlapping chunk without reading earlier runs.
        const chunkInfo=async chunk=>{
          const info=await request(key,{...params,chunk},signal);
          assert(info.revision===revision&&good(info.state)&&height(info.from)&&info.to>=info.from,stale);
          return info;
        };
        let i=0;
        if(segmented){
          let end=data.checked_segments;
          while(i<end){
            const mid=Math.floor((i+end)/2);
            const info=await chunkInfo(mid);
            if(info.to<a)i=mid+1;else end=mid;
          }
        }
        let start=a,bytes=0;
        while(start<=b){
          signal.throwIfAborted();
          const info=segmented?await chunkInfo(i):data;
          const stop=Math.min(b,info.to);
          assert(info.from<=start&&stop>=start&&!missing(info,scope,start,stop).length,'Missing indexed fields at block '+fmt(start)+'.');
          const query={...params,...(segmented?{chunk:i}:{}),scope,from:start,to:stop};
          const group=await writer.readPages({
            signal,maxRows:writer.limits.maxRows-result.length,
            onProgress:(n,total)=>progress('Reading '+span({from:start,to:stop})+' · '+fmt(n)+' of '+fmt(total)+' rows…'),
            page:async(offset,limit)=>{
              const page=await request(key,{...query,offset,limit},signal);
              assert(good(page.state)&&page.revision===revision,stale);
              return page;
            }
          });
          for(const row of group){
            assert(height(row.height)&&row.height>=start&&row.height<=stop&&
              (!result.length||result.at(-1).height<=row.height),'Unexpected block position in saved data.');
            if(segmented){bytes+=JSON.stringify(row).length;assert(bytes<=writer.limits.maxBytes,maximum);}
            result.push(row);
          }
          if(scope==='header'||scope==='block')assert(group.length===stop-start+1,'A block is missing from the export.');
          start=stop+1;i++;
        }
        return result;
      }};
  }

  // An export may include the parent coordinates as well as columns from
  // the selected level. Treat each level's layout independently. A raw block
  // or a saved calculation can also carry export-only properties.
  const resultScope=(mode,scope)=>'calculation:'+mode+':'+scope;
  // Build the row schema once for both the results grid and its file.
  // Hidden result columns stay in the grid's model so they can be restored.
  function baseColumns(scope,names,book={},mode){
    const tools=host.GatewayTableColumns,sheet=host.GatewayBitcoinSheet;
    const keys=[...new Set(names)];
    if(!tools||!sheet)return keys;
    if(mode&&mode!=='fields'){
      const priority=['height','tx_index','input_index','output_index','item_index','token_index','occurrence','status','start','length','offset','value_sats','destination'];
      return [...new Set([...priority.filter(k=>keys.includes(k)),...keys])];
    }
    const group=({header:'headers',block:'blocks',block_hash:'blocks',operations:'script'})[scope]||scope;
    if(!Object.hasOwn(sheet.grids,group))return keys;
    const hidden=book.hidden;
    const levels=new Map(),other=[];
    function put(level,k,name){
      if(!levels.has(level))levels.set(level,new Map());
      const byID=levels.get(level);
      if(!byID.has(k))byID.set(k,[]);
      byID.get(k).push(name);
    }
    const coordinates={height:'blocks',block_hash:'blocks',tx_index:'transactions',txid:'transactions',
      input_index:'inputs',output_index:'outputs',item_index:'witnesses',token_index:'script'};
    for(const key of keys){
      if(sheet.grids[group].includes(key)){put(group,key,key);continue;}
      if(Object.hasOwn(coordinates,key)){put(coordinates[key],key,key);continue;}
      if(group==='headers'&&sheet.grids.blocks.includes(key)){put('blocks',key,key);continue;}
      if(group==='blocks'&&sheet.grids.headers.includes(key)){put('headers',key,key);continue;}
      if(group==='inputs'&&key==='coinbase'){put('transactions',key,key);continue;}
      if(mode==='fields'){
        const field=book.fields?.find(f=>f.name===key&&f.scope===group);
        const native=field&&sheet.columns[group]?.find(k=>host.GatewayBitcoinFormulas?.find(group,k)?.source===field.source);
        if(native)put(group==='blocks'&&sheet.grids.headers.includes(native)?'headers':group,native,key);
        else put(group,'formula:'+key,key);
      }else other.push(key);
    }
    const result=[];
    for(const level of ['blocks','headers','transactions','inputs','outputs','witnesses','script']){
      const byID=levels.get(level);
      if(!byID)continue;
      const layout=sheet.layout[level];
      const order=[...sheet.grids[level]];
      const extras=[...byID.keys()].filter(k=>!order.includes(k));
      const slot=order.findIndex(k=>layout?.derived.includes(k));
      order.splice(slot<0?order.length:slot,0,...extras);
      const list=tools.fields(level,order.filter(k=>byID.has(k)),hidden);
      for(const k of list)result.push(...byID.get(k));
    }
    result.push(...other);
    return result;
  }
  function columns(scope,names,book={},mode){
    const keys=baseColumns(scope,names,book,mode);
    return mode&&host.GatewayTableColumns?host.GatewayTableColumns.visible(resultScope(mode,scope),keys):keys;
  }
  function mount({doc,dialog,id,node,button,message,markedRange,recipe}){
    const panel=dialog('Export range','export-dialog');
    const select=(name,label)=>id(node('select'),'export-'+name,label);
    const scope=select('scope','Rows'),format=select('format','Format');
    const add=(parent,v,title,disabled=false)=>{
      const item=node('option',title);item.value=v;item.disabled=disabled;parent.append(item);
    };
    add(format,'json','JSON');add(format,'csv','CSV');
    const input=(key,label)=>{
      const el=id(node('input'),'export-'+key,label);el.type='text';el.maxLength=10;el.inputMode='numeric';return el;
    };
    const from=input('from','From block'),to=input('to','Through block');
    const label=(s,field)=>{const n=node('label',null,'tf-index-bound');n.append(node('span',s),field);return n;};
    const title=node('strong'),bounds=node('div',null,'tf-export-fields');
    const start=label('From block',from),end=label('Through block',to);
    bounds.append(label('Rows',scope),label('Format',format),start,end);
    const info=node('p','','tf-description'),controls=node('div',null,'tf-actions');
    const marked=button('export-marks','Use Timeline range',()=>applyMarks());
    const all=button('export-all','Use saved range',()=>rangeOf(source.from,source.to));
    const note=id(node('div',null,'tf-status'),'export-status');
    note.setAttribute('role','status');
    const notify=(s='',bad=false)=>message(s,bad,note);
    const summary=node('details',null,'tf-help'),heading=node('summary'),keys=node('p',null,'tf-description');
    summary.append(heading,keys);
    const preview=button('export-preview','Preview',()=>prepare());
    const cancel=button('export-stop','Cancel',()=>invalidate('Export cancelled.'));
    const save=button('export-save','Download',()=>download(),null,'tf-primary');
    const actions=node('div',null,'tf-actions');
    const repair=button('export-repair','Review missing data',()=>{
      const target=source?.repair;panel.close();target?.();
    });
    controls.append(marked,all,repair);
    const receipt=button('export-receipt','Download source details',()=>download(true),
      'Save the range, checked source revision, selected fields and CSV checksum as JSON.');
    receipt.hidden=true;
    actions.append(cancel,preview,receipt,save);
    panel.append(title,bounds,controls,info,note,summary,actions);
    let source=null,ctrl=null,prepared=null;
    const projection=(target,range,names)=>columns(range.scope,names,recipe?.(),target.metadata?.mode);
    function busy(flag){
      preview.hidden=flag;cancel.hidden=!flag;
      save.disabled=flag||!prepared;
      receipt.hidden=!prepared||prepared.range.format!=='csv';
      receipt.disabled=save.disabled;
      for(const x of [scope,format,from,to,marked,all,repair])x.disabled=flag;
    }
    function rangeOf(a,b){from.value=String(a);to.value=String(b);invalidate();}
    function marks(){
      const m=markedRange?.();
      if(m?.valid&&height(m.in)&&height(m.out)&&m.out>=m.in)return m;
    }
    function applyMarks(){
      const m=marks();
      if(m)rangeOf(m.in,m.out);else invalidate('Set In and Out on Timeline first.');
    }
    function choice(){
      const a=parse(from.value),b=parse(to.value);
      assert(height(a)&&height(b)&&a<=b,'Choose whole block heights in ascending order.');
      const missing=source.gaps(scope.value,a,b);
      assert(!missing.length,'Not indexed or not yet verified · '+missing.join(' / ')+'. Change the range or finish indexing.');
      return {from:a,to:b,scope:scope.value,format:format.value};
    }
    function invalidate(text=''){
      ctrl?.abort();ctrl=null;prepared=null;summary.hidden=true;summary.open=false;
      if(!source)return;
      busy(false);repair.hidden=true;preview.disabled=false;
      save.textContent='Download '+format.value.toUpperCase();
      info.textContent=(source.snapshot?'Whole snapshot at block '+fmt(source.to)+'. ': 'Includes all rows in original order, across pages. ')+
        'Hidden columns are omitted. The current order applies within each level. '+
        (format.value==='csv'?'CSV protects formula-like text and long identifiers. After preview, download source details separately. JSON keeps exact types.':
        'JSON includes the source revision. Exact large integers are stored as decimal strings.');
      try{choice();notify(text);}
      catch(e){notify(e.message,true);preview.disabled=true;repair.hidden=!source.repair;}
    }
    for(const el of [from,to])el.oninput=()=>invalidate();
    scope.onchange=format.onchange=()=>invalidate();
    async function prepare(){
      invalidate();
      if(preview.disabled||!source)return;
      const c=ctrl=new AbortController(),{signal}=c;
      try{
        const range=choice(),target=source;
        busy(true);notify('Checking indexed data…');
        await target.check(signal,range);
        const rows=await target.rows({...range,signal,progress:s=>{if(ctrl===c)notify(s);}});
        signal.throwIfAborted();
        await target.check(signal,range);
        signal.throwIfAborted();
        const meta={network:'mainnet',source:target.kind,scope:range.scope,from:range.from,to:range.to,
          revision:target.revision,...target.metadata,row_count:rows.length};
        const fields=new Set();
        for(const row of rows)for(const key of Object.keys(row))fields.add(key);
        assert(rows.length||range.format==='json','No matches in this verified range. Choose JSON to keep the range and zero count.');
        const visible=projection(target,range,fields);
        assert(!rows.length||visible.length,'Show a column in Table before exporting these rows.');
        if(visible.length)meta.columns=visible;
        const blob=writer.encode({format:range.format,meta,rows,columns:visible.length?visible:undefined});
        const suffix=target.snapshot?'as-of-'+range.to:range.from+'-'+range.to;
        const filename='gateway-'+range.scope.replace(/[^a-z0-9_-]/gi,'_')+'-'+suffix+'.'+range.format;
        prepared={range,blob,filename,fields,visible,meta};
        heading.textContent=fmt(rows.length)+' rows · '+fmt(visible.length)+' fields · '+fmt(blob.size)+' bytes';
        keys.textContent=visible.join(' · ');summary.hidden=false;
        notify(rows.length?'Range checked. Ready to download.':'Range checked. No matching records.');
      }catch(e){if(ctrl===c)notify(e.message,true);}
      finally{if(ctrl===c){ctrl=null;busy(false);}}
    }
    async function download(details=false){
      if(!prepared||!source||ctrl)return;
      let {range,blob,filename,meta}=prepared;
      const c=ctrl=new AbortController();
      try{
        busy(true);notify('Checking for changes…');
        if(details){
          assert(range.format==='csv','Preview a CSV export before downloading source details.');
          const sha256=await host.GatewayTableRuns.sha(new Uint8Array(await blob.arrayBuffer()));
          c.signal.throwIfAborted();
          const description={format:'gateway.export-source/1',file:filename,bytes:blob.size,sha256,...meta};
          blob=new Blob([JSON.stringify(description,(_,v)=>typeof v==='bigint'?v.toString():v,2)+'\n'],{type:'application/json;charset=utf-8'});
          filename+='.source.json';
        }
        await source.check(c.signal,range);
        c.signal.throwIfAborted();
        assert(JSON.stringify(prepared.visible)===JSON.stringify(projection(source,range,prepared.fields)),
          'Column visibility or order changed. Preview the export again.');
        if(typeof host.GatewayAndroid?.save==='function'){
          assert(blob.size<=8388608,'Choose a smaller range for Android export (8 MiB maximum).');
          const content=await blob.text();
          c.signal.throwIfAborted();
          assert(host.GatewayAndroid.save(filename,content),'Finish the current Android download first.');
          notify('Choose a location to save '+filename);
          return;
        }
        const link=node('a');link.href=URL.createObjectURL(blob);link.download=filename;
        doc.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(link.href),30000);
        notify('Download requested · '+filename);
      }catch(e){if(ctrl===c){prepared=null;notify(e.message,true);}}
      finally{if(ctrl===c){ctrl=null;busy(false);}}
    }
    panel.onclose=()=>{source=null;invalidate();};
    return {baseColumns:(scope,names,mode)=>baseColumns(scope,names,recipe?.(),mode),open(target){
      source=target;
      scope.replaceChildren();
      for(const entry of target.scopes)add(scope,...entry);
      scope.value=target.scope;
      title.textContent=target.kind+(target.snapshot?' · As of block '+fmt(target.to):' · Saved '+span(target));
      start.hidden=end.hidden=marked.hidden=all.hidden=!!target.snapshot;
      const m=marks();marked.disabled=!m;
      if(m&&!target.snapshot)rangeOf(m.in,m.out);
      else rangeOf(target.from,target.to);
      panel.showModal();
    }};
  }
  host.GatewayTableDownload={mount,bitcoinSource,columns,resultScope};
})(typeof window==='undefined'?globalThis:window);
