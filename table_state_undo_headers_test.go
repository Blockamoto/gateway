package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The selected tip can land inside a column, not just at its end.
// A header which disappeared with the spend must never be used as
// selected coverage. It still authenticates the original column receipt.
func TestStateUndoInsideSavedChunk(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprint("compact-", compact), func(t *testing.T) {
			ctx := t.Context()
			a, _, blocks := readyFixture(t, 170)
			handler := fieldTest(t, a)
			stateFillSources(t, a, blocks, -1)
			headers, e := os.ReadFile(a.headersPath)
			if e != nil {
				t.Fatal(e)
			}
			tracks := []string{locatorSpenders, transactionsValue, transactionsScript}
			all := append([]string{}, tracks...)
			if compact {
				all = append(all, locatorTransactions, locatorOutputs)
			}
			p := buildOutputTracks(t, a, 170, all...)
			initial := currentReply(t, handler, "")
			if !initial.Current || initial.Depth != 170 {
				t.Fatal(initial)
			}
			if e = os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "detached")); e != nil {
				t.Fatal(e)
			}
			original, e := os.ReadFile(p.transactionsPath())
			if e != nil {
				t.Fatal(e)
			}
			// Drop only the auxiliary keys, reproducing the old RC11 layout.
			d, e := openTableState(ctx, p, true)
			if e != nil {
				t.Fatal(e)
			}
			for i := int64(1); i <= 170; i++ {
				if e = d.db.Delete(undoHeaderKey(i), nil); e != nil {
					t.Fatal(e)
				}
			}
			if e = d.close(); e != nil {
				t.Fatal(e)
			}
			if r := currentReply(t, handler, ""); r.Revision != initial.Revision {
				t.Fatal(r)
			}
			if e = p.readCoins(ctx, func(d *tableStateDB, h stateHead) error {
				if _, e := d.db.Get(undoHeaderKey(170), nil); e == nil {
					t.Fatal("status read created recovery data")
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			buildOutputTracks(t, a, 170, tracks...)
			if r := currentReply(t, handler, ""); r.Revision != initial.Revision {
				t.Fatal("upgrading changed checkpoint", r)
			}
			fieldHeaders(t, a, headers, 165)
			if r := currentReply(t, handler, ""); r.State != "recovery" || r.UndoReview != "" {
				t.Fatal(r)
			}
			if _, e := a.savedOutput(ctx, 9, 0, 0); e == nil {
				t.Fatal("spent answer before recovery")
			}
			buildOutputTracks(t, a, 165, tracks...)
			fieldRestart(t, a)
			check := func(tip int) {
				t.Helper()
				n := uint32(0)
				id := stateViewTest(t, blocks, 9).Transactions[0].TxID
				hits, status, e := a.locatorSearch(ctx, locatorSpenders, id, &n)
				if e != nil || len(hits) != 0 || len(status.Coverage) != 1 || status.Coverage[0] != (bitcoinSpan{0, int64(tip)}) {
					t.Fatal("incorrect detached Spends range", hits, status, e)
				}
				inventory, e := a.locatorInventory(ctx)
				if e != nil {
					t.Fatal(e)
				}
				for _, v := range inventory {
					if v.ID == locatorSpenders && (v.State != "ready" || len(v.Permanent) != 1 || v.Permanent[0].To != int64(tip)) {
						t.Fatal("inventory claimed detached history", v)
					}
				}
				row, e := a.savedOutput(ctx, 9, 0, 0)
				if e != nil || row.State != "unspent" || row.Spend != nil || row.Through == nil || *row.Through != int64(tip) || row.Value == nil || *row.Value != 5000000000 || row.Script == nil {
					t.Fatal("future spend affected earlier output", row, e)
				}
				tail, e := a.savedOutput(ctx, int64(tip), 0, 0)
				if e != nil || tail.Value == nil || tail.Script == nil || *tail.Value != 5000000000 {
					t.Fatal(tail, e)
				}
				q := chainStateQuery{}
				keys := map[string]bool{}
				for {
					r := chainStateReply(t, handler, q)
					if r.State != "ready" || r.Page == nil || !r.Current || r.Height != int64(tip) || r.SourceHeight == nil || *r.SourceHeight != int64(tip) || r.Rows != uint64(tip) || r.Depth != int64(tip) || r.Total == nil || *r.Total != uint64(tip)*5000000000 {
						t.Fatal(r)
					}
					for _, entry := range r.Page.Entries {
						if entry.Height < 1 || entry.Height > int64(tip) || keys[entry.TxID] || entry.Amount == nil || *entry.Amount != 5000000000 || entry.Script == nil {
							t.Fatal(entry)
						}
						tx := stateViewTest(t, blocks, entry.Height).Transactions[0]
						if entry.TxID != tx.TxID || *entry.Script != tx.Outputs[0].ScriptPubKey {
							t.Fatal("wrong restored coin", entry)
						}
						keys[entry.TxID] = true
					}
					if r.Page.Next == "" {
						break
					}
					q.After, q.Revision = r.Page.Next, r.Revision
				}
				if len(keys) != tip {
					t.Fatal(len(keys), tip)
				}
			}
			check(165)
			// An altered detached header cannot serve a column or make the
			// detached spend searchable. Normal earlier chunks are independent.
			d, e = openTableState(ctx, p, true)
			if e != nil {
				t.Fatal(e)
			}
			old, e := d.db.Get(undoHeaderKey(170), nil)
			if e != nil || !bytes.Equal(old, headers[170*80:171*80]) {
				t.Fatal("missing receipt header", e)
			}
			bad := bytes.Clone(old)
			bad[75] ^= 1
			if e = d.db.Put(undoHeaderKey(170), bad, nil); e != nil {
				t.Fatal(e)
			}
			if e = d.close(); e != nil {
				t.Fatal(e)
			}
			coin := stateViewTest(t, blocks, 165).Transactions[0].TxID
			query := fmt.Sprintf(`{"txid":%q,"vout":0}`, coin)
			if r := currentReply(t, handler, query); r.State != "unavailable" || r.Match.Status != "unknown" {
				t.Fatal("damaged receipt accepted", r)
			}
			if _, e = a.savedOutput(ctx, 9, 0, 0); e == nil {
				t.Fatal("unchecked detached spend accepted")
			}
			d, e = openTableState(ctx, p, true)
			if e != nil {
				t.Fatal(e)
			}
			if e = d.db.Put(undoHeaderKey(170), old, nil); e != nil {
				t.Fatal(e)
			}
			if e = d.close(); e != nil {
				t.Fatal(e)
			}
			fieldHeaders(t, a, headers, 169)
			buildOutputTracks(t, a, 169, tracks...)
			check(169)
			fieldHeaders(t, a, headers, 170)
			buildOutputTracks(t, a, 170, tracks...)
			final := currentReply(t, handler, "")
			if final.Revision != initial.Revision || !final.Current || final.Rows != initial.Rows || final.Depth != 170 || final.Total == nil || *final.Total != *initial.Total {
				t.Fatal(final)
			}
			if row, e := a.savedOutput(ctx, 9, 0, 0); e != nil || row.State != "spent" || row.Spend == nil || row.Spend.Height != 170 {
				t.Fatal(row, e)
			}
			if got, e := os.ReadFile(p.transactionsPath()); e != nil || !bytes.Equal(got, original) {
				t.Fatal("recovery changed the catalog", e)
			}
		})
	}
}
