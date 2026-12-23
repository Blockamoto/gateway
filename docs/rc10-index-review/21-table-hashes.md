# Table header views and block hashes

[Gateway RC10 review](README.md) · 21 of 52 · Bitcoin Table stores · **Optional Table storage**

The header chain, a Table reference to that chain and a saved Table column of hashes are three distinct objects. Only the header chain was present in the active profile’s working data.

## Two ways Table can keep a range

| Object | What it stores | What it needs later |
| --- | --- | --- |
| Header-only segment | A small format marker and a 32-byte digest over the selected header range, plus the segment metadata | The same checked local header bytes to reconstruct the view |
| block-hash.bin | Explicitly saved block hash values and their range information | A matching header chain for current-chain verification |

## What the check buys

A header-only reference avoids copying 80 bytes per height into every Table segment. Gateway can reject a view when the selected header range has changed. A separately saved hash column is checked against each selected header before publication. Its bounded writer accepts up to 4,096 rows.

A reader of a normal block header can compute its hash directly. A saved hash column is useful for a deliberately pinned Table result or a search that depends on those saved rows. The hash directory in the raw archive answers a different question about physical block locations.

## What pruning changes

Removing a local full block need not remove any of these header-based records. A missing required header or a changed branch can make the old Table view unavailable. A recorded hash by itself cannot supply the missing transaction data.

## Review point

Avoid creating a second compulsory hash track. For a new Table source, test whether a checked header reference already supplies everything the user needs.

## Evidence

Gateway RC10 · [bitcoin_table_header_view.go](../../bitcoin_table_header_view.go) · [bitcoin_table_field_store.go](../../bitcoin_table_field_store.go) · [bitcoin_table_global_headers.go](../../bitcoin_table_global_headers.go)

## Related reading

[06  Block Headers](06-headers.md) · [10  Block directory by hash](10-hash.md) · [22  Saved Bitcoin datasets](22-table-source.md)
