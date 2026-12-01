'use strict';
// Real compiled workspace. Only validation and temporary preview POSTs are
// permitted. All draft changes stay in this isolated browser context.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const os=require('node:os');
const crypto=require('node:crypto');
const args={};
for(let i=2;i<process.argv.length;i+=2)args[process.argv[i].replace(/^--/,'')]=process.argv[i+1];
assert(args.profile&&args.out,'--profile and --out are required');
const root=path.resolve(__dirname,'..'),out=path.resolve(args.out);
const runtime=JSON.parse(fs.readFileSync(path.resolve(args.profile,'runtime.json'),'utf8').replace(/^\uFEFF/,''));
const origin=new URL(runtime.url).origin;
assert.equal(new URL(origin).hostname,'127.0.0.1');
fs.mkdirSync(out,{recursive:true});
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const sha=value=>crypto.createHash('sha256').update(value).digest('hex');
const assets=['recipe-wizard.js','recipe-wizard.css','recipe-output.js','recipe-editor.js','recipe-help-host.js'];
const result={passed:false,compiled:true,checks:[],requests:[],blocked:[],errors:[],screens:[],steps:[],previews:[]};

(async()=>{
  const browser=await pw.chromium.launch({headless:true,executablePath:'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'});
  const context=await browser.newContext({viewport:{width:1500,height:1000},extraHTTPHeaders:{'X-Gateway-Token':runtime.token},serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage();
  page.setDefaultTimeout(20000);
  page.on('pageerror',error=>result.errors.push(error.message));
  const api=async suffix=>{const response=await context.request.get(origin+'/api/v1/'+suffix);assert(response.ok(),suffix);return response.json();};
  const observe=async()=>({run:await api('index/run'),registry:await api('index/recipes'),network:await api('network')});
  try{
    result.before=await observe();
    for(const name of assets){
      const response=await context.request.get(origin+'/shell/'+name);assert(response.ok(),name);
      assert.equal(sha(await response.body()),sha(fs.readFileSync(path.join(root,'ui/shell',name))),'compiled asset parity '+name);
    }
    await context.route('**/*',route=>{
      const request=route.request(),url=new URL(request.url()),entry={method:request.method(),path:url.pathname};
      if(request.method()==='POST'&&url.pathname==='/api/v1/index/recipes/preview')entry.action=request.postDataJSON()?.action;
      result.requests.push(entry);
      const allowed=url.origin===origin&&(request.method()==='GET'||request.method()==='POST'&&(url.pathname==='/api/v1/index/recipes/validate'||url.pathname==='/api/v1/index/recipes/preview'&&['describe','test'].includes(entry.action)));
      if(!allowed){result.blocked.push(entry);return route.abort();}
      return route.continue();
    });
    await page.goto(origin+'/?resolve=indexes.gateway',{waitUntil:'domcontentloaded'});
    const frame=page.frameLocator('#indexes-module');
    await frame.locator('#timeline-recipe-tab').click();
    const tab=async name=>{const button=frame.locator('#recipe-tool-tab-'+name);await button.click();assert.equal(await button.getAttribute('aria-selected'),'true');};
    const wizard=frame.locator('#recipe-tool-panel-wizard'),raw=frame.locator('[data-recipe=raw]');
    const question=wizard.locator('[data-wizard=question]'),next=wizard.locator('[data-wizard=next]'),back=wizard.locator('[data-wizard=back]');
    const step=()=>question.getAttribute('data-wizard-step');
    const state=()=>wizard.evaluate(node=>node.gatewayRecipeWizard?.state()||node.querySelector('.recipe-wizard')?.gatewayRecipeWizard?.state());
    const expectStep=async expected=>{
      await question.evaluate((node,expected)=>{if(node.dataset.wizardStep!==expected)throw Error('Expected '+expected+', saw '+node.dataset.wizardStep+'\n'+node.innerText);},expected);
      result.steps.push({step:expected,context:await wizard.locator('[data-wizard=context]').innerText(),heading:await question.locator(':scope > h3').innerText()});
    };
    const choose=async value=>{await question.locator('input[type=radio][value="'+value+'"]').check();};
    const forward=async expected=>{await next.click();if(expected)await expectStep(expected);};
    const goTo=async target=>{
      for(let i=0;i<16;i++){if(await step()===target)return;assert(!await next.isHidden(),'Cannot advance from '+await step()+' to '+target);await next.click();}
      throw Error('Wizard did not reach '+target);
    };
    const rewind=async target=>{for(let i=0;i<16;i++){if(await step()===target)return;assert(!await back.isDisabled());await back.click();}throw Error('Wizard did not return to '+target);};
    const shot=async name=>{await page.screenshot({path:path.join(out,name+'.png'),fullPage:true});result.screens.push(name+'.png');};
    const shownDraft=async()=>{
      const details=question.locator('details').filter({hasText:'Review nested recipe JSON'});
      if(!await details.evaluate(node=>node.open))await details.locator('summary').click();
      return details.locator('pre').innerText();
    };
    const validate=async()=>{
      const exact=await shownDraft();
      const pending=page.waitForResponse(response=>response.url()===origin+'/api/v1/index/recipes/validate'&&response.request().method()==='POST');
      await wizard.locator('[data-wizard=validate]').click();
      const response=await pending,receipt=await response.json();assert(response.ok(),JSON.stringify(receipt));assert.equal(receipt.validated,true);assert.equal(receipt.recipe_json,exact);
      await wizard.locator('[data-wizard=apply]:not([disabled])').waitFor();
      await wizard.getByRole('heading',{name:'Compiler output shape',exact:true}).waitFor();
      return {exact,receipt};
    };
    const adopt=async accept=>{
      let count=0;const handler=async dialog=>{count++;assert.equal(dialog.type(),'confirm');assert.match(dialog.message(),/Replace the current editor draft with this Wizard recipe/);await (accept?dialog.accept():dialog.dismiss());};
      page.on('dialog',handler);try{await wizard.locator('[data-wizard=apply]').click();assert.equal(count,1,'all draft replacements require confirmation');}finally{page.off('dialog',handler);}
    };
    const output=frame.locator('#recipe-tool-panel-output'),input=output.locator('#recipe-output-input');
    const runPreview=async(label,expected)=>{
      await tab('output');
      await input.selectOption({label});
      await output.locator('#recipe-output-run:not([disabled])').waitFor();
      const pending=page.waitForResponse(response=>response.url()===origin+'/api/v1/index/recipes/preview'&&response.request().method()==='POST'&&response.request().postDataJSON().action==='test');
      await output.locator('#recipe-output-run').click();
      const response=await pending,reply=await response.json();assert(response.ok(),JSON.stringify(reply));assert(expected.includes(reply.status),JSON.stringify(reply));
      await output.locator('#recipe-output-result[data-status="'+reply.status+'"]').waitFor();
      assert.equal(reply.json_sha256,sha(await raw.inputValue()),'Output evaluates exact adopted draft bytes');
      result.previews.push({status:reply.status,source:reply.source,json_sha256:reply.json_sha256,inputs:reply.inputs,stats:reply.stats,diagnostics:reply.diagnostics,truncated:reply.truncated,rows:reply.rows.slice(0,2)});
      return reply;
    };

    const actualOrder=await frame.locator('[id^=recipe-tool-tab-]').evaluateAll(nodes=>nodes.map(node=>node.textContent.trim()));
    assert.deepEqual(actualOrder,['File','Edit','Recipes','Flow','Find','JSON','Output','Wizard','Help']);
    result.checks.push('The real tool tabs have the requested File/Edit/Recipes/Flow/Find/JSON/Output/Wizard/Help order.');
    const original=await raw.inputValue();assert.equal(await frame.locator('#recipe-editor').getAttribute('data-draft-dirty'),'false');
    await tab('wizard');await next.locator('xpath=self::*[not(@disabled)]').waitFor();
    await expectStep('intent');await choose('rows');await forward('data');await choose('inscription-rows');await forward('purpose');await choose('metadata');await forward('filter');
    assert.match(await question.innerText(),/metadata/i);assert.match(await wizard.innerText(),/CBOR|encoded|hex/i);
    await wizard.locator('[data-wizard=context]').scrollIntoViewIfNeeded();await shot('metadata-filter-wide');
    const metadataSequence=(await state()).sequence;
    for(const absent of ['columns','measure','key','history','dependencies'])assert(!metadataSequence.includes(absent),'metadata path resolves '+absent+' without an irrelevant page');
    await forward('review');await question.locator('[data-wizard-change=history]').click();await expectStep('history');await question.getByLabel('Start height',{exact:true}).fill('0');await forward('review');
    await question.getByLabel('Recipe ID',{exact:true}).fill('qa-r26-metadata');
    await question.getByLabel('Recipe display name',{exact:true}).fill('Inscription metadata kept as encoded CBOR hex');
    const metadataText=await shownDraft(),metadataDefinition=JSON.parse(metadataText).gateway.recipe;
    assert.equal(metadataDefinition.source,'bitcoin.reveal');assert.equal(metadataDefinition.history,'sparse');assert.equal(metadataDefinition.origin,0);
    assert.equal(metadataDefinition.tables[0].key,'ref');
    const write=metadataDefinition.steps.find(item=>item.op==='write');assert.deepEqual(write.row.metadata_hex,{field:['metadata_hex']});assert(write.row.ref&&write.row.height);assert(metadataDefinition.steps.some(item=>item.op==='require'),'metadata-only path filters absent metadata tags');
    assert(!metadataText.includes('cbor.decode'),'encoded metadata path does not pretend to decode CBOR');
    assert.equal(await raw.inputValue(),original,'Show draft never adopts the recipe');
    assert.equal(await frame.locator('#recipe-editor').getAttribute('data-draft-dirty'),'false');
    await shot('metadata-draft-wide');await wizard.locator('[data-wizard=context]').scrollIntoViewIfNeeded();await shot('metadata-review-wide');
    const validated=await validate();assert.equal(validated.exact,metadataText);fs.writeFileSync(path.join(out,'metadata-draft.json'),validated.exact);result.metadataDraftSHA256=sha(validated.exact);assert.equal(await raw.inputValue(),original);await adopt(false);assert.equal(await raw.inputValue(),original);await adopt(true);
    assert.equal(await raw.inputValue(),validated.exact);assert.equal(await frame.locator('#recipe-tool-tab-json').getAttribute('aria-selected'),'true');assert.equal(await frame.locator('#recipe-editor').getAttribute('data-draft-dirty'),'true');
    await tab('flow');assert.equal(await frame.locator('#recipe-editor').getAttribute('data-flow-active'),'true');assert(await frame.locator('#recipe-editor [data-flow-node]').count()>0);assert.equal(await raw.inputValue(),validated.exact);
    result.checks.push('Metadata takes a short meaningful branch, labels raw encoded CBOR hex, shows a nested draft without replacing the clean editor, validates real compiler/schema, and adopts only after confirmation into normal JSON and Flow.');

    let inventory=await api('index/recipes/preview');
    const block1=inventory.available_inputs.find(item=>item.kind==='sample'&&item.height===1);assert(block1);
    const empty=await runPreview(block1.label,['empty']);assert.equal(empty.stats.events,0);assert.equal(empty.rows.length,0);assert.equal(empty.truncated,false);await shot('metadata-block-one-empty');
    let retained=inventory.available_inputs.find(item=>item.source==='local_retained_body');
    if(!retained){inventory=await api('index/recipes/preview');retained=inventory.available_inputs.find(item=>item.source==='local_retained_body');}
    assert(retained,'isolated review profile retains a verified block body');
    if(!await input.locator('option').filter({hasText:retained.label}).count()){await output.getByRole('button',{name:'Refresh inputs',exact:true}).click();await input.locator('option').filter({hasText:retained.label}).waitFor({state:'attached'});}
    let local=await runPreview(retained.label,['ok','empty','bounded']);
    if(local.status==='bounded'&&local.stats.events===0&&local.diagnostics.some(message=>/deadline/i.test(message)))local=await runPreview(retained.label,['ok','empty','bounded']);
    if(local.status==='bounded'&&local.stats.events===0){const other=inventory.available_inputs.find(item=>item.source==='local_retained_body'&&item.height!==retained.height);if(other){retained=other;local=await runPreview(retained.label,['ok','empty','bounded']);}}
    assert(local.stats.events>0,'actual reveals were considered within the bounded preview');assert.equal(local.inputs[0].height,retained.height);assert.equal(local.inputs[0].hash,retained.hash);
    for(const row of local.rows){const value=JSON.parse(row.value_json);assert.equal(typeof value.metadata_hex,'string');assert.match(value.metadata_hex,/^(?:[0-9a-f]{2})*$/);assert.equal(value.height,retained.height);}
    result.metadata={height:retained.height,status:local.status,rows:local.rows.length,nonemptyHexRows:local.rows.filter(row=>JSON.parse(row.value_json).metadata_hex.length>0).length,sourceEvents:local.stats.events,note:local.rows.length?'Actual matching metadata-tag rows were returned; hex remains encoded.':local.status==='empty'?'The local block has reveals but no matching metadata-tag rows in this complete test. A positive metadata case is tested separately.':'The bounded test did not complete; zero returned rows is not evidence that metadata is absent.'};
    await shot('metadata-local-'+local.status);result.checks.push('Real Output distinguishes Block 1 with no reveals from a local metadata-only filter result; every displayed encoded value belongs to the exact adopted draft and authenticated input.');

    await tab('wizard');await expectStep('review');await rewind('intent');await choose('state');await forward('data');await choose('output-state');await forward('filter');await choose('all');await forward('measure');await choose('count');await forward('key');await choose('total');await forward('history');await question.getByLabel('Start height',{exact:true}).fill('1');await forward('review');
    const stateSequence=(await state()).sequence;assert(!stateSequence.includes('columns'));assert(!stateSequence.includes('dependencies'));assert(!stateSequence.includes('purpose'));
    await question.getByLabel('Recipe ID',{exact:true}).fill('qa-r26-count');const stateText=await shownDraft(),stateDefinition=JSON.parse(stateText).gateway.recipe;assert.equal(stateDefinition.source,'bitcoin.events');assert.equal(stateDefinition.history,'ordered');assert.equal(stateDefinition.storage,'tables.cow.v1');assert(!stateText.includes('metadata_hex'));
    const priorDraft=await raw.inputValue();assert.equal(priorDraft,validated.exact);await validate();await adopt(false);assert.equal(await raw.inputValue(),priorDraft);await adopt(true);
    const counted=await runPreview(block1.label,['ok']);assert.equal(counted.rows.length,1);assert.equal(counted.rows[0].value_json,'1');await shot('state-block-one-count');
    result.checks.push('Running state has its own measure/key/history path, drops row-only and metadata decisions, confirms dirty replacement and computes the real Block 1 output count in temporary state.');

    await tab('wizard');await question.locator('[data-wizard-change=history]').click();await expectStep('history');await question.getByLabel('Start height',{exact:true}).fill('0');await goTo('review');assert(await wizard.locator('[data-wizard=apply]').isDisabled());await validate();await adopt(true);const prefixDraft=await raw.inputValue(),prefix=await runPreview(block1.label,['prefix_required']);assert.equal(prefix.rows.length,0);
    await tab('wizard');await rewind('intent');await choose('rows');await forward('data');assert(await question.locator('input[type=radio][value="inscription-rows"]').isChecked());await forward('purpose');assert(await question.locator('input[type=radio][value="metadata"]').isChecked());await forward('filter');
    await choose('match');await forward('filter-detail');await question.getByLabel('Filter field',{exact:true}).selectOption('height');await question.getByLabel('Whole number',{exact:true}).fill(String(retained.height));await back.click();await expectStep('filter');await choose('present');assert(!(await state()).sequence.includes('filter-detail'));await goTo('review');
    const corrected=JSON.parse(await shownDraft()).gateway.recipe;assert.equal(corrected.history,'sparse');assert.equal(corrected.source,'bitcoin.reveal');assert(!JSON.stringify(corrected.steps).includes(String(retained.height)),'disabled comparison cannot leak into output semantics');assert.equal(await raw.inputValue(),prefixDraft,'editing Wizard answers cannot change the adopted draft');
    result.checks.push('Back follows the actual branch; switching state/rows restores compatible metadata answers, removes irrelevant pages, and disabling a detailed filter removes its condition. A changed history invalidates adoption and produces an honest prefix-required result.');

    const untouched=await raw.inputValue();
    for(const size of [{width:390,height:844},{width:320,height:640}]){
      await page.setViewportSize(size);await tab('wizard');
      await question.getByLabel('Recipe display name',{exact:true}).fill('Encoded inscription metadata with a deliberately long readable review name');
      await shownDraft();assert.equal(await raw.inputValue(),untouched);
      await wizard.locator('[data-wizard=context]').scrollIntoViewIfNeeded();
      assert(await frame.locator('#index-timeline').evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'whole workspace fits narrow width');
      const contextBox=await wizard.locator('[data-wizard=context]').boundingBox(),headingBox=await question.locator(':scope > h3').boundingBox();assert(contextBox&&headingBox&&contextBox.y+contextBox.height<=headingBox.y+1,'selected context appears above the question');
      assert(contextBox.y>=0&&contextBox.y+contextBox.height<size.height,'selected context is actually on screen');assert(headingBox.y>=0&&headingBox.y+headingBox.height<size.height,'the current question remains visible below context');
      assert(await wizard.evaluate(node=>node.scrollWidth<=node.clientWidth+1),'Wizard wraps without horizontal overflow');
      await shot('metadata-review-'+size.width);
    }
    result.checks.push('Wide,390×844 and320×640 views keep selected-task context above the question, wrap long review text, and leave the active draft untouched during inspection.');
    result.after=await observe();assert.deepEqual(result.after.run,result.before.run);assert.deepEqual(result.after.registry,result.before.registry);
    for(const key of ['enabled','core_enabled','core_mount_enabled','provider_mode','headers_user_paused','block_download'])assert.deepEqual(result.after.network[key],result.before.network[key],'unchanged network state '+key);
    assert.deepEqual(result.errors,[]);assert.deepEqual(result.blocked,[]);result.passed=true;
    console.log(JSON.stringify({passed:true,compiled:true,checks:result.checks.length,out}));
  }catch(error){result.error=error.stack;await page.screenshot({path:path.join(out,'failure.png'),fullPage:true}).catch(()=>{});throw error;}
  finally{await browser.close();fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2)+'\n');}
})().catch(error=>{console.error(error);process.exitCode=1;});
