'use strict';
// Writes only long-run data. Use a disposable, onboarded profile with
// selected local headers through 4096 and no bodies at 4000–4096.
// node scripts/test-table-segments-browser.js http://127.0.0.1:PORT --temporary-profile
const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const endpoint='/api/v1/table/segments';

async function check(browser,origin,width){
  const context=await browser.newContext({baseURL:origin,viewport:{width,height:820},serviceWorkers:'block'});
  const page=await context.newPage(),errors=[],posts=[];
  const frame=page.frameLocator('#indexes-module'),dialog=frame.locator('#tf-index-dialog');
  const el=name=>frame.locator('#tf-segment-'+name);
  const waitState=state=>frame.locator('#tf-segment-page[data-state="'+state+'"][data-running="false"]').waitFor();
  page.setDefaultTimeout(14000);
  page.on('pageerror',err=>errors.push(err.message));
  let release=null,pauseNext=false;
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin)return route.abort('blockedbyclient');
    if(req.method()==='POST'&&url.pathname===endpoint){
      const data=req.postDataJSON();posts.push(data);
      if(pauseNext&&data.action==='advance'){
        pauseNext=false;
        await new Promise(resolve=>{release=resolve;});
      }
      return route.continue();
    }
    if(!['GET','HEAD'].includes(req.method()))return route.abort('blockedbyclient');
    return route.continue();
  });
  const fit=async()=>{
    const fits=await dialog.evaluate(d=>{
      const box=d.getBoundingClientRect(),pane=d.querySelector('#tf-segment-page');
      return box.left>=-1&&box.right<=innerWidth+1&&d.scrollWidth<=d.clientWidth+1&&pane.scrollWidth<=pane.clientWidth+1;
    });
    assert(fits,'Long runs overflow at '+width);
  };
  async function open(){
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await frame.locator('#tf-index').click();
    await el('tab').click();
    await el('page').waitFor();
    await frame.locator('#tf-segment-refresh:enabled').waitFor();
  }
  try{
    const list=await (await context.request.get(endpoint)).json();
    const from=width===390?2000:0;
    let to=from+1537;
    while(list.runs.some(r=>r.from===from&&r.to===to))to++;
    await open();
    assert.equal(posts.length,0);
    await el('all').click();
    assert(await el('operations').isChecked());
    await el('header-only').click();
    assert(await el('operations').isDisabled());
    await el('value_sats').check();
    assert(await el('outputs').isChecked()&&await el('transactions').isChecked());
    await el('header-only').click();
    await el('from').fill(String(from));
    await el('to').fill(String(to));
    await fit();
    await el('step').click();
    await waitState('active');
    assert.deepEqual(posts.map(p=>p.action),['create','advance']);
    assert.deepEqual(posts[0].fields,['header']);
    const id=await el('picker').inputValue();
    const status=async()=>await (await context.request.get(endpoint+'?id='+id)).json();
    assert.equal((await status()).through,from+511);
    pauseNext=true;
    await el('start').click();
    await el('pause').waitFor();
    const deadline=Date.now()+8000;
    while(!release&&Date.now()<deadline)await page.waitForTimeout(25);
    assert(release,'No progress request to pause');
    await el('pause').click();
    assert(await el('pause').isDisabled());
    release();release=null;
    await waitState('active');
    await page.waitForTimeout(160);
    assert.equal(posts.length,3);
    assert.equal((await status()).through,from+1023);
    await fit();
    await dialog.locator('.tf-close').click();
    await open();
    await el('picker').selectOption(id);
    await waitState('active');
    assert.equal(posts.length,3,'Reload must never continue automatically');
    await el('start').click();
    await waitState('ready');
    assert.equal(posts.length,5);
    assert.equal((await status()).verified_through,to);
    assert.equal(await el('progress').evaluate(p=>p.value),to-from+1);
    await fit();
    await el('copy').click();
    assert.equal(await el('from').inputValue(),String(from));
    await el('to').fill('00');
    assert(await el('start').isDisabled());
    await el('from').fill('4000');await el('to').fill(width===390?'4001':'4002');
    await el('transactions').check();
    await el('start').click();
    await waitState('blocked');
    assert.match(await el('status').innerText(),/Missing local block 4000/);
    const count=posts.length;
    await page.waitForTimeout(180);
    assert.equal(posts.length,count,'The browser retried a missing body automatically');
    await fit();
    assert.deepEqual(errors,[]);
    console.log('PASS Long runs at '+width+'px, pause, reopen, local-only gap, coverage, '+posts.length+' explicit API steps');
  }catch(error){
    console.error({width,errors,posts:posts.map(p=>p.action),dialog:await dialog.innerText({timeout:1500}).catch(()=>null)});
    throw error;
  }finally{release?.();await context.close();}
}

(async()=>{
  assert(process.argv.includes('--temporary-profile'),'This check writes segmented data and needs --temporary-profile');
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  assert.equal(url.protocol,'http:');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
