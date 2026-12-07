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
    const page=await context.newPage(),origin='https://gateway.test',errors=[];
    page.setDefaultTimeout(10000);
    page.on('pageerror',error=>errors.push(error.message));
    const settings={core_disabled:true,core_mount_disabled:true,network_disabled:true,onboarded:false};
    const progress={schema:2,stage:0,flow_stage:0,completed:false,browser:'edge',profile:'Default'};
    const system={supported:false,run_on_startup:false},companion={native_active:false,browsers:[],namespaces:[]};
    const recipe={id:'base-recipe',title:'Base recipe',recipe:'blocks\ningredient decoded_header\ncollect decoded_header',
      revision:'a'.repeat(64),semantic_hash:'b'.repeat(64),runnable:true,kind:'facts',coverage:[]};
    const nodes=[],consumers=[],recipes=[];
    let failPlacement=true;
    const run={prepared:{in:0,consumers}};
    await context.route('**/*',route=>{
      const request=route.request(),url=new URL(request.url()),p=url.pathname;
      const json=value=>route.fulfill({json:value});
      const unexpected=()=>{errors.push(request.method()+' '+url.href);return route.abort();};
      if(url.origin!==origin)return unexpected();
      const post=request.method()==='POST';
      if(post&&!['/api/v1/settings','/api/v1/setup','/api/v1/index/recipe-tracks','/api/v1/index/layout/hierarchy'].includes(p))return unexpected();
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
            recipes.push(recipe);
            nodes.push({id:recipe.id,index:recipe.id,kind:'track',name:recipe.title});
            consumers.push({index:recipe.id,recipe:true,armed:true});
            Object.assign(progress,{base_recipe_id:recipe.id,base_recipe_revision:recipe.revision});
          }
        }else if(body?.action==='complete'){
          progress.completed=settings.onboarded=true;
        }else if(post)return unexpected();
        return json({mode:'installed',show_automatically:!progress.completed,settings,progress,system,browser:companion,
          data_directory:'C:\\fixture',core:{connected:false},core_store:{},retention:{enabled:false,locked:false}});
      }
      if(p==='/api/v1/settings'){
        if(body)Object.assign(settings,body);
        return json({settings,core:{connected:false},core_store:{}});
      }
      if(p==='/api/v1/settings/visited-blocks')return json({enabled:false});
      if(p==='/api/v1/network')return json({enabled:false,headers:{header_height:0,header_target_height:0}});
      if(p==='/api/v1/system/status')return json(system);
      if(p==='/api/v1/browser/status')return json(companion);
      if(p==='/api/v1/appearance')return json({theme:'light',default:'light'});
      if(p==='/api/v1/updates/status')return json({state:'not_configured',configured:false,channels:[]});
      if(p==='/api/v1/index/status'||p==='/api/v1/index/progress')return json({
        definitions:[],instances:[],live:[],jobs:[],providers:[],timeline:{tip_height:0,tracks:[]},run});
      if(p==='/api/v1/index/run')return json(run);
      if(p==='/api/v1/index/recipe-tracks'){
        if(!body)return json({recipes});
        const prior=recipes.find(r=>r.id===body.id);
        assert.equal(body.previous_revision,prior?.revision);
        const entry={...recipe,...body,revision:(prior?'c':'b').repeat(64)};
        if(prior)Object.assign(prior,entry);else recipes.push(entry);
        return json({entry});
      }
      if(p==='/api/v1/index/layout/hierarchy'&&post){
        if(failPlacement)return route.fulfill({status:409,json:{error:'Layout changed.'}});
        assert.equal(body.expected_revision,nodes.length);
        nodes.splice(0,nodes.length,...body.nodes);
      }
      if(p==='/api/v1/index/layout/hierarchy')return json({revision:nodes.length,nodes});
      if(p==='/api/v1/index/layout')return json({schema:3,order:{}});
      return unexpected();
    });
    await page.goto(origin);
    await page.locator('#gateway-setup[open]').waitFor();
    assert.equal(await page.locator('#indexes-module').count(),0);
    for(const stage of [2,5]){
      await page.locator('.rail-pick[data-stage="'+stage+'"]').click();
      await page.locator('#gateway-setup[aria-busy="false"] .centred[data-slot="'+stage+'"]').waitFor({state:'attached'});
    }
    await page.getByRole('button',{name:'Enter Gateway',exact:true}).click();
    await page.locator('#gateway-setup').waitFor({state:'hidden'});
    assert.equal(progress.completed,true);
    assert.equal(progress.first_recipe.headers,true);
    assert.equal(progress.first_recipe.blocks,false);
    async function checkTimeline(first=false){
      const frame=page.frameLocator('#indexes-module'),toggle=frame.locator('#timeline-collapse');
      if(first)assert.equal(await toggle.getAttribute('aria-expanded'),'true','Enter reveals the track');
      if(await toggle.getAttribute('aria-expanded')==='false')await toggle.click();
      const row=frame.locator('.presentation-row[data-index="base-recipe"]');
      await row.locator('.presentation-select').getByText('Base recipe',{exact:true}).waitFor();
      assert.equal(await frame.locator('.presentation-row[data-index],.timeline-track').count(),1);
      assert.equal(await page.locator('#gateway-setup').isVisible(),false);
      assert.equal(recipes.length,1);
      assert.deepEqual(errors,[]);
    }
    await checkTimeline(true);
    await page.reload();
    await checkTimeline();
    const frame=page.frameLocator('#indexes-module'),title=frame.locator('#al-title'),feedback=frame.locator('#al-alert');
    await frame.locator('#timeline-collapse').click();
    await frame.locator('body').evaluate(el=>el.ownerDocument.dispatchEvent(new el.ownerDocument.defaultView.CustomEvent('gateway:table-recipe',
      {detail:{title:'Header facts',height:0,recipe:'blocks\ningredient nonce\ncollect nonce'}})));
    await title.fill('Header facts');
    await title.press('Enter');
    await feedback.filter({hasText:'Layout changed'}).waitFor();
    assert.equal(recipes.length,2);
    assert.equal(nodes.length,1);
    failPlacement=false;
    const add=frame.locator('[data-al-action="add"]');
    await add.click();
    await feedback.filter({hasText:'Added to the timeline'}).waitFor();
    await frame.locator('.presentation-row[data-index] .presentation-select').getByText('Header facts',{exact:true}).waitFor();
    await title.fill('Revised header facts');
    await title.press('Enter');
    await feedback.filter({hasText:'Recipe saved'}).waitFor();
    await add.click();
    await feedback.filter({hasText:'Already on the timeline'}).waitFor();
    assert.equal(recipes.length,2);
    assert.equal(nodes.length,2);
    assert.equal(nodes[1].index,recipes[1].id);
    assert.equal(consumers.length,1);
    assert.deepEqual(errors,[]);
    console.log('Fresh setup, Base track, reload, Enter, failed placement, retry and duplicate checks passed.');
  }finally{await browser.close();}
}
run().catch(error=>{console.error(error);process.exitCode=1;});
