# Mounted Bitcoin Core file index

[Gateway RC10 review](README.md) · 44 of 52 · Other sources and saved views · **Optional local source**

Gateway can build its own small map over Bitcoin Core’s local block files. It reads those files in place. The map belongs to Gateway. It is independent of the transaction index managed by Bitcoin Core itself.

## A 56-byte Gateway record

| Offset | Bytes | Contents |
| --- | --- | --- |
| 0 | 32 | Block hash |
| 32 | 4 | Core block file number |
| 36 | 8 | Start of the Bitcoin payload after Core’s eight-byte record prefix |
| 44 | 4 | Serialized payload length |
| 48 | 8 | Height slot kept for format stability. The reader re-establishes height against local headers. |

## Two files beside the profile

**core-block-locator-v1.bin** holds an eight-byte marker and the fixed records. **core-block-mount-v1.json** describes the source directory, file sizes, modification times, scan cursor, record count and decoding details. Neither file was in the measured profile. Their cost is outside the active ledger.

The map resolves a block hash to a file position. It has no input, output or transaction positions. When rebuilding its in-memory view, Gateway skips files absent from the manifest or missing on disk. A later valid entry for the same hash supersedes an earlier one.

## What activates the scan

The mount can be selected without requesting a complete scan. The preparation worker checks both the mount setting and permission to prepare files. No mounted file was scanned during this review.

## Review point

Test the source disappearing after Core prunes a file. Recheck the selected block and availability before using any retained position.

## Evidence

Gateway RC10 · [corestore.go](../../corestore.go) · [data_coverage.go](../../data_coverage.go) · [index_timeline.go](../../index_timeline.go)

## Related reading

[08  Raw Blocks](08-raw.md) · [20  Bitcoin Core and Gateway](20-core-compare.md) · [46  Local source and visit records](46-source-paths.md)
