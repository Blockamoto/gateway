package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocatorConsolidatedSparseIDs(t *testing.T) {
	ctx := context.Background()
	a, _, bodies := readyFixture(t, 170)
	p := windowPin(t, a)
	p.live = false
	id := locatorTransactions
	keys := map[int64]string{}
	// Sparse, out-of-order. Equal-sized groups of four coalesce into one run.
	for i := int64(0); i < 64; i++ {
		height := 2 * ((i * 23) % 64)
		h, e := readLocatorHead(p, id)
		if e != nil {
			t.Fatal(e)
		}
		q := locatorBatchForTest(t, bodies, id, height, height)
		keys[height] = hex.EncodeToString(q.Keys[0][:32])
		if e = h.append(ctx, p, fieldRunTrack{ID: id, From: height, To: height}, q); e != nil {
			t.Fatal(i, e)
		}
	}
	h, e := readLocatorHead(p, id)
	if e != nil || len(h.Runs) != 1 || len(h.Pieces) != 64 || h.Runs[0].Rows != 64 {
		t.Fatalf("sparse ranges %d search runs %d %v", len(h.Pieces), len(h.Runs), e)
	}
	for _, part := range h.Pieces {
		if part.searchBytes(id) != 0 {
			t.Fatal("IDs duplicated in positional data")
		}
	}
	for height, txid := range keys {
		hits, _, e := a.locatorSearch(ctx, id, txid, nil)
		if e != nil || len(hits) != 1 || hits[0].Height != height || *hits[0].Offset != 81 {
			t.Fatal(height, hits, e)
		}
	}
	t.Logf("position pieces=%d search files=%d txid row bytes=%d", len(h.Pieces), len(h.Runs), h.Runs[0].width(id))
	// A hole in the selection cannot return an invented transaction.
	q := locatorBatchForTest(t, bodies, id, 1, 1)
	hits, _, e := a.locatorSearch(ctx, id, hex.EncodeToString(q.Keys[0][:32]), nil)
	if e != nil || len(hits) != 0 {
		t.Fatal(e, hits)
	}
	// Interrupt just before publishing the key run. The old generation must
	// survive and the next successful append must reclaim abandoned positions.
	fault := p
	ctx2, cancel := context.WithCancel(ctx)
	defer cancel()
	n := 0
	fault.observeTemp = func(path, name string) {
		if filepath.Ext(path) == ".gwt" {
			n++
			if n == 2 {
				cancel()
			}
		}
	}
	if e = h.append(ctx2, fault, fieldRunTrack{ID: id, From: 1, To: 1}, q); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	back, e := readLocatorHead(p, id)
	if e != nil || h.Revision != back.Revision {
		t.Fatal(e, back.Revision)
	}
	if e = h.append(ctx, p, fieldRunTrack{ID: id, From: 1, To: 1}, q); e != nil {
		t.Fatal(e)
	}
	saved, e := readLocatorHead(p, id)
	if e != nil {
		t.Fatal(e)
	}
	disk := requirePackedLocator(t, p, saved)
	states, e := a.locatorInventory(ctx)
	if e != nil || states[0].Bytes != disk {
		t.Fatal("unaccounted files", disk, states, e)
	}
	if e = saved.replace(ctx, p, nil, nil); e != nil {
		t.Fatal(e)
	}
	clean, e := p.transactionBook()
	files, _ := filepath.Glob(filepath.Join(p.rangesRoot(), "*.gwt"))
	if e != nil || len(clean.Ranges) != 0 || len(files) != 0 {
		t.Fatal("search runs survived removal", files, e)
	}
}

func TestLocatorHeightDeltaAndOrdinalBounds(t *testing.T) {
	txid := strings.Repeat("2c", 32)
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		for length, want := range map[int64]int{0: 0, 1: 1, 255: 1, 256: 2, 65535: 2, 65536: 3, 16777215: 3, 16777216: 4, 1<<31 - 123: 4} {
			test := locatorPiece{Search: true, From: 122, To: length + 122}
			if test.heightBytes() != want {
				t.Fatal(length, test.heightBytes(), want)
			}
			for _, height := range []int64{test.From, test.To} {
				row, e := newLocatorKey(txid, 0xffffffff, height, 0xffff, 0xffff, id == locatorSpenders)
				if e != nil {
					t.Fatal(e)
				}
				saved := test.appendKey(nil, id, row[:locatorRecordWidth(id)])
				if len(saved) != test.width(id) {
					t.Fatal("incorrect row width")
				}
				got, e := test.decodeKey(id, saved)
				if e != nil || !bytes.Equal(row[:], got[:]) {
					t.Fatal(height, e)
				}
				if _, e = test.decodeKey(id, saved[:len(saved)-1]); !errors.Is(e, errLocatorDamage) {
					t.Fatal("short row accepted")
				}
			}
		}
	}
	if _, e := newLocatorKey(txid, 1, 0, 65536, 0, true); e == nil {
		t.Fatal("transaction ordinal wrapped")
	}
	if _, e := newLocatorKey(txid, 1, 0, 0, 65536, true); e == nil {
		t.Fatal("input ordinal wrapped")
	}
}

func TestLocatorPermanentAndRollingLookup(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	p := windowPin(t, a)
	p.live = false
	ctx := context.Background()
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		var key string
		var out *uint32
		for _, live := range []bool{true, false} {
			h, e := readLocatorHead(p, id)
			if e != nil {
				t.Fatal(e)
			}
			batch := locatorBatchForTest(t, bodies, id, 170, 170)
			track := fieldRunTrack{ID: id, From: 170, To: 170}
			if live {
				track.Owner = indexDigest("qa")
				track.Keep = 1
			}
			key = hex.EncodeToString(batch.Keys[len(batch.Keys)-1][:32])
			if id == locatorSpenders {
				v := uint32(0)
				out = &v
			}
			if e = h.append(ctx, p, track, batch); e != nil {
				t.Fatal(e)
			}
			hits, _, e := a.locatorSearch(ctx, id, key, out)
			if e != nil || len(hits) != 1 || hits[0].Height != 170 || hits[0].Tx != 1 {
				t.Fatal(id, hits, e)
			}
		}
	}
}

// The table is synthetic and sorted, but real blocks separately exercise
// the same position and outpoint code. Populate only the pages queried.
func TestLocatorTopDirectory(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	// This sparse test file spans a million heights and has no production catalogue.
	p.legacyTransactions = true
	id := locatorTransactions
	pages := locatorDirectoryFanout*locatorDirectoryFanout + 1
	r := locatorPiece{Search: true, Rows: int64(pages * locatorPageRows), From: 0, To: 1000000, Name: indexDigest("top directory")}
	if r.topBytes(id) != 2*locatorPageEntry {
		t.Fatal(r.topBytes(id))
	}
	dir := make([]byte, 0, r.directorySize(id))
	batches := make(map[int][]byte)
	markers := []int{0, 1, 127, 128, pages - 2, pages - 1}
	for _, n := range markers {
		var batch []byte
		for i := 0; i < locatorPageRows; i++ {
			var row locatorKey
			binary.BigEndian.PutUint32(row[:4], uint32(n))
			binary.BigEndian.PutUint32(row[4:8], uint32(i))
			batch = r.appendKey(batch, id, row[:locatorRecordWidth(id)])
		}
		batches[n] = batch
	}
	for i := 0; i < pages; i++ {
		dir = binary.BigEndian.AppendUint32(dir, uint32(i))
		dir = binary.BigEndian.AppendUint32(dir, uint32(i))
		sum := sha256.Sum256(batches[i])
		dir = append(dir, sum[:]...)
	}
	dir, root := r.finishDirectory(id, dir)
	r.Directory = recipeStoreHash(root)
	name := locatorPath(p, id, r.Name+".loc")
	if e := os.MkdirAll(filepath.Dir(name), 0700); e != nil {
		t.Fatal(e)
	}
	file, e := os.Create(name)
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	if _, e = file.WriteString(locatorMagic); e != nil {
		t.Fatal(e)
	}
	for n, buf := range batches {
		if _, e = file.WriteAt(buf, int64(len(locatorMagic)+n*len(buf))); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = file.WriteAt(dir, r.bytes(id)-int64(len(dir))); e != nil {
		t.Fatal(e)
	}
	reader, e := r.open(p, id)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.close()
	if len(reader.dir) != 80 {
		t.Fatal("excessive root read", len(reader.dir))
	}
	for _, n := range markers {
		key := make([]byte, 32)
		binary.BigEndian.PutUint32(key, uint32(n))
		var got int
		e = reader.eachMatch(t.Context(), key, func(row []byte) error { got++; return nil })
		if e != nil || got != 1 {
			t.Fatal(n, got, e)
		}
	}
	// A modified branch may never authorize a read of a different key page.
	if _, e = file.WriteAt([]byte{0xff}, r.bytes(id)-int64(r.topBytes(id)+r.rootBytes(id))); e != nil {
		t.Fatal(e)
	}
	reader.middle = locatorLeaf{}
	reader.keys = locatorLeaf{}
	if _, e = reader.firstPage([]byte{0, 0, 0, 0}); !errors.Is(e, errLocatorDamage) {
		t.Fatal("unchecked directory branch", e)
	}
}

func TestLocatorSequentialMergeChecksEveryPage(t *testing.T) {
	a, _, _ := readyFixture(t, 2)
	p := windowPin(t, a)
	p.live = false
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		t.Run(id, func(t *testing.T) {
			// Five interleaved sources, each crossing a read buffer boundary
			// and ending in an incomplete page.
			const n = locatorMergePages*locatorPageRows + 113
			const sources = 5
			var parts []*locatorPart
			for j := 0; j < sources; j++ {
				height := int64(j * 300)
				batch := &locatorBatch{ID: id, From: height}
				for i := 0; i < n; i++ {
					var row locatorKey
					binary.BigEndian.PutUint32(row[:4], uint32(i*sources+j))
					binary.BigEndian.PutUint32(row[locatorKeyWidth(id):], uint32(height))
					batch.Keys = append(batch.Keys, row)
				}
				r := locatorPiece{Search: true, Name: indexDigest([]any{id, j}), From: height, To: height, Rows: n}
				in := &locatorPart{locatorPiece: r, batch: batch, id: id}
				if err := publishTestPiece(t.Context(), &r, p, id, []*locatorPart{in}); err != nil {
					t.Fatal(err)
				}
				part, err := r.open(p, id)
				if err != nil {
					t.Fatal(err)
				}
				defer part.close()
				parts = append(parts, part)
			}
			out := locatorPiece{Search: true, Name: indexDigest([]any{id, "merged"}), From: 0, To: 1200, Rows: n * sources}
			if err := publishTestPiece(t.Context(), &out, p, id, parts); err != nil {
				t.Fatal(err)
			}
			part, err := out.open(p, id)
			if err != nil {
				t.Fatal(err)
			}
			defer part.close()
			cursor := locatorCursor{part: part}
			for i := 0; i < n*sources; i++ {
				if err = cursor.advance(); err != nil || len(cursor.next) == 0 {
					t.Fatal(i, err)
				}
				if key, h := binary.BigEndian.Uint32(cursor.next[:4]), binary.BigEndian.Uint32(cursor.next[locatorKeyWidth(id):]); key != uint32(i) || h != uint32(i%sources*300) {
					t.Fatalf("key %d, height %d at %d", key, h, i)
				}
			}
			if err = cursor.advance(); err != nil || cursor.next != nil {
				t.Fatal("cursor did not end", err)
			}
			// Damage the final page of an original source. The failed merge
			// must never publish a new section or replace the good one.
			name, offset, _ := testLocatorSpan(t, p, id, parts[3].locatorPiece)
			f, err := os.OpenFile(name, os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.WriteAt([]byte{0xff}, offset+int64(len(locatorMagic)+(n-1)*parts[3].width(id)))
			if e := f.Close(); err != nil || e != nil {
				t.Fatal(err, e)
			}
			out.Name = indexDigest([]any{id, "corrupt"})
			if err = publishTestPiece(t.Context(), &out, p, id, parts); !errors.Is(err, errLocatorDamage) {
				t.Fatal("accepted damaged source", err)
			}
			if p.packedLocator(id) {
				if _, e := p.section(out.Name, out.From, txSearch); e == nil {
					t.Fatal("published corrupt output")
				}
			} else if _, e := os.Stat(locatorPath(p, id, out.Name+".loc")); !os.IsNotExist(e) {
				t.Fatal("published corrupt output", e)
			}
		})
	}
}
