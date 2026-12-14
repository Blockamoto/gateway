'use strict';

// Run against a disposable Gateway preview with blocks 0 and 1 available.
// node scripts/test-table-formulas-browser.js http://127.0.0.1:PORT
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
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
  const blocks=ws.getByRole('table',{name:'Blocks',exact:true});
  const field=ws.locator('#tf-expression');
  const status=ws.locator('#tf-status');
  const fn=ws.locator('#tf-function-editor');
  const recipe=ws.locator('#tf-recipe-editor');
  const define=async source=>{
    await ws.locator('#tf-functions').click();
    await ws.locator('#tf-definition').fill(source);
    await ws.locator('#tf-function-description').fill(source.includes('DOUBLE')?'Double an exact integer.':'Add one.');
    await ws.locator('#tf-save-function').click();
    await fn.waitFor({state:'hidden'});
  };
  const load=async data=>{
    await ws.locator('#tf-file').setInputFiles({
      name:'example.table.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(data))
    });
  };
  const apply=async(source,scope='blocks')=>{
    await ws.locator('#tf-field-menu').click();await ws.locator('#tf-new').click();
    await ws.locator('#tf-scope').selectOption(scope);
    await field.fill(source);
    await field.press('Enter');
  };
  const header=name=>blocks.locator('th[data-formula="'+name+'"]');
  const column=async(name,expected)=>{
    await header(name).waitFor();
    assert.equal(await header(name).count(),1,'Exactly one '+name+' header');
    for(const [height,value] of expected.entries()){
      const cell=blocks.locator(':scope > tbody > tr[data-position="'+height+'"] > td[data-formula="'+name+'"]');
      await cell.filter({hasText:new RegExp('^\\s*'+value+'\\s*$')}).waitFor();
      assert.equal((await cell.innerText()).trim(),String(value),name+' at block '+height);
    }
  };
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    const js='/** Twice the amount. */\n// Input in satoshis.\nfunction DOUBLE(x) { return x * 2n; }';
    await define(js);
    await define('PLUS_ONE(x) = x + 1');
    await blocks.getByRole('button',{name:'Block 1',exact:true}).waitFor();
    assert.equal(await ws.getByRole('tab',{name:'Alchemy',exact:true}).count(),0);
    await ws.locator('#tf-expand').click();
    await ws.locator('#tf-long').fill('Double height =\nDOUBLE(height)');
    await ws.locator('#tf-confirm-field').click();
    await column('Double height',[0,2]);
    await apply('Next = PLUS_ONE([Double height])');
    await column('Next',[1,3]);

    // Clicking a custom value reopens that calculation, even after the raw fields.
    const doubleCell=blocks.locator(':scope > tbody > tr[data-position="1"] > td[data-formula="Double height"]');
    await doubleCell.click();
    assert.match(await field.inputValue(),/DOUBLE\(height\)/);
    assert.equal(await doubleCell.evaluate(td=>td.cellIndex),await header('Double height').evaluate(th=>th.cellIndex));
    assert.equal(await header('Double height').evaluate(th=>th.cellIndex),3,'Custom block fields follow height, hash and transaction count');

    // Editing the dependency should update both columns without adding another.
    await header('Double height').click();
    assert.match(await field.inputValue(),/DOUBLE\(height\)/);
    await field.fill('Double height = DOUBLE(height) + 10');
    await ws.locator('#tf-apply').click();
    await column('Double height',[10,12]);
    await column('Next',[11,13]);
    await header('Next').click();
    await field.fill('Next = DOUBLE(');
    await field.press('Enter');
    await ws.locator('#tf-status[data-error]').waitFor();
    assert((await status.textContent()).trim(),'Invalid expression must explain the error');
    await column('Next',[11,13]);

    await page.reload({waitUntil:'domcontentloaded'});
    await blocks.getByRole('button',{name:'Block 1',exact:true}).waitFor();
    await column('Double height',[10,12]);
    await column('Next',[11,13]);
    await apply('Double source order = DOUBLE(POSITION())');
    await column('Double source order',[0,2]);
    await apply('Genesis height = [block.0.height]');
    await column('Genesis height',[0,0]);

    // Export a real browser download, then change the current workbook. Import
    // must check dependencies and ask before replacing the user's changes.
    await ws.locator('#tf-recipe').click();
    await ws.locator('#tf-name').fill('Example');
    const downloaded=page.waitForEvent('download');
    await ws.locator('#tf-export').click();
    const packet=JSON.parse(await fs.readFile(await (await downloaded).path(),'utf8'));
    assert.equal(packet.recipe.name,'Example');
    assert.equal(packet.dependencies.length,2);
    assert.equal(packet.recipe.functions[0],js);
    assert.equal(packet.dependencies.find(d=>d.name==='DOUBLE').sourceHash,
      require('node:crypto').createHash('sha256').update(js).digest('hex'));
    assert.deepEqual(packet.recipe.descriptions,['Double an exact integer.','Add one.']);
    assert.match(packet.packageHash,/^[0-9a-f]{64}$/);
    await header('Genesis height').click();
    await ws.locator('#tf-remove').click();
    await header('Genesis height').waitFor({state:'detached'});
    await ws.locator('#tf-recipe').click();
    for(const damage of [
      copy=>copy.recipe.descriptions[0]='Changed outside the editor.',
      copy=>delete copy.packageHash,
      copy=>delete copy.recipe.descriptions,
      copy=>copy.recipe.functions[0]=copy.recipe.functions[0].replace('Twice','Double'),
      copy=>copy.recipe.functions.pop(),
      copy=>copy.recipe.functions[0]=copy.recipe.functions[0].replace('2n','3n')
    ]){
      const bad=structuredClone(packet);
      damage(bad);
      await load(bad);
      await recipe.locator('[role=alert][data-error]').waitFor();
      assert.equal(await ws.locator('#tf-confirm-import').isVisible(),false);
      await column('Next',[11,13]);
    }
    await load(packet);
    await ws.locator('#tf-confirm-import').waitFor();
    assert.match(await recipe.locator('.tf-review pre').innerText(),/Double an exact integer/);
    assert.equal(await header('Genesis height').count(),0,'Review must leave workbook intact');
    await ws.locator('#tf-confirm-import').click();
    await column('Genesis height',[0,0]);
    await column('Double source order',[0,2]);
    await column('Next',[11,13]);
    await blocks.getByRole('button',{name:'Block 0',exact:true}).click();
    const openBranch=kind=>ws.locator('details.sheet-branch[data-branch="'+kind+'"] > summary:visible').last().click();
    await openBranch('transactions');
    await ws.getByRole('button',{name:'Transaction 0',exact:true}).click();
    await openBranch('outputs');
    const outputs=ws.getByRole('table',{name:'Outputs',exact:true});
    await outputs.waitFor();
    await apply('Value BTC = FORMAT_DECIMAL(value_sats, 8)','outputs');
    const amount=outputs.locator('td[data-formula="Value BTC"]');
    await amount.filter({hasText:'50.00000000'}).waitFor();
    assert.equal((await amount.innerText()).trim(),'50.00000000');
    assert(await amount.evaluate(td=>td.cellIndex>=3),'Output formulas follow the index, amount and locking script');
    assert.equal(await blocks.locator(':scope > thead > tr > th[data-formula="Value BTC"]').count(),0);
    await apply('Position = parent_tx.tx_index + parent_block.height + output_index','outputs');
    await outputs.locator('td[data-formula="Position"]').filter({hasText:/^0$/}).waitFor();
    await apply('Test = 1 / height');
    await blocks.locator('td[data-formula="Test"][data-error]').first().waitFor();
    await column('Next',[11,13]);
    await apply('Original = [block.0.tx.0.output.0.value_sats]');
    await column('Original',['5,000,000,000','5,000,000,000']);
    const expandOutput=outputs.locator('tbody .index-browser-disclosure').first();
    await expandOutput.evaluate(n=>n.scrollIntoView({block:'center',inline:'nearest'}));
    await expandOutput.click();
    await openBranch('script');
    await apply('Push size = IF(is_push, data_length, 0)','script');
    const pushes=ws.locator('td[data-formula="Push size"]');
    await pushes.filter({hasText:'65'}).first().waitFor();
    assert.deepEqual(await pushes.allTextContents(),['65','0']);
    await apply('Source order = POSITION()','script');
    const tokens=ws.getByRole('table',{name:'Script tokens',exact:true});
    // The Genesis public key push consumes its opcode and 65 bytes. The
    // following OP_CHECKSIG therefore has 66 preceding bytes, even if sorted first.
    await apply('Earlier bytes = SUM_BEFORE(length)','script');
    const earlier=tokens.locator('td[data-formula="Earlier bytes"]');
    await earlier.nth(1).filter({hasText:/^66$/}).waitFor();
    assert.deepEqual(await earlier.allTextContents(),['0','66']);
    await apply('Double earlier bytes = DOUBLE(SUM_BEFORE(length))','script');
    const doubled=tokens.locator('td[data-formula="Double earlier bytes"]');
    await doubled.nth(1).filter({hasText:/^132$/}).waitFor();
    assert.deepEqual(await doubled.allTextContents(),['0','132']);
    const sortTokens=tokens.getByRole('button',{name:'Sort Script tokens by Token',exact:true});
    // The nested grid can start beneath the sticky root pager on phone widths.
    await sortTokens.evaluate(n=>n.scrollIntoView({block:'center',inline:'nearest'}));
    await sortTokens.click();
    await tokens.locator(':scope > tbody > tr[data-position="1"]:first-child > td[data-formula="Source order"]').filter({hasText:/^1$/}).waitFor();
    assert.deepEqual(await tokens.locator('td[data-formula="Source order"]').allTextContents(),['1','0'],
      'Original instruction positions must survive reversing the view');
    assert.deepEqual(await earlier.allTextContents(),['66','0'],'Sort must not change the preceding byte sums');
    assert.deepEqual(await doubled.allTextContents(),['132','0'],'JavaScript helpers receive the same source-order sums');
    const overlaps=await ws.locator('.tf-tools').evaluate(row=>{
      const items=Array.from(row.children).map(el=>el.getBoundingClientRect()).filter(b=>b.width>0);
      return items.some((a,i)=>items.slice(i+1).some(b=>a.left<b.right&&a.right>b.left&&a.top<b.bottom&&a.bottom>b.top));
    });
    assert.equal(overlaps,false,'Formula controls must fit beside the transaction viewer');
    assert.deepEqual(errors,[]);
    console.log('PASS Table at '+width+'px: JavaScript, expressions, dependency edits, validation, reload, fixed reference, export/import, tamper checks, nested output');
  }catch(error){
    console.error({width,errors,status:await status.textContent({timeout:1000}).catch(()=>null),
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
