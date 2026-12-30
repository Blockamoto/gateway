package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Write the old two-section layout directly so compatibility is exercised
// even after the application has stopped publishing v3 files.
func saveLocatorV3ForTest(t *testing.T, p tableStorePin, h *locatorHead, b *locatorBatch) {
	t.Helper()
	r := b.part(fieldRunTrack{}).locatorPiece
	zeros := r.VoutZeros
	r.VoutZeros = 0
	r.Name = indexDigest([]any{"v3", r.From})
	write := func(r *locatorPiece, data, dir []byte) {
		t.Helper()
		r.Directory = recipeStoreHash(dir)
		dest := locatorPath(p, h.ID, r.Name+".loc")
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, append(append([]byte(locatorMagic), data...), dir...), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var data, dir []byte
	for _, g := range b.Blocks {
		data = append(data, g...)
		digest := sha256.Sum256(g)
		dir = binary.LittleEndian.AppendUint32(dir, uint32(len(data)))
		dir = append(dir, digest[:]...)
	}
	write(&r, data, dir)
	h.Pieces = append(h.Pieces, r)
	if len(b.Keys) > 0 {
		run := locatorPiece{From: r.From, To: r.To, Name: indexDigest([]any{"v3keys", r.From}), Rows: r.Rows, Search: true, VoutZeros: zeros}
		run.Low, run.High = binary.BigEndian.Uint32(b.Keys[0][:]), binary.BigEndian.Uint32(b.Keys[len(b.Keys)-1][:])
		data = nil
		for _, k := range b.Keys {
			data = run.appendKey(data, h.ID, k[:locatorRecordWidth(h.ID)])
		}
		if run.pages(h.ID) != 1 {
			t.Fatal("fixture expects one page")
		}
		digest := sha256.Sum256(data)
		dir = binary.BigEndian.AppendUint32(nil, run.Low)
		dir = binary.BigEndian.AppendUint32(dir, run.High)
		dir = append(dir, digest[:]...)
		write(&run, data, dir)
		h.Runs = append(h.Runs, run)
	}
	h.Revision = h.digest()
	raw, err := json.Marshal(h)
	if err != nil || bytes.Contains(raw, []byte("Compact")) || bytes.Contains(raw, []byte("Packed")) {
		t.Fatal("old head incompatible", err)
	}
	if err = os.WriteFile(locatorPath(p, h.ID, "head.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLocatorLegacyAppendAndConsolidate(t *testing.T) {
	a, _, bodies := readyFixture(t, 170)
	p := windowPin(t, a)
	// Place a genuine v3 directory before pinning. New profiles write
	// reverse links directly to the unified Transactions catalogue.
	if err := os.MkdirAll(filepath.Join(p.programRoot(), locatorDirectory, "spenders"), 0700); err != nil {
		t.Fatal(err)
	}
	p = windowPin(t, a)
	p.live = false
	for _, id := range locatorIDs {
		ctx := t.Context()
		h := locatorHead{ID: id, Version: 3}
		saveLocatorV3ForTest(t, p, &h, locatorBatchForTest(t, bodies, id, 163, 163))
		for height := int64(164); height <= 170; height++ {
			cur, e := readLocatorHead(p, id)
			if e != nil {
				t.Fatal(id, height, e)
			}
			if height == 165 && (cur.Version != 4 || cur.Pieces[0].Compact || !cur.Pieces[1].Compact) {
				t.Fatal("expected both formats", id, cur)
			}
			target := columnTarget(163, bodies[163][:80])
			if b, e := cur.position(ctx, p, target); e != nil || b.matches(target, bodies[163]) != nil {
				t.Fatal("read before merge", id, e)
			}
			batch := locatorBatchForTest(t, bodies, id, height, height)
			if e = cur.append(ctx, p, fieldRunTrack{ID: id, From: height, To: height}, batch); e != nil {
				t.Fatal(id, height, e)
			}
		}
		cur, e := readLocatorHead(p, id)
		if e != nil || len(cur.Pieces) != 1 || !cur.Pieces[0].Compact {
			t.Fatal("merged format", id, e)
		}
		r := cur.Pieces[0]
		part, e := r.open(p, id)
		if e != nil {
			t.Fatal(e)
		}
		defer part.close()
		orig := locatorBatchForTest(t, bodies, id, 163, 170)
		for i, expected := range orig.Blocks {
			got, e := part.block(163 + int64(i))
			if e != nil || !bytes.Equal(got, expected) {
				t.Fatal("merge lost bytes", id, i, e)
			}
		}
		saving := int64(32)
		if id == locatorTransactions {
			saving = 36
		}
		if orig.part(fieldRunTrack{}).Data-r.Data != saving*8 {
			t.Fatal("unexpected group length", id)
		}
		if id == locatorTransactions {
			key := locatorBatchForTest(t, bodies, id, 163, 163).Keys[0]
			var n int
			if e = cur.visitSearch(ctx, p, key[:32], func(row []byte) error { n++; return nil }); e != nil || n != 1 {
				t.Fatal("v3 search hit", n, e)
			}
		}
		// Both a substituted, internally consistent header and a mismatched
		// caller target must fail before any locator can be used.
		wrong := columnTarget(163, bodies[164][:80])
		if _, e = cur.position(ctx, p, wrong); e == nil {
			t.Fatal("accepted substituted header", id)
		}
		wrong.HashRaw[0] ^= 1
		if _, e = cur.position(ctx, p, wrong); !errors.Is(e, errLocatorStale) {
			t.Fatal("accepted mismatched header", id, e)
		}
	}
}

func TestLocatorSpenderPackedPages(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	const id = locatorSpenders
	const split = locatorDirectoryFanout * locatorPageRows
	const rows = split + locatorPageRows + 5
	b := &locatorBatch{ID: id}
	// First page has no repeats. A repeated outpoint crosses the directory
	// leaf boundary. Same TXID with a different vout must never alias it.
	for i := 0; i < rows; i++ {
		var k locatorKey
		v := i
		if i >= locatorPageRows {
			v = locatorPageRows + i/3
		}
		if i >= split-2 && i <= split+2 {
			v = locatorPageRows + split/3
		}
		binary.BigEndian.PutUint32(k[:], uint32(v))
		binary.BigEndian.PutUint32(k[32:], uint32(1))
		if i == split+2 {
			k[35] = 2
		}
		binary.BigEndian.PutUint16(k[40:], uint16(i+1))
		b.Keys = append(b.Keys, k)
	}
	r := locatorPiece{Search: true, Name: indexDigest("packed"), Rows: rows, VoutZeros: 3}
	src := &locatorPart{locatorPiece: r, id: id, batch: b}
	if e := r.publish(t.Context(), p, id, []*locatorPart{src}); e != nil {
		t.Fatal(e)
	}
	if r.Packed <= 0 || r.Packed >= rows*int64(r.width(id)) || r.bytes(id) != existingSize(locatorPath(p, id, r.Name+".loc")) {
		t.Fatal("wrong physical size", r)
	}
	part, e := r.open(p, id)
	if e != nil {
		t.Fatal(e)
	}
	defer part.close()
	if _, e = part.pageEntry(locatorDirectoryFanout); e != nil {
		t.Fatal(e)
	}
	targetLeaf := part.keys.data
	if _, e = part.page(locatorDirectoryFanout); e != nil || &targetLeaf[0] != &part.keys.data[0] {
		t.Fatal("boundary read evicted its checked target directory", e)
	}
	for i := 0; i < r.pages(id); i++ {
		start, end, _, e := part.keySpan(i)
		if e != nil || i == 0 && end-start != int64(locatorPageRows*r.width(id)) {
			t.Fatal("span", i, e, start, end)
		}
	}
	c := locatorCursor{part: part}
	for i := range b.Keys {
		if e = c.advance(); e != nil || !bytes.Equal(c.next, b.Keys[i][:locatorRecordWidth(id)]) {
			t.Fatal("bad cursor", i, e)
		}
	}
	for _, i := range []int{0, 127, 128, split - 2, split, split + 2, rows - 1, -1, -2} {
		key := b.Keys[max(i, 0)]
		if i == -1 {
			key[32] = 1
		}
		if i == -2 {
			key[35] = 3
		}
		var want, got []byte
		for _, k := range b.Keys {
			if bytes.Equal(k[:36], key[:36]) {
				want = append(want, k[:locatorRecordWidth(id)]...)
			}
		}
		e = part.eachMatch(t.Context(), key[:36], func(hit []byte) error { got = append(got, hit...); return nil })
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("wrong matches", i, e, len(got), len(want))
		}
	}
	entry, e := part.pageEntry(1)
	if e != nil {
		t.Fatal(e)
	}
	prev := binary.LittleEndian.Uint32(entry)
	for _, end := range []uint32{0, 1, prev - 1, prev + 1, ^uint32(0)} {
		binary.LittleEndian.PutUint32(entry, end)
		if _, e = part.page(1); !errors.Is(e, errLocatorDamage) {
			t.Fatal("invalid end", end, e)
		}
	}
	binary.LittleEndian.PutUint32(entry, prev)
	if _, e = part.page(1); e != nil {
		t.Fatal(e)
	}
}

func TestLocatorSpenderMalformedMask(t *testing.T) {
	r := &locatorPart{id: locatorSpenders, locatorPiece: locatorPiece{Rows: 3, Packed: 1, Search: true, Compact: true}}
	w := r.width(r.id)
	raw := make([]byte, w*3)
	packed := packSpenderPage(raw, w, nil)
	if len(packed) != len(raw)-64+spenderMaskBytes {
		t.Fatal(len(packed))
	}
	bad := func(data []byte) {
		t.Helper()
		if _, e := r.expandPage(0, data, nil); !errors.Is(e, errLocatorDamage) {
			t.Fatal("malformed page accepted", e)
		}
	}
	bad(packed[:len(packed)-1])
	bad(append(packed, 0))
	for _, pos := range []int{0, 1, 3, 127} {
		packed[pos/8] ^= 1 << uint(pos&7)
		bad(packed)
		packed[pos/8] ^= 1 << uint(pos&7)
	}
}

func TestLocatorSinglePageIntegrity(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	p.live = false
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		t.Run(id, func(t *testing.T) {
			b := &locatorBatch{ID: id}
			for i := 0; i < locatorPageRows; i++ {
				var key locatorKey
				prefix := i
				if id == locatorSpenders {
					prefix = i / 3
					binary.BigEndian.PutUint32(key[32:36], uint32(i%3))
				}
				binary.BigEndian.PutUint32(key[:4], uint32(prefix))
				binary.BigEndian.PutUint16(key[locatorKeyWidth(id)+4:], uint16(i+1))
				b.Keys = append(b.Keys, key)
			}
			r := locatorPiece{Search: true, Name: indexDigest("small" + id), Rows: locatorPageRows}
			source := &locatorPart{locatorPiece: r, id: id, batch: b}
			if err := r.publish(t.Context(), p, id, []*locatorPart{source}); err != nil {
				t.Fatal(err)
			}
			func() {
				part, err := r.open(p, id)
				if err != nil {
					t.Fatal(err)
				}
				defer part.close()
				if len(part.single) == 0 || int64(len(part.single)) != r.keyBytes(id) {
					t.Fatal("single page was not read with directory")
				}
				c := locatorCursor{part: part}
				for _, k := range b.Keys {
					if err = c.advance(); err != nil || !bytes.Equal(c.next, k[:locatorRecordWidth(id)]) {
						t.Fatal("merge cursor mismatch", err)
					}
				}
			}()
			h := locatorHead{ID: id, Runs: []locatorPiece{r}}
			key := b.Keys[locatorPageRows-1]
			search := func() error {
				var got []byte
				e := h.visitSearch(t.Context(), p, key[:locatorKeyWidth(id)], func(row []byte) error { got = append(got, row...); return nil })
				if e == nil && !bytes.Equal(got, key[:locatorRecordWidth(id)]) {
					t.Fatal("wrong search result")
				}
				return e
			}
			if err := search(); err != nil {
				t.Fatal(err)
			}
			file := locatorPath(p, id, r.Name+".loc")
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, at := range []int{0, len(locatorMagic), len(raw) - locatorPageEntry - 1, len(raw) - 1} {
				raw[at] ^= 1
				if err = os.WriteFile(file, raw, 0600); err != nil {
					t.Fatal(err)
				}
				if err = search(); !errors.Is(err, errLocatorDamage) {
					t.Fatalf("damaged byte %d accepted, got %v", at, err)
				}
				raw[at] ^= 1
			}
		})
	}
}
