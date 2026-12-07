'use strict';
// Both consumers use the same offline rows. The editor lives in a separate document.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const compact=process.argv.includes('--compact');
    const page=await browser.newPage(compact?{viewport:{width:360,height:740},hasTouch:true}:{});
    page.setDefaultTimeout(5000);
    const errors=[];page.on('pageerror',e=>errors.push(e.message));
    await page.route('http://127.0.0.1/',r=>r.fulfill({contentType:'text/html',body:'<main></main><iframe></iframe>'}));
    await page.goto('http://127.0.0.1/');
    for(const file of ['bitcoin-sheet','sheet-sizing','bottle-table','table-fields','index-browser','collections']){
      await page.addScriptTag({path:path.resolve(__dirname,'../ui/shell/'+file+'.js')});
    }
    await page.addStyleTag({path:path.resolve(__dirname,'../ui/shell/index-browser.css')});
    await page.evaluate(()=>{
      const block={height:0,block_hash:'0'.repeat(64),transaction_count:1,state:'ready',storage:'temporary'};
      const entry={schema:{custom_field:'text',total:'uint'},id:'demo',revision:'1'.repeat(64),title:'Offline'};
      const value=JSON.stringify({header:{nonce:2083236893,merkle_root:'1'.repeat(64)},transaction_count:1,
        transactions:[{inputs:[],outputs:[{value_sats:5000000000,script_pubkey:'ab'.repeat(3000)}]}]});
      const rows=[{fields:{bottle:'custom_field',value,group:'block'}},{fields:{bottle:'total',value:50,group:'block'}}];
      const editor=document.querySelector('iframe').contentDocument;
      GatewayIndexBrowser.mountSaved({document:editor,root:editor.body,getRecipes:()=>[entry],
        api:async()=>({...block,index:entry.id,revision:entry.revision,state:'covered',rows})}).activate(entry.id,0);
      window.events=0;document.addEventListener('gateway:table-position',()=>window.events++);
      document.querySelector('main').id='indexed-fields-panel';window.bodyRequests=0;
      window.fetch=async url=>{
        const {pathname,searchParams}=new URL(url,location.href);
        if(pathname.endsWith('/blocks'))return Response.json({rows:[block],total:1});
        if(pathname.endsWith('/recipe-tracks'))return Response.json({recipes:[entry]});
        if(pathname.endsWith('/saved')&&searchParams.has('recipe')){
          const key=searchParams.get('collection');
          if(key==='paged'){
            const offset=Number(searchParams.get('offset')),limit=Number(searchParams.get('limit')),total=window.collectionSize;
            window.pageReads.push(offset);
            const rows=Array.from({length:Math.max(0,Math.min(limit,total-offset))},(_,i)=>({tx_index:i+offset,fields:{paged:i+offset}}));
            return Response.json({...block,coverage:[{index:'demo',title:'Offline',state:'covered',row_count:total}],rows,total,next_offset:offset+limit<total?offset+limit:null});
          }
          const selected=searchParams.get('limit')==='200'?rows.filter(r=>r.fields.bottle===key).map(r=>({...r,index:entry.id,revision:entry.revision})):
            key==='custom_field'?[{tx_index:0,output_index:0,fields:rows[0].fields}]:[];
          return Response.json({...block,coverage:[{index:'demo',revision:entry.revision,title:'Offline',state:key==='missing'?'not_run':'covered'}],rows:selected,total:selected.length});
        }
        if(pathname.endsWith('/saved'))return Response.json({...block,coverage:[],rows:rows.map(row=>({...row,title:entry.title})),total:2});
        window.bodyRequests++;
        if(searchParams.get('view')==='transactions')return Response.json({...block,rows:[{tx_index:0,txid:'0'.repeat(64)}],total:1});
        return Response.json(block);
      };
      window.table=GatewayTableFields.mount({document,root:document.querySelector('main'),sparsePolicy:()=>false});
      window.table.activate();
    });
    const fields=page.getByRole('button',{name:'Fields',exact:true});
    await fields.click();
    const chooser=page.locator('.sheet-field-chooser');
    const nonce=chooser.getByRole('checkbox',{name:'Nonce'});
    await nonce.uncheck();
    assert.equal(await page.locator('.sheet-grid th[hidden]').count(),1);
    await nonce.check();
    await chooser.getByRole('button',{name:/Offline.*Custom field/}).click();
    const focus=page.locator('.sheet-collection');
    await focus.getByText('0.0.0',{exact:true}).waitFor();
    assert.equal(await focus.locator('.bt-record').count(),1);
    for(const [collection,label] of [['missing','Not indexed'],['empty','Checked · no matches']]){
      await page.evaluate(collection=>window.dispatchEvent(new CustomEvent('gateway:show-collection',{detail:{recipeId:'demo',collection,height:0}})),collection);
      await focus.getByText(label,{exact:true}).waitFor();
    }
    await page.evaluate(()=>{
      window.pageReads=[];window.collectionSize=61;
      window.dispatchEvent(new CustomEvent('gateway:show-collection',{detail:{recipeId:'demo',collection:'paged',height:0}}));
    });
    const next=focus.getByRole('button',{name:'Next'}),previous=focus.getByRole('button',{name:'Previous'});
    const expectPage=label=>focus.getByText(label,{exact:true}).waitFor();
    const resize=total=>page.evaluate(total=>{window.collectionSize=total;window.table.refresh()},total);
    if(compact)await next.tap();else await next.click();
    await next.press('Enter');
    await expectPage('Saved · 61–61 of 61');
    await resize(31);
    await expectPage('Saved · 31–31 of 31');
    assert.equal(await focus.locator('tbody tr').count(),1);
    await previous.press('Space');
    await expectPage('Saved · 1–30 of 31');
    await next.click();
    await expectPage('Saved · 31–31 of 31');
    await resize(0);
    await expectPage('Checked · no matches');
    await resize(1);
    await expectPage('Saved · 1–1 of 1');
    assert.deepEqual(await page.evaluate(()=>window.pageReads),[0,30,60,60,30,0,30,30,0]);
    assert.equal(await page.evaluate(()=>window.bodyRequests),0);
    await focus.getByRole('button',{name:'Close'}).click();
    await page.getByRole('button',{name:'Block 0',exact:true}).click();
    assert.equal(await page.locator('.table-saved-block').count(),0);
    await fields.click();
    await chooser.getByRole('checkbox',{name:/Show Offline.*Custom field/}).check();
    await chooser.getByRole('checkbox',{name:/Show Offline.*Total/}).check();
    await chooser.getByRole('button',{name:'Close'}).click();
    const saved=page.locator('.sheet-grid[aria-label=Blocks] > tbody > tr[data-position]'),editor=page.frameLocator('iframe').locator('body');
    for(const container of [saved,editor]){
      const record=container.locator('.bt-record');
      await record.waitFor();
      const before=await page.evaluate(()=>window.events);
      assert.doesNotMatch(await container.innerText(),/"header"|\{"nonce"/);
      if(container===editor)assert.match(await container.innerText(),/custom_field/);
      assert.match(await container.innerText(),/\b50\b/);
      const toggle=record.locator(':scope > .bt-button');
      if(await toggle.getAttribute('aria-expanded')!=='true')await toggle.click();
      await record.getByRole('button',{name:/Transactions/}).click();
      await record.getByRole('button',{name:/Outputs/}).click();
      await record.getByText('5,000,000,000',{exact:true}).click();
      await record.locator('summary').click();
      assert.equal((await record.locator('code').innerText()).length,6000);
      assert.equal(await page.evaluate(()=>window.events),before);
      await toggle.click();
      assert.equal(await toggle.getAttribute('aria-expanded'),'false');
    }
    for(const format of ['json','cbor']){
      await page.evaluate(format=>{
        const host=document.createElement('aside');host.id='reader';document.body.append(host);
        const value=JSON.stringify({_alchemy_reader:format,display_name:'<b>Safe</b>',quantity:'18446744073709551615',active:false});
        GatewayBottleTable.mount(host,value,'message',{open:true});
        GatewayBottleTable.mount(host,value,'message',{open:true,path:['quantity']});
        GatewayBottleTable.mount(host,value,'message',{open:true,path:['absent']});
      },format);
      const host=page.locator('#reader'),grids=host.locator('.bt-grid');
      assert.equal(await grids.count(),3);
      assert.equal(await host.locator('b').count(),0);
      assert.deepEqual(await grids.nth(0).locator('td').allTextContents(),['<b>Safe</b>','18446744073709551615','false']);
      assert.deepEqual(await grids.nth(1).locator('td').allTextContents(),['18446744073709551615']);
      assert.deepEqual(await grids.nth(2).locator('td').allTextContents(),['—']);
      assert.doesNotMatch(await host.innerText(),/alchemy.reader/i);
      await host.evaluate(node=>node.remove());
    }
    assert.deepEqual(errors,[]);
    console.log('PASS saved browser and table hierarchy, metadata, scalar, long bytes, parent navigation');
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
