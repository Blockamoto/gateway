// The source recipe belongs to the Gateway profile, independent of browser storage.
(function(win){
  'use strict';
  if(win.GatewayFirstRecipe)return;
  let current=null,serial=0;
  function publish(value){
    current=value?Object.freeze({...value}):null;
    win.dispatchEvent(new CustomEvent('gateway-first-recipe',{detail:current}));
  }
  async function update(body){
    const ticket=++serial;
    const r=await win.fetch('/api/v1/setup',body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{});
    const info=await r.json();
    if(!r.ok)throw Error(info.error||'Could not read the Base recipe.');
    if(ticket===serial)publish(info.progress?.first_recipe);
    return current;
  }
  function load(){return update()}
  async function save(value){
    if(!value||!(value.hashes||value.headers||value.blocks))throw Error('Choose the Bitcoin data to keep in the Base recipe.');
    await update({action:'save',first_recipe:value});
    const workspace=win.document.getElementById('indexes-module')?.contentWindow;
    if(workspace){
      workspace.postMessage({type:'gateway:reload-first-recipe'},win.location.origin);
    }
    return current;
  }
  win.addEventListener('message',e=>{
    if(e.origin!==win.location.origin)return;
    if(e.source===win.parent&&e.data?.type==='gateway:reload-first-recipe'){
      load().then(detail=>win.dispatchEvent(new CustomEvent('gateway:source-saved',{detail}))).catch(()=>{});
    }
  });
  function estimate(snapshot={}){
    // Plan against the full chain even before a peer has reported its tip.
    // Rounded planning baseline, Bitcoin mainnet Dec 2026, Blockchain.com
    // blocks-size series. Never contact a third party during setup.
    const count=Math.max(978745,...[snapshot.headers?.header_count,
      snapshot.headers?.header_target_height+1,snapshot.core?.height+1].filter(Number.isSafeInteger));
    const mb=width=>'≈ '+(count*width/1e6).toFixed(1)+' MB';
    const gb=800+(count-978745)*0.0016;
    return {hashes:mb(32),headers:mb(80),blocks:'≈ '+Math.round(gb/10)*10+' GB'};
  }
  win.GatewayFirstRecipe={read:()=>current,load,save,estimate};
})(window);
