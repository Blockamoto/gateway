# Gateway Table preview

Table is the editor and the Bitcoin explorer. An expression applies to one level of the hierarchy. Each result stays beside its original block, transaction, input, output, witness item or script instruction when the native rows are sorted or filtered.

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

This preview recalculates loaded pages. It does not publish an index, retain state between blocks, automatically follow spends or exchange recipes with peers. Existing saved results remain under **Collections**. Old Alchemy links open Table.

## Development

The local worker bundle is built from the locked packages in `scripts/table-runtime`. Rebuild there with `npm ci --ignore-scripts` followed by `npm run build`. Runtime source and licence notices are embedded for offline use.

Run `node scripts/test-table-expressions.js`, `node scripts/test-table-worker.js`, and `node scripts/test-table-recipe-columns.js`. For the full editor, run `node scripts/test-table-formulas-browser.js http://127.0.0.1:PORT` against a disposable preview containing blocks 0 and 1. The browser scripts use the local Playwright install and Edge.
