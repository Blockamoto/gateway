# Gateway generalisation audit

Experimental branch · 7 December 2026 · Includes the editable output tracking update

See the [field and preset inventory](ALCHEMY-FIELD-INVENTORY.md) for individual entries. All 92 hidden descriptors belong to 46 source fields, one original byte sequence and one block-relative offset per field. The descriptor count does not measure missing bench operations. Opcode branches have their own byte controls. Individual UI reachability still needs a complete walkthrough.

## Follow-up after the audit

The direct output update removed the extra Read outputs step from new recipes. Raw outputs can be collected immediately. Check creation status retains the enriched historical record. Collect and Table now share the client-side result position description, including saved output sources. The audit below describes the earlier checkpoint. Shared server-side capabilities and separate address and event selection remain open.

## Decision

Keep Bitcoin decoding, chain verification, transaction order, safe arithmetic, storage and recovery in Gateway. Make the choice of events, relationships, keys, rules and outputs visible in the recipe. Keep specialist names in the library. Give Table and Timeline a description of what the recipe produces so they can show the right controls without recognising the recipe's name.

**Start with the meaning of a collected record.** Today, two visibly different vials can both support an as-of query. A BRC-20 balance change is an event even though the vial is labelled State. A Memory write can power a balance query even though it is labelled Records. Changing the label alone would leave this inconsistency in place. Show separately what is stored and what can be reconstructed.

**Scope and evidence.** This is a source and catalogue audit, including the working tree for the new tracking steps. I loaded the editor registries in Node, enumerated all 46 drafts, inspected their steps and counted the 199 field descriptors. I followed representative routes into the JS, Python and Go readers. This covers the option families and named drafts below. It is not a click test of every combination, an inspection of user data, a benchmark or a proof of full-chain parity. Treat the later acceptance checks as work to do. The [migration audit](080-INDEX-MIGRATION.md) inventories old definitions and distinguishes the original audit from later fixture results.

## What the output update fixes and leaves open

The [eight tracking drafts](ALCHEMY-OUTPUT-STEPS.md) can now be built from Transactions or their relevant Inputs or Outputs. The common implementation is worth keeping. A single ordered pass can share a live outpoint map and interval allocator among several results. Four decisions remain bundled.

1. **Input scope.** Direct Inputs and Outputs become complete transaction sources in the compiled text. Show why the transaction is needed, which context is read and which fields are actually kept. Avoid silently widening a filtered stream. A filtered display must never create a partial spend ledger.
2. **Event selection.** Derive address also selects payments and spends and excludes unrecognised destinations. Split script decoding from event selection. Keep the original script and an explicit unknown result. The old Address history preset should request both events and the recognised-only filter.
3. **Range scope.** Assign ranges knows the subsidy schedule, while Mark and Propagate use a selected slice. Keep the shared allocator. Let the recipe declare where units originate, which units to follow and whether to emit placements, movements or the surviving set. Keep fee-to-miner mapping, loss and unspendable treatment explicit.
4. **Composition.** Address enrichment and range assignment currently exclude each other on one path. The editor enumerates eight legal shapes and translates them back to ledger modes. A meaningful ninth acceptance case is an unspent ranged output with a decoded destination, built without creating another mode. Unknown scripts must retain their outpoints and ranges.

Evidence spans [editor trackingPaths and ledgerPath](../ui/shell/alchemy.js), [OutputPlan.extend and transition](../experiment-b/alchemy_ledger.py), [engine planning](../experiment-b/alchemy.py), [Table projection](../ui/shell/collections.js), [vial inference](../ui/shell/collection-kinds.js), [live snapshots](../gateway_b_snapshot.go) and [balances](../gateway_b_balances.go).

## Inventory of the 46 drafts

The groups below are disjoint. Several combined drafts also expose individual choices. Counts refer to draft definitions, including those choices. Nine definitions contain a literal resolve or track instruction. The remaining 37 still include constrained operations such as position numbering and linked claims. Reopening a draft does not prove that all its rules can be rebuilt.

| Count | Drafts | Retain and expose |
|---:|---|---|
| 4 | Block headers, Raw blocks, Block height and hash, Fields | Keep direct field selections and the explicit header, count and transaction grouping. Separate raw body retention from header or recipe coverage. |
| 4 | Transaction locator, Output spender links, Output values, Output scripts | Preserve positions, optional reverse search, direct references, values and exact bytes. A pair of fields alone cannot certify complete spend coverage. |
| 8 | Historical outputs, Spends, UTXO set, Address history, Address UTXOs, Historical sat ranges, Sat ranges, Satline | Keep the new composable paths. Separate lifetime, address, provenance and views as above. |
| 6 | Inscriptions, Inscription positions, Bitmap districts, Bitmap parcel candidates, Bitmap district chain, Bitmap parcel claims | Expose exact byte matching, tag rules, event order, earliest valid key, parent evidence, target bounds and commitment rules. Preserve reasons for rejection and unknown evidence. |
| 6 | SRC-20 messages, BRC-420 deployments, BRC 2.0 messages, BRC 2.0 withdrawals, BRC-20 messages, Inscription metadata (CBOR) | Keep decode, projection and filtering editable. SRC-20 inherits the Stamps reader. Preserve invalid payload handling, integer precision and original bytes. |
| 5 | Counterparty, Bitcoin Stamps, Runes, Omni Layer, BRC-420 mint candidates | The first four call named decoders. Extract reusable carrier selection, concatenation, integer decoding, bounds and error reporting. The reference candidate uses a structure rule. A reference cannot establish ownership or royalties. |
| 5 | Inscription numbers, Previous output lookup, BRC-20 activity, BRC-20 balance changes, Jubilee split | Separate position identity, numbering, registration, spending evidence and exact arithmetic. Keep lookup compatibility until funding coordinates and response fields match. |
| 5 | Counter ranges, Mark an output, Coloured coins, Distribute a count, Custom coloured coins | Retain independent counters, seed offsets, signed direction, all eight order combinations and explicit remainders. A selected slice still needs funding amounts. |
| 3 | BRC-20 index, BRC-420 index, BRC 2.0 index | Retain selectable branches and distinct confidence levels. A combined draft alone does not guarantee candidate messages feed the validation branch. Verify each data dependency. |

Sources include [drafts and named readers](../ui/shell/alchemy-presets.js), [protocol patterns](../ui/shell/alchemy-protocols.js), [claim checks](../experiment-b/alchemy_operations.py) and [BRC-20 state](../experiment-b/alchemy_brc20.py). The nine direct calls occur in SRC-20 messages, the four named carrier readers, Previous output lookup, BRC-20 activity, BRC-20 balance changes and BRC-20 index. The older references and inscriptions handlers also remain compatibility entry points. Keep those parsers while saved text may still use them.

## Extract and Process

[Bitcoin field catalogue](../ui/shell/alchemy-fields.js) counts are descriptors, not menu buttons. Each hidden entry had a sourceOf relationship. Keep byte evidence available in advanced inspection without presenting it as a second independent fact.

| Source | Non-hidden | Hidden | Boundary to check |
|---|---:|---:|---|
| Block | 15 | 4 | Header, transaction count and transactions are distinct. Hashes, measured sizes, weight and offsets need their own origin labels. |
| Header | 10 | 14 | Keep the six wire fields separate from height, period, era and subsidy. Header-only coverage cannot supply transaction count. |
| Transaction | 18 | 14 | Preserve transaction and witness IDs, index, version, counts, flags, locktime, stripped and full bytes, weight and offsets. |
| Input | 13 | 16 | Keep previous outpoint, script, sequence, coordinates and witness data. Resolving the funding output belongs to Process. |
| Output | 9 | 8 | Amount, script and position are source facts. Destination decoding and spent status require additional rules or history. |
| Witness | 9 | 6 | Keep item order and byte boundaries. A script candidate may be arbitrary bytes. |
| Input script, output script, witness script candidate | 11 each | 10 each | One instruction reader and picker. Preserve opcode, push, length, prefix, token position, bytes, validity and malformed-tail evidence. |

| Process family | Options and ownership | Acceptance check |
|---|---|---|
| Source and branches | Whole records, individual fields, byte slices, optional gates, saved collection or subfield, preset steps, branch reuse | A saved source is pinned to the producer revision. Keep one-source limits explicit until joins define keys, ordering, multiplicity and missing rows. Reject cycles and stale or incomplete history. |
| Check and Filter | Boolean first-seen, keep-first, comparisons, contains, origin, opcode selection, push and malformed checks | Keep a false row distinct from a discarded row. Only a valid registration can claim a key. Preserve repeated matches and malformed script offsets. |
| Measure and Hash | Byte length, double SHA-256, chained commitments | Declare exactly which bytes, serialisation, domain and ordering a commitment uses. Keep recipe fingerprints distinct from data commitments. |
| Calculate | Count up or down, running count by key, count, sum, min, max, BTC display, distribute | Explicit grouping, inclusive gates, empty group behavior, exact integers, signed directions, overflow and precision. Formatting must not change arithmetic. |
| Encode and Decode | UTF-8, hex, Base64, JSON, CBOR, structure matching, field and instruction projections | Bound decoding work. Round-trip raw bytes where promised. Reject ambiguous fields or report missing, malformed and unsupported separately. |
| Track and Memory | Read outputs, resolve spends, mark and propagate, remove spent, derive address, assign ranges, trace movements, position numbering, prior output lookup, lookup, set if absent, set, add and subtract | Keep keyed state per revision and origin. Expose key types, condition, update order, dependent reads and result status. Support atomic multi-key writes before replacing balance logic. |
| Position and relationship checks | Marker, parent tag, source position, repeated marks, numbering rules, linked claims, registration | Separate claimed ID, earlier registration and actual spend in this transaction. Retest wrong input, moved parent, same-block unrelated spend, fee ordering and numbering around the cutoff. |
| Recipe administration | Library, branch shortcuts, editable text, Apply, copy, fingerprint, Run Test, saved input, save and Timeline | Label local shortcuts as reusable branches. Invalid edits must preserve the active draft. Reapplying a recipe must not create duplicate tracks or begin indexing automatically. |

See [editor offerings](../ui/shell/alchemy.js), [Memory](ALCHEMY-MEMORY.md), [engine](../experiment-b/alchemy.py), [colour tracking](../experiment-b/alchemy_colour.py) and [saved sources](../gateway_b_field_source.go).

## Collect, Table and search

| Surface | Keep | Simplify or verify |
|---|---|---|
| Vial and rack | Named result, whole record or field, per-block or interval result, open or sealed state, kind, pause, edit, remove | Describe row identity, fields, natural coordinates, key, ordering, grain, range and supported queries once. Show a human summary before saving. Removing a projected field cannot silently keep its parent. |
| Bitcoin Table | Existing expandable hierarchy, field selection, recipe fields, position navigation | Join only on verified chain context plus the required transaction, input, output or witness coordinate. Preserve multiple matches. Never zip two lists because they have equal lengths. A payload ID is separate from its source ID. |
| Records and As of block | Historical events, explicit complete-state snapshots, field projection, range selection and pagination | A live view requires the entire eligible stream or a verified equivalent checkpoint. A filtered, grouped or incomplete report cannot expose unrelated keys from a backing map. |
| Balances | Address holdings, holder history, BRC-20 available, reserved and total, supported Memory writers | Declare who owns a balance, asset key, units, update type and coverage. Keep inactive and zero holders in historical snapshots. Unspent-only holdings have a different population. |
| Positions | Range lookup, offset, source, allocation and as-of height | Advertise only for a complete interval mapping. Distinguish absolute numbers from marked, output-relative offsets. Never imply every tracker can answer every position query. |
| Spend links | Both directions, independent funding recipe, value and script enrichment | Unknown stays unknown when spend history is missing. Reject conflicts and stale revisions. Exercise two sources with different coverage and reordered results. |
| Search and top bar | Searchable fields, transaction IDs, exact values, inspect, repeated matches, next, back, restart and cancel | Preserve every occurrence of a duplicated transaction ID. Deduplicate the same position across recipes with matching chain evidence. Pin cursors to the starting data and refuse reused pages after an incompatible change. |
| Export | Preserve existing export definitions, reference representations, scope and gap information | The [older exporter](../ui/shell/index-export.js) explicitly recognises inscriptions and one district definition. A future generic export needs the schema, revision, codec, coverage, positions and exact integer representation. Keep legacy output readable. |

The main risk is multiple independent decisions in [collection kinds](../ui/shell/collection-kinds.js), [browser](../ui/shell/collection-browser.js), [balance choices](../ui/shell/collection-balances.js), [Go snapshots](../gateway_b_snapshot.go) and [Go balance sweeps](../gateway_b_balances.go). A compiler-produced description should drive the interface. The server must still verify schema, coverage, source identity and cursor proofs on every relevant request. A client-side description is never authority to read a backing store.

## Navigation, operation and settings

| Area | What belongs there | Guard against |
|---|---|---|
| Overview, Details and inspector | Open a position, inspect source bytes or track evidence, return to the same state. Preserve the browser history and separate block, transaction, address, sat and claim links. | Switching workspace losing an unsaved draft or stale responses replacing a newer selection. A specialist route should report its required data and missing coverage. |
| Timeline | Play, pause, stop, skip, step, history, zoom, range handles, selected tracks, dependencies, progress, retry, resume and coverage | Match collapsed and expanded controls by purpose. Test coincident handles at full-chain scale, keyboard, touch and reduced motion. Progress means committed work. Checked heights, cached bodies, retained raw files and mounted Core data are different facts. |
| First run and Base | Source, folder, scan, startup, browser and entry. Base can collect headers or whole blocks. | Skipping or navigating does not grant new network, retention or indexing intent. Check new, resumed and previously configured profiles. Preserve explicit header-sync requests and one Base track after repeated saves. |
| Connection and Peers | Offline setting, header sync, manual peers, Core RPC, mount, preparation, file paths, authentication and independent mirror | Keep inbound serving and unavailable sharing options gated. Preserve secrets on partial saves. Do not enable networking through a recipe. Display the actual source separately from the preferred source. |
| Storage | Index location, retention directory, capacity, private cache, retained body ownership | A cache hit cannot count as a retained body or a recipe result. Leave the visited-block toggle out of normal settings. Never move data on a folder edit without explicit migration. |
| Startup and Browser | Sign-in integration, routing, companion, browser profile, diagnostics and approval | No side effects merely from moving through the carousel. Preserve rejected requests, pending permissions and explicit retries. |
| Appearance and Updates | Warm off-white, Dark and Observatory, theme propagation, version and update controls | Preserve contrast, mobile layout, keyboard focus and saved theme across embedded panels. Preview verification must not trigger publication. |
| Legacy paths | Settings comparison, old flow editors, locked cards, deferred indexes, saved lookup-only data, command line tools | Audit entry points and old links before deletion. Distinguish hidden, disabled, readable and runnable. Keep inspection separate from permission to resume an old producer. |

Sources include [app routing and settings](../ui/shell/app.js), [workspace](../ui/shell/workspace.js), [setup](../ui/shell/network.js), [Base](../ui/shell/first-recipe.js), [theme](../ui/shell/theme.js), [transport](../ui/shell/index-transport.js), [coverage](../ui/shell/index-timeline.js) and [legacy index gates](../ui/shell/index-cards.js).

## Implementation order and acceptance gates

1. **Publish the result description from the planner.** Start in comparison mode. For the eight old ledger forms, their eight editable counterparts, all remaining drafts and fixtures with custom names, compare the editor, Table and server on field types, row identity, supported queries and unknown history. Include filtered, projected, aggregate, branched and mixed old/new cases. Keep saved recipe text and fingerprints stable. No general State switch until the recipe supplies a key and a complete update rule.
2. **Separate reading, matching, enriching and changing state.** Compare Resolve spent outputs and Previous output lookup side by side, including previous height, outpoint, input index, funding value and script. Preserve both until they can be expressed as projections of one verified link. Add the ninth address-plus-range recipe and prove that enrichment preserves row identity and count. Check unknown scripts, coinbase, fees, same-block spends and duplicate replacements.
3. **Make validation expressible.** Add typed, ordered lookups across named sources with pinned revisions, explicit missing-data policy and conditional atomic updates. Use a valid deployment following an invalid first attempt, duplicate registration, overspend, reserved transfer, later spend and rollback as fixtures. Then compare BRC-20 outputs with the old tracker. Keep broader tickers, BRC-420 royalty and ownership checks and programmable execution outside claims of parity.
4. **Replace specialist readers incrementally.** Start with a bounded carrier and explicit byte order, such as the supported Omni message. Prove malformed, unsupported, duplicate and empty cases before moving on to multi-carrier readers. Decompose position identity, tag decoding, parent verification and eligibility independently. Preserve pre/post-Jubilee, linked-claim and winning-parent fixtures. Maintain old readers until a saved recipe round-trip and replay agree.
5. **Verify performance, recovery and migration before retirement.** Record machine, build, source, block range and data size. Compare old and new output hashes, wall time, peak memory, stored bytes, cold and repeat page reads, cancellation latency and restart work. Use the same frozen data for both runs. Include a dense range, a sparse range, a checked-empty block, missing history, a truncated page, an interior fork, an interrupted write and a disconnected checkpoint. Reject conflicts before exposing partial answers. Reopening one page or comparing Genesis alone cannot establish production parity.

For 0.7.9, keep a stopped source read-only and use [inventory, isolated stage, verify and compare](080-MIGRATION-CLI.md). Preserve separate optional TXIO layers, header/body provenance, current and historical addresses, spent and unspent outputs, retained sat ranges, resumable traces, inscription identities, private lookups, fixed and custom Bitmap profiles, generation-specific receipts and locked options. Compare outcomes, reverse lookups, gaps, rejection reasons and rollback behavior. Preserve unsupported data as readable evidence. No automatic switch or deletion follows from a successful comparison.

Useful verification entry points include [blank-bench paths](../scripts/test-alchemy-output-steps.js), [legacy labels](../scripts/test-alchemy-tracking-labels.js), [engine replay](../experiment-b/test_alchemy_output_steps.py), [snapshot tests](../gateway_b_snapshot_test.go), [sat recovery](../gateway_b_sat_resume_test.go), [checkpoint checks](../gateway_b_track_state.go), [paging proofs](../gateway_b_snapshot_proof.go) and [Table columns](../scripts/test-table-recipe-columns.js). This audit did not rerun those suites, modify application code, migrate a profile or publish a build.
