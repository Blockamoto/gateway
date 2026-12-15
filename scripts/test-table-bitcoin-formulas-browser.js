'use strict';

// Run against a disposable Gateway preview with local blocks 0 and 1.
// node scripts/test-table-bitcoin-formulas-browser.js http://127.0.0.1:PORT
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {chromium}=require('playwright');

const hashes=[
  '000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f',
  '00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048'
];
const hashSource='Block hash = REVERSE_BYTES(HASH256(header_hex))';
const customSource='My hash = REVERSE_BYTES(HASH256(header_hex))';

// Only the order of groups and the order of identifiers is fixed here.
// Raw fields can follow the wire format within the second group.
const layout={
  blocks:[['height','block_hash'],['transaction_count']],
  headers:[['header_id'],['version','previous_hash','merkle_root','timestamp','bits','nonce']],
  transactions:[['tx_index','txid'],['version','marker','flag','input_count','output_count','locktime']],
  inputs:[['input_index'],['prev_txid','prev_vout','sequence','script_sig','item_count']],
  outputs:[['output_index'],['value_sats','script_pubkey']],
  witnesses:[['item_index'],['data','item_count']],
  script:[['token_index','opcode'],['token_bytes','data']]
};
function checkLayout(scope,keys){
  const [ids,raw]=layout[scope];
  assert.deepEqual(keys.slice(0,ids.length),ids,scope+' identifiers must come first');
  assert.deepEqual(keys.slice(ids.length,ids.length+raw.length).sort(),[...raw].sort(),
    scope+' raw fields must precede all measurements and calculations');
  if(scope==='transactions')assert(keys.indexOf('wtxid')>=ids.length+raw.length,
    'Witness transaction ID belongs with the computed fields');
}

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
  const checkHeaders=async grid=>{
    const {scope,keys}=await grid.evaluate(node=>{
      const sheet=window.GatewayBitcoinSheet,scope=node.closest('[data-sheet-kind]').dataset.sheetKind;
      const keys=Array.from(node.tHead.rows[0].cells,th=>{
        if(th.dataset.formula)return th.dataset.formula;
        const label=th.querySelector('button[aria-label^="Sort "]')?.getAttribute('aria-label');
        if(scope==='headers'&&th.cellIndex===0&&label==='Sort Blocks by Header ID')return th.dataset.field;
        return sheet.grids[scope].find(k=>label==='Sort '+sheet.titles[scope==='headers'?'blocks':scope]+' by '+sheet.display(k));
      });
      return {scope,keys};
    });
    assert(!keys.includes(undefined)&&!keys.includes(null),scope+' missing a sort control');
    checkLayout(scope,keys);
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
  const checkRow=async(name,pos,count,offset)=>{
    const grid=table(name);
    const fields=grid.locator(':scope > thead > tr > th[data-bitcoin-formula]');
    await fields.first().waitFor({state:'attached'});
    await checkHeaders(grid);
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
    const offsetCell=row(grid,pos).locator(':scope > td[data-bitcoin-formula="'+(name==='Header'?'header_offset':'offset')+'"]');
    assert.equal((await offsetCell.innerText()).trim(),String(offset),name+' row '+pos+' absolute offset in block');
    assert.equal(await row(grid,pos).locator(':scope > td[data-formula]').count(),0,name+' duplicated a Bitcoin field');
  };
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await blocks.getByRole('button',{name:'Block 1',exact:true}).waitFor();
    // Include the witness layout even when the two sample blocks predate witness data.
    const catalogue=await blocks.evaluate(()=>window.GatewayBitcoinSheet.grids);
    for(const scope of Object.keys(layout)){
      checkLayout(scope,catalogue[scope]);
    }
    const height=blocks.locator(':scope > thead > tr > th[data-bitcoin-formula="height"]');
    await height.locator('button.sheet-fx').click();
    assert.equal(await input.inputValue(),'Block height = POSITION()');
    assert.equal(await height.getAttribute('aria-sort'),'ascending','Inspecting the title must not sort');
    const tableURL=page.url();
    await row(blocks,1).locator(':scope > td[data-bitcoin-formula="block_hash"] .sheet-hex').click();
    assert.equal(await input.inputValue(),hashSource,'Inspect a derived value by clicking its cell');
    assert.equal((await fx.innerText()).trim(),'Block hash');
    assert.equal(page.url(),tableURL,'Inspecting a hash should leave Table selected');
    await input.fill('Unfinished check = POSITION() +');
    await height.locator('button.sheet-fx').click();
    assert.equal(await input.inputValue(),'Unfinished check = POSITION() +','Inspecting another column preserves a draft');
    await input.press('Escape');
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
    assert.equal(formulas.length,45,'All Bitcoin formulas must be included exactly once');
    const transactionOffset=formulas.find(f=>f.scope==='transactions'&&f.source.startsWith('Transaction offset = '));
    assert.match(transactionOffset?.source,/SUM_BEFORE\(length\)/,'Export the original-order sum with the transaction formula');
    assert.deepEqual(formulas.filter(f=>f.source.endsWith(' = POSITION()')).map(f=>f.scope).sort(),
      Object.keys(layout).filter(k=>k!=='headers').sort(),'One position formula per level. The header shares its block identity.');
    assert.equal(formulas.filter(f=>f.scope==='blocks'&&f.source===hashSource).length,1);
    assert.deepEqual([...new Set(formulas.map(f=>f.scope))].sort(),
      ['blocks','inputs','outputs','script','transactions','witnesses']);

    // Rename a copy, then replace the workbook with the unmodified export.
    await fx.click();
    await input.fill(customSource);
    await ws.locator('#tf-apply').click();
    await ws.locator('#tf-rename').click();
    await checkHashes(true);
    await checkHeaders(blocks);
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

    // Older workbooks may be opened as definitions. Importing an unmodified
    // stock workbook must not turn its seven former widths into extra columns.
    const previous=require('../testdata/table-legacy-45-fields.json');
    const key='gateway.table.workbook.v1';
    const setPacket=packet=>page.evaluate(([k,p])=>localStorage.setItem(k,JSON.stringify(p)),[key,packet]);
    const readPacket=()=>page.evaluate(k=>JSON.parse(localStorage.getItem(k)),key);
    await setPacket(previous);
    await page.reload({waitUntil:'domcontentloaded'});
    await ws.locator('#tf-status').filter({hasText:'Updated 7 standard formulas'}).waitFor();
    await checkHashes(false);
    assert.deepEqual(await readPacket(),previous,'Opening an old autosave does not overwrite it');
    const upgraded=await exportRecipe();
    // Keep the older recipe's field order. In the UI test above Block hash
    // was pinned before Block height, whereas the sample leads with height.
    assert.deepEqual(upgraded.recipe.formulas,require('../docs/examples/bitcoin-fields.table.json').recipe.formulas);
    assert.equal(upgraded.fingerprint,all.fingerprint);
    assert.notEqual(upgraded.fingerprint,previous.fingerprint);
    const inputFile=packet=>recipe.locator('#tf-file').setInputFiles({
      name:'previous.table.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(packet))
    });
    await ws.locator('#tf-recipe').click();
    const changed=structuredClone(previous);
    changed.recipe.formulas[1].source='Block hash = SHA256(header_hex)';
    await inputFile(changed);
    await recipe.getByRole('alert').filter({hasText:'fingerprint has changed'}).waitFor();
    assert(await recipe.locator('#tf-confirm-import').isHidden());
    assert.deepEqual(await readPacket(),upgraded);
    await inputFile(previous);
    await recipe.getByRole('alert').filter({hasText:'Updated 7 standard formulas'}).waitFor();
    await recipe.locator('#tf-confirm-import').click();
    await recipe.waitFor({state:'hidden'});
    assert.equal((await readPacket()).fingerprint,all.fingerprint);
    await checkHashes(false);

    // Upgrade only unchanged shipped chains. If the user edited the upstream
    // test for a final transaction, it is unsafe to discard the other guards.
    const blockTotals=require('../examples/table-index-chain.json').formulas.filter(f=>
      /^Block (stripped bytes|weight|virtual bytes) =/.test(f.source));
    assert.equal(blockTotals.length,3);
    const original=blockTotals.map((f,i)=>i?{...f,source:f.source.replace(' = ',
      ' = IF(POSITION() + 1 = parent_block.transaction_count, ')+', null)'}:f);
    const oldPackage=formulas=>input.evaluate((_,{formulas,format,runtime,expressions})=>{
      const recipe={name:'Earlier totals',functions:['Add(x) = SUM(x, 1)'],descriptions:['Adds one'],formulas};
      const {fingerprint,functions:dependencies}=window.GatewayExpressions.legacyIdentity(recipe);
      const data={format,runtime,expressions,recipe,fingerprint,dependencies};
      return {...data,packageHash:window.GatewayExpressions.packageDigest(data)};
    },{...previous,formulas});
    const oldTotals=await oldPackage(original);
    const damaged=structuredClone(oldTotals);
    damaged.recipe.descriptions[0]='Changed after export';
    await ws.locator('#tf-recipe').click();
    await inputFile(damaged);
    await recipe.getByRole('alert').filter({hasText:'package has changed'}).waitFor();
    assert(await recipe.locator('#tf-confirm-import').isHidden());
    await inputFile(oldTotals);
    await recipe.getByRole('alert').filter({hasText:'Updated 2 standard formulas'}).waitFor();
    await recipe.locator('#tf-confirm-import').click();
    const totalsNow=await readPacket();
    assert.deepEqual(totalsNow.recipe.formulas,blockTotals);
    assert.deepEqual(totalsNow.recipe.descriptions,oldTotals.recipe.descriptions);
    assert.notEqual(totalsNow.packageHash,oldTotals.packageHash);
    const edited=structuredClone(original);
    edited[0].source=edited[0].source.replace('POSITION() + 1','POSITION() + 2');
    await ws.locator('#tf-recipe').click();
    await inputFile(await oldPackage(edited));
    await recipe.locator('#tf-confirm-import').click();
    assert.deepEqual((await readPacket()).recipe.formulas,edited);
    await ws.locator('#tf-recipe').click();
    await inputFile(all);
    await recipe.locator('#tf-confirm-import').click();
    await checkHashes(false);

    await ws.locator('#tf-field-menu').click();
    const chooser=ws.locator('.sheet-field-chooser');
    await chooser.getByRole('button',{name:'Show all Bitcoin columns'}).click();
    await chooser.getByRole('button',{name:'Close',exact:true}).click();

    // Full bodies in the local source directory enter the verified cache only on open.
    const openBranch=kind=>ws.locator('details.sheet-branch[data-branch="'+kind+'"] > summary:visible').last().click();
    for (const pos of [1,0]){
      const open=blocks.getByRole('button',{name:'Block '+pos,exact:true});
      await open.click();
      await openBranch('headers');
      await openBranch('transactions');
      await row(blocks,pos).locator(':scope > td[data-bitcoin-formula="length"][data-formula-check="match"]').waitFor({state:'attached'});
      await checkRow('Blocks',pos,9,0);
      await checkRow('Header',pos,3,0);
      if(pos)await open.click();
    }
    // Genesis has an 80-byte header and a one-byte count. Inspect the
    // restored formula from its cell, independently of the parser's value.
    await checkRow('Transactions',0,9,81);
    await row(table('Transactions'),0).locator(':scope > td[data-bitcoin-formula="offset"]').click();
    assert.equal(await input.inputValue(),transactionOffset.source);
    assert.equal(await ws.locator('#tf-scope').inputValue(),'transactions');
    await ws.getByRole('button',{name:'Transaction 0',exact:true}).click();
    await openBranch('inputs');
    await openBranch('outputs');
    await checkRow('Inputs',0,5,86);
    await checkRow('Outputs',0,5,205);
    await row(table('Outputs'),0).locator('.index-browser-disclosure').click();
    await openBranch('script');
    await checkRow('Script tokens',0,8,214);
    await checkRow('Script tokens',1,8,280);
    const tokens=table('Script tokens');
    await tokens.getByRole('button',{name:'Sort Script tokens by Token',exact:true}).click();
    await tokens.locator(':scope > tbody > tr[data-position="1"]:first-child').waitFor();
    await checkRow('Script tokens',1,8,280);
    await row(tokens,1).locator(':scope > td[data-bitcoin-formula="token_index"]').click();
    assert.equal(await input.inputValue(),'Instruction index = POSITION()');
    assert.equal(await ws.locator('#tf-scope').inputValue(),'script');
    assert.equal(await ws.locator('td[data-formula-check="mismatch"], td[data-formula-check="error"]').count(),0);
    assert.deepEqual(errors,[]);
    console.log('PASS Bitcoin formulas at '+width+'px: '+formulas.length+' checks, column order, inspection, sort, pin, edit, export/import, reload, blocks 0–1, genesis transaction, inputs, outputs and script');
  }catch(error){
    console.error({width,errors,status:await ws.locator('#tf-status').textContent({timeout:1000}).catch(()=>null),
      alerts:await ws.locator('.tf-dialog [role=alert]').allTextContents()});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const url=new URL(process.argv[2]);
  assert.equal(url.hostname,'127.0.0.1');
  const browser=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER||undefined,headless:true});
  try{for(const width of [1360,390])await check(browser,url.origin,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
