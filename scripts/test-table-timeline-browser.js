'use strict';
// node scripts/test-table-timeline-browser.js http://127.0.0.1:PORT [--hierarchy-only] [--width=320]
// The standard pass exercises desktop and touch. Run --width=320 separately
// for narrow phones when the portable fixture sets a per-process time limit.
// Use a disposable portable profile. Each viewport gets a blank browser
// profile. Only reads, including an explicit Genesis lookup, reach the
// server. Category names live in an isolated fixture. The browser owns placement.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const base=new URL(process.argv[2]),hierarchyOnly=process.argv.includes('--hierarchy-only');
const size=process.argv.find(arg=>arg.startsWith('--width='));
const widths=size?[Number(size.split('=')[1])]:[1360,390];
assert(widths.every(width=>[1360,390,360,320].includes(width)));
assert(base.protocol==='http:'&&base.hostname==='127.0.0.1'&&base.port);
const groups=['blocks','headers','transactions','inputs','witnesses','outputs','script'];
const custom='custom:outputs:running sats';
const formula='Running sats = SUM_BEFORE(value_sats) + value_sats';

async function check(browser,width){
  const expectedPID=Number(process.env.GATEWAY_TRACK_TEST_PID);
  if(expectedPID>0){
    const ping=await (await fetch(new URL('/api/v1/runtime/ping',base))).json();
    assert.equal(ping.pid,expectedPID);
  }
  const touch=width<500;
  const context=await browser.newContext({baseURL:base.origin,viewport:{width,height:840},
    hasTouch:touch,isMobile:touch,serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage(),errors=[],reads=[],writes=[];
  // Old six-field disclosure settings must not open the new source or be
  // rewritten just by opening the workbook.
  const oldDisclosure=JSON.stringify(['blocks','headers']);
  await page.addInitScript(value=>{
    const key='gateway.table.track-disclosure.v1';
    if(!localStorage.getItem(key))localStorage.setItem(key,value);
  },oldDisclosure);
  let layout={revision:0,nodes:[]};
  page.on('pageerror',error=>errors.push(error.message));
  page.setDefaultTimeout(expectedPID>0?30000:12000);
  await context.route('**/*',route=>{
    const request=route.request(),url=new URL(request.url());
    if(url.origin!==base.origin)return route.abort();
    if(!hierarchyOnly&&url.pathname==='/api/v1/index/layout/hierarchy'){
      if(request.method()==='POST'){
        const {nodes,expected_revision}=request.postDataJSON();
        if(expected_revision!==layout.revision||!nodes.every(n=>n.kind==='category')){
          errors.push('Unexpected change to the profile hierarchy');
          return route.abort();
        }
        layout={revision:layout.revision+1,nodes};
      }
      return route.fulfill({json:layout});
    }
    if(request.method()==='POST'&&['/api/v1/navigate','/api/v1/flow'].includes(url.pathname)){
      reads.push(url.pathname);
      return route.continue();
    }
    if(expectedPID>0&&request.method()==='POST'&&url.pathname==='/api/v1/table/block/fetch'){
      const data=request.postDataJSON();
      if(data.height===0&&data.block_hash==='000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f'){
        reads.push(url.pathname);return route.continue();
      }
    }
    if(!['GET','HEAD'].includes(request.method())){
      writes.push(request.method()+' '+url.pathname);
      return route.abort();
    }
    if(/^\/api\/v1\/table\/blocks?$/.test(url.pathname)||url.searchParams.has('scope'))
      reads.push(url.pathname+url.search);
    return route.continue();
  });
  const ws=page.frameLocator('#indexes-module'),field=name=>ws.locator('#tf-'+name);
  const tracks=ws.locator('.tf-tracks'),track=id=>tracks.locator('[data-track-id="'+id+'"]');
  const toggle=name=>tracks.locator('[data-track-group="'+name+'"] button.tf-branch-toggle').first();
  const click=el=>touch?el.tap():el.click();
  const center=el=>el.evaluate(n=>n.scrollIntoView({block:'center',inline:'nearest',behavior:'instant'}));
  const hitTrack=async el=>{await center(el);await click(el);};
  const grid=kind=>ws.locator('[data-sheet-kind="'+kind+'"] > .sheet-scroll > table');
  const row=(kind,pos=0)=>grid(kind).locator(':scope > tbody > tr[data-position="'+pos+'"]');
  const open=kind=>click(row(kind).locator(':scope > td > .sheet-value > .index-browser-disclosure'));
  const branch=kind=>click(ws.locator('details.sheet-branch[data-branch="'+kind+'"] > summary:visible').last());
  const collapse=ws.locator('#timeline-collapse'),scrubber=ws.locator('#timeline-compact-scrubber');
  const position=()=>tracks.evaluate(()=>timeline.getNavigationPoint().address);
  async function expand(name,visible=true){
    const button=toggle(name);
    await button.waitFor();
    if(await button.getAttribute('aria-expanded')!==String(visible))await hitTrack(button);
    assert.equal(await button.getAttribute('aria-expanded'),String(visible),name);
  }
  async function expandAll(){
    if(await collapse.getAttribute('aria-expanded')!=='true')await click(collapse);
    for(const name of groups)await expand(name);
  }
  const ids=()=>tracks.locator('[data-track-id]:not([data-source-field]):visible').evaluateAll(nodes=>nodes.map(n=>n.dataset.trackId));
  async function mirror(){
    const expected=[];
    for(const group of groups){
      const [fields,...others]=await grid(group).evaluateAll(tables=>tables.map(table=>[...table.tHead.rows[0].cells]
        .filter(c=>!c.hidden).map(c=>({key:c.dataset.field,formula:c.dataset.formula}))));
      assert(fields?.length,group+' table must be mounted');
      for(const other of others)assert.deepEqual(other,fields,'All '+group+' tables share their fields');
      if(group==='headers')continue;
      const prefix=group;
      for(const {key,formula} of fields){
        const id=formula?'custom:'+prefix+':'+formula.toLowerCase():prefix+'.'+key;
        expected.push([['blocks.height','blocks.block_hash'].includes(id)?'headers':group,id]);
      }
    }
    const source=tracks.locator('[data-track-id="source.block"][data-source-field="block"]');
    assert.equal(await source.count(),1);
    assert.equal(await source.locator('.tf-track-name').textContent(),'Raw blocks');
    assert.equal(await source.locator('canvas:visible').count(),1);
    const headers=track('source.header');
    assert.equal(await headers.count(),1);
    assert.equal(await headers.locator('.tf-branch-toggle').textContent(),'Headers');
    assert.equal(await headers.locator('canvas:visible').count(),1);
    assert.equal(await headers.evaluate(n=>n.closest('[data-track-children]').dataset.trackChildren),'blocks');
    assert.equal(await source.evaluate(n=>n.previousElementSibling?.dataset.trackChildren),'headers');
    assert.equal(await tracks.locator('[data-track-group="blocks"] canvas:visible').count(),1);
    assert.equal(await headers.locator('.tf-arm,.tf-live,.tf-range').count(),0);
    const identities=tracks.locator('[data-track-children="headers"] [data-track-id]');
    assert.deepEqual(await identities.evaluateAll(rows=>rows.map(n=>n.dataset.trackId)),['blocks.height','blocks.block_hash']);
    assert.equal(await identities.locator('.tf-arm,.tf-live,.tf-range,.tf-track-drag').count(),0);
    const checked=await headers.locator('canvas').getAttribute('data-coverage');
    for(const id of ['blocks.height','blocks.block_hash'])
      assert.equal(await track(id).locator('canvas').getAttribute('data-coverage'),checked);
    for(const key of ['version','previous_hash','merkle_root','timestamp','bits','nonce'])
      assert.equal(await track('blocks.'+key).count(),0);
    const actual=await tracks.locator('[data-track-id]:not([data-source-field]):visible').evaluateAll(nodes=>
      nodes.map(n=>[n.closest('[data-track-children]')?.dataset.trackChildren,n.dataset.trackId]));
    assert.deepEqual(actual,expected,'Non-header field tracks must mirror their visible Table columns');
    const repeated=await tracks.locator('[data-track-id]').evaluateAll(nodes=>{
      const ids=nodes.map(n=>n.dataset.trackId);
      return ids.filter((id,i)=>ids.indexOf(id)!==i);
    });
    assert.deepEqual(repeated,[],'Collapsed branches must not contain duplicate tracks');
    assert.equal(await tracks.locator('[data-track-id]:not([data-source-field]):visible canvas:visible').count(),expected.length);
  }
  async function fields(changes){
    await click(field('field-menu'));
    const chooser=field('field-chooser');
    for(const [name,checked] of Object.entries(changes)){
      await chooser.getByRole('searchbox').fill(name.split('.')[1]);
      const box=chooser.locator('input[data-field="'+name+'"]');
      assert.equal(await box.isChecked(),!checked,name);
      await click(box);
      assert.equal(await box.isChecked(),checked,name);
    }
    await click(chooser.getByRole('button',{name:'Close',exact:true}));
    await mirror();
  }
  async function newField(scope){
    await click(field('field-menu'));await click(field('new'));
    await field('scope').selectOption(scope);
  }
  async function preset(name,count){
    await click(field('field-menu'));
    const chooser=field('field-chooser');
    await click(chooser.getByRole('button',{name,exact:true}));
    await click(chooser.getByRole('button',{name:'Close',exact:true}));
    await mirror();
    assert.equal((await ids()).length,count,name);
  }
  async function branchGuides(){
    const info=await tracks.evaluate(host=>{
      const line=(node,part)=>{
        const css=getComputedStyle(node,part);
        if(css.content==='none'||css.content==='normal')return null;
        return {x:parseFloat(css.left),width:parseFloat(css.borderLeftWidth),pointer:css.pointerEvents};
      };
      return Object.fromEntries([...host.querySelectorAll('[data-track-group]')].map(row=>{
        const label=row.querySelector('.tf-branch-toggle'),heading=label.parentNode;
        const children=row.nextElementSibling;
        return [row.dataset.trackGroup,{
          x:label.querySelector('.tf-branch-text').getBoundingClientRect().left,
          path:label.title.split(' · ')[0],description:label.getAttribute('aria-description'),
          lane:row.querySelector('.presentation-lane').getBoundingClientRect().left,
          join:line(row,'::before'),stem:line(heading,'::after'),continuation:line(children,'::after')
        }];
      }));
    });
    assert.equal(info.blocks.join,null,'Root has no parent connector');
    assert.equal(info.witnesses.path,'Blocks › Transactions › Inputs › Witness items');
    assert.equal(info.witnesses.description,'Under Blocks › Transactions › Inputs');
    assert.equal(info.outputs.path,'Blocks › Transactions › Outputs');
    assert.equal(info.script.path,'Blocks › Transactions › Script tokens');
    for(const [child,parent] of [['headers','blocks'],['transactions','blocks'],['inputs','transactions'],
        ['outputs','transactions'],['script','transactions'],['witnesses','inputs']]){
      const a=info[child],b=info[parent];
      assert(a.x-b.x>=7,'Nested category must be visibly indented: '+child);
      assert.equal(a.lane,b.lane,'Nesting must not shift coverage');
      assert.equal(a.join.pointer,'none');
      assert(a.join.width>0);
      assert.equal(a.join.x,b.stem.x,'Join must meet the parent stem: '+child);
    }
    assert.equal(info.inputs.continuation.x,info.transactions.stem.x);
    assert.equal(info.outputs.continuation.x,info.transactions.stem.x);
    assert.equal(info.script.continuation,null,'Stop at the last sibling');
    assert.equal(info.witnesses.continuation,null);
  }
  async function hierarchy(){
    await row('blocks').waitFor();
    await track('source.header').waitFor();
    assert.equal(await tracks.evaluate(()=>localStorage.getItem('gateway.table.track-disclosure.v1')),oldDisclosure);
    assert.equal(await toggle('headers').getAttribute('aria-expanded'),'false');
    assert(await track('blocks.height').isHidden());
    assert(await track('blocks.block_hash').isHidden());
    assert.equal(await tracks.locator('.tf-arm[aria-pressed=true]').count(),0);
    await expandAll();
    await dividerGrips();
    const parents=await tracks.locator('[data-track-group]').evaluateAll(nodes=>Object.fromEntries(
      nodes.map(n=>[n.dataset.trackGroup,n.closest('[data-track-children]')?.dataset.trackChildren||null])));
    assert.deepEqual(parents,{blocks:null,headers:'blocks',transactions:'blocks',inputs:'transactions',
      outputs:'transactions',witnesses:'inputs',script:'transactions'});
    await branchGuides();
    const blocksLane=tracks.locator('[data-track-group="blocks"] canvas');
    if(!touch){
      await center(blocksLane);
      await blocksLane.hover();
      const tip=ws.locator('.timeline-tooltip[data-height]:visible');
      await tip.locator('[data-layer="source.header"]').waitFor();
      await tip.locator('[data-layer="source.block"]').waitFor();
      await toggle('blocks').hover();
      await tip.waitFor({state:'hidden'});
    }
    await open('blocks');await branch('headers');
    await row('headers').waitFor();
    assert.equal(await row('headers').locator('td').first().innerText(),'1');
    assert.deepEqual(await grid('headers').evaluate(t=>[...t.tHead.rows[0].cells].filter(c=>!c.hidden).map(c=>c.dataset.field)),
      ['version','previous_hash','merkle_root','timestamp','bits','nonce']);
    assert(!reads.some(url=>url.startsWith('/api/v1/table/block?')||url.endsWith('/table/block/fetch')),'Header or Timeline requested a block body');
    await branch('transactions');await open('transactions');
    await branch('inputs');await open('inputs');await branch('witnesses');
    await ws.locator('[data-sheet-kind="witnesses"] .sheet-page-status').filter({hasText:'zero witness items'}).waitFor();
    await branch('outputs');await open('outputs');await branch('script');
    await row('script',1).locator('td[data-bitcoin-formula="opcode"]').filter({hasText:'CHECKSIG'}).waitFor();
    // Both scripts are open. A shared token column still has one Timeline identity.
    const inputScript=ws.locator('[data-branch="inputs"] [data-branch="script"]');
    await click(inputScript.locator(':scope > summary'));
    await inputScript.locator('tr[data-position="0"]').waitFor();
    assert.equal(await grid('script').count(),2);
    await mirror();
    const point=await position();
    assert.equal(point,'0.0.0.bitcoin','Opening a Table output focuses the Timeline on that output');
    const before=reads.length;
    await expand('inputs',false);
    assert.equal(await toggle('inputs').evaluate(n=>getComputedStyle(n.parentNode,'::after').content),'none');
    assert(await track('witnesses.data').isHidden());
    assert(await track('outputs.value_sats').isVisible());
    await expand('transactions',false);
    assert(await track('outputs.value_sats').isHidden());
    assert(await track('source.header').isVisible());
    await expand('transactions');
    assert(await track('outputs.value_sats').isVisible());
    assert(await track('witnesses.data').isHidden(),'Reopening a parent should retain child disclosure state');
    await expand('inputs');
    await expand('blocks',false);
    assert(await track('source.header').isHidden());
    assert(await track('source.block').isHidden());
    assert(await tracks.locator('[data-track-group="blocks"] canvas').isVisible());
    await expand('blocks');
    assert.equal(await track('blocks.header_id').count(),0);
    assert(await track('blocks.version').isHidden());
    assert(await track('transactions.txid').isVisible());
    assert.equal(await toggle('transactions').textContent(),'Transactions');
    for(const [id,label] of [['blocks.transaction_count','TX count'],['transactions.tx_index','TX index'],
      ['transactions.txid','TX ID'],['inputs.prev_txid','Previous TX ID']]){
      const [scope,key]=id.split('.');
      assert.equal(await track(id).locator('.tf-track-name').textContent(),label);
      const th=grid(scope).locator(':scope > thead th[data-field="'+key+'"]').first();
      assert.equal(await th.locator('.sheet-fx,.sheet-sort').first().textContent(),label);
    }
    await mirror();
    const changed={'blocks.version':false,'transactions.wtxid':true,'blocks.header_length':true,
      'witnesses.data':false,'script.opcode':false,'outputs.script_length':true};
    await fields(changed);
    await fields(Object.fromEntries(Object.entries(changed).map(([key,value])=>[key,!value])));
    await preset('Show all Bitcoin columns',62);
    await preset('Restore defaults',27);
    await newField('blocks');
    await field('insert').selectOption('@block_hash');
    const builtin=await field('expression').inputValue();
    await field('expression').press('Enter');
    await grid('blocks').locator('th[data-field="block_hash"][data-in-recipe]').waitFor();
    await mirror();
    await click(field('recipe'));await click(field('add-bitcoin'));
    await field('recipe-editor').waitFor({state:'hidden'});
    assert.equal(await field('fields').locator('option').count(),45,'44 Bitcoin formulas and the field prompt');
    await mirror();
    await newField('outputs');
    await field('expression').fill(formula);await field('expression').press('Enter');
    const result=row('outputs').locator('td[data-formula="Running sats"]');
    await result.filter({hasText:'5,000,000,000'}).waitFor();
    await track(custom).waitFor();
    assert.equal(await tracks.locator('[data-table-field="outputs:running sats"]').count(),1);
    await mirror();
    assert.deepEqual(reads.slice(before),[],'Changing visible fields or formulas requested data');
    await hitTrack(track('blocks.block_hash').locator('.tf-track-name'));
    assert.equal(await field('expression').inputValue(),builtin);
    await hitTrack(track(custom).locator('.tf-track-name'));
    assert.equal(await field('scope').inputValue(),'outputs');
    assert.equal(await field('expression').inputValue(),formula);
    const draft='Running sats = value_sats +';
    await field('expression').fill(draft);
    await hitTrack(track('source.header').locator('.tf-headers-view'));
    assert.equal(await field('expression').inputValue(),draft,'Inspecting a track discarded an unfinished formula');
    await field('expression').press('Escape');
    const workbook=await tracks.evaluate(()=>localStorage.getItem('gateway.table.workbook.v1'+(window.GatewayChildTracks?.namespace||'')));
    await field('expression').fill('Balance = value_sats + 1');await field('expression').press('Enter');
    await click(field('rename'));
    await track('custom:outputs:balance').waitFor();
    assert.equal(await track(custom).count(),0,'Renaming left an obsolete track');
    await mirror();
    await click(field('remove'));
    assert.equal(await track('custom:outputs:balance').count(),0);
    await mirror();
    // A custom expression can share a built-in's display name without becoming that field.
    await hitTrack(track('blocks.block_hash').locator('.tf-track-name'));
    await field('expression').fill('Block hash = 9');await field('expression').press('Enter');
    await row('blocks').locator('td[data-formula="Block hash"]').filter({hasText:'9'}).waitFor();
    await track('custom:blocks:block hash').waitFor();
    await mirror();
    await click(field('recipe'));
    await field('file').setInputFiles({name:'timeline.table.json',mimeType:'application/json',buffer:Buffer.from(workbook)});
    await click(field('confirm-import'));
    await result.filter({hasText:'5,000,000,000'}).waitFor();
    await mirror();
    await expand('outputs',false);assert(await track(custom).isHidden());await expand('outputs');
    assert.equal(await position(),point,'Inspecting a field must preserve the selected output');
    assert(reads.slice(before).every(url=>url.startsWith('/api/v1/table/blocks?')),
      'Opening the formula editor may only refresh the current Blocks page');
    await click(collapse);await scrubber.waitFor();
    assert.equal(await scrubber.getAttribute('aria-valuenow'),'0');
    await scrubber.press('ArrowUp');assert.equal(await position(),'0.0.bitcoin');
    await scrubber.press('ArrowUp');assert.equal(await position(),'0.bitcoin');
    await scrubber.press('ArrowRight');assert.equal(await position(),'1.bitcoin');
  }
  const settle=()=>tracks.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
  // Dispatch native pointer input in page coordinates, including the workspace iframe offset.
  async function drag(source,end,fraction=.5){
    const box=await source.boundingBox();
    assert(box&&box.width>0&&box.height>0,'Drag handle must be visible');
    const start={x:box.x+box.width*fraction,y:box.y+box.height/2};
    if(touch){
      const session=await context.newCDPSession(page);
      const send=(type,touchPoints)=>session.send('Input.dispatchTouchEvent',{type,touchPoints});
      try{
        await send('touchStart',[start]);
        for(let step=1;step<=8;step++)await send('touchMove',[{
          x:start.x+(end.x-start.x)*step/8,y:start.y+(end.y-start.y)*step/8
        }]);
        await send('touchEnd',[]);
      }finally{await session.detach();}
    }else{
      await page.mouse.move(start.x,start.y);
      await page.mouse.down();
      try{await page.mouse.move(end.x,end.y,{steps:8});}
      finally{await page.mouse.up();}
    }
    await settle();
  }
  async function dividerGrips(){
    const divider=ws.locator('#timeline-divider'),panel=ws.locator('#timeline-editor');
    const height=async()=>(await panel.boundingBox()).height;
    const initial=await height();
    for(const [pseudo,at,dy] of [['::before',.25,-70],['::after',.75,70]]){
      const box=await divider.boundingBox();
      const center=await divider.evaluate((node,pseudo)=>{
        const style=getComputedStyle(node,pseudo);
        return style.content==='none'||parseFloat(style.height)<=0||Number(style.opacity)===0?
          -1:parseFloat(style.left)+parseFloat(style.width)/2;
      },pseudo);
      assert(Math.abs(center-box.width*at)<2,'Missing divider grip at '+100*at+'%');
      await drag(divider,{x:box.x+center,y:box.y+box.height/2+dy},at);
      if(dy<0)assert(await height()>initial+55,'Left divider grip did not resize the Timeline');
      else assert(Math.abs(await height()-initial)<3,'Right divider grip did not restore the Timeline');
    }
  }
  async function moveTrack(row,target,fraction=.8){
    const grip=row.locator('.tf-track-drag');
    await center(grip);await target.scrollIntoViewIfNeeded();
    await settle();
    // A cross-section rejection is meaningful only when the drop reaches the intended row.
    for(const [el,y] of [[grip,.5],[target,fraction]]){
      assert(await el.evaluate((n,y)=>{
        const box=n.getBoundingClientRect();
        return n.contains(n.ownerDocument.elementFromPoint(box.x+box.width/2,box.y+box.height*y));
      },y),'A drag endpoint is obscured: '+el);
    }
    const to=await target.boundingBox();
    await drag(grip,{x:to.x+to.width/2,y:to.y+to.height*fraction});
  }
  async function createCategory(name,shortcut=false){
    const dialog=ws.locator('.timeline-add-dialog[open]');
    if(shortcut)await click(field('new-category'));
    else{
      await hitTrack(ws.locator('#timeline-add-index'));
      await click(dialog.getByRole('button',{name:'Add category',exact:true}));
    }
    await dialog.getByPlaceholder('Name',{exact:true}).fill(name);
    await click(dialog.getByRole('button',{name:'Add to timeline',exact:true}));
    await dialog.waitFor({state:'hidden'});
    const row=tracks.locator('[data-track-category]').filter({hasText:name});
    await row.waitFor();
    assert(await row.locator('.tf-category-edit').evaluate(button=>{
      const {content}=getComputedStyle(button,'::before');
      return (content==='none'||content==='normal')&&button.scrollHeight<=button.clientHeight+1;
    }),'The category menu must stay centered without a second disclosure arrow');
    return {row,group:await row.getAttribute('data-track-group')};
  }
  const shared=field('global-range'),editor=ws.locator('.tf-range-editor[open]');
  const from=field('track-from'),to=field('track-to'),apply=editor.locator('.tf-range-apply');
  const outputs=tracks.locator('[data-track-group="outputs"]');
  const rangeButton=row=>row.locator('.tf-range');
  const local=row=>rangeButton(row).getAttribute('data-local');
  const requested=id=>track(id).locator('canvas').evaluate(canvas=>JSON.parse(canvas.dataset.requested||'null'));
  const marks=()=>tracks.evaluate(()=>{
    const {in:start,out:end}=timeline.getGlobalMarks();
    return [start?.height??null,end?.height??null];
  });
  async function openRange(button,expected){
    if(button===shared)await click(button);
    else await hitTrack(button);
    await editor.waitFor();
    assert(await editor.evaluate(dialog=>dialog.scrollWidth<=dialog.clientWidth+1),
      'The range editor must fit a narrow phone');
    if(expected)assert.deepEqual([await from.inputValue(),await to.inputValue()],expected.map(String),
      'The editor must show the effective inclusive range');
  }
  async function closeRange(button){
    await click(button);
    await editor.waitFor({state:'hidden'});
  }
  async function setRange(button,[start,end],expected){
    await openRange(button,expected);
    await from.fill(String(start));await to.fill(String(end));
    assert(await apply.isEnabled(),await editor.getByRole('status').innerText());
    if(end!=='')assert.match(await editor.getByRole('status').innerText(),new RegExp('^'+(end-start+1)+' blocks?\\b'));
    await closeRange(apply);
  }
  async function resetRange(button,expected){
    await openRange(button,expected);
    await closeRange(editor.locator('.tf-range-reset'));
  }
  async function globalRange(){
    assert(await shared.isVisible(),'The compact Timeline needs a global range control');
    await openRange(shared,[0,'']);
    await to.fill('0');await from.fill('1');
    assert(await apply.isDisabled(),'Through cannot precede From');
    await from.fill('0');await to.fill('2147483647');
    assert(await apply.isDisabled(),'Reject a Through height above the fixture tip');
    assert.match(await editor.getByRole('status').innerText(),/latest available block/i);
    await to.fill('20');
    await closeRange(editor.getByRole('button',{name:'Cancel',exact:true}));
    assert.deepEqual(await marks(),[null,null],'Cancel must leave the global marks untouched');
    await setRange(shared,[7,31],[0,'']);
    assert.deepEqual(await marks(),[7,31]);
  }
  async function fieldRanges(value,script,category){
    assert.equal(await local(outputs),'false','Moving the only override should clear the old group');
    assert.equal(await local(category),'true','The nested category should inherit the moved field setting');
    await setRange(rangeButton(category),[9,11],[4,6]);
    await setRange(rangeButton(outputs),[1,5],[7,31]);
    assert.equal(await local(outputs),'true');
    assert.equal(await local(track(value)),'true');
    assert.equal(await local(track(script)),'true');
    await setRange(rangeButton(track(value)),[2,2],[1,5]);
    assert.equal(await local(outputs),'mixed','Different local ranges must show a mixed group');
    await resetRange(rangeButton(outputs));
    assert.equal(await local(outputs),'false');
    await setRange(rangeButton(track(value)),[2,2],[7,31]);
    assert.equal(await local(outputs),'mixed','A subset with overrides must show a mixed group');
    assert.equal(await local(track(script)),'false');
    assert.deepEqual(await marks(),[7,31],'An individual range must not change global marks');
    await setRange(shared,[12,23],[7,31]);
    assert.deepEqual(await marks(),[12,23]);
    await settle();
    assert.deepEqual(await requested(value),{from:2,to:2},'A one-block override needs its own requested span');
    assert.deepEqual(await requested(custom),{from:9,to:11},'A category range must reach nested fields');
    assert.equal(await requested(script),null,'The inherited span appears when the field is armed');
  }
  async function reviewFields(id,category){
    const arm=track(id).locator('.tf-arm'),live=track(id).locator('.tf-live');
    const selectAll=outputs.locator('.tf-arm'),followAll=outputs.locator('.tf-live');
    const pressed=button=>button.getAttribute('aria-pressed');
    assert.equal(await pressed(arm),'false');
    assert.equal(await pressed(live),'false');
    assert(await live.isDisabled());
    await hitTrack(arm);assert.equal(await pressed(arm),'true');
    assert.equal(await pressed(selectAll),'mixed');
    const edit=field('live-dialog'),keep=field('live-keep'),apply=field('live-apply');
    async function choose(button,amount=''){
      await hitTrack(button);await edit.waitFor();
      await keep.fill(amount);
      await click(apply);await edit.waitFor({state:'hidden'});
    }
    await hitTrack(live);await edit.waitFor();
    assert.equal(await keep.inputValue(),'');
    for(const invalid of ['0','-1','1.5','4097']){
      await keep.fill(invalid);
      assert(await apply.isDisabled(),invalid);
    }
    await click(field('live-cancel'));assert.equal(await pressed(live),'false');
    await choose(live,'12');assert.equal(await pressed(live),'true');
    await hitTrack(live);assert.equal(await keep.inputValue(),'12');
    await click(field('live-off'));assert.equal(await pressed(live),'false');
    await choose(live);assert.equal(await pressed(live),'true');
    await hitTrack(arm);assert.equal(await pressed(arm),'false');
    assert.equal(await pressed(live),'false','Disarming also stops following this field');
    await hitTrack(selectAll);await choose(followAll,'2');
    assert.equal(await pressed(selectAll),'true');
    assert.equal(await pressed(followAll),'true');
    assert.equal(await pressed(live),'true');
    assert.equal(await pressed(track(custom).locator('.tf-arm')),'false','Moved fields belong to their new group');
    await hitTrack(selectAll);
    assert.equal(await pressed(arm),'false');assert.equal(await pressed(live),'false');
    await hitTrack(track(custom).locator('.tf-arm'));
    await choose(category.locator('.tf-live'));
    assert.equal(await pressed(track(custom).locator('.tf-live')),'true');
    assert.equal(await pressed(category.locator('.tf-arm')),'true');
    await click(ws.locator('.tf-track-start'));
    const dialog=ws.locator('.tf-track-confirm[open]');
    await dialog.waitFor();
    assert.deepEqual(await dialog.locator('.tf-review-fields li').evaluateAll(nodes=>
      nodes.map(n=>[n.querySelector('span').textContent,n.querySelector('strong').textContent])),
      [['Outputs / Running sats','Live capped · Keep all']],'An explicit Through block must cap Live on the selected field');
    assert.equal(await dialog.locator('#tf-track-from, #tf-track-to').count(),0,'Play should only review existing ranges');
    assert.equal(await dialog.locator('small.tf-review-range').innerText(),'Local · 9 – 11');
    assert(await dialog.locator('.tf-confirm-start').isEnabled());
    await click(dialog.getByRole('button',{name:'Cancel',exact:true}));
    await dialog.waitFor({state:'hidden'});
    assert(await ws.locator('.tf-track-stop').isHidden());
    // A local open end follows the tip even when the global end is finite.
    await setRange(rangeButton(track(custom)),[9,''],[9,11]);
    await hitTrack(arm);
    await hitTrack(track('outputs.script_pubkey').locator('.tf-arm'));
    await settle();
    assert.deepEqual(await requested('outputs.script_pubkey'),{from:12,to:23});
    assert.deepEqual(await requested(id),{from:2,to:2});
    await click(ws.locator('.tf-track-start'));
    await dialog.waitFor();
    const rows=dialog.locator('.tf-review-fields li');
    assert.equal(await rows.count(),3);
    for(const [label,range] of [['Running sats',/^Local · 9 – tip \([\d,]+\)$/],['Value (sats)',/^Local · 2 – 2$/],
      ['Locking script',/^Global · 12 – 23$/]]){
      const item=rows.filter({hasText:'Outputs / '+label});
      assert.match(await item.locator('small.tf-review-range').innerText(),range,label);
      assert.equal(await item.locator('strong').textContent(),label==='Running sats'?'Live · Keep all':'');
    }
    assert(await dialog.locator('.tf-confirm-start').isEnabled());
    await click(dialog.getByRole('button',{name:'Cancel',exact:true}));
    await dialog.waitFor({state:'hidden'});
    await hitTrack(category.locator('.tf-arm'));
    assert.equal(await pressed(track(custom).locator('.tf-live')),'false');
    await choose(live,'3');
    assert.equal(await pressed(live),'true','Leave a Live field selected to exercise reload');
  }
  async function controls(){
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await row('blocks').waitFor();
    if(await collapse.getAttribute('aria-expanded')==='true')await click(collapse);
    await scrubber.waitFor();
    const before=reads.length,point=await position();
    await globalRange();await expandAll();
    await track(custom).waitFor();
    const value='outputs.value_sats',script='outputs.script_pubkey';
    await ws.locator('#timeline-divider').press('End');
    const original=await ids();
    const color=id=>track(id).evaluate(row=>row.style.getPropertyValue('--tf-color').toUpperCase());
    const defaultColor=await color(custom);
    assert.match(defaultColor,/^#[0-9A-F]{6}$/);
    assert.notEqual(await color('source.header'),await color('source.block'));
    const picker=ws.locator('.tf-color-editor[open]');
    await hitTrack(track(custom).locator('.tf-track-color'));
    assert.equal(new Set(await picker.locator('[data-color]').evaluateAll(
      nodes=>nodes.map(n=>getComputedStyle(n).backgroundColor))).size,6);
    await click(picker.locator('[data-color="#DD75A4"]'));
    await click(picker.locator('.tf-color-apply'));
    assert.equal(await color(custom),'#DD75A4');
    assert.equal(await track(custom).locator('.tf-arm').getAttribute('aria-pressed'),'false');
    const fold=field('fold-tracks');
    await click(fold);
    assert.deepEqual(await ids(),[],'Collapse all should hide every field');
    assert(await track('source.header').isHidden());
    assert(await track('source.block').isHidden());
    assert.equal(await fold.getAttribute('aria-label'),'Expand all sections');
    await click(fold);
    assert.deepEqual(await ids(),original,'Expand all should restore every nested field');
    assert.equal(await fold.getAttribute('aria-label'),'Collapse all sections');
    await moveTrack(track('transactions.locktime'),track('inputs.input_index').locator('.tf-track-name'));
    assert.deepEqual(await ids(),original,'A track must stay in its own branch');
    assert(original.indexOf(value)<original.indexOf(script));
    await moveTrack(track(value),track(script).locator('.tf-track-name'));
    const moved=await ids();
    assert(moved.indexOf(value)>moved.indexOf(script),'Sibling drag must reorder the two Output fields');
    assert.deepEqual(moved.filter(id=>id!==value),original.filter(id=>id!==value));
    const grip=track(value).locator('.tf-track-drag');
    assert(await grip.evaluate(n=>n===n.ownerDocument.activeElement),'The grip lost focus after moving');
    await grip.press('Alt+ArrowUp');
    assert.deepEqual(await ids(),original);
    await grip.press('Alt+ArrowDown');
    assert.deepEqual(await ids(),moved);
    const amounts=await createCategory('Amounts',true),reports=await createCategory('Reports');
    await setRange(rangeButton(track(custom)),[4,6],[7,31]);
    assert.equal(await local(outputs),'mixed');
    await expand('script',false);
    await moveTrack(track(custom),toggle(amounts.group),.5);
    const owner=el=>el.evaluate(n=>n.closest('[data-track-children]')?.dataset.trackChildren);
    assert.equal(await owner(track(custom)),amounts.group);
    assert.equal(await track(custom).getAttribute('data-scope'),'outputs');
    await moveTrack(amounts.row,toggle(reports.group),.5);
    await tracks.locator('[data-track-children="'+reports.group+'"] [data-track-group="'+amounts.group+'"]').waitFor();
    assert.match(await toggle(amounts.group).getAttribute('title'),/^Reports › Amounts · /);
    assert.equal(layout.revision,3,'Only two category additions and one move should update the profile');
    await expand(reports.group,false);
    assert(await track(custom).isHidden());
    await expand(reports.group);await expand('script');
    const ordered=moved.filter(id=>id!==custom).concat(custom);
    assert.deepEqual(await ids(),ordered,'Moving a field should leave exactly one copy');
    await fieldRanges(value,script,reports.row);
    await reviewFields(value,reports.row);
    assert.equal(await position(),point,'Editing tracks or ranges changed the selected block');
    assert.deepEqual(reads.slice(before),[],'Editing tracks or ranges triggered a data read');
    assert.deepEqual(writes,[],'Editing tracks or ranges triggered a write');
    await page.reload({waitUntil:'domcontentloaded'});
    await row('blocks').waitFor();await expandAll();
    await amounts.row.waitFor();await track(custom).waitFor();
    assert.equal(await toggle(amounts.group).getAttribute('aria-description'),'Under Reports');
    assert.equal(await color(custom),'#DD75A4','Colour must follow the field through a move and a reload');
    await hitTrack(track(custom).locator('.tf-track-color'));
    await click(picker.locator('.tf-color-reset'));
    assert.equal(await color(custom),defaultColor);
    const afterReload=reads.length;
    assert.deepEqual(await marks(),[12,23]);
    assert.equal(await tracks.locator('.tf-arm[aria-pressed=true], .tf-live[aria-pressed=true]').count(),0,
      'Restoring ranges must not restore an armed or Live field');
    assert(await ws.locator('.tf-track-stop').isHidden());
    assert.equal(await local(outputs),'mixed');
    assert.equal(await local(track(custom)),'true');
    assert.equal(await owner(amounts.row),reports.group);
    assert.equal(await owner(track(custom)),amounts.group);
    assert.deepEqual(await ids(),ordered,'Reordered tracks must survive reload');
    // The non-drag alternative can return the field to its original Table scope.
    await hitTrack(track(custom).locator('.tf-track-drag'));
    const dialog=ws.locator('.tf-track-move[open]');
    await dialog.locator('select').selectOption('outputs');
    await click(dialog.getByRole('button',{name:'Move',exact:true}));
    assert.deepEqual(await ids(),moved);
    assert.equal(await owner(track(custom)),'outputs');
    await resetRange(rangeButton(track(custom)),[9,'']);
    assert.equal(await local(track(custom)),'false');
    await resetRange(rangeButton(track(value)),[2,2]);
    assert.equal(await local(outputs),'false');
    await openRange(rangeButton(track(custom)),[12,23]);
    await closeRange(editor.getByRole('button',{name:'Cancel',exact:true}));
    await resetRange(shared,[12,23]);
    assert.deepEqual(await marks(),[null,null]);
    assert.deepEqual(reads.slice(afterReload),[],'Restoring or clearing ranges triggered a data read');
  }
  try{
    await page.goto('/?resolve=table.gateway',{waitUntil:'domcontentloaded'});
    await hierarchy();
    if(!hierarchyOnly)await controls();
    assert.deepEqual(errors,[]);
    assert.deepEqual(writes,[]);
    console.log('PASS',width,'Table Timeline hierarchy, formulas and divider',hierarchyOnly?'':'with track layout, controls and ranges');
  }catch(error){
    console.error({width,errors,writes,reads:reads.slice(-4),status:await field('status').allTextContents(),
      groups:await tracks.locator('button.tf-branch-toggle:visible').allTextContents(),visible:await ids()});
    throw error;
  }finally{await context.close();}
}

(async()=>{
  const browser=await chromium.launch({headless:true,executablePath:process.env.GATEWAY_TEST_BROWSER||undefined});
  try{for(const width of widths)await check(browser,width);}
  finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
