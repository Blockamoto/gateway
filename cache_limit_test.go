package main

import (
	"os"
	"path/filepath"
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
