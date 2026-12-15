# Gateway Table preview

Table is the editor and the Bitcoin explorer. An expression applies to one level of the hierarchy. Each result stays beside its original block, transaction, input, output, witness item or script instruction when the native rows are sorted or filtered.

Open **Fields → Field library** to choose from [67 optional fields](TABLE-INDEX-FIELDS.md). You can inspect the formula before adding it. Each selection includes its supporting fields. All 48 functions are available even in an empty recipe.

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

For those five levels the argument must be a numeric source column at the same level. A function can use the result as an input.

### Add transactions and carry a total across blocks

Choose **Fields → Field library → Cumulative output sats**. You can also enter these three formulas in order. Choose the level in the first column before saving each formula.

| Level | Formula | Data needed |
| --- | --- | --- |
| Transactions | `Output sats = OUTPUT_TOTAL(stripped_hex)` | The serialized transaction |
| Blocks | `Block output sats = SUM([transactions.Output sats])` | Every transaction in this block |
| Blocks | `Cumulative output sats = SUM_BEFORE([Block output sats]) + [Block output sats]` | Every block from Genesis through this height |

The first two fields work **on demand** as soon as the required bytes are available. The third **needs history**. For a range calculation, use **Index → Calculate → Current Table formulas** with a checked source that includes headers, transactions and raw blocks. Choose a range beginning at block 0. For a single late block, use the first two fields on their own.

At height 170 the coinbase transaction has one 50 BTC output. The other transaction has outputs of 10 and 40 BTC. The block total is 10,000,000,000 sats and the running total is 860,000,000,000 sats. A sat can be counted again each time it moves. The figures include change and coinbase. No separate fee is added.

**Seeing totals in Table.** A complete calculation or a verified fixed Timeline run can fill the most recent 500 block rows for up to eight history fields in the open session. A displayed value must come from the same formula, saved source revision and block hash. The display never feeds a new calculation. After reopening, run the calculation or replay its saved result to check the numbers again. Use Calculate to inspect older rows and longer values. Live, incomplete and resumed previews cannot fill those cells.

**Transaction groups.** A block expression can pass a whole numeric transaction column as the only argument of a function such as `SUM`, `MIN` or `MAX`. For example, `MAX(transactions.output_count)` finds the most outputs in one transaction. The original order, count and positions matter. Missing rows give **Unknown**. The same rule works for JavaScript copies with one required argument and a rest parameter. For groups larger than 32, Gateway passes the result of the first 32 values as the first argument to the next call, followed by up to 31 more values. Use a function whose partial results combine correctly.

**Starting height.** A block prefix uses Genesis by default. For example, `Since 169 = SUM_BEFORE([Block output sats], 169) + [Block output sats]` gives 50 BTC at 169 and 150 BTC at 170. Before 169 its value is unknown. The optional start must be a constant whole block height. It changes the formula’s fingerprint. Changing a Timeline selection leaves the meaning of the formula intact.

A function declared with `"use prefix"` receives one value at a time. At the chosen start its position is zero. At each later step it receives the previous field value and the earlier result in `this.previous`. The separate `POSITION()` formula continues to return the block height. Fields that depend on a running result inherit its required history. If several starting heights are needed, the earliest one sets the range required for the calculation. No user-supplied starting balance is accepted.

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

A bare name is relative to the current row. Use brackets for calculated names with spaces or fixed paths such as `[block.0.tx.0.output.0.value_sats]`. A full block hash can replace the height. Indexes start at zero. The editor supports same-level formulas, native ancestors, transaction groups on block rows and fixed block, transaction, input and output fields. Missing values show **Unknown**. Open a block to load more of its data. Hover an error cell to see why the calculation failed.

## Read, copy and change a function

Open **Functions** in an empty recipe. All 48 built-in functions are already available. They share the same list, read-only source, description, **Calls** links and **Make a copy** action. A function can call another function by name. Only definitions you create or import appear under **Your functions**.

For example, select **Outputs** and enter `My type = PAYMENT_SCRIPT_TYPE(script_pubkey)` before adding anything from the [field library](TABLE-INDEX-FIELDS.md). On the Genesis output the result is `p2pk`. Inspect `PAYMENT_SCRIPT_TYPE` and follow the link to `PAYMENT_HEX`. Adding **Script type** from the library uses those same functions. Neither action creates a personal function.

1. In **Functions**, select `FORMAT_DECIMAL` under **Built-in functions · Read only**. The source shows how it pads the fractional digits. Select **VALUE** under **Calls** to inspect the named function that checks the integer.
2. Select `FORMAT_DECIMAL` again and choose **Make a copy**. The first copy is named `MY_FORMAT_DECIMAL`. Change its name or code and enter an optional description. Selecting another function preserves your open draft while the dialog stays open.
3. Choose **Save function**. In **Outputs**, add `My BTC = MY_FORMAT_DECIMAL(value_sats, 8)`. The Genesis output gives `50.00000000`. The shipped function remains read-only.

Every built-in uses the JavaScript syntax available in the editor. A call to another function uses its public name. The **Calls** buttons open the corresponding definitions. Saved calls describe the last saved version. A renamed copy can call the same functions or your own replacements.

### Work with the current row and its siblings

`this.position` holds the original zero-based position as a BigInt, or null when unavailable. A prefix function receives a numeric source field in its original order, even when the view is sorted or filtered. Choose **Make a copy** on `SUM_BEFORE` to inspect the addition itself. For example, replace its body and name to count earlier outputs instead.

```js
function EARLIER_OUTPUTS(amount) {
  "use prefix";
  if (this.position === 0n) return 0n;
  return this.previous + 1n;
}
```

The **Insert** menu lists eligible source fields for each saved prefix function. In **Outputs**, compare `Earlier count = EARLIER_OUTPUTS(value_sats)` with `Earlier sats = SUM_BEFORE(value_sats)`. For transaction index 1 at height 170, the second output has one earlier output worth 1,000,000,000 sats. Each transaction starts again at zero. The first call receives null and supplies the initial result. Each subsequent call receives one preceding value, with the last result in `this.previous`. A missing sequence yields unknown. An explicit null stays in its original position, so your function decides how to handle it.

Two other optional directives are available to any JavaScript function. `"use lazy"` defers formula arguments until the function calls them, as in `IF` and `COALESCE`. `"use bytes"` admits large hexadecimal source fields within the processing limits, as in `HASH256`. Calls from JavaScript evaluate their argument expressions before the call.

## Write a reusable function

Choose **Functions** and save a named JavaScript definition.

```js
function DOUBLE(amount) {
  return amount * 2n;
}
```

On Outputs, enter `Double amount = DOUBLE(value_sats)`. Integer fields enter JavaScript as BigInt. Functions can call other saved JavaScript functions by their exact names. Short expression functions such as `DOUBLE(x) = x * 2` are an alternative. Formula names are case-insensitive. Use `FORMAT_DECIMAL` to display units and `QUOTIENT` for integer division.

The standard library ships as statically compiled JavaScript. The worker checks those same declarations under the editor rules. Your code, including any library functions it calls, runs in QuickJS inside a worker. Each call has fresh local variables and a read-only row context. The supported subset includes scalar arguments, local arrays, conditions, loops within time limits, selected string and math operations, optional parameters and rest parameters. Functions return an integer, text, a Boolean or null. There is no host interface for changing the page, writing files or making requests. Imported code should still be reviewed.

## Fewer repeated checks

The transaction count, input and output script sizes and offsets, and witness item sizes and offsets use `COMPACT_SIZE_LEN` to measure the length prefix. For example, 252 takes one byte and 253 takes three. An absent count stays unknown. A negative or oversized count is invalid.

**Block stripped bytes** checks whether this is the block's final transaction in its original order. **Block weight** reads that field. **Block virtual bytes** reads **Block weight**. On earlier transactions the missing value passes through both formulas. Sorting or paging does not move the total to a different transaction.

## Save and share

Use **Description** for plain-language notes, units or examples. **Function fingerprints** shows the source hash and the fingerprint including dependencies. JavaScript comments, including documentation above the function declaration, belong to the saved source. Changing a comment changes both. Updating a description leaves those values and the calculation fingerprint unchanged. Recipes containing descriptions or [secondary index tabs](TABLE-SECONDARY-INDEXES.md) also have a SHA-256 hash over the canonical JSON package. The hash covers tab names, fields and automatic settings. These preferences do not change the formula or saved calculation identity. Import checks that hash before offering to replace your recipe. Older packages without descriptions still work.

A formula fingerprint includes the functions it calls, the functions they call in turn and any calculated fields it reads. For example, editing the single SHA-256 function would change the fingerprints of double hashing, Block hash and the recipe that uses it. A change to an unrelated built-in leaves those fingerprints intact. These checks also apply to saved state and restart points.

Earlier Table recipes sometimes included JavaScript for functions now provided by Gateway. On import, Table checks the saved source, dependencies and package hash when present. Exact matches use the built-in directly. If you changed the code or its description, the import review shows a separate, editable name such as `MY_PAYMENT_HEX`. Table updates the calls that need your version and preserves any other personal functions. Everything runs on the current engine. The old fingerprint is only used to check the incoming definitions.

When opening an older workbook, Table checks its original fingerprint and any package hash before recompiling its definitions. The import review flags earlier recipes. Exact standard byte-length and block-total formulas can be updated automatically. The two totals keep their earlier conditions if their upstream formula has been edited. Simply opening a browser autosave leaves the stored copy intact until you save, edit or export. A saved calculation from the previous rules cannot certify results under the new ones. Recalculate affected fields from saved Bitcoin data. For an older saved Block hash range, review the replacement before confirming. Rebuild old state checkpoints from Genesis.

Each valid edit saves the current recipe in the browser for this Gateway origin. **Recipe → Export JSON** includes all definitions, JavaScript source hashes, dependency fingerprints and runtime versions. Export before moving to another browser, port or machine. The importer checks compatibility and dependencies before offering to replace the active recipe. Fingerprints establish consistency. They do not identify a trusted author.

The grid recalculates loaded pages. For a saved range, use **Index → Bitcoin data**, then **Calculate**. See the [indexing walkthrough](TABLE-INDEXING.md) for offline replay, spending references, editable state examples, long runs and data exports. A recipe JSON contains definitions. Exporting verified rows is a separate step. Old Alchemy and Collections links open Table. This preview does not publish indexes or distribute recipes over the network.

## Development

The local worker bundle is built from the locked packages in `scripts/table-runtime`. Rebuild there with `npm ci --ignore-scripts` followed by `npm run build`. Runtime source and licence notices are embedded for offline use.

Run `node scripts/test-table-expressions.js`, `node scripts/test-table-worker.js`, and `node scripts/test-table-export.js`. For the full editor, run `node scripts/test-table-formulas-browser.js http://127.0.0.1:PORT` and `node scripts/test-table-builtins-browser.js http://127.0.0.1:PORT` against a disposable preview containing blocks 0 and 1. The browser scripts use the local Playwright install and Edge.

Run `node scripts/test-table-bitcoin-formulas.js` to check the exported definitions against boundary cases. Supply a local preview URL as the last argument to replay all transaction rows in block 908657 when that archived source is available. Run `node scripts/test-table-bitcoin-formulas-browser.js http://127.0.0.1:PORT` to exercise the formula buttons and the complete package.
