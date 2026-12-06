package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestBLookupGroupedSourceEvidence(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	ctx := context.Background()
	source := blocks[0].Transactions[0].TxID
	publishBLookupTest(t, a, e, s, blocks[0], nil)
	// Repeat the source at a second height, but omit the amounts row.
	// A single result must not be copied to all sibling collections.
	publishBLookupTest(t, a, e, s, blocks[1], func(r *bTrackResult) {
		r.Transactions[0].ID = source
		kept := r.Rows[:0]
		for _, row := range r.Rows {
			if string(row.Fields["bottle"]) == `"amounts"` {
				continue
			}
			row.Fields["txid"] = json.RawMessage(strconv.Quote(source))
			kept = append(kept, row)
		}
		r.Rows = kept
	})
	q := bLookupQuery{Index: e.ID, Revision: e.Revision, Distinct: bDistinctTransaction, Field: bSourceTxID, Value: source, From: 0, To: 2, Limit: 1}
	names := []string{"ids", "witness", "amounts", "transactions"}
	compare := func(q bLookupQuery) {
		t.Helper()
		results, err := a.lookupBTransactionGroup(ctx, q, names)
		if err != nil || len(results) != len(names) {
			t.Fatal(err, results)
		}
		for i, name := range names {
			single := q
			single.Bottle = name
			ref, err := a.lookupBTrack(ctx, single)
			if err != nil {
				t.Fatal(name, err)
			}
			got := results[i]
			got.Built, got.digestPages = ref.Built, ref.digestPages
			if !reflect.DeepEqual(got, ref) {
				t.Fatalf("%s grouped %+v, single %+v", name, got, ref)
			}
		}
	}
	compare(q)
	for _, bounds := range [][2]int64{{0, 0}, {1, 1}, {2, 2}, {-1, -1}, {0, 2}} {
		next := q
		next.From, next.To = bounds[0], bounds[1]
		next.Limit = 200
		compare(next)
	}
	handler := http.HandlerFunc(a.handleBLookup)
	prefix := "/api/v1/index/lookup?index=" + e.ID + "&revision=" + e.Revision + "&from=0&to=2&limit=1&field=@source_txid&value=" + source
	url := prefix + "&distinct=transaction&bottle=ids&bottle=witness&bottle=amounts"
	w := indexInterfaceCall(handler, "GET", url+"&offset=0", "")
	var payload struct {
		Index, Revision string
		Results         []struct {
			Bottle string
			Result bLookupResult
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &payload) != nil || payload.Index != e.ID || payload.Revision != e.Revision || len(payload.Results) != 3 {
		t.Fatal(w.Code, w.Body)
	}
	for i, item := range payload.Results {
		d := item.Result
		if item.Bottle != names[i] || d.Total != []int{2, 0, 1}[i] || d.Covered != 2 || d.Missing != 1 || d.FirstMissing == nil || *d.FirstMissing != 2 || len(d.Matches) != min(1, d.Total) || !recipeStoreHashValid(d.Snapshot) {
			t.Fatal(i, item)
		}
	}
	// A first page from a group can continue using the existing single-vial API.
	page := indexInterfaceCall(handler, "GET", prefix+"&distinct=transaction&bottle=ids&offset=1&snapshot="+payload.Results[0].Result.Snapshot, "")
	var next bLookupResult
	if page.Code != 200 || json.Unmarshal(page.Body.Bytes(), &next) != nil || len(next.Matches) != 1 || next.Matches[0].Height != 1 {
		t.Fatal(page.Code, page.Body)
	}
	for _, bad := range []string{prefix + "&bottle=ids&bottle=amounts", url + "&offset=1", url + "&snapshot=" + source, url + "&bottle=ids", url + "&position_tx=0", url + "&from=0", url + "&bottle=a&bottle=b&bottle=c&bottle=d&bottle=e&bottle=f&bottle=g&bottle=h&bottle=i&bottle=j"} {
		if r := indexInterfaceCall(handler, "GET", bad, ""); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body)
		}
	}
	if r := indexInterfaceCall(handler, "GET", url+"&bottle=unknown", ""); r.Code != 409 || strings.Contains(r.Body.String(), `"matches"`) {
		t.Fatal(r.Code, r.Body)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if v, err := a.lookupBTransactionGroup(cancelled, q, names); !errors.Is(err, context.Canceled) || len(v) != 0 {
		t.Fatal(v, err)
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
	if v, err := a.lookupBTransactionGroup(ctx, q, names); err == nil || len(v) != 0 {
		t.Fatal("accepted a changed header", v, err)
	}
}

func TestBLookupMissingRecipePack(t *testing.T) {
	a, e, s, blocks := bLookupFixture(t)
	publishBLookupTest(t, a, e, s, blocks[1], nil)
	suffix := "?index=" + e.ID + "&revision=" + e.Revision
	lookup := "/api/v1/index/lookup" + suffix + "&bottle=ids&bottle=amounts&field=@source_txid&distinct=transaction&value=" + indexDigest("missing") + "&from=1&to=1"
	handler := http.HandlerFunc(a.handleBLookup)
	if warm := indexInterfaceCall(handler, "GET", lookup, ""); warm.Code != 200 {
		t.Fatal(warm.Body)
	}
	path := s.groupPath(0, ".pack")
	for _, state := range []string{"damaged", "missing"} {
		var err error
		if state == "damaged" {
			err = os.Truncate(path, 0)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []struct {
			handler http.HandlerFunc
			url     string
			code    int
		}{
			{handler, lookup, 409}, {a.handleBTrackBrowser, "/api/v1/index/browser" + suffix + "&height=1", 200},
		} {
			w := indexInterfaceCall(r.handler, "GET", r.url, "")
			var reply struct {
				Error string
				Dex   json.RawMessage `json:"dex_page"`
			}
			if w.Code != r.code || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Dex != nil || !strings.Contains(reply.Error, "height 1 is "+state) || !strings.Contains(reply.Error, "track-results-v1") || strings.ContainsAny(reply.Error, "/\\") {
				t.Fatal(w.Code, w.Body)
			}
		}
	}
}
