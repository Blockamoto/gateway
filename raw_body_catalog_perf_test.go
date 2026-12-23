package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
)

// Use the same on-disk shard and CRC format as a live store. All hashes
// share a suffix, as expected for a single shard in a 256-shard catalog.
func catalogPerfTarget(n int) blockTarget {
	return blockTarget{Height: int64(n), HashDisplay: fmt.Sprintf("%062x5a", n)}
}

func catalogPerfRow(t testing.TB, slot int, key blockTarget) []byte {
	t.Helper()
	r := indexedRawBody{Bytes: 1024, SHA256: key.HashDisplay, Segment: &rawSegmentLocation{File: uint32(slot)}}
	b, err := encodeRawBodyCatalog(key.Height, key.HashDisplay, &r, 2)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func catalogPerfShard(t testing.TB, n int) (string, []byte) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(rawSegmentDir(root), 0700); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 0, n*rawSegmentMapBytes)
	for i := 0; i < n; i++ {
		b = append(b, catalogPerfRow(t, i, catalogPerfTarget(i))...)
	}
	return root, b
}

func TestRawCatalogReverseBatches(t *testing.T) {
	// Two full 64 KiB batches and five older rows plus an unpublished tail.
	const n = 2*((64<<10)/rawSegmentMapBytes) + 5
	root, data := catalogPerfShard(t, n)
	key := catalogPerfTarget(1)
	path := rawBodyCatalogHashPath(root, key.HashDisplay)
	save := func() {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(target blockTarget, slot int) {
		t.Helper()
		row, found, err := rawBodyCatalogRow(context.Background(), root, target)
		if err != nil || found != (slot >= 0) || found && row.Location.File != uint32(slot) {
			t.Fatalf("lookup %+v expected slot %d, got %+v found=%v err=%v", target, slot, row, found, err)
		}
	}
	data = append(data, catalogPerfRow(t, n, key)[:rawSegmentMapBytes-1]...)
	save()
	for _, i := range []int{0, 1, 4, 5, 516, 517, n - 1} {
		check(catalogPerfTarget(i), i)
	}
	check(catalogPerfTarget(n), -1)
	// The newest valid match wins despite a later damaged duplicate and
	// an incompatible height. A hash-only request accepts either height.
	copy(data[516*rawSegmentMapBytes:], catalogPerfRow(t, 516, key))
	copy(data[517*rawSegmentMapBytes:], catalogPerfRow(t, 517, key))
	data[518*rawSegmentMapBytes-4] ^= 1
	otherHeight := key
	otherHeight.Height++
	copy(data[518*rawSegmentMapBytes:], catalogPerfRow(t, 518, otherHeight))
	save()
	check(key, 516)
	check(blockTarget{Height: -1, HashDisplay: key.HashDisplay}, 518)
	prunes := rawSegmentPruneState{Schema: 3, Locations: []rawSegmentLocation{{File: 516}}}
	prunes.Digest = indexDigest(prunes)
	if err := atomicWriteJSON(rawSegmentPrunePath(root), prunes); err != nil {
		t.Fatal(err)
	}
	if _, found, err := rawBodyCatalogRow(context.Background(), root, key); found || !errors.Is(err, errRawCatalogPruned) {
		t.Fatalf("pruned row exposed older body: found=%v err=%v", found, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, found, err := rawBodyCatalogRow(ctx, root, key); found || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lookup: found=%v err=%v", found, err)
	}
	if err := os.Truncate(path, (32<<20)+1); err != nil {
		t.Fatal(err)
	}
	if _, found, err := rawBodyCatalogRow(context.Background(), root, key); found || err == nil || errors.Is(err, errRawCatalogPruned) {
		t.Fatalf("oversized shard: found=%v err=%v", found, err)
	}
}

func BenchmarkRawCatalogFreshMiss(b *testing.B) {
	// ~808k retained blocks distributed over 256 shards.
	const n = 3157
	root, data := catalogPerfShard(b, n)
	target := catalogPerfTarget(n)
	if err := os.WriteFile(rawBodyCatalogHashPath(root, target.HashDisplay), data, 0600); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, found, err := rawBodyCatalogRow(context.Background(), root, target); found || err != nil {
			b.Fatalf("catalog miss: found=%v err=%v", found, err)
		}
	}
}
