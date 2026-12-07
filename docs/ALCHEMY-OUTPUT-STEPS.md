# Build an output tracker

In Extract, open Block, choose Transactions and open it to select Outputs or Inputs. You can go straight to Collect for the original records. Raw output collection needs only the selected blocks. To follow a relationship, select the extracted source in Process and open Track. Tracking uses transaction history from Genesis to resolve earlier spends.

The Position label follows the result through Extract, Process and Collect. Open a vial to see the identifiers Gateway keeps. Collect Amount to retain its original output position. Sum by transaction to retain the transaction and drop the output index. Sum again by block to retain just the block. A spending event is located at its input, even when its record contains the funding output’s transaction ID. Several movements can belong to the same output.

| Starting source | Steps under Track | Whole result | Example in the library |
| --- | --- | --- | --- |
| Inputs | Resolve spent outputs | Records of spends with their funding outputs | Spends |
| Outputs | Check creation status | Creation records with eligibility and outpoint | Historical outputs |
| Outputs | Remove spent outputs | State by transaction ID and output number | UTXO set |
| Outputs | Derive address | Records of recognised payments and spends | Address history |
| Outputs | Derive address → Remove spent outputs | State of recognised unspent payments | Address UTXOs |
| Outputs | Assign ranges | Records of ranges at creation | Historical sat ranges |
| Outputs | Assign ranges → Remove spent outputs | State of unspent ranges | Sat ranges |
| Outputs | Assign ranges → Trace movements | Records of individual hops, including fees | Satline |

To change the allocation, select Assign ranges in Process and choose Edit allocation. All numbered range branches share the same three directions. Mark and Propagate still follow only a selected slice and have their own allocation controls.

## Keep two results

The following recipe saves creations and the unspent set. The second collection continues from the same output stream. The names do not determine the vial type.

```text
blocks
state from 0
ingredient decoded_output
collect created
remove_spent
collect remaining
```

Select the whole result to retain the State vial. A single projected amount does not identify its outpoint and is shown as Records. Use Table to inspect saved records or the supported snapshot at a verified height.

## Boundaries

These steps are ordered. Apply tracking before filters or projections. Address derivation and range assignment currently require separate branches. Derive address includes spend events for compatibility with address history. Remove spent outputs still handles Bitcoin eligibility and duplicate transaction exceptions internally. Assign ranges uses the Bitcoin issuance schedule. These are reusable Bitcoin operations within this set of recipes. They do not yet define a general arbitrary state machine.

Older recipes using a ledger instruction or an explicit transaction-level outputs step keep their original text, revision and results. To experiment with the new steps, open a preset as a new recipe. Comparing a few blocks does not validate an entire chain or convert old saved traces.
