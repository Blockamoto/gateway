# Previous recipes in Table

See the [current results by index and example](TABLE-RELEASE-CHECKS.md) and the [field-by-field plan](TABLE-PARITY-PLAN.md) for the review order. Restore Gateway 0.7.9 behaviour first. This list maps 46 historical examples to fields and checks. It introduces no new formulas, protocol buttons, imports or changes to saved data.

Start with the block hash in [Bitcoin fields](examples/bitcoin-fields.table.json). Inspect `Block hash = REVERSE_BYTES(HASH256(header_hex))`, save that one field, reload it and compare with the selected chain. Use [Index → Block hash](TABLE-INDEXING.md) to save and verify it after the row leaves the screen. Saving the formula alone keeps its definition in the browser.

**How to read the tables.** The numbers refer to the [historical library audit](ALCHEMY-RECIPE-PARITY.md). **Kept** means one of the 22 examples available in the final Alchemy library. **Retired** means one of 24 examples that depended on bundled decisions. Both labels describe history. Each proposed field gets its own definition in Table. Work down a row one field at a time. The last column identifies a check to pass before claiming that capability.

Every value keeps its original block and position within the hierarchy. Joins need matching identities and compatible chain and recipe revisions. Repeated elements also need their original occurrence within the parent. Filtering must preserve those coordinates. A total over outputs belongs to the transaction. State needs a key and a verified height. A gap stays unknown, including in a query returning no matches.

## First priority · 0.7.9 behaviour

Several recipes contribute to one index. Some are intermediate checks for a larger feature. Follow the [0.7.9 index inventory](080-INDEX-MIGRATION.md) for the actual release gates, dependencies and coverage rules.

| # | Former recipe | Alchemy | Representative fields in build order | Operation and acceptance check |
| ---: | --- | --- | --- | --- |
| 3 | Block height and hash | Kept | Block height, block hash | Compare selected height and header digest independently. Change the block at the same height and invalidate dependent rows. |
| 1 | Block headers | Kept | Version, previous hash, Merkle root, timestamp, bits, nonce | Compare all six with the original 80 bytes. Headers alone give no transaction count. |
| 2 | Raw blocks | Kept | Original block bytes, length, source availability | Verify the serialized body. Keep checked, retained, cached and externally available coverage distinct. |
| 4 | Fields | Kept | Header leaves, transaction count, transaction, input, output and witness leaves | Compare the 24 previously separated fields by original position. Missing witness rows must leave other columns aligned. |
| 5 | Transaction locator | Kept | Transaction index, TXID, containing block | Hash stripped bytes, then reverse-search all occurrences. Exercise duplicate TXIDs, witness transactions, empty coverage and lookup repair. |
| 6 | Output spender links | Kept | Input index, previous TXID, previous output index | Match both directions by outpoint. Exclude coinbase references and distinguish a missing spend index from an unspent output. |
| 7 | Output values | Kept | Output index, amount in sats | Persist exact integers independently of links and scripts. Backfill a gap and distinguish missing from zero. |
| 8 | Output scripts | Kept | Output index, locking script bytes | Backfill independently of amounts. Preserve empty and undecodable scripts byte for byte. |
| 10 | Historical outputs | Retired | Outpoint, creation position, amount, script, eligibility | Compute eligibility separately for Genesis and unspendable scripts. Keep creation records after spending. |
| 11 | Spends | Retired | Spending input, funding position, resolved amount | Join the earlier output to the current input in chain order. Test a spend within the same block and missing funding data. |
| 35 | Previous output lookup | Retired | Funding height, amount, script on the input | Project selected fields from #11. Check independent source coverage and conflicting funding references. |
| 9 | UTXO set | Retired | Keyed outpoint, amount, script, creation height, unspent status as of a block | Insert eligible outputs and remove spends in order. Compare BIP30 replacements, restart, undo and rebuild beyond the old 288-transition window. |
| 12 | Address UTXOs | Retired | Recognised destination, live outpoints, amount by destination | Decode scripts separately from #9. Check bare public keys and unknown destinations, reverse lookup and stale checkpoint refusal. |
| 13 | Address history | Retired | Destination, payment amount, event type, source position | Reproduce sparse payment history first. Add spend events separately. Check an inactive holder against #12. |
| 15 | Historical sat ranges | Retired | Issuance origin, ordered input intervals, output offsets, lengths | Allocate to variable output amounts in order. Check merges, fees entering coinbase and unclaimed rewards. Preserve creation intervals after spends. |
| 14 | Sat ranges | Retired | Live interval start, length, outpoint, offset at a height | Apply #9 to #15. Compare both lookup directions, losses, gaps and recovery at the former 12/144-block savepoints. |
| 17 | Inscriptions | Kept | Script position, occurrence, content type, body, count | Match ordered instructions from height 767430. Check nested boundaries, repeated tags, empty blocks and Lean versus Full content availability. |
| 21 | Inscription positions | Kept | Reveal TXID, transaction-wide occurrence, script offset | Verify multiple reveals across inputs, including a filtered first match. Test the private reveal-only locator independently of #5. |
| 18 | Bitmap districts | Kept | Original body bytes, district, eligibility, winning reveal | Reproduce Standard from 792435. Compare exact ASCII bytes, media and height bounds, district zero and first eligible winner. |
| 19 | Bitmap parcel candidates | Kept | Parcel, district, each declared parent ID | Parse original bytes and repeated tag 03. Keep claims distinct from evidence that the transaction spent a parent. |
| 22 | Bitmap parcel claims | Retired | Registered winner, verified parent, target transaction count, decision, first winning pair | Reproduce Standard replay. Reject a parent spent by a different transaction in the same block. Allow additional parents. Stop on missing evidence. |

## 0.7.9 compatibility · preserve the original availability

Include these cases in the comparison before declaring parity. A hidden lookup or deferred feature does not become a new default in Table.

| # | Former recipe | Alchemy | Representative fields in build order | Operation and acceptance check |
| ---: | --- | --- | --- | --- |
| 34 | Inscription numbers | Retired | Occurrence, pointer, classification, sequence, signed number | Compare the hidden historical lookup. Exercise reinscriptions and fee ordering with position movement. |
| 38 | Jubilee split | Retired | Number from #34, height window | Compare the same history on both sides of 824543/824544. Preserve the counter state through the boundary. |
| 16 | Satline | Retired | Fragment origin, source offset, destination offset, length | Keep deferred traces readable. Test forward and reverse traversal, interruption and resume separately from #14. |
| 20 | Bitmap district chain | Retired | Trigger, ordered winner IDs, previous digest, block digest | Check first zero, exact serialization, single SHA-256 and empty-block feedback against the correct generation. No Parcel chain equivalent follows from this. |

The 46 examples do not account for every legacy store. The [migration inventory](080-INDEX-MIGRATION.md#bitmap) covers earlier sat-bound Standard evidence, Canonical generations, both development chains, locked definitions, Terrain Claim Chains and custom profiles. Keep their original identities and evidence. Verify each linked profile and its rule hash independently before considering any conversion.

## Later examples

Once the earlier checks pass, reuse the same operations for these cases. Protocol rules belong in inspectable functions and field formulas. Keep a match, a validated event and a balance as separate claims.

| # | Former recipe | Alchemy | Representative fields in build order | Operation and acceptance check |
| ---: | --- | --- | --- | --- |
| 39 | Counter ranges | Kept | Transaction position, window, sequence | Count down for Genesis and up for later rows independently. Check continuity through a restart. |
| 42 | Distribute a count | Kept | Count, each allocation, remainder | Check count 6 against capacities 2 and 3. The remainder must be 1. |
| 40 | Mark an output | Retired | Target outpoint, start, length, label | Match the selected output and validate bounds, eligibility and Genesis exclusion. |
| 41 | Coloured coins | Retired | Marked interval, origin offset, current offset | Propagate the first 1,000 units through splits, merges and fees. Preserve the origin through a second spend. |
| 43 | Custom coloured coins | Retired | Source direction, destination direction, fee reservation, resulting offsets | Repeat #41 with reversed sources, forward destinations and fees taken first. Check order at both ends. |
| 28 | Inscription metadata (CBOR) | Kept | Ordered metadata chunks, decoded paths, first attribute | Concatenate repeated tags in order. Test missing paths and malformed data separately from the body. |
| 27 | BRC-20 messages | Kept | Protocol, operation, ticker, amount text | Parse JSON from #17. Check multiple tickers and preserve exact text even when the message fails validation. |
| 36 | BRC-20 activity | Retired | Valid event, supply delta, reservation, settlement | Derive decisions from #27 and spend references. Check supply limits, duplicate deploys and transfer settlement. |
| 37 | BRC-20 balance changes | Retired | Owner, ticker, available, reserved, total | Apply exact scaled changes together. Verify zero balances, inactive holders and rollback. |
| 44 | BRC-20 index | Retired | Candidate, accepted event, holder balance | Chain #27, #36 and #37 explicitly. Reconcile holder totals with supply and verify rejected candidates have no effect. |
| 24 | BRC-420 deployments | Kept | Protocol, operation, deployment reference | Select JSON messages for `brc-420` and `deploy`. Test mismatched and missing operations. |
| 33 | BRC-420 mint candidates | Kept | Content path, referenced ID, unsigned index | Check exact lowercase 64-hex ID followed by `i` and an index. A reference alone proves no ownership or royalty payment. |
| 45 | BRC-420 index | Kept | Deployment and reference fields | Compare #24 and #33 separately. Preserve unmatched candidates without inferring a valid mint. |
| 25 | BRC 2.0 messages | Kept | Protocol and message fields | Select `brc20-prog` in parsed bodies. Check unrelated content in the same transaction. |
| 26 | BRC 2.0 withdrawals | Kept | Protocol, operation, module | Require `brc20-module`, `withdraw` and `BRC20PROG`. Test a wrong module. |
| 46 | BRC 2.0 index | Kept | Message and withdrawal fields | Compare #25 and #26 side by side. Neither executes programs or settles withdrawals. |
| 29 | Counterparty | Retired | Carrier position, decoded bytes, message kind | Unmask with the selected key, assemble in order and decode by layout. Check malformed and multi-output payloads. |
| 30 | Bitcoin Stamps | Retired | Carrier, payload length, decoded content, class | Exercise #29 descriptions, base64, multisig and P2WSH assembly. Test activation heights and lengths. |
| 23 | SRC-20 messages | Retired | Protocol, operation, ticker, amount text and units | Parse JSON from #30 and verify the carrier and text before numeric conversion. |
| 31 | Runes | Retired | Carrier, variable integers, tags, decoded deltas, rejection reason | Verify malformed payloads and repeated tags. Balance tracking is separate. |
| 32 | Omni Layer | Retired | Marker, ordered payload, type, property, amount | Combine Class C first pushes in output order. Compare big-endian simple sends and truncated payloads. |

## Small checks outside the old library

- **One field consuming another.** In Outputs, inspect `Running sats = SUM_BEFORE(value_sats) + value_sats`, then `Running BTC = FORMAT_DECIMAL([Running sats], 8)`. Compare after sorting and filtering. The first field is numeric and the second is display text.
- **One level feeding another.** Sum output amounts per transaction and those totals per block. Compare a direct calculation with reading a saved intermediate field. Require the same source revision, coverage and original positions. Multiple transactions with unequal output counts catch accidental joins by row number.
- **Portable functions.** Use [Block rewards and outputs](examples/block-rewards.table.json) to check nested helper fingerprints, fixed Genesis references and calculated fields. Removing a helper must leave the open recipe intact.
- **Positive fixtures.** The [raw preset tests](../scripts/test-alchemy-raw-presets.js) provide examples for matches that early blocks cannot exercise. At block 792435 compare the 877 matched inscription occurrences separately from the number of individual field values. A synthetic match tests a rule but cannot certify full historical coverage.

## Evidence and limits

The [catalogue fixture](../scripts/test-alchemy-catalogue.js) lists 22 retained names and 24 frozen recipes, plus 12 older spellings of retired steps. Those spellings do not increase the recipe count. The [preset definitions](../ui/shell/alchemy-presets.js) and [protocol examples](../ui/shell/alchemy-protocols.js) describe previous outputs. [Frozen results](../testdata/alchemy-retired.json) are evidence for reading older data only. The [Table guide](TABLE-FORMULAS.md) describes current calculations. The [migration audit](080-INDEX-MIGRATION.md) covers the separate 26 named 0.7.9 definitions and custom profile instances. Preserve original data throughout comparison. No conversion, release or complete replay is claimed here.
