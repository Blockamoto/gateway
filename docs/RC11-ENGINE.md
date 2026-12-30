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
            ┌───────────────────┼──────────────────┐
        transactions          inputs             outputs
            │                   │                  │
       byte positions      byte positions     byte positions
       and ID search       and spend links    and optional history
                                │                  │
                                └──────┬───────────┘
                                 current coins
                               and optional undo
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
| UTXO Set | Select outputs to create and inputs to remove. Project values, script spans, maturity and amount checks. | Current outpoints in LevelDB, the checked checkpoint and optionally recent prior values. |

Reviewed locator formulas must match the verified record start. A copy can address a different byte **inside that record**. Unsigned overflow, invalid byte reads and cyclic functions fail. A copied UTXO definition produces an experimental state. For example, dropping a class of outputs can make a later spend impossible to resolve. Run a bounded sample before starting a large job.

### One output position across three tracks

The stable address is the checked block and its zero-based transaction and output numbers. Counts recover the row within each block. A column's local chunk number can change when a user indexes a different range. The reader verifies the block identity and row boundaries before joining data.

- **Value** and **Locking Script** share boundaries when saved together. Existing column chunks remain readable. The reviewed column definition uses the expression engine and is pinned to the Output Locators definition. Its formulas are inspectable. Custom file layouts are outside this revision.
- **Spends** adds a forward link when an input refers to a previous output. Its original sorted search still maps a full transaction ID and output number to an input position. The original amount and script files stay unchanged.
- Each new reviewed Spends block directory starts with `GWOUT01`, one role byte and a four-byte little-endian output count after the existing block header. The low bits record Value (1), Locking Script (2) and Spends (4) selected for that pass. Actual availability comes from checked coverage at read time. Without Spends the native column selections and locator boundaries suffice.
- With permanent Transaction and Output Locators, bit 7 marks a four-byte search hint per transaction. A hint narrows the search. The reader checks the block and transaction number and recovers the full ID before linking a spend. Prefix collisions cannot select a different transaction. A standalone directory stores each transaction ID and a variable-length output count per transaction.
- Only the Spends manifest moves to version 5. Earlier version 3 and 4 ranges remain searchable by outpoint. A range without the new directory needs another saved source of the transaction ID or a rebuild for positional lookup. A missing source leaves the result incomplete.

The local read-only operation `POST /api/v1/table/output-row` accepts `{"height":170,"tx_index":1,"vout":1}` and an optional `block_hash`. It checks selected saved chunks and index pages without reading the UTXO database, opening raw blocks or asking peers. A positive spend can be reported across a gap. Absence gives **unspent** only for an eligible output with continuous spend coverage through the checked tip. The result distinguishes **unknown**, **excluded** and the two historical **replaced** coinbase outputs.

### Where the data goes

Paths below are relative to the selected data or Table folder. The recipe editor displays its destination before a run. The block store and the Table folder can have different roots.

| Folder | Ownership and reuse |
| --- | --- |
| `headers/headers.bin` | Independent header chain. A complete stored block also retains its original header. Deleting old bodies can preserve header history. |
| `indexes/blocks/segments-v3/` | Original block bytes inside frames and a height and hash directory. All recipes can read the same archive. |
| `timeline/table-fields-v1/live/` and `segments/` | Saved column heads and immutable chunks. Live and fixed ranges can be read together by output position. |
| `timeline/table-fields-v1/locators-v1/` | One folder for each reviewed transaction, input, output and spender track. Head manifests select immutable pieces and search runs. |
| `timeline/table-fields-v1/utxo-v1/` | Live coin database, checkpoint and optional undo. The files here form one database. |
| `timeline/table-fields-v1/recipes-v1/definitions/` | Saved copies, indexed by the full revision. |
| `timeline/table-fields-v1/recipes-v1/<revision>/` | Results of that revision only. Folder names encode the full fingerprint in compact base32. A revision can be cleared without clearing the original. |

The three position tracks use compact arrays grouped by block. Per-block checks, parent boundaries, file directories and keyed searches cost additional bytes. Keeping input and output boundaries in their own tracks permits either one to stand alone. Table columns can share compatible parent boundaries. An ordinary history column, an optional search over its values and a mutable state store have different write patterns. Creating a copy reuses source blocks and allocates separate results. Two equivalent copies with different revision identities can duplicate result data. Reading the same blocks through separate jobs can repeat parsing.

## Current coins and recovery

The outpoint key uses the 32-byte transaction ID in wire order and the four-byte output number in numeric sort order. The value includes four bytes of creation height and two of transaction position. That makes **42 logical bytes** before optional details, database keys, compression, checksums, compaction and undo. Value adds eight bytes. Locking Script adds the raw script bytes.

**Chain State** exposes this maintained set as a built-in secondary view next to **Blockchain**. The Timeline still updates it directly from checked blocks. It can run independently of historical columns. The additional view requires no separate store. **Spends** labels the existing spender recipe in the Timeline and preserves its identity.

The local read-only operation `POST /api/v1/table/utxo/page` accepts an empty JSON object, a transaction ID (`txid`), or that ID plus `vout`. Each reply contains up to 25 entries in database key order. Continue with `after` set to the returned `page.next`, the same filter and the original `revision`. A changed revision or branch blocks continued paging. The reader takes no snapshot across requests. It returns the selected height and hash, omits unretained fields, and never consults historical bodies or peers for missing values.

The offline comparison in `TestChainStateMatchesSavedTransactions` reconstructs the sample through block 170 using saved transaction and output locators, Spends, Value and Locking Script. It checks every eligible unspent output against the maintained set after detaching the raw bodies. This is a cross-check. A general rebuild from historical tracks alone would also need continuous coverage, occurrence-aware spending links and historical exception handling.

- A checked set can answer membership at its own checkpoint without an enabled locator track. Value enables the input versus output and block reward checks. With Value disabled these checks are skipped. This build does not automatically retrieve missing coin data through a locator.
- Spent entries leave the live set. A historical field preserves amounts or scripts even after a spend. The spender index identifies a spending input. Missing coverage leaves status unknown.
- With undo enabled, the engine captures the previous value on the first change to a key within each block. Coin changes, checkpoint and recovery records commit together. It retains 288 changes by default, independently of Live or any raw retention window. A recent spend can consume a coin created years earlier. Recent blocks alone cannot restore that coin.
- With undo off, the latest checkpoint and live state remain. If the chain changes beyond retained recovery, rebuild from the original source. Stopping Live never implies permission to discard recovery data.

## What is programmable

**Definition** shows the same function and formula records used for each of the five reviewed tracks. **Byte layout** shows the common reader rules. The reader is pinned in this candidate. User copies can change functions, field bindings and supported key choices. The row types, block verification, typed storage formats, scheduling, safe execution, atomic writes and hard Bitcoin invariants stay in the engine. Examples include value bounds, spend ordering and duplicate-coinbase exceptions. The client checks block commitments and selected coin rules. It does not execute full Bitcoin consensus or validate every script.

Function lines use `NAME(argument, ...) = expression`. Each recipe accepts up to 40 functions. The compiler limits arguments, expansion and available inputs. It supports unsigned checked arithmetic and comparisons, `IF`, `AND`, `OR`, `NOT`, `BYTE`, `LE`, `COMPACT_SIZE` and `COMPACT_SIZE_LEN`. Outpoint bindings combine a transaction ID with a numeric formula. Functions can be exchanged with Table when their expressions fit this subset. General workbook scripts and variable-row tables have their own execution paths.

The recipe fingerprint covers the saved definition, including its functions, plus the reader contract. The contract covers byte order, offset origin, row semantics, layout and input names. `COMPATIBILITY.json` records the tested contract and reviewed revisions. A changed import or an unrecognized contract should fail before execution. The fingerprints check consistency. They do not authenticate a recipe author or prove equivalent semantics across future implementations.

## Reproduce the checks from source

- The layout and definitions live in `table_wire_v1.json`, `table_indexes_v1.json` and `table_output_v1.json`. The pinned fingerprints live in `testdata/rc11-index-contract.json`.
- `TestOutputColumnMasks` exercises all eight selections including position alone. `TestOutputJoinedHistory` compares each storage path with the block source detached. `TestOutputLaterSpendLeavesHistoryUnchanged` checks that spending preserves the original fields.
- `scripts/test-table-rc11.py` exercises review, copies, lookup, restart and removal using disposable profiles. `scripts/test-rc11-upgrade.py` rehearses the selected-store transfer with public sample blocks. It is a test, not a profile converter.
- `TestIndexCostSample` reads an opt-in local archive, writes temporary stores, checks result digests and measures reopen and search. The mixed case runs all five tracks through height 132,000. The recent case runs the four lookups on blocks 980,000–980,255. It omits peer traffic and interactive scheduling.
- `TestRC11ArchiveInspection` checks all directory records plus sampled formulas and searches for aligned permanent tracks. Set `GATEWAY_RC11_ALL_PAGES=1` for a full group and search-page checksum pass. It reads a quiescent profile directly. Do not point any repair or test writer at a running profile.

RC11 includes no inscription preset, specialized inscription reader or prepared inscription results. A user-defined experiment belongs in an independent workbook. Discovering a reveal and retaining its location can be separate from fetching its body later.
