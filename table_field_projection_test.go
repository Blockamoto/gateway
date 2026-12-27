package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestProjectionDoesNotInventoryOtherResults(t *testing.T) {
	a, _, blocks := readyFixture(t, 14)
	fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	r := projectionRunner(t, a, 14, coinTrack, locatorOutputs)
	dir := r.pin.segmentsDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := r.pin.segmentHeadPath(zeroHashDisplay)
	if err := os.WriteFile(path, []byte("unrelated damaged plan"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := r.pin.readHead(zeroHashDisplay); e == nil {
		t.Fatal("expected a damaged plan")
	}
	for i := 0; i < 4; i++ {
		more, e := r.turn(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		if !more {
			break
		}
	}
	if r.view.State != "complete" || r.coinHead.tip().Height != 14 || r.view.Tracks[1].Through != 14 {
		t.Fatal("unrelated columns blocked a native result", r.view)
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "unrelated damaged plan" {
		t.Fatal("changed unrelated plan")
	}
}

func projectionRunner(t *testing.T, a *app, to int64, fields ...string) *fieldRunner {
	t.Helper()
	p := windowPin(t, a)
	p.live = false
	f := &fieldRunner{service: a.fieldRun.service, pin: p, phase: map[string]bool{}, retry: map[string]time.Time{}, lookups: map[string]string{}}
	t.Cleanup(f.closeCoins)
	for _, id := range fields {
		x := fieldSelect(t, a, id, 0, to, false)
		if id == coinTrack {
			x.Amounts = true
		}
		f.view.Tracks = append(f.view.Tracks, fieldRunProgress{fieldRunTrack: x, Through: -1})
	}
	return f
}

func TestProjectionJointTurn(t *testing.T) {
	for _, colsFirst := range []bool{false, true} {
		t.Run(map[bool]string{true: "columns", false: "positions"}[colsFirst], func(t *testing.T) {
			ctx := t.Context()
			a, _, b := readyFixture(t, 20)
			fieldTest(t, a)
			stateFillSources(t, a, b, -1)
			group := append([]string{coinTrack}, locatorIDs[:]...)
			cols := []string{"outputs.value_sats", "outputs.script_pubkey"}
			ids := append(group, cols...)
			if colsFirst {
				ids = append(cols, group...)
			}
			f := projectionRunner(t, a, 20, ids...)
			list, e := f.readSources(ctx)
			if e != nil {
				t.Fatal(e)
			}
			c := f.choose(list)
			if c == nil || len(c.projections) != 5 || !c.canProject() || !c.need.has(cols[0]) || !c.need.has(cols[1]) || c.at != 0 || c.end != 20 {
				t.Fatalf("not one compatible selection %+v", c)
			}
			// One actual collector turn must advance the two columns and all five
			// other consumers. No later scheduler turn can hide separate rereads.
			if ok, e := f.turn(ctx); !ok || e != nil {
				t.Fatal(ok, e, f.view)
			}
			f.closeCoins()
			list, e = f.readSources(ctx)
			if e != nil || len(list) != 1 || list[0].VerifiedThrough != 20 {
				t.Fatalf("missing historical columns %+v, %v, %+v", list, e, f.view)
			}
			if next := f.choose(list); next != nil || f.view.State != "complete" {
				t.Fatal(next, f.view)
			}
			for _, row := range f.view.Tracks {
				if row.Through != 20 {
					t.Fatal(row)
				}
			}
			if f.coinHead.tip().Rows != 20 || !f.coinHead.Policy.Amounts || f.coinHead.Policy.Scripts {
				t.Fatal(f.coinHead.tip())
			}
			r := retentionRequest{Action: "review", Tracks: []string{coinTrack}}
			plan, err := f.service.retention(ctx, r)
			if err != nil || len(plan.Ranges) != 1 {
				t.Fatal(plan, err)
			}
			r.Action = "remove"
			r.Previous = plan.Revision
			if _, err = f.service.retention(ctx, r); err != nil {
				t.Fatal(err)
			}
			list, err = f.readSources(ctx)
			if err != nil || len(list) != 1 || list[0].VerifiedThrough != 20 || len(f.coinHead.Frames) != 0 {
				t.Fatal("state removal affected column or left stale checkpoint", err)
			}
			for _, key := range locatorIDs {
				if s := f.locators[key].coverage(); len(s) != 1 || s[0].To != 20 {
					t.Fatal(key, s)
				}
			}
		})
	}
}

func TestProjectionPermissionAndCharge(t *testing.T) {
	a, _, b := readyFixture(t, 12)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	f := projectionRunner(t, a, 12, locatorTransactions, coinTrack, "outputs.value_sats")
	f.view.Tracks[2].AllowPeers = true
	list, err := f.readSources(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	c := f.choose(list)
	if c == nil || len(c.projections) != 2 || c.peers || c.canProject() {
		t.Fatal("different peer permissions merged", c)
	}
	// Fail just the state writer. A healthy locator should keep its own
	// cursor and proceed on the following scheduler turn.
	f.pin.space = func(string) (uint64, error) { return 0, nil }
	if ok, e := f.turn(t.Context()); e != nil || !ok {
		t.Fatal(e, f.view)
	}
	if f.view.Tracks[1].State != "waiting" || f.view.Tracks[0].State == "waiting" || f.retry[coinTrack].IsZero() {
		t.Fatal(f.view)
	}
	f.pin.space = nil
	if ok, e := f.turn(t.Context()); e != nil || !ok {
		t.Fatal(e, f.view)
	}
	if f.view.Tracks[0].Through != 12 || f.view.Tracks[1].Through != -1 {
		t.Fatal(f.view)
	}
}

func TestProjectionDeclinedWrite(t *testing.T) {
	a, _, b := readyFixture(t, 10)
	fieldTest(t, a)
	stateFillSources(t, a, b, -1)
	f := projectionRunner(t, a, 9, coinTrack)
	ctx := t.Context()
	if ok, e := f.turn(ctx); e != nil || !ok {
		t.Fatal(e)
	}
	old := f.coinHead
	if old.tip().Height != 9 {
		t.Fatal(f.view)
	}
	batch, e := f.beginCoins(ctx)
	if e != nil {
		t.Fatal(e)
	}
	v := stateViewTest(t, b, 10)
	sink, e := batch.coins(v)
	if e != nil {
		t.Fatal(e)
	}
	if e = projectCheckedBlock(ctx, v, nil, sink); e != nil {
		t.Fatal(e)
	}
	f.pin.space = func(string) (uint64, error) { return 0, nil }
	if e = f.publishCoins(ctx, batch); !tableStorageFull(e) {
		t.Fatal(e)
	}
	f.pin.space = nil
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if e = f.publishCoins(canceled, batch); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	f.closeCoins()
	if durable := checkedTipTest(t, a); durable.Revision != old.Revision {
		t.Fatal("declined write changed durable checkpoint")
	}
}
