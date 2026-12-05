'use strict';
// Only use on an empty disposable profile. Saves a copy of every template.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const url=new URL(process.argv[2]);assert.equal(url.hostname,'127.0.0.1');
 const browser=await chromium.launch({channel:'msedge'});
 const page=await browser.newPage({viewport:{width:1360,height:900},reducedMotion:'reduce'});
 const errors=[];page.on('pageerror',e=>errors.push(e.message));
 const registry=url.origin+'/api/v1/index/recipe-tracks';
 const recipeList=async()=> (await (await page.request.get(registry)).json()).recipes;
 const ws=page.frameLocator('#indexes-module'),a=ws.locator('#workspace-alchemy-panel');
 const act=k=>a.locator('[data-al-action="'+k+'"]');
 const pick=async name=>a.getByText(name,{exact:true}).first().click();
 page.setDefaultTimeout(16000);
 try{
   assert.equal((await recipeList()).length,0);
   await page.goto(url.href+'?resolve=alchemy.gateway',{waitUntil:'domcontentloaded'});
   await page.locator('#setup-close').click();
   await page.locator('#gateway-setup').waitFor({state:'hidden'});
   await act('presets').click();
   const presets=await a.evaluate(()=>window.GatewayAlchemy.templates());
   assert(presets.length>=21);
   await act('preset:0').waitFor();await pick('Sat ranges');
   assert.equal(await a.locator('#al-from').inputValue(),'0');
   assert.equal(await a.locator('#al-to').inputValue(),'1');
   const response=page.waitForResponse(r=>r.url().endsWith('/api/run'),{timeout:55000});
   await act('test').click();
   const r=await response;const result=await r.json();assert(r.ok(),result.error);
   assert.deepEqual(JSON.parse(result.rows[0].value).ranges,[[5000000000,10000000000]]);
   await a.locator('.bt-record').first().waitFor();
   await act('collapse').click();
   await act('add').click();
   await act('saved').waitFor();
   assert.equal((await recipeList()).length,1);
   await act('new').click();await act('library').click();
   await act('load:0').click();
   assert.equal(await a.locator('#al-title').inputValue(),'Sat ranges');
   await act('library').click();await act('shelf:Presets').click();
   await pick('Inscriptions');
   assert.equal(await a.locator('#al-from').inputValue(),'767430');
   for(const [i,t] of presets.entries()){
     if(t.title==='Sat ranges')continue;
     const saved=await page.request.post(registry,{headers:{Origin:url.origin},data:{id:'example-'+i,title:t.title,recipe:t.recipe}});
     const body=await saved.json();assert(saved.ok(),t.title+' '+body.error);
     assert.equal(body.entry.runnable,true,t.title);
   }
   assert.equal((await recipeList()).length,presets.length);
   const layout=await (await page.request.get(url.origin+'/api/v1/index/layout/hierarchy')).json();
   assert.equal(layout.nodes.length,1);
   // The inscription draft is deliberately unsaved in this disposable profile.
   page.once('dialog',dialog=>dialog.accept());
   // Use existing local fixtures, including a one-byte CBOR integer (01)
   // taken from the first byte of the Genesis block version.
   for(const [format,source,keys,n] of [
     ['json','decoded_header',['nonce'],2083236893],
     ['cbor','raw_block\nslice 0 1',[],1]
   ]){
     const token=Buffer.from(JSON.stringify([{name:'sample',path:keys,type:'uint'}])).toString('base64url');
     const recipe='blocks\ningredient '+source+'\nparse '+format+' '+token+'\ncollect parsed';
     const title='Check '+format;
     const save=await page.request.post(registry,{headers:{Origin:url.origin},data:{id:'test-'+format,title,recipe}});
     assert(save.ok(),await save.text());
     await act('new').click();await act('library').click();await pick(title);
     await a.locator('#al-title').evaluate((node,title)=>new Promise((resolve,reject)=>{
       const start=Date.now();
       function check(){if(node.value===title)return resolve();if(Date.now()-start>6000)return reject(Error('Recipe did not load: '+node.value));requestAnimationFrame(check)}
       check();
     }),title);
     await a.locator('#al-from').fill('0');await a.locator('#al-to').fill('0');
     const run=page.waitForResponse(r=>r.url().endsWith('/api/run'),{timeout:55000});
     await act('test').click();
     const response=await run,result=await response.json();assert(response.ok(),result.error);
     assert(result.rows?.length,JSON.stringify(result).slice(0,450));
     assert.deepEqual(JSON.parse(result.rows[0].value),{_alchemy_reader:format,sample:n});
     await a.locator('.bt-record .bt-grid').getByText(n.toLocaleString('en-US'),{exact:true}).waitFor();
     await act('collapse').click();
   }
   assert.deepEqual(errors,[]);
   console.log('All '+presets.length+' templates saved and runnable. Sat ranges tested on blocks 0–1, added and reopened. No other placement. JSON and CBOR loaded and tested in the compiled editor.');
 }catch(e){console.error(errors,await a.locator('.al-controls').innerText({timeout:900}).catch(()=>''),await a.locator('#al-alert').textContent({timeout:900}).catch(()=>''));throw e}
 finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
