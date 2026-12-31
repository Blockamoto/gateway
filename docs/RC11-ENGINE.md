# Gateway RC11 · How the engine stores results

[First exercise and profile setup](RC11-GUIDE.md)

## Follow one output

The checked block is the shared input. The reader follows the versioned Bitcoin byte layout. The engine provides the current row, counters, checked bytes and a bounded expression evaluator. A recipe supplies named functions and one formula per result field. Compatible tracks at the same height can consume one traversal when they have the same source permissions.

```text
Checked headers ──────┐
                      ├─ check block identity and commitments
Raw block bytes ──────┘
                                │
                    shared layout and row order
                                │
            ┌───────────────────┴──────────────────┐
        Locators                            Transactions
   transaction · input                    one shared index
         output                      ┌─────────┼───────────┐
                                  Spends     Value    Locking Script
                                     └─────────┼───────────┘
                                         Chain State
                                   unspent output positions
```

The numbered child of a transaction and the byte position of that child answer different questions. A transaction number describes order. An offset points into one particular checked block. Offsets start at the first byte of its 80-byte header. They exclude filesystem offsets and record framing. Integer fields in transaction data are little endian. A count occupies its actual CompactSize width. A row position starts at zero.

In block 170, transaction 1, output 1 starts at byte 410. Bytes 410–417 contain 4,000,000,000 satoshis. Byte 418 gives this script's length. The script starts at 419. The output locator alone is sufficient to reach both fields when the raw bytes are available. A position cannot reproduce a missing value after pruning.

## What each reviewed recipe controls

| Track | Recipe decision | Durable result |
| --- | --- | --- |
| Transaction Locators | Header length + count width + earlier transaction bytes. Select the ID used for search. | Three-byte start per transaction and sorted ID lookup. Duplicate IDs can have several matches. |
| Input Locators | Add version, optional witness marker and flag, input count width and earlier input bytes. | Starts with compact transaction boundaries. |
| Output Locators | Add the serialized inputs, output count width and earlier output bytes. | Starts with compact transaction boundaries. |
| Value and Locking Script | Read the eight amount bytes and the CompactSize length, then select the script bytes at the reviewed output position. | Independently selectable columns in creation order. Each keeps its original bytes after a spend. |
| Spends (TXO Spender Index) | Skip coinbase. Use the previous transaction ID and output number as key and report the spending transaction and input. | Sorted references that can identify a spend even when the source block is offline. |
| Chain State (UTXO recipe) | Select eligible outputs, check spends and update membership in block order. | Unspent keys with six-byte positions, a common checkpoint and recovery records. |

Reviewed locator formulas must match the verified record start. A copy can address a different byte **inside that record**. Unsigned overflow, invalid byte reads and cyclic functions fail. A copied UTXO definition produces an experimental state. For example, dropping a class of outputs can make a later spend impossible to resolve. Run a bounded sample before starting a large job.

### One output position across three tracks

The stable address is the checked block and its zero-based transaction and output numbers. Counts recover the row within each block. A column's local chunk number can change when a user indexes a different range. The reader verifies the block identity and row boundaries before joining data.

- **Value** and **Locking Script** share boundaries when saved together. Existing column chunks remain readable. The reviewed column definition uses the expression engine and is pinned to the Output Locators definition. Its formulas are inspectable. Custom file layouts are outside this revision.
- **Spends** adds a forward link when an input refers to a previous output. Its original sorted search still maps a full transaction ID and output number to an input position. The spending block owns the link. An input in a later range leaves the earlier file unchanged.
- Each new reviewed Spends block directory starts with `GWOUT01`, one role byte and a four-byte little-endian output count after the existing block header. The low bits record Value (1), Locking Script (2) and Spends (4) selected for that pass. Actual availability comes from checked coverage at read time. Without Spends the native column selections and locator boundaries suffice.
- With permanent Transaction and Output Locators, bit 7 marks a four-byte search hint per transaction. A hint narrows the search. The reader checks the block and transaction number and recovers the full ID before linking a spend. Prefix collisions cannot select a different transaction. A standalone directory stores each transaction ID and a variable-length output count per transaction.
- The Transactions catalog embeds version 5 of the Spends directory. Earlier version 3 and 4 ranges remain searchable by outpoint. A range without the new directory needs another saved source of the transaction ID or a rebuild for positional lookup. A missing source leaves the result incomplete.

The local read-only operation `POST /api/v1/table/output-row` accepts `{"height":170,"tx_index":1,"vout":1}` and an optional `block_hash`. It checks selected saved chunks and index pages without reading the UTXO database, opening raw blocks or asking peers. A positive spend can be reported across a gap. Absence gives **unspent** only for an eligible output with continuous spend coverage through the checked tip. The result distinguishes **unknown**, **excluded** and the two historical **replaced** coinbase outputs.

### Where the data goes

Paths below are relative to the selected data or Table folder. The recipe editor displays its destination before a run. The block store and the Table folder can have different roots.

| Folder | Ownership and reuse |
| --- | --- |
| `headers/headers.bin` | Independent header chain. A complete stored block also retains its original header. Deleting old bodies can preserve header history. |
| `indexes/blocks/segments-v3/` | Original block bytes inside frames and a height and hash directory. All recipes can read the same archive. |
| `timeline/table-fields-v1/locators-v1/` | Transaction, input and output byte positions. The transaction search supplies full IDs when compact references are selected. |
| `timeline/table-fields-v1/transactions-v1/transactions.idx` | The single catalog for Spends, Value and Locking Script. It records separate coverage and a fingerprint of the reviewed layout. |
| `timeline/table-fields-v1/transactions-v1/ranges/*.gwt` | One physical file per height range. It holds the selected output columns, their shared boundaries, the input-side spend records and the existing sorted search pages. |
| `timeline/table-fields-v1/transactions-v1/unspent/` | The derived membership keys, checkpoint and recovery log used by Chain State. |
| `timeline/table-fields-v1/recipes-v1/definitions/` | Saved copies, indexed by the full revision. |
| `timeline/table-fields-v1/recipes-v1/<revision>/` | Results of that revision only. Folder names encode the full fingerprint in compact base32. A revision can be cleared without clearing the original. |

The three position tracks use compact arrays grouped by block. Per-block checks, parent boundaries, file directories and keyed searches cost additional bytes. Keeping input and output boundaries in their own tracks permits either one to stand alone. Table columns can share compatible parent boundaries. An ordinary history column, an optional search over its values and a mutable state store have different write patterns. Creating a copy reuses source blocks and allocates separate results. Two equivalent copies with different revision identities can duplicate result data. Reading the same blocks through separate jobs can repeat parsing.

### Reading a range file

RC11 storage revision 7 uses catalog format 2. A reviewed permanent range and its Live extensions use the same container. Fixed jobs can share its sections. Existing limited rolling windows and personal recipe copies retain their own lifecycle. The outer directory name stays `transactions-v1`.

1. Use the catalog to select the file generation, committed length and coverage of each field. Fresh ranges use intervals of up to 4,096 heights. A transferred range can be wider to keep previously packed, sorted search runs intact. A filename reserves space for heights. It never proves coverage.
2. Read the 48-byte header. It carries the format tag `GWTXR01\n`, inclusive first and last heights and a digest of the canonical filename.
3. Walk the frames up to the committed length. Each has a 56-byte header with the `TXF1` tag, section kind, field mask, two reserved bytes, first and last heights, payload length and 32-byte identifier. Integers in this header use little-endian order. Column sections retain their content hashes. A locator identifier names a piece whose root and page checksums protect the data.
4. Section kinds 1–3 hold column payloads, shared counts and column reference pages. Kinds 4 and 5 hold block directories and sorted spend searches. Kind 6 holds a checked directory of 256 section headers and offsets. The last partial directory sits in the catalog. The compact field flags have the same meanings as the three low bits of the output role byte. A directory page uses zero.
5. A writer syncs appended bytes before replacing the catalog. A reader stops at its pinned boundary. A subsequent writer discards an interrupted suffix. When a new file generation is needed, a temporary list of affected filenames makes the switch recoverable. Replacement copies are checked before publication. Explicit field removal preserves the sections still referenced by other selections.

A later spend adds a key in the range containing the **input**. Within an active range, sorted search runs may merge and the writer can replace that range to release obsolete pages. Nothing has to patch the funding output. Published coverage and the Chain State checkpoint remain separate. The Undo setting leaves the amount and script encodings and full outpoint searches unchanged.

## Chain State and recovery

Spends, Value and Locking Script have **one Transactions index**. Each field can advance separately. The writer stores checked pages and atomically replaces the catalog. One lookup reads a single revision. If a write stops between fields, the unspent list can only advance through the continuous coverage shared by all three from genesis. It can lag that boundary while catching up. A partial search range cannot prove an output unspent.

**Chain State** is the secondary index over these rows. Each unspent key holds the 32-byte transaction ID in wire order and the four-byte output number in numeric sort order. The associated position uses four bytes of creation height and two of transaction number, both little endian. That gives **42 logical bytes** for each entry before database overhead, compression, checkpoints and recovery. The list contains no second copy of the values or scripts. A lookup obtains those from the checked output columns. It confirms the transaction identity even when several IDs share the same four-byte hint.

When all three tracks advance together the engine can share one pass. It checks input values, output totals, maturity and block reward, publishes the sources and then commits membership. If the fields arrive in separate runs or an update stops before committing membership, the engine can replay checked rows in block order. This needs the saved fields and any permanent locator references the compact layout uses. Missing coverage or a damaged source can delay or disable answers. Reopening the tab does not start a replay, fetch a block or enable a peer.

When rebuilding from saved fields, the worker may keep up to 44 MiB of transaction keys and 44 MiB of spend keys in memory for nearby heights. These keys come from pages it already had to read. A revision change invalidates the corresponding cache. Large rebuilds can still require substantial reading. The active index stores no membership bitmap.

The local read-only operation `POST /api/v1/table/utxo/page` accepts an empty JSON object, a transaction ID (`txid`), or that ID plus `vout`. A page contains up to 25 entries in key order. Send `after` with the returned `page.next`, the original `revision` and the same filter. Refresh if the checkpoint changes. For a derived answer, `height` identifies the applied block and `sources_through` reports the common coverage of the three saved fields.

- A spend removes the live key. The original output and spending link stay in Transactions. The engine also handles the two historical coinbase replacements.
- The recovery window covers 288 block changes by default, independently of Live. The journal restores earlier positions. Keep the corresponding fields and referenced locators available throughout the window. This version keeps historical output fields after a spend.
- A saved user copy of the UTXO recipe has its own destination and retention settings. It cannot change the built-in list.

`TestTransactionsOneDirectory` removes the sample raw source, checks all 171 unspent entries at block 170, then reconstructs the secondary from saved fields and checks every entry again. `TestTransactionsCommonCoverage` deliberately leaves a field behind and checks that membership stops at the earlier block.

### How the Undo row works

Undo is a managed row under Transactions. The three source fields retain their own selection, range and Live controls. Undo reflects the checked state actually saved, including when a field is behind. It has no job or separate data store.

For each block the engine captures the previous record or absence on first change to a key. If its final value equals its prior value, no edit is needed. At commit, one synchronous database batch saves the live changes, checkpoint, reverse log and expiration of old records. Rollback checks the integrity link and reverses the most recent block first. Earlier transactions stay in the range files.

The summary at `GET /api/v1/table/utxo` reports `undo`, `undo_limit`, `earliest` and `undo_max`. With a checkpoint, the number saved is `height - earliest`. Depth zero keeps one checkpoint. Before the first block, an explicitly saved limit can exist as a manifest with no frames or entries. A fresh read without a change creates nothing.

The receipt for a Value or Locking Script chunk covers every header in that chunk. To keep outputs readable when recovery ends partway through it, the state writer saves 80 bytes of header data per reversible height in the same database batch. A full 288-block window adds 23,040 bytes of header payload before database overhead. The high bit in the frame key distinguishes these records from checkpoints. A resumed Transactions run can fill missing headers from an older profile only after checking their hashes against its frames.

On rewind, detached headers can still authenticate the original receipt. Only the prefix matching the selected chain can supply rows. The Spends lookup also checks the original chain of headers and filters out any later spend. Detached verification bytes can outlive a rollback until replay replaces them or the base advances. They cannot extend the recovery window. A changed branch, missing proof or damaged receipt can still require a source review. The engine never rewrites the old Transactions history to complete Undo.

A local client reviews the writable summary and sends `POST /api/v1/table/utxo/undo` with the returned `undo_review` as `review`, integer `depth` from 0 to 4096, `discard` equal to the number of records to remove, and `disable` true only for zero. The writer checks the profile, reviewed revision, source coverage and selected branch between publications. A conflict requires fresh review. Reductions keep the new base checkpoint and remove earlier frames and expired reverse records atomically. Increases take effect on later blocks.

### Reusable Undo for custom recipes

Open **New state index** to define rules independently of the five reviewed recipes. Choosing keyed state declares that a block may replace or remove an earlier result. The compiler exposes this capability on the saved card. Gateway adds the same Undo control to keyed state and copied membership recipes. There is no recovery job for an append-only locator. Each saved revision owns a separate database and recovery window. Only one custom state writer runs at a time.

The author supplies the state transition. The engine saves the first prior entry for each changed key, verifies checkpoints and applies reversals. Setting the limit to zero leaves the current entries intact. Enabling Undo later begins with the next block. A change beyond the window requires a rebuild. This feature leaves full Transactions history in place.

#### Author-defined options and retained entries

In `functions`, `OPTION_BOOL("prune_spent","Prune spent output history?",false)` declares one checkbox. The compiler binds `OPTION("prune_spent")` in a field or a helper function to the selected Boolean before checking the expression. Use up to 16 distinct labels and keys. Keys start with a lower-case letter and allow up to 40 lower-case letters, digits and underscores. Answers, defaults, labels and source belong to the immutable definition. Definitions without options preserve their existing fingerprints.

A keyed index can define `retain`. For example, `!OPTION("prune_spent") || !removed` keeps replacements and conditionally skips removals. The engine evaluates it once per changed key that existed at the start of a block. It sees the earlier value and payload, the change height, the prior creation position, age, key number and state totals. A zero skips the historical copy. A nonzero result stores the earlier entry under the key and change height. Formula errors abort the write. Newly created keys have no prior entry. Multiple writes within a block preserve the first prior value at most once.

Historical rows have their own key range in that revision. Current paging and totals exclude them. Undo keeps its own receipt. Reversing a block also clears the historical rows produced by that block. The editor's **Before change at block** requests an exact change. It does not reconstruct arbitrary points in time.

#### Reclaiming built-in output history

The Transactions dialog uses the same declaration and condition as the unspent history example. The engine owns recovery checks and range-file replacement. Choosing a policy stores the answer. Only a separately confirmed request can rewrite existing ranges. Every further reclaim needs another review. Full history is the default.

The review binds the store and both catalog and state revisions. Reclaim requires continuous native Value and Locking Script coverage and matching Spends and Chain State checkpoints. It rejects pending recovery, incomplete coverage, overlapping plans and stale approvals. Gateway reads the saved Undo records into a temporary view at the oldest supported checkpoint. It checks protected positions against full outpoint identities, verifies the live count and total there, and reconciles eligible gaps with the spending records. Outputs that cannot enter Chain State and historical coinbase replacements are excluded.

A gap marks missing bytes independently of a real zero amount or empty script. Rewriting keeps every original output position and the later spend reference. A replacement is staged and read back before the catalog switches. The job needs temporary memory for protected positions and space for replacement files. Profiles above the current safety bounds fail before publication. An earlier reader can reject the new metadata or sparse encoding.

#### Writing a state definition

Use `format = gateway.index/1`, `table = inputs+outputs` and `storage = keyed`. Each entry contains its last write height and transaction position, an unsigned 64-bit number and optional bytes. Input events run before the outputs of their transaction. A later transaction sees earlier writes in the same block.

| Field | Meaning |
| --- | --- |
| `input_when`, `output_when` | Optional condition before the key lookup. Blank passes. |
| `input_key`, `output_key` | Both use numbers or both use output references. For output references use `OUTPOINT(previous_txid, previous_output)` and `OUTPOINT(txid, output_index)`. Leave all fields of one event blank to ignore it. |
| `input_action`, `output_action` | Return `write`, `erase`, `skip` or `reject`. An erase needs an existing entry. A rejected event fails the block. |
| `input_value`, `output_value` | Number for a write, default zero. Use `exists` to distinguish absence from a stored zero. |
| `input_start`, `input_length`, `output_start`, `output_length` | Byte offset within the verified block and count, default zero. A record can carry at most 1 MiB less its 16-byte prefix. |
| `tx_check`, `block_check` | Optional conditions after a transaction and after its block. Zero or an evaluation error prevents publication. |

Actions and writes can read `exists`, `old_value`, `old_height`, `old_tx_index`, `old_coinbase` and `age`. A missing entry supplies zero for these bindings. Coinbase here means transaction position zero at the previous write. `state_total` and `state_count` are available after key lookup and during checks. Total arithmetic is checked unsigned 64-bit. The engine also bounds the space for pending changes.

The transaction check sees `input_total` (prior values found by selected input keys) and `output_total` (all wire output amounts). A block check has `block_inputs` and `block_outputs` for non-coinbase transactions and `reward_total` for the coinbase. The recipe can read `subsidy` and `block_word0` through `block_word3`, four consecutive big-endian words of the displayed block hash. These let the example restrict historical exceptions to specific blocks. A preview reports whether the event passes its condition and which key it selects. Actions and totals require ordered replay.

#### Revision and recovery boundary

The keyed fingerprint includes the reader contract, the `gateway.keyed/1` state contract and the complete recipe. The recovery depth belongs to the saved result, outside the formula fingerprint. The example files are ordinary imports. A user can reproduce the unspent result from block events with the general keyed writer, without using the reviewed coin projection or an existing Transactions database. The custom result keeps its own selected bytes and has a different storage cost.

The local `POST /api/v1/table/index-recipes` route accepts `status` and `undo` with the same recipe ID and saved revision. The nested `undo` object uses the reviewed limit-change fields described above. Its review binds the result folder, program, checkpoint and saved policy. Recheck after any change. A saved policy governs recovery when a job resumes. A keyed `lookup` takes a `point` with a decimal `number` string, or `txid` and `vout`. An empty point starts a page. Continue using both the previous response's `next` as `after` and its checkpoint `revision` inside the point. The outer revision always identifies the recipe. Decimal strings preserve exact unsigned keys and values.

## What is programmable

**Definition** shows the same function and formula records used for each of the five reviewed tracks. **Byte layout** shows the common reader rules. The reader is pinned in this candidate. User copies can change functions, field bindings and supported key choices. The engine controls row types, block verification, typed storage, scheduling, safe execution and atomic writes. The reviewed Chain State path enforces its Bitcoin rules. On a blank state index the author supplies eligibility, maturity, amount and duplicate rules. The client checks block commitments and selected coin rules. It does not execute full Bitcoin consensus or validate every script.

Function lines use `NAME(argument, ...) = expression`. Each recipe accepts up to 40 functions. The compiler limits arguments, expansion and available inputs. It supports unsigned checked arithmetic and comparisons, `IF`, `AND`, `OR`, `NOT`, `BYTE`, `LE`, `COMPACT_SIZE` and `COMPACT_SIZE_LEN`. Outpoint bindings combine a transaction ID with a numeric formula. Functions can be exchanged with Table when their expressions fit this subset. General workbook scripts and variable-row tables have their own execution paths.

The recipe fingerprint covers the saved definition, including its functions, plus the reader contract. The contract covers byte order, offset origin, row semantics, layout and input names. `COMPATIBILITY.json` records the tested contract and reviewed revisions. A changed import or an unrecognized contract should fail before execution. The fingerprints check consistency. They do not authenticate a recipe author or prove equivalent semantics across future implementations.

## Reproduce the checks from source

- `go test -count=1 -run Timeline .` exercises the current Table tracks, source selection, interrupted writes, restart and rejection of retired controls. Keep the pattern unanchored to include tests with Timeline later in their names. `node scripts/test-index-timeline.js` checks coverage and selection. With Playwright and Chromium available, run `node scripts/test-setup-timeline.js` first with no flags and then with `--blocks` to check both setup choices.
- `go test -run '^Test(Keyed|RecipeUndo)' .` covers the external recipes, first changes, invalid writes, live limits, copy isolation and rollback. Browser stages `keyed keyed-reopen` enter the unspent formulas in a blank editor, exercise an independent numeric index and reopen with raw blocks offline.
- To compare an archive with the external example, run `TestEngineArchiveReplay` with `GATEWAY_ENGINE_EXTERNAL_STATE=unspent`, `GATEWAY_ENGINE_READ_ONLY_ARCHIVE` pointing to a local Gateway profile and `GATEWAY_ENGINE_LAST_HEIGHT` between 170 and 250000. Supply the matching recorded Bitcoin Core `hash_serialized_3` as `GATEWAY_ENGINE_REFERENCE_DIGEST` to verify that checkpoint. This bounded test builds in temporary storage.
- The layout and definitions live in `table_wire_v1.json`, `table_indexes_v1.json` and `table_output_v1.json`. The pinned fingerprints live in `testdata/rc11-index-contract.json`.
- `go test -run '^TestStateUndo' .` checks an empty profile, recovery with raw blocks offline, stale reviews, Live changes and branch invalidation. The browser stages `undo undo-reopen undo-check` cover setup, confirmation, restart, disabling and restoring the default in a disposable profile.
- `TestOutputColumnMasks` exercises all eight selections including position alone. `TestOutputJoinedHistory` compares each storage path with the block source detached. `TestOutputLaterSpendLeavesHistoryUnchanged` checks that spending preserves the original fields.
- `scripts/test-table-rc11.py` exercises review, copies, lookup, restart and removal using disposable profiles. `scripts/test-rc11-upgrade.py` rehearses the selected-store transfer with public sample blocks. It is a test, not a profile converter.
- `TestIndexCostSample` reads an opt-in local archive, writes temporary stores, checks result digests and measures reopen and search. The mixed case runs all five tracks through height 132,000. The recent case runs the four lookups on blocks 980,000–980,255. It omits peer traffic and interactive scheduling.
- `TestRC11ArchiveInspection` checks all directory records plus sampled formulas and searches for aligned permanent tracks. Set `GATEWAY_RC11_ALL_PAGES=1` for a full group and search-page checksum pass. It reads a quiescent profile directly. Do not point any repair or test writer at a running profile.

RC11 includes no inscription preset, specialized inscription reader or prepared inscription results. A user-defined experiment belongs in an independent workbook. Discovering a reveal and retaining its location can be separate from fetching its body later.
