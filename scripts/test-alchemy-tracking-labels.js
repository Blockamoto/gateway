'use strict';
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');
async function main(){
  for(const width of [1230,390]){
    await withEditor(async({page,stage,open,code,review})=>{
      for(const [mode,label,kind] of [
        ['sat_ranges','Unspent ranges','State'],
        ['satline','Range movements','Records'],
        ['historical_sat_ranges','Ranges at creation','Records']
      ]){
        const recipe='blocks\nstate from 0\ningredient decoded_tx\nledger '+mode+'\ncollect result';
        await open(recipe);
        await stage(-1);
        assert(await page.locator('.ab-name').filter({hasText:label}).isVisible());
        await stage(1);
        assert(await review.locator('.al-review-item').filter({hasText:label}).isVisible());
        assert(await page.locator('.al-vessel span').filter({hasText:label}).isVisible());
        await stage(2);
        assert.match(await page.locator('.al-vial-route').first().textContent(),new RegExp(label));
        assert.equal(await page.locator('.al-vial-kind').first().textContent(),kind);
        assert.equal(await code(),recipe);
      }
    },{width,height:820});
    console.log('PASS tracking labels and vial types at width',width);
  }
}
main().catch(err=>{console.error(err);process.exitCode=1});
