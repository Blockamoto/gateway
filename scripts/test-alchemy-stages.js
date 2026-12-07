'use strict';
// Isolated editor, no network calls or persistent profile.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function withEditor(run,viewport={width:1230,height:820},{validateText=false}={}){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({viewport,reducedMotion:'reduce'});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('dialog',d=>d.accept());
    page.setDefaultTimeout(20000);
    const shell=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    await page.goto('http://localhost/');
    await page.addStyleTag({path:path.join(shell,'alchemy.css')});
    await page.addStyleTag({path:path.join(shell,'alchemy-apparatus.css')});
    await page.addStyleTag({path:path.join(shell,'alchemy-rack.css')});
    await page.addStyleTag({path:path.join(shell,'alchemy-unpack.css')});
    await page.addStyleTag({path:path.join(shell,'alchemy-bench.css')});
    for(const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy-apparatus','collection-kinds','alchemy-rack','alchemy-unpack','alchemy'])await page.addScriptTag({path:path.join(shell,name+'.js')});
    await page.evaluate(validateText=>{
      window.calls=[];window.coverageCalls=[];
      window.saved={title:'Split amounts',id:'split',revision:'original',
        recipe:'blocks\ningredient value_sats\ncollect amounts\nfilter ge 1000\nsum by tx\ncollect large_by_tx\nbranch amounts\nfilter le 999\nsum by block\ncollect small_by_block\ningredient nonce\ncollect nonce'};

      window.editor=GatewayAlchemy.mount({root:document.querySelector('div'),coverage:async({fields,from,to})=>{coverageCalls.push({from,to});return fields.map(field=>({field,status:'partial',gaps:[{from:3,to:4}],sources:['Saved amounts']}))},list:async()=>window.vialFixtures||[{title:'Amounts',id:'amounts',revision:'abc',recipe:'blocks\ningredient value_sats\ncollect amounts'}],
        validateText:validateText?text=>window.validateFixture?.(text):undefined,
        load:async id=>{if(id!=='split')throw Error('Unexpected recipe');return {...window.saved}},
        preview:async q=>{window.calls.push({kind:'test',...q});return {rows:[],count:0,page_size:25,offset:0}},
        save:async q=>{window.calls.push({kind:'save',...q});return {...q,revision:'updated'}},
        addTrack:async q=>{window.calls.push({kind:'track',...q});return {existing:false}},
        previewSaved:async q=>{
          window.savedRequest=q;
          if(window.gap)throw Error('Missing saved field at height 3');
          return {rows:Array.from({length:26},(_,i)=>({height:0,value:i+1})),count:26,page_size:25,offset:0};
        },getHeight:()=>900000});
      window.editor.setVisible(true);
    },validateText);
    const act=key=>page.locator('[data-al-action="'+key+'"]');
    const click=async(...keys)=>{for(const k of keys)await act(k).click()};
    const code=async()=>{await click('code');const t=await page.locator('.al-result pre').textContent();await click('collapse');return t};
    const collect=async name=>{await page.locator('#al-name').fill(name);await click('collect')};
    const open=async recipe=>page.evaluate(recipe=>editor.open({recipe,title:'Fixture'}),recipe);
    const tab=i=>page.locator('.al-stages [data-stage="'+i+'"]');
    const review=page.locator('.al-review');
    const item=term=>review.locator('button.al-review-item').filter({hasText:term}).first();
    const stage=async i=>{
      await tab(i).click();
      // Move beyond the open glassware before using the workbench beneath it.
      await page.mouse.move(12,page.viewportSize().height-35);
      await review.waitFor({state:i===-1?'hidden':'visible'});
      assert.equal(await tab(i).getAttribute('aria-pressed'),'true');
      if(i!==-1)assert.equal(await review.getAttribute('data-stage'),String(i));
    };
    try{
      await run({page,act,click,code,collect,open,tab,review,item,stage});
      assert.deepEqual(errors,[]);
    }catch(e){
      console.error(errors,await page.locator('#al-alert').textContent(),(await review.innerText()).slice(0,450),
        (await page.locator('.al-controls').innerText()).slice(0,450));
      throw e;
    }
  }finally{await browser.close()}
}
async function main(){
  await withEditor(async({page,act,click,code,collect,open,tab,review,item,stage})=>{
      await page.locator('#al-from').fill('0');await page.locator('#al-to').fill('6');
      await stage(0);
      await click('browse:Transaction');
      assert(await review.getByRole('checkbox',{name:'Use Transactions',exact:true}).isChecked());
      assert(!await act('browse:Output').isVisible(),'Extract the vessel before revealing its fields');
      await click('browse:Transaction','browse:Output');
      assert(await review.getByRole('checkbox',{name:'Use Outputs',exact:true}).isChecked());
      assert.equal(await review.getByRole('checkbox').count(),1,'Drilling into outputs replaces the unpinned transaction');
      assert.equal(await act('add-picks').isVisible(),false);
      assert(!await act('take:value_sats').isVisible(),'The first click takes Outputs as one record');
      await click('browse:Output','take:value_sats');
      assert(await review.getByRole('checkbox',{name:'Use Amount',exact:true}).isChecked());
      assert.equal(await review.getByRole('checkbox').count(),1,'Only Amount should be extracted');
      assert.match(await tab(2).innerText(),/0/);
      await review.locator('[data-coverage=partial]').first().waitFor();
      assert.match(await review.innerText(),/Missing 3–4/);
      const requests=await page.evaluate(()=>coverageCalls.length);
      for(const value of ['','1e0','-1','2147483648']){
        await page.locator('#al-from').fill(value);
        assert.match(await review.innerText(),/Choose a valid test range/);
        assert.equal(await review.locator('[data-coverage=partial]').count(),0);
        assert.equal(await page.evaluate(()=>coverageCalls.length),requests);
      }
      await page.locator('#al-from').fill('0');
      await review.locator('[data-coverage=partial]').first().waitFor();
      await stage(1);await item('Amount').click();
      await click('filter');await page.locator('#al-condition').selectOption('ge');await page.locator('#al-value').fill('1000');
      await click('connect','calculate','op:sum');await page.locator('#al-level').selectOption('tx');await click('connect');
      assert.match(await tab(1).innerText(),/2/);
      const geometry=()=>page.evaluate(()=>{
        const scroll=document.querySelector('.al-scroll');
        return [scroll.scrollLeft,scroll.scrollTop,
          ...Array.from(document.querySelectorAll('.al-tube-rim'),p=>p.getAttribute('d')),
          ...Array.from(document.querySelectorAll('.al-apparatus-drawing'),s=>s.getScreenCTM().toString())];
      });
      const before=await geometry();
      assert(before.length>5);
      await tab(1).click();await tab(1).dblclick();
      assert.deepEqual(await geometry(),before);
      assert(await act('filter').isVisible());
      await click('filter');await page.locator('#al-value').fill('2000');
      await tab(1).dblclick();assert.equal(await page.locator('#al-value').inputValue(),'2000');
      await page.keyboard.press('Escape');
      const edited='blocks\ningredient nonce\ncollect nonce';
      await click('code');
      await page.locator('#al-recipe-text').fill(edited);
      await click('collapse');
      assert(await act('test').isDisabled());
      await review.getByText('Run from index',{exact:true}).click();
      assert.equal(await page.evaluate(()=>window.savedRequest),undefined,'Unapplied text must block saved-index tests');
      assert.match(await page.locator('#al-alert').innerText(),/apply or revert/i);
      await click('code');
      assert.equal(await page.locator('#al-recipe-text').inputValue(),edited);
      await click('revert-text','collapse');
      await review.getByText('Run from index',{exact:true}).click();
      await page.locator('.al-summary').filter({hasText:'Saved · Amounts'}).waitFor();
      const saved=await page.evaluate(()=>window.savedRequest);
      assert.equal(saved.ingredient,'value_sats');assert.match(saved.recipe,/filter ge 1000\nsum by tx\ncollect sample/);
      assert.equal(saved.from,0);assert.equal(saved.to,6);assert.equal(saved.revision,'abc');
      await click('next');assert.match(await page.locator('.al-summary').innerText(),/26–26 of 26/);await click('previous','collapse');
      await page.evaluate(()=>window.gap=true);await review.getByText('Run from index',{exact:true}).click();
      assert.match(await page.locator('#al-alert').innerText(),/height 3/);
      await stage(2);await item('Temporary branch').click();await collect('total');
      const only=await code();assert.match(only,/ingredient value_sats\nfilter ge 1000\nsum by tx\ncollect total/);
      assert.equal(only.match(/collect /g).length,1);
      await page.setViewportSize({width:390,height:820});
      assert(await review.evaluate(e=>e.scrollWidth<=e.clientWidth+2));
      await item('Intermediate value').click();await collect('raw_amount');
      assert.equal((await code()).match(/collect /g).length,2);
      await stage(0);await page.focus('#al-from');assert(await review.isVisible());await stage(-1);
      const examples=await page.evaluate(()=>GatewayAlchemy.templates());
      for(const example of examples){
        await open(example.recipe);
        for(const i of [0,1,2,-1])await stage(i);
        assert.equal(await code(),example.recipe);
      }
      console.log('PASS persistent stages, selective collection, saved-field tests and',examples.length,'presets');
  });
}
module.exports={withEditor};
if(require.main===module)main().catch(err=>{console.error(err);process.exitCode=1});
