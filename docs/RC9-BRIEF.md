# Gateway 0.8.0 RC9 · Implementation brief

**First pass · 21 December 2026**  
This brief is for builders and testers of the Windows release candidate. This document specifies the target. Use the [implementation guide](RC9-IMPLEMENTATION.md) and tests to judge what has shipped. An unchecked requirement is still open.

## Purpose

A person can keep a full Bitcoin archive, selectively organise it into columns, or retain only the fields they need. They can then build another field from the first, open the same rows in Explorer and Table, and choose which searches deserve extra space. Every saved byte should have a clear purpose.

RC8 already has the parser, header verification, live capture, most of the formula engine, editable child tables and checked storage. The key issue is coupling. Asking for a count can cause an entire transaction directory to be retained. Two independently selected columns can duplicate row positions. A name can trigger an unexpected search index. RC9 should remove those surprises while keeping the existing visual style.

## 1. One engine

**A field enters a formula, functions perform the work, and a new field comes out.** Any compatible result can be an input later. This is the Table version of Extract → Process → Collect.

| Concern | Contract |
|---|---|
| Reading | Parse and verify what is needed. A temporary read, a Table view or a dependency in a calculation does not authorise an additional persistent index. |
| Processing | Run built-in or user-defined functions against declared field inputs. Preserve types, scope, original row order, row counts and the distinction between empty, zero and unknown. |
| Collection | Persist selected outputs, shared row identity, definitions, coverage and verification evidence. Keep intermediates transient unless explicitly selected or independently retained. |
| Verification | Identify the source and what evidence remains. Confirm file integrity independently of chain anchoring and independent recalculation. Never advance checked coverage through a gap. |

### Bitcoin data and row identity

- A native field is present in Bitcoin's serialization, even at a variable position. Examples include TX Count, an output amount and a locking script. A computed field such as Offset, a digest or a total belongs to the appropriate row in the same hierarchy.
- A versioned schema identifies the fields that reconstruct a block. Store the definition once. Protect native names within each scope. No per-value native/derived tag. Calculations are excluded from reconstruction.
- Keep verified header selection independent. Height and Block Hash follow the checked header range automatically. Headers alone give no transaction count. A block body supplies TX Count directly from the encoded count following the header. A count kept on its own should need only a compact count and shared evidence.
- The transaction ordinal is its original zero-based position. Retain it for addressing even after sorting or filtering. Offset measures bytes from the start of the block. One can scan the known block to find a transaction. A saved offset map is optional. Lookup from a transaction ID alone is a separate choice.
- Use one logical hierarchy and the same field conventions for native, computed and custom child rows. Every addressable level gets a global view over compatible data. Nested and global access share rows. No automatic copy of an entire child table or lookup by field name.

## 2. Storage and verification

| User choice | Durable result | What can be recovered |
|---|---|---|
| Full block, no expansions | Original block bytes | All Bitcoin fields in source order |
| Full block, expanded | Move selected native byte ranges into ordered columns. Keep the remaining bytes and reconstruction instructions. Derived columns are additional. | The identical complete block. Unselected data remains available. |
| Extraction | Only selected columns, necessary shared ancestry and evidence after processing succeeds | Saved fields and their original locations. Omitted data needs another source. |

**No duplicate payload.** An expanded block is a logical full block. A native byte belongs to exactly one stored payload. Share structural data among compatible columns. Avoid separate per-row locators in a complete block by default. Benchmark random access against scanning before reconsidering. For sparse extraction store the minimum position at the level where it is needed and inherit ancestors. Never renumber sparse occurrences. Use block identity as well as height to guard against a chain change.

**Reuse.** Combine separately saved ranges only when the network, block anchors, field meanings, row identities, recipe versions and coverage agree. Share common values and ancestry. Reopening must be able to reject stale, corrupt or incompatible sources. Rebuilding uses only a complete set of native bytes. Preserve original lengths, order, zero-length values, witness boundaries and original scripts. Verify a reconstructed block before publishing it or releasing the previous representation. Interrupted work must leave a readable committed version.

**Evidence.** A checksum confirms stored integrity against its receipt. A matching header anchors a block. Neither establishes an extracted amount independently. Recompute from retained, reconstructed or newly acquired verified source bytes when available. Mark unavailable evidence and incomplete results honestly. Respect offline and peer settings. Never claim full consensus validation. The exact frequency of on-demand rechecks is a review item.

## 3. Functions, formulas and saved fields

Preserve editable formula chains, child counts, original positions and bounded history. Validate cycles and parent scope. Allow a compatible saved native or calculated field to feed a later recipe. Make missing inputs visible before running. Record dependencies through to the selected result. A changed source or recipe must invalidate precisely the affected uses.

Keep exact editable source and version for audit. Use a separate calculation identity for comparison. Resolve function and field references to their definitions and include the meaningful operations, argument order, constants, row scope, input semantics and execution version. A display-only rename should preserve calculation identity. A functional change must travel through dependent formulas. Comparison means matching normalised definitions under the same rules. It cannot establish that two arbitrary programs always behave identically. Never treat a matching identity as permission to run imported code.

## 4. Timeline and Table

Keep RC8's overlapping colours, block-aligned ranges, gaps and zoomed dividers. Keep expansion of a tree branch visually distinct from a storage choice. Keep the existing Table and Indexes controls where possible.

| Track | How it works |
|---|---|
| Blocks | Replaces the separate Raw Blocks acquisition track. Arming the parent keeps complete blocks. Its Live setting follows new blocks. |
| Headers | Verified chain information remains available independently. Height and Block Hash inherit checked coverage. |
| Children with Blocks armed | An expansion control chooses columns. Selected expansions inherit Live. Source availability and saved-column progress have separate meanings. |
| Children with Blocks disarmed | Each field can be armed for extraction and given its own Live setting. On switching, carry selected expansions into the extraction selection. |
| Indexes | Separate top-level group. Every deliberate search lookup gets its own track, progress, coverage, Live choice and removal path regardless of build speed. |

- Fields, formulas and custom child definitions belong inside Blocks. A global view is available automatically. A lookup stores its search structure and a reference to matching rows. Reuse the saved rows. Compare sorted references against repeating keys on disk before changing the lookup format.
- Before Play, report the range, what is already available, local work, missing source blocks, additional stored data and relevant space constraints. A later index should use compatible fields first, then local blocks, then permitted acquisition for missing sources. Allow the user to adjust the plan. Never treat an uncovered search as a definitive negative.
- The Gateway process owns approved work. Reopening the browser reconnects. Keep pause, stop, recovery and source changes dependable. Let a new job start while Live continues. Capture incoming blocks independently of historical processing. Give work already at the tip priority and show how far each column has progressed.

### Keeping or removing data

Hiding rows has no storage effect. Disarming stops future work. If data exists, offer **Keep existing data** by default, a red, specific removal option with final confirmation, and **Cancel**. Cancel changes nothing. Explain the affected range, rebuild cost and dependent data. Apply the same review from the existing Indexes area for already-disarmed tracks.

Collapsing an expanded native column must return its bytes to the full-block representation and verify it first. Removing a calculation drops only its requested saved result. Deleting an extracted field can lose the only local copy. Preserve shared ancestry and protect dependants. Removing a lookup leaves its source rows. Removing a view must never masquerade as deleting data.

## 5. Storage policy and Live

- The folder step and Settings edit the same storage policy. Keep the default Gateway Data location. For full history, show the estimated capacity requirement, remaining room and warnings. Never silently prune a permanent archive.
- Use **Live → Most recent blocks** for rolling retention. Blank keeps the selected history. A positive integer chooses the tip depth. Replace the 4,096 implementation ceiling with bounded internal pages. The size of a user window must not dictate the size of an individual allocation or routine recheck.
- In extraction or rolling retention, protect every block still needed by selected work. Release eligible data only after successful durable processing. Stop before the earliest unfinished block. An unexpected gap is visible and recoverable from a permitted source.
- Account for committed bytes, unfinished results and temporary write space. Track counters incrementally and check actual free space periodically. Limit historical acquisition ahead of processing by bytes. Slow acquisition early, warn, then pause safely when work cannot fit. Continue protected work where safe. No unbounded retry or repeated whole-archive scanning.

## 6. Explorer and export

Explorer retains known-block, transaction, input and output navigation. Use suitable saved indexes when present. Explain source, coverage and limits. Fall back to available local bytes or permitted on-demand retrieval. Never silently create a permanent index. Distinguish source, trust and lookup route.

Keep JSON export revision and provenance. Preserve ordinary spreadsheet compatibility for CSV. Offer equivalent source and coverage information separately where needed. Verify that pagination, selected fields and original row order match the inspected data. Reject source changes during export.

## 7. Release boundary and deferred work

Keep the Bitcoin engine, user definitions and **all capabilities required for 0.7.9 migration**. Set aside every unrelated packaged indexing preset, example, field and protocol for later 0.8.x review. A library entry and its embedded payload must be audited together. Preserve shared functions and test fixtures. Avoid dedicated protocol implementations in parallel with ordinary fields and tables.

The [0.7.9 scope guide](../Gateway-RC9-079-Scope-Guide.md) records the mapping. Check each family individually.

| 0.7.9 data | RC9 concern |
|---|---|
| Headers | Selected chain and verified bytes |
| Bitcoin Blocks | Full payload, gaps and pruning |
| TX ID Locators | Original positions, repeated IDs and sparse searches |
| TXIO and output facts | Funding and spending links, independently retained amounts and scripts |
| UTXO set | Checkpoint and eligible outputs. Preserve existing capability. Deeper design review is deferred. |
| Address state | Balances at a defined checkpoint |
| Address history | Receipts, spends and coverage |
| Sat state | Ranges, history and saved trace evidence |
| Inscriptions | Witness positions, IDs, content and lean scans |
| Reveal transaction lookups | Partial and lookup-only observations |
| Bitmap Districts and Parcels | Generations, claim ordering, parent evidence, pending and validated decisions |

**Later RC9 pass.** Migration implementation, old-profile compatibility testing and the deeper UTXO review are deferred. Retain existing readers and evidence without claiming RC9 parity. No in-place conversion, forced reindex, erasure of old user data or automatic enabling of old jobs. RC8 profile compatibility is outside the current acceptance scope.

## 8. Acceptance and delivery

1. Test Headers Only, count-only extraction, complete blocks, partial expansion, mixed native and derived data, sparse positions, empty values and byte-exact reconstruction after restart. Include real legacy and witness examples, damaged input and interrupted publication.
2. Test reused fields across separate runs, rename and change propagation, same-named different definitions, gaps, reorganisation, nested/global equivalence, automatic view versus deliberate lookup and deletion safety.
3. Test Live and backfill concurrency, browser closure, low disk space, rolling windows beyond 4,096, unprocessed ranges and offline recovery. Measure storage, access costs and actual application behaviour. Clearly separate estimates and measured results.
4. Check narrow and desktop controls, keyboard navigation, source disclosure, export and packaged defaults. Review updated production paths against RC8 tests. Explicitly identify baseline failures, skipped checks and incomplete targets.
5. Keep the branch traceable to the verified RC8 source. Build a Windows candidate, record commit and checksums, supply a safe testing path and document rollback. Preserve the running RC8 archive. No public release, activation of update feeds or unsupported compatibility claims.
