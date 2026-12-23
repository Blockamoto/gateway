# Block 170, forward and backward

[Gateway RC10 review](README.md) · 38 of 52 · Proposed UTXO Set · **Worked proposal**

The example follows one real spend. The transaction at height 170 spends the 50 BTC output of the coinbase transaction in block 9. It creates outputs of 10 BTC and 40 BTC. Block 170 also has its own 50 BTC coinbase.

| State at 169 | Connect block 170 | State at 170 |
| --- | --- | --- |
| 169 coins · 8,450 BTC | Remove one and add three | 171 coins · 8,500 BTC |

**Undo** removes the three new coins and restores the earlier one.

## The four keys touched

| Outpoint by block, transaction and output | Connect block 170 | Disconnect block 170 |
| --- | --- | --- |
| 9 / 0 / 0 | Remove 50 BTC | Restore the prior 50 BTC entry |
| 170 / 0 / 0 | Add 50 BTC coinbase | Remove it |
| 170 / 1 / 0 | Add 10 BTC | Remove it |
| 170 / 1 / 1 | Add 40 BTC | Remove it |

## What the experiment established

An independent model replayed the fixture through block 170, excluding the genesis output. It reversed the transitions back to the empty genesis state for all four combinations of optional amount and script storage. Undoing 170 restored the exact earlier membership and each enabled fact.

The diagram uses amounts known from the fixture. A membership-only client would show the member counts and no balance. Totals include immature outputs. The model exercises record changes only. It does not establish production durability, full validation or recovery through a 288-block reorganization.

## Review point

A useful first implementation test is to discard block 170 in a disposable copy, undo it offline and restore the 169-member state without fetching it.

## Evidence

Gateway RC10 · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md) · [table-0-170.bin](../../testdata/table-0-170.bin)

## Related reading

[02  One output, three ways to find it](02-example.md) · [36  Coin records and optional data](36-utxo-storage.md) · [37  Undo and Live](37-undo.md)
