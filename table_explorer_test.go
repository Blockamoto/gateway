package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRC9ExplorerUsesExplicitIndex(t *testing.T) {
	a, _ := tableBodyFixture(t, 2)
	mux := indexInterfaceHandler(a)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	const id = "4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b"
	save := func(names ...string) tableSegmentStatus {
		row := createSegment(t, mux, 0, 1, append([]string{"header"}, names...))
		return segmentCall(t, mux, segmentLimit(row, 2), 200)
	}
	st := save("transactions.txid")
	if p, e := a.explorerTXID(ctx, id); e != nil || p != nil {
		t.Fatal("an ordinary column must not create a lookup", p, e)
	}
	q := secondaryRequest{Source: secondarySource{Kind: "segments", ID: st.ID, Revision: st.Revision}, Table: "transactions", Field: "txid"}
	info := secondaryBuildTest(t, mux, q, "")
	if info.State != "ready" {
		t.Fatal(info)
	}
	hit, e := a.explorerTXID(ctx, id)
	if e != nil || hit == nil || hit.From != 0 || hit.To != 1 || hit.Location.Height != 0 || hit.Location.TxIndex != 0 || hit.Location.BlockHash != genesisHashDisplay {
		t.Fatal(hit, e)
	}
	if p, e := a.explorerTXID(ctx, genesisHashDisplay); e != nil || p != nil {
		t.Fatal(p, e)
	}
	save("block")
	if err := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "without")); err != nil {
		t.Fatal(err)
	}
	a.tableBlockCache = tableBlockCache{}
	// A cold browser must be able to warm the saved lookup without a rebuild.
	a.fieldRun.service = newTableSegments(a)
	view, err := a.searchQueryContext(ctx, id)
	if err != nil || view.Tx == nil || !view.Tx.TransactionVerified || view.Tx.TxID != id || view.Tx.SourceNetwork != "table-segment-block" || view.Tx.Lookup.Source != q.Source {
		t.Fatalf("resolution %+v: %v", view.Tx, err)
	}
	q.Action, q.Previous = "remove", info.ETag
	secondaryCall(t, mux, q, 200, nil)
	if p, e := a.explorerTXID(ctx, id); e != nil || p != nil {
		t.Fatal(p, e)
	}
}
