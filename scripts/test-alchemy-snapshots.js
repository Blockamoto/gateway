'use strict';
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
 try{
   const p=await browser.newPage({hasTouch:true,viewport:{width:1024,height:740}});
   p.setDefaultTimeout(3500);
   const errors=[];p.on('pageerror',e=>errors.push(e.message));
   await p.setContent('<main id="saved-results"></main>');
   const root=path.join(__dirname,'..','ui','shell');
   await p.addStyleTag({path:path.join(root,'index-browser.css')});
   await p.addScriptTag({path:path.join(root,'bitcoin-sheet.js')});
   await p.addScriptTag({path:path.join(root,'index-browser.js')});
   await p.evaluate(()=>{
     window.reads=[];
     window.registry=[{id:'test',title:'Ledger',revision:'r1',coverage:[{start_height:0,end_height:41}],state:{ledger:true}}];
     const getRecipes=()=>window.registry;
     const api=async(url,body,{signal})=>{
       reads.push(url);
       const q=new URL(url,'http://localhost/').searchParams;
       if(q.get('index')==='other'&&q.get('revision')==='r2')return {index:'other',revision:'r2',height:Number(q.get('height')),state:'covered',block_hash:'second',rows:[{fields:{change:'received'}}]};
       if(q.get('revision')!=='r1'||q.get('index')!=='test')throw Error('lost revision');
       const height=Number(q.get('height')),name=q.get('snapshot'),next=q.get('cursor');
       const snapshots=[{mode:'utxo',name:'coins'},{mode:'sat_ranges',name:'segments'},{mode:'addresses',name:'destinations',field:'address'}];
       const result={height,index:'test',revision:'r1',block_hash:'hash',state:'covered',unit:'unit1',snapshots,rows:[{fields:{change:'spent'}}]};
       if(window.pageFixture){
        const unit=window.stableUnit?'unit1':'unit2';
        if(q.has('tx_index'))return {...result,unit,rows:[{fields:{field:window.stableUnit?'same-unit':'foreign-row'}}]};
        if(q.get('offset')==='40')return {...result,unit,transactions:[{tx_index:40,txid:window.stableUnit?'same-tx':'foreign-tx'}]};
        return {...result,next_offset:40,transactions:[{tx_index:0,txid:'first-tx'}]};
       }
       if(!name)return result;
       if(window.delaySnapshot===name){
        window.delaySnapshot=false;
        window.oldSignal=signal;
        // Simulate a non-cooperative reader that resolves even after cancellation.
        await new Promise(resolve=>{window.finishSnapshot=resolve});
       }
       const coin={outpoint:'previous:0',value_sats:10},page={coins:[coin]};
       if(!height)page.coins=[];
       else if(name==='coins'){
         if(next&&window.expired)throw Error('Snapshot continuation changed or expired, restart the lookup');
         if(next==='more')coin.outpoint='next:1';else page.next='more'
       }
       else if(name==='segments')coin.ranges=[[30,40]];
       else page.coins=[{address:'address-only'}];
       return {...result,snapshot:{name},first_cursor:'verified-first',page};
     };
     window.saved=window.GatewayIndexBrowser.mountSaved({document,root:document.querySelector('main'),api,getRecipes,getHeight:()=>0});saved.activate('test');
   });
   const view=p.locator('#index-browser-view'),body=p.locator('tbody');
   assert.equal(await p.locator('#index-browser-height').inputValue(),'41');
   await view.selectOption('coins');await body.getByText('previous:0').waitFor();
   await p.evaluate(()=>{window.delaySnapshot="segments"});
   await view.selectOption('segments');
   await p.waitForFunction(()=>!!window.finishSnapshot);
   await view.selectOption('coins');
   await body.getByText('previous:0').waitFor();
   const stale=await p.evaluate(async()=>{
    const row=document.querySelector('tbody tr');
    window.finishSnapshot();
    await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
    return {aborted:window.oldSignal.aborted,unchanged:row===document.querySelector('tbody tr')};
   });
   assert.deepEqual(stale,{aborted:true,unchanged:true});
   const nextPage=p.getByRole('button',{name:'Next page'}),previousPage=p.getByRole('button',{name:'Previous page'});
   await nextPage.focus();await p.keyboard.press('Enter');await body.getByText('next:1').waitFor();
   assert(await previousPage.evaluate(el=>document.activeElement===el),'Keyboard focus fell off the last page');
   await p.keyboard.press('Enter');await body.getByText('previous:0').waitFor();
   assert(await nextPage.evaluate(el=>document.activeElement===el),'Keyboard focus fell off the first page');
   assert.equal(await p.evaluate(()=>new URL(reads.at(-1),'http://localhost/').searchParams.get('cursor')),'verified-first');
   await p.evaluate(()=>{window.expired=true});
   await nextPage.click();await p.getByRole('button',{name:'Restart from page one'}).click();
   await body.getByText('previous:0').waitFor();
   assert.equal(await p.evaluate(()=>new URL(reads.at(-1),'http://localhost/').searchParams.get('cursor')),null);
   await p.evaluate(()=>{window.expired=false;window.delaySnapshot='coins';window.finishSnapshot=null});
   await nextPage.click();await p.waitForFunction(()=>!!window.finishSnapshot);
   await p.getByRole('button',{name:'Cancel check'}).click();
   assert.equal(await view.inputValue(),'');
   assert(await p.evaluate(()=>{window.finishSnapshot();return window.oldSignal.aborted}));
   await view.selectOption('coins');await body.getByText('previous:0').waitFor();
   await p.evaluate(()=>{window.delaySnapshot='coins';window.finishSnapshot=null});
   await nextPage.focus();
   await p.keyboard.press('Enter');
   await p.waitForFunction(()=>!!window.finishSnapshot);
   const input=p.locator('#index-browser-height');
   await input.focus();
   await p.evaluate(()=>window.finishSnapshot());
   await body.getByText('next:1').waitFor();
   assert(await input.evaluate(el=>document.activeElement===el),'Late pagination stole focus from the height field');
   await previousPage.tap();await body.getByText('previous:0').waitFor();
   await view.selectOption('segments');await p.getByRole('button',{name:'Output 1'}).click();await body.getByText('30 – 39').waitFor();
   await p.setViewportSize({width:390,height:780});
   await view.selectOption('destinations');await body.getByText('address-only').waitFor();
   assert(!/previous:0|spent/.test(await body.innerText()));
   await view.selectOption('');await body.getByText('spent',{exact:true}).waitFor();
   const producer=p.locator('#index-browser-producer'),height=p.locator('#index-browser-height');
   const other={id:'other',revision:'r2',title:'Second recipe'};
   await p.evaluate(other=>{registry.push(other);saved.refreshRecipes()},other);
   const count=await p.evaluate(()=>reads.length);
   await height.fill('');
   await producer.focus();await p.keyboard.press('ArrowDown');
   assert.equal(await producer.inputValue(),'other');
   assert.match(await p.getByRole('status').innerText(),/whole block height/);
   assert(!/spent/.test(await body.innerText()),'Old rows remained under the new recipe');
   assert.equal(await body.getByRole('button').count(),0);
   assert.equal(await p.evaluate(()=>reads.length),count);
   await producer.selectOption('test');
   await p.locator('#index-browser-height').fill('0');await p.getByRole('button',{name:'Show block'}).tap();
   await view.selectOption('coins');await body.getByText('No unspent outputs at this height.').waitFor();
   const before=await p.evaluate(()=>{registry.pop();const n=reads.length;saved.activate('other',17);return n});
   assert.equal(await p.evaluate(()=>reads.length),before,'A missing recipe must not read another recipe');
   assert.equal(await producer.inputValue(),'');
   assert.equal(await height.isDisabled(),true);
   await p.evaluate(other=>{registry.push(other);saved.refreshRecipes()},other);
   await body.getByText('received',{exact:true}).waitFor();
   assert.equal(await producer.inputValue(),'other');
   assert.equal(await height.inputValue(),'17');
   assert.equal(await p.evaluate(()=>reads.length),before+1);
   await p.evaluate(()=>{registry.pop();saved.refreshRecipes()});
   assert.equal(await producer.inputValue(),'');
   assert(!/received/.test(await body.innerText()));
   await producer.selectOption('test');
   await body.getByText('spent',{exact:true}).waitFor();
   await p.evaluate(other=>{registry.push(other);saved.refreshRecipes()},other);
   assert.equal(await producer.inputValue(),'test','A delayed update must respect manual selection');
   const priorRevision=await p.evaluate(()=>{
    const before=reads.length;
    registry[0]={...registry[0],revision:'older'};
    saved.activate('test',41,'r1');
    return reads.length-before;
   });
   assert.equal(priorRevision,0,'Read fields for an old revision while waiting for the saved one');
   assert.equal(await producer.inputValue(),'');
   assert.match(await p.getByRole('status').innerText(),/revision/i);
   await p.evaluate(()=>{registry[0]={...registry[0],revision:'r1'};saved.refreshRecipes()});
   await body.getByText('spent',{exact:true}).waitFor();
   assert.equal(await height.inputValue(),'41');
   // One height, block hash and recipe revision can be read again after repair.
   // A nested result or the next page must still belong to the displayed unit.
   await p.evaluate(()=>{window.pageFixture=true;saved.activate('test',41)});
   const transaction=p.getByRole('button',{name:'Transaction 0',exact:true});
   await transaction.click();
   await p.waitForFunction(()=>document.querySelector('tbody').textContent.match(/changed|foreign-row/));
   assert(!/foreign-row/.test(await body.innerText()),'Mixed a nested row from a replacement result into the old unit');
   assert.match(await body.innerText(),/saved result changed/i);
   await p.evaluate(()=>{window.stableUnit=true});
   await p.getByRole('button',{name:'Retry'}).click();
   await body.getByText('same-unit',{exact:true}).waitFor();
   assert.match(await p.getByRole('status').innerText(),/Checked .*block 41/);
   await p.evaluate(()=>{window.stableUnit=false});
   await p.getByRole('button',{name:'Show more'}).click();
   await p.waitForFunction(()=>document.querySelector('tbody').textContent.match(/changed|foreign-tx/));
   assert(!/foreign-tx/.test(await body.innerText()),'Merged transactions from different results');
   assert.match(await body.innerText(),/saved result changed/i);
   await p.evaluate(()=>{window.stableUnit=true});
   await p.getByRole('button',{name:'Retry'}).tap();
   await body.getByText('same-tx',{exact:true}).waitFor();
   assert.equal(await transaction.count(),1);
   assert.deepEqual(errors,[]);
   console.log('PASS recipe switching, delayed registry, current height, previous/next pages, sat interval, projected address, block changes and Genesis empty state');
 }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
