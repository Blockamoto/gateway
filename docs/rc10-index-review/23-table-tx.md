# Table transaction ID order

[Gateway RC10 review](README.md) · 23 of 52 · Bitcoin Table stores · **Internal Table index**

The full-record Bitcoin Table format has its own transaction lookup inside the saved dataset. It can locate rows already retained by that Table source. Its range can be much smaller than the Timeline transaction index.

## How it works

| Piece | Representation |
| --- | --- |
| Existing transaction rows | Carry transaction identifiers and the parent information needed for that source. |
| txOrder | Sorted array of unsigned 32-bit row numbers. Each number selects a transaction row. |
| Search | Binary-search the sorted order, compare IDs in the source rows and examine all equal matches. |
| Added array size | Four bytes per indexed transaction before enclosing file metadata. The ID stays in its source row. |

## Why another transaction search exists

This format gives a bounded Table dataset a fast internal search over its own records. It uses an ordering of those rows. The separate Transaction Locators track can instead answer a chain-position question over its own selected ranges, including times when a stored Table source is absent.

A column-only selection bypasses construction of this full-record ordering. A user may still choose a separate search over a retained transaction ID column. That creates a Table search with its own source binding.

## After removing raw blocks

If the dataset, its transaction rows and their identity checks remain available, the row order still refers to those rows. It cannot recover omitted fields or expand beyond the dataset.

## Review point

Reuse an existing search only after checking that chain identity, coverage, duplicate handling and retention match the question being asked.

## Evidence

Gateway RC10 · [bitcoin_table_bitcoin.go](../../bitcoin_table_bitcoin.go) · [bitcoin_table_lookups.go](../../bitcoin_table_lookups.go) · [table_explorer.go](../../table_explorer.go)

## Related reading

[13  Transaction ID search](13-txid.md) · [24  Table outpoint order](24-table-spend.md) · [31  User-created Table indexes](31-secondary.md)
