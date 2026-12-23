# Locator manifests and block records

[Gateway RC10 review](README.md) · 18 of 52 · Locators and reverse lookups · **Internal index**

The Index folder contains a separate store for each optional lookup under **timeline/table-fields-v1/locators-v1/**. The folders are transactions, inputs, outputs and spenders. Their common file format does not force them to share coverage.

## How one folder works

| File | What it controls |
| --- | --- |
| head.json | Checked version 3 manifest naming the current files, coverage, retention owner, sizes and revision. |
| Named .loc files | Immutable block groups and search records. Permanent searches can be separate from groups. Rolling work keeps keys with their position groups. |
| pending.json | Temporary record of old and new names around publication. A subsequent successful write reconciles it with the active head. |

## Inside one block group

A stored group begins with **76 bytes**. The selected block hash and a digest of the complete Bitcoin body each take 32. Body size, transaction count and this track’s row count use four bytes each. Position tracks then add their vectors. The spender track uses search rows for the link.

A first directory entry uses 36 bytes for an end position and digest. Larger directories also have checked upper levels. Gateway validates a group when reading its positions. Looking up one value can therefore read more than the three offset bytes.

## Where overlap comes from

The first 72 bytes are common across tracks covering the exact same verified body. In this profile they repeated three extra times at every shared height. Sharing them would put new requirements on atomic updates, removal and pruning.

## Review point

Before consolidating, prove that any one track can reopen alone, outlive the raw body and be removed without invalidating another track.

## Evidence

Gateway RC10 · [locator_store.go](../../locator_store.go) · [locator_piece.go](../../locator_piece.go) · [locator_directory.go](../../locator_directory.go) · [locator_wire.go](../../locator_wire.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[49  The cost of the four lookup stores](49-costs.md) · [19  Sorted key files and page directories](19-search-files.md) · [40  What survives removal?](40-lifecycle.md)
