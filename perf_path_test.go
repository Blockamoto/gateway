package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestPerfOfflineRepresentativePath(t *testing.T) {
	if os.Getenv("GATEWAY_OFFLINE_PERF") != "1" {
		t.Skip("opt-in offline raw ingestion measurement")
	}
	ctx := context.Background()
	type entry struct {
		target blockTarget
		raw    []byte
	}
	var entries []entry
	var size int
	load := func(height int64, pat string) {
		files, _ := filepath.Glob(filepath.Join("docs", "bitmap-evidence", pat))
		if len(files) != 1 {
			t.Fatal(pat)
		}
		raw, e := os.ReadFile(files[0])
		if e != nil {
			t.Fatal(e)
		}
		hash := hash256(raw[:80])
		text := reverseHex(hash[:])
		if height != 792435 && filepath.Base(files[0]) != fmt.Sprintf("%d-%s.raw", height, text) {
			t.Fatal("unexpected fixture")
		}
		if height == 792435 && text != "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c" {
			t.Fatal("unexpected first block")
		}
		entries = append(entries, entry{blockTarget{Height: height, HashDisplay: text, HashRaw: hash, ExpectedHeader: raw[:80], LocalHeader: true}, raw})
		size += len(raw)
	}
	load(792435, "genesis-block.raw")
	for _, h := range []int64{792436, 792437, 792438, 835660, 835664, 835677, 835678, 835690, 835702, 837271, 841922, 843701} {
		load(h, filepath.Join("*", strconv.FormatInt(h, 10)+"-*.raw"))
	}
	a := independentTestApp(t)
	root := a.dataDir
	if err := os.MkdirAll(rawSegmentDir(root), 0700); err != nil {
		t.Fatal(err)
	}
	for _, item := range entries {
		var data []byte
		for i := 0; i < 3157; i++ {
			fake := fmt.Sprintf("%062x%s", i+1, item.target.HashDisplay[62:])
			b, e := encodeRawBodyCatalog(int64(i), fake, &indexedRawBody{Segment: &rawSegmentLocation{}, Bytes: 1024, SHA256: fake}, 2)
			if e != nil {
				t.Fatal(e)
			}
			data = append(data, b...)
		}
		if e := os.WriteFile(rawBodyCatalogHashPath(root, item.target.HashDisplay), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e := builtinSourceRetentionRecipe(recipeBlockBodySource); e != nil {
		t.Fatal(e)
	}
	var lookup, parse, retain time.Duration
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	for _, item := range entries {
		h := item.target.Height
		at := time.Now()
		if _, _, err := a.rawWindowLocal(ctx, item.target); !errors.Is(err, errTableMissing) {
			t.Fatalf("miss at %d: %v", h, err)
		}
		pre := time.Now()
		v, e := parseBlockWithDetails(item.target, item.raw, "offline test", false, false)
		if e != nil || !v.Verification.HeaderChainMatch || !integrityVerified(v) {
			t.Fatal(h, e)
		}
		got := time.Now()
		if _, e = retainVerifiedRawBlock(ctx, root, v, ctx.Err); e != nil {
			t.Fatal(h, e)
		}
		end := time.Now()
		lookup += pre.Sub(at)
		parse += got.Sub(pre)
		retain += end.Sub(got)
	}
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	for _, item := range entries {
		r, e := rawSegmentReceiptAt(ctx, root, item.target)
		if e != nil || r == nil {
			t.Fatal(e)
		}
		raw, v, e := readRawSegment(root, item.target, r)
		if e != nil || !bytes.Equal(raw, item.raw) || !integrityVerified(v) {
			t.Fatal(item.target.Height, e)
		}
	}
	t.Logf("verified %d blocks %d bytes | preflight_ms %.2f parse_ms %.2f retain_ms %.2f total_ms %.2f blocks_per_sec %.3f allocated_MB %.2f", len(entries), size, lookup.Seconds()*1000, parse.Seconds()*1000, retain.Seconds()*1000, elapsed.Seconds()*1000, float64(len(entries))/elapsed.Seconds(), float64(after.TotalAlloc-before.TotalAlloc)/1e6)
}
