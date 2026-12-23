# How Gateway finds a field

[Gateway RC10 review](README.md) · 01 of 52 · Architecture · **Architecture**

Start with the question you want Gateway to answer. Knowing **which output** you mean, knowing **where its bytes are** and keeping **the amount itself** require different information.

## The six current Timeline tracks

| Track | What stays on disk | What it answers |
| --- | --- | --- |
| Block Headers | One 80-byte header per height | Which block is on this chain? |
| Raw Blocks | Original bytes and two directories | Can I read the full block locally? |
| Transaction Locators | Transaction starts and a transaction ID search | Where is this transaction? |
| Input Locators | Input starts grouped by transaction | Where is input number i? |
| Output Locators | Output starts grouped by transaction | Where is output number j? |
| TXO Spender Index | Previous output mapped to a spending input | Which recorded input spends it? |

## What sits beside the tracks

**Table** can keep selected Bitcoin data, custom results and optional indexes for searching those results. It has its own storage rules. A Timeline locator does not automatically create a Table column.

**UTXO Set** would answer one further question. Is this eligible output still unspent at a particular checked block? The proposed seventh row would appear by default and wait for the user to start it.

## The design principle

Keep Bitcoin’s bytes in their original order. Save a position at a useful boundary, derive nearby fields and retain values separately when a user needs offline access or repeated scans. Every saved copy needs an identified reader and an independent reason to exist.

## Review point

The first review decision is which answers must remain available after the source block is discarded. That determines which values need storage of their own.

## Evidence

Gateway RC10 · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md) · [locator_work.go](../../locator_work.go) · [timeline_storage.go](../../timeline_storage.go)

## Related reading

[02  One output, three ways to find it](02-example.md) · [03  Files, folders and ownership](03-folders.md) · [52  Decisions for the next review](52-review.md)
