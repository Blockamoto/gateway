# Build an output tracker

In Extract, open Block and choose Transactions. You can also open Transactions and choose Inputs or Outputs directly. In Process, select that source, then Track. The tracker uses complete transactions from Genesis to match inputs to earlier outputs. The recipe makes this dependency explicit. Collect only the results you need.

| Starting source | Steps under Track | Whole result | Example in the library |
| --- | --- | --- | --- |
| Inputs | Resolve spent outputs | Records of spends with their funding outputs | Spends |
| Outputs | Read outputs | Records of creations | Historical outputs |
| Outputs | Read outputs → Remove spent outputs | State by transaction ID and output number | UTXO set |
| Outputs | Read outputs → Derive address | Records of recognised payments and spends | Address history |
| Outputs | Read outputs → Derive address → Remove spent outputs | State of recognised unspent payments | Address UTXOs |
| Outputs | Read outputs → Assign ranges | Records of ranges at creation | Historical sat ranges |
| Outputs | Read outputs → Assign ranges → Remove spent outputs | State of unspent ranges | Sat ranges |
| Outputs | Read outputs → Assign ranges → Trace movements | Records of individual hops, including fees | Satline |

Transactions supports both starting operations. To change the allocation, select Assign ranges in Process and choose Edit allocation. All numbered range branches share the same three directions. Mark and Propagate still follow only a selected slice and have their own allocation controls.

## Keep two results

The following recipe saves creations and the unspent set. The second collection continues from the same output stream. The names do not determine the vial type.

```text
blocks
state from 0
ingredient decoded_tx
outputs
collect created
remove_spent
collect remaining
```

Select the whole result to retain the State vial. A single projected amount does not identify its outpoint and is shown as Records. Use Table to inspect saved records or the supported snapshot at a verified height.

## Boundaries

These steps are ordered. Apply tracking before filters or projections. Address derivation and range assignment currently require separate branches. Derive address includes spend events for compatibility with address history. Remove spent outputs still handles Bitcoin eligibility and duplicate transaction exceptions internally. Assign ranges uses the Bitcoin issuance schedule. These are reusable Bitcoin operations within this set of recipes. They do not yet define a general arbitrary state machine.

Older recipes using a ledger instruction keep their original text, revision and results. To experiment with the new steps, open a preset as a new recipe. Comparing a few blocks does not validate an entire chain or convert old saved traces.
