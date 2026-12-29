'use strict';
// Read-only wording. Rendering, focus, dismissal and controls belong to index-help.js.
// Source inputs are deliberately distinct from additional retained-index requirements.
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GatewayIndexHelpContent = api;
})(typeof window === 'object' ? window : null, function () {
  const cards = {
    'group:blocks': { title:'Blocks', paragraphs:['Block Headers identify blocks by height. Raw Blocks keeps their original Bitcoin bytes. Choose optional locator tracks for direct access to transactions, inputs and outputs.', 'Open Table to explore Bitcoin fields. Choose Index, then Bitcoin data to check which fields you have saved.'] },
    headers: { title:'Block Headers', paragraphs:['Headers identify each block and link it to the previous block. Gateway uses them to check block bodies.', 'Arm Block Headers for one sync. Turn on Live to follow new headers automatically. Disarming pauses sync and keeps checked headers. Raw Blocks waits for the first sync before downloading blocks.'] },
    'block-height': { title:'Block identifiers', paragraphs:['Gateway calculates each block hash from its saved header. Header coverage tells you which heights are available.', 'Open Block hash in Table to inspect the identifier at a particular height.'] },
    'locators.transactions': { title:'Transaction Locators', paragraphs:['Look up a transaction by ID, or by height and transaction number. Positions count from zero.', 'A saved position can identify a block even if you remove its bytes.'] },
    'locators.inputs': { title:'Input Locators', paragraphs:['Open an input by block height, transaction number and input number.', 'Input positions skip earlier transactions. Witness data stays in the original transaction.'] },
    'locators.outputs': { title:'Output Locators', paragraphs:['Open an output or read its amount in satoshis.', 'Choose Verify full block to check the entire stored block.'] },
    'locators.spenders': { title:'TXO Spender Index', paragraphs:['Enter a previous transaction ID and output number to find a spending input in saved ranges.', 'A missing match leaves spend status unknown.'] },
    blocks: { title:'Raw Blocks', paragraphs:['Raw Blocks keeps complete Bitcoin block bodies so you can reopen their transactions locally.', 'Arm Raw Blocks in Timeline to keep full blocks. Locator tracks save positions independently, so they can still identify a block after its local copy is removed.'] }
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
