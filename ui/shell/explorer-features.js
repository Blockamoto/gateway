'use strict';
// Read-only presentation of existing gates, providers and saved coverage.
// This module never fetches, scans, arms a track or derives new Bitcoin facts.
(function(root,factory){const api=factory();if(typeof module==='object'&&module.exports)module.exports=api;if(root)root.GatewayExplorerFeatures=api;})(typeof window==='object'?window:null,function(){
  const validRanges=rows=>(rows||[]).filter(r=>Number.isSafeInteger(r.from)&&Number.isSafeInteger(r.to)&&r.from>=0&&r.to>=r.from);
  const scope=rows=>{rows=validRanges(rows);if(!rows.length)return 'Only where existing evidence answers the query; gaps remain unknown.';const first=Math.min(...rows.map(r=>r.from)),last=Math.max(...rows.map(r=>r.to));return rows.length===1?'Saved coverage: blocks '+first.toLocaleString('en-GB')+'–'+last.toLocaleString('en-GB')+'.':'Saved ranges between blocks '+first.toLocaleString('en-GB')+' and '+last.toLocaleString('en-GB')+'; gaps remain unknown.';};
  function project(status={}){
    const providers=status.providers||[],defs=status.definitions||[],tracks=status.timeline?.tracks||[];
    const gate=id=>{const d=defs.find(d=>d.id===id);return d?d.locked!==true:null;};
    const usable=id=>providers.filter(p=>p.id===id&&p.queryable===true&&p.readiness!=='locked');
    const blockSources=providers.filter(p=>p.id==='blocks');
    const demand=blockSources.some(p=>p.on_demand===true||typeof p.on_demand!=='boolean'&&p.readiness==='connected_peers_fetch_on_demand');
    const local=tracks.find(t=>t.id==='blocks')?.sources||[];
    const archive=local.find(s=>s.id==='gateway-readonly'&&s.kind==='local_raw_blocks');
    const bodyRanges=validRanges([...blockSources.filter(p=>p.queryable===true&&['gateway_cache','core_mount'].includes(p.provider)).flatMap(p=>p.coverage||[]),...local.filter(s=>s.kind==='local_raw_blocks'&&(s!==archive||s.verification==='catalog_header_match')).flatMap(s=>s.ranges||[])]);
    const bodies=bodyRanges.length>0;
    const headers=usable('headers').length>0||status.timeline?.tip_known===true;
    const borrowed=archive?.verification==='catalog_header_match'&&archive.ranges?.length>0;
    const checking=archive?.verification==='checking';
    const sourceState=demand&&headers?'on-demand':bodies&&headers?'scoped':checking?'checking':'needs-source';
    const sourceScope=sourceState==='on-demand'?'A connected source can be asked for the known block. That particular body may still be unavailable.':sourceState==='scoped'?(borrowed?'Includes the earlier Gateway archive (read-only). ':'')+scope(bodyRanges):archive?.note||'Connect a block source or use a body already saved locally. Checked chain information is also needed.';
    const out=[],add=(id,name,state,need,onDemand,detail,index)=>out.push({id,name,state,need,onDemand,detail,index});
    const sourceFeature=(id,name,detail,index='blocks')=>add(id,name,gate('blocks')===false?'unavailable':gate('blocks')===null&&!defs.length?'checking':sourceState,'A block height or hash and a verified block source.',demand?'Yes — when the requested block is obtainable.':bodies?'Within saved body coverage.':checking?'Checking the earlier archive.':'Needs a block source.',detail+' '+sourceScope,index);
    sourceFeature('block-browsing','Browse blocks','Open a block by its height or hash.');
    sourceFeature('known-transaction','Browse a transaction, input or output','A known block-and-position address already gives the retrieval location.');
    sourceFeature('output-address','Read an output’s destination','Read the payment destination or script type directly from the output.');
    return out;
  }
  const labels={ready:'Ready',snapshot:'Ready at a saved block',scoped:'Ready in saved coverage','on-demand':'Available on demand','needs-index':'Needs an index or coverage','needs-source':'Needs a block source','needs-evidence':'Needs verified evidence',unavailable:'Unavailable in this version',checking:'Checking capabilities'};
  return Object.freeze({project,labels});
});
