# RC10 consolidation audit

**Historical review.** See [RC10 Storage 4](RC10-STORAGE.md) for the implemented changes and new measurements.

23 December 2026 · Gateway 0.8.0 RC10 · Client `c4f84437` · Review only

**Keep the six core Timeline tracks. Give each stored fact a reason to exist.** The 15 internal items in the inventory reduce to three questions. Several are calculations or parts of the same lookup.

| Question | What the user sees | What Gateway needs |
| --- | --- | --- |
| Which block belongs here? | Block Headers | The header at this height. Gateway can derive the block hash. |
| Where are its bytes? | Raw Blocks | The original bytes, a location by height, a fallback by hash and a summary of saved ranges. |
| How do I follow a transaction? | Transaction Locators, Input Locators, Output Locators, TXO Spender Index | Three kinds of start positions and two searches. The transaction ID search lives inside Transaction Locators. |

## What I would do first

1. **Prevent duplicate writes.** In a disposable profile, retrying an interrupted write appended the same complete block twice. A retry should verify and reuse the first copy whenever it is safe. Leave existing files alone.
2. **Test sharing repeated IDs inside the TXO Spender Index next.** Keep one full previous transaction ID for adjacent matches within a page. This saved **41.52 MB** across 512 consecutive later blocks, or **24.60%** of spender key bytes. The same method made ordinary transaction ID search larger. Leave that search alone.
3. **Shorten the directory and locator records at the next format change.** Remove unused space and derive repeated hashes and counts. The model saved **19.33 MB out of 92.26 MB** in the early-block profile. This saves a fixed number of bytes per populated record. The two samples cover different blocks. Keep their savings separate.

**Hold off on merging stores.** A shared layout saved more bytes in the model, but introduced another read and made a missing shared record affect several tracks. The independent design is easier to recover and explain.

These are projected byte savings. No storage format, executable, profile or index was changed. A separate custom-field experiment reduced one result from 492,562 to 150,782 bytes by keeping each block identity once and storing row boundaries. Its savings are excluded from the core totals. The UTXO Set is still a proposal.

---

<details>
<summary><strong>Where all 15 internal items went</strong></summary>

The numbering follows the internal inventory. The first two entries require no separate files. The last three support the four optional tracks.

| # | Internal item | Decision and reason |
| ---: | --- | --- |
| 1 | Height to header position | Calculate height × 80. No position list. |
| 2 | Height to block hash | Calculate from the selected header. No second header-hash track. |
| 3 | Height to raw file and byte position | Keep direct access. Move from 128 to 100 bytes per record in a versioned format. |
| 4 | Block hash to raw file and byte position | Keep the fallback for a missing height, changed branch or block first saved by hash. Apply the same compaction. |
| 5 | Raw block coverage | Keep a rebuildable summary for ranges and gaps. Verify the record before serving a block. |
| 6 | Transaction number to transaction start | Keep the three-byte position within the block. |
| 7 | Transaction ID to block height and transaction number | Keep exact search in Transaction Locators. Retain all matches for a repeated ID. |
| 8 | Transaction to its input rows | Keep the boundaries. The number of inputs varies independently of outputs. |
| 9 | Input number to input start | Keep the three-byte position. Derive the previous ID, output number and script length from there. |
| 10 | Transaction to its output rows | Keep the boundaries independently so Output Locators works alone. |
| 11 | Output number to output start | Keep the three-byte position. The amount starts there and the script length begins eight bytes later. |
| 12 | Previous ID and output number to spending input | Keep exact reverse search. Test sharing repeated previous IDs within each search page. A miss under incomplete coverage stays unknown. |
| 13 | Block identity and verification in each lookup group | Derive the hash from the header, check the reconstructed record and retain the checksum of the full block. Omit the transaction track's repeated count. |
| 14 | Track manifests and range ownership | Keep each track's coverage, permanent ranges, Live window and pending changes independent. |
| 15 | Search pages and integrity checks | Keep the page directory and checks for bounded reads and corruption detection. A changed page format must also protect the new offsets. |

A locator gives a position. A search identifies a transaction or a spending input. A range record says what Gateway has saved. None can safely answer all three questions.

The two child boundary tables totalled 162,797 bytes. In 84,193 blocks both already used zero bytes for the boundaries. Only 360 blocks shared identical nonempty boundaries **and** matching row counts, worth 845 bytes before any added references. Merging them would add a dependency for very little gain.

[Header access](../index_block_height.go) · [Archive rows](../raw_body_catalog_v3.go) · [Coverage](../raw_coverage_v3.go) · [Positions and boundaries](../locator_wire.go) · [Search keys](../locator_runs.go) · [Lookup](../locator_lookup.go) · [Track ownership](../locator_store.go) · [Directories](../locator_directory.go)

</details>

<details>
<summary><strong>Why interruption recovery comes first</strong></summary>

The [observed archive](rc10-index-review/50-recovery.md) has two identical 268-byte frames at height 56,411. Both directories select the second. At height 102,847, the block and hash entry exist while the height catalogue and coverage end at 102,846. The cause of each observation is unknown. Neither is a reason to delete a file.

On a disposable profile I stopped the [archive writer](../raw_body_catalog_v3.go) at two publication steps, then retried the same verified block. This exercised a controlled interruption, without simulating an operating-system crash.

| Stop point | Before retry | After retry | What the reader found |
| --- | ---: | ---: | --- |
| Body durable, hash entry absent | 267 B | 534 B | Two physical frames and one selected entry. The selected body verified. |
| Hash entry durable, height entry absent | 267 B | 267 B | The hash lookup found the existing body. Retry repaired the height entry. |

**First repair to test.** Keep a bounded record of the pending append or reconcile a known tail position. On an authorized retry, check the original file position, record length, selected block identity, full body, pruning state and active request before reusing the bytes. Rebuild missing entries, then advance coverage only after the records are durable. A partial tail, changed branch or canceled request must never appear as newly committed data.

Run the same test before and after publishing the body, hash, height and coverage, including restart, a partial final frame, a gap inside a segment, two writers, pruning and a branch change. Repeated retries should leave one complete frame and the same verified reads by height and hash. Preserve the original profile as evidence.

Keep the 52-byte [record prefix](../raw_segments_v3.go) during this work. Reducing it to eight bytes would remove 4,525,356 bytes across 102,849 frames here. First demonstrate recovery with a missing directory and interrupted writes. This possible saving is excluded from the comparisons below.

</details>

<details>
<summary><strong>Two ways to store the same information</strong></summary>

I compared the same four lookup stores and two raw block directories at 12:37 UTC on 23 December 2026. The table uses logical bytes. The comparison excludes block payloads, frame prefixes, header files, bootstrap files, coverage summaries and other profile data. One MB is 1,000,000 bytes.

| Component | RC10 measured | A. Independent tracks | B. Shared records |
| --- | ---: | ---: | ---: |
| Raw height and hash directories | 26,328,960 | 20,569,500 | 11,518,964 |
| Four lookup stores including manifests | 65,932,005 | 52,357,917 | 41,663,181 |
| **Total** | **92,260,965** | **72,927,417** | **53,182,145** |
| **Reduction from RC10** | | **19,333,548** | **39,078,820** |

**A and B are alternatives.** Both models keep the existing checks and assume other file overhead remains constant. The figures precede changes to versioning, manifests and recovery metadata. The 20.96% reduction under A applies only to this measured subset. On blocks with many more transactions, fixed savings per block will be a much smaller percentage. Neither model measures lookup latency or total disk allocation.

**Check against larger blocks.** In a separate 512-block sample across 16 ranges, the four lookup tracks reported 146,250,646 bytes. Shortening the groups by 132 bytes per block would save 67,584 bytes, or 0.046% of that total. Sharing repeated IDs in spender pages saved 16,209,796 bytes, or 11.08% of the same total. These percentages exclude raw archive directories. The same comparison on 512 consecutive heights from 980,000 through 980,511 gave 67,584 bytes for group metadata versus 41,522,196 bytes for repeated spender IDs, out of 297,597,565 bytes across the four tracks. That is 0.023% versus 13.95%. This is why I would tackle the spender search first after fixing retries.

### A. Shorten records locally

- **Raw directories.** Bytes 48 through 75 of each 128-byte row were unused. Removing those 28 bytes from 102,847 height rows and 102,848 hash rows saves 5,759,460 bytes. Both routes still have complete records. All 205,695 rows round-tripped, including the existing fields and checksums.
- **Lookup groups.** Each track has one group per indexed block. Derive the 32-byte block hash from the checked 80-byte header. The transaction track can reuse the transaction count as its row count. This saves 32 × 411,336 + 4 × 102,834 = 13,574,088 bytes. The other tracks keep their own row counts. The full-block checksum, body size, transaction count and position data remain available without the raw file.
- **Verification is essential.** Reconstruct the logical record using the selected header, then verify it against the saved group digest. A missing or different header must fail the check. A height alone cannot identify the block. Keep a way to reject stale groups after a branch change. Check the cost of extra header reads, including maintenance that currently reads a group without its header.

Use a versioned reader and writer. Audit the [group encoder](../locator_wire.go), [piece assembly](../locator_piece.go), [lookup path](../locator_lookup.go), [trim and merge](../locator_store.go) and [archive decoder](../raw_body_catalog_v3.go) together. Some paths read counts at fixed byte positions. A shorter record needs new positions and a verified rollback path.

### B. Share the remaining facts

- Keep one 100-byte hash record, then 12 bytes per height for the shard, row and checksum. This preserves both search paths. It adds a read and makes the height route depend on the hash record surviving. Moving records requires repairing the references.
- Share the remaining 40 bytes per block across matching track groups. These hold the body checksum, size and transaction count. Each group gets a four-byte reference, plus its own row count where needed. At four owners the group metadata falls from 304 to 68 bytes per block. At one owner the reference costs four bytes more than A.
- In the aligned sample, a slot number sufficed to model the reference. A real shared store needs stable references bound to block identity, safe concurrent publication, deletion and recovery across different drives, sparse ranges, rolling windows and reorganizations. The last owner must be able to keep its record after every other track and the raw body are removed.

B saves a further **19,745,272 bytes** here before additional ownership and recovery costs. This includes savings already considered in the [earlier estimate](rc10-index-review/49-costs.md). Prove recovery and compare cold and cached reads before accepting this added dependency.

</details>

<details>
<summary><strong>Why repeated IDs are worth testing in the spender index only</strong></summary>

Several spending inputs may reference different outputs of one previous transaction. In the sorted spender search, those keys sit next to one another. Keep the first complete ID in each page and reuse it for adjacent matching keys. Every output number and every spending location remains exact. Each page starts independently, so it can be decoded without earlier pages or a local block.

The test used pages of up to 128 rows. It charged 16 bytes for repeat flags and four bytes for the page end, then subtracted 32 bytes for each repeated ID. The table measures search key bytes alone. It assumes the current page checks and the rest of the file structure remain in place.

| Data and key type | Rows | Pages | Repeated IDs in page | Effect on key storage |
| --- | ---: | ---: | ---: | ---: |
| Current profile, spenders | 213,011 | 1,669 | 36,027 | 1,119,484 bytes smaller |
| Current profile, transaction IDs | 233,978 | 1,833 | 2 | 36,596 bytes larger |
| Mixed 512-block sample, spenders | 2,218,124 | 17,331 | 517,388 | 16,209,796 bytes smaller |
| Mixed 512-block sample, transaction IDs | 939,927 | 7,346 | 2 | 146,856 bytes larger |
| 980,000 through 980,511, spenders | 4,219,675 | 32,967 | 1,318,173 | 41,522,196 bytes smaller |
| 980,000 through 980,511, transaction IDs | 2,268,274 | 17,721 | 0 | 354,420 bytes larger |

The spender key payload fell from 8,411,619 to 7,292,135 bytes locally (13.31%), from 89,966,070 to 73,756,274 bytes in the mixed sample (18.02%), and from 168,787,000 to 127,264,804 bytes in the consecutive sample (24.60%). Each decoded page matched the original. This experiment is separate from the two directory and group models. The two repeated transaction IDs in the local data were retained with their distinct occurrences.

Before adoption, test sustained Live writes, repeated IDs spanning pages, corrupt page offsets, negative lookups, merging, trimming, and reads without a local body. Compare the added page decoding work with the reduced bytes fetched. No chain-wide percentage or speedup follows from these samples.

</details>

<details>
<summary><strong>What can be consolidated in custom fields and the other stores?</strong></summary>

**Keep a complete output result self-contained.** A calculated field has no original byte position in Bitcoin. Today a compact output calculation can repeat the same height and hash for every parent transaction. Save that pair once per block instead, plus the end of each transaction's rows within the result. The position in that list gives the transaction number. Two adjacent ends give the output range. Preserve the original values, definition, source checks, ordering and missing-value semantics.

For example, the complete block 170 result has three outputs, one in the first transaction and two in the second. The end positions are **[1, 3]**. The second transaction occupies result rows 1 and 2. Its output 1 is row 2. The lookup works without retaining Raw Blocks or any optional locator track.

I tested nine existing result snapshots from the [calculation worker](../ui/shell/table-scan.js). The inputs were block 170 alone, heights 0 through 170, and block 434,499. The three fields returned the original amount, twice the amount, and a yes-or-no threshold. The following figures are for the doubled amount, including all values. They measure serialized result JSON alone.

| Source | Output rows | Current result | With row ends | Reduction |
| --- | ---: | ---: | ---: | ---: |
| Block 170 | 3 | 591 B | 419 B | 29.10% |
| Heights 0 through 170 | 173 | 25,709 B | 18,229 B | 29.09% |
| Block 434,499 | 5,882 | 492,562 B | 150,782 B | 69.39% |

All nine reconstructed results matched the original bytes. Every output also resolved to the original parent, output number and value. Twelve negative cases per snapshot rejected inconsistent identities, altered values, invalid boundaries or incomplete rows. These results belong to isolated calculation examples and are excluded from the profile savings above.

Saving counts instead of ends reduced the largest doubled result to 143,264 bytes, another 7,518 bytes. I prefer ends here because the reader can locate a transaction's rows directly once the list is decoded. Neither approach makes JSON a direct on-disk byte lookup.

**Limit the shortcut to proven complete, ordered groups.** Keep explicit row identities where a filter drops outputs, an order changes or a formula generates new child rows. Never turn a missing output into an output of another transaction. Preserve typed unknowns, large integers, undo and restart behavior before changing the [saved calculation format](../bitcoin_table_calculations.go).

| Other apparent duplicates | Consolidation rule |
| --- | --- |
| [Table header views](rc10-index-review/21-table-hashes.md) and saved hash values | Prefer a checked header reference for a view. Only keep values separately when a selection needs independent retention. |
| [Table transaction](rc10-index-review/23-table-tx.md) and [spend order](rc10-index-review/24-table-spend.md) alongside Timeline | A Table row number addresses one dataset. Use a matching lookup when the chain, covered range, source rows and lifetime match. Preserve the bounded result on misses. |
| [Native field boundaries](rc10-index-review/26-shapes.md) and custom fields | Compatible native columns already share some boundaries. Reduce repetition within a single result first. Cross-file sharing needs safe ownership and expiry. |
| [User searches](rc10-index-review/31-secondary.md), [checkpoints](rc10-index-review/33-checkpoints.md) and [Live](rc10-index-review/34-live.md) | Keep user-requested search separate from the values. Keep restart information separate from permanent history. Do not count temporary work as another user index. |
| [Older cache](rc10-index-review/41-cache.md) and [legacy catalogue](rc10-index-review/43-legacy.md) | Four empty maps used 78 bytes. Check whether fresh startup can skip this write. Exclude inactive definitions from active totals. |
| [Mounted files](rc10-index-review/44-mounted.md), [external archive](rc10-index-review/45-archive.md) and [workbooks](rc10-index-review/47-workbook.md) | Distinguish an external file location, a retained copy and a saved view. Each has different ownership. No automatic moves or deletions. |
| [Proposed UTXO Set](RC10-UTXO-PLAN.md) and historical outputs | Keep current state and undo distinct from historical search. Reuse retained facts only if they survive independent pruning. The proposal contributes zero bytes to the measured stores. |

</details>

<details>
<summary><strong>Test results and limits</strong></summary>

- The four local lookups covered heights 0 through 102,833. The read-only comparison checked raw records, selected headers, source transactions and saved positions. It matched 233,978 transactions, 315,845 inputs, 290,074 outputs and 213,011 spends. The transaction ID search was checked separately against those same transactions. Selected file lengths and modification times were stable during the comparison.
- Both models reconstructed all 411,336 group records byte for byte in memory. The checks rejected substituted headers, changed shared records, damaged groups, altered references and truncation in 28 cases per category. The archive model also rejected 32 invalid cases. A synthetic retention exercise removed five overlapping owners in all 120 orders. These checks do not establish crash safety.
- **43 of 46 existing targeted tests passed** on the unchanged code, including all 23 locator tests. Three opt-in tests were enabled separately. They covered 2,063 archived blocks including witness data, 512 blocks from 16 ranges, and 12,582,912 synthetic rows. The separate audit experiments used temporary test code outside the source tree with disposable output. The additional 512 consecutive blocks were read from the earlier archive, with all writes confined to disposable test files.
- Three existing raw tests failed in both portable and standard runs. They exercise an unavailable UTXO recipe, the older transaction-locator consumer and a legacy reverse lookup. Check their intended compatibility requirements before changing tests or enabling features. The present suite is not fully green.

| Existing test | First area to review |
| --- | --- |
| `TestRawProducerPreparedRetryDoesNotRefetchOrPublishDerivedBeforeReceipt` | [Prepared retry and unavailable UTXO consumer](../raw_coverage_v3_test.go#L638) |
| `TestRawSegmentsV3ExactRestartBlockOnlyAndExplicitLocator` | [Earlier explicit locator path](../raw_segments_v3_test.go#L85) |
| `TestRawSegmentsV3LegacyContinuationDoesNotMigrateOrBackfill` | [Legacy reverse compatibility](../raw_segments_v3_test.go#L289) |

The existing test filter was `^Test(Locator|RawSegmentsV3|RawCoverage|RawProducerPreparedRetry|RawLocalAvailability)` with the `gateway_portable` tag. See the [archive fixture tests](../locator_mainnet_test.go), [split test](../locator_partition_test.go), [profile measurement method](rc10-index-review/51-methods.md) and [active byte ledger](rc10-index-review/48-size.md). Header synchronization added three 80-byte headers between the earlier review and this measurement. The compared directories and lookup totals were unchanged.

</details>

[Architecture](RC10-ARCHITECTURE.md) · [Full index inventory](rc10-index-review/README.md) · [Review decisions](rc10-index-review/52-review.md)
