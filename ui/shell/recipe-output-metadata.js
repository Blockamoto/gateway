(function(global){
  'use strict';
  const pageSize=25,marker='bitcoin.reveal.metadata_hex';

  // Eligibility comes from the compiled write contract, never a column name or
  // the apparent contents of a string. Parse only to retrieve the exact string;
  // computed row JSON remains untouched in the Output table.
  function eligibleValues(row,schema){
    const contract=(schema||[]).find(item=>item.name===row.table);
    if(!contract||typeof row.value_json!=='string')return [];
    let value;
    try{value=JSON.parse(row.value_json);}catch(_){return [];}
    if(!value||typeof value!=='object'||Array.isArray(value))return [];
    const seen=new Set();
    return (contract.columns||[]).filter(column=>{
      if(column.inspect_as!==marker||seen.has(column.name)||!Object.prototype.hasOwnProperty.call(value,column.name)||typeof value[column.name]!=='string')return false;
      seen.add(column.name);return true;
    }).map(column=>({column:column.name,hex:value[column.name]}));
  }

  function mount(container,{request,isCurrent=()=>true}){
    const doc=container.ownerDocument,win=doc.defaultView;
    const make=(tag,text,id)=>{
      const element=doc.createElement(tag);
      if(text!==undefined)element.textContent=text;
      if(id)element.id='recipe-output-metadata-'+id;
      return element;
    };
    const button=(text,id)=>{const element=make('button',text,id);element.type='button';return element;};
    container.id='recipe-output-metadata';container.classList.add('recipe-output-metadata');
    container.hidden=true;container.setAttribute('role','region');container.setAttribute('aria-labelledby','recipe-output-metadata-title');
    const header=make('div'),title=make('h3','Inscription metadata','title'),close=button('Close metadata','close');
    title.tabIndex=-1;header.className='recipe-output-metadata-header';header.append(title,close);
    const provenance=make('p',undefined,'provenance'),status=make('p',undefined,'status');
    status.setAttribute('role','status');status.setAttribute('aria-live','polite');
    const byteDetails=make('details'),byteSummary=make('summary','Exact metadata bytes');
    const byteLabel=make('label','Whole metadata value as hexadecimal'),hex=make('textarea',undefined,'hex');
    hex.readOnly=true;hex.rows=3;hex.spellcheck=false;byteLabel.append(hex);
    const copy=button('Copy exact bytes','copy'),copyStatus=make('span',undefined,'copy-status');copyStatus.setAttribute('role','status');
    const byteNote=make('p','These are the original bytes carried by this computed row. Copy keeps the whole hexadecimal string, including when a decoded preview is shortened.');
    byteDetails.append(byteSummary,byteLabel,copy,copyStatus,byteNote);
    const actions=make('div'),cancel=button('Cancel inspection','cancel'),retry=button('Retry inspection','retry');
    actions.className='recipe-output-metadata-actions';actions.append(cancel,retry);cancel.hidden=retry.hidden=true;
    const breadcrumbs=make('nav',undefined,'breadcrumbs');breadcrumbs.setAttribute('aria-label','Metadata path');
    const selected=make('section',undefined,'node'),children=make('ol',undefined,'children');
    children.setAttribute('aria-label','CBOR entries');
    const pages=make('div'),previous=button('Previous entries','previous'),next=button('Next entries','next'),page=make('span',undefined,'page');
    pages.className='recipe-output-metadata-pages';pages.append(previous,page,next);pages.hidden=true;
    const limits=make('p','Values keep their CBOR type. Map entries retain their order and duplicate or non-text keys. Children are shown 25 at a time; the decoder also enforces byte, item and depth limits.','limits');
    container.append(header,provenance,byteDetails,status,actions,breadcrumbs,selected,children,pages,limits);
    let snapshot=null,controller=null,epoch=0,view=null,path=[],labels=[],offset=0,trigger=null;
    function stop(){++epoch;controller?.abort();controller=null;cancel.hidden=true;container.removeAttribute('aria-busy');}
    function clearTree(){view=null;breadcrumbs.replaceChildren();selected.replaceChildren();children.replaceChildren();pages.hidden=true;}
    function invalidate(){stop();snapshot=null;path=[];labels=[];offset=0;trigger=null;clearTree();hex.value='';provenance.textContent=status.textContent=copyStatus.textContent='';retry.hidden=true;container.hidden=true;}
    function dismiss(){const returnTo=trigger;invalidate();if(returnTo?.isConnected)returnTo.focus();}
    close.onclick=dismiss;
    container.addEventListener('keydown',event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();dismiss();}});
    function typeLabel(value){
      const names={unsigned:'Unsigned integer',negative:'Negative integer',bytes:'Byte string',text:'Text string',array:'Array',map:'Map',tag:'Tagged value',bool:'Boolean',null:'Null',undefined:'Undefined',float:'Floating-point number',simple:'Simple value'};
      return names[value.type]||value.type||'Unknown type';
    }
    function paint(reply,focus){
      view=reply;path=Array.isArray(reply.path)?reply.path:[];offset=reply.offset||0;
      breadcrumbs.replaceChildren();
      const root=button('Metadata root');root.onclick=()=>navigate([],[],0);breadcrumbs.append(root);
      if(!path.length)root.setAttribute('aria-current','location');
      path.forEach((segment,index)=>{
        breadcrumbs.append(make('span','›'));
        const crumb=button(labels[index]||JSON.stringify(segment));
        crumb.onclick=()=>navigate(path.slice(0,index+1),labels.slice(0,index+1),0);
        if(index===path.length-1)crumb.setAttribute('aria-current','location');
        breadcrumbs.append(crumb);
      });
      selected.replaceChildren();
      const value=reply.node||{},heading=make('h4',typeLabel(value));heading.tabIndex=-1;heading.dataset.metadataType=value.type||'';
      selected.append(heading,make('pre',value.display||''));
      const traits=[];
      if(value.indefinite)traits.push('Indefinite-length encoding');
      if(value.tag!==undefined)traits.push('CBOR tag '+value.tag);
      if(value.float_width)traits.push(value.float_width+'-bit float · exact bits '+value.float_bits);
      if(traits.length)selected.append(make('p',traits.join(' · ')));
      const raw=make('details');raw.append(make('summary','Selected value encoding · '+value.raw_bytes+' bytes'),make('pre',value.raw_hex||''));
      if(value.raw_truncated)raw.append(make('p','This selected-value encoding preview is shortened. The whole original metadata bytes remain available above.'));
      selected.append(raw);
      children.replaceChildren();children.start=offset+1;
      (reply.children||[]).forEach((child,index)=>{
        const item=make('li'),position=offset+index,entry=make('div');
        entry.className='recipe-output-metadata-entry';
        const label=value.type==='map'?'Entry '+(position+1)+' · '+child.label:child.label;
        const open=button(label);open.className='recipe-output-metadata-child';
        open.dataset.metadataSegment=JSON.stringify(child.segment);open.dataset.metadataPart='value';
        open.append(make('span',typeLabel(child)),make('small',child.display));
        open.setAttribute('aria-label',label+' · '+typeLabel(child)+' · '+child.display);
        open.onclick=()=>navigate([...path,child.segment],[...labels,label],0);
        entry.append(open);
        if(child.key_segment!==undefined){
          const key=button('Inspect key');key.dataset.metadataSegment=JSON.stringify(child.key_segment);key.dataset.metadataPart='key';
          key.setAttribute('aria-label','Inspect key for entry '+(position+1)+' · '+child.label);
          key.onclick=()=>navigate([...path,child.key_segment],[...labels,'Key '+(position+1)+' · '+child.label],0);
          entry.append(key);
        }
        item.append(entry);children.append(item);
      });
      pages.hidden=!reply.total_children;
      page.textContent=reply.total_children?'Entries '+(offset+1)+'–'+(offset+(reply.children||[]).length)+' of '+reply.total_children:'';
      previous.disabled=offset===0;next.disabled=reply.next_offset==null;
      status.textContent='Decoded from this row’s exact metadata bytes. Numeric values use the decoder’s text, preserving large integers.';
      retry.hidden=true;
      if(focus){heading.focus();heading.scrollIntoView({block:'nearest'});}
    }
    async function navigate(nextPath,nextLabels,nextOffset,focus=true){
      if(!snapshot||!isCurrent()){invalidate();return;}
      const initiatingFocus=doc.activeElement;
      stop();clearTree();path=nextPath;labels=nextLabels;offset=nextOffset;
      const current=snapshot,ticket=epoch;
      if(current.hex===''){status.textContent='This metadata tag is present but empty: zero bytes, with no CBOR value to decode.';retry.hidden=true;return;}
      if(!/^(?:[0-9a-fA-F]{2})+$/.test(current.hex)){status.textContent='These metadata bytes are not a complete hexadecimal string. No CBOR value was decoded.';retry.hidden=true;return;}
      const pending=new AbortController();controller=pending;cancel.hidden=false;retry.hidden=true;container.setAttribute('aria-busy','true');
      status.textContent='Reading this CBOR value…';
      const body={action:'inspect_value',metadata_hex:current.hex,path:nextPath,offset:nextOffset,limit:pageSize};
      if(current.hash)body.metadata_sha256=current.hash;
      try{
        const reply=await request('/metadata',body,{signal:pending.signal});
        if(ticket!==epoch||snapshot!==current)return;
        if(!isCurrent()){invalidate();return;}
        current.hash=reply.metadata_sha256;
        paint(reply,focus&&(doc.activeElement===initiatingFocus||doc.activeElement===doc.body));
      }catch(error){
        if(ticket!==epoch||snapshot!==current)return;
        if(!isCurrent()){invalidate();return;}
        const reason=error?.message||'The decoder is unavailable.';
        const prefix=/budget|exceeds?.*limit|within the .*byte limit|limit between/i.test(reason)?'Inspection limit reached; validity has not been determined. ':/CBOR|valid.*hex/i.test(reason)?'These bytes could not be decoded as a complete CBOR value. ':'Metadata inspector unavailable. ';
        status.textContent=prefix+reason+' The original bytes remain available.';retry.hidden=false;
      }finally{
        if(controller===pending){controller=null;cancel.hidden=true;container.removeAttribute('aria-busy');}
      }
    }
    previous.onclick=()=>navigate(path,labels,Math.max(0,offset-pageSize));
    next.onclick=()=>{if(view?.next_offset!=null)navigate(path,labels,view.next_offset);};
    retry.onclick=()=>navigate(path,labels,offset);
    cancel.onclick=()=>{stop();clearTree();status.textContent='Inspection cancelled. The original bytes are still available.';retry.hidden=false;retry.focus();};
    copy.onclick=async()=>{
      const current=snapshot;if(!current)return;
      try{
        if(!win.navigator.clipboard?.writeText)throw new Error('Clipboard unavailable');
        await win.navigator.clipboard.writeText(current.hex);
        if(snapshot===current)copyStatus.textContent='Exact whole metadata bytes copied as hexadecimal.';
      }catch(_){
        if(snapshot===current){
          byteDetails.open=true;
          if(doc.activeElement===copy){hex.focus();hex.select();copyStatus.textContent='Press Ctrl+C (or Command+C) to copy the selected exact bytes.';}
          else copyStatus.textContent='Clipboard unavailable. Select the exact bytes above and copy them.';
        }
      }
    };
    return {invalidate,close:dismiss,open(value,opener){
      if(!isCurrent()){invalidate();return;}
      invalidate();snapshot={hex:value.hex,hash:''};trigger=opener||null;
      provenance.textContent=value.label+(value.provenance?' · '+value.provenance:'');
      hex.value=value.hex;byteDetails.open=false;container.hidden=false;
      title.focus();title.scrollIntoView({block:'nearest'});
      navigate([],[],0,false);
    }};
  }
  global.GatewayRecipeOutputMetadata={mount,eligibleValues};
})(typeof window==='undefined'?globalThis:window);
