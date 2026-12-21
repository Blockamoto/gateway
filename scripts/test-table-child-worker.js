'use strict';
// Exercise the actual QuickJS worker and columnar snapshot without a node.
const assert=require('node:assert/strict');
const {columns,request}=require('./table-test-workbook');
const recipe={name:'Pairs',parent:'witnesses',count:'COPIES(data_length)',
  functions:['function COPIES(x) { return x % 3n; }'],
  fields:['Parent = parent_tx.txid','Sequence = transaction_ordinal','Within = occurrence',
    'Position = input_index * 10 + item_index','First = parent_tx.coinbase']};
const revision='a'.repeat(64),selected='b'.repeat(64),height=1;
const header={block_hash:selected,height,transaction_count:2};
const parts={transactions:[],inputs:[],witnesses:[]};
for(const tx_index of [0,1]){
  const at={height,block_hash:selected,tx_index,txid:String(tx_index).repeat(64)};
  parts.transactions.push({...at,coinbase:!tx_index,input_count:2,output_count:1});
  for(const input_index of [0,1]){
    const item_count=input_index?1:100;
    parts.inputs.push({...at,input_index,item_count,length:41});
    for(let item_index=0;item_index<item_count;item_index++){
      const data_length=item_index?0:input_index?1:2;
      parts.witnesses.push({...at,input_index,item_count,item_index,data_length,data:'ff'.repeat(data_length),length:data_length+1});
    }
  }
}
const preview=parts.witnesses.map(data=>({data,position:data.item_index,
  refs:{'parent_tx.txid':data.txid,'parent_tx.coinbase':!data.tx_index}}));
async function main(){
  const {rows,book}=await request('childPreview',{recipe,columns,rows:preview});
  assert.equal(rows.length,6);
  assert.deepEqual(rows.map(r=>r.Sequence),[0n,1n,2n,0n,1n,2n]);
  assert.deepEqual(rows.map(r=>r.Position),[0n,0n,10n,0n,0n,10n]);
  assert(book.fields[0].references.includes('data_length'));
  const start={mode:'fields',revision,from:height,to:height,book:book.config,columns:book.columns,expected:book.data.fingerprint};
  async function calculate(){
    await request('scan:start',start);
    await request('scan:block',{header,parts:structuredClone(parts),revision,selected});
    const result=await request('scan:finish',{revision});
    assert.equal(result.tables.witnesses,6);
    return request('scan:snapshot',{revision});
  }
  const bytes=await calculate();
  assert.deepEqual(await calculate(),bytes);
  const table=JSON.parse(new TextDecoder().decode(bytes)).tables.witnesses;
  assert.equal(table.layout,'columns');
  assert.deepEqual(table.parents.map(p=>p.start),[0,3]);
  for(const key of ['occurrence','transaction_ordinal','input_index','item_index','Parent','First'])
    assert.deepEqual(table.fields[key],rows.map(r=>r[key]));
  assert.deepEqual(table.fields.Sequence,rows.map(r=>({$integer:String(r.Sequence)})));
  await assert.rejects(request('scan:start',{...start,book:{...book.config,child:{...recipe,count:'0'}}}),/Recipe changed/);
  for(const count of ['-1','4097','null','true','occurrence','bad_key'])
    await assert.rejects(request('childPreview',{columns,recipe:{...recipe,count},rows:preview.slice(0,1)}),/Child count|Unknown field/);
  const large={...preview[0],data:{...preview[0].data,data:'ab'.repeat(120000)}};
  const many=await request('childPreview',{columns,recipe:{...recipe,count:'110'},rows:[large]});
  assert.equal(many.rows.length,110);
  assert(!Object.hasOwn(many.rows[109],'data'));
  assert.equal(many.rows[109].Sequence,109n);
  await assert.rejects(request('childPreview',{columns,recipe:{...recipe,count:'null'},rows:[large]}),/unavailable/);
  await assert.rejects(request('childPreview',{columns,recipe:{...recipe,fields:['output_index = 1']},rows:[]}),/conflicting/);
  for(const count of ['0','null']){
    const b=GatewayExpressions.childBook({...recipe,count},columns,book.config.external);
    await request('scan:start',{...start,book:b.config,expected:b.data.fingerprint});
    const step=request('scan:block',{header,parts:structuredClone(parts),revision,selected});
    if(count==='null')await assert.rejects(step,/unavailable/);
    else{
      await step;
      await request('scan:finish',{revision});
      const saved=JSON.parse(new TextDecoder().decode(await request('scan:snapshot',{revision})));
      assert.deepEqual(saved.tables.witnesses.fields.Sequence,[]);
    }
  }
  const projected={...recipe,fields:['A = parent_tx.tx_index','B = A + item_index','C = B + occurrence','Unused = 1 / 0'],project:['C']};
  const view=GatewayExpressions.childBook(projected,columns,book.config.external);
  assert.deepEqual(view.data.recipe.child,projected);
  assert.deepEqual(view.fields.map(f=>f.name),['C']);
  for(const key of ['parent_tx.tx_index','item_index','data_length'])assert(view.fields[0].references.includes(key));
  assert.equal(view.config.formulas.length,3);
  const one=await request('childPreview',{columns,recipe:projected,rows:[{...large,refs:{'parent_tx.tx_index':7}}]});
  assert.equal(one.rows[1].C,8n);
  assert(!Object.hasOwn(one.rows[1],'A'));
  await request('scan:start',{...start,book:view.config,expected:view.data.fingerprint});
  await request('scan:block',{header,parts:structuredClone(parts),revision,selected});
  await request('scan:finish',{revision});
  const result=JSON.parse(new TextDecoder().decode(await request('scan:snapshot',{revision})));
  assert.deepEqual(Object.keys(result.tables.witnesses.fields).sort(),['C','input_index','item_index','occurrence','transaction_ordinal']);
  assert.deepEqual(result.tables.witnesses.fields.C.map(c=>c.$integer),['0','1','0','1','2','1']);
  for(const project of [[],['C','C'],['missing'],null])
    assert.throws(()=>GatewayExpressions.childBook({...projected,project},columns,book.config.external),/projection/);
  for(const change of [{project:['B']},{fields:[...projected.fields,'New field = 0']}])
    assert.notEqual(GatewayExpressions.childBook({...projected,...change},columns,book.config.external).data.fingerprint,view.data.fingerprint);
  const offset=await request('childPreview',{recipe,columns,rows:preview.slice(0,1),transactionOrdinal:5});
  assert.equal(offset.rows[1].Sequence,6n);
  console.log('Child Table worker preview, bounded expansion, replay, columnar snapshot and transaction ordinals passed.');
}
main().catch(e=>{console.error(e);process.exitCode=1;});
