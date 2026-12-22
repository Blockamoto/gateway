# Gateway RC9 · What belongs in the engine?

**Scope guide for review · 21 December 2026**  
This guide separates the first RC9 pass from a later 0.7.9 migration pass. It proposes a packaging boundary. It does not authorise deletion of user data or certify migration support.

## Release boundary

**Gateway 0.8.0 keeps the general engine and the full set of capabilities needed to migrate 0.7.9 indexes.** Apply this rule to every packaged custom index, recipe, function, formula, field, preset and lookup. The protocol names below are examples. The same rule governs items that nobody has named yet.

1. **Keep the engine.** Preserve the shared operations required for Bitcoin, editable formulas, custom tables and user-created indexes. Users remain free to build definitions outside the packaged catalogue.
2. **Keep migration-related items.** Identify the 0.7.9 saved records, lookups, relationships or evidence each item supports. Keep the necessary dependencies too. Preserve Inscriptions, Districts and Parcels in this scope. Express each capability once through the modern engine.
3. **Set everything else aside.** Defer every packaged extra outside that scope to individual review in later 0.8.x releases. This includes unrelated examples even when they use familiar Bitcoin fields.
4. **Resolve uncertain cases before removal.** Trace mixed bundles at field and function level. If a dependency is uncertain, flag it for audit. Record what would be lost before excluding any component that may support migration.

**Timing.** Retain the in-scope capabilities in this pass. Full testing, auditing and the migration itself belong to the later RC9 pass. Keeping a definition does not establish parity with a legacy index.

## First pass

Ship a working Bitcoin browser and a general way to build indexes. A migrated capability should use the same Table, Timeline and Indexes facilities that a user would use to build it today. Avoid duplicating the old storage format, background jobs or dedicated interface.

| Decision | What it means |
|---|---|
| Keep the engine | Read and verify Bitcoin data. Retain full blocks or selected fields. Preserve source order and relationships. Support editable functions, formulas, reusable fields, custom child tables, history and explicit search indexes. |
| Keep navigation working | A known block and position can open on demand. Browsing the hierarchy or its global views reuses the same data. Creating an index is a separate user choice. |
| Retain 0.7.9 migration capabilities | Keep the relevant existing definitions, fields, dependencies and evidence. Consolidate duplicate implementations only after checking that nothing needed for migration is lost. |
| Set other packaging aside | Exclude all unrelated packaged indexing features from 0.8.0. Preserve the shared engine and keep regression fixtures outside the shipped catalogue. |
| Defer migration | Review the existing 0.7.9 reader against the new storage design in a later RC9 pass. No profile conversion, old-data cleanup or migration requirement for the first pass. |

**An example.** A witness item already has a place under an input. A user-defined recipe can read it and return several inscription rows. A global view can show those same rows across blocks. If the user wants direct search by inscription ID, they add a track under **Indexes**. The search stores only what it needs to find the rows. The block, the child rows and the search each have a different job.

## What to do with the current package

RC8 had 23 packaged calculations alongside the user’s own formulas. RC9 retains eight of those choices and sets aside the other 15. Its field library contains 65 optional formulas across five groups. The editable Inscriptions child table is a separate entry point.

| Current surface | Proposed treatment |
|---|---|
| Current Table formulas, field editor, functions, child row rules and generic matching, aggregation and state operations | Keep. A blank project can create, save, reopen and search a user-defined field without loading an example. |
| Unspent outputs, Address balances, Address payments, Ordered output ranges, Range movements | Keep the parts supporting 0.7.9 UTXOs, address history, balances and sat state. Audit the extra calculations separately. A range movement alone cannot certify a complete sat history. |
| Inscriptions child table, Reveal records, District claims and Parcel claims | Keep the relevant definitions and fields. Audit overlapping reveal paths before consolidating them. Use the common engine. Preserve evidence where a rule cannot yet be replayed. |
| BRC-20, BRC-420 messages, deployments and references, BRC-2 messages, programs and withdrawals, SRC-20 messages | Exclude these eight choices from the default package. They fall outside the released 0.7.9 indexing scope. |
| Bitcoin Stamps and Counterparty | Leave both out of 0.8.0. Neither has a dedicated entry in the current Table calculation menu. Historical references are not a reason to add one. |
| Counter ranges, Distribute a count, Mark an output, Coloured outputs, Custom colours, Follow the spend from block 9 | Move these six demonstrations out of the shipped picker. Retain generic state operations and regression tests. |
| Metadata | Preserve original metadata bytes and any required interpretation. The standalone decoding example sits outside the package. Original metadata remains attached to its source records. |
| Field library | Keep Payment destinations (9), Outpoints and UTXO inputs (19), Blocks and transactions (13), Witness scripts and reveals (11) and Sat issuance (13). The user can build the two running totals **Cumulative output sats** and **Output sats so far** from general functions. Both remain regression examples outside the package. The repository records individual decisions in `docs/TABLE-079-FIELD-AUDIT.md`. |
| Automatic lookup defaults | Keep global views automatic. A field name ending in “ID” should never by itself allocate a saved search index. Show a user-requested lookup as a track under **Indexes**, even when it builds quickly. |

**Packaging check.** Record one decision for every shipped item, with its engine role or 0.7.9 dependency and the check that proves it. Review the picker, setup links, imports, help, embedded files and release bundle together. The current executable embeds examples separately from their menus. Hiding a menu item alone leaves packaged assets behind. Protect user-authored recipes, the ability to import them and the functions they actually use. Verify that the unbundled definitions can still be supplied as user input wherever the engine supports them. Report missing generic operations separately.

## Later RC9 pass · Moving 0.7.9 data into the engine

The old catalogue included historical variants and private lookups. Count each source once. The following map groups the migration work by the meaning of its data. Some rows include several variants.

| Legacy data | Destination and evidence to preserve |
|---|---|
| Headers | Checked header sequence with height and block hash supplied by the chain. Keep the original chain anchor. |
| Bitcoin blocks | Retained bytes and exact coverage. Verify byte-for-byte reconstruction if native fields have been moved into columns. Preserve gaps and pruned positions. |
| Transaction locators | Store the original transaction order and any retained IDs once. Use an explicit ID lookup for reverse search. Preserve all occurrences of a repeated ID. |
| TXIO and spender records | Join each spending input to its funding output when supported. Preserve independent coverage of values and locking scripts. An absent spend record is insufficient to claim an output is unspent. |
| Unspent outputs | Keep the checkpoint and its eligible output set. Continuing it requires compatible history and rules for reorganisations. |
| Address balances | Keep the balance at its saved block and the rule used to recognise the destination. |
| Address history | Preserve receipts and spends in original order, including partial history. A balance alone cannot reconstruct that history. |
| Sat ranges and saved traces | Preserve current ranges at their checkpoint and historical movements separately. Retain old trace evidence without enabling previously deferred tracing. |
| Inscriptions | Preserve witness and envelope positions. Retain IDs, metadata and bodies where present. A lean scan can legitimately lack IDs or bodies. |
| Reveal-only lookups | Keep their restricted scope. Recover saved hits without implying a complete transaction index. |
| Bitmap Districts and Parcels | Preserve rule generation, claim order, parent evidence, target transaction count and decision. Keep experimental observations separate. Incomplete proof or missing District history leaves a Parcel pending. |

### A short review before migration ships

1. **Inspect.** Identify each source, its version, verified ranges, omissions and remaining space. Show which facts can be reused, which need local recalculation and which require more blocks.
2. **Stage.** Reuse the existing migrator's readers where they prove compatible. Write a separate offline result through the RC9 engine. Leave the original usable. Carry over no authentication credentials, active jobs or automatic network access.
3. **Compare.** Check positions, field values, block bytes, gaps, lookups and historical decisions. Test interruption, resume, wrong-chain inputs and missing evidence. Check separately whether new blocks can extend a result.
4. **Report.** Distinguish editable, reproducible results from historical snapshots, partial observations and unsupported data. Never silently discard a family. Let the user review the report before switching.

**Why this matters.** A user with 0.7.9 headers, saved blocks and partial inscription positions can potentially reuse all three. They should only need to fetch missing blocks when a new calculation actually requires those bytes. The existing migrator targets RC8. Its successful tests do not establish RC9 compatibility.

## Source checks

- [0.7.9 release gates](https://github.com/Blockamoto/gateway/blob/a9b1722aee6d150af96822da2329ae54bf178de0/release_availability.go) and [Parcels release notes](https://github.com/Blockamoto/gateway/blob/a9b1722aee6d150af96822da2329ae54bf178de0/docs/RELEASE-NOTES-v0.7.9.md) define the legacy boundary.
- [RC8 Calculate menu](https://github.com/Blockamoto/gateway/blob/c1f0de174acd7d1bccd730497a60e130a812c861/ui/shell/table-calculations.js), [field library](https://github.com/Blockamoto/gateway/blob/c1f0de174acd7d1bccd730497a60e130a812c861/docs/TABLE-INDEX-FIELDS.md) and [embedded resources](https://github.com/Blockamoto/gateway/blob/c1f0de174acd7d1bccd730497a60e130a812c861/gateway_shell.go) establish the packaged inventory.
- [Existing Table migrator](https://github.com/Blockamoto/gateway/blob/c1f0de174acd7d1bccd730497a60e130a812c861/docs/TABLE-IMPORT-079.md) and [legacy field audit](https://github.com/Blockamoto/gateway/blob/c1f0de174acd7d1bccd730497a60e130a812c861/docs/TABLE-079-FIELD-AUDIT.md) describe reusable work and its limits.
