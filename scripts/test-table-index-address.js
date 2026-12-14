'use strict';
// node scripts/test-table-index-address.js
// Append --full for all outputs at height 792435 and two four-million-byte scripts.
// Exercise the editor's parser, QuickJS worker and saved-row scanner offline.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { root, request, sha256, columns } = require('./table-test-workbook.js');
const template = require('../examples/table-index-address.json');

function row(script_pubkey, value_sats = 42, height = 170, tx = 1, position = 0) {
  return { data: { script_pubkey, value_sats }, position,
    refs: { 'parent_block.height': height, 'parent_tx.tx_index': tx } };
}

function expected(input, type, destination = null) {
  const { script_pubkey, value_sats } = input.data;
  const height = input.refs['parent_block.height'], tx = input.refs['parent_tx.tx_index'];
  const located = destination && height != null && tx != null && input.position != null;
  const position = Buffer.alloc(16);
  if (located) {
    position.writeBigUInt64BE(BigInt(height));
    position.writeUInt32BE(tx, 8);
    position.writeUInt32BE(input.position, 12);
  }
  return {
    'Script type': type,
    'Payment address': type === 'p2pk' ? null : destination,
    'Bare public key': type === 'p2pk' ? destination : null,
    Destination: destination,
    'Payment sats': destination && value_sats != null ? BigInt(value_sats) : null,
    'Payment coordinate': located ? [input.position, tx, height].join('.') : null,
    'Address history key': destination ? sha256('address-history-v1:' + destination) : null,
    'Payment position key': located ? position.toString('hex') : null,
    // v0.7.9 indexDigest hashes a JSON string including the enclosing quotes.
    'Address script key': destination ? sha256(JSON.stringify('bitcoin-mainnet:script:' + script_pubkey.toLowerCase())) : null
  };
}

// Includes the published vectors from v0.7.9:address_decode_076_test.go.
const x = '79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798';
const y = '483ada7726a3c4655da4fbfc0e1108a8fd17b448a68554199c47d08ffb10d4b8';
const legacy = '76a91462e907b15cbf27d5425399ebf6f0fb50ebb88f1888ac';
const first = '1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa';
const cases = [
  [row(legacy), 'p2pkh', first],
  [row(legacy.toUpperCase(), 0, 900000, 4701, 252), 'p2pkh', first],
  [row(legacy, null), 'p2pkh', first],
  [row(legacy, 10, null), 'p2pkh', first],
  [row('76a914' + '00'.repeat(20) + '88ac'), 'p2pkh', '1111111111111111111114oLvT2'],
  [row('a914b472a266d0bd89c13706a4132ccfb16f7c3b9fcb87'), 'p2sh', '3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy'],
  [row('0014751e76e8199196d454941c45d1b3a323f1433bd6'), 'p2wpkh', 'bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4'],
  [row('0020' + '11'.repeat(32)), 'p2wsh', 'bc1qzyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygsszvapf'],
  [row('5120' + x), 'p2tr', 'bc1p0xlxvlhemja6c4dqv22uapctqupfhlxm9h8z3k2e72q4k9hcz7vqzk5jj0'],
  [row('2102' + x + 'ac'), 'p2pk', '02' + x],
  [row('2103' + x + 'ac'), 'p2pk', '03' + x],
  [row('4104' + x + y + 'ac'), 'p2pk', '04' + x + y],
  [row('2104' + x + 'ac'), 'p2pk'],
  [row('2102' + 'ff'.repeat(32) + 'ac'), 'p2pk'],
  [row('2102' + '00'.repeat(32) + 'ac'), 'p2pk'],
  [row('4104' + x + 'ff'.repeat(32) + 'ac'), 'p2pk'],
  [row('4104' + x + '00'.repeat(32) + 'ac'), 'p2pk'],
  [row('4106' + x + y + 'ac'), 'p2pk'],
  [row('6a'), 'op_return'], [row('6a4c'), 'op_return'],
  [row(''), 'nonstandard'], [row(null), null], [row('6'), null], [row('zz'), null],
  [row('4c'), 'nonstandard'], [row(legacy + '00'), 'nonstandard'], [row('5220' + x), 'nonstandard'],
  [row('6a' + 'ff'.repeat(70000)), 'op_return'], [row('00'.repeat(70000)), 'nonstandard']
];

async function compareRows(book, samples) {
  const rows = samples.map(([input]) => input);
  const result = await request('evaluate', { book, scope: 'outputs', rows });
  assert.equal(result.length, samples.length);
  for (const [i, sample] of samples.entries()) assert.deepEqual(result[i], expected(...sample), 'Output case ' + i);
}

async function checkSample(book, fingerprint) {
  const { decode } = require('./test-table-match-real.js');
  const bytes = fs.readFileSync(path.join(root, 'testdata/table-0-170.bin'));
  assert.equal(sha256(bytes), '5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f');
  const samples = [];
  let height = 0, previous = '0'.repeat(64);
  for (let pos = 0; pos < bytes.length; height++) {
    assert.equal(bytes.readUInt32BE(pos), 0xf9beb4d9);
    const size = bytes.readUInt32LE(pos + 4);
    const raw = bytes.subarray(pos + 8, pos + 8 + size);
    pos += 8 + size;
    const hash = Buffer.from(sha256(Buffer.from(sha256(raw.subarray(0, 80)), 'hex')), 'hex').reverse().toString('hex');
    const block = decode(raw, height, hash);
    assert.equal(block.previous_hash, previous);
    previous = hash;
    for (const out of block.outputs) {
      assert.match(out.script_pubkey, /^4104[0-9a-f]{128}ac$/);
      samples.push([row(out.script_pubkey, out.value_sats, height, out.tx_index, out.output_index), 'p2pk', out.script_pubkey.slice(2, -2)]);
    }
    if (height === 0) await checkSavedGenesis(book, fingerprint, block, raw, samples[0]);
  }
  assert.equal(height, 171);
  assert.equal(samples.length, 173);
  // Reverse the display order. Each payment must still refer to the original output.
  await compareRows(book, samples.reverse());
}

async function checkSavedGenesis(book, fingerprint, block, raw, sample) {
  const revision = sha256(raw);
  const scan = (method, args = {}) => request('scan:' + method, { revision, ...args });
  const { transactions, outputs, inputs, witnesses, ...header } = block;
  Object.assign(header, { length: raw.length, header_hex: raw.subarray(0, 80).toString('hex') });
  Object.assign(transactions[0], { offset: 81, length: raw.length - 81, stripped_size: raw.length - 81, coinbase: true });
  const length = 9 + outputs[0].script_pubkey.length / 2;
  Object.assign(outputs[0], { length, offset: raw.length - 4 - length });
  await scan('start', { mode: 'fields', columns, book, expected: fingerprint, from: 0, to: 0 });
  await scan('block', { header, selected: header.block_hash, parts: { transactions, outputs } });
  assert.equal((await scan('finish')).tables.outputs, 1);
  const values = expected(...sample);
  const page = await scan('page', { table: 'outputs', search: values.Destination });
  assert.equal(page.total, 1);
  for (const [key, value] of Object.entries(values)) assert.equal(page.rows[0][key], value, key);
  const saved = JSON.parse(new TextDecoder().decode(await scan('snapshot')));
  assert.equal(saved.tables.outputs.fields['Payment coordinate'][0], '0.0.0');
  assert.deepEqual(saved.tables.outputs.fields['Payment sats'][0], { $integer: '5000000000' });
}

// Compare a later block against the separate state recipe. This complements
// the fixed release vectors and exercises every payment-address format.
async function checkModernBlock(book) {
  const { decode } = require('./test-table-match-real.js');
  const reference = require('../testdata/table-header-reference-079.json').rows.find(r => r.height === 792435);
  const raw = fs.readFileSync(path.join(root, 'docs/bitmap-evidence/genesis-block.raw'));
  const block = decode(raw, reference.height, reference.block_hash);
  for (const tx of block.transactions) {
    tx.coinbase = tx.tx_index === 0;
    tx.outputs = [];
  }
  for (const out of block.outputs) block.transactions[out.tx_index].outputs.push(out);
  const state = require('../ui/shell/table-state.js');
  const spec = require('../examples/table-state-address.json');
  const payments = state.project(spec, block, block.block_hash).rows;
  const byPosition = new Map(payments.map(r => [r.tx_index + '.' + r.output_index, r]));
  assert.equal(block.outputs.length, 7894);
  assert.equal(byPosition.size, 7865);
  const counts = {};
  for (let start = 0; start < block.outputs.length; start += 100) {
    const samples = block.outputs.slice(start, start + 100).map(out => {
      const entry = byPosition.get(out.tx_index + '.' + out.output_index);
      const type = entry?.kind ?? (out.script_pubkey.startsWith('6a') ? 'op_return' : 'nonstandard');
      counts[type] = (counts[type] ?? 0) + 1;
      return [row(out.script_pubkey, out.value_sats, out.height, out.tx_index, out.output_index), type, entry?.destination ?? null];
    });
    await compareRows(book, samples);
  }
  assert.deepEqual(counts, { p2pkh: 1505, p2sh: 1908, p2wpkh: 2288, p2wsh: 152, p2tr: 2012, op_return: 21, nonstandard: 8 });
  await compareRows(book, [
    [row('00'.repeat(4000000)), 'nonstandard'],
    [row('6a' + '00'.repeat(3999999)), 'op_return']
  ]);
  console.log('PASS All 7,894 outputs at block 792435, including 7,865 payments, and maximum-length script inputs.');
}

async function main() {
  assert.equal(template.functions.length, template.descriptions.length);
  assert(template.descriptions.every(s => typeof s === 'string' && s.trim()));
  assert(template.formulas.every(f => f.scope === 'outputs'));
  const external = await request('validate', { sources: template.functions });
  const book = { functions: [], formulas: template.formulas, external };
  const plan = GatewayExpressions.compile({ ...book, columns });
  await compareRows(book, cases);
  await checkSample(book, plan.fingerprint);
  console.log('PASS Payment destinations in the Table worker for ' + cases.length + ' script and position cases, 173 archived outputs and a Genesis snapshot.');
  if (process.argv.includes('--full')) await checkModernBlock(book);
}
main().catch(error => { console.error(error); process.exitCode = 1; });
