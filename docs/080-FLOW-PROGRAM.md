# General flow programs and Bitcoin input events

This increment extends the checked v1 projections with graph version 2. It is
not release acceptance or completion of the Bitcoin-only protocol boundary.
The UI remains in the existing Recipe pane and uses existing maximize.

## Executable graph contract

V2 contains source, instruction, field, literal, variable, call, object, table,
sink, dependency, lookup and export primitives. No node embeds an executable
subprogram. Named control ports (`entry`, `next`, `body`, `else`) determine
instruction order and scope. Value ports feed expressions, arguments and object
members. Table ports bind reads/writes to explicit declarations. Declaration
ports connect tables and exact dependency/lookup/export contracts to the source.

The source and physical storage contract determine history. The ordinary
compiler still enforces available source fields, supported storage, function
arity, state access and publication requirements. Graph derivation checks known
value types; dynamic variables and object members remain runtime checked.
Graph limits are 4096 nodes, 8192 edges, 32 nested expression/control levels and
10000 expression expansions, 1024 typed instructions beneath the required outer
event loop and 256 instructions per scope. The outer loop wrapper is excluded
from that instruction count. Existing recipe/request/work limits also apply.
Cycles, duplicate inputs and unsupported ports fail closed, including in drafts.

Both browser and Go independently reconstruct the executable recipe. Go compiles
the supplied and reconstructed programs and compares their canonical forms.
Metadata is excluded from semantic identity only after this verification.
Layout still changes the saved revision. Native definitions without graphs keep
their existing fingerprints and codecs. All 27 native documents and the three
new core documents have shared browser/Go round-trip fixtures in
`recipes/flows/program-cases.json`.

Disabled sparse output tables suppress their emit/write instructions. A disabled
table still required by state operations is an error. Disconnected declarations
and instructions are drafts and do not create execution or coverage.

The editor provides scoped control views, expression connections, explicit port
selectors, primitive creation/removal, literal/function/field configuration,
table selection, pinned input configuration, drag/pan/zoom and undo. The shared
New flow chooser remains available. Partial invalid graphs block Save/Validate/
Export from saving stale executable JSON. Requests compact whitespace outside
strings without rounding integer tokens; the existing registry byte limit stays.

## Bitcoin-only source and primitives

`bitcoin.events` is a separate, versioned source. It reparses owned raw bytes
and exposes the existing transaction event order plus each coinbase input.
Input events include exact scriptSig, sequence and witness items. Transaction
fields include wtxid, input count, raw version bits, lock time and SegWit status.
It performs no Ord parsing. The older `bitcoin.ordered` contract and its native
Coin consumers remain unchanged. The new source supports sparse typed rows and
general typed COW tables; it does not claim native Coin codec compatibility.

General operations added: `for_each`, `script_token_at`, `script_tokens`,
`bytes_utf8`, `bytes_hex`, `bytes_u64_le`, `list_append`, `list_concat` and
`object_find`. List iteration binds `{index,value}` and restores the previous
variable after a successful loop. Runtime work/cancellation/value bounds apply.
New primitives affect the semantic profile only for programs that use them.
The private experimental resumable executor explicitly rejects list iteration;
the production atomic event executor supports it.

Script tokenization preserves byte offsets, opcodes and push bytes, including
PUSHDATA1/2/4 lengths. Malformed pushes produce an explicit incomplete result
with the successfully decoded prefix; token-at distinguishes end/out-of-range/
malformed. This is syntax, not script execution, standardness, minimal-push or
520-byte enforcement. The syntax was checked against Bitcoin Core's
[GetScriptOp](https://github.com/bitcoin/bitcoin/blob/master/src/script/script.cpp).

Examples retain witness items, tokenize output scripts and accumulate input/
witness counts in generic state. `/wN` in the example is a recipe row key, not
a new public Explorer blocator contract.

## Evidence and remaining work

The core tests compare every input script and witness item in authenticated real
block 792435 and reject caller-modified decoded data. Script tests include all
push length forms, truncated pushes, unknown/small-integer opcodes, offsets,
large pushes, cancellation and work limits. State tests cover genesis/block 1,
reopen, rollback, denied publication, reapply and reviewed shared acquisition.

An actual portable process and headless Edge run created a state graph through
the GUI, changed the input increment to 2, disconnected/reconnected an expression,
blocked an invalid save, imported/exported the graph and ran reviewed Start at
block 1. Committed state contained `inputs = 2` and `witness_items = 0`, after
one source read and zero inscription extractions. All 30 graph fixtures passed
the running application's admission endpoint. Evidence:
`build/flow-program-r2-qa/program-browser-evidence/result.json`.

This proves graph adoption and this bounded real-data path. Existing reveal and
FIFO sources still expose parser-bound protocol facts; their boundary is shown
in the editor. New ordinary Ord and Bitmap compositions over Bitcoin bytes now have bounded
real-data parity (`080-PROTOCOL-FLOWS.md`). Complete protocol edge-case parity,
native source migration and full-chain performance remain outside this increment.
Further editor polish is possible. Native physical/runtime parity evidence is tracked
separately in `080-PARITY-MATRIX.md`.

Explorer is a design consideration only. Future adoption still needs explicit
query/schema/codec/identity/anchor/coverage capabilities. Indexed output, verified
on-demand facts, covered-empty output and unavailable coverage remain distinct.
A definition is not coverage; custom tables are not native Explorer providers.


The encoding increment adds generic bounded CBOR/Brotli operations, checked
multiplication, and ordinary metadata/property recipes over Bitcoin bytes.
`080-PROTOCOL-FLOWS.md` records the exact output and budget contracts. Repeated
leaf inputs can explicitly share connections; the compiler still expands uses
and the inspector exposes fan-out. Expression views place prerequisites before
their consuming operations.


Latest local preview: <http://127.0.0.1:57818/> (isolated R8 profile).
Headless Edge acceptance covers 38 graphs, both decoding starters, large
structured saves, shared input editing, named port endpoints and block-1
execution. It also verifies exact JSON downloads and reconstructs Coin/Sat
native output declarations through the editor without changing their meaning.
Visible Chrome separately covers graph construction, editing, save/import/reload,
invalid-save fencing, reviewed block-1 execution and committed-output queries.
The new source's public Live/fork/pause/restart and finite-reuse checks pass.
Process restart/reuse passes on this package. Exact test receipts, artifact
hashes and the visible-download limitation are in `080-ENGINE-LEDGER.md`.
