'use strict';
// Real editor controls with a revisioned in-memory source and no network.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function verify({page,stage,act,click,review,code,tab,collect,open}){
  const checkbox=name=>review.getByRole('checkbox',{name:'Use '+name,exact:true});
  const fit=async()=>{
    for(const node of [review,page.locator('.al-stages')]){
      const {left,right,overflow}=await node.evaluate(e=>{
        const box=e.getBoundingClientRect();
        return {left:box.left,right:box.right-innerWidth,overflow:e.scrollWidth-e.clientWidth};
      });
      assert(left>=-1&&right<=1&&overflow<=2,'Stage and navigation must fit the screen');
    }
  };

  // Revealing the ingredients is reversible and never selects a storage mode.
  const lid=async open=>assert.equal(await act('browse:Block').getAttribute('data-open'),String(open));
  const choices=async()=>{
    for(const entry of ['browse:Header','browse:Transaction','take:transaction_count']){
      assert(await act(entry).isVisible(),entry+' should be on the bench');
    }
    assert(!await act('presets').isVisible(),'Presets belong to the library');
    await lid(false);
  };
  await lid(false);
  await click('browse:Block');await choices();
  assert.equal(await act('browse:Block').getAttribute('data-ajar'),'true');
  assert.equal(await tab(0).locator('.al-apparatus-count').textContent(),'0');
  await click('browse:Header');await lid(true);
  assert(!await act('take:nonce').isVisible());
  await click('browse:Header');
  assert(await act('take:nonce').isVisible());
  await click('new','browse:Block');await choices();
  await click('take:transaction_count');await lid(true);
  assert.equal(await tab(2).locator('.al-apparatus-count').textContent(),'0');
  await stage(0);await lid(true);
  assert(await checkbox('Transaction count').isChecked());
  await review.getByRole('button',{name:'Remove Transaction count from Extract',exact:true}).click();
  await lid(false);
  assert.equal(await review.getByRole('checkbox').count(),0);
  assert(await act('save').isDisabled());
  assert(await act('add').isDisabled());
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);

  // The same closed box can represent an explicitly collected raw block.
  // Only the recipe determines whether it is actually persisted.
  const raw='blocks\ningredient raw_block\ncollect original';
  await open(raw);await lid(false);
  assert.equal(await code(),raw);
  await stage(0);await lid(false);
  assert.equal(await tab(2).locator('.al-apparatus-count').textContent(),'1');
  await click('new');

  // A bare block is a starting point for extraction. Process must not
  // offer a hidden shortcut to calculations on unselected ingredients.
  await stage(1);
  assert.equal(await review.locator('button.al-review-item').filter({hasText:/^Blocks\b/}).count(),0);
  for(const op of ['calculate','filter','check','measure','hash','track','encode','decode']){
    assert.equal(await act(op).isVisible(),false,'Unexpected operation on Blocks: '+op);
  }
  await fit();

  // Search outside the current branch. Choosing a leaf adds exactly one
  // temporary source, with neither a required Add nor an automatic save.
  await stage(0);await choices();
  await click('browse:Transaction');await lid(true);
  assert(await checkbox('Transactions').isChecked());
  assert(!await act('browse:Input').isVisible());
  assert(!await act('browse:Output').isVisible());
  await click('browse:Transaction');
  assert(await act('browse:Input').isVisible());
  await click('browse:Output');
  assert(await checkbox('Outputs').isChecked());
  assert.equal(await checkbox('Transactions').count(),0);
  assert(!await act('take:value_sats').isVisible());
  await click('browse:Output');
  assert(await act('take:value_sats').isVisible());
  assert(!await act('take:nonce').isVisible());
  const search=page.locator('#al-field-search');
  await search.fill('nOnCe');
  await act('take:nonce').waitFor();
  assert(!await act('take:value_sats').isVisible());
  await search.fill('');
  assert(await act('take:value_sats').isVisible(),'Clearing search should restore the current branch');
  // Start a new draft so searching in another branch cannot silently
  // discard an unrelated output which has already been extracted.
  await click('new');await stage(0);
  await search.fill('Nonce');
  await click('take:nonce');
  assert(await checkbox('Nonce').isChecked());
  assert.equal(await review.getByRole('checkbox').count(),1);
  assert.equal(await tab(2).locator('.al-apparatus-count').textContent(),'0');
  await stage(2);
  const rack=page.locator('.al-vial-rack');
  await rack.waitFor();
  const vial=rack.locator('[data-al-action^="rack:"]');
  assert.equal(await vial.count(),1);
  await vial.click();
  await page.locator('#al-name').waitFor();
  await collect('selected_nonce');
  const nonce='blocks\ningredient nonce\ncollect ';
  assert.equal(await code(),nonce+'selected_nonce');
  await rack.locator('[data-al-action="bottle:0"]').click();
  assert.equal(await page.locator('#al-name').inputValue(),'selected_nonce');
  await collect('renamed_nonce');
  assert.equal(await code(),nonce+'renamed_nonce');
  assert.equal(await tab(2).locator('.al-apparatus-count').textContent(),'1');
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);

  await click('new');await stage(0);
  await click('browse:Transaction','browse:Transaction','browse:Output','browse:Output','take:decoded_output','take:value_sats');
  assert.equal(await review.getByRole('checkbox').count(),2,'Explicit whole record coexists with a leaf');
  assert(await checkbox('Outputs').isChecked());
  assert(await checkbox('Amount').isChecked());
  await stage(-1);await lid(true);
  await stage(0);await lid(true);
  assert.equal(await review.getByRole('checkbox').count(),2,'Changing stations preserves the pinned record');
  await stage(1);await click('rail');assert(!await review.isVisible());await click('rail');assert(await review.isVisible());
  await stage(0);await review.getByRole('button',{name:'Remove Amount from Extract'}).click();
  assert.equal(await review.getByRole('checkbox').count(),1);
  await click('browse:Transaction','browse:Output','inspect:value_sats');
  assert(await act('field:source_offset_value_sats').isVisible());
  await page.keyboard.press('Escape');
  await click('browse:Output script');
  assert(!await act('take:output_opcode').isVisible());
  await click('browse:Output script','take:output_opcode');
  await page.locator('#al-op-search').fill('checksig');await click('pick-opcode:172','add-picks');
  assert.match(await review.innerText(),/checksig/i);
  const original=await page.evaluate(async()=>{await editor.open({recipeId:'split'});return window.saved.recipe});
  assert.equal(await code(),original);
  await stage(0);
  await fit();
  assert(await checkbox('Amount').isChecked());
  assert(await checkbox('Nonce').isChecked());
  await checkbox('Amount').uncheck();
  assert(!await checkbox('Amount').isChecked());
  assert(await checkbox('Nonce').isChecked());
  assert(await act('test').isDisabled());
  assert(await act('add').isDisabled());
  await page.locator('#al-title').fill('Renamed after restore');
  assert(await act('save').isDisabled());
  await stage(1);
  assert.match(await review.innerText(),/missing|paused|restore|disabled/i);
  assert.equal(await review.locator('button.al-review-item').filter({hasText:/Amount/}).count(),0);
  assert(await review.locator('button.al-review-item').filter({hasText:'Nonce'}).isEnabled());
  await fit();
  await stage(2);
  const collected=await review.innerText();
  for(const name of ['amounts','large_by_tx','small_by_block','nonce'])assert(collected.includes(name),name);
  assert.match(collected,/missing|paused|restore|disabled/i);
  for(const name of ['amounts','large_by_tx','small_by_block']){
    assert(await review.locator('button.al-review-item').filter({hasText:name}).isDisabled());
  }
  assert(await review.locator('button.al-review-item').filter({hasText:/^nonce/}).isEnabled());
  await fit();

  // Keep the workspace open when editing the toolbar or dismissing a bubble.
  await page.locator('#al-from').click();
  assert(await review.isVisible());
  await page.keyboard.press('Escape');
  assert.equal(await tab(-1).getAttribute('aria-pressed'),'true');
  await stage(0);
  assert(!await checkbox('Amount').isChecked());
  await checkbox('Amount').check();
  assert(await checkbox('Nonce').isChecked());
  assert(await act('test').isEnabled());
  assert(await act('save').isEnabled());
  assert(await act('add').isEnabled());
  assert.equal(await code(),original);
  assert.deepEqual(await page.evaluate(()=>window.calls),[]);
  await click('test');await page.locator('.al-drawer').waitFor();await click('collapse');
  await click('save');
  const [test,save]=await page.evaluate(()=>window.calls);
  assert.equal(test.kind,'test');assert.equal(test.recipe,original);
  assert.equal(save.kind,'save');assert.equal(save.recipe,original);
  assert.equal(save.id,'split');assert.equal(save.revision,'original');
  assert.equal(save.title,'Renamed after restore');
  assert.match(await tab(2).innerText(),/4/);
  await stage(0);await checkbox('Nonce').uncheck();
  await click('new');
  await stage(0);
  assert.equal(await review.getByRole('checkbox').count(),0);
  await page.evaluate(()=>editor.open({recipeId:'split'}));
  await stage(0);
  assert(await checkbox('Nonce').isChecked());
  assert.equal(await code(),original);
}

(async()=>{
  for(const width of [1230,390])await withEditor(verify,{width,height:820});
  console.log('PASS lid preview, two-click unpacking, whole-record pinning, hierarchical search, vial naming, editing, missing sources, revision-safe restore and narrow-screen containment');
})().catch(error=>{console.error(error);process.exitCode=1});
