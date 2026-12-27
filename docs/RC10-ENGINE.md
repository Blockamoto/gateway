# Gateway RC10 Engine 5.1

[Testing guide](RC10-GUIDE.md) · [Storage summary](RC10-STORAGE.md) · [File map and locator widths](RC10-ARCHITECTURE.md)

**Start with the question you need to answer.** To inspect an output amount in a block you have, use Output Locators. For a running list of unspent outputs, arm UTXO Set. For repeated calculations over every amount ever created, add a historical Table field. Each is optional.

## One example, three different answers

In the offline sample, block 9 creates a 50 BTC coinbase output. An input at block 170 spends it. That transaction creates two outputs worth 10 and 40 BTC.

| At the end of block 170 | What Gateway can tell you |
| --- | --- |
| Output Locators | The second payment starts 410 bytes from the beginning of block 170. Its first eight bytes encode 4,000,000,000 sats. A separate amount locator would repeat that starting position. |
| TXO Spender Index | Block 170, transaction 1, input 0 spent the block 9 output. This historical relationship remains available after the spend. |
| UTXO Set | The block 9 coin is absent. Both payment outputs are present. If amounts are on, the saved set contains their values. |
| An optional historical amount column | All three amounts remain available for scans over output history. |

Positions are zero-based. A saved position needs the original block bytes for a direct read. If you remove the block, you can retrieve the same block again from an approved source, subject to availability. A saved amount or locking script in the UTXO Set can be read offline while that output is in the set.

## What the engine shares

The header file identifies the selected chain. A worker obtains the required block from the available sources and checks it against the selected header. Keeping raw blocks is an independent decision. The archive preserves Bitcoin's original byte order.

**Reading the start review.** To keep the Timeline responsive, Gateway checks a limited number of local files before a run. A height marked **unconfirmed locally** can still be on a mounted drive. The worker checks each required block as it reaches it. With peer retrieval off, a missing block pauses that track. With peer retrieval enabled, the possible download count is an upper bound.

The Table worker groups compatible requests at the same next height with matching retrieval permissions. It dispatches the transaction, its inputs, its outputs and an end-of-transaction event in order. Only the requested row types are walked. Each consumer chooses what it will store.

| Consumer | Saved result | How it changes |
| --- | --- | --- |
| Transaction Locators | Three-byte starts plus a transaction-ID search | Additional checked ranges and search merges |
| Input and Output Locators | Three-byte starts and transaction boundaries for each selected track | Either can be added, retained or rebuilt independently |
| TXO Spender Index | Previous transaction ID and output number mapped to the spending position | A separate historical search, independent of the current set |
| Historical Table fields | Selected values with their row hierarchy | Saved range by range, with optional secondary search |
| UTXO Set | Current keyed entries, optional facts, a checkpoint and recent undo | Apply eligible creations and remove spent entries in block order |

Sharing a traversal does not require all tracks to share a file. A failed writer cannot advance a different track's saved coverage. The worker publishes each successful result independently. A single transaction covers the UTXO changes, their undo data and their checkpoint. There is no global transaction across every store.

Consumers may split into multiple passes when ranges, gaps, retrieval permissions, rolling windows or an existing partial column differ. A bounded collector can also retry a shorter group. Header sync, block acquisition, raw archiving, specialised lookup encoders and the ordered custom-formula worker still have distinct jobs. The shared pass is over parsed Bitcoin rows. It does not eliminate parsing, every verification pass, or independent formula execution.

## UTXO Set on Timeline

**Visible and idle by default.** Arm the track and press **Play**. For a new set, choose which facts to keep. Amounts start on. Locking scripts start off. Clear both for membership and creation position alone. An existing set keeps its original selection. To change it, first review removal and plan for a complete rebuild.

The set starts at genesis and progresses to the chosen end or the current header tip. A later start mark on another row cannot create a partial set. Missing blocks stop progress at the last contiguous checkpoint. Resume once a source is available. The set requires no locator, spender, historical value or permanently retained raw-block track.

| Amounts | Locking scripts | Available offline for each live outpoint | Logical bytes before overhead |
| --- | --- | --- | ---: |
| Off | Off | Membership, height and transaction position | 42 |
| On | Off | Also the amount in satoshis | 50 |
| Off | On | Also the exact locking script | 42 + script length |
| On | On | Both facts | 50 + script length |

The key is 32 bytes of transaction ID in wire order and a four-byte output number in numeric sort order. The payload starts with a four-byte height and two-byte transaction ordinal. Transaction zero is the coinbase. Optional amounts occupy eight bytes. Optional script bytes fill the remainder. The sizes above exclude database structures, compression, journals, recovery, file system allocation and temporary compaction space.

An eligible output enters the set when created. A later input uses the previous transaction ID and output number to retire that entry. There is no permanent spent bit for every historical output. Genesis outputs, scripts starting with OP_RETURN and scripts over 10,000 bytes are excluded. The rule handles the two historic mainnet duplicate coinbases and checks missing inputs, duplicate spends and coinbase maturity. With amounts retained, it also checks input totals, fees and the reward limit. This is an index over the selected data. Gateway does not execute spending scripts or perform full Bitcoin consensus validation.

### Reading a result

- **Unspent** is membership at the displayed block hash and height. An immature coinbase can be present. Its maturity height is shown separately.
- **Absent** means no entry was found in the checked set. Exclusion, a nonexistent output or a spend can all explain it. Use the spender index for positive evidence of a spend.
- **Unknown** means the required coverage, selected branch, matching creation position or saved state is unavailable. If a checkpoint trails the chain, its answer only describes that checkpoint.
- **Not retained** means the optional fact was omitted. Zero satoshis and an empty script are real values.

Timeline and Overview can show a recent summary without holding a file open. The client checks the folder inventory and the selected chain on each status request. The idle summary expires after 30 seconds. Specific output lookups, removal reviews and writes use the database directly.

## Recovery and removal

Live means following the next selected block. Pausing or turning Live off leaves recovery available. Gateway retains up to 288 reversible changes and one base checkpoint. The undo entry holds each affected key's state before its first change in that block. A coin created and spent in one block contributes no lasting row. A coin created and spent in different blocks of one save still needs separate undo steps.

For example, a block today can spend a coin created ten years ago. The last 288 raw blocks might contain the spending input but omit the original output. The undo record carries the saved facts needed to restore that older coin even if its funding block has been discarded.

On a branch change, lookups withhold current membership. The start review shows the last common block and estimates downloads only for blocks after it. A rollback alone needs no historical block download. Resume the set to check the branch again, reverse recent changes and process the replacement blocks. Choose a target at or above the common height. Missing or damaged recovery data and deeper changes stop recovery. Keep the existing files until a rebuild can be reviewed. Rebuilding this version from scratch needs access to the chain from genesis. There is no imported snapshot or automatic conversion of an old profile.

Disarming offers **Keep existing data** and a separate removal review. Confirmed UTXO removal covers the selected set and its recovery records. Other columns and locators have independent lifetimes. An interrupted removal is flagged for review and may leave an empty directory. Logical retirement releases a key from the active view. Database compaction reclaims older storage later, so disk usage can briefly increase.

## How this compares with Bitcoin Core

Bitcoin Core stores the amount and script along with height and coinbase information in its validation state. Gateway makes the two facts optional because membership and historical analysis can be useful independently. [Core's coin representation](https://github.com/bitcoin/bitcoin/blob/v32.1/src/coins.h#L35-L82)

Core records the previous coins needed for rollback. Its 288-block constant protects recent block files from pruning. Gateway uses 288 as its own bounded recovery policy. Core can retain more undo information. [Core undo records](https://github.com/bitcoin/bitcoin/blob/v32.1/src/undo.h#L47-L64) [Core pruning floor](https://github.com/bitcoin/bitcoin/blob/v32.1/src/validation.h#L70-L77)

## Design tradeoffs to review

1. **Point reads versus scans.** A locator avoids copying a value when the raw block is available. Repeatedly summing all historical outputs can favor a dense amount column because values sit together. Locators alone cannot answer that query offline after pruning.
2. **Current map versus historical flags.** A map keeps only active rows and bounded recovery. A flag per historical output can make past-status scans easier, but retains spent rows and still needs a way to find the affected row. A current set cannot answer arbitrary past-height questions by itself.
3. **One hierarchy versus one file.** Independent results can be rebuilt or removed separately. They repeat some identifiers and transaction boundaries. Combining every column would tie their rewrites, failure handling and retention together.
4. **Keyed storage versus a packed file.** A mutable keyed database supports direct updates and atomic recovery. Journal replay and background merging add read, write, memory and temporary space costs. An idle point query may pay to reopen the database. A disk budget needs working space beyond the logical payload.
5. **Generic rules versus specialised processing.** A shared row traversal and lifecycle reduce repeated work. Bitcoin eligibility and validation rules stay explicit. Ordered custom state supports a current-only policy in the Table worker. Its checkpoint and memory limits differ from the native UTXO store. A null formula alone still preserves the row.
6. **Control versus convenience.** Raw Blocks and optional historical facts can be off. That reduces retained data, but rebuilding or rechecking an individual fact may then require a source that can still serve the relevant history.
