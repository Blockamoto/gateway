'use strict';
const assert=require('node:assert/strict');

// Confirm only a specific test-owned replacement action. Unexpected dialogs
// elsewhere retain Playwright's normal dismissal; nothing globally accepts them.
module.exports=async function replaceDraft(page,action,{accept=true,required=false}={}){
  const pending=[];let count=0;
  const handler=dialog=>{count++;pending.push((async()=>{assert.equal(dialog.type(),'confirm');assert.match(dialog.message(),/unsaved recipe changes will be replaced/);await (accept?dialog.accept():dialog.dismiss());})());};
  page.on('dialog',handler);
  try{await action();await Promise.all(pending);if(required)assert.equal(count,1,'the unsaved replacement guard must appear');else assert(count<=1);}
  finally{page.off('dialog',handler);}
};
