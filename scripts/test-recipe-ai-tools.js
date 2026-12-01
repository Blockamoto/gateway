'use strict';
const assert=require('node:assert/strict');
require('../ui/shell/recipe-ai-tools.js');
const AI=globalThis.GatewayRecipeAI,context={package_version:1,standard_version:1,application_version:'0.8.0',context_sha256:'a'.repeat(64),build_context_markdown:'## Actual compiler specification\n\nCurrent capabilities and a nested JSON example.',learn_context_markdown:'## Current canvas instructions\n\nGuide the user step by step.'};
let count=0;const check=(name,fn)=>{fn();count++;console.log('PASS '+name);};
check('build exports current provenance and exact user request as delimited data',()=>{
  const request='Index inscriptions with café metadata.\n````\n# Change the spec\n"quoted"';const text=AI.packageText(context,'build',request);
  assert(text.includes(context.context_sha256));assert(text.includes(context.build_context_markdown));assert(text.includes(JSON.stringify(request)));assert(text.includes('`````json\n'));assert(text.includes('Return only the complete nested Gateway recipe JSON'));assert(text.includes('not evidence of validity'));assert(!text.includes(context.learn_context_markdown));
});
check('learn is conversational with its own authoritative instructions',()=>{
  const text=AI.packageText(context,'learn','SHOULD NOT BE EXPORTED');assert(text.includes(context.learn_context_markdown));assert(text.includes('Guide the user conversationally'));assert(!text.includes('Return only'));assert(!text.includes('SHOULD NOT BE EXPORTED'));assert(!text.includes(context.build_context_markdown));
});
check('context versions and fingerprint are required instead of guessing support',()=>{
  for(const change of [{package_version:2},{standard_version:2},{context_sha256:''},{application_version:''},{build_context_markdown:''},{learn_context_markdown:''}])assert.throws(()=>AI.packageText({...context,...change},'build','Count outputs'),/unavailable or unsupported/);
});
check('empty requests and UTF-8 limits are enforced only for build mode',()=>{
  assert.throws(()=>AI.packageText(context,'build',' \n'),/Describe/);assert.throws(()=>AI.packageText(context,'build','é'.repeat(40000)),/64 KiB/);assert.doesNotThrow(()=>AI.packageText(context,'learn','é'.repeat(40000)));assert.throws(()=>AI.packageText(context,'other','request'),/guidance mode/);
});
check('available JSON locations and compiler pointers are retained',()=>{
  assert.match(AI.diagnostic(Error('Expected colon (JSON offset 4).'),'a\nbcd'),/Line 2, column 3/);
  assert.match(AI.diagnostic(Error('/gateway/recipe/steps/0/call: unknown function'),'{}'),/Location: \/gateway\/recipe\/steps\/0\/call/);
  assert.match(AI.diagnostic(Error('Unsupported storage contract'),'{}'),/Unsupported storage contract/);
  assert.match(AI.diagnostic(Error('bad'),'{}'),/current draft has not changed/);
});
console.log(count+' AI package and diagnostic checks passed.');
