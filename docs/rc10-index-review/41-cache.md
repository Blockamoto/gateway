# Older cache maps

[Gateway RC10 review](README.md) · 41 of 52 · Retention and release boundaries · **Compatibility storage**

A file named **cache-index.json** exists in the reviewed profile. It used 78 bytes and contained four empty maps. The active Timeline transactions and spenders were in the locator directories.

## What these maps describe

| Map | Intended purpose | Entries observed |
| --- | --- | --- |
| blocks | Cached block objects keyed by identity | 0 |
| heights | A cached route from height to block | 0 |
| tx | Cached transaction sightings | 0 |
| spends | Positive cached spend observations | 0 |

## Why they are easy to confuse

A cache can remember a previously seen result even when it has no complete coverage. A miss cannot rule out a transaction or a spend. The four managed Timeline lookups have explicit manifests and saved ranges. Do not combine row totals across these paths.

An older routine name referring to 0.2 is evidence of a code convention. It does not establish a published 0.2 release or a commitment to preserve every older layout. The reviewed RC10 profile had no active raw, hex or JSON cache tree at its root.

## Cleanup review

Trace all reachable readers and writers in the portable build. Check whether a fresh client needs the empty schema at all. If an old reader remains necessary, separate it from fresh-start writes and route legacy conversion to the migration tool.

## Review point

Removal has not been authorized here. A test should prove that startup, Explorer and a saved-position refetch work on a new profile before retiring any path.

## Evidence

Gateway RC10 · [cache.go](../../cache.go) · [release_availability.go](../../release_availability.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[42  Progress, peers and profile records](42-support.md) · [43  Which older indexes are still active?](43-legacy.md) · [03  Files, folders and ownership](03-folders.md)
