'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const pw=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
const root=path.resolve(__dirname,'..'),out=path.join(root,'build/streaming-v2-evidence/editor');
async function main(){
  fs.mkdirSync(out,{recursive:true});
  const executablePath=['C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe','C:/Program Files/Google/Chrome/Application/chrome.exe'].find(fs.existsSync);
  const browser=await pw.chromium.launch({headless:true,executablePath}),page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  try {
    await page.setContent('<!doctype html><html><body><main id="editor"></main></body></html>');
    for(const file of ['recipe-flow-editor.css'])await page.addStyleTag({path:path.join(root,'ui/shell',file)});
    for(const file of ['recipe-flow-editor.js','recipe-flow-program.js','recipe-flow-program-editor.js'])await page.addScriptTag({path:path.join(root,'ui/shell',file)});
    const definition=JSON.parse(fs.readFileSync(path.join(root,'recipes/protocols/ord-inventory-from-bitcoin.json'),'utf8'));
    await page.evaluate(d=>{
      window.streamingEditor=GatewayRecipeFlowEditor.mount(document.querySelector('#editor'),{
        getCatalogue:()=>({sources:[{id:'bitcoin.events',state_contracts:['rows.json.v1'],fields:[]}]}),
        onChange:(definition,error)=>{window.lastDraft={definition,error};}
      });
      if(!streamingEditor.load(d))throw Error('Streaming graph failed editor adoption');
    },definition);
    const program=page.locator('.flow-program'),source=definition.flow.nodes.find(n=>n.kind==='source'),freeze=definition.flow.nodes.find(n=>n.op==='builder_freeze'),add=definition.flow.nodes.find(n=>n.op==='builder_add'),tokens=definition.flow.nodes.find(n=>n.op==='for_script_tokens');
    const selectNode=async id=>program.getByLabel('Find flow node').selectOption(id);
    const change=async(label,value)=>{await program.getByLabel(label,{exact:true}).fill(value);await program.getByLabel(label,{exact:true}).press('Tab');};
    const current=()=>page.evaluate(()=>streamingEditor.definition());
    const undo=()=>page.locator('.flow-toolbar').getByRole('button',{name:'Undo',exact:true}).filter({visible:true}).click();
    assert.deepEqual((await current()).ordered,definition.ordered);
    await selectNode(source.id);
    assert.equal(await program.getByLabel('Execution profile').inputValue(),definition.execution_profile);
    await program.getByLabel('Execution profile').selectOption('');
    assert.match(await program.locator('.flow-status').innerText(),/streaming execution profile/i);
    assert.equal(await page.evaluate(()=>lastDraft.definition),null);
    await undo();
    assert.equal((await current()).execution_profile,definition.execution_profile);
    await selectNode(freeze.id);
    await change('Result variable','edited_snapshot');
    assert.equal((await current()).flow.nodes.find(n=>n.id===freeze.id).as,'edited_snapshot');
    await undo();
    await selectNode(add.id);
    await change('Prior length variable (optional)','previous_length');
    assert.equal((await current()).flow.nodes.find(n=>n.id===add.id).as,'previous_length');
    await undo();
    await selectNode(freeze.id);
    await program.getByLabel('Operation').selectOption('builder_begin');
    assert.equal(await program.getByLabel('Builder kind').inputValue(),'list');
    assert.equal((await current()).flow.nodes.find(n=>n.id===freeze.id).builder_kind,'list');
    await undo();
    await selectNode(tokens.id);
    assert.equal(await program.locator('.flow-node-settings').getByRole('button',{name:'Open body',exact:true}).count(),1);
    await program.locator('.flow-node-settings').getByRole('button',{name:'Open else',exact:true}).click();
    assert.match(await program.locator('.flow-add strong').innerText(),/else/);
    await page.screenshot({path:path.join(out,'token-malformed-branch.png')});
    assert.deepEqual((await current()).ordered,definition.ordered);
    assert.deepEqual(errors,[]);
    const result={passed:true,kind:'headless-editor-component',profile:definition.execution_profile,checks:['profile-gate-and-undo','freeze-result','prior-length-result','builder-kind-default','malformed-token-branch','lossless-reload'],pageErrors:errors};
    fs.writeFileSync(path.join(out,'result.json'),JSON.stringify(result,null,2));
    console.log(JSON.stringify(result));
  }finally{await browser.close();}
}
main().catch(e=>{console.error(e);process.exitCode=1;});
