'use strict';
// Use an isolated profile with Bitcoin data / All fields saved over 0–170.
// node scripts/test-table-calculations-browser.js http://127.0.0.1:PORT --temporary-profile
const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const genesis='000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f';

async function check(browser,url,width) {
  const context=await browser.newContext({viewport:{width,height:875},serviceWorkers:'block'});
  const page=await context.newPage(),errors=[];
  const ws=page.frameLocator('#indexes-module');
  const tf=k=>ws.locator('#tf-'+k);
  const grid=tf('calc-grid');
  const rows=grid.locator('tbody tr');
  page.on('pageerror',e=>errors.push(e.message));
  page.setDefaultTimeout(30000);
  await context.route('**/*',route=>{
    const u=new URL(route.request().url());
    return u.origin===url.origin||u.protocol==='blob:'?route.continue():route.abort();
  });
  await page.addLocatorHandler(page.locator('#gateway-setup[open] #setup-close'),()=>page.locator('#gateway-setup[open] #setup-close').click());
  const open=async()=>{
    await tf('index').click();
    await tf('calc-tab').click();
  };
  const calculate=async(end)=>{
    if(end!=null)await tf('calc-end').fill(String(end));
    await tf('calc-run').click();
    await tf('calc-run').waitFor({state:'visible',timeout:60000});
  };
  const checkOrigin=async()=>{
    await rows.nth(1).waitFor();
    for(const i of [0,1,9]){
      const values=await rows.nth(i).locator('td').allTextContents();
      assert.equal(values[0],String(i));
      assert.deepEqual(values.slice(-3),['5,000,000,000',String(170-i),'5,000,000,000']);
    }
  };
  try {
    await page.goto(url.origin+'/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    for(const formula of [
      'Origin amount = [block.0.tx.0.output.0.value_sats]',
      'Remaining = [block.170.height] - height',
      'Origin by hash = [block.'+genesis+'.tx.0.output.0.value_sats]'
    ]){
      await tf('field-menu').click();await tf('new').click();
      await tf('scope').selectOption('blocks');
      await tf('expression').fill(formula);
      await tf('expression').press('Enter');
      await ws.locator('th[data-formula="'+formula.split(' = ')[0]+'"]').first().waitFor({state:'attached'});
    }
    await open();
    await tf('calc-recipe').selectOption('fields');
    await calculate(169);
    await tf('calc-message').filter({hasText:'outside the verified calculation range'}).waitFor();
    assert.equal(await tf('run-save').isVisible(),false);
    await calculate(170);
    await checkOrigin();
    const checkWindow=async()=>{
      await rows.nth(2).waitFor();
      assert.equal(await rows.count(),3);
      for(const i of [0,1,2]){
        const values=await rows.nth(i).locator('td').allTextContents();
        assert.equal(values[0],String(168+i));
        assert.deepEqual(values.slice(-3),['5,000,000,000',String(2-i),'5,000,000,000']);
      }
    };
    await tf('calc-from').fill('171');await calculate();
    await tf('calc-message').filter({hasText:'starting block'}).waitFor();
    assert.equal(await tf('run-save').isVisible(),false);
    await tf('calc-from').fill('168');await calculate();
    await checkWindow();
    await tf('run-save').click();
    await tf('run-status').filter({hasText:'Saved ·'}).waitFor();
    const id=await tf('runs').locator('option').filter({hasText:/ · checked$/}).getAttribute('value');
    assert.match(id,/^[a-f0-9]{64}$/);
    await page.reload({waitUntil:'domcontentloaded'});
    await open();
    await tf('runs').selectOption(id);
    await calculate();
    await tf('run-status').filter({hasText:'matched'}).waitFor();
    assert.equal(await tf('calc-from').inputValue(),'168');
    assert(await tf('calc-from').isDisabled());
    await checkWindow();
    await tf('calc-recipe').selectOption('state-movements');
    assert(await tf('calc-from').isHidden());
    await calculate(170);
    await rows.first().waitFor();
    const defaultRow=await rows.first().textContent();
    for(const mode of ['forward','reverse']){
      await tf('calc-kind').selectOption(mode);
      await tf('calc-filter').fill('46000000000');
      await tf('calc-find').click();
      await rows.nth(1).waitFor();
      const keys=await grid.locator('thead th').allTextContents();
      const heights=await rows.evaluateAll((list,col)=>list.map(tr=>tr.cells[col].textContent),keys.indexOf('height'));
      assert.deepEqual(heights,mode==='forward'?['9','170']:['170','9']);
    }
    await tf('calc-kind').selectOption('rows');
    await rows.first().waitFor();
    assert.equal(await rows.first().textContent(),defaultRow);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'height and hash anchors, future reference check, save, reload, replay and two-way movement trace');
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert(url.protocol==='http:'&&url.hostname==='127.0.0.1'&&url.port&&process.argv.includes('--temporary-profile'));
  const browser=await chromium.launch({channel:'msedge',headless:true});
  try{for(const width of [1360,390])await check(browser,url,width);}
  finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
