'use strict';
// Real editor controls with a revisioned in-memory source and no network.
const assert=require('node:assert/strict');
const {withEditor}=require('./test-alchemy-stages');

async function verifyVesselLevel({page,stage,act,click,review}){
  const tx=act('browse:Transaction');
  const check=async remaining=>{
    const {level,opacity}=await tx.evaluate(async button=>{
      const liquid=button.querySelector('.al-unpack-fluid');
      await Promise.all(liquid.getAnimations().filter(a=>a.effect.getTiming().iterations!==Infinity).map(a=>a.finished));
      return {level:button.closest('.ab-item').style.getPropertyValue('--ab-fill'),opacity:Number(getComputedStyle(liquid).opacity)};
    });
    assert(level.length>0,'Transaction vessel must declare its remaining fill');
    assert(Math.abs(Number(level)-remaining)<1e-6,'Expected '+remaining+' liquid remaining, saw '+level);
    if(remaining===0)assert.equal(opacity,0,'All extracted fields must leave the vessel visibly empty');
    else assert(opacity>0,'Remaining liquid must be visible');
  };
  await stage(0);await tx.click();await check(1);
  await tx.click();await check(1); // Merely revealing choices does not drain anything.
  const choices=await page.locator('.ab-choice .ab-glass').evaluateAll(nodes=>nodes.map(e=>e.dataset.alAction));
  assert(choices.includes('browse:Input')&&choices.includes('browse:Output')&&choices.includes('take:tx_version'));
  for(const [i,key] of choices.entries()){
    if(!await act(key).isVisible())await tx.click();
    await click(key);await check((choices.length-i-1)/choices.length);
  }
  const remove=review.getByRole('button',{name:/^Remove .* from Extract$/});
  for(let i=1;i<=choices.length;i++){
    await remove.first().click();await check(i/choices.length);
  }
  assert(await review.getByRole('checkbox',{name:'Use Transactions',exact:true}).isChecked());
}

async function verify({page,stage,act,click,review,code,tab,collect,open}){
  const checkbox=name=>review.getByRole('checkbox',{name:'Use '+name,exact:true});
  const remove=name=>review.getByRole('button',{name:'Remove '+name+' from Extract',exact:true}).click();
  const role=async(key,expected)=>{
    const actual=await act(key).evaluate(e=>[...e.closest('.ab-item').classList].filter(c=>c==='ab-terminal'||c==='ab-parent'));
    assert.deepEqual(actual,['ab-'+expected],key+' should be a '+expected);
  };
  const blank=async(drag=false)=>{
    const pos=await page.locator('.al-scroll').evaluate(e=>{
      const r=e.getBoundingClientRect();
      for(let y=r.bottom-22;y>r.top+30;y-=16)for(let x=r.left+14;x<r.right-50;x+=16){
        const t=document.elementFromPoint(x,y);
        if(e.contains(t)&&!t.closest('button,.ab-item,input,.al-controls,.al-outlet,.ab-result'))return {x,y};
      }
    });
    assert(pos,'Expected an empty part of the workbench');
    if(!drag)return page.mouse.click(pos.x,pos.y);
    await page.mouse.move(pos.x,pos.y);await page.mouse.down();
    await page.mouse.move(pos.x+30,pos.y-20,{steps:6});await page.mouse.up();
  };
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
  await act('browse:Block').hover();
  const tilted=await act('browse:Block').locator('.al-unpack-lid').evaluate(el=>new DOMMatrix(getComputedStyle(el).transform).b);
  assert(Math.abs(tilted)>.01,'A hovered lid must still be tipped while the block choices are visible');
  await blank(true);await choices();
  await blank();assert(!await act('browse:Header').isVisible());
  assert.equal(await act('browse:Block').getAttribute('data-ajar'),'false');
  await click('browse:Block');await choices();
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
  await role('browse:Transaction','terminal');
  assert(await checkbox('Transactions').isChecked());
  assert(!await act('browse:Input').isVisible());
  assert(!await act('browse:Output').isVisible());
  await click('browse:Transaction');
  assert(await act('browse:Input').isVisible());
  await click('browse:Output');
  assert(await checkbox('Outputs').isChecked());
  await role('browse:Transaction','parent');
  await role('browse:Output','terminal');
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
  await click('browse:Transaction','browse:Transaction','browse:Output','browse:Output');
  assert.equal(await page.locator('.ab-pin').count(),0);
  assert(!await act('take:decoded_output').isVisible());
  await blank(true);assert(await act('take:value_sats').isVisible(),'Dragging the bench keeps the choices');
  await blank();
  assert(!await act('take:value_sats').isVisible(),'Clicking blank bench folds the choices');
  assert(await checkbox('Outputs').isChecked());
  await role('browse:Output','terminal');
  await click('browse:Output','take:value_sats');
  assert.equal(await review.getByRole('checkbox').count(),1,'Only the selected leaf is extracted');
  assert(await checkbox('Amount').isChecked());
  await role('browse:Transaction','parent');
  await role('browse:Output','parent');
  await role('take:value_sats','terminal');
  await stage(-1);await lid(true);
  await stage(0);await lid(true);
  assert.equal(await review.getByRole('checkbox').count(),1,'Changing stations preserves the selected leaf');
  await stage(1);await click('rail');assert(!await review.isVisible());await click('rail');assert(await review.isVisible());
  await stage(0);await click('browse:Output','take:script_pubkey');
  assert.equal(await review.getByRole('checkbox').count(),2);
  await remove('Locking script');
  assert.equal(await review.getByRole('checkbox').count(),1,'A remaining sibling prevents parent restoration');
  assert(await checkbox('Amount').isChecked());
  await role('browse:Output','parent');
  await remove('Amount');
  assert.equal(await review.getByRole('checkbox').count(),1);
  assert(await checkbox('Outputs').isChecked());
  await role('browse:Output','terminal');
  await remove('Outputs');
  assert.equal(await review.getByRole('checkbox').count(),1);
  assert(await checkbox('Transactions').isChecked());
  await role('browse:Transaction','terminal');
  await remove('Transactions');await lid(false);
  assert.equal(await review.getByRole('checkbox').count(),0);
  assert.equal(await tab(2).locator('.al-apparatus-count').textContent(),'0');
  await click('new');await stage(0);
  await click('browse:Transaction','browse:Transaction','browse:Output','browse:Output','inspect:value_sats');
  assert(await act('field:source_offset_value_sats').isVisible());
  await page.keyboard.press('Escape');
  await click('browse:Output script');
  assert(!await act('take:output_opcode').isVisible());
  await click('browse:Output script');
  assert(await page.locator('.ab-bench').isVisible());
  assert(!await page.locator('.al-controls.ab-script-panel').isVisible());
  await stage(1);await review.locator('button.al-review-item').filter({hasText:/Output script instructions/i}).first().click();
  await click('filter');
  assert(await page.locator('.al-controls.ab-script-panel').isVisible());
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
  await withEditor(verifyVesselLevel);
  // A narrower selection cannot quietly invalidate an existing collection.
  await withEditor(async({page,stage,click,collect,code,review})=>{
    await stage(0);await click('browse:Transaction');await stage(2);
    await click('rack:0');await collect('fulltx');
    const before=await code();assert.match(before,/collect fulltx/);
    await stage(0);await click('browse:Transaction');
    page.removeAllListeners('dialog');let seen=0;
    page.on('dialog',d=>{seen++;return d.dismiss()});
    await click('browse:Output');assert.equal(seen,1);assert.equal(await code(),before);
    page.removeAllListeners('dialog');page.on('dialog',d=>d.accept());
    await click('browse:Transaction','browse:Output');
    assert(await review.getByRole('checkbox',{name:'Use Outputs',exact:true}).isChecked());
    assert.equal(await review.getByRole('checkbox',{name:'Use Transactions',exact:true}).count(),0);
  });
  for(const width of [1230,390])await withEditor(verify,{width,height:820});
  console.log('PASS vessel drain and refill, ajar lid, drag vs click, branch roles, last-child restoration, two-click unpacking, hierarchical search, vial naming, editing, missing sources, revision-safe restore and narrow-screen containment');
})().catch(error=>{console.error(error);process.exitCode=1});
