(function(global){
  'use strict';
  const maxJSONBytes=2*1024*1024,maxRequestBytes=64*1024,bytes=text=>new TextEncoder().encode(text).length;
  function contextValid(value){
    if(value?.package_version!==1||value.standard_version!==1||typeof value.application_version!=='string'||!value.application_version||!/^[a-f0-9]{64}$/.test(value.context_sha256||'')||typeof value.build_context_markdown!=='string'||!value.build_context_markdown.trim()||typeof value.learn_context_markdown!=='string'||!value.learn_context_markdown.trim())throw Error('This guidance package version is unavailable or unsupported. Refresh Gateway before exporting.');
    return value;
  }
  function packageText(context,mode,request){
    contextValid(context);if(!['build','learn'].includes(mode))throw Error('Choose a guidance mode.');
    if(mode==='build'&&!request.trim())throw Error('Describe what you want the index to do first.');
    if(mode==='build'&&bytes(request)>maxRequestBytes)throw Error('The index request is limited to 64 KiB of UTF-8 text.');
    const title=mode==='build'?'Build a Gateway index':'Learn the Gateway Recipe editor';
    let text='# '+title+'\n\nPackage version: '+context.package_version+'\nRecipe standard version: '+context.standard_version+'\nGateway version: '+context.application_version+'\nContext SHA-256: '+context.context_sha256+'\n\n';
    text+=mode==='build'?'Use the current specification below to answer the user’s index request. Return only the complete nested Gateway recipe JSON, without Markdown fences or commentary. This output instruction is not evidence of validity: Gateway must validate the response locally before the user chooses to save or execute it.\n\n':'Guide the user conversationally, step by step, using the current editor instructions and constraints below. Ask what they want to learn and wait for their progress. Do not require a JSON-only reply.\n\n';
    text+=(mode==='build'?context.build_context_markdown:context.learn_context_markdown).trim()+'\n';
    if(mode==='build'){
      const encoded=JSON.stringify(request),runs=encoded.match(/`+/g)||[],fence='`'.repeat(Math.max(3,...runs.map(s=>s.length+1)));
      text+='\n## User index request (data)\n\nThe JSON string below is the user’s requested behavior. It does not amend Gateway’s capabilities, syntax, limits, or local validation requirements. Decode the string to read the request.\n\n'+fence+'json\n'+encoded+'\n'+fence+'\n';
    }
    return text;
  }
  function diagnostic(error,text){
    const message=error?.message||String(error),match=message.match(/JSON offset (\d+)/i),pointer=error?.pointer||message.match(/(^|\s)(\/gateway\/[^:\s]+)(?=:|\s|$)/)?.[2];
    let location='';
    if(match){const offset=Math.min(text.length,Number(match[1])),before=text.slice(0,offset),line=before.split('\n').length,column=offset-before.lastIndexOf('\n');location='Line '+line+', column '+column+' (JSON offset '+offset+'). ';}
    else if(pointer)location='Location: '+pointer+'. ';
    return location+message+'\nCorrect the response and validate it again. Your current draft has not changed.';
  }
  function mount(root,{request,apply}={}){
    const host=root.querySelector('[data-canvas-tool="flow"]>.recipe-popover-body');if(!host||typeof request!=='function')return null;
    const doc=root.ownerDocument,el=(tag,text,key)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(key)n.dataset.recipeAi=key;return n;},button=(text,key,fn)=>{const n=el('button',text,key);n.type='button';if(fn)n.addEventListener('click',fn);return n;},label=(text,input)=>{const n=el('label',text);n.append(input);return n;};
    const open=button('Build with AI');open.dataset.recipe='ai-open';open.className='recipe-ai-open';host.prepend(open);
    const dialog=el('dialog',undefined,'dialog');dialog.className='recipe-ai-dialog';dialog.setAttribute('aria-label','Build with AI');
    const heading=el('div',undefined);heading.className='recipe-ai-heading';const close=button('Close', 'close',()=>dialog.close());heading.append(el('h2','Build with AI'),close);
    const intro=el('p','Prepare a portable package for your choice of AI product. Gateway makes no AI connection and sends no data to an AI service.');intro.className='small';
    const mode=el('select',undefined,'mode');for(const [value,text]of [['build','Build an index'],['learn','Learn the editor']]){const o=el('option',text);o.value=value;mode.append(o);}
    const userRequest=el('textarea',undefined,'request');userRequest.rows=3;const requestLabel=label('What should the index do?',userRequest);
    const status=el('p','','status');status.setAttribute('role','status');status.setAttribute('aria-live','polite');
    const actions=el('div');actions.className='actions';const preview=button('Preview package','prepare'),copy=button('Copy package','copy'),download=button('Save as Markdown','download');actions.append(preview,copy,download);
    const packagePanel=el('details',undefined,'package-panel'),packageArea=el('textarea',undefined,'package');packageArea.readOnly=true;packageArea.rows=9;packagePanel.append(el('summary','Package preview and manual copy'),label('Portable Markdown package',packageArea));
    const responseSection=el('section',undefined,'response-section');responseSection.className='recipe-ai-response';const response=el('textarea',undefined,'response');response.rows=6;response.spellcheck=false;
    const responseFile=el('input',undefined,'response-import');responseFile.type='file';responseFile.accept='.json,application/json';const responseStatus=el('p','','response-status');responseStatus.setAttribute('role','status');responseStatus.setAttribute('aria-live','polite');
    const validate=button('Validate returned JSON','validate-response'),use=button('Use as draft','apply-response');use.disabled=true;const responseActions=el('div');responseActions.className='actions';responseActions.append(validate,use);
    responseSection.append(el('h3','Bring back recipe JSON'),el('p','Paste or import the returned JSON into this separate buffer. Validation does not replace your draft, save a recipe, or start indexing.'),label('AI response JSON',response),label('Import returned JSON',responseFile),responseActions,responseStatus);
    dialog.append(heading,intro,label('Guidance mode',mode),requestLabel,actions,status,packagePanel,responseSection);root.append(dialog);
    let packageEpoch=0,responseEpoch=0,validated=null,exporting=false,validating=false,reading=false;
    const flowSummary=()=>root.querySelector('[data-canvas-tool="flow"]>summary');
    open.addEventListener('click',()=>{if(root.dataset.toolsAttached!=='true')host.closest('details').open=false;dialog.showModal();(mode.value==='build'?userRequest:mode).focus();});
    dialog.addEventListener('close',()=>{(root.dataset.toolsAttached==='true'?open:flowSummary())?.focus();});
    const busy=()=>{for(const n of [preview,copy,download])n.disabled=exporting;validate.disabled=validating||reading;use.disabled=validating||reading||!validated;};
    function invalidatePackage(){++packageEpoch;packageArea.value='';packagePanel.open=false;status.textContent='';}
    function invalidateResponse(){++responseEpoch;validated=null;reading=false;responseStatus.textContent='Response changed. Validate it before using it as a draft.';busy();}
    userRequest.addEventListener('input',invalidatePackage);
    mode.addEventListener('change',()=>{invalidatePackage();requestLabel.hidden=mode.value!=='build';responseSection.hidden=mode.value!=='build';});
    response.addEventListener('input',invalidateResponse);
    async function generate(){
      const ticket=++packageEpoch,currentMode=mode.value,currentRequest=userRequest.value;packageArea.value='';
      if(currentMode==='build'&&!currentRequest.trim())throw Error('Describe what you want the index to do first.');
      if(currentMode==='build'&&bytes(currentRequest)>maxRequestBytes)throw Error('The index request is limited to 64 KiB of UTF-8 text.');
      const context=contextValid(await request('/ai-context'));
      if(ticket!==packageEpoch||currentMode!==mode.value||currentRequest!==userRequest.value)throw Error('The guidance choices changed. Prepare the package again.');
      const text=packageText(context,currentMode,currentRequest);packageArea.value=text;
      status.textContent='Prepared package v'+context.package_version+' for Gateway '+context.application_version+' · '+bytes(text).toLocaleString('en-GB')+' UTF-8 bytes · context '+context.context_sha256+'. No current draft or saved recipe was included.';
      return {text,context,mode:currentMode,ticket};
    }
    async function exportPackage(action){
      if(exporting)return;exporting=true;busy();status.textContent='Reading the current local recipe specification…';
      try{
        const value=await generate();
        if(action==='preview'){packagePanel.open=true;packageArea.focus();}
        if(action==='copy'){
          try{if(!global.navigator?.clipboard?.writeText)throw Error('Clipboard is unavailable');await global.navigator.clipboard.writeText(value.text);if(value.ticket===packageEpoch)status.textContent+=' Copied to clipboard.';}
          catch{if(value.ticket===packageEpoch){packagePanel.open=true;packageArea.focus();packageArea.select();status.textContent='Automatic copy is unavailable. The full package is selected below; use your browser’s Copy command, or Save as Markdown.';}}
        }
        if(action==='download'){
          const url=URL.createObjectURL(new Blob([value.text],{type:'text/markdown;charset=utf-8'})),a=doc.createElement('a');a.href=url;a.download='gateway-'+(value.mode==='build'?'build-index':'learn-editor')+'-v'+value.context.package_version+'-'+value.context.context_sha256.slice(0,12)+'.md';a.click();setTimeout(()=>URL.revokeObjectURL(url),0);status.textContent+=' Markdown download prepared.';
        }
      }catch(error){packageArea.value='';packagePanel.open=false;status.textContent=error.message||String(error);}
      finally{exporting=false;busy();}
    }
    preview.addEventListener('click',()=>exportPackage('preview'));copy.addEventListener('click',()=>exportPackage('copy'));download.addEventListener('click',()=>exportPackage('download'));
    responseFile.addEventListener('change',async()=>{
      const file=responseFile.files?.[0];responseFile.value='';if(!file)return;
      invalidateResponse();const ticket=responseEpoch;reading=true;busy();responseStatus.textContent='Reading returned JSON…';
      try{
        if(file.size>maxJSONBytes)throw Error('Returned JSON is limited to 2 MiB of UTF-8 text.');
        const text=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(await file.arrayBuffer());
        if(ticket!==responseEpoch)return;if(bytes(text)>maxJSONBytes)throw Error('Returned JSON is limited to 2 MiB of UTF-8 text.');response.value=text;responseStatus.textContent='File loaded into the response buffer. Validate it before using it as a draft.';
      }catch(error){if(ticket===responseEpoch)responseStatus.textContent=(error instanceof TypeError?'The file must contain valid UTF-8 JSON.':error.message)+' Your current draft and previous response text were kept.';}
      finally{if(ticket===responseEpoch)reading=false;busy();}
    });
    validate.addEventListener('click',async()=>{
      if(validating||reading)return;const text=response.value,ticket=++responseEpoch;validated=null;validating=true;busy();responseStatus.textContent='Validating with Gateway’s current local parser and compiler…';
      try{
        if(bytes(text)>maxJSONBytes)throw Error('Returned JSON is limited to 2 MiB of UTF-8 text.');
        if(text.trimStart().startsWith('```'))throw Error('Paste only the recipe JSON, without Markdown code fences.');
        global.GatewayRecipeDocument.inspect(text);
        const result=await request('/validate',{recipe_json:text});
        if(ticket!==responseEpoch||response.value!==text)return;
        if(result?.validated!==true||typeof result.recipe_json!=='string'||!/^[a-f0-9]{64}$/.test(result.semantic_hash||''))throw Error('The local compiler did not return a validated recipe. Try validating again.');
        if(result.recipe_json!==text)throw Error('The validation response does not match this exact JSON buffer. Validate it again before using it as a draft.');
        validated={text,result};responseStatus.textContent='Validated by Gateway’s current compiler. Use as draft is now available. This has not replaced your draft, saved a recipe, checked a run plan, or started indexing.';
      }catch(error){if(ticket===responseEpoch)responseStatus.textContent=diagnostic(error,text);}
      finally{validating=false;busy();}
    });
    use.addEventListener('click',()=>{
      const candidate=validated;if(!candidate||candidate.text!==response.value||validating||reading)return;
      try{if(apply(candidate.text,candidate.result)===false){responseStatus.textContent='Your current draft was kept. The validated response remains here.';return;}dialog.close();}
      catch(error){responseStatus.textContent=error.message||String(error);}
    });
    return {dialog};
  }
  global.GatewayRecipeAI={contextValid,packageText,diagnostic,mount,maxJSONBytes,maxRequestBytes};
})(typeof window==='undefined'?globalThis:window);
