# Undo and Live

[Gateway RC10 review](README.md) · 37 of 52 · Proposed UTXO Set · **Proposal only**

**Live** answers whether Gateway should follow new blocks. **Undo** answers how it can return to an earlier checked block if the selected chain changes. A stopped client can encounter a different branch on restart.

## What to keep for each transition

| Change during the block | What undo needs |
| --- | --- |
| A previous member was spent | Its original key, creation information and all enabled facts. |
| A new output survived the block | Its key, so the disconnect can remove it. |
| An output was created and spent in the same block | It did not exist before or after. Avoid restoring it as an old coin. |
| A key was replaced | The pre-block state once, including any earlier occurrence, and the previous committed head. |

## Why 288 means two different things

Core protects a minimum recent depth of 288 blocks in its pruning policy. Actual file retention can be longer. Core has the disconnected block and separate undo information about spent coins. Gateway 0.7.9 also had a 288-transition limit.

For RC10 the proposal is **288 locally reversible transitions**, independent of raw retention. If the block is gone the undo information must still identify which new keys to remove. It must also restore prior facts even when the contributing Table source has expired.

## On a chain change

Pause current answers. Find the common ancestor, reverse disconnected blocks and apply the replacement branch in order. A missing transition, a deeper fork or damage requires a reviewed rebuild or checked earlier checkpoint. Preserve the last consistent state until recovery succeeds.

## Review point

Keep recovery on with the track, including while Live is off. A user choice to reduce undo would need an explicit warning about the possible rebuild.

## Evidence

Gateway RC10 · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md)

Gateway 0.7.9 at a9b1722 · utxo_store.go

Bitcoin Core 32.1 unless marked · [Pruning depth](https://github.com/bitcoin/bitcoin/blob/v32.1/src/validation.h#L66-L76) · [Undo record](https://github.com/bitcoin/bitcoin/blob/v32.1/src/undo.h#L29-L81) · [Disconnect logic](https://github.com/bitcoin/bitcoin/blob/v32.1/src/validation.cpp#L1991-L2068)

## Related reading

[38  Block 170, forward and backward](38-undo-example.md) · [39  Starting from a snapshot](39-snapshot.md) · [35  UTXO Set](35-utxo.md)
