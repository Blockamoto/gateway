'use strict';
// Run a real classic worker and its vendored WASM runtime with Gateway's CSP.
// The local server exposes only the three dedicated Table worker assets.
const assert=require('node:assert/strict');
const http=require('node:http'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const server=http.createServer((req,res)=>{
    if(req.url==='/'){res.setHeader('Content-Type','text/html');res.end('<!doctype html><title>Formula worker test</title>');return}
    if(!/^\/shell\/table-(worker|runtime|expressions)\.js$/.test(req.url)){res.writeHead(404).end();return}
    res.setHeader('Content-Type','application/javascript');
    res.setHeader('Content-Security-Policy',"default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'none'; worker-src 'none'");
    res.end(fs.readFileSync(path.join(__dirname,'../ui',req.url)));
  });
  await new Promise((resolve,reject)=>server.once('error',reject).listen(0,'127.0.0.1',resolve));
  let browser;
  try{
    browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
    const page=await browser.newPage();
    page.on('pageerror',e=>console.error(e.message));
    await page.goto('http://127.0.0.1:'+server.address().port+'/');
    await page.evaluate(()=>{window.worker=new Worker('/shell/table-worker.js')});
    let id=0;
    async function send(message){
      const reply=await page.evaluate(data=>new Promise((resolve,reject)=>{
        const timer=setTimeout(()=>reject(Error('Worker timed out')),10000);
        worker.onerror=e=>{clearTimeout(timer);reject(Error(e.message))};
        worker.onmessage=e=>{clearTimeout(timer);resolve(e.data)};
        worker.postMessage(data);
      }),{id:++id,...message});
      assert.equal(reply.id,id);
      return reply;
    }
    const validate=sources=>send({action:'validate',sources});
    const evaluate=(external,formula,rows=[{data:{height:5}}])=>send({action:'evaluate',scope:'blocks',rows,
      book:{functions:['SCALE(n)=FORMAT_DECIMAL(n,8)'],external,formulas:[{scope:'blocks',source:'Test = '+formula}]}});
    const twice='function Times2(x) { return x * 2n; }';
    const helper='function Combine(a, b) { const x = Times2(a); return x + b; }';
    const checked=await validate([helper,twice]);
    assert.ifError(checked.error);
    assert.deepEqual(checked.result,[
      {name:'Combine',source:helper,params:['a','b'],calls:['Times2']},
      {name:'Times2',source:twice,params:['x'],calls:[]}
    ]);
    const rows=[{data:{height:0},refs:{'parent_block.height':2}},{data:{height:7},refs:{'parent_block.height':4}}];
    const result=await evaluate(checked.result,'COMBINE(height,parent_block.height)',rows);
    assert.ifError(result.error);
    assert.deepEqual(result.result,[{Test:2n},{Test:18n}]);
    assert.deepEqual((await evaluate(checked.result,'SCALE(TIMES2(21000000000000000000000000))')).result,
      [{Test:'420000000000000000.00000000'}]);
    for(const [body,expected] of [
      ['return n===5n;',true],['return n===2n;',false],['return null;',null],
      ['return String(n).padStart(3,"0");','005'],['return Number(n);',5n],
      ['let total=0n; for(let i=0n;i<n;i++){total+=i;} return total;',10n]
    ]){
      const external=[{source:'function Fn(n){'+body+'}'}];
      const response=await evaluate(external,'FN(height)');
      assert.ifError(response.error);assert.deepEqual(response.result,[{Test:expected}]);
    }
    require('../ui/shell/table-expressions.js');
    const cases=require('./table-function-cases.js');
    const copies=GatewayExpressions.builtins.map(name=>{
      const item=GatewayExpressions.inspectBuiltin(name);
      return item.source.replace('function '+name+'(','function MY_'+name+'(');
    });
    const copyBook=await validate(copies);
    assert.ifError(copyBook.error);
    const formulas=Object.entries(cases).map(([name,[source]])=>({scope:'outputs',source:'Check '+name+' = MY_'+source}));
    const row={position:7,ordered:{length:[1,2,3,4,5,6,79]},data:{length:8}};
    const copied=await send({action:'evaluate',scope:'outputs',rows:[row],book:{external:copyBook.result,formulas}});
    assert.ifError(copied.error);
    for(const [name,[,expected]] of Object.entries(cases))assert.equal(copied.result[0]['Check '+name],expected,name);
    const extra=[
      'function SQUARES(n) { "use prefix"; if (this.position === 0n) return 0n; return this.previous + n * n; }',
      'function Selected(n) { return IF(n > 1n, FORMAT_DECIMAL(POSITION(), 1n), "x"); }',
      'function Neg(x) { return !x; }',
      'function Inner(x) { return MY_POSITION() + x; }'
    ];
    const withExtra=await validate([...copies,...extra]);
    assert.ifError(withExtra.error);
    const ordered={length:[1,2,3,4]};
    const modified=await send({action:'evaluate',scope:'outputs',rows:[4,2,0,1].map(position=>({position,ordered,data:{length:5}})),
      book:{external:withExtra.result,formulas:['Squares sum = SQUARES(length)','Actual total = MY_SUM_BEFORE(length)',
        'Picked = MY_IF(Neg(false),Selected(length), 1/0)','Nested = Inner(3)'].map(source=>({scope:'outputs',source}))}});
    assert.ifError(modified.error);
    assert.deepEqual(modified.result.map(r=>Object.values(r)),[
      [30n,10n,'0.4',7n],[5n,3n,'0.2',5n],[0n,0n,'0.0',3n],[1n,1n,'0.1',4n]
    ]);
    assert.match((await evaluate(copyBook.result,'MY_IF(true, 1/0, 1)')).error,/zero/);
    assert.deepEqual((await evaluate(copyBook.result,'MY_BYTE_LEN("001122")')).result,[{Test:3n}]);
    for(const invalid of [
      'function Bad(){return this;}','function Bad(){return this.fetch;}','function Bad(){this.previous=1;return 1;}',
      'function Bad(n){ "use prefix"; return this["previous"]; }','function Bad(){ "use prefix"; return 1; }',
      'function Bad(x){ "use lazy"; return x(1); }','function Bad(x){return SUM_BEFORE(x);}',
      'function Bad(a=fetch(1)){return a;}','function Bad(){throw Error(String(1));return 1;}',
      'function Bad(){return Date.now();}','function Bad(){return Math.random();}',
      'function Bad(){return fetch("https://example.invalid");}','function Bad(){return self;}',
      'function Bad(){return eval("1");}','function Bad(){return globalThis;}',
      'function Bad(x){return x["slice"](0);}','function Bad(f){return f(1);}',
      'function Bad(x){return x.constructor("return 0")();}',
      'function Bad(x){return x();}','function Bad(){return Missing(1);}',
      'function Bad(x){return Bad(x);}','function Bad(){return 1;} Bad();',
      'function Bad(){return 9007199254740992;}','function Bad(){return import("x");}',
      'function Bad(){return 1;} function Other(){return 2;}','(x)=>x','function Bad(a){return a = ;}'
    ])assert.ok((await validate([invalid])).error,invalid);
    assert.match((await validate([helper])).error,/Unknown JavaScript/);
    assert.match((await validate([helper,twice.replace('Times2','times2')])).error,/case sensitive/);
    assert.match((await validate([helper,'function Times2(a){return Combine(a,a);}'])).error,/Circular/);
    assert.match((await validate([twice,twice])).error,/Duplicate/);
    assert.match((await evaluate([{name:'Times2',params:['n'],calls:[],source:'function Times2(n){return fetch(n);}'}],'TIMES2(height)')).error,/fetch/);
    assert.match((await evaluate([{source:'function Run(n){while(true){}return n;}'}],'RUN(height)')).error,/time limit/);
    assert.match((await evaluate([{source:'function Run(n){return "x".repeat(16000000);}'}],'RUN(height)')).error,/memory|allocation|string/i);
    assert.match((await evaluate([{source:'function Run(n){return 1 / 2;}'}],'RUN(height)')).error,/exact integer/);
    assert.match((await evaluate([{source:'function Run(n){return n / 0n;}'}],'RUN(height)')).error,/zero/i);
    assert.deepEqual((await evaluate(checked.result,'TIMES2(height)')).result,[{Test:10n}]);
    console.log('QuickJS worker passed all 30 renamed library functions, custom prefixes, lazy calls, custom helpers, exact values, bounds, rejection and recovery in a browser.');
  }finally{
    if(browser)await browser.close();
    server.close();
  }
}
main().catch(error=>{console.error(error);process.exitCode=1});
