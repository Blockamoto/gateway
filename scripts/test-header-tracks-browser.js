'use strict';
// node scripts/test-header-tracks-browser.js path/to/GatewayClient.exe [screenshots-folder]
// Runs only the supplied binary's temporary portable copy, offline. No
// response fixtures or injected assets. The linked public sample is in Git.
const assert=require('node:assert/strict');
const {chromium}=require('playwright');
const {spawn}=require('node:child_process');
const {once}=require('node:events');
const {createHash}=require('node:crypto');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const wait=ms=>new Promise(done=>setTimeout(done,ms));
const sha=b=>createHash('sha256').update(b).digest();
const source=path.resolve(process.argv[2]),shots=process.argv[3];
const raw=fs.readFileSync(path.join(__dirname,'../testdata/table-0-170.bin'));
assert.equal(sha(raw).toString('hex'),'5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
const bodies=[],hashes=[];
for(let p=0;p<raw.length;){
  const size=raw.readUInt32LE(p+4),body=raw.subarray(p+8,p+8+size);
  assert.equal(body.length,size);
  assert.equal(body.subarray(4,36).toString('hex'),hashes.length?Buffer.from(hashes.at(-1),'hex').reverse().toString('hex'):'0'.repeat(64));
  hashes.push(sha(sha(body.subarray(0,80))).reverse().toString('hex'));
  bodies.push(body);p+=8+size;
}
assert.equal(bodies.length,171);
const root=fs.mkdtempSync(path.join(os.tmpdir(),'gw-headers-'));
const profile=path.join(root,'Gateway Data'),client=path.join(root,'GatewayClient.exe');
const runtime=path.join(profile,'runtime.json'),headerFile=path.join(profile,'headers','headers.bin');
let origin;
async function run(browser,through,withBody=false){
  const headers=Buffer.concat(bodies.slice(0,through+1).map(b=>b.subarray(0,80)));
  fs.writeFileSync(headerFile,headers);
  if(withBody)fs.writeFileSync(path.join(profile,'indexes','sources',hashes[170]+'.block'),bodies[170],{flag:'wx'});
  assert(!fs.existsSync(runtime));
  const proc=spawn(client,['-no-open','-no-tray','-gateway-listen','127.0.0.1:0'],
    {cwd:root,windowsHide:true,stdio:'ignore'});
  const exit=once(proc,'exit');
  let quit;
  try{
    for(let i=0;i<400&&!fs.existsSync(runtime);i++){assert.equal(proc.exitCode,null);await wait(75);}
    const rt=JSON.parse(fs.readFileSync(runtime));
    assert.equal(rt.pid,proc.pid);assert.match(rt.url,/^http:\/\/127\.0\.0\.1:\d+$/);
    origin??=rt.url;assert.equal(rt.url,origin);
    async function api(key,post){
      const res=await fetch(origin+'/api/v1/'+key,{redirect:'error',...(post?{method:'POST',
        headers:{Origin:origin,'X-Gateway-Token':rt.token,'Content-Type':'application/json'},body:JSON.stringify(post)}:{})});
      assert(res.ok,key+' '+res.status);return res.json();
    }
    assert.equal((await api('runtime/ping')).pid,proc.pid);
    quit=async()=>{
      assert.equal((await api('runtime/ping')).pid,proc.pid);
      await api('runtime/quit',{});
      const timer=setTimeout(()=>proc.kill(),20000);
      try{assert.equal((await exit)[0],0);}finally{clearTimeout(timer);}
    };
    const net=await api('network');
    assert.equal(path.resolve(net.data_directory),profile);
    assert(!net.enabled&&!net.core_enabled);
    const fields=(await api('index/progress')).header_fields;
    assert.equal(fields.through,through);assert.equal(fields.block_hash,hashes[through]);
    const page=await browser.newPage(),errors=[],writes=[];
    page.on('pageerror',e=>errors.push(e.message));
    page.setDefaultTimeout(15000);
    await page.route('**/*',route=>{
      const req=route.request(),url=new URL(req.url());
      if(url.origin!==origin)return route.abort();
      if(!['GET','HEAD'].includes(req.method())&&!['/api/v1/navigate','/api/v1/flow'].includes(url.pathname)){
        writes.push(url.pathname);return route.abort();
      }
      return route.continue();
    });
    const ws=page.frameLocator('#indexes-module'),f=sel=>ws.locator(sel);
    const track=id=>f('.tf-tracks [data-track-id="'+id+'"]');
    const toggle=track('source.header').locator('.tf-branch-toggle');
    const ruler=f('#timeline-ruler'),divider=f('#timeline-divider');
    const timeline=f('#timeline-editor');
    const fit=async()=>{
      const box=await divider.boundingBox();
      await divider.dblclick({position:{x:box.width/4,y:box.height/2}});
      // The initial third can be smaller than the expanded branch.
      for(let i=0;i<5&&await timeline.evaluate(n=>n.clientHeight<345);i++)
        await divider.press('Shift+ArrowUp');
      await timeline.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    };
    const shot=async name=>{
      if(!shots)return;
      await page.mouse.move(4,4);
      await timeline.screenshot({path:path.join(shots,name+'.png')});
    };
    async function check(){
      const span=JSON.stringify([{from:0,to:through}]);
      for(const id of ['source.header','blocks.height','blocks.block_hash']){
        await track(id).locator('canvas[data-coverage=\''+span+'\']').waitFor();
        assert.equal(await track(id).locator('.tf-arm,.tf-live,.tf-range').count(),0);
      }
      for(const id of ['source.block','blocks.transaction_count'])
        assert.equal(await track(id).locator('canvas').getAttribute('data-coverage'),'[]');
      const rows=f('[data-sheet-kind="blocks"] .sheet-grid').first().locator(':scope > tbody > tr[data-position]');
      await rows.first().waitFor();
      const cells=await rows.evaluateAll(rs=>rs.map(r=>[Number(r.dataset.position),
        r.querySelector('td[data-col-key="height"]').innerText,r.querySelector('td[data-col-key="block_hash"]').innerText]));
      assert.equal(cells.length,Math.min(30,through+1));
      for(const [n,height,hash] of cells){assert.equal(height.trim(),String(n));assert.equal(hash.trim(),hashes[n]);}
      await track('blocks.block_hash').locator('.tf-track-manage[data-index-state="'+(withBody?'ready':'empty')+'"]').waitFor();
    }
    // Inspect actual raster boundaries. Empty and filled lanes must agree
    // even after scrolling, resizing, and entering a multi-transaction block.
    async function grid(axis,expect){
      for(const id of ['source.header','blocks.height','blocks.block_hash','source.block','blocks.transaction_count']){
        const canvas=track(id).locator('canvas[data-axis="'+axis+'"]');
        await canvas.waitFor();
        const data=await canvas.evaluate(c=>{
          const {width:w,height:h}=c,span=Number(c.dataset.to)-Number(c.dataset.from)+1;
          const row=c.getContext('2d').getImageData(0,Math.floor(h/2),w,1).data;
          const at=x=>row.slice(x*4,x*4+4).join(',');
          const lines=[];
          for(let i=1;i<span;i++){
            const x=Math.round(i*w/span);
            if(at(x-3)!==at(x)||at(x-3)!==at(x-1))lines.push(i);
          }
          return {lines,span,coverage:c.dataset.coverage,containing:c.dataset.containingHeight};
        });
        assert.equal(data.lines.length,expect?data.span-1:0,JSON.stringify({id,axis,data}));
        if(axis==='transactions'){
          assert.equal(data.span,2);assert.equal(data.containing,'170');assert.equal(data.coverage,'[]');
        }
      }
    }
    try{
      await page.goto(origin+'/?resolve=table.gateway');
      await toggle.waitFor();
      await divider.press('End');
      assert.equal(await toggle.getAttribute('aria-expanded'),through===3?'false':'true');
      if(through===3)await toggle.click();
      await check();
      if(through===3){
        await page.reload();await toggle.waitFor();await divider.press('End');
        assert.equal(await toggle.getAttribute('aria-expanded'),'true');await check();
      }else if(!withBody){
        await grid('blocks',false);
        await ruler.press('Equal');await ruler.press('Equal');
        await grid('blocks',true);
        await fit();await shot('blocks');await divider.press('End');
        await page.setViewportSize({width:390,height:844});
        await fit();await grid('blocks',true);await shot('phone');
        await page.setViewportSize({width:320,height:680});
        await fit();await grid('blocks',false);
        await ruler.press('Equal');await grid('blocks',true);
        for(const id of ['blocks.height','blocks.block_hash']){
          const label=track(id).locator('.tf-track-name');
          assert(await label.evaluate(n=>n.scrollWidth<=n.clientWidth+1),id+' label must fit');
        }
        const copy=track('blocks.block_hash').locator('.tf-track-manage');
        assert(await copy.evaluate(n=>n.scrollWidth<=n.clientWidth+1),'Optional save button must fit');
        await shot('phone-narrow');
      }else{
        await ruler.press('End');await ruler.press('Enter');await ruler.press('Enter');
        await grid('transactions',true);await fit();await shot('transactions');
      }
      assert.deepEqual(writes,[]);assert.deepEqual(errors,[]);
    }catch(error){
      await shot('failure').catch(()=>{});
      console.error({through,withBody,errors,writes,view:await ruler.getAttribute('aria-valuetext').catch(()=>null)});
      throw error;
    }finally{await page.close();}
    const index=await api('table/block-hashes');
    assert.equal(index.state,withBody?'ready':'empty');
    if(withBody)assert.deepEqual(index.rows.map(r=>r.value),hashes.slice(0,2));
    for(const key of ['table/segments','table/calculations'])assert.equal((await api(key)).runs.length,0);
    assert.equal((await api('network')).block_download?.requests||0,0);
    assert(fs.readFileSync(headerFile).equals(headers));
    console.log('PASS checked 0–'+through,withBody?'block 170 · two transactions · separate 0–1 saved hash range':'headers alone','no automatic index or download');
    if(!withBody&&through===170){
      const saved=await api('table/block-hashes',{source:index.source,fingerprint:index.fingerprint,from:0,to:1,
        previous:'',rows:hashes.slice(0,2).map((value,height)=>({height,value}))});
      assert.equal(saved.state,'ready');
    }
  }finally{
    if(proc.exitCode===null){
      try{if(quit)await quit();}finally{if(proc.exitCode===null){proc.kill();await exit;}}
    }
  }
}
(async()=>{
  fs.copyFileSync(source,client);fs.writeFileSync(path.join(root,'portable.marker'),'');
  console.log('Client',sha(fs.readFileSync(client)).toString('hex'));
  fs.mkdirSync(path.dirname(headerFile),{recursive:true});
  fs.mkdirSync(path.join(profile,'indexes','sources'),{recursive:true});
  fs.writeFileSync(path.join(profile,'settings.json'),JSON.stringify({network_disabled:true,headers_paused:true,
    core_disabled:true,core_mount_disabled:true,serve_data:false,lan_discovery:false,share_cache:false,
    cache_blocks:false,onboarded:true}));
  fs.writeFileSync(path.join(profile,'setup.json'),JSON.stringify({schema:2,completed:true,stage:6}));
  const chrome=await chromium.launch({executablePath:process.env.GATEWAY_TEST_BROWSER||undefined,
    args:['--disable-background-networking']});
  try{
    const browser=await chrome.newContext({viewport:{width:1360,height:930},reducedMotion:'reduce',serviceWorkers:'block'});
    await run(browser,3);await run(browser,170);await run(browser,170,true);
  }finally{await chrome.close();}
})().catch(e=>{console.error(e);process.exitCode=1;})
  .finally(()=>{
    const dir=fs.realpathSync(root);
    assert.equal(path.dirname(dir),fs.realpathSync(os.tmpdir()));
    assert(/^gw-headers-[\w-]+$/.test(path.basename(dir)));
    fs.rmSync(dir,{recursive:true,maxRetries:3});
  });
