# 0.8.0 portable preview validation

Current R14 block-one preview (2026-11-05):
<http://127.0.0.1:57812/?resolve=indexes.gateway>, PID 26640 at verification.
Its isolated offline profile is `build/flow-native-v4-r14-preview/profile`.
The tested executable SHA-256 is
`905ffcf4aabe9517137006fb0be58d92063fd947d3daa029a83d493f9bd0dacc`.

The separate current **live Bitcoin-peer preview** is
<http://127.0.0.1:55693/?resolve=peers.gateway>, PID 21308 at verification,
under `build/flow-native-v4-r14-live-preview`. It checked 5,129 peer headers after
the 969,480-header baseline and fetched exactly one 1,617,617-byte current body at
height 974608. Header/hash/PoW/Merkle/witness checks passed; full consensus is false.
Peer networking remains enabled with headers paused at that selected snapshot.
The timeline is unconfigured, no run or derived head exists, and Raw retention
is off. The original offline example above is unchanged.

`live-verification.json` and `independent-audit.json` in that directory bind the
bounded network evidence. This closes the current network-preview deliverable,
not full-chain or positive native Parcel acceptance. The final scope/compatibility
check is `080-ACCEPTANCE-AUDIT.md`; the refreshed package is the R14 handoff v2.

## Current R14 follow-up

| Check | Result |
| --- | --- |
| Changed-path Go | 108 passing named checks, one opt-in populated-island diagnostic skipped, 54 top-level checks across two nonoverlapping runs. Main run 215.051 s; explicit immutable-commit collision/retry 1.557 s. `build/locator-flush-followup/evidence/r14-focused-go-summary.json`. |
| Authentic TX Locator prefix | Genesis–200, 206 transaction positions, all 506 persistent files byte-identical to R13. Reuse and restart reuse read zero sources. Three pairs give median flush 21.772→20.472 s, total initial 61.734→62.484 s; no demonstrated end-to-end speedup. All observations are retained in `build/locator-flush-followup/repeated-comparison.json`. |
| Actual editor | 47 graph families; save/export/import and reviewed Start; exact covered block-one rows `inputs=2`, `witness_items=0`; one source read, zero page errors. `build/flow-native-v4-r14-preview/program-browser-evidence/result.json`. |
| Compiled Bitmap API | Four check groups, 73 calls, exact current V4/frozen V3 identities and admission boundaries. `build/flow-native-v4-r14-native-api/result.json`. Polling-call counts may differ between runs. |
| Candidate package | All 123 manifest entries and 124 ZIP files verified; all 58 recipe files equal R13. `build/locator-flush-followup/evidence/r14-independent-manifest-audit.json`. Final handoff refreshes docs and adds its validation summary/screenshots separately. |

The browser/API checks overlapped Go verification and provide correctness
evidence only. Their combined receipt is
`build/flow-native-v4-r14-preview/validation-summary.json`. The input count of two
comes from an edited increment of two over one real Bitcoin input. Empty protocol
results at block one and genesis-only API admission do not prove positive Parcel
coverage. The prior R13/R12 evidence below remains separately attributed.

Preserved R12 block-1 preview (2026-11-04): <http://127.0.0.1:49213/>,
reopened as PID 27260 after the interruption. The original PID 28448 and test
receipts remain preserved; `build/flow-native-v4-r12-preview/preview-resumed.json`
records the reopened profile and verified executable identity. See the
[plain-English handoff](080-FLOW-HANDOFF.md) and
[engine ledger](080-ENGINE-LEDGER.md) for exact artifact and test receipts.

## Preserved R12 verified candidate

The candidate package is `build/portable-v0.8.0-flow-native-v4-r12`, with ZIP
`build/Gateway-v0.8.0-flow-native-v4-r12-preview.zip`. Its executable SHA-256 is
`0efbc2e45b27eab922ac7d6c286afc7e7a8d9b57bcdae200b7b8548f5aa2519b`.
The build comes from dirty source based on
`09ba2f93c232dfdd242592c1e3a3a6ae45243ad6`; it is a local development preview,
not a clean committed release. Updates and installers are disabled.

Independent read-only verification in
`build/streaming-v2-evidence/native-v4-r12-package-check.json` passes all 123
manifest payload hashes and all 124 ZIP entries, including exact paths and
uncompressed bytes. All seventeen public protocol documents equal the current
repository. The original eight protocols equal preserved R8, and all 27 frozen
builtins equal R8, R11 and the repository. Private candidate recipes are excluded.
This verifies the candidate package; a later handoff copy with refreshed
documentation requires its own integrity check.

| R12 check | Recorded result |
| --- | --- |
| Native API | PASS: four check groups and 75 calls in `build/flow-native-v4-r12-native-api/result.json`. Covers current V4/frozen V3 profile separation, unchanged six District/seven Parcel rules, old-generation and unsupported-work refusals, explicit evidence-route admission, missing-prefix refusal and District-origin planning. Its offline genesis-only scope does not prove positive Parcel coverage or Live behavior. |
| Basic flow browser | PASS: `build/flow-native-v4-r12-preview/browser-evidence/result.json`. Thirteen checks cover graph editing, invalid-save fencing, selected outputs/undo, persistence, server validation, saved round trip, JSON export/import, committed output, missing coverage, pane maximize, timeline arming and reviewed real block-1 execution with two retained tables. The recorded run is complete. |
| Program browser | PASS: `build/flow-native-v4-r12-preview/program-browser-evidence/result.json`. All 47 native/core/protocol graph families were admitted. The edited input-state flow completed reviewed block-1 execution with `inputs = 2`, `witness_items = 0`; the GUI displayed its two committed state entries, exposed reviewed rebuild and hid sparse range export. Import/export, exact JSON bytes, large structured graph save, composition, named ports and streaming-inventory editing were checked. No page errors were recorded. |
| Native-output editor | PASS: `build/flow-native-v4-r12-preview/sink-browser-evidence/result.json`. Coin `prevouts` and Sat `identities`/`lost`/`incarnations` declarations were reconstructed through editor controls with their semantic identities preserved. Both definitions validated and saved; no indexing was started and no page errors were recorded. |
| Process/API smoke | PASS: `build/flow-native-v4-r12-smoke/smoke-results.json`. Twenty-six definitions were validated/saved; 23 execute in the authentic block-1 fixture. The three full V4 Parcel definitions are admission-only there because their exact native District checkpoint dependency is absent. All eleven execution/reuse/restart groups completed. The 14-recipe cohort used one shared source read; its reuse and post-restart reuse used zero. |
| Native mainnet cohort | PASS: `build/flow-native-v4-r12-mainnet/native-792435-792442/result.json`. Authentic blocks 792435–792442 advanced both native checkpoints to 792442 with eight source reads, eight owned verifications and zero host inventory extractions. Reuse read no sources. The first block has 877 occurrences and one District winner plus one candidate; these are not range totals. Current V4 missing-prefix and frozen V3 nonbuildable refusals remained enforced. |
| Custom mainnet cohorts | PASS: `build/flow-native-v4-r12-mainnet/flows-792435-792442/result.json` and `flows-908657/result.json`. All nine recipes completed the eight-block range, including corrected public inventory and all three full V4 compositions; the cohort used eight source reads/owned verifications and zero host inventory extractions. Inventory, metadata and properties also completed real block 908657, with 5,505 inventory rows and 56 metadata/property rows each. Both cohorts reused committed output with zero source reads. Empty Parcel results do not establish a positive validated relationship. |
| Visible Chrome output query after reopen | PASS: `build/flow-native-v4-r12-preview/visible-chrome-evidence.json`. Selecting the saved input-state flow and reading height 1 returned the same committed checkpoint, two state entries, `inputs = 2` and `witness_items = 0`. The reviewed rebuild control was present and sparse range export absent. This visible check queried existing output; graph authoring, reviewed execution and exact download-byte verification are the separate headless browser results. No new run was started by this query. |

The block-1 preview and native API fixture have bounded local evidence. These
checks do not establish full-chain throughput, complete Bitcoin consensus or a
production complete-prefix Parcel index. The earlier R10 browser-readiness and
public inventory row-key failures remain recorded in the ledger; the current
candidate contains their reviewed corrections without relabeling those runs.
The input value of two comes from the deliberately edited increment of two over
one real Bitcoin input. Process timings and full evidence boundaries are recorded
in the ledger; these correctness runs are not quiet throughput benchmarks.

## Historical R8 flow preview

The R8 preview was <http://127.0.0.1:57818/> at validation time. Its following
artifact, browser and regression results describe R8, not the current R12 binary.

R8 contains 113 verified files and runs in a dedicated offline profile. Actual
headless Edge admits all 38 graph fixtures, creates/runs a modified input-state
graph, compares exact JSON download bytes, and reconstructs Coin/Sat native
outputs with unchanged semantic identities. The v1 browser flow also commits
two output tables from real block 1. Process/API smoke covers immutable recipes,
reviewed runs, committed output, reuse and process restart on this package.

Visible Chrome now covers the existing Recipe pane/maximize, creation/editing,
validation/save, witness JSON import, saved reload, incomplete-connection save
fencing, timeline placement/arming, reviewed block-1 execution and committed
output queries. Evidence and screenshots are under
`build/flow-final-r8-preview/visible-chrome-evidence/`. The input-state result is
`inputs = 2`, `witness_items = 0`, with one source read and no host inscription
extractions. The earlier initialization failure is historical. Visible Chrome's
download event timed out and the browser tool denied access to its downloads
page; exact file-byte comparison is the separate headless result.

The final broader Recipe/IndexRun regression passes: **744 named checks**
(460 top-level tests), zero failures and six opt-in/external-fixture skips,
in **937.660 seconds**. Exact output is in
`build/flow-final-regression-clean.jsonl`; the command and skip reasons are in
`build/flow-final-regression-summary.json`. Full-chain throughput, complete
consensus validation and a positive mainnet validated Parcel remain outside
the bounded evidence.

The following sections are the historical earlier native-preview receipt;
their URL, PID, source revision, file count and remaining-acceptance status do
not describe R8 or R12.

## Earlier native-recipe preview

The earlier local preview was `http://127.0.0.1:52108/?resolve=indexes.gateway`,
PID 9060 at validation time. It uses the disposable profile
`C:\Users\camer\AppData\Local\Temp\gateway-080-portable-api-3\profile`.
The profile contains authenticated genesis/block-1 header fixtures and the actual
215-byte mainnet block 1, plus four clearly named QA recipe tracks. It contains
no full mainnet prefix, UTXO, Sat or TXIO generation.

## Artifact identity

- Source: `f60e3537162b9c70e0c6e0a6c8e731c019ca2641`, branch `0.8.0`.
- Build manifest reports `source_dirty:false`; later documentation commits record
  this validation and do not change the packaged executable's source identity.
- Executable: `build/portable-v0.8.0-reviewed/GatewayClient.exe`, 19,311,104 bytes.
- ZIP: `build/Gateway-v0.8.0-reviewed-portable-preview-windows-amd64.zip`.
- ZIP SHA-256: `b7036da18f3e5b5a58d594ff935ca1cc9c045a1b0f5cbbb348c0641100f9e3e9`.
- All 89 packaged file hashes and their exact ZIP payloads verified; ZIP CRC
  checks pass. PE version and product resources both report 0.8.0.
- The earlier unaccepted build is preserved separately and is not this artifact.

The build disables update delivery. Runtime checks confirm offline/Core-disabled/
Core-mount-disabled settings, disabled sharing/LAN/cache/graph choices, and update
status `disabled`. The optional companion is packaged with its separate preview
identity; no extension, native host or integration was registered or installed.

## Actual process/API exercise

`scripts/test-portable-recipes.py` starts and stops the actual packaged executable
in a new disposable profile. The successful evidence is
`%TEMP%/gateway-080-portable-api-3/smoke-results.json`.

| Exercise | Observed result |
| --- | --- |
| Compile, validate, save and reload actual documents | All four saved recipes are validated and runnable. The smoke exposed and fixed the missing header/Raw registry Arm capability flag. |
| `qa-headers`, origin/In/Out 1 | Complete; one source read, zero body decodes and zero inscription extractions. |
| `qa-raw` + `qa-fees`, origin/In/Out 1 | Complete; one shared body acquisition, one owned ordered-source verification, no inscription extraction. The counters include two decode stages; no single-decode claim is made. |
| Reuse the completed Raw/fee range | Complete; zero source reads or decodes. |
| `qa-child` with exact saved `qa-fees` totals checkpoint | Complete as a child-only run; one source read, one copied typed row, no implicit parent writer. |
| Stop, restart and repeat completed Raw/fee work | Complete; zero source reads or decodes. All saved outputs remain covered and queryable. |
| Native state side effects | No native Coin, Sat or TXIO head is created. |

The earlier focused/wider family and lifecycle suites are recorded in
`080-ENGINE-LEDGER.md` and the linked parity matrix. This continuation adds 151
passing wider fee/state checks, 33 final fee/source/release checks, the corrected
registry/source subset, guided/narrow DOM round trips and both workspace browser
suites. The older transaction workspace test fixture was updated for read-only
registry/hierarchy routes and its navigation-address selector; product navigation
was unchanged.

## Earlier preview’s remaining acceptance

Visible Chrome acceptance is **not completed**. Both the supported Windows
Computer Use runtime and the dedicated browser tool fail before JavaScript or
browser initialization with:

```
failed to write kernel assets: The system cannot find the path specified. (os error 3)
```

Kernel resets and the final attempt to open this exact preview produce the same
error. No visible click, screenshot or browser observation is claimed. The process/
API and headless source-identical checks are separate evidence. The Codex tool
runtime needs repair/restart before that acceptance can continue.

Full-chain throughput, peak memory and a positive mainnet Bitmap Parcel remain
outside the bounded fixtures. Bitcoin source checks are not full script/UTXO
consensus validation. All changes are on `0.8.0`; main, 0.7.9, Render, installed
user data and the preserved experiment were not changed.
## R13 follow-up — 2026-11-05

The preserved R13 isolated block-one preview is
<http://127.0.0.1:51536/?resolve=indexes.gateway>, PID 1004 at verification.
It runs executable SHA-256
`eb08789666bd42744f4e954cd2024d0766fe6b822ca6023d140923cabed2385c`
from `build/portable-v0.8.0-flow-native-v4-r13`. Its offline profile is
`build/flow-native-v4-r13-preview/profile`; no installed profile was opened.

`build/flow-native-v4-r13-preview/program-browser-evidence/result.json`
passes the actual editor's 47 native/core/protocol graph families, edited
arithmetic, validation/save/export/import, reviewed execution and committed
block-one state. The saved counter produces `inputs = 2`, `witness_items = 0`;
page errors are empty. This remains an edited counting policy over one real
Bitcoin input. The R13 screenshots are its own, not the preserved R12 images.
`build/flow-native-v4-r13-native-api/result.json` passes the compiled Bitmap
API's exact current/frozen profiles and admission boundaries.

The public API comparison at
`build/recipe-readiness-api-r13/comparison-summary.json` uses identical custom
recipes on separate copies of an actual old-written native seed. All recipe
bytes, semantics, revisions and complete paged outputs match R12. Both versions
read one source block initially and zero on reuse and process-restart reuse;
the seed's native files are unchanged. Initial plan latency was 1.160 s versus
0.185 s, run completion 8.431 s versus 2.328 s, reuse 4.365 s versus 1.438 s,
and restart reuse 3.080 s versus 1.215 s. Inventory warm reads averaged 277 ms
versus 84 ms over three samples. These are host-load-dependent observations,
not guaranteed full-chain throughput.

Separate warm Go measurements are in
`build/streaming-v2-evidence/post-r12/readiness-comparison.json`: inventory
resolution 157.291 ms to 35.215 ms and Parcel resolution 339.713 ms to 47.471 ms,
with allocated bytes reduced by 92.7% and 93.4%. Core resolution time was
essentially unchanged. Setup warms the successful-compilation memo; the three
iterations are not cold-start or quiet benchmark measurements. The memo stores
immutable text, never disk or coverage authority, and its byte limit is not RSS.

Authentic genesis–200 native prefix evidence is recorded separately in
`build/parcel-real-prefix-r13/final-summary.json`. That experiment runs the
preserved **R12 executable**, despite the experiment directory's R13 suffix.
It constructs Raw, TX Locator, IO Links, Coin and Sat coverage through public
reviewed runs. An independent public-output audit checks every Raw anchor,
206 transaction locators, all 204 live coins, five actual spends and ten FIFO
Sat examples. Reuse and restart preserve output and read zero blocks.

The first 600-second wait ended at durable height 154 while TX Locator remained
staged. Public Resume rebuilt its discarded stage and completed in 634.593 s,
including a 113.938-second final storage flush. Total source acquisitions were
356 (155 initial plus 201 resumed), with 201 ordered verifications. This exposes
a practical durability-latency limitation; it does not establish full-chain
throughput. The timeout, rejected new Start while paused, and initial Raw
inventory `rebuilding` observation remain in the evidence history.

The complete positive native Parcel prerequisite remains unavailable locally.
The known child at 843701 needs provider coverage for 843,702 heights and exact
District coverage for 51,267 heights. The read-only Core storage inventory lacks
709,623 selected bodies through that child; storage-header availability alone
does not validate a body or establish provider coverage. The exact assessment is
`build/parcel-complete-prefix-assessment-r13/feasibility.json`. No coverage was
invented and no positive native Parcel/full-consensus claim follows from these
early-prefix or bounded ancestry checks.
