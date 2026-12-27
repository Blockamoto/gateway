'use strict';
// Pure presentation of authenticated inventories and committed run windows.
// Checkpoint heights alone never establish aggregate block coverage.
(function(root,factory){const api=factory();if(typeof module==='object'&&module.exports)module.exports=api;if(root)root.GatewayIndexProgress=api;})(typeof window==='object'?window:null,function(){
  const height=n=>Number.isSafeInteger(n)&&n>=0&&n<Number.MAX_SAFE_INTEGER;
  const hash=s=>typeof s==='string'&&/^[0-9a-f]{64}$/i.test(s);
  const invalidChain=s=>/stale|reorg|mismatch|unavailable|invalid|unknown|changed|review_limit/.test(s||'');
  function unknown(label,state,statusLabel,detail){return {known:false,percent:null,percentageText:'Unknown',completed:null,total:null,from:null,to:null,label,state,statusLabel,detail};}
  function measured(label,from,to,completed,state,statusLabel,detail){
    const total=to-from+1;
    if(!Number.isSafeInteger(total)||total<=0||!Number.isSafeInteger(completed)||completed<0||completed>total)return unknown(label,'unknown','Inventory incomplete','The available counts do not establish an exact block denominator.');
    let percent=completed/total*100;
    if(completed<total&&percent>=100)percent=99.99999999999999;
    const percentageText=completed===0?'0%':completed===total?'100%':percent<.1?'<0.1%':percent>99.9?'>99.9%':Number(percent.toFixed(1))+'%';
    return {known:true,percent,percentageText,completed,total,from,to,label,state,statusLabel,detail};
  }
  function ranges(rows){
    if(!Array.isArray(rows))return null;
    const sorted=[];
    for(const row of rows){if(!row||!height(row.from)||!height(row.to)||row.to<row.from)return null;sorted.push({from:row.from,to:row.to});}
    sorted.sort((a,b)=>a.from-b.from||a.to-b.to);
    const out=[];
    for(const row of sorted){const last=out[out.length-1];if(last&&row.from<=last.to+1)last.to=Math.max(last.to,row.to);else out.push(row);}
    return out;
  }
  function countCovered(rows,gaps,from,to){
    let count=0,firstGap=0;
    for(const row of rows){let start=Math.max(row.from,from);const end=Math.min(row.to,to);if(start>end)continue;
      while(firstGap<gaps.length&&gaps[firstGap].to<start)firstGap++;
      for(let i=firstGap;i<gaps.length&&gaps[i].from<=end;i++){const gap=gaps[i];if(gap.from>start)count+=gap.from-start;start=Math.max(start,gap.to+1);if(start>end)break;}
      if(start<=end)count+=end-start+1;
      if(!Number.isSafeInteger(count))return null;
    }
    return count;
  }
  function detailsAgeSeconds(observation){
    const age=observation?.details_age_milliseconds;
    return Number.isSafeInteger(age)&&age>=0?Math.floor(age/1000):null;
  }
  // The header proof and peer estimate are refreshed every poll. Never use a
  // stale body inventory or a peer height as proof of local coverage.
  function headerProgress(snapshot){
    const h=snapshot.header_fields,t=snapshot.timeline;
    if(!h||!t)return null;
    const at=h.through,target=t.target_height,estimate=height(target)&&target>0;
    const verified=h.enabled===true&&height(at)&&hash(h.block_hash);
    if(h.issue||verified&&t.tip_height===at&&hash(t.tip_hash)&&t.tip_hash.toLowerCase()!==h.block_hash.toLowerCase())
      return unknown('Checked headers','unavailable','Header check needed',h.issue||'Header observations disagree.');
    if(!verified){
      if(estimate&&at===-1&&t.syncing&&!t.tip_known)return measured('Header sync',0,target,0,'syncing','Starting','Target is a peer estimate.');
      return unknown('Checked headers','waiting','Waiting for checked headers','Local header verification is pending.');
    }
    if(estimate&&target>at){
      return measured('Header sync',0,target,at+1,'syncing',h.paused?'Paused':h.offline?'Offline':t.syncing?'Syncing':'Catching up',
        'Checked through block '+at.toLocaleString()+'. The peer estimate can change.');
    }
    if(t.syncing&&!estimate){
      return {...unknown('Checked headers','syncing','Waiting for a peer estimate','A network target is needed for a percentage.'),percentageText:(at+1).toLocaleString()+' checked'};
    }
    return measured('Checked headers',0,at,at+1,'recorded',h.offline?'Offline · local coverage':h.paused?'Paused · local coverage':'Local coverage',
      'Verified through block '+at.toLocaleString()+'. This measures the local chain only.');
  }
  // The primary Raw Blocks card answers "what can I read?". Keep both
  // storage counts visible, and keep the actual run/retention metric separate.
  function withEarlierArchive(owned,snapshot) {
    const track=snapshot.timeline?.tracks?.find(t=>t.id==='blocks');
    const source=track?.sources?.find(s=>s.id==='gateway-readonly'&&s.kind==='local_raw_blocks');
    if(!source||track.locked)return owned;
    const label='Available raw blocks';
    if(source.verification!=='catalog_header_match'){
      const checking=source.verification==='checking';
      if(!checking&&owned.known&&owned.completed>0)return {...owned,statusLabel:'Earlier archive unavailable · saved copies only'};
      return unknown(label,checking?'checking':'unavailable',checking?'Checking earlier archive…':'Earlier archive unavailable',source.note);
    }
    if(!owned.known)return owned;
    const archive=ranges(source.ranges),local=ranges(track.retained_coverage?.ranges);
    if(!archive||!local)return unknown(label,'unknown','Inventory incomplete','Check the earlier archive in Settings.');
    const {from,to}=owned;
    const n=countCovered(archive,[],from,to),available=countCovered(ranges([...archive,...local]),[],from,to);
    const fmt=v=>v.toLocaleString('en-GB');
    const span=archive.length===1?' ('+fmt(archive[0].from)+'–'+fmt(archive[0].to)+')':'';
    const status=(source.complete?'':'At least ')+fmt(n)+' read-only'+span+' · '+fmt(owned.completed)+' stored in this profile';
    if(!source.complete)return unknown(label,'partial',status,'The source has more ranges than can be displayed. Check the source in Storage.');
    return measured(label,from,to,available,'available',status,
      'Counts each block once across this profile and the earlier Gateway archive. Leave Raw Blocks off to read the archive in place. Arming it saves a local copy. Each block is checked when opened.');
  }
  function coverage(def,snapshot){
    const id=def.id,label=id==='headers'?'Local headers':id==='block-height'?'Mapped heights':id==='blocks'?'Retained Raw coverage':'Indexed coverage';
    if(def.locked===true||(def.buildable===false&&id!=='headers'&&id!=='block-height'))return unknown(label,'unavailable','Unavailable',def.lock_reason||'This index does not expose an available block inventory.');
    const timeline=snapshot.timeline,observation=snapshot.observation;
    if(id==='headers'){const current=headerProgress(snapshot);if(current)return current;}
    const age=detailsAgeSeconds(observation);
    const observed=text=>text+(age!==null?' · '+age+' s old':'')+(observation?.details_refreshing===true?' · refreshing':'');
    // A fully shipped map stands alone. A mixed map still relies on the
    // selected local header prefix, even when its last height is shipped.
    const currentMap=track=>observation?.details_chain_current===true||
      (!timeline?.tip_known&&track?.sources?.length&&track.sources.every(source=>source.kind==='shipped_hash_list'));
    if(id==='block-height'){
      const t=timeline?.tracks?.find(t=>t.id===id), spans=ranges(t?.coverage);
      if(t?.coverage_complete && spans?.length===1 && spans[0].from===0 && currentMap(t)) {
        const shipped=t.sources?.some(s=>s.kind==='shipped_hash_list');
        return measured('Block hashes',0,spans[0].to,spans[0].to+1,'mapped',observed(shipped?'Shipped hash coverage':'Local header coverage'),t.note||'Positions in the list are block heights.');
      }
    }
    // A shipped hash inventory defines a browsing range even without header sync.
    if(id==='blocks'||id==='headers'){
      const hashes=timeline?.tracks?.find(t=>t.id==='block-height');
      const span=ranges(hashes?.coverage),source=timeline?.tracks?.find(t=>t.id===id);
      if(hashes?.coverage_complete&&hashes.sources?.some(s=>s.kind==='shipped_hash_list')&&
         span?.length===1&&span[0].from===0&&source&&!source.locked&&
         currentMap(hashes)){
        const raw=source.retained_coverage,end=span[0].to;
        const spans=id==='headers'?(source.coverage_complete&&ranges(source.coverage)):
          (raw?.complete&&raw.state==='complete'&&raw.scope==='gateway_retained_raw'&&ranges(raw.ranges));
        if(spans&&spans.every(r=>r.to<=end)){
          const n=countCovered(spans,[],0,end);
          if(id==='headers'||n===raw.total_blocks)return measured(label,0,end,n,'recorded',observed('Available across mapped heights'),
            id==='headers'?'Includes headers inside saved blocks. Independent header sync is tracked separately.':
              'Blocks kept by Gateway. Temporary downloads are excluded.');
        }
      }
    }
    if(!timeline||timeline.tip_known!==true||!height(timeline.tip_height)||!hash(timeline.tip_hash))return unknown(label,'unknown','Local tip unknown','A verified selected local-chain tip is needed to define the coverage scope.');
    if(observation?.details_chain_current!==true)return unknown(label,'stale','Chain changed','The coverage observation has not been verified against the current selected local chain.');
    const track=(timeline.tracks||[]).find(t=>t.id===id);
    if(!track)return unknown(label,'unknown','Inventory unavailable','No complete block-range inventory is available for this index.');
    if(track.locked===true)return unknown(label,'unavailable','Unavailable',track.note||'This index is unavailable.');
    const from=track.potential_from,to=timeline.tip_height;
    if(!height(from))return unknown(label,'unknown','Scope unknown','The first applicable local-chain block is not established.');
    if(from>to)return unknown(label,'not-applicable','No applicable blocks','The observed local chain has not reached this index’s first applicable block.');
    if((snapshot.instances||[]).some(i=>i.definition===id&&invalidChain(i.verification)))return unknown(label,'stale','Chain changed','Saved index anchors need verification against the selected local chain.');
    let rows,gaps;
    if(id==='blocks'){
      const retained=track.retained_coverage;
      if(retained?.complete!==true||retained.state!=='complete'||retained.scope!=='gateway_retained_raw')return unknown(label,'unknown','Inventory incomplete','A complete inventory of retained Gateway Raw blocks is required. Provider and temporary-cache ranges do not establish retained coverage.');
      rows=ranges(retained.ranges);gaps=[];
      if(rows&&retained.total_blocks!==undefined&&countCovered(rows,[],0,Number.MAX_SAFE_INTEGER-1)!==retained.total_blocks)return unknown(label,'unknown','Inventory inconsistent','The retained Raw ranges and block count disagree.');
    }else{
      if(track.coverage_complete!==true)return unknown(label,'unknown','Inventory incomplete','Available ranges are partial, occurrence-only or not fully checked; missing blocks remain unknown.');
      rows=ranges(track.coverage);gaps=ranges(track.gaps||[]);
    }
    if(!rows||!gaps)return unknown(label,'unknown','Inventory incomplete','A complete, valid block-range inventory is required before a percentage can be shown.');
    const completed=countCovered(rows,gaps,from,to);
    const detail=id==='block-height'?'Heights mapped to block hashes by the selected local header chain.':id==='headers'?'Headers present in the observed selected local chain. This measures local header coverage, not network synchronization or transaction validation.':id==='blocks'?'Retained Gateway Raw blocks within the observed selected local chain. Other providers and temporary cache contents are excluded.':'Saved whole-block ranges within the observed selected local chain. Gaps are excluded; this is not network catch-up progress.';
    return measured(label,from,to,completed,'recorded',observed('Recorded snapshot'),detail);
  }
  // Timeline Keep all has its own reviewed range. Its raw catalog may be
  // ahead of a cancelled setup record or contain holes above the cursor.
  function rawProgress(def,snapshot,raw){
    const states={running:'Running',waiting:'Waiting for peers',paused:'Paused',cancelled:'Stopped',complete:'Completed',error:'Check Raw Blocks'};
    const terminal=['cancelled','complete','error'].includes(raw.state);
    const label=terminal?'Last run':raw.follow?'Live window':'Run window';
    const status=states[raw.state],detail=raw.message||'Saved Raw Blocks within the reviewed range.';
    const from=raw.from,to=raw.follow?Math.max(raw.to,raw.checked_tip??raw.to):raw.to;
    if(!status||!height(from)||!height(to)||from>to||!hash(raw.from_hash)||!hash(raw.to_hash))
      return unknown(label,'unknown','Check range','The reviewed Raw Blocks range is unavailable.');
    if(raw.state==='error')return unknown(label,'error',status,detail);
    const inventory=coverage(def,snapshot);
    const track=snapshot.timeline?.tracks?.find(t=>t.id==='blocks');
    if(!inventory.known||to>inventory.to||
       (snapshot.timeline.tip_height===raw.to&&snapshot.timeline.tip_hash!==raw.to_hash))
      return unknown(label,raw.state,status,detail+' Checking retained coverage.');
    const rows=ranges(track.retained_coverage.ranges);
    const count=countCovered(rows,[],from,to);
    return measured(label,from,to,count,raw.state,status,
      detail+' Counts verified retained blocks in this range. Pending downloads are excluded.');
  }
  function runProgress(def,snapshot){
    if(def.id==='blocks'&&snapshot.raw_run?.id)return rawProgress(def,snapshot,snapshot.raw_run);
    const document=snapshot.run,record=document?.run;
    if(!document||document.error)return unknown('Run window','unknown','Run status unavailable','No successful current run observation is available.');
    const consumers=record?.consumers;
    if(record&&!Array.isArray(consumers))return unknown('Run window','unknown','Run status unavailable','The current run consumer inventory is unavailable.');
    const consumer=consumers?.find(c=>c.index===def.id);
    if(!consumer){
      const legacy=[snapshot.job,...(snapshot.jobs||[])].find(j=>j&&j.index===def.id&&!['complete','cancelled'].includes(j.state));
      return legacy?unknown('Run window','legacy','Legacy job','This job does not expose the selected-chain anchors needed for a trustworthy run percentage.'):null;
    }
    if(consumer.state==='off'||consumer.admission_state==='off')return null;
    const selection=record.request?.consumers?.find(c=>c.index===def.id),live=selection?.live===true&&record.request?.out==null;
    const outcomes={complete:'Completed',complete_with_errors:'Completed with errors',cancelled:'Cancelled',failed:'Failed'};
    const last=Object.hasOwn(outcomes,record.state),label=last?'Last run':live?'Live window':'Run window';
    const recipe=def.savedRecipe===true;
    if(recipe){
      const binding=consumer.recipe_binding;
      const identities=[consumer.recipe_semantic_hash,binding?.semantic_hash,def.semantic_hash].filter(v=>v!=null&&v!=='');
      if(!def.revision||def.revision!==consumer.recipe_revision||binding?.recipe_revision&&binding.recipe_revision!==def.revision||
         binding?.index&&binding.index!==def.id||identities.some(v=>!hash(v)||v!==identities[0]))
        return unknown(label,'stale','Recipe changed','This run belongs to a different recipe revision or definition.');
    }
    if(def.locked===true||consumer.admission_state==='blocked'||['blocked','needs_prerequisite','rebuild_required'].includes(consumer.state))return unknown(label,'blocked','Blocked',consumer.reason||'The consumer does not have an admitted processing window.');
    if(def.id==='address-state'||['snapshot_projection','checkpoint_projection'].includes(consumer.range_mode))return unknown(label,'snapshot','Snapshot state','This consumer projects a checkpoint rather than scanning a block range.');
    if(!(recipe&&consumer.range_mode==='sparse')&&!['contiguous_append','complete_prefix','continuous_prefix'].includes(consumer.range_mode))return unknown(label,'sparse','Sparse work','A highest saved height does not establish completed blocks across a sparse processing window.');
    // The run endpoint has no inventory observation. For a saved recipe its
    // processing cursor is meaningful independently of the coverage scan.
    if((recipe?snapshot.observation?.run_chain_current===false:snapshot.observation?.run_chain_current!==true)||!hash(record.target_hash)||!height(record.target_height)||invalidChain(consumer.source_chain_state)||invalidChain(consumer.saved_coverage_state))return unknown(label,'stale','Chain changed','The run target and committed anchors must match the selected local chain before progress can be shown.');
    const tip=snapshot.observation?.details_chain_current===true?snapshot.timeline:null;
    if((tip?.tip_known===true&&record.target_height===tip.tip_height&&record.target_hash.toLowerCase()!==String(tip.tip_hash).toLowerCase())||(consumer.height===record.target_height&&hash(consumer.block_hash)&&consumer.block_hash.toLowerCase()!==record.target_hash.toLowerCase()))return unknown(label,'stale','Chain changed','The reported hashes disagree at the same selected-chain height.');
    const from=consumer.from,to=consumer.to;
    if(!height(from)||!height(to)||to>record.target_height)return unknown(label,'unknown','Scope unknown','The admitted consumer window is unavailable or does not match the run target.');
    if(from>to)return unknown(label,'not-applicable','No applicable blocks','This consumer has no applicable blocks in the admitted window.');
    if(live&&!last&&to!==record.target_height)return unknown(label,'waiting','Live target advancing','The live consumer window is being updated to the current run target.');
    if(!selection||selection.armed!==true&&selection.live!==true||!['ready','running','waiting','waiting_for_consumer','paused','pausing','complete','cancelled','failed'].includes(consumer.state)||(!last&&!['running','waiting','paused','pausing'].includes(record.state)))return unknown(label,'unknown','Run status unavailable','An admitted consumer and known run state are required.');
    const paused=['paused','pausing'].includes(record.state)||['paused','pausing'].includes(consumer.state);
    const finished=Object.hasOwn(outcomes,consumer.state);
    const state=last?record.state:finished?consumer.state:paused?'paused':live?'live':consumer.state;
    const statusLabel=last?outcomes[record.state]:consumer.state==='complete'?'Window complete':
      finished?outcomes[consumer.state]:paused?'Paused':live?'Live window':consumer.state.startsWith('waiting')?'Waiting':'Running';
    if(recipe){
      // Workbench Next verifies and skips already-published units without
      // incrementing reused_blocks. Only the cursor measures the scan position.
      const cursor=consumer.height;
      if(!Number.isSafeInteger(cursor)||cursor<-1||cursor>to||cursor!==-1&&cursor<from-1)
        return unknown(label,'unknown','Position unavailable','The reported position is outside the recipe window.');
      if(height(consumer.next_required_height)&&consumer.next_required_height>=from&&consumer.next_required_height<=cursor)
        return unknown(label,'partial','Earlier work pending','The next required block is behind the reported position.');
      const completed=Math.max(0,cursor-from+1);
      const detail='Processing position in this recipe window. This includes blocks passed on resume. Saved coverage is measured separately.';
      return {...measured(label,from,to,completed,state,statusLabel,detail),
        height:completed?cursor:null,added:height(consumer.added_blocks)?consumer.added_blocks:null,
        reused:height(consumer.reused_blocks)?consumer.reused_blocks:null};
    }
    const committed=consumer.height;
    if(!Number.isSafeInteger(committed)||committed<-1||committed>=Number.MAX_SAFE_INTEGER)return unknown(label,'unknown','Commitment unknown','A committed processing boundary is unavailable.');
    if(height(consumer.next_required_height)&&consumer.next_required_height>=from&&consumer.next_required_height<=Math.min(committed,to))return unknown(label,'partial','Earlier work pending','The next required block is inside the saved prefix. The highest checkpoint does not measure completion of this enrichment or replay window.');
    if(committed>=from&&(!hash(consumer.block_hash)||!hash(consumer.commitment)))return unknown(label,'unknown','Commitment unknown','The saved block hash and durable commitment are required; staged work is excluded.');
    if(committed<from&&committed!==-1&&committed!==from-1&&!hash(consumer.block_hash))return unknown(label,'unknown','Commitment unknown','The saved boundary does not establish an empty admitted window.');
    const completed=Math.max(0,Math.min(committed,to)-from+1);
    return measured(label,from,to,completed,state,statusLabel,last?'Committed blocks in the saved run window. This run is no longer active; staged blocks are excluded.':live?'Committed blocks in this bounded live window. The target can advance; this is not completion of live indexing.':'Committed blocks in the admitted run window. Staged blocks and aggregate index coverage are excluded.');
  }
  function describe(definition,snapshot,options={}){
    const def=definition||{},value=snapshot||{},observation=value.observation;
    if(def.id==='headers'&&!def.locked&&options.healthy!==false&&!value.error&&!observation?.progress_error){
      const current=headerProgress(value);if(current)return {coverage:current,run:null};
    }
    const relevantError=(value.errors||[]).some(error=>typeof error==='string'&&(error.startsWith(def.id+':')||/^(live|run|browse|queue):/i.test(error)||(def.id?.startsWith('bitmap-')&&/^Bitmap profiles:/i.test(error))||(def.id==='blocks'&&/^Blocks migration:/i.test(error))));
    if(options.healthy===false||!snapshot||value.error||relevantError||observation?.progress_error||observation?.details_error){
      return {coverage:unknown('Indexed coverage','unavailable','Status unavailable','A successful local status observation is required.'),run:unknown('Run window','unavailable','Status unavailable','Current run status could not be observed.')};
    }
    const own=coverage(def,value);
    return {coverage:def.id==='blocks'&&!def.locked?withEarlierArchive(own,value):own,run:runProgress(def,value)};
  }
  return {describe,runProgress,detailsAgeSeconds,headerProgress};
});
