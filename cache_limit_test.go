package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestCacheLimitPreservesSelectedFork(t *testing.T) {
	for _, tc := range []struct {
		name  string
		capMB int64
		evict bool
	}{{"bounded", 1, true}, {"unlimited", 0, false}, {"large", 1 << 43, false}} {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex(), knowledgeClosing: true, settings: appSettings{CacheBlocks: true, StorageCapMB: tc.capMB}}
			raw := filepath.Join(a.dataDir, "blocks", "raw")
			if err := os.MkdirAll(raw, 0700); err != nil {
				t.Fatal(err)
			}
			for i, prefix := range []string{"older", "selected"} {
				path := filepath.Join(raw, prefix+".block")
				if err := os.WriteFile(path, make([]byte, 600<<10), 0600); err != nil {
					t.Fatal(err)
				}
				stamp := time.Unix(100000+int64(i)*60, 0)
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
				indexBlockIntoPolicy(&a.cacheIndex, blockView{Height: 7, Hash: indexDigest(prefix)}, prefix, false)
			}
			a.enforceCacheLimit()
			check := func(a *app) {
				t.Helper()
				if got := a.cacheIndex.Heights["7"]; got != indexDigest("selected") {
					t.Errorf("selected block missing from height 7: %q", got)
				}
				for _, prefix := range []string{"older", "selected"} {
					want := prefix == "selected" || !tc.evict
					_, found := a.cacheIndex.Blocks[indexDigest(prefix)]
					_, err := os.Stat(filepath.Join(raw, prefix+".block"))
					if found != want || want && err != nil || !want && !os.IsNotExist(err) {
						t.Errorf("%s: indexed=%v stat=%v want present=%v", prefix, found, err, want)
					}
				}
			}
			check(a)
			if err := a.saveCacheIndex(); err != nil {
				t.Fatal(err)
			}
			reopened := &app{dataDir: a.dataDir, knowledgeClosing: true}
			reopened.loadCacheIndex()
			check(reopened)
		})
	}
}

func cacheUsageFixture(t testing.TB) (*app, int64) {
	t.Helper()
	a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex()}
	var total int64
	for _, part := range []struct{ dir, ext string }{{"raw", ".block"}, {"hex", ".hex"}, {"json", ".json"}} {
		dir := filepath.Join(a.dataDir, "blocks", part.dir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 100; i++ {
			hash := indexDigest(i)
			prefix := strconv.Itoa(i) + "-" + hash
			if part.dir == "raw" {
				indexBlockIntoPolicy(&a.cacheIndex, blockView{Height: int64(i), Hash: hash}, prefix, false)
			}
			data := []byte(prefix + part.ext)
			if err := os.WriteFile(filepath.Join(dir, prefix+part.ext), data, 0600); err != nil {
				t.Fatal(err)
			}
			total += int64(len(data))
		}
	}
	return a, total
}

func BenchmarkCacheStats(b *testing.B) {
	a, total := cacheUsageFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if size, count := a.cacheStats(); size != total || count != 100 {
			b.Fatal(size, count, total)
		}
	}
}

func TestCacheStatsReflectsCurrentFiles(t *testing.T) {
	a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex()}
	check := func(want int64) {
		t.Helper()
		if size, count := a.cacheStats(); size != want || count != 0 {
			t.Fatalf("unindexed bytes %d, expected %d, indexed blocks %d", size, want, count)
		}
	}
	check(0)
	dir := filepath.Join(a.dataDir, "blocks", "raw", "nested")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "example.block")
	for _, data := range []string{"temporary", "short", ""} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		check(int64(len(data)))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestCacheLimitPreservesNonFileCompanion(t *testing.T) {
	a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex(), knowledgeClosing: true, settings: appSettings{CacheBlocks: true, StorageCapMB: 1}}
	root := filepath.Join(a.dataDir, "blocks")
	sidecar := filepath.Join(root, "json", "old.json")
	raw := filepath.Join(root, "raw", "old.block")
	for _, dir := range []string{sidecar, filepath.Dir(raw)} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(raw, make([]byte, 2<<20), 0600); err != nil {
		t.Fatal(err)
	}
	a.enforceCacheLimit()
	if _, err := os.Stat(raw); !os.IsNotExist(err) {
		t.Fatal("expected raw block eviction", err)
	}
	if info, err := os.Stat(sidecar); err != nil || !info.IsDir() {
		t.Fatal("eviction removed an unrelated directory", err)
	}
}
