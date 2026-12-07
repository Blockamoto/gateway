# Review after the first Collections checkpoint

The first preview can find saved rows and follow them to their Bitcoin coordinates. The next pass focuses on what happens when the data changes while someone uses that view.

1. Keep pagination tied to one saved result set. Test forward, backward, search-to-detail and interrupted scans. If the underlying range changes, discard the page and offer a fresh search. A partial range still needs explicit gap reporting.
2. Review historical balances and checkpoint holdings against broken prior state. A current header alone cannot verify preceding changes. Test missing, corrupted and disconnected inputs and ensure incomplete results cannot appear final.
3. Make the read-only migration inventory identify individual legacy definitions and custom profiles when the files contain sufficient evidence. Distinguish observed metadata, inferred mapping and verified staged data.
4. Recheck navigation and scan time using the same sparse and two-block fixtures. Serve the next experimental build only after the new cases and existing checks pass. Keep the previous preview available through validation.

## Second checkpoint

- 70 focused Go tests passed. A missing, corrupted or independently rewritten earlier unit invalidates fresh position and holdings checks. A signed page continuation reuses a previous verification for up to five minutes, subject to the selected header and checkpoint remaining current.
- The compiled offline client accepted 46 drafts, retained an unsaved draft when returning from empty Collections and produced the expected three Fields results at Genesis. Edge passed collection, balance, spend, sat and top-bar navigation checks at 1290 and 390 pixels in a separate seeded profile. Mocked requests covered interrupted navigation, page expiry and restart.
- The sparse 6,150-row fixture took 307 ms on a cold miss, 31 ms on a warm miss, and 56 ms on a warm paged hit. Spend-link misses took 200 ms and 21 ms. These single observations include local machine load and do not predict full-chain performance.
- [Migration inventory](080-MIGRATION-CLI.md) separates the 26 definitions, profile instances, observed paths and evidence for checkpoints. Derived legacy state still needs independent verification before conversion. No installed data was touched.

## Next review

Measure where large searches repeat work. Keep the earlier-history check on fresh queries and make lengthy verification visible and cancellable. Confirm active searches cannot replace newer requests. Keep full historical parity and migration recovery on the roadmap until backed by repeatable evidence.

## Third checkpoint

- 75 focused Go tests passed. The same page of the 6,150-row fixture required 18 candidate digest-page reads on a fresh lookup and zero on a pinned repeat. Both paths still checked coverage and materialized the requested source row. Damaging an auxiliary page caused one pack to rebuild. This measures reads of the search pages only.
- Table can return to the verified first page within the original five-minute window. Balances can move back without recounting changes. Completed balance cursors expire after three idle minutes and only the two most recent idle sweeps are kept. Unknown or stale data still requires a new check.
- The compiled client accepted all 46 presets. Edge at 1290 and 390 pixels passed cancel and retry against a delayed holdings request, the two-block fixture and position navigation. Separate simulated 101-holder tests covered going back, returning to the first page and recovering from expiry.
- The read-only migration comparison checked frozen transaction and spend receipts, reported a missing body as a gap and rejected a rehashed incorrect transaction ID. The separate block 170 fixture compared its non-coinbase spend after reopening. Continuous legacy chains and acceleration files remain outside that evidence.

## Next review after serving

Check address and spend resolution when a funding block exists in only one index. Compare transaction IDs, values, scripts and direction against the retained source, keeping missing evidence unknown. Review the cost of range scans on denser data and whether keyboard navigation stays in the active results after a page change.

## Fourth checkpoint

The [Spend links workflow](ALCHEMY-COLLECTIONS.md#spend-links-and-sats) now supports a separately chosen funding recipe. Its coverage starts with its own saved data and ends at the spend or query ceiling. A verified value is useful even when the primary spend window excludes the original transaction. It cannot establish unspent status.

- All 77 focused Go checks passed. The compiled preview accepted 46 recipe drafts. The browser checks ran at 1290 and 390 pixels.
- A synthetic input at height 101 resolved the block-one payout and script from another revision. Reversing the order of the two output rows still selected 123 sats at output one. Missing evidence returned unknown, and ambiguity, stale headers and conflicting values failed the lookup.
- The offline browser fixture now uses three recipes. An input-only query over block one found the Genesis amount and script in a separate output recipe. Each source displayed its own range. A substituted funding revision was rejected. Keyboard tests covered forward, reverse and expired-page navigation for saved rows and balances.
- This is a query-time join on Bitcoin positions. It does not establish arbitrary joins over custom data, parity with all historical spend stores or full-chain performance.

## Next review

Investigate resolution from the top bar when several recipes cover the same transaction. Check how repeated transaction IDs, filtered sources, gaps and competing saved positions are shown. Measure cold and repeat searches at higher density. Preserve evidence about which revision supplied an answer, especially if the original block is absent.

## Fifth checkpoint

- The saved transaction fallback used to stop at the first qualifying row. It now groups all checked collections by block and transaction position. Each match retains its recipe, revision and collection. A disagreement about a block hash at a shared height blocks navigation. Incomplete sources are identified, and each collection preview is limited to 200 positions.
- A deterministic fixture with two occurrences and 1,025 outputs per occurrence returned two positions. The distinct lookup read two candidate digest pages compared with six for the unchanged row lookup. A pinned continuation read zero candidate digest pages. This does not measure total disk I/O or full-chain latency.
- All 79 focused Go checks passed. The compiled Edge checks at 1290 and 390 pixels used three real saved recipes for one Genesis position. A mocked second occurrence remained separate. Simulated conflicting hashes removed the position buttons. The clean preview accepted all 46 presets. The standalone source checks also covered cancellation, malformed coordinates, unavailable sources and truncated results.

## Next review

Review how the app handles a saved position when its raw block is unavailable. Check whether a user can still reach the saved fields, which data is available in Table and whether returning to search preserves the original selection. Keep source-revision and header checks on every jump. Measure the work of searching multiple large collections before adding further caching.

## Sixth checkpoint

Saved transaction searches previously offered a Bitcoin position plus a collection-wide query. The position could require the original block. **Saved values** now reads the exact transaction within the chosen collection. Each page checks the revision, result identity, current block hash, transaction ID and index. The search stays mounted behind the dialog.

- 80 focused Go tests passed. The position test included sparse transaction indexes, mismatched evidence, a payload claiming a different transaction ID, large integers, pagination and a changed header. The compiled offline client accepted 46 presets.
- Edge at 1290 and 390 pixels opened saved values from Collections and the native lookup fallback. The test repeated in an isolated profile with headers and saved recipe data only. No raw body or navigation request was needed for the detail view. Omitting the shared Block DEX pages in an earlier fixture correctly prevented reading the values. These pages are required by the saved receipt.
- The standalone dialog test checked keyboard focus, source changes, a delayed response, a wrong result ID, changed page signatures and stale-page errors. The display still limits long values to a 4 KiB preview. Full-chain performance and general legacy migration remain unverified.

## Pass 7 · Shared field recovery

- Saved reads identify the affected height, Block or Range pool and whether the page is missing, damaged or unreadable. The recovery guide distinguishes shared fields from raw blocks. Repair remains manual. A fresh search checks the size and timestamp of shared packs before reusing counts. Returned rows still require digest verification. A same-size alteration with a preserved timestamp on a skipped page can evade this fast check.
- 82 focused Go tests passed, including missing, truncated and checksum-damaged pages in both pools after warming a negative search. The offline build accepted 46 presets. At 1290 and 390 pixels, Edge passed with two raw blocks, with only saved fields, and with missing shared pages. The incomplete fixture showed recovery guidance without an absolute path or repair request. Restoring matching field files to the stopped disposable copy recovered both expected rows without raw blocks. Continuous legacy indexes and full-chain parity remain unverified.
- The new BenchmarkBCollectionSearch compares serial searches across 64 synthetic source transactions. With 12 collections in a single recipe, a warm hit allocated about 55 MB versus 7.34 MB for 12 single-collection recipes. Median elapsed times on the busy test host were 1195 ms and 481 ms respectively. This is a diagnostic comparison, not a release threshold.

## Pass 8 · Grouped transaction searches

Exact source TXID searches now share the selected-chain scan across up to twelve collections from one revision and range. Readers retain one decoded height at a time. Cold sidecar generation and result materialisation each share reads across sibling collections. Every collection retains its own counts, paging identity and saved units. A failed group falls back to individual searches unless cancelled. Missing or truncated recipe result packs identify the affected height without exposing a filesystem path.

Three runs of three searches each with 64 synthetic transactions and 12 collections yielded these medians on the same Windows host. Allocations are cumulative bytes per search. Times exclude network and browser work.

| Search | Serial | Grouped | Allocated, serial | Allocated, grouped |
| --- | ---: | ---: | ---: | ---: |
| Build indexes, no match | 862 ms | 297 ms | 56.40 MB | 5.75 MB |
| Warm, no match | 288 ms | 45 ms | 1.37 MB | 0.41 MB |
| Warm, matching | 477 ms | 70 ms | 56.11 MB | 4.98 MB |

84 focused Go tests passed. Grouped and individual results agreed across partial ranges, absent witness rows, repeated IDs, paging and invalidated headers. The browser unit test covered 28 collections in five requests and cancellation during fallback. The compiled client accepted 46 drafts. Edge at 1290 and 390 pixels verified one grouped request per multi-collection recipe, duplicate positions, hash conflicts and drill-down both with and without raw bodies. These small fixtures do not establish full-chain throughput or migration parity.

## Pass 9 · Continuous 0.7.9 transaction locators

The offline comparison now reports the continuous transaction chain separately from sparse transaction and spend receipts. It walks backwards with bounded memory, checks each dependency and header, verifies ordered TXIDs against the Merkle root even without a retained body, and compares the exact staged positions where available. The head commitment pins the linked evidence. An absent or cleared head gives no evidence from orphan files.

The test fixtures cover complete and partial overlap, mixed legacy and newer records, bad layouts, incorrect dependencies, missing and corrupt predecessors, and rehashed wrong IDs. The compiled command reported two legacy heights and no overlap when both raw bodies were absent. It rejected a missing predecessor. Both the source and stage remained unchanged on success and failure. 85 focused Go tests passed. The compiled offline preview accepted 46 drafts and passed Collections checks at 1290 and 390 pixels. No installed index was converted. The check scales with the number of saved blocks and transactions. Full-chain timing and reverse-index parity remain unknown.

## Pass 10 · Continuous 0.7.9 spend evidence

The offline check now follows native spend checkpoints and verifies the V3 translation even where a block body is missing. The report separates matched outpoints from resolved funding positions and declared output layers. Legacy records without origin tables cannot prove a transaction inventory on their own. The reader avoids a repeated pending-list scan for every V3 input.

The compiled command checked linked headers without retained bodies and rejected a missing predecessor and a missing translation. Both directory trees stayed unchanged. Frozen coinbase records covered zero spends. The block 170 test matched the actual input with an unresolved funding position and rejected a changed previous TXID even after recalculating the checkpoint hashes. The compiled Collections tests passed at 1290 and 390 pixels. All 86 focused Go checks passed and the preview accepted 46 drafts. A separate legacy TXIO run had 2 passes and 17 failures. The previous checkpoint reproduced all 17 with identical diagnostics for disabled consumers and unavailable catalogue entries. Full-chain parity, acceleration files and automatic cutover remain unverified.

## Pass 11 · Independent output values and scripts

The offline comparison now checks output amounts and exact scripts from continuous spend records, later enrichment and independent sparse receipts. It groups references by page within each batch and checks repeated fields for disagreement. The report distinguishes page integrity from comparison against retained bodies. Where no output inventory exists, authenticated references alone cannot establish completeness.

All 89 focused Go tests passed. Cases include a real block-one output, zero sats, empty scripts, conflicting rehashed records, broken positions and receipts without spend links. The compiled command rejected missing or damaged dependencies without writes. Collections passed at 1290 and 390 pixels and the new offline preview accepted 46 drafts. No installed data was converted. Earlier disabled-catalogue failures, full-chain timing and automatic cutover remain unresolved.

## Pass 12 · Reverse transaction lookup sample

The offline comparison checks up to 16 retained positions across legacy and packed transaction search files. It reports exact positions, gaps and the total eligible count. Duplicate transactions at different heights remain separate. An old fork alone cannot satisfy a query. A valid row no longer hides an identical commitment and ordinal with a conflicting height.

The 92 focused Go tests passed, including a 3,000-position selection bound, duplicate TXIDs, missing files, mixed layouts and conflicting rows. The compiled command passed seven cases including a retained Genesis lookup and a validly rehashed wrong ordinal. Source and stage stayed unchanged. Four additional packed-locator tests failed with the same disabled-consumer diagnostics on the previous build. The compiled offline preview accepted 46 drafts and Collections passed at 1290 and 390 pixels. This sample cannot certify the complete reverse index or the active-height mapping. No installed profile was migrated.

## Inline Collections and automatic glassware

Table now offers Bitcoin and Collections as sources. Only one recipe output supplies rows at a time. The UI uses the producer path to label Records, Aggregates and State. The two-block offline fixture returned one 5,000,000,000 sat total per block. In the compiled app, Edge at 1290 and 390 pixels passed source switching, restored filters with no stale rows, missing coverage, cancellation, balance and sat checks, spend links, transaction lookup and position navigation. The transaction jump initially left the wrong source active, and the split view squeezed the selector. Both cases passed after correction. Separate editor tests verified three sealed shapes in Overview and Collect and unchanged recipe text. The seven compiled migration cases passed again. No stored format or migration behavior changed.

## Active-height review brief

Check the separate active-height table against the actual linked commitments. Read its acknowledged prefix once, verify SHA-256 and per-slot CRCs, then compare each selected slot during the backwards walk. Keep absent legacy tables distinct from damaged receipts, handle a nonzero start and a stale suffix after rewind, and record how much was checked. Test a wrong interior commitment with a valid CRC and recomputed receipt. Keep both profiles unchanged and avoid live repair or cache writes.


The read-only comparison verified legacy, packed and spender tables from a nonzero start, reported an extra slot after rewind and rejected incomplete pairs, damaged data and a rehashed interior mismatch. It reads each table once without using the live repair cache. All 16 top-level migration tests and nine compiled CLI scenarios passed. The clean offline preview accepted 46 recipes and the empty Collections link returned to Alchemy. No changes to the Table UI or installed profiles were required.

## Continuous funding review brief

Inspect the funding coordinates on continuous spend records. Where the staged profile has the referenced block, compare its transaction ID and output bounds with the declared position. Count independently matched and unverifiable positions separately. Test a valid outpoint with a wrong height or transaction index, a missing funding body and an earlier transaction in the same block. Prefer bounded reads grouped by funding height, keep the comparison read-only, and never turn missing evidence into a verified balance. Review how the result is explained in the CLI alongside the existing positional coverage counts.


The comparison now counts matched and unavailable funding positions separately from inputs without a position. A block 170 fixture with an unavailable funding block kept its matched spend and reported one unavailable position. A rehashed bridge pointing the same outpoint at Genesis failed against the staged block. Synthetic tests checked reuse of earlier transactions within a block, one inventory read per distinct external height per spending block, missing bodies, out-of-bounds positions and read failures. All 18 top-level migration tests and nine compiled CLI cases passed. The offline app validated 46 recipes and the empty Collections route opened Alchemy. The fixture does not authenticate the missing block or provide a full historical replay.

## Sparse funding review brief

Apply the same funding checks to sparse spender receipts. Share the grouping and comparison implementation, preserve independent sparse value and script coverage, and expose separate sparse counts. Avoid reading the same body repeatedly when many spending blocks reference it. Bound any cache by memory and keep it local to one frozen comparison. Check two different spend heights, missing funding, read errors, conflicting coordinates and unchanged source and stage. Recheck Table navigation after a failed lookup and document remaining limits for duplicate IDs.


The sparse comparison reports unresolved, unavailable and matched inputs independently of the continuous layer. Its source and stage hashes stayed unchanged on success and conflict. Block 170 provided the spend. The matched case uses a synthetic funding inventory because the fixture lacks the original block 9. This does not prove duplicate-ID spendability. Two spending heights sharing a funding block required one read. Each comparison layer retains up to 128 inventories and 65,536 summaries in total, with eviction and no negative caching. The 19 top-level migration tests and nine compiled CLI cases passed. Two targeted tests passed again with the directory hash assertions. Desktop and narrow paging, stale result recovery, cancellation and saved details passed. The compiled preview validated 46 recipes, switched Table sources and opened Alchemy from empty Collections. Bitcoin peers were connected and header sync was current. No installed profile was used.

## Table coverage review brief

Bring coverage evidence into Table before the user starts a long lookup. When choosing a saved recipe, distinguish an unrun recipe from saved ranges, known gaps, truncated coverage and unreadable metadata. Never imply complete field coverage from recipe metadata alone. Keep actual query results authoritative and avoid new large scans, stale labels after changing selections or extra horizontal overflow. Verify failed lookups, source switches, keyboard navigation and small screens. Continue to treat legacy parity as partial while full reverse coverage, historical replay and duplicate-ID spendability remain unverified.


Table now distinguishes the bounded recipe listing at open from checked query results. The prior implementation could choose the last *listed* height for a balance or sat snapshot when the listing was incomplete. The new view requires a specific height in that case. The isolated Edge tests covered missing, partial, contiguous, unreadable and gapped coverage, source changes, keyboard interaction and explicit block zero at 1290 and 390 pixels. The fixture observed one registry request and no extra scans before Show. The compiled two-block tests also passed at both widths, including cancellation, lookup, balances and position jumps. All 46 recipes and nine migration CLI cases passed. Peer sync was current in the clean preview. No migration format changed.

## Next review

Saved vial reuse still shows a generic input shape in Overview and Process even for a saved aggregate. Show where an input came from, beginning with an expandable, read-only description of the pinned source, recipe, collection and selected field. Verify the revision before describing the producing steps. Distinguish a missing or changed source from a new revision with the same name. Reuse the available recipe catalogue, keep drafts and fingerprints stable, avoid circular traversal and never substitute a different revision. Verify an ordinary source, an aggregate and a projected field, then recheck keyboard and narrow layout. Keep the known historical migration limits visible in the roadmap.

## Saved input review

Overview now leads to the same source details as Process. Discovery reuses the Process or library listing and reads only the direct source branch. The isolated browser verified an ordinary field, aggregate, projected balance field, replacement revision, missing producer, keyboard access and unchanged downstream text. The compiled portable app saved an output total by transaction, reopened that input in a new block sum and displayed its original aggregate shape and producing branch at desktop and phone widths. All 46 preset validations and nine 0.7.9 migration CLI cases passed. No chain replay, recovery format or profile migration was performed. Six legacy sparse-index tests still fail at the disabled consumer guard. Do not enable those consumers in production to exercise fixtures.

## Next review

Investigate the six legacy sparse-index failures with a frozen, isolated fixture. Establish the exact failing publication boundary and separate legacy record construction from current release admission. Prove that a disabled track still cannot publish and that migrated sparse history preserves missing heights and rejects contradictory evidence. Recheck active-chain recovery before claiming parity. In the editor, verify that a failed source refresh cannot leave a stale producer shape or an apparently valid replacement selected.

## Unified Table review

The compiled two-block demo checked an amount, transaction sum, block sum and UTXO event side by side at desktop and phone widths. The snapshot after block one showed a single 5,000,000,000 sat output. The picker tests covered five levels, duplicate positions, reordering, revision changes and mismatched transaction IDs and block hashes. All 46 preset round trips passed. Two external-fixture browser scripts were syntax checked only. This does not establish full-chain parity.

Next measure reads per visible column on dense pages, including mixed coverage. Preserve the distinction between no match and no index. Keep the separate legacy fixture investigation above open. The older positional inscription suite still encounters disabled consumers.

## Visible column reads

A 30-block fixture with three independently selected recipe columns and alternating gaps reproduced 180 saved-page requests (90, 60, 30). Keep the cells and in-flight reads of unchanged columns on the same rendered page. Cancel removed columns and always recheck on explicit refresh, navigation and recovery.

The desktop and narrow fixtures now issue 90 requests (30 per column). Hiding the middle column costs zero reads, restoring it costs 30, and refreshing rechecks all 90. Missing coverage stays distinct from a checked position with no result. Nested recovery and saved bottle tests passed. These counts measure browser requests, not physical disk reads. No changes to the legacy migration format.

Next review the cost of one request per visible block and whether adjacent heights can be read in a bounded batch with independent revision, coverage and block checks. No change to the open legacy sparse-index failures.

## Bounded block reads

The block grid now requests up to ten visible heights per recipe column, preserving display order. Each cell still needs its own selected header and authenticated result. The service checks the revision and chain again before returning values. Two block-level rows suffice to detect duplicates, with the total retained. Oversized pages use the original single-height read.

The same 30-height, three-column fixture dropped from 90 to 9 initial requests at both widths. Tests cover mixed coverage, changed revisions, pending header recovery, oversized results and a malformed nested row. Fourteen focused Go checks and nine compiled migration checks passed. In the portable two-block fixture one visible column used three requests for 30 heights. Opening the block and transaction triggered a second set of three. The joined amounts, 28 unindexed cells and block-one UTXO snapshot agreed at both widths. These are request counts only. Full history and disabled legacy consumer parity remain open.

Next trace that second refresh through Table and Timeline. Preserve all coverage, visibility and recovery checks, and coalesce only proven duplicate reads. Compare a sparse page against the same page after an index publication and a replaced block.

## Block focus review

A compiled browser trace isolated the extra three requests to the Explorer confirmation after selecting an already visible Table block. For an idle, healthy workspace with retention off, re-read the Bitcoin page on that confirmation. Reuse joined values only if the selected hashes and visible page still match. Explicit refresh, active work, external navigation, retention, visibility restoration and run completion keep their full checks.

On the 30-height compiled demo the per-block column used three batch requests both before and after expanding block 1 and transaction 0, previously three then six. Desktop and narrow layouts preserved the four matching amounts, 28 uncovered blocks and UTXO snapshot. Tests replaced a block anchor and filled one gap while leaving another unindexed. Workspace, nested recovery and nine migration scenarios passed. This is a browser request measurement, not a disk benchmark.

Next review the gap between a long-running recipe publishing a block and the matching Table cell becoming visible. Test mid-run publication and an interrupted run without refreshing every column on every poll. Legacy sparse-index parity is still open.

## Published recipe rows

An active consumer can advance independently of Bitcoin header and body coverage. The Table controller now treats a changed checkpoint as a hint to read the relevant visible positions. Each read still requires the selected revision and block hash. A replacement or rollback rechecks earlier positions. Unchanged polls do no extra work. Earlier requests can only update their detached cells.

At 1360 and 390 pixels a second client started a two-block run while the compiled Table displayed 30 unindexed cells beside another recipe. Both values appeared on the next progress observation with one saved-field request for that recipe only. The other 28 heights stayed unindexed. The fixture tested repeated checkpoints, advances, rollbacks to before Genesis, an out-of-view update, a replaced block and partial publication. Workspace polling, recovery, the joined UTXO view and all nine migration CLI scenarios passed. The compiled run was short. Sustained concurrent indexing and legacy sparse parity remain open.

Next hold a read across a rewind and a second publication. Check stale-response isolation, hidden rows, long-running progress, and any redundant network work queued during fast updates. Verify the earlier sparse-index fixtures separately without enabling disabled consumers.
