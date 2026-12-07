'use strict';
// No profile, network, block fetch or write. Coordinates come from the saved
// envelope, never from a value or its position in an array.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
(async()=>{
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    for(const width of [1360,390]){
      const page=await browser.newPage({viewport:{width,height:820}});
      page.setDefaultTimeout(6000);
      const errors=[];page.on('pageerror',e=>errors.push(e.message));
      await page.route('http://127.0.0.1/',r=>r.fulfill({contentType:'text/html',body:'<main id="indexed-fields-panel"></main>'}));
      await page.goto('http://127.0.0.1/');
      for(const name of ['bitcoin-sheet','sheet-sizing','collections','table-fields'])await page.addScriptTag({path:path.resolve(__dirname,'../ui/shell/'+name+'.js')});
      await page.addStyleTag({path:path.resolve(__dirname,'../ui/shell/index-browser.css')});
      await page.evaluate(()=>{
        const block={height:0,block_hash:'0'.repeat(64)},tx={tx_index:3,txid:'f'.repeat(64)};
        const entries=['blocks','transactions','inputs','outputs','witnesses'].map(kind=>({kind,id:kind,title:kind,revision:'a'.repeat(64),schema:{score:'uint'}}));
        const data={blocks:[block],transactions:[tx],inputs:[{input_index:1}],outputs:[{output_index:1},{output_index:0}],witnesses:[{item_index:0}],script:[]};
        const rows={blocks:[{}],transactions:[tx],inputs:[{...tx,input_index:1}],outputs:[{...tx,output_index:0},{...tx,output_index:1}],witnesses:[{...tx,input_index:1,item_index:0}]};
        window.reads=[];window.failures=[];
        window.fetch=async(url,opt)=>{
          const {pathname,searchParams:q}=new URL(url,location.href);
          if(opt.method==='POST')failures.push(url);
          if(pathname.endsWith('/recipe-tracks'))return Response.json({recipes:entries});
          if(pathname.endsWith('/saved')){
            const index=q.get('recipe'),revision='a'.repeat(64);
            reads.push(index);
            if(!index||q.get('collection')!=='score'||q.get('block_hash')!==block.block_hash)failures.push(url);
            const result=rows[index].map((r,i)=>({...r,index,revision,fields:{score:entries.findIndex(e=>e.id===index)*10+i}}));
            if(window.bad==='transaction'&&index==='outputs')result[0].txid='b'.repeat(64);
            if(window.bad==='duplicate'&&index==='outputs')result.push({...result[0]});
            const coverage=[{index,state:window.bad==='missing'?'not_run':'covered',revision:window.bad==='revision'?'c'.repeat(64):revision}];
            return Response.json({...block,coverage,rows:result,total:result.length,block_hash:window.bad==='hash'?'1'.repeat(64):block.block_hash});
          }
          const key=pathname.endsWith('/blocks')?'blocks':q.get('view');
          const result=data[key]||[];
          return Response.json({...block,state:'ready',header:{offset:0,length:80},transaction_count:4,rows:result,total:result.length});
        };
        window.table=GatewayTableFields.mount({document,root:document.querySelector('main')});table.activate();
      });
      const button=name=>page.getByRole('button',{name,exact:true});
      const cell=kind=>page.locator('[data-sheet-kind="'+kind+'"] > .sheet-scroll > table > tbody > tr[data-position] > td[data-recipe-column]');
      await button('Block 0').click();await button('Transaction 3').click();await button('Input 1 · transaction 3').click();
      await button('Witness item 0 · input 1 · transaction 3').waitFor();
      assert.equal(await page.locator('.table-saved-block').count(),0);
      assert.deepEqual(await page.evaluate(()=>reads),[]);
      await button('Fields').click();
      const chooser=page.locator('.sheet-field-chooser');
      await button('Show all Bitcoin columns').click();assert.deepEqual(await page.evaluate(()=>reads),[]);
      assert.match(await chooser.locator('[data-choice="blocks bytes length"]').innerText(),/Derived/);
      assert.match(await chooser.locator('[data-choice="blocks offset offset"]').innerText(),/Derived/);
      for(const kind of ['blocks','transactions','inputs','outputs','witnesses'])await chooser.getByRole('checkbox',{name:new RegExp('Show '+kind)}).check();
      await chooser.getByRole('button',{name:'Close'}).click();
      for(const [kind,values] of Object.entries({blocks:['0'],transactions:['10'],inputs:['20'],outputs:['31','30'],witnesses:['40']})){
        await cell(kind).first().getByText(values[0],{exact:true}).waitFor();
        assert.deepEqual(await cell(kind).allTextContents(),values);
      }
      for(const [bad,expected] of Object.entries({transaction:'Position mismatch',duplicate:'2 matches',revision:'Recipe changed',missing:'Not indexed',hash:'Block changed'})){
        await page.evaluate(bad=>{window.bad=bad;table.refresh()},bad);
        await cell('outputs').last().getByText(expected,{exact:true}).waitFor();
      }
      assert.deepEqual(await page.evaluate(()=>failures),[]);assert.deepEqual(errors,[]);
      await page.close();
      console.log('PASS recipe columns, all five row types, reordered outputs, missing coverage, conflicting IDs, revision and fork',width);
    }
  }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
