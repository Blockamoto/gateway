// Editable examples. The recipe carries every rule, even when opened elsewhere.
(function(global){
  'use strict';
  const escape=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'})[c]);
  const base={name:'Extract inscriptions',start:[{op:0},{op:99},{push:'6f7264'}],end:104,separator:'',
    fields:[{tag:'01',name:'content_type',type:'utf8'}]};
  // Active single-slot registry from bitmapChainRegistryFor(bitmap-district-chain-dev-v1).
  const registry='850b7e6b4fa103c3016caf284e3b8e76c5a6183e108fa887f42f30d6db301428';
  const rule={pattern:'{district}.bitmap',media:'text/plain',media_field:'content_type',max_height:'district',charset:'bytes'};
  const district={...base,name:'Read district claims',body_rule:rule};
  const canonical={...district,name:'Read exact district bytes',body_rule:{...rule,charset:'bytes'}};
  const parcel={...base,name:'Read parcel candidates',fields:[...base.fields,{tag:'03',name:'parent',type:'ref'}],
    body_rule:{...rule,pattern:'{parcel}.{district}.bitmap',max_height:''}};
  const linkConfig={registry_pattern:'{district}.bitmap',claim_pattern:'{parcel}.{district}.bitmap',
    registry_key:'district',item_key:'parcel',media:'text/plain',start:792435};
  const linkOutputs={registered_id:'text',target_count:'uint',parent_matches:'bool',within_target:'bool',
    claim_status:'text',claim_valid:'bool',claim_winner_id:'text'};
  function validateLink(c){
    const key=k=>typeof k==='string'&&/^[a-z][a-z0-9_]{0,47}$/.test(k);
    if(!c||Object.keys(c).sort().join()!==Object.keys(linkConfig).sort().join()||
        !Number.isSafeInteger(c.start)||c.start<0||c.start>2147483647)
      throw Error('Choose a starting height and the two claim patterns.');
    const keys=[c.registry_key,c.item_key];
    const reserved=new Set(['memory_found','memory_applied','memory_before','memory_after','memory_status',
      'match_index','script_offset','item_index','token_index','pairs','has_body','diagnostics','trace','trace_truncated']);
    if(keys[0]===keys[1]||keys.some(k=>!key(k)||reserved.has(k)||Object.hasOwn(linkOutputs,k)))
      throw Error('Choose two distinct capture names.');
    if(typeof c.media!=='string'||(c.media&&!/^[!#$%&'*+.^_\x60|~a-zA-Z0-9-]+\/[!#$%&'*+.^_\x60|~a-zA-Z0-9-]+$/.test(c.media)))
      throw Error('Choose a media type or leave it blank.');
    for(const [pattern,n] of [[c.registry_pattern,1],[c.claim_pattern,2]]){
      if(typeof pattern!=='string'||!/^[ -~]{1,256}$/.test(pattern))throw Error('Use a printable ASCII pattern.');
      const captures=captureFields(pattern,new Set());
      if(captures.length!==n||captures.some(([name,kind])=>kind!=='number'||!keys.slice(0,n).includes(name)))
        throw Error('Match the registration number in both patterns and the item number in the child pattern.');
    }
    return c;
  }
  function linkKinds(c){
    validateLink(c);
    return {...linkOutputs,[c.registry_key]:'uint',[c.item_key]:'uint'};
  }
  function linkedPreset(){
    const positions={...global.GatewayPositionRules.defaults(),marker:'6f7264',parent_tag:'03',start:792435};
    return {title:'Bitmap parcel claims',group:'Inscriptions & Bitmap',
      description:'From Genesis, check the first District registration, transaction bounds and the parent spend. Keep the decisions and first eligible Parcels. Experimental.',
      recipe:['blocks','state from 0','ingredient decoded_tx','number_positions '+token(positions),
        'link_claims '+token(linkConfig),'collect parcel_checks','filter claim_valid eq true','collect parcels'].join('\n')};
  }
  function token(value){
    const bytes=new TextEncoder().encode(JSON.stringify(value));
    return btoa(Array.from(bytes,b=>String.fromCharCode(b)).join('')).replace(/\+/g,'-').replace(/\//g,'_').replace(/=+$/,'');
  }
  function example(s,label,title,bottle,description,first='',digest=''){
    const encoded=token(s);
    const recipe=['blocks',first&&'state from 792435','ingredient decoded_witness_script','structure '+encoded,
      first&&'first by '+first,digest&&'commit by '+first+' '+digest,'collect '+bottle].filter(Boolean).join('\n');
    return {s,label,title,recipe,description};
  }
  const presets=[
    example(base,'Inscriptions example','Inscriptions','inscriptions',
      'Read inscription envelopes from witness script candidates. Keep the tags, joined content and source positions.'),
    example(district,'Bitmap districts','Bitmap districts','districts',
      'From block 792435, keep the first eligible claim per district. Match exact ASCII bytes in text/plain, ignore the charset and check the reveal height.','district'),
    example(parcel,'Bitmap parcel candidates','Bitmap parcel candidates','parcel_candidates',
      'Match exact ASCII bytes and read the first declared parent. Use Bitmap parcel claims to check the winning district, parent spend and transaction count.'),
    example(canonical,'Bitmap district chain','Bitmap district chain','district_chain',
      'Commit exact-byte district matches from the first 0.bitmap, including empty blocks. Uses the legacy registry. This does not certify the input history.','district',registry)
  ];
  // These are full recipes, not additional envelope readers. Every parsing
  // and filtering step can be edited independently of the inscription marker.
  function referenceRecipe(){
    const references={...base,name:'Read recursive references',body_rule:{
      pattern:"/content/{source_id:hex64+'i'+u32}",media:'',media_field:'',max_height:'',charset:'bytes'}};
    return ['ingredient decoded_witness_script','structure '+token(references),'collect references'];
  }
  function messages(){
    const metadata={...base,name:'Read inscription metadata',fields:[{tag:'05',name:'metadata',type:'concat'}]};
    const prefix=s=>['blocks','ingredient decoded_witness_script','structure '+token(s),'since 767430'];
    // Token quantities are strings. Keep precision and the original spelling.
    const brc20=[['protocol','p'],['operation','op'],['ticker','tick'],['amount','amt'],
      ['maximum','max'],['limit','lim'],['decimals','dec']].map(([name,key])=>({name,path:[key],type:'text'}));
    function message(title,description,protocol,keys,bottle,...conditions){
      const fields=Object.entries({protocol:'p',operation:'op',...keys}).map(([name,key])=>({name,path:[key],type:'text'}));
      return {title,description,group:'Protocols',recipe:[...prefix(base),'field body','parse json '+token(fields),
        'filter protocol eq '+protocol,...conditions,'collect '+bottle].join('\n')};
    }
    const properties=[
      {name:'name',path:['name'],type:'text'},
      {name:'description',path:['description'],type:'text'},
      {name:'edition',path:['edition'],type:'uint'},
      {name:'first_trait',path:['attributes',0,'trait_type'],type:'text'},
      {name:'first_value',path:['attributes',0,'value'],type:'text'}
    ];
    return [
      ...(global.GatewayPositionRules?[linkedPreset()]:[]),
      {title:'SRC-20 messages',group:'Protocols',description:'Read deploy, mint and transfer fields from Stamps. Message data only, without balance checks.',
        recipe:['blocks','ingredient decoded_tx','resolve stamps','filter protocol eq SRC-20','field content',
          'parse json '+token([...brc20,...['amt','max','lim','dec'].map(key=>({name:key+'_units',path:[key],type:'uint'}))]),'collect src20_messages'].join('\n')},
      message('BRC-420 deployments','Read proposed licenses and royalty prices. Confirm source ownership separately.',
        'brc-420',{source_id:'id',name:'name',maximum:'max',price:'price'},'brc420_deployments','filter operation eq deploy'),
      message('BRC 2.0 messages','Read programmable contract deployments, calls and signed transaction data without executing them.',
        'brc20-prog',{contract:'c',inscription_id:'i',data:'d',encoded:'b'},'brc2_messages'),
      message('BRC 2.0 withdrawals','Read requests to withdraw from the programmable module. Execution status is unknown.',
        'brc20-module',{module:'module',ticker:'tick',amount:'amt'},'brc2_withdrawals','filter operation eq withdraw','filter module eq BRC20PROG'),
      {title:'BRC-20 messages',description:'Read inscription bodies with p equal to brc-20. Inspect operations, tickers and exact amount text. Balances and transfer validity are outside this recipe.',
        recipe:[...prefix(base),'field body','parse json '+token(brc20),'filter protocol eq brc-20','collect brc20_messages'].join('\n')},
      {title:'Inscription metadata (CBOR)',description:'Join tag 5 bytes in order. Read a name, description, edition and the first attribute. Edit the paths to match your metadata.',
        recipe:[...prefix(metadata),'field metadata','parse cbor '+token(properties),'collect inscription_metadata'].join('\n')}
    ];
  }
  // Mirror alchemy_structure._body_rule. Only bounded tokens are allowed.
  function captureFields(pattern,names){
    const parts=pattern.split(/\{([^{}]*)\}/),captures=[];
    if(parts.length>17)throw Error('Use at most eight captures.');
    for(const [i,part] of parts.entries()){
      if(i%2){
        const match=/^([a-z][a-z0-9_]{0,47})(?::(.*))?$/.exec(part);
        if(!match||names.has(match[1]))throw Error('Give each capture a unique lowercase field name.');
        const [,name,spec='u64']=match,components=spec.split('+');
        if(components.length>8)throw Error('Use up to eight components per capture.');
        const decimal=t=>/^u(?:8|16|32|64)$/.test(t);
        for(const [n,token] of components.entries()){
          if(n&&decimal(components[n-1])&&!/^'[^0-9'+{}][^'+{}]*'$/.test(token))
            throw Error('Follow a decimal component with a non-digit separator.');
          if(!decimal(token)&&!(/^hex[1-9][0-9]{0,2}$/.test(token)&&Number(token.slice(3))<=256)&&!/^'[^'+{}]+'$/.test(token))
            throw Error('Use hex1 to hex256, u8, u16, u32, u64 or a quoted literal.');
        }
        names.add(name);
        captures.push([name,components.length===1&&decimal(components[0])?'number':'text']);
      }else if(/[{}]/.test(part)||(i&&(/^\d/.test(part)||(!part&&i<parts.length-1)))){
        throw Error('Separate captures with non-digit literals.');
      }
    }
    return captures;
  }
  function fields(s){
    return captureFields(s.body_rule?.pattern||'',new Set());
  }
  function editor(s){
    const r=s.body_rule||{};
    return '<section><details '+(s.body_rule?'open':'')+'><summary>4 · Match body text (optional)</summary>'+
      '<label>Exact ASCII pattern<input id="al-body-pattern" spellcheck="false" maxlength="256" value="'+escape(r.pattern)+'" placeholder="{number}.example"></label>'+
      '<small>Use {name} for a decimal without leading zeros or {name:u32} for a 32-bit number. {key:hex8} matches eight lowercase hex characters. Join parts as text with {id:hex8+&apos;-&apos;+u32}.</small>'+
      '<div class="al-row"><label>Media type<input id="al-body-media" placeholder="Any" value="'+escape(r.media)+'"></label>'+
      '<label>Type field<input id="al-body-media-field" placeholder="content_type" value="'+escape(r.media_field)+'"></label></div>'+
      '<label>Text encoding<select id="al-body-charset"><option value="bytes">Exact ASCII bytes</option>'+
      '<option value="declared" '+(r.charset==='declared'?'selected':'')+'>Declared charset · strict</option></select></label>'+
      '<label>Number limited to reveal height<input id="al-body-limit" placeholder="Optional field name" value="'+escape(r.max_height)+'"></label>'+
      '<small>Only matching bodies pass through. Each capture becomes an extractable field.</small></details></section>';
  }
  function read(controls,names){
    const value=id=>controls.querySelector('#al-body-'+id).value;
    const pattern=value('pattern'),media=value('media').trim().toLowerCase(),max_height=value('limit').trim();
    if(!pattern&&!media&&!max_height)return {};
    if(!/^[ -~]{1,256}$/.test(pattern))throw Error('Enter a printable ASCII pattern up to 256 characters.');
    const media_field=media?(value('media-field').trim()||'content_type'):'';
    if(media&&!Array.from(controls.querySelectorAll('[data-rule="tag"]')).some(row=>
      row.children[1].value.trim().toLowerCase().replace(/\s+/g,'_')===media_field&&row.children[2].value==='utf8')){
      throw Error('Map the media type to a text field in step 2.');
    }
    const captures=captureFields(pattern,names);
    if(max_height&&!captures.some(([name,type])=>type==='number'&&name===max_height))
      throw Error('Use a captured number for the height limit.');
    const charset=value('charset');
    if(charset==='declared'&&!media)throw Error('Set a media type to read the declared charset.');
    return {body_rule:{pattern,media,media_field,max_height,charset}};
  }
  global.GatewayAlchemyProtocols={presets,editor,fields,read,registry,messages,referenceRecipe,linkConfig,linkKinds,validateLink};
})(window);
