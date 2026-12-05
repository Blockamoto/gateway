package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAlchemyLedgerCheckpoint(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	installBlockOneHeader063(t, a)
	const text = `blocks
state from 0
ingredient decoded_tx
ledger utxo
collect unspent
ingredient decoded_tx
ledger historical_sat_ranges
collect ranges
first by coinbase
collect first_coinbase
ingredient decoded_tx
ledger satline
collect trace`
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "alchemy-ledger", Title: "Live ledger", Recipe: text}, "")
	if err != nil || e.State == nil || !e.State.Keyed || !e.State.Ledger {
		t.Fatal(e, err)
	}
	a.indexRunSourceBlock = func(_ context.Context, t blockTarget, _ string) (blockView, error) { return blocks[t.Height], nil }
	for _, h := range []int64{0, 1} {
		req := indexRunRequest{In: &h, Out: &h, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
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
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	genesis, parent := bStateTestRead(t, store, blocks[0])
	block, _ := bStateTestRead(t, store, blocks[1])
	if len(genesis.Rows) != 3 || len(block.Rows) != 3 || block.Checkpoint.ParentUnit != parent || block.Checkpoint.Root == genesis.Checkpoint.Root {
		t.Fatalf("incorrect keyed checkpoint %+v %+v", genesis, block)
	}
	a.indexRunSourceBlock = nil
	get := func(h, point string, want bool) {
		w := indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?height="+h+"&index="+e.ID+"&outpoint="+point, "")
		var got struct {
			Unspent *bool
			Coin    struct{ Ranges [][2]int64 }
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Unspent == nil || *got.Unspent != want ||
			want && (len(got.Coin.Ranges) != 1 || got.Coin.Ranges[0] != [2]int64{5000000000, 10000000000}) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	point := block.Transactions[0].ID + ":0"
	get("1", point, true)
	get("0", point, false)
	get("1", genesis.Transactions[0].ID+":0", false)
}
