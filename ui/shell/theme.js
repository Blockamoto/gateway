(function(){
 'use strict';
 const key='gateway-theme',fallback='observatory';let saved='',failure='',saving=false,loading=true;
 const themes=new Map([['light','Warm off-white'],['dark','Dark'],['observatory','Observatory']]);
 const valid=value=>themes.has(value);
 function local(){try{const choice=localStorage.getItem(key)||localStorage.getItem('theme');return valid(choice)?choice:''}catch{return ''}}
 function apply(value){saved=valid(value)?value:fallback;document.documentElement.dataset.theme=saved;document.documentElement.style.colorScheme=saved==='observatory'?'dark':saved;
  const favicon=document.querySelector('link[rel="icon"]');
  if(favicon)favicon.setAttribute('href',saved==='observatory'?'/shell/observatory-mark.svg':'/shell/gateway.ico');}
 function synchronize(value,cache=true){apply(value);if(cache)try{localStorage.setItem(key,saved)}catch{};for(const frame of document.querySelectorAll('iframe'))try{frame.contentWindow.postMessage({type:'gateway:theme',theme:saved},location.origin)}catch{};controls()}
 async function api(theme){const response=await fetch('/api/v1/appearance',theme===undefined?{}:{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({theme})});const value=await response.json();if(!response.ok)throw Error(value.error||'Appearance could not be saved.');if(theme!==undefined&&!valid(value.theme))throw Error('Gateway returned an invalid appearance choice.');return value}
 const legacy=local();apply(legacy||fallback);
 async function choose(theme){if(loading||saving||!valid(theme))return;saving=true;failure='';controls();try{const value=await api(theme);publish(value.theme)}catch(error){failure=error.message||String(error)}finally{saving=false;controls()}}
 // A same-origin workspace shares its shell's profile and migration. A
 // standalone page (or a frame without a Gateway shell) loads its own.
 function parentTheme(){
  try{return parent!==window&&parent.GatewayTheme}catch{return null}
 }
 // Settings can be two frames deep. Publish a confirmed profile change
 // through the shell even if the browser cannot write local storage.
 function publish(theme){
  if(!valid(theme))return;
  failure='';
  const host=parentTheme();
  if(host?.publish){apply(theme);controls();host.publish(theme)}
  else synchronize(theme);
 }
 const ready=(async()=>{
  try{
   const host=parentTheme();
   if(host?.current){
    await host.ready;
    const current=host.current();
    apply(current.theme);
    failure=current.failure;
    return;
   }
   const value=await api();
   if(valid(value.theme))synchronize(value.theme);
   else if(legacy){const migrated=await api(legacy);synchronize(migrated.theme)}
   else synchronize(valid(value.default)?value.default:fallback,false);
  }catch(error){failure='Appearance could not be loaded: '+(error.message||String(error))}
  finally{loading=false;controls()}
 })();
 window.GatewayTheme={ready,choose,publish,current:()=>({theme:saved,failure})};
 window.addEventListener('storage',event=>{if(event.key===key||event.key===null){apply(local()||fallback);controls()}});
 window.addEventListener('message',event=>{if(event.origin===location.origin&&event.source===parent&&event.data?.type==='gateway:theme'&&valid(event.data.theme)){failure='';synchronize(event.data.theme,false)}});
 function controls(){
  const form=document.getElementById('settings-form');if(!form)return;
  let select=document.getElementById('theme-select');
  if(!select){
   const panel=document.createElement('section');panel.className='panel mb';panel.id='appearance-settings';
   const label=document.createElement('label');label.htmlFor='theme-select';label.textContent='Appearance';
   select=document.createElement('select');select.id='theme-select';select.setAttribute('aria-label','Appearance');
   for(const [value,text] of themes){const option=document.createElement('option');option.value=value;option.textContent=text;select.append(option)}
   const error=document.createElement('p');error.id='theme-error';error.className='update-error';error.setAttribute('role','alert');
   select.addEventListener('change',async()=>{
    const focused=document.activeElement===select;
    await choose(select.value);
    // Disabling a pending choice drops keyboard focus in Chromium.
    // Leave the next control alone if the user moved on during the save.
    if(focused&&document.hasFocus()&&document.activeElement===document.body&&select.isConnected&&!select.disabled){
     select.focus({preventScroll:true});
    }
   });
   panel.append(label,select,error);form.before(panel);
  }
  select.value=saved;select.disabled=saving||loading;const error=document.getElementById('theme-error');if(error.textContent!==failure)error.textContent=failure;error.hidden=!failure;
 }
 document.addEventListener('DOMContentLoaded',()=>{controls();new MutationObserver(controls).observe(document.body,{childList:true,subtree:true})});
})();
