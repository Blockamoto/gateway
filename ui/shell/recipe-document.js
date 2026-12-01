(function(global){
  'use strict';
  // One public document shape. Internal graph definitions are semantic ASTs,
  // never a second accepted file format. Splicing preserves opaque namespaces.
  function parse(text){
    if(typeof text!=='string'||!text.length)throw Error('A nested Gateway JSON document is required.');
    if(new TextEncoder().encode(text).length>2*1024*1024)throw Error('Recipe JSON is limited to 2 MiB.');
    let i=0;
    const fail=message=>{throw Error(message+' (JSON offset '+i+').');};
    const ws=()=>{while(i<text.length&&/[\x20\t\r\n]/.test(text[i]))i++;};
    function unicode(value){for(let n=0;n<value.length;n++){const c=value.charCodeAt(n);if(c>=0xd800&&c<=0xdbff){const next=value.charCodeAt(++n);if(!(next>=0xdc00&&next<=0xdfff))fail('Unpaired Unicode surrogate');}else if(c>=0xdc00&&c<=0xdfff)fail('Unpaired Unicode surrogate');}}
    function string(){
      const start=i;if(text[i++]!=='"')fail('Expected a JSON string');
      let ended=false;while(i<text.length){const c=text[i++];if(c==='"'){ended=true;break;}if(c==='\\'){if(i>=text.length)break;i++;}else if(c.charCodeAt(0)<32)fail('Invalid control character');}
      if(!ended)fail('Unterminated JSON string');let value;try{value=JSON.parse(text.slice(start,i));}catch{fail('Invalid JSON string');}unicode(value);return value;
    }
    function value(depth){
      if(depth>128)fail('JSON nesting limit exceeded');ws();const start=i,c=text[i];let kind,members;
      if(c==='{'){
        kind='object';members=Object.create(null);i++;ws();
        if(text[i]!=='}')for(;;){ws();const key=string();if(Object.hasOwn(members,key))fail('Duplicate JSON key '+JSON.stringify(key));ws();if(text[i++]!==':')fail('Expected colon');members[key]=value(depth+1);ws();if(text[i]!==',')break;i++;}
        if(text[i++]!=='}')fail('Expected closing object');
      }else if(c==='['){kind='array';i++;ws();if(text[i]!==']')for(;;){value(depth+1);ws();if(text[i]!==',')break;i++;}if(text[i++]!==']')fail('Expected closing array');}
      else if(c==='"'){kind='string';string();}
      else if(text.startsWith('true',i)||text.startsWith('false',i)){kind='boolean';i+=c==='t'?4:5;}
      else if(text.startsWith('null',i)){kind='null';i+=4;}
      else{const match=text.slice(i).match(/^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/);if(!match)fail('Expected a JSON value');kind='number';i+=match[0].length;}
      return {start,end:i,kind,members};
    }
    const root=value(0);ws();if(i!==text.length)fail('Unexpected trailing JSON');return root;
  }
  function inspect(text){
    const root=parse(text);
    if(root.kind==='object'&&Object.keys(root.members).some(key=>key!=='gateway'&&key.toLowerCase()==='gateway'))throw Error('The gateway namespace is case-sensitive.');
    if(root.kind!=='object'||root.members.gateway?.kind!=='object'||root.members.gateway.members.recipe?.kind!=='object')throw Error('Use the nested Gateway recipe format: {"gateway":{"recipe":{...}}}. Earlier preview recipe files are not supported.');
    if(Object.keys(root.members.gateway.members).some(key=>key!=='recipe'&&key.toLowerCase()==='recipe'))throw Error('The recipe namespace is case-sensitive.');
    if(root.members.format&&JSON.parse(text.slice(root.members.format.start,root.members.format.end))==='gateway-recipe')throw Error('Conflicting flat and nested recipe representations.');
    const node=root.members.gateway.members.recipe;
    if(Object.keys(node.members).some(key=>key.toLowerCase()==='format'))throw Error('gateway.recipe identifies the format; a format field is not supported.');
    const version=node.members.version;
    if(!version||text.slice(version.start,version.end)!=='1')throw Error('gateway.recipe.version must be integer 1.');
    const recipeJSON=text.slice(node.start,node.end),definition={format:'gateway-recipe',...JSON.parse(recipeJSON)};
    return {definition,recipeJSON,start:node.start,end:node.end};
  }
  function read(text){return inspect(text).definition;}
  function write(definition,previous){
    if(!definition||typeof definition!=='object'||Array.isArray(definition)||definition.version!==1||definition.gateway)throw Error('A recipe definition with version 1 is required.');
    if(definition.format!==undefined&&definition.format!=='gateway-recipe')throw Error('Unsupported internal recipe definition.');
    const recipe=Object.fromEntries(Object.entries(definition).filter(([key])=>key!=='format'));
    const body=JSON.stringify(recipe,null,2);if(typeof body!=='string')throw Error('Invalid recipe definition.');
    let result;
    if(previous!==undefined&&previous!==null&&previous!==''){
      const old=inspect(previous),line=previous.slice(previous.lastIndexOf('\n',old.start-1)+1,old.start),indent=(line.match(/^\s*/)||[''])[0];
      result=previous.slice(0,old.start)+body.replace(/\n/g,'\n'+indent)+previous.slice(old.end);
    }else result='{\n  "gateway": {\n    "recipe": '+body.replace(/\n/g,'\n    ')+'\n  }\n}\n';
    inspect(result);return result;
  }
  global.GatewayRecipeDocument={read,inspect,write};
})(typeof window==='undefined'?globalThis:window);
