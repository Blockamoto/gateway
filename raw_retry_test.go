package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func rawRetryReset(t *testing.T) {
	t.Helper()
	rawSegmentMu.Lock()
	rawRetries = rawRetryWindow{}
	rawSegmentMu.Unlock()
}

func TestRawRetryIdempotent(t *testing.T) {
	_, raws, views := segmentFixtureV3(t)
	v := views[1]
	ctx := context.Background()
	for _, stop := range []string{"before-hash", "after-hash", "next-block", "concurrent", "restart", "pruned", "damaged", "partial"} {
		t.Run(stop, func(t *testing.T) {
			root := t.TempDir()
			file := rawSegmentPath(root, 0)
			n := int64(len(raws[1]) + rawSegmentFrameBytes)
			hash := rawBodyCatalogHashPath(root, v.Hash)
			canceled := errors.New("stop publication")
			guard := func() error {
				if existingSize(file) > 0 && (stop != "after-hash" || existingSize(hash) > 0) {
					return canceled
				}
				return nil
			}
			if _, e := retainVerifiedRawBlock(ctx, root, v, guard); !errors.Is(e, canceled) {
				t.Fatal(e)
			}
			if existingSize(file) != n || existingSize(rawBodyCatalogHeightPath(root, 1)) != 0 {
				t.Fatal("membership published ahead of guard")
			}
			record, e := rawBodyCatalogReceipt(ctx, root, targetSegmentV3(v, raws[1]))
			if e != nil || (record != nil) != (stop == "after-hash") {
				t.Fatal("wrong receipt before retry", record, e)
			}
			want, off := n, int64(0)
			switch stop {
			case "next-block":
				if _, e := retainVerifiedRawBlock(ctx, root, views[0], nil); e != nil {
					t.Fatal(e)
				}
				want += int64(len(raws[0]) + rawSegmentFrameBytes)
			case "pruned":
				p := rawSegmentPruneState{Schema: 3, Locations: []rawSegmentLocation{{}}}
				p.Digest = indexDigest(p)
				if e := atomicWriteJSON(rawSegmentPrunePath(root), p); e != nil {
					t.Fatal(e)
				}
				want, off = n+n, n
			case "partial", "damaged":
				buf, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if stop == "partial" {
					buf = buf[:len(buf)-2]
				} else {
					buf[len(buf)-1] ^= 1
				}
				if err := os.WriteFile(file, buf, 0600); err != nil {
					t.Fatal(err)
				}
				want, off = int64(len(buf))+n, int64(len(buf))
			}
			if stop != "next-block" {
				rawRetryReset(t)
			}
			if _, e := retainVerifiedRawBlock(ctx, root, v, func() error { return canceled }); !errors.Is(e, canceled) {
				t.Fatal("late cancellation bypassed", e)
			}
			prefix, _ := os.ReadFile(file)
			workers := 1
			if stop == "concurrent" {
				workers = 8
			}
			var group sync.WaitGroup
			for range workers {
				group.Add(1)
				go func() {
					defer group.Done()
					saved, e := retainVerifiedRawBlock(ctx, root, v, nil)
					if e != nil || saved == nil || saved.RawBody.Segment.Offset != off {
						t.Errorf("retry offset %d: %v %+v", off, e, saved)
					}
				}()
			}
			group.Wait()
			after, err := os.ReadFile(file)
			if err != nil || int64(len(after)) != want || !bytes.HasPrefix(after, prefix) {
				t.Fatalf("retry size=%d want=%d err=%v", len(after), want, err)
			}
			if existingSize(hash) != rawSegmentMapBytes || existingSize(rawBodyCatalogHeightPath(root, 1)) != 2*rawSegmentMapBytes {
				t.Fatal("unexpected directory sizes")
			}
			receipt, e := rawBodyCatalogReceipt(ctx, root, targetSegmentV3(v, raws[1]))
			if e != nil || receipt == nil {
				t.Fatal("no receipt after retry", e)
			}
			actual, _, e := readRawSegment(root, targetSegmentV3(v, raws[1]), receipt)
			if e != nil || !bytes.Equal(raws[1], actual) {
				t.Fatal("raw changed on retry", e)
			}
		})
	}
}

func TestRawRetryRefusesMarkerInsideAnotherRecord(t *testing.T) {
	_, raws, views := segmentFixtureV3(t)
	root := t.TempDir()
	v := views[1]
	if _, err := appendRawSegment(t.Context(), root, v, rawSegmentBytes); err != nil {
		t.Fatal(err)
	}
	f := rawSegmentPath(root, 0)
	b, _ := os.ReadFile(f)
	foreign := make([]byte, rawSegmentFrameBytes+81)
	copy(foreign, rawSegmentMagic[:])
	binary.LittleEndian.PutUint32(foreign[8:], uint32(81+len(b)))
	if err := os.WriteFile(f, append(foreign, b...), 0600); err != nil {
		t.Fatal(err)
	}
	rawRetryReset(t)
	r, e := retainVerifiedRawBlock(t.Context(), root, v, nil)
	if e != nil || r.RawBody.Segment.Offset != int64(len(foreign)+len(raws[1])+rawSegmentFrameBytes) {
		t.Fatal("inner frame adopted", r, e)
	}
}

func TestRawCatalogMixedRecordWidths(t *testing.T) {
	_, raws, views := segmentFixtureV3(t)
	for _, legacyHeight := range []bool{false, true} {
		for _, legacyHash := range []bool{false, true} {
			t.Run(fmt.Sprintf("height%t-hash%t", legacyHeight, legacyHash), func(t *testing.T) {
				dir := t.TempDir()
				v := views[1]
				base := rawSegmentDir(dir)
				if e := os.MkdirAll(base, 0700); e != nil {
					t.Fatal(e)
				}
				oldh, oldk := filepath.Join(base, "catalog00000000.dat"), filepath.Join(base, "hash"+v.Hash[62:]+".dat")
				if legacyHeight {
					if e := os.WriteFile(oldh, nil, 0600); e != nil {
						t.Fatal(e)
					}
				}
				if legacyHash {
					if e := os.WriteFile(oldk, nil, 0600); e != nil {
						t.Fatal(e)
					}
				}
				if _, e := retainVerifiedRawBlock(t.Context(), dir, v, nil); e != nil {
					t.Fatal(e)
				}
				rawRetryReset(t)
				for _, path := range []string{rawBodyCatalogHeightPath(dir, 1), rawBodyCatalogHashPath(dir, v.Hash)} {
					width := rawMapWidth(path)
					isOld := path == oldh || path == oldk
					if isOld != (width == 128) || (!isOld) != (width == 100) {
						t.Fatal(width)
					}
					data, e := os.ReadFile(path)
					if e != nil {
						t.Fatal(e)
					}
					row := data[len(data)-width:]
					if (string(row[:4]) == "GWC3") != isOld {
						t.Fatal("wrong format")
					}
					r, ok := decodeRawBodyCatalog(row)
					if !ok || r.Height != 1 || r.Hash != v.Hash || r.Bytes != int64(len(raws[1])) {
						t.Fatal("row", r)
					}
					for i := range row {
						row[i] ^= 1
						if _, valid := decodeRawBodyCatalog(row); valid {
							t.Fatal("bad row accepted", i)
						}
						row[i] ^= 1
					}
				}
				for _, h := range []int64{1, -1} {
					got, e := rawBodyCatalogReceipt(t.Context(), dir, blockTarget{HashDisplay: v.Hash, Height: h})
					if e != nil || got == nil {
						t.Fatal(h, got, e)
					}
				}
				rows, ok, err := rawSegmentInventory(context.Background(), dir)
				if !ok || err != nil || len(rows) != 1 || rows[0].Height != 1 {
					t.Fatal("inventory", rows, ok, err)
				}
				if _, e := retainVerifiedRawBlock(t.Context(), dir, v, nil); e != nil {
					t.Fatal(e)
				}
				names, _, _, err := rawSegmentWholeDeletePaths(dir)
				if err != nil || len(names) != 4 {
					t.Fatal("recognized files", names, err)
				}
				pin := tableStorePin{app: &app{dataDir: dir}}
				review, err := reviewRetainedArchive(t.Context(), pin)
				if err != nil || review == nil || review.unsafe || len(review.paths) != len(names) {
					t.Fatal("review did not recognize the same files as removal", review, err)
				}
				foreign := filepath.Join(base, "blk00000000.c4.dat")
				if err = os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
					t.Fatal(err)
				}
				changed, err := reviewRetainedArchive(t.Context(), pin)
				if err != nil || changed == nil || !changed.unsafe || changed.bytes != review.bytes {
					t.Fatal("unexpected filename was accepted", changed, err)
				}
			})
		}
	}
}

func TestRawRetryChargesOnlyMissingDirectoryBytes(t *testing.T) {
	for _, afterHash := range []bool{false, true} {
		a, _, bodies := segmentFixtureV3(t)
		root := a.dataDir
		v := bodies[1]
		hp := rawBodyCatalogHashPath(root, v.Hash)
		fp := rawSegmentPath(root, 0)
		stop := errors.New("stop")
		_, e := retainVerifiedRawBlock(t.Context(), root, v, func() error {
			if existingSize(fp) > 0 && (!afterHash || existingSize(hp) > 0) {
				return stop
			}
			return nil
		})
		if !errors.Is(e, stop) {
			t.Fatal(e)
		}
		want := int64(2 * rawSegmentMapBytes)
		if !afterHash {
			if e = os.WriteFile(hp, make([]byte, 27), 0600); e != nil {
				t.Fatal(e)
			}
			want += 2*rawSegmentMapBytes - 27
		}
		a.settings.IndexLimitMB = 1
		location, e := a.tableIndexRoot()
		if e != nil {
			t.Fatal(e)
		}
		b := &a.indexSpace
		b.root, b.counted, b.reconcile = location, true, false
		b.used = (1 << 20) - want + 1
		prior := existingSize(fp)
		if _, e = retainVerifiedRawBlock(t.Context(), root, v, nil, a); !errors.Is(e, errTableStoreFull) {
			t.Fatal("did not enforce budget", afterHash, e)
		}
		if existingSize(rawBodyCatalogHeightPath(root, 1)) != 0 {
			t.Fatal("published beyond budget")
		}
		b.used--
		for i := 0; i < 2; i++ {
			if _, e = retainVerifiedRawBlock(t.Context(), root, v, nil, a); e != nil {
				t.Fatal(afterHash, i, e)
			}
			if b.used != 1<<20 || b.active != 0 || b.reserved != 0 || existingSize(fp) != prior {
				t.Fatal("incorrect retry charge", afterHash, i, b.used, b.reserved)
			}
		}
	}
}

func TestRawRetryWindowRepairsHashOnlyHit(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprintf("legacy-%t", legacy), func(t *testing.T) {
			a, _, blocks, _ := tablePeerFixture(t)
			ctx := t.Context()
			const height = 1
			target, e := a.blockHashTarget(height)
			if e != nil {
				t.Fatal(e)
			}
			v, e := parseBlockAtTarget(target, blocks[height], "test", false)
			if e != nil {
				t.Fatal(e)
			}
			root := a.dataDir
			if legacy {
				dir := rawSegmentDir(root)
				if e = os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(dir, "hash"+v.Hash[62:]+".dat"), nil, 0600); e != nil {
					t.Fatal(e)
				}
			}
			hashPath := rawBodyCatalogHashPath(root, v.Hash)
			heightPath := rawBodyCatalogHeightPath(root, height)
			bodyPath := rawSegmentPath(root, 0)
			interrupted := errors.New("stopped after hash")
			if _, e = retainVerifiedRawBlock(ctx, root, v, func() error {
				if existingSize(hashPath) > 0 {
					return interrupted
				}
				return nil
			}); !errors.Is(e, interrupted) {
				t.Fatal(e)
			}
			rawRetryReset(t)
			body, e := os.ReadFile(bodyPath)
			if e != nil || len(body) != rawSegmentFrameBytes+len(blocks[height]) {
				t.Fatal("fixture", e)
			}
			hashEntry, e := os.ReadFile(hashPath)
			if e != nil || len(hashEntry) != rawMapWidth(hashPath) {
				t.Fatal("hash entry", e)
			}
			// An ordinary lookup may use the hash fallback without changing coverage.
			rawWindowReceipt(t, a, height, blocks[height])
			if existingSize(heightPath) > 0 {
				t.Fatal("read published a height row")
			}
			verified := 0
			ack := func(h int64, hash string) error {
				if h != height || hash != v.Hash || existingSize(heightPath) != 2*rawSegmentMapBytes {
					t.Fatal("acknowledged without a durable height entry")
				}
				verified++
				return nil
			}
			if e = a.retainRawSource(ctx, height, height, false, func() error { return interrupted }, ack, nil); !errors.Is(e, interrupted) || verified != 0 || existingSize(heightPath) > 0 {
				t.Fatal("cancelled retry published a height", e)
			}
			for pass := 0; pass < 2; pass++ {
				if e = a.retainRawSource(ctx, height, height, false, func() error { return nil }, ack, nil); e != nil {
					t.Fatal(e)
				}
				_, saved, e := a.rawWindowLocal(ctx, target)
				if e != nil || !saved || verified != pass+1 {
					t.Fatal("saved height", saved, verified, e)
				}
			}
			for path, want := range map[string][]byte{bodyPath: body, hashPath: hashEntry} {
				if got, e := os.ReadFile(path); e != nil || !bytes.Equal(got, want) {
					t.Fatal("retry changed existing data", path, e)
				}
			}
		})
	}
}
