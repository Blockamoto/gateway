'use strict';
// Reproduce eviction without a live peer or a Gateway profile.
const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({hasTouch:true});
    page.setDefaultTimeout(5000);
    const errors=[];
    page.on('pageerror',e=>errors.push(e.message));
    await page.route('http://127.0.0.1/',route=>route.fulfill({contentType:'text/html',body:'<main></main>'}));
    await page.goto('http://127.0.0.1/');
    for(const file of ['bitcoin-sheet.js','table-fields.js'])await page.addScriptTag({path:path.join(__dirname,'../ui/shell',file)});
    const block={height:0,block_hash:'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f'};
    await page.evaluate(block=>{
      const ready={...block,state:'ready',storage:'temporary',header:{offset:0,length:80},transaction_count:1};
      const counts={inputs:0,outputs:0};
      window.posts=[];
      let release;
      const recovered=new Promise(resolve=>{release=resolve;});
      window.fetch=async(url,options)=>{
        const {pathname,searchParams}=new URL(url,'https://example.invalid');
        const view=searchParams.get('view');
        if(pathname.endsWith('/blocks'))return Response.json({rows:[block],total:1});
        if(pathname.endsWith('/saved')){
          const broken={index:'broken',title:'Broken recipe',state:'corrupt',error:'private-fixture-path'};
          if(!window.savedMode)return Response.json({...block,rows:[],coverage:[broken],total:0});
          if(window.savedMode==='empty')return Response.json({...block,rows:[],coverage:[{state:'not_run'},{state:'checked_empty'}],total:0});
          const offset=Number(searchParams.get('offset'));
          const rows=[{index:'healthy',title:'Good recipe',fields:{amount:offset+1}}];
          return Response.json({...block,rows,coverage:[broken,{index:'healthy',state:'covered',row_count:2}],total:2,...(offset?{}:{next_offset:1})});
        }
        if(pathname.endsWith('/fetch')){
          posts.push(JSON.parse(options.body));
          setTimeout(release,10);
          return Response.json(ready);
        }
        if(!view)return Response.json(ready);
        if(view==='transactions')return Response.json({...ready,rows:[{tx_index:0,txid:'1'.repeat(64)}],total:1});
        if(++counts[view]===1){
          // Outputs return after the inputs have already completed their recovery.
          if(view==='outputs')await recovered;
          return Response.json({...block,state:'missing_body'});
        }
        if(window.changed)return Response.json({...block,block_hash:'2'.repeat(64),state:'missing_body'});
        if(window.evicted)return Response.json({...block,state:'missing_body'});
        return Response.json({...ready,rows:[view==='inputs'?{input_index:0}:{output_index:0}],total:1});
      };
      GatewayTableFields.mount({document,root:document.querySelector('main'),sparsePolicy:()=>false}).activate();
    },block);
    const button=name=>page.getByRole('button',{name,exact:true});
    await button('Sort Blocks by Height').click();
    await button('Block 0').click();
    const saved=page.locator('.table-saved-block'),reload=button('Reload saved fields');
    await reload.waitFor();
    assert.match(await saved.innerText(),/Could not read saved fields for 1 recipe/);
    assert.doesNotMatch(await saved.innerText(),/private-fixture-path/);
    await page.evaluate(()=>{window.savedMode='mixed';});
    await reload.focus();await page.keyboard.press('Enter');
    await saved.getByText('amount = 1').waitFor();
    await button('Show more saved rows').click();
    await saved.getByText('amount = 2').waitFor();
    assert.match(await saved.innerText(),/2 of 2 saved rows/);
    assert.match(await saved.innerText(),/Could not read saved fields for 1 recipe/);
    await page.setViewportSize({width:320,height:640});
    await page.evaluate(()=>{window.savedMode='empty';});
    await reload.tap();await saved.waitFor({state:'hidden'});
    await page.setViewportSize({width:1280,height:720});
    await button('Transaction 0').click();
    await button('Input 0 · transaction 0').waitFor();
    await button('Output 0 · transaction 0').waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block]);
    await page.evaluate(()=>{window.changed=true;});
    await page.getByRole('button',{name:/^Filter Outputs by /}).first().click();
    await button('Apply Outputs').click();
    await page.getByText('The selected block changed. Refresh the table.',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block]);
    await page.evaluate(()=>{window.changed=false;window.evicted=true;});
    await page.getByRole('button',{name:/^Filter Inputs by /}).first().click();
    await button('Apply Inputs').click();
    await page.getByText('Block bytes unavailable. Select Apply to retry.',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block,block]);
    assert.deepEqual(errors,[]);
    console.log('PASS shared recovery, pinned block identity and bounded retries');
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
