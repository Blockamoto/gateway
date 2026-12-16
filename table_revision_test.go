package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTableRevisionPassiveChanges(t *testing.T) {
	a := runTestApp(t)
	builds := 0
	a.indexStatusPoll.build = func() indexStatusView { builds++; return indexStatusView{} }
	revision := a.indexStatusSnapshot().TableRevision
	read := func() string {
		p, err := a.indexProgressStatus(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return p.TableRevision
	}
	if revision == "" || read() != revision {
		t.Fatal("unstable Table revision")
	}
	changed := func(label string) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for {
			next := read()
			if next != revision {
				revision = next
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("missed", label)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	dir := filepath.Join(a.dataDir, timelineNamespace, tableFieldDirectory)
	paths := []string{
		filepath.Join(dir, bitcoinFieldFile),
		filepath.Join(dir, tableBlockHashFile),
		filepath.Join(dir, tableSegmentDirectory, "range.head"),
		filepath.Join(dir, tableSegmentDirectory, "data", "ab", "segment.bin"),
		filepath.Join(dir, tableLiveDirectory, "live.head"),
		filepath.Join(dir, tableLiveDirectory, "data", "e", "live.bin"),
		filepath.Join(rawSegmentDir(a.dataDir), "blk00000000.dat"),
		filepath.Join(a.dataDir, "blocks", "raw", "cached.block"),
	}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
		changed("commit " + p)
		if err := os.WriteFile(p, []byte("xyz"), 0600); err != nil {
			t.Fatal(err)
		}
		changed("same-size replacement " + p)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		changed("delete " + p)
	}
	raw, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err = os.WriteFile(a.headersPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	changed("header reorg")
	if builds != 1 {
		t.Fatal("poll rebuilt history", builds)
	}
	if read() != revision {
		t.Fatal("read-only poll advanced revision")
	}
}
