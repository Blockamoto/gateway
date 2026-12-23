# Transaction ID search

[Gateway RC10 review](README.md) · 13 of 52 · Locators and reverse lookups · **Part of Transaction Locators**

A transaction ID identifies a transaction by hash. Gateway searches for its occurrence in the saved history. A match gives a block height and a transaction number. The position vector then gives the byte start.

## The exact key record

| Component | Width | Reason |
| --- | --- | --- |
| Transaction ID | 32 bytes | Retain the full identifier for offline matching. |
| Height minus the file’s base height | 0–4 bytes | Use a common width sufficient for this file. |
| Transaction number | 2 bytes | Select the transaction within the matched block. |
| Total before page overhead | 34–38 bytes | The three-byte start is stored separately. |

## Search in practice

Permanent keys are sorted into files. A search checks eligible files and pages for **all matching occurrences**. For block identity it resolves the matching group. Repeated IDs in historical blocks make it unsafe to silently select the first matching row.

The sample used widths 35, 36 and 37. Its **233,978 rows** occupied **8,500,112 bytes** of key data. The earlier fixed 39-byte estimate no longer describes the installed writer.

## Why keep the ID?

A caller can resolve an input’s previous transaction ID with the source block offline. The input’s output number specifies which output to read next. That still requires the corresponding bytes or another retained representation for the amount. A transaction ID alone cannot tell an ordinary peer which historical block to deliver.

## Review point

A compact candidate search is worth comparing only if it preserves the required offline answers or clearly labels the extra need for source data.

## Evidence

Gateway RC10 · [locator_runs.go](../../locator_runs.go) · [locator_partition.go](../../locator_partition.go) · [locator_lookup.go](../../locator_lookup.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[12  Transaction Locators](12-transactions.md) · [20  Bitcoin Core and Gateway](20-core-compare.md) · [19  Sorted key files and page directories](19-search-files.md)
