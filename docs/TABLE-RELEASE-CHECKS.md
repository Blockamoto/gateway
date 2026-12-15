# Gateway Table · experimental preview checks

Use the [portable walkthrough](TABLE-INDEXING.md), [clean checkout checks](TABLE-OFFLINE-TESTS.md), [field plan](TABLE-PARITY-PLAN.md) and [46-example inventory](TABLE-RECIPE-INVENTORY.md). This is a development checkpoint. Full Bitcoin body replay and release approval remain open.

## Laptop scan checkpoint

Use the [fixed-range instructions](TABLE-TIMELINE.md#run-a-long-scan-on-windows) before a long run. The Windows preview has three separate kinds of evidence.

| Check | What it establishes | What remains open |
| --- | --- | --- |
| Cold restart and independent replay of a running block field over heights 0–90,000 | The sum of the heights reached 4,050,045,000 across three saved results. The interrupted pass resumed from its checkpoint. A fresh replay from Genesis agreed. | These are real headers. A running total of outputs still needs the transactions. |
| Early mainnet blocks 0–170 | A transaction-dependent total gave 100 BTC in block 170 and 8,600 BTC through it. Saved amounts stayed searchable after the source blocks were withdrawn from a test profile. | Full-chain body and balance replay, reorganisation handling and sustained throughput. |
| Secondary catalogue and exports | The directory benchmark covered 1,048,576 synthetic entries. A separate 515-height HTTP run checked updating a partially built lookup and reopening it. The browser compared 22 filtered matches over three pages with JSON and CSV. | A million directory entries are not a million full block bodies. A broad search can still time out. Exports are bounded. |

The [offline checks](TABLE-OFFLINE-TESTS.md) and the connected tests use separate disposable profiles. A focused pass cannot substitute for the full suite, a second Windows machine, installer and upgrade testing, or an independent release review.

## One function list

- A blank recipe shows 48 built-ins. Desktop and phone browsers opened each definition read-only, saved 48 editable copies and checked names, call links, descriptions and fingerprints. The worker ran another set of copies with all calls redirected to copies.
- Adding any single field from the library leaves personal functions unchanged. A recipe with all 110 supplied formulas has room for 18 more definitions.
- [Previous Table exports](../testdata/table-previous-functions.json) cover an unchanged Script type and an edited function with a naming conflict. The old version of the complete library also opened with zero extra functions. A browser autosave remained intact on open. Editing a description outside Gateway caused import to stop before replacing the active recipe.
- The connected restart checks at 1,360 and 320 pixels verified 173 output rows from saved Bitcoin data. A saved result using the previous bundled functions was refused until recalculation. These checks used disposable profiles and touch emulation for the narrow layout.

## Function fingerprints and shared formulas

- The engine tests change each of the 48 built-ins in isolation. Changes reach callers through other functions and through named fields. The Genesis test covers a changed double hash with unchanged formula text. Unrelated formulas keep their identities.
- The seven length expressions now measure the CompactSize prefix with one function. The two downstream block totals inherit the final transaction test from Block stripped bytes. Ordered, reversed and filtered comparisons include 3,139 transactions in the public block at height 792,435.
- Desktop and narrow browser checks opened earlier workbooks for editing, checked the current export against the library, rejected an altered formula or description and preserved edited upstream conditions. Connected Windows runs at 1,360 and 320 pixels saved all 65 optional fields, restarted without source blocks, replayed 173 outputs, and rejected a previous-generation workbook presented as a saved result. The last check substituted the catalogue response in an isolated browser.
- Portable recovery used a disposable profile for six launches. It checked stale definitions, corrupted content, incorrect values with recomputed checksums, a missing header and recovery. Saved state tests also cover changed nested helpers, a 513-block continuation and an unrelated function edit.

## Field library

The [field catalogue](TABLE-INDEX-FIELDS.md) lists 65 optional formulas across five groups. All 48 built-in functions appear in **Functions** before any field is selected. [The mapping to 0.7.9](TABLE-079-FIELD-AUDIT.md) covers the 11 index and service families. Adding these fields leaves the existing historical calculations separate.

- Individual additions, linked fields, matching definitions, conflicting functions, capacity and export round trips passed. The standard offline suite ran 19 JavaScript scripts and 113 Go tests.
- On connected Windows builds at widths of 1,360 and 320 pixels, a fresh recipe selected Destination with its dependencies, then imported and exported all 65 fields. A restart in a new browser with the test source blocks withheld replayed the saved calculation for blocks 0–170. All 173 output rows matched without new block downloads. The narrow test used an emulated touch viewport.
- In the archived block checks, 7,894 output scripts included 29 without a standard destination. The transaction and reveal checks covered 3,139 transactions, 12,756 witness items and 877 reveals. Issuance tests cover all 33 positive subsidy eras. These are bounded checks. Full body replay and serving validation remain open.

## Rolling Live windows and Raw blocks

[Choose retention on the Timeline](TABLE-TIMELINE.md#choose-what-to-retain). The [retention review](TABLE-RETENTION-DESIGN.md) distinguishes keeping the latest heights from preserving references to current outputs. The [validation review](TABLE-NODE-VALIDATION-AUDIT.md) explains why Bitcoin peer serving stays off.

- A connected 320-pixel browser on Windows followed a real peer announcement from 980191 to 980192. The original blocks, output amounts and a custom next-height formula kept 1, 2 and 3 heights respectively. All three moved past Global Out. The folded tracks were checked separately because mixed ranges need separate progress. After shutdown, all three reopened with zero new downloads. In another run the tip advanced between launches and the second launch fetched only the new block.
- The desktop version saved those windows at 980193 with two downloads. Raw bytes matched the selected header. Amounts and the custom formula used separate sources. The restart fetched no new block.
- Focused tests checked wrong-owner receipts, repeated arrivals, shared chunks, missed file notices and interrupted releases. A full 4,096-receipt fixture at the storage limit replaced the expiring receipt and preserved the other 4,095. Checking this many receipts took about 16 seconds on the final isolated Windows run. An earlier sequential implementation timed out under load. Treat a full catalogue as a stress case. The test does not establish sustained throughput over the whole chain.
- A phone width here means a touch-enabled desktop browser. This is a private preview. Long-duration replay, physical mobile testing and production readiness are separate checks.

## Connected Timeline checkpoint

The [field controls](TABLE-TIMELINE.md) were tested in separate Windows profiles with Bitcoin peers and header sync enabled. The desktop and 320-pixel phone layouts indexed amounts and locking scripts from the same recent block with one peer download. A restart read those fields without another download. In the follow test, scripts advanced from height 980186 to 980187 while a fixed amount track stayed at 980186. A tip in this report identifies the test data, not the current network height.

- The focused recovery suite passed 15 JavaScript scripts and 101 Go tests. Separate historical checks passed for six cases covering competing headers, long header ranges, original positions, witness data and backfill. The two sets overlap.
- Tests with delayed change notifications now reject a changed small source or changed preceding Find chunk, including Live data. Direct reads cover the current page and its preceding boundary on larger runs. A silent change further away in a large archive can still require a complete recheck. See [the indexing guide](TABLE-INDEXING.md).
- Nine package checks passed. Connected packaging is opt-in with `--connected`. It leaves serving, discovery on the local network and automatic raw block caching off. The profile used for a connected test must be disposable.
- These checks exercise data availability, recovery and consistency with selected headers. Full transaction and script validation, full-chain body replay, the complete Go suite and independent release review remain open.

## Earlier local test status

The isolated checkout passed eleven JavaScript scripts and 56 Go tests. An expanded local run with archival inputs passed 74 focused Go tests and skipped three disabled features. These selections overlap. The Windows portable executable passed the strict asset and cold restart checks. The compact ZIP rebuilt byte for byte with the same neutral source path, toolchain and archive name. See [the build instructions](TABLE-OFFLINE-TESTS.md) to avoid embedding personal folder names in executables.

The unrestricted Go suite is still red. It stopped in `TestIndexLayoutPersistsAcrossPortsWithoutChangingIndexing` on both the development build and parent `97f5960`. They shared 154 failing top-level tests. One additional test requested the retired Alchemy script. Its updated check passed for active Table assets and verified the old routes stay closed. The broad suite did not complete, so no success is claimed for its remaining tests.

## Interpreting the results

- A formula in the workbook describes a field. Indexing and saving its values require an explicit action. The Timeline reports saved coverage separately from selection.
- A local **header** establishes a block reference. A header cannot supply transaction count, transaction positions or spend evidence.
- A saved **field interval** gives coverage for the fields actually saved. A later range can support a positive match, while absence of a spend in that range cannot establish that an output is still unspent.
- A calculated **snapshot** is tied to an end height, block hash, source revision, runtime, recipe and result digest. Replaying is explicit. A missing field, changed source, damaged calculation or incomplete registration history must remain distinguishable from zero matching rows.
- A long run saves independent chunks. Fixed running fields on Blocks can carry checked progress across multiple results. Standalone calculations and state recipes still have per-result limits. A complete long run of headers cannot stand in for a continuous UTXO or address index.

## What has been checked against the earlier release

These are the eleven 0.7.9 families. The field plan splits TXIO links and its optional layers into separate work items. Numbers in the second column identify historical examples in the inventory. They describe capabilities independently of the old Alchemy UI.

| Family | Examples | Evidence | Remaining checks |
| --- | --- | --- | --- |
| Headers | 1, 3 | Seven pinned hashes against the earlier helper. Verified 979,013 selected headers through 979,012 including each header field, predecessor and double hash. Reopened after interruption, then checked all chunks again after a cold restart. | Different valid headers at one height exercise stale selection. Test a live reorganisation with competing body histories. |
| Raw blocks and fields | 2, 4 | The Bitcoin grid exposes 45 formulas across six scopes, including a separate Header section in the block scope. Block 908657 reconstructed 1,569,487 bytes and 3,113 transactions from a saved complete selection with the external body removed. Incomplete witness data stayed unavailable. | Measure sustained throughput and storage for complete witness history. |
| Transaction locator | 5 | Checked original transaction positions, all transaction formulas at 908657, spend lookups and off-page order. | Cross-chunk and historical duplicate transaction IDs need a complete lookup test. |
| TXIO links, amounts and scripts | 6–8, 10, 11, 35 | Found the funding output in block 9 from the spend in 170 and traced back. Independent backfill retained the link and field coverage after restart. | Complete historical lookup under chain changes and interrupted multi-range fills. |
| UTXO set | 9 | Snapshots compared at 0, 1, 9, 169 and 170. 171 live outputs at 170, including the effect of removing the block 9 output. Checked missing history, duplicates, a same-block spend and bounded undo. | Full history including the real duplicate-ID exceptions, incremental checkpoints and recovery beyond the undo window. |
| Address history | 13 | The example keeps payment and spend records. The early range and constructed script cases exercise destination grouping. | Sparse and full history agreement for later script types across a long range. |
| Current addresses | 12 | Aggregate currently live values by destination. The 0.7.9 reference checks compare the early checkpoint results. | Check later address forms, restored state and balances through a real fork. |
| Sat ranges | 14, 15 | Five checkpoints and 344 sample lookups. Trace the split from 9 to 170 in either direction. | Complete issuance, fee, missing subsidy and fork histories across the chain. |
| Inscriptions | 17, 21 | Matched 1,011 reveal records with the 0.7.9 helpers. Identity includes the original script occurrence. | Continuous positions after transfers, numbering and live ownership remain open. |
| Standard districts | 18 | The editable rule found the first registration of district zero at 792435. | Full first-winner history and registry recovery. |
| Standard parcels | 19, 22 | The archived parent and eleven positive spends check out. The claim at 843701 stays pending because earlier winners cannot be excluded. | Continuous parent and claim history plus target evidence. Never promote a partial match to ownership. |

## Other examples

- **16, 39–43.** Editable counters, distributions, range movements and marks exercise split, merge, fees and ordered traversal. The tests compare eight configured orderings. A bounded example does not establish a permanent live service.
- **23–28, 33, 45 and 46.** See the [twelve parsed-record examples](TABLE-MATCH-REVIEW.md) for real and constructed matches. These report candidate fields. A match alone cannot establish settlement or a token balance.
- **20, 29–32, 34, 36–38 and 44.** Further district-chain behaviour, protocol decoding, numbering and token accounting remain outside the demonstrated parity. No specialised explorer routes were added to simulate them.

## Reproduce and challenge the checkpoint

1. Run [the clean checkout suite](TABLE-OFFLINE-TESTS.md). The compact sample contains all 171 public blocks from Genesis through 170. The larger Windows profile adds eleven full blocks and a separate local header snapshot. Keep that profile and any user settings outside Git.
2. With a temporary portable copy and source fields saved over 0–170, run `node scripts/test-table-calculations-browser.js http://127.0.0.1:PORT --temporary-profile`. It compares height and hash references, rejects an anchor past the end, saves, reloads, replays and traces a movement both ways. Run `scripts/test-table-download-browser.js` with the same arguments against a **different disposable profile** with headers through at least 600. The download test replaces its source selection.
3. To challenge a long header run, see [the full header check](../scripts/test-table-full-headers.py). Supply a temporary local URL and the independent Genesis-first header file. Stop it part way, restart the same portable profile and continue. Restart again and use `--verify-only` to recheck each chunk and compare every record without adding new chunks.
4. Release gates still include continuous body and state replay, durable cross-range calculation checkpoints, resource measurements, recovery from deep reorganisation and testing the Windows package on a second machine. The UI is a local test build. No live release, peer publication or migration of installed profiles is part of these checks.
