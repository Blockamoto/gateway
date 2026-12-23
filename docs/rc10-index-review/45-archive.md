# Gateway archive by block hash

[Gateway RC10 review](README.md) · 45 of 52 · Other sources and saved views · **Optional local source**

The Gateway archive location in Settings points to a store of individual block bodies and receipts. It is separate from Timeline’s segmented Raw Blocks track and from the location used to deliver client builds.

## The path is the lookup

| File under the archive root | Contents |
| --- | --- |
| blocks/HH/HASH.blk | Original block bytes. HH is the first two characters of the lower-case display hash. HASH is the complete hash. |
| blocks/HH/HASH.json | Receipt with schema, verifier version, height, block hash, byte count, digest, header, previous block and commit information. |
| migration/job-v1.json in the profile | The older transfer workflow can keep its own progress record here. It does not establish block coverage. |

## What is checked on a read

Resolve the path from the hash. Check the receipt version and claimed hash. Compare the body’s length and digest. A selected-chain reader still needs the correct branch and a verified source before reporting a checked field.

With no explicit archive root the helper uses the profile’s archive directory. The inspected profile had no such default directory. Other configured external directories were outside the measurement. A hash-addressed external copy can overlap a Timeline payload without appearing in the review ledger.

## Cost tradeoff

A path derived directly from a hash dispenses with a separate row lookup. Each body has an accompanying receipt, and many small files have directory and allocation costs. A retained segment packs many blocks into one file and uses separate directories.

## Review point

Keep path selection, archival copying and Timeline retention distinct. Confirm the owner of every copy before proposing space reclamation.

## Evidence

Gateway RC10 · [migration.go](../../migration.go) · [index_timeline.go](../../index_timeline.go) · [raw_segments_inventory_v3.go](../../raw_segments_inventory_v3.go)

## Related reading

[03  Files, folders and ownership](03-folders.md) · [08  Raw Blocks](08-raw.md) · [46  Local source and visit records](46-source-paths.md)
