'use strict';
window.GatewayIndexBrowser=(()=>{
  function mount({document:doc,root,sparsePolicy}){
    let active=false;
    const inspector=window.GatewayTableFields.mount({document:doc,root,sparsePolicy});
    return {
      activate(h){active=true;inspector.activate(h);},
      follow(value){if(active)return inspector.follow?.(value);},
      refreshTable(){if(active)inspector.refresh?.();},
      refreshBlockView(){if(active)inspector.refreshBlockView();},
      suspend(){active=false;inspector.cancelFollow?.();}
    };
  }
  return {mount};
})();
