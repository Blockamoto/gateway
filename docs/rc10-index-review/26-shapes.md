# Table segments and shared boundaries

[Gateway RC10 review](README.md) · 26 of 52 · Bitcoin Table stores · **Internal Table index**

When Table saves a range in pieces, the reader needs to know which piece covers a height and how its rows belong to their parents. These directories and counts can be larger than a small projected value.

## How a range is organized

| Object | Responsibility |
| --- | --- |
| segments/ or live/ | Separate namespaces for retained ranges and Live work. |
| Source ID with .head | Names the active version of a range and its pieces. Larger directories can use additional pages. |
| data/ below the segment root | Digest-named .bin files with the immutable bytes. A valid head determines which ones are in use. |
| Parent counts | Relate block rows to transactions, transactions to inputs or outputs, and inputs to witness items. |

## What is shared today

Compatible columns over the same checked range can share larger, identical count data. The sharing code has a 2,048-byte threshold and excludes rolling windows. Smaller pieces can remain self-contained. The three-byte locator folders maintain their own boundaries with another encoding.

## A tested case

For mainnet block **434,499**, an isolated test created matching output projections. The two fields reused **2,716 bytes of boundary data** for 2,712 transactions. The test passed for both a fixed range and a Live source. Each test used the same block. These are two observations of the same saving.

A row count depends on the chosen level. Filtered or variable child results cannot assume that all of their parents have the same number of children as the original column.

## Review point

Test deletion in both orders. A surviving field must retain every referenced boundary, including when a shared source changes or a Live range expires.

## Evidence

Gateway RC10 · [bitcoin_table_segments.go](../../bitcoin_table_segments.go) · [bitcoin_table_column_shape.go](../../bitcoin_table_column_shape.go) · [bitcoin_table_columns.go](../../bitcoin_table_columns.go)

## Related reading

[16  Finding a child locator](16-boundaries.md) · [25  Native Bitcoin columns](25-columns.md) · [34  Live and rolling coverage](34-live.md)
