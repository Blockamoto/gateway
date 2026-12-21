# Migration test profiles

The production importer contains no old writer. To regenerate fixtures, export tag `v0.7.9` (commit `a9b1722aee6d150af96822da2329ae54bf178de0`) into a disposable directory. Copy only `writer_test.go` into its Go package root. Point the following variables at independent fixtures and an unused output directory.

| Variable | Input |
|---|---|
| GATEWAY_079_TEST_OUT | Fresh path for the generated profiles |
| GATEWAY_079_SAMPLE | Current checkout's `testdata/table-0-170.bin` |
| GATEWAY_079_HEADERS | Optional independently verified mainnet 80-byte header stream through at least 843701 |
| GATEWAY_079_REVEALS | Current checkout's `docs/bitmap-evidence/genesis-block.raw` alongside the `parcel-0-0` evidence directory |

Use the Go tools in GOPATH mode. Run `go test -count=1 -timeout 15m -run '^TestWrite079Profile$' .` in that exported directory, then set `GATEWAY_079_FIXTURES` to the output root and return to RC8. Run `go test -count=1 -timeout 20m -run '^TestTableImport' .`. The additional real-header tests need all six generated profiles. Browser checks use `node scripts/test-table-import.js <GatewayClient.exe> <profiles> <screenshots>` and `node scripts/test-table-import-wizard.js <GatewayTableMigrator.exe> <profiles> <screenshots>` with Chrome and Playwright in the test environment.

Keep generated files outside the source tree, the Windows package and all personal data directories. No old writer, test profile, signed receipt key or chain data is needed by users of the new converter.
