package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestBitcoinTableOriginalPositions(t *testing.T) {
	raw, err := os.ReadFile("experiment-b/fixtures/908657.raw")
	if os.IsNotExist(err) {
		t.Skip("optional mainnet body; see experiment-b/fixtures/README.md to import the pinned fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	hash := hash256(raw[:80])
	block, err := parseBlockDetailed(908657, reverseHex(hash[:]), raw[:80], raw, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	browse := func(q tableBlockQuery) map[string]any {
		t.Helper()
		out := map[string]any{}
		if err := q.populate(context.Background(), &block, out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	q := tableBlockQuery{tx: 0, input: 0, output: -1, item: -1, view: "script", limit: 100}
	tokens := browse(q)["rows"].([]map[string]any)
	last := tokens[len(tokens)-1]
	if last["error"] == nil || last["offset"] != 184 {
		t.Fatal("missing exact truncated push", last)
	}
	q.view = "inputs"
	in := browse(q)["rows"].([]map[string]any)[0]
	if in["prev_vout"] != uint32(0xffffffff) || in["script_offset"] != 127 || in["script_length"] != 93 {
		t.Fatal(in)
	}
	q.view = "witnesses"
	witness := browse(q)["rows"].([]map[string]any)[0]
	off := witness["data_offset"].(int)
	if witness["data"] != hex.EncodeToString(raw[off:off+32]) || witness["item_index"] != 0 {
		t.Fatal(witness)
	}
	q.view = "outputs"
	q.tx = 2
	q.offset = 1
	q.limit = 1
	out := browse(q)["rows"].([]map[string]any)[0]
	start, n := out["script_offset"].(int), out["script_length"].(int)
	if out["output_index"] != 1 || out["script_pubkey"] != hex.EncodeToString(raw[start:start+n]) {
		t.Fatal(out)
	}

	a, _ := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	projection, err := a.saveBTrack(context.Background(), bTrackEntry{ID: "one-original-output", Title: "One output", Recipe: "blocks\ntransactions\nwhere tx_index 2\noutputs\nwhere output_index 1\nselect value_sats script_pubkey"}, "")
	if err != nil {
		t.Fatal(err)
	}
	data, err := a.evaluateBTrack(context.Background(), projection, block)
	if err != nil {
		t.Fatal(err)
	}
	var result bTrackResult
	if err = json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.TransactionCount != 3113 || len(result.Transactions) != 1 || result.Transactions[0].Index != 2 || result.Transactions[0].ID != block.Transactions[2].TxID || len(result.Rows) != 1 || *result.Rows[0].Output != 1 || len(result.Rows[0].Fields) != 2 {
		t.Fatal("unexpected sparse result", string(data))
	}
	// Existing saved revisions must still emit their original pack format on
	// replay. Changing a committed unit's bytes would prevent its repair.
	projection.Interpreter = sparseTableInterpreter
	projection.Revision = bTrackRevision(projection)
	if !projection.canRun() {
		t.Fatal("pre-block_fields recipe should remain runnable")
	}
	sparseData, err := a.evaluateBTrack(context.Background(), projection, block)
	result.Revision = projection.Revision
	expectedSparse, marshalErr := json.Marshal(result)
	if err != nil || marshalErr != nil || string(sparseData) != string(expectedSparse) {
		t.Fatal("pre-block_fields result changed", err)
	}
	projection.Interpreter = priorTableInterpreter
	projection.Revision = bTrackRevision(projection)
	if !projection.canRun() {
		t.Fatal("previous release cannot resume its saved recipe")
	}
	oldData, err := a.evaluateBTrack(context.Background(), projection, block)
	if err != nil {
		t.Fatal(err)
	}
	var old bTrackResult
	if err = json.Unmarshal(oldData, &old); err != nil || old.TransactionCount != 0 || len(old.Transactions) != 3113 || len(old.Rows) != 1 {
		t.Fatal("legacy transaction inventory changed", err)
	}
}

func TestBitcoinTableCoverageWithoutBodies(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	ctx := context.Background()
	for _, example := range []struct {
		id, selector string
		run          bool
	}{
		{"table-value", "", true}, {"table-empty", "where output_index 18\n", true}, {"table-unchecked", "", false},
	} {
		entry, err := a.saveBTrack(ctx, bTrackEntry{ID: example.id, Title: example.id, Recipe: "blocks\ntransactions\noutputs\n" + example.selector + "select value_sats"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if example.run {
			payload, err := a.evaluateBTrack(ctx, entry, blocks[0])
			if err != nil {
				t.Fatal(err)
			}
			store, err := openBTrackStore(a.dataDir, entry.ID, entry.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = store.Publish(ctx, 0, genesisHashDisplay, payload, bStoreTestGuard); err != nil {
				t.Fatal(err)
			}
		}
	}
	handler := http.NewServeMux()
	a.registerIndexRoutes(handler)
	res := indexInterfaceCall(handler, "GET", "/api/v1/table/saved?height=0&tx_index=0&output_index=0", "")
	var reply struct {
		Rows []struct {
			TxID   string            `json:"txid"`
			Fields map[string]uint64 `json:"fields"`
		}
		Coverage []struct{ Index, State string }
	}
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || len(reply.Rows) != 1 || reply.Rows[0].TxID != blocks[0].Transactions[0].TxID || reply.Rows[0].Fields["value_sats"] != 5000000000 {
		t.Fatal(res.Code, res.Body.String())
	}
	states := map[string]string{}
	for _, c := range reply.Coverage {
		states[c.Index] = c.State
	}
	if states["table-value"] != "covered" || states["table-empty"] != "checked_empty" || states["table-unchecked"] != "not_run" {
		t.Fatal(states)
	}
}

func TestTableNestedTemporaryBlockAfterAnotherOpen(t *testing.T) {
	a, blocks := transactionRunFixture(t)
	zero, one := blocks[0], blocks[1]
	if err := os.Remove(filepath.Join(a.dataDir, "blocks", "raw", "0-"+zero.Hash+".block")); err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache.remember(workbenchSourceBlock{view: zero})
	if err := os.WriteFile(a.headersPath, append(append([]byte{}, zero.verifiedRaw[:80]...), one.verifiedRaw[:80]...), 0600); err != nil {
		t.Fatal(err)
	}
	prefix := "1-" + one.Hash
	if err := os.WriteFile(filepath.Join(a.dataDir, "blocks", "raw", prefix+".block"), one.verifiedRaw, 0600); err != nil {
		t.Fatal(err)
	}
	a.cacheMu.Lock()
	indexBlockIntoPolicy(&a.cacheIndex, one, prefix, false)
	a.cacheMu.Unlock()
	h := indexInterfaceHandler(a)
	read := func(query string) {
		t.Helper()
		w := indexInterfaceCall(h, "GET", "/api/v1/table/block?"+query, "")
		var page struct {
			State string
			Total int
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || page.State != "ready" || page.Total != 1 {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body)
		}
	}
	read("height=0&view=transactions")
	read("height=1&view=transactions")
	for _, view := range []string{"inputs", "outputs"} {
		read("height=0&block_hash=" + zero.Hash + "&tx_index=0&view=" + view)
	}
}

func publishTableRecipe(t *testing.T, recipe string) (http.Handler, bTrackEntry, string) {
	t.Helper()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	t.Cleanup(closeWorker)
	ctx := context.Background()
	entry, err := a.saveBTrack(ctx, bTrackEntry{ID: "table-bottles", Title: "Stored bottles", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := a.evaluateBTrack(ctx, entry, blocks[0])
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, entry.ID, entry.Revision)
	if err != nil {
		t.Fatal(err)
	}
	unit, err := store.Publish(ctx, 0, genesisHashDisplay, payload, bStoreTestGuard)
	if err != nil {
		t.Fatal(err)
	}
	return indexInterfaceHandler(a), entry, unit
}

func TestTableSavedCounterIsNotATokenPosition(t *testing.T) {
	h, entry, _ := publishTableRecipe(t, "blocks\ntransactions\noutputs\nnumber by tx_index from 1 as token_index\nselect token_index")
	for _, filter := range []string{"", "&collection=token_index"} {
		res := indexInterfaceCall(h, "GET", "/api/v1/table/saved?height=0&recipe="+entry.ID+filter, "")
		var reply struct {
			Rows []struct {
				Fields map[string]int
				Output *int `json:"output_index"`
				Token  *int `json:"token_index"`
			}
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || len(reply.Rows) != 1 {
			t.Fatal(res.Code, res.Body.String())
		}
		row := reply.Rows[0]
		if row.Fields["token_index"] != 1 || row.Output == nil || *row.Output != 0 || row.Token != nil {
			t.Fatal("counter changed the saved output destination", res.Body.String())
		}
	}
}

func TestTableCollectionFiltersBeforePaging(t *testing.T) {
	h, entry, unit := publishTableRecipe(t, "blocks\ningredient value_sats\ncollect sats\ningredient output_opcode\ncollect tokens")
	for _, tc := range []struct {
		key                     string
		offset, expected, total int
	}{
		{"tokens", 0, 65, 2}, {"tokens", 1, 172, 2}, {"sats", 0, 5000000000, 1},
	} {
		res := indexInterfaceCall(h, "GET", "/api/v1/table/saved?height=0&recipe="+entry.ID+"&collection="+tc.key+"&limit=1&offset="+strconv.Itoa(tc.offset), "")
		var reply struct {
			Coverage []struct{ Index, Revision, Unit string }
			Rows     []struct {
				Fields struct {
					Bottle string
					Value  int
				}
				Token *int `json:"token_index"`
			}
			Total int
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || reply.Total != tc.total || len(reply.Rows) != 1 || reply.Rows[0].Fields.Value != tc.expected || reply.Rows[0].Fields.Bottle != tc.key {
			t.Fatal(res.Code, res.Body.String())
		}
		if len(reply.Coverage) != 1 || reply.Coverage[0].Index != entry.ID || reply.Coverage[0].Revision != entry.Revision || reply.Coverage[0].Unit != unit {
			t.Fatalf("saved result identity missing on %s page %d", tc.key, tc.offset)
		}
		if tc.key == "tokens" && (reply.Rows[0].Token == nil || *reply.Rows[0].Token != tc.offset) {
			t.Fatal("lost token location", res.Body.String())
		}
	}
}

func offlineGenesisHeaderApp(t testing.TB) *app {
	t.Helper()
	root := t.TempDir()
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers.bin"), settings: appSettings{CoreDisabled: true, CoreMountDisabled: true, NetworkDisabled: true}}
	header, err := hex.DecodeString(genesisHeaderHex)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.headersPath, header, 0600); err != nil {
		t.Fatal(err)
	}
	return a
}

func tableSavedFixture(t testing.TB, size int) *app {
	t.Helper()
	a := offlineGenesisHeaderApp(t)
	root := a.dataDir
	for i := 0; i < size; i++ {
		id := "saved-" + strconv.Itoa(i)
		e := bTrackEntry{ID: id, Title: id, Recipe: "blocks", Runnable: true, Kind: "blocks", Interpreter: bTrackInterpreter(), SemanticHash: indexDigest(id)}
		e.Revision = bTrackRevision(e)
		dir := bTrackDefinitionDir(root, id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"head", e.Revision} {
			if err := atomicWriteJSON(filepath.Join(dir, file+".json"), e); err != nil {
				t.Fatal(err)
			}
		}
	}
	return a
}

func BenchmarkTableSavedSingleRecipe(b *testing.B) {
	a := tableSavedFixture(b, 12)
	h := http.HandlerFunc(a.handleTableSaved)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := indexInterfaceCall(h, "GET", "/api/v1/table/saved?height=0&recipe=saved-7", "")
		var reply struct {
			Coverage []struct{ Index, State string }
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || len(reply.Coverage) != 1 || reply.Coverage[0].Index != "saved-7" || reply.Coverage[0].State != "not_run" {
			b.Fatal(res.Code, res.Body.String())
		}
	}
}

func TestTableSavedSingleRecipeIsolation(t *testing.T) {
	a := tableSavedFixture(t, 2)
	h := http.HandlerFunc(a.handleTableSaved)
	path := filepath.Join(bTrackDefinitionDir(a.dataDir, "saved-1"), "head.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		code  int
		count int
	}{
		{"&recipe=saved-0", 200, 1},
		{"&recipe=missing", 200, 0},
		{"&recipe=saved-1", 500, 0},
		{"", 500, 0},
	} {
		res := indexInterfaceCall(h, "GET", "/api/v1/table/saved?height=0"+tc.query, "")
		var reply struct{ Coverage []struct{ Index string } }
		if res.Code != tc.code || tc.code == 200 && (json.Unmarshal(res.Body.Bytes(), &reply) != nil || len(reply.Coverage) != tc.count || tc.count == 1 && reply.Coverage[0].Index != "saved-0") {
			t.Errorf("%s: %d %s", tc.query, res.Code, res.Body.String())
		}
	}
}

func TestTableSavedArchivedHeightRecipe(t *testing.T) {
	a := tableSavedFixture(t, 0)
	e := bTrackEntry{ID: blockHeightIndex, Title: "Earlier height recipe", Kind: "alchemy", Recipe: "blocks", Runnable: true, Interpreter: bTrackInterpreter(), SemanticHash: indexDigest("earlier")}
	e.Revision = bTrackRevision(e)
	dir := bTrackDefinitionDir(a.dataDir, e.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"head", e.Revision} {
		if err := atomicWriteJSON(filepath.Join(dir, file+".json"), e); err != nil {
			t.Fatal(err)
		}
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	row := bTrackRow{Fields: map[string]json.RawMessage{"value": []byte("27")}}
	payload := dexTestPayload(t, store, 0, genesisHashDisplay, row)
	unit, err := store.Publish(context.Background(), 0, genesisHashDisplay, json.RawMessage(payload), bStoreTestGuard)
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "&recipe=" + e.ID + "&collection=value"} {
		res := indexInterfaceCall(http.HandlerFunc(a.handleTableSaved), "GET", "/api/v1/table/saved?height=0"+suffix, "")
		var got struct {
			Coverage []struct{ Index, Revision, Unit string }
			Rows     []struct{ Fields struct{ Value int } }
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &got) != nil || len(got.Rows) != 1 || got.Rows[0].Fields.Value != 27 || len(got.Coverage) != 1 || got.Coverage[0].Index != e.ID || got.Coverage[0].Revision != e.Revision || got.Coverage[0].Unit != unit {
			t.Fatal(suffix, res.Code, res.Body.String())
		}
	}
	body, err := json.Marshal(map[string]any{"height": 0, "index": e.ID, "revision": e.Revision, "block_hash": genesisHashDisplay})
	if err != nil {
		t.Fatal(err)
	}
	res := indexInterfaceCall(http.HandlerFunc(a.handleTableResult), "POST", "/api/v1/table/result", string(body))
	if res.Code != http.StatusBadRequest || validBTrackID(e.ID) || e.canRun() {
		t.Fatal("archived ID must stay read-only")
	}
}
