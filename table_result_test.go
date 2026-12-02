package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestTableResultPublishesExactFieldsWithoutRawRetention(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	source := blocks[0]
	a.tableBlockCache.body = workbenchSourceBlock{view: source}
	handler := indexInterfaceHandler(a)
	ctx := context.Background()
	save := func(id, text string) bTrackEntry {
		t.Helper()
		entry, err := a.saveBTrack(ctx, bTrackEntry{ID: id, Title: id, Recipe: text}, "")
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	output := save("table-selected-output", "blocks\ntransactions\noutputs\nwhere block_hash "+source.Hash+"\nwhere txid "+source.Transactions[0].TxID+"\nwhere output_index 0\nselect value_sats")
	witnesses := save("table-empty-witness", "blocks\ntransactions\nwitnesses\nselect data")
	call := func(e bTrackEntry, hash string, want int) string {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"height": 0, "index": e.ID, "revision": e.Revision, "block_hash": hash})
		reply := indexInterfaceCall(handler, "POST", "/api/v1/table/result", string(raw))
		if reply.Code != want {
			t.Fatalf("save %s: %d %s", e.ID, reply.Code, reply.Body.String())
		}
		var result struct{ Unit string }
		if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Unit
	}
	call(output, strings.Repeat("a", 64), 409)
	unit := call(output, source.Hash, 200)
	if !recipeStoreHashValid(unit) {
		t.Fatal(unit)
	}
	call(witnesses, source.Hash, 200)
	// Discard our only copy of the block. The selected result and an empty
	// check remain independently readable, and a retry uses the same unit.
	a.tableBlockCache.body = workbenchSourceBlock{}
	if next := call(output, source.Hash, 200); next != unit {
		t.Fatalf("retry changed the result: %s", next)
	}
	query := "/api/v1/index/browser?height=0&index="
	browse := func(path string) map[string]any {
		t.Helper()
		reply := indexInterfaceCall(handler, "GET", path, "")
		if reply.Code != 200 {
			t.Fatal(reply.Code, reply.Body.String())
		}
		var data map[string]any
		if err := json.Unmarshal(reply.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	got := browse(query + output.ID + "&tx_index=0&direction=output&io_index=0")
	if got["block_hash"] != source.Hash || got["unit"] != unit || got["state"] != "covered" {
		t.Fatal(got)
	}
	rows := got["rows"].([]any)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	fields := rows[0].(map[string]any)["fields"].(map[string]any)
	if len(fields) != 1 || fields["value_sats"] != float64(5000000000) {
		t.Fatal(fields)
	}
	if got := browse(query + witnesses.ID); got["state"] != "checked_empty" {
		t.Fatal(got)
	}
	unchecked := save("table-unchecked-witness", "blocks\ntransactions\nwitnesses\nselect item_index")
	if got := browse(query + unchecked.ID); got["state"] != "not_run" {
		t.Fatal(got)
	}
	doc, err := readIndexRunDocument(a.dataDir)
	if err != nil || doc.Configured || doc.Run != nil {
		t.Fatal("field selection changed the timeline", doc, err)
	}
}
