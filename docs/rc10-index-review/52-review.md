# Decisions for the next review

[Gateway RC10 review](README.md) · 52 of 52 · Evidence and decisions · **Review agenda**

Take one issue at a time. Start with the result users need to keep, then decide how a smaller design could preserve it. These items are recommendations and open questions, with no changes to the running client.

## Already agreed

Keep Bitcoin byte order and independent, three-byte transaction, input and output locators. Retain direct ID and spender lookups. The proposed UTXO row should be visible by default, offer separate amounts and scripts, and support 288 recent reversible transitions.

## In review order

| Priority | Question | Evidence needed before a change |
| --- | --- | --- |
| 1. Block prefix | Can the extra 44 bytes support a recovery task that other data cannot? | Recover interrupted and damaged segments with a missing directory. |
| 2. Archive directories | Can a compact hash route replace a complete second row? | Reopen the hash-only case at 102,847 and reconcile the duplicate at 56,411. |
| 3. Locator groups | Can all four stores share their 72 common bytes? | Remove owners in every order, refetch a block, reorganize and recover after a failed write. |
| 4. Table fields | Can calculated rows share a checked parent description? | Verify all row identities, filtered results, missing values, large integers and restart. |
| 5. Current coins | Can an optional fact remain available when its original owner expires? | Demonstrate offline undo, partial-history refusal and field backfill. |

## Still open

Snapshot trust, direct witness-stack access, individual item or script positions and the storage engine for current coins need separate decisions. The [consolidation audit](../RC10-CONSOLIDATION-AUDIT.md) reproduced an interrupted write in a disposable profile. It recommends making retries safe before shrinking any records.

## Review point

For a walkthrough, start at the first row and pause before moving to the next decision.

## Evidence

Gateway RC10 · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md) · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md)

## Related reading

[08  Raw Blocks](08-raw.md) · [50  Two raw archive discrepancies](50-recovery.md) · [49  The cost of the four lookup stores](49-costs.md) · [29  What one custom field costs](29-custom-cost.md)
