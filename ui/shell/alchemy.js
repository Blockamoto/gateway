// Visual editor for the text engine. A bottle is a named projection of one path.
// Shared prefixes stay editable when an earlier collection is removed.
(function(global){
'use strict';
const equal=(a,b)=>a.length===b.length&&a.every((v,i)=>v===b[i]);
const prefix=(a,b)=>a.length<=b.length&&a.every((v,i)=>v===b[i]);
const fields=()=>global.GatewayAlchemyFields||[];
// Keep a saved source local to the recipe. Two vials with the same value
// type may have different parent tracks or revisions.
const savedInput=id=>typeof id==='string'&&id.startsWith('source ');
function vialField(id){
  const [,track,revision,bottle,type,level,column,...extra]=id.split(' ');
  if(extra.length||!/^[-a-zA-Z0-9_.]{1,128}$/.test(track)||!/^[-a-zA-Z0-9_]{1,128}$/.test(revision)||
    !identifier.test(bottle)||column!==undefined&&!identifier.test(column)||
    !['number','sats','hex','text','bool'].includes(type)||!['block','tx','input','output','witness','token'].includes(level))
    throw Error('This collection reference is incomplete or unsupported.');
  return {id,track,revision,bottle,type,level,column,group:'Collected',key:'saved_'+level+'_'+type,
    label:[bottle,column].filter(Boolean).join(' · ').replaceAll('_',' ')};
}
const field=id=>savedInput(id)?vialField(id):fields().find(f=>f.id===id);
const scriptOps=global.GatewayScriptOpcodes;
const isGate=step=>/^(?:since|between) /.test(step);
const gateStart=p=>Math.max(0,...p.filter(isGate).map(step=>Number(words(step)[1])));
const gateEnd=p=>Math.min(Infinity,...p.filter(step=>step.startsWith('between ')&&!step.endsWith(' *')).map(step=>Number(words(step)[2])));
const scriptSource=(p,pattern)=>pattern.test(p[0])&&p.slice(1).every(s=>/^(filter |since |between )/.test(s));
const instructionPath=p=>/^decoded_(input|output|witness)_script$/.test(p[0])&&p.slice(1).every(s=>/^(filter |since |between |opcodes )/.test(s));
function selectionCodes(arg){
  if(arg==='all')return [];
  const parts=arg?.split(',')||[],codes=parts.map(Number);
  if(!parts.length||parts.some(v=>!/^(0|[1-9]\d{0,2})$/.test(v)||Number(v)>255)||new Set(codes).size!==codes.length)
    throw Error('Choose distinct opcode bytes from 0 to 255.');
  return codes;
}
const completeWitness=p=>p[0]==='decoded_witness_script'&&p.slice(1).every(s=>s==='opcodes all'||isGate(s));
const opcodePath=p=>scriptSource(p,/^(input|output|witness)_opcode$/)||
  (p.includes('instruction opcode')&&p.slice(p.indexOf('instruction opcode')+1).every(s=>/^(filter |since |between )/.test(s)));
const instructionParts={
  opcode:['Opcode','The Bitcoin instruction name and number'],
  push:['Pushed data','Only the data following the instruction'],
  push_length:['Push length','Number of data bytes'],
  push_prefix:['Length prefix','Extra length bytes for PUSHDATA1, 2 or 4'],
  token_bytes:['Instruction bytes','Opcode, length and data together'],
  token_offset:['Instruction offset','Byte position from the start of the block'],
  token_length:['Instruction length','Size including opcode and length prefix'],
  token_index:['Instruction number','Position within this script, starting at zero'],
  is_push:['Pushes data','Whether the instruction carries a payload'],
  token_error:['Malformed push','Whether the push ends prematurely']
};
const instructionField=(first,key)=>Object.hasOwn(instructionParts,key)&&field(first.split('_')[1]+'_'+key);
const names={tx:'Transaction',input:'Input',output:'Output',block:'Block',witness:'Witness item',token:'Script instruction'};
const operations=global.GatewayAlchemyPresets?.operations||{};
const firstReward='0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098';
const markStep=step=>step?.startsWith('mark ');
const defaultAllocationOrder='first first last';
const propagates=step=>/^propagate(?: |$)/.test(step);
const satMode=mode=>['sat_ranges','historical_sat_ranges','satline'].includes(mode);
const allocatable=step=>step?.startsWith('assign_ranges ')||propagates(step)||step?.startsWith('allocate ')||step?.startsWith('ledger ')&&satMode(words(step)[1]);
const directionNames=['take','fill','reserve'];
function orderOf(step){
  const args=words(step).slice(propagates(step)||step.startsWith('assign_ranges ')?1:2);
  if(!args.length&&!step.startsWith('allocate '))return defaultAllocationOrder;
  if(args.length!==3||args.some(d=>!['first','last'].includes(d)))throw Error('Choose First or Last for each allocation direction.');
  return args.join(' ');
}
function checkedCapacities(text){
  const values=text.trim().split(',').map(v=>v.trim());
  if(values.length>32||values.some(v=>!/^(0|[1-9][0-9]{0,19})$/.test(v)))throw Error('Enter 1 to 32 whole destination sizes, separated by commas.');
  if(values.reduce((n,v)=>n+BigInt(v),0n)>18446744073709551615n)throw Error('The total exceeds the largest unsigned 64-bit value.');
  return values.join(',');
}
function orderName(policy){
  const [take,fill,reserve]=words(policy);
  return (take==='first'?'First':'Last')+' in · '+fill+' out · fees '+reserve;
}
const sequenceStep=step=>step?.startsWith('sequence ');
const counterDefault=direction=>direction==='up'?'0':'-1';
function counterStart(text){
  if(!/^(?:0|-?[1-9][0-9]{0,18})$/.test(text)||BigInt(text)<-(1n<<63n)||BigInt(text)>=(1n<<63n))
    throw Error('Enter a whole number from −9223372036854775808 to 9223372036854775807.');
  return text;
}
const claimStep=step=>step?.startsWith('link_claims ');
function claimRules(source,config){
  if(!positionStep(source))throw Error('Link claims immediately after numbering marked positions.');
  const rules=global.GatewayPositionRules.decode(words(source)[1]);
  if(!rules.parent_tag)throw Error('Set a parent tag in Edit rules before linking claims.');
  protocols.validateLink(config);
  if(config.start<Math.max(rules.start,rules.number_from||0))throw Error('Start checking claims at or after position numbering begins.');
  const fields=global.GatewayPositionRules.fields(rules);
  if(Object.keys(protocols.linkKinds(config)).some(k=>Object.hasOwn(fields,k)||Object.hasOwn(memoryFields,k)))throw Error('Use distinct names for claim, Memory and position fields.');
  return config;
}
const positionStep=step=>step?.startsWith('number_positions ');
const operationOf=step=>positionStep(step)?{title:'Number marked positions',kinds:global.GatewayPositionRules.fields(global.GatewayPositionRules.decode(words(step)[1]))}:
  step?.startsWith('allocate ')?{title:'Distribution',kinds:global.GatewayAlchemyPresets.allocationKinds}:
  markStep(step)||propagates(step)
  ?{title:propagates(step)?'Propagated marks':'Marked output',kinds:propagates(step)&&orderOf(step)!==defaultAllocationOrder?global.GatewayAlchemyPresets.orderedColourKinds:global.GatewayAlchemyPresets.colourKinds}
  :Object.values(operations).find(item=>item.step===step);
function checkedMark(txid,vout,start,length,label){
  const uint=n=>/^(?:0|[1-9][0-9]*)$/.test(n);
  const maximum=2100000000000000;
  if(!/^[a-f0-9]{64}$/.test(txid))throw Error('Enter the 64 hexadecimal digits of the funding transaction ID.');
  if(!uint(vout)||Number(vout)>4294967295)throw Error('Choose an output number from 0 to 4294967295.');
  if(!uint(start)||Number(start)>=maximum)throw Error('Use a nonnegative whole sat offset within the Bitcoin supply.');
  if(length!=='*'&&(!uint(length)||Number(length)<1||Number(start)+Number(length)>maximum))
    throw Error('Choose a positive whole number of sats within the Bitcoin supply, or leave length blank for the remainder.');
  if(!identifier.test(label))throw Error('Start the label with a lowercase letter. Use up to 48 lowercase letters, digits or underscores.');
  return ['mark',txid,vout,start,length,label].join(' ');
}
const codecs={
  'encode utf8':['text','hex','UTF-8','Convert text to bytes'],
  'encode hex':['hex','text','Hex','Represent bytes as hexadecimal text'],
  'encode base64':['hex','text','Base64','Represent bytes as Base64 text'],
  'decode utf8':['hex','text','UTF-8','Read bytes as text'],
  'decode hex':['text','hex','Hex','Read hexadecimal text as bytes'],
  'decode base64':['text','hex','Base64','Read Base64 text as bytes']
};
const tracking={
  outputs:['Output history','Earlier recipe step · Creation records'],
  creation_status:['Check creation status','Identify eligibility at creation and include the outpoint and destination'],
  inputs:['Resolve spent outputs','Match each input to the output it spends, including its value and script'],
  derive_address:['Derive address','Read destinations from recognised scripts and include their payments and spends'],
  assign_ranges:['Assign ranges','Allocate numbered units across outputs and fees in the order you choose'],
  remove_spent:['Remove spent outputs','State · Add eligible outputs by transaction ID and output number, then remove them on spend'],
  movements:['Trace movements','Records · Follow each range from its source to its destination, including fees']
};
const processes={...Object.fromEntries(Object.entries(tracking).map(([k,[title]])=>[k,title])),link_claims:'Link claims',memory:'Memory',unseen:'First time seen?',number_positions:'Number marked positions',allocate:'Distribute',mark:'Mark an output',propagate:'Propagate',encode:'Encode',decode:'Decode',resolve:'Decode',track:'Track',tally:'Running count',opcodes:'Opcode filter',instruction:'Instruction field',parse:'Parse',since:'Height range',between:'Height range',sequence:'Counter',commit:'Commit results',ledger:'Track outputs',first:'First occurrence',structure:'Read structure',field:'Extract field',slice:'Slice bytes',sum:'Sum',count:'Count',min:'Minimum',max:'Maximum',filter:'Filter',btc:'To BTC',measure:'Byte length',hash256:'Double SHA-256'};
// The engine encodes cross-block sums as a collection suffix. Render that
// suffix as an explicit terminal Sum vessel, preserving the on-disk recipe.
const ranges={difficulty:'Difficulty period',halving:'Halving era',every:'Every N blocks',running:'Running total'};
const rangeOf=p=>p.at(-1)?.startsWith('range ')?p.at(-1).slice(6):'';
const visualPath=b=>b.suffix?[...b.path,'range '+b.suffix]:b.path.slice();
const needsState=b=>!!b.suffix||b.path.some(s=>Object.hasOwn(tracking,words(s)[0])||/^(?:ledger |track |number_positions |propagate(?: |$)|first by |unseen by |tally by |sequence |memory |range )/.test(s));
const fromGenesis=p=>p.some(step=>Object.hasOwn(tracking,words(step)[0])||propagates(step)||/^(?:track|ledger|number_positions) /.test(step));
// Preserve the visible path. Older field and Table readers use the equivalent
// ledger schema, including any projection after the tracking operations.
const trackingPaths={
  outputs:['outputs'], spends:['inputs'], utxo:['outputs','remove_spent'],
  address_history:['outputs','derive_address'], addresses:['outputs','derive_address','remove_spent'],
  historical_sat_ranges:['outputs','assign_ranges'], sat_ranges:['outputs','assign_ranges','remove_spent'],
  satline:['outputs','assign_ranges','movements']
};
// Direct sources keep their Bitcoin hierarchy on the bench. Only the
// compatibility boundary translates the earlier transaction-based steps.
function trackingMode(p){
  if(p.length<2)return;
  if(p[0]==='decoded_input')return p.length===2&&p[1]==='inputs'?'spends':undefined;
  if(p[0]==='decoded_output'){
    if(p[1]==='creation_status'&&p.length===2)return 'outputs';
    if(!['remove_spent','derive_address','assign_ranges'].includes(words(p[1])[0]))return;
    p=['decoded_tx','outputs',...p.slice(1)];
  }
  if(p[0]!=='decoded_tx')return;
  return Object.keys(trackingPaths).find(k=>trackingPaths[k].length===p.length-1&&
    trackingPaths[k].every((op,i)=>words(p[i+1])[0]===op));
}
function ledgerPath(p){
  if(p.length<2||!Object.hasOwn(tracking,words(p[1])[0]))return p;
  let end=2;
  while(end<p.length&&Object.hasOwn(tracking,words(p[end])[0]))end++;
  const mode=trackingMode(p.slice(0,end));
  if(!mode)return p;
  const order=satMode(mode)?orderOf(p[p[0]==='decoded_output'?1:2]):defaultAllocationOrder;
  return ['decoded_tx','ledger '+mode+(order===defaultAllocationOrder?'':' '+order),...p.slice(end)];
}
const ledgerMode=p=>ledgerPath(p).find(step=>step.startsWith('ledger '))?.split(' ')[1];
const ledgers={
  utxo:['UTXO set','Track creations, spends and replacements'],
  outputs:['Historical outputs','Keep creation records, including spent outputs'],
  spends:['Spends','Follow inputs to previous outputs'],
  addresses:['Address UTXOs','Track payments and spends by destination'],
  address_history:['Address history','Record each payment at creation'],
  sat_ranges:['Sat ranges','State · Add created outputs and remove spent ones to see unspent ranges at a block'],
  historical_sat_ranges:['Historical sat ranges','Records · Keep each output’s ranges at creation, even after it is spent'],
  satline:['Satline','Records · Follow each range from its source to its destination, including fees']
};
function ledgerFields(mode){
  const types={event:'text',outpoint:'text',txid:'hex',vout:'number',value_sats:'sats',script_pubkey:'hex',height:'number',tx_index:'number',coinbase:'bool',state:'text'};
  if(['addresses','address_history'].includes(mode))types.address='text';
  if(mode==='satline')Object.assign(types,{start_sat:'number',end_sat:'number',source_outpoint:'text',source_offset:'number',offset:'number'});
  else if(mode.includes('sat'))types.ranges='text';
  if(!['outputs','historical_sat_ranges'].includes(mode))Object.assign(types,{spending_txid:'hex',input_index:'number'});
  return types;
}
const commitmentFields={outcome_hash:'hex',chain_hash:'hex',final_hash:'hex',registry_hash:'hex',winner_count:'number',start_height:'number',block_hash:'hex',height:'number'};
const parserTypes={text:'text',uint:'number',hex:'hex',bool:'bool'};
const parserLabels={json:'Parse JSON',cbor:'Parse CBOR'};
const canParse=(format,type)=>format==='json'?['hex','text'].includes(type):format==='cbor'&&type==='hex';
function validateParser(rows){
  if(!Array.isArray(rows)||!rows.length||rows.length>32)throw Error('Choose 1–32 fields to parse.');
  const seen=new Set(['constructor','prototype']);
  for(const row of rows){
    if(typeof row?.name!=='string'||!identifier.test(row.name)||seen.has(row.name))throw Error('Choose a unique field name starting with a letter. Use letters, numbers and underscores.');
    seen.add(row.name);
    if(!Object.hasOwn(parserTypes,row.type))throw Error('Choose an output type for '+row.name+'.');
    if(!Array.isArray(row.path)||row.path.length>16)throw Error('Use up to 16 steps for each path.');
    for(const key of row.path){
      if(typeof key==='string'?Array.from(key).length>256:!Number.isInteger(key)||key<0||key>4095)
        throw Error('Use a key up to 256 characters or an array index from 0 to 4095.');
    }
  }
  return rows;
}
function parserRules(step){
  const [op,format,token,...extra]=words(step);
  if(op!=='parse'||!Object.hasOwn(parserLabels,format)||!token||extra.length)throw Error('Invalid parser definition.');
  return validateParser(decodeReader('parse '+token));
}
function recordSource(p){return ledgerPath(p).findLast(s=>/^(?:structure |parse |ledger |resolve |track |number_positions |mark |propagate(?: |$)|allocate |commit by )/.test(s))}
const memoryFields={memory_found:'bool',memory_applied:'bool',memory_before:'number',memory_after:'number',memory_status:'text'};
const memoryActions={lookup:'Look up',first:'Set if absent',put:'Set',add:'Add',subtract:'Subtract'};
const memoryValue=type=>['number','sats','text'].includes(type);
function memoryComparisons(type){
  const comparisons=[['eq','Equals'],['ne','Does not equal']];
  if(type==='number'||type==='sats')comparisons.push(['gt','Greater than'],['ge','At least'],['lt','Less than'],['le','At most']);
  return comparisons;
}
function memoryRule(step){
  const [,store,action,key='',value,,field,comparison,literal]=words(step);
  return {store,action,keys:key.split(','),value,field,comparison,literal};
}
// Names can vary on reads, but key slots are typed and ordered. In
// particular, the editor displays both hashes and byte strings as hex.
function memoryKind(source,key){
  const scalar=info([...source,'field '+key]);
  if(scalar.hash)return 'hash256';
  if(scalar.numeric)return scalar.unsigned?'uint':'int';
  return scalar.type==='hex'?'bytes':scalar.type;
}
function memoryMapping(rule,writeKeys){
  if(!writeKeys||rule.action!=='lookup')return '';
  return rule.keys.map((key,i)=>key+' → '+writeKeys[i]).join(' · ');
}
function checkMemoryStores(paths){
  const stores=new Map();
  for(const p of paths){
    let start;
    p.forEach((step,i)=>{
      if(!step.startsWith('memory ')){start=undefined;return}
      start??=i;
      const {store,keys,action}=memoryRule(step),source=p.slice(0,start);
      const spec=stores.get(store)??{source,kinds:keys.map(k=>memoryKind(source,k)),slots:new Map()};
      if(!equal(spec.source,source))
        throw Error('Memory '+store+' requires the same source and filters. Put conditions on adjacent memory steps.');
      if(keys.length!==spec.kinds.length)
        throw Error('Memory '+store+' needs '+spec.kinds.length+' key field'+(spec.kinds.length===1?'':'s')+' in the same order.');
      keys.forEach((key,index)=>{
        if(spec.slots.has(key)){
          if(spec.slots.get(key)!==index)throw Error('Keep '+key+' in key position '+(spec.slots.get(key)+1)+' for '+store+'.');
          return;
        }
        const expected=spec.kinds[index],actual=memoryKind(source,key);
        if(actual!==expected)throw Error('Key '+(index+1)+' in '+store+' must match the stored type ('+expected+'). '+key+' has type '+actual+'.');
        spec.slots.set(key,index);
      });
      if(action!=='lookup'){
        if(spec.writes&&!equal(keys,spec.writes))throw Error('Writes to '+store+' must use '+spec.writes.join(' + ')+'. Only lookups can use other fields.');
        spec.writes=keys;
      }
      stores.set(store,spec);
    });
  }
  return stores;
}
function validateMemory(path,step){
  if(info(path).type!=='record')throw Error('Choose a record before adding memory.');
  const {store,action,keys,value,field,comparison,literal}=memoryRule(step);
  const parts=words(step),fields=recordFields(path);
  if(!store||!identifier.test(store))throw Error('Use a memory name of up to 48 lowercase letters, digits and underscores, starting with a letter.');
  if(!Object.hasOwn(memoryActions,action)||!(parts.length===5||parts.length===9&&parts[5]==='if'))throw Error('Choose a memory action, key and value, with an optional condition.');
  if(Object.keys(baseRecordFields(path)).some(key=>Object.hasOwn(memoryFields,key)))throw Error('Rename the input fields reserved for memory results.');
  if(keys.length>4||new Set(keys).size!==keys.length||keys.some(k=>!Object.hasOwn(fields,k)||Object.hasOwn(memoryFields,k)))throw Error('Choose one to four distinct input fields as the key.');
  if(action==='lookup'?value!=='-':!Object.hasOwn(fields,value)||!memoryValue(fields[value]))throw Error('Choose a numeric field or text containing a whole number.');
  if(field){
    const type=fields[field];
    if(!Object.hasOwn(fields,field)||!memoryComparisons(type).some(([op])=>op===comparison))throw Error('Choose an available condition field and comparison.');
    if(type==='bool'&&!['true','false'].includes(literal))throw Error('Choose true or false.');
    if((type==='number'||type==='sats')&&!/^-?\d{1,30}$/.test(literal))throw Error('Enter a whole number for the condition.');
    if(type==='hex'&&!/^(?:[0-9a-fA-F]{2})+$/.test(literal))throw Error('Enter complete hex bytes for the condition.');
    if(type==='hex'&&info([...path,'field '+field]).hash&&literal.length!==64)throw Error('Enter the full 32-byte hash for the condition.');
  }
}
function recordFields(p){
  const fields=baseRecordFields(p);
  const claim=p.findLastIndex(claimStep);
  if(claim>p.lastIndexOf(recordSource(p))){
    const kinds=protocols.linkKinds(claimRules(p[claim-1],decodeReader(p[claim])));
    for(const [key,type] of Object.entries(kinds))fields[key]=({uint:'number',int:'number',bytes:'hex',hash256:'hex'})[type]||type;
  }
  return p.slice(p.lastIndexOf(recordSource(p))+1).some(step=>step.startsWith('memory '))?{...fields,...memoryFields}:fields;
}
function baseRecordFields(p){
  const source=recordSource(p);
  const reader=operationOf(source);
  if(reader)return Object.fromEntries(Object.entries(reader.kinds).map(([key,kind])=>[key,
    key==='value_sats'?'sats':({bytes:'hex',hash256:'hex',uint:'number',int:'number'})[kind]||kind]));
  if(source.startsWith('parse '))return Object.fromEntries(parserRules(source).map(f=>[f.name,parserTypes[f.type]]));
  if(source.startsWith('commit by '))return commitmentFields;
  if(source.startsWith('ledger ')){
    const types=ledgerFields(ledgerMode(p));
    if(ledgerMode(p)==='satline'&&orderOf(source)!==defaultAllocationOrder)Object.assign(types,{stride:'number',source_stride:'number'});
    return types;
  }
  return readerFields(decodeReader(source));
}
function collection(p,name){
  const suffix=rangeOf(p);
  return {name,path:suffix?p.slice(0,-1):p.slice(),suffix};
}
function fieldSection(id){
  if(id==='raw_block'||id==='decoded_block')return 'Whole block';
  if(id==='tx_length')return 'Derived';
  if(/_(offset|length)$/.test(id))return 'Byte locations';
  if(['height','difficulty_period','halving_era','subsidy_sats'].includes(id))return 'Derived from chain position';
  if(/_(index|is_push|token_error)$/.test(id)||['txid','wtxid','coinbase','has_witness','tx_weight','stripped_size','tx_stripped_bytes','block_hash','block_weight','block_size','script_candidate'].includes(id))return 'Derived';
  return 'Stored fields';
}
const sectionOrder=['Whole block','Stored fields','Derived','Derived from chain position','Byte locations'];
const fieldHints={
  block_hash:'Double SHA-256 of the header',txid:'Double SHA-256 without witness',wtxid:'Double SHA-256 with witness',raw_block:'Original bytes in hex',decoded_block:'Legacy block',height:'Genesis is block 0',subsidy_sats:'Maximum subsidy in sats',
  difficulty_period:'2,016 blocks · from 0',halving_era:'210,000 blocks · from 0',
  stripped_size:'Stripped size in bytes, excluding marker, flag and witness',tx_length:'Full size in bytes, including witness',
  tx_weight:'Three times the size without witness plus full size',tx_stripped_bytes:'Serialization used for the transaction ID',
  has_witness:'True when witness data is present',coinbase:'True for the first transaction in the block',
  count_offset:'Starts at byte 80',count_length:'Bytes encoding the count'
};
const words=s=>s.split(/\s+/);
const identifier=/^[a-z][a-z0-9_]{0,47}$/;
// A reader travels with its recipe. The editor can reuse the same definition
// from any saved recipe, even in another browser without local presets.
const protocols=global.GatewayAlchemyProtocols;
const fixedOutputs={body:'hex',body_length:'number',match_index:'number',script_offset:'number',txid:'hex'};
const reservedOutputs=new Set([...Object.keys(fixedOutputs),'tx_index','input_index','item_index','height','token_index','has_body','pairs','diagnostics','trace','trace_truncated']);
const hexOf=bytes=>Array.from(bytes,n=>n.toString(16).padStart(2,'0')).join('');
const readerFields=s=>Object.fromEntries([...s.fields.map(f=>[f.name,({utf8:'text',uint:'number',hex:'hex',concat:'hex',ref:'text'})[f.type]]),...(protocols?.fields(s)||[]),...Object.entries(fixedOutputs)]);
const friendly=n=>n[0].toUpperCase()+n.slice(1).replace(/_/g,' ');
function encodeReader(s){
  const bytes=new TextEncoder().encode(JSON.stringify(s));
  const token=btoa(Array.from(bytes,b=>String.fromCharCode(b)).join('')).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,'');
  if(token.length>16384)throw Error(Array.isArray(s)?'This parser is too large. Use fewer fields or shorter keys.':'This structure is too large. Shorten the literal pushes.');
  return token;
}
function decodeReader(line){
  const value=words(line)[1];
  const data=atob(value.replace(/-/g,'+').replace(/_/g,'/'));
  return JSON.parse(new TextDecoder().decode(Uint8Array.from(data,c=>c.charCodeAt(0))));
}
function scriptReader(path){return path.at(-1)?.startsWith('structure ')}
function info(path){
  const first=field(path[0]);
  if(!first)throw new Error('Choose a Bitcoin field first.');
  let {type,level}=first,signed=['header_version','tx_version'].includes(first.id);
  let hash=['block_hash','previous_hash','merkle_root','txid','wtxid','prev_txid'].includes(first.id);
  for(let i=1;i<path.length;i++){
    const step=path[i];
    const [op,,group]=words(step);
    if(op==='structure'||op==='parse'||op==='allocate'){type='record';hash=false;signed=false}
    if(Object.hasOwn(tracking,op)||['resolve','track','ledger','number_positions','mark','propagate'].includes(op)){type='record';level='tx';hash=false}
    if(op==='encode'||op==='decode'){type=codecs[step][1];hash=false}
    if(op==='unseen'){type='bool';hash=false;signed=false}
    if(op==='tally'||op==='sequence'){type='number';hash=false;signed=op==='sequence'&&step!=='sequence up'}
    if(op==='commit'){type='record';level='block'}
    if(op==='instruction'){type=instructionField(path[0],words(step)[1]).type;hash=false}
    if(op==='field'){
      const source=path.slice(0,i),key=words(step)[1];
      type=recordFields(source)[key];
      const reader=operationOf(recordSource(source));
      signed=reader?.kinds[key]==='int'||recordSource(source).startsWith('ledger satline')&&['stride','source_stride'].includes(key);
      hash=reader?reader.kinds[key]==='hash256':!recordSource(source).startsWith('parse ')&&['txid','spending_txid','block_hash','outcome_hash','chain_hash','registry_hash','final_hash'].includes(key);
    }
    if(op==='range')level='range';
    if(group&&['sum','min','max','count'].includes(op))level=group;
    if(['count','measure'].includes(op)){type='number';signed=false;hash=false}
    if(op==='hash256'){type='hex';hash=true}
    if(op==='btc')type='btc';
  }
  const groups=[];
  if(level==='token'&&['input','output','witness'].includes(first.parent))groups.push(first.parent);
  if((level==='token'&&first.parent==='witness')||level==='witness')groups.push('input');
  if(['token','input','output','witness'].includes(level))groups.push('tx');
  if(level!=='block'&&level!=='range')groups.push('block');
  return {first,type,hash,level,groups,unsigned:!signed&&['number','sats'].includes(type),numeric:['number','sats','btc'].includes(type)};
}
function compile(bottles,origin){
  if(!bottles.length)return '';
  const lines=['blocks'],seen=[];
  if(bottles.some(needsState))lines.push('state from '+origin);
  const savedSource=bottles.find(b=>savedInput(b.path[0]))?.path[0];
  if(savedSource){
    if(bottles.some(b=>b.path[0]!==savedSource))throw Error('Use one saved vial per recipe. Start a new recipe to change the source.');
    lines.push(savedSource);
  }
  const ingredient=k=>savedInput(k)?vialField(k).key:k;
  let last=[];
  for(const {path,name,suffix} of bottles){
    let at;
    // A saved counter or memory update is a shared step, even when a separate
    // ingredient has intervened. Reuse it instead of numbering rows again.
    const numbered=seen.findLast(b=>!b.suffix&&b.path.some(step=>/^(sequence|memory) /.test(step))&&prefix(b.path,path));
    // Readers and trackers need complete transactions as their immediate input.
    if(!numbered&&/^(?:(?:resolve|track|ledger|mark|number_positions) |outputs$|inputs$)/.test(path[1])&&last[1]!==path[1]&&
       !(markStep(path[1])&&seen.some(b=>!b.suffix&&b.path.length>=2&&prefix(b.path,path)))){
      lines.push('ingredient '+ingredient(path[0]));at=1;
    }else if(prefix(last,path)&&last.length)at=last.length;
    else{
      const prior=seen.filter(b=>!b.suffix&&prefix(b.path,path)).sort((a,b)=>b.path.length-a.path.length)[0];
      if(prior){lines.push('branch '+prior.name);at=prior.path.length}
      else{lines.push('ingredient '+ingredient(path[0]));at=1}
    }
    lines.push(...path.slice(at),'collect '+name+(suffix?' '+suffix:''));
    last=path;seen.push({path,name,suffix});
  }
  return lines.join('\n');
}
// Hash the compiled recipe only. Preserve each operation's arguments exactly,
// including internal whitespace in text values. No local save metadata is used.
async function fingerprint(text){
  const lines=text.split(/\r\n?|\n/).map(line=>line.trim()).filter(Boolean);
  if(!lines.length)throw Error('Collect a result before checking its fingerprint.');
  if(!global.crypto?.subtle)throw Error('Recipe fingerprints require a secure browser context.');
  const digest=await global.crypto.subtle.digest('SHA-256',new TextEncoder().encode(lines.join('\n')));
  return {sha256:Array.from(new Uint8Array(digest),b=>b.toString(16).padStart(2,'0')).join(''),
    local:lines.some(line=>/^source\s/.test(line))};
}
function parse(text){
  const lines=text.split(/\r?\n/).map(l=>l.trim()).filter(Boolean);
  if(lines.shift()!=='blocks')throw new Error('This saved recipe uses a legacy format. Its saved results remain available on the timeline.');
  let path=[],origin=0;
  const bottles=[];
  const hasOrigin=/^state from \d+$/.test(lines[0]);
  if(hasOrigin)origin=Number(words(lines.shift())[2]);
  const input=lines[0]?.startsWith('source ')?vialField(lines.shift()):null;
  for(const line of lines){
    const [op,arg,...rest]=words(line);
    if(op==='ingredient'&&input&&input.key===arg&&!rest.length)path=[input.id];
    else if(op==='ingredient'&&!input&&field(arg))path=[arg];
    else if(op==='branch'&&bottles.some(b=>b.name===arg))path=bottles.find(b=>b.name===arg).path.slice();
    else if(op==='collect'&&path.length&&identifier.test(arg))bottles.push({name:arg,path:path.slice(),suffix:rest.join(' ')});
    else if(Object.hasOwn(processes,op)&&path.length){
      if(op==='structure')decodeReader(line);
      if(op==='mark'&&(path.length!==1||path[0]!=='decoded_tx'||rest.length!==4||checkedMark(arg,...rest)!==line))
        throw Error('Choose complete transactions before marking an output.');
      if(op==='propagate'&&(!markStep(path.at(-1))||origin!==0))
        throw Error('Propagate directly from a marked output and start the track at Genesis.');
      if(op==='allocate'){
        if(!info(path).unsigned||!arg)throw Error('Choose an unsigned count or amount to distribute.');
        checkedCapacities(arg);
      }
      if(Object.hasOwn(tracking,op)){
        if(!hasOrigin||origin!==0||!trackingMode([...path,line])||
           (op==='assign_ranges'?line!=='assign_ranges '+orderOf(line):line!==op))
          throw Error('Choose compatible input or output steps and start tracking at Genesis.');
      }
      if(op==='ledger'&&rest.length&&!satMode(arg))throw Error('Only sat tracking accepts allocation directions.');
      if(allocatable(line))orderOf(line);
      if(op==='sequence'){
        if(!['up','down'].includes(arg)||rest.length>1)throw Error('Choose a counter direction and one optional starting number.');
        if(rest.length)counterStart(rest[0]);
      }
      if(isGate(line)){
        const height=v=>/^(0|[1-9][0-9]*)$/.test(v)&&Number(v)<=2147483647;
        if(!height(arg)||(op==='since'?rest.length!==0:rest.length!==1||rest[0]!=='*'&&(!height(rest[0])||Number(rest[0])<Number(arg))))
          throw Error('Choose a valid inclusive block range.');
      }
      if(['resolve','track'].includes(op)&&(path.length!==1||path[0]!=='decoded_tx'||!operationOf(line)))throw Error('Choose Transactions before reading this protocol.');
      if(['encode','decode'].includes(op)&&(!Object.hasOwn(codecs,line)||codecs[line][0]!==info(path).type))throw Error('Choose a matching text or byte source for this conversion.');
      if(op==='link_claims'){
        if(!hasOrigin||origin!==0||!arg||rest.length)throw Error('Link claims requires complete position history from Genesis.');
        claimRules(path.at(-1),decodeReader(line));
      }
      if(op==='number_positions'){
        if(origin!==0||path.length!==1||path[0]!=='decoded_tx'||!arg||rest.length)throw Error('Number marked positions on complete transactions from Genesis.');
        global.GatewayPositionRules.decode(arg);
      }
      if(op==='memory'){
        if(!hasOrigin)throw Error('Add state from <height> immediately after blocks before using memory.');
        validateMemory(path,line);
      }
      if(['unseen','first','tally'].includes(op)&&(arg!=='by'||rest.length!==1||info(path).type!=='record'||!Object.hasOwn(recordFields(path),rest[0])))throw Error('Choose an available record field as the key.');
      if(op==='parse'){
        if(info(path).hash||!canParse(arg,info(path).type))throw Error('Choose bytes or JSON text before parsing.');
        parserRules(line);
      }
      if(op==='ledger'&&(path.length!==1||path[0]!=='decoded_tx'||!Object.hasOwn(ledgers,arg)))throw Error('Choose Transactions before tracking outputs.');
      if(op==='opcodes'){
        if(!instructionPath(path)||rest.length)throw Error('Choose a Bitcoin script before selecting opcodes.');
        selectionCodes(arg);
      }
      if(op==='instruction'&&(!instructionPath(path)||!instructionField(path[0],arg)||rest.length))throw Error('Choose a script instruction before extracting a part.');
      if(op==='field'&&info(path).type!=='record')throw Error('Choose a record before extracting a field.');
      path.push(line);
    }
    else throw new Error('Alchemy cannot edit these steps. Its saved results remain available on the timeline.');
  }
  if(!bottles.length||!equal(bottles.at(-1).path,path))throw new Error('No completed Alchemy path found.');
  checkMemoryStores(bottles.map(b=>b.path));
  return {origin,bottles};
}
const esc=x=>String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const btn=(a,label,cls='',extra='')=>'<button type="button" data-al-action="'+esc(a)+'" class="'+cls+'" '+extra+'>'+esc(label)+'</button>';
const opts=(items,sel)=>items.map(([k,n])=>'<option value="'+esc(k)+'" '+(String(sel)===k?'selected':'')+'>'+esc(n)+'</option>').join('');
const rangeTitles={sat_ranges:'Unspent ranges',historical_sat_ranges:'Ranges at creation',satline:'Range movements'};
function processTitle(step){
  const [op,mode]=words(step);
  if(op==='ledger'&&satMode(mode))return rangeTitles[mode];
  return processes[op]||friendly(op);
}
function describe(step){
  const [op,v,group]=words(step);
  if(op==='memory'){
    const rule=memoryRule(step);
    return memoryActions[rule.action]+' · '+rule.store+' by '+rule.keys.join(' + ')+(rule.value==='-'?'':' · '+rule.value)+(rule.field?' if '+rule.field+' '+rule.comparison+' '+rule.literal:'');
  }
  if(op==='structure')return decodeReader(step).name;
  if(op==='parse')return v.toUpperCase()+' · '+parserRules(step).map(f=>friendly(f.name)).join(', ');
  if(op==='opcodes'){
    const codes=selectionCodes(v);
    return !codes.length?'All opcodes':codes.length>2?codes.length+' selected':codes.map(scriptOps.name).join(' · ');
  }
  if(op==='instruction')return instructionParts[v][0];
  if(op==='field')return friendly(v);
  if(op==='assign_ranges')return orderName(orderOf(step));
  if(Object.hasOwn(tracking,op))return tracking[op][1];
  if(op==='ledger')return ledgers[v][0]+(satMode(v)?' · '+orderName(orderOf(step)):'');
  if(op==='mark'){
    const [,,,offset,length,label]=words(step);
    return label+' · output '+group+' · '+(length==='*'?'from sat '+offset:length+' sats at '+offset);
  }
  if(op==='propagate')return 'Through spends · '+orderName(orderOf(step));
  if(op==='allocate')return v.split(',').length+' destinations · '+(orderOf(step)===defaultAllocationOrder?'Default order':'Custom order');
  if(op==='resolve'||op==='track')return operationOf(step).title;
  if(op==='encode'||op==='decode')return codecs[step][2];
  if(op==='tally')return 'By '+friendly(group);
  if(op==='link_claims')return decodeReader(step).claim_pattern;
  if(op==='number_positions')return 'From Genesis';
  if(op==='unseen'||op==='first')return 'By '+friendly(group);
  if(op==='commit')return 'Chain by '+friendly(group);
  if(op==='sequence'&&group!==undefined)return (v==='up'?'Up':'Down')+' from '+group;
  if(op==='sequence')return v==='up'?'0, 1, 2, …':'−1, −2, −3, …';
  if(op==='since'||op==='between'&&group==='*')return 'From block '+v;
  if(op==='between')return v===group?'Block '+v:'Blocks '+v+'–'+group;
  if(op==='slice')return group+' bytes from '+v;
  if(op==='filter'&&v==='opcode'&&scriptOps&&['eq','ne'].includes(group)&&/^\d+$/.test(words(step)[3]))return (group==='ne'?'Exclude ':'')+scriptOps.name(Number(words(step)[3]));
  if(op==='filter'){
    const parts=words(step).slice(1),value=parts.pop(),condition=parts.pop();
    const name=parts.length?friendly(parts[0])+' ':'';
    return name+({eq:'= ',ge:'≥ ',le:'≤ ',contains:'Contains ',origin:''}[condition]??condition+' ')+value;
  }
  if(op==='range')return interval({suffix:step.slice(6)});
  if(v==='by')return 'Per '+names[group]?.toLowerCase();
  return op==='measure'?'Bytes':op==='btc'?'8 decimals':'Hash';
}
// A transaction stream may emit events at individual inputs and outputs.
// Keep its calculation level separate from the position used to display it.
function resultPosition(path,suffix=''){
  const [source,...steps]=ledgerPath(path);
  const f=field(source);
  let level=f?.level||'block',tableLevels;
  for(const step of steps){
    const [op,arg,group]=words(step);
    if(op==='ledger'){
      level='tx';
      if(arg==='spends')tableLevels=['input'];
      else if(['outputs','historical_sat_ranges','satline'].includes(arg))tableLevels=['output'];
      else if(['utxo','addresses','address_history','sat_ranges'].includes(arg))tableLevels=['input','output'];
    }else if(['min','max','count','sum'].includes(op)||op==='commit'){
      level=op==='commit'?'block':group;
      tableLevels=undefined;
    }
  }
  if(suffix)return {level:suffix==='running'?'running':'interval',label:'Block range',keys:'Start height → End height · End block hash'};
  const positions=tableLevels||[level];
  const side=positions.join('/');
  const parts=['Block height + hash'];
  if(level!=='block')parts.push('Transaction index + ID');
  if(side==='input/output')parts.push('Spending input or created output index');
  else if(level==='token'){
    if(f?.parent==='witness')parts.push('Input index','Witness item index');
    else if(f?.parent)parts.push(names[f.parent]+' index');
    else parts.push('Source script');
    parts.push('Instruction index');
  }else if(level==='witness')parts.push('Input index','Witness item index');
  else if(side==='input'||side==='output')parts.push(names[side]+' index');
  return {level,tableLevels,label:side==='input/output'?'Input or output':names[side],keys:parts.join(' → ')};
}
function interval(b){
  if(!b.suffix){
    const position=resultPosition(b.path);
    if(position.level==='token'&&b.path.some(s=>s.startsWith('structure ')))return 'Per match';
    return 'Per '+position.label.toLowerCase();
  }
  if(b.suffix==='running')return ranges.running;
  if(b.suffix==='every 2016')return ranges.difficulty;
  if(b.suffix==='every 210000')return ranges.halving;
  return 'Every '+Number(words(b.suffix)[1]).toLocaleString('en-US')+' blocks';
}
function mount({root,preview,validateText,page,save,addTrack,list,load,onActivity,getHeight,openResults,coverage,previewSaved}){
  const doc=root.ownerDocument;
  const el=doc.createElement('div');el.className='alchemy-lab';
  root.append(el);
  const q=sel=>el.querySelector(sel),id=n=>q('#al-'+n),action=n=>q('[data-al-action="'+n+'"]');
  const start=Math.max(0,Number(getHeight?.())||0);
  el.setAttribute('role','region');el.setAttribute('aria-label','Alchemy');
  function tool(action,long,short,extra=''){
    return '<button type="button" data-al-action="'+action+'" title="'+long+'" aria-label="'+long+'" '+extra+'><span class="al-long-label">'+long+'</span><span class="al-short-label">'+short+'</span></button>';
  }
  el.innerHTML=
    '<div role="group" class="al-bottom" aria-label="Recipe controls">'+
    '<div class="al-row al-file">'+btn('new','New')+tool('library','Open recipe','Open')+
    '<input id="al-title" aria-label="Recipe name" maxlength="80" placeholder="Name your recipe">'+
    '<button type="button" data-al-action="fingerprint" aria-haspopup="dialog" aria-label="Recipe fingerprint" aria-controls="al-fingerprint">'+
      '<svg viewBox="0 0 24 24" width="19" height="19" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true">'+
      '<path d="M3 9a9.5 9.5 0 0 1 18 1M5 20c1-2 1.2-4.6 1.2-8a5.8 5.8 0 0 1 11.6 0c0 2.8-.3 5.4-1.1 8M2.6 16l.3-3m5.5 9c1-2.4 1.4-6.2 1.4-10a2.2 2.2 0 0 1 4.4 0c0 3.6-.5 7.5-1.5 10m8-5 .4-4"/></svg></button></div>'+
    '<div class="al-row al-save">'+tool('save','Save recipe','Save')+tool('add','Save and add to timeline','Save + timeline','class="primary"')+'</div>'+
    '<div class="al-row al-views">'+tool('preview','Test results','Results','aria-controls="al-drawer"')+tool('code','Recipe text','Text','aria-controls="al-drawer"')+'</div>'+
    '<div class="al-state"><label title="Run consecutive blocks from this height">Track start <input id="al-origin" type="number" min="0" value="0"></label></div>'+
    '<div class="al-row al-scope"><label>From <input type="number" min="0" id="al-from" value="'+start+'"></label><label>To <input type="number" min="0" id="al-to" value="'+start+'"></label>'+
    btn('test','Run test','primary','title="Test up to 32 consecutive blocks. Missing blocks are fetched temporarily."')+'</div></div>'+
    '<div id="al-history" hidden></div>'+
    '<div id="al-alert" role="status" hidden></div><div class="al-workspace"><div class="al-scene"><canvas class="al-sky" aria-hidden="true"></canvas><div class="al-viewbar"><div class="al-route"></div></div><div class="al-scroll"><div class="al-tree"></div></div></div>'+
    '<div class="al-controls"></div>'+
    '<section class="al-drawer" id="al-drawer" aria-label="Alchemy results" hidden><div class="al-tools"><div class="al-summary" role="status"></div>'+
    btn('collapse','Collapse ↓','','aria-label="Collapse results"')+'</div><div class="al-result"></div></section></div>'+
    '<div class="al-live" hidden></div>'+
    '<dialog id="al-fingerprint" aria-labelledby="al-fingerprint-title">'+
      '<h2 id="al-fingerprint-title">Recipe fingerprint</h2>'+
      '<p id="al-fingerprint-scope"></p>'+
      '<label for="al-fingerprint-value">SHA-256</label>'+
      '<textarea id="al-fingerprint-value" rows="3" spellcheck="false" readonly></textarea>'+
      '<p>Only collected branches count. The recipe name, save ID and test range are excluded.</p>'+
      '<div class="al-row"><span id="al-fingerprint-status" role="status"></span>'+
      '<button type="button" id="al-close-fingerprint" autofocus>Close</button>'+
      '<button type="button" id="al-copy-fingerprint" class="primary">Copy hash</button></div></dialog>';
  const identity=id('fingerprint'),digestBox=id('fingerprint-value');
  identity.addEventListener('click',event=>event.stopPropagation());
  identity.addEventListener('keydown',event=>event.stopPropagation());
  id('close-fingerprint').onclick=()=>identity.close();
  let fingerprintCopy=0;
  id('copy-fingerprint').onclick=async()=>{
    const status=id('fingerprint-status'),attempt=++fingerprintCopy;
    status.textContent='';
    try{
      await global.navigator.clipboard.writeText(digestBox.value);
      if(identity.open&&attempt===fingerprintCopy)status.textContent='Copied';
    }catch{
      if(!identity.open||attempt!==fingerprintCopy)return;
      digestBox.focus();digestBox.select();
      status.textContent='Hash selected. Use Copy.';
    }
  };
  async function showFingerprint(ticket){
    const recipe=current();
    const result=await fingerprint(recipe);
    if(ticket!==openTicket||!visible||recipe!==current()||textDraft||!identity.isConnected)return;
    id('fingerprint-scope').textContent=result.local?
      'Local fingerprint. This recipe pins a saved collection by its local ID and revision.':
      'Portable fingerprint. Matching hashes identify the same normalized recipe text.';
    // Permission prompts can outlive the dialog that requested the copy.
    fingerprintCopy++;
    digestBox.value=result.sha256;
    id('fingerprint-status').textContent='';
    identity.showModal();
  }
  // A separate, inert layer lets bubbles travel just ahead of the drawer edge.
  const workspace=q('.al-workspace'),fizz=doc.createElement('div');
  fizz.className='al-fizz';
  fizz.setAttribute('aria-hidden','true');
  const front=doc.createElement('div');
  front.className='al-front';
  const liquid=doc.createElement('canvas');
  liquid.className='al-liquid';
  fizz.append(liquid,front);workspace.append(fizz);
  let liquidFrame=0;
  function stopLiquid(){
    cancelAnimationFrame(liquidFrame);
    liquidFrame=0;
    liquid.width=0;
  }
  function drawLiquid(now){
    if(!workspace.classList.contains('al-testing')||!workspace.isConnected)return;
    liquidFrame=requestAnimationFrame(drawLiquid);
    const w=fizz.clientWidth,h=fizz.clientHeight;
    if(!w||!h)return;
    // Follow the interpolated progress edge, including when a run pauses for a block.
    const y=front.getBoundingClientRect().top-fizz.getBoundingClientRect().top;
    const scale=Math.min(global.devicePixelRatio||1,1.5);
    if(liquid.width!==Math.round(w*scale)||liquid.height!==Math.round(h*scale)){
      liquid.width=Math.round(w*scale);liquid.height=Math.round(h*scale);
    }
    const g=liquid.getContext('2d'),t=now/1000;
    g.setTransform(scale,0,0,scale,0,0);g.clearRect(0,0,w,h);
    const wave=x=>y+4*Math.sin(x*.019+t*2.7)+2.5*Math.sin(x*.037-t*3.4)+1.6*Math.cos(x*.062+t*1.8);
    const pool=new Path2D();
    pool.moveTo(0,wave(0));
    for(let x=5;x<w;x+=5)pool.lineTo(x,wave(x));
    pool.lineTo(w,wave(w));pool.lineTo(w,h+12);pool.lineTo(0,h+12);pool.closePath();
    const wash=g.createLinearGradient(0,y,0,h+12);
    wash.addColorStop(0,'#39dfc889');wash.addColorStop(.16,'#0bb5ac70');
    wash.addColorStop(.68,'#067e96a8');wash.addColorStop(1,'#07567ec7');
    g.fillStyle=wash;g.fill(pool);
    g.strokeStyle='#a1fff1cc';g.lineWidth=1.6;g.stroke(pool);
    g.save();g.clip(pool);
    // Seed independent bubble columns from the floor. Clip each at the moving surface.
    const count=Math.max(42,Math.min(240,Math.round(w*h/4600)));
    for(let i=0;i<count;i++){
      const r=1.2+((i*47)%31)**2/115;
      const lift=(t*(42+r*11)+(i*.618034%1)*(h+20))%(h+20);
      const cy=h+9-lift;
      if(cy<y-18)continue;
      const cx=w*((i*.41421356)%1)+Math.sin(t*2.5+i*7)*5+Math.cos(t+i)*8;
      g.globalAlpha=Math.min(1,lift/22)*(.45+.5*(i%7)/6);
      g.beginPath();g.arc(cx,cy,r,0,Math.PI*2);
      g.fillStyle='#73fff32e';g.fill();g.strokeStyle='#a5fff3b8';g.lineWidth=.9;g.stroke();
      if(r>3){
        g.beginPath();g.arc(cx-r*.28,cy-r*.38,r*.22,0,Math.PI*2);
        g.fillStyle='#efffffe0';g.fill();
      }
    }
    g.restore();
  }
  function startFizz(){
    if(global.matchMedia?.('(prefers-reduced-motion: reduce)').matches)return;
    if(!front.childElementCount){
      for(let i=0;i<42;i++){
        const bubble=doc.createElement('i');
        bubble.style.cssText='left:'+((i+.5)*100/42)+'%;--size:'+(4+i*17%13)+'px;--lag:-'+(i*137%1100)+'ms;--drift:'+((i*13%31)-15)+'px;--lift:-'+(40+i*23%78)+'px';
        front.append(bubble);
      }
    }
    front.style.setProperty('--al-surface-y','100%');
    workspace.classList.add('al-testing');
    liquidFrame=requestAnimationFrame(drawLiquid);
  }
  fizz.addEventListener('animationend',e=>{
    if(e.animationName==='al-surface')workspace.classList.remove('al-revealing');
  });
  let drawerOpen=false,textDraft=null;
  let path=[],bottles=[],panel='continue',group='Block',view='preview',result=null,saved=null,active='',busy=false,visible=false,op='',picked=-1,dirty=false;
  let nodes=[],track=null,lastActivity='',lastTest='',pageTicket=0;
  const stage=q('.al-tree'),controls=q('.al-controls'),alert=id('alert');
  // Trace the actual glass ports after layout. The overlay never takes a
  // pointer event or participates in sizing the recipe, including while panning.
  function pipeRect(node){
    const rect=node.getBoundingClientRect(),z=zoomLevel();
    return z===1?rect:new DOMRect(rect.left/z,rect.top/z,rect.width/z,rect.height/z);
  }
  // A run over one row has a single horizontal rail, even when labels,
  // vessel shapes or zoom give the two necks slightly different heights.
  // Only a real fork (or a side-facing menu) needs an intermediate turn.
  function glassRun(x,y,level,end,bottom,rail,turn,radius,sameRow){
    const menu=rail===null;
    if(!menu&&(sameRow||Math.abs(level-rail)<1))level=rail=Math.min(level,rail);
    const target=rail??bottom;
    const up=Math.max(0,Math.min(radius,y-level,turn-x));
    const down=menu?0:Math.max(0,Math.min(radius,bottom-target,(end-turn)/2));
    let d='M'+x+' '+y+' V'+(level+up)+' Q'+x+' '+level+' '+(x+up)+' '+level;
    if(target!==level){
      const r=Math.max(0,Math.min(radius,end-turn-down,turn-x-up,Math.abs(target-level)/2));
      const dy=Math.sign(target-level)*r;
      d+=' H'+(turn-r)+' Q'+turn+' '+level+' '+turn+' '+(level+dy)+
        ' V'+(target-dy)+' Q'+turn+' '+target+' '+(turn+r)+' '+target;
    }
    return d+' H'+(end-down)+(menu?'':' Q'+end+' '+target+' '+end+' '+(target+down)+' V'+bottom);
  }
  function pipework(){
    const bounds=pipeRect(stage);
    if(!bounds.width||!bounds.height)return;
    if(stage.classList.contains('ab-bench'))return benchPipes(bounds);
    const routes=[],streams=[],joints=[];
    function port(branch,out){
      const owner=branch.firstElementChild;
      const art=owner.querySelector('.al-vessel > :is(canvas,.al-glass,.al-glyph)');
      const box=pipeRect((art||owner));
      const x=box.left-bounds.left,y=box.top-bounds.top,w=box.width,h=box.height;
      // Menus have no neck. End the spur at the edge of their panel.
      if(!art)return [x,y+h/2,null];
      const side=out?1:-1;
      const rail=Math.max(4,pipeRect(art.parentElement).top-bounds.top-4);
      if(art.matches('.al-glass')){
        const scale=Math.min(w/56,h/66);
        return [x+w/2+side*4*scale,y+h/2-20*scale,rail];
      }
      if(art.matches('canvas')){
        const kind=art.dataset.kind;
        const rim=kind==='filter'||kind==='first'?39:kind==='out'?23:33;
        return [x+w/2+(kind==='out'?0:side*w*.045),y+h*rim/150,rail];
      }
      return [x+w/2+side*4,y+2,rail];
    }
    function connect(branch,depth){
      const fork=branch.querySelector(':scope > .al-fork');
      if(!fork)return;
      const [x,y,level]=port(branch,true);
      const turn=pipeRect(fork.firstElementChild).left-bounds.left;
      for(const child of fork.children){
        const [end,bottom,rail]=port(child,false);
        const d=glassRun(x,y,level,end,bottom,rail,turn,10,fork.childElementCount===1);
        const paths=parts=>parts.map(part=>'<path class="al-tube-'+part+'" d="'+d+'" pathLength="100"/>').join('');
        routes.push('<g class="al-tube">'+paths(['rim','glass','liquid','glint'])+'</g>');
        // Keep moving liquid above the shared manifold even on the first branch.
        if(rail!==null)streams.push('<g class="al-stream'+(child.classList.contains('al-pouring')?' al-feed-now':'')+'" style="--order:'+depth+'">'+paths(['fill','drop'])+'</g>');
        joints.push('<circle cx="'+end+'" cy="'+bottom+'" r="3.2"/>');
        connect(child,depth+1);
      }
      joints.push('<circle cx="'+x+'" cy="'+y+'" r="3.2"/>');
    }
    for(const root of stage.querySelectorAll(':scope > .al-fork > .al-branch'))connect(root,0);
    const layer=stage.querySelector('.al-pipework');
    if(layer){
      const markup=routes.join('')+streams.join('')+'<g fill="#28444e" stroke="#e4b46f" stroke-width="1.6">'+joints.join('')+'</g>';
      if(layer._routeMarkup!==markup){layer.innerHTML=markup;layer._routeMarkup=markup}
    }
  }
  const tubeObserver=new ResizeObserver(pipework);
  tubeObserver.observe(stage);
  q('.al-workspace').before(q('.al-live'));
  const current=()=>compile(bottles,Number(id('origin').value));
  const exact=()=>saved&&saved.title===id('title').value.trim()&&saved.recipe.trim()===current().trim();
  const message=(t='',bad=false)=>{alert.hidden=!t;alert.textContent=t;alert.classList.toggle('al-error',bad)};
  const clearTest=()=>{result=null;lastTest='';pageTicket++};
  function change(){dirty=true;clearTest();message()}
  let pulseTicket=0;
  function pulse(){
    if(!visible||global.matchMedia?.('(prefers-reduced-motion: reduce)').matches)return;
    stage.querySelectorAll('.al-arriving,.al-pouring').forEach(e=>e.classList.remove('al-arriving','al-pouring'));
    stage.classList.remove('al-pulse');void stage.offsetWidth;stage.classList.add('al-pulse');
    const start=performance.now(),ticket=++pulseTicket;
    const vessels=Array.from(stage.querySelectorAll('.al-vessel canvas,.ab-art canvas'));
    function bubble(now){
      if(ticket!==pulseTicket||!visible)return;
      let unfinished=false;
      for(const c of vessels){
        if(!stage.contains(c))continue;
        const v=c.parentElement,phase=(now-start-Number(v.style.getPropertyValue('--order'))*180)/880;
        if(phase<1)unfinished=true;
        if(phase>=0)glass(c,c.dataset.kind,true,v.getAttribute('aria-pressed')==='true',Math.min(1,phase));
      }
      if(unfinished)requestAnimationFrame(bubble)
    }
    requestAnimationFrame(bubble);
  }
  // Opening an ancestor of a collected field is navigation. It must not
  // silently replace a recipe test with a preview of the whole ancestor.
  function browsingParent(){
    const parent=path.length===1&&owner.get(path[0]);
    return parent&&bottles.some(b=>lineage(groupFor(field(b.path[0]))).includes(parent));
  }
  function trackingHistory(){
    const steps=new Set([path,...bottles.map(b=>b.path)].flatMap(p=>p.filter(s=>positionStep(s)||s==='track inscriptions')));
    const summary=id('history');
    summary.hidden=!steps.size;
    if(!steps.size){summary.textContent='';return}
    const starts=[...new Set([...steps].map(step=>{
      if(!positionStep(step))return 767430;
      const rules=global.GatewayPositionRules.decode(words(step)[1]);
      return Math.max(rules.start,rules.number_from||0);
    }))].sort((a,b)=>a-b);
    const heights=starts.map(h=>Number(h).toLocaleString('en-US')).join(', ');
    summary.textContent='Run Test needs spend history from Genesis. The timeline can resume from a matching checkpoint. Matches can receive numbers from '+(starts.length===1?'block ':'blocks ')+heights+'.';
  }
  function actions(){
    updateStages();
    trackingHistory();
    const done=!textDraft&&!paused.size&&panel!=='reader'&&panel!=='parser'&&bottles.length>0&&!!id('title').value.trim();
    // New recipes have one creation action. Editing a saved recipe must
    // respect a track that the user has deliberately removed.
    action('save').hidden=!saved?.id&&!!addTrack;
    action('save').disabled=busy||!done||!!exact();
    action('add').disabled=busy||!done;
    const add=action('add'),unchanged=exact();
    add.title=add.querySelector('.al-long-label').textContent=unchanged?'Add to timeline':'Save and add to timeline';
    add.setAttribute('aria-label',add.title);
    add.querySelector('.al-short-label').textContent=unchanged?'Add to timeline':'Save + timeline';
    const unsaved=unfinishedPaths().length;
    action('save').title=unsaved?'Save collected branches only. Temporary flasks stay on the bench.':'Save recipe';
    if(unsaved)add.title+=' · Only collected branches go on the timeline';
    action('test').disabled=busy||!!textDraft||paused.size>0||((!path.length||scriptPopup())&&!bottles.length&&!unsaved);
    action('new').disabled=action('library').disabled=busy;
    const hashButton=action('fingerprint');
    hashButton.disabled=busy||!!textDraft||!bottles.length;
    hashButton.title=textDraft?'Apply or revert recipe text first':!bottles.length?'Collect a result to identify the recipe':'Recipe fingerprint (SHA-256)';
    action('code').classList.toggle('al-text-pending',!!textDraft);
    action('code').title=textDraft?'Recipe text has unapplied changes':'Recipe text';
    if(textDraft)action('save').title=action('add').title='Apply or revert your recipe text first.';
    if(id('recipe-text')){
      const summary=q('.al-summary');
      const status=busy&&active==='apply-text'?'Checking recipe…':textDraft?'Unapplied changes':'Recipe text';
      if(summary.textContent!==status)summary.textContent=status;
      id('recipe-text').readOnly=busy;
      action('apply-text').disabled=action('revert-text').disabled=busy||!textDraft;
      action('copy').disabled=busy||!id('recipe-text').value.trim();
    }
    q('.al-state').hidden=!needsState({path})&&!hasStatefulPath();
    id('title').disabled=id('origin').disabled=id('from').disabled=id('to').disabled=busy;
    if(fromGenesis(path)||tips.some(fromGenesis)||bottles.some(b=>fromGenesis(b.path)))id('origin').disabled=true;
    controls.inert=stage.inert=busy;
    action('test').textContent=busy&&active==='test'?'Testing…':'Run test';
  }
  function vessel(a,kind,label,sub,selected,depth){
    return '<button type="button" class="al-vessel" data-al-action="'+a+'" aria-pressed="'+selected+'" style="--order:'+depth+'"><canvas aria-hidden="true" data-kind="'+kind+'"></canvas><span>'+esc(label)+'</span><small>'+esc(sub)+'</small></button>';
  }
  let replacing='',arrival='';
  const pending=new Set();
  let opcodeDraft;
  const scriptGroup=g=>!!whole[g]&&instructionPath([whole[g]]);
  const scriptPopup=()=>panel==='script-parts'||(panel==='opcodes'&&opcodeDraft?.bench);
  // Keep the script in Extract. Each selected opcode adds a sibling filter
  // to this precise Process path (including preceding height/record filters).
  function pickScript(){
    const existing=new Set();
    for(const branch of stageModel().steps){
      if(branch.length!==path.length+1||!prefix(path,branch)||!branch.at(-1).startsWith('opcodes '))continue;
      for(const code of selectionCodes(words(branch.at(-1))[1]))existing.add(code);
    }
    pending.clear();picked=-1;
    opcodeDraft={bench:true,existing,selected:new Set()};
    panel='opcodes';render();id('op-search').focus({preventScroll:true});
  }
  function availableParts(step){
    const codes=step?selectionCodes(words(step)[1]):[];
    const pushes=!codes.length||codes.some(n=>n<=78);
    const prefix=!codes.length||codes.some(n=>n>=76&&n<=78);
    return [...(pushes?['push','push_length']:[]),...(prefix?['push_prefix']:[]),
      'opcode','token_bytes','token_offset','token_length','token_index'];
  }
  function openParts(p){
    path=p.slice();group=groupFor(field(p[0]));unpackAt='';fieldSearch='';
    panel='script-parts';render();
    controls.querySelector('button:not(:disabled)')?.focus({preventScroll:true});
  }
  function openOpcodes(key,editing=false){
    const step=editing?path.at(-1):'opcodes all';
    opcodeDraft={key,editing,back:panel,selected:new Set(selectionCodes(words(step)[1]))};
    panel='opcodes';render();
    id('op-search').focus({preventScroll:true});
  }
  function updateOpcodeList(search=false){
    const {selected}=opcodeDraft,query=id('op-search').value.trim().toLowerCase();
    const exact=scriptOps.parse(query);
    const list=id('op-list');
    let count=0;
    for(const row of list.children){
      const n=Number(row.dataset.code);
      row.hidden=!!query&&n!==exact&&!row.dataset.terms.includes(query);
      if(!row.hidden)count++;
      const existing=opcodeDraft.existing?.has(n);
      row.disabled=!!existing;
      row.setAttribute('aria-pressed',String(existing||selected.has(n)));
    }
    if(search)list.scrollTop=0;
    id('op-empty').hidden=count>0;
    if(opcodeDraft.bench)action('all-opcodes').disabled=!selected.size;
    else action('all-opcodes').setAttribute('aria-pressed',String(!selected.size));
    id('op-chosen').innerHTML=[...selected].map(n=>btn('drop-opcode:'+n,scriptOps.name(n)+' ×','','aria-label="Remove '+scriptOps.name(n)+'"')).join('');
    id('op-count').textContent=selected.size?selected.size+' selected':opcodeDraft.bench?'Choose opcodes':'All opcodes';
    if(opcodeDraft.bench)controls.querySelector('[data-al-action="add-picks"]').disabled=!selected.size;
  }
  function opcodePicker(header){
    const buttons=Object.entries(opcodeNames).map(([key,name])=>{
      const n=Number(key),hex='0x'+n.toString(16).padStart(2,'0'),hint=scriptOps.describe(n);
      return '<button type="button" data-al-action="pick-opcode:'+key+'" data-code="'+key+'" data-terms="'+
        esc([name,hex,key,hint].join(' ').toLowerCase())+'"><strong>'+esc(name)+'</strong><span>'+key+' · '+hex+'</span><small>'+esc(hint)+'</small></button>';
    });
    controls.innerHTML=header(opcodeDraft.bench?'Filter opcodes':'Choose opcodes',btn('back-opcodes',opcodeDraft.bench?'Cancel':'Back'))+
      '<div class="al-op-search"><input id="al-op-search" type="search" placeholder="Find by name, number or hex" aria-label="Find opcodes" spellcheck="false" autocomplete="off">'+
      btn('all-opcodes',opcodeDraft.bench?'Clear':'All opcodes')+'</div><div id="al-op-chosen" aria-label="Selected opcodes"></div>'+
      '<div id="al-op-list" role="group" aria-label="Bitcoin Script opcodes">'+buttons.join('')+'</div>'+
      '<p id="al-op-empty" hidden>No matching opcodes. Try a name like OP_RETURN.</p>'+
      (opcodeDraft.bench?btn('other-filter','More filters','ab-other-filter'):'')+
      '<div class="al-add-row"><span id="al-op-count" role="status"></span>'+btn('add-picks',opcodeDraft.editing?'Update':'Add','primary')+(opcodeDraft.editing||opcodeDraft.bench?'':btn('add-and-collect','Add and collect'))+'</div>';
    updateOpcodeList();
  }
  // Each group has one enclosing Bitcoin record. Keep this presentation path
  // separate from the recipe instructions so existing saves round trip.
  const parentOf={Raw:'Block',Decoded:'Block',Derived:'Block',Header:'Block',Transaction:'Block',Input:'Transaction',Output:'Transaction',Witness:'Input','Input script':'Input','Output script':'Output','Witness script candidate':'Witness'};
  const titles={Collected:'Saved vial',Raw:'Raw bytes',Decoded:'Fields',Derived:'Derived fields',Block:'Blocks',Header:'Header',Transaction:'Transactions',Input:'Inputs',Output:'Outputs',Witness:'Witness items','Input script':'Input script','Output script':'Output script','Witness script candidate':'Candidate script'};
  const lineage=g=>parentOf[g]?[...lineage(parentOf[g]),g]:[g];
  // One whole-record ingredient per vessel. Child paths are presentation
  // only, so drilling down never requires storing a copy of each ancestor.
  const whole={Raw:'raw_block',Decoded:'stored_block',Derived:'derived_block',Header:'decoded_header',
    Transaction:'decoded_tx',Input:'decoded_input',Output:'decoded_output',Witness:'decoded_witness',
    'Input script':'decoded_input_script','Output script':'decoded_output_script','Witness script candidate':'decoded_witness_script'};
  const owner=new Map(Object.entries(whole).map(([g,key])=>[key,g]));
  const derived=f=>!savedInput(f.id)&&!f.hidden&&fieldSection(f.id).startsWith('Derived');
  // Recipes identify projections by stable keys. The shelf and graph use the
  // Bitcoin record that owns the value, independent of its storage format.
  function groupFor(f){
    if(savedInput(f.id))return 'Collected';
    if(f.sourceOf)return groupFor(field(f.sourceOf));
    if(owner.has(f.id))return owner.get(f.id);
    if(f.id==='block_hash')return 'Header';
    if(f.level==='token')return f.group;
    if(derived(f)||f.sourceBytes)return f.group;
    if(/_(offset|length|bytes)$/.test(f.id)||f.id==='witness_encoded')return 'Raw';
    if(f.id==='decoded_block')return 'Decoded';
    return f.group;
  }
  // The same inventory drives the menu and its shelf. Never show an empty category.
  const categories={check:'Check',measure:'Measure',hash:'Hash',calculate:'Calculate',encode:'Encode',decode:'Decode',track:'Track'};
  const fieldCategory=f=>f.type==='bool'?'check':
    ['block_hash','txid','wtxid'].includes(f.id)?'hash':
    ['block_size','block_weight','tx_weight','stripped_size','tx_length'].includes(f.id)?'measure':
    f.id==='tx_stripped_bytes'?'encode':'calculate';
  const blockParts=['decoded_header','transaction_count','decoded_tx'];
  const blockRecord=p=>p.length===1&&p[0]==='stored_block';
  const isPart=p=>p.length===1&&blockParts.includes(p[0]);
  const headerContext=k=>['height','halving_era','difficulty_period','subsidy_sats','block_hash'].includes(k);
  const fieldLabel=f=>({stored_block:'Combined block record',stripped_size:'Size without witness',tx_length:'Full size',coinbase:'Is coinbase?',has_witness:'Has witness?'})[f.id]||f.label;
  function offerings(p){
    const root=!p.length,x=root?info(['raw_block']):info(p);
    const source=root||p.length===1&&p[0]==='stored_block'?'Block':p.length===1&&owner.get(p[0]);
    const byCategory={};
    const add=(category,item)=>(byCategory[category]??=[]).push(item);
    if(source){
      for(const f of fields()){
        if(derived(f)&&(f.group===source||source==='Header'&&headerContext(f.id)||source==='Raw'&&f.group==='Block'||source==='Derived'&&f.group==='Block'))
          add(fieldCategory(f),{field:f});
      }
    }else if(instructionPath(p)){
      for(const [key,[title,hint]] of Object.entries(instructionParts)){
        const f=instructionField(p[0],key);
        if(derived(f))add(fieldCategory(f),{action:'instruction:'+key,title,hint});
      }
    }
    const op=(category,key,hint)=>add(category,{action:'op:'+key,title:parserLabels[key]||processes[key],hint});
    if(root||source==='Transaction'||source==='Output')op('track','mark','Label an output or a range of sats within it');
    if(positionStep(p.at(-1))&&protocols?.linkConfig&&global.GatewayPositionRules.decode(words(p.at(-1))[1]).parent_tag)
      op('check','link_claims','Verify parent registration, its spend, the target count and the first valid claim');
    if(markStep(p.at(-1)))add('track',{action:'propagate',title:'Propagate',hint:'Follow the marked sats through later spends from Genesis'});
    if(root||source==='Transaction'){
      // Protocol recipes live in the library. Only Bitcoin sources belong here.
      const lookup=operations.prevouts;
      if(lookup)add('track',{action:'operation:prevouts',title:lookup.title,hint:lookup.description});
      if(global.GatewayPositionRules)op('track','number_positions','Follow positions through spends and assign numbers using your rules');
    }
    if(source==='Input')op('track','inputs',tracking.inputs[1]+'. Uses transaction history from Genesis.');
    if(p[0]==='decoded_output'||p[1]==='outputs')for(const key of ['derive_address','assign_ranges','remove_spent','movements','creation_status']){
      if(trackingMode([...p,key]))op('track',key,tracking[key][1]+(p.length===1?'. Uses transaction history from Genesis.':''));
    }
    if(completeWitness(p))op('decode','structure','Match instructions and read fields');
    if(x.type==='record'){
      op('check','unseen','Return true the first time each key appears and false when it repeats');
      op('calculate','tally','Count each distinct key across blocks');
      if(p.at(-1).startsWith('first by ')&&scriptReader(p.slice(0,-1))&&recordFields(p)[words(p.at(-1))[2]]==='number')
        op('hash','commit','Chain the first matches in block order');
    }
    add('calculate',{action:'sequence:up',title:'Count up',hint:'Number each row from 0, then 1, 2, …'});
    add('calculate',{action:'sequence:down',title:'Count down',hint:'Number each row from −1, then −2, −3, …'});
    if(x.numeric)op('calculate','sum','Add values');
    if(x.unsigned)op('calculate','allocate','Share each value across destinations and keep the remainder');
    if(x.groups.length){
      op('calculate','count','Number of rows');
      if(x.numeric){op('calculate','min','Smallest value');op('calculate','max','Largest value')}
    }
    if(x.type==='sats')op('calculate','btc','Display satoshis in BTC');
    if(x.type==='hex'){
      if(!root)op('measure','measure','Number of bytes');
      op('hash','hash256',root?'Hash every block byte, including transactions':'Hash the bytes twice');
    }
    if(!source||x.type==='hex'){
      // Whole records are already structured. Their internal presentation
      // text is not user-supplied Base64 or hexadecimal.
      for(const [step,[type,,title,hint]] of Object.entries(codecs)){
        if(x.type===type)add(words(step)[0],{action:'codec:'+step,title,hint});
      }
    }
    if(!x.hash){
      for(const format of Object.keys(parserLabels))if(canParse(format,x.type))
        op('decode',format,format==='json'?'Read named values from JSON':'Read binary maps and arrays');
    }
    return byCategory;
  }
  function categoryButtons(p){
    const available=offerings(p);
    return Object.entries(categories).filter(([key])=>available[key]).map(([key,label])=>
      btn(key,label,'al-category','title="'+esc(available[key].map(item=>item.title||fieldLabel(item.field)).join(' · '))+'"')).join('');
  }
  const direct=key=>bottles.findIndex(b=>b.path.length===1&&b.path[0]===key&&!b.suffix);
  const badge=key=>direct(key)>=0?'<span class="al-seal">Kept</span>':'<span class="al-pass">Refine</span>';
  // Removing the last child leaves its source on the bench. A draft tip
  // has no collection, so it never changes the saved recipe or its test.
  let tips=[];
  const tipNames=new Map();
  function unfinishedPaths(){
    return tips.filter(t=>!bottles.some(b=>leadsTo(t,visualPath(b))));
  }
  function hasDraft(){
    return !!textDraft||paused.size||dirty||pending.size||unfinishedPaths().length>0;
  }
  function hasStatefulPath(){
    return bottles.some(needsState)||tips.some(path=>needsState({path}));
  }
  const within=(g,p)=>p.length&&lineage(groupFor(field(p[0]))).includes(g);
  // Whole records are temporary endpoints. Choosing a descendant narrows
  // that branch, while unrelated inputs keep their original ordering.
  function leadsTo(p,q){
    if(prefix(p,q))return true;
    if(p.length!==1||!owner.has(p[0]))return false;
    if(['raw_block','stored_block'].includes(p[0]))return true;
    return within(owner.get(p[0]),q);
  }
  function restoreParent(p){
    const g=owner.get(p[0]);
    const parent=g?parentOf[g]:groupFor(field(p[0]));
    const prev=p.length>1?p.slice(0,-1):whole[parent]?[whole[parent]]:null;
    if(!prev||['raw_block','stored_block','derived_block'].includes(prev[0])&&prev.length===1)return;
    if(!stageModel().sources.some(s=>leadsTo(prev,s)))keepTip(prev);
  }
  function removeSource(p,label){
    const affected=bottles.filter(b=>dependsOn(visualPath(b),p));
    const branches=tips.filter(t=>dependsOn(t,p)&&!equal(t,p));
    if((affected.length||branches.length)&&!global.confirm('Remove '+label+' and its connected branches? '+(affected.length?'This removes '+affected.map(b=>b.name).join(', ')+' from your draft. ':'')+'Untick the input in Extract instead to pause it.'))return;
    bottles=bottles.filter(b=>!affected.includes(b));
    tips=tips.filter(t=>!dependsOn(t,p));
    paused.delete(JSON.stringify(p));pending.clear();picked=-1;path=[];panel='rest';
    restoreParent(p);
    unpackAt='';group='Block';fieldSearch='';
    if(affected.length)change();else clearTest();
    render();
  }
  // Changing an input must never drop a saved output or an operation silently.
  // Existing recipes can still load with their original branches untouched.
  function canNarrow(next){
    const conflict=p=>{
      if(blockRecord(p)&&isPart(next))return false;
      const src=nativeInput(p)||sourcePath(p);
      return !equal(src,next)&&leadsTo(src,next);
    };
    const affected=bottles.filter(b=>conflict(visualPath(b)));
    const steps=tips.filter(t=>conflict(t)&&t.length>sourcePath(t).length);
    if(!affected.length&&!steps.length)return true;
    const detail=affected.length?'collections '+affected.map(b=>b.name).join(', '):'connected calculations';
    if(!global.confirm('Extracting this field replaces the whole input and removes its '+detail+' from this draft. Continue?'))return false;
    bottles=bottles.filter(b=>!affected.includes(b));
    tips=tips.filter(t=>!steps.includes(t));
    if(affected.length)change();
    return true;
  }
  function keepTip(p){
    if(!p.length||tips.some(t=>leadsTo(p,t)))return;
    tips=tips.filter(t=>!leadsTo(t,p));tips.push(p.slice());
  }
  // Each station projects the same draft. Switching views never compiles a
  // replacement recipe or changes the order in which collections execute.
  const stageBar=doc.createElement('div'),review=doc.createElement('section');
  stageBar.className='al-stages';stageBar.setAttribute('aria-label','Recipe workspaces');
  review.className='al-review';review.hidden=true;review.id='al-stage-review';
  workspace.before(stageBar);workspace.prepend(review);
  const stageLabels=['Extract','Process','Collect'];
  let reviewIndex=-1,reviewVersion=0;
  const paused=new Map();
  // Legacy calculations have a native field key in recipe text. Supply
  // their Bitcoin parent on the bench without adding a collection.
  const nativeInput=p=>{
    const f=field(p[0]);
    if(!f||!derived(f))return null;
    if(f.group==='Block')return [headerContext(f.id)?whole.Header:whole.Raw];
    return [whole[groupFor(f)]||whole.Raw];
  };
  const dependsOn=(p,source)=>prefix(source,p)||blockRecord(p)&&isPart(source)||!!(nativeInput(p)&&equal(nativeInput(p),source));
  const blocked=p=>[...paused.values()].some(source=>dependsOn(p,source));
  const pauseLabel=p=>fieldLabel(field(p[0]))+(p.length>1?' · '+describe(p.at(-1)):'');
  // Re-selecting a station must not rebuild the bench, close the active
  // vessel or re-centre the pipework under a stationary pointer.
  function selectInstrument(index){
    if(index===reviewIndex)return;
    chooseStage(index);
  }
  const apparatus=global.GatewayAlchemyApparatus?.mount(stageBar,selectInstrument);
  if(!apparatus){
    for(const [i,label] of ['Overview',...stageLabels].entries()){
      const b=doc.createElement('button');b.type='button';b.dataset.stage=i-1;b.textContent=label;
      b.onclick=()=>selectInstrument(i-1);stageBar.append(b);
    }
  }
  stageBar.addEventListener('click',e=>e.stopPropagation());
  // Opcode selection, instruction details and checks operate on an input.
  // Preserve the complete script as a reusable source in every workspace.
  const extractStep=s=>s.startsWith('slice ');
  function sourcePath(p){
    let n=1;
    while(n<p.length&&extractStep(p[n]))n++;
    return p.slice(0,n);
  }
  function stageModel(){
    const paths=[...bottles.map(visualPath),...tips].filter(p=>p.length);
    const sources=new Map(),steps=new Map();
    for(const p of paths){
      const f=field(p[0]);
      if(!f)continue;
      if(blockRecord(p)){
        for(const key of blockParts)sources.set(JSON.stringify([key]),[key]);
        continue;
      }
      const input=nativeInput(p);
      if(input)sources.set(JSON.stringify(input),input);
      const n=sourcePath(p).length;
      // Byte slices keep their provenance in the drawing. Only
      // the actual endpoint feeds Process and the collection rack.
      for(let i=n;i<=p.length;i++){
        const part=p.slice(0,i);
        (derived(f)||i>n?steps:sources).set(JSON.stringify(part),part);
      }
    }
    return {sources:[...sources.values()],steps:[...steps.values()]};
  }
  function updateStages(){
    const model=stageModel();
    const counts=[model.sources.filter(p=>!blocked(p)).length,model.steps.length,bottles.length];
    stageBar.inert=busy;review.inert=busy||drawerOpen;
    apparatus?.update(reviewIndex,counts);
    for(const b of stageBar.querySelectorAll('[data-apparatus-index],[data-stage]')){
      const i=Number(b.dataset.apparatusIndex??b.dataset.stage);
      b.dataset.stage=i;b.setAttribute('aria-pressed',String(reviewIndex===i));
    }
    el.dataset.area=['overview','extract','process','collect'][reviewIndex+1];
    workspace.classList.toggle('al-focused',reviewIndex>=0);
    workspace.classList.toggle('al-paused',paused.size>0);
  }
  function closeReview(){
    reviewIndex=-1;reviewVersion++;review.hidden=true;review.replaceChildren();
    workspace.classList.remove('al-editing','al-wide-bench');fieldSearch='';
  }
  function chooseStage(index){
    if(busy)return;
    if(drawerOpen){drawerOpen=false;syncDrawer()}
    pending.clear();picked=-1;panel='rest';path=[];group='Block';
    closeReview();reviewIndex=index;
    unpackAt=index===0&&!stageModel().sources.length?'Block':'';
    viewport.scrollTo(0,0);stage.classList.remove('al-pan-room');
    render();
    if(index===0&&panel==='source')workspace.classList.add('al-editing');
  }
  function refreshReview(){
    if(reviewIndex<0)return;
    const scroll=review.scrollTop;
    reviewStage(reviewIndex);review.scrollTop=scroll;
  }
  let preferredVial='';
  // Reuse the actual library paths. A reader always needs its complete
  // source, and choosing one must never replace a draft or silently save it.
  let libraryPaths;
  function addPresetSteps(model,add,button){
    if(!libraryPaths){
      const distinct=new Map();
      for(const t of templates){
        const {origin,bottles:outputs}=parse(t.recipe);
        for(const b of outputs){
          const p=visualPath(b);
          if(p.length<2||!['decoded_tx','decoded_input','decoded_output','decoded_witness_script'].includes(p[0]))continue;
          const key=JSON.stringify([origin,p]);
          if(!distinct.has(key)||outputs.length===1)distinct.set(key,{p,origin,name:b.name,title:outputs.length===1?t.title:t.title+' / '+friendly(b.name)});
        }
      }
      libraryPaths=[...distinct.values()];
    }
    const activeSource=k=>model.sources.some(s=>equal(s,[k])&&!blocked(s));
    // Tracking spends needs complete transactions in addition to the witness
    // script. Make that extra read explicit and retain both independent paths.
    const extra=p=>p[0]==='decoded_tx'&&!activeSource('decoded_tx');
    const choices=libraryPaths.filter(({p})=>activeSource(p[0])||
      extra(p)&&activeSource('decoded_witness_script')&&!blocked(['decoded_tx'])&&p[1].startsWith('track '));
    if(!choices.length)return;
    const box=add(review,'details','','al-vial-source al-library-steps');
    add(box,'summary','Use preset steps');
    add(box,'p','Add a branch to a selected input. Choose what to keep in Collect.');
    const select=add(box,'select','','');
    select.setAttribute('aria-label','Preset steps');
    for(const [i,{title,p}] of choices.entries())add(select,'option',title+' / '+fieldLabel(field(p[0]))).value=String(i);
    const hint=add(box,'p','','al-vial-status');
    const use=button(box,'Add branch',()=>{
      const {p,origin,title,name}=choices[select.selectedIndex];
      if(needsState(collection(p,''))){
        if(hasStatefulPath()&&Number(id('origin').value)!==origin){
          message('This branch requires a track starting at block '+origin+'. Use a separate recipe or change the track start.',true);return;
        }
        if(!hasStatefulPath())id('origin').value=id('from').value=id('to').value=origin;
      }
      pending.clear();picked=-1;path=p.slice();group=groupFor(field(p[0]));
      keepTip(path);tipNames.set(JSON.stringify(path),name);panel='rest';clearTest();render();message(title+' added to Process. Choose a result in Collect.');
    },'primary');
    select.onchange=()=>{
      const {p,origin}=choices[select.selectedIndex];
      use.textContent=extra(p)?'Add Transactions and branch':'Add branch';
      use.disabled=model.steps.some(s=>equal(s,p));
      hint.textContent=use.disabled?'Already on the bench.':(extra(p)?'Also read complete transactions for spend history. ':'')+p.slice(1).map(s=>describe(s)).join(' / ')+
        (needsState(collection(p,''))?' / History from block '+origin:'');
    };
    select.onchange();
  }
  // Each source is tied to one revision and one named bottle. The list is
  // discovery only. The runner verifies actual receipts and block hashes.
  function vialOptions(entry){
    if(!entry?.id||!entry.revision||!entry.recipe||entry.kind&&entry.kind!=='alchemy')return [];
    const options=[];
    for(const b of parse(entry.recipe).bottles){
      const p=visualPath(b),v=info(p),level=v.level==='range'?'block':v.level;
      const columns=v.type==='record'?[['','text'],...Object.entries(recordFields(p))]:[['',v.type]];
      for(const [column,kind] of columns){
        const type=({uint:'number',int:'number',hash256:'hex',bytes:'hex',btc:'text'})[kind]||kind;
        if(!['number','sats','bool','hex','text'].includes(type))continue;
        const src=['source',entry.id,entry.revision,b.name,type,level,column].filter(Boolean).join(' ');
        try{options.push({entry,p,src,label:entry.title+' · '+vialField(src).label})}catch{continue}
      }
    }
    return options;
  }
  function receiptStatus(entry,from,to){
    if(!entry||entry.coverage_error||!Array.isArray(entry.coverage))return 'Coverage unknown. Run test to verify the saved blocks.';
    let cursor=from;
    for(const r of entry.coverage){
      const a=r.start_height,z=r.end_height;
      if(!Number.isSafeInteger(a)||!Number.isSafeInteger(z)||a<0||z<a)return 'Coverage unknown.';
      if(a>cursor)break;
      cursor=Math.max(cursor,z+1);
      if(cursor>to)return 'Indexed across this range. Run test verifies the selected chain.';
    }
    if(entry.coverage_truncated&&cursor>(entry.coverage.at(-1)?.end_height??-1))return 'Coverage listing is partial. Run test verifies the remaining blocks.';
    const next=entry.coverage.find(r=>r.start_height>cursor);
    const end=next?Math.min(to,next.start_height-1):to;
    return 'Insufficient history · missing '+(cursor===end?'block '+cursor:'blocks '+cursor+'–'+end)+'. Index the source recipe first.';
  }
  // A saved input pins one producer revision. Never follow that producer's
  // own sources or infer its shape from the name of the collection.
  let producer=null,sourceTicket=0;
  function updateGlass(ref,item){
    producer=item?{src:ref.id,kind:global.GatewayCollectionKinds?.fromPath(item.p)||'records'}:null;
    for(const svg of stage.querySelectorAll('svg[data-saved-input]'))svg.outerHTML=inputGlass(ref);
  }
  function readInputKind(source,entries){
    const ticket=++sourceTicket;
    if(!source||!list)return;
    const ref=field(source);
    Promise.resolve(entries).then(rows=>ticket===sourceTicket&&(rows||list())).then(rows=>{
      if(ticket!==sourceTicket||reviewIndex===1||!el.isConnected)return;
      const matches=rows.filter(e=>e.id===ref.track);
      if(matches.length!==1||matches[0].revision!==ref.revision)return;
      updateGlass(ref,vialOptions(matches[0]).find(c=>c.src===source));
    }).catch(()=>{}); // Process reports unavailable sources and verifies coverage.
  }
  function inputGlass(f){
    const kind=producer?.src===f.id?producer.kind:'records';
    return global.GatewayAlchemyRack.vial(true,kind).replace('<svg ','<svg data-saved-input="" ');
  }
  function showProducer(details,ref,entries,choices,add){
    const matches=entries.filter(e=>e.id===ref.track);
    const item=matches.length===1&&choices.find(c=>c.src===ref.id);
    updateGlass(ref,item);
    if(item){
      const kinds=global.GatewayCollectionKinds;
      const kind=producer.kind;
      add(details,'p',item.entry.title+' · '+(kinds?.label(kind)||'Saved result'));
      const steps=add(details,'ol','');
      add(steps,'li',fieldLabel(field(item.p[0])));
      for(const step of item.p.slice(1))add(steps,'li',step);
      add(steps,'li','Collect '+ref.bottle);
    }else add(details,'p',!matches.length?'Source recipe missing.':matches.length>1?'Source recipe is ambiguous.':
      matches[0].revision!==ref.revision?'Source recipe changed. This draft still uses the pinned revision.':
      'This saved field or collection is unavailable.','al-warning');
  }
  function showRequirements(model,version,add,button,loadEntries){
    const active=model.sources.find(p=>savedInput(p[0]));
    const ref=active&&field(active[0]);
    if(ref)sourceTicket++;
    const paths=[...tips,...bottles.map(visualPath)].filter(p=>!blocked(p));
    const stateful=paths.some(p=>needsState(collection(p,'')));
    const {from,to,valid:rangeValid}=reviewRange(),origin=parseHeight(id('origin').value);
    const start=stateful?origin:from;
    const valid=rangeValid&&start<=to;
    let report;
    if(paths.length){
      const details=add(review,'details','','al-requirements');
      details.open=!!ref||stateful&&from!==origin;
      add(details,'summary','Requirements');
      const names=[...new Set(model.sources.filter(p=>!blocked(p)).map(p=>fieldLabel(field(p[0]))))];
      add(details,'p',names.join(' · '));
      add(details,'p',valid?'Test input · '+(start===to?'block '+to:'blocks '+start+'–'+to):'Choose a valid test range.');
      const ranges=new Set(paths.filter(p=>p.some(isGate)).map(p=>gateStart(p)+'–'+(gateEnd(p)===Infinity?'ongoing':gateEnd(p))));
      for(const r of ranges)add(details,'p','Branch range · '+r);
      if(stateful&&Number.isFinite(origin))add(details,'p','History from block '+origin+'. Timeline runs can resume from a matching checkpoint. Tests start at the origin.');
      if(stateful&&valid&&from!==origin)add(details,'p','Insufficient history for this test. Set From to '+origin+'.','al-warning');
      if(ref)report=add(details,'p','Checking the pinned collection…','al-vial-status');
      else add(details,'p','Uses Bitcoin data. Missing blocks may be fetched for a test.');
    }
    if(!list||!previewSaved)return;
    let source;
    if(ref){
      source=add(review,'details','','al-requirements al-source-details');
      add(source,'summary','Source details');
      add(source,'p','Recipe ID · '+ref.track);
      add(source,'p','Revision · '+ref.revision);
      add(source,'p','Collection · '+ref.bottle);
      if(ref.column)add(source,'p','Field · '+ref.column);
    }
    const box=add(review,'details','','al-vial-source');
    box.open=!!preferredVial;
    add(box,'summary',ref?'Change saved vial':'Use a saved vial');
    const status=add(box,'p','Finding collections…');
    loadEntries().then(entries=>{
      if(version!==reviewVersion)return;
      const upstream=ref&&entries.find(e=>e.id===ref.track&&e.revision===ref.revision);
      if(report)report.textContent=(upstream?.title||'Pinned revision')+' · '+(valid?receiptStatus(upstream,start,to):'Check the range.');
      const choices=entries.flatMap(e=>{try{return vialOptions(e)}catch{return []}});
      if(source)showProducer(source,ref,entries,choices,add);
      if(!choices.length){status.textContent='No compatible saved results yet. Collect and index a vial first.';return}
      status.textContent='Start a separate recipe using indexed values from one revision.';
      const select=add(box,'select','','al-review-item');
      select.setAttribute('aria-label','Indexed collection');
      for(const [i,c] of choices.entries())add(select,'option',c.label).value=String(i);
      const pick=choices.findIndex(c=>preferredVial?c.entry.id===preferredVial:c.src===active?.[0]);
      if(pick>=0)select.selectedIndex=pick;
      const hint=add(box,'p','','al-vial-status');
      const update=()=>{
        const {entry,p}=choices[select.selectedIndex];
        hint.textContent=rangeValid?receiptStatus(entry,from,to):'Choose a valid test range.';
        if(p.some(isGate))hint.textContent+=' Source range '+gateStart(p)+'–'+(gateEnd(p)===Infinity?'ongoing':gateEnd(p))+'.';
      };
      select.onchange=update;update();
      const use=button(box,'Use as input',()=>{
        const {src,label}=choices[select.selectedIndex];
        if(hasDraft()&&!global.confirm('Start a new recipe using '+label+'? This replaces your unsaved draft.'))return;
        reset();path=[src];keepTip(path);group='Collected';panel='continue';
        id('from').value=from;id('to').value=to;
        id('title').value=field(src).label+' analysis';
        reviewIndex=1;workspace.classList.add('al-focused');render();
      },'primary');
      use.disabled=!rangeValid;
    }).catch(()=>{if(version===reviewVersion){status.textContent='Saved collections unavailable.';if(report)report.textContent='Coverage unknown.';if(source){updateGlass(ref,null);add(source,'p','Source catalogue unavailable.','al-warning')}}});
  }
  function reviewStage(index){
    const version=++reviewVersion;
    reviewIndex=index;review.replaceChildren();review.hidden=false;
    review.dataset.stage=index;review.setAttribute('aria-label',stageLabels[index]);
    updateStages();
    const add=(parent,tag,text,cls)=>{
      const e=doc.createElement(tag);e.textContent=text;if(cls)e.className=cls;parent.append(e);return e;
    };
    const button=(parent,text,click,cls)=>{
      const b=add(parent,'button',text,cls);b.type='button';
      b.onclick=()=>{if(!busy)click()};return b;
    };
    const head=add(review,'div','','al-review-head');
    add(head,'h2',['Extract fields','Process values','Collect results'][index]);
    if(!apparatus)button(head,'Overview',()=>chooseStage(-1));
    add(review,'p',['Choose Bitcoin fields. Untick an input to pause its branches.',
      'Choose an extracted field or continue a calculation.',
      'Only collected outputs are saved. You can keep a source, its result, or both.'][index]);
    const model=stageModel();
    if(index===0&&model.sources.some(p=>savedInput(p[0]))){
      add(review,'p','This recipe reads an indexed vial. Its original Bitcoin fields belong to the source recipe.');
      button(review,'Open Process',()=>chooseStage(1),'primary');return;
    }
    const caption=p=>{
      const f=field(p[0]),parts=[fieldLabel(f)];
      for(const s of p.slice(1)){
        const op=words(s)[0];
        parts.push([processes[op]||friendly(op),describe(s)].filter(Boolean).join(' · '));
      }
      return parts.join(' › ');
    };
    const open=(p,action)=>{
      fieldSearch='';
      workspace.classList.add('al-editing');
      pending.clear();path=p.slice();group=p.length?groupFor(field(p[0])):'Block';
      picked=-1;panel='continue';drawerOpen=false;view='preview';render();
      if(index===0&&instructionPath(p))return;
      if(action)handle(action).catch(e=>message(e.message,true));
      else stage.querySelector('.al-outlet button')?.focus({preventScroll:true});
    };
    function item(p,text,action,sub){
      const b=button(review,text,()=>open(p,action),'al-review-item');
      if(blocked(p)){b.disabled=true;sub='Paused · Restore in Extract'}
      if(sub)add(b,'small',sub);
      if(p.length&&!b.disabled){
        const result=collection(p,''),position=resultPosition(result.path,result.suffix);
        const line=add(b,'small','Position · '+position.label,'al-position');
        line.title=position.keys;
      }
      return b;
    }
    const kept=p=>bottles.findIndex(b=>equal(visualPath(b),p));
    if(paused.size){
      const note=add(review,'div','','al-pause-note');
      add(note,'strong','Paused · '+[...paused.values()].map(pauseLabel).join(', '));
      add(note,'p','Restore the input to test or save this draft. Your calculations are intact.');
      if(index!==0)button(note,'Review inputs',()=>chooseStage(0));
    }
    if(index===0){
      button(review,'Choose Bitcoin fields',()=>handle('browse:Block'),'primary');
      button(review,'Saved fields',()=>open([],'fields'),'al-reuse');
      if(!model.sources.length){add(review,'p','Choose a vessel, then click it again to unpack its fields.');return}
      const {from,to,valid}=reviewRange();
      if(!valid)add(review,'p','Choose a valid test range.','al-warning');
      add(review,'h3',valid?'Saved field coverage · '+from.toLocaleString('en-US')+'–'+to.toLocaleString('en-US'):'Saved field coverage');
      const labels=new Map();
      for(const p of model.sources){
        const row=add(review,'div','','al-source-line');
        const box=add(row,'input',''),key=JSON.stringify(p);
        box.type='checkbox';box.checked=!paused.has(key);
        box.setAttribute('aria-label','Use '+caption(p));
        box.onchange=()=>{
          if(box.checked)paused.delete(key);else paused.set(key,p.slice());
          clearTest();pending.clear();panel='rest';path=[];picked=-1;group='Block';
          render();review.querySelectorAll('input[type=checkbox]')[model.sources.indexOf(p)]?.focus({preventScroll:true});
        };
        const b=item(p,caption(p),null,kept(p)>=0?'Collected':'Temporary');row.append(b);
        const remove=button(row,'×',()=>removeSource(p,caption(p)),'al-drop-input');
        remove.setAttribute('aria-label','Remove '+caption(p)+' from Extract');
        if(p.length===1)labels.set(p[0],add(b,'small',valid&&coverage?'Checking saved results…':'Coverage unknown','al-coverage'));
      }
      add(review,'p','Coverage refers to direct saved fields in this test range. A test may still need the original blocks.');
      if(valid&&coverage&&labels.size){
        Promise.resolve().then(()=>coverage({fields:[...labels.keys()],from,to})).catch(()=>[]).then(rows=>{
          if(reviewVersion!==version)return;
          for(const [key,badge] of labels){
            const row=rows?.find(r=>r.field===key),state=row?.status||'unknown';
            const gaps=state==='partial'?(row.gaps||[]).map(g=>g.from===g.to?g.from:g.from+'–'+g.to):[];
            badge.dataset.coverage=state;
            badge.textContent=({complete:'Saved throughout',partial:'Partial',missing:'No direct collection in range',unknown:'Coverage unknown'})[state]+
              (gaps.length?' · Missing '+gaps.slice(0,4).join(', ')+(gaps.length>4?' …':''):'')+
              (row?.sources?.length?' · '+row.sources.join(', '):'');
          }
        });
      }
    }else if(index===1){
      let entries;
      const loadEntries=()=>entries??=Promise.resolve().then(list);
      showRequirements(model,version,add,button,loadEntries);
      addPresetSteps(model,add,button);
      if(!model.sources.length&&!model.steps.length){
        add(review,'p','Choose an input in Extract before adding a calculation.');
        button(review,'Choose Bitcoin fields',()=>chooseStage(0),'primary');return;
      }
      const writers=new Map();
      for(const p of model.steps)if(p.at(-1).startsWith('memory ')){
        const rule=memoryRule(p.at(-1));
        if(rule.action!=='lookup')writers.set(rule.store,rule.keys);
      }
      for(const [title,items] of [['Inputs',model.sources],['Operations',model.steps]]){
        if(items.length)add(review,'h3',title);
        for(const p of items)if(!blocked(p)){
          const step=p.at(-1),op=words(step)[0];
          const b=item(p,p.length===1?fieldLabel(field(p[0])):processTitle(step),null,
            (p.length===1?titles[groupFor(field(p[0]))]:fieldLabel(field(p[0]))+' · '+describe(step))+(kept(p)>=0?' · Collected':''));
          if(op==='memory'){
            const rule=memoryRule(step),mapping=memoryMapping(rule,writers.get(rule.store));
            if(mapping)add(b,'small',mapping);
          }
          b.title=caption(p);b.setAttribute('aria-current',String(equal(path,p)));
        }
      }

      if(!previewSaved||!list||model.sources.some(p=>savedInput(p[0])))return;
      const candidates=[...model.steps,...model.sources].filter(p=>!blocked(p)&&p[0]!=='raw_block'&&p[0]!=='decoded_block'&&
        !needsState(collection(p,''))&&p.slice(1).every(s=>/^(?:filter|sum|count|min|max|btc|measure|slice|hash256|encode|decode|since|between)(?: |$)/.test(s)));
      if(!candidates.length)return;
      add(review,'h3','Run from saved fields');
      const status=add(review,'p','Looking for matching collections…');
      loadEntries().then(entries=>{
        if(version!==reviewVersion)return;
        const choices=[];
        for(const entry of entries){
          if(!entry.id||!entry.revision)continue;
          let direct;
          try{direct=new Set(parse(entry.recipe).bottles.filter(b=>!b.suffix&&b.path.length===1).map(b=>b.path[0]))}catch{continue}
          for(const p of candidates)if(direct.has(p[0]))choices.push({entry,p});
        }
        if(!choices.length){status.textContent='No indexed inputs available for this branch.';return}
        status.textContent='Test one branch over the toolbar range using only indexed values. A missing block stops the test.';
        const select=add(review,'select','','al-review-item');
        select.setAttribute('aria-label','Saved source and calculation');
        let best=-1;
        choices.forEach(({entry,p},i)=>{
          const opt=add(select,'option',entry.title+' · '+caption(p));opt.value=String(i);
          const score=(equal(path,p)?100:0)+p.length;
          if(score>best){best=score;select.value=String(i)}
        });
        button(review,'Run from index',async()=>{
          if(busy)return;
          const {entry,p}=choices[select.selectedIndex];
          try{
            busy=true;active='test';actions();
            await test(true,p,entry);
          }catch(e){message(e.message,true)}
          finally{busy=false;active='';actions()}
        },'primary');
      }).catch(()=>{if(version===reviewVersion)status.textContent='Saved collections unavailable.'});
    }else{
      if(blockParts.every(k=>model.sources.some(p=>equal(p,[k])&&!blocked(p)))&&
         (direct('stored_block')>=0||blockParts.every(k=>direct(k)>=0)||blockParts.every(k=>direct(k)<0))){
        const packed=direct('stored_block')>=0;
        const box=add(review,'div','','al-vial-source');
        add(box,'p',packed?'One block record contains the header, transaction count and transactions.':'Keep the header, transaction count and transactions together in one record per block.');
        button(box,packed?'Split into three vials':'Collect as one block record',()=>{
          const remove=packed?['stored_block']:blockParts;
          const keys=packed?blockParts:['stored_block'];
          const prior=bottles.filter(b=>remove.some(k=>equal(visualPath(b),[k])));
          const next=bottles.filter(b=>!prior.includes(b));
          if(next.length+keys.length>16){message('Choose up to 16 collection bottles per recipe.',true);return}
          if(prior.length&&!global.confirm('Replace '+prior.map(b=>b.name).join(', ')+' in this draft? Saved results stay unchanged.'))return;
          for(const key of keys){
            let name=key,i=2;
            while(next.some(b=>b.name===name))name=key+'_'+i++;
            next.push(collection([key],name));
          }
          bottles=next;tips=tips.filter(p=>!isPart(p)&&!blockRecord(p));
          path=[];picked=-1;panel='rest';change();render();
        },'primary');
      }
      if(bottles.length)add(review,'h3','Collected · '+bottles.length);
      if(bottles.length&&exact()&&saved?.id&&saved.revision){
        button(review,'Process saved results',()=>{preferredVial=saved.id;chooseStage(1)},'al-use-vial');
      }
      bottles.forEach((b,i)=>item(visualPath(b),b.name,'bottle:'+i,caption(visualPath(b))));
      const candidates=[...model.sources,...model.steps].filter(p=>kept(p)<0);
      const tipsToKeep=unfinishedPaths();
      if(candidates.length)add(review,'h3','Available to collect');
      for(const p of candidates)item(p,caption(p),'bottle',tipsToKeep.some(t=>equal(t,p))?'Temporary branch · Collect':'Intermediate value · Collect');
      if(!candidates.length&&!bottles.length)button(review,'Choose Bitcoin fields',()=>chooseStage(0),'primary');
    }
  }
  review.addEventListener('click',e=>e.stopPropagation());
  el.addEventListener('keydown',e=>{
    if(identity.open)return;
    if(e.key==='Escape'&&unpackAt&&stage.classList.contains('ab-bench')&&!fieldSearch&&!drawerOpen){
      e.preventDefault();e.stopImmediatePropagation();dismissBubble(true);return;
    }
    if(reviewIndex>=0&&e.key==='Escape'&&panel==='rest'&&!drawerOpen){
      e.preventDefault();e.stopImmediatePropagation();chooseStage(-1);
      stageBar.querySelector('[data-stage="-1"]')?.focus();
    }
  },true);
  function removable(content,action,label,change=''){
    const title='Remove '+esc(label);
    return '<div class="al-ingredient'+(change?'':' al-removable')+'">'+content+
      '<div class="al-edit">'+change+btn(action,'×','al-cross','title="'+title+'" aria-label="'+title+'"')+'</div></div>';
  }
  function ingredientNode(index,f,selected){
    const calc=derived(f);
    const art=savedInput(f.id)?inputGlass(f):calc?'<canvas aria-hidden="true" data-kind="'+fieldCategory(f)+'"></canvas>':alchemyIcon(f.group,f);
    return removable('<button type="button" class="al-vessel al-part'+(calc?' al-calculated':'')+'" data-field="'+f.id+'" data-al-action="node:'+index+'" aria-pressed="'+selected+'">'+art+'<span>'+esc(fieldLabel(f))+'</span>'+badge(f.id)+'</button>',
      'discard:'+index,f.group+' · '+f.label,f.hidden||savedInput(f.id)?'':btn('replace:'+index,'↔','','aria-label="Change '+esc(f.label)+'" title="'+(calc?'Change calculation':'Change extract')+'"'));
  }
  function compatible(next,b){
    const p=[next];
    for(const step of b.path.slice(1)){
      const [op,condition,level]=words(step),x=info(p);
      if(['sum','min','max','count'].includes(op)&&(!x.groups.includes(level)||(op!=='count'&&!x.numeric)))return false;
      if(Object.hasOwn(tracking,op)&&!trackingMode([...p,step]))return false;
      if(['resolve','track','ledger','number_positions','mark','propagate'].includes(op)&&next!=='decoded_tx')return false;
      if(['encode','decode'].includes(op)&&x.type!==codecs[step][0])return false;
      if(op==='structure'&&next!=='decoded_witness_script')return false;
      if(op==='parse'&&(x.hash||!canParse(condition,x.type)))return false;
      if(op==='range'&&!x.numeric)return false;
      if(op==='allocate'&&!x.unsigned)return false;
      if(['slice','measure','hash256'].includes(op)&&x.type!=='hex')return false;
      if(op==='btc'&&x.type!=='sats')return false;
      if((op==='instruction'||op==='opcodes')&&!instructionPath(p))return false;
      if(op==='filter'&&condition==='opcode'&&!instructionPath(p))return false;
      if(op==='filter'&&(condition==='origin'?x.level==='block':x.type!==info(b.path.slice(0,p.length)).type))return false;
      p.push(step);
    }
    return !b.suffix||info(p).numeric;
  }
  const viewInTable=i=>i>=0&&exact()?(global.GatewayCollectionBrowser?btn('search-vial:'+i,'Search collection','al-table-link'):'')+btn('table:'+i,'View in Table','al-table-link','title="Open the saved results for '+esc(bottles[i].name)+' in Table"'):'';
  let fieldSearch='',shelfPaths=[];
  // The overview and extractor are two projections of the same ingredient tree.
  // Opening the box exposes choices. Only an actual field changes the lid.
  let unpackAt='',lastLid=false,focusGlass='',flowPaths=[];
  // Keep a separate view scale per workspace. This changes only geometry,
  // never the active path, open controls or saved recipe.
  const zoomModes=new Map();
  const minZoom=.25,maxZoom=3;
  const zoomHelp='Scroll to pan · Shift + scroll sideways · Ctrl or ⌘ + scroll or pinch to zoom';
  const zoomBar=doc.createElement('div');
  zoomBar.className='al-zoom';
  zoomBar.setAttribute('role','group');
  zoomBar.setAttribute('aria-label','Bench zoom');
  zoomBar.title=zoomHelp;
  zoomBar.innerHTML=btn('zoom-out','−','','aria-label="Zoom out"')+
    btn('zoom-reset','100%','','aria-label="Reset zoom to actual size" title="Actual size · '+zoomHelp+'"')+
    btn('zoom-in','+','','aria-label="Zoom in"')+
    btn('zoom-fit','Fit','','aria-label="Fit bench" title="Fit the recipe to the bench"');
  q('.al-viewbar').append(zoomBar);
  const zoomLevel=()=>Number(stage.dataset.zoom)||1;
  const clampZoom=value=>Math.min(maxZoom,Math.max(minZoom,value));
  function displayZoom(value){
    const z=clampZoom(value);
    stage.dataset.zoom=String(z);
    stage.style.zoom=String(z);
    stage.style.setProperty('--al-scale',String(z));
    action('zoom-reset').textContent=Math.round(z*100)+'%';
    action('zoom-in').disabled=z>=maxZoom;
    action('zoom-out').disabled=z<=minZoom;
  }
  function sizeBench(){
    if(!viewport.clientWidth||!viewport.clientHeight)return;
    const layout=stage.firstElementChild;
    const searching=!!layout?.classList.contains('al-catalog');
    zoomBar.hidden=searching||panel==='library';
    stage.style.setProperty('--al-rack-width',viewport.clientWidth+'px');
    const mode=zoomModes.get(reviewIndex);
    const auto=mode===undefined&&reviewIndex<0&&!unpackAt&&layout?.classList.contains('ab-summary');
    const fit=auto||mode==='fit';
    if(layout?.classList.contains('ab-layout')){
      // Align each junction over the inputs it feeds. DOM rects are already
      // magnified, while translateX and SVG paths are in local coordinates.
      layout.style.removeProperty('--ab-label');
      for(const joint of [...layout.querySelectorAll('.ab-assembly')].reverse()){
        const down=joint.querySelector(':scope > .ab-down');
        const row=joint.firstElementChild;
        if(!down||row.children.length!==1)continue;
        const mids=[...down.children].map(child=>{
          const r=child.querySelector('.ab-art').getBoundingClientRect();
          return r.left+r.width/2;
        });
        const r=joint.getBoundingClientRect();
        row.style.transform='translateX('+(((mids[0]+mids.at(-1)-r.width)/2-r.left)/zoomLevel())+'px)';
      }
    }
    const ratio=()=>Math.max(auto ? .48 : minZoom,Math.min(1,
      (viewport.clientWidth-32)/Math.max(1,layout.offsetWidth),
      (viewport.clientHeight-20)/Math.max(1,layout.offsetHeight)));
    let value=Number(mode)||1;
    if(fit&&layout&&!searching){
      value=ratio();
      if(layout.classList.contains('ab-summary')){
        layout.style.setProperty('--ab-label',Math.min(21,15/value)+'px');
        value=Math.min(value,ratio());
      }
    }
    displayZoom(searching?1:value);
    pipework();
  }
  function changeView(scale,x,y,dx=0,dy=0){
    const before=stage.getBoundingClientRect(),from=zoomLevel();
    const next=clampZoom(scale);
    stage.classList.add('al-pan-room');
    if(next!==from){
      zoomModes.set(reviewIndex,next);
      displayZoom(next);
      pipework();
    }
    // Preserve the exact content point under the cursor or pinch midpoint.
    const after=stage.getBoundingClientRect(),factor=next/from;
    viewport.scrollBy(after.left-x+(x-before.left)*factor-dx,
                      after.top-y+(y-before.top)*factor-dy);
  }
  function zoomCommand(command){
    if(command==='zoom-reset'||command==='zoom-fit'){
      zoomModes.set(reviewIndex,command==='zoom-fit'?'fit':1);
      stage.classList.remove('al-pan-room');
      sizeBench();
      viewport.scrollTo((viewport.scrollWidth-viewport.clientWidth)/2,(viewport.scrollHeight-viewport.clientHeight)/2);
      return;
    }
    const r=viewport.getBoundingClientRect();
    changeView(zoomLevel()*(command==='zoom-in'?1.2:1/1.2),r.left+r.width/2,r.top+r.height/2);
  }
  const benchObserver=new ResizeObserver(sizeBench);
  function benchView(){
    const model=stageModel(),overview=reviewIndex<0;
    const upstream=model.sources.find(p=>savedInput(p[0]))?.[0];
    const opened=model.sources.some(p=>p[0]!=='raw_block'||p.length>1);
    const scope=unpackAt;
    const art=global.GatewayAlchemyUnpack;
    const toolbar=q('.al-route');
    toolbar.innerHTML='<div class="ab-tools"><input id="al-field-search" type="search" autocomplete="off" aria-label="Search Bitcoin fields" placeholder="Find a field…" value="'+esc(fieldSearch)+'">'+
      btn('slice','Byte range')+btn('take:raw_block','Raw block','','aria-pressed="'+model.sources.some(p=>p[0]==='raw_block'&&p.length===1&&!blocked(p))+'" title="Select original Bitcoin bytes as a temporary input"')+
      (scope?btn('fold','Fold choices'):'')+'</div><small>'+(opened?'Fields':'Whole block')+' · '+bottles.length+' collected</small>';
    if(upstream){
      toolbar.innerHTML='<span>Saved vial · '+esc(field(upstream).label)+'</span>'+btn('producer','Source details')+btn('station:1','Open Process');
    }else if(fieldSearch.trim()){searchBench();return}
    tips=unfinishedPaths();
    flowPaths=[];
    const root=upstream?{f:field(upstream),children:[],flow:[]}:{g:'Block',children:[],flow:[]};
    const ensure=(parent,key,data)=>{
      let entry=parent.children.find(n=>n.key===key);
      if(!entry){entry={key,children:[],flow:[],...data};parent.children.push(entry)}
      return entry;
    };
    function record(g){
      let n=root;
      for(const k of lineage(g).slice(1))n=ensure(n,'g'+k,{g:k});
      return n;
    }
    const leaf=f=>savedInput(f.id)?root:owner.has(f.id)?record(owner.get(f.id)):ensure(record(groupFor(f)),'f'+f.id,{f});
    const groups=g=>Object.keys(parentOf).filter(k=>parentOf[k]===g&&!['Decoded','Derived','Raw'].includes(k));
    const parts=g=>scriptGroup(g)?[]:fields().filter(f=>!owner.has(f.id)&&!f.hidden&&f.id!=='decoded_block'&&!derived(f)&&groupFor(f)===g&&(g!=='Block'||f.id==='transaction_count'));
    if(scope){
      for(const g of groups(scope))record(g).choice=true;
      for(const f of parts(scope))leaf(f).choice=true;
    }
    const lookup=new Map();
    for(const p of model.sources){
      const f=field(p[0]);
      let n=leaf(f);
      for(const [i,step] of p.slice(1).entries())n=ensure(n,'s'+step,{step,origin:p.slice(0,i+2)});
      n.path=p;lookup.set(JSON.stringify(p),n);
    }
    if(overview){
      for(const p of model.steps){
        const prev=p.length===1?nativeInput(p):p.slice(0,-1);
        const n={path:p,step:p.at(-1),flow:[],children:[],derived:p.length===1};
        (lookup.get(JSON.stringify(prev))||root).flow.push(n);
        lookup.set(JSON.stringify(p),n);
      }
      bottles.forEach((b,i)=>{
        const n=blockRecord(visualPath(b))?root:lookup.get(JSON.stringify(visualPath(b)));
        if(n)(n.outputs??=[]).push(i);
      });
    }
    // Choices, calculations and collection bottles do not count as extractions.
    function mark(n){
      const children=n.children.filter(mark);
      n.parent=children.length>0;
      n.terminal=!n.parent&&!!n.path&&!blocked(n.path);
      const total=n.g?groups(n.g).length+parts(n.g).length:0;
      n.share=n.parent&&total?Math.min(1,children.length/total):1;
      return n.parent||!!n.path;
    }
    mark(root);
    // The bench replaces its SVGs on each edit. Match by field, since adding
    // a sibling changes the positional port numbers.
    const previousFill=new Map(),levels=new Map();
    for(const glass of stage.querySelectorAll('.ab-parent > .ab-glass, .ab-terminal > .ab-glass')){
      previousFill.set(glass.dataset.alAction,glass.parentElement.style.getPropertyValue('--ab-fill'));
    }
    let id=0;
    function draw(n,parent='',side=false){
      const key=++id,g=n.g,p=n.path,f=n.f||field(whole[g]),block=g==='Block',active=!!p&&!blocked(p);
      const opcode=n.step?.startsWith('opcodes ');
      const projection=n.step?.startsWith('instruction ');
      const idx=p||n.origin?flowPaths.push(p||n.origin)-1:-1;
      const label=opcode||projection?describe(n.step):block?'Block':g?titles[g]:n.derived?fieldLabel(field(p[0])):n.step?processTitle(n.step):fieldLabel(f);
      const detail=n.step&&!n.derived&&!opcode&&!projection?describe(n.step):'';
      const kind=g?.includes('script')?'Script':g|| (f?.id==='transaction_count'?'count':'field');
      const action=savedInput(f?.id)?'station:1':g?'browse:'+g:n.step?'flow:'+idx:'take:'+f.id;
      const fill=n.parent?1-n.share:1;
      const before=previousFill.get(action);
      const moving=!side&&!block&&(n.parent||n.terminal)&&before!=null&&Number(before)!==fill;
      levels.set(String(key),{share:n.share??1,fill,before:moving?before:null});
      const guide=block&&!scope&&!opened&&!model.sources.length;
      const picture=savedInput(f?.id)&&!side?inputGlass(f):block?art.box(opened,opened&&!lastLid):side?'<canvas data-kind="'+esc(n.derived?fieldCategory(field(p[0])):words(n.step)[0])+'" aria-hidden="true"></canvas>':art.vessel(kind,n.terminal||n.parent);
      const large=block||g&&g!=='Raw'||n.f?.id==='transaction_count';
      const name=opcode?esc(label).replaceAll('_','_<wbr>'):esc(label);
      const options=[];
      if(n.f?.sourceBytes&&!/^(input|output|witness)_opcode$/.test(n.f.id))options.push(btn('inspect:'+n.f.id,'Bytes','ab-byte','aria-label="Original bytes and offset for '+name+'"'));
      if(p&&!side&&!n.step&&!n.parent)options.push(btn('flow:'+idx,blocked(p)?'Paused':'Process ›','ab-proceed'));
      const interactive='<button type="button" class="ab-glass" data-al-action="'+esc(action)+'" '+(block?'data-open="'+opened+'" data-ajar="'+(!opened&&scope==='Block')+'" ':'')+
        (g?'aria-expanded="'+(scope===g||n.children.length>0)+'"'+(!block&&!scriptGroup(g)&&scope!==g&&!n.children.length?' title="Open '+name+' to reveal fields"':''):'aria-pressed="'+active+'"')+' aria-label="'+esc((overview&&n.choice&&!p&&!n.parent?'Extract ':'')+label+(detail?' · '+detail:''))+'">'+
        '<span class="ab-art">'+picture+'</span><span class="ab-name">'+(overview&&n.choice&&!p&&!n.parent?'<small>Extract</small>':'')+name+(g&&!block&&!scriptGroup(g)&&active&&scope!==g&&!n.children.length?'<i class="ab-unfold" aria-hidden="true">⌄</i>':'')+'</span>'+
        (detail?'<span class="ab-detail">'+esc(detail)+'</span>':'')+'</button>';
      const item='<div class="ab-item'+(large?' ab-large':'')+(block?' ab-box':'')+(n.terminal?' ab-active ab-terminal':n.parent?' ab-parent':'')+(p&&!active?' ab-muted':'')+(n.choice&&!p&&!n.parent?' ab-choice':'')+(focusGlass===action?' ab-arrive':'')+
        (moving?' ab-level-change':'')+(fill===0?' ab-drained':'')+
        (opcode?'" data-opcode="'+esc(words(n.step)[1]):'')+
        '" data-port="'+key+'" data-feed="'+parent+'" data-axis="'+(side?'across':'down')+'">'+interactive+
        (n.terminal?btn('drop-source:'+idx,'×','ab-drop','aria-label="Remove '+name+' from the bench"'):'')+
        (options.length?'<div class="ab-options">'+options.join('')+'</div>':'')+
        (guide?'<div class="ab-guide">Open the block to explore its fields</div>':'')+'</div>';
      const outs=(n.outputs||[]).map(i=>{
        const bottle=bottles[i],kinds=global.GatewayCollectionKinds;
        const kind=kinds?.fromPath(bottle.path,bottle.suffix)||'records';
        const title=esc(bottle.name)+(kinds?' · '+kinds.label(kind):'');
        return '<button class="ab-result" type="button" title="'+title+'" aria-label="'+title+'" data-feed="'+key+'" data-axis="down" data-al-action="bottle:'+i+'"><span class="ab-art">'+global.GatewayAlchemyRack.vial(true,kind)+'</span><span>'+esc(bottle.name)+'</span></button>';
      }).join('');
      return '<div class="ab-assembly"><div class="ab-row"><div class="ab-stack">'+item+(outs?'<div class="ab-outputs">'+outs+'</div>':'')+'</div>'+
        (n.flow.length?'<div class="ab-across">'+n.flow.map(ch=>draw(ch,key,true)).join('')+'</div>':'')+'</div>'+
        (n.children.length?'<div class="ab-down">'+n.children.map(ch=>draw(ch,key)).join('')+'</div>':'')+'</div>';
    }
    stage.innerHTML='<div class="ab-layout'+(overview&&!scope&&model.sources.length?' ab-summary':'')+'">'+draw(root)+'</div><svg class="al-pipework" aria-hidden="true"></svg>';
    // Embedded pages disallow inline style attributes. Set the custom
    // properties on the live elements before layout and animation start.
    for(const item of stage.querySelectorAll('.ab-item[data-port]')){
      const level=levels.get(item.dataset.port);
      item.style.setProperty('--ab-share',level.share);
      item.style.setProperty('--ab-fill',level.fill);
      if(level.before!=null)item.style.setProperty('--ab-before',level.before);
    }
    lastLid=opened;
    stage.querySelectorAll('.ab-art canvas').forEach(c=>glass(c,c.dataset.kind,true,false));
    sizeBench();
    const target=focusGlass;
    focusGlass='';
    if(target){
      const node=Array.from(stage.querySelectorAll('.ab-glass')).find(e=>e.dataset.alAction===target);
      const row=node?.closest('.ab-assembly')?.querySelector(':scope > .ab-down');
      const area=viewport.getBoundingClientRect();
      if(node){
        const box=node.getBoundingClientRect(),end=row?.getBoundingClientRect();
        const center=end&&end.width>viewport.clientWidth?end.left+Math.min(160,viewport.clientWidth/2):box.left+box.width/2;
        const bottom=Math.min(end?.bottom||box.bottom+30,box.top+viewport.clientHeight-12);
        viewport.scrollBy(center-area.left-viewport.clientWidth/2,Math.max(bottom-area.bottom+14,Math.min(0,box.top-area.top-10)));
      }
    }
  }
  function benchPipes(bounds){
    const layer=stage.querySelector('.al-pipework');if(!layer)return;
    const ports=new Map(),lines=[];
    for(const e of stage.querySelectorAll('[data-port]'))ports.set(e.dataset.port,e);
    for(const e of stage.querySelectorAll('[data-feed]')){
      const source=ports.get(e.dataset.feed);if(!source)continue;
      const a=pipeRect(source.querySelector('.ab-art')),b=pipeRect(e.querySelector('.ab-art'));
      const x=a.left+a.width/2-bounds.left,y=a.bottom-bounds.top-2,X=b.left+b.width/2-bounds.left,Y=b.top-bounds.top+2;
      let d;
      if(e.dataset.axis==='across'){
        const rim=node=>['filter','first'].includes(node.querySelector('canvas')?.dataset.kind) ? .26 : .22;
        const scale=b.height/92,r=8*scale;
        const u=a.top-bounds.top+(source.dataset.axis==='across'?a.height*rim(source):2);
        const v=b.top-bounds.top+b.height*rim(e);
        const start=a.top-bounds.top-13*scale,end=b.top-bounds.top-13*scale;
        const turn=pipeRect(source).right-bounds.left+15*scale;
        const first=e.closest('.ab-assembly')===e.closest('.ab-across').firstElementChild;
        d=glassRun(x+3*scale,u,start,X-3*scale,v,end,turn,r,first);
      }else if(Math.abs(x-X)<.5){
        // Subpixel column rounding should never create two tiny elbows.
        d='M'+x+' '+y+' V'+Y;
      }else{
        const row=pipeRect(e.closest('.ab-down,.ab-outputs'));
        const h=row.top-bounds.top-14,r=Math.min(9,Math.abs(x-X)/2),sign=Math.sign(X-x);
        d='M'+x+' '+y+' V'+(h-r)+' Q'+x+' '+h+' '+(x+sign*r)+' '+h+' H'+(X-sign*r)+' Q'+X+' '+h+' '+X+' '+(h+r)+' V'+Y;
      }
      const path=k=>'<path class="al-tube-'+k+'" d="'+d+'" pathLength="100"/>';
      const share=Number(source.style.getPropertyValue('--ab-share'))||1;
      lines.push('<g data-stream="'+share+'" class="al-tube'+(e.classList.contains('ab-choice')?' ab-idle':'')+'">'+['rim','glass','liquid','glint'].map(path).join('')+'<g class="al-stream">'+path('drop')+'</g></g>');
    }
    const markup=lines.join('');
    if(layer._routeMarkup!==markup){
      layer.innerHTML=markup;layer._routeMarkup=markup;
      for(const tube of layer.querySelectorAll('[data-stream]'))tube.style.setProperty('--ab-stream',tube.dataset.stream);
    }
  }

  function searchBench(){
    stage.innerHTML='<div class="al-catalog"><div class="al-catalog-body"></div></div>';
    stage.classList.remove('al-pan-room');sizeBench();
    drawFields();
  }
  function drawFields(){
    const scope=group==='Decoded'||group==='Derived'?'Block':group;
    const term=fieldSearch.trim().toLowerCase().replace(/_/g,' ');
    const model=stageModel(),has=k=>model.sources.some(p=>p.length===1&&p[0]===k&&!blocked(p));
    const match=s=>!term||s.toLowerCase().replace(/_/g,' ').includes(term);
    const title=g=>lineage(g).map(k=>titles[k]).join(' › ');
    const branch=g=>'<button type="button" class="al-directory" data-al-action="browse:'+esc(g)+'">'+
      extractionGlass(g)+'<span>'+esc(titles[g])+'</span><b aria-hidden="true">›</b></button>';
    const leaf=(f,label=fieldLabel(f),hint='')=>{
      const active=has(f.id),g=groupFor(f);
      const sub=hint||(term?title(g):fieldHints[f.id]||({sats:'Satoshis',number:'Number',hex:'Bytes',text:'Text',bool:'Yes or no'})[f.type]||f.type);
      const opcode=/^(input|output|witness)_opcode$/.test(f.id);
      const detail=f.sourceBytes&&!opcode?btn('inspect:'+f.id,'Bytes','al-byte-view','aria-label="Original bytes and offset for '+esc(label)+'"'):'';
      return '<div class="al-field-row"><button type="button" class="al-take" data-al-action="take:'+esc(f.id)+'" aria-pressed="'+active+'">'+
        alchemyIcon(f.group,f)+'<span>'+esc(label)+'<small>'+esc(sub)+'</small></span><b aria-hidden="true">'+(active?'✓':opcode?'›':'+')+'</b></button>'+detail+'</div>';
    };
    const sections=[];
    function section(label,rows,klass){
      if(rows.length)sections.push('<section><h3>'+esc(label)+'</h3><div class="'+klass+'">'+rows.join('')+'</div></section>');
    }
    // An opcode query in Extract should point to a source rather than a dead
    // end or an obsolete single-byte extraction.
    const scriptQuery=term&&(match('opcodes pushed data push length length prefix bytes token position instruction bytes')||
      Object.values(opcodeNames).some(name=>match(name)));
    const children=Object.keys(parentOf).filter(g=>!['Decoded','Derived','Raw'].includes(g)&&
      (term?match(titles[g])||scriptQuery&&scriptGroup(g):parentOf[g]===scope));
    section(scriptQuery?'Select a script, then filter opcodes in Process':term?'Matching groups':'Explore',children.map(branch),'al-directories');
    const available=fields().filter(f=>!owner.has(f.id)&&!f.hidden&&f.id!=='decoded_block'&&!derived(f)&&
      !scriptGroup(groupFor(f))&&
      (term?match([f.id,fieldLabel(f),title(groupFor(f))].join(' ')):groupFor(f)===scope));
    section(term?'Matching fields':'Fields',available.map(f=>leaf(f)),'al-field-grid');
    {
      const entire=term?Object.values(whole).filter(k=>k!=='derived_block'&&match(k+' '+fieldLabel(field(k))+' '+titles[owner.get(k)])):
        scope==='Block'?['stored_block','raw_block']:[whole[scope]].filter(Boolean);
      section('Whole record',entire.map(k=>leaf(field(k),k==='stored_block'?'All block fields':k==='raw_block'?'Raw block bytes':titles[scope],
        k==='raw_block'?'Original Bitcoin serialization':'Include the complete record')),'al-field-grid');
    }
    q('.al-catalog-body').innerHTML=sections.join('')||'<p class="al-note">No matching Bitcoin fields</p>';
  }
  function showRack(){
    const {sources,steps}=stageModel();
    const kept=bottles.map(visualPath);
    const available=[...sources,...steps].filter(p=>!kept.some(t=>equal(t,p)));
    const final=unfinishedPaths();
    shelfPaths=[...available.filter(p=>final.some(t=>equal(t,p))),...available.filter(p=>!final.some(t=>equal(t,p)))];
    const entries=[...kept,...shelfPaths].map((p,i)=>{
      const stored=i<kept.length, f=field(p[0]), step=p.at(-1);
      const route=[fieldLabel(f),...p.slice(1).map(processTitle)].join(' › ');
      return {label:stored?bottles[i].name:p.length===1?fieldLabel(f):processTitle(step),
        detail:stored?interval(bottles[i]):p.length===1?titles[groupFor(f)]:describe(step),route,
        kind:global.GatewayCollectionKinds?.fromPath(p),kept:stored,paused:blocked(p),action:stored?'bottle:'+i:'rack:'+(i-kept.length),remove:stored?'discard-output:'+i:''};
    });
    q('.al-route').innerHTML='<span>Collection rack</span><small>'+kept.length+' of 16 collected</small>';
    if(entries.length){
      global.GatewayAlchemyRack.render(stage,entries);
      stage.querySelectorAll('.is-paused .al-vial-open').forEach(b=>b.disabled=true);
    }
    else stage.innerHTML='<div class="al-empty-area">Choose fields to fill the rack'+btn('station:0','Open Extract')+'</div>';
  }
  function graph(){
    const roots=[];nodes=[];
    const popup=reviewIndex===1&&scriptPopup();
    controls.classList.toggle('ab-script-panel',!!popup);
    const browser=reviewIndex<=0&&global.GatewayAlchemyUnpack&&['rest','source','continue'].includes(panel);
    stage.classList.toggle('ab-bench',!!browser);
    if(browser){
      stage.classList.remove('al-station-flat','al-pulse','al-compact','al-empty');
      controls.hidden=true;controls.replaceChildren();
      const scene=q('.al-scene');if(controls.parentElement!==scene)scene.append(controls);
      arrival='';benchView();return;
    }
    const rack=reviewIndex===2&&panel!=='bottle'&&global.GatewayAlchemyRack;
    stage.classList.toggle('al-station-flat',!!rack);
    if(rack){
      stage.classList.remove('al-pulse','al-compact');
      controls.hidden=true;controls.replaceChildren();q('.al-scene').append(controls);
      arrival='';
      showRack();sizeBench();
      return;
    }
    const picking=(panel==='category'&&!path.length)||(panel==='opcodes'&&!opcodeDraft.editing&&!popup)||['source','branch','replace','fields','block-filter','block-collect','block-range'].includes(panel)||(!path.length&&panel==='continue');
    function descend(g){
      let children=roots;
      for(const level of lineage(g)){
        let n=children.find(item=>item.group===level);
        if(!n){n={group:level,children:[]};children.push(n)}
        children=n.children;
      }
      return children;
    }
    function attach(p,i){
      if(reviewIndex===1&&blockRecord(p)){for(const key of blockParts)attach([key]);return}
      if(reviewIndex===0){
        p=nativeInput(p)||sourcePath(p);i=undefined;
      }
      if(reviewIndex>0&&blocked(p))return;
      if(reviewIndex===2){
        if(i!==undefined)roots.push({bottle:i});
        else if(!roots.some(n=>n.path&&equal(n.path,p))&&!bottles.some(b=>equal(visualPath(b),p)))roots.push({path:p,children:[]});
        return;
      }
      let parent=reviewIndex===1?roots:descend(groupFor(field(p[0]))),node;
      for(let n=reviewIndex!==1&&owner.has(p[0])?1:0;n<p.length;n++){
        node=parent.find(k=>k.path&&k.path.at(-1)===p[n]);
        if(!node){node={path:p.slice(0,n+1),children:[]};parent.push(node)}
        parent=node.children;
      }
      if(reviewIndex<0&&i!==undefined&&(p.length>1||direct(p[0])!==i))parent.push({bottle:i});
    }
    bottles.forEach((b,i)=>attach(visualPath(b),i));
    tips=unfinishedPaths();
    for(const tip of tips)attach(tip);
    if(reviewIndex===1)for(const source of stageModel().sources)attach(source);
    if(path.length)attach(path);
    if(reviewIndex<=0){
      if(picking||(panel==='rest'&&!path.length))descend(group);
      if(!roots.length)descend('Block');
    }
    const dock='<div class="al-dock"></div>';
    const editing=panel==='bottle'&&picked>=0;
    function tree(items,depth){
      return '<div class="al-fork">'+items.map(n=>{
        if(n.dock)return '<div class="al-branch">'+dock+'</div>';
        if(n.group){
          const g=n.group,selected=panel!=='rest'&&(picking?group===g:path.length===1&&owner.get(path[0])===g);
          const branches=selected&&panel!=='rest'?[panel==='continue'?{outlet:true}:{dock:true},...n.children]:n.children;
          const body='<button type="button" class="al-vessel al-level'+(arrival===g?' al-arriving':'')+'" aria-pressed="'+selected+'" style="--order:'+depth+'" data-al-action="level:'+g+'" title="'+'Actions for '+titles[g]+'">'+
            extractionGlass(g)+'<span>'+titles[g]+'</span>'+(whole[g]?badge(whole[g]):'')+'</button>';
          return '<div class="al-branch">'+(g==='Block'?body:removable(body,'discard-group:'+g,titles[g]))+(branches.length?tree(branches,depth+1):'')+'</div>';
        }
        if(n.outlet){
          const outlet=html=>'<div class="al-branch"><div class="al-outlet">'+html+'</div></div>';
          if(reviewIndex===-1&&apparatus){
            if(!path.length)return outlet(btn('station:0','Extract'));
            const options=stageModel();
            const input=options.sources.some(p=>equal(p,path));
            const ready=options.steps.some(p=>equal(p,path))||input;
            return outlet((input||!ready?btn('station:0','Extract'):'')+
              (ready&&!blocked(path)?btn('station:1','Process')+btn('station:2','Collect'):''));
          }
          if(reviewIndex===0){
            const input=path.length?info(path):null;
            const drill=!path.length||owner.has(path[0])&&path.length===1||instructionPath(path)||path.length===1&&input.first.sourceBytes||input.type==='hex'&&!input.hash;
            return outlet((drill?btn('extract','Extract'):'')+(path.at(-1)?.startsWith('opcodes ')?btn('edit-opcodes','Edit opcodes'):'')+
              (path.length?btn('station:1','Process')+btn('station:2','Collect'):btn('fields','Saved fields')));
          }
          if(reviewIndex===2)return outlet(btn('bottle','Collect'));
          if(!path.length)return '<div class="al-branch"><div class="al-outlet" role="group" aria-label="Block actions">'+
            btn('extract','Extract')+btn('filter','Filter')+categoryButtons(path)+btn('op:since','Height range')+btn('bottle','Collect')+btn('branch','Branch')+
            btn('fields','Saved fields')+btn('presets','Presets')+'</div></div>';
          const level=path.length===1&&owner.get(path[0]);
          const kept=path.length===1?direct(path[0]):-1;
          const input=info(path);
          const canExtract=instructionPath(path)||(level&&level!=='Derived')||(path.length===1&&input.first.sourceBytes)||(input.type==='hex'&&!input.hash);
          return '<div class="al-branch"><div class="al-outlet" role="group" aria-label="Vessel actions">'+
            (canExtract?btn('extract','Extract'):'')+
            (instructionPath(path)&&reviewIndex===1?btn('instruction-fields','Instruction fields'):'')+
            (path.at(-1).startsWith('opcodes ')?btn('edit-opcodes','Edit opcodes'):'')+
            (completeWitness(path)?btn('read','Read structure'):'')+
            (sequenceStep(path.at(-1))?btn('edit-counter','Edit counter'):'')+
            (positionStep(path.at(-1))?btn('edit-positions','Edit rules'):'')+
            (claimStep(path.at(-1))?btn('edit-claims','Edit claims'):'')+
            (scriptReader(path)?btn('edit-reader','Edit rules'):'')+
            (allocatable(path.at(-1))?btn('edit-allocation','Edit allocation'):'')+
            (markStep(path.at(-1))||propagates(path.at(-1))?btn('edit-mark','Edit mark'):'')+
            (path.at(-1).startsWith('parse ')?btn('edit-parser','Edit fields'):'')+
            (path.at(-1).startsWith('memory ')?btn('edit-memory','Edit memory'):'')+
            (input.type==='record'?btn('op:field','Extract field')+btn('op:memory','Memory','','title="Look up or update a value for each key across blocks"'):'')+
            (rangeOf(path)?'':btn('filter',reviewIndex===1&&instructionPath(path)?'Filter opcodes':'Filter')+categoryButtons(path)+btn('op:since',isGate(path.at(-1))?'Edit height range':'Height range'))+
            btn('branch','Branch','','title="Start another path and keep existing collections"')+
            (path.length>1?btn('undo','Back one step'):'')+
            btn('save-field','Save as field','','title="Reuse this source and its connected steps in another recipe"')+(kept>=0?btn('bottle:'+kept,'Collect','', 'title="Edit this collection"')+btn('unkeep','Stop collecting','', 'title="Remove only '+esc(bottles[kept].name)+' from this draft. Keep the flask and its branches."')+viewInTable(kept):btn('bottle','Collect','', 'aria-label="Add a collection bottle"'))+'</div></div>';
        }
        if(!n.path){
          const b=bottles[n.bottle];
          const output=vessel('bottle:'+n.bottle,'out',b.name,interval(b),editing&&picked===n.bottle,depth);
          return '<div class="al-branch">'+removable(output,'discard-output:'+n.bottle,'collection '+b.name)+(editing&&picked===n.bottle?tree([{dock:true}],depth+1):'')+'</div>';
        }
        const p=n.path,source=p.length===1,last=p.at(-1),f=field(p[0]),index=nodes.push(p)-1;
        const selected=panel!=='rest'&&!picking&&equal(p,path)&&!editing;
        const kind=rangeOf(p)?'sum':words(last)[0];
        const node=source?ingredientNode(index,f,selected):removable(vessel('node:'+index,kind,processTitle(last),describe(last),selected,depth),
          'discard:'+index,processTitle(last)+' · '+describe(last));
        const children=selected&&!popup?[panel==='continue'?{outlet:true}:{dock:true},...n.children]:n.children;
        return '<div class="al-branch">'+node+(children.length?tree(children,depth+1):'')+'</div>';
      }).join('')+'</div>'
    }
    const activeField=path.length?field(path[0]):null;
    const route=lineage(picking?group:activeField?groupFor(activeField):group);
    q('.al-route').innerHTML=reviewIndex>0?esc(reviewIndex===1?'Selected fields › Operations':'Outputs › Collection bottles'):route.map(g=>btn('level:'+g,titles[g],'al-crumb')).join(' <span>›</span> ')+
      (!picking&&activeField&&!owner.has(activeField.id)?' <span>›</span> '+esc(fieldLabel(activeField)):'')+(bottles.length?'<small>'+bottles.length+' collected</small>':'');
    stage.classList.toggle('al-compact',bottles.length+tips.length>1);
    stage.classList.toggle('al-empty',!path.length&&!bottles.length&&!tips.length);
    stage.classList.remove('al-pulse');
    stage.innerHTML=tree(roots,0)+'<svg class="al-pipework" aria-hidden="true" focusable="false"></svg>';
    if(reviewIndex>0&&!roots.length){
      stage.innerHTML='<div class="al-empty-area">'+(paused.size?'Inputs paused':reviewIndex===1?'No fields selected':'No results to collect')+btn('station:0','Open Extract')+'</div>';
    }
    if(reviewIndex<0&&apparatus){
      stage.querySelectorAll('.al-edit').forEach(b=>b.remove());
      if(paused.size)q('.al-route').insertAdjacentHTML('beforeend',btn('station:0','Paused · Restore inputs'));
    }
    if(reviewIndex===1){
      const wide=workspace.classList.contains('al-wide-bench');
      q('.al-route').innerHTML=btn('rail',wide?'Show inputs':'Hide inputs','al-rail-toggle','aria-expanded="'+!wide+'" aria-controls="al-stage-review"')+
        (path.length?esc([fieldLabel(field(path[0])),...path.slice(1).map(processTitle)].join(' › ')):'Processing bench');
      stage.querySelectorAll('.al-edit,.al-outlet [data-al-action="extract"],.al-outlet [data-al-action^="bottle"],.al-outlet [data-al-action="unkeep"],.al-outlet [data-al-action="save-field"]').forEach(b=>{
        if(b.matches('.al-edit')&&!b.parentElement.querySelector('.al-part'))return;
        b.remove();
      });
      const menu=stage.querySelector('.al-outlet');
      if(menu&&path.length===1&&owner.has(path[0]))menu.querySelector('[data-al-action="branch"]')?.remove();
      if(menu)menu.insertAdjacentHTML('beforeend',btn('station:2','Collect'));
    }
    if(reviewIndex===2)stage.querySelectorAll('.al-edit').forEach(b=>{if(!b.parentElement.querySelector('[data-al-action^="bottle:"]'))b.remove()});
    if(reviewIndex>=0)controls.querySelectorAll('[data-al-action="add-and-collect"]').forEach(b=>b.hidden=true);
    if(reviewIndex===0)controls.querySelectorAll('[data-al-action="read"]').forEach(b=>b.hidden=true);
    if(arrival){
      const target=stage.querySelector('.al-vessel[aria-pressed=true]');
      target?.classList.add('al-arriving');
      target?.closest('.al-branch')?.classList.add('al-pouring');
      arrival='';
    }
    const socket=stage.querySelector('.al-dock');
    (popup||panel==='library'?q('.al-scene'):socket||q('.al-scene')).append(controls);
    controls.dataset.panel=panel;
    controls.querySelectorAll('.al-mini').forEach(c=>glass(c,c.dataset.kind,true,false));
    stage.querySelectorAll('.al-vessel canvas').forEach(c=>glass(c,c.dataset.kind,!!roots.length,c.parentElement.getAttribute('aria-pressed')==='true'));
    sizeBench();
    const selected=stage.querySelector('.al-vessel[aria-pressed=true]');
    if(selected&&visible){
      const wrap=stage.parentElement,bounds=wrap.getBoundingClientRect();
      const node=selected.getBoundingClientRect(),outlet=(socket||stage.querySelector('.al-outlet'))?.getBoundingClientRect();
      const top=outlet?Math.min(node.top,outlet.top):node.top;
      const bottom=outlet?Math.max(node.bottom,outlet.bottom):node.bottom;
      const box=outlet?new DOMRect(node.left,top,outlet.right-node.left,bottom-top):node;
      if(outlet&&box.height>bounds.height-12)wrap.scrollTop+=outlet.top-bounds.top-6;
      else if(box.bottom>bounds.bottom||box.top<bounds.top)wrap.scrollTop+=box.top-bounds.top-(bounds.height-box.height)/2;
      if(socket&&box.width>bounds.width-20)wrap.scrollLeft+=outlet.right-bounds.right+10;
      else if(box.right>bounds.right||box.left<bounds.left)wrap.scrollLeft+=box.left-bounds.left-(bounds.width-box.width)/2;
    }
  }
  // Keep the pattern editor inside the vessel dock. Draft edits don't alter
  // existing branches until Connect / Update, including during a rule test.
  const presetsKey='gateway.alchemy.readers.v1';
  let readerOptions=[],readerOrigin='';
  function localReaders(){
    try{
      const a=JSON.parse(global.localStorage.getItem(presetsKey)||'[]');
      return Array.isArray(a)?a.filter(s=>s&&typeof s.name==='string'&&Array.isArray(s.start)&&Array.isArray(s.fields)):[];
    }catch{return []}
  }
  const tokenKinds=[['op','Opcode'],['text','Push text'],['push','Push hex']];
  const opcodeNames=scriptOps.names;
  const opcodeList='<datalist id="al-opcodes">'+Object.entries(opcodeNames).map(([n,op])=>'<option value="'+op+'">'+n+'</option>').join('')+'</datalist>';
  function opcode(text,min=0){
    const code=scriptOps.parse(text);
    if(code===undefined||code<min)throw Error('Choose an opcode name or a byte from '+min+' to 255.');
    return code;
  }
  function explainOpcode(input){
    const code=scriptOps.parse(input.value);
    id('opcode-help').textContent=code===undefined?'Search by name, decimal or hex.':
      scriptOps.name(code)+' · '+code+' · 0x'+code.toString(16).padStart(2,'0')+' · '+scriptOps.describe(code);
  }
  function tokenRow(t){
    let kind='op',value=opcodeNames[t.op]??t.op;
    if(t.push!=null){
      kind='push';value=t.push;
      const bytes=Uint8Array.from(t.push.match(/../g)||[],b=>parseInt(b,16));
      const text=new TextDecoder().decode(bytes);
      if(text&&/^[ -~]+$/.test(text)){kind='text';value=text}
    }
    return '<div class="al-rule" data-rule="token"><select aria-label="Token kind">'+opts(tokenKinds,kind)+'</select>'+
      '<input aria-label="Match token" '+(kind==='op'?'list="al-opcodes"':'')+' spellcheck="false" placeholder="'+({op:'0–255',push:'Hex bytes',text:'Text'})[kind]+'" value="'+esc(value)+'">'+
      btn('delete-rule','×','','aria-label="Remove token"')+'</div>';
  }
  function tagRow(f){
    return '<div class="al-rule" data-rule="tag"><input aria-label="Tag bytes in hex" spellcheck="false" placeholder="01" value="'+esc(f.tag)+'">'+
      '<input aria-label="Output field" placeholder="field_name" maxlength="48" value="'+esc(f.name)+'">'+
      '<select aria-label="Field type">'+opts([['utf8','Text'],['hex','Bytes'],['uint','UInt LE'],['ref','TxID + index'],['concat','Join bytes']],f.type)+'</select>'+
      btn('delete-rule','×','','aria-label="Remove field"')+'</div>';
  }
  function drawReader(s,index=''){
    const blank={name:'',start:[{op:0}],separator:'',end:104,fields:[]};
    s=s||blank;
    const label=readerOrigin?'Update rules':'Connect';
    controls.innerHTML='<div class="al-tools"><h2>Read structure</h2>'+btn('reader-cancel','Cancel')+'</div>'+
      opcodeList+'<div class="al-reader"><div class="al-row"><label>Start with<select id="al-reader-preset">'+
        opts([['','Custom'],['blank','New structure'],...readerOptions.map(({label},i)=>[String(i),label])],String(index))+'</select></label>'+
        '<label>Process name<input id="al-reader-name" maxlength="80" value="'+esc(s.name)+'" placeholder="Name this reader"></label></div>'+
      '<section><h3>1 · Match in order</h3><div id="al-start">'+s.start.map(tokenRow).join('')+'</div>'+
      btn('add-token','+ Token')+'<small>Use an opcode number or name, or match pushed bytes.</small></section>'+
      '<section><h3>2 · Read tag and value pairs</h3><div id="al-tags">'+s.fields.map(tagRow).join('')+'</div>'+
      btn('add-tag','+ Field')+'<small>Tags are hex. Join bytes combines repeated tags in order, such as tag 05 for CBOR metadata.</small></section>'+
      '<section><h3>3 · Join body bytes</h3><div class="al-row">'+
      '<label>Separator in hex<input id="al-separator" placeholder="Empty push" spellcheck="false" value="'+esc(s.separator)+'"></label>'+
      '<label>End opcode<input id="al-end" list="al-opcodes" value="'+esc(opcodeNames[s.end]??s.end)+'"></label></div>'+
      '<small>At a tag position, the separator starts the body. Emit one record per match.</small></section>'+
      (protocols?.editor(s)||'')+
      '<div class="al-row al-rule-actions">'+btn('save-reader','Save preset','','title="Reuse this process in this browser. Saved recipes also include their own rules."')+
      btn('test-reader','Test rules')+btn('connect-reader',label,'primary')+'</div></div>';
    controls.scrollTop=0;
  }
  async function openReader(editing){
    readerOrigin=editing?path.at(-1):'';
    readerOptions=[...(protocols?.presets||[]),...localReaders().map(s=>({s,label:s.name+' · local'}))];
    try{
      const seen=new Set();
      for(const r of await list()){
        for(const step of (r.recipe||'').split(/\r?\n/)){
          if(!step.startsWith('structure ')||seen.has(step))continue;
          try{const s=decodeReader(step);readerOptions.push({s,label:s.name+' · '+r.title});seen.add(step)}catch{}
        }
      }
    }catch{/* Offline editing still has the current definition and local presets. */}
    panel='reader';controls.hidden=false;
    drawReader(editing?decodeReader(readerOrigin):null,editing?'':'blank');graph();
  }
  function readRules(){
    function hex(v,what,max=520,allowEmpty=true){
      v=v.replace(/\s/g,'').toLowerCase();
      if(!/^(?:[\da-f]{2})*$/.test(v)||(!v&&!allowEmpty)||v.length>max*2)throw Error(what+' needs '+(allowEmpty?'0':'1')+'–'+max+' bytes in hex.');
      return v;
    }
    const name=id('reader-name').value.trim();
    if(!name)throw Error('Name the process first.');
    const start=Array.from(id('start').children,row=>{
      const [kind,input]=row.children;
      return kind.value==='op'?{op:opcode(input.value)}:{push:hex(kind.value==='text'?hexOf(new TextEncoder().encode(input.value)):input.value,'Push')};
    });
    if(!start.length||start.length>16)throw Error('Choose 1–16 tokens to match in order.');
    const names=new Set(reservedOutputs),tags=new Set();
    const fields=Array.from(id('tags').children,row=>{
      const [key,input,type]=row.children,tag=hex(key.value,'Tag',32,false),name=input.value.trim().toLowerCase().replace(/\s+/g,'_');
      if(!identifier.test(name)||names.has(name))throw Error('Choose a unique field name starting with a letter. Use letters, numbers and underscores.');
      if(tags.has(tag))throw Error('Map each tag only once.');
      names.add(name);tags.add(tag);
      return {tag,name,type:type.value};
    });
    const separator=hex(id('separator').value,'Separator');
    if(tags.has(separator))throw Error('The body separator cannot also be a field tag.');
    const end=opcode(id('end').value,80);
    if(end>80&&end<97)throw Error('Use a non-push opcode to end each match.');
    return {name,start,end,separator,fields,...protocols?.read(controls,names)};
  }
  function readerInput(){return readerOrigin?path.slice(0,-1):path}
  function readerPath(){
    return [...readerInput(),'structure '+encodeReader(readRules())];
  }
  let parserFormat='',editingParser=false;
  function parserSegment(key=''){
    const index=typeof key==='number';
    return '<div class="al-parse-step"><select aria-label="Path step">'+opts([['key','Key'],['index','Index']],index?'index':'key')+'</select>'+
      '<input aria-label="Key or index" spellcheck="false" '+(index?'type="number" min="0" max="4095"':'placeholder="Map key"')+' value="'+esc(key)+'">'+
      btn('remove-segment','×','','aria-label="Remove path step"')+'</div>';
  }
  function parserRow(rule={name:'',path:[''],type:'text'}){
    return '<section class="al-parse-rule"><div class="al-parse-heading"><label>Field name<input aria-label="Field name" maxlength="48" placeholder="protocol" value="'+esc(rule.name)+'"></label>'+
      '<label>Type<select aria-label="Output type">'+opts([['text','Text'],['uint','Unsigned integer'],['hex','Hex bytes'],['bool','True or false']],rule.type)+'</select></label>'+
      btn('remove-parse','×','','aria-label="Remove parsed field"')+'</div>'+
      '<div class="al-parse-path">'+rule.path.map(parserSegment).join('')+'</div>'+btn('add-segment','+ Path step')+'</section>';
  }
  function openParser(format,editing){
    parserFormat=format;editingParser=editing;
    const rules=editing?parserRules(path.at(-1)):[undefined];
    panel='parser';controls.hidden=false;
    controls.innerHTML='<div class="al-tools"><h2>'+parserLabels[format]+'</h2>'+btn('continue','Cancel')+'</div>'+
      '<div class="al-reader al-parser"><small>Follow keys and array indices in order. The first index is 0. Remove all steps to read the whole value.</small>'+
      '<div id="al-parse-rows">'+rules.map(parserRow).join('')+'</div>'+btn('add-parse','+ Field')+
      '<small>Missing values are skipped. A record needs at least one match.</small>'+
      '<div class="al-row al-rule-actions">'+btn('test-parser','Test fields')+btn('connect-parser',editing?'Update fields':'Connect','primary')+'</div></div>';
    controls.scrollTop=0;graph();
    id('parse-rows').querySelector('input').focus({preventScroll:true});
  }
  function parserPath(){
    const rules=Array.from(id('parse-rows').children,row=>{
      const name=row.querySelector('.al-parse-heading input').value.trim().toLowerCase().replace(/\s+/g,'_');
      const type=row.querySelector('.al-parse-heading select').value;
      const path=Array.from(row.querySelectorAll('.al-parse-step'),node=>{
        const input=node.querySelector('input');
        if(node.querySelector('select').value==='key')return input.value;
        if(!input.value||!input.checkValidity())throw Error('Use an array index from 0 to 4095.');
        return Number(input.value);
      });
      return {name,path,type};
    });
    const step='parse '+parserFormat+' '+encodeReader(validateParser(rules));
    return [...(editingParser?path.slice(0,-1):path),step];
  }
  function connectParser(){
    const next=parserPath();
    if(!editingParser){connect(next.at(-1));return}
    const before=recordFields(path),after=recordFields(next);
    // Check every attached branch before mutating any of them. A later
    // parser starts an independent namespace, even if names coincide.
    const affected=[...bottles.map(b=>b.path),...tips].filter(p=>prefix(path,p));
    for(const p of affected){
      for(const step of p.slice(path.length)){
        if(/^(parse |commit by |ledger |resolve |track |structure |allocate )/.test(step))break;
        const key=dependencyFields(step).find(k=>before[k]!==after[k]);
        if(key)throw Error('A connected branch uses '+friendly(key)+'. Remove it before renaming this field or changing its type.');
      }
    }
    if(!equal(path,next)){
      for(const p of affected)p[path.length-1]=next.at(-1);
      change();
    }
    path=next;arrival=path.at(-1);panel='continue';picked=-1;view='preview';render();
  }
  function dependencyFields(step){
    if(step.startsWith('memory ')){
      const {keys,value,field}=memoryRule(step);
      return [...keys,value,field].filter(k=>k&&k!=='-');
    }
    const key=/^(?:first by |unseen by |tally by |field )([a-z][a-z0-9_]*)$/.exec(step)?.[1]||/^filter ([a-z][a-z0-9_]*) (?:eq|le|ge|contains) /.exec(step)?.[1];
    return key?[key]:[];
  }
  function applyReader(){
    const next=readerPath();
    if(readerOrigin){
      const before=readerFields(decodeReader(readerOrigin)),after=readerFields(decodeReader(next.at(-1)));
      const affected=[...bottles.map(b=>b.path),...tips].filter(p=>prefix(path,p));
      for(const p of affected){
        for(const step of p.slice(path.length)){
          if(/^(commit by |parse |allocate )/.test(step))break;
          const key=dependencyFields(step).find(k=>before[k]!==after[k]);
          if(key)throw Error('The '+friendly(key)+' branch uses this field. Remove its collection before changing the name or type.');
        }
      }
      for(const p of affected)p[path.length-1]=next.at(-1);
    }else keepTip(next);
    path=next;panel='continue';arrival=next.at(-1);picked=-1;view='preview';change();render();
  }
  // Store a self-contained, single-output recipe. Reader rules, filters and
  // stateful steps remain editable even if the original recipe is deleted.
  const fieldsKey='gateway.alchemy.fields.v1';
  function savedFields(){
    const values=JSON.parse(global.localStorage.getItem(fieldsKey)||'[]');
    if(!Array.isArray(values))throw Error('Could not read saved fields in this browser.');
    return values.filter(v=>v&&identifier.test(v.name)&&typeof v.recipe==='string');
  }
  function fieldSummary(p){
    return [fieldLabel(field(p[0])),...p.slice(1).map(s=>{
      const op=words(s)[0];
      return ['structure','field','range'].includes(op)?describe(s):(processes[op]||friendly(op))+' · '+describe(s);
    })].join(' → ');
  }
  function checkColourConflict(step,previous){
    if(bottles.some(({path:p})=>propagates(p[2])&&p[1]!==previous&&p[1]!==step&&words(p[1])[5]===words(step)[5]))
      throw Error('Another tracked range already uses this label. Choose a different label.');
  }
  function allocationOrder(){return directionNames.map(name=>id(name).value).join(' ')}
  function showAllocation(){
    const generic=!!id('capacities'),policy=allocationOrder();
    const [take,fill,reserve]=words(policy);
    const title=id('order-name'),example=id('order-example');
    title.textContent=generic?(policy===defaultAllocationOrder?'Default order':'Custom order'):orderName(policy);
    title.classList.toggle('al-custom',policy!==defaultAllocationOrder);
    try{
      // The generic example matches the six-unit preset. Fees use two sats.
      // Use integer endpoints, with no expansion into individual satoshis.
      const sizes=checkedCapacities(generic?id('capacities').value:'2,3').split(',').map(BigInt);
      const paid=sizes.reduce((n,size)=>n+size,0n);
      const excess=generic?1n:2n;
      const total=paid+excess>18446744073709551615n?18446744073709551615n:paid+excess;
      const base=reserve==='first'?total-paid:0n;
      let used=0n;
      const span=(a,b)=>a===b?String(a):a+' → '+b;
      const rows=sizes.map((size,i)=>{
        const pos=fill==='first'?used:paid-used-size;
        const low=base+(take==='first'?pos:paid-pos-size),high=low+size-1n;
        used+=size;
        return '<div><span>'+(generic?'Destination ':'Output ')+i+'</span><strong>'+
          (size===0n?'Empty':take==='first'?span(low,high):span(high,low))+'</strong></div>';
      });
      example.innerHTML='<p>Example · '+total+(generic?' units':' sats')+' numbered from 0</p>'+
        rows.join('')+'<div><span>'+(generic?'Remainder':'Fee')+'</span><strong>'+
        (total===paid?'Empty':reserve==='first'?span(0n,base-1n):span(paid,total-1n))+'</strong></div>';
    }catch(e){example.textContent=e.message}
  }
  function applyAllocation(){
    const previous=path.at(-1),editing=op==='edit-allocation';
    const policy=allocationOrder();
    const generic=!!id('capacities');
    const ranges=previous?.startsWith('assign_ranges ');
    const base=ranges?'assign_ranges':generic?'allocate '+checkedCapacities(id('capacities').value):propagates(previous)?'propagate':'ledger '+ledgerMode(path);
    let step=ranges||generic||policy!==defaultAllocationOrder?base+' '+policy:base;
    if(!editing){connect(step);return}
    // Preserve explicit default directions if an imported step used them.
    if(!generic&&policy===orderOf(previous))step=previous;
    if(step!==previous){
      const next=[...path.slice(0,-1),step],all=[...bottles.map(b=>b.path),...tips];
      if(all.some(p=>prefix(next,p)))throw Error('That allocation already has a branch. Select its flask to continue.');
      const shared=ranges||previous.startsWith('ledger ');
      const affected=all.filter(p=>shared?satMode(ledgerMode(p)):prefix(path,p));
      // The signed direction fields exist only on custom trackers.
      if(!generic&&policy===defaultAllocationOrder){
        const removed=shared?['stride','source_stride']:['source_step','origin_step'];
        for(const p of affected)for(const child of p.slice(shared?(p[1]==='outputs'?3:2):path.length)){
          if(/^(commit by |parse |allocate )/.test(child))break;
          const field=dependencyFields(child).find(k=>removed.includes(k));
          if(field)throw Error('Remove the branch using '+field+' before switching to first in, first out with fees last.');
        }
      }
      for(const p of affected){
        if(!shared)p[path.length-1]=step;
        else if(p[0]==='decoded_output')p[1]='assign_ranges '+policy;
        else if(p[1]==='outputs')p[2]='assign_ranges '+policy;
        else p[1]='ledger '+ledgerMode(p)+(policy===defaultAllocationOrder?'':' '+policy);
      }
      if(affected.length)change();
      path=next;arrival=step;clearTest();
    }
    panel='continue';picked=-1;view='preview';render();
  }
  function heightInputs(p){
    const tail=collection(p,'').path.at(-1);
    const [,from='',until='']=isGate(tail)?words(tail):[];
    return '<div class="al-gate">'+
      '<label>From block<input id="al-since" type="number" min="0" max="2147483647" step="1" placeholder="0" value="'+esc(from)+'"></label>'+
      '<label>Through block<input id="al-until" type="number" min="0" max="2147483647" step="1" placeholder="No end" value="'+esc(until==='*'?'':until)+'"></label></div>';
  }
  // A recurring sum is a collection suffix. A height gate must precede it
  // in the recipe, even when the user opens it from the final vial.
  function gatedPath(){
    const result=collection(path,''),p=result.path;
    const old=isGate(p.at(-1))?p.pop():null;
    const from=id('since'),until=id('until');
    if(!from.checkValidity()||!until.checkValidity())throw Error('Enter nonnegative whole block heights.');
    if(from.value!==''||until.value!==''){
      const start=validateHeight(from.value||'0'),end=until.value===''?'*':validateHeight(until.value);
      if(end!=='*'&&end<start)throw Error('The last block must be at or above the first block.');
      p.push(old==='since '+start&&end==='*'?old:'between '+start+' '+end);
    }
    if(gateStart(p)>gateEnd(p))throw Error('Choose a range that overlaps the earlier height range on this branch.');
    return visualPath(result);
  }
  function alignRange(p){
    if(needsState({path:p})||bottles.some(needsState))return;
    const start=gateStart(p),end=gateEnd(p);
    if(Number(id('from').value)<start||Number(id('from').value)>end||Number(id('to').value)>end)
      id('from').value=id('to').value=start;
  }
  function storeField(){
    const name=id('name').value.trim().toLowerCase().replace(/\s+/g,'_');
    if(!identifier.test(name))throw Error('Start with a letter. Use letters, numbers and underscores only.');
    const b=collection(panel==='bottle'?gatedPath():path,name);
    const recipe=compile([b],needsState(b)?validateHeight(id('origin').value):0);
    const all=savedFields(),index=all.findIndex(v=>v.name===name);
    if(index!==-1){
      if(!global.confirm('Replace the saved field '+name+'? Existing recipes keep their current steps.'))return;
      all.splice(index,1);
    }
    all.unshift({name,recipe});
    global.localStorage.setItem(fieldsKey,JSON.stringify(all));
    message('Saved '+name+' in this browser. Open Blocks → Saved fields to use it in a recipe.');
  }
  function reuseField(name){
    const entry=savedFields().find(f=>f.name===name);
    if(!entry)throw Error('This field is no longer available. Reopen Saved fields.');
    const {bottles:[b],origin}=parse(entry.recipe);
    const p=visualPath(b);
    const existing=bottles.find(other=>equal(visualPath(other),p));
    if(needsState(b)&&hasStatefulPath()&&validateHeight(id('origin').value)!==origin)
      throw Error('This field starts at block '+origin+'. Stateful fields in one recipe must share the same track start.');
    if(!existing){
      if(needsState(b)&&!hasStatefulPath())id('origin').value=id('from').value=id('to').value=origin;
      keepTip(p);tipNames.set(JSON.stringify(p),name);clearTest();
    }
    path=p;group=groupFor(field(p[0]));arrival=p.at(-1);picked=-1;pending.clear();panel='continue';view='preview';render();
    message(existing?'Already collected as '+existing.name+'. Selected its branch.':'Added '+b.name+'. Choose Collect to keep its results.');
  }
  let category='';
  const memoryKeys=()=>['','-1','-2','-3'].map(s=>id('memory-key'+s).value).filter(Boolean);
  function checkMemoryDraft(next,editing){
    const all=[...bottles.map(b=>b.path),...tips];
    const updated=all.map(p=>editing&&prefix(path,p)?[...next,...p.slice(path.length)]:p);
    return checkMemoryStores([...updated,next]);
  }
  function chooser(){
    controls.hidden=panel==='rest'||panel==='continue';
    if(controls.hidden){controls.replaceChildren();return}
    const header=(label,tools='')=>'<div class="al-tools"><h2>'+esc(label)+'</h2><div class="al-row">'+tools+'</div></div>';
    const choice=(a,n,d)=>'<button class="al-choice" type="button" data-al-action="'+esc(a)+'">'+
      (a.startsWith('op:')?'<canvas class="al-mini" aria-hidden="true" data-kind="'+esc(a.slice(3))+'"></canvas>':'')+
      '<span>'+esc(n)+'</span><small>'+esc(d)+'</small></button>';
    const select=(k,label,values,val)=>'<label>'+esc(label)+'<select id="al-'+k+'">'+opts(values,val)+'</select></label>';
    const note=t=>'<p class="al-note">'+esc(t)+'</p>';
    if(panel==='opcodes'){opcodePicker(header);return}
    if(panel==='script-parts'){
      const available=availableParts(path.slice().reverse().find(s=>s.startsWith('opcodes ')));
      const sources=stageModel().steps;
      const part=k=>{
        const [label,hint]=instructionParts[k];
        const used=sources.some(s=>prefix([...path,'instruction '+k],s));
        return '<button type="button" class="al-choice" data-al-action="part:'+k+'" '+(used?'disabled':'')+'><span>'+label+(used?' ✓':'')+'</span><small>'+hint+'</small></button>';
      };
      controls.innerHTML=header(path.at(-1).startsWith('opcodes ')?esc(describe(path.at(-1))):'Instruction fields',btn('back-opcodes','Close'))+
        (available.includes('push')?part('push'):'')+
        '<details class="ab-op-bytes"><summary>Bytes and positions</summary>'+
        available.filter(k=>k!=='push').map(part).join('')+'</details>';
      return
    }
    if(panel==='fields'){
      const all=savedFields();
      controls.innerHTML=header('Saved fields',btn('level:Block','Back'))+
        note('Choose a field to add its source and steps to the bench. Use Collect to keep its results.')+
        (all.length?all.map(entry=>{
          let body;
          try{
            const {bottles:[b],origin}=parse(entry.recipe);
            body=choice('reuse-field:'+entry.name,entry.name,fieldSummary(visualPath(b))+(needsState(b)?' · From block '+origin:''));
          }catch{body=note(entry.name+' · This field requires a different version of Alchemy.')}
          return '<div class="al-saved-field">'+body+btn('forget-field:'+entry.name,'×','','aria-label="Delete saved field '+esc(entry.name)+'" title="Delete from Saved fields"')+'</div>';
        }).join(''):note('Choose Save as field on a flask to reuse its branch here.'));
      return
    }
    const blockInputs=()=>'<div class="al-grid al-shelf al-streams">'+['Raw','Decoded','Derived'].map(g=>
      '<button class="al-choice al-sample al-pick" type="button" data-al-action="block-input:'+g+'">'+alchemyIcon(g)+'<span>'+titles[g]+'</span></button>').join('')+'</div>';
    if(panel==='block-filter'||panel==='block-range'){
      const range=panel==='block-range';
      const keys=['height','transaction_count','block_size','block_weight','timestamp','block_hash','difficulty_period','halving_era','subsidy_sats'];
      controls.innerHTML=header(range?'Choose a field to limit by height':'Filter a block field',btn('level:Block','Back'))+
        '<div class="al-grid al-shelf">'+keys.map(key=>{
          const f=field(key);
          return '<button type="button" class="al-choice al-sample al-pick" data-al-action="filter-source:'+key+'">'+alchemyIcon(f.group,f)+'<span>'+esc(f.label)+'</span></button>';
        }).join('')+'</div>'+note(range?'A height range limits this branch. Other branches keep their own ranges.':'Keep matching values with their block height.')+
        '<section class="al-section"><h3>Whole block collections</h3>'+blockInputs()+'</section>';
      return
    }
    if(panel==='block-collect'){
      controls.innerHTML=header('Collect blocks as',btn('level:Block','Back'))+blockInputs();
      return
    }
    const addRow=()=>'<div class="al-add-row"><span role="status">Choose fields</span>'+
      btn('add-picks','Add','primary','disabled title="Place temporary flasks on the bench"')+
      btn('add-and-collect','Add and collect','','disabled title="Add the fields and keep their results"')+'</div>';
    const tile=(a,k,label,desc,icon)=>{
      const editing=panel==='replace';
      const added=!editing&&[...bottles.map(visualPath),...tips].some(p=>leadsTo([k],p));
      return '<button type="button" class="al-choice al-sample al-pick'+(added?' al-added':'')+'" data-al-action="'+esc(a)+'" aria-pressed="'+(editing?k===replacing:pending.has(k))+'">'+icon+'<span>'+esc(label)+'</span><small>'+esc(added?(direct(k)>=0?'Kept · Open':'On bench · Open'):desc)+'</small></button>';
    };
    const scriptHints={token_offset:'Start of this instruction in the block',token_bytes:'Entire instruction, including data',token_length:'Size including opcode and prefix',opcode:'Choose one, several or all',push:'Data carried by a push',push_prefix:'Explicit length bytes',push_length:'Number of data bytes'};
    const fieldTile=f=>tile('field:'+f.id,f.id,fieldLabel(f),fieldHints[f.id]||scriptHints[f.id.replace(/^(input|output|witness)_/,'')]||({sats:'Satoshis',number:'Number',hex:'Hex bytes',text:'Text',bool:'True or false'})[f.type]||f.type,alchemyIcon(f.group,f));
    if(panel==='fork'){
      controls.innerHTML=header('Branch from this flask',btn('continue','Back'))+
        note('Choose what this new branch will do. Existing collections stay connected.')+
        '<div class="al-grid">'+btn('filter','Filter')+categoryButtons(path)+btn('op:since','Height range')+'</div>';
      return
    }
    if(panel==='category'){
      const items=offerings(path)[category];
      const cards=items.filter(item=>!item.field).map(({action,title,hint})=>choice(action,title,hint)).join('');
      const picks=items.filter(item=>item.field).map(item=>fieldTile(item.field)).join('');
      controls.innerHTML=header(categories[category],btn('continue','Back'))+
        (picks?'<div class="al-grid al-shelf al-fields">'+picks+'</div>'+addRow():'')+
        (cards?'<div class="al-grid">'+cards+'</div>':'');
      return
    }
    const sourceChoices=f=>{
      if(!f?.sourceBytes)return '';
      return '<section class="al-section"><h3>Source in block</h3><div class="al-grid al-shelf">'+
        tile('field:'+f.sourceBytes,f.sourceBytes,'Original bytes','In Bitcoin byte order',alchemyIcon('Raw'))+
        tile('field:'+f.sourceOffset,f.sourceOffset,'Byte offset','From the start of the block',alchemyIcon(f.group,field(f.sourceOffset)))+'</div></section>';
    };
    if(panel==='instruction'){
      const cards=Object.entries(instructionParts).filter(([key])=>!derived(instructionField(path[0],key)));
      controls.innerHTML=header('Extract from matching instructions',btn('continue','Back'))+
        '<div class="al-grid">'+cards.map(([key,[title,hint]])=>choice('instruction:'+key,title,hint)).join('')+'</div>'+
        note('The filter stays in place. Instructions without the selected data are skipped.');
      return
    }
    if(panel==='origin'){
      const f=field(path[0]);
      controls.innerHTML=header('Extract from '+esc(f.label),btn('continue','Back'))+sourceChoices(f)+
        (info(path).type==='hex'&&!info(path).hash?btn('op:slice','Custom byte range'):'')+addRow();
      return
    }
    if(panel==='source'||panel==='branch'||panel==='replace'){
      const editing=panel==='replace', key=whole[group], kept=direct(key);
      const scope=group==='Decoded'?'Block':group;
      const children=editing?[]:Object.keys(parentOf).filter(g=>parentOf[g]===scope&&!['Decoded','Derived','Raw'].includes(g));
      const hints={Header:'Six stored fields',Transaction:'One per transaction',Input:'One per input',Output:'One per output',Witness:'One per witness item'};
      const available=fields().filter(f=>!owner.has(f.id)&&!f.hidden&&f.id!=='decoded_block'&&
        (editing&&derived(field(replacing))?derived(f)&&groupFor(f)===scope:
         group==='Derived'?derived(f)&&f.group==='Block':!derived(f)&&groupFor(f)===scope));
      let cards='';
      for(const [label,subset] of (group==='Raw'?[...new Set(available.map(f=>f.group))].map(g=>[titles[g],available.filter(f=>f.group===g)]):
          sectionOrder.map(label=>[label,available.filter(f=>fieldSection(f.id)===label)]))){
        if(!subset.length)continue;
        cards+='<section class="al-section">'+(scope==='Block'||group==='Header'?'':'<h3>'+esc(label)+'</h3>')+
          '<div class="al-grid al-shelf al-fields">'+subset.map(fieldTile).join('')+'</div></section>';
      }
      const toolbar=editing?btn('use','Cancel'):group==='Block'?btn('presets','Presets')+btn('fields','Saved fields'):viewInTable(kept);
      controls.innerHTML=header((editing?(derived(field(replacing))?'Change calculation · ':'Change extract · '):panel==='branch'?'Branch from ':'Extract from ')+titles[group],toolbar)+
        (reviewIndex===0&&!editing&&group==='Block'?btn('input:stored_block','All block fields')+btn('input:raw_block','Raw block bytes'):'')+
        (parentOf[group]?btn('up','‹ '+titles[parentOf[group]],'al-back'):'')+
        (group==='Witness script candidate'&&!editing?btn('read','Read structure','primary')+note('Candidate only. Confirming the spend type requires the previous output.'):'')+

        (children.length?'<div class="al-grid al-shelf al-streams">'+children.map(g=>tile('group:'+g,whole[g],titles[g],hints[g]||'Instructions and pushed data',alchemyIcon(g))).join('')+'</div>':'')+
        cards+(editing?'':sourceChoices(field(key))+
          (['Block','Raw','Decoded'].includes(group)?btn('slice','Custom byte range','','title="Choose an offset and length in the block"'):'')+addRow());
      return
    }
    if(panel==='library'||panel==='new'||panel==='reader'||panel==='parser')return;
    const x=info(path);
    const back=btn('continue','Cancel');
    if(panel==='config'){
      if(op==='memory'||op==='edit-memory'){
        const editing=op==='edit-memory',source=editing?path.slice(0,-1):path;
        const fields=recordFields(source),entries=Object.keys(fields).map(k=>[k,friendly(k)]);
        const keys=entries.filter(([k])=>!Object.hasOwn(memoryFields,k));
        const values=entries.filter(([k])=>memoryValue(fields[k]));
        const rule=editing?memoryRule(path.at(-1)):{action:'lookup',keys:[],value:values.find(([k])=>fields[k]!=='text')?.[0]};
        const stores=new Set([...bottles.map(b=>b.path),...tips,path].flatMap(p=>p.filter(step=>step.startsWith('memory ')).map(step=>memoryRule(step).store)));
        controls.innerHTML=header(editing?'Edit memory':'Memory',back)+
          '<div class="al-memory"><label>Memory name<input id="al-memory-store" maxlength="48" autocomplete="off" spellcheck="false" list="al-memory-stores" placeholder="balances" value="'+esc(rule.store)+'"></label>'+
          '<datalist id="al-memory-stores">'+Array.from(stores,k=>'<option value="'+esc(k)+'"></option>').join('')+'</datalist>'+
          select('memory-action','Action',Object.entries(memoryActions),rule.action)+
          select('memory-key','Key field',keys,rule.keys[0])+
          select('memory-value','Value field',values,rule.value)+'</div>'+
          '<details class="al-memory-extra" '+(rule.keys.length>1?'open':'')+'><summary>Combine up to four key fields</summary><div class="al-memory">'+
          [1,2,3].map(i=>select('memory-key-'+i,'Key '+(i+1),[['','None'],...keys],rule.keys[i])).join('')+'</div></details>'+
          '<div class="al-memory">'+select('memory-if','Apply when',[['','Always'],...entries],rule.field)+'<div id="al-memory-test"></div></div>'+
          '<p id="al-memory-map" class="al-note" role="status" aria-live="polite"></p>'+
          note('Each key stores one unsigned whole number. Lookups can use different fields of the same types in the same order. Check Memory found to distinguish a missing key from zero.')+
          note('Extract a field to see the value before or after, whether the key was found, whether the action applied, or its status.')+
          btn('apply-memory',editing?'Update memory':'Connect memory','primary');
        const showAction=()=>{id('memory-value').parentElement.hidden=id('memory-action').value==='lookup'};
        const showCondition=initial=>{
          const key=id('memory-if').value,type=fields[key],literal=initial?rule.literal:'';
          id('memory-test').innerHTML=key?select('memory-compare','Comparison',memoryComparisons(type),initial?rule.comparison:'eq')+
            (type==='bool'?select('memory-literal','Value',[['true','True'],['false','False']],literal):
            '<label>'+(type==='hex'?'Value (hex)':'Value')+'<input id="al-memory-literal" autocomplete="off" value="'+esc(literal)+'"></label>'):'';
        };
        const showMapping=()=>{
          const store=id('memory-store').value.trim(),action=id('memory-action').value,keys=memoryKeys();
          const summary=id('memory-map');
          summary.removeAttribute('data-error');
          summary.textContent='';
          if(!identifier.test(store))return;
          try{
            if(new Set(keys).size!==keys.length)throw Error('Choose distinct key fields.');
            const step=['memory',store,action,keys.join(','),'-'].join(' ');
            const spec=checkMemoryDraft([...source,step],editing).get(store);
            summary.textContent=action==='lookup'?
              memoryMapping({keys,action},spec.writes)||'No write to '+store+' on this bench yet.':
              'Store '+store+' by '+keys.join(' + ')+'.';
          }catch(error){
            summary.dataset.error='true';summary.textContent=error.message;
          }
        };
        id('memory-store').oninput=showMapping;
        for(const k of ['key','key-1','key-2','key-3'])id('memory-'+k).onchange=showMapping;
        id('memory-action').onchange=()=>{showAction();showMapping()};showAction();showMapping();
        id('memory-if').onchange=()=>showCondition(false);showCondition(true);
        return
      }
      if(op==='edit-counter'){
        const [,direction,initial]=words(path.at(-1));
        controls.innerHTML=header('Edit counter',back)+
          '<div class="al-counter">'+select('counter-direction','Count direction',[['up','Up'],['down','Down']],direction)+
          '<label>First number to assign<input id="al-counter-start" type="text" autocomplete="off" spellcheck="false" value="'+esc(initial??'')+'" placeholder="'+counterDefault(direction)+'"></label></div>'+
          note('Leave the number blank to count up from 0 or down from −1. A custom start uses signed 64-bit numbers.')+
          note('Each matching row advances the counter. All branches using this counter update together.')+
          btn('apply-counter','Update counter','primary');
        return
      }
      if(op==='link_claims'||op==='edit-claims'){
        const editing=op==='edit-claims',config=editing?decodeReader(path.at(-1)):protocols.linkConfig;
        const labels={registry_pattern:'Registration pattern',claim_pattern:'Claim pattern',registry_key:'Block height key',item_key:'Transaction index key',media:'Media type',start:'First eligible block'};
        controls.innerHTML=header('Link claims',back)+note('Each registration names a block. A claim must spend the registered parent and name a transaction within that block. The first valid pair wins.')+
          Object.entries(labels).map(([k,label])=>'<label>'+label+'<input id="al-claim-'+k+'" value="'+esc(String(config[k]))+'" spellcheck="false"></label>').join('')+
          note('Use braces around each decimal key in the patterns. Claims are checked against the original bytes.')+
          btn('apply-claims',editing?'Update claims':'Link claims','primary');
        return
      }
      if(op==='number_positions'||op==='edit-positions'){
        const rules=global.GatewayPositionRules,editing=op==='edit-positions';
        const config=editing?rules.decode(words(path.at(-1))[1]):rules.defaults();
        controls.innerHTML=header('Number marked positions',back)+'<div id="al-position-rules" class="al-reader"></div>'+
          '<div class="al-row al-position-actions">'+btn('apply-positions',editing?'Update rules':'Connect','primary')+'</div>';
        rules.render(id('position-rules'),config);
        return
      }
      if(op==='edit-allocation'||op==='allocate'){
        const editing=op==='edit-allocation';
        const step=editing?path.at(-1):'allocate 2,3 '+defaultAllocationOrder;
        const generic=step.startsWith('allocate '),directions=words(orderOf(step));
        const labels=generic?['Take units from','Fill destinations from','Reserve remainder from']:['Take sats from','Fill outputs from','Reserve fees from'];
        const options=[['first','First'],['last','Last']];
        controls.innerHTML=header(generic?'Distribute':'Allocation',back)+
          '<div class="al-allocation">'+
          (generic?'<label>Destination sizes<input id="al-capacities" value="'+esc(words(step)[1])+'" spellcheck="false" autocomplete="off"></label>'+
            note('Enter up to 32 sizes separated by commas. Smaller inputs can leave destinations partly filled or empty.'):'')+
          '<div class="al-order-row"><strong id="al-order-name"></strong>'+(generic?btn('reset-allocation','Use default'):'')+'</div>'+
          directionNames.map((name,i)=>select(name,labels[i],options,directions[i])).join('')+
          note(generic?'Reserve the remainder first. The other units fill each destination in the chosen order.':'Set the fee aside first. The remaining sats fill outputs in the chosen order.')+
          '<div id="al-order-example" aria-live="polite"></div>'+
          (editing?note(step.startsWith('ledger ')||step.startsWith('assign_ranges ')?'Updates all numbered range branches in this recipe.':'Updates all branches below this flask.'):'')+
          btn('apply-allocation',editing?'Update allocation':'Connect','primary')+'</div>';
        showAllocation();return
      }
      if(op==='mark'){
        const editing=markStep(path[1]);
        const [,txid,vout,offset,length,label]=editing?words(path[1]):['mark',firstReward,'0','0','*','blue'];
        const input=(key,title,value,attrs='')=>'<label>'+title+'<input id="al-mark-'+key+'" value="'+esc(value)+'" spellcheck="false" autocomplete="off" '+attrs+'></label>';
        controls.innerHTML=header(editing?'Edit mark':'Mark an output',back)+
          note('Use the transaction that created the output. Output numbers and sat offsets start at zero.')+
          '<div class="al-mark"><label>Funding transaction ID<textarea id="al-mark-txid" rows="3" spellcheck="false" autocomplete="off">'+esc(txid)+'</textarea></label>'+
          '<div class="al-gate">'+input('vout','Output number',vout,'inputmode="numeric"')+input('label','Label',label)+
          input('start','First sat offset',offset,'inputmode="numeric" placeholder="0"')+
          input('length','Length in sats',length==='*'?'':length,'inputmode="numeric" placeholder="Remainder"')+'</div></div>'+
          note('Leave length blank to mark through the end of the output. The range must fit the funded amount.')+
          (editing?note('This edit updates every connected branch of this mark.'):note('The example uses the first output of block 1. Run a test at the funding block to see the mark.'))+
          btn('apply-mark',editing?'Update mark':'Connect','primary')+
          note('Choose Track → Propagate on the mark to follow later spends from Genesis.');
        return
      }
      if(op==='since'){
        const existing=isGate(path.at(-1));
        controls.innerHTML=header(existing?'Edit height range':'Height range',back)+
          heightInputs(path)+note('Both endpoints are included. Leave the first blank for Genesis or the last blank to keep going.')+
          note(existing?'This updates every branch below this flask. Clear both fields to remove the range.':'Only blocks in this range pass to the next step. Earlier steps still run.')+
          btn('since',existing?'Update range':'Connect','primary');
        return
      }
      if(op==='commit'){
        controls.innerHTML=header('Commit results',back)+note('Start at the first winning zero. Include every later block, even when there are no matches.')+
          '<label>Registry hash<input id="al-registry" maxlength="64" spellcheck="false" placeholder="64 hex characters"></label>'+btn('commit','Connect');
        return
      }

      if(['first','unseen','tally'].includes(op)){
        const help={first:'Keep the first record for each distinct key and skip later matches.',
          unseen:'Return true the first time a key appears and false for repeated or missing keys.',
          tally:'Return the count so far for each key, starting at one.'};
        const action={first:'Keep first by ',unseen:'Check by ',tally:'Count by '};
        controls.innerHTML=header(processes[op],back)+note(help[op]+' History begins at the track start.'+(op==='unseen'?'':' Missing keys are skipped.'))+
          '<div class="al-grid">'+Object.keys(recordFields(path)).map(k=>choice(op+':'+k,friendly(k),action[op]+friendly(k))).join('')+'</div>';
        return
      }
      if(op==='field'){
        const source=recordSource(path);
        const label=source.startsWith('parse ')?words(source)[1].toUpperCase():source.startsWith('commit by ')?'Commit results':source.startsWith('ledger ')?ledgers[ledgerMode(path)][0]:operationOf(source)?.title||decodeReader(source).name;
        controls.innerHTML=header('Extract from '+label,back)+'<div class="al-grid">'+Object.entries(recordFields(path)).map(([k,t])=>choice('project:'+k,friendly(k),({text:'Text',hex:'Hex bytes',number:'Number',bool:'True or false',sats:'Satoshis'})[t])).join('')+'</div>'+note('Each match can feed several branches. Select the reader again to extract another field.');
        return
      }
      if(op==='slice'){
        controls.innerHTML=header('Slice bytes',back)+'<div class="al-row"><label>Offset<input id="al-offset" type="number" min="0" max="99999999" value="0" required></label><label>Length<input id="al-length" type="number" min="1" max="99999999" value="1" required></label>'+btn('connect','Connect','primary')+'</div>'+note('The first byte is 0. The selected bytes must fit within each value.');
        return
      }
      if(op==='filter'&&instructionPath(path)){
        controls.innerHTML=header('Filter instructions',back)+'<div class="al-row">'+
          select('condition','Match',[['opcode-eq','Opcode equals'],['opcode-ne','Opcode differs from'],['origin','Transaction type'],['eq','Exact record'],['contains','Record contains']])+
          '<div id="al-predicate"></div>'+btn('connect','Connect','primary')+'</div>'+note('Each match keeps its pushed data and script position.');
        predicate();return
      }
      if(op==='filter'&&x.type==='record'){
        controls.innerHTML=header('Filter records',back)+'<div class="al-row">'+
          select('filter-field','Field',Object.keys(recordFields(path)).map(k=>[k,friendly(k)]))+
          select('condition','Filter by',[])+ '<div id="al-predicate"></div>'+btn('connect','Connect','primary')+'</div>'+
          note('Keep the whole record when this field matches. Missing fields are skipped.')+
          '<div class="al-grid">'+choice('op:first','First occurrence','Keep only the earliest matching record per key across blocks')+'</div>';
        recordPredicate();return
      }
      if(op==='filter'){
        const filters=[['eq','Equals'],...(x.numeric?[['ge','At least'],['le','At most']]:[]),
          ...(['hex','text'].includes(x.type)?[['contains','Contains']]:[]),...(x.level==='block'?[]:[['origin','Transaction type']])];
        const title=path.length===1?'Filter '+fieldLabel(x.first):'Filter values';
        controls.innerHTML=header(title,back)+'<div class="al-row">'+select('condition','Filter by',filters)+
          '<div id="al-predicate"></div>'+btn('connect','Connect','primary')+'</div>';
        predicate();return
      }
      const levels=x.groups.map(k=>[k,names[k]]);
      if(op==='sum')levels.push(...Object.entries(ranges));
      const custom=op==='sum'?'<label id="al-n-wrap" hidden>Blocks<input id="al-n" type="number" min="1" max="2147483647" value="100"></label>':'';
      controls.innerHTML=header(processes[op],btn('calculate','Change calculation')+back)+'<div class="al-row">'+select('level','Group by',levels)+custom+btn('connect','Connect','primary')+'</div>'+
        (op==='sum'?'<p class="al-note" id="al-sum-note"></p>':'');
      if(op==='sum')sumNote();
      return
    }
    if(panel==='bottle'||panel==='save-field'){
      const prev=bottles[picked],suggestion=tipNames.get(JSON.stringify(path))||(path.at(-1).startsWith('instruction ')?words(path.at(-1))[1]:scriptReader(path)?'matches':path.at(-1).startsWith('field ')?words(path.at(-1))[1]:path.length===1?(savedInput(path[0])?field(path[0]).column||field(path[0]).bottle:path[0]):markStep(path.at(-1))?words(path.at(-1))[5]:propagates(path.at(-1))?'propagated':path.at(-1).startsWith('allocate ')?'distribution':positionStep(path.at(-1))?'positions':claimStep(path.at(-1))?'claims':operationOf(path.at(-1))?words(path.at(-1))[1]:rangeOf(path)?'sum_'+interval(collection(path,'')).toLowerCase().replace(/ /g,'_'):words(path.at(-1))[0]+'_'+x.level).replace(/[^a-z0-9_]/g,'_');
      let name=suggestion,k=2;while(bottles.some(b=>b.name===name))name=suggestion+'_'+k++;
      const input='<label>Field name<input id="al-name" maxlength="48" value="'+esc(prev?.name||name)+'"></label>';
      if(panel==='save-field'){
        controls.innerHTML=header('Save as field',back)+note(fieldSummary(path))+'<div class="al-row">'+input+btn('store-field','Save field','primary')+'</div>'+
          note('Reuse this branch from Blocks → Saved fields in this browser. Your current recipe stays unchanged.');
        return
      }
      const position=resultPosition(path,rangeOf(path));
      controls.innerHTML=header(prev?'Collection bottle':'Collect a result',(prev?viewInTable(picked)+btn('remove','Remove bottle'):'')+back)+'<div class="al-row"><canvas class="al-mini" aria-hidden="true" data-kind="out"></canvas>'+input+btn('collect',prev?'Update bottle':'Connect bottle','primary')+btn('store-field','Save as field','','title="Copy this branch to Saved fields in this browser without changing the recipe"')+'</div>'+
        '<div class="al-collect-gate al-position-keys"><strong>Position · '+esc(position.label)+'</strong>'+note(position.keys)+'</div>'+
        '<div class="al-collect-gate"><strong>Height range</strong> · Optional'+heightInputs(path)+
        note('Both endpoints are included. Leave blank for Genesis through the latest block. Only this collection changes.')+'</div>'+
        note(rangeOf(path)?'Save the running sum at each block. '+interval(collection(path,''))+'.':x.numeric?'Keep each result. To combine values first, choose Calculate → Sum.':'Keep each result.');
      return
    }
  }
  function recordPredicate(){
    const type=recordFields(path)[id('filter-field').value];
    const items=[['eq','Equals']];
    if(type==='number'||type==='sats')items.push(['ge','At least'],['le','At most']);
    if(type==='text'||type==='hex')items.push(['contains','Contains']);
    id('condition').innerHTML=opts(items,'eq');predicate();
  }
  function predicate(){
    if(id('condition').value.startsWith('opcode-')||opcodePath(path)&&id('condition').value!=='origin'){
      id('predicate').innerHTML='<label>Opcode<input id="al-value" list="al-opcodes" placeholder="OP_CHECKSIG" spellcheck="false" autocomplete="off" aria-describedby="al-opcode-help"></label>'+opcodeList+'<small id="al-opcode-help" role="status"></small>';
      explainOpcode(id('value'));return
    }
    const type=id('filter-field')?recordFields(path)[id('filter-field').value]:info(path).type;
    if(type==='bool'&&id('condition').value!=='origin'){
      id('predicate').innerHTML='<label>Value<select id="al-value"><option>true</option><option>false</option></select></label>';return
    }
    const caption=({sats:'Amount (sats)',btc:'Amount (BTC)',hex:'Value (hex)'})[type]||'Value';
    id('predicate').innerHTML=id('condition').value==='origin'?'<label>Type<select id="al-value"><option value="normal">Non-coinbase</option><option value="coinbase">Coinbase</option></select></label>':'<label>'+caption+'<input id="al-value" maxlength="128"></label>';
  }
  function sumNote(){
    const level=id('level').value;
    id('n-wrap').hidden=level!=='every';
    const detail={difficulty:'Resets every 2,016 blocks.',halving:'Resets every 210,000 blocks.',every:'Intervals start at multiples of N from block 0.',running:'Carries forward from the track start.'}[level];
    id('sum-note').textContent=detail?'Updates every block from the track start. '+detail:'One sum per '+names[level].toLowerCase()+'.';
  }
  function syncDrawer(){
    if(!drawerOpen||view!=='preview')workspace.classList.remove('al-revealing');
    id('drawer').hidden=!drawerOpen;
    q('.al-scene').inert=drawerOpen;review.inert=busy||drawerOpen;
    action('preview').disabled=!result;
    for(const v of ['code','preview']){
      action(v).setAttribute('aria-pressed',drawerOpen&&view===v);
      action(v).setAttribute('aria-expanded',drawerOpen&&view===v);
    }
  }
  // Keep the original field text intact. Render a small window at a time,
  // including when a raw or decoded block spans several megabytes.
  const chunkSize=4096;
  function showChunk(i,page){
    const value=result?.rows?.[i]?.value,host=id('chunk-'+i);
    if(typeof value!=='string'||!host)return;
    const pages=Math.ceil(value.length/chunkSize);
    page=Math.max(0,Math.min(page,pages-1));
    host.dataset.page=String(page);
    host.querySelector('pre').textContent=value.slice(page*chunkSize,(page+1)*chunkSize);
    host.querySelector('pre').scrollTop=0;
    host.querySelector('small').textContent=(page+1)+' / '+pages;
    action('chunk-prev:'+i).disabled=!page;
    action('chunk-next:'+i).disabled=page+1===pages;
  }
  // Text edits remain separate from the live graph until the visual parser
  // and the worker's read-only planner agree that this is an Alchemy recipe.
  function textEditor(host){
    const recipe=current();
    host.innerHTML='<div class="al-text-panel">'+
      '<label for="al-recipe-text">Edit or paste a recipe. Apply changes the bench without saving or running it.</label>'+
      '<textarea id="al-recipe-text" aria-label="Recipe text" aria-describedby="al-text-error" spellcheck="false" autocapitalize="off" autocomplete="off" autocorrect="off" placeholder="blocks&#10;ingredient value_sats&#10;sum by tx&#10;collect totals"></textarea>'+
      '<div id="al-text-error" role="alert" hidden></div>'+
      '<div class="al-text-actions">'+btn('copy','Copy recipe')+btn('revert-text','Revert')+btn('apply-text','Apply to bench','primary')+'</div>'+
      (recipe?btn('compare-text','Show current bench recipe','al-text-compare','aria-expanded="false" aria-controls="al-text-base"'):'')+
      '<pre id="al-text-base" hidden></pre></div>';
    host.querySelector('pre').textContent=recipe;
    id('recipe-text').value=textDraft?.text??recipe;
    actions();
  }
  function updateTextDraft(box,recipe){
    const text=box.value;
    textDraft=text===recipe?null:{text,base:textDraft?.base??recipe};
    box.removeAttribute('aria-invalid');id('text-error').hidden=true;
    message();actions();
  }
  async function applyText(){
    if(!textDraft)return;
    const draft=textDraft,box=id('recipe-text'),error=id('text-error');
    const lines=draft.text.split(/\r?\n/).map(l=>l.trim().replace(/\s+/g,' ')).filter(Boolean);
    try{
      if(draft.text.length>16384||lines.length>64)throw Error('Use up to 64 instructions and 16,384 characters.');
      if(lines[0]!=='blocks')throw Error('Start the recipe with blocks on its own line.');
      const text=lines.join('\n');
      const names=new Set();
      for(const [i,line] of lines.entries()){
        const [op,arg,...rest]=words(line);
        const fail=reason=>{throw Error('Line '+(i+1)+': '+reason)};
        if(op==='ingredient'&&(!arg||rest.length||(!field(arg)&&!arg.startsWith('saved_'))))fail('Choose a known Bitcoin field or saved vial.');
        if(op==='branch'&&(!names.has(arg)||rest.length))fail('Branch from an earlier collection.');
        if(op==='collect'){
          if(!arg||!identifier.test(arg)||names.has(arg)||names.size>=16)fail('Use up to 16 unique lowercase collection names.');
          if(rest.length&&!/^(running|every [1-9]\d*)$/.test(rest.join(' ')))fail('Expected running or every followed by a block count.');
          names.add(arg);
        }
        if(!['blocks','state','source','ingredient','branch','collect'].includes(op)&&!Object.hasOwn(processes,op))fail('Unknown recipe operation.');
      }
      if(!names.size||!lines.at(-1).startsWith('collect '))throw Error('End the recipe with collect and a name.');
      if(validateText)await validateText(text);
      const recipe=parse(text);
      for(const b of recipe.bottles){
        const value=info(b.path);
        if(!value.type)throw Error('Unknown field in '+b.name+'.');
        if(value.type==='record')recordFields(b.path);
      }
      const canonical=compile(recipe.bottles,recipe.origin);
      if(validateText&&canonical!==text)await validateText(canonical);
      if(textDraft!==draft||!box.isConnected)return;
      if((draft.base!==current()||paused.size||unfinishedPaths().length||pending.size)&&
        !global.confirm('Replace the current bench, including temporary or paused branches, with this text?'))return;
      reset(saved,recipe);
      message('Applied to the bench. Save when ready.');
      action('code').focus({preventScroll:true});
    }catch(e){
      error.hidden=false;error.textContent=e.message||'Check the recipe text.';
      box.setAttribute('aria-invalid','true');box.focus({preventScroll:true});
      const index=Number(/line (\d+)/i.exec(error.textContent)?.[1])-1;
      const row=[...draft.text.matchAll(/^.*\S.*$/gm)][index];
      if(row)box.setSelectionRange(row.index,row.index+row[0].length);
    }
  }
  function results(){
    const host=q('.al-result'),summary=q('.al-summary');
    if(view==='preview'&&!result)drawerOpen=false;
    syncDrawer();
    if(view==='code'){textEditor(host);return}
    if(!result){
      summary.textContent='';host.replaceChildren();return
    }
    const {rows=[],count=rows.length,offset=0,page_size=25}=result;
    summary.textContent=lastTest+' · '+(count?(offset+1)+'–'+(offset+rows.length)+' of '+count.toLocaleString('en-US'):'No matching rows');
    const cols=Object.keys(rows[0]||{}).filter(k=>rows.some(r=>r[k]!=null));
    const preferred=['bottle','height','tx_index','input_index','output_index','item_index','token_index','value'];
    const keys=[...preferred.filter(k=>cols.includes(k)),...cols.filter(k=>!preferred.includes(k))];
    const labels={tx_index:'Tx',output_index:'Output',input_index:'Input',item_index:'Item',token_index:'Instruction',txid:'Transaction ID',block_hash:'Block hash',from_height:'From'};
    const numericOps=new Set(bottles.filter(b=>!b.suffix&&opcodePath(b.path)).map(b=>b.name));
    const collections=new Map((global.GatewayCollections?.describe({recipe:current()})||[]).map(c=>[c.id,c.label]));
    const cell=(x,k,i)=>{
      if(k==='bottle')return esc(collections.get(x)||x);
      if(k==='value'&&Number.isInteger(x)&&(numericOps.has(rows[i].bottle)||!bottles.length&&opcodePath(path)))
        return '<strong>'+esc(scriptOps.name(x))+'</strong> · '+x+' · 0x'+x.toString(16).padStart(2,'0')+'<br><small>'+esc(scriptOps.describe(x))+'</small>';
      if(k==='value'&&typeof x==='string'&&x.length>100){
        const count=x.length.toLocaleString('en-US');
        return '<details class="al-long" id="al-chunk-'+i+'"><summary>'+esc(x.slice(0,62))+'… · '+count+' characters</summary>'+
          '<pre></pre><div class="al-row">'+btn('chunk-prev:'+i,'Previous part')+'<small></small>'+btn('chunk-next:'+i,'Next part')+btn('copy-value:'+i,'Copy whole value')+'</div></details>';
      }
      return x==null?'—':typeof x==='number'?x.toLocaleString('en-US'):esc(x)
    };
    host.replaceChildren();
    if(rows.length){
      const values=doc.createElement('div');values.className='al-values';host.append(values);
      let body,opened=false;
      const structured=global.GatewayBottleTable;
      rows.forEach((r,i)=>{
        const record=structured?.read(r.value);
        if(record){
          body=null;
          const section=doc.createElement('section');section.className='al-record-result';
          const meta=doc.createElement('div');meta.className='al-record-meta';
          const name=doc.createElement('strong');name.textContent=collections.get(r.bottle)||r.bottle;meta.append(name);
          for(const key of keys){
            if(key==='value'||key==='bottle'||r[key]==null)continue;
            const title=labels[key]||key[0].toUpperCase()+key.slice(1);
            const hash=key==='block_hash'||key==='txid';
            const node=doc.createElement(hash?'details':'span');
            if(hash){
              const summary=doc.createElement('summary');summary.textContent=title;
              const code=doc.createElement('code');code.textContent=r[key];node.append(summary,code);
            }else node.textContent=title+' '+r[key];
            meta.append(node);
          }
          section.append(meta);values.append(section);
          structured.mount(section,record,r.bottle,{open:!opened});opened=true;
          return
        }
        if(!body){
          const table=doc.createElement('table'),head=table.createTHead().insertRow();
          for(const key of keys){
            const th=doc.createElement('th');th.textContent=labels[key]||key[0].toUpperCase()+key.slice(1);head.append(th);
          }
          body=table.createTBody();values.append(table);
        }
        const line=body.insertRow();
        for(const key of keys)line.insertCell().innerHTML=cell(r[key],key,i);
      });
    }
    if(count>page_size)host.insertAdjacentHTML('beforeend','<div class="al-row">'+btn('previous','Previous','',offset?'':'disabled')+btn('next','Next','',offset+rows.length<count?'':'disabled')+'</div>');
    host.querySelectorAll('.al-long').forEach(el=>showChunk(Number(el.id.split('-').at(-1)),0));
  }
  function render(){
    chooser();controls.scrollTop=0;graph();
    for(const [key,source] of paused)if(![...tips,...bottles.map(visualPath)].some(p=>dependsOn(p,source)))paused.delete(key);
    actions();results();refreshReview();
  }
  function reset(entry=null,applied=null,entries=null){
    const recipe=applied||(entry?parse(entry.recipe):{bottles:[],origin:0});
    producer=null;
    readInputKind(recipe.bottles.find(b=>savedInput(b.path[0]))?.path[0],entries);
    textDraft=null;
    zoomModes.clear();closeReview();paused.clear();unpackAt='';lastLid=false;focusGlass='';
    preferredVial='';
    stage.classList.remove('al-pan-room');
    viewport.scrollTo(0,0);
    pending.clear();
    tips=[];tipNames.clear();bottles=recipe.bottles;path=bottles.length?visualPath(bottles.at(-1)):[];clearTest();
    if(!applied)id('title').value=entry?.title||'';
    const stateful=bottles.some(needsState);
    id('origin').value=stateful?recipe.origin:0;
    const floor=Math.min(...bottles.map(b=>gateStart(b.path)));
    const height=Number(getHeight?.())||0;
    const included=bottles.some(b=>height>=gateStart(b.path)&&height<=gateEnd(b.path));
    if(!applied)id('from').value=id('to').value=stateful?recipe.origin:included||!bottles.length?height:floor;
    group='Block';arrival='';drawerOpen=false;dirty=!!applied;saved=entry;panel='continue';picked=-1;view='preview';q('.al-live').hidden=true;track=null;lastActivity='';render()
  }
  function parseHeight(v){
    return /^\d+$/.test(v)&&Number(v)<=2147483647?Number(v):NaN;
  }
  function reviewRange(){
    const from=parseHeight(id('from').value),to=parseHeight(id('to').value);
    return {from,to,valid:from<=to};
  }
  function validateHeight(v){
    const n=parseHeight(v);
    if(!Number.isFinite(n))throw new Error('Enter a whole block height.');
    return n;
  }
  async function test(single,sample=path,source=null){
    if(textDraft)throw Error('Apply or revert your recipe text before testing.');
    if(paused.size)throw Error('Restore paused inputs in Extract before testing.');
    const from=validateHeight(id('from').value),to=validateHeight(id('to').value);
    const only=single||!bottles.length;
    const temporary=only?(sample.length?[sample]:unfinishedPaths()).map((p,i)=>collection(p,i?'sample_'+(i+1):'sample')):[];
    if(only&&(!temporary.length||temporary.length>16))throw Error('Choose a single flask or up to 16 temporary branches to test.');
    if(only?temporary.some(needsState):bottles.some(needsState)){
      const origin=validateHeight(id('origin').value);
      if(origin!==from){
        message('This recipe needs consecutive blocks from the track start. ',true);
        alert.insertAdjacentHTML('beforeend',btn('align','Set From to '+origin)+(origin?' '+btn('origin-zero','Start draft at block 0'):''));
        return
      }
    }
    if(to<from||to-from>31)throw new Error('Choose between 1 and 32 consecutive blocks.');
    const recipe=only?compile(temporary,from):current();
    const pinned=only?temporary[0]?.path[0]:bottles[0]?.path[0];
    clearTest();view='preview';results();message((source||savedInput(pinned)?'Reading saved values for ':'Reading ')+(from===to?'block '+from:'blocks '+from+'–'+to)+'…');
    pulse();startFizz();
    let progress=0;
    function onProgress({completed,total}){
      if(!(total>0&&completed>0&&completed<=total&&completed/total>progress))return;
      progress=completed/total;
      front.style.setProperty('--al-surface-y',((1-progress)*100)+'%');
      message((progress===1?'Preparing results':progress<=.5?'Reading blocks':'Processing blocks')+' · '+Math.floor(progress*100)+'%');
    }
    try{
      if(source||savedInput(pinned)){
        const vial=savedInput(pinned)?field(pinned):null;
        const savedResult=await previewSaved({id:vial?.track??source.id,revision:vial?.revision??source.revision,ingredient:vial?.key??sample[0],recipe,from,to});
        result={...savedResult,localRows:savedResult.rows,rows:savedResult.rows.slice(0,savedResult.page_size)};
      }else result=await preview({recipe,from,to,fetchMissing:!savedInput(pinned),onProgress});
      // Let the last measured step reach the rim before the separate drawer sweep.
      if(progress&&visible&&workspace.classList.contains('al-testing')){
        onProgress({completed:1,total:1});
        const rise=front.getAnimations().find(a=>a.transitionProperty==='transform');
        if(rise)await Promise.race([rise.finished.catch(()=>{}),new Promise(done=>setTimeout(done,200))]);
      }
    }
    finally{stopLiquid();workspace.classList.remove('al-testing')}
    lastTest=(source?'Saved · '+source.title:savedInput(pinned)?'Saved · '+field(pinned).label:only?temporary.length>1?'Temporary branches':'Selected step':'Recipe test')+' · '+(from===to?'Block '+from:'Blocks '+from+'–'+to);
    message();drawerOpen=true;
    // Start the drawer and its foam edge together, before measuring the table.
    if(visible&&front.childElementCount)workspace.classList.add('al-revealing');
    results();q('.al-result').scrollTop=0;
  }
  function connect(step){
    arrival=step;path=[...path,step];keepTip(path);panel='continue';picked=-1;view='preview';clearTest();render()
  }
  function activity(event){
    if(!saved||event.id!==saved.id||(event.revision&&event.revision!==saved.revision)||!exact())return;
    const signature=[event.runId,event.height,event.state,event.runState,event.addedBlocks,event.reusedBlocks].join('/');
    if(signature===lastActivity&&!q('.al-live').hidden)return;
    const before=track;track=event;lastActivity=signature;
    const live=q('.al-live');
    live.hidden=false;
    live.textContent='Timeline · '+saved.title+' · '+(event.state||event.runState||'Ready')+(Number.isInteger(event.height)?' · Block '+event.height:'');
    const progressed=before?.runId===event.runId ? before.height!==event.height||before.addedBlocks!==event.addedBlocks||before.reusedBlocks!==event.reusedBlocks : event.block_hash||event.addedBlocks>0||event.reusedBlocks>0;
    if(progressed)pulse()
  }
  async function handle(a){
    if(busy)return;
    message();
    const [cmd,arg]=a.split(':');
    if(paused.size&&['save','add'].includes(cmd))throw Error('Restore paused inputs in Extract before running or saving.');
    if(cmd==='producer'){
      workspace.classList.remove('al-wide-bench');
      chooseStage(1);
      const details=review.querySelector('.al-source-details');
      if(details){details.open=true;details.querySelector('summary').focus()}
      return;
    }
    if(cmd==='station'){
      const destination=Number(arg),source=path.slice();
      chooseStage(destination);
      if(destination===0){
        group=source.length?groupFor(field(source[0])):'Block';
        path=source;panel='continue';
        if(!source.length||source.length===1&&owner.has(source[0])){path=[];panel='source'}
        workspace.classList.add('al-editing');render();return
      }
      if(source.length&&!blocked(source)&&destination>0){
        const candidates=stageModel();
        if([...candidates.sources,...candidates.steps].some(p=>equal(p,source))){
          workspace.classList.add('al-editing');
          path=source;group=groupFor(field(path[0]));panel='continue';
          if(destination===2){picked=bottles.findIndex(b=>equal(visualPath(b),source));panel='bottle'}
          render();
        }
      }
      return
    }
    if(cmd==='library'||cmd==='presets'){closeReview();updateStages()}
    if(cmd==='back-opcodes'&&scriptPopup()){
      panel='continue';render();action('filter')?.focus({preventScroll:true});return
    }
    if(cmd==='instruction-fields'&&reviewIndex===1&&instructionPath(path)){openParts(path);return}
    if(cmd==='part'&&panel==='script-parts'){
      if(!instructionField(path[0],arg)||['is_push','token_error'].includes(arg))return;
      connect('instruction '+arg);return
    }
    if(cmd==='flow'){
      const selected=flowPaths[Number(arg)];
      if(!selected)return;
      if(blocked(selected)){chooseStage(0);return}
      chooseStage(1);
      path=selected.slice();group=groupFor(field(path[0]));panel='continue';
      render();return
    }
    if(cmd==='drop-source'){
      const input=flowPaths[Number(arg)];
      if(input)removeSource(input,pauseLabel(input));
      return
    }
    if(cmd==='browse'||cmd==='fold'){
      fieldSearch='';pending.clear();picked=-1;panel='rest';path=[];
      unpackAt=cmd==='fold'?'':arg;group=unpackAt||'Block';
      if(unpackAt&&scriptGroup(group)&&stageModel().sources.some(p=>within(group,p))){
        unpackAt='';render();action('browse:'+group)?.closest('.ab-item')?.querySelector('.ab-proceed')?.focus({preventScroll:true});return
      }
      if(unpackAt&&whole[group]&&!['Raw','Decoded','Derived'].includes(group)){
        // Selecting a record gives a temporary input. Drilling through it
        // replaces it with the selected children.
        if(!stageModel().sources.some(p=>within(group,p))){
          if(!canNarrow([whole[group]])){unpackAt='';render();return}
          path=[whole[group]];keepTip(path);clearTest();
          unpackAt=''; // A new vessel stays sealed until the next click.
        }
      }
      focusGlass='browse:'+group;render();action(focusGlass||a)?.focus({preventScroll:true});return
    }
    if(cmd==='take'||cmd==='inspect'){
      const f=field(arg);if(!f)return;
      const oldScroll=viewport.scrollTop;
      if(fieldSearch){fieldSearch='';unpackAt=owner.get(f.id)||groupFor(f)}
      if(cmd==='take'&&!/^(input|output|witness)_opcode$/.test(arg))focusGlass=owner.has(arg)?'browse:'+owner.get(arg):a;
      group=groupFor(f);
      picked=-1;pending.clear();
      if(cmd==='inspect'){path=[arg];panel='origin';render();return}
      if(/^(input|output|witness)_opcode$/.test(arg)){
        if(reviewIndex<=0&&global.GatewayAlchemyUnpack){return handle('browse:'+group)}
        path=[];panel='source';openOpcodes(arg);return
      }
      const p=[arg],key=JSON.stringify(p);
      if(stageModel().sources.some(t=>equal(t,p))&&!blocked(p)){
        if(bottles.some(b=>dependsOn(visualPath(b),p))||tips.some(t=>!equal(t,p)&&dependsOn(t,p)))paused.set(key,p);
        else{tips=tips.filter(t=>!equal(t,p));restoreParent(p)}
        path=[];
      }else{
        if(owner.has(arg)&&stageModel().sources.some(t=>!equal(t,p)&&leadsTo(p,t))){
          message('Remove the selected fields inside this record to use it whole.');return
        }
        if(!canNarrow(p))return;
        paused.delete(key);keepTip(p);path=p
      }
      clearTest();panel='rest';render();if(!stage.classList.contains('ab-bench'))viewport.scrollTop=oldScroll;action(a)?.focus({preventScroll:true});return
    }
    if(cmd==='rack'){
      const p=shelfPaths[Number(arg)];if(!p||blocked(p))return;
      path=p.slice();group=groupFor(field(path[0]));panel='bottle';picked=-1;
      workspace.classList.add('al-editing');render();id('name')?.select();return;
    }
    if(cmd==='rail'){
      const narrow=workspace.classList.toggle('al-wide-bench');
      action('rail').textContent=narrow?'Show inputs':'Hide inputs';
      action('rail').setAttribute('aria-expanded',String(!narrow));return
    }
    function addFields(keys,collect){
      const sources=keys.map(key=>{
        if(!field(key))throw new Error('That ingredient is unavailable.');
        return panel==='opcodes'&&key===opcodeDraft.key?[whole[group],opcodeStep()]:[key];
      });
      if(!collect&&sources.length===1&&!canNarrow(sources[0]))return;
      for(const source of sources)paused.delete(JSON.stringify(source));
      if(collect){
        const next=bottles.slice();
        for(const [index,source] of sources.entries()){
          if(next.some(b=>equal(visualPath(b),source)))continue;
          let name=keys[index],n=2;
          while(next.some(b=>b.name===name))name=keys[index]+'_'+n++;
          next.push(collection(source,name));
        }
        if(next.length>16)throw new Error('Choose up to 16 collection bottles per recipe.');
        bottles=next;change();
      }else{
        sources.forEach(keepTip);
        clearTest();
      }
      pending.clear();picked=-1;view='preview';
      if(sources.length===1){
        path=sources[0].slice();group=groupFor(field(path[0]));panel='continue';
      }else{path=[];panel='rest'}
      render();
      const added=new Set(keys);
      for(const v of stage.querySelectorAll('.al-level,[data-field]')){
        const k=v.dataset.field||whole[v.dataset.alAction.slice(6)];
        if(added.has(k)){v.classList.add('al-arriving');v.closest('.al-branch')?.classList.add('al-pouring')}
      }
      pipework();
    }
    if(cmd==='input'){addFields([arg],false);return}
    if(cmd==='save-field'){
      picked=bottles.findIndex(b=>equal(visualPath(b),path));panel='save-field';render();id('name').select();return
    }
    if(cmd==='store-field'){storeField();return}
    if(cmd==='fields'&&stageModel().sources.some(p=>savedInput(p[0])))throw Error('Start a new recipe to use Bitcoin fields.');
    if(cmd==='fields'){savedFields();panel='fields';render();return}
    if(cmd==='forget-field'){
      if(!global.confirm('Delete '+arg+' from Saved fields? Existing recipes keep their own copies.'))return;
      global.localStorage.setItem(fieldsKey,JSON.stringify(savedFields().filter(f=>f.name!==arg)));
      render();return
    }
    if(cmd==='reuse-field'){reuseField(arg);return}
    function opcodeStep(){
      const codes=[...opcodeDraft.selected].sort((a,b)=>a-b);
      return 'opcodes '+(codes.length&&codes.length<256?codes.join(','):'all');
    }
    if(cmd==='edit-opcodes'){openOpcodes(null,true);return}
    if(panel==='opcodes'){
      if(cmd==='back-opcodes'){
        panel=opcodeDraft.back;render();
        if(pending.size){
          action('add-picks').disabled=action('add-and-collect').disabled=false;
          q('.al-add-row span').textContent=pending.size+' selected';
        }
        return
      }
      if(cmd==='all-opcodes'||cmd==='pick-opcode'||cmd==='drop-opcode'){
        const set=opcodeDraft.selected,n=Number(arg);
        if(cmd==='all-opcodes'){set.clear();id('op-search').value=''}
        else if(set.has(n))set.delete(n);else if(cmd==='pick-opcode')set.add(n);
        updateOpcodeList(cmd==='all-opcodes');return
      }
      if(cmd==='add-picks'&&opcodeDraft.bench){
        const chosen=[...opcodeDraft.selected].map(n=>[...path,'opcodes '+n]);
        if(!chosen.length)return;
        chosen.forEach(keepTip);clearTest();
        path=chosen.length===1?chosen[0]:[];panel=path.length?'continue':'rest';render();return
      }
      if(cmd==='add-picks'||cmd==='add-and-collect'){
        if(!opcodeDraft.editing){
          addFields([...pending,opcodeDraft.key],cmd==='add-and-collect');return
        }
        const step=opcodeStep(),updated=[...path.slice(0,-1),step];
        if(step!==path.at(-1)){
          if(step!=='opcodes all'&&[...bottles.map(b=>b.path),...tips].some(p=>prefix(path,p)&&p.some(s=>s.startsWith('structure '))))
            throw Error('Read structure needs the complete script. Branch from the script to select individual opcodes.');
          if(bottles.some(b=>prefix(updated,b.path)))throw Error('Those opcodes already have a branch on this script.');
          for(const p of [...bottles.map(b=>b.path),...tips])if(prefix(path,p))p[path.length-1]=step;
          path=updated;change();
        }
        panel='continue';render();return
      }
    }
    if((panel==='source'||panel==='branch')&&cmd==='field'&&/^(input|output|witness)_opcode$/.test(arg)){
      openOpcodes(arg);return
    }
    if((cmd==='add-picks'||cmd==='add-and-collect')&&pending.size){
      addFields([...pending],cmd==='add-and-collect');return
    }
    if(cmd==='slice'){
      group='Raw';path=['raw_block'];panel='config';op='slice';picked=-1;pending.clear();render();return
    }
    if(cmd==='unkeep'||cmd==='remove'||cmd==='discard-output'){
      const index=cmd==='unkeep'?direct(path[0]):cmd==='remove'?picked:Number(arg);
      const output=bottles[index];
      if(!output)return;
      if(blockRecord(visualPath(output)))blockParts.forEach(key=>keepTip([key]));
      else keepTip(visualPath(output));
      bottles.splice(index,1);
      pending.clear();picked=-1;
      if(cmd==='discard-output'){if(!blockRecord(path))keepTip(path);path=[];group='Block';panel='rest'}
      else panel='continue';
      change();render();
      message('Removed '+output.name+' from the draft. Its source and other branches remain.');return
    }
    if(cmd==='discard'||cmd==='discard-group'){
      const isGroup=cmd==='discard-group',target=isGroup?null:nodes[Number(arg)];
      if(isGroup ? !Object.hasOwn(whole,arg) : !target)return;
      const matches=p=>isGroup?within(arg,p):prefix(target,p);
      const affected=bottles.filter(b=>matches(visualPath(b)));
      const label=isGroup?titles[arg]:target.length===1?field(target[0]).label:describe(target.at(-1));
      if(affected.length&&!global.confirm('Remove '+label+' from this draft? This also removes '+affected.length+
        (affected.length===1?' collection':' collections')+' — '+affected.map(b=>b.name).join(', ')+'.'))return;
      const parent=isGroup?parentOf[arg]:groupFor(field(target[0]));
      const upstream=!isGroup&&target.length>1?target.slice(0,-1):whole[parent]?[whole[parent]]:[];
      tips=tips.filter(p=>!matches(p));
      keepTip(upstream);
      if(path.length&&!matches(path))keepTip(path);
      bottles=bottles.filter(b=>!matches(visualPath(b)));
      pending.clear();picked=-1;path=[];group=parent;panel='rest';
      if(affected.length)change();
      render();return
    }
    if(['source','branch','origin','category'].includes(panel)&&(cmd==='field'||cmd==='group')){
      const key=cmd==='group'?whole[arg]:arg;
      if(direct(key)>=0||action(a).classList.contains('al-added')){
        pending.clear();
        if(cmd==='group')group=arg;
        path=[key];panel='continue';picked=-1;
        render();return
      }
      if(pending.has(key))pending.delete(key);else pending.add(key);
      const button=action(a);
      button.setAttribute('aria-pressed',String(pending.has(key)));
      action('add-picks').disabled=action('add-and-collect').disabled=!pending.size;
      q('.al-add-row span').textContent=pending.size?pending.size+' selected':'Choose fields';
      return
    }
    if(['level','up','group','source','replace','node','library','continue'].includes(cmd))pending.clear();

    if(cmd==='collapse'||(drawerOpen&&cmd===view)){
      drawerOpen=false;syncDrawer();action(view).focus({preventScroll:true});return
    }
    if(cmd==='code'||cmd==='preview'){
      drawerOpen=true;
      if(view===cmd)syncDrawer();
      else{view=cmd;results();q('.al-result').scrollTop=0}
      return
    }
    if(cmd==='chunk-next'||cmd==='chunk-prev'){
      const i=Number(arg);showChunk(i,Number(id('chunk-'+i).dataset.page)+(cmd==='chunk-next'?1:-1));return
    }
    if(cmd==='compare-text'){
      const base=id('text-base'),toggle=action('compare-text');
      base.hidden=!base.hidden;toggle.setAttribute('aria-expanded',String(!base.hidden));
      toggle.textContent=(base.hidden?'Show':'Hide')+' current bench recipe';return
    }
    if(cmd==='revert-text'){
      const box=id('recipe-text'),recipe=current();
      box.value=recipe;updateTextDraft(box,recipe);
      box.focus();return
    }
    if(cmd==='apply-text'){await applyText();return}
    if(['new','load','preset'].includes(cmd)&&hasDraft()&&!global.confirm('Discard the unsaved recipe draft and temporary flasks?'))return;
    if(cmd==='new'){reset();root.scrollTop=0;return}
    if(cmd==='library'||cmd==='presets'){
      drawerOpen=false;results();
      const entries=(await list()).filter(e=>/^\s*ingredient\s/m.test(e.recipe||''));
      library=entries;panel='library';controls.hidden=false;
      showLibrary(entries.length&&cmd!=='presets'?'Saved':'Presets');graph();return
    }
    if(cmd==='shelf'){showLibrary(arg);return}
    if(cmd==='preset'){
      const template=templates[Number(arg)];
      if(!template)throw Error('Reopen the recipe library to choose a template.');
      reset(template);saved=null;dirty=true;root.scrollTop=0;
      if(template.title==='Distribute a count')id('from').value=id('to').value=6;
      else if(bottles.some(b=>fromGenesis(b.path)))id('to').value=1;
      else if(bottles.some(b=>b.path[1]?.startsWith('mark '+firstReward+' ')))id('from').value=id('to').value=1;
      render();showSaved();
      message(template.title+' · Editable draft. '+template.description);
      return
    }
    if(cmd==='load'){const entry=await load(library[Number(arg)].id);reset(entry,null,library);root.scrollTop=0;message('Loaded '+entry.title+'. Saving updates this recipe.');return}
    if(cmd==='align'||cmd==='origin-zero'){
      const origin=cmd==='origin-zero'?0:validateHeight(id('origin').value);
      if(cmd==='origin-zero'){id('origin').value=0;dirty=true}
      id('from').value=origin;
      const end=Number(id('to').value);
      if(!id('to').value||!Number.isInteger(end)||end<origin||end-origin>31)id('to').value=origin;
      clearTest();results();message(cmd==='origin-zero'?'Draft starts at block 0. Saved recipes are unchanged.':'Test range aligned to the track start.');return
    }
    if(cmd==='edit-parser'){openParser(words(path.at(-1))[1],true);return}
    if(!path.length&&cmd==='op'){
      if(arg==='since'){panel='block-range';group='Block';render();return}
      group=['mark','number_positions'].includes(arg)?'Transaction':'Raw';path=[whole[group]];
    }
    if(cmd==='op'&&Object.hasOwn(parserLabels,arg)){openParser(arg,false);return}
    if(cmd==='add-parse'){
      const host=id('parse-rows');
      if(host.children.length>=32)throw Error('Choose up to 32 fields.');
      host.insertAdjacentHTML('beforeend',parserRow());host.lastElementChild.querySelector('input').focus();return
    }
    if(cmd==='connect-parser'){connectParser();return}
    if(cmd==='test-parser'||cmd==='test'&&panel==='parser'){await test(true,parserPath());return}
    if(cmd==='read'||cmd==='edit-reader'||(cmd==='op'&&arg==='structure')){
      if(cmd==='read'){if(!completeWitness(path))path=['decoded_witness_script'];picked=-1;pending.clear()}
      await openReader(cmd==='edit-reader');return
    }
    if(cmd==='reader-cancel'){
      panel='continue';
      render();return
    }
    if(cmd==='add-token'||cmd==='add-tag'){
      const token=cmd==='add-token',host=id(token?'start':'tags');
      if(host.childElementCount>=16)throw Error('Up to 16 entries in this section.');
      host.insertAdjacentHTML('beforeend',token?tokenRow({push:''}):tagRow({tag:'',name:'',type:'hex'}));
      host.lastElementChild.querySelector('input').focus();id('reader-preset').value='';return
    }
    if(cmd==='save-reader'){
      const s=readRules(),all=localReaders(),found=all.findIndex(x=>x.name===s.name);
      encodeReader(s);
      if(found>=0&&!global.confirm('Replace this local preset? Saved recipes keep their own rules.'))return;
      if(found<0)all.push(s);else all[found]=s;
      try{global.localStorage.setItem(presetsKey,JSON.stringify(all))}catch{throw Error('Local presets are unavailable. Saving your recipe still preserves its rules.')}
      const label=s.name+' · local',i=readerOptions.findIndex(o=>o.label===label);
      if(i<0){readerOptions.push({s,label});id('reader-preset').insertAdjacentHTML('beforeend',opts([[String(readerOptions.length-1),label]],''))}
      else readerOptions[i]={s,label};
      id('reader-preset').value=String(i<0?readerOptions.length-1:i);
      message('Saved '+s.name+' for reuse in this browser.');return
    }
    if(cmd==='connect-reader'){applyReader();return}
    if(cmd==='test-reader'||cmd==='test'&&panel==='reader'){await test(true,readerPath());return}
    if(cmd==='since'){
      const next=gatedPath();
      if(isGate(path.at(-1))&&!equal(path,next)){
        const affected=[...bottles.map(b=>b.path),...tips].filter(p=>prefix(path,p));
        for(const p of affected){
          const candidate=[...next,...p.slice(path.length)];
          if(gateStart(candidate)>gateEnd(candidate))throw Error('This range would exclude a connected branch. Change its range first.');
        }
        for(const p of affected)p.splice(0,path.length,...next);
        if(affected.length)change();
      }
      keepTip(next);alignRange(next);path=next;arrival=next.at(-1);panel='continue';picked=-1;view='preview';clearTest();render();return
    }
    if(cmd==='commit'){
      const hash=id('registry').value.trim().toLowerCase();
      if(!/^[0-9a-f]{64}$/.test(hash))throw Error('Enter a 32-byte registry hash in hex.');
      connect('commit by '+words(path.at(-1))[2]+' '+hash);return
    }
    if(cmd==='edit-memory'){panel='config';op=cmd;render();return}
    if(cmd==='apply-memory'){
      const store=id('memory-store').value.trim(),action=id('memory-action').value;
      const keys=memoryKeys();
      const value=action==='lookup'?'-':id('memory-value').value;
      const key=id('memory-if').value,literal=id('memory-literal')?.value.trim();
      if(!identifier.test(store))throw Error('Start the memory name with a lowercase letter. Use only lowercase letters, digits and underscores.');
      if(key&&(!literal||/\s/.test(literal)))throw Error('Enter one condition value without spaces.');
      const step=['memory',store,action,keys.join(','),value,...(key?['if',key,id('memory-compare').value,literal]:[])].join(' ');
      const editing=op==='edit-memory',source=editing?path.slice(0,-1):path;
      validateMemory(source,step);
      const next=[...source,step];
      checkMemoryDraft(next,editing);
      if(editing){
        const all=[...bottles.map(b=>b.path),...tips];
        if(!equal(path,next)){
          if(all.some(p=>prefix(next,p)))throw Error('That memory step already has a branch. Select its flask to continue.');
          for(const p of all.filter(p=>prefix(path,p)))p[path.length-1]=step;
          path=next;arrival=step;change();clearTest();
        }
        panel='continue';picked=-1;view='preview';render();return
      }
      if(!hasStatefulPath()&&!needsState({path}))id('origin').value=id('from').value=id('to').value=gateStart(path);
      connect(step);return
    }
    if(cmd==='edit-counter'){panel='config';op=cmd;render();return}
    if(cmd==='apply-counter'){
      const direction=id('counter-direction').value,initial=id('counter-start').value.trim();
      const step='sequence '+direction+(initial?' '+counterStart(initial):'');
      const next=[...path.slice(0,-1),step];
      if(!equal(path,next)){
        const all=[...bottles.map(b=>b.path),...tips];
        if(all.some(p=>prefix(next,p)))throw Error('That counter already has a branch. Select its flask to continue.');
        const affected=all.filter(p=>prefix(path,p));
        // Signed counters cannot feed unsigned operations, even through
        // filters or reductions. A later count can restore unsigned values.
        for(const p of affected){
          const candidate=[...next,...p.slice(path.length)];
          for(let i=next.length;i<candidate.length;i++){
            if(/^(?:allocate |btc$)/.test(candidate[i])&&!info(candidate.slice(0,i)).unsigned)
              throw Error('A connected branch needs unsigned values. Keep Count up with a blank start or remove that branch before editing.');
          }
        }
        for(const p of affected)p[path.length-1]=step;
        if(affected.length)change();
        path=next;arrival=step;clearTest();
      }
      panel='continue';picked=-1;view='preview';render();return
    }
    if(cmd==='edit-claims'){panel='config';op=cmd;render();return}
    if(cmd==='edit-positions'){panel='config';op=cmd;render();return}
    if(cmd==='apply-positions'||cmd==='apply-claims'){
      const rules=global.GatewayPositionRules;
      let step;
      if(cmd==='apply-claims'){
        const config=Object.fromEntries(Object.keys(protocols.linkConfig).map(k=>[k,id('claim-'+k).value.trim()]));
        if(!/^(0|[1-9][0-9]*)$/.test(config.start))throw Error('Enter a whole starting height from zero.');
        config.start=Number(config.start);
        step='link_claims '+encodeReader(claimRules(path.at(op==='edit-claims'?-2:-1),config));
        if(op!=='edit-claims'){connect(step);return}
      }else step='number_positions '+rules.encode(rules.read(id('position-rules')));
      if(op==='edit-positions'||op==='edit-claims'){
        const affected=[...bottles.map(b=>b.path),...tips].filter(p=>prefix(path,p));
        const next=[...path.slice(0,-1),step];
        if(!equal(path,next)){
          const before=recordFields(path),after=recordFields(next);
          for(const p of affected)for(const child of p.slice(shared?(p[1]==='outputs'?3:2):path.length)){
            if(claimStep(child))claimRules(step,decodeReader(child));
            if(/^(commit by |parse |allocate )/.test(child))break;
            const key=dependencyFields(child).find(k=>before[k]!==after[k]);
            if(key)throw Error('A connected branch uses '+friendly(key)+'. Keep that field or remove the branch first.');
          }
          if([...bottles.map(b=>b.path),...tips].some(p=>prefix(next,p)))throw Error('These rules already have a branch. Select its flask to continue.');
          for(const p of affected)p[path.length-1]=step;
          if(affected.length)change();
          path=next;arrival=step;clearTest();
        }
        panel='continue';picked=-1;view='preview';render();return
      }
      if(hasStatefulPath()&&Number(id('origin').value)!==0)throw Error('Following positions starts at Genesis. Set the track start to 0 first.');
      id('origin').value=id('from').value=id('to').value=0;
      path=['decoded_tx'];group='Transaction';connect(step);return
    }
    if(cmd==='edit-allocation'){panel='config';op=cmd;render();return}
    if(cmd==='reset-allocation'&&id('capacities')){
      directionNames.forEach((key,i)=>{id(key).value=words(defaultAllocationOrder)[i]});showAllocation();return
    }
    if(cmd==='apply-allocation'){applyAllocation();return}
    if(cmd==='edit-mark'){panel='config';op='mark';render();return}
    if(cmd==='apply-mark'){
      const read=key=>id('mark-'+key).value.trim();
      const step=checkedMark(read('txid').toLowerCase(),read('vout'),read('start')||'0',read('length')||'*',read('label'));
      const editing=markStep(path[1]),previous=path[1];
      if(editing&&step!==previous){
        const all=[...bottles.map(b=>b.path),...tips];
        if(all.some(p=>p[1]===step))throw Error('That mark already exists. Open its flask to add a branch.');
        const affected=all.filter(p=>p[1]===previous);
        if(propagates(path[2])||affected.some(p=>propagates(p[2])))checkColourConflict(step,previous);
        for(const p of affected)p[1]=step;
        path[1]=step;
        if(affected.length)change();
      }
      const demo=words(step)[1]===firstReward;
      if(demo&&!bottles.some(needsState)&&!needsState({path}))id('from').value=id('to').value=1;
      if(editing){panel='continue';arrival=step;clearTest();render();return}
      path=['decoded_tx'];group='Transaction';connect(step);return
    }
    if(cmd==='propagate'){
      if(!markStep(path.at(-1)))throw Error('Choose a marked output first.');
      checkColourConflict(path[1]);
      if(hasStatefulPath()&&Number(id('origin').value)!==0)throw Error('Propagating a mark requires a track start of 0.');
      id('origin').value=id('from').value=0;
      id('to').value=words(path[1])[1]===firstReward?1:0;
      const existing=[...bottles.map(b=>b.path),...tips].find(p=>p[1]===path[1]&&propagates(p[2]));
      connect(existing?.[2]||'propagate');return
    }
    if(cmd==='op'&&Object.hasOwn(tracking,arg)){
      if(!trackingMode([...path,arg]))throw Error('Choose a compatible tracking input.');
      if(hasStatefulPath()&&Number(id('origin').value)!==0)throw Error('Tracking requires a track start of 0.');
      if(!hasStatefulPath())id('from').value=id('to').value=0;
      id('origin').value=0;
      const existing=arg==='assign_ranges'&&[...bottles.map(b=>b.path),...tips].find(p=>satMode(ledgerMode(p)));
      connect(arg==='assign_ranges'?arg+' '+(existing?orderOf(ledgerPath(existing)[1]):defaultAllocationOrder):arg);return
    }
    if(cmd==='operation'){
      const step=operations[arg].step;
      if(fromGenesis([step])){
        if(hasStatefulPath()&&Number(id('origin').value)!==0)throw Error('Tracking outputs starts at Genesis. Set the track start to 0 first.');
        id('origin').value=id('from').value=id('to').value=0;
      }
      path=['decoded_tx'];group='Transaction';connect(step);return
    }
    if(['sequence','first','unseen','tally'].includes(cmd)){
      if(!path.length){path=['height'];group='Block'}
      if(!hasStatefulPath()&&!needsState({path})){
        const start=gateStart(path);
        id('origin').value=id('from').value=id('to').value=start;
      }
      connect(cmd==='sequence'?'sequence '+arg:cmd+' by '+arg);return
    }
    if(cmd==='instruction'&&instructionPath(path)&&instructionField(path[0],arg)){connect('instruction '+arg);return}
    if(cmd==='project'){connect('field '+arg);return}
    if(cmd==='test'&&scriptPopup()){await test(false,[]);return}
    if(cmd==='test'){await test(!browsingParent()&&!bottles.some(b=>prefix(path,visualPath(b))));return}
    if(cmd==='previous'||cmd==='next'){
      if(!result)return;
      const ticket=++pageTicket;
      const offset=Math.max(0,result.offset+(cmd==='next'?1:-1)*result.page_size);
      const next=result.localRows?{...result,offset,rows:result.localRows.slice(offset,offset+result.page_size)}:
        await page({run_id:result.run_id,offset});
      if(ticket===pageTicket){result=next;results()}return
    }
    if(cmd==='save'||cmd==='add'){
      if(!bottles.length||!id('title').value.trim())throw new Error('Name the recipe and connect a bottle before saving.');
      if(bottles.some(needsState))validateHeight(id('origin').value);
      if(!exact()){
        saved=await save({id:saved?.id,revision:saved?.revision,title:id('title').value.trim(),recipe:current()});
        dirty=false;track=null;lastActivity='';
      }
      if(cmd==='add'&&saved.runnable!==false){
        let r;
        try{r=await addTrack(saved)}catch(e){throw new Error('Recipe saved. '+e.message)}
        message(r?.existing?'Already on the timeline.':'Added to the timeline. Arm the track and press Play to run it.');
      }else message(saved.runnable===false?'Recipe saved. This recipe cannot run on Timeline.':'Recipe saved.');
      const temporary=unfinishedPaths().length;
      if(temporary&&saved.runnable!==false)message((cmd==='add'?'Timeline updated. ':'')+'Only collected branches were saved. '+temporary+
        (temporary===1?' temporary branch stays':' temporary branches stay')+' on this bench.');
      render();showSaved();return
    }
    if(cmd==='search-vial'){
      const bottle=bottles[Number(arg)];
      if(!bottle||!exact())throw new Error('Save this draft first.');
      global.dispatchEvent(new global.CustomEvent('gateway:collection-browser',{detail:{id:saved.id,revision:saved.revision,bottle:bottle.name}}));return
    }
    if(cmd==='table'){
      const bottle=bottles[Number(arg)];
      if(!bottle||!exact())throw new Error('Save this draft before viewing its fields in Table.');
      const child=global.GatewayCollections.describe(saved).find(c=>c.id===bottle.name);
      global.dispatchEvent(new global.CustomEvent('gateway:show-collection',{detail:{recipeId:saved.id,collection:bottle.name,label:child?.label,opcode:child?.opcode,recipeTitle:saved.title}}));
      return
    }
    if(cmd==='saved'){if(saved)await openResults(saved.id);return}
    if(reviewIndex<0&&apparatus&&cmd==='bottle'&&arg!==undefined&&!blocked(visualPath(bottles[Number(arg)])))chooseStage(2);
    if(cmd==='node'&&blocked(nodes[Number(arg)])){chooseStage(0);return}
    if(cmd==='node'){path=nodes[Number(arg)].slice();group=groupFor(field(path[0]));panel=reviewIndex===2?'bottle':'continue';picked=-1}
    if(cmd==='replace'){
      replacing=nodes[Number(arg)][0];group=groupFor(field(replacing));panel='replace';
    }
    if(cmd==='use'){path=[replacing];panel='continue';picked=-1;clearTest()}
    if(cmd==='level'){
      group=arg;path=whole[group]?[whole[group]]:[];
      panel='continue';picked=-1;
    }
    if(cmd==='extract'||cmd==='branch'){
      picked=-1;pending.clear();
      if(!path.length||path.length===1&&owner.has(path[0])){
        group=owner.get(path[0])||'Block';path=[];
        panel=cmd==='branch'?'branch':'source';
      }else if(cmd==='extract'){
        if(instructionPath(path))panel='instruction';
        else if(path.length===1&&field(path[0]).sourceBytes)panel='origin';
        else{op='slice';panel='config'}
      }else if(info(path).type==='record'){
        op='field';panel='config';
      }else{
        // A grouped range is terminal. Fork from its input instead.
        if(rangeOf(path)){keepTip(path);path=path.slice(0,-1)}
        panel='fork';
      }
    }
    if(cmd==='filter'&&reviewIndex===1&&instructionPath(path)){
      pickScript();return
    }
    if(cmd==='filter'||cmd==='filter-source'||cmd==='other-filter'){
      pending.clear();picked=-1;
      if(cmd==='filter-source')path=[arg];
      group=path.length?groupFor(field(path[0])):'Block';
      op=panel==='block-range'?'since':'filter';panel=path.length?'config':'block-filter';render();return
    }
    if(!path.length&&cmd==='bottle'&&arg===undefined){
      panel='block-collect';group='Block';render();return
    }
    if(cmd==='block-input'){
      pending.clear();path=[whole[arg]];group=arg;
      picked=panel==='block-collect'?direct(path[0]):-1;
      if(panel==='block-filter'||panel==='block-range'){op=panel==='block-range'?'since':'filter';panel='config'}
      else panel='bottle';
    }
    if(cmd==='up')group=parentOf[group]||'Block';
    if(cmd==='group'&&parentOf[arg]===group){group=arg;arrival=arg}
    if(cmd==='field'){
      if(panel==='replace'){
        const affected=[...bottles,...tips.map(path=>({path}))].filter(b=>b.path[0]===replacing);
        if(path[0]===replacing)affected.push({path});
        if(arg!==replacing&&nodes.some(p=>p[0]===arg))throw new Error('This ingredient is already on the bench. Select its vessel to branch.');
        if(affected.some(b=>!compatible(arg,b)))throw new Error('That field cannot feed all the connected steps. Choose a compatible field or start another branch.');
        if(arg!==replacing){
          for(const b of affected)b.path[0]=arg;
          change();
        }
        if(path[0]!==arg)path=[arg];
      }else{path=[arg];view='preview';clearTest()}
      arrival=arg;picked=-1;panel='continue';
    }
    if(cmd==='continue'){panel='continue';group=path.length?groupFor(field(path[0])):'Block'}
    if(cmd==='undo'){
      const original=path;
      path=path.slice(0,-1);
      if(tips.some(t=>equal(t,original))){
        tips=tips.filter(t=>!equal(t,original));keepTip(path);clearTest();
      }
      panel='continue';
    }
    if(Object.hasOwn(categories,cmd)){
      pending.clear();group=path.length?groupFor(field(path[0])):'Block';category=cmd;panel='category';
    }
    if(cmd==='codec'){
      if(!path.length){group='Raw';path=['raw_block']}
      connect(arg);return
    }
    if(cmd==='op'){
      pending.clear();op=arg;
      if(['btc','hash256','measure'].includes(arg)){connect(arg==='measure'?'measure bytes':arg);return}
      panel='config'
    }
    if(cmd==='connect'){
      if(op==='slice'){
        if(!id('offset').checkValidity()||!id('length').checkValidity())throw new Error('Use a nonnegative offset and a positive whole byte length.');
        connect('slice '+Number(id('offset').value)+' '+Number(id('length').value));
      }else if(op==='filter'){
        const condition=id('condition').value;
        if(id('opcode-help')){
          const code=opcode(id('value').value);
          connect('filter '+condition.replace('opcode-','opcode ')+' '+code);return
        }
        const value=id('value').value.trim();
        if(!value||/\s/.test(value))throw new Error('Enter one value without spaces.');
        connect('filter '+(id('filter-field')?id('filter-field').value+' ':'')+id('condition').value+' '+value);
      }else if(op==='sum'&&Object.hasOwn(ranges,id('level').value)){
        const level=id('level').value;
        if(level==='every'&&(!id('n').value||!id('n').checkValidity()))throw new Error('Enter a positive number of blocks.');
        const suffix={running:'running',difficulty:'every 2016',halving:'every 210000',every:'every '+Number(id('n').value)}[level];
        connect('range '+suffix);
      }else connect(op+' by '+id('level').value);
      return
    }
    if(cmd==='bottle'&&arg!==undefined&&blocked(visualPath(bottles[Number(arg)]))){chooseStage(0);return}
    if(cmd==='bottle'){
      picked=arg===undefined?-1:Number(arg);
      if(picked>=0)path=visualPath(bottles[picked]);
      panel='bottle'
    }
    if(cmd==='collect'){
      if(picked<0&&bottles.length>=16)throw new Error('A recipe can have up to 16 bottles.');
      const name=id('name').value.trim().toLowerCase().replace(/\s+/g,'_');
      if(!identifier.test(name))throw new Error('Start with a letter. Use letters, numbers and underscores only.');
      if(bottles.some((b,i)=>i!==picked&&b.name===name))throw new Error('Give each bottle a different field name.');
      const next=gatedPath(),b=collection(next,name);
      if(picked>=0)bottles[picked]=b;else bottles.push(b);
      path=next;alignRange(next);
      picked=-1;panel=reviewIndex===2?'rest':'continue';if(reviewIndex===2)workspace.classList.remove('al-editing');change();message('Collected '+name+'. Continue from this vessel or select another to branch.');
    }
    render()
  }
  let library=[];
  const templates=global.GatewayAlchemyPresets?.templates(ledgers,trackingPaths)||[];
  function showLibrary(tab){
    const savedTab=tab==='Saved';
    const tabs=['Saved','Presets'].map(n=>btn('shelf:'+n,n,'','aria-pressed="'+(tab===n)+'"')).join('');
    const card=(key,item)=>'<button type="button" class="al-choice" data-al-action="'+esc(key)+'"><span>'+esc(item.title)+'</span><small>'+esc(item.description||'Open the saved recipe')+'</small></button>';
    const groups=[...new Set(templates.filter(t=>!t.parentTitle).map(t=>t.group))];
    const family=(item,i)=>{
      const variants=templates.map((t,j)=>t.parentTitle===item.title?card('preset:'+j,t):'').join('');
      const main=card('preset:'+i,item);
      return variants?'<div class="al-preset-family">'+main+'<details><summary>Choose individual outputs</summary>'+variants+'</details></div>':main;
    };
    controls.innerHTML='<div class="al-tools"><h2>Recipe library</h2><div class="al-row">'+tabs+btn('continue','Close')+'</div></div>'+
      (savedTab?(library.length?'<div class="al-grid">'+library.map((item,i)=>card('load:'+i,item)).join('')+'</div>':'<p class="al-note">No saved recipes yet. Choose a preset to start a draft.</p>'):
        '<p class="al-note">Open a preset to change its fields and processes. Save your own copy when ready.</p>'+
        groups.map(g=>'<h3>'+esc(g)+'</h3><div class="al-grid">'+templates.map((item,i)=>item.group===g&&!item.parentTitle?family(item,i):'').join('')+'</div>').join(''));
    controls.scrollTop=0;
  }
  function showSaved(){
    q('.al-saved')?.remove();
    if(!exact())el.querySelectorAll('.al-table-link').forEach(link=>link.remove());
    if(saved&&exact())q('.al-views').insertAdjacentHTML('beforeend',tool('saved','Saved results','Saved','class="al-saved"'));
  }
  function dismissBubble(restoreFocus=false){
    if(busy||drawerOpen||stage.classList.contains('al-station-flat'))return;
    if(scriptPopup()){
      panel='rest';unpackAt='';render();
      if(restoreFocus)stage.querySelector('.al-vessel')?.focus({preventScroll:true});
      return
    }
    if(stage.classList.contains('ab-bench')&&unpackAt&&!fieldSearch){
      const previous=unpackAt;
      unpackAt='';panel='rest';graph();
      if(restoreFocus)action('browse:'+previous)?.focus({preventScroll:true});
      return
    }
    if(panel==='rest')return;
    const selected=stage.querySelector('.al-vessel[aria-pressed=true]')?.dataset.alAction;
    if(path.length)group=groupFor(field(path[0]));
    pending.clear();picked=-1;panel='rest';
    // Collapse the controls only. Keep the active path, including a process
    // which has not been collected yet, and leave test data untouched.
    chooser();graph();actions();
    if(restoreFocus&&selected)stage.querySelector('[data-al-action="'+selected+'"]')?.focus({preventScroll:true});
  }
  // Keep the listeners on the stable viewport across recipe redraws.
  const viewport=stage.parentElement;benchObserver.observe(viewport);
  const inPanel=target=>target.closest('.al-controls,.al-outlet,.al-catalog,input,select,textarea,summary,[contenteditable]');
  viewport.addEventListener('wheel',e=>{
    if(busy||drawerOpen||inPanel(e.target)||e.defaultPrevented)return;
    e.preventDefault();
    const unit=e.deltaMode===1?16:e.deltaMode===2?viewport.clientHeight:1;
    const x=e.deltaX*unit,y=e.deltaY*unit;
    if(e.ctrlKey||e.metaKey){
      // Trackpad pinch is delivered as a stream of small Ctrl-wheel events.
      const step=Math.max(-.4,Math.min(.4,-y*(Math.abs(y)<40 ? .01 : .002)));
      changeView(zoomLevel()*Math.exp(step),e.clientX,e.clientY);
    }else{
      changeView(zoomLevel(),e.clientX,e.clientY,-(e.shiftKey?x||y:x),e.shiftKey?0:-y);
    }
  },{passive:false});

  // Single-finger gestures cancel native scrolling only after movement.
  // Single taps on artwork and native scrolling in menus still work.
  let touch=null;
  function touchPoint(list){
    const a=list[0],b=list[1]||a;
    return {x:(a.clientX+b.clientX)/2,y:(a.clientY+b.clientY)/2,
      distance:Math.hypot(a.clientX-b.clientX,a.clientY-b.clientY)};
  }
  viewport.addEventListener('touchstart',e=>{
    if(busy||drawerOpen||e.touches.length>2||
      [...e.touches].some(t=>!viewport.contains(t.target)||inPanel(t.target))){
      touch=null;return;
    }
    touch=touchPoint(e.touches);
    if(e.touches.length===2&&e.cancelable)e.preventDefault();
  },{passive:false});
  viewport.addEventListener('touchmove',e=>{
    if(!touch||!e.cancelable)return;
    e.preventDefault();
    const next=touchPoint(e.touches);
    const ratio=touch.distance&&next.distance?next.distance/touch.distance:1;
    changeView(zoomLevel()*ratio,touch.x,touch.y,next.x-touch.x,next.y-touch.y);
    touch=next;
  },{passive:false});
  viewport.addEventListener('touchend',e=>{
    touch=touch&&e.touches.length===1?touchPoint(e.touches):null;
  });
  viewport.addEventListener('touchcancel',()=>{touch=null});
  // Safari desktop emits GestureEvents for a trackpad pinch. On iOS a
  // touch sequence can also be present, and must own the gesture alone.
  let gesture=null;
  viewport.addEventListener('gesturestart',e=>{
    if(touch||busy||drawerOpen||inPanel(e.target))return;
    e.preventDefault();
    const box=viewport.getBoundingClientRect();
    gesture={value:zoomLevel(),x:e.clientX??box.left+box.width/2,y:e.clientY??box.top+box.height/2};
  },{passive:false});
  viewport.addEventListener('gesturechange',e=>{
    if(!gesture||touch||!Number.isFinite(e.scale))return;
    e.preventDefault();
    changeView(gesture.value*e.scale,gesture.x,gesture.y);
  },{passive:false});
  viewport.addEventListener('gestureend',()=>{gesture=null});
  let pan=null,swallowClick=false;
  viewport.addEventListener('pointerdown',e=>{
    swallowClick=false;
    if(inPanel(e.target)||!e.isPrimary||e.button!==0||e.pointerType==='touch')return;
    if(e.target.closest('button,a,input,select,textarea,summary,.al-controls,[contenteditable]'))return;
    const rect=viewport.getBoundingClientRect();
    if(e.clientX-rect.left>=viewport.clientWidth||e.clientY-rect.top>=viewport.clientHeight)return;
    pan={id:e.pointerId,x:e.clientX,y:e.clientY,active:false};
    viewport.setPointerCapture(e.pointerId);
    viewport.classList.add('al-grabbing');
  });
  viewport.addEventListener('pointermove',e=>{
    if(!pan||pan.id!==e.pointerId)return;
    const dx=e.clientX-pan.x,dy=e.clientY-pan.y;
    if(!pan.active){
      if(Math.hypot(dx,dy)<4)return;
      pan.active=true;
      // A small recipe should also move. Add space once, preserving the
      // original screen position even when scrollbars appear.
      const before=stage.getBoundingClientRect();
      stage.classList.add('al-pan-room');
      const after=stage.getBoundingClientRect();
      pan.left=viewport.scrollLeft+after.left-before.left+(after.width-before.width)/2;
      pan.top=viewport.scrollTop+after.top-before.top+(after.height-before.height)/2;
    }
    viewport.scrollTo(pan.left-dx,pan.top-dy);
  });
  function endPan(e){
    if(!pan||pan.id!==e.pointerId)return;
    swallowClick=pan.active&&e.type==='pointerup';
    pan=null;
    viewport.classList.remove('al-grabbing');
  }
  for(const event of ['pointerup','pointercancel','lostpointercapture'])viewport.addEventListener(event,endPan);
  viewport.addEventListener('click',e=>{
    if(swallowClick&&e.detail){e.stopPropagation();e.preventDefault()}
    swallowClick=false;
  },true);
  el.addEventListener('keydown',e=>{
    if(e.target===id('title')&&e.key==='Enter'&&!e.defaultPrevented&&!e.isComposing&&!e.repeat&&!e.ctrlKey&&!e.altKey&&!e.metaKey&&!e.shiftKey){
      e.preventDefault();e.stopPropagation();
      action(saved?.id||!addTrack?'save':'add').click();return;
    }
    if(e.key==='Escape'&&!e.defaultPrevented&&!drawerOpen&&panel!=='rest'){
      e.preventDefault();e.stopPropagation();dismissBubble(true);
    }
  });
  el.addEventListener('click',async e=>{
    const button=e.target.closest('[data-al-action]');
    if(!button){
      if(!e.target.closest('.al-controls,.al-outlet,.al-drawer,.al-bottom,#al-alert,.al-live,.ab-tools'))dismissBubble();
      return
    }
    if(button.disabled||busy)return;
    const a=button.dataset.alAction;
    if(a.startsWith('zoom-')){zoomCommand(a);return}
    if(a==='remove-parse'){button.closest('.al-parse-rule').remove();return}
    if(a==='remove-segment'){button.closest('.al-parse-step').remove();return}
    if(a==='add-segment'){
      const host=button.closest('.al-parse-rule').querySelector('.al-parse-path');
      if(host.children.length>=16){message('Use up to 16 steps for each path.',true);return}
      host.insertAdjacentHTML('beforeend',parserSegment());host.lastElementChild.querySelector('input').focus();return
    }
    if(a==='delete-rule'){
      button.closest('.al-rule').remove();id('reader-preset').value='';return
    }
    const ticket=++openTicket;
    // These browser operations can finish after the user starts editing or saving.
    // They own their feedback only, never the bench's busy state.
    if(a==='fingerprint'||a==='copy'||a.startsWith('copy-value:')){
      const recipe=a==='copy';
      message();
      try{
        if(a==='fingerprint'){await showFingerprint(ticket);return}
        const text=recipe?id('recipe-text').value:result.rows[Number(a.split(':')[1])].value;
        await global.navigator.clipboard.writeText(text);
        if(ticket===openTicket)message(recipe?'Recipe copied.':'Value copied.');
      }catch(error){
        if(ticket!==openTicket)return;
        if(a==='fingerprint')message(error.message||String(error),true);
        else message(recipe?'Clipboard unavailable. Select the recipe text to copy it manually.':'Clipboard unavailable. The whole value was not copied.',true);
      }
      return;
    }
    try{
      const job=handle(a);active=a;
      if(['apply-text','next','previous','library','presets','test','add','save','saved','read','edit-reader','op:structure','test-reader','test-parser'].includes(a)||a.startsWith('load:')){busy=true;actions()}
      await job;
    }catch(error){message(error.message||String(error),true)}
    finally{
      busy=false;active='';actions();showSaved();if(!exact())q('.al-live').hidden=true;
      // Rendering replaces the clicked control. Keep keyboard navigation
      // inside the new bubble instead of dropping focus onto the document.
      if(!button.isConnected&&visible&&!drawerOpen&&doc.activeElement===doc.body){
        const next=stage.querySelector('.al-outlet button,.al-dock button:not(:disabled)')||
          stage.querySelector('.al-vessel[aria-pressed=true]');
        next?.focus({preventScroll:true});
      }
    }
  });
  el.addEventListener('input',e=>{
    if(e.target===id('recipe-text'))return updateTextDraft(e.target,current());
    if(e.target===id('field-search')){
      fieldSearch=e.target.value;
      if(fieldSearch.trim())searchBench();
      else{benchView();id('field-search').focus({preventScroll:true})}
      return
    }
    if(e.target===id('capacities')){showAllocation();return}
    if(e.target===id('op-search')){updateOpcodeList(true);return}
    if(e.target===id('value')&&id('opcode-help'))explainOpcode(e.target);
    if(panel==='reader'&&e.target.closest('.al-reader')&&e.target!==id('reader-preset'))id('reader-preset').value='';
    if(e.target===id('title')||e.target===id('origin')){
      dirty=true;message();if(e.target===id('origin')){clearTest();results();refreshReview()}
      actions();showSaved();if(!exact())q('.al-live').hidden=true;
    }
    if(e.target===id('from')||e.target===id('to')){clearTest();results();refreshReview()}
  });
  el.addEventListener('change',e=>{
    if(e.target.matches('.al-allocation select')){showAllocation();return}
    if(e.target.matches('.al-parse-step select')){
      const input=e.target.nextElementSibling,asIndex=e.target.value==='index';
      input.type=asIndex?'number':'text';input.min='0';input.max='4095';
      input.placeholder=asIndex?'0':'Map key';input.value=asIndex?'0':'';input.focus();return
    }
    if(e.target===id('reader-preset')&&e.target.value){
      const i=e.target.value;
      drawReader(i==='blank'?null:readerOptions[Number(i)].s,i);
      id('reader-preset').focus({preventScroll:true});
    }
    if(e.target.matches('[data-rule="token"] select')){
      const input=e.target.nextElementSibling;
      input.placeholder=({op:'0–255',push:'Hex bytes',text:'Text'})[e.target.value];
      if(e.target.value==='op')input.setAttribute('list','al-opcodes');else input.removeAttribute('list');
      input.value='';input.focus();
    }
    if(e.target===id('filter-field'))recordPredicate();
    if(e.target===id('counter-direction'))id('counter-start').placeholder=counterDefault(e.target.value);
    if(e.target===id('condition'))predicate();
    if(e.target===id('level')&&op==='sum')sumNote();
  });
  // Stable sky coordinates keep the stars still when the bench changes size.
  const sky=q('.al-sky');
  const skyObserver=new ResizeObserver(()=>{
    const w=sky.clientWidth,h=sky.clientHeight;
    if(!w||!h)return;
    const scale=Math.min(global.devicePixelRatio||1,2);
    sky.width=Math.ceil(w*scale);sky.height=Math.ceil(h*scale);
    const c=sky.getContext('2d');if(!c)return;
    c.scale(scale,scale);
    let seed=1793;
    const rand=()=>((seed=Math.imul(seed,1664525)+1013904223>>>0)/4294967296);
    function star(x,y,power){
      const tint=rand(),r=.32+power*1.12;
      if(x>w+8||y>h+8||x< -8||y< -8)return;
      c.fillStyle=tint<.16?'#ffd59b':tint<.5?'#90d9d5':'#daebff';
      c.globalAlpha=.18+power*.63;
      c.beginPath();c.arc(x,y,r,0,Math.PI*2);c.fill();
      if(power>.90){
        c.globalAlpha=.23;c.fillRect(x-.35,y-3.8,.7,7.6);c.fillRect(x-3.8,y-.35,7.6,.7);
        c.globalAlpha=.07;c.beginPath();c.arc(x,y,5,0,Math.PI*2);c.fill();
      }
    }
    for(let x=0;x<w;x+=480)for(let y=0;y<h;y+=360){
      seed=1793+113*x+719*y;
      for(let n=0;n<67;n++)star(x+rand()*480,y+rand()*360,Math.pow(rand(),4));
      const cx=x+rand()*480,cy=y+rand()*360;
      for(let n=0;n<48;n++){
        const dx=(rand()+rand()+rand()-1.5)*110;
        star(cx+dx,cy+dx*.45+(rand()+rand()-1)*50,rand()**3*.64);
      }
    }
  });
  skyObserver.observe(sky);
  const unsubscribe=onActivity?.(activity);
  const observer=new MutationObserver(graph);
  observer.observe(doc.documentElement,{attributes:true,attributeFilter:['data-theme']});
  render();
  let openTicket=0;
  async function open({recipeId,recipe,title,height}={}){
    if(busy){message('Finish the current action before opening another recipe.',true);return;}
    const ticket=++openTicket;
    try{
      const entry=recipeId?await load(recipeId):recipe?{recipe,title}:null;
      if(ticket!==openTicket||!visible||busy)return;
      if(entry)parse(entry.recipe);
      if(hasDraft()&&!global.confirm('Discard the unsaved recipe draft and temporary flasks?'))return;
      reset(entry);
      if(entry&&!recipeId){
        saved=null;dirty=true;
        if(Number.isSafeInteger(height)&&height>=0)id('from').value=id('to').value=height;
        render();
      }
      root.scrollTop=0;
      message(recipeId?'Loaded '+entry.title+'. Saving updates this recipe.':recipe?'Table selection loaded as a new draft.':'');
      id('title').focus({preventScroll:true});
    }catch(error){
      if(ticket===openTicket)message(error.message||String(error),true);
    }finally{showSaved();}
  }
  return {open,setVisible(v){visible=v;if(v)graph();else openTicket++},destroy(){stopLiquid();tubeObserver.disconnect();benchObserver.disconnect();skyObserver.disconnect();observer.disconnect();unsubscribe?.();el.remove()}};
}



// Ingredient medallions and extract drops share the brasswork of the vessels.
let extractionGlassSerial=0;
function extractionGlass(group){
  const id='al-glass-'+(++extractionGlassSerial);
  const sphere='M22 14V23C22 26 9 29 9 42A19 18 0 0 0 47 42C47 29 34 26 34 23V14Z';
  const flask='M22 14V24L8 51Q5 59 14 59H42Q51 59 48 51L34 24V14Z';
  const vial='M22 14V24L15 29V53Q15 59 21 59H35Q41 59 41 53V29L34 24V14Z';
  const decanter='M22 14V24L11 31V53L17 59H39L45 53V31L34 24V14Z';
  const [body,tint]=({
    Raw:[vial,'#6dd7e6'],Decoded:[decanter,'#ffbf67'],Derived:[flask,'#cba0ff'],Chain:[sphere,'#73ded0'],Block:[decanter,'#75cced'],Header:[vial,'#b3b5ff'],
    Transaction:[flask,'#efbb6e'],Input:[vial,'#92d8b6'],Output:[vial,'#f4a774'],
    Witness:[sphere,'#bca4f1'],'Input script':[flask,'#78cdcc'],'Output script':[flask,'#dfbaba'],
    'Witness script candidate':[decanter,'#b59adf']
  })[group]||[sphere,'#87cbd9'];
  return `<svg class="al-glass" width="56" height="66" viewBox="0 0 56 66" aria-hidden="true" focusable="false" fill="none" stroke-linecap="round" stroke-linejoin="round">
    <defs>
      <clipPath id="${id}"><path d="${body}"/></clipPath>
      <linearGradient id="${id}-wash" x2="0" y2="1">
        <stop stop-color="${tint}" stop-opacity=".85"/><stop offset="1" stop-color="${tint}" stop-opacity=".24"/>
      </linearGradient>
    </defs>
    <ellipse cx="28" cy="61" rx="22" ry="2" fill="#06171f" opacity=".4"/>
    <path class="al-steam" d="M24 11C29 7 21 6 25 1M30 10C34 8 29 6 33 4" stroke="${tint}" stroke-width="1.2"/>
    <path d="${body}" fill="#102733"/>
    <g clip-path="url(#${id})">
      <g class="al-meniscus">
        <path d="M0 36Q12 33 26 36T56 35V62H0Z" fill="url(#${id}-wash)" stroke="${tint}" stroke-width="1.5"/>
        <path d="M0 37Q16 40 32 36T56 37" stroke="#fff" opacity=".4"/>
      </g>
      <g stroke="#e2fffb" stroke-width=".9">
        <circle class="al-pearl" cx="23" cy="53" r="1.7"/>
        <circle class="al-pearl" cx="33" cy="50" r="2.1"/>
        <circle class="al-pearl" cx="28" cy="56" r="1.2"/>
        <circle class="al-pearl" cx="36" cy="55" r="1.1"/>
      </g>
      <path d="M25 17V25M19 36V47" stroke="#e1f7ff" stroke-width="2" opacity=".42"/>
      <path d="M28 39Q29 44 33 45Q29 46 28 52Q27 46 23 45Q27 44 28 39Z" fill="#ffedbc"/>
    </g>
    <path d="${body}" stroke="#f3cb88" stroke-width="1.65"/>
    <path d="M22 19H34M22 21H34" stroke="#c49658"/>
    <rect x="19" y="11.5" width="18" height="4" rx="1.7" fill="#233c43" stroke="#f3cb88" stroke-width="1.5"/>
  </svg>`;
}

function alchemyIcon(group, f=null){
  const stamps={
    Raw:'M10 14H38V34H10ZM15 20V28M20 20V28M26 20V28M29 20V28M34 20V28',
    Decoded:'M19 12H14V20L10 24 14 28V36H19M29 12H34V20L38 24 34 28V36H29M20 21H28M20 27H28',
    Derived:'M24 8 28 20 40 24 28 28 24 40 20 28 8 24 20 20ZM12 12 16 16M32 32 36 36M36 12 32 16M16 32 12 36',
    Block:'M24 9 37 16.5V31.5L24 39 11 31.5V16.5ZM11 16.5 24 24 37 16.5M24 24V39M17.5 13 30.5 20.5',
    Header:'M10 17 24 10 38 17 24 24ZM11 23 24 30 37 23M11 29 24 36 37 29M20 17H28M24 15V19',
    Chain:'M19 21 17 23A6 6 0 0 0 25 31L34 22A6 6 0 0 0 26 14L24 16M29 27 31 25A6 6 0 0 0 23 17L14 26A6 6 0 0 0 22 34L24 32M20 28 28 20',
    Transaction:'M10 18H34L28 12M38 30H14L20 36M24 20 28 24 24 28 20 24Z',
    Input:'M22 12H33V36H22M10 24H27M20 17 27 24 20 31',
    Output:'M26 12H15V36H26M21 24H38M31 17 38 24 31 31',
    Witness:'M8 24Q24 4 40 24 24 44 8 24ZM30 24A6 6 0 1 1 18 24 6 6 0 1 1 30 24ZM24 22V26M22 24H26',
    'Input script':'M21 12H32V18H21ZM21 30H32V36H21ZM10 24H30M15 19 20 24 15 29',
    'Output script':'M16 12H27V18H16ZM16 30H27V36H16ZM18 24H38M33 19 38 24 33 29',
    'Witness script candidate':'M10 21Q24 5 38 21 24 37 10 21ZM28 21A4 4 0 1 1 20 21 4 4 0 1 1 28 21ZM18 30 14 34 18 38M30 30 34 34 30 38M22 37 26 31'
  };
  // First match wins so, for example, a script byte offset uses the offset mark.
  const marks=[
    [/decoded_block/,'M6 1H3V6L1 8L3 10V15H6M10 1H13V6L15 8L13 10V15H10'],
    [/offset/,'M2 2V14M14 8H5M9 4 5 8 9 12'],
    [/length|size/,'M1 4H15V12H1ZM5 4V8M8 4V6M11 4V8'],
    [/index|vout|height|sequence/,'M2 13H14M2 8H10M2 3H6M12 5 14 3 12 1'],
    [/count/,'M3 3V13M8 3V13M13 3V13M1 12 15 4'],
    [/hash|txid/,'M6 1 3 15M13 1 10 15M1 6H15M1 10H15'],
    [/time|period|era/,'M15 8A7 7 0 1 1 1 8 7 7 0 1 1 15 8ZM8 3V8L11 10'],
    [/sats|coinbase/,'M8 0V2M8 14V16M4 4H12M4 8H12M4 12H12'],
    [/weight/,'M5 5H11L15 14H1ZM10 3A2 2 0 1 1 6 3 2 2 0 1 1 10 3Z'],
    [/merkle/,'M8 1V6M3 11V6H13V11M1 11H5V15H1ZM11 11H15V15H11Z'],
    [/error/,'M8 1 15 14H1ZM8 6V9M8 11.5V12'],
    [/is_push|has_witness/,'M1 8 6 13 15 3'],
    [/push/,'M8 1V11M3 6 8 11 13 6M2 14H14'],
    [/opcode|script/,'M5 3 1 8 5 13M11 3 15 8 11 13M7 14 9 2'],
    [/flag|marker/,'M3 15V1L14 5 3 9'],
    [/bits|nonce/,'M8 0V4M8 12V16M0 8H4M12 8H16M13 8A5 5 0 1 1 3 8 5 5 0 1 1 13 8Z'],
    [/version/,'M2 4 8 9 14 4M2 9 8 14 14 9']
  ];
  const mark=f&&(marks.find(([re])=>re.test(f.id))?.[1]||'M1 3H4V13H1ZM8 3V13M12 3H15V13H12Z');
  const motif=f
    ? '<path d="M24 6C21 13 11 20 11 28A13 13 0 0 0 37 28C37 20 27 13 24 6Z" stroke="#80d8c8" fill="#163942"/><path transform="translate(16 19)" d="'+mark+'"/>'
    : '<circle cx="24" cy="24" r="18" stroke="#80d8c8" stroke-width=".9" stroke-dasharray="1 4.655"/><path d="'+stamps[group]+'"/>';
  return '<svg class="al-glyph" width="42" height="42" viewBox="0 0 48 48" aria-hidden="true" focusable="false" fill="none" stroke="#f3cb88" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><circle cx="24" cy="24" r="23" fill="#10242e" stroke-width="1"/><path d="M24 1V4M24 44V47M1 24H4M44 24H47" stroke-width="1.3"/>'+motif+'</svg>';
}

function glass(c,kind,full,selected,phase=1){
  // All process vessels use the same two inlet positions as pipework().
  // Reuse fixed glass outlines during the short per-vessel bubble animation.
  if(c.width!==300||c.height!==300)c.width=c.height=300;
  // Keep the neck fixed while the liquid responds to a single approach.
  // The recipe runner owns the canvas for the duration of its own pulse.
  const button=c.closest('.ab-glass')||c.parentElement;
  if(full&&phase===1&&!c._alGlassBound&&button?.matches('.al-vessel,.ab-glass')){
    c._alGlassBound=true;
    const stir=()=>{
      if(c._alStirring||global.matchMedia?.('(prefers-reduced-motion: reduce)').matches)return;
      const start=performance.now();
      const draw=now=>{
        if(!c.isConnected||c.getAnimations().some(a=>a.animationName==='al-collect')){c._alStirring=false;return}
        const progress=Math.min(1,Math.max(0,(now-start)/920));
        glass(c,kind,true,button.getAttribute('aria-pressed')==='true',progress);
        c._alStirring=progress<1;
        if(c._alStirring)requestAnimationFrame(draw);
      };
      c._alStirring=true;
      requestAnimationFrame(draw);
    };
    button.addEventListener('pointerenter',stir);
    button.addEventListener('focus',stir);
  }
  const g=c.getContext('2d'),gold='#f3cb88',cache=glass.paths??=new Map();
  g.setTransform(2,0,0,2,150,150);g.clearRect(-75,-75,150,150);
  g.lineJoin=g.lineCap='round';
  function path(d,stroke,width=1,fill){
    if(!cache.has(d))cache.set(d,new Path2D(d));
    const p=cache.get(d);
    if(fill){g.fillStyle=fill;g.fill(p)}
    if(stroke){g.strokeStyle=stroke;g.lineWidth=width;g.stroke(p)}
    return p;
  }
  function ring(r,stroke,width,fill){
    g.beginPath();g.arc(0,0,r,0,2*Math.PI);
    if(fill){g.fillStyle=fill;g.fill()}
    g.strokeStyle=stroke;g.lineWidth=width;g.stroke();
  }
  function gradient(x,y,a,b,stops){
    const paint=g.createLinearGradient(x,y,a,b);
    for(const [pos,tint] of stops)paint.addColorStop(pos,tint);
    return paint;
  }
  // Leave the instrument neck clear for the two glass leads. Side arcs
  // and the lower compass point pick out the selected apparatus.
  const halo=g.createRadialGradient(0,7,9,0,5,69);
  halo.addColorStop(0,selected?'#2e696f':'#244956');
  halo.addColorStop(.78,'#0b2430d9');halo.addColorStop(1,'#0b243000');
  g.fillStyle=halo;g.fillRect(-74,-74,148,148);
  g.save();
  for(let i=0;i<2;i++){
    path('M19 -58A61 61 0 0 1 8 60.5',selected?gold:'#678b93',selected?1.9:1);
    path('M32 -47A57 57 0 0 1 29 49',selected?'#b68b54':'#406673',1);
    path('M54 0L61 -4 69 0 61 4Z',selected?gold:'#b29668',1.2,selected?'#efc67a':'#253c43');
    for(let k=-4;k<=4;k++){if(!k)continue;g.save();g.rotate(k*Math.PI/12);path('M61 0H64','#caa776',1.2);g.restore()}
    g.scale(-1,1);
  }
  path('M-5 61L0 55L5 61L0 67Z',gold,1.1,selected?gold:'#1e3944');
  g.restore();
  if(kind==='add'){
    g.setLineDash([3,4]);ring(43,gold,1.5);g.setLineDash([]);path('M-14 0H14M0 -14V14',gold,2.5);return;
  }

  const filter=kind==='filter'||kind==='first',meter=['count','measure','sequence','tally'].includes(kind);
  const track=Object.hasOwn(tracking,kind)||['link_claims','memory','track','ledger','number_positions','propagate','mark'].includes(kind);
  const crystal=['hash','hash256','commit'].includes(kind);
  const cone=['sum','min','max','calculate','allocate'].includes(kind);
  const reader=['parse','json','cbor','structure','decode','encode','resolve','field','instruction','opcodes'].includes(kind);
  const out=kind==='out';
  // Shape, reflection and liquid colour stay paired even in the 35px compact tree.
  const [d,glint,tint]=filter?
    ['M-40 -33H40L8 5V13L19 21V34Q19 39 13 39H-13Q-19 39 -19 34V21L-8 13V5Z','M-33 -27L-10 0M-12 24V32','#71e3c7']:
    meter?['M-19 -43H19V32Q19 39 11 39H-11Q-19 39 -19 32Z','M-13 -33V24M-12 30V33','#78cfe8']:
    track?['M-12 -43H12V-28Q42 -25 42 -5Q42 5 32 11L24 17V30Q24 39 15 39H-15Q-24 39 -24 30V17L-32 11Q-42 5 -42 -5Q-42 -25 -12 -28Z','M-7 -34V-24Q-35 -22 -35 -6M-18 17V29','#83d5a7']:
    crystal?['M-12 -43H12V-28L39 -11V17L15 39H-15L-39 17V-11L-12 -28Z','M-7 -34V-25L-33 -8V11M-27 20L-14 32','#bea1f5']:
    cone?['M-12 -43H12V-21L42 28Q47 39 32 39H-32Q-47 39 -42 28L-12 -21Z','M-7 -34V-20L-35 27M-31 33H-19','#75c5f0']:
    reader?['M-13 -43H13V-29Q34 -28 34 -14V28Q34 39 23 39H-23Q-34 39 -34 28V-14Q-34 -28 -13 -29Z','M-8 -34V-24Q-28 -24 -28 -13V16M-28 23V28','#80d5d9']:
    out?['M-13 -40H13V-28L23 -20V30Q23 39 14 39H-14Q-23 39 -23 30V-20L-13 -28Z','M-8 -34V-26L-17 -17V22M-17 28Q-17 33 -11 33','#edb467']:
    kind==='source'?['M-12 -44H12V-19L29 -11V35H-29V-11L-12 -19Z','M-7 -34V-16L-23 -8V25','#7fd7c7']:
    ['M-11 -43H11V-25C56 -8 47 39 0 39S-56 -8 -11 -25Z','M-6 -34V-21Q-32 -11 -32 6M-30 14L-27 19','#89c7e8'];
  const brass=gradient(-30,0,30,0,[[0,'#785130'],[.29,'#ebbd71'],[.41,'#ffe5ad'],[.55,'#a97940'],[.82,'#704a2b'],[1,'#dcad6b']]);
  const shell=gradient(-38,0,38,0,[[0,'#c9f6f6'],[.1,'#39616d'],[.25,'#618b8e'],[.36,'#29505b'],[.54,'#132e3e'],[.78,'#0f2331'],[.92,'#4d7783'],[1,'#adf0e8']]);
  // The retort stand and the screw clamps sit behind the glass.
  if(filter||meter||track){
    const arm=filter?'M-48 41V-39M-52 -28H-34M-48 28H-21':meter?'M-33 40V-40M-37 -24H-20M-37 23H-20':'M-48 38V-20M-51 -6H-40M-48 30H-25';
    path(arm,'#10242c',4);path(arm,brass,2.5);
    path(filter?'M-53 41H-35M-51 -39H-45':meter?'M-40 41H-27M-36 -40H-30':'M-51 38H-35M-51 -20H-45',gold,2.8);
  }
  const vessel=path(d,null,0,shell);
  g.save();g.clip(vessel);
  if(full){
    const surface=filter?'M-46 -23Q-21 -31 0 -24T46 -24V46H-46Z':
      cone?'M-46 8Q-24 -2 0 6T46 5V46H-46Z':'M-46 -2Q-20 -10 0 -3T46 -4V46H-46Z';
    const fluid=gradient(0,filter?-23:cone?4:-3,0,40,[[0,tint],[.38,tint+'bc'],[.84,tint+'52'],[1,tint+'d0']]);
    // Translate a fixed path for the ripple rather than caching a new
    // Path2D at every frame of the run-test pulse.
    g.save();const wave=Math.sin(phase*2*Math.PI);
    g.translate(3*wave,1.7*wave);
    g.clip(path(surface,'#dbfffa',1.5,fluid));
    g.translate(-3*wave,-1.7*wave);
    g.fillStyle=gradient(-32,0,32,0,[[0,'#15334355'],[.22,'#f4fffb3d'],[.54,'#b1ffef00'],[.86,'#0f243851'],[1,'#e3fff855']]);
    g.fillRect(-47,-35,94,80);
    g.beginPath();
    for(let i=0;i<15;i++){
      const x=(i*17%57-27)*(filter ? .53 : meter ? .55 : 1)+wave*1.8,y=1+(i*13+35-35*phase)%35,r=1+i%3*.8;
      g.moveTo(x+r,y);g.arc(x,y,r,0,Math.PI*2);
    }
    g.strokeStyle='#ddfff5b0';g.lineWidth=1.1;g.stroke();g.restore();
  }
  path(d,'#071d2e6b',10);path(d,'#beffff66',5);
  path('M-34 31Q0 40 34 31M5 -41V-30','#c5ffff90',1.5);
  path(glint,'#dfffffc9',2.6);
  if(crystal)path('M-39 -11L-24 -4V14L-15 39M39 -11L24 -4V14L15 39M-39 17L-24 14M39 17L24 14','#ded3ff94',1.6);
  if(filter){
    path('M-36 -24H36L24 -8H-24Z','#ffe0a0',2,'#324144');
    path('M-32 -24L-16 -8M-17 -24L-1 -8M-2 -24L14 -8M13 -24L29 -8M-13 -24L-29 -8M2 -24L-14 -8M17 -24L1 -8M32 -24L16 -8',gold,1.8);
    path('M-10 9H10M-10 13H10',brass,3);
  }
  if(cone)path('M21 1H14M27 11H19M33 21H26M39 31H28',gold,2);
  if(meter)path('M4 -28H19M11 -20H19M4 -12H19M11 -4H19M4 4H19M11 12H19M4 20H19M11 28H19',gold,2.6);
  g.restore();
  path(d,full?'#c1e4e6':'#78969f',2.1);
  // A dark keyline keeps the brass marks legible against the meniscus.
  function etch(mark){path(mark,'#0b2634',7);path(mark,'#ffe2a1',3.8)}
  if(kind==='sum')etch('M11 -4H-11L1 10L-12 24H12');
  if(kind==='min')etch('M0 -5V16M-10 7L0 17L10 7M-13 25H13');
  if(kind==='max')etch('M0 25V4M-10 13L0 3L10 13M-11 -5H11');
  if(kind==='calculate')etch('M-13 10H13M0 -3V23');
  if(kind==='allocate')etch('M0 -7V5M-15 21V5H15V21M0 5V24');
  if(kind==='sequence'||kind==='tally')etch('M-10 11H-4V0H3V-11H9');
  if(kind==='check'||kind==='unseen')etch('M-18 0L-5 13 18 -11');
  if(crystal)etch('M-4 -13L-10 17M10 -13L4 17M-15 -4H16M-16 8H15');
  if(track&&kind!=='mark')etch('M-23 0H-5L4 -12H22M-5 0L4 12H22M14 -19L22 -12 14 -5M14 5L22 12 14 19');
  if(kind==='mark'){ring(15,'#0b2634',7);ring(15,gold,3.8);etch('M-20 0H-9M9 0H20M0 -20V-9M0 9V20')}
  if(kind==='encode')etch('M-19 -10L-7 2 -19 14M19 -10L7 2 19 14');
  if(kind==='decode'||kind==='resolve')etch('M-7 -10L-19 2 -7 14M7 -10L19 2 7 14');
  if(kind==='between'||kind==='since')etch('M-17 -10V16M17 -10V16M-17 3H17M-8 -5L-17 3 -8 11M8 -5L17 3 8 11');
  if(['parse','json','cbor'].includes(kind))etch('M-12 -12Q-18 -12 -18 -5V-1L-23 3L-18 7V12Q-18 18 -12 18M12 -12Q18 -12 18 -5V-1L23 3L18 7V12Q18 18 12 18M-6 3H6M0 -3V9');
  if(kind==='structure')etch('M-14 -11H-21V17H-14M14 -11H21V17H14M-9 3H9M0 -5V11');
  if(kind==='field')etch('M-21 4Q0 -18 21 4Q0 26 -21 4ZM0 2V6');
  if(kind==='opcodes'||kind==='instruction')etch('M-12 -9L-21 3 -12 15M12 -9L21 3 12 15M4 -12L-4 18');
  if(kind==='slice')etch('M-12 -9V17M12 -9V17M-21 4H21');
  if(kind==='btc')etch('M-12 -10H4C18 -10 18 3 4 3H-6V-10M-6 3H5C19 3 19 17 5 17H-12M-6 3V17M-1 -16V-10M5 -16V-10M-1 17V23M5 17V23');
  if(kind==='first')etch('M-4 22L1 18V33M-4 33H6');
  const r=filter?42:meter||out?22:17,top=filter?-36:-45;
  path('M'+(-r)+' '+top+'h'+(2*r)+'v7h-'+(2*r)+'Z','#ffdb99',1.5,brass);
  path('M'+(-r+3)+' '+(top+5)+'h'+(2*r-6),'#604221',1.4);
  path('M'+(-r+3)+' '+(top+2)+'h'+(2*r-6),'#fff4cb',1);
  if(!filter&&!meter)path('M-12 -33H12',gold,1.6);
  if(out){
    path('M-12 -40L-15 -52H15L12 -40Z',gold,1.5,'#99603d');
    path('M-11 -49H10M-13 -30H13',gold,1.5);
    if(full){g.save();g.translate(0,10);ring(14,gold,2,'#213740');etch('M0 -9L7 0L0 9L-7 0Z');g.restore()}
  }
  path('M-27 39H27L34 45H-34Z',gold,1.5,brass);
  path('M-30 45H30M-24 49H24','#876b4d',1.8);
  path('M-26 42H26M-23 47H23','#ffdda0',1);
  path('M-30 46L-32 49H-24L-23 46M30 46L32 49H24L23 46',gold,1,brass);
}

global.GatewayAlchemy={resultPosition,ledgerPath,mount,compile,parse,fingerprint,recordFields,ledgerFields,commitmentFields,templates:()=>global.GatewayAlchemyPresets.templates(ledgers,trackingPaths),readSchema:decodeReader,readerFields};
})(window);
