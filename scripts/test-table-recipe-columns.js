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
      for(const name of ['bitcoin-sheet','sheet-sizing','collections','table-expressions','table-derived','table-formulas','table-fields'])await page.addScriptTag({path:path.resolve(__dirname,'../ui/shell/'+name+'.js')});
      await page.addStyleTag({path:path.resolve(__dirname,'../ui/shell/index-browser.css')});
      await page.evaluate(()=>{
        const block={height:0,block_hash:'0'.repeat(64)},tx={tx_index:3,txid:'f'.repeat(64)};
        const entries=['blocks','transactions','inputs','outputs','witnesses'].map(kind=>({kind,id:kind,title:kind,revision:'a'.repeat(64),schema:{score:'uint'}}));
        const first={tx_index:0,txid:'c'.repeat(64)},late={tx_index:8021,txid:'e'.repeat(64)};
        const data={blocks:[block],transactions:[tx,late,first],inputs:[{input_index:1}],outputs:[{output_index:1},{output_index:0}],witnesses:[{item_index:0}],script:[]};
        const rows={blocks:[{}],transactions:[first,tx],inputs:[{...tx,input_index:1}],outputs:[{...tx,output_index:0},{...tx,output_index:1}],witnesses:[{...tx,input_index:1,item_index:0}]};
        // Add three independent columns on a dense block page. The middle
        // column is only indexed on even heights.
        window.replaceAnchor=()=>{
          data.blocks[1]={...data.blocks[1],block_hash:'d'.repeat(64)};
          return table.refreshBlockView();
        };
        window.dense=()=>{
          window.bad=null;
          data.blocks=Array.from({length:30},(_,height)=>({...block,height,block_hash:height.toString(16).padStart(64,'0')}));
          for(const id of ['alpha','beta','gamma']){
            entries.push({kind:'blocks',id,title:id,revision:'a'.repeat(64),schema:{score:'uint'}});
          }
          reads.length=0;
          table.refresh();
        };
        window.reads=[];window.failures=[];window.txReads=[];
        window.fetch=async(url,opt)=>{
          const {pathname,searchParams:q}=new URL(url,location.href);
          if(opt.method==='POST')failures.push(url);
          if(pathname.endsWith('/recipe-tracks'))return Response.json({recipes:entries});
          if(pathname.endsWith('/saved-blocks')){
            const index=q.get('recipe'),revision=q.get('revision'),batch=q.get('blocks').split(',');
            if(batch.length>10||revision!=='a'.repeat(64)||q.get('collection')!=='score')failures.push(url);
            reads.push(index);
            const pages=batch.map(pair=>{
              const height=Number(pair.split(':')[0]),anchor=data.blocks[height];
              if(pair!==height+':'+anchor.block_hash)failures.push(url);
              const missing=index==='beta'&&height%2&&height!==window.published;
              const row={index,revision,fields:{score:height}};
              const result=missing?[]:[row];
              const page={...anchor,coverage:[{index,revision,state:missing?'not_run':'covered'}],rows:result,total:result.length};
              if(window.bad==='batch'&&index==='alpha'){
                if(height===0)page.error='Read separately';
                if(height===1)page.block_hash='b'.repeat(64);
                if(height===2)page.coverage[0].revision='c'.repeat(64);
                if(height===3)page.error='private-file-error';
                if(height===4){page.rows=[row,row];page.total=5001}
                if(height===5)row.tx_index=0;
                if(height===6){page.rows=[];page.total=0;page.coverage[0].state='checked_empty'}
                if(height===8)page.coverage[0].state='corrupt';
                if(height===9)page.rows=[];
                if(height===10)row.revision='d'.repeat(64);
              }
              return page;
            });
            return Response.json({pages});
          }
          if(pathname.endsWith('/saved')){
            const index=q.get('recipe'),revision='a'.repeat(64);
            reads.push(index);
            if(index==='transactions'){
              txReads.push(q.get('offset'));
              if(q.get('tx_indices')!=='3,8021,0'||['tx_index','input_index','output_index','item_index'].some(k=>q.has(k)))failures.push(url);
            }else if(q.has('tx_indices'))failures.push(url);
            if(['alpha','beta','gamma'].includes(index)){
              const height=Number(q.get('height')),anchor=data.blocks[height];
              if(!anchor||q.get('block_hash')!==anchor.block_hash)failures.push(url);
              const missing=index==='beta'&&height%2&&height!==window.published;
              const result=missing?[]:[{index,revision,fields:{score:height}}];
              return Response.json({...anchor,coverage:[{index,revision,state:missing?'not_run':'covered'}],rows:result,total:result.length});
            }
            if(!index||q.get('collection')!=='score'||q.get('block_hash')!==block.block_hash)failures.push(url);
            const result=rows[index].map((r,i)=>({...r,index,revision,fields:{score:entries.findIndex(e=>e.id===index)*10+i}}));
            if(index==='transactions'){
              if(window.bad==='extra')result.push({...result[0],tx_index:14});
              if(window.bad==='nested')result[0].input_index=0;
              if(window.bad==='wrongID')result[0].txid='b'.repeat(64);
              if(window.bad==='many'){
                const offset=Number(q.get('offset')),total=4001;
                const values=Array(Math.min(200,total-offset)).fill(result[1]);
                return Response.json({...block,coverage:[{index,revision,state:'covered',unit:'abc',row_count:total}],
                  rows:values,total,next_offset:offset+values.length});
              }
            }
            if(window.bad==='transaction'&&index==='outputs')result[0].txid='b'.repeat(64);
            if(window.bad==='duplicate'&&index==='outputs')result.push({...result[0]});
            const coverage=[{index,state:window.bad==='missing'?'not_run':'covered',revision:window.bad==='revision'?'c'.repeat(64):revision}];
            return Response.json({...block,coverage,rows:result,total:result.length,block_hash:window.bad==='hash'?'1'.repeat(64):block.block_hash});
          }
          const key=pathname.endsWith('/blocks')?'blocks':q.get('view');
          const result=data[key]||[];
          return Response.json({...block,state:'ready',header:{offset:0,length:80},transaction_count:8022,rows:result,total:result.length});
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
      const measured=chooser.locator('[data-choice^="blocks bytes length "]');
      assert.match(await measured.innerText(),/Formula/);
      assert.equal(await measured.locator('small').getAttribute('title'),'Block bytes = body_end - offset');
      assert.equal(await chooser.locator('[data-choice^="blocks offset offset "] small').getAttribute('title'),'Block offset = 0');
      for(const kind of ['blocks','transactions','inputs','outputs','witnesses'])await chooser.getByRole('checkbox',{name:new RegExp('Show '+kind)}).check();
      await chooser.getByRole('button',{name:'Close'}).click();
      for(const [kind,values] of Object.entries({blocks:['0'],transactions:['11','No match','10'],inputs:['20'],outputs:['31','30'],witnesses:['40']})){
        await cell(kind).first().getByText(values[0],{exact:true}).waitFor();
        assert.deepEqual(await cell(kind).allTextContents(),values);
      }
      for(const [bad,expected] of Object.entries({extra:'Invalid transaction result',nested:'Invalid transaction result',wrongID:'Position mismatch',many:'4001 matches'})){
        await page.evaluate(bad=>{window.txReads=[];window.bad=bad;table.refresh()},bad);
        const target=bad==='many'?cell('transactions').first():cell('transactions').last();
        await target.getByText(expected,{exact:true}).waitFor();
        await page.waitForFunction(()=>txReads.length>0);
        assert.deepEqual(await page.evaluate(()=>txReads),Array.from({length:bad==='many'?21:1},(_,i)=>String(i*200)));
      }
      for(const [bad,expected] of Object.entries({transaction:'Position mismatch',duplicate:'2 matches',revision:'Recipe changed',missing:'Not indexed',hash:'Block changed'})){
        await page.evaluate(bad=>{window.bad=bad;table.refresh()},bad);
        await cell('outputs').last().getByText(expected,{exact:true}).waitFor();
      }
      await button('Fields').click();
      for(const kind of ['blocks','transactions','inputs','outputs','witnesses'])await chooser.getByRole('checkbox',{name:new RegExp('Show '+kind)}).uncheck();
      await chooser.getByRole('button',{name:'Close'}).click();
      await page.evaluate(()=>dense());
      await button('Block 29').waitFor();
      await button('Fields').click();
      const pick=name=>chooser.getByRole('checkbox',{name:new RegExp('Show '+name)});
      const blockValues=cell('blocks');
      for(const name of ['alpha','beta','gamma']){
        await pick(name).check();
        await blockValues.last().getByText(name==='beta'?'Not indexed':'29',{exact:true}).waitFor();
      }
      const readCounts=()=>page.evaluate(()=>['alpha','beta','gamma'].map(id=>reads.filter(key=>key===id).length));
      console.log('Dense page reads for three columns',await readCounts());
      assert.deepEqual(await readCounts(),[3,3,3]);
      await page.evaluate(()=>table.refreshBlockView());
      assert.deepEqual(await readCounts(),[3,3,3],'Resolving a block should not re-read unchanged saved columns');
      await pick('beta').uncheck();
      assert.equal(await blockValues.count(),60);
      assert.deepEqual(await readCounts(),[3,3,3]);
      await pick('beta').check();
      await blockValues.last().getByText('Not indexed',{exact:true}).waitFor();
      assert.deepEqual(await readCounts(),[3,6,3]);
      await chooser.getByRole('button',{name:'Close'}).click();
      await page.evaluate(()=>table.refresh());
      await blockValues.last().getByText('Not indexed',{exact:true}).waitFor();
      await page.waitForFunction(()=>reads.filter(id=>id==='beta').length===9);
      assert.deepEqual(await readCounts(),[6,9,6]);
      await page.evaluate(()=>{window.bad='batch';table.refresh()});
      const alpha=page.locator('td[data-recipe-column*="alpha"]');
      await alpha.nth(4).getByText('5001 matches').waitFor();
      await alpha.first().getByText('0',{exact:true}).waitFor();
      assert.deepEqual((await alpha.allTextContents()).slice(0,8),['0','Block changed','Recipe changed','Unreadable result','5001 matches','Invalid block result','No match','7']);
      await alpha.nth(10).getByText('Recipe changed',{exact:true}).waitFor();
      assert.deepEqual((await alpha.allTextContents()).slice(8,11),['Unreadable result','Invalid block result','Recipe changed']);
      assert.deepEqual(await readCounts(),[10,12,9]);
      await page.evaluate(()=>{window.bad=null;window.replaceAnchor()});
      await alpha.nth(1).getByText('1',{exact:true}).waitFor();
      assert.deepEqual(await readCounts(),[13,15,12],'A replaced block must revalidate the visible recipe columns');
      const beta=page.locator('td[data-recipe-column*="beta"]');
      await beta.nth(1).getByText('Not indexed',{exact:true}).waitFor();
      await page.evaluate(()=>{window.published=1;table.refreshPublished('beta','a'.repeat(64),1,1)});
      await beta.nth(1).getByText('1',{exact:true}).waitFor();
      assert.deepEqual(await readCounts(),[13,16,12],'Only the recipe at the published height was re-read');
      await page.evaluate(()=>table.refreshPublished('beta','a'.repeat(64),30,60));
      assert.deepEqual(await readCounts(),[13,16,12],'Progress beyond the visible page requires no reads');
      await page.evaluate(()=>{window.published=undefined;return table.refresh()});
      await beta.nth(1).getByText('Not indexed',{exact:true}).waitFor();
      await page.evaluate(()=>{window.published=1;return table.refresh()});
      await beta.nth(1).getByText('1',{exact:true}).waitFor();
      assert.equal(await beta.nth(3).textContent(),'Not indexed');
      assert.deepEqual(await readCounts(),[19,22,18],'Publication refresh must re-read visible results');
      assert.deepEqual(await page.evaluate(()=>failures),[]);assert.deepEqual(errors,[]);
      await page.close();
      console.log('PASS recipe columns, all five row types, reordered outputs, missing coverage, conflicting IDs, revision and fork',width);
    }
  }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
