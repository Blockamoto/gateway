'use strict';
// Standalone DOM fixtures. Nothing is fetched, saved to a recipe library or indexed.
const assert=require('node:assert/strict'),os=require('node:os'),path=require('node:path');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const root=path.resolve(__dirname,'../ui/shell');
async function fixture(browser,files,css){
  const page=await browser.newPage({viewport:{width:1360,height:900},reducedMotion:'reduce'});
  page.setDefaultTimeout(6000);
  const errors=[];
  page.on('pageerror',err=>errors.push(err.message));
  await page.route('**/*',r=>r.abort());
  await page.setContent('<!doctype html><meta charset="utf-8"><main id="workspace-alchemy-panel" style="height:95vh"></main>');
  await page.addStyleTag({path:path.join(root,css)});
  for(const file of ['script-opcodes.js',...files])await page.addScriptTag({path:path.join(root,file)});
  return {page,errors};
}

async function rendering(browser){
  const {page,errors}=await fixture(browser,['bottle-table.js'],'bottle-table.css');
  const html='<b data-pushed>hello</b>',encoded=Buffer.from(html).toString('hex');
  const records={
    direct:{opcode:3,push:'6f7264'},
    explicit:{opcode:76,push:'6f7264'},
    wide:{opcode:77,push:'ff'.repeat(258)},
    widest:{opcode:78,push:'ff00'},
    malformed:{opcode:76,error:true,remainder:'05ac'},
    markup:{opcode:encoded.length/2,push:encoded},
    zero:{opcode:0,push:''},
    check:{opcode:172}
  };
  await page.evaluate(entries=>{
    const host=document.getElementById('workspace-alchemy-panel');
    for(const [id,value] of Object.entries(entries)){
      const node=document.createElement('section');node.id=id;host.append(node);
      if(!GatewayBottleTable.mount(node,JSON.stringify(value),'instruction',{open:true}))throw Error('Did not render '+id);
    }
    const scalar=document.createElement('div');scalar.id='opcode-byte';host.append(scalar);
    if(!GatewayBottleTable.mount(scalar,0,'opcode',{opcode:true}))throw Error('Missed opcode byte 0');
  },records);
  const text=id=>page.locator('#'+id).innerText();
  assert.match(await text('direct'),/OP_PUSHBYTES_3/);
  assert.match(await text('direct'),/3 bytes/);
  assert.match(await text('direct'),/UTF-8 · ord/);
  assert.doesNotMatch(await text('direct'),/Length prefix/);
  assert.equal(await page.locator('#direct code').textContent(),'6f7264');
  for(const [id,label,prefix] of [['explicit','OP_PUSHDATA1','03'],['wide','OP_PUSHDATA2','02 01'],['widest','OP_PUSHDATA4','02 00 00 00']]){
    const value=await text(id);
    assert(value.includes(label),value);
    assert(value.includes('Length prefix · '+prefix),value);
    assert.equal(await page.locator('#'+id+' code').textContent(),records[id].push);
  }
  assert.doesNotMatch(await text('wide'),/UTF-8/);
  assert((await text('markup')).includes(html));
  assert.equal(await page.locator('[data-pushed]').count(),0,'Pushed HTML must remain literal text');
  assert.match(await text('zero'),/OP_0 · 0 · 0x00/);
  assert.match(await text('zero'),/Empty byte string/);
  assert.match(await text('opcode-byte'),/OP_0 · 0/);
  assert.match(await text('check'),/OP_CHECKSIG · 172 · 0xac/);
  assert.equal(await page.locator('#check .bt-pushed').count(),0);
  assert.match(await text('malformed'),/OP_PUSHDATA1/);
  assert.match(await text('malformed'),/05ac/);
  assert.doesNotMatch(await text('malformed'),/OP_CHECKSIG/);
  assert.equal(await page.locator('#malformed .bt-pushed').count(),0);
  assert.match(await page.locator('#malformed .bt-warning').innerText(),/incomplete|malformed/i);
  assert.deepEqual(errors,[]);
  await page.close();
  console.log('Instruction display passed for direct and explicit pushes, malformed data, inert HTML and opcode zero.');
}

async function outputScript(browser){
  const {page,errors}=await fixture(browser,['alchemy-fields.js','alchemy-protocols.js','alchemy-presets.js','alchemy.js'],'alchemy.css');
  await page.evaluate(()=>{
    GatewayAlchemy.mount({root:document.getElementById('workspace-alchemy-panel'),list:async()=>[]}).setVisible(true);
  });
  const act=n=>page.locator('[data-al-action="'+n+'"]');
  const click=async(...names)=>{for(const name of names)await act(name).click()};
  await click('extract');
  for(const group of ['Transaction','Output','Output script']){
    await click('group:'+group,'add-picks');
    if(group!=='Output script')await click('extract');
  }
  return {page,errors,act,click};
}

async function filter(browser,value,expectedCode,project){
  const {page,errors,click}=await outputScript(browser);
  await click('unkeep','filter');
  assert.equal(await page.locator('#al-condition').inputValue(),'opcode-eq');
  const input=page.locator('#al-value');
  await input.fill('0x100');await click('connect');
  assert.match(await page.locator('#al-alert').textContent(),/opcode|255/i);
  await input.fill(value);
  const expectedName=expectedCode===65?'OP_PUSHBYTES_65':'OP_CHECKSIG';
  assert((await page.locator('#al-opcode-help').innerText()).includes(expectedName));
  await click('connect');
  if(project)await click('extract','instruction:push');
  await click('bottle');await page.locator('#al-name').fill('match');await click('collect','code');
  const code=await page.locator('.al-result pre').innerText();
  const expected=['blocks','ingredient decoded_output_script','filter opcode eq '+expectedCode];
  if(project)expected.push('instruction push');
  expected.push('collect match');
  assert.equal(code,expected.join('\n'));
  assert.equal(await page.evaluate(text=>{
    const api=GatewayAlchemy,recipe=api.parse(text);
    return api.compile(recipe.bottles,recipe.origin);
  },code),code);
  assert.deepEqual(errors,[]);
  await page.close();
  console.log('Opcode filter passed for '+value+(project?' with pushed-data extraction.':'.'));
}

async function opcodePicker(browser,choose){
  const {page,errors,act,click}=await outputScript(browser);
  const search=page.locator('#al-op-search');
  async function checkRecipe(codes){
    await click('code');
    const text=await page.locator('.al-result pre').innerText();
    assert.equal(text,'blocks\ningredient decoded_output_script\nopcodes '+codes+'\ncollect output_opcode');
    assert.equal(await page.evaluate(recipe=>{
      const parsed=GatewayAlchemy.parse(recipe);
      return GatewayAlchemy.compile(parsed.bottles,parsed.origin);
    },text),text);
    await click('collapse');
  }
  await click('extract','field:output_opcode');
  await search.waitFor();
  if(choose){
    await search.fill('pushbytes_65');
    assert(await act('pick-opcode:65').isVisible());
    assert(!await act('pick-opcode:172').isVisible());
    await click('pick-opcode:65');
    await search.fill('checksig');
    await click('pick-opcode:172');
  }
  await click('add-picks');
  await checkRecipe(choose?'65,172':'all');
  if(choose){
    await click('edit-opcodes');
    await search.fill('pushbytes_65');
    assert.equal(await act('pick-opcode:65').getAttribute('aria-pressed'),'true');
    await click('pick-opcode:65','add-picks');
    await checkRecipe('172');
  }
  assert.deepEqual(errors,[]);
  await page.close();
  console.log(choose?'Opcode search, selection and in-place editing passed.':'No selection kept all opcodes.');
}

async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    await rendering(browser);
    await filter(browser,'op_checksig',172,false);
    await filter(browser,'0x41',65,true);
    await opcodePicker(browser,false);
    await opcodePicker(browser,true);
  }finally{await browser.close()}
}
main().catch(err=>{console.error(err);process.exitCode=1});
