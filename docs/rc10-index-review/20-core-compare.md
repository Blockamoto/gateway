# Bitcoin Core and Gateway

[Gateway RC10 review](README.md) · 20 of 52 · Locators and reverse lookups · **Reference comparison**

Use a named Core version when reviewing an index. Core 31.0 stored a full transaction ID and repeated the block’s disk location. Core 32.1 has a different layout.

## What gets you from an ID to a transaction?

| Design | Search and resolution |
| --- | --- |
| Bitcoin Core 31.0 txindex | A full transaction ID leads to the local file, block position and transaction offset measured after the header. |
| Bitcoin Core 32.1 txindex | A five-byte keyed fingerprint narrows the search. A local block sequence number resolves the block, and a three-byte offset starts at the block’s beginning. Core reads candidates to confirm the full ID. |
| Gateway RC10 | Exact ID leads to height and transaction number. The checked block group supplies identity and the three-byte start. The saved coordinates can be returned offline. |

## What about spenders?

Core 32.1 uses an eight-byte fingerprint of an outpoint with a spending transaction position. It checks candidate transactions to locate the matching input. RC10 stores the complete outpoint and the spending input number. This permits exact saved-link lookup with the body offline.

Core’s historical txindex and txospenderindex require unpruned operation in the cited version. Gateway lets the lookup tracks outlive selected bodies. Both designs rely on the correct block when actually interpreting its bytes.

## Why the distinction matters

Short candidate keys reduce search storage. An exact offline answer needs either the original key or another independently retained source to resolve a candidate. The two systems also have different directory and database costs.

## Review point

Keep exact offline behavior as a comparison requirement. Benchmark any candidate-key variant against that requirement before adopting it.

## Evidence

Gateway RC10 · [locator_runs.go](../../locator_runs.go) · [locator_lookup.go](../../locator_lookup.go)

Bitcoin Core 32.1 unless marked · [31.0 txindex](https://github.com/bitcoin/bitcoin/blob/v31.0/src/index/txindex.cpp) · [32.1 transaction keys](https://github.com/bitcoin/bitcoin/blob/v32.1/src/index/txindex_key.h#L43-L105) · [ID confirmation](https://github.com/bitcoin/bitcoin/blob/v32.1/src/index/txindex.cpp#L145-L210) · [Spender keys](https://github.com/bitcoin/bitcoin/blob/v32.1/src/index/txospenderindex.cpp#L31-L54) · [Pruning limits](https://github.com/bitcoin/bitcoin/blob/v32.1/src/init.cpp#L952-L972)

## Related reading

[13  Transaction ID search](13-txid.md) · [17  TXO Spender Index](17-spenders.md) · [05  What a lookup actually proves](05-answers.md)
