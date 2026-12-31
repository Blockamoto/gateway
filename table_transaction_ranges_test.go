package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Standalone codec tests create synthetic pieces without a locator head.
// Put them through the same physical writer used by the actual head.
func publishTestPiece(ctx context.Context, r *locatorPiece, p tableStorePin, id string, parts []*locatorPart) error {
	if !p.packedLocator(id) {
		return r.publish(ctx, p, id, parts)
	}
	w, err := p.beginRangeWrite()
	if err != nil {
		return err
	}
	defer w.close()
	p.txWrite = w
	if err = r.publish(ctx, p, id, parts); err != nil {
		return err
	}
	return w.commit(ctx)
}

func testTxSpan(t *testing.T, p tableStorePin, name string, from int64, kind byte) (string, int64, int64) {
	t.Helper()
	f, err := p.section(name, from, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return f.file.Name(), f.slot.offset + txFrameBytes, f.Size()
}
func testLocatorSpan(t *testing.T, p tableStorePin, id string, r locatorPiece) (string, int64, int64) {
	t.Helper()
	if p.packedLocator(id) {
		return testTxSpan(t, p, r.Name, r.From, r.sectionKind())
	}
	name := locatorPath(p, id, r.Name+".loc")
	return name, 0, existingSize(name)
}
func flipTxByte(t *testing.T, path string, at int64, mask byte) {
	t.Helper()
	f, e := os.OpenFile(path, os.O_RDWR, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	var b [1]byte
	if _, e = f.ReadAt(b[:], at); e != nil {
		t.Fatal(e)
	}
	b[0] ^= mask
	if _, e = f.WriteAt(b[:], at); e != nil {
		t.Fatal(e)
	}
}

// Exercise independently published, authenticated sections in one file.
// Keep the earlier range byte-for-byte immutable across the later spend.
func TestTransactionsPhysicalRanges(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	ctx := t.Context()
	p := windowPin(t, a)
	// Reserve a boundary inside this small fixture with the same writer used
	// to preserve previously bounded height ranges during import.
	w, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	if _, err = w.startVolume(ctx, 0, 95, false); err != nil {
		t.Fatal(err)
	}
	if _, err = w.blob(ctx, txShape, outputValue, 0, 0, []byte("test range boundary")); err != nil {
		t.Fatal(err)
	}
	if err = w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	buildOutputTracks(t, a, 95, transactionsScript, transactionsValue, locatorSpenders)
	book, err := p.transactionBook()
	if err != nil || len(book.Ranges) != 1 || book.commonThrough() != 95 {
		t.Fatal("bad first range", err)
	}
	check := func(v txRange) {
		t.Helper()
		d, e := p.volumeDirectory(v)
		if e != nil {
			t.Fatal(e)
		}
		var roles byte
		for _, s := range d.entries {
			if s.kind == txColumns || s.kind == txBoundaries {
				roles |= s.fields
			}
			path, _, _ := testTxSpan(t, p, s.name, s.from, s.kind)
			if path != p.rangePath(v) {
				t.Fatal("section stored in another file")
			}
		}
		if roles != outputValue|outputScript|outputSpend {
			t.Fatal("range lacks a column", roles)
		}
	}
	check(book.Ranges[0])
	first := p.rangePath(book.Ranges[0])
	digest := func() string {
		raw, e := os.ReadFile(first)
		if e != nil {
			t.Fatal(e)
		}
		return recipeStoreHash(raw)
	}
	old := digest()
	fieldRestart(t, a)
	buildOutputTracks(t, a, 170, transactionsScript, transactionsValue, locatorSpenders)
	if old != digest() {
		t.Fatal("spending in the next range changed an earlier range")
	}
	book, err = p.transactionBook()
	if err != nil || len(book.Ranges) != 2 || book.commonThrough() != 170 {
		t.Fatal("bad later range", err)
	}
	check(book.Ranges[1])
	if len(book.Spends.Runs) == 0 {
		t.Fatal("missing spender search")
	}
	for _, r := range book.Spends.Runs {
		path, _, _ := testLocatorSpan(t, p, locatorSpenders, r)
		if path != p.rangePath(book.Ranges[1]) {
			t.Fatal("spend written to funding range")
		}
	}
	if e := filepath.WalkDir(p.transactionsRoot(), func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if filepath.Ext(path) == ".bin" || filepath.Ext(path) == ".loc" || d.Name() == "links" || d.Name() == "data" {
			t.Errorf("loose payload %q", path)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestTransactionsCommittedPrefix(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	ctx := t.Context()
	put := func(kind byte, b []byte, save bool) string {
		w, e := p.beginRangeWrite()
		if e != nil {
			t.Fatal(e)
		}
		defer w.close()
		key, e := w.blob(ctx, kind, outputScript, 0, 0, b)
		if e != nil {
			t.Fatal(e)
		}
		if save {
			if e = w.commit(ctx); e != nil {
				t.Fatal(e)
			}
		}
		return key
	}
	k := put(txColumns, []byte("committed"), true)
	pin := p
	if e := pin.pinTransactions(); e != nil {
		t.Fatal(e)
	}
	lost := put(txColumns, []byte("interrupted append, longer than replacement"), false)
	if _, e := p.txReadBytes(lost, 0, txColumns, 100); e == nil {
		t.Fatal("unpublished suffix became visible")
	}
	again := put(txColumns, []byte("next"), true)
	if _, e := pin.txReadBytes(again, 0, txColumns, 100); e == nil {
		t.Fatal("stale view crossed publication")
	}
	for _, v := range []tableStorePin{p, pin} {
		b, e := v.txReadBytes(k, 0, txColumns, 100)
		if e != nil || string(b) != "committed" {
			t.Fatal(string(b), e)
		}
	}
	if b, e := p.txReadBytes(again, 0, txColumns, 100); e != nil || string(b) != "next" {
		t.Fatal(string(b), e)
	}
	f, e := p.section(again, 0, txColumns)
	if e != nil {
		t.Fatal(e)
	}
	var over [20]byte
	n, e := f.ReadAt(over[:], 0)
	f.Close()
	if n != 4 || !errors.Is(e, io.EOF) {
		t.Fatal("read crossed section", n, e)
	}
	path, off, nbytes := testTxSpan(t, p, again, 0, txColumns)
	if existingSize(path) != off+nbytes {
		t.Fatal("uncommitted suffix survived")
	}
	flipTxByte(t, path, off-1, 4)
	if _, e := p.section(again, 0, txColumns); e == nil {
		t.Fatal("frame mismatch was accepted")
	}
}

func TestTransactionsClearInEitherOrder(t *testing.T) {
	for _, first := range []string{transactionsScript, locatorSpenders} {
		t.Run(first, func(t *testing.T) {
			a, _, b := readyFixture(t, 170)
			fieldTest(t, a)
			stateFillSources(t, a, b, -1)
			p := buildOutputTracks(t, a, 170, transactionsScript, transactionsValue, locatorSpenders)
			if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "detached")); e != nil {
				t.Fatal(e)
			}
			second := transactionsScript
			if first == transactionsScript {
				second = locatorSpenders
			}
			for i, track := range []string{first, second, transactionsValue} {
				c := a.fieldRun.service
				q := retentionRequest{Action: "review", Tracks: []string{track}}
				plan, e := c.retention(t.Context(), q)
				if e != nil || len(plan.Blockers) != 0 || len(plan.Ranges) == 0 {
					t.Fatal(e, plan)
				}
				q.Action = "remove"
				q.Previous = plan.Revision
				plan, e = c.retention(t.Context(), q)
				if e != nil || !plan.Removed {
					t.Fatal(e, plan)
				}
				fieldRestart(t, a)
				book, e := p.transactionBook()
				if e != nil {
					t.Fatal(e)
				}
				files, e := os.ReadDir(p.rangesRoot())
				if e != nil || len(files) != len(book.Ranges) {
					t.Fatal("abandoned generation or lost data", e, len(files), len(book.Ranges))
				}
				if i == 2 {
					if len(files) != 0 || len(book.Spends.Runs) != 0 || len(book.Columns) != 0 {
						t.Fatal("range not released")
					}
					break
				}
				r, e := a.savedOutput(t.Context(), 9, 0, 0)
				if e != nil || r.Value == nil || *r.Value != 5000000000 || (r.Script != nil) != (i == 0 && first == locatorSpenders) || (r.Spend != nil) != (i == 0 && first == transactionsScript) {
					t.Fatal(i, track, r, e)
				}
			}
		})
	}
}

func TestTransactionsRangeWatch(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 169, transactionsScript, transactionsValue, locatorSpenders)
	before := p.transactionWatch()
	if before == nil {
		t.Skip("no directory notifications")
	}
	probe := openTxChangeWatch(p.transactionsRoot())
	if probe == nil {
		t.Skip("no named notifications")
	}
	probe.close()
	prior, err := p.transactionBook()
	if err != nil {
		t.Fatal(err)
	}
	ref, err := prior.Columns[0].ref(p, 0)
	if err != nil {
		t.Fatal(err)
	}
	path, off, _ := testTxSpan(t, p, ref.Hash, ref.From, txColumns)
	x, err := parseBlockAtTarget(columnTarget(170, b[170][:80]), b[170], "test", false)
	if err != nil {
		t.Fatal(err)
	}
	q := &locatorBatch{ID: locatorSpenders, From: 170, outputs: outputSpend}
	if err = appendLocatorBlock(&x, q); err != nil {
		t.Fatal(err)
	}
	if err = prior.Spends.append(t.Context(), p, fieldRunTrack{ID: locatorSpenders, From: 170, To: 170}, q); err != nil {
		t.Fatal(err)
	}
	if p.transactionWatch() != before {
		t.Fatal("own spend invalidated the complete saved history")
	}
	flipTxByte(t, path, off+41, 2)
	if p.transactionWatch() == before {
		t.Fatal("an unrelated write retained a stale verification epoch")
	}
	if p.checkRangeColumn(ref) == nil {
		t.Fatal("missed damaged data")
	}
}

func TestTransactionsRangesPageIntegrity(t *testing.T) {
	a, _, _ := readyFixture(t, 2)
	p := windowPin(t, a)
	w, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	var key string
	for i := 0; i < txPageEntries+2; i++ {
		data := []byte(indexDigest(i))
		key, err = w.blob(t.Context(), txColumns, outputValue, 0, 1, data)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = w.commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	v := w.book.Ranges[0]
	if len(v.Pages) != 1 || len(v.Tail) != txSlotBytes*2 {
		t.Fatal("directory page missing")
	}
	path := p.rangePath(v)
	flipTxByte(t, path, v.Pages[0].Offset+txFrameBytes+17, 1)
	if _, err = p.section(key, 0, txColumns); err == nil {
		t.Fatal("bad directory trusted")
	}
}

func TestTransactionsInterruptedSwitch(t *testing.T) {
	a, _, _ := readyFixture(t, 3)
	p := windowPin(t, a)
	ctx := t.Context()
	stage := func(from int64, commit bool) txRange {
		w, e := p.beginRangeWrite()
		if e != nil {
			t.Fatal(e)
		}
		defer w.close()
		if _, e = w.startVolume(ctx, from, from, false); e != nil {
			t.Fatal(e)
		}
		if _, e = w.blob(ctx, txColumns, outputScript, from, from, []byte("example payload")); e != nil {
			t.Fatal(e)
		}
		if e = w.flush(ctx); e != nil {
			t.Fatal(e)
		}
		if commit {
			// The catalog is durable but the release of the intent is interrupted.
			if e = p.publishTransactions(ctx, &w.book); e != nil {
				t.Fatal(e)
			}
		}
		return w.book.Ranges[len(w.book.Ranges)-1]
	}
	first := stage(0, true)
	abandoned := stage(1, false)
	if _, e := os.Stat(p.rangePath(abandoned)); e != nil {
		t.Fatal(e)
	}
	w, e := p.beginRangeWrite()
	if e != nil {
		t.Fatal(e)
	}
	defer w.close()
	if _, e = os.Stat(p.rangePath(first)); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(p.rangePath(abandoned)); !os.IsNotExist(e) {
		t.Fatal("failed to remove interrupted allocation", e)
	}
	d, e := p.volumeDirectory(first)
	if e != nil {
		t.Fatal(e)
	}
	var slots []txSlot
	for _, s := range d.entries {
		slots = append(slots, s)
	}
	if e = w.retain(ctx, first, slots); e != nil {
		t.Fatal(e)
	}
	if e = p.publishTransactions(ctx, &w.book); e != nil {
		t.Fatal(e)
	}
	// The new file is selected after publication. Recovery must only discard
	// the retired one, even after losing all in-memory state.
	next, e := p.beginRangeWrite()
	if e != nil {
		t.Fatal(e)
	}
	defer next.close()
	if _, e = os.Stat(p.rangePath(first)); !os.IsNotExist(e) {
		t.Fatal("retired file survived", e)
	}
	if _, e = os.Stat(p.rangePath(next.book.Ranges[0])); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(p.transactionsRoot(), txPendingFile)); !os.IsNotExist(e) {
		t.Fatal("intent survived", e)
	}
}

func TestTransactionsSustainedLive(t *testing.T) {
	a, _, blocks := readyFixture(t, 43)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	s := a.fieldRun.service
	p := windowPin(t, a)
	headers, e := os.ReadFile(a.headersPath)
	if e != nil {
		t.Fatal(e)
	}
	var st tableSegmentStatus
	for height := 0; height <= 43; height++ {
		if height == 8 {
			w := openTxChangeWatch(p.transactionsRoot())
			if w == nil {
				t.Skip("no named change stream")
			}
			w.close()
			s.verifyBudget = 1
		}
		st = liveCall(t, h, liveAppendBody(headers, 0, height, []string{"header", transactionsValue, transactionsScript}, st.Revision), 200)
		if st.State != "ready" || st.Through != int64(height) {
			t.Fatalf("at %d: %+v", height, st)
		}
	}
	book, e := p.transactionBook()
	if e != nil {
		t.Fatal(e)
	}
	path, off, _ := testTxSpan(t, p, book.Columns[0].Tail[0].Hash, 0, txColumns)
	rewriteSegmentSameTime(t, path, int(off+40))
	if r := liveList(t, h); len(r.Sources) != 1 || r.Sources[0].State == "ready" {
		t.Fatal("stale live prefix trusted", r)
	}
}

// Publishing the first spend in a new spending range and repacking that
// range both leave the verification on earlier, sealed ranges in place.
func TestTransactionsRangeRotation(t *testing.T) {
	a, _, _ := readyFixture(t, 2)
	p := windowPin(t, a)
	ctx := t.Context()
	makeRange := func(height int64, publish bool) txRange {
		t.Helper()
		w, err := p.beginRangeWrite()
		if err != nil {
			t.Fatal(err)
		}
		defer w.close()
		if _, err = w.startVolume(ctx, height, height, false); err != nil {
			t.Fatal(err)
		}
		if _, err = w.blob(ctx, txColumns, outputValue, height, height, []byte{byte(height), 2, 3}); err != nil {
			t.Fatal(err)
		}
		if err = w.flush(ctx); err != nil {
			t.Fatal(err)
		}
		if publish {
			if err = w.commit(ctx); err != nil {
				t.Fatal(err)
			}
		} else {
			v := w.book.Ranges[len(w.book.Ranges)-1]
			d, err := p.volumeDirectory(v)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range d.entries {
				if err = w.retain(ctx, v, []txSlot{s}); err != nil {
					t.Fatal(err)
				}
			}
		}
		return w.book.Ranges[len(w.book.Ranges)-1]
	}
	first := makeRange(0, true)
	epoch := p.transactionWatch()
	probe := openTxChangeWatch(p.transactionsRoot())
	if probe != nil {
		probe.close()
	}
	second := makeRange(1, true)
	if epoch != nil && probe != nil && p.transactionWatch() != epoch {
		t.Fatal("creating another range invalidated sealed columns")
	}
	w, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	defer w.close()
	dir, err := p.volumeDirectory(second)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range dir.entries {
		if err = w.retain(ctx, second, []txSlot{slot}); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.commit(ctx); err != nil {
		t.Fatal(err)
	}
	if epoch != nil && probe != nil && p.transactionWatch() != epoch {
		t.Fatal("rewriting another range invalidated sealed columns")
	}
	makeRange(2, false)
	again, err := p.beginRangeWrite()
	if err != nil {
		t.Fatal(err)
	}
	defer again.close()
	files, err := os.ReadDir(p.rangesRoot())
	if err != nil || len(files) != 2 || len(again.book.Ranges) != 2 || again.book.Ranges[0].filename() != first.filename() || again.book.Ranges[1].filename() == second.filename() {
		t.Fatal("partial rotation leaked or displaced a committed file", err, files)
	}
}
