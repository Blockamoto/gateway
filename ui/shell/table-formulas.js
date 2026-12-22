'use strict';
// Definition storage is separate from indexed Bitcoin data. Only the page being
// viewed is evaluated. The embedded worker is the only executor of user JS.
window.GatewayTableFormulas=(()=>{
  const format='gateway.table/1',runtime='quickjs-wasm-0.32.0/table-js-1',expressions='table-expression-v1';
  const storageKey='gateway.table.workbook.v1'+(window.GatewayChildTracks?.namespace||'');
  const fail=message=>{throw new Error(message)};
  const errorText=e=>String(e?.message||e).slice(0,500);
  const empty=()=>({name:'Untitled recipe',functions:[],formulas:[]});
  // Keep leading line and doc comments in the source passed to the JS
  // parser. Only the separate Description field is outside that source.
  const isJS=s=>/^\s*(?:function\b|\/[*/])/.test(s);
  const jsSources=doc=>doc.functions.filter(isJS);
  const norm=s=>s.trim().toLowerCase();
  const fixed=window.GatewayBitcoinFormulas.fixed;
  function executor(){
    let worker,queue=Promise.resolve(),id=0;
    function send(payload,signal){
      return new Promise((resolve,reject)=>{
        signal?.throwIfAborted();
        if(!worker)worker=new Worker('/shell/table-worker.js');
        const ticket=++id;
        const cancel=()=>stop('Calculation cancelled.');
        const finish=()=>{
          clearTimeout(timer);signal?.removeEventListener('abort',cancel);
          worker.onmessage=worker.onerror=null;
        };
        const stop=message=>{
          finish();worker.terminate();worker=null;reject(Error(message));
        };
        const budget=window.GatewayExpressions.batchMilliseconds(payload.rows);
        const timer=setTimeout(()=>stop('Function execution timed out.'),budget+500);
        signal?.addEventListener('abort',cancel,{once:true});
        worker.onmessage=({data})=>{
          if(data.id!==ticket)return;
          finish();
          if(data.error)reject(Error(data.error));else resolve(data.result);
        };
        worker.onerror=()=>stop('Could not start the JavaScript engine.');
        try{worker.postMessage({...payload,id:ticket});}catch(e){stop(errorText(e));}
      });
    }
    return (payload,signal)=>{
      const next=queue.then(()=>send(payload,signal));
      queue=next.catch(()=>{});
      return next;
    };
  }
  // A row repaint can overlap a page read. Keep at most two blocks in
  // flight across both, and discard each page of wire bytes after use.
  function blockQueue(){
    const waiting=[];
    let active=0;
    function next(){
      if(!waiting.length||active>=2)return;
      ++active;
      waiting.shift()().finally(()=>{--active;next();});
    }
    return task=>new Promise((resolve,reject)=>{
      waiting.push(()=>task().then(resolve,reject));next();
    });
  }
  // Only the transaction definitions reachable from a block aggregate
  // belong in its worker. A recipe may also contain expensive or unrelated
  // JavaScript, fixed references and other transaction-level calculations.
  function transactionPlan(plan,config,children){
    const fields=new Map(plan.fields.filter(f=>f.scope==='transactions').map(f=>[norm(f.name),f]));
    const functions=new Map(plan.functions.map(f=>[f.name.toUpperCase(),f]));
    const used=new Set();
    function visit(f){
      if(!f||used.has(f))return;
      used.add(f);
      if(f.scope)for(const ref of f.references)visit(fields.get(ref));
      for(const call of f.calls)visit(functions.get(call));
    }
    for(const child of children)if(child.field)visit(fields.get(child.key));
    const defs=[...fields.values()].filter(f=>used.has(f));
    const book={formulas:defs.map(({scope,source})=>({scope,source})),
      functions:plan.functions.filter(f=>used.has(f)&&!f.external).map(f=>f.source),
      external:config.external.filter(fn=>used.has(functions.get(fn.name.toUpperCase())))};
    return {children,book,keys:new Set(defs.flatMap(f=>f.references)),
      prior:[...new Set(defs.flatMap(f=>f.priorFields))]};
  }
  function create(doc,root,redraw,hiddenFields=window.GatewayBitcoinSheet.defaults()){
    const {compile,builtins,summable}=window.GatewayExpressions;
    const standards=builtins.map(name=>window.GatewayExpressions.inspectBuiltin(name));
    const {titles,display}=window.GatewayBitcoinSheet;
    const catalogue=window.GatewayBitcoinFormulas,definitions=window.GatewayTableIndexDefinitions;
    const {columns,compare,positionOf}=catalogue.create(window.GatewayBitcoinSheet,window.GatewayExpressions);
    const run=executor(),readBlock=blockQueue();
    let book=empty(),engine=compile(),external=[],version=0,editing=null,busy=false;
    const historyDisplay=window.GatewayTableCalculations?.historyDisplay?.(()=>{version++;redraw();});
    const fields=scope=>engine.fields.filter(f=>f.scope===scope);
    const namesFor=scope=>{
      const keys=[...columns[scope]];
      if(scope!=='blocks')keys.push(...columns.blocks.map(k=>'parent_block.'+k));
      if(!['blocks','transactions'].includes(scope))keys.push(...columns.transactions.map(k=>'parent_tx.'+k));
      return keys;
    };
    function checkReferences(plan){
      for(const field of plan.fields){
        const valid=new Set([...namesFor(field.scope),...plan.fields.filter(f=>f.scope===field.scope).map(f=>norm(f.name))]);
        const pins=new Set();
        for(const ref of field.references){
          if(valid.has(ref)||field.children.some(c=>c.ref===ref))continue;
          const match=fixed.exec(ref);
          if(!match||!columns[match[3]?match[3]+'s':match[2]?'transactions':'blocks'].includes(match[5]))
            fail('Unknown field '+ref+' in '+titles[field.scope]+'.');
          pins.add(ref);
        }
        if(pins.size>8)fail('Use up to eight fixed references per field.');
      }
      if(new Set(plan.fields.flatMap(f=>f.references.filter(r=>fixed.test(r)))).size>16)
        fail('Use up to 16 fixed references per recipe.');
    }
    const execution=(next,js)=>({functions:next.functions.filter(f=>!isJS(f)),external:js,formulas:next.formulas});
    function cleanBook(next){
      if(typeof next?.name!=='string'||next.name.length>80||!next.name.trim()||
        !Array.isArray(next.functions)||!Array.isArray(next.formulas)||next.functions.length+next.formulas.length>128||
        next.functions.some(s=>typeof s!=='string'||s.length>16384)||
        next.formulas.some(f=>typeof f?.source!=='string'||!Object.hasOwn(columns,f.scope)))fail('Invalid Table recipe.');
      const clean={name:next.name.trim(),functions:[...next.functions],formulas:next.formulas.map(({scope,source})=>({scope,source}))};
      // Descriptions are versioned with the package. Keep the executable
      // definition free of editorial changes and accept older plain recipes.
      if(Object.hasOwn(next,'descriptions')){
        if(!Array.isArray(next.descriptions)||next.descriptions.length!==clean.functions.length||
           next.descriptions.some(s=>typeof s!=='string'||s.length>1024))fail('Each function description must fit in 1,024 characters.');
        if(next.descriptions.some(Boolean))clean.descriptions=[...next.descriptions];
      }
      if(Object.hasOwn(next,'indexes')){
        if(!definitions)fail('This recipe uses index tabs. Refresh Gateway before opening it.');
        clean.indexes=definitions.clean(next.indexes);
        if(!clean.indexes.length)fail('An empty index list is invalid. Export the recipe again.');
      }
      if(clean.formulas.some(f=>/[\r\n]/.test(f.source)))fail('Use one line per formula.');
      return clean;
    }
    function prepare(next,accept){
      const clean=cleanBook(next);
      const finish=js=>{
        const plan=compile({...execution(clean,js),columns});
        checkReferences(plan);
        definitions?.validate(clean.indexes?.filter(d=>d.track!=='blocks.header_id'),plan.fields);
        return accept({book:clean,engine:plan,external:js});
      };
      const sources=jsSources(clean);
      if(!sources.length)return finish([]);
      if(JSON.stringify(sources)===JSON.stringify(jsSources(book)))return finish(external);
      return run({action:'validate',sources}).then(finish);
    }
    function pack(data){
      const {book:b,engine:e}=data;
      const payload={format,runtime,expressions,recipe:b,fingerprint:e.fingerprint,
        dependencies:e.functions.map(f=>({name:f.name,sourceHash:f.sourceHash,fingerprint:f.fingerprint}))};
      if(b.descriptions||b.indexes)payload.packageHash=window.GatewayExpressions.packageDigest(payload);
      return payload;
    }
    function sameIdentity(data,expected){
      return data.fingerprint===expected.fingerprint&&Array.isArray(data.dependencies)&&
        data.dependencies.length===expected.dependencies.length&&
        expected.dependencies.every(({name,sourceHash,fingerprint})=>data.dependencies.some(d=>
          d?.name===name&&d.sourceHash===sourceHash&&d.fingerprint===fingerprint));
    }
    // Only exact, unmodified shipped definitions qualify for the nine source
    // updates. A user field with the same title keeps its own expression.
    function priorDefinitions(result,accept){
      const native=new Map([
        ['04929daa08d13091041eba9a73588c2eac9d7e67d27145269fb83f1fa1e5545f',catalogue.find('blocks','count_length')],
        ['2ff09a64ce0be812897a84bb533afa31b56eaf674f97f8d1a411f211beb96ebf',catalogue.find('inputs','script_offset')],
        ['6c664ac16163dc6d5552f715e4d673d6dc4cab0215b04414e0dddc31c8b2ef59',catalogue.find('inputs','length')],
        ['8b577f6d5e4f27c93e5c4e93b6c9c197539824b1905fd5897ee56807fbbad537',catalogue.find('outputs','script_offset')],
        ['1c744df002fa5bad7c9c8b78a334307e7d1eca9ba84db157f8ec392d8f7fcbe4',catalogue.find('outputs','length')],
        ['f7a627130473874b285f1d750393aab12741ad492c60d7fd6c2e36652bb8f785',catalogue.find('witnesses','data_offset')],
        ['ca1d23d31a9070e822afa0d5d03fcd87d441842f7fcdb9452f3610608236e080',catalogue.find('witnesses','length')]
      ]);
      const exact=(field,i)=>field.source===result.book.formulas[i].source;
      const has=hash=>result.engine.fields.some((f,i)=>f.scope==='transactions'&&f.sourceHash===hash&&exact(f,i));
      const stripped='e76ee70a73c210020484a069741d0347d990514453fcef4dd869ef375e0fb245';
      const weight='beb238ef251e015132fa3d875ad20a4262aabe1e2ab87de06465cb0fd7f0f19b';
      const virtual='ecb8c4681b91a6bd56baf055c1fb5b80f4138e3aaa4e34b395be3a1d2f393cee';
      const totals=has(stripped)&&has(weight);
      let updated=0;
      const formulas=result.book.formulas.map((row,i)=>{
        const f=result.engine.fields[i],def=native.get(f.sourceHash);
        if(!exact(f,i))return row;
        let source;
        if(def&&def.scope===row.scope)source=def.source;
        else if(totals&&row.scope==='transactions'&&(f.sourceHash===weight||f.sourceHash===virtual))
          source=row.source.replace('IF(POSITION() + 1 = parent_block.transaction_count, ','').replace(/, null\)$/,'');
        if(!source||source===row.source)return row;
        updated++;
        return {scope:row.scope,source};
      });
      const finish=current=>accept({...current,notice:
        'Earlier recipe opened with current function fingerprints. '+
        (updated?'Updated '+updated+' standard formula'+(updated===1?'':'s')+'. ':'')+
        'Recalculate results before using them.'});
      return updated?prepare({...result.book,formulas},finish):finish(result);
    }
    function unpack(data,installBook,{definitionsOnly=false}={}){
      // Authenticate the original package before retiring its obsolete
      // synthetic header locator. Leave unrelated user formulas intact.
      const accept=result=>{
        const prior=result.book;
        const indexes=(prior.indexes||[]).filter(d=>d.track!=='blocks.header_id');
        const formulas=prior.formulas.filter(f=>f.scope!=='blocks'||f.source!=='Header ID = CONCAT(POSITION(), ".header")');
        if(indexes.length===(prior.indexes?.length||0)&&formulas.length===prior.formulas.length)return installBook(result);
        if(!definitionsOnly)fail('This calculation uses a retired column. Recalculate with the current fields.');
        const next={...prior,formulas};
        if(indexes.length)next.indexes=indexes;else delete next.indexes;
        return prepare(next,current=>installBook({...current,notice:[result.notice,'Removed the retired header locator from this recipe.'].filter(Boolean).join(' ')}));
      };
      if(data?.format!==format||data.runtime!==runtime||data.expressions!==expressions)fail('Incompatible Table package or function runtime.');
      const api=window.GatewayExpressions;
      const verify=expected=>{
        if(!sameIdentity(data,expected))fail('A formula or function is missing or its fingerprint has changed.');
        if(expected.packageHash!==data.packageHash||
          (Object.hasOwn(data.recipe,'descriptions')&&!expected.packageHash))
          fail(data.recipe.indexes?'The recipe package has changed. Check the index tabs and export it again.':
            'The recipe package has changed. Check the function descriptions and export it again.');
      };
      const bundled=Array.isArray(data.dependencies)&&data.dependencies.some(d=>typeof d?.name==='string'&&api.formerlyBundled(d.name.toUpperCase()));
      if(bundled){
        if(!definitionsOnly)fail('This saved result used an earlier function library. Open its recipe and recalculate the results.');
        const original=cleanBook(data.recipe);
        return run({action:'unbundle',book:original,columns,fingerprint:data.fingerprint}).then(migration=>{
          verify(pack({book:original,engine:migration.identity}));
          const note=[migration.reused?'Using shared built-in functions.':'',
            migration.renamed.length?'Kept your versions under Your functions as '+migration.renamed.join(', ')+'.':''].filter(Boolean).join(' ');
          const ready=result=>accept({...result,notice:note+' '+(result.notice||'Recalculate affected results.')});
          return prepare(migration.book,result=>migration.earlier?priorDefinitions(result,ready):ready(result));
        });
      }
      return prepare(data.recipe,result=>{
        const expected=pack(result);
        if(sameIdentity(data,expected)){verify(expected);return accept(result);}
        if(!definitionsOnly)fail('This saved result predates function fingerprint checks or its rules changed. Recalculate from the current recipe.');
        const prior=api.legacyIdentity({...execution(result.book,result.external),columns});
        verify(pack({...result,engine:prior}));
        return priorDefinitions(result,accept);
      });
    }
    // Fixed references are read from local Table APIs only. Never fetch a
    // missing block from peers or perform a write during recalculation.
    async function fixedValue(ref,requests,signal){
      const [,block,tx,kind,index,key]=fixed.exec(ref);
      const load=async(path,params)=>{
        const url='/api/v1/table/'+path+'?'+new URLSearchParams({...params,formula_data:1,limit:1,offset:0});
        if(!requests.has(url)){
          const timeout=AbortSignal.timeout(5000);
          requests.set(url,fetch(url,{signal:signal?AbortSignal.any([signal,timeout]):timeout}).then(async response=>{
            if(!response.ok)fail('Fixed reference unavailable at '+ref+'.');
            return response.json();
          }));
        }
        return requests.get(url);
      };
      const hash=block.length===64;
      const page=await load('blocks',hash?{'eq.block_hash':block}:{from:block,to:block});
      const row=page.rows?.[0];
      if(!row||(hash?row.block_hash!==block:row.height!==Number(block)))return null;
      if(!tx)return row[key]??null;
      const pos=kind?index:tx;
      const child=await load('block',{height:row.height,block_hash:row.block_hash,view:kind?kind+'s':'transactions',
        ...(kind?{tx_index:tx}:{}),from:pos,to:pos});
      if(child.block_hash!==row.block_hash||child.height!==row.height||child.state!=='ready')return null;
      if(kind&&child.rows)catalogue.bindPage(kind+'s',child);
      const item=child.rows?.[0];
      return item?.[(kind||'tx')+'_index']===Number(pos)?item[key]??null:null;
    }
    async function transactionValues(group,block,pins,signal){
      const {children,book,keys,prior}=group;
      const {height,block_hash}=block;
      let count=block.transaction_count;
      // The list can lack metadata for a locally retained body. In that case
      // take the verified count from the first read. Match the parser bound.
      const valid=n=>Number.isSafeInteger(n)&&n>=1&&n<=100000;
      if(!Number.isSafeInteger(height)||height<0||height>2147483647||typeof block_hash!=='string'||!/^[a-f0-9]{64}$/.test(block_hash)||
         count!=null&&!valid(count))return {};
      const sources=columns.transactions.filter(k=>keys.has(k));
      const rows=[],computed=[],limit=200;
      for(let offset=0;count==null||offset<count;offset+=limit){
        signal?.throwIfAborted();
        const query=new URLSearchParams({view:'transactions',height,block_hash,formula_data:1,offset,limit,sort:'tx_index',order:'asc'});
        const timeout=AbortSignal.timeout(15000);
        const response=await fetch('/api/v1/table/block?'+query,{
          credentials:'same-origin',signal:signal?AbortSignal.any([signal,timeout]):timeout
        });
        if(!response.ok)return {};
        const page=await response.json();
        signal?.throwIfAborted();
        count??=page.transaction_count;
        if(page.state!=='ready'||page.height!==height||page.block_hash!==block_hash||!valid(count)||
           page.header?.block_hash!=null&&page.header.block_hash!==block_hash||
           page.transaction_count!==count||page.total!==count||page.unfiltered_total!==count||
           !Array.isArray(page.rows)||page.rows.length!==Math.min(limit,count-offset)||
           page.rows.some((r,i)=>r?.tx_index!==offset+i||r.height!=null&&r.height!==height||
             r.block_hash!=null&&r.block_hash!==block_hash))return {};
        let values;
        if(book.formulas.length){
          const refs={},ordered=Object.fromEntries(prior.map(k=>[k,page.ordered?.[k]]));
          const parentBlock={...block,header:page.header,transaction_count:count,
            length:page.length??block.length,body_end:page.body_end??block.body_end,
            count_offset:page.count_offset??block.count_offset,count_length:page.count_length??block.count_length};
          for(const key of keys){
            const parent=catalogue.parentValue(key,{block:parentBlock});
            if(parent!==undefined)refs[key]=parent;
            else if(Object.hasOwn(pins,key))refs[key]=pins[key];
          }
          // The worker also keeps long built-in byte loops off the UI thread.
          const batch=page.rows.map(r=>({position:r.tx_index,ordered,refs,
            data:Object.fromEntries(sources.map(k=>[k,r[k]??null]))}));
          values=await run({action:'evaluate',book,scope:'transactions',rows:batch,cellErrors:true},signal);
        }
        for(const [i,row] of page.rows.entries()){
          const raw={tx_index:row.tx_index},result={};
          for(const {key,field} of children){
            if(!field)raw[key]=row[key];
            else{
              // Keep only candidate numbers. The expression engine accepts
              // integer text up to 1,234 characters, never whole byte buffers.
              const value=values[i]?.[field];
              result[field]=typeof value==='object'||typeof value==='string'&&value.length>1234?null:value;
            }
          }
          rows.push(raw);computed.push(result);
        }
      }
      return window.GatewayExpressions.transactionValues(children,rows,computed,count);
    }
    async function evaluate(scope,raw,ancestors={},{signal,onRow}={}){
      const plan=engine,config=execution(book,external),defs=fields(scope);
      // A checked total can fill an unknown cell in the grid only. Neither
      // formula inputs nor the returned calculation can consume that value.
      const display=scope==='blocks'&&onRow&&await historyDisplay?.forRows(defs,raw,signal);
      const paint=(i,value)=>onRow?.(i,display?display(raw[i],value):value);
      const available=defs.filter(f=>f.historyFrom==null||raw.some(r=>r.height===f.historyFrom));
      const refs={},keys=new Set(available.flatMap(f=>[...f.references,...f.fixedReferences])),requests=new Map(),lookups=[];
      for(const name of keys){
        const parent=catalogue.parentValue(name,ancestors);
        if(parent!==undefined)refs[name]=parent;
        else if(fixed.test(name))lookups.push(fixedValue(name,requests,signal).then(value=>{refs[name]=value;},()=>{
          signal?.throwIfAborted();refs[name]=null;
        }));
      }
      if(lookups.length)await Promise.all(lookups);
      signal?.throwIfAborted();
      const rows=raw.map(r=>({position:positionOf(scope,r),ordered:r.ordered,data:Object.fromEntries(columns[scope].filter(k=>keys.has(k)).map(k=>[k,r[k]??null])),refs}));
      // Keep ordinary formulas on the fast path even when the recipe also
      // contains JavaScript functions used by unrelated row levels.
      const functions=new Map(plan.functions.map(f=>[f.name.toUpperCase(),f]));
      const visited=new Set();
      function needsJS(name){
        if(visited.has(name))return false;
        visited.add(name);
        const fn=functions.get(name);
        return !!fn&&(fn.external||fn.calls.some(needsJS));
      }
      const javascript=available.some(f=>f.calls.some(needsJS));
      const errors=e=>Object.fromEntries(defs.map(f=>[f.name,{error:errorText(e)}]));
      function compute(rows){
        if(javascript)return run({action:'evaluate',book:config,scope,rows,cellErrors:true},signal);
        window.GatewayExpressions.requestPositions(rows);
        return rows.map(({data,position,ordered,refs})=>{
          try{return plan.evaluate(scope,data,{position,ordered,cellErrors:true,resolve:key=>refs[key]})}
          catch(e){return errors(e);}
        });
      }
      const owners=available.filter(f=>f.children.length);
      if(!owners.length){
        const values=await compute(rows);
        if(display)values.forEach((value,i)=>paint(i,value));
        return values;
      }
      // Each displayed block stands alone. Never seed a running calculation
      // from the first visible row, its neighbour, a filter or a page offset.
      const groups=new Map();
      return Promise.all(rows.map((row,i)=>readBlock(async()=>{
        signal?.throwIfAborted();
        const active=owners.filter(f=>f.historyFrom==null||f.historyFrom===row.position);
        if(active.length){
          const key=active.map(f=>f.name).join('/');
          if(!groups.has(key)){
            const children=new Map(active.flatMap(f=>f.children.map(c=>[c.ref,c])));
            groups.set(key,transactionPlan(plan,config,[...children.values()]));
          }
          try{
            const values=await transactionValues(groups.get(key),raw[i],refs,signal);
            row={...row,refs:{...refs,...values}};
          }catch{signal?.throwIfAborted();} // Missing local data leaves the aggregate unknown.
        }
        signal?.throwIfAborted();
        let value;
        try{[value]=await compute([row]);}
        catch(e){signal?.throwIfAborted();value=errors(e);}
        paint(i,value);
        return value;
      })));
    }
    function node(tag,text,cls){
      const el=doc.createElement(tag);
      if(text!==null&&text!==undefined)el.textContent=text;
      if(cls)el.className=cls;
      return el;
    }
    function access(field){
      const {label,detail}=window.GatewayExpressions.access(field);
      const from=field?.historyFrom;
      if(from==null)return {label,detail};
      const hint='Use Index → Calculate with a saved range from block '+from.toLocaleString('en-US')+'.';
      return {label:label+' · '+window.GatewayExpressions.originText(from),detail:detail+' '+hint,hint};
    }
    function badge(field){
      const {label,detail}=access(field);
      const el=node('small',label,'tf-field-access');
      el.title=detail;
      if(field?.historyFrom!=null)el.dataset.historyFrom=String(field.historyFrom);
      return el;
    }
    const id=(el,name,label)=>{
      if(name)el.id='tf-'+name;
      if(label){el.setAttribute('aria-label',label);el.title=label;}
      return el;
    };
    const button=(key,label,click,title,cls)=>{
      const el=id(node('button',label,cls),key,title);
      el.type='button';el.onclick=click;
      return el;
    };
    const select=(key,label)=>id(node('select'),key,label);
    const option=(parent,key,label)=>{const opt=node('option',label);opt.value=key;parent.append(opt);return opt;};
    const status=id(node('div',null,'tf-status'),'status');
    status.setAttribute('role','status');
    const message=(text='',error=false,target=status)=>{
      target.textContent=text;
      target.toggleAttribute('data-error',error);
      target.hidden=!text;
    };
    function action(fn,target=status){
      if(busy)return;
      message('',false,target);
      const error=e=>message(errorText(e),true,target);
      try{
        const pending=fn();
        if(pending?.then){
          busy=true;stage.setAttribute('aria-busy','true');
          pending.catch(error).finally(()=>{busy=false;stage.removeAttribute('aria-busy');});
        }
      }catch(e){error(e);}
    }
    function dialog(title,key){
      const el=id(node('dialog',null,'tf-dialog'),key);
      const heading=id(node('h2',title),key+'-title');
      el.setAttribute('aria-labelledby',heading.id);
      const top=node('div',null,'tf-top');
      top.append(heading,button(null,'×',()=>el.close(),'Close','tf-close'));
      el.append(top);doc.body.append(el);
      return el;
    }
    function menuButton(key,label,open,panel){
      const trigger=button(key,label,open);
      trigger.setAttribute('aria-haspopup','dialog');
      trigger.setAttribute('aria-controls',panel.id);
      trigger.setAttribute('aria-expanded','false');
      panel.addEventListener('toggle',()=>trigger.setAttribute('aria-expanded',String(panel.open)));
      return trigger;
    }
    const tools=node('div',null,'tf-tools'),stage=node('div',null,'tf-stage'),bar=node('div',null,'tf-bar');
    const scope=select('scope','Apply formula to each row in');
    for(const [k,name] of Object.entries(titles))option(scope,k,name);
    const input=id(node('input'),'expression','Named field formula');
    input.type='text';input.spellcheck=false;input.autocomplete='off';input.maxLength=4096;
    const samples={blocks:catalogue.find('blocks','block_hash').source,transactions:catalogue.find('transactions','txid').source,inputs:'Outpoint = CONCAT(prev_txid, ":", prev_vout)',
      outputs:'Value BTC = FORMAT_DECIMAL(value_sats, 8)',script:'Is push data = is_push',witnesses:'Size = data_length'};
    const fieldList=select('fields','Calculated fields');
    const remove=button('remove','⌫',()=>action(()=>changeField(true)),'Remove calculated field');
    const start=button('new','＋ Field',()=>{
      // A pasted dependent formula entered while editing its source should
      // survive switching to a new field.
      const draft=input.value!==initialText?input.value:'';
      edit(null,false);
      input.value=draft;input.focus();
      if(draft)previewAccess(draft);
    },'New calculated field');
    const apply=button('apply','✓',()=>action(()=>changeField(false)),'Apply formula','tf-primary');
    const label=button('expand','ƒx',expandFormula,'Open formula editor','tf-fx');
    const stamp=node('span',null,'tf-stamp');
    const choices=select('insert','Insert a field or function');
    const note=id(node('div',null,'tf-access-note'),'access');
    const expandedNote=id(node('div',null,'tf-access-note'),'expanded-access');
    input.setAttribute('aria-describedby',note.id);
    function showAccess(target,field){
      target.replaceChildren();
      if(!field)return;
      const {hint,detail}=access(field);
      target.append(badge(field),node('span',target===note&&hint?hint:detail));
    }
    // Use the same linker for draft hints and saved definitions. In
    // particular, a formula may inherit history through an ordinary reference.
    let previewTimer;
    function previewAccess(source,target=note){
      clearTimeout(previewTimer);
      showAccess(target,null);
      if(!source.includes('='))return;
      previewTimer=setTimeout(()=>{
        const formulas=[...book.formulas],i=editing?engine.fields.indexOf(editing):formulas.length;
        formulas[i]={scope:scope.value,source:source.replace(/[\r\n]+/g,' ')};
        try{
          const draft=compile({...execution(book,external),formulas,columns});
          checkReferences(draft);showAccess(target,draft.fields[i]);
        }catch{} // Incomplete expressions are explained on Apply.
      },180);
    }
    function syncOptions(){
      clearTimeout(previewTimer);
      showAccess(note,editing);
      scope.dataset.intent=editing?'edit':'new';
      for(const option of scope.options){
        const intent=editing?.scope===option.value?'Edit':'New';
        option.textContent=intent+' · '+titles[option.value];
      }
      const target=editing?'Editing '+editing.name:'New field';
      scope.title=target+' · '+titles[scope.value];
      apply.title=editing?'Update '+editing.name:'Create field in '+titles[scope.value];
      input.title=scope.title;
      input.placeholder=samples[scope.value];
      choices.replaceChildren();option(choices,'','Insert…');
      const group=(title,items,fn)=>{
        const g=node('optgroup');g.label=title;
        for(const k of items){
          const [value,text,description,hasArgs]=fn(k);
          const entry=option(g,value,text);
          if(description)entry.title=description;
          if(hasArgs)entry.dataset.parameters='true';
        }
        if(g.children.length)choices.append(g);
      };
      group('Bitcoin formulas · On demand',catalogue.definitions.filter(d=>d.scope===scope.value),d=>['@'+d.key,d.name]);
      group('Source data · On demand',Object.entries(catalogue.sources[scope.value]||{}),([key,name])=>[key,name]);
      const {grids}=window.GatewayBitcoinSheet;
      group(titles[scope.value]+' · On demand',grids[scope.value],key=>[key,display(key)]);
      // Formula-only labels have no raw key. They are available in Bitcoin
      // formulas and, once saved, as references in Calculated fields.
      if(scope.value==='blocks')group('Header · On demand',grids.headers.filter(key=>columns.blocks.includes(key)),key=>[key,display(key)]);
      group('Calculated fields',fields(scope.value).filter(f=>f!==editing),f=>[
        '['+f.name+']',f.name+' · '+access(f).label,access(f).detail
      ]);
      if(scope.value==='blocks'){
        const totals=new Set(['Output sats',...fields('transactions').map(f=>f.name),...summable.transactions]);
        const previous=new Set(['Block output sats',...fields('blocks').filter(f=>f!==editing).map(f=>f.name),...window.GatewayExpressions.blockNumbers]);
        group('All transactions in this block · On demand',totals,k=>{
          const text='SUM([transactions.'+k+'])';
          return [text,text,'Add any calculated transaction field to your recipe first.'];
        });
        group('Earlier blocks · Needs history from Genesis',previous,k=>{
          const text='SUM_BEFORE(['+k+'])';
          return [text,text,'Adds every earlier block from Genesis up to this block.'];
        });
        const example='SUM_BEFORE([My block field],169)';
        group('Choose a start · Needs history',[example],text=>[text,text,'Replace My block field with a numeric field and 169 with the first required block.']);
      }
      group('Parent fields · On demand',namesFor(scope.value).filter(k=>k.includes('.')),k=>[k,k]);
      const user=engine.functions.map(f=>({...f,description:book.descriptions?.[book.functions.findIndex(s=>s.trim()===f.source)]}));
      group('Your functions',user.filter(f=>f.mode!=='prefix'),f=>[
        f.name+'()',f.name+'('+f.parameters.join(', ')+')',f.description,f.parameters.length
      ]);
      for(const f of [...user,...standards]){
        if(f.mode==='prefix')group(f.name+' · Earlier rows',summable[scope.value]||[],
          k=>[f.name+'('+k+')',display(k),f.description]);
      }
      group('Functions',standards.filter(f=>f.mode!=='prefix').sort((a,b)=>a.name.localeCompare(b.name)),f=>[f.name+'()',f.name,f.description,f.arity]);
      fieldList.replaceChildren();
      option(fieldList,'','Fields · '+engine.fields.length);
      const byAccess=new Map();
      engine.fields.forEach((f,i)=>{
        const {label,detail}=access(f);
        if(!byAccess.has(label)){
          const group=node('optgroup');group.label=label;byAccess.set(label,group);fieldList.append(group);
        }
        option(byAccess.get(label),String(i),f.name+' · '+titles[f.scope]).title=detail;
      });
      fieldList.value=editing?String(engine.fields.indexOf(editing)):'';
      fieldList.disabled=!engine.fields.length;
      remove.hidden=!editing;
      stamp.textContent=book.name;
      stamp.title='Saved in this browser · '+engine.fingerprint;
    }
    let initialText='';
    function edit(f,focus=true){
      editing=f;
      initialText=input.value=f?.source||'';
      if(f)scope.value=f.scope;
      message();syncOptions();
      if(focus){input.focus();input.select();}
    }
    // Inspecting cells should not open a mobile keyboard, change the scope
    // of an unfinished calculation, or discard it while browsing nested rows.
    function protectDraft(){
      if(busy)return true;
      if(input.value===initialText)return false;
      message('Your formula has edits. Apply them or press Escape in the bar before inspecting another field.');
      return true;
    }
    function inspect(kind,key,custom,focus=false){
      if(protectDraft())return;
      if(custom){
        const field=fields(kind).find(f=>f.name===custom);
        if(field)edit(field,focus);
        return;
      }
      const def=catalogue.find(kind,key);
      if(def)return showBitcoin(def,focus);
      scope.value=kind;
      edit(null,false);
      const label=key==='offset'||key==='header_offset'?'Source byte position':'Bitcoin field';
      input.placeholder=display(key)+' · '+label+' · '+key;
      showAccess(note,{scope:kind});
    }
    function showBitcoin(def,focus=true){
      const match=engine.fields.find(f=>f.scope===def.scope&&f.source===def.source);
      scope.value=def.scope;
      edit(match||null,false);
      initialText=input.value=def.source;
      showAccess(note,match||def);
      if(focus)input.focus({preventScroll:true});
      input.setSelectionRange(0,0);
      input.scrollLeft=0;
      const hint=match?'Editing replaces this recipe formula. The Bitcoin column stays unchanged.':'Apply to include this column in your recipe.';
      message([def.tip,hint].filter(Boolean).join(' '));
    }
    let lastStored;
    function storeRecipe(json,allowLocalExport=false){
      // A workbook can be open at the same origin in two different windows.
      // Don't overwrite a newer autosave, even on export or after async compile.
      if(localStorage.getItem(storageKey)!==lastStored){
        if(allowLocalExport)return false;
        fail('Recipe changed in another tab. Export this copy before reloading.');
      }
      localStorage.setItem(storageKey,json);
      lastStored=json;
      return true;
    }
    function install(data,i=-1,persist=true){
      const json=JSON.stringify(pack(data));
      if(new TextEncoder().encode(json).byteLength>1024*1024)fail('Recipes must be under 1 MB.');
      if(persist)storeRecipe(json);
      ({engine,book,external}=data);
      indexTabs?.installed();
      historyDisplay?.clear(false);
      version++;
      edit(engine.fields[i]||null,false);
      redraw();
      fieldIndex?.workChanged(persist?engine.fields[i]:null);
    }
    function revealField(field){
      const def=catalogue.definitions.find(d=>d.scope===field.scope&&d.source===field.source);
      const header=field.scope==='blocks'&&window.GatewayBitcoinSheet.grids.headers.includes(def?.key);
      const grid='[data-sheet-kind="'+(header?'headers':field.scope)+'"]';
      const sheets=Array.from(root.querySelectorAll(grid)).filter(el=>el.clientWidth);
      if(!sheets.length){
        const steps={
          transactions:'Expand a block and open Transactions.',
          inputs:'Open Transactions, expand a transaction and open Inputs.',
          outputs:'Open Transactions, expand a transaction and open Outputs.',
          witnesses:'Expand an input and open Witness items.',
          script:'Expand an input or output and open Script tokens.'
        };
        message(header?field.name+' saved. Expand a block and open Header.':
          field.name+' saved in '+titles[field.scope]+'. '+(steps[field.scope]||'Open the Bitcoin table.'));
        return;
      }
      // Prefer a grid already in the viewport. Never move the vertical
      // playhead or scroll a different ancestor to reveal the new column.
      const frame=root.getBoundingClientRect();
      const preferred=sheets.find(s=>{
        const b=s.getBoundingClientRect();
        return b.bottom>frame.top&&b.top<frame.bottom;
      })||sheets[0];
      if(def)message('Included in this recipe at the original Bitcoin column.');
      const stillCurrent=()=>editing===field&&input.value===initialText&&!root.hidden;
      const result=preferred.gatewaySheet?.revealColumn?.(field.name,def?.key,stillCurrent);
      if(header||result==='hidden')message(field.name+' saved. Use Fields to show the original column in '+(header?'Header':titles[field.scope])+'.');
    }
    function changeField(deleting,confirmRename=false){
      if(deleting&&input.value!==initialText)fail('Apply your changes or press Escape before removing this field.');
      const i=editing?engine.fields.indexOf(editing):book.formulas.length;
      const formulas=[...book.formulas];
      if(deleting)formulas.splice(i,1);
      else{
        const source=input.value.trim();
        const split=source.indexOf('=');
        const name=source.slice(0,split).trim().replace(/^\[([^\]]+)\]$/,'$1');
        if(editing&&!confirmRename&&split>0&&norm(name)!==norm(editing.name)){
          const current=editing;
          message('You’re editing '+current.name+'. Choose ＋ Field to add '+name+' separately. ');
          status.append(button('rename','Rename this field',()=>action(()=>{
            if(editing===current&&input.value.trim()===source)return changeField(false,true);
          })));
          return;
        }
        formulas[i]={source,scope:scope.value};
      }
      return prepare({...book,formulas},data=>{
        install(data,deleting?-1:i);
        if(!deleting)revealField(editing);
      });
    }
    fieldList.onchange=()=>{
      if(protectDraft()){
        fieldList.value=editing?String(engine.fields.indexOf(editing)):'';
        return;
      }
      edit(fieldList.value===''?null:engine.fields[Number(fieldList.value)]);
    };
    choices.onchange=()=>{
      const text=choices.value;
      if(!text)return;
      if(text.startsWith('@')){
        choices.value='';
        if(protectDraft())return;
        showBitcoin(catalogue.find(scope.value,text.slice(1)));
        return;
      }
      const pos=input.selectionStart;
      input.setRangeText(text,pos,input.selectionEnd,'end');
      if(choices.selectedOptions[0]?.dataset.parameters)input.setSelectionRange(pos+text.length-1,pos+text.length-1);
      previewAccess(input.value);
      if(text==='SUM_BEFORE([My block field],169)')message('Replace My block field with a numeric block field and 169 with your starting height.');
      else if(text==='SUM([transactions.Output sats])'&&!fields('transactions').some(f=>norm(f.name)==='output sats'))
        message('This example uses Output sats. Add it from the Field library before entering the formula.');
      else if(text==='SUM_BEFORE([Block output sats])'&&!fields('blocks').some(f=>norm(f.name)==='block output sats'))
        message('This example uses Block output sats. Add it from the Field library before entering the formula.');
      else message();
      choices.value='';input.focus();
    };
    scope.onchange=()=>{
      if(editing&&editing.scope!==scope.value){
        const draft=input.value!==initialText?input.value:'';
        edit(null,false);input.value=draft;
      }else syncOptions();
      if(input.value!==initialText)previewAccess(input.value);
    };
    input.oninput=()=>{message();previewAccess(input.value);};
    input.onkeydown=e=>{
      if(e.key==='Enter'){e.preventDefault();apply.click();}
      if(e.key==='Escape')edit(editing);
    };

    const expanded=dialog('Field formula','expanded');
    const longInput=id(node('textarea'),'long','Full formula');
    longInput.setAttribute('aria-describedby',expandedNote.id);
    longInput.oninput=()=>previewAccess(longInput.value,expandedNote);
    longInput.spellcheck=false;longInput.maxLength=4096;
    const instruction=node('p',null,'tf-description');
    const problem=node('div',null,'tf-status');problem.setAttribute('role','alert');
    const editorActions=node('div',null,'tf-actions');
    const reference=node('details',null,'tf-help');
    reference.append(node('summary','How to reference a field'),
      node('p','Use a field name for the current row. Put names with spaces in brackets, such as [Double height]. Select a calculated heading to edit its formula.'),
      node('p','POSITION() counts from zero in the original chain, block, input or output list, witness stack or script. Sorting and filtering leave it unchanged.'),
      node('p','SUM_BEFORE(length) adds the sizes of earlier items under the same parent, even on other pages. On outputs, SUM_BEFORE(value_sats) totals earlier amounts. Missing earlier values give Unknown.'),
      node('p','On Blocks, SUM([transactions.Output sats]) reads every transaction in the block in its original order. Add Output sats from the Field library first.'),
      node('p','SUM_BEFORE([Block output sats]) adds earlier blocks from Genesis. Add [Block output sats] to include the current block.'),
      node('p','SUM_BEFORE([My block field],169) starts at block 169. Replace the field name and starting height as needed. Save continuous history from that height to check later values. Sorting and paging never reset the total.'),
      node('p','COMPACT_SIZE_LEN(n) counts the bytes needed to encode a Bitcoin count or length.'),
      node('p','Use parent_block.height or parent_tx.txid for an ancestor. For a fixed position use [block.0.tx.0.output.0.value_sats]. A full block hash can replace the height. Indexes start at zero.'),
      node('p','The result is Unknown when required data is missing. Opening a block can make more fields available.'));
    editorActions.append(button('insert-example','Use example',()=>{longInput.value=samples[scope.value];longInput.oninput();longInput.focus();}),
      button('confirm-field','Apply field',()=>action(()=>{
        const value=longInput.value.replace(/[\r\n]+/g,' ');
        const old=input.value;
        input.value=value;
        try{changeField(false);}catch(e){input.value=old;throw e;}
        expanded.close();
      },problem),null,'tf-primary'));
    expanded.append(instruction,longInput,expandedNote,reference,problem,editorActions);
    function expandFormula(){
      longInput.placeholder=samples[scope.value];longInput.value=input.value;
      if(editing&&input.value===initialText)showAccess(expandedNote,editing);
      else longInput.oninput();
      instruction.textContent=scope.title+' · Enter a field name, an equals sign and a calculation. It applies to every row at this level.';
      message('',false,problem);expanded.showModal();longInput.focus();
    }
    const fnDialog=dialog('Functions','function-editor');
    const picker=select('function-list','Select a function');
    const definition=id(node('textarea'),'definition','Function definition');
    definition.spellcheck=false;definition.autocomplete='off';definition.maxLength=16384;
    const example='function DOUBLE(x) {\n  return x * 2n;\n}';
    definition.placeholder=example;
    const fnStatus=node('div',null,'tf-status'),fnInfo=node('div',null,'tf-info');
    fnStatus.setAttribute('role','alert');
    const fnActions=node('div',null,'tf-actions');
    const deleteFn=button('delete-function','Delete',()=>saveFunction(true));
    const saveFn=button('save-function','Save function',()=>saveFunction(false),null,'tf-primary');
    const addExample=button('example','Use example',()=>{definition.value=example;definition.focus();});
    fnActions.append(deleteFn,addExample,saveFn);
    const customHelp='Bitcoin integers arrive as BigInt. Return an integer, text, true, false or null.';
    const purpose=id(node('textarea'),'function-description','Function description');
    purpose.rows=2;purpose.maxLength=1024;
    purpose.placeholder='What does this function do? Include units or an example.';
    const purposeLabel=node('label','Description · optional','tf-purpose');
    purposeLabel.htmlFor=purpose.id;
    purposeLabel.append(purpose);
    const description=node('p',customHelp,'tf-description');
    const help=node('details',null,'tf-help');
    const signature=node('code'),readOnly=node('span','Built-in · Read only');
    const heading=node('div',null,'tf-source-heading');
    const makeCopy=button('copy-function','Make a copy',copyFunction,'Edit a copy under a new name','tf-primary');
    heading.append(signature,readOnly,makeCopy);
    const uses=node('div',null,'tf-calls tf-builtins');
    const identity=node('details',null,'tf-help');
    identity.append(node('summary','Function fingerprints'),fnInfo,
      node('p','Source includes comments. Dependencies include called functions. Calculation compares resolved operations independently of display names. Only the original recipe can authorise a replay.'));
    const builtInList=node('div',null,'tf-builtins');
    const sorted=[...builtins].sort();
    function selectFunction(key){
      picker.value=key;chooseFn();picker.focus();fnDialog.scrollTop=0;
    }
    for(const name of sorted)builtInList.append(button(null,name,()=>selectFunction('builtin:'+name)));
    help.append(node('summary','Syntax and built-in functions'),
      node('p','Use 2n for exact integers. Call another JavaScript function by its exact name. Use this.position for the original zero-based index. External access, time and randomness are unavailable.'),
      node('p','Start the body with "use prefix" to process a numeric field in its original order. Return the starting value at position zero. At each following position, the argument is the preceding value and this.previous holds your last result.'),
      node('p','With "use lazy", read an argument by calling it. Only the arguments you call are calculated. With "use bytes", you can process large hexadecimal source fields.'),
      node('p','For a short expression you can also write DOUBLE(x) = x * 2. In the formula bar try Double height = DOUBLE(height).'),
      builtInList);
    fnDialog.append(picker,heading,description,purposeLabel,definition,uses,identity,help,fnStatus,fnActions);
    const drafts=new Map();
    let selectedKey=null;
    const isBuiltin=key=>key.startsWith('builtin:');
    const isNew=key=>key===''||key.startsWith('copy:');
    function copyFunction(){
      if(!isBuiltin(selectedKey))return;
      const info=window.GatewayExpressions.inspectBuiltin(selectedKey.slice(8));
      const key='copy:'+info.name;
      if(!drafts.has(key)){
        const existing=new Set(engine.functions.map(f=>f.name.toUpperCase()));
        let name='MY_'+info.name;
        for(let i=2;existing.has(name);i++)name='MY_'+info.name+'_'+i;
        const source=info.source.replace('function '+info.name+'(','function '+name+'(');
        drafts.set(key,{source,description:info.description});
        const entry=option(picker,key,'Draft · '+name);
        picker.insertBefore(entry,picker.children[1]);
      }
      picker.value=key;chooseFn();definition.focus();
      const match=/^function\s+(\w+)/.exec(definition.value);
      if(match)definition.setSelectionRange(match[0].length-match[1].length,match[0].length);
    }
    function chooseFn(){
      if(selectedKey!==null&&!isBuiltin(selectedKey))
        drafts.set(selectedKey,{source:definition.value,description:purpose.value});
      selectedKey=picker.value;
      const locked=isBuiltin(selectedKey);
      definition.readOnly=purpose.readOnly=locked;
      fnDialog.toggleAttribute('data-inspecting',locked);
      heading.hidden=!locked;
      fnActions.hidden=purposeLabel.hidden=locked;
      identity.open=help.open=false;
      uses.replaceChildren();
      for(const control of [saveFn,deleteFn,addExample])control.disabled=control.hidden=locked;
      message('',false,fnStatus);
      const index=locked||isNew(selectedKey)?-1:Number(selectedKey);
      const fn=locked?window.GatewayExpressions.inspectBuiltin(selectedKey.slice(8)):
        index<0?null:engine.functions.find(f=>f.source===book.functions[index].trim());
      const draft=drafts.get(selectedKey);
      if(locked){
        signature.textContent=fn.signature;
        description.textContent=fn.description;
        definition.value=fn.source;
        purpose.value='';
      }else{
        definition.value=draft?.source??fn?.source??'';
        purpose.value=draft?.description??book.descriptions?.[index]??'';
        description.textContent=customHelp;
        deleteFn.hidden=!fn;addExample.hidden=!!fn||selectedKey!=='';
      }
      identity.hidden=!fn;
      fnInfo.textContent=fn?'Source SHA-256 · '+fn.sourceHash+'\nWith dependencies · '+fn.fingerprint+'\nCalculation · '+(fn.calculationId||fn.fingerprint):'';
      const calls=fn?.calls??(selectedKey.startsWith('copy:')?window.GatewayExpressions.inspectBuiltin(selectedKey.slice(5)).calls:[]);
      for(const name of calls){
        const target=engine.functions.find(f=>f.name.toUpperCase()===name);
        const id=target?book.functions.findIndex(s=>s.trim()===target.source):-1;
        if(id<0&&!builtins.includes(name))continue;
        uses.append(button(null,target?.name||name,()=>selectFunction(id<0?'builtin:'+name:String(id))));
      }
      if(uses.children.length)uses.prepend(node('span',locked?'Calls':fn?'Saved calls':'Original calls'));
      definition.setSelectionRange(0,0);
      definition.scrollTop=definition.scrollLeft=0;
    }
    function openFunctions(){
      selectedKey=null;
      drafts.clear();
      picker.replaceChildren();option(picker,'','＋ New function');
      const mine=node('optgroup');mine.label='Your functions';
      book.functions.forEach((source,i)=>{
        const f=engine.functions.find(f=>f.source===source.trim());
        const opt=option(mine,String(i),f.name+'('+f.parameters.join(', ')+')');
        opt.title=book.descriptions?.[i]||'';
      });
      if(mine.children.length)picker.append(mine);
      const standard=node('optgroup');standard.label='Built-in functions · Read only';
      for(const name of sorted)option(standard,'builtin:'+name,name);
      picker.append(standard);
      chooseFn();fnDialog.showModal();definition.focus();
    }
    picker.onchange=chooseFn;
    definition.onkeydown=e=>{
      if(e.key==='Enter'&&(e.ctrlKey||e.metaKey)){
        e.preventDefault();
        if(!definition.readOnly)saveFn.click();
      }
      else if(!definition.readOnly&&e.key==='Tab'&&!e.shiftKey&&definition.selectionStart!==definition.selectionEnd){
        e.preventDefault();definition.setRangeText('  ',definition.selectionStart,definition.selectionEnd,'end');
      }
    };
    function saveFunction(deleting){
      if(definition.readOnly||isBuiltin(picker.value))return;
      action(()=>{
        const functions=[...book.functions];
        const descriptions=functions.map((_,i)=>book.descriptions?.[i]||'');
        const i=isNew(picker.value)?functions.length:Number(picker.value);
        if(deleting){functions.splice(i,1);descriptions.splice(i,1);}
        else {functions[i]=definition.value.trim();descriptions[i]=purpose.value.trim();}
        const draft=input.value,level=scope.value;
        return prepare({...book,functions,descriptions},data=>{
          install(data,engine.fields.indexOf(editing));
          scope.value=level;input.value=draft;syncOptions();
          fnDialog.close();
          message(deleting?'Function removed.':'Function saved in this browser.');
        });
      },fnStatus);
    }

    const recipes=dialog('Table recipe','recipe-editor');
    const recipeName=id(node('input'),'name','Recipe name');
    recipeName.maxLength=80;recipeName.placeholder='Name this recipe';
    const details=node('div',null,'tf-details');
    const recipeStatus=node('div',null,'tf-status');recipeStatus.setAttribute('role','alert');
    const actions=node('div',null,'tf-actions');
    const file=id(node('input'),'file','Import a Table recipe');file.type='file';file.accept='.json,application/json';file.hidden=true;
    let incoming;
    const applyImport=button('confirm-import','Replace with import',()=>action(()=>{
      if(!incoming)return;
      if(input.value!==initialText)fail('Apply your formula or press Escape in the formula bar before importing.');
      const notice=incoming.notice;
      install(incoming);incoming=null;recipes.close();message(notice||'Imported '+book.name+'.');
    },recipeStatus),null,'tf-primary');
    const review=node('div',null,'tf-review');
    const source=node('pre');
    const dismissImport=button('discard-import','Cancel import',()=>{incoming=null;review.hidden=true;actions.hidden=false;recipeName.disabled=false;});
    const confirm=node('div',null,'tf-actions');confirm.append(dismissImport,applyImport);
    review.append(node('strong','Check this recipe before replacing the open one'),source,confirm);
    file.onchange=()=>{
      const item=file.files[0];
      if(!item)return;
      file.value='';
      action(async()=>{
        if(item.size>1024*1024)fail('Recipes must be under 1 MB.');
        const raw=JSON.parse(await item.text());
        await unpack(raw,data=>{
          incoming=data;review.hidden=false;actions.hidden=true;recipeName.disabled=true;
          if(data.notice)message(data.notice,false,recipeStatus);
          source.textContent=[data.book.name,data.engine.fingerprint,...data.book.functions.map((fn,i)=>
            [data.book.descriptions?.[i],fn].filter(Boolean).join('\n')),
            ...data.book.formulas.map(f=>titles[f.scope]+'  /  '+f.source),
            ...(data.book.indexes?.length?['Index tabs · Importing brings in definitions only. No indexing starts on import.',
              ...data.book.indexes.map(d=>d.name+' · '+d.track+' · '+(d.enabled?'Build when indexing this field':'Manual build'))]:[])].join('\n\n');
        },{definitionsOnly:true});
      },recipeStatus);
    };
    const saveRecipe=download=>action(()=>{
      const name=recipeName.value.trim();
      if(!name)fail('Enter a recipe name.');
      const data={book:{...book,name},engine,external};
      const json=JSON.stringify(pack(data),null,2);
      if(new TextEncoder().encode(json).byteLength>1024*1024)fail('Recipes must be under 1 MB.');
      const stored=storeRecipe(JSON.stringify(pack(data)),download);
      if(stored){
        if(book.name!==data.book.name)historyDisplay?.clear();
        book=data.book;syncOptions();fieldIndex?.workChanged();
      }
      if(download){
        const a=node('a');
        a.download=(name.replace(/[^\p{L}\p{N}_-]+/gu,'-')||'recipe')+'.table.json';
        a.href=URL.createObjectURL(new Blob([json],{type:'application/json'}));
        doc.body.append(a);a.click();a.remove();
        setTimeout(()=>URL.revokeObjectURL(a.href),30000);
      }
      recipes.close();message(!stored?'Exported this copy. Another tab changed the saved recipe. Reload to see its changes.':download?'Recipe exported.':'Recipe saved in this browser.');
    },recipeStatus);
    const addBitcoin=button('add-bitcoin','Add Bitcoin formulas',()=>action(()=>{
      const pending=catalogue.definitions.filter(d=>!book.formulas.some(f=>f.scope===d.scope&&f.source===d.source));
      const formulas=[...book.formulas,...pending.map(({scope,source})=>({scope,source}))];
      return prepare({...book,name:recipeName.value,formulas},data=>{
        install(data);recipes.close();showBitcoin(catalogue.find('blocks','block_hash'));
        message(pending.length+' formulas added. Select a calculated heading or cell to inspect its formula.');
      });
    },recipeStatus));
    const library=window.GatewayTableFieldLibrary.mount({
      node,id,button,dialog,option,select,prepare,action,message,titles,access,badge,read:()=>({book,engine}),
      commit:(data,i)=>{
        if(input.value!==initialText)fail('Apply or discard your unfinished formula first.');
        install(data,i);revealField(engine.fields[i]);
      }
    });
    const openLibrary=()=>{
      if(busy)return;
      const fromRecipe=recipes.open,name=fromRecipe?recipeName.value.trim():book.name;
      if(input.value!==initialText||!name){
        message(!name?'Name your recipe first.':'Apply or discard your unfinished formula before adding fields.',
          true,fromRecipe?recipeStatus:status);
        return;
      }
      if(fromRecipe)recipes.close();
      library.open(name);
    };
    const addLibrary=menuButton('browse-library','Field library…',openLibrary,library.box);
    actions.append(addBitcoin,addLibrary,button('import','Import…',()=>file.click()),button('export','Export JSON',()=>saveRecipe(true)),
      button('save','Save',()=>saveRecipe(false),null,'tf-primary'));
    recipes.append(node('p','The current recipe is autosaved in this browser. Export formulas, functions and index tabs together. Saved rows and search data stay on this device.','tf-description'),
      recipeName,details,file,review,recipeStatus,actions);
    function openRecipe(){
      incoming=null;review.hidden=true;actions.hidden=false;recipeName.disabled=false;
      recipeName.value=book.name;
      addBitcoin.disabled=catalogue.definitions.every(d=>book.formulas.some(f=>f.scope===d.scope&&f.source===d.source));
      details.replaceChildren(node('strong',engine.fields.length+' calculated fields  ·  '+engine.functions.length+' custom functions'));
      for(const field of engine.fields){
        const item=button(null,titles[field.scope]+'   /   '+field.name,()=>{recipes.close();inspect(field.scope,null,field.name,true);},field.source);
        item.append(badge(field));details.append(item);
      }
      if(book.indexes?.length){
        details.append(node('strong','Secondary index tabs'));
        for(const d of indexTabs.list())details.append(node('div',d.name+' · '+(titles[d.group]||'Header')+' / '+d.label+
          (d.automatic?' · Automatic':' · Manual'),'tf-info'));
      }
      const identity=node('details',null,'tf-help');
      identity.append(node('summary','Recipe fingerprint'),node('div',engine.fingerprint,'tf-info'),
        node('p','Calculation IDs follow the operations and their inputs. Renaming a field keeps its calculation ID.'),
        node('div','Workbook · '+engine.calculationId,'tf-info'));
      for(const field of engine.fields)identity.append(node('div',field.scope+' / '+field.name+' · '+field.calculationId,'tf-info'));
      if(book.descriptions||book.indexes){
        const {packageHash}=pack({book,engine});
        identity.append(node('p',book.indexes?'Package SHA-256 including index tabs':'Package SHA-256 including descriptions'),node('div',packageHash,'tf-info'));
      }
      details.append(identity);
      message('',false,recipeStatus);
      recipes.showModal();recipeName.select();
    }

    let fieldIndex;
    function describeWorkbook(data){
      // Adding a tab must not change the calculation, its replay identity
      // or the source receipt. Only export the tab in the portable recipe.
      const {indexes,...recipe}=data.book;
      return {columns,config:execution(recipe,data.external),data:pack({...data,book:recipe}),fields:data.engine.fields};
    }
    function addIndexField(){
      if(busy||input.value!==initialText)fail('Apply or discard your unfinished formula in Table first.');
      const {scope,source}=catalogue.find('blocks','block_hash');
      const formulas=[...book.formulas,{scope,source}];
      return prepare({...book,formulas},data=>install(data,formulas.length-1));
    }
    const workbook=data=>data?.recipe?.child?
      run({action:'childPreview',recipe:data.recipe.child,columns,rows:[]}).then(({book})=>{
        if(!sameIdentity(data,book.data)||data.format!==format||data.runtime!==runtime||data.expressions!==expressions)
          fail('Child recipe revision changed.');
        return book;
      }):data?unpack(data,item=>{
        const result=describeWorkbook(item);
        if(data.collect!==undefined){
          if(!item.engine.fields.some(f=>f.fingerprint===data.collect&&f.name===data.recipe.name))
            fail('The selected result field has changed.');
          result.config.collect=result.data.collect=data.collect;
        }
        return result;
      }):describeWorkbook({book,engine,external});
    workbook.tables=()=>window.GatewayTableChildren?.list()||[];
    workbook.historyDisplay=historyDisplay;
    const indexTabs=definitions?.create({
      read:()=>({book,engine}),workbook,hidden:hiddenFields,
      workChanged:()=>fieldIndex?.workChanged(),
      verified:revision=>fieldIndex?.verified(revision),
      reveal:position=>fieldIndex?.reveal(position),
      commit:indexes=>{
        if(busy||input.value!==initialText)fail('Apply or discard your unfinished formula first.');
        const next={...book};
        if(indexes.length)next.indexes=indexes;
        else delete next.indexes;
        const json=JSON.stringify(pack({book:next,engine}));
        if(new TextEncoder().encode(json).byteLength>1024*1024)fail('Recipes must be under 1 MB.');
        storeRecipe(json);
        book=next;
        fieldIndex?.workChanged();
      }
    });
    if(indexTabs){
      workbook.secondary=indexTabs.secondary;
      workbook.indexTabs=indexTabs;
    }
    const api={indexTabs,get version(){return version;},get fieldIndex(){return fieldIndex;},evaluate,edit,showBitcoin,inspect,compare,access,badge,
      fields:kind=>fields(kind).filter(f=>!catalogue.includes(f)),
      definition:catalogue.find,bindPage:catalogue.bindPage,
      sourceKeys:kind=>Object.keys(catalogue.sources[kind]||{}),
      included:def=>engine.fields.some(f=>f.scope===def.scope&&f.source===def.source),
      mount(toolbar,panel){
        const chooser=root.querySelector('.sheet-field-chooser');
        const controls=toolbar.querySelector('.sheet-controls');
        tools.append(menuButton('functions','Functions',openFunctions,fnDialog));
        if(chooser&&controls){
          const actions=node('div',null,'sheet-field-actions');
          const browse=menuButton('open-library','Field library…',openLibrary,library.box);
          actions.append(start,browse,fieldList);
          chooser.append(actions);
          const dismiss=()=>{if(chooser.matches(':popover-open'))chooser.hidePopover()};
          start.addEventListener('click',dismiss,true);
          browse.addEventListener('click',dismiss,true);
          fieldList.addEventListener('change',dismiss,true);
          tools.append(controls);
        }else tools.append(start,fieldList);
        const children=window.GatewayTableChildren?.mount({doc,node,id,button,dialog,menuButton,option,columns,titles,run,indexTabs,
          functions:()=>book.functions,changed(){
            fieldIndex?.workChanged();indexTabs?.installed();redraw();
          }});
        if(children)tools.append(children.trigger);
        tools.append(menuButton('recipe','Recipes',openRecipe,recipes));
        fieldIndex=window.GatewayTableIndex?.mount({doc,tools,node,button,id,dialog,expressions,runtime,columns,
          source:catalogue.find('blocks','block_hash'),recipe:()=>({name:book.name,fields:engine.fields,fingerprint:engine.fingerprint,hidden:[...hiddenFields],tables:workbook.tables()}),
          workbook,
          add:addIndexField,inspect:f=>inspect(f.scope,f.key,f.key?null:f.name,true),message});
        tools.append(stamp);
        toolbar.append(tools);
        bar.append(scope,label,input,choices,remove,apply);
        stage.append(bar,note,status);panel.insertBefore(stage,root);
        edit(null,false);
        action(()=>{
          const json=lastStored=localStorage.getItem(storageKey);
          if(json)return unpack(JSON.parse(json),data=>{
            install(data,-1,false);
            if(data.notice)message(data.notice);
          },{definitionsOnly:true});
        });
      }};
    root.tableFormulas=api;
    return api;
  }
  return {create};
})();
