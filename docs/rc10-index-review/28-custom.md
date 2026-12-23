# Custom field definitions and results

[Gateway RC10 review](README.md) · 28 of 52 · Custom fields and search · **Optional Table storage**

A formula can compute a value that never appeared in the Bitcoin block. There is no original byte position for twice an amount. A position can help retrieve the source. The result needs a calculation or its own saved bytes.

## From the editor to a saved result

| Stage | What persists or is checked |
| --- | --- |
| Draft | The browser holds workbook edits. A selected isolated plan crosses into the approved worker. |
| Input plan | Choose matching saved fields, supported earlier results or checked block reads. Hold the selected source identity, selected chain and interval. |
| Execution | Check approved definitions and declared dependencies. A plan may compute intermediate fields yet keep only the requested result. |
| Saved result | A calculation file under calculations/ or live/calculations/ carries definition and value data with checks for identity and integrity. |

## Inside an individual calculation file

The binary header uses 192 bytes for format, network, range, lengths, calculation identity, source revision, block anchor and result digest. A 32-byte seal and an optional 32-byte segmented source identifier accompany the definition and result JSON.

The result can include compact groups, row positions, values and a summary. The compact transaction groups carry height, block hash and transaction number. A saved result is evidence of what the run produced. Repeating the computation depends on its exact definitions, dependencies and source bytes remaining available.

## What to review next

A direct native field reference, a calculated value and a searchable result have different costs. A user should be able to tell which one is being retained. Creating the search is a distinct instruction.

## Review point

For a pure field reference, consider a checked link when the source lifetime is guaranteed. Keep a real output vector for computed values that must survive source removal.

## Evidence

Gateway RC10 · [table_field_books.go](../../table_field_books.go) · [table-track-jobs.js](../../ui/shell/table-track-jobs.js) · [table-scan.js](../../ui/shell/table-scan.js) · [bitcoin_table_calculations.go](../../bitcoin_table_calculations.go)

## Related reading

[29  What one custom field costs](29-custom-cost.md) · [30  Child rows and their indexes](30-child.md) · [31  User-created Table indexes](31-secondary.md)
