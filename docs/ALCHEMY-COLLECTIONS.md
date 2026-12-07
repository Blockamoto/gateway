# Working with saved Alchemy results

Save a recipe, arm it in Timeline and run it over the required blocks. Open **Table → Collections** or enter `collections.gateway` in the top bar. Each request uses a particular recipe revision. An earlier revision's coverage cannot fill a gap in a newer one.

## Trace a reused vial

In Overview, choose **Source details** beside the saved input. Process opens the same read-only panel under Requirements. It shows the pinned recipe ID and revision, the collection and any selected field. When the current catalogue matches that exact source, it also shows the producing branch and the original vessel type. A change of revision or a missing field leaves the reference intact and hides unverified steps. This describes the recipe only. Run Test still checks the saved blocks before using them.

## Reading the glassware

In **Table → Bitcoin → Fields**, search by recipe name. Tick a saved result to add its column beside the Bitcoin fields. Expand a block, transaction or input to see deeper rows. Selecting a column only reads saved data. It never starts a recipe. Choose the field name to inspect its saved values directly.

Each value needs a matching position in the same block and recipe revision. A transaction total belongs on its transaction row. A UTXO creation belongs on the new output and a spend belongs on the spending input. Multiple matches open a detail view. **No match** means a checked position has no matching result. **Not indexed** means no saved coverage. A missing or changed source cannot supply a value.

**Table → Collections** lets you browse the full recipe independently of individual Bitcoin rows. Choose the recipe, collection and optional field, then **Show**. Use this view for results spanning multiple blocks, for state snapshots and for results without a matching Bitcoin position. Returning to Collections restores the controls for the same revision. Press **Show** to refresh the rows.

Collect and Overview infer each vessel from the branch that feeds it. No storage settings are required.

| Vessel | Meaning | Example |
| --- | --- | --- |
| Records · vial | Values or records at individual positions | An output amount or a filtered set of ledger changes |
| Aggregates · graduated cylinder | Results combined across a group or time range | A sum per transaction, a running total or a count every 32 blocks |
| State · round reservoir | A whole supported ledger or a balance snapshot | An address ledger, unspent outputs or sat ranges |

**Records** lists saved updates even for a state vessel. To see balances at a particular height, choose **Balances** and set **As of block**. A filtered stream alone cannot establish a complete balance. A recipe can collect several outputs with different numbers of rows. Gateway keeps them separate and uses their saved positions to relate them. The glassware affects presentation only. It does not alter stored recipes, revisions or indexed results.

## Before you run a query

Expand **Recipe coverage at open** to see the saved ranges listed for this revision when Collections opened. The summary shows the first gap between listed ranges. It uses the existing recipe listing and does not scan the entire index. In Spend links the disclosure also identifies the selected funding recipe’s coverage.

- **No saved blocks** means the listing found no results on the selected chain. An indexed block with zero matching rows still counts as a saved block.
- **Partial listing** means more blocks may exist beyond the displayed range. The listing checks up to 4,096 saved anchors. **Coverage unavailable** means the listing cannot establish the range.
- **Show** checks the actual request, including any missing blocks. A listed block alone does not prove that a particular field was saved. When the latest height is unknown, snapshots, Balances and Positions require **As of block** unless opened with a specific height.

Switch to Bitcoin and back to refresh the recipe listing. Search spans recipes and reports coverage by source.

## Unspent outputs at a block

In **Records**, select an unfiltered UTXO, address or sat range ledger. Under **View**, choose **As of block**, enter a height and choose **Show**. The snapshot includes outputs created earlier that remain unspent after the selected block. **Records** shows saved events across a range instead. Selecting a different vial resets the view to Records.

A directly collected ledger field such as an amount can also show a snapshot of just that field. A filtered event stream or a history of created outputs cannot establish the live set. For totals grouped by holder, use **Balances**.

The first page checks saved history from Genesis. **Next** and **Previous** stay on the same block, recipe revision and saved snapshot. An empty page can have a next page because other kinds of saved keys share the index. If a page expires or its source changes, choose **Restart from page one** to verify history again. An unavailable snapshot leaves the unspent set unknown.

## Records and Search

Choose one collection and an optional scalar field inside its records. Leave the exact value blank to browse. Block bounds include both endpoints and default to the saved extent. A checked block can have zero matches. Missing blocks remain unknown. Click a position to open it in Table. Positions on different vials can differ, even within one transaction.

Tick **Searchable** to include that field in top-bar queries such as `find 5000000000`. This preference belongs to the current browser origin. A 64-digit hexadecimal query following `find` searches eligible transaction ID sources automatically. Use Search → Searchable fields for another kind of 64-digit key. If ordinary transaction resolution fails, choose **Search saved transaction IDs**. A saved coordinate can identify a transaction even if the original block is unavailable.

For transaction ID searches, Gateway groups matching rows by block height and transaction index. If three recipes saved the same payment, the position appears once with all its sources. The same ID at different heights produces separate positions. Conflicting block hashes at the same height suppress the navigation buttons. The native lookup fallback uses the same grouping.

Search checks up to twelve collections from the same recipe revision and block range together. Each collection keeps its own match count, coverage and paging information. If a group fails, Search tries the sources individually and identifies any unavailable ones. Cancelling a search stops these retries.

Select **Saved values** beside a transaction position to read the collected data without requesting a raw block. Choose a source under **Saved collection**. **Source details** identifies the transaction, selected block hash, recipe revision and saved result. Gateway checks those identities again for each page. Long values are previews up to 4,096 UTF-8 bytes. **Back to results** or Escape returns to the same search. The separate position button still opens the Bitcoin view, which may need a block source.

Expand **Coverage by collection** to see the checked ranges, gaps and unavailable sources. Search previews up to 200 distinct positions per collection. **View saved rows** starts a fresh query in Records with the selected field and range, where you can page through the underlying rows. A filtered recipe can establish a match within what it saved. An absence there does not rule out a transaction elsewhere.

The first exact lookup builds local search files on demand for saved packs. Subsequent searches check the source and reuse matching files. Changing a range or filter starts a new search. When a saved result changes between pages, use **Restart from page one** to read the latest results. The browser shows up to 40 rows per page, or the first three matches per collection in cross-collection search. Click a collection header for the full paged list. A repeated page can reuse match counts for unchanged search files. Fresh searches recheck candidate pages. Choose **Cancel lookup** to stop a search while keeping the selection. Long values may be abbreviated. The original collection stays intact.

## Balances

Choose a whole BRC-20 balance change record, an Address UTXOs ledger or a whole Memory record with one writer for that store. Select **As of block** and press **Show**. Enter an exact ticker, address or first key to limit results. The sweep reads continuous saved changes from the recipe origin. It keeps the last value for each key even if it did not change at the selected height. The view refuses broken history, incompatible sources and stale snapshots. Use **Previous page** or **First page** to move back within a completed balance check. Cancel a long check to keep the filters and discard the partial results. After three minutes idle, a restart or eviction, choose **Restart from page one** to check history again. A large set may require a narrower filter.

For address ledgers, **Unspent holdings only** checks the saved range and reads the checkpoint directly. It skips inactive addresses and omits last-change heights. Clearing the box returns to the historical sweep.

These results inherit the underlying recipe's rules. The experimental BRC-20 tracker covers classic tickers. A complete history for a recipe cannot by itself prove agreement with another indexer.

## Spend links and Positions

**Spend links** accepts a transaction ID and output number separated by a colon, or a spending input such as `i0.2.800000` (input 0 in transaction 2 of block 800000). It uses saved transaction coordinates and previous output references. Values and scripts appear when retained. A missing spender alone leaves status unknown. A verified unspent checkpoint can establish that an output remained live at the selected height.

If a different recipe kept the original outputs, choose **Funding recipe** in Spend links. Eligible sources collect Transactions, Outputs, Amount or Output script directly. A filtered or calculated column cannot establish the original output. The selected source can supply the amount, script or both. Its coverage and revision appear separately. Leaving the selector on **Selected recipe only** keeps the lookup within one recipe.

For example, a spending input at block 101 can point back to an output from block 1. Set the main range to 101–101 and select the earlier output collection. Gateway looks up the transaction ID and output number in that collection through the spend height. Seeing the funding amount does not show that the output is still unspent. Missing funding evidence stays unknown, and ambiguous or conflicting evidence stops the lookup.

**Positions** appears only when the selected recipe collects a complete, unfiltered Sat ranges ledger from Genesis. The view shows how the recipe takes sats, fills outputs and reserves fees. Historical rows, filtered events and individual fields remain available in Records. Enter a sat number or `TXID:output:offset` and the snapshot height. The output direction uses a keyed lookup. Searching by sat number scans live ranges in bounded pages and may take time. Leaving the view cancels that search. No live position and no verified snapshot are distinct results.

A fresh holdings, sat or Table snapshot request verifies the saved units and their links back to the track origin. This initial check grows with the history. Table can reuse that verification in either direction for five minutes from the first page. Sat continuations have a five-minute window after each page. They still check the selected header and checkpoint. Start a fresh lookup to recheck the earlier files after a repair. Restarting Gateway also expires those continuations.

## Recovering saved fields

A recipe can report a checked block even when its saved values can no longer be read. In **Records**, open **How to recover saved fields** for the affected height and storage folder. **Saved results** also shows the block hash, recipe revision and result ID. A missing page means the file was absent. Damage means a length, checksum or data check failed. An unreadable page calls for checking access to the index drive first. None of these proves that a raw Bitcoin block is missing or that the recipe found zero matches.

An error naming `track-results-v1` means the recipe's own result pack could not be read. The error identifies the affected block. Restoring only shared fields cannot replace a missing receipt.

1. Check the configured index location and drive access. A different collection may still work. Other recipes can depend on the same page.
2. Close Gateway before copying data. Preserve the profile and any separate index folder together. Recipe definitions live under `recipe-workbench/track-definitions-v1` in the profile. The index folder contains `recipe-workbench/track-results-v1`, `block-dex-v1` and `range-dex-v1` under the same workbench directory. Keep the full directories, including checkpoint data and the pack and index files.
3. Test a matching backup in an isolated copy. Mixing files from different snapshots can break references. If you choose **Repair result** in Saved results, Gateway needs verified source bytes for the selected block and any earlier state the recipe requires. An unavailable earlier checkpoint may need recovery first. Reading the error does not initiate repair.
4. After restoration, start a fresh search. Verify the expected height, hash, revision and values. Check any other recipes that used the affected data.

## Checks for contributors

Use a disposable offline test profile in `build/review/collections-candidate/profile` with headers and raw blocks 0 and 1. Start the test executable there, then run `node scripts/seed-collection-browser.js --seed-offline-qa` and `node scripts/test-collection-browser.js`. The fixture refuses other recipe definitions. The browser checks use Edge and Playwright at desktop and narrow widths. No test requires importing a user's indexes.

For a saved-only check, stop the disposable candidate, then create a separate offline profile under `build/review/collections-no-bodies/profile`. Copy the fixture settings, header file and the three recipe-workbench directories `track-definitions-v1`, `track-results-v1` and `block-dex-v1`. Leave raw blocks and provider data out. Start the test executable with that profile and run `node scripts/test-collection-browser.js --saved-only`. The shared field pages are essential even when raw blocks are absent. Run `node scripts/test-saved-tx-detail.js` for paging and interrupted requests.

For the missing-page test, create another disposable offline copy in `build/review/collections-broken-dex/profile` with the same headers, settings, definitions and results. Omit the shared field directories when copying. Start the preview there and run `node scripts/test-collection-browser.js --missing-fields`. The test checks both Collections and Saved results without requesting a repair.
