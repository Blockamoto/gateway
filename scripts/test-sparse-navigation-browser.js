'use strict';
// For a fresh network-enabled loopback review profile. Retains two small early blocks.
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
 const base=new URL(process.argv[2]);assert.equal(base.hostname,'127.0.0.1');
 const browser=await chromium.launch({channel:'msedge'});
 const page=await browser.newPage({baseURL:base.origin,viewport:{width:1440,height:900}});
 page.setDefaultTimeout(10000);
 const tab=name=>page.getByRole('tab',{name,exact:true}).click();
 const setting=page.getByRole('checkbox',{name:'Keep blocks I visit',exact:true});
 const errors=[];page.on('pageerror',e=>errors.push(e.message));
 const status=async()=>{const s=await (await page.request.get('/api/v1/index/status')).json();return s.timeline.tracks.filter(t=>['headers','blocks'].includes(t.id)).map(t=>[t.id,t.coverage]);};
 const checkCoverage=async heights=>{
   const data=await status();console.log(JSON.stringify(data));
   assert.equal(data.length,2);
   for(const [,ranges] of data)for(const h of heights)assert(ranges.some(r=>r.from<=h&&h<=r.to),'missing '+h);
   for(const [,ranges] of data)assert(!ranges.some(r=>r.from<=6&&6<=r.to),'gap filled');
 };
 try{
   await page.goto('/indexes#table');
   await page.getByRole('button',{name:'Block 12',exact:true}).waitFor();
   await tab('Settings');
   await setting.waitFor();
   if(!await setting.isChecked()){
     const saved=page.waitForResponse(r=>r.url().endsWith('/settings/visited-blocks'));
     await setting.check();const r=await saved;assert(r.ok(),await r.text());
   }
   await page.waitForFunction(()=>!document.querySelector('#workspace-sparse-indexing').disabled);
   assert(await setting.isChecked());
   await page.reload();await tab('Settings');await setting.waitFor();
   await page.waitForFunction(()=>document.querySelector('#workspace-sparse-indexing').checked);
   await tab('Table');
   await page.getByRole('tab',{name:'Details',exact:true}).waitFor();
   const heightMenu=page.getByRole('button',{name:'Filter Blocks by Height',exact:true});
   await heightMenu.click();
   const upper=page.getByLabel('Block height to',{exact:true});
   await upper.fill('20');
   const results=page.waitForResponse(r=>r.url().includes('/table/blocks?')&&new URL(r.url()).searchParams.get('to')==='20');
   await page.getByRole('button',{name:'Apply Blocks',exact:true}).click();await results;
   await page.getByRole('button',{name:'Block 12',exact:true}).click();
   await page.getByRole('button',{name:'Transaction 0',exact:true}).waitFor({timeout:40000});
   await checkCoverage([12]);
   const expand=page.getByRole('button',{name:'Expand index tracks',exact:true});
   if(await expand.isVisible())await expand.click();
   assert.equal(await page.locator('.timeline-track,.presentation-row').count(),0);
   const next=page.getByRole('button',{name:'Next block',exact:true});
   const nav=page.waitForResponse(r=>r.url().endsWith('/api/v1/navigate'),{timeout:40000});
   await next.click();
   const response=await nav;assert(response.ok(),(await response.text()).slice(0,220));
   const h=(await response.json()).resource.block.height;console.log('playhead',h);
   assert.notEqual(h,12);
   const tableTab=page.getByRole('tab',{name:'Table',exact:true});
   assert.equal(await tableTab.getAttribute('aria-selected'),'true');
   const countCell=page.locator('tr[data-position="'+h+'"]').filter({has:page.getByRole('button',{name:'Block '+h,exact:true})}).locator(':scope > td').nth(2);
   await countCell.getByText('1',{exact:true}).waitFor();
   await heightMenu.click();
   assert.equal(await upper.inputValue(),'20');
   await page.keyboard.press('Escape');
   assert.equal(await page.getByRole('button',{name:'Block 12',exact:true}).getAttribute('aria-expanded'),'true');
   console.log('Table refreshed playhead data in place with filters and expansion preserved');
   await checkCoverage([h,12]);
   assert.equal((await (await page.request.get('/api/v1/status')).json()).header_count,0);
   const run=await (await page.request.get('/api/v1/index/run')).json();
   assert.deepEqual(run.prepared.consumers||[],[]);
   await tab('Settings');
   const persist=async enabled=>{
     const writing=page.waitForResponse(r=>r.url().endsWith('/settings/visited-blocks'));
     await setting.setChecked(enabled);
     assert((await writing).ok());
     await page.waitForFunction(()=>!document.querySelector('#workspace-sparse-indexing').disabled);
   };
   await persist(false);
   await tab('Table');
   await page.getByRole('button',{name:'Block 6',exact:true}).click();
   await page.getByRole('table',{name:'Transactions',exact:true}).nth(1).getByRole('button',{name:'Transaction 0',exact:true}).waitFor({timeout:45000});
   await checkCoverage([h,12]);
   await tab('Settings');await persist(true);
   assert.deepEqual(errors,[]);
   console.log('PASS sparse setting, both navigation paths and distinct header sync');
 }catch(e){console.log('errors',errors,'status',JSON.stringify(await status()),(await page.locator('#workspace-sparse-note').textContent({timeout:1200}).catch(()=>'')));throw e;}
 finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
