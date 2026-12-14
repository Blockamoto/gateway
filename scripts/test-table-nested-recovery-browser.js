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
    await page.route('http://127.0.0.1/',route=>route.fulfill({contentType:'text/html',body:'<section><main></main></section>'}));
    await page.goto('http://127.0.0.1/');
    for(const file of ['bitcoin-sheet.js','table-fields.js','index-browser.js'])await page.addScriptTag({path:path.join(__dirname,'../ui/shell',file)});
    const block={height:0,block_hash:'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f'};
    await page.evaluate(block=>{
      const ready={...block,state:'ready',storage:'temporary',header:{offset:0,length:80},transaction_count:31};
      const counts={inputs:0,outputs:0};
      window.legacyCalls=[];
      window.posts=[];
      window.pending=[];
      window.delayChildren=true;
      // Start both independent requests before simulating a shared eviction.
      let release,outputStarted;
      const paired=new Promise(resolve=>{outputStarted=resolve;});
      const recovered=new Promise(resolve=>{release=resolve;});
      window.fetch=async(url,options)=>{
        const {pathname,searchParams}=new URL(url,'https://example.invalid');
        const view=searchParams.get('view');
        if(['/recipe-tracks','/result','/saved','/saved-blocks'].some(path=>pathname.endsWith(path))){
          legacyCalls.push(pathname);throw Error('Unexpected legacy request');
        }
        if(pathname.endsWith('/blocks')&&window.blockPages){
          const offset=Number(searchParams.get('offset'));
          blockPages.push(offset);
          if(window.shrunk)return Response.json({rows:offset?[]:[block],total:1});
          if(window.failPage&&offset===30)return Response.json({error:'Blocks page failed'},{status:503});
          const rows=Array.from({length:offset?1:30},(_,i)=>({height:offset+i,block_hash:(offset+i+1).toString(16).padStart(64,'0')}));
          return Response.json({rows,total:31});
        }
        if(pathname.endsWith('/blocks'))return Response.json({rows:[block],total:1});
        if(pathname.endsWith('/fetch')){
          posts.push(JSON.parse(options.body));
          setTimeout(release,10);
          return Response.json(ready);
        }
        if(!view)return Response.json(ready);
        if(view==='transactions'){
          const offset=Number(searchParams.get('offset'));
          if(window.pagingAttempts){
            pagingAttempts.push(offset);
            if(window.holdPage)await new Promise(resolve=>window.finishPage=resolve);
            if(pagingAttempts.length===1)return Response.json({error:'Temporary page failure'},{status:503});
          }
          const rows=Array.from({length:offset?1:30},(_,i)=>({tx_index:offset+i,txid:(offset+i+1).toString(16).padStart(64,'0')}));
          return Response.json({...ready,rows,total:31});
        }
        if(window.delayChildren){
          // Deliberately return late even when the browser has aborted the GET.
          await new Promise(resolve=>pending.push({resolve,signal:options.signal}));
          return Response.json({...block,state:'missing_body'});
        }
        if(++counts[view]===1){
          // Outputs return after the inputs have already completed their recovery.
          if(view==='inputs')await paired;
          if(view==='outputs'){outputStarted();await recovered;}
          return Response.json({...block,state:'missing_body'});
        }
        if(window.changed)return Response.json({...block,block_hash:'2'.repeat(64),state:'missing_body'});
        if(window.evicted)return Response.json({...block,state:'missing_body'});
        return Response.json({...ready,rows:[view==='inputs'?{input_index:0}:{output_index:0}],total:1});
      };
      const bitcoin=document.querySelector('main');
      window.table=GatewayIndexBrowser.mount({document,root:bitcoin,sparsePolicy:()=>false});
      GatewayTableFields.mountToolbar({panel:bitcoin.parentNode,bitcoin});
      table.activate();
    },block);
    const button=name=>page.getByRole('button',{name,exact:true});
    await button('Block 0').waitFor();
    const refresh=()=>page.locator('[data-sheet-kind=blocks]').evaluate(node=>node.gatewaySheet.refresh());
    await page.evaluate(()=>{window.blockPages=[];window.failPage=true});
    await refresh();
    await button('Next Blocks').click();
    await page.getByText('Blocks page failed',{exact:true}).waitFor();
    await refresh();
    const attempts=await page.evaluate(()=>blockPages);
    console.log('Blocks offsets on failed page and refresh',attempts);
    assert.deepEqual(attempts,[0,30,30]);
    const retryBlocks=button('Retry Blocks');
    assert(await retryBlocks.isVisible());
    await page.evaluate(()=>{window.failPage=false});
    await retryBlocks.tap();await button('Block 30').waitFor();
    assert(await retryBlocks.isHidden());
    await button('Previous Blocks').click();await button('Block 0').waitFor();
    await page.evaluate(()=>{window.failPage=true});
    await button('Next Blocks').click();await retryBlocks.waitFor();
    await retryBlocks.focus();
    await page.evaluate(()=>{window.failPage=false});
    await refresh();await button('Block 30').waitFor();
    assert(await retryBlocks.isHidden());
    assert(await button('Previous Blocks').evaluate(node=>document.activeElement===node));
    await button('Previous Blocks').click();await button('Block 0').waitFor();
    await page.evaluate(()=>{window.shrunk=true;window.blockPages=[]});
    await button('Next Blocks').focus();await page.keyboard.press('Enter');
    await page.waitForFunction(()=>blockPages.length>0&&!document.querySelector('.sheet-listing > .sheet-footer .sheet-page-status').textContent.includes('Loading'));
    const afterShrink=await page.evaluate(()=>blockPages);
    console.log('Requested offsets after the page disappeared',afterShrink);
    assert.deepEqual(afterShrink,[30,0]);
    await button('Block 0').waitFor();
    assert(await button('Next Blocks').isDisabled());
    assert(await button('Previous Blocks').isDisabled());
    assert(await button('Sort Blocks by Height').evaluate(node=>document.activeElement===node));
    await page.evaluate(()=>{window.blockPages=null});
    await refresh();
    await button('Block 0').waitFor();
    await button('Sort Blocks by Height').click();
    const openBranch=kind=>page.locator('details.sheet-branch[data-branch="'+kind+'"]:visible:not([open]) > summary').last().click();
    const openChildren=async()=>{await openBranch('inputs');await openBranch('outputs');};
    await button('Block 0').click();
    await openBranch('headers');
    await openBranch('transactions');
    await button('Fields').click();
    const chooser=page.getByRole('dialog',{name:'Table fields'});
    await chooser.getByRole('searchbox').fill('header version');
    const version=chooser.locator('label[data-choice^="header version "] input');
    await version.uncheck();
    await button('Sort Blocks by Version').waitFor({state:'hidden'});
    await page.setViewportSize({width:320,height:640});
    await version.check();
    await button('Sort Blocks by Version').waitFor();
    await button('Close').click();
    assert.equal(await page.locator('[data-recipe-column],.table-source-switch,.table-field-draft').count(),0);
    await page.setViewportSize({width:1280,height:720});
    const tx=button('Transaction 0');
    await tx.tap();
    await openChildren();
    await page.waitForFunction(()=>pending.length===2);
    await tx.focus();await page.keyboard.press('Enter');
    assert.equal(await tx.getAttribute('aria-expanded'),'false');
    await page.evaluate(async()=>{
      window.delayChildren=false;
      pending.forEach(item=>item.resolve());
      await new Promise(resolve=>setTimeout(resolve,0));
    });
    assert.deepEqual(await page.evaluate(()=>posts),[],'Collapsed transaction requested a block');
    assert(await page.evaluate(()=>pending.every(item=>item.signal.aborted)));
    await page.evaluate(()=>{window.delayChildren=true;window.pending=[];});
    await tx.click();
    await openChildren();
    await page.waitForFunction(()=>pending.length===2);
    await page.evaluate(()=>{window.pagingAttempts=[]});
    await button('Next Transactions').focus();await page.keyboard.press('Enter');
    await page.getByText('Temporary page failure',{exact:true}).waitFor();
    const retry=button('Retry Transactions');
    assert(await retry.isVisible(),'Failed page has no direct retry');
    assert(await retry.evaluate(node=>document.activeElement===node));
    assert(await page.evaluate(()=>pending.every(item=>item.signal.aborted)));
    await page.keyboard.press('Enter');
    await button('Transaction 30').waitFor();
    assert.deepEqual(await page.evaluate(()=>pagingAttempts),[30,30]);
    assert(await retry.isHidden());
    assert(await button('Previous Transactions').evaluate(node=>document.activeElement===node));
    await page.evaluate(()=>{pending.forEach(item=>item.resolve());window.pending=[];});
    await button('Previous Transactions').click();
    assert.deepEqual(await page.evaluate(()=>posts),[],'Previous page requested a block');
    await tx.waitFor();
    await page.evaluate(()=>{window.holdPage=true});
    await button('Next Transactions').focus();await page.keyboard.press('Enter');
    await page.waitForFunction(()=>!!window.finishPage);
    const other=button('Block 0');
    await other.focus();
    await page.evaluate(()=>{window.holdPage=false;window.finishPage()});
    await button('Transaction 30').waitFor();
    assert(await other.evaluate(node=>document.activeElement===node),'A late page must not steal moved focus');
    await button('Previous Transactions').tap();
    await tx.waitFor();
    await tx.click();
    await openChildren();
    await page.waitForFunction(()=>pending.length===2);
    await button('Block 0').click();
    await page.evaluate(async()=>{
      pending.forEach(item=>item.resolve());
      await new Promise(resolve=>setTimeout(resolve,0));
    });
    assert.deepEqual(await page.evaluate(()=>posts),[],'Collapsed block requested a recovery');
    await page.evaluate(()=>{window.delayChildren=false;});
    await button('Block 0').click();
    await page.getByText('Block bytes unavailable. Select Retry to check again.',{exact:true}).first().waitFor();
    await tx.click();
    await tx.click();
    await openChildren();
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
    await page.getByText('Block bytes unavailable. Select Retry to check again.',{exact:true}).waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block,block]);
    await page.evaluate(()=>{window.evicted=false;window.delayChildren=true;window.pending=[];});
    await button('Transaction 1').click();
    await openChildren();
    await button('Transaction 2').click();
    await openChildren();
    await page.waitForFunction(()=>pending.length===4);
    await button('Transaction 1').click();
    assert.deepEqual(await page.evaluate(()=>pending.map(item=>item.signal.aborted)),[true,true,false,false]);
    await page.evaluate(()=>{window.delayChildren=false;pending.forEach(item=>item.resolve());});
    await button('Input 0 · transaction 2').waitFor();
    await button('Output 0 · transaction 2').waitFor();
    assert.deepEqual(await page.evaluate(()=>posts),[block,block,block]);
    await page.evaluate(()=>{table.suspend();table.activate()});
    await button('Input 0 · transaction 2').waitFor();
    assert.deepEqual(await page.evaluate(()=>legacyCalls),[]);
    assert.deepEqual(errors,[]);
    console.log('PASS collapse, pagination, visible sibling recovery, pinned block identity and bounded retries');
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
