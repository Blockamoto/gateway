package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheLimitLockedBlockKeepsCompanions(t *testing.T) {
	a := &app{dataDir: t.TempDir(), cacheIndex: newCacheIndex(), knowledgeClosing: true, settings: appSettings{CacheBlocks: true, StorageCapMB: 1}}
	root := filepath.Join(a.dataDir, "blocks")
	old := filepath.Join(root, "raw", "old.block")
	newer := filepath.Join(root, "raw", "newer.block")
	metadata := filepath.Join(root, "json", "old.json")
	for path, size := range map[string]int{old: 600 << 10, newer: 600 << 10, metadata: 32 << 10} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
	}
	stamp := time.Unix(1600000000, 0)
	if err := os.Chtimes(old, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	// Windows opens this handle without FILE_SHARE_DELETE.
	f, err := os.Open(old)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	a.enforceCacheLimit()
	for _, path := range []string{old, metadata} {
		if _, err := os.Stat(path); err != nil {
			t.Error("locked block or its metadata lost", err)
		}
	}
	if _, err := os.Stat(newer); !os.IsNotExist(err) {
		t.Error("expected eviction to continue to next block", err)
	}
	if size, _ := a.cacheStats(); size != 632<<10 {
		t.Errorf("remaining usage %d, want 632 KiB", size)
	}
}
