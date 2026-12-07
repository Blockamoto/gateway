'use strict';
// Read-only wording. Rendering, focus, dismissal and controls belong to index-help.js.
// Source inputs are deliberately distinct from additional retained-index requirements.
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GatewayIndexHelpContent = api;
})(typeof window === 'object' ? window : null, function () {
  const cards = {
    'group:blocks': { title:'Blocks', paragraphs:['Headers identify the selected Bitcoin chain. Raw Blocks retains verified bodies by hash. Block Hashes supplies an ordered list of block identifiers.', 'Expand the group to see each track’s saved coverage and controls.'] },
    headers: { title:'Block Headers', paragraphs:['Headers identify each Bitcoin block and link it to the previous block. Gateway checks this chain when it verifies the body of a block.', 'Use Live to control independent header synchronization. Saved headers remain available when synchronization is paused.'] },
    'block-height': { title:'Block Hashes', paragraphs:['Gateway maps Bitcoin block heights to hashes using your local chain data, starting at zero. Open a height to request its block and check the body against that hash.', 'Turn on Live for Block Headers to sync headers independently. Arm Raw Blocks to retain requested bodies.'] },
    blocks: { title:'Raw Blocks', paragraphs:['Raw Blocks keeps complete verified Bitcoin block bodies so you can reopen their transactions locally.', 'Arm this track and press Play to retain blocks in the selected interval. Live follows new blocks. The saved-body coverage and backfill cursor are shown separately.'] }
  };
  const sources = {
    headers: [{name:'Bitcoin header source',requirement:'input',why:'Supplies the headers Gateway checks to identify the selected chain.'}],
    blocks: [{name:'Verified block source',requirement:'input',why:'Supplies the complete block body. Gateway checks its hash, proof of work and transaction and applicable witness commitments before retention.'}]
  };
  function recipeCard(id, definition) {
    const title=definition.name||definition.title||id;
    const lines=String(definition.recipe||'').split(/\r?\n/).map(line=>line.trim().split(/\s+/));
    const paragraphs=[], bottles=[], streams=new Map();
    const names={tx:'transaction',block:'block',input:'input',output:'output'};
    const labels=globalThis.GatewayAlchemyFields||[];
    let path='', origin;
    for(const [op,a,b,c] of lines){
      if(op==='state' && a==='from')origin=b;
      if(op==='ingredient'){
        const field=labels.find(item=>item.id===a);
        path=field ? field.group+' · '+field.label : (a||'').replaceAll('_',' ');
      }
      if(op==='branch')path=streams.get(a)||a;
      if(!path)continue;
      if(['sum','count','min','max'].includes(op))path+=' → '+op+' by '+(names[b]||b);
      if(op==='filter')path+=' → filter '+a+' '+String(b).slice(0,32);
      if(op==='slice')path+=' → '+b+' bytes from offset '+a;
      if(op==='measure')path+=' → byte length';
      if(op==='hash256')path+=' → double SHA-256';
      if(op==='btc')path+=' → BTC';
      if(op==='collect'){
        streams.set(a,path);
        const period=({'2016':'difficulty period','210000':'halving era'})[c]||c+' blocks';
        const suffix=b==='field'?' → '+c.replaceAll('_',' '):b==='running'?' (running total)':b==='every'?' (total per '+period+')':'';
        bottles.push(a+' — '+path+suffix);
      }
    }
    if(bottles.length){
      if(origin!==undefined)paragraphs.push('Accumulates from block '+origin+'.');
      paragraphs.push(...bottles);
    }else{
      const levels=lines.map(([op])=>op).filter(op=>['blocks','transactions','inputs','outputs','witness'].includes(op));
      paragraphs.push(levels.length?'Reads '+levels.join(' → ')+'.':'Runs on each verified block in the selected range.');
      const fields=Object.keys(definition.schema||{});
      if(fields.length)paragraphs.push('Saves '+fields.join(', ')+'.');
    }
    paragraphs.push('Choose Browse saved fields on the timeline to inspect the stored rows in Alchemy.');
    return {title, paragraphs};
  }
  function get(id, definition) {
    const card=cards[id];
    if(definition?.savedRecipe)return recipeCard(id,definition);
    if(card)return {...card,paragraphs:[...card.paragraphs]};
    return (definition && {title:definition.name||id,paragraphs:[definition.theory||'Inspect this track to see its current local coverage.']});
  }
  function dependencies(id, definition) {
    const rows=(sources[id]||[]).map(row=>({...row}));
    if(definition?.savedRecipe)rows.push({name:'Verified block source',requirement:'input',why:'Supplies a block body checked against the selected header. The recipe can save its fields while Raw Blocks is off.'});
    for(const requirement of definition?.dependencies||[]){
      if(typeof requirement==='string'&&cards[requirement]) rows.push({name:cards[requirement].title,otherTrack:true,requirement:'hard',why:'Required by the track definition.'});
    }
    return {title:(get(id,definition)?.title||'Track')+' dependencies',paragraphs:[],dependencies:rows,showIndicator:rows.some(row=>row.otherTrack)};
  }
  return Object.freeze({get,dependencies});
});
