'use strict';
require('../ui/shell/recipe-document.js');const D=globalThis.GatewayRecipeDocument;
const publicDocument=d=>JSON.parse(D.write(d));
const fs=require('node:fs'),path=require('node:path');
require('../ui/shell/recipe-flow-starters.js');
for(const d of Object.values(globalThis.GatewayRecipeFlowStarters)){const file=path.resolve(__dirname,'../recipes/core',d.id+'.json');fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,D.write(d));}
console.log('Generated Bitcoin witness, script token and general state recipes.');
