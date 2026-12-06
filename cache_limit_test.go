package main

import (
	"encoding/json"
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

func TestCacheRebuildSeparatesBodiesFromMetadata(t *testing.T) {
	for _, graph := range []bool{false, true} {
		t.Run("graph="+strconv.FormatBool(graph), func(t *testing.T) {
			a := &app{dataDir: t.TempDir(), settings: appSettings{GraphIndex: graph}, knowledgeClosing: true}
			root := filepath.Join(a.dataDir, "blocks")
			for _, dir := range []string{"json", "raw", "raw/directory.block"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, prefix := range []string{"body", "directory", "orphan"} {
				v := blockView{Height: 8, Hash: indexDigest(prefix), CacheVisibility: "private",
					Transactions: []transactionView{{TxID: indexDigest("tx-" + prefix)}}}
				b, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "json", prefix+".json"), b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "raw", "body.block"), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(a.cacheIndexPath(), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
			check := func(idx cacheIndex, wantKnowledge bool) {
				t.Helper()
				if len(idx.Blocks) != 1 || !idx.Blocks[indexDigest("body")].Private || idx.Heights["8"] != indexDigest("body") {
					t.Errorf("rebuilt %d bodies, selected %q", len(idx.Blocks), idx.Heights["8"])
				}
				tx := indexDigest("tx-orphan")
				if _, found := idx.Tx[tx]; found != wantKnowledge || idx.PrivateTx[tx] != wantKnowledge {
					t.Errorf("orphan knowledge present=%v private=%v, want %v", found, idx.PrivateTx[tx], wantKnowledge)
				}
			}
			// Exercise both metadata policies independently of the current release gates.
			check(a.scanCacheIndex(graph), graph)
			a.loadCacheIndex()
			check(a.cacheIndex, a.legacyKnowledgeEnabled())
			if err := a.saveCacheIndex(); err != nil {
				t.Fatal(err)
			}
			a.cacheIndex = newCacheIndex()
			a.loadCacheIndex()
			check(a.cacheIndex, a.legacyKnowledgeEnabled())
		})
	}
}

func TestCacheLoadReconcilesMissingBodies(t *testing.T) {
	a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex(), knowledgeClosing: true, settings: appSettings{ShareCache: true}}
	dir := filepath.Join(a.dataDir, "blocks", "raw")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"orphan", "retained", "directory"} {
		v := blockView{Height: 6, Hash: indexDigest(prefix), Transactions: []transactionView{{TxID: indexDigest("tx-" + prefix)}}}
		if prefix == "directory" {
			v.Height = 9
		}
		indexBlockInto(&a.cacheIndex, v, prefix)
		if err := os.WriteFile(filepath.Join(dir, prefix+".block"), []byte("body"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.saveCacheIndex(); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"orphan", "directory"} {
		if err := os.Remove(filepath.Join(dir, prefix+".block")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "directory.block"), 0700); err != nil {
		t.Fatal(err)
	}
	a.loadCacheIndex()
	idx := a.cacheIndex
	if len(idx.Blocks) != 1 || a.publicCacheBlockCount() != 1 || idx.Heights["6"] != indexDigest("retained") || idx.Heights["9"] != "" {
		t.Errorf("stale bodies after restart: %d, heights %v", len(idx.Blocks), idx.Heights)
	}
	if len(idx.Tx) != 3 {
		t.Error("lost independent lookup knowledge")
	}
	if err := os.Remove(filepath.Join(dir, "retained.block")); err != nil {
		t.Fatal(err)
	}
	a.loadCacheIndex()
	if size, bodies := a.cacheStats(); size != 0 || bodies != 0 || len(a.cacheIndex.Heights) != 0 {
		t.Errorf("empty raw cache reported %d blocks and %d bytes", bodies, size)
	}
}

func TestCacheLoadPartialListingPreservesIndex(t *testing.T) {
	idx := newCacheIndex()
	indexBlockInto(&idx, blockView{Hash: indexDigest(7), Height: 7}, "retained")
	unavailable := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(unavailable, nil, 0600); err != nil {
		t.Fatal(err)
	}
	idx.reconcileBodies(unavailable)
	if len(idx.Blocks) != 1 {
		t.Fatal("a failed directory read was mistaken for an empty cache")
	}
	idx.reconcileBodies(filepath.Join(t.TempDir(), "absent"))
	if len(idx.Blocks) != 0 || len(idx.Heights) != 0 {
		t.Fatal("missing directory still advertised cached blocks")
	}
}

func BenchmarkCacheIndexReopen(b *testing.B) {
	a, _ := cacheUsageFixture(b)
	if err := a.saveCacheIndex(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.loadCacheIndex()
		if len(a.cacheIndex.Blocks) != 100 {
			b.Fatal("healthy cache lost blocks")
		}
	}
}

func TestCacheLoadMissingInventory(t *testing.T) {
	a := &app{dataDir: t.TempDir(), knowledgeClosing: true}
	root := filepath.Join(a.dataDir, "blocks")
	for _, sub := range []string{"raw", "json"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	v := blockView{Height: 7, Hash: indexDigest("present"), CacheVisibility: "private"}
	if err := atomicWriteJSON(filepath.Join(root, "json", "present.json"), v); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "raw", "present.block"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	load := func(raw string) cacheIndex {
		t.Helper()
		if err := os.WriteFile(a.cacheIndexPath(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		a.loadCacheIndex()
		return a.cacheIndex
	}
	for _, raw := range []string{"null", "{}", `{"schema":2}`, `{"schema":2,"blocks":null}`} {
		idx := load(raw)
		if !idx.Blocks[v.Hash].Private || idx.Heights["7"] != v.Hash {
			t.Errorf("%s hid a recoverable private block", raw)
		}
	}
	// Lookup data can outlive evicted bodies. A missing inventory must not
	// cause private transaction and spend records to disappear or become public.
	idx := load(`{"schema":2,"tx":{"tx":{"height":4}},"private_tx":{"tx":true},"spends":{"out":{"height":3}},"private_spends":{"out":true}}`)
	check := func(idx cacheIndex) {
		t.Helper()
		if !idx.Blocks[v.Hash].Private || idx.Heights["7"] != v.Hash || idx.Tx["tx"].Height != 4 || !idx.PrivateTx["tx"] || idx.Spends["out"].Height != 3 || !idx.PrivateSpends["out"] {
			t.Error("incomplete inventory recovery lost a body or private lookup")
		}
	}
	check(idx)
	if err := a.saveCacheIndex(); err != nil {
		t.Fatal(err)
	}
	a.loadCacheIndex()
	check(a.cacheIndex)
	idx = load(`{"schema":2,"blocks":null,"heights":null,"tx":{"tx":{"height":4}},"private_tx":{"tx":true},"spends":null}`)
	if idx.Tx["tx"].Height != 4 || !idx.PrivateTx["tx"] || idx.Spends == nil || !idx.Blocks[v.Hash].Private || idx.Heights["7"] != v.Hash {
		t.Error("null inventory maps discarded private transaction data")
	}
	// An explicitly empty inventory is authoritative, even with files on disk.
	idx = load(`{"schema":2,"blocks":{},"heights":{},"tx":{},"spends":{}}`)
	if len(idx.Blocks) != 0 || len(idx.Heights) != 0 || idx.PrivateSpends == nil || idx.PrivateTx == nil {
		t.Error("healthy empty cache changed on load")
	}
}
