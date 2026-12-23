# What one custom field costs

[Gateway RC10 review](README.md) · 29 of 52 · Custom fields and search · **Measured experiment**

A calculation on **5,882 outputs** in block **434,499** doubled each output amount in satoshis. RC10’s compact result still spent more bytes identifying parent transactions than storing calculated values.

## Breakdown of the result JSON

| Result component | Bytes | Share |
| --- | --- | --- |
| Parent groups for 2,712 transactions | 342,721 | 69.6% |
| Output positions | 12,099 | 2.5% |
| Doubled integer values | 137,466 | 27.9% |
| Remaining JSON structure and metadata | 276 | Under 0.1% |
| Total | 492,562 | 100% |

## What the comparison covers

The same worker generated 490,995 bytes for an unchanged amount and 390,174 for a yes-or-no threshold. Repeated runs of the doubling example matched, and every doubled value was checked. These figures cover the serialized result only. They exclude headers, definitions, indexes, the source and disk allocation.

As a scale reference, the original fixed eight-byte amount values alone would occupy **47,056 bytes**. One packed Boolean per row would need **736 bytes**. Both comparisons leave out grouping, missing values, source identity checks and format overhead. A custom integer can also exceed the width of a native amount.

## Candidate design

Keep an immutable checked description of parent rows once per compatible source range. Store values separately by type with explicit missing values and a lossless representation for large integers. Preserve original row numbers and order. Compare deletion, resume and recheck behavior before changing the writer.

## Review point

First test whether compatible calculated fields can reuse existing Table group data. Do not extrapolate this one block’s JSON ratio to the chain.

## Evidence

Gateway RC10 · [table-scan.js](../../ui/shell/table-scan.js) · [table-track-jobs.js](../../ui/shell/table-track-jobs.js) · [bitcoin_table_calculations.go](../../bitcoin_table_calculations.go)

## Related reading

[26  Table segments and shared boundaries](26-shapes.md) · [28  Custom field definitions and results](28-custom.md) · [51  Evidence and limits](51-methods.md)
