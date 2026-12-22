'use strict';
// Test inputs for authoring custom fields. Preserve the pre-RC9 formula
// order so the original import fixture still exercises its exact signature.
const running={scope:'blocks',source:'Cumulative output sats = SUM_BEFORE([Block output sats]) + [Block output sats]'};
const throughOutput={scope:'outputs',source:'Output sats so far = SUM_BEFORE(value_sats) + value_sats'};
function template(key){
  const base=require('../examples/table-index-'+key+'.json');
  const formulas=base.formulas.slice();
  if(key==='chain')formulas.splice(formulas.findIndex(f=>f.source.startsWith('Block output sats ='))+1,0,running);
  if(key==='outpoints')formulas.push(throughOutput);
  return {...base,formulas};
}
module.exports={template,running,throughOutput};
