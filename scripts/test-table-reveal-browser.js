'use strict';
// Run against a disposable, network-enabled local preview with Raw Blocks off.
const assert=require('node:assert/strict');
const path=require('node:path');
const os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const base=new URL(process.argv[2]);
  assert.equal(base.hostname,'127.0.0.1');
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try {
    const page=await browser.newPage({baseURL:base.origin,viewport:{width:1440,height:900}});
    const errors=[],fetches=[];
    page.on('pageerror',error=>errors.push(error.message));
    page.on('request',r=>{if(r.url().endsWith('/api/v1/table/block/fetch'))fetches.push(r.postDataJSON());});
    await page.goto('/indexes#table');
    const height=Number(process.argv[3]||1);
    assert(Number.isInteger(height)&&height>=0&&height<30);
    const block=page.getByRole('button',{name:'Block '+height,exact:true});
    await block.waitFor();
    const initial=await (await page.request.get('/api/v1/table/block?height='+height)).json();
    assert.equal(initial.state,'missing_body');
    assert.equal(fetches.length,0);
    await block.click();
    await page.locator('[data-branch="headers"] > summary').click();
    await page.getByRole('table',{name:'Header',exact:true}).waitFor();
    assert.equal(fetches.length,0);
    await page.locator('[data-branch="transactions"] > summary').click();
    const tx=page.getByRole('table',{name:'Transactions',exact:true});
    await tx.or(page.getByRole('button',{name:'Retry',exact:true})).first().waitFor({timeout:95000});
    if(!await tx.isVisible())assert.fail(await page.locator('[data-branch="transactions"] > .index-browser-status').first().innerText());
    await tx.getByRole('button',{name:'Transaction 0',exact:true}).waitFor();
    assert.deepEqual(fetches,[{height,block_hash:initial.block_hash,formula_data:true}]);
    assert.equal(await page.getByText('Fetch block bytes').count(),0);
    assert.equal(await page.locator('[data-branch="transactions"] > .index-browser-status:visible,.table-saved-block:visible').count(),0);
    const cell=await block.boundingBox(),grid=await tx.boundingBox();
    assert(grid.x>cell.x && grid.y>cell.y);
    await block.click();
    await tx.waitFor({state:'hidden'});
    await block.click();
    await tx.waitFor();
    assert.equal(fetches.length,1);
    console.log('PASS automatic peer fetch, inline transactions, collapse and reuse',height);
    const expand=page.getByRole('button',{name:'Expand index tracks',exact:true});
    if(await expand.isVisible())await expand.click();
    const tracks=page.locator('.timeline-track[data-index]');
    const ids=await tracks.evaluateAll(nodes=>nodes.map(n=>n.dataset.index).sort());
    assert.deepEqual(ids,['block-height','blocks','headers']);
    for(const id of ids)await page.locator('.timeline-track[data-index="'+id+'"]').waitFor({timeout:4000});
    console.log('PASS visible timeline rows',ids);
    assert.deepEqual(errors,[]);
  } finally { await browser.close(); }
}
main().catch(e=>{console.error(e);process.exitCode=1;});
