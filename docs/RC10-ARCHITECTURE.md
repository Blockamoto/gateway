# Gateway 0.8.0 RC10 · Engine 5.1 | Block storage and lookups

**Bitcoin Core expanded** is the design goal. Preserve the original Bitcoin byte order, separate block retention from optional lookups and add direct input and output positions where a query would otherwise have to walk earlier variable-length records. A setting on one optional track should never silently arm the others.

[Start with the storage summary](RC10-STORAGE.md) for the seven tracks and [shared engine](RC10-ENGINE.md) for current state and undo. The [earlier consolidation audit](RC10-CONSOLIDATION-AUDIT.md) records the original samples, prototypes and deferred alternatives.

[Open the index review](rc10-index-review/README.md) for individual records, Table and custom field storage, [measured costs](rc10-index-review/48-size.md) and [two archive recovery cases](rc10-index-review/50-recovery.md). The [UTXO Set plan](RC10-UTXO-PLAN.md) preserves the original design discussion.

## From a field to bytes

For an output at height 170, transaction 1, output 1, start at the Output Locators track. Its entry for height 170 identifies the checked block and the start of that transaction’s output rows. Advance one row to get the second output. The saved offset is **410**. The first eight bytes at that position give **4,000,000,000 satoshis**. No script or previous transaction has to be walked to read the amount from a retained segment.

Positions count from zero. A block hash identifies the specific block at a height. The same height on a different branch cannot stand in for the saved block.

| Question | Route |
| --- | --- |
| Which header belongs to height H? | The 80 bytes at H × 80 in the mainnet header file |
| What is the block hash? | Compute it from that header |
| Where is a retained block? | Look up its archive record, file number and byte position, then check the header |
| Where does transaction T start? | One three-byte offset in the block’s transaction group |
| Where is input or output C in T? | Read the two adjacent child boundaries for T, check C, then read offset number base + C |
| Which transaction created an output? | Use the input’s previous transaction ID, then its previous output number |
| Is an output unspent at the saved height? | Check the UTXO Set by transaction ID and output number. Inspect the selected header and coverage before using the result. |
| Which input spent an output? | Look up the full previous transaction ID and output number in the independent TXO Spender Index |

## Read-only Gateway source

The optional desktop setting `gateway_block_source` names a separate local profile. It is independent of the writable archive setting, the Bitcoin Core mount and the index destination. The reader opens the height catalog directly. It accepts both 128-byte and 100-byte rows, respects logical pruning and uses the original Bitcoin serialization for three-byte locators. Expanded records go through full reconstruction. Ordinary records also support the faster position-only read. Use **Verify full block** when the complete body needs checking.

A catalog review checks row checksums, locations and file bounds. The source cannot establish the selected chain. The active profile supplies that anchor. Only a matching body can feed the indexing engine. Borrowed blocks do not enter owned coverage, removal, rolling retention, automatic visited-block copies or peer serving. A deliberate Raw Blocks run can write an independent copy to the active profile. Removing that copy leaves the source intact.

## Files in a new profile

The portable client creates **Gateway Data** beside the executable by default. The Table index root defaults to that folder. An explicitly configured Index folder may put the Table tree on another drive.

| Location | Contents and lifetime |
| --- | --- |
| `gateway-profile-rc10.json` | RC10 profile marker. A nonempty, unmarked earlier profile is refused before normal startup writes. |
| `headers/headers.bin` | Selected mainnet headers in height order. The Fresh ZIP also carries a read-only input snapshot under `bootstrap/` beside the client. |
| `indexes/blocks/segments-v3/blkNNNNNNNN.dat` | Complete block records, appended in acquisition order. Files roll at 128 MiB. New Bitcoin payloads stay in wire order. |
| `catalogNNNNNNNN.c4.dat` | Direct height lookup in groups of 4,096. Each 100-byte row stores the location and body verification information. Earlier `catalogNNNNNNNN.dat` shards stay at 128 bytes per row. |
| `hashXX.c4.dat` | Fallback when a block was saved by hash or a height misses. Entries use the same 100-byte layout. Earlier `hashXX.dat` shards stay at 128 bytes. |
| `writer.json` and, when needed, `pruned.json` | The archive write cursor and pruning metadata. File existence alone does not establish coverage. |
| `timeline/table-fields-v1/locators-v1/` under the index root | Four independent folders named `transactions`, `inputs`, `outputs` and `spenders`. |
| `head.json` within each track | Checked version 4 manifest, also readable when still at version 3, of the visible immutable files, their coverage, sizes, owner and revision. The directory name is a storage namespace. The file format version is a separate value. |
| `*.loc` within each track | Block groups, search keys or both, with checked directories. Permanent search files can span multiple disjoint height ranges. |
| `timeline/table-fields-v1/utxo-v1/` under the index root | A single owned LevelDB result with the current outpoints, selected facts, checkpoint manifest, recent block summaries and undo. Removing it leaves the locator and historical stores alone. |
| `pending.json` during a locator change | Names of old and new files for recovery. The next successful write reconciles this list against the manifest. |

Each new directory row holds a 4-byte format tag, 8-byte height, 32-byte hash, 4-byte transaction count, 4-byte file number, 8-byte start, 4-byte block size, 32-byte body digest and 4-byte checksum. The old row carried 28 reserved bytes. Shard names identify the width even when the leading rows are empty.

After an interrupted write, the normal directory paths run first. A hash entry alone lets a reader find the block. Resuming the selected range verifies the original block, checks the active request and publishes its missing height entry before crediting that height. A read-only lookup leaves the directory alone. Up to 32 recent incomplete publications can supply hints in memory. On the first miss after opening the archive the writer checks the final possible frame of the active file. A candidate must match a freshly verified block and pass framing, identity, pruning and publication checks. A partial tail, an older interior orphan or a previously duplicated frame can remain. The writer never truncates the existing archive to reclaim this space.

The application still has the Gateway segment envelope. Each record begins with an 8-byte marker, 4-byte payload length, 8-byte height and 32-byte hash. The Bitcoin header starts **52 bytes** after the record start. All transaction, input and output positions are relative to the beginning of the **Bitcoin header**. They exclude the envelope. Do not substitute Gateway segments for Bitcoin Core files.

### Which fields need independent positions?

- **Header.** Version, previous hash, Merkle root, timestamp, bits and nonce start at bytes 0, 4, 36, 68, 72 and 76. The block transaction count begins at byte 80 and uses CompactSize. Neither requires a separate locator.
- **Transaction.** Version starts at the transaction start. Account for the optional witness marker and flag before the input count. The output count follows the inputs. Locktime occupies the last four bytes. The transaction ends at the next transaction start or the end of the block.
- **Input.** The previous transaction ID starts at byte 0, output number at 32 and script length at 36. Read the length, skip the script and read the four-byte sequence. Witness data is outside the ordinary input records.
- **Output.** The first eight bytes are the amount. Read the CompactSize at byte 8 to locate the locking script. There is no additional entry for the amount or the script.
- **Witness.** RC10 can parse witnesses with the transaction. Direct jumps to each stack or item and script-token lookups remain open questions. No corresponding index is created.

## What each optional track costs

| Track | Position bytes | Search bytes before directory overhead |
| --- | --- | --- |
| Transaction Locators | 3 per transaction | 32-byte transaction ID + 2-byte transaction number + 0–4 bytes for height |
| Input Locators | 3 per input + 0–3 per interior transaction boundary | None |
| Output Locators | 3 per output + 0–3 per interior transaction boundary | None |
| UTXO Set | 36-byte outpoint + 6-byte creation position per live output | Optional 8-byte amount and exact script bytes, plus undo, checkpoints and database overhead. No separate search array. |
| TXO Spender Index | No separate input-position array | 32-byte previous transaction ID when needed + 0–4 bytes for the output number + 2-byte spending transaction number + 2-byte input number + 0–4 bytes for height |

A transaction has at least one input and one output. For each child track, each interior boundary records how many extra children preceded it. The transaction number supplies the rest. The first boundary is zero. The last is the block’s child count. For N transactions and R children the vector occupies (N − 1) × W bytes. W is the smallest whole-byte width that holds R − N. If every transaction has one child, there is no vector. With input counts 1, 3, 1 and 4, the four transactions have nine inputs. The three stored entries are 0, 2 and 2. Adding their transaction numbers gives starting rows 1, 4 and 5. Reading any one boundary costs a single fixed-position read or simple arithmetic.

A new block group starts with a 32-byte body digest, a 4-byte body size and a 4-byte transaction count. The input, output and spender tracks also keep a 4-byte row count. This takes **40 bytes** for transactions and **44 bytes** otherwise. The selected header supplies the block hash. The transaction count also supplies the transaction row count. The per-group checksum still covers the complete original 76-byte metadata and the following payload. Earlier groups retain the 76-byte prefix until a normal rewrite. A group directory adds 36 bytes per block before upper levels. The UI reports total data-file bytes, position bytes and search bytes. Total file size also includes boundary vectors, per-block metadata and checked directories. Manifest files and transient replacement space are additional. Both permanent and rolling coverage can exist for the same height.

The three-byte offsets are unsigned, little-endian and fixed-width. A position within a 4,000,000-byte payload fits with room to spare. Splitting four 22-bit positions across 11 bytes could save one byte per four entries. RC10 uses 12 bytes for the same four and keeps each independently byte-addressable.

### Search layout and read guarantees

For a search file that fits in one page, Gateway reads the file marker, keys and directory together. It checks both the directory and the selected page before serving a result. On a larger file, a lookup at a directory boundary keeps the current directory in memory while checking the previous page end. Both buffers belong to that read and are released with it.

A Storage 4 spender page always starts with a complete ID. When later rows refer to the immediately preceding ID, a 16-byte bitmap records the repeats and the rows omit those 32 bytes. Pages without repeats have no bitmap. Each 40-byte directory entry holds the exclusive end in the key section, the final four-byte key prefix and a 32-byte page digest. The checked directory covers the page ends. Each lookup checks and decodes one candidate page at a time, including repeated IDs across boundaries. Transactions retain fixed-width search rows and the two prefix bounds. Merges reserve the uncompressed upper bound and account for the verified written size after publication.

Permanent runs sort complete IDs and outpoints. Each run picks the smallest whole-byte width for its height delta. Spender runs omit leading zero bytes shared by every output number in the file. The run records the chosen width and rejects any search key that would lose significant bits. This preserves the complete 32-bit output number, including when merging files with different widths. A point lookup uses key bounds and checked directories to reach pages of up to 128 rows, then compares the complete key. Multiple occurrences of a historical ID remain distinguishable. No coinbase pseudo-input is indexed as a spend.

A run can contain keys from separate ranges. The block positions are kept in height order. A match resolves to a checked block and transaction ordinal, then the three-byte position. This leaves the ID lookup useful if Gateway later reacquires the same block at a different disk location. Small runs merge in groups of four across height ranges. At a planned search size of 384 MiB or more, Gateway splits the sorted write on the first three bits of the transaction ID. Each of the eight possible groups contains complete keys and checked bounds. A lookup skips groups outside its prefix. The next small write may consolidate eight existing files in one group. This can reduce later reads for large histories at the cost of additional writes while building. A query still checks all eligible files for repeated matches. There is no extra routing index or copy of the keys.

Batches share checked block acquisition for compatible tracks. The writer merges immutable files in bounded groups. Compaction streams sorted pages, checks each page and selects the next smallest record with a heap. Point lookups read only the applicable directory entries and matching pages. A saved body group is checked as a unit. A position lookup can therefore read more metadata than the three bytes of the final offset.

Rolling windows keep keys with positions so that expiry can discard their files independently. Before replacing the manifest, the writer checks the selected chain, active folder and available space. A cancellation or failure can leave unreferenced staging files for reconciliation at the next write. Do not manually edit a manifest, prune individual files or combine profiles.

## How to interpret a result

**Direct read.** For a retained native block the reader checks the saved position group, matching archive receipt, segment frame and header. The amount-only path reads eight payload bytes at the target. It leaves a fresh whole-body verification to **Verify full block**.

**Full check.** Gateway rechecks the block against the selected header, compares the whole-body digest and confirms that parsing agrees with the saved position. This is a block integrity and inclusion check. Gateway is not a full consensus validator.

**Position only.** After a block is discarded, a position remains useful with its block identity. Gateway can use another local source or request a whole block when explicitly authorized. A locator by itself supplies no missing field value.

**Sparse spend history.** A missing match means unknown. The spender track is independent of a UTXO set. An ID lookup or spender match is a pointer into saved history. It does not prove wallet ownership or unique coin provenance.

## Calculations and profile ownership

Calculation files `GWTCAL01` and `GWTCAL02` remain readable. Fields results may use `GWTCAL03` for a single range or `GWTCAL04` for a segmented source. The compact result begins with its logical byte length and row count. Each height has one 32-byte block identity, a transaction count and the cumulative end of every transaction’s rows. When the result includes transaction IDs, Engine 5 uses `GWTCAL05` for a single range and `GWTCAL06` for a segmented source. These forms keep each 32-byte transaction ID immediately before its cumulative end, so the result can reopen independently of Transaction Locators. All counts and ends use four little-endian bytes. Output ordinals restart at zero for each parent. The worker’s remaining JSON bytes are unchanged. A digest under the header seal protects the stored payload. Reading the full result also checks the reconstructed worker document against its original values hash. Any result that fails the round-trip test keeps explicit row identities.

The writable desktop profile marker records storage revision 5 under the exclusive profile lock. Earlier RC10 readers reject that marker. Selecting a new profile never converts data in other profiles. Keep external index folders separate. An empty profile without older cache data skips the old inventory save.

## Design review still to come

1. Review the [implemented UTXO Set](RC10-ENGINE.md), optional amount and script defaults, duplicate IDs, long-run database growth and offline rollback.
2. Use the [index review agenda](rc10-index-review/52-review.md) to work through framing, directory recovery, shared ownership, background work and deletion space accounting.
3. Compare large, fragmented lookup workloads, cache behavior, merge scratch requirements and locator-only retention. Assess packing and witness indexing only against measured access patterns.
4. Review migration from each published 0.7 layout separately. Validate each rebuilt definition and keep conversion outside the main executable.
5. Keep field-only Gateway peer service for later. It would require separate evidence and trust rules for transaction fields and witnesses. Current fetching uses complete blocks.
