'use strict';
// node scripts/test-table-profile-help-browser.js http://127.0.0.1:PORT [--source]
// Read-only preview. The fixture and layout exist only in this browser context.
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require(path.join(require('node:os').homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const origin=new URL(process.argv[2]);
assert.equal(origin.hostname,'127.0.0.1');
assert.equal(origin.protocol,'http:');
const updated=['index-help-content.js','first-recipe.js','index-help.js','index-presentation.js','index-presentation.css','index-timeline.js'];
const recipe={id:'sample',title:'Saved output totals',recipe:'blocks\nstate from 0\ningredient value_sats\nsum by tx\ncollect totals every 2016',
  revision:'a'.repeat(64),valid:true,runnable:true,kind:'facts',schema:{totals:'uint'},coverage:[{start_height:0,end_height:1}]};

async function check(browser,width){
  const context=await browser.newContext({baseURL:origin.origin,viewport:{width,height:850},serviceWorkers:'block'});
  const calls=[],errors=[];
  let available=true;
  await context.route('**/*',r=>{
    const req=r.request(),url=new URL(req.url()),p=url.pathname;
    if(url.origin!==origin.origin)return r.abort();
    if(!['GET','HEAD'].includes(req.method())){
      if(/setup|layout\/hierarchy|recipe-tracks|\/run\//.test(p))calls.push(p);
      return r.abort();
    }
    if(p==='/api/v1/index/recipe-tracks')return r.fulfill({json:{recipes:available?[recipe]:[]}});
    if(p==='/api/v1/index/layout/hierarchy')return r.fulfill({json:{revision:1,nodes:[{id:'example',kind:'track',name:recipe.title,index:recipe.id}]}});
    if(process.argv.includes('--source')&&updated.some(f=>p==='/shell/'+f))
      return r.fulfill({path:path.resolve(__dirname,'../ui'+p)});
    return r.continue();
  });
  const page=await context.newPage();
  page.on('pageerror',e=>errors.push(e.message));page.setDefaultTimeout(8000);
  try{
    await page.goto('/indexes?embedded=1&showBase=1#table',{waitUntil:'domcontentloaded'});
    const row=page.locator('.presentation-row[data-index="sample"]');
    await row.locator('canvas').waitFor();
    await row.locator('[data-control="arm"]').waitFor();
    await row.locator('[data-control="live"]').waitFor();
    assert.equal(await page.locator('.presentation-collection,.presentation-browse').count(),0);
    const heading=row.locator('.presentation-select');
    assert.match(await heading.getAttribute('title'),/current formulas/);
    const button=row.locator('.index-help-purpose');
    await button.focus();await button.press('Enter');
    const help=page.locator('.index-help-popover[data-pinned=true]');
    await help.waitFor();
    assert.match(await help.innerText(),/sum by transaction/);
    assert.match(await help.innerText(),/Gateway profile/);
    assert.doesNotMatch(await help.innerText(),/Alchemy|collections|browse saved|saved rows|bottle|vial/i);
    assert.ok(await help.evaluate(n=>{const b=n.getBoundingClientRect();return b.left>=0&&b.right<=innerWidth&&b.bottom<=innerHeight;}));
    await page.keyboard.press('Escape');
    await help.waitFor({state:'hidden'});
    assert.ok(await button.evaluate(n=>n===document.activeElement));
    await heading.click();
    await page.locator('#tf-expression').waitFor();
    assert.equal(await page.locator('#tf-expression').inputValue(),'');
    await row.locator('.presentation-settings').click();
    const dialog=page.locator('.timeline-add-dialog[open]');
    await dialog.getByText('Timeline row settings',{exact:true}).first().waitFor();
    await dialog.getByRole('button',{name:'Close',exact:true}).click();
    await page.locator('#timeline-add-index').click();
    await dialog.getByRole('button',{name:'Use profile recipe',exact:true}).click();
    await dialog.getByText('Choose a profile recipe',{exact:true}).waitFor({state:'attached'});
    await dialog.getByLabel('Recipe to add').selectOption(recipe.id);
    assert.equal(await dialog.locator('input').first().inputValue(),recipe.title);
    assert.ok(await dialog.evaluate(n=>n.scrollWidth<=n.clientWidth+1));
    await dialog.getByRole('button',{name:'Close',exact:true}).click();
    available=false;
    await page.locator('#timeline-add-index').click();
    await dialog.getByText(/This profile has no saved recipes/).waitFor();
    await dialog.getByRole('button',{name:'Open Table',exact:true}).click();
    await page.locator('#tf-expression').waitFor();
    await page.evaluate(async()=>{
      try{await GatewayFirstRecipe.save({});}catch(e){if(/Bitcoin data/.test(e.message))return;}
      throw Error('Expected an actionable Base recipe warning.');
    });
    assert.deepEqual(calls,[]);assert.deepEqual(errors,[]);
    console.log('PASS profile recipe help, settings, field routing and read-only setup validation at '+width+'px');
  }catch(error){
    console.error({width,errors,calls,dialog:await page.locator('.timeline-add-dialog').allTextContents(),row:await page.locator('.presentation-row[data-index="sample"]').allTextContents()});throw error;
  }finally{await context.close();}
}
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{for(const width of [1360,390])await check(browser,width);}
  finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
