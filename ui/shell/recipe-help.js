(function(global){
  'use strict';
  const undocumented='Detailed explanation is not documented; the signature below is supplied by the installed implementation.';
  const plain=value=>typeof value==='string'?value:JSON.stringify(value,null,2);
  const types=value=>typeof value==='string'?value:Array.isArray(value)?value.join(' | '):value?.types?.join(' | ')||plain(value);
  function buildEntries(content={},reference){
    const entries=(content.articles||[]).map(article=>({...article,kind:'article'})),add=entry=>entries.push(entry),seen=new Map();
    const description=(map,...keys)=>keys.map(key=>map?.[key]).find(Boolean)||undocumented;
    if(reference){
      const catalog=reference.catalogue||{};
      const functions=(items,scope)=>{for(const fn of items||[]){const signature=JSON.stringify(fn),key=fn.name+'\0'+signature;if(seen.has(key)){seen.get(key).scopes.push(scope);continue;}const item={id:'function:'+seen.size+':'+fn.name,title:fn.name,section:'Functions',kind:'function',summary:description(content.functionDescriptions,fn.name),value:fn,scopes:[scope]};seen.set(key,item);add(item);for(const [index,arg]of(fn.arguments||[]).entries())add({id:'argument:'+item.id+':'+index,title:fn.name+' → '+arg.name,section:'Function arguments',kind:'argument',summary:description(content.argumentDescriptions,fn.name+'.'+arg.name,arg.name),value:arg,scopes:item.scopes,functionId:item.id});}};
      const fields=(items,scope,sourceId=scope)=>{for(const [index,field]of(items||[]).entries()){const path=Array.isArray(field.path)?field.path.join('.'):field.name||String(field.path||''),meaning=description(content.sourceFields,scope+'.'+path,scope.split(' · source profile ')[0]+'.'+path,sourceId+'.'+path,path);add({id:'field:'+scope+':'+path+':binding:'+index,title:path,section:'Source fields',kind:'field',summary:meaning+(field.dynamic_tail?' Add exactly one non-empty key segment after this prefix. This binding does not accept deeper nesting.':''),scope,value:field});}};
      functions(catalog.functions,'Scalar expressions (subject to selected source)');
      for(const source of catalog.sources||[]){const id=source.id||source.name||source.source;add({id:'source:'+id,title:id,section:'Sources & contracts',kind:'source',summary:description(content.sourceDescriptions,id),value:source});functions(source.functions,id);fields(source.fields,id);for(const [index,state]of(source.state_sources||[]).entries()){const scope=id+' · '+state.history+' · '+state.storage+(state.profile?' · source profile '+state.profile:'');add({id:'contract:'+id+':'+index,title:scope,section:'Sources & contracts',kind:'contract',summary:'A supported source, history and storage contract. Its exact fields and operations apply only within this combination.',scope,value:state});functions(state.functions,scope);fields(state.fields,scope,id);}for(const [index,contract]of(source.state_contracts||[]).entries()){const value=typeof contract==='string'?{storage:contract}:contract;add({id:'storage-contract:'+id+':'+index,title:id+' · '+(value.storage||value.name||'contract '+(index+1)),section:'Sources & contracts',kind:'contract',summary:'A storage contract named by this source. Its presence is not permission to combine arbitrary history, tables or execution profiles. Read the storage guide and validate the complete recipe.',scope:id,value});}}
      for(const [group,value]of Object.entries(reference.syntax||{})){add({id:'syntax:'+group,title:group,section:'Document fields',kind:'syntax',summary:'Current '+group+' structure. Fields are subject to the complete source and storage rules.',value});if(Array.isArray(value))for(const field of value)if(field&&typeof field==='object'&&field.name)add({id:'property:'+group+'.'+field.name,title:group+'.'+field.name,section:'Document fields',kind:'property',summary:description(content.fieldDescriptions,group+'.'+field.name,field.name),value:field,group});}
      for(const [name,value]of Object.entries(reference.limits||{}))add({id:'limit:'+name,title:name,section:'Limits',kind:'limit',summary:description(content.limitDescriptions,name),value});
      for(const [name,value]of Object.entries(reference.metadata||{}))add({id:'metadata:'+name,title:name,section:'Metadata reference',kind:'metadata',summary:description(content.fieldDescriptions,'metadata.'+name,name),value});
      for(const name of ['builtin_lookups','builtin_checkpoints','dependency_coverages','table_conflicts','steps','execution_profiles'])if(catalog[name]!==undefined)add({id:'catalogue:'+name,title:name.replaceAll('_',' '),section:'Sources & contracts',kind:'catalogue',summary:'Exact installed catalogue values. Availability still depends on the selected recipe contract and reviewed run.',value:catalog[name]});
      for(const tutorial of reference.tutorials||[])add({id:'example:'+tutorial.id,title:tutorial.title,section:'Tested examples',kind:'tutorial',summary:'A complete example checked against this build. Read the prerequisites before using it.',value:tutorial});
    }
    for(const [name,text]of Object.entries(content.operationDescriptions||{}))add({id:'operation:'+name,title:name,section:'Operations',kind:'operation',summary:text});
    for(const [name,text]of Object.entries(content.nodeDescriptions||{}))add({id:'node:'+name,title:name,section:'Node kinds',kind:'node',summary:text});
    for(const [name,text]of Object.entries(content.portDescriptions||{}))add({id:'port:'+name,title:name,section:'Ports & connections',kind:'port',summary:text});
    for(const [name,text]of Object.entries(content.glossary||{}))add({id:'glossary:'+name,title:name,section:'Glossary',kind:'glossary',summary:text});
    for(const [owner,members]of Object.entries(content.resultDescriptions||{})){
      add({id:'result:'+owner,title:owner+' result members',section:'Result members',kind:'result',summary:'Fields returned or bound by '+owner+'. Read the status and kind rules before interpreting a field; these descriptions apply to this specific result or loop binding.',owner,value:members});
      for(const [name,text]of Object.entries(members))add({id:'result:'+owner+':'+name,title:owner+'.'+name,section:'Result members',kind:'result-member',summary:text,owner,name,type:content.resultTypes?.[owner]?.[name]});
    }
    add({id:'reference-home',title:'Find the exact detail you need',section:'Reference',kind:'reference-home',summary:'The reference comes from this installed Gateway build. Choose a source or search for the name printed on a node, port, field or error.'});
    const unique=new Map();for(const entry of entries){entry.search=[entry.title,entry.summary,entry.section,...(entry.keywords||[]),entry.scope||'',...(entry.scopes||[]),entry.blocks?JSON.stringify(entry.blocks):'',entry.kind==='function'?JSON.stringify(entry.value):''].join(' ').toLowerCase();unique.set(entry.id,entry);}return [...unique.values()];
  }
  function buildNavigation(content={},entries=[]){
    const nodeMap=new Map(),entryMap=new Map(),breadcrumbs=new Map(),errors=[],byEntry=new Map(entries.map(entry=>[entry.id,entry])),slots=new Map(),slotSpecs=new Map();
    const home={id:'nav:home',title:'Recipe guide',summary:'Learn to build a recipe, then look up the exact details for your source and contract.',children:[]};nodeMap.set(home.id,home);
    function category(id,title,summary,parent){const node={id:id.startsWith('nav:')?id:'nav:'+id,title,summary:summary||'',children:[]};if(nodeMap.has(node.id)){errors.push('Duplicate navigation id: '+node.id);return nodeMap.get(node.id);}nodeMap.set(node.id,node);if(parent){node.parentId=parent.id;parent.children.push(node);}return node;}
    function place(entry,parent,title){if(!entry){errors.push('Missing navigation entry');return null;}if(entryMap.has(entry.id)){errors.push('Duplicate entry placement: '+entry.id);return entryMap.get(entry.id);}const node={id:entry.id,entryId:entry.id,title:title||entry.title,summary:entry.summary,children:[],parentId:parent.id};parent.children.push(node);entryMap.set(entry.id,node);nodeMap.set(node.id,node);return node;}
    function declared(spec,parent){if(spec.entry){const entry=byEntry.get(spec.entry);if(!entry){errors.push('Unknown navigation entry: '+spec.entry);return;}place(entry,parent,spec.title);return;}const node=category(spec.id,spec.title,spec.summary,parent);if(spec.populate){slots.set(spec.populate,node);slotSpecs.set(spec.populate,spec);}for(const child of spec.children||[])declared(child,node);}
    const declaredRoots=content.navigation?.roots;
    if(declaredRoots?.length)for(const spec of declaredRoots)declared(spec,home);
    else{const guide=category('learn','Learn recipes','Guides and editor workflows.',home);for(const entry of entries.filter(e=>e.kind==='article'))place(entry,guide);}
    const referenceNode=nodeMap.get('nav:reference')||category('reference','Exact reference','Installed sources, types, functions and fields.',home);
    const slot=(name,title)=>{if(!slots.has(name))slots.set(name,category(name,title,'',referenceNode));return slots.get(name);};
    function grouped(name,parent,groups){const members=new Map();for(const group of groups||[]){const node=category(group.id,group.title,group.summary,parent);for(const member of group.names||[]){if(members.has(member))errors.push('Duplicate '+name+' group member: '+member);members.set(member,node);}}return members;}
    const sourceRoot=slot('sources','Sources and contracts'),sourceNodes=new Map(),scopeNodes=new Map();
    for(const entry of entries.filter(e=>e.kind==='source')){const node=place(entry,sourceRoot);sourceNodes.set(entry.title,node);scopeNodes.set(entry.title,node);}
    for(const entry of entries.filter(e=>e.kind==='contract')){const sourceId=entry.id.replace(/^(?:storage-)?contract:/,'').replace(/:\d+$/,''),node=place(entry,sourceNodes.get(sourceId)||sourceRoot);if(entry.id.startsWith('contract:'))scopeNodes.set(entry.scope,node);}
    const fieldGroups=new Map();for(const entry of entries.filter(e=>e.kind==='field')){let parent=fieldGroups.get(entry.scope);if(!parent){parent=category('fields:'+entry.scope,'Event fields','Fields available in this exact source contract.',scopeNodes.get(entry.scope)||sourceRoot);fieldGroups.set(entry.scope,parent);}place(entry,parent,entry.title+' · '+types(entry.value.type)+(entry.value.dynamic_tail?' · one additional key':' · exact path'));}
    const functionRoot=slot('functions','Functions'),functionNames=new Map(),functionGroups=grouped('function',functionRoot,slotSpecs.get('functions')?.functionGroups);
    for(const entry of entries.filter(e=>e.kind==='function')){let parent=functionNames.get(entry.title);if(!parent){const family=functionGroups.get(entry.title)||(functionGroups.size?(nodeMap.get('nav:new-functions')||category('new-functions','New functions','Functions newly exposed by this installed build.',functionRoot)):functionRoot);parent=category('function:'+entry.title,entry.title,entry.summary,family);functionNames.set(entry.title,parent);}const args=(entry.value.arguments||[]).map(arg=>types(arg)).join(', '),scope=entry.scopes?.[0]?.split(' · source profile ')[0]||'',shared=entry.scopes.length>1?' · '+(entry.scopes.length-1)+' other contracts':'';place(entry,parent,entry.title+'('+args+') → '+types(entry.value.result)+' · '+scope+shared);}
    for(const entry of entries.filter(e=>e.kind==='argument'))place(entry,entryMap.get(entry.functionId)||functionRoot,entry.value.name+' · '+types(entry.value));
    const syntaxRoot=slot('syntax','Document structures'),syntaxGroups=grouped('syntax',syntaxRoot,slotSpecs.get('syntax')?.groups);for(const entry of entries.filter(e=>e.kind==='syntax'))place(entry,syntaxGroups.get(entry.title)||(syntaxGroups.size?(nodeMap.get('nav:new-structures')||category('new-structures','Newly exposed structures','Structures newly exposed by this installed build.',syntaxRoot)):syntaxRoot));
    for(const entry of entries.filter(e=>e.kind==='property'))place(entry,entryMap.get('syntax:'+entry.group)||syntaxRoot,entry.value.name);
    for(const [kind,name,title]of [['operation','operations','Operations'],['node','nodes','Canvas nodes'],['port','ports','Ports and connections'],['limit','limits','Limits'],['metadata','metadata','Metadata'],['catalogue','bindings','Other catalogue values']]){const parent=slot(name,title);for(const entry of entries.filter(e=>e.kind===kind))place(entry,parent);}
    const resultRoot=slot('results','Structured results'),resultEntries=entries.filter(e=>e.kind==='result');
    const nestedResults={cbor_map_pair:'result:cbor_item:pairs',json_pair:'result:json_item:pairs',groups_builder_entry:'operation:builder_freeze'};
    for(const entry of resultEntries.filter(e=>!Object.hasOwn(nestedResults,e.owner)))place(entry,functionNames.get(entry.owner)||entryMap.get('operation:'+entry.owner)||resultRoot);
    for(const entry of entries.filter(e=>e.kind==='result-member'&&!Object.hasOwn(nestedResults,e.owner)))place(entry,entryMap.get('result:'+entry.owner)||resultRoot,entry.name+' · '+(entry.type||'See meaning'));
    for(const [owner,parentID] of Object.entries(nestedResults)){const entry=byEntry.get('result:'+owner);if(!entry)continue;const parent=entryMap.get(parentID);place(entry,parent||resultRoot);for(const member of entries.filter(e=>e.kind==='result-member'&&e.owner===owner))place(member,entryMap.get(entry.id),member.name+' · '+(member.type||'See meaning'));}
    const tutorialRoot=slot('tutorials','Tested examples');for(const entry of entries.filter(e=>e.kind==='tutorial')){const id=entry.value.article_id||entry.value.id,parent=entryMap.get(id)||entryMap.get('tutorial-'+id.replace(/^tutorial-/,''))||(id==='tutorial-output-values'?entryMap.get('tutorial-bitcoin'):null);place(entry,parent||tutorialRoot,'Tested example: '+entry.title);}
    const glossaryRoot=entryMap.get('glossary')||slot('glossary','Glossary');for(const entry of entries.filter(e=>e.kind==='glossary'))place(entry,glossaryRoot);
    const overview=byEntry.get('reference-home');if(overview&&!entryMap.has(overview.id))place(overview,referenceNode);
    for(const entry of entries)if(!entryMap.has(entry.id)){errors.push('Unplaced entry: '+entry.id);place(entry,slot('other','More guidance'));}
    function index(node,path){const next=[...path,node];breadcrumbs.set(node.id,next);for(const child of node.children)index(child,next);node.entryCount=(node.entryId?1:0)+node.children.reduce((sum,child)=>sum+child.entryCount,0);}
    index(home,[]);return {roots:home.children,nodeMap,entryMap,breadcrumbs,errors,home};
  }
  function searchEntries(entries,query,section='',scopeIds){
    const terms=query.toLowerCase().trim().split(/\s+/).filter(Boolean);
    return entries.filter(entry=>(!section||entry.section===section)&&(!scopeIds||scopeIds.has(entry.id))&&terms.every(term=>entry.search.includes(term))).map(entry=>({entry,score:terms.reduce((n,term)=>n+(entry.title.toLowerCase()===term?20:entry.title.toLowerCase().includes(term)?5:0)+((entry.keywords||[]).some(keyword=>keyword.toLowerCase()===term)?8:0),0)})).sort((a,b)=>b.score-a.score).map(item=>item.entry);
  }
  function mount(doc){
    const win=doc.defaultView,content=win.GatewayRecipeHelpContent||{articles:[]},$=id=>doc.getElementById(id),article=$('help-article'),browse=$('help-browse'),query=$('help-search'),section=$('help-section'),scope=$('help-scope'),status=$('help-load-status');
    const el=(tag,text,cls)=>{const n=doc.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n;},button=(text,fn)=>{const n=el('button',text);n.type='button';n.addEventListener('click',fn);return n;};
    const reading=doc.querySelector('.help-reading');
    let reference=null,entries=buildEntries(content),navigation=buildNavigation(content,entries),current=null,view='article',limit=40,historyIndex=0,historyMax=0,searchBranch='',searchFocusId='',lastPage='start-here',requestedScope='',requestedKind='';
    const branchOpen=new Map();
    const pageEntry=id=>entries.find(entry=>entry.id===id),shortTitle=node=>(node?.title||'').replace(/ · source profile ([a-f0-9]{64})/g,(_,hash)=>' · profile '+hash.slice(0,8)+'…');
    function link(text,id){const a=el('a',text);a.href='#'+encodeURIComponent(id);a.dataset.helpId=id;a.addEventListener('click',event=>{if(event.button||event.ctrlKey||event.metaKey||event.shiftKey||event.altKey)return;event.preventDefault();if(view==='search')searchFocusId=id;show(id);});return a;}
    const parentMessage=value=>{if(win.parent!==win)win.parent.postMessage(value,win.location.origin);};
    const raw=(title,value)=>{const details=el('details',undefined,'help-raw');details.append(el('summary',title),el('pre',typeof value==='string'?value:JSON.stringify(value,null,2)));return details;};
    const disclosure=(title,...children)=>{const details=el('details',undefined,'help-detail');details.append(el('summary',title),...children);return details;};
    function table(headers,rows){const wrap=el('div',undefined,'help-table-wrap'),table=el('table',undefined,'help-table'),head=el('thead'),tr=el('tr');for(const h of headers){const th=el('th',h);th.scope='col';tr.append(th);}head.append(tr);table.append(head);const body=el('tbody');for(const row of rows){const r=el('tr');for(const value of row){const cell=el('td');if(value?.nodeType)cell.append(value);else cell.textContent=value===undefined?'Not specified':plain(value);r.append(cell);}body.append(r);}table.append(body);wrap.append(table);return wrap;}
    function links(items){const box=el('div',undefined,'help-link-list');for(const item of items){const automatic=String(item.label).toLowerCase()===String(item.id).replaceAll('-',' ').toLowerCase(),node=navigation.nodeMap.get(item.id),title=automatic?(node?.title||item.label):item.label;if(node)box.append(link(title,item.id));else{const missing=el('span',title+' (not available in this build)','help-unavailable-link');box.append(missing);}}return box;}
    function list(items,ordered=false){const n=el(ordered?'ol':'ul');for(const item of items||[])n.append(el('li',typeof item==='string'?item:plain(item)));return n;}
    function diagram(block){const figure=el('figure',undefined,'help-diagram'),nodes=el('div',undefined,'help-diagram-nodes'),labels=new Map();for(const node of block.nodes||[]){labels.set(node.id,node.label);const card=el('div',undefined,'help-diagram-node');card.append(el('strong',node.label));if(node.detail)card.append(el('span',node.detail));nodes.append(card);}figure.append(nodes);const caption=el('figcaption');for(const edge of block.edges||[]){const line=el('div');line.append(el('span',labels.get(edge.from)||edge.from),el('span',' → ','help-diagram-arrow'),el('span',labels.get(edge.to)||edge.to));if(edge.label)line.append(el('span',' · '+edge.label));caption.append(line);}figure.append(caption);return figure;}
    function blocks(values,target=article){for(const block of values||[]){if(block.type==='p')target.append(el('p',block.text));else if(block.type==='h2'||block.type==='h3')target.append(el(block.type,block.text));else if(block.type==='list'||block.type==='steps')target.append(list(block.items,block.type==='steps'));else if(block.type==='table')target.append(table(block.headers,block.rows));else if(block.type==='code')target.append(el('pre',block.text));else if(block.type==='diagram')target.append(diagram(block));else if(block.type==='links')target.append(links(block.items));else if(block.type==='note')target.append(el('p',block.text,'help-callout'));else if(block.type==='details'){const box=el('details',undefined,'help-detail');box.append(el('summary',block.title||'More detail'));blocks(block.blocks,box);target.append(box);}}}
    function describedFields(fields,group){return table(['Field','Type','Meaning'],fields.map(field=>[field.name,field.type||'See signature',field.description||content.fieldDescriptions?.[group+'.'+field.name]||undocumented]));}
    function sections(){section.replaceChildren();const all=el('option','All sections');all.value='';section.append(all);const kinds=[...new Set(entries.map(entry=>entry.section))];if(requestedKind&&!kinds.includes(requestedKind))kinds.push(requestedKind);for(const name of kinds){const option=el('option',name);option.value=name;section.append(option);}section.value=requestedKind;scope.replaceChildren();const any=el('option','All help');any.value='';scope.append(any);const nodes=[...navigation.roots];for(const id of [searchBranch,requestedScope])if(id&&!nodes.some(node=>node.id===id)){const branch=navigation.nodeMap.get(id);if(branch)nodes.unshift(branch);else if(id===requestedScope)nodes.unshift({id,title:(reference||status.dataset.error?'Unavailable section: ':'Loading section: ')+id,entryCount:1});}for(const node of nodes.filter(node=>node.entryCount)){const option=el('option',(node.id===searchBranch?'Current section: ':'')+shortTitle(node));option.value=node.id;scope.append(option);}scope.value=requestedScope;}
    function breadcrumb(id){const holder=$('help-breadcrumbs'),trail=navigation.breadcrumbs.get(id)||[navigation.home];holder.replaceChildren();const list=el('ol');for(const [index,node]of trail.entries()){const item=el('li'),last=index===trail.length-1&&view!=='search';if(last){const label=el('span',pageEntry(node.id)?.title||shortTitle(node));label.setAttribute('aria-current','page');label.title=node.title;item.append(label);}else item.append(link(shortTitle(node),node.id));list.append(item);}if(view==='search'){const item=el('li','Search results');item.setAttribute('aria-current','page');list.append(item);}holder.append(list);list.scrollLeft=list.scrollWidth;}
    function renderNavigation(){
      const holder=$('help-navigation'),ancestry=new Set((navigation.breadcrumbs.get(current)||[]).map(node=>node.id));holder.replaceChildren();
      function items(nodes){
        const list=el('ul');
        for(const node of nodes.filter(node=>node.entryCount)){
          const item=el('li'),row=el('div',undefined,'help-nav-row'),title=link(shortTitle(node),node.id);item.dataset.helpNode=node.id;title.title=node.title;
          if(node.id===current&&view==='article')title.setAttribute('aria-current','page');
          if(node.children.some(child=>child.entryCount)){
            const children=el('div',undefined,'help-nav-children'),toggle=button('',()=>setOpen(toggle.getAttribute('aria-expanded')!=='true',true));
            children.id='help-branch-'+encodeURIComponent(node.id);toggle.className='help-nav-toggle';toggle.dataset.helpBranch=node.id;toggle.setAttribute('aria-controls',children.id);
            const chevron=el('span','›');chevron.setAttribute('aria-hidden','true');toggle.append(chevron);let populated=false;
            function setOpen(open,record=false){
              if(open&&!populated){children.append(items(node.children));populated=true;}
              children.hidden=!open;toggle.setAttribute('aria-expanded',String(open));toggle.setAttribute('aria-label',(open?'Collapse ':'Expand ')+shortTitle(node));toggle.title=toggle.getAttribute('aria-label');
              if(record){branchOpen.set(node.id,open);remember();}
            }
            setOpen(branchOpen.has(node.id)?branchOpen.get(node.id):ancestry.has(node.id));row.append(toggle,title);item.append(row,children);
          }else{row.classList.add('help-nav-leaf');row.append(title);item.append(row);}
          list.append(item);
        }
        return list;
      }
      holder.append(items(navigation.roots));
    }
    function childPages(node){const children=node?.children.filter(child=>child.entryCount&&child.id!==current)||[];if(!children.length)return;article.append(el('h2','Explore this section'));const list=el('ul',undefined,'help-children');list.id='help-children';for(const child of children){const item=el('li'),a=link(shortTitle(child),child.id);a.title=child.title;item.append(a);if(child.children.length)item.append(el('span',child.entryCount+' entries','help-child-count'));if(child.summary)item.append(el('p',child.summary));list.append(item);}article.append(list);}
    function scopeEntries(){if(!scope.value)return;const node=navigation.nodeMap.get(scope.value),ids=new Set();function visit(item){if(item.entryId)ids.add(item.entryId);for(const child of item.children)visit(child);}if(node)visit(node);return ids;}
    function results(){
      const found=searchEntries(entries,query.value,section.value,scopeEntries()),holder=$('help-results');holder.replaceChildren();
      for(const entry of found.slice(0,limit)){
        const item=el('div'),b=link(entry.title,entry.id),scopes=entry.scope?[entry.scope]:(entry.scopes||[]),firstScope=(scopes[0]||'').replace(/source profile ([a-f0-9]{64})/g,(_,hash)=>'source profile '+hash.slice(0,12)+'…');
        const scopeLabel=firstScope+(scopes.length>1?' · '+(scopes.length-1)+' other '+(scopes.length===2?'contract':'contracts'):''),signature=entry.kind==='function'?'('+((entry.value.arguments||[]).map(arg=>types(arg)).join(', '))+') → '+types(entry.value.result):entry.kind==='argument'?types(entry.value):entry.kind==='field'?types(entry.value.type)+(entry.value.type?.optional?' (optional)':'')+' · '+(entry.value.dynamic_tail?'one additional key':'exact path'):'';
        const path=(navigation.breadcrumbs.get(entry.id)||[]).slice(1,-1).map(shortTitle).join(' › '),subtitle=[entry.section,scopeLabel,signature].filter(Boolean).join(' · '),detail=el('small',subtitle);if(scopes.length)detail.title=scopes.join('\n');
        item.setAttribute('role','listitem');b.className='help-result';b.setAttribute('aria-label',entry.title+'. '+path+'. '+subtitle);b.append(el('small',path,'help-result-path'),detail);item.append(b);holder.append(item);
      }
      if(!found.length)holder.append(el('p','No matching entry in this scope. Try All help or a shorter field or operation name.'));$('help-more').hidden=found.length<=limit;$('help-results-status').textContent=found.length.toLocaleString('en-GB')+' results'+(query.value.trim()?' for “'+query.value.trim()+'”':'')+' in '+(scope.selectedOptions[0]?.textContent||'All help')+'.';return found;
    }
    function homeShortcuts() {
      const wizard=button('Build a recipe with the Wizard',()=>parentMessage({type:'gateway:recipe-tool-open',page:'wizard'}));
      wizard.className='help-wizard-shortcut';
      if(win.parent!==win)article.append(wizard);
      const shortcuts = links([
        {id:'start-here',label:'Getting started'},
        {id:'tutorial-canvas',label:'Make your first index'},
        {id:'canvas',label:'Using the canvas'},
        {id:'ports-wires',label:'Ports and connections'},
        {id:'menus-json',label:'Recipe JSON'},
        {id:'metadata',label:'Inscription metadata'}
      ]);
      const findReference = button('Search the reference', () => {
        requestedScope = 'nav:reference';
        requestedKind = '';
        query.value = '';
        sections();
        search();
        query.focus();
      });
      shortcuts.append(findReference);
      shortcuts.classList.add('guide-shortcuts');
      article.append(shortcuts);
    }
    function updateControls() {
      const parent = view === 'search' ? navigation.home.id : navigation.nodeMap.get(current)?.parentId;
      const up = $('help-up');
      up.disabled = !parent;
      up.title = parent ? 'Up to ' + navigation.nodeMap.get(parent).title : 'At the guide home';
      up.setAttribute('aria-label',up.title);
      const targets=historyTargets();
      $('help-back').disabled=targets? !targets.back : historyIndex===0;
      $('help-forward').disabled=targets? !targets.forward : historyIndex>=historyMax;
      $('help-clear').hidden = !query.value && view !== 'search';
    }
    function historyTargets(){
      if(!win.navigation?.currentEntry)return null;
      const records=win.navigation.entries(),index=win.navigation.currentEntry.index,find=direction=>{
        for(let i=index+direction;i>=0&&i<records.length;i+=direction){const entry=records[i];if(!entry.sameDocument)break;const url=new URL(entry.url);if(url.origin===win.location.origin&&url.pathname===win.location.pathname)return entry;}
        return null;
      };
      return {back:find(-1),forward:find(1)};
    }
    function travel(direction){
      const targets=historyTargets(),target=targets?.[direction];
      if(target)win.navigation.traverseTo(target.key).finished.catch(()=>{});
      else if(!targets)direction==='back'?win.history.back():win.history.forward();
    }
    function render(entry,focus){article.replaceChildren();article.dataset.helpEntry=entry.id;article.append(el('span',entry.section,'help-section-label'));const heading=el('h1',entry.title);heading.tabIndex=-1;article.append(heading,el('p',entry.summary,'help-summary'));if(entry.id==='nav:home')homeShortcuts();const childrenFirst=['category','source','contract','syntax','article'].includes(entry.kind);if(childrenFirst)childPages(navigation.nodeMap.get(entry.id));
      if(entry.kind==='category'){}
      else if(entry.kind==='article'){blocks(entry.blocks);}
      else if(entry.kind==='function'){
        article.append(el('h2','Where this function is available'),list(entry.scopes),el('p','Use only the signature for your source and contract. A function listed here is not permission to use it in every recipe.','help-callout'));
        const args=entry.value.arguments||[];article.append(el('h2','Arguments, in order'),table(['Argument','Type','Meaning'],args.map(arg=>[arg.name,types(arg),arg.description||content.argumentDescriptions?.[entry.title+'.'+arg.name]||content.argumentDescriptions?.[arg.name]||'Argument named '+arg.name+'. Its accepted types are shown; additional semantics are not documented.'])),el('h2','Result'),el('p',types(entry.value.result)),raw('Complete installed signature',entry.value));
      }else if(entry.kind==='source'||entry.kind==='contract'){
        const value=entry.value;article.append(table(['Setting','Installed value'],Object.entries(value).filter(([key])=>!['functions','fields','state_sources','state_contracts','events'].includes(key)).map(([k,v])=>[k,plain(v)])));if(value.events?.length)article.append(el('h2','Event kinds'),list(value.events));
        if(value.fields?.length){article.append(disclosure('Event fields · '+value.fields.length,table(['Path','Type','Meaning'],value.fields.map(field=>{const path=(field.path||[]).join('.'),binding=entries.find(item=>item.kind==='field'&&item.scope===(entry.scope||entry.title)&&JSON.stringify(item.value)===JSON.stringify(field)),label=path+(field.dynamic_tail?' + one key':'');return [binding?link(label,binding.id):label,types(field.type),binding?.summary||undocumented];}))));}
        if(value.functions?.length)article.append(disclosure('Functions for this contract',links(entries.filter(e=>e.kind==='function'&&e.scopes.includes(entry.scope||entry.title)).map(e=>({id:e.id,label:e.title+'('+((e.value.arguments||[]).map(arg=>types(arg)).join(', '))+') → '+types(e.value.result)})))));
        article.append(links([{id:'storage',label:'Storage explained'},{id:'profiles',label:'Execution profiles'}]),raw('Exact installed declaration',value));
      }else if(entry.kind==='field'){const owner=(navigation.breadcrumbs.get(entry.id)||[]).slice().reverse().find(node=>['source','contract'].includes(pageEntry(node.id)?.kind));article.append(table(['Field detail','Meaning'],[['Type',types(entry.value.type)],['Presence',entry.value.type?.optional?'Optional: may be absent on an event.':'Required by this installed binding.'],['Path matching',entry.value.dynamic_tail?'Append exactly one non-empty key segment; deeper nesting is not accepted.':'Use this exact field path.'],['Source contract',owner?link(shortTitle(owner),owner.id):entry.scope]]),el('p','Check the event kind and the appropriate presence/validity rules before using optional data.'),raw('Complete installed field signature',entry.value));}
      else if(entry.kind==='syntax'){if(Array.isArray(entry.value)&&entry.value.every(v=>v&&typeof v==='object'&&v.name))article.append(disclosure('All field signatures',describedFields(entry.value,entry.title)));else if(Array.isArray(entry.value))article.append(list(entry.value));else article.append(el('p',plain(entry.value)));article.append(el('p','Internal type names in exact signatures describe the implementation; recipe documents use JSON. The local compiler checks semantic combinations.','help-callout'));}
      else if(entry.kind==='property'){article.append(table(['Property','Installed value'],Object.entries(entry.value).map(([k,v])=>[k,plain(v)])),links([{id:'syntax:'+entry.group,label:'All '+entry.group+' fields'}]));}
      else if(entry.kind==='argument'){article.append(el('p','Accepted type: '+types(entry.value)),el('h2','Available in'),list(entry.scopes),links([{id:entry.functionId,label:'Full function and argument order'}]),raw('Installed argument declaration',entry.value));}
      else if(entry.kind==='result'){
        article.append(table(['Member','Type','Meaning'],Object.entries(entry.value).map(([name,text])=>[name,content.resultTypes?.[entry.owner]?.[name]||'See meaning',text])),links(Object.keys(entry.value).map(name=>({id:'result:'+entry.owner+':'+name,label:name}))));
        const owners=entries.filter(item=>item.kind==='function'&&item.title===entry.owner);if(owners.length)article.append(el('h2','Function signatures and supported sources'),links(owners.map(item=>({id:item.id,label:item.title+' · '+item.scopes[0]}))));else if(content.operationDescriptions?.[entry.owner])article.append(links([{id:'operation:'+entry.owner,label:'Loop operation and binding'}]));
      }
      else if(entry.kind==='result-member'){if(entry.type)article.append(el('p','Result member type: '+entry.type));article.append(links([{id:'result:'+entry.owner,label:'All '+entry.owner+' result members'}]));}
      else if(entry.kind==='tutorial')renderTutorial(entry.value);
      else if(entry.kind==='reference-home'){
        article.append(el('p','Choose the part of the language you need below, or search its exact name. Each source contract, field binding, function signature and result member has its own page.'));childPages(navigation.nodeMap.get('nav:reference'));
        if(reference?.coverage)article.append(raw('Documentation coverage and checks',reference.coverage));
      }else if(entry.value!==undefined)article.append(raw('Installed value',entry.value));
      if(!['result','result-member'].includes(entry.kind)&&content.resultDescriptions?.[entry.title])article.append(links([{id:'result:'+entry.title,label:'Explore '+entry.title+' result members'}]));
      if(!childrenFirst&&entry.kind!=='reference-home')childPages(navigation.nodeMap.get(entry.id));
      for(const b of doc.querySelectorAll('[data-help-topic]')){if(b.dataset.helpTopic===entry.id)b.setAttribute('aria-current','page');else b.removeAttribute('aria-current');}if(focus)heading.focus({preventScroll:true});
    }
    function renderTutorial(tutorial){for(const [heading,items,ordered]of [['Before you begin',tutorial.prerequisites],['Follow these steps',tutorial.steps,true],['Expected results',tutorial.expected],['Limits of this example',tutorial.limitations]])if(items?.length)article.append(el('h2',heading),list(items,ordered));if(tutorial.verification)article.append(el('p',tutorial.verification,'help-callout'));
      const actions=el('div',undefined,'help-tutorial-actions'),note=el('p','Examples are drafts. Opening one does not save it or start indexing.','help-tutorial-status');note.setAttribute('role','status');
      actions.append(button('Download recipe JSON',()=>{const text=JSON.stringify(tutorial.recipe,null,2)+'\n',url=win.URL.createObjectURL(new Blob([text],{type:'application/json;charset=utf-8'})),a=el('a');a.href=url;a.download=(tutorial.id||'recipe-example').replace(/[^a-z0-9_-]/gi,'-')+'.json';a.click();win.setTimeout(()=>win.URL.revokeObjectURL(url),0);note.textContent='JSON download prepared. Use File → Import JSON to open it when ready.';}));
      article.append(actions,note,raw('Complete recipe JSON',tutorial.recipe),raw('Compiler semantic fingerprint',tutorial.semantic_hash));
    }
    function snapshot(){return {gatewayRecipeHelp:1,id:current,view,query:query.value,section:requestedKind,scope:requestedScope,limit,historyIndex,historyMax,searchBranch,searchFocusId,lastPage,scroll:reading.scrollTop,browseOpen:browse.open,branches:[...branchOpen]};}
    function hash(state){return state.view==='search'?'#search?'+new URLSearchParams({q:state.query,scope:state.scope,kind:state.section}).toString():'#'+encodeURIComponent(state.id);}
    function remember(){try{const state=snapshot();win.history.replaceState(state,'',hash(state));}catch{}}
    function push(){historyMax=historyIndex;try{const state=snapshot();win.history.pushState(state,'',hash(state));}catch{}}
    function topOf(node){reading.scrollTop=Math.max(0,node.getBoundingClientRect().top-reading.getBoundingClientRect().top+reading.scrollTop-8);}
    function refreshIndex(){navigation=buildNavigation(content,entries);for(const entry of entries)entry.search+=' '+(navigation.breadcrumbs.get(entry.id)||[]).map(node=>node.title).join(' ').toLowerCase();}
    function display({focus=true,restore}={}){
      updateControls();
      article.hidden=view==='search';$('help-search-view').hidden=view!=='search';breadcrumb(view==='search'?'nav:home':current);renderNavigation();
      if(view==='search')results();else{const node=navigation.nodeMap.get(current),entry=pageEntry(current)||(node?{id:node.id,title:node.title,summary:node.summary,section:'Guide contents',kind:'category'}:{id:current,title:reference||status.dataset.error?'Page not found':'Loading this reference page…',summary:reference||status.dataset.error?'This page is not available in this build. Use the guide contents or search for an exact name.':'The requested address is preserved while the installed reference loads.',section:'Recipe guide',kind:'missing'});render(entry,focus);if(entry.kind==='missing')article.append(links([{id:'nav:home',label:'Open guide contents'}]));}
      if(restore){browse.open=restore.browseOpen;reading.scrollTop=restore.scroll||0;const target=view==='search'?[...$('help-results').querySelectorAll('a')].find(a=>a.dataset.helpId===searchFocusId)||query:article.querySelector('h1');if(focus)target?.focus({preventScroll:true});}
      else if(focus)topOf($('help-main'));
    }
    function refreshDisplay(state){
      const active=doc.activeElement,area=article.contains(active)?article:$('help-navigation').contains(active)?$('help-navigation'):null,context=doc.hasFocus()&&area?{tag:active.tagName,id:active.dataset.helpId,branch:active.dataset.helpBranch,text:active.textContent}:null;
      display({focus:false,restore:state});
      if(context){
        const target=[...area.querySelectorAll('h1,a,button,summary,[tabindex]')].find(node=>context.id?node.dataset.helpId===context.id:context.branch?node.dataset.helpBranch===context.branch:node.tagName===context.tag&&node.textContent===context.text);
        (target||(area===article?article.querySelector('h1'):null))?.focus({preventScroll:true});
      }
    }
    function show(id,{focus=true,record=true}={}){const changed=current!==id||view!=='article';if(record&&current&&changed){remember();historyIndex++;}current=id;lastPage=id;view='article';if(win.innerWidth<1000)browse.open=false;if(record&&changed)push();display({focus});remember();parentMessage({type:'gateway:recipe-help-location',id});}
    function search(){const changed=view!=='search';if(changed){remember();historyIndex++;const node=navigation.nodeMap.get(current);searchBranch=node?.children.length?node.id:node?.parentId||'';view='search';sections();push();}limit=40;$('help-search-view').hidden=false;article.hidden=true;breadcrumb('nav:home');results();updateControls();reading.scrollTop=0;remember();}
    function restore(state){if(state?.gatewayRecipeHelp!==1)return;current=state.id;view=state.view;historyIndex=state.historyIndex||0;historyMax=Math.max(historyMax,state.historyMax||historyIndex);branchOpen.clear();for(const [id,open]of state.branches||[])branchOpen.set(id,!!open);searchBranch=state.searchBranch||'';searchFocusId=state.searchFocusId||'';lastPage=state.lastPage||current;limit=state.limit||40;query.value=state.query||'';requestedKind=state.section||'';requestedScope=state.scope||'';sections();display({restore:state});}
    query.addEventListener('input',search);section.addEventListener('change',()=>{requestedKind=section.value;search();});scope.addEventListener('change',()=>{requestedScope=scope.value;search();});$('help-clear').onclick=()=>{query.value='';requestedKind='';requestedScope='';sections();show(lastPage||'nav:home');reading.scrollTop=0;query.focus({preventScroll:true});};$('help-more').onclick=()=>{const count=$('help-results').children.length;limit+=40;results();$('help-results').children[count]?.querySelector('a')?.focus({preventScroll:true});remember();};$('help-back').onclick=()=>win.history.back();for(const b of doc.querySelectorAll('[data-help-topic]'))b.addEventListener('click',event=>{if(event.button||event.ctrlKey||event.metaKey||event.altKey||event.shiftKey)return;event.preventDefault();show(b.dataset.helpTopic);});
    function address(){const fragment=win.location.hash.slice(1);if(fragment.startsWith('search?')){const params=new URLSearchParams(fragment.slice(7));view='search';current=current||'nav:home';query.value=params.get('q')||'';requestedScope=params.get('scope')||'';requestedKind=params.get('kind')||'';sections();display();remember();}else{let id='start-here';try{if(fragment)id=decodeURIComponent(fragment);}catch{}show(id,{record:false});}}
    win.addEventListener('popstate',event=>{if(event.state?.gatewayRecipeHelp===1)restore(event.state);else{historyIndex++;address();}});win.addEventListener('hashchange',()=>{if(hash(snapshot())!==win.location.hash)address();});
    $('help-up').onclick = () => {
      const parent = view === 'search' ? navigation.home.id : navigation.nodeMap.get(current)?.parentId;
      if (parent) show(parent);
    };
    $('help-back').onclick=()=>travel('back');
    $('help-forward').onclick=()=>travel('forward');
    browse.addEventListener('toggle',remember);
    win.navigation?.addEventListener('currententrychange',updateControls);
    win.addEventListener('message', event => {
      if (event.source !== win.parent || event.origin !== win.location.origin) return;
      const message = event.data;
      if (message?.type === 'gateway:recipe-help-open' && typeof message.id === 'string') show(message.id);
    });
    doc.addEventListener('keydown',event=>{if(event.key==='Escape'&&!event.defaultPrevented){event.preventDefault();parentMessage({type:'gateway:recipe-help-editor'});}if(event.key==='/'&&!event.ctrlKey&&!event.metaKey&&!event.altKey&&!event.target.closest('input,textarea,select')){event.preventDefault();reading.scrollTop=0;query.focus({preventScroll:true});}});
    refreshIndex();sections();browse.open=false;const fragment=win.location.hash.slice(1);let initial='start-here';if(!fragment.startsWith('search?'))try{if(fragment)initial=decodeURIComponent(fragment);}catch{}if(win.history.state?.gatewayRecipeHelp===1)restore(win.history.state);else if(fragment.startsWith('search?')){const params=new URLSearchParams(fragment.slice(7));current='nav:home';view='search';query.value=params.get('q')||'';requestedKind=params.get('kind')||'';requestedScope=params.get('scope')||'';sections();display({focus:false});remember();}else show(initial,{focus:false,record:false});if(win.innerHeight<500)topOf($('help-main'));
    win.fetch('/api/v1/index/recipes/help-reference',{credentials:'same-origin',cache:'no-store'}).then(async response=>{const value=await response.json();if(!response.ok)throw Error(value.error||'The current reference could not be loaded.');if(value.version!==1||value.standard_version!==1||typeof value.application_version!=='string'||!value.catalogue||!/^[a-f0-9]{64}$/.test(value.reference_sha256||'')||!/^[a-f0-9]{64}$/.test(value.source_sha256||''))throw Error('This help-reference version is unsupported.');const state=snapshot();reference=value;entries=buildEntries(content,reference);refreshIndex();sections();status.textContent='Gateway '+value.application_version+' · Current compiler reference · '+entries.length.toLocaleString('en-GB')+' searchable entries';$('help-provenance').textContent='Recipe standard '+value.standard_version+'. Reference SHA-256: '+value.reference_sha256+'. Source SHA-256: '+value.source_sha256+'.';refreshDisplay(state);parentMessage({type:'gateway:recipe-help-ready'});}).catch(error=>{status.dataset.error='true';status.textContent=error.message+' Beginner articles remain available; current signatures and tested example downloads are unavailable.';refreshDisplay(snapshot());});
    return {show,entries:()=>entries,navigation:()=>navigation};
  }
  global.GatewayRecipeHelp={buildEntries,buildNavigation,searchEntries,mount};
  if(global.document?.getElementById('recipe-help-app'))mount(global.document);
})(typeof window==='undefined'?globalThis:window);
