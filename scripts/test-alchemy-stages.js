'use strict';
// Isolated editor, no network calls or persistent profile.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({viewport:{width:1230,height:820},reducedMotion:'reduce'});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
    page.setDefaultTimeout(12000);
    const shell=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    await page.goto('http://localhost/');
    await page.addStyleTag({path:path.join(shell,'alchemy.css')});
    for(const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy'])await page.addScriptTag({path:path.join(shell,name+'.js')});
    await page.evaluate(()=>{
      window.editor=GatewayAlchemy.mount({root:document.querySelector('div'),coverage:async({fields,from,to})=>fields.map(field=>({field,status:'partial',gaps:[{from:3,to:4}],sources:['Saved amounts']})),list:async()=>[{title:'Amounts',id:'amounts',revision:'abc',recipe:'blocks\ningredient value_sats\ncollect amounts'}],
        previewSaved:async q=>{
          window.savedRequest=q;
          if(window.gap)throw Error('Missing saved field at height 3');
          return {rows:Array.from({length:26},(_,i)=>({height:0,value:i+1})),count:26,page_size:25,offset:0};
        },getHeight:()=>900000});
      window.editor.setVisible(true);
    });
    const act=key=>page.locator('[data-al-action="'+key+'"]');
    const click=async(...keys)=>{for(const k of keys)await act(k).click()};
    const code=async()=>{await click('code');const t=await page.locator('.al-result pre').innerText();await click('collapse');return t};
    const collect=async name=>{await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    try{
      const tab=i=>page.locator('.al-stages button').nth(i);
      const review=page.locator('.al-review');
      const item=term=>review.locator('.al-review-item').filter({hasText:term}).first();
      await page.locator('#al-from').fill('0');await page.locator('#al-to').fill('6');
      await tab(0).click();await review.getByText('Choose Bitcoin fields').click();
      await click('group:Transaction','add-picks','extract','group:Output','add-picks','extract','field:value_sats','add-picks');
      assert.match(await tab(2).innerText(),/0/);
      await tab(0).click();await review.locator('[data-coverage=partial]').first().waitFor();
      assert.match(await review.innerText(),/Missing 3–4/);
      await tab(1).click();await review.locator('.al-review-item').first().click();
      await click('filter');await page.locator('#al-condition').selectOption('ge');await page.locator('#al-value').fill('1000');
      await click('connect','calculate','op:sum');await page.locator('#al-level').selectOption('tx');await click('connect');
      assert.match(await tab(1).innerText(),/2/);
      await tab(1).click();await review.getByText('Run from index',{exact:true}).click();
      await page.locator('.al-summary').filter({hasText:'Saved · Amounts'}).waitFor();
      const saved=await page.evaluate(()=>window.savedRequest);
      assert.equal(saved.ingredient,'value_sats');assert.match(saved.recipe,/filter ge 1000\nsum by tx\ncollect sample/);
      assert.equal(saved.from,0);assert.equal(saved.to,6);assert.equal(saved.revision,'abc');
      await click('next');assert.match(await page.locator('.al-summary').innerText(),/26–26 of 26/);await click('previous','collapse');
      await page.evaluate(()=>window.gap=true);await tab(1).click();await review.getByText('Run from index',{exact:true}).click();
      assert.match(await page.locator('#al-alert').innerText(),/height 3/);
      await tab(2).click();await item('Temporary branch').click();await collect('total');
      const only=await code();assert.match(only,/ingredient value_sats\nfilter ge 1000\nsum by tx\ncollect total/);
      assert.equal(only.match(/collect /g).length,1);
      await page.setViewportSize({width:390,height:820});
      await tab(2).click();assert(await review.evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await item('Intermediate value').click();await collect('raw_amount');
      assert.equal((await code()).match(/collect /g).length,2);
      await tab(0).click();await page.keyboard.press('Escape');assert(!await review.isVisible());
      const examples=await page.evaluate(()=>GatewayAlchemy.templates());
      for(const example of examples){
        await open(example.recipe);
        for(const i of [0,1,2]){await tab(i).click();assert(await review.isVisible());await page.keyboard.press('Escape')}
        assert.equal(await code(),example.recipe);
      }
      assert.deepEqual(errors,[]);console.log('PASS three bench views, selective collection, coverage and',examples.length,'presets');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent(),await page.locator('.al-controls').innerText());throw e}
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});
