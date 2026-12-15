# Table offline smoke tests

Run this from the root of a clean Table checkout on a Linux development machine or a cloud worker with Python 3, Node.js and Go already on PATH. A practical toolchain is Python 3.12, Node.js 22 and Go 1.27. Use a writable temporary directory and Go build cache.

```sh
python3 scripts/test-table-offline.py
```

Run the [connected Timeline checks](TABLE-TIMELINE.md#run-the-connected-checks) with real Bitcoin peers for release testing. The tests here cover deterministic recovery and errors, including a simulated Bitcoin peer on loopback. They exclude the public network test.

The runner uses standard libraries. It sets `GO111MODULE=off`, `CGO_ENABLED=0` and `GOTOOLCHAIN=local`, disables Go module downloads and ignores inherited Gateway settings. It runs without a browser, an npm install, an explorer process, a user profile, a Bitcoin node or an external network connection. Go HTTP tests use in-process handlers and temporary data directories.

A successful run exits with code 0 and prints the tested totals. The state tests use a temporary folder, populated with verified copies of the first 171 public mainnet blocks. This includes the first spend in block 170, the source output in block 9 and the five 0.7.9 reference checkpoints. An unexpected Go skip or an empty Go selection fails the run.

The block total check reads the same public sample, independently decodes every output and compares per-transaction, per-block and cumulative values. It also exercises copied JavaScript functions, missing blocks, changed links, optional start heights, dependency fingerprints and exact integers. Run it separately with `node scripts/test-table-block-totals.js`.

For Linux installers and portable archives, the universal Mac app and Mac installers, see [Table desktop previews](TABLE-DESKTOP.md).

## Build the Windows test ZIP

Use a clean checkout in a neutral directory outside personal home folders and GOPATH. Gateway’s Go imports embed the checkout path in the executable even with `-trimpath`. The packager applies the [release path checks](../BUILDING.md). On a cloud worker use a fresh directory under `/tmp` if the checkout is in a home directory. For a byte comparison, keep the toolchain, source path, line endings and archive name identical. Choose a new output directory on subsequent runs. This command only creates a local artifact.

```sh
python3 scripts/build-table-windows.py --connected --archive build/Gateway-Table-Connected.zip
```

The script cross-compiles Windows x64, packages the executable with a portable marker, editable examples, guides and 171 blocks, then checks the archive against its inputs. Extract the **whole ZIP** to a new directory on the Windows test machine. Leave the marker and data folder beside the executable. [Try the block 9 spend](TABLE-INDEXING.md).

The connected package starts Bitcoin peers and header sync on launch. Serving, LAN discovery, automatic block caching and Bitcoin Core remain off. Omit `--connected` only for an isolated recovery package. The network mode is part of verification. Pass the same flag to `package-table-preview.py --verify` that you used to create the archive.

The public fixture in `testdata/table-0-170.bin` is a 38,530-byte sequence of Bitcoin mainnet records. Each record contains network magic, little-endian body size and the unmodified public block. It was assembled from the hash-named test fixtures in height order. [The sample reader](../scripts/table_sample.py) checks a pinned SHA-256, framing, header links, proof of work, parsed bodies and the pinned terminal block. It contains no Gateway profile. To inspect the records separately, run `python3 scripts/table_sample.py build/inspect-sample` into a new directory.

## Coverage

- [Field library](TABLE-INDEX-FIELDS.md) selection, dependencies, conflicts, capacity, address decoding, outpoints, issuance, transaction totals and witness scripts. For the connected browser path, use the [Timeline test setup](TABLE-TIMELINE.md#run-the-connected-checks) with `--library --width 1360` and `--library --width 320` in separate runs. The test uses its own data directory.

- Field formulas, original positions, byte offsets, witness data, frozen 0.7.9 block hash references and JSON/CSV export.
- Match and state recipes, including repeated instructions, public message and parcel examples, range allocation, spent outputs, rollback and scan pages.
- Header, body and field selection, sparse reads, restart without original block files, revisions, concurrent replacement, damage detection, additive backfill and resumable chunks.
- [Secondary indexes](TABLE-SECONDARY-INDEXES.md), including exact counts, missing values, repeated keys, page order, cancelled builds, damage, repair and Live expiry.
- Embedded Table assets and the worker security policy. Executing custom JavaScript inside a browser worker needs a separate browser run.

Keep the repository fixtures intact, including `experiment-b/fixtures/{0,1}.raw`, `testdata/table-header-reference-079.json`, `testdata/table-0-170.bin`, `docs/bitmap-evidence`, the example recipes and embedded assets. The runner does not fetch replacements.

## Extended checks

Run these separately from the repository root with `GO111MODULE=off` and `CGO_ENABLED=0` when the listed local files exist. The smoke runner deliberately excludes them even on a machine with those files.

| Go test | Additional read-only inputs |
| --- | --- |
| `TestBitcoinTableOriginalPositions` | `experiment-b/fixtures/908657.raw` |
| `TestBitcoinFieldsMainnetWitness`, `TestTableNativeWitness` | The same raw block and `GATEWAY_TABLE_TEST_HEADERS` through height 908657 |
| `TestSecondaryBitcoinSealedPage` | `GATEWAY_TABLE_TEST_HEADERS` through height 256 and a filesystem with change notifications |
| `TestTableSegmentsLongHeaders` | `GATEWAY_TABLE_TEST_HEADERS` through height 1029 |
| `TestTableBlockHashesCompetingHeader` | `GATEWAY_BENCH_HEADERS` through height 478559 |

Both header variables refer to a file of consecutive 80-byte mainnet headers beginning at Genesis. For example, with the file available locally, run

```sh
GO111MODULE=off CGO_ENABLED=0 GATEWAY_TABLE_TEST_HEADERS=/path/to/headers.bin \
  go test -count=1 -v -run '^TestTableSegmentsLongHeaders$' .
```

For the connected lookup and restart walkthrough, supply a Windows preview and a public header snapshot. The runner uses a temporary profile, opens the saved Bitcoin rows and the cumulative formula in a browser, compares the scan and index results, then withholds the source blocks before restarting. It includes a narrow browser layout. Two Live tracks replay blocks 168 through 170 with one and three blocks retained. The check verifies their distinct rows after a cold restart and confirms that a pointer from the previous revision has expired.

```sh
python scripts/test-table-track-connected.py --client /path/to/GatewayClient.exe --headers /path/to/headers.bin --secondary
```

The tab walkthrough starts with an empty index folder and the same public blocks. It defines automatic and manual indexes, rejects a changed recipe, checks that an import never starts a job, and verifies both a field and a history-dependent formula after a connected restart. It also searches a field with a gap. Use separate disposable profiles for these tests.

```sh
node scripts/test-table-index-tabs-browser.js
python -B scripts/test-table-track-connected.py --client /path/to/GatewayClient.exe --headers /path/to/headers.bin --index-tabs --width 1360
python -B scripts/test-table-track-connected.py --client /path/to/GatewayClient.exe --headers /path/to/headers.bin --index-tabs --width 320
```

### Running fields and exports

The offline suite tests the checkpoint upload through the outer request limit, interruption and resume, receipt integrity, column settings, peer retry limits and progress estimates. For a compiled Windows check, use the following command with a recent public header snapshot. This test runs isolated restart and replay checks. It needs enough temporary space for the header data and results.

```shell
python -B scripts/test-table-field-stream-restart.py --client /path/to/GatewayClient.exe --headers /path/to/headers.bin --width 1360
```

The connected index-tab check downloads both JSON and CSV from the second page. It compares every match and the visible headings, repeats the search after reopening, and checks the gap warning on a separate partial source. The primary export driver `scripts/test-table-download-browser.js` also checks nested column ordering, hidden columns, snapshots and a cross-chunk range. Run that driver only on a disposable offline profile with headers 0–599 and complete blocks 0–170.

### Measuring a secondary lookup

For a reproducible timing check, run the following from the checkout with a trusted Windows client, a complete header file and access to Bitcoin peers.

```sh
python -B scripts/test-table-secondary-scale.py --client /path/to/GatewayClient.exe --headers /path/to/headers.bin --count 65536
```

Choose `--count 0` to exercise the entire supplied snapshot. A temporary client saves the selected range in parts of up to 512 blocks. The script compares exact nonce matches, the ten smallest and the ten largest values and their positions against the original 80-byte headers. It reports every timing and the median separately from the build cost. Include the first timing in reports. The first lookup may trigger a source recheck, especially after creating an index. There is no timing threshold. A lookup in one small saved range may take as long as a scan. Header times do not estimate a search across all Bitcoin outputs.

Other live browser tests need a running preview and Playwright with a compatible browser. Some existing drivers assume a local Codex installation and Microsoft Edge. The Windows portable executable, tray and updater checks need a Windows host. Legacy replay and full-chain comparisons require their own archives or release checkout. This smoke test makes no full-chain parity claim.
