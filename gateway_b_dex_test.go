package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func dexTestStore(t *testing.T, root, name, rev string) *bTrackStore {
	t.Helper()
	s, err := openBTrackStore(root, name, indexDigest(rev))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func dexTestPayload(t *testing.T, s *bTrackStore, height int64, hash string, rows ...bTrackRow) string {
	t.Helper()
	result := bTrackResult{Height: height, Hash: hash, Index: s.trackID, Revision: s.revision, Kind: "alchemy", Schema: map[string]string{"value": "scalar"}, Rows: rows}
	for _, r := range rows {
		if string(r.Fields["group"]) == `"interval"` {
			result.Checkpoint = &bTrackCheckpoint{Values: map[string]uint64{"period": 1234567890}}
		}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func dexTestRow(name, level, value string, tx int) bTrackRow {
	fields := map[string]json.RawMessage{"value": []byte(value), "group": []byte(`"` + level + `"`), "bottle": []byte(`"` + name + `"`)}
	if level == "interval" {
		fields["from_height"] = []byte("32")
		return bTrackRow{Fields: fields}
	}
	return bTrackRow{Tx: &tx, Fields: fields}
}

func dexTestFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBTrackDEXOverlappingFieldsRangesAndRemoval(t *testing.T) {
	root := t.TempDir()
	hash := indexDigest("block 37")
	a, b, c := dexTestStore(t, root, "wide", "one"), dexTestStore(t, root, "sparse", "one"), dexTestStore(t, root, "wide", "two")
	common := `"unique-large-field-contents"`
	left := dexTestPayload(t, a, 37, hash, dexTestRow("row", "tx", "601", 2), dexTestRow("row", "tx", common, 9), dexTestRow("period", "interval", "1234567890", 0))
	right := dexTestPayload(t, b, 37, hash, dexTestRow("renamed", "tx", common, 9), dexTestRow("running", "interval", "1234567890", 0))
	bStoreTestPublish(t, a, 37, hash, left)
	block, period := a.dexPool(false), a.dexPool(true)
	bp, rp := block.groupPath(32, ".pack"), period.groupPath(32, ".pack")
	beforeBlocks, beforeRanges := dexTestFile(t, bp), dexTestFile(t, rp)
	ranges, err := bOpenColumns(beforeRanges)
	if err != nil || len(ranges) != 1 || ranges[0].count != 1 || ranges[0].kind != bColUint {
		t.Fatal("expected one shared range value", err)
	}
	total, err := ranges[0].value(0, 64)
	if err != nil || string(total) != "1234567890" || !bytes.Contains(beforeBlocks, []byte(common)) || bytes.Contains(beforeBlocks, ranges[0].data) {
		t.Fatal("wrong DEX or duplicate state value")
	}
	bStoreTestPublish(t, b, 37, hash, right)
	newer := dexTestPayload(t, c, 37, hash, dexTestRow("new", "tx", common, 9))
	bStoreTestPublish(t, c, 37, hash, newer)
	if !bytes.Equal(beforeBlocks, dexTestFile(t, bp)) || !bytes.Equal(beforeRanges, dexTestFile(t, rp)) {
		t.Fatal("identical fields were republished")
	}
	bStoreTestRead(t, a, 37, hash, left)
	bStoreTestRead(t, b, 37, hash, right)
	// Removing the producer's private files must not break any other owner.
	for _, ext := range []string{".index", ".pack"} {
		if err := os.Remove(a.groupPath(32, ext)); err != nil {
			t.Fatal(err)
		}
	}
	bStoreTestRead(t, dexTestStore(t, root, "sparse", "one"), 37, hash, right)
	bStoreTestRead(t, c, 37, hash, newer)
	if _, _, ok, err := a.Read(context.Background(), 37, hash); err != nil || ok {
		t.Fatal("shared bytes manufactured coverage", err)
	}
	if _, err := os.Stat(filepath.Join(root, "blocks")); !os.IsNotExist(err) {
		t.Fatal("raw store touched")
	}
	fork := indexDigest("reorg")
	replacement := dexTestPayload(t, c, 37, fork, dexTestRow("new", "tx", common, 9))
	bStoreTestPublish(t, c, 37, fork, replacement)
	bStoreTestRead(t, b, 37, hash, right)
	bStoreTestRead(t, c, 37, fork, replacement)
	if bytes.Count(dexTestFile(t, bp), []byte(common)) != 2 {
		t.Fatal("fork identity lost")
	}
}

func TestBTrackDEXSharedRepairAndNeighbours(t *testing.T) {
	root := t.TempDir()
	a, b := dexTestStore(t, root, "a", "one"), dexTestStore(t, root, "b", "two")
	x, y := indexDigest(0), indexDigest(1)
	row := dexTestRow("script", "tx", `"ff00ff00ff"`, 0)
	one, two, next := dexTestPayload(t, a, 0, x, row), dexTestPayload(t, b, 0, x, row), dexTestPayload(t, b, 1, y, row)
	unit := bStoreTestPublish(t, a, 0, x, one)
	bStoreTestPublish(t, b, 0, x, two)
	bStoreTestPublish(t, b, 1, y, next)
	pool := a.dexPool(false)
	path := pool.groupPath(0, ".pack")
	before := dexTestFile(t, path)
	damaged := bytes.Clone(before)
	damaged[6] ^= 1
	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, s := range []*bTrackStore{a, b} {
		if _, _, found, err := s.Read(ctx, 0, x); !found || err == nil {
			t.Fatal("shared corruption not detected")
		}
	}
	bStoreTestRead(t, b, 1, y, next)
	if err := a.Repair(ctx, 0, x, unit, json.RawMessage(one), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, dexTestFile(t, path)) {
		t.Fatal("restored a different physical extent")
	}
	bStoreTestRead(t, a, 0, x, one)
	bStoreTestRead(t, b, 0, x, two)
	bStoreTestRead(t, b, 1, y, next)
}

func TestBTrackDEXConcurrentLargeValues(t *testing.T) {
	root := t.TempDir()
	hash := indexDigest("same")
	large := `"` + strings.Repeat("01ab", 1<<16) + `"`
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b", "c", "d"} {
		s := dexTestStore(t, root, id, "one")
		value := dexTestPayload(t, s, 0, hash, dexTestRow(id, "tx", large, 8))
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Publish(context.Background(), 0, hash, json.RawMessage(value), bStoreTestGuard); err != nil {
				t.Error(err)
				return
			}
			raw, _, found, err := s.Read(context.Background(), 0, hash)
			if err != nil || !found || string(raw) != value {
				t.Error("large value failed to reopen", err)
			}
		}()
	}
	wg.Wait()
	pool := dexTestStore(t, root, "a", "one").dexPool(false)
	if got := len(dexTestFile(t, pool.groupPath(0, ".pack"))); got != (len(large)-2)/2+4+9+4 {
		t.Fatal("unexpected shared data size", got)
	}
}

func TestBTrackDEXLegacyAndSharedInOnePack(t *testing.T) {
	root := t.TempDir()
	s := dexTestStore(t, root, "mixed", "v1")
	oldHash, newHash := indexDigest("genesis"), indexDigest("one")
	legacy := dexTestPayload(t, s, 0, oldHash, dexTestRow("legacy", "tx", "7", 0))
	p, _, err := s.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.commitIndex(p); err != nil {
		t.Fatal(err)
	}
	if err = s.writeSlot(context.Background(), 0, 0, []byte(legacy), true); err != nil {
		t.Fatal(err)
	}
	p.End = int64(len(legacy))
	p.Slots[0] = &bTrackPackSlot{BlockHash: oldHash, Unit: recipeStoreHash([]byte(legacy)), Length: p.End}
	if err = s.commitIndex(p); err != nil {
		t.Fatal(err)
	}
	newer := dexTestPayload(t, s, 1, newHash, dexTestRow("updated", "tx", "9", 0))
	bStoreTestPublish(t, s, 1, newHash, newer)
	s = dexTestStore(t, root, "mixed", "v1")
	bStoreTestRead(t, s, 0, oldHash, legacy)
	bStoreTestRead(t, s, 1, newHash, newer)
	p, _, err = s.readIndex(0)
	if err != nil || p.Slots[0].Receipt != "" || p.Slots[1].Receipt == "" {
		t.Fatalf("unexpected mixed pack: %v %v", p, err)
	}
}
