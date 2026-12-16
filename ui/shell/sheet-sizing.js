'use strict';
// Each table owns its widths. Spanning toolbars and expanded rows must never
// influence the measurements of the data columns around them.
window.GatewaySheetSizing=function(table,headers,body,signal){
  const doc=table.ownerDocument,wrap=table.parentElement;
  const group=doc.createElement('colgroup');
  const columns=[];
  table.prepend(group);
  table.classList.add('sheet-sized');
  const manual=new WeakMap(),limits=new WeakMap(),minimum=48;
  let natural=[],frame,available,checkbox;
  function layout(){
    if(!natural.length)return;
    if(natural.length!==headers.length)return;
    const widths=natural.map((w,i)=>headers[i].hidden?0:
      Math.max(limits.get(headers[i])||minimum,manual.get(headers[i])??w));
    const total=widths.reduce((sum,w)=>sum+w,0),auto=widths.filter((w,i)=>w&&!manual.has(headers[i])).length;
    const visible=columns.filter((_,i)=>!headers[i].hidden);
    if(group.children.length!==visible.length||visible.some((col,i)=>col!==group.children[i]))group.replaceChildren(...visible);
    const extra=auto?Math.max(0,available-total)/auto:0;
    // A narrow split pane (or a manually widened locator) can otherwise
    // leave the rightmost fields hidden behind the first cell at full scroll.
    const first=widths[0]+(manual.has(headers[0])?0:extra);
    const pinned=!table.classList.contains('sheet-header-values')&&first<=available*.4;
    table.classList.toggle('sheet-scroll-first',!pinned);
    wrap.style.scrollPaddingInlineStart=pinned?first+'px':'0px';
    columns.forEach((col,i)=>{
      if(headers[i].hidden)return;
      const width=widths[i]+(manual.has(headers[i])?0:extra);
      col.style.width=width+'px';
      headers[i].lastElementChild.setAttribute('aria-valuenow',Math.round(width));
    });
    table.style.width=(total+auto*extra)+'px';
  }
  function measure(){
    frame=undefined;
    available=wrap.clientWidth;
    if(!available)return;
    // Read all intrinsic widths in one layout pass, including sort indicators,
    // disclosure buttons and any visible recipe checkboxes.
    table.classList.add('sheet-measuring');
    const style=getComputedStyle(headers[0]);
    const inset=parseFloat(style.paddingLeft)+parseFloat(style.paddingRight)+parseFloat(style.borderRightWidth);
    natural=headers.map(th=>{
      const filter=th.querySelector('.sheet-filter')?.offsetWidth||0,move=th.querySelector('.tc-button')?.offsetWidth||0;
      const sort=th.hasAttribute('data-bitcoin-formula')?th.querySelector('.sheet-sort').offsetWidth:0;
      const controls=filter+sort+inset+4+(move?move+3:0);
      // Keep each heading's filter and move button reachable at minimum width.
      const min=move?Math.ceil(controls+22):minimum;
      limits.set(th,min);th.querySelector('.sheet-resize').setAttribute('aria-valuemin',min);
      return Math.max(min,Math.ceil(th.firstElementChild.getBoundingClientRect().width+controls));
    });
    let tick;
    for(const row of body.rows){
      if(!row.hasAttribute('data-position'))continue;
      for(const cell of row.cells){
        const content=cell.firstElementChild,i=cell.cellIndex;
        tick??=content.querySelector('.sheet-keep');
        // Very large script and witness payloads still have a wrapping viewer.
        natural[i]=Math.max(natural[i],Math.min(4096,Math.ceil(content.getBoundingClientRect().width+inset)));
      }
    }
    table.classList.remove('sheet-measuring');
    if(tick!==checkbox){
      if(checkbox)observer.unobserve(checkbox);
      checkbox=tick;
      if(checkbox)observer.observe(checkbox);
    }
    layout();
  }
  function schedule(){
    if(!signal.aborted&&frame===undefined)frame=requestAnimationFrame(measure);
  }
  const observer=new ResizeObserver(entries=>{
    if(entries.some(entry=>entry.target===checkbox||wrap.clientWidth!==available))schedule();
  });
  observer.observe(wrap);
  signal.addEventListener('abort',()=>{observer.disconnect();cancelAnimationFrame(frame);},{once:true});
  function register(th){
    const grip=doc.createElement('span');
    grip.className='sheet-resize';
    grip.title='Drag to resize. Double-click to fit';
    grip.setAttribute('role','separator');
    grip.setAttribute('aria-orientation','vertical');
    grip.setAttribute('aria-label','Resize '+th.firstElementChild.textContent);
    grip.setAttribute('aria-valuemin',minimum);
    grip.tabIndex=0;
    th.append(grip);
    let drag;
    function resize(width){
      manual.set(th,Math.max(limits.get(th)||minimum,Math.round(width)));
      layout();
    }
    function fit(){manual.delete(th);schedule();}
    grip.onpointerdown=e=>{
      if(e.button!==0||!e.isPrimary)return;
      e.preventDefault();
      grip.setPointerCapture(e.pointerId);
      drag={id:e.pointerId,x:e.clientX,width:th.getBoundingClientRect().width};
    };
    grip.onpointermove=e=>{
      if(drag?.id!==e.pointerId)return;
      if(e.clientX!==drag.x)drag.moved=true;
      if(drag.moved)resize(drag.width+e.clientX-drag.x);
    };
    grip.onlostpointercapture=()=>{drag=undefined;};
    grip.ondblclick=fit;
    grip.onkeydown=e=>{
      if(e.key==='Enter')fit();
      else if(e.key==='ArrowLeft'||e.key==='ArrowRight')resize(th.offsetWidth+(e.key==='ArrowLeft'?-10:10));
      else return;
      e.preventDefault();e.stopPropagation();
    };
  }
  schedule.syncHeaders=()=>{
    columns.length=headers.length;
    headers.forEach((th,i)=>{
      columns[i]??=doc.createElement('col');
      if(!th.querySelector('.sheet-resize'))register(th);
    });
    schedule();
  };
  schedule.syncHeaders();
  return schedule;
};
