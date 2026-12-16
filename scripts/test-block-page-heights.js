'use strict';
const assert=require('node:assert/strict');
global.window={};
require('../ui/shell/bitcoin-sheet.js');
const {pageCaption}=window.GatewayBitcoinSheet;
const rows=(from,n=30)=>Array.from({length:n},(_,i)=>({height:from+i}));
function label(data,start=0,total=62001,sort='height',order='asc',query={}){
 const {name,summary}=pageCaption('blocks',data,start,total,sort,order,query);
 return name+' '+summary;
}
assert.equal(label(rows(0)),'Blocks 0–29 · 62,001 total');
assert.equal(label(rows(30),30),'Blocks 30–59 · 62,001 total');
assert.equal(label(rows(62000,1),62000),'Block 62,000 · 62,001 total');
assert.equal(label(rows(10,3),0,3,'height','asc',{from:'10',to:'12'}),'Blocks 10–12 · 3 total');
assert.equal(label(rows(1),0,30,'height','asc',{'eq.version':'1'}),'Rows 1–30 of 30');
assert.equal(label(rows(30).reverse(),30,60,'height','desc'),'Rows 31–60 of 60');
assert.equal(label(rows(0),0,100,'length'),'Rows 1–30 of 100');
assert.equal(label([{height:1},{height:8}],0,2),'Rows 1–2 of 2');
assert.equal(label([],0,0),'Blocks No matches');
assert.deepEqual(pageCaption('transactions',rows(0,1),0,1,'tx_index','asc',{}),{name:'Transactions',summary:'1–1 of 1'});
console.log('PASS block heights 0–29, 30–59, last page, range, filters, sorts, gaps, empty and nested rows');
