'use strict';
// A table or a one-column view always points at an existing workbook level.
// Only the view definition is persisted. No query results or source pins.
(function(host){
  const levels=['blocks','headers','transactions','inputs','outputs','witnesses','script'];
  const names={blocks:'Blocks',headers:'Headers',transactions:'Transactions',inputs:'Inputs',
    outputs:'Outputs',witnesses:'Witness items',script:'Script tokens'};
  const positions=[['height','Block'],['tx_index','TX'],['input_index','Input'],['output_index','Output'],
    ['item_index','Witness'],['token_index','Token'],['occurrence','Occurrence'],['transaction_ordinal','Transaction ordinal'],
    ['txid','TX ID'],['block_hash','Block hash']];
  const coordinate=new Set(positions.map(([k])=>k));
  const keys={blocks:['height','block_hash'],headers:[],transactions:['tx_index','txid'],inputs:['input_index'],
    outputs:['output_index'],witnesses:['item_index'],script:['token_index']};
  const groupOf=table=>host.GatewayChildTracks.group(table);
  function catalogue(model){
    const rows=model.fields(),at=group=>rows.filter(r=>r.group===group);
    const native=levels.map(group=>({group,name:names[group],fields:at(group)}));
    const children=(host.GatewayTableChildren?.list()||[]).map(child=>{
      const group=groupOf(child);
      return {group,name:child.name,child,fields:at(group)};
    });
    return [...native,...children];
  }
  function choose(doc,group,focus='',scope=null){
    doc.dispatchEvent(new host.CustomEvent('gateway:open-global',{detail:{group,focus,scope}}));
  }
  // An explicit tab for each requested projection. Names alone can collide
  // across native levels, user-defined tables and custom fields.
  function describe(items,group,focus=''){
    const table=items.find(x=>x.group===group);
    if(!table)return;
    const field=focus&&table.fields.find(x=>x.track===focus);
    if(focus&&!field)return;
    const id=focus?'field:'+JSON.stringify([group,focus]):table.child?'saved:'+table.name:'global:'+group;
    return {...table,id,focus,field,caption:focus?table.name+' · '+field.label:table.name};
  }
  const storageKey='gateway.table.views.v2'+(host.GatewayChildTracks?.namespace||'');
  function tabs(model,notify){
    const list=()=>catalogue(model);
    let views=[],active='';
    try{
      const stored=JSON.parse(host.localStorage.getItem(storageKey));
      if(Array.isArray(stored?.views)){
        views=stored.views.filter(v=>typeof v?.group==='string'&&typeof v?.focus==='string').slice(0,256);
        active=stored.active;
      }else{
        const old=JSON.parse(host.localStorage.getItem('gateway.table.open.v1'+(host.GatewayChildTracks?.namespace||'')));
        if(Array.isArray(old?.tabs)){
          const items=list();
          for(const name of old.tabs){
            const t=items.find(t=>t.child&&t.name===name);
            if(t)views.push({group:t.group,focus:''});
          }
          if(old.active)active='saved:'+old.active;
        }
      }
    }catch{}
    const get=(group,focus)=>describe(list(),group,focus);
    const current=()=>{
      const items=list(),found=new Map();
      for(const {group,focus} of views){
        const def=describe(items,group,focus);
        if(def)found.set(def.id,def);
      }
      return found;
    };
    const persist=(id='')=>{
      active=id;
      try{host.localStorage.setItem(storageKey,JSON.stringify({views,active}));}
      catch{notify('This browser could not remember the open tabs.',true);}
    };
    function add(view){
      if(!views.some(v=>v.focus===view.focus&&v.group===view.group)){
        if(views.length>=256){
          views=Array.from(current().values(),({group,focus})=>({group,focus}));
          if(views.length>=256)throw Error('Close a table tab before opening another.');
        }
        views.push({group:view.group,focus:view.focus});
      }
    }
    function close(view){
      views=views.filter(v=>v.group!==view.group||v.focus!==view.focus);
      persist();
    }
    return {get,add,close,persist,current,list,active:()=>active};
  }

  function browser({doc,model,close}){
    const root=doc.createElement('section');root.id='tf-global-browser';
    const heading=doc.createElement('strong');heading.textContent='Browse indexed data';
    const group=doc.createElement('select'),field=doc.createElement('select');
    const label=(name,control,id)=>{
      const box=doc.createElement('label');box.textContent=name;control.id='tf-global-'+id;
      box.append(control);return box;
    };
    const go=doc.createElement('button');go.type='button';go.id='tf-global-open';go.className='tf-primary';go.textContent='Open';
    root.append(heading,label('Table',group,'group'),label('View',field,'field'),go);
    const fields=()=>{
      const table=catalogue(model).find(t=>t.group===group.value);
      field.replaceChildren(new Option('All fields',''));
      for(const f of table?.fields||[])field.append(new Option(f.label,f.track));
    };
    const refresh=()=>{
      const before=group.value,track=field.value;
      group.replaceChildren();
      for(const table of catalogue(model)){
        const label=table.child?table.name+' · '+names[table.child.parent]:table.name;
        group.append(new Option(label,table.group));
      }
      if([...group.options].some(o=>o.value===before))group.value=before;
      fields();
      if([...field.options].some(o=>o.value===track))field.value=track;
    };
    group.onchange=fields;
    go.onclick=()=>{close();choose(doc,group.value,field.value);};
    return {root,refresh};
  }
  const fieldKey=(group,k)=>keys[group]?.includes(k)?group+'.'+k:'position:'+k;
  const exact=(key,value)=>{
    const bound={kind:typeof value==='number'?'integer':'text',value:String(value)};
    return {key,lower:bound,upper:bound};
  };
  const namesOfPosition={tx_index:'TX',input_index:'Input',output_index:'Output',item_index:'Witness',token_index:'Token'};
  function relations(view,{position:r,values:v},tables){
    const links=[],source=view.child?.parent||view.group;
    const add=(name,group,scope)=>links.push({name,group,scope});
    const block={height:r.height,block_hash:r.block_hash};
    const ref=['Block '+r.height.toLocaleString('en-US')];
    const loc={...block};
    const here=(name,group,extra={})=>{
      const ancestor={...loc,...extra},where=[];
      for(const [k,value] of Object.entries(ancestor)){
        if(k==='height')continue;
        where.push(exact(fieldKey(group,k),value));
      }
      add(name,group,{label:ref.join(' › '),from:r.height,to:r.height,where});
    };
    if(source!=='blocks'||view.child||view.focus)here('Block','blocks');
    if(source!=='headers')here('Header','headers');
    if(r.tx_index==null)here('Transactions','transactions');
    else{
      loc.tx_index=r.tx_index;
      if(r.txid)loc.txid=r.txid;
      ref.push('TX '+r.tx_index);
      if(source!=='transactions'||view.child||view.focus)here('Transaction','transactions');
      if(source!=='inputs'||view.child||view.focus)here('Inputs in TX','inputs');
      if(source!=='outputs'||view.child||view.focus)here('Outputs in TX','outputs');
      if(r.input_index!=null){
        loc.input_index=r.input_index;ref.push('Input '+r.input_index);
        if(source!=='inputs'||view.child||view.focus)here('This input','inputs');
        if(source!=='witnesses'||view.child||view.focus)here('Witness items','witnesses');
      }
      if(r.output_index!=null){
        loc.output_index=r.output_index;ref.push('Output '+r.output_index);
        if(source!=='outputs'||view.child||view.focus)here('This output','outputs');
      }
      if(r.item_index!=null){
        loc.item_index=r.item_index;ref.push('Witness '+r.item_index);
        if(source!=='witnesses'||view.child||view.focus)here('This witness item','witnesses');
      }
      if(source!=='script'&&(r.input_index!=null||r.output_index!=null))here('Script tokens','script');
      if(r.token_index!=null){loc.token_index=r.token_index;ref.push('Token '+r.token_index);}
    }
    if(r.output_index!=null&&r.txid){
      const where=[exact('inputs.prev_txid',r.txid),exact('inputs.prev_vout',r.output_index)];
      add('Spending inputs','inputs',{label:'Spending '+r.txid+':'+r.output_index,where,relation:'spend'});
    }
    const prev=v['inputs.prev_txid'],n=v['inputs.prev_vout']?.$integer??v['inputs.prev_vout'];
    if(source==='inputs'&&typeof prev==='string'&&/^[0-9a-f]{64}$/.test(prev)&&!/^0+$/.test(prev)&&n!=null){
      const where=[exact('position:txid',prev),exact('outputs.output_index',Number(n))];
      add('Referenced output','outputs',{label:'Output '+prev+':'+n,where,relation:'output'});
    }
    if(source==='blocks'||source==='headers'){
      here('Inputs in block','inputs');here('Outputs in block','outputs');
    }
    for(const table of tables){
      if(!table.child||table.group===view.group&&!view.focus)continue;
      const at=table.child.parent;
      const ancestors=at==='script'?['transactions','inputs','outputs','witnesses','script']:
        at==='witnesses'?['transactions','inputs','witnesses']:[at,'transactions'];
      if(!['blocks','headers'].includes(source)&&(!ancestors.includes(source)||at==='blocks'))continue;
      const within={...loc};delete within.txid;
      add(table.name,table.group,{label:ref.join(' › '),within,from:r.height,to:r.height});
    }
    return links;
  }
  function typeOf(field){
    if(field?.position)return /^(txid|block_hash)$/.test(field.field)?'text':'integer';
    if(field?.child||field?.track.startsWith('custom:'))return 'text';
    if(['has_witness','coinbase','script_candidate','is_push'].includes(field?.field))return 'boolean';
    return ['block_hash','previous_hash','merkle_root','txid','wtxid','prev_txid','script_sig','script_pubkey','data','token_bytes','error'].includes(field?.field)?'text':'integer';
  }
  host.GatewayGlobalTables={catalogue,choose,tabs,browser,positions,coordinate,relations,typeOf,groupOf};
})(window);
