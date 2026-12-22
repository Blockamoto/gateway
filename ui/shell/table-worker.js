'use strict';
// User source is parsed as data in this worker and runs only in QuickJS/WASM.
// Only selected, read-only data and deferred formula arguments cross the boundary.
importScripts('/shell/table-expressions.js','/shell/table-runtime.js');

const fail=message=>{throw Error(message)};
const conversions=new Set(['BigInt','String','Boolean','Number','parseInt']);
const math=new Set(['abs','min','max','ceil','floor','round','trunc','sign']);
const methods=new Set(['toString','toLowerCase','toUpperCase','slice','substring','includes','indexOf',
  'startsWith','endsWith','padStart','padEnd','trim','repeat','replace','replaceAll','charAt','charCodeAt',
  'at','push','join','codePointAt']);
const forbidden=new Set(['Error','eval','arguments','constructor','__proto__','prototype','globalThis','Date','Math',
  'Function','fetch','XMLHttpRequest','window','self','document','process','require','importScripts','performance',
  'crypto','WebAssembly','Promise','Proxy','Symbol','Object','Reflect','setTimeout','setInterval','postMessage']);
const binary=new Set(['+','-','*','/','%','**','&','|','^','<<','>>','>>>','===','!==','==','!=','>','<','>=','<=']);
const validName=name=>typeof name==='string'&&/^[A-Za-z_]\w{0,63}$/.test(name)&&!forbidden.has(name)&&!conversions.has(name);

const strictPrefix='"use strict";\n';
function recordSymbol(points,node){
  if(points)points.push({name:node.name,start:node.start-strictPrefix.length,end:node.end-strictPrefix.length});
}
function declaration(source,points){
  if(typeof source!=='string'||source.length>16384)fail('JavaScript functions must fit in 16,384 characters.');
  const program=TableVM.parse(strictPrefix+source,{ecmaVersion:2022});
  const nodes=program.body.slice(1).filter(n=>n.type!=='EmptyStatement'),fn=nodes[0];
  if(nodes.length!==1||fn.type!=='FunctionDeclaration'||fn.async||fn.generator||!validName(fn.id.name))
    fail('Write one named JavaScript function, for example function DOUBLE(x) { return x * 2n; }');
  const directives=fn.body.body.filter(n=>n.directive?.startsWith('use ')&&n.directive!=='use strict');
  const mode=directives[0]?.directive.slice(4)||'value';
  if(directives.length>1||!['value','bytes','lazy','prefix'].includes(mode))fail('Use one of "use lazy", "use bytes" or "use prefix".');
  let rest='',required=0,optional=false;
  const params=fn.params.map(p=>{
    if(p.type==='RestElement')return rest=p.argument.name;
    if(p.type==='AssignmentPattern'){
      const v=p.right;
      if(v.type!=='Literal'||!(typeof v.value==='bigint'||Number.isSafeInteger(v.value)||v.value===null))
        fail('Use an integer or null as the parameter default.');
      optional=true;
      return p.left.name;
    }
    if(optional)fail('Place required arguments first.');
    required++;
    return p.name;
  });
  if(params.length>32||!params.every(validName)||new Set(params).size!==params.length)fail('Use distinct names for up to 32 parameters.');
  if(mode==='prefix'&&(required!==1||params.length!==1))fail('A prefix function takes exactly one source field.');
  if(mode==='lazy'&&optional)fail('Lazy arguments cannot have default values.');
  const arity=required===params.length?required:[required,rest?32:params.length];
  recordSymbol(points,fn.id);
  return {name:fn.id.name,params,source,body:fn.body,parameterNodes:fn.params,mode,rest,arity};
}

// Validate the entire syntax tree, including dead branches. An identifier can
// only read a parameter or local. Calls bind directly to verified declarations.
function inspect(fn,library,points){
  const locals=new Set(fn.params),calls=new Set();
  let budget=2048,returns=false;
  const error=message=>fail(fn.name+' · '+message);
  function local(node){
    if(node.type!=='Identifier'||!locals.has(node.name))error('Unknown local '+(node.name||node.type)+'. Pass fields as parameters.');
  }
  function walk(n,depth=0){
    if(!n)return;
    if(depth>64||--budget<0)error('Function is too complex.');
    const visit=child=>walk(child,depth+1);
    switch(n.type){
    case 'BlockStatement':n.body.forEach(visit);break;
    case 'EmptyStatement':case 'BreakStatement':case 'ContinueStatement':break;
    case 'ReturnStatement':
      if(!n.argument)error('Return a scalar value or null.');
      returns=true;visit(n.argument);break;
    case 'ExpressionStatement':visit(n.expression);break;
    case 'VariableDeclaration':
      for(const d of n.declarations){
        if(d.id.type!=='Identifier'||!validName(d.id.name))error('Choose a different local variable name.');
        visit(d.init);locals.add(d.id.name);
      }
      break;
    case 'Identifier':local(n);break;
    case 'Literal':
      if(n.regex||(typeof n.value==='number'&&!Number.isSafeInteger(n.value)))error('Use exact integers, strings, booleans or null. Write large integers with an n suffix.');
      break;
    case 'ArrayExpression':n.elements.forEach(visit);break;
    case 'ThrowStatement':{
      const e=n.argument;
      if(e.type!=='CallExpression'||e.callee.type!=='Identifier'||e.callee.name!=='Error'||e.optional||
        e.arguments.length!==1||e.arguments[0].type!=='Literal'||typeof e.arguments[0].value!=='string')
        error('Throw an Error with a fixed message.');
      break;
    }
    case 'TemplateLiteral':n.expressions.forEach(visit);break;
    case 'UnaryExpression':
      if(!['+','-','~','!','typeof'].includes(n.operator))error('Unsupported unary operator.');
      visit(n.argument);break;
    case 'AssignmentExpression':local(n.left);visit(n.right);break;
    case 'UpdateExpression':local(n.argument);break;
    case 'BinaryExpression':case 'LogicalExpression':
      if(n.type==='BinaryExpression'&&!binary.has(n.operator))error('Unsupported operator '+n.operator+'.');
      visit(n.left);visit(n.right);break;
    case 'ConditionalExpression':case 'IfStatement':visit(n.test);visit(n.consequent);visit(n.alternate);break;
    case 'ForStatement':visit(n.init);visit(n.test);visit(n.update);visit(n.body);break;
    case 'WhileStatement':case 'DoWhileStatement':visit(n.test);visit(n.body);break;
    case 'MemberExpression':
      if(!n.computed&&!n.optional&&n.object.type==='ThisExpression'&&['position','previous'].includes(n.property.name))break;
      if(n.computed||n.optional||n.property.name!=='length')error('Use length, this.position or this.previous.');
      visit(n.object);break;
    case 'CallExpression':{
      const callee=n.callee;
      if(n.optional||n.arguments.length>32)error('Use direct calls with up to 32 arguments.');
      if(callee.type==='Identifier'){
        const name=callee.name;
        if(fn.mode==='lazy'&&fn.params.includes(name)&&name!==fn.rest&&!n.arguments.length)break;
        if(locals.has(name))error('Dynamic calls are unavailable.');
        if(!conversions.has(name)){
          const helper=library.get(name);
          if(!helper)error('Unknown JavaScript function '+name+'. Helper names are case sensitive.');
          const [lo,hi]=Array.isArray(helper.arity)?helper.arity:[helper.arity,helper.arity];
          if(n.arguments.length<lo||n.arguments.length>hi)error(name+' expects '+(lo===hi?lo:lo+'–'+hi)+' arguments.');
          if(helper.mode==='prefix'&&fn.mode!=='prefix')error('Call '+name+' with a source field in a formula, or within a prefix function.');
          recordSymbol(points,callee);
          calls.add(name);
        }
      }else if(callee.type==='MemberExpression'&&!callee.computed&&!callee.optional){
        const method=callee.property.name;
        if(callee.object.type==='Identifier'&&callee.object.name==='Math'){
          if(!math.has(method))error('Math.'+method+' is unavailable.');
        }else if(callee.object.type==='Identifier'&&callee.object.name==='String'){
          // The pure inverse of codePointAt. Keep the receiver and arity
          // explicit so the generic method list stays unchanged.
          if(method!=='fromCodePoint'||n.arguments.length!==1)error('Use String.fromCodePoint with one argument.');
        }else{
          if(!methods.has(method))error('Unavailable method '+method+'.');
          visit(callee.object);
        }
      }else if(fn.mode==='lazy'&&fn.rest&&!n.arguments.length&&callee.type==='CallExpression'&&
        callee.callee.type==='MemberExpression'&&callee.callee.object.type==='Identifier'&&
        callee.callee.object.name===fn.rest&&callee.callee.property.name==='at'){
        visit(callee);
      }else error('Dynamic calls are unavailable.');
      n.arguments.forEach(visit);break;
    }
    default:error(n.type+' is unavailable in Table functions.');
    }
  }
  walk(fn.body);
  if(!returns)error('A function must return a value.');
  const result={name:fn.name,params:fn.params,source:fn.source,calls:[...calls]};
  // This comparison key never grants permission to execute a recipe. Use the
  // validated syntax tree, never a textual rename inside a string or comment.
  const slots=new Map([...locals].map((name,i)=>[name,i]));
  const targets=new Map(result.calls.map((name,i)=>[name,i]));
  function shape(n,parent,key){
    if(!n||typeof n!=='object')return typeof n==='bigint'?['bigint',String(n)]:n;
    if(Array.isArray(n))return n.map(v=>shape(v,n,key));
    if(n.type==='Identifier'){
      if(parent.type==='MemberExpression'&&key==='property')return ['member',n.name];
      if(parent.type==='CallExpression'&&key==='callee'&&targets.has(n.name))return ['call',targets.get(n.name)];
      return slots.has(n.name)?['slot',slots.get(n.name)]:['global',n.name];
    }
    if(n.type==='Literal')return ['literal',typeof n.value,String(n.value)];
    return Object.keys(n).filter(k=>!['start','end','loc','raw'].includes(k)).sort()
      .map(k=>[k,shape(n[k],n,k)]);
  }
  result.shape=GatewayExpressions.packageDigest(['table-js-comparison/1',fn.mode,fn.arity,
    shape(fn.parameterNodes),shape(fn.body)]);
  if(fn.mode!=='value')result.mode=fn.mode;
  if(Array.isArray(fn.arity))result.arity=fn.arity;
  return result;
}

// A library declaration must pass exactly the same checks as a pasted copy.
// The native Table evaluator may use the statically compiled declaration.
// Calls from the editor use that declaration's source inside the same VM.
let standard;
function standards(){
  if(standard)return standard;
  const entries=GatewayExpressions.builtins.map(name=>GatewayExpressions.inspectBuiltin(name));
  const declarations=new Map(entries.map(item=>[item.name,declaration(item.source)]));
  const checked=entries.map(item=>{
    const fn=declarations.get(item.name),copy=inspect(fn,declarations);
    if(fn.mode!==item.mode||JSON.stringify(fn.arity)!==JSON.stringify(item.arity)||
      JSON.stringify(copy.calls.slice().sort())!==JSON.stringify(item.calls.slice().sort()))
      fail('Invalid library declaration for '+item.name+'.');
    return copy;
  });
  return standard={declarations,checked};
}

function readFunctions(sources,symbols){
  if(!Array.isArray(sources)||sources.length>128||sources.some(s=>typeof s!=='string')||sources.reduce((n,s)=>n+s.length,0)>262144)
    fail('Use up to 128 JavaScript functions and 256 KiB of source.');
  const declarations=sources.map(source=>{
    const points=symbols?[]:null;
    const fn=declaration(source,points);
    if(symbols)symbols.set(fn.name,points);
    return fn;
  });
  const library=new Map(standards().declarations);
  if(symbols)for(const key of library.keys())if(GatewayExpressions.formerlyBundled(key))library.delete(key);
  for(const fn of declarations){
    if(library.has(fn.name))fail('Duplicate function '+fn.name+'.');
    library.set(fn.name,fn);
  }
  return declarations.map(fn=>inspect(fn,library,symbols?.get(fn.name)));
}

// Older Table exports included source for functions that are now always
// available. Check those bytes in isolation. This path never executes them.
function unbundle({book,columns,fingerprint}){
  const api=GatewayExpressions;
  const isJS=s=>/^\s*(?:function\b|\/[*/])/.test(s);
  const symbols=new Map();
  const sources=book.functions.filter(isJS);
  const external=readFunctions(sources,symbols);
  const config={columns,external,functions:book.functions.filter(s=>!isJS(s)),formulas:book.formulas};
  let identity=api.bundledIdentity(config);
  const earlier=identity.fingerprint!==fingerprint;
  if(earlier)identity=api.legacyIdentity(config);
  if(identity.fingerprint!==fingerprint)fail('A formula or function is missing or its fingerprint has changed.');

  // Stock functions and every function they depend on must match. Preserve
  // edits as visible, distinct definitions, including any modified call chain.
  let at=0;
  const items=book.functions.map((source,i)=>{
    const js=isJS(source)?external[at++]:null;
    const name=js?js.name:source.trim().replace(/^=\s*/,'').split('(')[0].trim();
    const key=name.toUpperCase();
    const builtin=api.formerlyBundled(key)?api.inspectBuiltin(key):null;
    const description=book.descriptions?.[i]||'';
    const stock=builtin&&js&&builtin.source===source&&(!description||description===builtin.description);
    return {name,key,source,description,builtin,js,stock};
  });
  const reserved=new Set([...api.builtins,...items.map(f=>f.key)]);
  const names=new Map(),removed=new Set();
  function keep(item){
    let next='MY_'+item.key;
    for(let i=2;reserved.has(next);i++)next='MY_'+item.key+'_'+i;
    reserved.add(next);names.set(item.key,next);
  }
  for(const item of items)if(item.builtin&&!item.stock)keep(item);
  let changed=true;
  while(changed){
    changed=false;
    for(const item of items)if(item.stock&&!names.has(item.key)&&item.js.calls.some(k=>names.has(k.toUpperCase()))){
      keep(item);changed=true;
    }
  }
  // Rewrite only identifiers in calls or declarations. Leave quoted text,
  // bracketed field names, comments and JavaScript local variables intact.
  const rename=name=>names.get(name.toUpperCase())||name;
  function expression(source,declaration){
    const equal=source.indexOf('=',source.search(/[^\s=]/));
    const left=source.slice(0,equal+1),right=source.slice(equal+1);
    const pattern=/"(?:""|[^"])*"|'(?:''|[^'])*'|\[[^\]]*\]|\b([a-z_]\w*)(?=\s*\()/gi;
    return (declaration?left.replace(pattern,(text,n)=>n?rename(n):text):left)+
      right.replace(pattern,(text,n)=>n?rename(n):text);
  }
  const functions=[],descriptions=[];
  for(const item of items){
    if(item.stock&&!names.has(item.key)){removed.add(item.key);continue;}
    let source=item.source;
    if(item.js){
      for(const {name,start,end} of symbols.get(item.name).sort((a,b)=>b.start-a.start)){
        if(names.has(name.toUpperCase()))source=source.slice(0,start)+rename(name)+source.slice(end);
      }
    }else source=expression(source,true);
    functions.push(source);descriptions.push(item.description);
  }
  const formulas=book.formulas.map(f=>({...f,source:expression(f.source,false)}));
  const next={name:book.name,functions,formulas};
  if(descriptions.some(Boolean))next.descriptions=descriptions;
  return {book:next,identity,earlier,reused:removed.size,renamed:[...names.values()]};
}

function validate(sources){
  const external=readFunctions(sources);
  GatewayExpressions.compile({external}); // collisions and cycles
  return external;
}

let loading;
async function runtime(){
  if(!loading)loading=TableVM.start();
  return loading;
}

function programFor(external){
  const byName=new Map([...standards().checked,...external].map(fn=>[fn.name,fn])),programs=new Map();
  return name=>{
    if(programs.has(name))return programs.get(name);
    const included=new Set();
    function add(key){
      const fn=byName.get(key);
      if(!fn)fail('Unknown JavaScript function '+key+'.');
      if(included.has(fn))return;
      included.add(fn);
      fn.calls.forEach(add);
    }
    add(name);
    // Declarations can call any other checked declaration by name. Bind
    // their row context here. A call made by JS already has concrete values.
    const source=[...included].map(fn=>fn.source).join('\n;\n');
    const bindings=[];
    for(const fn of included){
      if(fn.name===name)continue;
      const bind=fn.name+'.bind(this)';
      const rhs=fn.mode==='lazy'?'(f=>(...xs)=>f(...xs.map(x=>()=>x)))('+bind+')':bind;
      bindings.push(fn.name+'='+rhs+';');
    }
    const code='"use strict";\n(function(){\n'+source+'\n;\n'+bindings.join('\n')+'\nreturn '+name+';\n})';
    programs.set(name,code);
    return code;
  };
}

// Reuse compiled factories within one batch. Each call creates fresh local
// bindings and a fresh frame. Neither is shared with the next row.
function executor(module,deadline){
  const rt=module.newRuntime(),factories=new Map();
  rt.setMemoryLimit(8*1024*1024);
  rt.setMaxStackSize(256*1024);
  let ticks=120,stop=deadline;
  rt.setInterruptHandler(()=>--ticks<=0||performance.now()>stop);
  // Eval is required for compilation inside QuickJS. The validated source
  // has no access to it, the worker, clocks or the browser.
  const vm=rt.newContext({intrinsics:{BaseObjects:true,Eval:true,BigInt:true}});
  function invoke(code,args,frame){
    const owned=[];
    function keep(handle){owned.push(handle);return handle}
    function input(value){
      if(value===null)return vm.null;
      if(typeof value==='boolean')return value?vm.true:vm.false;
      if(typeof value==='string')return keep(vm.newString(value));
      if(typeof value==='bigint')return keep(vm.newBigInt(value));
      if(typeof value==='function'){
        let memo;
        return keep(vm.newFunction('read',()=>{
          if(!memo)memo=input(value());
          return memo.dup();
        }));
      }
      fail('Expected a scalar argument.');
    }
    const large=args.reduce((size,v)=>typeof v==='string'?Math.max(size,v.length):size,0);
    const extra=Math.min(24*1024*1024,large*3);
    ticks=120+Math.floor(large/32);
    stop=Math.min(performance.now()+100+Math.min(22000,large/300),deadline);
    try{
      if(extra)rt.setMemoryLimit(8*1024*1024+extra);
      if(!factories.has(code))factories.set(code,vm.unwrapResult(vm.evalCode(code,'table-function.js',{type:'global',strict:true})));
      const scope=keep(vm.newObject());
      vm.setProp(scope,'position',input(frame.position));
      vm.setProp(scope,'previous',input(frame.previous));
      const fn=keep(vm.unwrapResult(vm.callFunction(factories.get(code),scope,[])));
      const result=keep(vm.unwrapResult(vm.callFunction(fn,scope,args.map(input))));
      if(vm.eq(result,vm.null))return null;
      switch(vm.typeof(result)){
      case 'boolean':return vm.eq(result,vm.true);
      case 'number':{
        const value=vm.getNumber(result);
        if(!Number.isSafeInteger(value))fail('Return an exact integer. Use BigInt for large values.');
        return BigInt(value);
      }
      case 'bigint':return vm.getBigInt(result);
      case 'string':return vm.getString(result);
      default:fail('Return an integer, text, a Boolean or null.');
      }
    }finally{
      for(const handle of owned)handle.dispose();
      if(extra)rt.setMemoryLimit(8*1024*1024);
    }
  }
  function dispose(){
    for(const handle of factories.values())handle.dispose();
    vm.dispose();rt.dispose();
  }
  return {invoke,dispose};
}

async function evaluate({book,scope,rows,cellErrors=false}){
  if(!Array.isArray(rows)||rows.length>4096)fail('Process up to 4,096 rows at a time.');
  // Never accept a caller's pre-parsed name, dependency list or fingerprint.
  const external=validate((book.external||[]).map(fn=>fn.source));
  const plan=GatewayExpressions.compile({functions:book.functions,formulas:book.formulas,external});
  const module=external.length?await runtime():null;
  const program=programFor(external);
  GatewayExpressions.requestPositions(rows);
  const prefixes=new Set(external.filter(fn=>fn.mode==='prefix').map(fn=>fn.name));
  const deadline=performance.now()+GatewayExpressions.batchMilliseconds(rows),pool=[];
  let calls=0,steps=0,depth=0;
  function call(name,args,frame){
    // Prefix scans may cross several thousand prior transactions to supply
    // just one displayed row. Both budgets share the same wall-clock cap.
    if((prefixes.has(name)?++steps>65536:++calls>8192)||performance.now()>deadline)
      fail('JavaScript batch limit exceeded.');
    if(depth>=8)fail('Too many nested lazy calls.');
    // A lazy argument can evaluate a second JavaScript function. Avoid
    // re-entering a running VM and keep both calls under the same deadline.
    const index=depth++;
    try{
      const runner=pool[index]??=executor(module,deadline);
      return runner.invoke(program(name),args,frame);
    }catch(e){
      const message=e.message||'Function failed.';
      fail(name+' · '+(/interrupted/i.test(message)?'JavaScript time limit exceeded.':message));
    }finally{depth--;}
  }
  try{
    return rows.map(({data,refs,position,ordered,history,blockHash,previousHash,saved,only})=>plan.evaluate(scope,data,{
      position,ordered,history,blockHash,previousHash,saved,only,cellErrors,resolve:path=>refs&&Object.hasOwn(refs,path)?refs[path]:undefined,call
    }));
  }finally{for(const runner of pool)runner?.dispose();}
}
self.onmessage=async({data:request})=>{
  const {id}=request;
  try{
    let result;
    if(request.action?.startsWith('scan:')||request.action==='childPreview'){
      if(!self.GatewayTableScan)importScripts('/shell/table-derived.js','/shell/table-state.js','/shell/table-scan.js');
      if(request.action==='scan:start'&&request.mode==='match'&&!self.GatewayTableMatch)importScripts('/shell/table-match.js');
      if(request.action==='childPreview'){
        result=await self.GatewayTableScan.childPreview(request,validate(request.recipe?.functions??[]),evaluate);
      }else{
        if(request.action==='scan:start'&&request.book?.child)
          request.book.external=validate(request.book.child.functions??[]);
        result=await self.GatewayTableScan.request(request,evaluate);
      }
    }else if(request.action==='unbundle')result=unbundle(request);
    else if(request.action==='validate')result=validate(request.sources);
    else if(request.action==='evaluate')result=await evaluate(request);
    else fail('Unknown Table worker action.');
    self.postMessage({id,result});
  }catch(error){
    self.postMessage({id,error:String(error?.message||error).slice(0,400),childCapacity:error?.childCapacity});
  }
};
