package main

import (
	"bytes"
	"errors"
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

func TestRC12WarmCatalogue(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	p := buildOutputTracks(t, a, 170, locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript)
	p.book = nil
	a.catalogue.Store(nil)
	for range 3 {
		b, err := p.transactionBook()
		if err != nil || !b.valid() || a.catalogue.Load() == nil || len(b.Lookups) != 3 || len(b.Ranges) != 1 || !b.hasOutputColumns() {
			t.Fatal("read staged or incomplete data", err)
		}
		// Stress both the first cold return and subsequent cache hits.
		b.Ranges[0].Generation = ""
		b.Ranges[0].Tail[0] ^= 1
		b.Lookups[0].Head.Pieces[0].Rows++
		b.Spends.Pieces[0].From++
		b.Columns[0].Tail[0].Hash = ""
	}
	// Same length and timestamp should never pass the identity check.
	path := p.transactionsPath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(raw, []byte("Revision"), []byte("Revisiox"), 1)
	if bytes.Equal(changed, raw) {
		t.Fatal("missing revision")
	}
	if err = os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err = p.transactionBook(); !errors.Is(err, errTableSegmentDamage) {
		t.Fatal("warm cache hid altered content", err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err = p.transactionBook(); !errors.Is(err, errTableSegmentDamage) {
		t.Fatal("warm cache hid missing directory", err)
	}
}

func TestRC12CatalogueEditsIsolated(t *testing.T) {
	b := transactionsBook{
		Roles:   []streamManifest{{Definition: streamDefinition{Answers: optionAnswers{"retain": true}, Functions: []string{"original"}, Fields: map[string]string{"value": "1"}}}},
		States:  []stateOwner{{ID: "active"}},
		Results: []txResult{{Key: "before"}},
		Columns: []tableSegmentHead{{Pages: []string{"a"}, Window: &tableLiveWindow{Owner: "balance", Pending: &tableWindowDrop{Anchor: "b"}}}},
		Ranges:  []txRange{{Tables: []string{"v"}, Pages: []txRangePage{{Hash: "c"}}}},
		Spends:  locatorHead{Runs: []locatorPiece{{Name: "x"}}},
		History: &outputHistory{Through: 181},
	}
	digest := b.digest()
	other := b.clone()
	if digest != other.digest() {
		t.Fatal("changed representation on read")
	}
	def := &other.Roles[0].Definition
	def.Answers["retain"] = false
	def.Functions[0] = "replacement"
	def.Fields["value"] = "2"
	other.States[0].ID = ""
	other.Results[0].Key = ""
	other.Columns[0].Pages[0] = ""
	other.Columns[0].Window.Owner = ""
	other.Columns[0].Window.Pending.Anchor = ""
	other.Ranges[0].Tables[0] = ""
	other.Ranges[0].Pages[0].Hash = ""
	other.Spends.Runs[0].Name = ""
	other.History.Through = 182
	if b.digest() != digest {
		t.Fatal("edits leaked into the original catalogue")
	}
}

// Metadata shared during a read cannot authorize a different track's tip or
// section. A subsequent status request must check the backing file again.
func TestRC12CommonLocatorRead(t *testing.T) {
	ctx := t.Context()
	a, _, blocks := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	p := buildOutputTracks(t, a, 170, locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders)
	p.book = nil
	name := func() string {
		a.headerChainMu.RLock()
		defer a.headerChainMu.RUnlock()
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
		v, err := a.openBlockHashesLocked()
		if err != nil {
			t.Fatal(err)
		}
		defer v.close()
		checks := locatorChecks{pin: p, chain: v}
		in, err := checks.read(ctx, locatorInputs)
		if err != nil || len(in.Pieces) == 0 {
			t.Fatal(err)
		}
		out, err := checks.read(ctx, locatorOutputs)
		if err != nil || len(out.Pieces) == 0 || len(checks.volumes) != 1 || len(checks.anchors) == 0 {
			t.Fatal(err)
		}
		corrupt := out
		corrupt.Pieces = []locatorPiece{out.Pieces[0]}
		corrupt.Pieces[0].Tip = "incorrect tip"
		if err = checks.coverage(ctx, corrupt); !errors.Is(err, errLocatorStale) {
			t.Fatal("reused a neighbour's tip", err)
		}
		corrupt.Pieces[0] = out.Pieces[0]
		corrupt.Pieces[0].Name = in.Pieces[0].Name
		if err = checks.coverage(ctx, corrupt); !errors.Is(err, errLocatorDamage) {
			t.Fatal("accepted a neighbour's section", err)
		}
		return p.rangePath(checks.pin.book.Ranges[0])
	}()
	if err := os.Rename(name, name+".offline"); err != nil {
		t.Fatal(err)
	}
	inventory, err := a.locatorInventory(ctx)
	if err != nil || len(inventory) != 4 {
		t.Fatal(inventory, err)
	}
	for _, track := range inventory {
		if track.State != "unavailable" {
			t.Fatal("missing file was still reported available", track)
		}
	}
}
