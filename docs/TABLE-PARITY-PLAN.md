# Gateway Table · field-by-field plan for 0.7.9

**For review only.** The first proposed change is to index and reopen **one field, Block hash**. The calculation already works. The question is whether Table can keep a verifiable result when the block leaves the screen. Stop for review there. Leave all other recipes and installed indexes in place.

[First field](#first-field) · [Build order](#build-order) · [Review checklist](#review-checklist) · [All 46 previous recipes](TABLE-RECIPE-INVENTORY.md) · [Legacy stores](080-INDEX-MIGRATION.md)

## What we are matching

Use the [0.7.9 release notes](https://github.com/Blockamoto/gateway/blob/v0.7.9/docs/RELEASE-NOTES-v0.7.9.md), [index behaviour](https://github.com/Blockamoto/gateway/blob/v0.7.9/docs/INDEXING.md), [catalogue](https://github.com/Blockamoto/gateway/blob/v0.7.9/index_catalog.go), [release switches](https://github.com/Blockamoto/gateway/blob/v0.7.9/release_availability.go) and [Bitmap capabilities](https://github.com/Blockamoto/gateway/blob/v0.7.9/bitmap_capabilities.go) at the release tag. A feature passes when someone can reproduce the result, find it, inspect its evidence and recover it under the same conditions as in 0.7.9.

| Scope | Decision |
| --- | --- |
| 11 available index and service definitions | Reproduce their behaviour first, including optional layers and lookups. Keep Bitcoin chain verification and acquisition in Gateway. |
| 26 named definitions in total, plus user profiles | Preserve access, identity and original availability. Treat historical, private and disabled cases separately. An old name on disk gives no permission to resume it. |
| 46 former Alchemy examples | Map all 22 formerly available and 24 retired examples to ordinary fields. Several produce parts of one index. Prioritise only the parts needed by 0.7.9, then revisit the rest. |
| Gateway outside Table | Keep the explorer, Timeline, connection choices, offline access, settings and data management usable throughout. Record any deliberate differences before signing off. |

**Current starting point.** [Table](TABLE-FORMULAS.md) can evaluate 44 Bitcoin formulas among 68 columns on loaded rows. It supports original positions, relative and fixed references, earlier-sibling sums over numeric source fields, named JavaScript and recipe export/import. Those files contain definitions. Durable calculated columns, general joins between saved columns and reversible state across blocks still need to be proved in this engine. A legacy reader or a passing screen test alone cannot establish that.

## First field

| Item | Proposed test |
| --- | --- |
| Field and level | **Block hash** in Blocks, one value for each verified header. |
| Formula | `Block hash = REVERSE_BYTES(HASH256(header_hex))`. Use the exact 80 header bytes and compare with the selected chain's independently verified hash. No block body is required. |
| Identity | Network, source block hash and original height. Keep the formula revision, dependency fingerprints and runtime version with the indexed result. Height maps to the selected hash and can change across a fork. |
| Action | Select just the one formula. Explicitly start a bounded run over heights 0 and 1 in a disposable profile. Save verified values, leave Table, restart offline and open them again without recalculating them from the displayed rows. |
| Positive evidence | Compare both values and their block positions against frozen 0.7.9 results. Change the sort order and page. Inspect the formula from the heading and a value. Confirm one stored column, one value per covered block and no automatic indexing. |
| Negative evidence | Omit the middle header in a longer test range, damage a saved value, switch to a different verified branch at the same height and change the formula revision in separate runs. Report each gap, conflict or stale result. Never present the old value as current. |
| Stop for review | Show the two hashes, the saved coverage, a failed check and the recovery result side by side. Record storage cost and time to reopen. Decide whether the result justifies proceeding to **Block height**. |

## Build order

Read each row from left to right. Each arrow is a separate field to review. A service, lookup or checkpoint gets its own test after its input fields pass. Reuse the existing formula where it works. Each stage below describes work to **propose**, with no batch conversion.

| Order | 0.7.9 behaviour | Field sequence | Proof before moving on |
| ---: | --- | --- | --- |
| 1 | Headers · `headers` | Block hash → height → version → previous hash → Merkle root → timestamp → bits → nonce | Compare each field to the same header. Reassemble the 80 bytes. Honour the selected chain, explicit sync and offline mode. Header sync remains a Gateway service. |
| 2 | Raw blocks · `blocks` | Raw bytes → byte length → transaction count → ordered transaction positions | Verify a retained body against the header. Test a header-only block, an absent body and disjoint ranges. Show checked, retained, cached and externally available data separately. |
| 3 | Transaction locator · `tx-locator` | Transaction index → TXID from stripped bytes → start offset → byte length → optional witness ID | Reverse-search a TXID and return **every** matching block and index. Check repeated IDs in different blocks, membership, sparse gaps, conflicting hashes, rebuild and paging. Keep witness ID separate. |
| 4 | Two-way links · `txo-spender` (TXIO) | Output index → input index → previous TXID → previous output index → funding position → spending position | Start at either end. Exclude coinbase references. Match in chain order, including an earlier transaction in the same block. Leave missing evidence unknown. Many outputs of one transaction must stay distinct. |
| 5 | Independent TXIO layers | Amount in sats → exact locking script bytes → amount at spending input → script at spending input | Give links, values and scripts independent coverage. Backfill each from a different start. Check empty script, zero amount, holes and conflicting references. Never invent a funding value. |
| 6 | Unspent outputs · `utxo-state` | Creation position → eligibility → spent position → live status at height → amount → script | From Genesis, insert eligible outputs and remove spends in transaction order. Check Genesis, unspendable scripts, same-block spends, duplicate-ID exceptions, restart, undo within the legacy 288-transition window and rebuild beyond it. |
| 7 | Address payments · `address-history` | Script type → destination when defined → payment position → incoming amount | Reproduce sparse creation history. Keep bare public keys, unrecognised scripts and optional spend events distinguishable. A payment total alone cannot establish a balance. |
| 8 | Current addresses · `address-state` | Destination → live outpoint → amount → balance as of the checkpoint | Bind to one verified UTXO snapshot. Find all holdings without rescanning history. Compare inactive holders, zero where retained, unavailable history and stale checkpoint refusal. |
| 9 | Sats · `sat-state` | Issuance origin → interval start → length → output offset → current outpoint → optional retained creation intervals | Express ordering, fees and coinbase allocation in editable rules. Test split, merge, loss, unspendables and duplicate IDs. Check both lookup directions, address holdings, retained coverage per output and former 12/144-block recovery points. |
| 10 | Inscriptions · `inscriptions` | Witness item → instruction index → byte offset → envelope occurrence → reveal ID → count → content type → body | Start at 767430 on mainnet. Preserve repeated and nested occurrences and transaction-wide order. Check Lean and Full, blocks with no matches, private reveal-only lookups, missing content, verified holdings and restart. |
| 11 | Standard Districts · `bitmap-districts-standard-v1` | Original payload → parsed number → eligibility → winning reveal ID → rejection reason | Start at 792435. Read the original ASCII bytes, check media and height rules, then keep the first eligible registration. Compare district zero, duplicates, rejected claims and verified empty blocks. |
| 12 | Standard Parcels · `bitmap-parcels-standard-v1-replay` | Parcel number → district number → declared parents → winning parent → spend proof → target transaction count → eligibility → first winning pair | Compare retained Raw, TXID locator and TXIO proof routes separately. Check an extra parent, a different spender in the same block, a wrong count and a prior winner. Missing proof stays pending. Advance District and Parcel coverage together only on validated completion. |

## What the engine needs as each field arrives

1. **At Block hash**, separate the recipe definition from its indexed values. Run the same calculation in Table and in a bounded indexing job. Bind the result to its source, definition and coverage. Avoid storing a second copy of an identical verified value when an existing source can supply it reliably.
2. **At Transaction ID**, add reusable exact-value lookup across a saved field. Keep the full set of positions per key and a stable view while paging. Rebuild a damaged lookup from verified field data.
3. **At funding position**, join selected fields by shared position, parent/child position or a declared reference. A child keeps its original index after filtering. A total moves to its parent. A spending input keeps its own position alongside a reference to the earlier output. Never join by display row number.
4. **At live status**, add ordered updates to keyed state with atomic checkpoints and undo. Keep source events available independently. A caller can only conclude “unspent at height H” from complete evidence through H.
5. **At intervals and parsed data**, allow one source to emit several ordered results. Carry the original occurrence and parent path through parsing, filtering, saved fields and joins. Two identical pushes in the same script remain separately addressable.
6. **At claims**, expose evidence, reasons for rejection and unresolved dependencies as fields. Keep the protocol rules in editable definitions, including decisions about winners. If a result still relies on a private legacy operation, mark it blocked and name the missing general operation.

Only introduce a capability when the next field actually requires it. Check it against a second, unrelated use before treating it as a general function.

## Review checklist

Each field gets one review record. Save the exact recipe, helpers and runtime versions, the source network, chain and range, the legacy comparison, the observed result and any gaps. Use **proposed**, **calculated**, **persisted**, **compared** and **accepted** as distinct statuses. Record a blocked check with its reason. Stop at the current field for review before starting the next.

| Test | Evidence to bring back |
| --- | --- |
| Build from a blank Table | Formula text, dependencies, level, numeric or text type, units and the exact reference path. Demonstrate that a missing helper or dependency cannot change the result silently. |
| Compare with the release | Use frozen independent 0.7.9 data and a clean rebuild on the same chain. Compare field values, positions, reverse results, coverage and export records. Record mismatches separately from absent data. |
| Check the difficult rows | Begin with blocks 0 and 1. Add a real spend at 170, a block with 877 inscription matches at 792435 and the 3,113 transactions at 908657 as needed. Add constructed cases for gaps, conflicting branches, duplicate keys and empty results. Record which tests use constructed data. |
| Reopen and recover | Restart, pause and resume. Interrupt a write, remove an earlier segment in a test copy, alter a checksum and simulate a fork. Verify rollback or a clear rebuild requirement. A stale or partial index must identify its last verified point. |
| Check cost and usability | Record cold and repeat lookup times, bytes stored, peak memory, write rate and source reads. On desktop and phone, inspect the value and formula, sort, filter, page, navigate to a source and return. Prove the user can cancel a slow query. |

## Release-wide checks

Carry these checks alongside the relevant fields, then repeat them on the integrated build. One successful field cannot certify the whole app.

- **Explorer and navigation.** Check height, hash, block and transaction positions, TXID, input, output, address, historical references, transaction viewer, feed and mempool views, browser companion and deep links. Keep the sat page and both lookup directions usable. Respect the [current explorer decision](GATEWAY-ROADMAP.md) to keep automatic Bitmap name routing out of the core. Show saved relationship evidence in Table. Record this difference explicitly for review.
- **Setup, sources and privacy.** Exercise a fresh profile, skipped setup and an existing profile. Verify the selected Bitcoin sources, mounted Core and offline behaviour, storage location, source retention, cache limits, advanced settings and permissions. Browsing or selecting a definition must not silently start an indexing job.
- **Timeline.** Check dependency selection, start, stop, resume, origins, sparse backfill, reuse of compatible checkpoints, live following and a hard Out boundary. Verify exact range removal and dependent invalidation in disposable data. Partial coverage, checked empty results and unreadable history need distinct displays.
- **Content and exports.** Compare on-demand and delegated content, cache eviction and saved Full payloads. Compare committed Inscription, District and Parcel exports using native blocators and conventional IDs. Exports must respect lookup requirements without starting new indexing or fetching missing blocks. Keep recipe definition export separate from result export.
- **Data and recovery.** Inventory a frozen copy before any conversion. Use the [staging tool](080-MIGRATION-CLI.md) only for its supported sources. Compare each original and rebuilt store side by side, including sparse and continuous evidence, independent layer starts, missing segments and damaged records. Verify that rollback restores the former selection and the original files are byte-identical. Any proposed switchover needs a separate review.
- **Legacy availability.** Check older Standard evidence, Canonical generations, experimental chains, Terrain, custom profiles and historical numbering under their original rules. Keep deferred Satline tracing, Bitmap Chains and Gateway peerhood disabled. Do not equate saved traces with live ranges. Keep the private inscription locator optional.
- **Final acceptance.** Walk through the [release test record](https://github.com/Blockamoto/gateway/blob/v0.7.9/docs/TESTING-0.7.9.md) on a clean install and a separate upgrade copy, including restart, settings and updater behaviour. Record each feature as matched, intentionally different, blocked or untested. Measure large runs and full-history replay separately from fixture checks. No publication or profile replacement is part of this plan.

## After 0.7.9

Return to the [remaining examples](TABLE-RECIPE-INVENTORY.md#later-examples) in dependency order. Start with counters and allocation, then marked ranges, metadata and message parsing, followed by activity, balances and protocol-specific examples. Restore a recipe only when someone can rebuild it from the same field, function and formula tools available to everyone. Keep unsolved cases visible in the inventory.
