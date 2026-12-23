# Historical values and locking scripts

[Gateway RC10 review](README.md) · 27 of 52 · Bitcoin Table stores · **Optional fields and legacy comparison**

Historical output data answers a different question from current coin membership. A spent output can remain important to an address history, a past transaction or a calculation.

## Three ways of reaching one amount

| Retention choice | Can it answer after the body is gone? | After the output is spent? |
| --- | --- | --- |
| Output Locator only | Requires matching source bytes | The position can still exist. |
| Saved Table amount or locking script | Yes, for that retained field and covered row | Yes, while the source is retained. |
| Proposed UTXO Set | Only for the enabled values on current members | Current membership ends. Bounded undo can retain temporary restoration data. |

## The 0.7.9 distinction

The historical TXIO index could retain **Values** and **ScriptPubKeys** independently. The live UTXO store kept amount and locking script for its members. The current address index could use UTXO scripts. Historical address indexing could reuse both saved facts or obtain missing data from checked sources and pin needed facts beyond the spend.

## What this means for RC10

The corresponding native Table selections are **outputs.value_sats** and **outputs.script_pubkey**. Keeping one does not guarantee access to the other. A historical amount can support totals while the script is still missing. A script may lack a conventional address. Never substitute an address string for the original locking script.

## A way to reduce overlap

A proposed current set could reference matching, immutable facts that another owner has committed to retain. That requires a durable reference and a safe fallback when a range expires. Otherwise the current set needs its own requested values.

## Review point

Keep historical range choices separate from current membership. Preserve the independent ability to remove an old history range without disabling a promised current balance.

## Evidence

Gateway RC10 · [bitcoin_table_columns.go](../../bitcoin_table_columns.go)

Gateway 0.7.9 at a9b1722 · docs/TXIO-INDEX.md · docs/ADDRESSES-INDEX.md · docs/UTXO-INDEX.md

## Related reading

[15  Output Locators](15-outputs.md) · [36  Coin records and optional data](36-utxo-storage.md) · [43  Which older indexes are still active?](43-legacy.md)
