'use strict';
// Frozen 42d40ac drafts. Keep exact text for reading older indexes and testing rejection.
// Production must never import this fixture.
const active = [
  "Block headers",
  "Raw blocks",
  "Block height and hash",
  "Fields",
  "Transaction locator",
  "Output spender links",
  "Output values",
  "Output scripts",
  "Inscriptions",
  "Bitmap districts",
  "Bitmap parcel candidates",
  "Inscription positions",
  "BRC-420 deployments",
  "BRC 2.0 messages",
  "BRC 2.0 withdrawals",
  "BRC-20 messages",
  "Inscription metadata (CBOR)",
  "BRC-420 mint candidates",
  "Counter ranges",
  "Distribute a count",
  "BRC-420 index",
  "BRC 2.0 index"
];
const retired = {
  "UTXO set": "blocks\nstate from 0\ningredient decoded_output\nremove_spent\ncollect utxo",
  "Historical outputs": "blocks\nstate from 0\ningredient decoded_output\ncreation_status\ncollect outputs",
  "Spends": "blocks\nstate from 0\ningredient decoded_input\ninputs\ncollect spends",
  "Address UTXOs": "blocks\nstate from 0\ningredient decoded_output\nderive_address\nremove_spent\ncollect addresses",
  "Address history": "blocks\nstate from 0\ningredient decoded_output\nderive_address\ncollect address_history",
  "Sat ranges": "blocks\nstate from 0\ningredient decoded_output\nassign_ranges first first last\nremove_spent\ncollect sat_ranges",
  "Historical sat ranges": "blocks\nstate from 0\ningredient decoded_output\nassign_ranges first first last\ncollect historical_sat_ranges",
  "Satline": "blocks\nstate from 0\ningredient decoded_output\nassign_ranges first first last\nmovements\ncollect satline",
  "Bitmap district chain": "blocks\nstate from 792435\ningredient decoded_witness_script\nstructure eyJuYW1lIjoiUmVhZCBleGFjdCBkaXN0cmljdCBieXRlcyIsInN0YXJ0IjpbeyJvcCI6MH0seyJvcCI6OTl9LHsicHVzaCI6IjZmNzI2NCJ9XSwiZW5kIjoxMDQsInNlcGFyYXRvciI6IiIsImZpZWxkcyI6W3sidGFnIjoiMDEiLCJuYW1lIjoiY29udGVudF90eXBlIiwidHlwZSI6InV0ZjgifV0sImJvZHlfcnVsZSI6eyJwYXR0ZXJuIjoie2Rpc3RyaWN0fS5iaXRtYXAiLCJtZWRpYSI6InRleHQvcGxhaW4iLCJtZWRpYV9maWVsZCI6ImNvbnRlbnRfdHlwZSIsIm1heF9oZWlnaHQiOiJkaXN0cmljdCIsImNoYXJzZXQiOiJieXRlcyJ9fQ\nfirst by district\ncommit by district 850b7e6b4fa103c3016caf284e3b8e76c5a6183e108fa887f42f30d6db301428\ncollect district_chain",
  "Bitmap parcel claims": "blocks\nstate from 0\ningredient decoded_tx\nnumber_positions eyJtYXJrZXIiOiI2ZjcyNjQiLCJwb2ludGVyX3RhZyI6IjAyIiwibWVkaWFfdGFnIjoiMDEiLCJzdGFydCI6NzkyNDM1LCJjdXRvZmYiOjAsImZsYWdzIjpbXSwicmVndWxhciI6InVwIiwiZmxhZ2dlZCI6ImRvd24iLCJzZXF1ZW5jZSI6InVwIiwibmFtZXMiOnsiaW5zY3JpcHRpb25faWQiOiJwb3NpdGlvbl9pZCIsImluc2NyaXB0aW9uX251bWJlciI6Im51bWJlciIsImN1cnNlIjoicmVhc29uIiwiY3Vyc2VkIjoiZmxhZ2dlZCIsInZpbmRpY2F0ZWQiOiJhY2NlcHRlZF9hZnRlcl9jdXRvZmYiLCJyZWluc2NyaXB0aW9uIjoicmVwZWF0ZWQifSwicGFyZW50X3RhZyI6IjAzIn0\nlink_claims eyJyZWdpc3RyeV9wYXR0ZXJuIjoie2Rpc3RyaWN0fS5iaXRtYXAiLCJjbGFpbV9wYXR0ZXJuIjoie3BhcmNlbH0ue2Rpc3RyaWN0fS5iaXRtYXAiLCJyZWdpc3RyeV9rZXkiOiJkaXN0cmljdCIsIml0ZW1fa2V5IjoicGFyY2VsIiwibWVkaWEiOiJ0ZXh0L3BsYWluIiwic3RhcnQiOjc5MjQzNX0\ncollect parcel_checks\nfilter claim_valid eq true\ncollect parcels",
  "SRC-20 messages": "blocks\ningredient decoded_tx\nresolve stamps\nfilter protocol eq SRC-20\nfield content\nparse json W3sibmFtZSI6InByb3RvY29sIiwicGF0aCI6WyJwIl0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoib3BlcmF0aW9uIiwicGF0aCI6WyJvcCJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6InRpY2tlciIsInBhdGgiOlsidGljayJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6ImFtb3VudCIsInBhdGgiOlsiYW10Il0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoibWF4aW11bSIsInBhdGgiOlsibWF4Il0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoibGltaXQiLCJwYXRoIjpbImxpbSJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6ImRlY2ltYWxzIiwicGF0aCI6WyJkZWMiXSwidHlwZSI6InRleHQifSx7Im5hbWUiOiJhbXRfdW5pdHMiLCJwYXRoIjpbImFtdCJdLCJ0eXBlIjoidWludCJ9LHsibmFtZSI6Im1heF91bml0cyIsInBhdGgiOlsibWF4Il0sInR5cGUiOiJ1aW50In0seyJuYW1lIjoibGltX3VuaXRzIiwicGF0aCI6WyJsaW0iXSwidHlwZSI6InVpbnQifSx7Im5hbWUiOiJkZWNfdW5pdHMiLCJwYXRoIjpbImRlYyJdLCJ0eXBlIjoidWludCJ9XQ\ncollect src20_messages",
  "Counterparty": "blocks\ningredient decoded_tx\nresolve counterparty\ncollect counterparty",
  "Bitcoin Stamps": "blocks\ningredient decoded_tx\nresolve stamps\ncollect stamps",
  "Runes": "blocks\ningredient decoded_tx\nresolve runes\ncollect runes",
  "Omni Layer": "blocks\ningredient decoded_tx\nresolve omni\ncollect omni",
  "Inscription numbers": "blocks\nstate from 0\ningredient decoded_tx\nnumber_positions eyJtYXJrZXIiOiI2ZjcyNjQiLCJwb2ludGVyX3RhZyI6IjAyIiwibWVkaWFfdGFnIjoiMDEiLCJzdGFydCI6NzY3NDMwLCJjdXRvZmYiOjgyNDU0NCwiZmxhZ3MiOlsidW5yZWNvZ25pemVkX2V2ZW5fZmllbGQiLCJkdXBsaWNhdGVfZmllbGQiLCJpbmNvbXBsZXRlX2ZpZWxkIiwibm90X2luX2ZpcnN0X2lucHV0Iiwibm90X2F0X29mZnNldF96ZXJvIiwicG9pbnRlciIsInB1c2hudW0iLCJzdHV0dGVyIiwicmVpbnNjcmlwdGlvbiJdLCJyZWd1bGFyIjoidXAiLCJmbGFnZ2VkIjoiZG93biIsInNlcXVlbmNlIjoidXAiLCJuYW1lcyI6e319\ncollect inscriptions",
  "Previous output lookup": "blocks\nstate from 0\ningredient decoded_tx\ntrack prevouts\ncollect prevouts",
  "BRC-20 activity": "blocks\nstate from 0\ningredient decoded_tx\ntrack brc20_events\ncollect brc20_events",
  "BRC-20 balance changes": "blocks\nstate from 0\ningredient decoded_tx\ntrack brc20_balances\ncollect brc20_balances",
  "Jubilee split": "blocks\nstate from 0\ningredient decoded_tx\nnumber_positions eyJtYXJrZXIiOiI2ZjcyNjQiLCJwb2ludGVyX3RhZyI6IjAyIiwibWVkaWFfdGFnIjoiMDEiLCJzdGFydCI6NzY3NDMwLCJjdXRvZmYiOjgyNDU0NCwiZmxhZ3MiOlsidW5yZWNvZ25pemVkX2V2ZW5fZmllbGQiLCJkdXBsaWNhdGVfZmllbGQiLCJpbmNvbXBsZXRlX2ZpZWxkIiwibm90X2luX2ZpcnN0X2lucHV0Iiwibm90X2F0X29mZnNldF96ZXJvIiwicG9pbnRlciIsInB1c2hudW0iLCJzdHV0dGVyIiwicmVpbnNjcmlwdGlvbiJdLCJyZWd1bGFyIjoidXAiLCJmbGFnZ2VkIjoiZG93biIsInNlcXVlbmNlIjoidXAiLCJuYW1lcyI6e319\nbetween 0 824543\ncollect before_jubilee\ningredient decoded_tx\nnumber_positions eyJtYXJrZXIiOiI2ZjcyNjQiLCJwb2ludGVyX3RhZyI6IjAyIiwibWVkaWFfdGFnIjoiMDEiLCJzdGFydCI6NzY3NDMwLCJjdXRvZmYiOjgyNDU0NCwiZmxhZ3MiOlsidW5yZWNvZ25pemVkX2V2ZW5fZmllbGQiLCJkdXBsaWNhdGVfZmllbGQiLCJpbmNvbXBsZXRlX2ZpZWxkIiwibm90X2luX2ZpcnN0X2lucHV0Iiwibm90X2F0X29mZnNldF96ZXJvIiwicG9pbnRlciIsInB1c2hudW0iLCJzdHV0dGVyIiwicmVpbnNjcmlwdGlvbiJdLCJyZWd1bGFyIjoidXAiLCJmbGFnZ2VkIjoiZG93biIsInNlcXVlbmNlIjoidXAiLCJuYW1lcyI6e319\nbetween 824544 *\ncollect from_jubilee",
  "Mark an output": "blocks\ningredient decoded_tx\nmark 0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098 0 0 * blue\ncollect marked_output",
  "Coloured coins": "blocks\nstate from 0\ningredient decoded_tx\nmark 0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098 0 0 1000 blue\npropagate\ncollect coloured_coins",
  "Custom coloured coins": "blocks\nstate from 0\ningredient decoded_tx\nmark 0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098 0 0 1000 amber\npropagate last first first\ncollect custom_colours",
  "BRC-20 index": "blocks\nstate from 0\ningredient decoded_witness_script\nstructure eyJuYW1lIjoiRXh0cmFjdCBpbnNjcmlwdGlvbnMiLCJzdGFydCI6W3sib3AiOjB9LHsib3AiOjk5fSx7InB1c2giOiI2ZjcyNjQifV0sImVuZCI6MTA0LCJzZXBhcmF0b3IiOiIiLCJmaWVsZHMiOlt7InRhZyI6IjAxIiwibmFtZSI6ImNvbnRlbnRfdHlwZSIsInR5cGUiOiJ1dGY4In1dfQ\nsince 767430\nfield body\nparse json W3sibmFtZSI6InByb3RvY29sIiwicGF0aCI6WyJwIl0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoib3BlcmF0aW9uIiwicGF0aCI6WyJvcCJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6InRpY2tlciIsInBhdGgiOlsidGljayJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6ImFtb3VudCIsInBhdGgiOlsiYW10Il0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoibWF4aW11bSIsInBhdGgiOlsibWF4Il0sInR5cGUiOiJ0ZXh0In0seyJuYW1lIjoibGltaXQiLCJwYXRoIjpbImxpbSJdLCJ0eXBlIjoidGV4dCJ9LHsibmFtZSI6ImRlY2ltYWxzIiwicGF0aCI6WyJkZWMiXSwidHlwZSI6InRleHQifV0\nfilter protocol eq brc-20\ncollect brc20_messages\ningredient decoded_tx\ntrack brc20_events\ncollect brc20_events\ningredient decoded_tx\ntrack brc20_balances\ncollect brc20_balances"
};

// Alternate spellings still occur in saved recipe text and hand-written imports.
const legacy = Object.fromEntries([
  'ledger utxo', 'ledger spends', 'ledger outputs', 'ledger addresses',
  'ledger address_history', 'ledger sat_ranges', 'ledger historical_sat_ranges',
  'ledger satline', 'outputs', 'inputs', 'track inscriptions', 'resolve references'
].map(step=>[step, ['blocks','state from 0','ingredient decoded_tx',step,'collect saved'].join('\n')]));
function inspectOnly(recipe) {
  const assert = require('node:assert/strict');
  global.window = global;
  for (const name of ['script-opcodes','alchemy-fields','alchemy-protocols','alchemy-presets','alchemy','collection-kinds','collections']) {
    require('../ui/shell/'+name+'.js');
  }
  const {bottles,origin} = GatewayAlchemy.inspect(recipe);
  assert.throws(()=>GatewayAlchemy.parse(recipe),/retired/);
  assert.throws(()=>GatewayAlchemy.compile(bottles,origin),/retired/);
  const rows = GatewayCollections.describe({recipe});
  assert.equal(rows.length,bottles.length);
  return bottles.map(({name,path},i)=>({
    name, path, level:rows[i].level, kind:GatewayCollectionKinds.kind(recipe,name),
    fields:GatewayAlchemy.recordFields(path)
  }));
}
module.exports = {active, retired, legacy, inspectOnly};
if (require.main === module) {
  const assert = require('node:assert/strict');
  assert.equal(Object.keys(retired).length,24);
  for (const recipe of Object.values(retired)) inspectOnly(recipe);
  assert.deepEqual(GatewayAlchemy.templates().map(t=>t.title).sort(),[...active].sort());
  console.log('PASS 24 historical schemas are readable but cannot be parsed or compiled as new recipes');
}
