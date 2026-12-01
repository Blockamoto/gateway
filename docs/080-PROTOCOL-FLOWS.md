# Protocol recipes over Bitcoin bytes

The protocol examples in `recipes/protocols` use `bitcoin.events` and ordinary
typed instructions. The source does not run an inscription parser. Witness
selection, envelope scanning, tag policy, identity and field interpretation are
visible in the executable document and its expanded graph.

`ui/shell/recipe-ord-flow.js` constructs the Ord document as an authoring template,
not a runtime node. `scripts/generate-ord-flow.js` writes the standalone recipe
and expands it with existing District/Parcel programs. The general
`GatewayRecipeFlowProgram.compose` transformation also powers **Compose after
output**: select one typed row producer and import a consumer recipe. Variables
receive separate namespaces, consumer fields connect to the produced row and
declarations stay explicit. Missing fields and colliding aliases are errors.

## Contract

The Ord recipe follows Gateway's existing unversioned witness-leaf selection
and envelope cursor contract: exclude coinbase, remove an annex when applicable,
select the candidate script, tokenize all of it, and reject all envelopes in an
input with malformed syntax. The scanner preserves consumed opcodes, stutter,
push-number normalization, completed-envelope ordering and byte offsets. It does
not assert prevout P2TR type or validate a control block/signature.

Outputs include raw payload pushes and grouped tag bytes, body/content hashes,
content type/encoding bytes, concatenated metadata, parent/delegate references,
pointer presence/value, positional and conventional IDs, and parser flags.
Optional pointers/delegates have explicit presence flags. Canonical global
numbering and sat ownership are not inferred. Raw properties remain available
in grouped tags; separate ordinary recipes decode metadata and properties.

The scanner was checked against the pinned
[Ord implementation](https://github.com/ordinals/ord/blob/03c9b87b14fe1e2c38191b860a08988345ec4e5f/src/inscriptions/envelope.rs).
The parity target is Gateway's existing parser and stated policy, not all future
Ord releases. General primitives added are boolean operations, unsigned bit
masking, bounded little-endian encoding, SHA-256, byte reversal/trimming and
immutable object updates. Script/list/byte and control primitives do the rest.

The typed control-tree limit is 1024 instructions beneath the outer event loop. Per-scope 256-instruction,
depth, request size and event work limits remain. The legacy scalar instruction
limit is unchanged. A budget failure cannot publish completed negative coverage.

## Evidence

`TestRecipeOrdFlowRealBlockParity` matches all **877** envelopes in authenticated
mainnet block **792435**: payloads, grouped fields, body bytes/hashes, IDs, offsets,
input/envelope order and flags. It also checks sparse output serialization.
Controlled policy fixtures cover malformed pushes after valid envelopes, opcode
aborts, unterminated envelopes, stutter, nonminimal empty pushes, push numbers,
duplicate/unpaired tags, empty values, pointers, references, annexes and push
sizes through 65,536 bytes. They are separate from raw-block authentication.

The original eight protocol graphs pass independent Go admission and remain
byte-identical to the R8 handoff. Each full Parcel graph
contains 1195 primitives. Structured requests fit the existing 256 KiB limit;
the UI avoids an extra layer of string escaping for safely representable v2
graphs. JSON requiring exact integer tokens retains the text-preserving path.

`TestRecipeProtocolTablesRealParityAndReviewedCohort` confirms identical typed
COW state roots for District and Parcel-candidate programs on real block 792435,
whether fed by the existing reveal source or the expanded Bitcoin pipeline.
Roots survive reopening. A reviewed public cohort runs the new Ord/metadata/properties/District/
candidate recipes with **one source read and zero host inscription extractions**,
then reuses committed coverage without another read. Its selected header fixture
is explicitly local test evidence, not a reconstructed full chain.

## Remaining boundary

Validated Parcel expansions retain explicit District checkpoint and identity/
relationship proof lookups. A bounded authentic positive `0.0.bitmap` replay is
documented in `bitmap-evidence/parcel-0-0/README.md`; it does not establish the
complete production prefix required by those lookups. Existing native identities,
codecs and old saved source contracts remain intact. Frozen parser sources remain
for stored compatibility. Current native inventory and District producers use
the additional streaming compositions described below.

The working tree now contains ordinary cross-transaction movement and a separate
v4 receipt/policy generation. Its full native integration and portable executable
validation are in progress; the R8 preview still runs the preceding generation.
The decoded outputs described below are custom typed rows, not a replacement
native property-query codec.
Recipe availability is not indexed coverage or a native Explorer query provider.

## Streaming inventory, placement and relationships

Nine additional documents use the explicit `gateway-ordered-streaming-v2`
profile. `ord-inventory-from-bitcoin.json` preserves complete occurrences and
diagnostics, native admission counters and malformed-script behavior.
Each diagnostic row carries its declared text `ordinal`, exactly matching the
emitted key, so the same public document can persist through the generic sparse
writer. The native converter validates that identity before producing frozen
diagnostic fields; it does not relax sparse row validation.
`bitmap-districts-from-bitcoin-v2.json` composes that inventory with District
policy. The working-tree native inventory and District adapters are active under
pinned graph bindings. Exact native output, continuation/reorg, raw ownership
and maximal accepted-domain checks are recorded in the engine ledger and
`080-STREAMING-RESOURCE-CONTRACT.md`; the existing R8 executable predates them.

`ord-provenance-placement-from-bitcoin.json` stages compact occurrence and output
facts and resolves placement at transaction end through the existing checked
input-value lookup. Its visible `layout_target_id` text literal is empty for all
occurrences; a canonical inscription ID selects one before amount reads. That
literal has its own graph input, so changing it cannot change other empty text
values. Temporary rows are removed in the same atomic transaction.

`ord-same-transaction-from-bitcoin.json` stages compact envelope facts and raw
parent declarations, then emits exact relationship status/reason rows at
transaction end. It preserves declaration ordinals and duplicates. This public
output concerns canonical declarations derived from bytes; arbitrary external
query IDs and malformed request spelling require the explicit caller codec.
Its explicit query mode also produces declaration membership and optional
authenticated-height admission decisions. The native v4 composition binds each
specialized request to the original template, owned endpoints and stage results.

`ord-initial-fee-origin-from-bitcoin.json` derives preceding fees, subsidy and
the initial coinbase destination. `ord-parent-satpoint-replay-from-bitcoin.json`
contains the bounded relationship controller and FIFO/fee movement policy. Its
generic chain-evidence source exposes selected anchors, paged raw transaction
fields, input amounts and spender knowledge; it does not return sat movements.
The `checked-demand` provider describes current nonpublishing browse knowledge,
without claiming a complete retained Raw prefix. Persisted negative facts still
require installation-authenticated complete-scan evidence or an explicit audit.

Three `bitmap-parcels-from-bitcoin-v4-*` documents compose streaming inventory
with Parcel selection and exact v4 parent bindings. Each has 1,229 graph nodes
and fits in a structured request of approximately 224 KB. New native results
belong to `bitmap-parcels-standard-v1-replay-v4`; the old replay ID remains an
inspection-only generation with its exact v3 profile and receipt reader.
V4 owns its evidence in a separate namespace and independently replays every
ordinary stage before publication. No old checkpoint is relabelled or resumed.

All seventeen documents pass the JavaScript authoring round-trip and fit the
unchanged structured request limit. The placement and same-transaction runtime
cohorts cover transaction cleanup, more than 4,096 staged items, cancellation,
late failure and owned real-block cases. These are focused correctness checks,
not full-chain throughput evidence. Private exploratory candidates in
`recipes/candidates` are not public compiler sources or portable examples.


## CBOR metadata and Ord properties

`ord-metadata-from-bitcoin.json` decodes concatenated tag-5 bytes with strict
whole-item CBOR syntax. Its status distinguishes absent, known and invalid;
its shallow item descriptor preserves original bytes, negative-integer magnitude,
float bits, ordered map pairs and duplicate keys. Child items remain encoded
bytes and can be decoded with the same primitive. This reflects the CBOR data
model in [RFC 8949](https://www.rfc-editor.org/rfc/rfc8949.html); duplicate-key and
schema policy belong to the consuming recipe.

`ord-properties-from-bitcoin.json` contains 1041 primitives with 1664 explicit
connections. It joins tag-17 chunks, applies the first tag-19 encoding, permits
Brotli only, and sets the 30:1 / 4,000,000-byte expansion bounds in ordinary
instructions. It reads the first CBOR item, applies signed numeric schema keys,
decodes titles and typed traits, resolves inline and packed gallery IDs, and
clears unresolved galleries while retaining valid inscription attributes.
Invalid property values produce an explicit invalid status. Runtime budgets
and cancellation stop execution without publishing completed negative coverage.
The raw source does not call the native property parser.

Traits retain a typed `{kind,uint,text,bool}` value. A negative integer means
`-1-uint`; null and absent remain distinct. This custom output preserves signed
precision without adding a signed integer type to the ordered runtime. It does
not claim the native JSON property-query schema or native Explorer capability.

General primitives are `cbor_item(bytes, allow_trailing)`,
`bytes_brotli(bytes, max_output)` and checked `mul_uint`. CBOR has 4,000,000-byte,
100,000-node and 128-level parser bounds; work is charged and cancellation is
checked during traversal. Brotli shares a two-decoder concurrency bound with
existing readers and caps its requested output at the general decoded-byte
limit. Its result distinguishes value, malformed stream and requested limit.
None of these functions knows Ord tags, traits or galleries.

The graph explicitly shares repeated literal, variable and field inputs to fit
the unchanged 256 KiB registry request limit (240,228 bytes including the request
wrapper). Compilation expands each use; variables resolve at each execution
point. The GUI's **Share repeated inputs** operation is optional and undoable;
the inspector states when an edited value feeds multiple connections. Both new
recipes are available in the existing **New flow** chooser.

Focused evidence: CBOR type/raw/order/duplicate/trailing/ownership/limit tests;
Brotli malformed/truncated/trailing/expansion/cancellation cases; checked integer
multiplication; property-schema parity for inline/packed galleries, compressed
chunks, exact signed traits, duplicate fields, indefinite encodings and invalid
values. All 877 real block-792435 property results match the existing decoder;
positive property-schema fixtures are controlled events, not a new mainnet
property corpus. Metadata fixtures separately enforce strict trailing-byte
rejection, chunking, duplicate-map preservation and full-width negative values.
