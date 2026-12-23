# Table outpoint order

[Gateway RC10 review](README.md) · 24 of 52 · Bitcoin Table stores · **Internal Table index**

Some saved Bitcoin datasets can find a spending input inside their own rows. The full-record format uses **inputOrder**. That search and the Timeline TXO Spender Index are separate ways to ask about a spend.

## The three routes

| Route | Where it looks | What the match means |
| --- | --- | --- |
| inputOrder | Sorted 32-bit input row numbers in the bounded full-record source | These source rows carry the requested previous ID and output number. |
| Table field filter | Saved previous transaction ID and previous output number fields | Rows match both values within the selected Table source. |
| TXO Spender Index | Its own exact outpoint keys and spending coordinates | This spending input appears in the track’s saved coverage. |

## Space and independence

The sorted row-number array costs four bytes per indexed input. Its keys are the values already stored in those input rows. The column-only path skips the built-in ordering. A Table search built on a field adds a different index. It does not silently attach to the Timeline spender folder.

## What a miss means

Check the question’s end height, which inputs were saved, whether the output is eligible, whether history is continuous and whether the funding occurrence is ambiguous. The bounded Table code has a specific covered-range test before it can report unspent through a height. A general sparse spender miss remains unknown.

## Review point

Label the source and end height of any spend conclusion. Confirm that changing the Table range cannot turn an unknown result into an unrestricted claim about the current chain.

## Evidence

Gateway RC10 · [bitcoin_table_lookups.go](../../bitcoin_table_lookups.go) · [bitcoin_table_bitcoin.go](../../bitcoin_table_bitcoin.go) · [table-global.js](../../ui/shell/table-global.js)

## Related reading

[17  TXO Spender Index](17-spenders.md) · [35  UTXO Set](35-utxo.md) · [31  User-created Table indexes](31-secondary.md)
