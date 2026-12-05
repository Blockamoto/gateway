'use strict';
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
 try{
   const p=await browser.newPage({viewport:{width:1024,height:740}});
   p.setDefaultTimeout(3500);
   const errors=[];p.on('pageerror',e=>errors.push(e.message));
   await p.setContent('<main id="saved-results"></main>');
   const root=path.join(__dirname,'..','ui','shell');
   await p.addStyleTag({path:path.join(root,'index-browser.css')});
   await p.addScriptTag({path:path.join(root,'index-browser.js')});
   await p.evaluate(()=>{
     const getRecipes=()=>[{id:'test',title:'Ledger',revision:'r1',coverage:[{start_height:0,end_height:41}],state:{ledger:true}}];
     const api=async url=>{
       const q=new URL(url,'http://localhost/').searchParams;
       if(q.get('revision')!=='r1'||q.get('index')!=='test')throw Error('lost revision');
       const height=Number(q.get('height')),name=q.get('snapshot'),next=q.get('cursor');
       const snapshots=[{mode:'utxo',name:'coins'},{mode:'sat_ranges',name:'segments'},{mode:'addresses',name:'destinations',field:'address'}];
       const result={height,index:'test',revision:'r1',block_hash:'hash',state:'covered',unit:'unit1',snapshots,rows:[{fields:{change:'spent'}}]};
       if(!name)return result;
       const coin={outpoint:'previous:0',value_sats:10},page={coins:[coin]};
       if(!height)page.coins=[];
       else if(name==='coins'){if(next==='more')coin.outpoint='next:1';else page.next='more'}
       else if(name==='segments')coin.ranges=[[30,40]];
       else page.coins=[{address:'address-only'}];
       return {...result,snapshot:{name},page};
     };
     window.GatewayIndexBrowser.mountSaved({document,root:document.querySelector('main'),api,getRecipes,getHeight:()=>0}).activate('test');
   });
   const view=p.locator('#index-browser-view'),body=p.locator('tbody');
   assert.equal(await p.locator('#index-browser-height').inputValue(),'41');
   await view.selectOption('coins');await body.getByText('previous:0').waitFor();
   await p.getByText('Next page').click();await body.getByText('next:1').waitFor();
   await p.getByText('Previous page').click();await body.getByText('previous:0').waitFor();
   await view.selectOption('segments');await p.getByRole('button',{name:'Output 1'}).click();await body.getByText('30 – 39').waitFor();
   await p.setViewportSize({width:390,height:780});
   await view.selectOption('destinations');await body.getByText('address-only').waitFor();
   assert(!/previous:0|spent/.test(await body.innerText()));
   await view.selectOption('');await body.getByText('spent',{exact:true}).waitFor();
   await p.locator('#index-browser-height').fill('0');await p.getByRole('button',{name:'Show block'}).click();
   await view.selectOption('coins');await body.getByText('No unspent outputs at this height.').waitFor();
   assert.deepEqual(errors,[]);
   console.log('PASS current height, previous/next pages, sat interval, projected address, block changes and Genesis empty state');
 }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
