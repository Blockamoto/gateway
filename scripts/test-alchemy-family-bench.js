'use strict';
// Exercise the library and blank bench through the same controls as an ordinary user.
// The isolated editor captures the exact recipe handed to Run test, without a node.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

const families={
  'BRC-420 index':['BRC-420 deployments','BRC-420 mint candidates'],
  'BRC 2.0 index':['BRC 2.0 messages','BRC 2.0 withdrawals']
};

async function verify({page,act,click,code,stage,review,item,collect}){
  const drafts=await page.evaluate(()=>GatewayAlchemy.templates());
  const leaves={
    decoded_header:'header_version previous_hash merkle_root timestamp bits nonce'.split(' '),
    decoded_tx:'tx_version marker flag input_count prev_txid prev_vout input_script_length script_sig sequence witness_count witness_data_length witness_item output_count value_sats output_script_length script_pubkey locktime'.split(' '),
    decoded_witness_script:'witness_opcode witness_push witness_token_error witness_token_bytes'.split(' ')
  };
  const lines=(key,prefix='')=>['ingredient '+key,...(leaves[key]
    ?leaves[key].map(k=>'collect '+prefix+k+' field '+k):['collect '+(prefix?'result':key)])];
  // Lock every library ingredient to a route offered on a blank bench.
  const routes={
    raw_block:['take:raw_block'],transaction_count:['take:transaction_count'],
    decoded_header:['browse:Header'],decoded_tx:['browse:Transaction'],
    prev_txid:['Transaction','Input','take:prev_txid'],prev_vout:['Transaction','Input','take:prev_vout'],
    value_sats:['Transaction','Output','take:value_sats'],script_pubkey:['Transaction','Output','take:script_pubkey'],
    decoded_witness_script:['Transaction','Input','Witness','browse:Witness script candidate'],
    txid:['browse:Transaction','process:hash','field:txid'],block_hash:['browse:Header','process:hash','field:block_hash'],
    height:['browse:Header','process:calculate','field:height']
  };
  const used=await page.evaluate(()=>Array.from(new Set(GatewayAlchemy.templates().flatMap(t=>GatewayAlchemy.parse(t.recipe).bottles.map(b=>b.path[0])))));
  assert.deepEqual(used.sort(),Object.keys(routes).sort(),'New preset inputs need a tested manual route');
  if(page.viewportSize().width>600)for(const key of used){
    await click('new');await stage(0);
    for(const step of routes[key]){
      if(step.startsWith('process:')){
        await stage(1);await review.locator('button.al-review-item').first().click();await click(step.split(':')[1]);
      }else if(step.startsWith('field:'))await click(step,'add-picks');
      else if(step.includes(':'))await click(step);
      else await click('browse:'+step,'browse:'+step);
    }
    await stage(2);await review.locator('button.al-review-item').last().click();await collect('result');
    assert.equal(await code(),['blocks',...lines(key,'result_')].join('\n'),key);
    assert.equal(await page.locator('.al-vial-slot.is-kept').count(),leaves[key]?.length||1,key);
  }
  const preset=title=>{
    const index=drafts.findIndex(t=>t.title===title);
    assert.notEqual(index,-1,title);
    return 'preset:'+index;
  };
  const recipe=title=>drafts.find(t=>t.title===title).recipe;
  const fits=async node=>assert(await node.evaluate(e=>e.scrollWidth<=e.clientWidth+2),'Controls overflow at '+page.viewportSize().width);
  await click('library','shelf:Presets');
  const groups=page.locator('.al-preset-family');
  assert.equal(await groups.count(),Object.keys(families).length);
  for(const [title,variants] of Object.entries(families)){
    const group=groups.filter({has:act(preset(title))});
    assert.equal(await group.count(),1);
    assert.deepEqual(drafts.filter(t=>t.parentTitle===title).map(t=>t.title).sort(),variants.slice().sort());
    assert.deepEqual(await group.locator('details .al-choice span').allTextContents().then(a=>a.sort()),variants.slice().sort());
    for(const variant of variants)assert(!(await act(preset(variant)).isVisible()));
    await group.locator('summary').click();
    for(const variant of variants)assert(await act(preset(variant)).isVisible());
    await fits(page.locator('.al-controls'));
    await click(preset(variants[0]));
    assert.equal(await code(),recipe(variants[0]));
    await click('library','shelf:Presets',preset(title));
    assert.equal(await code(),recipe(title));
    await click('library','shelf:Presets');
  }

  await click(preset('Fields'));
  const fields=['decoded_header','transaction_count','decoded_tx'];
  const expected=['blocks',...fields.flatMap(k=>lines(k))].join('\n');
  assert.equal(await code(),expected);
  await stage(0);
  assert.equal(await review.getByRole('checkbox').count(),3);
  for(const name of ['Header','Transaction count','Transactions']){
    assert(await review.getByRole('checkbox',{name:'Use '+name,exact:true}).isChecked());
  }

  await stage(2);
  assert.equal(await review.getByText('Collect as one block record').count(),0);
  assert.equal(await page.locator('.al-vial-slot.is-kept').count(),24);
  const amount=page.locator('.al-vial-slot.is-kept').filter({hasText:'value_sats'});
  await amount.locator('.al-vial-open').click();
  assert.match(await page.locator('.al-position-keys').innerText(),/Output index/);
  await collect('my_amount');
  assert.equal(await code(),expected.replace('collect value_sats field','collect my_amount field'));
  await click('new');await stage(0);await click('browse:Header');await stage(2);
  await page.locator('.al-vial-slot:not(.is-kept) .al-vial-open').first().click();
  assert.equal(await page.locator('[data-al-vial-key]:checked').count(),6);
  await click('select-vials:none');
  await page.locator('[data-al-vial-key="nonce"]').check();
  await click('collect');
  assert.equal(await code(),'blocks\ningredient decoded_header\ncollect nonce field nonce');
  await stage(2);
  await page.locator('.al-vial-slot:not(.is-kept) .al-vial-open').first().click();
  assert.equal(await page.locator('[data-al-vial-key]:checked').count(),5);
  await click('collect');
  assert.equal(await page.locator('.al-vial-slot.is-kept').count(),6);
  for(const title of ['Block height and hash','Distribute a count']){
    await click('library','shelf:Presets',preset(title));await stage(0);
    assert.deepEqual(await review.getByRole('checkbox').evaluateAll(nodes=>nodes.map(n=>n.getAttribute('aria-label'))),['Use Header']);
    await stage(1);await item('Header').click();await click('calculate');
    assert(await act('field:height').isVisible());
  }
  const steps=review.locator('.al-library-steps');
  const choice=steps.locator('select');
  await click('new');await stage(0);
  for(const g of ['Transaction','Input','Witness'])await click('browse:'+g,'browse:'+g);
  await click('browse:Witness script candidate');
  await stage(1);await steps.locator('summary').click();
  assert.equal(await choice.locator('option').filter({hasText:'BRC-20 activity'}).count(),0);
  const opt=choice.locator('option').filter({hasText:'BRC-20 messages'});
  assert.equal(await opt.count(),1);
  await choice.selectOption({label:await opt.textContent()});
  await fits(review);await steps.getByRole('button').click();await stage(2);
  await item('brc-20').click();await collect('brc20_messages');
  assert.equal(await code(),recipe('BRC-20 messages'));
  await click('test');
  await page.waitForFunction(()=>calls.some(c=>c.kind==='test'));
  const run=await page.evaluate(()=>calls.findLast(c=>c.kind==='test'));
  assert.equal(run.recipe,recipe('BRC-20 messages'));
  assert.equal(await page.evaluate(()=>calls.some(c=>c.kind==='save'||c.kind==='track')),false);
  console.log('PASS',page.viewportSize().width,'px grouped drafts, ordinary block fields and blank-bench BRC-20 messages');
}
(async()=>{
  for(const viewport of [{width:1280,height:840},{width:390,height:844}])await withEditor(verify,viewport);
})().catch(e=>{console.error(e);process.exitCode=1});
