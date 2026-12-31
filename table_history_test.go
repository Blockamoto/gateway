package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func historyCall(t *testing.T, h http.Handler, q historyRequest, want int) historyReview {
	t.Helper()
	b, _ := json.Marshal(q)
	w := indexInterfaceCall(h, "POST", historyRoute, string(b))
	var result historyReview
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || want == 200 && (json.Unmarshal(w.Body.Bytes(), &result) != nil || !recipeStoreHashValid(result.Review)) {
		t.Fatalf("history %s: %d %s", q.Action, w.Code, w.Body.String())
	}
	return result
}
func TestHistoryProtection(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprint("split-", split), func(t *testing.T) {
			ctx := t.Context()
			a, _, blocks := readyFixture(t, 170)
			h := fieldTest(t, a)
			stateFillSources(t, a, blocks, -1)
			review := historyRequest{Action: "review"}
			fresh := historyCall(t, h, review, 200)
			if fresh.Prune || fresh.Question.Default || fresh.Blocked == "" {
				t.Fatal(fresh)
			}
			on, off, one := true, false, uint64(1)
			if w := indexInterfaceCall(h, "GET", historyRoute, ""); w.Code != 405 {
				t.Fatal(w.Code)
			}
			historyCall(t, h, historyRequest{Action: "apply", Review: fresh.Review, Prune: &on}, 400)
			c := historyCall(t, h, historyRequest{Action: "choose", Review: fresh.Review, Prune: &on}, 200)
			if !c.Prune || c.Review == fresh.Review {
				t.Fatal(c)
			}
			historyCall(t, h, historyRequest{Action: "apply", Review: c.Review, Prune: &on, Discard: &one}, 409)
			if split {
				buildOutputTracks(t, a, 170, transactionsValue)
				if v := historyCall(t, h, review, 200); v.Blocked == "" || v.Eligible != 0 {
					t.Fatal(v)
				}
				buildOutputTracks(t, a, 170, locatorSpenders, transactionsScript)
			} else {
				buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript, locatorOutputs, locatorTransactions)
			}
			// Share the same physical generation with two unrelated owners.
			// Pruning output history cannot detach their receipts or payloads.
			var bystander []tableSegmentHead
			for _, fields := range [][]string{{"header"}, {"header", "transactions.version", "inputs.sequence"}} {
				st := createSegment(t, h, 9, 11, fields)
				st = segmentCall(t, h, st.step("advance"), 200)
				if st.State != "ready" {
					t.Fatal(st)
				}
				p := windowPin(t, a)
				p.live = false
				other, err := p.readHead(st.ID)
				if err != nil || !other.rangeColumns() || other.transactionColumns() {
					t.Fatal(err, other)
				}
				bystander = append(bystander, other)
			}
			p := windowPin(t, a)
			orig := currentReply(t, h, "")
			if orig.Height != 170 {
				t.Fatal(orig)
			}
			if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); e != nil {
				t.Fatal(e)
			}
			c = historyCall(t, h, review, 200)
			if !c.Prune || c.Blocked != "" || c.Through != 0 || c.Eligible != 0 || c.Saved != 170 {
				t.Fatal(c)
			}
			fail := historyRequest{Action: "apply", Review: c.Review, Prune: &on, Discard: &one}
			historyCall(t, h, fail, 409)
			r := resizeUndoTest(t, h, orig, 1, 169, 200)
			if v := historyCall(t, h, review, 200); v.Through != 169 || v.Eligible != 0 {
				t.Fatal(v)
			}
			resizeUndoTest(t, h, r, 0, 1, 200)
			historyCall(t, h, fail, 409)
			c = historyCall(t, h, review, 200)
			if c.Eligible != 1 || c.Through != 170 || c.Rows != 171 {
				t.Fatal(c)
			}
			before, e := p.transactionBook()
			if e != nil {
				t.Fatal(e)
			}
			q := historyRequest{Action: "apply", Review: c.Review, Prune: &on, Discard: &one}
			c = historyCall(t, h, q, 200)
			if c.Removed != 1 || c.Eligible != 0 || c.Review == q.Review {
				t.Fatal(c)
			}
			historyCall(t, h, q, 409)
			after, e := p.transactionBook()
			if e != nil || len(before.Ranges) == 0 || after.Ranges[0].filename() == before.Ranges[0].filename() {
				t.Fatal("range was not replaced", e)
			}
			if _, e = os.Stat(p.rangePath(before.Ranges[0])); !os.IsNotExist(e) {
				t.Fatal("old file retained", e)
			}
			check := func() {
				t.Helper()
				pin := windowPin(t, a)
				if err := pin.pinTransactions(); err != nil {
					t.Fatal(err)
				}
				for _, saved := range bystander {
					finite := pin
					finite.live = false
					cur, err := finite.readHead(saved.id())
					if err != nil || cur.Checksum != saved.Checksum {
						t.Fatal("unrelated receipt changed", err)
					}
					set, ref, err := cur.openChunk(ctx, finite, 0)
					if err != nil || set.meta.From != 9 || ref.To != 11 || fixtureBlob(t, finite, ref.Hash).path != finite.rangePath(after.Ranges[0]) {
						t.Fatal("unrelated field lost after pruning", err)
					}
					if _, err = set.verifyLocked(ctx, a); err != nil {
						t.Fatal(err)
					}
				}
				reader := transactionReader{pin: pin, cache: &a.fieldRun.service.transactions}
				for _, n := range []int64{1, 10, 11, 9} {
					val, err := reader.amount(ctx, currentCoin{Height: n}, 0)
					if n != 9 && (err != nil || val != 5000000000) || n == 9 && err == nil {
						t.Fatalf("amount at %d: %d %v", n, val, err)
					}
				}
				v, e := a.savedOutput(ctx, 9, 0, 0)
				if e != nil || v.Pruned != outputValue|outputScript || v.State != "spent" || v.Value != nil || v.Script != nil || v.Spend == nil {
					t.Fatalf("pruned %+v %v", v, e)
				}
				v, e = a.savedOutput(ctx, 0, 0, 0)
				if e != nil || v.Pruned != 0 || v.Value == nil || v.State != "excluded" {
					t.Fatalf("excluded %+v %v", v, e)
				}
				var seen int
				query := chainStateQuery{}
				for {
					page := chainStateReply(t, h, query)
					if page.Rows != orig.Rows || page.Total == nil || *page.Total != *orig.Total || page.Page == nil {
						t.Fatal(page)
					}
					for _, coin := range page.Page.Entries {
						tx := stateViewTest(t, blocks, coin.Height).Transactions[coin.Tx]
						o := tx.Outputs[coin.Vout]
						if tx.TxID != coin.TxID || coin.Amount == nil || coin.Script == nil || *coin.Amount != o.ValueSats || *coin.Script != o.ScriptPubKey {
							t.Fatal(coin)
						}
						seen++
					}
					if page.Page.Next == "" {
						break
					}
					query.After = page.Page.Next
					query.Revision = page.Revision
				}
				if seen != 171 {
					t.Fatal(seen)
				}
			}
			check()
			fieldRestart(t, a)
			h = fieldTest(t, a)
			check()
			c = historyCall(t, h, review, 200)
			if !c.Prune || c.Removed != 1 {
				t.Fatal(c)
			}
			c = historyCall(t, h, historyRequest{Action: "choose", Review: c.Review, Prune: &off}, 200)
			if c.Prune || c.Removed != 1 {
				t.Fatal(c)
			}
			check()
		})
	}
}
func TestHistoryHoles(t *testing.T) {
	for _, n := range []int{1, 2, 7, 8, 9, 127, 170, 25000} {
		for _, step := range []int{1, 3, 16, 255, 4096} {
			s := bitcoinFieldSet{outputs: make([]bitcoinOutputRecord, n)}
			for j := 0; j < n; j += step {
				s.pruneAt(j)
			}
			raw := appendHoles(nil, s.pruned)
			for _, sample := range [][]byte{raw, raw[:len(raw)-1], {2}, {0, 0}, {1, 0}} {
				c := columnReader{b: sample}
				r := bitcoinFieldSet{outputs: s.outputs}
				if r.readHoles(&c) != bytes.Equal(sample, raw) {
					t.Fatal(n, step)
				}
				if bytes.Equal(sample, raw) && !bytes.Equal(r.pruned, s.pruned) {
					t.Fatal(n, step)
				}
			}
		}
	}
}
func TestHistoryCanceled(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	p := windowPin(t, a)
	resizeUndoTest(t, h, currentReply(t, h, ""), 0, 170, 200)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	e := p.readCoins(t.Context(), func(db *tableStateDB, h stateHead) error { _, e := prepareHistory(ctx, db, h); return e })
	if e != context.Canceled {
		t.Fatal(e)
	}
}

func TestHistorySparseValueReads(t *testing.T) {
	a, _, _ := readyFixture(t, 170)
	fieldTest(t, a)
	p := windowPin(t, a)
	p.book = nil
	ctx := t.Context()
	for _, dense := range []bool{false, true} {
		s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(1, 2, columnMask("outputs.value_sats")|columnMask("outputs.script_pubkey"))}
		for range 2 {
			s.headers = append(s.headers, bitcoinHeaderRecord{TxCount: 1030, Start: [5]uint32{uint32(len(s.transactions)), 0, uint32(len(s.outputs))}})
			for i := range 1030 {
				count := uint32(2 + i%3)
				tx := bitcoinTxRecord{OutputCount: count, OutputStart: uint32(len(s.outputs))}
				s.transactions = append(s.transactions, tx)
				for range count {
					s.outputs = append(s.outputs, bitcoinOutputRecord{})
					s.amounts = append(s.amounts, uint64(len(s.amounts)))
				}
			}
		}
		for i := range s.outputs {
			if i == 10 || dense && i%5 != 0 {
				s.pruneAt(i)
			}
		}
		raw, e := s.encodeColumns()
		if e != nil {
			t.Fatal(e)
		}
		ref, e := p.writeColumnChunk(ctx, s, raw, true)
		if e != nil || ref.Shape != "" {
			t.Fatal(e)
		}
		var cache transactionCache
		cache.remember(ref, s)
		d := cache.dir(ref)
		if d == nil || d.dense != dense {
			t.Fatal("accelerator missing", dense)
		}
		for _, i := range []int{0, 3, 1023, 1024, 1029, 1030, 2053, 2054, 2059} {
			tx := s.transactions[i]
			for j := range tx.OutputCount {
				n := int(tx.OutputStart + j)
				val, e := d.amount(ctx, p, ref, currentCoin{Height: 1 + int64(i/1030), Tx: i % 1030}, j, nil)
				if s.prunedAt(n) && e != errPrunedOutput || !s.prunedAt(n) && (e != nil || val != uint64(n)) {
					t.Fatal(i, j, n, dense, val, e)
				}
			}
		}
	}
}

// A count and total can both remain correct when two outputs have equal
// value. The protected creation keys must also agree with the saved index.
func TestHistoryProtectedIdentity(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	buildOutputTracks(t, a, 170, locatorSpenders, transactionsValue, transactionsScript)
	resizeUndoTest(t, h, currentReply(t, h, ""), 0, 170, 200)
	p := windowPin(t, a)
	if e := p.pinTransactions(); e != nil {
		t.Fatal(e)
	}
	var plan *historyPlan
	if err := p.readCoins(t.Context(), func(db *tableStateDB, head stateHead) error {
		var e error
		plan, e = prepareHistory(t.Context(), db, head)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if err := plan.verifyIdentities(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if len(plan.pins[9]) != 0 || len(plan.pins[10]) != 1 {
		t.Fatal("missing test coins")
	}
	plan.pins[9], plan.pins[10] = plan.pins[10], nil
	if err := plan.verifyIdentities(t.Context(), p); err == nil {
		t.Fatal("accepted an incorrect protected outpoint with equal value")
	}
}

func TestHistoryWhileFollowing(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	fieldHeaders(t, a, headers, 169)
	cmd := fieldRunRequest{Action: "start"}
	for _, id := range []string{locatorSpenders, transactionsValue, transactionsScript} {
		cmd.Tracks = append(cmd.Tracks, fieldSelect(t, a, id, 0, 169, true))
	}
	fieldPost(t, h, cmd, 200)
	live := func(at int64) *fieldRunView {
		return fieldWait(t, a, func(v *fieldRunView) bool {
			return v.State == "following" && currentReply(t, h, "").Height == at
		})
	}
	run := live(169).ID
	review := historyRequest{Action: "review"}
	first := historyCall(t, h, review, 200)
	on, one := true, uint64(1)
	stale := historyCall(t, h, historyRequest{Action: "choose", Review: first.Review, Prune: &on}, 200)
	if !stale.Prune || stale.Eligible != 0 {
		t.Fatal(stale)
	}
	fieldHeaders(t, a, headers, 170)
	if live(170).ID != run {
		t.Fatal("run changed")
	}
	historyCall(t, h, historyRequest{Action: "apply", Review: stale.Review, Prune: &on, Discard: &one}, 409)
	resizeUndoTest(t, h, currentReply(t, h, ""), 0, 170, 200)
	confirmed := historyCall(t, h, review, 200)
	if !confirmed.Prune || confirmed.Eligible != 1 {
		t.Fatal(confirmed)
	}
	changed := historyCall(t, h, historyRequest{Action: "apply", Review: confirmed.Review, Prune: &on, Discard: &one}, 200)
	if changed.Removed != 1 || changed.Eligible != 0 || live(170).ID != run {
		t.Fatal(changed)
	}
	data, err := a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || data.Spend == nil || data.Pruned != outputValue|outputScript {
		t.Fatal(data, err)
	}
	if s := currentReply(t, h, ""); !s.Current || s.Rows != 171 {
		t.Fatal(s)
	}
}
