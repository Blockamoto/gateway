// Read only the self-contained records saved by whole Alchemy bottles.
// Child tables are materialised on demand. Never fetch missing siblings here.
(function(global){
  'use strict';
  const ops=global.GatewayScriptOpcodes;
  const labels={
    start_sat:'First sat',end_sat:'End (exclusive)',ranges:'Sat ranges',source_outpoint:'Source outpoint',
    source_offset:'Source offset',spending_txid:'Spending transaction ID',block_hash:'Block hash',vout:'Output number',
    winner_count:'Winning claims',final_hash:'Final hash',chain_hash:'Chain hash',registry_hash:'Registry hash',
    header:'Header',transactions:'Transactions',transaction_count:'Transaction count',inputs:'Inputs',outputs:'Outputs',
    witness:'Witness items',txid:'Transaction ID',wtxid:'Witness transaction ID',prev_txid:'Previous transaction ID',
    prev_vout:'Previous output',value_sats:'Amount (sats)',subsidy_sats:'Subsidy (sats)',script_pubkey:'Locking script',
    script_sig:'Input script',previous_hash:'Previous hash',merkle_root:'Merkle root',bits:'Target bits',locktime:'Locktime',
    tx_index:'Transaction',block_size:'Size (bytes)',block_weight:'Weight',opcode:'Opcode',data_length:'Data length'
  };
  const label=k=>Object.hasOwn(labels,k)?labels[k]:k.replaceAll('_',' ').replace(/^./,v=>v.toUpperCase());
  const positions={transactions:'Transaction',inputs:'Input',outputs:'Output',witness:'Witness item'};
  const fmt=v=>typeof v==='number'?v.toLocaleString('en-US',{maximumFractionDigits:20}):v==null?'—':String(v);
  function identify(v){
    if(!v||typeof v!=='object'||Array.isArray(v))return '';
    if(typeof v._alchemy_operation==='string'&&'event' in v){
      const mode=v._alchemy_operation;
      if(mode==='allocation'){
        return (v.event==='remainder'?'Remainder':'Destination '+v.destination)+' · '+fmt(v.length)+(String(v.length)==='1'?' unit':' units');
      }
      if(mode==='colour'&&typeof v.label==='string'&&Number.isSafeInteger(v.length)){
        return label(v.label)+' · '+fmt(v.length)+(v.length===1?' sat':' sats')+' · '+label(String(v.event));
      }
      if(mode==='positions'&&Number.isSafeInteger(v.number))return 'Position '+fmt(v.number)+' · '+label(String(v.location));
      if((mode==='inscriptions'||mode==='positions')&&Number.isSafeInteger(v.inscription_number)){
        const status=v.cursed?'Cursed':v.vindicated?'Vindicated':'Blessed';
        return 'Inscription '+fmt(v.inscription_number)+' · '+status;
      }
      return (Object.hasOwn(global.GatewayAlchemyPresets?.operations||{},mode)?global.GatewayAlchemyPresets.operations[mode].title:label(mode))+' · '+label(String(v.event));
    }
    if(v._alchemy_reader==='json')return 'JSON fields';
    if(v._alchemy_reader==='cbor')return 'CBOR fields';
    if(Array.isArray(v.trace)&&Array.isArray(v.pairs)&&'match_index' in v)return 'Structure match';
    if(v.header&&Array.isArray(v.transactions))return 'Fields';
    if('merkle_root' in v&&'nonce' in v)return 'Header';
    if('difficulty_period' in v&&'height' in v)return 'Derived fields';
    if(Array.isArray(v.inputs)&&Array.isArray(v.outputs))return 'Transaction';
    if('prev_txid' in v&&'prev_vout' in v)return 'Input';
    if('final_hash' in v&&'registry_hash' in v&&'winner_count' in v)return 'Block commitment';
    if('event' in v&&'value_sats' in v)return 'source_outpoint' in v?'Sat movement':'Output change';
    if('ranges' in v&&Array.isArray(v.ranges))return 'Sat ranges';
    if('value_sats' in v&&'script_pubkey' in v)return 'Output';
    if('data_length' in v&&'data' in v)return 'Witness item';
    if('opcode' in v)return 'Script instruction';
    return '';
  }
  function read(value){
    if(typeof value==='string'){
      if(!value.startsWith('{'))return null;
      try{value=JSON.parse(value)}catch{return null}
    }
    return identify(value)?value:null;
  }
  // Decode only typed, uncompressed bodies. Keep the original record intact for export.
  function inscriptionText(record){
    const hex=record.body;
    if(!record.has_body||typeof hex!=='string'||!hex.length||hex.length%2||/[^0-9a-f]/i.test(hex)||
       record.content_encoding||record.pairs.some(pair=>pair?.tag==='09'))return null;
    let media=record.content_type;
    // A custom reader can rename the Ordinals content-type field.
    const [zero,conditional,marker]=record.trace;
    if(!media&&zero?.opcode===0&&conditional?.opcode===99&&marker?.preview==='6f7264'){
      const tag=record.pairs.find(pair=>pair?.tag==='01')?.value;
      if(typeof tag==='string'&&tag.length<=1040&&/^(?:[0-9a-f]{2})+$/i.test(tag))
        media=tag.replace(/../g,byte=>String.fromCharCode(parseInt(byte,16)));
    }
    if(typeof media!=='string')return null;
    const [type,...params]=media.toLowerCase().split(';').map(s=>s.trim());
    if(!/^(?:text\/[\w.+-]+|application\/(?:[\w.+-]+\+)?(?:json|xml))$/.test(type))return null;
    const declarations=params.filter(p=>/^charset\b/.test(p));
    if(declarations.length>1)return null;
    const match=declarations[0]?.match(/^charset\s*=\s*(?:"([\w.-]+)"|([\w.-]+))$/);
    if(declarations.length&&!match)return null;
    let charset=match?.[1]||match?.[2]||'utf-8';
    const bytes=new Uint8Array(hex.length/2);
    for(let i=0;i<bytes.length;i++)bytes[i]=parseInt(hex.slice(2*i,2*i+2),16);
    if(charset==='ascii'||charset==='us-ascii'){
      if(bytes.some(b=>b>127))return null;
      charset='utf-8';
    }
    const wide=charset.match(/^utf-(16|32)(le|be)?$/);
    if(wide){
      const width=Number(wide[1])/8;
      if(bytes.length%width)return null;
      const view=new DataView(bytes.buffer);
      const unit=little=>width===2?view.getUint16(0,little):view.getUint32(0,little);
      const bom=unit(true)===0xfeff?'le':unit(false)===0xfeff?'be':'';
      if((!bom&&!wide[2])||(bom&&wide[2]&&bom!==wide[2]))return null;
      const order=bom||wide[2];
      if(width===4){
        let text='';
        for(let i=bom?4:0;i<bytes.length;i+=4){
          const n=view.getUint32(i,order==='le');
          if(n>0x10ffff||(n>=0xd800&&n<=0xdfff))return null;
          text+=String.fromCodePoint(n);
        }
        return text;
      }
      charset='utf-16'+order;
    }
    try{return new TextDecoder(charset,{fatal:true}).decode(bytes)}catch{return null}
  }
  function mount(host,value,hint,options={}){
    if(options.opcode&&ops?.name(value)){
      const chip=host.ownerDocument.createElement('span');
      chip.textContent=ops.name(value)+' · '+value;
      chip.title=ops.describe(value);host.append(chip);return true;
    }
    const record=read(value);
    if(!record)return false;
    const doc=host.ownerDocument;
    function el(tag,cls,text){
      const node=doc.createElement(tag);
      if(cls)node.className=cls;
      if(text!==undefined)node.textContent=text;
      return node;
    }
    function button(title,fn){
      const b=el('button','bt-button',title);
      b.type='button';
      b.addEventListener('click',e=>{e.stopPropagation();fn()});
      return b;
    }
    function scalar(cell,value){
      const text=fmt(value);
      if(text.length<=36){cell.textContent=text===''?'Empty':text;return}
      const detail=el('details','bt-bytes');
      detail.append(el('summary','',text.slice(0,14)+'…'+text.slice(-10)));
      detail.addEventListener('toggle',()=>{
        if(detail.open&&!detail.querySelector('code'))detail.append(el('code','',text));
      });
      cell.append(detail);
    }
    // Keep the evidence beside the captured values, even for offline results.
    function evidence(){
      const strip=el('div','bt-evidence');
      const tokens=el('div','bt-tokens');
      const detail=el('div','bt-token-info');
      detail.setAttribute('role','status');
      const labels=ops?.names||{0:'OP_FALSE',99:'OP_IF',104:'OP_ENDIF'};
      const roles=['start','tag','value','separator','body','end'];
      const nodes=[];
      // Trace lengths span the entire instruction, including the push prefix.
      const dataSize=t=>Math.max(0,t.length-({76:2,77:3,78:5}[t.opcode]||1));
      function select(i){
        const t=record.trace[i];
        nodes.forEach((n,index)=>n.setAttribute('aria-pressed',String(i===index)));
        const preview=t.preview?(' · '+t.preview+(dataSize(t)>t.preview.length/2?'…':'')):'';
        detail.textContent='Script byte '+fmt(t.offset)+' · Opcode '+fmt(t.opcode)+
          (t.opcode>=1&&t.opcode<=78?' · '+fmt(dataSize(t))+' data bytes':'')+preview+(ops?.describe(t.opcode)?' · '+ops.describe(t.opcode):'');
      }
      for(const [i,t] of record.trace.entries()){
        const role=roles.includes(t.role)?t.role:'token';
        const code=labels[t.opcode]||((t.opcode>=1&&t.opcode<=78)?'Push '+fmt(dataSize(t)):'Op '+fmt(t.opcode));
        const node=button('',()=>select(i));
        node.classList.add('bt-token','bt-'+role);
        node.append(el('small','',role),el('span','',code));
        node.title='Script byte '+fmt(t.offset);
        nodes.push(node);tokens.append(node);
      }
      strip.append(el('strong','','Matched script · starts at byte '+fmt(record.script_offset)),tokens,detail);
      if(nodes.length)select(0);
      if(record.trace_truncated)strip.append(el('small','','Showing the first '+nodes.length+' tokens. The preview limit does not shorten the captured body.'));
      return strip;
    }
    function grid(value,key,depth=0){
      const list=Array.isArray(value),items=list?value:[value],pageSize=25;
      const section=el('div','bt-section');
      if(!items.length){section.append(el('span','bt-empty','No '+label(key).toLowerCase()));return section}
      let start=0;
      const scroller=el('div','bt-scroll'),table=el('table','bt-grid');
      table.setAttribute('aria-label',key?label(key):identify(record));
      scroller.append(table);section.append(scroller);
      const status=el('span');status.setAttribute('role','status');
      const prev=button('Previous',()=>{start-=pageSize;draw()});
      const next=button('Next',()=>{start+=pageSize;draw()});
      if(items.length>pageSize){
        const bar=el('div','bt-page');bar.append(status,prev,next);section.append(bar);
      }
      function draw(){
        const rows=items.slice(start,start+pageSize).map(item=>{
          if(!item||typeof item!=='object')return {value:item};
          if(key==='ranges'&&Array.isArray(item)&&item.length===3)
            return {lower_bound:item[0],end_sat:item[1],direction:item[2]===-1?'Reverse':'Forward',value_sats:item[1]-item[0]};
          if(key==='ranges'&&Array.isArray(item)&&item.length===2)
            return {start_sat:item[0],end_sat:item[1],value_sats:item[1]-item[0]};
          const selected=path[depth];
          return selected?{[selected]:Object.hasOwn(item,selected)?item[selected]:null}:item;
        });
        const keys=[...new Set(rows.flatMap(row=>Object.keys(row)))];
        table.replaceChildren();
        const head=table.createTHead().insertRow(),body=table.createTBody();
        for(const title of [...(list?[positions[key]||'Position']:[]),...keys.map(label)]){
          const th=el('th','',title);th.scope='col';head.append(th);
        }
        rows.forEach((row,i)=>{
          const tr=body.insertRow();
          if(list){
            const pos=el('th','bt-position',fmt(start+i));pos.scope='row';tr.append(pos);
          }
          let tail=tr;
          for(const k of keys){
            const cell=tr.insertCell(),child=Object.hasOwn(row,k)?row[k]:null;
            if(depth===0&&k==='body'&&identify(record)==='Structure match'){
              const decoded=inscriptionText(record);
              if(decoded!==null){
                const text=el('div','bt-inscription',decoded);
                text.dir='auto';
                const raw=el('details','bt-bytes bt-hex');
                raw.append(el('summary','','Hex'));
                raw.addEventListener('toggle',()=>{
                  if(raw.open&&!raw.querySelector('code'))raw.append(el('code','',child));
                });
                cell.append(text,raw);continue;
              }
            }
            if(!child||typeof child!=='object'){scalar(cell,child);continue}
            const array=Array.isArray(child);
            if(array&&!child.length){cell.textContent='0';continue}
            const expanded=el('tr','bt-expanded');expanded.hidden=true;
            tail.after(expanded);tail=expanded;
            const box=expanded.insertCell();box.colSpan=head.cells.length;
            const toggle=button(label(k)+(array?' · '+fmt(child.length):''),()=>{
              if(!box.firstChild)box.append(grid(child,k,depth+1));
              expanded.hidden=!expanded.hidden;
              toggle.setAttribute('aria-expanded',String(!expanded.hidden));
            });
            toggle.setAttribute('aria-expanded','false');cell.append(toggle);
            if(path[depth]===k&&(!list||items.length===1)){
              box.append(grid(child,k,depth+1));expanded.hidden=false;
              toggle.setAttribute('aria-expanded','true');
            }
          }
        });
        prev.disabled=!start;next.disabled=start+pageSize>=items.length;
        status.textContent=fmt(start+1)+'–'+fmt(start+rows.length)+' of '+fmt(items.length);
        scroller.scrollLeft=0;
      }
      draw();return section;
    }
    // Follow only the selected branch. Preserve local positions at each level
    // and paginate every list independently, including large witness stacks.
    const path=Array.isArray(options.path)?options.path:[];
    const root=el('div','bt-record'),content=el('div','bt-content');
    const instruction=identify(record)==='Script instruction'&&ops?.name(record.opcode);
    if(instruction)root.classList.add('bt-script');
    const title=instruction?instruction+' · '+(record.error?'Malformed push':ops.describe(record.opcode)):options.title||identify(record);
    function instructionDetails(){
      const box=el('div','bt-instruction');
      const hex=n=>n.toString(16).padStart(2,'0');
      const op=record.opcode;
      if(!path.length||path[0]==='opcode'){
        box.append(el('strong','',instruction+' · '+op+' · 0x'+hex(op)));
      }
      if(record.error){
        box.append(el('div','bt-warning','Incomplete push. The remaining bytes are shown without interpreting them as instructions.'));
        if(typeof record.remainder==='string'){
          const remaining=el('div');scalar(remaining,record.remainder);box.append(remaining);
        }
      }else if(typeof record.push==='string'&&(!path.length||path[0]==='push')){
        const data=record.push,size=data.length/2;
        const pushed=el('details','bt-pushed');
        pushed.append(el('summary','','Pushed data · '+fmt(size)+(size===1?' byte':' bytes')));
        if(op>=76&&op<=78){
          const width=1<<(op-76);
          const prefix=Array.from({length:width},(_,i)=>hex((size>>>(8*i))&255)).join(' ');
          pushed.append(el('div','','Length prefix · '+prefix));
        }
        if(size>0&&size<=4096&&/^(?:[0-9a-f]{2})+$/i.test(data)){
          try{
            const text=new TextDecoder('utf-8',{fatal:true}).decode(Uint8Array.from(data.match(/../g),v=>parseInt(v,16)));
            if(text&&!/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/.test(text))pushed.append(el('div','bt-inscription','UTF-8 · '+text));
          }catch{} // Binary data remains available exactly as pushed.
        }
        pushed.append(el('code','',size?data:'Empty byte string'));
        pushed.open=true;box.append(pushed);
      }else if(path.length&&path[0]!=='opcode'){
        box.append(el('div','',fmt(record[path[0]])));
      }
      return box;
    }
    const toggle=button(title,()=>show(content.hidden));
    function show(open){
      if(open&&!content.firstChild){
        if(instruction)content.append(instructionDetails());
        else if(identify(record)==='Structure match'&&!path.length){
          const {trace,trace_truncated,diagnostics,pairs,body,body_length,has_body,txid,height,tx_index,
            input_index,item_index,token_index,match_index,script_offset,...fields}=record;
          const source={height,txid,tx_index,input_index,item_index,token_index,script_offset};
          if(diagnostics?.length)content.append(el('div','bt-warning',diagnostics.join(' · ')));
          const origin=Object.hasOwn(fields,'source')?'_source':'source';
          content.append(grid({...fields,body_length,body:has_body?body:null,match_index,pairs,[origin]:source},''));
          if(trace.length)content.append(evidence());
        }else if(record._alchemy_operation){
          const {_alchemy_operation,...fields}=record;
          content.append(grid(fields,''));
        }else if(record._alchemy_reader==='json'||record._alchemy_reader==='cbor'){
          const {_alchemy_reader,...fields}=record;
          content.append(grid(fields,''));
        }else content.append(grid(record,''));
      }
      content.hidden=!open;toggle.setAttribute('aria-expanded',String(open));
    }
    root.append(toggle,content);host.append(root);show(!!options.open);
    return true;
  }
  global.GatewayBottleTable={mount,read};
})(window);
