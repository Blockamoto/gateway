'use strict';

const assert=require('node:assert/strict');
require('../ui/shell/recipe-output-values.js');
const model=globalThis.GatewayRecipeOutputValues,checks=[];
function check(name,test){test();checks.push(name);}

check('Exact numeric lexemes and original formatting survive without Number conversion',()=>{
  const raw=' \n {"huge":18446744073709551615,"negative":-18446744073709551616,"decimal":1.2300,"exp":1E+9999,"zero":-0} \t';
  const parsed=model.parse(raw);
  assert.equal(parsed.status,'ok');assert.equal(parsed.raw,raw);
  for(const [name,token] of Object.entries({huge:'18446744073709551615',negative:'-18446744073709551616',decimal:'1.2300',exp:'1E+9999',zero:'-0'})){
    const value=model.field(parsed,name);
    assert.equal(value.kind,'number');assert.equal(value.raw,token);assert.equal(value.text,token);
    assert(!Object.hasOwn(value,'scalar'),'No approximate numeric scalar may escape the reader');
  }
});

check('Missing is distinct from null, false, empty text and zero',()=>{
  const parsed=model.parse('{"nil":null,"no":false,"empty":"","zero":0}');
  assert.equal(model.field(parsed,'absent').kind,'missing');
  assert.deepEqual(['nil','no','empty','zero'].map(name=>model.field(parsed,name).kind),['null','boolean','string','number']);
  assert.equal(model.field(parsed,'nil').scalar,null);
  assert.equal(model.field(parsed,'no').scalar,false);
  assert.equal(model.field(parsed,'empty').scalar,'');
  assert.equal(model.field(parsed,'empty').text,'""');
  assert.equal(model.field(parsed,'zero').text,'0');
});

check('Nested and scalar shapes retain their source tokens and exact string content',()=>{
  const raw='{"nested":{"quoted":"a\\n\\\"b","n":9007199254740993999},"items":[null,false,"",-0,1e400,{"x":2}]}';
  const parsed=model.parse(raw),nested=model.field(parsed,'nested'),items=model.field(parsed,'items');
  assert.equal(nested.kind,'object');assert.equal(nested.members[0].node.scalar,'a\n"b');
  assert.equal(nested.members[1].node.raw,'9007199254740993999');
  assert.equal(items.kind,'array');assert.equal(items.items[4].raw,'1e400');
  assert.equal(items.items[5].members[0].name,'x');
  for(const [raw,kind] of [['[]','array'],['{}','object'],['"hello"','string'],['null','null'],['false','boolean'],['1.00e-3','number']]){
    const value=model.parse(raw);assert.equal(value.kind,kind);assert.equal(value.node.raw,raw);assert.equal(value.raw,raw);
  }
});

check('Duplicate keys, including escaped aliases and nested duplicates, are rejected without losing raw',()=>{
  for(const raw of ['{"a":1,"a":2}','{"a":1,"\\u0061":2}','{"outer":[{"same":false,"same":true}]}']){
    const value=model.parse(raw);assert.equal(value.status,'invalid');assert.equal(value.raw,raw);assert.match(value.issue,/Duplicate JSON key/);
    assert.equal(value.node,null);assert.deepEqual(value.fields,[]);assert.equal(model.field(value,'a').kind,'invalid');
  }
});

check('Prototype-like keys, punctuation, Unicode and source field order remain ordinary data',()=>{
  const parsed=model.parse('{"__proto__":{"polluted":true},"constructor":1,"toString":2,"a/b~":3,"🪐":4,"10":5,"2":6}');
  assert.equal(parsed.status,'ok');
  assert.deepEqual(parsed.fields.map(field=>field.name),['__proto__','constructor','toString','a/b~','🪐','10','2']);
  assert.equal(model.field(parsed,'__proto__').kind,'object');assert.equal(model.field(parsed,'toString').raw,'2');
  assert.equal({}.polluted,undefined);
});

check('Malformed JSON fails explicitly; absent authoritative text never falls back to rounded row.value',()=>{
  for(const raw of ['', ' ', '01', '-01','+1','.5','1.','1e','1e+','NaN','Infinity','trueX','undefined','{"x":1,}','[1,]','[1 2]','{"x" 1}','"unterminated','"\\x00"','"\\u0x00"','"a\nb"','{}[]']){
    const parsed=model.parse(raw);assert.equal(parsed.status,'invalid',raw);assert.equal(parsed.raw,raw);assert(parsed.issue);
  }
  for(const row of [{value:{integer:9007199254740993}},{value_json:null,value:1},{value_json:42},null,{}]){
    assert.equal(model.parseRow(row).status,'unavailable');assert.equal(model.parseRow(row).raw,null);
  }
  const exact='9007199254740993';assert.equal(model.parseRow({value_json:exact,value:9007199254740993}).node.raw,exact);
  assert.equal(model.parseRow(Object.create({value_json:'1'})).status,'unavailable');
});

check('Bounded parsing and summaries retain original text and state the display limit',()=>{
  const cases=['['.repeat(model.limits.depth+1)+'0'+']'.repeat(model.limits.depth+1),'['+Array(model.limits.nodes).fill('0').join(',')+']','"'+'x'.repeat(model.limits.bytes)+'"','"'+'雪'.repeat(22000)+'"'];
  for(const raw of cases){const parsed=model.parse(raw);assert.equal(parsed.status,'bounded');assert.equal(parsed.raw,raw);assert(parsed.issue);assert.equal(parsed.node,null);}
  const atDepth='['.repeat(model.limits.depth)+'0'+']'.repeat(model.limits.depth);
  assert.equal(model.parse(atDepth).status,'ok');
  const numeric='1'+'0'.repeat(250),node=model.parse(numeric).node;
  assert.equal(node.text,numeric);assert.equal(node.raw,numeric);assert(node.summaryTruncated);
  const brief=model.summary(node);assert.equal(brief.length,model.limits.summary);assert(brief.endsWith('…'));assert(!brief.includes('e+'));
  const unicode=model.summary({text:'a🪐bc'},3);assert.equal(unicode,'a…');
  assert.equal(model.summary({text:'abc'},1),'…');
});

check('Tables stay separate with schema-first and actual dynamic columns, preserving row identity',()=>{
  const rows=[
    {table:'alpha',key:'same',value_json:'{"dynamic":1,"declared":2}'},
    {table:'beta',key:'same',value_json:'{"other":3}'},
    {table:'alpha',key:'next',value_json:'{"late":false,"dynamic":4}'},
    {table:'__proto__',key:'k',value_json:'{"constructor":5}'},
  ];
  const schema=[{name:'alpha',key:'id',columns:[{name:'declared',type:'uint'},{name:'absent',type:'text'},{name:'meta',type:'text',inspect_as:'bitcoin.reveal.metadata_hex'}]}];
  const before=JSON.stringify({rows,schema}),groups=model.groupRows(rows,schema);
  assert.deepEqual(groups.map(group=>group.name),['alpha','beta','__proto__']);
  assert.deepEqual(groups[0].columns.map(column=>column.name),['declared','absent','meta','dynamic','late']);
  assert.equal(groups[0].columns[2].inspect_as,'bitcoin.reveal.metadata_hex');
  assert.equal(groups[0].rows[0].index,0);assert.equal(groups[0].rows[1].index,2);assert.equal(groups[0].rows[1].key,'next');
  assert.equal(groups[0].key,'id');assert.equal(model.field(groups[0].rows[0].parsed,'absent').kind,'missing');
  assert.equal(JSON.stringify({rows,schema}),before,'Input rows and schema must not mutate');
});

check('Mixed object, scalar, array, invalid and unavailable rows retain an explicit shape',()=>{
  const rows=[{table:'mixed',key:'obj',value_json:'{"a":1}'},{table:'mixed',key:'scalar',value_json:'9007199254740993'},{table:'mixed',key:'array',value_json:'[1,2]'},{table:'mixed',key:'invalid',value_json:'{"a":1,"a":2}'},{table:'mixed',key:'missing',value:7}];
  const group=model.groupRows(rows)[0];
  assert(group.hasNonObjects);assert.deepEqual(group.columns.map(column=>column.name),['a']);
  assert.deepEqual(group.rows.map(row=>row.parsed.kind),['object','number','array','invalid','unavailable']);
  assert.equal(model.field(group.rows[1].parsed,'a').kind,'missing');
  const identities=model.groupRows([{key:'u',value_json:'1'},{table:'Unavailable table',key:'real',value_json:'2'},{table:'',key:'empty',value_json:'3'}]);
  assert.equal(identities.length,3);assert.equal(identities[0].tableAvailable,false);assert.equal(identities[1].table,'Unavailable table');assert.equal(identities[2].table,'');
});

check('Row and column caps report omissions while admitted rows keep complete original JSON',()=>{
  const raw='{'+Array.from({length:model.limits.columns+5},(_,index)=>'"f'+index+'":'+index).join(',')+'}';
  const rows=Array.from({length:model.limits.rows+3},(_,index)=>({table:'wide',key:String(index),value_json:index===0?raw:'{}'}));
  const groups=model.groupRows(rows),group=groups[0];
  assert.equal(groups.omittedRows,3);assert.match(groups.issues.join(' '),/3 further rows/);
  assert.equal(group.rows.length,model.limits.rows);assert.equal(group.columns.length,model.limits.columns);
  assert.equal(group.columnsTruncated,true);assert.equal(group.omittedColumns,5);assert.match(group.issues.join(' '),/exact row JSON retains every field/);
  assert.equal(group.rows[0].parsed.raw,raw);assert.equal(model.field(group.rows[0].parsed,'f260').raw,'260');
  assert.equal(model.groupRows(null).issues[0],'Computed rows are unavailable.');
});

check('Aggregate parsing work is capped while every admitted row still exposes exact JSON',()=>{
  const raw='"'+'x'.repeat(60000)+'"';
  const groups=model.groupRows(Array.from({length:8},(_,index)=>({table:'large',key:String(index),value_json:raw})));
  assert.equal(groups[0].rows.filter(row=>row.parsed.status==='ok').length,4);
  assert.equal(groups[0].rows.filter(row=>row.parsed.status==='bounded').length,4);
  assert(groups[0].rows.every(row=>row.parsed.raw===raw));
  assert.equal(groups.issues.length,1);assert.match(groups.issues[0],/Combined row JSON exceeds/);
});

console.log(JSON.stringify({passed:true,checks:checks.length,details:checks},null,2));
