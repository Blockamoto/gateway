'use strict';
// Read-only wording. Rendering, focus, dismissal and controls belong to index-help.js.
// Source inputs are deliberately distinct from additional retained-index requirements.
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) module.exports = api;
  if (root) root.GatewayIndexHelpContent = api;
})(typeof window === 'object' ? window : null, function () {
  const cards = {
    'group:blocks': { title:'Blocks', paragraphs:['Headers identify the selected Bitcoin chain. Raw Blocks retains verified bodies by hash. Block Height maps each selected height to its block hash.', 'Expand the group to see each track’s saved coverage and controls.'] },
    headers: { title:'Headers', paragraphs:['Headers identify each Bitcoin block and link it to the previous block. Gateway checks this chain when it verifies the body of a block.', 'Use Live to control independent header synchronization. Saved headers remain available when synchronization is paused.'] },
    'block-height': { title:'Block Height', paragraphs:['Look up the block hash at a given height in the selected local header chain.', 'Coverage follows Headers automatically. A chain reorganization changes the hashes at the affected heights.'] },
    blocks: { title:'Raw Blocks', paragraphs:['Raw Blocks keeps complete verified Bitcoin block bodies so you can reopen their transactions locally.', 'Arm this track and press Play to retain blocks in the selected interval. Live follows new blocks. The saved-body coverage and backfill cursor are shown separately.'] }
  };
  const sources = {
    headers: [{name:'Bitcoin header source',requirement:'input',why:'Supplies the headers Gateway checks to identify the selected chain.'}],
    blocks: [{name:'Verified block source',requirement:'input',why:'Supplies the complete block body. Gateway checks it against the selected header before retention.'}]
  };
  function get(id, definition) {
    const card=cards[id];
    if(definition?.savedRecipe)return {title:definition.name||id,paragraphs:['Runs the saved recipe on each verified block in the selected range. Open Browse saved fields to inspect its output.', 'Arm this track and press Play to review the block range. Live follows new blocks after catch-up.']};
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
