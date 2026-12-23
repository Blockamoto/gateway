# Gateway 0.8.0 RC10 | Block storage and lookups

**Bitcoin Core expanded** is the design goal. Preserve the original Bitcoin byte order, separate block retention from optional lookups and add direct input and output positions where a query would otherwise have to walk earlier variable-length records. A setting on one optional track should never silently arm the others.

[Start with the consolidation audit](RC10-CONSOLIDATION-AUDIT.md) for the three jobs behind the six tracks and the first recovery issue to address.

[Open the index review](rc10-index-review/README.md) for individual records, Table and custom field storage, [measured costs](rc10-index-review/48-size.md) and [two archive recovery cases](rc10-index-review/50-recovery.md). The [UTXO Set plan](RC10-UTXO-PLAN.md) describes a proposed seventh track.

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
| Which input spent an output? | Look up the full previous transaction ID and output number in the independent TXO Spender Index |

## Files in a new profile

The portable client creates **Gateway Data** beside the executable by default. The Table index root defaults to that folder. An explicitly configured Index folder may put the Table tree on another drive.

| Location | Contents and lifetime |
| --- | --- |
| `gateway-profile-rc10.json` | RC10 profile marker. A nonempty, unmarked earlier profile is refused before normal startup writes. |
| `headers/headers.bin` | Selected mainnet headers in height order. The Fresh ZIP also carries a read-only input snapshot under `bootstrap/` beside the client. |
| `indexes/blocks/segments-v3/blkNNNNNNNN.dat` | Complete block records, appended in acquisition order. Files roll at 128 MiB. New Bitcoin payloads stay in wire order. |
| `catalogNNNNNNNN.dat` in the same directory | Height lookup in groups of 4,096 entries. Each 128-byte row includes the physical location and body verification information. |
| `hashXX.dat` in the same directory | Separate hash lookup shards used by the existing archive. These and the height catalog remain under review for redundancy. |
| `writer.json` and, when needed, `pruned.json` | The archive write cursor and pruning metadata. File existence alone does not establish coverage. |
| `timeline/table-fields-v1/locators-v1/` under the index root | Four independent folders named `transactions`, `inputs`, `outputs` and `spenders`. |
| `head.json` within each track | Checked version 3 manifest of the visible immutable files, their coverage, sizes, owner and revision. The directory name is a storage namespace. The file format version is a separate value. |
| `*.loc` within each track | Block groups, search keys or both, with checked directories. Permanent search files can span multiple disjoint height ranges. |
| `pending.json` during a change | Names of old and new files for recovery. The next successful write reconciles this list against the manifest. |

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
| TXO Spender Index | No separate input-position array | 32-byte previous transaction ID + 0–4 bytes for the output number + 2-byte spending transaction number + 2-byte input number + 0–4 bytes for height |

A transaction has at least one input and one output. For each child track, each interior boundary records how many extra children preceded it. The transaction number supplies the rest. The first boundary is zero. The last is the block’s child count. For N transactions and R children the vector occupies (N − 1) × W bytes. W is the smallest whole-byte width that holds R − N. If every transaction has one child, there is no vector. With input counts 1, 3, 1 and 4, the four transactions have nine inputs. The three stored entries are 0, 2 and 2. Adding their transaction numbers gives starting rows 1, 4 and 5. Reading any one boundary costs a single fixed-position read or simple arithmetic.

Each position group also uses 76 bytes for the block hash, body digest, body size and two counts. A group directory adds 36 bytes per block before upper levels. The UI reports total data-file bytes, position bytes and search bytes. Total file size also includes boundary vectors, per-block metadata and checked directories. Manifest files and transient replacement space are additional. Both permanent and rolling coverage can exist for the same height.

The three-byte offsets are unsigned, little-endian and fixed-width. A position within a 4,000,000-byte payload fits with room to spare. Splitting four 22-bit positions across 11 bytes could save one byte per four entries. RC10 uses 12 bytes for the same four and keeps each independently byte-addressable.

### Search layout and read guarantees

Permanent runs sort complete IDs and outpoints. Each run picks the smallest whole-byte width for its height delta. Spender runs omit leading zero bytes shared by every output number in the file. The run records the chosen width and rejects any search key that would lose significant bits. This preserves the complete 32-bit output number, including when merging files with different widths. A point lookup uses key bounds and checked directories to reach pages of up to 128 rows, then compares the complete key. Multiple occurrences of a historical ID remain distinguishable. No coinbase pseudo-input is indexed as a spend.

A run can contain keys from separate ranges. The block positions are kept in height order. A match resolves to a checked block and transaction ordinal, then the three-byte position. This leaves the ID lookup useful if Gateway later reacquires the same block at a different disk location. Small runs merge in groups of four across height ranges. At a planned search size of 384 MiB or more, Gateway splits the sorted write on the first three bits of the transaction ID. Each of the eight possible groups contains complete keys and checked bounds. A lookup skips groups outside its prefix. The next small write may consolidate eight existing files in one group. This can reduce later reads for large histories at the cost of additional writes while building. A query still checks all eligible files for repeated matches. There is no extra routing index or copy of the keys.

Batches share checked block acquisition for compatible tracks. The writer merges immutable files in bounded groups. Compaction streams sorted pages, checks each page and selects the next smallest record with a heap. Point lookups read only the applicable directory entries and matching pages. A saved body group is checked as a unit. A position lookup can therefore read more metadata than the three bytes of the final offset.

Rolling windows keep keys with positions so that expiry can discard their files independently. Before replacing the manifest, the writer checks the selected chain, active folder and available space. A cancellation or failure can leave unreferenced staging files for reconciliation at the next write. Do not manually edit a manifest, prune individual files or combine profiles.

## How to interpret a result

**Direct read.** For a retained native block the reader checks the saved position group, matching archive receipt, segment frame and header. The amount-only path reads eight payload bytes at the target. It leaves a fresh whole-body verification to **Verify full block**.

**Full check.** Gateway rechecks the block against the selected header, compares the whole-body digest and confirms that parsing agrees with the saved position. This is a block integrity and inclusion check. Gateway is not a full consensus validator.

**Position only.** After a block is discarded, a position remains useful with its block identity. Gateway can use another local source or request a whole block when explicitly authorized. A locator by itself supplies no missing field value.

**Sparse spend history.** A missing match means unknown. The spender track is independent of a UTXO set. An ID lookup or spender match is a pointer into saved history. It does not prove wallet ownership or unique coin provenance.

## Design review still to come

1. Review the [proposed UTXO Set](rc10-index-review/35-utxo.md), optional value and script retention, duplicate transaction IDs and offline rollback.
2. Use the [index review agenda](rc10-index-review/52-review.md) to work through framing, directory recovery, shared ownership, background work and deletion space accounting.
3. Compare large, fragmented lookup workloads, cache behavior, merge scratch requirements and locator-only retention. Assess packing and witness indexing only against measured access patterns.
4. Review migration from each published 0.7 layout separately. Validate each rebuilt definition and keep conversion outside the main executable.
5. Keep field-only Gateway peer service for later. It would require separate evidence and trust rules for transaction fields and witnesses. Current fetching uses complete blocks.
