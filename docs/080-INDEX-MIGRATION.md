# Gateway index migration audit

Scope covers the [0.7.9 catalogue][catalog] at `60a085a` and the experimental Alchemy checkout at `c875f3a`. This is a source audit. No stores were opened or migrated. **Keep the old indexes readable.** A recipe producing similar values does not establish equivalent reverse lookups, coverage, recovery or evidence.

The catalogue has **15 literal definitions, 9 fixed Bitmap profiles and 2 lookup-only definitions**, plus dynamic profile instances. The [release gates][gate] and [Bitmap capabilities][caps] override catalogue build flags. The [Timeline layout][layout] also exposes projections with different names. The rows below account for those distinctions.

## Recipe retirement boundary

The [active library](ALCHEMY-RECIPE-PARITY.md) no longer offers 24 specialised drafts. Existing data and old recipe descriptions remain on disk. Read-only access to earlier results does not qualify as a replacement for a legacy index. Keep migration blocked for each missing producer until the user can reproduce its behaviour using editable steps, including lookups, coverage, snapshots and recovery. Frozen two-block fixtures exercise the older readers independently of the active interpreter. No installed profile is converted by this change.

## Experimental follow-up

The table below records the original audit. [Collections](ALCHEMY-COLLECTIONS.md) now has exact saved-value lookup, bidirectional spend navigation, historical holder balances and sat position queries. A separate [staging command](080-MIGRATION-CLI.md) inventories older data and verifies supported imports without switching profiles. The District and Parcel examples now use original bytes. The new linked-claim recipe checks the winning registration, parent spend, target transaction count and first eligible pair. Fixture results alone cannot establish full-chain parity.

The read-only comparison also checks overlapping sparse transaction and spend receipts against staged rows. It reports legacy-only and stage-only coverage separately. A separate **ContinuousLocator** report follows linked transaction checkpoints and checks ordered transaction IDs against the selected headers and overlapping staged results. **ContinuousSpender** checks native spend checkpoints and immutable translations, then compares overlapping input outpoints. The sparse and continuous spend reports each distinguish inputs without positions, positions lacking staged funding blocks and positions matched to staged transactions. A conflicting funding transaction or output index stops comparison. Optional layer declarations remain separate. The reader checks embedded and later output pages against staged values and scripts where available. **SparseValues** and **SparseScripts** cover independent receipts even when links are off. Page integrity alone cannot confirm an amount against a missing block. The reverse lookup sample checks up to 16 retained positions against legacy and packed lookup files. When a continuous transaction or spend index has an active-height table, every visible slot is checked against the corresponding linked commitment. Missing tables are reported separately. A sample cannot certify all acceleration files, balances or unspentness.

When checking a staged copy, retain its shared field pages with the track results. A receipt alone cannot establish readable values. See [Recovering saved fields](ALCHEMY-COLLECTIONS.md#recovering-saved-fields) before restoring a copy. The original index recovery paths remain unverified.

Spend links can now consult an independent direct output recipe for an amount and script. Both revisions and the two coverage windows remain distinct. The second recipe cannot establish unspent status. Validation of additional legacy side stores is still outstanding.

## Bitcoin and Ordinals

The suggested names come from [Alchemy templates](../ui/shell/alchemy-presets.js), [ledger labels](../ui/shell/alchemy.js#L113), [ledger transitions](../experiment-b/alchemy_ledger.py) and [snapshot eligibility](../gateway_b_snapshot.go#L21). “Field match” means the recipe can collect that data. “Partial” flags missing or unproven service behaviour.

| 0.7.9 ID or layer | Dependency and availability | Alchemy equivalent and remaining work |
|---|---|---|
| `headers` | Selected-chain service, no independent build | **Field match** through Block headers or Block height and hash. Keep header selection, sync and verification outside recipes. The [header-only shortcut](../setup_base_recipe.go#L190) applies only to a specific single-header shape. |
| `blocks` | Headers, sparse verified bodies | **Field match** through Raw blocks for bytes, Fields for header, transaction count and transactions. Recipe coverage, retained Raw files and Core availability have different meanings. Preserve the provider and retention controls. |
| `tx-locator` | Blocks, sparse | **Partial** through Transaction locator. Ordered TXIDs and positions do not prove an efficient TXID-to-all-occurrences search, membership verification or repair parity. |
| `txo-spender` (TXIO, `txio` gate alias), `txio-links` | Blocks, sparse links in both directions | **Partial** through Output spender links for input references, Spends and Previous output lookup for resolved spends from Genesis. Preserve reverse lookup, native positions, sparse enrichment and unresolved status. An absent spender is not proof of an unspent coin. |
| `txio-values`, `txio-scripts` | Independent optional TXIO history, separately backfillable | **Field match** through Output values and Output scripts. Historical outputs also retains created outputs after spend. A combined recipe shares coverage and cannot inherit different old layer start heights by assumption. |
| `utxo-state` | Blocks from Genesis, continuous | **Partial** through UTXO set. Creation/spend events and live snapshot are distinct. Verify outpoint answers, BIP30, exact scripts, undo and deep-fork rebuild against the legacy 288-transition policy. |
| `address-state` | One current UTXO checkpoint | **Partial** through Address UTXOs and its live snapshot. Alchemy builds its own ledger from Genesis. Test reverse lookup, source-tip binding, stale refusal and [bare public keys](../experiment-b/alchemy_address.py#L33) separately from address formats. |
| `address-history` | Blocks, sparse historical payments | **Partial** through Address history. The [engine](../experiment-b/alchemy_ledger.py#L190) also emits spends despite the creation-focused label. Filter to creation for payment history. The current preset requires Genesis. Range sums do not establish current balances. |
| `sat-state`, displayed as `txio-sat-ranges` | Blocks from Genesis, optional retained history | **Partial** through Sat ranges for live state and Historical sat ranges for creation intervals. Use default FIFO. Test fees, losses, unspendables, BIP30, sat lookup and recovery against the old 12/144-block savepoints. Partial retained output coverage does not certify an entire height. |
| `satline` | Deferred in 0.7.9, depends on locator, spender and blocks | **Different scope**. Satline emits movement rows from Genesis. Preserve old saved traces separately. Forward/reverse on-demand search and resumable traces need separate verification. |
| `inscriptions` | Blocks, Lean or Full, mainnet origin 767430 | **Partial** through Inscription positions or Inscriptions. Script offsets alone do not establish legacy transaction-wide envelope ordinals, per-block counts, parser identity, content availability or current ownership. |
| `inscription-tx-locator` | [Private reveal-only derivation][private] bound to committed inscriptions | **Partial**. Reveal coordinates and TXIDs can be collected. A general Transaction locator does not provide the old optional reveal-only enrichment, empty-block coverage or reverse lookup by itself. |
| `inscription-numbering` | [Hidden historical lookup][lookup], depends on inscriptions | **Experimental** through Inscription numbers and Jubilee split. State starts at Genesis. Check pre/post-824544 numbering, fees and reinscriptions before claiming parity. Creation location is historical. |

[TXIO layer rules][layers], [retained sat presentation][timeline] and [legacy browse policy][browse] distinguish stored facts, browse caches and complete coverage. Only direct, eligible ledger collections offer saved snapshots. Filtered reports do not expose an unfiltered live set.

## Bitmap

[Fixed profiles][standard] distinguish authenticated generations. Only Standard Districts and replay Parcels execute in 0.7.9. The [Alchemy examples](../ui/shell/alchemy-protocols.js#L6) are editable starting points. No profile below has demonstrated end-to-end equivalence.

| 0.7.9 IDs | Dependency, status and closest Alchemy path |
|---|---|
| `bitmap-districts-standard-v1` | **Active**, blocks from 792435. Bitmap districts keeps the first eligible match but honours declared charset. [Standard rules][rules] require ASCII body bytes ignoring charset. Use exact bytes and verify full reveal ordering, eligibility and checked-empty continuity. |
| `bitmap-parcels-standard-v1-replay` | **Active**, selected Standard District plus blocks. Bitmap parcel candidates reads declared IDs. Optional [parent validation](../experiment-b/alchemy_ord.py) separately verifies direct spends. Still require the winning District ID among verified parents, authenticated target transaction count, first eligible parcel, unresolved-history handling and [replay evidence][replay]. Additional parents alone must not disqualify the winner. |
| `bitmap-parcels-standard-v1` | Earlier Standard District-dependent Parcel evidence is readable, execution deferred. Preserve original Sat-bound receipts separately from replay evidence. |
| `bitmap-districts-canonical`, `bitmap-parcels-canonical` | Inspection only. V1 starts at Genesis. Parcels depend on the matching District generation and blocks. Retain the original identity and evidence. |
| `bitmap-districts-canonical-v2`, `bitmap-parcels-canonical-v2` | Inspection only. Origin 792435, generation-specific District and parent evidence. Do not resume under Standard or an Alchemy hash. |
| `bitmap-district-chain-dev-v1`, `bitmap-parcel-chain-dev-v1` | Deferred [commitments over their respective V1 outcomes][chain]. Bitmap district chain uses a legacy registry and exact-byte matches. It does not certify identical inputs or supply a Parcel chain. |
| `bitmap-districts`, `bitmap-parcels`, `bitmap-chain` | Locked experimental definitions. Districts use blocks. Parcels require their bound District and blocks. Chain consumes completed District outcomes. Candidate recipes cannot authenticate earlier winners or commitments. |
| `bitmap`, `bitmap-compatibility` | Locked historical district rule over inscriptions and its dependent Terrain Claim Chains analysis. The original raw decimal rule does not exclude by MIME. Preserve candidate rejection reasons and comparison evidence. No equivalent comparison preset. |
| `bitmap-districts-*`, `bitmap-parcels-*`, `bitmap-chain-*` | [Dynamic saved instances][dynamic] with [32-hex suffixes][suffix], inspection only. Inventory each profile, answer set, linked instance, start height and rules hash. Preserve rather than guessing a translation. |

## Proposed migration format

Use a versioned manifest alongside the original profile. Each entry maps one legacy index instance to one or more recipe collections. Keep the original data read-only. The manifest describes how to verify and resume a conversion. It does not grant verified coverage.

| Entry | Required evidence |
|---|---|
| Source | Network and Genesis hash, source version, index and profile IDs, rules hash, dependencies and original checkpoint commitment |
| Target | Recipe text and fingerprint, interpreter version, revision, named vials, field types, units, source coordinates and key mapping |
| Coverage | Inclusive checked ranges with selected-chain anchors, explicit gaps, checked-empty receipts and earliest required history |
| Conversion | Choose per output among reuse by reference, lossless conversion, replay from a verified starting state, or legacy read-only access. Record the reason and required source data. |
| Verification | Per-range hashes, comparisons of ordered records and query answers, restart and rollback checks, last verified height and any failures |

Write each batch into a separate destination. Recheck the source anchor before publishing its receipt. A chain change invalidates affected receipts and their dependent entries. Resume only from a matching checkpoint. Switch the active reader atomically after verification and retain a pointer to the previous reader for rollback. An interrupted conversion must leave the old reader usable.

## Safe migration order

1. Inventory definitions, revisions, dependencies, retention and checked ranges read-only. Keep 0.7.9 data, settings and rollback executable isolated. [Base recipe migration](../setup_base_recipe.go#L171) handles setup choices only.
2. Offer a draft and explain cost before running. Group related vials only when origin, dependencies and retention agree. For example, retain sparse output values separately if the live UTXO set needs a Genesis replay. Timeline [vials share recipe coverage](../ui/shell/index-presentation.js#L44).
3. Run side by side against the same selected hashes. Compare ordered rows, query answers, exact bytes, empty versus missing heights, restart, reorg and repair. Require matching revision-bound checkpoints or rebuild in isolation. Never copy an old completion flag into a new recipe.
4. Prioritise reverse lookups and coverage checks, then service-level recovery and Bitmap parity. The [bounded parent test](../experiment-b/test_alchemy_parent_evidence.py) checks a real reveal with a supplied prior position and an unrelated control. It does not prove full historical coverage. Promote individually after evidence review and retain the old reader for unsupported outputs.

[catalog]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_catalog.go#L123-L264
[gate]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/release_availability.go#L11-L55
[caps]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_capabilities.go#L7-L37
[layout]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_layout.go#L30-L38
[private]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_sparse.go#L15
[lookup]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_catalog.go#L266-L324
[layers]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_layers.go#L20-L38
[timeline]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_timeline.go#L241-L260
[browse]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_browse.go#L89-L91
[standard]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_standard.go#L3-L31
[rules]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_canonical.go#L69-L95
[replay]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_canonical.go#L135-L154
[chain]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_chain_codec.go#L148-L179
[dynamic]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/index_runtime.go#L252-L289
[suffix]: https://github.com/Blockamoto/gateway/blob/60a085a5cd60edd5004a58457de04feb4b2c4914/bitmap_profiles.go#L258-L273
