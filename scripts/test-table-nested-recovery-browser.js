'use strict';
// Reproduce eviction without a live peer or a Gateway profile.
const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage();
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
        if(pathname.endsWith('/saved'))return Response.json({...block,rows:[],coverage:[],total:0});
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
    await button('Transaction 0').click();
    await button('Input 0 · transaction 0').waitFor();
    await button('Output 0 · transaction 0').waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block]);
    await page.evaluate(()=>{window.changed=true;});
    await button('Apply Outputs').click();
    await page.getByText('The selected block changed. Refresh the table.',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block]);
    await page.evaluate(()=>{window.changed=false;window.evicted=true;});
    await button('Apply Inputs').click();
    await page.getByText('Block bytes unavailable. Select Apply to retry.',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block,block]);
    assert.deepEqual(errors,[]);
    console.log('PASS shared recovery, pinned block identity and bounded retries');
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
