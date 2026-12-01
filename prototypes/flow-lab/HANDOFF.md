# Gateway Flow Lab — isolated prototype

This is a local design and feasibility prototype, using only invented data.
All files live in `prototypes/flow-lab`; no existing engine/UI source, portable
preview, installed data, profile, index or release configuration is modified.

## Run and scope

Run `node server.cjs` from this directory. The loopback-only static server picks
a free port and writes its URL/PID to ignored `runtime.json`. The server has a
five-path static allowlist and no API. The page has `connect-src 'none'`, no
external assets and no application data requests. Leave this explicitly
requested preview running for user review. Stop only its recorded PID when
the preview is no longer needed. No global process or port cleanup is needed.

The design is saved under the dedicated browser key
`gateway.flow-lab.prototype.v1`. Export/import uses `gateway-flow-design-v1`,
with `productionExecutable: false`. It is deliberately not the existing engine
recipe format. The only downloads are user-selected design or fixture-result JSON.

## Interaction model

- Grouped library, 32 configurable nodes and 23 examples including an empty canvas.
- Typed clickable ports, multiple required inputs, optional inputs, output fan-out,
  independent retained outputs, explicit incompatible/cycle rejection.
- Add, rename, configure, drag, pan, zoom, arrange, remove, disconnect, undo/redo.
  Connection dropdowns provide a keyboard-friendly alternative to the canvas.
- Fit supplies an overview; large examples start at a readable zoom. Double-click
  a node header, click the zoom percentage, or use Inspector Focus for 100% detail.
- Edit the deterministic three-block fixture; evaluation follows graph dependencies.
  Source failure, missing inputs and schematic boundaries block their downstream
  branches without fabricating data. Old results clear after semantic edits.
- Inspect any output port, export its rows, or inspect/import the whole design JSON.

## What actually executes

All execution is **fixture-only, with production equivalence unproven**.
The default fixture contains 3 synthetic blocks, 6 transactions, 8 outputs,
3 ordinary inputs and 3 simplified inscription envelopes. It is decoded mock
input, not serialized/cryptographically verified Bitcoin data.

Implemented calculations: header/block projections, hash-only mock projection,
transaction positions, output values/scripts, input-to-earlier-output joins with
pending misses, exact bounded fixture fee arithmetic and per-block fee offsets,
empty-boundary UTXO changes, P2PKH-pattern destination labels, reverse grouping,
opcode/push tokenization, a configurable envelope grammar subset, basic Ord field
and synthetic-ID interpretation, illustrative District grammar and first winners.
Lean and Full are separate outputs; conventional-ID and saved-ID examples expose
the relevant projections. Saved-ID enrichment currently re-derives from the
fixture; it does not read a retained checkpoint. The legacy-address example
executes the shared P2PKH subset, not full legacy/current rule differences.

The denomination example explicitly composes marker detection, tag selection,
output-index selection, counting, unit allocation and a one-hop tracing policy.
Default 60 sats / 10 gives 6 hypothetical units; proportional-floor tracing to
40/15 outputs assigns 4/1 units and retains 1 unallocated unit. First-output and
stop-at-spend policies are separately selectable. These are hypothetical rules,
not Bitcoin denominations, tokens, ordinal identities, or validated provenance.

## Deliberate boundaries and gaps

- Sat identity/current ranges/history, canonical numbering, checked parent replay,
  validated Parcel results, external Core fees, checkpoint/reorg recovery remain
  schematic. Their downstream outputs publish no rows. Parcel composition exposes
  its distinct District, target-count, reveal and checked-proof inputs.
- Core sources expose bytes and positions; Ord marker/tag rules live in separate
  downstream nodes. The prototype does not use Gateway's baked-in reveal parser.
- UTXO starts empty at the fixture boundary, not genesis. No BIP30, coinbase
  maturity, unspendable filtering, missing historical prefix recovery or complete
  monetary/consensus validation. Duplicate txids are rejected as unsupported.
- Destination labels are script hashes, not actual encoded addresses. Only a
  P2PKH byte-template subset is implemented. No native query or reverse-page parity.
- Ord parsing omits Taproot validation, pushnum/stutter/curses, complete malformed
  envelope semantics, numbering, duplicate-tag policy, metadata, delegation and
  ownership. Every witness element is offered to the tokenizer explicitly.
- No generic reusable recipe-produced streaming source, durable state adapter,
  real byte decoder/proof checker, revision pinning, native codec, checkpoint,
  retention ownership, scheduler, Live, large-chain performance or production JSON
  compiler is implemented. There is no claim of equivalence from matching toy rows.

## Grounding

The examples reflect `ui/shell/index-timeline.js` (categories/visible layers),
`index_catalog.go` (native variants), `release_availability.go` and
`bitmap_capabilities.go` (gates). State/evidence distinctions follow
`docs/080-RETAINED-LAYER-AUDIT.md`, `080-TXIO-SOURCE-LOOKUPS.md`,
`080-NATIVE-CURRENT-ADDRESSES.md`, `080-NATIVE-SATS.md`,
`080-NATIVE-BITMAP-PARCELS.md` and `080-COMPACT-FEES.md`.

## Validation

`node test-engine.cjs` validates all 23 examples and expected fixture values,
pending creation evidence, blocked provenance, token errors, type mismatch,
cycles, allocation/remainder conservation and a changed-input fee result.

`node test-ui.cjs` uses the preinstalled Playwright package and an isolated
headless Edge session against **only this new static app**, never the existing
Gateway preview or a user browser. It covers node add/remove, pointer dragging,
port wiring, wire selection/disconnection, incompatible rejection, undo,
configuration edits, fixture editing, JSON round-trip/reload, focused zoom,
all examples, and 390px page width. It fails on page errors or any non-static/
external/API request. Ignored `qa/` holds result JSON and inspected screenshots.

Next design questions: reusable subgraphs versus expanded primitives; event
streams versus snapshots/deltas; explicit evidence ports and coverage failures;
schema-preserving generic transforms; and how to surface historical requirements
before any real indexing starts. Production implementation requires its own review.
