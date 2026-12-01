(function(global){
  'use strict';
  function mount({document:doc,root,editor,recipeEditor}){
    const win=doc.defaultView,viewport=doc.getElementById('workspace-viewport'),body=doc.getElementById('workspace-viewport-body');
    if(!root||!editor||!viewport||!body)return null;
    const el=(tag,text,cls)=>{const node=doc.createElement(tag);if(text!==undefined)node.textContent=text;if(cls)node.className=cls;return node;},button=(text,label,action)=>{const node=el('button',text);node.type='button';node.setAttribute('aria-label',label);node.title=label;node.onclick=action;return node;};
    const names=['file','edit','recipes','flow','find','json','output','wizard','help'],titles={wizard:'Wizard',output:'Output',file:'File',edit:'Edit',recipes:'Recipes',flow:'Flow',find:'Find',json:'JSON',help:'Help'};
    const holder=el('section',undefined,'recipe-tools');holder.id='recipe-tools';holder.setAttribute('aria-label','Recipe tools');holder.hidden=true;
    const toolbar=el('div',undefined,'timeline-pane-heading recipe-tool-heading');
    const tabs=el('div',undefined,'timeline-pane-tabs');tabs.id='recipe-tool-tabs';
    tabs.setAttribute('role','tablist');tabs.setAttribute('aria-label','Recipe tools');
    const maximize=button('□','Maximise tools',()=>toggleMaximise());
    const closeButton=button('×','Close recipe tools',()=>close());
    maximize.id='recipe-tools-maximise';closeButton.id='recipe-tools-close';
    for(const control of [maximize,closeButton])control.className='workspace-panel-control';
    toolbar.append(tabs,maximize,closeButton);
    const pageHost=el('div',undefined,'recipe-tool-pages');
    holder.append(toolbar,pageHost);viewport.append(holder);
    const expand=button('Tools ›','Expand recipe tools',()=>select(selected));expand.id='recipe-tools-expand';expand.className='recipe-tools-expand';expand.hidden=true;expand.setAttribute('aria-controls',holder.id);editor.append(expand);
    const pages=new Map(),tabButtons=new Map(),originalHelp=editor.querySelector('.recipe-editor-help');
    const mounted={file:[editor.querySelector('.recipe-file-actions'),editor.querySelector('.recipe-save-actions'),editor.querySelector('[data-recipe="draft-status"]')],edit:[...editor.querySelectorAll('[data-canvas-tool="edit"]'),editor.querySelector('.recipe-fallback-editors')],recipes:[editor.querySelector('[data-recipe="library"]')],flow:[editor.querySelector('[data-canvas-tool="flow"]'),editor.querySelector('.recipe-ai-dialog')],find:[editor.querySelector('[data-canvas-tool="find"]')],json:[editor.querySelector('[data-recipe="code"]')]};
    editor.dataset.toolsAttached='true';
    for(const name of names){
      const tab=button(titles[name],titles[name],()=>select(name));tab.id='recipe-tool-tab-'+name;tab.dataset.recipeTool=name;tab.setAttribute('role','tab');tab.setAttribute('aria-controls','recipe-tool-panel-'+name);tabs.append(tab);tabButtons.set(name,tab);
      const page=el('section',undefined,'recipe-tool-page');page.id='recipe-tool-panel-'+name;page.dataset.recipeToolPage=name;page.setAttribute('role','tabpanel');page.setAttribute('aria-labelledby',tab.id);page.tabIndex=0;page.hidden=true;pageHost.append(page);pages.set(name,page);
      for(const node of mounted[name]||[]){if(!node)continue;node.dataset.recipeToolOwner=name;if(node.matches('details')){node.classList.add('recipe-tool-content');node.open=true;node.querySelector(':scope > summary').hidden=true;new win.MutationObserver(()=>{if(!node.open)node.open=true;}).observe(node,{attributes:true,attributeFilter:['open']});}page.append(node);}
      if(name==='find'){const empty=el('p','Find becomes available when the JSON draft has an editable canvas. Use JSON to review an unsupported or incomplete draft.','recipe-tool-empty');page.append(empty);const source=mounted.find[0],paint=()=>empty.hidden=!!source&&!source.hidden;if(source)new win.MutationObserver(paint).observe(source,{attributes:true,attributeFilter:['hidden']});paint();}
    }
    // Keep existing integration topic links without presenting a second menu.
    if(originalHelp){originalHelp.hidden=true;pages.get('help').append(originalHelp);}
    const fallback=mounted.edit.find(node=>node?.classList.contains('recipe-fallback-editors'));
    function editorState(){holder.dataset.draftDirty=editor.dataset.draftDirty||'false';if(fallback)fallback.hidden=editor.dataset.flowActive==='true';}
    new win.MutationObserver(editorState).observe(editor,{attributes:true,attributeFilter:['data-draft-dirty','data-flow-active']});editorState();
    const draftStatus=pages.get('file').querySelector('[data-recipe="status"]'),jsonStatus=el('p',undefined,'recipe-json-error');jsonStatus.id='recipe-json-status';jsonStatus.setAttribute('role','status');jsonStatus.setAttribute('aria-live','polite');jsonStatus.setAttribute('aria-atomic','true');pages.get('json').prepend(jsonStatus);
    function jsonFeedback(){const message=draftStatus?.textContent||'',error=/^(JSON:|Validation:)/.test(message);jsonStatus.hidden=!error;const text=error?message:'';if(jsonStatus.textContent!==text)jsonStatus.textContent=text;}
    if(draftStatus)new win.MutationObserver(jsonFeedback).observe(draftStatus,{childList:true,characterData:true,subtree:true});jsonFeedback();
    let opened=true,selected='help',entered=false,active=false,frame=null,frameReady=false,pendingTopic=null,previous=null,savedMax=null,changingLayout=false;
    const toolsOptions=recipeEditor&&{
      getCatalogue:recipeEditor.getCatalogue,request:recipeEditor.request,readDraft:recipeEditor.readDraft,
      hasPendingGuided:recipeEditor.hasPendingGuided,apply:recipeEditor.applyWizard,select,
      openOutput:()=>select('output'),showHelp:id=>select('help',{topic:id}),renderShape:win.GatewayRecipeOutput?.renderShape
    };
    const wizard=toolsOptions&&win.GatewayRecipeWizard?.mount(pages.get('wizard'),toolsOptions);
    const output=toolsOptions&&win.GatewayRecipeOutput?.mount(pages.get('output'),toolsOptions);
    editor.addEventListener('gateway:recipe-draft-changed',()=>output?.draftChanged());
    const layout=()=>root.gatewayPanelLayout,layoutMessage=()=>{const maximised=layout()?.state()==='viewport';maximize.textContent=maximised?'❐':'□';maximize.title=maximised?'Restore tools layout':'Maximise tools';maximize.setAttribute('aria-label',maximize.title);maximize.setAttribute('aria-pressed',String(maximised));frame?.contentWindow?.postMessage({type:'gateway:recipe-help-layout',maximised},win.location.origin);};
    function publish(){win.dispatchEvent(new win.Event('gateway:timeline-layout'));}
    function ensureHelp(){if(frame)return;frame=el('iframe',undefined,'recipe-help-frame');frame.id='recipe-help-frame';frame.title='Recipe help and learning';frame.src='/shell/recipe-help.html#nav%3Ahome';frame.setAttribute('allow',"camera 'none'; microphone 'none'; geolocation 'none'; clipboard-read 'none'; clipboard-write 'none'; payment 'none'");frame.addEventListener('load',()=>{frameReady=true;layoutMessage();if(pendingTopic){frame.contentWindow.postMessage({type:'gateway:recipe-help-open',id:pendingTopic},win.location.origin);pendingTopic=null;}});pages.get('help').append(frame);}
    function paint(){
      const visible=active&&opened;holder.hidden=!visible;expand.hidden=!active||opened;expand.setAttribute('aria-expanded',String(opened));
      if(visible){root.dataset.recipeToolsOpen='true';root.dataset.recipeHelpOpen='true';body.hidden=true;viewport.setAttribute('aria-label','Recipe tools content viewport');}else{delete root.dataset.recipeToolsOpen;delete root.dataset.recipeHelpOpen;if(active){body.hidden=previous?.bodyHidden??false;viewport.setAttribute('aria-label',previous?.label||'Resource visualization');}}
      root.dataset.recipeToolsPage=selected;
      for(const name of names){const chosen=name===selected;pages.get(name).hidden=!chosen;const tab=tabButtons.get(name);tab.tabIndex=chosen?0:-1;tab.setAttribute('aria-selected',String(chosen));}
      if(visible&&selected==='help')ensureHelp();
      output?.setActive(visible&&selected==='output');
      if(visible&&selected==='wizard')wizard?.show?.();
      layoutMessage();publish();
    }
    function select(name,{topic,focus=true}={}){if(!names.includes(name)||root.dataset.activePane!=='recipe')return;selected=name;opened=true;if(layout()?.state()==='inspector'){changingLayout=true;layout().restore();changingLayout=false;savedMax=null;}paint();if(topic&&name==='help'){if(frameReady)frame.contentWindow.postMessage({type:'gateway:recipe-help-open',id:topic},win.location.origin);else pendingTopic=topic;}if(focus){tabButtons.get(name).focus({preventScroll:true});tabButtons.get(name).scrollIntoView({block:'nearest',inline:'nearest'});}return pages.get(name);}
    function focusCanvas(){if(win.innerWidth<=800)close(false);const canvas=[...editor.querySelectorAll('.flow-canvas')].find(node=>node.getClientRects().length);(canvas||editor.querySelector('#recipe-heading'))?.focus({preventScroll:true});}
    function close(focus=true){if(!active)return;changingLayout=true;layout()?.restore();changingLayout=false;savedMax=null;opened=false;paint();if(focus)expand.focus({preventScroll:true});}
    function toggleMaximise(){if(!active||!opened)return;layout()?.toggle('viewport');layoutMessage();}
    function activate(){if(active)return;active=true;previous={bodyHidden:body.hidden,label:viewport.getAttribute('aria-label')};changingLayout=true;layout()?.restore();changingLayout=false;if(!entered){entered=true;opened=true;selected='help';}paint();if(savedMax&&opened){changingLayout=true;layout()?.toggle(savedMax);changingLayout=false;}layoutMessage();}
    function deactivate(){if(!active)return;savedMax=layout()?.state()||null;changingLayout=true;layout()?.restore();changingLayout=false;active=false;output?.setActive(false);holder.hidden=true;expand.hidden=true;delete root.dataset.recipeToolsOpen;delete root.dataset.recipeHelpOpen;body.hidden=previous?.bodyHidden??false;if(previous?.label)viewport.setAttribute('aria-label',previous.label);previous=null;publish();}
    tabs.addEventListener('keydown',event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key)||!event.target.matches('[role="tab"]'))return;event.preventDefault();const index=names.indexOf(event.target.dataset.recipeTool),name=event.key==='Home'?names[0]:event.key==='End'?names.at(-1):names[(index+(event.key==='ArrowLeft'?-1:1)+names.length)%names.length];select(name);});
    holder.addEventListener('click',event=>{const target=event.target.closest('[data-recipe-help]');if(target&&!event.ctrlKey&&!event.metaKey&&!event.shiftKey&&!event.altKey){event.preventDefault();select('help',{topic:target.dataset.recipeHelp});}});
    holder.addEventListener('keydown',event=>{if(event.key==='F1'){event.preventDefault();select('help');}if(event.key==='Escape'&&!event.defaultPrevented&&!event.target.closest('dialog[open]')){event.preventDefault();if(layout()?.state())layout().restore();else tabButtons.get(selected).focus({preventScroll:true});}});
    doc.addEventListener('gateway:recipe-help',event=>{if(event.target===editor||editor.contains(event.target))select('help',{topic:event.detail?.id});});
    win.addEventListener('message',event=>{if(!active||event.origin!==win.location.origin||event.source!==frame?.contentWindow)return;const type=event.data?.type;if(type==='gateway:recipe-help-close')close();else if(type==='gateway:recipe-help-maximise')toggleMaximise();else if(type==='gateway:recipe-help-editor')focusCanvas();else if(type==='gateway:recipe-help-ready')layoutMessage();else if(type==='gateway:recipe-tool-open'&&['wizard','output'].includes(event.data.page))select(event.data.page);});
    win.addEventListener('gateway:workspace-tab',event=>{if(event.detail.active==='recipe')activate();else deactivate();});
    win.addEventListener('gateway:panel-layout',()=>{if(active&&!changingLayout)savedMax=layout()?.state()||null;layoutMessage();});
    function preferredWidth(){
      const style=win.getComputedStyle(tabs),number=value=>Number.parseFloat(value)||0;
      const tabWidth=[...tabButtons.values()].reduce((total,tab)=>total+tab.getBoundingClientRect().width,0)+Math.max(0,names.length-1)*number(style.columnGap)+number(style.paddingLeft)+number(style.paddingRight);
      const controlWidth=[maximize,closeButton].reduce((total,control)=>{const css=win.getComputedStyle(control);return total+control.getBoundingClientRect().width+number(css.marginLeft)+number(css.marginRight);},0);
      return Math.ceil(tabWidth+controlWidth+2);
    }
    const api={select,open:(topic)=>select('help',{topic}),close,preferredWidth,state:()=>({open:opened,page:selected,active,maximised:layout()?.state()==='viewport'})};root.gatewayRecipeTools=api;if(root.dataset.activePane==='recipe')activate();return api;
  }
  global.GatewayRecipeHelpHost={mount};
})(typeof window==='undefined'?globalThis:window);
