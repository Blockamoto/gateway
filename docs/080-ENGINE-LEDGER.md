# Gateway 0.8.0 engine ledger

Last updated: 2026-11-05. Baseline: 0.7.9 `76cc8d5efa3c3d75a1531774fc2af1dff44dba51`; the 0.8.0 branch starts there. This is a development and evidence ledger, not release acceptance. Dated entries retain their historical boundaries; the current implementation summary and latest receipt supersede earlier preview status.

## Current implementation boundary

Checked graph authoring lives in the existing top-left Recipe pane and uses
existing maximize. Version 1 covers locator/output projections. Version 2 exposes
general control, expressions, tables and exact input declarations, with lossless
adoption of all 27 native and three new core recipes. A new Bitcoin-only input/
witness source and script/list/byte primitives support actual sparse and state
programs. Existing reveal/FIFO parser sources remain for compatibility. New ordinary Ord
and Bitmap compositions now run from Bitcoin bytes with bounded real parity;
decoded metadata/properties now have ordinary graph implementations; native
compatibility providers remain explicit. Active complete native Ord inventory
and Standard District execution now use pinned streaming-v2 Bitcoin-byte graphs.
Exact physical/receipt comparisons and individual plus combined native admission
limits pass; old native identities and checkpoint definitions remain unchanged.
Private source projection preserves exact outputs and reduces measured allocation.
Current parent relationship and detached replay use pinned ordinary declaration,
placement, fee-origin and replay compositions with a separate v4 Parcel identity
and receipt namespace. Frozen v3 readers and generations remain separate.
Focused parent, native Parcel and lifecycle checks pass. The combined broad Go
snapshot and corrective focused runs record 1,974 named passes and 28 skips, with no
remaining failure among those latest outcomes; it is not a fresh full-package
rerun of R14. Corrected R12 executable evidence covers native eight-block
execution, saved protocol cohorts and reuse/restart, and rechecks the corrected
saved-definition and inventory row-key paths. R13 adds compiled optional-ID recovery and
bounded recipe-readiness measurements. R14 is the current executable: its
changed-path checks cover bounded parallel locator persistence, exact serial
bytes, failure/cancellation joins and retry. Historical failures and the distinct
test/build boundaries remain recorded below; graph admission alone is not native
execution parity. Current evidence is summarized in `080-PREVIEW-VALIDATION.md`
and the family-by-family matrix.

Enabled native derivations now execute actual compositional JSON through the common compiler/interpreter: headers and Raw bodies; TX locators; Lean/Full inscriptions and independently retained conventional IDs; retained output values/scripts; complete TXIO links; Coin state; current/historical addresses; Sat FIFO/history; Standard Districts; and validated replay Parcels. Compact fee derivation and explicit Core fee prefix compositions are integrated in the current increment. Physical codecs, native rule identities, old readers and release gates remain distinct. The current family-by-family evidence and limitations are in `080-PARITY-MATRIX.md`; dated sections below record earlier boundaries and are not the current implementation inventory.

Saved/custom recipes use independent sparse rows, ordered typed COW tables, Coin/Sat state or exact Coin checkpoint projections. The guided editor and raw JSON round-trip actual documents, typed expressions, byte/list/range primitives, table declarations and exact read-only inputs. Incoming sources include same-block scalar exports, Coin deltas, typed checkpoints and authenticated point facts; used facts and required proof blobs are retained with the child. UI hierarchy is independent of execution dependencies. Review, arming and navigation do not start producers.

Source acquisition, integrity, selected-chain publication fences and native storage/recovery retain their existing authority boundaries. Bitcoin header/body verification is not complete script/UTXO consensus validation. Authentic bounded parent-relationship proofs and controlled native policy/physical fixtures have separate roles; positive production native Parcel coverage with its complete prerequisite prefix remains unproven. Bounded parity and lifecycle checks do not establish full-chain throughput. R14's three matched early-prefix pairs preserve all locator bytes and show a modest median flush reduction, without a demonstrated end-to-end speedup. Detailed semantic pins, physical comparisons, allocation costs and known limits accompany each family document.

The current R14 previews use separate isolated profiles:

- Offline block-one authoring preview:
  <http://127.0.0.1:57812/?resolve=indexes.gateway>. The R14 browser receipt
  covers 47 graph families, save/export/import, reviewed Start and the committed
  edited counts `inputs = 2`, `witness_items = 0` from one authentic Bitcoin
  input. Compiled Bitmap API checks verify current/frozen identities and
  admission boundaries. Block-one empty protocol results are not positive
  Parcel evidence.
- Bitcoin-peer preview: <http://127.0.0.1:55693/?resolve=indexes.gateway>
  (PID 21308 at verification). Gateway checked 5,129 newly acquired headers
  beyond the copied baseline, reaching selected height 974608, and fetched one
  explicitly requested 1,617,617-byte body from a Bitcoin peer. Header, Merkle
  and witness checks passed. Networking remains enabled; header synchronization
  is now paused, so this is a checked snapshot rather than a continuously fresh
  tip. No derived run is configured, no derived heads exist and no Raw store was
  created. The exact settings, bounded acquisition and proof scope are recorded
  in `build/flow-native-v4-r14-live-preview/live-verification.json`.

The plain-English guide is `080-FLOW-HANDOFF.md`; exact artifacts and receipts
are in `080-PREVIEW-VALIDATION.md` and the latest entries below. Earlier R8/R12
visible Chrome evidence, headless authoring/download checks and later R14
browser results retain their separate attribution. Original previews and
profiles remain preserved. No release is published, and the separate 0.8.1
module/interface work remains deferred.

## Repository brief

Gateway is an existing Go application with a local HTTP management interface and an embedded HTML/JavaScript explorer and indexing timeline. It obtains Bitcoin headers and bodies from available sources, verifies source identity and commitments, and writes selected indexes to profile-local stores. The selected header chain and body verification are not full Bitcoin script/UTXO consensus validation. Blocators are primary positional identifiers; transaction hashes and conventional inscription IDs are translations backed by evidence. `BUILDING.md` describes the offline Go build (`GO111MODULE=off`), including its locally vendored Brotli decoder, checks and packaging. Use an isolated data directory and preview; never point development runs at installed user data.

Key starting points: `index_catalog.go` (definitions, identity and planning), `release_availability.go` and `bitmap_capabilities.go` (availability), `index_run*.go` (admission, coordination and lifecycle), `index_ingestion_capabilities.go` (incidental writes), `index_layers.go` and `index_*storage*.go` (coverage and persistence), `ui/shell/index-timeline.js` and `index-workspace.js` (workspace), `docs/INDEXING.md` and `docs/RELEASE-NOTES-v0.7.9.md` (behavior). The archived 0.8 experiment is separate and read-only evidence; its fixed handlers and limited constructor are not the release scope.

## 0.7.9 inventory and parity matrix

Status below refers to baseline execution policy, not whether the user has armed a track or saved data. Sources and dependencies summarize operative behavior, not a proposed JSON grammar. Every enabled row and retained layer needs an executable recipe in the common engine, guided reconstruction, and differential tests. Baseline parity remains **unproven** until those tests pass. The distinction between source evidence, a display group, a true dependency, and independent coverage must survive migration.

| Track / identity | Baseline status and coverage | Source, outputs, constraints and parity obligations |
| --- | --- | --- |
| `headers` | Enabled chain authority; continuous validated header history | Selected chain and proof-of-work context; not block-body possession or full consensus. Preserve header retention, synchronization, chain identity and reorg behavior. |
| `blocks` / Raw | Enabled sparse source and separately armed raw-body retention | Verified block bytes and compact metadata; Raw Off permits temporary processing, On retains verified bodies. Existing legacy raw locators remain readable; new Raw alone does not create a full txid lookup. Physical body coverage, provider availability and processing progress are distinct. |
| `tx-locator` | Enabled sparse, arbitrary start | Complete ordered transaction positions per covered block; txid to blocator translation. Keep independent opt-in and coverage, verified membership and legacy lookup behavior. |
| `inscriptions` | Enabled sparse Lean/Full; effective new mainnet scan origin 767430 even though historical definition identity says zero | Ordered witness envelopes, positional occurrences and block counts; Full retains reveal contents; optional related conventional-ID locators can be built or enriched independently. Empty scans count. Neither mode alone proves global numbering, ownership or parent provenance. |
| `txo-spender` / `txio-links` | Enabled sparse positive relationships | Input-to-creation-output and output-to-spender positional links; unresolved predecessor translations remain unknown, not unspent proof. Independent authenticated link coverage; source evidence and translation bridge remain separate. |
| `txio-values`, `txio-scripts` | Enabled optional independent historical layers | Exact creation values and scripts from shared output facts, with independent coverage, enrichment and retention. These optional histories do not imply links or complete UTXO membership; required UTXO/Sat facts survive their removal. |
| `utxo-state` | Enabled ordered state from genesis or exact compatible checkpoint | Consume inputs/create outputs in transaction order; current live set, amount/script, creation positions, outpoint translation and atomic state/undo. Preserve 288 reversible transitions; deeper reorg requires explicit reviewed rebuild with old data retained. Header anchored, not full consensus. |
| `address-state` | Enabled snapshot projection | Depends on matching complete `utxo-state` checkpoint; supported payment-address and exact P2PK destination reverse map. Bind UTXO commitment and snapshot; stale/missing cannot become a zero balance. No implicit UTXO build. |
| `address-history` | Enabled sparse independent history | Supported output destinations, retained shared facts and anchored empty scans; keep P2PK-aware coverage, revision-bound queries/pagination and reorg exclusion. Historical received totals do not establish a current balance. |
| `sat-state` / Sats | Enabled ordered genesis state | Issuance, input FIFO, output allocation and coinbase subsidy/fees; explicit lost, unspendable and BIP30 behavior. Current location binds checkpoint; 12/144-height savepoint policy and selected-chain recovery remain distinct from UTXO undo. |
| `txio-sat-ranges` | Enabled optional Sats historical retention | Historical output ranges during ordered Sats processing, off by default; independent from Raw and current Sat state, and selected ranges do not imply full block coverage. |
| `bitmap-districts-standard-v1` | Enabled ordered origin 792435 / compatible checkpoint | Pinned published Standard V1 profile, authenticated complete reveal order, MIME/grammar/target checks, first eligible winner and retained candidates. No ownership or global numbering implied; source evidence may be shared without retained Inscriptions. |
| `bitmap-parcels-standard-v1-replay` | Enabled coordinated validated track | Bound exact Standard District profile and same-height evaluation. A configured Raw, TX Locator or IO Links proof route supplies verified parent provenance and target transaction count; missing proof stays pending and earlier unresolved candidates prevent premature winners. Commit validated coverage only, preserve route-specific audit/recovery, Live and finite Out. No per-run validation quota. |

Additional catalog identities are preserved, not silently enabled or treated as equivalent:

- `bitmap-parcels-standard-v1`: older saved Standard Parcel data is readable, but new execution is disabled in favor of replay identity.
- `bitmap-districts`, `bitmap-parcels`, `bitmap-chain`: legacy development profiles and saved evidence; current release gating prevents new execution. `bitmap` and `bitmap-compatibility` are earlier locked identities. Do not rewrite their semantics.
- `bitmap-districts-canonical`, `bitmap-parcels-canonical`, `bitmap-districts-canonical-v2`, `bitmap-parcels-canonical-v2`: previous fixed generations, retained for inspection; not the current execution identities. Custom profile and comparison execution is gated.
- `bitmap-district-chain-dev-v1`, `bitmap-parcel-chain-dev-v1`: draft chain execution disabled; saved evidence remains inspectable. `satline` tracing is disabled, with saved trace data retained. Gateway peerhood is gated and is not an index to enable as a side effect.

Relevant implementation details can exceed this summary; the catalog, route admission and tests are authoritative when a conflict occurs. In particular, enabled availability is distinct from nonempty user coverage, UI grouping, `Buildable` in a historical definition, and incidental browse permission. Baseline has separate storage/checkpoint generations and private evidence; compatibility cannot be inferred from similar labels or hashes.

## Milestones and evidence

All milestones are open until actual code and checks establish them. A milestone may be developed in parallel, but downstream acceptance cannot be claimed from a schema or fixture-only prototype.

1. **Contract and inventory:** reconcile this matrix with code and private bindx draft; settle typed sources, expressions, joins, ordered state, output tables, dependencies, coverage and evidence. Establish a versioned executable JSON contract and semantic identity independent of display ID; add actionable validation errors.
2. **Vertical authoring path:** one shared typed model for guided controls and raw JSON import/edit/export; create a category or child without an implied execution dependency, author a custom recipe, run it on verified evidence, and query saved rows. Include inscription metadata, metaprotocol, properties/traits and metadata key/value filters, and a dependency-backed child.
3. **Complete baseline conversion:** express every enabled index and retained layer in real compositions interpreted by the engine. Use reusable typed domain primitives with explicit state, inputs, filters and outputs; do not dispatch an entire legacy index by recipe ID or disguised whole-index opcode. Show built-in recipes in settings. Validate same-source differential results against 0.7.9 including optional modes and independent layer coverage.
4. **Scheduler, evidence and storage integration:** share acquisition/decoding while preserving independent committed frontiers and backpressure. Test sparse gaps, empty outcomes, pre-origin fences, explicit prefix/checkpoint requirements, dependency backfill, durable atomic completion, restart, pause/stop, Live, finite Out, lineage/reorg recovery, audit reuse and cancellation. Parcel tests must cover validated winner ordering and unavailable proofs.
5. **Compatibility and integrated preview:** either prove saved formats/identities/checkpoints compatible or present an explicit non-destructive migration/rebuild boundary. Exercise ordinary authoring, import/export, queries and existing navigation visibly in Chrome. Run appropriate native and browser suites and the established build/audit process with a disposable profile; record source revision, commands, artifacts and limitations. Do not publish a release or modify main, 0.7.9, Render or installed user data.

Validation must include synthetic adversarial cases and bounded authenticated real Bitcoin/Ord fixtures with their precise coverage disclosed. The preserved experiment's 32-block District comparison is useful but not 0.7.9 parity; its inscription sample contains no nonempty metadata/metaprotocol/parent tags. New meaningful vectors are needed. No untested milestone is complete merely because its schema validates.

## Decisions, defaults and open questions

- **Usage guard (lifted):** the human explicitly instructed “Continue until the working preview is ready” on 2026-10-30. This overrides the prior 70%-used weekly pause guard. Continue the complete accepted scope without another go-ahead question; use the remaining account budget efficiently and keep tested progress synced. The earlier 50%-used one-time pause also remains lifted.
- **Scope (decided):** all enabled 0.7.9 behavior above is required, plus user-authored custom indexes. Built-ins and custom definitions share the actual executor. Maintain existing explorer/timeline UX; avoid broad restyling.
- **Representation (default):** keep definition, run state and presentation separate. A recipe ID and title identify an instance for users, but do not change execution meaning; predicate or other semantic changes change results and semantic identity. Define canonical encoding and versioned behavior before sharing checkpoints.
- **Dependencies (decided):** a visual parent/category is only layout. Explicit execution dependencies describe exported inputs, coverage, provenance and lineage. An unavailable dependency cannot be inferred from a display relationship or silently built.
- **Evidence and coverage (decided):** unknown, unavailable, absent, invalid and verified empty are distinct. Sparse receipts cannot fill gaps; stateful first publication needs genesis or a compatible authenticated predecessor. No writes before an operation's origin. Keep evidence/consent/selected-chain fences at publication and revalidate on reorg.
- **Persistence (open):** exact adapter strategy and compatible reuse of each existing generation remain to be demonstrated. Default to retaining old data and requiring a clearly described rebuild if equivalence cannot be proven; no silent reinterpretation or destructive migration.
- **CBOR (default pending implementation profile):** preserve raw field bytes and typed values; metadata tag 5 chunks concatenate before decoding and can contain arbitrary CBOR. Define and test traversal, scalar conversion, duplicate keys, tags, numeric bounds, invalid and incomplete values without conflating unknown with non-match. RFC 8949 permits indefinite-length forms and non-preferred encodings in general; Ord properties are a more restricted profile. Reference [RFC 8949](https://www.rfc-editor.org/rfc/rfc8949.html) and [Ord metadata](https://docs.ordinals.com/inscriptions/metadata.html).
- **Ord properties (default):** treat tag 17 properties and tag 19 encoding separately from arbitrary metadata conventions; concatenate properties chunks, follow pinned Ord rules for definite CBOR, structured attributes and optional Brotli bounds. See [properties](https://docs.ordinals.com/inscriptions/properties.html) and [pinned Ord implementation](https://github.com/ordinals/ord/blob/b7ccfcf6e1b4f47cb578cb43997c37a4f9f16414/src/properties.rs). Decide supported paths, value types and error presentation in the constructor; do not silently drop unsupported values.
- **Parent evidence (decided):** a declared parent or display hierarchy is not proof of an Ord child. Validate provenance from required authenticated source and state; keep unresolved proofs pending. [Ord provenance](https://docs.ordinals.com/inscriptions/provenance.html).
- **Resources and verification (default):** retain existing proof checks and use explicit bounded memory/cancellation without arbitrary result quotas. Reuse a previously authenticated unchanged prefix when extending it; recheck changed source and dependency lineage. The [BIP 141 witness commitment](https://github.com/bitcoin/bips/blob/master/bip-0141.mediawiki#commitment-structure) is distinct from a transaction Merkle root and selected-chain authority.
- **UI and run intent (decided):** configuration, navigation and hover do not start historical work or alter run bounds. Arming controls permitted incidental sparse capture; Start admits a run. Apply monotonic revisions so stale asynchronous responses do not override later user intent.
- **Open implementation choices:** operator catalogue and evidence profiles, generic durable row/query representation, efficient state and prefix validation, exact legacy migration paths, real metadata/properties fixture provenance, and full baseline differential coverage need design and measurement as work proceeds. Record changes to these defaults and unresolved blockers here rather than silently narrowing scope.

### Presentation hierarchy: current boundary

The existing profile-owned `timeline-layout.json` is the single owner of both built-in track order and the new display-only hierarchy. A hierarchy node can be a category or a track, and either can be the visual parent of another node; a track stores a display reference, including an unknown or legacy reference. These relationships never create execution dependencies, enable a recipe, arm a consumer, or alter jobs. `GET /api/v1/index/layout/hierarchy` is read-only; a `POST` requires the exact current layout revision and replaces the hierarchy deliberately while preserving the stored built-in order and unknown saved identities. Existing reorder writes preserve the hierarchy. Concurrent stale hierarchy writes fail rather than replacing newer layout changes.

Reading an existing schema-1 or schema-2 layout leaves its bytes unchanged. The first explicit hierarchy save writes schema 3 to the same file, preserving its existing order and data. **The 0.7.9 layout reader cannot read a modified schema-3 layout**; use a separate profile for 0.7.9 or retain a copy of the former layout before explicitly saving a hierarchy. This is a layout compatibility boundary, not an index data migration. No navigation or hover performs that hierarchy save. The timeline now renders nested display-reference rows and lets the user explicitly add categories and track references. Known unlocked references draw their existing coverage on the shared ruler; unavailable references remain labelled placeholders. Built-in lanes retain their existing order. These display references do not themselves execute recipes; a complete hierarchy editor and executable custom lanes remain open. The creation control shows the schema-3 downgrade boundary, and display placement stays independent of dependency/admission state.

### UTXO and Current Addresses: planned state primitives

UTXO processing needs ordered keyed state with read-after-write behavior within a block and a first-write before image for every touched key. Its exported input is an authenticated complete UTXO snapshot plus net before/after deltas bound to the exact source commitment; amounts and exact scripts remain mandatory shared facts. Current Addresses projects that snapshot and its deltas without implicitly starting a UTXO build. A missing or stale projection cannot imply a zero balance, and unsupported destination totals must be retained separately. Preserve historical BIP30 destruction handling, the 288-transition recovery window, and an explicit rebuild boundary beyond available undo. These are design requirements, not completed recipe parity.

**Physical adapter decision:** reuse the existing UTXO COW/fact/journal/atomic-head machinery behind generic ordered operations. A new page-pack or staged-store format is not a release requirement. Keep large historical scripts in authenticated mandatory facts and stage model mutations in program order; avoid duplicating the physical undo batch in memory. `080-UTXO-ADAPTER-DECISIONS.md` records the native integration and measured adapter choice. Public custom ordered execution remains in progress.

**Final handoff requirement:** deliver a plain-English debrief with the completed preview, including changes and reasons, decisions/tradeoffs and storage paths actually shipped, recipe/GUI usage, guided recreation, built-in parity and migration status, test/performance evidence and limits, preview/start instructions, defaults and any genuine unanswered questions. Experimental options are implementation decisions; the user need not select them. This document is not that final acceptance handoff.

### Independent transaction recipe increment

The ordinary coordinator accepts reviewed independent `bitcoin.transaction` recipes for finite and Live runs. A private per-block transaction snapshot copies ordered IDs only after checking the authenticated raw-header Merkle root and parser receipt transaction count; multiple recipe tracks reuse it without another block decode when the private parser receipt is present. Legacy decoded views without that receipt must be reconstructed and verified. Outputs use the generic block-scoped recipe store and selected-header query fence. Filtered blocks produce explicit empty outcomes. This does not migrate compact TX ID Locators, its native reverse lookup, historical stores, or complete native locator migration.

The source profile is `gateway-recipe-transaction-merkle-v2`; earlier experimental `gateway-recipe-transaction-verified-v1` receipts are preserved but incompatible and require an explicitly reviewed new generation. Existing reveal semantic fingerprints are unchanged. Focused coordinator coverage includes finite mixed reveal/transaction runs, empty output, extraction-failure isolation, Live extension and selected-chain reorg, pause/restart with pinned revision, and output query. The 0.7.9 differential fixture covers genesis, block 1, synthetic positions and, with the optional local raw fixture and generated oracle, the 3,113 transactions of block 908657. These checks do not establish native storage or reverse-query parity.

### Narrow sparse dependency increment

Reviewed sparse `bitcoin.reveal` and `bitcoin.transaction` recipes may declare the supported same-block exported-row lookup. Admission checks the historical dependency graph and its saved revisions; selected parents are dispatched before their children. Missing saved coverage is unknown and waits, with no implicit parent job. A selected revision with the same instance and full semantic fingerprint can supply the shared generation even if a name-only edit changed its revision; the pinned historical definition must still exist. A different fingerprint cannot substitute. Same-block cross-source lookups are supported when export contracts match. Other dependency forms remain unavailable.

Focused tests exercise public planning and Start, reverse-order selected parents, saved-only parents, missing coverage and backfill, historical pause/reload/resume, a registry change at the final locked admission check, mixed transaction runs, and Live selected-local-header replacement. The latter is a local synthetic reorg test, not external Core authority or full consensus validation. This slice is not evidence that all built-ins, stateful dependencies, arbitrary joins or full-release acceptance are complete.

Transaction dependency validation also includes a nonempty public transaction-only run, saved-parent reuse, real block 792435 lookups in both source directions, and stale-parent rejection. The combined targeted lifecycle suite passed in 168.343 seconds after this extension. Guided drafts now select either source and use its field catalogue; metadata and trait filters require reveals.

### Native locator and interpreter row sink

The native TX ID Locators paths execute `recipes/builtins/tx-locator.json` in the common interpreter. The compact physical adapter validates and encodes the resulting rows. The original derivation exists only as a test oracle. Frozen v1/v2 rule identities are explicitly bound to the compiled semantic fingerprint; an unversioned JSON or interpreter-profile change cannot reuse their native generations. Settings exposes the executable document and can create a separate guided copy without a write or run. See `080-NATIVE-LOCATOR.md` for exact authority, compatibility and performance boundaries. Custom compact-backend selection and general reverse-query integration remain open.

A reusable row-proposal sink removes the block-wide row map and repeated JSON encoding for transaction adapters. It retains event atomicity, late filters, export type checks, duplicate detection, exact byte accounting, completeness and cancellation. The combined recipe/saved-recipe/coordinator/timeline/native-locator/store/integration suite, including the optional verified block 908657 fixture, passed in 504.359 seconds after the change. Native locator, recovery and timeline checks also passed separately in 117.805 seconds. Browser-side editor and workspace tests passed. These results cover this increment, not the whole release.

### Historical dependency pagination still open

Per-block output tokens bind immutable unit bytes and recheck their complete same-height lineage; unrelated appends do not change that unit identity. Coordinator dependency coverage retains current ancestor-head vectors for its run/admission fence. A separate historical range endpoint now pins existing immutable published heads and compares only the requested receipt intervals, with a digest of the exact selected header interval. It survives unrelated Live append while rejecting changes to prior-page ancestors or headers. General custom row-range export, its UI and bulk validation remain unfinished acceptance work; see `080-HISTORICAL-RANGES.md`.

### Native UTXO composition

Ordinary UTXO `ApplyBlock` executes `recipes/builtins/utxo-state.json`
through the common ordered interpreter. Its typed state interface also has a
JSON adapter for the existing generic state transactions. The native adapter
performs individual keyed coin mutations and checks logical counters against
derived physical counters; it does not execute a whole index operation. The
old loop is test-only. Physical checkpoint, fact, pin, undo and recovery formats
are preserved, and an explicit semantic-equivalence guard binds the actual
program and profiles to schema 2 before any native read/write.

The native path streams complete admitted blocks without the experimental
50,000-event/global-work quota. Scripts remain in authenticated shared facts.
Failed programs, cancellation and interruptions before the head leave the old
checkpoint intact. Differential vectors cover exact checkpoints and journals,
intra-block spends, money rejection, restart/reorg, real genesis/block 1, both
BIP30 exceptions, partially spent originals, invalid replacements and undo.
Historical-height substitutions are synthetic state vectors, not chain replay.

The native UTXO, address, coordinator, generic ordered/state/resume suite passed
in 133.875 seconds after switching `ApplyBlock`. Editor and workspace JavaScript
checks passed. The actual program appears read-only in Settings; custom ordered
document/registry/GUI execution and namespaced fact ownership remain open.
The typed adapter cut a 2,048-output synthetic fixture's allocations from about
97 MB to 42 MB; measured apply times were approximately 1.065 s and 0.950 s in
separate noisy paired runs. Native baseline was approximately 0.84–0.88 s and
11 MB. See the adapter decisions document for commands, exact counts and limits.
This is one native conversion, not full 0.8.0 acceptance.

### Native inscription retention compositions

Lean positions, Full source records and browse conventional-ID projection now
execute actual JSON recipes through the sparse interpreter and streamed row
sink. Settings exposes all three documents separately, preserves the selected
document during observation, and can copy each into a separate custom draft.
Lean and Full survive guided-editor round trips. Custom Full output serializes
the exact source occurrence, while individual source fields remain available
for filters. Additive reveal fields bind a profile only when used, preserving
previous recipe identities and the native locator fingerprint.

Native v1/v2 generations have an explicit semantic-equivalence mapping for the
three-program bundle. Differential fixtures match exact native payloads for
empty genesis, synthetic multi-envelope reveals and real blocks 792435/908657.
The original retained projection is test-only. The internal inscription-locator
hash now excludes inherited executable display metadata, preserving the
pre-display definition rule. Legacy explicit numbering conversion remains open;
the subsequent retained-ID increment below covers retroactive sparse locators.

The broad recipe/saved-recipe/sparse/positional/inscription suite, including the
optional pinned metadata fixture, passed in 188.404 seconds after routing native
retention through JSON. Subsequent admission-reuse, catalog variants, native
identity, source/sink rejection and durable Full-record checks passed with
dependency/sparse lifecycle checks in 72.358 seconds. Editor/workspace checks
also passed. See `080-NATIVE-INSCRIPTIONS.md` for source
authority, physical compatibility, authoring and engineering bounds. Large
generic Full records still face the experimental 16 MiB durable-unit bound;
that remains open release work, not an accepted scope reduction.

### Saved inscription IDs and explicit table distinctness

The retroactive saved-inscription locator now executes
`inscriptions-saved-conventional-ids.json`. Its source adapter retains the old
saved-checkpoint/record-commitment checks, Full-without-fetch behavior, verified
block requirement for nonempty Lean data and explicit empty outcomes. Every
saved position becomes an admitted logical event. The interpreter's declared
`on_conflict: identical` table operation retains a transaction row once and
rejects different values at the same key. Deduplication is no longer hidden in
the source/physical derivation loop. The old projection is a test-only oracle.

Identical means exact deterministic encoded row bytes. Default tables continue
rejecting duplicates, with unchanged hashes. New policy semantics have their
own profile, participate in immutable recipe identity, validate duplicate export
types and preserve late-filter event atomicity. A shared row stream applies
the operation to both reveal and transaction sources with exact unique-byte
accounting. Comparison buffers are owned independently of the sink. The guided
editor exposes the policy, and Settings includes the saved projection document.
Native current/legacy locator generations have an explicit program/source
equivalence map. Arbitrary custom native-source imports and compact-backend
selection remain open release work.

Focused parity/identity/sparse/catalogue checks passed in 14.422 seconds; the
broader recipe/saved/sparse/positional/coordinator-recipe set passed in 163.427
seconds after the generic table operation. Final duplicate-export, real saved
source, custom durable row and four-variant presentation checks passed in
14.957 seconds. Guided-editor/workspace checks and the production build passed.

### Complete ordered documents and isolated native-format generations

The complete UTXO document now compiles through the common registry/compiler;
native AST identity/checkpoints remain compatible. Exact structural JSON field
spelling is enforced while literal object keys retain their spelling. Ordered
capabilities expose the actual typed events, functions and instructions.

Private custom generations reuse native COW/facts/first-before undo with explicit
origin/definition ownership and an authority-first CAS. The private consumer
binds selected headers, the admitted run and exact revision through publication,
supports restart/finite scope and authenticated local reorg recovery, and
rejects stale work. A cohort shares one owned raw-verified ordered source;
its extra authentication decode is counted rather than hidden.

State queries page committed coins/counts without materializing the full tree.
An immutable historical checkpoint token survives unrelated appends within the
retained recovery window, while changed selected ancestors reject continuation.
The output UI supports either sparse offsets or ordered physical cursors.

Public ordered execution remains gated pending scheduler/rebuild/maintenance
and guided-authoring integration. Other built-ins, generic ordered contracts,
large sparse persistence and full historical DAG ranges remain open. This is
an intermediate engine increment, not the requested finished preview.
See `080-ORDERED-PUBLIC-INTEGRATION.md` for implementation and test evidence.

### Public ordered Coin/count lifecycle and guided program editor

The first ordered physical contract now uses public recipe save/resolve, explicit
arm and reviewed Start, finite/Live coordination, prefix checks, reorg recovery,
pause/process restart, historical queries and staged rebuild. Pure planning
blocks missing lead-in without writing or fetching a prefix. Rebuild review
binds current metadata and archives the complete prior generation with a
durable per-job intent; retry/resume retains the replacement's progress.

Maintenance reuses native COW/undo retention and fact sweeping at completion and
Live committed boundaries, with private generation ownership and without native
UTXO mutexes. Current/recovery facts survive undo, old unowned facts can expire,
and native-root facts/archived generations remain independent. The mixed run
exposed a prepared fact-cache assumption; its key now binds the physical owner,
and private generations avoid retaining per-track maps in that shared cache.

The guided ordered editor represents the actual complete UTXO program, supports
nested instructions and typed expressions, preserves exact uint strings and
refuses unsupported forms without rewriting raw text. Copying/viewing starts no
work; Apply precedes validation/save. Saved recipe tracks can stage/clear a
rebuild for the next reviewed Start. Existing flat sparse controls remain.

Focused public coordinator tests passed in 13.753 seconds after the ownership
fix, alongside earlier private lifecycle/GC/rebuild checks. All four recipe
editor/tracks/workspace JavaScript checks passed. The broad recipe/saved-recipe/UTXO/address/run regression passed in
499.889 seconds, including the pinned metadata fixture and stale rebuild review.
The production build passed. No finished preview is served; wider state contracts, remaining built-ins and acceptance are open.

### Immutable historical receipt ranges

A separate read-only range-coverage endpoint now pins existing immutable
published receipt heads for the root and every ancestor. Stateless continuation
checks the complete requested receipt interval against current trees, including
prior-page ancestors, and the exact selected local header byte interval.
Unrelated receipt/header appends beyond the range preserve the token. Boundary
leaf splits are compared by entries rather than raw page shape. Existing
coordinator current-head/admission fences remain intact. No snapshot files,
index job, hidden backfill or additional persistence backend is created.

The focused range/DAG/store coverage set passed in 16.188 seconds. The wider
DAG/lineage/dependency/store/coverage/output/coordinator/saved-recipe and ordered
public suite passed in 146.488 seconds after correcting a missed output-route
return. Synthetic warm header interval hashing measured 5.301 ms/0.8 MB and
257.534 ms/80 MB, using about 69.8 KB allocated per read. The production build
passed. Details and scope are in `080-HISTORICAL-RANGES.md`. General custom row
export, its GUI and bulk validation are still open; bulk export should reuse a
single checked immutable header fragment rather than hash a wide interval for
every small page. The requested complete preview is not yet served.

### Large sparse-output evidence and streaming primitives

A verified block-792435 transaction projection with a legal 16 KiB annotation
completed 3,139 rows / 52,463,224 canonical JSON bytes, then hit the provisional
16 MiB durable-unit cap. This confirms a real accepted custom-program output
case which must be supported before release. The opt-in boundary audit passed
in 4.921 seconds and currently records that rejection explicitly.

Private streaming JSON and external metadata-sort helpers now preserve legacy
bytes/order without a whole-row/block buffer. Sorting uses bounded batches,
level compaction and bounded fan-in; long common keys compare in chunks. Tests
stream a row beyond 64 MiB, check exact JSON bytes and numbers, exercise long
keys/multiple merge levels, cancellation, malformed runs and cleanup. The
combined set passed in 4.492 seconds. Public persistence is still unchanged;
these primitives are not an integration milestone or a finished preview.

The chosen direction retains canonical JSON units and logical digests, existing
atomic receipt heads and native COW primitives. It does not require a new
persistent index format or the slow private staged/page-pack experiments. See
`080-SPARSE-STREAMING.md` for remaining source/consumer/lookup/query/export work.

### Public sparse row streaming

Independent and DAG sparse consumers now stage and sort owned rows, preserve
schema-1 canonical bytes/logical hashes and publish through the existing
coverage CAS and authority guard. Public custom execution no longer imposes
whole-event, block or durable-unit output quotas. Native compact sinks and
semantic mappings remain unchanged. Temporary native COW pages bound large
key sets; no new persistent format or experimental storage backend is used.

Coverage, lineage and reconciliation retain typed metadata; owned large-unit
views verify bytes, index row offsets and provide on-demand scalar exports.
Output pages retain exact unit tokens; very large rows and complete units can
be downloaded through saved-track links. Small historical output behavior is
preserved. Root payload copying and network output occur outside authority
locks, with an exact receipt/header/registry check before exposure.

The real 52,463,224-byte block-792435 projection now persists and reads with its
frozen old-format digest. Its optional stage/publish/verify audit measured
2.569 seconds and 465,715,832 cumulative allocated bytes (not peak memory).
A public >64-MiB genesis projection, dependent scalar lookup, downloads and
source-free prefix reuse passed in 46.16 seconds. The focused broader set
passed in 208.406 seconds; the complete recipe/saved-recipe/ordinal-tree/UTXO/run
regression passed in 787.730 seconds. The row-policy abstraction and focused
sparse suite passed in 121.637 seconds. The four
recipe/workspace JavaScript checks pass. Details and current I/O limits are in
`080-SPARSE-STREAMING.md`. Generic row-range export/GUI, maintenance, remaining
built-ins, wider ordered contracts and visible full-preview acceptance are
still open; no finished preview is claimed.

### Generic sparse range row export

Saved recipe tracks now offer a local JSONL download for inclusive From/To
heights and current or historical immutable identities. The file streams exact
committed rows, explicit evaluated-empty units and coalesced uncovered intervals;
no source fetch, run, backfill or secondary build occurs. Root/ancestor published
heads and one owned selected-header fragment are shared throughout the export.
A final full-interval header/graph/receipt check precedes any attachment headers.
Unrelated appends remain valid. Artifacts are request-owned temporary files with
SHA-256, exact extent and separate artifact/coverage completion metadata.

The initial focused export set passed in 43.953 seconds, including ancestor and
prior-header changes, missing history, cancellation, allowed outside append,
exact integers and corruption without an attachment. The public route/GUI and combined
export/large-output checks passed in 89.287 seconds; the four JavaScript checks
and final production build also passed. The wider recipe/saved-recipe/ordinal/
UTXO/run suite passed in 787.730 seconds before the export route was added. Remaining built-ins, wider
ordered contracts, maintenance and visible complete-preview acceptance remain
open. See `080-HISTORICAL-RANGES.md` for the artifact protocol and authority.

### Stateless typed output projections and native Address History

The typed event source now supports sparse `rows.json.v1` projections with an
arbitrary origin, existing spooled receipts and outgoing same-block exports.
It shares the raw-owned cohort source and does not borrow UTXO state. Guided
controls support output declarations, exports and typed event composition;
state reads/writes and incoming typed lookup expressions fail explicitly for
this contract. Focused public checks passed in 6.360 seconds, and the wider
ordered/admission/resolution/DAG/output/range set passed in 192.711 seconds.

Native Address History now selects destinations through actual current and
legacy-payment JSON documents in the same interpreter, using its existing
complete retained fact source. Its physical reverse rows, counters, COW roots,
coverage/pins and publication paths remain intact. Frozen semantic bundle
checks protect schema-1 native data. Exact small physical differentials,
reapplication, retained P2PK/payment rules and native mapping checks passed in
7.952 seconds. The broader address suite and real block-792435 fact/raw differentials passed
in 141.628 seconds; both legacy/current JSON compositions matched retained facts
and owned raw source. The production build and four JavaScript checks passed. See `080-NATIVE-ADDRESS-HISTORY.md`.
Current Addresses, broader ordered contracts and dependencies, other remaining
built-ins, maintenance and complete visible preview acceptance remain open.

Final checks for this increment: the broader address/real-reference suite
passed in 141.628 seconds; the ordered/native-UTXO/address-recipe regression
passed in 265.475 seconds. The real block-792435 retained-fact/public raw JSON
differential passed for both destination policies. A typed >16-MiB row with a
9,000-byte key passed staging, publication and lookup in 6.588 seconds, alongside
individual field/work-budget rejection. Complex fields stream separately and
repeated byte values share encoding. The final production build and four
JavaScript checks passed. This does not close Current Addresses, broader
ordered dependencies, remaining built-ins or visible full-preview acceptance.

### Native Current Addresses and private checkpoint dependency storage

Native full traversal, updates and recovery now execute actual current and
legacy-payment JSON in the common typed interpreter. Existing COW roots,
reverse rows, counters and publication paths retain their native layout and a
frozen equivalence bundle; the prior mutation loop is test-only. Settings
exposes both actual documents. The exact built-in UTXO recipe is declared as a
typed coins snapshot/delta dependency, rather than inferred from display order.

Read-only parent resolution also supports exact saved Coin generations without
creating or starting them. Private child ownership, immutable checkpoints,
receipt-head CAS, existing COW materialization and checked net-delta/undo paths
are implemented. Full traversal saves its exact dependency/cursor every 512
outputs. Child fact links survive source unlink. The combined native Current
Addresses, mapping, immutable dependency and private projection suite passed in
89.057 seconds, including durable cancel/restart and distinct JSON policies.

This remains an intermediate increment: custom copies validate but report
`source_scheduling_unavailable`. Their public consumer, query, guided controls,
rebuild and maintenance are still open, alongside the wider remaining built-ins
and full visible preview acceptance. See `080-NATIVE-CURRENT-ADDRESSES.md`.

The final catalogue/API/native identity checks passed in 11.475 seconds after
updating their expected source catalogue. A saved empty Coin dependency beside
nonempty native state passed in 6.812 seconds without substitution. The
production build and four recipe/workspace JavaScript checks passed.

### Private checkpoint query and owned COW maintenance

Checkpoint projection queries now have an internal read-only adapter with exact
revision/semantic/parent/checkpoint tokens, physical member paging, empty versus
unbuilt distinction and historical selected-header/source receipt checks. The
response explicitly reports that exclusions retain counters rather than rows.
Public routing and scheduling remain gated pending the remaining lifecycle/UI.

Each child owns copied native fact-pin COW branches as well as immutable fact
links. Incremental copy reuses unchanged branches and existing fact ownership;
initial/resumed work restores complete pins before publication. Independent COW
files keep the native collector's timestamp marks isolated. The private marker
profile advances to v2 and rejects an earlier internal binding for reviewed
rebuild, without changing native data or its frozen semantics.

Private maintenance now pins retained history and staged members, visits shared
COW pages once, uses the existing bounded page/fact collectors and expires only
unreachable snapshot metadata. Corruption defers fact sweep. Focused projection,
graph and mixed ordered/sparse DAG dispatch checks passed in 21.230 seconds;
maintenance/copy checks passed in 11.917 seconds. The dispatch change also fixes
independent ordered writers being rejected when a sparse DAG shares their run.
The broader dependency/DAG/lineage/ordered-public/projection regression passed
in 122.557 seconds and the production build passed. A final focused projection
and COW set passed in 14.578 seconds after adding owned-child-ancestor recovery
following source branch reclamation. Without a retained selected child ancestor
or required source transition, rebuild remains explicit. This does not complete
public checkpoint integration or the full preview.


### Public checkpoint projection lifecycle and guided source pinning

Current Addresses copies now use public `dependency.utxo` finite/Live execution,
true built-in/saved Coin checkpoint dependencies, arbitrary admitted snapshot
height, private COW/fact ownership, selected-source/header/revision/CAS fences,
state cursor query, maintenance and explicit child-only archived rebuild. The
consumer stays outside the body queue, waits on missing saved prefixes without
creating either generation and reuses complete inputs with producers Off.
A saved earlier child point can be read/reused without rewinding a later view;
unretained older views and expired source evidence require explicit review.

Start review now distinguishes built-in dependency identity from saved registry
identity. Checkpoint and ordered recipes share the existing archive/resume
implementation with unchanged ordered metadata wire bytes and a shared target
binding helper. Native Current Addresses keeps its frozen equivalence bundle,
physical data and lifecycle. The read-only catalogue supplies the actual native
Coin binding; guided controls represent both actual Current Addresses documents,
can pin a saved Coin parent, preserve raw unsupported forms and reject stale
asynchronous parent responses. Saved tracks distinguish state snapshots from
sparse row downloads and stage a child rebuild without requiring child genesis.

The public mixed selected-parent/saved-only/rebuild check passed in 12.320
seconds; the combined public Live/local-fork/pause/historical-restart checks
passed in 15.871 seconds. Shared rebuild/ordered-public checks passed in 21.488
seconds; dependency-only consumer checks passed in 7.190 seconds; planning and
catalogue checks passed in 5.821 seconds. Four JavaScript checks and the
production build passed. The broad recipe/saved-recipe/ordinal/UTXO/run/current-address regression
passed in 822.032 seconds with an explicit 30-minute test timeout. General state contracts,
remaining built-ins, custom reverse-query integration and complete visible
preview acceptance remain open; no finished preview is claimed.


The isolated intermediate UI smoke server is available at
`http://127.0.0.1:61235`, using only the temporary profile
`C:/Users/camer/AppData/Local/Temp/gateway-080-ui-766132ffd25b4e959db871d654751474/profile`.
Core/RPC, mounted Core files, network transport, header sync and serving are
explicitly disabled. It is not the finished preview and still carries the base
0.7.9 version label. Production/installed user data and integrations were not
changed. Both browser-control runtimes failed to initialize with
`failed to write kernel assets: The system cannot find the path specified`,
including after a kernel reset. No visible Chrome acceptance is claimed.


### Custom checkpoint destination lookup

Saved Current Addresses projections now expose direct destination-bucket lookup
through the committed output route and track controls. Mainnet addresses,
SEC public keys and exact supported scripts resolve to a canonical script key.
The recipe/source-relative scope, exact count/balance strings, cursor identity,
covered zero, source loss, filter changes and stale GUI responses are explicit.
No scan or parent work starts on lookup. Focused projection query checks passed
in 8.237 seconds; all four recipe/workspace JavaScript checks and production
build passed. General state contracts, remaining built-ins and complete visible
preview acceptance are still open. Details are in `080-NATIVE-CURRENT-ADDRESSES.md`.


### Native Sat FIFO and retained original range JSON

Actual current-state and retained-history documents now drive native Sat FIFO
through the common typed interpreter. Their source explicitly orders ordinary
transactions before coinbase; JSON composes immutable interval concatenation,
splits, fee carry, lost remainders, output state, legacy duplicate destruction
and inscription pointer/unbound identity. Individual physical writes retain the
native COW/fact/reverse-location codec, savepoints, checkpoint identity and GC.
The old derivation is a test-only differential oracle. A frozen equivalence
bundle protects existing layout-1 native data.

Both actual documents round-trip through guided controls, including range
functions, exact interval literals and the optional history declaration. Saved
copies compile but remain scheduler-gated pending their own public lifecycle.
No private staged-state or page-pack experiment is adopted. Details and the
precise source/physical boundary are in `080-NATIVE-SATS.md`.

Complete physical current/history parity and existing same-block/duplicate
checks passed in 7.918 seconds. The broader native Sat, savepoint recovery and
registry suite passed in 274.525 seconds. Fragmentation/semantic checks passed
in 9.603 seconds, including more historical intervals than the expression-node
quota and unchanged-tail sharing. Final source-fact/compiler rejection and
native/range checks passed in 6.669 seconds. All four JavaScript checks passed;
the final production build passed after the source-field follow-up. Saved Sat execution/query/lifecycle, general
state contracts, remaining built-ins and visible complete-preview acceptance
remain open. Browser initialization still fails with the missing kernel-assets
path; no visible acceptance is claimed.


### Saved Sat prefix execution, range fragments and owned maintenance

Saved current/history Sat documents now have public finite/Live prefix execution
and private generation ownership. Prefix scheduling is shared with the existing
Coin path through an authenticated position/token interface, while each retains
its native physical codec. The private Sat receipt head is the sole visibility
boundary; staging writes no native head. Body parsing is shared across ordered
cohorts, and native/saved Sat consumers reuse the admitted complete inscription
inventory. Missing prefixes never start hidden work.

Current/retained savepoint queries return bounded FIFO interval fragments with
exact count/value/offset strings and checkpoint/revision tokens. Unbuilt state,
lost heads, forks and unretained intermediate points stay distinct. Rebuild
archives only the owned generation and preserves resumed replacement progress.
Collection validates required facts and COW pages before fact deletion. Physical
current/history parity, private CAS and lost ownership checks passed with the
existing ordered-consumer suite in 14.332 seconds. Public mixed source sharing,
prefix reuse, archived rebuild, Live/local-fork/pause/historical-restart checks
passed with fragment queries and existing ordered public tests in 30.276 seconds.
The final focused Sat/ordered set passed in 29.466 seconds, including HTTP reads,
head/fork rejection and fact/member-child corruption deferral. The four
JavaScript checks and production build passed. The broader recipe/native/state/
run/Sat regression passed in 836.739 seconds. Final optional-field and malformed
segment checks passed with the Sat query set in 30.946 seconds. A final duplicate
coinbase creation-key, public and fragment set passed in 14.441 seconds. Current
range-view rows use creation positions as keys and retain native outpoint
identity separately, preserving duplicate incarnations. Short nonfinal native
range segments now fail immediately; block-initialization transaction fields
are explicitly optional in the capability catalogue. The final production build
passed after these guards.

The source-identical headless workspace check passed after updating its fixture
for read-only hierarchy and recipe endpoints introduced by earlier increments.
A dedicated real-DOM FIFO editor check passed for both actual documents,
history declaration, exact interval controls, source-based range composition,
Apply, narrow layout and no network work. Wide/narrow captures were inspected.
This is headless fixture evidence, not visible Chrome acceptance. Browser control
still fails before initialization. `080-PARITY-MATRIX.md` records the remaining
families and prevents these increments from being mistaken for full-preview
completion.

### General typed tables through the public prefix executor

Saved `bitcoin.ordered` documents can now select `tables.cow.v1` and compose
read/put/delete operations over arbitrary declared keyed tables. This uses the
shipping native immutable COW codec, small inline values, independently checked
large blobs, compact first-before/final-after journal roots and reference-counted
blob-pin roots. The slow staged-state/page-pack experiments remain excluded.
Owned receipt publication, retained-root recovery, reviewed whole-generation
archive and corruption-aware collection share the public prefix executor's
existing admission, registry, selected-chain and generation fences.

The declared empty origin can be later than genesis. Public checks prove a
block-1 output counter fetches only block 1 and creates no native Coin/Sat state;
prefix reuse fetches nothing. Future origins remain pure no-work until a Live
target reaches them. A retained first transition permits recovery to its empty
seed without claiming preceding block coverage. Missing lead-in, lost committed
heads and expired recovery points remain explicit errors.

Committed table queries bind exact revisions, semantic fingerprints, retained
points and physical-key cursors. Empty and unbuilt states remain distinct.
Consecutive rows above the response budget receive individual authenticated JSON
downloads and continuation; damage fails before attachment exposure. The editor
has an executable output-count starter, origin/table declarations, reference-
preserving rename and typed nested controls. State counts and staged-rebuild
copy describe the declared origin. `080-TYPED-TABLES.md` records the contract,
storage limits, evidence and remaining dependency boundary.

The general storage/public checks passed in 9.034 seconds. General plus existing
ordered/native-Coin/saved-Sat integration passed in 37.178 seconds; final public
query/empty-seed planning checks passed in 12.428 seconds. The broader recipe,
saved-recipe, IndexRun and TimelineRun regression passed in 338.392 seconds
(`gateway-080-typed-tables-regression.jsonl` in the local temporary directory).
The production build and JavaScript editor/track/transport/workspace checks
passed. Source-identical headless table and FIFO DOM checks and the broader
workspace browser fixture passed. Wide/narrow table captures were inspected and
the declaration layout corrected. This is headless QA, not visible Chrome
acceptance. Wider typed dependencies, remaining built-ins and the complete
isolated preview remain open in `080-PARITY-MATRIX.md`.

### Actual retained output value/script programs

Three independent JSON documents now select retained output values, exact
scripts, or both through the common typed event machine. Native shared fact
writers accept individual checked typed proposals and retain the existing
schema-1 page codec, packing, content addresses, repair and ownership/coverage
mechanics. The previous writer is a test-only differential oracle. Native
optional TXIO history/enrichment and mandatory Coin/Sat/address facts share this
projection; selecting a layer still does not enable a different retention policy.
Saved copies independently produce generic sparse rows through the public run
path. TXIO and Bitcoin block inspectors expose the actual documents as variants
after computing their frozen native rule identities.

All three policies retain exact physical references/pages on verified block
792435. Focused large/empty/maximum-value/cancellation, native rule identity,
public saved/native cohort and existing fact/repair/native-Coin/Sat/address
checks passed first in 88.269 seconds. The final field/counter/catalogue set
passed in 7.569 seconds. Follow-up existing/native checks plus the first source
allocation optimization passed in 55.715 seconds. Final typed-proposal fact
checks and the three-iteration benchmark passed in 33.666 seconds. The production
build and JavaScript editor/inspector checks passed. A source-identical headless
DOM check passed for all actual documents, block-1 origin, a custom source field,
Apply and wide/narrow layout without network work; captures were inspected.

The wider recipe/saved-recipe/075/IndexRun/TimelineRun run took 429.102 seconds:
598 test/subtest passes, six skips and one existing Live-fairness timeout while
the finite inscription consumer was still progressing at 18 of 20 blocks. It
was run alongside build/browser QA. The unchanged fairness test then passed
three isolated repetitions at 4.43, 3.62 and 3.61 seconds (11.857 seconds total),
including idle and same-height reorg assertions. This is consistent with a
transient timing failure; the broad invocation itself was not clean. No runtime
scheduler code or test deadline was changed to hide it. Preserve this qualification
for the final acceptance run (`gateway-080-output-facts-regression.jsonl` in the
local temporary directory).

The final reference-block benchmark records cumulative recipe allocations of
roughly 19–21 MB versus 3.5–4.5 MB for the old direct loop. Native typed proposals
and source-envelope reuse reduced the initial 31–35 MB recipe totals, but the
remaining increase is material. Filesystem timings varied across runs and are
not a full-chain throughput or peak-memory claim. `080-RETAINED-OUTPUT-FACTS.md`
records exact figures and boundaries. TXIO creation/spender links, header/raw
retention, broader dependencies, remaining built-ins and complete visible
preview acceptance are still open.

### Windows generation archive handles

A later compatibility run hit Windows `Access is denied` while archiving a
saved Sat generation for rebuild. The shared generation helper now resolves
absolute owned paths and retries only Windows access/sharing/lock rename errors
for at most roughly two seconds. Every attempt rechecks safe paths, an absent
destination and the exact reviewed publication metadata under the existing
authority/generation guards. It never falls back to copying, overwriting an
archive or deleting the original. Permanent errors fail immediately; cancellation
keeps the incomplete persistent intent resumable with the original generation.

A real Windows held-reader test proves delayed release permits the archive,
and a cancelled move preserves the original head and resumes the same job after
release. Deterministic checks reject changed review metadata before another move
and do not retry a permanent destination error. These and Sat public lifecycle,
Coin rebuild, table rebuild and wire-compatibility checks passed three repeated
rounds in 61.510 seconds. The prior 73.977-second compatibility invocation failed
on the observed archive error; it is not reported as clean or hidden by a longer
test deadline. The fix changes no generation identity, head or marker encoding.

### TXIO spending-input composition

The actual `txio-inputs.json` program now derives native raw spending rows and
saved sparse copies through the common typed machine. It resets/increments an
input counter and composes positions with the narrow `input_ref` primitive;
the source and codec adapter do not derive those rows outside the program. The
old loop is a differential oracle. The native source/program binding is pinned
to `f6be769c76c8c0fe8030405dcb5069f6035843c12aa1378ed907c27f82e5423d`.
Native row shape, modern translation/proof behavior and frozen rule identities
remain unchanged. Creation-evidence selection is still native code and remains
explicitly open; this is a component migration, not complete TXIO acceptance.

Reference-block raw parity, existing TXIO creation/pending/legacy checks and
unchanged native semantic bundles passed in 17.581 seconds. The final public
reference-block saved run, multi-input counters, empty blocks, cancellation,
coordinate bounds and native catalogue checks passed in 17.187 seconds. After
the Windows archive fix above, the wider input/output/native/ordered/Sat/table
and TXIO compatibility set passed in 81.746 seconds. Actual-document guided
round trips, all four TXIO inspector variants and source-identical headless DOM
checks passed. The sparse header fixture is local publication evidence, not a
full intervening mainnet chain replay.

A three-iteration reference benchmark isolates only raw spending rows: old
loop 1.97 ms / 2.92 MB allocated, recipe 50.95 ms / 24.42 MB. This interpreter
overhead is material and does not describe the full creation/storage pipeline
or peak memory. `080-TXIO-INPUTS.md` records the contract, source distinction,
evidence and remaining proof-selection boundary. Full-preview scope remains
open in `080-PARITY-MATRIX.md`.

The final production build passed after the TXIO input component and Windows
archive follow-up.

### 2026-10-31: complete TXIO links and declared source reads

The complete `recipes/builtins/txio-links.json` now controls native input
ordinals, lazy creation-proof priority, resolved positional links and pending
translations through the typed interpreter. The native adapter retains the v3
physical codec, creation anchors, translation catalogue, reverse pointers and
optional retained facts. Its frozen equivalence bundle is
`060c52f86e2983e2d5a534d34ded08f0e31f08603aef776c8e3efb82aae88052`.
Native rule identities and existing data layouts remain unchanged. The inspector
defaults to this complete document and retains the raw-input and three output
fact variants.

Saved sparse ordered programs can declare exact installed per-input creation
lookups. JSON chooses among cohort, earlier same-block, stored and configured
provider facts. Reads expose explicit available/unavailable results, preserve
latest eligible incarnations, and start no parent writer. Saved stored/provider
reads cannot repair producer locators. Raw-owned input scope and selected
creation anchors are fenced before publication. Empty offline provider
inventories are captured lazily to avoid repeating filesystem probes for each
input; exact known cache IDs remain usable.

A saved copy runs through the common finite/Live sparse executor and generic
query/download path. Later evidence does not silently replace a receipt. An
explicitly reviewed rebuild archives the whole previous semantic generation,
then evaluates the selected range without a hidden genesis or state prefix.
Stale reviews fail, and persistent archive markers preserve replacements when
resuming. Read-only stored-run shape validation is separate from admission and
reopening against the exact immutable definition. Ordinary sparse projections
cannot acquire a rebuild by omitting the declared source contract.

Focused checks cover complete native v3/reference parity on block 792435,
provider priority/errors/cancellation, legacy reads and reorgs, complete saved
reference output/reuse, and real block-170 pending-to-resolved refresh with the
native parent Off and its files unchanged. Selected sparse header and admitted
parent fixtures do not claim a full consensus replay. Guided reconstruction,
provider pins/alias edits, nested reads, five actual documents, narrow layouts
and the wider workspace passed unit/headless DOM checks. These remain code QA,
not visible finished-preview acceptance.

The wider recipe/saved/native-TXIO/075/IndexRun/TimelineRun suite passed cleanly
in 930.163 seconds: 629 passes, six skips, no failures. Build and browser checks
did not compete with that run. The audit log is the session's temporary
`gateway-080-txio-links-regression.jsonl`. A single full derivation benchmark
including fresh durable translation writes measured old oracle 91.946 seconds /
244.78 MB allocated, recipe 117.151 seconds / 320.18 MB. The allocation increase
is material; this Windows sample does not establish a throughput ratio, peak
memory or full-chain performance. See `080-TXIO-SOURCE-LOOKUPS.md` for contracts
and measurement boundaries. Bitmap, wider typed incoming dependencies, source
retention layers and complete visible preview acceptance remain open in the
parity matrix.

The final Live/reorg/pause/restart follow-up also stages a rebuild of a nonempty
original generation and verifies its archive after restart. It passed in 3.644
seconds. The production build passed after the final source changes.

### 2026-10-31: ordered reveal tables and reusable text primitives

`bitcoin.reveal` now supports the common named-table prefix executor alongside
its existing sparse mode. It consumes a complete authenticated inventory from
an independently owned raw source, in transaction/envelope order. Bodies and
MIME declarations remain exact own-envelope bytes. Source fields/functions are
described by a history/storage-specific catalogue mode; generic sparse metadata
and property capabilities remain intact. Source/parser/reference/verifier
binding enters the new table fingerprint without changing old transaction-table
or native identities. Empty evaluated blocks are committed coverage.

The typed interpreter and guided controls gained bounded byte slicing,
concatenation, equality/search/ASCII folding, strict ASCII conversion, exact
canonical uint64 decimal parse/format, MIME parsing and positional inscription
references. JSON composes those operations with ordinary branches and keyed
read/write state. Existing `eq` semantics are unchanged; bytes use their own
operator. The executable `recipes/reveal-count-state.json` starter is exposed
by New reveal table draft, with editable origin, declarations and source fields.

Real block 792435 verifies two state tracks and a sparse reveal control sharing
one fetch, one independent owned-source verification and one extraction.
Stored count queries, reuse, reviewed rebuild, forged-inventory rejection and
caller-edited decoded identity exclusion passed. A real empty block remains
covered with zero entries. Live crossing the declared origin, pause/restart,
retained-root reorg recovery and maintenance passed. The focused suite took
28.223 seconds; the broader coordinator/dependency/transaction/table/saved and
frozen-native suite passed all 92 checks in 174.582 seconds. The temporary audit
is `gateway-080-reveal-tables-regression.jsonl`.

Actual transaction/reveal starters, source-specific byte fields/functions,
declarations, exact values, Apply, narrow layouts, no network work and the wider
index workspace passed unit/headless DOM checks. See `080-REVEAL-TABLES.md`.
Native Bitmap compositions and broader typed incoming checkpoints remain open;
this foundation does not complete the preview scope.
The production build passed after the final source changes.

### 2026-10-31: native Standard District JSON

`recipes/builtins/bitmap-districts-standard-v1.json` now controls candidate
recognition, MIME/ASCII decisions, canonical decimal/whole-claim grammar,
target-height eligibility and first-winner state through ordinary typed JSON
operations. Its named table writes feed the retained native COW candidate,
winner and reverse-key codecs; physical counts and publication retain the old
fences. The native equivalence bundle is
`426dd8721c0b74b63a7f7e0083f338c2201e231bb16742c0ea84a73487cbf9af`.
The existing Standard profile hash, native page roots, checkpoint identity and
legacy execution gates remain unchanged. The inspector exposes the complete
executable document after its frozen native rule identity.

Differential checks compare whole native heads, page roots and references on
real block 792435 and a malformed/duplicate/case/whitespace/overflow/non-ASCII
corpus, including restart and retained reorg. The exact saved document matches
every native logical candidate/winner row and starts no native parent writers.
A saved suffix edit changes its fingerprint and produces covered empty results
on the original fixture, confirming JSON controls custom claim grammar.
Guided actual-document round trips and real-DOM table controls passed.

The focused set and fresh-root sample passed in 4.382 seconds. The sample
measured old evaluator 82.73 ms / 19.10 MB allocated, recipe 83.63 ms / 20.47 MB,
including extraction and durable native publication. This single fixture is
not full-chain throughput or peak-memory evidence. The wider Bitmap/Parcel and
reveal-table suite passed in 425.889 seconds: 210 passes, four skips, no failures.
Its temporary audit is `gateway-080-district-recipe-regression.jsonl`.
`080-NATIVE-BITMAP-DISTRICTS.md` states source and storage boundaries. Typed
incoming snapshots, actual validated Parcel JSON, source retention layers and
complete preview acceptance remain open.
The production build passed after the final source changes.

### 2026-10-31: typed incoming checkpoints and owned imported facts

General ordered table recipes now read explicitly declared saved parent tables
or native Standard District winners/candidates at complete same-block checkpoints.
Bindings pin exact revisions and semantic identities. Complete missing keys are
typed missing; unavailable, expired and forked coverage waits. Read-only aliases
cannot become write targets. Selected parents dispatch topologically and saved-only
parents remain untouched.

Children retain every used point fact and known absence with its binding, receipt,
typed value and checksum under a cumulative COW root. Their query and collection
remain valid after producer deletion. Exact lineage, native head leases and
generation CAS protect publication; recovery and archives retain state/facts
together. Maintenance authenticates required imported blobs before any cleanup.
Definitions without incoming tables retain their old fingerprints and point bytes.
The native District semantic-equivalence guard remains unchanged.

The wider table/DAG/catalogue/District suite passed 62 checks in 81.246 seconds.
It includes real block 792435, public finite/Live execution, unavailable-parent
waiting without source acquisition, topological dispatch, saved-only rebuild,
pause/restart, deterministic recovery, producer deletion and fact-corruption GC
fences. The temporary audit is `gateway-080-table-imports-regression.jsonl`.
Guided unit and headless real-DOM checks passed for saved/built-in pins, alias
renaming, stale responses, read/write choices and narrow layout. See
`080-TABLE-CHECKPOINT-INPUTS.md` for bounds and local-evidence limits.
Actual Parcel proof compositions, remaining source/retention layers and complete
visible preview acceptance remain open.

The final snapshot-lease compatibility/lifecycle set passed in 25.368 seconds;
the dedicated busy-native-snapshot publication check passed in 1.251 seconds.
Recipe controls and the wider index workspace passed unit/headless browser
checks. The production build passed (25,218,048 bytes).

### 2026-10-31: typed lists and complete parent declarations

The common ordered value model now retains nested typed lists, preserving
exact scalar types, item order and empty lists. `list_length`, `list_at` and
scalar `list_contains` compose with ordinary instructions; membership consumes
the interpreter work budget. Recursive byte/structural/state budgets and
cancellation apply, including owned imported copies and sparse array output.
Ordered reveal events expose the parser's complete parent-declaration list.
Declarations remain separate from checked provenance.

The actual `recipes/declared-parent-mentions.json` example, guided nested list
controls and public state/query round trips are covered. Native District's
existing equivalence binding remains unchanged. Unit and headless real-DOM
checks cover list edits, reordering, exact max-uint values and narrow layout.

The broader ordered/reveal/import/District/catalogue suite passed 83 checks in
55.675 seconds. It exposed and fixed a prior source-sharing regression: the
reveal-mode guard also excluded sparse transaction projections from shared
owned preparation. The existing sharing test passed three repeated runs after
the correction (13.901 seconds for the focused example/declaration/sharing set).
The audit is `gateway-080-typed-lists-regression.jsonl`. See
`080-TYPED-LISTS.md`. Actual Parcel proof composition and full visible preview
acceptance remain open.

The typed-list production build passed (25,241,088 bytes).

### 2026-10-31: authenticated block-context point sources

Ordered table recipes can pin an installed `bitcoin.block_context` source and
read a canonical nonfuture height. The returned height, selected hash and exact
transaction count come from the current owned block or independently verified
historical bytes. Base acquisition suppresses Raw retention, incidental index
fanout and locator repair. Unavailable bytes wait; a point fact grants no prefix
coverage and starts no producer.

Used values become owned source facts in the child's imported COW root, with
an exact binding, child snapshot, key, value and checksum. Historical source
headers are rechecked within the final publication fence. Existing checkpoint
facts/definitions retain their old encoding and semantic binding. The new
source-fact schema/profile applies only to definitions declaring these inputs.
See `080-BLOCK-CONTEXT-POINTS.md` for local-evidence limits.

The wider table/TXIO source-lookup/catalogue/District suite passed 47 checks in
174.438 seconds, including real TXIO lifecycle compatibility. New checks cover
current/historical counts, read-only file preservation, unavailable bytes,
unsupported/future keys and bindings, cancellation, public saved execution and
owned query facts, native-writer isolation and stale historical-header rejection.
The audit is `gateway-080-point-lookups-regression.jsonl`.
Guided/headless checks passed for installed pins, nested aliases, read-only
targets, height key defaults, live removal protection and narrow layout; the
wider index workspace also passed. Parcel identity/provenance point readers,
actual Parcel JSON and complete visible preview acceptance remain open.
The production build passed (25,282,560 bytes).

### 2026-10-31: authenticated inscription identity points

The installed `bitcoin.inscription_identity` source maps canonical positional
references to authenticated conventional IDs and source coordinates. It uses
complete own-envelope inventories from owned verified bytes. Known absence is
typed missing; unavailable source bytes remain unavailable. Parent consumption,
ownership and numbering are separate claims. One latest inventory is indexed
for repeated lookups, avoiding a repeated scan for every key.

Used identities and known absences are child-owned facts with an explicit
source-block anchor, including historical empty results. Existing block-context
and checkpoint fact bytes/bindings are preserved. Header rechecks, collection,
archives and query snapshots share the existing lifecycle. The acquisition
callback carries its read-only flags into coalesced work.

The wider identity/point/import/District/catalogue/reveal suite passed 23 checks
in 30.191 seconds. Real block 792435 checks compare every admitted identity,
preserve source files, reject future/noncanonical references, and exercise
anchored missing results. A public saved recipe retains identity/absence facts,
passes maintenance and returns the original conventional ID. The temporary audit
is `gateway-080-identity-points-regression.jsonl`. The final inventory-cache
publication check passed in 3.310 seconds.
Guided unit and headless real-DOM controls passed for installed identity pins,
key defaults, nested alias renames, removal protection and narrow layout. See
`080-INSCRIPTION-IDENTITY-POINTS.md`. Parcel relationship proof readers, actual
Parcel JSON and complete visible preview acceptance remain open.
Final identity/block-context checks passed in 6.576 seconds after the coalesced
read-only callback guard.
The identity-point production build passed (25,309,696 bytes).

### 2026-10-31: native replay Parcel candidate grammar

The enabled replay Parcel writer now obtains candidate grammar facts from
`recipes/builtins/bitmap-parcel-claims-standard-v1.json`. Ordinary byte/MIME/
decimal operations control candidate recognition, whole claim syntax, both
numbers, target-height rejection and retained source fields. A typed adapter
checks proposals and maps them into the existing native candidate schema.
The stage equivalence bundle is
`a810cff65d014869c44b24211f740dfb6d353101a01d43830638a0e1374fe50c`.
Native replay profile/rule identities, codecs, proof routes and legacy gates
remain unchanged. The inspector names this as a candidate grammar stage.

The selected District, transaction count proof, declared-parent matching,
checked relationship, unresolved order and final winner policy still use the
retained native path; their full JSON composition remains open. Saved copies
are candidate grammar trackers, separately from validated Parcels. No complete
Parcel migration or preview acceptance is claimed by this stage.

Frozen prefix comparisons match malformed/case/whitespace/overflow/MIME and
non-ASCII fixtures and real block 792435. Differential checks match complete
native heads/pages and pending payload bytes. The focused checks passed in
1.611 seconds. Public saved execution and a suffix customization use the same
interpreter without native parent writers. The wider Bitmap/Parcel suite passed
211 checks with four skips in 437.408 seconds, including proof routes, validated ordering, Live, retention
and recovery; its audit is `gateway-080-parcel-grammar-regression.jsonl`.
Guided and headless document/workspace checks passed. See
`080-PARCEL-CANDIDATE-GRAMMAR.md` for the remaining boundary.
The production build passed (25,361,920 bytes).
One parallel-build workspace attempt missed the transient highlight; the
unchanged browser check passed in isolation.

### 2026-10-31: reusable relationship verifier and positive mainnet replay

The existing parent replay logic now accepts generic inscription references and
explicit selected-header/block/transaction/spender ports. The native Parcel
method is a thin adapter. Receipt schemas, proof fields/messages and selected
Ord replay behavior are unchanged; claim grammar and winner policy are outside
this component.

The optional positive fixture was missing, so its three pinned raw blocks were
retrieved from the documented Blockstream Esplora API and verified. The payload
sizes, hashes and reproducible fetch command are in
`080-INSCRIPTION-PARENT-REPLAY.md`. The files remain in ignored build storage;
`scripts/fetch-parcel-reference-079.py` reproduces them without touching app data.
The full mainnet reference replay test passed in 8.036 seconds, including durable
receipt/reopen, replaced-source rejection and native capture. Its later selected
District binding is synthetic and the genuine Ord relationship is not itself
a Bitmap claim. This is bounded authenticated replay, not full-chain consensus.
The replay/attestation/same-transaction/grammar subset passed in 4.565 seconds
before downloading the optional fixture. Declared relationship-proof ownership,
complete Parcel JSON and full visible preview acceptance remain open.

### 2026-10-31: declared relationship points and owned proof evidence

Ordered tables now compose checked inscription parent replay through an exact
declared point source, with explicit retained-Raw, TX-locator or TXIO providers.
Provider admission requires its complete selected genesis prefix when used;
the run plan states scan/audit costs and no producer starts implicitly.
Typed results distinguish checked rejection, complete known absence and
unavailable evidence. `text_concat` supports canonical child/parent pair keys.

The child owns independent streamed copies of receipts, raw proof blocks and
local scan attestations, referenced by its cumulative fact root. Final guards
include movement headers; maintenance checks all required evidence before
collection and deduplicates shared-blob verification. Existing facts and native
proof schemas remain unchanged. Local attestation trust is not upgraded to
detached consensus proof, and no installation secret is exported.

The focused checks passed in 9.441 seconds. The broader suite passed 52 checks
without skips/failures in 63.904 seconds, including authentic bounded replay,
producer removal/mutation, reopened fact reuse, corruption-aware collection,
unused evidence collection and whole-generation archives. Guided unit and
headless narrow DOM checks passed. See `080-INSCRIPTION-PARENT-POINTS.md` for
scope and fixture admission limits. Complete native Parcel JSON and visible
preview acceptance remain open.
The parent-point production build passed (25,448,960 bytes), as did the wider
workspace browser check.

### 2026-10-31: complete enabled native Parcel JSON policy

Three actual Standard Parcel documents now compose candidate grammar, the exact
District winners checkpoint, recognition order, target transaction bounds,
authenticated parent identity and declared membership, checked Ord relationship
and first eligible winner state. Their proof providers are explicitly pinned
retained Raw, TX locators and TXIO links. Native source/codec adapters preserve
the existing profile, proof routes, head/page schema, publication/recovery and
deferred generation gates; the inspector exposes complete editable documents.
The earlier grammar-only definition remains a separate partial tracker.
The native equivalence bundle is
`e2db73c5607f1cb89c37f6b8bce50a16cfb7ff920b6d6f2a310cf13ba1102a93`.

Controlled checked-fact inputs verify two first winners, a duplicate, rejected
parent consumption, transaction bounds, missing/later Districts, unmatched
declarations and malformed/future claims. Frozen comparisons match native
heads/COW references and pending behavior; provider-only variants match a
four-candidate fixture. Public saved execution on authentic block 792435 and
custom suffix execution pass with exact parent pins and no implicit producer.
That real block has zero Parcel candidates; the separate positive mainnet Ord
relationship is not a Bitmap claim. These bounded roles are kept distinct.

The public full-copy check found and fixed the final start guard's Coin-only
built-in resolver, which had rejected a valid reviewed District checkpoint.
Parent point lookups now index the current admitted inventory once and retain
only one historical inventory window, avoiding per-candidate whole-block parse.

The wider regression passed 291 checks and skipped three, but failed a Live
missing-source-status test in 316.102 seconds. An isolated rerun reproduced it:
quick retries erased the missing-source message before the persisted UI status
could expose it. The worker now keeps that explanation during retries and clears
it on successful publication. The final semantic-fence/composition/ownership/
coordinated lifecycle subset passed all 34 checks in 66.728 seconds. The initial
wider failure is retained in `gateway-080-parcel-composition-regression.jsonl`;
the clean final subset is `gateway-080-parcel-composition-final.jsonl`.

Guided unit and headless DOM checks round-trip all three full programs and fit
the narrow layout. Both visible browser runtimes were retried and still failed
to initialize with the missing kernel-assets path error. Headers/Raw source
recipes, remaining retained-layer mapping, final portable preview and visible
acceptance remain open. See `080-NATIVE-BITMAP-PARCELS.md`.
Two further unchanged Live runs passed in 22.056 seconds. The production build
passed (25,792,512 bytes).

### 2026-10-31: independent header and complete-block recipe sources

`bitcoin.header` and `bitcoin.block` expose one exact typed event per selected
height. Actual header and Raw block documents execute through the common
interpreter and sparse spool. Header-only coordinated work uses local selected
headers without acquiring bodies, extracting inscriptions or requiring a UTXO
prefix. Body cohorts can share one independently parsed owned source and record
its verification in the existing counters. Header carriers cannot satisfy a
body-consuming recipe. Saved output bytes and coverage remain independent of
native Raw retention.

The seven-source catalogue and guided builder expose both contracts, with
header/Raw starters, typed expressions, output declarations and JSON round-trip.
Authentic genesis/block-1 header and owned Raw checks pass in 3.543 seconds.
The wider source/registry/coordinator/Live suite passed 26 checks without skips
or failures in 25.906 seconds; the audit is
`gateway-080-whole-source-regression.jsonl`. Guided unit, headless narrow DOM and
workspace checks pass. See `080-HEADER-BLOCK-SOURCES.md`.

Native header/Raw writers still need their JSON codec integration and frozen
equivalence audit. Remaining retained-layer mapping, final portable preview and
visible browser acceptance remain open; this source increment does not close
those requirements.
The whole-source production build passed (25,814,528 bytes).

### 2026-10-31: native header and located/hash-only Raw JSON retention

Native header initialization and both append paths now execute `headers.json`
before their existing 80-byte writer. Raw retention executes `raw-blocks.json`
for located inputs and `raw-block-bodies.json` for verified hash-only bodies.
The latter uses the new eighth source, `bitcoin.block_body`, whose event omits
height. A body can later acquire height membership without duplicate body bytes;
unknown height is never converted to genesis or prefix coverage.

Thin checked codecs preserve existing header consensus-context verification,
selection/retention consent, append journal/rollback, segment/catalogue layout,
native identities and publication fences. The inspector and guided builder
expose all actual documents independently of retained output value/script layers.
Program/physical/source equivalence pins are listed in
`080-NATIVE-SOURCE-RETENTION.md`; unreviewed changes fail closed.

Frozen pre-migration writers match the full genesis/block-1 header file and real
block-792435 Raw frame, reference and catalogue identity. The focused physical
checks passed in 2.263 seconds; semantic/hash-only/catalogue checks passed in
1.025 seconds. A single fresh-root already-parsed-block comparison measured
455.75 ms/21,895,976 cumulative allocated bytes for the recipe path and
517.66 ms/1,889,984 bytes for the frozen writer. These noisy timings do not prove
a speed improvement; owned source parsing adds allocation overhead and neither
peak memory nor full-chain throughput was measured.

The wider header/Raw/rollback/restart/coverage/registry/source/publication suite
passed 126 tests with one optional skip and no failures in 126.137 seconds. Its audit is
`gateway-080-native-source-regression.jsonl`. Guided unit, narrow headless DOM and
workspace checks pass. Remaining retained-layer mapping, final portable preview
and visible browser acceptance remain open.

The final focused source/native comparison subset and production build passed
(25,851,904 bytes).

### 2026-10-31: compact fee rows and explicit checked Core prefix

Actual transaction-fee and checked Core-prefix JSON now use the shared typed
interpreter. Native Sat fee storage retains its page/manifest format. Saved
compositions read explicit input-amount or Core fee point facts, own used values
and anchors, and can choose an independent origin. No missing source becomes
zero and no point read starts a producer. Generic uint64 addition/subtraction
reject overflow and underflow without changing existing money primitives.

The focused suite passed in 16.208 seconds: 600-transaction frozen physical
parity, malformed/overflow/cancellation rejection, a real same-block amount in
block 792435, synthetic positive owned imports through maintenance, public
block-1 execution/reuse and exact checked Core prefix. Both actual documents
round-trip in guided unit/headless narrow DOM checks. Wider regression is
running. See `080-COMPACT-FEES.md` and `080-RETAINED-LAYER-AUDIT.md`.

The wider fee/ordered/table/Sat/TXIO/catalogue/registry regression passed 151
checks without skips or failures in 583.899 seconds
(`gateway-080-fees-regression.jsonl`). Final source/fee/compatibility/release-gate
checks passed 33 checks in 10.570 seconds
(`gateway-080-fees-version-final.jsonl`). A fresh-root 600-transaction synthetic
comparison measured recipe 69.94 ms/11,181,712 cumulative allocation bytes versus
frozen 32.82 ms/277,104; it includes receipt writes but excludes acquisition,
full-chain throughput and peak memory. Interpreter overhead remains explicit.

Both workspace browser suites pass. The older transaction workspace fixture now
serves the three new read-only registry/hierarchy requests and distinguishes the
shared navigation address field from the destination filter. No navigation
behavior changed. App/compatibility/companion version is prepared as 0.8.0; the
portable packager includes the current review/testing notes and executable JSON
with a hashed source manifest. The process/API smoke uses its own new offline
profile with authenticated genesis/block-1 fixtures; visible Chrome remains a
separate blocked acceptance step.

### Portable integration correction

The first real portable process/API smoke exposed a missing registry capability
flag: saved header/block/body recipes executed through the reviewed backend but
reported `runnable:false`, disabling the UI Arm control. The flag now recognizes
all three whole-source contracts, with compile/save/read regression checks. The
new process smoke also covers header-only execution, shared Raw/fee execution,
exact saved parent checkpoints, prefix reuse and restart in a fresh offline
genesis/block-1 profile. Its outcomes are recorded after the corrected build.

The corrected registry/source subset passed in 6.072 seconds. The tracked
Windows version resource is regenerated for 0.8.0 before the final portable build.

### Working isolated 0.8.0 preview

The corrected clean-source `f60e353` portable build passed its actual process/API
smoke: header-only block-1 work, shared Raw/fee work, exact saved-parent child,
prefix reuse, process restart and covered queries. All 89 packaged hashes and
ZIP payloads match; version resources report 0.8.0 and updates are disabled.
The tested offline profile is running at `http://127.0.0.1:52108`.
`080-PREVIEW-VALIDATION.md` records the exact artifact hash, profile, counters,
commands and preserved boundaries. The final dedicated Chrome tool attempt
still fails before opening a tab with the kernel-assets Windows path error.
Visible acceptance remains incomplete; the working process/API preview is ready.

### 2026-11-02: checked flow authoring, first real-data slice

Implemented a graph editor inside the existing Recipe pane, using existing
workspace maximize. Source, typed projections, connections and retained-output
selection derive ordinary executable recipes. The Go compiler independently
checks graph/AST equivalence. Graph layout and disabled branches persist in the
immutable revision; verified authoring metadata is excluded from the semantic
hash. Existing no-flow definitions and native codecs remain unchanged.

The first slice covers TX locator rows and output value/script/position rows,
including fan-out. It reuses acquisition, save/revision, reviewed Start and
selected-chain publication instead of introducing another evaluator. Invalid
partial graphs cannot save the last valid JSON accidentally. Unsupported
recipes stay in their guided/JSON editors. This does not complete the planned
Bitcoin-only core or remove the existing inscription parser. Headers/raw,
witness/tokens/pushes, state, exact parent ports and Ord/Bitmap graph operations
remain follow-on work. `080-FLOW-SLICE.md` records the precise contract.

Explorer remains unchanged by request. Future flow outputs need explicit query
capability, schema/codec, identity, source-anchor and coverage contracts before
Explorer adoption. Indexed results, verified on-demand facts, evaluated empty
coverage and unavailable coverage are distinct. Definition is not coverage;
a custom table is not automatically a native Explorer provider.

Browser-compiler golden checks and the real Go flow suite pass (13.685 seconds),
including genesis, block 1 and authenticated block 792435 logical parity,
immutable binding, reviewed execution, one shared acquisition and saved reuse.
Existing source-identical workspace and host/iframe maximize browser suites
also pass. Actual process/browser verification and wider lifecycle regression
are in progress; results follow below. No release or installed profile changed.

The wider compiler/native-binding/registry/Live/reorg/publication regression
passed 50 checks without failures or skips in 44.604 seconds
(`build/flow-slice-regression.jsonl`). The embedded-asset reference test exposed
and corrected the missing flow assets and an existing missing ordered-editor
asset entry. Guided, ordered, flow compiler, workspace and panel-maximize tests
pass. The selected custom-row heading now uses the native light selection tint,
and its label button no longer paints an opaque darker rectangle.

The actual isolated process smoke passed all five flow examples, shared
acquisition, reuse, process restart and exact output queries, alongside the
existing header/Raw/fee/parent cases (`build/flow-slice-process-restart`). The
actual headless Edge browser also passed graph configuration, port rewiring,
invalid-save fencing, multiple selected tables, drag persistence, saved reload,
existing maximize, timeline placement, Arm and reviewed Start at block 1.
Before Start the output was uncovered; after one source read it contained two
committed tables with the real 5,000,000,000-satoshi coinbase output. Further
visual verification corrected pointer-capture selection and places added nodes
on a free row. JSON import/export and the committed-output GUI are included in
the final browser pass. Final served artifact details follow below.

Final reviewed preview: `http://127.0.0.1:50013/indexes`, PID 28764,
profile `build/flow-reviewed-preview/profile`, package
`build/portable-v0.8.0-flow-reviewed`. It is a new isolated offline profile;
existing live profiles and the synthetic prototype remain separate. The final
actual-process browser pass includes JSON download/import and reading the
covered rows through the GUI. Screenshots and exact run/output identities are
in `build/flow-reviewed-preview/browser-evidence/result.json`. The saved
example is `Block 1 output flow` (`qa-flow-browser-mvzmg6l4`).

All 97 manifest files and ZIP payloads were verified. Executable SHA-256:
`4cc02de8427536b9c1ae1ec2f826b1cbfa0a6e6d3e3d910387b91c158f4d43ec`.
ZIP SHA-256:
`c3b34f20b46455f4b1f330ff9ddd0be60c7d5571b7a3f255c59d419346f700c5`.
The package records dirty development source based on `09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`;
updates and installers are disabled. Its documentation is a build-time
snapshot; this final verification receipt is added to the working ledger after
packaging. Superseded task-owned previews were stopped after PID-checked runtime
queries. This is first-slice acceptance, not all-index graph or release parity.


### 2026-11-02: general flow programs, witness bytes and real state

Added `bitcoin.events` without changing the older ordered event contract. It
reparses owned raw blocks, includes coinbase inputs and exposes exact scriptSig,
sequence and witness lists plus transaction wire fields. No inscription parser
runs in this source. New script/list/byte functions and `for_each` carry a
program-specific semantic profile. Experimental resumable list loops fail closed.

Flow v2 derives actual instructions and expressions from named control/value/
table/declaration ports. Backend graph validation compares canonically compiled
programs, rejects known type mismatches, cycles and disabled-but-used state.
All 27 native and 3 core documents preserve semantic identity on graph adoption.
The existing native source/codec and dependency boundaries remain explicit.

The actual browser created and edited a general state graph, exercised invalid
save fencing, expression reconnection, JSON round trips, existing maximize,
timeline placement and reviewed Start at block 1. Changing the increment to 2
committed `counts/inputs = 2`; witness_items was 0. One raw source read, zero
inscription extractions. All 30 graph cases also passed the live admission API.
Evidence: `build/flow-program-r2-qa/program-browser-evidence/result.json`.

The larger recipe regression is in progress. Further GUI cleanup, process
restart checks and final package receipts follow. Core tests already cover exact
real block-792435 witnesses, malformed/large script pushes, ownership, state
rollback/reopen and denied publication. `080-FLOW-PROGRAM.md` records the complete
contract and remaining parser/protocol work. Explorer remains unchanged.


### 2026-11-02: ordinary Ord and Bitmap pipelines

A 603-node Ord graph runs entirely from `bitcoin.events`, using script/list/byte,
boolean, bit-mask, encoding, hashing and object primitives. It matches all 877
native envelopes in real block 792435, including payloads, grouped tags, body
hashes, positional/conventional identities, offsets, flags, pointers and parent
references. Controlled syntax/field/annex/large-push cases pass. No fixed Ord
runtime operation was added. Raw property tags are retained; decoded properties
and global numbering remain separate work.

General row-consumer composition expands both programs into ordinary primitives,
renames variables, connects fields and preserves explicit declarations. The UI
can import a consumer via Compose after output. All six generated protocol graphs
pass Go admission, including three 1195-node validated Parcel variants. The typed
control-tree limit is now 1024 total instructions; existing per-scope/depth/work
and registry limits remain. Structured v2 requests fit the largest graph without
rounding exact integers or increasing the registry limit.

Real District and Parcel-candidate compositions produce identical typed COW roots
to the existing reveal-source recipes, including reopen. A reviewed public
Ord/District/candidate cohort uses one source read and zero host inscription
extractions, then reuses its committed coverage. The test's selected-header
fixture is explicit and is not evidence of full-chain consensus validation.
Validated Parcel expansions preserve their named checkpoint/proof inputs; no
new positive mainnet Parcel proof is claimed. `080-PROTOCOL-FLOWS.md` records the
contract and remaining work.

The larger general-flow regression reached 453 passing checks and two opt-in
skips before the default 600-second timeout. A targeted continuation completed
all 162 remaining top-level tests in 267.617 seconds: 643 unique named passing
checks across the two logs, with opt-in stress/measurement skips recorded. A
focused post-protocol regression and updated browser/package checks are running.


### 2026-11-02: protocol r4 receipts and encoding increment

The focused post-protocol regression passed in 43.287 seconds. Actual headless
Edge verified v1 block-1 outputs, GUI state construction/execution, Ord-to-District
composition, a saved 1195-node Parcel graph, and all 36 then-current graph
admissions. Process/API reuse and process restart passed, including covered-empty
Ord/District/candidate runs at block 1. Evidence is under
`build/flow-protocol-r4-preview/program-browser-evidence`,
`build/flow-protocol-r4-v1-qa/browser-evidence` and
`build/flow-protocol-r4-process-restart/smoke-results.json`.

R4 package: `build/portable-v0.8.0-flow-protocol-r4`; all 109 manifest files and
ZIP entries matched. Executable SHA-256:
`dcec2e1c0287aae92f095ec86be745e5e1aa58cd27815feafc5618e75b0940ee`.
ZIP SHA-256: `563d3ab43d4713542b9a9347bf093645f71186130af2100af68da85bf5f3c186`.
This was opened in the current Codex chat with an isolated offline block-1
profile. It is a dirty local preview, not a release or installed-profile change.

The subsequent encoding increment adds protocol-neutral `cbor_item`,
`bytes_brotli` and `mul_uint`, plus ordinary metadata/property graphs. The CBOR
visitor charges work and checks cancellation without changing existing native
decoding when no visitor is supplied. Existing native hashes remain preserved.
Properties use explicit typed signed/null traits and custom output schemas;
there is no claim that custom rows implement native Explorer queries.

Property schema parity and all 877 real-block property results pass. The complete
property graph is 1041 nodes / 1664 edges, 240,228 request bytes. Explicit leaf
sharing keeps it within unchanged admission limits; the UI discloses fan-out.
Eight protocol graphs now pass independent Go admission. A focused encoding
regression, refreshed browser acceptance and a new isolated package are underway.


The encoding regression completed: **206 named checks passed**, no skips or
failures, 51.833 seconds (`build/flow-encoding-regression.jsonl`). JavaScript
round-trip/editor and eight-protocol composition checks passed. R5 headless Edge
created and saved both decoding starters, verified shared-input disclosure and
compaction, admitted all **38** native/core/protocol graphs, and repeated reviewed
block-1 state execution. The original v1 flow still produced its two covered
output tables. The process/API smoke passed after compacting the test client's
JSON serialization: ordinary Python whitespace had exceeded the unchanged
request limit. This was a test-client fix, not a runtime limit increase.
Evidence: `build/flow-encoding-r5-preview/program-browser-evidence`,
`build/flow-encoding-r5-v1-qa/{browser-evidence,program-browser-evidence}` and
`build/flow-encoding-r5-process-restart2/smoke-results.json`.

R5 verified all 111 package files and ZIP entries. Executable SHA-256:
`e050c3b3cf63c64d1cdade30dea44466783b1d07dfddcafa0cec6de37ee52465`;
ZIP SHA-256: `859333dd23b7bf46d7106ab0a741b5c7093bcaf9e30c991251f01d6117a63ba3`.
Visual review then found that named value wires met a common card point. R6
changes only the editor layout/port wiring: separate input/output columns,
actual named port endpoints and spacing from measured card heights. Its browser
acceptance includes distinct endpoint assertions and captured decoder views.
The engine and recipes are unchanged from the tested R5 build.


### 2026-11-02: final encoding preview receipt

R7 is running at `http://127.0.0.1:50682/indexes`, PID 11056, with isolated profile
`build/flow-encoding-r7-preview/profile`. The current Codex chat has been pointed
to that URL. This build includes the final UI routing adjustment so wires that
skip an expression column pass around intervening cards. Actual headless Edge
again passed GUI state construction, invalid-save fencing, reviewed block-1
execution, row composition, large graph save, shared-input compaction/disclosure,
both decoding starters and all 38 graph admissions. Distinct named input wire
endpoints were asserted and screenshots inspected. Evidence:
`build/flow-encoding-r7-preview/program-browser-evidence/result.json`,
`state-expression.png`, `ord-properties-decoder.png` and `ord-metadata-decoder.png`.
The saved input-state ID is `qa-program-mvzptzgi`; its edited increment of 2
committed `counts/inputs = 2` with one source read and no host inscription parsing.

The engine and eight protocol definitions are unchanged from R5's 206-check
regression and successful process restart/reuse evidence. R6/R7 change graph
layout and named-port rendering only. R7 package and ZIP:
`build/portable-v0.8.0-flow-encoding-r7` and
`build/Gateway-v0.8.0-flow-encoding-r7.zip`. All **111** manifest files and ZIP
entries matched their hashes. Executable SHA-256:
`1e75ca63e3decca416dbcba5d8f91020f3571bc434193182193295f2b29404c7`.
ZIP SHA-256: `e59eea6244c56f9f67aaa592a2f744fde3b27f0b7a157f4395ffb0e8b0b9d5d3`.
Source is dirty development work based on `09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`;
installers and updates are disabled. Documentation in the package is a build-time
snapshot; this verification receipt was added afterward.

Superseded task-owned r3/r4/r5/r6 processes were stopped through their authenticated
runtime endpoints after matching recorded PIDs. Their files remain. The earlier
first-slice preview and unrelated installed/profile processes were left alone.
This completes the encoding increment, not native source migration, full-chain
performance validation, a positive mainnet Parcel proof, or release acceptance.


### 2026-11-04: scope closure and verifiable recipe identity

The current inventory still covers every enabled native writer and independently
retained optional layer with actual executable JSON. The authoring path over
`bitcoin.events` exposes raw Bitcoin inputs, witness/script syntax and ordinary
protocol recipes. Existing `bitcoin.reveal` and FIFO providers remain explicitly
named compatibility inputs for frozen native generations. They still contain
protocol parsing; ordinary custom graphs do not establish a migration of native
Lean/Full, Bitmap or Sat source contracts.

Decision: preserve those native compatibility providers and their current semantic,
source, receipt and codec bindings. Do not silently redirect them to a new graph
or relabel existing coverage. A later native move requires a versioned source/
generation or reviewed equivalence binding plus codec-level differential proof,
including Full admitted-record ownership. This is a compatibility boundary, not
a reason to retain hidden protocol operations in new custom graphs. No gated
historical writer is enabled. Explorer remains a design consideration; custom
row output does not acquire native query capability by sharing a label.

The audit found two concrete construction gaps. Native Coin/Sat output declarations
could be adopted but not created or edited in the flow UI; the Add primitive
menu now exposes native outputs and their explicit declaration/emit connections.
The scalar parent picker now accepts validated Bitcoin event-source exports.
Actual headless Edge reconstruction now passes for Coin `prevouts` and Sat
`identities`, `lost` and `incarnations`, retaining their semantic hashes and
never starting indexing. The new-source public Live/fork/pause/restart test
passes (10.582 seconds), including withdrawal on a controlled selected-header
fork, restoration, deterministic republishing and finite reuse with zero reads.

Recipe revisions already bind `semantic_hash + "\n" + exact stored JSON bytes`.
The registry now also returns a derived `json_sha256` for simple independent
byte verification. New saves fingerprint compiler-canonical bytes; historical
reads fingerprint their untouched retained bytes. Semantic hashes, revision
calculation, receipts, dependency tokens and disk schemas remain unchanged.
The editor presents a labelled saved/compiler snapshot and downloads those exact
UTF-8 bytes; ordinary Export JSON continues to export the editable draft.
Fingerprint equality establishes identity, not correctness, chain coverage or
trust in a source. Future operation explanations should link implementation,
focused tests and versioned profiles; see `080-OPERATION-TRANSPARENCY.md`.

Review also identified uncharged recursive validation inside new collection
primitives. The new-path fix charges nested work and checks cancellation,
with no change to successful native output or its stored fingerprint. Large
byte operations and Brotli output also charge their work before retained copies;
focused budget/cancellation and real-protocol checks pass. Older operations keep
their existing accounting boundary. General
CBOR/Brotli decoding is covered by the protocol-primitives profile; future decoder
semantic changes must bump/bind that profile rather than reuse old identities.


### 2026-11-04: R8 implementation and browser receipt

The current process is PID **22936**, using
`build/flow-final-r8-preview/profile` and the tested executable in
`build/portable-v0.8.0-flow-final-r8`. Open <http://127.0.0.1:57818/> and choose
Recipe. The home shell embeds the same local index workspace. A direct
extension-initiated `/indexes` navigation was rejected by the existing local
request guard; normal shell navigation works without changing that guard.
The profile is offline, Core-disabled and isolated from installed user data.

All **113** manifest files and their exact ZIP payloads verified. The original
R8 ZIP is `build/Gateway-v0.8.0-flow-final-r8.zip`.
Executable SHA-256:
`4d29ad765af8b25cf378fbf6de591bb343e336278770859fdefabad6c26ec194`.
Original ZIP SHA-256:
`3eedd25e4b612cb8acaade81c6b1e9de7668ea103caf820b24399c7ca3448081`.
Source is dirty development work on `0.8.0`, based on
`09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`. Installers and updates are disabled.
Package documentation is a build-time snapshot; final receipts are recorded
in the workspace after packaging. See `build/flow-final-r8-verification.json`.

Actual headless Edge checks on this package:

- `node scripts/test-recipe-flow-program-browser.js --profile build/flow-final-r8-preview/profile`
  passes 38 graph admissions, GUI state construction/editing, invalid-save
  fencing, composition, large structured saves, shared-input disclosure,
  decoding starters, named wire endpoints and reviewed block-1 execution.
  It independently hashes the returned canonical JSON and byte-compares the
  **Download exact JSON** file. Evidence:
  `build/flow-final-r8-preview/program-browser-evidence/result.json`.
- `node scripts/test-recipe-flow-sinks-browser.js --profile build/flow-final-r8-preview/profile`
  rebuilds Coin `prevouts` and Sat `identities`, `lost`, `incarnations` through
  the GUI, reconnecting source declarations and every emission. Executable
  instructions and semantic hashes remain equal, incomplete graphs cannot
  save, and no indexing request occurs. Evidence:
  `build/flow-final-r8-preview/sink-browser-evidence/result.json`.
- `node scripts/test-recipe-flow-browser.js --profile build/flow-final-r8-v1-qa/profile`
  passes v1 projection edits, invalid-save fencing, import/export, reviewed
  real block-1 execution and two covered output tables. Evidence:
  `build/flow-final-r8-v1-qa/browser-evidence/result.json`.
- `python scripts/test-portable-recipes.py --preview build/portable-v0.8.0-flow-final-r8 --out build/flow-final-r8-process-restart`
  passes real-process compile/save/fingerprints, header/Raw/fee/child and graph
  runs, committed outputs, completed-range reuse and process restart. Protocol
  outputs at block 1 are correctly covered-empty. Evidence:
  `build/flow-final-r8-process-restart/smoke-results.json`.

Visible Chrome now runs through the supported computer/browser tools. The
previous Windows kernel-assets initialization failure did not recur. On the
actual embedded workspace it passed Recipe/maximize, new Bitcoin state graph,
identity/origin edits, changing the input increment to 2, backend validate/save,
fingerprint display, timeline placement and independent arming, reviewed
Start at block 1, committed-output read, shipped witness JSON import/validation,
saved reload, and blocking save after disconnecting an expression (Undo restored
valid wiring). Screenshots were captured and inspected.

Saved ID: `qa-chrome-input-state-20261104`.
Revision: `bb210bfdba951154e1cc367e91f1b511ef72fa12bad7a04476a914437bb60208`.
Semantic fingerprint: `aefadc062d67aefb3a72840765b50c41930600fc68f7a03744b75e2244dde9c8`.
Exact JSON SHA-256: `e4aeca124aa29c2217857a84ff3d1965f19cfba631a92635807b063c75e5aa18`.
Committed `counts/inputs = 2`, `counts/witness_items = 0` at real block 1;
one source read, one owned-source verification and zero host inscription
extractions. The two decode counters represent existing acquisition/owned-source
stages, not two independent reads. The read-only API receipt confirms the same
revision/output observed through the GUI. Evidence:
`build/flow-final-r8-preview/visible-chrome-evidence/result.json`,
`state-expression.jpg`, `fingerprints.jpg`, `committed-output.jpg` and
`committed-output.txt`.

Visible-download limitation: its download event timed out; the browser tool
then denied access to `chrome://downloads/` under its URL policy. No workaround
was used and no visible Chrome downloaded file is claimed. Exact exported bytes
are proven separately by the actual headless Edge assertion above.

New focused checks pass: registry byte identity and historical profiles
(2.155 seconds); recursive/byte/Brotli work and cancellation plus real-protocol
regression (3.368 seconds); public Bitcoin-events Live/fork/pause/restart/reuse
(10.582 seconds). The five-recipe real-block protocol cohort passes in 30.320
seconds. Its two completion waits use the existing large-output 90-second
helper, replacing a 15-second helper that was too short for this work; production
runtime limits and success assertions are unchanged. JS editor, v1/v2 graph and
eight protocol-definition suites pass. `git diff --check` passes.

The final broader command is
`go test -timeout 30m -json -run '^(TestRecipe|TestIndexRun)' -count=1 .`
with `GO111MODULE=off`, `CGO_ENABLED=0`, using the repository's existing Go tool.
It passes in **937.660 seconds**: **744 named checks** (460 top-level tests),
zero failures and six skips. Five skips are opt-in boundary/measurement/staging
checks; the sixth requires the separately supplied pinned block-908657 fixture.
The real block-792435 protocol cohort passes inside this broader run in 29.660
seconds. Exact output is `build/flow-final-regression-clean.jsonl`; counts,
command, environment and skip reasons are in
`build/flow-final-regression-summary.json`.
The earlier `build/flow-final-regression.jsonl` was intentionally stopped while
correcting test fixtures and concurrent-load timing; it is not a passing receipt.

The implementation boundary remains as recorded above: frozen native sources,
identities and codecs are preserved; native source migration requires an explicit
versioned contract/equivalence proof. Full-chain performance, complete consensus
validation and a positive mainnet validated Parcel are not established. Explorer
redesign and future custom functions are outside the authorized increment.


The final handoff package is `build/portable-v0.8.0-flow-final-r8-handoff`, with
ZIP `build/Gateway-v0.8.0-flow-final-r8-handoff.zip`. It pairs these exact tested
R8 binaries with updated documentation, without rebuilding executable code.
Its separate ZIP/hash receipt is recorded after packaging; the running R8
process and data profile are unchanged. Main, 0.7.9, Render, installed user data and pre-existing
workspace/prototype work remain untouched.


After acceptance, superseded task-owned R7 (PID 11056) and temporary R8 v1 QA
(PID 15336) were stopped through authenticated quit after runtime/PID checks;
both processes are confirmed absent. Their files remain. The current R8
process (PID 22936), earlier preserved first-slice preview (PID 28764), installed
Gateway and unrelated profiles were left alone. Cleanup receipt:
`build/flow-final-r8-preview/superseded-processes.json`.


Final handoff archive verification: all **113 payload files** plus the manifest
(**114 ZIP entries**) match exactly; ZIP CRC checks pass. Only six Markdown
documents differ from the original R8 package. The executable was not rebuilt
and retains SHA-256
`4d29ad765af8b25cf378fbf6de591bb343e336278770859fdefabad6c26ec194`.
Handoff ZIP SHA-256:
`736d379054d1b4f943ae77e62bca22dea216df4143f1fcb806832cf7c4d9a574`.
Verification: `build/flow-final-r8-handoff-verification.json`.
This final self-referencing hash receipt is outside the package's documentation
snapshot. The browser tool kept the working Chrome tab as a deliverable, and
opening <http://127.0.0.1:57818/> in this Codex chat's right panel was queued.

### 2026-11-04 continuation: validated headers and live acquisition

The R8 handoff was a milestone, not completion of the accepted 0.8.0 scope.
Work continues on native source migration, positive mainnet Parcel evidence and
measured executor cost. The separate 0.8.1 interface-modules idea stays deferred.

An additional isolated evidence runtime uses the exact tested R8 executable at
<http://127.0.0.1:63239/> (PID 11308), with its own runtime and profile under
`build/flow-mainnet-r9-evidence`. `scripts/serve-flow-mainnet-preview.py` verified
and copied the portable package and a read-only mainnet header baseline from
`C:/GatewayReleaseBuild/0.7.9/candidate-f63ffeb/build/bootstrap`. It did not open
an installed profile or modify the baseline. Runtime bootstrap checked all
969,480 baseline headers, then checked 5,076 additional headers acquired from
a Bitcoin peer, reaching height 974555. The selected 974,556-header file has
SHA-256 `92ef3d4dc190a557494ab9b5e5d77e0d8044a7ad3c588f386253ccdc2bfcce24`.
Its initial prefix still matches baseline SHA-256
`64889ec9d2d520cb7e8ffef7c4cd30e07bbeb5f53ead05404fac70e66498d467`.
Header synchronization is now paused for reproducible measurements. This proves
header validation and peer-tail acquisition, not full script/UTXO consensus or
full-chain index coverage. Receipt: `validated-header-receipt.json` in that run.

`scripts/test-flow-mainnet-preview.py` exercised actual public API validation,
save, plan, start, output and zero-read reuse against this selected chain:

- Six flows at 792435: input state, Ord reveals/properties/metadata, Districts
  and Parcel candidates. The three Ord outputs each retain 877 rows; Districts
  retain two state entries, and Parcel candidates are covered-empty. The cohort
  used one acquired source, one owned raw verification and zero host inscription
  extractions. Evidence: `protocols-792435-verified/result.json`.
- A separate input-state flow at 974555 fetched its unseeded body live, verified
  it and committed three state entries. Acquisition took 3,578 milliseconds in
  this observation; it is not a throughput benchmark. Evidence:
  `peer-block-974555/result.json`.

Both repeat runs completed with zero source reads. These are bounded custom
outputs, with origin explicitly set to each tested height; no native or missing
prefix coverage is implied. Two earlier harness attempts failed before execution
(noncompact oversized request, then a previously saved ID conflict); their
retained results are not passing receipts. The corrected harness uses compact
JSON and distinct per-evidence-directory IDs.

The previously optional block-908657 fixture was recovered from an earlier
task-owned preview, copied into this isolated evidence directory and matched to
the test's pinned 1,569,487-byte/SHA-256 identity and the validated selected
header. Its ordinary metadata graph passed the same public API workflow with
56 output rows. The exact `2201i0.908657` row reports known CBOR metadata, key
`labitbu`, value
`b1d57d7e45e8bbe30107bb082a374db5a644be0be6b06ab3c604a36b15eaf358`.
It used one source read/owned verification, zero host inscription extractions,
and zero-read reuse. Raw content is retained only in the private build evidence,
not added to the portable package. Receipts: `reference-908657-provenance.json`
and `metadata-908657/metadata-target-verification.json`.

### 2026-11-04 continuation: native District source equivalence

The candidate Standard District writer runs the existing complete
`bitmap-districts-from-bitcoin.json` with owned raw Bitcoin events. A new strict
native proposal adapter is bound to bundle
`10518dffd409df78e71774f168674004d02d595031dd0f3469ba8b6d5d0748ac`.
The complete Standard profile, four physical trees, frozen legacy executable
definition and exact checkpoint/dependency identities are preserved. The current
executable and frozen checkpoint view are separately labelled in the catalogue.
Missing or invalid owned raw bytes fail within the candidate path. Its initial
public activation passed the bounded checks below, then was held after the
resource-acceptance differentials in the following entry. Public execution keeps
the explicitly selected frozen compatibility producer; it is not an error
fallback from the candidate.

The focused native/source/checkpoint cohort passes in 6.503 seconds. It compares
head/page/commit bytes on authentic block 792435, checks old readers and exact
dependency queries, controlled old-prefix continuation/reorg/policy vectors,
source refusal and denied publication. The reviewed public run records one
source read/owned verification, zero host inscription extractions and zero-read
reuse. The existing R8 executable is unchanged and predates this working-tree
candidate. Broader regression and a new executable follow the ongoing complete
inventory work; `080-NATIVE-BITMAP-DISTRICTS.md` records the binding.

### 2026-11-04 continuation: measured allocation reduction

Repeated local measurements on authentic block 792435 identified two allocation
costs: a large interpreter instruction copy escaping through a callback on each
step, and repeated growth of Bitcoin event maps. Execution now uses a stable
read-only instruction reference, and a private event walker accepts final map
capacity hints. Public source fields/order, ownership, program/work accounting
and semantic profiles are unchanged. Retained-map/witness isolation is tested.

Across identical repeated batches, ordinary Ord typed execution changed from
236.90 to 202.57 milliseconds and 372.93 to 209.07 MB cumulative allocations per
block (43.9% less allocation). Bitcoin event generation changed from 73.19 to
47.87 milliseconds and 179.58 to 106.77 MB; fresh District table apply changed
from 338.17 to 266.82 milliseconds and 394.34 to 229.94 MB, with identical roots.
These are one-block local measurements, not peak RSS, acquisition, sustained
chain replay or a full-chain extrapolation. The baseline, raw samples and
profiles are under `build/protocol-performance-20261104`; focused correctness
checks pass in 6.76 seconds, including the real Ord/property fixture, controlled
schema/budget/cancellation cases, old native bindings and legacy metadata 908657.

### 2026-11-04 acceptance gate: larger valid envelopes

Further differential work found two actual acceptance gaps. The legacy extractor
accepts a 3,007-byte script containing 3,000 empty payload pushes; the ordinary
graph exceeds its one-million-work input-event limit. Repeated immutable
`list_append` copies and recursively checks the whole growing prefix, producing
quadratic work. Separately, native raw tag maps can contain more than 64 distinct
tags, while typed object validation/serialization is capped at 64 members.
The native 250,000-payload-item/100,000-occurrence/four-million-witness-byte
bounds do not imply these smaller generic limits.

Therefore the native District transition is **candidate-only**, and native
Lean/Full inventory activation is also held. Their physical-output proofs are
retained; they do not establish equal accepted input domains. The active
compatibility producer, all saved definitions and prior generations remain
available. No candidate error silently switches producer. A separately authored
complete-inventory graph adds diagnostics and native counters without changing
the existing eight graph files. The next required work is efficient generic
collection/token handling and an explicit versioned resource contract, followed
by below-legacy-limit differential checks. Raising one global constant or
resetting cumulative work in a loop is not sufficient.

### 2026-11-04 bounded positive mainnet Parcel

`recipe_parcel_mainnet_test.go` and
`docs/bitmap-evidence/parcel-0-0/README.md` establish a bounded authentic
`0.0.bitmap` result at `1362i0.843701`. The candidate native Bitcoin District
adapter derives `0.bitmap` from its true activation block. The full ordinary
Bitcoin-source Parcel graph and frozen native Parcel JSON produce identical
typed state and proof bytes over the parent's 12-transaction ancestry, including
32 inputs and all four envelopes. The connected-header mode independently
validates 843,702 headers and passes in 12.487 seconds; sparse offline mode passes
in 9.347 seconds. The ten-block detached replay receipt is
`b55d472fb602449fecb28c6e175fa38da1b159cf4955e2413e00073bbe14ab87`.
A changed intermediate selected header is rejected.

The fixture explicitly injects bounded authentic facts at the test boundary.
All production complete-prefix routes and the missing child-height District
checkpoint are rejected. It is positive mainnet policy/proof evidence, not
production-admitted Parcel coverage, a full-chain replay, or activation of the
candidate District writer. The eleven raw evidence blocks total 17,303,589 bytes;
ten are new and the District-origin block was already retained.

### 2026-11-04 bounded continuous public run

The isolated R8 runtime also completed the six-flow cohort continuously over
792435–792442 against validated selected headers. End-to-end elapsed time was
45.407 seconds, including 8.974 seconds acquisition and 25.782 seconds apply.
The receipt records eight source reads, eight owned raw verifications, sixteen
decode stages and zero host inscription extractions. Repeating the same range
completed in 7.140 seconds with zero source reads. At the final block the three
Ord outputs each contain 239 rows, District state has six entries, and Parcel
candidates are covered-empty; these row counts are for the final block, not the
whole range. Evidence is
`build/flow-mainnet-r9-evidence/range-792435-792442/result.json`.

This is bounded acquisition/publication evidence using the existing R8 binary.
It does not cover the later streaming profile, native candidate activation or
full-chain throughput.

### 2026-11-04 explicit streaming profile under review

`gateway-ordered-streaming-v2` adds general list/bytes/group builders and a
syntax-only script token iterator. The iterator checks the complete script
before body effects; builders copy new values and freeze immutable snapshots.
Grouped tags use ordered list entries, preserving the existing 64-member object
limit. Work accumulates across the whole source unit. Old recipes retain their
existing behavior and fingerprints; new fields and operations require explicit
profile selection. `080-STREAMING-RESOURCE-CONTRACT.md` describes the limits and
their scope.

The complete-inventory graph round-trips through the authoring model with its
profile and builder result variables. All eight existing protocol definitions
remain unchanged. Initial independent runtime checks compile and pass; native
physical comparisons and maximal-domain acceptance are still in progress.
Neither inventory nor District native activation is authorized by these initial
results. Ord identity, parent replay and same-transaction relationship policy
also have remaining legacy derivation entrypoints under audit.

### 2026-11-04 active ordinary native inventory and District producers

The complete inventory source and Standard District writer are active in the
working tree. The inventory program is
`f7038f77218ed6b7986d2a69ae0f5973185f697ec775a2fa84af638f1bbf93d7`,
with bundle `c0d565597cdcb627f76c55ac05ae977d4361ad2132903ee7be0fd46651a6cbdf`.
The new District v2 composition binds
`5e5ce7f47a021071830e1bed2ea74d98a3f0b667bc186904f55a31cc92a90111`.
All eight original protocol documents are unchanged; the two new v2 documents
make ten. Catalogue defaults expose current source execution while retaining
frozen projections and exact old checkpoint identities.

The active focused cohort passed in 18.864 seconds before source projection.
It includes one-source District + Lean publication/reuse with zero host parser
extractions, raw ownership, receipt reuse/cancellation/current verification,
exact native Lean/Full file and locator-prefix parity, continuation/reorg, and
Sat complete-inventory authority. Later private projection wiring initially had
a first-use initialization-order panic; it was corrected before its regression.
That later projection and broader caller evidence is recorded separately.

Individual native admission extrema passed in 40.022 seconds; the combined
4,000,000-witness-byte / 250,000-field-push / 100,000-occurrence block passed in
23.057 seconds. Accepted inventory digests exactly match the frozen oracle;
one-over cases return no result/receipt. These are controlled policy vectors,
not consensus or full-chain throughput evidence. Summarized captured outputs,
commands, counts and pins are under `build/streaming-v2-evidence/` in
`inventory-boundaries-summary.json` and `active-integration-summary.json`.

The context dispatcher owns raw bytes before issuing or reusing compatible
inventory authority and never falls back on execution failure. Explicit stored
compatibility adapters and detached replay retain their frozen oracle/policy
paths. Native rule/profile hashes, stored generations and old reader authority
are not relabelled. The R8 portable preview predates this activation.

### 2026-11-04 active caller and Sat recovery validation

The broader active-caller cohort passes all 30 tests in 324.511 seconds, including
Sat recovery rotation, restore/replay and deep failure. Two additional checks
pass in 1.251 seconds for owned-inventory admission and cancellation during
placement inventory acquisition. Production callers use the context dispatcher;
controlled decoded-only policy fixtures supply frozen inventory explicitly.
Failed initialization-order and unsupported synthetic-source runs are retained
alongside the corrected results in `build/streaming-v2-evidence`.

Private source projection preserves the complete inventory digest and all
work/charge counters while reducing allocated bytes on block 792435 by 28.29%
(207,601,709 to 148,871,389 bytes per block). No throughput improvement is claimed:
observed timing ranges overlap and vary. Public placement and same-transaction
graphs are being validated; cross-transaction parent replay still has frozen
FIFO, fee and relationship policy that must migrate with its verifier. These
checks do not establish a completed parent-proof migration or a new executable.

The connected-fixture follow-up passes three top-level / 15 named checks in
33.111 seconds: all twelve public protocol documents pass normal Go admission,
the authentic block-908657 metadata fixture passes, and the bounded positive
Parcel fixture passes against the independently checked 843,702-header prefix.
The latter still injects bounded facts and refuses production complete-prefix
routes. See `protocol-mainnet-admission-summary.json`. A separate manifest
comparison confirms all eight original protocol files remain byte-identical to
the R8 handoff (`original-protocols-parity.json`).

### 2026-11-04 ordinary parent composition and v4 migration

The public controller, generic chain-evidence transport/imports and admission
cohort passed 53 named checks in 10.617 seconds. The first combined v4 cohort
then passed 26 named checks and failed one pipeline fixture assertion in
156.906 seconds. The fixture had cleared the required private raw-integrity
flags; its correction preserves integrity admission while mutating decoded
fields and selected-chain hints. A corrected combined run was pending at this
receipt; later focused results are recorded below and do not relabel this run.
The failed run is retained as `parent-v4-integration-first.jsonl`.

Within that run, v4 production/owned reopen passed in 136.46 seconds, including
the 36.14-second public point-to-producer-to-owned-import subtest. Negative
local-key authority and independent complete Raw audit passed in 0.31 seconds.
These are uncached correctness checks, not throughput measurements. A bounded
process-local successful-verification cache has since been added for validation;
hits still hash exact owned raw bytes and recheck every selected anchor and
negative installation key. Explicit full-interval audits remain uncached.

The separate v4 ID/profile and frozen-reader cohort passed in 2.145 seconds.
The old profile remains
`b321d48429c33dc20cec4e495365c40d979edebd052314ae7a4fe6bee9444221`;
the current profile is
`1d00c992d58b15a9c5798088713283d9a1b89917011ff2939fa745d75b97bceb`.
Its ordinary policy fingerprint is
`12a6f9b278ba5d445d674629d7b90e14c3c681f569ae4381e9b46461ce5bf0a2`.
The new three full Parcel documents and all seventeen public documents pass
JavaScript round-trip and unchanged structured request limits. At that receipt,
native v4 full producer, lifecycle, broader regression and fresh portable
validation remained; the following focused receipt updates the first two.

The current-ID help/transport/timeline/workspace checks pass, as do headless
dependency setup, legacy-option preservation, Parcel start choice and Live setup.
These component checks do not validate the old R8 binary against new sources.

### 2026-11-04 focused current parent, native v4 and lifecycle receipt

The current working-tree Parcel writer is
`bitmap-parcels-standard-v1-replay-v4`. Its complete Bitcoin-byte composition
uses the versioned ordinary parent pipeline and schema-4 owned proof receipts.
The old `bitmap-parcels-standard-v1-replay` generation retains its exact v3
identity and readers; current execution does not adopt, append to or rewrite it.
External inscription-ID normalization remains an explicit compatibility codec;
declaration, placement, fee and relationship decisions execute public graphs.

Completed focused evidence under `build/streaming-v2-evidence/`:

| JSONL receipt | Passed tests | Package time | What this establishes |
| --- | --- | --- | --- |
| `parent-pipeline-current-final.jsonl` | 12 top-level / 87 named | 56.917 s | Owned bounded mainnet parent pipeline and current parent browse; exact request/template/source/endpoint and intermediate-stage binding checks; ordinary declaration and external-query cases; lazy fee-origin errors; checked-demand raw ownership; separate current/v3 identities. |
| `parcel-v4-native-focused-2.jsonl` | 10 top-level / 16 named | 3.533 s | Three provider bindings, ordinary selection and lazy lookup differential, controlled physical row/tree comparison, v3 file isolation, pending/raw/cancellation fences, authentic block-792435 source ownership and native reopen. |
| `parcel-v4-lifecycle-third.jsonl` | 12 top-level / 30 named | 17.511 s | Current Live publication, missing-source recovery, unchanged-evidence suppression, pause/resume, shorter selected-chain rollback and restored extension, finite Out, publication fences, validated-only behavior and proof-route consent. |

The first native physical run (`parcel-v4-native-focused-1.jsonl`) failed all
three provider comparisons because its controlled helper omitted the exact
District dependency commitment from the proposed head and block row. The helper
was corrected; production policy was unchanged. The first lifecycle run exposed
a real missing selected-tip boundary in Bitmap recovery. The second recovered
the shorter chain but exposed stale in-memory Parcel coverage while the
asynchronous lane revalidated the restored block. Tip-aware recovery now refuses
missing/invalid headers within the selected chain and rechecks the tip at
publication. Successful reconciliation updates durable progress before a lane
starts and invalidates obsolete proof observations. The third run passes those
regressions, including absent-checkpoint clearing and zero host inventory
extractions. Both failed lifecycle JSONL receipts remain retained.

The Live fixture uses genuine genesis/block-one bytes at explicitly controlled
local protocol-height slots. It proves scheduler and recovery behavior, not
authentic mainnet heights. Native physical policy vectors and the bounded
positive mainnet ancestry also have separate roles: neither supplies the missing
production complete District/proof prefix. No full-prefix Parcel coverage,
full-chain throughput or complete Bitcoin consensus validation is claimed.

`full-engine-v4-regression-first.jsonl` is still running as this update is
written and already contains failures; it is not a passing receipt. In
particular, frozen canonical/development Sat-provenance fixtures were found to
depend on implicit parsing of decoded-only synthetic blocks. Their explicit
frozen-inventory fixture corrections await a new test snapshot. The wider run
also found current producer tests supplying synthetic bytes where their intent
was scheduling or saved-state inspection; their fixture corrections retain the
current v4 IDs and public raw admission.

Within that still-running package, the bounded v4 producer/owned-reopen test
passed in 104.45 seconds, including public point production and owned import
(32.98 seconds), detached intermediate-edge/outcome tampering, candidate
endpoint/version checks and reorg refusal. The negative local-authority/full-Raw
audit test separately passed in 0.12 seconds. One recorded pipeline took
6.840 seconds; cold reopen took 5.674 seconds and same-process cached reopen
236.240 milliseconds. Both reopen paths reread and hash owned bytes and fence
selected anchors; these are bounded correctness-run observations, not a quiet
benchmark or a throughput claim. The retained eleven-block receipt is
`b528675c76e12562646260db0740c6c767c2d91588c165740bfb6dc6684e6c69`.
Its log's `policy=e894d7886f59a6cbe82c0a24d211d73c2dd554957e1c4e93360450d91a1875ac`
is the full pipeline-binding digest, not the structural policy fingerprint
`12a6f9b278ba5d445d674629d7b90e14c3c681f569ae4381e9b46461ce5bf0a2`.
The future test label now makes that distinction explicit.

These individual passes do not erase package failures or establish later cache
hardening not exercised by this compiled snapshot. Fresh packaging and visible
validation remain separate work; the R8 executable predates this migration.

### 2026-11-04 completed broad Go snapshot and corrective follow-ups

`build/streaming-v2-evidence/full-engine-v4-regression-combined.json` records
the latest outcome for every named test across the broad snapshot and two
corrective focused runs: **1,974 passed, 28 skipped, no remaining failures**.
The top-level subset is **1,061 passed and 28 skipped**; named counts also
include nested subtests. This is a combined evidence record, not a second clean
full-package run. Follow-ups compiled the corrections and additional authority
tests; tests outside their selection retain their original snapshot result.

All three original logs remain under `build/streaming-v2-evidence/`:

| Receipt | Package time | Named outcomes | Top-level outcomes |
| --- | --- | --- | --- |
| `full-engine-v4-regression-first.jsonl` | 2,445.993 s | 1,783 pass / 90 fail / 28 skip | 954 pass / 68 fail / 28 skip |
| `full-engine-v4-followup-first.jsonl` | 593.373 s | 232 pass / 7 fail | 112 pass / 4 fail |
| `full-engine-v4-followup-final.jsonl` | 16.104 s | 7 pass | 4 pass |

The first run remains a failed run, and the first follow-up remains a failed
run. The final follow-up covered the three remaining sparse-export fixtures
(`TestIndexExportPinRejectsRemovedSparseMembership`,
`TestIndexExportIntegrationCoherentFullBrowseOverridesLeanRangeOnce`, and
`TestIndexExportIntegrationConflictingBrowseOccurrencesFailClosed`) plus
`TestInscriptionFanoutRespectsAdmittedStart079`. Their previous failures and
corrected outcomes are both retained. Skipped tests include opt-in populated,
measurement, stress and process fixtures and intentionally gated peer features;
the report lists all 28. A skip is not a pass. In particular, the opt-in inventory
maximum-domain suite was skipped in this broad selection; its earlier explicit
individual/combined boundary evidence remains the applicable receipt.

The fixture corrections retain the intended contract of each test:

- Synthetic saved Bitmap/Sat, inscription recovery/numbering, sparse positional
  IDs, export and peer-security fixtures now supply frozen complete inventory
  explicitly at their private prepared boundary. Existing heads, native codec
  bytes, continuation, corruption, disclosure and cancellation assertions stay
  in place. Current production ingestion still requires owned raw evidence and
  has no fallback to decoded-only fixtures.
- Current ingestion and cached-identity tests use pinned authentic raw bodies
  (including 792435 and 843701) where raw admission is the subject. Scheduler
  tests using genuine genesis/block-one bytes at controlled eligible heights
  label those local slots explicitly; they do not claim authentic inscriptions
  at those mainnet heights. Bitmap-only ingestion still proves that Off global
  inscription stores remain absent, then that explicit arming retains the full
  inventory rather than only Bitmap claims.
- Shared-source assertions now count the applicable one or two owned source
  verifications and zero host inventory extractions. CLI/API plan comparison
  uses the same JSON wire round trip, preserving every field while ignoring
  embedded-document source whitespace. Independent forwarding requests receive
  independent bounded deadlines instead of sharing an exhausted build timeout.
- The last sparse-export corrections construct the same requested Lean/Full
  saved payloads with explicit frozen inventory. Membership removal and
  conflicting-occurrence rejection remain unchanged. The final fanout fixture
  preserves its admitted-start and Off controls.

The final authority/cache/cancellation evidence is in
`full-engine-v4-followup-first.jsonl`:

| Test | Time | Checked boundary |
| --- | --- | --- |
| `TestParcelReplayV4MainnetProducerAndOwnedReopen` | 109.90 s | Authentic bounded ancestry, public point production and owned import (30.74 s), cold/warm owned reopen, provider/source/template and intermediate placement/start/outcome tampering, endpoint/version checks, selected-anchor replacement and a second fence on warm cache use. |
| `TestParcelReplayV4NegativeLocalAuthorityAndFullAudit` | 0.16 s | Omitted sparse evidence stays unknown; foreign/missing installation keys and forged or replaced attestations fail; explicit complete Raw audit remains independent; cancellation is preserved. |
| `TestRecipeParentV4NegativeAuthorityCacheAndPublication` | 34.00 s | `remove_cache_hit`, `remove_publication`, `rotate_cache_hit`, `rotate_publication`: imported negative authority is rechecked after a successful read, and changed key authority cannot publish a new table head. |
| `TestNativeParcelBitcoinNegativeAuthorityPublication080` | 66.02 s | `unchanged`, `remove`, `rotate`, `parent_anchor`, `outer_guard`, `cancel`: the actual native head writer rechecks staged proof authority after `BeforeParcelHead`; refused cases preserve both durable and in-memory heads, while unchanged authority succeeds. Evicting the verification cache does not trigger cold replay at publication. |
| `TestNativeParcelBitcoinParentAuthorityReadBinding080` | 20.00 s | `endpoint`, `state`, `receipt`, `provider`, `generation`: a mismatched completed read cannot register native authority. |
| `TestParcelReplayV4MetadataPostIOCancellation` | 0.07 s | `new_file` and `existing_file`: cancellation after completed metadata I/O is returned even when immutable bytes already exist; completed I/O does not return usable authority after cancellation. |

The direct native Parcel gap is closed by registering every completed v4 parent
read, including rejected relationships, and composing a final authority check
with the existing publication guard. The check re-owns receipt/raw/attestation
bytes, checks exact provider/endpoints/policy and live selected anchors, and
compares both the completed authority fingerprint and local-authority mode using
the actual installation key. It performs no cold pipeline replay or interval
scan inside the final guard. Lock order is unchanged: the final guard runs after
the test hook and source/head checks, before the checkpoint write lock. This is
a final recheck, not an atomic installation-key/header lease through the write.
Frozen v3 readers, receipt bytes, profiles and native bundle hashes are unchanged.

The imported/native removal and rotation tests use a clearly labelled controlled
local evaluator statement over authentic endpoints, with a real ordinary
rejected result and owned receipt. They do not establish an authentic mainnet
negative or a completed production scan. These correctness-run durations are not
quiet benchmarks, full-chain throughput or complete-prefix Parcel acceptance.

`original-protocols-parity-final.json` independently compares the current tree
with preserved `portable-v0.8.0-flow-final-r8`: all eight original public JSON
files have `same: true`, with their exact SHA-256 values recorded. The current
catalogue has seventeen documents. The originals are Ord reveals, metadata and
properties, Districts, Parcel claims, and the retained-Raw/TX-locator/TXIO-link
Parcel variants. V2/v4 additions do not rewrite those saved documents.

That Go receipt did not yet include current executable evidence. The later R10
package, bounded native execution and browser failure are recorded below; they
do not change the Go run history. R8 evidence remains historical. Production
complete-prefix Parcel coverage, full-chain performance and release acceptance
remain separate from these development checks.

### 2026-11-04 R10 native executable receipts and browser readiness correction

`build/portable-v0.8.0-flow-native-v4-r10` is a completed local development
package from dirty source based on
`09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`. Its executable SHA-256 is
`bff184be50256f19687f7faf1879caa737fe4a236d70b5debe95ab0b45b7fc28`.
The manifest records 123 payload files; the ZIP has 124 entries including the
manifest, and the package contains all seventeen public protocol documents.
Installers and updates are disabled. This source label is not a clean committed
release or a replacement for preserved R8/0.7.9 artifacts.

Two actual-process receipts pass against that exact executable:

- `build/flow-native-v4-r10-mainnet/native-792435-792442/result.json` exercises
  public native Standard District and Lean inscription indexing from the real
  District origin through eight authentic blocks, 792435–792442. At 792435 it
  checks one District candidate/winner, 877 inscription occurrences and 3,139
  Bitcoin transactions. The earlier custom District graph's two state entries
  are one candidate and one winner, not two native winners.
- `build/flow-native-v4-r10-native-api/result.json` checks current-v4/frozen-v3
  profile separation and inspect-only v3 behavior, unchanged six District and
  seven Parcel rules, refusal of unsupported native profile creation/editing
  and old/custom/Chain execution, explicit Parcel evidence-route selection,
  missing-prefix refusal and District origin admission. Its isolated offline
  genesis-only authority does not prove Live operation, source-gap retries or
  positive native Parcel coverage.

The native mainnet process ran with retained validated headers through 969479
and outbound networking disabled. Its publication/reuse observations are:

| Native public run | Wall time | New source reads / owned verifications | Host inventory extractions | Result |
| --- | --- | --- | --- | --- |
| First block 792435 | 4.031 s | 1 / 1 | 0 | Both native consumers complete at 792435. |
| Reuse 792435 | 0.484 s | 0 / 0 | 0 | Both commitments unchanged; one reused block per consumer. |
| Extend through 792442 | 19.344 s | 7 / 7 | 0 | Both consumers add seven blocks and reuse the first. |
| Reuse 792435–792442 | 0.484 s | 0 / 0 | 0 | Both final commitments unchanged; eight reused blocks per consumer. |

The first-block District/inscription commitments are
`7201d50e0a555d88681d65be800266eb60fc2ee2a1a35975c052a2efbefdca98` and
`d9d9ab9534f2aead0285f8798990df31eb9d1d74c0db29933ffec484c2372ffa`.
The final range commitments are
`464fc19fb58c787b282f86faadb48a693fe753aa19cc24ee635a28fc1fd5e6cf` and
`5b2d317f131d04d6992756579fb9dd5400432f01fe42366ade8d790a716f8b64`.
The receipt also records current-v4 missing-prefix refusal and legacy-v3
execution refusal. Both Parcel generations remain unbuilt with empty read-only
views in this profile. This confirms their refusal boundary, not a production
Parcel proof prefix or positive Parcel coverage. Saved v3 receipt compatibility
continues to rely on its separate Go evidence. Selected headers/raw integrity
and this bounded timing do not establish complete Bitcoin consensus or
full-chain throughput.

The first R10 basic flow browser attempt remains a **failure**. Evidence is
`build/flow-native-v4-r10-preview/browser-evidence/failure.txt` and `failure.png`.
After selecting the saved track and entering output height 1, the panel showed
`Load the saved recipe definition before reading output.` The failure was
reproduced deterministically: `loadDefinition()` disabled Read while awaiting
the full definition, but an input event called `invalidate()`, which enabled
Read unconditionally. The premature read made no output request, and its error
text remained after the definition arrived. This was a product readiness race,
not missing committed output or a reason to insert a timing sleep in QA.

The working-tree correction changes only `invalidate()` readiness to
`query.disabled = !selected()?.recipe?.source`, preserving the other existing
UI edits and identity/epoch guards. The new
`scripts/test-index-recipe-tracks-readiness.js` passes, covering summary-only
selection, height/revision/fingerprint/filter edits during a pending load,
matching detail followed by a real mocked output read, stale selection and
deselection responses, failed detail and mismatched identity. The unchanged
`scripts/test-index-recipe-tracks.js` also passes. Their observed process times
were 2.22 s and 2.05 s. These Node checks do not retroactively make R10's failed
browser run pass.

R11 is being built with that UI correction; no R11 build, smoke, custom-flow or
browser result is claimed at this update. Root handoff and successor executable
QA will record their own receipts. The R10 native/API passes, R10 browser
failure, working-tree fix and pending R11 validation remain distinct evidence.

### 2026-11-04 public inventory row-key correction and current V4 repin

This receipt supersedes the earlier working-tree pins for complete inventory and
current V4 Parcels. Earlier pins and R10/R11 results remain historical evidence;
this is not a new executable receipt or a fresh full-package Go rerun.

The actual R10 custom API run in
`build/flow-native-v4-r10-mainnet/flows-792435-792442/result.json` remains failed
(`complete_with_errors`). At 792435, saved `ord-inventory-from-bitcoin` proposals
failed with `sparse proposal key differs from its typed row`. The graph declared
the diagnostics table key as text `ordinal` but omitted that field from the
diagnostic value. Native inventory comparisons did not exercise this separate
public sparse-row contract. The other eight custom consumers completed their
bounded range; their success did not make the inventory consumer complete.

The ordinary graph now emits the exact text ordinal in each diagnostic object,
and the native converter checks its type and equality with the proposal key.
The generic sparse writer and its key-validation rule are unchanged. No parser
shortcut, execution-budget increase or automatic migration was added.

`build/streaming-v2-evidence/inventory-ordinal-fix/summary.json` records the
corrective runs. Times below are the Go package's printed times; JSON event
elapsed times differ by a few milliseconds.

| Log in `inventory-ordinal-fix` | Package time | Top-level / named passes | Failures / skips |
| --- | --- | --- | --- |
| `public-first.jsonl` | 11.906 s | 4 / 7 | 0 / 0 |
| `max-domain.jsonl` | 83.557 s | 1 / 10 | 0 / 0 |
| `focused-final.jsonl` | 107.348 s | 35 / 136 | 0 / 0 |

`TestRecipeInventorySparsePublicMainnetPersistence` saves and runs the real
public recipe at authentic block 792435, then reopens it through a fresh app and
paginates every persisted row: 877 reveals plus 4,016 diagnostics, 4,893 total.
It compares the complete diagnostic fields and ordinal keys with the frozen
oracle. First use performs one source read/owned verification and zero host
extractions; reuse performs no new source read. The selected header is installed
in an explicitly bounded test slot, not claimed as an imported complete header
chain. Missing, different and non-text diagnostic ordinals are separately
rejected. The persisted unit is
`fb923db4bb1fc685b757ec0b324e140b944a8d8a3869f326b9932622d250ae8c`.

The maximal suite has nine subcases, including the existing witness, payload,
distinct-field, occurrence and combined maxima and their rejection cases. The
new exact 4,000,000-byte witness vector produces 571,423 diagnostics and zero
occurrences. Ordinary evaluation takes 14.420 s in that correctness run and
matches the frozen digest
`2875f4af4d11ba556aee45fdb0c7ff91e309687be0bd3bf293dc4ea14e3dc811`.
These are controlled maximal scripts with unchanged budgets, not full-chain
throughput or authentic mainnet negative-attestation evidence.

The final cohort also passes native inventory bytes/legacy continuation,
District policy/physical/source parity, all three Parcel provider bindings,
ordinary selection/read ordering, physical rows and V3 isolation, real raw
ownership/reopen, public protocol admission and the ordinary parent pipeline.
It reruns V4 producer/owned reopen (50.25 s), native negative-authority publication
(22.38 s), authority read binding (5.91 s) and metadata post-I/O cancellation.
The removal/rotation, selected-anchor, outer-guard and cancellation checks retain
their earlier controlled-evidence and final-recheck boundaries; this run does
not add a production negative scan or complete Parcel prefix.

Current reviewed identities are:

| Contract | Current SHA-256 |
| --- | --- |
| Inventory JSON | `9f5a06a7b7700e2379875c9dae8458547f43f490d2237b3eb139037ef55ee71a` |
| Inventory ordered program | `692ad5370b984415c4efefccebdcf8095bc624ea9f8ae7807c753820bbfc1525` |
| Inventory native bundle | `9fdca1c36a1e6317f778c76add2d69b5f2d8c554248a3809fac4b3482e83fcac` |
| Ordinary parent pipeline policy | `31c6811a881cc38568d71e9ecee93735043de04488c254d0cd2dd16ab7b1aca2` |
| Current V4 Parcel profile | `b99488c66163ddcc120f4bab2ca03e7be521ee3beecb234b1796d4f72960a19a` |
| Current V4 Parcel native bundle | `e141e995e4a20d3bcdc5192f5a33e319f0a132767fbde2529b9e104794f73316` |
| V4 retained-Raw program | `650d54003af52e8a28328276465766562c3d6b0e33293c8917b03f35980c166d` |
| V4 TX-locator program | `bed16f1196477da7c38b9175823f0ec493b4c461a49a87e7225d2f0270059ae1` |
| V4 TXIO-link program | `6450ea0343351c40d855d3baf33810077d0d029659e89beea1e8f7becc306a27` |

The complete current parent lookup semantic hashes are in `parent-lookups.json`;
their revisions, providers, keys and value types are unchanged. The three V4
documents differ from packaged R10/R11 only in the parent semantic hash at the
definition lookup and its editor node. Their diagnostics-disabled producer logic
and native physical row codec are unchanged. Bitcoin source, parser and
streaming execution profiles remain unchanged; catalogue executable-program
hashes and the combined native bundle change because the parent policy binding
changes. Native physical parity still passes. This is a new authenticated
current profile, not a claim that the old V4 profile is interchangeable.

`TestBitmapParcelV4InventoryRepinRejectsPreviewBindings` passes (0.08 s): all
three old R10/R11 semantic bindings are rejected rather than treated as V3,
current bindings authenticate, and a self-consistent old preview checkpoint
with its exact old profile is refused without rewriting it. Frozen V3 bindings
remain accepted under their original identity. The parent pipeline test also
rejects the old R10 inventory JSON/program/bundle with either the current policy
or the old policy. Old preview receipts cannot be relabelled under the new
binding; there is no automatic data conversion or resume alias.

`v4-repin-byte-compatibility.json` verifies all eight original public documents
against preserved R8 and all 27 frozen builtins against R11. All are byte-exact.
Only complete inventory and the three current V4 documents change among the
seventeen public protocols. `generator-idempotence.json` checks a second
generation leaves all seventeen stable;
`build/streaming-v2-evidence/r12-v4-lookup-only-delta.json` supplies an independent
R10 comparison. The unchanged V3 profile remains
`b321d48429c33dc20cec4e495365c40d979edebd052314ae7a4fe6bee9444221`.

Failure history is retained: `binding-first.jsonl` is the new test helper's
`int64`/`uint64` compile mismatch, corrected in the test; `binding-second.jsonl`
rejects the previous inventory bundle pin; `parcel-binding-first.jsonl` rejects
the previous Parcel bundle pin before explicit review and repinning. None is
relabeled as a passing run. Root's updated flow-program, streaming-profile and
all seventeen protocol JavaScript checks pass in the `native-v4-r12-*-js.log`
receipts. R12 packaging and actual-process/browser acceptance are separate work
and are not asserted by this source correction receipt.

## R12 compiled process and authentic mainnet acceptance — 2026-11-04

The corrected executable completed the process checks below before the usage
interruption. The saved results and terminal logs were inspected on resumption;
the completed runs were not restarted. All five receipts bind executable SHA-256
`0efbc2e45b27eab922ac7d6c286afc7e7a8d9b57bcdae200b7b8548f5aa2519b`,
from dirty source `09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`.
`build/streaming-v2-evidence/native-v4-r12-process-mainnet-audit.json` records
their exact file hashes, checks and compact run summaries. This is actual
compiled-executable evidence after the diagnostic-ordinal correction, not a
relabeling of the preserved R10 failures.

| Receipt | Completed result |
| --- | --- |
| `build/flow-native-v4-r12-native-api/result.json` | PASS: four check groups and 75 calls verify current V4 versus frozen V3 identities/schema/policy, unchanged six District/seven Parcel published rules, old/gated execution refusal, exact origin and missing-prefix refusal. This genesis-only API fixture does not itself prove mainnet indexing. |
| `build/flow-native-v4-r12-smoke/smoke-results.json` | PASS: 26 definitions validated/saved, 23 executed in the genuine block-one fixture, and all 11 execution/reuse/restart groups complete. Three full V4 Parcel definitions are admission-only here because the profile has no native District checkpoint. Exact committed outputs survive process restart; all three post-restart cohorts read zero sources. No unexpected UTXO, Sat-state or spender head exists. |
| `build/flow-native-v4-r12-mainnet/native-792435-792442/result.json` | PASS: native Lean inventory and Districts publish block 792435, extend through 792442 and reuse both ranges without source reads or changed commitments. Current V4's missing production proof prefix is refused; V3 remains nonbuildable and inspect-only. Neither Parcel view gains native coverage. |
| `build/flow-native-v4-r12-mainnet/flows-792435-792442/result.json` | PASS: all nine saved custom recipes complete the eight authentic blocks and zero-read reuse, including corrected sparse inventory and all three current V4 variants with their exact retained native District dependency. |
| `build/flow-native-v4-r12-mainnet/flows-908657/result.json` | PASS: inventory, metadata and properties execute authentic block 908657, retain covered outputs and reuse without another source read. |

The mainnet profile independently validated its release header baseline through
969479 (969,480 headers) and remained offline. No synthetic header authority,
native checkpoint or complete Parcel prefix was injected. Native first-block
results are 877 inscription occurrences, 3,139 transactions, one District winner
and one candidate. These counts describe 792435 only. Both native checkpoints
reach 792442 after the continuation, and the repeated range keeps their exact
commitments.

| R12 run | Elapsed | Source reads / owned verifications / host extractions |
| --- | --- | --- |
| Native first block 792435 | 13.703 s | 1 / 1 / 0 |
| Native first-block reuse | 1.515 s | 0 / 0 / 0 |
| Native continuation 792436–792442 | 22.250 s | 7 / 7 / 0 |
| Native full-range reuse | 0.922 s | 0 / 0 / 0 |
| Nine custom flows, 792435–792442 | 249.531 s | 8 / 8 / 0 |
| Nine custom flows, range reuse | 45.000 s | 0 / 0 / 0 |
| Three custom flows at 908657 | 12.094 s | 1 / 1 / 0 |
| Three custom flows at 908657, reuse | 7.578 s | 0 / 0 / 0 |

The nine-flow cohort comprises input state, complete inventory, metadata,
properties, District-v2, Parcel claims, and retained-Raw/TX-locator/TXIO-link V4
Parcels. Its queried outputs are at **792442**, not range totals: 3 input-state
entries, 3,549 inventory rows, 239 metadata and 239 property rows, 6 District
state entries, and zero entries for Parcel claims and each V4 Parcel variant.
Six District state entries do not mean six native winners. Covered-empty custom
Parcel tables are not positive native validated-Parcel coverage. At **908657**,
the saved inventory has 5,505 rows; metadata and properties each have 56 rows.

The block-one smoke has 1,873 recorded API calls. Its 14-recipe cohort takes
81.375 s with one shared owned source read, then 28.703 s for zero-read reuse
and 31.187 s for zero-read reuse after process restart. The harness keeps the
explicit 120 s request and 300 s run limits; the slowest completed API call is
29.985 s (`run/start`). Earlier 30/90-second harness timeouts and the corrected
sparse `row_count` assertion remain in their separate R10 failure directories.
These observed latencies are not a performance acceptance or full-chain
throughput claim.

No production complete-prefix or positive native Parcel acceptance is claimed.
Selected-header/raw integrity checks are not complete Bitcoin consensus
validation. Authentic bounded positive parent proof and controlled negative
authority/key-rotation fixtures retain their separate Go evidence. Current
browser completion, the resumed user-facing preview and final handoff packaging
are recorded separately from these completed process receipts.

### R12 browser completion and preserved-profile reopen

The four browser receipts under `build/flow-native-v4-r12-preview/` now pass:

- `browser-evidence/result.json` records 13 checks: graph edits/ports, invalid-save
  fencing, selected outputs/undo, dragging, server validation, immutable saved
  round trip, exact JSON export/import, definition-versus-coverage separation,
  maximize, track/Arm, reviewed Start and GUI output. The genuine block-one run
  uses one source read/owned verification and zero host extraction, then shows
  two committed output rows containing the real coinbase value.
- `program-browser-evidence/result.json` admits all 47 native/core/protocol graph
  families and has no page errors. The GUI-edited increment of two yields
  `inputs = 2` and `witness_items = 0` from real block one, with one shared owned
  source. It covers composition, large structured Parcel saving, exact stored
  bytes/download/import, CBOR/Brotli named ports, shared inputs and the streaming
  inventory starter. The committed-state GUI also exposes reviewed rebuild and
  hides sparse range export for ordered `bitcoin.events` recipes.
- `sink-browser-evidence/result.json` reconstructs the Coin `prevouts` and Sat
  `identities`, `lost` and `incarnations` declarations through the actual editor,
  preserving their executable identities. Page errors are empty and
  `indexingStarted` is false; this is authoring/admission evidence.
- `visible-chrome-evidence.json` verifies the saved input-state output in actual
  visible Chrome after profile reopen: two entries, `inputs = 2`,
  `witness_items = 0`, matching checkpoint
  `66fcfcc7821379d3aa88bab6a10160f78d8ee7dd9739719ec6a2af3d8e85cac1`,
  reviewed-rebuild control present and sparse export absent. This visible check
  queries existing committed output; headless tests provide the separate
  authoring/reviewed-execution/download evidence. It starts no extra run.

Both R12 profiles were reopened after the interruption without replacing any
original evidence, reseeding data or rerunning the completed suites:

| Current isolated preview | Current PID | Preserved original PID | Reopen receipt |
| --- | --- | --- | --- |
| <http://127.0.0.1:49213/?resolve=indexes.gateway> — block one | 27260 | 28448 | `build/flow-native-v4-r12-preview/preview-resumed.json` |
| <http://127.0.0.1:51176/?resolve=indexes.gateway> — bounded mainnet | 29780 | 13784 | `build/flow-native-v4-r12-mainnet/preview-resumed.json` |

The reopened mainnet process uses the original R12 runtime/executable and
profile, hidden/background/no-tray mode and its prior loopback port. Its new
`process-resumed.log` and receipt preserve `process.log` and `preview.json`.
Executable SHA and authenticated ping PID match. Networking, Core, Core
mounting, serving, sharing, LAN discovery and update checks remain disabled.
Normal startup reports ready with 969,480 stored headers through 969479,
paused/offline, and bootstrap `skipped` for the existing validated profile.
That is ordinary stored-profile reuse, not injected authority or a claim that
the initial baseline was newly imported again. The original mainnet receipt
retains the completed initial validation. Final handoff packaging uses this
same tested executable and is recorded separately.

The handoff destinations are
`build/portable-v0.8.0-flow-native-v4-r12-handoff` and
`build/Gateway-v0.8.0-flow-native-v4-r12-handoff.zip`. Their final external hash
receipt is `build/streaming-v2-evidence/native-v4-r12-handoff.json`; an archive's
own hash is not embedded in the documents inside that archive.

## Post-R12 bounded native lifecycle corrections — 2026-11-05

The superseding source-level receipt is
`build/streaming-v2-evidence/lifecycle-r13/final-lifecycle-receipt.json`.
Earlier failures and receipts remain intact. A nonempty shared Live test first
reproduced native Inscriptions retaining height 792436 after the authenticated
selected tip, District and saved inventory shortened to 792435. Separate public
native runs then reproduced the same unavailable-anchor failure for TX ID
Locators and TXIO at genuine block one. These are confirmed defects, not the
earlier unverified residual suspicion.

`reconcileNativeSelected` now distinguishes heights above an authenticated
shorter tip from missing evidence within that chain for Inscriptions, its
private conventional-ID locator, TX ID Locators and TXIO. It rechecks the tip,
publication consent and cancellation before replacing the durable head, and
retains immutable batches. Raw's reviewed reconciliation and Sat's own rollback
remain unchanged. The private locator is governed by its admitted Inscriptions
owner and optional-ID choice. Its selected frontier and exact source commitment
must match before another native append. Fresh paired heads and exact saved
reuse are allowed; missing, orphaned, lagging or differently bound optional
output requires explicit repair. Users can disable Conventional IDs to continue
or explicitly rebuild saved Inscriptions with IDs enabled; resume neither
adopts orphan commits nor silently backfills history.

| Receipt under `build/streaming-v2-evidence/` | Result and scope |
| --- | --- |
| `lifecycle-r13/selected-anchor.jsonl` | Preserved pre-fix nonempty Live failure, 130.637 s; native inventory could not rewind above the shorter selected tip. |
| `post-r12/registry-lifecycle-consent-v3-v3.jsonl` | PASS, 9 top-level / 29 named, 222.293 s. Includes nine selected-authority guard cases, seven optional-locator recovery cases and the nonempty shared Live/restart test. |
| `post-r12/registry-native-shorter-probe.jsonl` | Preserved reproduction: both TX-locator and TXIO shorter-tip subcases fail; registry/memo checks pass. This log is not a passing package result. |
| `post-r12/registry-native-final.jsonl` | PASS, 37 top-level / 65 named, 29.626 s, after the shared native correction. The public two-store test restores exact ancestor and original commitments; the nine shared authority guards pass again. |

These logs overlap and are not additive unique-suite totals. The shared Live
test uses authentic contiguous 792435/792436 bodies and three consumers: saved
complete inventory, native Lean Inscriptions with optional IDs disabled, and
native Districts. Its 4,893/3,031 saved rows survive controlled shortening,
stale-page refusal, pause/fresh-app resume at the pinned historical recipe
revision, and exact sparse/native commitment restoration. It finishes with
three shared source reads/owned verifications and zero host extractions. The
separate seven-case test covers enabled optional locators. The new pinned
792436 body and source URL/SHA-256 are in
`docs/bitmap-evidence/inventory-live/source-manifest.json`.

Selected-header transitions are controlled fixtures, not actual mainnet forks
or complete validated prefixes. The genuine genesis/block-one native test adds
selected-head recovery coverage, not non-coinbase TXIO spend-edge coverage.
Current V4 positive native Parcel/full-prefix acceptance and real network/cache
transitions remain separate boundaries. These reconciliation changes do not
alter recipe bytes/bindings, physical codecs or old receipts. Existing fixtures,
R12 previews/profiles and old artifacts remain preserved. R13 compiled-process,
performance and package acceptance are recorded separately.
## R13 compiled checks, readiness measurements and real prefix

The R13 candidate executable is
`eb08789666bd42744f4e954cd2024d0766fe6b822ca6023d140923cabed2385c`.
`native-v4-r13-candidate-audit.json` independently verifies all 123 payload
files and 124 ZIP entries, safe unique paths, CRCs and exact bytes. All 58
shipped recipe JSON files are unchanged from R12; no profile or credential
payload is included. Candidate ZIP SHA-256 is
`68187bb2ba70aa2d78ae5496142be3786014672cd070f294f7e84c0c5642efd9`.
The final handoff is a separate package with refreshed docs and receipts.

Compiled compatibility evidence is in
`build/native-upgrade-079-r12-v3/verification.json`: real old-executable seed,
separate old-control and R12 copies, authentic 792435–792436, IDs explicitly off.
Lean's 13 final native files and Full's 2,009 files are exactly identical across
old/current continuation. Reopen/reuse changes no native files and reads zero
blocks; continuation reads one. The actual 0.7.9 executable is preserved with
SHA-256 `f1b0c17b8c1f63623a54c2364464b049011689db3c8ffe754c504f860b236baa`.
This does not assert full-chain or nonempty compiled Parcel migration.

`build/native-optional-ids-r13-recovery/verification.json` records R13's separate
Lean/Full first-run, reuse, restart-reuse and continuation checks. They resolve
877 and 127 inscription IDs at the two genuine blocks with source reads 1/0/0/1.
The first Lean optional commit has identical bytes to the real 0.7.9 orphan;
the change repairs publication, not its stored payload. A copy of the broken old
seed reports explicit repair with zero source reads and no native-file changes.
Public Stop followed by reviewed IDs-off continuation succeeds, leaving all
1,747 orphan files unchanged and unadopted. Original seeds, executables and R12
previews are preserved; owned test runtimes are stopped. Earlier harness
pagination and active-run sequencing failures are retained separately.

The process-local successful-compilation memo contains only immutable canonical
text and semantic hashes, keyed by exact input bytes, bounded to 64 entries and
16 MiB of canonical payload plus bounded metadata. Fresh definitions are decoded
for every caller. Registry marker/head/revision/receipt reads and profile/run
authority checks remain active. A new executable starts with an empty memo.

`build/streaming-v2-evidence/post-r12/readiness-comparison.json` records three
warm iterations under host load. Inventory resolution changes 157.291→35.215 ms
and 55,978,504→4,077,866 allocated bytes; Parcel resolution changes
339.713→47.471 ms and 104,684,597→6,904,221 bytes. Core resolution time is roughly
unchanged (24.115→24.529 ms). These are warm readiness costs, not heap/RSS bounds,
cold start, quiet benchmarking or chain throughput.

The public comparison in `build/recipe-readiness-api-r13/comparison-summary.json`
uses identical saved input-state/inventory definitions at authentic 792436 on
separate native-seed copies. Exact JSON, semantic hashes, revisions, three core
rows and all 3,031 inventory rows/four pages match before and after. Initial plan
1.160→0.185 s; initial run 8.431→2.328 s; reuse 4.365→1.438 s; restart reuse
3.080→1.215 s. Source reads are 1/0/0 and seeded native files remain untouched.
These bounded observed latencies remain subject to shared host load.

R13's compiled Bitmap API receipt passes all four groups/75 calls at
`build/flow-native-v4-r13-native-api/result.json`. Its real editor receipt at
`build/flow-native-v4-r13-preview/program-browser-evidence/result.json` validates
47 graph families, save/export/import and reviewed execution, with no page
errors. The edited block-one counter is inputs=2/witness_items=0. Its own
screenshots show the committed state. The offline preview is port 51536/PID 1004
at verification; R12 remains separately available at its preserved ports.

`build/parcel-real-prefix-r13/final-summary.json` deliberately identifies its
executable as **R12**, SHA `0efbc2e45b27eab922ac7d6c286afc7e7a8d9b57bcdae200b7b8548f5aa2519b`.
It builds 201 authentic blocks (44,637 unique body bytes), genesis through 200,
via reviewed Raw/TX Locator/IO Links/Coin/Sat consumers. The independent
`deep-audit.json` verifies every Raw anchor, 206 transaction entries, all 204
spendable coins, all five real spends, ten independently traced FIFO Sat points
and genesis exclusion. Reuse and restart have exact output and zero source reads.

The initial 600-second bound stops at durable 154 with TX Locator still staged.
Resume retains the other four heads, rebuilds the discarded locator stage, and
finishes in 634.593 s, including 113.938 s of final flush. Totals are 356 source
acquisitions (155+201), 201 ordered verifications, 557 decodes and zero host
inscription extractions. Three completed reuse runs read zero blocks. This
documents substantial durability latency on this host; it is not full-chain
performance acceptance. All failures/409/rebuilding observations and owned
profile data are preserved; owned processes are stopped.

`build/parcel-complete-prefix-assessment-r13/feasibility.json` quantifies the
remaining positive native Parcel boundary: the known 843701 child needs 843,702
provider-covered heights and 51,267 exact District heights. The read-only Core
storage-header inventory has only 134,079 selected bodies through that child,
leaving 709,623 unavailable. Availability is not body validation or committed
provider coverage. No complete positive production Parcel prefix, full Bitcoin
consensus check or large-scale physical-I/O performance is claimed.
### R13 final verification boundary

The changed-path receipts are
`build/streaming-v2-evidence/post-r12/focused-summary.json`: 29 named checks
(9 top-level, 222.293 s) for lifecycle/optional-output integration and 65 named
checks (37 top-level, 29.626 s) for registry identity, authority, current/frozen
storage and native reconciliation. These overlapping runs are not summed into
the older broad engine count.

The broader scheduler evidence is consolidated separately in
`build/streaming-v2-evidence/post-r12/timeline-regression-combined.json`.
Its original broad snapshot and focused fixture corrections remain separate:
the final union has 69 named checks (38 top-level), zero skips and zero unresolved
failures. The final focused fairness run passes in 10.833 seconds. In the fixtures,
old decoded-only synthetic District sources were replaced with owned validated
raw bytes, obsolete extraction counters now assert exact current ownership,
and the durable six-consumer wait uses an explicit 90-second bound. The fairness
fixture retains enough historical cohorts to exercise the scheduler interval;
its same-height branch replacement uses disjoint authentic contiguous bodies
under controlled selected headers. This is a corrected test workload, not a
weakened source validator or a claim of an actual Bitcoin fork. No production
code changed after the R13 executable was built.

The final package destinations are
`build/portable-v0.8.0-flow-native-v4-r13-handoff-v2` and
`build/Gateway-v0.8.0-flow-native-v4-r13-handoff-v2.zip`. The finalizer checks every
required current receipt before copying the tested executable, refreshed docs,
validation summary and two R13 screenshots. External receipt
`build/streaming-v2-evidence/native-v4-r13-handoff-v2.json` contains the final archive
and manifest hashes; the archive does not embed its own hash. Earlier packages,
runtime profiles and failures remain preserved. No new release or deployment
was made. The preserved first handoff is superseded only to clarify that the
709,623 missing-body count belongs to the configured Core inventory, not an
exhaustive union of every fixture/cache. The executable and test results did
not change.

## R14 bounded locator persistence — 2026-11-05

R14 retains R13's native recovery, optional-ID permission and compilation memo.
The only new production change overlaps at most four independent writes within
each existing TX Locator durability phase. Immutable commit files finish and
their directory is acknowledged before packed buckets start. Every packed worker
owns its counters and directory memo; all workers join before counters merge,
active membership or head publication, failure return, or mutex release. A real
I/O failure is retained when cancellation races it. Per-file syncs, initial and
populated receipts, durable replacements, directory acknowledgements, existing
head checks and all authority/consent guards remain. The browse-point caller
continues using the serial packed path. The persisted format is unchanged.

The tested R14 executable is
`905ffcf4aabe9517137006fb0be58d92063fd947d3daa029a83d493f9bd0dacc`.
Candidate package audit:
`build/locator-flush-followup/evidence/r14-independent-manifest-audit.json`.
All 58 recipe JSON files match R13. The isolated block-one preview is
<http://127.0.0.1:57812/?resolve=indexes.gateway>, PID 26640 at verification.
Its browser and API receipt is
`build/flow-native-v4-r14-preview/validation-summary.json`: 47 graph families,
zero page errors, exact edited inputs=2/witness_items=0, four native API groups
and 73 calls. These correctness checks overlapped the focused Go run.

`build/locator-flush-followup/evidence/r14-focused-go-summary.json` records
108 passing named checks and one skipped opt-in storage diagnostic, across 54
top-level checks. The main changed-path run passes in 215.051 seconds; the
separate immutable-commit collision/retry check passes in 1.557 seconds. Coverage
includes the four-worker bound, joined cancellation and disk errors, both
persistence-phase failures, unchanged old head/active membership, cancellable
readers, partial-write counters, exact serial bytes across multiple flushes,
duplicate-free retry, legacy layout/reorg recovery, 336-block publication,
browse acknowledgement and scheduler admission fences. The skipped test is
`TestBrowseTXPointPopulatedIslandAppendDiagnostic`, which explicitly requires
`GATEWAY_TX_POINT_DIAGNOSTIC`; it is not counted as passed. No fresh whole-package
regression or race-detector run is claimed.

The public-API experiment uses fresh offline TX-Locator-only profiles with the
same 201 authentic genesis–200 bodies, not newly fetched history. Every run uses
201 initial reads/decodes, zero host inscription extractions and zero reuse or
restart-reuse reads. The first pair's independent audit verifies all 506 native
files (445,414 bytes) equal R13: 201 immutable commits, one head, 151 packed bins,
151 packed receipts and the active bin/receipt. The original source bodies and
binaries are unchanged, no Raw store is created, and experiment processes stop.
All physical counts remain 201 commit writes, 151 packed appends, 302 shard syncs,
303 receipts, one active write, one head write, 206 records and 27,551 packed
bytes. This improvement overlaps existing I/O; it removes no durability work.

Three complete matched pairs, their execution order, source/result/audit hashes
and timing interpretation are retained in
`build/locator-flush-followup/repeated-comparison.json`. No sample is discarded.

| Pair / execution order | R13 flush | R14 flush | R13 total initial | R14 total initial |
| --- | ---: | ---: | ---: | ---: |
| 1: R13 then R14 | 21.772 s | 19.640 s | 60.797 s | 61.234 s |
| 2: R13 then R14 | 21.301 s | 20.472 s | 61.734 s | 62.484 s |
| 3: R14 then R13 | 22.033 s | 20.728 s | 65.063 s | 64.438 s |
| Median by executable | 21.772 s | 20.472 s | 61.734 s | 62.484 s |

The median flush reduction is 1.300 seconds (6.0%). Every paired flush is lower,
but median total initial runtime is 0.750 seconds higher (1.2%). This supports a
modest observed flush reduction with no demonstrated end-to-end speedup. Source
staging and other run costs still dominate. The same 506-file parity and physical
counts hold for every pair; all six runtimes stop after zero-read reuse/restart.

The older 113.938-second flush belongs to a mixed five-consumer R12 run after
interruption/resume. The first isolated R13 baseline is 21.772 seconds, so the
older number is not a direct before/after denominator. Host load is uncontrolled,
and full-chain physical-I/O acceptance remains open. Complete positive native
Parcel coverage remains unproven; no large history fetch or installed-profile
mutation was performed.

The final handoff destinations are
`build/portable-v0.8.0-flow-native-v4-r14-handoff` and
`build/Gateway-v0.8.0-flow-native-v4-r14-handoff.zip`; the external receipt is
`build/locator-flush-followup/evidence/native-v4-r14-handoff.json`. The finalizer
copies the tested executable, current docs, validation summary and R14 screenshots
into a new package. R13/R12 archives, live profiles and failures are preserved.
Main, 0.7.9, Render and the deferred 0.8.1 scope remain unchanged.

## R14 final scope audit and separate live-peer preview — 2026-11-05

The final audit revisited the direct requests for guided reconstruction of the
existing indexes, ordinary custom/protocol compositions, the real expandable
panel editor and a testable live Bitcoin-peer preview. The request-to-evidence
checklist is `080-ACCEPTANCE-AUDIT.md`. Source/contract review found no new concrete
implementation defect. Stale current-status prose in this opening summary,
retained-layer audit, dependency document and integration plan was corrected;
dated evidence remains separately attributed.

The network deliverable now uses the tested R14 executable in a new runtime and
profile at `build/flow-native-v4-r14-live-preview`, PID 21308 at verification:
<http://127.0.0.1:55693/?resolve=peers.gateway>. Its editor is
<http://127.0.0.1:55693/?resolve=indexes.gateway>. The offline R14 block-one
profile on port 57812 and all older packages/profiles remain unchanged.

The launcher copies the existing task-owned baseline rather than opening an
installed profile. R14 checked all 969,480 baseline headers while offline. A
full settings update then enabled Bitcoin peers with Core RPC/mounting,
serving/cache sharing and legacy graph indexing off. A bounded monitor checked
5,129 new peer headers, reaching selected height 974608/hash
`00000000000000000000d4ce968298cccdfe1d4894ff2dfcaed84355f2305ac6`.
It then paused header synchronization using the public header control; peers
remain enabled. This is a checked snapshot, not a continuously current tip.

There were no block-download requests before one explicit request for the
unseeded selected block. It returned 1,617,617 bytes and 4,639 transactions from
a Bitcoin peer, with one request/one response. The response's header hash,
selected-chain match, proof of work, transaction Merkle root, P2P checksum and
witness commitment checks are true; full consensus validation is false. The
timeline remains unconfigured, no run/derived head/Raw store exists, and no body
is retained. No historical body prefix was acquired. The header monitor's count
limit is polled, not a hard byte quota; the existing storage setting does not
cap every profile file. The final preview leaves header synchronization paused
so continued background acquisition is bounded; the Headers track's Live control
is available to the user.

Primary receipt: `build/flow-native-v4-r14-live-preview/live-verification.json`.
Independent audit, baseline/prefix hashes, read-only browser capture and body
counter recheck are recorded beside it. The original `preview.json` is the
historical offline startup receipt; the live verification records the subsequent
explicit network enable. This network check supplements, and does not relabel,
the offline authored flow, earlier actual-process native checks or lifecycle
fixtures. It starts no derived recipe and claims no new native output parity.

The handoff now prominently records that explicitly saving a display hierarchy
writes layout schema 3, unreadable by 0.7.9; merely reading old layouts preserves
their bytes. Separate versioned profiles/former layout copies are required for
that downgrade. V3/V4 Parcel identity separation and reviewed optional-ID repair
remain unchanged. Operation-to-source explanatory help was a directional note;
custom executable functions and the modular interface remain deferred to 0.8.1.

Positive production native Parcel acceptance still cannot be completed from the
inspected local sources. The known child needs 843,702 provider-covered heights
through 843701 and 51,267 exact District heights. The recorded configured Core
inventory is missing 709,623 selected bodies through the child, and other inspected
sparse sources do not supply the complete prefix. An existing compatible complete
provider store, or explicit provisioning/acquisition and prerequisite indexing
of the missing history, is the concrete external data/storage/runtime decision
needed to close this gap. The current header and one-body check does not change
it. No automatic massive history fetch was performed; full parity remains
unclaimed. Full-chain performance and hardware power-loss behavior also remain
evidence limits, not demonstrated new implementation defects.

The refreshed final document package is
`build/Gateway-v0.8.0-flow-native-v4-r14-handoff-v2.zip`; it retains the exact R14
executable, updates the handoff/audit/current documentation and adds the separate
live-preview evidence references. The earlier R14 handoff ZIP stays unchanged.
External receipt: `build/locator-flush-followup/evidence/native-v4-r14-handoff-v2.json`.

## R18 public document identity update — 2026-11-10

The historical identity tables above retain their original values. R18 uses one public document under `gateway.recipe`. Wrapping the source templates updates their byte pins, the derived parent policy fingerprints and the three V4 lookup semantics. The current unreleased 0.8.0 Parcel bundle is `ee6e43f755fd825c643891a17a7ab13702a5eca2916cdb82ab670c7c0f1d2713`. Lookup revisions, adapter/physical profiles and executable value tokens are unchanged except for the six reviewed lookup fingerprint occurrences. The independent source audit is `build/flow-builder-r18/native-parcel-independent-review.json`; the exact pin chain is recorded alongside it. This is not a claim of positive complete-prefix Parcel execution or full-chain consensus. Current preview verification is in [the R18 handoff](080-PRIMARY-DOCUMENT-PREVIEW.md).

## R24 compact timeline and Recipe workspace — 2026-11-18

**Compact timeline.** Keep the existing Play control and its indexing-plan
review. Selecting a position, moving to a ruler mark and exploring a resource
are navigation actions. The chain breadcrumb shows the selected block before
drill-in. The active level changes when the user enters or returns from a
resource. Shell Back and Forward follow resource addresses. The guide keeps its
own article history. Mark In, Mark Out, run details and active-run controls stay
in the expanded timeline.

Returning from a block fits the whole chain and keeps the selected height,
including after a one-block zoom. A double-click on a visible-range handle fits
the current level. The drawer tab changes compact/expanded state on a single
click.

**Recipe wires.** Use the same orthogonal routing and hit-testing rules in
both editors. Spread automatic routes at shared pins and give parallel runs
separate lanes where space permits. A visual break at a crossing identifies
which wire continues across it. Preserve the coordinates of hand-positioned cards. Find connection provides an exact endpoint choice for crowded
locations. Layout adjustments belong to the display model. Compiled recipe
identity and execution meaning depend on the recipe definition.

**Recipe tools.** Keep the graph mounted on the left. The right content pane
holds File, Edit, Recipes, Flow, Find, JSON and Help in that order. Move the
existing controls into those pages so edits, validation, save, undo and find
operate on the same draft. The first Recipe visit opens the guide home.
Back follows reading history and Up follows the guide hierarchy. Maximise
uses the content area, Close gives space to the graph, and Expand returns to
the selected page. Switching main tabs preserves the mounted editor and reader,
including article, search filters, history, scroll and the pane's open state.
At narrow widths the open tools page occupies the content area.

R24 uses a separate local portable build and a copy of the R23 review profile.
The browser evidence and profile checks are under `build/recipe-workspace-r24/`.

## R25 Recipe Wizard and draft Output — 2026-11-18

**Authoring.** Keep the Wizard and Output in the same tools toolbar as File,
Edit, Recipes, Flow, Find, JSON and Help. The Wizard asks about the intended
result, source, filters, output fields or measure, key, history and applicable
dependencies. Read the available contracts from the installed catalogue.
Compile the complete generated definition before asking to replace the
current draft, even when the existing draft is clean. The resulting draft can
be inspected, edited, validated and saved through the existing editor.

**Draft output.** Describe the exact current JSON text and identify its bytes
with SHA-256. Keep type illustrations separate from actual results. Compute
results only after an explicit test with observed local bytes or an explicitly
chosen bundled Bitcoin sample. Use the real compiler, source readers and
interpreter with private in-memory state. Enforce byte, time, work, event and
row limits. Report missing bytes, unavailable prerequisites, an incomplete
prefix, unsupported contracts and valid empty results separately. Tests do
not create index coverage.

**Workspace.** Use the shared grey pane toolbar and its maximise and close
icons on every tools page. Allow the saved definition selector to occupy the
page width. Link each of the five File starters to an explanation of the
draft it creates. In Help, pin navigation and search above the scrolling
contents, pin the breadcrumb below, and give each branch a title link and a
separate disclosure control. On the compact timeline, retain accessible
selection cues in the breadcrumb and centre the add icon.

The R25 Windows preview uses a separate copy of the R24 review profile.
Build, browser and preservation evidence is under `build/recipe-wizard-r25/`.

## R26 Branching Recipe Wizard — 2026-11-18

The next question follows the chosen intent and source. An individual row
can carry selected fields. A running total needs a measure, grouping and
a starting point. Ask for a comparison value only when the author chooses
to filter by a field. Put automatic choices in Review and let authors revisit
the choices that have alternatives. The editor's existing draft replacement
decision still follows successful compiler validation of the exact document.

For **Inscription reveals → Keep metadata**, the reveal reference identifies
the row and `metadata_hex` carries the bytes in the envelope's metadata tag.
The tag's presence determines whether a row qualifies. The author can inspect
those bytes or write a more specific decoding recipe later.

The toolbar order is File, Edit, Recipes, Flow, Find, JSON, Output, Wizard,
Help. Let the tabs wrap in narrow panes. Honour the saved divider position.
The R26 preview and browser evidence are in `build/recipe-wizard-r26/`.

## R27 Inspect computed inscription metadata — 2026-11-18

A computed Output row can expose a reader for a column supplied directly
by the scalar inscription reveal source’s `metadata_hex` field. The compiler
must establish that every write to the table supplies that column from the
same field. A column rename preserves eligibility. Opening the reader decodes
the exact returned bytes on the local Gateway instance.

The reader uses the existing bounded CBOR tree inspector, including typed
values, positional access to duplicate or non-text map keys, child paging,
and a container digest for navigation. Value inspection accepts any supported
CBOR root. Editing the draft or replacing the result dismisses the reader.
The computed value and its original hexadecimal encoding stay available.

The offline R27 review profile is a copy of R26 with the previously verified
Block 908657 added to its local input cache. The handoff and evidence are
under `build/recipe-output-r27/`.

## R28 Read computed rows by field

Recipe Output groups computed rows by table and shows declared and returned
fields as columns. Each row offers its original `value_json` for checking
complete values and numeric spellings. The preview interpreter still supplies
the row key, input identity and metadata eligibility. The review copy uses
the same verified offline inputs as R27.

## Protocol architecture audit and explicit byte decoders · 2026-11-19

Keep one checked executable recipe, explicit format calls and pinned source
contracts. The approved implementation adds historical ARC4, UTF-8 JSON item
parsing and unsigned LEB128 decoding through 128 bits to typed Flow programs.
Existing CBOR and Brotli calls remain available. The [architecture audit](080-PROTOCOL-ARCHITECTURE-AUDIT.md)
records the source boundaries, protocol evidence, replay checks and open decisions.

Decide next whether to admit historical table reads by pinned height, hash,
revision, coverage and within-block position, and which use cases justify exact
amount arithmetic. Consider a checked movement export before adding further
protocol-specific functions. External validation and private proofs need a
separate evidence contract. The audit does not authorize these changes.

## 2026-12-01 — Integrated text-track preview

- The working 0.8.0 integration includes the E product cleanup from `7914cf2`. The review runtime uses a separate profile and did not install or publish anything.
- The text workbench lists and validates all 28 distinct executable variants from the active native track catalog. Registration preserves editable source and the existing immutable revision checks, and starts no index job.
- The live browser test saved and reopened a locator recipe, attached it to a track, confirmed the finite 0–1 plan and checked coverage and both committed transaction rows. The demonstration track was disarmed afterward. This establishes one authored track, distinct from a bulk conversion of native tracks.
- The online preview synchronized headers and retrieved a previously unretained block from an ordinary Bitcoin peer. The received bytes matched the selected header and passed proof-of-work and transaction Merkle checks. Gateway peer exchange was tested separately on loopback with a test-only gate.
