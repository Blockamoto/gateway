package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Historical packs are still readable. The retired writer must reject even
// an exact match to an authenticated revision and a cached, verified block.
func TestTableResultArchivedFieldsWithoutRawRetention(t *testing.T) {
	a := offlineGenesisHeaderApp(t)
	source, _ := recipeConsumerGenesis(t)
	tx := source.Transactions[0]
	a.tableBlockCache.remember(workbenchSourceBlock{view: source})
	handler := indexInterfaceHandler(a)
	ctx := context.Background()
	definition := func(id, text, kind, field, typ string) bTrackEntry {
		t.Helper()
		return archivedTableDefinition(t, a, bTrackEntry{ID: id, Title: id, Recipe: text, Kind: kind, Schema: map[string]string{field: typ}})
	}
	output := definition("table-selected-output", "blocks\ntransactions\noutputs\nwhere block_hash "+source.Hash+"\nwhere txid "+tx.TxID+"\nwhere output_index 0\nselect value_sats", "outputs", "value_sats", "uint")
	witnesses := definition("table-empty-witness", "blocks\ntransactions\nwitnesses\nselect data", "witnesses", "data", "text")
	rejectWrite := func(e bTrackEntry, hash string) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"height": 0, "index": e.ID, "revision": e.Revision, "block_hash": hash})
		reply := indexInterfaceCall(handler, "POST", "/api/v1/table/result", string(raw))
		var result struct{ Unit, Error string }
		if reply.Code != 409 || json.Unmarshal(reply.Body.Bytes(), &result) != nil || result.Unit != "" || result.Error == "" {
			t.Fatalf("archived publication %s: %d %s", e.ID, reply.Code, reply.Body.String())
		}
	}
	rejectWrite(output, strings.Repeat("a", 64))
	rejectWrite(output, source.Hash)
	rejectWrite(witnesses, source.Hash)
	// Only the fixture populates the archive. Repeat the identical pack
	// publication through the authenticated store to check unit stability.
	freeze := func(e bTrackEntry, rows []bTrackRow) string {
		t.Helper()
		record := bTrackResult{Index: e.ID, Revision: e.Revision, Kind: e.Kind, Schema: e.Schema,
			Hash: source.Hash, TransactionCount: 1, Rows: rows,
			Transactions: []bTrackTransaction{{Index: tx.Index, ID: tx.TxID, Inputs: tx.InputCount, Outputs: tx.OutputCount}}}
		payload, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		unit, err := store.Publish(ctx, 0, source.Hash, payload, bStoreTestGuard)
		if err != nil || unit != recipeStoreHash(payload) {
			t.Fatal("failed to seed archived unit", unit, err)
		}
		got, id, found, err := store.Read(ctx, 0, source.Hash)
		if err != nil || !found || id != unit || !bytes.Equal(got, payload) {
			t.Fatal("archived unit changed", id, err)
		}
		return unit
	}
	frozen := []bTrackRow{{Tx: &tx.Index, Output: &tx.Outputs[0].N, Fields: map[string]json.RawMessage{"value_sats": []byte("5000000000")}}}
	unit := freeze(output, frozen)
	if !recipeStoreHashValid(unit) {
		t.Fatal(unit)
	}
	freeze(witnesses, []bTrackRow{})
	a = &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings}
	handler = indexInterfaceHandler(a)
	rejectWrite(output, source.Hash)
	if next := freeze(output, frozen); next != unit {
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
	unchecked := definition("table-unchecked-witness", "blocks\ntransactions\nwitnesses\nselect item_index", "witnesses", "item_index", "uint")
	rejectWrite(unchecked, source.Hash)
	if got := browse(query + unchecked.ID); got["state"] != "not_run" {
		t.Fatal(got)
	}
	doc, err := readIndexRunDocument(a.dataDir)
	if err != nil || doc.Configured || doc.Run != nil {
		t.Fatal("field selection changed the timeline", doc, err)
	}
}

// Current Timeline field tracks are pinned native ranges. Only the amount
// and witness selections, plus their required row coordinates, are armed.
func TestTableResultPublishesExactFieldsWithoutRawRetention(t *testing.T) {
	a := offlineGenesisHeaderApp(t)
	installTableBody(t, a, testGenesisBlockPayload(t))
	h := indexInterfaceHandler(a)
	amount := []string{"header", "transactions", "outputs", "value_sats"}
	items := []string{"header", "transactions", "inputs", "witnesses"}
	create := func(fields []string, hash string, status int) tableSegmentStatus {
		t.Helper()
		body, err := json.Marshal(map[string]any{"action": "create", "from": 0, "to": 0, "fields": fields,
			"from_hash": hash, "to_hash": hash})
		if err != nil {
			t.Fatal(err)
		}
		return segmentCall(t, h, string(body), status)
	}
	publish := func(fields []string) tableSegmentStatus {
		t.Helper()
		start := create(fields, genesisHashDisplay, 200)
		if start.State != "active" || start.Segments != 0 {
			t.Fatal("unexpected saved range before publication", start)
		}
		s := segmentCall(t, h, start.step("advance"), 200)
		if s.State != "ready" || s.ID != start.ID || s.Revision == start.Revision || s.Checked != 1 ||
			s.Segments != 1 || s.VerifiedThrough != 0 || s.FromHash != genesisHashDisplay ||
			s.ToHash != genesisHashDisplay || !slices.Equal(s.Fields, fields) {
			t.Fatal("wrong native field receipt", s)
		}
		segmentCall(t, h, start.step("advance"), 409)
		return s
	}
	create(amount, strings.Repeat("a", 64), 409)
	output := publish(amount)
	// An unselected scope and a selected scope with zero rows are different.
	if got := indexInterfaceCall(h, "GET", output.page(0)+"&scope=witnesses", ""); got.Code != 400 {
		t.Fatalf("unsaved witnesses reported as checked: %d %s", got.Code, got.Body)
	}
	witnesses := publish(items)
	b := withoutNativeSources(t, a, 0)
	b.settings = a.settings
	h = indexInterfaceHandler(b)
	pin, err := b.pinTableStoreLocked()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []tableSegmentStatus{output, witnesses} {
		checked := segmentCall(t, h, s.step("verify"), 200)
		retry := create(s.Fields, genesisHashDisplay, 200)
		for _, got := range []tableSegmentStatus{checked, retry} {
			if got.State != "ready" || got.ID != s.ID || got.Revision != s.Revision || got.Bytes != s.Bytes ||
				got.Segments != 1 || got.Checked != 1 || !slices.Equal(got.Fields, s.Fields) {
				t.Fatal("reopen or retry changed the receipt", got)
			}
		}
		head, err := pin.readHead(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		data, _, err := head.openChunk(context.Background(), pin, 0)
		if err != nil || len(data.blobs) != 0 || !slices.Equal(data.meta.Fields.names(), s.Fields) {
			t.Fatal("unexpected stored bytes or columns", err)
		}
	}
	query := func(group, field string, s tableSegmentStatus) globalPage {
		t.Helper()
		q := globalRequest{Group: group, Fields: []string{group + "." + field}, Limit: 1}
		if s.ID != "" {
			q.Sources = []globalBinding{globalNative(secondarySource{"segments", s.ID, s.Revision}, group, field)}
		}
		return callGlobalTable(t, h, q, 200)
	}
	span := []bitcoinSpan{{0, 0}}
	page := query("outputs", "value_sats", output)
	if page.Total != 1 || len(page.Rows) != 1 || !slices.Equal(page.FieldCoverage["outputs.value_sats"], span) {
		t.Fatal("missing indexed amount", page)
	}
	row := page.Rows[0]
	genesis, _ := recipeConsumerGenesis(t)
	if row.Position["block_hash"] != genesisHashDisplay || row.Position["txid"] != genesis.Transactions[0].TxID ||
		row.Position["height"] != float64(0) || row.Position["tx_index"] != float64(0) || row.Position["output_index"] != float64(0) ||
		len(row.Values) != 1 || row.Values["outputs.value_sats"] != float64(5000000000) {
		t.Fatal("wrong projection or identity", row)
	}
	if p := query("witnesses", "data", witnesses); p.Total != 0 || len(p.Rows) != 0 ||
		!slices.Equal(p.Coverage, span) || !slices.Equal(p.FieldCoverage["witnesses.data"], span) {
		t.Fatal("lost checked-empty coverage", p)
	}
	if p := query("witnesses", "data", tableSegmentStatus{}); p.Total != 0 || len(p.Rows)+len(p.Coverage)+len(p.FieldCoverage) != 0 {
		t.Fatal("invented coverage without an index", p)
	}
	if got := tableNativeRequest(t, h, 0, "", 200); got["state"] != "missing_body" {
		t.Fatal("body available after source removal", got)
	}
	heads, err := pin.listHeads()
	if err != nil || len(heads) != 2 || !slices.Contains(heads, output.ID) || !slices.Contains(heads, witnesses.ID) {
		t.Fatal("unexpected range published", heads, err)
	}
	if live := liveList(t, h); len(live.Sources)+len(live.Runs)+len(runList(t, h)) != 0 || bitcoinFieldsCall(t, h, "", "", 200).State != "empty" {
		t.Fatal("unrelated sources or calculations written")
	}
	if doc, err := readIndexRunDocument(b.dataDir); err != nil || doc.Configured || doc.Run != nil {
		t.Fatal("field selection changed the timeline", doc, err)
	}
}
