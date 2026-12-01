(function(global){
  'use strict';

  // Computed JSON is a transport with exact number tokens. Never use the
  // already-decoded row.value as a substitute for its authoritative text.
  const limits=Object.freeze({bytes:64*1024,totalBytes:256*1024,depth:64,nodes:10000,rows:100,columns:256,summary:160});
  const missing=Object.freeze({kind:'missing',raw:null,text:'Missing'});
  const own=(value,key)=>Object.prototype.hasOwnProperty.call(value,key);

  function clip(text,limit){
    if(text.length<=limit)return text;
    let end=Math.max(0,limit-1);
    const code=text.charCodeAt(end-1);
    if(code>=0xd800&&code<=0xdbff)end--;
    return text.slice(0,end)+'…';
  }

  function summary(value,limit=limits.summary){
    if(!value)return 'Unavailable';
    const size=Number.isSafeInteger(limit)?Math.max(1,Math.min(limit,4096)):limits.summary;
    return clip(String(value.text??value.raw??'Unavailable').replace(/[\r\n\t]/g,' '),size);
  }

  function parse(raw){
    const unavailable=typeof raw!=='string';
    let offset=0,nodes=0;
    function fail(message,status='invalid'){
      const error=new Error(message+' (JSON offset '+offset+').');
      error.status=status;
      throw error;
    }
    function whitespace(){
      while(offset<raw.length&&' \t\r\n'.includes(raw[offset]))offset++;
    }
    function string(){
      const start=offset;
      if(raw[offset++]!=='"')fail('Expected a JSON string');
      while(offset<raw.length){
        const character=raw[offset++];
        if(character==='"'){
          const token=raw.slice(start,offset);
          try{return {raw:token,scalar:JSON.parse(token)};}
          catch{fail('Invalid JSON string');}
        }
        if(character.charCodeAt(0)<32)fail('Unescaped control character');
        if(character==='\\'){
          if(offset>=raw.length)fail('Unterminated JSON escape');
          const escaped=raw[offset++];
          if(escaped==='u'){
            for(let n=0;n<4;n++){
              if(offset>=raw.length||!/[0-9a-fA-F]/.test(raw[offset++]))fail('Invalid Unicode escape');
            }
          }else if(!'"\\/bfnrt'.includes(escaped))fail('Invalid JSON escape');
        }
      }
      fail('Unterminated JSON string');
    }
    const digit=character=>character>='0'&&character<='9';
    function number(){
      if(raw[offset]==='-')offset++;
      if(raw[offset]==='0')offset++;
      else{
        if(!(raw[offset]>='1'&&raw[offset]<='9'))fail('Expected a JSON value');
        while(digit(raw[offset]))offset++;
      }
      if(raw[offset]==='.'){
        offset++;
        if(!digit(raw[offset]))fail('Expected a digit after decimal point');
        while(digit(raw[offset]))offset++;
      }
      if(raw[offset]==='e'||raw[offset]==='E'){
        offset++;
        if(raw[offset]==='+'||raw[offset]==='-')offset++;
        if(!digit(raw[offset]))fail('Expected an exponent digit');
        while(digit(raw[offset]))offset++;
      }
    }
    function value(depth){
      if(depth>limits.depth)fail('JSON nesting exceeds '+limits.depth,'bounded');
      if(++nodes>limits.nodes)fail('JSON node count exceeds '+limits.nodes,'bounded');
      whitespace();
      const start=offset,character=raw[offset];
      let result;
      if(character==='{'){
        result={kind:'object',members:[]};
        const names=new Set();
        offset++;whitespace();
        if(raw[offset]!=='}'){
          for(;;){
            whitespace();
            const name=string().scalar;
            if(names.has(name))fail('Duplicate JSON key '+clip(JSON.stringify(name),80));
            names.add(name);whitespace();
            if(raw[offset++]!==':')fail('Expected a colon');
            result.members.push({name,node:value(depth+1)});
            whitespace();
            if(raw[offset]!==',')break;
            offset++;
          }
        }
        if(raw[offset++]!=='}')fail('Expected closing object');
      }else if(character==='['){
        result={kind:'array',items:[]};
        offset++;whitespace();
        if(raw[offset]!==']'){
          for(;;){
            result.items.push(value(depth+1));whitespace();
            if(raw[offset]!==',')break;
            offset++;
          }
        }
        if(raw[offset++]!==']')fail('Expected closing array');
      }else if(character==='"'){
        const decoded=string();
        result={kind:'string',scalar:decoded.scalar};
      }else if(raw.startsWith('true',offset)){
        offset+=4;result={kind:'boolean',scalar:true};
      }else if(raw.startsWith('false',offset)){
        offset+=5;result={kind:'boolean',scalar:false};
      }else if(raw.startsWith('null',offset)){
        offset+=4;result={kind:'null',scalar:null};
      }else{
        number();result={kind:'number'};
      }
      result.raw=raw.slice(start,offset);
      result.text=result.raw;
      result.summaryTruncated=result.text.length>limits.summary;
      return result;
    }
    try{
      if(unavailable)return {status:'unavailable',kind:'unavailable',raw:null,text:'Exact JSON unavailable',node:null,fields:[],issue:'The response did not include exact value_json text.'};
      if(raw.length>limits.bytes||new TextEncoder().encode(raw).length>limits.bytes)fail('JSON exceeds '+limits.bytes+' bytes','bounded');
      const node=value(0);
      whitespace();
      if(offset!==raw.length)fail('Unexpected trailing JSON');
      return {status:'ok',kind:node.kind,raw,text:summary(node),node,fields:node.members||[]};
    }catch(error){
      const status=error.status==='bounded'?'bounded':'invalid';
      return {status,kind:status,raw,text:status==='bounded'?'JSON display limit reached':'Invalid JSON',node:null,fields:[],issue:error.message};
    }
  }

  function parseRow(row){
    return parse(row&&typeof row==='object'&&own(row,'value_json')?row.value_json:undefined);
  }

  function field(parsed,name){
    if(!parsed||parsed.status!=='ok'){
      return {kind:parsed?.status||'unavailable',raw:null,text:parsed?.text||'Unavailable',issue:parsed?.issue};
    }
    if(parsed.kind!=='object')return missing;
    return parsed.fields.find(member=>member.name===name)?.node||missing;
  }

  function groupRows(rows,schema=[]){
    const result=[],groups=new Map(),unknownTable=Symbol('unavailable table');
    let remainingBytes=limits.totalBytes;
    result.issues=[];
    result.omittedRows=Array.isArray(rows)?Math.max(0,rows.length-limits.rows):0;
    if(result.omittedRows)result.issues.push(result.omittedRows+' further rows were not displayed.');
    if(!Array.isArray(rows)){
      result.issues.push('Computed rows are unavailable.');
      return result;
    }
    const contracts=new Map();
    for(const table of Array.isArray(schema)?schema.slice(0,64):[]){
      if(table&&typeof table.name==='string'&&!contracts.has(table.name))contracts.set(table.name,table);
    }
    function create(table){
      const available=typeof table==='string',contract=available?contracts.get(table):null;
      const group={name:available?table:'Unavailable table',table:available?table:null,tableAvailable:available,key:typeof contract?.key==='string'?contract.key:null,columns:[],rows:[],hasNonObjects:false,columnsTruncated:false,omittedColumns:0,issues:[]};
      const names=new Set();
      function column(name,source){
        if(typeof name!=='string'||names.has(name))return;
        names.add(name);
        if(group.columns.length>=limits.columns){
          group.columnsTruncated=true;group.omittedColumns++;return;
        }
        const item={name};
        if(typeof source?.type==='string')item.type=source.type;
        if(typeof source?.inspect_as==='string')item.inspect_as=source.inspect_as;
        group.columns.push(item);
      }
      // Backend contracts are bounded to 128 columns; cap unexpected input too.
      const declared=Array.isArray(contract?.columns)?contract.columns:[];
      for(const item of declared.slice(0,limits.nodes))column(item?.name,item);
      if(declared.length>limits.nodes)group.issues.push('Further declared columns were not read.');
      result.push(group);
      return {group,column};
    }
    rows.slice(0,limits.rows).forEach((row,index)=>{
      const identity=typeof row?.table==='string'?row.table:unknownTable;
      if(!groups.has(identity))groups.set(identity,create(row?.table));
      const {group,column}=groups.get(identity);
      const raw=row&&typeof row==='object'&&own(row,'value_json')?row.value_json:undefined;
      let parsed;
      if(typeof raw==='string'&&raw.length<=limits.bytes){
        const bytes=new TextEncoder().encode(raw).length;
        if(bytes>remainingBytes){
          parsed={status:'bounded',kind:'bounded',raw,text:'JSON display limit reached',node:null,fields:[],issue:'Combined row JSON exceeds the '+limits.totalBytes+'-byte display limit. Exact row JSON is retained.'};
          if(!result.issues.includes(parsed.issue))result.issues.push(parsed.issue);
        }else remainingBytes-=bytes;
      }
      if(!parsed)parsed=parseRow(row);
      const key=typeof row?.key==='string'?row.key:null;
      group.rows.push({index,table:group.table,key,parsed});
      if(parsed.kind==='object')for(const member of parsed.fields)column(member.name);
      else group.hasNonObjects=true;
    });
    for(const group of result){
      if(group.columnsTruncated)group.issues.push(group.omittedColumns+' columns omitted from this table; exact row JSON retains every field.');
      if(!group.tableAvailable)group.issues.push('The response did not identify this table.');
    }
    return result;
  }

  global.GatewayRecipeOutputValues=Object.freeze({limits,parse,parseRow,field,summary,groupRows});
})(typeof window==='undefined'?globalThis:window);
