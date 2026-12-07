'use strict';

// Exercise the shipped snapshot, projection UI and disk-only reopen together.
// Usage: node scripts/test-table-sparse-restart.js <portable directory>
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const {spawn} = require('node:child_process');
const {chromium} = require(path.join(os.homedir(), '.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
const folder = path.resolve(process.argv[2]);
const executable = path.join(folder, 'GatewayClient.exe');
const height = 908657;

async function main() {
  const tempRoot = await fs.realpath(os.tmpdir());
  const profile = await fs.mkdtemp(path.join(tempRoot, 'gateway-table-restart-'));
  let child, runtime, browser;
  async function start() {
    child = spawn(executable, ['-data',profile,'-background','-no-tray','-http','127.0.0.1:0'],
      {cwd:folder,windowsHide:true,stdio:'ignore'});
    const started = Date.now();
    while (Date.now() - started < 60_000 && child.exitCode === null) {
      try {
        const info = JSON.parse(await fs.readFile(path.join(profile,'runtime.json'),'utf8'));
        if (info.pid === child.pid && (await fetch(info.url+'/api/v1/runtime/ping')).ok) {runtime=info;return;}
      } catch {}
      await sleep(200);
    }
    throw Error('Disposable Gateway did not start.');
  }
  async function stop() {
    if (!child || child.exitCode !== null) return;
    if (runtime && runtime.pid === child.pid) await fetch(runtime.url+'/api/v1/runtime/quit',
      {method:'POST',headers:{'Content-Type':'application/json','X-Gateway-Token':runtime.token},body:'{}'}).catch(()=>{});
    for (let i=0;i<100 && child.exitCode===null;i++) await sleep(100);
    if (child.exitCode===null) {child.kill();await new Promise(resolve=>child.once('exit',resolve));}
    runtime=null;
  }
  try {
    const raw = await fs.readFile(path.join(__dirname,'../experiment-b/fixtures/908657.raw'));
    const sha = bytes => crypto.createHash('sha256').update(bytes).digest();
    const hash = sha(sha(raw.subarray(0,80))).reverse().toString('hex');
    await fs.writeFile(path.join(profile,'settings.json'), JSON.stringify({headers_paused:true,network_disabled:true,
      core_disabled:true,core_mount_disabled:true,onboarded:true,share_cache:false,privacy_mode:true}));
    const source = path.join(profile,'indexes','sources',hash+'.block');
    await fs.mkdir(path.dirname(source),{recursive:true});
    await fs.writeFile(source,raw);
    await start();
    browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge',headless:true});
    const page=await browser.newPage({viewport:{width:1340,height:850}});
    page.setDefaultTimeout(25_000);
    const acquisitions=[];
    page.on('request',r=>{if(r.url().endsWith('/api/v1/table/block/fetch'))acquisitions.push(r.postDataJSON());});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));
    const get=async route=>{
      const r=await page.request.get(runtime.url+route);
      assert.equal(r.status(),200,await r.text());return r.json();
    };
    const src=await get('/api/v1/table/block?height='+height+'&view=outputs&tx_index=2');
    assert.equal(src.authority,'shipped_block_hashes');
    assert.equal(src.verification.header_chain_match,false);
    const expected=src.rows[1];
    assert.equal(expected.output_index,1);
    const timingsMs={};
    async function timed(name,action) {
      const start=performance.now();
      await action();
      timingsMs[name]=Math.round(performance.now()-start);
    }
    const click=name=>page.getByRole('button',{name,exact:true}).click();
    const table=name=>page.getByRole('table',{name,exact:true});
    const rows=name=>table(name).locator(':scope > tbody > tr[data-position]');
    const footer=name=>name==='Blocks'?page.locator('.sheet-listing > .sheet-footer'):
      page.locator('.btc-sheet:has(> .sheet-scroll > table[aria-label="'+name+'"]) > .sheet-footer');
    const footerButton=(name,label)=>footer(name).getByRole('button',{name:label,exact:true});
    const positions=name=>rows(name).evaluateAll(list=>list.map(tr=>Number(tr.dataset.position)));
    const first=(name,n)=>rows(name).first().and(page.locator('tr[data-position="'+n+'"]')).waitFor();
    async function openFilter(name,column) {
      const header=table(name).locator(':scope > thead');
      const trigger=header.getByRole('button',{name:'Filter '+name+' by '+column,exact:true});
      await trigger.click();
      const form=page.locator('.sheet-filter-menu:visible');
      await form.waitFor();
      assert.equal(await form.count(),1);
      assert.equal(await form.locator('select[aria-label="Filter '+name+' by"]').count(),0);
      return form;
    }
    async function apply(name,column,label,from,to) {
      const form=await openFilter(name,column);
      await form.getByLabel(label+' from',{exact:true}).fill(String(from));
      await form.getByLabel(label+' to',{exact:true}).fill(String(to));
      await form.getByRole('button',{name:'Apply '+name,exact:true}).click();
    }
    const hashes=await fs.readFile(path.join(folder,'bootstrap','hashes-mainnet.bin'));
    const count=hashes.length/32;
    assert(Number.isInteger(count) && count>height);
    const hashAt=i=>Buffer.from(hashes.subarray(i*32,i*32+32)).reverse().toString('hex');
    // Compare the global sort against the packaged wire-order records, independent of the API.
    let min=0,max=0;
    for(let i=1;i<count;i++) {
      for(let j=31;j>=0;j--) {
        const d=hashes[i*32+j]-hashes[min*32+j];
        if(d<0) min=i;
        if(d) break;
      }
      for(let j=31;j>=0;j--) {
        const d=hashes[i*32+j]-hashes[max*32+j];
        if(d>0) max=i;
        if(d) break;
      }
    }
    const total=n=>page.locator('.sheet-page-status').filter({hasText:'of '+n.toLocaleString('en-US')}).waitFor();
    await timed('openBlocks',async()=>{
      await page.goto(runtime.url+'/indexes?embedded=1#table');
      await first('Blocks',0);
      await total(count);
    });
    assert((await rows('Blocks').count())<count);
    const blocks=page.getByRole('table',{name:'Blocks',exact:true});
    assert.equal(await blocks.getByRole('checkbox').count(),0);
    assert.equal(await blocks.locator(':scope > thead .sheet-column-scroll').count(),0,'No extra scrollbar in the block header');
    const hashCell=blocks.locator(':scope > tbody > tr[data-position="0"] > td').nth(1);
    assert.equal(await hashCell.locator('button').count(),0,'No redundant expansion control after the hash');
    assert.equal(await hashCell.innerText(),hashAt(0));
    const grip=blocks.locator(':scope > thead .sheet-resize').first();
    await blocks.locator('colgroup col').first().waitFor({state:'attached'});
    const width=()=>grip.evaluate(g=>g.parentElement.offsetWidth);
    const startWidth=await width(), box=await grip.boundingBox();
    await page.mouse.move(box.x+box.width/2,box.y+box.height/2);
    await page.mouse.down();
    await page.mouse.move(box.x+box.width/2+66,box.y+box.height/2,{steps:5});
    await page.mouse.up();
    assert((await width())>=startWidth+60,'Drag widens Height');
    await grip.dblclick();
    await page.waitForFunction(expected=>Math.abs(document.querySelector('.sheet-resize').parentElement.offsetWidth-expected)<2,startWidth);
    for(const column of ['Height','Block hash','Transactions','Bytes','Offset','Version','Previous hash','Merkle root','Timestamp','Bits','Nonce']){
      for(const action of ['Sort','Filter'])
        assert.equal(await blocks.getByRole('button',{name:action+' Blocks by '+column,exact:true}).count(),1,column);
    }
    const blockFilter=await openFilter('Blocks','Transactions');
    await blockFilter.getByLabel('Blocks minimum',{exact:true}).fill('3113');
    await blockFilter.getByLabel('Blocks maximum',{exact:true}).fill('3113');
    await timed('filterByTransactions',async()=>{await click('Apply Blocks');await first('Blocks',height);});
    assert.deepEqual(await positions('Blocks'),[height]);
    const utcDay=new Date(raw.readUInt32LE(68)*1000).toISOString().slice(0,10);
    const dateFilter=await openFilter('Blocks','Timestamp');
    await dateFilter.getByLabel('Blocks minimum').fill(utcDay);
    await dateFilter.getByLabel('Blocks maximum').fill(utcDay);
    const dated=page.waitForResponse(r=>r.url().includes('min.timestamp=')&&r.url().includes('min.transaction_count='));
    await click('Apply Blocks');
    assert.equal((await (await dated).json()).total,1);
    await total(1);
    assert.equal(await blocks.locator(':scope > thead th[data-filtered]').count(),2);
    const hashFilter=await openFilter('Blocks','Block hash');
    await hashFilter.getByLabel('Block hash match').selectOption('equals');
    await hashFilter.getByLabel('Blocks contains').fill(hashAt(height-1));
    await click('Apply Blocks');
    await page.locator('.sheet-page-status').filter({hasText:'No matches'}).waitFor();
    await openFilter('Blocks','Block hash');
    await click('Clear Blocks Block hash filter');
    await first('Blocks',height);
    assert.equal(await blocks.locator(':scope > thead th[data-filtered]').count(),2);
    await footerButton('Blocks','Reset Blocks').click();await first('Blocks',0);
    await timed('sortByTimestamp',async()=>{await click('Sort Blocks by Timestamp');await first('Blocks',height);});
    await footerButton('Blocks','Reset Blocks').click();await first('Blocks',0);
    await timed('blockRange',async()=>{
      await apply('Blocks','Height','Block height',height-1,height+1);
      await first('Blocks',height-1);
    });
    assert.deepEqual(await positions('Blocks'),[height-1,height,height+1]);
    assert((await rows('Blocks').nth(1).innerText()).includes(hash));
    await page.evaluate(()=>timeline.focus(171,true));
    await blocks.locator(':scope > tbody > tr[data-position="171"][aria-current="true"]').waitFor({timeout:6000});
    await footerButton('Blocks','Return to Blocks filters').click();
    await first('Blocks',height-1);
    assert.deepEqual(await positions('Blocks'),[height-1,height,height+1]);
    await timed('resetBlocks',async()=>{
      await footerButton('Blocks','Reset Blocks').click();
      await first('Blocks',0);
      await total(count);
    });
    const sortHashes=()=>click('Sort Blocks by Block hash');
    await timed('hashAscending',async()=>{await sortHashes();await first('Blocks',min);});
    await timed('hashDescending',async()=>{await sortHashes();await first('Blocks',max);});
    const sorted=await positions('Blocks');
    assert(sorted.length>1);
    for(let i=1;i<sorted.length;i++) assert(hashAt(sorted[i-1])>hashAt(sorted[i]));
    assert((await rows('Blocks').first().innerText()).includes(hashAt(max)));
    await timed('openDenseBlock',async()=>{
      await page.goto(runtime.url+'/indexes?embedded=1&height='+height+'#table');
      await first('Transactions',0);
      await total(3113);
    });
    const panel=page.locator('#indexed-fields-panel');
    assert.equal(await panel.locator('.sheet-mode,.sheet-mode-hint:visible,h1').count(),0);
    for(const name of ['Blocks','Transactions']){
      assert.equal(await table(name).locator(':scope > thead > tr').count(),1);
      assert.equal(await table(name).locator(':scope > thead .sheet-toolbar').count(),0);
      for(const label of ['Previous '+name,'Next '+name])
        assert(await footerButton(name,label).isVisible(),label);
    }
    assert(await footerButton('Blocks','Build recipe').isVisible());
    // Follow the open block through its transactions, then into the following blocks.
    const sticky=await panel.evaluate(async scroller=>{
      const frame=()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      const grid=name=>scroller.querySelector('table[aria-label="'+name+'"]');
      const block=grid('Blocks'),tx=grid('Transactions');
      const rect=node=>node.getBoundingClientRect();
      const top=rect(scroller).top+scroller.clientTop;
      const bottom=top+scroller.clientHeight;
      const footer=scroller.querySelector('.sheet-listing > .sheet-footer');
      const bar=footer.querySelector('.sheet-bottom-scroll');
      const measure=table=>{
        const heading=rect(table.tHead.querySelector('th[scope=col]'));
        return {x:heading.left,y:heading.top,end:heading.bottom};
      };
      const wrap=block.closest('.sheet-scroll');
      const scroll=async (y,left=0)=>{
        scroller.scrollTop=y;
        wrap.scrollLeft=left;
        await frame();
        return {left:wrap.scrollLeft,y:scroller.scrollTop,blocks:measure(block),tx:measure(tx),
          footer:rect(footer).bottom,barTop:rect(bar).top,barBottom:rect(bar).bottom,barLeft:bar.scrollLeft};
      };
      const {scrollTop}=scroller,{scrollLeft}=wrap;
      try {
        const middle=await scroll(scrollTop+rect(tx).top-top+140);
        const moved=await scroll(middle.y+150);
        const after=await scroll(moved.y+rect(tx.closest('.btc-sheet')).bottom-top+10);
        const sideways=await scroll(after.y+60,180);
        return {top,bottom,middle,moved,after,sideways};
      } finally {await scroll(scrollTop,scrollLeft);}
    });
    const {top,bottom,middle,moved,after,sideways}=sticky;
    assert(middle.y>0 && moved.y>middle.y && after.y>moved.y && sideways.left>0);
    for(const [name,a,b] of [['Transactions',middle.tx,moved.tx],['Blocks',after.blocks,sideways.blocks]]){
      assert(Math.abs(a.y-top)<2 && a.y<a.end,name+' heading at panel top');
      assert(Math.abs(a.x-b.x)<2 && Math.abs(a.y-b.y)<2,name+' stays pinned');
    }
    for(const view of [middle,moved,after,sideways]){
      assert(Math.abs(view.footer-bottom)<2,'Blocks footer stays at the panel bottom');
      assert(view.barTop>=top && view.barBottom>view.barTop && view.barBottom<=bottom+1,'Blocks scrollbar stays in view');
      assert(Math.abs(view.barTop-middle.barTop)<2,'Blocks scrollbar stays pinned');
      assert(Math.abs(view.barLeft-view.left)<2,'Blocks scrollbar follows the grid');
    }
    assert(middle.blocks.end<=top+1,'Transactions replaces Blocks at the top');
    assert(after.tx.end<=top+1,'Transactions releases its header at the section boundary');
    assert.equal(acquisitions.length,0,'Retained blocks and sort/filter should not fetch');
    assert.equal(await page.locator('.table-saved-block:visible').count(),0);
    assert.equal(await page.getByText('Fetch block bytes').count(),0);
    await timed('transactionRange',async()=>{
      await apply('Transactions','Transaction','Transaction',1,3);
      await first('Transactions',1);
    });
    assert.deepEqual(await positions('Transactions'),[1,2,3]);
    await timed('transactionDescending',async()=>{
      await click('Sort Transactions by Transaction');
      await first('Transactions',3);
    });
    assert.deepEqual(await positions('Transactions'),[3,2,1]);
    const txFilter=await openFilter('Transactions','Outputs');
    await txFilter.getByLabel('Transactions minimum',{exact:true}).fill('2');
    await txFilter.getByLabel('Transactions maximum',{exact:true}).fill('2');
    await timed('filterOutputCount',async()=>{
      await click('Apply Transactions');
      await first('Transactions',2);
    });
    assert.deepEqual(await positions('Transactions'),[2]);
    await timed('resetTransactions',async()=>{
      await footerButton('Transactions','Reset Transactions').click();
      await first('Transactions',0);
      await total(3113);
    });
    await timed('openOutputs',async()=>{
      const row=page.getByRole('table',{name:'Transactions',exact:true}).locator(':scope > tbody > tr[data-position="2"]');
      const arrow=row.getByRole('button',{name:'Transaction 2',exact:true});
      const number=row.locator('td').first().locator('.sheet-value > span').last();
      assert.equal(await number.textContent(),'2.'+height);
      await number.hover();
      assert.equal(await number.evaluate(n=>getComputedStyle(n.closest('td')).outlineStyle),'solid');
      assert.equal(await arrow.evaluate(n=>getComputedStyle(n,'::before').content.includes(String.fromCodePoint(0x25b8))),true);
      await number.click();
      assert.equal(await arrow.getAttribute('aria-expanded'),'true','One click on the locator expands');
      await row.locator('td').first().click({position:{x:3,y:10}});
      assert.equal(await arrow.getAttribute('aria-expanded'),'false','Clicking the cell padding collapses');
      assert.equal(await row.getAttribute('aria-current'),'true');
      const other=row.locator('td').nth(2);
      await other.click();
      assert.equal(await arrow.getAttribute('aria-expanded'),'false','Different cell only selects');
      await other.click();
      assert.equal(await arrow.getAttribute('aria-expanded'),'true','Second click expands');
      assert.equal(await arrow.evaluate(n=>getComputedStyle(n,'::before').content.includes(String.fromCodePoint(0x25be))),true);
      await page.getByRole('button',{name:'Output 1 · transaction 2',exact:true}).waitFor();
    });
    const output=page.getByRole('table',{name:'Outputs',exact:true});
    assert.equal(await output.getByRole('checkbox').count(),0);
    const point=()=>page.evaluate(()=>timeline.getNavigationPoint().address);
    assert.equal(await point(),'2.'+height+'.bitcoin');
    const outputRow=output.locator(':scope > tbody > tr[data-position="1"]');
    assert.equal(await outputRow.locator('td').first().innerText(),'1.2.'+height);
    const firstInput=page.getByRole('table',{name:'Inputs',exact:true}).locator(':scope > tbody > tr[data-position="0"] > td').first();
    await firstInput.waitFor();
    assert.equal(await firstInput.innerText(),'i0.2.'+height);
    await outputRow.locator('td').nth(1).click();
    assert.equal(await point(),'1.2.'+height+'.bitcoin');
    await page.locator('#timeline-explorer-tx-detail[data-focus-kind="output"]').waitFor({state:'attached',timeout:6000});
    assert.equal(await outputRow.getAttribute('aria-current'),'true');
    await click('Previous output');
    await output.locator(':scope > tbody > tr[data-position="0"][aria-current="true"]').waitFor({timeout:5000});
    assert.equal(await point(),'0.2.'+height+'.bitcoin');
    await click('Next output');
    await output.locator(':scope > tbody > tr[data-position="1"][aria-current="true"]').waitFor({timeout:5000});
    const parentRow=page.getByRole('table',{name:'Transactions',exact:true}).locator(':scope > tbody > tr[data-position="2"]');
    const parentCell=parentRow.locator('td').nth(2);
    await parentCell.click();
    assert.equal(await output.count(),0,'Clicking the parent after selecting a child collapses it');
    assert.equal(await point(),'2.'+height+'.bitcoin');
    await parentCell.click();
    await outputRow.waitFor();
    await parentCell.click();
    assert.equal(await output.count(),0,'Clicking the same cell again collapses it');
    await click('Transaction 2');
    await outputRow.waitFor();
    const seams=await panel.evaluate(root=>{
      const box=node=>node.getBoundingClientRect();
      return ['Transactions','Inputs','Outputs'].map(name=>{
        const wrap=root.querySelector('table[aria-label="'+name+'"]').parentElement;
        const inside=wrap.closest('.sheet-inside');
        const sheet=wrap.closest('.btc-sheet');
        const before=name==='Outputs'?sheet.previousElementSibling:
          inside.closest('tr.sheet-extra').previousElementSibling;
        const footer=sheet.querySelector(':scope > .sheet-footer');
        // A pinned footer can move visually while its full height remains in the section's flow.
        const border=getComputedStyle(sheet);
        if(parseFloat(border.borderLeftWidth)<2||parseFloat(border.borderRightWidth)<2||parseFloat(border.borderBottomWidth)<2)throw Error('Missing frame on '+name);
        return {name,gap:box(sheet).top-box(before).bottom,footerGap:box(sheet).bottom-box(wrap).bottom-box(footer).height-parseFloat(border.borderBottomWidth),
          inset:box(sheet).left-box(inside).left,
          right:box(inside).right-box(sheet).right};
      });
    });
    for(const row of seams){
      assert(Math.abs(row.gap)<1&&Math.abs(row.footerGap)<1&&Math.abs(row.right)<1&&Math.abs(row.inset-3)<1,JSON.stringify(row));
    }
    for(const name of ['Blocks','Transactions','Inputs','Outputs']){
      const grid=page.getByRole('table',{name,exact:true});
      await grid.locator(':scope > tbody > tr[data-position]').first().waitFor();
      const scroll=await grid.evaluate(async table=>{
        const wrap=table.parentElement,frame=()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)));
        const bar=wrap.closest('.btc-sheet').querySelector(':scope > .sheet-footer > .sheet-bottom-scroll')
          ||wrap.closest('.sheet-listing').querySelector(':scope > .sheet-footer > .sheet-bottom-scroll');
        const others=Array.from(document.querySelectorAll('.sheet-scroll')).filter(n=>n!==wrap);
        await frame();
        const before=others.map(n=>n.scrollLeft),start=wrap.scrollLeft;
        const center=n=>n.getBoundingClientRect().top+n.offsetHeight/2;
        const result={wide:wrap.scrollWidth>wrap.clientWidth,hidden:bar.hidden,
          aligned:Math.abs(center(bar)-center(bar.nextElementSibling.querySelector('button:not([hidden])')))<2,
          native:getComputedStyle(wrap).scrollbarWidth};
        bar.scrollLeft=80;await frame();
        result.synced=wrap.scrollLeft===bar.scrollLeft&&bar.scrollLeft>0;
        result.isolated=others.every((n,i)=>n.scrollLeft===before[i]);
        wrap.scrollLeft=start;await frame();result.reverse=bar.scrollLeft===start;
        return result;
      });
      assert.equal(scroll.native,'none',name+' has no second scrollbar');
      assert.equal(scroll.hidden,!scroll.wide);
      assert(!scroll.wide||(scroll.aligned&&scroll.synced&&scroll.isolated&&scroll.reverse),name+JSON.stringify(scroll));
    }
    await footerButton('Blocks','Build recipe').click();
    await click('Output 1 · transaction 2');
    await first('Script tokens',0);
    const tokens=page.getByRole('table',{name:'Script tokens',exact:true});
    const tokenBytes=await tokens.locator(':scope > tbody > tr[data-position] > td:nth-child(3) .sheet-hex').allTextContents();
    assert.equal(tokenBytes.join(''),expected.script_pubkey);
    const firstToken=tokens.getByRole('checkbox',{name:'Keep token_bytes from Output 1 · transaction 2 · token 0',exact:true});
    await firstToken.check();
    const tokenDraft=page.locator('.table-field-draft').filter({hasText:'Script token 0'});
    await tokenDraft.waitFor();
    await click('Sort Script tokens by Token');
    await first('Script tokens',tokenBytes.length-1);
    assert(await firstToken.isChecked());
    await firstToken.uncheck();
    await click('Output 1 · transaction 2');
    for(const field of ['value_sats','script_pubkey']) {
      await output.getByRole('checkbox',{name:'Keep '+field+' from Output 1 · transaction 2',exact:true}).check();
    }
    const savedPromise=page.waitForResponse(r=>r.url().endsWith('/api/v1/table/result') && r.request().method()==='POST');
    await page.getByRole('button',{name:'Save fields for this block',exact:true}).click();
    const saved=await savedPromise;assert.equal(saved.status(),200,await saved.text());
    const rowsPath='/api/v1/table/saved?height='+height+'&block_hash='+hash;
    const snapshot=await get(rowsPath);
    assert.equal(snapshot.total,1);
    const row=snapshot.rows[0];
    assert.deepEqual(row.fields,{value_sats:expected.value_sats,script_pubkey:expected.script_pubkey});
    assert.equal(row.tx_index,2);assert.equal(row.output_index,1);assert.equal(row.txid,src.txid);
    assert.equal((await get(rowsPath+'&output_index=0&tx_index=2')).total,0);
    await click('Back to table');
    assert.equal(await blocks.getByRole('checkbox').count(),0);
    await footerButton('Blocks','Build recipe').click();
    const blockLine=blocks.locator(':scope > tbody > tr[data-position="'+height+'"]');
    for(const key of ['timestamp','transaction_count']){
      await blockLine.getByRole('checkbox',{name:'Keep '+key+' from Block '+height,exact:true}).check();
    }
    const draft=page.locator('.table-field-draft').filter({hasText:'timestamp, transaction_count'});
    const savedBlock=page.waitForResponse(r=>r.url().endsWith('/api/v1/table/result'));
    await draft.getByRole('button',{name:'Save fields for this block',exact:true}).click();
    const response=await savedBlock;
    assert.equal(response.status(),200,await response.text());
    const combined=await get(rowsPath);
    assert.equal(combined.total,2);
    assert(combined.rows.some(r=>r.fields.timestamp===raw.readUInt32LE(68)&&r.fields.transaction_count===3113));
    assert.equal(await panel.locator('#index-browser-producer').count(),0);
    await draft.getByRole('button',{name:'View saved fields'}).click();
    const workbench=page.frameLocator('#recipe-workbench');
    await workbench.locator('#saved-results').waitFor({timeout:7000});
    await workbench.locator('#saved-results').getByText('3113',{exact:true}).first().waitFor({timeout:6000});
    assert.equal(await workbench.locator('#index-browser-height').inputValue(),String(height));
    await workbench.locator('#test-mode').click();
    await workbench.locator('#recipe').fill('blocks\ntransactions\nselect txid');
    await workbench.locator('#height').fill(String(height));
    await workbench.locator('#run').click();
    const firstResult=workbench.locator('#result-rows tbody tr').first();
    await firstResult.waitFor({timeout:8000});
    const testText=await firstResult.innerText();
    await workbench.locator('#saved-mode').click();
    await workbench.locator('#index-browser-producer').waitFor();
    await workbench.locator('#test-mode').click();
    assert.equal(await firstResult.innerText(),testText);
    const before=(await get('/api/v1/status'));assert.equal(before.header_count,0);
    await stop();
    await fs.unlink(source); // Only the fixture installed into this new profile.
    await start();
    assert.equal((await get('/api/v1/table/block?height='+height)).state,'missing_body');
    assert.deepEqual((await get(rowsPath)).rows,combined.rows);
    await page.goto(runtime.url+'/indexes?embedded=1&height='+height+'#table');
    await page.getByRole('button',{name:'Retry',exact:true}).waitFor();
    await page.evaluate(({recipeId,height})=>window.dispatchEvent(new CustomEvent('gateway:show-collection',{detail:{recipeId,height,collection:'script_pubkey'}})),{recipeId:row.index,height});
    const solo=page.locator('.sheet-collection');
    await solo.getByText(expected.script_pubkey,{exact:true}).first().waitFor();
    assert.equal(await page.getByText(/Recipe coverage/).count(),0);
    assert.equal(await page.locator('#index-browser-coverage').count(),0);
    const savedPosition=solo.locator('tbody tr').first().locator('td').first();
    assert.equal(await savedPosition.evaluate(td=>td.firstChild.textContent),'1.2.'+height);
    await page.getByRole('button',{name:'Retry',exact:true}).waitFor();
    assert.deepEqual(acquisitions,[{height,block_hash:hash}]);
    assert.equal(await page.getByText('Fetch block bytes').count(),0);
    await page.getByRole('tab',{name:'Recipes',exact:true}).click();
    const editor=page.frameLocator('#recipe-workbench');
    await editor.locator('#saved-mode').click();
    await editor.locator('#index-browser-producer').selectOption(row.index);
    await editor.locator('#index-browser-height').fill(String(height));
    await editor.getByRole('button',{name:'Show block'}).click();
    const savedTable=editor.locator('#saved-results');
    for(const name of ['Transaction 2','Outputs','Output 1'])await savedTable.getByRole('button',{name,exact:true}).click({timeout:6000});
    await savedTable.getByText(String(expected.value_sats),{exact:true}).first().waitFor({timeout:6000});
    assert.deepEqual(acquisitions,[{height,block_hash:hash}]);
    await editor.locator('#test-mode').click();
    await editor.locator('#recipe').fill('blocks\ntransactions\noutputs\nselect value_sats script_pubkey');
    await editor.locator('#register-index-recipe').click();
    await editor.locator('#recipe-name').fill('Output amounts and scripts');
    await editor.locator('#save-and-add-track').click();
    const feedback=editor.locator('#registration-feedback');
    await feedback.filter({hasText:/Added to the timeline|failed/i}).waitFor();
    assert.match(await feedback.innerText(),/Added to the timeline/);
    await editor.locator('#add-saved-track').click();
    await feedback.filter({hasText:/Already on the timeline|failed/i}).waitFor();
    assert.match(await feedback.innerText(),/Already on the timeline/);
    await page.reload();
    await page.locator('#index-timeline').getByText('Output amounts and scripts',{exact:true}).first().waitFor({state:'attached'});
    assert.deepEqual(errors,[]);
    console.log(JSON.stringify({editorTrackReopened:true,height,transaction:row.tx_index,output:row.output_index,amount:row.fields.value_sats,
      savedRows:combined.total,headerCount:before.header_count,reopenedOffline:true,hashCount:count,timingsMs}));
  } finally {
    if (browser) await browser.close();
    await stop();
    const real=await fs.realpath(profile);
    if (path.dirname(real)===tempRoot && path.basename(real).startsWith('gateway-table-restart-')) {
      await fs.rm(real,{recursive:true,force:true});
    }
  }
}
main().catch(e=>{console.error(e);process.exitCode=1;});
