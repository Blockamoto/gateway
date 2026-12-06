'use strict';
const assert=require('node:assert/strict');
function rgb(text){const match=/rgba?\(([^)]+)\)/.exec(text);assert(match,'Computed RGB color: '+text);return match[1].split(/[\s,\/]+/).filter(Boolean).map(Number);}
function contrast(a,b){const luminance=rgb=>{const values=rgb.slice(0,3).map(v=>{v/=255;return v<=.04045?v/12.92:((v+.055)/1.055)**2.4;});return .2126*values[0]+.7152*values[1]+.0722*values[2];};const x=luminance(a),y=luminance(b);return (Math.max(x,y)+.05)/(Math.min(x,y)+.05);}
module.exports={rgb,contrast};
