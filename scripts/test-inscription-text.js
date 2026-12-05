'use strict';
const assert=require('node:assert/strict'),path=require('node:path'),os=require('node:os');
const {chromium}=require(path.join(os.homedir(),'.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules/playwright'));
async function main(){
  const browser=await chromium.launch({channel:process.env.GATEWAY_TEST_BROWSER||'msedge'});
  try{
    const page=await browser.newPage();
    await page.addScriptTag({path:path.resolve(__dirname,'../ui/shell/bottle-table.js')});
    async function check(content_type,body,expected,pairs=[],focus=false){
      const result=await page.evaluate(({content_type,body,pairs,focus})=>{
        const host=document.createElement('div');
        document.body.replaceChildren(host);
        const record={trace:[],pairs,match_index:0,has_body:true,body_length:body.length/2,content_type,body};
        window.GatewayBottleTable.mount(host,JSON.stringify(record),'test',{open:true,path:focus?['body']:[]});
        const raw=host.querySelector('.bt-hex');
        raw?.querySelector('summary').click();
        return {text:host.querySelector('.bt-inscription')?.textContent??null,markup:!!host.querySelector('img,script'),raw:!!raw};
      },{content_type,body,pairs,focus});
      assert.deepEqual(result,{text:expected,markup:false,raw:expected!==null});
      if(result.raw){
        await page.waitForSelector('.bt-hex code',{state:'attached',timeout:2000});
        assert.equal(await page.textContent('.bt-hex code'),body);
      }else assert.ok((await page.textContent('.bt-grid')).includes(body));
    }
    const hex=s=>Buffer.from(s).toString('hex');
    await check('text/plain',hex('0.bitmap'),'0.bitmap');
    const html='<img src=x>\n\u00e9 '+ 'x'.repeat(6000);
    await check('Text/HTML; Charset="UTF-8"',hex(html),html,[],true);
    await check('application/json',hex('{"a":1}'),'{"a":1}');
    await check('text/plain;charset=UTF-16','feff0030','0');
    await check('text/plain;charset=UTF-32LE','30000000','0');
    for(const [type,bytes] of [['image/png','4142'],['text/plain','ff'],['text/plain;charset=ascii','c3a9'],['text/plain;charset=unknown','41'],['text/plain;charset=utf-16','0030'],['','41']])await check(type,bytes,null);
    await check('text/plain','6162',null,[{tag:'09',value:'6272'}]);
    console.log('Inscription text, original hex, focused body and binary fallbacks passed');
  }finally{await browser.close()}
}
main().catch(e=>{console.error(e);process.exitCode=1});
