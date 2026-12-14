# Gateway Table preview

Table is the editor and the Bitcoin explorer. An expression applies to one level of the hierarchy. Each result stays beside its original block, transaction, input, output, witness item or script instruction when the native rows are sorted or filtered.

## Inspect Bitcoin fields

Each grid starts with its identifiers, followed by the fields encoded in the Bitcoin data. Custom calculations, byte measurements and other derived fields appear to their right. The transaction index and transaction ID come first. The witness transaction ID sits with the other calculated fields.

Select a calculated heading such as **Block hash**, or click a value in that column, to inspect the formula in the bar. The arrow beside a calculated heading sorts the column. The disclosure button expands a row. When you have unfinished edits, selecting cells preserves your draft. Select a heading and press Enter to include its formula in your recipe at its current position. Give the calculation a different name to compare a second column with the original. **Recipe → Add Bitcoin formulas** adds the complete set. You can also import [Bitcoin fields](examples/bitcoin-fields.table.json).

| Scope | Formula |
| --- | --- |
| Blocks | `Block height = POSITION()` |
| Blocks | `Block hash = REVERSE_BYTES(HASH256(header_hex))` |
| Transactions | `Transaction index = POSITION()` |
| Transactions | `Transaction ID = REVERSE_BYTES(HASH256(stripped_hex))` |
| Transactions | `Witness transaction ID = REVERSE_BYTES(HASH256(raw_hex))` |
| Transactions | `Transaction weight = 3 * BYTE_LEN(stripped_hex) + BYTE_LEN(raw_hex)` |

`HASH256` applies SHA-256 twice to bytes represented in hex. `REVERSE_BYTES` puts the digest into display order. A block hash uses the [80-byte header](https://developer.bitcoin.org/reference/block_chain.html#block-headers). The two transaction IDs use the [serializations defined in BIP 141](https://bips.dev/141/#transaction-id). They agree when the transaction has no witness.

### Source positions

`POSITION()` reads the zero-based place of the current record within its source. The chain supplies the height, starting with Genesis at zero. Bitcoin’s parser supplies the original order of transactions within a block, inputs and outputs in their respective lists, witness items within a stack and instructions within a script. Filtering for a repeated opcode keeps the index of every occurrence. A script instruction’s position counts instructions, while its byte offset counts bytes.

These numbers come from the same source coordinates that drive navigation. They cannot be reconstructed from one isolated row’s bytes. Sorting, filtering and paging leave them unchanged. Missing position data yields **Unknown**. In a formula such as `Output number = POSITION() + 1`, the displayed numbering starts at one and the underlying output index still starts at zero. To pass the position to a custom JavaScript function, use it as an argument in the formula.

### Running sums and byte offsets

In **Transactions**, select the **Offset** heading to inspect the formula. Choose **Insert → Sum before this row** to use the same operation in your own calculation.

```text
Transaction offset = BYTE_LEN(parent_block.header_hex) + COMPACT_SIZE_LEN(parent_block.transaction_count) + SUM_BEFORE(length)
```

Offsets count bytes from the start of the block. In block 908,657 the header occupies 80 bytes and the count of 3,113 transactions occupies three. The first transaction starts at byte 83. Its 378 bytes place the next transaction at byte 461. `COMPACT_SIZE_LEN(n)` returns the encoded width of an unsigned Bitcoin count or length.

`SUM_BEFORE(field)` adds a numeric source column over all earlier items with the same parent, excluding the current item. The first item starts at zero. Sorting, filtering or opening a later page leaves the sum unchanged. An earlier missing value makes that field’s sum unknown. Other columns still work.

| Scope | Example | What it adds |
| --- | --- | --- |
| Transactions | `SUM_BEFORE(length)` | Full sizes of preceding transactions in this block, including witnesses |
| Inputs | `SUM_BEFORE(script_length)` | Earlier input script sizes in this transaction |
| Outputs | `SUM_BEFORE(value_sats) + value_sats` | Output amounts up to and including this output |
| Witness items | `SUM_BEFORE(length)` | Earlier item sizes with length prefixes, within this input |
| Script instructions | `SUM_BEFORE(length)` | Bytes consumed by earlier instructions in this script |

The argument must be a numeric source column at that level. You can pass the result to your own function. Summing arbitrary calculated expressions and accumulating across the block chain are outside this preview.

The block and its header start at zero. Input and output starts use the parent transaction’s position, version width, optional witness marker and flag, and the encoded counts. Outputs also use the byte size of all serialized inputs. Witness and instruction offsets use the parser’s stack and script starts as anchors. Table retains those anchors and the original byte positions for navigation and comparison.

### What the 69 columns represent

| Level | Identifiers | Bitcoin data | Further measurements and calculations |
| --- | --- | --- | --- |
| Block | Height, hash | Transaction count | Block start and length, count offset and length, difficulty period, halving era, subsidy |
| Header | Header ID | Version, previous block hash, Merkle root, timestamp, bits, nonce | Header start and length |
| Transaction | Index, transaction ID | Version, marker, flag, input and output counts, locktime | Total and stripped bytes, weight, witness flag, witness transaction ID, coinbase check, byte start |
| Input | Index | Previous outpoint, script bytes, sequence, witness count | Input bytes, script start and length, byte start |
| Output | Index | Amount and locking script | Output bytes, script start and length, byte start |
| Witness | Item index | Stack count and payload | Item bytes, payload start and length, possible script, byte start |
| Script token | Instruction index | Instruction and extracted payload | Opcode number, instruction bytes, data push flag, parse error, byte start, payload start and length |

Header ID uses `Header ID = CONCAT(POSITION(), ".header")` in the block scope. For example, `170.header` identifies the header within block 170 on the selected chain. The block hash distinguishes competing blocks at a height.

The 45 formulas evaluate the loaded rows. Running sums also include earlier siblings outside the page. Table compares the results with Gateway’s Bitcoin parser. A disagreement flags the cell and leaves the original navigation and sort keys intact. The position formulas expose the parser’s source order and do not independently verify it. Block length uses a measured end position in the local source. This shares a measurement with the parser. It cannot be inferred from the header alone.

Open a block to load its body before checking body-dependent values. A hash-only record can still display its existing hash when there are no header bytes to recompute it. Missing values never certify a match. A witness candidate checks only stack shape, including a possible annex. It does not prove the spending conditions.

`BYTE_AT(hex, index)` uses a zero-based index. `BYTE_LEN(hex)` counts bytes. `BIT_RSHIFT(integer, count)` shifts an integer right. The large raw inputs are bounded to the size of a block. JavaScript functions still have a smaller input limit.

## Try the example

1. In Table, select **Recipe → Import** and choose [block-rewards.table.json](examples/block-rewards.table.json). Review the definitions. Importing replaces the open recipe, so export any existing work first.
2. At height 1, **Next halving** shows 210000 and **Blocks left** shows 209999. Click either heading to edit its formula. In **Functions**, inspect how `NEXT_HALVING` calls `ERA`.
3. Expand block 0, transaction 0 and output 0. **Amount BTC** displays 50.00000000. Its script has two instructions with **Push size** values of 65 and 0.

## Create a field

Choose **+ Field**, pick a row level and enter the name and calculation together. Press Enter or the check mark. **ƒx** opens a larger editor. **Insert** lists the current level's native fields, calculated fields, parent fields and functions.

| Level | Formula |
| --- | --- |
| Blocks | `Next height = height + 1` |
| Blocks | `Distance = [Next height] - [block.0.height]` |
| Transactions | `Block time = parent_block.timestamp` |
| Inputs | `Outpoint = CONCAT(prev_txid, ":", prev_vout)` |
| Outputs | `Amount BTC = FORMAT_DECIMAL(value_sats, 8)` |
| Outputs | `Parent ID = parent_tx.txid` |
| Witness items | `Payload size = data_length` |
| Script tokens | `Push size = IF(is_push, data_length, 0)` |

A bare name is relative to the current row. Use brackets for calculated names with spaces or fixed paths such as `[block.0.tx.0.output.0.value_sats]`. A full block hash can replace the height. Indexes start at zero. The prototype supports same-level formulas, native ancestors and fixed block, transaction, input and output fields. Missing values show **Unknown**. Open a block to load more of its data. Hover an error cell to see why the calculation failed.

## Inspect a built-in function

Open **Functions** and choose a name under **Built-in functions · Read only**. You can also click a name in **Syntax and built-in functions**. Try `FORMAT_DECIMAL` to see why eight places give you text with trailing zeros. Expand **JavaScript helpers** where available to see the routines the function calls.

The editor shows the JavaScript used by the formula engine. Some functions use information supplied by the interpreter. For example, `POSITION()` receives the original coordinate and `SUM_BEFORE(field)` reads totals computed in source order by Gateway. Those inputs are separate from the arguments you type in the formula bar.

You can select and copy the source. Save, Delete and the save shortcut are unavailable for built-ins. Switching back to your own function restores your draft while this dialog is open. Built-ins remain part of the runtime. The recipe exports your own definitions, and your JavaScript runs in a separate sandbox without direct access to interpreter internals.

## Write a reusable function

Choose **Functions** and save a named JavaScript definition.

```js
function DOUBLE(amount) {
  return amount * 2n;
}
```

On Outputs, enter `Double amount = DOUBLE(value_sats)`. Integer fields enter JavaScript as BigInt. Functions can call other saved JavaScript functions by their exact names. Short expression functions such as `DOUBLE(x) = x * 2` are an alternative. Formula names are case-insensitive. Use `FORMAT_DECIMAL` to display units and `QUOTIENT` for integer division.

JavaScript runs in a separate worker with a fresh QuickJS context per call. The supported subset includes scalar arguments, local variables, conditions, bounded execution of loops and selected string and math operations. Functions return an integer, text, a Boolean or null. There is no host interface for changing the page, writing files or making requests. Imported code should still be reviewed.

## Save and share

Each valid edit saves the current recipe in the browser for this Gateway origin. **Recipe → Export JSON** includes all definitions, JavaScript source hashes, dependency fingerprints and runtime versions. Export before moving to another browser, port or machine. The importer checks compatibility and dependencies before offering to replace the active recipe. Fingerprints establish consistency. They do not identify a trusted author.

The grid recalculates loaded pages. For a saved range, use **Index → Bitcoin data**, then **Calculate**. See the [indexing walkthrough](TABLE-INDEXING.md) for offline replay, spending references, editable state examples, long runs and data exports. A recipe JSON contains definitions. Exporting verified rows is a separate step. Old Alchemy and Collections links open Table. This preview does not publish indexes or distribute recipes over the network.

## Development

The local worker bundle is built from the locked packages in `scripts/table-runtime`. Rebuild there with `npm ci --ignore-scripts` followed by `npm run build`. Runtime source and licence notices are embedded for offline use.

Run `node scripts/test-table-expressions.js`, `node scripts/test-table-worker.js`, and `node scripts/test-table-export.js`. For the full editor, run `node scripts/test-table-formulas-browser.js http://127.0.0.1:PORT` and `node scripts/test-table-builtins-browser.js http://127.0.0.1:PORT` against a disposable preview containing blocks 0 and 1. The browser scripts use the local Playwright install and Edge.

Run `node scripts/test-table-bitcoin-formulas.js` to check the exported definitions against boundary cases. Supply a local preview URL as the last argument to replay all transaction rows in block 908657 when that archived source is available. Run `node scripts/test-table-bitcoin-formulas-browser.js http://127.0.0.1:PORT` to exercise the formula buttons and the complete package.
