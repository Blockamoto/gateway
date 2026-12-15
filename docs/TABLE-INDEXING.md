# Indexing Bitcoin fields in Table

For a connected run, keep Bitcoin peers and header sync on. The [Table Timeline guide](TABLE-TIMELINE.md) covers choosing a field, setting its range, fetching missing blocks and following new blocks.

For the recovery walkthrough below, use the Windows ZIP with its bundled blocks. Extract the whole ZIP into a short, new folder and open GatewayClient.exe there. Deeply nested Windows paths can prevent extraction of hash-named block files. Keep the marker and data folder beside it. The executable alone does not contain the sample Bitcoin data. Keep existing profiles separate.

## Explore a block

Expand a block to see **Header** and **Transactions**. Both start closed. Open **Header** to inspect the identifier and the six fields in byte order without loading the block body. A header such as `170.header` uses the block height. Select its first cell to inspect the formula.

Open **Transactions** and expand a transaction to choose **Inputs** or **Outputs**. An input offers **Witness items** and **Script tokens**. An output offers **Script tokens**. Open each section independently. A direct jump to a position opens the sections that lead to it.

## First walkthrough

1. Open **Table**. Both ZIPs include blocks 0–170. The expanded local demo also has headers through 979,012 and eleven later full blocks. The compact offline build ends at 170. Check the included READ-ME.txt for the exact selection.
2. Choose **Index → Bitcoin data**. Choose **All fields**, set the inclusive range 0–170, then **Save range**. If the demo already shows verified data at those heights, continue without replacing it. Adding a formula alone never starts an index.
3. Enter the following outpoint in **Find**. It was created in block 9 and spent at input 0 of transaction index 1 in block 170. Use the Table link on either row to jump to its output or input when the block body is available.

```text
0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9:0
```

4. Select **Calculate → Unspent outputs**, enter **169**, then **Calculate**. In **Live**, find the transaction ID above without the final `:0`. The output holds 5,000,000,000 sats. Repeat at 170. The output has left Live and the **Spends** table contains its funding reference.
5. Choose **Save result**. Reopen it from Timeline or the saved calculations list and choose **Replay**. Gateway checks the definition, selected chain, source revision and calculated values. It does not run saved JavaScript just because you opened the list.

## What each control keeps

- **Recipe → Export** saves the definitions of the Table formulas and their helpers. It contains no Bitcoin index. Keep a copy before changing profiles or ports because the open workbook belongs to the browser origin.
- **Index → Block hash** saves the standard header calculation for up to 4,096 heights. A different formula with the same title cannot inherit those checks.
- **Index → Bitcoin data** keeps one source selection of up to 512 consecutive heights and 64 MiB of encoded data. Choose **Fill in fields** within the existing range to add missing groups. Replacing the range requires confirmation and can make dependent calculations stale. Changing the source revision also invalidates calculations when additional fields are filled.
- **Index → Calculate** runs the current Table formulas or an editable example over saved Bitcoin data. The calculation ends at the selected height. Save result is a separate action. Editing a rule creates a different calculation. Replacing another result under the same definition needs confirmation when its range or values differ.

A field shown only on loaded rows has no saved coverage. Field coverage and Timeline refer to the selected Bitcoin chain. A record search over a partial range cannot establish a complete balance or prove that an output remains unspent. For ordered state the source must include uninterrupted history starting at block zero. A valid empty result and a missing source are different outcomes.

## Search a saved column

Create a [secondary index](TABLE-SECONDARY-INDEXES.md) with **＋** beside **Table**. Select a field and name the tab, even before saving any rows. Keep automatic building on to add the lookup when indexing that field. You can also search the saved values before building an index. **Index → Secondary indexes** manages existing lookups independently of your recipe. Each search covers one selected source and lists the checked ranges when coverage is partial. Matches retain their original positions.

## Export the selected Bitcoin rows

1. In **Index → Bitcoin data** choose **Export range**, then **Outputs** and **JSON**. The initial bounds use the two Timeline markers when both are set. Set both heights to **170** to check a single block.
2. Choose **Preview**. Check the range and the count before choosing **Download JSON**. The three outputs should contain 5,000,000,000, 1,000,000,000 and 4,000,000,000 sats in transaction order. CSV gives the same rows. For long identifiers and large integers, use text columns when importing CSV into a spreadsheet. The CSV writer protects text that spreadsheets might interpret as a formula. Use JSON for exact round trips.
3. Try ending at **171** with data saved only through 170. The missing height blocks the download. Review missing data, fill the gap when a source is available, or shorten the selection. A changed source requires a fresh preview. Nothing is fetched from peers to complete an export.

Export follows the selected result type in original order across pages. A search term, a sort or a collapsed branch does not narrow the download. Block hash, saved Bitcoin fields, checked long runs and calculation results each have their own export. A snapshot such as **Live** represents the state as of its ending block, including its hash. Export **History** or **Spends** for dated events. A fully checked interval can have zero events. The preview limits a download to 150,000 rows, four million cells and 64 MiB. Split a large history into smaller intervals.

## Pause a longer run

In the expanded demo, choose **Index → Long runs → New run → Headers only**, set **0** through **1024**, and choose **One chunk**. Check the last verified height, restart the app, then resume the same entry. After a restart, Gateway checks earlier chunks before adding more. A missing local block stops progress at the last complete chunk. Adding the block and resuming preserves the earlier chunks. **Pause after chunk** finishes the current write.

Once every saved chunk has been checked, select **Calculate** on the run or select it in **Saved data**. A header-only run supports header formulas. Transaction fields require indexed transaction data. A completed source range says which inputs were saved. Each calculation has a separate result.

- **Find** accepts a transaction ID, an outpoint, or a spending input. Try `170.1.0` with inputs and outputs saved for heights 0–170. The first number is the block height. Transaction and input indexes start at zero. Find checks the entire selected run and reports ambiguity for repeated IDs. [BIP 30](https://bips.dev/30/) describes the historical duplicate coinbases.
- For a field calculation, try `Next height = height + 1` on Blocks, then set **From block** to 168 and **To block** to 170. The three results are 169, 170 and 171. Explicit references can use earlier blocks in the same verified source.
- **Unspent outputs** and **Address balances** need history from Genesis. **Pause and save** keeps a restart point for the exact rules and data. After resuming, **Verify from Genesis** compares an independent replay before you can save or export the result.
- A single calculation result is limited to 180,000 rows or 48 MiB, with a 32 MiB checkpoint limit. [Long block-level running fields](TABLE-TIMELINE.md#run-a-long-scan-on-windows) on the Timeline save successive results of up to 32,768 heights. Other calculations, including UTXO state, retain their individual limits. A complete header test cannot establish full-chain transaction or balance coverage.
- If Gateway cannot monitor file changes, it can recheck small sources directly. If a large source shows **Verification unavailable**, restore local file notifications and refresh. The saved files remain in place.

## Column order in downloads

Use a heading's dotted handle to drag, move or hide a column. Its menu also restores hidden columns or resets the order. The original Bitcoin positions, recipe and order in Fields stay intact. Table and saved calculation downloads use the column order for each level. Hidden columns are omitted. Parent coordinates and source-only properties may also occur in an exported row. A calculation result has its own column controls. For a [secondary index](TABLE-SECONDARY-INDEXES.md#filter-arrange-and-download-results), the download also follows the filters and sort across all pages.

## Reading the grid

**Fields** shows optional calculations such as witness transaction ID and byte offsets. Height, block hash, transaction ID and original indexes remain visible by default. Script rows show Opcode next to Token.

Use the three horizontal lines in a column heading to open its filter. An applied filter highlights the button and underlines the heading. Open it again and choose **Clear filter** to remove just that condition. The adjacent arrow controls sorting.

Timeline’s **Previous view** restores the earlier zoom, and **Full chain** shows the available range. Both keep your range markers.

## Fixed references in a calculation

On **Blocks**, add each field separately. Use the saved Bitcoin range 0–170 and calculate **Current Table formulas** through 170.

```text
Origin amount = [block.0.tx.0.output.0.value_sats]
Remaining = [block.170.height] - height
```

The first field is 5,000,000,000 throughout. The second starts at 170 and falls to zero. Set the calculation end to 169 and retry. The fixed reference to block 170 should stop the calculation. References can also use a block hash. An anchor needs the selected fields at its own height. Ordinary relative references need coverage at each matching row.

## More tests

- Add **Recipe → Add Bitcoin formulas** and calculate **Current Table formulas**. Compare the fields to the Bitcoin grid. Each instruction keeps its original position after filtering.
- With **Range movements**, check unit 46,000,000,000 against output position `170:1:1:0` (block, transaction, output, offset). These examples demonstrate a recipe's allocation rules.
- In a separate copy of the expanded demo, save **All fields** for block **835664** alone. The metadata and message examples can parse local records. Unspent outputs should request earlier history. Message matches are candidate records. They do not establish balances, valid transfers or ownership.
- A single large block can exceed the preview budget. A failed calculation does not write a partial result. Full-chain resource use, uninterrupted replay and live reorganisation recovery remain unverified.

See **TABLE-FORMULAS.md** for writing formulas and **table-state-guide.md** for the editable state examples.
