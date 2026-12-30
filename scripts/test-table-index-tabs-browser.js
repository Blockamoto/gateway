'use strict';
// Playwright runs the real Blocks grid and tab controls against a disposable
// in-memory model. No profile or Gateway instance is needed.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {chromium}=require('playwright');
const shell=path.join(__dirname,'../ui/shell');

function setup(){
  const fields=GatewayBitcoinSheet.fieldGroups.flatMap(group=>GatewayBitcoinSheet.grids[group].map(field=>({
    track:(group==='headers'?'blocks':group)+'.'+field,group,scope:group==='headers'?'blocks':group,field,
    label:GatewayBitcoinSheet.display(field)
  })));
  fields.push({track:'custom:blocks:running',group:'blocks',scope:'blocks',field:'Running total',
    label:'Running total',historyFrom:0,hidden:true});
  const defs=new Map();
  const hash=n=>String(n).padStart(64,'0');
  const location={height:14,block_hash:hash(14),tx_index:1,output_index:0,txid:'f'.repeat(64)};
  const name='Long run · header, transactions, inputs, outputs, value_sats, script_pubkey, script_sig';
  const history={kind:'calculation',id:'d',revision:'d',name:'Block values',from:0,to:170,table:'blocks',
    field:'Running total',state:'ready',index:{state:'ready',keys:171,types:['integer']}};
  const state=window.test={stage:'empty',reads:0,writes:[],lookups:[],resolved:[],jumps:[],paused:false,definitions:defs};
  const emit=()=>{state.notify('data');state.notify('data');state.notify('data');};
  state.update=stage=>{state.stage=stage;emit();};
  const model={
    list:()=>[...defs.values()],fields:()=>Object.freeze(fields.slice()),
    async save(input){
      const def={...fields.find(f=>f.track===input.track),...input,id:input.track};
      defs.set(input.track,def);state.notify();return def;
    },
    async remove(id){defs.delete(id);state.notify();},
    subscribe(fn,signal){state.notify=fn;signal.addEventListener('abort',()=>{state.notify=()=>{};});},
    async describe(id){
      state.reads++;
      if(id.startsWith('custom:'))return {sources:[history]};
      if(state.stage==='empty')return {sources:[]};
      const index=state.stage==='saved'?null:{state:state.stage,parts:1,total_parts:2,rows:173,keys:173,types:['integer','text']};
      const selected={name:'Bitcoin data',kind:'bitcoin',revision:'a',state:'ready',from:0,to:170,table:'outputs',field:'value_sats',index};
      return {sources:[selected,{...selected,name,kind:'segments',revision:'b',id:'b',from:2040,to:2100,deferred:true},
        {...selected,kind:'live',from:98000,to:99000,id:'c',revision:'c',deferred:true}]};
    },
    async resolve(id,s){
      state.resolved.push(s.id);
      if(s.id==='b')return {...s,deferred:false,partial:true,target_to:2300,coverage:[{from:2040,to:2072},{from:2099,to:2100}]};
      return {...s,deferred:false,state:'unavailable',message:'Source needs a new check.'};
    },
    async build(id,s,signal,progress,opts){
      state.writes.push({id,opts});
      if(state.stage==='saved'){
        state.stage='updating';progress('Kept the first part.');
        await new Promise(resolve=>signal.addEventListener('abort',resolve,{once:true}));return;
      }
      state.stage='ready';emit();
    },
    async filter(id,s,q){
      state.lookups.push(q);
      if(state.corrupt)throw Error('Unable to check the saved keys. Rebuild this secondary index.');
      if(state.paused)await new Promise(resolve=>{state.release=resolve;});
      const keys=q.lower?.value==='absent'?[]:q.lower?[q.lower]:q.cursor?[{kind:'text',value:'0001'}]:
        Array.from({length:10},(_,n)=>({kind:'integer',value:String(q.reverse?10-n:n)}));
      return {source:s,table:s.table,field:s.field,query:'fixed',mode:s.index?.state==='ready'?'index':'scan',
        total:q.lower?keys.length:11,missing:2,
        rows:keys.map(key=>({key,location})),next:q.cursor||q.lower?null:'next'};
    },
    reveal(position){state.jumps.push(position);}
  };
  const life=new AbortController();state.life=life;
  state.sheet=GatewayBitcoinSheet.mount({
    parent:document.querySelector('#listing'),kind:'blocks',signal:life.signal,
    formulas:{indexTabs:model,version:1,fields:()=>[],inspect:()=>{}},describe:r=>'Block '+r.height,
    prepareBlock(){
      const panel=document.createElement('div');panel.textContent='Expanded block';
      return {panel,open(){},close(){},dispose(){}};
    },
    async request(url){
      const p=new URL(url,document.baseURI).searchParams,offset=Number(p.get('offset'));
      const rows=Array.from({length:30},(_,i)=>{
        const height=p.get('order')==='desc'?59-offset-i:offset+i;
        return {height,block_hash:hash(height),transaction_count:1,length:300,subsidy_sats:5000000000};
      });
      return {total:60,rows};
    }
  });
}
async function fixture(browser,width){
  const context=await browser.newContext({viewport:{width,height:width===320?396:600},hasTouch:width<600,serviceWorkers:'block'});
  const page=await context.newPage(),errors=[];
  page.setDefaultTimeout(7500);
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',r=>r.abort());
  const el=k=>page.locator('#tf-index-'+k),tab=k=>el('tab-'+k);
  const click=k=>tab(k).click();
  const choose=(k,v)=>tab(k).selectOption(v);
  const state=s=>page.locator('#tf-index-sheet[data-state="'+s+'"]').waitFor();
  const results=mode=>page.locator('#tf-index-tab-grid[data-mode="'+mode+'"]').waitFor();
  const active=()=>el('tabs').locator('[aria-selected=true]').innerText();
  const fixture=async key=>page.evaluate(key=>test[key],key);
  const tabByName=name=>page.getByRole('tab',{name,exact:true});
  const fit=async()=>{
    const boxes=await page.evaluate(()=>{
      const selectors=['.sheet-listing>.sheet-footer','.ti-page','.ti-filter','.ti-heading','.ti-source','#tf-index-tab-editor','.ti-pair'];
      return selectors.map(s=>document.querySelector(s)).filter(n=>n?.offsetWidth).map(n=>{
        const r=n.getBoundingClientRect();return [n.className,r.x,r.right,n.scrollWidth-n.clientWidth,innerWidth];
      });
    });
    for(const [,x,right,overflow,w] of boxes)assert(x>=-1&&right<=w+1&&overflow<=2,JSON.stringify(boxes));
  };
  const position=()=>page.evaluate(()=>{
    const primary=document.querySelector('#tf-index-primary');
    return [primary.querySelector('.sheet-scroll').scrollLeft,document.querySelector('#indexed-fields-panel').scrollTop,
      primary.querySelector('tr[data-position]').dataset.position,
      primary.querySelector('[aria-expanded=true]')?.getAttribute('aria-label')];
  });
  try{
    await page.setContent('<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">'+
      '<base href="http://tabs.test/"><section class="timeline-explorer-panel" id="workspace-table-panel" style="height:100dvh">'+
      '<section id="indexed-fields-panel" class="table-source-view"><div id="listing"></div></section></section>');
    for(const key of ['style','index-browser','theme','table-formulas','table-controls','table-index-tabs'])
      await page.addStyleTag({path:path.join(shell,key+'.css')});
    for(const key of ['sheet-sizing','bitcoin-sheet','table-secondary','table-chain-state','table-index-tabs'])
      await page.addScriptTag({path:path.join(shell,key+'.js')});
    await page.evaluate(()=>document.documentElement.dataset.theme='observatory');
    await page.evaluate(setup);
    assert.equal(await active(),'Blockchain');
    assert.deepEqual(await el('tabs').getByRole('tab').allTextContents(),['Blockchain','Chain State']);
    const grid=page.getByRole('table',{name:'Blocks'});
    await grid.getByRole('button',{name:'Sort Blocks by Height'}).click();
    await page.getByRole('button',{name:'Next Blocks'}).click();
    await grid.getByRole('button',{name:'Block 27',exact:true}).click();
    await page.evaluate(()=>{
      document.querySelector('#indexed-fields-panel').scrollTop=156;
      document.querySelector('#tf-index-primary>.sheet-scroll').scrollLeft=122;
    });
    await page.waitForFunction(()=>document.querySelector('#indexed-fields-panel').scrollTop>0);
    const before=await position();
    assert.equal(before[2],'29');assert.equal(before[3],'Block 27');
    assert.equal(await fixture('reads'),0);await fit();
    const plus=el('add-tab');
    const b=await plus.boundingBox();
    const pager=await page.locator('.sheet-pager').boundingBox();
    assert(b.x+b.width<=pager.x+1||b.y+b.height<=pager.y+1);
    // The sticky control is on screen. Playwright locator.click scrolls the
    // footer's original flow box into view before dispatching the click.
    await page.mouse.click(b.x+b.width/2,b.y+b.height/2);await fit();
    assert.equal(await tab('level').locator('option').count(),7);
    await choose('level','outputs');await choose('field','outputs.value_sats');
    assert.equal(await tab('name').inputValue(),'Value (sats)');
    await tab('name').fill('Output amounts');assert(!await tab('automatic').isChecked());
    await tab('automatic').check();
    await click('save');await state('empty');
    assert.match(await tab('empty').innerText(),/Waiting for data/);await fit();
    assert(await grid.count()===0);assert.equal(await active(),'Output amounts');
    await page.evaluate(()=>test.update('saved'));await state('none');await fit();
    assert.equal(await fixture('reads'),2);assert.deepEqual(await fixture('writes'),[]);
    const labels=await tab('source').locator('option').allTextContents();
    assert.match(labels[0],/^Blocks 0–170/);assert.equal(labels[1],'Blocks 2,040–2,100 · Long run');
    assert.deepEqual(await fixture('resolved'),[]);
    await choose('mode','exact');await choose('type','text');await tab('lower').fill('0001');await click('search');
    await results('scan');await fit();assert.equal(await tab('grid').locator('.ti-key').innerText(),'0001');
    const first=await tab('grid').locator('tbody tr').first().boundingBox();
    const sticky=await page.locator('.sheet-footer').boundingBox();
    assert(first.y>=0&&first.y+first.height<=sticky.y+1,'Show the first result above the sticky strip');
    assert.match(await tab('status').innerText(),/1 match.*2 missing values/);
    await tab('search').hover();
    const contrast=await tab('search').evaluate(node=>{
      const brush=document.createElement('canvas').getContext('2d');
      function luminance(color){
        brush.fillStyle=color;brush.fillRect(0,0,1,1);
        const [r,g,b]=[...brush.getImageData(0,0,1,1).data].map(x=>x/255)
          .map(v=>v<=.04045?v/12.92:((v+.055)/1.055)**2.4);
        return .2126*r+.7152*g+.0722*b;
      }
      const css=getComputedStyle(node),a=luminance(css.color),b=luminance(css.backgroundColor);
      return (Math.max(a,b)+.05)/(Math.min(a,b)+.05);
    });
    assert(contrast>=4.5,'Search hover contrast '+contrast);
    await tabByName('Blockchain').click();assert.deepEqual(await position(),before);
    await tabByName('Output amounts').click();await state('none');assert.equal(await tab('lower').inputValue(),'0001');
    await tab('lower').fill('absent');await click('search');
    await tab('status').filter({hasText:/0 matches.*2 missing values/}).waitFor();
    assert(await tab('grid').isHidden());
    await choose('type','boolean');await choose('lower-boolean','false');await click('search');await results('scan');
    assert.deepEqual((await fixture('lookups')).at(-1).lower,{kind:'boolean',value:'false'});
    await choose('mode','range');await choose('type','integer');await choose('order','desc');
    await tab('lower').fill('-9');await tab('upper').fill('9007199254740993');await choose('upper-open','open');
    await click('search');await results('scan');await fit();
    assert.deepEqual((await fixture('lookups')).at(-1),{limit:10,reverse:true,lower:{kind:'integer',value:'-9'},
      upper:{kind:'integer',value:'9007199254740993'},lower_open:false,upper_open:true});
    await click('build');await state('building');await click('cancel');await state('updating');
    await click('build');await state('ready');await click('search');await results('index');
    await choose('mode','browse');await click('search');await results('index');await fit();
    assert.match(await tab('status').innerText(),/11 matches/);
    await click('next');await tab('grid').locator('.ti-key').filter({hasText:'0001'}).waitFor();
    await click('prev');await tab('grid').locator('tbody tr').nth(9).waitFor();
    await choose('source','1');await tab('note').filter({hasText:/Partial coverage.*2,300/}).waitFor();await fit();
    await click('search');await results('index');
    assert.match(await tab('status').innerText(),/11 matches in checked blocks/);
    await choose('source','2');await state('unavailable');assert.match(await tab('status').innerText(),/new check/);
    assert(await tab('filter').isHidden());assert.deepEqual(await fixture('resolved'),['b','c']);
    await choose('source','0');await results('index');
    await page.evaluate(()=>{test.corrupt=true;});await click('search');await state('damaged');await click('build');
    await fit();assert.equal((await fixture('writes')).length,2);
    await page.evaluate(()=>{test.corrupt=false;});await click('rebuild');await results('index');
    assert.deepEqual((await fixture('writes')).at(-1).opts,{repair:true});
    await tab('grid').locator('tbody button').first().click();assert.equal(await active(),'Blockchain');
    assert.deepEqual(await fixture('jumps'),[{height:14,block_hash:'14'.padStart(64,'0'),txIndex:1,outputIndex:0}]);
    await plus.click();await choose('level','outputs');
    assert(await tab('field').locator('option[value="outputs.value_sats"]').evaluate(n=>n.disabled));
    await choose('level','blocks');await choose('field','custom:blocks:running');
    assert.match(await tab('editor').innerText(),/history from Genesis/);
    await tab('name').fill('A long name for comparing saved block totals by field');
    await click('save');await results('index');await fit();
    assert.match(await tab('note').innerText(),/not replayed/);
    await click('edit');await tab('name').fill('Total');await tab('automatic').uncheck();await click('save');
    assert.equal(await active(),'Total');assert.match(await el('sheet').innerText(),/Manual build/);
    await page.keyboard.press('F2');await click('remove');await fit();
    await tab('editor').getByRole('button',{name:'Keep tab'}).click();await click('remove');await click('confirm');
    assert.equal(await active(),'Blockchain');assert.equal(await el('tabs').getByRole('tab').count(),3);
    await page.keyboard.press('ArrowRight');assert.equal(await active(),'Chain State');
    await page.keyboard.press('F2');assert.equal(await tab('editor').count(),0);
    await page.keyboard.press('ArrowRight');await results('index');
    await page.evaluate(()=>{test.paused=true;});await click('search');await tab('stop').waitFor();
    await tabByName('Blockchain').click();
    await page.evaluate(()=>{test.release();test.update('empty');});
    assert(await tab('grid').isHidden());
    const reads=await fixture('reads');
    await page.evaluate(()=>{test.life.abort();test.notify('data');});
    assert.equal(await fixture('reads'),reads);
    assert.deepEqual(errors,[]);
    console.log('PASS index tabs',width,'initially empty, scroll retention, typed filters, paging, updates, repair, jumps and editor');
  }catch(e){
    console.error(width,errors,await page.locator('#tf-index-sheet').innerText({timeout:500}).catch(()=>''));
    throw e;
  }finally{await context.close();}
}

// Exercise the production recipe, definition model and source checks together.
// An intact manifest can keep the same etag when a damaged shard is rebuilt.
async function recipe(browser){
  const markup=fs.readFileSync(path.join(shell,'indexes.html'),'utf8');
  const assets=Array.from(markup.matchAll(/<script src="\/shell\/([^"]+\.js)"/g),m=>m[1])
    .filter(k=>k.startsWith('table-')||k==='bitcoin-sheet.js'||k==='sheet-sizing.js');
  const source={kind:'bitcoin',revision:'a'.repeat(64)};
  const coverage={from:0,to:170,target_to:170,coverage:[{from:0,to:170}]};
  const context=await browser.newContext({viewport:{width:320,height:700},hasTouch:true,serviceWorkers:'block'});
  const page=await context.newPage(),writes=[],errors=[];
  let index,broken=false,policies=0;
  page.setDefaultTimeout(12000);
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',route=>{
    const request=route.request(),u=new URL(request.url()),send=json=>route.fulfill({json});
    if(u.origin!=='http://tabs.test')return route.abort();
    if(u.pathname==='/')return route.fulfill({contentType:'text/html',body:
      '<!doctype html><section id="workspace-table-panel" class="timeline-explorer-panel" style="height:100dvh">'+
      '<section id="indexed-fields-panel" class="table-source-view"></section></section>'});
    if(u.pathname==='/api/v1/table/blocks')return send({rows:[{height:0,block_hash:'a'.repeat(64)}],total:1});
    if(u.pathname!=='/api/v1/table/secondary')return route.abort();
    const q=request.postDataJSON();
    if(q.action==='sources')return send({sources:[{...source,...coverage,state:'ready',name:'Bitcoin data'}]});
    if(q.action==='filter'){
      if(broken)return route.fulfill({status:409,json:{error:'The secondary index is damaged. Rebuild this lookup.'}});
      return send({source,...coverage,table:q.table,field:q.field,query:'q1',mode:index?'index':'scan',total:1,missing:0,
        rows:[{key:{kind:'integer',value:'123456'},location:{height:170,block_hash:'f'.repeat(64)}}]});
    }
    if(q.action==='policy'){
      assert.equal(q.previous,index.etag);
      assert.equal(q.manual,true);policies++;
      index={...index,manual:q.manual,etag:'d'.repeat(64)};
    }
    if(q.action==='build'){
      writes.push(q);if(q.repair)broken=false;
      index={table:'outputs',field:'value_sats',state:'ready',manual:!!q.manual,etag:index?.etag||'c'.repeat(64),types:['integer'],keys:1,rows:1};
    }
    return send({source,...coverage,fields:{outputs:['value_sats']},indexes:index?[index]:[]});
  });
  const open=async()=>{
    await page.goto('http://tabs.test/');
    for(const name of ['style','index-browser','theme','table-formulas','table-controls','table-secondary','table-index-tabs'])
      await page.addStyleTag({path:path.join(shell,name+'.css')});
    for(const name of assets)await page.addScriptTag({path:path.join(shell,name)});
    await page.evaluate(()=>{
      const root=document.getElementById('indexed-fields-panel');
      const field=GatewayTableFields.mount({document,root});
      GatewayTableFields.mountToolbar({panel:document.getElementById('workspace-table-panel'),bitcoin:root});
      field.activate();
    });
  };
  const el=k=>page.locator('#tf-index-tab-'+k);
  const state=s=>page.locator('#tf-index-sheet[data-state="'+s+'"]').waitFor();
  const results=s=>page.locator('#tf-index-tab-grid[data-mode="'+s+'"]').waitFor();
  try{
    await open();await page.locator('#tf-index-add-tab').click();
    await el('level').selectOption('outputs');await el('field').selectOption('outputs.value_sats');
    await el('name').fill('Table');await el('save').click();
    await el('editor').locator('[data-error]').filter({hasText:'reserved'}).waitFor();
    for(const name of ['Blockchain','CHAIN STATE']){
      await el('name').fill(name);await el('save').click();
      await el('editor').locator('[data-error]').filter({hasText:'built-in tabs'}).waitFor();
    }
    await el('automatic').check();
    await el('name').fill('Amounts');await el('save').click();await state('none');
    assert.equal(writes.length,0);
    await el('search').click();await results('scan');
    await el('build').click();await state('ready');await results('index');
    await el('edit').click();await el('automatic').uncheck();await el('name').fill('My amounts');await el('save').click();
    await page.getByRole('tab',{name:'My amounts'}).waitFor();
    assert.equal(policies,1);
    await state('ready');await results('index');
    await open();await page.getByRole('tab',{name:'My amounts'}).click();await results('index');
    assert.match(await page.locator('#tf-index-sheet').innerText(),/Manual build/);
    broken=true;await el('search').click();await state('damaged');await el('build').click();
    assert.equal(writes.length,1);await el('rebuild').click();await results('index');
    assert.equal(writes[1].repair,true);assert.equal(writes[1].previous,index.etag);
    await el('edit').click();await el('remove').click();await el('confirm').click();
    await open();assert.equal(await page.getByRole('tab').count(),2);assert.deepEqual(errors,[]);
    console.log('PASS index tab recipe, reload, disarm, deterministic repair and removal');
  }finally{await context.close();}
}

(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{
    for(const width of [1360,320])await fixture(browser,width);
    await recipe(browser);
  }
  finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
