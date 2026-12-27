# Ordered Table fields

These editable JSON examples target `gateway.table-state/1` in the experimental Table preview. Use the Table state runner for complete replay. Each rule names its input fields, order and state keys. Each example includes its own formula text. Field names inside these JSON rules are case sensitive.

## Try one real transfer

1. Save the header, transactions, inputs, outputs, values and locking scripts from block 0 through 170. Check that every block is covered.
2. Run [Marked output split at block 170](table-state-spent-mark.json). Inspect `marks`, then `transfers`, then `marked`.
3. The selected output was issued at block 9. The recipe marks 30 units starting at offset 999,999,990. Transaction index 1 of block 170 spends that output. Its first output takes 10 marked units and its second takes the remaining 20 starting at offset zero.
4. Run [Interval movements](table-state-movements.json) over the same blocks. Unit 45,999,999,999 lands at offset 999,999,999 of the first output. Unit 46,000,000,000 lands at offset zero of the second. Their original output and spending input remain identifiable.

The archive sample is optional. On blocks 0 and 1 alone the original mark example selects the full first payout after Genesis. The block 9 example has no match yet.

## What to inspect

| Example | Output fields and expected behaviour |
|---|---|
| [Unspent outputs](table-state-utxo.json) | `history` retains creation rows. `spends` links each spending input to its earlier funding output, amount and script. `live` holds only the admitted outputs left at the selected block. |
| [Payments and balances](table-state-address.json) | `payments` contains recognised creations. `balances` groups live values by destination, retaining zero after a holder spends everything. Bare public keys have distinct identities. |
| [Ordered ranges](table-state-ranges.json) | `ranges` retains creation intervals, `locations` shows current positions, and `losses` identifies terminals such as unclaimed rewards. Set `allocation.retain` to false for a run that discards spent intervals. |
| [Interval movements](table-state-movements.json) | `movements` records the source and destination offset of each fragment, including issuance, fees and lost rewards. |
| [Counter ranges](table-state-counters.json) | `counters` contains an independent descending sequence starting at −1 for Genesis and an ascending sequence starting at 0 after Genesis. Each value keeps its original transaction position. |
| [Distribute a count](table-state-distribution.json) | `distribution` uses height as the count. At block 6 the capacities 2 and 3 leave 1. Empty bins produce no record. |
| [Mark an output](table-state-mark.json) | `marks` records the selected outpoint and slice. A null length selects the remainder. Genesis is excluded. An invalid selected output or interval stops the run. |
| [Coloured coins](table-state-colours.json) | The first 1,000 units of the block 1 payout are labelled blue. `transfers` keeps the movement history. `marked` contains only current fragments. |
| [Custom coloured coins](table-state-custom-colours.json) | Reserve the fee from the head of the stream, read the remaining units in reverse, and fill destinations in forward order. Reversal applies to individual positions within each interval. |
| [Block 9 split](table-state-spent-mark.json) | A real spend showing how origin and current offsets differ. |

## Choose historical or current rows

A keyed rule with `insert` can set `"retention": "current"` at the top level. Omit that setting or use `"history"` to retain the existing creation and spend maps. A range rule that selects current rows must also set `allocation.retain` to `false`.

Current mode keeps admitted live keys and retires them on a matching removal. Undo records the first previous value for each affected key in a block. Reopening reconstructs the lookup maps from live rows. The historical `history` and `spends` maps are unavailable in this mode. Explicit payments, aggregate balances, movement data and other independent results keep their own rules. A formula returning null can leave an empty cell in an existing row.

This policy runs in the bounded Table state worker. It has its own recipe revision, checkpoint and limits. For ongoing native membership, use the [UTXO Set track](../docs/RC10-ENGINE.md).

## Evidence and execution

The in-memory runner in [table-state.js](../ui/shell/table-state.js) takes verified source rows from the selected chain. It checks contiguous heights, parent hashes, identities and original order. When exact header bytes are supplied it also checks the header hash and transaction Merkle root against the supplied TXIDs. Complete transaction parsing and source verification remain the host's responsibility. This comparison does not establish full Bitcoin consensus validation or script execution.

State requires continuous evidence from Genesis. Missing input references, duplicate live outputs outside the declared exceptions, incomplete rows or invalid allocations stop the entire block. An absent or stale membership result is unknown. Creation-only payment projections, explicit seed selections and individual count distributions can run independently of earlier state. A payment from an isolated block cannot establish a current balance.

The examples use the existing Table expression interpreter. They allow named expression helpers, and execute no imported JavaScript. Formula results can flow from a block into its transactions and then into their input or output fields. Heights and indexes are zero based. Amounts, offsets, interval lengths and sequence results are exact integers stored as decimal strings. Intervals include the start and exclude the end. A `stride` of −1 traverses a range from the high end. An integer position and an output identity must be supplied together when looking up a historical interval.

The rules select a block issuance formula, a collector transaction, admission and retirement conditions, keys and allocation directions. The shared splitter handles sparse and contiguous spans. It preserves the order of any reserved remainder. The transfer examples pass ordered fees to the collector after its newly issued reward. Sparse labels use only source offsets and funding values. They require no global unit numbering. Unrecognised scripts retain their exact bytes on output records without inventing an address.

## Host integration

Load [table-expressions.js](../ui/shell/table-expressions.js) before the runner. The worker can use the following calls.

```js
const state = GatewayTableState.create(recipe)
for (const block of verifiedBlocks) {
  state.apply(block, selectedHeaders[block.height].block_hash)
}
const tip = state.head()
const tables = state.tables()
const live = state.entries("live", tip)
const membership = state.status(txid, outputIndex, tip)
```

`entries`, `size` and `get` require the current anchor. The anchor includes the recipe revision. The revision covers the rule definition, including ordering, templates and formula text. Array keys use the original Bitcoin coordinates. For instance, `get("history", [height, txIndex, outputIndex], tip)` returns one creation, and `get("live", [txid, outputIndex], tip)` returns a currently admitted outpoint under the example key. `holdings(destination, tip)` looks up active members directly.

For ordered ranges, `locate(number, tip)` looks up the current unit and `at([height, txIndex, outputIndex], offset, tip)` looks up a number from retained output evidence. `intervals(position, tip)` distinguishes unavailable history from a retained zero-length output. A movement recipe also supports `trace(number, tip, {direction: "forward", limit: 10, cursor})` and reverse traversal. Pass the returned `next_cursor` to continue. Changed recipe revisions, directions and block hashes invalidate that cursor.

Snapshots for display and export are separate from the reversible in-memory maps. Restart the runner by replaying the saved, verified sources. The example undo log supports up to 288 transitions in that run. `savepoints(tip)` identifies the latest two available anchors on each configured 12- and 144-block cadence. These are rewind markers in memory. Durable incremental state recovery, independent verification of imported state and full-chain resource usage still need separate tests.

## Reproduce the checks

Run from the repository root.

```powershell
node scripts/test-table-state.js
node scripts/test-table-state-flows.js --legacy
node scripts/test-table-state-scan.js
node scripts/test-table-state-reference.js
node scripts/test-table-state-reference.js --legacy
```

The flow check with `--legacy` uses Python and the pre-retirement commit `42d40ac` to compare all eight allocation policies across split, merge, fee and loss cases. The worker test exercises the scan requests directly, including snapshot serialization. The real comparison expects hash-named public block fixtures in `build/review/table-sample`. It prints an explicit skip when unavailable. No block data is downloaded.

The reference check compares the Table replay against recorded SHA-256 digests of the original Gateway 0.7.9 query results at heights 0, 1, 9, 169 and 170. Its optional `--legacy` run requires local Git history, Go and tar. It uses a fresh temporary directory to run the pinned release's actual parser, UTXO store, address history and current address stores, and sat-state store with retained history. It compares live outpoints, scripts, values, destination payments and balances, interval arrays, and the first and last unit of each interval. It omits internal storage page addresses. This is an early-chain comparison. Constructed fixtures exercise rare duplicate IDs, unusual script types, forks and fee policies.
