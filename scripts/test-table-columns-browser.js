'use strict';
// node scripts/test-table-columns-browser.js http://127.0.0.1:PORT
// Use an onboarded disposable Gateway profile with the first public blocks.
// This test runs the real grid and formula editor and permits only local reads.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const url=new URL(process.argv[2]);
assert.equal(url.hostname,'127.0.0.1');assert.equal(url.protocol,'http:');
async function check(browser,width){
  const touch=width<600;
  const context=await browser.newContext({baseURL:url.origin,viewport:{width,height:900},
    hasTouch:touch,serviceWorkers:'block',reducedMotion:'reduce'});
  await context.route('**/*',route=>{
    const req=route.request();
    if(new URL(req.url()).origin===url.origin&&['GET','HEAD'].includes(req.method()))return route.continue();
    return route.abort();
  });
  const page=await context.newPage(),errors=[];
  page.setDefaultTimeout(8500);
  page.on('pageerror',e=>errors.push(e.message));
  const ws=page.frameLocator('#indexes-module');
  const panel=ws.locator('#workspace-table-panel'),fields=panel.locator('#tf-field-menu');
  const input=panel.locator('#tf-expression'),chooser=panel.locator('#tf-field-chooser');
  const grid=name=>ws.getByRole('table',{name,exact:true}).first();
  const main=grid('Blocks'),header=grid('Header'),tx=grid('Transactions'),out=grid('Outputs');
  const first=g=>g.locator(':scope > tbody > tr[data-position="0"]');
  const column=(g,key)=>g.locator(':scope > thead > tr > th[data-col-key="'+key+'"]');
  const grip=(g,key)=>column(g,key).locator('.tc-button');
  const menu=panel.locator('.tc-pop:popover-open');
  const hit=async node=>{await node.scrollIntoViewIfNeeded();return touch?node.tap():node.click();};
  const order=async g=>g.evaluate(t=>Array.from(t.tHead.rows[0].cells).filter(c=>!c.hidden).map(c=>c.dataset.colKey));
  const sync=async g=>{
    await g.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))));
    const issues=await g.evaluate(t=>{
      const headers=Array.from(t.tHead.rows[0].cells);
      const errors=[];
      for(const line of t.tBodies[0].rows){
        if(!line.hasAttribute('data-position'))continue;
        if(line.cells.length!==headers.length)errors.push('cell count');
        for(const [i,c] of Array.from(line.cells).entries()){
          const h=headers[i];
          const a=h.getBoundingClientRect(),b=c.getBoundingClientRect();
          if(h.dataset.colKey!==c.dataset.colKey||h.hidden!==c.hidden||
              Math.abs(a.width-b.width)>1||Math.abs(a.left-b.left)>1)errors.push([h.dataset.colKey,c.dataset.colKey,a.left,b.left]);
        }
      }
      if(headers.some(h=>h.querySelectorAll('.tc-button').length!==1))errors.push('duplicate control');
      return errors.slice(0,5);
    });
    assert.deepEqual(issues,[]);
  };
  const menuAction=async(g,key,name)=>{
    await hit(grip(g,key));await menu.waitFor();
    assert(await menu.evaluate(m=>{
      const r=m.getBoundingClientRect();
      return r.left>=0&&r.top>=0&&r.bottom<=innerHeight+1&&r.right<=innerWidth+1&&m.scrollWidth<=m.clientWidth+1;
    }),'The column menu must fit the viewport');
    await hit(menu.getByRole('button',{name,exact:true}));await menu.waitFor({state:'hidden'});await sync(g);
  };
  const add=async(name,base)=>{
    await fields.click();await panel.locator('#tf-new').click();
    await panel.locator('#tf-scope').selectOption('blocks');
    await input.fill(name+' = '+base+' + height');await input.press('Enter');
    await first(main).locator('td[data-formula="'+name+'"]').filter({hasText:String(base)}).waitFor();
    await sync(main);
  };
  const branch=async name=>hit(ws.locator('details.sheet-branch[data-branch="'+name+'"] > summary:visible').first());
  const open=async g=>hit(first(g).locator(':scope > td:first-child .index-browser-disclosure'));
  const current=()=>panel.evaluate(e=>{
    const c=window.GatewayTableColumns,t=e.querySelector('[data-sheet-kind=blocks] .sheet-grid');
    const columns=['height','block_hash','transaction_count','formula:Double','formula:Plus','length','offset'];
    return {visible:c.fields('blocks',columns),header:Array.from(t.tHead.rows[0].cells).filter(h=>!h.hidden).map(h=>h.dataset.colKey)};
  });
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await first(main).waitFor();await sync(main);
    await add('Double',11);await add('Plus',23);
    const normal=['height','block_hash','transaction_count','formula:Double','formula:Plus'];
    assert.deepEqual(await order(main),normal);
    if(touch)await menuAction(main,'formula:Plus','Move left');
    else{
      const origin=column(main,'formula:Plus').locator('.sheet-sort');
      const destination=column(main,'formula:Double').locator('.sheet-sort');
      const a=await origin.boundingBox(),b=await destination.boundingBox();
      const before=await input.inputValue();
      await page.mouse.move(a.x+8,a.y+8);await page.mouse.down();
      await page.mouse.move(b.x+8,b.y+8,{steps:12});await page.mouse.up();
      assert.equal(await input.inputValue(),before,'Dragging a formula must not edit it');
    }
    const reordered=['height','block_hash','transaction_count','formula:Plus','formula:Double'];
    assert.deepEqual(await order(main),reordered);await sync(main);
    await grip(main,'formula:Plus').press('Alt+ArrowLeft');
    assert.deepEqual(await order(main),['height','block_hash','formula:Plus','transaction_count','formula:Double']);
    await menuAction(main,'formula:Double','Hide column');
    await fields.click();
    const check=chooser.getByRole('checkbox',{name:'Show Double',exact:true});
    assert(!await check.isChecked());await check.check();await chooser.getByRole('button',{name:'Close',exact:true}).click();
    assert(await column(main,'formula:Double').isVisible());
    await menuAction(main,'block_hash','Hide column');
    const visible=['height','formula:Plus','transaction_count','formula:Double'];
    assert.deepEqual(await current(),{header:visible,visible});
    await hit(first(main).locator('td[data-formula="Plus"]'));
    assert.equal(await input.inputValue(),'Plus = 23 + height');
    await input.fill('More = 37 + height');await input.press('Enter');
    await panel.getByRole('button',{name:'Rename this field',exact:true}).click();
    await first(main).locator('td[data-formula="More"]').filter({hasText:'37'}).waitFor();
    await sync(main);
    assert.equal(await first(main).locator('td[data-formula="Plus"]').count(),0);
    await open(main);await branch('headers');
    await menuAction(header,'previous_hash','Move left');
    assert.deepEqual((await order(header)).slice(0,3),['previous_hash','version','merkle_root']);
    await branch('transactions');await first(tx).waitFor();
    await sync(main);await sync(header);
    await menuAction(tx,'version','Move left');
    assert.deepEqual((await order(tx)).slice(0,3),['tx_index','version','txid']);
    await open(tx);await branch('outputs');await first(out).waitFor();
    await menuAction(out,'script_pubkey','Move left');
    assert.deepEqual(await order(out),['output_index','script_pubkey','value_sats']);
    await menuAction(out,'value_sats','Hide column');
    await menuAction(out,'output_index','Show Value (sats)');
    await hit(column(out,'value_sats').locator('.sheet-sort'));
    await out.locator(':scope > thead th[data-field="value_sats"][aria-sort]').waitFor();
    await sync(out);
    const final=await order(main);
    await page.reload({waitUntil:'domcontentloaded'});await first(main).waitFor();
    await first(main).locator('td[data-formula="More"]').filter({hasText:'37'}).waitFor();
    assert.deepEqual(await order(main),final);await sync(main);
    await open(main);await branch('headers');
    assert.deepEqual((await order(header)).slice(0,3),['previous_hash','version','merkle_root']);
    await menuAction(header,'previous_hash','Reset column order');
    assert.deepEqual((await order(header)).slice(0,3),['version','previous_hash','merkle_root']);
    assert.deepEqual(await order(main),final);
    await menuAction(main,'height','Show Block hash');
    assert((await order(main)).includes('block_hash'));

    // A mixed lookup page may lose a column, then regain it. Use the same
    // in-app layout manager with a disposable result table and no writes.
    const result=await panel.evaluate(root=>{
      const ui=window.GatewayTableColumns,dialog=document.createElement('dialog'),life=new AbortController();
      const table=document.createElement('table'),scope='secondary:layout-test';
      dialog.append(table);root.append(dialog);dialog.showModal();
      const keys=['inspect','value','height','tx_index'];
      function render(keys){
        table.replaceChildren();
        const head=table.createTHead().insertRow(),line=table.createTBody().insertRow();
        for(const k of keys){
          const th=document.createElement('th');th.textContent=k;head.append(th);
          line.insertCell().textContent='row-'+k;
        }
        ui.attach({table,scope,keys,locked:['inspect'],signal:life.signal});
      }
      const read=()=>Array.from(table.tBodies[0].rows[0].cells).filter(c=>!c.hidden).map(c=>c.textContent);
      const choose=(key,label)=>{
        table.querySelector('th[data-col-key="'+key+'"] .tc-button').click();
        const menu=dialog.querySelector('.tc-pop:popover-open');
        Array.from(menu.querySelectorAll('button')).find(b=>b.textContent===label).click();
      };
      try{
        render(keys);choose('height','Move left');choose('value','Hide column');
        const first=read(),visible=ui.visible(scope,keys.slice(1));
        render(['inspect','value','tx_index']);
        const next=read();
        render(keys);
        const restored=read();
        choose('inspect','Show value');
        return {first,visible,next,restored,shown:read()};
      }finally{life.abort();dialog.close();dialog.remove();}
    });
    assert.deepEqual(result.first,['row-inspect','row-height','row-tx_index']);
    assert.deepEqual(result.visible,['height','tx_index']);
    assert.deepEqual(result.next,['row-inspect','row-tx_index']);
    assert.deepEqual(result.restored,result.first);
    assert.deepEqual(result.shown,['row-inspect','row-height','row-value','row-tx_index']);
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'Table column drag/menu, keyboard, formula edits, nested scopes, header, aligned cells and persistence');
  }catch(e){
    console.error({width,errors,status:await ws.locator('#tf-status').allTextContents(),grid:await order(main).catch(()=>[])});
    throw e;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER||'msedge';
  const browser=await chromium.launch(['chrome','msedge'].includes(exe)?{channel:exe}:{executablePath:exe});
  try{for(const width of [1360,320])await check(browser,width);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
