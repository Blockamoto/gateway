'use strict';
// Exercise the shared setup estimate and the callback from Android's top WebView.
const assert=require('node:assert/strict');
const fs=require('node:fs'),vm=require('node:vm'),path=require('node:path');
const top=new EventTarget(),win=new EventTarget();
win.top=top;
vm.runInNewContext(fs.readFileSync(path.join(__dirname,'../ui/shell/first-recipe.js'),'utf8'),{window:win});
const {storage,chooseVolume}=win.GatewayFirstRecipe;
async function test(){
  const drive={index_free_bytes:12e9};
  assert.match(storage(drive,false),/12.0 GB free/);
  assert.doesNotMatch(storage(drive,false),/Insufficient/);
  assert.match(storage(drive,true),/Insufficient/);
  assert.match(storage({index_free_bytes:0},false),/Insufficient/);
  assert.match(storage({index_free_bytes:null},true),/unavailable/);
  await assert.rejects(chooseVolume(),/unavailable/);
  win.GatewayAndroid={chooseVolume:()=>true};
  function reply(detail){
    const pending=chooseVolume();
    top.dispatchEvent(Object.assign(new Event('gateway-folder'),{detail}));
    return pending;
  }
  assert.equal((await reply({path:'/test/files'})).path,'/test/files');
  assert.equal((await reply({path:''})).path,'');
  await assert.rejects(reply({error:'Drive removed'}),/Drive removed/);
  console.log('PASS mobile volume selection, cancellation, errors and storage estimates');
}
test().catch(error=>{console.error(error);process.exitCode=1});
