'use strict';

// Run against a disposable loopback profile with the real genesis body.
// Repeat with --pruned after removing that body and restarting the profile.
const assert = require('node:assert/strict');
const os = require('node:os');
const path = require('node:path');
const {chromium} = require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));

async function main(){
  const base=new URL(process.argv[2]);
  assert.equal(base.hostname,'127.0.0.1');
  const pruned=process.argv[3]==='--pruned';
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
  const value='5000000000',txid='4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b';
  try{
    const page=await browser.newPage({baseURL:base.origin,viewport:{width:1280,height:880}});
    const errors=[],writes=[];
    page.on('pageerror',e=>errors.push(e.message));
    page.on('request',r=>{if(r.method()==='POST')writes.push(new URL(r.url()).pathname);});
    await page.goto('/indexes');
    await page.getByRole('tab',{name:'Table',exact:true}).click();
    await page.getByLabel('Source block height').fill('0');
    await page.getByRole('button',{name:'Open block',exact:true}).click();
    const all=page.getByRole('table',{name:'Fields from all saved recipes'});
    if(pruned){
      await page.getByRole('button',{name:'Fetch block bytes'}).waitFor();
      await all.getByText('value_sats = '+value,{exact:true}).first().waitFor();
      await all.getByText(txid,{exact:true}).first().waitFor();
      assert(!writes.includes('/api/v1/table/block/fetch'));
    }else{
      async function expand(label){await page.locator('.table-source-tree summary').filter({hasText:new RegExp('^'+label.replace(/[.*+?^${}()|[\]\\]/g,'\\$&')+'$')}).click();}
      await expand('Transactions (1)');
      await expand('Transaction 0');
      await expand('Inputs');
      await expand('Input 0 · transaction 0');
      await expand('Witness stack');
      await page.getByText('Checked input · zero witness items.',{exact:true}).waitFor();
      await expand('Outputs');
      await expand('Output 0 · transaction 0');
      await page.getByRole('checkbox',{name:'Keep value_sats from Output 0 · transaction 0'}).check();
      const card=page.locator('.table-field-draft').first();
      assert.equal(await card.getByLabel('Apply to').inputValue(),'exact');
      await card.getByLabel('Recipe name').fill('Genesis output amount');
      const saved=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/v1/table/result');
      await card.getByRole('button',{name:'Save fields for this block'}).click();
      const response=await saved;
      assert.equal(response.status(),200,await response.text());
      await all.getByText('value_sats = '+value,{exact:true}).first().waitFor();
      const row=all.getByRole('row').filter({hasText:'Genesis output amount'}).first();
      assert((await row.innerText()).includes(txid));
      await card.getByRole('button',{name:'Open in Recipe editor'}).click();
      const editor=page.frameLocator('#recipe-workbench');
      await page.waitForFunction(id=>document.getElementById('recipe-workbench')?.contentDocument?.getElementById('recipe')?.value.includes('where txid '+id),txid);
      const source=await editor.getByRole('textbox',{name:'Recipe code'}).inputValue();
      assert(source.includes('where txid '+txid));assert(source.includes('where output_index 0'));
      assert(source.endsWith('select value_sats'));
      await page.getByRole('tab',{name:'Table',exact:true}).click();
      const output=page.locator('.table-source-tree details').filter({has:page.locator('summary:text-is("Output 0 · transaction 0")')}).last();
      await output.locator('summary:text-is("Script tokens")').click();
      await output.locator('summary:text-is("Token 0 · opcode 65")').click();
      await output.getByRole('checkbox',{name:'Keep token_bytes from Output 0 · transaction 0'}).check();
      const tokenCard=page.locator('.table-field-draft').filter({hasText:'Script token 0'});
      const tokenSaved=page.waitForResponse(r=>new URL(r.url()).pathname==='/api/v1/table/result');
      await tokenCard.getByRole('button',{name:'Save fields for this block'}).click();
      const tokenResult=await tokenSaved;assert.equal(tokenResult.status(),200,await tokenResult.text());
      await all.getByText(/^token_bytes = 4104678afd/).first().waitFor();
      assert(!writes.includes('/api/v1/index/run/start'));
      await page.goto('/indexes?height=0#table');
      await all.getByText('value_sats = '+value,{exact:true}).first().waitFor();
    }
    assert.deepEqual(errors,[]);
    console.log(pruned?'PASS saved fields and original position after pruning and restart':'PASS field selection, exact recipe, checked-empty witness stack, token slice, save and reopen');
  }finally{await browser.close();}
}
main().catch(error=>{console.error(error);process.exitCode=1;});
