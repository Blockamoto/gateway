'use strict';
// scripts/test-table-dense-restart.py prepares this offline, disposable profile.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const origin=new URL(process.argv[2]);
assert(origin.protocol==='http:'&&origin.hostname==='127.0.0.1'&&origin.port);
assert.equal(process.argv[3],'--temporary-profile');
const replay=process.argv[4]==='replay';
assert(replay||process.argv[4]==='save');
const source=JSON.parse(process.argv[5]);
const width=replay?390:1360;
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER||undefined,headless:true});
  const context=await browser.newContext({viewport:{width,height:840},baseURL:origin.origin,serviceWorkers:'block',hasTouch:replay});
  const page=await context.newPage(),errors=[],requests=new Map(),gaps=[];
  page.setDefaultTimeout(35000);
  const ws=page.frameLocator('#indexes-module');
  const one=k=>ws.locator('#tf-'+k);
  const click=async k=>replay?one(k).tap():one(k).click();
  page.on('pageerror',error=>errors.push(error.message));
  page.on('response',r=>{
    const u=new URL(r.url());
    if(u.pathname!=='/api/v1/table/segments')return;
    const k=u.searchParams.get('scope');
    if(k)requests.set(k,1+(requests.get(k)||0));
    if(r.status()===413)gaps.push(k);
  });
  await context.route('**/*',r=>{
    const req=r.request(),url=new URL(req.url());
    if(url.origin!==origin.origin)return r.abort();
    if(req.method()==='POST'&&url.pathname!==(replay?'/api/v1/table/segments':'/api/v1/table/calculations'))return r.abort();
    return r.continue();
  });
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    if(!replay){
      await click('recipe');await click('add-bitcoin');
      await one('recipe-editor').waitFor({state:'hidden'});
    }
    await click('index');await click('segment-tab');
    await one('segment-picker').selectOption(source.id);
    if(replay){
      await click('segment-start');
      await ws.locator('#tf-segment-page[data-state=ready]').waitFor();
    }
    await click('segment-calculate');
    if(replay){
      await one('runs').locator('option:not([value=""])').first().waitFor({state:'attached'});
      await one('runs').selectOption({index:1});
      assert.equal(await one('calc-run').textContent(),'Replay');
    }else await one('calc-recipe').selectOption('fields');
    const before=Date.now();
    await click('calc-run');
    await one('calc-run').waitFor({state:'visible',timeout:210000});
    const elapsed=((Date.now()-before)/1000).toFixed(1);
    assert.equal(await one('calc-message').innerText(),'');
    const counts=await one('calc-table').evaluate(el=>Object.fromEntries([...el.options].map(o=>[o.value,Number(o.innerText.split(' · ').at(-1).replaceAll(',',''))])));
    assert.equal(counts.blocks,1);
    assert.equal(counts.transactions,3113);
    for(const name of ['inputs','outputs','witnesses','script'])assert(counts[name]>0);
    assert(counts.script>100000);
    assert.deepEqual(gaps,['scan']);
    assert(requests.get('operations')>0&&requests.get('operations')<=Math.ceil(counts.script/8192)+1,'Unbounded dense read count');
    assert(await one('index-dialog').evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Dialog overflow');
    if(replay)await one('run-status').filter({hasText:'Replayed and matched'}).waitFor();
    else{
      await click('run-save');
      await one('run-status').filter({hasText:'Saved ·'}).waitFor({timeout:90000});
    }
    assert.deepEqual(errors,[]);
    console.log('PASS',width,replay?'replay':'save',elapsed+'s',counts,'requests',Object.fromEntries(requests));
  }catch(e){
    for(const key of ['segment-status','calc-message','calc-requirements','run-status'])
      console.log(key,await one(key).textContent({timeout:300}).catch(()=>null));
    console.log('page errors',errors,'scope reads',Object.fromEntries(requests));
    console.log('choices',await one('runs').innerText(),await one('calc-source').innerText());
    const resp=await context.request.get('/api/v1/table/calculations');
    if(resp.ok())console.log('catalogue',(await resp.json()).runs.map(r=>[r.state,r.message,r.source_id===source.id]));
    throw e;
  }finally{await context.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
