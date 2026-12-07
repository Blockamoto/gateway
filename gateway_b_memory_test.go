package main

import (
	"context"
	"net/http"
	"testing"
)

func TestAlchemyMemoryCheckpoint(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	stop := a.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	installBlockOneHeader063(t, a)
	const text = `blocks
state from 0
ingredient value_sats
allocate 5000000000 first first last
memory totals add destination length
field memory_after
collect running
ingredient value_sats
allocate 5000000000 first first last
memory totals lookup destination -
field memory_after
collect current`
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "alchemy-memory", Title: "Running totals", Recipe: text}, "")
	if err != nil || e.State == nil || !e.State.Keyed || e.State.Ledger {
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
	if len(genesis.Rows) != 2 || len(block.Rows) != 2 || block.Checkpoint.ParentUnit != parent || block.Checkpoint.Root == genesis.Checkpoint.Root {
		t.Fatalf("incorrect keyed checkpoint %+v %+v", genesis, block)
	}

	for i := 0; i < 2; i++ {
		if string(genesis.Rows[i].Fields["value"]) != "5000000000" || string(block.Rows[i].Fields["value"]) != "10000000000" {
			t.Fatalf("wrong running total at row %d: %+v %+v", i, genesis.Rows[i], block.Rows[i])
		}
	}
}
