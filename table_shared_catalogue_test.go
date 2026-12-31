package main

import (
	"os"
	"testing"
)

func requirePackedLocator(t *testing.T, p tableStorePin, h locatorHead) int64 {
	t.Helper()
	if !p.packedLocator(h.ID) {
		t.Fatal("locator not packed")
	}
	if _, err := os.Stat(locatorPath(p, h.ID, "head.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected loose locator head", err)
	}
	b, err := p.transactionBook()
	if err != nil || b.lookup(h.ID, p.revisionFor(h.ID)).Revision != h.Revision {
		t.Fatal("missing owner", h.ID, err)
	}
	var total int64
	for _, group := range [][]locatorPiece{h.Pieces, h.Runs} {
		for _, r := range group {
			path, _, size := testLocatorSpan(t, p, h.ID, r)
			if size != r.bytes(h.ID) {
				t.Fatal(path, size, r.bytes(h.ID))
			}
			if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
				t.Fatal("missing range", err)
			}
			total += size
		}
	}
	if err := h.checkFiles(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	return total
}

// Remove only the directory entry for an owner, leaving the independently
// addressable data in the same physical file intact.
func detachLookup(t *testing.T, p tableStorePin, id string) func() {
	t.Helper()
	p.book = nil
	rev := p.revisionFor(id)
	saved, err := readLocatorHead(p, id)
	if err != nil || len(saved.Pieces) == 0 {
		t.Fatal(id, err)
	}
	change := func(h locatorHead) {
		t.Helper()
		if err := p.updateTransactions(t.Context(), func(b *transactionsBook) error {
			b.putLookup(h, rev)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	change(locatorHead{ID: id})
	return func() { change(saved) }
}

func TestRC12BoundedParts(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	ctx := t.Context()
	start := func() *txRangeWrite {
		w, e := p.beginRangeWrite()
		if e != nil {
			t.Fatal(e)
		}
		w.partLimit = txFileHeader + 2*(txFrameBytes+6)
		t.Cleanup(w.close)
		return w
	}
	w := start()
	add := func(w *txRangeWrite, n int) string {
		s, e := w.blob(ctx, txShape, outputScript, 0, 1, []byte{byte(n), 1, 2, 3, 4, 5})
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	var keys []string
	for i := range 5 {
		keys = append(keys, add(w, i))
	}
	// Reuse an identical shape from a closed part.
	if add(w, 1) != keys[1] {
		t.Fatal("different shape hash")
	}
	if err := w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(want int, removed int) transactionsBook {
		b, e := p.transactionBook()
		if e != nil || len(b.Ranges) != want {
			t.Fatal("wrong part count", e, len(b.Ranges), want)
		}
		var count int
		for _, v := range b.Ranges {
			if v.Size > w.partLimit || v.First != 0 || v.Last != txRangeStride-1 {
				t.Fatal(v)
			}
			d, e := p.volumeDirectory(v)
			if e != nil {
				t.Fatal(e)
			}
			count += len(d.entries)
		}
		present := 0
		for i, k := range keys {
			raw, e := p.txReadBytes(k, 1, txShape, 6)
			if (removed>>i)&1 != 0 {
				if e == nil {
					t.Fatal("deleted frame survived", i)
				}
				continue
			}
			present++
			if e != nil || len(raw) != 6 || int(raw[0]) != i {
				t.Fatal(i, e)
			}
		}
		if present != count {
			t.Fatal("duplicate or missing frames", present, count)
		}
		return b
	}
	before := check(3, 0)
	crash := start()
	add(crash, 6)
	add(crash, 7)
	crash.close()
	check(3, 0)
	rewrite := start()
	if err := rewrite.rewrite(ctx, map[int64]bool{0: true}, func(s txSlot) bool { return s.name != keys[2] && s.name != keys[4] }, true); err != nil {
		t.Fatal(err)
	}
	after := check(2, 1<<2|1<<4)
	if after.Ranges[0].filename() != before.Ranges[0].filename() || after.Ranges[1].filename() == before.Ranges[1].filename() {
		t.Fatal("replaced the wrong part")
	}
	bad := after
	bad.Ranges[1].Last++
	if bad.validRanges() {
		t.Fatal("allowed overlapping intervals")
	}
	bad.Ranges[1] = bad.Ranges[0]
	if bad.validRanges() {
		t.Fatal("accepted duplicate file")
	}
}
