// Templates are ordinary drafts. Opening one never registers a recipe or starts a run.
(function(global){
  'use strict';
  // Keep these schemas in sync with the engine. Every operation yields an
  // ordinary record, usable with field projections, predicates and tallies.
  const tx={tx_index:'uint',txid:'hash256',event:'text'};
  const carrier={...tx,output_index:'uint',carrier:'text',payload:'bytes'};
  const balance={...tx,height:'uint',ticker:'text',inscription_id:'text',amount:'text',script_pubkey:'bytes',address:'text'};
  const colourKinds={...tx,outpoint:'text',offset:'uint',length:'uint',source_outpoint:'text',source_offset:'uint',
    origin_outpoint:'text',origin_offset:'uint',label:'text',location:'text'};
  const orderedColourKinds={...colourKinds,source_step:'int',origin_step:'int'};
  const allocationKinds={event:'text',total:'uint',destination:'uint',source_offset:'uint',offset:'uint',length:'uint',source_step:'int'};
  const operations={};
  function register(step,title,description,kinds){
    operations[step.split(' ')[1]]={step,title,description,kinds};
  }
  register('resolve counterparty','Counterparty','Read supported Counterparty carriers and message fields. Ledger validity is unchecked.',
    {...carrier,message_id:'uint',asset:'text',quantity:'text',description:'text'});
  register('resolve stamps','Bitcoin Stamps','Identify stamp candidates and recover their embedded payloads. No ownership or numbering claims.',
    {...carrier,asset:'text',content_type:'text',content:'bytes',protocol:'text'});
  register('resolve runes','Runes','Read runestone messages, edicts and flaws. Token balances require a separate history.',
    {...carrier,rune_id:'text',rune:'text',amount:'text',destination:'uint',symbol:'text',divisibility:'uint',flaw:'text',details:'text'});
  register('resolve omni','Omni Layer','Read Class C payloads and Simple Send amounts in base units. No balance validation.',
    {...carrier,version:'uint',message_id:'uint',property_id:'uint',amount:'uint'});
  register('resolve references','BRC-420 mint candidates','Find exact recursive content references. Ownership, deployment, MIME and royalty checks are still required.',
    {...tx,source_id:'text',content_type:'text',input_index:'uint',script_offset:'uint'});
  register('track inscriptions','Inscription numbers','Experimental Ord numbering from Genesis. Follow occupied output positions, curse rules and first locations without a full sat index.',
    {...tx,height:'uint',input_index:'uint',inscription_id:'text',inscription_number:'int',sequence_number:'uint',
      curse:'text',cursed:'bool',vindicated:'bool',reinscription:'bool',unbound:'bool',outpoint:'text',offset:'uint',
      location:'text',content_type:'text',body_length:'uint',body:'bytes'});
  register('track prevouts','Previous output lookup','Match each spending input to its funding output and amount from Genesis.',
    {...tx,input_index:'uint',previous_txid:'hash256',previous_vout:'uint',previous_height:'uint',value_sats:'uint',script_pubkey:'bytes',outpoint:'text'});
  register('track brc20_events','BRC-20 activity','Experimental classic four-byte tickers. Follow deployments, mints, reservations and spends from Genesis.',
    {...balance,recipient_script:'bytes',recipient:'text',outpoint:'text',max_supply:'text',mint_limit:'text',decimals:'uint'});
  register('track brc20_balances','BRC-20 balance changes','Experimental classic four-byte tickers. Show available, reserved and total amounts for changed accounts from Genesis.',
    {...balance,available:'text',reserved:'text',total:'text'});
  function templates(ledgers,trackingPaths){
    const all=[];
    function add(group,title,description,steps){
      all.push({group,title,description,recipe:'blocks\n'+steps.join('\n')});
    }
    function fields(group,title,description,...keys){
      add(group,title,description,keys.flatMap(key=>['ingredient '+key,'collect '+key]));
    }
    fields('Blocks','Block headers','Keep the six fields in each header.','decoded_header');
    fields('Blocks','Raw blocks','Keep every byte, including scripts and witness data.','raw_block');
    fields('Blocks','Block height and hash','Link each chain position to its block hash.','height','block_hash');
    fields('Blocks','Fields','Collect the header, transaction count and transactions in three separate vials.',
      'decoded_header','transaction_count','decoded_tx');
    fields('Transactions','Transaction locator','Find transaction IDs and their positions in a block.','txid');
    fields('Transactions','Output spender links','Read the previous transaction and output number at each input.','prev_txid','prev_vout');
    fields('Transactions','Output values','Keep amounts in satoshis at their output positions.','value_sats');
    fields('Transactions','Output scripts','Keep the exact locking script for each output.','script_pubkey');
    for(const [mode,[title,description]] of Object.entries(ledgers)){
      const group=mode.includes('sat')?'Sats':mode.includes('address')?'Addresses':'Transactions';
      const input=mode==='spends';
      const steps=input?['inputs']:mode==='outputs'?['creation_status']:trackingPaths[mode].slice(1);
      add(group,title,description+'. From Genesis.',['state from 0',input?'ingredient decoded_input':'ingredient decoded_output',
        ...steps.map(step=>step==='assign_ranges'?step+' first first last':step),'collect '+mode]);
    }
    const protocols=global.GatewayAlchemyProtocols?.presets||[];
    for(const item of protocols){
      const draft={...item,group:'Inscriptions & Bitmap'};
      if(item.title==='Inscriptions')draft.recipe=item.recipe.replace('\ncollect inscriptions','\nsince 767430\ncollect inscriptions');
      if(item.title==='Bitmap parcel candidates')draft.recipe=item.recipe.replace('\ncollect parcel_candidates','\nsince 792435\ncollect parcel_candidates');
      all.push(draft);
    }
    const full=all.find(p=>p.title==='Inscriptions');
    if(full)all.push({group:'Inscriptions & Bitmap',title:'Inscription positions',description:'Keep the script byte offset of each match without its content.',
      recipe:full.recipe.replace(/collect inscriptions$/,'field script_offset\ncollect inscription_positions')});
    for(const draft of global.GatewayAlchemyProtocols?.messages()||[])all.push({group:'Inscriptions & Bitmap',...draft});
    const numbered='number_positions '+encode(numbering);
    for(const [key,{step,title,description}] of Object.entries(operations)){
      // Saved readers keep their schema. New drafts expose the body match.
      if(key==='references'&&global.GatewayAlchemyProtocols?.referenceRecipe){
        add('Protocols',title,description,global.GatewayAlchemyProtocols.referenceRecipe());
        continue;
      }
      const state=step.startsWith('track ')?['state from 0']:[];
      add(key==='prevouts'?'Transactions':key==='inscriptions'?'Inscriptions & Bitmap':'Protocols',title,description,[...state,'ingredient decoded_tx',key==='inscriptions'?numbered:step,'collect '+key]);
    }
    add('Inscriptions & Bitmap','Jubilee split','Separate pre-Jubilee and Jubilee reveals at block 824,544. Both outputs share one numbering history from Genesis.',[
      'state from 0','ingredient decoded_tx',numbered,'between 0 824543','collect before_jubilee',
      'ingredient decoded_tx',numbered,'between 824544 *','collect from_jubilee']);
    add('Transactions','Counter ranges','Try blocks 0 to 2. One counter stops after Genesis. The other starts at block 1 and continues.',[
      'state from 0','ingredient txid','between 0 0','sequence down','collect genesis_only',
      'ingredient txid','between 1 *','sequence up','collect after_genesis']);
    const seed='mark 0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098 0 0 ';
    add('Sats','Mark an output','Try block 1. Mark the entire first miner output or edit the starting offset and length in sats.',
      ['ingredient decoded_tx',seed+'* blue','collect marked_output']);
    add('Sats','Coloured coins','Try blocks 0 to 1. Mark the first 1,000 sats of the block 1 payout. Follow fragments in input order, including fees. Requires spend history from Genesis.',
      ['state from 0','ingredient decoded_tx',seed+'1000 blue','propagate','collect coloured_coins']);
    add('Examples','Distribute a count','Try block 6. Use the height as a count of six units. Fill two destinations with two and three units and inspect the remaining unit.',
      ['ingredient height','allocate 2,3 first first last','collect distribution']);
    add('Sats','Custom coloured coins','Try blocks 0 to 1 to see the seed. On later spends reserve fees from the beginning, then distribute remaining units in reverse. This is a custom rule.',
      ['state from 0','ingredient decoded_tx',seed+'1000 amber','propagate last first first','collect custom_colours']);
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
    family('BRC-20 index',
      'Experimental classic four-byte tickers. Keep candidate messages, tracked activity and balance changes in separate vials. Requires spend history from Genesis.',
      'BRC-20 messages','BRC-20 activity','BRC-20 balance changes');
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
  const numbering={...defaults(),marker:'6f7264',start:767430,cutoff:824544,flags:Object.keys(reasons),names:{}};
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
  const encode=c=>btoa(JSON.stringify(validateRules(c))).replaceAll('+','-').replaceAll('/','_').replace(/=+$/,'');
  function decode(token){
    if(!/^[a-zA-Z0-9_-]{1,4096}$/.test(token))throw Error('Invalid position rules.');
    return validateRules(JSON.parse(atob(token.replaceAll('-','+').replaceAll('_','/'))));
  }
  const kinds={...operations.inscriptions.kinds,sequence_number:'int'};
  const parentKinds={claimed_parent_id:'text',claimed_parents:'text',verified_parents:'text',parent_verified:'bool',parent_id:'text',invalid_parent_count:'uint'};
  const positionFields=c=>Object.fromEntries(Object.entries(c.parent_tag?{...kinds,...parentKinds}:kinds).map(([key,v])=>[c.names[key]||key,v]));
  function renderRules(box,c){
    box.replaceChildren();
    box.dataset.names=JSON.stringify(c.names);
    const make=(parent,tag,text,cls)=>{
      const el=document.createElement(tag);if(cls)el.className=cls;if(text)el.textContent=text;parent.append(el);return el;
    };
    function row(title){
      const section=make(box,'section');make(section,'h3',title);
      return make(section,'div','','al-row');
    }
    function field(group,key,title,type='text'){
      const el=make(make(group,'label',title),type==='direction'?'select':'input');
      el.id='al-position-'+key;
      if(type==='direction'){
        for(const [n,label] of [['up','Count up'],['down','Count down']])make(el,'option',label).value=n;
      }else{
        el.type=type;
        if(type==='number'){el.min=0;el.max=2147483647;el.step=1}
      }
      el.value=c[key]??'';return el;
    }
    make(box,'small','Follow marked positions through Bitcoin spends from Genesis. Matches come from an empty push, OP_IF, your marker, tag pairs and a body ending at OP_ENDIF.');
    const labels=make(row('Field names'),'select');
    labels.id='al-position-names';
    labels.setAttribute('aria-label','Field names');
    const count=Object.keys(c.names).length;
    const current=count===0?'inscription':count===Object.keys(neutral).length?'position':'custom';
    for(const [key,title] of [['position','Position ID and number'],['inscription','Inscription ID and inscription number'],['custom','Keep saved field names']]){
      if(key==='custom'&&current!=='custom')continue;
      const option=make(labels,'option',title);option.value=key;option.selected=key===current;
    }
    labels.onchange=()=>{box.dataset.names=JSON.stringify(labels.value===current?c.names:labels.value==='position'?neutral:{})};
    const source=row('Match witness data');
    const marker=field(source,'marker','Marker in hex');
    marker.placeholder='Hex bytes';
    const preview=make(source,'small');
    function readable(){
      const hex=marker.value.trim();
      const plain=/^(?:[0-9a-f]{2})+$/i.test(hex)?hex.match(/../g).map(s=>String.fromCharCode(parseInt(s,16))).join(''):'';
      preview.textContent=/^[ -~]+$/.test(plain)?'Text · '+plain:'';
    }
    marker.addEventListener('input',readable);readable();
    const tags=make(source.parentNode,'div','','al-row');
    field(tags,'pointer_tag','Position tag in hex');field(tags,'media_tag','Media tag in hex');
    const links=row('Verify parent links');
    field(links,'parent_tag','Parent tag in hex (optional)').placeholder='e.g. 03';
    make(links.parentNode,'small','Leave blank to skip. A link is verified when an input spends the output carrying the claimed parent. Parent verified requires at least one claim and every claim to pass. Include earlier parent registrations in the matching range.');
    const heights=row('Block heights');
    field(heights,'start','First matching block','number');field(heights,'cutoff','Use regular counter from','number');
    make(heights.parentNode,'small','At the cutoff, flagged matches join the continuing regular count. Set it to zero to use one count throughout.');
    const history=row('Numbering range');
    const from=field(history,'number_from','Start numbering at block','number');
    from.placeholder='0';
    const detail=make(history.parentNode,'small');
    const explain=()=>{
      const h=from.valueAsNumber||0;
      detail.textContent=(h>0?'Before block '+h.toLocaleString('en-US')+', follow earlier spends and occupied positions without assigning numbers. ':'')+
        'Run Test needs history from Genesis. The timeline can resume from this track’s matching checkpoint. Use Height range to limit the results you keep.';
    };
    from.addEventListener('input',explain);explain();
    const numbers=row('First number to assign');
    for(const [k,title] of [['regular','Regular'],['flagged','Flagged before cutoff'],['sequence','All matches']]){
      const line=k==='regular'?numbers:make(numbers.parentNode,'div','','al-row');
      const direction=field(line,k,title,'direction');
      const first=field(line,k+'_first','First number');
      first.setAttribute('aria-label',title+' · First number to assign');
      first.maxLength=20;first.autocomplete='off';
      const refresh=()=>{first.placeholder=defaultFirst(direction.value)};
      direction.addEventListener('change',refresh);refresh();
    }
    make(numbers.parentNode,'small','Enter the number of the first new match. If the previous track ended at 100, enter 101 to count up. Blank values use the defaults shown. Regular and flagged matches share a counter when they count in the same direction. All matches is independent.');
    const checks=make(box,'section');make(checks,'h3','Flag a match');make(checks,'small','The first enabled check that matches supplies the reason. Use the arrows to change priority.');
    const list=make(checks,'div');
    for(const key of [...c.flags,...Object.keys(reasons).filter(k=>!c.flags.includes(k))]){
      const line=make(list,'div','','al-row');
      const label=make(line,'label','','al-retain');label.style.cssText='display:flex;flex-direction:row;align-items:center;gap:6px';
      const toggle=make(label,'input');toggle.type='checkbox';toggle.style.width='16px';toggle.dataset.flag=key;toggle.checked=c.flags.includes(key);
      make(label,'span',reasons[key]);
      for(const up of [true,false]){
        const button=make(line,'button',up?'↑':'↓');button.type='button';button.setAttribute('aria-label','Move '+reasons[key]+(up?' up':' down'));
        button.onclick=()=>{const other=up?line.previousElementSibling:line.nextElementSibling;if(other)list.insertBefore(up?line:other,up?other:line);button.focus()};
      }
    }
  }
  function readRules(box){
    const c=defaults();c.names=JSON.parse(box.dataset.names);
    for(const k of ['marker','pointer_tag','media_tag','regular','flagged','sequence','start','cutoff']){
      const el=box.querySelector('#al-position-'+k);
      c[k]=el.type==='number'?el.valueAsNumber:el.value.trim().toLowerCase();
    }
    const parent=box.querySelector('#al-position-parent_tag').value.trim().toLowerCase();
    if(parent)c.parent_tag=parent;
    for(const k of manualKeys){
      const el=box.querySelector('#al-position-'+k);
      if(el.validity.badInput)throw Error('Enter a whole block height.');
      if(el.value.trim()!=='')c[k]=k==='number_from'?el.valueAsNumber:el.value.trim();
    }
    c.flags=Array.from(box.querySelectorAll('[data-flag]:checked'),el=>el.dataset.flag);
    return validateRules(c);
  }
  global.GatewayPositionRules={decode,encode,defaults,kinds,fields:positionFields,render:renderRules,read:readRules};
  global.GatewayAlchemyPresets={templates,operations,colourKinds,orderedColourKinds,allocationKinds};
})(window);
