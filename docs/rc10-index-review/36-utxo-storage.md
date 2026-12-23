# Coin records and optional data

[Gateway RC10 review](README.md) · 36 of 52 · Proposed UTXO Set · **Proposal only**

**Bitcoin Core keeps both the amount and the locking script** of every coin in its current set. It needs the previous output to validate a spend. Gateway can offer a smaller membership view because the proposed view has a narrower job.

## One possible Gateway record

A full transaction ID and four-byte output number make a 36-byte key. Add four bytes for creation height and two for the transaction number. This gives **42 bytes** before optional facts. Derive the coinbase flag from transaction zero only after checking coinbase placement. Resolve the creation hash through the anchored header chain.

| Selection | Offline capability | Bytes at height 170 |
| --- | --- | --- |
| Membership only | Which eligible outputs remain and their coordinates | 7,182 |
| With amounts | Also read amounts and compute a total | 8,550 |
| With scripts | Also read the exact locking scripts | 18,810 |
| With both | All of the above | 20,178 |

## What the numbers mean

The example has **171 members**, with 11,628 script bytes including lengths. These are uncompressed record costs. They omit the head, search structures, storage engine and undo. For N members and S script bytes including lengths, the four costs are 42N, 50N, 42N + S and 50N + S.

A grouped full record stores transaction identity and creation data once for T distinct transactions. Its simple model is 42T + 12N + S. Here T is 170 and the grouped option costs 20,820 bytes, **642 more**. More siblings per transaction can reverse that result.

## Review point

Keep disabled facts explicitly unavailable. Turning them on later requires a reviewed backfill or another checked owner. Avoid a mandatory dependency on any optional locator.

## Evidence

Gateway RC10 · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md)

Bitcoin Core 32.1 unless marked · [Coin record](https://github.com/bitcoin/bitcoin/blob/v32.1/src/coins.h#L24-L82) · [Outpoint key](https://github.com/bitcoin/bitcoin/blob/v32.1/src/txdb.cpp#L41-L55) · [Amount and script encoding](https://github.com/bitcoin/bitcoin/blob/v32.1/src/compressor.h#L54-L112) · [Input checks](https://github.com/bitcoin/bitcoin/blob/v32.1/src/consensus/tx_verify.cpp#L151-L194)

## Related reading

[27  Historical values and locking scripts](27-historical.md) · [38  Block 170, forward and backward](38-undo-example.md) · [35  UTXO Set](35-utxo.md)
