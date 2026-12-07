'use strict';
// Fully isolated workbench. No application profile, network, or saved recipes.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path'),fs=require('node:fs');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage({reducedMotion:'reduce',viewport:{width:1360,height:900}});
    const errors=[];page.on('pageerror',e=>errors.push(e.message));
    page.setDefaultTimeout(12000);
    const root=path.join(__dirname,'..','ui','shell');
    await page.route('**/*',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><div id="workspace-alchemy-panel" style="height:95vh"></div>'}));
    const load=async()=>{
      await page.goto('http://localhost/');
      await page.addStyleTag({path:path.join(root,'alchemy.css')});
      for(const file of ['script-opcodes.js','alchemy-fields.js','alchemy-protocols.js','alchemy-presets.js','alchemy.js']){
        const source=path.join(root,file);
        if(fs.existsSync(source))await page.addScriptTag({path:source});
      }
      await page.evaluate(()=>{window.editor=window.GatewayAlchemy.mount({root:document.getElementById('workspace-alchemy-panel'),list:async()=>[],preview:async({recipe})=>{window.tested=recipe;return {count:0,rows:[]}}});window.editor.setVisible(true)});
    };
    const act=name=>page.locator('[data-al-action="'+name+'"]');
    const click=async(...names)=>{for(const n of names)await act(n).click()};
    const code=async()=>{await click('code');const text=await page.locator('.al-result pre').innerText();await click('collapse');return text};
    try{
      await load();
      const presets=await page.evaluate(()=>['BRC-20 messages','Inscription metadata (CBOR)'].map(title=>{
        const {recipe}=GatewayAlchemyProtocols.messages().find(item=>item.title===title);
        const {bottles,origin}=GatewayAlchemy.parse(recipe);
        return {recipe,compiled:GatewayAlchemy.compile(bottles,origin),types:GatewayAlchemy.recordFields(bottles[0].path),projections:bottles.map(b=>b.suffix)};
      }));
      for(const p of presets){
        assert.equal(p.compiled,p.recipe);
        assert.deepEqual(p.projections,Object.keys(p.types).map(key=>'field '+key));
      }
      assert.equal(presets[0].types.protocol,'text');assert.equal(presets[1].types.edition,'number');
      const open=async recipe=>page.evaluate(recipe=>window.editor.open({recipe,title:'Test draft'}),recipe);
      const source=presets[0].recipe.split('\nparse ')[0];
      await open(source+'\ncollect bytes');
      await click('decode','op:json');
      const rows=page.locator('.al-parse-rule');
      const fill=async(i,name,type,key)=>{
        const row=rows.nth(i);
        await row.locator('.al-parse-heading input').fill(name);
        await row.locator('.al-parse-heading select').selectOption(type);
        await row.locator('.al-parse-step input').fill(key);
      };
      await fill(0,'protocol','text','p');
      await click('add-parse');await fill(1,'quantity','uint','items');
      const second=rows.nth(1);
      await second.locator('[data-al-action="add-segment"]').click();
      await second.locator('.al-parse-step select').last().selectOption('index');
      await second.locator('.al-parse-step input').last().fill('4096');
      await click('connect-parser');assert.match(await page.locator('#al-alert').textContent(),/4095/);
      await second.locator('.al-parse-step input').last().fill('0');
      await second.locator('[data-al-action="add-segment"]').click();
      await second.locator('.al-parse-step input').last().fill('qty');
      await click('test-parser');
      const sample=await page.evaluate(()=>window.tested);
      assert.match(sample,/parse json [\w-]+\ncollect sample/);
      await click('collapse','connect-parser','filter');
      await page.locator('#al-filter-field').selectOption('protocol');
      await page.locator('#al-value').fill('brc-20');
      await click('connect','op:field','project:quantity','save-field');
      await page.locator('#al-name').fill('token_quantity');await click('store-field');
      await load();await click('fields','reuse-field:token_quantity','bottle','collect');
      const saved=await code();
      assert.match(saved,/parse json [\w-]+\nfilter protocol eq brc-20\nfield quantity\ncollect token_quantity/);
      // Check the exact UI output against the local interpreter, offline.
      const engine=require('node:child_process').spawnSync(process.env.GATEWAY_TEST_PYTHON||'python',['-B','-c',[
        'import sys,json,alchemy,alchemy_parse',
        'recipes=json.load(sys.stdin)',
        'plans=[alchemy.plan([s.split() for s in text.splitlines()])[0] for text in recipes]',
        'parsers=[next(args[0] for op,args,_ in steps if op=="parse") for steps in plans]',
        'data=json.dumps(dict(p="brc-20",items=[dict(qty="42")])).encode().hex()',
        'assert alchemy_parse.read_rows([dict(value=data)],parsers[0],{})[0]["_fields"]==dict(protocol="brc-20",quantity=42)',
        'assert alchemy_parse.read_rows([dict(value="a1646e616d65644d6f6f6e")],parsers[2],{})[0]["_fields"]==dict(name="Moon")'
      ].join('\n')],{cwd:path.join(__dirname,'..','experiment-b'),input:JSON.stringify([saved,...presets.map(p=>p.recipe)]),encoding:'utf8'});
      assert.equal(engine.status,0,engine.error?.message||engine.stderr);
      const defs=JSON.parse(Buffer.from(saved.match(/parse json ([\w-]+)/)[1],'base64url').toString());
      assert.deepEqual(defs,[{name:'protocol',type:'text',path:['p']},{name:'quantity',path:['items',0,'qty'],type:'uint'}]);
      const parser=()=>page.locator('.al-vessel:has(canvas[data-kind="parse"])');
      await parser().click();await click('edit-parser');
      await rows.first().locator('.al-parse-heading input').fill('renamed');
      await click('connect-parser');assert.match(await page.locator('#al-alert').textContent(),/connected branch/);
      await rows.first().locator('.al-parse-heading input').fill('protocol');
      await rows.first().locator('.al-parse-step input').fill('protocol-key');
      await click('connect-parser');assert.notEqual(await code(),saved);
      await load();await page.setViewportSize({width:390,height:780});
      await open(presets[1].recipe);
      await click('edit-parser');assert.equal(await rows.count(),5);
      assert.equal(await rows.last().locator('.al-parse-step select').nth(1).inputValue(),'index');
      await click('connect-parser');assert.equal(await code(),presets[1].recipe);
      await page.locator('.al-vessel:has(canvas[data-kind="structure"])').click();await click('edit-reader');
      assert.equal(await page.locator('#al-tags select').inputValue(),'concat');
      await click('reader-cancel');
      await page.locator('.al-vessel:has(canvas[data-kind="field"])').click();await click('decode','op:cbor');
      await fill(0,'enabled','bool','active');await click('connect-parser','op:field','project:enabled');
      assert.equal(await act('decode').count(),0);
      assert.deepEqual(errors,[]);
      console.log('PASS JSON & CBOR, nested index validation, test sample, record filter, saved field reuse, guarded edit, narrow layout and concat');
    }catch(e){console.error(errors,await page.locator('#al-alert').textContent().catch(()=>''));throw e}
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
