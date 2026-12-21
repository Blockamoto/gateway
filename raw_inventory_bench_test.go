package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Read-only timing of the actual 512-row remap primitive. No registration
// with the process coverage cache, summary writer, or network. The archive
// and checked header prefix must already cover the specified historical span.
func TestPerfRawInventory(t *testing.T) {
	if os.Getenv("GATEWAY_PERF_REMAP") != "1" {
		t.Skip("opt in with a checked historical sample")
	}
	dir, header := os.Getenv("GATEWAY_PERF_SEGMENTS"), os.Getenv("GATEWAY_QA_HEADER_FILE")
	root := filepath.Clean(filepath.Join(dir, "..", "..", ".."))
	if !filepath.IsAbs(dir) || !filepath.IsAbs(header) || rawSegmentDir(root) != filepath.Clean(dir) {
		t.Fatal("expected explicit QA archive and headers")
	}
	const first, last = 802816, 811007
	m := &rawCoverageState{root: root, headers: header, d: rawCoverageDocument{Cursor: first, AnchorHeight: last}}
	ctx := context.Background()
	begin := time.Now()
	for m.d.Cursor <= last {
		prior := m.d.Cursor
		if e := m.scanRawPageLocked(ctx); e != nil {
			t.Fatal(e)
		}
		if m.d.Cursor != prior+512 {
			t.Fatal("page failed to advance", m.d.Cursor)
		}
	}
	elapsed := time.Since(begin)
	if len(m.d.Ranges) != 1 || m.d.Ranges[0].From != first || m.d.Ranges[0].To != last || rawCoverageCount(m.d.Ranges) != last-first+1 {
		t.Fatal(m.d.Ranges)
	}
	t.Logf("remap %d spans=1 elapsed_ms=%.3f", last-first+1, elapsed.Seconds()*1000)
}
