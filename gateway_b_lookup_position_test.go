package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestBLookupPosition(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	id, other := indexDigest("source"), indexDigest("payload-only")
	claim := `{"txid":"` + other + `","amount":"7"}`
	// Rows at sparse positions are deliberately interleaved, including a
	// different collection and a user message whose txid is not its source.
	publishBLookupTest(t, a, e, s, blocks[1], func(r *bTrackResult) {
		r.TransactionCount = 8
		r.Transactions = []bTrackTransaction{{Index: 1, ID: other, Inputs: 1, Outputs: 1}, {Index: 7, ID: id, Inputs: 2, Outputs: 3}}
		row := func(tx int, source, bottle string, value any) bTrackRow {
			f := make(map[string]json.RawMessage)
			for k, v := range r.Rows[0].Fields {
				f[k] = v
			}
			for k, v := range map[string]any{"tx_index": tx, "txid": source, "bottle": bottle, "value": value} {
				f[k], _ = json.Marshal(v)
			}
			return bTrackRow{Tx: &tx, Fields: f}
		}
		rows := []bTrackRow{row(7, id, "transactions", claim), row(1, other, "transactions", "unrelated"), row(7, id, "transactions", uint64(18446744073709551615)), row(7, id, "ids", id), row(7, id, "transactions", "000001")}
		one, two := 1, 2
		rows[2].Output = &two
		rows[2].Fields["output_index"] = json.RawMessage("2")
		rows[4].Input, rows[4].Item = &one, &two
		rows[4].Fields["input_index"] = json.RawMessage("1")
		rows[4].Fields["item_index"] = json.RawMessage("2")
		rows[4].Fields["token_index"] = json.RawMessage("3")
		r.Rows = rows
	})
	// The lookup must remain self-contained even when no block is available.
	a.indexRunSourceBlock = func(context.Context, blockTarget, string) (blockView, error) {
		t.Fatal("fetched raw block")
		return blockView{}, nil
	}
	base := "/api/v1/index/lookup?index=" + e.ID + "&revision=" + e.Revision + "&bottle=transactions"
	call := func(suffix string, code int) bLookupResult {
		t.Helper()
		w := indexInterfaceCall(http.HandlerFunc(a.handleBLookup), "GET", base+suffix, "")
		var got bLookupResult
		if w.Code != code || code == 200 && json.Unmarshal(w.Body.Bytes(), &got) != nil || code != 200 && strings.Contains(w.Body.String(), `"matches"`) {
			t.Fatalf("%s: %d %s", suffix, w.Code, w.Body.String())
		}
		return got
	}
	hits := call("&field=@source_txid&distinct=transaction&value="+id, 200)
	if hits.Total != 1 || len(hits.Matches) != 1 || !recipeStoreHashValid(hits.Matches[0].Unit) {
		t.Fatal(hits)
	}
	hit := hits.Matches[0]
	pos := fmt.Sprintf("&position_height=%d&position_tx=%d&position_txid=%s&position_hash=%s&position_unit=%s", hit.Height, *hit.TxIndex, hit.TxID, hit.Hash, hit.Unit)
	first := call(pos+"&limit=1", 200)
	if first.Total != 3 || first.Covered != 1 || first.Missing != 0 || first.From != 1 || first.To != 1 || len(first.Matches) != 1 || first.Matches[0].Value != claim || first.Matches[0].TxID != id || first.Matches[0].Unit != hit.Unit || first.Matches[0].Row != 0 || first.Built != 0 {
		t.Fatal(first)
	}
	// An unrelated publication in this same pack must not change the pin.
	publishBLookupTest(t, a, e, s, blocks[0], nil)
	next := call(pos+"&limit=2&offset=1&snapshot="+first.Snapshot, 200)
	if next.Total != 3 || len(next.Matches) != 2 || next.Snapshot != first.Snapshot {
		t.Fatal(next)
	}
	amount, item := next.Matches[0], next.Matches[1]
	if amount.Value != "18446744073709551615" || amount.Row != 2 || amount.OutputIndex == nil || *amount.OutputIndex != 2 || amount.TxIndex == nil || *amount.TxIndex != 7 || item.Row != 4 || item.Value != "000001" || item.InputIndex == nil || *item.InputIndex != 1 || item.ItemIndex == nil || *item.ItemIndex != 2 || item.TokenIndex == nil || *item.TokenIndex != 3 {
		t.Fatal(next)
	}
	for _, bad := range []string{pos + "&field=", pos + "&value=a", pos + "&from=0", pos + "&distinct=transaction", pos + "&position_tx=1", "&position_height=1", strings.Replace(pos, "position_tx=7", "position_tx=-1", 1), strings.Replace(pos, hit.Unit, "short", 1)} {
		call(bad, 400)
	}
	for _, bad := range []string{pos + "&snapshot=" + hits.Snapshot, strings.Replace(pos, hit.Hash, other, 1), strings.Replace(pos, id, other, 1), strings.Replace(pos, "position_tx=7", "position_tx=2", 1), strings.Replace(pos, hit.Unit, other, 1), strings.Replace(pos, "position_height=1", "position_height=2", 1)} {
		call(bad, 409)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.lookupBTrack(ctx, bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "transactions", Position: &bLookupPosition{Height: 1, Tx: 7, Hash: hit.Hash, TxID: id, Unit: hit.Unit}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	raw := mainnetBlockOne(t)
	raw[76] ^= 1
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(raw[:80], 80)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	call(pos+"&snapshot="+first.Snapshot, 409)
}
