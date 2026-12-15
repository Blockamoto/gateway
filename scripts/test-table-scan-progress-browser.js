'use strict';
// All calls in this fixture are intercepted. No Browser profile, peer or
// Gateway data is used for interruption and low-space fault injection.
const assert=require('node:assert/strict');
const path=require('node:path');
const {chromium}=require('playwright');
const shell=path.join(__dirname,'../ui/shell'),origin='http://table-scan.test';
const H='a'.repeat(64),fields=['header','transactions'];
const selection={id:H,from:0,to:99,from_hash:H,to_hash:H,fields};
const segment=(n,checked=n,extra={})=>({...selection,revision:n.toString(16).padStart(64,'0'),
  state:n===checked?n===100?'ready':'active':'resume',through:n-1,next:n,segments:n,checked_segments:checked,
  bytes:n*1024*1024,verified_through:checked-1,...extra});

function setup(){
  const fields=['header','transactions'];
  const doc=document;
  const node=(tag,text,css)=>{
    const el=doc.createElement(tag);
    if(text!=null)el.textContent=text;
    if(css)el.className=css;
    return el;
  };
  const id=(el,k,label)=>{
    if(k)el.id='tf-'+k;
    if(label)el.setAttribute('aria-label',label);
    return el;
  };
  const button=(key,title,hit,hint,css)=>{
    const el=id(node('button',title,css),key);el.type='button';
    if(hit)el.onclick=hit;
    if(hint)el.title=hint;
    return el;
  };
  const panel=id(node('dialog',null,'tf-dialog'),'index-dialog'),tabs=node('div');
  const segments=GatewayTableSegments.mount({doc,node,id,panel,tabs,button,show(){},
    fields:()=>fields,lock(){},change(){},message:(msg,bad,el)=>{el.textContent=msg;}});
  doc.body.append(panel);panel.showModal();segments.show(true);
  const field={id:'blocks.height',key:'height',group:'blocks',name:'Height'};
  const state={armed:true,id:field.id,keep:0,fields:['header'],coverage:[],saved:[],secondary:[],from:0,to:99};
  const job={armed:1,busy:false,state:'idle',message:'',completed:0,total:100};
  window.GatewayIndexTimeline={normalizeRanges:rows=>rows};
  const controls=GatewayTableTrackControls.create({
    doc,node,button,jobs:{state:()=>state,status:()=>job,tip(){}},paint(){},
    columns:()=>[field],titles:{blocks:'Blocks'},layout:{
      icon:()=>node('i'),markedRange:()=>({valid:true,in:0,out:99})}
  });
  controls.ranges.sync([field]);controls.tip(99,'a'.repeat(64));
  window.probe={segments,controls,job,openTimeline(){
    segments.suspend();panel.close();return controls.review();
  },update(part){
    Object.assign(job,part);controls.update();
  }};
}

async function fixture(browser,width){
  const context=await browser.newContext({viewport:{width,height:830},hasTouch:width<640,isMobile:width<640,
    serviceWorkers:'block',reducedMotion:'reduce'});
  const page=await context.newPage(),errors=[],posts=[];
  page.setDefaultTimeout(8000);
  page.on('pageerror',e=>errors.push(e.message));
  let row=segment(54,0),scenario='resume',attempts=0,free=5*1024**2;
  const el=k=>page.locator('#tf-segment-'+k);
  const view=s=>page.locator('#tf-segment-page[data-state="'+s+'"][data-running=false]').waitFor();
  const click=name=>width<640?el(name).tap():el(name).click();
  const fit=async el=>{
    const result=await el.evaluate(d=>{
      const b=d.getBoundingClientRect();return [b.left,b.right,innerWidth,d.scrollWidth-d.clientWidth];
    });
    assert(result[0]>=-1&&result[1]<=result[2]+1&&result[3]<=1,'Horizontal overflow '+result);
  };
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url());
    if(url.origin!==origin)return route.abort();
    const send=(json,status=200)=>route.fulfill({status,json});
    try{
      if(url.pathname==='/')return route.fulfill({contentType:'text/html',body:
        '<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1"><body></body>'});
      if(url.pathname==='/api/v1/network')return send({connected:2,enabled:true});
      if(url.pathname==='/api/v1/table/space')return send({index_free_bytes:free,header_bytes:112,
        chunk_bytes:140,blocks_per_chunk:512,max_chunk_bytes:64*1024**2,headroom_bytes:1024**2});
      if(url.pathname!=='/api/v1/table/segments')return route.abort();
      if(req.method()==='GET')return send({runs:row?[row]:[]});
      const q=req.postDataJSON();posts.push(q);
      if(q.action==='resume'){
        assert(!('allow_peers' in q));assert.equal(q.previous,row.revision);
        const next=Math.min(row.segments,row.checked_segments+(q.max_chunks||1));
        row=segment(row.segments,next);return send(row);
      }
      if(q.action==='create'){
        if(scenario==='full')return send({error:'Not enough disk space.'},507);
        assert(!('allow_peers' in q));
        row=segment(0);return send(row);
      }
      assert.equal(q.action,'advance');assert.equal(q.previous,row.revision);
      const pause=(why,message)=>({...row,state:'blocked',blocked_reason:why,message});
      if(scenario==='resume'){
        assert(!('allow_peers' in q));row=pause('missing','Missing local block 54');
      }else if(scenario==='space'){
        row=pause('space','Free space in the index folder.');
      }else if(scenario==='unknown'){
        return send({error:'Write interrupted.'},503);
      }else if(scenario==='peer'||scenario==='pause'){
        assert.equal(q.allow_peers,true);
        if(attempts++===0)row=pause('peer','Waiting for peers');
        else row={...segment(100),segments:55,checked_segments:55};
      }
      return send(row);
    }catch(e){errors.push(e.message);return send({error:e.message},500);}
  });
  try{
    await page.goto(origin);
    for(const s of ['style','table-formulas','table-controls','table-timeline','table-segments'])
      await page.addStyleTag({path:path.join(shell,s+'.css')});
    for(const s of ['table-track-jobs','table-track-ranges','table-track-controls','table-scan-progress','table-segments'])
      await page.addScriptTag({path:path.join(shell,s+'.js')});
    await page.evaluate(setup);
    await el('picker').selectOption(H);await view('resume');await fit(el('page'));
    await el('peers').check();await click('step');await view('resume');
    assert.equal(posts.length,1);assert(!('max_chunks' in posts[0]));assert.equal(row.checked_segments,1);
    assert(!await el('peers').isChecked());
    await click('start');await view('blocked');
    assert.equal(row.checked_segments,54);
    assert.deepEqual(posts.map(p=>p.max_chunks||p.action),['resume',32,32,'advance']);
    await el('estimates').filter({hasText:/5 MiB.*46 MiB/}).waitFor();
    assert.match(await el('estimates').innerText(),/exceeds/);await fit(page.locator('#tf-index-dialog'));
    scenario='space';
    await el('peers').check();await click('start');await view('blocked');
    assert.match(await el('title').innerText(),/Low disk space/);
    assert(!await el('peers').isChecked());
    scenario='unknown';await el('peers').check();await click('start');await view('error');
    assert.match(await el('status').innerText(),/Refresh/);
    assert(await el('start').isDisabled()||await el('start').isHidden());
    assert.equal(posts.length,6,'Retry of an ambiguous write');
    await click('refresh');await view('blocked');assert.equal(await el('picker').inputValue(),H);
    scenario='pause';attempts=0;
    await el('peers').check();await click('start');
    await el('status').filter({hasText:/Retrying block 54/}).waitFor();await click('pause');
    await view('blocked');assert.match(await el('title').innerText(),/Waiting for peers/);
    assert(!await el('peers').isChecked());
    scenario='peer';attempts=0;
    await el('peers').check();await click('start');await view('ready');await fit(el('page'));
    assert.equal(attempts,2);assert.equal(posts.length,9,'Only one approved retry was expected');
    assert.equal(row.verified_through,99);
    await click('new');await el('from').fill('0');await el('to').fill('99');
    await el('transactions').check();await el('peers').check();
    await el('to').fill('100');assert(!await el('peers').isChecked());
    await el('to').fill('99');scenario='full';
    await click('start');await view('error');assert.match(await el('status').innerText(),/space.*Refresh/);
    assert.equal(posts.length,10);
    free=128*1024**2;
    await page.evaluate(()=>probe.openTimeline());
    const box=page.locator('.tf-track-confirm[open]'),meter=page.locator('#tf-track-meter');
    await meter.filter({hasText:/128 MiB/}).waitFor();assert.match(await meter.innerText(),/Header data/);await fit(box);
    await page.evaluate(async()=>{
      document.querySelector('.tf-track-confirm').close();
      probe.update({busy:true,state:'indexing',scan:{id:'h',phase:'save',from:0,to:99,through:-1,bytes:0}});
      await probe.controls.review();
    });
    await page.waitForTimeout(800);
    await page.evaluate(()=>probe.update({scan:{...probe.job.scan,through:9,bytes:20*1024**2}}));
    await meter.filter({hasText:/10 \/ 100 blocks/}).waitFor();
    assert.match(await meter.innerText(),/blocks\/s/);
    assert.match(await meter.innerText(),/180 MiB/);assert.match(await meter.innerText(),/exceeds/);
    assert.equal(await meter.locator('progress').evaluate(p=>p.value),10);await fit(box);
    await page.evaluate(()=>probe.update({scan:{id:'checkpoint',phase:'calculate',from:0,to:99,through:19}}));
    assert.match(await meter.innerText(),/Calculating/);assert(!/180 MiB/.test(await meter.innerText()));
    await page.evaluate(()=>probe.update({busy:false,state:'stopped',scan:null}));
    assert(!/Time left/.test(await meter.innerText()));
    assert.deepEqual(errors,[]);
    console.log('PASS',width,'scan review, measured rate, recovery batches, permission, disk warnings and safe peer retries');
  }catch(e){
    console.error((await page.locator('dialog[open]').first().innerText({timeout:400}).catch(()=>'')).slice(0,1200),errors);
    throw e;
  }finally{await context.close();}
}
(async()=>{
  const exe=process.env.GATEWAY_TEST_BROWSER;
  const browser=await chromium.launch(exe&&!['msedge','chrome'].includes(exe)?{executablePath:exe}:exe?{channel:exe}:{});
  try{for(const width of [1360,320])await fixture(browser,width);}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
