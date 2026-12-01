# Gateway recipe documents and CBOR metadata

Gateway 0.8.0 uses one namespaced document tree for recipe JSON and inscription metadata. The executable recipe is directly beneath `gateway.recipe`; independent top-level namespaces and other Gateway fields belong to their authors.

```json
{
  "gateway": {
    "recipe": {
      "version": 1,
      "id": "my-reveals",
      "name": "My reveals",
      "source": "bitcoin.reveal",
      "origin": 0,
      "history": "sparse",
      "dependencies": [],
      "tables": [{"name": "reveals", "key": "id"}],
      "steps": [{
        "op": "write",
        "table": "reveals",
        "row": {"id": {"field": ["ref"]}}
      }]
    }
  },
  "another-format": {"name": "Independent metadata"}
}
```

The JSON paths `gateway.recipe.name`, `.id`, `.source`, `.version` and nested recipe paths identify the same values in exported CBOR. `gateway.recipe.version` is integer `1`. A graph's `flow.version` describes its graph structure within that recipe; it is not a metadata transport version. The namespace identifies the recipe format, so the public recipe has no `format` field.

CBOR stores the fields themselves as maps, arrays and typed scalars. It contains no second JSON recipe string, definition wrapper, codec selector or hash sidecar. The API reports hashes as response metadata, outside the document.

## JSON editing and saved identity

The primary JSON editor displays the complete namespaced document. Import, export, validation and save use that document. Saved `recipe_json`, JSON downloads and registry loads retain its exact UTF-8 text, including whitespace, key order and number spelling. `json_sha256` fingerprints those exact bytes. The registry's revision and semantic fingerprint remain separate values with their existing admission and concurrency rules.

Graph and guided edits replace only the `gateway.recipe` span. Unrelated JSON namespaces and Gateway fields retain their original text, including numeric tokens outside JavaScript's safe integer range. If the recipe subtree itself cannot safely round-trip through guided controls, its raw JSON remains available without rewriting it.

Namespace keys are case-sensitive. Duplicate JSON keys, invalid Unicode, ambiguous structural names and unsupported recipe versions are rejected. Compilation validates the recipe fields and executable program. Other namespaces confer no execution authority.

## CBOR encoding and JSON projection

New CBOR values use definite containers, shortest argument encodings and map keys sorted by their encoded bytes. Numeric conversion uses exact integer arithmetic rather than binary floating-point conversion.

| JSON value | CBOR value |
| --- | --- |
| Object, array | Text-keyed map, array |
| String, boolean, null | Text, boolean, null |
| Integer token | Native unsigned/negative integer where representable; otherwise bignum tag 2 or 3 |
| Decimal or exponent token | Decimal-fraction tag 4 containing `[exponent, mantissa]` |

Native CBOR integers cover `-2^64` through `2^64-1`. Larger magnitudes use minimal unsigned big-endian bytes in bignum tags. Decimal coefficients are normalized by removing trailing zeroes and adjusting the exponent, without expanding powers of ten. Thus `1.00` and `1e0` encode as tag 4 `[0,1]`, while integer `1` remains an unsigned integer. Integer `-0` becomes integer zero; decimal zero uses tag 4 `[0,0]`.

**CBOR import normalizes JSON text; validate and save as a new revision.** CBOR does not retain JSON whitespace, key order or original number spelling. Decoding decimal tag 4 emits an exact coefficient/exponent JSON token. The projected JSON has its own `json_sha256`. Normalization can also change the current engine's semantic fingerprint and revision because some executable literal text participates in those identities. Exact JSON save/load identity and JSON-to-CBOR value preservation are separate guarantees.

Integers and normalized nonzero decimal coefficients are limited to 4,096 digits. Decimal exponents must fit the native CBOR integer range. Oversized coefficients or unrepresentable exponents fail encoding explicitly. These encoding bounds do not enlarge executable literal or compilation limits.

## Other metadata and opaque values

JSON-compatible namespaces appear in the imported JSON document. Their edits are applied on CBOR export. Imported namespace entries that remain unchanged retain their original CBOR bytes, map order and container encoding where possible.

CBOR can also contain byte strings, arbitrary tags, floating-point values, non-text map keys, duplicate unknown keys and other values unavailable in the JSON document model. Outside `gateway.recipe`, those entries remain in the imported CBOR template. An individual value whose JSON projection exceeds 2 MiB is also retained as opaque. These entries are omitted from the JSON projection and listed in `opaque_paths`; the UI warns that JSON downloads do not include them. The CBOR inspector continues to expose their actual paths, types and bytes. The complete projected document must still fit the 2 MiB source limit.

CBOR-only values inside the executable recipe are rejected. Duplicate recognized `gateway` or `recipe` entries and non-map recognized containers fail rather than selecting a winner. A JSON edit that collides with an opaque imported namespace fails explicitly. Unknown raw data is not silently overwritten.

A file without `gateway.recipe` can attach as a metadata template without replacing the current draft. Export adds the current document and retains absent template entries. For an imported recipe document, JSON-visible namespace edits and removals are applied while opaque entries remain preserved. Changing an existing metadata document requires its previous projected JSON fingerprint.

Loading or starting a different draft clears the attached template. Ordinary draft edits keep it. Cancelled, failed or stale imports leave the current draft and template unchanged; the attempted file can still be inspected separately. Clearing the metadata template is an explicit File-menu action.

## Local API

`POST /api/v1/index/recipes/metadata` accepts strict `application/json` requests on the authenticated local management interface.

```json
{"action":"encode","recipe_json":"<complete nested JSON document>"}
```

```json
{"action":"decode","metadata_hex":"<whole CBOR bytes as hex>"}
```

```json
{"action":"inspect","metadata_hex":"<whole CBOR bytes as hex>","path":["gateway","recipe","name"],"offset":0,"limit":25}
```

Encode optionally accepts `metadata_hex` as an imported template. When replacing an existing document, supply `previous_recipe_sha256` from its decode response. Optional `metadata_sha256` checks the supplied whole-container fingerprint. There is no transport-version parameter.

Encode/decode responses include `version` (`1` when a recipe is present, otherwise `0`), `has_recipe`, complete `metadata_hex`, `metadata_sha256`, and `opaque_paths` when needed. A present recipe also returns normalized nested `recipe_json` and its `json_sha256`. These values do not assert a saved revision, compiler validation or execution coverage.

Inspection is independent of recipe acceptance. Its response contains `document_status` (`valid`, `absent` or `invalid`), optional `document_error`, the actual selected node and children, normalized path and pagination. `valid` means a structurally accepted recipe document; use Validate draft for executable admission.

Path segments are text keys, nonnegative array indexes, `{"entry":N,"part":"key"}` or `{"entry":N,"part":"value"}` for explicit map entries, and `{"tag":true}` for tagged content. Explicit entry selectors keep duplicate, non-text and oversized keys reachable. Node types include unsigned, negative, bytes, text, array, map, tag, bool, null, undefined, float and simple. Float nodes expose width and exact payload bits; tags expose their tag number and content.

## Bounds and effects

- Primary JSON documents: 2 MiB of UTF-8 source. Compiled registry admission retains a separate 256 KiB program limit.
- CBOR input and final output: 4,000,000 bytes, 100,000 nodes and 128 nesting levels.
- Inspector paths: at most 128 segments. Pages: 1–50 children, default 25.
- Display previews: 512 Unicode code points. Raw node previews: at most 4,096 bytes, with explicit truncation and full byte count.

Encode, decode and inspect perform no profile writes, source acquisition or indexing work. Importing a document does not save it or create an inscription. Validate and Save remain explicit editor actions; running a saved recipe requires the reviewed execution workflow.
