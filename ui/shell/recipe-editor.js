(function (global) {
  'use strict';
  // Draft validation and registry writes never start an index run.
  const initial = () => ({format:'gateway-recipe',version:1,id:'my-reveals',name:'My reveals',source:'bitcoin.reveal',origin:0,history:'sparse',dependencies:[],tables:[{name:'reveals',key:'id'}],steps:[{op:'write',table:'reveals',row:{id:{field:['ref']}}}]});
  const keys = (o, allowed) => o && typeof o === 'object' && !Array.isArray(o) && Object.keys(o).every(k => allowed.includes(k));
  const path = e => keys(e,['field']) && Array.isArray(e.field) && e.field.length && e.field.every(x => typeof x === 'string' && x && !x.includes('.')) ? e.field.join('.') : null;
  const fromPath = (s, label) => {
    const pieces=s.split('.');
    if (!s || pieces.some(x=>!x)) throw new Error(label+' needs a dot-separated field path.');
    return {field:pieces};
  };
  const call=(name,...args)=>({call:name,args});
  const literal=value=>({literal:value});
  const field=(...parts)=>({field:parts});
  const variable=name=>({variable:name});
  const same=(a,b)=>JSON.stringify(a)===JSON.stringify(b);
  const scalar=value=>value===null || typeof value==='string' || typeof value==='boolean' || typeof value==='number' && Number.isSafeInteger(value);
  const comparable=scalar;
  function toGuided(d) {
    if (!keys(d,['format','version','id','name','source','origin','history','dependencies','exports','tables','steps']) || d.format!=='gateway-recipe' || d.version!==1 || !['bitcoin.reveal','bitcoin.transaction'].includes(d.source) || d.history!=='sparse' || !Array.isArray(d.dependencies) || d.dependencies.length>1 || (Object.hasOwn(d,'exports')&&(!Array.isArray(d.exports)||d.exports.length!==1)) || (d.dependencies.length&&d.exports?.length) || !Array.isArray(d.tables) || d.tables.length!==1 || !Array.isArray(d.steps)) return null;
    const table=d.tables[0];
    if (!keys(table,['name','key','on_conflict']) || typeof table.name!=='string' || typeof table.key!=='string' || !table.name || !table.key || table.on_conflict!==undefined && table.on_conflict!=='identical') return null;
    const dep=d.dependencies[0], exp=d.exports?.[0];
    const supportedType=t=>['text','bool','integer','null'].includes(t);
    if (dep&&(!keys(dep,['name','instance','revision','semantic_hash','export','coverage','type'])||dep.coverage!=='same_block'||![dep.name,dep.instance,dep.revision,dep.semantic_hash,dep.export].every(x=>typeof x==='string'&&x)||!supportedType(dep.type))) return null;
    if (exp&&(!keys(exp,['name','kind','table','column','type'])||exp.kind!=='same_block'||exp.table!==table.name||typeof exp.name!=='string'||!exp.name||typeof exp.column!=='string'||!exp.column||!supportedType(exp.type))) return null;
    let write=d.steps[d.steps.length-1], lookupColumn='', filterEnd=d.steps.length-1;
    if(dep){
      if(d.steps.length<3)return null;
      filterEnd=d.steps.length-3;const binding=d.steps[filterEnd],guard=d.steps[filterEnd+1],keyExpr=write?.row?.[table.key];
      if(!keys(binding,['op','as','value'])||binding.op!=='let'||binding.as!=='dependency_value'||!keys(guard,['op','test'])||guard.op!=='require'||!same(guard.test,call('valid',variable('dependency_value')))||!path(keyExpr)||!same(binding.value,call('dependency.lookup',literal(dep.name),keyExpr)))return null;
      const candidates=Object.keys(write?.row||{}).filter(x=>x!==table.key&&same(write.row[x],variable('dependency_value')));
      if(candidates.length!==1)return null;lookupColumn=candidates[0];
    }
    const filters=[];let metadataCount=0;
    for(let i=0;i<filterEnd;i++){
      let mode='field',key='',filterPath='',step=d.steps[i],metadataVariable='';
      if(step?.op==='let'){
        metadataCount++;metadataVariable=metadataCount===1?'metadata_value':'metadata_value_'+metadataCount;
        const val=step.value;key=val?.args?.[0]?.args?.[1]?.literal;
        const expected=call('cbor.scalar',call('cbor.key',call('cbor.decode',field('metadata_hex')),literal(key)));
        if(!keys(step,['op','as','value'])||step.as!==metadataVariable||typeof key!=='string'||!key||!same(val,expected))return null;
        step=d.steps[++i];mode='metadata';
      }
      const test=step?.test,equals=test?.args?.[1],operand=equals?.args?.[0],value=equals?.args?.[1];
      if(!keys(step,['op','test'])||step.op!=='require'||!keys(test,['call','args'])||test.call!=='and'||!Array.isArray(test.args)||test.args.length!==2||!keys(value,['literal'])||!Object.hasOwn(value,'literal')||!scalar(value.literal))return null;
      if(mode==='metadata'){
        const v=variable(metadataVariable);if(!same(test,call('and',call('valid',v),call('eq',v,value))))return null;
      }else if(Array.isArray(operand?.field)&&operand.field.length===4&&same(operand.field.slice(0,3),['properties','attributes','traits'])&&typeof operand.field[3]==='string'&&operand.field[3]){
        mode='trait';key=operand.field[3];if(!same(test,call('and',call('present',operand),call('eq',operand,value))))return null;
      }else{
        filterPath=path(operand);if(!filterPath||!comparable(value.literal)||!same(test,call('and',call('present',operand),call('eq',operand,value))))return null;
      }
      filters.push({mode,path:filterPath,key,value:JSON.stringify(value.literal)});if(filters.length>32)return null;
    }
    if(!keys(write,['op','table','row'])||write.op!=='write'||write.table!==table.name||!keys(write.row,Object.keys(write.row||{})))return null;
    const cols=Object.keys(write.row),keyPath=path(write.row[table.key]);
    if(!keyPath||cols.length<1||cols.length>128||!cols.includes(table.key)||exp&&!cols.includes(exp.column))return null;
    const columns=[];for(const name of cols){if(name===table.key||name===lookupColumn)continue;const fieldPath=path(write.row[name]);if(!fieldPath)return null;columns.push({name,path:fieldPath});}
    if(typeof d.id!=='string'||typeof d.name!=='string'||!Number.isSafeInteger(d.origin)||d.origin<0)return null;
    const first=filters[0]||{mode:'field',path:'',key:'',value:''},column=columns[0]||{name:'',path:''};
    if(d.source==='bitcoin.transaction'&&filters.some(f=>f.mode!=='field'))return null;
    return {source:d.source,id:d.id,name:d.name,origin:String(d.origin),table:table.name,key:table.key,keyPath,filterMode:first.mode,filterPath:first.path,filterKey:first.key,filterValue:first.value,extraFilters:filters.slice(1),valueColumn:column.name,valuePath:column.path,extraColumns:columns.slice(1),exportName:exp?.name||'',exportColumn:exp?.column||'',exportType:exp?.type||'',dependencyName:dep?.name||'',dependencyInstance:dep?.instance||'',dependencyRevision:dep?.revision||'',dependencySemanticHash:dep?.semantic_hash||'',dependencyExport:dep?.export||'',dependencyType:dep?.type||'',lookupColumn,...(table.on_conflict?{conflict:table.on_conflict}:{})};
  }
  function fromGuided(g) {
    const source=g.source||'bitcoin.reveal';
    if(!['bitcoin.reveal','bitcoin.transaction'].includes(source))throw new Error('Choose a supported source.');
    const origin=Number(g.origin),mode=g.filterMode||'field',extras=g.extraFilters||[],extraColumns=g.extraColumns||[];
    if (!g.id.trim() || !g.name.trim()) throw new Error('ID and name are required.');
    if (!/^\d+$/.test(g.origin) || !Number.isSafeInteger(origin)) throw new Error('Origin must be a non-negative whole block height.');
    if (!g.table.trim() || !g.key.trim()) throw new Error('Table and key column are required.');
    if(!['','identical'].includes(g.conflict||''))throw new Error('Choose a supported duplicate-key policy.');
    if (!['field','metadata','trait'].includes(mode)) throw new Error('Choose a supported filter type.');
    if (!Array.isArray(extras)||extras.length>31||!Array.isArray(extraColumns)||extraColumns.length>126) throw new Error('Too many filters or output columns.');
    const firstFilter={mode,path:g.filterPath||'',key:g.filterKey||'',value:g.filterValue||''},subject=f=>f.mode==='field'?f.path:f.key;
    if(extras.length&&!subject(firstFilter)&&!firstFilter.value)throw new Error('Complete the first filter before adding more filters.');
    const filters=(subject(firstFilter)||firstFilter.value)?[firstFilter,...extras]:[];
    if(source==='bitcoin.transaction'&&filters.some(f=>f.mode!=='field'))throw new Error('Metadata and property filters require the reveal source.');
    const columns=(g.valueColumn||g.valuePath)?[{name:g.valueColumn,path:g.valuePath},...extraColumns]:[];
    if(extraColumns.length&&!columns.length)throw new Error('Complete the first output column before adding more columns.');
    const row=Object.create(null);row[g.key]=fromPath(g.keyPath,'Key field');
    for(const col of columns){if(!col?.name||!col?.path)throw new Error('Provide both a value column and its field path, or leave both blank.');if(Object.hasOwn(row,col.name))throw new Error('Output column names must be distinct.');row[col.name]=fromPath(col.path,'Value field');}
    const depFields=['dependencyName','dependencyInstance','dependencyRevision','dependencySemanticHash','dependencyExport','dependencyType','lookupColumn'],hasDep=depFields.some(k=>!!g[k]);
    const exportFields=['exportName','exportColumn','exportType'],hasExport=exportFields.some(k=>!!g[k]);
    const validID=x=>/^[a-z0-9][a-z0-9_-]{0,63}$/.test(x||''),validHash=x=>/^[0-9a-f]{64}$/.test(x||''),validType=x=>['text','bool','integer','null'].includes(x);
    if(hasDep){
      if(!validID(g.dependencyName)||!validID(g.dependencyInstance)||g.dependencyInstance===g.id||!validID(g.dependencyExport)||!validHash(g.dependencyRevision)||!validHash(g.dependencySemanticHash)||!validType(g.dependencyType)||!g.lookupColumn||Object.hasOwn(row,g.lookupColumn))throw new Error('Dependency needs a different parent, alias, export, immutable revision, fingerprint, scalar type and distinct output column.');
      if(hasExport)throw new Error('Chained exports require raw JSON.');
    }
    if(Object.keys(row).length+(hasDep?1:0)>128)throw new Error('Too many output columns.');
    if(hasExport&&(!validID(g.exportName)||!g.exportColumn||!Object.hasOwn(row,g.exportColumn)||!validType(g.exportType)))throw new Error('Export needs a name, an existing output column and a scalar type.');
    const steps=[];let metadataCount=0;
    for(const f of filters){
      if(!f||!['field','metadata','trait'].includes(f.mode))throw new Error('Choose a supported filter type.');
      const target=subject(f);if(!target||!f.value)throw new Error('Provide both the filter field or key and JSON value.');
      let value;try{value=JSON.parse(f.value);}catch{throw new Error('Filter value must be valid JSON, such as "text", 5 or true.');}
      if(!guidableJSON(f.value))throw new Error('This JSON value cannot be represented safely in guided controls; use raw JSON.');
      if(f.mode!=='field'&&!scalar(value))throw new Error('Metadata and trait filters support text, boolean, null or safe integer values in guided controls.');
      if(f.mode==='field'&&!comparable(value))throw new Error('Field filters support text, boolean, null or safe integer values. Decimal comparisons are not supported.');
      let operand;
      if(f.mode==='metadata'){
        metadataCount++;const name=metadataCount===1?'metadata_value':'metadata_value_'+metadataCount;operand=variable(name);
        steps.push({op:'let',as:name,value:call('cbor.scalar',call('cbor.key',call('cbor.decode',field('metadata_hex')),literal(f.key)))});
        steps.push({op:'require',test:call('and',call('valid',operand),call('eq',operand,literal(value)))});
      }else{
        operand=f.mode==='trait'?field('properties','attributes','traits',f.key):fromPath(f.path,'Filter field');
        steps.push({op:'require',test:call('and',call('present',operand),call('eq',operand,literal(value)))});
      }
    }
    if(hasDep){steps.push({op:'let',as:'dependency_value',value:call('dependency.lookup',literal(g.dependencyName),row[g.key])});steps.push({op:'require',test:call('valid',variable('dependency_value'))});row[g.lookupColumn]=variable('dependency_value');}
    steps.push({op:'write',table:g.table,row});
    const dependencies=hasDep?[{name:g.dependencyName,instance:g.dependencyInstance,revision:g.dependencyRevision,semantic_hash:g.dependencySemanticHash,export:g.dependencyExport,coverage:'same_block',type:g.dependencyType}]:[];
    const result={format:'gateway-recipe',version:1,id:g.id,name:g.name,source,origin,history:'sparse',dependencies,tables:[{name:g.table,key:g.key}],steps};
    if(g.conflict)result.tables[0].on_conflict=g.conflict;
    if(hasExport)result.exports=[{name:g.exportName,kind:'same_block',table:g.table,column:g.exportColumn,type:g.exportType}];return result;
  }

  async function defaultRequest(action, body, {signal}={}) {
    const options=body===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)};
    const response=await fetch('/api/v1/index/recipes'+action,{...options,signal}), value=await response.json();
    if (!response.ok) {const error=new Error(value.error||'Recipe request failed ('+response.status+').');if(typeof value.pointer==='string')error.pointer=value.pointer;throw error;}
    return value;
  }
  // Guided edits use JavaScript values, so refuse any document where parsing
  // would collapse duplicate keys or change a numeric token on re-encoding.
  // Raw validation, saving and export preserve the original text instead.
  function guidableJSON(text) {
    let i=0;
    const ws=()=>{while (/\s/.test(text[i]||'') && i<text.length) i++;};
    const string=()=>{const start=i++; while(i<text.length){if(text[i]==='\\'){i+=2;continue;}if(text[i++]==='"')return JSON.parse(text.slice(start,i));}throw new Error('string');};
    function value(depth) {
      if(depth>128) throw new Error('depth'); ws(); const c=text[i];
      if(c==='"'){string();return;}
      if(c==='{'){i++;const seen=new Set();ws();if(text[i]==='}'){i++;return;}while(true){ws();const key=string();if(seen.has(key))throw new Error('duplicate');seen.add(key);ws();if(text[i++]!==':')throw new Error('object');value(depth+1);ws();const end=text[i++];if(end==='}')return;if(end!==',')throw new Error('object');}}
      if(c==='['){i++;ws();if(text[i]===']'){i++;return;}while(true){value(depth+1);ws();const end=text[i++];if(end===']')return;if(end!==',')throw new Error('array');}}
      const number=/^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/.exec(text.slice(i));
      if(number){const token=number[0],n=Number(token);if(!Number.isFinite(n)||Number.isInteger(n)&&!Number.isSafeInteger(n)||JSON.stringify(n)!==token)throw new Error('number');i+=token.length;return;}
      for(const keyword of ['true','false','null'])if(text.startsWith(keyword,i)){i+=keyword.length;return;}
      throw new Error('value');
    }
    try {value(0);ws();return i===text.length;} catch {return false;}
  }
  function cataloguePaths(catalogue,sourceID='bitcoin.reveal') {
    if (catalogue?.version!==1 || !Array.isArray(catalogue.sources)) return [];
    const source=catalogue.sources.find(x=>x?.id===sourceID);
    if (!Array.isArray(source?.fields)) return [];
    return [...new Set(source.fields.filter(f=>!f.dynamic_tail && Array.isArray(f.path) && f.path.length && f.path.every(p=>typeof p==='string' && p && !p.includes('.'))).map(f=>f.path.join('.')))];
  }
  function mount(root, {request=defaultRequest,onSaved,confirmDiscard=message=>global.confirm?.(message)===true}={}) {
    if (!root) return;
    const documentFormat=global.GatewayRecipeDocument;
    if(!documentFormat)throw Error('Recipe document support is unavailable.');
    // The workspace reparents these mounted controls into its right-hand tool
    // pages. Keep their identity and event handlers independent of DOM position.
    const controls=new Map([...root.querySelectorAll?.('[data-recipe]')||[]].map(node=>[node.dataset.recipe,node]));
    const q=id=>controls.get(id)||root.querySelector('[data-recipe="'+id+'"]'), names=['source','id','name','origin','table','key','keyPath','conflict','filterMode','filterPath','filterKey','filterValue','valueColumn','valuePath','exportName','exportColumn','exportType','dependencyName','dependencyInstance','dependencyRevision','dependencySemanticHash','dependencyExport','dependencyType','lookupColumn'];
    const raw=q('raw'), status=q('status'), guided=q('guided'), saveNote=q('save-note');
    const openHelp=(id='start-here')=>{for(const panel of toolPanels())panel.open=false;root.dispatchEvent(new global.CustomEvent('gateway:recipe-help',{bubbles:true,detail:{id,anchor:root.querySelector('.recipe-editor-help>summary')}}));};
    root.addEventListener?.('click',event=>{const button=event.target.closest?.('[data-recipe-help]');if(button){event.preventDefault();openHelp(button.dataset.recipeHelp);}});
    root.addEventListener?.('keydown',event=>{if(event.key==='F1'&&!event.ctrlKey&&!event.metaKey&&!event.altKey){event.preventDefault();openHelp('start-here');}});
    // These are view panels only. Opening a panel never replaces the draft.
    const toolPanels=()=>[...root.querySelectorAll('.recipe-popover,.flow-details')];
    root.addEventListener?.('toggle',event=>{if(!event.target.matches?.('.recipe-popover,.flow-details')||!event.target.open)return;for(const panel of toolPanels())if(panel!==event.target)panel.open=false;sizeToolPanels();},true);
    root.addEventListener?.('keydown',event=>{if(event.key!=='Escape')return;const panel=event.target.closest?.('.recipe-popover[open],.flow-details[open]')||toolPanels().find(panel=>panel.open);if(!panel)return;event.preventDefault();event.stopPropagation();panel.open=false;panel.querySelector(':scope > summary')?.focus();});
    function sizeToolPanels(){
      if(root.dataset.toolsAttached==='true')return;
      if(!root.getBoundingClientRect)return;const bounds=root.getBoundingClientRect();if(!bounds.height)return;
      const toolbar=root.querySelector('.recipe-commandbar');
      if(toolbar?.getClientRects().length)root.style.setProperty('--recipe-toolbar-bottom',Math.ceil(toolbar.getBoundingClientRect().bottom-bounds.top)+'px');
      for(const body of root.querySelectorAll('.recipe-popover-body,.flow-popover-body')){
        const anchor=body.closest('.recipe-commandbar,.flow-workbar');if(!anchor?.getClientRects().length)continue;
        body.style.maxHeight=Math.max(0,Math.min(520,Math.floor(bounds.bottom-anchor.getBoundingClientRect().bottom-14)))+'px';
      }
    }
    // The upper workspace may be much shorter than the browser viewport. Keep
    // focus scrolling inside each optional tool panel, not the recipe shell.
    if(global.ResizeObserver){const toolBounds=new global.ResizeObserver(sizeToolPanels);toolBounds.observe(root);const toolbar=root.querySelector('.recipe-commandbar');if(toolbar)toolBounds.observe(toolbar);}
    function paintStatusLabel(){
      const label=q('status-label'),summary=q('draft-status')?.querySelector(':scope > summary');if(!label||!summary)return;
      const message=saveNote.textContent||status.textContent||'',state=q('draft-state')?.textContent||'';
      label.textContent=root.dataset.draftDirty==='true'?'Unsaved changes':/Saved revision loaded/.test(state)?'Saved':'New draft';
      if(/^(Validation:|Save:|Load:|JSON:|Import:|Cannot export:|Complete the flow)/.test(message)||saveNote.textContent)label.textContent='Needs attention';
      else if(/^Validated by/.test(message))label.textContent='Validated';
      summary.title=[state,message].filter(Boolean).join('\n');summary.setAttribute('aria-label','Draft status: '+label.textContent);
    }
    if(global.MutationObserver){const statusChanges=new global.MutationObserver(paintStatusLabel);for(const node of [status,saveNote])statusChanges.observe(node,{childList:true,characterData:true,subtree:true});}
    let identitySnapshot=null;
    function showIdentity(result,saved){const panel=q('identity');if(!panel)return;identitySnapshot=null;panel.hidden=true;if(typeof result?.recipe_json!=='string'||!(/^[0-9a-f]{64}$/.test(result.json_sha256||'')))return;const id=documentFormat.read(result.recipe_json).id;identitySnapshot={id,json:result.recipe_json,revision:result.revision};q('identity-label').textContent=(saved?'Last saved JSON':'Last compiler-produced JSON')+' for '+id+(result.validated===false?' · not validated by this interpreter':'');q('identity-semantic').textContent=result.semantic_hash||'Unknown';q('identity-revision').textContent=result.revision||'Unknown';q('identity-json').textContent=result.json_sha256;panel.hidden=false;}
    function clearIdentity(){identitySnapshot=null;if(q('identity'))q('identity').hidden=true;}
    q('export-exact')?.addEventListener('click',()=>{if(!identitySnapshot)return;const url=URL.createObjectURL(new Blob([identitySnapshot.json],{type:'application/json'})),link=document.createElement('a');link.href=url;link.download=identitySnapshot.id+'.'+String(identitySnapshot.revision||'compiled').slice(0,12)+'.json';link.click();setTimeout(()=>URL.revokeObjectURL(url),0);});
    let model=initial(), revision=0, base=null, pendingGuided=false, busy=false, importing=false, importEpoch=0, requestEpoch=0, libraryEpoch=0, selectionEpoch=0, libraryItems=[], parentEpoch=0, parentSnapshot=null, extraFilters=[], extraColumns=[], catalogue=null, cleanText='';
    let metadataContext=null,metadataImported=null,metadataPrepared=null,metadataInspectEpoch=0,metadataPath=[],metadataOffset=0,metadataNext=null,inspectedSnapshot=null;
    const metadataSnapshot=()=>q('metadata-inspect-source')?.value==='prepared'?metadataPrepared:metadataImported;
    const metadataOpaqueNote=paths=>Array.isArray(paths)&&paths.length?' '+paths.length+' CBOR-only field'+(paths.length===1?' is':'s are')+' preserved in CBOR exports and available in the inspector, but omitted from JSON downloads.':'';
    function resetMetadataInspection(){
      ++metadataInspectEpoch;inspectedSnapshot=null;metadataPath=[];metadataOffset=0;metadataNext=null;
      for(const name of ['metadata-breadcrumbs','metadata-node','metadata-children'])q(name)?.replaceChildren();
      for(const name of ['metadata-document-status','metadata-inspect-status','metadata-page','metadata-raw','metadata-raw-note'])if(q(name))q(name).textContent='';
      if(q('metadata-path'))q('metadata-path').value='[]';
      for(const name of ['metadata-previous','metadata-next'])if(q(name))q(name).disabled=true;
    }
    function refreshMetadataSources(preferred,inspect=false){
      const select=q('metadata-inspect-source');if(!select)return;const selected=preferred||select.value,doc=root.ownerDocument;select.replaceChildren();
      for(const [value,snapshot]of [['imported',metadataImported],['prepared',metadataPrepared]])if(snapshot){const item=doc.createElement('option');item.value=value;item.textContent=value==='imported'?'Imported file: '+snapshot.name:'Prepared export snapshot';select.append(item);}
      if(!select.children.length){const item=doc.createElement('option');item.value='';item.textContent='Import metadata or preview an export';select.append(item);}
      if([...select.children].some(item=>item.value===selected))select.value=selected;
      select.disabled=!metadataImported&&!metadataPrepared;
      for(const name of ['metadata-inspect-root','metadata-inspect-recipe','metadata-path-open','metadata-path'])if(q(name))q(name).disabled=select.disabled;
      resetMetadataInspection();
      if(inspect&&q('metadata-explorer')?.open)inspectMetadata([],0);
    }
    function clearMetadata(){metadataContext=metadataImported=metadataPrepared=null;refreshMetadataSources();if(q('metadata-status'))q('metadata-status').textContent='CBOR exports contain this document tree with typed fields at gateway.recipe. Importing or previewing does not save a recipe or create an inscription.';}
    const metadataSegment=part=>typeof part==='string'||Number.isSafeInteger(part)&&part>=0||part&&typeof part==='object'&&!Array.isArray(part)&&(Object.keys(part).length===1&&part.tag===true||Object.keys(part).length===2&&Number.isSafeInteger(part.entry)&&part.entry>=0&&['key','value'].includes(part.part));
    const metadataSegmentLabel=part=>typeof part==='string'?part:typeof part==='number'?'['+part+']':part.tag?'Tag content':'Entry '+part.entry+' '+part.part;
    async function inspectMetadata(path=metadataPath,offset=0){
      const snapshot=metadataSnapshot(),target=q('metadata-node');if(!snapshot||!target)return;
      if(!Array.isArray(path)||!path.every(metadataSegment)){q('metadata-inspect-status').textContent='Use a JSON path array with text keys, array indexes, map entries or tag content.';return;}
      const ticket=++metadataInspectEpoch,requested=JSON.parse(JSON.stringify(path));inspectedSnapshot=snapshot;q('metadata-inspect-status').textContent='Reading actual CBOR node…';
      try{
        const result=await request('/metadata',{action:'inspect',metadata_hex:snapshot.hex,path:requested,offset,limit:25});
        if(ticket!==metadataInspectEpoch||snapshot!==metadataSnapshot())return;
        if(!result.node||typeof result.node.type!=='string'||!Array.isArray(result.children))throw Error('Invalid CBOR inspection response.');
        const doc=root.ownerDocument,make=(tag,text)=>{const node=doc.createElement(tag);node.textContent=text;return node;};
        const action=(text,run)=>{const button=make('button',text);button.type='button';button.addEventListener('click',run);return button;};
        metadataPath=Array.isArray(result.path)?result.path:requested;metadataOffset=result.offset||0;metadataNext=Number.isSafeInteger(result.next_offset)?result.next_offset:null;q('metadata-path').value=JSON.stringify(metadataPath);
        const crumbs=q('metadata-breadcrumbs');crumbs.replaceChildren(action('Metadata',()=>inspectMetadata([],0)));
        metadataPath.forEach((part,index)=>{crumbs.append(make('span','›'),action(metadataSegmentLabel(part),()=>inspectMetadata(metadataPath.slice(0,index+1),0)));});
        const documentStatus=q('metadata-document-status');documentStatus.dataset.invalid=String(result.document_status==='invalid');documentStatus.textContent=result.document_status==='valid'?'Valid Gateway recipe document · version '+result.version:result.document_status==='absent'?'No Gateway recipe in this metadata.':'Recipe document is invalid: '+(result.document_error||'Unrecognized or invalid recipe metadata.')+' Inspection does not import it.';
        const typeInfo=(result.node.tag!==undefined?' · tag '+result.node.tag:'')+(result.node.float_width?' · '+result.node.float_width+' bits · '+result.node.float_bits:'');
        target.replaceChildren(make('strong',result.node.type+typeInfo+' · '+result.node.raw_bytes+' CBOR bytes'+(result.node.child_count?' · '+result.node.child_count+' child entries':'')),make('pre',result.node.display||''));
        const children=q('metadata-children');children.replaceChildren();
        for(const child of result.children){
          const row=action('',()=>inspectMetadata([...metadataPath,child.segment],0));row.className='recipe-metadata-child';row.dataset.metadataLabel=child.label;row.dataset.metadataSegment=JSON.stringify(child.segment);row.setAttribute('aria-label','Inspect '+child.label+' ('+child.type+')');row.append(make('strong',child.label),make('span',child.type),make('small',child.display||''));
          const entry=make('div','');entry.className='recipe-metadata-entry';entry.append(row);if(child.key_segment!==undefined){const key=action('Key',()=>inspectMetadata([...metadataPath,child.key_segment],0));key.setAttribute('aria-label','Inspect CBOR key for '+child.label);entry.append(key);}children.append(entry);
        }
        const total=Number.isSafeInteger(result.total_children)?result.total_children:result.node.child_count||0;q('metadata-page').textContent=total?(metadataOffset+1)+'–'+Math.min(total,metadataOffset+result.children.length)+' of '+total+' entries':'No child entries';q('metadata-previous').disabled=metadataOffset===0;q('metadata-next').disabled=metadataNext===null;
        q('metadata-raw').textContent=result.node.raw_hex||'';q('metadata-raw-note').textContent=result.node.raw_truncated?'Showing the first 4,096 raw bytes of this '+result.node.raw_bytes+'-byte CBOR node.':'Exact raw CBOR bytes for this node.';
        q('metadata-inspect-status').textContent=(snapshot===metadataPrepared&&snapshot.recipeJSON!==raw.value?'This prepared export is from an earlier draft. Preview again to inspect current edits. ':'')+'Types, children and values are read from the selected CBOR snapshot.';
      }catch(e){if(ticket===metadataInspectEpoch&&snapshot===metadataSnapshot())q('metadata-inspect-status').textContent='CBOR inspection: '+e.message;}
    }
    q('metadata-inspect-source')?.addEventListener('change',()=>{resetMetadataInspection();inspectMetadata([],0);});
    q('metadata-explorer')?.addEventListener('toggle',event=>{if(event.target.open&&metadataSnapshot()!==inspectedSnapshot)inspectMetadata([],0);});
    q('metadata-inspect-root')?.addEventListener('click',()=>inspectMetadata([],0));
    q('metadata-inspect-recipe')?.addEventListener('click',()=>inspectMetadata(['gateway','recipe'],0));
    function openMetadataPath(){try{inspectMetadata(JSON.parse(q('metadata-path').value),0);}catch(e){q('metadata-inspect-status').textContent='CBOR path must be a JSON array.';}}
    q('metadata-path-open')?.addEventListener('click',openMetadataPath);
    q('metadata-path')?.addEventListener('keydown',event=>{if(event.key==='Enter'){event.preventDefault();openMetadataPath();}});
    q('metadata-previous')?.addEventListener('click',()=>inspectMetadata(metadataPath,Math.max(0,metadataOffset-25)));
    q('metadata-next')?.addEventListener('click',()=>{if(metadataNext!==null)inspectMetadata(metadataPath,metadataNext);});
    const hasChanges=()=>pendingGuided||raw.value!==cleanText;
    let lastDraftText, lastPending;
    function notifyDraftChange(){
      if(lastDraftText===raw.value&&lastPending===pendingGuided)return;
      lastDraftText=raw.value;
      lastPending=pendingGuided;
      if(global.CustomEvent)root.dispatchEvent(new global.CustomEvent('gateway:recipe-draft-changed'));
    }
    function paintDraft(){notifyDraftChange();const state=q('draft-state');if(!state)return;const changed=hasChanges();root.dataset.draftDirty=String(changed);state.textContent=(base?'Editing '+(model.name||base.id):'New recipe draft')+' · '+(changed?'Unsaved changes':base?'Saved revision loaded':'Not saved')+'.';state.title=state.textContent;paintStatusLabel();}
    function cleanDraft(){cleanText=raw.value;paintDraft();}
    function closeLibrary(restoreFocus){const library=q('library');if(!library)return;const doc=root.ownerDocument,active=doc.activeElement,moveFocus=restoreFocus===undefined?doc.hasFocus()&&library.contains(active)&&active!==library.querySelector(':scope > summary'):restoreFocus;library.open=false;if(moveFocus)root.querySelector('#recipe-heading')?.focus();}
    function replaceDraft(action){if(!hasChanges())return true;const allowed=confirmDiscard(action+'? Your unsaved recipe changes will be replaced. Choose Cancel to keep editing.');if(!allowed){status.textContent='Unsaved changes kept. Continue editing or export the draft before replacing it.';}return allowed;}
    q('saved').size=4;
    function describeSelection(){const note=q('library-status');if(!note)return;const item=libraryItems.find(item=>item.recipe.id===q('saved').value);note.textContent=item?'Selected: '+item.recipe.name+' · '+item.recipe.id+(item.recipe.source?' · '+item.recipe.source:'')+(item.revision?' · revision '+item.revision.slice(0,12):'')+(item.validated===false?' · review required':'')+'. Load to edit; selection alone keeps your current draft.':libraryItems.length?libraryItems.length+' saved recipe'+(libraryItems.length===1?'':'s')+'. Choose one, then load it to edit.':'No saved recipes yet. Start a flow or import JSON, then save it here.';}
    function sourceFields(){const paths=cataloguePaths(catalogue,q('source').value);if(!paths.length)return;const doc=root.ownerDocument;q('field-list').replaceChildren(...paths.map(path=>{const option=doc.createElement('option');option.value=path;return option;}));}
    const workButtons=['validate','save','load','refresh'];
    function paintBusy() { for (const name of workButtons) q(name).disabled=busy||importing; q('load').disabled=busy||importing||!q('saved').value;for(const name of ['metadata-import','metadata-export','metadata-preview','metadata-clear'])if(q(name))q(name).disabled=busy||importing; }
    function setBusy(value) { busy=value; paintBusy(); }
    function cancelImport() { importEpoch++; importing=false; paintBusy(); }
    const draftPayload=()=>({recipe_json:raw.value});
    function draft() {
      if (importing) throw new Error('Wait for the import to finish.');
      if (pendingGuided) throw new Error(root.dataset.flowActive==='true' ? 'Complete the flow connections and configuration before validating or saving.' : 'Apply guided changes before validating or saving.');
      return documentFormat.read(raw.value);
    }
    function guidedChanged(){cancelImport();revision++;pendingGuided=true;paintDraft();status.textContent='Apply guided changes before validating or saving.';}
    const flowEditor=q('flow')&&global.GatewayRecipeFlowEditor?.mount(q('flow'),{
      getCatalogue:()=>catalogue,
      onNew(definition){if(!replaceDraft('Start a new flow'))return;clearMetadata();cancelImport();revision++;base=null;model=definition;showModel(true);cleanDraft();closeLibrary();},
      onChange(definition,error){
        cancelImport();revision++;root.dataset.flowActive='true';pendingGuided=!!error;
        if(error){paintDraft();status.textContent=error.message||String(error);return;}
        model=definition;raw.value=documentFormat.write(model,raw.value);
        paintDraft();
        status.textContent='Flow changes applied to the executable JSON draft. Review and save before running.';
      }
    });
    // One toolbar owns the existing controls. Moving these elements preserves
    // their listeners, form state, and executable-draft behaviour.
    const syncFlowTools=consolidateFlowTools();
    function consolidateFlowTools(){
      if(!flowEditor)return ()=>{};
      const bar=root.querySelector('.recipe-commandbar'),host=q('flow'),header=host?.querySelector('.flow-main-toolbar');
      if(!bar||!header)return ()=>{};
      const doc=root.ownerDocument,makeMenu=(label,kind)=>{
        const panel=doc.createElement('details'),summary=doc.createElement('summary'),body=doc.createElement('div');
        panel.className='recipe-popover recipe-canvas-menu';panel.dataset.canvasTool=kind;summary.textContent=label;summary.title=kind==='find'?'Find and navigate graph nodes and connections':'Flow mode, starters and undo';body.className='recipe-popover-body';panel.append(summary,body);bar.insertBefore(panel,q('draft-status'));return {panel,body};
      };
      const flowMenu=makeMenu('Flow','flow');flowMenu.body.append(header);
      const findMenu=makeMenu('Find','find'),modeTools=[];
      const sections=[...host.querySelectorAll('.flow-simple,.flow-program')];if(!sections.length)sections.push(host);
      for(const section of sections){
        const workbar=section.querySelector('.flow-workbar'),details=workbar?.querySelector('.flow-details');if(!workbar||!details)continue;
        const summary=details.querySelector(':scope > summary');summary.textContent='Edit';summary.title='Recipe identity, nodes and tools';
        details.dataset.canvasTool='edit';bar.insertBefore(details,findMenu.panel);findMenu.body.append(workbar);modeTools.push({section,workbar,details});
      }
      const menus=bar.querySelector('.recipe-menubar');
      if(menus){for(const item of [menus.querySelector('.recipe-file-actions'),...modeTools.map(t=>t.details),q('library'),flowMenu.panel,findMenu.panel,q('code'),menus.querySelector('.recipe-editor-help')])if(item)menus.append(item);}
      for(const panel of menus?.children||[]){const name=panel.querySelector(':scope>summary')?.textContent?.trim().toLowerCase();if(!['file','edit','recipes','flow','find','json'].includes(name))continue;const body=panel.querySelector(':scope>.recipe-popover-body,:scope>.flow-popover-body');if(body&&!body.querySelector('.recipe-context-help')){const help=root.ownerDocument.createElement('button');help.type='button';help.className='recipe-context-help';help.dataset.recipeHelp='menus-'+name;help.textContent='Help with '+name[0].toUpperCase()+name.slice(1);body.append(help);}}
      bar.dataset.unified='true';
      flowMenu.body.addEventListener('click',event=>{if(event.target.closest('button')?.textContent==='New flow'&&root.dataset.toolsAttached!=='true'){flowMenu.panel.open=false;[...host.querySelectorAll('.flow-canvas')].find(node=>node.getClientRects().length)?.focus();}});
      findMenu.body.addEventListener('change',event=>{if(event.target.matches('select')&&root.dataset.toolsAttached!=='true'){findMenu.panel.open=false;findMenu.panel.querySelector('summary').focus();}});
      findMenu.body.addEventListener('click',event=>{if(event.target.closest('button')&&root.dataset.toolsAttached!=='true'){findMenu.panel.open=false;findMenu.panel.querySelector('summary').focus();}});
      return active=>{
        for(const {section,workbar,details}of modeTools){const visible=active&&!section.hidden;workbar.hidden=!visible;details.hidden=!visible;details.open=root.dataset.toolsAttached==='true'||details.open&&visible;}
        findMenu.panel.hidden=!active;if(!active&&root.dataset.toolsAttached!=='true')findMenu.panel.open=false;sizeToolPanels();
      };
    }
    const orderedHost=q('ordered'),orderedEditor=orderedHost&&global.GatewayOrderedRecipeEditor?.mount(orderedHost,{onChange:guidedChanged,getCatalogue:()=>catalogue,readParent:id=>request('?id='+encodeURIComponent(id)),onApply(){
      cancelImport();revision++;try{model=orderedEditor.definition();showModel();status.textContent='Ordered changes applied to the JSON draft.';}catch(e){status.textContent=e.message;}
    }});
    function applyValidatedDraft(text,result,fromWizard){
      if(busy||importing)throw Error('Wait for the current recipe operation to finish before replacing the draft.');
      const candidate=documentFormat.read(text);
      if(fromWizard){
        if(!result?.validated||result.recipe_json!==text)throw Error('Validate these exact Wizard answers before using the recipe.');
        if(!confirmDiscard('Replace the current editor draft with this Wizard recipe? Choose Cancel to keep the draft and your Wizard answers.'))return false;
      }else if(!replaceDraft('Use the validated AI response as a new draft'))return false;
      clearMetadata();cancelImport();++revision;++requestEpoch;base=null;pendingGuided=false;
      model=candidate;raw.value=text;saveNote.textContent='';clearIdentity();showGuided();showIdentity(result,false);paintDraft();
      status.textContent=fromWizard?'Wizard recipe loaded as an unsaved draft. Save it from File when ready.':'Validated response loaded as an unsaved draft. Review it and explicitly save when ready. Running still requires a separate reviewed plan; indexing has not started.';
      return true;
    }
    global.GatewayRecipeAI?.mount(root,{request,apply:(text,result)=>applyValidatedDraft(text,result,false)});
    function labelled(text,input){const label=root.ownerDocument.createElement('label');label.textContent=text;label.append(input);return label;}
    function renderExtras(){
      const doc=root.ownerDocument,filterNodes=extraFilters.map((f,index)=>{
        const row=doc.createElement('div');row.className='recipe-fields';const mode=doc.createElement('select');mode.setAttribute('aria-label','Additional filter type '+(index+1));
        for(const [value,text] of [['field','Reveal field'],['metadata','Metadata key'],['trait','Property trait']]){const o=doc.createElement('option');o.value=value;o.textContent=text;mode.append(o);}mode.value=f.mode;
        const fieldInput=doc.createElement('input'),keyInput=doc.createElement('input'),valueInput=doc.createElement('input');fieldInput.value=f.path;fieldInput.setAttribute('list','recipe-fields');keyInput.value=f.key;valueInput.value=f.value;valueInput.placeholder='JSON value';
        const sync=()=>{fieldInput.disabled=mode.value!=='field';keyInput.disabled=mode.value==='field';};sync();
        for(const [input,key] of [[mode,'mode'],[fieldInput,'path'],[keyInput,'key'],[valueInput,'value']])input.addEventListener('input',()=>{f[key]=input.value;sync();guidedChanged();});
        const remove=doc.createElement('button');remove.type='button';remove.textContent='Remove filter';remove.setAttribute('aria-label','Remove additional filter '+(index+1));remove.addEventListener('click',()=>{extraFilters.splice(index,1);guidedChanged();renderExtras();});
        row.append(labelled('Filter type',mode),labelled('Field path',fieldInput),labelled('Metadata key or trait',keyInput),labelled('Equals JSON value',valueInput),remove);return row;
      });
      const columnNodes=extraColumns.map((c,index)=>{const row=doc.createElement('div');row.className='recipe-fields';const name=doc.createElement('input'),fieldInput=doc.createElement('input');name.value=c.name;fieldInput.value=c.path;fieldInput.setAttribute('list','recipe-fields');
        for(const [input,key] of [[name,'name'],[fieldInput,'path']])input.addEventListener('input',()=>{c[key]=input.value;guidedChanged();});
        const remove=doc.createElement('button');remove.type='button';remove.textContent='Remove column';remove.setAttribute('aria-label','Remove additional column '+(index+1));remove.addEventListener('click',()=>{extraColumns.splice(index,1);guidedChanged();renderExtras();});row.append(labelled('Value column',name),labelled('Value field path',fieldInput),remove);return row;
      });
      q('extraFilters').replaceChildren(...filterNodes);q('extraColumns').replaceChildren(...columnNodes);
    }
    q('addFilter').addEventListener('click',()=>{if(extraFilters.length>=31){status.textContent='At most 32 guided filters are supported.';return;}extraFilters.push({mode:'field',path:'',key:'',value:''});guidedChanged();renderExtras();});
    q('addColumn').addEventListener('click',()=>{if(extraColumns.length>=126){status.textContent='At most 127 guided value columns are supported.';return;}extraColumns.push({name:'',path:''});guidedChanged();renderExtras();});
    function showModel(fresh=false) { if(!base)clearIdentity();pendingGuided=false;raw.value=documentFormat.write(model,fresh?undefined:raw.value||undefined);showGuided();paintDraft(); }
    function filterControls() { const mode=q('filterMode').value; q('filterPath').disabled=mode!=='field'; q('filterKey').disabled=mode==='field'; }
    function showGuided() {
      let safe=false;try{safe=guidableJSON(documentFormat.inspect(raw.value).recipeJSON);}catch{}
      const flowActive=!!flowEditor?.load(safe?model:null);root.dataset.flowActive=String(flowActive);syncFlowTools(flowActive);
      if(flowActive){guided.hidden=true;guided.disabled=true;orderedEditor?.load(null);status.textContent='The flow represents this executable draft. Wiring, fields and selected outputs update its JSON.';return;}
      if(orderedEditor&&safe&&global.GatewayOrderedRecipeEditor.toGuided(model)){
        guided.hidden=true;guided.disabled=true;orderedEditor.load(model);status.textContent='Guided ordered controls represent this draft. Apply ordered changes to update JSON.';return;
      }
      orderedEditor?.load(null);guided.hidden=false;
      const g=safe ? toGuided(model) : null; guided.disabled=!g;
      if (g) { for (const name of names) q(name).value=g[name]; extraFilters=g.extraFilters.map(f=>({...f}));extraColumns=g.extraColumns.map(c=>({...c}));filterControls();sourceFields();renderExtras(); }
      status.textContent=g ? 'Guided controls represent this draft. Apply guided changes to update JSON.' : 'This JSON cannot be represented safely by the guided controls. Its original text is preserved.';
    }
    for (const name of names) q(name).addEventListener('input',()=>{guidedChanged();if(name==='filterMode')filterControls();if(name==='source')sourceFields();});
    let lastRawInput=null,lastRawModel=null;
    raw.addEventListener('input',()=>{
      const text=raw.value;
      // A multiline insertion can emit an event per line after the complete
      // value is already present. Rebuild once, while still accepting edits
      // after a guided change, another loaded model, or a pending import.
      if(text===lastRawInput&&model===lastRawModel&&!pendingGuided&&!importing)return;
      cancelImport();revision++;pendingGuided=false;
      try { model=documentFormat.read(text);showGuided(); }
      catch(e) { guided.disabled=true;orderedEditor?.load(null);flowEditor?.load(null);root.dataset.flowActive='false';status.textContent='JSON: '+e.message; }
      lastRawInput=text;lastRawModel=model;paintDraft();
    });
    q('apply').addEventListener('click',()=>{ cancelImport(); revision++; try { const g={}; for (const name of names) g[name]=q(name).value;g.extraFilters=extraFilters.map(f=>({...f}));g.extraColumns=extraColumns.map(c=>({...c}));model=fromGuided(g); showModel(); status.textContent='Guided changes applied to the JSON draft.'; } catch(e) { status.textContent=e.message; } });
    const newProgram=()=>global.GatewayRecipeFlowEditor?.starter('program')||initial();
    q('reset').addEventListener('click',()=>{if(!replaceDraft('Start a new draft'))return;clearMetadata();cancelImport();revision++;base=null;model=newProgram();showModel(true);cleanDraft();closeLibrary();});
    for(const [name,starter] of [['newTables','initialTables'],['newReveals','initialReveals'],['newHeaders','initialHeaders'],['newBlocks','initialBlocks'],['newBodies','initialBodies']])q(name)?.addEventListener('click',()=>{if(!replaceDraft('Use another recipe starter'))return;clearMetadata();cancelImport();revision++;base=null;model=global.GatewayOrderedRecipeEditor[starter]();showModel(true);cleanDraft();closeLibrary();});
    q('import').addEventListener('change',async event=>{
      const file=event.target.files?.[0]; if (!file) return;if(!replaceDraft('Import another recipe')){event.target.value='';return;} const started=++revision, epoch=++importEpoch;
      if (file.size>2*1024*1024) { importing=false; paintBusy(); status.textContent='Import is limited to 2 MiB.'; event.target.value=''; return; }
      importing=true; paintBusy(); status.textContent='Reading recipe JSON…';
      try { const bytes=await file.arrayBuffer(); if (started!==revision || epoch!==importEpoch) return; const text=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(bytes),d=documentFormat.read(text);clearMetadata();model=d;clearIdentity();pendingGuided=false;raw.value=text;showGuided(); }
      catch(e) { if (started===revision && epoch===importEpoch) status.textContent='Import: '+e.message; }
      finally { if (epoch===importEpoch) { importing=false; paintBusy();paintDraft();event.target.value=''; } }
    });
    q('validate').addEventListener('click',async()=>{
      if (busy || importing) return; let value; try { value=draft(); } catch(e) { status.textContent=e.message; return; }
      const started=revision; ++requestEpoch; setBusy(true);
      try { const result=await request('/validate',draftPayload()); if (started===revision) {showIdentity(result,false);status.textContent='Validated by the recipe compiler. Finite and Live runs require a reviewed plan; Out caps either choice. Same-block dependencies require a reviewed plan and matching parent coverage; saved-only parents are not started automatically.'; }}
      catch(e) { if (started===revision) status.textContent='Validation: '+e.message; }
      finally { setBusy(false); }
    });
    q('save').addEventListener('click',async()=>{
      if (busy || importing) return; let value; try { value=draft(); } catch(e) { status.textContent=e.message; return; }
      const started=revision, choiceAtSave=selectionEpoch, body=draftPayload(); ++requestEpoch; saveNote.textContent='';
      if (base && value.id===base.id) { body.previous_revision=base.revision; body.previous_semantic_hash=base.semanticHash; }
      setBusy(true);
      try {
        const result=await request('',body);onSaved?.(result);
        if (started===revision) { showIdentity(result,true);base={id:value.id,revision:result.revision,semanticHash:result.semantic_hash};cleanDraft();status.textContent='Draft saved and validated. Add the saved recipe in Tracks, then use Play to review the run. Saving has not started indexing.';++libraryEpoch;renderLibrary([...libraryItems.filter(item=>item.recipe.id!==value.id),{recipe:{id:value.id,name:value.name,source:value.source},revision:result.revision,semantic_hash:result.semantic_hash,validated:true}],choiceAtSave===selectionEpoch?value.id:q('saved').value); }
        else { if (base?.id===value.id) base=null; saveNote.textContent='An earlier version of '+value.id+' was saved. Export newer edits, then reload the saved draft before saving this ID again.'; }
      } catch(e) { if (started===revision) status.textContent='Save: '+e.message; }
      finally { setBusy(false); }
    });
    function renderLibrary(items,wanted){
      libraryItems=items;const select=q('saved'),doc=root.ownerDocument,options=[],first=doc.createElement('option');first.value='';first.textContent=items.length?'Choose a saved recipe':'No saved recipes yet';options.push(first);
      for(const item of items){const option=doc.createElement('option');option.value=item.recipe.id;option.textContent=item.recipe.name+' ('+item.recipe.id+')'+(item.validated===false?' · review required':'');options.push(option);}
      select.replaceChildren(...options);select.value=items.some(item=>item.recipe.id===wanted)?wanted:'';paintBusy();describeSelection();
    }
    async function refreshLibrary(preferred){
      const epoch=++libraryEpoch,select=q('saved'),selected=select.value;const note=q('library-status');if(note)note.textContent='Reading saved recipes…';
      try {
        const items=await request('');if(epoch!==libraryEpoch)return;if(!Array.isArray(items)||items.some(item=>!item?.recipe?.id||typeof item.recipe.name!=='string'))throw Error('Saved recipe list is unavailable.');
        const wanted=select.value!==selected?select.value:preferred||selected||base?.id||'';renderLibrary(items,wanted);
      }catch(e){if(epoch===libraryEpoch){if(note)note.textContent='Saved recipes: '+e.message;else status.textContent='List: '+e.message;}}
    }
    q('refresh').addEventListener('click',()=>{if(!busy&&!importing)return refreshLibrary();});
    q('saved').addEventListener('change',()=>{selectionEpoch++;paintBusy();describeSelection();});
    q('load').addEventListener('click',async()=>{
      if (busy || importing) return; const id=q('saved').value; if (!id) { status.textContent='Choose a saved draft first.'; return; }
      if(!replaceDraft('Load the selected saved recipe'))return;const started=revision,selectedAtLoad=selectionEpoch,doc=root.ownerDocument,focusAtLoad=doc.activeElement,restoreLoadFocus=!!q('library')?.contains(focusAtLoad);let focusMoved=false;
      // Disabling a focused Load button can send focus to BODY before the GET returns.
      // Capture its intent first, then yield to any later user navigation.
      ++requestEpoch;setBusy(true);const focusChanged=()=>{focusMoved=true;},focusEvents=['focusin','pointerdown','keydown'];
      if(restoreLoadFocus)for(const type of focusEvents)doc.addEventListener(type,focusChanged,true);
      try {
        const result=await request('?id='+encodeURIComponent(id));
        if (started!==revision||selectedAtLoad!==selectionEpoch) return;
        if (typeof result.recipe_json!=='string') throw new Error('Saved recipe text is unavailable.');
        const loaded=documentFormat.read(result.recipe_json);if(loaded.id!==id)throw Error('Saved recipe identity does not match the selection.');const restoreFocus=restoreLoadFocus&&!focusMoved&&doc.hasFocus()&&[focusAtLoad,doc.body,doc.documentElement].includes(doc.activeElement);clearMetadata();model=loaded;base={id:loaded.id,revision:result.revision,semanticHash:result.semantic_hash};revision++;pendingGuided=false;raw.value=result.recipe_json;showGuided();showIdentity(result,true);cleanDraft();closeLibrary(restoreFocus);saveNote.textContent='';
        status.textContent=result.validated===false?(result.note||'Saved draft is not validated by the current interpreter.'):'Saved draft loaded. Running requires a reviewed plan.';
      } catch(e) { if (started===revision&&selectedAtLoad===selectionEpoch) status.textContent='Load: '+e.message; }
      finally { if(restoreLoadFocus)for(const type of focusEvents)doc.removeEventListener(type,focusChanged,true);setBusy(false); }
    });
    // Parent discovery is read-only and never changes the draft. An explicit
    // Use action pins a fetched immutable identity; late fetches are fenced.
    const parentStatus=q('parentStatus'), parentChoice=q('parentChoice'), parentExportChoice=q('parentExportChoice');
    const option=(value,title)=>{const node=root.ownerDocument.createElement('option');node.value=value;node.textContent=title;return node;};
    function clearParent(){parentSnapshot=null;parentExportChoice.replaceChildren(option('','Choose export'));}
    q('parentRefresh').addEventListener('click',async()=>{
      const ticket=++parentEpoch,started=revision;clearParent();parentStatus.textContent='Reading saved parents…';
      try{const items=await request('');if(ticket!==parentEpoch)return;if(started!==revision){parentStatus.textContent='Draft changed; refresh the parent list.';return;}if(!Array.isArray(items))throw new Error('Invalid parent list.');const previous=parentChoice.value;parentChoice.replaceChildren(option('','Choose parent'),...items.filter(x=>x?.validated&&x.recipe?.id).map(x=>option(x.recipe.id,x.recipe.name+' ('+x.recipe.id+')')));parentChoice.value=items.some(x=>x?.validated&&x.recipe?.id===previous)?previous:'';parentStatus.textContent='Choose a parent to inspect its saved exports.';}
      catch(e){if(ticket===parentEpoch&&started===revision)parentStatus.textContent='Parent list: '+e.message;}
    });
    parentChoice.addEventListener('change',async()=>{
      const id=parentChoice.value,ticket=++parentEpoch,started=revision;clearParent();if(!id){parentStatus.textContent='Choose a saved parent.';return;}parentStatus.textContent='Reading immutable parent definition…';
      try{const v=await request('?id='+encodeURIComponent(id));if(ticket!==parentEpoch||parentChoice.value!==id)return;if(started!==revision){parentStatus.textContent='Draft changed; select the parent again.';return;}
        const d=v?.recipe;if(!v?.validated||d?.id!==id||!['bitcoin.reveal','bitcoin.transaction','bitcoin.ordered','bitcoin.events','bitcoin.header','bitcoin.block','bitcoin.block_body'].includes(d.source)||d.history!=='sparse'||(d.dependencies!=null&&(!Array.isArray(d.dependencies)||d.dependencies.length))||!Array.isArray(d.exports)||!d.exports.length||!(/^[0-9a-f]{64}$/.test(v.revision||'')&&/^[0-9a-f]{64}$/.test(v.semantic_hash||'')))throw new Error('No validated independent same-block exports are available.');
        const exports=d.exports.filter(e=>e?.kind==='same_block'&&['text','bool','integer','null'].includes(e.type)&&typeof e.name==='string'&&e.name);if(!exports.length)throw new Error('No supported same-block exports are available.');
        parentSnapshot={id,revision:v.revision,semanticHash:v.semantic_hash,exports};parentExportChoice.replaceChildren(option('','Choose export'),...exports.map(e=>option(e.name,e.name+' · '+e.type+' · '+e.table+'.'+e.column)));parentStatus.textContent='Choose an export, then use it to pin this exact revision. Parent coverage is checked during a reviewed run; saved-only parents are not started automatically.';
      }catch(e){if(ticket===parentEpoch&&started===revision&&parentChoice.value===id)parentStatus.textContent='Parent: '+e.message;}
    });
    q('parentUse').addEventListener('click',()=>{
      const parent=parentSnapshot,exported=parent?.exports.find(e=>e.name===parentExportChoice.value);
      if(!parent||parentChoice.value!==parent.id||!exported){parentStatus.textContent='Choose a current parent and export first.';return;}
      if(parent.id===q('id').value){parentStatus.textContent='A recipe cannot depend on itself.';return;}
      cancelImport();revision++;pendingGuided=true;q('dependencyName').value=q('dependencyName').value||'parent';q('dependencyInstance').value=parent.id;q('dependencyRevision').value=parent.revision;q('dependencySemanticHash').value=parent.semanticHash;q('dependencyExport').value=exported.name;q('dependencyType').value=exported.type;parentStatus.textContent='Pinned the selected parent revision. Enter a lookup output column, then apply guided changes. A reviewed run can use matching parent coverage; saved-only parents are not started automatically.';status.textContent='Apply guided changes before validating or saving.';
    });
    q('export').addEventListener('click',()=>{
      let d; try { d=draft(); } catch(e) { status.textContent='Cannot export: '+e.message; return; }
      const url=URL.createObjectURL(new Blob([raw.value],{type:'application/json'})), link=document.createElement('a');
      link.href=url; link.download='gateway-recipe.json'; link.click(); setTimeout(()=>URL.revokeObjectURL(url),0);
    });
    // Metadata is a distinct file transport. Never parse/stringify the text we
    // send for encoding: the exact JSON bytes may carry non-JavaScript numbers.
    q('metadata-clear')?.addEventListener('click',()=>{clearMetadata();});
    q('metadata-import')?.addEventListener('change',async event=>{
      const file=event.target.files?.[0];if(!file||busy||importing)return;
      // Own the File before yielding. A cancelled/stale import must still let
      // the user choose the same file again without waiting for its response.
      event.target.value='';
      if(file.size>4000000){q('metadata-status').textContent='Metadata is limited to 4,000,000 bytes.';event.target.value='';return;}
      const started=++revision,epoch=++importEpoch;let candidate=null;importing=true;paintBusy();q('metadata-status').textContent='Reading metadata CBOR…';
      try{
        const bytes=new Uint8Array(await file.arrayBuffer());if(started!==revision||epoch!==importEpoch)return;
        const hexParts=[];for(let offset=0;offset<bytes.length;offset+=16384)hexParts.push(Array.from(bytes.subarray(offset,offset+16384),b=>b.toString(16).padStart(2,'0')).join(''));const metadata_hex=hexParts.join('');
        candidate={hex:metadata_hex,name:file.name,version:0};
        const result=await request('/metadata',{action:'decode',metadata_hex});if(started!==revision||epoch!==importEpoch)return;
        candidate={...candidate,hex:result.metadata_hex,version:result.version,hasRecipe:result.has_recipe};
        if(result.has_recipe){
          if(typeof result.recipe_json!=='string')throw Error('Recipe JSON is missing.');
          const loaded=documentFormat.read(result.recipe_json);
          if(!replaceDraft('Import the recipe from this metadata')){metadataImported=candidate;refreshMetadataSources('imported',true);q('metadata-status').textContent='Metadata import cancelled; current draft and template kept. The file is available for inspection only.';return;}
          model=loaded;if(base?.id!==loaded.id)base=null;clearIdentity();pendingGuided=false;raw.value=result.recipe_json;showGuided();
        }
        metadataContext={hex:result.metadata_hex,recipeHash:result.json_sha256||'',name:file.name,opaquePaths:result.opaque_paths||[]};metadataImported=candidate;metadataPrepared=null;refreshMetadataSources('imported',true);
        q('metadata-status').textContent=(result.has_recipe?'Imported the typed recipe from '+file.name+'. CBOR import normalizes JSON text, including whitespace and number spelling; validate and save as a new revision.':'Using '+file.name+' as a metadata template. Its other entries will be kept when exporting this draft.')+metadataOpaqueNote(metadataContext.opaquePaths);
      }catch(e){if(started===revision&&epoch===importEpoch){if(candidate){metadataImported=candidate;refreshMetadataSources('imported',true);}q('metadata-status').textContent='Metadata import: '+e.message+'. Current draft and template are unchanged; the file can be inspected separately.';}}
      finally{if(epoch===importEpoch){importing=false;paintBusy();paintDraft();event.target.value='';}}
    });
    async function prepareMetadata(download){
      if(busy||importing)return;try{draft();}catch(e){q('metadata-status').textContent='Cannot export metadata: '+e.message;return;}
      const started=revision,context=metadataContext,body={action:'encode',recipe_json:raw.value};
      if(context){body.metadata_hex=context.hex;if(context.recipeHash)body.previous_recipe_sha256=context.recipeHash;}
      setBusy(true);q('metadata-status').textContent='Preparing metadata CBOR…';
      try{
        const result=await request('/metadata',body);if(started!==revision||context!==metadataContext)return;
        if(typeof result.metadata_hex!=='string'||!/^(?:[0-9a-f]{2})+$/.test(result.metadata_hex))throw Error('Invalid encoded metadata response.');
        metadataPrepared={hex:result.metadata_hex,version:result.version,hasRecipe:result.has_recipe,recipeJSON:raw.value,name:'Prepared export'};refreshMetadataSources('prepared');
        if(download){const bytes=Uint8Array.from(result.metadata_hex.match(/../g),pair=>parseInt(pair,16));const url=URL.createObjectURL(new Blob([bytes],{type:'application/cbor'})),link=root.ownerDocument.createElement('a');link.href=url;link.download='gateway-recipe-metadata.cbor';link.click();setTimeout(()=>URL.revokeObjectURL(url),0);}
        else if(q('metadata-explorer'))q('metadata-explorer').open=true;
        if(q('metadata-explorer')?.open)inspectMetadata(['gateway','recipe'],0);
        q('metadata-status').textContent=(download?'Exported':'Prepared')+' the document tree as typed CBOR'+(context?', preserving other imported metadata':'')+'. '+(download?'The source file is unchanged.':'This is a byte snapshot; nothing was downloaded or saved.')+metadataOpaqueNote(result.opaque_paths||context?.opaquePaths);
      }catch(e){if(started===revision&&context===metadataContext)q('metadata-status').textContent='Metadata export: '+e.message;}
      finally{setBusy(false);if(started!==revision&&context===metadataContext)q('metadata-status').textContent='Draft changed while preparing metadata; export again to use the current draft.';}
    }
    q('metadata-export')?.addEventListener('click',()=>prepareMetadata(true));
    q('metadata-preview')?.addEventListener('click',()=>prepareMetadata(false));
    model=newProgram();showModel(true);cleanDraft();paintBusy();clearMetadata();
    // Suggestions are independent of draft state. If the catalogue is absent
    // or invalid, retain the static HTML options; no saved text is changed.
    async function loadCatalogue(){
      const value=await request('/catalogue');
      catalogue=value;sourceFields();
      return value;
    }
    let catalogueRequest=Promise.resolve().then(loadCatalogue);
    catalogueRequest.catch(()=>{catalogueRequest=null;});
    function getCatalogue(){
      if(catalogue)return Promise.resolve(catalogue);
      if(!catalogueRequest){
        catalogueRequest=loadCatalogue();
        catalogueRequest.catch(()=>{catalogueRequest=null;});
      }
      return catalogueRequest;
    }
    Promise.resolve().then(()=>refreshLibrary());
    return {request,getCatalogue,readDraft:()=>raw.value,hasPendingGuided:()=>pendingGuided,
      applyWizard:(text,result)=>applyValidatedDraft(text,result,true),
      useDefinition(definition){
      const copy=JSON.parse(JSON.stringify(definition));
      if(!toGuided(copy)&&!global.GatewayRecipeFlowEditor?.fromDefinition(copy)&&!(orderedEditor&&global.GatewayOrderedRecipeEditor.toGuided(copy)))throw new Error('This recipe requires the JSON editor.');
      if(!replaceDraft('Copy this executable recipe into the editor'))return;
      clearMetadata();cancelImport();revision++;base=null;copy.id=copy.id+'-copy';copy.name=copy.name+' copy';model=copy;showModel(true);
      status.textContent='Custom draft copied from the executable recipe. Choose a new ID, then review and save; no indexing has started.';
    }};
  }
  global.GatewayRecipeEditor={initial,toGuided,fromGuided,guidableJSON,cataloguePaths,mount};
})(typeof window === 'undefined' ? globalThis : window);
