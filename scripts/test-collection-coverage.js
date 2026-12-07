'use strict';
// Exercise the real Collections controls against a closed set of read-only fixtures.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
let chromium;
try{({chromium}=require('playwright'))}catch{({chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')))}

const range=(start_height,end_height)=>({start_height,end_height});
const recipes=[
  {id:'empty',coverage:[]},
  {id:'continuous',coverage:[range(0,40)]},
  {id:'gaps',coverage:[range(0,1),range(4,8),range(10,10)]},
  {id:'failed',coverage:[],coverage_error:'private-file-name.db: read failed'},
  {id:'partial',coverage:[range(0,40)],coverage_truncated:true}
].map((e,i)=>({...e,title:e.id,kind:'alchemy',revision:String(i+1).repeat(64)}));

async function check(browser,width){
  const page=await browser.newPage({viewport:{width,height:850}});
  page.setDefaultTimeout(5000);
  const errors=[],reads=[];
  page.on('pageerror',e=>errors.push(e.message));
  try{
    await page.route('**/*',route=>{
      const request=route.request(),u=new URL(request.url()),q=u.searchParams;
      if(request.method()!=='GET'||u.origin!=='http://collections.test'){errors.push(request.method()+' '+u.href);return route.abort()}
      if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:'<!doctype html><body></body>'});
      const endpoint=u.pathname.replace(/^\/api\/v1\/index\//,'');
      const index=q.get('index')||q.get('recipe'),height=Number(q.get('height'));
      reads.push([endpoint,index,q.get('height')]);
      if(endpoint==='recipe-tracks')return route.fulfill({json:{recipes}});
      if(endpoint==='balances')return route.fulfill({json:{index,revision:q.get('revision'),height,
        collection:'totals',mode:'memory',state:'ready',checked_through:height,origin:0,
        block_hash:'checked',changes:0,count:0,keys:['holder'],rows:[]}});
      if(endpoint==='sat-position')return route.fulfill({json:{state:'not_live'}});
      return route.abort();
    });
    await page.goto('http://collections.test/');
    await page.evaluate(()=>{
      window.GatewayCollections={describe:()=>[{id:'totals',label:'Totals',level:'output',source:'decoded_output',steps:[]}],childrenOf:()=>[]};
    });
    const shell=file=>path.join(__dirname,'..','ui','shell',file);
    await page.addStyleTag({path:shell('collection-browser.css')});
    for(const file of ['collection-balances.js','collection-browser.js'])await page.addScriptTag({path:shell(file)});
    await page.evaluate(()=>{
      GatewayCollectionBalances.choices=()=>[{id:'totals',label:'Totals',mode:'memory',key:'holder'}];
      GatewayCollectionBrowser.open();
    });
    const tab=name=>page.locator('.cb-tabs').getByRole('button',{name,exact:true});
    const recipe=page.getByLabel('Recipe',{exact:true}),coverage=page.locator('.cb-coverage');
    const asOf=page.getByLabel('As of block'),sat=page.getByLabel('Sat or position');
    async function expectCoverage(message){
      await coverage.waitFor({state:'visible'});
      assert((await coverage.innerText()).includes(message),await coverage.innerText());
      assert(await coverage.evaluate(n=>n.scrollWidth<=n.clientWidth+1&&n.getBoundingClientRect().right<=innerWidth));
    }
    await recipe.waitFor();
    await expectCoverage('No saved blocks');
    await recipe.press('ArrowDown');
    await expectCoverage('0–40');
    assert(await recipe.evaluate(n=>n===document.activeElement));
    await recipe.press('ArrowDown');
    const summary=coverage.locator('summary');
    await summary.press('Enter');
    await expectCoverage('0–1, 4–8, 10');
    await summary.press('Space');
    assert.equal(await coverage.evaluate(n=>n.open),false);
    await expectCoverage('First gap at 2');
    await tab('Spend links').press('Enter');
    await expectCoverage('First gap at 2');
    const funding=page.getByLabel('Funding recipe');
    await funding.selectOption('continuous');
    await summary.press('Enter');
    await expectCoverage('Funding recipe · continuous');
    await expectCoverage('0–40');
    await funding.selectOption('');
    assert.doesNotMatch(await coverage.textContent(),/Funding recipe/);
    await recipe.selectOption({label:'failed'});
    await expectCoverage('Coverage unavailable');
    assert.doesNotMatch(await page.locator('dialog').innerHTML(),/private-file-name/);
    await recipe.selectOption({label:'partial'});
    await expectCoverage('Partial listing');
    await tab('Search').press('Enter');
    assert(await coverage.isHidden());
    await tab('Changes').press('Enter');
    await expectCoverage('Partial listing');
    const listing=['recipe-tracks',null,null];
    assert.deepEqual(reads,[listing]);

    async function snapshot(mode,height){
      await tab(mode).press('Enter');
      await expectCoverage('Partial listing');
      if(mode==='Sats')await sat.fill('12');
      if(height!==undefined){
        await asOf.fill('');
        await asOf.press('Enter');
        assert.match(await page.locator('.cb-note').innerText(),/As of block/);
        assert.equal(await page.locator('.collection-balances,.cb-results button').count(),0);
        await asOf.fill(String(height));
      }
      await asOf.press('Enter');
      await page.locator('.cb-results').getByText(mode==='Balances'?/No holders/:/No live position/).waitFor();
    }
    await snapshot('Balances',0);
    await snapshot('Sats',17);
    const explicit=[listing,['balances','partial','0'],['sat-position','partial','17']];
    assert.deepEqual(reads,explicit);
    await tab('Balances').click();
    await recipe.selectOption({label:'continuous'});
    await asOf.fill('');
    await asOf.press('Enter');
    await page.locator('.cb-results').getByText(/No holders/).waitFor();
    explicit.push(['balances','continuous','40']);
    await page.keyboard.press('Escape');
    await page.locator('dialog').waitFor({state:'detached'});
    await page.evaluate(()=>GatewayCollectionBrowser.open({id:'partial',height:7}));
    await snapshot('Balances');
    await snapshot('Sats');
    assert.deepEqual(reads,[...explicit,listing,['balances','partial','7'],['sat-position','partial','7']]);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'recipe coverage, keyboard switching, explicit heights and playhead, no extra scans');
  }finally{await page.close()}
}
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{for(const width of [1290,390])await check(browser,width)}finally{await browser.close()}
})().catch(error=>{console.error(error);process.exitCode=1});
