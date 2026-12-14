'use strict';
// Read-only wording. Rendering, focus, dismissal and controls belong to index-help.js.
// Source inputs are deliberately distinct from additional retained-index requirements.
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GatewayIndexHelpContent = api;
})(typeof window === 'object' ? window : null, function () {
  const cards = {
    'group:blocks': { title:'Blocks', paragraphs:['Headers link each block to the previous one. Raw Blocks stores complete block bodies. Block Hashes lists their identifiers in height order.', 'Open Table to explore Bitcoin fields. Choose Index, then Bitcoin data to check which fields you have saved.'] },
    headers: { title:'Block Headers', paragraphs:['Headers identify each block and link it to the previous block. Gateway uses them to check block bodies.', 'Choose Resume headers in Gateway status to fetch new headers. Pausing keeps the headers already on this device.'] },
    'block-height': { title:'Block Hashes', paragraphs:['Gateway maps block heights to hashes from your local chain, starting at zero. Open a block to check its body against that hash.', 'Select Block hash in Table to inspect its formula. Choose Index, then Block hash to check a saved range.'] },
    blocks: { title:'Raw Blocks', paragraphs:['Raw Blocks keeps complete Bitcoin block bodies so you can reopen their transactions locally.', 'Choose Raw blocks in the Base recipe to keep full blocks. In Table, expand a block to see its transactions.'] }
  };
  const sources = {
    headers: [{name:'Bitcoin header source',requirement:'input',why:'Supplies the headers Gateway checks to identify the selected chain.'}],
    blocks: [{name:'Verified block source',requirement:'input',why:'Supplies the complete block body. Gateway checks its hash, proof of work and transaction and applicable witness commitments before retention.'}]
  };
  function recipeCard(id, definition) {
    const title=definition.name||definition.title||id;
    const lines=String(definition.recipe||'').split(/\r?\n/).map(line=>line.trim().split(/\s+/));
    const paragraphs=[], outputs=[], streams=new Map();
    const names={tx:'transaction',block:'block',input:'input',output:'output'};
    let path='', origin;
    for(const [op,a,b,c] of lines){
      if(op==='state' && a==='from')origin=b;
      if(op==='ingredient')path=(a||'').replaceAll('_',' ');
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
        const suffix=b==='field'&&c?' → '+c.replaceAll('_',' '):b==='running'?' (running total)':b==='every'?' (total per '+period+')':'';
        outputs.push(a+' — '+path+suffix);
      }
    }
    if(outputs.length){
      if(origin!==undefined)paragraphs.push('Accumulates from block '+origin+'.');
      paragraphs.push(...outputs);
    }else{
      const levels=lines.map(([op])=>op).filter(op=>['blocks','transactions','inputs','outputs','witness'].includes(op));
      paragraphs.push(levels.length?'Reads '+levels.join(' → ')+'.':'Reads Bitcoin data for the selected range.');
      const fields=Object.keys(definition.schema||{});
      if(fields.length)paragraphs.push('Saves '+fields.join(', ')+'.');
    }
    paragraphs.push('This recipe belongs to your Gateway profile. Its Timeline lane shows which blocks were checked, including blocks with no matches.');
    paragraphs.push('Table opens your current formulas separately. Use Index in Table to inspect saved calculations.');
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
    if(definition?.savedRecipe)rows.push({name:'Verified block source',requirement:'input',why:'Supplies the block data for this profile recipe. Saving a calculation does not, by itself, keep the whole block.'});
    for(const requirement of definition?.dependencies||[]){
      if(typeof requirement==='string'&&cards[requirement]) rows.push({name:cards[requirement].title,otherTrack:true,requirement:'hard',why:'Required by the track definition.'});
    }
    return {title:(get(id,definition)?.title||'Track')+' dependencies',paragraphs:[],dependencies:rows,showIndicator:rows.some(row=>row.otherTrack)};
  }
  return Object.freeze({get,dependencies});
});
