'use strict';
// Run with node scripts/test-setup-timeline.js. No Gateway process or profile is used.
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const shell=path.resolve(__dirname,'../ui/shell');
let chromium;
try {({chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright'));}
catch {({chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright')));}
const executablePath=[process.env.GATEWAY_TEST_BROWSER,chromium.executablePath(),
  ...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].filter(k=>process.env[k]).flatMap(k=>[
    path.join(process.env[k],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[k],'Google/Chrome/Application/chrome.exe')])
].find(file=>file&&fs.existsSync(file));
assert(executablePath,'Set GATEWAY_TEST_BROWSER to an installed Chromium executable');

async function run(){
  const browser=await chromium.launch({executablePath,args:['--disable-background-networking']});
  try{
    const context=await browser.newContext({serviceWorkers:'block',reducedMotion:'reduce',viewport:{width:1440,height:1000}});
    const live=process.argv.includes('--live-table');
    const stored=live||process.argv.includes('--stored-bodies');
    let revision=1,tx,changed=false;
    const reads=[];
    const geometry=process.argv.includes('--geometry');
    const blocks=process.argv.includes('--blocks');
    const saved={id:'a'.repeat(64),revision:'b'.repeat(64),from:0,to:3,through:3,next:4,fields:['header','block'],
      from_hash:'c'.repeat(64),to_hash:'d'.repeat(64),segments:1,bytes:1200,checked_segments:0,verified_through:-1,state:'resume'};
    const daemon={scope:'gateway_retained_raw',state:'complete',complete:true,ranges:[{from:0,to:0}],total_blocks:1};
    const rawTrack={armed:false,epoch:'test-epoch',locked:false};
    const page=await context.newPage(),origin='http://home.gateway',errors=[];
    page.setDefaultTimeout(10000);
    page.on('pageerror',error=>errors.push(error.message));
    const settings={core_disabled:true,core_mount_disabled:true,network_disabled:true,onboarded:false};
    const progress={schema:2,stage:0,flow_stage:0,completed:false,browser:'edge',profile:'Default'};
    const system={supported:false,run_on_startup:false},companion={native_active:false,browsers:[],namespaces:[]};
    const run={prepared:{in:0,consumers:[]}};
    await context.route('**/*',route=>{
      const request=route.request(),url=new URL(request.url()),p=url.pathname;
      const json=value=>route.fulfill({json:value});
      const unexpected=()=>{errors.push(request.method()+' '+url.href);return route.abort();};
      if(url.origin!==origin)return unexpected();
      const post=request.method()==='POST';
      if(live&&post&&p==='/api/v1/navigate')return json({ok:true});
      if(post&&p==='/api/v1/table/retention'){
        assert.deepEqual(request.postDataJSON().tracks,['source.block']);
        return json({ranges:[],blockers:[]});
      }
      if(post&&!(stored&&p==='/api/v1/table/segments')&&!['/api/v1/table/raw-track','/api/v1/settings','/api/v1/setup'].includes(p))return unexpected();
      const body=post?request.postDataJSON():null;
      if(p==='/'||p==='/indexes'){
        const boot={version:'0.8.0-test',address:'.gateway',setup_first:!progress.completed};
        const html=fs.readFileSync(path.join(shell,p==='/'?'index.html':'indexes.html'),'utf8')
          .replace('__GATEWAY_BOOTSTRAP__',JSON.stringify(boot)).replaceAll('__INDEX_NONCE__','fixture').replace('__INDEX_BOOTSTRAP__','{}');
        return route.fulfill({contentType:'text/html',body:html});
      }
      if(p.startsWith('/shell/')){
        const file=path.resolve(shell,p.slice(7));
        if(!file.startsWith(shell+path.sep)||!fs.existsSync(file))return unexpected();
        return route.fulfill({path:file});
      }
      if(p==='/api/v1/setup'){
        if(body?.action==='save'){
          const {action,...changes}=body;
          Object.assign(progress,changes);
          // Simulate the profile transaction only when setup actually saves its recipe.
          if(changes.first_recipe){
            rawTrack.armed=changes.first_recipe.blocks;
            progress.base_recipe_id=rawTrack.armed?'blocks':'headers';
          }
        }else if(body?.action==='complete'){
          progress.completed=settings.onboarded=true;
        }else if(post)return unexpected();
        return json({mode:'installed',show_automatically:!progress.completed,settings,progress,system,browser:companion,
          data_directory:'C:\\fixture',core:{connected:false},core_store:{},retention:{enabled:rawTrack.armed,locked:false}});
      }
      if(p==='/api/v1/settings'){
        if(body)Object.assign(settings,body);
        return json({settings,core:{connected:false},core_store:{}});
      }
      if(post&&p==='/api/v1/table/raw-track'){
        assert.deepEqual(body,{armed:!blocks,epoch:rawTrack.epoch});
        rawTrack.armed=body.armed;
        rawTrack.locked=true;
        return json(rawTrack);
      }
      if(live&&p==='/api/v1/table/blocks'){
        reads.push(url.search);
        const rows=Array.from({length:4},(_,height)=>({height,block_hash:changed&&!height?'0'.repeat(64):String(height+1).repeat(64),
          transaction_count:tx,header_length:80}));
        return json({total:rows.length,rows,tip_height:3});
      }
      if(stored&&p==='/api/v1/table/segments'){
        if(!post)return json({runs:[saved]});
        // Reopening saved coverage may check chunks, never advance the run.
        assert.deepEqual(body,{action:'verify',id:saved.id,previous:saved.revision,max_chunks:32});
        Object.assign(saved,{state:'ready',verified_through:3,checked_segments:1});
        return json(saved);
      }
      if(p==='/api/v1/table/locators')return json({stride:3,
        tracks:['transactions','inputs','outputs','spenders'].map(name=>({
          id:'locators.'+name,state:'empty',coverage:[],permanent:[],rows:0,bytes:0,offset_bytes:0,search_bytes:0
        }))});
      if(p==='/api/v1/table/utxo')return json({id:'state.utxo',state:'empty',height:-1,rows:0,coverage:[],
        derived:true,undo_limit:288,undo_max:4096,depth:0,earliest:-1});
      if(p.startsWith('/api/v1/table/'))return json({state:'empty',jobs:[],runs:[],sources:[],items:[],rows:[]});
      if(p==='/api/v1/settings/visited-blocks')return json({enabled:false});
      if(p==='/api/v1/network')return json({enabled:false,headers:{header_height:0,header_target_height:0}});
      if(p==='/api/v1/system/status')return json(system);
      if(p==='/api/v1/browser/status')return json(companion);
      if(p==='/api/v1/appearance')return json({theme:'light',default:'light'});
      if(p==='/api/v1/updates/status')return json({state:'not_configured',configured:false,channels:[]});
      if(p==='/api/v1/index/status'||p==='/api/v1/index/progress')return json({
        table_revision:String(revision),raw_track:rawTrack,definitions:[],instances:[],live:[],jobs:[],providers:[],timeline:stored?
          {tip_height:3,tip_hash:saved.to_hash,tracks:[{id:'blocks',retained_coverage:daemon}]}:{tip_height:0,tracks:[]},run});
      if(p==='/api/v1/index/run')return json(run);
      if(p==='/api/v1/index/recipe-tracks')return json({recipes:[]});
      if(p==='/api/v1/index/layout/hierarchy')return json({revision:0,nodes:[]});
      if(p==='/api/v1/index/layout')return json({schema:3,order:{}});
      return unexpected();
    });
    await page.goto(origin);
    await page.locator('#gateway-setup[open]').waitFor();
    assert.equal(await page.locator('#indexes-module').count(),0);
    for(const stage of [2,5]){
      await page.locator('.rail-pick[data-stage="'+stage+'"]').click();
      await page.locator('#gateway-setup[aria-busy="false"] .centred[data-slot="'+stage+'"]').waitFor({state:'attached'});
      if(stage===2&&blocks)await page.locator('#setup-blocks').click();
    }
    await page.getByRole('button',{name:'Enter Gateway',exact:true}).click();
    await page.locator('#gateway-setup').waitFor({state:'hidden'});
    assert.equal(progress.completed,true);
    assert.equal(progress.first_recipe.headers,true);
    assert.equal(progress.first_recipe.blocks,blocks);
    assert.equal(progress.base_recipe_id,blocks?'blocks':'headers');
    if(!geometry){
      const frame=page.frameLocator('#indexes-module'),row=frame.locator('[data-track-id="source.block"]');
      const arm=row.locator('.tf-arm');
      const blocksRow=frame.locator('[data-track-group="blocks"]');
      const verify=async (top,armed)=>{
        await frame.locator('[data-track-id="source.block"][data-armed="'+armed+'"]').waitFor({state:'attached'});
        assert.equal(await row.count(),1);
        assert.equal(await arm.getAttribute('aria-pressed'),String(armed));
        assert.equal(await row.locator('.tf-track-name').textContent(),'Raw Blocks');
        assert.equal(await blocksRow.locator('.tf-arm').count(),1);
        assert.equal(await blocksRow.locator('.tf-live').count(),1);
        assert.equal(await blocksRow.locator('.tf-range,.tf-branch-actions').count(),0);
        assert.equal(await blocksRow.getAttribute('data-track-id'),null);
        const position=await row.evaluate(el=>{
          const parent=el.closest('[data-track-children]');
          return [parent.dataset.trackChildren,el.previousElementSibling?.dataset.trackId==='source.header',
            parent.lastElementChild===el];
        });
        assert.deepEqual(position,['blocks',top,!top]);
        assert.equal(await frame.locator('.presentation-row[data-index="blocks"]').count(),0);
        assert.equal(await frame.locator('.presentation-row[data-index="base-recipe"],[data-track-id="state.utxo"]').count(),0);
        assert.equal(await frame.locator('[data-track-id="source.header"]').count(),1);
        const section=frame.locator('[data-track-children="transactions"]');
        assert.deepEqual(await section.locator('.tf-track-name').allTextContents(),['Spends','Value','Locking Script']);
        assert.equal(await section.locator('[data-managed-track="transactions.undo"]').count(),1);
      };
      if(live){
        const panel=frame.locator('#indexed-fields-panel');
        await frame.locator('body').evaluate(el=>{el.ownerDocument.defaultView.location.hash='#table';});
        const first=panel.locator('tr[data-position="0"]').first();
        const count=first.locator('[data-col-key="transaction_count"]');
        const waitTX=text=>count.filter({hasText:text}).waitFor({state:'attached'});
        const announce=()=>page.evaluate(()=>{
          const channel=new BroadcastChannel('gateway.table.saved-fields.v1');
          channel.postMessage('rows');channel.close();
        });
        await waitTX('—');
        const toggle=first.locator('.index-browser-disclosure');
        await toggle.click();
        tx=7;revision++;
        await announce();await waitTX('7');
        assert.equal(await toggle.getAttribute('aria-expanded'),'true');
        assert.equal(await first.getAttribute('aria-current'),'true');
        tx=undefined;daemon.revision='next';
        await announce();await waitTX('—');
        assert.equal(await toggle.getAttribute('aria-expanded'),'true');
        await panel.locator('th[data-field="transaction_count"] .sheet-sort').first().click();
        await panel.locator('.sheet-pager strong').first().filter({hasText:'Rows'}).waitFor({state:'attached'});
        const before=reads.length;
        tx=12;revision++;
        await announce();await waitTX('12');
        assert(reads.length>before&&reads.slice(before).every(q=>new URLSearchParams(q).get('heights')==='0,1,2,3'),JSON.stringify(reads));
        changed=true;revision++;
        await announce();
        await panel.locator('.sheet-page-status').first().filter({hasText:'Chain changed'}).waitFor({state:'attached'});
        assert.equal(await first.count(),0);
        assert.deepEqual(errors,[]);
        console.log('Live Table revision and native revision, expanded selection, TX counts, removal, bounded sort and stale hash passed.');
        return;
      }
      if(stored){
        const footer=frame.locator('#timeline-viewport-label');
        await footer.filter({hasText:/Stored bodies 4\b/}).waitFor({state:'attached'});
        Object.assign(saved,{state:'stale',verified_through:-1,checked_segments:0});
        await page.reload();
        await footer.filter({hasText:/Stored bodies 1\b/}).waitFor({state:'attached'});
        await verify(true,blocks);
        assert.match(await footer.textContent(),/Stored bodies 1\b/);
        assert.deepEqual(errors,[]);
        console.log('Stored bodies counted cold Table 0-3 and retained 0 once, excluding stale Table data after reload.');
        return;
      }
      await verify(true,blocks);
      const fieldArm=frame.locator('[data-track-id="locators.outputs"] .tf-arm');
      const move=async dest=>{
        const toggle=frame.locator('#timeline-collapse');
        if(await toggle.getAttribute('aria-expanded')!=='true')await toggle.click();
        const branch=blocksRow.locator('.tf-branch-toggle').first();
        if(await branch.getAttribute('aria-expanded')!=='true')await branch.click();
        await row.locator('.tf-track-drag').click();
        const dialog=frame.locator('.tf-track-move[open]');
        await dialog.locator('select').selectOption(dest);
        await dialog.getByRole('button',{name:'Move',exact:true}).click();
      };
      await move('sources-after');
      await verify(false,blocks);
      await arm.click();
      await verify(false,!blocks);
      assert.equal(await fieldArm.getAttribute('aria-pressed'),'false');
      await page.reload();
      await verify(false,!blocks);
      assert(await arm.isDisabled());
      await move('sources');
      await verify(true,!blocks);
      assert.deepEqual(errors,[]);
      console.log('Single native Raw Blocks track, initial arm, move, switch, reload, lock and move back passed:',progress.base_recipe_id);
      return;
    }
    if(geometry){
      const frame=page.frameLocator('#indexes-module'),divider=frame.locator('#timeline-divider');
      const measure=()=>frame.locator('#timeline-editor').evaluate(e=>({
        height:e.getBoundingClientRect().height,viewport:e.ownerDocument.defaultView.innerHeight,
        expanded:e.ownerDocument.querySelector('#timeline-collapse').getAttribute('aria-expanded'),
        track:e.querySelector('.timeline-track-area').getBoundingClientRect().height
      }));
      for(const [width,height] of [[1280,720],[390,844],[1024,600]]){
        await page.setViewportSize({width,height});
        await divider.waitFor();
        await frame.locator('body').evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
        const m=await measure();
        assert.equal(m.expanded,'true');
        assert(m.height<=m.viewport/3+1,JSON.stringify(m));
        assert(m.track>0,JSON.stringify(m));
        console.log(width,height,m);
      }
      const box=await divider.boundingBox();
      await page.mouse.move(box.x+box.width*.25,box.y+box.height*.5);
      await page.mouse.down();
      await page.mouse.move(box.x+box.width*.25,box.y-220,{steps:6});
      await page.mouse.up();
      const m=await measure();
      assert(m.height>m.viewport/2,JSON.stringify(m));
      assert.deepEqual(errors,[]);
      console.log('Expanded timeline initially fits one third and can be dragged past halfway.',m);
      return;
    }
  }finally{await browser.close();}
}
run().catch(error=>{console.error(error);process.exitCode=1;});
