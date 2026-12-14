'use strict';

// Disposable loopback profile, with public blocks 0 and 1 and an empty workbook.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const url=new URL(process.argv[2]);
assert.equal(url.hostname,'127.0.0.1');
assert.equal(url.protocol,'http:');
const initial={
  Blocks:['height','block_hash','transaction_count'],
  Header:['header_id','version','previous_hash','merkle_root','timestamp','bits','nonce'],
  Transactions:['tx_index','txid','version','marker','flag','input_count','output_count','locktime'],
  Inputs:['input_index','prev_txid','prev_vout','script_sig','sequence','item_count'],
  Outputs:['output_index','value_sats','script_pubkey'],
  'Witness items':['item_index','item_count','data'],
  'Script tokens':['token_index','opcode','token_bytes','data']
};
async function check(browser,width){
  const touch=width<500;
  const context=await browser.newContext({viewport:{width,height:840},hasTouch:touch,isMobile:touch,serviceWorkers:'block'});
  try{
    const page=await context.newPage(),errors=[];
    page.setDefaultTimeout(11000);
    page.on('pageerror',e=>errors.push(e.message));
    const bodyReads=[];
    page.on('request',r=>{if(/^\/api\/v1\/table\/block(?:\/fetch)?$/.test(new URL(r.url()).pathname))bodyReads.push(r.url());});
    const ws=page.frameLocator('#indexes-module');
    const click=el=>touch?el.tap():el.click();
    const hit=label=>click(ws.getByRole('button',{name:label,exact:true}));
    const grid=name=>ws.getByRole('table',{name,exact:true});
    const row=(name,pos)=>grid(name).locator(':scope > tbody > tr[data-position="'+pos+'"]');
    const visible=name=>grid(name).evaluate(table=>Array.from(table.tHead.rows[0].cells)
      .filter(cell=>!cell.hidden&&cell.offsetWidth>0).map(cell=>cell.dataset.field||cell.dataset.formula));
    const checkGrid=async name=>assert.deepEqual(await visible(name),initial[name],name);
    const fieldMenu=ws.locator('#tf-field-menu'),chooser=ws.locator('.sheet-field-chooser');
    const toggle=async (key,checked)=>{
      const box=chooser.locator('input[data-field="'+key+'"]');
      await box.evaluate(n=>{n.closest('details').open=true;});
      assert.equal(await box.isChecked(),!checked,key+' initial setting');
      await click(box);
      assert.equal(await box.isChecked(),checked,key+' final setting');
    };
    const close=()=>click(chooser.getByRole('button',{name:'Close',exact:true}));
    await page.goto(url.origin+'/?resolve=table.gateway');
    await row('Blocks',0).waitFor();
    await checkGrid('Blocks');
    // The header label is an expression. Inserting the raw key would fail to compile.
    assert.equal(await ws.locator('#tf-insert option[value="header_id"]').count(),0);
    await ws.locator('#tf-insert').selectOption('@header_id');
    assert.equal(await ws.locator('#tf-expression').inputValue(),'Header ID = CONCAT(POSITION(), ".header")');
    const filter=grid('Blocks').locator(':scope > thead th[data-field="height"] > .sheet-filter');
    const theme=await filter.evaluate(n=>n.ownerDocument.documentElement.dataset.theme);
    for(const mode of ['light','dark','observatory']){
      const glyph=await filter.evaluate((n,mode)=>{
        n.ownerDocument.documentElement.dataset.theme=mode;
        const css=getComputedStyle(n,'::before');
        return {strokes:(css.backgroundImage.match(/linear-gradient/g)||[]).length,mask:css.maskImage,width:n.offsetWidth,height:n.offsetHeight};
      },mode);
      assert.equal(glyph.strokes,3,mode);
      assert.equal(glyph.mask,'none',mode);
      assert(glyph.width>=24&&glyph.height>=24,mode+' filter hit area');
    }
    await filter.evaluate((n,mode)=>{
      const root=n.ownerDocument.documentElement;
      if(mode)root.dataset.theme=mode;else root.removeAttribute('data-theme');
    },theme);
    await click(filter);
    const menu=ws.locator('.sheet-filter-menu:visible');
    await menu.waitFor();
    assert.equal(await filter.getAttribute('aria-expanded'),'true');
    const rect=await menu.boundingBox();
    assert(rect.x>=0&&rect.x+rect.width<=width+1,'Filter menu fits the screen');
    await menu.getByLabel('Block height from').fill('1');
    await hit('Apply Blocks');
    await grid('Blocks').locator(':scope > tbody > tr[data-position="1"]:first-child').waitFor();
    assert.equal(await filter.getAttribute('aria-description'),'Filter applied');
    await filter.focus();
    await filter.press('Enter');
    await hit('Clear Blocks Height filter');
    await row('Blocks',0).waitFor();
    assert.equal(await filter.getAttribute('aria-description'),null);
    const branch=ws.locator('details.sheet-branch');
    const openBranch=async kind=>{
      const section=ws.locator('details.sheet-branch[data-branch="'+kind+'"]:visible').last();
      await section.waitFor();
      assert.equal(await section.evaluate(el=>el.open),false,kind+' starts collapsed');
      const label=section.locator(':scope > summary');
      assert((await label.boundingBox()).height<=30,kind+' compact heading');
      await click(label);
    };
    await hit('Block 0');
    assert.deepEqual(await branch.locator(':scope > summary').allTextContents(),['Header','Transactions']);
    assert.equal(await ws.locator('.sheet-branch[open]').count(),0);
    await openBranch('headers');
    await row('Header',0).waitFor();
    await checkGrid('Header');
    const head=row('Header',0);
    assert.equal(await head.locator('td').first().innerText(),'0.header');
    assert.equal((await head.locator('[data-field="nonce"]').innerText()).replaceAll(',',''),'2083236893');
    await click(head.locator('td').first());
    assert.equal(await ws.locator('#tf-expression').inputValue(),'Header ID = CONCAT(POSITION(), ".header")');
    await click(head.locator('[data-field="timestamp"]'));
    assert.match(await ws.locator('#tf-expression').getAttribute('placeholder'),/timestamp/i);
    assert.deepEqual(bodyReads,[],'Reading only the header should not request a body');
    await openBranch('transactions');
    await row('Transactions',0).waitFor();
    await checkGrid('Transactions');
    const values=await row('Transactions',0).evaluate(r=>[...r.cells].filter(c=>!c.hidden).map(c=>c.textContent.trim()));
    assert.deepEqual(values.slice(2),['1','—','—','1','1','0']);
    await click(branch.first().locator('summary'));
    await grid('Header').waitFor({state:'hidden'});
    await row('Transactions',0).waitFor();
    await click(branch.first().locator('summary'));
    await hit('Transaction 0');
    await openBranch('inputs');
    await openBranch('outputs');
    await row('Inputs',0).waitFor();
    await row('Outputs',0).waitFor();
    await checkGrid('Inputs');await checkGrid('Outputs');
    await click(row('Outputs',0).locator('.index-browser-disclosure'));
    await openBranch('script');
    await row('Script tokens',1).waitFor();
    await checkGrid('Script tokens');
    const opcode=row('Script tokens',1).locator(':scope > td[data-bitcoin-formula="opcode"]');
    assert.match(await opcode.innerText(),/CHECKSIG/);
    await click(opcode);
    assert.match(await ws.locator('#tf-expression').inputValue(),/^Opcode number = /);
    await click(fieldMenu);
    await toggle('transactions.wtxid',true);
    await toggle('blocks.header_length',true);
    await toggle('blocks.version',false);
    await toggle('script.opcode',false);
    await close();
    assert((await visible('Transactions')).includes('wtxid'));
    assert(!(await visible('Script tokens')).includes('opcode'));
    assert.deepEqual(await visible('Header'),initial.Header.filter(k=>k!=='version').concat('header_length'));
    await click(fieldMenu);
    await click(chooser.getByRole('button',{name:'Restore defaults'}));
    await close();
    for(const name of Object.keys(initial).filter(k=>k!=='Witness items'))await checkGrid(name);
    await click(row('Inputs',0).locator('.index-browser-disclosure'));
    await openBranch('witnesses');
    await grid('Witness items').waitFor();
    await checkGrid('Witness items');
    assert.equal(await ws.locator('[data-branch="inputs"] [data-branch="script"][open]').count(),0);
    await hit('Block 0');
    await hit('Block 1');
    await openBranch('headers');
    await row('Header',1).waitFor();
    assert.equal(await row('Header',1).locator('td').first().innerText(),'1.header');
    await checkGrid('Header');
    await hit('Sort Blocks by Nonce');
    await grid('Blocks').locator(':scope > tbody > tr[data-position]:first-child').waitFor();
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'filter themes, apply and clear, collapsed sections, header identity, raw defaults, opcode and reset');
  }finally{await context.close();}
}
(async()=>{
  const browser=await chromium.launch({headless:true,executablePath:process.env.GATEWAY_TEST_BROWSER||undefined});
  try{for(const width of [1360,390])await check(browser,width);}
  finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
