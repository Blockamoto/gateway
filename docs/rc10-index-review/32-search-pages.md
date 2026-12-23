# Table search shards and catalogues

[Gateway RC10 review](README.md) · 32 of 52 · Custom fields and search · **Internal Table index**

A user-created field search has two levels. The catalogue locates the right pieces. Within a piece, a sorted series of keys points back to the rows of the selected source.

## Byte layout of one .idx shard

| Component | Stored cost |
| --- | --- |
| Header | 48 bytes for format marker, field and source binding, row count and key-byte count |
| Page checks | 32 bytes for each started 32 KiB data page |
| Row directory | Eight bytes per indexed entry. Four for the source row and four for the end of its encoded key |
| Keys | The concatenated ordered key bytes, variable by type and value |

## A deterministic example

Suppose a shard has 1,000 indexed rows and exactly 12,000 encoded key bytes. The row directory costs 8,000 bytes. The 20,000 data bytes occupy one integrity page, so the file totals **20,080 bytes**. Manifest, catalogue and file-system costs are extra.

In general, with N entries and K key bytes, the shard is **48 + 8N + K + 32 × ceiling((8N + K) / 32,768)** bytes. Key sizes must be measured after encoding.

## What protects a search result

The directory binds the source and field. The page digests let a partial reader check the bytes it used. The catalogue can refer to additional .pg files for larger jobs. These pages route the search. They are separate from the native Bitcoin locator directories.

## Review point

Measure the key bytes as well as the row directory before enabling a search. A repeated long string and a small integer have different costs even with identical row counts.

## Evidence

Gateway RC10 · [bitcoin_table_secondary_shard.go](../../bitcoin_table_secondary_shard.go) · [bitcoin_table_secondary_catalogue.go](../../bitcoin_table_secondary_catalogue.go) · [bitcoin_table_secondary_store.go](../../bitcoin_table_secondary_store.go)

## Related reading

[31  User-created Table indexes](31-secondary.md) · [49  The cost of the four lookup stores](49-costs.md)
