'use strict';
// Editable definitions, expressed solely in Table's ordinary formula language.
// The helpers here print expression text. Exported recipes need no catalogue.
(function(host){
  const sources={
    blocks:{header_hex:'Header bytes (hex)',body_end:'End of block (exclusive)'},
    transactions:{raw_hex:'Transaction bytes (hex)',stripped_hex:'Transaction bytes without witness (hex)',
      first_prev_txid:'First input · previous transaction ID',first_prev_vout:'First input · previous output'},
    outputs:{inputs_bytes:'All inputs · serialized bytes before the output count'},
    script:{script_start:'Script start in the block'},
    witnesses:{stack_offset:'Witness stack start in the block',last_item_prefix:'Last item · first byte (hex)',last_item_length:'Last item · byte count',
      penultimate_item_prefix:'Penultimate item · first byte (hex)',penultimate_item_length:'Penultimate item · byte count'}
  };
  // These are shared by a page of siblings, not repeated in the wire reply.
  function bindPage(scope,page){
    if(page.ordered){
      const id=host.GatewayBitcoinSheet.columns[scope][0];
      for(const row of page.rows)Object.defineProperty(row,'ordered',{value:page.ordered,configurable:true});
      host.GatewayExpressions.requestPositions(page.rows.map(row=>({position:row[id],ordered:page.ordered})));
    }
    if(scope==='outputs')for(const row of page.rows)row.inputs_bytes=page.inputs_bytes??null;
    if(scope==='script')for(const row of page.rows)row.script_start=page.script_offset??null;
    if(scope==='witnesses')for(const row of page.rows)row.stack_offset=page.count_offset??null;
  }
  function parentValue(name,ancestors){
    if(name.startsWith('parent_tx.'))return ancestors.tx?.[name.slice(10)]??null;
    if(name.startsWith('parent_block.')){
      const block=ancestors.block||{},header=block.header||{},key=name.slice(13);
      return block[key]??header[key]??(key==='header_offset'?header.offset:key==='header_length'?header.length:null)??null;
    }
  }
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
  add('blocks','header_id','Header ID','CONCAT(POSITION(), ".header")','The header shares its block position. This label is not serialized.');
  add('blocks','offset','Block offset','0','Byte positions start at the first byte of this block.');
  add('blocks','header_offset','Header offset','0','The header starts at the first byte of the block.');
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
  add('transactions','offset','Transaction offset','BYTE_LEN(parent_block.header_hex) + COMPACT_SIZE_LEN(parent_block.transaction_count) + SUM_BEFORE(length)',
    'Header bytes plus the encoded count and the full sizes of earlier transactions, including witness bytes.');
  add('transactions','length','Transaction bytes','BYTE_LEN(raw_hex)');
  add('transactions','stripped_size','Stripped bytes','BYTE_LEN(stripped_hex)');
  add('transactions','weight','Transaction weight','3 * BYTE_LEN(stripped_hex) + BYTE_LEN(raw_hex)');
  add('transactions','has_witness','Has witness','BYTE_LEN(raw_hex) > BYTE_LEN(stripped_hex)');
  add('transactions','coinbase','Is coinbase','AND(input_count = 1, first_prev_txid = "'+'0'.repeat(64)+'", first_prev_vout = 4294967295)');

  const firstInput='parent_tx.offset + 4 + IF(parent_tx.has_witness, 2, 0) + COMPACT_SIZE_LEN(parent_tx.input_count)';
  for(const [scope,field,base,tail,label] of [['inputs','script_sig',36,4,'Input'],['outputs','script_pubkey',8,0,'Output']]){
    position(scope,scope==='inputs'?'input_index':'output_index',label+' index','within the transaction’s '+scope);
    const first=scope==='inputs'?firstInput:firstInput+' + inputs_bytes + COMPACT_SIZE_LEN(parent_tx.output_count)';
    add(scope,'offset',label+' offset',first+' + SUM_BEFORE(length)',
      'Start after the version, optional witness marker and flag, and encoded count. Earlier items stay in wire order.');
    add(scope,'script_length',label+' script bytes','BYTE_LEN('+field+')');
    add(scope,'script_offset',label+' script offset','offset + '+base+' + '+width('BYTE_LEN('+field+')'));
    add(scope,'length',label+' bytes',measured(field,base,tail));
  }
  position('witnesses','item_index','Witness item index','within the input’s witness stack');
  add('witnesses','offset','Witness item offset','stack_offset + COMPACT_SIZE_LEN(item_count) + SUM_BEFORE(length)',
    'Start after the stack count and all earlier serialized witness items in this input.');
  add('witnesses','data_length','Witness data bytes','BYTE_LEN(data)');
  add('witnesses','data_offset','Witness data offset','offset + '+width('BYTE_LEN(data)'));
  add('witnesses','length','Witness item bytes',width('BYTE_LEN(data)')+' + BYTE_LEN(data)');
  add('witnesses','script_candidate','Possible witness script','IF(AND(item_count >= 2, last_item_prefix = "50"), '+indexCheck('penultimate',3)+', '+indexCheck('last',2)+')',
    'A shape check using the full witness stack. Confirming the spend type also requires the previous output.');

  position('script','token_index','Instruction index','within the decoded script');
  add('script','offset','Instruction offset','script_start + SUM_BEFORE(length)',
    'Add the size of every preceding instruction to the start of this script.');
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
      const valid=k=>columns[scope].includes(k)||
        (scope!=='blocks'&&k.startsWith('parent_block.')&&columns.blocks.includes(k.slice(13)))||
        (!['blocks','transactions'].includes(scope)&&k.startsWith('parent_tx.')&&columns.transactions.includes(k.slice(10)));
      if(inputs.some(k=>!valid(k)))throw Error('Invalid Bitcoin formula inputs for '+scope);
      groups[scope]={fields,inputs};
    }
    // Evaluate on the original page rows. An unavailable input never turns
    // into a zero. Native identity and navigation always remain authoritative.
    // Go emits the original ordinal from the chain or parser as the primary
    // coordinate. Pass it independently of the fields read by an expression.
    const positionOf=(scope,row)=>row[sheet.columns[scope][0]]??null;
    function compare(scope,row,position=positionOf(scope,row),ancestors={}){
      const {fields,inputs}=groups[scope];
      const data=Object.fromEntries(inputs.map(k=>[k,parentValue(k,ancestors)??row[k]??null]));
      const values=plan.evaluate(scope,data,{position,ordered:row.ordered,cellErrors:true});
      const result={};
      for(const f of fields){
        const got=values[f.name],raw=f.key==='header_id'&&row.height!=null?String(row.height)+'.header':row[f.key]??null;
        const expected=typeof raw==='number'&&Number.isSafeInteger(raw)?BigInt(raw):raw;
        const field=plan.fields.find(p=>p.scope===scope&&p.name===f.name);
        const absent=((f.key===sheet.columns[scope][0]||f.key==='header_id')&&position==null)||
          field.priorFields.some(key=>!Array.isArray(row.ordered?.[key])||row.ordered[key].length<position)||field.references.some(k=>data[k]==null);
        const check=got?.error?'error':got===null&&absent?'unavailable':got===expected?'match':'mismatch';
        result[f.key]={check,value:got,source:f.source};
      }
      return result;
    }
    return {columns,compare,positionOf};
  }
  const fixed=/^block\.(\d{1,10}|[a-f0-9]{64})(?:\.tx\.(\d{1,9})(?:\.(output|input)\.(\d{1,9}))?)?\.(\w+)$/;
  host.GatewayBitcoinFormulas={fixed,create,find,includes,definitions,sources,bindPage,parentValue};
})(typeof window==='undefined'?globalThis:window);
