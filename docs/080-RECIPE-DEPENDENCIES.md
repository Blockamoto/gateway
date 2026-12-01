# Recipe dependencies and same-block lineage

Current status, 2026-11-05: the public reviewed scheduler and guided editor
support declared dependencies. Sparse `bitcoin.reveal` and
`bitcoin.transaction` consumers use the recursive DAG executor; selected
parents run before their children at the same height. Saved-only parents are
read-only inputs and are never started implicitly. Display hierarchy does not
create an execution dependency.

This document describes the scalar same-block contract. Exact Coin
snapshot/delta and typed-table checkpoint inputs have separate contracts in
`080-NATIVE-CURRENT-ADDRESSES.md` and `080-TABLE-CHECKPOINT-INPUTS.md`.
Dependency support is source/storage-specific; it does not make every input
kind available to every recipe or establish complete built-in parity.

A parent may export one scalar column from a keyed table with an explicit
`"kind": "same_block"` and type `text`, `bool`, `integer`, or `null`. A child
declares a named dependency containing the parent instance, exact saved
revision, semantic hash, export name, type, and explicit
`"coverage": "same_block"`. A `dependency.lookup` expression takes the
declared dependency name and a text key. The compiler rejects unknown names,
missing coverage kinds and unsupported kinds.

The parent must have a completed receipt at the child's exact height and
block hash. A missing key in that complete receipt is absent. A missing,
damaged, differently anchored or incompatible receipt is unavailable and
blocks child completion. A present `null` is distinct from an absent key.
The public DAG path supports transitive parents and recursively validates
their immutable receipt lineage. Graph validation rejects cycles, incompatible
exports and excessive depth or size. Selecting a parent definition alone is
not evidence that its requested block is covered.

The child's unit records each exact parent receipt digest and semantic
identity. The executor rechecks those receipts under the same store mutex as
the child coverage compare-and-swap and head publication. The lineage-aware
read repeats that check under caller-supplied selected-chain authority. Generic
store reads and coverage queries reject dependent units rather than report
them as current without validation. The aggregate retained parent-read budget
is an operational limit; exceeding it does not mean a key is absent.

The export kind is deliberately explicit: scalar same-block lookup does not
implement UTXO state, Current Addresses, snapshot commitments, BIP30 handling
or undo. Those implemented families retain their own coverage and recovery
contracts.

The earlier nontransitive primitives in `recipe_dependency.go` and independent
consumer in `recipe_consumer.go` retain their narrower restrictions. They are
not the current public dependency-bearing execution path. That path is selected
in `index_run_worker.go` and implemented by `recipe_dag_consumer.go`,
`recipe_dag_execution.go`, `recipe_lineage.go` and `recipe_dag_dispatch.go`.
The `recipe_dag_admission_test.go`, `recipe_dag_dispatch_test.go` and
`recipe_dag_execution_test.go` checks cover reviewed execution, parent ordering,
transitive reads and stale-lineage refusal. Current evidence and its bounded
scope are recorded in `080-PARITY-MATRIX.md` and `080-ENGINE-LEDGER.md`.
