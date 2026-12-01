# Portable recipe AI context

`GET /api/v1/index/recipes/ai-context` exports a bounded, read-only reference from
the installed Gateway build. It uses the local management request guard, accepts
no query parameters, returns `Cache-Control: no-store`, and requires no profile
or configured index run. It does not contact an AI provider, read saved recipe
bindings, save a definition, download history, arm a track, or start indexing.

The JSON response contains:

| Field | Contract |
| --- | --- |
| `package_version` | Context package schema version, currently `1`. |
| `standard_version` | Public nested `gateway.recipe` standard version, currently `1`. |
| `application_version` | Version of the exporting Gateway application. |
| `context_sha256` | Fingerprint of all authoritative response content. |
| `source_sha256` | Fingerprint of embedded recipe implementation and editor sources. |
| `build_context_markdown` | Standalone generation instructions, grammar, capabilities, limits, and compiled examples; requests one JSON document. |
| `learn_context_markdown` | Standalone teaching instructions and the same full reference; permits ordinary explanatory replies. |
| `catalogue` | Exact current `recipeCatalogue()` result, including source-scoped signatures and installed public dependency bindings. |
| `limits` | Parse, admission, scalar, ordered, state, streaming, and layout bounds. Public-document and recipe-body JSON depths are separate. |
| `syntax` | Structural field allowlists plus scalar and typed grammar distinctions. Semantic combinations still require compiler validation. |
| `examples` | Array of `{name, recipe, semantic_hash}`; `recipe` is a complete public nested JSON object compiled by this build. |

The Markdown catalogue factors repeated function arrays into `function_sets`.
Every `function_set` reference resolves to the exact original signatures; a
round-trip test compares the expanded catalogue with the installed catalogue.
This factoring does not remove source or state-contract restrictions.

`source_sha256` hashes length-prefixed path and file contents in sorted traversal
order. The explicit embedded manifest includes every non-test `recipe*.go` file
and the recipe editor JavaScript bindings. A source-coverage test fails if a new
recipe implementation file is omitted. `context_sha256` is SHA-256 of Go's JSON
encoding of the complete response struct with `context_sha256` set to the empty
string, before that fingerprint is assigned. Prose, examples, catalogue, limits,
syntax, application version, and source fingerprint all participate. There are
no timestamps or private profile values in this reference.

The response is capped at 2 MiB. Reference generation or size failures return an
error rather than a truncated capability set. Fingerprints identify exported
content; they do not certify generated recipes or current local data availability.

The editor adds only the user's explicitly supplied request to the selected
Markdown reference. Returning JSON is a separate operation: the real local
`POST /api/v1/index/recipes/validate` parser/compiler checks it before the user
can explicitly adopt it as a draft. Draft adoption, saving, and reviewed index
execution remain distinct actions.
