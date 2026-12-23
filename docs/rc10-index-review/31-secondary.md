# User-created Table indexes

[Gateway RC10 review](README.md) · 31 of 52 · Custom fields and search · **Optional search index**

This is the user’s **Indexes** concept applied to a saved Table field. It answers “which rows have this value?” A locator answers “where is row 12?” These operations can be useful together.

## What is created

| Under secondary-v1/ | Data and job |
| --- | --- |
| Source folder | A compact token identifies the source. The full source and selected field are checked in the stored metadata. |
| Manifest .json | Identifies the table, field, source revision, indexed pieces, coverage and status. |
| Data files .idx | Ordered keys and original row numbers. The index can locate matching rows without storing their full records. |
| Larger catalogues .pg | Additional checked pages for navigating many pieces. Small catalogues can remain in the manifest. |

## Which data may be searched?

Supported sources include retained Bitcoin and hash ranges, segments, Live data and saved calculation or child results. Integer, text and Boolean scalar keys have distinct encodings. A missing value has no key. Zero, false and an empty string are values.

Creating a view or naming a field ID does not by itself create one of these indexes. Search coverage is bound to the chosen source. A query has to account for missing pieces and revisions that no longer match.

## Retention

The search may contain a copy of the scalar in its encoded key. It cannot substitute for the rest of the source row. Rebuild or explicitly release stale pieces when their bound source changes. Review the source and dependent searches together before removal.

## Review point

Keep storage, coverage, Live state and removal visible for each requested index. An optional search over a native transaction ID can overlap the Timeline search if both ranges match.

## Evidence

Gateway RC10 · [bitcoin_table_secondary_store.go](../../bitcoin_table_secondary_store.go) · [bitcoin_table_secondary_sources.go](../../bitcoin_table_secondary_sources.go) · [bitcoin_table_secondary_keys.go](../../bitcoin_table_secondary_keys.go)

## Related reading

[32  Table search shards and catalogues](32-search-pages.md) · [23  Table transaction ID order](23-table-tx.md) · [30  Child rows and their indexes](30-child.md)
