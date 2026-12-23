# Output Locators

[Gateway RC10 review](README.md) · 15 of 52 · Locators and reverse lookups · **Optional track**

Given a block, transaction number and output number, Gateway jumps to the output. Its amount occupies the first eight bytes, so this one start serves both the amount and its locking script.

## What the track saves

| Component under outputs/ | Measured bytes |
| --- | --- |
| 290,074 starts × 3 bytes | 870,222 |
| Transaction boundaries | 107,926 |
| 102,834 block records × 76 bytes | 7,815,384 |
| File headers and checked directories | 3,728,008 |
| Active manifest for 16 data files | 4,574 |
| Total | 12,526,114 |

## What the position gives you

Read the amount in satoshis at **+0**. Read a CompactSize length at **+8**. The locking script starts after that length and occupies the stated number of bytes. The track stores neither a second amount nor a script copy.

In the review sample, block 170’s second transaction begins at 215. Its two outputs begin at 334 and 410. At 410 the amount is 40 BTC. A direct output lookup can bypass the earlier inputs and outputs.

## What survives pruning

The position, transaction grouping and block identity stay available. If the block disappears, the amount must come from another retained source or the same block retrieved again. A Table amount extract and a proposed UTXO amount are separate choices with different coverage.

## Review point

Decide which historical queries require saved amounts or scripts when no source is reachable. An output position alone cannot answer them.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_lookup.go](../../locator_lookup.go) · [table-locators.js](../../ui/shell/table-locators.js)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[02  One output, three ways to find it](02-example.md) · [27  Historical values and locking scripts](27-historical.md) · [36  Coin records and optional data](36-utxo-storage.md)
