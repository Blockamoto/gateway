# Gateway protocol architecture decision brief

19 November 2026 · Research handoff

**Keep one executable recipe format. Keep the Bitcoin source responsible for chain facts. Give protocol authors a checked way to use another index’s evidence at the point in history where their rule applies.** The survey found that extracting a message and determining what changed are distinct tasks. A Rune allocation depends on the assets its inputs carried. A BRC-20 transfer can depend on an ordinary later spend. A Bitcoin commitment to an external ledger needs that ledger or a disclosed proof before it can support a state claim. [Sourced capability matrix](../080-PROTOCOL-ARCHITECTURE-AUDIT.md)

## Where the core should end

| Responsibility | Boundary supported by the evidence |
| --- | --- |
| Bitcoin source | Preserve block and transaction identity, input and output order, amounts, outpoints, scripts and witness bytes. Expose the selected-chain anchor, coverage and verification actually performed. A transaction Merkle inclusion check alone cannot attest to full Bitcoin consensus validation. |
| Recipe and reusable indexes | Apply versioned carrier, decoding, activation, allocation and precedence rules. Retain the source positions and parent receipts behind each accepted transition. Distinguish a known missing key in a complete checkpoint from unavailable history. |
| External or private state | Observe Bitcoin commitments as such. Lightning public topology needs signed gossip checked against funding outputs. RGB and Taproot Assets need relevant client proofs. Stacks, Liquid and Rootstock need their own validation histories. Even with those sources, private liquidity, undisclosed transfers and confidential amounts can remain unknown. |

The same distinction applies across historical colored coins and Omni, Counterparty and Stamps, BRC-20, Runes, Atomicals, TAP and Bitmap. The family-by-family comparison identifies detection, byte assembly, contextual validity, state and implementation status. The DMT-shaped case is a requirement for historical data and deterministic rules. [Bitcoin-carried families](../080-PROTOCOL-CARRIERS.md) · [External evidence and privacy limits](../080-PROTOCOL-EXTERNAL-EVIDENCE.md)

**Miner messages are the simplest test.** Generic operations recovered the Genesis headline. The same predicate returned zero candidates on bundled Block 1. In block 908657 the pool tag starts at byte 9, even though a whole-field script-token walk runs out of bytes at a later push. The host should expose the raw coinbase field, distinguish the BIP34 height prefix where applicable, and let a recipe choose its search rule. The tag establishes what appeared in the block. Authenticating a miner or operator requires additional evidence. [Coinbase analysis](miner-messages.md)

**Ordinals is the harder test.** A frozen on-chain Ordinals policy can in principle be derived from complete accepted Bitcoin history. Gateway already runs ordinary Bitcoin-event recipes for occurrence inventory and Bitmap Districts. It also has working metadata and properties compositions. The current Sat source still supplies interpreted inscription occurrences, while numbering, identity, movement and parent evidence retain specialized dependencies. Full historical replacement of those paths and dependent Parcel results remains unverified. [Stage-by-stage Ordinals reconstruction](raw-bitcoin-ordinals.md)

## What had already been implemented and verified

The isolated decoder preview was already running when the audit-only clarification arrived. The following results come from its existing receipts.

| Prior work | Verification on record |
| --- | --- |
| Historical ARC4, bounded UTF-8 JSON and unsigned LEB128 through 128 bits | All three operations were selected through Flow, compiled and run on bundled Block 1. The LEB128 input was a real output-script byte. ARC4 and JSON used labelled reference inputs. Seventeen targeted Go tests passed. [Browser receipt](../../build/recipe-decoders-r29/c1-browser/result.json) · [Decoder test receipt](../../build/protocol-architecture-audit/decoder-result.json) |
| Retained carrier and parser checks | Gateway reproduced all 14 integers extracted independently from three carriers in block 908657, including an integer above uint64. Ordinary Ord flows matched the existing implementation for 877 reveals on block 792435. [Retained-carrier comparison](../../build/protocol-architecture-audit/retained-decoder-result.json) · [Verification scope](../080-PROTOCOL-AUDIT-CHECKS.md) |
| State handling and preservation | Bounded tests exercised missing dependencies, rollback and publication checks. The protected review files matched the source at the time of the earlier preview verification. [Lookup and rollback tests](../../build/protocol-architecture-audit/lookup-and-undo.log) · [Recorded preservation check](../../build/recipe-decoders-r29/preservation-final.json) |

## What remains open

Full historical Ordinals and Parcel parity, authoritative token-ledger balances across activation boundaries, and production-scale replay and reorganization costs remain unverified. The separate Output-table work also awaits acceptance. External and private state has a different limitation: some facts require another source, and some remain undisclosed even to a validating observer.

**The next design decision is the historical read contract.** Define how a child names the producer revision, selected block, transaction position and whether it needs state before or after that transaction. Require explicit outcomes for unavailable history, a proved absence and an invalidated parent after a reorganization. This is the smallest proposed change that addresses multiple ownership and transfer cases. Exact amount arithmetic and reviewable grouping of large Flow graphs are separate decisions. [Engine ledger](../080-ENGINE-LEDGER.md) · [Ranked recommendations](../080-PROTOCOL-ARCHITECTURE-AUDIT.md#priorities-and-acceptance-decisions)
