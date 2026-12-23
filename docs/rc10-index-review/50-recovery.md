# Two raw archive discrepancies

[Gateway RC10 review](README.md) · 50 of 52 · Evidence and decisions · **Observed, cause open**

A read-only comparison found a repeated record and a block covered by only one directory. Every tested locator still matched its source. The two discrepancies fall at different heights and may have different causes.

## Height 56,411 has two identical physical records

| Segment 0 frame offset | Total bytes | Directory reference |
| --- | --- | --- |
| 18,196,949 | 268 | Neither directory referred to this copy. |
| 18,197,217 | 268 | The saved directories selected this copy. |

Both frames and payloads matched. A file walker would see the height twice. A directory-based read would use the selected copy. Both physical records are included in the byte totals.

## Height 102,847 has a hash entry and a body

Segment 0 contained a frame at file offset **70,188,862**, with a 7,972-byte payload and four transactions. The corresponding hash row existed. The height catalogue and coverage stopped at **102,846**. The hash route supplied a physical reference that the height route lacked.

## What to investigate

The normal write path can append bytes, publish a hash entry and then update the height slot and coverage. Interruption between those stages is one possible explanation. No observation proves a crash, loss of funds or a particular cause. A stable file snapshot is not a transactional snapshot.

On a copy, interrupt at each stage. Reconcile only complete, verified bodies. Confirm duplicate handling, restart, height and hash reads, coverage, no accidental append and rollback on failure. Include a partial final frame and an internal gap.

## Review point

Preserve the original evidence. No production directory was repaired, compacted or deleted during this review.

## Evidence

Gateway RC10 · [raw_segments_v3.go](../../raw_segments_v3.go) · [raw_body_catalog_v3.go](../../raw_body_catalog_v3.go) · [raw_coverage_v3.go](../../raw_coverage_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[09  Block directory by height](09-height.md) · [10  Block directory by hash](10-hash.md) · [51  Evidence and limits](51-methods.md)
