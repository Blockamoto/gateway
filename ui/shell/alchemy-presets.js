// Templates are ordinary drafts. Opening one never registers a recipe or starts a run.
(function(global){
  'use strict';
  // Schema metadata only. Table can still describe saved results from older versions.
  const tx={tx_index:'uint',txid:'hash256',event:'text'};
  const carrier={...tx,output_index:'uint',carrier:'text',payload:'bytes'};
  const balance={...tx,height:'uint',ticker:'text',inscription_id:'text',amount:'text',script_pubkey:'bytes',address:'text'};
  const colourKinds={...tx,outpoint:'text',offset:'uint',length:'uint',source_outpoint:'text',source_offset:'uint',
    origin_outpoint:'text',origin_offset:'uint',label:'text',location:'text'};
  const orderedColourKinds={...colourKinds,source_step:'int',origin_step:'int'};
  const allocationKinds={event:'text',total:'uint',destination:'uint',source_offset:'uint',offset:'uint',length:'uint',source_step:'int'};
  const operations={};
  function register(step,title,kinds){
    operations[step.split(' ')[1]]={step,title,kinds};
  }
  register('resolve counterparty','Counterparty',
    {...carrier,message_id:'uint',asset:'text',quantity:'text',description:'text'});
  register('resolve stamps','Bitcoin Stamps',
    {...carrier,asset:'text',content_type:'text',content:'bytes',protocol:'text'});
  register('resolve runes','Runes',
    {...carrier,rune_id:'text',rune:'text',amount:'text',destination:'uint',symbol:'text',divisibility:'uint',flaw:'text',details:'text'});
  register('resolve omni','Omni Layer',
    {...carrier,version:'uint',message_id:'uint',property_id:'uint',amount:'uint'});
  register('resolve references','BRC-420 mint candidates',
    {...tx,source_id:'text',content_type:'text',input_index:'uint',script_offset:'uint'});
  register('track inscriptions','Inscription numbers',
    {...tx,height:'uint',input_index:'uint',inscription_id:'text',inscription_number:'int',sequence_number:'uint',
      curse:'text',cursed:'bool',vindicated:'bool',reinscription:'bool',unbound:'bool',outpoint:'text',offset:'uint',
      location:'text',content_type:'text',body_length:'uint',body:'bytes'});
  register('track prevouts','Previous output lookup',
    {...tx,input_index:'uint',previous_txid:'hash256',previous_vout:'uint',previous_height:'uint',value_sats:'uint',script_pubkey:'bytes',outpoint:'text'});
  register('track brc20_events','BRC-20 activity',
    {...balance,recipient_script:'bytes',recipient:'text',outpoint:'text',max_supply:'text',mint_limit:'text',decimals:'uint'});
  register('track brc20_balances','BRC-20 balance changes',
    {...balance,available:'text',reserved:'text',total:'text'});
  // Keep decoded leaves in wire order. Each vial takes its own level from
  // the catalogue, even when Collect starts on an entire transaction.
  const header=['header_version','previous_hash','merkle_root','timestamp','bits','nonce'];
  const witness=['witness_data_length','witness_item'];
  const input=['prev_txid','prev_vout','input_script_length','script_sig','sequence','witness_count',...witness];
  const output=['value_sats','output_script_length','script_pubkey'];
  const transaction=['tx_version','marker','flag','input_count',...input,'output_count',...output,'locktime'];
  const block=[...header,'transaction_count',...transaction];
  const leaves=new Map([
    ['decoded_header',header],['decoded_tx',transaction],['decoded_input',input],['decoded_output',output],
    ['decoded_witness',witness],['stored_block',block],['decoded_block',block],
    ['derived_block',['block_hash','block_size','block_weight','height','difficulty_period','halving_era','subsidy_sats']]
  ]);
  for(const parent of ['input','output','witness']){
    leaves.set('decoded_'+parent+'_script',['opcode','push','token_error','token_bytes'].map(k=>parent+'_'+k));
  }
  const structureFields={has_body:'bool',pair_tag:'hex',pair_value:'hex'};
  const diagnostics={trace_truncated:'bool',diagnostic:'text',trace_offset:'number',trace_opcode:'number',
    trace_role:'text',trace_length:'number',trace_preview:'hex'};
  function collectFields(ingredient,kinds,structure=false,includeDiagnostics=false){
    if(kinds){
      const result={...kinds};
      if(structure){
        for(const [key,type] of Object.entries(includeDiagnostics?{...structureFields,...diagnostics}:structureFields)){
          if(!Object.hasOwn(result,key))result[key]=type;
        }
      }
      return result;
    }
    return Object.fromEntries((leaves.get(ingredient)||[]).map(key=>{
      const field=global.GatewayAlchemyFields.find(f=>f.id===key);
      if(!field)throw Error('Unknown collection field '+key);
      return [key,field.type];
    }));
  }
  function collectLevel(ingredient,key,fallback){
    return leaves.get(ingredient)?.includes(key)?global.GatewayAlchemyFields.find(f=>f.id===key)?.level||fallback:fallback;
  }
  function collectLines(name,fields,used=[]){
    const names=new Set(used);
    return Object.keys(fields).map(key=>{
      const base=leaves.get(name)?.includes(key)||key.length>=47?key:name.slice(0,47-key.length)+'_'+key;
      let id=base.slice(0,48);
      for(let n=2;names.has(id);n++){
        const suffix='_'+n;
        id=base.slice(0,48-suffix.length)+suffix;
      }
      names.add(id);
      return 'collect '+id+' field '+key;
    });
  }
  function templates(){
    const all=[];
    function add(group,title,description,steps){
      all.push({group,title,description,recipe:'blocks\n'+steps.join('\n')});
    }
    function fields(group,title,description,...keys){
      add(group,title,description,keys.flatMap(key=>{
        const projections=collectLines(key,collectFields(key));
        return ['ingredient '+key,...(projections.length?projections:['collect '+key])];
      }));
    }
    fields('Blocks','Block headers','Keep the six fields in each header.','decoded_header');
    fields('Blocks','Raw blocks','Keep every byte, including scripts and witness data.','raw_block');
    fields('Blocks','Block height and hash','Link each chain position to its block hash.','height','block_hash');
    fields('Blocks','Fields','Keep each header, transaction, input, output and witness field at its original position.',
      'decoded_header','transaction_count','decoded_tx');
    fields('Transactions','Transaction locator','Find transaction IDs and their positions in a block.','txid');
    fields('Transactions','Output spender links','Read the previous transaction and output number at each input.','prev_txid','prev_vout');
    fields('Transactions','Output values','Keep amounts in satoshis at their output positions.','value_sats');
    fields('Transactions','Output scripts','Keep the exact locking script for each output.','script_pubkey');
    const protocols=global.GatewayAlchemyProtocols?.presets||[];
    for(const item of protocols)all.push({...item,group:'Inscriptions & Bitmap'});
    const full=protocols.find(p=>p.title==='Inscriptions');
    if(full)all.push({group:'Inscriptions & Bitmap',title:'Inscription positions',description:'Keep the script byte offset of each match without its content.',
      recipe:[...full.steps,'field script_offset','collect inscription_positions'].join('\n')});
    for(const draft of global.GatewayAlchemyProtocols?.messages()||[])all.push({group:'Inscriptions & Bitmap',...draft});
    if(global.GatewayAlchemyProtocols?.referenceRecipe){
      add('Protocols','BRC-420 mint candidates','Find recursive content references. Ownership, deployment, MIME and royalty checks are still required.',
        global.GatewayAlchemyProtocols.referenceRecipe());
    }
    add('Transactions','Counter ranges','Try blocks 0 to 2. One counter stops after Genesis. The other starts at block 1 and continues.',[
      'state from 0','ingredient txid','between 0 0','sequence down','collect genesis_only',
      'ingredient txid','between 1 *','sequence up','collect after_genesis']);
    add('Examples','Distribute a count','Try block 6. Use the height as a count of six units. Fill two destinations with two and three units and inspect the remaining unit.',
      ['ingredient height','allocate 2,3 first first last',...collectLines('distribution',allocationKinds)]);
    // Compose the index from the same editable paths as each smaller draft.
    // A shared state origin belongs at the top. Height gates stay on their branch.
    function family(title,description,...names){
      const variants=names.map(name=>all.find(t=>t.title===name));
      if(variants.some(item=>!item))return; // Protocol readers can be absent in an embedded editor.
      const steps=[],origins=new Set();
      for(const item of variants){
        const [, ...path]=item.recipe.split('\n');
        if(path[0].startsWith('state from '))origins.add(path.shift());
        steps.push(...path);
      }
      if(origins.size>1)throw Error('Incompatible history requirements for '+title);
      for(const item of variants)item.parentTitle=title;
      add('Protocols',title,description,[...origins,...steps]);
    }
    family('BRC-420 index',
      'Collect deployments and recursive references separately. Mint candidates still require ownership, license and royalty checks.',
      'BRC-420 deployments','BRC-420 mint candidates');
    family('BRC 2.0 index',
      'Collect programmable messages and withdrawal requests separately. Execution and balances are unchecked.',
      'BRC 2.0 messages','BRC 2.0 withdrawals');
    return all;
  }
  const reasons={
    unrecognized_even_field:'Unknown even tag',duplicate_field:'Repeated tag',incomplete_field:'Missing tag value',
    not_in_first_input:'Later input',not_at_offset_zero:'Later match in this input',pointer:'Position tag present',
    pushnum:'Number opcode',stutter:'Repeated empty push',reinscription:'Previously marked position'
  };
  const neutral={inscription_id:'position_id',inscription_number:'number',curse:'reason',cursed:'flagged',
    vindicated:'accepted_after_cutoff',reinscription:'repeated'};
  const defaults=()=>({marker:'',pointer_tag:'02',media_tag:'01',start:0,cutoff:0,flags:[],
    regular:'up',flagged:'down',sequence:'up',names:{...neutral}});
  const manualKeys=['number_from','regular_first','flagged_first','sequence_first'];
  const counterKeys=['regular','flagged','sequence'];
  function defaultFirst(direction){return direction==='up'?'0':'-1'}
  function validateRules(c){
    if(!c||Object.keys(c).some(k=>!Object.hasOwn(defaults(),k)&&!manualKeys.includes(k)&&k!=='parent_tag'))throw Error('Unknown position option.');
    for(const k of ['marker','pointer_tag','media_tag']){
      if(typeof c[k]!=='string'||!/^(?:[a-f0-9]{2})+$/.test(c[k])||c[k].length>(k==='marker'?1040:64))
        throw Error('Enter complete hex bytes for the marker and tags.');
    }
    if(Object.hasOwn(c,'parent_tag')&&(typeof c.parent_tag!=='string'||!/^(?:[a-f0-9]{2}){1,32}$/.test(c.parent_tag)||[c.pointer_tag,c.media_tag].includes(c.parent_tag)))
      throw Error('Use a distinct parent tag of 1 to 32 complete hex bytes.');
    if(c.pointer_tag===c.media_tag)throw Error('Use different tags for the position and media type.');
    for(const k of ['start','cutoff'])if(!Number.isSafeInteger(c[k])||c[k]<0||c[k]>2147483647)throw Error('Enter whole block heights from zero.');
    for(const k of ['regular','flagged','sequence'])if(!['up','down'].includes(c[k]))throw Error('Choose the counter directions.');
    if(Object.hasOwn(c,'number_from')&&(!Number.isInteger(c.number_from)||c.number_from<0||c.number_from>2147483647))
      throw Error('Enter a whole block height for the numbering start.');
    const first={};
    for(const k of counterKeys){
      const raw=Object.hasOwn(c,k+'_first')?c[k+'_first']:defaultFirst(c[k]);
      if(typeof raw!=='string'||!/^(0|-?[1-9][0-9]{0,18})$/.test(raw)||BigInt(raw)<-(1n<<63n)||BigInt(raw)>=(1n<<63n))
        throw Error('First numbers must be whole signed 64-bit values.');
      first[k]=BigInt(raw);
    }
    if(c.regular===c.flagged&&first.regular!==first.flagged)throw Error('Counters with the same direction share one first number.');
    if(c.regular!==c.flagged&&(c.regular==='up'?first.regular<=first.flagged:first.regular>=first.flagged))
      throw Error('Start the descending counter below the ascending counter so the numbers cannot overlap.');
    if(!Array.isArray(c.flags)||new Set(c.flags).size!==c.flags.length||c.flags.some(k=>typeof k!=='string'||!Object.hasOwn(reasons,k)))throw Error('Choose each check only once.');
    if(!c.names||typeof c.names!=='object'||Array.isArray(c.names)||Object.keys(c.names).some(k=>!Object.hasOwn(neutral,k)||c.names[k]!==neutral[k]))throw Error('Invalid position labels.');
    return c;
  }
  function decode(token){
    if(!/^[a-zA-Z0-9_-]{1,4096}$/.test(token))throw Error('Invalid position rules.');
    return validateRules(JSON.parse(atob(token.replaceAll('-','+').replaceAll('_','/'))));
  }
  const kinds={...operations.inscriptions.kinds,sequence_number:'int'};
  const parentKinds={claimed_parent_id:'text',claimed_parents:'text',verified_parents:'text',parent_verified:'bool',parent_id:'text',invalid_parent_count:'uint'};
  const positionFields=c=>Object.fromEntries(Object.entries(c.parent_tag?{...kinds,...parentKinds}:kinds).map(([key,v])=>[c.names[key]||key,v]));
  global.GatewayAlchemyPresets={templates,allocationKinds,collectFields,collectLevel,collectLines};
  global.GatewayAlchemyLegacy={operations,colourKinds,orderedColourKinds,decode,fields:positionFields};
})(window);
