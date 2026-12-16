package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSheetCatalogBoundedPages(t *testing.T) {
	root := t.TempDir()
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers.bin")}
	if err := os.WriteFile(a.headersPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	rows := rawCoverageMetadataFixture(t, a, []heightInterval{{0, 0}, {31, 32}, {4095, 4097}})
	local := &sheetLocal{root: root, segmentSizes: map[uint32]int64{}}
	for _, i := range []int{3, 4, 1, 2, 0, 5} {
		row := rows[i]
		hash, err := displayHashRaw(row.Hash)
		if err != nil {
			t.Fatal(err)
		}
		hdr, body := local.rawAt(row.Height, hash, nil, true)
		if body == nil || body.Length != 81 || body.Count != 1 || hash256(hdr) != hash || len(local.catalog) > 4096 {
			t.Fatalf("height %d: body=%v read=%d", row.Height, body, len(local.catalog))
		}
		hash[0] ^= 1
		if _, body = local.rawAt(row.Height, hash, nil, false); body != nil {
			t.Fatal("stale hash accepted")
		}
	}
	// A torn final record must not hide the preceding complete one.
	if err := os.Truncate(rawBodyCatalogHeightPath(root, 4097), 2*rawSegmentMapBytes-1); err != nil {
		t.Fatal(err)
	}
	local = &sheetLocal{root: root, segmentSizes: map[uint32]int64{}}
	for _, row := range []rawSegmentInventoryRow{rows[5], rows[4]} {
		hash, _ := displayHashRaw(row.Hash)
		_, body := local.rawAt(row.Height, hash, nil, false)
		if (body != nil) != (row.Height == 4096) {
			t.Fatal(row.Height, body)
		}
	}
	// A full metadata sort retains bulk reads, scoped to the requested range.
	file, err := os.Open(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	v := blockHashLookup{a: a, headers: file, headerCount: 4098, count: 4098}
	q := sheetBlocksQuery{from: 31, to: 4095, tableSelection: tableSelection{sort: "length"}}
	got, err := local.selectHeights(context.Background(), v, q)
	if err != nil || len(got) != 4065 || got[0] != 31 || got[1] != 32 || got[2] != 4095 || local.scanEnd != 0 || len(local.catalog) != 4065*rawSegmentMapBytes {
		t.Fatal(err, len(got), len(local.catalog))
	}
}
