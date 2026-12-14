'use strict';

// Run without arguments for the offline formula check. With release history and Go:
//   node scripts/test-table-header-reference.js --legacy
//   node scripts/test-table-header-reference.js --capture PATH_TO_HEADERS_BIN
// Capture prints reproducible JSON to stdout. Inspect it before updating the fixture.
// Only the two original hash helpers are compiled, never a complete 0.7.9 app.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const os=require('node:os');
const path=require('node:path');
const {execFileSync}=require('node:child_process');
const {createHash}=require('node:crypto');
const root=path.resolve(__dirname,'..');
const heights=[0,1,2,170,792435,908657,979012];
const reference={
  network:'mainnet',
  release:'v0.7.9',
  commit:'a9b1722aee6d150af96822da2329ae54bf178de0',
  calculation:'block.go localBlockTarget uses p2p.go hash256 then reverseHex',
  input:'80 bytes at height * 80 in a Genesis-first mainnet headers.bin',
  formula:'Block hash = REVERSE_BYTES(HASH256(header_hex))'
};

// Read code from the pinned tree, never from a path supplied by the fixture.
// This is the same pair called by localBlockTarget in the original explorer.
function legacyHashes(hexes){
  const legacy=execFileSync('git',['show',reference.commit+':p2p.go'],{cwd:root});
  assert.equal(createHash('sha256').update(legacy).digest('hex'),
    'a2937e4fcf09882e2d9d4e7ec9082e92a2f654fafe23d05ca5edcb21f429035e');
  const helpers=legacy.toString('utf8').match(/^func (?:hash256|reverseHex)\(.*?^\}/gms);
  assert.equal(helpers?.length,2);
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'gateway-header-079-'));
  const file=path.join(dir,'verify.go');
  try{
    fs.writeFileSync(file,`package main
import ("crypto/sha256"; "encoding/hex"; "fmt"; "os")
`+helpers.join('\n')+`
func main() {
  for _, arg := range os.Args[1:] {
    h, err := hex.DecodeString(arg)
    if err != nil || len(h) != 80 { panic("invalid header") }
    raw := hash256(h)
    fmt.Println(reverseHex(raw[:]))
  }
}
`);
    const result=execFileSync('go',['run',file,...hexes],{cwd:dir,encoding:'utf8',
      env:{...process.env,GO111MODULE:'off',GOPROXY:'off',GOWORK:'off',GOTOOLCHAIN:'local',CGO_ENABLED:'0'}});
    const hashes=result.trim().split(/\r?\n/);
    assert.equal(hashes.length,hexes.length);
    return hashes;
  }finally{
    if(fs.existsSync(file))fs.unlinkSync(file);
    fs.rmdirSync(dir);
  }
}

function capture(file){
  const fd=fs.openSync(file,'r');
  const buf=Buffer.alloc(80);
  try{
    const size=fs.fstatSync(fd).size;
    assert.equal(size%80,0,'Incomplete final header');
    const headers=heights.map(height=>{
      assert.equal(fs.readSync(fd,buf,0,80,height*80),80,'Missing header at '+height);
      return buf.toString('hex');
    });
    const hashes=legacyHashes(headers);
    for(const [i,height] of heights.entries()){
      if((height+1)*80===size)continue;
      assert.equal(fs.readSync(fd,buf,0,80,(height+1)*80),80);
      assert.equal(buf.subarray(4,36).reverse().toString('hex'),hashes[i],'Broken link after '+height);
    }
    return {reference,rows:heights.map((height,i)=>({height,header_hex:headers[i],block_hash:hashes[i]}))};
  }finally{fs.closeSync(fd);}
}

const args=process.argv.slice(2);
const fresh=args.length===2&&args[0]==='--capture';
const legacy=args.length===1&&args[0]==='--legacy';
assert(fresh||legacy||!args.length,'Use no arguments, --legacy or --capture PATH_TO_HEADERS_BIN');
const fixture=fresh?capture(args[1]):require('../testdata/table-header-reference-079.json');
assert.deepEqual(fixture.reference,reference);
const {rows}=fixture;
assert.deepEqual(rows.map(r=>r.height),heights);
assert.equal(rows[0].block_hash,'000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f','Expected mainnet Genesis');
for(const row of rows){
  assert.match(row.header_hex,/^[0-9a-f]{160}$/);
  assert.match(row.block_hash,/^[0-9a-f]{64}$/);
}
if(legacy)assert.deepEqual(legacyHashes(rows.map(r=>r.header_hex)),rows.map(r=>r.block_hash));

global.window=global;
require('../ui/shell/bitcoin-sheet.js');
require('../ui/shell/table-expressions.js');
require('../ui/shell/table-derived.js');
const definition=GatewayBitcoinFormulas.find('blocks','block_hash');
assert.equal(definition.source,reference.formula);
const {columns,compare}=GatewayBitcoinFormulas.create(GatewayBitcoinSheet,GatewayExpressions);
const field=GatewayExpressions.compile({columns,formulas:[definition]});
assert.deepEqual(field.fields[0].references,['header_hex']);
for(const row of rows){
  const {height,header_hex,block_hash}=row;
  const hash=hex=>field.evaluate('blocks',{header_hex:hex},{position:height})[definition.name];
  // No block hash or body supplied to the calculation.
  assert.equal(hash(header_hex),block_hash,'Hash at height '+height);
  assert.equal(compare('blocks',row).block_hash.check,'match');
  assert.equal(compare('blocks',{height,block_hash}).block_hash.check,'unavailable');
  const changed=Buffer.from(header_hex,'hex');
  changed[79]^=1;
  assert.notEqual(hash(changed.toString('hex')),block_hash);
  assert.equal(compare('blocks',{...row,header_hex:changed.toString('hex')}).block_hash.check,'mismatch');
  if(height===1||height===2){
    const previous=Buffer.from(header_hex,'hex').subarray(4,36).reverse().toString('hex');
    assert.equal(previous,rows[height-1].block_hash);
  }
}
if(fresh)console.log(JSON.stringify(fixture,null,2));
else console.log('Table Block hash matched '+rows.length+' frozen 0.7.9 references, including missing and altered header checks.'+
  (legacy?' Replayed original Go hash helpers.':''));
