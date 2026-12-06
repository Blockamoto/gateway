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
