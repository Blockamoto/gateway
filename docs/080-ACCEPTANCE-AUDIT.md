# 0.8.0 acceptance audit — 2026-11-05

The R14 implementation and isolated previews are ready for bounded local review.
This audit found no additional concrete implementation defect. It does **not**
certify universal old-profile migration, full-chain throughput or positive
production native Parcel parity. Those evidence boundaries remain explicit below.
The original offline preview, packages and installed data remain preserved.

## Working previews

- Live Bitcoin peers: <http://127.0.0.1:55693/?resolve=peers.gateway>.
  The same profile's editor is <http://127.0.0.1:55693/?resolve=indexes.gateway>.
  R14 PID 21308 at verification; separate profile
  `build/flow-native-v4-r14-live-preview/profile`.
- Offline authored block-one example:
  <http://127.0.0.1:57812/?resolve=indexes.gateway>, PID 26640 at verification.
  Its reviewed edited flow has committed `inputs=2`, `witness_items=0`.

The live profile imported and checked the existing 969,480-header baseline, then
checked 5,129 additional headers from Bitcoin peers to selected height 974608.
One explicit request fetched the previously unseeded 1,617,617-byte block at
that height. The response reports matching selected header/hash, proof of work,
transaction Merkle root and witness commitment, with full consensus validation
explicitly false. Transport counters show one request and one response. No
automatic block request preceded that action, no Raw store or derived head was
created, and the timeline remains unconfigured with no run.

Peers stay enabled. Header synchronization is deliberately **paused** at the
checked snapshot; it is not a continuously fresh tip. Open the Headers track and
use its Live control to resume header synchronization if desired. Opening or
editing a recipe does not start its historical indexing: arm and review Start
explicitly. Core RPC/mounting, serving and cache sharing are off. Raw retention
is off. The preview acquired no historical block prefix. Header acquisition was
bounded by time/count polling followed by an explicit pause, not by a claimed
hard total-network-byte quota. `storage_cap_mb` is not a cap on all profile files.

Primary receipt: `build/flow-native-v4-r14-live-preview/live-verification.json`.
Its independent audit and read-only browser evidence sit beside that receipt.

## Requested behavior and acceptance evidence

| Request | Implemented behavior and evidence boundary |
| --- | --- |
| Real flow editor inside the existing expandable top-left panel | Actual executable graphs, named ports, instruction/expression and table controls, validation, immutable save/import/export and reviewed execution. R14 headless browser verifies 47 graph families and an edited flow on authentic block one. Prior visible Chrome evidence queried the committed R12 result; it is not relabeled as new manual R14 authoring. |
| Recreate existing indexes through guided graphs | All 27 native definitions round-trip through the general graph representation and common compiler. Enabled native derivations execute actual JSON; native codecs retain their specific storage/query contracts. Family differentials are in `080-PARITY-MATRIX.md`. This is not a claim that every graph was manually rebuilt from an empty canvas or every family replayed over all history. |
| Bitcoin-aware core and composable higher protocols | Current inventory, District and v4 Parcel producers use pinned Bitcoin-byte compositions. Generic evidence primitives expose checked facts; higher-protocol decisions remain in ordinary instructions. Frozen readers and proof/physical codecs retain explicit roles. |
| Custom metadata/metaprotocol tracks, origins, dependencies and hierarchy | Saved custom projections and typed tables, recursive dependency scheduling/lineage and exact checkpoint inputs are implemented. Presentation hierarchy is separate from execution dependency and permission. Custom outputs have their own committed-output view; they do not automatically acquire every native Explorer view or continuous native coverage ribbon. |
| Selectable tracks, Arm/Live and deliberate execution | Tracks, finite/Live scheduling, Stop/Pause/restart and selected-authority recovery have recorded focused coverage. Real bounded bodies and controlled selected-chain changes are distinct from observed public-chain reorganizations. The live preview itself leaves all derived indexing off. |
| Exact executable JSON and fingerprint | Editor/API expose the exact **stored** JSON fingerprint, semantic identity and immutable revision. Imported formatting may be canonicalized; export/hash claims apply to the saved bytes. |
| Preservation and practical efficiency | Old data is not silently adopted or reinterpreted. Actual 0.7.9→R12 Lean/Full checks, separate R13 optional-ID recovery and R14 exact locator bytes cover their specified cases. R14's three paired samples show a 6.0% median flush reduction but no demonstrated total-runtime improvement. |
| Live Bitcoin-peer testable preview and clear handoff | Current separate R14 network profile and offline authored example are available above; source/binary identity, checks, constraints and compatibility are recorded in this audit and the handoff. |

The scope audit recovered direct instructions from the coordinator chat
"Release notes clarification": Oct 30 guided reconstruction/custom tracks
(turn `01a18a4c-6efc-7a90-a861-5a3768e00b54`), Oct 31 live Bitcoin-peer preview
(`01a191e9-f099-7452-816d-67852ce105b5`), and Nov 2 real integrated engine
(`01a19d82-99e7-75b1-be3a-aaec2c116246`). Later operation-to-source help was
recorded as a directional note; an exhaustive operation audit or inline source
inspector is not claimed. Custom executable functions,
custom tabs/views and modular interface loading remain deferred to 0.8.1.

## Compatibility and unresolved evidence

Reading old layouts preserves their bytes. Explicitly saving a display hierarchy
writes layout schema 3, which **0.7.9 cannot read**. Keep separate versioned
profiles or a copy of the former layout when a downgrade is required. This is
separate from index-store compatibility.

Frozen v3 Parcel generations remain readable under their original identity; v4
uses separate profile/storage identity. Missing, orphaned or mismatched optional
inscription-ID heads require reviewed repair or explicit IDs-off continuation;
they are not silently adopted or backfilled. Old historical writer gates remain.

Positive production native Parcel acceptance still requires a complete selected
provider prefix from genesis through the known child at 843701: **843,702
heights**, plus exact District coverage for **51,267 heights** from 792435 through
843701. The recorded configured Core inventory lacks 709,623 selected bodies
through that child; other inspected sparse sources do not supply the complete
prefix. That count describes the Core inventory, not an exhaustive union of every
possible cache. A new network connection and one current body do not close it.

Closing that acceptance gap requires provisioning the missing historical bodies
or an existing compatible complete provider store, then explicitly building and
checking the prerequisite coverage. That is a substantial data/storage/runtime
decision; no mass historical acquisition was started. Existing authentic bounded
parent proofs and controlled native-positive fixtures remain useful evidence,
but cannot substitute for this complete production test. Full parity must stay
unclaimed until that work is possible and passes.

Full-chain throughput and hardware power-loss behavior also remain unproven.
Focused R14 checks total 108 passing named checks and one opt-in diagnostic skip;
older broad regression snapshots are preserved separately. No fresh whole-package
R14 run or race-detector run is claimed. R14's unchanged sync/receipt contract,
failure/retry tests and exact persistent bytes establish the bounded durability
behavior that was actually checked.
