# UTXO Set

[Gateway RC10 review](README.md) · 35 of 52 · Proposed UTXO Set · **Historical proposal**

See [Engine 5](../RC10-ENGINE.md) for the implemented track, supported options, storage layout and remaining limits.

A UTXO is an eligible transaction output still unspent at a specified block. The set answers whether an output is a current member at that block. A locator answers where the output was created. A spender lookup reports a recorded spend.

## User choices for the proposed seventh track

| Decision | Behavior to review |
| --- | --- |
| Visibility | Show UTXO Set by default on Timeline. Recommended initial state is idle until the user arms it and approves Play. |
| Amounts | Offer independently. Enable offline amounts and current totals only when all required amounts are known. |
| Locking scripts | Offer independently. Enable offline script inspection where retained. Address searches need suitable script data and their own search method. |
| Recovery | Keep the last 288 committed transitions when available. Live controls following the tip. |
| Startup | Recommend a checked sequential build from genesis or a compatible local checkpoint. External snapshot startup remains open. |

## What is required

Identify an output by the **transaction ID and output number**. Keep enough creation information to open its original row. Bind the complete set to the network, exact block hash, height and checked history. Publish a new head only after the whole block applies successfully.

## When the answer is unknown

A missing spend in selected history cannot establish membership. Stop on the first source gap. A checked earlier state remains an answer only at that earlier height. A changed anchor suspends current answers until recovery. A coinbase output may be unspent yet immature.

## Review point

This is an architecture proposal. The inspected RC10 build has the six existing core tracks. No UTXO scan, migration or setting change occurred.

## Evidence

Gateway RC10 · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md) · [locator_http.go](../../locator_http.go)

## Related reading

[36  Coin records and optional data](36-utxo-storage.md) · [37  Undo and Live](37-undo.md) · [39  Starting from a snapshot](39-snapshot.md)
