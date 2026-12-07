# Gateway roadmap

## Bitcoin explorer and recipe boundaries

Keep block and transaction views, sat navigation and both position lookup directions available. Bitmap district and parcel names no longer open explorer resources in this preview. The editable district and parcel candidate recipes remain. The district chain and verified parcel claims used retired steps. Existing data stays intact. Custom resolution rules are deferred.

The [independent FIFO test](../experiment-b/test_alchemy_range_inputs.py) compares complete inputs and outputs with just the previous transaction ID, previous output number and output amount, joined by original coordinates. With the transaction's vector sizes and a known block 9 reward as starting state, both projections match the tracker on block 170, transaction 1. A separate case checks equal amounts, a split across inputs and a fee. The test client refuses incomplete references, amounts and missing prior ranges. This proves allocation for those examples, not a full replay or a field-only production recipe.

The [Process inventory](ALCHEMY-PROCESS-INVENTORY.md) and [recipe parity review](ALCHEMY-RECIPE-PARITY.md) identify the first shared gap. Make those columns explicit recipe inputs. Keep script eligibility separate from allocation. Test each Process option from a blank bench, including any path through Collect and a subsequent recipe. Compare positions, values and retained columns and require precise errors for missing data.

For numbering, compare an independent calculation from Bitcoin issuance, ordered input references and amounts against known examples, including splits, fees, historical replacements and unclaimed rewards. A call to an existing sat lookup or a pre-numbered range is insufficient evidence. The engine still supplies numbering internally. The current [audit](GATEWAY-GENERALISATION-AUDIT.md) records other rules that need the same test.

## Active Alchemy boundary

The [inventory of 46 earlier drafts](ALCHEMY-RECIPE-PARITY.md) is now a record of 22 active examples and 24 retired ones. Only reproducible recipes belong in the library. The planner rejects specialist operations, including hidden text paths. The previous ledgers are test references outside the shipped interpreter. Existing Table metadata stays readable. A saved result cannot be refreshed by a retired step.

The [next design](ALCHEMY-FIELD-JOINS.md) addresses the main missing operation, combining selected fields and saved results by original identity. The offline range comparison checks that a missing final output cannot inflate fees. The shipped engine has no replacement sat tracker yet.

## Earlier experiments and historical notes

The following entries describe earlier builds. Some recipes and controls described below have been retired.

## Registration checks

The experimental 0.8.0 bench can [check a registration and verify a spend independently](ALCHEMY-MEMORY.md#require-both-registration-and-proof-of-spend). Lookups support compatible fields in the same ordered stream. Writes retain a single key definition per store. A separate stream still needs a defined join and ordering rule.

## Result positions

Collect and Table share a result position description. The editor shows the row level along each branch and the identifier path in the vial editor. A saved output used by another recipe keeps its output level. Desktop and narrow checks cover amounts, transaction and block totals, witnesses, instructions and spending events. The direct input and output presets also preserve the earlier transaction-based paths when reopening saved recipes. Next, separate address derivation from the choice of creation and spend events. Keep the old event stream as a compatibility test.

## Tracking output clarity

Eight [output tracking recipes](ALCHEMY-OUTPUT-STEPS.md) now expose their steps. The editor keeps earlier ledger recipes readable and leaves their saved text intact. Desktop and phone-width tests rebuilt the recipes from complete transactions or from individual input and output sources. The engine comparison includes synthetic splits, same-block spends, restarts, fee allocation and historical output replacement. These checks do not establish full-chain parity or migrate legacy traces. The next review should identify remaining outcome-specific operations across the app, including constraints on combining steps, and define parity checks before replacing each one.

## Collections and balances

The [experimental Collections browser](ALCHEMY-COLLECTIONS.md) supports range browsing, exact searches, spend links, sat positions and balances. Before a lookup it shows the saved recipe ranges and warns about gaps or partial listings. Snapshot queries require a known height. Remaining work includes direct address snapshots, broader record support, and the following acceptance checks.

1. **Records** shows one named collection across a block range. Pin the revision and page by height and stable row position. Show coverage gaps separately from checked blocks with zero matches. Join related rows only through explicit source coordinates or declared keys.
2. **Balances** shows a complete snapshot at a chosen block, including inactive holders. Define the key fields and units in the recipe. Allow balances by asset and holder, with optional available, reserved and total columns. Offer a link to the changes for that key.
3. Retain an enumerable mapping from stored keys to their original fields for snapshot-enabled collections. Current hashed keys alone cannot recover holder names. Keep an exact checkpoint reference and chain hash. Require a verified prior state and continuous changes to the requested height. If either is missing, show the last verified height and the missing range.
4. Test inactive accounts, a genuine zero, pending transfers, a missing block, a changed chain and a restart. Compare the snapshot with a replay before enabling it for a migrated index.

## Upgrade from 0.7.9

The [index migration audit](080-INDEX-MIGRATION.md) maps legacy definitions and profiles to recipes, lists gaps and proposes a reversible migration manifest. The [offline staging tool](080-MIGRATION-CLI.md) handles a limited subset. Existing profiles remain independent. The read-only comparison checks continuous transaction and spend chains separately from sparse receipts. It compares saved output values and scripts with rebuilt outputs and distinguishes authenticated records from staged matches. The comparison samples up to 16 transaction positions across legacy and packed reverse lookups. For continuous transaction and spend heads it verifies every visible commitment in a supplied active-height table. Continuous and sparse spend comparisons verify funding coordinates against available staged transactions, with separate counts for missing evidence. Full reverse coverage and duplicate-ID spendability still need work.

## Earlier 0.7.9 scope

The 0.7.9 prerelease candidate builds on the published [0.7.8 Districts release](https://github.com/Blockamoto/gateway/releases/tag/v0.7.8). It adds validated Bitmap Parcels, explicit evidence-route and dependency setup, coordinated indexing and Live following. Missing or unsupported Parcel proof remains pending; existing experimental records are preserved. Full-mainnet Parcel throughput and Live behavior have not been established by bounded tests. This roadmap describes scope, not promised delivery dates. See [status](STATUS.md) and the release acceptance record for publication and validation evidence.

## Historical development: timeline workspace and Bitmap

The earlier timeline and Bitmap development plan is preserved below as historical context. Current 0.7.9 behavior and evidence requirements are described in [indexing](INDEXING.md); Bitmap Chains remain disabled. The earlier experimental consumer plan does not imply that every planned feature is enabled.

- Arm available tracks, choose Live where supported, and use shared Start/Pause/Resume controls. Configuration alone must not start work.
- Coordinate one fetch/decode of a required block for ready armed consumers in the same pass, sharing parser/output facts while preserving per-index checkpoints and dependency order.
- Put everyday controls in the tracks and keep deeper settings/evidence in the Inspector. Review all write paths, including Live, browsing, legacy cache enrichment and automatic address projection.
- Correct Sat ranges ordering under TXIO, use one stable timeline disclosure, and show all available built-ins by default. Preserve Plus as disabled for future custom indexes.
- Add one global precise In/Out pair and Previous/Next/Skip navigation at the current block/transaction/output/local-Sat level without starting indexing. Per-track ranges remain deferred.
- Keep resource details, requirements and advanced settings inside the persistent timeline workspace; preserve Settings and Peers as separate destinations.
- Implement Districts, Parcels and Bitmap Chain as separate development consumers, sharing ingestion while preserving explicit provenance/outcome dependencies, coverage gaps and experimental profile labels.

## Available: v0.7.7 Sats

- Derive Sat identities from genesis, retaining live ordered output ranges, Sat-number lookup, terminal states and shared output facts at exact selected-chain checkpoints.
- Add a Sat explorer, compatible address UTXO/range views, P2PK destination navigation and known inscription holdings with explicit identity coverage.
- Defer Satline on-demand history tracing for this version; block new and resumed traces while preserving saved evidence. Saved Sat lookup/ranges and fee receipts remain. Complete historical output ranges are optional and off by default.
- Retain the newest two savepoints at multiples of 12 and the newest two at multiples of 144, sharing matching heights. Restore an eligible selected-chain point and replay; preserve incompatible prior state for reviewed rebuild.
- The published app uses reviewed per-index Build/Pause/Resume/Live controls. Shared transport, arming and hierarchy cleanup are now in the before-Bitmap preparation above; general deletion/replay management remains separate later work.
- Authorized Sats testing correction: ordinary vertical wheel input scrolls across the left track-name column and actual track lanes; Ctrl/Command is required for wheel zoom in the timeline time/data area. Preserve Shift horizontal pan and trackpad/touch pinch zoom. This shipped gesture correction is separate from the shared-control preparation above.
- Route bare integers inside Gateway using the selected chain tip, with explicit `.sat`/`.bitcoin` overrides and `.sat` browser-companion handoff. Browser bare-number search stays unchanged.
- Keep full consensus validation, assumed snapshots and Gateway peer/state sharing outside this scope. Sats is published and selected by the verified updater; publication and validation evidence are in status.

See [the Sats feature breakdown](SATS-FEATURES-0.7.7.md), [brief](IMPLEMENTATION-BRIEF-0.7.7.md), [guide](SATS-INDEX.md) and [test guide](TESTING-0.7.7.md).

## Available: v0.7.6 Addresses

- Build Current UTXOs from saved complete UTXO state, with checkpoint-specific balances and a deeper paginated output view.
- Offer independently retained Historical outputs over explicit sparse creation ranges, with coverage and range totals rather than inferred balances.
- Share existing output values/scripts and retain address-to-output blocator membership; do not copy complete decoded blocks.
- Add typed-address entry, clickable output addresses and independent Current/Historical timeline bands.
- Include exact compressed/uncompressed P2PK public-key destinations, with explicit upgrade/backfill requirements for older conventional-only coverage.
- The Addresses release defers inscription holdings and Sat tracking to Sats; full consensus validation remains future work. Its publication and verified update delivery are recorded in status.

See [the Addresses brief](IMPLEMENTATION-BRIEF-0.7.6.md) and [guide](ADDRESSES-INDEX.md).

## Available: v0.7.5 UTXO set

- Build a complete live-output state from genesis to an explicit processed selected-chain tip, with exact values/scripts, blocator creation identity and a durable native-prevout bridge.
- Pause/resume at an atomic head; retain a fixed 288 complete recovery transitions, independently of raw-body retention. Deeper reorganizations require an explicit reviewed rebuild and preserve prior state archives.
- Add optional TXIO Values and ScriptPubKeys output history with independent coverage and shared fact retention. Transaction Locator and TXIO remain separate stores/tracks.
- Group Blocks into Headers/raw bodies and TXIO into Positional links/Values/ScriptPubKeys; give UTXO its own state/build panel with honest progress, anchors and measured storage.
- Report header-anchored processing with `consensus_validated=false`. Independent full consensus validation is deferred to v0.8; this release adds no snapshot, new peer/state-sharing, Sats, fees or address features.

Exact packaging, public release and hosted delivery acceptance are recorded in [status](STATUS.md). See [the implementation brief](IMPLEMENTATION-BRIEF-0.7.5.md), [UTXO guide](UTXO-INDEX.md) and [test guide](TESTING-0.7.5.md).

## Available in the 0.7.4 prerelease

- TXIO has one canonical spend set and automatic Input/Output lookup, retaining legacy identifiers and unknown-state distinctions.
- Bitcoin Blocks store verified serialized bodies with compact ordered transaction metadata, shared temporary decoding and resumable compatible legacy migration.
- Legacy duplicate bodies remain until explicit cleanup; migration does not automatically reclaim their space, and broad destructive index management is deferred.
- The inscription potential-range boundary is corrected and map controls remain accessible outside the visualization.
- The public prerelease's exact approved artifacts are delivered through the existing signed channel, respecting each installation's update preferences. Renewal, independent downloads of all renewed artifacts and normal refreshed-client acceptance passed without changing the approved application or header payloads.

## Scope in 0.7.1

- Foundational Headers index, selected-chain tracking, validated bootstrap snapshot and ordinary Bitcoin catch-up.
- Bitcoin Blocks on demand, bounded index jobs, persistent coverage and configurable source retention.
- Explorer and schema for known blocks, transactions, inputs, outputs and output-relative positions.
- A docked timeline, resizable Inspector/Block Explorer pane, anchored zoom, playhead navigation and explicit range selection for preparing indexing plans.
- Optional read-only Bitcoin Core and mounted block sources.
- Ordinary Bitcoin peer controls and serving, private-cache controls and optional peer address reveal.
- Windows installer and portable packages, Linux packages, optional Windows browser registration and `.bitcoin` address entry.
- Signed application and incremental header delivery, with manual, automatic-check and explicitly chosen automatic-install modes.

See [status](STATUS.md) for release acceptance and [the timeline tester guide](TESTING-0.7.1.md) for behavior to verify. The [setup and browser checklist](TESTING-0.7.0.md) covers the other enabled features.

## Later workspace and index management

The shared transport, arming, track-local controls and hierarchy work formerly scheduled here have moved to the before-Bitmap preparation. Broader management remains a separate scope:

- Clear per-index deletion, replay/rescan and refresh/upgrade controls. Distinguish saved-job Resume from a newly selected range and expose destination-type coverage upgrades. Existing reviewed recovery rebuilds and P2PK upgrades remain available; removing a track does not delete its index, and status refresh does not replay data.
- Custom index registration and the future Plus menu, with its own capability and storage contract.

Further interaction and index-specific features will be scoped individually as testing informs later briefs.

The inscription and transaction stages are available; Gateway peers remain a locked stage with separate scope and validation before promotion:

1. **Inscriptions:** a content viewport within the timeline workspace, compact positional indexing, Lean/Full storage choices and visible unresolved content dependencies. Positional lookup works from a known block without a global transaction index.
2. **Transactions:** the Transaction Index, plus the optional inscription-related transaction locator choice and its retroactive action in the Inscription inspector, connect conventional transaction/inscription IDs to block positions. Both inscription enrichment controls were gated during the earlier inscription-only stage.
3. **Gateway peers:** enable verified locator requests and explicitly public locator serving. The shared protocol foundation is implemented alongside the earlier stages but remains gated. Peers supply location hints; fetched evidence is checked locally.

These stages describe order, not promised dates. They do not establish wallet ownership, complete parent-child enumeration, universal Sat history or unrelated index features.

- Refine the timeline workspace from tester feedback; dependency visualization and deeper index-specific views remain future work.
- Roll out additional features, with the individual capabilities selected as that brief takes shape.
- Act on first public testing feedback, especially onboarding, address entry, data availability and recovery.
- Continue testing hosted delivery and renewal, including expiration, unavailable-service behavior and idle-service startup.
- Improve documentation and diagnostics where testers cannot distinguish downloaded headers, stored blocks and committed index coverage.
- Promote additional indexes individually only after their dependency, replay, restart, reorganization, missing-data, performance and UI checks are adequate.

## Future, currently locked

Beyond the available inscription/transaction/TXIO/UTXO/Addresses/Sats stages and Bitmap Districts and Parcels, **Bitmap: Terrain Claim Chains** remains locked. The separate Bitmap Chains and future audit capabilities require their own scope and validation; District and Parcel availability does not enable them. Fee receipts prepare future Satline traversal, which remains disabled; a separate fee-market explorer is not added. UTXO values/scripts alone do not identify individual sats; the Sats index supplies ordinal ranges and provenance with separate recovery/history coverage.

Gateway-to-Gateway peerhood and index sharing also remain locked. Their eventual scope and trust model require separate validation. Related schema and reference-project alignment can inform future work without implying conformance or a release commitment today.

### 7 December 2026 - Preserve field relationships

Before splitting composite vials, validate the parent of every saved field, including missing optional values. Prove repeated script matches retain their original positions after projection. Keep the current saved format readable.

Saved projections now reject misplaced parents and check identity before skipping missing values. Three matches retained positions 0, 8 and 14 with labels only at 0 and 14. All 209 Python tests, focused Go tests and nine compiled migration checks passed. The compiled browser accepted all 22 drafts and preserved Bitcoin and sat navigation. Eight presets still lack positive samples. No legacy data conversion or full-chain benchmark ran.

Next, [split composite fields](ALCHEMY-FIELD-JOINS.md) behind grouped selection in Collect. Start with the six header fields and compare reconstructed rows, saved revision recovery and read cost with the current header vial. Preserve existing readers.

### Individual collection vials

The [individual vial contract](ALCHEMY-FIELD-JOINS.md) now applies to all 22 library drafts. Test projections against unchanged Bitcoin fields, archived script matches and typed saved sources. Next, verify dense Timeline writes and recovery costs, including repeated child groups and sparse records with no selected values. Keep independent-source joins and packaging separate.

### Header-only consistency

Setup still authored a combined header and Timeline requested a body for split headers. Align setup with the six-vial preset, preserve prior setup receipts, and compare the header-only path with full block evaluation.

The compiled setup saved twice produced a single track identical to the six-field Block headers preset. Header-only runs have no transaction count. A prior combined base recipe remains reusable without creating a duplicate. All nine compiled 0.7.9 migration scenarios passed on isolated copies.

The opt-in TestBTrackDenseFieldsVials ran the actual Fields preset through the verified worker and column store on block 792435. All 111,197 rows reopened with identical logical bytes and digest (48,357,620 bytes before storage compression). The 59-second test includes fixture setup, evaluation, publication and replay. It does not measure sustained indexing throughput. Next, profile repeated reads of these dense results for the visible Table fields and compare peak memory. Full-chain storage, nested repeated groups and complete legacy parity remain open.

### Dense Table reads

A 3,139-transaction block can require 16 pages to fill one visible transaction column. Filter by the original visible transaction positions in a single bounded request. Reuse the verified decoded rows within that request and measure allocations and elapsed time against the old read path. Keep the same digest checks, coverage and transaction identity.

Verified on block 792435. A compiled offline Timeline run collected transaction versions and output values. Table returned 3 requested original transactions out of 3,139 in one request (139 ms in this run). The old 200-row paging loop would request 16 pages. Desktop and phone-width checks also covered duplicate values, nested records and wrong IDs. Results still require the selected block and verified recipe unit. No cross-request cache was added.

On the full 24-field fixture, one verified Table read allocated 508 MB cumulatively and took 1.05 seconds. The redundant decode removed from that path alone cost 189 MB of allocations and 651 ms in the same test. These are allocation totals, not peak memory. The smaller compiled two-field test peaked at 162 MB working set. Comparable full-process peak measurements remain open. All 27 focused Go checks, the four DEX store tests and nine compiled migration scenarios passed. Existing legacy conversion restrictions still apply.

Next, measure repeated visible columns from the same recipe and consider one verified read per block across those columns. Keep individual coverage errors, bounded payloads and independent retry.
