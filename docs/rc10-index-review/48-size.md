# Where the bytes went

[Gateway RC10 review](README.md) · 48 of 52 · Evidence and decisions · **Measured profile**

The selected RC10 stores totaled **240,987,291 bytes** on 23 December 2026. The six Timeline rows cover unequal ranges. Compare cost per record within a track before comparing totals between tracks.

## Logical file lengths

| Store | Coverage or record count | Bytes |
| --- | --- | --- |
| Working headers | Heights 0–981,304 | 78,504,400 |
| Raw segment, including framing | 102,849 physical records | 70,196,886 |
| Height catalogue | 102,847 entries | 13,164,416 |
| Hash directory | 102,848 entries | 13,164,544 |
| Raw coverage and cursor | Two JSON files | 25,040 |
| Transaction Locators and ID search | 233,978 transactions | 20,826,667 |
| Input Locators | 315,845 inputs | 12,550,371 |
| Output Locators | 290,074 outputs | 12,526,114 |
| TXO Spender Index | 213,011 ordinary inputs | 20,028,853 |
| Total | 372 active files | 240,987,291 |

## How to read the total

Raw Blocks and its directories together used **96,550,886 bytes**. All four lookup folders used **65,932,005 bytes** through height 102,833, including their active manifests. The active Table tree contained no separate saved Table results or user searches.

The separate Fresh bootstrap and metadata would add **78,494,663 bytes** to this accounting. Application code, jobs, cache, configuration, allocation rounding and temporary replacement files are excluded. One decimal MB equals 1,000,000 bytes.

## Review point

Use these as actual lengths for a small early-chain profile. Its unusually small blocks make a poor predictor of bytes per block near the current tip.

## Evidence

Gateway RC10 · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md) · [locator_store.go](../../locator_store.go) · [raw_segments_v3.go](../../raw_segments_v3.go)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[49  The cost of the four lookup stores](49-costs.md) · [50  Two raw archive discrepancies](50-recovery.md) · [51  Evidence and limits](51-methods.md)
