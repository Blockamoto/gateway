'use strict';
// Run without a server, external packages or a local browser profile.
const assert=require('node:assert/strict');
const saved=new Map();
global.window={
  localStorage:{
    getItem:k=>saved.get(k),setItem:(k,v)=>saved.set(k,v),removeItem:k=>saved.delete(k)
  },
  GatewayBitcoinFormulas:{includes:()=>false,find:()=>null}
};
for(const name of ['bitcoin-sheet','table-columns','table-timeline','table-index-definitions'])require('../ui/shell/'+name+'.js');
const {GatewayBitcoinSheet:sheet,GatewayTableColumns:cols,GatewayTableTimeline:timeline,GatewayTableIndexDefinitions:tabs}=window;
const prefix='gateway.table.columns.v1.';
saved.set(prefix+'outputs','{');
saved.set(prefix+'headers',JSON.stringify({order:['version','header_id','version',null],hidden:['header_id']}));
const hidden=cols.hydrate(sheet.defaults());
for(const [scope,keys] of Object.entries(sheet.grids)){
  assert.equal(cols.fields(scope,keys,hidden)[0],keys[0]);
  cols.setField(hidden,scope,keys[0],true);
  assert.equal(hidden.has(cols.track(scope,keys[0])),scope==='headers');
  if(scope==='headers')cols.setField(hidden,scope,keys[0],false);
}
const source=Object.freeze(['output_index','value_sats','script_pubkey','formula:Double','length']);
const calculated=Object.freeze({scope:'outputs',name:'Double',source:'2 * value_sats'});
const fields=Object.freeze([calculated]),book={fields,fingerprint:'untouched',hidden};
const track='custom:outputs:double';
const model=tabs.create({hidden,read:()=>({engine:{fields},book:{indexes:[{name:'Double',track,enabled:true}]}})});
const catalogue=()=>timeline.catalogue(book).filter(f=>f.scope==='outputs').map(f=>f.id);
const before=catalogue();
const visible=()=>cols.fields('outputs',source,hidden);
assert.deepEqual(visible(),source.slice(0,-1));
cols.move('outputs',source,'formula:Double','value_sats',['output_index']);
assert.deepEqual(visible(),['output_index','formula:Double','value_sats','script_pubkey']);
assert.deepEqual(catalogue(),before); // Moving a sheet column must not move that Timeline track.
cols.setField(hidden,'outputs','formula:Double',true);
assert(!catalogue().includes(track));
assert(model.list()[0].hidden);
assert.equal(model.list()[0].automatic,true);
assert.deepEqual(visible(),['output_index','value_sats','script_pubkey']);
cols.setField(hidden,'outputs','script_pubkey',true);
cols.setField(hidden,'outputs','length',false);
assert.deepEqual(visible(),['output_index','value_sats','length']);
assert.deepEqual(cols.fields('outputs',source),visible()); // No mounted grid needed to export.
assert.deepEqual(cols.fields('outputs',source,[...hidden]),visible());
assert.deepEqual(cols.hydrate(sheet.defaults()),hidden);
cols.preset(hidden,false);
assert.deepEqual(visible(),['output_index','value_sats','script_pubkey','length']);
cols.preset(hidden,true);
assert.deepEqual(hidden,sheet.defaults());
assert.deepEqual(visible(),['output_index','formula:Double','value_sats','script_pubkey']);
assert.deepEqual(catalogue(),before);
assert.equal(model.list()[0].hidden,false);
assert.equal(book.fingerprint,'untouched');
assert.equal(cols.track('headers','version'),'blocks.version');
assert.equal(cols.track('transactions','version'),'transactions.version');
const group='secondary:outputs.value_sats';
cols.move(group,['inspect','value','height','tx_index'],'height','value',['inspect']);
cols.move(group,['inspect','value','tx_index'],'tx_index','value',['inspect']);
assert.deepEqual(cols.visible(group,['value','height','tx_index']),['height','tx_index','value']);
assert.deepEqual(cols.visible('secondary:another',['value','height','tx_index']),['value','height','tx_index']);
window.localStorage.setItem=()=>{throw Error('No quota');};
cols.move('headers',sheet.grids.headers,'timestamp','version',[]);
assert.equal(cols.fields('headers',sheet.grids.headers,hidden)[0],'timestamp');
console.log('Table columns passed. Per-level order, hidden columns, formulas, export, Timeline and independent tabs.');
