# Block directory by height

[Gateway RC10 review](README.md) · 09 of 52 · Headers and block storage · **Internal index**

For a selected block height, Gateway can calculate exactly where to read the directory entry. This is the usual first route to a local raw block.

## Location and contents

One **catalogNNNNNNNN.dat** file covers 4,096 heights. Choose file number floor(H / 4,096). Within that file, start at byte **128 × (H modulo 4,096)**. Empty slots do not establish coverage.

| Bytes | What the 128-byte record contains |
| --- | --- |
| 4 + 8 + 32 | Record marker, height and block hash |
| 4 + 28 | Transaction count and reserved space |
| 4 + 8 + 4 | Segment number, frame offset and payload size |
| 32 + 4 | Whole-body SHA-256 digest and a CRC for the record |

## Why check a fixed slot?

The reader still compares the block identity. A different block can occupy the same height after a chain change. If the expected entry is missing or does not match, Gateway can consult its hash directory. Body verification is stronger than reading this entry alone.

## Measured cost

The 26 catalogue files occupied **13,164,416 bytes** for **102,847 entries** covering heights 0 through 102,846. All 28 reserved bytes were zero in every observed row. That is 2,879,716 reserved bytes in this directory. A format change would need a way to preserve direct access and recognize older records.

## Review point

Review the reserved space together with the repeated hash-directory row. Shrinking one record could affect two directories and their recovery guarantees.

## Evidence

Gateway RC10 · [raw_body_catalog_v3.go](../../raw_body_catalog_v3.go) · [raw_segments_v3.go](../../raw_segments_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[10  Block directory by hash](10-hash.md) · [11  Raw coverage and writer state](11-coverage.md) · [50  Two raw archive discrepancies](50-recovery.md)
