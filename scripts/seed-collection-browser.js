const assert=require('node:assert/strict'),path=require('node:path');
if(process.argv[2]!=='--seed-offline-qa')throw Error('For a disposable collections-candidate profile only. Pass --seed-offline-qa.');
const dir=path.resolve(__dirname,'../build/review/collections-candidate/profile')+path.sep;
const {url}=require(dir+'runtime.json');
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(url)&&require(dir+'settings.json').network_disabled);
const api=async(path,body)=>{let res=await fetch(url+'/api/v1/index/'+path,body?{method:'POST',headers:{'Content-Type':'application/json','Origin':url},body:JSON.stringify(body)}:{});let data=await res.json();if(!res.ok)throw Error(path+': '+JSON.stringify(data).slice(0,400));return data};
(async()=>{
const id='qa-collection-pass',recipe=['blocks','state from 0','ingredient decoded_tx','collect transactions','ingredient decoded_tx','ledger outputs','memory totals add height value_sats','collect amounts','ingredient txid','collect ids','ingredient decoded_tx','ledger sat_ranges','collect sats','ingredient decoded_tx','ledger addresses','collect owners'].join('\n');
let entries=(await api('recipe-tracks')).recipes||[];assert(entries.every(e=>e.id===id&&e.recipe===recipe));
if(!entries.length)await api('recipe-tracks',{id,title:'Collections QA',recipe});
let entry=(await api('recipe-tracks')).recipes[0];
if(!entry.coverage?.length){
const request={in:0,out:1,consumers:[{index:id,recipe:true,armed:true}]};const plan=await api('run/plan',request);if(!plan.ready)throw Error(JSON.stringify(plan).slice(0,600));
await api('run/start',{request,plan_id:plan.plan_id});for(let i=0;i<80;i++){await new Promise(r=>setTimeout(r,150));const {run}=await api('run');if(run.state==='complete')break;if(run.state!=='running')throw Error(JSON.stringify(run).slice(0,620))}
}
entry=(await api('recipe-tracks')).recipes[0];console.log(entry.coverage,entry.kind);
assert.equal(entry.coverage[0].start_height,0);assert.equal(entry.coverage[0].end_height,1);
})().catch(e=>{console.error(e);process.exitCode=1})
