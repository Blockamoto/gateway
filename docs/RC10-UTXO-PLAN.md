# Gateway RC10 · UTXO Set plan

**Design under review · 23 December 2026.** The current client has [six core tracks](RC10-ARCHITECTURE.md). The UTXO Set is a proposed seventh track. The [index review](rc10-index-review/README.md) distinguishes active stores from this proposal. No feature, migration or scan is enabled by this document.

## Decisions and open points

- **Timeline.** Show UTXO Set by default. Start it idle until armed and approved with Play. The idle start is a recommendation to avoid an implicit full-history run.
- **Data retained.** Offer two independent switches for amounts and exact locking scripts. Membership and creation coordinates are the baseline. Let the user review the offline consequences before starting. Initial switch defaults are still open.
- **Recovery.** Retain up to 288 recent reversible block transitions. Live means follow new blocks. Keep recovery usable after pausing, disarming with state retained or restarting. This separation is recommended for review.
- **Snapshot startup.** Start from genesis or a checked local checkpoint first. A downloaded set would require a separate decision on trust and verification. See [the fourth question](rc10-index-review/39-snapshot.md).

[Bitcoin Core’s coin](https://github.com/bitcoin/bitcoin/blob/v32.1/src/coins.h#L24-L82) contains the amount and locking script, with height and coinbase status. Core needs that information for [input validation](https://github.com/bitcoin/bitcoin/blob/v32.1/src/consensus/tx_verify.cpp#L151-L194). A smaller Gateway membership view has a different verification scope. In [0.7.9](rc10-index-review/27-historical.md), the current set retained both. Historical values and ScriptPubKeys were optional for separate ranges.

## How it fits RC10

The unspent transaction output (UTXO) set records which eligible outputs remain unspent at the end of one specific block. Use the transaction ID and output number together as the lookup key, called an **outpoint**. An unspent coinbase output can still be immature. Keep maturity separate from membership.

| Timeline track | Data retained | Works without its raw block? |
| --- | --- | --- |
| Block Headers | The selected header chain | Yes, for block identity and chain checks |
| Raw Blocks | Complete original Bitcoin block bytes | Supplies the bytes for the other tracks |
| Transaction, Input and Output Locators | Positions, boundaries and transaction ID lookup | Positions remain usable after a verified refetch |
| TXO Spender Index | The matching spending transaction and input for a covered outpoint | A saved link remains readable. Verification needs its source. |
| **UTXO Set** (proposed) | One current entry per live outpoint and bounded recovery data | Yes for membership and each enabled fact at the checked block |

Show **UTXO Set** under **Blocks** on every new Timeline. Visibility alone starts no work. Arm it, choose a target and press **Play** to review the work. The track owns its progress, pause, resume, Live setting, storage and removal. Keep every other optional track independent. Opening a Table cell or Explorer result should never start the build.

### A small example

At height 169, the 50 BTC coinbase output from block 9 is still unspent. Block 170 changes the set in three steps.

1. Add the new 50 BTC coinbase output of block 170.
2. Remove the 50 BTC output from block 9 when transaction 1 spends it.
3. Add transaction 1’s two outputs of 10 BTC and 40 BTC.

The set grows from 169 to 171 entries. The **TXO Spender Index** can separately identify input 0 of transaction 1 in block 170 as the spender of the block 9 output. A missing spender result alone leaves the spend status unknown.

## What a lookup may say

Let **H** be the last height Gateway processed without a gap on the selected chain. Show the processed height, block hash, chain source and how far the selected tip is ahead. Mark the set current only when both height and hash match the selected tip. Initial scope covers confirmed mainnet blocks and excludes mempool activity.

| Condition | Safe answer |
| --- | --- |
| Complete anchored state through H and outpoint present | **Unspent at H** with creation height, transaction number and each retained fact. Label an omitted amount or script **Not retained**. Show coinbase maturity separately. |
| Complete anchored state through H and outpoint absent | **Absent at H**. The output may never have entered the set. Say **Spent** only with matching spend evidence for this occurrence. |
| A gap after H, paused catch-up or a request beyond H | Show the last anchored result **as of H**. Later membership is **Unknown**. A separately verified spending input can still prove a specific spend. |
| No state, conflicting branch, missing anchor or corrupt records | **Unknown** with the reason and the next action. Never show zero as a substitute. |

**A sparse archive works. The replay must be continuous.** Gateway may fetch, check, apply and release each block. Keeping positions for heights 168–170 alone cannot establish the complete set at 170. Store one current head. For earlier heights without a retained checkpoint, report that the requested state is unavailable. Membership alone does not establish wallet ownership, the ability to unlock an output or the provenance of individual satoshis.

## Build and recovery

1. **Review before Play.** Start at genesis or the next height after a checked checkpoint. Show the forced starting height even when Global In is later. Allow a target height or Live. Show local coverage, missing ranges, download policy, the index folder, rebuild space and the retention cost. Review writes nothing. Do not offer a rolling start or import a snapshot implicitly.
2. **Read in chain order.** Use the same selected headers and complete checked block source as RC10. Reuse a verified parse when other consumers need the same block. Fetch missing bodies only under the approved policy. Bound prefetch and commit in order. Pause at the first gap. Release temporary block bytes only after all active readers finish. Leave any blocks owned by Raw Blocks intact.
3. **Apply one block.** Check network, next height, parent hash, selected header, full parse, transaction Merkle root and applicable witness commitment. Process transactions in wire order. Spend each ordinary input once, then add eligible outputs. Handle earlier outputs spent later in the same block. Stop on missing previous outputs, repeated spends and immature coinbase spends. Check amount bounds on available values. A complete input and output value check requires the prior amounts. Where unavailable, declare that check unavailable and never claim parity with full validation. Keep value arithmetic in integer satoshis. Label the result a Gateway projection from checked blocks. Show the validation source and scope alongside the result. A local checkpoint can detect a changed store, but it cannot prove full Bitcoin consensus validation.
4. **Publish together.** Stage changed coins, undo records, counts, total value when fully supported and the new head, which identifies the most recently committed block. Record each changed outpoint’s pre-block value once. Recheck chain identity, folder ownership, writer revision, budget and free space before publishing. Use one atomic database batch or durable copy-on-write publication. Readers must see one consistent revision. After cancellation, a crash or a full disk, reopen only a complete committed head. Never advance progress on a download alone.
5. **Recover safely.** At startup, before answering and before committing, check the anchored branch. On a reorganisation, suspend current-state answers, identify the common ancestor, undo disconnected blocks and replay the replacement branch. Preserve the [older store’s 288-transition window](../utxo_store.go#L21) independently of Live. The matching number in [Core’s pruning policy](https://github.com/bitcoin/bitcoin/blob/v32.1/src/validation.h#L66-L76) describes a minimum keep depth. Core uses [previous coins](https://github.com/bitcoin/bitcoin/blob/v32.1/src/undo.h#L29-L81) and the [disconnected block](https://github.com/bitcoin/bitcoin/blob/v32.1/src/validation.cpp#L1991-L2068). Gateway must be able to identify new keys to remove even when the block is gone. See [undo](rc10-index-review/37-undo.md). A deeper fork or damaged recovery data requires a reviewed rebuild, with the previous generation preserved. If the chain anchor is unavailable, wait for verification.
6. **Manage retention independently.** After stopping an active job, disarming offers to keep the last state. Deletion needs a separate review of state, undo data and shared owners. Removing raw blocks or locators must leave coin reads and rollback functional. A pruned source may still require renewed downloads for replacement blocks.

## What to store

Resolve the configured **Index folder** and its storage namespace through the same pinned path rules as [RC10 locators](../locator_store.go). A fresh profile could use `timeline/table-fields-v1/utxo-v1/`. Keep it separate from the older `indexes/utxo-state` store. Treat the record names below as logical groups until the storage tests settle the file format. Keep one writer per store and bind each generation to the network, profile and schema. Publish the following records together.

| Logical record | Contents |
| --- | --- |
| Live coins | Full transaction ID and output number as the key. Keep creation height and transaction ordinal. Add the exact amount and locking script independently if selected. Derive coinbase status only after checking that the sole coinbase transaction has ordinal zero. Resolve the creation hash from the anchored header chain. |
| Head | Height, hash, network, schema, revision, state commitment, live count, selected fields, completeness of each fact, value total only when complete, earliest reversible height and validation scope. |
| Undo | Block identity, previous head and changed entries sufficient to restore prior values without the block. Keep the facts for any old coin still recoverable. |

Display live coins in Table using the block, transaction and output coordinates. A lookup by transaction ID and output number should work with every locator track off. For a click by position, use the row’s transaction ID or resolve it through the matching transaction source. Compare creation coordinates when IDs have multiple historical occurrences. Avoid another permanent coordinate index until that use case justifies one.

Bitcoin Core’s [outpoint key](https://github.com/bitcoin/bitcoin/blob/v31.0/src/txdb.cpp#L40-L45) and [Coin record](https://github.com/bitcoin/bitcoin/blob/v31.0/src/coins.h#L24-L42) are useful references. Include [Core’s lossless amount and script encoding](https://github.com/bitcoin/bitcoin/blob/v31.0/src/compressor.h#L54-L107) as a benchmark for compact records. Gateway’s ordinal preserves navigation to Table. Keep legacy recipes, address balances, arbitrary historical snapshots, peer sharing and 0.7 migration outside this first implementation.

### Optional data and shared ownership

Avoid silently coupling current coins to raw retention, locator coverage or expiring Table sources. Reuse a historical fact only with the same creation occurrence, immutable bytes, an independent pin and a tested release mechanism. Keep one copy per fact across the current set and undo where safe. Release it after the last current, history or undo owner is gone. A state-only reader must still undo a transition with every other track off.

Never infer an unavailable value as zero or a missing script as an empty script. A checkpoint and its undo records must know the active selection. When changing selections, rebuild the missing facts or keep the earlier generation until the replacement is complete. See the [record sizes for all four modes](rc10-index-review/36-utxo-storage.md).

### Storage and speed decision

Start by testing one keyed record per live outpoint. Compare it with storing each transaction ID and its creation data once for all of its live outputs. For this **uncompressed** comparison, N is the live output count, T is the number of transactions with live outputs and S is the total byte count of the live scripts including their length prefixes.

A **membership-only** list would be smaller. Keeping just the key and creation coordinates saves `8N + S` bytes compared with independent records. To recover the amount and script, or to subtract a spent output’s value from the running total, Gateway would need another source. Without complete amounts, withhold a balance. Without complete scripts, explain the coverage before a script or address query. A user enabling a field later should see a reviewed backfill. Retain the current consistent state until all facts for the new selection, including the advertised undo depth, are available.

- **Independent records** use `50N + S` bytes. Each key has 32 ID bytes and 4 output-number bytes. The body adds 8 for value, 4 for height and 2 for the checked transaction ordinal.
- **Grouped records** use `42T + 12N + S` bytes before per-group search structures. Each transaction adds 32 ID bytes, 4 height bytes, 2 ordinal bytes and a 4-byte count. Each output adds 4 number bytes and 8 value bytes.

Here is an illustrative model for 100 million live outputs averaging 22 script bytes plus a one-byte length. The figures use decimal GB. They exclude undo, database overhead, checksums, free space and compaction.

| Representation | 80 million transactions with live outputs | 100 million transactions with live outputs |
| --- | ---: | ---: |
| Membership and coordinates only | 4.20 GB | 4.20 GB |
| Independent live coins | 7.30 GB | 7.30 GB |
| Grouped live coins | 6.86 GB | 7.70 GB |

Grouping saves logical bytes when `42T < 38N`, but can require searching or rewriting a larger record for one spend. Measure actual live counts and script lengths. Use checked arithmetic and reject any unrepresentable ordinal before publication.

The pinned 0–170 fixture has **171 outputs from 170 transactions** with 11,628 bytes of scripts and length prefixes in the final set. The two models above give 20,178 and 20,820 bytes respectively. Grouping would use 642 extra bytes here. This early sample has unusually many one-output transactions. Treat it as a check on the arithmetic only.

Measure bytes and pages read per offline lookup, bytes written per block, temporary disk use, restart time and rollback cost on identical inputs. Compare a compact keyed store with Gateway’s previous page and fact representation. Count shared pages once, include dead rows pinned by live neighbours and report peak rebuild space. Choose the format after checking these results.

## Engineering sequence and release checks

1. **Isolate the state transition.** [The release gate](../release_availability.go#L7-L14) excludes `utxo-state`. [The portable catalogue](../portable_catalogue_assets.go#L48) omits the recipe consumed by [`loadBuiltinUTXOProgram`](../recipe_native_utxo.go#L38). A UI switch cannot restore this path by itself. Keep the release gate closed while building a native transition from the checked block parser. Compare results with [the previous transition tests](../recipe_native_utxo_oracle_test.go) on valid fixtures. Keep the older store and imports isolated.
2. **Prove Bitcoin edge cases.** Skip [genesis outputs](https://github.com/bitcoin/bitcoin/blob/v31.0/src/validation.cpp#L2137-L2147) and follow Core’s [unspendable-script rule](https://github.com/bitcoin/bitcoin/blob/v31.0/src/script/script.h#L522-L525) for leading OP_RETURN or more than 10,000 script bytes. Retain eligible zero-value coins. Keep immature coinbase outputs in the set. Check [coinbase maturity](https://github.com/bitcoin/bitcoin/blob/v31.0/src/consensus/tx_verify.cpp#L158-L165) at the spending height, including the [100-block boundary](https://github.com/bitcoin/bitcoin/blob/v31.0/src/consensus/consensus.h#L16). Test the [two historical BIP30 repeats](https://github.com/bitcoin/bitcoin/blob/v31.0/src/validation.cpp#L5696-L5700) by exact height and hash, wrong-hash rejection and undo of displaced coins.
3. **Prove durability.** Reuse the test cases in [the store tests](../utxo_store_test.go), [the runtime tests](../index_utxo_runtime_test.go) and [the output fact tests](../utxo_facts_test.go). Exercise lost power at publication, low disk, pause, restart, a shorter branch, concurrent raw capture, retained-fact corruption, same-block spend and undo, and forks 288 and 289 blocks deep. Check the head and coin contents after each recovery. Use [`publishContext`](../utxo_store.go#L571) and [`ReconcileSelected`](../utxo_store.go#L691) as references for atomic writes and rollback.
4. **Connect Timeline.** Follow [`advanceLocators`](../locator_work.go#L128) for local sources, approved retrieval and final checks. The UTXO worker requires ordered state updates. Keep its checkpoint independent of locator coverage. Add opt-in controls, status, storage review and lookup in Table and Explorer. Test the actual `gateway_portable` build with every other optional track off, then with each active.
5. **Check parity at matching block hashes.** On a controlled chain compare membership and all selected facts, including integer satoshi totals when enabled. With both facts, also compare a compatible whole-set digest or full coin-by-coin export. Use Core’s [gettxoutsetinfo](https://bitcoincore.org/en/doc/31.0.0/rpc/blockchain/gettxoutsetinfo/) for aggregate checks and [gettxout](https://bitcoincore.org/en/doc/31.0.0/rpc/blockchain/gettxout/) with mempool inclusion disabled for selected coins. Never compare a Gateway-specific state commitment directly with a Core digest. Require parity across a representative mainnet replay before claiming mainnet readiness.

**Current release check.** The [legacy shared-worker test](../index_run_test.go#L80) requests six older consumers and stops at the disabled UTXO feature in both RC10 revisions tested (`89624489` and `c4f84437`). Add a dedicated native test with Raw Blocks off. Enabling legacy recipes to satisfy that test would undermine the clean RC10 release.

### First acceptance test

Exercise all four selections. Coin counts apply to all modes. Totals in the table are reference values for modes with amounts enabled. In other modes assert that totals are unavailable. These are expected results for the planned feature. They come from replaying the pinned public fixture `testdata/table-0-170.bin` in memory with [the sample loader](../scripts/table_sample.py) and [the repository’s Python parser](../experiment-b/bitcoin.py), removing referenced coins and adding eligible outputs in transaction order.

| Last block applied | Live outputs | Total satoshis |
| --- | ---: | ---: |
| 0 | 0 | 0 |
| 38 | 38 | 190,000,000,000 |
| 169 | 169 | 845,000,000,000 |
| 170 | 171 | 850,000,000,000 |

Remove block 39 from a disposable source. Expect a stop at 38 and an unknown answer at 170. Restore it and resume. With a test chain selector, disconnect 170 after removing its source body and verify the state at 169, including the restored coin from block 9. Restore its source, reconnect and confirm the same 171 coins.

## The fourth question in plain terms

A prepared UTXO list can shorten startup, but a matching block header alone cannot authenticate the list. An import needs an independently trusted expected state, checked network and block identity, an account of missing creation coordinates and a way to validate history. The [Core AssumeUTXO design](https://github.com/bitcoin/bitcoin/blob/v32.1/doc/design/assumeutxo.md) includes background validation. A snapshot also omits earlier spends and cannot supply a full undo window by itself.

Keep imported snapshots deferred until those guarantees are defined. For now, build from genesis or safely resume a checked local generation. An imported header bootstrap remains independent of this question.
