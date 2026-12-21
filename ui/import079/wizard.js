'use strict';
(()=>{
 const $=id=>document.getElementById(id);
 const create=(tag,text,cls)=>{const el=document.createElement(tag);if(text!=null)el.textContent=text;if(cls)el.className=cls;return el;};
 const fmt=n=>Number(n).toLocaleString('en-US');
 const numberLabel=(n,label)=>fmt(n)+' '+label+(n===1?'':'s');
 function size(n){
   const units=['B','KiB','MiB','GiB','TiB','PiB'];let i=0;
   while(n>=1024&&i<units.length-1){n/=1024;i++;}
   return n.toLocaleString('en-US',{maximumFractionDigits:1})+' '+units[i];
 }
 const privateLink=location.hash.slice(1);
 if(privateLink){sessionStorage.setItem('gateway.table.migrator',privateLink);history.replaceState(null,'',location.pathname);}
 const token=privateLink||sessionStorage.getItem('gateway.table.migrator');
 let generation=0,reviewID='',running=false;
 const known={'tx-locator':'Transaction locations','blocks':'Raw Blocks','headers':'Headers','txo-spender':'Transaction inputs and outputs','utxo-state':'Unspent outputs','address-state':'Address balances','address-history':'Address history','sat-state':'Sat ranges','inscriptions':'Inscriptions','inscription-tx-locator':'Reveal lookups','bitmap-development-v1':'Bitmap profiles','output-facts-v1':'Shared output facts','live.json':'Live preferences'};
 const button=name=>$(name);
 const actions=['stage','resume','compare','open'];
 function enable(working){
   running=working;
   for(const el of document.querySelectorAll('#form input,#form button,#actions button,#quit'))el.disabled=working;
   $('cancel').hidden=!working;$('cancel').disabled=false;
 }
 function state(headline,description,style=''){
   $('headline').textContent=headline;$('headline').className=style;
   $('status').textContent=description;$('error').hidden=true;$('progress').hidden=true;$('count').textContent='';
 }
 function issue(error){
   enable(false);state('Review needed','The original profile has not been changed.','problem');
   $('error').hidden=false;$('error').textContent=error.message||String(error);
 }
 function change(){
   sessionStorage.setItem('gateway.table.resume',String($('existing').checked));
   reviewID='';$('review').hidden=true;
   $('destinationHint').textContent=$('existing').checked?'Choose the import folder containing Table import.json.':'Browse chooses the parent. You can edit the suggested folder name.';
   $('dest').placeholder=$('existing').checked?'Previous import folder':'A new folder on a local drive';
   state('Ready to inspect','Review both paths before creating a copy.');
 }
 async function post(data){
   const resp=await fetch('/session',{method:'POST',headers:{'Content-Type':'application/json','X-Gateway-Import':token||''},body:JSON.stringify(data),cache:'no-store'});
   if(resp.status===403)throw Error('The private session ended. Reopen the migrator.');
   const json=await resp.json();if(!resp.ok)throw Error(json.error||'Check folder access and try again.');return json;
 }
 function paths(){
   return {source:$('source').value.trim(),destination:$('dest').value.trim(),expected:reviewID};
 }
 function summary(r){
   $('review').hidden=false;
   const done=['staged','compared'].includes(r.status);
   reviewID=r.identity;
   $('reviewTitle').textContent=done?'Your Table copy':'Review the source';$('step').textContent=done?'Step 3':'Step 2';
   const metric=(n,label)=>{const d=create('div');d.append(create('strong',n),create('span',label));return d;};
   $('totals').replaceChildren(metric(fmt(r.headers),'Checked headers'),metric(fmt(r.raw),'Retained blocks'),metric(size(r.raw_bytes),'Block bytes'));
   const ranges=r.raw_ranges||[];
   $('gaps').textContent=!ranges.length?'No retained bodies. Only available records can be imported.':
     'Raw coverage · '+ranges.slice(0,5).map(x=>x.from===x.to?fmt(x.from):fmt(x.from)+'–'+fmt(x.to)).join(', ')+(ranges.length>5?' and '+fmt(ranges.length-5)+' more ranges':'')+'. Missing blocks stay empty.';
   $('disk').textContent=done?numberLabel(r.saved.tables?.length||0,'historical table')+' · '+numberLabel(r.saved.segments?.length||0,'native field range')+'. The new profile starts offline.':
     'Estimated space '+size(r.estimate)+' · '+size(r.free||0)+' available. Actual size depends on saved columns and lookup keys.';
   $('disk').classList.toggle('warn',!done&&r.free<r.estimate);
   const row=(label,value,explain)=>{const el=create('div',null,'row');el.append(create('strong',label),create('span',value),create('p',explain));return el;};
   $('families').replaceChildren(...r.families.map(f=>row(known[f.id]||f.id,f.state==='absent'?'Absent':size(f.bytes),f.detail||f.plan)));
   $('results').hidden=!done;
   $('tables').replaceChildren(...(r.saved?.tables||[]).sort((a,b)=>a.name.localeCompare(b.name)).map(t=>row(t.name,numberLabel(t.rows,'row'),t.scope)));
   $('notes').replaceChildren(...(r.saved?.notes||r.families.filter(f=>f.state==='unmapped').map(f=>f.id+' · '+f.detail)).map(n=>create('p',n,'warn')));
   $('savedPath').hidden=!done;$('savedPath').textContent=r.profile||'';
   $('copyHint').textContent=done?'Open Table → Tables → Browse imported tables. For another comparison, first close the converted Gateway copy. Keep the old profile as your fallback.':
     'The process checks each saved block and rebuilds available fields. It can take time. No missing blocks will be downloaded.';
   for(const name of actions)button(name).hidden=true;
   if(done){$('open').hidden=$('compare').hidden=false;}
   else if($('existing').checked){$('resume').hidden=$('compare').hidden=false;}
   else $('stage').hidden=false;
 }
 async function start(action){
   if(running&&action!=='status')return;
   const ticket=++generation;
   enable(true);state('Checking folders','Using local files only.');
   try{
     const request={action,...paths()};
     let result=await post(request);
     while(ticket===generation&&result.active){
       const p=result.progress;
       state(p.step,p.detail||'Reading the saved profile.');
       $('progress').hidden=false;
       if(p.total>0){
         $('progress').max=p.total;$('progress').value=Math.min(p.done,p.total);
         $('count').textContent=fmt(p.done)+' / '+fmt(p.total);
       }else{
         $('progress').removeAttribute('value');$('count').textContent=p.done?fmt(p.done)+' checked':'';
       }
       await new Promise(resolve=>setTimeout(resolve,420));
       result=await post({action:'status'});
     }
     if(ticket!==generation)return;
     enable(false);
     if(result.error)throw Error(result.error);
     const r=result.result;
     if(!r){state('Ready to inspect','No profiles are open in the migrator.');return;}
     summary(r);
     const title={inspected:'Inspection complete',staged:'Table copy ready',compared:'Comparison passed'};
     state(title[r.status],r.status==='inspected'?'Check the inventory and disk estimate before continuing.':r.status==='compared'?'The saved data matches the reviewed source.':'All staged data passed readback. Compare again at any time.','done');
     $('review').scrollIntoView({block:'nearest'});
   }catch(e){
     if(ticket!==generation)return;
     issue(e);
     if(action==='stage'||action==='resume'){
       $('existing').checked=true;$('stage').hidden=true;$('resume').hidden=false;
       $('destinationHint').textContent='If a staging folder was created, use Resume. Choose a new destination if the source changed.';
     }
   }
 }
 for(const id of ['source','dest'])$(id).addEventListener('input',change);
 $('existing').addEventListener('change',change);
 for(const id of ['source','dest'])$(id+'Pick').onclick=async()=>{
   try{
     const result=await post({action:id==='source'?'select-source':$('existing').checked?'select-existing':'select-parent'});
     if(result.path){$(id).value=result.path;change();}
   }catch(e){issue(e);}
 };
 $('form').onsubmit=e=>{e.preventDefault();start('inspect');};
 for(const name of ['stage','resume','compare'])$(name).onclick=()=>start(name==='compare'?'verify':name);
 $('cancel').onclick=async()=>{
   try{$('cancel').disabled=true;await post({action:'cancel'});$('status').textContent='Finishing the current safe write…';}catch(e){issue(e);}
 };
 $('open').onclick=async()=>{
   try{await post({action:'open',...paths()});state('Opening Gateway','The new profile uses its own address and offline settings.');$('open').disabled=true;}catch(e){issue(e);}
 };
 $('quit').onclick=async()=>{
   try{
     await post({action:'quit'});generation++;sessionStorage.removeItem('gateway.table.migrator');sessionStorage.removeItem('gateway.table.resume');
     $('form').hidden=$('review').hidden=$('quit').hidden=true;
     document.querySelector('.folders h2').textContent='Session closed';state('Finished','You can close this tab.');
   }catch(e){issue(e);}
 };
 (async()=>{
   try{
    const meta=await post({action:'status'});
    if(meta.source){$('source').value=meta.source;$('dest').value=meta.destination||'';$('existing').checked=meta.action!=='inspect'||sessionStorage.getItem('gateway.table.resume')==='true';change();}
    if(meta.active||meta.result||meta.error)await start('status');
   }catch(e){issue(e);}
 })();
})();
