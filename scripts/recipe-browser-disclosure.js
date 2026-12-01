'use strict';
const assert=require('node:assert/strict');
// Open the real labelled disclosures, as a user would, before authoring controls.
module.exports=async function revealRecipeControl(control){
 assert.equal(await control.count(),1,'disclosure helper needs one control, including when hidden');
 const page=control.locator('xpath=ancestor::*[@data-recipe-tool-page]');
 if(await page.count()){
  const name=await page.getAttribute('data-recipe-tool-page'),document=control.locator('xpath=ancestor::html'),expand=document.locator('#recipe-tools-expand');
  if(await expand.isVisible())await expand.click();
  const tab=document.locator('#recipe-tool-tab-'+name),workspace=document.locator('#index-timeline'),maximised=await workspace.getAttribute('data-maximized-panel');
  // A maximised panel can cover an underlying tab without making its DOM box
  // invisible. Restore through the real control before reaching across panes.
  if(maximised&&maximised!=='viewport')await document.locator('#workspace-'+maximised+'-fullscreen').click();
  await tab.click();
 }
 const parents=control.locator('xpath=ancestor::details');
 for(let i=0;i<await parents.count();i++){
  const details=parents.nth(i);
  if(!await details.evaluate(node=>node.open||node.classList.contains('recipe-tool-content')))await details.locator(':scope > summary').click();
 }
};
