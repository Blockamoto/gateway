# Alchemy Process inventory

Experimental branch • 7 December 2026

**The first missing operation is a way to combine named fields by their original identity.** One saved amount can already feed a second calculation. A spend needs several independently identified values and a relationship to an earlier output. A recipe cannot currently connect those columns as peers, even though the tracking engine can read them from the complete transaction.

This is a source audit. I enumerated the 39 names in the [Process registry](../ui/shell/alchemy.js) and the 29 visible descriptors matched by its `fieldSection` derived predicate in [the field shelf](../ui/shell/alchemy-fields.js). The tables below include category actions, contextual controls, recipe-only forms, nested policy choices and all nine named readers. Counts overlap, since one selector can emit several names and one name can accept several readers. See the [46 recipe examples](ALCHEMY-FIELD-INVENTORY.md) for their current callers. This inventory does not establish browser reachability, runtime parity or historical completeness for every combination.

- **Keep** means a general operation or Bitcoin fact that belongs in the engine.
- **Compose** means the core transformation can already be expressed with smaller steps. Some schemas still need aliases or record assembly. Compare identities, schemas and error behavior before retiring a shortcut.
- **Gap** means the named outcome still relies on a bundled decision. The final column describes what would make it expressible.
- **Compatibility** means keep reading existing text, without adding a new Process choice.

## Values, records and instructions

Sources include [offerings and the contextual panels](../ui/shell/alchemy.js), [planning, predicates and execution](../experiment-b/alchemy.py), [instruction projection](../experiment-b/alchemy_fields.py), [parsing](../experiment-b/alchemy_parse.py) and [structure matching](../experiment-b/alchemy_structure.py).

| Process and recipe name | Decision | Minimum input, choices and boundary |
|---|---|---|
| Filter · `filter` | Keep | Equals, numeric at least / at most, text or byte contains, normal / coinbase. A record field predicate retains the full passing record and skips missing fields. Instruction filters also support opcode equals / differs. Add typed field-to-field comparisons and explicit missing-value tests. |
| Height range · `since`, `between` | Compose | One inclusive height gate with an optional open end covers both spellings. Preserve the distinction between hiding results and skipping earlier state transitions. |
| Opcode filter · `opcodes` | Keep | All or a set of instruction bytes on input, output or candidate witness scripts. Preserve repeated matches, original order and offsets. A single-byte choice is equivalent to opcode equality. |
| Instruction field · `instruction` | Keep | Select opcode, pushed data, push length, length prefix, instruction bytes, offset, length, number, pushes-data flag or malformed-push flag. Projection belongs to the instruction. Keep the original byte location through filtering. |
| Extract field · `field` | Keep | Read a named property of a processed record. Missing properties currently emit no row. Keep this separate from extracting a raw Bitcoin field. |
| Slice bytes · `slice` | Keep | Zero-based offset and positive length. A short source fails. Allow bounds from other fields once typed expressions exist. |
| Byte length · `measure bytes` | Keep | Count bytes of binary values and hashes, independent of their display text. |
| Double SHA-256 · `hash256` | Keep | Hash the supplied bytes and display in Bitcoin order. Whole block bytes include transactions. A block ID requires just the header. Single SHA-256 and explicit byte order are missing for generic commitments. |
| Encode and Decode · `encode`, `decode` | Keep | UTF-8 text to bytes and back, hex or Base64 bytes to text and back. Preserve distinctions between hex text, raw bytes and a displayed hash. |
| Parse JSON / CBOR · `parse` | Keep | JSON accepts bytes or text, CBOR bytes. Select up to 32 typed paths with keys and array indices, up to 16 path segments each. Outputs can be text, unsigned integer, bytes or boolean. Preserve exact token quantity strings. |
| Read structure · `structure` | Gap | Current matcher requires complete witness script candidates. Start tokens can match opcodes, bytes or text. Tags support UTF-8, hex, unsigned little-endian, transaction reference and joined bytes. Separator and end opcode delimit the body. Optional body matching supports bounded decimal, unsigned 32-bit, fixed hex and compound captures, media type, exact ASCII or declared charset, plus a height bound. Generalise ordered matching, repeated tags and bounded captures to any compatible token stream. Keep example patterns in recipes. |
| To BTC · `btc` | Keep | Apply an eight-decimal display scale. The accumulator still uses integers. Keep formatting distinct from changing an amount or its identity. |

### Derived shortcuts in Process

These 29 descriptors are ingredients under the hood. The three script families each contribute three descriptors. Original bytes and byte offsets attached to raw fields are documented separately in the [field inventory](ALCHEMY-FIELD-INVENTORY.md).

| Category and fields | Decision | Smaller operation or required context |
|---|---|---|
| Calculate · height, transaction, input, output, witness and instruction indices | Keep | Read the original coordinate at its own level. Counting filtered rows would change identity. |
| Calculate · difficulty period, halving era, maximum subsidy | Gap | Chain position and Bitcoin schedule. Keep consensus parameters available. Generic integer division, bounded shifts and schedule lookup would let a recipe derive each convenience field. |
| Check · coinbase, witness present, candidate witness script, pushes data and malformed push | Keep | Expose decoded Bitcoin structure, including parser errors. A candidate does not prove execution or ownership. |
| Encode · stripped transaction bytes | Keep | Reconstruct Bitcoin serialization without witness and its marker and flag. An arbitrary byte slice cannot remove disjoint segments. |
| Hash · block hash, transaction ID and witness transaction ID | Compose | Double hash the original header, stripped transaction or full transaction bytes respectively. Compare display order and the no-witness case. |
| Measure · block size, full transaction size and stripped size | Compose | Measure original block, original transaction or stripped transaction bytes. Keep the source position. |
| Measure · transaction weight and block weight | Gap | Combine three times stripped size with full size. Need typed arithmetic and aligned operands. The block also includes the header and encoded transaction count. |

## Reductions and state

The [planner](../experiment-b/alchemy.py) establishes valid ancestors, origins and collection suffixes. [Operations](../experiment-b/alchemy_operations.py) implements counters, Memory, codecs and distribution.

| Process and recipe name | Decision | Minimum input, choices and boundary |
|---|---|---|
| Sum, Count, Minimum and Maximum · `sum`, `count`, `min`, `max` | Keep | Group by an enclosing Bitcoin level. Count accepts any rows, the others require numbers. Keep the parent's identity. An active empty block produces zero for sum and count, with no invented child rows. |
| Sum across blocks · visual `range` | Compose | Difficulty and halving windows are `collect … every 2016` and `every 210000`. Every N aligns to multiples from zero. Running total starts at the declared origin. Both forms are terminal collection suffixes. Expose a general window if another step needs the result before collection. |
| Counter · `sequence` | Keep | Count up from 0 or down from −1 with optional starting integer. Continues across blocks, independent of the original Bitcoin index. |
| First occurrence, First time seen?, Running count · `first`, `unseen`, `tally` | Gap | Three views of a running count by record key. Keep row on count 1, emit a boolean, or emit the count. Missing keys skip first and tally but yield false for unseen. Need an attachable counter, literal 1 and a predicate that preserves its input record. |
| Memory · `memory` | Keep | Look up, set if absent, set, add or subtract with 1–4 ordered typed keys. One source path per store, consistent write keys, compatible aliases on lookup. Optional literal condition offers equals and differs, plus numeric comparisons. Writes use unsigned 64-bit values or decimal integer text. Preserve found, applied, before, after and status, including insufficient funds and overflow. Add record values, delete, comparisons between fields and atomic groups of updates. |
| Distribute · `allocate` | Keep | Split one unsigned count across up to 32 fixed capacities and a remainder. First or last independently selects source, destination and remainder order, default first / first / last. To replace the tracker allocation step, accept ordered input intervals and capacities from rows. |
| Commit results · `commit` | Gap | Requires a numeric first-by key from a structure and a registry digest. It sorts transaction ID and match-index bytes, hashes the concatenation, then chains the outcome and block with previous digests. Add deterministic serialization, sort, concatenate, single SHA-256 and previous-block state including empty blocks. A supplied registry digest alone proves no history. |

## Outputs, ranges and provenance

Compare [trackingMode and ledgerPath](../ui/shell/alchemy.js), [OutputPlan and transition](../experiment-b/alchemy_ledger.py), [allocation](../experiment-b/alchemy_allocation.py), [marked outputs](../experiment-b/alchemy_colour.py) and [positions](../experiment-b/alchemy_positions.py). The editor currently recognises eight output plans. The engine excludes combining address decoration with ranges. Expose independent subscribers to the same ordered Bitcoin events without running the chain twice.

| Process and recipe name | Decision | Minimum input, choices and boundary |
|---|---|---|
| Output history · `outputs` | Compatibility | Older transaction step. New raw outputs go directly to Collect. Preserve the enriched creation record for old recipes. |
| Check creation status · `creation_status` | Gap | Status depends on Genesis, script size and leading return opcode. The engine also creates outpoints and decodes destinations. Split identity, eligibility and address decoding. Keep historical replacement handling separate. |
| Resolve spent outputs · `inputs` | Gap | Join an input's previous transaction ID and output number to an earlier live output. Retain both positions. Generalise ordered lookup, including earlier transactions in this block, and fail on missing history. |
| Derive address · `derive_address` | Gap | Currently also selects payments and spends and suppresses unrecognised destinations. Make script decoding optional, select events separately and let a recipe explicitly filter unknowns. |
| Remove spent outputs · `remove_spent` | Gap | Insert eligible creations and delete consumed outpoints. Require record-valued state and ordered deletion. Reproduce historical overwrites, forks and recovery before replacing the tracker. |
| Assign ranges · `assign_ranges` | Gap | Ordered funding references, prior intervals, original indices, vector sizes and amounts determine an ordinary spend. Three independent first / last directions default to first / first / last. One policy per recipe. Coinbase still places subsidy before ordered fees with fixed allocation. Separate issuance, range origin, loss, fees and eligibility. No script is needed for the split itself. |
| Trace movements · `movements` | Gap | Emit each source and destination interval, offsets and direction, including fees and issuance. Expose the allocator's individual transfers as an output alongside destinations. |
| Mark an output · `mark` | Gap | Seed by funding ID, output number, zero-based offset, length or remainder and label. Replace the fixed funding example with a selected outpoint and an interval constructor. |
| Propagate · `propagate` | Gap | Immediately follows an unfiltered mark and requires Genesis history. Same three direction choices. Route only intersecting marked segments through the shared allocator without numbering the whole supply. |
| Number marked positions · `number_positions` | Gap | See the numbering choices below. Separate matching, position tracking, flags and counters. |
| Link claims · `link_claims` | Gap | Requires a parent tag and numbered positions. Configurable registration and child patterns, capture keys, media and start height still assume a block registration and transaction number. Compose exact-byte matches, verified parent membership, historical transaction-count lookup, bounds check and first valid write. Keep rejection reasons and earlier winner identity. |
| Track outputs · `ledger` | Compatibility | Legacy outputs, spends, UTXO, address history, address UTXOs, historical ranges, live ranges and movements map onto the eight plans. Preserve older text as comparison fixtures. |

[Numbering controls](../ui/shell/alchemy-presets.js) include marker, position, media and optional parent tags, first matching block, numbering start, cutoff, field names, and three counters with start and direction. Regular and flagged matches share a counter if their directions match. The independent sequence counts all matches. Nine ordered flags cover unknown even tags, duplicate tags, missing values, later inputs, later matches, position tags, number opcodes, repeated empty pushes and already marked positions. Before numbering starts the engine can still follow occupied positions. Verifying that a transaction spent a parent and checking prior registration are distinct operations.

## Readers reached through presets or older text

The general Process menu directly offers Previous output lookup. The remaining registered readers are reachable through saved language, library branches or earlier formats. See [the registry](../ui/shell/alchemy-presets.js), [recipe patterns](../ui/shell/alchemy-protocols.js), [reader dispatch](../experiment-b/alchemy_operations.py), [protocol decoders](../experiment-b/alchemy_protocols.py) and [BRC-20](../experiment-b/alchemy_brc20.py).

| Reader | Decision | Replacement or remaining gap |
|---|---|---|
| `track prevouts` | Compose | Already projects the spends ledger. Resolve spent outputs supplies the information. Add explicit field aliases and a record builder to match its exact schema. |
| `track inscriptions` | Compatibility | The newer preset supplies Number marked positions rules. Its configurable flags still rely on the position engine. Compare ordering, fees, repeated markings and the cutoff. |
| `track brc20_events` and `track brc20_balances` | Gap | These process transactions independently of the editable message branch. Require exact decimal conversion, validation order, issuance limits, reservations, transfer on spend and atomic updates of multiple keyed accounts. Balance changes and as-of balances differ. |
| `resolve references` | Compose | New drafts already match recursive reference bytes with Read structure. Compare captured ID, row identity and optional fields before retiring old text. Ownership and royalties remain separate checks. |
| `resolve omni` | Gap | Combine ordered marker-prefixed pushes, read integer byte order and decode the message. Keep validity separate. |
| `resolve counterparty` | Gap | Expose carrier extraction, key-based unmasking, byte joins, integer decoding and message selection. |
| `resolve stamps` | Gap | Reuse carrier decoding, payload assembly and typed content parsing. Message extraction alone cannot establish ownership. |
| `resolve runes` | Gap | Need bounded variable-length integer decoding, repeated tags, delta accumulation, destinations, edicts and explicit malformed-message rules. |

## Collect and process again

1. **One recipe.** An ordinary `collect` preserves the current stream for continuing or using `branch`. For example, sum by transaction, collect each total, then sum by block. Retain the transaction index on the first total and drop it on the block result. A running or periodic vial cannot be an in-recipe branch source.
2. **Another recipe.** A pinned `source` identifies one producer revision, vial, type, level and optional record column. Whole saved records become serialized text. Every ingredient must use that source. The [worker](../experiment-b/node_worker.py) checks coverage, block identity, transaction inventory and source schema. The restricted `_SAVED_OPS` list in [Alchemy](../experiment-b/alchemy.py) applies to implicit reuse of a stored Bitcoin field. An explicitly pinned vial takes a separate path that also accepts stateful processing.
3. **Missing capability.** Add multiple typed sources with explicit matching by verified block hash and original coordinates or a declared funding relationship. Joining two recipes by row number would corrupt results after filtering. Require an explicit policy for one-to-many matches and distinguish an empty covered block from a missing block.

## Acceptance order

1. Rebuild the [block 170 example](../experiment-b/test_alchemy_range_inputs.py) in the editor from exact fields and from whole records. Also compare an in-recipe branch against a saved source. Fail on missing data, keep repeated amounts in their original positions, and verify allocation with no retained script. The independent fixture proves the arithmetic only.
2. Combine address decoding and intervals in one unspent set without adding another tracker mode. Include an unknown script, burned output, same-block spend, duplicate historical ID and a disconnected checkpoint.
3. Build registrations from verified parent links, then reconstruct account reservations and transfers with generic state. Compare full records, statuses, history, snapshots and restart behavior. A preset passing validation alone does not prove its rules can be built from scratch.
