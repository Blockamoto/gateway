# The cost of the four lookup stores

[Gateway RC10 review](README.md) · 49 of 52 · Evidence and decisions · **Measured profile**

The four tracks covered the same 102,834 heights. The three-byte starts themselves accounted for **2,519,691 bytes**. Directories, checks, keys and block records explain the rest of the measured cost.

## Every byte in the four folders

| Component | Bytes | What would reduce it? |
| --- | --- | --- |
| Position vectors | 2,519,691 | Packing adds decoding work. Keep three bytes for now. |
| Child boundaries | 162,797 | Already omit common one-child counts. |
| Exact ID and spend keys | 16,911,731 | Smaller candidates can require body access for confirmation. |
| Block metadata | 31,261,536 | Share common verified facts across matching groups. |
| Checked directories and file framing | 15,053,248 | Measure coarser verification against the cost of one read. |
| Active manifests | 23,002 | Four independent owners and revisions. |
| Total | 65,932,005 | 82 data files and four manifests. |

## How much could be shared?

A group carries 72 common bytes and a four-byte track count. The upper bound on common bytes repeated beyond one owner is **102,834 × 3 × 72 = 22,212,144 bytes**. This is gross duplication. New references, verification, versioning and independent deletion would consume part of any saving.

Position packing from 24 to 22 bits could save roughly **210,000 bytes** here before padding. The 28 zero bytes in the two archive directory formats occupy **5,759,460 bytes** combined. That space overlaps the cost of keeping the second directory. Avoid adding both as independent savings.

## Review point

Measure a shared checked block record first. Verify that independently removable tracks can still resolve a position when the body and all other tracks are gone.

## Figures

[Download the per-track breakdown](lookup-costs.csv). The active ledger already includes these bytes.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_directory.go](../../locator_directory.go) · [raw_body_catalog_v3.go](../../raw_body_catalog_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[18  Locator manifests and block records](18-loc-files.md) · [09  Block directory by height](09-height.md) · [52  Decisions for the next review](52-review.md)
