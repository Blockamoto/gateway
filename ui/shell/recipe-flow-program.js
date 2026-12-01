(function(global){
  'use strict';
  const copy=v=>JSON.parse(JSON.stringify(v)),idOK=v=>/^[a-z0-9][a-z0-9_-]{0,63}$/.test(v||'');
  const operations={builder_begin:['name','builder_kind'],builder_add:['name','as','expr','key'],builder_freeze:['name','as'],builder_drop:['name'],for_script_tokens:['name','expr','body','else'],for_events:['body'],for_range:['name','expr','body'],for_each:['name','expr','body'],let:['name','expr'],read:['name','table','key'],put:['table','key','expr'],delete:['table','key'],if:['expr','body','else'],require:['name','expr'],emit:['table','key','expr'],write:['table','expr']};
  const arities={grouped_find:2,eq:2,not:1,present:1,add_uint:2,sub_uint:2,add_money:2,sub_money:2,less_equal:2,outpoint:2,output_ref:3,input_ref:3,destination:1,payment_destination:1,retains:2,bip30_exception:3,get:2,range_empty:0,range_subsidy:1,range_concat:2,range_split:2,range_value:1,range_at:2,text_concat:2,inscription_ref:3,bytes_length:1,bytes_ascii:1,bytes_slice:3,bytes_concat:2,bytes_equal:2,bytes_find:2,bytes_find_fold_ascii:2,decimal_parse:1,decimal_format:1,media_type:1,list_length:1,list_at:2,list_contains:2,and:2,or:2,bit_and:2,uint_bytes_le:2,bytes_sha256:1,bytes_reverse:1,bytes_trim_end:2,object_set:3,script_tokens:1,script_token_at:2,bytes_utf8:1,bytes_hex:1,bytes_u64_le:1,list_append:2,list_concat:2,object_find:2,cbor_item:2,bytes_brotli:2,bytes_arc4:2,json_item:2,leb128_u128:2,mul_uint:2};
  const scalarArities={eq:2,not:1,and:2,or:2,present:1,valid:1,'dependency.lookup':2,'cbor.decode':1,'cbor.key':2,'cbor.index':2,'cbor.scalar':1};
  const config={source:['source','storage','execution_profile'],step:['op','name','builder_kind','as'],field:['path'],literal:['literal'],variable:['name'],call:['function'],object:['fields'],table:['table','key','conflict','enabled'],sink:['table'],dependency:['dependency'],lookup:['lookup'],export:['export']};
  const valueKinds=['field','literal','variable','call','object'],declKinds=['table','sink','dependency','lookup','export'];
  const declName=n=>['table','sink'].includes(n.kind)?n.table:n[n.kind]?.name;
  const history=storage=>!storage||storage==='rows.json.v1'?'sparse':storage==='bitcoin.address.cow.v1'?'projection':['tables.cow.v1','bitcoin.utxo.cow.v2','bitcoin.sats.cow.v1'].includes(storage)?'ordered':(()=>{throw Error('Unsupported storage contract.');})();
  const canonical=v=>Array.isArray(v)?v.map(canonical):v&&typeof v==='object'?Object.fromEntries(Object.keys(v).sort().map(k=>[k,canonical(v[k])])):v;
  const same=(a,b)=>JSON.stringify(canonical(a))===JSON.stringify(canonical(b));
  function normalized(d){
    const r=copy(d);delete r.flow;r.dependencies=r.dependencies||[];
    for(const key of ['lookups','exports','steps'])if(!r[key]?.length)delete r[key];
    function visit(x){if(!x||typeof x!=='object')return;if(Array.isArray(x)){x.forEach(visit);return;}
      if(x.kind){if(x.kind==='bool'&&x.bool===false)delete x.bool;if(['text','bytes'].includes(x.kind)&&x[x.kind]==='')delete x[x.kind];}
      for(const k of ['body','else','args'])if(Array.isArray(x[k])&&!x[k].length)delete x[k];
      Object.values(x).forEach(visit);
    }visit(r.ordered);return r;
  }
  function analyze(g){
    if(g?.version!==2||!Array.isArray(g.nodes)||!g.nodes.length||g.nodes.length>4096||!Array.isArray(g.edges)||g.edges.length>8192)throw Error('Flow v2 requires 1â€“4096 nodes.');
    const nodes=new Map(),inputs=new Map(),controls=new Map(),out=new Map(),degree=new Map();let source;
    const slot=(id,p)=>id+'\0'+p;
    for(const n of g.nodes){if(!idOK(n.id)||nodes.has(n.id)||!Number.isSafeInteger(n.x)||!Number.isSafeInteger(n.y)||Math.abs(n.x)>10000000||Math.abs(n.y)>10000000||!config[n.kind]||Object.keys(n).some(k=>!['id','kind','x','y',...config[n.kind]].includes(k)))throw Error('Invalid node configuration: '+n.id);if(n.kind==='source'){if(source)throw Error('Choose exactly one source.');source=n;}nodes.set(n.id,n);}
    if(!source)throw Error('Add a source.');const typed=!!source.storage,functions=typed?arities:scalarArities;history(source.storage);
    for(const e of g.edges){const a=nodes.get(e.from),b=nodes.get(e.to),p=e.from_port,q=e.to_port;if(!a||!b||a===b||inputs.has(slot(e.to,q))||Object.keys(e).some(k=>!['from','to','from_port','to_port'].includes(k)))throw Error('Invalid or duplicate connection.');let valid=false;
      if(['entry','next','body','else'].includes(p)){valid=b.kind==='step'&&q==='in'&&(a.kind==='source'&&p==='entry'||a.kind==='step'&&(p==='next'||p==='body'&&['if','for_events','for_range','for_each','for_script_tokens'].includes(a.op)||p==='else'&&['if','for_script_tokens'].includes(a.op)))&&!controls.has(slot(e.from,p));controls.set(slot(e.from,p),e);}
      if(p==='value')valid=valueKinds.includes(a.kind)&&(b.kind==='step'&&['expr','key'].includes(q)||b.kind==='call'&&/^arg:(0|[1-9][0-9]*)$/.test(q)&&Number(q.slice(4))<functions[b.function]||b.kind==='object'&&(b.fields||[]).some(k=>q==='member:'+k));
      if(p==='table')valid=['table','sink','dependency','lookup'].includes(a.kind)&&b.kind==='step'&&q==='table';
      if(p==='declare')valid=declKinds.includes(a.kind)&&!!declName(a)&&b.id===source.id&&q===a.kind+':'+declName(a);
      if(!valid)throw Error('Incompatible ports: '+e.from+'.'+p+' â†’ '+e.to+'.'+q);
      inputs.set(slot(e.to,q),e);out.set(e.from,[...(out.get(e.from)||[]),e.to]);degree.set(e.to,(degree.get(e.to)||0)+1);
    }
    const queue=g.nodes.filter(n=>!degree.get(n.id)).map(n=>n.id);let seen=0;while(queue.length){const id=queue.shift();seen++;for(const to of out.get(id)||[]){degree.set(to,degree.get(to)-1);if(!degree.get(to))queue.push(to);}}if(seen!==nodes.size)throw Error('Connection cycle. Use explicit state read/put operations.');
    return {nodes,source,typed,functions,inputs,controls,slot,input:(id,p)=>inputs.get(slot(id,p)),next:(id,p)=>controls.get(slot(id,p))?.to};
  }
  function compile(identity,g){
    const a=analyze(g),{source,typed,nodes}=a,origin=Number(identity.origin);
    if(!idOK(identity.id)||!String(identity.name||'').trim()||!Number.isSafeInteger(origin)||origin<0)throw Error('Choose an ID, name and non-negative origin.');
    const d={format:'gateway-recipe',version:1,id:identity.id,name:identity.name,source:source.source,origin,history:history(source.storage),dependencies:[],tables:[]},declared=new Set();if(source.storage)d.storage=source.storage;if(source.execution_profile){if(!typed||source.execution_profile!=='gateway-ordered-streaming-v2')throw Error('Unsupported execution profile.');d.execution_profile=source.execution_profile;}
    for(const n of g.nodes){if(!declKinds.includes(n.kind)||a.input(source.id,n.kind+':'+declName(n))?.from!==n.id)continue;declared.add(n.id);if(n.kind==='table'&&n.enabled)d.tables.push({name:n.table,key:n.key,...(n.conflict?{on_conflict:n.conflict}:{})});if(['dependency','lookup','export'].includes(n.kind)){const key={dependency:'dependencies',lookup:'lookups',export:'exports'}[n.kind];(d[key]??=[]).push(copy(n[n.kind]));}}
    let work=0;
    const expressionInput=(id,p,depth=0)=>{const e=a.input(id,p);if(!e)throw Error('Connect '+id+'.'+p+'.');return expression(e.from,depth);};
    function expression(id,depth=0){if(++work>10000||depth>32)throw Error('Expression expansion exceeds budget.');const n=nodes.get(id);
      if(n.kind==='field'){if(!n.path?.length||typed&&n.path.length!==1)throw Error('Choose a source field path.');return {field:typed?n.path[0]:n.path};}
      if(n.kind==='variable'){if(!n.name)throw Error('Choose a variable name.');return {[typed?'var':'variable']:n.name};}
      if(n.kind==='literal'){if(!Object.hasOwn(n,'literal'))throw Error('Set a literal value.');return {literal:copy(n.literal)};}
      if(n.kind==='call'){if(n.function==='grouped_find'&&source.execution_profile!=='gateway-ordered-streaming-v2')throw Error('grouped_find requires the streaming execution profile.');if(!Object.hasOwn(a.functions,n.function))throw Error('Unknown function '+n.function);return {call:n.function,args:Array.from({length:a.functions[n.function]},(_,i)=>expressionInput(id,'arg:'+i,depth+1))};}
      if(n.kind==='object'){if(!Array.isArray(n.fields)||new Set(n.fields).size!==n.fields.length||n.fields.some(f=>!f))throw Error('Choose unique object member names.');return {object:Object.fromEntries(n.fields.map(k=>[k,expressionInput(id,'member:'+k,depth+1)]))};}
      throw Error('A value node is required.');
    }
    function chain(owner,port,depth=0){if(depth>32)throw Error('Control nesting exceeds budget.');const steps=[];for(let id=a.next(owner,port);id;id=a.next(id,'next')){if(steps.length>=256)throw Error('Too many sequential steps.');const n=nodes.get(id),op=n.op,allowed=operations[op];if(!allowed||(!typed&&!['let','require','write'].includes(op))||typed&&op==='write')throw Error('Unsupported operation '+op);if((op.startsWith('builder_')||op==='for_script_tokens')&&source.execution_profile!=='gateway-ordered-streaming-v2')throw Error('Choose the streaming execution profile.');if(op==='for_events'&&depth!==0)throw Error('Event iteration belongs at the source.');if(['let','read','for_range','for_each','for_script_tokens','builder_begin','builder_add','builder_freeze','builder_drop'].includes(op)&&!n.name)throw Error('Choose a variable name for '+id);const s={op};if(n.name)s[typed?'name':'as']=n.name;if(n.builder_kind){if(op!=='builder_begin')throw Error('Unexpected builder kind.');s.kind=n.builder_kind;}if(n.as){if(!['builder_add','builder_freeze'].includes(op))throw Error('Unexpected result variable.');s.as=n.as;}if(op==='builder_begin'&&!['list','bytes','groups'].includes(n.builder_kind))throw Error('Choose a builder kind.');if(op==='builder_freeze'&&!n.as)throw Error('Choose a result variable.');
        if(allowed.includes('table')){const t=nodes.get(a.input(id,'table')?.from);if(!t||!declared.has(t.id))throw Error('Connect a declared table to '+id);if(t.kind==='table'&&!t.enabled){if(typed&&d.history==='sparse'&&op==='emit'||!typed&&op==='write')continue;throw Error('State table '+t.table+' is used but disabled.');}if(!['table','sink'].includes(t.kind)&&op!=='read')throw Error('Dependencies and lookups are read-only.');s.table=declName(t);if(typed)s.key=expressionInput(id,'key');}
        else if(op==='builder_add'&&!a.input(id,'table')){if(a.input(id,'key'))s.key=expressionInput(id,'key');}else if(a.input(id,'table')||a.input(id,'key'))throw Error('Unexpected table or key connection.');
        if(allowed.includes('expr')){let v=expressionInput(id,'expr'),key=typed?'expr':{let:'value',require:'test',write:'row'}[op];if(op==='write'){if(!v.object)throw Error('Write requires an object row.');v=v.object;}s[key]=v;}else if(a.input(id,'expr'))throw Error('Unexpected expression connection.');
        for(const branch of ['body','else'])if(allowed.includes(branch)&&(branch==='body'||a.next(id,branch)))s[branch]=chain(id,branch,depth+1);steps.push(s);
      }return steps;}
    const steps=chain(source.id,'entry');if(typed){if(steps.length!==1||steps[0].op!=='for_events')throw Error('Connect one event loop to the source entry.');d.ordered={steps};}else d.steps=steps;
    if(!d.tables.length)throw Error('Select at least one table.');d.flow=copy(g);return d;
  }
  function fromDefinition(d){
    if(!d||d.format!=='gateway-recipe'||d.version!==1)return null;
    if(d.flow){if(d.flow.version!==2)return null;try{return same(normalized(compile(d,d.flow)),normalized(d))?copy(d.flow):null;}catch{return null;}}
    try{
      const g={version:2,nodes:[],edges:[]};let serial=0;
      function node(kind,config={}){const n={id:'n'+(++serial),kind,x:30,y:30,...config};g.nodes.push(n);return n.id;}
      const edge=(from,from_port,to,to_port)=>g.edges.push({from,from_port,to,to_port});
      const source=node('source',{source:d.source,...(d.storage?{storage:d.storage}:{}),...(d.execution_profile?{execution_profile:d.execution_profile}:{})}),typed=!!d.storage,tables=new Map();
      for(const t of d.tables||[]){const id=node('table',{table:t.name,key:t.key,...(t.on_conflict?{conflict:t.on_conflict}:{}),enabled:true});edge(id,'declare',source,'table:'+t.name);tables.set(t.name,id);}
      for(const [kind,key]of [['dependency','dependencies'],['lookup','lookups'],['export','exports']])for(const v of d[key]||[]){const id=node(kind,{[kind]:copy(v)});edge(id,'declare',source,kind+':'+v.name);if(kind!=='export')tables.set(v.name,id);}
      function expr(e){if(!e||typeof e!=='object')throw Error('Invalid expression');const modes=['field','literal','variable','var','call','object'].filter(k=>Object.hasOwn(e,k));if(modes.length!==1)throw Error('Ambiguous expression');const mode=modes[0];if(Object.keys(e).some(k=>![mode,...(mode==='call'?['args']:[])].includes(k)))throw Error('Extra expression member');
        if(mode==='field')return node('field',{path:typed?[e.field]:copy(e.field)});
        if(mode==='literal')return node('literal',{literal:copy(e.literal)});
        if(mode==='var'||mode==='variable')return node('variable',{name:e[mode]});
        if(mode==='call'){const id=node('call',{function:e.call});(e.args||[]).forEach((v,i)=>edge(expr(v),'value',id,'arg:'+i));return id;}
        const id=node('object',{fields:Object.keys(e.object)});for(const [k,v]of Object.entries(e.object))edge(expr(v),'value',id,'member:'+k);return id;
      }
      function chain(steps,owner,port){for(const s of steps||[]){const op=s.op,id=node('step',{op,...((typed?s.name:s.as)?{name:typed?s.name:s.as}:{}),...(typed&&s.as?{as:s.as}:{}),...(s.kind?{builder_kind:s.kind}:{})});edge(owner,port,id,'in');owner=id;port='next';if(s.table){let table=tables.get(s.table);if(!table){table=node('sink',{table:s.table});edge(table,'declare',source,'sink:'+s.table);tables.set(s.table,table);}edge(table,'table',id,'table');}for(const [key,val]of Object.entries(s)){if(['op','name','kind','as','table'].includes(key))continue;if(['body','else'].includes(key))chain(val,id,key);else if(['expr','value','test','row','key'].includes(key))edge(expr(key==='row'?{object:val}:val),'value',id,key==='key'?'key':'expr');else throw Error('Unsupported instruction member');}}
      }chain(typed?d.ordered?.steps:d.steps,source,'entry');
      layout(g);if(!same(normalized(compile(d,g)),normalized(d)))return null;return g;
    }catch{return null;}
  }
  // Inline a typed consumer at the producer's sole row output. This is an
  // authoring transformation: the saved graph still contains every primitive.
  function compose(producer,consumer,identity={}){
    if(!fromDefinition(producer)||!fromDefinition(consumer)||producer.history!=='sparse'||producer.storage!=='rows.json.v1'||producer.tables.length!==1||(producer.exports||[]).length||!consumer.ordered||consumer.ordered.steps.length!==1||consumer.ordered.steps[0].op!=='for_events')throw Error('Composition requires one typed row output and a typed event consumer.');
    const table=producer.tables[0].name,fields=new Set();let emitCount=0;
    function scan(steps){for(const s of steps){if(s.op==='emit'){if(s.table!==table||!s.expr?.object)throw Error('Producer outputs must be explicit object rows.');const keys=Object.keys(s.expr.object);if(emitCount++&&keys.some(k=>!fields.has(k))||emitCount>1&&keys.length!==fields.size)throw Error('Producer rows need one explicit field schema.');keys.forEach(k=>fields.add(k));}scan(s.body||[]);scan(s.else||[]);}}scan(producer.ordered.steps);if(!emitCount)throw Error('Producer has no row output.');
    function expr(e,prefix,incoming){if(!e)return e;if(Object.hasOwn(e,'literal'))return copy(e);if(e.var)return {var:prefix+e.var};if(e.field){if(!incoming)return copy(e);if(!fields.has(e.field))throw Error('Producer row has no '+e.field+' field required by the consumer.');return {call:'get',args:[{var:'__flow_row'},{literal:{kind:'text',text:e.field}}]};}if(e.call)return {call:e.call,args:(e.args||[]).map(x=>expr(x,prefix,incoming))};if(e.object)return {object:Object.fromEntries(Object.entries(e.object).map(([k,v])=>[k,expr(v,prefix,incoming)]))};throw Error('Unsupported expression.');}
    function steps(list,prefix,incoming){return list.flatMap(s=>{if(!incoming&&s.op==='emit')return [{op:'let',name:'__flow_row',expr:expr(s.expr,prefix,false)},...steps(consumer.ordered.steps[0].body||[],'consumer_',true)];const result={op:s.op};if(s.name)result.name=prefix+s.name;if(s.as)result.as=prefix+s.as;if(s.kind)result.kind=s.kind;if(s.table)result.table=s.table;for(const k of ['expr','key'])if(s[k])result[k]=expr(s[k],prefix,incoming);for(const k of ['body','else'])if(s[k])result[k]=steps(s[k],prefix,incoming);return [result];});}
    const d={...copy(consumer),id:identity.id||'composed-flow',name:identity.name||producer.name+' â†’ '+consumer.name,origin:identity.origin??Math.max(producer.origin,consumer.origin),source:producer.source,dependencies:[...(producer.dependencies||[]),...(consumer.dependencies||[])],ordered:{steps:steps(producer.ordered.steps,'producer_',false)}};delete d.flow;if(producer.execution_profile&&consumer.execution_profile&&producer.execution_profile!==consumer.execution_profile)throw Error('Execution profiles differ.');if(producer.execution_profile)d.execution_profile=producer.execution_profile;
    const lookups=[...(producer.lookups||[]),...(consumer.lookups||[])];if(lookups.length)d.lookups=lookups;else delete d.lookups;
    const names=[...d.tables.map(t=>t.name),...d.dependencies.map(x=>x.name),...lookups.map(x=>x.name)];if(new Set(names).size!==names.length)throw Error('Table and input aliases must be distinct before composition.');
    const g=fromDefinition(d);if(!g)throw Error('Composed program exceeds supported graph structure.');return compile(d,g);
  }
  // Explicit authoring operation: identical leaf inputs may feed many ports.
  // Compilation expands each use, so variables still resolve at execution time.
  function shareInputs(graph){
    analyze(graph);const g=copy(graph),seen=new Map(),aliases=new Map();
    g.nodes=g.nodes.filter(n=>{if(!['field','variable','literal'].includes(n.kind))return true;const {id,x,y,...value}=n,key=JSON.stringify(canonical(value));if(seen.has(key)){aliases.set(id,seen.get(key));return false;}seen.set(key,id);return true;});
    g.edges=g.edges.map(e=>({...e,from:aliases.get(e.from)||e.from,to:aliases.get(e.to)||e.to}));analyze(g);return g;
  }
  function layout(g){for(const n of g.nodes){n.x=0;n.y=0;}}
  global.GatewayRecipeFlowProgram={analyze,compile,fromDefinition,compose,shareInputs,normalized,same,layout,operations,arities,scalarArities,valueKinds,declKinds,declName,config,copy};
})(typeof window==='undefined'?globalThis:window);
