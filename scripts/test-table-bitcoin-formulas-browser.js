'use strict';

// Run against a disposable Gateway preview with local blocks 0 and 1.
// node scripts/test-table-bitcoin-formulas-browser.js http://127.0.0.1:PORT
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const os=require('node:os');
const path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

const hashes=[
  '000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f',
  '00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048'
];
const hashSource='Block hash = REVERSE_BYTES(HASH256(header_hex))';
const customSource='My hash = REVERSE_BYTES(HASH256(header_hex))';

async function check(browser,origin,width){
  const context=await browser.newContext({baseURL:origin,viewport:{width,height:840}});
  const page=await context.newPage();
  page.setDefaultTimeout(25000);
  const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  const later=page.locator('#gateway-setup[open] #setup-close');
  await page.addLocatorHandler(later,()=>later.click());
  const ws=page.frameLocator('#indexes-module');
  const table=name=>ws.getByRole('table',{name,exact:true});
  const blocks=table('Blocks');
  const row=(grid,pos)=>grid.locator(':scope > tbody > tr[data-position="'+pos+'"]');
  const fx=blocks.locator(':scope > thead > tr > th[data-bitcoin-formula="block_hash"] button.sheet-fx');
  const input=ws.locator('#tf-expression');
  const recipe=ws.locator('#tf-recipe-editor');
  const exportRecipe=async()=>{
    await ws.locator('#tf-recipe').click();
    await recipe.locator('#tf-name').fill('Bitcoin checks');
    const download=page.waitForEvent('download');
    await recipe.locator('#tf-export').click();
    const packet=JSON.parse(await fs.readFile(await (await download).path(),'utf8'));
    assert.equal(packet.recipe.name,'Bitcoin checks');
    return packet;
  };
  const checkHashes=async custom=>{
    for(const [height,hash] of hashes.entries()){
      const block=row(blocks,height);
      const cell=block.locator(':scope > td[data-bitcoin-formula="block_hash"][data-formula-check="match"]');
      await cell.filter({hasText:hash}).waitFor({state:'attached'});
      if(custom){
        const copy=block.locator(':scope > td[data-formula="My hash"]');
        await copy.filter({hasText:hash}).waitFor();
        assert.equal((await copy.innerText()).trim(),hash);
      }
      assert.equal(await block.locator(':scope > td[data-formula]').count(),custom?1:0,
        'Bitcoin checks belong in the original cells, only custom fields get another column');
    }
  };
  // Nested tables share ancestors. Only compare a sheet's own header and data row.
  const checkRow=async(name,pos,count)=>{
    const grid=table(name);
    const fields=grid.locator(':scope > thead > tr > th[data-bitcoin-formula]');
    await fields.first().waitFor({state:'attached'});
    const keys=await fields.evaluateAll(list=>list.map(th=>th.dataset.bitcoinFormula));
    assert.equal(new Set(keys).size,count,name+' formula coverage');
    const cells=row(grid,pos).locator(':scope > td[data-bitcoin-formula]');
    await cells.first().waitFor({state:'attached'});
    await row(grid,pos).locator(':scope > td[data-formula-check="match"]').first().waitFor({state:'attached'});
    const checks=await cells.evaluateAll(list=>list.map(td=>[td.dataset.bitcoinFormula,td.dataset.formulaCheck]));
    assert.deepEqual(checks.map(([key])=>key),keys,name+' row '+pos+' missing formula cells');
    for(const [key,state] of checks){
      // OP_CHECKSIG has no pushed payload. The two missing offsets/sizes are deliberate.
      if(name==='Script tokens'&&pos===1&&['data_length','data_offset'].includes(key)&&state==='unavailable')continue;
      assert.equal(state,'match',name+' row '+pos+' / '+key);
    }
    assert.equal(await row(grid,pos).locator(':scope > td[data-formula]').count(),0,name+' duplicated a Bitcoin field');
  };
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await blocks.getByRole('button',{name:'Block 1',exact:true}).waitFor();
    await fx.click();
    assert.equal(await ws.locator('#tf-scope').inputValue(),'blocks');
    assert.equal(await input.inputValue(),hashSource);
    await ws.locator('#tf-apply').click();
    await checkHashes(false);
    const single=await exportRecipe();
    assert.deepEqual(single.recipe.formulas.map(({scope,source})=>[scope,source]),[['blocks',hashSource]]);

    // Adding the set after a single pin must not duplicate the pinned formula.
    await ws.locator('#tf-recipe').click();
    await recipe.locator('#tf-add-bitcoin').click();
    await recipe.waitFor({state:'hidden'});
    await checkHashes(false);
    const all=await exportRecipe();
    const formulas=all.recipe.formulas;
    assert.equal(formulas.length,31,'All Bitcoin formulas must be included exactly once');
    assert.equal(formulas.filter(f=>f.scope==='blocks'&&f.source===hashSource).length,1);
    assert.deepEqual([...new Set(formulas.map(f=>f.scope))].sort(),
      ['blocks','inputs','outputs','script','transactions','witnesses']);

    // Rename a copy, then replace the workbook with the unmodified export.
    await fx.click();
    await input.fill(customSource);
    await ws.locator('#tf-apply').click();
    await checkHashes(true);
    await page.reload({waitUntil:'domcontentloaded'});
    await checkHashes(true);
    await ws.locator('#tf-recipe').click();
    await recipe.locator('#tf-file').setInputFiles({
      name:'bitcoin.table.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(all))
    });
    await recipe.locator('#tf-confirm-import').click();
    await recipe.waitFor({state:'hidden'});
    await checkHashes(false);
    await page.reload({waitUntil:'domcontentloaded'});
    await checkHashes(false);
    assert.deepEqual((await exportRecipe()).recipe,all.recipe);

    // Full bodies in the local source directory enter the verified cache only on open.
    for (const pos of [1,0]){
      const open=blocks.getByRole('button',{name:'Block '+pos,exact:true});
      await open.click();
      await row(blocks,pos).locator(':scope > td[data-bitcoin-formula="length"][data-formula-check="match"]').waitFor({state:'attached'});
      await checkRow('Blocks',pos,8);
      if(pos)await open.click();
    }
    await checkRow('Transactions',0,7);
    await ws.getByRole('button',{name:'Transaction 0',exact:true}).click();
    await checkRow('Inputs',0,3);
    await checkRow('Outputs',0,3);
    await row(table('Outputs'),0).locator('.index-browser-disclosure').click();
    await checkRow('Script tokens',0,6);
    await checkRow('Script tokens',1,6);
    assert.equal(await ws.locator('td[data-formula-check="mismatch"], td[data-formula-check="error"]').count(),0);
    assert.deepEqual(errors,[]);
    console.log('PASS Bitcoin formulas at '+width+'px: '+formulas.length+' checks, pin, edit, export/import, reload, blocks 0–1, genesis transaction, inputs, outputs and script');
  }catch(error){
    console.error({width,errors,status:await ws.locator('#tf-status').textContent({timeout:1000}).catch(()=>null),
      alerts:await ws.locator('.tf-dialog [role=alert]').allTextContents()});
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
