# Child rows and their indexes

[Gateway RC10 review](README.md) · 30 of 52 · Custom fields and search · **Optional Table storage**

A custom operation can return several child rows from one parent. A transaction output can also have several derived script rows. A row number in that result describes a logical occurrence. Its physical bytes may be in a saved calculation.

## Which identity belongs where?

| Identifier | Purpose |
| --- | --- |
| Source and range | Identify the input data, committed revision and covered blocks. |
| Parent position | Identify the exact occurrence in the source, including the transaction and the relevant child number. |
| Child number | Distinguish repeated rows under one parent, including equal values and preserved row order. |
| Search key with row number | Optional way to find a retained result by value. Its meaning depends on the selected source, table and field. |

## Reading and keeping a result

The child path can read its stored result and recover parent relationships. A compatible user-created index can narrow candidate rows. The reader resolves those candidates against the result. A child label on its own is insufficient to identify an independent file.

If a child is derived from script instructions, finding the output start still leaves the script to decode. Persisting the derived rows can save repeated computation, especially after pruning. A missing source can prevent a fresh check even while a retained calculation can still be viewed.

## Where data can repeat

Packing each row’s full parent identity would repeat it for every sibling. Grouping helps. Further sharing is safe only when parent order, filtering, duplicate occurrence rules and source revision match.

## Review point

Test a parent with zero children, repeated equal children and reordered results. A search hit must still open the exact source occurrence after a restart.

## Evidence

Gateway RC10 · [table-child-tracks.js](../../ui/shell/table-child-tracks.js) · [bitcoin_table_child_lookup.go](../../bitcoin_table_child_lookup.go) · [bitcoin_table_secondary_sources.go](../../bitcoin_table_secondary_sources.go)

## Related reading

[28  Custom field definitions and results](28-custom.md) · [31  User-created Table indexes](31-secondary.md) · [26  Table segments and shared boundaries](26-shapes.md)
