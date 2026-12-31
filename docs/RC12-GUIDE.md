# Gateway 0.8.0 · Shared storage and the blank rebuild

**RC12** starts with the reference Timeline definitions. **RC13** starts with Block Headers and Raw Blocks. Both editions use the same editor and storage code. Nothing runs a derived index until you start it.

## First exercise · compare both editions offline

Use the **Offline-sample** package in a fresh folder for each trial. It contains 171 public Bitcoin blocks, heights 0 through 170, with networking off. Keep the Fresh copy of RC13 for your own walkthrough.

1. Extract the ZIP. Run `GatewayClient.exe` on Windows or `./gateway-client` on Linux. If the ZIP tool dropped the Linux executable bit, run `chmod +x gateway-client` in that folder.
2. In RC12, open Timeline. In RC13, first build the six definitions below. Each starts with empty fields. Save all six before starting the comparison.
3. Arm Transaction Locators, Input Locators and Output Locators. Arm Transactions together, keep full history and leave Undo at 288. The sample already supplies blocks. Leave Raw Blocks off.
4. Select blocks **0 through 170**, inclusive. Choose **Play** and wait for all the selected tracks to reach block 170. Open **Chain State**.
5. Expect **171 unspent outputs** worth **850,000,000,000 sats**. Open the output lookup under Transactions. Block 170, transaction 1, output 1 has **4,000,000,000 sats** and starts at byte **410** of the serialized block. Positions start at zero.
6. Quit Gateway, reopen the same folder and check those results again. Leave the sample offline. The spend at block 181 falls outside this sample. A lookup at a partial checkpoint can only describe what was known through that checkpoint.

## Build the real Timeline from two sources

Open **Recipes → Index recipes → New Timeline track**. In an empty library the picker can open directly. Choose **Read from** and **Save as** from each heading below. Choose **Enter formulas** and give the track a name. Enter only the expression beside each field. Add a function only in step 3.

Choose **Check formulas**, then **Save to Timeline**. Repeat for all six definitions. Saving binds each definition to a consumer. Play checks its results against the required Bitcoin data. A field can compile and still fail a data check. If you want a different result, save it as a private recipe.

### 1 · Transactions → Transaction Locators

| Field | Expression |
| --- | --- |
| Start byte | `header_bytes + COMPACT_SIZE_LEN(transaction_count) + prior_transactions_bytes` |
| Search key | `txid` |

This gives position lookup and transaction ID search together. Use the non-witness ID.

### 2 · Inputs → Input Locators

| Field | Expression |
| --- | --- |
| Start byte | `transaction_start + 4 + 2 * has_witness + COMPACT_SIZE_LEN(input_count) + prior_inputs_bytes` |

### 3 · Outputs → Output Locators

Enter this line in **Custom functions**.

```text
PREFIX(w, n) = 4 + 2 * w + COMPACT_SIZE_LEN(n)
```

| Field | Expression |
| --- | --- |
| Start byte | `transaction_start + PREFIX(has_witness,input_count) + inputs_bytes + COMPACT_SIZE_LEN(output_count) + prior_outputs_bytes` |

### 4 · Inputs → Spends

| Field | Expression |
| --- | --- |
| Keep row if | `coinbase == 0` |
| Search key | `OUTPOINT(previous_txid,previous_output)` |
| Transaction position | `tx_index` |
| Input position | `input_index` |

A spending input records its reference in the block where it spends the output. The creation block stays unchanged.

### 5 · Outputs → Value and Locking Script

| Field | Expression |
| --- | --- |
| Transaction position | `tx_index` |
| Search key | `OUTPOINT(txid,output_index)` |
| Value in sats | `LE(output_start, 8)` |
| Script start | `output_start + 8 + COMPACT_SIZE_LEN(script_length)` |
| Script length | `COMPACT_SIZE(output_start + 8)` |

The fields share one definition. You can arm them separately. **Try one local row** previews the 40 BTC example in the offline sample.

### 6 · Inputs and outputs → Chain State and Undo

- **Spend if**

  `coinbase == 0`
- **Spend key**

  `OUTPOINT(previous_txid,previous_output)`
- **Create if**

  `height > 0 && script_length <= 10000 && (script_length == 0 || first_byte != 106)`
- **Creation key**

  `OUTPOINT(txid,output_index)`
- **Value in sats**

  `value_sats`
- **Script start**

  `script_offset`
- **Script length**

  `script_length`
- **Spend condition**

  `is_reward == 0 || age >= 100`
- **Check amounts**

  `input_total >= output_total`

The engine records the prior state of each changed key once per block. Undo appears under Transactions. Chain State advances only through the continuous history supplied by Spends, Value and Locking Script. A short rolling selection can still answer a lookup within its coverage.

## What the editor controls

- **New Timeline track** accepts formulas for the six supported Bitcoin result types. Those definitions drive the actual Timeline rows, their lookups and the Chain State tab. The engine supplies the Bitcoin row reader, accepted result types, checks, shared storage and Undo. Creating an arbitrary new consumer or changing the physical byte format remains outside this editor.
- **New state index** gives a private recipe its own keys, rules, options, results and recovery depth. Use this for a custom balance or a different eligibility rule. A saved revision keeps its identity. A new revision starts with its own results.
- A Timeline assignment cannot reinterpret existing results. Stop the affected run and keep the existing definition, try another profile or review and clear the affected results first. A stale editor must reload before replacing a newer definition.

## Where the bytes go

Gateway chooses placement automatically. Moving a row in Timeline changes its presentation. Multiple owners can use the same physical file and still have different coverage and settings.

| Inside the selected Table folder | Contents |
| --- | --- |
| `transactions-v1/transactions.idx` | Catalogue of committed history sections, track identities, Timeline assignments, results and state owners. |
| `transactions-v1/ranges/*.gwt` | Fields, locators, searches, saved calculations and references. One block range may have several parts. Rolling selections use smaller parts where possible. |
| `transactions-v1/state-v2/` | One database for Chain State and private state revisions. Keys, checkpoints, retained history and Undo are isolated by owner. |

The catalogue records what has actually been saved. The last height in a filename is a range limit. Never remove individual range files to clear a track. Keep the whole profile and any selected external data folders together when backing up a stopped client. Headers, serialized blocks and recipe definitions have separate lifecycles.

## Recovery and retention

Full Transactions history is the initial policy. **Transactions → … → Output history** lets you review pruning. Reclaiming eligible data requires a separate confirmation. A spend can reference a much older output. Gateway protects the history needed by the live set and the available Undo window. Keep the sample unpruned for the comparison.

Undo defaults to **288 blocks**. The maximum is **4,096**. The saved count can be smaller than the chosen limit. Lowering a limit can discard recovery records. Raising it does not recreate them. A deeper reorganization can require rebuilding from a suitable source. An interrupted rolling release can require **Resume** after verification.

## Fresh profiles and earlier data

These are unsigned portable test builds. Each edition requires its own writable folder and its own `Gateway Data`. Keep RC11 intact. There is no automatic upgrade of its indexes, no downgrade into the same profile and no need to delete earlier data. The Fresh package includes a header snapshot. Standard obtains headers from peers. Both start with header networking enabled. Selecting Raw Blocks can begin a large download.

To read an earlier archive locally, quit its writer first. In the new client open **Settings → Storage → Earlier Gateway blocks (read-only)**, choose the earlier `Gateway Data` folder and save. Leave Raw Blocks off and use a separate destination for the new indexes. Always use a disposable profile for rollback, pruning and clearing exercises.

The [RC12 brief](RC12-BRIEF.md) describes the storage contract and the comparison criteria. The sample exercises a small part of Bitcoin history. It does not estimate full-chain speed or disk savings.
