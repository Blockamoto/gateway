# Bounded mainnet 0.0.bitmap evidence

This fixture retains authentic Bitcoin bytes for the `0.0.bitmap` inscription
`fc7856f1f55a4451c87a1148400e2e6dae160ef15a590e21b607288721b7c8cbi0`,
at `1362i0.843701`. Its declared District parent is the existing `0.bitmap`
fixture, `86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0`,
at `953i0.792435`. The child has its own ten-byte `text/plain;charset=utf-8`
body, an inscription in input 1, pointer 546, and parent tag 3.

[The manifest](source-manifest.json) records retrieval URLs, UTC times, lengths,
SHA-256 digests, transaction positions and FIFO movement offsets. Ten new raw
files plus [the existing District block](../genesis-block.raw) total 11 blocks
and 17,303,589 bytes. Block 0 supplies the target transaction count of one. The
relationship proof uses the other ten blocks. Explorer children and outspend
responses were discovery hints; acceptance uses the retained raw bytes.

[TestRecipeParcelMainnetBoundedAncestry](../../../recipe_parcel_mainnet_test.go)
derives the District winner through the explicitly selected candidate native
Bitcoin-source adapter, after its hard equivalence-identity check. This fixture
does not itself establish public activation. The earlier ordinary-v1 barriers
at 3,000 empty payload pushes and 65 distinct raw tags were subsequently resolved
by the separately tested streaming-v2 inventory; its wider admission and physical
equivalence review controls current inventory/District activation.
It checks all eleven spends from parent creation through the child, including
two same-block moves and two nonzero FIFO offsets. All required previous-output
values are in the retained blocks. The twelve ancestry transactions contain four
Ord envelopes: the District, one PNG child, one HTML child, and this Parcel.

The test runs both the complete [legacy Parcel JSON](../../../recipes/builtins/bitmap-parcels-standard-v1-retained-raw.json)
and [ordinary Bitcoin-source Parcel JSON](../../../recipes/protocols/bitmap-parcels-from-bitcoin-retained-raw.json)
over that transaction scope and compares all typed output state, including proof
bytes. The ordinary source retains every block's `tx_begin` control events,
including the coinbase initialization of block counters. Other Bitcoin events
are limited to the ancestry transactions, with every input and original index
preserved. It receives no host inscription inventory. The explicit identity and
relationship lookups retain their existing authenticated parser and checked
replay contracts.

Run the offline mode with Go modules disabled:

```powershell
$env:GO111MODULE = 'off'
$env:CGO_ENABLED = '0'
go test -run '^TestRecipeParcelMainnetBoundedAncestry$' -count=1 -v .
```

Offline mode uses sparse selected-header fixture slots and says so in its log.
To check connected mainnet headers, set `GATEWAY_PARCEL_MAINNET_HEADERS` to an
existing binary file of consecutive 80-byte headers before running the same
command. The test reads exactly 843,702 headers into a private copy, verifies
mainnet genesis, proof of work, links, difficulty transitions and median time
past, and logs its SHA-256. It never changes the supplied file. The known prefix
digest is `41ff656f3905c383c2eb2e71c0fedd6ef99c0b53e21c28cadd12295696493fb3`.

The origin District winner is a real immutable result under the pinned profile's
792435 activation rule. The test does not manufacture a completed District
checkpoint at the later Parcel height. It injects the origin winner and bounded
positive relationship source only at the test boundary, and asserts that the
production District-checkpoint gate and all three proof-prefix providers still
reject incomplete coverage.

The scoped ancestry evaluation checks for an earlier qualifying Parcel on every
transaction that spends the authenticated parent satpoint, including its
creation transaction. It does not evaluate every unrelated inscription or
publish whole-block, whole-chain or complete-prefix coverage. Header and raw
integrity checks are not a full Bitcoin UTXO/script validation or a full Ord
index rebuild. The proof needs no negative no-spend attestation and says nothing
about current ownership. Its persisted raw replay is checked again on reopening;
replacing an intermediate movement header must invalidate it.

On 2026-11-04, the explicitly selected candidate comparison passed in 11.254
seconds with connected-header validation. The earlier offline fixture comparison
passed in 9.347 seconds. The ordinary graph retained
33,934 `tx_begin` controls and 32 ancestry input events. Both programs produced
the same ten-block replay receipt:
`b55d472fb602449fecb28c6e175fa38da1b159cf4955e2413e00073bbe14ab87`.
These are focused test results for the candidate, not public activation,
throughput measurements or whole-chain acceptance. The initial ordinary test
exposed a fixture filter that omitted the
coinbase `tx_begin`; retaining the required block initialization fixed that test
scope without changing the program or product code.

The new [v4 pipeline test](../../../recipe_ord_parent_pipeline_test.go) and
[v4 owned receipt tests](../../../bitmap_parent_replay_080_test.go) reuse these
authentic blocks for ordinary declaration, placement, initial origin and bounded
parent replay. The receipt has a separate namespace and policy binding; it is
recomputed on detached reopening, and consistently rehashed forged placement or
start values are rejected. The older receipt above remains a frozen v3 result,
not a byte-parity claim for v4. This pair exercises direct-output initial origin;
authentic inscription fee-origin evidence is not supplied by this fixture.
