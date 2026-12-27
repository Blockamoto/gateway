# Gateway 0.8.0 RC10 · Engine 5.1

**Seven tracks, four questions.** Each track has its own controls. Saving lookups leaves the Bitcoin block bytes in their original order.

| Question | Timeline tracks | What is stored |
| --- | --- | --- |
| Which block belongs at a height? | Block Headers | One 80-byte header per height. Its position and hash are derived. |
| Where can I read the block? | Raw Blocks | Original payloads, location by height, fallback by hash and a rebuildable coverage summary. |
| How can I follow a transaction? | Transaction Locators, Input Locators, Output Locators, TXO Spender Index | Three-byte starts, child boundaries and exact searches by transaction ID and previous output. |
| Which outputs are still unspent at a given checkpoint? | UTXO Set | Live outpoints, creation coordinates, optional amounts and locking scripts, and up to 288 reversible changes. |

## Engine 5

The [shared engine](RC10-ENGINE.md) sends ordered rows to compatible Table columns, all four lookups and the UTXO Set. Raw Blocks retains the original payload separately. The state track starts idle. Its default review selects amounts and leaves scripts off. It can be the only armed track.

## Inherited storage formats

- **Raw Blocks.** A new directory file uses 100 bytes per entry, down from 128. The two ways to find a block still work independently. An interrupted save can reuse a verified complete frame. Recovery checks the target, original bytes, pruning status and frame boundary before it publishes a location.
- **Locators.** Each saved group omits the repeated block hash. Transaction groups also omit a duplicate count. A read restores those bytes from the selected header and the transaction count, then checks the original logical record. Each track keeps its own ranges, checksums and Live window.
- **TXO Spender Index.** Within each page, adjacent outpoints can share their previous transaction ID. Every output number and spending input remains exact. An incomplete history still reports a missing spend as unknown.
- **Custom fields.** An ordered output calculation can keep one identity per block and one row end per transaction. If the calculation includes transaction IDs, each takes 32 bytes alongside its row end. Gateway uses these formats only when the original worker result can be reconstructed byte for byte. Other shapes retain explicit row identities.
- **Fresh setup.** With no earlier cache or inventory, startup and shutdown skip the empty cache file.

## Earlier Storage 4 measurements

| Test data | Earlier | Storage 4 |
| --- | ---: | ---: |
| Two block directories and four lookup stores in an early-block sample | 92,260,965 B | 71,802,557 B |
| Spender keys for 4,219,675 inputs, blocks 980,000–980,511 | 168,787,000 B | 127,132,936 B |
| Transaction keys for the same 512 blocks | 81,657,864 B | 81,657,864 B |
| One doubled-amount calculation, block 434,499 | 492,562 B | 148,575 B |

The early sample saved **22.2%** across directories and lookup stores when re-encoded in a test folder. It excludes headers and the blocks themselves. All 205,695 directory rows, 411,336 lookup groups and 446,989 keys matched after decoding. The two later 512-block search figures exclude directories and manifests. Both key streams matched the earlier client. The calculation includes its additional integrity digest. These are separate samples. No chain-wide saving or speedup is implied.

## Using this build

Start with the [testing guide](RC10-GUIDE.md) and a separate folder. The **Offline sample** is the quickest first check. Use a copy for any test with earlier RC10 data. When this client opens a writable RC10 profile it marks the storage revision so an older RC10 client will refuse to write there. Keep the original profile, external index folder and client together. Copying a profile alone may preserve a setting that points to the original external index folder.

Existing RC10 files remain readable. Existing directory files keep their width. Newly written locator groups use the compact format, including during ordinary merges. Existing calculation files keep their format until replaced. There is no bulk rewrite, automatic historical repair or 0.7 migration. The new UTXO Set starts empty. It can resume its own checkpoint.

See [storage architecture](RC10-ARCHITECTURE.md) for the byte layout and remaining decisions.
