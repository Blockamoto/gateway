# Raw coverage and writer state

[Gateway RC10 review](README.md) · 11 of 52 · Headers and block storage · **Internal index**

Gateway needs a quick answer to which block ranges are saved, a place to resume appending and a record of pruning. These are distinct from the raw record and the two routes used to find it.

## Files under indexes/blocks/segments-v3

| File | What it tells the client | Limit |
| --- | --- | --- |
| coverage-v1.json | Published saved ranges and supporting details | Coverage may lag an individual directory write. |
| writer.json | Where the writer expects to continue | A cursor cannot verify the last complete record. |
| pruned.json | Information used when records have been pruned | Conditional. Its absence alone cannot establish complete coverage. |
| blk, catalog and hash files | Physical records and their two lookup paths | Inspect together when the three views disagree. |

## What the sample shows

**coverage-v1.json** used 25,010 bytes and reported heights 0 through 102,846. **writer.json** used 30 bytes. The hash directory already contained height 102,847. The four independent lookup tracks ended at height 102,833.

That makes three different answers to “how far have we got?” For UI purposes the meaningful number depends on the question. A verified header, a saved body and an indexed output can each have a different tip.

## Recovery rule

Check the newly written record, both directories and the advertised range before treating them as consistent. During a review, retain the original files. Run any proposed reconciliation on an isolated copy and compare it with the untouched input.

## Review point

Expose coverage per store. Label a missing range as unavailable or unknown until the relevant evidence is present.

## Evidence

Gateway RC10 · [raw_coverage_v3.go](../../raw_coverage_v3.go) · [raw_segments_v3.go](../../raw_segments_v3.go) · [raw_segments_delete_v3.go](../../raw_segments_delete_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[50  Two raw archive discrepancies](50-recovery.md) · [05  What a lookup actually proves](05-answers.md) · [40  What survives removal?](40-lifecycle.md)
