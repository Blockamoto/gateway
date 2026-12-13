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
    assert.equal(names.length,30);
    const offered=await picker.locator('option[value^="builtin:"]').evaluateAll(options=>options.map(o=>o.value.slice(8)));
    assert.deepEqual(offered.sort(),[...names].sort(),'Each built-in must be selectable exactly once');

    const draft='function PLUS_TWO(x) { return x + 2n; }';
    await source.fill(draft);
    for(const name of names)await inspect(name);
    const original=await inspect('FORMAT_DECIMAL');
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
    await save();
    const saved=await workbook();
    assert.deepEqual(JSON.parse(saved).recipe.functions,[draft]);

    await open();
    const custom=await picker.locator('option').filter({hasText:'PLUS_TWO'}).getAttribute('value');
    await picker.selectOption(custom);
    assert.equal(await source.inputValue(),draft);
    const edit='function PLUS_TWO(x) { return 2n + x; }';
    await source.fill(edit);
    await inspect('SUM_BEFORE');
    assert.equal(await workbook(),saved,'Inspection changed a saved workbook');
    await picker.selectOption(custom);
    assert.equal(await source.inputValue(),edit,'Inspecting a built-in lost a pending custom edit');
    assert(await source.isEditable());
    assert(await dialog.locator('#tf-delete-function').isEnabled());
    await save();
    assert.deepEqual(JSON.parse(await workbook()).recipe.functions,[edit]);
    assert.deepEqual(errors,[]);
    console.log('PASS built-ins at '+width+'px: '+names.length+' definitions, read-only shortcuts, draft preservation and custom edits');
  }catch(error){
    console.error({width,errors,alerts:await dialog.locator('[role=alert]').allTextContents()});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
