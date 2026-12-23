# What a lookup actually proves

[Gateway RC10 review](README.md) · 05 of 52 · Architecture · **Architecture**

An index can name a position or a relationship while the corresponding block is offline. A saved claim, a direct byte read and a full block check give different levels of assurance.

## Follow a lookup through the reader

| Result | Checks and limits |
| --- | --- |
| Position only | Saved block identity and coordinates are available. A field value may still be unavailable. |
| Direct local read | Check the group, matching archive receipt, segment frame and header. Read the requested bytes. The amount path can read eight payload bytes. |
| Verify full block | Check the block against the selected header, recompute the body digest and compare the parsed position. This gives stronger evidence about the body. |
| Fetch when requested | Resolve the block by identity. Retrieve the whole matching block from an available source with authorization, verify it and apply the saved position. |
| Different block at this height | Reject the stale link. Rebuild the affected coverage on the selected branch before trusting the result. |
| No matching spend | Report unknown for this history search. A missing entry cannot establish a current coin balance. |

## Practical limits

Direct reads can also touch a manifest, directory pages, a whole position group and the storage device’s pages. Eight amount bytes describe the requested payload. They cannot predict elapsed time.

A checked block ties the lookup to particular Bitcoin bytes. Gateway does not perform all the chain, script and spending checks of a fully validating node. Peer delivery of individual values with proofs remains a future design question.

## Review point

Keep the result state visible beside each answer, especially after pruning, a chain change or a partial import.

## Evidence

Gateway RC10 · [locator_lookup.go](../../locator_lookup.go) · [locator_http.go](../../locator_http.go) · [table-locators.js](../../ui/shell/table-locators.js)

## Related reading

[17  TXO Spender Index](17-spenders.md) · [40  What survives removal?](40-lifecycle.md) · [35  UTXO Set](35-utxo.md)
