'use strict';
// node scripts/test-table-track-layer-draw.js
// Exercise the production painter against an in-memory canvas recording.
const assert=require('node:assert/strict');
global.window=global;
require('../ui/shell/index-timeline.js');
require('../ui/shell/table-track-ranges.js');
require('../ui/shell/table-timeline.js');
const {draw}=GatewayTableTrackRanges;
const r=(from,to)=>({from,to});
const header={id:'source.header',name:'Headers',color:'#c6ccd8',ranges:[r(0,199)]};
const raw={id:'source.block',name:'Raw blocks',color:'#4499dd',ranges:[r(0,169)],armed:true};
const tx={id:'blocks.transaction_count',name:'TX count',color:'#ff9646',ranges:[r(0,149)]};
const field={id:'witnesses.data',name:'Witness data',color:'#995bf4',ranges:[r(0,39),r(42,99)],armed:true};
const layers=[header,raw,tx,field];
const build=rows=>GatewayTableTimeline.layerSummary(rows.map(l=>({...l,coverage:l.ranges.map(
  ({from,to})=>({start_height:from,end_height:to}))})));
const summary=build([field,raw,tx,header]);
assert.deepEqual(summary.layers.map(l=>l.id),layers.map(l=>l.id));
assert.deepEqual(summary.completed,field.ranges);
assert.deepEqual(build([header,tx]).completed,[]);
assert.deepEqual(build([header,raw,{...field,ranges:[]}]).completed,[]);
assert.deepEqual(build([raw,{...field,ranges:[r(122,200),r(0,4)]}]).completed,[r(0,4),r(122,169)]);
assert.deepEqual(build([field,{...tx,armed:true,ranges:[r(0,1),r(3,45)]},header]).completed,
  [r(0,1),r(3,39),r(42,45)]);
const group={name:'Blocks',group:true,layers,completed:field.ranges,partial:[r(40,41),r(100,199)],
  coverage:field.ranges.map(({from,to})=>({start_height:from,end_height:to}))};
function render(d,{view=r(0,219),width=220,dpr=1,block=null,healthy=true,selection}={}){
  const rects=[],labels={},outlines=[];
  const ctx={
    scale(){},setLineDash(){},strokeRect(...bounds){outlines.push(bounds);},
    fillRect(x,y,w,h){rects.push({x,y,w,h,color:this.fillStyle,alpha:this.globalAlpha});}
  };
  const canvas={
    ownerDocument:{documentElement:{dataset:{theme:'dark'}}},dataset:{},
    getBoundingClientRect:()=>({width,height:15}),getContext:()=>ctx,
    setAttribute:(k,v)=>{labels[k]=v;},removeAttribute:k=>{delete canvas[k];}
  };
  window.devicePixelRatio=dpr;
  draw(canvas,d,{view,block,healthy,tip:view.to,marks:selection});
  const at=(x,y)=>rects.filter(t=>t.x<=x&&x<t.x+t.w&&t.y<=y&&y<t.y+t.h).map(t=>t.color);
  return {at,rects,labels,canvas,outlines};
}
const paint=render(group);
const green='#5ed694';
for(let i=0;i<220;i++){
  const present=l=>l.ranges.some(s=>s.from<=i&&i<=s.to);
  const front=layers.findLast(present);
  // A shorter field covers longer layers without blending their colours.
  assert.deepEqual(paint.at(i+.5,5),front?[front.color]:[],'Top at '+i);
  assert.deepEqual(paint.at(i+.5,13),layers.filter(l=>l.armed).every(present)?[green]:[],'Completion at '+i);
}
assert.equal(paint.canvas.title,undefined,'Leave pointer details to the layer tooltip');
assert.match(paint.labels['aria-label'],/Witness data, TX count, Raw blocks, Headers/);
assert.match(paint.labels['aria-label'],/All armed tracks complete · 0–39, 42–99/);
assert.deepEqual(JSON.parse(paint.canvas.dataset.completed),field.ranges);
const clipped=render(group,{view:r(39,42),width:100,dpr:1.5});
assert.deepEqual(clipped.at(1,5),[field.color]);
assert.deepEqual(clipped.at(30,5),[tx.color]);
assert.deepEqual(clipped.at(70,13),[]);
assert.deepEqual(clipped.at(99,13),[green]);
const local=render(group,{block:{kind:'transaction',height:41},view:r(0,0)});
assert.deepEqual(local.at(219,5),[tx.color]);
assert.deepEqual(local.at(219,13),[]);
assert.equal(local.canvas.dataset.containingHeight,'41');
assert.equal(local.canvas.dataset.completed,'[]');
assert.match(local.labels['aria-label'],/Armed tracks incomplete/);
// A one-block hole must interrupt the completion stripe even at extreme zoom.
const full=[r(0,999999)],gap=[r(0,499999),r(500001,999999)];
const sparse=render({...group,layers:[{...raw,ranges:full},{...field,ranges:gap}],completed:gap},
  {view:full[0],width:100});
assert.deepEqual(sparse.at(50.5,2),[field.color]);
assert.deepEqual(sparse.at(50.5,5),[raw.color]);
assert.deepEqual(sparse.at(50.5,13),[]);
assert.deepEqual(sparse.at(49.5,13),[green]);
assert.deepEqual(sparse.at(51.5,13),[green]);
assert(sparse.rects.length<12,'Coalesce adjacent pixels');
const none=render({...group,layers:[header],completed:[]});
assert.deepEqual(none.at(0,5),[header.color]);
assert.deepEqual(none.at(0,13),[]);
assert.doesNotMatch(none.labels['aria-label'],/all armed/i);
const sources=render({...group,layers:[header],completed:[],coverage:[],partial:[]},
  {block:{kind:'block',height:5}});
assert.match(sources.labels['aria-label'],/Containing block 5 · Layers in view · Headers/);
assert.doesNotMatch(sources.labels['aria-label'],/no verified range/i);
// A field keeps its own colour, including the single containing-block view.
const single={name:field.name,color:field.color,coverage:group.coverage,pending:[r(40,41)]};
for(const block of [null,{kind:'output',height:0}]){
  const lane=render(single,{block});
  assert.deepEqual(lane.at(.5,5),[field.color]);
  assert(lane.canvas.title.includes(field.name));
  assert.equal(lane.canvas.dataset.completed,undefined);
}
assert.deepEqual(render(single).at(40.5,5),['#4a626b'],'Pending is not verified');
const requested=render({...group,armed:true,local:r(5,10)},{healthy:false});
assert.deepEqual(JSON.parse(requested.canvas.dataset.requested),r(5,10));
// A required origin describes a dependency. It does not request a scan.
const coin={name:'UTXO Set',historyFrom:0,armed:false,coverage:[]};
const selection={valid:true,in:168,out:170};
// The default is a real Play range. A mark is optional.
const defaultSelection={valid:true,in:null,out:null};
for(const track of [single,coin]){
  const armed={...track,armed:true};
  for(const marks of [undefined,defaultSelection]){
    const preview=render(armed,{selection:marks});
    assert.equal(preview.outlines.length,1,track.name+' should preview the default range when armed');
    assert.deepEqual(JSON.parse(preview.canvas.dataset.requested),r(0,219));
    assert.equal(render({...track,armed:false},{selection:marks}).outlines.length,0);
  }
  assert.equal(render(armed,{selection:{valid:false}}).outlines.length,0);
  assert.deepEqual(JSON.parse(render({...armed,live:true},{selection}).canvas.dataset.requested),
    r(track.historyFrom??168,219),'Live follows beyond a global Out');
  assert.deepEqual(JSON.parse(render({...armed,live:true,local:r(0,100)},{selection}).canvas.dataset.requested),
    r(0,100),'A local Through still caps Live');
}
assert.deepEqual(JSON.parse(render({...single,armed:true,keep:12,live:true},{selection:defaultSelection}).canvas.dataset.requested),r(208,219));
assert.equal(render({...single,armed:true,mixed:true},{selection:defaultSelection}).outlines.length,0);
for(const local of [null,r(0,42)]){
  const idle=render({...coin,local},{selection});
  assert.equal(idle.canvas.dataset.requested,undefined,'idle UTXO should have no requested range');
  assert.equal(idle.outlines.length,0);
  assert.doesNotMatch(idle.labels['aria-label'],/Required history|Indexing/);
  const active=render({...coin,armed:true,local},{selection});
  assert.equal(active.outlines.length,1);
  assert.deepEqual(JSON.parse(active.canvas.dataset.requested),r(0,local?.to??170));
}
assert.equal(render(coin).outlines.length,0);
assert.deepEqual(JSON.parse(render({...coin,armed:true}).canvas.dataset.requested),r(0,219));
assert.deepEqual(JSON.parse(render({...coin,running:r(5,10)}).canvas.dataset.requested),r(5,10));
assert.equal(render({...coin,historyFrom:12}).outlines.length,0);
assert.deepEqual(JSON.parse(render({...single,local:r(2,2)}).canvas.dataset.requested),r(2,2));
const savedCoin=render({...coin,coverage:[{start_height:0,end_height:170}]});
assert.equal(savedCoin.outlines.length,0);
assert.deepEqual(JSON.parse(savedCoin.canvas.dataset.coverage),[r(0,170)]);
assert(requested.rects.every(item=>item.alpha<=.45));
// Four cells have three internal boundaries, independent of the first
// visible height. Keep marks, the completion stripe and data spans intact.
const marks=p=>p.rects.filter(item=>item.color==='#f0f6ff45');
for(const dpr of [1,1.25,1.5,2]){
  for(const d of [group,single,{name:'Empty',coverage:[]}]){
    const lane=render(d,{view:r(40,43),width:103,dpr});
    const lines=marks(lane);
    assert.equal(lines.length,3);
    lines.forEach(({x,w,h},i)=>{
      assert(Math.abs((x+w/2)*dpr-(i+1)*lane.canvas.width/4)<=.50001);
      assert.equal(Math.round(x*dpr),x*dpr);
      if(d===group)assert(h<=11);
    });
    assert.equal(lane.canvas.dataset.axis,'blocks');
    assert.deepEqual(JSON.parse(lane.canvas.dataset.coverage),d.coverage.map(s=>r(s.start_height,s.end_height)));
  }
}
assert.equal(marks(render(group,{view:r(0,999999)})).length,0);
assert.equal(marks(render(group,{view:r(12,12)})).length,0);
assert.equal(marks(render(group,{view:r(1,10),width:79})).length,0);
assert.equal(marks(render(group,{view:r(1,10),width:80})).length,9);
const focused=render(single,{block:{kind:'block',height:40},view:r(0,1)});
assert.equal(marks(focused).length,1);
assert.equal(focused.canvas.dataset.axis,'transactions');
assert.equal(focused.canvas.dataset.coverage,'[]');
assert.equal(focused.canvas.dataset.containingHeight,'40');
assert.equal(focused.canvas.dataset.local,'false');
assert.equal(marks(render(single,{block:{kind:'transaction',height:40},view:r(0,1)})).length,0);
console.log('PASS Timeline layer colours, gaps, clipping, completion and focused views');
