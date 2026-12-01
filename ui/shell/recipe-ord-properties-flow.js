(function(global){
  'use strict';
  // These helpers expand into ordinary instructions. No property schema or
  // Ord-specific operation is implemented by the runtime encoding primitives.
  const f=field=>({field}),v=name=>({var:name}),lit=(kind,value)=>({literal:{kind,[kind]:value}}),u=n=>lit('uint',String(n)),b=n=>lit('bool',n),t=s=>lit('text',s),bytes=s=>lit('bytes',s),empty=()=>bytes(''),list=()=>lit('list',[]),call=(call,...args)=>({call,args}),get=(x,k)=>call('get',x,t(k)),obj=object=>({object}),set=(name,expr)=>({op:'let',name,expr}),when=(expr,body,otherwise=[])=>({op:'if',expr,body,...(otherwise.length?{else:otherwise}:{})}),each=(name,expr,body)=>({op:'for_each',name,expr,body}),eq=(a,c)=>call('eq',a,c),and=(a,c)=>call('and',a,c),or=(a,c)=>call('or',a,c),not=a=>call('not',a),present=a=>call('present',a),le=(a,c)=>call('less_equal',a,c),size=a=>call('bytes_length',a),kind=(a,k)=>eq(get(a,'kind'),t(k)),definite=a=>not(get(a,'indefinite')),decode=a=>call('cbor_item',a,b(false)),bad=()=>set('properties_valid',b(false)),append=(name,x)=>set(name,call('list_append',v(name),x)),attr=prefix=>obj({has_title:v(prefix+'_has_title'),title:v(prefix+'_title'),traits:v(prefix+'_traits')});
  const integer=a=>and(or(kind(a,'unsigned'),kind(a,'negative')),le(get(a,'uint'),u('9223372036854775807')));
  function numericMap(raw,prefix,body){
    return [set(prefix+'_map',decode(raw)),when(not(kind(v(prefix+'_map'),'map')),[bad()]),
      each(prefix+'_pair',get(v(prefix+'_map'),'pairs'),[
        set(prefix+'_key',decode(get(get(v(prefix+'_pair'),'value'),'key'))),set(prefix+'_value',decode(get(get(v(prefix+'_pair'),'value'),'value'))),
        when(not(integer(v(prefix+'_key'))),[bad()]),set(prefix+'_key_number',u('18446744073709551615')),when(and(integer(v(prefix+'_key')),kind(v(prefix+'_key'),'unsigned')),[set(prefix+'_key_number',get(v(prefix+'_key'),'uint'))]),...body
      ])
    ];
  }
  function attributes(raw,prefix){
    const value=v(prefix+'_value'),key=v(prefix+'_key_number'),tk=v(prefix+'_trait_key'),tv=v(prefix+'_trait_value');
    return [set(prefix+'_has_title',b(false)),set(prefix+'_title',t('')),set(prefix+'_traits',list()),...numericMap(raw,prefix,[
      when(eq(key,u(0)),[when(kind(value,'null'),[set(prefix+'_has_title',b(false)),set(prefix+'_title',t(''))],[when(and(kind(value,'text'),definite(value)),[set(prefix+'_has_title',b(true)),set(prefix+'_title',get(value,'text'))],[bad()])])]),
      when(eq(key,u(1)),[set(prefix+'_traits',list()),set(prefix+'_names',list()),when(and(kind(value,'map'),definite(value)),[
        each(prefix+'_trait_pair',get(value,'pairs'),[
          set(prefix+'_trait_key',decode(get(get(v(prefix+'_trait_pair'),'value'),'key'))),set(prefix+'_trait_value',decode(get(get(v(prefix+'_trait_pair'),'value'),'value'))),
          when(and(and(kind(tk,'text'),definite(tk)),not(call('list_contains',v(prefix+'_names'),get(tk,'text')))),[
            append(prefix+'_names',get(tk,'text')),
            when(or(or(kind(tv,'bool'),kind(tv,'null')),or(and(kind(tv,'text'),definite(tv)),integer(tv))),[
              append(prefix+'_traits',obj({name:get(tk,'text'),value:obj({kind:get(tv,'kind'),uint:get(tv,'uint'),text:get(tv,'text'),bool:get(tv,'bool')})}))
            ],[bad()])
          ],[bad()])
        ])
      ],[bad()])])
    ])];
  }
  const galleryItem=[set('item_id',t('')),set('item_index',u(0)),set('item_attrs',obj({has_title:b(false),title:t(''),traits:list()})),
    ...numericMap(get(v('gallery_item'),'value'),'item',[
      when(eq(v('item_key_number'),u(0)),[when(kind(v('item_value'),'null'),[set('item_id',t(''))],[when(and(kind(v('item_value'),'bytes'),definite(v('item_value'))),[
        ...global.GatewayOrdFlow.decodeReference(get(v('item_value'),'bytes'),'item_reference'),when(present(v('item_reference')),[set('item_id',v('item_reference'))],[bad()])
      ],[bad()])])]),
      when(eq(v('item_key_number'),u(1)),[...attributes(get(v('item_value'),'raw'),'item_attr'),set('item_attrs',attr('item_attr'))]),
      when(eq(v('item_key_number'),u(2)),[when(kind(v('item_value'),'null'),[set('item_index',u(0))],[when(and(kind(v('item_value'),'unsigned'),le(get(v('item_value'),'uint'),u('4294967295'))),[set('item_index',get(v('item_value'),'uint'))],[bad()])])])
    ]),append('pending_gallery',obj({id:v('item_id'),index:v('item_index'),attributes:v('item_attrs')}))
  ];
  const interpret=[...numericMap(get(v('properties_root'),'raw'),'root',[
    when(eq(v('root_key_number'),u(0)),[set('pending_gallery',list()),when(kind(v('root_value'),'array'),[each('gallery_item',get(v('root_value'),'items'),galleryItem)],[bad()])]),
    when(eq(v('root_key_number'),u(1)),[...attributes(get(v('root_value'),'raw'),'root_attr'),set('properties_attributes',attr('root_attr'))]),
    when(eq(v('root_key_number'),u(2)),[when(and(kind(v('root_value'),'bytes'),definite(v('root_value'))),[set('packed_ids',get(v('root_value'),'bytes'))],[bad()])])
  ]),set('gallery_complete',b(true)),each('pending_item',v('pending_gallery'),[
    set('resolved_item',get(v('pending_item'),'value')),set('resolved_id',get(v('resolved_item'),'id')),set('packed_start',call('mul_uint',get(v('pending_item'),'index'),u(32))),set('packed_end',call('add_uint',v('packed_start'),u(32))),
    when(le(v('packed_end'),size(v('packed_ids'))),[set('resolved_id',call('text_concat',call('text_concat',call('bytes_hex',call('bytes_reverse',call('bytes_slice',v('packed_ids'),v('packed_start'),v('packed_end')))),t('i')),call('decimal_format',get(v('resolved_item'),'index'))))]),
    when(eq(v('resolved_id'),t('')),[set('gallery_complete',b(false))]),append('properties_gallery',obj({id:v('resolved_id'),attributes:get(v('resolved_item'),'attributes')}))
  ]),when(not(v('gallery_complete')),[set('properties_gallery',list())])];
  const body=[set('properties_status',t('absent')),set('properties_valid',b(true)),set('properties_attributes',obj({has_title:b(false),title:t(''),traits:list()})),set('properties_gallery',list()),set('pending_gallery',list()),set('packed_ids',empty()),
    set('property_chunks',call('object_find',f('fields'),t('11'))),when(present(v('property_chunks')),[
      set('properties_status',t('invalid')),set('property_bytes',empty()),each('property_chunk',v('property_chunks'),[set('property_bytes',call('bytes_concat',v('property_bytes'),get(v('property_chunk'),'value')))]),
      {op:'require',name:'properties_byte_budget',expr:le(size(v('property_bytes')),u(4000000))},
      set('property_encoding',call('object_find',f('fields'),t('13'))),when(present(v('property_encoding')),[
        when(call('bytes_equal',call('list_at',v('property_encoding'),u(0)),bytes('YnI=')),[
          set('property_limit',call('mul_uint',size(v('property_bytes')),u(30))),when(not(le(v('property_limit'),u(4000000))),[set('property_limit',u(4000000))]),set('property_decoded',call('bytes_brotli',v('property_bytes'),v('property_limit'))),
          when(eq(get(v('property_decoded'),'state'),t('value')),[set('property_bytes',get(v('property_decoded'),'bytes'))],[bad()])
        ],[bad()])
      ]),when(v('properties_valid'),[
        set('properties_root',call('cbor_item',v('property_bytes'),b(true))),when(eq(get(v('properties_root'),'state'),t('value')),interpret,[bad()])
      ]),when(v('properties_valid'),[set('properties_status',t('known'))],[set('properties_attributes',obj({has_title:b(false),title:t(''),traits:list()})),set('properties_gallery',list())])
    ]),{op:'emit',table:'properties',key:f('ref'),expr:obj({ref:f('ref'),id:f('id'),height:f('height'),properties:obj({status:v('properties_status'),attributes:v('properties_attributes'),gallery:v('properties_gallery')})})}
  ];
  // The consumer is an authoring fragment. Its fields are checked against the
  // producer's row schema during composition, before a definition is saved.
  const consumer={format:'gateway-recipe',version:1,id:'ord-properties-consumer',name:'Ord property schema',source:'bitcoin.reveal',origin:0,history:'sparse',storage:'rows.json.v1',dependencies:[],tables:[{name:'properties',key:'ref'}],ordered:{steps:[{op:'for_events',body}]}};
  const definition=()=>{const P=global.GatewayRecipeFlowProgram,d=P.compose(global.GatewayOrdFlow.definition,consumer,{id:'ord-properties-from-bitcoin',name:'Ord properties from Bitcoin bytes'});return P.compile(d,P.shareInputs(d.flow));};
  const metadataDefinition=()=>{
    const P=global.GatewayRecipeFlowProgram,metadataConsumer={...consumer,id:'ord-metadata-consumer',name:'CBOR metadata',tables:[{name:'metadata',key:'ref'}],ordered:{steps:[{op:'for_events',body:[
      set('metadata_status',t('absent')),set('metadata_item',call('cbor_item',f('metadata'),b(false))),
      when(present(call('object_find',f('fields'),t('05'))),[when(eq(get(v('metadata_item'),'state'),t('value')),[set('metadata_status',t('known'))],[set('metadata_status',t('invalid'))])]),
      {op:'emit',table:'metadata',key:f('ref'),expr:obj({ref:f('ref'),id:f('id'),height:f('height'),metadata:obj({status:v('metadata_status'),item:v('metadata_item')})})}
    ]}]}},d=P.compose(global.GatewayOrdFlow.definition,metadataConsumer,{id:'ord-metadata-from-bitcoin',name:'Ord metadata from Bitcoin bytes'});
    return P.compile(d,P.shareInputs(d.flow));
  };
  global.GatewayOrdPropertiesFlow={consumer,definition,metadataDefinition};
})(typeof window==='undefined'?globalThis:window);
