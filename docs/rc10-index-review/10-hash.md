# Block directory by hash

[Gateway RC10 review](README.md) · 10 of 52 · Headers and block storage · **Internal index**

This route can find a locally retained block when the caller knows only its hash. It can also find a record missed by the height catalogue.

## What Gateway saves

Gateway chooses one of **256 hashXX.dat files** from the last byte of the displayed hash. A shard contains 128-byte directory rows. Gateway checks the full hash while searching recent entries in reverse order. The shard narrows the candidates. It does not make the entire lookup a single fixed-position read.

| Observation | Result in this profile |
| --- | --- |
| Hash-directory rows | 102,848 across 256 files |
| Logical size | 13,164,544 bytes |
| Rows matching a height row byte for byte | 102,847 |
| Additional row | Height 102,847, with a matching body in segment 0 |

## Why a shorter entry is a tradeoff

A shorter record could point to the matching height slot. That would move block details into a single owner. An incomplete height entry could then make a hash hit unusable. The extra row in this profile is a concrete case to test before changing that design.

## Another source of hashes

The next header’s previous-hash field can identify a verified parent on that branch. It cannot locate every physical block by hash, resolve every branch or identify a segment offset. The tip also has no successor yet.

## Review point

Compare full rows with compact references and a tested directory rebuild. Treat the matching bytes as gross overlap. An alternative still needs keys, file references and integrity checks.

## Evidence

Gateway RC10 · [raw_body_catalog_v3.go](../../raw_body_catalog_v3.go) · [raw_segments_v3.go](../../raw_segments_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[09  Block directory by height](09-height.md) · [06  Block Headers](06-headers.md) · [50  Two raw archive discrepancies](50-recovery.md)
