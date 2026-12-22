'use strict';

// Run against a disposable Gateway preview. Each width has a fresh workbook.
// node scripts/test-table-builtins-browser.js http://127.0.0.1:PORT
const assert=require('node:assert/strict');
const os=require('node:os');
const path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function check(browser,origin,width){
  const context=await browser.newContext({baseURL:origin,viewport:{width,height:840}});
  const page=await context.newPage();
  page.setDefaultTimeout(25000);
  const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  const later=page.locator('#gateway-setup[open] #setup-close');
  await page.addLocatorHandler(later,()=>later.click());
  const ws=page.frameLocator('#indexes-module');
  const dialog=ws.locator('#tf-function-editor');
  const picker=dialog.locator('#tf-function-list'),source=dialog.locator('#tf-definition');
  const purpose=dialog.locator('#tf-function-description'),copy=dialog.locator('#tf-copy-function');
  const open=async()=>{
    await ws.locator('#tf-functions').click();
    await dialog.waitFor();
  };
  const workbook=()=>dialog.evaluate(()=>localStorage.getItem('gateway.table.workbook.v1'));
  const save=async()=>{
    await dialog.locator('#tf-save-function').click();
    await dialog.waitFor({state:'hidden'});
  };
  const inspect=async name=>{
    await picker.selectOption('builtin:'+name);
    const state=await dialog.evaluate(el=>{
      const code=el.querySelector('#tf-definition');
      const rect=el.getBoundingClientRect();
      const actions=['save-function','delete-function','example'].map(key=>el.querySelector('#tf-'+key));
      return {
        code:code.value,readOnly:code.readOnly,visible:code.clientHeight>0,
        locked:actions.every(button=>button.disabled&&!button.getClientRects().length),
        fits:rect.left>=-1&&rect.right<=innerWidth+1&&rect.top>=-1&&rect.bottom<=innerHeight+1&&el.scrollWidth<=el.clientWidth+1
      };
    });
    assert(state.visible&&state.readOnly,name+' must show selectable read-only source');
    assert.match(state.code,new RegExp('\\b'+name+'\\s*\\('),name+' must show its implementation');
    assert.match(state.code,/\breturn\b/,name+' must include a calculation');
    assert(!state.code.includes('[native code]'),name+' has no readable implementation');
    assert(state.locked,name+' must have no active save, delete or example controls');
    assert(state.fits,name+' overflows its dialog or the screen');
    return state.code;
  };
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await open();
    const before=await workbook();
    const names=await picker.evaluate(()=>[...window.GatewayExpressions.builtins]);
    assert.equal(names.length,48);
    const offered=await picker.locator('option[value^="builtin:"]').evaluateAll(options=>options.map(o=>o.value.slice(8)));
    assert.deepEqual(offered.sort(),[...names].sort(),'Each built-in must be selectable exactly once');

    const draft='function PLUS_TWO(x) { return x + 2n; }';
    await source.fill(draft);
    await purpose.fill('Add two to a value.');
    for(const name of names)await inspect(name);
    assert.equal(await dialog.getByText('JavaScript helpers',{exact:true}).count(),0);
    const original=await inspect('FORMAT_DECIMAL');
    assert(!await purpose.isVisible());
    await dialog.locator('.tf-calls').getByRole('button',{name:'VALUE',exact:true}).click();
    assert.equal(await picker.inputValue(),'builtin:VALUE');
    await inspect('FORMAT_DECIMAL');
    await source.press('Control+a');
    await page.keyboard.press('Backspace');
    await source.press('Control+a');
    await page.keyboard.press('Tab');
    for(const shortcut of ['Control+Enter','Meta+Enter']){
      await source.press(shortcut);
      assert(await dialog.isVisible(),shortcut+' must leave the built-in open');
      assert.equal(await source.inputValue(),original);
      assert.equal(await workbook(),before);
    }
    assert.deepEqual(await dialog.locator('[role=alert]:visible').allTextContents(),[]);
    await picker.selectOption('');
    assert(await source.isEditable());
    assert.equal(await source.inputValue(),draft,'Inspecting a built-in lost the new function draft');
    assert.equal(await purpose.inputValue(),'Add two to a value.');
    await save();
    const saved=await workbook();
    assert.deepEqual(JSON.parse(saved).recipe.functions,[draft]);

    await open();
    const custom=await picker.locator('option').filter({hasText:'PLUS_TWO'}).getAttribute('value');
    await picker.selectOption(custom);
    assert.equal(await source.inputValue(),draft);
    await purpose.fill('Adds two satoshis.');
    await save();
    const documented=JSON.parse(await workbook()),first=JSON.parse(saved);
    assert.deepEqual(documented.dependencies,first.dependencies);
    assert.equal(documented.fingerprint,first.fingerprint);
    assert.notEqual(documented.packageHash,first.packageHash);
    assert.deepEqual(documented.recipe.descriptions,['Adds two satoshis.']);
    await open();await picker.selectOption(custom);
    const edit='function PLUS_TWO(x) { return 2n + x; }';
    await source.fill(edit);
    await inspect('SUM_BEFORE');
    assert.deepEqual(JSON.parse(await workbook()),documented,'Inspection changed a saved workbook');
    await picker.selectOption(custom);
    assert.equal(await source.inputValue(),edit,'Inspecting a built-in lost a pending custom edit');
    assert(await source.isEditable());
    assert(await dialog.locator('#tf-delete-function').isEnabled());
    await save();
    assert.deepEqual(JSON.parse(await workbook()).recipe.functions,[edit]);
    for(const name of names){
      await open();
      const standard=await inspect(name);
      const description=await dialog.locator('.tf-description').first().textContent();
      await copy.click();
      assert(await source.isEditable());
      const renamed=standard.replace('function '+name+'(', 'function MY_'+name+'(');
      assert.equal(await source.inputValue(),renamed);
      assert.equal(await purpose.inputValue(),description);
      assert(!await dialog.locator('#tf-delete-function').isVisible());
      if(name==='FORMAT_DECIMAL'){
        await purpose.fill('My format');
        await dialog.locator('.tf-calls button').first().click();
        assert.equal(await picker.inputValue(),'builtin:VALUE');
        await picker.selectOption('copy:'+name);
        assert.equal(await purpose.inputValue(),'My format');
        assert.equal(await source.inputValue(),renamed);
      }
      await save();
    }
    const snapshot=JSON.parse(await workbook());
    assert.equal(snapshot.recipe.functions.length,names.length+1);
    await ws.locator('#tf-field-menu').click();await ws.locator('#tf-new').click();
    await ws.locator('#tf-scope').selectOption('outputs');
    const insert=ws.locator('#tf-insert');
    const offeredFunction=async name=>insert.locator('option[value="'+name+'"]').getAttribute('title');
    assert.equal(await offeredFunction('MY_FORMAT_DECIMAL()'),'My format');
    assert.equal(await offeredFunction('MY_SUM_BEFORE(value_sats)'),await offeredFunction('SUM_BEFORE(value_sats)'));
    const expression=ws.locator('#tf-expression');
    await expression.fill('My total = ');
    await insert.selectOption('MY_SUM_BEFORE(value_sats)');
    assert.equal(await expression.inputValue(),'My total = MY_SUM_BEFORE(value_sats)');
    await expression.fill('My original = ');
    await insert.selectOption('MY_POSITION()');
    assert(await expression.evaluate(el=>el.selectionStart===el.value.length));
    await expression.press('Escape');
    await page.reload({waitUntil:'domcontentloaded'});
    await open();
    await picker.locator('option').filter({hasText:'MY_FORMAT_DECIMAL'}).waitFor({state:'attached'});
    await inspect('FORMAT_DECIMAL');
    await copy.click();
    assert.match(await source.inputValue(),/^function MY_FORMAT_DECIMAL_2\(/);
    await picker.selectOption(String(1+names.indexOf('FORMAT_DECIMAL')));
    assert.equal(await purpose.inputValue(),'My format');
    await dialog.locator('#tf-delete-function').click();
    await dialog.waitFor({state:'hidden'});
    const after=JSON.parse(await workbook());
    assert.equal(after.recipe.descriptions.length,names.length);
    assert.equal(after.recipe.descriptions.includes('My format'),false);
    assert.deepEqual(errors,[]);
    console.log('PASS built-ins at '+width+'px: '+names.length+' complete saved copies, locked originals, navigable calls, draft restoration, descriptions and identities');
  }catch(error){
    console.error({width,errors,alerts:await dialog.locator('[role=alert]').allTextContents()});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  const exe=process.env.GATEWAY_TEST_BROWSER||'msedge';
  const browser=await chromium.launch(path.isAbsolute(exe)?{executablePath:exe}:{channel:exe});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
