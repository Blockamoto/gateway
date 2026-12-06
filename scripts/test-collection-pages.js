'use strict';
// Deterministic paging race, independent of any Gateway instance.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
let chromium;
try{({chromium}=require('playwright'))}catch{({chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')))}
async function check(browser,width){
  const page=await browser.newPage({viewport:{width,height:850}});
  page.setDefaultTimeout(6000);
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const first='a'.repeat(64),second='b'.repeat(64),requests=[];
  let snapshot=first,late;
  try{
    await page.route('**/*',async route=>{
      const u=new URL(route.request().url()),q=u.searchParams;
      if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:'<!doctype html><body></body>'});
      if(u.pathname==='/api/v1/index/recipe-tracks')return route.fulfill({json:{recipes:[{id:'example',kind:'alchemy',revision:'f'.repeat(64),title:'Example',coverage:[{start_height:0,end_height:40}]}]}});
      if(u.pathname!=='/api/v1/index/lookup')return route.abort();
      const offset=Number(q.get('offset')),token=q.get('snapshot');
      requests.push([offset,token]);
      if(token&&token!==snapshot)return route.fulfill({status:409,json:{error:'The selection changed.'}});
      if(q.get('value')==='slow')await new Promise(resolve=>late=resolve);
      const total=snapshot===first?41:42;
      const matches=Array.from({length:Math.min(40,total-offset)},(_,i)=>({height:i+offset,value:'row '+(i+offset)}));
      return route.fulfill({json:{snapshot,total,matches,from:0,to:total-1,missing:0,covered:total,field_present:true}});
    });
    await page.goto('http://localhost/');
    await page.evaluate(()=>{
      window.GatewayCollections={describe:()=>[{id:'values',label:'Values',level:'block',source:'height',steps:[]}],childrenOf:()=>[]};
      window.GatewayBitcoinSheet={blocator:r=>String(r.height)};
    });
    for(const ext of ['css','js']){
      const options={path:path.join(__dirname,'..','ui','shell','collection-browser.'+ext)};
      if(ext==='css')await page.addStyleTag(options);else await page.addScriptTag(options);
    }
    await page.evaluate(()=>GatewayCollectionBrowser.open());
    const button=name=>page.getByRole('button',{name,exact:true}).last();
    const rows=page.locator('tbody tr');
    await button('Show').click();await rows.nth(39).waitFor();
    await button('Next').click();await page.getByText('row 40',{exact:true}).waitFor();
    assert(await button('Previous').evaluate(b=>b===document.activeElement));
    await page.keyboard.press('Enter');await rows.nth(39).waitFor();
    assert(await button('Next').evaluate(b=>b===document.activeElement));
    assert.deepEqual(requests,[[0,null],[40,first],[0,first]]);
    snapshot=second;
    await button('Next').click();await button('Restart from page one').waitFor();
    assert.equal(await rows.count(),0);
    assert(await button('Restart from page one').evaluate(b=>b===document.activeElement));
    await page.keyboard.press('Enter');await rows.nth(39).waitFor();
    assert.deepEqual(requests.at(-1),[0,null]);
    await button('Next').click();await page.getByText('row 41',{exact:true}).waitFor();
    assert.deepEqual(requests.at(-1),[40,second]);
    const field=page.getByLabel('Exact value');
    await field.fill('slow');
    const pending=page.waitForRequest(r=>r.url().includes('value=slow'));
    await button('Show').click();await pending;
    await button('Cancel lookup').click();late?.();
    assert.equal(await field.inputValue(),'slow');assert.equal(await rows.count(),0);
    await page.getByText('Lookup cancelled.',{exact:false}).waitFor();
    const again=page.waitForRequest(r=>r.url().includes('value=slow'));
    await button('Show').click();await again;await field.fill('changed');
    late?.();await button('Show').click();await rows.nth(39).waitFor();
    assert.equal(await field.inputValue(),'changed');
    await button('Close').click();
    await page.route('**/api/v1/index/recipe-tracks',route=>route.fulfill({json:{recipes:[]}}));
    await page.evaluate(()=>{
      document.addEventListener('gateway:show-alchemy',()=>window.opened=true);
      GatewayCollectionBrowser.open();
    });
    await button('Open Alchemy').click();
    assert(await page.evaluate(()=>window.opened&&!document.querySelector('dialog[open]')));
    await page.addScriptTag({path:path.join(__dirname,'..','ui','shell','collection-balances.js')});
    await page.evaluate(()=>{
      const root=document.createElement('main');document.body.append(root);
      GatewayCollectionBalances.choices=()=>[{id:'totals',mode:'memory',label:'Totals',key:'holder'}];
      window.balanceReads=[];
      const api=async url=>{
        const q=new URL(url,location.href).searchParams;
        const cursor=q.get('cursor'),offset=q.has('offset')?Number(q.get('offset')):Number(cursor||0);
        balanceReads.push([cursor,q.get('offset')]);
        if(cursor&&window.expireBalance)throw Error('Snapshot expired');
        return {index:'example',collection:'totals',revision:'r',height:41,state:'ready',checked_through:41,
          keys:['holder'],mode:'memory',origin:0,changes:101,block_hash:'checked',offset,count:101,
          rows:Array.from({length:Math.min(50,101-offset)},(_,i)=>({key:['Holder '+(offset+i)],total:'1',changed:41})),
          page_cursor:offset?'back-'+offset:undefined,next:offset<100?String(offset+50):undefined};
      };
      GatewayCollectionBalances.mount({root,entry:{id:'example',revision:'r'},height:41,api});
    });
    const holder=n=>page.getByText('Holder '+n,{exact:true}).waitFor();
    await holder(0);await button('Next page').click();await holder(50);
    await button('Next page').click();await holder(100);
    assert(await button('Previous page').evaluate(b=>b===document.activeElement));
    await page.keyboard.press('Enter');await holder(50);
    assert(await button('Previous page').evaluate(b=>b===document.activeElement));
    await button('Next page').click();await holder(100);
    await button('First page').click();await holder(0);
    assert.deepEqual(await page.evaluate(()=>balanceReads.slice(-3)),[['back-100','50'],['100',null],['back-100','0']]);
    await page.evaluate(()=>window.expireBalance=true);
    await button('Next page').click();await button('Restart from page one').click();await holder(0);
    assert.deepEqual(await page.evaluate(()=>balanceReads.at(-1)),[null,null]);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'forward, backward, changed snapshot, restart, cancelled request');
  }finally{late?.();await page.close()}
}
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{for(const width of [1290,390])await check(browser,width)}finally{await browser.close()}
})().catch(error=>{console.error(error);process.exitCode=1});
