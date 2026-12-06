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

func bLookupFixture(t *testing.T) (*app, bTrackEntry, *bTrackStore, map[int64]blockView) {
	t.Helper()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	t.Cleanup(stop)
	installBlockOneHeader063(t, a)
	e, err := a.saveBTrack(context.Background(), bTrackEntry{ID: "lookup-fixture", Title: "Lookup",
		Recipe: "blocks\ningredient decoded_tx\ncollect transactions\ningredient value_sats\ncollect amounts\ningredient txid\ncollect ids\ningredient witness_item\ncollect witness"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	return a, e, s, blocks
}

func publishBLookupTest(t *testing.T, a *app, e bTrackEntry, s *bTrackStore, b blockView, edit func(*bTrackResult)) {
	t.Helper()
	payload, err := a.evaluateBTrack(context.Background(), e, b)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		var r bTrackResult
		if err = json.Unmarshal(payload, &r); err != nil {
			t.Fatal(err)
		}
		edit(&r)
		if payload, err = json.Marshal(r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.Publish(context.Background(), b.Height, b.Hash, payload, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
}

func TestBLookupSourceIdentity(t *testing.T) {
	zero := 0
	source, claim := strings.Repeat("a", 64), strings.Repeat("b", 64)
	payload, _ := json.Marshal(`{"txid":"` + claim + `"}`)
	r := bTrackResult{Rows: []bTrackRow{{Tx: &zero, Fields: map[string]json.RawMessage{
		"bottle": json.RawMessage(`"data"`), "value": payload, "txid": json.RawMessage(strconv.Quote(source)),
	}}}}
	for field, want := range map[string]string{"txid": claim, bSourceTxID: source} {
		var hits []string
		err := visitLookupValues(context.Background(), bLookupQuery{Bottle: "data", Field: field}, r, func(m bLookupMatch) error { hits = append(hits, m.Value); return nil })
		if err != nil || len(hits) != 1 || hits[0] != want {
			t.Fatal(field, hits, err)
		}
	}
	r.Rows[0].Fields["txid"] = json.RawMessage("null")
	if err := visitLookupValues(context.Background(), bLookupQuery{Bottle: "data", Field: bSourceTxID}, r, func(m bLookupMatch) error { return errors.New("payload substituted for source") }); err != nil {
		t.Fatal(err)
	}
}

func TestBLookupSavedResults(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	ctx := context.Background()
	q := bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "amounts", Value: "5000000000", From: 0, To: 2}
	lookup := func() bLookupResult {
		t.Helper()
		got, err := a.lookupBTrack(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	q.From, q.To = -1, -1
	if none := lookup(); none.Covered != 0 || none.Missing != 0 || none.Total != 0 || none.FirstMissing != nil {
		t.Fatal(none)
	}
	q.From, q.To = 0, 2
	publishBLookupTest(t, a, e, s, blocks[1], nil)
	first := lookup()
	if first.Total != 1 || first.Covered != 1 || first.Missing != 2 || first.FirstMissing == nil || *first.FirstMissing != 0 || first.Built != 1 {
		t.Fatal(first)
	}
	if got := lookup(); got.Built != 0 || got.Total != 1 {
		t.Fatal(got)
	}
	publishBLookupTest(t, a, e, s, blocks[0], nil)
	got := lookup()
	if got.Total != 2 || got.Covered != 2 || got.Missing != 1 || got.FirstMissing == nil || *got.FirstMissing != 2 || got.Built != 1 {
		t.Fatal(got)
	}
	for i, m := range got.Matches {
		if m.Height != int64(i) || m.Hash != blocks[int64(i)].Hash || m.TxIndex == nil || *m.TxIndex != 0 || m.OutputIndex == nil || *m.OutputIndex != 0 || !recipeStoreHashValid(m.TxID) || m.Value != q.Value {
			t.Fatal(m)
		}
	}
	q.From, q.To = -1, -1
	q.Limit, q.Offset = 1, 1
	if got := lookup(); got.Total != 2 || got.Built != 0 || got.To != 1 || got.From != 0 || len(got.Matches) != 1 || got.Matches[0].Height != 1 {
		t.Fatal(got)
	}
	q.Limit, q.Offset = 40, 0
	q.Bottle, q.Field, q.Value = "transactions", "txid", got.Matches[0].TxID
	if tx := lookup(); tx.Total != 1 || tx.Matches[0].Height != 0 {
		t.Fatal(tx)
	}
	q.Bottle, q.Field = "ids", ""
	if tx := lookup(); tx.Total != 1 || tx.Matches[0].Value != q.Value {
		t.Fatal(tx)
	}
	q.Bottle, q.Field, q.Value = "transactions", "version", "1"
	if records := lookup(); records.Total != 2 || records.Matches[0].Value != "1" {
		t.Fatal(records)
	}
	q.Field, q.Value = "unknown", ""
	if absent := lookup(); absent.Total != 0 || absent.FieldPresent || absent.Missing != 0 {
		t.Fatal(absent)
	}
	q.Bottle, q.Field = "witness", ""
	if empty := lookup(); empty.Total != 0 || empty.Covered != 2 || empty.Missing != 0 {
		t.Fatal(empty)
	}
	q.Bottle = "amounts"
	q.List = true
	if listed := lookup(); listed.Total != 2 || listed.Matches[1].Value != "5000000000" {
		t.Fatal(listed)
	}
	q.Bottle = "absent"
	if _, err := a.lookupBTrack(ctx, q); err == nil {
		t.Fatal("accepted unknown bottle")
	}
	q.Bottle = "ids"
	q.Revision = indexDigest("unrelated")
	if _, err := a.lookupBTrack(ctx, q); err == nil {
		t.Fatal("accepted unknown revision")
	}
}

func TestBLookupDuplicatesCorruptionAndReorg(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	ctx := context.Background()
	const copies = bLookupPageSize + 1
	publishBLookupTest(t, a, e, s, blocks[0], func(r *bTrackResult) {
		row := r.Rows[0]
		row.Fields["value"] = json.RawMessage(`"{\"number\":18446744073709551615}"`)
		r.Rows = make([]bTrackRow, copies)
		for i := range r.Rows {
			r.Rows[i] = row
		}
	})
	q := bLookupQuery{Index: e.ID, Revision: e.Revision, Bottle: "transactions", Field: "number", Value: "18446744073709551615", Limit: 3, Offset: copies - 2}
	verify := func(built int) {
		t.Helper()
		got, err := a.lookupBTrack(ctx, q)
		if err != nil || got.Total != copies || got.Built != built || len(got.Matches) != 2 || got.Matches[0].Row != copies-2 || got.Matches[1].Value != q.Value {
			t.Fatal(got, err)
		}
	}
	verify(1)
	verify(0)
	path := lookupIndexPath(s, q, 0)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 0xff
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	verify(1)
	if err = os.WriteFile(path, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	verify(1)
	interrupted, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = a.lookupBTrack(interrupted, q); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = s.Publish(ctx, 0, indexDigest("unselected"), json.RawMessage(`[]`), bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	if r, err := a.lookupBTrack(ctx, q); err == nil || r.Total != 0 {
		t.Fatal("stale result", r, err)
	}
}

func TestBLookupHTTP(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	publishBLookupTest(t, a, e, s, blocks[0], nil)
	url := "/api/v1/index/lookup?index=" + e.ID + "&revision=" + e.Revision + "&bottle=transactions&field=version"
	handler := http.HandlerFunc(a.handleBLookup)
	for _, tc := range []struct {
		suffix string
		total  int
	}{{"", 1}, {"&value=", 0}, {"&value=1", 1}, {"&value=01", 0}} {
		response := indexInterfaceCall(handler, "GET", url+tc.suffix, "")
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"total":`+strconv.Itoa(tc.total)) {
			t.Fatal(response.Code, response.Body)
		}
	}
	for _, suffix := range []string{"&limit=201", "&offset=-1", "&value=1&value=2", "&extra=1", "&from=12&to=2"} {
		if response := indexInterfaceCall(handler, "GET", url+suffix, ""); response.Code < 400 {
			t.Fatal(suffix, response.Code)
		}
	}
	if response := indexInterfaceCall(handler, "POST", url, ""); response.Code != 405 {
		t.Fatal(response.Code)
	}
}
