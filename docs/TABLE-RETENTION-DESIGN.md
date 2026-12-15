# Which Bitcoin data should Table keep?

**For balances and outpoint lookups, keep the current unspent outputs and enough information to undo recent changes.** Choose whole blocks as well if someone needs to open the original transactions, inputs and witnesses offline. One surviving output can keep an entire block on disk. Neither choice alone gives a complete historical archive.

This review compares Table at `1e3af0e` with [Gateway 0.7.9](https://github.com/Blockamoto/gateway/tree/v0.7.9) (`a9b1722`). The Live window described below is the first implementation of a general retention choice. **Retention based on unspent outputs remains a proposal.** The examples for counting live references use existing calculation rules.

## Decide what a row represents

| What I want to do | Unit to keep | When the last output from a block is spent |
| --- | --- | --- |
| Look up an unspent transaction output (UTXO) | A live outpoint, its exact value and locking script, and its creation details | Remove its live row. Keep any facts needed for undo. The calculation needs no permanent copy of the block. |
| Reopen any block that created a current UTXO | One complete serialised block per distinct creation hash with a positive live count, plus the outpoint index | Release this rule’s claim on the block. Undo and other owners can still keep it. |
| Replay any earlier point offline | All source fields needed by the chosen replay, or every original block for general replay | Preserve the history for the requested interval. |
| Inspect a few recent blocks | A chosen range of raw blocks, independent of spends | Apply the range rule even if there are no live outputs. |

“Created” matters. If block B spends the last output from A, B may create several new outputs. They count towards B. A remains the source of the spent output. Keeping B cannot restore the original contents of A. A collection of blocks with live outputs can also omit blocks that spent other outputs. Replaying that collection as if it were continuous would give wrong answers.

## Implemented separately for Live fields

A rolling window keeps the latest **N consecutive block heights** in one Live series. Choose 1 to 4,096 heights. With an origin of 100, a chain tip at 110 and a window of three, the initial range is 108–110. After a successful append of 111 it is 109–111. Missing block 111 leaves 108–110 intact. This rule knows the order of the blocks. It does not look at spends, so an old block with an unspent output can leave the window.

The [Timeline](../ui/shell/table-track-jobs.js) gives each field, formula revision and range policy a separate owner. It sends `keep` and `owner` on an explicit Live append. Omitting both, or sending zero without an owner, keeps the ordinary unlimited behaviour. Changing a setting creates a different series. It cannot shorten an existing unlimited run, a fixed range or a different window. Formulas depending on fixed anchors need a source that retains those anchors.

The [window writer](../bitcoin_table_live_window.go) saves one height at a time. The head holds the surviving references and the digest of the expired prefix. Remaining per-height calculations keep their original proofs. A failed calculation can be retried against the committed inputs. A rolling receipt must name its owner and height as `owner@height`. Only receipts matching the retiring height, selected hash and verified source revision of this owner are eligible for release.

The [collector](../bitcoin_table_live_release.go) checks every Live source manifest and its immutable reference pages before removing an expired object. A sibling claim keeps shared bytes. A pending release travels with the new head, so an explicit restart check can safely complete an interrupted release. Viewing the catalogue never deletes anything. A missing mount, damaged receipt, ambiguous manifest or linked destination blocks collection. This mechanism does not touch Core, the explorer cache or the separate Raw Blocks store.

Window size counts block heights. Actual space depends on the field. A profile can hold 64 Live series and 4,096 saved Live calculations, with up to 16 MiB of definitions and 256 MiB of receipts in total. Separate policies consume separate series. A window can free its own expired slot when the catalogue is full. Large catalogues require more work to check. A rolling source alone cannot establish a complete UTXO set, restore arbitrary earlier history or guarantee a given amount of free space.

A global Out stops the historical selection for fields with Live off. Explicit Live follows through that mark to the current tip. A field’s own fixed Through remains a local stop. The review uses the actual interval for download permission. **Stop** ends follow. The last count is a preference, never permission to start after reopening.

## Running field history

A running total depends on a prefix of the selected chain. A fixed block-level field saved on the [Timeline](TABLE-TIMELINE.md#run-a-long-scan-on-windows) can resume using a local checkpoint, the original verified source and the corresponding saved results. The source revision, original order, rule fingerprints and block links must remain consistent. A displayed number, a saved search key or a saved calculation alone cannot authorize a shorter replay. Standalone replay still starts at the origin.

For a future rolling total, commit the verified prefix **before** pruning. The record must bind the network, rule and dependency versions, origin, source identity, height, block hash and exact integer state. Publish the successor atomically. Preserve the last good state across interrupted writes and keep enough undo data to handle a fork. Verify the successor's predecessor and the selected chain on restart. If no matching trusted checkpoint survives, require a replay from the origin and leave the total unknown until it succeeds.

For example, a 1-block window ending at 170 would have to retain 860,000,000,000 sats of accumulated output volume before removing earlier amounts. The next block adds its own output sum once. A custom prefix function might require additional state, so only rules with a verified continuation format can eventually support pruning.

## What already works in Table

### Save exact block bytes

1. For a bounded range, choose **Index → Bitcoin data → Headers only**, select **Raw blocks**, set the heights and choose **Save range**. Review any replacement before accepting it. **Index → Long runs → New run** has the same field choices for a longer source. With only Headers and Raw blocks selected, the source has no separate transaction or output columns.
2. **Raw blocks** is an independent Timeline track. Arm it on its own to retain complete bodies. To test an indirect dependency, disarm Raw blocks and add `Payload size = BYTE_LEN(raw_hex)` under **Transactions**, or select **Witness transaction ID**. Arm the field, set a small range, then use **Play** and inspect **Data required** before **Start**. Both request `header`, `transactions` and `block`. A verified matching source can be reused. A new source saves the complete block as an input even though the result is one value per transaction.
3. To check saved bytes, inspect **Raw blocks** in the saved Bitcoin data. Compare the selected hash, length and `block_hex` with an independent serialisation. Check per-field coverage and gaps. A formula result alone cannot establish that its source remains readable.

**Block bytes** in Blocks measures `body_end - offset`. On a new run it requests headers and transaction metadata. It can also use an existing raw source for that measurement. `header_hex` is the header, `raw_hex` is one transaction including witness data, and `stripped_hex` omits the witness. In this baseline the saved `block` scope exposes `block_hex`, but the Blocks formula catalogue does not. Typing `Raw block = block_hex` therefore fails the editor’s reference check. A sibling sum, fixed reference or custom JavaScript function cannot follow later spends or change storage.

The [Timeline planner](../ui/shell/table-track-jobs.js) isolates the selected calculation. Its [requirements](../ui/shell/table-calculations.js) choose the inputs. [Table’s writer](../bitcoin_table_bitcoin.go) copies the verified serialisation into the snapshot when `block` is selected. The [row reader](../bitcoin_table_lookups.go) supplies hex on request. The [scanner](../ui/shell/table-scan.js) slices transaction bytes from it. The [formula catalogue](../ui/shell/table-derived.js) and [editor](../ui/shell/table-formulas.js) determine which inputs a workbook can name.

### Count live outputs by their block today

Choose one source containing **Headers, Transactions, Inputs, Outputs, Amounts and Locking scripts** from Genesis through the chosen end. Raw blocks alone do not satisfy those [calculation requirements](../ui/shell/table-calculations.js). Open **Calculate → Unspent outputs**. In the editable [state rules](../examples/table-state-utxo.json), add this property at the top level, immediately before `"remove"`, with a comma after the closing brace of the new property.

```text
"aggregate": { "group": "block_hash", "sum": "value_sats" },
```

Calculate and select **Balances** in **Result fields**. Each group is a creation block hash. Use `count > 0` to select the hashes. A zero-satoshi coin still counts. An exhausted group can remain with count zero. A block with no admitted coins may never have a group. For a complete list including zeros, match all verified creation blocks against the groups at the same checkpoint. Only a complete, checked result permits treating an absent group as zero.

**Live** shows the remaining outputs. **History** and **Spends** still contain earlier records. The [state engine](../ui/shell/table-state.js) also tracks anchors and a bounded undo log. Exporting just Live produces a snapshot. It leaves the input data and the other saved tables in place. The Timeline’s [Live calculation writer](../bitcoin_table_live_calculations.go) accepts `fields` mode only. A Live field following new blocks is different from this point-in-time Live result.

The [preview limits](../ui/shell/table-expressions.js) include 180,000 result rows and 48 MiB. [Restart points](../ui/shell/table-scan.js) are capped at 32 MiB. A run with one anchor per height can exceed the row limit before counting any coins. Extending [source coverage](TABLE-TIMELINE.md) in chunks of up to 512 blocks or 64 MiB does not remove the state limit. The calculation is useful for testing the rule. Full-chain, restartable retention needs a durable store.

## Evidence from real blocks

The [bundled sample](../testdata/table-0-170.bin) contains 171 mainnet blocks. This review ran the edited state recipe in memory, compared counts and sums at every height with a separate map of outpoints built from the same decoded rows, and checked the scanner’s final snapshot. The byte totals sum the Bitcoin payload lengths, excluding the eight framing bytes per record. They exclude indexes, recovery data, duplicate copies and filesystem overhead.

| As of height | Live outputs | Distinct creation blocks with live outputs | All raw bytes | Raw bytes selected by the positive counts |
| ---: | ---: | ---: | ---: | ---: |
| 0 | 0 | 0 | 285 | 0 |
| 1 | 1 | 1 | 500 | 215 |
| 169 | 169 | 169 | 36,672 | 36,387 |
| 170 | 171 | 169 | 37,162 | 36,662 |

At 170, transaction 1, input 0 spends the sole output of block 9. Its group drops from one to zero. Genesis never contributes a live coin. The result has 170 group rows, of which 169 are positive. Rewinding to 169 restored block 9’s count and replaying 170 reproduced the original result. The [indexing walkthrough](TABLE-INDEXING.md) gives the exact outpoint.

Only 500 payload bytes fall outside the positive counts at 170. With a promise to restore the whole-block view after a one-block rollback, block 9 still needs its 215 bytes. An independent rule keeping the last 288 blocks would keep all 37,162 bytes here. These numbers describe an early sample. They cannot predict current mainnet savings.

A separate synthetic case took one origin through `(count, sats) = (2, 10) → (1, 0) → (0, 0)` and back to `(1, 0)` on undo. Using a positive amount would release the block one spend too early. This case tests bookkeeping only.

## What to reuse from 0.7.9

In 0.7.9, [UTXO processing](https://github.com/Blockamoto/gateway/blob/v0.7.9/index_utxo_runtime.go) used pruned retention. It could use a body and move on. The separate [Raw Blocks choice](https://github.com/Blockamoto/gateway/blob/v0.7.9/block_retention_policy.go) governed raw publication. Running the UTXO job gave it no authority to delete existing copies.

The [live store](https://github.com/Blockamoto/gateway/blob/v0.7.9/utxo_store.go) held membership, a mapping from transaction ID to its current creation, references to immutable output facts, counts and a checkpoint. Changes to existing keys carried their prior values for 288 reversible block transitions. Shared pages could contain neighbouring spent outputs. The [collector](https://github.com/Blockamoto/gateway/blob/v0.7.9/shared_output_facts_gc_075.go) checked the owners and dependencies before reclaiming pages. That is useful precedent for recovery and shared storage. It did not retain whole blocks according to the number of live coins.

The [0.7.9 release catalogue](https://github.com/Blockamoto/gateway/blob/v0.7.9/release_availability.go) enabled `utxo-state`. The [reviewed branch](../release_availability.go) limits that catalogue to Block Hashes, Headers and Raw Blocks. Treat the older store as a reference for tests and design. Preserve existing data and require a separate, reversible migration before using legacy roots with new rules.

## Proposed retention by live references

### Make raw bytes a normal source field

Give **Blocks → Raw block** one binary value per selected block. Use the existing `block` source. Show length, storage state and an action to inspect or export exact bytes. Provide a bounded `block_hex` view to byte functions on demand. Keep only a reference in the grid and in results that merely alias the source. Materialising a second hex string for every block doubles the payload size before text and JSON overhead.

Include the 80-byte header, CompactSize transaction count and complete transactions in wire order, including witnesses. Exclude transport, file and Gateway framing. The displayed block hash comes from the header. Store a separate digest of the exact bytes for integrity. Verify the selected header, full parse, transaction commitment and applicable witness commitment before publication. See the [block format](https://developer.bitcoin.org/reference/block_chain.html) and [BIP 141](https://bips.dev/141/).

Use one source description to drive the field picker, Timeline, required inputs, saved scan, fixed references, inspection and export. A missing body yields **Unknown** with a reason. Keep **verified at this revision**, **saved here**, **available elsewhere**, **released by rule** and **missing or damaged** distinct. A row can be verified in the past and unavailable now. A hash-only receipt cannot supply its bytes.

### Keep a record while a checked result refers to it

The common operation is a keyed join. A rule gives one owner a claim on each target record with at least one matching live reference. The calculation decides which references exist. The storage engine resolves the targets, manages claims and reclaims space. Neither an editable expression nor an imported recipe can name a file or issue a delete.

| Proposed rule input | Example for live output facts | Example for raw blocks |
| --- | --- | --- |
| Target and unique key | Output facts by creation hash, transaction index and output index | Original block by block hash |
| Referencing result | Live outputs at one verified head | Same Live result |
| Reference key | The same creation coordinates | Creation `block_hash` |
| Count | One per live output | Number of live outputs from that block |
| Keep while | Count is positive | Count is positive |

All keys are scoped to the same network and source lineage. Identify the owner by profile, saved selection, rule revision and generation. Give each reference a stable row identity so a retry cannot increment twice. Reject ambiguous targets, invalid keys, cycles between retention dependencies and mismatched revisions. Keep the data needed to compute or undo a rule under a separate claim. A rule cannot erase its own only evidence and then claim complete replay.

The same operation works for other requests.

| Keep this | While this result refers to it | Join on |
| --- | --- | --- |
| A reveal transaction’s exact bytes | A selected inscription still references its origin | Creation block hash and transaction index |
| A script shared by several saved results | At least one retained output references that script | Digest and checked byte identity |
| A source chunk for an offline workbook | A saved calculation still promises replay | Source revision and chunk digest |
| A document attachment | An active record still links to it | Immutable attachment ID |

An ordinary range, a manual pin or a recovery window can contribute additional claims. Combining owners means keeping the union. Ending one claim never revokes another. A new owner must acquire and verify a missing target before promising offline availability.

### Carry state across blocks

1. Pin the network, selected chain, target height and hash, source revision, verifier, rule fingerprint and storage root. For the full UTXO set, start at Genesis or a complete, independently checked checkpoint with the same rules, provenance and creation identities. A partial range of outputs or a list of observed spends cannot establish absence. A range may limit the blocks offered for storage while the calculation still processes all required history.
2. Verify continuity, complete vectors, original positions and amounts. Process transactions in wire order. Resolve each non-coinbase input by `(prev_txid, prev_vout)` against the current live map. Remove that creation and decrement **its** block’s count. Then add admitted outputs by `(txid, output_index)` and increment their creation counts. This ordering handles a later transaction spending an earlier output in the same block. See [Bitcoin outpoints](https://developer.bitcoin.org/reference/transactions.html) and [transaction order](https://developer.bitcoin.org/reference/block_chain.html).
3. Preserve the exact script, integer satoshis, creation height and hash, transaction and output positions, transaction ID and coinbase status. Resolve repeated IDs to the correct creation. Allow historical replacement only for the two exact mainnet coinbase cases in the [recipe](../examples/table-state-utxo.json). Retire the displaced reference and journal it for undo. Reject an unknown prevout, double spend, incomplete replacement or count underflow. See [BIP 30](https://bips.dev/30/).
4. Use the recipe’s eligibility rule. It excludes Genesis outputs, scripts starting with `OP_RETURN` and scripts over 10,000 bytes. An empty script or zero value alone does not exclude an output. Unspent membership says nothing about ownership, keys or maturity. Header and commitment checks do not run full consensus validation. Compare Bitcoin Core’s [Genesis handling](https://github.com/bitcoin/bitcoin/blob/v30.0/src/validation.cpp#L2217), [coin insertion](https://github.com/bitcoin/bitcoin/blob/v30.0/src/coins.cpp#L63-L65), [script test](https://github.com/bitcoin/bitcoin/blob/v30.0/src/script/script.h#L529-L532) and [maturity check](https://github.com/bitcoin/bitcoin/blob/v30.0/src/consensus/tx_verify.cpp#L160).
5. Decide membership only after the whole block succeeds. Check that the sum of creation counts equals the live set size, and that grouping live rows independently reproduces each block’s count. A missing group is zero only inside the proven domain. At a gap report the last complete height and hash, freeze releases and identify the missing input.

For large runs use a disk-backed keyed store, bounded caches, incremental changes and a reversible journal. Count changes touch only the affected keys. Check counts against the committed membership at restart or during a full audit before trusting them for deletion. Keep large values outside the worker. A browser showing a saved total, or a valid checksum over client-supplied [result JSON](../bitcoin_table_calculations.go), cannot authorise reclamation.

### Separate ownership from availability

| Where bytes came from | What this rule may do |
| --- | --- |
| Borrowed Core file or RPC response | Read and verify. Only an explicit local save creates a Gateway-owned copy. Never modify Core files, wallets, chainstate or pruning settings. |
| Bitcoin peer | Use the approved acquisition path. [Temporary reuse](../bitcoin_table_peer_handoff.go) confers no durable ownership. A missing body pauses progress unless retrieval is authorised. |
| Gateway Raw Blocks, private cache or archive | Reuse verified bytes under the source’s own policy. A Table rule can release only its own claim. It cannot change another store’s retention, privacy or serving choice. |
| Saved Table range, long run or Live source | Honour each source revision and every saved calculation, checkpoint, reader, export, historical owner and manual pin that depends on it. Do not assume identical payloads in different stores occupy the same space. |

Today [saved fields](../bitcoin_table_bitcoin.go) can refer directly into a raw blob for scripts and witness items. [Snapshot verification](../bitcoin_table_snapshot.go) reparses the blob and checks those fields. [Long runs](../bitcoin_table_segments.go) require their declared fields at every committed height and identify entire chunks by digest. Removing a slice or deleting a mixed chunk would break otherwise valid data. The [viewer](../bitcoin_table_native.go) can sometimes reconstruct an exact block from complete fields, including required witnesses, but isolated UTXOs cannot reconstruct one.

For new data, separate mutable ownership records from immutable payloads. Store a checked reference per block into bounded, content-addressed storage. A partially retained selection needs an explicit sparse coverage map, separate from the continuous state checkpoint. Keep old chunks read-only. If converting a mixed chunk, copy surviving values and update all offsets into a new generation, reparse and compare it, then publish the new catalogue. Preserve the old revision while any owner requires it. A changed source revision requires recalculation or explicit revalidation of its dependants. Never mark an old result verified just because its end hash agrees.

### Commit, recover and reclaim

1. **Preview.** Default existing selections to preserve. Show affected height and hash, target field, rule, owners, missing inputs, undo boundary, offline replay consequences and estimates of additional, shared and reclaimable bytes. Distinguish reading, saving and authorising future releases. Arming, hiding a field, editing a recipe or stopping Live cannot authorise cleanup.
2. **Commit.** Stage new facts, body references, membership, counts, first prior values of changed keys and the new coverage record together. Flush the staged objects. Recheck selected hashes, previous head, rule revision, folder identity and approvals under the [publication guard](../bitcoin_table_publication.go). Publish one durable head only if all still match. On failed verification, stale write, full disk, cancellation or interrupted publication keep the previous committed generation readable. Reopen after an ambiguous acknowledgement before retrying.
3. **Protect undo.** Use 288 reversible transitions as an initial compatibility target. It is a storage policy, never a guaranteed fork limit. Pin every fact a retained change could restore. For offline whole-block recovery, also pin the **old creation block** while undo could restore its last reference. A recent range alone misses old outputs spent today. Several changes to a key in one block must undo to its pre-block value. A coin created and spent within that block must stay absent after rollback.
4. **Handle a fork.** Freeze releases, locate the common verified ancestor, reverse the journal and compare restored roots and counts. Mark displaced results stale. Apply the replacement branch in order. If an anchor is unavailable, wait. If the fork exceeds recovery, preserve the old data, require a reviewed rebuild from complete evidence and reacquire missing bytes under the chosen source policy. A missing header alone proves no fork.
5. **Reclaim separately.** Enumerate all valid owners against a stable generation. Protect snapshots in use and unpublished writes. Recheck the generation and reader claims immediately before removing an unreferenced local object. A broken owner record, unknown dependency, checksum failure, missing mount or concurrent change stops collection. Compact mixed storage only when the verified replacement is durable and enough working space exists. Report bytes actually freed separately from claims released.

A cheaper alternative is to rebuild missing bodies on demand. Label this as **requires a source to reopen**. For initial catch-up one can compute the creation hashes first and fetch only those bodies afterwards, if a reliable source will still have them. A single pass can keep candidate bodies as it goes, at the cost of higher temporary storage. Show both costs before starting. Neither approach should silently download missing history.

### Use Bitcoin Core as an optional check

Gateway’s [provider code](../storage.go) already reads a [mounted block store](../corestore.go) or calls [`getblock(hash, 0)`](https://bitcoincore.org/en/doc/30.0.0/rpc/blockchain/getblock/). Check the returned serialisation against the selected chain. [`getblockchaininfo`](https://bitcoincore.org/en/doc/30.0.0/rpc/blockchain/getblockchaininfo/) reports the network, tip and pruning status. A pruned node can have the current coin while lacking the original block.

For a controlled comparison, pin the same network, height and hash. Compare `txouts` and `total_amount` in [`gettxoutsetinfo`](https://bitcoincore.org/en/doc/30.0.0/rpc/blockchain/gettxoutsetinfo/) using exact satoshis. Historical targets require a compatible coin statistics index. Matching totals alone cannot identify every surviving creation block. Compare individual coins and a compatible whole-set digest where available. Never compare an internal Table checksum directly to a different Core digest algorithm.

At a matching current tip, [`gettxout(txid, vout, false)`](https://bitcoincore.org/en/doc/30.0.0/rpc/blockchain/gettxout/) excludes mempool effects. Check the tip before and after the sample and check each returned `bestblock`. A null answer supplies no funding history or tip hash. Never use it alone to release a body. If Core moves or disagrees during a required comparison, suspend that decision and report the mismatch.

## Checks before enabling release by live references

The following local checks cover Timeline planning, state calculation and the separate rolling window.

```sh
node scripts/test-table-track-jobs.js
node scripts/test-table-state.js
node scripts/test-table-state-checkpoint.js
go test -run '^TestTableLiveWindow' .
```

The sample comparison used the decoder in [the reference test](../scripts/test-table-state-reference.js) and the framed input in [the checkpoint test](../scripts/test-table-state-checkpoint.js). Separately, the unmodified reference recipe reproduced all five recorded 0.7.9 query digests at 0, 1, 9, 169 and 170. The old executable was not rebuilt. These tests leave collection by live references, full-chain scale, Core comparison and live fork recovery unverified.

The [window tests](../bitcoin_table_live_window_test.go) advance from 164 to 170, keeping three heights. They reopen the saved source after 168, check the surviving calculations and inspect the raw bytes at the first retained height. The [release tests](../bitcoin_table_live_release_test.go) interrupt cleanup, reopen after each removal, and reject damaged or linked data. Peer interruptions use an in-memory connection and temporary profiles.

| Proposed acceptance test | Required observation |
| --- | --- |
| Raw field alone, header only, witness block, disjoint ranges and offline restart | Exact byte round trip against the original. Header-only data and gaps remain distinguishable. Large inputs stay bounded and opening a row initiates no retention change. |
| Multiple outputs in one block, zero value, excluded scripts, same-block spend and historical replacement | Counts equal an independent grouping after every commit and undo. Only the final reference releases this owner’s claim. |
| Missing middle input, malformed final row, wrong hash at the same height or changed rule | No partial block, false zero or stale claim removal. Resume at the last verified head and compare with a clean replay. |
| Spend a very old coin, then disconnect one, 288 and 289 blocks | Restore the original facts and any promised bytes inside the retained window. Refuse the deeper rewind and preserve the old generation. |
| Shared chunk, retained history, second window, active export, removable drive and corrupt archive | Other owners keep readable data. Unknown ownership blocks cleanup. No write reaches a different folder or external source. |
| Interrupt before and after each publication step, repeat the request, run out of space during compaction | Reopen one consistent generation with no double counting or lost live data. Report measured disk use after cleanup. |
| Mainnet-sized replay with and without Core, including a pruned source | Report coverage, peak storage, durable bytes by owner, time to resume, first gap, download volume and independent comparisons at identical hashes. |

Start with the existing editable calculation and a read-only list of which records would be kept and why. Verify the same results with an unrelated reference rule, then test reversible ownership changes on disposable data. Enable physical collection by live references only after the ownership, recovery and failure checks pass.
