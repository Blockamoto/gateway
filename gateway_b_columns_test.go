package main

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBColumnSparseCoordinates(t *testing.T) {
	root := t.TempDir()
	hash := indexDigest("sparse")
	s := dexTestStore(t, root, "sparse-coordinates", "one")
	out, in, item := 4, 1, 8
	one := dexTestRow("amount", "output", "4294967296", 7)
	one.Output = &out
	two := dexTestRow("bytes", "witness", "\"00ff\"", 23)
	two.Input = &in
	two.Item = &item
	src := dexTestPayload(t, s, 7, hash, one, two, dexTestRow("custom", "tx", "18446744073709551615", 37), dexTestRow("custom", "tx", "-9223372036854775808", 38))
	bStoreTestPublish(t, s, 7, hash, src)
	bStoreTestRead(t, dexTestStore(t, root, "sparse-coordinates", "one"), 7, hash, src)
	pool := s.dexPool(false)
	raw := dexTestFile(t, pool.groupPath(0, ".pack"))
	cols, err := bOpenColumns(raw)
	if err != nil || len(cols) != 4 || !bytes.Equal(cols[1].data, []byte{0, 255}) || binary.LittleEndian.Uint64(cols[0].data) != 4294967296 {
		t.Fatal("unexpected column layout", err)
	}
	for _, n := range []int{0, 3, 5, 12, len(raw) - 1} {
		if _, err := bOpenColumns(raw[:n]); err == nil {
			t.Fatal("truncated page accepted", n)
		}
	}
}

// A v1 receipt and a v2 receipt can refer to the very same v1 bytes.
func TestBColumnLegacyDictionary(t *testing.T) {
	root := t.TempDir()
	hash := indexDigest("legacy")
	a := dexTestStore(t, root, "old", "one")
	b := dexTestStore(t, root, "new", "one")
	pool := a.dexPool(false)
	for _, dir := range []string{pool.dir, a.dir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, v []byte) {
		if err := os.WriteFile(path, v, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := append(binary.LittleEndian.AppendUint32(nil, 3), "123"...)
	page := bDexPage{Height: 0, Extent: bTrackPackSlot{Length: int64(len(data)), Unit: recipeStoreHash(data), BlockHash: hash}}
	pages := []bDexPage{page}
	dir, _ := json.Marshal(bDexDirectory{Pages: pages, Checksum: indexDigest(pages)})
	write(pool.groupPath(0, ".pack"), data)
	write(pool.groupPath(0, ".index"), dir)
	payload := dexTestPayload(t, a, 0, hash, dexTestRow("old", "tx", "123", 3))
	rec := bDexReceipt{Pages: pages}
	if err := json.Unmarshal([]byte(payload), &rec.Result); err != nil {
		t.Fatal(err)
	}
	rec.Result.Rows[0].Fields["value"] = json.RawMessage("0")
	var buf bytes.Buffer
	z, _ := flate.NewWriter(&buf, flate.BestSpeed)
	if err := json.NewEncoder(z).Encode(rec); err != nil {
		t.Fatal(err)
	}
	z.Close()
	p, _, err := a.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	p.End = int64(buf.Len())
	p.Slots[0] = &bTrackPackSlot{Length: p.End, Receipt: recipeStoreHash(buf.Bytes()), Unit: recipeStoreHash([]byte(payload)), BlockHash: hash}
	write(a.groupPath(0, ".pack"), buf.Bytes())
	if err := a.commitIndex(p); err != nil {
		t.Fatal(err)
	}
	bStoreTestRead(t, a, 0, hash, payload)
	next := dexTestPayload(t, b, 0, hash, dexTestRow("new", "tx", "123", 3), dexTestRow("new", "tx", "456", 8))
	bStoreTestPublish(t, b, 0, hash, next)
	bStoreTestRead(t, b, 0, hash, next)
	bStoreTestRead(t, a, 0, hash, payload)
	more := dexTestFile(t, pool.groupPath(0, ".pack"))
	cols, err := bOpenColumns(more[len(data):])
	if err != nil || len(cols) != 1 || cols[0].count != 1 {
		t.Fatal("failed cross-version sharing", err)
	}
}

func TestBColumnRealDisk(t *testing.T) {
	raw, err := os.ReadFile("experiment-b/fixtures/908657.raw")
	if os.IsNotExist(err) {
		t.Skip("optional block fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	const hash = "00000000000000000001d253a31be91698f02d4851078e3cd5b4e29048219d26"
	const height = 908657
	block, err := parseBlockDetailed(height, hash, raw[:80], raw, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	ctx := context.Background()
	for _, key := range []string{"stored_block", "value_sats", "witness_item"} {
		t.Run(key, func(t *testing.T) {
			e, err := a.saveBTrack(ctx, bTrackEntry{ID: "column-" + strings.ReplaceAll(key, "_", "-"), Title: "Disk comparison", Recipe: "blocks\ningredient " + key + "\ncollect selected"}, "")
			if err != nil {
				t.Fatal(err)
			}
			payload, err := a.evaluateBTrack(ctx, e, block)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			s, err := openBTrackStore(root, e.ID, e.Revision)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			bStoreTestPublish(t, s, height, hash, string(payload))
			writeTime := time.Since(start)
			s, err = openBTrackStore(root, e.ID, e.Revision)
			if err != nil {
				t.Fatal(err)
			}
			start = time.Now()
			bStoreTestRead(t, s, height, hash, string(payload))
			readTime := time.Since(start)
			pool := s.dexPool(false)
			first := bTrackFirst(height)
			data := dexTestFile(t, pool.groupPath(first, ".pack"))
			cols, err := bOpenColumns(data)
			if err != nil {
				t.Fatal(err)
			}
			if key == "stored_block" && cols[0].kind != bColNested {
				t.Fatal("decoded block was not columnar")
			}
			size := 0
			for _, store := range []*bTrackStore{s, &pool} {
				for _, ext := range []string{".index", ".pack"} {
					size += len(dexTestFile(t, store.groupPath(first, ext)))
				}
			}
			tmp := filepath.Join(root, "reference.json")
			if err := os.WriteFile(tmp, payload, 0600); err != nil {
				t.Fatal(err)
			}
			start = time.Now()
			ref := dexTestFile(t, tmp)
			if recipeStoreHash(ref) != recipeStoreHash(payload) {
				t.Fatal("reference mismatch")
			}
			t.Logf("%s: reference JSON %d B, packs plus directories %d B, publish %s, verified reopen %s, JSON file read and checksum %s", key, len(payload), size, writeTime, readTime, time.Since(start))
		})
	}
}
