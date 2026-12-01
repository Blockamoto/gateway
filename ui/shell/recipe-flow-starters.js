(function(global){
'use strict';
const field=field=>({field}),variable=v=>({var:v}),text=text=>({literal:{kind:'text',text}}),uint=n=>({literal:{kind:'uint',uint:String(n)}}),call=(call,...args)=>({call,args}),get=(obj,key)=>call('get',obj,text(key));
const input=call('eq',field('kind'),text('input')),output=call('eq',field('kind'),text('output'));
const base=(id,history,tables,body)=>({format:'gateway-recipe',version:1,id,name:id,source:'bitcoin.events',origin:0,history,storage:history==='sparse'?'rows.json.v1':'tables.cow.v1',dependencies:[],tables,ordered:{steps:[{op:'for_events',body}]}});
const entry=variable('entry'),key=call('text_concat',call('text_concat',field('input_ref'),text('/w')),call('decimal_format',get(entry,'index')));
const witnesses=base('bitcoin-witnesses','sparse',[{name:'witnesses',key:'key'}],[{op:'if',expr:input,body:[{op:'for_each',name:'entry',expr:field('witness'),body:[{op:'emit',table:'witnesses',key,expr:{object:{key,input_ref:field('input_ref'),txid:field('txid'),wtxid:field('wtxid'),witness_index:get(entry,'index'),bytes:get(entry,'value')}}}]}]}]);
const outputKey=call('output_ref',field('height'),field('tx_index'),field('vout'));
const scripts=base('bitcoin-script-tokens','sparse',[{name:'scripts',key:'ref'}],[{op:'if',expr:output,body:[{op:'let',name:'decoded',expr:call('script_tokens',field('script'))},{op:'emit',table:'scripts',key:outputKey,expr:{object:{ref:outputKey,script:field('script'),complete:get(variable('decoded'),'complete'),error_offset:get(variable('decoded'),'error_offset'),tokens:get(variable('decoded'),'tokens')}}}]}]);
const accumulate=(name,amount)=>[{op:'read',table:'counts',name:'prior',key:text(name)},{op:'let',name:'total',expr:uint(0)},{op:'if',expr:call('present',variable('prior')),body:[{op:'let',name:'total',expr:variable('prior')}]},{op:'put',table:'counts',key:text(name),expr:call('add_uint',variable('total'),amount)}];
const counts=base('bitcoin-input-state','ordered',[{name:'counts',key:'name'}],[{op:'if',expr:input,body:[...accumulate('inputs',uint(1)),...accumulate('witness_items',call('list_length',field('witness'))),{op:'for_each',name:'entry',expr:field('witness'),body:accumulate('witness_bytes',call('bytes_length',get(entry,'value')))}]}]);
global.GatewayRecipeFlowStarters={witnesses,scripts,counts};
})(typeof window==='undefined'?globalThis:window);
