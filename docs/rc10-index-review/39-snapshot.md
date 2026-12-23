# Starting from a snapshot

[Gateway RC10 review](README.md) · 39 of 52 · Proposed UTXO Set · **Open decision**

A UTXO snapshot is a prepared list of the unspent coins at one exact height and block hash. Starting there can avoid waiting for a complete forward replay. It introduces a separate question about who established that list.

## What the fourth plan question means

| Route | What the user relies on |
| --- | --- |
| Start at genesis | Gateway processes an unbroken sequence of available checked blocks under a declared verification scope. |
| Resume a local checkpoint | The same profile has already committed a compatible state, its settings, integrity checks and exact chain anchor. |
| Import a prepared set | The imported content, network, base hash and expected commitment must be authenticated under an explicit trust policy. |

## Why having headers is insufficient

A Bitcoin header can identify the base block. It does not directly commit to Gateway’s complete list of current coins. A Fresh header file therefore cannot establish membership or prove a supplied balance. A file’s checksum by itself only checks it against the checksum’s source.

Bitcoin Core’s AssumeUTXO design uses recognized snapshot commitments and a separate background validation path. A Core coin also lacks Gateway’s proposed transaction ordinal. Any importer needs a way to derive missing coordinates or label them unavailable.

## Limits of a snapshot

Current membership at height H does not supply prior spends, historical scripts, an address history or all earlier undo records. State imported today would initially have a shorter reversible history. Reaching the tip does not automatically close any earlier gaps.

## Review point

For the first implementation, use genesis and local resume. Revisit external snapshots once there is a published trust policy, independent verification route and a plan for incomplete coordinates.

## Evidence

Gateway RC10 · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md)

Bitcoin Core 32.1 unless marked · [AssumeUTXO design](https://github.com/bitcoin/bitcoin/blob/v32.1/doc/design/assumeutxo.md) · [Coin record](https://github.com/bitcoin/bitcoin/blob/v32.1/src/coins.h#L24-L82)

## Related reading

[35  UTXO Set](35-utxo.md) · [37  Undo and Live](37-undo.md) · [27  Historical values and locking scripts](27-historical.md)
