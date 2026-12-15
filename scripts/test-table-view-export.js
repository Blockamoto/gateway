'use strict';
// Visibility and ordering are view settings. Tests use the same keys as the
// hierarchy, the saved calculation results and the secondary results grid.
const assert=require('node:assert/strict');
global.window=global;
const store=new Map();
global.localStorage={getItem:k=>store.get(k),setItem:(k,v)=>store.set(k,v),removeItem:k=>store.delete(k)};
for(const name of ['bitcoin-sheet','table-columns','table-export','table-download','table-result-view'])
  require('../ui/shell/'+name+'.js');
const tools=GatewayTableColumns,project=GatewayTableDownload.columns,view=GatewayTableResultView;
function settings(scope,order,hidden){
  localStorage.setItem('gateway.table.columns.v1.'+scope,JSON.stringify({order,hidden}));
}
async function run(){
  const book={hidden:['outputs.length','custom:outputs:tax','blocks.block_hash','transactions.txid'],
    fields:[{scope:'outputs',name:'Tax',source:'Tax = 2'},{scope:'outputs',name:'Rate',source:'Rate = 1'}]};
  const before=JSON.stringify(book),names=['txid','height','output_index','block_hash','value_sats','tx_index','script_pubkey','length'];
  const moved=['height','tx_index','output_index','script_pubkey','value_sats'];
  tools.move('outputs',['output_index','value_sats','script_pubkey'],'script_pubkey','value_sats',['output_index']);
  assert.deepEqual(project('outputs',names,book),moved);
  assert.deepEqual(project('outputs',[...names,'Rate','Tax'],book,'fields'),[...moved,'Rate']);
  assert.equal(JSON.stringify(book),before);
  settings('calculation:state:live',['height','value_sats','output_index'],['tx_index']);
  assert.deepEqual(project('live',['output_index','height','tx_index','value_sats'],{},'state'),
    ['height','value_sats','output_index']);

  settings('secondary:amounts',['height','value','tx_index'],['txid','block_hash','output_index']);
  const match=(i,value)=>({key:{kind:'integer',value},part:0,row:i,location:{
    height:170,tx_index:1,output_index:i,txid:'abcd',block_hash:'0123'}});
  const rows=[match(1,'4000000000'),match(0,'1000000000')];
  const data={rows,source:{kind:'segments',id:'a',revision:'one'},query:'source-query',
    field:'value_sats',table:'outputs',total:2,missing:0,from:0,to:170,coverage:[{from:0,to:170}]};
  const page={...data,rows:rows.slice(0,1),next:'more'};
  const out=(full,format='json')=>view.file(page,full,'secondary:amounts',view.keys(page.rows,false),format,{reverse:true});
  const json=JSON.parse(await out(data).blob.text());
  assert.deepEqual(json.metadata.columns,['height','value','tx_index']);
  assert.deepEqual(json.rows.map(r=>Object.values(r)),[[170,'4000000000',1],[170,'1000000000',1]]);
  assert.equal(await out(data,'csv').blob.text(),'height,value,tx_index\r\n170,4000000000,1\r\n170,1000000000,1\r\n');
  for(const change of [{total:1},{rows:page.rows},{query:'different'},{next:'more'},
    {source:{...data.source,revision:'stale'}},{coverage:[{from:0,to:100}]}])
    assert.throws(()=>out({...data,...change}),/changed/);
  assert.equal(view.cell({key:{kind:'boolean',value:'false'}},'value'),false);
  assert.equal(view.cell({key:{kind:'text',value:'0001'}},'value'),'0001');
  assert.equal(view.cell({location:{}},'input_index'),null);
  console.log('Table export views passed · hidden custom fields, independent layouts, all matches and stale refusal');
}
run().catch(e=>{console.error(e);process.exitCode=1;});
