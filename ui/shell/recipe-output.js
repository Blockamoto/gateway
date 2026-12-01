(function(global){
  'use strict';

  function node(doc,tag,text,cls){
    const element=doc.createElement(tag);
    if(text!==undefined)element.textContent=text;
    if(cls)element.className=cls;
    return element;
  }

  function displayValue(value){
    if(typeof value==='string')return value;
    if(value===null)return 'null';
    if(value===undefined)return 'Unknown';
    return JSON.stringify(value,null,2);
  }

  function table(doc,headings,rows){
    const wrap=node(doc,'div',undefined,'recipe-output-table');
    const element=node(doc,'table'),head=element.createTHead().insertRow();
    for(const heading of headings){
      const th=node(doc,'th',heading);
      th.scope='col';head.append(th);
    }
    const body=element.createTBody();
    for(const row of rows){
      const tr=body.insertRow();
      for(const value of row)tr.insertCell().textContent=displayValue(value);
    }
    wrap.append(element);
    return wrap;
  }

  // Used by the Output page and Wizard review. Illustrations are deliberately
  // separate from the computed rows, which carry their exact input provenance.
  function renderShape(target,{tables=[],explanation}={}){
    const doc=target.ownerDocument;
    target.replaceChildren();
    if(explanation)target.append(node(doc,'p',explanation));
    for(const shape of tables){
      const section=node(doc,'section',undefined,'recipe-output-shape');
      section.append(node(doc,'h3',shape.name||'Output'));
      if(shape.key)section.append(node(doc,'p','Key · '+displayValue(shape.key)));
      if(shape.columns?.length){
        section.append(table(doc,['Column','Type'],shape.columns.map(column=>[column.name,column.type])));
      }
      if(shape.explanation)section.append(node(doc,'p',shape.explanation));
      if(shape.example_json||shape.example!=null){
        section.append(node(doc,'h4','Example values from this draft'),node(doc,'pre',shape.example_json??displayValue(shape.example)));
      }else if(shape.columns?.length){
        const placeholders=Object.fromEntries(shape.columns.map(column=>[column.name,'<'+(column.type||'value')+'>']));
        section.append(node(doc,'h4','Illustrative row'),node(doc,'p','Each placeholder shows the kind of value the recipe can write.'),node(doc,'pre',displayValue(placeholders)));
      }
      target.append(section);
    }
  }

  // Keep field values lossless and build nested children only when the reader
  // opens them. A large object never turns a compact result into a wall of JSON.
  function renderValue(target,value){
    const doc=target.ownerDocument,kind=value?.kind||'unavailable';
    target.dataset.outputKind=kind;
    if(['missing','invalid','unavailable','bounded','not-applicable'].includes(kind)){
      target.append(node(doc,'span',value?.text||'Unavailable','recipe-output-value-note'));
      return;
    }
    const collection=kind==='object'||kind==='array';
    const entries=kind==='object'?value.members:kind==='array'?value.items:null;
    if(!collection&&value.raw.length<=100){
      const content=node(doc,'code',value.raw,'recipe-output-scalar');
      if(kind==='string'&&value.scalar==='')content.title='Empty text';
      target.append(content);return;
    }
    const details=node(doc,'details',undefined,'recipe-output-value');details.dataset.outputValue=kind;
    const label=collection?(kind==='object'?'Object':'Array')+' · '+entries.length+(kind==='object'?' fields':' items'):(kind==='string'?'Text':'Number')+' · '+global.GatewayRecipeOutputValues.summary(value,48);
    details.append(node(doc,'summary',label));target.append(details);
    let built=false;
    details.addEventListener('toggle',()=>{
      if(!details.open||built)return;built=true;
      if(!collection){details.append(node(doc,'pre',value.raw));return;}
      const body=node(doc,'div',undefined,'recipe-output-value-body');details.append(body);
      const list=node(doc,'dl',undefined,'recipe-output-members');body.append(list);
      let offset=0;
      const pager=node(doc,'div',undefined,'recipe-output-value-pages');
      const previous=node(doc,'button','Previous items'),next=node(doc,'button','Next items'),status=node(doc,'span');
      previous.type=next.type='button';status.setAttribute('role','status');status.tabIndex=-1;
      pager.append(previous,status,next);pager.hidden=entries.length<=25;body.append(pager);
      function paint(){
        list.replaceChildren();
        entries.slice(offset,offset+25).forEach((item,index)=>{
          const member=node(doc,'div');
          const name=kind==='object'?item.name:'['+(offset+index)+']';
          const key=node(doc,'dt',name),field=node(doc,'dd');
          if(kind==='object')member.dataset.outputMember=name;else member.dataset.outputIndex=String(offset+index);
          renderValue(field,kind==='object'?item.node:item);member.append(key,field);list.append(member);
        });
        status.textContent=entries.length?'Items '+(offset+1)+'–'+Math.min(offset+25,entries.length)+' of '+entries.length:'Empty '+kind;
        previous.disabled=offset===0;next.disabled=offset+25>=entries.length;
      }
      previous.onclick=()=>{offset=Math.max(0,offset-25);paint();if(previous.disabled)status.focus();};
      next.onclick=()=>{offset+=25;paint();if(next.disabled)status.focus();};
      paint();
    });
  }

  function renderComputedRows(target,{rows,schema,onInspect}={}){
    const doc=target.ownerDocument,values=global.GatewayRecipeOutputValues;
    if(!values){
      target.append(node(doc,'p','The column view is unavailable. Exact returned JSON is shown below.'),table(doc,['Table','Row key','Exact row JSON'],(rows||[]).map(row=>[row.table,row.key,row.value_json??'Exact JSON unavailable'])));
      return {destroy(){}};
    }
    const groups=values.groupRows(rows,schema),observers=[];
    for(const issue of groups.issues)target.append(node(doc,'p',issue,'recipe-output-value-note'));
    groups.forEach((group,index)=>{
      const section=node(doc,'section',undefined,'recipe-output-row-group');section.dataset.outputTable=group.name;
      const heading=node(doc,'h3',group.name+' · '+group.rows.length+(group.rows.length===1?' row':' rows'));
      heading.id='recipe-output-table-'+index+'-heading';section.append(heading);
      for(const issue of group.issues)section.append(node(doc,'p',issue,'recipe-output-value-note'));
      const hasObjects=group.rows.some(entry=>entry.parsed.kind==='object');
      const displayColumns=hasObjects?group.columns:[];
      const shownColumns=displayColumns.slice(0,8),moreColumns=displayColumns.slice(8),moreCells=[],fillers=[],overflowActions=[];
      let expanded=false,builtMore=false,scalarHeader=null;
      const columnsControl=node(doc,'button','Show all '+displayColumns.length+' fields'),columnsNote=node(doc,'span','Showing the first '+shownColumns.length+' of '+displayColumns.length+' fields.');
      columnsControl.type='button';columnsControl.dataset.outputColumns='';columnsControl.setAttribute('aria-expanded','false');
      if(moreColumns.length){const controls=node(doc,'div',undefined,'recipe-output-column-controls');controls.append(columnsNote,columnsControl);section.append(controls);}
      const hint=node(doc,'p','Scroll horizontally to see all columns.','recipe-output-scroll-hint');hint.id='recipe-output-table-'+index+'-hint';hint.hidden=true;
      const wrap=node(doc,'div',undefined,'recipe-output-table recipe-output-computed-table');
      wrap.setAttribute('role','region');wrap.setAttribute('aria-labelledby',heading.id);
      const element=node(doc,'table');element.setAttribute('role','table');element.setAttribute('aria-labelledby',heading.id);
      const head=element.createTHead().insertRow();head.setAttribute('role','row');
      function header(text){const th=node(doc,'th',text);th.scope='col';th.setAttribute('role','columnheader');head.append(th);return th;}
      header('Row key');
      function fieldHeader(column){const th=header(column.name);th.dataset.outputColumn=column.name;if(column.type)th.title='Declared type: '+column.type;return th;}
      for(const column of shownColumns)fieldHeader(column);
      const wholeLabel=hasObjects?'Scalar / whole value':'Value';
      if(group.hasNonObjects)scalarHeader=header(wholeLabel);
      const body=element.createTBody();body.setAttribute('role','rowgroup');
      for(const entry of group.rows){
        const row=rows[entry.index],tr=body.insertRow();tr.dataset.outputKey=entry.key??'';tr.setAttribute('role','row');
        const key=node(doc,'th',undefined,'recipe-output-row-key');key.scope='row';key.setAttribute('role','rowheader');
        key.append(node(doc,'span','Row key','recipe-output-card-label'),node(doc,'code',entry.key??'Key unavailable'));
        const exact=node(doc,'details',undefined,'recipe-output-row-json');exact.dataset.outputRowJson='';
        exact.append(node(doc,'summary','Exact row JSON'));
        exact.append(node(doc,'pre',entry.parsed.raw??'Exact JSON unavailable'));
        key.append(exact);tr.append(key);
        if(entry.parsed.issue)key.append(node(doc,'p',entry.parsed.issue,'recipe-output-value-note'));
        const eligible=onInspect&&entry.parsed.status==='ok'&&entry.parsed.kind==='object'?global.GatewayRecipeOutputMetadata?.eligibleValues(row,schema)||[]:[];
        function inspectAction(value,includeField=false){
          const action=node(doc,'button','Inspect metadata'+(includeField?' · '+value.column:''));action.type='button';action.dataset.outputInspectMetadata=value.column;
          action.setAttribute('aria-label','Inspect inscription metadata · '+group.name+' · row '+entry.key+' · field '+value.column);
          action.onclick=()=>onInspect(row,value,action);return action;
        }
        const rowOverflow=new Map();
        for(const value of eligible.filter(value=>!shownColumns.some(column=>column.name===value.column))){
          const placement={action:inspectAction(value,true),key,exact,content:null};rowOverflow.set(value.column,placement);overflowActions.push(placement);
          key.insertBefore(placement.action,exact);
        }
        let scalarCell=null;
        function fieldCell(column,extra=false){
          const cell=node(doc,'td');tr.insertBefore(cell,scalarCell);cell.dataset.outputColumn=column.name;cell.setAttribute('role','cell');
          const label=node(doc,'span',column.name,'recipe-output-card-label');label.setAttribute('aria-hidden','true');
          const content=node(doc,'div',undefined,'recipe-output-cell-value');cell.append(label,content);
          const value=eligible.find(item=>item.column===column.name);
          if(value&&!extra)content.append(inspectAction(value));
          if(value&&extra){const placement=rowOverflow.get(value.column);if(placement){placement.content=content;content.append(placement.action);}}
          const field=entry.parsed.kind==='object'?values.field(entry.parsed,column.name):{kind:'not-applicable',text:'—'};
          renderValue(content,field);cell.dataset.outputKind=field.kind;
          if(field.kind==='not-applicable')content.setAttribute('aria-label','Not applicable: this row has no object fields.');
          return cell;
        }
        for(const column of shownColumns)fieldCell(column);
        fillers.push(()=>{for(const column of moreColumns)moreCells.push(fieldCell(column,true));});
        if(group.hasNonObjects){
          const cell=tr.insertCell();scalarCell=cell;cell.dataset.outputScalar='';cell.setAttribute('role','cell');
          const label=node(doc,'span',wholeLabel,'recipe-output-card-label');label.setAttribute('aria-hidden','true');
          const content=node(doc,'div',undefined,'recipe-output-cell-value');cell.append(label,content);
          const value=entry.parsed.status!=='ok'?entry.parsed:entry.parsed.kind==='object'?{kind:'not-applicable',text:'—'}:entry.parsed.node;
          renderValue(content,value);cell.dataset.outputKind=value.kind;
          if(value.kind==='not-applicable')content.setAttribute('aria-label','Not applicable: this row is displayed in its field columns.');
        }
      }
      columnsControl.onclick=()=>{
        if(!builtMore){
          builtMore=true;
          for(const column of moreColumns){const th=fieldHeader(column);if(scalarHeader)head.insertBefore(th,scalarHeader);moreCells.push(th);}
          for(const fill of fillers)fill();
        }
        expanded=!expanded;
        for(const placement of overflowActions){
          if(expanded&&placement.content)placement.content.prepend(placement.action);
          else placement.key.insertBefore(placement.action,placement.exact);
        }
        for(const cell of moreCells)cell.hidden=!expanded;
        columnsControl.setAttribute('aria-expanded',String(expanded));
        columnsControl.textContent=expanded?'Show fewer fields':'Show all '+displayColumns.length+' fields';
        columnsNote.textContent=expanded?'All '+displayColumns.length+' fields shown.':'Showing the first '+shownColumns.length+' of '+displayColumns.length+' fields.';
      };
      wrap.append(element);section.append(hint,wrap);target.append(section);
      if(doc.defaultView.ResizeObserver){
        const observer=new doc.defaultView.ResizeObserver(()=>{
          const overflow=wrap.scrollWidth>wrap.clientWidth+1;
          hint.hidden=!overflow;
          if(overflow){wrap.tabIndex=0;wrap.setAttribute('aria-describedby',hint.id);}
          else{wrap.removeAttribute('tabindex');wrap.removeAttribute('aria-describedby');}
        });
        observer.observe(wrap);observer.observe(element);observers.push(observer);
      }
    });
    return {destroy(){for(const observer of observers)observer.disconnect();}};
  }

  function mount(container,{request,readDraft,hasPendingGuided}){
    const doc=container.ownerDocument,win=doc.defaultView;
    const heading=node(doc,'h2','Output'),shape=node(doc,'div'),details=node(doc,'p');
    const test=node(doc,'fieldset'),legend=node(doc,'legend','Test this draft');
    const inputLabel=node(doc,'label','Verified input'),input=node(doc,'select');
    input.id='recipe-output-input';inputLabel.append(input);
    const heightLabel=node(doc,'label','Local block height'),height=node(doc,'input');
    height.type='number';height.min='0';height.step='1';height.value='0';heightLabel.append(height);
    const countLabel=node(doc,'label','Number of blocks'),count=node(doc,'input');
    count.type='number';count.min='1';count.step='1';count.value='1';countLabel.append(count);
    const scope=node(doc,'p',undefined,'small muted'),inventoryNote=node(doc,'p',undefined,'small muted');
    const run=node(doc,'button','Test exact draft'),cancel=node(doc,'button','Cancel test');
    const reload=node(doc,'button','Refresh inputs');reload.type='button';
    run.type=cancel.type='button';run.id='recipe-output-run';cancel.id='recipe-output-cancel';
    const actions=node(doc,'div',undefined,'actions');actions.append(run,cancel,reload);
    const status=node(doc,'p'),result=node(doc,'div'),metadataHost=node(doc,'div');
    status.id='recipe-output-status';status.setAttribute('role','status');
    result.id='recipe-output-result';shape.id='recipe-output-shape';details.id='recipe-output-description';
    container.append(heading,details,shape,test,status,metadataHost,result);
    test.append(legend,inputLabel,heightLabel,countLabel,scope,inventoryNote,actions);
    let active=false,draft=null,description=null,inputs=[],limits={},inventoryReady=false;
    let timer=0,inspect=null,execution=null,loading=null,rowsView=null;
    const metadata=global.GatewayRecipeOutputMetadata?.mount(metadataHost,{request,isCurrent:()=>active&&readDraft()===draft&&!hasPendingGuided?.()});

    function selectedInput(){
      if(input.value==='local-height')return {kind:'local',height:height.valueAsNumber};
      const item=inputs[Number(input.value)];
      if(!item)return null;
      return item.kind==='sample'?{kind:'sample',id:item.id}:{kind:'local',height:item.height};
    }
    function paintControls(){
      const selected=selectedInput(),manual=input.value==='local-height',sample=selected?.kind==='sample';
      heightLabel.hidden=!manual;countLabel.hidden=sample||Number(count.max)===1;
      const size=sample?1:count.valueAsNumber;
      const validHeight=!manual||(Number.isSafeInteger(height.valueAsNumber)&&height.valueAsNumber>=0);
      run.disabled=!active||!selected||!validHeight||!Number.isSafeInteger(size)||size<1||size>Number(count.max)||description?.status!=='described'||!!execution||!!hasPendingGuided?.();
      cancel.hidden=!execution;
      reload.disabled=!!loading||!!execution;
      const where=sample?'Uses the selected bundled Bitcoin sample.':'Reads verified data stored locally at the selected height.';
      const bounds=limits.rows&&limits.timeout_ms?' The test displays up to '+limits.rows+' rows and has a '+(limits.timeout_ms/1000)+'-second time limit.':'';
      scope.textContent=where+bounds+' Results are temporary.';
    }
    function diagnostic(reply){
      return (reply?.diagnostics||[]).map(item=>typeof item==='string'?item:item.message||item.detail).filter(Boolean).join(' ');
    }
    function clearResult(){metadata?.invalidate();rowsView?.destroy();rowsView=null;status.textContent='';result.replaceChildren();delete result.dataset.status;}
    function cancelRun(message){
      if(!execution)return;
      execution.abort();execution=null;clearResult();status.textContent=message;paintControls();
    }
    function setInputs(reply){
      const previous=inventoryReady?selectedInput():null,manualSelected=inventoryReady&&input.value==='local-height';
      inputs=Array.isArray(reply.available_inputs)?reply.available_inputs:[];
      limits=reply.limits||{};
      input.replaceChildren();
      inputs.forEach((item,index)=>{
        const option=node(doc,'option',item.label||(item.kind==='sample'?'Bundled sample':'Local block')+' · '+item.height);
        option.value=String(index);input.append(option);
      });
      const manual=node(doc,'option','Enter a local block height');manual.value='local-height';input.append(manual);
      const retained=previous?inputs.findIndex(item=>item.kind===previous.kind&&(previous.kind==='sample'?item.id===previous.id:item.height===previous.height)):-1;
      if(manualSelected||!inputs.length)input.value='local-height';
      else if(retained>=0)input.value=String(retained);
      const messages=(reply.diagnostics||[]).slice(1);
      inventoryNote.textContent=messages.join(' ');inventoryNote.hidden=!messages.length;
      count.max=String(limits.blocks||1);paintControls();
    }
    async function loadInputs(force=false){
      if((inventoryReady&&!force)||loading)return;
      const controller=new AbortController();loading=controller;paintControls();
      try{
        const reply=await request('/preview',undefined,{signal:controller.signal});
        if(loading!==controller)return;
        setInputs(reply);inventoryReady=true;
      }catch(error){
        if(loading===controller){setInputs({});status.textContent='Input list unavailable. '+error.message;}
      }finally{if(loading===controller)loading=null;paintControls();}
    }
    async function describe(text){
      const controller=new AbortController();inspect=controller;
      details.textContent='Reading the output contract…';
      try{
        const reply=await request('/preview',{action:'describe',recipe_json:text},{signal:controller.signal});
        if(inspect!==controller||readDraft()!==text)return;
        description=reply;
        details.textContent=diagnostic(reply)||reply.explanation||'Output contract for the current draft.';
        const sources={'bitcoin.transaction':'Bitcoin transactions','bitcoin.events':'Bitcoin block, transaction, input and output events','bitcoin.ordered':'ordered Bitcoin events','bitcoin.header':'Bitcoin headers','bitcoin.block':'complete Bitcoin blocks','bitcoin.block_body':'verified Bitcoin block bodies','bitcoin.reveal':'inscription reveals'};
        const tables=reply.schema||[];
        const summary=reply.status==='described'&&tables.length?'This draft reads '+(sources[reply.source]||reply.source)+' and '+(reply.history==='ordered'?'updates ':'can write to ')+tables.map(table=>table.name).join(', ')+'.':'';
        renderShape(shape,{tables,explanation:summary});
      }catch(error){
        if(inspect===controller)details.textContent='Review the draft. '+error.message+(error.pointer?' ('+error.pointer+')':'');
      }finally{if(inspect===controller)inspect=null;paintControls();}
    }
    function refresh(){
      const text=readDraft();
      if(text!==draft||hasPendingGuided?.()){
        draft=text;cancelRun('Draft changed.');clearResult();description=null;shape.replaceChildren();
        inspect?.abort();inspect=null;win.clearTimeout(timer);
      }
      if(!active)return;
      if(hasPendingGuided?.()){details.textContent='Apply the pending guided edits before testing the draft.';paintControls();return;}
      if(!description&&!inspect){win.clearTimeout(timer);timer=win.setTimeout(()=>describe(draft),150);}
      paintControls();
    }
    const labels={ok:'Computed preview',empty:'Valid empty result',invalid:'Draft needs correction',evaluation_error:'Evaluation stopped',missing_input:'Input unavailable',dependency_required:'Dependency required',prefix_required:'Continuous history required',snapshot_required:'Snapshot required',unsupported:'Preview unavailable for this contract',bounded:'Preview limit reached',cancelled:'Test cancelled',before_origin:'Input precedes the recipe’s start height'};
    function showResult(reply){
      metadata?.invalidate();rowsView?.destroy();rowsView=null;
      result.replaceChildren();result.dataset.status=reply.status||'unknown';
      status.textContent=labels[reply.status]||reply.status||'Preview response';
      const message=diagnostic(reply);
      if(message)result.append(node(doc,'p',message));
      if(reply.explanation&&['ok','empty','bounded'].includes(reply.status))result.append(node(doc,'p',reply.explanation));
      for(const block of reply.inputs||[]){
        const provenance=node(doc,'details');provenance.open=true;
        provenance.append(node(doc,'summary','Block '+block.height+' · '+(block.label||block.source||block.kind)));
        if(block.hash)provenance.append(node(doc,'code',block.hash));
        result.append(provenance);
      }
      if(['ok','empty','bounded'].includes(reply.status)){
        if(reply.status==='bounded'&&reply.rows?.length)result.append(node(doc,'p','Partial computed rows captured before the limit.'));
        if(reply.rows?.length){
          const inputContext=(reply.inputs||[]).map(block=>'Block '+block.height+(block.label?' · '+block.label:'')).join('; ');
          rowsView=renderComputedRows(result,{rows:reply.rows,schema:reply.schema,onInspect:metadata?(row,value,action)=>metadata.open({hex:value.hex,label:row.table+' · row '+row.key+' · '+value.column,provenance:'Direct bitcoin.reveal.metadata_hex'+(inputContext?' · Preview input: '+inputContext:'')},action):null});
        }
        if(reply.stats){
          const {blocks,events,rows}=reply.stats;
          result.append(node(doc,'p',blocks+' block(s) processed · '+events+' source event(s) · '+rows+' output row(s).','small'));
        }
        if(reply.json_sha256){
          const identity=node(doc,'details');identity.append(node(doc,'summary','Exact draft SHA-256'),node(doc,'code',reply.json_sha256));result.append(identity);
        }
      }
    }
    run.onclick=async()=>{
      refresh();if(run.disabled)return;
      const controller=new AbortController(),text=readDraft(),source=selectedInput();
      execution=controller;clearResult();status.textContent='Testing the current draft…';paintControls();
      try{
        const reply=await request('/preview',{action:'test',recipe_json:text,input:source,count:source.kind==='sample'?1:count.valueAsNumber},{signal:controller.signal});
        if(execution===controller&&readDraft()===text){
          showResult(reply);
          if([run,cancel,doc.body].includes(doc.activeElement))status.scrollIntoView({block:'start'});
        }
      }catch(error){if(execution===controller)status.textContent='Test could not finish. '+error.message;}
      finally{if(execution===controller)execution=null;paintControls();}
    };
    cancel.onclick=()=>cancelRun('Test cancelled.');
    reload.onclick=()=>{clearResult();loadInputs(true);};
    function changeInput(){cancelRun('Input changed.');clearResult();paintControls();}
    input.onchange=height.oninput=count.oninput=changeInput;
    setInputs({});
    return {draftChanged:refresh,setActive(value){
      if(value===active)return;
      active=value;
      if(active){loadInputs();refresh();}
      else{
        metadata?.invalidate();
        win.clearTimeout(timer);inspect?.abort();inspect=null;loading?.abort();loading=null;
        cancelRun('Test cancelled when the Output page closed.');paintControls();
      }
    }};
  }
  global.GatewayRecipeOutput={mount,renderShape,renderComputedRows};
})(typeof window==='undefined'?globalThis:window);
