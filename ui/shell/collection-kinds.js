// Display only. Derive the vessel from the result path, never from its
// user-supplied name or the mere presence of a stateful step in a recipe.
(function(global){
  'use strict';
  const labels={records:'Records',aggregates:'Aggregates',state:'State'};
  const normalize=k=>Object.hasOwn(labels,k)?k:'records';
  function fromPath(path,suffix=''){
    if(!Array.isArray(path)||!path.length)return 'records';
    if((suffix&&!suffix.startsWith('field '))||path.some(step=>/^(?:(?:sum|min|max|count) by |range )/.test(step)))return 'aggregates';
    path=global.GatewayAlchemy?.ledgerPath?.(path)??path;
    if(path.length===2&&path[0]==='decoded_tx'&&
       /^(?:ledger (?:utxo|addresses|sat_ranges(?:(?: (?:first|last)){3})?)|track brc20_balances)$/.test(path[1]))return 'state';
    return 'records';
  }
  // Table may ask for several bottles of the same saved recipe at once.
  let last,byName;
  function kind(text,name){
    if(!text||typeof text!=='string'||!global.GatewayAlchemy?.parse)return 'records';
    if(text!==last){
      try{
        const {bottles}=(global.GatewayAlchemy.inspect || global.GatewayAlchemy.parse)(text);
        byName=new Map(bottles.map(b=>[b.name,fromPath(b.path,b.suffix)]));
        last=text;
      }catch{return 'records'}
    }
    return byName.get(name)||'records';
  }
  const outlines={
    records:'M8 3h8M9 3v4l-3 3v9q0 2 2 2h8q2 0 2-2v-9l-3-3V3M6 12h12M6 17h12',
    aggregates:'M8 3h8M9 3v16h6V3M6 21h12M12 7h3m-2 4h2m-3 4h3',
    state:'M8 3h8M9 3v5a7 7 0 1 0 6 0V3M5 14q3-2 7 0t7 0'
  };
  function icon(k){
    return '<svg class="collection-kind-icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="'+outlines[normalize(k)]+'"/></svg>';
  }
  global.GatewayCollectionKinds={kind,fromPath,icon,label:k=>labels[normalize(k)]};
})(window);
