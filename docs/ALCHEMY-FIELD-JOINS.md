# Combining fields and saved results

**Proposed next step** · The editor currently accepts a single saved vial as its input. This design does not enable multiple sources yet.

## Rule for the library

An example must open as ordinary editable Alchemy steps. Someone starting from a blank bench must be able to reproduce its inputs, predicates, state updates and outputs. Compare the compiled text, values, identities, gaps and restart behaviour. A protocol name belongs in the example title. It must never select an executor. Keep Bitcoin decoding, exact arithmetic, generic structure readers, ordered allocation, typed memory and checkpoint integrity common to every recipe.

The [audit](ALCHEMY-RECIPE-PARITY.md) names all 24 retired examples. No automatic replacement should change what a saved result means. Custom text and imported drafts use the same rules. Existing definitions and indexes stay on disk. The archived reader schemas support inspection only. Old result data is not a source of permission to run its producer.

## Collect contract for new recipes

**One field per vial, one value per occurrence.** A group in Collect may select several fields at once. Give each field a typed vial and show the group as one table. Keep the row identity visible and shared across columns. A raw byte string is a field. A decoded record serialized as text still needs splitting.

- Keep the block hash and original path down to the source row. Preserve input and output as distinct branches. An aggregate uses the identity of its group, plus its coverage when it spans blocks.
- Number instructions from zero within each script before filtering. Keep byte offsets separate. A structure match uses the opening instruction position. A child can also carry its own instruction position. Match nested IF and NOTIF with their corresponding ENDIF and retain ELSE boundaries. The current structure reader skips overlapping matches, so exposing arbitrary nesting needs further work.
- For several results at one source position, add a stable occurrence within the parent before filtering. A distribution needs a fragment number. Store the set of occurrences once, even if every selected field is absent. Never align fields by their order after filtering.
- For three structures starting at instructions 0, 8 and 14, a body vial may have all three entries while a label vial has only 0 and 14. The second row has no label. The third keeps its own label.

### Impact on the 22 active presets

| Action | Presets |
| --- | --- |
| Already separate or scalar (8) | Raw blocks, Block height and hash, Transaction locator, Output spender links, Output values, Output scripts, Inscription positions, Counter ranges |
| Expand decoded Bitcoin records (2) | Block headers, Fields |
| Project separate fields per match (6) | Inscriptions, Bitmap districts, Bitmap parcel candidates, BRC-20 messages, Inscription metadata (CBOR), BRC-420 deployments |
| Preserve separate branch and match identities (5) | BRC-420 mint candidates, BRC-420 index, BRC 2.0 messages, BRC 2.0 withdrawals, BRC 2.0 index |
| Number fragments before projecting (1) | Distribute a count |

### Individual vials in the experimental build

The 14 composite presets now use separate vials, and eight already collected single fields. Open **Collect**, select a record and tick the fields to keep. Removing or renaming one vial leaves its siblings in place. Diagnostic traces are optional. A script or raw block kept as bytes is one value. No packaging control is required.

For example, the following recipe produces three columns. The first two are output fields and the third belongs to each input.

```text
blocks
ingredient decoded_tx
collect amount field value_sats
collect locking_script field script_pubkey
collect funding_id field prev_txid
```

Consecutive projections share the original processing stream. A branch inside this recipe resumes that stream. A later recipe reading the saved amount receives only the scalar amount with its position. A repeated tag pair or allocation fragment carries a zero-based occurrence index within its parent. Never join two different repeated groups by index alone.

Existing combined recipes keep their original text on open. Applying text in the editor or editing a combined vial produces separate fields. The engine can still read and run old syntax. Existing indexes are unchanged. A saved token read through an intermediate vial may lack its original script family declaration. The reader checks for one valid parent path in that case. Carrying the declaration through every revision remains open. Entirely absent optional fields produce no values. Keep an identifying field such as match index when every other field can be absent.

The 24-column Fields preset returned 111,197 values for block 792435. A projected run is bounded at 150,000 values and remains subject to the byte and work limits. Run Test previews 25 values per page. Larger runs can still require fewer fields or a shorter range. The full-chain storage cost has not been measured.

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
