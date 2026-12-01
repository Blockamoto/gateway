(function(global){
  'use strict';
  const clone=v=>JSON.parse(JSON.stringify(v)),validID=v=>/^[a-z0-9][a-z0-9_-]{0,63}$/.test(v||'');
  const transactionFields=['txid','ref','block_hash','height','tx_index'];
  const outputFields=['ref','txid','block_hash','height','tx_index','vout','value_sats','script'];
  const types={txid:'text',ref:'text',block_hash:'text',height:'uint',tx_index:'uint',vout:'uint',value_sats:'uint',script:'bytes'};
  function starter(kind='program'){
    if(kind==='program'){
      const P=global.GatewayRecipeFlowProgram;if(!P)throw Error('The event program editor is unavailable.');
      const d=starter('both');delete d.flow;d.source='bitcoin.events';d.id='my-event-program';d.name='My event program';
      return P.compile(d,P.fromDefinition(d));
    }
    if(kind==='ord-inventory'&&global.GatewayOrdFlow){const d=global.GatewayOrdFlow.inventoryDefinition();d.id='my-ord-inventory';return global.GatewayRecipeFlowProgram.compile(d,global.GatewayRecipeFlowProgram.fromDefinition(d));}
    if(kind==='ord-metadata'&&global.GatewayOrdPropertiesFlow){const d=global.GatewayOrdPropertiesFlow.metadataDefinition();d.id='my-ord-metadata';return d;}
    if(kind==='ord-properties'&&global.GatewayOrdPropertiesFlow){const d=global.GatewayOrdPropertiesFlow.definition();d.id='my-ord-properties';return d;}
    if(kind==='ord'&&global.GatewayOrdFlow){const d=clone(global.GatewayOrdFlow.definition);d.id='my-ord-reveals';return global.GatewayRecipeFlowProgram.compile(d,global.GatewayRecipeFlowProgram.fromDefinition(d));}
    if(kind.startsWith('core-')&&global.GatewayRecipeFlowStarters){const d=clone(global.GatewayRecipeFlowStarters[kind.slice(5)]);d.id='my-'+d.id;return global.GatewayRecipeFlowProgram.compile(d,global.GatewayRecipeFlowProgram.fromDefinition(d));}
    const ordered=kind!=='transaction',flow={version:1,nodes:[{id:'source',kind:'source',source:ordered?'bitcoin.ordered':'bitcoin.transaction',x:35,y:75}],edges:[]};
    let upstream='source';if(ordered){flow.nodes.push({id:'outputs',kind:'outputs',x:295,y:75});flow.edges.push({from:upstream,to:'outputs'});upstream='outputs';}
    const fields=ordered?kind==='values'?['ref','block_hash','value_sats']:kind==='scripts'?['ref','block_hash','script']:['ref','block_hash','value_sats','script']:transactionFields;
    flow.nodes.push({id:'fields',kind:'project',fields:[...fields],x:ordered?555:295,y:75},{id:'retain',kind:'retain',table:ordered?'outputs':'transactions',key:ordered?'ref':'txid',enabled:true,x:ordered?815:555,y:75});
    flow.edges.push({from:upstream,to:'fields'},{from:'fields',to:'retain'});
    return compile({id:ordered?'my-output-flow':'my-tx-flow',name:ordered?'My output flow':'My transaction flow',origin:0},flow);
  }
  function analyze(flow){
    if(!flow||flow.version!==1||!Array.isArray(flow.nodes)||!flow.nodes.length||flow.nodes.length>64||!Array.isArray(flow.edges)||flow.edges.length>128)throw Error('Flow version 1 supports 1–64 nodes.');
    const nodes=new Map(),parents=new Map();let source='';
    for(const n of flow.nodes){if(!validID(n.id)||nodes.has(n.id)||!Number.isSafeInteger(n.x)||!Number.isSafeInteger(n.y)||Math.abs(n.x)>coordinateLimit||Math.abs(n.y)>coordinateLimit)throw Error('Invalid node identity or position.');if(!['source','outputs','project','retain'].includes(n.kind))throw Error('Unsupported flow operation: '+n.kind);if(n.kind==='source'){if(source||!['bitcoin.transaction','bitcoin.ordered'].includes(n.source))throw Error('Choose exactly one supported Bitcoin source.');source=n.source;}nodes.set(n.id,n);}
    if(!source)throw Error('Add a Bitcoin source.');
    for(const e of flow.edges){if(!nodes.has(e.from)||!nodes.has(e.to)||parents.has(e.to)||e.from===e.to||nodes.get(e.to).kind==='source'||nodes.get(e.from).kind==='retain')throw Error('Invalid or duplicate connection.');parents.set(e.to,e.from);}
    for(const n of flow.nodes){const seen=new Set();for(let at=n.id;at;at=parents.get(at)){if(seen.has(at))throw Error('Connection cycle. State requires a supported state contract.');seen.add(at);}}
    const cache=new Map();function stream(id){if(cache.has(id))return cache.get(id);const n=nodes.get(id);let value;if(n.kind==='source')value=source==='bitcoin.transaction'?{kind:'transactions',fields:transactionFields}:{kind:'events',fields:[]};else{if(!parents.has(id))throw Error('Connect the input of '+id+'.');value={...stream(parents.get(id))};if(n.kind==='outputs'){if(value.kind!=='events')throw Error('Outputs requires Bitcoin transaction events.');value={kind:'outputs',fields:outputFields};}else if(n.kind==='project'){if(!Array.isArray(n.fields)||!n.fields.length||n.fields.length>32||new Set(n.fields).size!==n.fields.length||n.fields.some(f=>!value.fields.includes(f)))throw Error('Select available fields for '+id+'.');value.fields=n.fields;}else if(!value.fields.length)throw Error('Retain typed rows, not unselected events.');}cache.set(id,value);return value;}
    return {source,nodes,parents,stream};
  }
  function compile(identity,flow){
    const a=analyze(flow),origin=Number(identity.origin);if(!validID(identity.id)||!String(identity.name||'').trim()||!Number.isSafeInteger(origin)||origin<0)throw Error('Choose an ID, name and non-negative origin.');
    const d={format:'gateway-recipe',version:1,id:identity.id,name:identity.name,source:a.source,origin,history:'sparse',dependencies:[],tables:[]},steps=[],emits=[];
    for(const n of flow.nodes){if(n.kind!=='retain'||!n.enabled)continue;if(!validID(n.table)||!['ref',...(a.source==='bitcoin.transaction'?['txid']:[])].includes(n.key))throw Error('Choose a distinct table name and a supported key.');if(d.tables.some(t=>t.name===n.table))throw Error('Selected outputs need distinct table names.');const s=a.stream(n.id);if(!s.fields.includes(n.key))throw Error('Include key '+n.key+' in the selected fields.');d.tables.push({name:n.table,key:n.key});
      if(a.source==='bitcoin.transaction'){steps.push({op:'write',table:n.table,row:Object.fromEntries(s.fields.map(f=>[f,{field:[f]}]))});}
      else {const row=Object.fromEntries(s.fields.map(f=>[f,f==='ref'?{call:'output_ref',args:['height','tx_index','vout'].map(field=>({field}))}:{field:{block_hash:'block',value_sats:'value'}[f]||f}]));emits.push({op:'emit',table:n.table,key:row[n.key],expr:{object:row}});}
    }
    if(!d.tables.length)throw Error('Select and connect at least one retained output.');
    if(a.source==='bitcoin.transaction')d.steps=steps;else{d.storage='rows.json.v1';d.ordered={steps:[{op:'for_events',body:[{op:'if',expr:{call:'eq',args:[{field:'kind'},{literal:{kind:'text',text:'output'}}]},body:emits}]}]};}
    d.flow=clone(flow);return d;
  }
  function canonical(value){if(Array.isArray(value))return value.map(canonical);if(value&&typeof value==='object')return Object.fromEntries(Object.keys(value).sort().filter(k=>value[k]!==undefined).map(k=>[k,canonical(value[k])]));return value;}
  function same(a,b){return JSON.stringify(canonical(a))===JSON.stringify(canonical(b));}
  function fromDefinition(d){
    if(!d||typeof d!=='object')return null;
    if(d.flow){try{const expected=compile(d,d.flow),actual=clone(d);if(!actual.dependencies)actual.dependencies=[];if(same(expected,actual))return clone(d.flow);}catch{}return null;}
    // Lossless adoption of the native locator document. More complex existing
    // recipes remain in their current guided/JSON editors, never flattened.
    if(d.source==='bitcoin.transaction'&&d.history==='sparse'&&!(d.dependencies||[]).length&&!(d.exports||[]).length&&Array.isArray(d.steps)&&d.steps.length===d.tables?.length){
      const g={version:1,nodes:[{id:'source',kind:'source',source:d.source,x:35,y:75}],edges:[]};
      for(let i=0;i<d.steps.length;i++){const s=d.steps[i],t=d.tables[i];if(s.op!=='write'||s.table!==t.name||t.on_conflict||!s.row)return null;const fields=Object.keys(s.row);if(fields.some(f=>!transactionFields.includes(f)||!same(s.row[f],{field:[f]})))return null;g.nodes.push({id:'fields-'+i,kind:'project',fields,x:295,y:75+i*200},{id:'retain-'+i,kind:'retain',table:t.name,key:t.key,enabled:true,x:555,y:75+i*200});g.edges.push({from:'source',to:'fields-'+i},{from:'fields-'+i,to:'retain-'+i});}
      try{const expected=compile(d,g);delete expected.flow;const actual=clone(d);if(!actual.dependencies)actual.dependencies=[];if(same(expected,actual))return g;}catch{}
    }return null;
  }
  // Signed graph coordinates retain whole-pixel precision within browser layout limits.
  // The viewport is unbounded by the graph origin; this is only a serialization guard.
  const coordinateLimit=10000000,coordinate=n=>Math.max(-coordinateLimit,Math.min(coordinateLimit,Math.round(n)));
  let wireSerial=0;
  const connectionKey=e=>JSON.stringify([e.from,e.from_port||'output',e.to,e.to_port||'input']);
  const connectionKind=e=>e.from_port==='declare'?'declaration':['entry','next','body','else'].includes(e.from_port)?'control':e.from_port==='table'?'table':'value';
  const connectionName=e=>e.from+'.'+(e.from_port||'output')+' → '+e.to+'.'+(e.to_port||'input');
  const connectionMeaning={control:'Execution order: the next instruction or a nested branch.',declaration:'Declaration: registers a table, output or binding at the source; it is not execution order.',value:'Value: supplies data to an expression or passes projected rows.',table:'Table reference: names the declared table used by an operation.'};
  function roundedWire(points,radius=5){
    const p=points.filter((v,i)=>!i||v.x!==points[i-1].x||v.y!==points[i-1].y);if(!p.length)return '';
    let d='M'+p[0].x+' '+p[0].y;
    for(let i=1;i<p.length-1;i++){const a=p[i-1],b=p[i],c=p[i+1],ab=Math.hypot(b.x-a.x,b.y-a.y),bc=Math.hypot(c.x-b.x,c.y-b.y),r=Math.min(radius,ab/2,bc/2);if(!r)continue;const before={x:b.x+(a.x-b.x)*r/ab,y:b.y+(a.y-b.y)*r/ab},after={x:b.x+(c.x-b.x)*r/bc,y:b.y+(c.y-b.y)*r/bc};d+=' L'+before.x+' '+before.y+' Q'+b.x+' '+b.y+' '+after.x+' '+after.y;}
    if(p.length>1)d+=' L'+p.at(-1).x+' '+p.at(-1).y;return d;
  }
  const wireClearance=14,wireLane=16,wireRouteCache=new Map();
  function wirePoints(points){
    const clean=[];
    for(const p of points){
      if(clean.length&&p.x===clean.at(-1).x&&p.y===clean.at(-1).y)continue;
      while(clean.length>1){
        const a=clean.at(-2),b=clean.at(-1);
        const vertical=a.x===b.x&&b.x===p.x&&(b.y-a.y)*(p.y-b.y)>=0;
        const horizontal=a.y===b.y&&b.y===p.y&&(b.x-a.x)*(p.x-b.x)>=0;
        if(vertical||horizontal)clean.pop();else break;
      }
      clean.push(p);
    }
    return clean;
  }
  function wireIntersection(p,q,u,v){
    const vertical=p.x===q.x,other=u.x===v.x;
    if(vertical===other)return null;
    const x=vertical?p.x:u.x,y=vertical?u.y:p.y;
    const within=(n,a,b)=>n>Math.min(a,b)&&n<Math.max(a,b);
    return within(x,vertical?u.x:p.x,vertical?v.x:q.x)&&
      within(y,vertical?p.y:u.y,vertical?q.y:v.y)?{x,y}:null;
  }
  const wireDistance=(a,b)=>Math.abs(a.x-b.x)+Math.abs(a.y-b.y);
  function safeWireCrossing(at,p,q,u,v,a,b,c,d){return [p,q,u,v].every(end=>wireDistance(at,end)>=18)&&[a,b,c,d].every(pin=>wireDistance(at,pin)>=28);}
  function routeWirePoints(a,b,obstacles,edge,index,bounds,used=[],fan={from:0,to:0}){
    if(![a.x,a.y,b.x,b.y,bounds.top,bounds.bottom].every(Number.isFinite))return [];
    const candidates=[],outer=24+index*wireLane;
    const near=obstacles.slice()
      .sort((p,q)=>Math.abs(p.y-(a.y+b.y)/2)-Math.abs(q.y-(a.y+b.y)/2))
      .slice(0,24);
    const laneYs=used.flatMap(points=>points.slice(1).flatMap((p,i)=>p.y===points[i].y?[p.y-wireLane,p.y+wireLane]:[]));
    const ys=[...new Set([(a.y+b.y)/2,bounds.top-outer,bounds.bottom+outer,...near.flatMap(r=>[r.y-wireClearance,r.y+r.height+wireClearance]),...laneYs.slice(-48)])];
    for(const shoulder of [18,8]){
      const start={x:a.x+shoulder+(fan.fromLane||0)*wireLane,y:a.y+fan.from},end={x:b.x-shoulder-(fan.toLane||0)*wireLane,y:b.y+fan.to};
      const prefix=[a,{x:a.x+6,y:a.y},{x:a.x+6,y:start.y},start],suffix=[end,{x:b.x-6,y:end.y},{x:b.x-6,y:b.y},b];
      const add=middle=>candidates.push(wirePoints([...prefix,...middle,...suffix]));
      if(end.x>=start.x){
        for(const x of [start.x,(start.x+end.x)/2,end.x])add([{x,y:start.y},{x,y:end.y}]);
      }else if(b.x-a.x>=12){
        candidates.push(wirePoints([a,{x:a.x+6,y:a.y},{x:a.x+6,y:start.y},{x:b.x-6,y:start.y},{x:b.x-6,y:b.y},b]));
      }
      for(const y of ys)add([{x:start.x,y},{x:end.x,y}]);
    }
    function intersects(p,q,r,pad){
      const left=r.x-pad,right=r.x+r.width+pad,top=r.y-pad,bottom=r.y+r.height+pad;
      return p.x===q.x
        ?p.x>left&&p.x<right&&Math.max(p.y,q.y)>top&&Math.min(p.y,q.y)<bottom
        :p.y>top&&p.y<bottom&&Math.max(p.x,q.x)>left&&Math.min(p.x,q.x)<right;
    }
    function collisions(points,pad){
      let count=0;
      for(let i=1;i<points.length;i++){
        const p=points[i-1],q=points[i];
        for(const r of obstacles){
          // The short approach to its own pin necessarily enters its clearance.
          if(r.id===edge.from&&Math.min(p.x,q.x)>=a.x||r.id===edge.to&&Math.max(p.x,q.x)<=b.x)continue;
          if(intersects(p,q,r,pad))count++;
        }
      }
      return count;
    }
    function score(points){
      let total=points.length*10;
      const overlap=(a,b,c,d)=>Math.max(0,Math.min(Math.max(a,b),Math.max(c,d))-Math.max(Math.min(a,b),Math.min(c,d)));
      for(let i=1;i<points.length;i++){
        const p=points[i-1],q=points[i];
        total+=wireDistance(p,q);
        for(const prior of used){
          for(let j=1;j<prior.length;j++){
            const u=prior[j-1],v=prior[j];
            if(p.x===q.x&&u.x===v.x&&Math.abs(p.x-u.x)<wireLane){
              total+=24*overlap(p.y,q.y,u.y,v.y);
            }else if(p.y===q.y&&u.y===v.y&&Math.abs(p.y-u.y)<wireLane){
              total+=24*overlap(p.x,q.x,u.x,v.x);
            }
            const at=wireIntersection(p,q,u,v);
            if(at)total+=safeWireCrossing(at,p,q,u,v,a,b,prior[0],prior.at(-1))?70:1800;
          }
        }
      }
      return total;
    }
    // Collision-free candidates win before route length. If manually overlapping
    // cards leave no corridor, keep the least obstructed route and exact picker.
    const ranked=candidates.map(points=>({points,inside:collisions(points,1),clearance:collisions(points,wireClearance),score:score(points)}));
    ranked.sort((p,q)=>p.inside-q.inside||p.clearance-q.clearance||p.score-q.score);
    const points=ranked[0].points;
    used.push(points);
    return points;
  }
  function routeWire(a,b,obstacles,edge,index,bounds,used=[]){return roundedWire(routeWirePoints(a,b,obstacles,edge,index,bounds,used));}
  function routeConnections(connections,obstacles,bounds){
    // Pan/zoom and selection do not change world geometry. Reuse those routes;
    // rounding absorbs only subpixel DOM transform noise, never saved positions.
    const rounded=n=>Math.round(n*1000)/1000;
    const cacheKey=JSON.stringify([
      connections.map(c=>[connectionKey(c.edge),rounded(c.start.x),rounded(c.start.y),rounded(c.end.x),rounded(c.end.y)]),
      obstacles.map(r=>[r.id,r.x,r.y,r.width,r.height]),bounds.top,bounds.bottom
    ]);
    const cached=wireRouteCache.get(cacheKey);
    if(cached)return connections.map((item,i)=>({...item,key:connectionKey(item.edge),...cached[i]}));
    const routes=connections.map(item=>({...item,key:connectionKey(item.edge),fan:{from:0,to:0},crossings:[]})),groups=new Map();
    for(const route of routes){
      for(const side of ['from','to']){
        const e=route.edge,key=side+'|'+e[side]+'|'+(e[side+'_port']||(side==='from'?'output':'input'));
        if(!groups.has(key))groups.set(key,[]);
        groups.get(key).push({route,side});
      }
    }
    for(const group of groups.values()){
      group.sort((p,q)=>{
        const a=p.side==='from'?p.route.end:p.route.start,b=q.side==='from'?q.route.end:q.route.start;
        return a.y-b.y||a.x-b.x||p.route.key.localeCompare(q.route.key);
      });
      group.forEach(({route,side},i)=>route.fan[side]=(i-(group.length-1)/2)*wireLane);
    }
    // Different pins on one card also need distinct approach columns.
    const sides=new Map();
    for(const route of routes){
      for(const side of ['from','to']){
        const key=side+'|'+route.edge[side];
        if(!sides.has(key))sides.set(key,[]);
        sides.get(key).push({route,side});
      }
    }
    for(const group of sides.values()){
      group.sort((a,b)=>{
        const p=a.side==='from'?a.route.start:a.route.end,q=b.side==='from'?b.route.start:b.route.end;
        return p.y-q.y||a.route.key.localeCompare(b.route.key);
      });
      group.forEach(({route,side},i)=>route.fan[side+'Lane']=i);
    }
    const priority={control:0,value:1,table:2,declaration:3},used=[];
    const ordered=routes.slice().sort((a,b)=>priority[connectionKind(a.edge)]-priority[connectionKind(b.edge)]||a.key.localeCompare(b.key));
    ordered.forEach((route,i)=>{
      route.points=routeWirePoints(route.start,route.end,obstacles,route.edge,i,bounds,used,route.fan);
      route.d=roundedWire(route.points);
    });
    for(let i=0;i<ordered.length;i++){
      for(let j=0;j<i;j++){
        const a=ordered[i],b=ordered[j];
        for(let p=1;p<a.points.length;p++){
          for(let q=1;q<b.points.length;q++){
            const at=wireIntersection(a.points[p-1],a.points[p],b.points[q-1],b.points[q]);
            if(at&&safeWireCrossing(at,a.points[p-1],a.points[p],b.points[q-1],b.points[q],a.start,a.end,b.start,b.end)&&
              !a.crossings.some(c=>wireDistance(c,at)<12))a.crossings.push(at);
          }
        }
      }
    }
    wireRouteCache.set(cacheKey,routes.map(({points,d,crossings,fan})=>({points,d,crossings,fan})));
    if(wireRouteCache.size>8)wireRouteCache.delete(wireRouteCache.keys().next().value);
    return routes;
  }
  function routedWire(svg,path,route,select){
    const doc=svg.ownerDocument,ns=svg.namespaceURI;
    path.dataset.routePoints=JSON.stringify(route.points);
    path.dataset.crossings=JSON.stringify(route.crossings);
    if(route.crossings.length){
      const mask=doc.createElementNS(ns,'mask'),rect=doc.createElementNS(ns,'rect');
      const box=svg.getAttribute('viewBox').split(' ').map(Number);
      mask.id=svg.dataset.marker+'-cross-'+(++wireSerial);
      mask.setAttribute('maskUnits','userSpaceOnUse');
      for(const [i,key]of ['x','y','width','height'].entries()){
        mask.setAttribute(key,box[i]);rect.setAttribute(key,box[i]);
      }
      rect.setAttribute('fill','white');mask.append(rect);
      for(const at of route.crossings){
        const gap=doc.createElementNS(ns,'circle');
        gap.setAttribute('cx',at.x);gap.setAttribute('cy',at.y);
        gap.setAttribute('r','5.5');gap.setAttribute('fill','black');mask.append(gap);
      }
      svg.querySelector('defs').append(mask);
      path.setAttribute('mask','url(#'+mask.id+')');
    }
    let hits=svg.querySelector('.flow-wire-hits');
    if(!hits){
      hits=doc.createElementNS(ns,'g');hits.classList.add('flow-wire-hits');
      hits.setAttribute('aria-hidden','true');svg.append(hits);
    }
    const hit=doc.createElementNS(ns,'path');
    hit.setAttribute('d',route.d);hit.classList.add('flow-wire-hit');hit.dataset.connection=route.key;
    hit.addEventListener('pointerdown',event=>event.stopPropagation());
    hit.addEventListener('click',event=>{
      event.stopPropagation();
      // Wide invisible targets may overlap at low zoom. Choose the closest
      // centreline in screen pixels, rather than whichever target was painted last.
      let closest={key:route.key,distance:Infinity};
      for(const wire of svg.querySelectorAll(':scope > path.flow-wire')){
        const points=JSON.parse(wire.dataset.routePoints||'[]'),matrix=wire.getScreenCTM();
        for(let i=1;i<points.length;i++){
          const p=new DOMPoint(points[i-1].x,points[i-1].y).matrixTransform(matrix);
          const q=new DOMPoint(points[i].x,points[i].y).matrixTransform(matrix);
          const dx=q.x-p.x,dy=q.y-p.y;
          const t=Math.max(0,Math.min(1,((event.clientX-p.x)*dx+(event.clientY-p.y)*dy)/(dx*dx+dy*dy||1)));
          const distance=Math.hypot(event.clientX-p.x-t*dx,event.clientY-p.y-t*dy);
          if(distance<closest.distance-.01)closest={key:wire.dataset.connection,distance};
        }
      }
      select(closest.key,false);
    });
    hits.append(hit);
  }
  function clearancePositions(items){
    const placed=items.filter(item=>!item.automatic).map(item=>({...item})),result=new Map();
    const left=a=>a.leftClearance||22,right=a=>a.rightClearance||22;
    const overlaps=(a,b,padded=true)=>
      a.x<b.x+b.width+(padded?right(b)+left(a):0)&&
      a.x+a.width+(padded?right(a)+left(b):0)>b.x&&
      a.y<b.y+b.height+(padded?28:0)&&a.y+a.height+(padded?28:0)>b.y;
    for(const item of items){
      if(!item.automatic){
        result.set(item.id,{x:item.x,y:item.y});
        continue;
      }
      const nearby=placed.filter(other=>Math.abs(other.x-item.x)<item.width+other.width+180&&
        Math.abs(other.y-item.y)<item.height+other.height+180);
      const xs=[item.x,...nearby.flatMap(r=>[
        r.x+r.width+right(r)+left(item),r.x-item.width-left(r)-right(item),
        r.x+r.width+8,r.x-item.width-8
      ])];
      const ys=[item.y,...nearby.flatMap(r=>[r.y+r.height+28,r.y-item.height-28])];
      const candidates=[];
      for(const x of xs){
        for(const y of ys){
          const distance=Math.abs(x-item.x)+Math.abs(y-item.y);
          if(distance>128)continue;
          const at={...item,x,y};
          candidates.push({...at,distance,
            inside:nearby.filter(r=>overlaps(at,r,false)).length,
            conflicts:nearby.filter(r=>overlaps(at,r)).length
          });
        }
      }
      // A local adjustment only: fixed cards never move, and automatic cards
      // move at most 128 world pixels rather than triggering a graph reflow.
      candidates.sort((a,b)=>a.inside-b.inside||a.conflicts-b.conflicts||a.distance-b.distance||
        Math.abs(a.y-item.y)-Math.abs(b.y-item.y)||b.x-a.x);
      const chosen=candidates[0]||item;
      placed.push(chosen);
      result.set(item.id,{x:chosen.x,y:chosen.y});
    }
    return result;
  }
  function wirePicker(doc,select){const picker=doc.createElement('select');picker.setAttribute('aria-label','Find connection');picker.className='flow-connection-picker';picker.addEventListener('change',()=>select(picker.value));return {element:picker,update(edges,current){picker.replaceChildren();const first=doc.createElement('option');first.value='';first.textContent='Find a connection…';picker.append(first);for(const e of edges){const option=doc.createElement('option');option.value=connectionKey(e);option.textContent=connectionKind(e)+' · '+connectionName(e);picker.append(option);}picker.value=current||'';}};}
  function connectionInspector(settings,doc,edge,disconnect,close){settings.hidden=false;settings.replaceChildren();const title=doc.createElement('strong');title.textContent='Selected connection';const label=doc.createElement('p');label.className='flow-connection-label';label.textContent=connectionName(edge);const meaning=doc.createElement('p');meaning.textContent=connectionMeaning[connectionKind(edge)];const make=(text,action)=>{const b=doc.createElement('button');b.type='button';b.textContent=text;b.addEventListener('click',action);return b;};const dismiss=make('×',close);dismiss.className='flow-inspector-close';dismiss.setAttribute('aria-label','Close connection details');const remove=make('Disconnect selected connection',disconnect);remove.dataset.flowDisconnect='true';settings.append(dismiss,title,label,meaning,remove);}
  function selectableWire(path,edge,selected,select){const key=connectionKey(edge);path.dataset.connection=key;path.setAttribute('tabindex','0');path.setAttribute('role','button');path.setAttribute('aria-pressed',String(selected));path.setAttribute('aria-label',connectionMeaning[connectionKind(edge)]+' '+connectionName(edge)+'; select connection');path.addEventListener('pointerdown',e=>e.stopPropagation());path.addEventListener('click',e=>{e.stopPropagation();select(key,false);});path.addEventListener('keydown',e=>{if(e.key==='Enter'||e.key===' '||e.key==='Escape'){e.preventDefault();e.stopPropagation();select(e.key==='Escape'?'':key,true);}});}
  function restoreWireFocus(svg,key){[...svg.querySelectorAll('path.flow-wire')].find(p=>p.dataset.connection===key)?.focus({preventScroll:true});}
  const nodeCategory=kind=>kind==='source'?'source':['step','outputs','project'].includes(kind)?'operation':['retain','sink'].includes(kind)?'output':kind==='table'?'table':['dependency','lookup','export'].includes(kind)?'binding':'value';
  function graphBounds(container){
    const cards=[...container.children];if(!cards.length)return {left:0,top:0,right:1,bottom:1,width:1,height:1};
    const left=Math.min(...cards.map(c=>parseFloat(c.style.left)||0)),top=Math.min(...cards.map(c=>parseFloat(c.style.top)||0)),right=Math.max(...cards.map(c=>(parseFloat(c.style.left)||0)+c.offsetWidth)),bottom=Math.max(...cards.map(c=>(parseFloat(c.style.top)||0)+c.offsetHeight));
    return {left,top,right,bottom,width:Math.max(1,right-left),height:Math.max(1,bottom-top)};
  }
  function wireViewport(svg,bounds,lanes=0){
    const pad=96+lanes*18,x=bounds.left-pad,y=bounds.top-pad,w=bounds.width+2*pad,h=bounds.height+2*pad;
    Object.assign(svg.style,{left:x+'px',top:y+'px',width:w+'px',height:h+'px'});svg.setAttribute('viewBox',[x,y,w,h].join(' '));
    const ns='http://www.w3.org/2000/svg',doc=svg.ownerDocument,defs=doc.createElementNS(ns,'defs'),marker=doc.createElementNS(ns,'marker'),arrow=doc.createElementNS(ns,'polygon');
    if(!svg.dataset.marker)svg.dataset.marker='flow-arrow-'+(++wireSerial);marker.id=svg.dataset.marker;marker.setAttribute('viewBox','0 0 10 10');marker.setAttribute('refX','9');marker.setAttribute('refY','5');marker.setAttribute('markerWidth','6');marker.setAttribute('markerHeight','6');marker.setAttribute('orient','auto');arrow.setAttribute('points','0,1 9,5 0,9');arrow.setAttribute('fill','context-stroke');marker.append(arrow);defs.append(marker);svg.append(defs);
  }
  function graphWireBounds(container,svg){const b=graphBounds(container);for(const path of svg.querySelectorAll('path.flow-wire')){const r=path.getBBox();b.left=Math.min(b.left,r.x-8);b.top=Math.min(b.top,r.y-8);b.right=Math.max(b.right,r.x+r.width+8);b.bottom=Math.max(b.bottom,r.y+r.height+8);}b.width=b.right-b.left;b.height=b.bottom-b.top;return b;}
  function highlightWires(svg,hovered){let overlay=svg.parentElement.querySelector(':scope > .flow-wire-focus');if(!overlay){overlay=svg.ownerDocument.createElementNS('http://www.w3.org/2000/svg','svg');overlay.classList.add('flow-wires','flow-wire-focus');overlay.setAttribute('aria-hidden','true');svg.parentElement.append(overlay);}overlay.style.cssText=svg.style.cssText;overlay.style.pointerEvents='none';overlay.setAttribute('viewBox',svg.getAttribute('viewBox'));overlay.replaceChildren();for(const path of svg.querySelectorAll('path.selected')){const copy=path.cloneNode(true);copy.style.pointerEvents='none';copy.removeAttribute('tabindex');copy.removeAttribute('role');copy.setAttribute('aria-hidden','true');overlay.append(copy);}if(hovered&&!hovered.classList.contains('selected')){const copy=hovered.cloneNode(true);copy.classList.add('selected');copy.style.pointerEvents='none';copy.removeAttribute('tabindex');copy.removeAttribute('role');copy.setAttribute('aria-hidden','true');overlay.append(copy);}}
  function fitView(bounds,area){const scale=Math.min(1,area.width/(bounds.width+48),area.height/(bounds.height+48));return {scale,x:area.x+(area.width-bounds.width*scale)/2-bounds.left*scale,y:area.y+(area.height-bounds.height*scale)/2-bounds.top*scale};}
  function restoreNodeFocus(container,id){container.querySelector('[data-flow-node="'+id+'"] .flow-node-head')?.focus({preventScroll:true});}
  function viewportControls(doc,{zoom,reset,fit}){
    const group=doc.createElement('div');group.className='flow-view-controls';group.setAttribute('role','group');group.setAttribute('aria-label','Graph view');
    const button=(text,label,fn)=>{const b=doc.createElement('button');b.type='button';b.textContent=text;b.setAttribute('aria-label',label);b.title=label;b.addEventListener('click',fn);group.append(b);return b;};
    const out=button('−','Zoom out',()=>zoom(1/1.2)),actual=button('100%','Reset zoom',reset),inside=button('+','Zoom in',()=>zoom(1.2)),fitButton=button('Fit','Fit',fit);
    return {element:group,fit:fitButton,update(scale,disabled=false){actual.textContent=(scale<.01?(scale*100).toPrecision(2):Math.round(scale*100))+'%';actual.title='Zoom '+actual.textContent+' · reset to 100%';for(const b of [out,actual,inside,fitButton])b.disabled=disabled;}};
  }
  function viewportArea(canvas){
    const root=canvas.closest('.flow-shell')||canvas.closest('.recipe-flow'),bounds=canvas.getBoundingClientRect();let top=24,right=24;
    const commandbar=canvas.closest('.recipe-editor')?.querySelector('.recipe-commandbar'),bars=commandbar?[commandbar]:root.querySelectorAll('.flow-main-toolbar,.flow-workbar');for(const bar of bars)if(bar.getClientRects().length)top=Math.max(top,bar.getBoundingClientRect().bottom-bounds.top+18);
    const inspector=[...root.querySelectorAll('.flow-node-settings:not([hidden])')].find(node=>node.getClientRects().length);if(inspector&&bounds.width>700)right=Math.max(right,bounds.right-inspector.getBoundingClientRect().left+18);
    return {x:24,y:top,width:Math.max(120,bounds.width-24-right),height:Math.max(120,bounds.height-top-54)};
  }
  function overlayLayout(root){
    let scheduled=false;
    const update=()=>{scheduled=false;const bounds=root.getBoundingClientRect(),header=root.closest('.recipe-editor')?.querySelector('.recipe-commandbar')||root.querySelector('.flow-main-toolbar');if(!bounds.width||!header)return;
      const set=(name,value)=>{const next=Math.round(value)+'px';if(root.style.getPropertyValue(name)!==next)root.style.setProperty(name,next);};
      set('--flow-toolbar-bottom',header.getBoundingClientRect().bottom-bounds.top);
      const bars=[...root.querySelectorAll('.flow-workbar')].filter(bar=>bar.getClientRects().length);set('--flow-workbar-bottom',Math.max(header.getBoundingClientRect().bottom-bounds.top,...bars.map(bar=>bar.getBoundingClientRect().bottom-bounds.top)));
    },schedule=()=>{if(!scheduled){scheduled=true;requestAnimationFrame(update);}};
    if(global.ResizeObserver){const observer=new global.ResizeObserver(schedule);observer.observe(root);for(const bar of (root.closest('.recipe-editor')||root).querySelectorAll('.recipe-commandbar,.flow-main-toolbar,.flow-workbar'))observer.observe(bar);}
    schedule();return schedule;
  }
  function mount(root,{onChange,onNew}={}){
    const doc=root.ownerDocument,el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;},button=(text,fn)=>{const b=el('button',text);b.type='button';b.addEventListener('click',fn);return b;};
    root.classList.add('recipe-flow');let graph=null,identity=null,selected='',selectedWire='',pending='',serial=0,undo=[],view={x:10,y:5,scale:1},loaded='',fitting=false,fitPending=false;
    const header=el('div',undefined,'flow-toolbar flow-main-toolbar'),title=el('strong','Simple projection','flow-mode-label'),starterSelect=el('select');starterSelect.setAttribute('aria-label','New flow type');
    const groups=[['Event programs',global.GatewayRecipeFlowProgram?[['program','Event program · output rows']]:[]],['Simple projections',[['transaction','Transaction ID locators'],['values','Output values'],['scripts','Output scripts'],['both','Values + scripts']]],['Event program examples',global.GatewayRecipeFlowStarters?[['core-counts','Input and witness state'],['core-scripts','Script tokens'],['core-witnesses','Witness items'],...(global.GatewayOrdFlow?[['ord','Ord reveals from Bitcoin bytes'],['ord-inventory','Ord inventory from Bitcoin bytes'],...(global.GatewayOrdPropertiesFlow?[['ord-properties','Ord properties from Bitcoin bytes'],['ord-metadata','Ord metadata from Bitcoin bytes']]:[])]:[])]:[]]];
    for(const [label,items]of groups){if(!items.length)continue;const group=el('optgroup');group.label=label;for(const [value,text]of items){const option=el('option',text);option.value=value;group.append(option);}starterSelect.append(group);}
    const fresh=button('New flow',()=>onNew?.(starter(starterSelect.value))),views=viewportControls(doc,{zoom:factor=>zoom(factor),reset:()=>fit(false),fit:()=>fit(true)}),fitButton=views.fit,undoButton=button('Undo',()=>{if(!undo.length)return;graph=undo.pop();changed(false);});header.append(title,el('span','New flow type','flow-starter-label'),starterSelect,fresh,undoButton);
    const notice=el('p','Simple projections select transaction or output fields and retained tables. Choose Event program in New flow type for expressions, event loops and state.','flow-notice');
    const identityRow=el('div',undefined,'flow-identity'),identityInputs={};for(const [key,label]of [['id','Recipe ID'],['name','Name'],['origin','Origin']]){const lab=el('label',label),input=el('input');input.type=key==='origin'?'number':'text';input.setAttribute('data-flow-identity',key);input.addEventListener('change',()=>{if(!identity)return;identity[key]=key==='origin'?Number(input.value):input.value;changed(false);});lab.append(input);identityRow.append(lab);identityInputs[key]=input;}
    const toolbar=el('div',undefined,'flow-add'),nodeKind=el('select');nodeKind.setAttribute('aria-label','Add flow node');for(const [v,t]of [['project','Select fields'],['retain','Retain output'],['outputs','Output events']]){const o=el('option',t);o.value=v;nodeKind.append(o);}toolbar.append(nodeKind,button('Add node',()=>{if(!graph)return;remember();const kind=nodeKind.value,n={id:'node-'+(++serial),kind,x:coordinate((canvas.clientWidth/2-view.x)/view.scale),y:coordinate((canvas.clientHeight/2-view.y)/view.scale)};if(kind==='retain'){const retained=graph.nodes.find(n=>n.kind==='retain');if(retained)n.x=retained.x;}while(graph.nodes.some(x=>x.id===n.id))n.id='node-'+(++serial);if(kind==='project')n.fields=['ref'];if(kind==='retain')Object.assign(n,{table:'output_'+serial,key:'ref',enabled:true});graph.nodes.push(n);selected=n.id;changed(false);requestAnimationFrame(fit);}),button('Disconnect input',()=>{if(!graph||!selected)return;remember();graph.edges=graph.edges.filter(e=>e.to!==selected);changed(false);}),button('Remove node',()=>{if(!graph||!selected)return;remember();graph.nodes=graph.nodes.filter(n=>n.id!==selected);graph.edges=graph.edges.filter(e=>e.to!==selected&&e.from!==selected);selected='';changed(false);}));
    const canvas=el('div',undefined,'flow-canvas');canvas.setAttribute('aria-label','Executable recipe flow');canvas.tabIndex=0;const plane=el('div',undefined,'flow-plane'),svg=doc.createElementNS('http://www.w3.org/2000/svg','svg'),nodes=el('div');svg.classList.add('flow-wires');plane.append(svg,nodes);canvas.append(plane);
    const details=el('details',undefined,'flow-details'),detailsSummary=el('summary','Details & tools'),detailsBody=el('div',undefined,'flow-popover-body');detailsBody.append(identityRow,toolbar,notice);details.append(detailsSummary,detailsBody);
    const workbar=el('div',undefined,'flow-workbar'),nav=el('div',undefined,'flow-add'),scopeLabel=el('strong','Fields and retained outputs'),picker=el('select'),stage=el('div',undefined,'flow-stage'),settings=el('div',undefined,'flow-node-settings'),status=el('p','','flow-status');picker.setAttribute('aria-label','Find flow node');picker.addEventListener('change',()=>{selectedWire='';selected=picker.value;render();fit();});const connections=wirePicker(doc,key=>selectWire(key));nav.append(scopeLabel,picker,connections.element);status.setAttribute('role','status');workbar.append(details,nav);stage.append(canvas,settings,views.element);root.append(header,workbar,stage,status);
    function remember(){undo.push(clone(graph));if(undo.length>30)undo.shift();}
    function changed(push=true){selectedWire='';if(push)remember();loaded='';render();try{const d=compile(identity,graph);status.textContent='Executable recipe updated · '+d.tables.length+' selected output table(s). Save, add the saved track and use reviewed Play to run.';status.dataset.error='false';onChange?.(d,null);}catch(e){status.textContent=e.message;status.dataset.error='true';onChange?.(null,e.message);}}
    function transform(){plane.style.transform=`translate(${view.x}px,${view.y}px) scale(${view.scale})`;canvas.style.backgroundPosition=view.x+'px '+view.y+'px';views.update(view.scale,!graph);draw();}
    function fit(overview=false){if(!graph?.nodes.length||!canvas.clientWidth)return;fitPending=false;draw();const area=viewportArea(canvas),focus=graph.nodes.find(n=>n.id===selected)||graph.nodes[0];view=overview===true?fitView(graphWireBounds(nodes,svg),area):{scale:1,x:area.x-focus.x,y:area.y-focus.y};transform();}
    function zoom(factor){if(!graph)return;const next=Math.max(.000001,Math.min(4,view.scale*factor)),ratio=next/view.scale;view.x=canvas.clientWidth/2-(canvas.clientWidth/2-view.x)*ratio;view.y=canvas.clientHeight/2-(canvas.clientHeight/2-view.y)*ratio;view.scale=next;transform();}
    function selectWire(key,keyboard=false){selectedWire=key;selected='';render();requestAnimationFrame(()=>{if(key)restoreWireFocus(svg,key);else canvas.focus({preventScroll:true});});}
    function draw(){
      svg.replaceChildren();if(!graph)return;const area=graphBounds(nodes),bounds=plane.getBoundingClientRect(),obstacles=[...nodes.children].map(c=>({id:c.dataset.flowNode,x:parseFloat(c.style.left),y:parseFloat(c.style.top),width:c.offsetWidth,height:c.offsetHeight}));wireViewport(svg,area,graph.edges.length);
      const endpoints=graph.edges.flatMap(e=>{const from=nodes.querySelector('[data-flow-node="'+e.from+'"] [data-flow-port=output]'),to=nodes.querySelector('[data-flow-node="'+e.to+'"] [data-flow-port=input]');if(!from||!to)return [];const a=from.getBoundingClientRect(),b=to.getBoundingClientRect();return [{edge:e,start:{x:(a.right-bounds.left)/view.scale,y:(a.top+a.height/2-bounds.top)/view.scale},end:{x:(b.left-bounds.left)/view.scale,y:(b.top+b.height/2-bounds.top)/view.scale}}];});
      for(const route of routeConnections(endpoints,obstacles,area)){const e=route.edge,p=doc.createElementNS('http://www.w3.org/2000/svg','path'),chosen=route.key===selectedWire;p.setAttribute('d',route.d);p.setAttribute('marker-end','url(#'+svg.dataset.marker+')');p.dataset.fromPort=e.from+'.output';p.dataset.toPort=e.to+'.input';p.dataset.relationship='value';p.setAttribute('class','flow-wire flow-wire-value'+(chosen?' selected wire-selected':e.from===selected||e.to===selected?' selected':''));selectableWire(p,e,chosen,selectWire);routedWire(svg,p,route,selectWire);const t=doc.createElementNS('http://www.w3.org/2000/svg','title');t.textContent='Value: '+connectionName(e)+' (select connection)';p.append(t);p.addEventListener('pointerenter',()=>highlightWires(svg,p));p.addEventListener('pointerleave',()=>highlightWires(svg));svg.append(p);}highlightWires(svg);
    }
    function connect(from,to){if(from===to)return;const next=clone(graph);next.edges=next.edges.filter(e=>e.to!==to);next.edges.push({from,to});try{const a=analyze(next);a.stream(to);remember();graph=next;pending='';changed(false);}catch(e){status.textContent=e.message;status.dataset.error='true';}}
    function nodeTitle(n){return n.kind==='source'?(n.source==='bitcoin.transaction'?'Bitcoin transactions':'Bitcoin transaction events'):n.kind==='outputs'?'Output events':n.kind==='project'?'Select fields':n.table||'Retain output';}
    function render(){const active=!!graph;workbar.hidden=stage.hidden=details.hidden=identityRow.hidden=toolbar.hidden=canvas.hidden=settings.hidden=!active;undoButton.disabled=!undo.length;fitButton.disabled=!active;nodes.replaceChildren();settings.replaceChildren();if(!active){status.textContent='Choose New flow to author a supported composition. Existing guided controls and original JSON remain available.';return;}
      const placeholder=el('option','Find a node…');placeholder.value='';picker.replaceChildren(placeholder);for(const n of graph.nodes){const option=el('option',nodeTitle(n)+' · '+n.id);option.value=n.id;picker.append(option);}picker.value=selected;connections.update(graph.edges,selectedWire);
      for(const k of Object.keys(identityInputs))identityInputs[k].value=identity[k];let analysis;try{analysis=analyze(graph);}catch{}
      for(const n of graph.nodes){const card=el('div',undefined,'flow-node'+(selected===n.id?' selected':''));card.dataset.flowNode=n.id;card.dataset.nodeCategory=nodeCategory(n.kind);card.style.left=n.x+'px';card.style.top=n.y+'px';const head=el('button',nodeTitle(n),'flow-node-head');head.type='button';head.setAttribute('aria-pressed',String(selected===n.id));head.addEventListener('click',()=>{selectedWire='';selected=n.id;render();restoreNodeFocus(nodes,n.id);});head.title='Drag to move; arrow keys move 10 pixels, Shift + arrow moves 40';head.addEventListener('keydown',event=>moveNodeKey(event,n));head.addEventListener('pointerdown',event=>dragNode(event,n,card));card.append(el('span',n.kind==='source'?'BITCOIN SOURCE':n.kind==='retain'?'SELECTED OUTPUT':'OPERATION','flow-node-kind'),head);const ports=el('div',undefined,'flow-ports');let kind='unconnected';try{kind=analysis.stream(n.id).kind;}catch{}if(n.kind!=='source'){const input=button('● '+(n.kind==='outputs'?'events':'rows'),()=>{if(pending)connect(pending,n.id);else{selectedWire='';selected=n.id;render();status.textContent='Choose a source for this input below.';}});input.dataset.flowPort='input';input.dataset.portKind='value';ports.append(input);}else ports.append(el('span'));if(n.kind!=='retain'){const out=button(kind+' ●',()=>{pending=n.id;status.textContent='Choose an input port to connect '+nodeTitle(n)+'.';});out.dataset.flowPort='output';out.dataset.portKind='value';ports.append(out);}card.append(ports,el('small',n.kind==='retain'?(n.enabled?'Included in saved execution':'Not selected; no output coverage'):n.kind==='project'?(n.fields||[]).join(' · '):n.kind==='source'?n.source:'Filter kind = output'));card.addEventListener('click',e=>{e.stopPropagation();if(!e.target.closest('button,input,select,textarea')){selectedWire='';selected=n.id;render();}});nodes.append(card);}
      const n=graph.nodes.find(n=>n.id===selected);settings.hidden=!n;if(n){const close=button('×',()=>{selected='';render();canvas.focus();});close.className='flow-inspector-close';close.setAttribute('aria-label','Close node details');settings.append(close,el('strong',nodeTitle(n)));if(n.kind!=='source'){const label=el('label','Input connection'),select=el('select'),empty=el('option','Not connected');empty.value='';select.append(empty);for(const other of graph.nodes.filter(x=>x.id!==n.id&&x.kind!=='retain')){const o=el('option',nodeTitle(other)+' ('+other.id+')');o.value=other.id;select.append(o);}select.value=graph.edges.find(e=>e.to===n.id)?.from||'';select.setAttribute('data-flow-input',n.id);select.addEventListener('change',()=>{if(select.value)connect(select.value,n.id);else{remember();graph.edges=graph.edges.filter(e=>e.to!==n.id);changed(false);}});label.append(select);settings.append(label);}
        if(n.kind==='project'){let fields;try{fields=analysis.stream(analysis.parents.get(n.id)).fields;}catch{fields=graph.nodes.some(x=>x.source==='bitcoin.transaction')?transactionFields:outputFields;}const list=el('div',undefined,'flow-fields');for(const f of fields){const label=el('label'),check=el('input');check.type='checkbox';check.checked=n.fields.includes(f);check.addEventListener('change',()=>{remember();n.fields=check.checked?[...n.fields,f]:n.fields.filter(x=>x!==f);changed(false);});label.append(check,el('span',f+' · '+types[f]));list.append(label);}settings.append(list);}
        if(n.kind==='retain'){const enabled=el('input');enabled.type='checkbox';enabled.checked=n.enabled;enabled.addEventListener('change',()=>{remember();n.enabled=enabled.checked;changed(false);});const label=el('label','Retain this output');label.prepend(enabled);settings.append(label);for(const [key,title]of [['table','Table name'],['key','Key field']]){const label=el('label',title),input=el('input');input.value=n[key];input.addEventListener('change',()=>{remember();n[key]=input.value;changed(false);});label.append(input);settings.append(label);}}
      }else settings.append(el('p','Select a node to edit fields and outputs. Click an output port, then an input port. Select a wire to inspect its exact endpoints; disconnect it only with the explicit action. Find lists every connection.'));
      const edge=graph.edges.find(e=>connectionKey(e)===selectedWire);if(edge)connectionInspector(settings,doc,edge,()=>{remember();graph.edges=graph.edges.filter(e=>connectionKey(e)!==selectedWire);selectedWire='';changed(false);canvas.focus();},()=>selectWire(''));else selectedWire='';
      undoButton.disabled=!undo.length;requestAnimationFrame(transform);
    }
    function moveNodeKey(event,n){const delta={ArrowLeft:[-1,0],ArrowRight:[1,0],ArrowUp:[0,-1],ArrowDown:[0,1]}[event.key];if(!delta)return;event.preventDefault();event.stopPropagation();remember();const step=event.shiftKey?40:10;n.x=coordinate(n.x+delta[0]*step);n.y=coordinate(n.y+delta[1]*step);selected=n.id;changed(false);restoreNodeFocus(nodes,n.id);}
    function dragNode(event,n,card){if(event.button!==0)return;const before=clone(graph),start={x:event.clientX,y:event.clientY,nx:n.x,ny:n.y};let moved=false;selectedWire='';selected=n.id;event.preventDefault();event.stopPropagation();card.setPointerCapture(event.pointerId);const move=e=>{if(Math.abs(e.clientX-start.x)+Math.abs(e.clientY-start.y)>3)moved=true;if(!moved)return;n.x=coordinate(start.nx+(e.clientX-start.x)/view.scale);n.y=coordinate(start.ny+(e.clientY-start.y)/view.scale);card.style.left=n.x+'px';card.style.top=n.y+'px';draw();};const end=e=>{card.removeEventListener('pointermove',move);card.removeEventListener('pointerup',end);card.removeEventListener('pointercancel',end);if(card.hasPointerCapture(event.pointerId))card.releasePointerCapture(event.pointerId);selected=n.id;if(e.type==='pointercancel'){graph=before;render();}else if(moved){undo.push(before);changed(false);}else render();restoreNodeFocus(nodes,n.id);};card.addEventListener('pointermove',move);card.addEventListener('pointerup',end);card.addEventListener('pointercancel',end);}

    canvas.addEventListener('pointerdown',event=>{if(event.target.closest('.flow-node')||event.button!==0)return;const start={x:event.clientX,y:event.clientY,vx:view.x,vy:view.y};canvas.setPointerCapture(event.pointerId);const move=e=>{view.x=start.vx+e.clientX-start.x;view.y=start.vy+e.clientY-start.y;transform();};const end=()=>{canvas.removeEventListener('pointermove',move);canvas.removeEventListener('pointerup',end);canvas.removeEventListener('pointercancel',end);};canvas.addEventListener('pointermove',move);canvas.addEventListener('pointerup',end);canvas.addEventListener('pointercancel',end);});
    canvas.addEventListener('wheel',event=>{if(!event.ctrlKey&&!event.metaKey)return;event.preventDefault();zoom(event.deltaY<0?1.1:1/1.1);},{passive:false});
    canvas.addEventListener('keydown',event=>{if(event.target!==canvas)return;const pan={ArrowLeft:[40,0],ArrowRight:[-40,0],ArrowUp:[0,40],ArrowDown:[0,-40]}[event.key];if(pan){event.preventDefault();view.x+=pan[0];view.y+=pan[1];transform();}else if(['+','=','-','0'].includes(event.key)){event.preventDefault();event.key==='0'?fit(false):zoom(event.key==='-'?1/1.2:1.2);}else if(event.key==='Escape'){pending='';status.textContent='Connection cancelled.';}});
    const observer=global.ResizeObserver?new global.ResizeObserver(()=>{if(!fitting&&canvas.clientWidth){fitting=true;requestAnimationFrame(()=>{if(fitPending)fit(true);else transform();fitting=false;});}}):null;observer?.observe(canvas);
    if(!root.classList.contains('flow-simple'))overlayLayout(root);
    render();return {load(d){const incoming=fromDefinition(d),key=JSON.stringify(d);if(key===loaded)return !!incoming;loaded=key;graph=incoming;identity=d?{id:d.id,name:d.name,origin:d.origin}:null;undo=[];selected='';selectedWire='';pending='';fitPending=!!graph;render();if(graph){status.textContent='Select a node to edit fields and outputs.';status.dataset.error='false';requestAnimationFrame(()=>fit(true));}return !!incoming;},definition:()=>compile(identity,graph),active:()=>!!graph};
  }
  global.GatewayRecipeFlowEditor={starter,compile,analyze,fromDefinition,mount,transactionFields,outputFields,viewportControls,viewportArea,overlayLayout,coordinateLimit,coordinate,graphBounds,graphWireBounds,wireViewport,highlightWires,fitView,restoreNodeFocus,connectionKey,connectionKind,connectionName,connectionMeaning,roundedWire,routeWire,routeConnections,routedWire,clearancePositions,wireIntersection,safeWireCrossing,wirePicker,connectionInspector,selectableWire,restoreWireFocus,nodeCategory};
})(typeof window==='undefined'?globalThis:window);
