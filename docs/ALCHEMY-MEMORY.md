# Alchemy memory and parent links

This guide covers the experimental 0.8.0 bench. **Extract** chooses inputs, **Process** applies rules, and **Collect** names the results to keep. **Run test** previews the draft. Saving a recipe preserves its instructions. Running it on the Timeline builds the index and checkpoints its working state.

## Try a running total with two blocks

Open **Alchemy** in a new draft. Choose **Recipe text**, paste the following, then choose **Apply to bench**. Set the range to blocks 0 through 1 and choose **Run test**. Both block bodies must be available.

```text
blocks
state from 0
ingredient value_sats
allocate 5000000000 first first last
memory totals add destination length
field memory_after
collect running
ingredient value_sats
allocate 5000000000 first first last
memory totals lookup destination -
field memory_after
collect current
```

Each block has one 50 BTC output. Distribute places its full amount in destination zero. The first branch adds the length of that allocation to the value stored for the destination. The second reads the same key without changing it.

| Block | Running total in sats | Lookup in sats |
| --- | ---: | ---: |
| 0 | 5,000,000,000 | 5,000,000,000 |
| 1 | 10,000,000,000 | 10,000,000,000 |

This example groups both allocations by their shared destination for demonstration. A wallet balance would need an ownership key and rules for spends.

## Build a rule from a record

In **Process**, select a record and choose **Memory**. From a blank bench, extract **Transactions → Outputs → Amount**. In **Process**, choose **Calculate → Distribute**, set a single capacity of 5000000000 and apply. Select the resulting record to add a Memory step.

1. Name the memory and choose an action. **Look up** reads the current value. **Set if absent** accepts the first qualifying write. **Set** replaces a value. **Add** and **Subtract** update it.
2. Choose one to four key fields in a consistent order. A pair such as asset and holder keeps separate totals for each holder of each asset.
3. For writes, select a value field. Use unsigned 64-bit whole numbers or decimal integer strings with no sign or leading zeros except zero itself. Convert fractional units to whole base units before the write.
4. Use **Apply when** to require a check. For example, put a validity check before **Set if absent** so a failed attempt leaves the key available.
5. Collect the record or extract one of its result fields. Each new Memory step replaces the previous step's status fields. Collect intermediate results if you need them later.

| Field | How to read it |
| --- | --- |
| `memory_found` | The key existed before this step. A stored zero still counts as present. |
| `memory_applied` | The rule wrote a value. A successful lookup leaves this false. |
| `memory_before`, `memory_after` | Values on either side of the action. Use the flags to distinguish an absent key from zero. |
| `memory_status` | Lookups report `found` or `missing`. Writes report `inserted`, `updated` or `exists`. Check `skipped`, `missing_key`, `invalid_value`, `insufficient` and `overflow` before counting accepted changes. |

Memory belongs to a recipe revision and its checkpoint history. Use the same input path for a named store. Writes share one ordered key definition. Lookups may select other fields with matching types in the same positions. Adjacent rules run in source row order. A shared step feeding several collections writes once. A gap in prior coverage needs a compatible checkpoint or replay.

## Earlier parent tracking examples

The next two sections document saved data from the previous preview. The current editor cannot run these examples. Verification of spent parents needs a general input lookup before these recipes can return.

### Verify a claimed parent before writing

1. Open **Presets â†’ Inscription numbers**. Under **Process**, select **Number marked positions â†’ Edit rules**.
2. In **Verify parent links**, enter `03` as the parent tag and update the rules. Leaving the tag blank keeps the original fields. The matching range must include the parent's original registration.
3. On that record, add **Memory**. Name it `registry`, choose **Set if absent**, key `parent_id`, value `height`, and **Apply when** `parent_verified` equals `true`.
4. In **Collect**, name the result `registrations`. Inspect `memory_status` to see whether a row changed the registry.

This remembers the height of the first qualifying child for the first verified parent on each row. It does not establish that the parent was registered under a separate token protocol.

The tracker follows the parent's position through spends. The child transaction must spend the output carrying that parent. Another transaction in the same block cannot supply the proof. `parent_verified` requires at least one claim and all claims to pass. Inspect `claimed_parents`, `verified_parents` and `invalid_parent_count` for mixed claims. The two lists are JSON text. `parent_id` alone can be populated on a mixed row, so keep the boolean guard.

**Testing limits.** The position tracker needs complete transactions and state from Genesis. Run test accepts up to 32 consecutive blocks. Zero results on blocks 0 and 1 are expected. Use Timeline indexing with prior history for modern heights. The [retained Bitcoin example](bitmap-evidence/parcel-0-0/README.md) documents a real relationship for bounded testing. It cannot establish full-chain coverage.

The [parent evidence test](../experiment-b/test_alchemy_parent_evidence.py) checks the original child transaction in block 843701 against the documented prior position and both funding amounts. It repeats the check with an unrelated parent ID and expects rejection. Run it from `experiment-b` with `python -B -m unittest test_alchemy_parent_evidence`.

### Require both registration and proof of spend

In the position rules choose **Position ID and number** and set the parent tag to `03`. Choose which positions qualify for registration. The following fragment uses a two-byte body as a deliberately simple example condition. Replace that condition with your actual registration rule. These lines go after the generated `number_positions` step.

```text
memory registry first position_id height if body_length eq 2
memory registry lookup claimed_parent_id -
collect checks
filter parent_verified eq true
filter memory_found eq true
field position_id
collect accepted
```

The first step records a qualifying position's height. The second uses the same registry to check the claimed ID. Process shows the lookup mapping as `claimed_parent_id → position_id`. A lookup only reads data that has reached that step in source order. Later transactions cannot validate earlier claims.

The checks vial preserves both decisions. A registration without a spend fails, as does a spend without a registration. The accepted vial contains just the qualifying child IDs. The single-claim field is empty if the claim is absent, malformed or identifies multiple distinct parents. Inspect the list fields for multi-parent rules.

A rule that writes before it reads can see its own write. For a rule that needs strictly previous state, put the lookup first and collect its result before the write. The independent spend check in this example also prevents a self-claim from passing.

## Browse a collection

A named vial can hold one scalar per result or a whole record. A single recipe can collect several vials. In Timeline, expand the recipe and open a vial in Table. The saved fields view shows one block at a time. Expand a whole Memory record to see both the input fields and the outcome. A block may be fully checked even when a filter emits no rows.

For a range, open **Table → Collections → Records**. Choose **Balances** for a stateful collection at a specific block. The balance reader reconstructs the last applied value for each key, including keys unchanged during that block. See [requirements and limits](ALCHEMY-COLLECTIONS.md).
