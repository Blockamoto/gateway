# R15 Bitcoin-peer preview

The separately isolated R15 live-network preview is running:

- Peers: <http://127.0.0.1:50875/?resolve=peers.gateway>
- Flow builder: <http://127.0.0.1:50875/?resolve=indexes.gateway>
- Preserved offline examples: <http://127.0.0.1:65038/?resolve=indexes.gateway>

The live profile is `build/flow-builder-r15/live-peer-preview/profile`. Its
runtime and dedicated `Start-Live-Review.cmd` / `Stop-Live-Review.cmd` launchers
are alongside that profile. The checked process is PID 2148. A later restart
may allocate another port; the launcher prints the current address.

The executable is the same tested R15 builder binary as the offline preview:
`0a1bd6f4268eff892955c7e412c7950e44e2d0082beb479a947b7ab655d5a01b`.
All 53 referenced UI assets match the current source. This handoff adds a
separate running profile; it does not change the R15 application code or replace
the existing portable ZIP, earlier previews or installed profiles.

## Observed state

Checked on 5 November 2026 at 14:33 GMT (London):

| Item | Verified result |
| --- | --- |
| Bitcoin peers | 10 connected; networking remains enabled |
| Selected header height | 974,676, with 974,677 checked headers including genesis |
| New peer headers during this check | 68 |
| Header synchronization | Paused after catching up with connected peers' advertised target |
| Explicit block request | One request and one response, 1,429,760 bytes, 2,736 transactions |
| Derived indexing | No configured run, saved recipes, jobs or derived heads |
| Raw retention | Off; no retained Raw store or copied block bodies |
| Core and sharing | Core RPC, Core mounting, serving and sharing remain off |

The selected block hash is
`00000000000000000001c298b5327120e8594459955ad6bbde7ce36decadfd65`.
Peer counts can change. The header height is a checked snapshot, not a claim
that this paused preview continuously tracks the latest Bitcoin tip. Resume
headers explicitly when you want it to follow new tips.

The live profile starts with no saved recipes. Use its New flow/import controls
to experiment, or keep using the offline preview for the six saved examples and
the edited block-one result. Creating or saving a recipe does not start indexing;
execution still requires adding and arming a track and reviewing Start.

## What was copied and tested

Seven stable files were copied from the earlier R14 live preview, including its
checked header chain through height 974,608 and its non-indexing settings. The
mutable peer-discovery database, runtime token, ownership marker and lock were
not copied. The previous one-block download was not stored on disk, so no body
was carried into this profile.

The new process accepted the copied chain and connected independently. Header
catch-up was limited to 120 seconds or an observed increase of 10,000 headers,
whichever came first. It reached the connected peers' target after about 1.08
seconds and 68 new headers, then was explicitly paused. The observed header
boundary is polled and is not a hard byte quota.

Before the explicit block lookup, the downloader had made no body requests.
The one selected-tip lookup used a 90-second request timeout and a maximum
serialized Bitcoin body size of 4,000,000 bytes. It completed in about 9.5
seconds, with one actual wire request/response and no remaining download work.
There was no historical body scan, automatic derived indexing or Raw retention.
These bounds describe this verification run; later user-requested actions have
their own review and range controls.

The body is reported as `header_anchored`: its selected-header identity,
transaction Merkle root and witness commitment were checked. This is not full
script/UTXO consensus validation, full-chain derived-index parity or positive
complete-prefix native Parcel evidence. The missing Parcel prerequisite prefix
was not downloaded.

## Preservation and receipts

The original R14 live process remains on port 55693 with its headers paused at
974,608. Its seven copied durable files have identical before/after hashes. Its
normal peer-discovery bookkeeping may continue independently. The R15 offline
preview and its six saved recipes remain separate and unchanged.

Evidence is local:

- `build/flow-builder-r15/live-preview-evidence/r14-live-source-before.json`:
  independent source/profile/clone preflight.
- `build/flow-builder-r15/live-peer-preview/clone-receipt.json` and
  `live-verification.json`: exact copied-file hashes, header/body limits and
  final observed state.
- `build/flow-builder-r15/live-peer-preview/header-catchup-trace.json` and
  `explicit-selected-block.json`: fresh peer-header and body evidence.
- `build/flow-builder-r15/compiled-assets-live-peer-preview.json`: compiled
  asset parity.
- `build/flow-builder-r15/live-peer-preview/browser-review/receipt.json`:
  actual Peers and Recipe screens at 1440/430px, four screenshots, no browser
  errors or horizontal overflow. GET-only viewing left the run, recipe list,
  body counters and eight inspected persisted state files unchanged.
- `build/flow-builder-r15/live-peer-preview/final-audit.json`: independent
  running-process, header and original-profile preservation checks.

The initial verifier assumed an import-only header status field and a populated
downloader object. This existing-chain profile correctly omits that import field
and initially has no downloader. The verifier was corrected to handle those
states; the earlier attempt receipts and logs are retained. No product code was
changed for those checks.

Themes, graphical theme authoring and 0.8.1 interface modules remain deferred.
Main, 0.7.9, Render, installed data and model settings were not changed.
