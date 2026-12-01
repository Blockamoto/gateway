# Recipe identity and operation transparency

Last updated: 2026-11-04.

Gateway exposes executable recipe definitions so a reader can inspect what a
saved index asks the engine to do. Identity fields help identify the document
and its declared execution contract. Understandable operation descriptions
should help readers follow that contract into implementation and tests.
Descriptions and matching hashes do not establish correctness, source coverage
or complete Bitcoin consensus validation.

## Implemented identity fields

The saved-recipe registry returns three distinct identifiers. Their current
implementation is in [recipe_registry.go](../recipe_registry.go); the underlying
byte digest is SHA-256 in [recipe_store.go](../recipe_store.go).

| Field | What it identifies | What can change it |
| --- | --- | --- |
| `semantic_hash` | The compiled executable definition and the applicable declared interpreter, source, storage and protocol profiles. | An executable definition or bound profile change. Recipe ID, display name and verified flow authoring metadata are excluded. |
| `revision` | A retained definition revision bound to its semantic identity. Current revisions are `SHA256(UTF8(semantic_hash) + 0x0a + stored_json_bytes)`. | A semantic identity change or any change to the stored JSON bytes, including name and graph layout. |
| `json_sha256` | `SHA256(stored_json_bytes)`, independently of the interpreter identity. | Any change to those exact bytes. The same retained JSON under two interpreter profiles has the same JSON digest and different profile-bound revisions. |

[semanticHashBase](../recipe_inscription.go) defines the source/storage-specific
semantic bundles. [semanticHash](../recipe_protocol_primitives.go) adds the
general primitive profile only when those operations are used. The graph is
independently derived and checked by [recipe_flow_program.go](../recipe_flow_program.go)
and [recipe_flow.go](../recipe_flow.go) before its authoring metadata is excluded
from executable identity. A layout-only change can therefore preserve semantic
identity while creating a new JSON fingerprint and revision. Editing a connection
that changes the derived program can change all three.

The new JSON digest is a derived response field. It is returned by validation,
save, individual reads and inventory summaries. It does not change retained
head/receipt formats, dependency tokens, the existing revision algorithm or
native output identities. Inventory responses omit the full JSON; an individual
revision read supplies the corresponding `recipe_json` text.

## Exact byte scope and compatibility

On validation and a new save, the compiler produces the canonical JSON bytes
that will be stored. Submitted whitespace, property ordering and escape spelling
can differ from this serialization. `json_sha256` identifies the resulting
canonical document, including its verified graph; it does not identify the HTTP
request body or the originally imported file.

On a retained-revision read, the digest is calculated from the exact file bytes
already stored. Historical whitespace is preserved. A client can verify it by
hashing the UTF-8 encoding of the returned `recipe_json` string, without adding a
newline, BOM or JSON response wrapper. Parsing and reserializing that string
before hashing changes the question being verified. An exported draft may also
have different bytes; any UI fingerprint/download pairing must state whether it
describes the current draft or the exact saved revision.

Older registry revisions used only a content digest. Their original revision
tokens and bytes remain readable. A historical JSON fingerprint can be available
even when the original semantic fingerprint was not retained; that does not make
the historical recipe validated by the installed interpreter. A saved recipe
from a different interpreter profile also retains its original identity and
compatibility status.

The concrete checks are `TestRecipeRegistryJSONFingerprintUsesStoredBytes` and
the API/revision cases in [recipe_registry_test.go](../recipe_registry_test.go),
plus profile preservation and legacy history in
[recipe_registry_profile_test.go](../recipe_registry_profile_test.go).
[recipe_flow_test.go](../recipe_flow_test.go) and
[recipe_flow_program_test.go](../recipe_flow_program_test.go) exercise the
separation between checked graph metadata and executable identity.

Declared profile strings are version identities, not hashes of every source
file or executable byte. Reproducing a result also requires the implementation
and build provenance. Keep the source revision, dirty-source status, executable
and package digests, exact test commands and evidence with each preview. An
unversioned behavior change can invalidate a compatibility assumption even if
the JSON bytes are unchanged; changes to semantics need explicit profile and
migration review. Existing native fingerprint bindings remain separate checks.

## Direction for understandable operation descriptions

The capability catalogue already supplies operation names, arguments, result
types and source/storage availability through
[recipe_catalogue.go](../recipe_catalogue.go),
[recipe_fields.go](../recipe_fields.go) and
[recipe_ordered_capabilities.go](../recipe_ordered_capabilities.go).
Future explanatory metadata should accompany that catalogue or a versioned
reference document. It should remain separate from executable recipe JSON and
its identity rules; current parsers reject undeclared executable fields.

An operation description should record:

- A plain-English action and a small input/result example, using the exact
  operation name shown in the saved definition.
- Argument and result types, units, byte order, optional/missing values and
  ordering rules. State whether a type is established at compile time or checked
  only when a dynamic value is executed.
- State and source effects: tables read or written, emitted rows, external
  evidence consulted, and the applicable source/storage contract.
- Invalid-input results, runtime errors, cancellation and resource limits.
  Distinguish an explicit malformed-content result from unavailable evidence or
  exhausted work.
- Links to the implementing function, catalogue entry, named tests and relevant
  fixture provenance. Describe what each test establishes and its limits.
- The operation/profile version and the source/build revision reviewed for the
  description. Published references should use immutable revision links;
  repository-relative links are useful while reviewing this working tree.
- Known gaps and the date of review. Explanations should be revised alongside
  implementation and test changes so readers can identify stale descriptions.

These references give concrete starting points:

| Operation or behavior | Implementation | Executable evidence and description boundary |
| --- | --- | --- |
| Script tokenization | `recipeScriptToken` and `protocolCall` in [recipe_protocol_primitives.go](../recipe_protocol_primitives.go) | `TestRecipeCoreScriptSyntax` in [recipe_protocol_primitives_test.go](../recipe_protocol_primitives_test.go): offsets, push lengths, malformed syntax and bounded work. Tokenization does not execute Script or assert standardness. |
| CBOR item decoding | `encodingCall` in [recipe_encoding_primitives.go](../recipe_encoding_primitives.go), parser in [recipe_cbor.go](../recipe_cbor.go) | `TestRecipeCoreCBORItems` and `TestRecipeCoreEncodingOperationalLimits` in [recipe_encoding_primitives_test.go](../recipe_encoding_primitives_test.go): exact kinds/bytes, ordered duplicate map keys, trailing policy and operational limits. Protocol schema interpretation belongs to the consuming recipe. |
| Brotli bytes | `encodingCall` in [recipe_encoding_primitives.go](../recipe_encoding_primitives.go) | `TestRecipeCoreBrotliBytes` in [recipe_encoding_primitives_test.go](../recipe_encoding_primitives_test.go): valid, malformed, truncated, trailing, output-limited and cancelled work. The recipe supplies its protocol-specific expansion limit. |
| List iteration and state operations | `recipeOrderedMachine.exec` in [recipe_ordered_program.go](../recipe_ordered_program.go) | Instruction/value bounds and state recovery/publication cases in [recipe_protocol_primitives_test.go](../recipe_protocol_primitives_test.go). Describe iteration order, binding scope and atomic publication separately. |
| Ord property schema | Ordinary recipe construction in [recipe-ord-properties-flow.js](../ui/shell/recipe-ord-properties-flow.js) and its [expanded definition](../recipes/protocols/ord-properties-from-bitcoin.json) | [recipe_ord_properties_flow_test.go](../recipe_ord_properties_flow_test.go) compares schema behavior and real-block results with the existing decoder. Positive schema fixtures are controlled events; their provenance must remain explicit. |

Descriptions should make dynamic uncertainty visible. The graph compiler checks
known types against declared arguments, but variable values and object members
can retain `any` until execution. `any` is not a promise that every runtime type
is accepted. Missing values may require explicit guards. The runtime remains
responsible for actual value checks, exact arithmetic and errors. See
`TestRecipeFlowProgramRejectsKnownTypesAndStateSelection` in
[recipe_flow_program_test.go](../recipe_flow_program_test.go) and the installed
type/diagnostic cases in [recipe_catalogue_test.go](../recipe_catalogue_test.go).

Resource limits also belong in descriptions. For example, `cbor_item` returns an
invalid-content result for malformed CBOR, while parser/work exhaustion and
cancellation stop execution. `bytes_brotli` distinguishes malformed input from
the caller's requested output limit; exceeding the host's allowed budget is an
operational error. A budget failure must not be explained as a completed empty
result. The implementation and publication tests, rather than prose alone,
determine which result can be committed.

## Source, codec and coverage boundaries

An operation's accepted input is part of its meaning. The Bitcoin-only source
in [recipe_bitcoin_events.go](../recipe_bitcoin_events.go) owns and reparses raw
block bytes; its witnesses and script bytes do not establish complete Bitcoin
Script/UTXO consensus validation. Existing parser-bound compatibility sources
have distinct profiles. An explanation must identify which source it describes.

A declared output table, its logical row schema, a physical native codec and an
Explorer query capability are separate contracts. Shared operation names or
matching logical rows do not establish interchangeable native stores. Preserve
exact dependency/checkpoint bindings and distinguish known absence, unavailable
coverage, covered-empty output and positive results.

Validation and saving identify a definition; they do not start a run or establish
indexed coverage. Committed output also depends on the selected source anchor,
admitted inputs, generation and publication fences. See
[the publication fence](080-RECIPE-PUBLICATION-FENCE.md),
[dependency contracts](080-RECIPE-DEPENDENCIES.md),
[the parity matrix](080-PARITY-MATRIX.md) and
[the protocol-flow evidence](080-PROTOCOL-FLOWS.md).

This document records a direction for inspectable operation help. It does not
introduce custom executable functions or redesign Explorer. Links, descriptions,
profile identities, byte fingerprints and test receipts support independent
review; each still needs to be evaluated within its stated scope.
