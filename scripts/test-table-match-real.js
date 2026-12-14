'use strict';
// node scripts/test-table-match-real.js [path/to/indexes/sources] [--legacy]
// Uses two local public blocks. --legacy runs only the pinned 0.7.9 Go
// parsing helpers in a temporary directory. No Gateway process or Alchemy.
const assert=require('node:assert/strict');
const {execFileSync}=require('node:child_process');
const {createHash}=require('node:crypto');
const fs=require('node:fs');
const path=require('node:path');
const os=require('node:os');
const root=path.resolve(__dirname,'..');
require('../ui/shell/table-expressions.js');
require('../ui/shell/table-match.js');
require('../ui/shell/table-scan.js');
const profiles=require('../testdata/table-header-reference-079.json');
const load=name=>GatewayTableMatch.create(require('../examples/table-match-'+name+'.json'));
const sha=bytes=>createHash('sha256').update(bytes).digest();
const digest=bytes=>sha(sha(bytes));
const id=bytes=>digest(bytes).reverse().toString('hex');

// Decode independently from the retained serialized bytes. Both the header
// and transaction Merkle root must match before we use any position as a test.
function read(folder,height){
  const ref=profiles.rows.find(r=>r.height===height);
  const bytes=fs.readFileSync(path.join(folder,ref.block_hash+'.block'));
  assert.equal(bytes.subarray(0,80).toString('hex'),ref.header_hex);
  return decode(bytes,height,ref.block_hash);
}
function merkle(leaves){
  let tree=leaves;
  while(tree.length>1){
    if(tree.length%2)tree.push(tree.at(-1));
    const level=[];
    for(let i=0;i<tree.length;i+=2)level.push(digest(Buffer.concat([tree[i],tree[i+1]])));
    tree=level;
  }
  return tree[0];
}
function decode(bytes,height,expected,includeTransactionBytes=false){
  assert.equal(id(bytes.subarray(0,80)),expected);
  let at=80;
  function take(n){assert(at+n<=bytes.length);at+=n;return bytes.subarray(at-n,at);}
  function count(){
    const b=take(1)[0];
    if(b<253)return b;
    assert(b<255);
    const n=b===253?2:4;
    return take(n).readUIntLE(0,n);
  }
  const transaction_count=count(),transactions=[],inputs=[],outputs=[],witnesses=[],leaves=[],witnessLeaves=[];
  const block_hash=expected,previous_hash=Buffer.from(bytes.subarray(4,36)).reverse().toString('hex');
  let commitment,reserved;
  for(let tx_index=0;tx_index<transaction_count;tx_index++){
    const txStart=at;
    const version=take(4);
    const has_witness=bytes[at]===0&&bytes[at+1]===1;
    if(has_witness)take(2);
    const body=at,input_count=count(),records=[];
    for(let i=0;i<input_count;i++){
      const prev_txid=Buffer.from(take(32)).reverse().toString('hex'),prev_vout=take(4).readUInt32LE();
      const script=take(count());take(4);
      records.push({input_index:i,prev_txid,prev_vout,items:[],script});
    }
    const output_count=count(),destinations=[];
    for(let output_index=0;output_index<output_count;output_index++){
      const value_sats=take(8).readBigUInt64LE(),script=take(count());
      destinations.push({output_index,value_sats,script_pubkey:script.toString('hex')});
      if(!tx_index&&script.length>=38&&script.subarray(0,6).toString('hex')==='6a24aa21a9ed')
        commitment=script.subarray(6,38);
    }
    const stripped=bytes.subarray(body,at);
    if(has_witness)for(const input of records){
      const item_count=count();
      for(let item_index=0;item_index<item_count;item_index++){
        const data_length=count(),data_offset=at,data=take(data_length).toString('hex');
        input.items.push({item_count,item_index,data_offset,data_length,data});
      }
    }
    const tx=Buffer.concat([version,stripped,take(4)]);
    leaves.push(digest(tx));
    witnessLeaves.push(tx_index?digest(bytes.subarray(txStart,at)):Buffer.alloc(32));
    if(!tx_index&&has_witness){
      assert.equal(records[0].items.length,1);
      reserved=Buffer.from(records[0].items[0].data,'hex');
      assert.equal(reserved.length,32);
    }
    const identity={height,block_hash,tx_index,txid:id(tx)};
    transactions.push({...identity,input_count,output_count,has_witness});
    if(includeTransactionBytes){
      const length=at-txStart;
      Object.assign(transactions.at(-1),{offset:txStart,length,stripped_size:tx.length,
        stripped_hex:tx.toString('hex'),weight:3*tx.length+length,coinbase:tx_index===0,flag:has_witness?1:null});
    }
    for(const output of destinations)outputs.push({...identity,...output});
    for(const {input_index,prev_txid,prev_vout,items,script} of records){
      inputs.push({...identity,input_index,prev_txid,prev_vout,item_count:items.length});
      if(includeTransactionBytes)inputs.at(-1).script_sig=script.toString('hex');
      for(const item of items)witnesses.push({...identity,input_index,...item});
    }
  }
  assert.equal(at,bytes.length);
  assert.deepEqual(merkle(leaves),bytes.subarray(36,68));
  if(witnesses.length){
    assert.ok(commitment&&reserved);
    assert.deepEqual(digest(Buffer.concat([merkle(witnessLeaves),reserved])),commitment);
  }
  return {height,block_hash,previous_hash,transaction_count,transactions,inputs,outputs,witnesses};
}


// Compile the unmodified scanner and field parser in isolation. Bind each
// source to the blob from v0.7.9, without running old app code or its build.
function legacy(block,rows){
  const select=(blob,names)=>{
    const src=execFileSync('git',['cat-file','blob',blob],{cwd:root,encoding:'utf8'});
    return names.map(n=>{
      const key=new RegExp('^(?:func|type) '+n+'\\b.*?^\\}','ms').exec(src);
      assert.ok(key,n+' missing in pinned parser');
      return key[0];
    }).join('\n');
  };
  const source=[
    'package main',
    'import("bytes";"encoding/binary";"encoding/hex";"encoding/json";"fmt";"os";"crypto/sha256";"mime";"strings";"strconv")',
    'const inscriptionMaxPayloadItems=250000',
    'const inscriptionMaxOccurrences=100000',
    select('7b5d5b2f8b65b127f941bdb59341a94a2d409d7c',['ordEnvelope','scriptInstruction','scriptInstructions','parseOrdFields','ordPointer','decodeInscriptionReference']),
    select('da5f8f9a28d651559c8a1bfb1f376bb8b7cc93ae',['inscriptionParsedEnvelope','inscriptionExtractionDiagnostic','inscriptionEnvelopesFromScript']),
    select('5a89399d6b2550f95a142b890b71af43e3935021',['reverseHex']),
    select('53b2c839ffc380c90a1e15ee562c966c25cc9faf',['bitmapDecodeCanonicalBody']),
    select('54671ee33669fd029211e715a072e03b1ec58294',['bitmapCanonicalDecimal']),
    select('7a163ea5a593c7e2da00945261fe89b58fd89b92',['bitmapClaimMarker']),
    `
func main(){
 var inputs []struct{Tx, Vin int; Stack []string}
 if err:=json.NewDecoder(os.Stdin).Decode(&inputs);err!=nil{panic(err)}
 out:=json.NewEncoder(os.Stdout)
 payloads,prev,count,errors:=0,-1,0,0
 for _,in:=range inputs{
   if in.Tx!=prev{prev=in.Tx;count=0}
   w:=in.Stack
   if len(w)<2 || in.Tx==0 {continue}
   if strings.HasPrefix(w[len(w)-1],"50"){w=w[:len(w)-1]}
   if len(w)<2 {continue}
   script,err:=hex.DecodeString(w[len(w)-2]);if err!=nil{panic(err)}
   hits,ds,err:=inscriptionEnvelopesFromScript(script,in.Vin,&payloads)
   if err!=nil{panic(err)}
   errors+=len(ds)
   for _,hit:=range hits{
     env:=hit.envelope
     body:=sha256.Sum256(env.Body)
     text,reason:=bitmapDecodeCanonicalBody(env.Body,env.ContentType)
     candidate:=false
     if reason=="" {
       if ix:=bitmapClaimMarker(text);ix>=0 && text[ix:]==".bitmap" {
          _,candidate=bitmapCanonicalDecimal(text[:ix])
       }
     }
     if err:=out.Encode([]any{in.Tx,in.Vin,len(w)-2,count,env.Offset,hit.scriptOffset,env.HasBody,hex.EncodeToString(body[:]),
      env.ContentType,env.Parents,env.Metadata,env.Pushnum,env.Stutter,env.Incomplete,env.Duplicate,env.Unbound,candidate});err!=nil{panic(err)}
     count++
   }
 }
 fmt.Println(errors)
}`
  ].join('\n');
  let offset=0;
  const stacks=block.inputs.map(i=>({Tx:i.tx_index,Vin:i.input_index,Stack:block.witnesses.slice(offset,offset+=i.item_count).map(w=>w.data)}));
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-match-079-'));
  const file=path.join(dir,'verify.go');
  let expected;
  try{
    fs.writeFileSync(file,source);
    expected=execFileSync('go',['run',file],{cwd:dir,encoding:'utf8',maxBuffer:16*1024*1024,
      input:JSON.stringify(stacks),env:{...process.env,GO111MODULE:'off',GOPROXY:'off',GOWORK:'off',GOTOOLCHAIN:'local',CGO_ENABLED:'0'}
    }).trim().split(/\r?\n/).map(line=>JSON.parse(line));
  }finally{
    if(fs.existsSync(file))fs.unlinkSync(file);
    fs.rmdirSync(dir);
  }
  const diagnostics=expected.pop();
  assert.equal(diagnostics,load('inscriptions').apply(block).diagnostics.length);
  const targets=new Set(load('districts').apply(block).rows.filter(r=>r.district!==undefined).map(r=>r.id));
  assert.equal(rows.length,expected.length);
  for(const [i,r] of rows.entries()){
    const flags=['pushnum','stutter','incomplete_field','duplicate_fields','unrecognized_even_field'].map(key=>r.flags.includes(key));
    assert.deepEqual([r.tx_index,r.input_index,r.item_index,r.occurrence,r.envelope_index,r.script_offset,r.has_body,
      r.content_sha256,r.content_type,r.parents.length?r.parents:null,r.metadata_hex,...flags,targets.has(r.id)],expected[i],
      'Mismatch in pinned 0.7.9 reference at '+r.blocator);
  }
  console.log('PASS isolated v0.7.9 script and media helpers',block.height,rows.length,'matches and',diagnostics,'diagnostics');
}
async function workerScan(name,block,expected){
  const recipe=require('../examples/table-match-'+name+'.json');
  const {inputs,transactions,witnesses,outputs,...header}=block;
  const revision=sha(Buffer.from(header.block_hash)).toString('hex');
  const request=(action,data={})=>GatewayTableScan.request({action:'scan:'+action,revision,...data});
  await request('start',{mode:'match',recipe,from:header.height,to:header.height});
  await request('block',{header,selected:header.block_hash,parts:{transactions,inputs,witnesses}});
  const result=await request('finish');
  assert.equal(result.tables.records,expected.rows.length);
  assert.equal(result.partial,expected.state==='partial');
  if(expected.rows.length){
    const row=expected.rows.at(-1);
    const found=await request('page',{table:'records',search:row.id});
    assert.deepEqual(found.rows,[row]);
  }
  if(result.partial)await assert.rejects(request('snapshot'),/missing history/);
  else{
    const bytes=await request('snapshot');
    const saved=JSON.parse(new TextDecoder().decode(bytes));
    assert.deepEqual(saved.tables.records,expected.rows);
  }
}
async function run(folder,compare){
  const observations=[];
  for(const height of [792435,908657]){
    const block=read(folder,height),inscriptions=load('inscriptions').apply(block);
    const districts=load('districts').apply(block),parcels=load('parcels').apply(block);
    assert.equal(inscriptions.state,'ready');
    const rows=inscriptions.rows;
    assert.equal(new Set(rows.map(r=>r.id)).size,rows.length);
    for(const [i,row] of rows.entries()){
      assert.equal(row.block_order,i);
      assert.equal(row.id,row.txid+'i'+row.occurrence);
      assert.equal(row.content_sha256,sha(Buffer.from(row.body_hex,'hex')).toString('hex'));
    }
    if(height===792435){
      assert.equal(block.transaction_count,3139);
      assert.equal(rows.length,877);
      const first=districts.rows.find(r=>r.status==='selected'&&r.district==='0');
      assert.equal(first.id,'86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0');
      assert.equal(first.tx_index,953);assert.equal(first.occurrence,0);
      assert.equal(first.body_hex,'302e6269746d6170');assert.equal(first.content_type,'text/plain;charset=utf-8');
      assert.equal(districts.state,'ready');
    }else{
      assert.equal(block.transaction_count,3113);
      assert.equal(districts.state,'partial');assert.equal(parcels.state,'partial');
      assert.equal(districts.rows.concat(parcels.rows).some(r=>r.status==='selected'),false);
    }
    if(compare)legacy(block,rows);
    await workerScan('inscriptions',block,inscriptions);
    await workerScan('districts',block,districts);
    await workerScan('parcels',block,parcels);
    observations.push({height,transactions:block.transaction_count,inscriptions:rows.length,diagnostics:inscriptions.diagnostics.length,
      districts:districts.rows.length,parcels:parcels.rows.length,registrations:districts.rows.filter(r=>r.status==='selected').length});
  }
  console.log('PASS retained Bitcoin bytes, ordered fields, first registration and missing history',observations);
}
if(require.main===module){
  const folder=process.argv.slice(2).find(arg=>!arg.startsWith('--'))||path.join(root,'build/review/table-builtins/profile/indexes/sources');
  run(folder,process.argv.includes('--legacy')).catch(error=>{console.error(error);process.exitCode=1;});
}
module.exports={read,decode,legacy};
