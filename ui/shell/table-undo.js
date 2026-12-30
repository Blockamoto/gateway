'use strict';
// The Timeline and saved recipes use the same dialog. A recipe operation
// carries a pinned owner and never repaints the built-in Chain State row.
(function(host){
  const fmt=n=>n.toLocaleString('en-US');
  const whole=n=>Number.isSafeInteger(n)&&n>=0;
  const blocks=n=>fmt(n)+(n===1?' block':' blocks');
  function summary(v,custom=false){
    if(!v)return {label:'Checking',detail:'Reading Chain State.'};
    if(v.state==='recovery')return {label:'Recovery',detail:v.message};
    const ready=v.state==='ready',empty=v.state==='empty';
    if((!custom&&!v.derived)||(!ready&&!empty)||!whole(v.undo_limit)||!whole(v.undo)||v.undo>v.undo_limit||
       ready&&(!whole(v.height)||!whole(v.earliest)||v.height-v.earliest!==v.undo)||
       empty&&(v.height!==-1||v.undo!==0))
      return {label:'Unavailable',detail:v.state==='unavailable'?v.message:'Undo needs a checked Chain State.'};
    const label=!v.undo_limit?'Off':fmt(v.undo)+' / '+fmt(v.undo_limit);
    const detail=!v.undo_limit?'Undo is off. A chain change may require a rebuild.':
      empty?(custom?'The first run will use this limit from block 0.':'Waiting for Spends, Value and Locking Script from block 0.'):
      !v.undo?'No changes saved yet. The window grows with each new block.':
      'At block '+fmt(v.height)+', '+(custom?'this recipe':'Chain State')+' can roll back to block '+fmt(v.earliest)+'.';
    return {label,detail,valid:true,ready,coverage:ready&&v.undo?[{start_height:v.earliest+1,end_height:v.height}]:[]};
  }
  function create({doc,node,button,layout,jobs,redraw}){
    const win=doc.defaultView;
    const dlg=node('dialog',null,'tf-live-editor tf-undo-editor');
    dlg.id='tf-undo-dialog';dlg.setAttribute('aria-labelledby','tf-undo-title');
    const title=node('h2','Chain State undo');title.id='tf-undo-title';
    const lead=node('p','Gateway records each block’s changes when it updates Chain State. This allows recovery if the chain reorganizes.');
    const facts=node('div',null,'tf-undo-facts');
    const cell=(name,id)=>{
      const item=node('div'),value=node('strong','…');
      value.id='tf-undo-'+id;
      item.append(node('span',name),value);facts.append(item);return value;
    };
    const amount=cell('Saved blocks','saved'),boundary=cell('Earliest restore point','earliest');
    const detail=node('p'),form=node('form'),label=node('label','Keep undo for');
    const depth=node('input');depth.type='number';depth.id='tf-undo-depth';depth.min='0';depth.step='1';depth.required=true;
    depth.inputMode='numeric';depth.autocomplete='off';depth.setAttribute('aria-describedby','tf-undo-hint tf-undo-effect');
    label.htmlFor=depth.id;label.append(depth,node('span','blocks'));
    const hint=node('p');hint.id='tf-undo-hint';
    const restore=button('undo-default','Use 288',()=>{depth.value='288';update();depth.focus();});
    const effect=node('p');effect.id='tf-undo-effect';
    const consent=node('label',null,'tf-undo-consent'),discard=node('input'),warning=node('span');
    discard.type='checkbox';discard.id='tf-undo-agree';consent.append(discard,warning);
    const actions=node('div',null,'tf-move-actions'),msg=node('p');
    msg.id='tf-undo-status';msg.setAttribute('role','status');
    const close=button('undo-close','Close',()=>dlg.close());
    const load=button('undo-refresh','Refresh',()=>read());
    const save=button('undo-save','Save limit');save.type='submit';
    const help=node('div',null,'tf-undo-help');help.append(hint,restore);
    actions.append(load,close,save);
    form.append(label,help,effect,consent,msg,actions);
    dlg.append(title,lead,facts,detail,form);doc.body.append(dlg);

    let track,latest,review=null,busy=false,saving=false,reader,owner=null;
    const originalLead=lead.textContent;
    function paint(v){
      latest=v;
      if(!track)return;
      const s=summary(v);
      const {row,definition:d,display,trigger}=track;
      row.dataset.state=s.valid?(s.ready&&v.undo?'ready':'empty'):'unknown';
      display.textContent=s.label;
      const status='Chain State undo · '+s.label+' · '+s.detail;
      trigger.title=status;trigger.setAttribute('aria-label','Undo · '+s.label+' · Recovery settings');
      d.coverage=s.coverage||[];d.status=s.detail;d.epoch=(d.epoch||0)+1;
      d.access='Blocks that can be reversed. Chain State records each change automatically.';
      redraw();
    }
    function mount(next){
      track=next;
      const trigger=track.trigger=button('undo-open',null,open,null,'tf-undo-open');
      const glyph='M4 4v6h6M4 10a8.5 8.5 0 1 1 1 7M12 7v5l3 2';
      const chev='m9 6 6 6-6 6';
      track.display=node('span',null,'tf-undo-count');
      trigger.setAttribute('aria-haspopup','dialog');
      trigger.append(layout.icon([glyph],glyph),node('span','Undo','tf-undo-name'),track.display,layout.icon([chev],chev));
      track.title.append(trigger);
      track.row.dataset.managedTrack='transactions.undo';
      track.definition.color='#3BAF9C';track.definition.layerName='Undo';
      paint(latest);
    }
    function message(text,error=false){
      msg.textContent=text;msg.hidden=!text;msg.dataset.error=String(error);
    }
    function update(reset=true){
      if(reset){discard.checked=false;message('');}
      const lim=depth.valueAsNumber;
      const allowed=!!review&&!busy,valid=allowed&&whole(lim)&&lim<=review.undo_max;
      const drop=valid?Math.max(0,review.undo-lim):0;
      const changed=valid&&lim!==review.undo_limit;
      const confirm=changed&&(drop>0||lim===0);
      depth.disabled=restore.disabled=!allowed;
      discard.disabled=!confirm;discard.required=!!confirm;consent.hidden=!confirm;
      close.disabled=saving;load.disabled=busy;save.disabled=!changed||confirm&&!discard.checked;
      warning.textContent=drop?'Remove '+blocks(drop)+' of saved undo. This cannot be reversed.':'Turn off undo for '+(owner?'this recipe.':'Chain State.');
      let text='';
      if(allowed&&!valid)text='Enter a whole number from 0 to '+fmt(review.undo_max)+'.';
      else if(changed){
        if(!lim)text='New blocks will have no recovery log. A reorganization may require a rebuild.';
        else if(drop)text='The oldest restorable block will be '+fmt(review.height-lim)+'.';
        else if(lim>review.undo_limit)text='New blocks will extend the window. Expired changes stay unavailable.';
        else text='All saved changes fit within the new limit.';
      }
      effect.textContent=text;effect.hidden=!text;effect.dataset.warn=String(!!confirm);
    }
    function show(v){
      if(!owner)paint(v);
      const s=summary(v,!!owner);
      review=s.valid&&/^[0-9a-f]{64}$/.test(v.undo_review)&&whole(v.undo_max)&&v.undo_max>=v.undo_limit?v:null;
      facts.hidden=!s.valid;
      if(s.valid){
        amount.textContent=v.undo_limit?fmt(v.undo)+' of '+fmt(v.undo_limit):'Off';
        boundary.textContent=v.undo?fmt(v.earliest):'None';
      }
      detail.textContent=s.detail;
      label.hidden=help.hidden=!review;
      depth.value=review?String(v.undo_limit):'';
      depth.max=review?String(v.undo_max):'';
      hint.textContent=review?'Default 288 · Maximum '+fmt(v.undo_max)+' · 0 turns undo off.':'';
    }
    async function read(change){
      if(busy)return;
      const ctl=reader=new AbortController();
      busy=true;saving=!!change;update(false);message(change?'Saving the recovery limit…':owner?'Checking the saved recipe…':'Checking Chain State…');
      try{
        const target=owner;
        const body=target?{action:change?'undo':'status',id:target.id,revision:target.revision,...(change?{undo:change}:{})}:change;
        const res=await win.fetch(target?'/api/v1/table/index-recipes':'/api/v1/table/utxo'+(change?'/undo':''),{
          cache:'no-store',credentials:'same-origin',signal:AbortSignal.any([ctl.signal,AbortSignal.timeout(35000)]),
          ...(body?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{})
        });
        const v=await res.json();
        if(!dlg.open||ctl!==reader)return;
        if(!res.ok||v.id!==(target?.id||'state.utxo'))throw Error(v?.error||'Unable to read this index.');
        show(v);
        if(target){target.updated();}else if(change){
          doc.dispatchEvent(new win.CustomEvent('gateway:chain-state',{detail:v}));
          void jobs.refresh();
        }
        if(change&&(!review||v.undo_limit!==change.depth))throw Error('Refresh Undo to check the saved limit.');
        message(change?(target?'Saved for this revision only. Current rows are unchanged.':'Saved. Current outputs and transaction history are unchanged.'):'');
      }catch(e){
        if(ctl!==reader||!dlg.open)return;
        review=null;
        message(/refresh/i.test(e.message)?e.message:e.message+' Refresh before making changes.',true);
      }finally{
        if(ctl===reader){reader=null;busy=saving=false;discard.checked=false;update(false);}
      }
    }
    function present(target,v){
      if(dlg.open)return;
      owner=target;
      title.textContent=owner?'Recipe undo':'Chain State undo';
      lead.textContent=owner?owner.name+' · '+owner.revision.slice(0,10)+'. Gateway saves changes to this revision as each block completes. Other indexes keep their own limits.':originalLead;
      show(v);review=null;update();dlg.showModal();void read();
    }
    function open(){present(null,latest);}
    function openRecipe(entry,status,updated){
      if(!entry.stateful||entry.reviewed||!status||status.id!==entry.id)return;
      present({id:entry.id,revision:entry.revision,name:entry.definition.name,updated},status);
    }
    dlg.addEventListener('cancel',e=>{if(saving)e.preventDefault();});
    dlg.addEventListener('close',()=>{if(dlg.open)return;reader?.abort();reader=null;busy=saving=false;review=null;owner=null;});
    depth.oninput=()=>update();
    discard.onchange=()=>update(false);
    form.onsubmit=e=>{
      e.preventDefault();update(false);
      if(save.disabled||!review||!form.checkValidity())return;
      const to=depth.valueAsNumber;
      void read({review:review.undo_review,depth:to,discard:Math.max(0,review.undo-to),disable:to===0});
    };
    doc.addEventListener('gateway:chain-state',e=>paint(e.detail));
    return {mount,openRecipe};
  }
  host.GatewayStateUndo={summary,create};
})(typeof window==='undefined'?globalThis:window);
