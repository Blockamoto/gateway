package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestAlchemyCollectionSource(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	installBlockOneHeader063(t, a)
	mux := http.NewServeMux()
	stop := a.registerBRecipeRoutes(mux)
	defer stop()
	save := func(id, recipe string) bTrackEntry {
		t.Helper()
		entry, err := a.saveBTrack(ctx, bTrackEntry{ID: id, Title: "Collection source", Recipe: recipe}, "")
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	body := func(e bTrackEntry, h int64, selected blockView, prior bTrackPrior) bTrackResult {
		t.Helper()
		raw, err := a.evaluateBTrackFrom(ctx, e, selected, prior)
		if err != nil {
			t.Fatal(err)
		}
		store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = store.Publish(ctx, h, blocks[h].Hash, raw, bStoreTestGuard); err != nil {
			t.Fatal(err)
		}
		var result bTrackResult
		if err = json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	run := func(recipe string, from, to, status int) string {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"recipe": recipe, "source": map[string]any{"mode": "range", "start": from, "end": to}})
		w := indexInterfaceCall(mux, "POST", "/api/run", string(raw))
		if w.Code != status {
			t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	src := save("producer", "blocks\ningredient value_sats\nsum by tx\ncollect totals\ningredient value_sats\nfilter ge 999999999999999\ncollect absent\ningredient value_sats\nbetween 1 *\ncollect later")
	from := func(e bTrackEntry, col, kind, level, ops string) string {
		return fmt.Sprintf("blocks\nsource %s %s %s %s %s\ningredient saved_%s_%s\n%s", e.ID, e.Revision, col, kind, level, level, kind, ops)
	}
	split := save("projected", "blocks\ningredient decoded_tx\ncollect funding field prev_txid\ncollect vout field prev_vout\ncollect amounts field value_sats\ncollect scripts field script_pubkey")
	projected := body(split, 0, blocks[0], bTrackPrior{})
	fields, err := bTXIOSources(split)
	if err != nil || len(fields) != 4 {
		t.Fatalf("missing projected spend links: %v %v", fields, err)
	}
	if _, err := bTXIORows(ctx, projected, fields); err != nil {
		t.Fatal(err)
	}
	if got := run(from(split, "amounts", "sats", "output", "collect amount"), 0, 0, 200); !strings.Contains(got, "5000000000") || !strings.Contains(got, `"output_index":0`) {
		t.Fatal(got)
	}
	second := save("consumer", from(src, "totals", "sats", "tx", "sum by block\ncollect combined"))
	if missing := run(second.Recipe, 0, 1, 409); !strings.Contains(missing, "height 0") {
		t.Fatal(missing)
	}
	body(src, 0, blocks[0], bTrackPrior{})
	if missing := run(second.Recipe, 0, 1, 409); !strings.Contains(missing, "height 1") || strings.Contains(missing, "5000000000") {
		t.Fatal(missing)
	}
	if _, err := a.saveBTrack(ctx, bTrackEntry{ID: "bad-source", Title: "Invalid", Recipe: from(src, "absent", "text", "output", "collect a")}, ""); err == nil {
		t.Fatal("accepted incompatible type on an empty collection")
	}
	if missing := run(from(src, "later", "uint", "output", "collect a"), 0, 0, 400); !strings.Contains(missing, "outside its declared range") {
		t.Fatal(missing)
	}
	if empty := run(from(src, "absent", "number", "output", "count by block\ncollect counted"), 0, 0, 200); !strings.Contains(empty, "\"value\":0") {
		t.Fatal(empty)
	}
	// A later version cannot silently replace the input revision.
	if _, err := a.saveBTrack(ctx, bTrackEntry{ID: src.ID, Title: "Changed", Recipe: "blocks\ningredient nonce\ncollect nonce"}, src.Revision); err != nil {
		t.Fatal(err)
	}
	body(src, 1, blocks[1], bTrackPrior{})
	if got := run(second.Recipe, 0, 1, 200); strings.Count(got, "5000000000") != 2 {
		t.Fatal(got)
	}
	// Available values need only the selected header, no transaction bodies.
	for h := int64(0); h < 2; h++ {
		r := body(second, h, blockView{Height: h, Hash: blocks[h].Hash}, bTrackPrior{})
		if len(r.Rows) != 1 || string(r.Rows[0].Fields["value"]) != "5000000000" {
			t.Fatalf("%+v", r)
		}
	}
	third := save("third", strings.Replace(from(second, "combined", "number", "block", "collect balance running"), "blocks\n", "blocks\nstate from 0\n", 1))
	if got := run(third.Recipe, 0, 1, 200); !strings.Contains(got, "10000000000") {
		t.Fatal(got)
	}
	if got := run(third.Recipe, 1, 1, 409); !strings.Contains(got, "insufficient history") {
		t.Fatal(got)
	}
	body(third, 0, blockView{Height: 0, Hash: blocks[0].Hash}, bTrackPrior{})
	store, err := openBTrackStore(a.dataDir, third.ID, third.Revision)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := a.bTrackPrior(ctx, store, third, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := body(third, 1, blockView{Height: 1, Hash: blocks[1].Hash}, prior); string(got.Rows[0].Fields["value"]) != "10000000000" {
		t.Fatal(got)
	}
	if _, err := a.saveBTrack(ctx, bTrackEntry{ID: second.ID, Title: "Cycle", Recipe: from(third, "balance", "number", "block", "collect circular")}, second.Revision); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	if _, err := a.evaluateBTrack(ctx, second, blockView{Height: 0, Hash: blocks[1].Hash}); err == nil {
		t.Fatal("accepted wrong selected block")
	}
}

func TestAlchemyProjectionIdentity(t *testing.T) {
	legacy := map[string]string{"value": "scalar"}
	for _, val := range []string{"null", "0", "2", "-1"} {
		r := bTrackResult{Kind: "alchemy", Schema: map[string]string{"value": "scalar", "occurrence_index": "uint?"},
			Rows: []bTrackRow{{Fields: map[string]json.RawMessage{"occurrence_index": json.RawMessage(val), "value": json.RawMessage("4")}}}}
		m, err := bLookupRowIdentity(r, 0)
		if (err != nil) != (val == "-1") || val == "0" && (m.OccurrenceIndex == nil || *m.OccurrenceIndex != 0) {
			t.Fatalf("bad occurrence %s: %+v %v", val, m, err)
		}
		if err := r.fitCollectionSchema(legacy); (err == nil) != (val == "null") {
			t.Fatalf("unsafe downgrade for %s: %v", val, err)
		}
	}
	e := bTrackEntry{Recipe: "blocks\ningredient decoded_tx\ncollect amounts field value_sats\nbranch amounts\ncollect other field prev_vout"}
	var paths []string
	err := e.walkCollectionPaths(func(_ string, p []string) { paths = append(paths, strings.Join(p, "/")) }, nil)
	if err != nil || strings.Join(paths, ",") != "ingredient decoded_tx/field value_sats,ingredient decoded_tx/field prev_vout" {
		t.Fatalf("projection changed shared stream: %v %v", paths, err)
	}
}
