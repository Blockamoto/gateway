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
    return info;
  }
  async function load(){await update();return current}
  async function save(value,activate=false,revision){
    if(!value||!(value.hashes||value.headers||value.blocks))throw Error('Choose the Bitcoin data to keep in the Base recipe.');
    const info=await update({action:'save',first_recipe:value,revision,...(activate?{activate:true}:{})});
    const workspace=win.document.getElementById('indexes-module')?.contentWindow;
    if(workspace){
      workspace.postMessage({type:'gateway:reload-first-recipe'},win.location.origin);
    }
    return info;
  }
  win.addEventListener('message',e=>{
    if(e.origin!==win.location.origin)return;
    if(e.source===win.parent&&e.data?.type==='gateway:reload-first-recipe'){
      load().then(detail=>win.dispatchEvent(new CustomEvent('gateway:source-saved',{detail}))).catch(()=>{});
    }
  });
  function requirements(snapshot={}){
    // Plan against the full chain even before a peer has reported its tip.
    // Rounded planning baseline, Bitcoin mainnet Dec 2026, Blockchain.com
    // blocks-size series. Never contact a third party during setup.
    const count=Math.max(978745,...[snapshot.headers?.header_count,
      snapshot.headers?.header_target_height+1,snapshot.core?.height+1].filter(Number.isSafeInteger));

    const gb=800+(count-978745)*0.0016;
    return {hashes:count*32,headers:count*80,blocks:gb*1e9};
  }
  function estimate(snapshot){
    const sizes=requirements(snapshot);
    const mb=bytes=>'≈ '+(bytes/1e6).toFixed(1)+' MB';
    return {hashes:mb(sizes.hashes),headers:mb(sizes.headers),blocks:'≈ '+Math.round(sizes.blocks/1e10)*10+' GB'};
  }
  function storage(info,full){
    const bytes=info.index_free_bytes;
    if(!Number.isFinite(bytes)||bytes<0)return 'Index folder space unavailable. Check the drive before indexing.';
    const gb=bytes/1e9;
    const free=gb>=1?gb.toFixed(1)+' GB':Math.floor(bytes/1e6)+' MB';
    const sizes=requirements(info);
    const minimum=full?sizes.blocks:sizes.headers;
    return free+' free in the index folder. '+(bytes<minimum?'Insufficient space for the full range. Choose a shorter run or another drive.':'Allow extra space for indexes.');
  }
  function chooseVolume(){
    return new Promise((resolve,reject)=>{
      function done(event){
        const {path,error}=event.detail;
        if(error)reject(Error(error));else resolve({path});
      }
      win.top.addEventListener('gateway-folder',done,{once:true});
      try{
        if(!win.GatewayAndroid?.chooseVolume())throw Error('Android folder picker unavailable or already open.');
      }catch(error){win.top.removeEventListener('gateway-folder',done);reject(error)}
    });
  }
  win.GatewayFirstRecipe={read:()=>current,load,save,estimate,storage,chooseVolume};
})(window);
