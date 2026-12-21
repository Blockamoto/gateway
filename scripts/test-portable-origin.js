'use strict';
// Run from a separate extracted RC6 payload. Always copy the clean program
// files, never copy a profile. Bind only to loopback with networking off.
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),cp=require('node:child_process'),net=require('node:net');
const assert=require('node:assert/strict');
const root=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-portable-origin-'));
const processes=new Set(),pause=ms=>new Promise(r=>setTimeout(r,ms));
let server;
function prepare(label){
 const folder=path.join(root,label),data=path.join(folder,'Gateway Data');
 fs.mkdirSync(data,{recursive:true});
 for(const file of ['portable.marker','GatewayClient.exe','COMPATIBILITY.json'])
   fs.copyFileSync(path.join(process.argv[2],file),path.join(folder,file));
 fs.writeFileSync(path.join(data,'settings.json'),JSON.stringify({onboarded:true,headers_paused:true,network_disabled:true,core_disabled:true,core_mount_disabled:true,serve_data:false,lan_discovery:false}));
 fs.writeFileSync(path.join(data,'setup.json'),JSON.stringify({schema:2,completed:true,stage:6}));
 return {folder,data};
}
async function start(profile,extra=[],blocked=false){
 const {folder,data}=profile;
 const p=cp.spawn(path.join(folder,'GatewayClient.exe'),['-no-open','-no-tray','-gateway-listen','127.0.0.1:0',...extra],{cwd:folder,windowsHide:true});
 processes.add(p);
 let err='';p.stderr.on('data',buf=>err+=buf);
 const exited=new Promise(resolve=>p.once('close',code=>{processes.delete(p);resolve(code)}));
 for(let i=0;i<200;i++){
  await pause(100);
  if(p.exitCode!==null){
    assert(blocked,err);assert.notEqual(await exited,0);
    assert.match(err,/saved browser address/);return;
  }
  let rt;
  try{rt=JSON.parse(fs.readFileSync(path.join(data,'runtime.json')))}catch{continue}
  if(rt.pid!==p.pid)continue;
  assert(!blocked);assert.equal(new URL(rt.url).hostname,'127.0.0.1');
  const network=await fetch(rt.url+'/api/v1/network').then(r=>r.json());
  assert(!network.enabled&&!network.core_enabled&&!network.core_mount_enabled);
  assert.equal(path.resolve(network.data_directory),path.resolve(data));
  return {url:rt.url,stop:async()=>{
   const res=await fetch(rt.url+'/api/v1/runtime/quit',{method:'POST',headers:{'Content-Type':'application/json','X-Gateway-Token':rt.token},body:'{}'});
   assert(res.ok);assert.equal(await exited,0);
  }};
 }
 throw Error('Portable process failed to report its origin');
}
(async()=>{
 const a=prepare('first'),b=prepare('second');
 const alpha=await start(a),beta=await start(b);
 assert.notEqual(alpha.url,beta.url);
 await alpha.stop();
 const addr=new URL(alpha.url);
 const marker=()=>fs.readFileSync(path.join(a.data,'browser-origin.json'),'utf8');
 const before=marker();
 server=net.createServer(socket=>socket.destroy());
 await new Promise((ok,fail)=>server.once('error',fail).listen(Number(addr.port),addr.hostname,ok));
 await start(a,[],true);assert.equal(marker(),before);
 const explicit=await start(a,['-http','127.0.0.1:0']);
 assert.notEqual(explicit.url,alpha.url);assert.equal(marker(),before);await explicit.stop();
 await new Promise(resolve=>server.close(resolve));server=null;
 const restarted=await start(a);assert.equal(restarted.url,alpha.url);
 await restarted.stop();await beta.stop();
 console.log('PASS two portable profiles, independent default origins, conflict diagnostic, explicit override and default restart');
})().catch(e=>{console.error(e);process.exitCode=1}).finally(async()=>{
 server?.close();
 for(const p of processes)if(p.exitCode===null)p.kill();
 fs.rmSync(root,{recursive:true,force:true,maxRetries:5});
});
