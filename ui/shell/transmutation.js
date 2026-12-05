// The observatory seal unfolds into the actual visible block grid.
(() => {
  'use strict';
  const reduced=matchMedia('(prefers-reduced-motion: reduce)');
  const tau=2*Math.PI, gold='#edc584', light='#ffedbd', jade='#89cabc';
  const mix=(a,b,k)=>a+(b-a)*k;
  const ease=n=>n<=0?0:n>=1?1:n*n*(3-2*n);
  const step=(t,start,end)=>ease((t-start)/(end-start));
  let stop;
  const visits=new Map(),symbols=new Map();
  // Reuse the exact engraved outlines from the sidebar sprite.
  const marks={indexes:'overview',alchemy:'recipes',explorer:'details',inspector:'inspector',peers:'peers',settings:'settings'};
  fetch('/shell/observatory-icons.svg').then(r=>r.text()).then(text=>{
    const svg=new DOMParser().parseFromString(text,'image/svg+xml');
    for(const [name,id] of Object.entries(marks)){
      const path=svg.getElementById(id)?.getAttribute('d');
      if(path)symbols.set(name,new Path2D(path));
    }
  }).catch(()=>{}); // The engraved dial can also play on its own.

  // Only measure at the transition, never while the user is browsing.
  function divisions(panel,rect){
    const grid=panel.querySelector('.sheet-grid');
    const x=[],y=[];
    if(grid){
      for(const cell of grid.tHead?.rows[0]?.cells||[]){
        const r=cell.getBoundingClientRect(),right=r.right-rect.left;
        if(right>0&&right<rect.width)x.push(right-.5);
        if(!y.length&&r.bottom>rect.top)y.push(r.bottom-rect.top-.5);
      }
      for(const row of grid.querySelectorAll(':scope > tbody > tr[data-position]')){
        const bottom=row.getBoundingClientRect().bottom-rect.top;
        if(bottom>rect.height)break;
        if(bottom>(y.at(-1)||0))y.push(bottom-.5);
      }
    }
    // A first load can still be waiting for the local block list.
    if(!x.length)for(let i=75;i<rect.width;i+=136)x.push(i);
    if(!y.length)for(let i=34;i<rect.height;i+=33)y.push(i);
    return [...x.map(i=>[i,0,i,rect.height]),...y.map(i=>[0,i,rect.width,i])];
  }

  function paint(ctx,w,h,t,lines,tab){
    const cx=w/2,cy=h/2,r=Math.min(149,Math.min(w,h)*.34);
    const turn=1-step(t,0,.59),expand=step(t,.39,.9),fade=1-step(t,.76,1);
    const ink=step(t,0,.14)*(1-step(t,.44,.74));
    const radius=r*(1-.14*turn+expand*.42);
    const point=(angle,k=1)=>[cx+radius*k*Math.cos(angle),cy+radius*k*Math.sin(angle)];
    function stroke(colour,alpha,width=1){
      ctx.strokeStyle=colour;ctx.lineWidth=width;ctx.globalAlpha=alpha;ctx.stroke();
    }
    function line(a,b){
      ctx.moveTo(...a);ctx.lineTo(...b);
    }
    function ring(k,opacity,colour=gold,width=1){
      ctx.beginPath();ctx.arc(cx,cy,k*radius,0,tau);stroke(colour,ink*opacity,width);
    }
    function glint(x,y,size,alpha){
      ctx.beginPath();ctx.moveTo(x,y-size);ctx.lineTo(x+size*.17,y-size*.17);
      ctx.lineTo(x+size*.78,y);ctx.lineTo(x+size*.17,y+size*.17);ctx.lineTo(x,y+size);
      ctx.lineTo(x-size*.17,y+size*.17);ctx.lineTo(x-size*.78,y);ctx.lineTo(x-size*.17,y-size*.17);
      ctx.closePath();ctx.globalAlpha=alpha;ctx.fillStyle=light;ctx.fill();
    }
    ctx.clearRect(0,0,w,h);
    ctx.globalAlpha=1-step(t,.54,.97);ctx.fillStyle='#0c161e';ctx.fillRect(0,0,w,h);
    const shine=ctx.createRadialGradient(cx,cy,0,cx,cy,radius*1.65);
    shine.addColorStop(0,'#285655');shine.addColorStop(.55,'#19383f');shine.addColorStop(1,'#0c161e00');
    ctx.globalAlpha=ink*.76;ctx.fillStyle=shine;ctx.fillRect(0,0,w,h);
    // Night sky, with stationary points so the moving instrument stays legible.
    for(let i=0;i<74;i++)glint((i*.618034%1)*w,((i+1)**2*.17321%1)*h,i%7?1.1:2.9,ink*(.2+i%4*.1));
    ring(1.13,.38);ring(1.096,.99);ring(1.02,.48);ring(.82,.78);ring(.79,.5,jade);
    ring(.62,.41,jade);if(tab==='index'){ring(.31,.44);ring(.25,.48,jade)}
    // Opposed engraved dials. Every tenth tick bears a diamond.
    for(const [n,k,angle] of [[120,1.095,-turn*.73],[60,.616,turn*.96]]){
      ctx.beginPath();
      for(let i=0;i<n;i++){
        const a=i*tau/n+angle;
        line(point(a,k),point(a,k-(i%5?.026:.072)));
      }
      stroke(k>1?gold:jade,.73*ink,.9);
      for(let i=0;i<n;i+=10)glint(...point(i*tau/n+angle,k),i%30?3.5:6.5,ink);
    }
    if(tab!=='index'){
      // Draw the instrument in its own 24-unit coordinate system.
      ctx.save();ctx.translate(cx,cy);
      const scale=radius*(1-.32*turn+expand*.28)/21;
      ctx.scale(scale,scale);
      if(tab==='settings')ctx.rotate(-turn*1.65);
      if(tab==='explorer')ctx.translate(-turn*5,turn*3);
      if(tab==='inspector')ctx.rotate(turn*.52);
      if(tab==='indexes')ctx.translate(0,turn*5);
      if(tab==='peers')ctx.rotate(-turn*.46);
      ctx.translate(-12,-12);
      const mark=symbols.get(tab);
      if(mark){
        ctx.lineJoin=ctx.lineCap='round';ctx.strokeStyle=light;ctx.lineWidth=.38;ctx.globalAlpha=ink;
        ctx.setLineDash([36,36]);ctx.lineDashOffset=34*(1-step(t,0,.38));ctx.stroke(mark);ctx.setLineDash([]);
      }
      if(tab==='alchemy')for(let i=0;i<5;i++){
        const f=(i*.27+t*1.45)%1;
        ctx.beginPath();ctx.arc(12+Math.sin(i*4+f*5)*.96,16-f*16,.18+f*.34,0,tau);stroke(jade,ink*Math.sin(f*Math.PI),.22);
      }
      if(tab==='indexes')glint(20,3,2+expand*4,ink);
      if(tab==='explorer')glint(10,10,1+3*step(t,.18,.6),ink);
      if(tab==='inspector'){
        ctx.beginPath();ctx.arc(12,8,12,.35,.35+2.44*(1-turn));stroke(jade,ink,.24);
      }
      if(tab==='peers')[[4,9],[12,4],[20,11],[11,20]].forEach(([x,y],i)=>glint(x,y,1.6,ink*step(t,.08*i,.08*i+.14)));
      ctx.restore();
      ring(.76+expand*1.65,.68,jade);
      return;
    }
    const star=Array.from({length:5},(_,i)=>point(-tau/4+2*i*tau/5-turn*.9,.79));
    for(let i=0;i<5;i++){
      const a=star[i],b=star[(i+1)%5],p=step(t,.055+i*.045,.25+i*.045);
      ctx.beginPath();line(a,[mix(a[0],b[0],p),mix(a[1],b[1],p)]);
      stroke(gold,ink*.13,5);stroke(light,ink*.98,1.3);
      const lit=step(t,.05+i*.045,.24+i*.045);
      glint(...a,radius*.063,ink*lit);
      // Five little seals, drawn rather than relying on installed symbol fonts.
      const angle=-tau/4+2*i*tau/5-turn*.9;
      ctx.save();ctx.translate(...point(angle,.92));ctx.rotate(angle+tau/4);
      const u=radius*.044;
      ctx.beginPath();ctx.arc(0,0,u*1.7,0,tau);stroke(gold,ink*.45);
      ctx.beginPath();
      if(i===0){ctx.arc(0,0,u*.82,0,tau);line([0,-1],[0,1]);}
      else{
        const dir=i%2?1:-1;
        ctx.moveTo(0,-u*dir);ctx.lineTo(u,u*.77*dir);ctx.lineTo(-u,u*.77*dir);ctx.closePath();
        if(i>2)line([-u,0],[u,0]);
      }
      stroke(light,ink*lit,1.1);ctx.restore();
    }
    glint(cx,cy,radius*(.15+.14*expand),ink);
    if(!lines)return;
    // Split the star's five chords into the row and column rules. Their
    // endpoints spread outwards until they coincide with the sheet beneath.
    lines.forEach(([x1,y1,x2,y2],i)=>{
      const k=step(t,.39+.06*(i%5),.76+.09*(i%5)/4);
      const a=star[i%5],b=star[(i+1)%5];
      ctx.beginPath();line([mix(a[0],x1,k),mix(a[1],y1,k)],[mix(b[0],x2,k),mix(b[1],y2,k)]);
      stroke(i%3===0?jade:gold,fade*step(k,0,.45)*.5,.9);
    });
  }

  function enter(tab){
    const panel=tab==='explorer'?document.getElementById('timeline-inspector'):document.getElementById(document.querySelector('#workspace-sidebar-tabs [data-tool="'+tab+'"]')?.getAttribute('aria-controls'));
    if(!panel||panel.hidden||reduced.matches||document.hidden||document.documentElement.dataset.theme!=='observatory')return;
    const now=performance.now(),last=visits.get(tab)??-Infinity;
    if(now-last<1700)return;
    const canvas=document.createElement('canvas'),ctx=canvas.getContext('2d');
    if(!ctx)return;
    canvas.className='gateway-transmutation';canvas.setAttribute('aria-hidden','true');
    const controller=new AbortController(),opts={capture:true,signal:controller.signal};
    let tick,watchdog,started=false;
    function cancel(){
      cancelAnimationFrame(tick);clearTimeout(watchdog);controller.abort();canvas.remove();stop=null;
    }
    stop=cancel;
    for(const name of ['pointerdown','keydown','wheel','resize','pagehide'])window.addEventListener(name,cancel,opts);
    reduced.addEventListener('change',cancel,opts);
    document.addEventListener('visibilitychange',cancel,opts);
    function place(){
      const rect=panel.getBoundingClientRect();
      if(rect.width<100||rect.height<96||panel.hidden)return null;
      for(const key of ['left','top','width','height'])canvas.style[key]=rect[key]+'px';
      return rect;
    }
    if(!place())return cancel();
    document.body.append(canvas);
    function begin(){
      if(started||controller.signal.aborted)return;
      started=true;clearTimeout(watchdog);
      const rect=place();if(!rect)return cancel();
      const w=rect.width,h=rect.height,d=Math.min(2,devicePixelRatio,Math.sqrt(3200000/(w*h)));
      canvas.width=Math.ceil(w*d);canvas.height=Math.ceil(h*d);ctx.scale(d,d);
      const duration=performance.now()-last<9000?400:tab==='index'?710:630;
      const start=performance.now();visits.set(tab,start);canvas.dataset.section=tab;
      let lines;
      function frame(now){
        const t=Math.max(0,(now-start)/duration);
        if(t>=1||panel.hidden||document.documentElement.dataset.theme!=='observatory')return cancel();
        if(tab==='index'&&t>=.38&&!lines)lines=divisions(panel,rect);
        paint(ctx,w,h,t,lines,tab);canvas.dataset.drawing='';
        tick=requestAnimationFrame(frame);
      }
      watchdog=setTimeout(cancel,duration+250);
      frame(start);
    }
    let gate;
    try{if(parent!==window&&parent.document.documentElement.dataset.gatewayArriving==='true')gate=parent}catch{}
    if(gate){
      gate.addEventListener('gateway:arrived',begin,opts);
      watchdog=setTimeout(begin,2300);
    }else begin();
  }
  window.addEventListener('gateway:workspace-tab',({detail})=>{
    if(detail.active===detail.previous)return;
    stop?.();
    if(detail.active==='index'||Object.hasOwn(marks,detail.active))enter(detail.active);
  });
})();
