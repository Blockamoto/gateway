'use strict';
// Production shell in a fresh context. Intercept every request locally.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const shell=path.resolve(__dirname,'../ui/shell');
async function main(){
  const browser=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER});
  const page=await browser.newPage({viewport:{width:1350,height:940}});
  const origin='http://home.gateway',hash='a'.repeat(64),errors=[],actions=[];
  page.setDefaultTimeout(5000);
  page.on('pageerror',e=>errors.push(e.message));
  const button=id=>page.locator('#timeline-run-'+id);
  const run={id:'manual',from:0,to:10,through:3,follow:false,state:'waiting',message:'Waiting for peers'};
  await page.route('**/*',route=>{
    const url=new URL(route.request().url()),p=url.pathname;
    assert.equal(url.origin,origin);
    const json=json=>route.fulfill({json});
    if(p==='/indexes')return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(shell,'indexes.html'),'utf8')
      .replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}')});
    if(p.startsWith('/shell/'))return route.fulfill({path:path.join(shell,p.slice(7))});
    if(p.endsWith('/index/status')||p.endsWith('/index/progress'))
      return json({definitions:[],instances:[],live:[],jobs:[],providers:[],timeline:{tip_height:10,tip_hash:hash,tracks:[]},
        raw_run:run,raw_track:{epoch:'1',armed:true,locked:run.state!=='cancelled'},
        run:{prepared:{consumers:[]},run:{id:'setup',state:'complete',consumers:[{index:'headers',height:10}]}}});
    if(p.endsWith('/index/layout'))return json({schema:3,order:{}});
    if(p.endsWith('/table/raw-track/control')){
      const {action,id}=route.request().postDataJSON();
      actions.push([id,action]);
      run.state={pause:'paused',resume:'running',cancel:'cancelled'}[action];run.message='';
      return json(run);
    }
    if(p.endsWith('/table/blocks'))return json({total:1,rows:[{height:0,block_hash:hash,transaction_count:1}],tip_height:10});
    if(p.endsWith('/index/run/control')||p.includes('raw-track/'))errors.push('Wrong endpoint '+p);
    if(p.includes('/table/'))return json({state:'empty',jobs:[],runs:[],items:[],rows:[],sources:[]});
    return json({});
  });
  try{
    await page.goto(origin+'/indexes?embedded=1#table');
    await button('pause').waitFor();
    assert.match(await button('status-icon').innerText(),/Raw blocks through 3.*waiting.*Waiting for peers/i);
    assert(await button('start').isDisabled());
    await button('pause').click();
    await button('resume').waitFor();
    await page.reload();
    await button('resume').click();
    await button('pause').waitFor();
    await button('stop').click();
    await button('stop').waitFor({state:'hidden'});
    assert.deepEqual(actions,[['manual','pause'],['manual','resume'],['manual','cancel']]);
    assert.deepEqual(errors,[]);
    console.log('PASS Raw Blocks waiting, Pause, reopen, Resume and Stop with stale setup state.');
  }catch(e){console.error(errors,actions,await button('status-icon').allTextContents());throw e;}
  finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
