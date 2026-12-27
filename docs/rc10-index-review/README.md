# Gateway 0.8.0 RC10 index review

**Historical review.** [Engine 5](../RC10-ENGINE.md) covers the seventh track, shared projections and retention. The [storage summary](../RC10-STORAGE.md) includes the earlier Storage 4 measurements.

23 December 2026 · Portable client c4f8443 · Read-only review

**[Start with the short consolidation audit](../RC10-CONSOLIDATION-AUDIT.md)** for the three jobs behind all 15 internal lookups and the recommended repair order.

For a field walkthrough, read [01  How Gateway finds a field](01-map.md), then follow [02  One output, three ways to find it](02-example.md). Each document has its own review point and evidence. Numbers on these pages describe a single local profile at a known time. Optional stores and proposals are identified separately.

## Main findings

- The [active byte ledger](48-size.md) covers 372 files totaling 240,987,291 bytes. The Fresh bootstrap is counted separately.

- All three position vectors and both kinds of exact search keys matched their source in the common 102,834-block range. The [raw archive review](50-recovery.md) found two directory discrepancies outside the lookup data itself.

- A proposed [UTXO Set](35-utxo.md) would appear on Timeline by default. Amounts and locking scripts would be independent choices. [Undo](37-undo.md) would keep 288 reversible transitions even when Live is paused.

- Read the [existing architecture](../RC10-ARCHITECTURE.md) and the [updated plan](../RC10-UTXO-PLAN.md) alongside the [decision list](52-review.md).

## How to use this review

All coordinates count from zero. File sizes are logical lengths in bytes. Activity and retention vary by profile. The architecture pages cover current behavior, the UTXO pages are a proposal, and the legacy pages are reference material. No source block, profile, client or setting was changed.

See the [storage ledger as CSV](measured-bytes.csv) for the figures and the [method](51-methods.md) for what was checked.

The [four lookup folders](lookup-costs.csv) have a separate cost breakdown. Its bytes are already included in the active ledger.

## Architecture

- [01  How Gateway finds a field](01-map.md) · Architecture
- [02  One output, three ways to find it](02-example.md) · Worked example
- [03  Files, folders and ownership](03-folders.md) · Architecture
- [04  Which fields need positions?](04-fields.md) · Architecture
- [05  What a lookup actually proves](05-answers.md) · Architecture

## Headers and block storage

- [06  Block Headers](06-headers.md) · Current track
- [07  Block Height and header bootstrap](07-bootstrap.md) · Derived index and package
- [08  Raw Blocks](08-raw.md) · Current track
- [09  Block directory by height](09-height.md) · Internal index
- [10  Block directory by hash](10-hash.md) · Internal index
- [11  Raw coverage and writer state](11-coverage.md) · Internal index

## Locators and reverse lookups

- [12  Transaction Locators](12-transactions.md) · Optional track
- [13  Transaction ID search](13-txid.md) · Part of Transaction Locators
- [14  Input Locators](14-inputs.md) · Optional track
- [15  Output Locators](15-outputs.md) · Optional track
- [16  Finding a child locator](16-boundaries.md) · Internal index
- [17  TXO Spender Index](17-spenders.md) · Optional track
- [18  Locator manifests and block records](18-loc-files.md) · Internal index
- [19  Sorted key files and page directories](19-search-files.md) · Internal index
- [20  Bitcoin Core and Gateway](20-core-compare.md) · Reference comparison

## Bitcoin Table stores

- [21  Table header views and block hashes](21-table-hashes.md) · Optional Table storage
- [22  Saved Bitcoin datasets](22-table-source.md) · Optional Table storage
- [23  Table transaction ID order](23-table-tx.md) · Internal Table index
- [24  Table outpoint order](24-table-spend.md) · Internal Table index
- [25  Native Bitcoin columns](25-columns.md) · Optional Table storage
- [26  Table segments and shared boundaries](26-shapes.md) · Internal Table index
- [27  Historical values and locking scripts](27-historical.md) · Optional fields and legacy comparison

## Custom fields and search

- [28  Custom field definitions and results](28-custom.md) · Optional Table storage
- [29  What one custom field costs](29-custom-cost.md) · Measured experiment
- [30  Child rows and their indexes](30-child.md) · Optional Table storage
- [31  User-created Table indexes](31-secondary.md) · Optional search index
- [32  Table search shards and catalogues](32-search-pages.md) · Internal Table index
- [33  Calculation checkpoints](33-checkpoints.md) · Recovery storage
- [34  Live and rolling coverage](34-live.md) · Retention policy

## Proposed UTXO Set

- [35  UTXO Set](35-utxo.md) · Proposal only
- [36  Coin records and optional data](36-utxo-storage.md) · Proposal only
- [37  Undo and Live](37-undo.md) · Proposal only
- [38  Block 170, forward and backward](38-undo-example.md) · Worked proposal
- [39  Starting from a snapshot](39-snapshot.md) · Open decision

## Retention and release boundaries

- [40  What survives removal?](40-lifecycle.md) · Architecture
- [41  Older cache maps](41-cache.md) · Compatibility storage
- [42  Progress, peers and profile records](42-support.md) · Supporting files
- [43  Which older indexes are still active?](43-legacy.md) · Release boundary

## Other sources and saved views

- [44  Mounted Bitcoin Core file index](44-mounted.md) · Optional local source
- [45  Gateway archive by block hash](45-archive.md) · Optional local source
- [46  Local source and visit records](46-source-paths.md) · Conditional source paths
- [47  Workbooks and saved views](47-workbook.md) · Browser storage

## Evidence and decisions

- [48  Where the bytes went](48-size.md) · Measured profile
- [49  The cost of the four lookup stores](49-costs.md) · Measured profile
- [50  Two raw archive discrepancies](50-recovery.md) · Observed, cause open
- [51  Evidence and limits](51-methods.md) · Review method
- [52  Decisions for the next review](52-review.md) · Review agenda
