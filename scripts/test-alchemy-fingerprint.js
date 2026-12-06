'use strict';
const {createHash}=require('node:crypto');
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
const sha=s=>createHash('sha256').update(s,'utf8').digest('hex');
const recipe='blocks\ningredient nonce\ncollect nonce';
const local='blocks\nsource amounts abc amounts sats output\ningredient saved_output_sats\ncollect amounts';

async function verify({page,act,open,click}){
  const calculate=text=>page.evaluate(text=>GatewayAlchemy.fingerprint(text),text);
  assert.deepEqual(await calculate(recipe),{sha256:sha(recipe),local:false});
  assert.deepEqual(await calculate('  \r\n'+recipe.split('\n').join('  \r\n\t\r\n\t')+' \r'),await calculate(recipe));
  assert.notEqual((await calculate(recipe.replaceAll('nonce','version'))).sha256,sha(recipe));
  assert.notEqual((await calculate(local)).sha256,(await calculate(local.replace(' abc ',' xyz '))).sha256);
  assert(await act('fingerprint').isDisabled());
  await open(recipe);
  const dialog=page.locator('#al-fingerprint'),hash=page.locator('#al-fingerprint-value');
  const show=async (recipe,scope)=>{
    await click('fingerprint');await dialog.waitFor();
    assert.equal(await hash.inputValue(),sha(recipe));assert.match(await dialog.innerText(),scope);
    assert(await dialog.evaluate(e=>e.scrollWidth<=e.clientWidth&&e.getBoundingClientRect().right<=innerWidth));
  };
  await page.evaluate(()=>{
    const digest=crypto.subtle.digest.bind(crypto.subtle);
    crypto.subtle.digest=async(...args)=>{
      const bytes=await digest(...args);
      await new Promise(resolve=>window.finishDigest=resolve);
      return bytes;
    };
  });
  await click('fingerprint');await page.waitForFunction(()=>!!window.finishDigest);
  await click('code');await page.locator('#al-recipe-text').focus();
  await page.evaluate(async()=>{
    delete crypto.subtle.digest;window.finishDigest();
    await new Promise(resolve=>requestAnimationFrame(resolve));
  });
  assert(await dialog.isHidden(),'An earlier fingerprint must not open over the editor');
  assert(await page.locator('#al-recipe-text').evaluate(node=>document.activeElement===node));
  await click('collapse');
  await show(recipe,/Portable fingerprint/);
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{writeText:async text=>window.copiedHash=text}}));
  await page.locator('#al-copy-fingerprint').click();
  assert.equal(await page.evaluate(()=>window.copiedHash),sha(recipe));
  assert.equal(await page.locator('#al-fingerprint-status').textContent(),'Copied');
  await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});
  await page.locator('#al-title').fill('Renamed');await page.locator('#al-from').fill('123');
  await show(recipe,/Portable/);
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{
    writeText:text=>new Promise(resolve=>{window.pendingHash=text;window.finishHash=resolve})
  }}));
  await page.locator('#al-copy-fingerprint').click();
  assert.equal(await page.evaluate(()=>window.pendingHash),sha(recipe));
  await page.locator('#al-close-fingerprint').click();
  await page.setViewportSize({width:390,height:844});
  await open(local);await show(local,/Local fingerprint/);
  await page.evaluate(()=>window.finishHash());
  assert.equal(await page.locator('#al-fingerprint-status').textContent(),'','A previous copy must not claim the new hash was copied');
  assert.equal(await hash.inputValue(),sha(local));
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:{
    writeText:()=>new Promise((_,reject)=>{window.denyHash=reject})
  }}));
  await page.locator('#al-copy-fingerprint').click();
  await page.keyboard.press('Escape');
  await show(local,/Local fingerprint/);
  await page.evaluate(()=>window.denyHash(Error('denied')));
  assert.equal(await page.locator('#al-fingerprint-status').textContent(),'');
  assert(await page.locator('#al-close-fingerprint').evaluate(el=>document.activeElement===el));
  await page.evaluate(()=>Object.defineProperty(navigator,'clipboard',{configurable:true,value:undefined}));
  await page.locator('#al-copy-fingerprint').click();
  assert(await hash.evaluate(e=>e.selectionStart===0&&e.selectionEnd===64));
  await page.locator('#al-close-fingerprint').click();
  await click('code');await page.locator('#al-recipe-text').fill(recipe);
  assert(await act('fingerprint').isDisabled());
  await click('revert-text');assert(await act('fingerprint').isEnabled());
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);
  console.log('PASS portable SHA-256, normalized text, local references, title/range independence, copy and narrow layout');
}
withEditor(verify).catch(e=>{console.error(e);process.exitCode=1});
