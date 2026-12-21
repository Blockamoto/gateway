'use strict';
// One immutable child calculation, one selectable lane per output column.
// Persist column names separately from the calculation fingerprint so that
// an edit invalidates coverage without losing a user's tab or layout.
(function(host){
  // Keep browser definitions isolated even if the OS later reuses a port
  // from a closed profile. Preserve the original keys on named origins.
  const profile=host.document?.querySelector('meta[name="gateway-table-profile"]')?.content;
  const namespace=host.location?.hostname==='127.0.0.1'&&/^[0-9a-f]{32}$/.test(profile)?'.'+profile:'';
  const fold=s=>encodeURIComponent(s.normalize('NFC').toLowerCase());
  const group=t=>'child:'+fold(t.name);
  const id=(t,f)=>group(t)+':'+fold(f.name);
  const books=()=>host.GatewayTableChildren?.books?.()||[];
  const revision=()=>JSON.stringify(books().map(b=>[b.data.recipe.child.name,b.data.fingerprint]));
  // Projection is part of the receipt identity. Build only from the locally
  // validated editor book, never execute helper text obtained from storage.
  const cache=new WeakMap();
  function project(book,names){
    const selected=new Set(names);
    const project=book.fields.map(f=>f.name).filter(name=>selected.has(name));
    if(!project.length||project.length!==names.length)throw Error('Check the selected child fields.');
    const key=JSON.stringify(project);
    let entries=cache.get(book);
    if(!entries){entries=new Map();cache.set(book,entries);}
    if(!entries.has(key)){
      if(entries.size>=256)entries.delete(entries.keys().next().value);
      entries.set(key,host.GatewayExpressions.childBook({...book.data.recipe.child,project},book.columns,book.config.external));
    }
    return entries.get(key);
  }
  function matches(item,field){
    const child=item?.definition?.recipe?.recipe?.child;
    if(!child||child.name!==field.child.name)return false;
    const names=child.project;
    if(names!==undefined&&(!Array.isArray(names)||!names.includes(field.name)))return false;
    try{
      const book=names?project(field.childBook,names):field.childBook;
      return host.GatewayTableTrackJobs.matchesRecipe(item,book);
    }catch{return false;}
  }
  function catalogue(){
    return books().flatMap(book=>{
      const child=book.data.recipe.child;
      return book.fields.map(f=>({...f,child,childBook:book,
        group:group(child),id:id(child,f),formula:true,
        fingerprint:book.data.fingerprint}));
    });
  }
  host.GatewayChildTracks={catalogue,revision,group,project,matches,namespace};
})(typeof window==='undefined'?globalThis:window);
