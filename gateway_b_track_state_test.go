package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBTrackStateCheckpointAcrossPacksAndStalePublication(t *testing.T) {
	ctx := context.Background()
	s := bStoreTestOpen(t, t.TempDir())
	e := bTrackEntry{ID: s.trackID, Revision: s.revision, State: &bTrackStateSpec{Origin: 31, Slots: []string{"count"}}}
	h31, h32 := indexDigest("block 31"), indexDigest("block 32")
	encode := func(h int64, hash string, cp bTrackCheckpoint) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(bTrackResult{Index: e.ID, Revision: e.Revision, Height: h, Hash: hash, Checkpoint: &cp, Rows: []bTrackRow{}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	left := encode(31, h31, bTrackCheckpoint{Values: map[string]uint64{"count": 1}})
	unit, err := s.Publish(ctx, 31, h31, left, bStoreTestGuard)
	if err != nil {
		t.Fatal(err)
	}
	parent := bTrackPrior{Hash: h31, Unit: unit}
	right := encode(32, h32, bTrackCheckpoint{ParentHash: h31, ParentUnit: unit, Values: map[string]uint64{"count": 2}})
	stale := parent
	stale.Unit = indexDigest("stale unit")
	if _, err := s.Publish(ctx, 32, h32, right, stale.guard(ctx, s, 32, bStoreTestGuard)); err == nil {
		t.Fatal("state committed against a different predecessor unit")
	}
	if _, _, found, err := s.Read(ctx, 32, h32); err != nil || found {
		t.Fatal("failed publication leaked rows or state", found, err)
	}
	written, err := s.Publish(ctx, 32, h32, right, parent.guard(ctx, s, 32, bStoreTestGuard))
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := openBTrackStore(s.profileRoot, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	payload, recovered, found, err := reopened.Read(ctx, 32, h32)
	if err != nil || !found || written != recovered || !bytes.Equal(payload, right) {
		t.Fatal(recovered, err)
	}
	cp, err := e.checkpoint(payload, 32, h32)
	if err != nil || cp.ParentUnit != unit || cp.Values["count"] != 2 {
		t.Fatal(cp, err)
	}
}

const bStateTestRecipe = "blocks\nstate from 0\ntransactions\noutputs\nprevious total_sats as before_block\naccumulate value_sats as total_sats\nselect before_block total_sats"

func bStateTestSave(t *testing.T, a *app) bTrackEntry {
	t.Helper()
	e, err := a.saveBTrack(context.Background(), bTrackEntry{ID: "stateful-test", Title: "Output total", Recipe: bStateTestRecipe}, "")
	if err != nil || e.State == nil || e.State.Origin != 0 || len(e.State.Slots) != 1 {
		t.Fatal(e, err)
	}
	return e
}

func bStateTestRead(t *testing.T, store *bTrackStore, b blockView) (bTrackResult, string) {
	t.Helper()
	raw, unit, found, err := store.Read(context.Background(), b.Height, b.Hash)
	var result bTrackResult
	if err != nil || !found || json.Unmarshal(raw, &result) != nil || result.Checkpoint == nil {
		t.Fatal("missing committed state", string(raw), unit, err)
	}
	return result, unit
}

func TestBTrackStateBrowserUnsignedPrecision(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "precise-state", Title: "Full integer", Recipe: "blocks\nstate from 0\nslice raw 36 8 as part\nuintle part as big\nremember big as last\nselect big"}, "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := a.evaluateBTrack(ctx, e, blocks[0])
	if err != nil {
		t.Fatal(err)
	}
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Publish(ctx, 0, blocks[0].Hash, raw, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	result, _ := bStateTestRead(t, store, blocks[0])
	n := result.Checkpoint.Values["last"]
	want := strconv.FormatUint(n, 10)
	if n < 1<<53 || string(result.Rows[0].Fields["big"]) != want {
		t.Fatal(result)
	}
	resp := indexInterfaceCall(indexInterfaceHandler(a), "GET", "/api/v1/index/browser?index="+e.ID+"&height=0", "")
	var got struct {
		Rows       []bTrackRow
		Checkpoint struct{ Values map[string]string }
	}
	if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &got) != nil || len(got.Rows) != 1 ||
		string(got.Rows[0].Fields["big"]) != strconv.Quote(want) || got.Checkpoint.Values["last"] != want {
		t.Fatal(resp.Body.String())
	}
}

func TestBTrackStateReviewedCheckpointAndRepair(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	installBlockOneHeader063(t, a)
	e := bStateTestSave(t, a)
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	interval := func(h int64) indexRunRequest {
		return indexRunRequest{In: &h, Out: &h, Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true}}}
	}
	run := func(h int64) indexRunPlan {
		t.Helper()
		req := interval(h)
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
		return plan
	}
	if plan, err := a.planIndexRun(ctx, interval(1)); err != nil || plan.Ready || !plan.Consumers[0].RequiresLeadIn {
		t.Fatal("missing predecessor admitted", plan, err)
	}
	run(0)
	genesis, first := bStateTestRead(t, store, blocks[0])
	plan := run(1)
	second, next := bStateTestRead(t, store, blocks[1])
	if plan.Consumers[0].RecipeStateToken != first || genesis.Checkpoint.ParentUnit != "" ||
		second.Checkpoint.ParentUnit != first || second.Checkpoint.ParentHash != blocks[0].Hash ||
		second.Checkpoint.Values["total_sats"] != 10000000000 || string(second.Rows[0].Fields["before_block"]) != "5000000000" {
		t.Fatal("checkpoint or prior value differs", genesis, second, plan)
	}
	// The API repairs the exact damaged unit from the same revision and the
	// same preceding unit. If both extents are damaged, repair order matters.
	index, _, err := store.readIndex(0)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(store.groupPath(0, ".pack"), os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []int{0, 1} {
		if _, err = file.WriteAt([]byte{0}, index.Slots[h].Offset); err != nil {
			t.Fatal(err)
		}
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	handler := indexInterfaceHandler(a)
	repair := func(h int64, unit string) int {
		t.Helper()
		body, err := json.Marshal(map[string]any{"index": e.ID, "revision": e.Revision, "height": h, "block_hash": blocks[h].Hash, "unit": unit})
		if err != nil {
			t.Fatal(err)
		}
		return indexInterfaceCall(handler, "POST", "/api/v1/index/browser/repair", string(body)).Code
	}
	if bad, err := a.planIndexRun(ctx, interval(1)); err != nil || bad.Ready {
		t.Fatal("corrupt predecessor admitted", bad, err)
	}
	if repair(1, next) != 409 || repair(0, next) != 409 || repair(0, first) != 200 || repair(1, next) != 200 {
		t.Fatal("did not enforce ordered exact-unit repair")
	}
	_, repaired := bStateTestRead(t, store, blocks[1])
	if repaired != next {
		t.Fatal("repair changed unit", repaired, next)
	}
	binding := plan.Consumers[0].Recipe.expand(plan.Request)
	c := bTrackConsumer{a: a, e: e, store: store, plan: binding, next: 1, target: 1, targetHash: blocks[1].Hash, startUnit: indexDigest("different review")}
	if _, err := c.Next(ctx); err == nil {
		t.Fatal("cursor accepted a different reviewed starting checkpoint")
	}
}

func TestBTrackStateLivePauseRestartRevisionAndFork(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	e := bStateTestSave(t, a)
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	a.indexRunSourceBlock = func(_ context.Context, t blockTarget, _ string) (blockView, error) {
		return blocks[t.Height], nil
	}
	req := indexRunRequest{Consumers: []indexRunSelection{{Index: e.ID, Recipe: true, Armed: true, Live: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	started, err := a.startIndexRun(ctx, req, plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	pause := func(owner *app) {
		t.Helper()
		if _, err := owner.controlIndexRun(ctx, started.Run.ID, "pause"); err != nil {
			t.Fatal(err)
		}
		if d := waitRun(t, owner); d.Run.State != "paused" {
			t.Fatal(d.Run)
		}
	}
	await := func(owner *app, h int64) {
		t.Helper()
		waitRunCondition(t, owner, func(d indexRunDocument) bool {
			return d.Run != nil && len(d.Run.Consumers) == 1 && d.Run.Consumers[0].Height == h &&
				d.Run.Consumers[0].BlockHash == blocks[h].Hash && d.Run.State == "waiting"
		})
	}
	await(a, 0)
	pause(a)
	genesis, first := bStateTestRead(t, store, blocks[0])
	if genesis.Checkpoint.Values["total_sats"] != 5000000000 {
		t.Fatal(genesis)
	}
	changed := e
	changed.Recipe = strings.Replace(changed.Recipe, "accumulate value_sats", "accumulate 1", 1)
	head, err := a.saveBTrack(ctx, changed, e.Revision)
	if err != nil || head.Revision == e.Revision {
		t.Fatal(head, err)
	}
	installBlockOneHeader063(t, a)
	reopened := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus(), cacheIndex: newCacheIndex(), coverage: newCoverageState()}
	closeReopened := reopened.registerBRecipeRoutes(http.NewServeMux())
	defer closeReopened()
	requested := make(chan string, 8)
	reopened.indexRunSourceBlock = func(ctx context.Context, target blockTarget, _ string) (blockView, error) {
		requested <- target.HashDisplay
		if target.Height == 1 && target.HashDisplay == blocks[1].Hash {
			return blocks[1], nil
		}
		<-ctx.Done()
		return blockView{}, ctx.Err()
	}
	if _, err = reopened.controlIndexRun(ctx, started.Run.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	await(reopened, 1)
	result, _ := bStateTestRead(t, store, blocks[1])
	if result.Revision != e.Revision || result.Checkpoint.ParentUnit != first ||
		result.Checkpoint.Values["total_sats"] != 10000000000 || <-requested != blocks[1].Hash {
		t.Fatal("resume lost old revision, reprocessed genesis or reset total", result)
	}
	// Select a synthetic replacement header and withhold its body. Only the
	// real genesis checkpoint is usable on this branch.
	alt := append([]byte(nil), mainnetBlockOne(t)[:80]...)
	alt[79] ^= 1
	sum := hash256(alt)
	hash := reverseHex(sum[:])
	reopened.headerChainMu.Lock()
	f, err := os.OpenFile(reopened.headersPath, os.O_WRONLY, 0600)
	if err == nil {
		_, err = f.WriteAt(alt, 80)
		f.Close()
	}
	reopened.headerChainMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	reopened.setStatus(func(s *appStatus) { s.TipHash = hash })
	select {
	case got := <-requested:
		if got != hash {
			t.Fatal("unexpected replacement source", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("live state did not request replacement", reopened.indexRunSnapshot())
	}
	browse := indexInterfaceCall(indexInterfaceHandler(reopened), "GET", fmt.Sprintf("/api/v1/index/browser?height=1&index=%s&revision=%s", e.ID, e.Revision), "")
	if browse.Code != 200 || !strings.Contains(browse.Body.String(), `"not_run"`) {
		t.Fatal("disconnected checkpoint visible", browse.Body.String())
	}
	pause(reopened)
	if _, _, found, err := store.Read(ctx, 1, hash); err != nil || found {
		t.Fatal("failed acquisition published state", found, err)
	}
}
