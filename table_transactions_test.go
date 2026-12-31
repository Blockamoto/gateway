package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The same production run, with and without compact locator references,
// must not create either a second payload or an implicit fourth track.
func TestTransactionsOneDirectory(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprint("compact-", compact), func(t *testing.T) {
			ctx := t.Context()
			a, _, b := readyFixture(t, 170)
			h := fieldTest(t, a)
			stateFillSources(t, a, b, -1)
			ids := []string{locatorSpenders, transactionsValue, transactionsScript}
			if compact {
				ids = append(ids, locatorTransactions, locatorOutputs)
			}
			var tracks []fieldRunTrack
			for _, id := range ids {
				tracks = append(tracks, fieldSelect(t, a, id, 0, 170, false))
			}
			fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: tracks}, 200)
			job := fieldWait(t, a, func(s *fieldRunView) bool { return s.State == "complete" || s.State == "error" })
			if job.State != "complete" || len(job.Tracks) != len(tracks) {
				t.Fatal(job)
			}
			p := windowPin(t, a)
			if p.legacyTransactions {
				t.Fatal("unexpected legacy routing")
			}
			book, e := p.transactionBook()
			if e != nil || book.commonThrough() != 170 || len(book.Columns) != 1 || len(book.Spends.Runs) == 0 {
				t.Fatal(book, e)
			}
			for _, path := range []string{filepath.Join(p.programRoot(), locatorDirectory, "spenders"), filepath.Join(p.programRoot(), "utxo-v1"), locatorPath(p, locatorSpenders, "head.json"), p.segmentHeadPath(book.Columns[0].id())} {
				if _, e := os.Stat(path); !os.IsNotExist(e) {
					t.Fatal("duplicate owner", path, e)
				}
			}
			fieldRestart(t, a)
			offline := filepath.Join(a.dataDir, "offline")
			if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), offline); e != nil {
				t.Fatal(e)
			}
			var fingerprint string
			check := func() {
				t.Helper()
				seen := map[string]bool{}
				q := chainStateQuery{}
				var total uint64
				for {
					r := chainStateReply(t, h, q)
					if r.State != "ready" || !r.Derived || r.Height != 170 || r.Rows != 171 || r.Total == nil || *r.Total != 850000000000 || r.Page == nil || r.SourceHeight == nil || *r.SourceHeight != 170 {
						t.Fatal(r)
					}
					if fingerprint == "" {
						fingerprint = r.Revision
					}
					if r.Revision != fingerprint {
						t.Fatal("different secondary after replay")
					}
					q.Revision = r.Revision
					for _, m := range r.Page.Entries {
						key, e := coinKey(m.TxID, m.Vout)
						if e != nil || seen[key] || m.Amount == nil || m.Script == nil || m.Height <= 0 || !m.Coinbase && m.Height != 170 {
							t.Fatal(m, e)
						}
						seen[key] = true
						tx := stateViewTest(t, b, m.Height).Transactions[m.Tx]
						want := tx.Outputs[m.Vout]
						if m.TxID != tx.TxID || *m.Amount != want.ValueSats || *m.Script != want.ScriptPubKey {
							t.Fatal("wrong joined value", m)
						}
						total += *m.Amount
					}
					if r.Page.Next == "" {
						break
					}
					q.After = r.Page.Next
				}
				if len(seen) != 171 || total != 850000000000 {
					t.Fatal(len(seen), total)
				}
			}
			check()
			e = p.readCoins(ctx, func(d *tableStateDB, head stateHead) error {
				if d == nil || !head.Policy.positionsOnly() {
					t.Fatal(head)
				}
				it := d.db.NewIterator(nil, nil)
				defer it.Release()
				count := 0
				for it.Next() {
					if len(it.Key()) == 36 {
						if len(it.Value()) != 6 {
							t.Fatal("duplicated coin", len(it.Value()))
						}
						count++
					}
				}
				if count != 171 {
					t.Fatal(count)
				}
				batch, e := newStateBatch(d.db, head, head.Policy)
				if e != nil {
					return e
				}
				if e = batch.rewind(ctx); e != nil {
					return e
				}
				if batch.head.tip().Height != 169 || batch.head.tip().Rows != 169 {
					t.Fatal(batch.head.tip())
				}
				k, _ := coinKey(stateViewTest(t, b, 9).Transactions[0].TxID, 0)
				v, e := batch.read(k)
				if e != nil || len(v) != 6 || binary.LittleEndian.Uint32(v) != 9 {
					t.Fatal("prior coin", v, e)
				}
				return it.Error()
			})
			if e != nil {
				t.Fatal(e)
			}
			// Simulate a crash after primary publication, before membership
			// is written. No local bodies are present on this rebuild.
			if e = os.Rename(statePath(p), filepath.Join(a.dataDir, "first-state")); e != nil {
				t.Fatal(e)
			}
			buildOutputTracks(t, a, 170, ids...)
			check()
			raw, e := os.ReadFile(p.transactionsPath())
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(p.transactionsPath(), bytes.Replace(raw, []byte("Revision"), []byte("Revisiox"), 1), 0600); e != nil {
				t.Fatal(e)
			}
			if r := chainStateReply(t, h, chainStateQuery{}); r.State != "unavailable" || r.Page != nil {
				t.Fatal("served after directory damage", r)
			}
		})
	}
}

func TestTransactionsCommonCoverage(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	buildOutputTracks(t, a, 170, locatorSpenders)
	p := buildOutputTracks(t, a, 100, transactionsValue)
	if _, e := os.Stat(statePath(p)); !os.IsNotExist(e) {
		t.Fatal("state allocated for incomplete selection")
	}
	buildOutputTracks(t, a, 170, transactionsScript)
	report := chainStateReply(t, h, chainStateQuery{})
	if report.State != "ready" || !report.Derived || report.Height != 100 || report.Current || report.Rows != 100 || report.Page == nil {
		t.Fatal(report)
	}
	id := stateViewTest(t, b, 9).Transactions[0].TxID
	n := uint32(0)
	m := a.coinReport(t.Context(), &coinRequest{TxID: id, Vout: &n})
	if m.Match == nil || m.Match.Status != "unspent" || m.Height != 100 || m.Match.Amount == nil || *m.Match.Amount != 5000000000 {
		t.Fatal(m)
	}
	buildOutputTracks(t, a, 170, transactionsValue)
	m = a.coinReport(t.Context(), &coinRequest{TxID: id, Vout: &n})
	if m.Match == nil || m.Match.Status != "absent" || m.Height != 170 || m.Rows != 171 {
		t.Fatal(m)
	}
}

func TestTransactionsValueReadChecks(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 170, transactionsValue, transactionsScript, locatorSpenders)
	if e := p.pinTransactions(); e != nil {
		t.Fatal(e)
	}
	r := transactionReader{pin: p, cache: &a.fieldRun.service.transactions}
	check := func(ctx context.Context, c currentCoin, vout uint32, expect uint64) {
		t.Helper()
		x, e := r.amount(ctx, c, vout)
		if e != nil || x != expect {
			t.Fatal(c, vout, x, e)
		}
	}
	check(t.Context(), currentCoin{Height: 9}, 0, 5000000000)
	check(t.Context(), currentCoin{Height: 170, Tx: 1}, 1, 4000000000)
	if _, e := r.amount(t.Context(), currentCoin{Height: 170, Tx: 1}, 2); e == nil {
		t.Fatal("alias")
	}
	head := p.book.Columns[0]
	p.live = head.Live != ""
	ref, e := r.cache.at(t.Context(), &head, p, 170)
	if e != nil {
		t.Fatal(e)
	}
	dir := r.cache.dir(ref)
	if dir == nil {
		t.Fatal("no fast read path")
	}
	file, offset, _ := testTxSpan(t, p, ref.Hash, ref.From, txColumns)
	flipTxByte(t, file, offset+int64(dir.pages[dir.starts[170-ref.From]].values), 1)
	if _, e = r.amount(t.Context(), currentCoin{Height: 170, Tx: 1}, 1); e == nil {
		t.Fatal("unverified input amount")
	}
}

func TestTransactionsRetireEarlierSelection(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	mux := fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := windowPin(t, a)
	old := fieldSelect(t, a, coinTrack, 0, 170, true)
	old.Amounts, old.Scripts = true, true
	fieldPost(t, mux, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{old}}, 409)
	if _, e := os.Stat(statePath(p)); !os.IsNotExist(e) {
		t.Fatal("old selection created native state", e)
	}
	v := fieldRunView{State: "paused", ID: randomRequestID(), Store: fieldStoreKey(p)}
	v.Tracks = append(v.Tracks, fieldRunProgress{fieldRunTrack: old})
	for _, id := range []string{locatorTransactions, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript} {
		v.Tracks = append(v.Tracks, fieldRunProgress{fieldRunTrack: fieldSelect(t, a, id, 0, 170, true)})
	}
	if err := saveFieldIntent(a.dataDir, v); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		fieldRestart(t, a)
		paused := a.fieldRun.snapshot()
		if paused.State != "paused" || len(paused.Tracks) != 5 || paused.ID != v.ID {
			t.Fatal("did not restore the approved selection", paused)
		}
		for _, tr := range paused.Tracks {
			if tr.ID == coinTrack || !tr.Follow {
				t.Fatal("unexpected restored track", tr)
			}
		}
	}
	fieldPost(t, mux, fieldRunRequest{Action: "resume", Previous: v.ID}, 200)
	fieldWait(t, a, func(job *fieldRunView) bool { return job.State == "following" && len(job.Tracks) == 5 })
	if r := a.coinReport(t.Context(), nil); r.State != "ready" || !r.Derived || r.Rows != 171 || r.Height != 170 {
		t.Fatal(r)
	}
	if err := p.pinTransactions(); err != nil {
		t.Fatal(err)
	}
	target, e := a.openBlockHashesLocked()
	if e != nil {
		t.Fatal(e)
	}
	defer target.close()
	id := stateViewTest(t, b, 170).Transactions[1].TxID
	m := coinLookup{TxID: id, Vout: 1}
	pos := currentCoin{Height: 170, Tx: 1}
	if e = p.hydrate(t.Context(), target, &m, &pos); e != nil {
		t.Fatal(e)
	}
	m.TxID = id[:63] + "0"
	if m.TxID == id {
		m.TxID = id[:63] + "1"
	}
	if e = p.hydrate(t.Context(), target, &m, &pos); e == nil {
		t.Fatal("accepted a prefix without the full key")
	}
}

func TestTransactionsMixedStores(t *testing.T) {
	a, _, _ := readyFixture(t, 0)
	p := windowPin(t, a)
	for _, dir := range []string{p.transactionsRoot(), filepath.Join(p.programRoot(), "utxo-v1")} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := a.pinTableStoreLocked(); e == nil {
		t.Fatal("ignored a conflicting store")
	}
}

func TestTransactionsReplayReusesOnlyOneRevision(t *testing.T) {
	a, _, b := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	p := buildOutputTracks(t, a, 170, locatorTransactions, locatorSpenders)
	var w replayKeys
	for _, id := range []string{locatorTransactions, locatorSpenders} {
		h, e := readLocatorHead(p, id)
		if e != nil || len(h.Runs) == 0 {
			t.Fatal(id, e)
		}
		for _, span := range [][2]int64{{0, 0}, {1, 7}, {9, 40}, {41, 168}, {169, 170}, {0, 170}} {
			got, want := map[string]int{}, map[string]int{}
			collect := func(dst map[string]int) func(int64, []byte) error {
				return func(n int64, k []byte) error {
					if n < span[0] || n > span[1] || len(k) != locatorRecordWidth(id) {
						t.Fatalf("%s at %d outside %v", id, n, span)
					}
					dst[string(k)]++
					return nil
				}
			}
			if err := h.visitStoredRange(t.Context(), p, span[0], span[1], collect(want)); err != nil {
				t.Fatal(err)
			}
			if err := w.visit(t.Context(), p, h, span[0], span[1], 170, collect(got)); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(want) || w.through < span[1] || w.revision != h.Revision || w.id != id {
				t.Fatal(id, span, len(got), len(want), w.through)
			}
			for k, n := range want {
				if got[k] != n {
					t.Fatal("different replay links", span)
				}
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if e := w.visit(ctx, p, h, 0, 170, 170, nil); e != context.Canceled {
			t.Fatal(e)
		}
		// An already authenticated range can serve a second batch. Once
		// the source revision changes it must reopen the actual file.
		file, _, _ := testLocatorSpan(t, p, id, h.Runs[0])
		moved := filepath.Join(a.dataDir, "detached-"+id)
		if e := os.Rename(file, moved); e != nil {
			t.Fatal(e)
		}
		rows := 0
		visit := func(int64, []byte) error { rows++; return nil }
		if e := w.visit(t.Context(), p, h, 0, 170, 170, visit); e != nil || rows == 0 {
			t.Fatalf("cached %s: %d %v", id, rows, e)
		}
		h.Revision = indexDigest([]string{h.Revision, "changed"})
		if e := w.visit(t.Context(), p, h, 0, 170, 170, visit); e == nil || w.id != "" {
			t.Fatal("stale keys accepted")
		}
		if e := os.Rename(moved, file); e != nil {
			t.Fatal(e)
		}
	}
}

func TestRC12AmountReadsStayChecked(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	p := buildOutputTracks(t, a, 170, transactionsValue, transactionsScript, locatorSpenders)
	if err := p.pinTransactions(); err != nil {
		t.Fatal(err)
	}
	r := transactionReader{pin: p, cache: &a.fieldRun.service.transactions}
	b := stateBatch{source: &r}
	at := currentCoin{Height: 170, Tx: 1}
	read := func() {
		t.Helper()
		if got, err := r.amount(t.Context(), at, 1); err != nil || got != 4000000000 {
			t.Fatal(got, err)
		}
	}
	read()
	ref, err := r.cache.at(t.Context(), &p.book.Columns[0], p, 170)
	if err != nil {
		t.Fatal(err)
	}
	dir := r.cache.dir(ref)
	if dir == nil {
		t.Fatal("missing amount directory")
	}
	path, start, _ := testTxSpan(t, p, ref.Hash, ref.From, txColumns)
	var borrowed *os.File
	err = b.withAmountFiles(func() error {
		for range 4 {
			read()
		}
		if len(r.files.byID) != 1 {
			t.Fatal("expected a single file")
		}
		for _, entry := range r.files.byID {
			borrowed = entry.file
		}
		// An open file is not a cached amount. Mutating a previously read
		// page must fail the next input's digest check.
		flipTxByte(t, path, start+int64(dir.pages[dir.starts[170-ref.From]].values), 1)
		_, err := r.amount(t.Context(), at, 1)
		return err
	})
	if !errors.Is(err, errTableSegmentDamage) || r.files != nil {
		t.Fatal("damage allowed", err)
	}
	if err = borrowed.Close(); !errors.Is(err, os.ErrClosed) {
		t.Fatal("open handle after error", err)
	}
}

func TestRC12AmountFileLifetime(t *testing.T) {
	a, _, _ := readyFixture(t, 1)
	p := windowPin(t, a)
	if e := p.pinTransactions(); e != nil {
		t.Fatal(e)
	}
	if e := os.MkdirAll(p.rangesRoot(), 0700); e != nil {
		t.Fatal(e)
	}
	var parts []txRange
	for i := range amountFileLimit + 1 {
		v := newTxRange(int64(i), int64(i))
		h := v.header()
		if e := os.WriteFile(p.rangePath(v), h[:], 0600); e != nil {
			t.Fatal(e)
		}
		parts = append(parts, v)
	}
	b := stateBatch{source: &transactionReader{pin: p}}
	for _, cancel := range []bool{false, true} {
		var handles []*os.File
		err := b.withAmountFiles(func() error {
			w := b.source.files
			for i, v := range parts {
				if i == amountFileLimit {
					// Bring the first entry to the front, evict the second.
					if f, e := w.open(p, parts[0]); e != nil || f != handles[0] {
						t.Fatal("warm read", e)
					}
				}
				f, e := w.open(p, v)
				if e != nil {
					return e
				}
				handles = append(handles, f)
				if len(w.byID) > amountFileLimit {
					t.Fatal("unbounded opens")
				}
			}
			if e := handles[1].Close(); !errors.Is(e, os.ErrClosed) {
				t.Fatal("missed eviction", e)
			}
			if _, e := handles[0].Stat(); e != nil {
				t.Fatal("evicted a recent part", e)
			}
			if cancel {
				return context.Canceled
			}
			return nil
		})
		if cancel && !errors.Is(err, context.Canceled) || !cancel && err != nil || b.source.files != nil {
			t.Fatal("handle lifetime", err)
		}
		for _, file := range handles {
			if err = file.Close(); !errors.Is(err, os.ErrClosed) {
				t.Fatal("open handle", err)
			}
		}
	}
	// Reopening the selected part at publication must detect a damaged
	// generation header, even if no further reads are attempted.
	err := b.withAmountFiles(func() error {
		if _, e := b.source.files.open(p, parts[0]); e != nil {
			return e
		}
		flipTxByte(t, p.rangePath(parts[0]), 0, 1)
		return nil
	})
	if !errors.Is(err, errTableSegmentDamage) {
		t.Fatal("accepted a changed file", err)
	}
}
