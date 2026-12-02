package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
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
