# Local source and visit records

[Gateway RC10 review](README.md) · 46 of 52 · Other sources and saved views · **Conditional source paths**

A block may be available from more than one local path. Seeing a filename lets Gateway plan a read. The actual source still has to verify the bytes before those bytes support a checked answer.

## Less visible source paths

| Path under the profile | What it can supply |
| --- | --- |
| indexes/sources/HASH.block | A body retained as a source for earlier indexing work. |
| indexes/blocks/bodies-v2/HH/HASH.block | A previous per-block representation. Review its own record and anchor before reuse. |
| blocks/raw/ with a cache prefix | A body found through the older cache maps. This differs from the current segmented archive. |
| coverage.json | Older intervals for indexed blocks, transaction locations and spender coverage. A separate store from the active per-track manifests. |
| visited-blocks.json | An interactive retention preference. It records the user’s choice about retaining visited blocks. |

## What a visit can save

If enabled, the interactive retention path can publish a verified body into the existing raw archive. It checks the preference again before publication. A formula, preview or background job has no authority to retain a block on account of that preference alone.

The measured profile did not contain these older body directories or the listed coverage and visit files. Existing support for reading a path is distinct from creating it on every startup.

## Review point

Test the same query from Explorer and a temporary formula run. Confirm the exact body owner and compare saved coverage before and after each operation.

## Evidence

Gateway RC10 · [raw_segments_inventory_v3.go](../../raw_segments_inventory_v3.go) · [raw_blocks_074.go](../../raw_blocks_074.go) · [coverage.go](../../coverage.go) · [visited_blocks.go](../../visited_blocks.go)

## Related reading

[41  Older cache maps](41-cache.md) · [45  Gateway archive by block hash](45-archive.md) · [11  Raw coverage and writer state](11-coverage.md)
