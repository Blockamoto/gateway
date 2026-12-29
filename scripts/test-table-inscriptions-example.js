'use strict';
const {request,root,sha256,columns}=require('./table-test-workbook.js');
const {decode}=require('./test-table-match-real.js'); // raw block decoding only
require('../ui/shell/table-inscriptions-example.js');
const recipe=GatewayInscriptionsExample;
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
function fixture(height,tx){
 const dir=path.join(root,'docs/bitmap-evidence/parcel-0-0');
 const file=fs.readdirSync(dir).find(f=>f.startsWith(height+'-'));
 const raw=fs.readFileSync(path.join(dir,file));
 const block=decode(raw,height,file.slice(7,-4),true);
 const items=block.witnesses.filter(w=>w.tx_index===tx);
 const rows=items.map(w=>{
   const stack=items.filter(i=>i.input_index===w.input_index),last=stack.at(-1),prev=stack.at(-2);
   return {data:{...w,last_item_prefix:last.data.slice(0,2),last_item_length:last.data_length,penultimate_item_prefix:prev?.data.slice(0,2)??null,penultimate_item_length:prev?.data_length??null},
     refs:{'parent_tx.txid':w.txid,'parent_tx.coinbase':false,'parent_block.height':height,'parent_tx.tx_index':tx},position:w.item_index};
 });
 return {rows,block,raw};
}
async function scan({raw,block},tx,n){
 const {height,block_hash,previous_hash,transaction_count,transactions,inputs,witnesses}=block;
 const revision=sha256(raw);
 const {book}=await request('childPreview',{recipe,columns,rows:[]});
 await request('scan:start',{mode:'fields',book:book.config,expected:book.data.fingerprint,columns,from:height,to:height,revision});
 const header={height,block_hash,previous_hash,transaction_count,length:raw.length,header_hex:raw.subarray(0,80).toString('hex')};
 await request('scan:block',{header,revision,selected:block_hash,parts:{transactions,inputs,witnesses}});
 const result=await request('scan:finish',{revision});
 const ids=new Set(),seenTx=new Map();
 let withBodies=0,bodyBytes=0,sliceBytes=0;
 const matches=[];
 for(let offset=0;offset<result.tables.witnesses;offset+=100){
   const {rows}=await request('scan:page',{table:'witnesses',offset,limit:100,revision});
   matches.push(...rows.filter(r=>Number(r.tx_index)===tx));
   for(const r of rows){
     const txNumber=Number(r.tx_index);
     const id=r['Inscription ID'];
     const ordinal=seenTx.get(txNumber)||0;
     assert.equal(id, transactions[txNumber].txid+'i'+ordinal);
     seenTx.set(txNumber,ordinal+1);
     assert(!ids.has(id)); ids.add(id);
     const b=Number(r['Block offset']),n=Number(r['End exclusive'])-Number(r['Script offset']);
     const s=raw.subarray(b,b+n);
     assert(Number.isInteger(b)&&Number.isInteger(n)&&b>=80&&n>=7&&s.length===n&&b+n<=raw.length);
     assert.equal(s.at(-1),104);
     let pos=0;
     const next=()=>{
        let code=s[pos++], len=code;
        if(code===76){len=s.readUInt8(pos);pos+=1;}
        if(code===77){len=s.readUInt16LE(pos);pos+=2;}
        if(code===78){len=s.readUInt32LE(pos);pos+=4;}
        if(code===79)return Buffer.from([129]);
        if(code>=81&&code<=96)return Buffer.from([code-80]);
        assert(code<=78&&pos+len<=s.length-1);
        const ret=s.subarray(pos,pos+len);pos+=len;return ret;
     };
     assert.equal(next().length,0);
     assert.equal(s[pos++],99);
     assert.equal(next().toString('hex'),'6f7264');
     let inBody=false, pending=false, pieces=[];
     while (pos<s.length-1) {
        const push=next();
        if(inBody){pieces.push(push); continue}
        if(!pending&&push.length===0)inBody=true;
        else pending=!pending;
     }
     assert.equal(pos,s.length-1);
     assert.equal(inBody,r['Has body']);
     let body=Buffer.concat(pieces);
     if(inBody) {
       assert.equal(body.length,Number(r['Body bytes']));
       assert.equal(require('node:crypto').createHash('sha256').update(body).digest('hex'),r['Body SHA256']);
       withBodies+=1;bodyBytes+=body.length;
     } else assert.equal(r['Body SHA256'],null);
     if(txNumber===tx&&ordinal===0)console.log('First chosen example',height,txNumber,ordinal,b,n,body.length,pieces.length);
     sliceBytes+=n;
   }

 }
 assert.equal(result.tables.witnesses,({841922:142,835677:212,837271:65})[height]);
 assert.equal(ids.size,result.tables.witnesses);
 assert.equal(withBodies,({841922:142,835677:212,837271:49})[height]);
 console.log('PASS reveal byte ranges and digests',height,seenTx.size,'transactions,',withBodies,'bodies,',bodyBytes,'body bytes in',sliceBytes,'bytes');
 assert.equal(matches.length,n);
 for(const [ordinal,r] of matches.entries())assert.equal(r['Inscription ID'],transactions[tx].txid+'i'+ordinal);
 console.log('PASS whole block scan',height,result.tables.witnesses,'child rows');
}
async function evaluate(rows,definition=recipe){
 const {rows:children}=await request('childPreview',{recipe:definition,columns,rows});
 return children;
}
function push(hex){
 const n=hex.length/2;
 assert(n<=520&&Number.isInteger(n));
 const size=Buffer.alloc(2);
 size.writeUInt16LE(n);
 return (n<=75?size.subarray(0,1).toString('hex'):n<=255?'4c'+size.subarray(0,1).toString('hex'):'4d'+size.toString('hex'))+hex;
}
const tag=(n,hex)=>push(n.toString(16).padStart(2,'0'))+push(hex);
const utf8=s=>Buffer.from(s).toString('hex');
const bodyFormula='Body hex = ORD_BODY(data, [Body pushes offset], [End exclusive])';
const bodyRecipe={...recipe,fields:[...recipe.fields,bodyFormula]};
async function ordTags(rows){
 const hash=Buffer.from(Array.from({length:32},(_,i)=>i));
 const tx=hash.toString('hex'),id=hash.reverse().toString('hex');
 const marker='0063036f7264',wrap=payload=>marker+payload+'68';
 const complete=[
   tag(1,utf8('image/webp')),tag(2,'ff'.repeat(8)+'0000'),
   tag(3,tx),tag(3,tx+'0001'),tag(5,'a1'),tag(3,tx+'01000000'),tag(5,'0102'),
   tag(7,utf8('test-ñ-汉-🌍')),tag(9,utf8('br')),tag(11,tx+'ffffffff'),
   tag(13,'ff'.repeat(16)),tag(15,'42'),tag(17,'abcd'),tag(19,utf8('br')),
   tag(17,'ef'),tag(66,''),tag(255,'00'),'00','4f','51','60',push('a1'),push('beef')
 ].join('');
 const select={...bodyRecipe,fields:[...bodyRecipe.fields,
   'Selected parent = ORD_TAG([Tag pairs hex], "03", 2, [Overflow tags hex], 1)']};
 const [row]=await evaluate(rows(wrap(complete)),select);
 assert.equal(row.Pointer,(1n<<64n)-1n);
 assert.equal(row['Parent IDs'],[id+'i0',id+'i256',id+'i1'].join(','));
 assert.equal(row['Parent count'],3n);
 assert.equal(row['Selected parent'],id+'i256');
 assert.equal(row['Metadata hex'],'a10102');
 assert.equal(row['Content type'],'image/webp');
 assert.equal(row.Metaprotocol,'test-ñ-汉-🌍');
 assert.equal(row['Content encoding'],'br');
 assert.equal(row.Delegate,id+'i4294967295');
 assert.equal(row.Rune,'BCGDENLQRQWDSLRUGSNLBTMFIJAV');
 assert.equal(row['Properties hex'],'abcdef');
 assert.equal(row['Property encoding'],'br');
 assert.equal(row['Tag 15 hex'],'42');
 assert.equal(row['Tag 66 hex'],'');
 assert.equal(row['Tag 255 hex'],'00');
 assert.equal(row['Parsing flags'],'duplicate,unbound,pushnum');
 assert.equal(row['Unbound by tags'],true);
 assert.equal(row['Duplicate field'],true);
 assert.equal(row['Incomplete field'],false);
 assert.equal(row.Pushnum,true);
 assert.equal(row.Stutter,false);
 assert.equal(row['Overflow tags hex'],null);
 assert.equal(row['Body hex'],'810110a1beef');
 assert.equal(row['Body SHA256'],sha256(Buffer.from(row['Body hex'],'hex')));
 assert(!recipe.fields.includes(bodyFormula));
 const a=wrap(tag(15,'aa')+tag(255,'bb')+tag(2,'')+tag(13,'')+tag(5,'aabb')+'0105');
 const b=wrap(tag(2,'00'.repeat(8)+'01')+tag(3,tx+'00')+tag(3,tx+'0100')+tag(3,tx+'02')+
   tag(11,tx+'ff0000')+tag(13,'01'.repeat(17))+tag(17,'1234')+'0111');
 const c=wrap(tag(3,tx)+'0103');
 const d=wrap(tag(1,'61')+tag(1,'62')+tag(2,'01')+tag(2,'02')+'00');
 const [incomplete,invalid,parents,duplicate]=await evaluate(rows('00'+a+b+'0051'+c+d),bodyRecipe);
 assert.equal(incomplete.Stutter,true);
 assert.equal(invalid.Stutter,true);
 assert.equal(parents.Stutter,false);
 assert.equal(incomplete['Parsing flags'],'stutter,incomplete');
 assert.equal(incomplete['Metadata hex'],'aabb');
 assert.equal(incomplete.Pointer,0n);
 assert.equal(incomplete.Rune,'A');
 assert.equal(incomplete['Unbound by tags'],false);
 assert.equal(incomplete['Body hex'],null);
 assert.equal(invalid.Pointer,null);
 assert.equal(invalid['Parent IDs'],id+'i2');
 assert.equal(invalid['Parent count'],1n);
 assert.equal(invalid.Delegate,null);
 assert.equal(invalid.Rune,null);
 assert.equal(invalid['Properties hex'],'1234');
 assert.equal(parents['Parent IDs'],id+'i0');
 assert.equal(duplicate['Content type'],'a');
 assert.equal(duplicate['Body hex'],'');
 assert.equal(duplicate.Pointer,1n);
 assert.equal(duplicate['Unbound by tags'],true);
 const invalidText=['c080','8080','e08080','eda080','f0808080','f4908080','ff','c3','610062'];
 const texts=await evaluate(rows(invalidText.map(hex=>wrap(tag(7,hex))).join('')));
 assert.deepEqual(texts.map(r=>r.Metaprotocol),invalidText.map(()=>null));
 assert.deepEqual(texts.map(r=>r['Metaprotocol hex']),invalidText);
 assert.equal((await evaluate(rows(a+'4dff'))).length,0);
 assert.equal((await evaluate(rows(a+marker))).length,1);
 console.log('PASS all ord tags, repeated parents, Unicode, pointer and rune limits, flags and malformed envelopes');
}
async function largeFields(rows){
 const chunk='ab'.repeat(520),hex=chunk.repeat(127);
 const marker='0063036f7264';
 const script=tag(17,chunk).repeat(127)+tag(7,utf8('large'))+tag(2,'00');
 const [fields]=await evaluate(rows(marker+script+'68'));
 assert.equal(fields['Tag pairs hex'],null);
 assert.equal(fields['Overflow tags hex'],script);
 assert(fields['Parsing flags'].includes('large-tags'));
 assert.equal(fields['Properties hex'],hex);
 assert.equal(fields.Metaprotocol,'large');
 assert.equal(fields.Pointer,0n);
 const [body]=await evaluate(rows(marker+'00'+push(chunk).repeat(127)+'68'),bodyRecipe);
 assert.equal(body['Body hex'],hex);
 assert.equal(body['Body SHA256'],sha256(Buffer.from(hex,'hex')));
 assert.equal(body['Body bytes'],BigInt(hex.length/2));
 assert(body['Envelope record'].length<160);
 console.log('PASS large tag overflow and optional body recovery beyond the text field limit');
}
// Parent rows in wire order. These stacks exercise repeated fields, unknown
// tags, an annex, an empty body and a deliberately absent body.
async function edgeCases(){
 assert.deepEqual(recipe.fields.slice(0,5).map(f=>f.split(' = ')[0]),['Inscription ID','Content type','Body bytes','Body SHA256','Script offset']);
 const txid='e4'.repeat(32);
 const mark='0063036f7264',control='c0'+'12'.repeat(32);
 const stack=(input,values)=>values.map((data,item_index)=>({
   data:{data,item_index,input_index:input,item_count:values.length,data_offset:300+item_index,
     tx_index:3,height:100,txid,last_item_prefix:values.at(-1).slice(0,2),last_item_length:values.at(-1).length/2,
     penultimate_item_prefix:values.at(-2).slice(0,2),penultimate_item_length:values.at(-2).length/2},
   refs:{'parent_tx.txid':txid,'parent_tx.coinbase':false,'parent_tx.tx_index':3,'parent_block.height':100},
   position:item_index
 }));
 const [pointer]=await evaluate(stack(0,['0063036f7264010201010102010268',control]));
 assert.equal(pointer['Parsing flags'],'duplicate,unknown-even');
 assert.equal(pointer['Tag pairs hex'],'02:01,02:02');
 const split=mark+'010501aa010501bb011801ff011901ee0002dead4c02beef68';
 const empty=mark+'0068',absent=mark+'68';
 const results=await evaluate([
   ...stack(0,[split+empty,control]),
   ...stack(1,[absent,control,'50aa']),
   ...stack(2,[empty,'ab'.repeat(33)]),
   ...stack(3,['08'+absent+'00',control]),
   ...stack(4,[mark+'0101',control])
 ]);
 assert.equal(results.length,3);
 assert.deepEqual(Array.from(results,r=>r['Inscription ID']),[txid+'i0',txid+'i1',txid+'i2']);
 assert.deepEqual(Array.from(results,r=>r['Envelope number']),[0n,1n,0n]);
 assert.deepEqual(Array.from(results,r=>r['Input number']),[0n,0n,1n]);
 const [a,b,c]=results;
 assert.equal(a['Tag numbers'],'5,5,24,25');
 assert.equal(a['Tag pairs hex'],'05:aa,05:bb,18:ff,19:ee');
 assert.equal(a['Metadata hex'],'aabb');
 assert.equal(a['Parsing flags'],'duplicate,unknown-even,unknown-odd');
 assert.equal(a['Body SHA256'],sha256(Buffer.from('deadbeef','hex')));
 assert.equal(b['Body bytes'],0n);
 assert.equal(b['Body SHA256'],sha256(Buffer.alloc(0)));
 assert.equal(c['Body bytes'],null);
 assert.equal(c['Body SHA256'],null);
 console.log('PASS cross-input order, tags, annex, no body, empty body, invalid control, pushed and unfinished scripts');
 const rows=script=>stack(0,[script,control]);
 await ordTags(rows);
 await largeFields(rows);
}
(async()=>{
 await edgeCases();
 for(const [height,tx,n] of [[841922,2006,2],[835677,1129,100],[837271,515,16]]){
   const fixtureData=fixture(height,tx),data=fixtureData.rows;
   if(process.argv.includes("--full"))await scan(fixtureData,tx,n);
   const found=await evaluate(data);
   assert.equal(found.length,n);
   for(const [i,row] of found.entries()){
     assert.equal(row['Inscription ID'],data[0].data.txid+'i'+i);
     assert.equal(row['Envelope number'],BigInt(i));
     if(i)assert(row['Script offset']>=found[i-1]['End exclusive']);
     if(height===837271){
       assert.equal(row['Input number'],1n);
       assert.equal(row['Has body'],false);
       assert.equal(row['Body bytes'],null);
       assert.equal(row['Body SHA256'],null);
       assert(row['Metadata hex']?.length>0);
       assert.equal(row['Envelope record'].split(row['Metadata hex']).length,2);
     }
   }
   if(height===841922){
     assert.equal(found[0]['Content type'],'image/webp');
     assert.equal(found[0]['Body bytes'],7328n);
     assert.equal(found[0]['Body SHA256'],'ebdd4cf0742e64f2dc24e27857d54348041cc2a1f85a6760668a591213fb35ff');
     assert.equal(found[1]['Script offset'],7426n);
   }
   if(height===835677)assert.equal(found[0]['Content type'],'text/html');
   if(height===837271)assert.equal(found[0]['Tag numbers'],'3,11,5');
   console.log('PASS',height,tx,n,found.at(-1)['Inscription ID']);
 }
})().catch(e=>{console.error(e);process.exitCode=1});
