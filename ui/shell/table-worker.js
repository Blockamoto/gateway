'use strict';
// User source is parsed as data in this worker and runs only in QuickJS/WASM.
// The host exposes no callbacks, system objects, or mutable cross-row state.
importScripts('/shell/table-expressions.js','/shell/table-runtime.js');

const fail=message=>{throw Error(message)};
const conversions=new Set(['BigInt','String','Boolean','Number','parseInt']);
const math=new Set(['abs','min','max','ceil','floor','round','trunc','sign']);
const methods=new Set(['toString','toLowerCase','toUpperCase','slice','substring','includes','indexOf',
  'startsWith','endsWith','padStart','padEnd','trim','repeat','replace','replaceAll','charAt','charCodeAt']);
const forbidden=new Set(['eval','arguments','constructor','__proto__','prototype','globalThis','Date','Math',
  'Function','fetch','XMLHttpRequest','window','self','document','process','require','importScripts','performance',
  'crypto','WebAssembly','Promise','Proxy','Symbol','Object','Reflect','setTimeout','setInterval','postMessage']);
const binary=new Set(['+','-','*','/','%','**','&','|','^','<<','>>','>>>','===','!==','==','!=','>','<','>=','<=']);
const validName=name=>typeof name==='string'&&/^[A-Za-z_]\w{0,63}$/.test(name)&&!forbidden.has(name)&&!conversions.has(name);

function declaration(source){
  if(typeof source!=='string'||source.length>16384)fail('JavaScript functions must fit in 16,384 characters.');
  const program=TableVM.parse('"use strict";\n'+source,{ecmaVersion:2022});
  const nodes=program.body.slice(1).filter(n=>n.type!=='EmptyStatement'),fn=nodes[0];
  if(nodes.length!==1||fn.type!=='FunctionDeclaration'||fn.async||fn.generator||!validName(fn.id.name))
    fail('Write one named JavaScript function, for example function DOUBLE(x) { return x * 2n; }');
  const params=fn.params.map(p=>p.type==='Identifier'?p.name:null);
  if(params.length>32||!params.every(validName))fail('Use simple names for up to 32 parameters.');
  return {name:fn.id.name,params,source,body:fn.body};
}

// Validate the entire syntax tree, including dead branches. An identifier can
// only read a parameter or local. Calls bind directly to verified declarations.
function inspect(fn,library){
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
        if(d.id.type!=='Identifier'||!validName(d.id.name)||library.has(d.id.name))error('Choose a different local variable name.');
        visit(d.init);locals.add(d.id.name);
      }
      break;
    case 'Identifier':local(n);break;
    case 'Literal':
      if(n.regex||(typeof n.value==='number'&&!Number.isSafeInteger(n.value)))error('Use exact integers, strings, booleans or null. Write large integers with an n suffix.');
      break;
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
      if(n.computed||n.optional||n.property.name!=='length')error('Only direct length access is allowed.');
      visit(n.object);break;
    case 'CallExpression':{
      const callee=n.callee;
      if(n.optional||n.arguments.length>32)error('Use direct calls with up to 32 arguments.');
      if(callee.type==='Identifier'){
        const name=callee.name;
        if(locals.has(name))error('Dynamic calls are unavailable.');
        if(!conversions.has(name)){
          const helper=library.get(name);
          if(!helper)error('Unknown JavaScript function '+name+'. Helper names are case sensitive.');
          if(helper.params.length!==n.arguments.length)error(name+' expects '+helper.params.length+' arguments.');
          calls.add(name);
        }
      }else if(callee.type==='MemberExpression'&&!callee.computed&&!callee.optional){
        const method=callee.property.name;
        if(callee.object.type==='Identifier'&&callee.object.name==='Math'){
          if(!math.has(method))error('Math.'+method+' is unavailable.');
        }else{
          if(!methods.has(method))error('Unavailable method '+method+'.');
          visit(callee.object);
        }
      }else error('Dynamic calls are unavailable.');
      n.arguments.forEach(visit);break;
    }
    default:error(n.type+' is unavailable in Table functions.');
    }
  }
  walk(fn.body);
  if(!returns)error('A function must return a value.');
  return {name:fn.name,params:fn.params,source:fn.source,calls:[...calls]};
}

function validate(sources){
  if(!Array.isArray(sources)||sources.length>128||sources.reduce((n,s)=>n+(s?.length||0),0)>262144)
    fail('Use up to 128 JavaScript functions and 256 KiB of source.');
  const declarations=sources.map(declaration);
  const library=new Map(declarations.map(fn=>[fn.name,fn]));
  const external=declarations.map(fn=>inspect(fn,library));
  GatewayExpressions.compile({external}); // collisions and cycles
  return external;
}

let loading;
async function runtime(){
  if(!loading)loading=TableVM.start();
  return loading;
}

function programFor(external){
  const byName=new Map(external.map(fn=>[fn.name,fn])),programs=new Map();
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
    const code='"use strict";\n'+[...included].map(fn=>fn.source).join('\n;\n')+'\n;\n'+name;
    programs.set(name,code);
    return code;
  };
}

function invoke(module,code,args,deadline){
  const rt=module.newRuntime();
  try{
    rt.setMemoryLimit(8*1024*1024);
    rt.setMaxStackSize(256*1024);
    let ticks=120;
    const stop=Math.min(performance.now()+100,deadline);
    rt.setInterruptHandler(()=>--ticks<=0||performance.now()>stop);
    // QuickJS needs its Eval intrinsic to compile source. No user syntax
    // may reference eval or constructors. Date and async jobs are omitted.
    const vm=rt.newContext({intrinsics:{BaseObjects:true,Eval:true,BigInt:true}});
    const owned=[];
    function keep(handle){owned.push(handle);return handle}
    function input(value){
      if(value===null)return vm.null;
      if(typeof value==='boolean')return value?vm.true:vm.false;
      if(typeof value==='string')return keep(vm.newString(value));
      if(typeof value==='bigint')return keep(vm.newBigInt(value));
      fail('Expected a scalar argument.');
    }
    try{
      const fn=keep(vm.unwrapResult(vm.evalCode(code,'table-function.js',{type:'global',strict:true})));
      const result=keep(vm.unwrapResult(vm.callFunction(fn,vm.undefined,args.map(input))));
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
      vm.dispose();
    }
  }finally{rt.dispose()}
}

async function evaluate({book,scope,rows,cellErrors=false}){
  if(!Array.isArray(rows)||rows.length>4096)fail('Process up to 4,096 rows at a time.');
  // Never accept a caller's pre-parsed name, dependency list or fingerprint.
  const external=validate((book.external||[]).map(fn=>fn.source));
  const plan=GatewayExpressions.compile({functions:book.functions,formulas:book.formulas,external});
  const module=external.length?await runtime():null;
  const program=programFor(external);
  const deadline=performance.now()+4000;
  let calls=0;
  function call(name,args){
    if(++calls>8192||performance.now()>deadline)fail('JavaScript batch limit exceeded.');
    try{return invoke(module,program(name),args,deadline)}
    catch(e){
      const message=e.message||'Function failed.';
      fail(name+' · '+(/interrupted/i.test(message)?'JavaScript time limit exceeded.':message));
    }
  }
  return rows.map(({data,refs,position,sumBefore})=>plan.evaluate(scope,data,{
    position,sumBefore,cellErrors,resolve:path=>refs&&Object.hasOwn(refs,path)?refs[path]:undefined,call
  }));
}
self.onmessage=async({data:request})=>{
  const {id}=request;
  try{
    let result;
    if(request.action?.startsWith('scan:')){
      if(!self.GatewayTableScan)importScripts('/shell/table-derived.js','/shell/table-state.js','/shell/table-scan.js');
      if(request.action==='scan:start'&&request.mode==='match'&&!self.GatewayTableMatch)importScripts('/shell/table-match.js');
      result=await self.GatewayTableScan.request(request,evaluate);
    }else if(request.action==='validate')result=validate(request.sources);
    else if(request.action==='evaluate')result=await evaluate(request);
    else fail('Unknown Table worker action.');
    self.postMessage({id,result});
  }catch(error){
    self.postMessage({id,error:String(error?.message||error).slice(0,400)});
  }
};
