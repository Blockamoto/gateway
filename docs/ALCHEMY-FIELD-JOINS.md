# Combining fields and saved results

**Proposed next step** · The editor currently accepts a single saved vial as its input. This design does not enable multiple sources yet.

## Rule for the library

An example must open as ordinary editable Alchemy steps. Someone starting from a blank bench must be able to reproduce its inputs, predicates, state updates and outputs. Compare the compiled text, values, identities, gaps and restart behaviour. A protocol name belongs in the example title. It must never select an executor. Keep Bitcoin decoding, exact arithmetic, generic structure readers, ordered allocation, typed memory and checkpoint integrity common to every recipe.

The [audit](ALCHEMY-RECIPE-PARITY.md) names all 24 retired examples. No automatic replacement should change what a saved result means. Custom text and imported drafts use the same rules. Existing definitions and indexes stay on disk. The archived reader schemas support inspection only. Old result data is not a source of permission to run its producer.

## How two branches meet

1. **Choose the record.** Pick an output, input, transaction, block, or a declared key for state. Show this level beside the resulting vessel. A whole output and its complete set of fields must expose the same identities and values. Keep a value's original position after filtering.
2. **Connect sources.** Each input names a raw field, a branch or a saved recipe revision, vial and optional typed column. A pinned source also needs a verified coverage interval and block hash. Keep the source's coverage separate from the position where a new result is published. An empty verified block and an absent block have different meanings.
3. **Choose the relationship.** On the same output, use the verified block hash, transaction position and output number. Check the transaction ID when present. Join a spend to its funding record by previous transaction ID and previous output number within the active chain history. Keep the spending input and the source output distinct. Never pair rows by return order or matching amounts.
4. **Make multiplicity explicit.** A unique lookup fails on ambiguous data. A parent with several children can keep the children, emit one row per match or explicitly reduce them. Do not repeat a parent total and accidentally sum it several times. Scope state by the declared key and checkpoint height.
5. **Check before committing.** Verify producer revisions, branch dependencies, coverage and counts before state writes. Reject dependency cycles and stale checkpoints. Stop at the first missing required field, with its original position. A declared optional value can remain absent. A completed block and its state changes become visible together. Recheck the chain anchor before resuming.

## First proof

Use the [block 170 comparison](../experiment-b/test_alchemy_range_inputs.py). Start with a known prior interval for the block 9 reward. Resolve input references in order, then fill outputs by their ordered amounts. Only a separate eligibility check needs a locking script. Input references plus amounts alone cannot establish the prior ranges or their origin.

| Case | Required result |
|---|---|
| Whole inputs and outputs, individual fields, pinned saved columns | Same positions, offsets, ordered intervals and fees |
| Duplicate amounts or a split across two inputs | Preserve both original output numbers and every fragment |
| Final output missing | Stop before state writes. Never turn its amount into fees |
| Missing previous range or a mismatched hash | Identify the missing or conflicting source and stop |
| Restart, replacement block or changed producer | Revalidate the pinned history and resume only from a matching checkpoint |
| Recollect an aggregate for blocks 0 through 5 | Preserve the original coverage and the separate result position at block 5 |

Only the independent arithmetic and historical reference comparisons are proved so far. Multi-source editing, production replay, issuance rules and end-to-end recovery remain work for a later build. Keep all 24 examples outside the active library until each passes its own blank-bench test.
