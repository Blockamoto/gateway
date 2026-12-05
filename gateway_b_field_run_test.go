package main

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestAlchemySavedFieldRun(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	installBlockOneHeader063(t, a)
	mux := http.NewServeMux()
	stop := a.registerBRecipeRoutes(mux)
	defer stop()
	save := func(id, text string) bTrackEntry {
		e, err := a.saveBTrack(ctx, bTrackEntry{ID: id, Title: "Saved field test", Recipe: text}, "")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	producer := save("source-amounts", "blocks\ningredient nonce\ncollect nonce\ningredient value_sats\ncollect amounts\ningredient witness_item\ncollect witnesses")
	consumer := save("amount-filter", "blocks\ningredient value_sats\nfilter ge 1000\ncollect filtered\nsum by tx\ncollect totals")
	store, err := openBTrackStore(a.dataDir, producer.ID, producer.Revision)
	if err != nil {
		t.Fatal(err)
	}
	var expected []map[string]json.RawMessage
	publish := func(h int64) {
		src, err := a.evaluateBTrack(ctx, producer, blocks[h])
		if err != nil {
			t.Fatal(err)
		}
		if _, err = store.Publish(ctx, h, blocks[h].Hash, src, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
		raw, err := a.evaluateBTrack(ctx, consumer, blocks[h])
		if err != nil {
			t.Fatal(err)
		}
		var live bTrackResult
		if err = json.Unmarshal(raw, &live); err != nil {
			t.Fatal(err)
		}
		for _, r := range live.Rows {
			expected = append(expected, r.Fields)
		}
	}
	publish(0)
	const path = "/api/run-saved-field"
	q := map[string]any{"id": producer.ID, "revision": producer.Revision, "ingredient": "value_sats", "recipe": consumer.Recipe, "from": 0, "to": 1}
	call := func(status int) string {
		b, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		w := indexInterfaceCall(mux, "POST", path, string(b))
		if w.Code != status {
			t.Fatalf("want %d, got %d %s", status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if gap := call(409); !strings.Contains(gap, "height 1") || strings.Contains(gap, "filtered") {
		t.Fatal(gap)
	}
	publish(1)
	var result struct {
		Rows          []map[string]json.RawMessage
		Count, Offset int
		Page          int `json:"page_size"`
	}
	if err = json.Unmarshal([]byte(call(200)), &result); err != nil || result.Count != 4 || result.Page != 25 || result.Offset != 0 || !reflect.DeepEqual(result.Rows, expected) {
		t.Fatal(result, expected, err)
	}
	q["to"] = 32
	call(400)
	q["to"] = 1
	q["ingredient"] = "nonce"
	call(400)
	q["ingredient"] = "witness_item"
	q["recipe"] = "blocks\ningredient witness_item\ncollect stacks"
	if got := call(200); !strings.Contains(got, `"rows":[]`) {
		t.Fatal(got)
	}
	q["recipe"] = "blocks\ningredient witness_item\ncollect stacks\ningredient nonce\ncollect nonce"
	call(400)
	q["recipe"] = "blocks\ningredient value_sats\ncollect values"
	q["ingredient"] = "value_sats"
	q["id"] = consumer.ID
	q["revision"] = consumer.Revision
	call(409)
	q["rows"] = []string{"injected"}
	call(400)
	if w := indexInterfaceCall(mux, "GET", path, ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
	if a.bSavedFieldChainMatches(0, []string{blocks[0].Hash, indexDigest("another block")}) {
		t.Fatal("accepted mismatched selected chain")
	}
}
