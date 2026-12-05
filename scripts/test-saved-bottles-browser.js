'use strict';
// Both consumers use the same offline rows. The editor lives in a separate document.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage();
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
      const entry={schema:{custom_field:'text'},id:'demo',revision:'1'.repeat(64),title:'Offline'};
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
          const selected=key==='custom_field'?[{tx_index:0,output_index:0,fields:rows[0].fields}]:[];
          return Response.json({...block,coverage:[{index:'demo',title:'Offline',state:key==='missing'?'not_run':'covered'}],rows:selected,total:selected.length});
        }
        if(pathname.endsWith('/saved'))return Response.json({...block,coverage:[],rows:rows.map(row=>({...row,title:entry.title})),total:2});
        window.bodyRequests++;
        if(searchParams.get('view')==='transactions')return Response.json({...block,rows:[{tx_index:0,txid:'0'.repeat(64)}],total:1});
        return Response.json(block);
      };
      GatewayTableFields.mount({document,root:document.querySelector('main'),sparsePolicy:()=>false}).activate();
    });
    const fields=page.getByRole('button',{name:'Fields',exact:true});
    await fields.click();
    const chooser=page.locator('.sheet-field-chooser');
    const nonce=chooser.getByRole('checkbox',{name:'Nonce'});
    await nonce.uncheck();
    assert.equal(await page.locator('.sheet-grid th[hidden]').count(),1);
    await nonce.check();
    await chooser.getByRole('button',{name:/Offline/}).click();
    const focus=page.locator('.sheet-collection');
    await focus.getByText('0.0.0',{exact:true}).waitFor();
    assert.equal(await focus.locator('.bt-record').count(),1);
    for(const [collection,label] of [['missing','Not indexed'],['empty','Checked · no matches']]){
      await page.evaluate(collection=>window.dispatchEvent(new CustomEvent('gateway:show-collection',{detail:{recipeId:'demo',collection,height:0}})),collection);
      await focus.getByText(label,{exact:true}).waitFor();
    }
    assert.equal(await page.evaluate(()=>window.bodyRequests),0);
    await focus.getByRole('button',{name:'Close'}).click();
    await page.getByRole('button',{name:'Block 0',exact:true}).click();
    const saved=page.locator('.table-saved-block'),editor=page.frameLocator('iframe').locator('body');
    for(const container of [saved,editor]){
      const record=container.locator('.bt-record');
      await record.waitFor();
      const before=await page.evaluate(()=>window.events);
      assert.doesNotMatch(await container.innerText(),/"header"|\{"nonce"/);
      assert.match(await container.innerText(),/custom_field/);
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
