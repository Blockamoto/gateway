'use strict';
// python -B scripts/test-table-track-restart.py --client <preview binary> --live
// Run against a disposable 0–170 offline sample, with the fixture process PID
// in GATEWAY_TRACK_TEST_PID. Phases: gap (170 removed), extend (only 170 is
// available), recheck (all original bodies removed). A fresh page on each
// restart recreates the same isolated workbook and replays saved receipts.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const origin=new URL(process.argv[2]),stage=process.argv[3],pid=Number(process.env.GATEWAY_TRACK_TEST_PID);
const width=Number(process.argv[4]||1360);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port&&pid>0);
assert(['gap','extend','recheck'].includes(stage));
const read=async path=>{
  const res=await fetch(new URL('/api/v1/'+path,origin));
  assert(res.ok,path+' · '+res.status);return res.json();
};
async function main(){
  assert.equal((await read('runtime/ping')).pid,pid);
  const before=await read('table/live');
  assert.equal(before.sources.length,stage==='gap'?0:1);
  assert.equal(before.runs.length,stage==='gap'?0:stage==='extend'?3:4);
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['chrome','msedge'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{
    const context=await browser.newContext({baseURL:origin.origin,serviceWorkers:'block',
      viewport:{width,height:860},isMobile:width<640,hasTouch:width<640,reducedMotion:'reduce'});
    const writes=[],errors=[];
    await context.route('**/*',route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.origin!==origin.origin)return route.abort();
      if(!['GET','HEAD'].includes(req.method())&&!['/api/v1/flow','/api/v1/navigate'].includes(url.pathname)){
        const path=url.pathname;
        if(!['/api/v1/table/live','/api/v1/table/live/calculations'].includes(path)){
          errors.push('Unexpected write '+path);return route.abort();
        }
        writes.push(path.endsWith('calculations')?'save':req.postDataJSON().action);
      }
      return route.continue();
    });
    const page=await context.newPage();
    page.on('pageerror',e=>errors.push(e.message));
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    const sheet=page.frameLocator('#indexes-module').locator('.sheet-grid').first();
    await sheet.waitFor({state:'attached'});
    assert.deepEqual(writes,[],'Mount must not publish or resume anything');
    const result=await sheet.evaluate(async (_,stage)=>{
      const {columns}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
      const config={external:[],functions:[],formulas:[
        {scope:'outputs',source:'Running sats = SUM_BEFORE(value_sats) + value_sats'},
        {scope:'blocks',source:'Unrelated = 1 / 0'}]};
      const compiled=GatewayExpressions.compile({...config,columns});
      const data={format:'gateway.table/1',runtime:'quickjs-wasm-0.32.0/table-js-1',expressions:'table-expression-v1',
        fingerprint:compiled.fingerprint};
      const a='outputs.value_sats',b='custom:outputs:running sats';
      const jobs=GatewayTableTrackJobs.create({doc:document,workbook:()=>({columns,config,data,fields:compiled.fields})});
      jobs.sync([{id:a,scope:'outputs',key:'value_sats',name:'Value (sats)'},{...compiled.fields[0],id:b}]);
      await jobs.refresh();
      const initial=jobs.status();
      for(const key of [a,b]){jobs.arm(key,true);jobs.live(key,true);}
      const tip=async n=>{
        const res=await fetch('/api/v1/table/blocks?from='+n+'&to='+n+'&limit=1');
        await jobs.tip(n,(await res.json()).rows[0].block_hash);
      };
      const to=stage==='gap'?3:170;
      await tip(to);await jobs.start({from:0,to});
      if(stage==='gap'){await tip(7);await tip(170);}
      const report={initial,status:jobs.status(),raw:jobs.state(a),formula:jobs.state(b)};
      jobs.destroy();return report;
    },stage);
    const last=stage==='gap'?169:170;
    assert.equal(result.initial.armed,0);
    assert.equal(result.status.state,stage==='gap'?'blocked':'following',JSON.stringify({result,writes,errors}));
    assert.equal(result.status.following,stage!=='gap');
    for(const field of [result.raw,result.formula]){
      assert.deepEqual(field.coverage,[{from:0,to:last}],JSON.stringify({field,writes,errors}));
      assert.deepEqual(field.gaps,stage==='gap'?[{from:170,to:170}]:[]);
    }
    assert.deepEqual(errors,[]);
    const after=await read('table/live');
    assert.equal(after.sources.length,1);assert.equal(after.sources[0].state,'ready');
    assert.equal(after.sources[0].to,last);
    assert.equal(after.runs.length,stage==='gap'?3:4);
    for(const old of before.runs){
      const row=after.runs.find(r=>r.id===old.id);
      assert.equal(row.revision,old.revision);assert.equal(row.source_revision,old.source_revision);
    }
    for(const row of after.runs){
      assert.equal(row.current_source_revision,after.sources[0].revision);
      assert.equal(row.definition.recipe.recipe.formulas.length,1);
      assert.equal(row.state,'ready');
    }
    assert.equal(writes.filter(w=>w==='save').length,stage==='gap'?3:stage==='extend'?1:0);
    assert.equal(writes.filter(w=>w==='append').length,stage==='gap'?3:stage==='extend'?1:0);
    assert.equal((await read('table/segments')).runs.length,0);
    assert.equal((await read('table/calculations')).runs.length,0);
    console.log('PASS',width,stage,'Live field proof through',last,'·',writes.join(', '));
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
