// Shared names and coordinates for recipe outputs. A timeline row chooses
// a recipe revision. A collection is a projection of that same run.
(function(global){
  'use strict';
  const names={blocks:'block',transactions:'tx',inputs:'input',outputs:'output',witnesses:'witness',tokens:'token'};
  const human=s=>s.replaceAll('_',' ').replace(/^./,c=>c.toUpperCase());
  const field=id=>global.GatewayAlchemyFields?.find(f=>f.id===id);
  function describe(entry){
    if(!entry)return [];
    const text=entry.recipe||'';
    if(/^\s*ingredient\s/m.test(text)){
      let parsed;
      try{parsed=global.GatewayAlchemy.parse(text)}catch{return []}
      return parsed.bottles.map(({name,path,suffix})=>{
        // Readers handle the same saved rows for explicit and legacy paths.
        // Retain the original recipe for editing and revision checks.
        const [source,...steps]=global.GatewayAlchemy.ledgerPath?.(path)??path,f=field(source);
        let level=f?.level||'block';
        for(const step of steps){
          const reduce=/^(?:sum|min|max|count) by (\w+)$/.exec(step);
          if(reduce)level=reduce[1];
        }
        if(suffix){level=suffix==='running'?'running':'interval';steps.push(suffix)}
        const label=name===source&&f?f.label:human(name);
        const reader=steps.find(step=>step.startsWith('structure '));
        const result={id:name,name,label,source,level,steps,isBottle:true};
        const projection=steps.findIndex(s=>s.startsWith('instruction '));
        if((projection>=0?steps[projection]==='instruction opcode':/^(input|output|witness)_opcode$/.test(source))&&
           steps.slice(projection+1).every(s=>/^(filter |since |between )/.test(s)))result.opcode=true;
        // Only a whole parsed record can expand. A field projection or a
        // reduction after the last parser has its own scalar result.
        const memoryAt=steps.findLastIndex(step=>step.startsWith('memory '));
        if(memoryAt>=0&&steps.slice(memoryAt+1).every(step=>/^(filter |first by |since |between )/.test(step))){
          result.recordKeys=Object.keys(global.GatewayAlchemy.recordFields(path));
        }
        const parsedAt=steps.findLastIndex(step=>step.startsWith('parse '));
        if(parsedAt>=0&&steps.slice(parsedAt+1).every(step=>/^(filter |first by |since |between )/.test(step))){
          result.recordKeys=Object.keys(global.GatewayAlchemy.recordFields(path));
        }
        if(/^(resolve|track|number_positions) /.test(steps[0])&&steps.slice(1).every(s=>/^(link_claims |filter |first by |since |between )/.test(s))){
          result.recordKeys=Object.keys(global.GatewayAlchemy.recordFields(path));
        }
        if(steps[0]?.startsWith('mark ')&&steps.slice(1).every(s=>/^propagate(?: |$)/.test(s)||/^(filter |first by |since |between )/.test(s))){
          result.recordKeys=Object.keys(global.GatewayAlchemy.recordFields(path));
        }
        const allocation=steps.findLastIndex(s=>s.startsWith('allocate '));
        if(allocation>=0&&steps.slice(allocation+1).every(s=>/^(filter |first by |since |between )/.test(s))){
          result.recordKeys=Object.keys(global.GatewayAlchemyPresets.allocationKinds);
        }
        const ledger=steps.find(step=>step.startsWith('ledger '));
        // A transaction ledger emits positions for its individual events. Only
        // use the outer coordinates supplied by Gateway, never an outpoint in
        // the payload (a spending input describes a different, earlier output).
        if(ledger&&!suffix&&!steps.some(s=>/^(sum|min|max|count|commit) by /.test(s))){
          const mode=ledger.split(' ')[1];
          if(mode==='spends')result.tableLevels=['input'];
          else if(['outputs','historical_sat_ranges','satline'].includes(mode))result.tableLevels=['output'];
          else if(['utxo','addresses','address_history','sat_ranges'].includes(mode))result.tableLevels=['input','output'];
        }
        if(steps.at(-1)?.startsWith('commit by ')){result.recordKeys=Object.keys(global.GatewayAlchemy.commitmentFields);result.level='block'}
        if(ledger&&steps.every(s=>s===ledger||/^(filter |first by |since |between )/.test(s)))result.recordKeys=Object.keys(global.GatewayAlchemy.recordFields(path));
        if(reader&&steps.every(step=>step===reader||step.startsWith('filter ')||step.startsWith('first by ')||step.startsWith('since ')||step.startsWith('between '))){
          const alchemy=global.GatewayAlchemy;
          const schema=alchemy.readSchema(reader);
          result.recordKeys=Object.keys(alchemy.readerFields(schema));
        }
        return result;
      });
    }
    const schema=entry.schema||{};
    const keys=Array.isArray(schema)?schema.map(k=>typeof k==='string'?k:k.name):Object.keys(schema);
    return keys.filter(Boolean).map(id=>({id,name:id,label:field(id)?.label||human(id),source:id,
      level:names[entry.kind]||field(id)?.level||'block',steps:[],isBottle:false}));
  }

  // The paths name fields actually emitted by the decoded record projections
  // in alchemy_fields.py. Derived and raw-byte fields use separate bottles.
  const records={
    stored_block:[['header','decoded_header'],'transaction_count',['transactions','decoded_tx']],
    decoded_header:[['version','header_version'],'previous_hash','merkle_root','timestamp','bits','nonce'],
    decoded_tx:[['version','tx_version'],'marker','flag','input_count',['inputs','decoded_input'],
      'output_count',['outputs','decoded_output'],'locktime'],
    decoded_input:['prev_txid','prev_vout',['script_length','input_script_length'],'script_sig','sequence',
      'witness_count',['witness','decoded_witness']],
    decoded_output:['value_sats',['script_length','output_script_length'],'script_pubkey'],
    decoded_witness:[['data_length','witness_data_length'],['data','witness_item']],
    derived_block:['block_hash','block_size','block_weight','height','difficulty_period','halving_era','subsidy_sats']
  };
  for(const parent of ['input','output','witness']){
    records['decoded_'+parent+'_script']=[['opcode',parent+'_opcode'],['push',parent+'_push'],
      ['error',parent+'_token_error'],'remainder'];
  }
  function childrenOf(item){
    if(item.recordKeys)return item.path?[]:item.recordKeys.map(key=>({
      ...item,path:[key],source:key,label:key==='txid'?'Transaction ID':human(key)
    }));
    if(!item.isBottle||item.steps.some(step=>!/^(filter |opcodes |since |between )/.test(step)))return [];
    const keys=Object.hasOwn(records,item.source)?records[item.source]:[];
    return keys.map(pair=>{
      const [key,source]=Array.isArray(pair)?pair:[pair,pair],f=field(source);
      return {...item,path:[...(item.path||[]),key],source,label:f?.label||human(key),level:f?.level||item.level};
    });
  }
  global.GatewayCollections={describe,childrenOf};
})(window);
