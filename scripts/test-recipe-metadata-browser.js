'use strict';
// Direct namespaced metadata import cancellation and context fencing on a dedicated preview.
// The delayed-import check pauses one real response; it does not fake its data.
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os'),crypto=require('node:crypto');
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const reveal=require('./recipe-browser-disclosure'),replaceDraft=require('./recipe-browser-replacement');
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const at=process.argv.indexOf('--profile');if(at<0)throw Error('--profile is required (dedicated offline preview only)');
const profile=path.resolve(process.argv[at+1]),runtime=JSON.parse(fs.readFileSync(path.join(profile,'runtime.json'),'utf8').replace(/^\uFEFF/,''));
const origin=new URL(runtime.url).origin,out=path.join(profile,'..','metadata-browser-evidence');fs.mkdirSync(out,{recursive:true});
const executablePath=[process.env.GATEWAY_TEST_BROWSER,'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe','C:/Program Files/Google/Chrome/Application/chrome.exe'].find(p=>p&&fs.existsSync(p));
const digest=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
const text=value=>{const raw=Buffer.from(value),head=Buffer.alloc(5);head[0]=0x7a;head.writeUInt32BE(raw.length,1);return Buffer.concat([head,raw]);};
const pair=(key,value)=>Buffer.concat([text(key),value]);
const id='qa-metadata-'+Date.now().toString(36);
const source=`{"gateway":{"recipe":{"version":1,"id":"${id}","name":"Metadata exact 雪","source":"bitcoin.reveal","origin":0,"history":"sparse","dependencies":[],"tables":[{"name":"items","key":"ref"}],"steps":[{"op":"write","table":"items","row":{"ref":{"field":["ref"]},"value":{"literal":{"z":-0,"a":[1.00,1e0,9007199254740993,18446744073709551616]}}}}]}}}`;
async function main(){
 const browser=await pw.chromium.launch({headless:true,executablePath}),context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce',acceptDownloads:true,extraHTTPHeaders:{'X-Gateway-Token':runtime.token}});
 const page=await context.newPage(),errors=[],posts=[],checks=[];
 page.on('pageerror',error=>errors.push(error.message));page.on('request',req=>{if(req.method()==='POST')posts.push({path:new URL(req.url()).pathname,body:req.postDataJSON()});});
 await context.route('**/*',route=>new URL(route.request().url()).origin===origin?route.continue():route.abort());
 const api=async(url,body)=>{const response=await context.request.fetch(origin+url,{method:body?'POST':'GET',...(body?{data:body}:{})});assert(response.ok(),await response.text());return response.json();};
 const wait=async(fn,label)=>{for(let i=0;i<150;i++){if(await fn())return;await new Promise(resolve=>setTimeout(resolve,100));}throw Error('Timed out: '+label);};
 try{
  const settings=JSON.parse(fs.readFileSync(path.join(profile,'settings.json'),'utf8').replace(/^\uFEFF/,''));assert.equal(settings.network_disabled,true,'metadata test only operates on an offline preview');
  const saved=await api('/api/v1/index/recipes',{recipe_json:source}),runBefore=await api('/api/v1/index/run'),networkBefore=await api('/api/v1/network');
  assert(saved.recipe_json.includes('9007199254740993'));assert(saved.recipe_json.includes('1.00'));assert(saved.recipe_json.includes('1e0'));assert(saved.recipe_json.includes('-0'));
  await page.goto(origin+'/indexes');await page.locator('#workspace-indexes-panel h1').waitFor({state:'visible'});await page.locator('#timeline-recipe-tab').click();
  const editor=page.locator('#recipe-editor'),raw=editor.locator('[data-recipe=raw]'),metadataStatus=editor.locator('[data-recipe=metadata-status]'),importer=editor.locator('[data-recipe=metadata-import]'),exporter=editor.locator('[data-recipe=metadata-export]');
  const saveCount=()=>posts.filter(p=>p.path==='/api/v1/index/recipes').length;
  const load=async()=>{await reveal(editor.locator('[data-recipe=load]'));await editor.getByLabel('Saved recipe drafts').selectOption(id);await replaceDraft(page,async()=>{await editor.locator('[data-recipe=load]').click();await wait(async()=>/Saved draft loaded/.test(await editor.locator('[data-recipe=status]').textContent()),'saved recipe load');});assert.equal(await raw.inputValue(),saved.recipe_json);};
  const exportCBOR=async name=>{await reveal(exporter);const downloading=page.waitForEvent('download');await exporter.click();const download=await downloading;assert.equal(download.suggestedFilename(),'gateway-recipe-metadata.cbor');const bytes=fs.readFileSync(await download.path());fs.writeFileSync(path.join(out,name),bytes);return bytes;};
  const importCBOR=async(bytes,name,{accept=true}={})=>{await reveal(importer);await replaceDraft(page,async()=>{await importer.setInputFiles({name,mimeType:'application/cbor',buffer:bytes});await wait(async()=>!(await importer.isDisabled())&&!(await metadataStatus.textContent()).includes('Reading metadata'),'metadata import');},{accept});};
  await wait(async()=>await editor.getByLabel('Saved recipe drafts').locator('option[value="'+id+'"]').count()===1,'saved recipe list');await load();
  const initialCBOR=await exportCBOR('saved-recipe.cbor'),initial=await api('/api/v1/index/recipes/metadata',{action:'decode',metadata_hex:initialCBOR.toString('hex')});
  assert.equal(D.read(initial.recipe_json).id,id);assert.equal(initial.json_sha256,digest(initial.recipe_json));assert.equal(saveCount(),0,'export performs no save');checks.push('nested JSON exports without saving; CBOR decode returns normalized JSON and its own digest');
  await importCBOR(initialCBOR,'saved-recipe.cbor');assert.equal(await raw.inputValue(),initial.recipe_json);assert.equal(saveCount(),0,'import performs no save');checks.push('CBOR import exposes normalized JSON without saving or changing registry identity');
  const unknown=Buffer.from([0x81,1,0xc1,0x1a,0,0,0,7]),future=pair('future',Buffer.from([0xd8,42,0x42,0,255]));
  const template=Buffer.concat([Buffer.from([0xbf]),unknown,pair('opaque',Buffer.from([0xf9,0x7e,0])),pair('opaque',Buffer.from([0xf7])),pair('gateway',Buffer.concat([Buffer.from([0xbf]),future,Buffer.from([0xff])])),Buffer.from([0xff])]);
  await importCBOR(template,'mixed-template.cbor');assert.equal(await raw.inputValue(),initial.recipe_json);assert.match(await metadataStatus.textContent(),/metadata template/);
  const mixedCBOR=await exportCBOR('mixed-template-export.cbor'),mixed=await api('/api/v1/index/recipes/metadata',{action:'decode',metadata_hex:mixedCBOR.toString('hex')});
  assert.equal(D.read(mixed.recipe_json).id,id);for(const entry of [unknown,future,pair('opaque',Buffer.from([0xf9,0x7e,0])),pair('opaque',Buffer.from([0xf7]))])assert(mixedCBOR.includes(entry),'untouched raw CBOR entry preserved');assert.equal(mixedCBOR[0],0xbf);assert.equal(mixedCBOR.at(-1),0xff);checks.push('mixed indefinite CBOR template retains arbitrary keys/tags/NaN/duplicate unknown entries');
  await importCBOR(mixedCBOR,'mixed-recipe.cbor');await reveal(raw);const changed=saved.recipe_json+'\n';await raw.fill(changed);
  const changedCBOR=await exportCBOR('mixed-edited-export.cbor'),changedView=await api('/api/v1/index/recipes/metadata',{action:'decode',metadata_hex:changedCBOR.toString('hex')});
  assert.equal(D.read(changedView.recipe_json).id,id);assert.equal(changedView.json_sha256,digest(changedView.recipe_json));assert(changedCBOR.includes(future));const lastEncode=posts.filter(p=>p.path.endsWith('/metadata')&&p.body.action==='encode').at(-1);assert.equal(lastEncode.body.previous_recipe_sha256,mixed.json_sha256);assert.equal(saveCount(),0);checks.push('editing exact JSON uses explicit previous metadata fingerprint without saving');
  await importCBOR(initialCBOR,'cancel-replacement.cbor',{accept:false});assert.equal(await raw.inputValue(),changed);assert.match(await metadataStatus.textContent(),/cancelled/);const afterCancel=await exportCBOR('cancel-keeps-template.cbor');assert.equal(afterCancel.toString('hex'),changedCBOR.toString('hex'));checks.push('cancelled replacement keeps both unsaved JSON and mixed metadata context');
  const collision=Buffer.concat([Buffer.from([0xa2]),pair('gateway',Buffer.from([0xa0])),pair('gateway',Buffer.from([0xa0]))]);await importCBOR(collision,'collision.cbor');assert.equal(await raw.inputValue(),changed);assert.match(await metadataStatus.textContent(),/duplicate metadata key/);assert.equal((await exportCBOR('collision-keeps-template.cbor')).toString('hex'),changedCBOR.toString('hex'));checks.push('duplicate recognized namespace fails without changing draft or template');
  await load();const afterLoad=await exportCBOR('loaded-without-old-template.cbor');assert(!afterLoad.includes(future));assert(!afterLoad.includes(unknown));assert.equal((await api('/api/v1/index/recipes/metadata',{action:'decode',metadata_hex:afterLoad.toString('hex')})).recipe_json,initial.recipe_json);checks.push('loading a saved recipe clears the unrelated imported metadata context');
  // Hold one authenticated backend response while the user edits the raw JSON.
  let receive,release,done;const received=new Promise(r=>receive=r),gate=new Promise(r=>release=r),finished=new Promise(r=>done=r);
  const delay=async route=>{if(route.request().method()!=='POST'||route.request().postDataJSON()?.action!=='decode')return route.continue();const response=await route.fetch();receive();await gate;await route.fulfill({response});done();};
  await page.route('**/api/v1/index/recipes/metadata',delay);await reveal(importer);await importer.setInputFiles({name:'delayed-mixed.cbor',mimeType:'application/cbor',buffer:mixedCBOR});assert.equal(await importer.inputValue(),'','file chooser clears before yielding so the same file can be selected after cancellation');await received;await reveal(raw);const newest=saved.recipe_json+'\n\t';await raw.fill(newest);release();await finished;await page.unroute('**/api/v1/index/recipes/metadata',delay);await wait(async()=>!await importer.isDisabled(),'stale import released');assert.equal(await raw.inputValue(),newest);
  const afterStale=await exportCBOR('stale-import-fenced.cbor');assert(!afterStale.includes(future));assert.equal((await api('/api/v1/index/recipes/metadata',{action:'decode',metadata_hex:afterStale.toString('hex')})).recipe_json,initial.recipe_json);checks.push('late real decode response cannot replace a newer draft or attach stale metadata');
  assert.equal(saveCount(),0);assert.equal(posts.filter(p=>/\/run\/(?:start|plan)|publish/.test(p.path)).length,0);assert.deepEqual(await api('/api/v1/index/run'),runBefore);assert.deepEqual((await api('/api/v1/network')).block_download,networkBefore.block_download);assert.deepEqual(errors,[]);
  await page.setViewportSize({width:430,height:900});await reveal(exporter);await page.screenshot({path:path.join(out,'metadata-file-menu-narrow.png')});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false,'narrow metadata controls do not overflow workspace');
  fs.writeFileSync(path.join(out,'result.json'),JSON.stringify({status:'pass',origin,recipe_id:id,source_json_sha256:digest(source),saved:{json_sha256:saved.json_sha256,semantic_hash:saved.semantic_hash,revision:saved.revision},checks,save_requests:saveCount(),metadata_requests:posts.filter(p=>p.path.endsWith('/metadata')).length,run_unchanged:true,errors},null,2));
  console.log('Recipe metadata browser PASS: nested documents, opaque namespaces, collisions, cancellation and stale-response fencing.');
 }catch(error){await page.screenshot({path:path.join(out,'failure.png')}).catch(()=>{});fs.writeFileSync(path.join(out,'failure.txt'),await page.locator('body').textContent().catch(()=>''));throw error;}finally{await browser.close();}
}
main().catch(error=>{console.error(error.stack);process.exitCode=1;});
