'use strict';
// Node + Playwright. The page, worker and child recipes are production code.
// All HTTP responses are local fixtures, with no Gateway process or profile.
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const shell=path.resolve(__dirname,'../ui/shell');
async function main(){
  const browser=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER});
  const page=await browser.newPage({viewport:{width:1350,height:940}});
  let missing=false,runs=[],last;
  const errors=[],origin='http://home.gateway',hash='a'.repeat(64),txid='b'.repeat(64);
  page.setDefaultTimeout(6000);
  page.on('pageerror',e=>errors.push(e.message));
  const f=id=>page.locator('#tf-'+id),box=f('tables-dialog');
  const label=()=>box.locator('.tf-status').innerText();
  const data='0063036f72640001aa680063036f72640001bb68';
  await page.route('**/*',route=>{
    const url=new URL(route.request().url()),p=url.pathname,q=url.searchParams;
    assert.equal(url.origin,origin);
    const json=json=>route.fulfill({json});
    if(p==='/indexes')return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(shell,'indexes.html'),'utf8')
      .replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}')});
    if(p.startsWith('/shell/'))return route.fulfill({path:path.join(shell,p.slice(7))});
    const address={height:0,block_hash:hash},header={...address,transaction_count:1};
    if(p==='/api/v1/table/blocks')return json({total:1,rows:[header],tip_height:0});
    if(p==='/api/v1/table/block/fetch')errors.push('Unexpected peer or retention request');
    if(p==='/api/v1/table/block'){
      if(missing)return json({state:'missing_body',...address});
      const reply={state:'ready',...address,header,transaction_count:1,length:300};
      const rows={transactions:[{tx_index:0,coinbase:false,txid,input_count:2,output_count:0}],
        inputs:[{input_index:0,item_count:2},{input_index:1,item_count:2}],
        witnesses:[{item_index:0,item_count:2,data,data_length:data.length/2,data_offset:102,last_item_prefix:'c0',last_item_length:33},
          {item_index:1,item_count:2,data:'c0'+'00'.repeat(32),data_length:33,last_item_prefix:'c0',last_item_length:33}]}[q.get('view')];
      return json(rows?{...reply,rows,total:rows.length}:reply);
    }
    if(p.endsWith('/index/status')||p.endsWith('/index/progress'))
      return json({definitions:[],instances:[],live:[],jobs:[],providers:[],timeline:{tip_height:0,tip_hash:hash,tracks:[]},run:{prepared:{consumers:[]}}});
    if(p.endsWith('/index/layout'))return json({schema:3,order:{}});
    if(p==='/api/v1/table/secondary'){
      const {action,source}=route.request().postDataJSON();
      if(action==='sources')return json({sources:runs.map(({id,revision,state,from,to})=>({kind:'calculation',id,revision,state,from,to}))});
      if(action==='describe'){
        const run=runs.find(r=>r.id===source.id);
        return json({source,from:run.from,to:run.to,fields:{[run.scope]:run.definition.recipe.recipe.child.project},indexes:[]});
      }
    }
    if(p==='/api/v1/table/calculations'){
      if(q.get('child')!=='page')return json({runs});
      const req=last=route.request().postDataJSON();
      const {offset,limit,search}=req;
      const row={...address,txid,tx_index:0,input_index:1,item_index:0,occurrence:1,transaction_ordinal:3,
        'Inscription ID':txid+'i3','Body bytes':{$integer:'1'}};
      const rows=Array.from({length:26},(_,i)=>i?{...address,height:i+1,'Inscription ID':'row'+i}:row);
      if(req.order==='desc')rows.reverse();
      const hits=rows.filter(r=>!search||r[search.field]?.$integer===search.value||r[search.field]===search.value);
      const coverage=[{from:0,to:0},{from:2,to:26}];
      return json({name:'Inscriptions',parent:'witnesses',total:hits.length,offset,limit,rows:hits.slice(offset,offset+limit),
        coverage,field_coverage:{'Inscription ID':coverage,'Body bytes':[coverage[0]]},indexed:true,search_mode:'mixed'});
    }
    if(p.includes('/table/'))return json({state:'empty',jobs:[],runs:[],items:[],rows:[],sources:[]});
    return json({});
  });
  async function save(){
    await f('table-save').click();
    await box.waitFor({state:'hidden'}).catch(async()=>{throw Error((await label())+' '+errors.join());});
  }
  try{
    await page.goto(origin+'/indexes?embedded=1#table');
    await f('tables').click();
    await f('table-example').click();
    assert.equal(await f('table-name').inputValue(),'Inscriptions');
    await save();
    await page.locator('[data-track-group="child:inscriptions"]').waitFor({state:'attached'});
    await page.reload();
    await page.locator('[data-track-group="child:inscriptions"]').waitFor({state:'attached'});
    await f('tables').click();
    await f('table-list').selectOption({label:'Inscriptions'});
    assert((await f('table-count').inputValue()).includes('ORD_'));
    const d=page.waitForEvent('download');
    await f('table-export').click();const exported=await d;
    const text=await fs.promises.readFile(await exported.path(),'utf8');
    const original=JSON.parse(text);
    assert.equal(original.name,'Inscriptions');
    // Loading an expanded example beside an existing recipe must not
    // overwrite it. Filtering the editor never changes the stored projection.
    await f('table-example').click();
    assert.equal(await f('table-name').inputValue(),'Inscriptions 2');
    assert.match(await label(),/separate table/i);
    const find=f('table-field-filter'),formulaRows=box.locator('.tf-child-list').first().locator('textarea');
    assert.equal(await formulaRows.count(),original.fields.length);
    await find.fill('body sha');
    assert.equal(await box.locator('.tf-child-list').first().locator('textarea:visible').count(),1);
    await find.fill('no field with this name');
    assert.equal(await box.locator('.tf-child-list').first().locator('textarea:visible').count(),0);
    await f('table-field-add').click();
    assert.equal(await find.inputValue(),'');
    await formulaRows.last().fill('Extra = occurrence');
    await find.fill('extra');
    await save();
    const saved=await page.evaluate(()=>GatewayTableChildren.list());
    assert.deepEqual(saved[0],original);
    assert.deepEqual(saved[1].fields,[...original.fields,'Extra = occurrence']);
    await f('tables').click();await f('table-example').click();
    assert.equal(await f('table-name').inputValue(),'Inscriptions 3');
    assert.equal(await find.inputValue(),'');
    assert.equal(await formulaRows.count(),original.fields.length);
    await f('table-file').setInputFiles({name:'new.json',mimeType:'application/json',buffer:Buffer.from(text)});
    await box.locator('.tf-status').filter({hasText:'imported'}).waitFor();
    await f('table-name').fill('Second table');
    await save();
    await f('tables').click();await f('table-new').click();
    await f('table-name').fill('Doubles');
    await f('table-parent').selectOption('blocks');
    await f('table-count').fill('2');
    await box.locator('.tf-child-list textarea').first().fill('Answer = DOUBLE(occurrence + 2)');
    await box.getByText('Functions for this table').click();
    await f('table-function-add').click();
    await box.locator('details textarea').fill('function DOUBLE(value) { return value * 2n; }');
    await save();
    const show=async selector=>page.locator(selector).first().click();
    await show('[data-sheet-kind="blocks"] .index-browser-disclosure');
    await show('[data-child-table="Doubles"] summary');
    const results=page.locator('[data-child-table="Doubles"] tbody tr');
    await results.nth(1).waitFor();
    assert.deepEqual(await results.allTextContents(),['04','16']);
    await show('[data-branch="transactions"] summary');
    await show('[data-sheet-kind="transactions"] .index-browser-disclosure');
    await show('[data-branch="inputs"] summary');
    await page.locator('[data-sheet-kind="inputs"] .index-browser-disclosure').nth(1).click();
    await show('[data-branch="witnesses"] summary');
    await show('[data-sheet-kind="witnesses"] .index-browser-disclosure');
    await show('[data-child-table="Inscriptions"] summary');
    const records=page.locator('[data-child-table="Inscriptions"] tbody tr');
    await records.nth(1).waitFor();
    assert.equal(await records.nth(0).locator('td').nth(1).textContent(),txid+'i2');
    assert.equal(await records.nth(1).locator('td').nth(1).textContent(),txid+'i3');
    await page.reload();
    await page.locator('[data-track-group="child:inscriptions"]').waitFor({state:'attached'});
    const locate=()=>page.evaluate(block_hash=>window.GatewayTableChildren.locate({
      height:0,block_hash,tx_index:0,input_index:1,item_index:0,table:'Inscriptions',occurrence:1
    },{localOnly:true}),hash);
    missing=true;
    assert.equal(await locate(),false);
    missing=false;
    assert.equal(await locate(),true);
    assert.equal(await records.nth(1).getAttribute('aria-current'),'true');
    assert.equal(await records.nth(1).locator('td').nth(1).textContent(),txid+'i3');
    runs=await page.evaluate(()=>{
      const book=GatewayTableChildren.books().find(b=>b.data.recipe.child.name==='Inscriptions');
      return [['Inscription ID'],['Body bytes'],['Inscription ID']].map((names,i)=>{
        const recipe=structuredClone(GatewayChildTracks.project(book,names).data);
        if(i===2)recipe.recipe.child.count='99'; // Same name and fingerprint alone are insufficient.
        return {id:String(i).repeat(64),revision:'a'.repeat(64),state:'ready',from:0,to:i===1?0:26,scope:book.fields[0].scope,
          definition:{format:'gateway.table-run/1',runtime:'table-scan/1',mode:'fields',recipe}};
      });
    });
    await f('tables').click();await f('table-list').selectOption('Inscriptions');await f('table-open').click();
    const status=part=>f('saved-status').filter({hasText:part}).waitFor();
    const rows=f('saved-grid').locator('tbody tr');
    await status('1–25 of 26 rows');
    // A new batch from another tab must not interrupt an in-progress search
    // or erase draft range values while the same view is being refreshed.
    const fresh=async()=>{
      const received=page.waitForResponse(r=>r.url().includes('calculations?child=page'));
      await page.evaluate(()=>{
        const c=new BroadcastChannel('gateway.table.secondary.v1');
        c.postMessage('changed');c.close();
      });
      await received;await page.locator('#tf-saved-sheet[aria-busy=false]').waitFor();
    };
    await f('saved-bounds').locator('summary').click();await f('saved-from').fill('9');
    await f('saved-query').fill('012');await f('saved-query').focus();
    await fresh();
    assert.equal(await f('saved-from').inputValue(),'9');
    assert.equal(await f('saved-query').inputValue(),'012');
    assert(await f('saved-query').evaluate(n=>document.activeElement===n));
    await f('saved-query').fill('');await f('saved-from').fill('');
    await f('saved-bounds').locator('summary').click();
    const tab=page.locator('[role=tab][data-table-name="Inscriptions"]');
    assert(await tab.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Short table name clipped with room to spare');
    assert.equal(last.sources.length,2);
    assert.equal(last.limit,25);
    assert.match(await f('saved-coverage').innerText(),/Gaps 1.*Partial columns 1.*Body bytes/);
    assert.equal(await rows.nth(1).locator('[data-field="Body bytes"]').innerText(),'Not saved');
    await f('saved-next').click();await status('26–26');
    await f('saved-order').selectOption('desc');await status('1–25');
    assert.equal(await rows.first().locator('[data-field="height"]').innerText(),'26');
    await f('saved-column').selectOption('Body bytes');await f('saved-query').fill('1');await f('saved-search').click();
    await status('1 match · Used index and scanned saved rows');
    assert.match(await f('saved-coverage').innerText(),/Search includes only saved/);
    await f('saved-clear').click();await status('26 rows');
    await page.reload();await status('26 rows');
    await f('saved-column').selectOption('Inscription ID');await f('saved-query').fill(txid+'i3');
    await f('saved-search').click();await status('1 match');
    await rows.locator('.tf-saved-jump').click();
    await page.locator('[data-child-table="Inscriptions"] tr[aria-current=true]').waitFor();
    await page.locator('[role=tab][data-table-name="Inscriptions"]').click();
    await status('1 match');await f('saved-close').click();
    await page.reload();await f('tables').waitFor();
    assert.equal(await page.locator('[role=tab][data-table-name="Inscriptions"]').count(),0);
    console.log('PASS saved table identity, coverage, paging, order, search, clear, reload, parent jump and close.');
    assert.deepEqual(errors,[]);
    console.log('PASS Tables editor, save, reopen, export/import, custom function and two child rows with preceding input.');
  }catch(e){
    console.error(errors,await f('saved-status').allTextContents());throw e;
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
