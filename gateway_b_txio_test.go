package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func txioTestQuery(t *testing.T, a *app, e bTrackEntry, suffix string, want int) bTXIOResult {
	t.Helper()
	w := indexInterfaceCall(http.HandlerFunc(a.handleBTXIO), "GET", "/api/v1/index/txio?recipe="+e.ID+"&revision="+e.Revision+"&"+suffix, "")
	var got bTXIOResult
	if w.Code != want || want == 200 && json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("%s: %d %s", suffix, w.Code, w.Body.String())
	}
	return got
}

func TestBTXIOSparseAndReorg(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	raw, _ := installBlockOneHeader063(t, a)
	const recipe = "blocks\ningredient prev_txid\ncollect ids\ningredient prev_vout\ncollect indices\ningredient value_sats\ncollect amount\ningredient script_pubkey\ncollect locking"
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "saved-links", Title: "IO links", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	body, err := a.evaluateBTrack(ctx, e, blocks[1])
	if err != nil {
		t.Fatal(err)
	}
	var result bTrackResult
	if err = json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	// Model a same-block spend with independently ordered columns. The rows
	// below are test-only and never offered to a live node as block evidence.
	template := result.Rows
	first, second := indexDigest("creation"), indexDigest("spending")
	for i, id := range []string{first, second} {
		n := i + 1
		source := indexDigest("external")
		if i == 1 {
			source = first
		}
		result.Transactions = append(result.Transactions, bTrackTransaction{Index: n, ID: id, Inputs: 1, Outputs: 1})
		for k := len(template) - 1; k >= 0; k-- {
			row := template[k]
			row.Tx = &n
			row.Fields = map[string]json.RawMessage{}
			for key, v := range template[k].Fields {
				row.Fields[key] = v
			}
			row.Fields["txid"], _ = json.Marshal(id)
			row.Fields["tx_index"], _ = json.Marshal(n)
			switch string(row.Fields["bottle"]) {
			case `"ids"`:
				row.Fields["value"], _ = json.Marshal(source)
			case `"indices"`:
				row.Fields["value"] = json.RawMessage("0")
			case `"amount"`:
				row.Fields["value"] = json.RawMessage("0")
			case `"locking"`:
				row.Fields["value"] = json.RawMessage(`""`)
			}
			result.Rows = append(result.Rows, row)
		}
	}
	result.TransactionCount = len(result.Transactions)
	body, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Publish(ctx, 1, blocks[1].Hash, body, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	for i, suffix := range []string{"outpoint=" + first + ":0", "height=1&tx_index=2&input_index=0"} {
		got := txioTestQuery(t, a, e, "from=0&to=1&"+suffix, 200)
		if got.Built != 1-i || got.State != "spent" || got.Outpoint != first+":0" || got.Covered != 1 || got.Missing != 1 || got.FirstMissing == nil || *got.FirstMissing != 0 || len(got.Creations) != 1 || len(got.Spends) != 1 {
			t.Fatal(got)
		}
		c, s := got.Creations[0], got.Spends[0]
		if c.ID != first || c.Tx != 1 || *c.Output != 0 || *c.Amount != 0 || *c.Script != "" || s.ID != second || s.Tx != 2 || *s.Input != 0 {
			t.Fatal(c, s)
		}
	}
	if v := txioTestQuery(t, a, e, "outpoint="+second+":0", 200); v.State != "unknown" || v.From != 1 || v.To != 1 || v.Missing != 0 {
		t.Fatal(v)
	}
	if v := txioTestQuery(t, a, e, "height=0&tx_index=1&input_index=0&from=0&to=1", 200); v.State != "unknown" || v.Outpoint != "" || v.Missing != 1 {
		t.Fatal(v)
	}
	for _, bad := range []string{"outpoint=" + first + ":00", "height=1&tx_index=0&input_index=0", "outpoint=" + first + ":0&tx_index=2", "outpoint=" + first + ":0&from=1&to=0", "outpoint=" + first + ":0&to=1&to=1"} {
		txioTestQuery(t, a, e, bad, 400)
	}
	// Replace the selected header after the first lookups.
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
	txioTestQuery(t, a, e, "outpoint="+first+":0", 409)
}

func TestBTXIOWholeTransactionsAndUTXOProof(t *testing.T) {
	t.Run("transactions", func(t *testing.T) {
		testBTXIOUTXOProof(t, "blocks\nstate from 0\ningredient decoded_tx\ncollect transactions\ningredient decoded_tx\nledger utxo\ncollect live")
	})
	t.Run("direct inputs and outputs", func(t *testing.T) {
		testBTXIOUTXOProof(t, `blocks
state from 0
ingredient decoded_input
collect inputs_raw
inputs
collect spent
ingredient decoded_output
collect created
branch created
remove_spent
collect live`)
	})
}

func testBTXIOUTXOProof(t *testing.T, recipe string) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	installBlockOneHeader063(t, a)
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "link-proof", Title: "Live proof", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	start, end := int64(0), int64(1)
	req := indexRunRequest{In: &start, Out: &end, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	if done := waitRun(t, a); done.Run.State != "complete" {
		t.Fatal(done.Run)
	}
	a.indexRunSourceBlock = nil
	for h, want := range []string{"unspendable", "unspent"} {
		got := txioTestQuery(t, a, e, "outpoint="+blocks[int64(h)].Transactions[0].TxID+":0", 200)
		if got.State != want || got.Covered != 2 || len(got.Creations) != 1 || *got.Creations[0].Amount != 5000000000 || *got.Creations[0].Script == "" {
			t.Fatal(got)
		}
	}
	if v := txioTestQuery(t, a, e, "outpoint="+strings.Repeat("f", 64)+":0", 200); v.State != "unknown" {
		t.Fatal(v)
	}
}

func TestBTXIODuplicateAndIncomplete(t *testing.T) {
	for _, r := range []bTXIOResult{
		{Creations: []bTXIOFact{{Height: 1}, {Height: 2}}},
		{Spends: []bTXIOFact{{Height: 1}, {Height: 2}}},
		{Creations: []bTXIOFact{{Height: 3}}, Spends: []bTXIOFact{{Height: 2}}},
	} {
		r.classify()
		if r.State != "ambiguous" {
			t.Fatal(r)
		}
	}
	e := bTrackEntry{Kind: "alchemy", Recipe: "blocks\ningredient prev_txid\nfilter origin normal\ncollect prev_txid\ningredient prev_vout\ncollect prev_vout"}
	if _, err := bTXIOSources(e); err == nil {
		t.Fatal("accepted filtered links")
	}
	result := bTrackResult{Transactions: []bTrackTransaction{{ID: indexDigest("cb"), Inputs: 1, Outputs: 1}}}
	if _, err := bTXIORows(context.Background(), result, bTXIOFields{"input": "decoded_input"}); err == nil {
		t.Fatal("accepted missing inputs")
	}
}
