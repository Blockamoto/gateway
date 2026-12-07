package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"testing"
	"time"
)

func TestBSatRangePositions(t *testing.T) {
	// Half-open spans. The second one is reversed and the third starts at zero.
	ranges := [][]int64{{50, 53}, {90, 94, -1}, {0, 2, 1}}
	for offset, sat := range []uint64{50, 51, 52, 93, 92, 91, 90, 0, 1} {
		for _, q := range []bSatRequest{{Sat: sat}, {Outpoint: "coin", Offset: uint64(offset)}} {
			result, err := bSatInRanges(ranges, 9, 94, q)
			if err != nil || result == nil || *result.Offset != uint64(offset) || *result.Sat != sat || result.RangeCount != 3 {
				t.Fatal(offset, sat, result, err)
			}
		}
	}
	for _, absent := range []uint64{2, 49, 53, 89, 94} {
		if found, err := bSatInRanges(ranges, 9, 94, bSatRequest{Sat: absent}); err != nil || found != nil {
			t.Fatal(absent, found, err)
		}
	}
	if _, err := bSatInRanges(ranges, 9, 94, bSatRequest{Outpoint: "coin", Offset: 9}); err == nil {
		t.Fatal("accepted end offset")
	}
	for _, bad := range [][][]int64{{{0, 5}, {4, 8}}, {{0, 9, 0}}, {{1, 10, 2}}, {{92, 101}}, {{0, 8}}, {{0, 10}}, {{0, 0}, {0, 9}}, {{-1, 8}}, {{9}}} {
		if _, err := bSatInRanges(bad, 9, 94, bSatRequest{Sat: 4}); err == nil {
			t.Fatal("accepted invalid ranges", bad)
		}
	}
}

func TestBSatRangePageResume(t *testing.T) {
	ctx := context.Background()
	s := bStoreTestOpen(t, t.TempDir())
	tree, err := s.keyedTree(ctx, bEmptyTree)
	if err != nil {
		t.Fatal(err)
	}
	points := []string{indexDigest("a") + ":0", indexDigest("b") + ":0", indexDigest("c") + ":0"}
	sort.Slice(points, func(i, j int) bool {
		return recipeStoreHash([]byte("coin/"+points[i])) < recipeStoreHash([]byte("coin/"+points[j]))
	})
	changes := map[string]json.RawMessage{}
	for i, p := range points {
		n := 5000000000 + i*5
		changes["coin/"+p] = json.RawMessage(fmt.Sprintf(`{"outpoint":"%s","txid":"%s","vout":0,"tx_index":0,"height":1,"value_sats":5,"state":"unspent","ranges":[[%d,%d,-1]]}`, p, p[:64], n, n+5))
	}
	root, err := applyTrackKeys(tree, changes)
	if err != nil {
		t.Fatal(err)
	}
	tree, err = s.keyedTree(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	q := bSatRequest{Height: 1, Sat: 5000000010}
	for i := 0; i < 3; i++ {
		r := bSatPosition{Unit: "one"}
		if err := r.locate(ctx, tree, q, 1); err != nil || r.Scanned != 1 {
			t.Fatal(i, r, err)
		}
		if i == 2 {
			if r.State != "found" || r.Outpoint != points[2] || *r.Offset != 4 || r.Next != "" {
				t.Fatal(r)
			}
			break
		}
		if r.State != "continue" || r.Next == "" {
			t.Fatal("incomplete page claimed a miss", r)
		}
		q.Cursor = r.Next
		stale := bSatPosition{Unit: "other"}
		if err := stale.locate(ctx, tree, q, 1); err == nil {
			t.Fatal("accepted cursor from another checkpoint")
		}
		wrong := q
		wrong.Sat++
		if err := r.locate(ctx, tree, wrong, 1); err == nil {
			t.Fatal("accepted cursor from another sat")
		}
	}
	r := bSatPosition{Unit: "one"}
	if err := r.locate(ctx, tree, bSatRequest{Height: 1, Outpoint: points[2], Offset: 4}, 1); err != nil || r.State != "found" || *r.Sat != 5000000010 {
		t.Fatal(r, err)
	}
}

func TestBSatLivePauseRestartFork(t *testing.T) {
	t.Run("legacy", func(t *testing.T) { testBSatLivePauseRestartFork(t, "legacy") })
	t.Run("explicit", func(t *testing.T) { testBSatLivePauseRestartFork(t, "explicit") })
	t.Run("direct", func(t *testing.T) { testBSatLivePauseRestartFork(t, "direct") })
}

func testBSatLivePauseRestartFork(t *testing.T, source string) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer func() {
		if closeWorker != nil {
			closeWorker()
		}
	}()
	recipe := `blocks
state from 0
ingredient decoded_tx
ledger sat_ranges
collect live
ingredient decoded_tx
ledger historical_sat_ranges
collect history
ingredient decoded_tx
ledger satline
collect hops`
	if source != "legacy" {
		ingredient := "ingredient decoded_tx\noutputs"
		if source == "direct" {
			ingredient = "ingredient decoded_output"
		}
		recipe = `blocks
state from 0
` + ingredient + `
assign_ranges first first last
collect history
remove_spent
collect live
branch history
movements
collect hops`
	}
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "sat-recovery", Title: "Sat recovery", Recipe: recipe}, "")
	if err != nil {
		t.Fatal(err)
	}
	open := func() *bTrackStore {
		t.Helper()
		s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	lookup := func(owner *app, query string, status int) bSatPosition {
		t.Helper()
		path := "/api/v1/index/sat-position?recipe=" + e.ID + "&revision=" + e.Revision + "&" + query
		w := indexInterfaceCall(http.HandlerFunc(owner.handleBSatPosition), "GET", path, "")
		var result bSatPosition
		if w.Code != status || status == 200 && json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
		}
		return result
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	req := indexRunRequest{Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true, Live: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	run, err := a.startIndexRun(ctx, req, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	wait := func(owner *app, h int64) {
		t.Helper()
		waitRunCondition(t, owner, func(doc indexRunDocument) bool {
			return doc.Run != nil && doc.Run.State == "waiting" && len(doc.Run.Consumers) == 1 && doc.Run.Consumers[0].Height == h && doc.Run.Consumers[0].BlockHash == blocks[h].Hash
		})
	}
	pause := func(owner *app) {
		t.Helper()
		if _, err := owner.controlIndexRun(ctx, run.Run.ID, "pause"); err != nil {
			t.Fatal(err)
		}
		if done := waitRun(t, owner); done.Run.State != "paused" {
			t.Fatal(done.Run)
		}
	}
	wait(a, 0)
	pause(a)
	genesis, unit := bStateTestRead(t, open(), blocks[0])
	if genesis.Checkpoint.Root != bEmptyTree || len(genesis.Rows) != 2 {
		t.Fatal("Genesis must be historical only", genesis)
	}
	if got := lookup(a, "height=0&sat=0", 200); got.State != "not_live" {
		t.Fatal(got)
	}
	closeWorker()
	closeWorker = nil
	raw, hash := installBlockOneHeader063(t, a)
	reopened := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus(), cacheIndex: newCacheIndex(), coverage: newCoverageState()}
	stop := reopened.registerBRecipeRoutes(http.NewServeMux())
	defer stop()
	if got := lookup(reopened, "height=1&sat=5000000000", 200); got.State != "not_run" {
		t.Fatal(got)
	}
	requested := make(chan string, 8)
	reopened.indexRunSourceBlock = func(ctx context.Context, target blockTarget, _ string) (blockView, error) {
		select {
		case requested <- target.HashDisplay:
		case <-ctx.Done():
			return blockView{}, ctx.Err()
		}
		if target.Height == 1 && target.HashDisplay == hash {
			return blocks[1], nil
		}
		<-ctx.Done()
		return blockView{}, ctx.Err()
	}
	if _, err := reopened.controlIndexRun(ctx, run.Run.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	wait(reopened, 1)
	if got := <-requested; got != hash {
		t.Fatal("restarted from wrong height", got)
	}
	result, childUnit := bStateTestRead(t, open(), blocks[1])
	if result.Checkpoint.ParentUnit != unit || result.Checkpoint.ParentHash != blocks[0].Hash || result.Checkpoint.Root == genesis.Checkpoint.Root || len(result.Rows) != 3 {
		t.Fatal("disconnected range state", result)
	}
	point := blocks[1].Transactions[0].TxID + ":0"
	for _, q := range []string{"sat=9999999999", "outpoint=" + point + "&offset=4999999999"} {
		found := lookup(reopened, "height=1&"+q, 200)
		if found.State != "found" || found.Outpoint != point || *found.Sat != 9999999999 || *found.Offset != 4999999999 || *found.Value != 5000000000 || found.Unit != childUnit {
			t.Fatal(found)
		}
	}
	if future := lookup(reopened, "height=1&sat=10000000000", 200); future.State != "not_live" || future.Scanned != 0 {
		t.Fatal("future issuance performed a live scan", future)
	}
	lookup(reopened, "height=1&outpoint="+point+"&offset=5000000000", 409)
	lookup(reopened, "height=1&sat=12&offset=0", 400)
	lookup(reopened, "height=1&sat=1&sat=2", 400)
	lookup(reopened, "height=1&sat=-1", 400)
	// Select a different header and withhold its body. The old checkpoint
	// must disappear from both live position queries and historical views.
	replace := func(header []byte) string {
		t.Helper()
		reopened.headerChainMu.Lock()
		f, err := os.OpenFile(reopened.headersPath, os.O_WRONLY, 0600)
		if err == nil {
			_, err = f.WriteAt(header, 80)
			f.Close()
		}
		reopened.headerChainMu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		digest := hash256(header)
		selected := reverseHex(digest[:])
		reopened.setStatus(func(s *appStatus) { s.TipHash = selected })
		return selected
	}
	fork := append([]byte(nil), raw[:80]...)
	fork[79] ^= 1
	other := replace(fork)
	select {
	case got := <-requested:
		if got != other {
			t.Fatal("live resume requested wrong fork", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("replacement was not requested")
	}
	if got := lookup(reopened, "height=1&sat=5000000000", 200); got.State != "not_run" || got.Hash != other || got.Unit != "" {
		t.Fatal("orphaned proof exposed", got)
	}
	browse := indexInterfaceCall(http.HandlerFunc(reopened.handleBTrackBrowser), "GET", "/api/v1/index/browser?height=1&index="+e.ID+"&revision="+e.Revision+"&snapshot=live", "")
	var reply struct{ State string }
	if browse.Code != 200 || json.Unmarshal(browse.Body.Bytes(), &reply) != nil || reply.State != "not_run" {
		t.Fatal(browse.Body.String())
	}
	pause(reopened)
	if _, _, ok, err := open().Read(ctx, 1, other); err != nil || ok {
		t.Fatal("published missing fork body", err)
	}
	replace(raw[:80])
	if got := lookup(reopened, "height=1&sat=5000000000", 200); got.State != "found" || *got.Offset != 0 || got.Unit != childUnit {
		t.Fatal("could not recover original snapshot", got)
	}
}
