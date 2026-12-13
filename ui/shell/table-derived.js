'use strict';
// Editable definitions, expressed solely in Table's ordinary formula language.
// The helpers here print expression text. Exported recipes need no catalogue.
(function(host){
  const sources={
    blocks:{header_hex:'Header bytes (hex)',body_end:'End of block (exclusive)'},
    transactions:{raw_hex:'Transaction bytes (hex)',stripped_hex:'Transaction bytes without witness (hex)',
      first_prev_txid:'First input · previous transaction ID',first_prev_vout:'First input · previous output'},
    witnesses:{last_item_prefix:'Last item · first byte (hex)',last_item_length:'Last item · byte count',
      penultimate_item_prefix:'Penultimate item · first byte (hex)',penultimate_item_length:'Penultimate item · byte count'}
  };
  const width=n=>'IF('+n+' < 253, 1, IF('+n+' <= 65535, 3, IF('+n+' <= 4294967295, 5, 9)))';
  const hash=bytes=>'REVERSE_BYTES(HASH256('+bytes+'))';
  const measured=(data,base,tail=0)=>base+' + '+width('BYTE_LEN('+data+')')+' + BYTE_LEN('+data+')'+(tail?' + '+tail:'');
  const indexCheck=(prefix,n)=>'AND(item_count >= '+n+', item_index = item_count - '+n+', OR('+prefix+'_item_prefix = "c0", '+prefix+'_item_prefix = "c1"), '+prefix+'_item_length >= 33, '+prefix+'_item_length <= 4129, MOD('+prefix+'_item_length - 33, 32) = 0)';
  const op='BYTE_AT(token_bytes, 0)',size='BYTE_LEN(token_bytes)';
  const payload='IF('+op+' < 76, '+op+', IF('+op+' = 76, BYTE_AT(token_bytes, 1), IF('+op+' = 77, BYTE_AT(token_bytes, 1) + 256 * BYTE_AT(token_bytes, 2), BYTE_AT(token_bytes, 1) + 256 * BYTE_AT(token_bytes, 2) + 65536 * BYTE_AT(token_bytes, 3) + 16777216 * BYTE_AT(token_bytes, 4))))';
  const prefix='IF('+op+' < 76, 1, 1 + 2 ^ ('+op+' - 76))';
  const malformed='"incomplete data push"';
  const definitions=[];
  const add=(scope,key,name,expression,tip='')=>definitions.push({scope,key,name,source:name+' = '+expression,tip});
  const position=(scope,key,name,within)=>add(scope,key,name,'POSITION()',
    'Zero-based position '+within+'. Sorting and filtering preserve it.');
  position('blocks','height','Block height','in the active chain, starting at Genesis');
  add('blocks','block_hash','Block hash',hash('header_hex'),'Hash the 80 header bytes twice, then reverse the digest for display.');
  add('blocks','header_length','Header bytes','BYTE_LEN(header_hex)');
  add('blocks','length','Block bytes','body_end - offset','The measured end of the local block is exclusive.');
  add('blocks','count_offset','Transaction count offset','IF(IS_UNKNOWN(transaction_count), null, header_offset + BYTE_LEN(header_hex))');
  add('blocks','count_length','Transaction count bytes',width('transaction_count'),'The count uses CompactSize encoding.');
  add('blocks','difficulty_period','Difficulty period','QUOTIENT(height, 2016)');
  add('blocks','halving_era','Halving era','QUOTIENT(height, 210000)');
  add('blocks','subsidy_sats','Subsidy (sats)','IF(QUOTIENT(height, 210000) >= 33, 0, BIT_RSHIFT(5000000000, QUOTIENT(height, 210000)))','The block subsidy excludes fees.');

  position('transactions','tx_index','Transaction index','within the block');
  add('transactions','txid','Transaction ID',hash('stripped_hex'),'The transaction ID uses the serialization without witness data.');
  add('transactions','wtxid','Witness transaction ID',hash('raw_hex'),'Hash the complete transaction including its witness, when present.');
  add('transactions','length','Transaction bytes','BYTE_LEN(raw_hex)');
  add('transactions','stripped_size','Stripped bytes','BYTE_LEN(stripped_hex)');
  add('transactions','weight','Transaction weight','3 * BYTE_LEN(stripped_hex) + BYTE_LEN(raw_hex)');
  add('transactions','has_witness','Has witness','BYTE_LEN(raw_hex) > BYTE_LEN(stripped_hex)');
  add('transactions','coinbase','Is coinbase','AND(input_count = 1, first_prev_txid = "'+'0'.repeat(64)+'", first_prev_vout = 4294967295)');

  for(const [scope,field,base,tail,label] of [['inputs','script_sig',36,4,'Input'],['outputs','script_pubkey',8,0,'Output']]){
    position(scope,scope==='inputs'?'input_index':'output_index',label+' index','within the transaction’s '+scope);
    add(scope,'script_length',label+' script bytes','BYTE_LEN('+field+')');
    add(scope,'script_offset',label+' script offset','offset + '+base+' + '+width('BYTE_LEN('+field+')'));
    add(scope,'length',label+' bytes',measured(field,base,tail));
  }
  position('witnesses','item_index','Witness item index','within the input’s witness stack');
  add('witnesses','data_length','Witness data bytes','BYTE_LEN(data)');
  add('witnesses','data_offset','Witness data offset','offset + '+width('BYTE_LEN(data)'));
  add('witnesses','length','Witness item bytes',width('BYTE_LEN(data)')+' + BYTE_LEN(data)');
  add('witnesses','script_candidate','Possible witness script','IF(AND(item_count >= 2, last_item_prefix = "50"), '+indexCheck('penultimate',3)+', '+indexCheck('last',2)+')',
    'A shape check using the full witness stack. Confirming the spend type also requires the previous output.');

  position('script','token_index','Instruction index','within the decoded script');
  add('script','opcode','Opcode number',op);
  add('script','length','Instruction bytes',size);
  add('script','is_push','Is data push',op+' <= 78');
  add('script','error','Parse error','IF('+op+' > 78, null, IF('+size+' < '+prefix+', '+malformed+', IF('+size+' = '+prefix+' + '+payload+', null, '+malformed+')))','A truncated push consumes the remaining bytes of the script.');
  add('script','data_length','Pushed bytes','IF(IS_UNKNOWN(error), BYTE_LEN(data), null)');
  add('script','data_offset','Push data offset','IF(AND(IS_UNKNOWN(error), '+op+' <= 78), offset + '+prefix+', null)');

  const byKey=new Map(definitions.map(field=>[field.scope+'.'+field.key,field]));
  const find=(scope,key)=>byKey.get(scope+'.'+key);
  const includes=field=>definitions.some(d=>field.scope===d.scope&&field.source===d.source);
  function create(sheet,expressions){
    const columns=Object.fromEntries(Object.entries(sheet.columns).map(([scope,keys])=>[scope,[...keys,...Object.keys(sources[scope]||{})]]));
    const plan=expressions.compile({columns,formulas:definitions});
    const groups={};
    for(const scope of Object.keys(columns)){
      const fields=definitions.filter(f=>f.scope===scope);
      const inputs=[...new Set(plan.fields.filter(f=>f.scope===scope).flatMap(f=>f.references))];
      if(inputs.some(k=>!columns[scope].includes(k)))throw Error('Invalid Bitcoin formula inputs for '+scope);
      groups[scope]={fields,inputs};
    }
    // Evaluate on the original page rows. An unavailable input never turns
    // into a zero. Native identity and navigation always remain authoritative.
    // Go emits the original ordinal from the chain or parser as the primary
    // coordinate. Pass it independently of the fields read by an expression.
    const positionOf=(scope,row)=>row[sheet.columns[scope][0]]??null;
    function compare(scope,row,position=positionOf(scope,row)){
      const {fields,inputs}=groups[scope];
      const values=plan.evaluate(scope,Object.fromEntries(inputs.map(k=>[k,row[k]??null])),{position,cellErrors:true});
      const result={};
      for(const f of fields){
        const got=values[f.name],raw=row[f.key]??null;
        const expected=typeof raw==='number'&&Number.isSafeInteger(raw)?BigInt(raw):raw;
        const absent=(f.key===sheet.columns[scope][0]&&position==null)||plan.fields.find(p=>p.scope===scope&&p.name===f.name).references.some(k=>row[k]==null);
        const check=got?.error?'error':got===null&&absent?'unavailable':got===expected?'match':'mismatch';
        result[f.key]={check,value:got,source:f.source};
      }
      return result;
    }
    return {columns,compare,positionOf};
  }
  host.GatewayBitcoinFormulas={create,find,includes,definitions,sources};
})(typeof window==='undefined'?globalThis:window);
