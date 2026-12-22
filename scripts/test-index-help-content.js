'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const help = require('../ui/shell/index-help-content.js');
const file = path.resolve(__dirname, '../ui/shell/index-help-content.js');
const ids = ['group:blocks','headers','blocks','block-height','locators.transactions','locators.inputs','locators.outputs','locators.spenders'];
const text = card => card.paragraphs.join(' ');
const rows = id => help.dependencies(id).dependencies;
for (const id of ids) {
  const purpose = help.get(id);
  assert.equal(typeof purpose.title, 'string', id + ' has a title');
  assert(purpose.title.length > 0 && purpose.paragraphs.length >= 2, id + ' explains purpose and use');
  assert(purpose.paragraphs.every(p => typeof p === 'string' && p.length > 25), id + ' has readable plain text');
  assert(!Object.hasOwn(purpose, 'dependencies'), id + ' keeps dependencies out of question help');
  assert(!/\b(?:requires?|prerequisites?|depends on|needed to|needs? a)\b/i.test(text(purpose)), id + ' keeps other-track requirements in the separate card');
  const dependencies = help.dependencies(id);
  if (dependencies) {
    assert.equal(typeof dependencies.title, 'string');
    assert(Array.isArray(dependencies.paragraphs));
    assert(Array.isArray(dependencies.dependencies));
    for (const row of dependencies.dependencies) {
      assert(['hard', 'conditional', 'optional', 'input'].includes(row.requirement), id + ' classifies dependency strength');
      assert(row.name && row.why, id + ' explains what and why');
    }
  }
}

for(const id of ['tx-locator','utxo-state','bitmap-districts-standard-v1','inscriptions','group:ordinals'])
  assert.equal(help.get(id),undefined,'Retired tracks have no named help');
const dependency=help.dependencies('blocks',{dependencies:['headers']});
assert(dependency.showIndicator);
assert(dependency.dependencies.some(row=>row.otherTrack&&row.name==='Block Headers'&&row.requirement==='hard'));
assert.equal(help.dependencies('headers').showIndicator,false,'A source input is distinct from a required track');
const original=help.get('headers').paragraphs[0];
help.get('headers').paragraphs[0]='Changed';
assert.equal(help.get('headers').paragraphs[0],original);
rows('blocks')[0].name='Changed';
assert.equal(rows('blocks')[0].name,'Verified block source');

let sideEffects = 0;
const sandbox = {window:{}, fetch:()=>{sideEffects++;throw Error('No network');}, document:new Proxy({}, {get(){sideEffects++;throw Error('No DOM');}})};
vm.runInNewContext(fs.readFileSync(file, 'utf8'), sandbox, {filename:file});
for (const id of ids) { sandbox.window.GatewayIndexHelpContent.get(id); sandbox.window.GatewayIndexHelpContent.dependencies(id); }
assert.equal(sideEffects, 0, 'Loading and reading help does not touch controls, DOM, network or storage');
console.log('PASS Headers and Raw Blocks help, dependency classification, independent reads and no side effects.');

const recipe=text(help.get('sample',{savedRecipe:true,recipe:'blocks\nstate from 0\ningredient value_sats\nsum by tx\ncollect totals every 2016\nbranch totals\ncollect cumulative running'}));
for(const phrase of ['from block 0','sum by transaction','difficulty period','cumulative','running total'])assert(recipe.includes(phrase),phrase);
assert.match(text(help.get('simple',{savedRecipe:true,recipe:'blocks\ntransactions\noutputs',schema:{value_sats:'uint'}})),/outputs.*value_sats/);
assert.match(recipe,/Gateway profile/);
assert.match(recipe,/Table opens your current formulas separately/);
assert.match(recipe,/Index in Table/);
assert.match(text(help.get('group:blocks')),/Index, then Bitcoin data/);
assert.match(text(help.get('headers')),/Resume headers/);
assert.match(text(help.get('block-height')),/Block hash in Table/);
for(const body of [recipe,...ids.map(id=>text(help.get(id)))])
  assert.doesNotMatch(body,/Browse saved fields|saved rows|collection|bottle|vial|Alchemy/i);
const incomplete=text(help.get('historical',{savedRecipe:true,recipe:'blocks\ningredient value_sats\ncollect subtotal field'}));
assert.match(incomplete,/subtotal/,'A truncated field description must remain readable');
console.log('PASS profile recipes and Table formulas use distinct help without retired actions.');
