# Input Locators

[Gateway RC10 review](README.md) · 14 of 52 · Locators and reverse lookups · **Optional track**

Given a block, transaction number and input number, Gateway finds the input in the original Bitcoin block. The track includes the special coinbase input. Only ordinary inputs refer to earlier spendable outputs.

## What the track saves

| Component under inputs/ | Measured bytes |
| --- | --- |
| 315,845 starts × 3 bytes | 947,535 |
| Transaction boundaries | 54,871 |
| 102,834 block records × 76 bytes | 7,815,384 |
| File headers and checked directories | 3,728,008 |
| Active manifest for 16 data files | 4,573 |
| Total | 12,550,371 |

## What the position gives you

At the input start, read the first **32 bytes** for the previous transaction ID. The next **four** give its output number. At byte **36**, decode the script length and skip the indicated script to reach the four-byte sequence. The sequence needs no separate position.

The input at block 170, transaction 1, input 0 begins at byte **220**. Its previous output is at block 9, transaction 0, output 0. The input’s locator stores neither the previous transaction ID nor that transaction’s amount.

## What remains separate

Witness stacks occur later in the transaction. The input start cannot jump into its witness stack. The independent TXO Spender Index finds a spending input from an earlier output, while the transaction ID search helps follow the link backward.

## Review point

Keep the input start as the reusable boundary. Measure repeated direct witness reads separately before adding another position per input.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_lookup.go](../../locator_lookup.go) · [locator_http.go](../../locator_http.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[16  Finding a child locator](16-boundaries.md) · [17  TXO Spender Index](17-spenders.md) · [04  Which fields need positions?](04-fields.md)
