(function(global){
  'use strict';
  const copy=value=>JSON.parse(JSON.stringify(value));
  const idOK=value=>/^[a-z0-9][a-z0-9_-]{0,63}$/.test(value||'');
  const hashOK=value=>/^[a-f0-9]{64}$/.test(value||'');
  const call=(name,...args)=>({call:name,args});
  const field=name=>({field:name});
  const text=value=>({literal:{kind:'text',text:value}});
  const uint=value=>({literal:{kind:'uint',uint:String(value)}});
  const variable=name=>({var:name});
  const pathSpecs=[
    {id:'output-rows',intent:'rows',title:'Bitcoin outputs',source:'bitcoin.events',event:'output',table:'outputs',defaults:['ref','height','txid','value'],fields:['height','block','txid','tx_index','vout','value','script','coinbase'],key:'output',description:'One row for each matching transaction output. Amounts are exact integer satoshis; scripts are bytes.'},
    {id:'input-rows',intent:'rows',title:'Bitcoin inputs',source:'bitcoin.events',event:'input',table:'inputs',defaults:['ref','height','txid','prev_txid','prev_vout'],fields:['height','block','txid','tx_index','input_index','prev_txid','prev_vout','sequence','script_sig','witness'],key:'input',description:'One row for each matching input, including its referenced previous outpoint. This does not infer its value or spend history.'},
    {id:'transaction-rows',intent:'rows',title:'Transaction locations',source:'bitcoin.transaction',table:'transactions',defaults:['ref','txid','height','block_hash'],fields:['ref','txid','height','block_hash','tx_index'],key:'ref',scalar:true,description:'One row per transaction location. This source exposes identifiers and location, not decoded inputs or outputs.'},
    {id:'header-rows',intent:'rows',title:'Bitcoin headers',source:'bitcoin.header',table:'headers',defaults:['ref','height','block','time'],key:'height',starter:'initialHeaders',description:'Selected local header fields. Header-only evaluation does not need block bodies.'},
    {id:'block-rows',intent:'rows',title:'Bitcoin blocks',source:'bitcoin.block',table:'blocks',defaults:['ref','height','block','transaction_count','weight'],key:'height',starter:'initialBlocks',description:'Verified complete blocks with their height, counts and sizes. Raw bytes are available when selected.'},
    {id:'body-rows',intent:'rows',title:'Verified block bodies',source:'bitcoin.block_body',table:'bodies',defaults:['ref','block','body_sha256','serialized_bytes'],key:'block',starter:'initialBodies',description:'Verified bodies identified by block hash. This source makes no height or chain-prefix claim.'},
    {id:'inscription-rows',intent:'rows',title:'Inscription reveals',source:'bitcoin.reveal',table:'reveals',defaults:['ref','height','content_type','has_body'],fields:['ref','height','txid','tx_ref','content_type','has_body','has_content_type','body_hex','metadata_hex','metaprotocol','properties.status','properties.attributes.title'],key:'ref',scalar:true,description:'One row for each matching reveal. The declared content type is text here; metadata and body hex remain encoded data.'},
    {id:'output-state',intent:'state',title:'Running output count or value',source:'bitcoin.events',event:'output',table:'totals',fields:['height','block','txid','value','coinbase'],sum:'value',description:'Count matching outputs or add their value in satoshis. This is an accumulating total, not a current UTXO balance.'},
    {id:'input-state',intent:'state',title:'Running input count',source:'bitcoin.events',event:'input',table:'totals',fields:['height','block','txid','prev_txid','input_index'],description:'Count matching input events. Input creation evidence and values require a separate lookup design.'},
    {id:'transaction-state',intent:'state',title:'Running transaction count',source:'bitcoin.events',event:'tx_begin',table:'totals',fields:['height','block','txid','coinbase','input_count','output_count','segwit'],description:'Count the transaction-begin event once per transaction, optionally grouping totals by block.'},
    {id:'inscription-state',intent:'state',title:'Running inscription count',source:'bitcoin.reveal',table:'totals',fields:['height','block','txid','content_hash','has_body','has_content_type','parent_count'],description:'Count inscription reveals in source order. This typed state contract exposes content type as bytes, unlike the row source.'}
  ];
  function capability(spec,catalogue){
    const source=catalogue?.sources?.find(source=>source.id===spec.source);
    if(!source)return null;
    const history=spec.intent==='state'?'ordered':'sparse',storage=spec.intent==='state'?'tables.cow.v1':'rows.json.v1';
    if(!source.histories?.includes(history))return null;
    const contract=source.state_sources?.find(item=>item.history===history&&item.storage===storage);
    if(!spec.scalar&&!source.state_contracts?.includes(storage)&&!contract)return null;
    return {...source,...contract,functions:contract?.functions||source.functions||catalogue.functions,steps:contract?.steps||source.steps||catalogue.steps,history,storage};
  }
  function paths(catalogue){
    if(catalogue?.version!==1)return [];
    return pathSpecs.flatMap(spec=>{
      const cap=capability(spec,catalogue);if(!cap)return [];
      const available=(cap.fields||[]).filter(item=>!item.dynamic_tail&&item.path?.length&&item.path.every(part=>typeof part==='string'&&!part.includes('.')));
      const fields=available.filter(item=>item.path.join('.')!=='kind'&&(!spec.fields||spec.fields.includes(item.path.join('.')))).map(item=>({name:item.path.join('.'),type:(item.type?.types||[]).join(' | '),optional:!!item.type?.optional,path:item.path}));
      if(spec.intent==='rows'&&!fields.some(item=>item.name==='ref'))fields.unshift({name:'ref',type:'text',optional:false,derived:true});
      return [{...spec,history:cap.history,storage:spec.scalar?null:cap.storage,fields,functions:cap.functions||[],steps:cap.steps||[]}];
    });
  }
  function defaults(pathID,catalogue){
    const p=paths(catalogue).find(item=>item.id===pathID);if(!p)throw Error('This data source is not available in the installed compiler.');
    return {path:pathID,purpose:'records',filter:{mode:'all',field:p.fields.find(item=>!item.derived&&['text','bool','integer','uint'].includes(item.type))?.name||'',operator:'eq',value:''},columns:(p.defaults||[]).filter(name=>p.fields.some(item=>item.name===name)),key:p.intent==='state'?'total':'ref',metric:'count',origin:p.source==='bitcoin.reveal'?'767430':'0',conflict:'',name:p.title,recipeID:'my-'+pathID,table:p.table,dependency:null};
  }
  function selected(answers,catalogue){const p=paths(catalogue).find(item=>item.id===answers?.path);if(!p)throw Error('Choose a data source supported by this compiler.');return p;}
  function purposes(p){return p.id==='inscription-rows'&&p.fields.some(item=>item.name==='metadata_hex')?[{id:'records',title:'Keep reveal records',detail:'Choose identifiers, body information and other actual source fields.'},{id:'metadata',title:'Keep inscription metadata',detail:'Retain the metadata tag’s exact CBOR bytes as hexadecimal text, alongside its reveal reference.'}]:[];}
  function setPurpose(a,purpose,catalogue){
    const p=selected(a,catalogue);if(!purposes(p).some(item=>item.id===purpose))throw Error('Choose a purpose available for this source.');
    if((a.purpose||'records')===purpose)return a;
    a.purposeAnswers=a.purposeAnswers||{};a.purposeAnswers[a.purpose||'records']={columns:copy(a.columns),filter:copy(a.filter)};
    const previous=a.purposeAnswers[purpose];a.purpose=purpose;
    if(previous){a.columns=copy(previous.columns);a.filter=copy(previous.filter);}
    else if(purpose==='metadata'){a.columns=['ref','height','metadata_hex'].filter(name=>p.fields.some(item=>item.name===name));a.filter={mode:'present',field:'metadata_hex',operator:'eq',value:''};}
    else{const initial=defaults(a.path,catalogue);a.columns=initial.columns;a.filter=initial.filter;}
    return a;
  }
  function sequence(a,catalogue){
    const p=selected(a,catalogue),steps=['intent','data'];
    if(purposes(p).length>1)steps.push('purpose');
    steps.push('filter');if(a.filter?.mode==='match')steps.push('filter-detail');
    if(p.intent==='rows'&&a.purpose!=='metadata')steps.push('columns');
    if(p.intent==='state'&&p.sum)steps.push('measure');
    if(keys(p).length>1)steps.push('key');
    if(p.intent==='state'||p.source==='bitcoin.transaction'&&a.key==='txid')steps.push('history');
    if(p.scalar&&(a.dependency||a.useParent))steps.push('dependencies');
    steps.push('review');return steps;
  }
  function fieldExpr(p,name){return p.scalar?{field:name.split('.')}:field(name);}
  function keyExpression(p,key){
    if(p.intent==='state')return key==='total'?text('total'):field(key);
    if(key!=='ref')return fieldExpr(p,key);
    if(p.key==='output')return call('output_ref',field('height'),field('tx_index'),field('vout'));
    if(p.key==='input')return field('input_ref');
    if(p.key==='height')return call('decimal_format',field('height'));
    if(p.key==='block')return field('block');
    return fieldExpr(p,'ref');
  }
  function keys(p){
    if(p.intent==='state')return [{id:'total',title:'One overall total',detail:'All matching events update the key “total”.'},...['block','txid'].filter(name=>p.fields.some(item=>item.name===name)).map(name=>({id:name,title:name==='block'?'One total per block':'One total per transaction',detail:'Events with the same '+name+' update the same entry.'}))];
    const values=[{id:'ref',title:p.key==='height'?'Block height as text':p.key==='block'?'Block hash':'Event reference',detail:p.key==='output'?'Height, transaction position and output position identify each output.':p.key==='input'?'The source input reference identifies this input position.':p.key==='height'?'The exact height is converted to a decimal text key.':'The source reference identifies each retained row.'}];
    if(p.source==='bitcoin.transaction')values.push({id:'txid',title:'Transaction ID',detail:'Use this only when transaction identity, rather than location, is the intended key. Duplicate keys must follow the policy chosen next.'});
    if(['bitcoin.header','bitcoin.block'].includes(p.source))values.push({id:'block',title:'Block hash',detail:'The exact block hash identifies the row.'});
    return values;
  }
  function filterExpression(a,p){
    const f=a.filter;
    const metadata=a.purpose==='metadata'&&p.id==='inscription-rows',hasMetadata=()=>call('present',fieldExpr(p,'metadata_hex'));
    if(!f||f.mode==='all')return metadata?hasMetadata():null;
    if(f.mode==='present'){if(!metadata||f.field!=='metadata_hex')throw Error('Metadata presence filtering belongs to the inscription metadata path.');return hasMetadata();}
    if(f.mode!=='match')throw Error('Choose whether to keep all events or filter them.');
    const item=p.fields.find(item=>item.name===f.field&&!item.derived);
    if(!item||!['text','bool','integer','uint'].includes(item.type))throw Error('Choose a supported text, boolean or integer field for the filter.');
    const expr=fieldExpr(p,item.name);let value;
    if(item.type==='text'){if(!f.value.length)throw Error('Enter the exact text to match.');value=p.scalar?{literal:f.value}:text(f.value);}
    else if(item.type==='bool'){if(!['true','false'].includes(f.value))throw Error('Choose true or false for the boolean filter.');value=p.scalar?{literal:f.value==='true'}:{literal:{kind:'bool',bool:f.value==='true'}};}
    else{
      if(!/^(0|[1-9][0-9]*)$/.test(f.value||''))throw Error('Enter a non-negative whole number, without spaces or decimal places.');
      if(item.type==='uint'){if(BigInt(f.value)>18446744073709551615n)throw Error('This unsigned integer exceeds the compiler’s 64-bit range.');value=uint(f.value);}
      else{if(!Number.isSafeInteger(Number(f.value)))throw Error('This filter needs an exactly representable integer. Use the advanced JSON editor for larger scalar numbers.');value={literal:Number(f.value)};}
    }
    if(!['eq','minimum'].includes(f.operator))throw Error('Choose an available comparison.');
    if(f.operator==='minimum'&&(p.scalar||item.type!=='uint'))throw Error('A minimum comparison is available only for typed unsigned integers on this path.');
    const test=f.operator==='minimum'?call('less_equal',value,expr):call('eq',expr,value);
    const condition=call('and',call('present',expr),test);return metadata?call('and',hasMetadata(),condition):condition;
  }
  function checkDependency(dep,p,a){
    if(!dep)return;
    if(!p.scalar)throw Error('This Wizard path cannot attach a same-block scalar export. Continue independently or configure dependencies in the advanced editor.');
    if(!idOK(dep.name)||!idOK(dep.instance)||dep.instance===a.recipeID||!idOK(dep.export)||!hashOK(dep.revision)||!hashOK(dep.semantic_hash)||dep.coverage!=='same_block'||!['text','bool','integer','null'].includes(dep.type)||!idOK(dep.column)||a.columns.some(name=>name.replaceAll('.','_')===dep.column)||dep.column===a.key)throw Error('Choose an eligible saved parent export and a distinct output column. Its exact revision and semantic hash are required.');
  }
  function requiredFields(a,p){return p.scalar?p.fields.filter(item=>item.optional&&a.columns.includes(item.name)).map(item=>item.name):[];}
  function build(a,catalogue){
    const p=selected(a,catalogue);if(!idOK(a.recipeID)||!a.name?.trim()||!idOK(a.table))throw Error('Choose a recipe ID and table name using lowercase letters, digits, hyphens or underscores, and a display name.');
    if(a.purpose&&a.purpose!=='records'&&!purposes(p).some(item=>item.id===a.purpose))throw Error('Choose a purpose available for this source.');
    if(a.purpose==='metadata'&&!a.columns.includes('metadata_hex'))throw Error('Keeping metadata requires the metadata_hex column. Choose reveal records to omit it.');
    if(!/^(0|[1-9][0-9]*)$/.test(String(a.origin))||!Number.isSafeInteger(Number(a.origin)))throw Error('Start height must be a non-negative whole number within the safe integer range.');
    if(!keys(p).some(item=>item.id===a.key))throw Error('Choose a key offered for this data source.');
    if(!['','identical'].includes(a.conflict))throw Error('Choose an available duplicate-key policy.');
    const test=filterExpression(a,p),key=keyExpression(p,a.key),state=p.intent==='state';
    let d=p.starter&&global.GatewayOrderedRecipeEditor?.[p.starter]?copy(global.GatewayOrderedRecipeEditor[p.starter]()):{format:'gateway-recipe',version:1};
    Object.assign(d,{id:a.recipeID,name:a.name.trim(),source:p.source,origin:Number(a.origin),history:p.history,dependencies:[],tables:[{name:a.table,key:state?'group':a.key}]});
    if(p.storage)d.storage=p.storage;else delete d.storage;
    let body;
    if(state){
      if(!['count','sum'].includes(a.metric)||a.metric==='sum'&&!p.sum)throw Error('Choose a measure supported by this data source.');
      const amount=a.metric==='sum'?field(p.sum):uint(1);
      body=[{op:'read',table:a.table,name:'previous',key},{op:'let',name:'total',expr:uint(0)},{op:'if',expr:call('present',variable('previous')),body:[{op:'let',name:'total',expr:variable('previous')}]},{op:'put',table:a.table,key,expr:call('add_uint',variable('total'),amount)}];
      if(a.dependency)throw Error('Configure state snapshot dependencies in the advanced editor after creating this draft.');
    }else{
      if(!Array.isArray(a.columns)||!a.columns.length||new Set(a.columns).size!==a.columns.length||a.columns.some(name=>!p.fields.some(item=>item.name===name)))throw Error('Select at least one available output column.');
      const columnNames=[a.key,...a.columns.filter(name=>name!==a.key)],row=Object.fromEntries(columnNames.map(name=>[name.replaceAll('.','_'),name===a.key?key:name==='ref'?keyExpression(p,'ref'):fieldExpr(p,name)]));
      // Keys are always retained, even when the earlier column selection omitted them.
      d.tables[0].key=a.key.replaceAll('.','_');
      if(a.conflict)d.tables[0].on_conflict=a.conflict;
      if(p.scalar){
        body=[];checkDependency(a.dependency,p,a);
        if(a.dependency){const {column,...dep}=a.dependency;d.dependencies=[dep];body.push({op:'let',as:'parent_value',value:call('dependency.lookup',{literal:dep.name},key)},{op:'require',test:call('valid',{variable:'parent_value'})});row[column]={variable:'parent_value'};}
        body.push({op:'write',table:a.table,row});
      }else body=[{op:'emit',table:a.table,key,expr:{object:row}}];
    }
    if(p.scalar){const guards=requiredFields(a,p).filter(name=>!(a.purpose==='metadata'&&name==='metadata_hex')).map(name=>({op:'require',test:call('present',fieldExpr(p,name))}));d.steps=[...guards,...(test?[{op:'require',test}]:[]),...body];delete d.ordered;}
    else{
      if(test)body=[{op:'if',expr:test,body}];
      if(p.event)body=[{op:'if',expr:call('eq',field('kind'),text(p.event)),body}];
      d.ordered={steps:[{op:'for_events',body}]};delete d.steps;
    }
    // A catalogue gate catches drift before presenting an unsupported promise.
    const ops=new Set(p.steps),functions=new Set(p.functions.map(item=>item.name)),availableFields=capability(p,catalogue).fields||[];
    function walk(value){if(!value||typeof value!=='object')return;if(value.op&&!ops.has(value.op))throw Error('The installed compiler no longer exposes operation '+value.op+' for this path.');if(value.call&&!functions.has(value.call))throw Error('The installed compiler no longer exposes function '+value.call+' for this path.');if(Object.hasOwn(value,'field')){const parts=Array.isArray(value.field)?value.field:[value.field];if(!availableFields.some(item=>!item.dynamic_tail&&JSON.stringify(item.path)===JSON.stringify(parts)))throw Error('The installed compiler no longer exposes field '+parts.join('.')+' for this path.');}for(const child of Object.values(value))if(child&&typeof child==='object')Array.isArray(child)?child.forEach(walk):walk(child);}
    walk(d.steps||d.ordered);return d;
  }
  function shape(a,catalogue){
    const p=selected(a,catalogue),state=p.intent==='state';
    const names=state?[]:[a.key,...a.columns.filter(name=>name!==a.key)];
    const columns=state?[{name:'value',type:'uint'}]:names.map(name=>({name:name.replaceAll('.','_'),type:name===a.key?'text':p.fields.find(item=>item.name===name)?.type||'unknown'}));
    if(a.dependency)columns.push({name:a.dependency.column,type:a.dependency.type});
    return {tables:[{name:a.table,key:state?'group':a.key,columns}],note:state?'Each table key maps to one typed unsigned integer value: '+(a.metric==='sum'?'the accumulated sum in satoshis.':'the count of matching events.')+' The key is separate from this scalar value; no group or count object members are stored.':'Column types describe the planned recipe. No blockchain rows have been read.'};
  }
  function eligibleExports(record){
    const d=record?.recipe;if(!record?.validated||!d||d.history!=='sparse'||d.dependencies?.length||!idOK(d.id)||!hashOK(record.revision)||!hashOK(record.semantic_hash))return [];
    return (d.exports||[]).filter(e=>e.kind==='same_block'&&idOK(e.name)&&['text','bool','integer','null'].includes(e.type)&&d.tables?.some(t=>t.name===e.table)).map(e=>({name:'parent',instance:d.id,revision:record.revision,semantic_hash:record.semantic_hash,export:e.name,coverage:'same_block',type:e.type,column:'parent_value',label:e.name+' · '+e.type+' · '+e.table+'.'+e.column}));
  }
  const stepNames={intent:'Intent',data:'Data',purpose:'Purpose',filter:'Filter','filter-detail':'Match a field',columns:'Columns',measure:'Measure',key:'Key',history:'History',dependencies:'Dependencies',review:'Review'};
  function mount(root,{getCatalogue,request,apply,select=()=>{},showHelp=()=>{},renderShape}={}){
    if(!root)return null;if(root.gatewayRecipeWizard)return root.gatewayRecipeWizard;
    const doc=root.ownerDocument,el=(tag,value,cls)=>{const node=doc.createElement(tag);if(value!==undefined)node.textContent=value;if(cls)node.className=cls;return node;};
    let catalogue=null,step='intent',editing='',intent='rows',chosen='',answers=new Map(),lastPaths=new Map(),revision=0,receipt=null,compiledShape=null,busy=false,error='',message='',catalogueError='',parents=null,exports=[],parentChoice='',parentEpoch=0;
    root.classList.add('recipe-wizard');root.id=root.id||'recipe-wizard';
    const header=el('div',undefined,'wizard-intro');header.append(el('h2','Recipe Wizard'),el('p','Build the recipe around your question. Your choices stay here until you explicitly use the reviewed draft.'));
    const progress=el('p',undefined,'wizard-progress');progress.dataset.wizard='step';
    const context=el('p',undefined,'wizard-context');context.dataset.wizard='context';
    const status=el('p');status.dataset.wizard='status';status.setAttribute('role','status');status.setAttribute('aria-live','polite');
    const question=el('section');question.dataset.wizard='question';
    const controls=el('div',undefined,'wizard-controls');
    const button=(label,handler,key)=>{const node=el('button',label);node.type='button';if(key)node.dataset.wizard=key;node.addEventListener('click',handler);return node;};
    const back=button('Back',()=>{
      if(editing){if(step==='filter-detail'){step='filter';}else{step='review';editing='';}}
      else{const flow=journey(),index=flow.indexOf(step);if(index>0)step=flow[index-1];}
      error='';message='';render(true);
    },'back'),next=button('Next',advance,'next');controls.append(back,next);root.append(header,progress,context,question,status,controls);
    function answer(){return answers.get(chosen);}
    function currentPath(){return selected(answer(),catalogue);}
    function journey(){return catalogue&&chosen?sequence(answer(),catalogue):['intent','data','review'];}
    function changed(){revision++;receipt=null;compiledShape=null;message='';error='';status.textContent='';if(step==='review')render(false);}
    function label(title,input){const wrapper=el('label',title,'wizard-field');input.setAttribute('aria-label',title);wrapper.append(input);return wrapper;}
    function input(title,value,onInput){const node=el('input');node.type='text';node.value=value;if(['Start height','Whole number'].includes(title))node.inputMode='numeric';node.addEventListener('input',()=>{onInput(node.value);changed();});return label(title,node);}
    function selectInput(title,options,value,onChange){const node=el('select');for(const option of options){const item=el('option',option.title||option.label||option.id);item.value=option.id;node.append(item);}node.value=value;node.addEventListener('change',()=>{onChange(node.value);changed();});return label(title,node);}
    function choices(title,items,value,onChange){const group=el('fieldset',undefined,'wizard-choices');group.append(el('legend',title));
      for(const item of items){const wrapper=el('label',undefined,'wizard-choice'),control=el('input'),body=el('span');control.type='radio';control.name='wizard-'+step;control.value=item.id;control.checked=value===item.id;control.addEventListener('change',()=>{if(control.checked){onChange(item.id);changed();render(false);}});body.append(el('strong',item.title));if(item.detail)body.append(el('span',item.detail));wrapper.append(control,body);group.append(wrapper);}return group;
    }
    function lesson(title,body){question.append(el('h3',title),el('p',body));}
    function note(value){question.append(el('p',value,'wizard-note'));}
    function choosePath(id){parentEpoch++;chosen=id;if(!answers.has(id))answers.set(id,defaults(id,catalogue));lastPaths.set(currentPath().intent,id);exports=[];parentChoice=answer().dependency?.instance||'';}
    function chooseIntent(value){intent=value;const available=paths(catalogue).filter(p=>p.intent===intent);if(available.length)choosePath(available.some(p=>p.id===lastPaths.get(intent))?lastPaths.get(intent):available[0].id);}
    function changePage(id){editing=['intent','data','purpose'].includes(id)?'':id;step=id;error='';message='';render(true);if(id==='dependencies')loadParents();}
    function advanced(){question.append(button('Continue in JSON',()=>select('json'),'advanced'),button('Read the relevant guide',()=>showHelp(step==='dependencies'?'dependencies':answer()?.purpose==='metadata'?'metadata-types':'source-choices'),'help'));note('Your Wizard answers are kept. The editor changes only after validation and your explicit replacement confirmation.');}
    function advance(){
      try{
        if(step==='data'&&!chosen)throw Error('Choose a supported data source.');
        if(step==='filter-detail')filterExpression(answer(),currentPath());
        if(step==='columns'&&!answer().columns.length)throw Error('Choose at least one output column.');
        if(step==='history'&&(!/^(0|[1-9][0-9]*)$/.test(answer().origin)||!Number.isSafeInteger(Number(answer().origin))))throw Error('Start height must be a non-negative whole number within the safe integer range.');
        if(step==='dependencies'&&parentChoice&&!answer().dependency)throw Error('Choose a compatible parent export, or select “Continue independently”.');
        if(editing){if(step==='filter'&&answer().filter.mode==='match')step='filter-detail';else{step='review';editing='';}}
        else{const flow=journey();step=flow[Math.min(flow.length-1,flow.indexOf(step)+1)];}
        error='';message='';render(true);if(step==='dependencies')loadParents();
      }catch(e){error=e.message;render(false);}
    }
    async function loadParents(){
      if(!currentPath().scalar||parents!==null||!request)return;const ticket=++parentEpoch;
      try{const list=await request('');if(ticket!==parentEpoch)return;if(!Array.isArray(list))throw Error('Saved recipe list is unavailable.');parents=list.filter(item=>item.validated===true&&idOK(item.recipe?.id));if(step==='dependencies')render(false);}
      catch(e){if(ticket===parentEpoch){parents=[];message='Saved parent discovery failed: '+e.message;if(step==='dependencies')render(false);}}
    }
    async function inspectParent(id){
      parentChoice=id;exports=[];const ticket=++parentEpoch;answer().dependency=null;changed();if(!id||id==='choose'){render(false);return;}
      message='Reading the saved parent’s exact revision and exports…';render(false);
      try{const record=await request('?id='+encodeURIComponent(id));if(ticket!==parentEpoch||parentChoice!==id)return;exports=eligibleExports(record).filter(item=>item.instance!==answer().recipeID);message=exports.length?'Choose the export to pin. Its data must cover the same block when this recipe is later run.':'No compatible export: first save and validate an independent sparse recipe with a typed same-block scalar export.';render(false);}
      catch(e){if(ticket===parentEpoch){error='Could not inspect this parent: '+e.message;render(false);}}
    }
    function documentText(){return global.GatewayRecipeDocument.write(build(answer(),catalogue));}
    async function validate(){
      if(busy)return;let json;try{json=documentText();}catch(e){error=e.message;render(false);return;}
      const ticket=revision,hadActionFocus=doc.activeElement?.dataset.wizard==='validate';let focusMoved=false;const observeFocus=()=>{focusMoved=true;};receipt=null;compiledShape=null;busy=true;error='';message='Checking this exact recipe with the installed compiler…';render(false);doc.addEventListener('focusin',observeFocus);
      try{const result=await request('/validate',{recipe_json:json});if(ticket!==revision)return;if(result?.validated!==true)throw Error('The installed compiler did not validate this recipe.');if(typeof result.recipe_json!=='string'||result.recipe_json!==json)throw Error('The compiler receipt does not match this exact reviewed JSON. Validate again before using it.');receipt={revision:ticket,json,result};message='Validated. Review the output shape, then use this recipe when ready. Nothing has been saved or started.';
        try{const described=await request('/preview',{action:'describe',recipe_json:json});if(ticket!==revision)return;if(described?.status!=='described'||!Array.isArray(described.schema))throw Error('The compiler did not return an output schema.');compiledShape={tables:described.schema,note:'Output schema reported by the installed compiler. Any example values are illustrative, not observed blockchain results.'};}
        catch(e){if(ticket===revision)message+=' The compiler output shape is unavailable: '+e.message+' The planned shape below is inferred from your choices.';}
      }catch(e){if(ticket===revision)error='Validation: '+e.message+(e.pointer?' · '+e.pointer:'');}
      finally{doc.removeEventListener('focusin',observeFocus);busy=false;render(false);if(hadActionFocus&&!focusMoved&&doc.activeElement===doc.body&&root.getClientRects().length)question.querySelector('[data-wizard=validate]')?.focus({preventScroll:true});}
    }
    function useRecipe(){
      if(!receipt||receipt.revision!==revision||busy)return;
      try{if(documentText()!==receipt.json){changed();throw Error('Answers changed. Validate this recipe again.');}const accepted=apply?.(receipt.json,receipt.result);message=accepted===true?'Recipe loaded into the editable draft. Use File to save it separately; indexing has not started.':'Replacement cancelled. Your current draft and Wizard answers are kept.';render(false);if(accepted===true)select('json');}catch(e){error=e.message;render(false);}
    }
    function filterSummary(a,p){let description;if(a.filter.mode==='present'||a.purpose==='metadata'&&a.filter.mode==='all')description='Metadata tag present, including empty or invalid CBOR bytes';else if(a.filter.mode==='all')description=p.event?'All '+p.event+' events':'All source records';else description=(a.purpose==='metadata'?'Metadata tag present and ':'')+a.filter.field+' '+(a.filter.operator==='minimum'?'at least':'equals')+' '+a.filter.value;const fields=requiredFields(a,p).filter(name=>!(a.purpose==='metadata'&&name==='metadata_hex'));return description+(fields.length?'. Keep only records with selected optional fields: '+fields.join(', '):'');}
    function contextText(a,p){
      if(step==='intent')return 'Start with the result you need. Records and running totals use different questions.';
      if(step==='data')return intent==='state'?'You want an accumulating total. Choose which event should add to it.':'You want individual records. Choose the data those records describe.';
      if(a.purpose==='metadata')return 'Inscription reveals → keep metadata. Keep the reveal reference and the tag’s encoded CBOR in metadata_hex. For example, the empty map’s bytes remain the text “a0”; no decoded object is implied.';
      if(p.intent==='state')return p.title+'. '+(a.metric==='sum'?'Each matching output adds its satoshi value. For example, 1000 and 2000 sats contribute 3000 to the same group.':p.sum?'A count adds one per match; a sum adds satoshis. Choose the measure your question needs.':'Each matching event adds one: two matches contribute 2. Counting is the only measure for this source, so it is already selected.');
      return p.title+'. '+p.description;
    }
    function render(focus){
      const active=doc.activeElement,focusKey=question.contains(active)?{tag:active.tagName,label:active.getAttribute('aria-label'),name:active.name,wizard:active.dataset.wizard,value:active.value,start:active.selectionStart,end:active.selectionEnd}:null;
      const flow=journey(),index=flow.indexOf(step);progress.textContent=editing?'Change '+stepNames[step]+' · Return to review':'Question '+(Math.max(0,index)+1)+' of '+flow.length+' · '+stepNames[step];question.replaceChildren();question.dataset.wizardStep=step;status.textContent=error||message||catalogueError;status.className=error||catalogueError?'wizard-error':'wizard-status';context.hidden=!catalogue;
      back.disabled=step==='intent';next.disabled=busy||!catalogue||!!catalogueError;next.hidden=step==='review';next.textContent=editing?(step==='filter'&&answer()?.filter.mode==='match'?'Next':'Return to review'):flow[index+1]==='review'?'Review recipe':'Next';
      if(!catalogue){lesson('Loading available recipe capabilities',catalogueError||'The choices are checked against your installed compiler.');if(catalogueError)question.append(button('Retry capabilities',loadCatalogue,'retry'));return;}
      const a=answer(),p=currentPath(),metadata=a.purpose==='metadata';context.textContent=contextText(a,p);
      if(step==='intent'){lesson('What do you want to keep?','A record captures an event. A running total remembers earlier matching events.');question.append(choices('Choose your intent',[{id:'rows',title:'Keep matching records',detail:'Keep selected source fields as individual rows.'},{id:'state',title:'Keep a running count or total',detail:'Add matching events to state from a chosen starting height.'}],intent,chooseIntent));}
      else if(step==='data'){lesson('Which data answers your question?','Only choices supported by the installed compiler are offered.');question.append(choices('Choose data',paths(catalogue).filter(item=>item.intent===intent).map(item=>({id:item.id,title:item.title,detail:item.description})),chosen,choosePath));}
      else if(step==='purpose'){lesson('What do you want from these reveals?','Metadata bytes, inscription body bytes and parsed property fields are different things. Choose the part you want to retain.');question.append(choices('Reveal purpose',purposes(p),a.purpose||'records',value=>setPurpose(a,value,catalogue)));}
      else if(step==='filter'){
        lesson(metadata?'Which reveals should keep a metadata row?':'Which events should match?',metadata?'A metadata row needs that tag to exist. Empty or malformed CBOR bytes can still be retained.':'Add a condition only if your question needs one. Selected optional output fields also need to exist.');
        const options=metadata?[{id:'present',title:'Only reveals with a metadata tag',detail:'Require present(metadata_hex). Keep its exact bytes, including empty or malformed CBOR.'},{id:'match',title:'Match a source field too',detail:'Require a metadata tag, then compare content type, metaprotocol or another real source field.'}]:[{id:'all',title:'Keep every event of this kind',detail:p.event?'Only '+p.event+' events are selected.':'Use each record with the fields needed by your output.'},{id:'match',title:'Match one field',detail:'Compare an actual text, boolean or integer field.'}];
        question.append(choices('Filter events',options,a.filter.mode,value=>{a.filter.mode=value;if(value==='present')a.filter.field='metadata_hex';else if(value==='match'&&metadata&&a.filter.field==='metadata_hex'){a.filter.field='content_type';a.filter.operator='eq';a.filter.value='';}}));
      }else if(step==='filter-detail'){
        lesson(metadata?'Which source field should also match?':'How should this field match?',metadata?'These are reveal source fields, not keys decoded from CBOR metadata. Matching a metadata key needs an explicit CBOR decode expression in the advanced editor.':'Choose a field and an exact value. Missing optional values do not pass.');
        const fields=p.fields.filter(item=>!item.derived&&['text','bool','integer','uint'].includes(item.type));
        question.append(selectInput('Filter field',fields.map(item=>({id:item.name,title:item.name+' · '+item.type+(item.optional?' · optional':'')})),a.filter.field,value=>{a.filter.field=value;a.filter.operator='eq';a.filter.value='';render(false);}));
        const type=fields.find(item=>item.name===a.filter.field)?.type;
        if(!p.scalar&&type==='uint')question.append(selectInput('Comparison',[{id:'eq',title:'Equals'},{id:'minimum',title:'At least'}],a.filter.operator,value=>{a.filter.operator=value;}));else note('Matches exactly. This source field has no other comparison in the Wizard.');
        if(type==='bool')question.append(selectInput('Filter value',[{id:'',title:'Choose true or false'},{id:'true',title:'true'},{id:'false',title:'false'}],a.filter.value,value=>{a.filter.value=value;}));else question.append(input(type==='text'?'Exact text':'Whole number',a.filter.value,value=>{a.filter.value=value;}));
        note(type==='uint'?'Unsigned integers use exact decimal digits. Output value is in satoshis.':'Text comparison is exact and case-sensitive.');
      }else if(step==='columns'){
        lesson(metadata?'Which context belongs beside the metadata?':'Which columns will you use?',metadata?'The reveal reference identifies the row and metadata_hex retains the exact encoded tag. Add only the other source fields you need.':'Retain the fields your question needs. The key is always included.');
        const group=el('fieldset',undefined,'wizard-columns');group.append(el('legend','Retained columns'));for(const item of p.fields){const control=el('input');control.type='checkbox';control.value=item.name;control.checked=a.columns.includes(item.name);control.disabled=metadata&&item.name==='metadata_hex';control.addEventListener('change',()=>{a.columns=control.checked?[...a.columns,item.name]:a.columns.filter(name=>name!==item.name);changed();});group.append(label(item.name+' · '+item.type+(item.optional?' · optional':''),control));}question.append(group);
        if(metadata)note('metadata_hex remains selected for this task. Choose “Keep reveal records” to build an output without it.');if(p.scalar)note('Missing selected optional fields cause the record to be skipped. The exact required fields are listed in Review; no empty or null replacement is invented.');
      }else if(step==='measure'){lesson('What should each matching output add?','A count adds one. A value total adds the output amount in satoshis; spending that output does not subtract it.');question.append(choices('Measure',[{id:'count',title:'Count matching events',detail:'Add one for each match.'},{id:'sum',title:'Sum output value in satoshis',detail:'Add the output’s exact value.'}],a.metric,value=>{a.metric=value;}));}
      else if(step==='key'){lesson(p.intent==='state'?'Which events share a total?':'What identifies one row?',p.intent==='state'?'Events with the same key update one stored value. Choose an overall total or a separate total for each group.':'Choose the identity your output needs. Different records with the same key may conflict.');question.append(choices('Choose the key',keys(p),a.key,value=>{a.key=value;}));}
      else if(step==='history'){
        lesson('Where should this history begin?',p.intent==='state'?'The total starts empty at this height and accumulates later matching events. It does not include earlier history.':metadata?'Keep metadata rows from reveals evaluated at or after this height. This does not claim that earlier metadata has been indexed.':'Rows are independent results from evaluated blocks, starting at this height.');question.append(input('Start height',a.origin,value=>{a.origin=value;}));
        if(p.source==='bitcoin.block_body')note('This chooses work to evaluate; body records themselves contain no height or prefix claim.');
        if(p.source==='bitcoin.reveal')note('767430 is an inscription-era default. Change it to the history your question needs.');
        if(p.intent==='rows')question.append(choices('If two rows use the same key',[{id:'',title:'Require unique keys',detail:'Duplicate keys are rejected.'},{id:'identical',title:'Allow an exactly identical repeated row',detail:'A different row with the same key is still rejected.'}],a.conflict,value=>{a.conflict=value;}));else note('A group with no matching events has no entry yet; no zero row is invented.');
      }else if(step==='dependencies'){
        lesson('Should this row look up a saved parent value?','The parent must expose a compatible same-block scalar value and be pinned to an exact saved revision. Selecting it never starts the parent.');
        question.append(choices('Parent data',[{id:'none',title:'Continue independently',detail:'Keep only fields from this source.'},{id:'parent',title:'Look up a saved same-block export',detail:'Use this row’s key. Rows without a valid parent value are skipped.'}],a.dependency||parentChoice?'parent':'none',value=>{a.useParent=value==='parent';if(value==='none'){parentChoice='';exports=[];a.dependency=null;}else parentChoice='choose';}));
        if(a.dependency||parentChoice){question.append(selectInput('Saved parent recipe',[{id:'choose',title:'Choose a saved, validated recipe'},...(parents||[]).filter(item=>item.recipe.id!==a.recipeID).map(item=>({id:item.recipe.id,title:item.recipe.name+' · '+item.recipe.id}))],parentChoice,inspectParent));if(parents!==null&&!parents.length)note('No saved, validated parent is available. Save an independent sparse recipe with a same-block scalar export first.');question.append(button('Refresh saved parents',()=>{parents=null;loadParents();},'refresh-parents'));if(exports.length)question.append(selectInput('Parent export',[{id:'',title:'Choose an export'},...exports.map(item=>({id:item.export,title:item.label}))],a.dependency?.export||'',value=>{const dep=exports.find(item=>item.export===value);if(dep){const {label,...pin}=dep;a.dependency=pin;}else a.dependency=null;render(false);}));if(a.dependency){question.append(input('Parent output column',a.dependency.column,value=>{a.dependency.column=value;}));note('Pinned '+a.dependency.instance+' · revision '+a.dependency.revision+' · semantic hash '+a.dependency.semantic_hash+'. Matching same-block coverage is required when running.');}}
      }else if(step==='review'){
        lesson('Review the recipe you will create','Resolved choices are shown here, including defaults that did not need a question. Change any choice with meaningful alternatives, then validate the exact recipe.');
        question.append(input('Recipe display name',a.name,value=>{a.name=value;}),input('Recipe ID',a.recipeID,value=>{a.recipeID=value;}),input('Table name',a.table,value=>{a.table=value;}));
        const summary=el('dl',undefined,'wizard-review');const pair=(term,value,change)=>{const description=el('dd',value);if(change){const action=button('Change '+term.toLowerCase(),()=>changePage(change));action.dataset.wizardChange=change;description.append(action);}summary.append(el('dt',term),description);};
        pair('Intent',p.intent==='state'?'Running count or total':'Individual matching records','intent');pair('Data',p.title+' · '+p.source,'data');if(purposes(p).length)pair('Purpose',metadata?'Keep inscription metadata as encoded CBOR hex':'Keep reveal records','purpose');pair('Filter',filterSummary(a,p),'filter');
        if(p.intent==='rows')pair('Columns',[a.key,...a.columns.filter(name=>name!==a.key)].join(', ')+(metadata?' · metadata_hex is encoded bytes, not decoded fields':''),'columns');else pair('Measure',a.metric==='sum'?'Add output value in satoshis':'Add one for each matching event'+(!p.sum?' · only supported measure on this path':''),p.sum?'measure':null);
        const key=keys(p).find(item=>item.id===a.key);pair('Key',(key?.title||a.key)+' · '+(key?.detail||''),keys(p).length>1?'key':null);pair('History',p.history+' from height '+a.origin+(p.storage?' · '+p.storage:'')+(p.intent==='rows'?' · '+(a.conflict==='identical'?'identical duplicates allowed':'unique keys required'):''),'history');pair('State',p.intent==='state'?'One typed unsigned integer per key. No prior events are assumed.':'Independent rows; no running state is needed.');pair('Dependencies',a.dependency?a.dependency.instance+' / '+a.dependency.export+' at revision '+a.dependency.revision:'None. This task can use the selected source directly.',p.scalar?'dependencies':null);question.append(summary);
        if(metadata)note('No metadata decoding is implied. Empty or malformed CBOR tag bytes can be retained; decoded keys need explicit cbor.decode / cbor.key expressions.');
        const planned=compiledShape||shape(a,catalogue),shapeHost=el('section',undefined,'wizard-shape');shapeHost.dataset.wizard='shape';shapeHost.append(el('h4',compiledShape?'Compiler output shape':'Planned output shape'),el('p',planned.note));const target=el('div');shapeHost.append(target);if(renderShape)renderShape(target,planned);else{const table=el('table'),head=el('tr');head.append(el('th','Column'),el('th','Type'));table.append(head);for(const column of planned.tables[0]?.columns||[]){const row=el('tr');row.append(el('td',column.name),el('td',typeof column.type==='string'?column.type:JSON.stringify(column.type)));table.append(row);}target.append(table);}question.append(shapeHost);
        const details=el('details'),summaryJSON=el('summary','Review nested recipe JSON'),code=el('pre');try{code.textContent=documentText();}catch(e){code.textContent=e.message;}details.append(summaryJSON,code);question.append(details);
        const actions=el('div',undefined,'wizard-controls'),check=button(busy?'Validating…':'Validate recipe',validate,'validate'),use=button('Use this recipe',useRecipe,'apply');check.disabled=busy;use.disabled=busy||!receipt||receipt.revision!==revision;actions.append(check,use);question.append(actions);advanced();
      }
      if(focus){const title=question.querySelector('h3');if(title){title.tabIndex=-1;title.focus({preventScroll:true});question.scrollIntoView({block:'nearest'});}}
      else if(focusKey){const restored=[...question.querySelectorAll('input,select,button')].find(node=>node.tagName===focusKey.tag&&(focusKey.label?node.getAttribute('aria-label')===focusKey.label:focusKey.name?node.name===focusKey.name&&node.value===focusKey.value:focusKey.wizard?node.dataset.wizard===focusKey.wizard:false));if(restored){restored.focus({preventScroll:true});if(focusKey.start!==null&&focusKey.start!==undefined&&typeof restored.setSelectionRange==='function')try{restored.setSelectionRange(focusKey.start,focusKey.end);}catch{}}}
    }
    async function loadCatalogue(){catalogueError='';render(false);try{const value=await getCatalogue();if(value?.version!==1||!Array.isArray(value.sources))throw Error('Unsupported capability catalogue.');catalogue=value;const first=paths(catalogue).find(p=>p.intent===intent);if(!first)throw Error('No supported Wizard path is available in this compiler.');if(!chosen)choosePath(first.id);render(false);}catch(e){catalogue=null;catalogueError='Could not read installed recipe capabilities: '+e.message;render(false);}}
    const api={state:()=>({step,intent,path:chosen,sequence:journey(),answers:copy(Object.fromEntries(answers)),validated:!!receipt}),refresh:loadCatalogue};root.gatewayRecipeWizard=api;render(false);loadCatalogue();return api;
  }
  global.GatewayRecipeWizard={paths,defaults,purposes,setPurpose,sequence,build,shape,keys,requiredFields,eligibleExports,mount};
})(typeof window==='undefined'?globalThis:window);
