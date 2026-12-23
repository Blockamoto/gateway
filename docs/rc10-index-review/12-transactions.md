# Transaction Locators

[Gateway RC10 review](README.md) · 12 of 52 · Locators and reverse lookups · **Optional track**

Ask where transaction **T** starts in block **H**. Gateway can answer from saved positions without looking up a transaction ID. The same track also builds a separate search by ID.

## Two structures in one track

| Structure | Stored data | Measured bytes |
| --- | --- | --- |
| Positions | 233,978 starts × 3 bytes | 701,934 |
| Transaction ID search | 233,978 exact keys and coordinates | 8,500,112 |
| Block records | 102,834 groups × 76 bytes | 7,815,384 |
| File headers and checked directories | Position and key navigation | 3,801,848 |
| Active manifest | head.json for 27 data files | 7,389 |
| Total | transactions/ | 20,826,667 |

## Lookup by number

Resolve the block group and check that T is in range. Read the unsigned three-byte little-endian entry at **position array start + 3 × T**. Add its value to the start of the Bitcoin header. In block 170, entries 0 and 1 give 81 and 215. A caller can derive the transaction end from the next entry or the end of the block.

## Independence

The track can be built, stopped or removed separately from raw retention and the two child tracks. Its saved positions survive a change in local file location. A new block at the same height requires an identity check. Input and Output Locators have their own grouping and do not require this track.

## Review point

Consider making ID search a separate option only if users need transaction-number lookup alone. Here the search keys cost over twelve times the position vector, before directory overhead.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_lookup.go](../../locator_lookup.go) · [locator_work.go](../../locator_work.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[13  Transaction ID search](13-txid.md) · [18  Locator manifests and block records](18-loc-files.md) · [16  Finding a child locator](16-boundaries.md)
