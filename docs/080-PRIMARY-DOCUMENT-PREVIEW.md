# Gateway 0.8.0 R18 review

This isolated development preview introduces the first public recipe document format. It does not migrate older unreleased preview recipes. Their existing profiles and packages remain preserved separately.

## Open this review

- Offline Recipe workspace: <http://127.0.0.1:53161/?resolve=indexes.gateway>.
- Bitcoin-peer workspace: <http://127.0.0.1:53163/?resolve=peers.gateway>.
- Live Recipe workspace: <http://127.0.0.1:53163/?resolve=indexes.gateway>.

The offline profile retains ten newly authored nested recipes. The latest reviewed input-state example is `qa-program-mw9ytmqm` (Block 1 input state); its deliberate increment of two yields `inputs=2`, `witness_items=0`. The separate projection review commits two 5,000,000,000-satoshi rows from block 1. The live profile is paused at height 975,229, with no configured indexing consumers.

The final executable SHA-256 is `f61ec1b79e3773fe3d2d71490521e61b98cc0ba045fcaf6365b6dee63c807c35`. Launchers under `build/flow-builder-r18/review-c3` and `live-peer-preview` target this c4 executable and preserve their profiles.

## Recipe workspace

Select Recipe in Indexes. The canvas fills the panel, with compact controls over it. The top menu order is File, Recipes, JSON, Help, followed by draft status, Validate and Save. New flow starts an Event program; the flow-type selector also offers Simple projection. Event programs expose declarations, their event loop, the primitive finder and highlighting. Projection mode retains its own appropriate tools. View and selection actions do not rewrite the document; replacing an unsaved draft remains guarded.

## One document

Primary JSON, bundled examples, compiler admission and JSON downloads use `{"gateway":{"recipe":{"version":1,...}}}`. Name, id, source and executable fields belong directly under `gateway.recipe`. The private graph AST is not an accepted alternative file format. Graph edits preserve unrelated namespace text exactly. Save/load/download retain the exact submitted UTF-8 JSON, with a separate 2 MiB source bound and 256 KiB compiled registry admission bound.

CBOR encodes that same whole document tree. It contains no second JSON copy, definition wrapper, codec selector or hash sidecars. Import projects normalized JSON and requires ordinary validation and explicit save; whitespace, number spellings, revisions and semantic fingerprints may change. Opaque CBOR fields remain in the attached metadata template and are inspectable, but are omitted from JSON downloads with a warning. See [the format and API](080-RECIPE-METADATA.md).

## Review scope

The offline profile uses the authentic 215-byte Bitcoin block 1 and its checked header context. It is a repeatable functional fixture, not a current chain sync. The separate Bitcoin-peer profile has networking enabled, with headers paused after a bounded catch-up and one explicit selected-body check. Derived indexing and Raw retention remain off there.

Current runtime identities, executable/package hashes and completed validation are recorded in `build/flow-builder-r18/delivery.json`. Earlier review URLs in historical documents describe those earlier profiles only. The preview does not prove full script/UTXO consensus, full-chain performance or positive complete-prefix Parcel parity. Installed data, 0.7.9, main, Render and model settings are not modified by this delivery.
