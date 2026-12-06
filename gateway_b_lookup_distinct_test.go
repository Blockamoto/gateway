package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestBLookupDistinctTransactions(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	ctx := context.Background()
	source := blocks[0].Transactions[0].TxID
	const copies = 2*bLookupPageSize + 1
	// Project the same source ID at two heights like a historical duplicate.
	// Each transaction contributes more than two full row-mode digest pages.
	publish := func(h int64) {
		t.Helper()
		publishBLookupTest(t, a, e, s, blocks[h], func(r *bTrackResult) {
			r.Transactions[0].ID = source
			r.Transactions[0].Outputs = copies
			base := r.Rows[1]
			r.Rows = make([]bTrackRow, copies)
			for i := range r.Rows {
				row := base
				row.Fields = make(map[string]json.RawMessage, len(base.Fields))
				for key, v := range base.Fields {
					row.Fields[key] = v
				}
				index := i
				row.Output = &index
				row.Fields["output_index"] = json.RawMessage(strconv.Itoa(i))
				row.Fields["txid"] = json.RawMessage(strconv.Quote(source))
				r.Rows[i] = row
			}
		})
	}
	publish(0)
	q := bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "amounts", Field: bSourceTxID, Value: source, From: 0, To: 2, Limit: 1, Distinct: bDistinctTransaction}
	first, err := a.lookupBTrack(ctx, q)
	if err != nil || first.Total != 1 || first.Distinct != "transaction" || first.Covered != 1 || first.Missing != 2 || first.Built != 1 {
		t.Fatal(first, err)
	}
	publish(1)
	q.Snapshot = first.Snapshot
	if v, err := a.lookupBTrack(ctx, q); err == nil || v.Total != 0 {
		t.Fatal("crossed a changed saved range", v, err)
	}
	q.Snapshot = ""
	first, err = a.lookupBTrack(ctx, q)
	if err != nil || first.Total != 2 || first.Covered != 2 || first.Missing != 1 || first.FirstMissing == nil || *first.FirstMissing != 2 || first.digestPages != 2 || len(first.Matches) != 1 {
		t.Fatal(first, err)
	}
	hit := first.Matches[0]
	if hit.Height != 0 || hit.Row != 0 || hit.TxIndex == nil || *hit.TxIndex != 0 || hit.Hash != blocks[0].Hash || hit.InputIndex != nil || hit.OutputIndex != nil || hit.ItemIndex != nil || hit.TokenIndex != nil || hit.Value != source || hit.TxID != source {
		t.Fatal(hit)
	}
	q.Snapshot = first.Snapshot
	q.Offset = 1
	second, err := a.lookupBTrack(ctx, q)
	if err != nil || second.Total != 2 || second.digestPages != 0 || len(second.Matches) != 1 || second.Matches[0].Height != 1 || second.Matches[0].Hash != blocks[1].Hash {
		t.Fatal(second, err)
	}
	row := q
	row.Distinct = ""
	if _, err := a.lookupBTrack(ctx, row); err == nil {
		t.Fatal("grouped snapshot accepted for a row query")
	}
	row.Snapshot = ""
	rows, err := a.lookupBTrack(ctx, row)
	if err != nil || rows.Total != copies*2 || rows.Distinct != "" || rows.digestPages != 6 || len(rows.Matches) != 1 || rows.Matches[0].OutputIndex == nil || *rows.Matches[0].OutputIndex != 1 {
		t.Fatal(rows, err)
	}
	t.Logf("%d output rows across %d digest pages became %d source transactions across %d digest pages", rows.Total, rows.digestPages, first.Total, first.digestPages)
	handler := http.HandlerFunc(a.handleBLookup)
	url := "/api/v1/index/lookup?index=" + e.ID + "&revision=" + e.Revision + "&bottle=amounts&from=0&to=2"
	distinct := "&field=@source_txid&value=" + source + "&distinct=transaction"
	w := indexInterfaceCall(handler, "GET", url+distinct+"&limit=1&offset=1&snapshot="+first.Snapshot, "")
	var page bLookupResult
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Distinct != "transaction" || page.Total != 2 || len(page.Matches) != 1 || page.Matches[0].Height != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, bad := range []string{distinct + "&distinct=transaction", "&distinct=", "&distinct=transaction&field=@source_txid", "&distinct=transaction&field=txid&value=" + source, "&distinct=transaction&field=@source_txid&value=short", "&distinct=height&field=@source_txid&value=" + source} {
		if response := indexInterfaceCall(handler, "GET", url+bad, ""); response.Code != 400 {
			t.Fatal(bad, response.Code, response.Body)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.lookupBTrack(canceled, q); !errors.Is(err, context.Canceled) {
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
	if v, err := a.lookupBTrack(ctx, q); err == nil || v.Total != 0 {
		t.Fatal("changed selected header", v, err)
	}
}

func TestBLookupDistinctSparseCoordinates(t *testing.T) {
	id, claim := strings.Repeat("1", 64), strings.Repeat("2", 64)
	one, seven, out := 1, 7, 0
	makeRow := func(i *int) bTrackRow {
		return bTrackRow{Tx: i, Output: &out, Fields: map[string]json.RawMessage{"bottle": json.RawMessage(`"data"`), "txid": json.RawMessage(strconv.Quote(id)), "value": json.RawMessage(strconv.Quote(`{"txid":"` + claim + `"}`))}}
	}
	r := bTrackResult{TransactionCount: 8, Transactions: []bTrackTransaction{{Index: 1, ID: id, Inputs: 1, Outputs: 1}, {Index: 7, ID: id, Inputs: 1, Outputs: 1}}, Rows: []bTrackRow{makeRow(&seven), makeRow(&one), makeRow(&seven)}}
	visit := func() ([]bLookupMatch, error) {
		var hits []bLookupMatch
		err := visitBLookupTransactions(context.Background(), "data", r, func(m bLookupMatch) error { hits = append(hits, m); return nil })
		return hits, err
	}
	v, err := visit()
	if err != nil || len(v) != 2 || *v[0].TxIndex != 1 || *v[1].TxIndex != 7 || v[0].Row != 1 || v[1].Row != 0 || v[0].TxID != id {
		t.Fatal(v, err)
	}
	r.Rows[2].Fields["txid"] = json.RawMessage(strconv.Quote(claim))
	if hits, err := visit(); err == nil || len(hits) != 0 {
		t.Fatal("conflicting repeated row was ignored")
	}
	r.Rows[2] = makeRow(&seven)
	r.Transactions = r.Transactions[:1]
	if _, err := visit(); err == nil {
		t.Fatal("missing inventory accepted")
	}
}
