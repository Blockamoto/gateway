# Historical Gateway 0.8.0 flow-engine handoffs

The current R18 preview and first public recipe format are documented in [the current handoff](080-PRIMARY-DOCUMENT-PREVIEW.md). The URLs and receipts below describe earlier preserved previews.

Historical update: 2026-11-05. This is an isolated local development preview from a
dirty `0.8.0` working tree at `09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`.
R15 is the current builder-usability follow-up. Open its isolated offline preview
at <http://127.0.0.1:65038/?resolve=indexes.gateway>. It uses a verified copy of
the six saved R14 recipes and block-one output. See the [builder handoff](080-FLOW-BUILDER.md)
for the changed controls, final executable identity, tests and remaining limits.
Theme infrastructure and built-in themes are deferred; the visual alternatives
remain in `build/design-review-2026-11-05/design-review.html`.

The separate current **R15 Bitcoin-peer preview** is
<http://127.0.0.1:50875/?resolve=peers.gateway>; its builder is
<http://127.0.0.1:50875/?resolve=indexes.gateway>. The bounded verification checked
68 new headers through height 974,676 and one current block. Networking remains
enabled with headers paused, no derived run and Raw retention off. See the
[live-preview handoff](080-LIVE-PEER-PREVIEW.md) for the checked state and limits.

The earlier R14 offline block-one preview remains at
<http://127.0.0.1:57812/?resolve=indexes.gateway>. Earlier profiles, packages
and original receipts remain preserved. The separate R14 handoff uses the tested
R14 executable with refreshed documentation, a validation summary and its own
block-one screenshots.

The separate **network-enabled R14 preview** is
<http://127.0.0.1:55693/?resolve=peers.gateway>; its flow editor is
<http://127.0.0.1:55693/?resolve=indexes.gateway>. Bitcoin peers remain enabled,
while header synchronization is paused at the checked height 974608. No derived
track is configured and no indexing run or Raw retention was started. This is
an independent profile; the offline authored example above stays preserved.

The portable handoff is `build/Gateway-v0.8.0-flow-native-v4-r14-handoff-v2.zip`.
Its `VALIDATION-SUMMARY.json` links exact evidence hashes; the external package
receipt is `build/locator-flush-followup/evidence/native-v4-r14-handoff-v2.json`.
The first R14 handoff remains preserved; v2 adds the final scope audit and live
peer evidence without changing the tested executable.

## Live preview and acceptance boundary

The new profile checked the existing 969,480-header baseline and 5,129 additional
peer headers. One explicit request fetched the unseeded 1,617,617-byte block at
height 974608, with selected-header, proof-of-work, Merkle-root and witness checks.
The response explicitly reports that full Bitcoin consensus was not executed.
Before that request, automatic body downloads were zero; afterward there was one
body response and still no derived head, configured timeline or Raw store.

Core RPC/mounting, serving and cache sharing are off. Peers remain connected;
the Headers track's Live control resumes the deliberately paused header snapshot.
Recipe editing and browsing do not themselves start historical runs. Review the
range and dependencies before starting an armed recipe. The existing offline
block-one profile provides the already authored and executed example.

The [acceptance audit](080-ACCEPTANCE-AUDIT.md) maps the full request to implemented
behavior, evidence and limits. No additional concrete implementation defect was
found. Full positive native Parcel parity remains unverified: the known child
requires provider coverage of all 843,702 heights through 843701 and exact District
coverage for 51,267 heights. Available inspected sources do not supply that prefix.
Provisioning or downloading the missing history and building its prerequisites
is a separate substantial data/storage/runtime decision; it was not started.
Full-chain throughput and hardware power-loss behavior also remain unproven.

## Compatibility when trying the preview

Use separate profiles for these previews and older versions. Reading an old
layout leaves it unchanged, but explicitly saving a display hierarchy writes
**schema 3, which 0.7.9 cannot read**. Preserve the former layout if downgrading.
Frozen v3 Parcel data retains its original identity; current v4 data is separate.
Optional inscription-ID heads that are missing, orphaned or differently bound
require reviewed repair or explicit IDs-off continuation. They are never silently
adopted or backfilled. Custom tables have their own output view rather than every
native Explorer presentation; the wider modular interface work stays in 0.8.1.

## Implemented behavior

The existing Recipe panel edits executable graphs through named source, value,
control, table and declaration ports. Changing a graph changes its program; the
backend independently derives that program before admission. Incomplete graphs
cannot be saved. Import/export, immutable revisions, exact stored JSON hashes,
shared inputs and the existing maximize control are integrated.

All 27 native definitions can be adopted into these graphs. Three core examples
expose witness rows, script tokens and persistent input/witness counts. Seventeen
public protocol documents cover Ord reveals, complete inventory, metadata,
properties, Districts, Parcel claims and versioned parent/Parcel policies. The
original eight protocol files remain byte-identical to the preserved R8 package.

Enabled native derivations run through actual JSON and the common typed engine.
Native inventory and Districts now use owned Bitcoin bytes and streaming-v2
instructions. Current validated Parcels use a separate v4 identity, exact District
checkpoints and owned parent evidence. Frozen v3 Parcel generations remain
read-only. Physical native codecs, retained layers and their query contracts
remain explicit; custom output tables do not automatically become native Explorer
interfaces. Historical writers remain gated.

Ord envelope and relationship policies are ordinary instructions composed from
byte, list, arithmetic, CBOR and Brotli operations plus checked generic evidence
inputs. Compatibility viewer paths and frozen readers remain where documented.
This work does not introduce the 0.8.1 interface or custom-function system.

## R14 bounded storage follow-up

Transaction Locator batches now overlap at most four independent immutable
commit files, then at most four independent packed buckets. Every worker joins
before its phase completes, before any error returns and before active membership
or the final head is published. Every existing file sync, durable replacement,
directory acknowledgement and authority/consent check remains in place. Browse
point writes retain their serial path; no storage format or recipe JSON changed.

The matched public-API comparison uses fresh offline profiles and authentic
genesis through block 200. All 206 transaction positions and all 506 persistent
locator files match R13 exactly, including packed buckets and receipts. Reuse
and restart reuse read zero source blocks. Across three pairs, median flush time
is 21.772 s in R13 and 20.472 s in R14 (6.0% lower). Median total initial runtime
is 61.734 s and 62.484 s respectively, so no end-to-end speedup is demonstrated.
Full repeated timings and limitations are recorded in
`build/locator-flush-followup/repeated-comparison.json` and the
engine ledger; the earlier 113.938-second mixed-consumer R12 flush is a different
workload and is not the baseline for this comparison.

Focused Go verification has 108 passing named checks and one explicitly opt-in
diagnostic skipped, across 54 top-level checks. It covers both persistence phases,
concurrent failure and cancellation, joined workers, old-head visibility, retry,
exact serial bytes, legacy layouts, browse acknowledgement and admission fences.
This is a changed-path run, not a fresh whole-package regression. The R14 browser
again validates 47 graph families and commits the edited block-one counts; its
compiled Bitmap API passes four check groups. Complete positive native Parcel
coverage and full-chain performance remain unproven.

## Preserved R13 follow-up

Native Inscriptions, its optional ID locator, Transaction Locator and IO Links
now rewind to an authenticated shorter selected tip. They keep old immutable
batches and recheck selected authority, publication permission and cancellation.
Unknown hashes within the selected chain still stop recovery. Controlled
shortening/restoration tests use authentic block bodies; they are not evidence
of an actual mainnet fork. Raw's reviewed recovery and Sat's separate rollback
remain intact.

The optional inscription locator now takes permission from the admitted
Inscriptions selection and its Conventional IDs option. A missing, orphaned,
lagging or differently bound optional head produces an explicit repair message
before native advancement. It never silently adopts orphan files or backfills
unreviewed history. For a blocked legacy run, stop it, review the same range
with optional IDs off, then start again to continue existing coverage.

Actual compiled 0.7.9-to-R12 migration checks preserve the old Lean and Full
stores and produce byte-identical continuation files at block 792436. Separate
R13 Lean/Full checks now publish and reuse the requested optional IDs across
restart and continuation. A genuine old unpublished locator is refused without
mutation; explicit Stop and IDs-off continuation preserve all 1,747 orphan files.

Saved recipe readiness reuses successful compilation of exact bytes within this
process. The memo retains immutable canonical text and semantic identities, with
64 entries and a 16 MiB canonical-payload limit plus bounded metadata. Each
caller gets a fresh definition. Marker, head, revision and receipt checks still
read disk on every access; the memo grants no coverage or run permission.

In the bounded public-API comparison, the same two saved flows at real block
792436 produced identical recipe JSON, semantic identities, revisions and all
3,034 output rows. Initial execution was 8.431 s in R12 and 2.328 s in R13;
reuse was 4.365 s and 1.438 s, and restart reuse 3.080 s and 1.215 s. Source reads
were 1/0/0 in both versions and the copied native seed stayed unchanged. These
are observed timings under shared host load, not guaranteed throughput.

The R13 browser check validates all 47 graph families and commits the
edited block-one counts shown below. Its compiled Bitmap API also preserves the
exact current and frozen profile identities. Detailed follow-up receipts and
the remaining complete-prefix/performance limits are in the ledger.

A separate R12 experiment built a real genesis–200 prefix for Raw, Transaction
Locator, IO Links, Coin and Sat. Independent public queries match 206 transaction
locators, 204 live coins, five spends and ten FIFO Sat examples; reuse after
restart reads zero blocks. Storage remains slow: the interrupted/resumed run's
final locator flush took 113.938 seconds. This is a bounded correctness result,
not full-chain performance acceptance. The configured Core inventory is missing
709,623 selected bodies through the known positive Parcel child. Other inspected
fixtures and caches do not supply its complete prerequisite prefix; admission
stays refused.

## Trying a flow

1. Open the isolated preview URL recorded in the engine ledger and select Recipe.
2. Choose a New flow example or import its JSON. Use the existing maximize control
   to inspect instructions, expressions and their named connections.
3. Validate draft, then Save draft. Saving or inspecting starts no indexing.
4. Add the saved recipe as a timeline track, arm it, and use the reviewed Start.
   Review its source, range and required dependencies before starting.
5. Select the track and read its committed output at the requested block height.
   Ordered event recipes expose reviewed rebuild and retain their ordered-state
   controls. The Read button waits for the exact saved definition to load.

The block-one profile contains authentic mainnet genesis/block-one headers and
the real 215-byte block-one body. The input-state example changes its increment
from one to two, then commits `inputs = 2` and `witness_items = 0`. That is an
edited counting policy over one real input, not two inputs in the Bitcoin block.
The output-flow example retains two tables containing the real 5,000,000,000-sat
coinbase output. Empty Ord/Bitmap results at block one are covered-empty results,
not positive protocol evidence.

## Verification and limits

The broad Go regression plus corrective focused runs have 1,974 passing named
checks, 28 skips and no remaining failure in that combined receipt. It is not a
fresh whole-package rerun after every correction. The final correction also passed 136 named checks (35 top-level tests), plus
the explicit maximum-domain run with nine boundary subcases. These focused
checks are recorded separately rather than added to overlapping broad counts.

R12 native executable checks processed authentic blocks 792435–792442 with one
shared owned source verification per block and zero host inventory extractions.
Both native checkpoints reached 792442; repeated ranges read no source blocks.
The first block yielded 877 inscription occurrences and one District winner plus
one candidate. These are first-block counts, not eight-block totals.

R10's larger custom cohort exposed a sparse inventory diagnostic row-key defect.
The corrected R12 recipe persists and reopens 877 reveals plus 4,016 diagnostics
at block 792435. The generic writer remains strict. The native converter checks
the added ordinal before preserving frozen native bytes; updated v4 bindings
reject the earlier preview's receipt/profile identity without rewriting it.

The preserved R12 portable smoke passed all eleven execution, reuse and process-restart
groups: 26 recipes saved, 23 executable in the block-one fixture, and three full
v4 Parcel definitions explicitly admission-only there. The native API checks
passed with the exact current and frozen profile identities. All nine custom
flows completed blocks 792435–792442; metadata, inventory and properties also
completed block 908657. Reused ranges required no source reads. At 908657 there
are 56 metadata and 56 property rows. Range-end snapshots are not whole-range
counts, and District table entries are not all winner records.

Headless browser checks cover graph edits, save/import/export and exact stored
JSON, reviewed execution, committed output, all 47 native/core/protocol graph
families, and reconstruction of Coin/Sat native output declarations. The saved
output-loading race and ordered event-source controls are fixed. A visible Chrome
query after reopening R12 confirmed the same committed block-one input state and
its rebuild control. That visible check did not author or execute another flow.
The preview tab is left open for review.

The fourteen-flow smoke execution took 81.375 seconds; reuse took 28.703 seconds
and its post-restart reuse took 31.187 seconds. The nine-flow eight-block cohort
took 249.531 seconds and reuse 45 seconds under this concurrent local workload.
These are observed correctness-run timings, not quiet benchmarks or full-chain
throughput claims. Prior timeout/schema harness failures and the actual R10
inventory failure remain recorded; final tests were not substituted for them.

Authentic bounded Parcel parent proofs use eleven owned raw blocks and checked
selected-header anchors. Negative-authority/key-rotation fixtures have their
explicit controlled role. A sparse gap is never proof of no spend. The portable
mainnet sample lacks the complete prerequisite prefix for a positive native
validated Parcel run, and the planner refuses that run. Full-chain throughput,
complete-prefix production acceptance and maximum physical-I/O performance are
not established by these bounded checks. Streaming resource charges are not a
claim of a Go heap or RSS cap.

No installed profile, old preview, release, Render deployment or main branch was
replaced. Updates are disabled in the portable build. The final package manifest
records each payload hash; the ledger records executable and archive identity.

See the [acceptance audit](080-ACCEPTANCE-AUDIT.md),
[engine ledger](080-ENGINE-LEDGER.md),
[family parity matrix](080-PARITY-MATRIX.md),
[graph contract](080-FLOW-PROGRAM.md),
[protocol evidence](080-PROTOCOL-FLOWS.md), and
[operation transparency](080-OPERATION-TRANSPARENCY.md).
