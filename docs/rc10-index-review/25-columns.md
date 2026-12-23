# Native Bitcoin columns

[Gateway RC10 review](README.md) · 25 of 52 · Bitcoin Table stores · **Optional Table storage**

RC10’s Table schema can keep **20 native field selections** independently of the three-byte locator format. A saved column pays for values so that a reader can use them later even if a raw block has gone.

## Field inventory

| Scope | Selectable names | Saved representation |
| --- | --- | --- |
| blocks | transaction_count | Four-byte transaction count per block |
| transactions | version, marker, flag, locktime | Four-byte version and locktime. One presence bit serves marker and flag. |
| transactions | input_count, output_count | Variable-length unsigned counts shared with grouping when needed |
| transactions | txid, offset | 32-byte ID and four-byte Table offset when selected |
| inputs | prev_txid, prev_vout, sequence | 32 bytes for the ID, four each for the two numbers |
| inputs | item_count, script_sig | Variable count and length-prefixed script |
| outputs | value_sats, script_pubkey | Eight-byte amount and length-prefixed script |
| witnesses | item_count, data | Shared item counts and length-prefixed bytes |
| script | token_bytes, data | Retain required source scripts, witness and parsing information to derive instruction rows |

## What a selection can bring with it

The writer keeps sufficient parent counts and a receipt for the source. A requested field can therefore cost more than its value bytes. A four-byte Table transaction offset can overlap a three-byte locator semantically. Consumers still have to agree on the origin, range, representation and lifetime before sharing one.

## Review point

For each field, decide whether it needs an offline value, direct access to one source record or a scan across many rows. Expose the resulting storage cost before Play.

## Evidence

Gateway RC10 · [table-segments.js](../../ui/shell/table-segments.js) · [bitcoin_table_columns.go](../../bitcoin_table_columns.go) · [bitcoin_table_column_shape.go](../../bitcoin_table_column_shape.go)

## Related reading

[04  Which fields need positions?](04-fields.md) · [26  Table segments and shared boundaries](26-shapes.md) · [27  Historical values and locking scripts](27-historical.md)
