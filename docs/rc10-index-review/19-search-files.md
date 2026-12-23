# Sorted key files and page directories

[Gateway RC10 review](README.md) · 19 of 52 · Locators and reverse lookups · **Internal index**

Transaction ID search and the TXO Spender Index both need fast searches by key across saved ranges. They use the same search machinery. Each owns separate files and answers a different question.

## From a key to an occurrence

| Stage | How it narrows the search |
| --- | --- |
| File selection | Use the track’s manifest, saved bounds and key prefix. A file can cover several disjoint ranges. |
| Page selection | Search checked boundaries. A key page holds up to 128 rows. Boundary metadata includes first and last four-byte prefixes and a digest. |
| Exact comparison | Read the eligible pages and compare the complete ID or outpoint. Retain every matching occurrence. |
| Row resolution | Resolve block identity and the transaction or input number. The locator vector is separate from the search key. |

## Publishing and merging

Small permanent search files merge in groups of four across ranges. When the planned search size reaches 384 MiB, the writer can divide keys into eight groups by the first three bits of their ID. Subsequent writes can consolidate within a group. A query can skip other groups. It still checks the eligible files for duplicate keys.

Rolling coverage keeps its search keys with the pieces that can expire. The measured permanent profile used 11 separate search files for transaction IDs and seven for spenders.

## The cost to measure next

Merging reduces future file visits at the cost of rewriting keys during a build. Prefix filtering reduces candidates without replacing exact comparisons. Neither effect determines elapsed time on a given disk.

## Review point

Compare bytes written during merges, pages checked per query and worst-case repeated IDs. Test both sparse coverage and a rolling window.

## Evidence

Gateway RC10 · [locator_runs.go](../../locator_runs.go) · [locator_partition.go](../../locator_partition.go) · [locator_piece.go](../../locator_piece.go) · [locator_directory.go](../../locator_directory.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[13  Transaction ID search](13-txid.md) · [17  TXO Spender Index](17-spenders.md) · [49  The cost of the four lookup stores](49-costs.md)
