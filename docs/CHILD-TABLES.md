# Child tables

A child table produces zero or more rows per parent. You can inspect the rows under a parent in Table or open a separate tab containing saved rows across block ranges.

## Define and inspect a table

1. In **Table**, choose **Tables** and **New**. Pick the parent rows and give the table a name.
2. Set **Rows per parent** to an expression returning the number of rows to produce. Add fields with **+ Field**, one `Title = expression` per field. The zero-based `occurrence` counts children of one parent. The zero-based `transaction_ordinal` counts them across parents within a transaction.
3. Add functions under **Functions for this table** if needed. **Copy workbook functions** makes a separate copy. Review imported functions before using them.
4. Select **Check formulas**, then **Save table**. Expand a parent in the main Table and open the named group to preview its children. This evaluates the local formulas for inspection.

For example, choose blocks, set the count to `2` and add `Number = occurrence + 1`. Each block has two children numbered 1 and 2. **Inscriptions example** loads an editable witness recipe using the same tools.

Use **Find a field** to narrow the editor by field name. Saving and exporting keep every field, even when you filter the list. Loading an example beside an existing table suggests a separate name. Your original definitions and results remain available.

Definitions live in this browser profile and origin. **Export JSON** saves the definition, including its functions. Use **Import…**, review it, then save it in a different profile. The JSON does not contain block data or saved results.

## Save and open results

1. On the Timeline, choose the range, arm the child fields you want to keep and select **Play**. Saving a definition alone does not store calculated rows.
2. Select **Tables**, choose the saved name and select **Open table**. The tab combines available ordinary and Live ranges matching the current local recipe. It reads saved values without executing formulas from stored results. Editing the recipe can change which results match.
3. Check **Coverage & lookups**. Gaps are missing block intervals between saved ranges. A partially saved column covers only some of those ranges. **Not saved** marks a field outside that projection. A dash marks a null result. A covered block may legitimately have no matching children.
4. Choose ascending or descending original position. **Previous** and **Next** page through 25 rows by default. You can choose up to 100 rows per page. Expand long values to see and copy the complete text.
5. Choose a column and enter an exact value or an inclusive range, then select **Search**. The status shows whether search used an index, scanned saved rows or did both. A partial search can only find values where that column was saved. **Clear** removes the search.
6. Select **Show** to inspect the original occurrence in the main Table using local parent data. This can evaluate the local recipe. If the parent is unavailable, the saved row remains readable without a peer download.

**Refresh** checks for changed source revisions. Opening a tab can recheck local source chunks. For unavailable ranges, finish checking the sources in **Long runs** and refresh. Viewing a saved page does not independently replay the calculation.

See [Global tables](GLOBAL-TABLES.md) to open a field as a table, inspect automatic lookup settings or follow a row to its related transactions, inputs and outputs.

The browser remembers open tabs and the active saved table for the next default visit to Table. An explicit block destination takes priority. **Close tab** removes the tab without deleting its definition or saved results.
