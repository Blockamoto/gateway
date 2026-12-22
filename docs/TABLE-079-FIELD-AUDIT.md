# Which Gateway 0.7.9 fields can Table reproduce?

The release had **11 available index and service families**. Table can calculate many individual fields from Bitcoin bytes and positions. A funding lookup, a live balance and a winning registration each need evidence from other rows. Those cases have separate checks below.

This audit uses the [v0.7.9 source tree][tag] at `a9b1722aee6d150af96822da2329ae54bf178de0`. The [catalogue][catalogue], [release gates][gates] and [Bitmap capability checks][caps] determine the scope. The [migration inventory](080-INDEX-MIGRATION.md) also covers the 26 named definitions, older generations, private lookups and user profiles. The [46 historical examples](TABLE-RECIPE-INVENTORY.md) are a different inventory.

## Current field library

The [new catalogue](TABLE-INDEX-FIELDS.md) lists the 65 implemented formula fields and any supporting fields added by the picker. The [48 built-in functions](TABLE-FORMULAS.md#read-copy-and-change-a-function) are available in every recipe. The map below records the earlier baseline. “Candidate” identifies what could be expressed at that point. Use the catalogue for the exact shipped names and the [preview checks](TABLE-RELEASE-CHECKS.md) for current evidence. Transaction lookup remains in Find. The Blocks parent controls full block retention in Timeline.

## Reading the map

| Label | What it proves |
| --- | --- |
| Source | The parser or selected chain supplies the value. A formula may read it. Copying it to a new column adds no independent evidence. |
| Formula | The baseline [Bitcoin workbook](examples/bitcoin-fields.table.json) contains an editable expression for this field. |
| Candidate | Ordinary Table expressions or saved JavaScript can derive the value. Examples below describe the calculation. Only the checks listed at the end have been run for this audit. |
| Recipe | An existing editable **Calculate** example supplies one or more results using the state, projection or match runner. Those result tables are separate from the six formula scopes. |
| Gap | This requires further inputs, a different row structure, historical evidence or a service. It cannot be inferred safely from the current row. |

The baseline covers [45 definitions](../ui/shell/table-derived.js) across [69 grid columns](../ui/shell/bitcoin-sheet.js), including the Header section in Blocks. The field names below follow the release JSON on the left and Table keys on the right. Explorer display values are identified separately from facts actually retained in index records. A calculated position always uses the original source order.

## 1. Headers

[Block decoding][block] and [blockView][types] define the explorer representation. Header sync and selection stay with Gateway.

| Release value | Table field or calculation | Status |
| --- | --- | --- |
| `height`, `hash` or `block_hash` | `height = POSITION()` and `block_hash = REVERSE_BYTES(HASH256(header_hex))` | Formula. The header digest uses exactly 80 bytes. Height comes from the selected chain. |
| `version`, `previous_block_hash`, `merkle_root`, `time`, `bits`, `nonce` | `version`, `previous_hash`, `merkle_root`, `timestamp`, `bits`, `nonce` | Source. Version is signed. Time counts seconds since the Unix epoch. The two hash fields are in display order. |
| `raw_body.header` | `header_hex` | Source. The 80 bytes are available to block formulas even without a retained body. |
| Explorer `coordinate`, `time_iso`, hex `bits` | `CONCAT(height)`, a UTC calendar conversion of `timestamp` to RFC 3339, `REVERSE_BYTES(RIGHT(LEFT(header_hex, 152), 8))` | Candidate. Legacy `bits` uses eight lowercase hex digits. Table supplies an unsigned integer. |
| Difficulty period, subsidy era and amount | `difficulty_period`, `halving_era`, `subsidy_sats` | Formula. Calculated from height. Fees are separate. |
| `verification_state`, `verification`, `evidence` | Selected chain, source receipt and validation policy | Gap. Header bytes alone cannot establish the provider, full consensus validation or transaction membership. |

Check Genesis against `1d00ffff` and `2009-01-03T18:15:05Z`. An unavailable header must leave the digest calculation unknown. A hash already held by the selected chain can still identify the row.

## 2. Raw blocks and decoded Bitcoin data

The [Blocks record][raw] retains a body receipt and `transaction_count`. Older [Bitcoin batches][explorer] can also contain ordered `txids` and decoded `transactions`. A retained block and a row reconstructed from selected fields have different storage histories.

| Release value | Table field or calculation | Status |
| --- | --- | --- |
| Serialized body, `raw_body.bytes`, `transaction_count` | Saved `block_hex` under Raw blocks, `length` from `body_end - offset`, `transaction_count` | Source and Formula. Body measurements need a body. `block_hex` belongs to the saved source API and is unavailable as a Blocks expression input. |
| `raw_body.sha256`, `segment`, `format`, `body_schema`, `verifier_version` | SHA-256 of the full serialization and the original writer's storage receipt | Gap. The block hash covers only the header. A Table range checksum has a different input. |
| Explorer `serialized_bytes`, `stripped_bytes`, `weight`, `vsize` | `length`, then header and count widths plus all `stripped_size` values, then three times stripped bytes plus serialized bytes, then `QUOTIENT(weight + 3, 4)` | Formula for length. Candidate for the other totals **on the last transaction**. |
| Explorer `input_count`, `output_count`, `segwit_transactions` | Sum transaction `input_count` and `output_count`. Count present `flag` values using a prefix helper that treats a legacy null flag as absent witness. | Candidate on the last transaction. A prefix needs the complete sibling sequence. |
| Explorer `total_output_sats`, `computed_merkle_root` | Sum all output amounts across all transactions or construct the Merkle tree from ordered internal TXIDs | Gap in block formulas. The state runner checks a Merkle root when given the header and transaction list. Repeating `merkle_root` would only copy the claim in the header. |
| Explorer `coinbase_message.hex` and `text` | First input of the coinbase transaction, `script_sig` and [printable runs][message] of bytes 32–126, minimum length three, joined with ` · ` | Candidate on that input. This is a display aid. Keep the original bytes. |
| Explorer `source_peer`, `source_network`, `locator_peer`, `from_cache`, `cache_visibility`, `saved_files`, `note` | Provider and local session metadata | Gap. These observations belong to the read or save operation. |

For example, the following candidate gives a block total on exactly one **Transactions** row. Filtering that row out of view does not move the total to another row.

```text
Block inputs = IF(POSITION() + 1 = parent_block.transaction_count, SUM_BEFORE(input_count) + input_count, null)
Block stripped = IF(POSITION() + 1 = parent_block.transaction_count, 80 + COMPACT_SIZE_LEN(parent_block.transaction_count) + SUM_BEFORE(stripped_size) + stripped_size, null)
```

## 3. Transaction locator

The [sparse locator][locator] stores `block.height`, optional `tx count` and `tx's` with actual transaction indexes as keys. A selected subset keeps the original indexes. `completeness`, `selection` and `source_commitment` describe coverage and provenance.

| Release value | Table field or calculation | Status |
| --- | --- | --- |
| `height`, `block_hash`, `tx_index` or `index`, `txid` | `parent_block.height`, `parent_block.block_hash`, `POSITION()`, `REVERSE_BYTES(HASH256(stripped_hex))` | Source and Formula. Saved transaction rows already contain the TXID. Rehashing requires raw bytes. |
| `version`, `lock_time`, `input_count`, `output_count` | `version`, `locktime`, `input_count`, `output_count` | Source. `marker` and `flag` are present only on witness transactions. |
| `size`, `stripped_size`, `weight`, `segwit`, `wtxid`, `coinbase` | `length`, `stripped_size`, `weight`, `has_witness`, `wtxid`, `coinbase` | Formula. Full bytes feed the witness ID. Stripped bytes feed the TXID. |
| Explorer `coordinate`, `vsize` | `CONCAT(POSITION(), ".", parent_block.height)`, `QUOTIENT(weight + 3, 4)` | Candidate. Round each transaction independently. |
| Explorer `output_sats` | Walk CompactSize counts, skip each serialized input and sum little-endian output amounts in `stripped_hex`. Alternatively calculate `SUM_BEFORE(value_sats) + value_sats` on the last output. | Candidate. The alternate calculation lives on Outputs. |

**Find** uses saved transaction positions and can report multiple matches. A correct digest alone cannot choose between two historical occurrences of the same ID. Check reversed pages, missing height coverage and duplicate coinbases before using the locator in a join.

## 4. TXIO links and the independent amounts and scripts layers

The [spend record][spend], [TXIO origins][txio] and [shared output facts][facts] use [native coordinates][coords]. The old input `i0.1.170` denotes the same row that Table Find accepts as `170.1.0`. The output `0.0.9` means output 0 of transaction 0 in block 9.

| Release value | Table field or calculation | Status |
| --- | --- | --- |
| Input `n` or `vin`, `prev_txid`, `vout` or `prev_vout`, `script_sig`, `sequence`, `witness` | `input_index`, `prev_txid`, `prev_vout`, `script_sig`, `sequence`, ordered Witness items `data` with `item_index` and `item_count` | Source and Formula. The null outpoint in a coinbase has 32 zero bytes and index 4294967295. |
| Spending `txid`, `tx_index`, `height`, `block_hash`, `input` or `coordinate` | Native transaction and block ancestors, `CONCAT("i", POSITION(), ".", parent_tx.tx_index, ".", parent_block.height)` | Source and Candidate. Exclude coinbase inputs from spend records. |
| Referenced outpoint | `IF(parent_tx.coinbase, null, CONCAT(prev_txid, ":", prev_vout))` | Candidate. It identifies the reference encoded in the input. |
| Output `n` or `vout`, `value_sats`, `script_pub_key`, `coinbase` | `output_index`, `value_sats`, `script_pubkey`, `parent_tx.coinbase` | Formula and Source. The two optional fact layers have independent coverage. Keep zero and empty hex distinct from unavailable. |
| Output `output` or `coordinate`, outpoint | `CONCAT(POSITION(), ".", parent_tx.tx_index, ".", parent_block.height)` and `CONCAT(parent_tx.txid, ":", POSITION())` | Candidate. Origin `txid`, `tx_index`, `output_count` and `coinbase` come from the transaction. |
| Resolved `output`, `creation_block_hash` and spending position, amount and script | **Find** or `spends.funding_height`, `funding_block_hash`, `funding_tx_index`, `funding_output_index`, `value_sats`, `script_pubkey` and `history.spent_by` | Recipe. A formula cannot resolve a variable previous outpoint into another transaction. A known fixed example is `[block.9.tx.0.output.0.value_sats]`. |
| `previous_transaction`, `previous_transactions`, `output_counts`, `creation_anchors`, `pending_translations`, `locator_ref`, `output_facts`, `values`, `scripts` | Legacy dictionaries, counts, references, unresolved translations and layer flags | Gap for the original storage representation. Validate against the appropriate rows, anchors and saved coverage. |

The [saved lookup](../bitcoin_table_lookups.go) can find a spend even when its funding output is missing. A negative answer needs an eligible creation and complete input coverage from creation to the selected end. Repeated or conflicting positions remain ambiguous.

## 5. UTXO state

The [release UTXO store][utxo] admits a creation only after Genesis, with a script at most 10,000 bytes long and no leading `6a`. Empty scripts qualify. This Outputs candidate handles empty and missing scripts separately.

```text
Creation eligible = AND(parent_block.height > 0, BYTE_LEN(script_pubkey) <= 10000, IF(BYTE_LEN(script_pubkey) = 0, TRUE, BYTE_AT(script_pubkey, 0) != 106))
```

| Release value | Table mapping | Status |
| --- | --- | --- |
| Creation `output`, `txid`, `vout`, `height`, `block_hash`, `tx_index`, `value_sats`, `script_pub_key`, `coinbase` | TXIO creation fields above. Saved source rows also expose `spendable`. | Source and Candidate. The flag describes admission at creation. |
| Duplicate coinbase exception | Match the exact mainnet height and block hash at 91842 or 91880 and require coinbase. | Candidate. See `replace_live` in [Unspent outputs](../examples/table-state-utxo.json). Recognising an exception does not establish which earlier outputs remained live. |
| Live coins and removals | `live`, `history.status`, `spent_by`, `replaced_by` and `spends` | Recipe. Replay from Genesis in order. Include same-block spends. The history distinguishes excluded, unspent, spent and replaced rows. |
| `live_outputs`, `total_value_sats`, per-transaction `live_outputs` | Count and sum the corresponding live rows at one anchor. | Recipe supplies rows. Further aggregation is needed for totals without a dedicated field. |
| `facts`, `live_root`, `transaction_root`, `bridge_root`, `page_pin_root`, `journal`, recovery boundary and `commitment` | Original page references, roots and undo records | Gap. Table keeps its own recipe revision, anchors and bounded recovery. |

## 6–7. Historical payments and current destinations

[Script decoding][block] and [destination decoding][destination] have different outputs. The explorer's `address` is a conventional mainnet payment address. Its additional `destination` field is filled for a valid bare public key. Both [address history][history] and [current address state][addresses] look up the conventional address **or** that exact key.

| Release value | Table mapping | Status |
| --- | --- | --- |
| `type` or `script_type` | Match `script_pubkey` against `p2pkh`, `p2sh`, `p2wpkh`, `p2wsh`, `p2tr`, `op_return` and `p2pk`, with `nonstandard` as fallback. | Candidate. The [address recipe](../examples/table-state-address.json) returns `kind` for its payment templates. It leaves unmatched templates null. |
| `address`, `destination` | Base58Check for the first two types, Bech32 for witness v0, Bech32m for Taproot. Bare compressed or uncompressed SEC keys must lie on secp256k1. | Candidate and Recipe. A public-key shape can match `p2pk` while the point fails validation. Keep the two encodings separate. |
| Historical `address`, `output`, `block_hash`, `value_sats`, `script_type` | **Address payments** returns `payments` by original position with `destination`, `value_sats` and `kind`. | Recipe. Isolated blocks are enough for creations. Genesis contributes a payment even though its output never enters Live. |
| `received_sats`, `received_output_count`, `address_outputs`, `spent_status`, `spender` | Sum and count payments by destination or block. Look up the spending input separately. | Gap in row formulas. Scope totals to checked intervals. Preserve `coverage`, `p2pk_coverage`, `gaps` and checked-empty blocks. |
| Current `balance_sats`, `output_count`, `outputs` | **Address balances** gives `balances.value_sats`, `balances.count` and matching `live` rows for each `destination`. | Recipe. Require continuous history from Genesis through the selected anchor. Distinguish zero from unknown. |
| `utxo_commitment`, `excluded_output_count`, `excluded_value_sats` and source checkpoint | Original projection membership, excluded totals and source binding | Gap. The example rebuilds balances from Bitcoin rows. Legacy address state projected one authenticated UTXO snapshot. |

### Optional lookup keys

These candidates help compare records in the old files. Computing the same key gives no guarantee that a row exists or that a lookup covers all blocks.

| Release key function | Input to `SHA256_TEXT` unless otherwise indicated |
| --- | --- |
| `indexSpendKey`, `ordinalOutpointKey` | Lowercase TXID, `:` and decimal output index. |
| `txioKey` | `txio-v2:input:` and the input coordinate, or `txio-v2:output:` and the creation coordinate. A spend must resolve its creation first. |
| `utxoPositionKey`, `utxoTransactionKey`, `utxoBridgeKey` | JSON-quoted strings containing `output:` and the output coordinate, `transaction:` and the transaction coordinate, or `outpoint-transaction:` and TXID. [indexDigest][catalogue] hashes the JSON bytes, including both quotes. |
| `addressStateScriptKey` | JSON-quoted `bitcoin-mainnet:script:` followed inside the quotes by the lowercase script hex. |
| `addressHistoryAddressKey` | Unquoted `address-history-v1:` followed by the canonical destination. |
| `addressHistoryHeightKey`, `addressHistoryPositionKey`, `satRangeKey` | No hash. Use lowercase zero-padded hex. Height and sat number occupy 16 digits each. The history position appends eight digits for transaction index and eight for output index to the height. |

## 8. Sat issuance, ranges and locations

The [issuance schedule][issuance] is deterministic. [Location updates][satcore] require previous ranges, fees and spends. The [range example](../examples/table-state-ranges.json) allocates subsidy first and then fees in transaction order.

| Release value | Table mapping | Status |
| --- | --- | --- |
| `height`, `subsidy_sats`, `first_sat`, `subsidy_offset` | Use the block subsidy and accumulate prior eras of 210,000 blocks with integer right shifts. Start at 5,000,000,000 sats per block and stop after 33 eras. | Formula for subsidy. Candidate for the first sat and the offset of a specified issued sat. After issuance ends the cumulative boundary is the supply, with no new first sat. |
| [Sat properties][satprops] `rarity`, `name`, `decimal`, `degree`, `percentile` | Given a sat number and issuance origin, derive the zero-offset rarity, bijective base-26 name from supply minus number, `height.offset`, cycle and period components, and the percentage of supply minus one. | Candidate for specified sats, including the first issued sat. Match the release's floating-point text for percentiles separately. |
| Coinbase portion of `start`, `end`, `offset` | In Outputs, `SUM_BEFORE(value_sats)` gives the stream offset. `IF(parent_tx.coinbase, MIN(value_sats, MAX(0, parent_block.subsidy_sats - SUM_BEFORE(value_sats))), null)` gives the quantity newly issued here. | Candidate. A positive quantity starts at `first_sat` plus the stream offset. Fee sats and unclaimed subsidy require separate treatment. |
| `output`, `point`, `value`, `range_count`, `ranges`, `start`, `end`, `offset` | `ranges` keyed by output position and `range_index`. Intervals are half open. Add `length` to `start` to recover `end`. The output amount and script come from creation facts. | Recipe. FIFO uses `stride = 1`. A spent output needs retained historical ranges. |
| `sat_number`, `satpoint`, `known`, `state`, `lost_height`, `lost_hash` | `locations`, `losses`, `status` and the range engine's `locate` and `at` queries. Use `replaced_by` for the duplicate replacement anchor. | Recipe. Check `unspent`, `historical`, `genesis_unspendable`, `burned`, `lost` and `bip30_destroyed` separately. |
| `lost_sats`, `destroyed_sats`, `live_outputs`, `outputs`, `movements` | `anchors.lost`, filtered loss intervals and output rows. [Range movements](../examples/table-state-movements.json) records source and destination positions and offsets. | Recipe supplies evidence. Legacy aggregate totals and storage layout need separate comparisons. |
| `identity_coverage`, `history_coverage`, `output_coverage`, `inscription_by_sat_root`, inscription `id`, `known`, `sat_number`, `reveal_height`, `reveal_hash` | Join verified reveal input, pointer rules and the ordered funding intervals at creation. Follow the sat to a later location for holdings. | Gap. Neither a reveal nor a sat range identifies the other on its own. The optional inscription identity and history layers have independent coverage. |

Compare the first and last sat of each interval both ways. Test zero amount, split and merged outputs, fee assignment, loss and duplicate replacement. The example's 12- and 144-block markers and 288-transition undo window do not establish recovery from a legacy savepoint.

## 9. Inscriptions and the private reveal locator

The [occurrence extractor][reveal] starts at mainnet height 767430 for this index. Its witness choice differs from the grid's `script_candidate` shape check. It excludes coinbase, removes a final annex starting with `50` and reads the penultimate remaining item without imposing a control-block version.

Two candidates in **Witness items** and one in **Script tokens** can expose the source evidence.

```text
Selected script index = IF(AND(NOT(parent_tx.coinbase), POSITION() = item_count - IF(last_item_prefix = "50", 3, 2)), POSITION(), null)
Script digest = IF(IS_UNKNOWN([Selected script index]), null, SHA256(data))
```

```text
Script relative offset = offset - script_start
```

Selecting a witness item does not establish an envelope match. The [Reveal records recipe](../examples/table-match-inscriptions.json) can emit several ordered records from one item. The [match runner](../ui/shell/table-match.js) gives each occurrence its own coordinates.

| Release field | Table mapping and limits |
| --- | --- |
| Lean `inscriptions`, `inscription_block.mode`, `transaction_count`, `conventional_ids` | Recipe `blocator` uses `tx_index`, `i`, transaction-wide `occurrence`, `.` and `height`. `transaction_count` counts transactions in the block. Optional legacy locator rows record only reveal transactions. Table retains `txid` in the match record. The dedicated private reverse index and its coverage remain a gap. |
| `id`, `txid`, `wtxid`, `index` or `inscription_index`, `tx_index`, `block_height`, `block_hash` | Recipe `id = CONCAT(txid, "i", occurrence)`. `index` maps to `occurrence`. `block_height` maps to `height`. The witness TXID comes separately from Transactions. |
| `input_index`, `witness_script_index`, `envelope_index`, `block_order`, `script_offset`, `script_sha256` | Recipe `input_index`, `item_index`, `envelope_index`, `block_order`, `script_offset`. The candidate digest above belongs to the entire witness script. The recipe's `offset` counts bytes from block start. |
| `envelope.input`, `envelope_offset`, `has_body`, `payload_hex`, `fields_hex`, `body`, `body_bytes`, `content_sha256` | Recipe `input_index`, `envelope_index`, `has_body`, ordered `payload_hex`, `tags` with repeated positions, `body_hex` and `content_sha256`. Add `body_bytes = BYTE_LEN(data)` to the match projections. The body uses original bytes. |
| `content_type`, `has_content_type`, `content_encoding`, `parent_claims`, `delegate`, `metadata_hex`, `pointer` | Recipe `content_type`, `content_encoding`, `parents`, `delegate`, `metadata_hex`, `pointer`. Check retained tag `01` for explicit type presence. The fallback `application/octet-stream` can also be supplied explicitly. |
| `parser_flags` and individual [envelope flags][envelope] | Recipe `flags` contains `pushnum`, `stutter`, `duplicate_fields`, `incomplete_field` and `unrecognized_even_field` when set. |
| `occurrences`, `diagnostics`, `parser_profile`, `reference_commit`, `verification`, `verification_state` | `match_count` counts occurrences within a transaction. Count all rows per checked block for the block total. The extractor reports diagnostics separately. The saved calculation stores match rows and does not reproduce the original parser or verification receipt. |
| `canonical_number_known`, `canonical_number`, `sat_number`, `numbering_profile`, `numbering_state` | Gap. The reveal index keeps canonical numbering unknown absent independent historical work. A local occurrence counter cannot replace it. |

Keep `keep_payload` enabled for the ordered tags, pushes and body. Disabling it omits those fields but leaves projected metadata. This option alone does not reproduce the original Lean storage contract or a [committed export][export].

## 10–11. Standard Districts and replay Parcels

The release uses `bitmap-districts-standard-v1` and `bitmap-parcels-standard-v1-replay`. Both need continuous evaluation from 792435 for first-winner decisions. They consume the claimant's own ASCII body and parsed `text/plain` media type, ignoring the declared charset. Keep decoded candidates, eligibility, selection and ownership distinct.

| [Release record][bitmap] | Table mapping and limits |
| --- | --- |
| `kind`, `blocator`, `reveal_height`, `reveal_hash`, `tx_index`, `inscription_index`, `content_hash`, `content` | Recipe `registry`, `blocator`, `height`, `block_hash`, `tx_index`, `occurrence`, `content_sha256` and original `body_hex`. [Positional serialization][bitmapids] omits legacy `id`, `parents` and `reveal_coordinate` when it has a blocator. |
| `district`, `transaction` | [District claims](../examples/table-match-districts.json) parses `district.bitmap`. [Parcel claims](../examples/table-match-parcels.json) parses `transaction.district.bitmap`. Check canonical decimal text, district height and original order. Parcel index must be less than the target block's transaction count. |
| `eligibility`, `selection`, `reason`, `unresolved_dependencies` | Recipe `status`, `reason` and `winner_id` cover selected, rejected and pending outcomes. Codes differ. An eligible later duplicate can be rejected as `already_claimed`. A missing prefix cannot establish a winner. |
| `parent_blocators`, `declared_parent_count`, `selected_parent_declared` | Recipe `parents` records decoded IDs. `parent_id` needs the selected District and a matching declaration. Additional parents are allowed. Converting each declaration to a verified blocator needs reveal history. |
| `provenance` and [replay evidence][replay] | With verified context the runner can report `target_count`, `target_hash`, `proof`, `spend_input` and `same_block_hops`. The ordinary saved match scan does not supply external count, funding or pre-block parent location maps. Missing proof stays pending. |
| `block_evaluated`, `winner_blocators`, `candidate_count`, `complete_scope`, `dependency_commitment`, `ownership`, `rule_results`, `decode_state`, `delegate_field_state`, `delegate_field_evidence` | Gap for the complete original block, profile and proof records. Check selected outcomes in reveal order including empty blocks. Ownership requires separate evidence. |

A valid positive parent spend establishes one relationship. The [Parcel fixture](bitmap-evidence/parcel-0-0/source-manifest.json) does not provide every intervening claim. Avoid promoting the older `bitmap-parcels-standard-v1`, Canonical, experimental chain, Terrain or custom-profile evidence to Standard replay results. Satline and historical inscription numbering retain their separate release gates.

## Saving and checking a result

1. Use **Index → Bitcoin data** or a verified long run. Match the selected block hashes. Save `header` for every calculation. Add `transactions` for nested scopes, `inputs` for input references and `outputs` for creation rows. Amounts, locking scripts and input scripts require `value_sats`, `script_pubkey` and `script_sig` respectively.
2. Saved `raw_hex`, `stripped_hex` and rederived `wtxid` require Raw blocks. First-input outpoint fields can use Inputs or Raw blocks. Witnesses require Inputs. Instructions need `operations` and the selected script or witness source. [Calculation requirements](../ui/shell/table-calculations.js) check coverage at each required height.
3. Choose **Calculate → Current Table formulas** for row expressions. Choose the named example for a state, payment or match recipe. State requires uninterrupted history from Genesis. A fixed input can use an earlier block in the same verified source. It cannot refer past the calculation end.
4. Use **Save result**, reopen and **Replay**. Compare positions, exact values and unknowns before and after sorting, paging and restart. Reject a changed source revision, branch, definition or digest. A recipe export keeps definitions. A result export keeps rows. A restart point preserves incomplete work and requires verification before saving.
5. Challenge missing history separately from a checked range with no rows. The [scan worker](../ui/shell/table-scan.js) limits calculated results to 180,000 rows or 48 MiB and state restart points to 32 MiB. A completed long source run alone cannot establish full-history calculation coverage.

### Checks on the baseline

| Evidence | Observed result |
| --- | --- |
| [Header references](../testdata/table-header-reference-079.json), [Bitcoin formulas](../scripts/test-table-bitcoin-formulas.js) and [expressions](../scripts/test-table-expressions.js) | Seven pinned hash references matched. Formula checks passed for all six scopes, including CompactSize boundaries, broken pushes, unavailable inputs and altered values. |
| In-memory expression checks | Nineteen candidate expressions compiled against the existing column definitions. Examples covered coordinates, hex bits, virtual bytes, final-row totals, input and output keys, eligibility, subsidy allocation, annex selection and script offsets. These checks exercised sample values before packaging. |
| [Mainnet blocks 0–170](../testdata/table-0-170.bin) and [state reference](../scripts/test-table-state-reference.js) | All five saved 0.7.9 transcript digests matched at 0, 1, 9, 169 and 170 using the packed blocks in memory. At 170 the comparison covered 173 creations, 171 live outputs, 172 destinations and 344 sampled sat positions. The spend at `i0.1.170` resolves to `0.0.9`. |
| [State](../scripts/test-table-state.js), [movements](../scripts/test-table-state-flows.js) and [scan](../scripts/test-table-state-scan.js) | Constructed same-block spends, duplicate handling, terminal ranges, undo, stale revisions and projection tests passed. The standalone scan used blocks 0 and 1. The packed fixture supplied the separate 171-block check. |
| [Match tests](../scripts/test-table-match.js), [District origin](bitmap-evidence/genesis-block.raw) and [Parcel replay sample](../scripts/test-table-match-parcel.js) | Repeated tags, malformed pushes, ordered matches and proof gates passed. The origin block had 3,139 transactions, 877 occurrences and one District winner, `953i0.792435`. Eleven positive spends led to `1362i0.843701`. Registration remained pending. |

The checks used existing public fixtures and frozen reference digests. They did not run an installed 0.7.9 profile, recalculate every historical block, or compare complete legacy stores. See the [offline test guide](TABLE-OFFLINE-TESTS.md) for repeatable inputs and extended checks.

### Remaining general capabilities

- Project child aggregates onto their parent, including an explicit result for checked-empty children. Prefix functions currently read one original numeric source column among siblings.
- Join a calculated row to other verified results by a variable key, original path and chain revision. Preserve missing and duplicate matches and the matching coverage window.
- Expose repeated parsed records and diagnostics as editable formula inputs with their occurrence coordinates. A scalar result cannot create additional rows.
- Bind long-running state, match history and lookup evidence to recoverable snapshots. Verify interruption, independent backfill, deep reorganisation and full-prefix recovery before claiming service equivalence.

[tag]: https://github.com/Blockamoto/gateway/tree/v0.7.9
[catalogue]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_catalog.go
[gates]: https://github.com/Blockamoto/gateway/blob/v0.7.9/release_availability.go
[caps]: https://github.com/Blockamoto/gateway/blob/v0.7.9/bitmap_capabilities.go
[block]: https://github.com/Blockamoto/gateway/blob/v0.7.9/block.go
[types]: https://github.com/Blockamoto/gateway/blob/v0.7.9/types.go
[raw]: https://github.com/Blockamoto/gateway/blob/v0.7.9/raw_blocks_074.go
[explorer]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_explorer.go
[message]: https://github.com/Blockamoto/gateway/blob/v0.7.9/coinbase_message.go
[locator]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_sparse.go
[spend]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_spender.go
[txio]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_txio.go
[facts]: https://github.com/Blockamoto/gateway/blob/v0.7.9/shared_output_facts_075.go
[coords]: https://github.com/Blockamoto/gateway/blob/v0.7.9/coordinates.go
[utxo]: https://github.com/Blockamoto/gateway/blob/v0.7.9/utxo_store.go
[destination]: https://github.com/Blockamoto/gateway/blob/v0.7.9/address_decode_076.go
[history]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_address_history_076.go
[addresses]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_address_state_076.go
[issuance]: https://github.com/Blockamoto/gateway/blob/v0.7.9/satline.go
[satcore]: https://github.com/Blockamoto/gateway/blob/v0.7.9/sat_core_077.go
[satprops]: https://github.com/Blockamoto/gateway/blob/v0.7.9/sat_properties_077.go
[reveal]: https://github.com/Blockamoto/gateway/blob/v0.7.9/inscription_index.go
[envelope]: https://github.com/Blockamoto/gateway/blob/v0.7.9/ord_envelope.go
[export]: https://github.com/Blockamoto/gateway/blob/v0.7.9/index_export.go
[bitmap]: https://github.com/Blockamoto/gateway/blob/v0.7.9/bitmap_development_store.go
[bitmapids]: https://github.com/Blockamoto/gateway/blob/v0.7.9/bitmap_blocators_v2.go
[replay]: https://github.com/Blockamoto/gateway/blob/v0.7.9/bitmap_parent_replay_079.go
