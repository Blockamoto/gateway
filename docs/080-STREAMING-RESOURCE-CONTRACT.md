# Streaming execution resource contract

Status: runtime, bounded resources and focused native integration checks passed,
2026-11-04. Native inventory and District v2 are active in the working tree;
wider caller regression continues. This is not release acceptance or a global
process-memory guarantee.

The optional definition field `execution_profile` selects
`gateway-ordered-streaming-v2`. Its source node retains the same field, and Go
independently derives it from the graph. Absent fields keep the old execution
contract, serialization and fingerprints. The explicit field participates in
the compiled semantic definition. Old definitions do not acquire broader limits
or new operation behavior merely because the executable was upgraded.

The profile addresses two measured incompatibilities: a legacy-supported
3,000-push envelope exceeds quadratic immutable-list work in the old graph, and
65 distinct field tags exceed its typed object capacity. Existing objects keep
their 64-member limit. Grouped data uses ordinary ordered list entries instead.

## General operations

| Operation | Contract |
| --- | --- |
| `builder_begin {name, kind}` | Begin an event-local named `list`, `bytes` or `groups` builder. Its handle is not a value and cannot be emitted or stored. |
| `builder_add {name, expr, key?, as?}` | Validate/copy incoming data into the builder. Groups require a text key. Optional `as` receives the previous list length, byte length or group bucket length. |
| `builder_freeze {name, as}` | Consume the builder and bind its completed immutable value. Groups become ordered `{key: text, value: list}` entries. |
| `builder_drop {name}` | Consume an unused builder. Discarding storage does not refund cumulative spent work. |
| `for_script_tokens {name, expr, body, else?}` | Validate the entire byte script before invoking any body. Complete scripts stream independent `{index, value: token}` snapshots. Malformed syntax invokes `else` once with the malformed token descriptor and invokes no body. Operational failures propagate. |
| `grouped_find(entries, key)` | Read a group or return missing. Invalid entries and duplicate keys are errors. An owned frozen group can use its private index; deserialized data requires validation. |

Builders must be closed at a successful source-event boundary. Frozen values
must survive subsequent builder reuse without mutation, including nested bytes.
No partial builder or successful complete-inventory receipt may escape a failed
or cancelled execution. Script tokenization is syntax, not Bitcoin script
execution or an Ord-specific operation.

The graph step field `builder_kind` maps to instruction `kind`: graph `kind`
continues to mean the node type. Result variable `as`, optional group-key ports,
token body/else branches and the source profile are explicit in the editor.
Composition namespaces both builder names and result variables.

## Resource accounting and acceptance

V2 uses cumulative execution work across the complete source unit, with
cancellation checks throughout scanning and copying. Iteration does not reset
that accounting. Builder-owned storage, incoming items (including empty items),
byte values and charged allocations have separate limits. These counters do
not measure the whole Go heap or RSS; source parsing and physical storage retain
their independent contracts. Provisional limits must be checked against maximal
legacy-supported inputs before they become an activation basis.

| Counter | V2 ceiling |
| --- | ---: |
| Cumulative work for one source unit | 1,000,000,000 |
| Simultaneously live builders | 32 |
| Additions to one builder | 1,000,000 |
| Structural nodes in one value | 1,000,000 |
| Bytes in a builder scalar value | 16 MiB |
| Cumulative conservative builder storage charge | 1 GiB |
| Cumulative builder/token/fallback allocation charge | 32 GiB |

Dropping or freezing a builder refunds none of these cumulative charges. Old
materialized list and token operations retain their value-size ceiling; larger
scripts use the streaming iterator. General existing value-boundary checks and
linear text/byte comparisons also consume v2 work. These counters do not claim
to account for every allocation made by the interpreter or its adapters.

Required evidence includes 250,000 payload items, wide grouped tags, dense
non-envelope scripts, many occurrences, large bodies, cumulative failures across
events, retained snapshots, malformed-later-script rejection and cancellation.
The complete inventory graph also retains the native witness/item/occurrence
counters and diagnostic ordering. Exact native Lean/Full/ID bytes, old checkpoint
reads, selected-chain publication and recovery remain separate proof obligations.

Implementation is being coordinated across `recipe_ordered_program.go`, the
streaming runtime, definition/graph compilers and the complete-inventory graph.
`scripts/test-recipe-streaming-profile.js` checks graph/profile and composition
binding; independent Go contract tests cover runtime behavior. Passing graph
round trips alone does not establish runtime or native acceptance.

The independent focused cohort passed 54 top-level / 162 named cases with zero
failures or skips in 9.374 seconds. It covers all 256 token opcodes and truncated
forms, ownership and stale-index rejection, cancellation and cumulative work,
old identities, Go graph/AST admission and the authentic 56-row metadata fixture.
The original typed-value layout remains 128 bytes. The largest generic shape
tested has 875,003 structural nodes, 1,125,005 charged visits and 4,893,220 work;
its conservative cumulative allocation charge is 516,525,290 bytes. Receipt:
`build/streaming-v2-evidence/runtime-summary.json`.

The actual inventory graph separately matches frozen complete-inventory digests
at four million witness bytes, 250,000 payload items, 125,000 distinct field
groups and 100,000 occurrences. It also passes a combined case with exactly four
million witness bytes, 250,000 field payload pushes and 100,000 occurrences.
One-over cases fail at the corresponding ordinary assertion with no returned
inventory or receipt. These extreme synthetic cases complement bounded real
block and native physical checks; they are not full-chain throughput evidence.

Headless editor checks additionally exercise explicit profile selection and
undo, builder result fields, default builder kind and the malformed-token
branch, with lossless executable round-trip. This is component-level browser
evidence, separate from testing a newly packaged executable.

Private source projection now constructs only statically requested event fields
plus fields needed by the physical adapter. It preserves every event, validation
check and immutable value boundary. The public complete-event walker is
unchanged. Differential tests preserve the 877 occurrences, 4,016 diagnostics,
complete digest and all work/charge counters on block 792435. A same-build sample
reduces allocations from 207,601,709 to 148,871,389 bytes per block (28.29%).
Timing ranges overlap and vary substantially, so this establishes allocation
reduction, not a throughput improvement. The later projection/native cohort
passes in 9.361 seconds; its report is in `build/streaming-v2-evidence`.

The wider active-caller and Sat recovery cohort passes all 30 tests in 324.511
seconds. Two follow-up checks pass in 1.251 seconds: production placement refuses
decoded-only inventory, and cancellation during inventory acquisition propagates
without publishing entries. Controlled decoded-only placement/FIFO fixtures use
an explicitly supplied frozen inventory; they do not claim source authentication.
These correctness runs overlap other bounded checks and are not timing evidence.
`active-callers-summary.json` records both passing runs and retained failed history.
