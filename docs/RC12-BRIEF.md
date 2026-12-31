# Gateway 0.8.0 · RC12
## One store for built-in and user-defined indexes

**Design brief · 31 December 2026 · Based on RC11 after the Timeline cleanup**

A user creates a track, chooses its rules and starts indexing. Gateway places the results automatically. A second track can reuse the same storage without inheriting the first track’s identity, progress or permission to delete anything. Rearranging the Timeline has no effect on the files.

RC12 is the storage release candidate. RC13 is the isolated rebuild exercise. The test for RC13 is whether a user starting with Headers and Raw Blocks can reconstruct the other tracks using the editor. Keep those built-in tracks available in RC12 so the user has a reference to compare against.

### RC13 readiness is an RC12 requirement

Aim for zero engine, storage or interface changes between the two candidates. Only the starting profile should have to change. The later audit is a check for gaps. Any gaps already known belong in RC12.

1. Start an isolated profile with the two sources and no preselected derived tracks, fields, results or inherited formulas. Preserve the ordinary RC12 profile and its reference definitions.
2. From the public editor choose the row source, the result shape, keys, fields and functions. Build Transaction, Input and Output Locators, Spends, Value, Locking Script and the state rules. Generate Undo through the same state mechanism as for any other index.
3. Bind user definitions to the real Timeline and its consumers. One transaction definition must support address-by-position and ID search. A saved Value or Locking Script must supply the output view, and a spending link must open its input. The state rules must feed the Chain State tab. Use ordinary Arm, Live, retention and recovery controls.
4. Compare against the reference profile at the same checkpoint. Include gaps, reused transaction IDs, witness transactions, offline restart, rollback, replay and a new block. Report any remaining dependency on a built-in definition explicitly.

## One store, two ways to write

| Part | What belongs here | What happens when a new block arrives |
| --- | --- | --- |
| Catalogue | Track and recipe identities, revisions, saved coverage, section locations and integrity information | Publish only the sections that have finished writing. Each track advances at its own pace. |
| Shared block ranges | Historical fields, byte positions and their search data, including sections written by custom recipes | Add sections for the affected heights. Backfilling a new track leaves other tracks usable. Bound file growth and allow additional parts. |
| Shared state database | Current entries, keyed lookups, checkpoints and Undo for built-in and custom state | Commit each index’s changes and its recovery information together. Isolate keys and progress by owner. |

Headers and the raw block archive remain independent sources. Saved recipe definitions describe how to reproduce a result. A view or export can choose a subset of fields without creating a new store. There is no store picker in this pass.

### Example · following one output

At block 170, transaction 1, output 1, the output position identifies a 40 BTC payment. Its Value and Locking Script share the creation range. The Output Locator gives the byte position when the raw block is available. Block 181 records the spending input. A later spend leaves the earlier output’s recorded facts alone. Chain State drops the live entry and records enough information to restore it within its recovery window.

A transaction ID lookup, an outpoint-to-spender lookup and the unspent set answer different questions. Keep these searches fast when moving the data. File consolidation alone does not replace them. A future Sat Ranges recipe could store ordered ranges on outputs and maintain a separate search by sat number inside the same system. Implementing Ordinals, inscriptions or a token standard is outside RC12.

## Rules the engine must enforce

1. **Stable identity.** Use the track identity and exact recipe revision. A revised formula or changed option gets independent results. Moving a row in the Timeline never moves its bytes.
2. **Separate coverage.** A file’s name gives its possible range. Only committed, verified sections count as indexed. A missing field is distinct from zero, an empty script and a pruned field. Chain State advances through the common continuous history it can verify.
3. **Safe publication.** Finish and sync the bytes before making them visible. A reader must see a consistent revision after an interrupted write. Keep state checkpoints tied to the selected chain and to available data. Refuse mismatches and recover from the last valid commit.
4. **Independent recovery.** Capture a key’s first previous value or absence within each block. Repeated writes in a block need one prior record. Keep the existing 288-block default and each index’s own limit. Expiring Undo alone never authorizes pruning.
5. **Deliberate reclamation.** Respect saved retention choices, references and Undo. Pausing grants no right to remove data. Clearing a track or reclaiming bytes must leave other owners intact, including a custom copy with the same keys. Reclaim only after the requested change has been checked and confirmed.
6. **Keep the source safe.** Build in a separate RC12 profile. Test upgrades and destructive cases on disposable copies. Preserve RC11, its settings and the external archive. Mark incompatible formats explicitly so a previous writer cannot mistake new data for an empty profile.

## Evidence required before handoff

- Prove physical sharing by inspecting the files and the database. Include multiple locators, Transactions, a custom history copy, Chain State and two custom state revisions. A common folder on its own is insufficient.
- Compare the results with independent block reads. Reopen offline, check forward and reverse lookups, and verify a zero value. Use the same key in two state recipes and demonstrate independent Undo, rollback, replay and clearing.
- Exercise partial coverage, interrupted publication, corruption, changed recipes, pruning and a track added later. Recheck previous results after restart. Preserve the Timeline regression coverage from RC11.
- Run the candidate from clean committed source. Check the packages and exercise the installed interface on desktop and narrow layouts. Record what was tested, the exact scope of any migration and anything still unproven.

A storage-efficiency claim needs a matched workload and checkpoint, including all lookup data, state, Undo and catalogue overhead. Report any temporary space required separately. A small fixture proves correctness on that fixture. Full-chain behaviour needs its own measurement.
