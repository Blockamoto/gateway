# Which older indexes are still active?

[Gateway RC10 review](README.md) · 43 of 52 · Retention and release boundaries · **Release boundary**

The portable RC10 source includes definitions for older features. To decide what is actually present, check the release gates, the active routing path and the files on disk. A catalogue label alone is insufficient.

## Legacy catalogue and RC10 status

| Earlier name or family | Status in the reviewed build |
| --- | --- |
| Headers, Blocks, Block Height | Available at the base layer. The height route derives a hash from the selected header. |
| Transaction locator and TXO spender | Older catalogue execution is disabled. The new Timeline stores use the separate locator implementation. |
| UTXO set, current address UTXOs, historical address outputs | Older native paths are outside the active catalogue. The proposed new UTXO Set has no active store here. |
| Sat index and Satline | Outside the active release. |
| Inscriptions and conventional or related inscription locators | Older specialized routes are excluded. Generic Bitcoin fields remain available. |
| Bitmap Districts, Parcels, Chain, Bitmap and compatibility interpretations | Older specialized definitions only. |

## What 0.7.9 can teach the new design

The previous coin store kept a current key set, recoverable transitions and linked output facts. History could pin amount and script records for other consumers. Sharing is useful when all owners have explicit lifetimes. A shared page can also keep many obsolete neighbors alive.

For migration, maintain a format inventory across the 0.7 release line. Treat a particular profile’s actual records as the evidence. This document checks the 0.7.9 comparison and does not assert that all ten releases have identical layouts.

## Review point

Keep the proposed importer separate from ordinary RC10 reads. No legacy store was activated, migrated or discarded in preparing this review.

## Evidence

Gateway RC10 · [release_availability.go](../../release_availability.go) · [index_catalog.go](../../index_catalog.go) · [gateway_b_recipe_engine.go](../../gateway_b_recipe_engine.go)

Gateway 0.7.9 at a9b1722 · utxo_store.go · docs/TXIO-INDEX.md · docs/ADDRESSES-INDEX.md

## Related reading

[27  Historical values and locking scripts](27-historical.md) · [35  UTXO Set](35-utxo.md) · [41  Older cache maps](41-cache.md)
