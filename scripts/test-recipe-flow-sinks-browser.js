'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
// Reconstruct native output declarations through the actual editor. This test
// validates/saves definitions only; it never arms a track or starts indexing.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const reveal=require('./recipe-browser-disclosure'),replaceDraft=require('./recipe-browser-replacement');
const at=process.argv.indexOf('--profile');if(at<0)throw Error('--profile required');
const profile=path.resolve(process.argv[at+1]),runtime=JSON.parse(fs.readFileSync(path.join(profile,'runtime.json'),'utf8').replace(/^\uFEFF/,'')),origin=new URL(runtime.url).origin,out=path.join(profile,'..','sink-browser-evidence');fs.mkdirSync(out,{recursive:true});
const executablePath=['C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe','C:/Program Files/Google/Chrome/Application/chrome.exe'].find(fs.existsSync);
const cases=JSON.parse(fs.readFileSync(path.join(__dirname,'../recipes/flows/program-cases.json'),'utf8'));

async function main(){
  const browser=await pw.chromium.launch({headless:true,executablePath}),context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce',extraHTTPHeaders:{'X-Gateway-Token':runtime.token}}),page=await context.newPage(),errors=[],posts=[],results=[];
  page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(r.method()==='POST')posts.push(new URL(r.url()).pathname);});
  await context.route('**/*',route=>new URL(route.request().url()).origin===origin?route.continue():route.abort());
  const api=async(url,body)=>{const response=await context.request.fetch(origin+url,{method:body?'POST':'GET',...(body?{data:body}:{})});assert(response.ok(),await response.text());return response.json();};
  const wait=async(fn,message)=>{for(let i=0;i<200;i++){const value=await fn();if(value)return value;await new Promise(r=>setTimeout(r,100));}throw Error(message);};
  try{
    await page.goto(origin+'/indexes');await page.locator('#timeline-recipe-tab').waitFor();await page.locator('#timeline-recipe-tab').click();
    const editor=page.locator('#recipe-editor'),raw=editor.locator('[data-recipe=raw]'),flow=editor.locator('[data-recipe=flow]'),program=flow.locator('.flow-program');
  const nodePicker=()=>editor.locator('.flow-workbar:not([hidden])').getByLabel('Find flow node'),selectNode=async id=>{await reveal(nodePicker());await nodePicker().selectOption(id);};
    for(const [file,names] of [['utxo-state.json',['prevouts']],['sat-state.json',['identities','lost','incarnations']]]){
      const original=D.read(JSON.stringify(cases.find(c=>c.file==='recipes/builtins/'+file).definition));original.id='qa-sinks-'+file.replace('.json','')+'-'+Date.now().toString(36);
      const baseline=await api('/api/v1/index/recipes/validate',{recipe:JSON.parse(D.write(original))});
      await reveal(editor.locator('[data-recipe=import]'));await replaceDraft(page,()=>editor.locator('[data-recipe=import]').setInputFiles({name:file,mimeType:'application/json',buffer:Buffer.from(D.write(original))}));
      await wait(async()=>D.read(await raw.inputValue()).id===original.id,'native graph import');await program.waitFor({state:'visible'});await page.keyboard.press('Escape');
      const rebuilt=[];
      for(const name of names){
        const before=D.read(await raw.inputValue()),sink=before.flow.nodes.find(n=>n.kind==='sink'&&n.table===name);assert(sink,'native output declaration missing: '+name);
        const uses=before.flow.edges.filter(e=>e.from===sink.id&&e.from_port==='table'),source=before.flow.nodes.find(n=>n.kind==='source');assert(uses.length>0);
        await selectNode(sink.id);await reveal(editor.locator('.flow-details:not([hidden]) [aria-label="Add primitive"]'));await editor.getByRole('button',{name:'Remove selected',exact:true}).click();
        const savePosts=posts.filter(p=>p==='/api/v1/index/recipes').length;await editor.getByRole('button',{name:'Save draft',exact:true}).click();
        assert.match(await editor.locator('[data-recipe=status]').textContent(),/Complete the flow/);assert.equal(posts.filter(p=>p==='/api/v1/index/recipes').length,savePosts,'incomplete graph was saved');
        await editor.getByLabel('Add primitive',{exact:true}).selectOption('sink');await editor.getByRole('button',{name:'Add primitive',exact:true}).click();
        const newID=await nodePicker().inputValue();assert(newID&&newID!==sink.id);
        await program.getByLabel('Native output name',{exact:true}).fill(name);await program.getByLabel('Native output name',{exact:true}).press('Tab');
        await selectNode(source.id);await program.locator('[data-program-input="sink:'+name+'"]').selectOption(newID+'|declare');
        for(const edge of uses){await selectNode(edge.to);await program.locator('[data-program-input="table"]').selectOption(newID+'|table');}
        const after=D.read(await raw.inputValue());assert(after.flow.nodes.some(n=>n.id===newID&&n.kind==='sink'&&n.table===name));assert(!after.flow.nodes.some(n=>n.id===sink.id));
        assert.deepEqual(after.ordered,before.ordered,'reconstructing '+name+' changed executable instructions');assert.deepEqual(after.tables,before.tables,'native output became a retained table');
        rebuilt.push({name,connections:uses.length,node:newID});
      }
      await editor.getByRole('button',{name:'Validate draft',exact:true}).click();await wait(async()=>/Validated by/.test(await editor.locator('[data-recipe=status]').textContent()),'reconstructed validation');
      const verified=await api('/api/v1/index/recipes/validate',{recipe_json:await raw.inputValue()});assert.equal(verified.semantic_hash,baseline.semantic_hash,'native meaning changed after reconstruction');
      await editor.getByRole('button',{name:'Save draft',exact:true}).click();await wait(async()=>/Draft saved/.test(await editor.locator('[data-recipe=status]').textContent()),'reconstructed save');
      const saved=await api('/api/v1/index/recipes?id='+original.id);assert.equal(saved.semantic_hash,baseline.semantic_hash);
      results.push({file,id:original.id,semantic_hash:saved.semantic_hash,rebuilt});
    }
    assert.deepEqual(errors,[]);assert(!posts.some(p=>p.includes('/index/run')),'construction started or changed a run');
    fs.writeFileSync(path.join(out,'result.json'),JSON.stringify({results,pageErrors:errors,indexingStarted:false},null,2));console.log(JSON.stringify({passed:true,results,evidence:out}));
  }catch(error){await page.screenshot({path:path.join(out,'failure.png')}).catch(()=>{});throw error;}finally{await browser.close();}
}
main().catch(error=>{console.error(error);process.exitCode=1;});
