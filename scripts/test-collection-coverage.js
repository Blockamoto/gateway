'use strict';
// Exercise the real Collections controls against a closed set of read-only fixtures.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
let chromium;
try{({chromium}=require('playwright'))}catch{({chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')))}

const range=(start_height,end_height)=>({start_height,end_height});
const ledger=(steps,origin=0)=>({
  state:{origin,ledger:true,keyed:true},
  recipe:['blocks','state from '+origin,'ingredient decoded_tx',...steps,'collect totals'].join('\n')
});
const recipes=[
  {id:'empty',coverage:[]},
  {id:'continuous',coverage:[range(0,40)]},
  {id:'gaps',coverage:[range(0,1),range(4,8),range(10,10)]},
  {id:'failed',coverage:[],coverage_error:'private-file-name.db: read failed'},
  {id:'partial',coverage:[range(0,40)],coverage_truncated:true,...ledger(['ledger sat_ranges last first first'])},
  {id:'ordinary',coverage:[],...ledger(['ledger sat_ranges'])},
  {id:'filtered',coverage:[],...ledger(['ledger sat_ranges','filter event eq create'])},
  {id:'projected',coverage:[],...ledger(['ledger sat_ranges','field ranges'])},
  {id:'history',coverage:[],...ledger(['ledger historical_sat_ranges'])},
  {id:'late',coverage:[],...ledger(['ledger sat_ranges'],1)},
  {id:'coins',coverage:[range(0,40)],...ledger(['ledger utxo'])},
  {id:'amounts',coverage:[range(0,40)],...ledger(['ledger utxo','field value_sats'])}
].map((e,i)=>({recipe:'blocks\ningredient decoded_output\ncollect totals',...e,title:e.id,kind:'alchemy',revision:String(i+1).repeat(64)}));

async function check(browser,width){
  const page=await browser.newPage({viewport:{width,height:850}});
  page.setDefaultTimeout(5000);
  const errors=[],reads=[],pages=[];
  let fault='';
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
      if(endpoint==='browser'){
        const cursor=q.get('cursor'),revision=q.get('revision'),name=q.get('snapshot');
        pages.push({index,height,cursor,revision,name});
        if(fault==='expired'&&cursor)return route.fulfill({status:400,json:{error:'Snapshot continuation changed or expired'}});
        const coin={outpoint:'a'.repeat(64)+':0',state:'unspent',value_sats:123,height:2,script_pubkey:'00'};
        const projected=index==='amounts';
        return route.fulfill({json:{index,height,revision:fault==='revision'?'bad':revision,
          state:fault==='missing'?'not_run':'covered',block_hash:(fault==='fork'?'d':'b').repeat(64),unit:'a'.repeat(64),
          snapshot:{name,mode:'utxo',field:projected?'value_sats':undefined},first_cursor:'signed-first',
          page:{coins:projected?[{value_sats:0}]:cursor==='second'?[]:[coin],next:cursor==='second'||projected?'':'second'}}});
      }
      if(endpoint==='sat-position')return route.fulfill({json:{state:'not_live'}});
      return route.abort();
    });
    await page.goto('http://collections.test/');
    const shell=file=>path.join(__dirname,'..','ui','shell',file);
    await page.addStyleTag({path:shell('collection-browser.css')});
    for(const file of ['script-opcodes.js','alchemy-fields.js','alchemy-protocols.js','alchemy-presets.js','alchemy.js','collections.js','collection-balances.js','collection-browser.js'])await page.addScriptTag({path:shell(file)});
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
    assert.equal(await tab('Positions').count(),0);
    assert.equal(await tab('Sats').count(),0);
    assert.equal(await tab('Records').getAttribute('aria-pressed'),'true');
    await recipe.selectOption({label:'ordinary'});
    await tab('Positions').press('Enter');
    assert.match(await page.locator('.cb-note').innerText(),/Take sats from the start .* Fill outputs from the start .* Reserve fees from the end/);
    for(const name of ['filtered','projected','history','late','gaps']){
      await recipe.selectOption({label:name});
      assert.equal(await tab('Records').getAttribute('aria-pressed'),'true');
      assert.equal(await tab('Positions').count(),0,name);
      assert.equal(await sat.count(),0);
      if(name!=='projected')assert.equal(await page.getByLabel('View',{exact:true}).count(),0,name);
    }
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
    await tab('Records').press('Enter');
    await expectCoverage('Partial listing');
    const listing=['recipe-tracks',null,null];
    assert.deepEqual(reads,[listing]);

    async function snapshot(mode,height){
      await tab(mode).press('Enter');
      await expectCoverage('Partial listing');
      if(mode==='Positions'){
        assert.match(await page.locator('.cb-note').innerText(),/Take sats from the end .* Fill outputs from the start .* Reserve fees from the start/);
        await sat.fill('12');
      }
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
    await snapshot('Positions',17);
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
    await snapshot('Positions');
    assert.deepEqual(reads,[...explicit,listing,['balances','partial','7'],['sat-position','partial','7']]);
    await tab('Records').click();
    await recipe.selectOption({label:'coins'});
    const view=page.getByLabel('View',{exact:true}),show=page.getByRole('button',{name:'Show',exact:true});
    await page.getByLabel('From',{exact:true}).fill('98');
    await view.selectOption('snapshot');
    assert.equal(await page.getByLabel('Exact value').count(),0);
    assert.equal(await page.getByLabel('From',{exact:true}).count(),0);
    const rows=page.locator('.cb-results tbody tr'),next=page.getByRole('button',{name:'Next',exact:true});
    await asOf.fill('7');await show.click();await next.waitFor();
    assert.equal(await rows.count(),1);
    assert.deepEqual(pages[0],{index:'coins',height:7,cursor:null,revision:recipes.find(x=>x.id==='coins').revision,name:'totals'});
    await next.click();
    await page.getByText('No unspent outputs on this page.').waitFor();
    await page.getByRole('button',{name:'Previous',exact:true}).click();await next.waitFor();
    assert.deepEqual(pages.map(x=>x.cursor),[null,'second','signed-first']);
    for(const bad of ['expired','fork']){
      fault=bad;await next.click();
      const restart=page.getByRole('button',{name:'Restart from page one'});
      await restart.waitFor();assert.equal(await rows.count(),0);
      fault='';await restart.click();await next.waitFor();assert.equal(pages.at(-1).cursor,null);
    }
    fault='revision';await show.click();await page.getByText(/saved recipe or block changed/).waitFor();
    assert.equal(await rows.count(),0);
    fault='missing';await show.click();await page.getByText(/unspent set is unknown/).waitFor();
    assert.equal(await rows.count(),0);
    fault='';await recipe.selectOption({label:'amounts'});
    assert.equal(await view.inputValue(),'records');
    await view.selectOption('snapshot');await show.click();await rows.first().waitFor();
    assert.equal(await rows.innerText(),'0');
    await asOf.fill('9');assert.equal(await rows.count(),0);
    await view.selectOption('records');assert.equal(await page.getByLabel('From',{exact:true}).inputValue(),'98');
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'recipe coverage, keyboard switching, explicit heights and playhead, no extra scans');
  }finally{await page.close()}
}
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{for(const width of [1290,390])await check(browser,width)}finally{await browser.close()}
})().catch(error=>{console.error(error);process.exitCode=1});
