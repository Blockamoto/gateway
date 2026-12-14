'use strict';

// node scripts/test-table-controls-browser.js http://127.0.0.1:PORT
// Use an onboarded preview with the Genesis block available. All calculations
// run in a disposable browser context. Never persist an index to the profile.
const assert=require('node:assert/strict');
const {chromium}=require(require('node:path').join(require('node:os').homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function check(browser,origin,initialWidth){
  const context=await browser.newContext({baseURL:origin,viewport:{width:initialWidth,height:840},serviceWorkers:'block',hasTouch:initialWidth<600});
  const errors=[];
  await context.route('**/*',route=>{
    const req=route.request();
    if(new URL(req.url()).origin!==origin||!['GET','HEAD'].includes(req.method()))return route.abort('blockedbyclient');
    return route.continue();
  });
  const page=await context.newPage();
  page.setDefaultTimeout(15000);
  page.on('pageerror',e=>errors.push(e.message));
  const ws=page.frameLocator('#indexes-module');
  const panel=ws.locator('#workspace-table-panel');
  const bar=panel.locator('.table-source-bar');
  const fields=bar.getByRole('button',{name:'Fields',exact:true});
  const chooser=ws.getByRole('dialog',{name:'Table fields'});
  const blocks=ws.getByRole('table',{name:'Blocks',exact:true});
  const genesis=blocks.locator(':scope > tbody > tr[data-position="0"]');
  const expression=panel.locator('#tf-expression');
  async function fit(width){
    await page.setViewportSize({width,height:840});
    await panel.evaluate(async node=>{
      await node.ownerDocument.fonts.ready;
      await new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
    });
    const issues=await bar.evaluate(el=>{
      const rect=el.getBoundingClientRect(),issues=[];
      for(const n of [el,...el.querySelectorAll('button, select')]){
        const b=n.getBoundingClientRect();
        if(!b.width)continue;
        if(b.left<rect.left-1||b.right>rect.right+1||b.bottom>rect.bottom+1||b.top<rect.top-1||n.scrollWidth>n.clientWidth+1)
          issues.push(n.id||n.innerText);
      }
      if(rect.bottom>el.parentElement.querySelector('#indexed-fields-panel').getBoundingClientRect().top+1)issues.push('Grid overlaps toolbar');
      return issues;
    });
    assert.deepEqual(issues,[],'Toolbar fit at '+width+'px');
  }
  async function add(source,value){
    await fields.click();await panel.locator('#tf-new').click();
    await panel.locator('#tf-scope').selectOption('blocks');
    await expression.fill(source);
    await expression.press('Enter');
    const cell=genesis.locator('td[data-formula="'+source.split(' = ')[0]+'"]');
    await cell.filter({hasText:value}).waitFor();
    assert.equal((await cell.innerText()).trim(),value);
  }
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await genesis.waitFor();
    assert.equal(await panel.locator('.sheet-footer :is(.sheet-controls,.sheet-mode-hint)').count(),0);
    for(const width of (initialWidth>600?[768,1024,initialWidth]:[320,360,540,initialWidth]))await fit(width);
    const disclosure=genesis.getByRole('button',{name:'Block 0',exact:true});
    const openBranch=kind=>ws.locator('details.sheet-branch[data-branch="'+kind+'"] > summary:visible').last().click();
    await disclosure.click();
    await openBranch('headers');
    const heading=ws.getByRole('table',{name:'Header',exact:true}).locator('th[data-field="version"]');
    await heading.waitFor();
    await fields.click();
    await chooser.waitFor();
    assert.equal(await chooser.getByText('Saved recipes',{exact:true}).count(),0);
    assert.ok(await chooser.evaluate(n=>{
      const b=n.getBoundingClientRect();
      return b.left>=0&&b.top>=0&&b.right<=innerWidth&&b.bottom<=innerHeight;
    }),'Chooser fits inside the Table frame');
    await chooser.getByRole('searchbox').fill('does not exist');
    await chooser.getByRole('status').filter({hasText:'No matching fields'}).waitFor();
    await chooser.getByRole('searchbox').fill('header version');
    const visible=chooser.locator('label[data-choice^="header version "] input');
    await visible.uncheck();
    await heading.waitFor({state:'hidden'});
    await visible.check();
    await heading.waitFor();
    await chooser.getByRole('button',{name:'Close',exact:true}).click();
    await chooser.waitFor({state:'hidden'});
    await disclosure.click();
    await heading.waitFor({state:'hidden'});

    assert.equal(await panel.locator('#table-collections,.table-source-switch,.sheet-keep,.table-field-drafts').count(),0);
    assert.equal(await bar.getByRole('button',{name:'Save raw fields'}).count(),0);
    await add('Extra sats = 5000000000 + height','5,000,000,000');
    await add('As text = CONCAT([Extra sats])','5000000000');
    await add('Coins = FORMAT_DECIMAL([Extra sats], 8)','50.00000000');
    await add('Exact = 9007199254740993 + height','9,007,199,254,740,993');
    await fit(320);
    await fit(initialWidth);
    const scope=panel.locator('#tf-scope');
    const pick=panel.locator('#tf-fields');
    const selected=()=>scope.locator('option:checked').textContent();
    const status=panel.locator('#tf-status');
    await fields.click();await panel.locator('#tf-new').click();
    await scope.selectOption('outputs');
    assert.equal(await selected(),'New · Outputs');
    const running='Running sats = SUM_BEFORE(value_sats) + value_sats';
    const btc='Running BTC = FORMAT_DECIMAL([Running sats], 8)';
    await expression.fill(running);
    await expression.press('Enter');
    await status.filter({hasText:'Open Transactions, expand a transaction and open Outputs.'}).waitFor();
    assert.equal(await selected(),'Edit · Outputs');
    await genesis.getByRole('button',{name:'Block 0',exact:true}).click();
    await openBranch('transactions');
    await blocks.getByRole('button',{name:'Transaction 0',exact:true}).click();
    await openBranch('inputs');
    await openBranch('outputs');
    for(const kind of ['Transactions','Inputs','Outputs']){
      const footer=ws.locator('[data-sheet-kind="'+kind.toLowerCase()+'"] > .sheet-footer');
      await footer.getByRole('button',{name:'Previous '+kind,exact:true}).waitFor();
      await footer.getByRole('button',{name:'Next '+kind,exact:true}).waitFor();
      assert.equal(await footer.locator('.sheet-controls').count(),0);
    }
    const outputs=ws.getByRole('table',{name:'Outputs',exact:true});
    const sats=outputs.locator('td[data-formula="Running sats"]');
    await sats.filter({hasText:'5,000,000,000'}).waitFor();
    await fields.click();await pick.selectOption({label:'Running sats · Outputs'});
    await expression.fill(btc);
    await expression.press('Enter');
    await status.filter({hasText:'Choose ＋ Field'}).waitFor();
    assert.equal(await sats.innerText(),'5,000,000,000');
    assert.equal(await outputs.locator('td[data-formula="Running BTC"]').count(),0);
    await fields.click();await pick.selectOption({label:'Extra sats · Blocks'});
    assert.equal(await expression.inputValue(),btc,'The picker cannot discard a pending edit');
    await fields.click();await panel.locator('#tf-new').click();
    assert.equal(await expression.inputValue(),btc,'Carry a pasted dependent formula to the new field');
    assert.equal(await selected(),'New · Outputs');
    await expression.press('Enter');
    const coins=outputs.locator('td[data-formula="Running BTC"]');
    await coins.filter({hasText:'50.00000000'}).waitFor();
    await outputs.locator('th[data-formula="Running BTC"][data-field-saved]').waitFor();
    assert.equal(await selected(),'Edit · Outputs');
    assert.ok(await coins.evaluate(n=>{
      const wrap=n.closest('.sheet-scroll'),b=wrap.getBoundingClientRect(),r=n.getBoundingClientRect();
      const start=b.left+(parseFloat(getComputedStyle(wrap).scrollPaddingInlineStart)||0);
      return r.left>=start-2&&r.left<b.right-5&&(r.width>b.right-start-3||r.right<=b.right+2);
    }),'New field is visible in its own horizontal grid');
    await expression.fill('Unfinished = 1 +');
    await sats.click();
    assert.equal(await expression.inputValue(),'Unfinished = 1 +');
    await expression.press('Escape');
    assert.equal(await expression.inputValue(),btc);
    assert.deepEqual(errors,[]);
    console.log('PASS Table controls, field visibility, child paging, numerical display and dependent formula editing at '+initialWidth+'px');
  }catch(error){
    console.error({initialWidth,errors,status:await panel.locator('#tf-status').allTextContents()});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  assert.equal(url.protocol,'http:');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
