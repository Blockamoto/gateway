'use strict';
(function(host){
  const human=n=>{const u=['B','KiB','MiB','GiB','TiB'];let i=0;while(n>=1024&&i<4){n/=1024;++i;}return n.toLocaleString('en-US',{maximumFractionDigits:i?2:0})+' '+u[i];};
  const range=r=>r.from<0?'Full archive':r.to<r.from?(r.kind==='state'?'No readable checkpoint':'Empty plan'):'Blocks '+r.from.toLocaleString('en-US')+'–'+r.to.toLocaleString('en-US');
  async function request(body,signal){
    const r=await host.fetch('/api/v1/table/retention',{method:'POST',cache:'no-store',credentials:'same-origin',
      signal,headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
    const result=await r.json();
    if(!r.ok)throw Error(result.error||'Review the saved range again.');
    return result;
  }
  function create({doc,node,button,jobs,layout,paint,columns}){
    const box=node('dialog',null,'tf-live-editor tf-index-options');
    box.id='tf-retention-dialog';
    const title=node('h2'),explain=node('p'),details=node('div',null,'tf-index-ranges'),hint=node('p');
    title.id='tf-retention-title';box.setAttribute('aria-labelledby',title.id);
    hint.setAttribute('role','status');
    const actions=node('div',null,'tf-move-actions');
    let selection,review,confirming=false,pending=false,manage=false,ids=[],controller;
    const cancel=button('retention-cancel','Cancel',()=>box.close());
    const keep=button('retention-keep','Keep existing data',()=>finish(false));
    const remove=button('retention-remove','Remove…',()=>confirming?finish(true):confirm(),'','tf-rc9-danger');
    actions.append(cancel,remove,keep);box.append(title,explain,details,hint,actions);doc.body.append(box);
    box.oncancel=e=>{if(pending)e.preventDefault();};
    box.onclose=()=>{if(!box.open)controller?.abort();paint();};
    const label=id=>columns().find(f=>f.id===id)?.name||id;
    function show(){
      if(!box.open)box.showModal();
      cancel.focus();
    }
    function reset(){
      controller?.abort();controller=new AbortController();
      pending=confirming=false;remove.hidden=true;remove.disabled=false;
      remove.textContent='Remove…';keep.hidden=manage;keep.disabled=false;
      cancel.disabled=false;cancel.textContent='Cancel';details.replaceChildren();hint.textContent='';
      review=null;
    }
    function confirm(){
      confirming=true;
      const blocks=selection.tracks.includes('source.block');
      const state=review.ranges.some(r=>r.kind==='state');
      const derived=review.ranges.some(r=>r.kind==='state'&&r.label==='Chain State positions and recovery');
      title.textContent=derived?'Remove Chain State positions and recovery records?':
        state?(review.ranges.length===1?'Remove the UTXO Set and recovery records?':'Remove selected data including the UTXO Set?'):
        blocks?'Remove saved raw blocks?':'Remove the saved fields?';
      remove.textContent=blocks&&!state?'Remove raw blocks':'Remove saved data';
      hint.textContent='This cannot be undone. '+(state?'The saved checkpoint and up to 288 undo records will be lost.':
        blocks?'You may need to download those blocks again.':'Rebuild the selected fields to restore their saved coverage.');
      keep.hidden=true;cancel.focus();
    }
    async function finish(destroy){
      if(pending)return;
      pending=true;keep.disabled=remove.disabled=cancel.disabled=true;
      try{
        if(destroy){
          hint.textContent='Checking dependencies and preserving the remaining fields…';
          await request({action:'remove',...selection,previous:review.revision});
        }
        if(!manage)for(const id of ids)await jobs.arm(id,false);
        if(box.open)box.close();
        if(destroy){
          await jobs.refresh(true);
          doc.dispatchEvent(new host.CustomEvent('gateway:table-append'));
          layout.notice('Saved selection removed. Remaining fields are unchanged.');
        }
      }catch(e){
        hint.textContent=e.message;keep.hidden=true;remove.hidden=true;cancel.disabled=false;cancel.textContent='Close';
      }finally{pending=false;paint();}
    }
    async function choose(selected,existing){
      if(pending)return;
      manage=!!existing;ids=selected;
      selection=existing||jobs.retentionSelection(ids);
      if(!selection.tracks.length&&!selection.results.length){if(!manage)await finish(false);return;}
      reset();paint();
      const ctl=controller;
      const blocks=selection.tracks.includes('source.block');
      title.textContent=manage?'Review saved data':blocks?'Disarm Raw Blocks?':'Stop saving '+(ids.length===1?label(ids[0]):ids.length+' fields')+'?';
      explain.textContent=blocks?'Locator tracks keep their positions. Reading the values later may require fetching the blocks again.':
        'Keeping data preserves the saved range for later use.';
      hint.textContent='Checking saved ranges and dependent lookups…';
      keep.disabled=true;show();
      try{
        const info=await request({action:'review',...selection},ctl.signal);
        if(ctl.signal.aborted)return;
        review=info;keep.disabled=false;
        if(!info.ranges.length&&!manage){await finish(false);return;}
        const expanded=info.ranges.some(r=>r.fields?.includes('expanded')||r.fields?.includes('block'));
        const state=info.ranges.some(r=>r.kind==='state');
        if(info.ranges.some(r=>r.kind==='state'&&r.label==='Chain State positions and recovery'))
          explain.textContent='Removing Chain State clears the unspent list and its recovery records. Rebuilding needs all three Transactions fields from genesis and their referenced locators.';
        else if(state)
          explain.textContent='Removal includes the current UTXO Set and its recovery records. Rebuilding requires access to every block from genesis. '+
            (blocks?'The selected raw blocks will also be removed and may need to be downloaded again. ':'')+'Unselected tracks stay in place.';
        else if(!blocks&&info.ranges.length&&info.ranges.every(r=>r.kind==='locator'))
          explain.textContent='Remove the selected positions and their lookup data. Raw blocks, saved fields and other locator tracks stay in place.';
        else if(!blocks&&expanded)explain.textContent='Collapsing this expansion returns its bytes to the full block. The block stays available. Rebuilding the column takes another indexing pass.';
        else if(!blocks&&info.ranges.length&&info.ranges.every(r=>r.kind.endsWith('calculation')))
          explain.textContent='Removing a result clears its saved columns. The recipe stays available. Rebuilding may require the original inputs.';
        else if(!blocks)explain.textContent='Removing an extraction discards its saved values. Rebuilding may require downloading the original blocks.';
        if(!state&&selection.tracks?.some(id=>['locators.transactions','locators.spenders','outputs.value_sats','outputs.script_pubkey'].includes(id)))
          explain.textContent+=' Removing a source used by Chain State can make its results unavailable until the source is restored.';
        for(const r of info.ranges.slice(0,32)){
          const left=(r.retain||[]).filter(k=>k!=='header'&&k!=='expanded');
          const summary=r.kind==='state'?r.label+' · '+range(r)+' · '+human(r.bytes):range(r)+' · '+human(r.bytes)+' source';
          details.append(node('div',summary+(r.members?.length?' · '+r.label+' / '+r.members.join(', '):'')+(left.length?' · Keep '+left.map(label).join(', '):''),'tf-index-range'));
        }
        if(info.ranges.length>32)details.append(node('p','And '+(info.ranges.length-32)+' more ranges.'));
        hint.textContent=info.blockers.join(' ')||(info.ranges.length?'Only the selected data will be removed. Shared files may shrink by less than their listed size.':'No saved data for this selection.');
        remove.hidden=!!info.blockers.length||!info.ranges.length;
        remove.textContent=state?'Remove saved data…':blocks?'Remove raw blocks…':expanded?'Collapse expansion…':'Remove saved data…';
        if(!manage)keep.focus();
      }catch(e){if(!ctl.signal.aborted){keep.disabled=false;hint.textContent=e.message;}}
    }
    async function browse(){
      if(pending)return;
      manage=true;reset();const ctl=controller;
      title.textContent='Saved fields and blocks';
      explain.textContent='Choose what to review across its saved ranges. Search lookups are managed separately under Indexes.';
      hint.textContent='Checking the local profile…';show();
      try{
        const {ranges}=await request({action:'list'},ctl.signal);
        if(ctl.signal.aborted)return;
        const tracks=new Set();
        const add=(name,tracks,results,fields)=>{
          const line=node('div',null,'tf-index-range');
          line.append(node('span',name),button(null,'Review',()=>choose([],{tracks,results,...(fields?.length?{members:{[results[0]]:fields}}:{})})));
          details.append(line);
        };
        for(const row of ranges){
          if(row.kind.endsWith('calculation')){
            const names=row.members?.length?' / '+row.members.join(', '):'';
            add((row.label||'Calculation')+names+' · '+range(row)+' · '+human(row.bytes),[],[row.id],row.members);
            continue;
          }
          for(const id of row.fields||[])if(!['header','expanded'].includes(id))tracks.add(id==='block'?'source.block':id);
        }
        for(const id of tracks)add(label(id),[id],[]);
        hint.textContent=ranges.length?'':'No saved fields in this profile.';
      }catch(e){if(!ctl.signal.aborted)hint.textContent=e.message;}
    }
    doc.addEventListener('gateway:manage-fields',browse);
    return {choose,browse};
  }
  host.GatewayTableRetention={create};
})(typeof window==='undefined'?globalThis:window);
