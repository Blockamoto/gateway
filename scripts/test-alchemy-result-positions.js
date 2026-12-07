'use strict';
const assert=require('node:assert/strict');
const path=require('node:path');
const {withEditor}=require('./test-alchemy-stages');
const recipes=[
  ['ingredient value_sats\nfilter ge 500','output','Output','Output index'],
  ['ingredient value_sats\nsum by tx','tx','Transaction','Transaction index + ID'],
  ['ingredient value_sats\nsum by tx\nsum by block','block','Block','Block height + hash'],
  ['source split original amounts sats output\ningredient saved_output_sats','output','Output','Output index'],
  ['source split original amounts sats output\ningredient saved_output_sats\nsum by tx','tx','Transaction','Transaction index + ID'],
  ['state from 0\ningredient decoded_output\nremove_spent','tx','Input or output','Spending input or created output index',['input','output']],
  ['state from 0\ningredient decoded_input\ninputs','tx','Input','Input index',['input']],
  ['state from 0\ningredient decoded_output\nassign_ranges first first last\nmovements','tx','Output','Output index',['output']],
  ['state from 0\ningredient decoded_output\nremove_spent\nfield value_sats\nsum by block','block','Block','Block height + hash'],
  ['ingredient decoded_witness','witness','Witness item','Witness item index'],
  ['ingredient output_opcode','token','Script instruction','Instruction index']
];
async function run({page,stage,open,act,code}){
  await page.addScriptTag({path:path.join(__dirname,'..','ui','shell','collections.js')});
  for(const [steps,level,label,key,levels] of recipes){
    const recipe='blocks\n'+steps+'\ncollect result';
    const saved=await page.evaluate(recipe=>GatewayCollections.describe({recipe})[0],recipe);
    assert.equal(saved.level,level,steps);assert.deepEqual(saved.tableLevels,levels,steps);
    if(steps.startsWith('state from 0')){
      await assert.rejects(page.evaluate(text=>GatewayAlchemy.parse(text),recipe),/retired/);
      continue; // Table can still describe these historical rows.
    }
    await open(recipe);await stage(2);
    await page.locator('.al-vial-slot.is-kept .al-vial-open').click();
    const detail=page.locator('.al-position-keys');
    assert.equal(await detail.locator('strong').textContent(),'Position · '+label,steps);
    assert((await detail.textContent()).endsWith(key),steps);
    assert(await detail.evaluate(el=>el.scrollWidth<=el.clientWidth+1),steps);
    assert.equal(await code(),recipe);
  }
  console.log('PASS positions on saved sources, filters, aggregates, witnesses, instructions and tracking at',page.viewportSize().width);
}
(async()=>{for(const width of [1280,390])await withEditor(run,{width,height:840})})().catch(e=>{console.error(e);process.exitCode=1});
