# Can the recipes be rebuilt from Bitcoin fields?

**Current library** · 22 drafts remain. The 24 rows marked **Bundled** below are historical examples removed from the library and runtime. Existing results keep their original identities. The editor can describe the old records for Table, but cannot edit or run retired instructions. See the [field and vial design](ALCHEMY-FIELD-JOINS.md) for the acceptance criteria.

The compiled preview ran all 22 active examples. Fourteen produced matching rows on blocks 0, 1 or 792435. The other eight returned no matches and still require positive fixtures. The browser saved all active drafts. All 24 retired texts and 12 older spellings failed the run check. The checks for historical snapshots use [frozen rows and key changes](../testdata/alchemy-retired.json) generated with the previous interpreter at `42d40ac` on blocks 0 and 1. The [test reader](../gateway_b_archive_test.go) reconstructs isolated store envelopes. These are tests of reading earlier results, not proof of a migration or a way to resume a retired calculation.

**Pre-removal audit** · Experimental branch, 7 December 2026. The unit of this audit is one editable draft, including individual BRC variants and their combined presets. A recipe opening in Alchemy only proves that the editor accepts it. The stronger question is which rules a user can change or recreate.

| Classification | Count | Meaning |
| --- | ---: | --- |
| Direct | 8 | Bitcoin data, coordinates or standard Bitcoin derivations go straight to Collect. |
| Composed | 14 | The recipe expresses the choice of data and rules with reusable readers, comparisons, counters or allocation. These still rely on ordinary engine functions. |
| Bundled | 24 | At least one operation selects additional data or applies rules that a recipe cannot currently express independently. This includes useful shared Bitcoin operations as well as protocol-specific code. |

## How to read the matrix

The order follows the [library](../ui/shell/alchemy-presets.js). Each row describes the current draft, including its limitations. In the witness recipes, **envelope** means a candidate witness script matched with the editable structure reader using zero, IF, the ord marker, an empty separator and ENDIF. The recipe chooses the marker, tags and body pattern. Bitcoin script parsing, candidate detection and match indexing remain in the engine. A match alone proves neither ownership nor protocol acceptance.

| # | Recipe | Class | Actual path and what remains to expose |
| ---: | --- | --- | --- |
| 1 | Block headers | Direct | Collect the decoded header. Use header bytes when an exact byte sequence is required. |
| 2 | Raw blocks | Direct | Collect raw block bytes. Reassembling a decoded record is unnecessary. |
| 3 | Block height and hash | Direct | Collect height and block hash separately. Height comes from chain context. Hashing the 80 header bytes also reproduced the hash. |
| 4 | Fields | Direct | Collect Header, transaction count and Transactions as three branches. No special Fields ingredient is required. |
| 5 | Transaction locator | Direct | Collect transaction ID with its position. Hashing stripped transaction bytes also reproduced the ID. A reverse search index is a separate storage capability. |
| 6 | Output spender links | Direct | Collect previous transaction ID and previous output number together by input position. These are references. Resolving a funding output requires a lookup. |
| 7 | Output values | Direct | Collect amount at its original output position. |
| 8 | Output scripts | Direct | Collect locking script bytes at their output position. |
| 9 | UTXO set | Bundled | Outputs -> remove spent. Expose output eligibility, keyed insertion, input lookup and deletion, plus creation and spend events. Preserve historical replacement handling. |
| 10 | Historical outputs | Bundled | Outputs -> creation status. Expose Genesis and script eligibility separately from outpoint construction and record enrichment. This emits creation rows. |
| 11 | Spends | Bundled | Inputs -> resolve spends. Expose a lookup by the previous outpoint and project the funding record onto the current input. |
| 12 | Address UTXOs | Bundled | Outputs -> derive address -> remove spent. Add destination decoding and an explicit recognised-only filter to #9. |
| 13 | Address history | Bundled | Outputs -> derive address also selects spend events and drops unknown destinations. Keep decoding, event selection and filtering independent. |
| 14 | Sat ranges | Bundled | Outputs -> assign ranges -> remove spent. Add the live set in #9 to #15. Distinguish a state snapshot from its change events. |
| 15 | Historical sat ranges | Bundled | Outputs -> assign ranges. Expose the issuance origin, prior intervals, ordered references, dynamic output capacities, fee settlement and unclaimed rewards. Creation ranges alone do not reconstruct current holdings. |
| 16 | Satline | Bundled | Outputs -> assign ranges -> movements. Project the source and destination offsets of every fragment, including issuance, fees and lost ranges, from #15. |
| 17 | Inscriptions | Composed | Read envelopes and content type from height 767430. This produces candidate records. |
| 18 | Bitmap districts | Composed | From 792435 match a decimal district followed by .bitmap in original text/plain bytes, bound it by height, keep the first per district. |
| 19 | Bitmap parcel candidates | Composed | From 792435 match parcel and district decimal components in text/plain bytes and read parent tag 03. No ownership proof. |
| 20 | Bitmap district chain | Bundled | Reuse #18 and commit by district. The first zero key starts the chain. Expose that trigger, identity encoding, sorting, single SHA-256 digest and previous digest feedback, including empty blocks. |
| 21 | Inscription positions | Composed | Read the script offset from #17. This is the reveal location, not a moving position. |
| 22 | Bitmap parcel claims | Bundled | Number marked positions with parent tag 03, then link claims. Expose verified parent spend, target transaction-count lookup, physical order, prior registration and first accepted claim. Collect checked rows and filter accepted rows. |
| 23 | SRC-20 messages | Bundled | Resolve Stamps, select SRC-20, parse JSON content. Only the final selection and parsing are generic. The carrier depends on #30. |
| 24 | BRC-420 deployments | Composed | Read envelope body from 767430, parse JSON, require brc-420 and deploy. This selects messages. |
| 25 | BRC 2.0 messages | Composed | Read envelope body from 767430, parse JSON, select brc20-prog. |
| 26 | BRC 2.0 withdrawals | Composed | Parse the same body and require brc20-module, withdraw and BRC20PROG. A matching message does not establish settlement. |
| 27 | BRC-20 messages | Composed | Read envelope body from 767430, parse JSON, select brc-20. Amount stays text. Valid events require additional rules. |
| 28 | Inscription metadata (CBOR) | Composed | Concatenate metadata tags, parse CBOR paths including the first attribute. The body is separate. |
| 29 | Counterparty | Bundled | Resolve Counterparty. Expose carrier extraction, keyed unmasking, ordered assembly, binary layouts and message dispatch. |
| 30 | Bitcoin Stamps | Bundled | Resolve Stamps. Expose Counterparty description parsing, base64 decoding, multisig and P2WSH assembly, length checks, height gates and content classification. |
| 31 | Runes | Bundled | Resolve Runes. Expose carrier selection, variable-length integers, tag grouping, delta decoding and malformed-message rules. This reader does not compute balances. |
| 32 | Omni Layer | Bundled | Resolve Omni Class C. Combine marker-prefixed first pushes in output order, then decode big-endian fields and the simple-send variant. |
| 33 | BRC-420 mint candidates | Composed | Match a literal content path with a 64-digit lowercase hex ID, i and unsigned index. It identifies references only. Ownership and royalty validation are absent. |
| 34 | Inscription numbers | Bundled | Number marked positions. Rules expose marker, pointer, flags, counter directions and cutoff. Envelope classification, position movement, fee order and reinscriptions still run inside the tracker. |
| 35 | Previous output lookup | Bundled | Track previous outputs. The engine already transforms the spend rows in #11. Expose field selection, renaming and record assembly to reproduce this shape. |
| 36 | BRC-20 activity | Bundled | Track BRC-20 events on complete transactions. The tracker independently reads reveals, validates deploy and mint, applies supply limits, reserves transfers and settles spends. It does not consume #27. |
| 37 | BRC-20 balance changes | Bundled | The same tracker emits owner balance changes. Rebuild with precise decimal conversion, conditional updates across related keys, reservation release and an explicit change projection. |
| 38 | Jubilee split | Bundled | Run #34 with two height windows ending at 824543 and starting at 824544. The split is editable. The underlying numbering still depends on #34. |
| 39 | Counter ranges | Composed | Use transaction IDs as rows, split Genesis from later heights and sequence down and up independently. These counters span rows across blocks. |
| 40 | Mark an output | Bundled | Mark the full named output. The operation requires whole transactions and implements outpoint matching, bounds checks, Genesis exclusion and location classification. Expose these on output fields. |
| 41 | Coloured coins | Bundled | Mark the first 1,000 units of the selected output and propagate. Reuse #15 with a selected interval, retaining source and origin offsets instead of numbering the full supply. |
| 42 | Distribute a count | Composed | Distribute height as a count into capacities 2 and 3 with a remainder. Capacities are literals. This cannot yet use a transaction's variable list of amounts. |
| 43 | Custom coloured coins | Bundled | Apply #41 with reversed source order, forward destination order and fees from the front. Preserve direction through splits and merges. |
| 44 | BRC-20 index | Bundled | Runs #27, #36 and #37 as sibling branches. Events and balances share a transition, but neither reads the messages vial. Rebuild as a verified event stream feeding keyed balances. |
| 45 | BRC-420 index | Composed | Run #24 and #33 side by side. Neither branch validates the other. Reproducing these rows does not prove valid mints. |
| 46 | BRC 2.0 index | Composed | Run #25 and #26 side by side. The two filters do not execute a programme or apply withdrawals. |

## Where Collect can replace a step

Within one draft, an ordinary per-block collection can be continued or reused by name with `branch`. The planner preserves an untouched input or output through this path. Running and interval collections cannot be branched this way. Multiple vials in one recipe do not automatically feed each other.

Across drafts, a `source` pins one producer, revision, vial, type, level and optional column. Every branch must start from that source. A declared record column can be selected, while an entire record crosses as text. A saved amount can feed a sum. There is no general join between independently collected input references, output amounts and prior state. Defining three collections alone will not supply the ledger.

No preset declares a pinned source. The separate implicit saved-field optimisation in `saved_ingredient` recognises only #5, #7 and #8 unchanged. This is a property of the current recipe texts, not a restriction on which producers can expose scalar results.

A saved running total can also lose its original coverage when collected again. In a worker test a total spanning blocks 0 through 5 became a scalar at block 5 with a start of 5. Preserve the source interval separately from the current result position before using it as proof of history. See the [Process inventory](ALCHEMY-PROCESS-INVENTORY.md) for the full review.

## Evidence and next experiment

- Before retirement, the [compiled preview check](../scripts/test-alchemy-raw-presets.js) runs all drafts on local blocks 0 and 1 or their declared start, retrying empty stateless projections at 792435. Run `node scripts/test-alchemy-raw-presets.js http://127.0.0.1:PORT` with a disposable preview containing all three bodies. It confirmed 28 nonempty result counts using the complete run count, checked the district winner and compared all six selected field values and positions with whole records. The other 18 returned no rows. Add positive and invalid examples for these before claiming parity.

- Loaded all 46 texts via the editor registry, round-tripped them using [the protocol test](../scripts/test-alchemy-protocol-presets.js), decoded their reader configurations and passed them through [the planner and executor](../experiment-b/alchemy.py). Ran 44 on the local Genesis and block 1 fixtures with separate in-memory state per recipe. Zero matching rows on early blocks do not exercise later protocol decisions.
- Ran the 13 witness-based drafts with no earlier state requirement on [archived block 792435](bitmap-evidence/source-manifest.json), including the remaining two presets whose state starts there. Saw 877 envelope matches, 877 reveal offsets, 394 BRC-20 messages, district zero and a commitment with one winner. These are fixture results, not a historical replay.
- Compared the header and stripped transaction byte hashes with their supplied identifiers on blocks 0 and 1. The planner rejected direct and saved output amounts followed by range assignment. It also rejected saved transaction text followed by BRC-20 tracking. Those failures establish current input restrictions.
- All eight output tracking texts (#9-16) lower to [ledger plans](../experiment-b/alchemy_ledger.py). The [executor](../experiment-b/alchemy.py) can bypass extracted rows for ledger, track, resolve, mark and position operations and read block vectors directly. [Projections](../experiment-b/alchemy_operations.py), [structures and commitments](../experiment-b/alchemy_structure.py), [carrier decoders](../experiment-b/alchemy_protocols.py), [position rules](../experiment-b/alchemy_ord.py), [balances](../experiment-b/alchemy_brc20.py) and [marked ranges](../experiment-b/alchemy_colour.py) show where the remaining decisions live.

**First acceptance test.** Extend the [independent range comparison](../experiment-b/test_alchemy_range_inputs.py) into an editable recipe. Join complete ordered input references and output amounts by original position, check counts and funding coverage, and supply previous intervals explicitly. Compare whole, unpacked and saved inputs on block 170 and the two-input fee case. Require equal values and positions and refuse a missing row before committing any state. Read scripts only when an eligibility rule requests them. A blank-bench walkthrough and full historical replay remain outstanding.
