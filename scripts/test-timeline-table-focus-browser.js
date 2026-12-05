'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const pw=(()=>{try{return require('playwright');}catch{return require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));}})();
const browserPath=[process.env.GATEWAY_TEST_BROWSER,pw.chromium.executablePath(),...['ProgramFiles(x86)','ProgramFiles','LOCALAPPDATA'].flatMap(k=>process.env[k]?[path.join(process.env[k],'Microsoft/Edge/Application/msedge.exe'),path.join(process.env[k],'Google/Chrome/Application/chrome.exe')]:[])].find(f=>f&&fs.existsSync(f));
if(!browserPath)throw Error('An existing Chromium browser is required.');
(async()=>{
  const browser=await pw.chromium.launch({headless:true,executablePath:browserPath});
  try{
    const page=await browser.newPage(),errors=[];
    page.on('pageerror',error=>errors.push(error.message));
    await page.setContent('<main><div id="index-timeline"></div></main>');
    for(const file of ['index-cards.js','index-timeline.js'])await page.addScriptTag({path:path.resolve(__dirname,'../ui/shell',file)});
    await page.evaluate(()=>{
      window.calls=[];window.points=[];
      window.GatewayIndexTransport={mount:()=>({acceptGlobalResource:value=>points.push(value),paint(){},update(){},getGlobalRanges:()=>[],getGlobalMarks:()=>({})})};
      window.timeline=GatewayIndexTimeline.mount({document,root:document.getElementById('index-timeline'),api:async()=>({}),select:id=>timeline.select(id),
        onFocus:value=>calls.push(value),onEntity:value=>calls.push(value),loadHierarchy:(value,{signal})=>{
          calls.push(value);window.requestSignal=signal;return new Promise(resolve=>{window.finish=()=>resolve({...value,count:2});});
        }});
      timeline.render({definitions:[{id:'blocks',name:'Blocks',buildable:true,start_height:0,dependencies:[],rules:[]}],timeline:{tip_height:500},instances:[],providers:[],live:[],jobs:[]});
      timeline.health(true);timeline.select('blocks');
      timeline.setPlayheadWithoutNavigation(1);timeline.zoomIntoFocus();timeline.zoomIntoFocus();
      window.row={height:42,txIndex:5,outputIndex:2,transactionCount:6,outputCount:3,block_hash:'a'.repeat(64)};
      timeline.focusTableRow({...row,kind:'output'});finish();
    });
    assert.equal(await page.evaluate(()=>requestSignal.aborted),true);
    const point=()=>page.evaluate(()=>timeline.getNavigationPoint().address);
    assert.equal(await point(),'2.5.42.bitcoin');
    assert.deepEqual(await page.evaluate(()=>timeline.getHierarchy().map(p=>[p.kind,p.focused,p.view.to])),[['block',5,5],['transaction',2,2]]);
    await page.evaluate(()=>timeline.syncResource({...row,kind:'output',resolved:true,outputIndex:0}));
    assert.equal(await point(),'2.5.42.bitcoin','A passive Explorer response cannot replace a selected table row');
    assert.equal(await page.locator('#timeline-compact-scrubber').getAttribute('aria-valuenow'),'2');
    for(const [kind,fields,expected] of [
      ['script',{},'2.5.42.bitcoin'],['script',{inputIndex:1,outputIndex:null},'5.42.bitcoin'],
      ['input',{inputIndex:0},'5.42.bitcoin'],['witness',{inputIndex:1,itemIndex:2},'5.42.bitcoin'],
      ['transaction',{txIndex:0},'0.42.bitcoin'],['output',{outputCount:null},'5.42.bitcoin'],
      ['output',{outputIndex:3},'5.42.bitcoin'],['transaction',{transactionCount:null},'42.bitcoin'],['block',{height:499},'499.bitcoin']
    ]){
      const actual=await page.evaluate(({kind,fields})=>timeline.focusTableRow({...row,kind,...fields}).address,{kind,fields});
      assert.equal(actual,expected,kind);assert.equal(await page.evaluate(()=>points.at(-1).address),expected);
    }
    assert.deepEqual(await page.evaluate(()=>timeline.getView()),{from:499,to:499,fit:false});
    assert.equal(await page.evaluate(()=>calls.length),1,'Only the pre-existing zoom requested navigation');
    assert.deepEqual(errors,[]);console.log('Timeline table row focus PASS');
  }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1;});
