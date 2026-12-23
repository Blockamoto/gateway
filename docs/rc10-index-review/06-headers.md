# Block Headers

[Gateway RC10 review](README.md) · 06 of 52 · Headers and block storage · **Current track**

Given a height, Gateway reads the corresponding 80 bytes from **headers/headers.bin**. That file supplies the reference chain even if no full blocks are retained.

## Record layout

| Starting byte | Size | Bitcoin field |
| --- | --- | --- |
| 0 | 4 | Version |
| 4 | 32 | Previous block’s hash |
| 36 | 32 | Transaction Merkle root |
| 68 | 4 | Timestamp |
| 72 | 4 | Encoded difficulty target |
| 76 | 4 | Nonce |

## Finding a hash

The record for height H starts at **80 × H**. At height 170 that is file byte 13,600. The 80-byte header gives the block’s own hash by double SHA-256. The previous-hash field identifies its parent. Header lookup by height needs neither an offset table nor a separately expanded header field.

## Measured on the review profile

**981,305 headers** occupied **78,504,400 bytes**, through height 981,304. Headers reach much farther than this profile’s local raw bodies. A header at a height supplies no transaction count, output amount or proof of local block availability.

An optional packaged bootstrap was present outside the profile. The active chain can advance beyond that starting copy. Table also has an optional saved hash representation for ranges with their own retention rules.

## Review point

Keep a single visible header track. Show progress toward the known target consistently and distinguish header coverage from body coverage.

## Evidence

Gateway RC10 · [index_block_height.go](../../index_block_height.go) · [shipped_hashes.go](../../shipped_hashes.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[07  Block Height and header bootstrap](07-bootstrap.md) · [21  Table header views and block hashes](21-table-hashes.md) · [09  Block directory by height](09-height.md)
