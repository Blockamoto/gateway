# Raw Blocks

[Gateway RC10 review](README.md) · 08 of 52 · Headers and block storage · **Current track**

The raw archive stores complete Bitcoin blocks in arrival order. A position within a block remains useful when the same block is fetched again into a different file.

## Inside blkNNNNNNNN.dat

| Byte in record | Bytes | Contents |
| --- | --- | --- |
| 0 | 8 | Gateway record marker, GWRAW3 followed by a carriage return and line feed |
| 8 | 4 | Bitcoin payload length |
| 12 | 8 | Block height |
| 20 | 32 | This block’s own hash |
| 52 | Variable | Original Bitcoin header followed by transaction count and transaction bytes |

## Using a locator

For a record beginning at file byte P, the output at Bitcoin offset 410 starts at **P + 52 + 410**. The body stays in original order. RC10 creates separate locator files when those tracks are selected. The archive reader also understands older layouts, which can take a different read path.

## Cost and comparison

The observed segment had **102,849 physical records**. Payloads used 64,848,738 bytes. Framing used 5,348,148 more. Two records represented the same height and body.

Gateway rolls segments at 128 MiB. Bitcoin Core’s logical block record uses an eight-byte network and length prefix. Gateway’s extra 44 bytes supply a longer marker, height and hash. Core’s local file handling and Gateway’s envelope differ. The two files are not interchangeable.

## Review point

Before simplifying the prefix, prove that recovery can still identify a complete record when one or both directories are unavailable.

## Evidence

Gateway RC10 · [raw_segments_v3.go](../../raw_segments_v3.go) · [raw_body_catalog_v3.go](../../raw_body_catalog_v3.go) · [raw_coverage_v3.go](../../raw_coverage_v3.go)

Bitcoin Core 32.1 unless marked · [Block writer](https://github.com/bitcoin/bitcoin/blob/v32.1/src/node/blockstorage.cpp#L729-L793) · [Block file size](https://github.com/bitcoin/bitcoin/blob/v32.1/src/node/blockstorage.h#L110-L126)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[09  Block directory by height](09-height.md) · [10  Block directory by hash](10-hash.md) · [50  Two raw archive discrepancies](50-recovery.md)
